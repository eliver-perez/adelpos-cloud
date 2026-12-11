package integration

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
)

// Pruebas de los límites del servicio: peticiones por minuto, tamaño del cuerpo, compresión
// y tipos de contenido. Los límites de peticiones usan la hora real (no la de la prueba), así
// que aquí se configuran con números pequeños: se agotan en milisegundos y no hay que
// esperar a que se repongan.

// reply es la respuesta de una petición armada a mano.
type reply struct {
	Status  int
	Code    string
	Header  http.Header
	Details map[string]any
	Body    []byte
}

// send envía una petición y lee su respuesta completa.
func send(t testing.TB, request *http.Request) reply {
	t.Helper()
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("la petición no llegó a la nube: %v", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	result := reply{Status: response.StatusCode, Code: errorCodeOf(body), Header: response.Header, Body: body}
	var decoded struct {
		Error struct {
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &decoded) == nil {
		result.Details = decoded.Error.Details
	}
	return result
}

// expectReply comprueba el estado y el código de error de una respuesta.
func expectReply(t testing.TB, what string, got reply, status int, code string) {
	t.Helper()
	if got.Status != status || got.Code != code {
		t.Errorf("%s: respondió %d %q, esperado %d %q\n%s", what, got.Status, got.Code, status, code, got.Body)
	}
}

// expectDetail comprueba un detalle del error.
func expectDetail(t testing.TB, what string, got reply, name string, want any) {
	t.Helper()
	if got.Details[name] != want {
		t.Errorf("%s: details.%s = %v (%T), esperado %v (%T)", what, name, got.Details[name], got.Details[name], want, want)
	}
}

// expectRateLimited comprueba un rechazo por límite de peticiones: 429, el encabezado
// Retry-After en segundos enteros dentro del rango esperado, y el mismo número en
// details.retry_after.
func expectRateLimited(t testing.TB, what string, got reply, minSeconds int, maxSeconds int) {
	t.Helper()
	expectReply(t, what, got, http.StatusTooManyRequests, cloudcontract.CodeRateLimited)
	seconds, err := strconv.Atoi(got.Header.Get("Retry-After"))
	if err != nil {
		t.Errorf("%s: Retry-After debía ser un número de segundos y es %q", what, got.Header.Get("Retry-After"))
		return
	}
	if seconds < minSeconds || seconds > maxSeconds {
		t.Errorf("%s: Retry-After = %d, esperado entre %d y %d", what, seconds, minSeconds, maxSeconds)
	}
	expectDetail(t, what, got, "retry_after", float64(seconds))
}

// jsonRequest arma una petición sin firma con un cuerpo JSON.
func jsonRequest(t testing.TB, cloud *testCloud, route string, body any) *http.Request {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, cloud.server.URL+"/api/v1"+route, bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	return request
}

// challengeRequest arma la petición de un desafío para una instalación.
func challengeRequest(t testing.TB, cloud *testCloud, client *installationClient, purpose string) *http.Request {
	t.Helper()
	return jsonRequest(t, cloud, "/challenges", map[string]any{
		"purpose":                 purpose,
		"server_id":               client.ServerID,
		"installation_public_key": client.PublicKey,
	})
}

// signedCall describe una petición firmada fuera de lo común.
type signedCallOptions struct {
	Method string
	Route  string
	Body   []byte
	// ContentEncoding se firma y se envía como encabezado.
	ContentEncoding string
	// ContentType es el tipo del cuerpo; vacío es application/json cuando hay cuerpo.
	ContentType string
	// Chunked envía el cuerpo sin decir su tamaño (Transfer-Encoding: chunked).
	Chunked bool
	// SignedRoute es la ruta que se firma, si es distinta de la que se envía.
	SignedRoute string
	// Key firma en lugar de la llave de la instalación.
	Key ed25519.PrivateKey
	// Change modifica la petición ya firmada, justo antes de enviarla.
	Change func(request *http.Request)
}

// sendSigned pide un desafío nuevo, firma la petición y la envía.
func sendSigned(t testing.TB, cloud *testCloud, client *installationClient, options signedCallOptions) reply {
	t.Helper()
	challenge, err := client.RequestChallenge(testContext(t), cloudcontract.PurposeRequest)
	if err != nil {
		t.Fatalf("no se pudo pedir el desafío: %v", err)
	}
	signedRoute := options.SignedRoute
	if signedRoute == "" {
		signedRoute = options.Route
	}
	posTime := cloudcontract.FormatInstant(cloud.clock.Now())
	message := cloudcontract.RequestMessage(cloudcontract.SignedRequest{
		Environment:           cloud.vectors.Environment,
		Host:                  cloud.vectors.Host,
		Method:                options.Method,
		Path:                  "/api/v1" + signedRoute,
		ContentEncoding:       options.ContentEncoding,
		ChallengeID:           challenge.ChallengeID,
		Nonce:                 challenge.Nonce,
		ServerID:              client.ServerID,
		InstallationPublicKey: client.PublicKey,
		POSTime:               posTime,
		Body:                  options.Body,
	})
	var signature []byte
	if options.Key != nil {
		signature = ed25519.Sign(options.Key, message)
	} else if signature, err = client.Sign(message); err != nil {
		t.Fatal(err)
	}

	var reader io.Reader
	if options.Body != nil {
		reader = bytes.NewReader(options.Body)
		if options.Chunked {
			// Un lector que no dice su tamaño obliga a enviar por partes.
			reader = io.MultiReader(reader)
		}
	}
	request, err := http.NewRequestWithContext(context.Background(), options.Method, cloud.server.URL+"/api/v1"+options.Route, reader)
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case options.ContentType != "":
		request.Header.Set("Content-Type", options.ContentType)
	case options.Body != nil:
		request.Header.Set("Content-Type", "application/json")
	}
	if options.ContentEncoding != "" {
		request.Header.Set("Content-Encoding", options.ContentEncoding)
	}
	request.Header.Set(cloudcontract.HeaderServerID, client.ServerID)
	request.Header.Set(cloudcontract.HeaderPublicKey, client.PublicKey)
	request.Header.Set(cloudcontract.HeaderChallengeID, challenge.ChallengeID)
	request.Header.Set(cloudcontract.HeaderPOSTime, posTime)
	request.Header.Set(cloudcontract.HeaderSignature, cloudcontract.EncodeBase64URL(signature))
	if options.Change != nil {
		options.Change(request)
	}
	return send(t, request)
}

// gzipBytes comprime un contenido con gzip.
func gzipBytes(t testing.TB, plain []byte) []byte {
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

// oneRoleBatch arma un lote «live» válido con un rol.
func oneRoleBatch(t testing.TB, batchID string, sequence int64, roleID string) []byte {
	t.Helper()
	return batchBody(t, batchID, testEpoch, "live", sequence, nil, []map[string]any{roleRecord(roleID, 1, "Mesero")})
}

// TestChallengeLimitByAddress comprueba el límite de desafíos por dirección: al agotarse
// responde 429 con Retry-After, y afecta a cualquier instalación que salga por esa dirección.
func TestChallengeLimitByAddress(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{ChallengesPerMinutePerIP: 5})
	first := cloud.client("installation-fixture-a")
	second := cloud.client("installation-fixture-b")

	for attempt := 1; attempt <= 5; attempt++ {
		got := send(t, challengeRequest(t, cloud, first, cloudcontract.PurposeLink))
		if got.Status != http.StatusOK {
			t.Fatalf("el desafío %d debía entregarse: %d %s", attempt, got.Status, got.Body)
		}
	}
	// Con 5 por minuto se repone uno cada 12 segundos.
	expectRateLimited(t, "sexto desafío", send(t, challengeRequest(t, cloud, first, cloudcontract.PurposeLink)), 11, 12)
	expectRateLimited(t, "otra instalación, misma dirección", send(t, challengeRequest(t, cloud, second, cloudcontract.PurposeLink)), 11, 12)

	// El cliente de referencia entrega el tiempo de espera a quien lo usa.
	_, err := first.RequestChallenge(testContext(t), cloudcontract.PurposeLink)
	rejected := apiError(err)
	if rejected == nil || rejected.Code != cloudcontract.CodeRateLimited || !rejected.Retryable || rejected.RetryAfter < 11 || rejected.RetryAfter > 12 {
		t.Errorf("el cliente de referencia debía recibir rate_limited con su espera: %+v (%v)", rejected, err)
	}

	// La comprobación de salud no tiene límite.
	for attempt := 0; attempt < 20; attempt++ {
		request, err := http.NewRequest(http.MethodGet, cloud.server.URL+"/api/health", nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := send(t, request); got.Status != http.StatusOK {
			t.Fatalf("la comprobación de salud respondió %d", got.Status)
		}
	}
}

// TestChallengeLimitByInstallation comprueba el límite de desafíos por instalación: una
// instalación que pide de más no deja sin desafíos a las otras.
func TestChallengeLimitByInstallation(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{ChallengesPerMinutePerPair: 3})
	first := cloud.client("installation-fixture-a")
	second := cloud.client("installation-fixture-b")

	for attempt := 1; attempt <= 3; attempt++ {
		got := send(t, challengeRequest(t, cloud, first, cloudcontract.PurposeLink))
		if got.Status != http.StatusOK {
			t.Fatalf("el desafío %d debía entregarse: %d %s", attempt, got.Status, got.Body)
		}
	}
	// Con 3 por minuto se repone uno cada 20 segundos.
	expectRateLimited(t, "cuarto desafío", send(t, challengeRequest(t, cloud, first, cloudcontract.PurposeLink)), 19, 20)
	if got := send(t, challengeRequest(t, cloud, second, cloudcontract.PurposeLink)); got.Status != http.StatusOK {
		t.Errorf("la otra instalación debía recibir su desafío: %d %s", got.Status, got.Body)
	}
	// Los desafíos rechazados no se guardaron.
	if stored := cloud.count("SELECT count(*) FROM core.challenges"); stored != 4 {
		t.Errorf("debían quedar 4 desafíos guardados y hay %d", stored)
	}
}

// TestSignedLimitByInstallation comprueba el límite de peticiones firmadas por instalación.
// Se cuenta ya con la firma verificada: quien no tiene la llave no puede gastarle las
// peticiones a una instalación.
func TestSignedLimitByInstallation(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{SignedPerMinutePerPair: 3})

	_, stranger, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 6; attempt++ {
		got := sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodGet, Route: "/status", Key: stranger})
		expectReply(t, "petición con firma ajena", got, http.StatusUnauthorized, cloudcontract.CodeSignatureInvalid)
	}
	for attempt := 1; attempt <= 3; attempt++ {
		got := sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodGet, Route: "/status"})
		if got.Status != http.StatusOK {
			t.Fatalf("la petición %d debía pasar: %d %s", attempt, got.Status, got.Body)
		}
	}
	// Con 3 por minuto se repone una cada 20 segundos.
	got := sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodGet, Route: "/status"})
	expectRateLimited(t, "cuarta petición firmada", got, 19, 20)

	// Un lote rechazado por el límite no se guardó ni movió la secuencia.
	got = sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/batches",
		Body: oneRoleBatch(t, "0f1e2d3c-4b5a-4697-8877-665544332211", 1, "7d9f3c1a-2b4e-4f6a-8c0d-1e2f3a4b5c6d"),
	})
	expectRateLimited(t, "lote por encima del límite", got, 19, 20)
	if stored := cloud.count("SELECT count(*) FROM ingest.batches"); stored != 0 {
		t.Errorf("el lote rechazado por el límite no debía guardarse: hay %d", stored)
	}
}

