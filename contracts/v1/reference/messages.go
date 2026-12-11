package cloudcontract

// Los mensajes que firma una instalación para la nube (contrato, secciones 5, 6 y 7 bis), y
// la firma y verificación Ed25519.

import (
	"crypto/ed25519"
	"strings"
)

// Prefijos de los mensajes firmados. Son distintos de los del contrato de licencias
// («ADELPOS-LIC-V1», «ADELPOS-LICREQ-V1»): una firma hecha para la nube nunca sirve ante el
// servidor de licencias, y al revés.
const (
	// LinkMessagePrefix es el primer renglón de la prueba de posesión al vincular.
	LinkMessagePrefix = "ADELPOS-CLOUD-V1-LINK"
	// RequestMessagePrefix es el primer renglón de toda petición firmada.
	RequestMessagePrefix = "ADELPOS-CLOUD-V1-REQ"
	// AutoLinkCheckMessagePrefix es el primer renglón de la prueba de posesión de la
	// consulta de conexión automática (POST /api/v1/links/auto/check). Desde la versión 1.1.0.
	AutoLinkCheckMessagePrefix = "ADELPOS-CLOUD-V1-AUTOLINK-CHECK"
	// AutoLinkMessagePrefix es el primer renglón de la prueba de posesión de la conexión
	// automática (POST /api/v1/links/auto). Desde la versión 1.1.0.
	AutoLinkMessagePrefix = "ADELPOS-CLOUD-V1-AUTOLINK"
)

// Entornos de la nube. El entorno va dentro de cada mensaje firmado.
const (
	// EnvironmentTest es el entorno de pruebas (cloud.sicrat.com y las pruebas locales).
	EnvironmentTest = "test"
	// EnvironmentProduction es el entorno de producción.
	EnvironmentProduction = "production"
)

// NoContentEncoding es el renglón de «Content-Encoding» cuando la petición no lo lleva.
const NoContentEncoding = "-"

// LinkProof reúne los datos del mensaje que se firma al vincular.
type LinkProof struct {
	// Environment es el entorno de la nube: «test» o «production».
	Environment string
	// Host es el nombre de la nube tal como lo configura el punto de venta, sin esquema ni
	// ruta: «cloud.sicrat.com», o «localhost:8710» en una prueba local.
	Host string
	// ChallengeID y Nonce son los del desafío con propósito «link».
	ChallengeID string
	Nonce       string
	// ServerID e InstallationPublicKey son el par de la instalación.
	ServerID              string
	InstallationPublicKey string
	// LinkCode es la clave de conexión ya normalizada (NormalizeLinkCode).
	LinkCode string
	// LicenseJWS es la licencia tal como viaja en «license_jws».
	LicenseJWS string
	// POSTime es la hora del punto de venta, tal como viaja en «pos_time».
	POSTime string
}

// LinkMessage arma el mensaje exacto que se firma al vincular: diez renglones unidos con
// «\n», sin «\n» al final.
func LinkMessage(proof LinkProof) []byte {
	lines := []string{
		LinkMessagePrefix,
		proof.Environment,
		proof.Host,
		proof.ChallengeID,
		proof.Nonce,
		proof.ServerID,
		proof.InstallationPublicKey,
		LinkCodeHash(proof.LinkCode),
		SHA256Hex([]byte(proof.LicenseJWS)),
		proof.POSTime,
	}
	return []byte(strings.Join(lines, "\n"))
}

// AutoLinkProof reúne los datos del mensaje que se firma en las dos rutas de la conexión
// automática. Son los de LinkProof sin la clave de conexión.
type AutoLinkProof struct {
	// Environment y Host: igual que en LinkProof.
	Environment string
	Host        string
	// ChallengeID y Nonce son los de un desafío con propósito «link».
	ChallengeID string
	Nonce       string
	// ServerID e InstallationPublicKey son el par de la instalación.
	ServerID              string
	InstallationPublicKey string
	// LicenseJWS es la licencia tal como viaja en «license_jws».
	LicenseJWS string
	// POSTime es la hora del punto de venta, tal como viaja en «pos_time».
	POSTime string
}

