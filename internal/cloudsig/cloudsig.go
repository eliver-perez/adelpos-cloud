// Package cloudsig lee y verifica los encabezados de una petición firmada (contrato, sección
// «Peticiones firmadas»). Los mensajes que se firman los arma el paquete de referencia del
// contrato: aquí no se repite ninguna regla de formato.
package cloudsig

import (
	"net/http"
	"time"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/apierr"
)

// Headers son los encabezados de firma de una petición, ya validados.
type Headers struct {
	// ServerID y PublicKey son el par que identifica a la instalación.
	ServerID  string
	PublicKey string
	// ChallengeID es el desafío que la instalación pidió para esta petición.
	ChallengeID string
	// POSTimeText es la hora del punto de venta tal como viajó: así entra en el mensaje firmado.
	POSTimeText string
	// POSTime es esa misma hora, ya leída.
	POSTime time.Time
	// Signature es la firma Ed25519 en base64url.
	Signature string
}

// ParseHeaders lee los cinco encabezados de firma y valida su formato. Si falta alguno o está
// mal formado devuelve «invalid_request» con el nombre del encabezado.
func ParseHeaders(header http.Header) (*Headers, *apierr.Error) {
	headers := &Headers{
		ServerID:    header.Get(cloudcontract.HeaderServerID),
		PublicKey:   header.Get(cloudcontract.HeaderPublicKey),
		ChallengeID: header.Get(cloudcontract.HeaderChallengeID),
		POSTimeText: header.Get(cloudcontract.HeaderPOSTime),
		Signature:   header.Get(cloudcontract.HeaderSignature),
	}
	if !cloudcontract.IsUUIDv4(headers.ServerID) {
		return nil, apierr.InvalidRequest(cloudcontract.HeaderServerID, "debe ser un UUID versión 4 en minúsculas")
	}
	if _, ok := cloudcontract.DecodePublicKey(headers.PublicKey); !ok {
		return nil, apierr.InvalidRequest(cloudcontract.HeaderPublicKey, "debe ser una llave pública Ed25519 en base64url sin relleno")
	}
	if !cloudcontract.IsUUID(headers.ChallengeID) {
		return nil, apierr.InvalidRequest(cloudcontract.HeaderChallengeID, "debe ser el UUID de un desafío")
	}
	posTime, ok := cloudcontract.ParseInstant(headers.POSTimeText)
	if !ok {
		return nil, apierr.InvalidRequest(cloudcontract.HeaderPOSTime, "debe ser un instante en UTC, por ejemplo 2026-12-01T18:00:00.000000Z")
	}
	headers.POSTime = posTime
	if _, ok := cloudcontract.DecodeSignature(headers.Signature); !ok {
		return nil, apierr.InvalidRequest(cloudcontract.HeaderSignature, "debe ser una firma Ed25519 en base64url sin relleno")
	}
	return headers, nil
}

// Verify comprueba la firma de la petición.
//
// environment y host son los de esta nube; method, path y contentEncoding, los de la
// petición tal como llegó; nonce es el del desafío ya gastado, y body, el cuerpo tal como
// viajó (comprimido, si venía comprimido).
func (headers *Headers) Verify(environment string, host string, method string, path string,
	contentEncoding string, nonce string, body []byte) bool {
	message := cloudcontract.RequestMessage(cloudcontract.SignedRequest{
		Environment:           environment,
		Host:                  host,
		Method:                method,
		Path:                  path,
		ContentEncoding:       contentEncoding,
		ChallengeID:           headers.ChallengeID,
		Nonce:                 nonce,
		ServerID:              headers.ServerID,
		InstallationPublicKey: headers.PublicKey,
		POSTime:               headers.POSTimeText,
		Body:                  body,
	})
	return cloudcontract.VerifySignature(headers.PublicKey, headers.Signature, message)
}

// RateKey es la llave del par para los límites de peticiones.
func (headers *Headers) RateKey() string {
	return headers.ServerID + "." + headers.PublicKey
}
