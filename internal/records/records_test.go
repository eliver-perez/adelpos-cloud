package records

import (
	"encoding/json"
	"strings"
	"testing"

	cloudcontract "adelpos.example/cloud-contract"
)

// record arma un registro de lote con el contenido dado.
func record(recordType string, id string, version int64, deleted bool, data string) *cloudcontract.Record {
	current := &cloudcontract.Record{Type: recordType, ID: id, Version: version, Deleted: deleted}
	if data != "" {
		current.Data = json.RawMessage(data)
	}
	return current
}

const roleID = "330bfccc-0581-4309-880b-dbe41d419e98"

// TestCheckValidRecord comprueba que un registro válido queda listo para guardarse, con su
// contenido canónico y su huella.
func TestCheckValidRecord(t *testing.T) {
	row, rejected := Check(record("roles", roleID, 3, false, `{"name":"Mesero","id":"`+roleID+`","code":"role_1"}`))
	if rejected != nil {
		t.Fatalf("un registro válido se rechazó: %+v", rejected)
	}
	if row.Type != "roles" || row.ID != roleID || row.Version != 3 || row.Deleted || !row.KnownType {
		t.Errorf("registro mal armado: %+v", row)
	}
	if len(row.ContentSHA256) != 64 || row.ContentSHA256 != cloudcontract.SHA256Hex(row.Data) {
		t.Errorf("la huella no es el SHA-256 del contenido canónico: %s", row.ContentSHA256)
	}

	// El orden de las claves y los espacios no cambian el contenido canónico.
	other, rejected := Check(record("roles", roleID, 3, false, `{ "code": "role_1", "id": "`+roleID+`", "name": "Mesero" }`))
	if rejected != nil || other.ContentSHA256 != row.ContentSHA256 {
		t.Errorf("dos formas del mismo contenido debían tener la misma huella")
	}
	// Un contenido distinto, sí.
	changed, rejected := Check(record("roles", roleID, 3, false, `{"name":"Cajero","id":"`+roleID+`","code":"role_1"}`))
	if rejected != nil || changed.ContentSHA256 == row.ContentSHA256 {
		t.Errorf("un contenido distinto debía tener otra huella")
	}
}

// TestCheckDeletedAndUnknown comprueba los registros borrados y los de un tipo que el
// contrato no conoce.
func TestCheckDeletedAndUnknown(t *testing.T) {
	row, rejected := Check(record("roles", roleID, 4, true, ""))
	if rejected != nil {
		t.Fatalf("un borrado se rechazó: %+v", rejected)
	}
	if !row.Deleted || row.Data != nil || row.ContentSHA256 != "" {
		t.Errorf("un borrado no lleva contenido: %+v", row)
	}

	row, rejected = Check(record("future_table", "x-1", 1, false, `{"b":2,"a":1}`))
	if rejected != nil {
		t.Fatalf("un tipo desconocido se rechazó: %+v", rejected)
	}
	if row.KnownType || string(row.Data) != `{"a":1,"b":2}` {
		t.Errorf("un tipo desconocido se guarda sin validar, en forma canónica: %+v %s", row, row.Data)
	}
}

// TestCheckRejectedRecord comprueba qué se guarda de un registro que va a cuarentena.
func TestCheckRejectedRecord(t *testing.T) {
	// Falta una columna obligatoria: se guarda el contenido original para revisarlo.
	raw := `{"id":"` + roleID + `","code":"role_1"}`
	_, rejected := Check(record("roles", roleID, 1, false, raw))
	if rejected == nil {
		t.Fatal("un registro sin una columna obligatoria debía rechazarse")
	}
	if rejected.Problem != "missing_column" || rejected.Column != "name" || rejected.Message == "" {
		t.Errorf("rechazo inesperado: %+v", rejected)
	}
	if rejected.Type != "roles" || rejected.ID != roleID || rejected.Version != 1 || string(rejected.Raw) != raw {
		t.Errorf("el rechazo debía conservar el registro original: %+v", rejected)
	}
	if rejected.Forbidden {
		t.Error("un registro sin columnas prohibidas no debía marcarse")
	}

	// Una columna prohibida: el contenido original nunca se guarda.
	_, rejected = Check(record("roles", roleID, 1, false, `{"id":"`+roleID+`","code":"role_1","name":"Mesero","password_hash":"valor-que-no-debe-salir"}`))
	if rejected == nil || rejected.Problem != "forbidden_column" {
		t.Fatalf("una columna prohibida debía rechazarse: %+v", rejected)
	}
	if rejected.Raw != nil {
		t.Error("el contenido de un registro con una columna prohibida no debe guardarse")
	}
	if !rejected.Forbidden {
		t.Error("un registro con una columna prohibida debía marcarse: el lote original tampoco se guarda")
	}
	if strings.Contains(rejected.Message, "valor-que-no-debe-salir") {
		t.Error("el mensaje del rechazo no debe repetir el valor de la columna prohibida")
	}

	// Rechazado por otro motivo (un pago solo se agrega: su versión debe ser 1), pero trae
	// además una columna prohibida: tampoco se guarda, y también se marca.
	_, rejected = Check(record("payments", roleID, 2, false, `{"id":"`+roleID+`","PIN_Hash":"valor-que-no-debe-salir"}`))
	if rejected == nil || rejected.Problem != "append_only_version" {
		t.Fatalf("un pago con versión 2 debía rechazarse por su versión: %+v", rejected)
	}
	if rejected.Raw != nil || !rejected.Forbidden {
		t.Errorf("un rechazo con una columna prohibida no debía conservar el contenido: %+v", rejected)
	}
}

