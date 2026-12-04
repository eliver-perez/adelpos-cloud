package cloudsig

import (
	"crypto/ed25519"
	"net/http"
	"testing"

	cloudcontract "adelpos.example/cloud-contract"
)

// Datos fijos de las pruebas: una instalación con su llave y una petición firmada.
const (
	testEnvironment = "test"
	testHost        = "cloud.sicrat.com"
	testServerID    = "22222222-2222-4222-8222-222222222222"
	testChallengeID = "0a0b0c0d-1111-4222-8333-444455556666"
	testNonce       = "bm9uY2UtZGUtcHJ1ZWJhLTAxMjM0NTY3ODlhYmNkZWY"
	testPOSTime     = "2026-12-01T18:00:00.000000Z"
)

// testKey devuelve la llave de la instalación de prueba.
func testKey() ed25519.PrivateKey {
	seed := make([]byte, ed25519.SeedSize)
	for index := range seed {
		seed[index] = byte(index + 1)
	}
	return ed25519.NewKeyFromSeed(seed)
}

// signedHeaders arma los encabezados de una petición firmada correctamente.
func signedHeaders(method string, path string, encoding string, body []byte) http.Header {
	key := testKey()
	publicKey := cloudcontract.EncodeBase64URL(key.Public().(ed25519.PublicKey))
	message := cloudcontract.RequestMessage(cloudcontract.SignedRequest{
		Environment:           testEnvironment,
		Host:                  testHost,
		Method:                method,
		Path:                  path,
		ContentEncoding:       encoding,
		ChallengeID:           testChallengeID,
		Nonce:                 testNonce,
		ServerID:              testServerID,
		InstallationPublicKey: publicKey,
		POSTime:               testPOSTime,
		Body:                  body,
	})
	header := http.Header{}
	header.Set(cloudcontract.HeaderServerID, testServerID)
	header.Set(cloudcontract.HeaderPublicKey, publicKey)
	header.Set(cloudcontract.HeaderChallengeID, testChallengeID)
	header.Set(cloudcontract.HeaderPOSTime, testPOSTime)
	header.Set(cloudcontract.HeaderSignature, cloudcontract.EncodeBase64URL(ed25519.Sign(key, message)))
	return header
}

// TestParseHeaders comprueba la lectura de los encabezados y el rechazo de cada uno cuando
// falta o está mal formado.
func TestParseHeaders(t *testing.T) {
	valid := signedHeaders(http.MethodGet, "/api/v1/status", "", nil)
	headers, rejection := ParseHeaders(valid)
	if rejection != nil {
		t.Fatalf("los encabezados válidos se rechazaron: %v", rejection)
	}
	if headers.ServerID != testServerID || headers.ChallengeID != testChallengeID || headers.POSTimeText != testPOSTime {
		t.Errorf("encabezados mal leídos: %+v", headers)
	}
	if cloudcontract.FormatInstant(headers.POSTime) != testPOSTime {
		t.Errorf("la hora del punto de venta se leyó como %s", headers.POSTime)
	}
	if headers.RateKey() != testServerID+"."+headers.PublicKey {
		t.Errorf("llave de límites inesperada: %s", headers.RateKey())
	}

	bad := map[string][]string{
		cloudcontract.HeaderServerID:    {"", "no-es-uuid", "22222222-2222-1222-8222-222222222222", "22222222-2222-4222-8222-22222222222A"},
		cloudcontract.HeaderPublicKey:   {"", "corta", headers.PublicKey + "=", headers.PublicKey + "AA"},
		cloudcontract.HeaderChallengeID: {"", "123", "0A0B0C0D-1111-4222-8333-444455556666"},
		cloudcontract.HeaderPOSTime:     {"", "2026-12-01 18:00:00", "2026-12-01T18:00:00-06:00", "ayer"},
		cloudcontract.HeaderSignature:   {"", "firma", headers.Signature + "=", headers.Signature[:40]},
	}
	for name, values := range bad {
		for _, value := range values {
			changed := valid.Clone()
			if value == "" {
				changed.Del(name)
			} else {
				changed.Set(name, value)
			}
			_, rejection := ParseHeaders(changed)
			if rejection == nil || rejection.Code != cloudcontract.CodeInvalidRequest || rejection.Details["field"] != name {
				t.Errorf("%s = %q debía rechazarse con invalid_request señalando el encabezado: %v", name, value, rejection)
			}
		}
	}
}

