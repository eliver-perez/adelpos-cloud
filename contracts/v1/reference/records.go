package cloudcontract

// Los tipos de registro (contrato, secciones 9 y 10) y la validación del contenido de cada
// registro. La lista de tipos y sus columnas está en recordtypes_gen.go, que se genera del
// anexo A del modelo de datos de AD-EL POS.

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Kind es el tipo de una columna, con el nombre que tiene en PostgreSQL.
type Kind string

// Tipos de columna. Los once primeros son tipos de PostgreSQL que usa AD-EL POS; los dos
// últimos solo aparecen en los registros que arma el punto de venta.
const (
	// KindUUID viaja como texto, en minúsculas.
	KindUUID Kind = "uuid"
	// KindText viaja como texto.
	KindText Kind = "text"
	// KindInteger viaja como número entero JSON, de −2^31 a 2^31 − 1.
	KindInteger Kind = "integer"
	// KindBigint viaja como número entero JSON, de −(2^53 − 1) a 2^53 − 1.
	KindBigint Kind = "bigint"
	// KindSmallint viaja como número entero JSON, de −32768 a 32767.
	KindSmallint Kind = "smallint"
	// KindNumeric viaja como texto decimal exacto, con la precisión y la escala de la columna.
	KindNumeric Kind = "numeric"
	// KindBoolean viaja como true o false.
	KindBoolean Kind = "boolean"
	// KindTimestamp (timestamp with time zone) viaja como instante RFC 3339 en UTC.
	KindTimestamp Kind = "timestamptz"
	// KindDate viaja como «AAAA-MM-DD».
	KindDate Kind = "date"
	// KindTime (time without time zone) viaja como «hh:mm:ss».
	KindTime Kind = "time"
	// KindJSON (jsonb) viaja como el valor JSON tal cual.
	KindJSON Kind = "jsonb"
	// KindTextArray (text[]) viaja como lista de textos.
	KindTextArray Kind = "text[]"
	// KindObjectList es una lista de objetos, cada uno con los campos de Fields.
	KindObjectList Kind = "object_list"
	// KindDecimalMap es un objeto cuyos valores son textos decimales exactos.
	KindDecimalMap Kind = "decimal_map"
)

// Column describe una columna de un tipo de registro.
type Column struct {
	// Name es el nombre de la columna, el mismo que en AD-EL POS.
	Name string
	// Kind es su tipo.
	Kind Kind
	// Precision y Scale son los de numeric(precision, scale). Solo aplican a KindNumeric.
	Precision int
	Scale     int
	// Nullable dice si admite null. Una columna que no lo admite es obligatoria.
	Nullable bool
	// Fields son los campos de cada objeto de la lista. Solo aplica a KindObjectList.
	Fields []Column
}

// Grupos de tipos de registro, en el orden del contrato.
const (
	GroupConfiguration = "configuration"
	GroupCatalog       = "catalog"
	GroupOperation     = "operation"
	GroupInventory     = "inventory"
	GroupLegacy        = "legacy"
	GroupAssembled     = "assembled"
)

// Formas de la regla del identificador de un tipo.
const (
	// IDFixed: el «id» es siempre el mismo texto (IDRule.Value).
	IDFixed = "fixed"
	// IDColumns: el «id» es el valor de una columna, o los de varias unidos con «:».
	IDColumns = "columns"
	// IDUUID: el «id» es un UUID que no está en «data».
	IDUUID = "uuid"
)

// IDRule es la regla que dice cuál es el «id» de los registros de un tipo.
type IDRule struct {
	// Kind es IDFixed, IDColumns o IDUUID.
	Kind string
	// Value es el identificador fijo (IDFixed).
	Value string
	// Columns son las columnas que forman el identificador (IDColumns).
	Columns []string
}

// Formas de la lista de columnas de un tipo respecto a su tabla.
const (
	// ColumnsAll: todas las columnas de la tabla.
	ColumnsAll = "all"
	// ColumnsAllExcept: todas, salvo las de Excluded.
	ColumnsAllExcept = "all_except"
	// ColumnsOnly: solo las listadas en el contrato.
	ColumnsOnly = "only"
	// ColumnsContract: el tipo no copia una tabla; sus campos los define el contrato.
	ColumnsContract = "contract"
)

