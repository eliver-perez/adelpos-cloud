package integration

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eliver-perez/adelpos-cloud/internal/cli"
	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
	"github.com/eliver-perez/adelpos-cloud/internal/panelauth"
)

// Pruebas de la terminal del panel (etapa 3): los comandos del usuario del panel y el arranque
// de «adelcloud panel» junto a «adelcloud api», cada uno con sus rutas.

// TestPanelUserCommands recorre los tres comandos del usuario del panel: crearlo, cambiar su
// contraseña y restablecer su segundo factor.
func TestPanelUserCommands(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	command := newCommandLine(t, cloud)

	// Sin usuario, cambiar la contraseña o el segundo factor lo explica.
	for _, name := range []string{"panel-contrasena", "panel-2fa-restablecer"} {
		_, stderr, code := command.run("admin", name)
		if code != cli.ExitFailure || !strings.Contains(stderr, "todavía no tiene usuario") {
			t.Errorf("%s sin usuario: código %d, %s", name, code, stderr)
		}
	}

	// Errores de uso y de contraseña.
	_, stderr, code := command.run("admin", "panel-usuario-crear")
	if code != cli.ExitUsage || !strings.Contains(stderr, "falta la opción --correo") {
		t.Errorf("sin correo: código %d, %s", code, stderr)
	}
	command.stdin = "corta\n"
	_, stderr, code = command.run("admin", "panel-usuario-crear", "--correo", "admin@ejemplo.com")
	if code != cli.ExitFailure || !strings.Contains(stderr, "12") {
		t.Errorf("contraseña corta: código %d, %s", code, stderr)
	}
	command.stdin = "una contraseña larga\n"
	_, stderr, code = command.run("admin", "panel-usuario-crear", "--correo", "no-es-correo")
	if code != cli.ExitFailure || !strings.Contains(stderr, "El correo no es válido") {
		t.Errorf("correo inválido: código %d, %s", code, stderr)
	}
	if users := cloud.count("SELECT count(*) FROM panel.users"); users != 0 {
		t.Fatalf("los intentos fallidos crearon %d usuarios", users)
	}

	// Se crea el usuario, con el correo en minúsculas y la contraseña en argon2id.
	output := command.ok("admin", "panel-usuario-crear", "--correo", "  Admin@Ejemplo.com ")
	expectText(t, "usuario creado", output, "Usuario del panel creado.", "admin@ejemplo.com", "segundo factor")
	if strings.Contains(output, "una contraseña larga") {
		t.Errorf("la salida muestra la contraseña")
	}
	firstHash := passwordHashOf(t, cloud)
	if ok, err := panelauth.Verify("una contraseña larga", firstHash); err != nil || !ok {
		t.Fatalf("el hash guardado no corresponde a la contraseña: %v %v", ok, err)
	}
	if !strings.HasPrefix(firstHash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Errorf("el hash no es argon2id con los parámetros de D-122: %s", firstHash)
	}

	// Solo puede haber un usuario.
	_, stderr, code = command.run("admin", "panel-usuario-crear", "--correo", "otro@ejemplo.com")
	if code != cli.ExitFailure || !strings.Contains(stderr, "ya tiene su usuario") {
		t.Errorf("segundo usuario: código %d, %s", code, stderr)
	}

	// Una sesión abierta y un dispositivo recordado, para ver que el cambio de contraseña los
	// cierra.
	now := cloud.clock.Now()
	cloud.exec(`INSERT INTO panel.sessions (id, user_id, token_sha256, csrf_token, state, created_at, last_seen_at, ip, user_agent)
		SELECT gen_random_uuid(), id, repeat('a', 64), 'csrf', 'full', $1, $1, '127.0.0.1', 'pruebas' FROM panel.users`, now)
	cloud.exec(`INSERT INTO panel.devices (id, user_id, token_sha256, user_agent, created_at, expires_at, last_used_at, last_ip)
		SELECT gen_random_uuid(), id, repeat('b', 64), 'pruebas', $1, $2, $1, '127.0.0.1' FROM panel.users`, now, now.Add(30*24*time.Hour))

	command.stdin = "otra contraseña larga\n"
	output = command.ok("admin", "panel-contrasena")
	expectText(t, "contraseña cambiada", output, "Contraseña del panel cambiada.", "se olvidaron los dispositivos")
	if ok, _ := panelauth.Verify("otra contraseña larga", passwordHashOf(t, cloud)); !ok {
		t.Errorf("la contraseña no cambió")
	}
	if open := cloud.count("SELECT count(*) FROM panel.sessions WHERE ended_at IS NULL"); open != 0 {
		t.Errorf("quedaron %d sesiones abiertas tras cambiar la contraseña", open)
	}
	if reason := cloud.count("SELECT count(*) FROM panel.sessions WHERE end_reason = 'password_changed'"); reason != 1 {
		t.Errorf("la sesión debía cerrarse con motivo password_changed")
	}
	if active := cloud.count("SELECT count(*) FROM panel.devices WHERE revoked_at IS NULL"); active != 0 {
		t.Errorf("quedaron %d dispositivos recordados tras cambiar la contraseña", active)
	}

	// Restablecer el segundo factor: se borran el secreto y los códigos de respaldo.
	cloud.exec("UPDATE panel.users SET totp_secret = 'JBSWY3DPEHPK3PXP', totp_confirmed_at = $1, totp_last_step = 99", now)
	cloud.exec(`INSERT INTO panel.backup_codes (id, user_id, code_hash, created_at)
		SELECT gen_random_uuid(), id, 'hash', $1 FROM panel.users`, now)
	output = command.ok("admin", "panel-2fa-restablecer")
	expectText(t, "segundo factor restablecido", output, "Segundo factor de admin@ejemplo.com restablecido.")
	if left := cloud.count("SELECT count(*) FROM panel.users WHERE totp_secret IS NULL AND totp_confirmed_at IS NULL AND totp_last_step = 0"); left != 1 {
		t.Errorf("el segundo factor no se borró")
	}
	if codes := cloud.count("SELECT count(*) FROM panel.backup_codes WHERE used_at IS NULL AND revoked_at IS NULL"); codes != 0 {
		t.Errorf("quedaron %d códigos de respaldo vigentes", codes)
	}

	// Todo queda en la bitácora del panel, con el usuario del sistema que lo hizo.
	for _, action := range []string{"user.create", "password.change", "2fa.reset"} {
		if found := cloud.count("SELECT count(*) FROM panel.audit WHERE action = $1 AND actor = 'admin:pruebas' AND email = 'admin@ejemplo.com'", action); found != 1 {
			t.Errorf("la bitácora del panel no tiene «%s» de admin:pruebas", action)
		}
	}
}

