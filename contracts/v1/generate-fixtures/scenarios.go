package main

// Secciones 8 a 12 de vectors.json: escenarios que necesitan un servidor. Cada escenario
// describe qué prepara el administrador («setup»), los pasos que da una instalación y lo que
// la nube debe responder y dejar guardado en cada paso.
//
// Los desafíos no vienen en los pasos: quien ejecuta el escenario pide un desafío nuevo antes
// de cada petición y firma con la semilla pública de la instalación.

import (
	"fmt"
	"time"

	cloudcontract "adelpos.example/cloud-contract"
)

// scenarioStart es la hora de la nube al empezar cada escenario. Con esta hora la licencia
// de prueba «cloud-by-plan» tiene «cloud» activa (vence el 16 de diciembre de 2026).
const scenarioStart = "2026-12-01T18:00:00.000000Z"

// Nombres de las instalaciones de prueba y referencias que usan los escenarios.
const (
	installationA = "installation-fixture-a"
	installationB = "installation-fixture-b"
	accountRef    = "cuenta-1"
	branchRef     = "sucursal-1"
	secondCode    = "CLD-3F8N-6WPA-R2D5"
	thirdCode     = "CLD-9Z4C-1YHK-T7E0"
)

// scenarioBuilder acumula los pasos de un escenario y lleva la hora de la nube.
type scenarioBuilder struct {
	name        string
	description string
	setup       object
	steps       []any
	clock       time.Time
}

// newScenario empieza un escenario con su preparación.
func newScenario(name string, description string, setup object) *scenarioBuilder {
	start, _ := cloudcontract.ParseInstant(scenarioStart)
	return &scenarioBuilder{name: name, description: description, setup: setup, clock: start}
}

// at fija la hora de la nube para el paso siguiente.
func (builder *scenarioBuilder) at(instant string) {
	parsed, ok := cloudcontract.ParseInstant(instant)
	if !ok {
		panic("instante inválido en el escenario " + builder.name)
	}
	// El paso suma un minuto antes de usarla: se compensa aquí.
	builder.clock = parsed.Add(-time.Minute)
}

// step agrega un paso. Cada paso ocurre un minuto después del anterior, salvo que antes se
// haya llamado a at.
func (builder *scenarioBuilder) step(name string, action object, expect object) {
	builder.clock = builder.clock.Add(time.Minute)
	entry := object{{"name", name}, {"time", cloudcontract.FormatInstant(builder.clock)}}
	entry = append(entry, action...)
	entry = append(entry, pair{"expect", expect})
	builder.steps = append(builder.steps, entry)
}

// build devuelve el escenario terminado.
func (builder *scenarioBuilder) build() object {
	return object{
		{"name", builder.name},
		{"description", builder.description},
		{"start_time", scenarioStart},
		{"setup", builder.setup},
		{"steps", builder.steps},
	}
}

// ----- Acciones de un paso -----

// sendBatch: la instalación envía un lote con POST /batches.
func sendBatch(installationName string, batch object) object {
	return object{{"installation", installationName}, {"action", "batch"}, {"batch", batch}}
}

// getStatus: la instalación consulta GET /status.
func getStatus(installationName string) object {
	return object{{"installation", installationName}, {"action", "status"}}
}

// deliverLicense: la instalación entrega una licencia con PUT /license.
func deliverLicense(installationName string, licenseName string) object {
	return object{{"installation", installationName}, {"action", "license"}, {"license", licenseName}}
}

// linkWith: la instalación se vincula con POST /links.
func linkWith(installationName string, code string, licenseName string) object {
	return object{{"installation", installationName}, {"action", "link"}, {"link_code", code},
		{"license", licenseName}, {"app_version", "0.19.0"}}
}

// unlinkSelf: la instalación se desvincula con POST /unlink.
func unlinkSelf(installationName string) object {
	return object{{"installation", installationName}, {"action", "unlink"}}
}

// adminAction: el administrador hace algo con la línea de comandos.
func adminAction(command string, fields ...pair) object {
	return append(object{{"action", "admin"}, {"command", command}}, fields...)
}

// ----- Resultados esperados -----

// expectOK arma el resultado esperado de una respuesta 200. response es parcial: la respuesta
// real debe traer esas claves con esos valores, y puede traer más.
func expectOK(response object, extras ...pair) object {
	return append(object{{"status", 200}, {"error_code", nil}, {"response", response}}, extras...)
}

// expectError arma el resultado esperado de una respuesta de error.
func expectError(status int, code string, details object, extras ...pair) object {
	failure := object{{"code", code}}
	if details != nil {
		failure = append(failure, pair{"details", details})
	}
	return append(object{{"status", status}, {"error_code", code},
		{"response", object{{"error", failure}}}}, extras...)
}

// batchResponse arma la parte esperada de la respuesta de un lote aceptado.
func batchResponse(stream string, sequence int, duplicate bool, applied int, unchanged int, quarantined int) object {
	return object{
		{"stream", stream},
		{"accepted_sequence", sequence},
		{"duplicate", duplicate},
		{"records", object{{"applied", applied}, {"unchanged", unchanged}, {"quarantined", quarantined}}},
	}
}

// alerts arma la comprobación de alertas: cuántas alertas de cada tipo existen después del
// paso. Solo se comprueban los tipos listados.
func alerts(counts ...pair) pair {
	return pair{"alerts", object(counts)}
}

// storedRecords arma la comprobación de registros guardados después del paso.
func storedRecords(records ...any) pair {
	return pair{"records", records}
}

// stored describe un registro guardado: su versión, si está borrado, si está marcado como
// «ya no está en el punto de venta» y, de forma parcial, su contenido.
func stored(typeName string, id string, version int, deleted bool, missing bool, data object) object {
	entry := object{{"type", typeName}, {"id", id}, {"version", version}, {"deleted", deleted},
		{"missing_in_pos", missing}}
	if data != nil {
		entry = append(entry, pair{"data", data})
	}
	return entry
}

// activeLinks arma la comprobación de qué instalación tiene la vinculación activa de cada
// sucursal (null si ninguna).
func activeLinks(entries ...pair) pair {
	return pair{"active_links", object(entries)}
}

// ----- Preparación -----

// setupFor arma la preparación más común: una cuenta, una sucursal con el license_id de la
// licencia dada, una clave de conexión y la instalación A ya vinculada con esa licencia.
func setupFor(fixtures *licenseFixtures, licenseName string, linked bool) object {
	setup := object{
		{"accounts", []any{object{{"ref", accountRef}, {"name", "Restaurante de Pruebas, S.A. de C.V."}, {"email", "dueno@example.com"}}}},
		{"branches", []any{object{{"ref", branchRef}, {"account", accountRef}, {"name", "Centro"},
			{"license_id", fixtures.license(licenseName).LicenseID}}}},
		{"link_codes", []any{object{{"branch", branchRef}, {"code", vectorLinkCode}}}},
	}
	if linked {
		setup = append(setup, pair{"links", []any{object{
			{"installation", installationA}, {"link_code", vectorLinkCode}, {"license", licenseName},
		}}})
	} else {
		setup = append(setup, pair{"links", []any{}})
	}
	return setup
}

// liveBatch arma un lote del flujo live en la primera época.
func liveBatch(label string, sequence int, records ...any) object {
	return batchBody(label, epochOne, "live", sequence, nil, records...)
}

