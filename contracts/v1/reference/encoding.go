package cloudcontract

// Codificaciones y formatos básicos del contrato (sección 2): base64url canónico, hashes en
// hexadecimal, UUID e instantes.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"
)

// EncodeBase64URL codifica en base64url sin relleno, la única forma que admite el contrato.
func EncodeBase64URL(raw []byte) string {
	return base64.RawURLEncoding.EncodeToString(raw)
}

// DecodeBase64URL decodifica un texto en base64url sin relleno y exige que sea canónico: al
// volver a codificar los bytes debe salir exactamente el mismo texto. El segundo valor es
// falso si el texto no es base64url, trae relleno («=») o no es canónico.
//
// La comprobación de «canónico» evita que dos textos distintos representen los mismos bytes
// (los bits sobrantes del último carácter deben ser cero).
func DecodeBase64URL(text string) ([]byte, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return nil, false
	}
	if base64.RawURLEncoding.EncodeToString(raw) != text {
		return nil, false
	}
	return raw, true
}

// DecodePublicKey decodifica una llave pública Ed25519 («installation_public_key»): base64url
// canónico de exactamente 32 bytes.
func DecodePublicKey(text string) (ed25519.PublicKey, bool) {
	raw, ok := DecodeBase64URL(text)
	if !ok || len(raw) != ed25519.PublicKeySize {
		return nil, false
	}
	return ed25519.PublicKey(raw), true
}

// DecodeSignature decodifica una firma Ed25519: base64url canónico de exactamente 64 bytes.
func DecodeSignature(text string) ([]byte, bool) {
	raw, ok := DecodeBase64URL(text)
	if !ok || len(raw) != ed25519.SignatureSize {
		return nil, false
	}
	return raw, true
}

// NonceSize es el tamaño en bytes del «nonce» de un desafío.
const NonceSize = 32

// ValidNonce dice si un texto es un «nonce» válido: base64url canónico de 32 bytes.
func ValidNonce(text string) bool {
	raw, ok := DecodeBase64URL(text)
	return ok && len(raw) == NonceSize
}

// SHA256Hex devuelve el SHA-256 de los datos en hexadecimal en minúsculas, como lo pide el
// contrato para todos los hashes.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// IsUUID dice si un texto es un UUID en minúsculas con guiones (8-4-4-4-12), de cualquier
// versión. Así viajan todas las columnas «uuid» y los identificadores del contrato.
func IsUUID(text string) bool {
	if len(text) != 36 {
		return false
	}
	for position := 0; position < len(text); position++ {
		char := text[position]
		switch position {
		case 8, 13, 18, 23:
			if char != '-' {
				return false
			}
		default:
			if !isLowerHex(char) {
				return false
			}
		}
	}
	return true
}

// IsUUIDv4 dice si un texto es un UUID versión 4 en minúsculas. Es el formato de «server_id»
// en el contrato de licencias (sección 2).
func IsUUIDv4(text string) bool {
	if !IsUUID(text) {
		return false
	}
	variant := text[19]
	return text[14] == '4' && (variant == '8' || variant == '9' || variant == 'a' || variant == 'b')
}

// isLowerHex dice si un byte es un dígito hexadecimal en minúsculas.
func isLowerHex(char byte) bool {
	return (char >= '0' && char <= '9') || (char >= 'a' && char <= 'f')
}

// instantLayout es el formato con el que la nube escribe sus instantes: UTC, con seis
// decimales fijos (microsegundos, la precisión de PostgreSQL).
const instantLayout = "2006-01-02T15:04:05.000000Z"

// FormatInstant escribe un instante como lo hace la nube en sus respuestas: RFC 3339 en UTC,
// terminado en «Z», con seis decimales.
func FormatInstant(instant time.Time) string {
	return instant.UTC().Format(instantLayout)
}

// ParseInstant lee un instante del contrato: RFC 3339, en UTC, terminado en «Z» mayúscula,
// con «T» mayúscula y de 0 a 9 decimales en los segundos. Rechaza cualquier otro
// desplazamiento («-06:00», «+00:00»), las fechas que no existen y los segundos 60.
func ParseInstant(text string) (time.Time, bool) {
	// Forma: AAAA-MM-DDThh:mm:ss[.d{1,9}]Z
	if len(text) < 20 || len(text) > 30 || text[len(text)-1] != 'Z' {
		return time.Time{}, false
	}
	for position := 0; position < 19; position++ {
		char := text[position]
		switch position {
		case 4, 7:
			if char != '-' {
				return time.Time{}, false
			}
		case 10:
			if char != 'T' {
				return time.Time{}, false
			}
		case 13, 16:
			if char != ':' {
				return time.Time{}, false
			}
		default:
			if char < '0' || char > '9' {
				return time.Time{}, false
			}
		}
	}
	fraction := text[19 : len(text)-1]
	if fraction != "" {
		if fraction[0] != '.' || len(fraction) < 2 {
			return time.Time{}, false
		}
		for _, char := range fraction[1:] {
			if char < '0' || char > '9' {
				return time.Time{}, false
			}
		}
	}
	// time.Parse comprueba que la fecha y la hora existan (mes 13, 30 de febrero, hora 25).
	instant, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}, false
	}
	return instant.UTC(), true
}

// ValidDate dice si un texto es una fecha «AAAA-MM-DD» que existe (columnas «date»).
func ValidDate(text string) bool {
	if len(text) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", text)
	return err == nil
}

// ValidTimeOfDay dice si un texto es una hora «hh:mm:ss» de 00:00:00 a 23:59:59 (columnas
// «time»).
func ValidTimeOfDay(text string) bool {
	if len(text) != 8 {
		return false
	}
	_, err := time.Parse("15:04:05", text)
	return err == nil
}