// RecordType describe un tipo de registro del contrato.
type RecordType struct {
	// Name es el nombre del tipo: el de la tabla de AD-EL POS, sin «app.».
	Name string
	// Group es el grupo del contrato al que pertenece.
	Group string
	// Table es la tabla de AD-EL POS que copia, o vacío si lo arma el punto de venta.
	Table string
	// Mutable es verdadero si el tipo «cambia» y falso si «solo se agrega».
	Mutable bool
	// ID es la regla de su identificador.
	ID IDRule
	// Migrations son las migraciones de AD-EL POS que definen su tabla.
	Migrations []string
	// ColumnsRule dice cómo se escogieron sus columnas, y Excluded cuáles no se envían.
	ColumnsRule string
	Excluded    []string
	// Columns son las columnas que viajan en «data».
	Columns []Column

	// byName ubica cada columna por su nombre. Se llena al cargar el paquete.
	byName map[string]*Column
	// excluded dice, por nombre, si una columna está en Excluded. Se llena al cargar el paquete.
	excluded map[string]bool
}

// Column busca una columna del tipo por su nombre. Devuelve nil si no existe.
func (recordType *RecordType) Column(name string) *Column {
	return recordType.byName[name]
}

// ExcludedIn devuelve, en orden alfabético, las columnas que el contrato excluye del tipo
// (Excluded) y que un «data» trae de todos modos. fields son las claves de primer nivel de
// «data»: las de dentro de un valor (por ejemplo, las de quote_line) no cuentan. El nombre
// debe ser exactamente el de la columna, y no importa su valor: cuenta aunque venga en null.
// Devuelve nil si no trae ninguna.
func (recordType *RecordType) ExcludedIn(fields map[string]json.RawMessage) []string {
	if len(recordType.excluded) == 0 {
		return nil
	}
	var found []string
	for name := range fields {
		if recordType.excluded[name] {
			found = append(found, name)
		}
	}
	sort.Strings(found)
	return found
}

// recordTypesByName ubica cada tipo por su nombre.
var recordTypesByName = map[string]*RecordType{}

// init arma los índices de los tipos generados.
func init() {
	for _, recordType := range generatedRecordTypes {
		recordType.byName = make(map[string]*Column, len(recordType.Columns))
		for position := range recordType.Columns {
			column := &recordType.Columns[position]
			recordType.byName[column.Name] = column
		}
		recordType.excluded = make(map[string]bool, len(recordType.Excluded))
		for _, name := range recordType.Excluded {
			recordType.excluded[name] = true
		}
		recordTypesByName[recordType.Name] = recordType
	}
}

// RecordTypes devuelve todos los tipos de registro del contrato, en el orden del contrato.
func RecordTypes() []*RecordType {
	return append([]*RecordType(nil), generatedRecordTypes...)
}

// LookupRecordType busca un tipo por su nombre. Devuelve nil si el contrato no lo conoce.
func LookupRecordType(name string) *RecordType {
	return recordTypesByName[name]
}

// forbiddenExact son los nombres de columna prohibidos exactos.
var forbiddenExact = []string{"password_hash", "pin_hash", "secret_hash"}

// forbiddenFragments son los fragmentos que vuelven prohibido un nombre de columna.
var forbiddenFragments = []string{"password", "passwd", "secret", "token", "private_key", "api_key"}

