// Package devlicense arma y firma licencias de desarrollo de AD-EL POS, con la forma del
// contrato de licencias v1.1.
//
// Las firma con la llave «adelpos-test-fixture-a» de los archivos de prueba de ese contrato,
// cuya semilla es PÚBLICA: cualquiera puede firmar con ella. Por eso estas licencias sirven
// solo contra una nube local (localhost), que es la única que acepta confiar en esa llave
// (ver config.CheckKeys). Una nube publicada las rechaza con «unknown_kid».
//
// Lo usan las pruebas del servicio y el simulador de punto de venta (subcomando
// «licencia-dev»). El servidor de licencias real no interviene.
package devlicense

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/licensing"
)

// KeyID es el «kid» de la llave pública de prueba con la que se firman estas licencias.
const KeyID = "adelpos-test-fixture-a"

// Options son los datos de una licencia de desarrollo. Es siempre una suscripción mensual
// del entorno «test».
type Options struct {
	// LicenseID y ActivationID identifican la licencia y su activación (UUID).
	LicenseID    string
	ActivationID string
	// ServerID y PublicKey son el par de la instalación dueña de la licencia.
	ServerID  string
	PublicKey string
	// LicenseeName es el nombre del cliente.
	LicenseeName string
	// Revision es el número de revisión, desde 1.
	Revision int64
	// IssuedAt es la fecha de emisión; el periodo empieza en esa misma fecha.
	IssuedAt time.Time
	// ExpiresAt es el vencimiento de la suscripción.
	ExpiresAt time.Time
	// Cloud indica si la licencia trae la función «cloud».
	Cloud bool
	// CloudUntil y CloudGraceDays son la condición de la función «cloud»: hasta cuándo dura
	// y cuántos días de tolerancia tiene (0 a 30).
	CloudUntil     time.Time
	CloudGraceDays int
	// Revoked arma una revisión de cierre: la licencia queda revocada, con RevokedReason
	// («transferred», «deactivated» o «revoked»).
	Revoked       bool
	RevokedReason string
}

// PublicKey devuelve la llave pública con la que se verifican estas licencias.
func PublicKey() ed25519.PublicKey {
	return ed25519.NewKeyFromSeed(licensing.FixtureSeed(KeyID)).Public().(ed25519.PublicKey)
}

// Keys devuelve las llaves de confianza de una nube local que acepta licencias de
// desarrollo: solo la llave pública de prueba.
func Keys() map[string]ed25519.PublicKey {
	return map[string]ed25519.PublicKey{KeyID: PublicKey()}
}

// KeyExportJSON devuelve el archivo de llaves públicas que una nube local carga para
// confiar en estas licencias, con el formato de exportación del servidor de licencias.
func KeyExportJSON() []byte {
	export := map[string]any{
		"environment": "test",
		"keys": []map[string]string{
			{
				"kid":         KeyID,
				"environment": "test",
				"public_key":  base64.RawURLEncoding.EncodeToString(PublicKey()),
			},
		},
	}
	encoded, _ := json.MarshalIndent(export, "", "  ")
	return append(encoded, '\n')
}

// Sign arma el contenido de la licencia y devuelve su JWS Compact firmado.
func Sign(options Options) (string, error) {
	if options.LicenseID == "" || options.ActivationID == "" || options.ServerID == "" || options.PublicKey == "" {
		return "", errors.New("faltan datos de la licencia de desarrollo: licencia, activación o instalación")
	}
	if options.Revision < 1 {
		return "", errors.New("la revisión de la licencia empieza en 1")
	}
	if options.LicenseeName == "" {
		options.LicenseeName = "Restaurante de desarrollo"
	}

	status, reason := "active", any(nil)
	if options.Revoked {
		status = "revoked"
		reason = options.RevokedReason
	}
	features := map[string]bool{}
	terms := map[string]any{}
	if options.Cloud {
		features[licensing.CloudFeature] = true
		terms[licensing.CloudFeature] = map[string]any{
			"source":     "plan",
			"until":      cloudcontract.FormatInstant(options.CloudUntil),
			"grace_days": options.CloudGraceDays,
		}
	}
	content := map[string]any{
		"schema_version":          "1.1",
		"product_id":              "adel_pos",
		"environment":             "test",
		"license_id":              options.LicenseID,
		"activation_id":           options.ActivationID,
		"server_id":               options.ServerID,
		"installation_public_key": options.PublicKey,
		"licensee_name":           options.LicenseeName,
		"license_type":            "subscription",
		"billing_period":          "monthly",
		"license_status":          status,
		"status_reason":           reason,
		"license_revision":        options.Revision,
		"issued_at":               cloudcontract.FormatInstant(options.IssuedAt),
		"period_starts_at":        cloudcontract.FormatInstant(options.IssuedAt),
		"expires_at":              cloudcontract.FormatInstant(options.ExpiresAt),
		"grace_days":              5,
		"updates_until":           cloudcontract.FormatInstant(options.ExpiresAt),
		"plan":                    map[string]any{"plan_id": "elemental", "name": "Plan elemental", "custom": false},
		"limits":                  map[string]any{"cash_registers": 3, "order_takers": 3, "kitchen_displays": 3},
		"features":                features,
		"feature_terms":           terms,
	}
	contentJSON, err := json.Marshal(content)
	if err != nil {
		return "", err
	}

	// El encabezado es exacto: los tres campos del contrato de licencias, en este orden.
	header := `{"alg":"EdDSA","kid":"` + KeyID + `","typ":"adelpos-lic+jws"}`
	signingInput := base64.RawURLEncoding.EncodeToString([]byte(header)) + "." +
		base64.RawURLEncoding.EncodeToString(contentJSON)
	privateKey := ed25519.NewKeyFromSeed(licensing.FixtureSeed(KeyID))
	signature := ed25519.Sign(privateKey, []byte(signingInput))
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
