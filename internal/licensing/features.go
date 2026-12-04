package licensing

import (
	"encoding/json"
	"time"
)

// Resultado de evaluar una función (contrato, sección 4.1). El texto es estable: los archivos de
// prueba lo usan como resultado esperado. Solo «active» y «grace» son una función activa.
const (
	FeatureActive         = "active"          // activa, antes de su «until»
	FeatureGrace          = "grace"           // activa, dentro de su propia tolerancia
	FeatureLicenseRevoked = "license_revoked" // inactiva: la licencia no está activa (condición 1)
	FeatureLicenseExpired = "license_expired" // inactiva: la licencia está vencida (condición 2)
	FeatureNotInFeatures  = "not_in_features" // inactiva: la clave no está en «features» (condición 3)
	FeatureWithoutTerms   = "without_terms"   // inactiva: la clave no está en «feature_terms» (condición 3)
	FeatureMalformedTerms = "malformed_terms" // inactiva: su condición está mal formada (condición 3)
	FeatureExpired        = "expired"         // inactiva: llegó a «until» + su tolerancia (condición 4)
)

// FeatureTerm es la condición de una función, tal como llegó en «feature_terms».
type FeatureTerm struct {
	// WellFormed es falso si falta o sobra un campo, si alguno tiene otro tipo, si «source» está
	// vacío, si «until» no tiene el formato de la sección 3 o si «grace_days» no está entre 0 y 30.
	WellFormed bool
	Source     string    // informativo: «plan», «addon» u otro texto no vacío
	Until      time.Time // instante exclusivo
	GraceDays  int64     // tolerancia propia de la función, en días de 86 400 s
}

// FeatureResult dice si una función está activa y qué condición lo decidió.
type FeatureResult struct {
	Active bool
	Reason string
}

// featureTerms lee «feature_terms». Debe ser un objeto: si falta, es null o es una lista, la
// licencia se rechaza por contenido inválido. Lo que haya adentro nunca la rechaza: cada
// condición se guarda con su clave, bien formada o no.
func (r *contentReader) featureTerms(field string) map[string]FeatureTerm {
	inner, ok := r.object(field)
	if !ok {
		return nil
	}
	terms := make(map[string]FeatureTerm, len(inner.fields))
	for key, value := range inner.fields {
		terms[key] = parseFeatureTerm(value)
	}
	return terms
}

// parseFeatureTerm revisa una condición (sección 4.1): está bien formada solo con exactamente
// «source» (texto no vacío), «until» (instante válido según la sección 3) y «grace_days» (entero
// de 0 a 30). «source» puede ser cualquier texto no vacío, porque es informativo: un valor que
// este cliente no conoce no apaga la función. Si algo no cumple, la condición queda mal formada,
// sin error: la licencia se acepta y solo esa función queda inactiva.
func parseFeatureTerm(value json.RawMessage) FeatureTerm {
	var fields map[string]json.RawMessage
	if isNull(value) || json.Unmarshal(value, &fields) != nil || fields == nil {
		return FeatureTerm{}
	}
	reader := contentReader{fields: fields}
	term := FeatureTerm{
		Source:    reader.text("source"),
		Until:     reader.instant("until"),
		GraceDays: reader.integer("grace_days", 0, 30),
	}
	// Los tres campos son obligatorios: si están los tres y no hay más, no sobra ninguno.
	term.WellFormed = reader.err == nil && len(fields) == 3 && term.Source != ""
	return term
}

// EvaluateFeature aplica la regla de «función activa» de la sección 4.1 a una licencia ya
// verificada. now es el instante de la evaluación: en AD-EL POS, el ahora_efectivo de la sección
// 5.6; en ADEL POS Cloud, la hora de su propio servidor.
//
// No sabe qué funciones existen. Quien la usa pregunta solo por las que conoce (en V1.1, «cloud»)
// e ignora las demás claves, sin habilitarlas para nada.
func EvaluateFeature(license *License, name string, now time.Time) FeatureResult {
	// 1. La licencia es válida (quien llama ya la verificó) y su estado es «active».
	if license.LicenseStatus != "active" {
		return FeatureResult{Reason: FeatureLicenseRevoked}
	}
	// 2. Su estado temporal es vigente o tolerancia en ese mismo instante.
	if TemporalState(license, now, nil) == StateExpired {
		return FeatureResult{Reason: FeatureLicenseExpired}
	}
	// 3. La clave está en «features» con true y en «feature_terms» con una condición bien formada.
	if !license.Features[name] {
		return FeatureResult{Reason: FeatureNotInFeatures}
	}
	term, found := license.FeatureTerms[name]
	if !found {
		return FeatureResult{Reason: FeatureWithoutTerms}
	}
	if !term.WellFormed {
		return FeatureResult{Reason: FeatureMalformedTerms}
	}
	// 4. ahora < until + grace_days × 86 400 s.
	limit := term.Until.Add(time.Duration(term.GraceDays) * 24 * time.Hour)
	if !now.Before(limit) {
		return FeatureResult{Reason: FeatureExpired}
	}
	if now.Before(term.Until) {
		return FeatureResult{Active: true, Reason: FeatureActive}
	}
	return FeatureResult{Active: true, Reason: FeatureGrace}
}
