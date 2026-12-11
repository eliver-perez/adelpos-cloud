// Package panel es el servidor del panel de administración de ADEL POS Cloud
// (cloud-admin.sicrat.com). Corre en su propio proceso, «adelcloud panel» (D-116), con sus
// propias rutas: ninguna de la API pública existe aquí, y ninguna del panel existe en la API.
//
// Sirve dos cosas:
//
//   - la API JSON del panel, bajo /api/admin/, que usa el frontend. Trabaja con el usuario de
//     la aplicación y la seguridad por renglón (D-118);
//   - el frontend compilado (React), que viaja dentro del programa (D-117).
//
// El acceso (contraseña, segundo factor, sesiones, dispositivos recordados, límite de
// intentos y CSRF) está en auth.go; las pantallas, en data.go y security.go.
package panel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eliver-perez/adelpos-cloud/internal/admin"
	"github.com/eliver-perez/adelpos-cloud/internal/clock"
	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
	"github.com/eliver-perez/adelpos-cloud/internal/panelauth"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
)

// Tiempos del acceso (D-123).
const (
	// SessionIdleTimeout es cuánto dura una sesión sin uso.
	SessionIdleTimeout = 12 * time.Hour
	// PartialSessionTimeout es cuánto dura, sin uso, una sesión a la que le falta el código o
	// activar el segundo factor.
	PartialSessionTimeout = 15 * time.Minute
	// DeviceLifetime es cuánto se recuerda un dispositivo, contado desde que se recordó.
	DeviceLifetime = 30 * 24 * time.Hour
	// lastSeenStep es cada cuánto se anota el último uso de una sesión, para no escribir en
	// la base en cada petición.
	lastSeenStep = time.Minute
	// requestTimeout es el tiempo máximo de una petición.
	requestTimeout = 60 * time.Second
	// maxBody es el tamaño máximo del cuerpo de una petición del panel.
	maxBody = 64 << 10
)

// Nombres de las cookies (D-123). El prefijo «__Host-» obliga al navegador a aceptarlas solo
// con Secure, sin dominio y con Path=/.
const (
	sessionCookie = "__Host-adelcloud_session"
	deviceCookie  = "__Host-adelcloud_device"
)

// contentSecurityPolicy es la política de contenido: todo sale del propio panel, sin
// scripts ni estilos en línea, y nadie puede meter el panel en un marco.
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// robotsTxt le pide a los buscadores que no indexen nada.
const robotsTxt = "User-agent: *\nDisallow: /\n"

// Options es lo que necesita el panel.
type Options struct {
	// Pool son las conexiones del usuario de la aplicación (no del dueño, D-118).
	Pool *pgxpool.Pool
	// Clock es la hora de la nube.
	Clock clock.Clock
	// Trust son las llaves de licencias, para el estado de «cloud».
	Trust state.Trust
	// Environment es el entorno de la nube («test» o «production»).
	Environment string
	// PublicHost es el host de la API pública, para mostrarlo.
	PublicHost string
	// TrustedProxies son las direcciones de las que se cree X-Forwarded-For (Nginx).
	TrustedProxies []netip.Prefix
	// Timezone es la zona horaria en que el panel muestra sus horas.
	Timezone *time.Location
	// StaleAfter es el tiempo sin comunicación a partir del cual una sucursal está «Sin
	// contacto».
	StaleAfter time.Duration
	// LinkCodeTTL es cuánto dura una clave de conexión.
	LinkCodeTTL time.Duration
	// ReplacementApprovalTTL es cuánto vale la aprobación de un reemplazo.
	ReplacementApprovalTTL time.Duration
	// Version es la versión del programa.
	Version string
	// Assets son los archivos del frontend compilado, con index.html en la raíz.
	Assets fs.FS
	// Logger es el registro del servicio.
	Logger *slog.Logger
	// Hasher hace los cálculos de argon2id. Si es nil se usa uno que deja correr dos a la vez.
	Hasher *panelauth.Hasher
}

// Server es el panel.
type Server struct {
	options Options
	mux     *http.ServeMux
	// dummyHash es un hash de contraseña que no corresponde a nadie: cuando el correo no
	// existe se compara contra él, para que la respuesta tarde lo mismo que con un correo
	// que sí existe.
	dummyHash string
}

