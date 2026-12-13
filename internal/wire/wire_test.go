package wire

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	cloudcontract "adelpos.example/cloud-contract"
)

// Estas pruebas comparan las respuestas del servicio con las que espera el cliente de
// referencia del contrato: si alguien agrega, quita o renombra un campo en un lado y no en
// el otro, fallan.

// strictDecode decodifica sin aceptar campos que el destino no conozca.
func strictDecode(t *testing.T, what string, value any, target any) {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("%s: no se pudo escribir: %v", what, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		t.Errorf("%s: el cliente de referencia no reconoce la respuesta del servicio: %v\n%s", what, err, encoded)
	}
}

// text devuelve un puntero a un texto.
func text(value string) *string { return &value }

// sample son valores de muestra para armar las respuestas.
var (
	sampleRevision = int64(3)
	sampleLink     = Link{LinkID: "l", BranchName: "Centro", AccountName: "Restaurante X", LinkedAt: "2026-12-01T18:00:00.000000Z"}
	sampleCloud    = Cloud{
		Active: true, Reason: "active", LicenseID: "10000000-0000-4000-8000-000000000101", LicenseRevision: &sampleRevision,
		Until: text("2026-12-16T06:30:00.000000Z"), GraceEndsAt: text("2026-12-21T06:30:00.000000Z"), EvaluatedAt: "2026-12-01T18:00:00.000000Z",
	}
	sampleData = Data{
		Epoch: text("epoca-1"),
		Streams: Streams{
			Live:    LiveStream{LastSequence: 4, LastBatchAt: text("2026-12-01T18:00:00.000000Z")},
			History: HistoryStream{LastSequence: 400, LastBatchAt: text("2026-12-01T17:00:00.000000Z"), Complete: true, SentRecords: 2000000, TotalRecords: 2000000},
		},
		LegacyBatchesComplete: []string{"7b048224-4b5b-4566-88d9-7aef0ca6ab91"},
		QuarantinedRecords:    2,
		MissingAfterRestore:   1,
	}
	sampleClock = Clock{POSTime: "2026-12-01T18:00:00.000000Z", ServerTime: "2026-12-01T18:00:01.000000Z", SkewSeconds: -1}
)

// TestResponsesMatchTheReferenceClient comprueba cada respuesta contra el cliente de referencia.
func TestResponsesMatchTheReferenceClient(t *testing.T) {
	const serverTime = "2026-12-01T18:00:01.000000Z"

	strictDecode(t, "desafío",
		Challenge{ChallengeID: "c", Nonce: "n", ExpiresAt: serverTime, ServerTime: serverTime}, &cloudcontract.Challenge{})
	strictDecode(t, "vinculación",
		LinkResponse{Link: sampleLink, Cloud: sampleCloud, Data: sampleData, Clock: sampleClock, ServerTime: serverTime},
		&cloudcontract.LinkResponse{})
	strictDecode(t, "vinculación automática",
		AutoLinkResponseFrom(&LinkResponse{Link: sampleLink, Cloud: sampleCloud, Data: sampleData, Clock: sampleClock, ServerTime: serverTime}, "b"),
		&cloudcontract.AutoLinkResponse{})
	strictDecode(t, "destino de la consulta",
		AutoLinkTarget{BranchID: "b", AccountName: "Restaurante X", BranchName: "Centro"}, &cloudcontract.AutoLinkTarget{})
	strictDecode(t, "estado",
		StatusResponse{Link: sampleLink, Cloud: sampleCloud, Data: sampleData, LastContactAt: text(serverTime), Clock: sampleClock, ServerTime: serverTime},
		&cloudcontract.StatusResponse{})
	strictDecode(t, "licencia",
		LicenseResponse{License: LicenseResult{LicenseID: "x", LicenseRevision: 3, Changed: true}, Cloud: sampleCloud, Clock: sampleClock, ServerTime: serverTime},
		&cloudcontract.LicenseResponse{})
	strictDecode(t, "lote",
		BatchResponse{
			Stream: "live", AcceptedSequence: 5, Records: RecordCounts{Applied: 1, Unchanged: 2, Quarantined: 3},
			Checkpoints: []CheckpointResult{{ID: "k", Result: "match"}}, Cloud: sampleCloud, Data: sampleData, Clock: sampleClock, ServerTime: serverTime,
		},
		&cloudcontract.BatchResponse{})
	strictDecode(t, "desvinculación",
		UnlinkResponse{Unlinked: true, UnlinkedAt: serverTime, ServerTime: serverTime}, &cloudcontract.UnlinkResponse{})
}

