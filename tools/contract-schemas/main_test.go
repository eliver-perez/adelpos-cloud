package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// repositoryRoot es la raíz del repositorio vista desde este paquete.
const repositoryRoot = "../.."

// TestParseAnnexHandlesPgDumpForms comprueba las formas de pg_dump que complican la lectura:
// un nombre entre comillas, un CHECK de varias líneas con paréntesis, una columna con un
// «IS NOT NULL» dentro de una expresión y la llave primaria escrita aparte.
func TestParseAnnexHandlesPgDumpForms(t *testing.T) {
	document := `
CREATE TABLE app.sample (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    "position" integer NOT NULL,
    amount numeric(18,2) DEFAULT 0 NOT NULL,
    note text,
    flagged boolean GENERATED ALWAYS AS ((note IS NOT NULL)) STORED,
    happened_at timestamp with time zone DEFAULT now() NOT NULL,
    cutoff time without time zone,
    tags text[] DEFAULT '{}'::text[] NOT NULL,
    CONSTRAINT sample_check CHECK (
CASE
    WHEN (note IS NOT NULL) THEN (amount > (0)::numeric)
    ELSE true
END),
    CONSTRAINT sample_position_check CHECK (("position" > 0))
);

ALTER TABLE ONLY app.sample
    ADD CONSTRAINT sample_pkey PRIMARY KEY (id, "position");
`
	tables, err := parseAnnex(document)
	if err != nil {
		t.Fatal(err)
	}
	table := tables["sample"]
	if table == nil {
		t.Fatal("no se leyó la tabla sample")
	}
	want := []annexColumn{
		{Name: "id", Type: "uuid", NotNull: true},
		{Name: "position", Type: "integer", NotNull: true},
		{Name: "amount", Type: "numeric(18,2)", NotNull: true},
		{Name: "note", Type: "text", NotNull: false},
		{Name: "flagged", Type: "boolean", NotNull: false},
		{Name: "happened_at", Type: "timestamp with time zone", NotNull: true},
		{Name: "cutoff", Type: "time without time zone", NotNull: false},
		{Name: "tags", Type: "text[]", NotNull: true},
	}
	if len(table.Columns) != len(want) {
		t.Fatalf("columnas leídas: %d, esperadas: %d (%+v)", len(table.Columns), len(want), table.Columns)
	}
	for position, column := range want {
		if table.Columns[position] != column {
			t.Errorf("columna %d: %+v, esperada: %+v", position, table.Columns[position], column)
		}
	}
	if len(table.PrimaryKey) != 2 || table.PrimaryKey[0] != "id" || table.PrimaryKey[1] != "position" {
		t.Errorf("llave primaria: %v", table.PrimaryKey)
	}
}

// TestParseAnnexRejectsUnknownType comprueba que un tipo de PostgreSQL que el contrato no sabe
// convertir detiene la generación, en lugar de producir un esquema equivocado.
func TestParseAnnexRejectsUnknownType(t *testing.T) {
	document := "CREATE TABLE app.sample (\n    id uuid NOT NULL,\n    shape point\n);\n"
	if _, err := parseAnnex(document); err == nil {
		t.Fatal("se esperaba un error por el tipo «point»")
	}
}

