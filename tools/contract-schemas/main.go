// El programa contract-schemas genera, a partir del anexo A del modelo de datos de AD-EL POS,
// los archivos del contrato que describen los tipos de registro:
//
//   - contracts/v1/schemas/records/<tipo>.schema.json: un JSON Schema por tipo;
//   - contracts/v1/schemas/record-types.json: la lista de tipos, legible por cualquier programa;
//   - contracts/v1/schemas/annex-columns.json: las columnas extraídas del anexo A, para probar
//     que los esquemas coinciden con él;
//   - contracts/v1/reference/recordtypes_gen.go: la misma lista, en Go.
//
// Uso, desde la raíz del repositorio:
//
//	go run ./tools/contract-schemas            (genera los archivos)
//	go run ./tools/contract-schemas -check     (falla si algún archivo no está al día)
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Rutas de entrada y de salida, relativas a la raíz del repositorio.
const (
	annexPath        = "docs/referencia/MODELO_DATOS_PARA_NUBE.md"
	schemasDir       = "contracts/v1/schemas"
	recordSchemasDir = "contracts/v1/schemas/records"
	generatedGoPath  = "contracts/v1/reference/recordtypes_gen.go"
	schemaIDBase     = "https://adelpos.example/cloud-contract/v1/schemas/"
	contractVersion  = "1.0.0-rc.2"
	// posSchemaVersion es el esquema de AD-EL POS contra el que se comprobaron las columnas.
	// annexSchemaVersion es el esquema del que se extrajo el anexo A. Son distintos porque el
	// anexo no se volvió a extraer: AD-EL POS comparó sus columnas del esquema 32 con
	// record-types.json y no encontró ninguna diferencia (la migración 0032 solo agrega una
	// tabla que no viaja).
	posSchemaVersion   = 32
	annexSchemaVersion = 31
)

// annexSource dice, en los archivos generados, de dónde salieron las columnas.
func annexSource() string {
	return annexPath + ", anexo A (extraído del esquema " + strconv.Itoa(annexSchemaVersion) +
		" de AD-EL POS; las tablas del contrato no cambian en el esquema " + strconv.Itoa(posSchemaVersion) + ")"
}

// column es una columna de un tipo, ya resuelta: con su tipo del contrato y si admite null.
type column struct {
	Name      string
	Kind      string // el nombre del tipo en el contrato: uuid, text, numeric, timestamptz…
	Postgres  string // el tipo tal como lo escribe PostgreSQL
	Precision int
	Scale     int
	Nullable  bool
	Fields    []column
}

// resolvedType es un tipo de registro con sus columnas resueltas.
type resolvedType struct {
	Spec     typeSpec
	Excluded []string
	Columns  []column
}

// main lee el anexo, resuelve los tipos y escribe (o comprueba) los archivos.
func main() {
	root := flag.String("root", ".", "raíz del repositorio")
	check := flag.Bool("check", false, "no escribe: falla si algún archivo generado no está al día")
	flag.Parse()

	files, err := generate(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	stale, err := writeOrCheck(*root, files, *check)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	if *check {
		if len(stale) > 0 {
			fmt.Fprintln(os.Stderr, "archivos que no están al día (ejecuta: go run ./tools/contract-schemas):")
			for _, path := range stale {
				fmt.Fprintln(os.Stderr, "  "+path)
			}
			os.Exit(1)
		}
		fmt.Printf("%d archivos generados al día\n", len(files))
		return
	}
	fmt.Printf("%d archivos generados (%d cambiaron)\n", len(files), len(stale))
}

// generate arma el contenido de todos los archivos generados. Las claves del mapa son rutas
// relativas a la raíz del repositorio.
func generate(root string) (map[string][]byte, error) {
	document, err := os.ReadFile(filepath.Join(root, annexPath))
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el modelo de datos: %w", err)
	}
	tables, err := parseAnnex(string(document))
	if err != nil {
		return nil, err
	}
	types, err := resolveTypes(tables)
	if err != nil {
		return nil, err
	}

	files := map[string][]byte{}
	for _, resolved := range types {
		path := filepath.Join(recordSchemasDir, resolved.Spec.Name+".schema.json")
		files[path] = encodeJSON(recordSchema(resolved))
	}
	files[filepath.Join(schemasDir, "record-types.json")] = encodeJSON(recordTypesDocument(types))
	files[filepath.Join(schemasDir, "annex-columns.json")] = encodeJSON(annexDocument(types, tables))

	source, err := goSource(types)
	if err != nil {
		return nil, err
	}
	files[generatedGoPath] = source
	return files, nil
}

