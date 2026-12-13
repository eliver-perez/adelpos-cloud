package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/eliver-perez/adelpos-cloud/internal/admin"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
	"github.com/eliver-perez/adelpos-cloud/internal/maintenance"
	"github.com/eliver-perez/adelpos-cloud/internal/panel"
	"github.com/eliver-perez/adelpos-cloud/internal/panelauth"
)

// Pruebas del servidor del panel de administración (prompt, sección 6, segundo inciso): el
// acceso (contraseña, segundo factor, códigos de respaldo, dispositivos recordados, sesiones,
// límite de intentos, CSRF) y las pantallas, contra la base de pruebas y con el usuario de la
// aplicación, como en el VPS.

// Datos del usuario del panel en las pruebas.
const (
	panelEmail    = "admin@ejemplo.com"
	panelPassword = "contraseña del panel de pruebas"
)

// panelSite es el panel de una prueba, con un «navegador»: sus cookies, su token contra CSRF,
// su IP (la manda en X-Forwarded-For, como Nginx) y el secreto del segundo factor.
type panelSite struct {
	t      *testing.T
	cloud  *testCloud
	server *httptest.Server
	// ip es la dirección de este navegador.
	ip string
	// cookies son las cookies que el panel le dejó, por nombre.
	cookies map[string]*http.Cookie
	// csrf es el token contra CSRF de su sesión, si tiene una.
	csrf string
	// secret es el secreto del segundo factor, una vez activado.
	secret *string
}