// TestLinkLimits comprueba los dos límites de la vinculación: intentos por hora y, más
// estricto, intentos fallidos por hora. Frenan a quien pruebe claves de conexión al azar.
func TestLinkLimits(t *testing.T) {
	const unknownCode = "CLD-9Z4C-1YHK-T7E0"

	t.Run("intentos fallidos", func(t *testing.T) {
		cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{LinkFailuresPerHourPerIP: 2})
		owner := cloud.createTenant("Restaurante de Pruebas, S.A. de C.V.", cloudLicenseID)
		client := cloud.client("installation-fixture-a")
		license := cloud.vectors.licenseJWS(t, "cloud-by-plan")
		ctx := testContext(t)

		for attempt := 1; attempt <= 2; attempt++ {
			_, err := client.Link(ctx, unknownCode, license, "0.19.0")
			if rejected := apiError(err); rejected == nil || rejected.Code != cloudcontract.CodeLinkCodeInvalid {
				t.Fatalf("intento %d con una clave que no existe: %v", attempt, err)
			}
		}
		// El tercer intento se rechaza aunque traiga una clave buena. Con 2 por hora se
		// repone un intento cada 30 minutos.
		code, err := cloud.admin.GenerateLinkCode(ctx, owner.BranchID)
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.Link(ctx, code.Code, license, "0.19.0")
		rejected := apiError(err)
		if rejected == nil || rejected.Status != http.StatusTooManyRequests || rejected.Code != cloudcontract.CodeRateLimited {
			t.Fatalf("el tercer intento debía rechazarse por el límite: %v", err)
		}
		if rejected.RetryAfter < 1790 || rejected.RetryAfter > 1800 {
			t.Errorf("Retry-After = %d, esperado cerca de 1800", rejected.RetryAfter)
		}
		if rejected.Details["retry_after"] != float64(rejected.RetryAfter) {
			t.Errorf("details.retry_after = %v y Retry-After = %d", rejected.Details["retry_after"], rejected.RetryAfter)
		}
		if links := cloud.count("SELECT count(*) FROM core.links"); links != 0 {
			t.Errorf("no debía crearse ninguna vinculación y hay %d", links)
		}
		// La clave buena no se gastó: sigue sirviendo cuando pase el bloqueo.
		if used := cloud.count("SELECT count(*) FROM core.link_codes WHERE used_at IS NOT NULL"); used != 0 {
			t.Errorf("la clave no debía gastarse con el intento bloqueado")
		}
	})

	t.Run("intentos por hora", func(t *testing.T) {
		cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{LinksPerHourPerIP: 2})
		owner := cloud.createTenant("Restaurante de Pruebas, S.A. de C.V.", cloudLicenseID)
		client := cloud.client("installation-fixture-a")
		license := cloud.vectors.licenseJWS(t, "cloud-by-plan")
		ctx := testContext(t)

		if _, err := client.Link(ctx, unknownCode, license, "0.19.0"); apiError(err) == nil {
			t.Fatalf("una clave que no existe debía rechazarse: %v", err)
		}
		cloud.link(client, owner.BranchID, license)
		// El tercero ya no pasa, sea cual sea.
		_, err := client.Link(ctx, unknownCode, license, "0.19.0")
		rejected := apiError(err)
		if rejected == nil || rejected.Code != cloudcontract.CodeRateLimited || rejected.RetryAfter < 1790 || rejected.RetryAfter > 1800 {
			t.Errorf("el tercer intento debía rechazarse por el límite con su espera: %+v (%v)", rejected, err)
		}
	})
}

