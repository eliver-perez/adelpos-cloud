package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/cli"
	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
)

// Pruebas de la línea de comandos «adelcloud»: los comandos de administración, el
// mantenimiento, las migraciones y el arranque del servidor.

// commandLine ejecuta «adelcloud» dentro de la prueba, contra la base de pruebas.
type commandLine struct {
	t     testing.TB
	cloud *testCloud
	// variables son las variables de entorno del programa.
	variables map[string]string
	// stdin es lo que el programa lee de su entrada (la contraseña del usuario del panel).
	stdin string
}

// newCommandLine prepara la configuración de «adelcloud» para la nube de una prueba.
//
// El host público es local: es la única forma en que el programa acepta las llaves de los
// archivos de prueba.
func newCommandLine(t testing.TB, cloud *testCloud) *commandLine {
	t.Helper()
	keysFile := filepath.Join(t.TempDir(), "license-keys.json")
	if err := os.WriteFile(keysFile, cloud.vectors.TrustedKeys, 0o600); err != nil {
		t.Fatal(err)
	}
	return &commandLine{
		t:     t,
		cloud: cloud,
		variables: map[string]string{
			"ADELCLOUD_ENVIRONMENT":        cloud.vectors.Environment,
			"ADELCLOUD_PUBLIC_HOST":        "localhost:8710",
			"ADELCLOUD_DATABASE_URL":       cloud.database.AppURL,
			"ADELCLOUD_DATABASE_OWNER_URL": cloud.database.OwnerURL,
			"ADELCLOUD_LICENSE_KEYS_FILE":  keysFile,
		},
	}
}

// run ejecuta el programa y devuelve su salida, su salida de errores y su código.
func (current *commandLine) run(arguments ...string) (stdout string, stderr string, code int) {
	current.t.Helper()
	var out, errs bytes.Buffer
	code = cli.Run(testContext(current.t), cli.Environment{
		Args:     arguments,
		Stdin:    strings.NewReader(current.stdin),
		Stdout:   &out,
		Stderr:   &errs,
		Getenv:   func(name string) string { return current.variables[name] },
		Clock:    current.cloud.clock,
		Username: "pruebas",
	})
	return out.String(), errs.String(), code
}

// ok ejecuta un comando que debe terminar bien y devuelve su salida.
func (current *commandLine) ok(arguments ...string) string {
	current.t.Helper()
	stdout, stderr, code := current.run(arguments...)
	if code != cli.ExitOK {
		current.t.Fatalf("«adelcloud %s» terminó con código %d: %s%s", strings.Join(arguments, " "), code, stdout, stderr)
	}
	return stdout
}

