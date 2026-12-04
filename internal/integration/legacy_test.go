package integration

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
)

// El historial del sistema anterior: el estado de cada lote de importación (contrato, sección
// 11.5). Los cuatro casos reales vienen en los vectores («epoch_scenarios», los escenarios
// «legacy_…») y los recorre TestEpochScenarios. Aquí van los casos de borde que no vale la
// pena poner en los vectores, y la salida de «adelcloud admin registros».

// Lotes de importación de estas pruebas.
const (
	legacyLotA = "1e9ac100-0000-4000-8000-00000000000a"
	legacyLotC = "1e9ac100-0000-4000-8000-00000000000c"
	legacyLotD = "1e9ac100-0000-4000-8000-00000000000d"
	// legacyEpochTwo es una segunda época de datos.
	legacyEpochTwo = "0a9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d"
)

// legacyLotRecord arma el renglón de un lote de importación con status «completed».
func legacyLotRecord(t testing.TB, lot string, version int64) map[string]any {
	t.Helper()
	return sampleRecord(t, "legacy_import_batches", lot, version, map[string]any{"id": lot, "status": "completed"})
}

// replacedLotRecord arma el renglón de un lote de importación con status «replaced».
func replacedLotRecord(t testing.TB, lot string, version int64, replacedBy string) map[string]any {
	t.Helper()
	return sampleRecord(t, "legacy_import_batches", lot, version, map[string]any{
		"id": lot, "status": "replaced", "replaced_at": "2026-11-20T17:00:00Z", "replaced_by": replacedBy,
	})
}

// legacyPaymentRecord arma un cobro del historial anterior de un lote de importación.
func legacyPaymentRecord(t testing.TB, lot string, legacyID int, amount string) map[string]any {
	t.Helper()
	return sampleRecord(t, "legacy_payments", fmt.Sprintf("%s:%d", lot, legacyID), 1, map[string]any{
		"batch_id": lot, "legacy_id": legacyID, "amount": amount,
	})
}

// legacyCheckpoint arma un corte de control con las tablas dadas.
func legacyCheckpoint(id string, tables ...map[string]any) map[string]any {
	return map[string]any{
		"type": "ledger_checkpoint", "id": id, "version": 1, "deleted": false,
		"data": map[string]any{"taken_at": "2026-12-01T18:00:00Z", "tables": tables},
	}
}

// lotState devuelve el estado guardado de un lote del historial anterior: «desconocido», «en
// carga», «vigente» o, si está reemplazado, su motivo.
func (cloud *testCloud) lotState(lot string) string {
	cloud.t.Helper()
	var state string
	err := cloud.database.Owner.QueryRow(testContext(cloud.t), `
		SELECT CASE WHEN replaced_at IS NOT NULL THEN replaced_reason
		            WHEN completed_at IS NOT NULL THEN 'vigente'
		            ELSE 'en carga' END
		FROM ingest.legacy_batches
		WHERE legacy_batch_id = $1`, lot).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return "desconocido"
	}
	if err != nil {
		cloud.t.Fatalf("no se pudo leer el estado del lote %s: %v", lot, err)
	}
	return state
}

// expectLots comprueba el estado guardado de varios lotes: pares de lote y estado.
func (cloud *testCloud) expectLots(what string, pairs ...string) {
	cloud.t.Helper()
	for position := 0; position+1 < len(pairs); position += 2 {
		if got := cloud.lotState(pairs[position]); got != pairs[position+1] {
			cloud.t.Errorf("%s: el lote %s está «%s», se esperaba «%s»", what, pairs[position], got, pairs[position+1])
		}
	}
}

