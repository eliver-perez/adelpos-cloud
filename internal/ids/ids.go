// Package ids genera los identificadores de la nube.
package ids

import (
	"crypto/rand"
	"encoding/hex"
)

// New devuelve un UUID versión 4 al azar, en minúsculas. Sale del generador seguro del
// sistema: sirve tanto para llaves de tablas como para los desafíos, que no deben poder
// adivinarse.
func New() string {
	var raw [16]byte
	// crypto/rand.Read nunca devuelve error en los sistemas soportados: si el sistema no
	// puede dar azar, termina el programa.
	_, _ = rand.Read(raw[:])
	raw[6] = raw[6]&0x0f | 0x40 // versión 4
	raw[8] = raw[8]&0x3f | 0x80 // variante RFC 4122
	var text [36]byte
	hex.Encode(text[0:8], raw[0:4])
	text[8] = '-'
	hex.Encode(text[9:13], raw[4:6])
	text[13] = '-'
	hex.Encode(text[14:18], raw[6:8])
	text[18] = '-'
	hex.Encode(text[19:23], raw[8:10])
	text[23] = '-'
	hex.Encode(text[24:36], raw[10:16])
	return string(text[:])
}
