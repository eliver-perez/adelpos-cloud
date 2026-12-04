package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
)

// Pruebas de concurrencia: varias peticiones iguales al mismo tiempo. La nube debe quedar
// igual que si hubieran llegado una tras otra.

// parallel es cuántas peticiones simultáneas lanza cada prueba.
const parallel = 12

// signedRequest arma una petición firmada con un desafío ya pedido, para poder enviarla
// varias veces. El cliente de referencia pide un desafío nuevo en cada llamada; aquí se
// reutiliza a propósito.
func signedRequest(t testing.TB, cloud *testCloud, client *installationClient, challenge *cloudcontract.Challenge,
	method string, route string, body []byte) *http.Request {
	t.Helper()
	posTime := cloudcontract.FormatInstant(cloud.clock.Now())
	signature, err := client.Sign(cloudcontract.RequestMessage(cloudcontract.SignedRequest{
		Environment:           cloud.vectors.Environment,
		Host:                  cloud.vectors.Host,
		Method:                method,
		Path:                  "/api/v1" + route,
		ChallengeID:           challenge.ChallengeID,
		Nonce:                 challenge.Nonce,
		ServerID:              client.ServerID,
		InstallationPublicKey: client.PublicKey,
		POSTime:               posTime,
		Body:                  body,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(context.Background(), method, cloud.server.URL+"/api/v1"+route, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set(cloudcontract.HeaderServerID, client.ServerID)
	request.Header.Set(cloudcontract.HeaderPublicKey, client.PublicKey)
	request.Header.Set(cloudcontract.HeaderChallengeID, challenge.ChallengeID)
	request.Header.Set(cloudcontract.HeaderPOSTime, posTime)
	request.Header.Set(cloudcontract.HeaderSignature, cloudcontract.EncodeBase64URL(signature))
	return request
}

// outcome es el resultado de una petición simultánea: su estado HTTP y su código de error.
type outcome struct {
	Status int
	Code   string
	Body   []byte
}

// do envía una petición y devuelve su resultado.
func do(request *http.Request) (outcome, error) {
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return outcome{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return outcome{}, err
	}
	return outcome{Status: response.StatusCode, Code: errorCodeOf(body), Body: body}, nil
}

// together ejecuta work en varias rutinas que arrancan al mismo tiempo y junta los
// resultados.
func together(t testing.TB, count int, work func(position int) (outcome, error)) []outcome {
	t.Helper()
	var (
		group   sync.WaitGroup
		start   = make(chan struct{})
		results = make([]outcome, count)
		errs    = make([]error, count)
	)
	for position := 0; position < count; position++ {
		group.Add(1)
		go func(position int) {
			defer group.Done()
			<-start
			results[position], errs[position] = work(position)
		}(position)
	}
	close(start)
	group.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatalf("una petición simultánea no llegó a la nube: %v", err)
		}
	}
	return results
}

// tally cuenta los resultados por «estado código».
func tally(results []outcome) map[string]int {
	counts := map[string]int{}
	for _, result := range results {
		counts[fmt.Sprintf("%d %s", result.Status, result.Code)]++
	}
	return counts
}

// TestChallengeIsUsedOnlyOnce envía la misma petición firmada, con el mismo desafío, muchas
// veces a la vez: solo una pasa. Es lo que impide repetir una petición capturada.
func TestChallengeIsUsedOnlyOnce(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	ctx := testContext(t)

	for round := 0; round < 5; round++ {
		challenge, err := client.RequestChallenge(ctx, cloudcontract.PurposeRequest)
		if err != nil {
			t.Fatal(err)
		}
		results := together(t, parallel, func(int) (outcome, error) {
			return do(signedRequest(t, cloud, client, challenge, http.MethodGet, "/status", nil))
		})
		counts := tally(results)
		if counts["200 "] != 1 || counts["401 challenge_invalid"] != parallel-1 {
			t.Fatalf("ronda %d: con un mismo desafío debía pasar una sola petición: %v", round, counts)
		}
	}

	// Un desafío ya usado tampoco sirve después, en una petición aparte.
	challenge, err := client.RequestChallenge(ctx, cloudcontract.PurposeRequest)
	if err != nil {
		t.Fatal(err)
	}
	for attempt, want := range []string{"200 ", "401 challenge_invalid", "401 challenge_invalid"} {
		result, err := do(signedRequest(t, cloud, client, challenge, http.MethodGet, "/status", nil))
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%d %s", result.Status, result.Code); got != want {
			t.Errorf("uso %d del mismo desafío: respondió %q, esperado %q", attempt+1, got, want)
		}
	}
}

// TestChallengeBelongsToItsInstallationAndPurpose comprueba que un desafío solo sirve para
// la instalación y el propósito con que se pidió, y que vence a los cinco minutos.
func TestChallengeBelongsToItsInstallationAndPurpose(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	ctx := testContext(t)

	// Un desafío «link» no sirve para una petición firmada.
	linkChallenge, err := client.RequestChallenge(ctx, cloudcontract.PurposeLink)
	if err != nil {
		t.Fatal(err)
	}
	result, err := do(signedRequest(t, cloud, client, linkChallenge, http.MethodGet, "/status", nil))
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != 401 || result.Code != cloudcontract.CodeChallengeInvalid {
		t.Errorf("un desafío «link» en una petición firmada respondió %d %s", result.Status, result.Code)
	}

	// Un desafío vencido no sirve: dura cinco minutos.
	expired, err := client.RequestChallenge(ctx, cloudcontract.PurposeRequest)
	if err != nil {
		t.Fatal(err)
	}
	cloud.clock.Advance(5 * 60 * 1e9)
	result, err = do(signedRequest(t, cloud, client, expired, http.MethodGet, "/status", nil))
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != 401 || result.Code != cloudcontract.CodeChallengeInvalid {
		t.Errorf("un desafío vencido respondió %d %s", result.Status, result.Code)
	}

	// Una firma sobre otro contenido no pasa, y aun así el desafío queda gastado.
	fresh, err := client.RequestChallenge(ctx, cloudcontract.PurposeRequest)
	if err != nil {
		t.Fatal(err)
	}
	tampered := signedRequest(t, cloud, client, fresh, http.MethodPost, "/unlink", []byte("{}"))
	tampered.Body = io.NopCloser(bytes.NewReader([]byte(`{"x":1}`)))
	tampered.ContentLength = int64(len(`{"x":1}`))
	result, err = do(tampered)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != 401 || result.Code != cloudcontract.CodeSignatureInvalid {
		t.Errorf("un cuerpo alterado respondió %d %s, esperado 401 signature_invalid", result.Status, result.Code)
	}
	result, err = do(signedRequest(t, cloud, client, fresh, http.MethodGet, "/status", nil))
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != 401 || result.Code != cloudcontract.CodeChallengeInvalid {
		t.Errorf("el desafío de una petición con firma inválida debía quedar gastado: respondió %d %s", result.Status, result.Code)
	}
	if active := cloud.count("SELECT count(*) FROM core.links WHERE unlinked_at IS NULL"); active != 1 {
		t.Errorf("la petición alterada no debía desvincular nada: hay %d vinculaciones activas", active)
	}
}

// TestSameBatchSentAtOnce envía el mismo lote muchas veces a la vez (un reintento que se
// cruza con el envío original): se aplica una sola vez y los demás responden «duplicate».
func TestSameBatchSentAtOnce(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	ctx := testContext(t)

	records := make([]map[string]any, 200)
	for position := range records {
		records[position] = roleRecord(fmt.Sprintf("dddddddd-0000-4000-8000-%012d", position+1), 1, "Mesero")
	}
	body := batchBody(t, "eeeeeeee-0000-4000-8000-000000000001", testEpoch, "live", 1, nil, records)

	results := together(t, parallel, func(int) (outcome, error) {
		_, err := client.SendBatch(ctx, body, false)
		if err != nil && apiError(err) == nil {
			return outcome{}, err
		}
		if rejected := apiError(err); rejected != nil {
			return outcome{Status: rejected.Status, Code: rejected.Code}, nil
		}
		return outcome{Status: 200}, nil
	})
	if counts := tally(results); counts["200 "] != parallel {
		t.Fatalf("todos los envíos del mismo lote debían responder 200: %v", counts)
	}
	if stored := cloud.count("SELECT count(*) FROM ingest.batches"); stored != 1 {
		t.Errorf("el lote quedó guardado %d veces", stored)
	}
	if stored := cloud.count("SELECT count(*) FROM facts.records"); stored != int64(len(records)) {
		t.Errorf("quedaron %d registros, se esperaban %d", stored, len(records))
	}
	if last := cloud.count("SELECT last_sequence FROM ingest.streams WHERE stream = 'live'"); last != 1 {
		t.Errorf("la última secuencia quedó en %d", last)
	}
}

// TestSameBatchSentAtOnceReportsOneOriginal repite la prueba anterior leyendo las
// respuestas completas: exactamente una dice «duplicate: false» y trae los registros como
// aplicados; las demás dicen «duplicate: true» con las mismas cuentas.
func TestSameBatchSentAtOnceReportsOneOriginal(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	ctx := testContext(t)
	body := batchBody(t, "eeeeeeee-0000-4000-8000-000000000002", testEpoch, "live", 1, nil,
		[]map[string]any{roleRecord("dddddddd-0000-4000-8000-000000000001", 1, "Mesero")})

	// Cada envío necesita su propio desafío; se piden antes para que las peticiones del
	// lote salgan de verdad al mismo tiempo.
	requests := make([]*http.Request, parallel)
	for position := range requests {
		challenge, err := client.RequestChallenge(ctx, cloudcontract.PurposeRequest)
		if err != nil {
			t.Fatal(err)
		}
		requests[position] = signedRequest(t, cloud, client, challenge, http.MethodPost, "/batches", body)
	}
	results := together(t, parallel, func(position int) (outcome, error) { return do(requests[position]) })

	originals, duplicates := 0, 0
	for _, result := range results {
		if result.Status != 200 {
			t.Fatalf("un envío del mismo lote respondió %d %s", result.Status, result.Code)
		}
		var response cloudcontract.BatchResponse
		if err := json.Unmarshal(result.Body, &response); err != nil {
			t.Fatal(err)
		}
		if response.Records.Applied != 1 || response.AcceptedSequence != 1 {
			t.Errorf("respuesta inesperada: %+v", response)
		}
		if response.Duplicate {
			duplicates++
		} else {
			originals++
		}
	}
	if originals != 1 || duplicates != parallel-1 {
		t.Errorf("hubo %d respuestas originales y %d repetidas; se esperaba 1 y %d", originals, duplicates, parallel-1)
	}
}

// TestDifferentBatchesWithTheSameSequence envía a la vez lotes distintos con la misma
// secuencia: la nube acepta uno solo y rechaza los demás con «sequence_conflict», sin
// mezclar los registros de unos y otros.
func TestDifferentBatchesWithTheSameSequence(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	ctx := testContext(t)

	const perBatch = 50
	requests := make([]*http.Request, parallel)
	for position := range requests {
		records := make([]map[string]any, perBatch)
		for index := range records {
			// Cada lote trae sus propios registros, marcados con el número del lote.
			records[index] = roleRecord(fmt.Sprintf("dddddddd-%04d-4000-8000-%012d", position, index+1), 1, fmt.Sprintf("lote-%d", position))
		}
		body := batchBody(t, fmt.Sprintf("eeeeeeee-0000-4000-8000-%012d", position+100), testEpoch, "live", 1, nil, records)
		challenge, err := client.RequestChallenge(ctx, cloudcontract.PurposeRequest)
		if err != nil {
			t.Fatal(err)
		}
		requests[position] = signedRequest(t, cloud, client, challenge, http.MethodPost, "/batches", body)
	}
	results := together(t, parallel, func(position int) (outcome, error) { return do(requests[position]) })

	counts := tally(results)
	if counts["200 "] != 1 || counts["409 sequence_conflict"] != parallel-1 {
		t.Fatalf("debía aceptarse un solo lote y rechazarse los demás con sequence_conflict: %v", counts)
	}
	if stored := cloud.count("SELECT count(*) FROM ingest.batches"); stored != 1 {
		t.Errorf("quedaron guardados %d lotes", stored)
	}
	if stored := cloud.count("SELECT count(*) FROM facts.records"); stored != perBatch {
		t.Errorf("quedaron %d registros, se esperaban los %d del lote aceptado", stored, perBatch)
	}
	if names := cloud.count("SELECT count(DISTINCT data->>'name') FROM facts.records"); names != 1 {
		t.Errorf("los registros guardados vienen de %d lotes distintos", names)
	}
	// Los rechazos dejan una sola alerta, con las veces que ocurrió.
	if alerts := cloud.alertCount("sequence_conflict"); alerts != 1 {
		t.Errorf("hay %d alertas «sequence_conflict», se esperaba 1", alerts)
	}
	if occurrences := cloud.count("SELECT occurrences FROM ops.alerts WHERE type = 'sequence_conflict'"); occurrences != parallel-1 {
		t.Errorf("la alerta cuenta %d ocurrencias, se esperaban %d", occurrences, parallel-1)
	}
}

// TestSameLinkCodeUsedAtOnce usa la misma clave de conexión muchas veces a la vez: es de un
// solo uso, así que solo una vinculación pasa.
func TestSameLinkCodeUsedAtOnce(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	ctx := testContext(t)
	owner := cloud.createTenant("Restaurante de Pruebas, S.A. de C.V.", cloudLicenseID)
	code, err := cloud.admin.GenerateLinkCode(ctx, owner.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	client := cloud.client("installation-fixture-a")
	license := cloud.vectors.licenseJWS(t, "cloud-by-plan")

	results := together(t, parallel, func(int) (outcome, error) {
		_, err := client.Link(ctx, code.Code, license, "0.19.0")
		if err != nil && apiError(err) == nil {
			return outcome{}, err
		}
		if rejected := apiError(err); rejected != nil {
			return outcome{Status: rejected.Status, Code: rejected.Code}, nil
		}
		return outcome{Status: 200}, nil
	})
	counts := tally(results)
	if counts["200 "] != 1 || counts["422 link_code_invalid"] != parallel-1 {
		t.Fatalf("con una misma clave debía pasar una sola vinculación: %v", counts)
	}
	if links := cloud.count("SELECT count(*) FROM core.links"); links != 1 {
		t.Errorf("quedaron %d vinculaciones", links)
	}
	if used := cloud.count("SELECT count(*) FROM core.link_codes WHERE used_at IS NOT NULL"); used != 1 {
		t.Errorf("la clave quedó usada %d veces", used)
	}
}

// TestTwoInstallationsLinkToTheSameBranchAtOnce vincula dos instalaciones distintas a la
// misma sucursal al mismo tiempo, cada una con su clave: al final hay una sola vinculación
// activa, sin importar cuál haya ganado.
func TestTwoInstallationsLinkToTheSameBranchAtOnce(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	ctx := testContext(t)
	// La licencia …0012 de los vectores existe para las dos instalaciones (una transferencia).
	owner := cloud.createTenant("Restaurante de Pruebas, S.A. de C.V.", "10000000-0000-4000-8000-000000000012")

	type attempt struct {
		client  *installationClient
		license string
		code    string
	}
	attempts := []attempt{
		{client: cloud.client("installation-fixture-a"), license: cloud.vectors.licenseJWS(t, "self-service-transfer-before")},
		{client: cloud.client("installation-fixture-b"), license: cloud.vectors.licenseJWS(t, "self-service-transfer-new")},
	}
	for position := range attempts {
		code, err := cloud.admin.GenerateLinkCode(ctx, owner.BranchID)
		if err != nil {
			t.Fatal(err)
		}
		attempts[position].code = code.Code
	}

	results := together(t, len(attempts), func(position int) (outcome, error) {
		current := attempts[position]
		_, err := current.client.Link(ctx, current.code, current.license, "0.19.0")
		if err != nil && apiError(err) == nil {
			return outcome{}, err
		}
		if rejected := apiError(err); rejected != nil {
			return outcome{Status: rejected.Status, Code: rejected.Code}, nil
		}
		return outcome{Status: 200}, nil
	})
	// La instalación B trae la revisión 3; si B gana primero, la revisión 1 de A se rechaza
	// por vieja («license_invalid»). Si A gana primero, B la reemplaza. Las dos salidas son
	// correctas; lo que nunca puede pasar es que queden dos vinculaciones activas.
	for position, result := range results {
		if result.Status != 200 && !(position == 0 && result.Code == cloudcontract.CodeLicenseInvalid) {
			t.Errorf("la instalación %d respondió %d %s", position, result.Status, result.Code)
		}
	}
	if active := cloud.count("SELECT count(*) FROM core.links WHERE unlinked_at IS NULL"); active != 1 {
		t.Errorf("la sucursal quedó con %d vinculaciones activas", active)
	}
	var activeServer string
	if err := cloud.database.Owner.QueryRow(ctx, "SELECT server_id::text FROM core.links WHERE unlinked_at IS NULL").Scan(&activeServer); err != nil {
		t.Fatal(err)
	}
	if cloud.installationName(activeServer) != "installation-fixture-b" {
		t.Errorf("la vinculación activa debía ser la de la licencia más reciente (instalación B) y es de %s", cloud.installationName(activeServer))
	}
}