// writeOrCheck escribe los archivos que cambiaron, o en modo de comprobación solo los lista.
// También detecta esquemas de tipos que ya no existen.
func writeOrCheck(root string, files map[string][]byte, check bool) ([]string, error) {
	var stale []string
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		full := filepath.Join(root, path)
		current, err := os.ReadFile(full)
		if err == nil && bytes.Equal(current, files[path]) {
			continue
		}
		stale = append(stale, path)
		if check {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(full, files[path], 0o644); err != nil {
			return nil, err
		}
	}

	// Un esquema que sobra (de un tipo que se quitó de la lista) también cuenta como no al día.
	entries, err := os.ReadDir(filepath.Join(root, recordSchemasDir))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, entry := range entries {
		path := filepath.Join(recordSchemasDir, entry.Name())
		if _, expected := files[path]; expected {
			continue
		}
		stale = append(stale, path+" (sobra)")
		if !check {
			if err := os.Remove(filepath.Join(root, path)); err != nil {
				return nil, err
			}
		}
	}
	return stale, nil
}

// resolveTypes cruza la lista de tipos con las tablas del anexo y comprueba que la lista sea
// coherente: que las columnas nombradas existan, que ninguna incluida esté prohibida y que
// las del identificador sean obligatorias.
func resolveTypes(tables map[string]*annexTable) ([]resolvedType, error) {
	var types []resolvedType
	seen := map[string]bool{}
	for _, spec := range typeSpecs {
		if seen[spec.Name] {
			return nil, fmt.Errorf("tipo repetido en la lista: %s", spec.Name)
		}
		seen[spec.Name] = true
		resolved := resolvedType{Spec: spec}

		if spec.Rule == ruleContract {
			var err error
			if resolved.Columns, err = contractColumns(spec.Fields); err != nil {
				return nil, fmt.Errorf("tipo %s: %w", spec.Name, err)
			}
		} else {
			source := tables[spec.Table]
			if source == nil {
				return nil, fmt.Errorf("tipo %s: la tabla app.%s no está en el anexo A", spec.Name, spec.Table)
			}
			listed := map[string]bool{}
			for _, name := range spec.List {
				if source.column(name) == nil {
					return nil, fmt.Errorf("tipo %s: la columna %s no está en el anexo A", spec.Name, name)
				}
				listed[name] = true
			}
			for _, annex := range source.Columns {
				include := true
				switch spec.Rule {
				case ruleOnly:
					include = listed[annex.Name]
				case ruleAllExcept:
					include = !listed[annex.Name]
				}
				if !include {
					resolved.Excluded = append(resolved.Excluded, annex.Name)
					continue
				}
				if forbiddenColumn(annex.Name) {
					return nil, fmt.Errorf("tipo %s: la columna %s está prohibida y no puede viajar", spec.Name, annex.Name)
				}
				converted, err := convertColumn(annex.Name, annex.Type, !annex.NotNull)
				if err != nil {
					return nil, fmt.Errorf("tipo %s: %w", spec.Name, err)
				}
				resolved.Columns = append(resolved.Columns, converted)
			}
		}

		for _, name := range spec.IDColumns {
			found := false
			for _, candidate := range resolved.Columns {
				if candidate.Name != name {
					continue
				}
				found = true
				usable := candidate.Kind == "uuid" || candidate.Kind == "text" ||
					candidate.Kind == "integer" || candidate.Kind == "bigint" || candidate.Kind == "smallint"
				if candidate.Nullable || !usable {
					return nil, fmt.Errorf("tipo %s: la columna %s no sirve como identificador", spec.Name, name)
				}
			}
			if !found {
				return nil, fmt.Errorf("tipo %s: la columna %s del identificador no viaja", spec.Name, name)
			}
		}
		types = append(types, resolved)
	}
	return types, nil
}

