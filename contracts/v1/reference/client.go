package cloudcontract

// Un cliente de ejemplo: hace lo que debe hacer AD-EL POS en cada llamada a la nube. Pide el
// desafío, arma el mensaje, firma y envía. Es la base del simulador de punto de venta.
//
// En AD-EL POS la firma debe pasar por su módulo de licencias (la llave privada no sale de
// ahí): por eso el cliente no recibe la llave, sino una función que firma.

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Nombres de los encabezados de una petición firmada.
const (
	HeaderServerID    = "X-AdelPOS-Server-Id"
	HeaderPublicKey   = "X-AdelPOS-Public-Key"
	HeaderChallengeID = "X-AdelPOS-Challenge-Id"
	HeaderPOSTime     = "X-AdelPOS-POS-Time"
	HeaderSignature   = "X-AdelPOS-Signature"
)

// Propósitos de un desafío.
const (
	// PurposeLink es el desafío para vincular.
	PurposeLink = "link"
	// PurposeRequest es el desafío para cualquier petición firmada.
	PurposeRequest = "request"
)

// Signer firma un mensaje con la llave privada Ed25519 de la instalación y devuelve los 64
// bytes de la firma.
type Signer func(message []byte) ([]byte, error)

// Client es un cliente de la API de ADEL POS Cloud para una instalación.
type Client struct {
	// BaseURL es la dirección base de la API: «https://cloud.sicrat.com/api/v1».
	BaseURL string
	// Environment es el entorno de la nube: «test» o «production».
	Environment string
	// Host es el host que va en los mensajes firmados. Si está vacío se toma de BaseURL
	// (ver HostFromBaseURL). Solo hace falta darlo en pruebas.
	Host string
	// ServerID y PublicKey son el par de la instalación.
	ServerID  string
	PublicKey string
	// Sign firma con la llave de la instalación.
	Sign Signer
	// HTTPClient hace las peticiones. Si es nil se usa uno con 60 segundos de espera.
	HTTPClient *http.Client
	// Now da la hora del punto de venta. Si es nil se usa time.Now.
	Now func() time.Time
}

// HealthResponse es la respuesta de GET /api/health: si la nube está viva y de qué entorno es.
type HealthResponse struct {
	Status      string `json:"status"`
	Environment string `json:"environment"`
}

// Challenge es la respuesta de POST /challenges.
type Challenge struct {
	ChallengeID string `json:"challenge_id"`
	Nonce       string `json:"nonce"`
	ExpiresAt   string `json:"expires_at"`
	ServerTime  string `json:"server_time"`
}

// LinkInfo describe la vinculación de la instalación.
type LinkInfo struct {
	LinkID      string `json:"link_id"`
	BranchName  string `json:"branch_name"`
	AccountName string `json:"account_name"`
	LinkedAt    string `json:"linked_at"`
}

// CloudState es el objeto «cloud»: si la función ADEL POS Cloud está activa para la sucursal.
type CloudState struct {
	Active          bool    `json:"active"`
	Reason          string  `json:"reason"`
	LicenseID       string  `json:"license_id"`
	LicenseRevision *int64  `json:"license_revision"`
	Until           *string `json:"until"`
	GraceEndsAt     *string `json:"grace_ends_at"`
	EvaluatedAt     string  `json:"evaluated_at"`
}

// StreamState es el estado de un flujo en la época vigente.
type StreamState struct {
	LastSequence int64   `json:"last_sequence"`
	LastBatchAt  *string `json:"last_batch_at"`
	// Los tres siguientes solo vienen en el flujo «history».
	Complete     bool  `json:"complete"`
	SentRecords  int64 `json:"sent_records"`
	TotalRecords int64 `json:"total_records"`
}

// DataState es el objeto «data»: lo que la nube ha recibido de la sucursal.
type DataState struct {
	Epoch   *string `json:"epoch"`
	Streams struct {
		Live    StreamState `json:"live"`
		History StreamState `json:"history"`
	} `json:"streams"`
	LegacyBatchesComplete []string `json:"legacy_batches_complete"`
	QuarantinedRecords    int64    `json:"quarantined_records"`
	MissingAfterRestore   int64    `json:"missing_after_restore"`
}

// ClockState es el objeto «clock»: la comparación de la hora del punto de venta con la nube.
type ClockState struct {
	POSTime     string `json:"pos_time"`
	ServerTime  string `json:"server_time"`
	SkewSeconds int64  `json:"skew_seconds"`
	Warning     bool   `json:"warning"`
}

