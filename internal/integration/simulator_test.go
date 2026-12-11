package integration

import (
	"bytes"
	"context"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/alerts"
	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
	"github.com/eliver-perez/adelpos-cloud/tools/pos-simulator/sim"
)

// Estas pruebas corren el simulador de punto de venta (tools/pos-simulator) contra la nube de
// la prueba, dentro del mismo proceso. El simulador hace lo que hará AD-EL POS: arma lotes
// con datos coherentes, los guarda antes de enviarlos, los envía en orden y manda cortes de
// control. Si la nube guarda algo distinto de lo que se le envió, el corte no cuadra y el
// comando del simulador falla.
//
// scripts/e2e-local.sh hace un recorrido parecido con los programas compilados. Aquí se
// prueba, además, lo que necesita mover el reloj (el vencimiento de la función «cloud»).

// simulatorStart es la hora en que empiezan las pruebas del simulador.
var simulatorStart = time.Date(2026, 12, 3, 20, 30, 0, 0, time.UTC)

// simulator ejecuta comandos del simulador dentro de la prueba: con el reloj de la nube de
// la prueba, sin esperas y con números al azar que se repiten de una corrida a otra.
type simulator struct {
	t      testing.TB
	cloud  *testCloud
	random *rand.ChaCha8
	// client hace las peticiones a la nube. Si es nil se usa el del cliente de referencia.
	client *http.Client
	// timeout es el tiempo máximo de un comando.
	timeout time.Duration
}

// newSimulator prepara el simulador para la nube de una prueba.
func newSimulator(t testing.TB, cloud *testCloud) *simulator {
	t.Helper()
	var seed [32]byte
	copy(seed[:], "simulador contra la nube local..")
	return &simulator{t: t, cloud: cloud, random: rand.NewChaCha8(seed), timeout: 5 * time.Minute}
}

// run ejecuta un comando del simulador y devuelve todo lo que escribió y su código de salida.
func (pos *simulator) run(arguments ...string) (output string, code int) {
	pos.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), pos.timeout)
	defer cancel()
	var out bytes.Buffer
	code = sim.Run(ctx, sim.Environment{
		Args:       arguments,
		Stdout:     &out,
		Stderr:     &out,
		Now:        pos.cloud.clock.Now,
		Random:     pos.random,
		HTTPClient: pos.client,
		Sleep:      func(time.Duration) {},
	})
	return out.String(), code
}

// ok ejecuta un comando que debe terminar bien y devuelve lo que escribió.
func (pos *simulator) ok(arguments ...string) string {
	pos.t.Helper()
	output, code := pos.run(arguments...)
	if code != sim.ExitOK {
		pos.t.Fatalf("«pos-simulator %s» terminó con código %d:\n%s", strings.Join(arguments, " "), code, output)
	}
	return output
}

// fails ejecuta un comando que debe fallar con una explicación que contenga «wanted».
func (pos *simulator) fails(wanted string, arguments ...string) string {
	pos.t.Helper()
	output, code := pos.run(arguments...)
	if code != sim.ExitFailure || !strings.Contains(output, wanted) {
		pos.t.Fatalf("«pos-simulator %s» debía fallar diciendo «%s» y terminó con código %d:\n%s",
			strings.Join(arguments, " "), wanted, code, output)
	}
	return output
}

// link genera una clave de conexión para la sucursal y vincula la instalación de la carpeta.
func (pos *simulator) link(folder string, branchID string) string {
	pos.t.Helper()
	code, err := pos.cloud.admin.GenerateLinkCode(testContext(pos.t), branchID)
	if err != nil {
		pos.t.Fatalf("no se pudo generar la clave de conexión: %v", err)
	}
	return pos.ok("vincular", "--carpeta", folder, "--url", pos.cloud.server.URL, "--clave", code.Code)
}

// outputField devuelve el valor de un renglón «Etiqueta:  valor» de la salida de un comando.
func outputField(t testing.TB, output string, label string) string {
	t.Helper()
	found := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(label) + `:\s*(\S+)`).FindStringSubmatch(output)
	if found == nil {
		t.Fatalf("la salida no trae «%s:»:\n%s", label, output)
	}
	return found[1]
}

// simulatedAccounts devuelve cuántas cuentas tiene la base de una instalación simulada, según
// su comando «estado».
func (pos *simulator) simulatedAccounts(folder string) int64 {
	pos.t.Helper()
	output := pos.ok("estado", "--carpeta", folder)
	found := regexp.MustCompile(`(?m)^\s*Base:.* (\d+) cuentas`).FindStringSubmatch(output)
	if found == nil {
		pos.t.Fatalf("el estado no dice cuántas cuentas tiene la base:\n%s", output)
	}
	accounts, _ := strconv.ParseInt(found[1], 10, 64)
	return accounts
}

// expectSameAccounts comprueba que la nube tenga, sin marcar como perdidas, exactamente las
// cuentas de la base de la instalación.
func (pos *simulator) expectSameAccounts(folder string, branchID string) {
	pos.t.Helper()
	inCloud := pos.cloud.count(
		"SELECT count(*) FROM facts.records WHERE branch_id = $1 AND type = 'restaurant_accounts' AND NOT missing_in_pos AND NOT deleted",
		branchID)
	if inPOS := pos.simulatedAccounts(folder); inCloud != inPOS {
		pos.t.Errorf("la nube tiene %d cuentas vigentes y el punto de venta %d", inCloud, inPOS)
	}
}

// postLoadMatch es lo que escribe el simulador cuando el corte de control posterior a la carga
// inicial cuadra.
const postLoadMatch = "El corte de control posterior a la carga inicial cuadra"