// TestVerify comprueba que la firma cubre todo lo que dice el contrato: cambiar cualquier
// parte de la petición la invalida.
func TestVerify(t *testing.T) {
	body := []byte(`{"schema_version":"1.0"}`)
	const path = "/api/v1/batches"
	headers, rejection := ParseHeaders(signedHeaders(http.MethodPost, path, "gzip", body))
	if rejection != nil {
		t.Fatal(rejection)
	}
	if !headers.Verify(testEnvironment, testHost, http.MethodPost, path, "gzip", testNonce, body) {
		t.Fatal("la firma correcta no se aceptó")
	}

	cases := map[string]bool{
		"otro entorno":      headers.Verify("production", testHost, http.MethodPost, path, "gzip", testNonce, body),
		"otro host":         headers.Verify(testEnvironment, "otra.nube.mx", http.MethodPost, path, "gzip", testNonce, body),
		"otro método":       headers.Verify(testEnvironment, testHost, http.MethodPut, path, "gzip", testNonce, body),
		"otra ruta":         headers.Verify(testEnvironment, testHost, http.MethodPost, "/api/v1/unlink", "gzip", testNonce, body),
		"ruta con consulta": headers.Verify(testEnvironment, testHost, http.MethodPost, path+"?a=1", "gzip", testNonce, body),
		"sin compresión":    headers.Verify(testEnvironment, testHost, http.MethodPost, path, "", testNonce, body),
		"otro nonce":        headers.Verify(testEnvironment, testHost, http.MethodPost, path, "gzip", testNonce+"x", body),
		"otro cuerpo":       headers.Verify(testEnvironment, testHost, http.MethodPost, path, "gzip", testNonce, append([]byte(" "), body...)),
		"sin cuerpo":        headers.Verify(testEnvironment, testHost, http.MethodPost, path, "gzip", testNonce, nil),
	}
	for name, accepted := range cases {
		if accepted {
			t.Errorf("%s: la firma no debía aceptarse", name)
		}
	}

	// Cambiar un encabezado firmado también la invalida.
	changedTime := *headers
	changedTime.POSTimeText = "2026-12-01T18:00:01.000000Z"
	if changedTime.Verify(testEnvironment, testHost, http.MethodPost, path, "gzip", testNonce, body) {
		t.Error("cambiar la hora del punto de venta debía invalidar la firma")
	}
	changedChallenge := *headers
	changedChallenge.ChallengeID = "0a0b0c0d-1111-4222-8333-444455556667"
	if changedChallenge.Verify(testEnvironment, testHost, http.MethodPost, path, "gzip", testNonce, body) {
		t.Error("cambiar el desafío debía invalidar la firma")
	}
	changedServer := *headers
	changedServer.ServerID = "66666666-6666-4666-8666-666666666666"
	if changedServer.Verify(testEnvironment, testHost, http.MethodPost, path, "gzip", testNonce, body) {
		t.Error("cambiar el server_id debía invalidar la firma")
	}

	// Una firma hecha con otra llave no pasa, aunque el mensaje sea el correcto.
	otherKey := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	impostor := *headers
	impostor.PublicKey = cloudcontract.EncodeBase64URL(otherKey.Public().(ed25519.PublicKey))
	if impostor.Verify(testEnvironment, testHost, http.MethodPost, path, "gzip", testNonce, body) {
		t.Error("la firma de una llave no debía valer para otra llave pública")
	}
}