// TestCompressedBatch comprueba los lotes con gzip: se aceptan, y un lote es el mismo viaje
// comprimido o sin comprimir (la repetición se reconoce por su contenido ya descomprimido).
func TestCompressedBatch(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	ctx := testContext(t)

	first := oneRoleBatch(t, "0f1e2d3c-4b5a-4697-8877-665544332211", 1, "7d9f3c1a-2b4e-4f6a-8c0d-1e2f3a4b5c6d")
	response, err := client.SendBatch(ctx, first, true)
	if err != nil {
		t.Fatalf("el lote comprimido debía aceptarse: %v", err)
	}
	if response.Duplicate || response.AcceptedSequence != 1 || response.Records.Applied != 1 {
		t.Errorf("respuesta inesperada al lote comprimido: %+v", response)
	}
	plainHash := sha256.Sum256(first)
	var storedHash string
	var raw []byte
	err = cloud.database.Owner.QueryRow(ctx, "SELECT content_sha256, raw FROM ingest.batches").Scan(&storedHash, &raw)
	if err != nil {
		t.Fatal(err)
	}
	if storedHash != hex.EncodeToString(plainHash[:]) {
		t.Errorf("la huella guardada debía ser la del contenido sin comprimir")
	}
	// El lote original queda guardado comprimido y se puede recuperar idéntico.
	reader, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("el lote original guardado no es gzip: %v", err)
	}
	recovered, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(recovered, first) {
		t.Errorf("el lote original guardado no es idéntico al enviado (%v)", err)
	}

	// El mismo lote, ahora sin comprimir: es una repetición.
	response, err = client.SendBatch(ctx, first, false)
	if err != nil || !response.Duplicate || response.Records.Applied != 1 {
		t.Errorf("el mismo lote sin comprimir debía ser una repetición: %+v (%v)", response, err)
	}

	// Y al revés: primero sin comprimir y la repetición comprimida.
	second := oneRoleBatch(t, "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d", 2, "8e0a4d2b-3c5f-4a7b-9d1e-2f3a4b5c6d7e")
	if response, err = client.SendBatch(ctx, second, false); err != nil || response.Duplicate {
		t.Fatalf("el segundo lote debía aceptarse: %+v (%v)", response, err)
	}
	if response, err = client.SendBatch(ctx, second, true); err != nil || !response.Duplicate {
		t.Errorf("el segundo lote comprimido debía ser una repetición: %+v (%v)", response, err)
	}
	// Los dos lotes quedan guardados comprimidos, llegaran como llegaran.
	if stored := cloud.count("SELECT count(*) FROM ingest.batches WHERE substring(raw from 1 for 2) = '\\x1f8b'"); stored != 2 {
		t.Errorf("los dos lotes originales debían guardarse comprimidos y son %d", stored)
	}
	if roles := cloud.count("SELECT count(*) FROM facts.records WHERE type = 'roles'"); roles != 2 {
		t.Errorf("debían quedar 2 roles y hay %d", roles)
	}
}

