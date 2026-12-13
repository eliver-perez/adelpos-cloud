package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/alerts"
	"github.com/eliver-perez/adelpos-cloud/internal/apierr"
	"github.com/eliver-perez/adelpos-cloud/internal/challenges"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/linking"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
	"github.com/eliver-perez/adelpos-cloud/internal/wire"
)

// maxLicenseJWS es el tamaño máximo admitido de una licencia. Una licencia real mide menos
// de 2 KiB.
const maxLicenseJWS = 16 << 10

// handleChallenge atiende POST /api/v1/challenges: entrega un desafío de un solo uso para un
// propósito y un par. No lleva firma: es el primer paso de cualquier petición.
func (server *Server) handleChallenge(writer *responseRecorder, request *http.Request, now time.Time) {
	ip := clientIP(request, server.options.TrustedProxies)
	if allowed, wait := server.challengesByIP.Allow(ip); !allowed {
		server.rateLimited(writer, now, wait)
		return
	}
	fields, rejection := server.readSmallJSON(writer, request)
	if rejection != nil {
		server.reject(writer, now, rejection)
		return
	}

	purpose, rejection := textField(fields, "purpose")
	if rejection == nil && purpose != cloudcontract.PurposeLink && purpose != cloudcontract.PurposeRequest {
		rejection = apierr.InvalidRequest("purpose", "debe ser «link» o «request»")
	}
	if rejection != nil {
		server.reject(writer, now, rejection)
		return
	}
	serverID, publicKey, rejection := pairFields(fields)
	if rejection != nil {
		server.reject(writer, now, rejection)
		return
	}
	writer.serverID = serverID
	if allowed, wait := server.challengesByPair.Allow(serverID + "." + publicKey); !allowed {
		server.rateLimited(writer, now, wait)
		return
	}

	ctx := request.Context()
	if purpose == cloudcontract.PurposeRequest {
		// Un desafío «request» solo se le da a un par con una vinculación activa: así una
		// instalación desvinculada se entera desde este paso.
		found, err := state.FindLink(ctx, server.options.Pool, serverID, publicKey)
		if err != nil {
			server.fail(writer, request, now, err)
			return
		}
		if rejection, err := server.refuseIfNotLinked(ctx, found, now); err != nil {
			server.fail(writer, request, now, err)
			return
		} else if rejection != nil {
			server.reject(writer, now, rejection)
			return
		}
	}

	challenge, err := challenges.Create(ctx, server.options.Pool, purpose, serverID, publicKey, now)
	if err != nil {
		server.fail(writer, request, now, err)
		return
	}
	server.writeJSON(writer, http.StatusOK, wire.Challenge{
		ChallengeID: challenge.ID,
		Nonce:       challenge.Nonce,
		ExpiresAt:   cloudcontract.FormatInstant(challenge.ExpiresAt),
		ServerTime:  cloudcontract.FormatInstant(now),
	})
}

// handleLink atiende POST /api/v1/links: vincula una instalación con la sucursal de una clave
// de conexión. La prueba de posesión va en el cuerpo.
func (server *Server) handleLink(writer *responseRecorder, request *http.Request, now time.Time) {
	ip := clientIP(request, server.options.TrustedProxies)
	if allowed, wait := server.linksByIP.Allow(ip); !allowed {
		server.rateLimited(writer, now, wait)
		return
	}
	if blocked, wait := server.linkFailuresByIP.Blocked(ip); blocked {
		server.rateLimited(writer, now, wait)
		return
	}
	fields, rejection := server.readSmallJSON(writer, request)
	if rejection != nil {
		server.reject(writer, now, rejection)
		return
	}

	// 1. Formato de todos los campos.
	linkRequest, rejection := parseLinkRequest(fields)
	if rejection != nil {
		server.reject(writer, now, rejection)
		return
	}
	writer.serverID = linkRequest.ServerID

	// 2 a 7 y la vinculación.
	response, rejection, err := server.linking.Link(request.Context(), *linkRequest, now)
	if err != nil {
		server.fail(writer, request, now, err)
		return
	}
	if rejection != nil {
		// Cada intento rechazado cuenta para el límite de intentos fallidos de la dirección:
		// frena a quien pruebe claves de conexión al azar.
		server.linkFailuresByIP.Penalize(ip)
		server.reject(writer, now, rejection)
		return
	}
	server.writeJSON(writer, http.StatusOK, response)
}

