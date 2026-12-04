package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	// Las zonas horarias van dentro del programa: el servidor no necesita tenerlas
	// instaladas para mostrar las horas en la zona de cada sucursal.
	_ "time/tzdata"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/licensing"
	"github.com/eliver-perez/adelpos-cloud/internal/wire"
)

// timeLayout es cómo se muestra una hora a una persona.
const timeLayout = "2006-01-02 15:04:05"

// zone es la zona horaria en la que se muestran las horas de una sucursal.
type zone struct {
	location *time.Location
	// name es el nombre de la zona («America/Mexico_City»), o vacío si se usa UTC porque la
	// sucursal todavía no envía la suya.
	name string
}

// zoneOf devuelve la zona de una sucursal a partir del nombre que envió su punto de venta
// (el de su último «establishment»). Si no hay, o no se reconoce, se usa UTC.
func zoneOf(timezone string) zone {
	if timezone != "" {
		if location, err := time.LoadLocation(timezone); err == nil {
			return zone{location: location, name: timezone}
		}
	}
	return zone{location: time.UTC}
}

// describe dice, en un renglón, en qué zona están las horas que se muestran.
func (current zone) describe() string {
	if current.name == "" {
		return "UTC (la sucursal todavía no envía su zona horaria)"
	}
	return current.name
}

// format muestra un instante en la zona, sin repetir el nombre de la zona.
func (current zone) format(instant time.Time) string {
	return instant.In(current.location).Format(timeLayout)
}

// formatOptional muestra un instante opcional; si falta, muestra «nunca».
func (current zone) formatOptional(instant *time.Time) string {
	if instant == nil {
		return "nunca"
	}
	return current.format(*instant)
}

// formatText muestra un instante que viene como texto del contrato. Si no se puede leer, lo
// deja como está.
func (current zone) formatText(text *string) string {
	if text == nil {
		return "sin fecha"
	}
	instant, ok := cloudcontract.ParseInstant(*text)
	if !ok {
		return *text
	}
	return current.format(instant)
}

// formatUTC muestra un instante en UTC, diciéndolo. Se usa en lo que no es de una sucursal.
func formatUTC(instant time.Time) string {
	return instant.UTC().Format(timeLayout) + " UTC"
}

// statusText traduce el estado de una cuenta o una sucursal.
func statusText(status string) string {
	switch status {
	case "active":
		return "activa"
	case "suspended":
		return "SUSPENDIDA"
	default:
		return status
	}
}

// cloudText explica el estado de la función ADEL POS Cloud de una sucursal.
func cloudText(cloud wire.Cloud) string {
	switch cloud.Reason {
	case licensing.FeatureActive:
		return "activa"
	case licensing.FeatureGrace:
		return "activa, en días de tolerancia"
	case licensing.FeatureLicenseRevoked:
		return "INACTIVA: la licencia está revocada"
	case licensing.FeatureLicenseExpired:
		return "INACTIVA: la licencia venció"
	case licensing.FeatureNotInFeatures:
		return "INACTIVA: la licencia no incluye ADEL POS Cloud"
	case licensing.FeatureWithoutTerms:
		return "INACTIVA: la licencia no trae la condición de ADEL POS Cloud"
	case licensing.FeatureMalformedTerms:
		return "INACTIVA: la condición de ADEL POS Cloud en la licencia está mal formada"
	case licensing.FeatureExpired:
		return "INACTIVA: ADEL POS Cloud venció"
	case "license_missing":
		return "INACTIVA: la nube no tiene una licencia válida de esta instalación"
	}
	if cloud.Active {
		return "activa (" + cloud.Reason + ")"
	}
	return "INACTIVA (" + cloud.Reason + ")"
}

// skewText explica la diferencia de hora entre el punto de venta y la nube.
func skewText(seconds *int64) string {
	if seconds == nil {
		return "sin dato"
	}
	value := *seconds
	if value == 0 {
		return "ninguna"
	}
	direction := "adelantado"
	if value < 0 {
		direction = "atrasado"
		value = -value
	}
	return fmt.Sprintf("el punto de venta va %s %s", direction, durationText(value))
}

// durationText muestra una cantidad de segundos como «2 d 3 h», «5 min» o «12 s».
func durationText(seconds int64) string {
	switch {
	case seconds >= 86400:
		return fmt.Sprintf("%d d %d h", seconds/86400, (seconds%86400)/3600)
	case seconds >= 3600:
		return fmt.Sprintf("%d h %d min", seconds/3600, (seconds%3600)/60)
	case seconds >= 60:
		return fmt.Sprintf("%d min", seconds/60)
	default:
		return fmt.Sprintf("%d s", seconds)
	}
}

// thousands muestra un número con separador de miles: 1950000 → «1,950,000».
func thousands(number int64) string {
	digits := strconv.FormatInt(number, 10)
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "-", digits[1:]
	}
	var grouped strings.Builder
	for position, digit := range digits {
		if position > 0 && (len(digits)-position)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(digit)
	}
	return sign + grouped.String()
}

// historyText explica el avance de la carga inicial de una sucursal.
func historyText(history wire.HistoryStream) string {
	switch {
	case history.Complete:
		return fmt.Sprintf("completa (%s registros)", thousands(history.SentRecords))
	case history.LastSequence == 0:
		return "no ha empezado"
	case history.TotalRecords > 0:
		percent := float64(history.SentRecords) * 100 / float64(history.TotalRecords)
		return fmt.Sprintf("en curso: %s de %s registros (%.1f %%)",
			thousands(history.SentRecords), thousands(history.TotalRecords), percent)
	default:
		return fmt.Sprintf("en curso: %s registros", thousands(history.SentRecords))
	}
}
