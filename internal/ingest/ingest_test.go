package ingest

import (
	"testing"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/wire"
)

// TestTimezoneOf comprueba la lectura de la zona horaria de un «establishment»: solo se
// acepta una zona que el sistema conozca.
func TestTimezoneOf(t *testing.T) {
	accepted := map[string]string{
		`{"name":"X","timezone":"America/Mexico_City"}`:   "America/Mexico_City",
		`{"timezone":"America/Tijuana","currency":"MXN"}`: "America/Tijuana",
		`{"timezone":"UTC"}`:                              "UTC",
	}
	for data, want := range accepted {
		got := timezoneOf([]byte(data))
		if got == nil || *got != want {
			t.Errorf("%s: zona %v, esperada %s", data, got, want)
		}
	}
	rejected := []string{
		`{}`, `{"timezone":""}`, `{"timezone":"Marte/Olympus"}`, `{"timezone":"../../etc/passwd"}`,
		`{"timezone":5}`, `no es json`, ``,
	}
	for _, data := range rejected {
		if got := timezoneOf([]byte(data)); got != nil {
			t.Errorf("%q: no debía dar una zona y dio %q", data, *got)
		}
	}
}

// TestCloudInactive comprueba el rechazo «cloud_inactive»: lleva el motivo y las fechas de
// la licencia, para que el punto de venta le explique al usuario qué pasa.
func TestCloudInactive(t *testing.T) {
	revision := int64(2)
	until := "2026-12-16T06:30:00.000000Z"
	grace := "2026-12-21T06:30:00.000000Z"
	rejection := cloudInactive(wire.Cloud{
		Reason: "license_revoked", LicenseID: "10000000-0000-4000-8000-000000000101",
		LicenseRevision: &revision, Until: &until, GraceEndsAt: &grace,
	})
	if rejection.Code != cloudcontract.CodeCloudInactive {
		t.Fatalf("código %q", rejection.Code)
	}
	details := rejection.Details
	if details["reason"] != "license_revoked" || details["license_id"] != "10000000-0000-4000-8000-000000000101" {
		t.Errorf("detalles inesperados: %v", details)
	}
	if got, _ := details["license_revision"].(*int64); got == nil || *got != 2 {
		t.Errorf("revisión inesperada: %v", details["license_revision"])
	}
	if got, _ := details["until"].(*string); got == nil || *got != until {
		t.Errorf("vigencia inesperada: %v", details["until"])
	}

	// Sin licencia guardada, las fechas y la revisión viajan como null, pero las claves están.
	rejection = cloudInactive(wire.Cloud{Reason: "license_missing", LicenseID: "x"})
	for _, key := range []string{"reason", "license_id", "license_revision", "until", "grace_ends_at"} {
		if _, present := rejection.Details[key]; !present {
			t.Errorf("falta el detalle %q", key)
		}
	}
}
