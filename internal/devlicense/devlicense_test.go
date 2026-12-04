package devlicense

import (
	"testing"
	"time"

	"github.com/eliver-perez/adelpos-cloud/internal/licensing"
)

// installation es un par de instalación cualquiera para las pruebas.
var installation = licensing.Installation{
	ServerID:  "22222222-2222-4222-8222-222222222222",
	PublicKey: "QBDclj1ZjqhgQl7bGqAcZppsXkiD6Da4oeGCVepMWYw",
}

// options devuelve una licencia de desarrollo con la función «cloud» activa.
func options() Options {
	issued := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return Options{
		LicenseID:      "10000000-0000-4000-8000-000000000901",
		ActivationID:   "30000000-0000-4000-8000-000000000901",
		ServerID:       installation.ServerID,
		PublicKey:      installation.PublicKey,
		Revision:       1,
		IssuedAt:       issued,
		ExpiresAt:      issued.AddDate(0, 1, 0),
		Cloud:          true,
		CloudUntil:     issued.AddDate(0, 1, 0),
		CloudGraceDays: 5,
	}
}

// TestSignedLicenseIsAccepted comprueba que el verificador del contrato de licencias acepta
// una licencia de desarrollo y que la función «cloud» queda activa.
func TestSignedLicenseIsAccepted(t *testing.T) {
	jws, err := Sign(options())
	if err != nil {
		t.Fatal(err)
	}
	license, err := licensing.VerifyForCloud(jws, "test", Keys(), installation, nil)
	if err != nil {
		t.Fatalf("la licencia de desarrollo se rechazó: %v", err)
	}
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	if status := licensing.CloudStatus(license, now); !status.Active {
		t.Errorf("la función cloud debía estar activa: %s", status.Reason)
	}
	afterGrace := time.Date(2027, 1, 7, 0, 0, 0, 0, time.UTC)
	if status := licensing.CloudStatus(license, afterGrace); status.Active {
		t.Error("la función cloud debía estar inactiva después de la tolerancia")
	}
}

// TestVariants comprueba las licencias sin la función «cloud» y las revocadas.
func TestVariants(t *testing.T) {
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

	withoutCloud := options()
	withoutCloud.Cloud = false
	jws, err := Sign(withoutCloud)
	if err != nil {
		t.Fatal(err)
	}
	license, err := licensing.VerifyForCloud(jws, "test", Keys(), installation, nil)
	if err != nil {
		t.Fatalf("la licencia sin cloud se rechazó: %v", err)
	}
	if status := licensing.CloudStatus(license, now); status.Active || status.Reason != licensing.FeatureNotInFeatures {
		t.Errorf("sin la función: activa=%t motivo=%s", status.Active, status.Reason)
	}

	revoked := options()
	revoked.Revision = 2
	revoked.Revoked = true
	revoked.RevokedReason = "transferred"
	jws, err = Sign(revoked)
	if err != nil {
		t.Fatal(err)
	}
	license, err = licensing.VerifyForCloud(jws, "test", Keys(), installation, nil)
	if err != nil {
		t.Fatalf("la revisión de cierre se rechazó: %v", err)
	}
	if status := licensing.CloudStatus(license, now); status.Active || status.Reason != licensing.FeatureLicenseRevoked {
		t.Errorf("revocada: activa=%t motivo=%s", status.Active, status.Reason)
	}
}

// TestOtherInstallationIsRejected comprueba que la licencia solo sirve para su instalación.
func TestOtherInstallationIsRejected(t *testing.T) {
	jws, err := Sign(options())
	if err != nil {
		t.Fatal(err)
	}
	other := licensing.Installation{
		ServerID:  "66666666-6666-4666-8666-666666666666",
		PublicKey: "88DSX21qf4AdkKhRCjebQQ1lLOgE9Zq0onmMuJWf8d8",
	}
	_, err = licensing.VerifyForCloud(jws, "test", Keys(), other, nil)
	if licensing.ReasonOf(err) != licensing.ErrOtherInstallation {
		t.Errorf("motivo %q, esperado %q", licensing.ReasonOf(err), licensing.ErrOtherInstallation)
	}
}

// TestMissingDataIsRefused comprueba que no se firma una licencia sin sus datos básicos.
func TestMissingDataIsRefused(t *testing.T) {
	incomplete := options()
	incomplete.ServerID = ""
	if _, err := Sign(incomplete); err == nil {
		t.Error("debía negarse a firmar sin server_id")
	}
	withoutRevision := options()
	withoutRevision.Revision = 0
	if _, err := Sign(withoutRevision); err == nil {
		t.Error("debía negarse a firmar con revisión 0")
	}
}

// TestKeyExport comprueba que el archivo de llaves de una nube local se puede cargar.
func TestKeyExport(t *testing.T) {
	export, err := licensing.ParseKeyExport(KeyExportJSON())
	if err != nil {
		t.Fatal(err)
	}
	if export.Environment != "test" || len(export.Keys) != 1 {
		t.Errorf("exportación inesperada: %+v", export)
	}
	if !export.Keys[KeyID].Equal(PublicKey()) {
		t.Error("la llave exportada no es la llave pública de prueba")
	}
}