// AutoLinkCheckMessage arma el mensaje exacto que se firma para consultar la conexión
// automática: nueve renglones unidos con «\n», sin «\n» al final. Su primer renglón es
// distinto del de AutoLinkMessage: una firma hecha para consultar nunca sirve para vincular.
func AutoLinkCheckMessage(proof AutoLinkProof) []byte {
	return autoLinkMessage(AutoLinkCheckMessagePrefix, proof)
}

// AutoLinkMessage arma el mensaje exacto que se firma para vincularse en automático: nueve
// renglones unidos con «\n», sin «\n» al final.
func AutoLinkMessage(proof AutoLinkProof) []byte {
	return autoLinkMessage(AutoLinkMessagePrefix, proof)
}

// autoLinkMessage arma el mensaje de una de las dos rutas de la conexión automática: es el
// de vincular con clave (LinkMessage) sin el renglón de la clave y con su propio prefijo.
func autoLinkMessage(prefix string, proof AutoLinkProof) []byte {
	lines := []string{
		prefix,
		proof.Environment,
		proof.Host,
		proof.ChallengeID,
		proof.Nonce,
		proof.ServerID,
		proof.InstallationPublicKey,
		SHA256Hex([]byte(proof.LicenseJWS)),
		proof.POSTime,
	}
	return []byte(strings.Join(lines, "\n"))
}

// SignedRequest reúne los datos del mensaje que se firma en cada petición de una instalación
// vinculada.
type SignedRequest struct {
	// Environment y Host: igual que en LinkProof.
	Environment string
	Host        string
	// Method es el método HTTP en mayúsculas: «GET», «POST» o «PUT».
	Method string
	// Path es la ruta exacta como se envió, con su consulta si la lleva: «/api/v1/batches».
	Path string
	// ContentEncoding es el valor del encabezado «Content-Encoding» («gzip»), o vacío si la
	// petición no lo lleva.
	ContentEncoding string
	// ChallengeID y Nonce son los del desafío con propósito «request».
	ChallengeID string
	Nonce       string
	// ServerID e InstallationPublicKey son el par de la instalación.
	ServerID              string
	InstallationPublicKey string
	// POSTime es la hora del punto de venta al firmar, tal como viaja en «X-AdelPOS-POS-Time».
	POSTime string
	// Body es el cuerpo tal como viaja: ya comprimido, si se comprime. Vacío si no hay cuerpo.
	Body []byte
}

// RequestMessage arma el mensaje exacto que se firma en una petición: doce renglones unidos
// con «\n», sin «\n» al final. El último renglón es el SHA-256 del cuerpo tal como viaja; sin
// cuerpo, el SHA-256 de cero bytes.
func RequestMessage(request SignedRequest) []byte {
	encoding := request.ContentEncoding
	if encoding == "" {
		encoding = NoContentEncoding
	}
	lines := []string{
		RequestMessagePrefix,
		request.Environment,
		request.Host,
		request.Method,
		request.Path,
		encoding,
		request.ChallengeID,
		request.Nonce,
		request.ServerID,
		request.InstallationPublicKey,
		request.POSTime,
		SHA256Hex(request.Body),
	}
	return []byte(strings.Join(lines, "\n"))
}

// Sign firma un mensaje con la llave privada de la instalación y devuelve la firma en
// base64url. En AD-EL POS la llave no sale de su módulo de licencias: ahí se usa la función
// de firma de ese módulo en lugar de esta.
func Sign(privateKey ed25519.PrivateKey, message []byte) string {
	return EncodeBase64URL(ed25519.Sign(privateKey, message))
}

// VerifySignature dice si signature (base64url) es la firma Ed25519 de message hecha con la
// llave pública publicKey (base64url). Devuelve falso también si alguno de los dos textos
// no es base64url canónico del tamaño correcto.
func VerifySignature(publicKey string, signature string, message []byte) bool {
	key, ok := DecodePublicKey(publicKey)
	if !ok {
		return false
	}
	raw, ok := DecodeSignature(signature)
	if !ok {
		return false
	}
	return ed25519.Verify(key, message, raw)
}