// contractColumns convierte los campos de un tipo que arma el punto de venta.
func contractColumns(fields []fieldSpec) ([]column, error) {
	var columns []column
	for _, field := range fields {
		converted, err := convertColumn(field.Name, field.Type, field.Nullable)
		if err != nil {
			return nil, err
		}
		if len(field.Fields) > 0 {
			if converted.Fields, err = contractColumns(field.Fields); err != nil {
				return nil, err
			}
		}
		columns = append(columns, converted)
	}
	return columns, nil
}

// convertColumn convierte un tipo de PostgreSQL al tipo del contrato.
func convertColumn(name string, postgresType string, nullable bool) (column, error) {
	converted := column{Name: name, Postgres: postgresType, Nullable: nullable}
	if precision, scale, ok := numericParts(postgresType); ok {
		converted.Kind = "numeric"
		converted.Precision = precision
		converted.Scale = scale
		return converted, nil
	}
	switch postgresType {
	case "timestamp with time zone":
		converted.Kind = "timestamptz"
	case "time without time zone":
		converted.Kind = "time"
	case "uuid", "text", "integer", "bigint", "smallint", "boolean", "date", "jsonb", "text[]",
		"object_list", "decimal_map":
		converted.Kind = postgresType
	default:
		return column{}, fmt.Errorf("columna %s: tipo sin conversión: %s", name, postgresType)
	}
	return converted, nil
}

// Las columnas prohibidas: la misma regla que ForbiddenColumn del paquete de referencia.
var (
	forbiddenExact     = []string{"password_hash", "pin_hash", "secret_hash"}
	forbiddenFragments = []string{"password", "passwd", "secret", "token", "private_key", "api_key"}
)

// forbiddenColumn dice si un nombre de columna está prohibido.
func forbiddenColumn(name string) bool {
	lower := strings.ToLower(name)
	for _, exact := range forbiddenExact {
		if lower == exact {
			return true
		}
	}
	for _, fragment := range forbiddenFragments {
		if strings.Contains(lower, fragment) {
			return true
		}
	}
	return false
}

// forbiddenPattern arma la expresión regular (ECMA-262, sin banderas) que reconoce un nombre
// prohibido sin distinguir mayúsculas: cada letra se escribe como «[Pp]».
func forbiddenPattern() string {
	insensitive := func(text string) string {
		var pattern strings.Builder
		for _, char := range text {
			if char >= 'a' && char <= 'z' {
				pattern.WriteString("[" + strings.ToUpper(string(char)) + string(char) + "]")
			} else {
				pattern.WriteRune(char)
			}
		}
		return pattern.String()
	}
	var parts []string
	for _, exact := range forbiddenExact {
		parts = append(parts, "^"+insensitive(exact)+"$")
	}
	for _, fragment := range forbiddenFragments {
		parts = append(parts, insensitive(fragment))
	}
	return strings.Join(parts, "|")
}

// Patrones de los formatos de texto del contrato, para los JSON Schemas.
const (
	uuidSchemaPattern    = "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"
	instantSchemaPattern = "^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\\.[0-9]{1,9})?Z$"
	dateSchemaPattern    = "^[0-9]{4}-[0-9]{2}-[0-9]{2}$"
	timeSchemaPattern    = "^[0-9]{2}:[0-9]{2}:[0-9]{2}$"
)

// decimalPattern arma el patrón de un texto decimal exacto para numeric(precision, scale).
func decimalPattern(precision int, scale int) string {
	whole := precision - scale
	pattern := "^-?(0|[1-9][0-9]{0," + strconv.Itoa(whole-1) + "})"
	if scale > 0 {
		pattern += "(\\.[0-9]{1," + strconv.Itoa(scale) + "})?"
	}
	return pattern + "$"
}