// TestForbiddenColumnIsNotKeptAnywhere comprueba que una contraseña o un PIN enviados por
// error no quedan guardados en ningún lado: ni en los registros, ni en la cuarentena, ni en
// las alertas, ni en el cuerpo original del lote. Los demás registros del lote sí se aplican.
func TestForbiddenColumnIsNotKeptAnywhere(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	ctx := testContext(t)
	const leaked = "valor-secreto-que-no-debe-quedar-guardado"
	const roleID = "7d9f3c1a-2b4e-4f6a-8c0d-1e2f3a4b5c6d"

	// Lote 1: un rol válido y un usuario que trae su contraseña.
	first := batchBody(t, "0f1e2d3c-4b5a-4697-8877-665544332211", testEpoch, "live", 1, nil, []map[string]any{
		roleRecord(roleID, 1, "Mesero"),
		sampleRecord(t, "users", "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d", 1, map[string]any{"password_hash": leaked}),
	})
	response, err := client.SendBatch(ctx, first, true)
	if err != nil {
		t.Fatalf("el lote debía aceptarse: %v", err)
	}
	if response.Records.Applied != 1 || response.Records.Quarantined != 1 {
		t.Errorf("debía aplicarse el rol y quedar en cuarentena el usuario: %+v", response.Records)
	}

	// Lote 2: un lote normal. Su cuerpo original sí se guarda.
	second := oneRoleBatch(t, "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d", 2, "8e0a4d2b-3c5f-4a7b-9d1e-2f3a4b5c6d7e")
	if _, err = client.SendBatch(ctx, second, false); err != nil {
		t.Fatalf("el segundo lote debía aceptarse: %v", err)
	}

	// Lote 3: el borrado de un registro, que trae además un contenido con un PIN. El contenido
	// de un borrado no se revisa ni se guarda, pero viaja en el cuerpo del lote.
	third := batchBody(t, "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e", testEpoch, "live", 3, nil, []map[string]any{{
		"type":    "roles",
		"id":      roleID,
		"version": 2,
		"deleted": true,
		"data":    map[string]any{"id": roleID, "PIN_Hash": leaked},
	}})
	response, err = client.SendBatch(ctx, third, false)
	if err != nil {
		t.Fatalf("el borrado debía aceptarse: %v", err)
	}
	if response.Records.Applied != 1 || response.Records.Quarantined != 0 {
		t.Errorf("el borrado debía aplicarse: %+v", response.Records)
	}

	// Los tres lotes quedan registrados, con su huella: repetir el primero sigue siendo una
	// repetición aunque su cuerpo no se haya guardado.
	if response, err = client.SendBatch(ctx, first, false); err != nil || !response.Duplicate || response.Records.Quarantined != 1 {
		t.Errorf("el primer lote, repetido, debía reconocerse: %+v (%v)", response, err)
	}
	if batches := cloud.count("SELECT count(*) FROM ingest.batches"); batches != 3 {
		t.Fatalf("debían quedar 3 lotes y hay %d", batches)
	}
	notKept := cloud.count(`SELECT count(*) FROM ingest.batches
		WHERE sequence IN (1, 3) AND raw IS NULL AND raw_purged_at = received_at AND content_sha256 <> ''`)
	if notKept != 2 {
		t.Errorf("los lotes 1 y 3 debían quedar sin su cuerpo original, y son %d", notKept)
	}
	if kept := cloud.count("SELECT count(*) FROM ingest.batches WHERE sequence = 2 AND raw IS NOT NULL AND raw_purged_at IS NULL"); kept != 1 {
		t.Errorf("el lote 2 debía conservar su cuerpo original")
	}
	quarantined := cloud.count(`SELECT count(*) FROM facts.quarantine
		WHERE type = 'users' AND problem = 'forbidden_column' AND column_name = 'password_hash' AND raw IS NULL`)
	if quarantined != 1 {
		t.Errorf("el usuario debía quedar en cuarentena sin su contenido, y hay %d", quarantined)
	}

	// El valor no aparece en ningún renglón de ninguna tabla del servicio…
	rows, err := cloud.database.Owner.Query(ctx, `
		SELECT table_schema, table_name
		FROM information_schema.tables
		WHERE table_schema IN ('core', 'ingest', 'facts', 'ops', 'panel') AND table_type = 'BASE TABLE'
		ORDER BY table_schema, table_name`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var schema, name string
		if err := rows.Scan(&schema, &name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, schema+"."+name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(tables) < 10 {
		t.Fatalf("se esperaban las tablas del servicio y solo hay %d", len(tables))
	}
	for _, table := range tables {
		if found := cloud.count("SELECT count(*) FROM "+table+" AS t WHERE t::text LIKE '%' || $1 || '%'", leaked); found != 0 {
			t.Errorf("el valor prohibido quedó guardado en %s (%d renglones)", table, found)
		}
	}
	// …ni dentro de los cuerpos originales que sí se guardaron, que están comprimidos.
	stored, err := cloud.database.Owner.Query(ctx, "SELECT raw FROM ingest.batches WHERE raw IS NOT NULL")
	if err != nil {
		t.Fatal(err)
	}
	defer stored.Close()
	bodies := 0
	for stored.Next() {
		var raw []byte
		if err := stored.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		reader, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("un lote original guardado no es gzip: %v", err)
		}
		plain, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(plain, []byte(leaked)) {
			t.Error("el valor prohibido quedó dentro de un lote original guardado")
		}
		bodies++
	}
	if err := stored.Err(); err != nil {
		t.Fatal(err)
	}
	if bodies != 1 {
		t.Errorf("debía haber un solo lote original guardado y hay %d", bodies)
	}
}

// TestExcludedColumnIsNotKeptAnywhere comprueba que una columna que el contrato excluye de su
// tipo (por ejemplo, request o snapshot), enviada por error, no queda guardada en ningún lado:
// ni en los registros, ni en la cuarentena, ni en las alertas, ni en el cuerpo original del
// lote. A diferencia de una columna prohibida, el registro sí se aplica, sin esa columna.
func TestExcludedColumnIsNotKeptAnywhere(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	ctx := testContext(t)
	const leaked = "valor-excluido-que-no-debe-quedar-guardado"
	const roleID = "7d9f3c1a-2b4e-4f6a-8c0d-1e2f3a4b5c6d"
	const versionID = "3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6f"
	const reportID = "4d5e6f7a-8b9c-4d0e-9f1a-2b3c4d5e6f7a"
	const otherVersionID = "5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b"

	// Lote 1: un rol válido, una versión de partida que trae request y un corte de caja que
	// trae snapshot. Los tres se aplican; las dos columnas excluidas se descartan.
	first := batchBody(t, "0f1e2d3c-4b5a-4697-8877-665544332212", testEpoch, "live", 1, nil, []map[string]any{
		roleRecord(roleID, 1, "Mesero"),
		sampleRecord(t, "restaurant_item_versions", versionID, 1, map[string]any{
			"id": versionID, "request": map[string]any{"notes": leaked},
		}),
		sampleRecord(t, "cash_shift_reports", reportID, 1, map[string]any{
			"id": reportID, "snapshot": map[string]any{"detalle": leaked},
		}),
	})
	response, err := client.SendBatch(ctx, first, true)
	if err != nil {
		t.Fatalf("el lote debía aceptarse: %v", err)
	}
	if response.Records.Applied != 3 || response.Records.Quarantined != 0 || response.Records.ExcludedColumnsDropped != 2 {
		t.Errorf("debían aplicarse los tres registros y descartarse dos columnas: %+v", response.Records)
	}

	// Lote 2: un lote normal. Su cuerpo original sí se guarda.
	second := oneRoleBatch(t, "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5e", 2, "8e0a4d2b-3c5f-4a7b-9d1e-2f3a4b5c6d7e")
	if response, err = client.SendBatch(ctx, second, false); err != nil || response.Records.ExcludedColumnsDropped != 0 {
		t.Fatalf("el segundo lote debía aceptarse sin columnas descartadas: %+v (%v)", response, err)
	}

	// Lote 3: una versión de partida que va a cuarentena por otro motivo (su versión debe ser
	// 1) y que trae además request. La cuarentena guarda el contenido original de un registro
	// rechazado, pero no el de este.
	third := batchBody(t, "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6f", testEpoch, "live", 3, nil, []map[string]any{
		sampleRecord(t, "restaurant_item_versions", otherVersionID, 2, map[string]any{
			"id": otherVersionID, "request": map[string]any{"notes": leaked},
		}),
	})
	response, err = client.SendBatch(ctx, third, false)
	if err != nil {
		t.Fatalf("el tercer lote debía aceptarse: %v", err)
	}
	if response.Records.Applied != 0 || response.Records.Quarantined != 1 || response.Records.ExcludedColumnsDropped != 1 {
		t.Errorf("la versión de partida debía ir a cuarentena, con una columna descartada: %+v", response.Records)
	}

	// Lote 4: el borrado de un registro, que trae además un contenido con una columna excluida.
	// El contenido de un borrado no se revisa ni se guarda, pero viaja en el cuerpo del lote.
	fourth := batchBody(t, "3c4d5e6f-7a8b-4c9d-8e0f-2a3b4c5d6e7f", testEpoch, "live", 4, nil, []map[string]any{{
		"type":    "roles",
		"id":      roleID,
		"version": 2,
		"deleted": true,
		"data":    map[string]any{"id": roleID, "created_at": leaked},
	}})
	response, err = client.SendBatch(ctx, fourth, false)
	if err != nil {
		t.Fatalf("el borrado debía aceptarse: %v", err)
	}
	if response.Records.Applied != 1 || response.Records.Quarantined != 0 || response.Records.ExcludedColumnsDropped != 1 {
		t.Errorf("el borrado debía aplicarse, con una columna descartada: %+v", response.Records)
	}

	// Los cuatro lotes quedan registrados, con su huella: repetir el primero sigue siendo una
	// repetición, con la misma cuenta, aunque su cuerpo no se haya guardado.
	response, err = client.SendBatch(ctx, first, false)
	if err != nil || !response.Duplicate || response.Records.Applied != 3 || response.Records.ExcludedColumnsDropped != 2 {
		t.Errorf("el primer lote, repetido, debía reconocerse con la misma cuenta: %+v (%v)", response, err)
	}
	if batches := cloud.count("SELECT count(*) FROM ingest.batches"); batches != 4 {
		t.Fatalf("debían quedar 4 lotes y hay %d", batches)
	}
	notKept := cloud.count(`SELECT count(*) FROM ingest.batches
		WHERE sequence IN (1, 3, 4) AND raw IS NULL AND raw_purged_at = received_at AND content_sha256 <> ''`)
	if notKept != 3 {
		t.Errorf("los lotes 1, 3 y 4 debían quedar sin su cuerpo original, y son %d", notKept)
	}
	if kept := cloud.count("SELECT count(*) FROM ingest.batches WHERE sequence = 2 AND raw IS NOT NULL AND raw_purged_at IS NULL"); kept != 1 {
		t.Errorf("el lote 2 debía conservar su cuerpo original")
	}

	// Los registros se aplicaron, sin sus columnas excluidas.
	applied := cloud.count(`SELECT count(*) FROM facts.records
		WHERE (type = 'restaurant_item_versions' AND record_id = $1 AND NOT jsonb_exists(data, 'request') AND jsonb_exists(data, 'quote_line'))
		   OR (type = 'cash_shift_reports' AND record_id = $2 AND NOT jsonb_exists(data, 'snapshot') AND jsonb_exists(data, 'shift_id'))`,
		versionID, reportID)
	if applied != 2 {
		t.Errorf("la versión de partida y el corte de caja debían guardarse sin su columna excluida, y son %d", applied)
	}
	quarantined := cloud.count(`SELECT count(*) FROM facts.quarantine
		WHERE type = 'restaurant_item_versions' AND record_id = $1 AND problem = 'append_only_version' AND raw IS NULL`, otherVersionID)
	if quarantined != 1 {
		t.Errorf("la versión de partida rechazada debía quedar en cuarentena sin su contenido, y hay %d", quarantined)
	}

	// Una alerta por cada lote con columnas excluidas, con los tipos y las columnas, sin valores.
	if got := cloud.alertCount("excluded_columns_dropped"); got != 3 {
		t.Errorf("hay %d alertas «excluded_columns_dropped», se esperaban 3 (los lotes 1, 3 y 4)", got)
	}
	detail := cloud.count(`SELECT count(*) FROM ops.alerts
		WHERE type = 'excluded_columns_dropped'
		  AND detail->>'sequence' = '1' AND detail->>'count' = '2' AND detail->>'records' = '2'
		  AND detail->'columns'->'restaurant_item_versions'->>'request' = '1'
		  AND detail->'columns'->'cash_shift_reports'->>'snapshot' = '1'`)
	if detail != 1 {
		t.Errorf("la alerta del lote 1 debía decir qué tipos y qué columnas se descartaron")
	}
	if got := cloud.alertCount("record_quarantined"); got != 1 {
		t.Errorf("hay %d alertas «record_quarantined», se esperaba 1 (el lote 3)", got)
	}

	// El valor no aparece en ningún renglón de ninguna tabla del servicio, ni dentro de los
	// cuerpos originales que sí se guardaron (aquí, solo el del lote 2).
	if bodies := expectValueNotKept(t, cloud, leaked); bodies != 1 {
		t.Errorf("debía haber un solo lote original guardado y hay %d", bodies)
	}
}

// expectValueNotKept busca un valor en todos los renglones de todas las tablas del servicio y
// dentro de los cuerpos originales de los lotes que se guardaron, que están comprimidos. Falla
// la prueba si lo encuentra. Devuelve cuántos cuerpos originales revisó. Es la misma búsqueda
// que TestForbiddenColumnIsNotKeptAnywhere hace con una columna prohibida.
func expectValueNotKept(t *testing.T, cloud *testCloud, leaked string) (bodies int) {
	t.Helper()
	ctx := testContext(t)
	rows, err := cloud.database.Owner.Query(ctx, `
		SELECT table_schema, table_name
		FROM information_schema.tables
		WHERE table_schema IN ('core', 'ingest', 'facts', 'ops', 'panel') AND table_type = 'BASE TABLE'
		ORDER BY table_schema, table_name`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var schema, name string
		if err := rows.Scan(&schema, &name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, schema+"."+name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(tables) < 10 {
		t.Fatalf("se esperaban las tablas del servicio y solo hay %d", len(tables))
	}
	for _, table := range tables {
		if found := cloud.count("SELECT count(*) FROM "+table+" AS t WHERE t::text LIKE '%' || $1 || '%'", leaked); found != 0 {
			t.Errorf("el valor quedó guardado en %s (%d renglones)", table, found)
		}
	}

	stored, err := cloud.database.Owner.Query(ctx, "SELECT raw FROM ingest.batches WHERE raw IS NOT NULL")
	if err != nil {
		t.Fatal(err)
	}
	defer stored.Close()
	for stored.Next() {
		var raw []byte
		if err := stored.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		reader, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("un lote original guardado no es gzip: %v", err)
		}
		plain, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(plain, []byte(leaked)) {
			t.Error("el valor quedó dentro de un lote original guardado")
		}
		bodies++
	}
	if err := stored.Err(); err != nil {
		t.Fatal(err)
	}
	return bodies
}

// TestDecompressionBomb envía unos kilobytes de gzip que se expanden a más de 32 MiB: la nube
// deja de descomprimir al llegar al límite y lo rechaza.
func TestDecompressionBomb(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})

	bomb := gzipBytes(t, bytes.Repeat([]byte{' '}, httpapi.MaxDecompressedBatch+1))
	if len(bomb) > 256<<10 {
		t.Fatalf("la bomba de prueba debía pesar poco y pesa %d bytes", len(bomb))
	}
	got := sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/batches", Body: bomb, ContentEncoding: "gzip",
	})
	expectReply(t, "bomba de descompresión", got, http.StatusRequestEntityTooLarge, cloudcontract.CodePayloadTooLarge)
	expectDetail(t, "bomba de descompresión", got, "decompressed", true)
	expectDetail(t, "bomba de descompresión", got, "limit_bytes", float64(httpapi.MaxDecompressedBatch))

	// Justo en el límite sí se descomprime completo; se rechaza por no ser un lote, no por su tamaño.
	exact := gzipBytes(t, bytes.Repeat([]byte{' '}, httpapi.MaxDecompressedBatch))
	got = sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/batches", Body: exact, ContentEncoding: "gzip",
	})
	expectReply(t, "32 MiB exactos de espacios", got, http.StatusUnprocessableEntity, cloudcontract.CodeInvalidBatch)

	// Un cuerpo que dice ser gzip y no lo es.
	got = sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/batches", Body: []byte(`{"no":"es gzip"}`), ContentEncoding: "gzip",
	})
	expectReply(t, "gzip inválido", got, http.StatusBadRequest, cloudcontract.CodeInvalidRequest)
	expectDetail(t, "gzip inválido", got, "field", "(cuerpo)")

	// Un gzip cortado a la mitad.
	whole := gzipBytes(t, oneRoleBatch(t, "0f1e2d3c-4b5a-4697-8877-665544332211", 1, "7d9f3c1a-2b4e-4f6a-8c0d-1e2f3a4b5c6d"))
	got = sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/batches", Body: whole[:len(whole)/2], ContentEncoding: "gzip",
	})
	expectReply(t, "gzip cortado", got, http.StatusBadRequest, cloudcontract.CodeInvalidRequest)

	if stored := cloud.count("SELECT count(*) FROM ingest.batches"); stored != 0 {
		t.Errorf("ninguno de estos envíos debía guardarse y hay %d", stored)
	}
	// La instalación sigue funcionando después.
	if got := sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodGet, Route: "/status"}); got.Status != http.StatusOK {
		t.Errorf("la instalación debía seguir funcionando: %d %s", got.Status, got.Body)
	}
}