// legacyLots devuelve los lotes del historial anterior que la nube conoce de una sucursal, en
// el orden en que los conoció.
func (cloud *testCloud) legacyLots(branchID string) []string {
	cloud.t.Helper()
	rows, err := cloud.database.Owner.Query(testContext(cloud.t),
		"SELECT legacy_batch_id::text FROM ingest.legacy_batches WHERE branch_id = $1 ORDER BY first_seen_at, legacy_batch_id", branchID)
	if err != nil {
		cloud.t.Fatalf("no se pudieron leer los lotes del historial anterior: %v", err)
	}
	defer rows.Close()
	var lots []string
	for rows.Next() {
		var lot string
		if err := rows.Scan(&lot); err != nil {
			cloud.t.Fatalf("no se pudo leer un lote del historial anterior: %v", err)
		}
		lots = append(lots, lot)
	}
	if err := rows.Err(); err != nil {
		cloud.t.Fatalf("no se pudieron leer los lotes del historial anterior: %v", err)
	}
	return lots
}

// expectNoTrouble comprueba que en todo el recorrido ningún registro fue a cuarentena, ningún
// corte de control dejó de cuadrar y la nube no tuvo que descartar ninguna columna excluida.
func (pos *simulator) expectNoTrouble() {
	pos.t.Helper()
	if quarantined := pos.cloud.count("SELECT count(*) FROM facts.quarantine"); quarantined != 0 {
		pos.t.Errorf("el simulador solo envía registros válidos y hay %d en cuarentena", quarantined)
	}
	for _, alertType := range []string{alerts.TypeControlMismatch, alerts.TypeRecordQuarantined, alerts.TypeRecordChangedSameVersion,
		alerts.TypeBatchIDConflict, alerts.TypeExcludedColumnsDropped} {
		if found := pos.cloud.alertCount(alertType); found != 0 {
			pos.t.Errorf("no debía haber alertas «%s» y hay %d", alertType, found)
		}
	}
}

