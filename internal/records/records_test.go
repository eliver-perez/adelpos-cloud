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
// cuándo se avisa que trae una columna prohibida o una excluida.
func TestSafeRaw(t *testing.T) {
	if got, forbidden, excluded := safeRaw(nil, json.RawMessage(`{"name":"Mesero"}`)); string(got) != `{"name":"Mesero"}` || forbidden || excluded != nil {
		t.Errorf("un contenido normal debía conservarse: %s (prohibida: %v, excluidas: %v)", got, forbidden, excluded)
	}
	withForbidden := []string{
		`{"password_hash":"x"}`, `{"pin_hash":"x"}`, `{"name":"a","token_hash":"x"}`, `{"secret":"x"}`,
		`{"name":"a","API_KEY":"x"}`,
	}
	for _, data := range withForbidden {
		got, forbidden, _ := safeRaw(nil, json.RawMessage(data))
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
		got, forbidden, _ := safeRaw(nil, json.RawMessage(data))
		if string(got) != data || forbidden || HasForbiddenColumn(json.RawMessage(data)) {
			t.Errorf("%s no trae columnas prohibidas en su primer nivel", data)
		}
	}
	notObjects := []string{"", `"texto"`, `[1,2]`, `5`, `{`}
	for _, data := range notObjects {
		got, forbidden, excluded := safeRaw(cloudcontract.LookupRecordType("roles"), json.RawMessage(data))
		if got != nil || forbidden || excluded != nil || HasForbiddenColumn(json.RawMessage(data)) {
			t.Errorf("%q no es un objeto: no debía conservarse, y no tiene columnas", data)
		}
	}
	big := `{"name":"` + strings.Repeat("a", maxStoredRaw) + `"}`
	if got, forbidden, _ := safeRaw(nil, json.RawMessage(big)); got != nil || forbidden {
		t.Error("un contenido mayor que el límite no debía conservarse")
	}
	// Demasiado grande y, además, con una columna prohibida: se avisa igual.
	bigForbidden := `{"password_hash":"` + strings.Repeat("a", maxStoredRaw) + `"}`
	if got, forbidden, _ := safeRaw(nil, json.RawMessage(bigForbidden)); got != nil || !forbidden {
		t.Error("un contenido grande con una columna prohibida debía avisarse")
	}

	// Una columna que el contrato excluye del tipo: el contenido tampoco se conserva, y se
	// dice cuál es. La misma clave en un tipo que no la excluye es una columna cualquiera.
	roles := cloudcontract.LookupRecordType("roles")
	withExcluded := json.RawMessage(`{"name":"Mesero","reserved":true}`)
	if got, forbidden, excluded := safeRaw(roles, withExcluded); got != nil || forbidden || strings.Join(excluded, ",") != "reserved" {
		t.Errorf("«reserved» está excluida de roles: no debía conservarse (%s, prohibida: %v, excluidas: %v)", got, forbidden, excluded)
	}
	for _, other := range []*cloudcontract.RecordType{nil, cloudcontract.LookupRecordType("payments")} {
		if got, forbidden, excluded := safeRaw(other, withExcluded); string(got) != string(withExcluded) || forbidden || excluded != nil {
			t.Errorf("«reserved» solo está excluida de roles: en otro tipo debía conservarse (%s, %v, %v)", got, forbidden, excluded)
		}
	}
	// Con una columna prohibida, las excluidas ya no se buscan: esa regla va primero.
	if got, forbidden, excluded := safeRaw(roles, json.RawMessage(`{"reserved":true,"pin_hash":"x"}`)); got != nil || !forbidden || excluded != nil {
		t.Errorf("la columna prohibida va primero: %s, prohibida: %v, excluidas: %v", got, forbidden, excluded)
	}
}

// versionID es el identificador de la versión de partida de las pruebas.
const versionID = "5b1d0c9e-3f2a-4b6c-8d7e-9f0a1b2c3d4e"