// handleAutoLinkCheck atiende POST /api/v1/links/auto/check (contrato 1.1.0): dice, sin
// vincular, qué pasaría con la conexión automática. Un formato, un desafío o una firma
// inválidos son errores normales; a partir de ahí responde 200 con el resultado. No cuenta
// como intento fallido: el punto de venta la llama cada vez que abre su pantalla (D-126).
func (server *Server) handleAutoLinkCheck(writer *responseRecorder, request *http.Request, now time.Time) {
	ip := clientIP(request, server.options.TrustedProxies)
	if allowed, wait := server.autoChecksByIP.Allow(ip); !allowed {
		server.rateLimited(writer, now, wait)
		return
	}
	fields, rejection := server.readSmallJSON(writer, request)
	if rejection != nil {
		server.reject(writer, now, rejection)
		return
	}
	autoRequest, rejection := parseAutoLinkRequest(fields)
	if rejection != nil {
		server.reject(writer, now, rejection)
		return
	}
	writer.serverID = autoRequest.ServerID

	result, rejection, err := server.linking.AutoCheck(request.Context(), *autoRequest, now)
	if err != nil {
		server.fail(writer, request, now, err)
		return
	}
	if rejection != nil {
		server.reject(writer, now, rejection)
		return
	}
	response := wire.AutoLinkCheckResponse{
		Result:      result.Result,
		Link:        result.Target,
		Cloud:       result.Cloud,
		Replacement: result.Replacement,
		ServerTime:  cloudcontract.FormatInstant(now),
	}
	if result.Rejection != nil {
		detail, _ := server.errorObject(result.Rejection)
		response.Error = &detail
		writer.code = detail.Code
	}
	server.writeJSON(writer, http.StatusOK, response)
}

// handleAutoLink atiende POST /api/v1/links/auto (contrato 1.1.0): vincula sin clave de
// conexión, con la sucursal que tiene registrado el license_id de la licencia. Comparte los
// límites de POST /api/v1/links, y cada rechazo cuenta como intento fallido. Desde la 1.1.1
// acepta «expected_branch_id», que solo esta ruta lee (D-147).
func (server *Server) handleAutoLink(writer *responseRecorder, request *http.Request, now time.Time) {
	ip := clientIP(request, server.options.TrustedProxies)
	if allowed, wait := server.linksByIP.Allow(ip); !allowed {
		server.rateLimited(writer, now, wait)
		return
	}
	if blocked, wait := server.linkFailuresByIP.Blocked(ip); blocked {
		server.rateLimited(writer, now, wait)
		return
	}
	fields, rejection := server.readSmallJSON(writer, request)
	if rejection != nil {
		server.reject(writer, now, rejection)
		return
	}
	autoRequest, rejection := parseAutoLinkRequest(fields)
	if rejection != nil {
		server.reject(writer, now, rejection)
		return
	}
	expectedBranchID, rejection := expectedBranchField(fields)
	if rejection != nil {
		server.reject(writer, now, rejection)
		return
	}
	writer.serverID = autoRequest.ServerID
	autoRequest.ClientIP = ip
	autoRequest.ExpectedBranchID = expectedBranchID

	response, rejection, err := server.linking.AutoLink(request.Context(), *autoRequest, now)
	if err != nil {
		server.fail(writer, request, now, err)
		return
	}
	if rejection != nil {
		server.linkFailuresByIP.Penalize(ip)
		server.reject(writer, now, rejection)
		return
	}
	server.writeJSON(writer, http.StatusOK, response)
}