// TestSimulatorEndToEnd recorre con el simulador la vida de una sucursal: vinculación, carga
// inicial, operación, cortes de control, lote repetido, copia del equipo, vencimiento de la
// función «cloud», cuenta suspendida, restauración de un respaldo y transferencia a otra
// computadora.
func TestSimulatorEndToEnd(t *testing.T) {
	cloud := newLocalCloud(t, simulatorStart, httpapi.Limits{})
	pos := newSimulator(t, cloud)
	ctx := testContext(t)
	first := filepath.Join(t.TempDir(), "sim-a")

	// La instalación, su licencia de desarrollo (30 días de «cloud» y 5 de tolerancia), la
	// cuenta con su sucursal y la vinculación.
	pos.ok("identidad", "crear", "--carpeta", first)
	licenseID := outputField(t, pos.ok("licencia-dev", "--carpeta", first), "license_id")
	owner := cloud.createTenant("Restaurante simulado", licenseID)
	if output := pos.link(first, owner.BranchID); outputField(t, output, "Función cloud") != "activa" {
		t.Fatalf("la vinculación no dejó activa la función cloud:\n%s", output)
	}

	// La carga inicial en varios lotes. Al terminar, el simulador manda solo el corte de
	// control posterior a la carga, que debe cuadrar. En la carga inicial todo viaja con
	// versión 1, también los tipos que cambian.
	const versionsQuery = "SELECT count(*) FROM facts.records WHERE branch_id = $1 AND type = 'restaurant_accounts' AND version > 1"
	output := pos.ok("historial", "--carpeta", first, "--cuentas", "60", "--legacy-ventas", "120", "--por-lote", "400")
	if !strings.Contains(output, "Carga inicial completa") || strings.Count(output, "lote history #") < 3 {
		t.Fatalf("la carga inicial debía subir en varios lotes:\n%s", output)
	}
	if !strings.Contains(output, postLoadMatch) {
		t.Errorf("al terminar la carga inicial debía mandarse su corte de control:\n%s", output)
	}
	if changed := cloud.count("SELECT count(*) FROM facts.records WHERE branch_id = $1 AND version <> 1", owner.BranchID); changed != 0 {
		t.Errorf("en la carga inicial todos los registros debían viajar con versión 1 y hay %d con otra", changed)
	}
	if output := pos.ok("historial", "--carpeta", first); strings.Contains(output, "Corte de control") {
		t.Errorf("el corte posterior a la carga inicial se manda una sola vez por época:\n%s", output)
	}

	// Un rato de operación y el corte de control diario. Lo que cambia por «live» lleva una
	// versión mayor que la de la carga inicial.
	pos.ok("operar", "--carpeta", first, "--cuentas", "12", "--gzip")
	if changed := cloud.count(versionsQuery, owner.BranchID); changed == 0 {
		t.Error("las cuentas que cambiaron por «live» debían quedar con una versión mayor que 1")
	}
	if output := pos.ok("corte-control", "--carpeta", first); !strings.Contains(output, "AD-EL POS manda este corte una vez al día") {
		t.Errorf("el corte diario debía decir cuándo lo manda AD-EL POS:\n%s", output)
	}
	pos.expectSameAccounts(first, owner.BranchID)

	// El mismo lote dos veces no se aplica dos veces; la misma secuencia con otro contenido
	// se rechaza y deja la alerta de una posible copia del equipo.
	pos.ok("repetir", "--carpeta", first)
	pos.ok("copia", "--carpeta", first)
	if found := cloud.alertCount(alerts.TypeSequenceConflict); found != 1 {
		t.Errorf("se esperaba una alerta de secuencia repetida y hay %d", found)
	}

	// Sin internet se acumulan lotes, y al volver se envían en orden.
	if output := pos.ok("sin-internet", "--carpeta", first, "--lotes", "4", "--cuentas", "2"); strings.Count(output, "lote live #") != 4 {
		t.Errorf("debían enviarse los cuatro lotes acumulados:\n%s", output)
	}

	// La función «cloud» vence (30 días más 5 de tolerancia): la nube deja de recibir, el
	// punto de venta sigue operando y guarda sus lotes. Con la licencia renovada los envía.
	cloud.clock.Advance(36 * 24 * time.Hour)
	batches := cloud.count("SELECT count(*) FROM ingest.batches WHERE branch_id = $1", owner.BranchID)
	pos.fails("no recibe datos de esta sucursal", "operar", "--carpeta", first, "--cuentas", "5")
	if after := cloud.count("SELECT count(*) FROM ingest.batches WHERE branch_id = $1", owner.BranchID); after != batches {
		t.Errorf("con la función cloud vencida la nube no debía aceptar lotes: había %d y hay %d", batches, after)
	}
	if output := pos.ok("estado", "--carpeta", first); !strings.Contains(output, "sin confirmar: 1") || outputField(t, output, "Función cloud") != "inactiva" {
		t.Errorf("el lote debía quedar guardado y la función cloud inactiva:\n%s", output)
	}
	pos.ok("licencia-dev", "--carpeta", first)
	if output := pos.ok("licencia-entregar", "--carpeta", first); !strings.Contains(output, "revisión 2 (la nube la guardó)") {
		t.Errorf("la nube debía guardar la revisión 2 de la licencia:\n%s", output)
	}
	if output := pos.ok("operar", "--carpeta", first, "--cuentas", "0"); !strings.Contains(output, "lote live #") {
		t.Errorf("con la licencia renovada debía enviarse el lote guardado:\n%s", output)
	}
	pos.ok("corte-control", "--carpeta", first)

	// Con la cuenta suspendida pasa lo mismo: nada se pierde, y al reactivarla sigue.
	if _, _, err := cloud.admin.SetAccountStatus(ctx, owner.AccountID, true); err != nil {
		t.Fatal(err)
	}
	pos.fails("la cuenta está suspendida", "operar", "--carpeta", first, "--cuentas", "3")
	if _, _, err := cloud.admin.SetAccountStatus(ctx, owner.AccountID, false); err != nil {
		t.Fatal(err)
	}
	pos.ok("operar", "--carpeta", first, "--cuentas", "0")
	pos.ok("corte-control", "--carpeta", first)
	pos.expectSameAccounts(first, owner.BranchID)

	// Se restaura un respaldo anterior a las últimas cuatro cuentas: época nueva, la carga
	// inicial se sube otra vez y la nube conserva, marcado, lo que ya no está.
	const missingQuery = "SELECT count(*) FROM facts.records WHERE branch_id = $1 AND missing_in_pos"
	if missing := cloud.count(missingQuery, owner.BranchID); missing != 0 {
		t.Fatalf("antes de restaurar no debía haber registros marcados y hay %d", missing)
	}
	output = pos.ok("restaurar", "--carpeta", first, "--perder", "4", "--por-lote", "400")
	if !strings.Contains(output, "sus filas no se reenvían") {
		t.Errorf("el historial anterior no debía reenviarse: la nube ya lo tenía completo:\n%s", output)
	}
	if !strings.Contains(output, postLoadMatch) {
		t.Errorf("la carga inicial de la época nueva debía terminar con su corte de control:\n%s", output)
	}
	// Las versiones solo se comparan dentro de una época: en la nueva, todo empieza en 1.
	if changed := cloud.count(versionsQuery+" AND NOT missing_in_pos", owner.BranchID); changed != 0 {
		t.Errorf("en la época nueva las cuentas debían quedar con versión 1 y hay %d con otra", changed)
	}
	restored := cloud.count(missingQuery, owner.BranchID)
	lostAccounts := cloud.count(missingQuery+" AND type = 'restaurant_accounts'", owner.BranchID)
	if restored == 0 || lostAccounts != 4 {
		t.Errorf("debían quedar marcadas las 4 cuentas perdidas y sus registros: %d cuentas, %d registros", lostAccounts, restored)
	}
	if found := cloud.alertCount(alerts.TypeDataRestored); found != 1 {
		t.Errorf("se esperaba una alerta de respaldo restaurado y hay %d", found)
	}
	pos.ok("operar", "--carpeta", first, "--cuentas", "6")
	pos.ok("corte-control", "--carpeta", first)
	pos.expectSameAccounts(first, owner.BranchID)

	// Transferencia: otra computadora, con la misma licencia en su revisión siguiente y el
	// respaldo de la anterior, que sigue vendiendo un rato más.
	second := filepath.Join(t.TempDir(), "sim-b")
	pos.ok("identidad", "crear", "--carpeta", second)
	pos.ok("licencia-dev", "--carpeta", second, "--licencia", licenseID, "--revision", "3")
	pos.ok("restaurar", "--carpeta", second, "--desde", first)
	pos.ok("operar", "--carpeta", first, "--cuentas", "3")
	pos.link(second, owner.BranchID)
	if output := pos.ok("historial", "--carpeta", second, "--por-lote", "400"); !strings.Contains(output, postLoadMatch) {
		t.Errorf("la carga inicial de la computadora nueva debía terminar con su corte de control:\n%s", output)
	}
	if transferred := cloud.count(missingQuery, owner.BranchID); transferred <= restored {
		t.Errorf("lo que vendió la computadora anterior después del respaldo debía quedar marcado: había %d y hay %d", restored, transferred)
	}
	pos.ok("operar", "--carpeta", second, "--cuentas", "5", "--cerrar-turno")
	pos.ok("corte-control", "--carpeta", second)
	pos.expectSameAccounts(second, owner.BranchID)

	// La computadora anterior quedó reemplazada: la nube ya no le recibe, y avisa.
	pos.fails("installation_unlinked, motivo: replaced", "operar", "--carpeta", first, "--cuentas", "2")
	if found := cloud.alertCount(alerts.TypeReplacedInstallationActive); found != 1 {
		t.Errorf("se esperaba una alerta de instalación reemplazada que sigue enviando y hay %d", found)
	}
	if links := cloud.count("SELECT count(*) FROM core.links WHERE branch_id = $1 AND unlinked_at IS NULL", owner.BranchID); links != 1 {
		t.Errorf("la sucursal debía quedar con una sola vinculación activa y tiene %d", links)
	}

	// En todo el recorrido ningún registro fue a cuarentena y ningún corte dejó de cuadrar.
	pos.expectNoTrouble()
}