// itemVersion arma el contenido de un restaurant_item_versions válido, con las claves de más
// que se le pidan (ya en JSON, cada una con su coma al principio).
func itemVersion(extra string) string {
	return `{"id":"` + versionID + `","item_id":"` + roleID + `","version":1,` +
		`"quote_line":{"name":"Tacos al pastor","request":{"notes":"dentro de quote_line"}},` +
		`"created_at":"2026-12-01T18:00:00Z"` + extra + `}`
}

// TestCheckDropsExcludedColumns comprueba la regla de las columnas que el contrato excluye de
// un tipo (contrato, sección 8.6): el registro se guarda sin ellas, y se dice cuáles eran.
func TestCheckDropsExcludedColumns(t *testing.T) {
	plain, rejected := Check(record("restaurant_item_versions", versionID, 1, false, itemVersion("")))
	if rejected != nil {
		t.Fatalf("una versión de partida válida se rechazó: %+v", rejected)
	}
	if plain.Excluded != nil {
		t.Errorf("sin columnas excluidas no hay nada que descartar: %v", plain.Excluded)
	}
	// Una clave de dentro de quote_line que se llama como una columna excluida no se toca.
	if !strings.Contains(string(plain.Data), `"request":{"notes":"dentro de quote_line"}`) {
		t.Errorf("lo de dentro de quote_line debía guardarse tal cual: %s", plain.Data)
	}

	// Con dos columnas excluidas, y con una que el contrato no conoce.
	const secret = "valor-de-una-columna-excluida"
	withExcluded, rejected := Check(record("restaurant_item_versions", versionID, 1, false,
		itemVersion(`,"request":{"notes":"`+secret+`"},"tax_rate":"16.00","futura":"se guarda"`)))
	if rejected != nil {
		t.Fatalf("una columna excluida no debe rechazar el registro: %+v", rejected)
	}
	if strings.Join(withExcluded.Excluded, ",") != "request,tax_rate" {
		t.Errorf("columnas descartadas: %v; se esperaban request y tax_rate, en orden", withExcluded.Excluded)
	}
	if strings.Contains(string(withExcluded.Data), secret) || strings.Contains(string(withExcluded.Data), "tax_rate") {
		t.Errorf("el contenido guardado trae una columna excluida: %s", withExcluded.Data)
	}
	if !strings.Contains(string(withExcluded.Data), `"futura":"se guarda"`) {
		t.Errorf("una columna desconocida se guarda aunque venga junto a una excluida: %s", withExcluded.Data)
	}

	// El contenido se compara ya sin ellas: con la excluida o sin ella, la huella es la misma.
	onlyExcluded, rejected := Check(record("restaurant_item_versions", versionID, 1, false,
		itemVersion(`,"request":{"notes":"`+secret+`"}`)))
	if rejected != nil || onlyExcluded.ContentSHA256 != plain.ContentSHA256 {
		t.Errorf("la misma versión de partida, con y sin «request», debía tener la misma huella")
	}
	// Cuenta aunque venga en null, y el nombre debe ser exacto.
	withNull, rejected := Check(record("restaurant_item_versions", versionID, 1, false, itemVersion(`,"request":null,"Request":1`)))
	if rejected != nil || strings.Join(withNull.Excluded, ",") != "request" || !strings.Contains(string(withNull.Data), `"Request":1`) {
		t.Errorf("«request» en null cuenta, y «Request» es una columna desconocida: %+v %s", withNull, withNull.Data)
	}

	// Una columna prohibida gana: cuarentena, sin su contenido, y las excluidas no se cuentan.
	// En users, password_hash es prohibida y además está en la lista de excluidas.
	_, rejected = Check(record("users", roleID, 1, false, `{"id":"`+roleID+`","password_hash":"`+secret+`","pin_set_at":"2026-12-01T18:00:00Z"}`))
	if rejected == nil || rejected.Problem != "forbidden_column" || rejected.Column != "password_hash" {
		t.Fatalf("la columna prohibida debía mandar el registro a cuarentena: %+v", rejected)
	}
	if !rejected.Forbidden || rejected.Excluded != nil || rejected.Raw != nil {
		t.Errorf("con una columna prohibida no se cuentan las excluidas ni se guarda el contenido: %+v", rejected)
	}

	// Rechazado por otro motivo (su versión debe ser 1) y con una columna excluida: el
	// contenido original no se guarda en la cuarentena, y se dice qué columna traía.
	_, rejected = Check(record("restaurant_item_versions", versionID, 2, false, itemVersion(`,"request":{"notes":"`+secret+`"}`)))
	if rejected == nil || rejected.Problem != "append_only_version" {
		t.Fatalf("una versión de partida con versión 2 debía rechazarse: %+v", rejected)
	}
	if rejected.Raw != nil || rejected.Forbidden || strings.Join(rejected.Excluded, ",") != "request" {
		t.Errorf("un rechazo con una columna excluida no debía conservar el contenido: %+v", rejected)
	}

	// Un borrado no guarda su contenido, pero si lo trae viaja en el cuerpo del lote.
	deleted, rejected := Check(record("roles", roleID, 2, true, `{"id":"`+roleID+`","reserved":true}`))
	if rejected != nil || !deleted.Deleted || deleted.Data != nil || strings.Join(deleted.Excluded, ",") != "reserved" {
		t.Errorf("un borrado con una columna excluida en su contenido debía decirlo: %+v (%+v)", deleted, rejected)
	}

	// Un tipo que el contrato no conoce no tiene columnas excluidas.
	unknown, rejected := Check(record("tipo_futuro", "x-1", 1, false, `{"request":1,"snapshot":2}`))
	if rejected != nil || unknown.Excluded != nil || string(unknown.Data) != `{"request":1,"snapshot":2}` {
		t.Errorf("en un tipo desconocido todo se guarda: %+v %s (%+v)", unknown, unknown.Data, rejected)
	}
}