// New prepara el panel.
func New(options Options) (*Server, error) {
	if options.Hasher == nil {
		options.Hasher = panelauth.NewHasher(2)
	}
	if options.Timezone == nil {
		options.Timezone = time.UTC
	}
	if options.Logger == nil {
		options.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	dummy, err := panelauth.Hash("contraseña que no es de nadie", panelauth.PasswordParams)
	if err != nil {
		return nil, err
	}
	server := &Server{options: options, mux: http.NewServeMux(), dummyHash: dummy}
	server.routes()
	return server, nil
}

// handler es una ruta del panel: recibe la llamada ya preparada.
type handler func(call *call)

// access dice qué necesita una ruta para atenderse.
type access int

const (
	// public: sin sesión (la salud, entrar).
	public access = iota
	// anySession: con cualquier sesión, aunque le falte el código (salir, poner el código).
	anySession
	// fullSession: con la sesión completa, contraseña y segundo factor.
	fullSession
)

// routes registra las rutas. Cualquier otra ruta bajo /api/ responde 404 en JSON; cualquier
// otra ruta fuera de /api/ es del frontend, que decide qué pantalla mostrar.
func (server *Server) routes() {
	add := func(pattern string, needs access, run handler) {
		server.mux.HandleFunc(pattern, func(writer http.ResponseWriter, request *http.Request) {
			server.serve(writer, request, needs, run)
		})
	}

	// Salud y acceso (auth.go).
	add("GET /api/health", public, server.handleHealth)
	add("GET /api/admin/session", public, server.handleSession)
	add("POST /api/admin/login", public, server.handleLogin)
	add("POST /api/admin/login/code", anySession, server.handleCode)
	add("GET /api/admin/2fa/setup", anySession, server.handleSetupStart)
	add("POST /api/admin/2fa/setup", anySession, server.handleSetupConfirm)
	add("POST /api/admin/logout", anySession, server.handleLogout)

	// Seguridad y bitácora (security.go).
	add("GET /api/admin/security", fullSession, server.handleSecurity)
	add("POST /api/admin/security/backup-codes", fullSession, server.handleBackupCodes)
	add("POST /api/admin/security/devices/{id}/forget", fullSession, server.handleForgetDevice)
	add("POST /api/admin/security/devices/forget-all", fullSession, server.handleForgetAllDevices)
	add("POST /api/admin/security/password", fullSession, server.handlePassword)
	add("GET /api/admin/audit", fullSession, server.handleAudit)

	// Las pantallas (data.go).
	add("GET /api/admin/overview", fullSession, server.handleOverview)
	add("GET /api/admin/accounts", fullSession, server.handleAccounts)
	add("POST /api/admin/accounts", fullSession, server.handleCreateAccount)
	add("GET /api/admin/accounts/{id}", fullSession, server.handleAccount)
	add("POST /api/admin/accounts/{id}/suspend", fullSession, server.handleSuspendAccount)
	add("POST /api/admin/accounts/{id}/reactivate", fullSession, server.handleReactivateAccount)
	add("GET /api/admin/branches", fullSession, server.handleBranches)
	add("POST /api/admin/branches", fullSession, server.handleCreateBranch)
	add("GET /api/admin/branches/{id}", fullSession, server.handleBranch)
	add("POST /api/admin/branches/{id}/license", fullSession, server.handleBranchLicense)
	add("POST /api/admin/branches/{id}/link-code", fullSession, server.handleLinkCode)
	add("POST /api/admin/branches/{id}/unlink", fullSession, server.handleUnlink)
	add("POST /api/admin/branches/{id}/auto-link", fullSession, server.handleAutoLink)
	add("POST /api/admin/branches/{id}/replacements/{replacement}/approve", fullSession, server.handleApproveReplacement)
	add("POST /api/admin/branches/{id}/replacements/{replacement}/reject", fullSession, server.handleRejectReplacement)
	add("GET /api/admin/alerts", fullSession, server.handleAlerts)
	add("POST /api/admin/alerts/{id}/attend", fullSession, server.handleAttendAlert)

	// Lo que no es una ruta de la API.
	server.mux.HandleFunc("/api/", func(writer http.ResponseWriter, request *http.Request) {
		server.serve(writer, request, public, func(call *call) {
			call.fail(http.StatusNotFound, "not_found", "Esa ruta no existe en el panel.")
		})
	})
	server.mux.HandleFunc("GET /robots.txt", server.serveRobots)
	// «/» sin método: con «GET /» chocaría con «/api/», que acepta cualquier método. El método
	// lo revisa serveFrontend.
	server.mux.HandleFunc("/", server.serveFrontend)
}

// ServeHTTP pone los encabezados de seguridad en toda respuesta y enruta la petición.
func (server *Server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	header := writer.Header()
	header.Set("Content-Security-Policy", contentSecurityPolicy)
	header.Set("X-Frame-Options", "DENY")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Robots-Tag", "noindex, nofollow")
	header.Set("Cross-Origin-Opener-Policy", "same-origin")
	header.Set("Cross-Origin-Resource-Policy", "same-origin")
	header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
	server.mux.ServeHTTP(writer, request)
}

// call es una petición a la API del panel, con lo que se sabe de quién la hace.
type call struct {
	server  *Server
	writer  http.ResponseWriter
	request *http.Request
	ctx     context.Context
	// now es la hora de la nube al llegar la petición.
	now time.Time
	// ip y userAgent son de quien llama; quedan en la bitácora.
	ip        string
	userAgent string
	// session es la sesión de la cookie, o nil si no hay una vigente.
	session *session
	// status y code son lo que se respondió, para el registro del servicio.
	status int
	code   string
}

// serve prepara la llamada, revisa la sesión y la protección contra CSRF que pide la ruta, y
// la atiende.
func (server *Server) serve(writer http.ResponseWriter, request *http.Request, needs access, run handler) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(request.Context(), requestTimeout)
	defer cancel()
	userAgent := request.UserAgent()
	if len(userAgent) > 300 {
		userAgent = userAgent[:300]
	}
	current := &call{
		server:    server,
		writer:    writer,
		request:   request.WithContext(ctx),
		ctx:       ctx,
		now:       server.options.Clock.Now(),
		ip:        httpapi.ClientIP(request, server.options.TrustedProxies),
		userAgent: userAgent,
		status:    http.StatusOK,
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			server.options.Logger.Error("error del programa al atender una petición del panel",
				"path", request.URL.Path, "panic", recovered, "stack", string(debug.Stack()))
			current.fail(http.StatusInternalServerError, "internal_error", "El panel tuvo un problema. Intenta de nuevo.")
		}
		server.options.Logger.Info("petición del panel",
			"method", request.Method,
			"path", request.URL.Path,
			"status", current.status,
			"code", current.code,
			"ms", time.Since(started).Milliseconds(),
			"ip", current.ip)
	}()

	// Lo que cambia algo debe venir del propio panel (D-123).
	changes := request.Method != http.MethodGet && request.Method != http.MethodHead
	if changes {
		if problem := sameOrigin(request); problem != "" {
			current.fail(http.StatusForbidden, "csrf_failed", problem)
			return
		}
	}

	if needs != public || request.URL.Path == "/api/admin/session" || request.URL.Path == "/api/admin/login" {
		loaded, err := server.loadSession(ctx, request, current.now)
		if err != nil {
			current.unexpected(err)
			return
		}
		current.session = loaded
	}
	switch needs {
	case anySession:
		if current.session == nil {
			current.fail(http.StatusUnauthorized, "unauthorized", "Tu sesión terminó. Entra otra vez.")
			return
		}
	case fullSession:
		if current.session == nil || current.session.State != stateFull {
			current.fail(http.StatusUnauthorized, "unauthorized", "Tu sesión terminó. Entra otra vez.")
			return
		}
	}
	// Con sesión, lo que cambia algo lleva el token contra CSRF de esa sesión.
	if changes && current.session != nil && needs != public {
		if !current.session.checkCSRF(request.Header.Get("X-CSRF-Token")) {
			current.fail(http.StatusForbidden, "csrf_failed", "La página está desactualizada. Recárgala e intenta de nuevo.")
			return
		}
	}
	if current.session != nil {
		if err := server.touchSession(ctx, current.session, current.now); err != nil {
			current.unexpected(err)
			return
		}
	}
	run(current)
}

