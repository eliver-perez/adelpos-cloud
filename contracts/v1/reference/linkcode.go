package cloudcontract

// La clave de conexión (contrato, sección 5): el texto que el dueño captura en el punto de
// venta para vincular una sucursal.

import (
	"errors"
	"io"
	"strings"
)

// LinkCodePrefix es el prefijo fijo de toda clave de conexión.
const LinkCodePrefix = "CLD"

// linkCodeAlphabet es el alfabeto base32 de Crockford: los dígitos y las letras mayúsculas
// sin I, L, O ni U. Cada carácter aporta 5 bits.
const linkCodeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// linkCodeLength es el número de caracteres de azar de la clave: 12 × 5 = 60 bits.
const linkCodeLength = 12

// NormalizeLinkCode lleva una clave de conexión, tal como la escribió una persona, a su forma
// normalizada: «CLD» seguido de 12 caracteres, sin guiones (15 caracteres en total). La
// forma normalizada es la que se firma y la que la nube compara.
//
// Pasos, en este orden:
//
//  1. Las letras a–z pasan a mayúsculas.
//  2. Se quitan los espacios, los tabuladores, los saltos de línea y los guiones.
//  3. El texto debe empezar con «CLD» y tener 15 caracteres.
//  4. En los 12 caracteres que siguen al prefijo, «O» se cambia por «0», e «I» y «L» por
//     «1». El prefijo no se transforma.
//  5. Esos 12 caracteres deben pertenecer al alfabeto de Crockford.
//
// El segundo valor es falso si la clave no es válida.
func NormalizeLinkCode(input string) (string, bool) {
	var cleaned strings.Builder
	for position := 0; position < len(input); position++ {
		char := input[position]
		switch {
		case char == ' ' || char == '\t' || char == '\n' || char == '\r' || char == '-':
			continue
		case char >= 'a' && char <= 'z':
			cleaned.WriteByte(char - 'a' + 'A')
		default:
			cleaned.WriteByte(char)
		}
	}
	text := cleaned.String()
	if len(text) != len(LinkCodePrefix)+linkCodeLength || !strings.HasPrefix(text, LinkCodePrefix) {
		return "", false
	}
	body := []byte(text[len(LinkCodePrefix):])
	for position, char := range body {
		switch char {
		case 'O':
			char = '0'
		case 'I', 'L':
			char = '1'
		}
		if strings.IndexByte(linkCodeAlphabet, char) < 0 {
			return "", false
		}
		body[position] = char
	}
	return LinkCodePrefix + string(body), true
}

// FormatLinkCode escribe una clave normalizada como se le muestra a una persona:
// «CLD-XXXX-XXXX-XXXX». Si la clave no está normalizada la devuelve sin cambios.
func FormatLinkCode(normalized string) string {
	if len(normalized) != len(LinkCodePrefix)+linkCodeLength {
		return normalized
	}
	body := normalized[len(LinkCodePrefix):]
	return LinkCodePrefix + "-" + body[0:4] + "-" + body[4:8] + "-" + body[8:12]
}

// LinkCodeHash devuelve el SHA-256, en hexadecimal, de una clave normalizada. Es lo que va
// en el mensaje de vinculación y lo único que la nube guarda de la clave.
func LinkCodeHash(normalized string) string {
	return SHA256Hex([]byte(normalized))
}

// NewLinkCode genera una clave de conexión con 60 bits tomados de random (en la nube,
// crypto/rand.Reader) y la devuelve normalizada. El punto de venta no genera claves: esta
// función está aquí para la nube, el simulador y las pruebas.
func NewLinkCode(random io.Reader) (string, error) {
	if random == nil {
		return "", errors.New("falta la fuente de azar")
	}
	// Se piden 8 bytes (64 bits) y se usan los 60 más altos, 5 por carácter.
	var buffer [8]byte
	if _, err := io.ReadFull(random, buffer[:]); err != nil {
		return "", err
	}
	var bits uint64
	for _, value := range buffer {
		bits = bits<<8 | uint64(value)
	}
	body := make([]byte, linkCodeLength)
	for position := 0; position < linkCodeLength; position++ {
		shift := uint(64 - 5*(position+1))
		body[position] = linkCodeAlphabet[(bits>>shift)&0x1f]
	}
	return LinkCodePrefix + string(body), nil
}
