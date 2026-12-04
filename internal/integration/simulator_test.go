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

	// La carga inicial en varios lotes, un rato de operación y un corte de control.
	output := pos.ok("historial", "--carpeta", first, "--cuentas", "60", "--legacy-ventas", "120", "--por-lote", "400")
	if !strings.Contains(output, "Carga inicial completa") || strings.Count(output, "lote history #") < 3 {
		t.Fatalf("la carga inicial debía subir en varios lotes:\n%s", output)
	}
	pos.ok("operar", "--carpeta", first, "--cuentas", "12", "--gzip")
	pos.ok("corte-control", "--carpeta", first)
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
	pos.ok("historial", "--carpeta", second, "--por-lote", "400")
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
	if quarantined := cloud.count("SELECT count(*) FROM facts.quarantine"); quarantined != 0 {
		t.Errorf("el simulador solo envía registros válidos y hay %d en cuarentena", quarantined)
	}
	for _, alertType := range []string{alerts.TypeControlMismatch, alerts.TypeRecordQuarantined, alerts.TypeRecordChangedSameVersion, alerts.TypeBatchIDConflict} {
		if found := cloud.alertCount(alertType); found != 0 {
			t.Errorf("no debía haber alertas «%s» y hay %d", alertType, found)
		}
	}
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

	// La carga inicial: los catálogos y el historial del sistema anterior, con gzip para que
	// cada lote lleve sus 5000 registros.
	started := time.Now()
	output := pos.ok("historial", "--carpeta", folder, "--cuentas", "0", "--legacy-ventas", strconv.Itoa(sales), "--por-lote", "5000", "--gzip")
	elapsed := time.Since(started)
	times := timer.take()

	records := cloud.count("SELECT count(*) FROM facts.records WHERE branch_id = $1", owner.BranchID)
	batches := cloud.count("SELECT count(*) FROM ingest.batches WHERE branch_id = $1 AND stream = 'history'", owner.BranchID)
	if !strings.Contains(output, "Carga inicial completa") || !strings.Contains(output, ": cuadra") {
		t.Fatalf("la carga inicial no terminó con su corte de control cuadrado:\n%s", tail(output, 12))
	}
	if int(batches) != len(times) {
		t.Errorf("la nube guardó %d lotes y se enviaron %d", batches, len(times))
	}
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
	started = time.Now()
	pos.ok("restaurar", "--carpeta", folder, "--perder", "5", "--gzip")
	restoreTimes := timer.take()
	if len(restoreTimes) == 0 {
		t.Fatal("no se midió ningún lote de la restauración")
	}
	sort.Slice(restoreTimes, func(first int, second int) bool { return restoreTimes[first] > restoreTimes[second] })
	missing := cloud.count("SELECT count(*) FROM facts.records WHERE branch_id = $1 AND missing_in_pos", owner.BranchID)
	if missing == 0 {
		t.Errorf("después de restaurar debía haber registros marcados como perdidos")
	}
	t.Logf("RESTAURACIÓN con la tabla llena: %s en %d lotes (el más lento, que cierra la carga y marca %d registros perdidos: %s)",
		time.Since(started).Round(time.Millisecond), len(restoreTimes), missing, restoreTimes[0].Round(time.Millisecond))
	pos.ok("corte-control", "--carpeta", folder)
}

// tail devuelve los últimos renglones de un texto, para los mensajes de las pruebas.
func tail(text string, lines int) string {
	all := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return strings.Join(all, "\n")
}
