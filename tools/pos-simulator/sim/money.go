package sim

import (
	"fmt"
	"strconv"
	"strings"
)

// El dinero se calcula siempre en enteros (centavos, o diezmilésimos en el historial del
// sistema anterior) y viaja como texto decimal exacto, igual que en AD-EL POS. Nunca se usan
// números de punto flotante para importes.

// formatScaled escribe un entero como decimal con «scale» decimales: 12345 con 2 → «123.45».
func formatScaled(value int64, scale int) string {
	negative := value < 0
	if negative {
		value = -value
	}
	digits := strconv.FormatInt(value, 10)
	for len(digits) <= scale {
		digits = "0" + digits
	}
	text := digits
	if scale > 0 {
		text = digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
	}
	if negative {
		text = "-" + text
	}
	return text
}

// cents escribe centavos como pesos con dos decimales.
func cents(value int64) string {
	return formatScaled(value, 2)
}

// parseScaled lee un decimal y lo devuelve como entero con «scale» decimales: «123.4» con 2
// → 12340. Falla si el texto trae más decimales que la escala.
func parseScaled(text string, scale int) (int64, error) {
	negative := strings.HasPrefix(text, "-")
	unsigned := strings.TrimPrefix(text, "-")
	whole, fraction, _ := strings.Cut(unsigned, ".")
	if whole == "" || len(fraction) > scale {
		return 0, fmt.Errorf("«%s» no es un decimal con %d decimales como máximo", text, scale)
	}
	for len(fraction) < scale {
		fraction += "0"
	}
	value, err := strconv.ParseInt(whole+fraction, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("«%s» no es un decimal válido", text)
	}
	if negative {
		value = -value
	}
	return value, nil
}

// roundDiv divide redondeando al entero más cercano, con la mitad alejándose de cero: la
// regla de redondeo de AD-EL POS.
func roundDiv(numerator int64, denominator int64) int64 {
	if denominator < 0 {
		numerator, denominator = -numerator, -denominator
	}
	if numerator >= 0 {
		return (numerator + denominator/2) / denominator
	}
	return -((-numerator + denominator/2) / denominator)
}

// splitTax separa un importe con el IVA incluido en base e IVA, con la tasa en por ciento
// (0, 8 o 16): base = redondeo(importe ÷ (1 + tasa)) e IVA = importe − base.
func splitTax(amount int64, rate int64) (base int64, tax int64) {
	base = roundDiv(amount*100, 100+rate)
	return base, amount - base
}

// distribute reparte «total» entre varios pesos en proporción, de forma exacta: primero la
// parte entera de cada uno y después, de uno en uno, lo que sobra a los residuos mayores
// (con desempate por posición). La suma del resultado es siempre «total». Los pesos no
// pueden ser negativos.
func distribute(total int64, weights []int64) []int64 {
	shares := make([]int64, len(weights))
	var sum int64
	for _, weight := range weights {
		sum += weight
	}
	if sum == 0 || len(weights) == 0 {
		if len(shares) > 0 {
			shares[0] = total
		}
		return shares
	}
	remainders := make([]int64, len(weights))
	var assigned int64
	for position, weight := range weights {
		shares[position] = total * weight / sum
		remainders[position] = total * weight % sum
		assigned += shares[position]
	}
	for left := total - assigned; left > 0; left-- {
		best := 0
		for position := range remainders {
			if remainders[position] > remainders[best] {
				best = position
			}
		}
		shares[best]++
		remainders[best] = -1
	}
	return shares
}
