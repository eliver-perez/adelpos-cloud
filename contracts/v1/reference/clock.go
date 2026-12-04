package cloudcontract

// La hora del punto de venta (contrato, sección 14). La nube la compara con la suya y solo
// avisa: nunca rechaza una petición por la hora.

import "time"

// DefaultClockWarningSeconds es el umbral por omisión del aviso de «fecha incorrecta»: 24
// horas. La nube lo puede configurar.
const DefaultClockWarningSeconds = 86400

// ClockSkew calcula la diferencia entre la hora del punto de venta y la de la nube.
//
// skewSeconds es la hora del punto de venta menos la de la nube, en segundos enteros; la
// fracción se descarta (se trunca hacia cero). Es positivo si el reloj del punto de venta
// va adelantado. warning es verdadero solo si el valor absoluto de skewSeconds es mayor que
// el umbral: con exactamente el umbral todavía no hay aviso.
func ClockSkew(posTime time.Time, serverTime time.Time, thresholdSeconds int64) (skewSeconds int64, warning bool) {
	skewSeconds = int64(posTime.Sub(serverTime) / time.Second)
	absolute := skewSeconds
	if absolute < 0 {
		absolute = -absolute
	}
	return skewSeconds, absolute > thresholdSeconds
}