// newPanelSite arranca el panel sobre la nube de la prueba. El frontend es uno de mentira, con
// un index.html y un script.
func newPanelSite(t *testing.T, cloud *testCloud) *panelSite {
	t.Helper()
	monterrey, err := time.LoadLocation("America/Monterrey")
	if err != nil {
		t.Fatal(err)
	}
	handler, err := panel.New(panel.Options{
		Pool:                   cloud.database.App,
		Clock:                  cloud.clock,
		Trust:                  cloud.trust,
		Environment:            cloud.vectors.Environment,
		PublicHost:             cloud.vectors.Host,
		TrustedProxies:         []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")},
		Timezone:               monterrey,
		StaleAfter:             24 * time.Hour,
		LinkCodeTTL:            24 * time.Hour,
		ReplacementApprovalTTL: 7 * 24 * time.Hour,
		Version:                "pruebas",
		Assets: fstest.MapFS{
			"index.html":    {Data: []byte(`<!doctype html><html><head><script type="module" src="/assets/app.js"></script></head></html>`)},
			"assets/app.js": {Data: []byte("console.log('panel');\n")},
		},
		Hasher: panelauth.NewHasher(4),
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	secret := ""
	return &panelSite{t: t, cloud: cloud, server: server, ip: "203.0.113.10", cookies: map[string]*http.Cookie{}, secret: &secret}
}

// browser es otro navegador sobre el mismo panel: sin cookies y con otra IP. Comparte el
// secreto del segundo factor (es el mismo teléfono).
func (site *panelSite) browser(ip string) *panelSite {
	return &panelSite{t: site.t, cloud: site.cloud, server: site.server, ip: ip, cookies: map[string]*http.Cookie{}, secret: site.secret}
}

// createUser crea el usuario del panel, como lo hace «adelcloud admin panel-usuario-crear».
func (site *panelSite) createUser() {
	site.t.Helper()
	hash, err := panelauth.HashPassword(panelPassword)
	if err != nil {
		site.t.Fatal(err)
	}
	ctx := testContext(site.t)
	err = db.InTransaction(ctx, site.cloud.database.Owner, func(tx pgx.Tx) error {
		return panel.CreateUser(ctx, tx, panel.AuditEntry{Actor: "admin:pruebas", IP: "terminal"}, panelEmail, hash, site.cloud.clock.Now())
	})
	if err != nil {
		site.t.Fatal(err)
	}
}

// panelResponse es una respuesta del panel.
type panelResponse struct {
	status  int
	header  http.Header
	raw     []byte
	body    map[string]any
	cookies []*http.Cookie
}

// errorCode es el código de error de la respuesta, o vacío.
func (response panelResponse) errorCode() string {
	if problem, ok := response.body["error"].(map[string]any); ok {
		code, _ := problem["code"].(string)
		return code
	}
	return ""
}

// step es el paso del acceso que dice la respuesta (directo o dentro de «session»).
func (response panelResponse) step() string {
	if step, ok := response.body["step"].(string); ok {
		return step
	}
	if session, ok := response.body["session"].(map[string]any); ok {
		step, _ := session["step"].(string)
		return step
	}
	return ""
}

// cookie devuelve la cookie con ese nombre que puso la respuesta, o nil.
func (response panelResponse) cookie(name string) *http.Cookie {
	for _, cookie := range response.cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

// requestOption cambia una petición antes de mandarla.
type requestOption func(request *http.Request)

// withoutCSRF quita el token contra CSRF.
func withoutCSRF(request *http.Request) { request.Header.Del("X-CSRF-Token") }

// withHeader pone un encabezado.
func withHeader(name string, value string) requestOption {
	return func(request *http.Request) { request.Header.Set(name, value) }
}

// call hace una petición como la haría el frontend: JSON, del mismo origen, con las cookies y
// el token contra CSRF del navegador. Guarda las cookies que el panel deje o borre.
func (site *panelSite) call(method string, path string, body any, options ...requestOption) panelResponse {
	site.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			site.t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, site.server.URL+path, reader)
	if err != nil {
		site.t.Fatal(err)
	}
	request.Header.Set("X-Forwarded-For", site.ip)
	request.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Safari/604.1")
	if method != http.MethodGet {
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", site.server.URL)
		request.Header.Set("Sec-Fetch-Site", "same-origin")
		if site.csrf != "" {
			request.Header.Set("X-CSRF-Token", site.csrf)
		}
	}
	for _, cookie := range site.cookies {
		request.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	}
	for _, option := range options {
		option(request)
	}
	response, err := site.server.Client().Do(request)
	if err != nil {
		site.t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	result := panelResponse{status: response.StatusCode, header: response.Header, raw: raw, cookies: response.Cookies()}
	if strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(raw, &result.body); err != nil {
			site.t.Fatalf("%s %s: la respuesta no es JSON: %s", method, path, raw)
		}
	}
	for _, cookie := range result.cookies {
		if cookie.MaxAge < 0 || cookie.Value == "" {
			delete(site.cookies, cookie.Name)
		} else {
			site.cookies[cookie.Name] = cookie
		}
	}
	// El token contra CSRF viene en la sesión; sin sesión ya no hay token.
	switch step := result.step(); {
	case step == "login":
		site.csrf = ""
	case step != "":
		session := result.body
		if nested, ok := result.body["session"].(map[string]any); ok {
			session = nested
		}
		if token, ok := session["csrf_token"].(string); ok {
			site.csrf = token
		}
	}
	return result
}

// expect falla si la respuesta no tiene el estado (y, si se da, el código de error) esperado.
func (site *panelSite) expect(what string, response panelResponse, status int, code string) {
	site.t.Helper()
	if response.status != status || response.errorCode() != code {
		site.t.Fatalf("%s: se esperaba %d %q y llegó %d %q: %s", what, status, code, response.status, response.errorCode(), response.raw)
	}
}

// login pone el correo y la contraseña.
func (site *panelSite) login(email string, password string) panelResponse {
	site.t.Helper()
	return site.call(http.MethodPost, "/api/admin/login", map[string]any{"email": email, "password": password})
}

// code devuelve el código de la aplicación de autenticación desplazado offset pasos de 30 s.
func (site *panelSite) code(offset int64) string {
	site.t.Helper()
	code, err := panelauth.TOTPCode(*site.secret, panelauth.TOTPStep(site.cloud.clock.Now())+offset)
	if err != nil {
		site.t.Fatal(err)
	}
	return code
}

// enroll entra por primera vez: contraseña, código QR y primer código. Devuelve los diez
// códigos de respaldo.
func (site *panelSite) enroll(remember bool) []string {
	site.t.Helper()
	response := site.login(panelEmail, panelPassword)
	site.expect("contraseña antes de activar el segundo factor", response, 200, "")
	if response.step() != "enroll" {
		site.t.Fatalf("la primera vez debía pedir activar el segundo factor: %s", response.raw)
	}
	setup := site.call(http.MethodGet, "/api/admin/2fa/setup", nil)
	site.expect("datos del código QR", setup, 200, "")
	*site.secret, _ = setup.body["secret"].(string)
	confirm := site.call(http.MethodPost, "/api/admin/2fa/setup", map[string]any{"code": site.code(0), "remember": remember})
	site.expect("activar el segundo factor", confirm, 200, "")
	if confirm.step() != "ready" {
		site.t.Fatalf("después de activar el segundo factor debía quedar adentro: %s", confirm.raw)
	}
	var codes []string
	list, _ := confirm.body["backup_codes"].([]any)
	for _, item := range list {
		text, _ := item.(string)
		codes = append(codes, text)
	}
	return codes
}

// enter entra con contraseña y código de la aplicación, de un paso posterior al último usado.
func (site *panelSite) enter(remember bool) {
	site.t.Helper()
	response := site.login(panelEmail, panelPassword)
	site.expect("contraseña", response, 200, "")
	if response.step() == "ready" {
		return
	}
	// Un código no sirve dos veces: se avanza el reloj al siguiente paso.
	site.cloud.clock.Advance(30 * time.Second)
	site.expect("código", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": site.code(0), "remember": remember}), 200, "")
}

// logout cierra la sesión.
func (site *panelSite) logout() {
	site.t.Helper()
	site.expect("salir", site.call(http.MethodPost, "/api/admin/logout", map[string]any{}), 200, "")
}

// auditCount cuenta los renglones de la bitácora del panel con esa acción.
func (site *panelSite) auditCount(action string) int64 {
	return site.cloud.count("SELECT count(*) FROM panel.audit WHERE action = $1", action)
}

// TestPanelLoginAndSecondFactor recorre la primera entrada (activar el segundo factor con el
// código QR) y las siguientes, con la contraseña y el código, y revisa las cookies.
func TestPanelLoginAndSecondFactor(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	site := newPanelSite(t, cloud)
	site.createUser()

	// Sin sesión: el paso es «login», con la zona horaria y la versión, sin token.
	session := site.call(http.MethodGet, "/api/admin/session", nil)
	site.expect("sesión vacía", session, 200, "")
	if session.step() != "login" || session.body["timezone"] != "America/Monterrey" || session.body["csrf_token"] != nil ||
		session.body["version"] != "pruebas" || session.body["contract_version"] != "1.1.1" {
		t.Errorf("sesión vacía: %s", session.raw)
	}

	// Contraseña equivocada y correo que no existe: la misma respuesta.
	wrong := site.login(panelEmail, "otra contraseña cualquiera")
	site.expect("contraseña equivocada", wrong, 401, "invalid_credentials")
	unknown := site.login("nadie@ejemplo.com", panelPassword)
	site.expect("correo desconocido", unknown, 401, "invalid_credentials")
	if wrong.body["error"].(map[string]any)["message"] != unknown.body["error"].(map[string]any)["message"] {
		t.Errorf("el mensaje revela si el correo existe")
	}
	site.expect("sin contraseña", site.login(panelEmail, ""), 400, "invalid_request")

	// La contraseña correcta (con el correo en mayúsculas) pide activar el segundo factor.
	response := site.login("  ADMIN@ejemplo.com ", panelPassword)
	site.expect("contraseña correcta", response, 200, "")
	if response.step() != "enroll" || response.body["email"] != panelEmail || site.csrf == "" {
		t.Fatalf("debía pedir activar el segundo factor: %s", response.raw)
	}
	cookie := response.cookie("__Host-adelcloud_session")
	if cookie == nil || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode ||
		cookie.Path != "/" || cookie.Domain != "" || cookie.MaxAge != 0 {
		t.Fatalf("la cookie de sesión no es HttpOnly, Secure, SameSite=Strict, Path=/ y de sesión: %+v", cookie)
	}
	partialToken := cookie.Value
	// Sin el segundo factor no se ve nada.
	site.expect("inicio sin segundo factor", site.call(http.MethodGet, "/api/admin/overview", nil), 401, "unauthorized")

	setup := site.call(http.MethodGet, "/api/admin/2fa/setup", nil)
	site.expect("datos del QR", setup, 200, "")
	secret, _ := setup.body["secret"].(string)
	uri, _ := setup.body["otpauth_uri"].(string)
	if len(secret) != 32 || !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, "secret="+secret) ||
		!strings.Contains(uri, "digits=6") || !strings.Contains(uri, "period=30") || setup.body["account"] != panelEmail {
		t.Fatalf("datos del QR: %s", setup.raw)
	}
	*site.secret = secret

	// El primer código: sin el token contra CSRF no se acepta; equivocado, tampoco.
	site.expect("activar sin token", site.call(http.MethodPost, "/api/admin/2fa/setup", map[string]any{"code": site.code(0)}, withoutCSRF), 403, "csrf_failed")
	site.expect("activar con código equivocado", site.call(http.MethodPost, "/api/admin/2fa/setup", map[string]any{"code": site.code(3)}), 401, "invalid_code")
	confirm := site.call(http.MethodPost, "/api/admin/2fa/setup", map[string]any{"code": site.code(0)})
	site.expect("activar", confirm, 200, "")
	codes, _ := confirm.body["backup_codes"].([]any)
	if confirm.step() != "ready" || len(codes) != 10 {
		t.Fatalf("debía entrar y dar diez códigos de respaldo: %s", confirm.raw)
	}
	// Al pasar a «ready» la sesión cambia de token: el anterior ya no sirve.
	if site.cookies["__Host-adelcloud_session"].Value == partialToken {
		t.Errorf("la sesión debía cambiar de token al entrar")
	}
	stale := site.browser(site.ip)
	stale.cookies["__Host-adelcloud_session"] = &http.Cookie{Name: "__Host-adelcloud_session", Value: partialToken}
	if stale.call(http.MethodGet, "/api/admin/session", nil).step() != "login" {
		t.Errorf("el token anterior de la sesión todavía sirve")
	}
	site.expect("inicio", site.call(http.MethodGet, "/api/admin/overview", nil), 200, "")
	if stored := cloud.count("SELECT count(*) FROM panel.backup_codes WHERE code_hash LIKE '$argon2id$v=19$m=19456,t=2,p=1$%'"); stored != 10 {
		t.Errorf("los códigos de respaldo debían guardarse con argon2id: %d", stored)
	}
	if found := cloud.count("SELECT count(*) FROM panel.sessions WHERE token_sha256 = $1", panelauth.TokenHash(site.cookies["__Host-adelcloud_session"].Value)); found != 1 {
		t.Errorf("la base debía guardar solo el SHA-256 del token de la sesión")
	}

	// Salir: la cookie se borra y ya no hay sesión.
	site.logout()
	if _, still := site.cookies["__Host-adelcloud_session"]; still {
		t.Errorf("salir debía borrar la cookie de sesión")
	}
	site.expect("inicio después de salir", site.call(http.MethodGet, "/api/admin/overview", nil), 401, "unauthorized")

	// La siguiente vez pide el código. Uno fuera de la ventana de ±1 paso no sirve; uno del
	// paso anterior, todavía sin usar, sí, y después ya no sirve otra vez. (Pasan 16 minutos
	// para que los fallos de arriba ya no cuenten para el límite de intentos.)
	cloud.clock.Advance(16 * time.Minute)
	response = site.login(panelEmail, panelPassword)
	if response.step() != "code" {
		t.Fatalf("debía pedir el código: %s", response.raw)
	}
	cloud.clock.Advance(60 * time.Second)
	site.expect("código adelantado dos pasos", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": site.code(2)}), 401, "invalid_code")
	site.expect("código atrasado dos pasos", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": site.code(-2)}), 401, "invalid_code")
	site.expect("código del paso anterior", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": site.code(-1)}), 200, "")
	site.logout()
	site.login(panelEmail, panelPassword)
	site.expect("el mismo código otra vez", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": site.code(-1)}), 401, "invalid_code")
	site.expect("código del paso actual", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": site.code(0)}), 200, "")

	// Todo quedó en la bitácora del panel, con la IP.
	for action, want := range map[string]int64{"login.password": 3, "2fa.enable": 1, "login.success": 3, "logout": 2, "access.failure": 6} {
		if got := site.auditCount(action); got != want {
			t.Errorf("la bitácora tiene %d «%s», se esperaban %d", got, action, want)
		}
	}
	if withoutIP := cloud.count("SELECT count(*) FROM panel.audit WHERE ip <> '203.0.113.10' AND actor <> 'admin:pruebas'"); withoutIP != 0 {
		t.Errorf("hay %d renglones de la bitácora sin la IP del navegador", withoutIP)
	}
}

// TestPanelBackupCodes comprueba que un código de respaldo sirve una sola vez, que se puede
// escribir sin guion ni mayúsculas, y que al regenerarlos (con la contraseña) los anteriores
// dejan de servir.
func TestPanelBackupCodes(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	site := newPanelSite(t, cloud)
	site.createUser()
	codes := site.enroll(false)
	site.logout()

	site.login(panelEmail, panelPassword)
	relaxed := strings.ToLower(strings.ReplaceAll(codes[0], "-", ""))
	response := site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": relaxed})
	site.expect("código de respaldo", response, 200, "")
	if left, _ := response.body["backup_codes_left"].(float64); left != 9 {
		t.Errorf("debían quedar 9 códigos de respaldo: %s", response.raw)
	}
	site.logout()
	site.login(panelEmail, panelPassword)
	site.expect("el mismo código de respaldo otra vez", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": codes[0]}), 401, "invalid_code")
	site.expect("otro código de respaldo", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": codes[1]}), 200, "")

	// Regenerar pide la contraseña.
	site.expect("regenerar sin contraseña", site.call(http.MethodPost, "/api/admin/security/backup-codes", map[string]any{"password": "no es"}), 401, "invalid_credentials")
	fresh := site.call(http.MethodPost, "/api/admin/security/backup-codes", map[string]any{"password": panelPassword})
	site.expect("regenerar", fresh, 200, "")
	if list, _ := fresh.body["backup_codes"].([]any); len(list) != 10 {
		t.Fatalf("debían salir diez códigos nuevos: %s", fresh.raw)
	}
	site.logout()
	site.login(panelEmail, panelPassword)
	site.expect("código anterior a la regeneración", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": codes[2]}), 401, "invalid_code")
	newCode, _ := fresh.body["backup_codes"].([]any)[0].(string)
	site.expect("código nuevo", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": newCode}), 200, "")
	if site.auditCount("backup_codes.regenerate") != 1 {
		t.Errorf("la regeneración debía quedar en la bitácora")
	}
	if strings.Contains(string(mustAuditText(t, cloud)), codes[3]) || strings.Contains(string(mustAuditText(t, cloud)), newCode) {
		t.Errorf("la bitácora muestra un código de respaldo")
	}
}

// mustAuditText devuelve todo el detalle de la bitácora del panel como texto, para buscar
// secretos que no deben estar ahí.
func mustAuditText(t *testing.T, cloud *testCloud) []byte {
	t.Helper()
	var text string
	if err := cloud.database.Owner.QueryRow(testContext(t), "SELECT coalesce(string_agg(detail::text, ' '), '') FROM panel.audit").Scan(&text); err != nil {
		t.Fatal(err)
	}
	return []byte(text)
}

// TestPanelRememberedDevice comprueba «Recordar este dispositivo 30 días»: entra sin código,
// aparece en la lista con su navegador, vence a los 30 días y se puede quitar uno o todos.
func TestPanelRememberedDevice(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	site := newPanelSite(t, cloud)
	site.createUser()
	site.enroll(true)
	device := site.cookies["__Host-adelcloud_device"]
	if device == nil || !device.HttpOnly || !device.Secure || device.SameSite != http.SameSiteStrictMode ||
		device.MaxAge != int((30*24*time.Hour)/time.Second) || device.Path != "/" {
		t.Fatalf("la cookie del dispositivo debía durar 30 días y ser HttpOnly, Secure y SameSite=Strict: %+v", device)
	}
	site.logout()
	if site.cookies["__Host-adelcloud_device"] == nil {
		t.Fatalf("salir no debe olvidar el dispositivo")
	}

	// Con el dispositivo recordado entra sin código.
	if response := site.login(panelEmail, panelPassword); response.step() != "ready" {
		t.Fatalf("el dispositivo recordado debía entrar sin código: %s", response.raw)
	}
	security := site.call(http.MethodGet, "/api/admin/security", nil)
	site.expect("seguridad", security, 200, "")
	devices, _ := security.body["devices"].([]any)
	if len(devices) != 1 {
		t.Fatalf("debía haber un dispositivo recordado: %s", security.raw)
	}
	first, _ := devices[0].(map[string]any)
	if first["browser"] != "Safari en iPhone" || first["current"] != true || first["last_ip"] != site.ip {
		t.Errorf("el dispositivo no dice su navegador, su IP o que es el actual: %s", security.raw)
	}

	// La contraseña sigue siendo necesaria: el dispositivo solo sustituye el código.
	site.logout()
	site.expect("dispositivo con contraseña equivocada", site.login(panelEmail, "contraseña equivocada"), 401, "invalid_credentials")

	// A los 30 días vence: pide el código otra vez.
	cloud.clock.Advance(30*24*time.Hour + time.Minute)
	if response := site.login(panelEmail, panelPassword); response.step() != "code" {
		t.Fatalf("a los 30 días el dispositivo debía vencer: %s", response.raw)
	}
	site.expect("código", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": site.code(0), "remember": true}), 200, "")

	// Otro navegador también recordado; se quita el primero desde el segundo.
	other := site.browser("198.51.100.20")
	other.enter(true)
	security = other.call(http.MethodGet, "/api/admin/security", nil)
	devices, _ = security.body["devices"].([]any)
	if len(devices) != 2 {
		t.Fatalf("debía haber dos dispositivos vigentes: %s", security.raw)
	}
	var firstID string
	for _, item := range devices {
		entry := item.(map[string]any)
		if entry["current"] != true {
			firstID, _ = entry["id"].(string)
		}
	}
	site.expect("quitar el otro dispositivo", other.call(http.MethodPost, "/api/admin/security/devices/"+firstID+"/forget", map[string]any{}), 200, "")
	site.expect("quitarlo otra vez", other.call(http.MethodPost, "/api/admin/security/devices/"+firstID+"/forget", map[string]any{}), 404, "not_found")
	site.logout()
	if response := site.login(panelEmail, panelPassword); response.step() != "code" {
		t.Fatalf("el dispositivo quitado debía pedir el código: %s", response.raw)
	}

	// Quitar todos: el segundo navegador también pide el código.
	site.expect("quitar todos", other.call(http.MethodPost, "/api/admin/security/devices/forget-all", map[string]any{}), 200, "")
	other.logout()
	if response := other.login(panelEmail, panelPassword); response.step() != "code" {
		t.Fatalf("después de quitar todos debía pedir el código: %s", response.raw)
	}
	if site.auditCount("device.forget") != 1 || site.auditCount("device.forget_all") != 1 {
		t.Errorf("quitar dispositivos debía quedar en la bitácora")
	}
	if stored := cloud.count("SELECT count(*) FROM panel.devices WHERE token_sha256 = $1", panelauth.TokenHash(device.Value)); stored != 1 {
		t.Errorf("la base debía guardar solo el SHA-256 del token del dispositivo")
	}
}

// TestPanelSessionExpiry comprueba que la sesión vence a las 12 horas sin uso (y a los 15
// minutos si le falta el código), y que el mantenimiento diario la deja cerrada.
func TestPanelSessionExpiry(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	site := newPanelSite(t, cloud)
	site.createUser()
	site.enroll(false)

	// El uso la mantiene viva.
	cloud.clock.Advance(11*time.Hour + 59*time.Minute)
	site.expect("a las 11:59 sin uso", site.call(http.MethodGet, "/api/admin/overview", nil), 200, "")
	cloud.clock.Advance(11*time.Hour + 59*time.Minute)
	site.expect("otra vez a las 11:59", site.call(http.MethodGet, "/api/admin/overview", nil), 200, "")
	cloud.clock.Advance(12 * time.Hour)
	site.expect("a las 12 horas sin uso", site.call(http.MethodGet, "/api/admin/overview", nil), 401, "unauthorized")
	if expired := cloud.count("SELECT count(*) FROM panel.sessions WHERE end_reason = 'expired'"); expired != 1 {
		t.Errorf("la sesión vencida debía quedar cerrada como «expired»")
	}

	// Una sesión a la que le falta el código vence a los 15 minutos.
	site.login(panelEmail, panelPassword)
	cloud.clock.Advance(15 * time.Minute)
	site.expect("código después de 15 minutos", site.call(http.MethodPost, "/api/admin/login/code", map[string]any{"code": site.code(0)}), 401, "unauthorized")

	// Una sesión abandonada (nadie vuelve a llamar) la cierra el mantenimiento diario, y a los
	// 90 días se borra.
	other := site.browser("198.51.100.30")
	other.enter(false)
	cloud.clock.Advance(13 * time.Hour)
	report, err := maintenance.Run(testContext(t), cloud.database.Owner, 30*24*time.Hour, cloud.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if report.PanelSessionsClosed != 1 {
		t.Errorf("el mantenimiento debía cerrar la sesión abandonada: %+v", report)
	}
	cloud.clock.Advance(91 * 24 * time.Hour)
	report, err = maintenance.Run(testContext(t), cloud.database.Owner, 30*24*time.Hour, cloud.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if report.PanelHistoryDeleted == 0 || cloud.count("SELECT count(*) FROM panel.sessions") != 0 {
		t.Errorf("a los 90 días el mantenimiento debía borrar las sesiones cerradas: %+v", report)
	}
}

// TestPanelLockout comprueba el límite de intentos: al quinto fallo en 15 minutos, por IP o
// por correo, se bloquea 15 minutos sin revisar la contraseña; queda en la bitácora y en las
// alertas del panel.
func TestPanelLockout(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	site := newPanelSite(t, cloud)
	site.createUser()
	site.enroll(false)
	site.logout()

	attacker := site.browser("192.0.2.66")
	for attempt := 1; attempt <= 4; attempt++ {
		attacker.expect("fallo", attacker.login(panelEmail, "contraseña equivocada"), 401, "invalid_credentials")
		cloud.clock.Advance(time.Minute)
	}
	fifth := attacker.login(panelEmail, "contraseña equivocada")
	attacker.expect("quinto fallo", fifth, 429, "rate_limited")
	if fifth.header.Get("Retry-After") != "900" {
		t.Errorf("el bloqueo debía decir 900 segundos: %q", fifth.header.Get("Retry-After"))
	}
	// Bloqueado: ni la contraseña correcta pasa, desde la misma IP ni con el mismo correo.
	attacker.expect("contraseña correcta bloqueada", attacker.login(panelEmail, panelPassword), 429, "rate_limited")
	other := site.browser("198.51.100.40")
	other.expect("el mismo correo desde otra IP", other.login(panelEmail, panelPassword), 429, "rate_limited")
	attacker.expect("otro correo desde la IP bloqueada", attacker.login("otro@ejemplo.com", panelPassword), 429, "rate_limited")

	if site.auditCount("access.failure") != 5 || site.auditCount("access.lockout") != 2 {
		t.Errorf("la bitácora debía tener 5 fallos y 2 bloqueos (IP y correo): %d, %d",
			site.auditCount("access.failure"), site.auditCount("access.lockout"))
	}
	if failed := cloud.count("SELECT count(*) FROM panel.alerts WHERE type = 'panel_access_failed' AND detail->>'ip' = '192.0.2.66'"); failed != 1 {
		t.Errorf("debía haber una alerta de fallos de acceso de la IP")
	}
	if locked := cloud.count("SELECT count(*) FROM panel.alerts WHERE type = 'panel_access_locked'"); locked != 1 {
		t.Errorf("debía haber una alerta de bloqueo")
	}

	// A los 15 minutos se puede entrar desde otra IP.
	cloud.clock.Advance(15 * time.Minute)
	other.enter(false)
	alertsList := other.call(http.MethodGet, "/api/admin/alerts?type=panel_access_locked", nil)
	other.expect("alertas del panel", alertsList, 200, "")
	list, _ := alertsList.body["alerts"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["source"] != "panel" {
		t.Fatalf("la pantalla de alertas debía mostrar el bloqueo: %s", alertsList.raw)
	}
	alertID, _ := list[0].(map[string]any)["id"].(string)
	other.expect("atender", other.call(http.MethodPost, "/api/admin/alerts/"+alertID+"/attend", map[string]any{}), 200, "")
	if open := cloud.count("SELECT count(*) FROM panel.alerts WHERE type = 'panel_access_locked' AND attended_at IS NULL"); open != 0 {
		t.Errorf("la alerta del bloqueo debía quedar atendida")
	}
}

// TestPanelCSRFAndOrigin comprueba que lo que cambia algo exige el token contra CSRF de la
// sesión, JSON y el mismo origen.
func TestPanelCSRFAndOrigin(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	site := newPanelSite(t, cloud)
	site.createUser()
	site.enroll(false)
	create := func(options ...requestOption) panelResponse {
		return site.call(http.MethodPost, "/api/admin/accounts", map[string]any{"name": "Cuenta CSRF", "email": "csrf@ejemplo.com"}, options...)
	}
	site.expect("sin token", create(withoutCSRF), 403, "csrf_failed")
	site.expect("token de otra sesión", create(withHeader("X-CSRF-Token", "token-que-no-es")), 403, "csrf_failed")
	site.expect("formulario en lugar de JSON", create(withHeader("Content-Type", "application/x-www-form-urlencoded")), 403, "csrf_failed")
	site.expect("texto plano", create(withHeader("Content-Type", "text/plain")), 403, "csrf_failed")
	site.expect("otro origen", create(withHeader("Origin", "https://otro-sitio.example")), 403, "csrf_failed")
	site.expect("petición de otro sitio", create(withHeader("Sec-Fetch-Site", "cross-site")), 403, "csrf_failed")
	if accounts := cloud.count("SELECT count(*) FROM core.accounts"); accounts != 0 {
		t.Fatalf("una petición rechazada creó %d cuentas", accounts)
	}
	site.expect("con todo en orden", create(), 200, "")

	// El ingreso también exige el mismo origen: nadie puede iniciar sesión desde otro sitio.
	outsider := site.browser("198.51.100.50")
	response := outsider.call(http.MethodPost, "/api/admin/login", map[string]any{"email": panelEmail, "password": panelPassword},
		withHeader("Origin", "https://otro-sitio.example"))
	outsider.expect("entrar desde otro sitio", response, 403, "csrf_failed")
}

// TestPanelRequiresSession comprueba que, sin sesión completa, ninguna ruta del panel responde
// datos, y que las rutas que no existen responden 404.
func TestPanelRequiresSession(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	site := newPanelSite(t, cloud)
	site.createUser()
	id := "00000000-0000-4000-8000-000000000001"
	routes := []struct{ method, path string }{
		{"GET", "/api/admin/overview"}, {"GET", "/api/admin/accounts"}, {"POST", "/api/admin/accounts"},
		{"GET", "/api/admin/accounts/" + id}, {"POST", "/api/admin/accounts/" + id + "/suspend"},
		{"POST", "/api/admin/accounts/" + id + "/reactivate"}, {"GET", "/api/admin/branches"},
		{"POST", "/api/admin/branches"}, {"GET", "/api/admin/branches/" + id},
		{"POST", "/api/admin/branches/" + id + "/license"}, {"POST", "/api/admin/branches/" + id + "/link-code"},
		{"POST", "/api/admin/branches/" + id + "/unlink"}, {"POST", "/api/admin/branches/" + id + "/auto-link"},
		{"POST", "/api/admin/branches/" + id + "/replacements/" + id + "/approve"},
		{"POST", "/api/admin/branches/" + id + "/replacements/" + id + "/reject"},
		{"GET", "/api/admin/alerts"}, {"POST", "/api/admin/alerts/" + id + "/attend"},
		{"GET", "/api/admin/security"}, {"POST", "/api/admin/security/backup-codes"},
		{"POST", "/api/admin/security/devices/" + id + "/forget"}, {"POST", "/api/admin/security/devices/forget-all"},
		{"POST", "/api/admin/security/password"}, {"GET", "/api/admin/audit"},
	}
	check := func(what string, browser *panelSite) {
		t.Helper()
		for _, route := range routes {
			response := browser.call(route.method, route.path, map[string]any{}, withHeader("X-CSRF-Token", browser.csrf))
			if response.status != 401 || response.errorCode() != "unauthorized" {
				t.Errorf("%s: %s %s respondió %d %s", what, route.method, route.path, response.status, response.raw)
			}
		}
	}
	check("sin sesión", site)
	// Con la contraseña puesta pero sin el segundo factor, tampoco.
	site.login(panelEmail, panelPassword)
	check("sin segundo factor", site)
	// Las rutas que necesitan cualquier sesión, sin cookie, tampoco.
	anonymous := site.browser("198.51.100.60")
	for _, route := range []struct{ method, path string }{{"POST", "/api/admin/login/code"}, {"GET", "/api/admin/2fa/setup"},
		{"POST", "/api/admin/2fa/setup"}, {"POST", "/api/admin/logout"}} {
		if response := anonymous.call(route.method, route.path, map[string]any{}); response.status != 401 {
			t.Errorf("sin cookie: %s %s respondió %d %s", route.method, route.path, response.status, response.raw)
		}
	}
	// Rutas que no existen.
	for _, path := range []string{"/api/admin/nada", "/api/v1/status", "/api/admin/accounts/" + id + "/borrar"} {
		if response := anonymous.call(http.MethodGet, path, nil); response.status != 404 || response.errorCode() != "not_found" {
			t.Errorf("GET %s: %d %s", path, response.status, response.raw)
		}
	}
	// La página y robots.txt sí responden sin sesión (no traen datos), con sus encabezados.
	page := anonymous.call(http.MethodGet, "/cuentas/algo", nil)
	if page.status != 200 || !strings.Contains(string(page.raw), "/assets/app.js") || page.header.Get("Cache-Control") != "no-cache" {
		t.Errorf("la página del panel: %d %s", page.status, page.raw)
	}
	if script := anonymous.call(http.MethodGet, "/assets/app.js", nil); script.status != 200 || !strings.Contains(script.header.Get("Cache-Control"), "immutable") {
		t.Errorf("el script del panel: %d %v", script.status, script.header)
	}
	if missing := anonymous.call(http.MethodGet, "/assets/viejo.js", nil); missing.status != 404 {
		t.Errorf("un archivo que no existe debía responder 404: %d", missing.status)
	}
	if posted := anonymous.call(http.MethodPost, "/cuentas", map[string]any{}); posted.status != 405 {
		t.Errorf("POST a una página debía responder 405: %d", posted.status)
	}
	for _, header := range []string{"Content-Security-Policy", "X-Frame-Options", "Referrer-Policy", "X-Robots-Tag", "X-Content-Type-Options"} {
		if page.header.Get(header) == "" {
			t.Errorf("a la página le falta el encabezado %s", header)
		}
	}
}

// TestPanelPasswordChange comprueba el cambio de contraseña desde el panel: pide la actual y un
// código, cierra todas las sesiones (también la propia) y olvida los dispositivos.
func TestPanelPasswordChange(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	site := newPanelSite(t, cloud)
	site.createUser()
	site.enroll(true)
	other := site.browser("198.51.100.70")
	other.enter(false)

	newPassword := "la contraseña nueva del panel"
	cloud.clock.Advance(30 * time.Second)
	site.expect("contraseña nueva corta", site.call(http.MethodPost, "/api/admin/security/password",
		map[string]any{"current_password": panelPassword, "new_password": "corta", "code": site.code(0)}), 400, "invalid_password")
	site.expect("contraseña actual equivocada", site.call(http.MethodPost, "/api/admin/security/password",
		map[string]any{"current_password": "no es la actual", "new_password": newPassword, "code": site.code(0)}), 401, "invalid_credentials")
	site.expect("sin código", site.call(http.MethodPost, "/api/admin/security/password",
		map[string]any{"current_password": panelPassword, "new_password": newPassword, "code": "000000"}), 401, "invalid_code")
	response := site.call(http.MethodPost, "/api/admin/security/password",
		map[string]any{"current_password": panelPassword, "new_password": newPassword, "code": site.code(0)})
	site.expect("cambiar la contraseña", response, 200, "")
	if response.step() != "login" || site.cookies["__Host-adelcloud_session"] != nil || site.cookies["__Host-adelcloud_device"] != nil {
		t.Fatalf("cambiar la contraseña debía cerrar la sesión y borrar las cookies: %s", response.raw)
	}
	other.expect("la otra sesión", other.call(http.MethodGet, "/api/admin/overview", nil), 401, "unauthorized")
	if active := cloud.count("SELECT count(*) FROM panel.devices WHERE revoked_at IS NULL"); active != 0 {
		t.Errorf("quedaron %d dispositivos recordados", active)
	}
	site.expect("la contraseña anterior", site.login(panelEmail, panelPassword), 401, "invalid_credentials")
	if response := site.login(panelEmail, newPassword); response.step() != "code" {
		t.Errorf("con la contraseña nueva debía pedir el código: %s", response.raw)
	}
	if site.auditCount("password.change") != 1 {
		t.Errorf("el cambio de contraseña debía quedar en la bitácora")
	}
	if strings.Contains(string(mustAuditText(t, cloud)), newPassword) {
		t.Errorf("la bitácora muestra la contraseña")
	}
}

// TestPanelActions recorre las pantallas con datos: crear la cuenta y la sucursal, generar la
// clave (se muestra una vez), vincular, pedir y aprobar un reemplazo, apagar la conexión
// automática, desvincular, suspender y reactivar. Las acciones peligrosas piden el nombre, y
// todo queda en las dos bitácoras con la IP. El panel trabaja con el usuario de la aplicación.
func TestPanelActions(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	ctx := testContext(t)
	site := newPanelSite(t, cloud)
	site.createUser()
	site.enroll(false)

	// Cuenta y sucursal desde el panel.
	account := site.call(http.MethodPost, "/api/admin/accounts", map[string]any{"name": "Restaurante del Panel", "email": "dueno@ejemplo.com"})
	site.expect("crear cuenta", account, 200, "")
	accountID, _ := account.body["id"].(string)
	site.expect("cuenta con correo inválido", site.call(http.MethodPost, "/api/admin/accounts", map[string]any{"name": "Otra", "email": "no-es-correo"}), 400, "rejected")
	branch := site.call(http.MethodPost, "/api/admin/branches", map[string]any{"account_id": accountID, "name": "Centro", "license_id": autoLicenseMain})
	site.expect("crear sucursal", branch, 200, "")
	branchID, _ := branch.body["id"].(string)
	if branch.body["status"] != "waiting" || branch.body["auto_link"] != true {
		t.Errorf("la sucursal nueva debía estar «esperando conexión» con la conexión automática encendida: %s", branch.raw)
	}
	branchPath := "/api/admin/branches/" + branchID

	overview := site.call(http.MethodGet, "/api/admin/overview", nil)
	if overview.body["total"] != float64(1) || overview.body["accounts"] != float64(1) || overview.body["branches"].(map[string]any)["waiting"] != float64(1) {
		t.Errorf("inicio: %s", overview.raw)
	}
	if found := site.call(http.MethodGet, "/api/admin/accounts?q=centro", nil); len(found.body["accounts"].([]any)) != 1 {
		t.Errorf("la búsqueda por sucursal debía encontrar la cuenta: %s", found.raw)
	}
	if found := site.call(http.MethodGet, "/api/admin/accounts?q=nada", nil); len(found.body["accounts"].([]any)) != 0 {
		t.Errorf("la búsqueda no debía encontrar nada: %s", found.raw)
	}
	site.expect("sucursal que no existe", site.call(http.MethodGet, "/api/admin/branches/00000000-0000-4000-8000-000000000009", nil), 404, "not_found")

	// La clave de conexión se muestra una vez: no queda en la base ni en las bitácoras.
	generated := site.call(http.MethodPost, branchPath+"/link-code", map[string]any{})
	site.expect("generar clave", generated, 200, "")
	code, _ := generated.body["code"].(string)
	if code == "" || generated.body["expires_at"] == nil {
		t.Fatalf("la clave debía venir con su vencimiento: %s", generated.raw)
	}
	if strings.Contains(string(mustAuditText(t, cloud)), code) ||
		cloud.count("SELECT count(*) FROM ops.audit WHERE detail::text LIKE '%' || $1 || '%'", code) != 0 ||
		cloud.count("SELECT count(*) FROM core.link_codes WHERE code_sha256 LIKE '%' || $1 || '%'", code) != 0 {
		t.Errorf("la clave de conexión quedó guardada en claro")
	}

	// La instalación B se vincula con la clave.
	clientB := cloud.client("installation-fixture-b")
	licenseB := cloud.devLicense(clientB, autoLicenseMain, true, 1)
	if _, err := clientB.Link(ctx, code, licenseB, "0.19.0"); err != nil {
		t.Fatal(err)
	}
	detail := site.call(http.MethodGet, branchPath, nil)
	site.expect("detalle", detail, 200, "")
	link, _ := detail.body["link"].(map[string]any)
	if detail.body["status"] != "up_to_date" || link == nil || link["server_id"] != clientB.ServerID || link["app_version"] != "0.19.0" {
		t.Fatalf("el detalle debía mostrar la instalación vinculada y estar «al día»: %s", detail.raw)
	}

	// La instalación A pide el reemplazo por la conexión automática: queda pendiente.
	clientA := cloud.client("installation-fixture-a")
	licenseA := cloud.devLicense(clientA, autoLicenseMain, true, 2)
	cloud.expectAutoError(clientA, licenseA, 409, "replacement_pending_approval")
	detail = site.call(http.MethodGet, branchPath, nil)
	replacements, _ := detail.body["replacements"].([]any)
	if detail.body["status"] != "trouble" || len(replacements) != 1 {
		t.Fatalf("con un reemplazo pendiente la sucursal debía estar «con problema»: %s", detail.raw)
	}
	replacement := replacements[0].(map[string]any)
	if replacement["server_id"] != clientA.ServerID || replacement["status"] != "pending" {
		t.Errorf("el reemplazo pendiente: %s", detail.raw)
	}
	// La revisión y el activation_id de la licencia presentada, y la IP de la petición (D-141).
	wantActivation := "30000000-0000-4000-8000-" + autoLicenseMain[len(autoLicenseMain)-12:]
	if replacement["license_revision"] != float64(2) || replacement["activation_id"] != wantActivation ||
		replacement["ip"] != "127.0.0.1" {
		t.Errorf("el reemplazo debía traer la revisión, la activación y la IP: %s", detail.raw)
	}
	replacementPath := branchPath + "/replacements/" + replacement["id"].(string)
	site.expect("aprobar sin el nombre", site.call(http.MethodPost, replacementPath+"/approve", map[string]any{"confirm_name": "centro"}), 400, "confirm_mismatch")
	approved := site.call(http.MethodPost, replacementPath+"/approve", map[string]any{"confirm_name": "Centro"})
	site.expect("aprobar", approved, 200, "")
	if list, _ := approved.body["replacements"].([]any); len(list) != 1 || list[0].(map[string]any)["status"] != "approved" {
		t.Errorf("el reemplazo debía quedar aprobado: %s", approved.raw)
	}
	// Con la aprobación, A se conecta sola y reemplaza a B.
	cloud.expectCheck(clientA, licenseA, "ready", "")
	if _, err := clientA.AutoLink(ctx, licenseA, "0.20.0", ""); err != nil {
		t.Fatalf("con la aprobación, A debía conectarse sola: %v", err)
	}
	detail = site.call(http.MethodGet, branchPath, nil)
	if detail.body["link"].(map[string]any)["server_id"] != clientA.ServerID {
		t.Errorf("A debía quedar vinculada: %s", detail.raw)
	}

	// Apagar la conexión automática.
	toggled := site.call(http.MethodPost, branchPath+"/auto-link", map[string]any{"enabled": false})
	site.expect("apagar conexión automática", toggled, 200, "")
	if toggled.body["auto_link"] != false {
		t.Errorf("la conexión automática debía quedar apagada: %s", toggled.raw)
	}
	site.expect("interruptor sin valor", site.call(http.MethodPost, branchPath+"/auto-link", map[string]any{}), 400, "invalid_request")

	// Cambiar la licencia de una sucursal vinculada pide el nombre.
	site.expect("cambiar licencia sin el nombre", site.call(http.MethodPost, branchPath+"/license", map[string]any{"license_id": autoLicenseOther}), 400, "confirm_mismatch")

	// Desvincular pide el nombre.
	site.expect("desvincular sin el nombre", site.call(http.MethodPost, branchPath+"/unlink", map[string]any{"confirm_name": "Otra"}), 400, "confirm_mismatch")
	unlinked := site.call(http.MethodPost, branchPath+"/unlink", map[string]any{"confirm_name": "Centro"})
	site.expect("desvincular", unlinked, 200, "")
	if unlinked.body["link"] != nil || unlinked.body["status"] != "waiting" {
		t.Errorf("después de desvincular debía estar «esperando conexión»: %s", unlinked.raw)
	}
	// Ya sin vinculación, cambiar la licencia no pide el nombre.
	site.expect("cambiar licencia", site.call(http.MethodPost, branchPath+"/license", map[string]any{"license_id": autoLicenseOther}), 200, "")

	// Suspender la cuenta pide su nombre; reactivarla, no.
	accountPath := "/api/admin/accounts/" + accountID
	site.expect("suspender sin el nombre", site.call(http.MethodPost, accountPath+"/suspend", map[string]any{"confirm_name": "Restaurante"}), 400, "confirm_mismatch")
	suspended := site.call(http.MethodPost, accountPath+"/suspend", map[string]any{"confirm_name": "Restaurante del Panel"})
	site.expect("suspender", suspended, 200, "")
	branches, _ := suspended.body["branch_list"].([]any)
	if suspended.body["status"] != "suspended" || len(branches) != 1 || branches[0].(map[string]any)["status"] != "suspended" {
		t.Errorf("la cuenta y su sucursal debían quedar suspendidas: %s", suspended.raw)
	}
	site.expect("reactivar", site.call(http.MethodPost, accountPath+"/reactivate", map[string]any{}), 200, "")
	if waiting := site.call(http.MethodGet, "/api/admin/branches?status=waiting", nil); len(waiting.body["branches"].([]any)) != 1 {
		t.Errorf("el filtro por estado debía encontrar la sucursal: %s", waiting.raw)
	}

	// Alertas de la sucursal: el reemplazo pedido.
	alertsList := site.call(http.MethodGet, "/api/admin/alerts?all=1&branch="+branchID, nil)
	site.expect("alertas de la sucursal", alertsList, 200, "")
	foundReplacement := false
	for _, item := range alertsList.body["alerts"].([]any) {
		entry := item.(map[string]any)
		detail, _ := entry["detail"].(map[string]any)
		if entry["type"] == "link_replacement_requested" && entry["source"] == "cloud" && entry["branch_name"] == "Centro" &&
			detail["ip"] == "127.0.0.1" {
			foundReplacement = true
		}
	}
	if !foundReplacement {
		t.Errorf("las alertas debían mostrar la solicitud de reemplazo, con la IP en su detalle: %s", alertsList.raw)
	}

	// Las dos bitácoras: el panel con la IP, y ops.audit con el autor «panel:<correo>» y la IP.
	for _, action := range []string{"account.create", "branch.create", "branch.link_code", "link_replacement.approve",
		"branch.set_auto_link", "branch.unlink", "branch.set_license", "account.suspend", "account.reactivate",
		"view.overview", "view.branch", "view.accounts", "view.alerts"} {
		if site.cloud.count("SELECT count(*) FROM panel.audit WHERE action = $1 AND ip = $2 AND actor = $3", action, site.ip, "panel:"+panelEmail) == 0 {
			t.Errorf("la bitácora del panel no tiene «%s» con la IP", action)
		}
	}
	if panelRows := cloud.count("SELECT count(*) FROM ops.audit WHERE actor = $1", "panel:"+panelEmail); panelRows < 8 {
		t.Errorf("ops.audit debía tener las acciones del panel: %d", panelRows)
	}
	if withoutIP := cloud.count("SELECT count(*) FROM ops.audit WHERE actor = $1 AND detail->>'ip' IS DISTINCT FROM $2", "panel:"+panelEmail, site.ip); withoutIP != 0 {
		t.Errorf("hay %d renglones de ops.audit del panel sin la IP", withoutIP)
	}
	if reads := cloud.count("SELECT count(*) FROM ops.audit WHERE actor = $1 AND action LIKE 'view.%'", "panel:"+panelEmail); reads != 0 {
		t.Errorf("las consultas del panel no van a ops.audit: %d", reads)
	}

	// La pantalla de la bitácora, con y sin consultas.
	audit := site.call(http.MethodGet, "/api/admin/audit?views=0&limit=500", nil)
	site.expect("bitácora", audit, 200, "")
	for _, item := range audit.body["entries"].([]any) {
		if strings.HasPrefix(item.(map[string]any)["action"].(string), "view.") {
			t.Errorf("con views=0 la bitácora no debía mostrar consultas")
			break
		}
	}

	// Seguridad por renglón: el usuario de la aplicación, sin cuenta fijada, no ve ninguna
	// cuenta directo en la tabla. El panel llega a ellas solo por las funciones de la base.
	var visible int
	if err := cloud.database.App.QueryRow(ctx, "SELECT count(*) FROM core.accounts").Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 0 {
		t.Errorf("el usuario de la aplicación ve %d cuentas sin fijar la cuenta: la seguridad por renglón no aplica", visible)
	}
}

// TestAlertsAcrossAccountsListedOnce comprueba que, con varias cuentas, cada alerta sale una
// sola vez: en la terminal (usuario dueño, que ve todas las cuentas) y en el panel (usuario de
// la aplicación). Antes de corregirlo, la terminal repetía cada alerta una vez por cuenta.
func TestAlertsAcrossAccountsListedOnce(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	ctx := testContext(t)
	first := cloud.createTenant("Primera cuenta", autoLicenseMain)
	second := cloud.createTenant("Segunda cuenta", autoLicenseOther)
	third := cloud.createTenant("Tercera cuenta", autoLicenseNone)
	clientA := cloud.client("installation-fixture-a")
	clientB := cloud.client("installation-fixture-b")
	cloud.link(clientA, first.BranchID, cloud.vectors.licenseJWS(t, "cloud-by-plan"))
	cloud.link(clientB, second.BranchID, cloud.devLicense(clientB, autoLicenseOther, true, 1))
	_ = third

	list, err := cloud.admin.FindAlerts(ctx, admin.AlertFilter{All: true, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, alert := range list {
		if seen[alert.ID] {
			t.Errorf("la terminal repite la alerta %s (%s)", alert.ID, alert.Type)
		}
		seen[alert.ID] = true
	}
	if len(list) != 2 {
		t.Errorf("debía haber dos alertas «link_created», una por vinculación, y hay %d", len(list))
	}

	site := newPanelSite(t, cloud)
	site.createUser()
	site.enroll(false)
	response := site.call(http.MethodGet, "/api/admin/alerts?all=1&type=link_created", nil)
	site.expect("alertas en el panel", response, 200, "")
	if alertsList, _ := response.body["alerts"].([]any); len(alertsList) != 2 {
		t.Errorf("el panel debía mostrar dos alertas y muestra %d: %s", len(alertsList), response.raw)
	}
}