// recordSchema arma el JSON Schema de un tipo de registro: el esquema de su «data».
func recordSchema(resolved resolvedType) object {
	spec := resolved.Spec
	origin := "Registro que arma el punto de venta; no copia una tabla."
	if spec.Table != "" {
		origin = "Copia la tabla app." + spec.Table + " de AD-EL POS (migraciones " +
			strings.Join(spec.Migrations, ", ") + "; esquema " + strconv.Itoa(posSchemaVersion) + ")."
	}
	// «version» y «deleted» son los de la envoltura del registro, no columnas de «data».
	behaviour := "Solo se agrega: la version de su envoltura es siempre 1, y no admite deleted."
	if spec.Mutable {
		behaviour = "Cambia: la version de su envoltura crece cada vez que ese registro cambia."
	}
	schema := object{
		{"$schema", "https://json-schema.org/draft/2020-12/schema"},
		{"$id", schemaIDBase + "records/" + spec.Name + ".schema.json"},
		{"title", spec.Name},
		{"description", spec.Description + " " + origin + " " + behaviour + " id: " + describeID(spec) + "."},
	}
	schema = append(schema, objectSchemaBody(resolved.Columns)...)
	schema = append(schema,
		pair{"propertyNames", object{{"not", object{{"pattern", forbiddenPattern()}}}}},
		pair{"$comment", "Las columnas desconocidas se aceptan. Las prohibidas (contraseñas, PIN, llaves, tokens y secretos) mandan el registro a cuarentena."},
	)
	return schema
}

// objectSchemaBody arma «type», «required», «properties» y «additionalProperties» de un
// objeto con las columnas dadas.
func objectSchemaBody(columns []column) object {
	var required []any
	properties := object{}
	for _, current := range columns {
		if !current.Nullable {
			required = append(required, current.Name)
		}
		properties = append(properties, pair{current.Name, columnSchema(current)})
	}
	body := object{{"type", "object"}}
	if len(required) > 0 {
		body = append(body, pair{"required", required})
	}
	return append(body, pair{"properties", properties}, pair{"additionalProperties", true})
}

// columnSchema arma el esquema del valor de una columna.
func columnSchema(current column) object {
	// typed arma {"type": …} con «null» agregado si la columna lo admite.
	typed := func(name string) pair {
		if current.Nullable {
			return pair{"type", []any{name, "null"}}
		}
		return pair{"type", name}
	}
	comment := current.Postgres
	if !current.Nullable {
		comment += " NOT NULL"
	}
	var schema object
	switch current.Kind {
	case "uuid":
		schema = object{typed("string"), {"pattern", uuidSchemaPattern}}
	case "text":
		schema = object{typed("string")}
	case "integer":
		schema = object{typed("integer"), {"minimum", -2147483648}, {"maximum", 2147483647}}
	case "smallint":
		schema = object{typed("integer"), {"minimum", -32768}, {"maximum", 32767}}
	case "bigint":
		schema = object{typed("integer"), {"minimum", -9007199254740991}, {"maximum", 9007199254740991}}
	case "numeric":
		schema = object{typed("string"), {"pattern", decimalPattern(current.Precision, current.Scale)}}
	case "boolean":
		schema = object{typed("boolean")}
	case "timestamptz":
		schema = object{typed("string"), {"pattern", instantSchemaPattern}}
	case "date":
		schema = object{typed("string"), {"pattern", dateSchemaPattern}}
	case "time":
		schema = object{typed("string"), {"pattern", timeSchemaPattern}}
	case "jsonb":
		// Cualquier valor JSON. Si la columna es NOT NULL, cualquiera menos null.
		if current.Nullable {
			schema = object{}
		} else {
			schema = object{{"type", []any{"object", "array", "string", "number", "boolean"}}}
		}
	case "text[]":
		schema = object{typed("array"), {"items", object{{"type", "string"}}}}
	case "object_list":
		schema = object{typed("array"), {"items", objectSchemaBody(current.Fields)}}
	case "decimal_map":
		schema = object{typed("object"), {"additionalProperties", object{
			{"type", "string"}, {"pattern", decimalPattern(40, 10)},
		}}}
	}
	return append(schema, pair{"$comment", comment})
}

