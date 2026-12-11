package panelauth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Parámetros del segundo factor (RFC 6238, D-122). Son los que entienden todas las
// aplicaciones de autenticación.
const (
	// TOTPDigits es el número de dígitos de cada código.
	TOTPDigits = 6
	// TOTPPeriod es la duración de cada paso.
	TOTPPeriod = 30 * time.Second
	// TOTPSkew es cuántos pasos antes y después se aceptan, por si el reloj del teléfono no
	// está exacto.
	TOTPSkew = 1
	// totpSecretBytes es el tamaño del secreto: 160 bits, lo que recomienda el RFC 4226.
	totpSecretBytes = 20
	// TOTPIssuer es el nombre con el que aparece en la aplicación de autenticación.
	TOTPIssuer = "ADEL POS Cloud"
)

// base32NoPadding es la codificación del secreto: base32 sin «=», en mayúsculas, como la
// esperan las aplicaciones de autenticación.
var base32NoPadding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTPSecret genera un secreto nuevo, en base32.
func NewTOTPSecret() (string, error) {
	secret := make([]byte, totpSecretBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", fmt.Errorf("no se pudo generar el secreto del segundo factor: %w", err)
	}
	return base32NoPadding.EncodeToString(secret), nil
}

// TOTPStep es el número de paso de 30 s de un instante (segundos desde 1970 entre 30).
func TOTPStep(instant time.Time) int64 {
	return instant.Unix() / int64(TOTPPeriod/time.Second)
}

// TOTPCode calcula el código de un paso (RFC 4226, sección 5.3: HMAC-SHA1 y truncado
// dinámico), con sus seis dígitos.
func TOTPCode(secret string, step int64) (string, error) {
	key, err := base32NoPadding.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", fmt.Errorf("el secreto del segundo factor no es base32 válido: %w", err)
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1_000_000), nil
}

// NormalizeTOTP quita los espacios de un código escrito por una persona («123 456»). Devuelve
// falso si no son exactamente seis dígitos.
func NormalizeTOTP(code string) (string, bool) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(cleaned) != TOTPDigits {
		return "", false
	}
	for _, digit := range cleaned {
		if digit < '0' || digit > '9' {
			return "", false
		}
	}
	return cleaned, true
}

// VerifyTOTP comprueba un código contra el secreto en el instante «now», con un paso de
// tolerancia antes y después. Solo acepta pasos mayores que lastStep: un código ya usado no
// sirve otra vez, ni tampoco uno anterior (D-122). Devuelve el paso aceptado, que hay que
// guardar como el nuevo último paso.
func VerifyTOTP(secret string, code string, now time.Time, lastStep int64) (int64, bool) {
	normalized, ok := NormalizeTOTP(code)
	if !ok {
		return 0, false
	}
	current := TOTPStep(now)
	for step := current - TOTPSkew; step <= current+TOTPSkew; step++ {
		if step <= lastStep {
			continue
		}
		expected, err := TOTPCode(secret, step)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(expected), []byte(normalized)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// TOTPURI arma la dirección «otpauth://» que se muestra como código QR para dar de alta el
// segundo factor en la aplicación de autenticación.
func TOTPURI(secret string, account string) string {
	label := url.PathEscape(TOTPIssuer) + ":" + url.PathEscape(account)
	query := url.Values{}
	query.Set("secret", secret)
	query.Set("issuer", TOTPIssuer)
	query.Set("algorithm", "SHA1")
	query.Set("digits", fmt.Sprint(TOTPDigits))
	query.Set("period", fmt.Sprint(int(TOTPPeriod/time.Second)))
	return "otpauth://totp/" + label + "?" + query.Encode()
}
