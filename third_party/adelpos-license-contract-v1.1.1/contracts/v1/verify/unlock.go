package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
)

// Valor de «typ» en el encabezado de un desbloqueo de hora (contrato, secciones 3 y 9.3).
const unlockType = "adelpos-unlock+jws"

// Cuánto antes de «issued_at» puede ir la hora local del equipo al importar un desbloqueo.
const unlockEarliness = 10 * time.Minute

// Motivos propios del rechazo de un desbloqueo. Los demás son los de la licencia: encabezado,
// llave, firma, contenido, producto, entorno e instalación.
const (
	ErrOtherActivation   = "other_activation"     // no es de la licencia ni de la activación aceptadas
	ErrUnlockReused      = "unlock_reused"        // su «unlock_id» ya se usó en esta instalación
	ErrUnlockNotYetValid = "unlock_not_yet_valid" // la hora local va antes de issued_at − 10 minutos
	ErrUnlockExpired     = "unlock_expired"       // la hora local llegó a expires_at
)

// Campos del contenido de un desbloqueo. Es exacto: ni uno más ni uno menos.
var unlockFields = []string{
	"schema_version", "product_id", "environment", "unlock_id", "license_id", "activation_id",
	"server_id", "installation_public_key", "issued_at", "expires_at",
}

// Unlock es el contenido de un desbloqueo de hora ya verificado (contrato, sección 9.3).
type Unlock struct {
	SchemaVersion         string
	ProductID             string
	Environment           string
	UnlockID              string
	LicenseID             string
	ActivationID          string
	ServerID              string
	InstallationPublicKey string
	IssuedAt              time.Time
	ExpiresAt             time.Time
}

// VerifyUnlock aplica las comprobaciones de la sección 9.3 a un archivo «.unlock».
//
//   - latest es la licencia aceptada más reciente de la instalación, o nil si no tiene ninguna.
//   - usedIDs son los «unlock_id» que la instalación ya aceptó; los guarda de forma persistente.
//   - localClock es la hora local actual del equipo. No es el ahora_efectivo: la última hora
//     confiable es justamente lo que el desbloqueo corrige.
//
// Si lo devuelve, quien llama guarda su «unlock_id» como usado y reemplaza la última hora confiable
// por su «issued_at», aunque sea menor que la guardada (sección 5.6). Un desbloqueo no cambia la
// licencia ni prolonga ninguna función.
func (v Verifier) VerifyUnlock(jws string, latest *License, usedIDs map[string]bool, localClock time.Time) (*Unlock, error) {
	// 1. Encabezado exacto de un desbloqueo, llave de confianza para el entorno y firma.
	key, contentJSON, err := v.openJWS(jws, unlockType)
	if err != nil {
		return nil, err
	}

	// 2. Contenido exacto de la sección 9.3.
	unlock, err := parseUnlock(contentJSON)
	if err != nil {
		return nil, err
	}

	// 3. El entorno del contenido es el de la llave que firmó.
	if unlock.Environment != key.Environment {
		return nil, reject(ErrEnvironment, unlock.Environment)
	}

	// 4. Es para esta computadora: misma identidad y misma llave.
	if unlock.ServerID != v.Installation.ServerID || unlock.InstallationPublicKey != v.Installation.PublicKey {
		return nil, reject(ErrOtherInstallation, "")
	}

	// 5. Es para la licencia aceptada más reciente: la misma licencia y la misma activación.
	if latest == nil || unlock.LicenseID != latest.LicenseID || unlock.ActivationID != latest.ActivationID {
		return nil, reject(ErrOtherActivation, "")
	}

	// 6. Su «unlock_id» nunca se ha usado en esta instalación.
	if usedIDs[unlock.UnlockID] {
		return nil, reject(ErrUnlockReused, unlock.UnlockID)
	}

	// 7. La hora local está entre issued_at − 10 minutos (incluido) y expires_at (excluido, como
	// todos los vencimientos del contrato). Primero se corrige la hora y después se importa.
	if localClock.Before(unlock.IssuedAt.Add(-unlockEarliness)) {
		return nil, reject(ErrUnlockNotYetValid, "")
	}
	if !localClock.Before(unlock.ExpiresAt) {
		return nil, reject(ErrUnlockExpired, "")
	}
	return unlock, nil
}

// TrustedTimeAfterUnlock es la última hora confiable después de aceptar un desbloqueo: su
// «issued_at», aunque sea menor que la que había. Es la única excepción a «el más reciente».
func TrustedTimeAfterUnlock(unlock *Unlock) time.Time {
	return unlock.IssuedAt
}

// parseUnlock comprueba el contenido exacto de un desbloqueo: los diez campos, con su tipo y su
// formato, y ninguno más.
func parseUnlock(contentJSON []byte) (*Unlock, error) {
	var fields map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(contentJSON))
	if err := decoder.Decode(&fields); err != nil || fields == nil {
		return nil, reject(ErrInvalidContent, "el contenido no es un objeto JSON")
	}
	reader := contentReader{fields: fields}
	unlock := &Unlock{}

	// Una versión que no empieza con «1.» es incompatible, como en una licencia. Dentro de la 1,
	// el desbloqueo existe desde la 1.1 y su contenido es exacto.
	unlock.SchemaVersion = reader.text("schema_version")
	if reader.err == nil && !strings.HasPrefix(unlock.SchemaVersion, "1.") {
		return nil, reject(ErrIncompatibleSchema, unlock.SchemaVersion)
	}
	if unlock.SchemaVersion != "1.1" {
		reader.fail("schema_version")
	}
	unlock.ProductID = reader.text("product_id")
	if reader.err == nil && unlock.ProductID != productID {
		return nil, reject(ErrOtherProduct, unlock.ProductID)
	}

	unlock.Environment = reader.oneOf("environment", "test", "production")
	unlock.UnlockID = reader.matching("unlock_id", uuidPattern)
	unlock.LicenseID = reader.matching("license_id", uuidPattern)
	unlock.ActivationID = reader.matching("activation_id", uuidPattern)
	unlock.ServerID = reader.matching("server_id", uuidV4Pattern)
	unlock.InstallationPublicKey = reader.publicKey("installation_public_key")
	unlock.IssuedAt = reader.instant("issued_at")
	unlock.ExpiresAt = reader.instant("expires_at")
	if reader.err != nil {
		return nil, reader.err
	}
	// Con los diez campos presentes, cualquier otro sobra.
	if len(fields) != len(unlockFields) {
		return nil, reject(ErrInvalidContent, "el desbloqueo trae campos que no son del contrato")
	}
	return unlock, nil
}