// passwordHashOf devuelve el hash de la contraseña del usuario del panel.
func passwordHashOf(t testing.TB, cloud *testCloud) string {
	t.Helper()
	var hash string
	if err := cloud.database.Owner.QueryRow(testContext(t), "SELECT password_hash FROM panel.users").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	return hash
}

// TestPanelAndAPICommandsKeepTheirRoutes arranca «adelcloud api» y «adelcloud panel» de verdad,
// cada uno en su puerto, y comprueba que ninguna ruta del panel responda en la API ni ninguna
// de la API en el panel (prompt, sección 4.1).
func TestPanelAndAPICommandsKeepTheirRoutes(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	command := newCommandLine(t, cloud)
	command.variables["ADELCLOUD_LISTEN"] = freeAddress(t)
	command.variables["ADELCLOUD_PANEL_LISTEN"] = freeAddress(t)

	apiAddress, stopAPI := startServer(t, command, "api")
	panelAddress, stopPanel := startServer(t, command, "panel")

	get := func(address string, route string) (int, http.Header, string) {
		t.Helper()
		response, err := http.Get("http://" + address + route)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		return response.StatusCode, response.Header, string(body)
	}

	// El panel responde lo suyo.
	if status, _, body := get(panelAddress, "/api/health"); status != 200 || !strings.Contains(body, `"service":"panel"`) {
		t.Errorf("salud del panel: %d %s", status, body)
	}
	status, header, body := get(panelAddress, "/")
	if status != 200 || !strings.Contains(body, "<html") {
		t.Errorf("página del panel: %d %s", status, body)
	}
	if csp := header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") {
		t.Errorf("la política de contenido del panel no es estricta: %q", csp)
	}
	if header.Get("X-Frame-Options") != "DENY" || !strings.Contains(header.Get("X-Robots-Tag"), "noindex") {
		t.Errorf("faltan encabezados de seguridad en el panel: %v", header)
	}
	if status, _, body := get(panelAddress, "/robots.txt"); status != 200 || !strings.Contains(body, "Disallow: /") {
		t.Errorf("robots.txt del panel: %d %s", status, body)
	}
	if status, _, body := get(panelAddress, "/api/admin/overview"); status != 401 {
		t.Errorf("sin sesión, el panel no debe responder datos: %d %s", status, body)
	}

	// Las rutas de la API pública no existen en el panel.
	for _, route := range []string{"/api/v1/status", "/api/v1/challenges", "/api/v1/links", "/api/v1/links/auto/check"} {
		if status, _, body := get(panelAddress, route); status != 404 {
			t.Errorf("GET %s en el panel: %d %s", route, status, body)
		}
	}
	// Las rutas del panel no existen en la API pública.
	for _, route := range []string{"/api/admin/session", "/api/admin/overview", "/robots.txt", "/index.html", "/assets/app.js"} {
		if status, _, body := get(apiAddress, route); status != 404 || errorCodeOf([]byte(body)) != "not_found" {
			t.Errorf("GET %s en la API: %d %s", route, status, body)
		}
	}

	stopPanel()
	stopAPI()
}

// startServer arranca «adelcloud api» o «adelcloud panel» y devuelve su dirección y una función
// que lo detiene y revisa que haya terminado bien.
func startServer(t *testing.T, command *commandLine, name string) (string, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	finished := make(chan int, 1)
	logs := &bytes.Buffer{}
	go func() {
		finished <- cli.Run(ctx, cli.Environment{
			Args:   []string{name},
			Stdout: io.Discard,
			Stderr: logs,
			Getenv: func(key string) string { return command.variables[key] },
			Clock:  command.cloud.clock,
			Ready:  func(address string) { ready <- address },
		})
	}()
	var address string
	select {
	case address = <-ready:
	case code := <-finished:
		cancel()
		t.Fatalf("«adelcloud %s» terminó al arrancar con código %d: %s", name, code, logs.String())
	case <-time.After(30 * time.Second):
		cancel()
		t.Fatalf("«adelcloud %s» no arrancó a tiempo", name)
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case code := <-finished:
			if code != cli.ExitOK {
				t.Errorf("«adelcloud %s» terminó con código %d: %s", name, code, logs.String())
			}
		case <-time.After(45 * time.Second):
			t.Errorf("«adelcloud %s» no se detuvo a tiempo", name)
		}
	}
	t.Cleanup(stop)
	return address, stop
}
