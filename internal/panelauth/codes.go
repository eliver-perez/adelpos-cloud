package panelauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

// Los códigos de respaldo (D-122): diez códigos de un solo uso, de 10 caracteres de Crockford
// (50 bits), que se muestran una sola vez escritos «XXXXX-XXXXX».
const (
	// BackupCodeCount es cuántos códigos se generan cada vez.
	BackupCodeCount = 10
	// backupCodeLength es el número de caracteres de cada código, sin el guion.
	backupCodeLength = 10
	// crockford es el alfabeto: dígitos y mayúsculas sin I, L, O ni U.
	crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
)

// NewBackupCodes genera los diez códigos, ya escritos «XXXXX-XXXXX».
func NewBackupCodes() ([]string, error) {
	codes := make([]string, BackupCodeCount)
	for index := range codes {
		random := make([]byte, backupCodeLength)
		if _, err := rand.Read(random); err != nil {
			return nil, fmt.Errorf("no se pudieron generar los códigos de respaldo: %w", err)
		}
		var builder strings.Builder
		for position, value := range random {
			if position == backupCodeLength/2 {
				builder.WriteByte('-')
			}
			// 256 es múltiplo de 32: tomar el resto no inclina la distribución.
			builder.WriteByte(crockford[int(value)%len(crockford)])
		}
		codes[index] = builder.String()
	}
	return codes, nil
}

// NormalizeBackupCode lleva un código escrito por una persona a su forma guardada: diez
// caracteres en mayúsculas, sin guiones ni espacios, con O→0 e I y L→1. Devuelve falso si no
// tiene la forma de un código de respaldo.
func NormalizeBackupCode(code string) (string, bool) {
	var builder strings.Builder
	for _, character := range strings.ToUpper(code) {
		switch {
		case character == '-' || character == ' ':
			continue
		case character == 'O':
			character = '0'
		case character == 'I' || character == 'L':
			character = '1'
		}
		if !strings.ContainsRune(crockford, character) {
			return "", false
		}
		builder.WriteRune(character)
	}
	if builder.Len() != backupCodeLength {
		return "", false
	}
	return builder.String(), true
}

// LooksLikeBackupCode dice si un texto tiene la forma de un código de respaldo y no la de un
// código de seis dígitos.
func LooksLikeBackupCode(code string) bool {
	_, ok := NormalizeBackupCode(code)
	return ok
}

// tokenBytes es el tamaño de los tokens de sesión, de dispositivo y contra CSRF: 256 bits.
const tokenBytes = 32

// NewToken genera un token al azar en base64url sin relleno (43 caracteres).
func NewToken() (string, error) {
	random := make([]byte, tokenBytes)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("no se pudo generar el token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(random), nil
}

// TokenHash es el SHA-256 en hexadecimal de un token: lo único que guarda la base (D-123).
// Basta un hash rápido porque el token tiene 256 bits de azar.
func TokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ValidToken dice si un texto tiene la forma de un token (43 caracteres de base64url). Así una
// cookie con basura no llega a la base.
func ValidToken(token string) bool {
	if len(token) != 43 {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil && len(decoded) == tokenBytes
}