// TestBodyLimits comprueba el tamaño máximo del cuerpo tal como viaja: 4 MiB en los lotes y
// 64 KiB en lo demás, diga o no su tamaño la petición.
func TestBodyLimits(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})

	// Un lote válido rellenado con espacios hasta el tamaño que se pida.
	padded := func(size int) []byte {
		batch := oneRoleBatch(t, "0f1e2d3c-4b5a-4697-8877-665544332211", 1, "7d9f3c1a-2b4e-4f6a-8c0d-1e2f3a4b5c6d")
		return append(batch, bytes.Repeat([]byte{' '}, size-len(batch))...)
	}

	for _, chunked := range []bool{false, true} {
		what := "lote de 4 MiB + 1"
		if chunked {
			what += " (enviado por partes)"
		}
		got := sendSigned(t, cloud, client, signedCallOptions{
			Method: http.MethodPost, Route: "/batches", Body: padded(httpapi.MaxBatchBody + 1), Chunked: chunked,
		})
		expectReply(t, what, got, http.StatusRequestEntityTooLarge, cloudcontract.CodePayloadTooLarge)
		expectDetail(t, what, got, "limit_bytes", float64(httpapi.MaxBatchBody))
		if _, present := got.Details["decompressed"]; present {
			t.Errorf("%s: «decompressed» solo va cuando el límite que se pasó es el del contenido descomprimido", what)
		}
	}
	if stored := cloud.count("SELECT count(*) FROM ingest.batches"); stored != 0 {
		t.Fatalf("un lote demasiado grande no debía guardarse")
	}

	// Justo en el límite se acepta.
	got := sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/batches", Body: padded(httpapi.MaxBatchBody),
	})
	if got.Status != http.StatusOK {
		t.Errorf("un lote de 4 MiB exactos debía aceptarse: %d %s", got.Status, got.Body)
	}

	// Las demás rutas admiten 64 KiB.
	license := []byte(`{"license_jws":"` + strings.Repeat("a", httpapi.MaxSmallBody) + `"}`)
	for _, chunked := range []bool{false, true} {
		got = sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodPut, Route: "/license", Body: license, Chunked: chunked})
		expectReply(t, "licencia de más de 64 KiB", got, http.StatusRequestEntityTooLarge, cloudcontract.CodePayloadTooLarge)
		expectDetail(t, "licencia de más de 64 KiB", got, "limit_bytes", float64(httpapi.MaxSmallBody))
	}
	got = sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/unlink", Body: bytes.Repeat([]byte{' '}, httpapi.MaxSmallBody+1),
	})
	expectReply(t, "desvinculación de más de 64 KiB", got, http.StatusRequestEntityTooLarge, cloudcontract.CodePayloadTooLarge)

	request := jsonRequest(t, cloud, "/challenges", map[string]any{
		"purpose": "link", "server_id": client.ServerID, "installation_public_key": client.PublicKey,
		"relleno": strings.Repeat("x", httpapi.MaxSmallBody),
	})
	expectReply(t, "desafío de más de 64 KiB", send(t, request), http.StatusRequestEntityTooLarge, cloudcontract.CodePayloadTooLarge)
	request = jsonRequest(t, cloud, "/links", map[string]any{"relleno": strings.Repeat("x", httpapi.MaxSmallBody)})
	expectReply(t, "vinculación de más de 64 KiB", send(t, request), http.StatusRequestEntityTooLarge, cloudcontract.CodePayloadTooLarge)

	// La vinculación sigue activa: nada de lo anterior la afectó.
	if got := sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodGet, Route: "/status"}); got.Status != http.StatusOK {
		t.Errorf("la instalación debía seguir vinculada: %d %s", got.Status, got.Body)
	}
}