// readSmallJSON lee el cuerpo de una petición pequeña (todo menos los lotes): exige
// application/json, no admite compresión y limita el tamaño a 64 KiB.
func (server *Server) readSmallJSON(writer *responseRecorder, request *http.Request) (map[string]json.RawMessage, *apierr.Error) {
	if rejection := checkJSONContentType(request); rejection != nil {
		return nil, rejection
	}
	if _, rejection := contentEncoding(request, false); rejection != nil {
		return nil, rejection
	}
	body, rejection := readBody(writer, request, MaxSmallBody)
	if rejection != nil {
		return nil, rejection
	}
	return decodeObject(body)
}

// pairFields lee y valida el par de una instalación: su server_id y su llave pública.
func pairFields(fields map[string]json.RawMessage) (serverID string, publicKey string, rejection *apierr.Error) {
	serverID, rejection = textField(fields, "server_id")
	if rejection != nil {
		return "", "", rejection
	}
	if !cloudcontract.IsUUIDv4(serverID) {
		return "", "", apierr.InvalidRequest("server_id", "debe ser un UUID versión 4 en minúsculas")
	}
	publicKey, rejection = textField(fields, "installation_public_key")
	if rejection != nil {
		return "", "", rejection
	}
	if _, ok := cloudcontract.DecodePublicKey(publicKey); !ok {
		return "", "", apierr.InvalidRequest("installation_public_key", "debe ser una llave pública Ed25519 en base64url sin relleno")
	}
	return serverID, publicKey, nil
}

// parseLinkRequest valida el formato de todos los campos de una petición de vinculación
// (comprobación 1 del contrato).
func parseLinkRequest(fields map[string]json.RawMessage) (*linking.Request, *apierr.Error) {
	linkCode, rejection := textField(fields, "link_code")
	if rejection != nil {
		return nil, rejection
	}
	normalized, ok := cloudcontract.NormalizeLinkCode(linkCode)
	if !ok {
		return nil, apierr.InvalidRequest("link_code", "debe tener la forma CLD-XXXX-XXXX-XXXX")
	}
	auto, rejection := parseAutoLinkRequest(fields)
	if rejection != nil {
		return nil, rejection
	}
	return &linking.Request{
		LinkCode:    normalized,
		ServerID:    auto.ServerID,
		PublicKey:   auto.PublicKey,
		LicenseJWS:  auto.LicenseJWS,
		AppVersion:  auto.AppVersion,
		POSTimeText: auto.POSTimeText,
		POSTime:     auto.POSTime,
		ChallengeID: auto.ChallengeID,
		Proof:       auto.Proof,
	}, nil
}

// parseAutoLinkRequest valida el formato de los campos de una petición de conexión
// automática: los de vincular sin «link_code» (comprobación 1). Vincular con clave la usa
// para todos sus demás campos.
func parseAutoLinkRequest(fields map[string]json.RawMessage) (*linking.AutoRequest, *apierr.Error) {
	serverID, publicKey, rejection := pairFields(fields)
	if rejection != nil {
		return nil, rejection
	}
	licenseJWS, rejection := textField(fields, "license_jws")
	if rejection != nil {
		return nil, rejection
	}
	if !looksLikeJWS(licenseJWS) {
		return nil, apierr.InvalidRequest("license_jws", "debe ser una licencia firmada (tres partes en base64url separadas por puntos)")
	}
	appVersion, rejection := textField(fields, "app_version")
	if rejection != nil {
		return nil, rejection
	}
	if !cloudcontract.ValidAppVersion(appVersion) {
		return nil, apierr.InvalidRequest("app_version", "debe tener de 1 a 100 caracteres, sin caracteres de control")
	}
	posTimeText, rejection := textField(fields, "pos_time")
	if rejection != nil {
		return nil, rejection
	}
	posTime, ok := cloudcontract.ParseInstant(posTimeText)
	if !ok {
		return nil, apierr.InvalidRequest("pos_time", "debe ser un instante en UTC, por ejemplo 2026-12-01T18:00:00.000000Z")
	}
	challengeID, rejection := textField(fields, "challenge_id")
	if rejection != nil {
		return nil, rejection
	}
	if !cloudcontract.IsUUID(challengeID) {
		return nil, apierr.InvalidRequest("challenge_id", "debe ser el UUID de un desafío")
	}
	proof, rejection := textField(fields, "proof")
	if rejection != nil {
		return nil, rejection
	}
	if _, ok := cloudcontract.DecodeSignature(proof); !ok {
		return nil, apierr.InvalidRequest("proof", "debe ser una firma Ed25519 en base64url sin relleno")
	}
	return &linking.AutoRequest{
		ServerID:    serverID,
		PublicKey:   publicKey,
		LicenseJWS:  licenseJWS,
		AppVersion:  appVersion,
		POSTimeText: posTimeText,
		POSTime:     posTime,
		ChallengeID: challengeID,
		Proof:       proof,
	}, nil
}