// TestReferenceClientFieldsAreAllSent comprueba el sentido contrario: todo campo que el
// cliente de referencia espera viene en la respuesta del servicio.
func TestReferenceClientFieldsAreAllSent(t *testing.T) {
	pairs := []struct {
		name      string
		service   any
		reference any
	}{
		{"desafío", Challenge{}, cloudcontract.Challenge{}},
		{"vinculación", LinkResponse{}, cloudcontract.LinkResponse{}},
		{"vinculación automática", AutoLinkResponse{}, cloudcontract.AutoLinkResponse{}},
		{"destino de la consulta", AutoLinkTarget{}, cloudcontract.AutoLinkTarget{}},
		{"estado", StatusResponse{}, cloudcontract.StatusResponse{}},
		{"licencia", LicenseResponse{}, cloudcontract.LicenseResponse{}},
		{"lote", BatchResponse{}, cloudcontract.BatchResponse{}},
		{"desvinculación", UnlinkResponse{}, cloudcontract.UnlinkResponse{}},
	}
	for _, pair := range pairs {
		sent := fieldPaths(t, pair.service)
		// El cliente de referencia usa una sola forma para los dos flujos: los campos del
		// avance de la carga inicial solo vienen en «history».
		for _, path := range fieldPaths(t, pair.reference) {
			if path == "data.streams.live.complete" || path == "data.streams.live.sent_records" || path == "data.streams.live.total_records" {
				continue
			}
			if !contains(sent, path) {
				t.Errorf("%s: el cliente de referencia espera «%s» y el servicio no lo envía", pair.name, path)
			}
		}
	}
}

// fieldPaths devuelve las rutas de todos los campos de un valor al escribirlo en JSON.
func fieldPaths(t *testing.T, value any) []string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var decoded any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	var paths []string
	var walk func(prefix string, current any)
	walk = func(prefix string, current any) {
		// Los elementos de una lista comparten la ruta de la lista.
		if list, isList := current.([]any); isList {
			for _, item := range list {
				walk(prefix, item)
			}
			return
		}
		object, isObject := current.(map[string]any)
		if !isObject {
			return
		}
		for key, inner := range object {
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			if !contains(paths, path) {
				paths = append(paths, path)
			}
			walk(path, inner)
		}
	}
	walk("", decoded)
	return paths
}

// contains dice si una lista tiene un texto.
func contains(list []string, wanted string) bool {
	for _, item := range list {
		if item == wanted {
			return true
		}
	}
	return false
}