// TestSafeRaw comprueba cuándo se conserva el contenido original de un registro rechazado, y
// cuándo se avisa que trae una columna prohibida.
func TestSafeRaw(t *testing.T) {
	if got, forbidden := safeRaw(json.RawMessage(`{"name":"Mesero"}`)); string(got) != `{"name":"Mesero"}` || forbidden {
		t.Errorf("un contenido normal debía conservarse: %s (prohibida: %v)", got, forbidden)
	}
	withForbidden := []string{
		`{"password_hash":"x"}`, `{"pin_hash":"x"}`, `{"name":"a","token_hash":"x"}`, `{"secret":"x"}`,
		`{"name":"a","API_KEY":"x"}`,
	}
	for _, data := range withForbidden {
		got, forbidden := safeRaw(json.RawMessage(data))
		if got != nil || !forbidden {
			t.Errorf("%s trae una columna prohibida: no debía conservarse y debía avisarse", data)
		}
		if !HasForbiddenColumn(json.RawMessage(data)) {
			t.Errorf("%s trae una columna prohibida", data)
		}
	}
	// La regla es de las columnas del primer nivel: un valor que diga «password», o una clave
	// dentro de otro objeto, no cuentan.
	withoutForbidden := []string{`{"name":"password"}`, `{"notes":"el token es 123"}`, `{"extra":{"password":"x"}}`}
	for _, data := range withoutForbidden {
		got, forbidden := safeRaw(json.RawMessage(data))
		if string(got) != data || forbidden || HasForbiddenColumn(json.RawMessage(data)) {
			t.Errorf("%s no trae columnas prohibidas en su primer nivel", data)
		}
	}
	notObjects := []string{"", `"texto"`, `[1,2]`, `5`, `{`}
	for _, data := range notObjects {
		got, forbidden := safeRaw(json.RawMessage(data))
		if got != nil || forbidden || HasForbiddenColumn(json.RawMessage(data)) {
			t.Errorf("%q no es un objeto: no debía conservarse, y no tiene columnas", data)
		}
	}
	big := `{"name":"` + strings.Repeat("a", maxStoredRaw) + `"}`
	if got, forbidden := safeRaw(json.RawMessage(big)); got != nil || forbidden {
		t.Error("un contenido mayor que el límite no debía conservarse")
	}
	// Demasiado grande y, además, con una columna prohibida: se avisa igual.
	bigForbidden := `{"password_hash":"` + strings.Repeat("a", maxStoredRaw) + `"}`
	if got, forbidden := safeRaw(json.RawMessage(bigForbidden)); got != nil || !forbidden {
		t.Error("un contenido grande con una columna prohibida debía avisarse")
	}
}

// TestDedupe comprueba qué pasa cuando un lote trae dos veces el mismo registro.
func TestDedupe(t *testing.T) {
	rows := []Row{
		{Type: "roles", ID: "a", Version: 1, ContentSHA256: "h1"},
		{Type: "roles", ID: "b", Version: 5, ContentSHA256: "h2"},
		{Type: "roles", ID: "a", Version: 2, ContentSHA256: "h3"}, // versión mayor: gana
		{Type: "roles", ID: "b", Version: 4, ContentSHA256: "h4"}, // versión menor: se ignora
		{Type: "users", ID: "a", Version: 1, ContentSHA256: "h5"}, // otro tipo: es otro registro
		{Type: "roles", ID: "b", Version: 5, ContentSHA256: "h2"}, // repetido idéntico
		{Type: "roles", ID: "b", Version: 5, ContentSHA256: "hX"}, // misma versión, otro contenido
		{Type: "roles", ID: "c", Version: 1, Deleted: true},
		{Type: "roles", ID: "c", Version: 1, Deleted: true},                      // dos borrados iguales
		{Type: "roles", ID: "c", Version: 1, Deleted: false, ContentSHA256: "h"}, // misma versión, sin borrar
	}
	kept, dropped, changed := dedupe(Scope{}, rows)
	if len(kept) != 4 || dropped != 6 {
		t.Fatalf("quedaron %d registros y se descartaron %d; se esperaban 4 y 6", len(kept), dropped)
	}
	want := map[string]int64{"roles a": 2, "roles b": 5, "users a": 1, "roles c": 1}
	for _, row := range kept {
		if want[row.Type+" "+row.ID] != row.Version {
			t.Errorf("de %s %s quedó la versión %d", row.Type, row.ID, row.Version)
		}
	}
	if kept[0].ID != "a" || kept[0].ContentSHA256 != "h3" || kept[1].ContentSHA256 != "h2" {
		t.Errorf("no quedó el contenido esperado, en el orden original: %+v", kept)
	}
	if strings.Join(changed, ",") != "roles:b,roles:c" {
		t.Errorf("registros con la misma versión y otro contenido: %v", changed)
	}

	// Sin repetidos no cambia nada.
	kept, dropped, changed = dedupe(Scope{}, rows[:2])
	if len(kept) != 2 || dropped != 0 || changed != nil {
		t.Errorf("sin repetidos: %d %d %v", len(kept), dropped, changed)
	}
}