// LinkResponse es la respuesta de POST /links.
type LinkResponse struct {
	Link       LinkInfo   `json:"link"`
	Cloud      CloudState `json:"cloud"`
	Data       DataState  `json:"data"`
	Clock      ClockState `json:"clock"`
	ServerTime string     `json:"server_time"`
}

// StatusResponse es la respuesta de GET /status.
type StatusResponse struct {
	Link          LinkInfo   `json:"link"`
	Cloud         CloudState `json:"cloud"`
	Data          DataState  `json:"data"`
	LastContactAt *string    `json:"last_contact_at"`
	Clock         ClockState `json:"clock"`
	ServerTime    string     `json:"server_time"`
}

// LicenseResponse es la respuesta de PUT /license.
type LicenseResponse struct {
	License struct {
		LicenseID       string `json:"license_id"`
		LicenseRevision int64  `json:"license_revision"`
		Changed         bool   `json:"changed"`
	} `json:"license"`
	Cloud      CloudState `json:"cloud"`
	Clock      ClockState `json:"clock"`
	ServerTime string     `json:"server_time"`
}

// CheckpointResult es el resultado de comparar un corte de control.
type CheckpointResult struct {
	ID     string `json:"id"`
	Result string `json:"result"`
}

// BatchResponse es la respuesta de POST /batches.
type BatchResponse struct {
	Stream           string `json:"stream"`
	AcceptedSequence int64  `json:"accepted_sequence"`
	Duplicate        bool   `json:"duplicate"`
	Records          struct {
		Applied     int64 `json:"applied"`
		Unchanged   int64 `json:"unchanged"`
		Quarantined int64 `json:"quarantined"`
		// ExcludedColumnsDropped son las columnas excluidas por el contrato que traían los
		// registros del lote y que la nube descartó sin guardar (sección 8.6). Con un envío
		// que arma cada registro solo con las columnas del contrato, siempre es cero.
		ExcludedColumnsDropped int64 `json:"excluded_columns_dropped"`
	} `json:"records"`
	Checkpoints []CheckpointResult `json:"checkpoints"`
	Cloud       CloudState         `json:"cloud"`
	Data        DataState          `json:"data"`
	Clock       ClockState         `json:"clock"`
	ServerTime  string             `json:"server_time"`
}

// UnlinkResponse es la respuesta de POST /unlink.
type UnlinkResponse struct {
	Unlinked   bool   `json:"unlinked"`
	UnlinkedAt string `json:"unlinked_at"`
	ServerTime string `json:"server_time"`
}

// AutoLinkTarget es la sucursal a la que quedaría (o ya está) vinculada la instalación, en la
// respuesta de la consulta de conexión automática.
type AutoLinkTarget struct {
	// BranchID es el identificador de la sucursal (versión 1.1.1). El punto de venta lo guarda,
	// lo manda como expected_branch_id al vincular (Client.AutoLink) y confirma el destino por
	// él, no por el nombre: con otro nombre y el mismo BranchID, es la misma sucursal.
	BranchID    string `json:"branch_id"`
	AccountName string `json:"account_name"`
	BranchName  string `json:"branch_name"`
	// ReplacesInstallation es verdadero si vincular reemplazaría a otra computadora: con
	// «ready», solo con una aprobación vigente del propietario para este par; con
	// «replacement_pending_approval», siempre.
	ReplacesInstallation bool `json:"replaces_installation"`
}

// AutoLinkInfo es el objeto «link» de la respuesta de POST /links/auto: el de LinkInfo y,
// además, el identificador de la sucursal (versión 1.1.1).
type AutoLinkInfo struct {
	LinkInfo
	// BranchID es el identificador de la sucursal a la que quedó vinculada la instalación.
	BranchID string `json:"branch_id"`
}

// AutoLinkResponse es la respuesta 200 de POST /links/auto: la de POST /links, con el
// branch_id en «link» (versión 1.1.1).
type AutoLinkResponse struct {
	Link       AutoLinkInfo `json:"link"`
	Cloud      CloudState   `json:"cloud"`
	Data       DataState    `json:"data"`
	Clock      ClockState   `json:"clock"`
	ServerTime string       `json:"server_time"`
}

