package httpapi

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/clock"
)

// gzipOf comprime un texto.
func gzipOf(t *testing.T, plain []byte) []byte {
	t.Helper()
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	if _, err := writer.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.Bytes()
}

// TestGunzipStopsAtTheLimit comprueba la protección contra bombas de descompresión: un
// cuerpo pequeño que se expande más allá del límite se rechaza sin descomprimirlo entero.
func TestGunzipStopsAtTheLimit(t *testing.T) {
	plain := []byte(`{"hola":"mundo"}`)
	result, rejection := gunzip(gzipOf(t, plain), 1024)
	if rejection != nil || !bytes.Equal(result, plain) {
		t.Fatalf("un gzip normal debía descomprimirse: %v", rejection)
	}

	// Justo en el límite pasa; un byte más, no.
	exact := bytes.Repeat([]byte("a"), 1024)
	if _, rejection := gunzip(gzipOf(t, exact), 1024); rejection != nil {
		t.Errorf("un cuerpo del tamaño exacto del límite debía pasar: %v", rejection)
	}
	if _, rejection := gunzip(gzipOf(t, append(exact, 'a')), 1024); rejection == nil || rejection.Code != cloudcontract.CodePayloadTooLarge {
		t.Errorf("un byte más allá del límite debía rechazarse con payload_too_large: %v", rejection)
	}

	// Una bomba: 64 MiB de ceros caben en menos de 1 MiB comprimidos, así que pasa el
	// límite del cuerpo tal como viaja (4 MiB) y solo la detiene el límite al descomprimir.
	bomb := gzipOf(t, make([]byte, 64<<20))
	if len(bomb) > 1<<20 {
		t.Fatalf("la bomba de prueba debía ser pequeña y mide %d bytes", len(bomb))
	}
	_, rejection = gunzip(bomb, MaxDecompressedBatch)
	if rejection == nil || rejection.Code != cloudcontract.CodePayloadTooLarge {
		t.Fatalf("la bomba debía rechazarse con payload_too_large: %v", rejection)
	}
	if rejection.Details["decompressed"] != true || rejection.Details["limit_bytes"] != int64(MaxDecompressedBatch) {
		t.Errorf("detalles inesperados: %v", rejection.Details)
	}

	// Algo que no es gzip, o un gzip cortado.
	if _, rejection := gunzip([]byte("no soy gzip"), 1024); rejection == nil || rejection.Code != cloudcontract.CodeInvalidRequest {
		t.Errorf("un cuerpo que no es gzip debía rechazarse con invalid_request: %v", rejection)
	}
	packed := gzipOf(t, bytes.Repeat([]byte("contenido "), 100))
	if _, rejection := gunzip(packed[:len(packed)/2], 1<<20); rejection == nil || rejection.Code != cloudcontract.CodeInvalidRequest {
		t.Errorf("un gzip cortado debía rechazarse con invalid_request: %v", rejection)
	}
}

// TestCompressRoundTrip comprueba que el lote original que se guarda se puede recuperar.
func TestCompressRoundTrip(t *testing.T) {
	plain := bytes.Repeat([]byte(`{"type":"payments","amount":"100.00"}`), 500)
	packed, err := compress(plain)
	if err != nil {
		t.Fatal(err)
	}
	if len(packed) >= len(plain) {
		t.Errorf("el lote comprimido (%d) debía ser menor que el original (%d)", len(packed), len(plain))
	}
	restored, rejection := gunzip(packed, int64(len(plain)))
	if rejection != nil || !bytes.Equal(restored, plain) {
		t.Errorf("el lote guardado no se recuperó igual: %v", rejection)
	}
}

// TestReadBodyLimit comprueba el límite del cuerpo tal como viaja, con y sin Content-Length.
func TestReadBodyLimit(t *testing.T) {
	read := func(body []byte, declare bool) (int, string) {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/batches", bytes.NewReader(body))
		if !declare {
			// Sin Content-Length (envío por partes): el límite se aplica al leer.
			request.ContentLength = -1
		}
		result, rejection := readBody(httptest.NewRecorder(), request, 100)
		if rejection != nil {
			return 0, rejection.Code
		}
		return len(result), ""
	}
	for _, declare := range []bool{true, false} {
		if size, code := read(bytes.Repeat([]byte("a"), 100), declare); size != 100 || code != "" {
			t.Errorf("un cuerpo del tamaño del límite debía leerse (Content-Length=%t): %d %s", declare, size, code)
		}
		if _, code := read(bytes.Repeat([]byte("a"), 101), declare); code != cloudcontract.CodePayloadTooLarge {
			t.Errorf("un cuerpo mayor que el límite debía rechazarse (Content-Length=%t): %q", declare, code)
		}
	}
}