// TestSimulatorReplacedHistoryAndEpochOnPurpose recorre con el simulador una instalación
// limpia que importa el historial del sistema anterior, se vincula, lo importa otra vez (el
// lote nuevo reemplaza al anterior, y el punto de venta empieza una época nueva) y, ya
// operando, empieza otra época nueva a propósito. Cada carga inicial termina con su corte de
// control, que debe cuadrar.
func TestSimulatorReplacedHistoryAndEpochOnPurpose(t *testing.T) {
	cloud := newLocalCloud(t, simulatorStart, httpapi.Limits{})
	pos := newSimulator(t, cloud)
	command := newCommandLine(t, cloud)
	folder := filepath.Join(t.TempDir(), "sim-limpia")
	const legacyRowsQuery = `SELECT count(*) FROM facts.records
		WHERE branch_id = $1 AND type LIKE 'legacy\_%' AND type <> 'legacy_import_batches' AND data->>'batch_id' = $2`

	pos.ok("identidad", "crear", "--carpeta", folder)
	licenseID := outputField(t, pos.ok("licencia-dev", "--carpeta", folder), "license_id")
	owner := cloud.createTenant("Restaurante con historial", licenseID)
	pos.link(folder, owner.BranchID)

	// La instalación limpia: los catálogos y el historial anterior, sin operación propia.
	output := pos.ok("historial", "--carpeta", folder, "--cuentas", "0", "--legacy-ventas", "150", "--por-lote", "400")
	expectText(t, "la carga inicial", output, "Carga inicial completa", postLoadMatch)
	lots := cloud.legacyLots(owner.BranchID)
	if len(lots) != 1 {
		t.Fatalf("la nube debía conocer un lote del historial anterior y conoce %d", len(lots))
	}
	lotA := lots[0]
	cloud.expectLots("la primera importación", lotA, "vigente")
	rowsA := cloud.count(legacyRowsQuery, owner.BranchID, lotA)
	if rowsA == 0 {
		t.Fatal("la nube debía tener las filas del primer lote")
	}

	// El restaurante importa el historial otra vez. El punto de venta deja el lote anterior
	// como reemplazado y empieza una época nueva: el lote nuevo viaja por «history».
	cloud.clock.Advance(time.Hour)
	output = pos.ok("legacy-importar", "--carpeta", folder, "--legacy-ventas", "180", "--por-lote", "400")
	expectText(t, "el historial importado otra vez", output,
		"Reemplaza al lote "+lotA, "Época nueva a propósito", "Carga inicial completa", postLoadMatch)
	lots = cloud.legacyLots(owner.BranchID)
	if len(lots) != 2 || lots[0] != lotA {
		t.Fatalf("la nube debía conocer dos lotes del historial anterior: %v", lots)
	}
	lotB := lots[1]
	cloud.expectLots("el historial importado otra vez", lotA, alerts.LegacyReplacedByPOS, lotB, "vigente")
	// La nube conserva las filas del lote reemplazado, y tiene las del nuevo.
	if kept := cloud.count(legacyRowsQuery, owner.BranchID, lotA); kept != rowsA {
		t.Errorf("la nube debía conservar las %d filas del lote reemplazado y tiene %d", rowsA, kept)
	}
	if rowsB := cloud.count(legacyRowsQuery, owner.BranchID, lotB); rowsB == 0 || rowsB == rowsA {
		t.Errorf("la nube debía tener las filas del lote nuevo, que son otras: %d", rowsB)
	}
	if found := cloud.alertCount(alerts.TypeLegacyBatchReplaced); found != 1 {
		t.Errorf("se esperaba una alerta de lote reemplazado y hay %d", found)
	}
	if found := cloud.alertCount(alerts.TypeDataRestored); found != 1 {
		t.Errorf("la época nueva debía dejar una alerta y hay %d", found)
	}
	// La base del punto de venta es la misma: no se perdió nada.
	const missingQuery = "SELECT count(*) FROM facts.records WHERE branch_id = $1 AND missing_in_pos"
	if missing := cloud.count(missingQuery, owner.BranchID); missing != 0 {
		t.Errorf("con la misma base no debía quedar marcado ningún registro y hay %d", missing)
	}
	// El estado informa solo el lote vigente, y la línea de comandos muestra los dos.
	if output := pos.ok("estado", "--carpeta", folder); !strings.Contains(output, "completo (lote "+lotB+")") {
		t.Errorf("el estado debía informar completo solo el lote nuevo:\n%s", output)
	}
	expectText(t, "los lotes en «admin registros»", command.ok("admin", "registros", "--sucursal", owner.BranchID),
		lotA, lotB, "REEMPLAZADO: lo indicó el punto de venta", "vigente")

	// Empieza la operación. El corte diario cuenta las tablas completas del historial: para
	// que cuadre, la nube no debe contar las filas que conserva del lote reemplazado.
	cloud.clock.Advance(30 * time.Minute)
	pos.ok("operar", "--carpeta", folder, "--cuentas", "10")
	expectText(t, "el corte diario", pos.ok("corte-control", "--carpeta", folder), "El corte de control cuadra")

	// Una época nueva a propósito, con la misma base: la carga inicial se sube otra vez, sin
	// las filas del historial (la nube ya tiene completo el lote vigente), y nada se pierde.
	epochs := cloud.count("SELECT count(*) FROM ingest.epochs")
	output = pos.ok("epoca-nueva", "--carpeta", folder, "--por-lote", "400")
	expectText(t, "la época a propósito", output,
		"Época nueva a propósito", "sus filas no se reenvían", "Carga inicial completa", postLoadMatch)
	if after := cloud.count("SELECT count(*) FROM ingest.epochs"); after != epochs+1 {
		t.Errorf("la nube debía conocer una época más: había %d y hay %d", epochs, after)
	}
	cloud.expectLots("la época a propósito", lotA, alerts.LegacyReplacedByPOS, lotB, "vigente")
	if found := cloud.alertCount(alerts.TypeLegacyBatchReplaced); found != 1 {
		t.Errorf("el lote ya reemplazado no debía dejar otra alerta: hay %d", found)
	}
	if found := cloud.alertCount(alerts.TypeDataRestored); found != 2 {
		t.Errorf("cada época nueva debía dejar su alerta y hay %d", found)
	}
	if missing := cloud.count(missingQuery, owner.BranchID); missing != 0 {
		t.Errorf("una época a propósito no pierde nada, y hay %d registros marcados", missing)
	}
	if found := cloud.alertCount(alerts.TypeRecordsMissingAfterRestore); found != 0 {
		t.Errorf("no debía haber alertas de registros perdidos y hay %d", found)
	}
	// En la época nueva las versiones empiezan otra vez en 1.
	if changed := cloud.count("SELECT count(*) FROM facts.records WHERE branch_id = $1 AND type = 'restaurant_accounts' AND version <> 1", owner.BranchID); changed != 0 {
		t.Errorf("en la época nueva las cuentas debían quedar con versión 1 y hay %d con otra", changed)
	}

	// La operación sigue en la época nueva.
	cloud.clock.Advance(30 * time.Minute)
	pos.ok("operar", "--carpeta", folder, "--cuentas", "5", "--cerrar-turno")
	pos.ok("corte-control", "--carpeta", folder)
	pos.expectSameAccounts(folder, owner.BranchID)
	pos.expectNoTrouble()
}

