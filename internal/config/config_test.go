package config

import (
	"crypto/ed25519"
	"strings"
	"testing"
	"time"

	"github.com/eliver-perez/adelpos-cloud/internal/licensing"
)

// environment arma una función getenv a partir de un mapa.
func environment(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// TestLoadDefaults comprueba los valores por omisión con la configuración mínima.
func TestLoadDefaults(t *testing.T) {
	config, err := Load(environment(map[string]string{
		"ADELCLOUD_ENVIRONMENT": "test",
		"ADELCLOUD_PUBLIC_HOST": "Cloud.Sicrat.com",
	}))
	if err != nil {
		t.Fatalf("Load falló: %v", err)
	}
	if config.PublicHost != "cloud.sicrat.com" {
		t.Errorf("el host público no quedó en minúsculas: %q", config.PublicHost)
	}
	if config.Listen != "127.0.0.1:8710" {
		t.Errorf("Listen por omisión inesperado: %q", config.Listen)
	}
	if config.LinkCodeTTL != 24*time.Hour || config.ClockWarning != 24*time.Hour ||
		config.RelinkMinInterval != 0 || config.RawBatchRetention != 30*24*time.Hour {
		t.Errorf("valores por omisión inesperados: %+v", config)
	}
	if config.PanelListen != "127.0.0.1:8711" || config.PanelTimezone.String() != "America/Monterrey" ||
		config.PanelStaleAfter != 24*time.Hour || config.ReplacementApprovalTTL != 7*24*time.Hour {
		t.Errorf("valores por omisión del panel inesperados: %s %s %s %s",
			config.PanelListen, config.PanelTimezone, config.PanelStaleAfter, config.ReplacementApprovalTTL)
	}
	if config.ClockWarningSeconds() != 86400 {
		t.Errorf("umbral de hora inesperado: %d", config.ClockWarningSeconds())
	}
	if err := config.RequireAPI(); err == nil {
		t.Errorf("RequireAPI debía fallar sin conexión ni llaves")
	}
	if err := config.RequireOwner(); err == nil {
		t.Errorf("RequireOwner debía fallar sin conexión de dueño")
	}
}

// TestLoadRejectsBadValues comprueba que una configuración mala no arranca.
func TestLoadRejectsBadValues(t *testing.T) {
	base := map[string]string{
		"ADELCLOUD_ENVIRONMENT": "test",
		"ADELCLOUD_PUBLIC_HOST": "cloud.sicrat.com",
	}
	cases := []struct {
		name, variable, value, expected string
	}{
		{"entorno desconocido", "ADELCLOUD_ENVIRONMENT", "staging", "ADELCLOUD_ENVIRONMENT"},
		{"host con esquema", "ADELCLOUD_PUBLIC_HOST", "https://cloud.sicrat.com", "ADELCLOUD_PUBLIC_HOST"},
		{"host con ruta", "ADELCLOUD_PUBLIC_HOST", "cloud.sicrat.com/api", "ADELCLOUD_PUBLIC_HOST"},
		{"host vacío", "ADELCLOUD_PUBLIC_HOST", "", "ADELCLOUD_PUBLIC_HOST"},
		{"escucha en todas las interfaces", "ADELCLOUD_LISTEN", "0.0.0.0:8710", "propia máquina"},
		{"escucha sin puerto", "ADELCLOUD_LISTEN", "127.0.0.1", "ADELCLOUD_LISTEN"},
		{"proxy inválido", "ADELCLOUD_TRUSTED_PROXIES", "127.0.0.1, nginx", "ADELCLOUD_TRUSTED_PROXIES"},
		{"horas negativas", "ADELCLOUD_LINK_CODE_TTL_HOURS", "-1", "ADELCLOUD_LINK_CODE_TTL_HOURS"},
		{"horas con texto", "ADELCLOUD_CLOCK_WARNING_HOURS", "un día", "ADELCLOUD_CLOCK_WARNING_HOURS"},
		{"retención en cero", "ADELCLOUD_RAW_BATCH_RETENTION_DAYS", "0", "ADELCLOUD_RAW_BATCH_RETENTION_DAYS"},
		{"panel en todas las interfaces", "ADELCLOUD_PANEL_LISTEN", "0.0.0.0:8711", "ADELCLOUD_PANEL_LISTEN"},
		{"panel en la dirección de la API", "ADELCLOUD_PANEL_LISTEN", "127.0.0.1:8710", "distinta de ADELCLOUD_LISTEN"},
		{"zona desconocida", "ADELCLOUD_PANEL_TIMEZONE", "America/Atlantida", "ADELCLOUD_PANEL_TIMEZONE"},
		{"zona local", "ADELCLOUD_PANEL_TIMEZONE", "Local", "ADELCLOUD_PANEL_TIMEZONE"},
		{"sin contacto en cero", "ADELCLOUD_PANEL_STALE_HOURS", "0", "ADELCLOUD_PANEL_STALE_HOURS"},
		{"aprobación de un año", "ADELCLOUD_REPLACEMENT_APPROVAL_DAYS", "365", "ADELCLOUD_REPLACEMENT_APPROVAL_DAYS"},
	}
	for _, testCase := range cases {
		values := map[string]string{}
		for name, value := range base {
			values[name] = value
		}
		values[testCase.variable] = testCase.value
		_, err := Load(environment(values))
		if err == nil {
			t.Errorf("%s: se esperaba un error", testCase.name)
			continue
		}
		if !strings.Contains(err.Error(), testCase.expected) {
			t.Errorf("%s: el error no menciona %q: %v", testCase.name, testCase.expected, err)
		}
	}
}

// TestTrustedProxies comprueba que se aceptan direcciones sueltas y rangos.
func TestTrustedProxies(t *testing.T) {
	config, err := Load(environment(map[string]string{
		"ADELCLOUD_ENVIRONMENT":     "test",
		"ADELCLOUD_PUBLIC_HOST":     "localhost:8710",
		"ADELCLOUD_TRUSTED_PROXIES": "127.0.0.1, 10.0.0.0/8 ,::1",
	}))
	if err != nil {
		t.Fatalf("Load falló: %v", err)
	}
	got := []string{}
	for _, prefix := range config.TrustedProxies {
		got = append(got, prefix.String())
	}
	expected := "127.0.0.1/32 10.0.0.0/8 ::1/128"
	if strings.Join(got, " ") != expected {
		t.Errorf("proxies = %v; se esperaba %s", got, expected)
	}
}

// TestIsLocalHost comprueba qué nombres cuentan como «la propia máquina».
func TestIsLocalHost(t *testing.T) {
	cases := map[string]bool{
		"localhost":             true,
		"localhost:8710":        true,
		"127.0.0.1":             true,
		"127.0.0.1:8710":        true,
		"cloud.sicrat.com":      false,
		"cloud.sicrat.com:443":  false,
		"localhost.sicrat.com":  false,
		"notlocalhost":          false,
		"127.0.0.1.example.com": false,
	}
	for host, expected := range cases {
		if got := IsLocalHost(host); got != expected {
			t.Errorf("IsLocalHost(%q) = %v; se esperaba %v", host, got, expected)
		}
	}
}

// fixtureExport arma una exportación con una llave de los archivos de prueba.
func fixtureExport(environmentName string, keyName string) *licensing.KeyExport {
	public := ed25519.NewKeyFromSeed(licensing.FixtureSeed(keyName)).Public().(ed25519.PublicKey)
	return &licensing.KeyExport{
		Environment: environmentName,
		Keys:        map[string]ed25519.PublicKey{keyName: public},
	}
}

// realExport arma una exportación con una llave que no es de los archivos de prueba.
func realExport(environmentName string) *licensing.KeyExport {
	seed := make([]byte, ed25519.SeedSize)
	copy(seed, "una llave cualquiera de pruebas!")
	public := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	return &licensing.KeyExport{
		Environment: environmentName,
		Keys:        map[string]ed25519.PublicKey{"adelpos-test-2026-01": public},
	}
}

// TestCheckKeys comprueba las tres reglas de arranque sobre las llaves de licencias.
func TestCheckKeys(t *testing.T) {
	cases := []struct {
		name        string
		environment string
		host        string
		export      *licensing.KeyExport
		refused     string
	}{
		{"nube local con llaves de prueba", "test", "localhost:8710", fixtureExport("test", "adelpos-test-fixture-a"), ""},
		{"nube local por IP con llaves de prueba", "test", "127.0.0.1:8710", fixtureExport("test", "adelpos-test-fixture-b"), ""},
		{"nube pública con llaves reales", "test", "cloud.sicrat.com", realExport("test"), ""},
		{"producción con llaves reales", "production", "cloud.sicrat.com", realExport("production"), ""},
		{"archivo de otro entorno", "test", "cloud.sicrat.com", realExport("production"), "entorno"},
		{"archivo de pruebas en producción", "production", "cloud.sicrat.com", realExport("test"), "entorno"},
		{"nube pública con llaves de prueba", "test", "cloud.sicrat.com", fixtureExport("test", "adelpos-test-fixture-a"), "nube local"},
		{"producción con una llave de prueba", "production", "localhost", fixtureExport("production", "adelpos-prod-fixture-a"), "production"},
	}
	for _, testCase := range cases {
		config := &Config{Environment: testCase.environment, PublicHost: testCase.host}
		err := config.CheckKeys(testCase.export)
		if testCase.refused == "" {
			if err != nil {
				t.Errorf("%s: no debía negarse: %v", testCase.name, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: debía negarse a iniciar", testCase.name)
			continue
		}
		if !strings.Contains(err.Error(), testCase.refused) {
			t.Errorf("%s: el error no menciona %q: %v", testCase.name, testCase.refused, err)
		}
	}
}