// TestContentTypeAndEncoding comprueba los encabezados del cuerpo.
func TestContentTypeAndEncoding(t *testing.T) {
	request := func(contentType string, encodings ...string) *http.Request {
		current := httptest.NewRequest(http.MethodPost, "/api/v1/batches", strings.NewReader("{}"))
		if contentType != "" {
			current.Header.Set("Content-Type", contentType)
		}
		for _, encoding := range encodings {
			current.Header.Add("Content-Encoding", encoding)
		}
		return current
	}

	for _, contentType := range []string{"application/json", "application/json; charset=utf-8", "Application/JSON"} {
		if rejection := checkJSONContentType(request(contentType)); rejection != nil {
			t.Errorf("Content-Type %q debía aceptarse", contentType)
		}
	}
	for _, contentType := range []string{"", "text/plain", "application/x-www-form-urlencoded", "application/jsonx", "json"} {
		rejection := checkJSONContentType(request(contentType))
		if rejection == nil || rejection.Code != cloudcontract.CodeUnsupportedMediaType {
			t.Errorf("Content-Type %q debía rechazarse con unsupported_media_type", contentType)
		}
	}

	if encoding, rejection := contentEncoding(request("application/json"), true); encoding != "" || rejection != nil {
		t.Errorf("sin Content-Encoding: %q %v", encoding, rejection)
	}
	if encoding, rejection := contentEncoding(request("application/json", "gzip"), true); encoding != "gzip" || rejection != nil {
		t.Errorf("gzip en un lote: %q %v", encoding, rejection)
	}
	rejected := [][]string{{"br"}, {"deflate"}, {"GZIP"}, {"gzip, gzip"}, {"gzip", "gzip"}, {"identity"}}
	for _, encodings := range rejected {
		if _, rejection := contentEncoding(request("application/json", encodings...), true); rejection == nil ||
			rejection.Code != cloudcontract.CodeUnsupportedMediaType {
			t.Errorf("Content-Encoding %v debía rechazarse con unsupported_media_type", encodings)
		}
	}
	// Fuera de los lotes no se admite ninguna compresión.
	if _, rejection := contentEncoding(request("application/json", "gzip"), false); rejection == nil {
		t.Error("gzip fuera de los lotes debía rechazarse")
	}
}

// TestDecodeObjectAndTextField comprueba la lectura de los cuerpos JSON pequeños.
func TestDecodeObjectAndTextField(t *testing.T) {
	fields, rejection := decodeObject([]byte(`{"purpose":"link","extra":{"a":1},"number":5,"nothing":null}`))
	if rejection != nil {
		t.Fatal(rejection)
	}
	if text, rejection := textField(fields, "purpose"); rejection != nil || text != "link" {
		t.Errorf("purpose: %q %v", text, rejection)
	}
	for _, name := range []string{"missing", "number", "nothing", "extra"} {
		_, rejection := textField(fields, name)
		if rejection == nil || rejection.Code != cloudcontract.CodeInvalidRequest || rejection.Details["field"] != name {
			t.Errorf("el campo %q debía rechazarse señalándolo: %v", name, rejection)
		}
	}

	for _, body := range []string{"", "[]", `"texto"`, "null", "{", "5", "{\"a\":\"\xff\"}"} {
		if _, rejection := decodeObject([]byte(body)); rejection == nil || rejection.Code != cloudcontract.CodeInvalidRequest {
			t.Errorf("el cuerpo %q debía rechazarse con invalid_request", body)
		}
	}
}

