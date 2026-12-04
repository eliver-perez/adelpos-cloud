// Package decimal compara importes en texto como números exactos, sin pasar por float64.
//
// La nube lo usa en los cortes de control: el punto de venta manda la suma de una columna
// como texto («490.5») y la nube la compara con su propia suma, que PostgreSQL devuelve
// también como texto («490.50»). Los dos son el mismo número aunque no sean el mismo texto.
package decimal

import (
	"math/big"
)

// Parse lee un decimal simple: un signo «-» opcional, dígitos y, de forma opcional, un punto
// seguido de más dígitos. No admite exponentes, espacios, signo «+» ni fracciones. Devuelve
// falso si el texto no tiene esa forma.
func Parse(text string) (*big.Rat, bool) {
	if !wellFormed(text) {
		return nil, false
	}
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, false
	}
	return value, true
}

// Equal dice si dos decimales en texto son el mismo número. Si alguno no es un decimal
// simple devuelve falso en ok.
func Equal(left string, right string) (equal bool, ok bool) {
	first, firstOK := Parse(left)
	second, secondOK := Parse(right)
	if !firstOK || !secondOK {
		return false, false
	}
	return first.Cmp(second) == 0, true
}

// wellFormed revisa la forma del texto antes de dárselo a math/big, que acepta más
// notaciones de las que admite el contrato (fracciones «1/3», exponentes «1e3»).
func wellFormed(text string) bool {
	if len(text) == 0 || len(text) > 200 {
		return false
	}
	index := 0
	if text[0] == '-' {
		index = 1
	}
	digitsBefore := 0
	for index < len(text) && text[index] >= '0' && text[index] <= '9' {
		index++
		digitsBefore++
	}
	if digitsBefore == 0 {
		return false
	}
	if index == len(text) {
		return true
	}
	if text[index] != '.' {
		return false
	}
	index++
	digitsAfter := 0
	for index < len(text) && text[index] >= '0' && text[index] <= '9' {
		index++
		digitsAfter++
	}
	return digitsAfter > 0 && index == len(text)
}