// TestEmptyValuesTravelAsTheContractSays comprueba los casos vacíos: antes del primer lote,
// «epoch» es null, las listas son listas vacías (nunca null) y los detalles de un error son
// un objeto.
func TestEmptyValuesTravelAsTheContractSays(t *testing.T) {
	encoded, err := json.Marshal(Data{LegacyBatchesComplete: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"epoch":null,"streams":{"live":{"last_sequence":0,"last_batch_at":null},` +
		`"history":{"last_sequence":0,"last_batch_at":null,"complete":false,"sent_records":0,"total_records":0}},` +
		`"legacy_batches_complete":[],"quarantined_records":0,"missing_after_restore":0}`
	if string(encoded) != want {
		t.Errorf("datos vacíos:\n  %s\nesperado:\n  %s", encoded, want)
	}

	encoded, err = json.Marshal(Cloud{Reason: "license_missing", LicenseID: "x", EvaluatedAt: "t"})
	if err != nil {
		t.Fatal(err)
	}
	want = `{"active":false,"reason":"license_missing","license_id":"x","license_revision":null,"until":null,"grace_ends_at":null,"evaluated_at":"t"}`
	if string(encoded) != want {
		t.Errorf("cloud sin licencia:\n  %s\nesperado:\n  %s", encoded, want)
	}

	encoded, err = json.Marshal(ErrorResponse{Error: ErrorDetail{Code: "not_found", Message: "m", Details: map[string]any{}}, ServerTime: "t"})
	if err != nil {
		t.Fatal(err)
	}
	want = `{"error":{"code":"not_found","message":"m","retryable":false,"details":{}},"server_time":"t"}`
	if string(encoded) != want {
		t.Errorf("error:\n  %s\nesperado:\n  %s", encoded, want)
	}
}

// schemaNode es la parte de un JSON Schema que leen estas pruebas.
type schemaNode struct {
	Ref        string                 `json:"$ref"`
	Required   []string               `json:"required"`
	Properties map[string]*schemaNode `json:"properties"`
	Items      *schemaNode            `json:"items"`
	Defs       map[string]*schemaNode `json:"$defs"`
}

// loadSchema lee un esquema de contracts/v1/schemas/.
func loadSchema(t *testing.T, name string) *schemaNode {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "contracts", "v1", "schemas", name))
	if err != nil {
		t.Fatalf("no se pudo leer el esquema: %v", err)
	}
	schema := &schemaNode{}
	if err := json.Unmarshal(content, schema); err != nil {
		t.Fatalf("%s no es JSON válido: %v", name, err)
	}
	return schema
}

// schemaPaths devuelve las rutas de todas las propiedades que declara un esquema, siguiendo
// sus referencias internas («#/$defs/…») y los elementos de sus listas. De paso comprueba que
// cada objeto declare como obligatorias todas sus propiedades: el servicio siempre las envía
// todas, y null cuando no hay valor.
func schemaPaths(t *testing.T, root *schemaNode, node *schemaNode, prefix string) []string {
	t.Helper()
	if node == nil {
		return nil
	}
	if node.Ref != "" {
		name := strings.TrimPrefix(node.Ref, "#/$defs/")
		target, found := root.Defs[name]
		if name == node.Ref || !found {
			t.Fatalf("«%s»: no se puede seguir la referencia %s", prefix, node.Ref)
		}
		node = target
	}
	if node.Items != nil {
		return schemaPaths(t, root, node.Items, prefix)
	}
	var paths []string
	var names []string
	for name, property := range node.Properties {
		names = append(names, name)
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		paths = append(paths, path)
		paths = append(paths, schemaPaths(t, root, property, path)...)
	}
	required := append([]string(nil), node.Required...)
	sort.Strings(names)
	sort.Strings(required)
	if strings.Join(names, ",") != strings.Join(required, ",") {
		where := prefix
		if where == "" {
			where = "(raíz)"
		}
		t.Errorf("%s: el esquema declara las propiedades [%s] y como obligatorias [%s]; deben ser las mismas",
			where, strings.Join(names, ", "), strings.Join(required, ", "))
	}
	return paths
}

// TestResponsesMatchTheSchemas compara las respuestas del servicio con los esquemas del
// contrato (contracts/v1/schemas/): cada campo que el servicio envía está en su esquema, y
// cada propiedad del esquema viene en la respuesta. Si alguien agrega, quita o renombra un
// campo en un lado y no en el otro, falla.
func TestResponsesMatchTheSchemas(t *testing.T) {
	responses := loadSchema(t, "responses.schema.json")
	cases := []struct {
		definition string
		service    any
	}{
		{"Health", Health{}},
		{"Challenge", Challenge{}},
		{"LinkResponse", LinkResponse{}},
		{"AutoLinkResponse", AutoLinkResponse{}},
		{"AutoLinkTarget", AutoLinkTarget{}},
		{"StatusResponse", StatusResponse{}},
		{"LicenseResponse", LicenseResponse{}},
		{"BatchResponse", BatchResponse{Checkpoints: []CheckpointResult{{}}}},
		{"UnlinkResponse", UnlinkResponse{}},
	}
	for _, current := range cases {
		definition, found := responses.Defs[current.definition]
		if !found {
			t.Errorf("responses.schema.json no tiene la definición %s", current.definition)
			continue
		}
		comparePaths(t, "responses.schema.json#/$defs/"+current.definition,
			schemaPaths(t, responses, definition, ""), fieldPaths(t, current.service))
	}

	failure := loadSchema(t, "error.schema.json")
	comparePaths(t, "error.schema.json", schemaPaths(t, failure, failure, ""), fieldPaths(t, ErrorResponse{}))
}

// comparePaths exige que el esquema y el servicio tengan exactamente los mismos campos.
func comparePaths(t *testing.T, schemaName string, declared []string, sent []string) {
	t.Helper()
	if len(declared) == 0 {
		t.Errorf("%s no declara ninguna propiedad", schemaName)
	}
	for _, path := range sent {
		if !contains(declared, path) {
			t.Errorf("%s: el servicio envía «%s» y el esquema no lo declara", schemaName, path)
		}
	}
	for _, path := range declared {
		if !contains(sent, path) {
			t.Errorf("%s: el esquema declara «%s» y el servicio no lo envía", schemaName, path)
		}
	}
}