// TestMediaTypes comprueba los tipos de contenido y de compresión que la nube admite.
func TestMediaTypes(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	batch := oneRoleBatch(t, "0f1e2d3c-4b5a-4697-8877-665544332211", 1, "7d9f3c1a-2b4e-4f6a-8c0d-1e2f3a4b5c6d")
	const unsupported = http.StatusUnsupportedMediaType

	got := sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodPost, Route: "/batches", Body: batch, ContentEncoding: "br"})
	expectReply(t, "lote con Content-Encoding: br", got, unsupported, cloudcontract.CodeUnsupportedMediaType)
	expectDetail(t, "lote con Content-Encoding: br", got, "content_encoding", "br")
	expectDetail(t, "lote con Content-Encoding: br", got, "expected", "gzip")

	got = sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodPost, Route: "/batches", Body: batch, ContentEncoding: "GZIP"})
	expectReply(t, "lote con Content-Encoding: GZIP", got, unsupported, cloudcontract.CodeUnsupportedMediaType)

	got = sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/batches", Body: gzipBytes(t, batch), ContentEncoding: "gzip",
		Change: func(request *http.Request) { request.Header.Add("Content-Encoding", "gzip") },
	})
	expectReply(t, "lote comprimido dos veces", got, unsupported, cloudcontract.CodeUnsupportedMediaType)

	got = sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodPost, Route: "/batches", Body: batch, ContentType: "text/plain"})
	expectReply(t, "lote con text/plain", got, unsupported, cloudcontract.CodeUnsupportedMediaType)
	expectDetail(t, "lote con text/plain", got, "expected", "application/json")

	got = sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/batches", Body: batch,
		Change: func(request *http.Request) { request.Header.Del("Content-Type") },
	})
	expectReply(t, "lote sin Content-Type", got, unsupported, cloudcontract.CodeUnsupportedMediaType)

	// La licencia no admite compresión.
	license := []byte(`{"license_jws":"` + cloud.vectors.licenseJWS(t, "cloud-by-plan") + `"}`)
	got = sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPut, Route: "/license", Body: gzipBytes(t, license), ContentEncoding: "gzip",
	})
	expectReply(t, "licencia con gzip", got, unsupported, cloudcontract.CodeUnsupportedMediaType)
	expectDetail(t, "licencia con gzip", got, "content_encoding", "gzip")
	if _, present := got.Details["expected"]; present {
		t.Error("una ruta que no admite compresión no debe sugerir gzip")
	}

	// Las rutas sin firma.
	request := challengeRequest(t, cloud, client, cloudcontract.PurposeLink)
	request.Header.Set("Content-Type", "text/plain")
	expectReply(t, "desafío con text/plain", send(t, request), unsupported, cloudcontract.CodeUnsupportedMediaType)
	request = challengeRequest(t, cloud, client, cloudcontract.PurposeLink)
	request.Header.Set("Content-Encoding", "gzip")
	expectReply(t, "desafío con gzip", send(t, request), unsupported, cloudcontract.CodeUnsupportedMediaType)
	request = jsonRequest(t, cloud, "/links", map[string]any{})
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	expectReply(t, "vinculación como formulario", send(t, request), unsupported, cloudcontract.CodeUnsupportedMediaType)

	// Con parámetros, application/json se acepta.
	request = challengeRequest(t, cloud, client, cloudcontract.PurposeLink)
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	if got := send(t, request); got.Status != http.StatusOK {
		t.Errorf("application/json con charset debía aceptarse: %d %s", got.Status, got.Body)
	}
	got = sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/batches", Body: batch, ContentType: "application/json; charset=utf-8",
	})
	if got.Status != http.StatusOK {
		t.Errorf("el lote con charset debía aceptarse: %d %s", got.Status, got.Body)
	}
}