// describeID explica la regla del identificador de un tipo.
func describeID(spec typeSpec) string {
	switch spec.IDKind {
	case idFixed:
		return "siempre «" + spec.IDValue + "»"
	case idUUID:
		return "un UUID propio del registro"
	}
	parts := make([]string, len(spec.IDColumns))
	for position, name := range spec.IDColumns {
		parts[position] = "<" + name + ">"
	}
	return strings.Join(parts, ":")
}

// recordTypesDocument arma record-types.json: la lista de tipos para cualquier programa.
func recordTypesDocument(types []resolvedType) object {
	var list []any
	for _, resolved := range types {
		spec := resolved.Spec
		id := object{{"kind", spec.IDKind}}
		if spec.IDKind == idFixed {
			id = append(id, pair{"value", spec.IDValue})
		}
		if spec.IDKind == idColumns {
			id = append(id, pair{"columns", stringList(spec.IDColumns)})
		}
		entry := object{
			{"name", spec.Name},
			{"group", spec.Group},
			{"description", spec.Description},
			{"table", nullableText(spec.Table)},
			{"mutable", spec.Mutable},
			{"id", id},
			{"migrations", stringList(spec.Migrations)},
			{"columns_rule", spec.Rule},
			{"excluded", stringList(resolved.Excluded)},
			{"columns", columnList(resolved.Columns)},
		}
		list = append(list, entry)
	}
	return object{
		{"contract_version", contractVersion},
		{"source", object{
			{"document", annexPath + ", anexo A"},
			{"pos_schema_version", posSchemaVersion},
			{"annex_schema_version", annexSchemaVersion},
			{"note", "El anexo A se extrajo del esquema " + strconv.Itoa(annexSchemaVersion) +
				" de AD-EL POS. Las tablas del contrato no cambian en el esquema " + strconv.Itoa(posSchemaVersion) +
				": AD-EL POS comparó sus columnas con este archivo y no encontró diferencias."},
		}},
		{"forbidden_columns", object{
			{"exact", stringList(forbiddenExact)},
			{"contains", stringList(forbiddenFragments)},
		}},
		{"types", list},
	}
}

// columnList arma la lista de columnas de un tipo para record-types.json.
func columnList(columns []column) []any {
	list := []any{}
	for _, current := range columns {
		entry := object{{"name", current.Name}, {"type", current.Kind}}
		if current.Kind == "numeric" {
			entry = append(entry, pair{"precision", current.Precision}, pair{"scale", current.Scale})
		}
		entry = append(entry, pair{"nullable", current.Nullable})
		if len(current.Fields) > 0 {
			entry = append(entry, pair{"fields", columnList(current.Fields)})
		}
		list = append(list, entry)
	}
	return list
}

// annexDocument arma annex-columns.json: las columnas del anexo A de cada tabla que copia el
// contrato, tal como las escribe PostgreSQL, con su llave primaria.
func annexDocument(types []resolvedType, tables map[string]*annexTable) object {
	var list []any
	for _, resolved := range types {
		if resolved.Spec.Table == "" {
			continue
		}
		source := tables[resolved.Spec.Table]
		columns := []any{}
		for _, annex := range source.Columns {
			columns = append(columns, object{
				{"name", annex.Name}, {"type", annex.Type}, {"not_null", annex.NotNull},
			})
		}
		list = append(list, object{
			{"table", source.Name},
			{"primary_key", stringList(source.PrimaryKey)},
			{"columns", columns},
		})
	}
	return object{
		{"source", annexSource()},
		{"note", "Lista extraída del anexo A por tools/contract-schemas. Sirve para probar que cada esquema de records/ coincide con su tabla."},
		{"tables", list},
	}
}