// ForbiddenColumn dice si un nombre de columna está prohibido en «data», en cualquier tipo:
// contraseñas, PIN, hashes de secretos, llaves y tokens. Aplica a las claves de primer nivel
// de «data», sin distinguir mayúsculas.
func ForbiddenColumn(name string) bool {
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

// Códigos de los problemas que mandan un registro a cuarentena.
const (
	// ProblemDataMissing: el registro no está borrado y no trae «data».
	ProblemDataMissing = "data_missing"
	// ProblemForbiddenColumn: «data» trae una columna prohibida.
	ProblemForbiddenColumn = "forbidden_column"
	// ProblemMissingColumn: falta una columna obligatoria, o viene en null.
	ProblemMissingColumn = "missing_column"
	// ProblemInvalidValue: el valor de una columna no cumple su tipo o su formato.
	ProblemInvalidValue = "invalid_value"
	// ProblemIDMismatch: el «id» no coincide con la regla de su tipo.
	ProblemIDMismatch = "id_mismatch"
	// ProblemAppendOnlyVersion: un tipo que solo se agrega llegó con «version» distinta de 1.
	ProblemAppendOnlyVersion = "append_only_version"
	// ProblemAppendOnlyDeleted: un tipo que solo se agrega llegó con «deleted: true».
	ProblemAppendOnlyDeleted = "append_only_deleted"
	// ProblemUnsafeJSON: «data» trae algo que la nube no guarda: el carácter nulo, demasiados
	// niveles o un número desmedido.
	ProblemUnsafeJSON = "unsafe_json"
)

// RecordProblem describe por qué un registro va a cuarentena.
type RecordProblem struct {
	// Code es uno de los códigos Problem….
	Code string
	// Column es la columna con el problema, si aplica. En listas: «accounts[3].total».
	Column string
	// Message explica el problema, en español.
	Message string
}

// Checked es el resultado de revisar un registro.
type Checked struct {
	// Type es el tipo del registro, o nil si el contrato no lo conoce (tipo desconocido).
	Type *RecordType
	// Problem es el motivo de cuarentena, o nil si el registro es válido.
	Problem *RecordProblem
	// Canonical es «data» en su forma canónica: claves ordenadas, sin las columnas en null,
	// los decimales con todos los decimales de su columna y los instantes normalizados. Dos
	// registros con el mismo contenido dan los mismos bytes. Es nil si hay un problema o si
	// el registro está borrado.
	Canonical []byte
	// Dropped son las columnas que el contrato excluye del tipo y que «data» traía de todos
	// modos, en orden alfabético (RecordType.ExcludedIn). No entran en Canonical ni se
	// validan: la nube las descarta sin guardarlas (contrato, sección 8.6). Se llena también
	// cuando después se encontró un problema en otra columna. Es nil si no traía ninguna, si
	// el tipo es desconocido, si el registro está borrado o si trae una columna prohibida:
	// esa regla va primero y manda el registro a cuarentena.
	Dropped []string
}

// maxDepth es el máximo de niveles de objetos y listas dentro de «data», contando a «data».
const maxDepth = 32

// CheckRecord revisa un registro contra el contrato y devuelve su contenido canónico.
//
//   - Tipo conocido: valida cada columna con su tipo, que estén las obligatorias, que no haya
//     columnas prohibidas y que el «id» cumpla la regla del tipo. Las columnas desconocidas
//     se aceptan. Las columnas que el contrato excluye del tipo se descartan: no se validan
//     ni entran en el contenido canónico, y Checked.Dropped dice cuáles eran.
//   - Tipo desconocido: solo revisa que no haya columnas prohibidas ni contenido que la nube
//     no pueda guardar.
//   - Registro borrado: «data» no se toma en cuenta.
//
// Los valores permitidos de columnas como «status» o «kind» no se validan: AD-EL POS puede
// agregar valores nuevos sin romper la sincronización.
func CheckRecord(record *Record) Checked {
	recordType := LookupRecordType(record.Type)
	checked := Checked{Type: recordType}

	if recordType != nil && !recordType.Mutable {
		if record.Deleted {
			checked.Problem = &RecordProblem{
				Code:    ProblemAppendOnlyDeleted,
				Message: "el tipo «" + record.Type + "» solo se agrega: no admite deleted: true",
			}
			return checked
		}
		if record.Version != 1 {
			checked.Problem = &RecordProblem{
				Code:    ProblemAppendOnlyVersion,
				Message: "el tipo «" + record.Type + "» solo se agrega: su version debe ser 1",
			}
			return checked
		}
	}

	if record.Deleted {
		if recordType != nil {
			checked.Problem = recordType.checkIDFormat(record.ID)
		}
		return checked
	}

	if record.Data == nil {
		checked.Problem = &RecordProblem{Code: ProblemDataMissing, Message: "el registro no trae data"}
		return checked
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(record.Data, &fields); err != nil || fields == nil {
		checked.Problem = &RecordProblem{Code: ProblemInvalidValue, Message: "data debe ser un objeto"}
		return checked
	}
	// Se revisan en orden alfabético: si hay varias columnas prohibidas, siempre se señala la
	// misma, en cualquier implementación.
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if ForbiddenColumn(name) {
			checked.Problem = &RecordProblem{
				Code:    ProblemForbiddenColumn,
				Column:  name,
				Message: "la columna «" + name + "» está prohibida: nunca se envían contraseñas, PIN, llaves ni secretos",
			}
			return checked
		}
	}

	var columns []Column
	var index map[string]*Column
	if recordType != nil {
		columns = recordType.Columns
		index = recordType.byName
		// Las columnas excluidas del tipo se quitan antes de revisar lo demás. Va después de
		// las prohibidas: un registro con una columna prohibida va a cuarentena aunque esa
		// columna también esté excluida.
		checked.Dropped = recordType.ExcludedIn(fields)
		for _, name := range checked.Dropped {
			delete(fields, name)
		}
	}
	canonical, problem := checkObject(nil, columns, index, fields, "", 1)
	if problem != nil {
		checked.Problem = problem
		return checked
	}
	if recordType != nil {
		if problem := recordType.checkID(record.ID, fields); problem != nil {
			checked.Problem = problem
			return checked
		}
	}
	checked.Canonical = canonical
	return checked
}

// checkIDFormat revisa el «id» de un registro borrado, que no trae «data» contra la cual
// compararlo: el identificador fijo debe ser el del tipo, y el de una sola columna uuid debe
// ser un UUID.
func (recordType *RecordType) checkIDFormat(id string) *RecordProblem {
	switch recordType.ID.Kind {
	case IDFixed:
		if id != recordType.ID.Value {
			return idProblem(recordType, id)
		}
	case IDUUID:
		if !IsUUID(id) {
			return idProblem(recordType, id)
		}
	case IDColumns:
		if len(recordType.ID.Columns) == 1 {
			column := recordType.byName[recordType.ID.Columns[0]]
			if column != nil && column.Kind == KindUUID && !IsUUID(id) {
				return idProblem(recordType, id)
			}
		}
	}
	return nil
}

// checkID revisa que el «id» del registro sea el que dice la regla de su tipo, calculado con
// los valores de «data».
func (recordType *RecordType) checkID(id string, fields map[string]json.RawMessage) *RecordProblem {
	switch recordType.ID.Kind {
	case IDFixed:
		if id != recordType.ID.Value {
			return idProblem(recordType, id)
		}
	case IDUUID:
		if !IsUUID(id) {
			return idProblem(recordType, id)
		}
	case IDColumns:
		parts := make([]string, 0, len(recordType.ID.Columns))
		for _, name := range recordType.ID.Columns {
			raw := fields[name]
			// Las columnas del identificador ya pasaron su validación: son textos o enteros.
			if text, ok := rawString(raw); ok {
				parts = append(parts, text)
			} else if number, ok := rawInteger(raw); ok {
				parts = append(parts, strconv.FormatInt(number, 10))
			} else {
				return idProblem(recordType, id)
			}
		}
		if id != strings.Join(parts, ":") {
			return idProblem(recordType, id)
		}
	}
	return nil
}

// idProblem arma el problema de un «id» que no cumple la regla de su tipo.
func idProblem(recordType *RecordType, id string) *RecordProblem {
	return &RecordProblem{
		Code:    ProblemIDMismatch,
		Column:  "id",
		Message: "el id «" + id + "» no cumple la regla del tipo «" + recordType.Name + "»: " + recordType.ID.Describe(),
	}
}

// Describe explica la regla del identificador en español, como aparece en el contrato.
func (rule IDRule) Describe() string {
	switch rule.Kind {
	case IDFixed:
		return "siempre «" + rule.Value + "»"
	case IDUUID:
		return "un UUID propio del registro"
	default:
		quoted := make([]string, len(rule.Columns))
		for position, name := range rule.Columns {
			quoted[position] = "<" + name + ">"
		}
		return strings.Join(quoted, ":")
	}
}

// checkObject valida un objeto contra una lista de columnas y agrega a dst su forma canónica.
// Sirve para «data» y para cada objeto de una lista (KindObjectList). prefix es la ruta del
// objeto para los mensajes («accounts[3].»), y depth su nivel dentro de «data».
func checkObject(dst []byte, columns []Column, index map[string]*Column,
	fields map[string]json.RawMessage, prefix string, depth int) ([]byte, *RecordProblem) {
	// Primero las obligatorias: una columna NOT NULL debe venir y no ser null.
	for position := range columns {
		column := &columns[position]
		if column.Nullable {
			continue
		}
		raw, present := fields[column.Name]
		if !present || isJSONNull(raw) {
			return nil, &RecordProblem{
				Code:    ProblemMissingColumn,
				Column:  prefix + column.Name,
				Message: "falta la columna obligatoria «" + prefix + column.Name + "»",
			}
		}
	}

	// Después cada clave, en orden alfabético, para que la forma canónica sea estable.
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)

	dst = append(dst, '{')
	first := true
	for _, name := range names {
		raw := fields[name]
		if isJSONNull(raw) {
			// Una columna en null vale lo mismo que una columna omitida: no se guarda.
			continue
		}
		if strings.IndexByte(name, 0) >= 0 {
			return nil, unsafeProblem(prefix+name, "el nombre de una clave trae el carácter nulo")
		}
		if !first {
			dst = append(dst, ',')
		}
		first = false
		dst = appendJSONString(dst, name)
		dst = append(dst, ':')

		var problem *RecordProblem
		if column := index[name]; column != nil {
			dst, problem = checkValue(dst, column, raw, prefix, depth)
		} else {
			// Columna desconocida: se acepta y se guarda tal cual.
			dst, problem = appendCanonicalJSON(dst, raw, prefix+name, depth+1)
		}
		if problem != nil {
			return nil, problem
		}
	}
	dst = append(dst, '}')
	return dst, nil
}