// uuidIn busca el identificador que sigue a una etiqueta en la salida de un comando.
func uuidIn(t testing.TB, output string, label string) string {
	t.Helper()
	pattern := regexp.MustCompile(regexp.QuoteMeta(label) + `\s+([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)
	match := pattern.FindStringSubmatch(output)
	if match == nil {
		t.Fatalf("la salida no trae «%s <identificador>»:\n%s", label, output)
	}
	return match[1]
}

// expectText falla si la salida no contiene todos los textos.
func expectText(t testing.TB, what string, output string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(output, fragment) {
			t.Errorf("%s: falta «%s» en la salida:\n%s", what, fragment, output)
		}
	}
}

// TestAdminCommandLine recorre los comandos de administración de principio a fin, como lo
// hará el personal de AD-EL POS: crear la cuenta y la sucursal, generar la clave, vincular,
// revisar lo recibido, atender alertas, suspender, cambiar la licencia y desvincular.
func TestAdminCommandLine(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	command := newCommandLine(t, cloud)
	ctx := testContext(t)

	expectText(t, "listar sin cuentas", command.ok("admin", "listar"), "Todavía no hay cuentas")

	// Cuenta, sucursal y clave.
	output := command.ok("admin", "cuenta-crear", "--nombre", "Restaurante X", "--correo", "dueno@ejemplo.com")
	expectText(t, "cuenta-crear", output, "Cuenta creada", "Restaurante X", "dueno@ejemplo.com")
	accountID := uuidIn(t, output, "Identificador:")

	output = command.ok("admin", "sucursal-crear", "--cuenta", accountID, "--nombre", "Centro", "--licencia", cloudLicenseID)
	expectText(t, "sucursal-crear", output, "Sucursal creada", "Centro", cloudLicenseID)
	branchID := uuidIn(t, output, "Identificador:")

	output = command.ok("admin", "clave-generar", "--sucursal", branchID)
	expectText(t, "clave-generar", output, "Centro (Restaurante X)", "un solo uso", "UTC (la sucursal todavía no envía su zona horaria)")
	code := regexp.MustCompile(`CLD-[0-9A-Z]{4}-[0-9A-Z]{4}-[0-9A-Z]{4}`).FindString(output)
	if code == "" {
		t.Fatalf("clave-generar no mostró la clave:\n%s", output)
	}
	// La clave no queda guardada en ningún lado: ni en la base ni en la bitácora.
	normalized, _ := cloudcontract.NormalizeLinkCode(code)
	leaks := cloud.count(`
		SELECT (SELECT count(*) FROM core.link_codes WHERE code_sha256 = $1 OR code_sha256 = $2)
		     + (SELECT count(*) FROM ops.audit WHERE detail::text LIKE '%' || $1 || '%' OR detail::text LIKE '%' || $2 || '%')`,
		code, normalized)
	if leaks != 0 {
		t.Errorf("la clave de conexión quedó guardada en claro en %d lugares", leaks)
	}

	// El punto de venta se vincula con esa clave y envía su carga inicial.
	client := cloud.client("installation-fixture-a")
	if _, err := client.Link(ctx, code, cloud.vectors.licenseJWS(t, "cloud-by-plan"), "0.19.0"); err != nil {
		t.Fatalf("no se pudo vincular con la clave generada: %v", err)
	}
	history := []map[string]any{
		{
			"type": "establishment", "id": "establishment", "version": 1, "deleted": false,
			"data": map[string]any{
				"name": "Restaurante X", "timezone": "America/Mexico_City", "currency": "MXN",
				"phone": "", "email": "", "address": "", "updated_at": "2026-11-30T10:00:00Z",
			},
		},
		roleRecord("aaaaaaaa-0000-4000-8000-000000000001", 1, "Mesero"),
		roleRecord("aaaaaaaa-0000-4000-8000-000000000002", 1, "Cajero"),
	}
	body := batchBody(t, "bbbbbbbb-0000-4000-8000-000000000001", testEpoch, "history", 1,
		map[string]any{"total_records": 3, "sent_records": 3, "complete": true}, history)
	if _, err := client.SendBatch(ctx, body, false); err != nil {
		t.Fatalf("la carga inicial se rechazó: %v", err)
	}
	live := []map[string]any{
		// Un registro inválido (le falta «name») y uno de un tipo que el contrato no conoce.
		{
			"type": "roles", "id": "aaaaaaaa-0000-4000-8000-000000000003", "version": 1, "deleted": false,
			"data": map[string]any{"id": "aaaaaaaa-0000-4000-8000-000000000003", "code": "role_x"},
		},
		{"type": "future_table", "id": "f-1", "version": 1, "deleted": false, "data": map[string]any{"x": 1}},
	}
	if _, err := client.SendBatch(ctx, batchBody(t, "bbbbbbbb-0000-4000-8000-000000000002", testEpoch, "live", 1, nil, live), false); err != nil {
		t.Fatalf("el lote de cambios se rechazó: %v", err)
	}

	// listar: todo el estado, con las horas en la zona de la sucursal (18:00 UTC son las 12:00).
	output = command.ok("admin", "listar")
	expectText(t, "listar", output,
		"Cuenta: Restaurante X  [activa]", "Sucursal: Centro  [activa]", accountID, branchID, cloudLicenseID,
		"Horas mostradas en:     America/Mexico_City",
		"AD-EL POS:              versión 0.19.0, esquema 32",
		"instalación "+client.ServerID+", desde 2026-12-01 12:00:00",
		"ADEL POS Cloud:       activa",
		"revisión 1",
		"hasta 2026-12-16 00:30:00; con tolerancia, hasta 2026-12-21 00:30:00",
		"Época vigente:        "+testEpoch,
		"Carga inicial:        completa (3 registros); último lote 1",
		"Cambios (live):       último lote 1",
		"En cuarentena:        1 registro(s)",
	)

	// registros: conteo por tipo, con el tipo desconocido marcado.
	output = command.ok("admin", "registros", "--sucursal", branchID)
	expectText(t, "registros", output, "Registros de la sucursal Centro (Restaurante X)", "America/Mexico_City",
		"establishment", "roles", "future_table *", "TOTAL", "Tipo que el contrato no conoce")
	output = command.ok("admin", "registros", "--sucursal", branchID, "--tipo", "roles")
	if strings.Contains(output, "establishment") || !strings.Contains(output, "roles") {
		t.Errorf("registros --tipo roles debía mostrar solo ese tipo:\n%s", output)
	}
	expectText(t, "registros de un tipo sin datos", command.ok("admin", "registros", "--sucursal", branchID, "--tipo", "payments"),
		"No hay registros del tipo payments")

	// cuarentena: el registro inválido, con su problema.
	output = command.ok("admin", "cuarentena", "--sucursal", branchID)
	expectText(t, "cuarentena", output, "Registros sin resolver: 1", "roles aaaaaaaa-0000-4000-8000-000000000003",
		"missing_column en «name»", "2026-12-01 12:00:00")

	// alertas: se listan, se atiende una y deja de salir entre las pendientes.
	output = command.ok("admin", "alertas")
	expectText(t, "alertas", output, "Alertas sin atender: 2", "link_created", "record_quarantined", "Restaurante X / Centro", "SIN ATENDER")
	alertID := uuidIn(t, output[strings.Index(output, "record_quarantined"):], "Identificador:")
	expectText(t, "atender", command.ok("admin", "alertas", "--atender", alertID), "Alerta marcada como atendida", "atendida el 2026-12-01 12:00:00")
	expectText(t, "atender otra vez", command.ok("admin", "alertas", "--atender", alertID), "ya estaba atendida")
	output = command.ok("admin", "alertas")
	if strings.Contains(output, "record_quarantined") || !strings.Contains(output, "Alertas sin atender: 1") {
		t.Errorf("la alerta atendida debía salir de la lista de pendientes:\n%s", output)
	}
	expectText(t, "alertas --todas", command.ok("admin", "alertas", "--todas"), "record_quarantined", "atendida el")

	// Suspender y reactivar la cuenta.
	expectText(t, "cuenta-suspender", command.ok("admin", "cuenta-suspender", "--cuenta", accountID), "Cuenta «Restaurante X» suspendida")
	expectText(t, "cuenta-suspender otra vez", command.ok("admin", "cuenta-suspender", "--cuenta", accountID), "ya estaba suspendida")
	if _, err := client.Status(ctx); apiError(err) == nil || apiError(err).Code != cloudcontract.CodeAccountSuspended {
		t.Errorf("con la cuenta suspendida el estado debía responder account_suspended: %v", err)
	}
	expectText(t, "listar con la cuenta suspendida", command.ok("admin", "listar"), "[SUSPENDIDA]")
	expectText(t, "cuenta-reactivar", command.ok("admin", "cuenta-reactivar", "--cuenta", accountID), "reactivada")
	if _, err := client.Status(ctx); err != nil {
		t.Errorf("con la cuenta reactivada el estado debía responder: %v", err)
	}

	// Cambiar la licencia de la sucursal pausa los envíos; regresarla los reanuda.
	const otherLicense = "10000000-0000-4000-8000-000000000777"
	output = command.ok("admin", "sucursal-licencia", "--sucursal", branchID, "--licencia", otherLicense)
	expectText(t, "sucursal-licencia", output, "Antes:  "+cloudLicenseID, "Ahora:  "+otherLicense, "en pausa")
	status, err := client.Status(ctx)
	if err != nil || status.Cloud.Active || status.Cloud.Reason != "license_missing" {
		t.Errorf("con otra licencia registrada, cloud debía quedar inactiva por license_missing: %+v %v", status, err)
	}
	expectText(t, "listar con otra licencia", command.ok("admin", "listar"), "INACTIVA: la nube no tiene una licencia válida")
	command.ok("admin", "sucursal-licencia", "--sucursal", branchID, "--licencia", cloudLicenseID)
	status, err = client.Status(ctx)
	if err != nil || !status.Cloud.Active {
		t.Errorf("al regresar la licencia, cloud debía volver a estar activa: %+v %v", status, err)
	}

	// Desvincular.
	expectText(t, "listar con la conexión automática", command.ok("admin", "listar"), "Conexión automática:    encendida")
	expectText(t, "desvincular", command.ok("admin", "desvincular", "--sucursal", branchID), "Sucursal desvinculada", client.ServerID,
		"La conexión automática de la sucursal quedó apagada")
	_, err = client.Status(ctx)
	if rejected := apiError(err); rejected == nil || rejected.Code != cloudcontract.CodeInstallationUnlinked || rejected.Details["reason"] != cloudcontract.UnlinkByAdmin {
		t.Errorf("después de desvincular, el estado debía responder installation_unlinked con motivo by_admin: %v", err)
	}
	expectText(t, "listar sin vinculación", command.ok("admin", "listar"), "Vinculación:            ninguna",
		"Conexión automática:    apagada")

	// Encender otra vez la conexión automática desde la terminal.
	expectText(t, "sucursal-auto", command.ok("admin", "sucursal-auto", "--sucursal", branchID, "--estado", "encendida"),
		"Conexión automática encendida")
	expectText(t, "sucursal-auto otra vez", command.ok("admin", "sucursal-auto", "--sucursal", branchID, "--estado", "encendida"),
		"ya estaba encendida")

	// Cada comando quedó en la bitácora, a nombre de quien lo ejecutó.
	rows, err := cloud.database.Owner.Query(ctx, "SELECT DISTINCT action FROM ops.audit WHERE actor = 'admin:pruebas'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var actions []string
	for rows.Next() {
		var action string
		if err := rows.Scan(&action); err != nil {
			t.Fatal(err)
		}
		actions = append(actions, action)
	}
	sort.Strings(actions)
	want := []string{
		"account.create", "account.reactivate", "account.suspend", "admin.alerts", "admin.list", "admin.quarantine",
		"admin.records", "alert.attend", "branch.create", "branch.set_auto_link", "branch.set_license", "link.unlink",
		"link_code.create",
	}
	if strings.Join(actions, ",") != strings.Join(want, ",") {
		t.Errorf("acciones en la bitácora:\n  %v\nse esperaban:\n  %v", actions, want)
	}
}

// TestAdminCommandLineMistakes comprueba que un comando mal escrito se explique en español
// y no cambie nada.
func TestAdminCommandLineMistakes(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	command := newCommandLine(t, cloud)

	cases := []struct {
		name      string
		arguments []string
		code      int
		message   string
	}{
		{"sin comando", nil, cli.ExitUsage, "Uso:"},
		{"comando que no existe", []string{"inventado"}, cli.ExitUsage, "El comando «inventado» no existe"},
		{"admin sin comando", []string{"admin"}, cli.ExitUsage, ""},
		{"admin que no existe", []string{"admin", "inventado"}, cli.ExitUsage, "El comando de administración «inventado» no existe"},
		{"falta una opción", []string{"admin", "cuenta-crear", "--nombre", "X"}, cli.ExitUsage, "le falta la opción --correo"},
		{"opción que no existe", []string{"admin", "cuenta-crear", "--apodo", "X"}, cli.ExitUsage, "no tiene la opción -apodo"},
		{"opción sin valor", []string{"admin", "cuenta-suspender", "--cuenta"}, cli.ExitUsage, "le falta su valor"},
		{"nombre sin comillas", []string{"admin", "cuenta-crear", "--nombre", "Restaurante", "X", "--correo", "a@b.mx"}, cli.ExitUsage, "entre comillas"},
		{"identificador mal escrito", []string{"admin", "cuenta-suspender", "--cuenta", "123"}, cli.ExitFailure, "debe ser un UUID"},
		{"cuenta que no existe", []string{"admin", "cuenta-suspender", "--cuenta", "6f1c2d3e-4a5b-4c6d-8e7f-90a1b2c3d4e5"}, cli.ExitFailure, "No existe una cuenta"},
		{"sucursal que no existe", []string{"admin", "clave-generar", "--sucursal", "6f1c2d3e-4a5b-4c6d-8e7f-90a1b2c3d4e5"}, cli.ExitFailure, "No existe una sucursal"},
		{"correo inválido", []string{"admin", "cuenta-crear", "--nombre", "X", "--correo", "sin-arroba"}, cli.ExitFailure, "El correo no es válido"},
		{"alerta que no existe", []string{"admin", "alertas", "--atender", "6f1c2d3e-4a5b-4c6d-8e7f-90a1b2c3d4e5"}, cli.ExitFailure, "No existe una alerta"},
		{"tipo mal escrito", []string{"admin", "registros", "--sucursal", "6f1c2d3e-4a5b-4c6d-8e7f-90a1b2c3d4e5", "--tipo", "Pagos!"}, cli.ExitUsage, "--tipo"},
		{"api con opciones", []string{"api", "--puerto", "1"}, cli.ExitUsage, "no lleva opciones"},
		{"config sin archivo", []string{"--config"}, cli.ExitUsage, "le falta el archivo"},
	}
	for _, current := range cases {
		stdout, stderr, code := command.run(current.arguments...)
		if code != current.code {
			t.Errorf("%s: código %d, esperado %d (%s%s)", current.name, code, current.code, stdout, stderr)
		}
		if !strings.Contains(stdout+stderr, current.message) {
			t.Errorf("%s: falta «%s» en la salida:\n%s%s", current.name, current.message, stdout, stderr)
		}
	}
	if accounts := cloud.count("SELECT count(*) FROM core.accounts"); accounts != 0 {
		t.Errorf("los comandos mal escritos crearon %d cuentas", accounts)
	}

	// Una licencia solo puede estar en una sucursal.
	accountID := uuidIn(t, command.ok("admin", "cuenta-crear", "--nombre", "Uno", "--correo", "uno@ejemplo.com"), "Identificador:")
	command.ok("admin", "sucursal-crear", "--cuenta", accountID, "--nombre", "Centro", "--licencia", cloudLicenseID)
	_, stderr, code := command.run("admin", "sucursal-crear", "--cuenta", accountID, "--nombre", "Norte", "--licencia", cloudLicenseID)
	if code != cli.ExitFailure || !strings.Contains(stderr, "ya está registrada en la sucursal «Centro»") {
		t.Errorf("registrar dos veces la misma licencia debía rechazarse: código %d, %s", code, stderr)
	}

	// Sin la conexión del dueño no hay administración.
	delete(command.variables, "ADELCLOUD_DATABASE_OWNER_URL")
	_, stderr, code = command.run("admin", "listar")
	if code != cli.ExitFailure || !strings.Contains(stderr, "ADELCLOUD_DATABASE_OWNER_URL") {
		t.Errorf("sin la conexión del dueño debía fallar explicándolo: código %d, %s", code, stderr)
	}
}

// TestMaintenanceAndMigrateCommands comprueba el mantenimiento diario y que migrar una base
// al día no cambia nada.
func TestMaintenanceAndMigrateCommands(t *testing.T) {
	cloud, owner, client := linkedCloud(t, httpapi.Limits{})
	command := newCommandLine(t, cloud)
	ctx := testContext(t)

	// Un lote, un desafío sin usar y una clave sin usar.
	body := batchBody(t, "bbbbbbbb-0000-4000-8000-000000000001", testEpoch, "live", 1, nil,
		[]map[string]any{roleRecord("aaaaaaaa-0000-4000-8000-000000000001", 1, "Mesero")})
	if _, err := client.SendBatch(ctx, body, false); err != nil {
		t.Fatal(err)
	}
	if _, err := client.RequestChallenge(ctx, cloudcontract.PurposeRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := cloud.admin.GenerateLinkCode(ctx, owner.BranchID); err != nil {
		t.Fatal(err)
	}

	// El mismo día no hay nada que limpiar, salvo los desafíos ya vencidos (ninguno).
	output := command.ok("maintenance")
	expectText(t, "mantenimiento del mismo día", output, "Mantenimiento terminado",
		"Desafíos vencidos borrados: 0", "Lotes originales depurados (más de 30 días): 0", "Claves de conexión vencidas cerradas: 0")
	if raw := cloud.count("SELECT count(*) FROM ingest.batches WHERE raw IS NOT NULL"); raw != 1 {
		t.Fatalf("el lote debía conservar su cuerpo original: %d", raw)
	}

	// Dos días después: vencieron los desafíos y la clave, pero el lote sigue dentro de la retención.
	cloud.clock.Advance(48 * time.Hour)
	output = command.ok("maintenance")
	expectText(t, "mantenimiento a los dos días", output, "Lotes originales depurados (más de 30 días): 0", "Claves de conexión vencidas cerradas: 1")
	if remaining := cloud.count("SELECT count(*) FROM core.challenges"); remaining != 0 {
		t.Errorf("quedaron %d desafíos vencidos", remaining)
	}

	// Treinta y un días después se depura el cuerpo del lote; el renglón y su hash se quedan,
	// y un reenvío del mismo lote todavía se reconoce como repetido.
	cloud.clock.Advance(29 * 24 * time.Hour)
	output = command.ok("maintenance")
	expectText(t, "mantenimiento al mes", output, "Lotes originales depurados (más de 30 días): 1")
	if raw := cloud.count("SELECT count(*) FROM ingest.batches WHERE raw IS NULL AND raw_purged_at IS NOT NULL AND content_sha256 <> ''"); raw != 1 {
		t.Errorf("el lote depurado debía conservar su renglón y su hash")
	}
	if stored := cloud.count("SELECT count(*) FROM facts.records"); stored != 1 {
		t.Errorf("el mantenimiento no debe tocar los registros: quedaron %d", stored)
	}
	// La licencia de los vectores ya venció a esas fechas, así que el reenvío responde
	// «cloud_inactive»: la limpieza no cambia las reglas.
	if _, err := client.SendBatch(ctx, body, false); apiError(err) == nil || apiError(err).Code != cloudcontract.CodeCloudInactive {
		t.Errorf("con la licencia vencida el reenvío debía responder cloud_inactive: %v", err)
	}
	if runs := cloud.count("SELECT count(*) FROM ops.audit WHERE action = 'maintenance.run' AND actor = 'system'"); runs != 3 {
		t.Errorf("las corridas de mantenimiento en la bitácora son %d, se esperaban 3", runs)
	}

	expectText(t, "migrate con la base al día", command.ok("migrate"), "ya estaba al día")
}

// TestAPICommand arranca «adelcloud api» de verdad, en un puerto libre, y comprueba la
// respuesta de salud, las rutas que no existen y el apagado ordenado.
func TestAPICommand(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	command := newCommandLine(t, cloud)
	command.variables["ADELCLOUD_LISTEN"] = freeAddress(t)

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ready := make(chan string, 1)
	finished := make(chan int, 1)
	var logs bytes.Buffer
	go func() {
		finished <- cli.Run(ctx, cli.Environment{
			Args:   []string{"api"},
			Stdout: io.Discard,
			Stderr: &logs,
			Getenv: func(name string) string { return command.variables[name] },
			Ready:  func(address string) { ready <- address },
		})
	}()

	var address string
	select {
	case address = <-ready:
	case code := <-finished:
		t.Fatalf("«adelcloud api» terminó al arrancar con código %d: %s", code, logs.String())
	case <-time.After(30 * time.Second):
		t.Fatal("«adelcloud api» no arrancó a tiempo")
	}

	response, err := http.Get("http://" + address + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	var health map[string]any
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatalf("la respuesta de salud no es JSON: %s", body)
	}
	if response.StatusCode != 200 || len(health) != 2 || health["status"] != "ok" || health["environment"] != "test" {
		t.Errorf("salud: %d %s", response.StatusCode, body)
	}

	for route, want := range map[string]int{"/": 404, "/api/v1/nada": 404, "/api/v1/status/": 404} {
		response, err := http.Get("http://" + address + route)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != want || errorCodeOf(body) != "not_found" {
			t.Errorf("GET %s: %d %s", route, response.StatusCode, body)
		}
	}
	response, err = http.Post("http://"+address+"/api/health", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != 405 || errorCodeOf(body) != "method_not_allowed" || response.Header.Get("Allow") != "GET" {
		t.Errorf("POST /api/health: %d %s (Allow: %q)", response.StatusCode, body, response.Header.Get("Allow"))
	}

	stop()
	select {
	case code := <-finished:
		if code != cli.ExitOK {
			t.Errorf("«adelcloud api» terminó con código %d: %s", code, logs.String())
		}
	case <-time.After(45 * time.Second):
		t.Fatal("«adelcloud api» no se detuvo a tiempo")
	}
}

// TestAPIRefusesUnsafeConfiguration comprueba que el servidor se niegue a arrancar con una
// configuración insegura.
func TestAPIRefusesUnsafeConfiguration(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})

	cases := []struct {
		name    string
		change  func(variables map[string]string)
		message string
	}{
		{
			"llaves de prueba con un host público",
			func(variables map[string]string) { variables["ADELCLOUD_PUBLIC_HOST"] = "cloud.sicrat.com" },
			"solo se admiten en una nube local",
		},
		{
			"llaves de otro entorno",
			func(variables map[string]string) { variables["ADELCLOUD_ENVIRONMENT"] = "production" },
			"el servicio es del entorno \"production\"",
		},
		{
			"la API con el usuario dueño",
			func(variables map[string]string) {
				variables["ADELCLOUD_DATABASE_URL"] = variables["ADELCLOUD_DATABASE_OWNER_URL"]
			},
			"es dueño de tablas de la nube",
		},
		{
			"escuchar fuera de la propia máquina",
			func(variables map[string]string) { variables["ADELCLOUD_LISTEN"] = "0.0.0.0:8710" },
			"debe ser una dirección de la propia máquina",
		},
		{
			"sin archivo de llaves",
			func(variables map[string]string) { delete(variables, "ADELCLOUD_LICENSE_KEYS_FILE") },
			"falta ADELCLOUD_LICENSE_KEYS_FILE",
		},
		{
			"sin conexión a la base",
			func(variables map[string]string) { delete(variables, "ADELCLOUD_DATABASE_URL") },
			"falta ADELCLOUD_DATABASE_URL",
		},
	}
	for _, current := range cases {
		command := newCommandLine(t, cloud)
		command.variables["ADELCLOUD_LISTEN"] = freeAddress(t)
		current.change(command.variables)
		_, stderr, code := command.run("api")
		if code != cli.ExitFailure || !strings.Contains(stderr, current.message) {
			t.Errorf("%s: debía negarse a arrancar con «%s»; código %d, salida: %s", current.name, current.message, code, stderr)
		}
		// El mensaje nunca repite la contraseña de la base.
		if strings.Contains(stderr, "@127.0.0.1") {
			t.Errorf("%s: el mensaje de error muestra la cadena de conexión: %s", current.name, stderr)
		}
	}
}

// TestConfigFile comprueba la opción --config: lee las variables de un archivo, y las del
// entorno tienen preferencia.
func TestConfigFile(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	command := newCommandLine(t, cloud)

	var content strings.Builder
	content.WriteString("# Configuración de prueba\n\n")
	for name, value := range command.variables {
		content.WriteString(name + "=" + value + "\n")
	}
	content.WriteString("ADELCLOUD_RAW_BATCH_RETENTION_DAYS=\"7\"\n")
	file := filepath.Join(t.TempDir(), "admin.env")
	if err := os.WriteFile(file, []byte(content.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	// Todo viene del archivo.
	command.variables = map[string]string{}
	expectText(t, "listar con --config", command.ok("--config", file, "admin", "listar"), "Todavía no hay cuentas")
	expectText(t, "mantenimiento con --config", command.ok("--config="+file, "maintenance"), "más de 7 días")

	// El entorno gana.
	command.variables["ADELCLOUD_RAW_BATCH_RETENTION_DAYS"] = "9"
	expectText(t, "el entorno tiene preferencia", command.ok("--config", file, "maintenance"), "más de 9 días")

	// Un archivo que no existe o está mal escrito se explica.
	_, stderr, code := command.run("--config", filepath.Join(t.TempDir(), "no-existe.env"), "admin", "listar")
	if code != cli.ExitFailure || !strings.Contains(stderr, "No se pudo leer el archivo de configuración") {
		t.Errorf("archivo inexistente: código %d, %s", code, stderr)
	}
	broken := filepath.Join(t.TempDir(), "roto.env")
	if err := os.WriteFile(broken, []byte("esto no es una variable\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = command.run("--config", broken, "admin", "listar")
	if code != cli.ExitFailure || !strings.Contains(stderr, "no tiene la forma NOMBRE=valor") {
		t.Errorf("archivo mal escrito: código %d, %s", code, stderr)
	}
}

// freeAddress devuelve una dirección local con un puerto libre.
func freeAddress(t testing.TB) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	return address
}