// --- Volumen ------------------------------------------------------------------------------

// batchTimer es un http.RoundTripper que mide cuánto tarda la nube en responder cada lote.
type batchTimer struct {
	mutex     sync.Mutex
	durations []time.Duration
}

// RoundTrip implementa http.RoundTripper.
func (timer *batchTimer) RoundTrip(request *http.Request) (*http.Response, error) {
	started := time.Now()
	response, err := http.DefaultTransport.RoundTrip(request)
	if err == nil && strings.HasSuffix(request.URL.Path, "/batches") {
		timer.mutex.Lock()
		timer.durations = append(timer.durations, time.Since(started))
		timer.mutex.Unlock()
	}
	return response, err
}

// take devuelve los tiempos medidos hasta ahora y empieza a medir de nuevo.
func (timer *batchTimer) take() []time.Duration {
	timer.mutex.Lock()
	defer timer.mutex.Unlock()
	taken := timer.durations
	timer.durations = nil
	return taken
}

// average devuelve el promedio de unos tiempos.
func average(durations []time.Duration) time.Duration {
	if len(durations) == 0 {
		return 0
	}
	var total time.Duration
	for _, duration := range durations {
		total += duration
	}
	return total / time.Duration(len(durations))
}

// TestVolume sube una carga inicial del tamaño del historial del primer restaurante: unos
// dos millones de registros en 400 lotes de 5000. Mide cuánto tarda, si los lotes se van
// haciendo más lentos conforme crece la tabla, y cuánto cuestan después un lote de operación
// normal, un corte de control y una restauración con la tabla ya llena.
//
// Después de cada carga inicial el simulador manda solo, por live, el corte de control
// posterior a la carga (contrato, sección 12.3). Ese lote se cuenta y se mide aparte: los
// tiempos «por lote» son solo los de los lotes de la carga.
//
// Tarda varios minutos, así que solo corre cuando se pide:
//
//	ADELCLOUD_VOLUME=1 go test -timeout 60m -run TestVolume -v ./internal/integration/
//
// ADELCLOUD_VOLUME_SALES cambia cuántas ventas del sistema anterior se generan (325000 dan
// los dos millones de registros).
func TestVolume(t *testing.T) {
	if os.Getenv("ADELCLOUD_VOLUME") != "1" {
		t.Skip("La prueba de volumen tarda varios minutos. Para correrla: ADELCLOUD_VOLUME=1 go test -timeout 60m -run TestVolume -v ./internal/integration/")
	}
	const fullSales = 325000
	sales := fullSales
	if text := os.Getenv("ADELCLOUD_VOLUME_SALES"); text != "" {
		parsed, err := strconv.Atoi(text)
		if err != nil || parsed < 1 {
			t.Fatalf("ADELCLOUD_VOLUME_SALES debe ser un número mayor que cero, y vale %q", text)
		}
		sales = parsed
	}

	// Sin límites de peticiones: se mide lo que tarda la nube, no la espera entre lotes.
	cloud := newLocalCloud(t, simulatorStart, httpapi.Limits{})
	timer := &batchTimer{}
	pos := newSimulator(t, cloud)
	pos.client = &http.Client{Transport: timer, Timeout: 10 * time.Minute}
	pos.timeout = 2 * time.Hour
	folder := filepath.Join(t.TempDir(), "sim-volumen")

	pos.ok("identidad", "crear", "--carpeta", folder)
	licenseID := outputField(t, pos.ok("licencia-dev", "--carpeta", folder), "license_id")
	owner := cloud.createTenant("Restaurante de volumen", licenseID)
	pos.link(folder, owner.BranchID)

	// liveBatches cuenta los lotes que la nube guardó por live. En esta prueba, entre un
	// comando y otro, sirve para saber cuántos lotes de corte de control mandó el simulador.
	const liveBatches = "SELECT count(*) FROM ingest.batches WHERE branch_id = $1 AND stream = 'live'"

	// La carga inicial: los catálogos y el historial del sistema anterior, con gzip para que
	// cada lote lleve sus 5000 registros. Al terminar, el simulador manda por live el corte
	// de control posterior a la carga: es el último lote que envía, después del 200 del lote
	// que la cierra.
	started := time.Now()
	output := pos.ok("historial", "--carpeta", folder, "--cuentas", "0", "--legacy-ventas", strconv.Itoa(sales), "--por-lote", "5000", "--gzip")
	elapsed := time.Since(started)
	times := timer.take()

	// Los registros de la carga inicial: los que viajaron en los lotes de history. Una
	// instalación nueva manda cada registro una sola vez.
	records := cloud.count("SELECT coalesce(sum(records_total), 0) FROM ingest.batches WHERE branch_id = $1 AND stream = 'history'", owner.BranchID)
	batches := cloud.count("SELECT count(*) FROM ingest.batches WHERE branch_id = $1 AND stream = 'history'", owner.BranchID)
	checkpointBatches := cloud.count(liveBatches, owner.BranchID)
	if !strings.Contains(output, "Carga inicial completa") || !strings.Contains(output, ": cuadra") {
		t.Fatalf("la carga inicial no terminó con su corte de control cuadrado:\n%s", tail(output, 12))
	}
	if checkpointBatches != 1 {
		t.Fatalf("la carga inicial debía terminar con un solo lote por live, el de su corte de control, y hay %d", checkpointBatches)
	}
	if int(batches+checkpointBatches) != len(times) {
		t.Fatalf("la nube guardó %d lotes y se enviaron %d", batches+checkpointBatches, len(times))
	}
	// El último tiempo es el del lote del corte; los demás, los de la carga inicial.
	checkpointTime := times[len(times)-1]
	times = times[:len(times)-1]
	if sales == fullSales && (batches < 400 || records < 2_000_000) {
		t.Errorf("la prueba completa debía subir al menos 400 lotes y 2,000,000 de registros: fueron %d lotes y %d registros", batches, records)
	}
	if quarantined := cloud.count("SELECT count(*) FROM facts.quarantine"); quarantined != 0 {
		t.Errorf("hay %d registros en cuarentena", quarantined)
	}

	if len(times) == 0 {
		t.Fatal("no se midió ningún lote de la carga inicial")
	}
	slowest := append([]time.Duration(nil), times...)
	sort.Slice(slowest, func(first int, second int) bool { return slowest[first] > slowest[second] })
	edge := min(20, len(times))
	t.Logf("CARGA INICIAL: %d registros en %d lotes, en %s (%.0f registros por segundo)",
		records, batches, elapsed.Round(time.Second), float64(records)/elapsed.Seconds())
	t.Logf("  tiempo de la nube por lote: promedio %s; primeros %d lotes %s; últimos %d lotes %s; el más lento %s",
		average(times).Round(time.Millisecond), edge, average(times[:edge]).Round(time.Millisecond),
		edge, average(times[len(times)-edge:]).Round(time.Millisecond), slowest[0].Round(time.Millisecond))
	t.Logf("  corte de control posterior a la carga inicial (un lote más, por live): la nube tardó %s",
		checkpointTime.Round(time.Millisecond))
	var tableSize, databaseSize string
	if err := cloud.database.Owner.QueryRow(testContext(t),
		"SELECT pg_size_pretty(pg_total_relation_size('facts.records')), pg_size_pretty(pg_database_size(current_database()))",
	).Scan(&tableSize, &databaseSize); err != nil {
		t.Fatal(err)
	}
	t.Logf("  tamaño en disco: facts.records %s (con índices); la base completa %s", tableSize, databaseSize)

	// Con la tabla llena: un rato de operación normal y un corte de control.
	started = time.Now()
	pos.ok("operar", "--carpeta", folder, "--cuentas", "40")
	t.Logf("OPERACIÓN con la tabla llena: 40 cuentas enviadas en %s (la nube tardó %s)",
		time.Since(started).Round(time.Millisecond), average(timer.take()).Round(time.Millisecond))
	started = time.Now()
	pos.ok("corte-control", "--carpeta", folder)
	t.Logf("CORTE DE CONTROL con la tabla llena: %s (la nube tardó %s)",
		time.Since(started).Round(time.Millisecond), average(timer.take()).Round(time.Millisecond))

	// Y una restauración: la carga inicial se sube otra vez (sin el historial anterior, que
	// la nube ya tiene) y la nube recorre los registros de la sucursal para marcar lo perdido.
	// También termina con su corte de control, por live.
	checkpointBatches = cloud.count(liveBatches, owner.BranchID)
	started = time.Now()
	pos.ok("restaurar", "--carpeta", folder, "--perder", "5", "--gzip")
	restoreTimes := timer.take()
	if added := cloud.count(liveBatches, owner.BranchID) - checkpointBatches; added != 1 {
		t.Fatalf("la restauración debía terminar con un solo lote por live, el de su corte de control, y hubo %d", added)
	}
	if len(restoreTimes) < 2 {
		t.Fatalf("la restauración debía mandar al menos un lote de carga y el de su corte, y se midieron %d", len(restoreTimes))
	}
	restoreCheckpoint := restoreTimes[len(restoreTimes)-1]
	restoreTimes = restoreTimes[:len(restoreTimes)-1]
	sort.Slice(restoreTimes, func(first int, second int) bool { return restoreTimes[first] > restoreTimes[second] })
	missing := cloud.count("SELECT count(*) FROM facts.records WHERE branch_id = $1 AND missing_in_pos", owner.BranchID)
	if missing == 0 {
		t.Errorf("después de restaurar debía haber registros marcados como perdidos")
	}
	t.Logf("RESTAURACIÓN con la tabla llena: %s. Lotes de carga: %d (el más lento, que cierra la carga y marca %d registros perdidos: %s). El lote de su corte de control: %s",
		time.Since(started).Round(time.Millisecond), len(restoreTimes), missing, restoreTimes[0].Round(time.Millisecond),
		restoreCheckpoint.Round(time.Millisecond))
	pos.ok("corte-control", "--carpeta", folder)
}

