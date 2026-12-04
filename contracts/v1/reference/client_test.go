package cloudcontract

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestHealthURL comprueba que la dirección de salud sale de la dirección base de la API: la
// ruta de salud está fuera de «/api/v1» (contrato, sección 6.4).
func TestHealthURL(t *testing.T) {
	valid := []struct {
		base string
		want string
	}{
		{"https://cloud.sicrat.com/api/v1", "https://cloud.sicrat.com/api/health"},
		{"https://cloud.sicrat.com/api/v1/", "https://cloud.sicrat.com/api/health"},
		{"http://localhost:8710/api/v1", "http://localhost:8710/api/health"},
		{"https://ejemplo.test/nube/api/v1", "https://ejemplo.test/nube/api/health"},
	}
	for _, item := range valid {
		got, err := HealthURL(item.base)
		if err != nil || got != item.want {
			t.Errorf("HealthURL(%q) = %q, %v; se esperaba %q", item.base, got, err, item.want)
		}
	}
	invalid := []string{
		"",
		"cloud.sicrat.com/api/v1",
		"ftp://cloud.sicrat.com/api/v1",
		"https://cloud.sicrat.com",
		"https://cloud.sicrat.com/api/v2",
		"https:///api/v1",
	}
	for _, base := range invalid {
		if got, err := HealthURL(base); err == nil {
			t.Errorf("HealthURL(%q) = %q; se esperaba un error", base, got)
		}
	}
}

// TestClientHealth comprueba la consulta de entorno que el punto de venta hace antes de
// vincularse (contrato, sección 3.2): va sin firma, a la ruta de salud, y con su respuesta se
// sabe si la nube es del entorno de la instalación.
func TestClientHealth(t *testing.T) {
	var requests []*http.Request
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests = append(requests, request)
		if request.URL.Path != "/api/health" {
			http.NotFound(writer, request)
			return
		}
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		// El campo que el punto de venta no conoce se ignora (contrato, sección 2.1).
		_, _ = writer.Write([]byte(`{"status":"ok","environment":"test","nuevo":1}`))
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL + "/api/v1", Environment: EnvironmentTest}
	health, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("Health: %v", err)
	}
	if health.Status != "ok" || health.Environment != EnvironmentTest {
		t.Errorf("Health = %+v; se esperaba status ok y entorno test", health)
	}
	if len(requests) != 1 {
		t.Fatalf("se esperaba 1 petición y hubo %d", len(requests))
	}
	request := requests[0]
	if request.Method != http.MethodGet || request.URL.Path != "/api/health" {
		t.Errorf("la consulta fue %s %s; se esperaba GET /api/health", request.Method, request.URL.Path)
	}
	// La consulta de salud no lleva firma ni desafío.
	for _, header := range []string{HeaderServerID, HeaderPublicKey, HeaderChallengeID, HeaderPOSTime, HeaderSignature} {
		if request.Header.Get(header) != "" {
			t.Errorf("la consulta de salud no debe llevar el encabezado %s", header)
		}
	}

	if !client.EnvironmentMatches(health) {
		t.Error("una nube «test» es del entorno de una instalación «test»")
	}
	other := &Client{BaseURL: server.URL + "/api/v1", Environment: EnvironmentProduction}
	if other.EnvironmentMatches(health) {
		t.Error("una nube «test» no es del entorno de una instalación «production»")
	}
	if client.EnvironmentMatches(nil) || client.EnvironmentMatches(&HealthResponse{Status: "ok"}) {
		t.Error("sin respuesta, o sin entorno en la respuesta, el entorno no coincide")
	}
}

// TestClientHealthErrors comprueba qué devuelve la consulta de salud cuando la dirección está
// mal o la nube no contesta con la forma del contrato.
func TestClientHealthErrors(t *testing.T) {
	bad := &Client{BaseURL: "https://cloud.sicrat.com", Environment: EnvironmentTest}
	if _, err := bad.Health(context.Background()); err == nil || !strings.Contains(err.Error(), "/api/v1") {
		t.Errorf("con una dirección base sin /api/v1 se esperaba un error que lo diga, y fue: %v", err)
	}

	// Un servidor web que responde otra cosa (por ejemplo, un proxy con la API caída).
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/html")
		writer.WriteHeader(http.StatusBadGateway)
		_, _ = writer.Write([]byte("<html>502 Bad Gateway</html>"))
	}))
	defer server.Close()
	client := &Client{BaseURL: server.URL + "/api/v1", Environment: EnvironmentTest}
	_, err := client.Health(context.Background())
	apiError, ok := err.(*APIError)
	if !ok {
		t.Fatalf("se esperaba un *APIError y fue: %v", err)
	}
	if apiError.Status != http.StatusBadGateway || apiError.Code != "http_502" || !apiError.Retryable {
		t.Errorf("error = %+v; se esperaba el estado 502, el código http_502 y que se pueda reintentar", apiError)
	}
}