// TestClientIP comprueba de dónde se toma la dirección real: X-Forwarded-For solo cuenta si
// la conexión viene de un proxy de confianza.
func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("10.0.0.0/8")}
	cases := []struct {
		name      string
		remote    string
		forwarded []string
		want      string
	}{
		{"directo, sin encabezado", "203.0.113.7:5000", nil, "203.0.113.7"},
		{"directo, con un encabezado inventado", "203.0.113.7:5000", []string{"198.51.100.1"}, "203.0.113.7"},
		{"por Nginx", "127.0.0.1:5000", []string{"198.51.100.1"}, "198.51.100.1"},
		{"por Nginx, con una lista: cuenta la última que no es proxy", "127.0.0.1:5000", []string{"1.2.3.4, 198.51.100.1"}, "198.51.100.1"},
		{"por dos proxies de confianza", "127.0.0.1:5000", []string{"198.51.100.1, 10.0.0.5"}, "198.51.100.1"},
		{"el cliente inventa el principio de la lista", "127.0.0.1:5000", []string{"127.0.0.1, 198.51.100.1"}, "198.51.100.1"},
		{"por Nginx, sin encabezado", "127.0.0.1:5000", nil, "127.0.0.1"},
		{"por Nginx, con basura", "127.0.0.1:5000", []string{"no-es-una-ip"}, "127.0.0.1"},
		{"por Nginx, con basura al final", "127.0.0.1:5000", []string{"198.51.100.1, basura"}, "127.0.0.1"},
		{"encabezado repetido", "127.0.0.1:5000", []string{"1.2.3.4", "198.51.100.9"}, "198.51.100.9"},
		{"IPv6", "[2001:db8::1]:5000", nil, "2001:db8::1"},
		{"IPv4 dentro de IPv6", "[::ffff:127.0.0.1]:5000", []string{"198.51.100.1"}, "198.51.100.1"},
		{"todo son proxies", "127.0.0.1:5000", []string{"10.0.0.1, 10.0.0.2"}, "127.0.0.1"},
	}
	for _, current := range cases {
		request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		request.RemoteAddr = current.remote
		for _, value := range current.forwarded {
			request.Header.Add("X-Forwarded-For", value)
		}
		if got := clientIP(request, trusted); got != current.want {
			t.Errorf("%s: dirección %q, esperada %q", current.name, got, current.want)
		}
	}

	// Sin proxies de confianza el encabezado nunca cuenta.
	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	request.RemoteAddr = "127.0.0.1:5000"
	request.Header.Set("X-Forwarded-For", "198.51.100.1")
	if got := clientIP(request, nil); got != "127.0.0.1" {
		t.Errorf("sin proxies de confianza debía usarse la conexión: %q", got)
	}
}

// TestLooksLikeJWS comprueba la revisión de forma de una licencia.
func TestLooksLikeJWS(t *testing.T) {
	valid := []string{"a.b.c", "eyJhbGciOiJFZERTQSJ9.eyJhIjoxfQ.c2lnbmF0dXJl", "A-_9.b.c"}
	for _, text := range valid {
		if !looksLikeJWS(text) {
			t.Errorf("%q debía tener forma de JWS", text)
		}
	}
	invalid := []string{"", "a.b", "a.b.c.d", ".b.c", "a..c", "a.b.", "a.b.c=", "a b.c.d", "a.b.c\n", strings.Repeat("a", maxLicenseJWS) + ".b.c"}
	for _, text := range invalid {
		if looksLikeJWS(text) {
			t.Errorf("%.20q no debía tener forma de JWS", text)
		}
	}
}

// TestHealthAndUnknownRoutes comprueba las respuestas que no tocan la base de datos: la de
// salud y las de rutas o métodos que no existen.
func TestHealthAndUnknownRoutes(t *testing.T) {
	server := New(Options{
		Environment: "test",
		PublicHost:  "cloud.sicrat.com",
		Clock:       clock.NewFake(time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)),
	})

	call := func(method string, path string) (*httptest.ResponseRecorder, map[string]any) {
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
		var body map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s %s no respondió JSON: %s", method, path, recorder.Body.String())
		}
		return recorder, body
	}

	recorder, body := call(http.MethodGet, "/api/health")
	if recorder.Code != 200 || len(body) != 2 || body["status"] != "ok" || body["environment"] != "test" {
		t.Errorf("salud: %d %v", recorder.Code, body)
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Errorf("Content-Type de la respuesta: %q", contentType)
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("las respuestas no deben guardarse en caché: %q", recorder.Header().Get("Cache-Control"))
	}

	for _, path := range []string{"/", "/api", "/api/v1", "/api/v1/batches/", "/api/v2/status", "/api/health/x", "/API/HEALTH"} {
		recorder, body := call(http.MethodGet, path)
		failure, _ := body["error"].(map[string]any)
		if recorder.Code != 404 || failure["code"] != "not_found" || failure["retryable"] != false || body["server_time"] == nil {
			t.Errorf("GET %s: %d %v", path, recorder.Code, body)
		}
	}

	wrongMethods := map[string]string{
		"/api/health":        http.MethodPost,
		"/api/v1/challenges": http.MethodGet,
		"/api/v1/links":      http.MethodGet,
		"/api/v1/status":     http.MethodPost,
		"/api/v1/license":    http.MethodPost,
		"/api/v1/batches":    http.MethodGet,
		"/api/v1/unlink":     http.MethodDelete,
	}
	for path, method := range wrongMethods {
		recorder, body := call(method, path)
		failure, _ := body["error"].(map[string]any)
		if recorder.Code != 405 || failure["code"] != "method_not_allowed" || recorder.Header().Get("Allow") == "" {
			t.Errorf("%s %s: %d %v (Allow: %q)", method, path, recorder.Code, body, recorder.Header().Get("Allow"))
		}
	}
}