// TestDedupeInTheInitialLoad comprueba la regla de la carga inicial: la misma versión con otro
// contenido no merece aviso en un tipo que cambia (ni en uno desconocido), y sí en uno que
// solo se agrega. Lo que queda guardado es lo mismo en los dos flujos.
func TestDedupeInTheInitialLoad(t *testing.T) {
	rows := []Row{
		{Type: "restaurant_accounts", ID: "a", Version: 1, ContentSHA256: "h1"},
		{Type: "restaurant_accounts", ID: "a", Version: 1, ContentSHA256: "h2"}, // cambió entre dos partes
		{Type: "payments", ID: "p", Version: 1, ContentSHA256: "h3", AppendOnly: true},
		{Type: "payments", ID: "p", Version: 1, ContentSHA256: "h4", AppendOnly: true}, // nunca debería cambiar
		{Type: "tipo_futuro", ID: "x", Version: 1, ContentSHA256: "h5"},
		{Type: "tipo_futuro", ID: "x", Version: 1, ContentSHA256: "h6"},
	}
	kept, dropped, changed := dedupe(Scope{InitialLoad: true}, rows)
	if len(kept) != 3 || dropped != 3 {
		t.Fatalf("quedaron %d registros y se descartaron %d; se esperaban 3 y 3", len(kept), dropped)
	}
	if kept[0].ContentSHA256 != "h1" || kept[1].ContentSHA256 != "h3" || kept[2].ContentSHA256 != "h5" {
		t.Errorf("debe quedar el primero de cada registro: %+v", kept)
	}
	if strings.Join(changed, ",") != "payments:p" {
		t.Errorf("en la carga inicial solo avisa el tipo que solo se agrega: %v", changed)
	}

	// Fuera de la carga inicial, los tres avisan.
	_, _, changed = dedupe(Scope{}, rows)
	if strings.Join(changed, ",") != "restaurant_accounts:a,payments:p,tipo_futuro:x" {
		t.Errorf("en el flujo live avisan todos: %v", changed)
	}
}

// TestCheckSaysIfTheTypeIsAppendOnly comprueba que Check anota si el tipo es de los que solo
// se agregan: lo es un corte de control; no lo son un tipo que cambia ni uno desconocido.
func TestCheckSaysIfTheTypeIsAppendOnly(t *testing.T) {
	checkpoint, rejected := Check(record("ledger_checkpoint", roleID, 1, false,
		`{"taken_at":"2026-12-01T20:00:00Z","tables":[]}`))
	if rejected != nil {
		t.Fatalf("un corte de control válido se rechazó: %+v", rejected)
	}
	if !checkpoint.AppendOnly {
		t.Errorf("ledger_checkpoint solo se agrega: %+v", checkpoint)
	}

	role, rejected := Check(record("roles", roleID, 3, false, `{"name":"Mesero","id":"`+roleID+`","code":"role_1"}`))
	if rejected != nil {
		t.Fatalf("un rol válido se rechazó: %+v", rejected)
	}
	if role.AppendOnly {
		t.Errorf("roles es un tipo que cambia: %+v", role)
	}

	unknown, rejected := Check(record("tipo_futuro", "x-1", 1, false, `{"a":1}`))
	if rejected != nil {
		t.Fatalf("un tipo desconocido se acepta: %+v", rejected)
	}
	if unknown.AppendOnly || unknown.KnownType {
		t.Errorf("un tipo desconocido no se trata como «solo se agrega»: %+v", unknown)
	}
}

// TestResultAdd comprueba la suma de resultados y el tope de la muestra.
func TestResultAdd(t *testing.T) {
	var total Result
	total.Add(Result{Applied: 2, Unchanged: 1, ChangedSameVersion: 1, ChangedSample: []string{"roles:a"}})
	many := make([]string, 30)
	for index := range many {
		many[index] = "roles:x"
	}
	total.Add(Result{Applied: 1, ChangedSameVersion: 30, ChangedSample: many})
	if total.Applied != 3 || total.Unchanged != 1 || total.ChangedSameVersion != 31 {
		t.Errorf("suma inesperada: %+v", total)
	}
	if len(total.ChangedSample) != 10 {
		t.Errorf("la muestra debía quedarse en 10 y tiene %d", len(total.ChangedSample))
	}
}