// checkValue valida el valor de una columna según su tipo y agrega a dst su forma canónica.
func checkValue(dst []byte, column *Column, raw json.RawMessage, prefix string, depth int) ([]byte, *RecordProblem) {
	path := prefix + column.Name
	switch column.Kind {
	case KindUUID:
		text, ok := rawString(raw)
		if !ok || !IsUUID(text) {
			return nil, invalidValue(path, "debe ser un UUID en minúsculas")
		}
		return appendJSONString(dst, text), nil

	case KindText:
		text, ok := rawString(raw)
		if !ok {
			return nil, invalidValue(path, "debe ser un texto")
		}
		if strings.IndexByte(text, 0) >= 0 {
			return nil, unsafeProblem(path, "el texto trae el carácter nulo")
		}
		return appendJSONString(dst, text), nil

	case KindInteger, KindSmallint, KindBigint:
		number, ok := rawInteger(raw)
		if !ok {
			return nil, invalidValue(path, "debe ser un número entero, sin punto decimal ni exponente")
		}
		if column.Kind == KindInteger && (number < -1<<31 || number > 1<<31-1) {
			return nil, invalidValue(path, "no cabe en una columna integer")
		}
		if column.Kind == KindSmallint && (number < -1<<15 || number > 1<<15-1) {
			return nil, invalidValue(path, "no cabe en una columna smallint")
		}
		return strconv.AppendInt(dst, number, 10), nil

	case KindNumeric:
		text, ok := rawString(raw)
		if !ok {
			return nil, invalidValue(path, "debe ser un texto decimal exacto, no un número JSON")
		}
		if !ValidDecimal(text, column.Precision, column.Scale) {
			return nil, invalidValue(path, "no es un decimal válido para numeric("+
				strconv.Itoa(column.Precision)+","+strconv.Itoa(column.Scale)+")")
		}
		return appendJSONString(dst, NormalizeDecimal(text, column.Scale)), nil

	case KindBoolean:
		switch string(raw) {
		case "true", "false":
			return append(dst, raw...), nil
		}
		return nil, invalidValue(path, "debe ser true o false")

	case KindTimestamp:
		text, ok := rawString(raw)
		if !ok {
			return nil, invalidValue(path, "debe ser un instante en texto")
		}
		instant, ok := ParseInstant(text)
		if !ok {
			return nil, invalidValue(path, "debe ser un instante RFC 3339 en UTC terminado en «Z»")
		}
		return appendJSONString(dst, instant.Format(time.RFC3339Nano)), nil

	case KindDate:
		text, ok := rawString(raw)
		if !ok || !ValidDate(text) {
			return nil, invalidValue(path, "debe ser una fecha AAAA-MM-DD")
		}
		return appendJSONString(dst, text), nil

	case KindTime:
		text, ok := rawString(raw)
		if !ok || !ValidTimeOfDay(text) {
			return nil, invalidValue(path, "debe ser una hora hh:mm:ss")
		}
		return appendJSONString(dst, text), nil

	case KindJSON:
		return appendCanonicalJSON(dst, raw, path, depth+1)

	case KindTextArray:
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, invalidValue(path, "debe ser una lista de textos")
		}
		dst = append(dst, '[')
		for position, item := range items {
			text, ok := rawString(item)
			if !ok {
				return nil, invalidValue(path, "debe ser una lista de textos")
			}
			if strings.IndexByte(text, 0) >= 0 {
				return nil, unsafeProblem(path, "un texto trae el carácter nulo")
			}
			if position > 0 {
				dst = append(dst, ',')
			}
			dst = appendJSONString(dst, text)
		}
		return append(dst, ']'), nil

	case KindObjectList:
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, invalidValue(path, "debe ser una lista de objetos")
		}
		index := make(map[string]*Column, len(column.Fields))
		for position := range column.Fields {
			index[column.Fields[position].Name] = &column.Fields[position]
		}
		dst = append(dst, '[')
		for position, item := range items {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(item, &fields); err != nil || fields == nil {
				return nil, invalidValue(path, "debe ser una lista de objetos")
			}
			if position > 0 {
				dst = append(dst, ',')
			}
			itemPrefix := path + "[" + strconv.Itoa(position) + "]."
			var problem *RecordProblem
			dst, problem = checkObject(dst, column.Fields, index, fields, itemPrefix, depth+2)
			if problem != nil {
				return nil, problem
			}
		}
		return append(dst, ']'), nil

	case KindDecimalMap:
		var entries map[string]json.RawMessage
		if err := json.Unmarshal(raw, &entries); err != nil || entries == nil {
			return nil, invalidValue(path, "debe ser un objeto con textos decimales")
		}
		names := make([]string, 0, len(entries))
		for name := range entries {
			names = append(names, name)
		}
		sort.Strings(names)
		dst = append(dst, '{')
		for position, name := range names {
			text, ok := rawString(entries[name])
			// Una suma admite hasta 10 decimales (la mayor escala de AD-EL POS) y 30 enteros.
			if !ok || !ValidDecimal(text, 40, 10) {
				return nil, invalidValue(path+"."+name, "debe ser un texto decimal exacto")
			}
			if strings.IndexByte(name, 0) >= 0 {
				return nil, unsafeProblem(path, "el nombre de una clave trae el carácter nulo")
			}
			if position > 0 {
				dst = append(dst, ',')
			}
			dst = appendJSONString(dst, name)
			dst = append(dst, ':')
			dst = appendJSONString(dst, text)
		}
		return append(dst, '}'), nil
	}
	return nil, invalidValue(path, "tipo de columna desconocido")
}

