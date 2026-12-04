package cloudcontract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// schemasDir es la carpeta de los JSON Schemas del contrato, vista desde este paquete.
const schemasDir = "../schemas"

// annexFile es la forma de schemas/annex-columns.json: las columnas extraídas del anexo A.
type annexFile struct {
	Tables []struct {
		Table      string   `json:"table"`
		PrimaryKey []string `json:"primary_key"`
		Columns    []struct {
			Name    string `json:"name"`
			Type    string `json:"type"`
			NotNull bool   `json:"not_null"`
		} `json:"columns"`
	} `json:"tables"`
}

// schemaFile es la parte de un JSON Schema de registro que se compara.
type schemaFile struct {
	Title      string                     `json:"title"`
	Type       string                     `json:"type"`
	Required   []string                   `json:"required"`
	Properties map[string]json.RawMessage `json:"properties"`
}

// readJSON lee un archivo JSON de la carpeta de esquemas.
func readJSON(t *testing.T, name string, target any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(schemasDir, name))
	if err != nil {
		t.Fatalf("no se pudo leer %s: %v", name, err)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatalf("%s no es JSON válido: %v", name, err)
	}
}

// postgresType devuelve el tipo de PostgreSQL de una columna del registro de tipos, escrito
// como en el anexo A.
func postgresType(column Column) string {
	switch column.Kind {
	case KindNumeric:
		return "numeric(" + strconv.Itoa(column.Precision) + "," + strconv.Itoa(column.Scale) + ")"
	case KindTimestamp:
		return "timestamp with time zone"
	case KindTime:
		return "time without time zone"
	}
	return string(column.Kind)
}

// TestOneSchemaPerRecordType comprueba que hay exactamente un JSON Schema por cada tipo de
// registro del contrato, y ninguno de más.
func TestOneSchemaPerRecordType(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(schemasDir, "records"))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, entry := range entries {
		found = append(found, strings.TrimSuffix(entry.Name(), ".schema.json"))
	}
	var want []string
	for _, recordType := range RecordTypes() {
		want = append(want, recordType.Name)
	}
	sort.Strings(found)
	sort.Strings(want)
	if !reflect.DeepEqual(found, want) {
		t.Fatalf("esquemas en schemas/records: %v\ntipos del contrato: %v", found, want)
	}
	if len(want) != 55 {
		t.Errorf("tipos del contrato: %d, esperados: 55", len(want))
	}
}

// TestSchemasMatchAnnexColumns comprueba, contra la lista de columnas extraída del anexo A
// (schemas/annex-columns.json), que cada tipo que copia una tabla coincide con ella:
//
//   - cada columna que viaja existe en la tabla, con el mismo tipo y la misma obligatoriedad;
//   - cada columna de la tabla viaja o está en la lista de excluidas, nunca las dos cosas;
//   - un tipo «all» no excluye ninguna;
//   - el JSON Schema del tipo tiene exactamente esas columnas, y como obligatorias las NOT NULL;
//   - ninguna columna que viaja está prohibida.
func TestSchemasMatchAnnexColumns(t *testing.T) {
	var annex annexFile
	readJSON(t, "annex-columns.json", &annex)
	tables := map[string]int{}
	for position, table := range annex.Tables {
		tables[table.Table] = position
	}

	for _, recordType := range RecordTypes() {
		var schema schemaFile
		readJSON(t, filepath.Join("records", recordType.Name+".schema.json"), &schema)
		if schema.Title != recordType.Name || schema.Type != "object" {
			t.Errorf("%s: el esquema tiene title %q y type %q", recordType.Name, schema.Title, schema.Type)
		}

		// El esquema y el registro de tipos deben tener las mismas columnas.
		var required []string
		for _, column := range recordType.Columns {
			if _, present := schema.Properties[column.Name]; !present {
				t.Errorf("%s: la columna %s no está en el esquema", recordType.Name, column.Name)
			}
			if !column.Nullable {
				required = append(required, column.Name)
			}
			if ForbiddenColumn(column.Name) {
				t.Errorf("%s: la columna %s está prohibida y viaja", recordType.Name, column.Name)
			}
		}
		if len(schema.Properties) != len(recordType.Columns) {
			t.Errorf("%s: el esquema tiene %d columnas y el registro de tipos %d",
				recordType.Name, len(schema.Properties), len(recordType.Columns))
		}
		if !reflect.DeepEqual(schema.Required, required) {
			t.Errorf("%s: required del esquema: %v; columnas NOT NULL: %v", recordType.Name, schema.Required, required)
		}

		if recordType.Table == "" {
			if recordType.ColumnsRule != ColumnsContract {
				t.Errorf("%s: un tipo sin tabla debe ser «contract»", recordType.Name)
			}
			continue
		}

		position, found := tables[recordType.Table]
		if !found {
			t.Errorf("%s: la tabla %s no está en annex-columns.json", recordType.Name, recordType.Table)
			continue
		}
		table := annex.Tables[position]
		excluded := map[string]bool{}
		for _, name := range recordType.Excluded {
			excluded[name] = true
		}
		if recordType.ColumnsRule == ColumnsAll && len(excluded) != 0 {
			t.Errorf("%s: es «all» pero excluye %v", recordType.Name, recordType.Excluded)
		}
		travelling := 0
		for _, annexColumn := range table.Columns {
			column := recordType.Column(annexColumn.Name)
			switch {
			case column == nil && !excluded[annexColumn.Name]:
				t.Errorf("%s: la columna %s del anexo A ni viaja ni está excluida", recordType.Name, annexColumn.Name)
			case column != nil && excluded[annexColumn.Name]:
				t.Errorf("%s: la columna %s viaja y está excluida", recordType.Name, annexColumn.Name)
			case column != nil:
				travelling++
				if postgresType(*column) != annexColumn.Type {
					t.Errorf("%s.%s: tipo %s; en el anexo A: %s",
						recordType.Name, annexColumn.Name, postgresType(*column), annexColumn.Type)
				}
				if column.Nullable == annexColumn.NotNull {
					t.Errorf("%s.%s: nullable=%t; en el anexo A NOT NULL=%t",
						recordType.Name, annexColumn.Name, column.Nullable, annexColumn.NotNull)
				}
			}
		}
		if travelling != len(recordType.Columns) {
			t.Errorf("%s: viajan %d columnas, pero solo %d están en el anexo A",
				recordType.Name, len(recordType.Columns), travelling)
		}
	}
}

// TestSensitiveColumnsNeverTravel comprueba que las columnas con secretos que sí existen en
// AD-EL POS están excluidas de sus tipos.
func TestSensitiveColumnsNeverTravel(t *testing.T) {
	sensitive := map[string][]string{
		"users":   {"password_hash", "pin_hash"},
		"devices": {"secret_hash"},
	}
	for name, columns := range sensitive {
		recordType := LookupRecordType(name)
		if recordType == nil {
			t.Fatalf("falta el tipo %s", name)
		}
		for _, column := range columns {
			if recordType.Column(column) != nil {
				t.Errorf("%s.%s viaja y no debe", name, column)
			}
			found := false
			for _, excluded := range recordType.Excluded {
				found = found || excluded == column
			}
			if !found {
				t.Errorf("%s.%s debería estar en la lista de excluidas", name, column)
			}
		}
	}
}