// TestSimulatorChecksTheEnvironmentBeforeLinking comprueba lo que el contrato pide al punto de
// venta antes de vincularse (sección 3.2): consulta GET /api/health y, si la nube es de otro
// entorno, lo dice sin pedir un desafío y sin presentar la clave de conexión, que sigue
// sirviendo.
func TestSimulatorChecksTheEnvironmentBeforeLinking(t *testing.T) {
	cloud := newLocalCloud(t, simulatorStart, httpapi.Limits{})
	pos := newSimulator(t, cloud)
	folder := filepath.Join(t.TempDir(), "sim-entorno")

	pos.ok("identidad", "crear", "--carpeta", folder)
	licenseID := outputField(t, pos.ok("licencia-dev", "--carpeta", folder), "license_id")
	owner := cloud.createTenant("Restaurante de otro entorno", licenseID)
	code, err := cloud.admin.GenerateLinkCode(testContext(t), owner.BranchID)
	if err != nil {
		t.Fatalf("no se pudo generar la clave de conexión: %v", err)
	}

	// La nube de la prueba es «test». Una instalación que firma para «production» no llega a
	// vincular: ni pide el desafío ni presenta la clave.
	output := pos.fails("esta dirección es de otro entorno",
		"vincular", "--carpeta", folder, "--url", cloud.server.URL, "--clave", code.Code, "--entorno", "production")
	if !strings.Contains(output, "la nube es «test» y esta instalación firma para «production»") {
		t.Errorf("el aviso debía decir los dos entornos:\n%s", output)
	}
	if challenges := cloud.count("SELECT count(*) FROM core.challenges"); challenges != 0 {
		t.Errorf("con otro entorno no debía pedirse ningún desafío y hay %d", challenges)
	}
	if used := cloud.count("SELECT count(*) FROM core.link_codes WHERE used_at IS NOT NULL"); used != 0 {
		t.Errorf("la clave de conexión no debía gastarse y hay %d usadas", used)
	}
	if links := cloud.count("SELECT count(*) FROM core.links"); links != 0 {
		t.Errorf("no debía quedar ninguna vinculación y hay %d", links)
	}
	if output := pos.ok("estado", "--carpeta", folder); outputField(t, output, "Vinculada") != "no" {
		t.Errorf("la instalación no debía quedar vinculada ni con la dirección guardada:\n%s", output)
	}

	// Con el entorno correcto, la misma clave sirve.
	output = pos.ok("vincular", "--carpeta", folder, "--url", cloud.server.URL, "--clave", code.Code, "--entorno", "test")
	if outputField(t, output, "Función cloud") != "activa" {
		t.Errorf("la vinculación no dejó activa la función cloud:\n%s", output)
	}
	if used := cloud.count("SELECT count(*) FROM core.link_codes WHERE used_at IS NOT NULL"); used != 1 {
		t.Errorf("la clave de conexión debía quedar usada y hay %d usadas", used)
	}
}

