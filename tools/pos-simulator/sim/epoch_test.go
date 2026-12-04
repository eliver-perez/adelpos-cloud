package sim

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloudcontract "adelpos.example/cloud-contract"
)

// Pruebas de lo que el simulador hace desde la candidata 2 del contrato: las versiones según
// el flujo, la época con semilla, la importación repetida del historial del sistema anterior,
// la hora del corte de control diario y las notas de las cuentas.

// TestVersionsFollowTheStream comprueba las versiones con que viaja cada registro: 1 en la
// carga inicial, y en «live» la posición del cambio más 1 en los tipos que cambian.
func TestVersionsFollowTheStream(t *testing.T) {
	current, folder := newRestaurant(t)
	session := current.session(folder)

	mutable, appendOnly := 0, 0
	for _, entry := range session.base.entries {
		if isInternal(entry.Type) {
			continue
		}
		known := cloudcontract.LookupRecordType(entry.Type)
		if known == nil {
			t.Fatalf("el contrato no conoce el tipo «%s»", entry.Type)
		}
		if version := versionOf(entry, cloudcontract.StreamHistory); version != 1 {
			t.Fatalf("%s/%s viajaría en la carga inicial con versión %d", entry.Type, entry.ID, version)
		}
		live := versionOf(entry, cloudcontract.StreamLive)
		switch {
		case known.Mutable:
			mutable++
			if live != entry.Position+1 {
				t.Fatalf("%s/%s cambió en la posición %d y viajaría por «live» con versión %d", entry.Type, entry.ID, entry.Position, live)
			}
		default:
			appendOnly++
			if live != 1 {
				t.Fatalf("%s/%s solo se agrega y viajaría por «live» con versión %d", entry.Type, entry.ID, live)
			}
		}
	}
	if mutable == 0 || appendOnly == 0 {
		t.Fatalf("se esperaban registros de las dos clases: %d que cambian y %d que solo se agregan", mutable, appendOnly)
	}

	// La carga inicial tal como viaja: todos sus registros con versión 1, también los del
	// historial anterior y el corte que la cierra.
	session.startHistory(400, false)
	var total int64
	err := session.historySource(0, func(record any) error {
		total++
		content := record.(map[string]any)
		if version := intOf(content, "version"); version != 1 {
			return fmt.Errorf("%v/%v viaja en la carga inicial con versión %d", content["type"], content["id"], version)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if total != session.state.History.Total || total == 0 {
		t.Errorf("la carga inicial recorrió %d registros y anunciaba %d", total, session.state.History.Total)
	}
}

// TestEpochComesFromItsThreeParts comprueba la época con semilla: la fórmula, y qué parte
// cambia al restaurar un respaldo, al empezar una época a propósito y al pasar el respaldo a
// otra computadora. Una carpeta de la versión anterior del simulador conserva su época.
func TestEpochComesFromItsThreeParts(t *testing.T) {
	// La fórmula, con resultados calculados aparte: md5 de «semilla:OID:clúster», escrito
	// con forma de UUID.
	const seed = "1b4e28ba-2fa1-41d2-883f-0016d3cca427"
	if epoch := epochOf(seed, 16385, 7456891237498123456); epoch != "cb5276a3-5e07-6d4b-a222-80baf241f808" {
		t.Fatalf("la época no sale de la fórmula: %s", epoch)
	}
	if epoch := epochOf(seed, 23042, 7456891237498123456); epoch != "a2d06e8a-6151-f923-4c68-01655fe8c9dc" {
		t.Fatalf("con otro OID la época no sale de la fórmula: %s", epoch)
	}

	// consistent comprueba que la época guardada sea la de sus tres partes.
	consistent := func(what string, state *State) {
		t.Helper()
		if !cloudcontract.IsUUIDv4(state.EpochSeed) || state.DatabaseOID == 0 || state.SystemIdentifier == 0 {
			t.Fatalf("%s: a la época le faltan partes: semilla «%s», OID %d, clúster %d", what, state.EpochSeed, state.DatabaseOID, state.SystemIdentifier)
		}
		if state.Epoch != epochOf(state.EpochSeed, state.DatabaseOID, state.SystemIdentifier) || !cloudcontract.ValidDataEpoch(state.Epoch) {
			t.Fatalf("%s: la época %s no es la de sus partes", what, state.Epoch)
		}
	}

	// Una base nueva: la primera del clúster de su carpeta.
	current, folder := newRestaurant(t)
	created := current.session(folder).state
	consistent("base nueva", created)
	if created.DatabaseOID != firstDatabaseOID {
		t.Errorf("la primera base de un clúster debía tener el OID %d y tiene %d", firstDatabaseOID, created.DatabaseOID)
	}
	if output := current.ok("estado", "--carpeta", folder); !strings.Contains(output, "semilla "+created.EpochSeed) {
		t.Errorf("el estado no muestra las partes de la época:\n%s", output)
	}

	// Restaurar un respaldo en la misma computadora: cambia el OID.
	current.ok("restaurar", "--carpeta", folder, "--perder", "3")
	restored := current.session(folder).state
	consistent("base restaurada", restored)
	if restored.EpochSeed != created.EpochSeed || restored.SystemIdentifier != created.SystemIdentifier ||
		restored.DatabaseOID != firstDatabaseOID+restoredDatabaseOIDStep || restored.Epoch == created.Epoch {
		t.Errorf("al restaurar debía cambiar solo el OID de la base: %+v", restored)
	}

	// Una época a propósito: cambia la semilla, y se olvida lo enviado.
	output := current.ok("epoca-nueva", "--carpeta", folder)
	if !strings.Contains(output, "Época nueva a propósito") || !strings.Contains(output, "no está vinculada") {
		t.Errorf("la salida de «epoca-nueva» no explica lo que pasó:\n%s", output)
	}
	purpose := current.session(folder).state
	consistent("época a propósito", purpose)
	if purpose.EpochSeed == restored.EpochSeed || purpose.DatabaseOID != restored.DatabaseOID ||
		purpose.SystemIdentifier != restored.SystemIdentifier || purpose.Epoch == restored.Epoch {
		t.Errorf("una época a propósito debía cambiar solo la semilla: %+v", purpose)
	}
	if purpose.History.Started || purpose.Live.LastSequence != 0 || len(purpose.Pending) != 0 {
		t.Errorf("con la época nueva debía olvidarse lo enviado: %+v", purpose)
	}

	// El respaldo en otra computadora: la misma semilla y el mismo OID inicial, pero otro
	// clúster. Por eso la fórmula lleva el identificador del clúster.
	other := filepath.Join(t.TempDir(), "sim-b")
	current.ok("identidad", "crear", "--carpeta", other)
	current.ok("restaurar", "--carpeta", other, "--desde", folder)
	moved := current.session(other).state
	consistent("respaldo en otra computadora", moved)
	if moved.EpochSeed != purpose.EpochSeed || moved.DatabaseOID != firstDatabaseOID ||
		moved.SystemIdentifier == purpose.SystemIdentifier || moved.Epoch == purpose.Epoch {
		t.Errorf("en otra computadora debía cambiar el clúster y conservarse la semilla: %+v", moved)
	}

	// Una carpeta de la versión anterior del simulador: una época sin partes. La conserva
	// mientras no necesite otra, y entonces recibe sus partes.
	const oldEpoch = "0123456789abcdef0123456789abcdef"
	old := current.session(other)
	old.state.Epoch, old.state.EpochSeed, old.state.DatabaseOID, old.state.SystemIdentifier = oldEpoch, "", 0, 0
	if err := old.folder.saveState(old.state); err != nil {
		t.Fatal(err)
	}
	current.clock = current.clock.Add(15 * time.Minute)
	current.ok("operar", "--carpeta", other, "--cuentas", "2")
	if kept := current.session(other).state; kept.Epoch != oldEpoch || kept.EpochSeed != "" {
		t.Errorf("una carpeta anterior debía conservar su época al operar: %+v", kept)
	}
	current.ok("epoca-nueva", "--carpeta", other)
	upgraded := current.session(other).state
	consistent("carpeta anterior con época nueva", upgraded)
	if upgraded.Epoch == oldEpoch {
		t.Error("la época de la carpeta anterior debía cambiar")
	}
}

// TestLegacyImportReplacesTheLot comprueba «legacy-importar»: el lote nuevo reemplaza al
// anterior, que queda con status «replaced»; de la carga inicial salen los dos renglones de
// lote y solo las filas del nuevo; y con operación propia no se puede importar.
func TestLegacyImportReplacesTheLot(t *testing.T) {
	current := newHarness(t)
	folder := filepath.Join(t.TempDir(), "sim-limpia")
	current.ok("identidad", "crear", "--carpeta", folder)
	// Una instalación limpia: los catálogos y el historial anterior, sin operación propia.
	current.ok("historial", "--carpeta", folder, "--cuentas", "0", "--legacy-ventas", "300", "--solo-generar")
	before := current.session(folder)
	if before.hasOwnOperation() {
		t.Fatal("una base generada sin cuentas no debía tener operación propia")
	}
	first, epoch := before.state.Legacy, before.state.Epoch

	current.clock = current.clock.Add(2 * time.Hour)
	output := current.ok("legacy-importar", "--carpeta", folder, "--legacy-ventas", "420")
	if !strings.Contains(output, "Reemplaza al lote "+first.BatchID) || !strings.Contains(output, "no está vinculada") {
		t.Errorf("la salida de «legacy-importar» no explica lo que pasó:\n%s", output)
	}
	after := current.session(folder)
	second := after.state.Legacy
	if second == nil || second.BatchID == first.BatchID || second.Sales != 420 {
		t.Fatalf("el lote vigente debía ser uno nuevo, de 420 ventas: %+v", second)
	}
	if after.state.Epoch != epoch {
		t.Error("sin vinculación, importar el historial no debía cambiar la época")
	}

	// Los dos renglones de legacy_import_batches, como los deja AD-EL POS.
	replaced := after.base.Get("legacy_import_batches", first.BatchID)
	imported := after.base.Get("legacy_import_batches", second.BatchID)
	if replaced == nil || imported == nil {
		t.Fatal("la base debía conservar los renglones de los dos lotes")
	}
	if textOf(replaced.Data, "status") != "replaced" || textOf(replaced.Data, "replaced_by") != second.BatchID ||
		textOf(replaced.Data, "replaced_at") != instant(current.clock) || textOf(replaced.Data, "completed_at") == "" {
		t.Errorf("el lote anterior no quedó reemplazado como debe: %v", replaced.Data)
	}
	if textOf(imported.Data, "status") != "completed" || imported.Data["replaced_at"] != nil || imported.Data["replaced_by"] != nil ||
		textOf(imported.Data, "completed_at") != instant(current.clock) {
		t.Errorf("el lote nuevo no quedó completo como debe: %v", imported.Data)
	}
	for _, row := range []*Entry{replaced, imported} {
		checkRecord(t, recordOf(row, cloudcontract.StreamHistory))
	}

	// La carga inicial: los dos renglones de lote, solo las filas del lote nuevo y, al
	// final, el corte que la cierra, limitado al lote nuevo.
	after.startHistory(500, false)
	lots := map[string]string{}
	var rows int64
	var last map[string]any
	err := after.historySource(0, func(record any) error {
		last = record.(map[string]any)
		recordType, _ := last["type"].(string)
		data, _ := last["data"].(map[string]any)
		switch {
		case recordType == "legacy_import_batches":
			lots[last["id"].(string)] = textOf(data, "status")
		case isLegacyRow(recordType):
			rows++
			if textOf(data, "batch_id") != second.BatchID {
				return fmt.Errorf("%s/%v es de un lote que ya no está en la base", recordType, last["id"])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(lots) != 2 || lots[first.BatchID] != "replaced" || lots[second.BatchID] != "completed" {
		t.Errorf("la carga inicial debía llevar los dos renglones de lote con su estado: %v", lots)
	}
	if rows != second.Records {
		t.Errorf("la carga inicial llevó %d filas del historial y el lote nuevo tiene %d", rows, second.Records)
	}
	if last["type"] != "ledger_checkpoint" {
		t.Fatalf("la carga inicial debía cerrar con un corte de control y cierra con «%v»", last["type"])
	}
	for _, table := range last["data"].(map[string]any)["tables"].([]any) {
		if content := table.(map[string]any); content["batch_id"] != second.BatchID {
			t.Errorf("el corte que cierra la carga debía limitarse al lote nuevo: %v", content)
		}
	}

	// El corte diario cuenta las tablas completas del historial: sin batch_id.
	id, _ := after.queueCheckpoint()
	legacyTables := map[string]int64{}
	for _, table := range after.base.Get("ledger_checkpoint", id).Data["tables"].([]any) {
		content := table.(map[string]any)
		name, _ := content["table"].(string)
		if !strings.HasPrefix(name, "legacy_") {
			continue
		}
		if content["batch_id"] != nil {
			t.Errorf("el corte diario no debía limitarse a un lote: %v", content)
		}
		legacyTables[name] = intOf(content, "rows")
	}
	if legacyTables["legacy_sales_recognitions"] != second.RecognitionRows || legacyTables["legacy_payments"] != second.PaymentRows {
		t.Errorf("el corte diario debía contar las filas del lote vigente: %v", legacyTables)
	}

	// Con operación propia, AD-EL POS ya no deja importar.
	current.ok("operar", "--carpeta", folder, "--cuentas", "3")
	if _, stderr, code := current.run("legacy-importar", "--carpeta", folder); code != ExitFailure || !strings.Contains(stderr, "instalación limpia") {
		t.Errorf("con operación propia «legacy-importar» debía fallar con su explicación: %d %s", code, stderr)
	}

	// La primera importación de una base que no tenía historial.
	clean := filepath.Join(t.TempDir(), "sim-sin-historial")
	current.ok("identidad", "crear", "--carpeta", clean)
	current.ok("historial", "--carpeta", clean, "--cuentas", "0", "--legacy-ventas", "0", "--solo-generar")
	if current.session(clean).state.Legacy != nil {
		t.Fatal("la base no debía tener historial anterior")
	}
	if output := current.ok("legacy-importar", "--carpeta", clean, "--legacy-ventas", "50"); !strings.Contains(output, "primera importación") {
		t.Errorf("la salida de la primera importación no lo dice:\n%s", output)
	}
	imports := current.session(clean)
	if imports.state.Legacy == nil || imports.base.Count("legacy_import_batches") != 1 {
		t.Error("la primera importación debía dejar un solo lote, vigente")
	}
}

// TestDailyCheckpointClock comprueba la hora del corte de control diario: la hora de inicio
// del día más el retraso fijo de la instalación, que sale de su server_id.
func TestDailyCheckpointClock(t *testing.T) {
	// Retrasos calculados aparte: los primeros 4 bytes del SHA-256 del server_id, módulo 120.
	for serverID, minutes := range map[string]int{
		"6f1c1e0a-3b5d-4c7e-9a2f-0d4b8e6c1a35": 14,
		"3e6ee9fa-e996-47f9-8059-5e9ccf483e54": 107,
		"c41d8e5a-7b2f-4093-a6d1-e8f7b0c9a2d4": 7,
	} {
		if delay := dailyCheckpointDelay(serverID); delay != time.Duration(minutes)*time.Minute {
			t.Errorf("el retraso de %s debía ser de %d minutos y es de %s", serverID, minutes, delay)
		}
	}

	// Con la hora de inicio del día del restaurante simulado: las 05:00.
	current, folder := newRestaurant(t)
	session := current.session(folder)
	clock, cutoff, delay := dailyCheckpointClock(session.base, "3e6ee9fa-e996-47f9-8059-5e9ccf483e54")
	if clock != "06:47" || cutoff != "05:00" || delay != 107*time.Minute {
		t.Errorf("el corte diario debía salir a las 06:47 (05:00 más 107 minutos): %s, %s, %s", clock, cutoff, delay)
	}
	// Una base sin configuración usa las 05:00 de AD-EL POS.
	if clock, cutoff, _ := dailyCheckpointClock(newBase(), "c41d8e5a-7b2f-4093-a6d1-e8f7b0c9a2d4"); clock != "05:07" || cutoff != "05:00" {
		t.Errorf("sin configuración el corte diario debía salir a las 05:07: %s, %s", clock, cutoff)
	}
}

// TestSomeAccountsCarryNotes comprueba que una de cada cuatro cuentas lleva notas, y que las
// conserva cuando la cuenta cambia de estado.
func TestSomeAccountsCarryNotes(t *testing.T) {
	current, folder := newRestaurant(t)
	session := current.session(folder)
	with, without, closedWith := 0, 0, 0
	for _, row := range session.base.Rows("restaurant_accounts") {
		folio := intOf(row.Data, "folio")
		expected := ""
		if folio%notesEvery == 0 {
			expected = accountNotes[int(folio/notesEvery)%len(accountNotes)]
		}
		notes := textOf(row.Data, "notes")
		if notes != expected {
			t.Fatalf("la cuenta con folio %d trae las notas «%s» y debía traer «%s»", folio, notes, expected)
		}
		switch {
		case notes == "":
			without++
		default:
			with++
			if textOf(row.Data, "state") == "closed" {
				closedWith++
			}
		}
	}
	if with == 0 || closedWith == 0 || without <= with {
		t.Errorf("se esperaban algunas cuentas con notas y la mayoría sin ellas: %d con notas (%d ya cerradas) y %d sin notas", with, closedWith, without)
	}
}