// invalidValue arma el problema de un valor que no cumple su tipo.
func invalidValue(path string, message string) *RecordProblem {
	return &RecordProblem{Code: ProblemInvalidValue, Column: path, Message: "«" + path + "» " + message}
}

// unsafeProblem arma el problema de un contenido que la nube no guarda.
func unsafeProblem(path string, message string) *RecordProblem {
	return &RecordProblem{Code: ProblemUnsafeJSON, Column: path, Message: "«" + path + "»: " + message}
}

// appendCanonicalJSON agrega a dst la forma canónica de un valor JSON cualquiera (una columna
// jsonb, una columna desconocida o el «data» de un tipo desconocido): claves ordenadas y sin
// espacios. Rechaza lo que PostgreSQL no puede guardar en jsonb o lo que sería un abuso: el
// carácter nulo en un texto, más de 32 niveles y los números desmedidos.
func appendCanonicalJSON(dst []byte, raw json.RawMessage, path string, depth int) ([]byte, *RecordProblem) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, invalidValue(path, "no es JSON válido")
	}
	return appendCanonicalValue(dst, value, path, depth)
}

// appendCanonicalValue es la parte recursiva de appendCanonicalJSON.
func appendCanonicalValue(dst []byte, value any, path string, depth int) ([]byte, *RecordProblem) {
	if depth > maxDepth {
		return nil, unsafeProblem(path, "tiene más de 32 niveles")
	}
	switch typed := value.(type) {
	case nil:
		return append(dst, "null"...), nil
	case bool:
		if typed {
			return append(dst, "true"...), nil
		}
		return append(dst, "false"...), nil
	case json.Number:
		literal := typed.String()
		if !saneNumber(literal) {
			return nil, unsafeProblem(path, "trae un número desmedido")
		}
		return append(dst, literal...), nil
	case string:
		if strings.IndexByte(typed, 0) >= 0 {
			return nil, unsafeProblem(path, "un texto trae el carácter nulo")
		}
		return appendJSONString(dst, typed), nil
	case []any:
		dst = append(dst, '[')
		for position, item := range typed {
			if position > 0 {
				dst = append(dst, ',')
			}
			var problem *RecordProblem
			dst, problem = appendCanonicalValue(dst, item, path, depth+1)
			if problem != nil {
				return nil, problem
			}
		}
		return append(dst, ']'), nil
	case map[string]any:
		names := make([]string, 0, len(typed))
		for name := range typed {
			names = append(names, name)
		}
		sort.Strings(names)
		dst = append(dst, '{')
		for position, name := range names {
			if strings.IndexByte(name, 0) >= 0 {
				return nil, unsafeProblem(path, "el nombre de una clave trae el carácter nulo")
			}
			if position > 0 {
				dst = append(dst, ',')
			}
			dst = appendJSONString(dst, name)
			dst = append(dst, ':')
			var problem *RecordProblem
			dst, problem = appendCanonicalValue(dst, typed[name], path, depth+1)
			if problem != nil {
				return nil, problem
			}
		}
		return append(dst, '}'), nil
	}
	return nil, invalidValue(path, "no es JSON válido")
}