// sameOrigin revisa que una petición que cambia algo venga del propio panel: que sea JSON y,
// si el navegador manda Origin o Sec-Fetch-Site, que sean del mismo sitio. Devuelve el
// problema, o vacío si no hay.
func sameOrigin(request *http.Request) string {
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return "La petición debe ser JSON."
	}
	if site := request.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return "La petición no viene del panel."
	}
	if origin := request.Header.Get("Origin"); origin != "" {
		// Origin es «esquema://host[:puerto]». Debe ser el mismo host al que llegó la
		// petición (Nginx pasa el Host original).
		_, host, found := strings.Cut(origin, "://")
		if !found || !strings.EqualFold(host, request.Host) {
			return "La petición no viene del panel."
		}
	}
	return ""
}

// readJSON lee el cuerpo JSON de la petición en target. Si no se puede, responde 400 y
// devuelve falso.
func (call *call) readJSON(target any) bool {
	body, err := io.ReadAll(io.LimitReader(call.request.Body, maxBody+1))
	if err != nil {
		call.fail(http.StatusBadRequest, "invalid_request", "No se pudo leer la petición.")
		return false
	}
	if len(body) > maxBody {
		call.fail(http.StatusRequestEntityTooLarge, "payload_too_large", "La petición es demasiado grande.")
		return false
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		body = []byte("{}")
	}
	if err := json.Unmarshal(body, target); err != nil {
		call.fail(http.StatusBadRequest, "invalid_request", "La petición no tiene el formato correcto.")
		return false
	}
	return true
}

