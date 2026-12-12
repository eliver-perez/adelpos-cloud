// Package httpapi es la API HTTP de ADEL POS Cloud: las rutas del contrato v1, los límites
// de tamaño y de peticiones, y el flujo de verificación de las peticiones firmadas.
package httpapi

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/apierr"
	"github.com/eliver-perez/adelpos-cloud/internal/clock"
	"github.com/eliver-perez/adelpos-cloud/internal/linking"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
	"github.com/eliver-perez/adelpos-cloud/internal/wire"
)

// requestTimeout es el tiempo máximo que el servicio trabaja en una petición.
const requestTimeout = 150 * time.Second

// unavailableRetryAfter son los segundos que se le pide esperar al punto de venta cuando la
// base no está disponible.
const unavailableRetryAfter = 30

// Options es lo que necesita la API para funcionar.
type Options struct {
	// Environment es el entorno de firma: «test» o «production».
	Environment string
	// PublicHost es el nombre público de la nube: entra en los mensajes firmados.
	PublicHost string
	// Pool son las conexiones del usuario de la aplicación.
	Pool *pgxpool.Pool
	// Clock es la hora de la nube.
	Clock clock.Clock
	// Keys son las llaves públicas de licencias de confianza, todas del entorno.
	Keys map[string]ed25519.PublicKey
	// TrustedProxies son las direcciones desde las que se acepta X-Forwarded-For.
	TrustedProxies []netip.Prefix
	// ClockWarningSeconds es el umbral del aviso de hora.
	ClockWarningSeconds int64
	// Limits son los límites de peticiones.
	Limits Limits
	// Logger recibe una línea por petición y los errores inesperados. Nunca recibe cuerpos,
	// licencias, claves de conexión ni firmas.
	Logger *slog.Logger
}

// Server es la API.
type Server struct {
	options Options
	trust   state.Trust
	linking *linking.Service
	routes  map[string]map[string]handlerFunc

	challengesByIP   *Limiter
	challengesByPair *Limiter
	linksByIP        *Limiter
	linkFailuresByIP *Limiter
	signedByPair     *Limiter
	autoChecksByIP   *Limiter
}

// handlerFunc atiende una ruta. Recibe la hora de la nube tomada al llegar la petición, para
// que toda la petición use el mismo instante.
type handlerFunc func(writer *responseRecorder, request *http.Request, now time.Time)

// New arma la API.
func New(options Options) *Server {
	if options.Logger == nil {
		options.Logger = slog.New(slog.DiscardHandler)
	}
	trust := state.Trust{Environment: options.Environment, Keys: options.Keys}
	server := &Server{
		options: options,
		trust:   trust,
		linking: &linking.Service{
			Pool:                options.Pool,
			Trust:               trust,
			PublicHost:          options.PublicHost,
			ClockWarningSeconds: options.ClockWarningSeconds,
		},
		challengesByIP:   NewLimiter(options.Limits.ChallengesPerMinutePerIP, time.Minute),
		challengesByPair: NewLimiter(options.Limits.ChallengesPerMinutePerPair, time.Minute),
		linksByIP:        NewLimiter(options.Limits.LinksPerHourPerIP, time.Hour),
		linkFailuresByIP: NewLimiter(options.Limits.LinkFailuresPerHourPerIP, time.Hour),
		signedByPair:     NewLimiter(options.Limits.SignedPerMinutePerPair, time.Minute),
		autoChecksByIP:   NewLimiter(options.Limits.AutoChecksPerHourPerIP, time.Hour),
	}
	server.routes = map[string]map[string]handlerFunc{
		"/api/health":        {http.MethodGet: server.handleHealth},
		"/api/v1/challenges": {http.MethodPost: server.handleChallenge},
		"/api/v1/links":      {http.MethodPost: server.handleLink},
		// La conexión automática (contrato 1.1.0).
		"/api/v1/links/auto/check": {http.MethodPost: server.handleAutoLinkCheck},
		"/api/v1/links/auto":       {http.MethodPost: server.handleAutoLink},
		"/api/v1/status":           {http.MethodGet: server.signed(endpointStatus)},
		"/api/v1/license":          {http.MethodPut: server.signed(endpointLicense)},
		"/api/v1/batches":          {http.MethodPost: server.signed(endpointBatches)},
		"/api/v1/unlink":           {http.MethodPost: server.signed(endpointUnlink)},
	}
	return server
}

// responseRecorder envuelve la respuesta para saber, al final, qué estado se envió y de qué
// instalación era la petición (para la línea del registro).
type responseRecorder struct {
	http.ResponseWriter
	status   int
	code     string
	serverID string
}

// WriteHeader recuerda el estado HTTP.
func (recorder *responseRecorder) WriteHeader(status int) {
	recorder.status = status
	recorder.ResponseWriter.WriteHeader(status)
}