// goSource arma recordtypes_gen.go: la lista de tipos como código Go, ya con formato.
func goSource(types []resolvedType) ([]byte, error) {
	var source bytes.Buffer
	source.WriteString("// Código generado por tools/contract-schemas a partir del anexo A de\n")
	source.WriteString("// docs/referencia/MODELO_DATOS_PARA_NUBE.md. NO EDITAR A MANO.\n")
	source.WriteString("// Para regenerarlo, desde la raíz del repositorio: go run ./tools/contract-schemas\n\n")
	source.WriteString("package cloudcontract\n\n")
	source.WriteString("// POSSchemaVersion es el número de esquema de AD-EL POS contra el que se comprobaron estas\n")
	source.WriteString("// columnas. El anexo A se extrajo del esquema " + strconv.Itoa(annexSchemaVersion) +
		"; las tablas del contrato no cambian en el " + strconv.Itoa(posSchemaVersion) + ".\n")
	fmt.Fprintf(&source, "const POSSchemaVersion = %d\n\n", posSchemaVersion)
	source.WriteString("// generatedRecordTypes es la lista de tipos de registro del contrato, en su orden.\n")
	source.WriteString("var generatedRecordTypes = []*RecordType{\n")
	for _, resolved := range types {
		spec := resolved.Spec
		source.WriteString("\t{\n")
		fmt.Fprintf(&source, "\t\tName: %q,\n\t\tGroup: %q,\n\t\tTable: %q,\n\t\tMutable: %t,\n",
			spec.Name, spec.Group, spec.Table, spec.Mutable)
		fmt.Fprintf(&source, "\t\tID: IDRule{Kind: %q, Value: %q, Columns: %s},\n",
			spec.IDKind, spec.IDValue, goStrings(spec.IDColumns))
		fmt.Fprintf(&source, "\t\tMigrations: %s,\n", goStrings(spec.Migrations))
		fmt.Fprintf(&source, "\t\tColumnsRule: %q,\n", spec.Rule)
		fmt.Fprintf(&source, "\t\tExcluded: %s,\n", goStrings(resolved.Excluded))
		source.WriteString("\t\tColumns: ")
		writeGoColumns(&source, resolved.Columns)
		source.WriteString(",\n\t},\n")
	}
	source.WriteString("}\n")
	formatted, err := format.Source(source.Bytes())
	if err != nil {
		return nil, fmt.Errorf("el código generado no es Go válido: %w", err)
	}
	return formatted, nil
}

// writeGoColumns escribe una lista de columnas como literal de Go.
func writeGoColumns(source *bytes.Buffer, columns []column) {
	source.WriteString("[]Column{\n")
	for _, current := range columns {
		fmt.Fprintf(source, "{Name: %q, Kind: %s", current.Name, goKind(current.Kind))
		if current.Kind == "numeric" {
			fmt.Fprintf(source, ", Precision: %d, Scale: %d", current.Precision, current.Scale)
		}
		if current.Nullable {
			source.WriteString(", Nullable: true")
		}
		if len(current.Fields) > 0 {
			source.WriteString(", Fields: ")
			writeGoColumns(source, current.Fields)
		}
		source.WriteString("},\n")
	}
	source.WriteString("}")
}

// goKind devuelve el nombre de la constante de Go de un tipo de columna.
func goKind(kind string) string {
	names := map[string]string{
		"uuid": "KindUUID", "text": "KindText", "integer": "KindInteger", "bigint": "KindBigint",
		"smallint": "KindSmallint", "numeric": "KindNumeric", "boolean": "KindBoolean",
		"timestamptz": "KindTimestamp", "date": "KindDate", "time": "KindTime", "jsonb": "KindJSON",
		"text[]": "KindTextArray", "object_list": "KindObjectList", "decimal_map": "KindDecimalMap",
	}
	return names[kind]
}

// goStrings escribe una lista de textos como literal de Go; una lista vacía es nil.
func goStrings(items []string) string {
	if len(items) == 0 {
		return "nil"
	}
	quoted := make([]string, len(items))
	for position, item := range items {
		quoted[position] = strconv.Quote(item)
	}
	return "[]string{" + strings.Join(quoted, ", ") + "}"
}

// stringList convierte una lista de textos en una lista JSON (nunca null).
func stringList(items []string) []any {
	list := []any{}
	for _, item := range items {
		list = append(list, item)
	}
	return list
}

// nullableText devuelve el texto, o nil (null en JSON) si está vacío.
func nullableText(text string) any {
	if text == "" {
		return nil
	}
	return text
}