// writeJSON responde con un objeto JSON.
func (call *call) writeJSON(status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		call.server.options.Logger.Error("no se pudo escribir la respuesta del panel", "error", err.Error())
		status = http.StatusInternalServerError
		body = []byte(`{"error":{"code":"internal_error","message":"El panel tuvo un problema."}}`)
	}
	header := call.writer.Header()
	header.Set("Content-Type", "application/json; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	call.status = status
	call.writer.WriteHeader(status)
	_, _ = call.writer.Write(body)
}

// errorBody es la forma de un error del panel.
type errorBody struct {
	Error errorDetail `json:"error"`
}

// errorDetail es el error: un código estable, para el programa, y un texto para la persona.
type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// RetryAfter son los segundos de espera, cuando hay un bloqueo.
	RetryAfter int `json:"retry_after,omitempty"`
}

// fail responde un error.
func (call *call) fail(status int, code string, message string) {
	call.code = code
	call.writeJSON(status, errorBody{Error: errorDetail{Code: code, Message: message}})
}

// unexpected responde a un error que no es de quien usa el panel. El detalle va al registro
// del servicio, nunca a la respuesta. Un *admin.UserError sí se le explica.
func (call *call) unexpected(err error) {
	var userProblem *admin.UserError
	if errors.As(err, &userProblem) {
		call.fail(http.StatusBadRequest, "rejected", userProblem.Error())
		return
	}
	if errors.Is(err, context.Canceled) && call.request.Context().Err() != nil {
		call.status = 499
		return
	}
	var connectError *pgconn.ConnectError
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &connectError) {
		call.server.options.Logger.Warn("la base de datos no está disponible", "path", call.request.URL.Path, "error", err.Error())
		call.fail(http.StatusServiceUnavailable, "unavailable", "La base de datos no responde. Intenta en un momento.")
		return
	}
	call.server.options.Logger.Error("error inesperado en el panel", "path", call.request.URL.Path, "error", err.Error())
	call.fail(http.StatusInternalServerError, "internal_error", "El panel tuvo un problema. Intenta de nuevo.")
}

// handleHealth responde que el proceso está vivo, sin sesión y sin tocar la base: es la
// comprobación de Nginx y de quien vigila el servicio.
func (server *Server) handleHealth(call *call) {
	call.writeJSON(http.StatusOK, map[string]string{"status": "ok", "service": "panel"})
}

// serveRobots responde robots.txt: nada se indexa.
func (server *Server) serveRobots(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
	writer.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = io.WriteString(writer, robotsTxt)
}

// serveFrontend sirve el frontend compilado. Un archivo que existe se manda tal cual (los de
// assets/ llevan su hash en el nombre y se pueden guardar un año); cualquier otra ruta recibe
// index.html, porque es una pantalla del frontend.
func (server *Server) serveFrontend(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writer.Header().Set("Allow", "GET, HEAD")
		http.Error(writer, "Método no permitido.", http.StatusMethodNotAllowed)
		return
	}
	assets := server.options.Assets
	if assets == nil {
		http.NotFound(writer, request)
		return
	}
	name := strings.TrimPrefix(request.URL.Path, "/")
	if name != "" && name != "index.html" && fs.ValidPath(name) {
		if info, err := fs.Stat(assets, name); err == nil && !info.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				writer.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				writer.Header().Set("Cache-Control", "no-cache")
			}
			http.ServeFileFS(writer, request, assets, name)
			return
		}
		// Un archivo que no existe con extensión (una imagen, un script viejo) es un 404: no
		// tiene sentido mandarle la página.
		if strings.Contains(name[strings.LastIndex(name, "/")+1:], ".") {
			http.NotFound(writer, request)
			return
		}
	}
	page, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		http.Error(writer, "El panel no está compilado.", http.StatusServiceUnavailable)
		return
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("Content-Length", strconv.Itoa(len(page)))
	_, _ = writer.Write(page)
}