// LinkResponse devuelve la respuesta en la forma de la de POST /links, sin el branch_id: lo
// que se hace después de vincular es lo mismo con clave o en automático (sección 5.7).
func (response *AutoLinkResponse) LinkResponse() *LinkResponse {
	return &LinkResponse{
		Link:       response.Link.LinkInfo,
		Cloud:      response.Cloud,
		Data:       response.Data,
		Clock:      response.Clock,
		ServerTime: response.ServerTime,
	}
}

// AutoLinkReplacement es la última solicitud de reemplazo de este par en la sucursal, en la
// consulta con «replacement_pending_approval» (sección 5 bis.6). Desde la versión 1.1.0.
type AutoLinkReplacement struct {
	// Status es ReplacementStatusPending, ReplacementStatusRejected o ReplacementStatusExpired.
	Status string `json:"status"`
	// RequestedAt es cuándo la pidió.
	RequestedAt string `json:"requested_at"`
	// DecidedAt es cuándo la aprobó o la rechazó el propietario; nil si sigue pendiente.
	DecidedAt *string `json:"decided_at"`
}

// ErrorObject es el objeto «error» de una respuesta de error. La consulta de conexión
// automática lo trae dentro de una respuesta 200 cuando vincular fallaría.
type ErrorObject struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details"`
}

// AutoLinkCheckResponse es la respuesta 200 de POST /links/auto/check (versión 1.1.0).
type AutoLinkCheckResponse struct {
	// Result es «ready», «already_linked» o «rejected».
	Result string `json:"result"`
	// Link viene con «ready» y «already_linked», y también con «rejected» por
	// «replacement_pending_approval» (con ReplacesInstallation verdadero), para mostrar el
	// destino antes de «Pedir el cambio». nil con los demás «rejected».
	Link *AutoLinkTarget `json:"link"`
	// Error viene con «rejected»: es el error que respondería POST /links/auto, salvo el texto
	// de «replacement_pending_approval», que en la consulta es otro (ReplacementCheckText).
	Error *ErrorObject `json:"error"`
	// Cloud es el estado de «cloud» con la licencia presentada, si la licencia es válida.
	Cloud *CloudState `json:"cloud"`
	// Replacement viene solo con «replacement_pending_approval»: la última solicitud de
	// reemplazo de este par en esa sucursal. nil si nunca la pidió (la nube manda null) o si
	// el error es otro (no viene). Desde la versión 1.1.0.
	Replacement *AutoLinkReplacement `json:"replacement,omitempty"`
	ServerTime  string               `json:"server_time"`
}

// APIError es una respuesta de error de la nube.
type APIError struct {
	// Status es el estado HTTP.
	Status int
	// Code, Message, Retryable y Details son los campos de «error» en la respuesta.
	Code      string
	Message   string
	Retryable bool
	Details   map[string]any
	// ServerTime es la hora de la nube.
	ServerTime string
	// RetryAfter son los segundos del encabezado Retry-After, o 0 si no vino.
	RetryAfter int
}

// Error implementa la interfaz error.
func (apiError *APIError) Error() string {
	return fmt.Sprintf("la nube respondió %d %s: %s", apiError.Status, apiError.Code, apiError.Message)
}

// HostFromBaseURL devuelve el host que va en los mensajes firmados, a partir de la dirección
// base configurada en el punto de venta: el nombre en minúsculas, con su puerto solo si la
// dirección lo trae y no es el puerto normal del esquema (443 en https, 80 en http).
//
//	https://cloud.sicrat.com/api/v1   →  cloud.sicrat.com
//	http://localhost:8710/api/v1      →  localhost:8710
func HostFromBaseURL(baseURL string) (string, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" {
		return "", errors.New("la dirección de la nube no es válida")
	}
	host := strings.ToLower(parsed.Host)
	if parsed.Scheme == "https" {
		host = strings.TrimSuffix(host, ":443")
	}
	if parsed.Scheme == "http" {
		host = strings.TrimSuffix(host, ":80")
	}
	return host, nil
}

// apiSuffix es el final de la dirección base de la API. De ahí cuelgan todas las rutas, menos
// la de salud.
const apiSuffix = "/api/v1"

