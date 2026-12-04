package cloudcontract

// Texto decimal exacto (contrato, sección 2.3). Los importes y las cantidades viajan como
// texto para que ningún programa los convierta a punto flotante.

import "strings"

// ValidDecimal dice si text es un decimal exacto válido para una columna numeric(precision,
// scale).
//
// Forma: un «-» opcional, la parte entera sin ceros a la izquierda (salvo el propio «0») y,
// de forma opcional, un punto con 1 a scale decimales. Sin exponente, sin «+», sin espacios
// y sin separadores de miles. La parte entera admite como máximo precision − scale dígitos;
// con precision 0 no se limita.
func ValidDecimal(text string, precision int, scale int) bool {
	digits := text
	if strings.HasPrefix(digits, "-") {
		digits = digits[1:]
	}
	whole, fraction, hasPoint := strings.Cut(digits, ".")
	if whole == "" || !onlyDigits(whole) {
		return false
	}
	if len(whole) > 1 && whole[0] == '0' {
		return false
	}
	if precision > 0 && len(whole) > precision-scale {
		return false
	}
	if hasPoint {
		if fraction == "" || len(fraction) > scale || !onlyDigits(fraction) {
			return false
		}
	}
	return true
}

// NormalizeDecimal lleva un decimal válido a su forma canónica para una columna de scale
// decimales: completa los decimales con ceros y escribe el cero sin signo. Así «12.5» y
// «12.50» dan el mismo texto, «12.50». El texto debe haber pasado ValidDecimal.
func NormalizeDecimal(text string, scale int) string {
	negative := strings.HasPrefix(text, "-")
	digits := strings.TrimPrefix(text, "-")
	whole, fraction, _ := strings.Cut(digits, ".")
	if len(fraction) < scale {
		fraction += strings.Repeat("0", scale-len(fraction))
	}
	// «-0» y «-0.00» son cero: el signo se quita.
	if negative && strings.Trim(whole+fraction, "0") == "" {
		negative = false
	}
	result := whole
	if scale > 0 {
		result += "." + fraction
	}
	if negative {
		result = "-" + result
	}
	return result
}

// onlyDigits dice si un texto no vacío tiene solo dígitos del 0 al 9.
func onlyDigits(text string) bool {
	if text == "" {
		return false
	}
	for position := 0; position < len(text); position++ {
		if text[position] < '0' || text[position] > '9' {
			return false
		}
	}
	return true
}