// TestSignedHeaderProblems comprueba la primera verificación de una petición firmada: los
// cinco encabezados con su formato, y que lo firmado sea exactamente lo que se envió.
func TestSignedHeaderProblems(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	status := signedCallOptions{Method: http.MethodGet, Route: "/status"}

	headers := []string{
		cloudcontract.HeaderServerID, cloudcontract.HeaderPublicKey, cloudcontract.HeaderChallengeID,
		cloudcontract.HeaderPOSTime, cloudcontract.HeaderSignature,
	}
	for _, name := range headers {
		call := status
		call.Change = func(request *http.Request) { request.Header.Del(name) }
		got := sendSigned(t, cloud, client, call)
		expectReply(t, "sin "+name, got, http.StatusBadRequest, cloudcontract.CodeInvalidRequest)
		expectDetail(t, "sin "+name, got, "field", name)
	}

	malformed := map[string]string{
		cloudcontract.HeaderServerID:    "22222222-2222-1222-8222-222222222222", // UUID versión 1
		cloudcontract.HeaderPublicKey:   client.PublicKey + "=",
		cloudcontract.HeaderChallengeID: "no-es-un-uuid",
		cloudcontract.HeaderPOSTime:     "2026-12-01 18:00:00",
		cloudcontract.HeaderSignature:   "firma+con/caracteres==",
	}
	for name, value := range malformed {
		call := status
		call.Change = func(request *http.Request) { request.Header.Set(name, value) }
		got := sendSigned(t, cloud, client, call)
		expectReply(t, name+" mal formado", got, http.StatusBadRequest, cloudcontract.CodeInvalidRequest)
		expectDetail(t, name+" mal formado", got, "field", name)
	}

	// Con el formato correcto, cualquier cambio después de firmar invalida la firma.
	call := status
	call.Change = func(request *http.Request) {
		request.Header.Set(cloudcontract.HeaderPOSTime, "2026-12-01T18:00:01.000000Z")
	}
	expectReply(t, "hora cambiada después de firmar", sendSigned(t, cloud, client, call),
		http.StatusUnauthorized, cloudcontract.CodeSignatureInvalid)

	batch := oneRoleBatch(t, "0f1e2d3c-4b5a-4697-8877-665544332211", 1, "7d9f3c1a-2b4e-4f6a-8c0d-1e2f3a4b5c6d")
	altered := bytes.Replace(batch, []byte("Mesero"), []byte("Cajero"), 1)
	got := sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/batches", Body: batch,
		Change: func(request *http.Request) {
			request.Body = io.NopCloser(bytes.NewReader(altered))
			request.ContentLength = int64(len(altered))
		},
	})
	expectReply(t, "cuerpo cambiado después de firmar", got, http.StatusUnauthorized, cloudcontract.CodeSignatureInvalid)

	// La compresión también va firmada: no se puede quitar ni poner el encabezado en el camino.
	got = sendSigned(t, cloud, client, signedCallOptions{
		Method: http.MethodPost, Route: "/batches", Body: gzipBytes(t, batch),
		Change: func(request *http.Request) { request.Header.Set("Content-Encoding", "gzip") },
	})
	expectReply(t, "Content-Encoding agregado después de firmar", got, http.StatusUnauthorized, cloudcontract.CodeSignatureInvalid)

	// La ruta se firma tal como se envía, con su consulta si la lleva.
	got = sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodGet, Route: "/status?x=1", SignedRoute: "/status"})
	expectReply(t, "consulta agregada después de firmar", got, http.StatusUnauthorized, cloudcontract.CodeSignatureInvalid)
	got = sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodGet, Route: "/status?x=1"})
	if got.Status != http.StatusOK {
		t.Errorf("una ruta con consulta, firmada con su consulta, debía aceptarse: %d %s", got.Status, got.Body)
	}

	// Una petición firmada para una ruta no sirve en otra.
	got = sendSigned(t, cloud, client, signedCallOptions{Method: http.MethodPost, Route: "/unlink", SignedRoute: "/status"})
	expectReply(t, "firma de otra ruta", got, http.StatusUnauthorized, cloudcontract.CodeSignatureInvalid)

	// Nada de lo anterior desvinculó a la instalación ni guardó un lote.
	if links := cloud.count("SELECT count(*) FROM core.links WHERE unlinked_at IS NULL"); links != 1 {
		t.Errorf("la vinculación debía seguir activa")
	}
	if stored := cloud.count("SELECT count(*) FROM ingest.batches"); stored != 0 {
		t.Errorf("no debía guardarse ningún lote y hay %d", stored)
	}
}