// HealthURL devuelve la dirección de GET /api/health a partir de la dirección base de la API.
// La ruta de salud está fuera de «/api/v1» (contrato, sección 6.4):
//
//	https://cloud.sicrat.com/api/v1   →  https://cloud.sicrat.com/api/health
//	http://localhost:8710/api/v1      →  http://localhost:8710/api/health
func HealthURL(baseURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSuffix(baseURL, "/"))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return "", errors.New("la dirección de la nube no es válida")
	}
	if !strings.HasSuffix(parsed.Path, apiSuffix) {
		return "", errors.New("la dirección base de la nube debe terminar en /api/v1")
	}
	parsed.Path = strings.TrimSuffix(parsed.Path, apiSuffix) + "/api/health"
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), nil
}

// Health consulta GET /api/health, sin firma y sin desafío.
//
// El punto de venta la llama antes de vincularse (contrato, sección 3.2): si el entorno que
// responde la nube no es el de la licencia de la instalación, no presenta la clave de conexión
// y muestra «Esta dirección es de otro entorno». EnvironmentMatches hace esa comparación.
func (client *Client) Health(ctx context.Context) (*HealthResponse, error) {
	address, err := HealthURL(client.BaseURL)
	if err != nil {
		return nil, err
	}
	var response HealthResponse
	if err := client.do(ctx, http.MethodGet, address, nil, nil, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

// EnvironmentMatches dice si la nube es del mismo entorno para el que firma esta instalación
// (client.Environment, que debe ser el de su licencia).
func (client *Client) EnvironmentMatches(health *HealthResponse) bool {
	return health != nil && health.Environment != "" && health.Environment == client.Environment
}

// RequestChallenge pide un desafío de un solo uso para el par de la instalación.
func (client *Client) RequestChallenge(ctx context.Context, purpose string) (*Challenge, error) {
	body, err := json.Marshal(map[string]string{
		"purpose":                 purpose,
		"server_id":               client.ServerID,
		"installation_public_key": client.PublicKey,
	})
	if err != nil {
		return nil, err
	}
	var challenge Challenge
	if err := client.send(ctx, http.MethodPost, "/challenges", nil, body, &challenge); err != nil {
		return nil, err
	}
	return &challenge, nil
}

// Link vincula la instalación con una sucursal usando una clave de conexión.
//
// Pasos: normaliza la clave, pide un desafío «link», firma el mensaje de vinculación y envía
// la prueba en el cuerpo. licenseJWS es la licencia vigente de la instalación.
func (client *Client) Link(ctx context.Context, linkCode string, licenseJWS string, appVersion string) (*LinkResponse, error) {
	normalized, ok := NormalizeLinkCode(linkCode)
	if !ok {
		return nil, errors.New("la clave de conexión no tiene el formato CLD-XXXX-XXXX-XXXX")
	}
	host, err := client.signingHost()
	if err != nil {
		return nil, err
	}
	challenge, err := client.RequestChallenge(ctx, PurposeLink)
	if err != nil {
		return nil, err
	}
	posTime := FormatInstant(client.now())
	signature, err := client.Sign(LinkMessage(LinkProof{
		Environment:           client.Environment,
		Host:                  host,
		ChallengeID:           challenge.ChallengeID,
		Nonce:                 challenge.Nonce,
		ServerID:              client.ServerID,
		InstallationPublicKey: client.PublicKey,
		LinkCode:              normalized,
		LicenseJWS:            licenseJWS,
		POSTime:               posTime,
	}))
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]string{
		"link_code":               FormatLinkCode(normalized),
		"server_id":               client.ServerID,
		"installation_public_key": client.PublicKey,
		"license_jws":             licenseJWS,
		"app_version":             appVersion,
		"pos_time":                posTime,
		"challenge_id":            challenge.ChallengeID,
		"proof":                   EncodeBase64URL(signature),
	})
	if err != nil {
		return nil, err
	}
	var response LinkResponse
	if err := client.send(ctx, http.MethodPost, "/links", nil, body, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

// AutoLinkCheck consulta, sin vincular, qué pasaría con la conexión automática (versión
// 1.1.0). Firma el mensaje «ADELPOS-CLOUD-V1-AUTOLINK-CHECK» con un desafío «link».
func (client *Client) AutoLinkCheck(ctx context.Context, licenseJWS string, appVersion string) (*AutoLinkCheckResponse, error) {
	var response AutoLinkCheckResponse
	if err := client.autoLink(ctx, "/links/auto/check", AutoLinkCheckMessage, licenseJWS, appVersion, "", &response); err != nil {
		return nil, err
	}
	return &response, nil
}

// AutoLink vincula la instalación sin clave de conexión, con la sucursal que el propietario
// creó con el license_id de su licencia (versión 1.1.0). Solo se llama después de que una
// persona aceptó el aviso de privacidad en el punto de venta. Firma el mensaje
// «ADELPOS-CLOUD-V1-AUTOLINK» con un desafío «link».
//
// expectedBranchID es el branch_id que dio la consulta (AutoLinkTarget.BranchID): la nube
// responde 409 branch_mismatch si la sucursal de la licencia ya es otra, y así nunca se vincula
// a un destino que la persona no vio. Vacío, no se manda (versión 1.1.1). No entra en el
// mensaje firmado.
//
// La respuesta es la de Link con el branch_id en «link» (AutoLinkResponse.LinkResponse la
// devuelve en la forma de Link).
func (client *Client) AutoLink(ctx context.Context, licenseJWS string, appVersion string, expectedBranchID string) (*AutoLinkResponse, error) {
	var response AutoLinkResponse
	if err := client.autoLink(ctx, "/links/auto", AutoLinkMessage, licenseJWS, appVersion, expectedBranchID, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

// autoLink hace una de las dos llamadas de la conexión automática: pide un desafío «link»,
// firma el mensaje de esa ruta y envía la prueba en el cuerpo (los campos de POST /links sin
// «link_code»). Si expectedBranchID no está vacío, lo agrega al cuerpo como
// «expected_branch_id», fuera del mensaje firmado (solo la vinculación lo manda).
func (client *Client) autoLink(ctx context.Context, route string, message func(AutoLinkProof) []byte,
	licenseJWS string, appVersion string, expectedBranchID string, target any) error {
	host, err := client.signingHost()
	if err != nil {
		return err
	}
	challenge, err := client.RequestChallenge(ctx, PurposeLink)
	if err != nil {
		return err
	}
	posTime := FormatInstant(client.now())
	signature, err := client.Sign(message(AutoLinkProof{
		Environment:           client.Environment,
		Host:                  host,
		ChallengeID:           challenge.ChallengeID,
		Nonce:                 challenge.Nonce,
		ServerID:              client.ServerID,
		InstallationPublicKey: client.PublicKey,
		LicenseJWS:            licenseJWS,
		POSTime:               posTime,
	}))
	if err != nil {
		return err
	}
	fields := map[string]string{
		"server_id":               client.ServerID,
		"installation_public_key": client.PublicKey,
		"license_jws":             licenseJWS,
		"app_version":             appVersion,
		"pos_time":                posTime,
		"challenge_id":            challenge.ChallengeID,
		"proof":                   EncodeBase64URL(signature),
	}
	if expectedBranchID != "" {
		fields["expected_branch_id"] = expectedBranchID
	}
	body, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return client.send(ctx, http.MethodPost, route, nil, body, target)
}

// Status consulta el estado de la vinculación.
func (client *Client) Status(ctx context.Context) (*StatusResponse, error) {
	var response StatusResponse
	if err := client.signed(ctx, http.MethodGet, "/status", "", nil, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

// DeliverLicense entrega a la nube la licencia vigente de la instalación. Se llama cada vez
// que el punto de venta recibe una revisión nueva del servidor de licencias.
func (client *Client) DeliverLicense(ctx context.Context, licenseJWS string) (*LicenseResponse, error) {
	body, err := json.Marshal(map[string]string{"license_jws": licenseJWS})
	if err != nil {
		return nil, err
	}
	var response LicenseResponse
	if err := client.signed(ctx, http.MethodPut, "/license", "", body, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

// SendBatch envía un lote. body es el JSON del lote; con compress se envía con gzip. La firma
// se hace aquí, al enviar, sobre el cuerpo tal como viaja.
func (client *Client) SendBatch(ctx context.Context, body []byte, compress bool) (*BatchResponse, error) {
	encoding := ""
	if compress {
		var packed bytes.Buffer
		writer := gzip.NewWriter(&packed)
		if _, err := writer.Write(body); err != nil {
			return nil, err
		}
		if err := writer.Close(); err != nil {
			return nil, err
		}
		body = packed.Bytes()
		encoding = "gzip"
	}
	var response BatchResponse
	if err := client.signed(ctx, http.MethodPost, "/batches", encoding, body, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

// Unlink desvincula la instalación de su sucursal.
func (client *Client) Unlink(ctx context.Context) (*UnlinkResponse, error) {
	var response UnlinkResponse
	if err := client.signed(ctx, http.MethodPost, "/unlink", "", []byte("{}"), &response); err != nil {
		return nil, err
	}
	return &response, nil
}

// signed hace una petición firmada: pide un desafío «request», arma el mensaje con el cuerpo
// tal como va a viajar, firma y envía con los encabezados del contrato.
func (client *Client) signed(ctx context.Context, method string, route string, encoding string, body []byte, target any) error {
	host, err := client.signingHost()
	if err != nil {
		return err
	}
	base, err := url.Parse(client.BaseURL)
	if err != nil {
		return errors.New("la dirección de la nube no es válida")
	}
	challenge, err := client.RequestChallenge(ctx, PurposeRequest)
	if err != nil {
		return err
	}
	posTime := FormatInstant(client.now())
	signature, err := client.Sign(RequestMessage(SignedRequest{
		Environment:           client.Environment,
		Host:                  host,
		Method:                method,
		Path:                  strings.TrimSuffix(base.Path, "/") + route,
		ContentEncoding:       encoding,
		ChallengeID:           challenge.ChallengeID,
		Nonce:                 challenge.Nonce,
		ServerID:              client.ServerID,
		InstallationPublicKey: client.PublicKey,
		POSTime:               posTime,
		Body:                  body,
	}))
	if err != nil {
		return err
	}
	headers := map[string]string{
		HeaderServerID:    client.ServerID,
		HeaderPublicKey:   client.PublicKey,
		HeaderChallengeID: challenge.ChallengeID,
		HeaderPOSTime:     posTime,
		HeaderSignature:   EncodeBase64URL(signature),
	}
	if encoding != "" {
		headers["Content-Encoding"] = encoding
	}
	return client.send(ctx, method, route, headers, body, target)
}

// send hace una petición a una ruta de la API (las que cuelgan de la dirección base).
func (client *Client) send(ctx context.Context, method string, route string, headers map[string]string, body []byte, target any) error {
	return client.do(ctx, method, strings.TrimSuffix(client.BaseURL, "/")+route, headers, body, target)
}

// do hace la petición HTTP a una dirección completa y lee la respuesta: con estado 200 la
// decodifica en target; con cualquier otro devuelve un *APIError.
func (client *Client) do(ctx context.Context, method string, address string, headers map[string]string, body []byte, target any) error {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	httpClient := client.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	response, err := httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return err
	}
	if response.StatusCode == http.StatusOK {
		if err := json.Unmarshal(raw, target); err != nil {
			return fmt.Errorf("la respuesta de la nube no se pudo leer: %w", err)
		}
		return nil
	}
	return parseAPIError(response, raw)
}

// parseAPIError convierte una respuesta de error en un *APIError. Si el cuerpo no tiene la
// forma del contrato (por ejemplo, un error del proxy), conserva el estado HTTP.
func parseAPIError(response *http.Response, raw []byte) *APIError {
	var envelope struct {
		Error struct {
			Code      string         `json:"code"`
			Message   string         `json:"message"`
			Retryable bool           `json:"retryable"`
			Details   map[string]any `json:"details"`
		} `json:"error"`
		ServerTime string `json:"server_time"`
	}
	apiError := &APIError{Status: response.StatusCode}
	if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Error.Code != "" {
		apiError.Code = envelope.Error.Code
		apiError.Message = envelope.Error.Message
		apiError.Retryable = envelope.Error.Retryable
		apiError.Details = envelope.Error.Details
		apiError.ServerTime = envelope.ServerTime
	} else {
		apiError.Code = "http_" + strconv.Itoa(response.StatusCode)
		apiError.Message = "La nube respondió con un error que no es del contrato."
		apiError.Retryable = response.StatusCode >= 500
	}
	if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil {
		apiError.RetryAfter = seconds
	}
	return apiError
}

// signingHost devuelve el host de los mensajes firmados.
func (client *Client) signingHost() (string, error) {
	if client.Host != "" {
		return client.Host, nil
	}
	return HostFromBaseURL(client.BaseURL)
}

// now devuelve la hora del punto de venta.
func (client *Client) now() time.Time {
	if client.Now != nil {
		return client.Now()
	}
	return time.Now()
}