// expectedBranchField lee «expected_branch_id», el campo opcional de la vinculación
// automática (contrato 1.1.1, comprobación 1). Si no viene, o viene en null, devuelve un texto
// vacío y la vinculación no lo comprueba (D-147). Si viene, debe ser un UUID en minúsculas: con
// cualquier otra cosa, el «invalid_request» de siempre.
func expectedBranchField(fields map[string]json.RawMessage) (string, *apierr.Error) {
	raw, present := fields["expected_branch_id"]
	if !present || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return "", nil
	}
	expected, rejection := textField(fields, "expected_branch_id")
	if rejection != nil {
		return "", rejection
	}
	if !cloudcontract.IsUUID(expected) {
		return "", apierr.InvalidRequest("expected_branch_id", "debe ser el branch_id que dio la consulta: un UUID en minúsculas")
	}
	return expected, nil
}

// looksLikeJWS revisa solo la forma de una licencia: tres partes no vacías de base64url
// separadas por puntos, y un tamaño razonable. Su contenido y su firma los revisa el
// verificador de licencias.
func looksLikeJWS(text string) bool {
	if len(text) == 0 || len(text) > maxLicenseJWS {
		return false
	}
	parts := 1
	partLength := 0
	for index := 0; index < len(text); index++ {
		char := text[index]
		switch {
		case char == '.':
			if partLength == 0 {
				return false
			}
			parts++
			partLength = 0
		case char >= 'A' && char <= 'Z', char >= 'a' && char <= 'z', char >= '0' && char <= '9', char == '-', char == '_':
			partLength++
		default:
			return false
		}
	}
	return parts == 3 && partLength > 0
}

// refuseIfNotLinked decide si un par puede hacer peticiones firmadas. Devuelve nil si tiene
// una vinculación activa; si no, el rechazo:
//
//   - «installation_not_linked» si el par nunca se vinculó;
//   - «installation_unlinked» si su vinculación se cerró, con el motivo y la fecha.
//
// Si el motivo es «replaced» deja la alerta «replaced_installation_active», una por
// vinculación y por día: la computadora anterior sigue encendida e intentando enviar.
func (server *Server) refuseIfNotLinked(ctx context.Context, found *state.FoundLink, now time.Time) (*apierr.Error, error) {
	if found == nil {
		return apierr.New(cloudcontract.CodeInstallationNotLinked), nil
	}
	if found.Active() {
		return nil, nil
	}
	reason := ""
	if found.UnlinkReason != nil {
		reason = *found.UnlinkReason
	}
	if reason == cloudcontract.UnlinkReplaced {
		err := db.InAccount(ctx, server.options.Pool, found.AccountID, func(tx pgx.Tx) error {
			return alerts.Raise(ctx, tx, alerts.Alert{
				AccountID: found.AccountID,
				BranchID:  found.BranchID,
				LinkID:    found.LinkID,
				Type:      alerts.TypeReplacedInstallationActive,
				DedupeKey: fmt.Sprintf("%s:%s:%s", alerts.TypeReplacedInstallationActive, found.LinkID, alerts.Day(now)),
				Detail:    map[string]any{"link_id": found.LinkID},
			}, now)
		})
		if err != nil {
			return nil, err
		}
	}
	rejection := apierr.New(cloudcontract.CodeInstallationUnlinked).
		With("reason", reason).
		With("unlinked_at", state.FormatOptional(found.UnlinkedAt))
	return rejection, nil
}