// saneNumber dice si un número JSON dentro de un valor jsonb tiene un tamaño razonable: como
// máximo 64 caracteres y un exponente de hasta 3 dígitos.
func saneNumber(literal string) bool {
	if len(literal) > 64 {
		return false
	}
	position := strings.IndexAny(literal, "eE")
	if position < 0 {
		return true
	}
	exponent := strings.TrimLeft(literal[position+1:], "+-")
	return len(exponent) <= 3
}

// appendJSONString agrega a dst un texto como cadena JSON. Escapa solo lo que JSON exige: las
// comillas, la diagonal invertida y los caracteres de control. Lo demás va tal cual, en UTF-8.
func appendJSONString(dst []byte, text string) []byte {
	const hexDigits = "0123456789abcdef"
	dst = append(dst, '"')
	start := 0
	for position := 0; position < len(text); position++ {
		char := text[position]
		if char >= 0x20 && char != '"' && char != '\\' {
			continue
		}
		dst = append(dst, text[start:position]...)
		switch char {
		case '"':
			dst = append(dst, '\\', '"')
		case '\\':
			dst = append(dst, '\\', '\\')
		case '\n':
			dst = append(dst, '\\', 'n')
		case '\r':
			dst = append(dst, '\\', 'r')
		case '\t':
			dst = append(dst, '\\', 't')
		default:
			dst = append(dst, '\\', 'u', '0', '0', hexDigits[char>>4], hexDigits[char&0x0f])
		}
		start = position + 1
	}
	dst = append(dst, text[start:]...)
	return append(dst, '"')
}