// ServeHTTP enruta la petición. Una ruta que no existe responde «not_found» y un método que
// la ruta no admite, «method_not_allowed», con la misma forma de error que todo lo demás.
func (server *Server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	now := server.options.Clock.Now()
	started := time.Now()
	recorder := &responseRecorder{ResponseWriter: writer, status: http.StatusOK}

	ctx, cancel := context.WithTimeout(request.Context(), requestTimeout)
	defer cancel()
	request = request.WithContext(ctx)

	defer func() {
		if recovered := recover(); recovered != nil {
			server.options.Logger.Error("error del programa al atender una petición",
				"path", request.URL.Path, "panic", recovered, "stack", string(debug.Stack()))
			server.reject(recorder, now, apierr.New(cloudcontract.CodeInternalError))
		}
		server.options.Logger.Info("petición",
			"method", request.Method,
			"path", request.URL.Path,
			"status", recorder.status,
			"code", recorder.code,
			"ms", time.Since(started).Milliseconds(),
			"ip", clientIP(request, server.options.TrustedProxies),
			"server_id", recorder.serverID)
	}()

	methods, found := server.routes[request.URL.Path]
	if !found {
		server.reject(recorder, now, apierr.New(cloudcontract.CodeNotFound))
		return
	}
	handler, allowed := methods[request.Method]
	if !allowed {
		names := make([]string, 0, len(methods))
		for name := range methods {
			names = append(names, name)
		}
		sort.Strings(names)
		recorder.Header().Set("Allow", strings.Join(names, ", "))
		server.reject(recorder, now, apierr.New(cloudcontract.CodeMethodNotAllowed))
		return
	}
	handler(recorder, request, now)
}

// handleHealth responde que el proceso está vivo. No toca la base ni dice nada de ella: es
// la comprobación que usan Nginx y systemd.
func (server *Server) handleHealth(writer *responseRecorder, request *http.Request, now time.Time) {
	server.writeJSON(writer, http.StatusOK, wire.Health{Status: "ok", Environment: server.options.Environment})
}

// writeJSON escribe una respuesta JSON.
func (server *Server) writeJSON(writer *responseRecorder, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		server.options.Logger.Error("no se pudo escribir la respuesta", "error", err.Error())
		writer.WriteHeader(http.StatusInternalServerError)
		return
	}
	header := writer.Header()
	header.Set("Content-Type", "application/json; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	writer.WriteHeader(status)
	_, _ = writer.Write(body)
}

// reject escribe un rechazo del contrato: el estado HTTP, el texto para el usuario y si se
// reintenta salen del catálogo de errores del contrato.
func (server *Server) reject(writer *responseRecorder, now time.Time, rejection *apierr.Error) {
	if rejection.RetryAfter > 0 {
		writer.Header().Set("Retry-After", strconv.Itoa(rejection.RetryAfter))
	}
	detail, status := server.errorObject(rejection)
	writer.code = detail.Code
	server.writeJSON(writer, status, wire.ErrorResponse{
		Error:      detail,
		ServerTime: cloudcontract.FormatInstant(now),
	})
}

// errorObject arma el objeto «error» de un rechazo con el catálogo del contrato, y devuelve
// también su estado HTTP. Lo usan las respuestas de error y la consulta de conexión
// automática, que trae el error que respondería la vinculación dentro de una respuesta 200.
func (server *Server) errorObject(rejection *apierr.Error) (wire.ErrorDetail, int) {
	entry, found := cloudcontract.LookupErrorCode(rejection.Code)
	if !found {
		server.options.Logger.Error("código de error fuera del contrato", "code", rejection.Code)
		entry, _ = cloudcontract.LookupErrorCode(cloudcontract.CodeInternalError)
		rejection = apierr.New(cloudcontract.CodeInternalError)
	}
	details := rejection.Details
	if details == nil {
		details = map[string]any{}
	}
	if rejection.RetryAfter > 0 {
		details["retry_after"] = rejection.RetryAfter
	}
	message := entry.Message
	if rejection.Message != "" {
		message = rejection.Message
	}
	return wire.ErrorDetail{
		Code:      entry.Code,
		Message:   message,
		Retryable: entry.Retryable,
		Details:   details,
	}, entry.Status
}

// rateLimited escribe «rate_limited» con el tiempo de espera.
func (server *Server) rateLimited(writer *responseRecorder, now time.Time, wait time.Duration) {
	rejection := apierr.New(cloudcontract.CodeRateLimited)
	rejection.RetryAfter = retryAfterSeconds(wait)
	server.reject(writer, now, rejection)
}

// fail responde a un error inesperado. Si la base no está disponible responde «unavailable»
// y, si no, «internal_error». El detalle va al registro del servicio, nunca a la respuesta.
func (server *Server) fail(writer *responseRecorder, request *http.Request, now time.Time, err error) {
	if errors.Is(err, context.Canceled) && request.Context().Err() != nil {
		// Quien llamó cerró la conexión: no hay a quién responderle.
		server.options.Logger.Info("petición cancelada por el cliente", "path", request.URL.Path)
		writer.status = 499
		return
	}
	if isUnavailable(err) {
		server.options.Logger.Warn("la base de datos no está disponible", "path", request.URL.Path, "error", err.Error())
		rejection := apierr.New(cloudcontract.CodeUnavailable)
		rejection.RetryAfter = unavailableRetryAfter
		server.reject(writer, now, rejection)
		return
	}
	server.options.Logger.Error("error inesperado", "path", request.URL.Path, "error", err.Error())
	server.reject(writer, now, apierr.New(cloudcontract.CodeInternalError))
}

// isUnavailable dice si un error significa «la base no puede atender ahora»: no hay
// conexión, se acabó el tiempo, o PostgreSQL canceló la transacción por un candado.
// Reintentar más tarde tiene sentido.
func isUnavailable(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var connectError *pgconn.ConnectError
	if errors.As(err, &connectError) {
		return true
	}
	var databaseError *pgconn.PgError
	if errors.As(err, &databaseError) {
		switch databaseError.Code {
		case "57P01", "57P02", "57P03", // el servidor se está apagando o arrancando
			"53300",          // demasiadas conexiones
			"55P03",          // no se pudo tomar un candado a tiempo
			"40P01", "40001": // candado mutuo o conflicto entre transacciones
			return true
		}
	}
	return false
}