// sequenceScenarios arma la sección «sequence_scenarios».
func sequenceScenarios(fixtures *licenseFixtures) []any {
	setup := setupFor(fixtures, "cloud-by-plan", true)
	var scenarios []any

	inOrder := newScenario("in_order", "Lotes en orden: cada uno se guarda y se aplica.", setup)
	inOrder.step("primer lote", sendBatch(installationA, liveBatch("orden-1", 1, roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	inOrder.step("segundo lote", sendBatch(installationA, liveBatch("orden-2", 2, roleRecord(2, 1, "Cajero"))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0)))
	inOrder.step("el estado informa la última secuencia", getStatus(installationA),
		expectOK(object{{"data", object{{"epoch", epochOne}, {"streams", object{{"live", object{{"last_sequence", 2}}}}}}}}))
	scenarios = append(scenarios, inOrder.build())

	repeated := newScenario("repeated_identical", "Un lote repetido idéntico no se aplica otra vez: la repetición no duplica nada.", setup)
	first := liveBatch("repetido-1", 1, roleRecord(1, 1, "Mesero"))
	repeated.step("primer lote", sendBatch(installationA, first), expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	repeated.step("el mismo lote otra vez", sendBatch(installationA, first),
		expectOK(batchResponse("live", 1, true, 1, 0, 0),
			storedRecords(stored("roles", roleID(1), 1, false, false, object{{"name", "Mesero"}}))))
	repeated.step("segundo lote", sendBatch(installationA, liveBatch("repetido-2", 2, roleRecord(2, 1, "Cajero"))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0)))
	repeated.step("el primero otra vez, ya con dos recibidos", sendBatch(installationA, first),
		expectOK(batchResponse("live", 1, true, 1, 0, 0)))
	scenarios = append(scenarios, repeated.build())

	conflict := newScenario("repeated_with_other_content",
		"Una secuencia ya recibida que llega con otro contenido se rechaza y genera una alerta: indica una copia del equipo o una máquina virtual restaurada.", setup)
	conflict.step("primer lote", sendBatch(installationA, liveBatch("conflicto-1", 1, roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	conflict.step("misma secuencia y mismo batch_id con otro contenido",
		sendBatch(installationA, liveBatch("conflicto-1", 1, roleRecord(1, 1, "Cajero"))),
		expectError(409, cloudcontract.CodeSequenceConflict, object{{"stream", "live"}, {"sequence", 1}},
			alerts(pair{"sequence_conflict", 1}),
			storedRecords(stored("roles", roleID(1), 1, false, false, object{{"name", "Mesero"}}))))
	conflict.step("misma secuencia con otro batch_id",
		sendBatch(installationA, liveBatch("conflicto-otro", 1, roleRecord(1, 1, "Mesero"))),
		expectError(409, cloudcontract.CodeSequenceConflict, object{{"stream", "live"}, {"sequence", 1}},
			alerts(pair{"sequence_conflict", 1})))
	conflict.step("el lote siguiente sí se acepta", sendBatch(installationA, liveBatch("conflicto-2", 2, roleRecord(2, 1, "Cajero"))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0)))
	scenarios = append(scenarios, conflict.build())

	gap := newScenario("gap", "Un hueco en la secuencia se rechaza y la nube dice desde cuál reenviar.", setup)
	gap.step("el primer lote llega con la secuencia 2", sendBatch(installationA, liveBatch("hueco-2", 2, roleRecord(2, 1, "Cajero"))),
		expectError(409, cloudcontract.CodeSequenceGap, object{{"stream", "live"}, {"expected_sequence", 1}}))
	gap.step("secuencia 1", sendBatch(installationA, liveBatch("hueco-1", 1, roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	gap.step("secuencia 3, falta la 2", sendBatch(installationA, liveBatch("hueco-3", 3, roleRecord(3, 1, "Gerente"))),
		expectError(409, cloudcontract.CodeSequenceGap, object{{"stream", "live"}, {"expected_sequence", 2}}))
	gap.step("secuencia 2", sendBatch(installationA, liveBatch("hueco-2", 2, roleRecord(2, 1, "Cajero"))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0)))
	gap.step("secuencia 3", sendBatch(installationA, liveBatch("hueco-3", 3, roleRecord(3, 1, "Gerente"))),
		expectOK(batchResponse("live", 3, false, 1, 0, 0)))
	scenarios = append(scenarios, gap.build())

	reused := newScenario("batch_id_reused", "Un batch_id ya usado no puede llegar con otra secuencia ni en el otro flujo.", setup)
	reused.step("primer lote", sendBatch(installationA, liveBatch("reutilizado", 1, roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	reused.step("el mismo batch_id con la secuencia 2", sendBatch(installationA, liveBatch("reutilizado", 2, roleRecord(2, 1, "Cajero"))),
		expectError(409, cloudcontract.CodeBatchIDConflict, object{{"stream", "live"}, {"sequence", 1}},
			alerts(pair{"batch_id_conflict", 1})))
	reused.step("el mismo batch_id en el flujo history",
		sendBatch(installationA, batchBody("reutilizado", epochOne, "history", 1, historyProgress(1, 1, true), roleRecord(1, 1, "Mesero"))),
		expectError(409, cloudcontract.CodeBatchIDConflict, object{{"stream", "live"}, {"sequence", 1}}))
	reused.step("la secuencia 2 con un batch_id nuevo", sendBatch(installationA, liveBatch("reutilizado-2", 2, roleRecord(2, 1, "Cajero"))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0)))
	scenarios = append(scenarios, reused.build())

	interleaved := newScenario("interleaved_streams",
		"Los dos flujos llevan secuencias separadas: lo nuevo (live) sigue llegando mientras se sube la carga inicial (history).", setup)
	interleaved.step("history 1",
		sendBatch(installationA, batchBody("mezcla-h1", epochOne, "history", 1, historyProgress(4, 2, false),
			roleRecord(1, 1, "Mesero"), roleRecord(2, 1, "Cajero"))),
		expectOK(batchResponse("history", 1, false, 2, 0, 0)))
	interleaved.step("live 1", sendBatch(installationA, liveBatch("mezcla-l1", 1, roleRecord(5, 1, "Cocinero"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	interleaved.step("history 2, el último de la carga inicial",
		sendBatch(installationA, batchBody("mezcla-h2", epochOne, "history", 2, historyProgress(4, 4, true),
			roleRecord(3, 1, "Gerente"), roleRecord(4, 1, "Anfitrión"))),
		expectOK(batchResponse("history", 2, false, 2, 0, 0)))
	interleaved.step("live 2", sendBatch(installationA, liveBatch("mezcla-l2", 2, roleRecord(6, 1, "Repartidor"))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0)))
	interleaved.step("el estado informa los dos flujos", getStatus(installationA),
		expectOK(object{{"data", object{{"epoch", epochOne}, {"streams", object{
			{"live", object{{"last_sequence", 2}}},
			{"history", object{{"last_sequence", 2}, {"complete", true}, {"sent_records", 4}, {"total_records", 4}}},
		}}}}}))
	scenarios = append(scenarios, interleaved.build())

	return scenarios
}

// versionScenarios arma la sección «version_scenarios».
func versionScenarios(fixtures *licenseFixtures) []any {
	setup := setupFor(fixtures, "cloud-by-plan", true)
	id := roleID(1)
	versions := newScenario("versions", "Las versiones de un registro que cambia: mayor, igual, igual con otro contenido, menor y borrado.", setup)
	versions.step("versión 1", sendBatch(installationA, liveBatch("version-1", 1, roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0),
			storedRecords(stored("roles", id, 1, false, false, object{{"name", "Mesero"}}))))
	versions.step("una versión mayor reemplaza a la guardada",
		sendBatch(installationA, liveBatch("version-2", 2, roleRecord(1, 2, "Mesero de salón"))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0),
			storedRecords(stored("roles", id, 2, false, false, object{{"name", "Mesero de salón"}}))))
	versions.step("la misma versión con el mismo contenido no cambia nada",
		sendBatch(installationA, liveBatch("version-3", 3, roleRecord(1, 2, "Mesero de salón"))),
		expectOK(batchResponse("live", 3, false, 0, 1, 0), alerts(pair{"record_changed_same_version", 0})))
	versions.step("la misma versión con otro contenido: se conserva el guardado y hay alerta",
		sendBatch(installationA, liveBatch("version-4", 4, roleRecord(1, 2, "Cajero"))),
		expectOK(batchResponse("live", 4, false, 0, 1, 0), alerts(pair{"record_changed_same_version", 1}),
			storedRecords(stored("roles", id, 2, false, false, object{{"name", "Mesero de salón"}}))))
	versions.step("una versión menor se ignora",
		sendBatch(installationA, liveBatch("version-5", 5, roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("live", 5, false, 0, 1, 0),
			storedRecords(stored("roles", id, 2, false, false, object{{"name", "Mesero de salón"}}))))
	versions.step("borrado: el registro se marca y su contenido se conserva",
		sendBatch(installationA, liveBatch("version-6", 6, deletedRecord("roles", id, 3))),
		expectOK(batchResponse("live", 6, false, 1, 0, 0),
			storedRecords(stored("roles", id, 3, true, false, object{{"name", "Mesero de salón"}}))))
	versions.step("una versión mayor lo trae de vuelta",
		sendBatch(installationA, liveBatch("version-7", 7, roleRecord(1, 4, "Mesero"))),
		expectOK(batchResponse("live", 7, false, 1, 0, 0),
			storedRecords(stored("roles", id, 4, false, false, object{{"name", "Mesero"}}))))
	versions.step("dos versiones del mismo registro en un lote: vale la mayor",
		sendBatch(installationA, liveBatch("version-8", 8, roleRecord(1, 6, "Capitán"), roleRecord(1, 5, "Mesero"))),
		expectOK(batchResponse("live", 8, false, 1, 1, 0),
			storedRecords(stored("roles", id, 6, false, false, object{{"name", "Capitán"}}))))

	// Un registro puede llegar por los dos flujos: la carga inicial se lee por partes mientras
	// el restaurante sigue operando (contrato, sección 8.2).
	second := roleID(2)
	both := newScenario("same_record_by_both_streams",
		"El mismo registro llega por los dos flujos y no es un error. En la carga inicial los tipos que cambian llevan la versión 1; en live, la de su cambio. Queda siempre el más reciente, llegue primero el que llegue.", setup)
	both.step("live: el registro cambió durante la carga inicial y llega primero por live, con la versión 7",
		sendBatch(installationA, liveBatch("flujos-l1", 1, roleRecord(1, 7, "Mesero de salón"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0),
			storedRecords(stored("roles", id, 7, false, false, object{{"name", "Mesero de salón"}}))))
	both.step("history: después llega en su parte de la carga inicial, con la versión 1: se ignora y queda la 7",
		sendBatch(installationA, batchBody("flujos-h1", epochOne, "history", 1, historyProgress(4, 1, false),
			roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("history", 1, false, 0, 1, 0), alerts(pair{"record_changed_same_version", 0}),
			storedRecords(stored("roles", id, 7, false, false, object{{"name", "Mesero de salón"}}))))
	both.step("history: otro registro llega primero en la carga inicial, con la versión 1",
		sendBatch(installationA, batchBody("flujos-h2", epochOne, "history", 2, historyProgress(4, 2, false),
			roleRecord(2, 1, "Cajero"))),
		expectOK(batchResponse("history", 2, false, 1, 0, 0),
			storedRecords(stored("roles", second, 1, false, false, object{{"name", "Cajero"}}))))
	both.step("history: el mismo registro se lee otra vez en otra parte, ya cambiado: misma versión y otro contenido, sin alerta",
		sendBatch(installationA, batchBody("flujos-h3", epochOne, "history", 3, historyProgress(4, 3, false),
			roleRecord(2, 1, "Cajero de barra"))),
		expectOK(batchResponse("history", 3, false, 0, 1, 0), alerts(pair{"record_changed_same_version", 0}),
			storedRecords(stored("roles", second, 1, false, false, object{{"name", "Cajero"}}))))
	both.step("live: ese cambio llega también por live, con una versión mayor, y es el que queda",
		sendBatch(installationA, liveBatch("flujos-l2", 2, roleRecord(2, 4, "Cajero de barra"))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0),
			storedRecords(stored("roles", second, 4, false, false, object{{"name", "Cajero de barra"}}))))
	both.step("history: un tipo que solo se agrega llega en la carga inicial",
		sendBatch(installationA, batchBody("flujos-h4", epochOne, "history", 4, historyProgress(4, 4, true),
			paymentRecord(1, "100.00", "10.00"))),
		expectOK(batchResponse("history", 4, false, 1, 0, 0)))
	both.step("live: el mismo cobro llega también por live, igual: no cambia nada y no hay alerta",
		sendBatch(installationA, liveBatch("flujos-l3", 3, paymentRecord(1, "100.00", "10.00"))),
		expectOK(batchResponse("live", 3, false, 0, 1, 0), alerts(pair{"record_changed_same_version", 0})))
	both.step("un tipo que solo se agrega nunca cambia: si llega con otro contenido, se conserva el guardado y sí hay alerta, también por history",
		sendBatch(installationA, batchBody("flujos-h5", epochOne, "history", 5, historyProgress(4, 4, true),
			paymentRecord(1, "999.00", "10.00"))),
		expectOK(batchResponse("history", 5, false, 0, 1, 0), alerts(pair{"record_changed_same_version", 1}),
			storedRecords(stored("payments", fixedUUID("payment 1"), 1, false, false, object{{"amount", "100.00"}}))))

	payment := exampleByType("payments")
	quarantine := newScenario("quarantine_does_not_stop_the_batch",
		"Un registro inválido va a cuarentena y los demás registros del lote se aplican.", setup)
	quarantine.step("un lote con un registro válido y dos inválidos",
		sendBatch(installationA, liveBatch("cuarentena-1", 1,
			roleRecord(1, 1, "Mesero"),
			deletedRecord("payments", payment.ID, 1),
			record("users", u("user-waiter"), 1, sampleOf("users", map[string]any{"id": u("user-waiter"), "password_hash": "x"})),
		)),
		expectOK(batchResponse("live", 1, false, 1, 0, 2).with("data", object{{"quarantined_records", 2}}),
			alerts(pair{"record_quarantined", 1}),
			pair{"quarantine", []any{
				object{{"type", "payments"}, {"id", payment.ID}, {"problem", cloudcontract.ProblemAppendOnlyDeleted}},
				object{{"type", "users"}, {"id", u("user-waiter")}, {"problem", cloudcontract.ProblemForbiddenColumn}},
			}}))
	quarantine.step("el registro corregido llega después y la cuarentena queda resuelta",
		sendBatch(installationA, liveBatch("cuarentena-2", 2,
			record("users", u("user-waiter"), 2, sampleOf("users", exampleByType("users").Data)))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0).with("data", object{{"quarantined_records", 1}})))
	return []any{versions.build(), both.build(), quarantine.build(), newTypesScenario(setup).build()}
}

// newTypesScenario arma el escenario de los tipos y campos de la candidata 2: las versiones
// de una partida (restaurant_item_versions), la cancelación de una unidad con su partida y su
// versión (unit_cancellation) y los cortes parciales de un turno (cash_shift_reports).
func newTypesScenario(setup object) *scenarioBuilder {
	itemVersion := exampleByType("restaurant_item_versions")
	cancellation := exampleByType("unit_cancellation")
	shiftReport := exampleByType("cash_shift_reports")
	// copyOf devuelve el «data» de un ejemplo con cambios; un valor nil quita la columna.
	copyOf := func(source example, changes map[string]any) map[string]any {
		data := map[string]any{}
		for name, value := range source.Data {
			data[name] = value
		}
		for name, value := range changes {
			data[name] = value
		}
		return sampleOf(source.Type, data)
	}
	// La partida que se cancela en el ejemplo de unit_cancellation, con sus dos versiones.
	item := cancellation.Data["item_id"].(string)
	secondVersion := cancellation.Data["version_id"].(string)
	firstVersion := u("version-anterior")
	thirdVersion := u("version-posterior")
	version := func(id string, number int, envelopeVersion int) object {
		return record("restaurant_item_versions", id, envelopeVersion,
			copyOf(itemVersion, map[string]any{"id": id, "item_id": item, "version": number}))
	}
	olderCancellation := u("unit-cancelled-2")
	secondReport := u("report-partial-2")

	scenario := newScenario("item_versions_cancellations_and_shift_reports",
		"Los tipos y los campos de la candidata 2. Las versiones de una partida, las cancelaciones de unidades y los cortes parciales de un turno solo se agregan: la version del sobre es siempre 1, aunque data.version de una partida sea 2 o 3.", setup)
	scenario.step("dos versiones de la misma partida: data.version es 1 y 2, y la version del sobre es 1 en las dos",
		sendBatch(installationA, liveBatch("tipos-1", 1, version(firstVersion, 1, 1), version(secondVersion, 2, 1))),
		expectOK(batchResponse("live", 1, false, 2, 0, 0),
			storedRecords(
				stored("restaurant_item_versions", firstVersion, 1, false, false, object{{"item_id", item}, {"version", 1}}),
				stored("restaurant_item_versions", secondVersion, 1, false, false, object{{"item_id", item}, {"version", 2}}),
			)))
	scenario.step("la cancelación de una unidad de esa partida, con los campos nuevos, y otra que no los trae",
		sendBatch(installationA, liveBatch("tipos-2", 2,
			record("unit_cancellation", cancellation.ID, 1, sampleOf("unit_cancellation", cancellation.Data)),
			record("unit_cancellation", olderCancellation, 1, copyOf(cancellation, map[string]any{
				"unit_id": olderCancellation, "event_id": nil, "item_id": nil, "version_id": nil,
				"quantity_before": nil, "table_id": nil, "table_name": nil,
			})))),
		expectOK(batchResponse("live", 2, false, 2, 0, 0),
			storedRecords(
				stored("unit_cancellation", cancellation.ID, 1, false, false, object{
					{"item_id", item}, {"version_id", secondVersion}, {"quantity_before", cancellation.Data["quantity_before"]}}),
				stored("unit_cancellation", olderCancellation, 1, false, false, nil),
			)))
	scenario.step("dos cortes parciales del turno: el segundo cita al primero",
		sendBatch(installationA, liveBatch("tipos-3", 3,
			record("cash_shift_reports", shiftReport.ID, 1, sampleOf("cash_shift_reports", shiftReport.Data)),
			record("cash_shift_reports", secondReport, 1, copyOf(shiftReport, map[string]any{
				"id": secondReport, "sequence": 2, "previous_report_id": shiftReport.ID,
				"covered_from": at("18:00:00"), "covered_to": at("21:00:00"), "created_at": at("21:00:04"),
			})))),
		expectOK(batchResponse("live", 3, false, 2, 0, 0),
			storedRecords(
				stored("cash_shift_reports", shiftReport.ID, 1, false, false, object{{"sequence", 1}}),
				stored("cash_shift_reports", secondReport, 1, false, false, object{{"sequence", 2}, {"previous_report_id", shiftReport.ID}}),
			)))
	scenario.step("la tercera versión de la partida, con su data.version en la version del sobre: va a cuarentena",
		sendBatch(installationA, liveBatch("tipos-4", 4, version(thirdVersion, 3, 3))),
		expectOK(batchResponse("live", 4, false, 0, 0, 1).with("data", object{{"quarantined_records", 1}}),
			alerts(pair{"record_quarantined", 1}),
			pair{"quarantine", []any{
				object{{"type", "restaurant_item_versions"}, {"id", thirdVersion}, {"problem", cloudcontract.ProblemAppendOnlyVersion}},
			}}))
	scenario.step("corregida, con version 1 en el sobre, se aplica y la cuarentena queda resuelta",
		sendBatch(installationA, liveBatch("tipos-5", 5, version(thirdVersion, 3, 1))),
		expectOK(batchResponse("live", 5, false, 1, 0, 0).with("data", object{{"quarantined_records", 0}}),
			storedRecords(stored("restaurant_item_versions", thirdVersion, 1, false, false, object{{"version", 3}})),
			pair{"quarantine", []any{}}))
	return scenario
}

// epochScenarios arma la sección «epoch_scenarios».
func epochScenarios(fixtures *licenseFixtures) []any {
	setup := setupFor(fixtures, "cloud-by-plan", true)
	var scenarios []any

	first := newScenario("first_epoch", "La primera época se acepta con el primer lote, sin alerta.", setup)
	first.step("antes del primer lote no hay época", getStatus(installationA),
		expectOK(object{{"data", object{{"epoch", nil}, {"streams", object{{"live", object{{"last_sequence", 0}}}}}}}}))
	first.step("primer lote", sendBatch(installationA, liveBatch("epoca-1", 1, roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0).with("data", object{{"epoch", epochOne}}),
			alerts(pair{"data_restored", 0})))
	scenarios = append(scenarios, first.build())

	fresh := newScenario("new_epoch", "Una época nueva pasa a ser la vigente: sus secuencias empiezan en 1 y se crea la alerta data_restored.", setup)
	fresh.step("época 1, live 1", sendBatch(installationA, liveBatch("nueva-1", 1, roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	fresh.step("época 1, live 2", sendBatch(installationA, liveBatch("nueva-2", 2, roleRecord(2, 1, "Cajero"))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0)))
	fresh.step("época 2, history 1: se restauró un respaldo",
		sendBatch(installationA, batchBody("nueva-h1", epochTwo, "history", 1, historyProgress(2, 1, false), roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("history", 1, false, 0, 1, 0).with("data", object{{"epoch", epochTwo}}),
			alerts(pair{"data_restored", 1})))
	fresh.step("el estado muestra las secuencias de la época nueva", getStatus(installationA),
		expectOK(object{{"data", object{{"epoch", epochTwo}, {"streams", object{
			{"live", object{{"last_sequence", 0}}},
			{"history", object{{"last_sequence", 1}, {"complete", false}}},
		}}}}}))
	fresh.step("época 2, live 1", sendBatch(installationA, batchBody("nueva-l1", epochTwo, "live", 1, nil, roleRecord(3, 1, "Gerente"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0), alerts(pair{"data_restored", 1})))
	scenarios = append(scenarios, fresh.build())

	previous := newScenario("previous_epoch", "Un lote de una época anterior a la vigente se rechaza: hay dos bases enviando a la vez.", setup)
	previous.step("época 1, live 1", sendBatch(installationA, liveBatch("anterior-1", 1, roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	previous.step("época 2, live 1", sendBatch(installationA, batchBody("anterior-2", epochTwo, "live", 1, nil, roleRecord(2, 1, "Cajero"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	previous.step("época 1 otra vez", sendBatch(installationA, liveBatch("anterior-3", 2, roleRecord(3, 1, "Gerente"))),
		expectError(409, cloudcontract.CodeEpochSuperseded, object{{"current_epoch", epochTwo}},
			alerts(pair{"epoch_superseded", 1})))
	previous.step("la época vigente sigue avanzando",
		sendBatch(installationA, batchBody("anterior-4", epochTwo, "live", 2, nil, roleRecord(3, 1, "Gerente"))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0)))
	scenarios = append(scenarios, previous.build())

	restore := newScenario("restore_marks_missing_records",
		"Después de restaurar un respaldo, la carga inicial nueva trae un registro menos: ese registro se conserva en la nube, marcado como «ya no está en el punto de venta».", setup)
	restore.step("época 1: carga inicial completa con tres registros",
		sendBatch(installationA, batchBody("restaurar-h1", epochOne, "history", 1, historyProgress(3, 3, true),
			roleRecord(1, 1, "Mesero"), roleRecord(2, 1, "Cajero"), roleRecord(3, 1, "Gerente"))),
		expectOK(batchResponse("history", 1, false, 3, 0, 0)))
	restore.step("época 1: un cambio posterior",
		sendBatch(installationA, liveBatch("restaurar-l1", 1, roleRecord(2, 2, "Cajero principal"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	restore.step("época 2: la carga inicial del respaldo restaurado trae solo dos, y el rol 2 con su versión anterior",
		sendBatch(installationA, batchBody("restaurar-h2", epochTwo, "history", 1, historyProgress(2, 2, true),
			roleRecord(1, 1, "Mesero"), roleRecord(2, 1, "Cajero"))),
		expectOK(batchResponse("history", 1, false, 1, 1, 0).with("data", object{{"epoch", epochTwo}, {"missing_after_restore", 1}}),
			alerts(pair{"data_restored", 1}, pair{"records_missing_after_restore", 1}),
			storedRecords(
				stored("roles", roleID(1), 1, false, false, object{{"name", "Mesero"}}),
				stored("roles", roleID(2), 1, false, false, object{{"name", "Cajero"}}),
				stored("roles", roleID(3), 1, false, true, object{{"name", "Gerente"}}),
			)))
	restore.step("si el registro vuelve a llegar, deja de estar marcado",
		sendBatch(installationA, batchBody("restaurar-l2", epochTwo, "live", 1, nil, roleRecord(3, 1, "Gerente"))),
		expectOK(batchResponse("live", 1, false, 0, 1, 0).with("data", object{{"missing_after_restore", 0}}),
			storedRecords(stored("roles", roleID(3), 1, false, false, object{{"name", "Gerente"}}))))
	scenarios = append(scenarios, restore.build())

	legacyBatch := exampleByType("legacy_import_batches")
	cancellation := exampleByType("legacy_cancellations")
	legacyRecords := []any{
		record("legacy_import_batches", legacyBatch.ID, 1, sampleOf("legacy_import_batches", legacyBatch.Data)),
		record("legacy_cancellations", cancellation.ID, 1, sampleOf("legacy_cancellations", cancellation.Data)),
		roleRecord(1, 1, "Mesero"),
	}
	legacy := newScenario("legacy_history_is_not_marked",
		"El historial del sistema anterior no se marca al restaurar, y el estado informa qué lotes del historial ya están completos para no reenviarlos.", setup)
	legacy.step("época 1: carga inicial con el historial anterior",
		sendBatch(installationA, batchBody("historial-h1", epochOne, "history", 1, historyProgress(3, 3, true), legacyRecords...)),
		expectOK(batchResponse("history", 1, false, 3, 0, 0).with("data", object{{"legacy_batches_complete", []any{legacyBatch.ID}}})))
	legacy.step("época 2: la carga inicial ya no reenvía las filas del historial anterior",
		sendBatch(installationA, batchBody("historial-h2", epochTwo, "history", 1, historyProgress(2, 2, true),
			record("legacy_import_batches", legacyBatch.ID, 1, sampleOf("legacy_import_batches", legacyBatch.Data)),
			roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("history", 1, false, 0, 2, 0).with("data", object{
			{"legacy_batches_complete", []any{legacyBatch.ID}}, {"missing_after_restore", 0}}),
			alerts(pair{"data_restored", 1}, pair{"records_missing_after_restore", 0}),
			storedRecords(stored("legacy_cancellations", cancellation.ID, 1, false, false, nil))))
	scenarios = append(scenarios, legacy.build())

	return append(scenarios, legacyScenarios(setup)...)
}

// ----- El historial anterior: lotes completos y lotes reemplazados (contrato, sección 11.5) -----

// legacyLot arma el renglón de un lote de importación del historial anterior. Con replacedBy
// distinto de "", el lote viene con status «replaced»: lo reemplazó ese otro lote.
func legacyLot(id string, version int, replacedBy string) object {
	data := map[string]any{}
	for name, value := range exampleByType("legacy_import_batches").Data {
		data[name] = value
	}
	data["id"] = id
	if replacedBy != "" {
		data["status"] = "replaced"
		data["replaced_at"] = "2026-11-20T17:00:00Z"
		data["replaced_by"] = replacedBy
	}
	return record("legacy_import_batches", id, version, sampleOf("legacy_import_batches", data))
}

// legacyPayment arma un cobro del historial anterior que pertenece a un lote de importación.
func legacyPayment(lot string, legacyID int, amount string) object {
	data := map[string]any{}
	for name, value := range exampleByType("legacy_payments").Data {
		data[name] = value
	}
	data["batch_id"] = lot
	data["legacy_id"] = legacyID
	data["amount"] = amount
	return record("legacy_payments", fmt.Sprintf("%s:%d", lot, legacyID), 1, sampleOf("legacy_payments", data))
}

// legacyPaymentID devuelve el id del cobro del historial anterior de un lote.
func legacyPaymentID(lot string, legacyID int) string {
	return fmt.Sprintf("%s:%d", lot, legacyID)
}

// legacyScenarios arma los escenarios del historial reemplazado, que van en la sección
// «epoch_scenarios»: los cuatro casos reales de la sección 11.5 del contrato. En todos, el
// lote A tiene dos cobros (200.0000) y el lote B, tres (245.5000).
func legacyScenarios(setup object) []any {
	lotA := exampleByType("legacy_import_batches").ID
	lotB := u("legacy-batch-b")

	// La carga inicial de la primera época, con el lote A completo.
	firstLoad := func(scenario *scenarioBuilder, label string) {
		scenario.step("época 1: carga inicial con el lote A y sus dos cobros",
			sendBatch(installationA, batchBody(label, epochOne, "history", 1, historyProgress(4, 4, true),
				legacyLot(lotA, 1, ""), legacyPayment(lotA, 7001, "120.0000"), legacyPayment(lotA, 7002, "80.0000"),
				roleRecord(1, 1, "Mesero"))),
			expectOK(batchResponse("history", 1, false, 4, 0, 0).with("data", object{{"legacy_batches_complete", []any{lotA}}}),
				alerts(pair{"legacy_batch_replaced", 0})))
	}
	// El corte de control de los cobros del historial anterior.
	paymentsCheckpoint := func(label string, rows int, amount string, batchID string) object {
		table := checkpointTable("legacy_payments", rows, pair{"amount", amount})
		if batchID != "" {
			table = append(table, pair{"batch_id", batchID})
		}
		return checkpointRecord(label, table)
	}
	matches := func(label string) []any {
		return []any{object{{"id", fixedUUID("checkpoint " + label)}, {"result", "match"}}}
	}

	replaced := newScenario("legacy_replaced_without_restore",
		"El restaurante importa el historial otra vez, sin restaurar: el lote B reemplaza al A. El lote A queda reemplazado en cuanto llega su renglón con status «replaced», por cualquiera de los dos flujos; sus filas se conservan y dejan de contar. El punto de venta empieza una época nueva a propósito, y el lote B queda completo al cerrarse esa carga inicial.", setup)
	firstLoad(replaced, "reemplazo-h1")
	replaced.step("época 1, live: el lote A llega con status «replaced»: deja de estar en la lista de inmediato",
		sendBatch(installationA, liveBatch("reemplazo-l1", 1, legacyLot(lotA, 5, lotB))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0).with("data", object{{"legacy_batches_complete", []any{}}}),
			alerts(pair{"legacy_batch_replaced", 1}),
			storedRecords(stored("legacy_payments", legacyPaymentID(lotA, 7001), 1, false, false, nil))))
	replaced.step("época 2, history 1: el lote A reemplazado otra vez (sin alerta nueva) y el lote B con su primer cobro",
		sendBatch(installationA, batchBody("reemplazo-h2", epochTwo, "history", 1, historyProgress(7, 3, false),
			legacyLot(lotA, 1, lotB), legacyLot(lotB, 1, ""), legacyPayment(lotB, 7001, "120.0000"))),
		expectOK(batchResponse("history", 1, false, 2, 1, 0).with("data", object{
			{"epoch", epochTwo}, {"legacy_batches_complete", []any{}}}),
			alerts(pair{"data_restored", 1}, pair{"legacy_batch_replaced", 1})))
	replaced.step("época 2, history 2: el resto del lote B, el cierre y el corte del historial: solo cuentan las filas del lote B",
		sendBatch(installationA, batchBody("reemplazo-h3", epochTwo, "history", 2, historyProgress(7, 7, true),
			legacyPayment(lotB, 7002, "80.0000"), legacyPayment(lotB, 7003, "45.5000"), roleRecord(1, 1, "Mesero"),
			paymentsCheckpoint("historial-b", 3, "245.5000", ""))),
		expectOK(batchResponse("history", 2, false, 3, 1, 0).
			with("data", object{{"legacy_batches_complete", []any{lotB}}, {"missing_after_restore", 0}}).
			with("checkpoints", matches("historial-b")),
			alerts(pair{"legacy_batch_replaced", 1}, pair{"control_mismatch", 0}, pair{"records_missing_after_restore", 0}),
			storedRecords(
				stored("legacy_import_batches", lotA, 1, false, false, object{{"status", "replaced"}, {"replaced_by", lotB}}),
				stored("legacy_payments", legacyPaymentID(lotA, 7001), 1, false, false, nil),
				stored("legacy_payments", legacyPaymentID(lotA, 7002), 1, false, false, nil),
			)))
	replaced.step("época 2, live: un corte limitado al lote B con batch_id",
		sendBatch(installationA, batchBody("reemplazo-l2", epochTwo, "live", 1, nil,
			paymentsCheckpoint("historial-b-por-lote", 3, "245.5", lotB))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0).with("checkpoints", matches("historial-b-por-lote")),
			alerts(pair{"control_mismatch", 0})))

	before := newScenario("legacy_restore_before_the_import",
		"Se restaura un respaldo anterior a la importación del historial: la carga inicial de la época nueva no trae ningún lote. Al cerrarla, el lote A queda reemplazado; sus filas se conservan, sin marcar, y dejan de contar.", setup)
	firstLoad(before, "antes-h1")
	before.step("época 2: la carga inicial no trae el lote A; su corte del historial viene en ceros y cuadra",
		sendBatch(installationA, batchBody("antes-h2", epochTwo, "history", 1, historyProgress(2, 2, true),
			roleRecord(1, 1, "Mesero"), paymentsCheckpoint("sin-historial", 0, "0.0000", ""))),
		expectOK(batchResponse("history", 1, false, 1, 1, 0).
			with("data", object{{"epoch", epochTwo}, {"legacy_batches_complete", []any{}}, {"missing_after_restore", 0}}).
			with("checkpoints", matches("sin-historial")),
			alerts(pair{"data_restored", 1}, pair{"legacy_batch_replaced", 1}, pair{"control_mismatch", 0},
				pair{"records_missing_after_restore", 0}),
			storedRecords(
				stored("legacy_import_batches", lotA, 1, false, false, object{{"status", "completed"}}),
				stored("legacy_payments", legacyPaymentID(lotA, 7001), 1, false, false, nil),
			)))
	before.step("el estado ya no informa el lote A", getStatus(installationA),
		expectOK(object{{"data", object{{"epoch", epochTwo}, {"legacy_batches_complete", []any{}}}}}))

	between := newScenario("legacy_restore_between_import_and_replacement",
		"El lote B había reemplazado al A, y se restaura un respaldo tomado entre la importación de A y su reemplazo: en la época nueva llega A con status «completed» y sus filas, y B no llega. Al cerrar la carga inicial, A vuelve a estar vigente y B queda reemplazado.", setup)
	firstLoad(between, "entre-h1")
	between.step("época 2: el lote B reemplaza al A",
		sendBatch(installationA, batchBody("entre-h2", epochTwo, "history", 1, historyProgress(6, 6, true),
			legacyLot(lotA, 1, lotB), legacyLot(lotB, 1, ""), legacyPayment(lotB, 7001, "120.0000"),
			legacyPayment(lotB, 7002, "80.0000"), legacyPayment(lotB, 7003, "45.5000"), roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("history", 1, false, 5, 1, 0).with("data", object{
			{"epoch", epochTwo}, {"legacy_batches_complete", []any{lotB}}}),
			alerts(pair{"data_restored", 1}, pair{"legacy_batch_replaced", 1})))
	between.step("época 3: llega el lote A con «completed» y sus filas, que la nube ya tenía; el lote B no llega",
		sendBatch(installationA, batchBody("entre-h3", epochThree, "history", 1, historyProgress(5, 5, true),
			legacyLot(lotA, 1, ""), legacyPayment(lotA, 7001, "120.0000"), legacyPayment(lotA, 7002, "80.0000"),
			roleRecord(1, 1, "Mesero"), paymentsCheckpoint("historial-a", 2, "200.0000", ""))),
		expectOK(batchResponse("history", 1, false, 2, 3, 0).
			with("data", object{{"epoch", epochThree}, {"legacy_batches_complete", []any{lotA}}, {"missing_after_restore", 0}}).
			with("checkpoints", matches("historial-a")),
			alerts(pair{"data_restored", 2}, pair{"legacy_batch_replaced", 2}, pair{"control_mismatch", 0}),
			storedRecords(
				stored("legacy_import_batches", lotB, 1, false, false, object{{"status", "completed"}}),
				stored("legacy_payments", legacyPaymentID(lotB, 7003), 1, false, false, nil),
			)))

	imported := newScenario("legacy_first_import_while_linked",
		"El restaurante importa su historial por primera vez con la sucursal ya vinculada. Un lote que llega con la carga inicial de su época ya cerrada se guarda, pero no queda completo. El punto de venta empieza una época nueva a propósito, y el lote queda completo al cerrarse esa carga inicial. Nada queda reemplazado.", setup)
	imported.step("época 1: carga inicial sin historial anterior",
		sendBatch(installationA, batchBody("importar-h1", epochOne, "history", 1, historyProgress(1, 1, true),
			roleRecord(1, 1, "Mesero"))),
		expectOK(batchResponse("history", 1, false, 1, 0, 0).with("data", object{{"legacy_batches_complete", []any{}}})))
	imported.step("época 1, live: el lote A llega después del cierre: se guarda, y todavía no está completo",
		sendBatch(installationA, liveBatch("importar-l1", 1, legacyLot(lotA, 2, ""), legacyPayment(lotA, 7001, "120.0000"))),
		expectOK(batchResponse("live", 1, false, 2, 0, 0).with("data", object{{"legacy_batches_complete", []any{}}}),
			alerts(pair{"legacy_batch_replaced", 0})))
	imported.step("época 2, a propósito: la carga inicial trae el lote A con sus filas y lo deja completo",
		sendBatch(installationA, batchBody("importar-h2", epochTwo, "history", 1, historyProgress(5, 5, true),
			legacyLot(lotA, 1, ""), legacyPayment(lotA, 7001, "120.0000"), legacyPayment(lotA, 7002, "80.0000"),
			roleRecord(1, 1, "Mesero"), paymentsCheckpoint("historial-nuevo", 2, "200.0000", ""))),
		expectOK(batchResponse("history", 1, false, 2, 3, 0).
			with("data", object{{"epoch", epochTwo}, {"legacy_batches_complete", []any{lotA}}, {"missing_after_restore", 0}}).
			with("checkpoints", matches("historial-nuevo")),
			alerts(pair{"data_restored", 1}, pair{"legacy_batch_replaced", 0}, pair{"control_mismatch", 0},
				pair{"records_missing_after_restore", 0})))

	return []any{replaced.build(), before.build(), between.build(), imported.build()}
}

// paymentRecord arma un cobro con su importe y su propina.
func paymentRecord(number int, amount string, tip string) object {
	id := fixedUUID(fmt.Sprintf("payment %d", number))
	return record("payments", id, 1, sampleOf("payments", map[string]any{
		"id": id, "method_name": "Efectivo", "is_cash": true, "kind": "general", "amount": amount, "tip": tip,
		"created_at": at("18:10:40"),
	}))
}

// checkpointRecord arma un corte de control.
func checkpointRecord(label string, tables ...any) object {
	id := fixedUUID("checkpoint " + label)
	return record("ledger_checkpoint", id, 1, map[string]any{"taken_at": at("20:00:00"), "tables": tables})
}

// checkpointTable arma el renglón de una tabla en un corte de control.
func checkpointTable(table string, rows int, sums ...pair) object {
	return object{{"table", table}, {"rows", rows}, {"sums", object(sums)}}
}

// checkpointScenarios arma la sección «checkpoint_scenarios».
func checkpointScenarios(fixtures *licenseFixtures) []any {
	setup := setupFor(fixtures, "cloud-by-plan", true)
	refund := exampleByType("payment_refunds")

	control := newScenario("match_and_mismatch", "Un corte de control que cuadra y uno que no. El que no cuadra genera la alerta control_mismatch.", setup)
	control.step("carga inicial completa: tres cobros y una devolución",
		sendBatch(installationA, batchBody("corte-h1", epochOne, "history", 1, historyProgress(4, 4, true),
			paymentRecord(1, "100.00", "10.00"), paymentRecord(2, "250.50", "0.00"), paymentRecord(3, "80.00", "5.50"),
			record("payment_refunds", refund.ID, 1, sampleOf("payment_refunds", map[string]any{"id": refund.ID, "amount": "30.00", "tip": "0.00"})))),
		expectOK(batchResponse("history", 1, false, 4, 0, 0)))
	control.step("un corte que cuadra",
		sendBatch(installationA, liveBatch("corte-l1", 1, checkpointRecord("1",
			checkpointTable("payments", 3, pair{"amount", "430.50"}, pair{"tip", "15.50"}),
			checkpointTable("payment_refunds", 1, pair{"amount", "30.00"})))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0).with("checkpoints",
			[]any{object{{"id", fixedUUID("checkpoint 1")}, {"result", "match"}}}),
			alerts(pair{"control_mismatch", 0})))
	control.step("un cobro nuevo y, después, un corte en el mismo lote: el corte incluye ese cobro",
		sendBatch(installationA, liveBatch("corte-l2", 2,
			paymentRecord(4, "60.00", "0.00"),
			checkpointRecord("2", checkpointTable("payments", 4, pair{"amount", "490.5"}, pair{"tip", "15.50"})))),
		expectOK(batchResponse("live", 2, false, 2, 0, 0).with("checkpoints",
			[]any{object{{"id", fixedUUID("checkpoint 2")}, {"result", "match"}}}),
			alerts(pair{"control_mismatch", 0})))
	control.step("un corte que no cuadra",
		sendBatch(installationA, liveBatch("corte-l3", 3, checkpointRecord("3",
			checkpointTable("payments", 4, pair{"amount", "500.50"}, pair{"tip", "15.50"})))),
		expectOK(batchResponse("live", 3, false, 1, 0, 0).with("checkpoints",
			[]any{object{{"id", fixedUUID("checkpoint 3")}, {"result", "mismatch"}}}),
			alerts(pair{"control_mismatch", 1})))
	control.step("un corte con menos renglones de los que tiene la nube tampoco cuadra",
		sendBatch(installationA, liveBatch("corte-l4", 4, checkpointRecord("4",
			checkpointTable("payments", 3, pair{"amount", "490.50"}, pair{"tip", "15.50"})))),
		expectOK(batchResponse("live", 4, false, 1, 0, 0).with("checkpoints",
			[]any{object{{"id", fixedUUID("checkpoint 4")}, {"result", "mismatch"}}}),
			alerts(pair{"control_mismatch", 2})))

	early := newScenario("not_compared_before_history_completes",
		"Un corte que llega antes de que la carga inicial de la época esté completa se guarda sin comparar: no hay alerta. Ese corte no se vuelve a comparar aunque se reenvíe después del cierre: cada corte se compara una sola vez. Por eso el corte posterior a la carga inicial se manda después del 200 del lote con complete: true.", setup)
	early.step("un corte sin carga inicial completa",
		sendBatch(installationA, liveBatch("temprano-l1", 1,
			paymentRecord(1, "100.00", "10.00"),
			checkpointRecord("temprano", checkpointTable("payments", 99, pair{"amount", "1.00"})))),
		expectOK(batchResponse("live", 1, false, 2, 0, 0).with("checkpoints",
			[]any{object{{"id", fixedUUID("checkpoint temprano")}, {"result", "not_compared"}}}),
			alerts(pair{"control_mismatch", 0})))
	early.step("la carga inicial se cierra",
		sendBatch(installationA, batchBody("temprano-h1", epochOne, "history", 1, historyProgress(1, 1, true),
			paymentRecord(1, "100.00", "10.00"))),
		expectOK(batchResponse("history", 1, false, 0, 1, 0)))
	early.step("el mismo corte, reenviado después del cierre, no se vuelve a comparar: la respuesta trae el resultado guardado",
		sendBatch(installationA, liveBatch("temprano-l2", 2,
			checkpointRecord("temprano", checkpointTable("payments", 99, pair{"amount", "1.00"})))),
		expectOK(batchResponse("live", 2, false, 0, 1, 0).with("checkpoints",
			[]any{object{{"id", fixedUUID("checkpoint temprano")}, {"result", "not_compared"}}}),
			alerts(pair{"control_mismatch", 0})))
	early.step("un corte nuevo, con otro id, sí se compara",
		sendBatch(installationA, liveBatch("temprano-l3", 3,
			checkpointRecord("despues-del-cierre", checkpointTable("payments", 1, pair{"amount", "100.00"}, pair{"tip", "10.00"})))),
		expectOK(batchResponse("live", 3, false, 1, 0, 0).with("checkpoints",
			[]any{object{{"id", fixedUUID("checkpoint despues-del-cierre")}, {"result", "match"}}}),
			alerts(pair{"control_mismatch", 0})))

	// El corte posterior a la carga inicial (contrato, sección 12.3). La carga se lee por partes
	// mientras el restaurante opera: un cobro hecho durante la carga llega por live y, además,
	// en la parte que se leyó después.
	after := newScenario("after_the_initial_load",
		"El corte posterior a la carga inicial. La carga se lee por partes mientras el restaurante sigue operando, y un cobro llega por los dos flujos. El corte sale de una instantánea posterior a la última parte y se manda por live después del 200 del cierre: cuadra, y el cobro repetido cuenta una sola vez. Después, los registros de una instantánea ocupan dos lotes y el corte va al final del último.", setup)
	after.step("history 1: la primera parte de la carga inicial, con dos cobros",
		sendBatch(installationA, batchBody("posterior-h1", epochOne, "history", 1, historyProgress(4, 2, false),
			paymentRecord(1, "100.00", "10.00"), paymentRecord(2, "250.50", "0.00"))),
		expectOK(batchResponse("history", 1, false, 2, 0, 0)))
	after.step("live 1: un cobro hecho durante la carga inicial",
		sendBatch(installationA, liveBatch("posterior-l1", 1, paymentRecord(3, "80.00", "5.50"))),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	after.step("history 2: la última parte trae ese mismo cobro y uno más, y cierra la carga inicial",
		sendBatch(installationA, batchBody("posterior-h2", epochOne, "history", 2, historyProgress(4, 4, true),
			paymentRecord(3, "80.00", "5.50"), paymentRecord(4, "60.00", "0.00"))),
		expectOK(batchResponse("history", 2, false, 1, 1, 0), alerts(pair{"record_changed_same_version", 0})))
	after.step("live 2: después del 200 del cierre, el corte posterior a la carga inicial: cuatro cobros",
		sendBatch(installationA, liveBatch("posterior-l2", 2, checkpointRecord("posterior",
			checkpointTable("payments", 4, pair{"amount", "490.50"}, pair{"tip", "15.50"})))),
		expectOK(batchResponse("live", 2, false, 1, 0, 0).with("checkpoints",
			[]any{object{{"id", fixedUUID("checkpoint posterior")}, {"result", "match"}}}),
			alerts(pair{"control_mismatch", 0})))
	after.step("live 3: el primer lote de una instantánea que ocupa dos: todavía sin corte",
		sendBatch(installationA, liveBatch("posterior-l3", 3, paymentRecord(5, "40.00", "0.00"))),
		expectOK(batchResponse("live", 3, false, 1, 0, 0).with("checkpoints", []any{})))
	after.step("live 4: el último lote de esa instantánea, con el corte al final",
		sendBatch(installationA, liveBatch("posterior-l4", 4,
			paymentRecord(6, "10.00", "2.00"),
			checkpointRecord("diario", checkpointTable("payments", 6, pair{"amount", "540.50"}, pair{"tip", "17.50"})))),
		expectOK(batchResponse("live", 4, false, 2, 0, 0).with("checkpoints",
			[]any{object{{"id", fixedUUID("checkpoint diario")}, {"result", "match"}}}),
			alerts(pair{"control_mismatch", 0})))
	return []any{control.build(), early.build(), after.build()}
}

// linkScenarios arma la sección «link_scenarios».
func linkScenarios(fixtures *licenseFixtures) []any {
	byPlan := fixtures.license("cloud-by-plan")
	without := fixtures.license("without-features")
	var scenarios []any
	sampleLive := func(label string, sequence int) object {
		return liveBatch(label, sequence, roleRecord(sequence, 1, "Mesero"))
	}
	activeCloud := object{{"active", true}, {"reason", "active"}, {"license_id", byPlan.LicenseID},
		{"license_revision", 1}, {"until", "2026-12-16T06:30:00.000000Z"}, {"grace_ends_at", "2026-12-21T06:30:00.000000Z"}}

	active := newScenario("cloud_by_plan_linked_and_active",
		"Una instalación con una licencia que incluye cloud se vincula y sus envíos se aceptan.", setupFor(fixtures, "cloud-by-plan", false))
	active.step("vincular", linkWith(installationA, vectorLinkCode, "cloud-by-plan"),
		expectOK(object{
			{"link", object{{"branch_name", "Centro"}, {"account_name", "Restaurante de Pruebas, S.A. de C.V."}}},
			{"cloud", activeCloud},
			{"data", object{{"epoch", nil}}},
		}, alerts(pair{"link_created", 1}), activeLinks(pair{branchRef, installationA})))
	active.step("enviar un lote", sendBatch(installationA, sampleLive("activa-1", 1)),
		expectOK(batchResponse("live", 1, false, 1, 0, 0).with("cloud", object{{"active", true}, {"reason", "active"}})))
	active.step("consultar el estado", getStatus(installationA),
		expectOK(object{{"link", object{{"branch_name", "Centro"}}}, {"cloud", object{{"active", true}}},
			{"clock", object{{"skew_seconds", 0}, {"warning", false}}}}))
	scenarios = append(scenarios, active.build())

	inactive := newScenario("without_features_linked_but_inactive",
		"Vincular sin cloud sí se permite: la instalación queda vinculada, pero sus envíos se rechazan hasta que entregue una licencia con cloud activa.",
		setupFor(fixtures, "without-features", false))
	inactive.step("vincular", linkWith(installationA, vectorLinkCode, "without-features"),
		expectOK(object{{"cloud", object{{"active", false}, {"reason", "not_in_features"}, {"license_id", without.LicenseID},
			{"license_revision", 1}, {"until", nil}, {"grace_ends_at", nil}}}},
			activeLinks(pair{branchRef, installationA})))
	inactive.step("enviar un lote", sendBatch(installationA, sampleLive("inactiva-1", 1)),
		expectError(403, cloudcontract.CodeCloudInactive, object{{"reason", "not_in_features"}}))
	inactive.step("el estado sí responde", getStatus(installationA),
		expectOK(object{{"cloud", object{{"active", false}, {"reason", "not_in_features"}}},
			{"data", object{{"epoch", nil}}}}))
	inactive.step("entregar la misma licencia no cambia nada", deliverLicense(installationA, "without-features"),
		expectOK(object{{"license", object{{"license_id", without.LicenseID}, {"license_revision", 1}, {"changed", false}}},
			{"cloud", object{{"active", false}}}}))
	scenarios = append(scenarios, inactive.build())

	foreign := newScenario("license_of_another_installation",
		"Una instalación presenta una licencia emitida para otra: se rechaza. La clave de conexión no se consume.",
		setupFor(fixtures, "cloud-by-plan", false))
	foreign.step("la instalación B presenta la licencia de la instalación A", linkWith(installationB, vectorLinkCode, "cloud-by-plan"),
		expectError(422, cloudcontract.CodeLicenseInvalid, object{{"reason", "other_installation"}},
			activeLinks(pair{branchRef, nil})))
	foreign.step("la instalación A sí puede usar la misma clave", linkWith(installationA, vectorLinkCode, "cloud-by-plan"),
		expectOK(object{{"cloud", object{{"active", true}}}}, activeLinks(pair{branchRef, installationA})))
	scenarios = append(scenarios, foreign.build())

	notAssigned := newScenario("license_id_not_assigned_to_the_branch",
		"La licencia es válida, pero su license_id no es el que el propietario registró en la sucursal de la clave.",
		setupFor(fixtures, "without-features", false))
	notAssigned.step("vincular con una licencia de otro license_id", linkWith(installationA, vectorLinkCode, "cloud-by-plan"),
		expectError(422, cloudcontract.CodeLicenseNotAssigned, nil, activeLinks(pair{branchRef, nil})))
	scenarios = append(scenarios, notAssigned.build())

	twoBranches := object{
		{"accounts", []any{object{{"ref", accountRef}, {"name", "Restaurante de Pruebas, S.A. de C.V."}, {"email", "dueno@example.com"}}}},
		{"branches", []any{
			object{{"ref", branchRef}, {"account", accountRef}, {"name", "Centro"}, {"license_id", byPlan.LicenseID}},
			object{{"ref", "sucursal-2"}, {"account", accountRef}, {"name", "Norte"}, {"license_id", without.LicenseID}},
		}},
		{"link_codes", []any{
			object{{"branch", branchRef}, {"code", vectorLinkCode}},
			object{{"branch", "sucursal-2"}, {"code", secondCode}},
		}},
		{"links", []any{}},
	}
	elsewhere := newScenario("pair_already_linked_to_another_branch",
		"Una instalación ya vinculada a una sucursal no puede vincularse a otra sin desvincularse antes.", twoBranches)
	elsewhere.step("vincular a la sucursal Centro", linkWith(installationA, vectorLinkCode, "cloud-by-plan"),
		expectOK(object{{"link", object{{"branch_name", "Centro"}}}}))
	elsewhere.step("la misma instalación intenta vincularse a la sucursal Norte", linkWith(installationA, secondCode, "without-features"),
		expectError(409, cloudcontract.CodeInstallationLinkedElsewhere, nil,
			activeLinks(pair{branchRef, installationA}, pair{"sucursal-2", nil})))
	elsewhere.step("se desvincula de Centro", unlinkSelf(installationA),
		expectOK(object{{"unlinked", true}}, activeLinks(pair{branchRef, nil})))
	elsewhere.step("ahora sí puede vincularse a Norte con la misma clave", linkWith(installationA, secondCode, "without-features"),
		expectOK(object{{"link", object{{"branch_name", "Norte"}}}},
			activeLinks(pair{branchRef, nil}, pair{"sucursal-2", installationA})))
	scenarios = append(scenarios, elsewhere.build())

	twoCodes := setupFor(fixtures, "cloud-by-plan", false).with("link_codes", []any{
		object{{"branch", branchRef}, {"code", vectorLinkCode}},
		object{{"branch", branchRef}, {"code", secondCode}},
	})
	again := newScenario("same_link_repeated",
		"Volver a vincular el mismo par a la misma sucursal no hace nada nuevo y no es error: se conserva la vinculación.", twoCodes)
	again.step("vincular", linkWith(installationA, vectorLinkCode, "cloud-by-plan"),
		expectOK(object{{"link", object{{"branch_name", "Centro"}}}}, alerts(pair{"link_created", 1}), pair{"link_count", 1}))
	again.step("enviar un lote", sendBatch(installationA, sampleLive("repetir-1", 1)),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	again.step("vincular otra vez con una clave nueva", linkWith(installationA, secondCode, "cloud-by-plan"),
		expectOK(object{{"link", object{{"branch_name", "Centro"}}}, {"data", object{{"epoch", epochOne}}}},
			alerts(pair{"link_created", 1}), pair{"link_count", 1}, activeLinks(pair{branchRef, installationA})))
	again.step("las secuencias siguen donde iban", sendBatch(installationA, sampleLive("repetir-2", 2)),
		expectOK(batchResponse("live", 2, false, 1, 0, 0)))
	scenarios = append(scenarios, again.build())

	codes := newScenario("code_used_or_expired",
		"Una clave ya usada, vencida o inexistente da el mismo error, sin decir cuál fue el motivo.", twoCodes)
	codes.step("vincular con la primera clave", linkWith(installationA, vectorLinkCode, "cloud-by-plan"), expectOK(object{}))
	codes.step("desvincularse", unlinkSelf(installationA), expectOK(object{{"unlinked", true}}))
	codes.step("la clave ya usada no sirve", linkWith(installationA, vectorLinkCode, "cloud-by-plan"),
		expectError(422, cloudcontract.CodeLinkCodeInvalid, nil))
	codes.step("una clave que no existe", linkWith(installationA, thirdCode, "cloud-by-plan"),
		expectError(422, cloudcontract.CodeLinkCodeInvalid, nil))
	codes.at("2026-12-02T18:00:01.000000Z")
	codes.step("la segunda clave, 24 horas y un segundo después de generarla", linkWith(installationA, secondCode, "cloud-by-plan"),
		expectError(422, cloudcontract.CodeLinkCodeInvalid, nil, activeLinks(pair{branchRef, nil})))
	scenarios = append(scenarios, codes.build())

	transferSetup := setupFor(fixtures, "self-service-transfer-before", false).with("link_codes", []any{
		object{{"branch", branchRef}, {"code", vectorLinkCode}},
		object{{"branch", branchRef}, {"code", secondCode}},
	})
	transferID := fixtures.license("self-service-transfer-before").LicenseID
	transfer := newScenario("license_transfer_to_another_computer",
		"Transferencia de la licencia: la computadora nueva se vincula con una clave nueva y reemplaza a la anterior. El license_id no cambia, así que la sucursal es la misma.", transferSetup)
	transfer.step("la computadora anterior se vincula", linkWith(installationA, vectorLinkCode, "self-service-transfer-before"),
		expectOK(object{{"cloud", object{{"license_id", transferID}, {"license_revision", 1}}}},
			activeLinks(pair{branchRef, installationA})))
	transfer.step("la computadora anterior entrega el cierre de la transferencia",
		deliverLicense(installationA, "self-service-transfer-closing"),
		expectOK(object{{"license", object{{"license_revision", 2}, {"changed", true}}},
			{"cloud", object{{"active", false}, {"reason", "license_revoked"}}}}))
	transfer.step("la computadora nueva se vincula con la licencia transferida", linkWith(installationB, secondCode, "self-service-transfer-new"),
		expectOK(object{{"link", object{{"branch_name", "Centro"}}}, {"cloud", object{{"license_id", transferID}, {"license_revision", 3}}}},
			alerts(pair{"link_created", 2}), activeLinks(pair{branchRef, installationB}), pair{"link_count", 2}))
	transfer.step("la computadora anterior ya no puede enviar", getStatus(installationA),
		expectError(403, cloudcontract.CodeInstallationUnlinked, object{{"reason", cloudcontract.UnlinkReplaced}},
			alerts(pair{"replaced_installation_active", 1})))
	transfer.step("si insiste el mismo día, la alerta no se repite", getStatus(installationA),
		expectError(403, cloudcontract.CodeInstallationUnlinked, object{{"reason", cloudcontract.UnlinkReplaced}},
			alerts(pair{"replaced_installation_active", 1})))
	transfer.step("la computadora nueva consulta su estado", getStatus(installationB),
		expectOK(object{{"link", object{{"branch_name", "Centro"}}}, {"cloud", object{{"license_revision", 3}}}}))
	scenarios = append(scenarios, transfer.build())

	stale := newScenario("lower_revision_rejected",
		"Una revisión menor que la guardada se rechaza: la nube conserva la más alta.", setupFor(fixtures, "cloud-by-plan", false))
	stale.step("vincular con la revisión 2", linkWith(installationA, vectorLinkCode, "cloud-closing-deactivated"),
		expectOK(object{{"cloud", object{{"active", false}, {"reason", "license_revoked"}, {"license_revision", 2}}}}))
	stale.step("entregar la revisión 1", deliverLicense(installationA, "cloud-by-plan"),
		expectError(422, cloudcontract.CodeLicenseRejected, object{{"reason", "stale_revision"}}))
	stale.step("la nube conserva la revisión 2", getStatus(installationA),
		expectOK(object{{"cloud", object{{"active", false}, {"license_revision", 2}}}}))
	scenarios = append(scenarios, stale.build())

	revoked := newScenario("revoked_closing_delivered",
		"El punto de venta entrega el cierre revocado de su licencia: cloud queda inactiva y los envíos se pausan.",
		setupFor(fixtures, "cloud-by-plan", true))
	revoked.step("con la licencia vigente los lotes se aceptan", sendBatch(installationA, sampleLive("revocada-1", 1)),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	revoked.step("entregar el cierre", deliverLicense(installationA, "cloud-closing-deactivated"),
		expectOK(object{{"license", object{{"license_id", byPlan.LicenseID}, {"license_revision", 2}, {"changed", true}}},
			{"cloud", object{{"active", false}, {"reason", "license_revoked"}, {"license_revision", 2}}}}))
	revoked.step("el lote siguiente se rechaza", sendBatch(installationA, sampleLive("revocada-2", 2)),
		expectError(403, cloudcontract.CodeCloudInactive, object{{"reason", "license_revoked"}}))
	revoked.step("entregar el mismo cierre otra vez no cambia nada", deliverLicense(installationA, "cloud-closing-deactivated"),
		expectOK(object{{"license", object{{"license_revision", 2}, {"changed", false}}}}))
	scenarios = append(scenarios, revoked.build())

	other := newScenario("license_of_another_license_id_delivered",
		"Una licencia válida de la misma instalación, pero de otro license_id, no reemplaza a la de la sucursal.",
		setupFor(fixtures, "cloud-by-plan", true))
	other.step("entregar una licencia de otro license_id", deliverLicense(installationA, "without-features"),
		expectError(422, cloudcontract.CodeLicenseRejected, object{{"reason", "license_not_assigned"}}))
	other.step("la licencia de la sucursal sigue vigente", getStatus(installationA),
		expectOK(object{{"cloud", object{{"active", true}, {"license_id", byPlan.LicenseID}}}}))
	scenarios = append(scenarios, other.build())

	overTime := newScenario("cloud_expires_over_time",
		"La misma licencia, evaluada con la hora de la nube: activa, en tolerancia y vencida.", setupFor(fixtures, "cloud-by-plan", true))
	overTime.step("activa", sendBatch(installationA, sampleLive("tiempo-1", 1)),
		expectOK(batchResponse("live", 1, false, 1, 0, 0).with("cloud", object{{"active", true}, {"reason", "active"}})))
	overTime.at("2026-12-16T06:30:00.000000Z")
	overTime.step("en su «until» empieza la tolerancia: se sigue aceptando", sendBatch(installationA, sampleLive("tiempo-2", 2)),
		expectOK(batchResponse("live", 2, false, 1, 0, 0).with("cloud", object{{"active", true}, {"reason", "grace"}})))
	overTime.at("2026-12-21T06:30:00.000000Z")
	overTime.step("al agotar la tolerancia se rechaza", sendBatch(installationA, sampleLive("tiempo-3", 3)),
		expectError(403, cloudcontract.CodeCloudInactive, object{{"reason", "license_expired"}}))
	overTime.step("el estado sigue respondiendo", getStatus(installationA),
		expectOK(object{{"cloud", object{{"active", false}, {"reason", "license_expired"}}},
			{"data", object{{"streams", object{{"live", object{{"last_sequence", 2}}}}}}}}))
	scenarios = append(scenarios, overTime.build())

	selfUnlink := newScenario("installation_unlinks_itself",
		"La instalación se desvincula. Después, ni ella ni una instalación que nunca se vinculó pueden hacer peticiones.",
		setupFor(fixtures, "cloud-by-plan", true))
	selfUnlink.step("desvincularse", unlinkSelf(installationA),
		expectOK(object{{"unlinked", true}}, activeLinks(pair{branchRef, nil})))
	selfUnlink.step("la instalación desvinculada consulta el estado", getStatus(installationA),
		expectError(403, cloudcontract.CodeInstallationUnlinked, object{{"reason", cloudcontract.UnlinkByInstallation}},
			alerts(pair{"replaced_installation_active", 0})))
	selfUnlink.step("una instalación que nunca se vinculó", getStatus(installationB),
		expectError(403, cloudcontract.CodeInstallationNotLinked, nil))
	scenarios = append(scenarios, selfUnlink.build())

	suspended := newScenario("account_suspended",
		"Con la cuenta suspendida las peticiones se rechazan sin perder nada; al reactivarla todo sigue donde iba.",
		setupFor(fixtures, "cloud-by-plan", true).with("link_codes", []any{
			object{{"branch", branchRef}, {"code", vectorLinkCode}},
			object{{"branch", branchRef}, {"code", secondCode}},
		}))
	suspended.step("un lote antes de la suspensión", sendBatch(installationA, sampleLive("suspendida-1", 1)),
		expectOK(batchResponse("live", 1, false, 1, 0, 0)))
	suspended.step("el administrador suspende la cuenta", adminAction("cuenta-suspender", pair{"account", accountRef}), object{})
	suspended.step("el lote siguiente se rechaza", sendBatch(installationA, sampleLive("suspendida-2", 2)),
		expectError(403, cloudcontract.CodeAccountSuspended, nil))
	suspended.step("el estado también", getStatus(installationA),
		expectError(403, cloudcontract.CodeAccountSuspended, nil))
	suspended.step("una clave de una cuenta suspendida no sirve", linkWith(installationB, secondCode, "cloud-by-plan"),
		expectError(422, cloudcontract.CodeLinkCodeInvalid, nil))
	suspended.step("el administrador reactiva la cuenta", adminAction("cuenta-reactivar", pair{"account", accountRef}), object{})
	suspended.step("el mismo lote ahora se acepta", sendBatch(installationA, sampleLive("suspendida-2", 2)),
		expectOK(batchResponse("live", 2, false, 1, 0, 0)))
	scenarios = append(scenarios, suspended.build())

	adminUnlink := newScenario("unlinked_by_admin",
		"El administrador desvincula la sucursal: la instalación recibe installation_unlinked con el motivo by_admin.",
		setupFor(fixtures, "cloud-by-plan", true))
	adminUnlink.step("el administrador desvincula la sucursal", adminAction("desvincular", pair{"branch", branchRef}), object{})
	adminUnlink.step("la instalación intenta enviar", sendBatch(installationA, sampleLive("admin-1", 1)),
		expectError(403, cloudcontract.CodeInstallationUnlinked, object{{"reason", cloudcontract.UnlinkByAdmin}},
			activeLinks(pair{branchRef, nil})))
	scenarios = append(scenarios, adminUnlink.build())

	clock := newScenario("clock_warning_never_rejects",
		"La hora del punto de venta está dos días adelantada: la nube avisa y crea una alerta por día, pero nunca rechaza.",
		setupFor(fixtures, "cloud-by-plan", true))
	clock.step("un lote firmado con la hora dos días adelantada",
		sendBatch(installationA, sampleLive("reloj-1", 1)).with("pos_time", "2026-12-03T18:01:00.000000Z"),
		expectOK(batchResponse("live", 1, false, 1, 0, 0).with("clock", object{{"skew_seconds", 172800}, {"warning", true}}),
			alerts(pair{"clock_skew", 1})))
	clock.step("otro el mismo día: la alerta no se repite",
		getStatus(installationA).with("pos_time", "2026-12-03T18:02:00.000000Z"),
		expectOK(object{{"clock", object{{"skew_seconds", 172800}, {"warning", true}}}}, alerts(pair{"clock_skew", 1})))
	clock.step("con la hora corregida ya no hay aviso", getStatus(installationA),
		expectOK(object{{"clock", object{{"skew_seconds", 0}, {"warning", false}}}}, alerts(pair{"clock_skew", 1})))
	scenarios = append(scenarios, clock.build())

	return scenarios
}