// TestExcludedColumnsCountsLikeCheck comprueba que ExcludedColumns, que cuenta sin revisar nada
// más, da lo mismo que Check con cada clase de registro: así un lote repetido responde la misma
// cuenta que la primera vez.
func TestExcludedColumnsCountsLikeCheck(t *testing.T) {
	cases := []*cloudcontract.Record{
		record("restaurant_item_versions", versionID, 1, false, itemVersion("")),
		record("restaurant_item_versions", versionID, 1, false, itemVersion(`,"request":{},"tax_rate":"16.00","order_id":null`)),
		record("restaurant_item_versions", versionID, 2, false, itemVersion(`,"request":{}`)),
		record("restaurant_item_versions", versionID, 1, false, `{"request":{}}`),
		record("cash_shift_reports", versionID, 1, false, `{"snapshot":{"total":"10.00"}}`),
		record("users", roleID, 1, false, `{"id":"`+roleID+`","password_hash":"x","pin_set_at":"2026-12-01T18:00:00Z"}`),
		record("roles", roleID, 2, true, `{"id":"`+roleID+`","reserved":true,"created_at":"2026-12-01T18:00:00Z"}`),
		record("roles", roleID, 2, true, `{"reserved":true,"PIN_Hash":"x"}`),
		record("roles", roleID, 2, true, ""),
		record("roles", roleID, 1, false, `"texto"`),
		record("payments", roleID, 1, false, `{"request":1}`),
		record("tipo_futuro", "x-1", 1, false, `{"request":1,"snapshot":2}`),
	}
	withColumns := 0
	for position, current := range cases {
		var fromCheck []string
		if row, rejected := Check(current); rejected != nil {
			fromCheck = rejected.Excluded
		} else {
			fromCheck = row.Excluded
		}
		alone := ExcludedColumns(current)
		if strings.Join(alone, ",") != strings.Join(fromCheck, ",") {
			t.Errorf("caso %d (%s): ExcludedColumns da %v y Check da %v", position, current.Type, alone, fromCheck)
		}
		if len(alone) > 0 {
			withColumns++
		}
	}
	if withColumns != 5 {
		t.Errorf("se esperaban 5 casos con columnas excluidas y hay %d", withColumns)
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