// TestLegacyLotStates recorre los cambios de estado de los lotes del historial anterior que
// no vienen en los vectores: un lote que la nube conoce ya reemplazado, uno que llega después
// del cierre de su época, uno borrado, uno que vuelve a estar vigente, el corte de control
// limitado a un lote reemplazado, y uno que no llega en la época nueva y que después el punto
// de venta confirma como reemplazado.
func TestLegacyLotStates(t *testing.T) {
	cloud, owner, client := linkedCloud(t, httpapi.Limits{})
	command := newCommandLine(t, cloud)
	ctx := testContext(t)

	// send envía un lote que debe aceptarse y devuelve la respuesta.
	send := func(what string, body []byte) *cloudcontract.BatchResponse {
		t.Helper()
		response, err := client.SendBatch(ctx, body, false)
		if err != nil {
			t.Fatalf("%s: el lote se rechazó: %v", what, err)
		}
		return response
	}
	// expectList comprueba los lotes completos y no reemplazados que informa la respuesta.
	expectList := func(what string, response *cloudcontract.BatchResponse, lots ...string) {
		t.Helper()
		if lots == nil {
			lots = []string{}
		}
		if !reflect.DeepEqual(response.Data.LegacyBatchesComplete, lots) {
			t.Errorf("%s: legacy_batches_complete es %v, se esperaba %v", what, response.Data.LegacyBatchesComplete, lots)
		}
	}
	// expectAlerts comprueba cuántas alertas de lote reemplazado hay.
	expectAlerts := func(what string, want int64) {
		t.Helper()
		if got := cloud.alertCount("legacy_batch_replaced"); got != want {
			t.Errorf("%s: hay %d alertas legacy_batch_replaced, se esperaban %d", what, got, want)
		}
	}
	complete := func(total int) map[string]any {
		return map[string]any{"total_records": total, "sent_records": total, "complete": true}
	}

	// 1. La carga inicial trae el lote A, vigente, con dos cobros, y el lote C, que ya viene
	//    reemplazado por el A: la nube lo anota así y no avisa, porque nunca lo tuvo vigente.
	what := "carga inicial"
	response := send(what, batchBody(t, "1e9ac1b0-0000-4000-8000-000000000001", testEpoch, "history", 1, complete(4),
		[]map[string]any{
			replacedLotRecord(t, legacyLotC, 1, legacyLotA),
			legacyLotRecord(t, legacyLotA, 1),
			legacyPaymentRecord(t, legacyLotA, 1, "120.0000"),
			legacyPaymentRecord(t, legacyLotA, 2, "80.0000"),
		}))
	expectList(what, response, legacyLotA)
	cloud.expectLots(what, legacyLotA, "vigente", legacyLotC, "replaced_by_pos", legacyLotD, "desconocido")
	expectAlerts(what, 0)

	// 2. El lote D llega por live, con la carga inicial ya cerrada: se guarda, pero no queda
	//    completo hasta que se cierre la carga inicial de una época posterior.
	what = "lote que llega después del cierre"
	response = send(what, batchBody(t, "1e9ac1b0-0000-4000-8000-000000000002", testEpoch, "live", 1, nil,
		[]map[string]any{
			legacyLotRecord(t, legacyLotD, 2),
			legacyPaymentRecord(t, legacyLotD, 1, "45.5000"),
		}))
	expectList(what, response, legacyLotA)
	cloud.expectLots(what, legacyLotD, "en carga")
	expectAlerts(what, 0)

	// «adelcloud admin registros» muestra los tres lotes con su estado y sus filas.
	output := command.ok("admin", "registros", "--sucursal", owner.BranchID)
	expectText(t, "registros con el historial", output,
		"Historial del sistema anterior: 3 lote(s)", legacyLotA, legacyLotC, legacyLotD,
		"vigente", "en carga", "REEMPLAZADO: lo indicó el punto de venta",
		"Solo las filas de los lotes vigentes cuentan en los reportes")
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, legacyLotA) && !strings.HasSuffix(strings.TrimSpace(line), " 2") {
			t.Errorf("el lote A debía mostrar sus 2 filas: %q", line)
		}
	}
	output = command.ok("admin", "registros", "--sucursal", owner.BranchID, "--tipo", "legacy_payments")
	expectText(t, "registros de un tipo del historial", output, "legacy_payments", "Historial del sistema anterior: 3 lote(s)")
	output = command.ok("admin", "registros", "--sucursal", owner.BranchID, "--tipo", "legacy_import_batches")
	if strings.Contains(output, "legacy_payments") || !strings.Contains(output, "Historial del sistema anterior") {
		t.Errorf("registros --tipo legacy_import_batches debía mostrar ese tipo y los lotes:\n%s", output)
	}

	// 3. El lote A llega borrado: queda reemplazado, con su alerta, y sus filas se conservan.
	what = "lote borrado"
	response = send(what, batchBody(t, "1e9ac1b0-0000-4000-8000-000000000003", testEpoch, "live", 2, nil,
		[]map[string]any{
			{"type": "legacy_import_batches", "id": legacyLotA, "version": 7, "deleted": true},
		}))
	expectList(what, response)
	cloud.expectLots(what, legacyLotA, "replaced_by_pos")
	expectAlerts(what, 1)
	if rows := cloud.count("SELECT count(*) FROM facts.records WHERE type = 'legacy_payments' AND NOT deleted AND NOT missing_in_pos"); rows != 3 {
		t.Errorf("%s: quedaron %d cobros del historial, se esperaban los 3", what, rows)
	}
	detail := cloud.count(`
		SELECT count(*) FROM ops.alerts
		WHERE type = 'legacy_batch_replaced'
		  AND detail->>'legacy_batch_id' = $1
		  AND detail->>'reason' = 'replaced_by_pos'
		  AND detail->>'data_epoch' = $2`, legacyLotA, testEpoch)
	if detail != 1 {
		t.Errorf("%s: la alerta debía traer el lote, el motivo y la época", what)
	}

	// 4. Un corte de control: sin batch_id cuenta las filas de los lotes cuyo renglón llegó en
	//    la época con «completed» (aquí, solo el D); con batch_id, las de ese lote aunque esté
	//    reemplazado (el A).
	what = "corte de control del historial"
	const checkpointID = "1e9ac1c0-0000-4000-8000-000000000001"
	response = send(what, batchBody(t, "1e9ac1b0-0000-4000-8000-000000000004", testEpoch, "live", 3, nil,
		[]map[string]any{
			legacyCheckpoint(checkpointID,
				map[string]any{"table": "legacy_payments", "rows": 1, "sums": map[string]any{"amount": "45.5000"}},
				map[string]any{"table": "legacy_payments", "rows": 2, "sums": map[string]any{"amount": "200.0000"}, "batch_id": legacyLotA},
				map[string]any{"table": "legacy_import_batches", "rows": 2, "sums": map[string]any{}},
			),
		}))
	if len(response.Checkpoints) != 1 || response.Checkpoints[0].Result != "match" {
		t.Errorf("%s: el corte debía cuadrar: %+v", what, response.Checkpoints)
	}

	// 5. El lote A vuelve a llegar con «completed» y una versión mayor, con la carga inicial
	//    de la época ya cerrada: vuelve a estar vigente en ese momento, sin alerta nueva.
	what = "lote que vuelve a estar vigente"
	response = send(what, batchBody(t, "1e9ac1b0-0000-4000-8000-000000000005", testEpoch, "live", 4, nil,
		[]map[string]any{legacyLotRecord(t, legacyLotA, 8)}))
	expectList(what, response, legacyLotA)
	cloud.expectLots(what, legacyLotA, "vigente")
	expectAlerts(what, 1)

	// 6. Una época nueva cuya carga inicial trae solo el lote A, sin reenviar sus filas: el A
	//    sigue vigente, el D no llegó y queda reemplazado (con alerta), y el C sigue como estaba.
	what = "época nueva sin el lote D"
	response = send(what, batchBody(t, "1e9ac1b0-0000-4000-8000-000000000006", legacyEpochTwo, "history", 1, complete(1),
		[]map[string]any{legacyLotRecord(t, legacyLotA, 1)}))
	expectList(what, response, legacyLotA)
	cloud.expectLots(what, legacyLotA, "vigente", legacyLotC, "replaced_by_pos", legacyLotD, "not_in_epoch")
	expectAlerts(what, 2)
	if marked := cloud.count("SELECT count(*) FROM facts.records WHERE type LIKE 'legacy\\_%' AND missing_in_pos"); marked != 0 {
		t.Errorf("%s: %d filas del historial quedaron marcadas como faltantes; el historial se lleva por lote", what, marked)
	}
	output = command.ok("admin", "registros", "--sucursal", owner.BranchID)
	expectText(t, "registros con un lote que no llegó", output, "REEMPLAZADO: no llegó en la época nueva")
	// Con ADELCLOUD_TRACE=1 y «go test -v» se ve el listado completo.
	if os.Getenv("ADELCLOUD_TRACE") == "1" {
		t.Logf("adelcloud admin registros:\n%s", output)
	}

	// El corte sin batch_id ya no cuenta las filas del lote D; las del A cuentan aunque no se
	// reenviaron en esta época.
	what = "corte de control en la época nueva"
	response = send(what, batchBody(t, "1e9ac1b0-0000-4000-8000-000000000007", legacyEpochTwo, "live", 1, nil,
		[]map[string]any{
			legacyCheckpoint("1e9ac1c0-0000-4000-8000-000000000002",
				map[string]any{"table": "legacy_payments", "rows": 2, "sums": map[string]any{"amount": "200.0000"}},
				map[string]any{"table": "legacy_import_batches", "rows": 1, "sums": map[string]any{}},
			),
		}))
	if len(response.Checkpoints) != 1 || response.Checkpoints[0].Result != "match" {
		t.Errorf("%s: el corte debía cuadrar: %+v", what, response.Checkpoints)
	}

	// 7. El punto de venta confirma que el lote D está reemplazado: cambia el motivo, y no hay
	//    alerta nueva porque el lote ya estaba reemplazado.
	what = "reemplazo confirmado por el punto de venta"
	response = send(what, batchBody(t, "1e9ac1b0-0000-4000-8000-000000000008", legacyEpochTwo, "live", 2, nil,
		[]map[string]any{replacedLotRecord(t, legacyLotD, 2, legacyLotA)}))
	expectList(what, response, legacyLotA)
	cloud.expectLots(what, legacyLotD, "replaced_by_pos")
	expectAlerts(what, 2)

	// Un lote repetido no cambia nada: ni el estado ni las alertas.
	what = "lote repetido"
	response = send(what, batchBody(t, "1e9ac1b0-0000-4000-8000-000000000008", legacyEpochTwo, "live", 2, nil,
		[]map[string]any{replacedLotRecord(t, legacyLotD, 2, legacyLotA)}))
	if !response.Duplicate {
		t.Errorf("%s: la respuesta debía decir duplicate", what)
	}
	expectList(what, response, legacyLotA)
	expectAlerts(what, 2)

	// El estado dice lo mismo que la respuesta del lote.
	status, err := client.Status(ctx)
	if err != nil {
		t.Fatalf("el estado se rechazó: %v", err)
	}
	if !reflect.DeepEqual(status.Data.LegacyBatchesComplete, []string{legacyLotA}) {
		t.Errorf("el estado informa %v como lotes completos, se esperaba solo el A", status.Data.LegacyBatchesComplete)
	}
}