// TestRequestChallengeNeedsALink comprueba que un desafío «request» solo se le entregue a una
// instalación vinculada: así una instalación que ya no lo está se entera desde ese paso.
func TestRequestChallengeNeedsALink(t *testing.T) {
	cloud, owner, linked := linkedCloud(t, httpapi.Limits{})
	stranger := cloud.client("installation-fixture-b")

	got := send(t, challengeRequest(t, cloud, stranger, cloudcontract.PurposeRequest))
	expectReply(t, "desafío «request» sin vinculación", got, http.StatusForbidden, cloudcontract.CodeInstallationNotLinked)
	if got := send(t, challengeRequest(t, cloud, stranger, cloudcontract.PurposeLink)); got.Status != http.StatusOK {
		t.Errorf("un desafío «link» sí se entrega sin vinculación: %d %s", got.Status, got.Body)
	}
	if got := send(t, challengeRequest(t, cloud, linked, cloudcontract.PurposeRequest)); got.Status != http.StatusOK {
		t.Errorf("la instalación vinculada debía recibir su desafío: %d %s", got.Status, got.Body)
	}

	// Formato de la petición de desafío.
	got = send(t, challengeRequest(t, cloud, linked, "otro"))
	expectReply(t, "propósito desconocido", got, http.StatusBadRequest, cloudcontract.CodeInvalidRequest)
	expectDetail(t, "propósito desconocido", got, "field", "purpose")
	got = send(t, jsonRequest(t, cloud, "/challenges", map[string]any{"purpose": "link", "server_id": linked.ServerID}))
	expectReply(t, "sin llave pública", got, http.StatusBadRequest, cloudcontract.CodeInvalidRequest)
	expectDetail(t, "sin llave pública", got, "field", "installation_public_key")
	got = send(t, jsonRequest(t, cloud, "/challenges", []string{"no", "es", "un", "objeto"}))
	expectReply(t, "cuerpo que no es un objeto", got, http.StatusBadRequest, cloudcontract.CodeInvalidRequest)
	expectDetail(t, "cuerpo que no es un objeto", got, "field", "(cuerpo)")

	// Desvinculada por administración, se entera al pedir el desafío.
	if _, err := cloud.admin.Unlink(testContext(t), owner.BranchID, cloudcontract.UnlinkByAdmin); err != nil {
		t.Fatal(err)
	}
	got = send(t, challengeRequest(t, cloud, linked, cloudcontract.PurposeRequest))
	expectReply(t, "desafío «request» ya desvinculada", got, http.StatusForbidden, cloudcontract.CodeInstallationUnlinked)
	expectDetail(t, "desafío «request» ya desvinculada", got, "reason", cloudcontract.UnlinkByAdmin)
}