// TestGeneratedFilesAreCurrent comprueba que los archivos generados que están en el
// repositorio son exactamente los que salen del anexo A y de la lista de tipos. Si el anexo
// o la lista cambian y no se regenera, esta prueba falla.
func TestGeneratedFilesAreCurrent(t *testing.T) {
	files, err := generate(repositoryRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(typeSpecs)+3 {
		t.Fatalf("archivos generados: %d, esperados: %d", len(files), len(typeSpecs)+3)
	}
	for path, content := range files {
		current, err := os.ReadFile(filepath.Join(repositoryRoot, path))
		if err != nil {
			t.Errorf("%s: falta el archivo generado (ejecuta: go run ./tools/contract-schemas)", path)
			continue
		}
		if !bytes.Equal(current, content) {
			t.Errorf("%s: no está al día (ejecuta: go run ./tools/contract-schemas)", path)
		}
	}
	stale, err := writeOrCheck(repositoryRoot, files, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) != 0 {
		t.Errorf("archivos que no están al día: %v", stale)
	}
}

// TestSpecCoversTheContract comprueba las cuentas del contrato: 55 tipos, de los cuales 52
// copian una tabla y 3 los arma el punto de venta.
func TestSpecCoversTheContract(t *testing.T) {
	tables, assembled := 0, 0
	for _, spec := range typeSpecs {
		if spec.Table == "" {
			assembled++
		} else {
			tables++
		}
	}
	if tables != 52 || assembled != 3 {
		t.Errorf("tipos que copian una tabla: %d (esperados 52); armados: %d (esperados 3)", tables, assembled)
	}
}

// TestSourceSaysTheCheckedSchema comprueba que los archivos generados dicen contra qué esquema
// de AD-EL POS se comprobaron las columnas (el 32) y de cuál se extrajo el anexo A (el 31).
func TestSourceSaysTheCheckedSchema(t *testing.T) {
	if posSchemaVersion != 32 || annexSchemaVersion != 31 {
		t.Fatalf("esquema comprobado: %d (esperado 32); esquema del anexo: %d (esperado 31)",
			posSchemaVersion, annexSchemaVersion)
	}
	files, err := generate(repositoryRoot)
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{
		filepath.Join(schemasDir, "record-types.json"):                          `"pos_schema_version": 32`,
		filepath.Join(schemasDir, "annex-columns.json"):                         "no cambian en el esquema 32",
		filepath.Join(recordSchemasDir, "restaurant_accounts.schema.json"):      "esquema 32",
		filepath.Join(recordSchemasDir, "restaurant_item_versions.schema.json"): "esquema 32",
		generatedGoPath: "const POSSchemaVersion = 32",
	}
	for path, wanted := range checks {
		if !bytes.Contains(files[path], []byte(wanted)) {
			t.Errorf("%s no dice «%s»", path, wanted)
		}
	}
}

// TestNewTypesTravelWithoutTheirFreeText comprueba los dos tipos que se agregaron en la
// candidata 2: viajan solo con las columnas del contrato, y nunca con las que traen texto
// libre o el documento completo (request y snapshot).
func TestNewTypesTravelWithoutTheirFreeText(t *testing.T) {
	document, err := os.ReadFile(filepath.Join(repositoryRoot, annexPath))
	if err != nil {
		t.Fatal(err)
	}
	tables, err := parseAnnex(string(document))
	if err != nil {
		t.Fatal(err)
	}
	types, err := resolveTypes(tables)
	if err != nil {
		t.Fatal(err)
	}
	wanted := map[string]struct {
		columns  []string
		excluded []string
	}{
		"restaurant_item_versions": {
			columns:  []string{"id", "item_id", "version", "quote_line", "created_at"},
			excluded: []string{"order_id", "request", "author_id", "device_id", "tax_rate"},
		},
		"cash_shift_reports": {
			columns: []string{"id", "shift_id", "kind", "sequence", "previous_report_id", "covered_from",
				"covered_to", "created_by", "device_id", "operation_id", "created_at"},
			excluded: []string{"snapshot"},
		},
	}
	found := 0
	for _, resolved := range types {
		expected, isNew := wanted[resolved.Spec.Name]
		if !isNew {
			continue
		}
		found++
		if resolved.Spec.Mutable {
			t.Errorf("%s: debe ser de los que solo se agregan", resolved.Spec.Name)
		}
		var names []string
		for _, current := range resolved.Columns {
			names = append(names, current.Name)
		}
		if !equalStrings(names, expected.columns) {
			t.Errorf("%s: columnas %v, esperadas %v", resolved.Spec.Name, names, expected.columns)
		}
		if !equalStrings(resolved.Excluded, expected.excluded) {
			t.Errorf("%s: excluidas %v, esperadas %v", resolved.Spec.Name, resolved.Excluded, expected.excluded)
		}
	}
	if found != len(wanted) {
		t.Errorf("tipos nuevos encontrados: %d, esperados: %d", found, len(wanted))
	}
}

// equalStrings dice si dos listas de textos son iguales, en el mismo orden.
func equalStrings(left []string, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for position := range left {
		if left[position] != right[position] {
			return false
		}
	}
	return true
}

// TestForbiddenColumns comprueba la regla de columnas prohibidas.
func TestForbiddenColumns(t *testing.T) {
	for _, name := range []string{"password_hash", "pin_hash", "secret_hash", "PIN_HASH", "api_token", "client_secret", "initial_password"} {
		if !forbiddenColumn(name) {
			t.Errorf("%s debería estar prohibida", name)
		}
	}
	for _, name := range []string{"id", "pin_set_at", "keyboard_mode", "reference", "customer_name", "phone"} {
		if forbiddenColumn(name) {
			t.Errorf("%s no debería estar prohibida", name)
		}
	}
}