// TestLegacyLotWaitsForTheClose comprueba que un lote reemplazado que vuelve con «completed»
// en una época nueva no cuenta como vigente hasta que se cierra la carga inicial de esa
// época: así nunca están vigentes a la vez el lote que vuelve y el que lo había reemplazado.
func TestLegacyLotWaitsForTheClose(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	ctx := testContext(t)
	send := func(what string, body []byte) *cloudcontract.BatchResponse {
		t.Helper()
		response, err := client.SendBatch(ctx, body, false)
		if err != nil {
			t.Fatalf("%s: el lote se rechazó: %v", what, err)
		}
		return response
	}

	// Época 1: el lote A completo. Después, el lote D lo reemplaza (los dos renglones por live)
	// y una época nueva deja al D completo.
	send("carga inicial", batchBody(t, "1e9ac1d0-0000-4000-8000-000000000001", testEpoch, "history", 1,
		map[string]any{"total_records": 1, "sent_records": 1, "complete": true},
		[]map[string]any{legacyLotRecord(t, legacyLotA, 1)}))
	response := send("reemplazo", batchBody(t, "1e9ac1d0-0000-4000-8000-000000000002", legacyEpochTwo, "history", 1,
		map[string]any{"total_records": 2, "sent_records": 2, "complete": true},
		[]map[string]any{replacedLotRecord(t, legacyLotA, 1, legacyLotD), legacyLotRecord(t, legacyLotD, 1)}))
	if !reflect.DeepEqual(response.Data.LegacyBatchesComplete, []string{legacyLotD}) {
		t.Fatalf("después del reemplazo el lote vigente debía ser el D: %v", response.Data.LegacyBatchesComplete)
	}
	cloud.expectLots("reemplazo", legacyLotA, "replaced_by_pos", legacyLotD, "vigente")

	// Época 3 (se restauró un respaldo anterior al reemplazo): su primer lote trae el A con
	// «completed», y la carga inicial todavía no se cierra. El A sigue reemplazado y el D
	// sigue vigente: la nube no cambia de lote hasta el cierre.
	const epochThree = "c41d8e5a7b2f4093a6d1e8f7b0c9a2d4"
	response = send("época 3, primer lote", batchBody(t, "1e9ac1d0-0000-4000-8000-000000000003", epochThree, "history", 1,
		map[string]any{"total_records": 2, "sent_records": 1, "complete": false},
		[]map[string]any{legacyLotRecord(t, legacyLotA, 1)}))
	if !reflect.DeepEqual(response.Data.LegacyBatchesComplete, []string{legacyLotD}) {
		t.Errorf("antes del cierre el lote vigente debía seguir siendo el D: %v", response.Data.LegacyBatchesComplete)
	}
	cloud.expectLots("época 3, primer lote", legacyLotA, "replaced_by_pos", legacyLotD, "vigente")

	// Al cerrar la carga inicial, el A vuelve a estar vigente y el D queda reemplazado.
	response = send("época 3, cierre", batchBody(t, "1e9ac1d0-0000-4000-8000-000000000004", epochThree, "history", 2,
		map[string]any{"total_records": 2, "sent_records": 2, "complete": true},
		[]map[string]any{roleRecord("aaaaaaaa-0000-4000-8000-000000000001", 1, "Mesero")}))
	if !reflect.DeepEqual(response.Data.LegacyBatchesComplete, []string{legacyLotA}) {
		t.Errorf("después del cierre el lote vigente debía ser el A: %v", response.Data.LegacyBatchesComplete)
	}
	cloud.expectLots("época 3, cierre", legacyLotA, "vigente", legacyLotD, "not_in_epoch")
	if got := cloud.alertCount("legacy_batch_replaced"); got != 2 {
		t.Errorf("hay %d alertas legacy_batch_replaced, se esperaban 2: una por el A y otra por el D", got)
	}
}
