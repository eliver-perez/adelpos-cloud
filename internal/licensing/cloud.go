package licensing

// Este archivo es lo único propio de ADEL POS Cloud en el paquete. Los archivos license.go,
// features.go y state.go son copia del verificador de referencia del contrato de licencias
// v1.1.1 (ver ORIGEN.md) y no se modifican: aquí solo hay funciones que los envuelven, con
// nombres exportados y los datos que maneja la nube. Ninguna regla se decide en este archivo.

import (
	"crypto/ed25519"
	"errors"
	"time"
)

// CloudFeature es la clave de la función «ADEL POS Cloud» en «features» y «feature_terms»
// (contrato de licencias, sección 4.1).
const CloudFeature = "cloud"

// AcceptedRevision es la revisión más alta que la nube ya guardó para una licencia: su
// «license_id», su número de revisión y el SHA-256 del JWS completo. Es el mismo tipo que
// usa el verificador de referencia.
type AcceptedRevision = Accepted

// VerifyForCloud verifica una licencia entregada por una instalación, con las llaves
// del entorno de esta nube y la revisión más alta guardada para su license_id.
//
// Aplica las comprobaciones 1 a 4 de la sección 10 del contrato de licencias, con las
// precisiones de la sección 10.1:
//
//   - keys son las llaves públicas del entorno env, por «kid». La nube de pruebas confía
//     solo en llaves «test» y la de producción solo en llaves «production»;
//   - installation es el par de la instalación (vinculada o que se está vinculando);
//   - accepted es la revisión guardada para ese «license_id», o nil si no hay ninguna.
//     Si es de otra licencia no se toma en cuenta.
//
// Si la licencia se rechaza, el error es un *VerifyError y ReasonOf da su código.
func VerifyForCloud(jws string, env string, keys map[string]ed25519.PublicKey,
	installation Installation, accepted *AcceptedRevision) (*License, error) {
	// El verificador de referencia guarda el entorno junto a cada llave. Aquí todas las
	// llaves son del entorno de la nube: así una llave de otro entorno nunca queda cargada.
	trusted := make(map[string]TrustedKey, len(keys))
	for kid, publicKey := range keys {
		trusted[kid] = TrustedKey{Environment: env, PublicKey: publicKey}
	}
	verifier := Verifier{Environment: env, Keys: trusted, Installation: installation}
	return verifier.Verify(jws, accepted)
}

// CloudStatus evalúa la función «cloud» con la hora del servidor de la nube.
//
// Es la regla de «función activa» de la sección 4.1 del contrato de licencias. now debe ser
// la hora del servidor de la nube: nunca la de la instalación ni el «issued_at» de la
// licencia (sección 10.1).
func CloudStatus(license *License, now time.Time) FeatureResult {
	return EvaluateFeature(license, CloudFeature, now)
}

// CloudTerms devuelve hasta cuándo dura la función «cloud» según su condición firmada:
// until es su «until», y graceEndsAt es until + grace_days × 86 400 s. Los dos son
// instantes exclusivos. ok es falso si la licencia no trae una condición bien formada
// para «cloud»; entonces no hay fechas que mostrar.
//
// Es solo informativo, para el objeto «cloud» de las respuestas. La decisión la toma
// CloudStatus.
func CloudTerms(license *License) (until time.Time, graceEndsAt time.Time, ok bool) {
	term, found := license.FeatureTerms[CloudFeature]
	if !found || !term.WellFormed {
		return time.Time{}, time.Time{}, false
	}
	limit := term.Until.Add(time.Duration(term.GraceDays) * 24 * time.Hour)
	return term.Until, limit, true
}

// ReasonOf convierte el error de una verificación en el código estable del contrato de
// licencias («invalid_signature», «other_installation», «stale_revision»…). Sin error
// devuelve «accepted». Un error que no venga del verificador devuelve «error».
func ReasonOf(err error) string {
	if err == nil {
		return "accepted"
	}
	var rejected *VerifyError
	if errors.As(err, &rejected) {
		return rejected.Code
	}
	return "error"
}

// AcceptedOf arma, a partir de una licencia ya verificada, la revisión que la nube guarda
// para comparar las siguientes.
func AcceptedOf(license *License) *AcceptedRevision {
	return &AcceptedRevision{
		LicenseID: license.LicenseID,
		Revision:  license.LicenseRevision,
		SHA256:    license.SHA256,
	}
}