// tail devuelve los últimos renglones de un texto, para los mensajes de las pruebas.
func tail(text string, lines int) string {
	all := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return strings.Join(all, "\n")
}

// TestSimulatorLinksAutomatically recorre con el simulador la conexión automática (contrato,
// sección 5 bis), como la hará AD-EL POS: sin sucursal no hay con quién vincular; con la
// sucursal creada con su license_id, consulta y vincula sin clave; una segunda computadora
// necesita la aprobación del propietario; y desvincular desde la nube apaga la bandera.
func TestSimulatorLinksAutomatically(t *testing.T) {
	cloud := newLocalCloud(t, simulatorStart, httpapi.Limits{})
	pos := newSimulator(t, cloud)
	ctx := testContext(t)
	first := filepath.Join(t.TempDir(), "sim-auto-a")
	second := filepath.Join(t.TempDir(), "sim-auto-b")

	pos.ok("identidad", "crear", "--carpeta", first)
	licenseID := outputField(t, pos.ok("licencia-dev", "--carpeta", first), "license_id")

	// Sin sucursal con ese license_id: la consulta lo dice y sugiere crearla o usar una clave.
	output := pos.fails("branch_not_ready", "vincular-auto", "--carpeta", first, "--url", cloud.server.URL, "--solo-consultar")
	if !strings.Contains(output, "sucursal-crear") || !strings.Contains(output, "vincular --clave") {
		t.Errorf("el rechazo debía decir qué hacer:\n%s", output)
	}

	// Con la sucursal creada, la consulta muestra la cuenta y la sucursal, y no vincula.
	owner := cloud.createTenant("Restaurante Automático", licenseID)
	output = pos.ok("vincular-auto", "--carpeta", first, "--url", cloud.server.URL, "--solo-consultar")
	if !strings.Contains(output, "La nube encontró la sucursal") || !strings.Contains(output, "Solo se consultó") {
		t.Errorf("la consulta no dijo lo esperado:\n%s", output)
	}
	if links := cloud.count("SELECT count(*) FROM core.links"); links != 0 {
		t.Fatalf("la consulta no debía vincular y hay %d vinculaciones", links)
	}

	// Vincula en automático, sube su carga inicial y el corte posterior cuadra.
	output = pos.ok("vincular-auto", "--carpeta", first, "--url", cloud.server.URL)
	if !strings.Contains(output, "Aviso: al conectar") || !strings.Contains(output, "Instalación vinculada con la sucursal") {
		t.Errorf("la vinculación automática no dijo lo esperado:\n%s", output)
	}
	if outputField(t, output, "Función cloud") != "activa" {
		t.Errorf("la vinculación no dejó activa la función cloud:\n%s", output)
	}
	if method := cloud.count("SELECT count(*) FROM ops.audit WHERE action = 'link.create' AND detail->>'method' = 'auto'"); method != 1 {
		t.Errorf("la bitácora debía decir que la vinculación fue automática: %d", method)
	}
	if output := pos.ok("historial", "--carpeta", first, "--cuentas", "8", "--legacy-ventas", "0"); !strings.Contains(output, postLoadMatch) {
		t.Errorf("la carga inicial no terminó con un corte que cuadra:\n%s", tail(output, 10))
	}
	pos.expectSameAccounts(first, owner.BranchID)

	// Otra vez: ya estaba vinculada y conserva su vinculación.
	output = pos.ok("vincular-auto", "--carpeta", first, "--url", cloud.server.URL)
	if !strings.Contains(output, "ya está vinculada") {
		t.Errorf("debía decir que ya estaba vinculada:\n%s", output)
	}
	if links := cloud.count("SELECT count(*) FROM core.links"); links != 1 {
		t.Errorf("debía quedar la misma vinculación y hay %d", links)
	}

	// Una segunda computadora con la licencia transferida: hace falta la aprobación.
	pos.ok("identidad", "crear", "--carpeta", second)
	pos.ok("licencia-dev", "--carpeta", second, "--licencia", licenseID, "--revision", "2")
	output = pos.fails("replacement_pending_approval", "vincular-auto", "--carpeta", second, "--url", cloud.server.URL, "--solo-consultar")
	if !strings.Contains(output, "sin --solo-consultar") {
		t.Errorf("la consulta debía decir cómo pedir la aprobación:\n%s", output)
	}
	if pending := cloud.count("SELECT count(*) FROM core.link_replacements"); pending != 0 {
		t.Errorf("la consulta no debía guardar ninguna solicitud y hay %d", pending)
	}
	output = pos.fails("replacement_pending_approval", "vincular-auto", "--carpeta", second, "--url", cloud.server.URL)
	if !strings.Contains(output, "guardó la solicitud") {
		t.Errorf("la vinculación debía decir que guardó la solicitud:\n%s", output)
	}
	var requestID string
	if err := cloud.database.Owner.QueryRow(ctx,
		"SELECT id::text FROM core.link_replacements WHERE status = 'pending'").Scan(&requestID); err != nil {
		t.Fatalf("debía quedar una solicitud pendiente: %v", err)
	}
	// La primera computadora sigue enviando mientras el propietario decide.
	pos.ok("operar", "--carpeta", first, "--cuentas", "2")

	// Aprobada: la consulta avisa del reemplazo y la vinculación lo hace.
	if _, err := cloud.admin.DecideReplacement(ctx, owner.BranchID, requestID, true); err != nil {
		t.Fatal(err)
	}
	output = pos.ok("vincular-auto", "--carpeta", second, "--url", cloud.server.URL, "--solo-consultar")
	if !strings.Contains(output, "reemplazará") {
		t.Errorf("la consulta debía avisar del reemplazo:\n%s", output)
	}
	pos.ok("vincular-auto", "--carpeta", second, "--url", cloud.server.URL)
	if replaced := cloud.count("SELECT count(*) FROM core.links WHERE unlink_reason = 'replaced'"); replaced != 1 {
		t.Errorf("la vinculación de la primera computadora debía cerrarse con «replaced»: %d", replaced)
	}
	if used := cloud.count("SELECT count(*) FROM core.link_replacements WHERE status = 'used'"); used != 1 {
		t.Errorf("la solicitud debía quedar usada: %d", used)
	}
	pos.fails("installation_unlinked", "operar", "--carpeta", first, "--cuentas", "1")

	// Desvincular desde la nube apaga la conexión automática: la computadora no vuelve sola.
	if _, err := cloud.admin.Unlink(ctx, owner.BranchID, cloudcontract.UnlinkByAdmin); err != nil {
		t.Fatal(err)
	}
	output = pos.fails("auto_link_disabled", "vincular-auto", "--carpeta", second, "--url", cloud.server.URL)
	if !strings.Contains(output, "sucursal-auto --estado encendida") {
		t.Errorf("el rechazo debía decir cómo encenderla:\n%s", output)
	}
	if _, err := cloud.admin.SetAutoLink(ctx, owner.BranchID, true); err != nil {
		t.Fatal(err)
	}
	pos.ok("vincular-auto", "--carpeta", second, "--url", cloud.server.URL)
	pos.expectNoTrouble()
}
