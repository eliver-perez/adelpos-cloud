package integration

// La conexión automática (contrato 1.1.0): cada comprobación de la tabla, la consulta en cada
// caso, el reemplazo de computadora con aprobación, la bandera «Conexión automática», que la
// firma de una ruta no sirva en la otra y los límites de intentos.

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/devlicense"
	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
)

// Licencias propias de estas pruebas. Cada una tiene su license_id.
const (
	autoLicenseMain  = cloudLicenseID // la de la licencia «cloud-by-plan» de los vectores
	autoLicenseOther = "10000000-0000-4000-8000-000000000a02"
	autoLicenseNone  = "10000000-0000-4000-8000-000000000a03"
)

// thirdInstallation arma una tercera instalación, que no está en los vectores, con una
// semilla fija.
func (cloud *testCloud) thirdInstallation() *installationClient {
	cloud.t.Helper()
	seed := sha256.Sum256([]byte("installation-fixture-c de las pruebas de conexión automática"))
	private := ed25519.NewKeyFromSeed(seed[:])
	public := cloudcontract.EncodeBase64URL(private.Public().(ed25519.PublicKey))
	return cloud.newClient("77777777-7777-4777-8777-777777777777", public, private)
}

// devLicense firma una licencia de desarrollo para un cliente, con o sin «cloud», con su
// número de revisión. Como en una transferencia real, la instalación que llega después a un
// license_id trae una revisión mayor que la que la nube ya guardó.
func (cloud *testCloud) devLicense(client *installationClient, licenseID string, withCloud bool, revision int64) string {
	cloud.t.Helper()
	now := cloud.clock.Now()
	options := devlicense.Options{
		LicenseID:    licenseID,
		ActivationID: "30000000-0000-4000-8000-" + licenseID[len(licenseID)-12:],
		ServerID:     client.ServerID,
		PublicKey:    client.PublicKey,
		Revision:     revision,
		IssuedAt:     now.Add(-24 * time.Hour),
		ExpiresAt:    now.Add(60 * 24 * time.Hour),
	}
	if withCloud {
		options.Cloud = true
		options.CloudUntil = now.Add(30 * 24 * time.Hour)
		options.CloudGraceDays = 5
	}
	license, err := devlicense.Sign(options)
	if err != nil {
		cloud.t.Fatalf("no se pudo firmar la licencia de desarrollo: %v", err)
	}
	return license
}

// autoCloud arma una nube con una cuenta y una sucursal registrada con la licencia
// «cloud-by-plan» de la instalación A, sin nada vinculado.
func autoCloud(t *testing.T, limits httpapi.Limits) (*testCloud, tenant, *installationClient, string) {
	t.Helper()
	cloud := newCloud(t, mustInstant(t, startTime), limits)
	owner := cloud.createTenant("Restaurante de Pruebas, S.A. de C.V.", autoLicenseMain)
	return cloud, owner, cloud.client("installation-fixture-a"), cloud.vectors.licenseJWS(t, "cloud-by-plan")
}

// autoRoute son los datos de una de las dos rutas.
type autoRoute struct {
	path    string
	message func(cloudcontract.AutoLinkProof) []byte
}

var (
	routeCheck = autoRoute{"/api/v1/links/auto/check", cloudcontract.AutoLinkCheckMessage}
	routeLink  = autoRoute{"/api/v1/links/auto", cloudcontract.AutoLinkMessage}
)

// autoCall hace una llamada a mano a una ruta de la conexión automática: pide un desafío
// «link», firma con signedAs (que puede ser el mensaje de otra ruta) y envía el cuerpo, al
// que mutate puede cambiarle algo. Devuelve el estado HTTP y el cuerpo de la respuesta.
func (cloud *testCloud) autoCall(client *installationClient, route autoRoute, signedAs autoRoute, licenseJWS string,
	mutate func(body map[string]any)) (int, map[string]any) {
	cloud.t.Helper()
	ctx := testContext(cloud.t)
	challenge, err := client.RequestChallenge(ctx, cloudcontract.PurposeLink)
	if err != nil {
		cloud.t.Fatalf("no se pudo pedir el desafío: %v", err)
	}
	posTime := cloudcontract.FormatInstant(cloud.clock.Now())
	signature, err := client.Sign(signedAs.message(cloudcontract.AutoLinkProof{
		Environment:           cloud.vectors.Environment,
		Host:                  cloud.vectors.Host,
		ChallengeID:           challenge.ChallengeID,
		Nonce:                 challenge.Nonce,
		ServerID:              client.ServerID,
		InstallationPublicKey: client.PublicKey,
		LicenseJWS:            licenseJWS,
		POSTime:               posTime,
	}))
	if err != nil {
		cloud.t.Fatal(err)
	}
	body := map[string]any{
		"server_id":               client.ServerID,
		"installation_public_key": client.PublicKey,
		"license_jws":             licenseJWS,
		"app_version":             "0.20.0",
		"pos_time":                posTime,
		"challenge_id":            challenge.ChallengeID,
		"proof":                   cloudcontract.EncodeBase64URL(signature),
	}
	if mutate != nil {
		mutate(body)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		cloud.t.Fatal(err)
	}
	response, err := http.Post(cloud.server.URL+route.path, "application/json", bytes.NewReader(raw))
	if err != nil {
		cloud.t.Fatalf("la llamada a %s falló: %v", route.path, err)
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		cloud.t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(answer, &decoded); err != nil {
		cloud.t.Fatalf("la respuesta de %s no es JSON: %s", route.path, answer)
	}
	return response.StatusCode, decoded
}

// autoErrorCode devuelve el código de error de una respuesta de error ya decodificada.
func autoErrorCode(body map[string]any) string {
	detail, _ := body["error"].(map[string]any)
	code, _ := detail["code"].(string)
	return code
}

// expectCheck consulta con el cliente de referencia y compara el resultado y, si es
// «rejected», el código del error.
func (cloud *testCloud) expectCheck(client *installationClient, licenseJWS string, result string, code string) *cloudcontract.AutoLinkCheckResponse {
	cloud.t.Helper()
	response, err := client.AutoLinkCheck(testContext(cloud.t), licenseJWS, "0.20.0")
	if err != nil {
		cloud.t.Fatalf("la consulta falló: %v", err)
	}
	gotCode := ""
	if response.Error != nil {
		gotCode = response.Error.Code
	}
	if response.Result != result || gotCode != code {
		cloud.t.Errorf("la consulta dio %s/%s y se esperaba %s/%s", response.Result, gotCode, result, code)
	}
	if (response.Result == cloudcontract.AutoLinkRejected) != (response.Link == nil) {
		cloud.t.Errorf("«link» debe venir solo con ready o already_linked: %+v", response)
	}
	return response
}

// expectAutoError vincula en automático con el cliente de referencia y espera un error.
func (cloud *testCloud) expectAutoError(client *installationClient, licenseJWS string, status int, code string) *cloudcontract.APIError {
	cloud.t.Helper()
	_, err := client.AutoLink(testContext(cloud.t), licenseJWS, "0.20.0")
	rejected := apiError(err)
	if rejected == nil || rejected.Status != status || rejected.Code != code {
		cloud.t.Fatalf("vincular en automático debía responder %d %s y dio: %v", status, code, err)
	}
	return rejected
}

// TestAutoLinkChecks recorre la tabla de comprobaciones del contrato: para cada una, la
// vinculación falla con su código y la consulta responde 200 con ese mismo error (de la 4 en
// adelante) o falla igual (de la 1 a la 3).
func TestAutoLinkChecks(t *testing.T) {
	cloud, owner, clientA, licenseA := autoCloud(t, httpapi.Limits{})
	ctx := testContext(t)

	// 1. El formato de los campos: la consulta y la vinculación responden invalid_request.
	for _, route := range []autoRoute{routeCheck, routeLink} {
		status, body := cloud.autoCall(clientA, route, route, licenseA, func(body map[string]any) { delete(body, "license_jws") })
		if status != 400 || autoErrorCode(body) != cloudcontract.CodeInvalidRequest {
			t.Errorf("%s sin license_jws: %d %v", route.path, status, body)
		}
	}
	// Un campo de más no es un error de formato: se ignora, como en todo el contrato.
	status, body := cloud.autoCall(clientA, routeCheck, routeCheck, licenseA, func(body map[string]any) { body["link_code"] = 7 })
	if status != 200 {
		t.Errorf("la consulta con un campo de más: %d %v", status, body)
	}

	// 2. El desafío: uno que la nube nunca entregó.
	for _, route := range []autoRoute{routeCheck, routeLink} {
		status, body := cloud.autoCall(clientA, route, route, licenseA, func(body map[string]any) {
			body["challenge_id"] = "0f0f0f0f-0000-4000-8000-000000000001"
		})
		if status != 401 || autoErrorCode(body) != cloudcontract.CodeChallengeInvalid {
			t.Errorf("%s con un desafío inventado: %d %v", route.path, status, body)
		}
	}

	// 3. La prueba de posesión: firmada por otra llave.
	clientB := cloud.client("installation-fixture-b")
	for _, route := range []autoRoute{routeCheck, routeLink} {
		status, body := cloud.autoCall(clientA, route, route, licenseA, func(body map[string]any) {
			body["proof"] = cloudcontract.Sign(ed25519.NewKeyFromSeed(make([]byte, 32)), []byte("otra cosa"))
		})
		if status != 401 || autoErrorCode(body) != cloudcontract.CodeSignatureInvalid {
			t.Errorf("%s con otra firma: %d %v", route.path, status, body)
		}
	}

	// 4. La licencia no es de este par: la de A presentada por B.
	cloud.expectCheck(clientB, licenseA, cloudcontract.AutoLinkRejected, cloudcontract.CodeLicenseInvalid)
	rejected := cloud.expectAutoError(clientB, licenseA, 422, cloudcontract.CodeLicenseInvalid)
	if rejected.Details["reason"] != "other_installation" {
		t.Errorf("license_invalid debía traer el motivo other_installation: %v", rejected.Details)
	}

	// 4. Una revisión anterior a la guardada (stale_revision): la nube ya tiene la revisión 2
	//    del license_id de la sucursal.
	cloud.exec(`INSERT INTO core.licenses (license_id, account_id, branch_id, jws, revision, sha256, server_id,
		installation_public_key, cloud_active, cloud_reason, evaluated_at, accepted_at)
		VALUES ($1, $2, $3, 'x.y.z', 2, repeat('a', 64), $4, $5, true, 'active', now(), now())`,
		autoLicenseMain, owner.AccountID, owner.BranchID, clientA.ServerID, clientA.PublicKey)
	response := cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkRejected, cloudcontract.CodeLicenseInvalid)
	if response.Error.Details["reason"] != "stale_revision" || response.Cloud != nil {
		t.Errorf("con una revisión vieja la consulta debía decir stale_revision y sin objeto cloud: %+v", response)
	}
	cloud.exec("DELETE FROM core.licenses")

	// 5. La licencia no trae «cloud»: aquí sí se exige, con el objeto cloud en los detalles.
	noCloud := cloud.devLicense(clientA, autoLicenseNone, false, 1)
	cloud.createTenant("Sin Cloud", autoLicenseNone)
	response = cloud.expectCheck(clientA, noCloud, cloudcontract.AutoLinkRejected, cloudcontract.CodeCloudInactive)
	if response.Cloud == nil || response.Cloud.Active || response.Cloud.Reason != "not_in_features" {
		t.Errorf("la consulta debía traer el objeto cloud inactivo: %+v", response.Cloud)
	}
	rejected = cloud.expectAutoError(clientA, noCloud, 403, cloudcontract.CodeCloudInactive)
	if rejected.Details["reason"] != "not_in_features" || rejected.Details["license_id"] != autoLicenseNone {
		t.Errorf("cloud_inactive debía traer los datos del objeto cloud: %v", rejected.Details)
	}

	// 6. No hay sucursal con ese license_id.
	unknown := cloud.devLicense(clientA, autoLicenseOther, true, 1)
	cloud.expectCheck(clientA, unknown, cloudcontract.AutoLinkRejected, cloudcontract.CodeBranchNotReady)
	rejected = cloud.expectAutoError(clientA, unknown, 404, cloudcontract.CodeBranchNotReady)
	if rejected.Message == "" || rejected.Retryable {
		t.Errorf("branch_not_ready debía traer su texto y no ser reintentable: %+v", rejected)
	}

	// 6. La sucursal está suspendida, o su cuenta.
	cloud.exec("UPDATE core.branches SET status = 'suspended' WHERE id = $1", owner.BranchID)
	cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkRejected, cloudcontract.CodeBranchNotReady)
	cloud.expectAutoError(clientA, licenseA, 404, cloudcontract.CodeBranchNotReady)
	cloud.exec("UPDATE core.branches SET status = 'active' WHERE id = $1", owner.BranchID)
	if _, _, err := cloud.admin.SetAccountStatus(ctx, owner.AccountID, true); err != nil {
		t.Fatal(err)
	}
	cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkRejected, cloudcontract.CodeBranchNotReady)
	cloud.expectAutoError(clientA, licenseA, 404, cloudcontract.CodeBranchNotReady)
	if _, _, err := cloud.admin.SetAccountStatus(ctx, owner.AccountID, false); err != nil {
		t.Fatal(err)
	}

	// 7. La conexión automática está apagada en la sucursal.
	if _, err := cloud.admin.SetAutoLink(ctx, owner.BranchID, false); err != nil {
		t.Fatal(err)
	}
	cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkRejected, cloudcontract.CodeAutoLinkDisabled)
	cloud.expectAutoError(clientA, licenseA, 409, cloudcontract.CodeAutoLinkDisabled)
	if _, err := cloud.admin.SetAutoLink(ctx, owner.BranchID, true); err != nil {
		t.Fatal(err)
	}

	// 8. El par ya está vinculado en otra sucursal: A se vincula con clave a otra sucursal y
	//    después presenta la licencia de la primera.
	otherBranch := cloud.createTenant("Otra Cuenta", autoLicenseOther)
	cloud.link(clientA, otherBranch.BranchID, unknown)
	cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkRejected, cloudcontract.CodeInstallationLinkedElsewhere)
	cloud.expectAutoError(clientA, licenseA, 409, cloudcontract.CodeInstallationLinkedElsewhere)
	if _, err := clientA.Unlink(ctx); err != nil {
		t.Fatal(err)
	}

	// 9. La sucursal ya tiene otra instalación (B, con una licencia del mismo license_id).
	//    A trae ahora la revisión 2 de ese license_id, como después de una transferencia.
	licenseB := cloud.devLicense(clientB, autoLicenseMain, true, 1)
	cloud.link(clientB, owner.BranchID, licenseB)
	licenseA2 := cloud.devLicense(clientA, autoLicenseMain, true, 2)
	cloud.expectCheck(clientA, licenseA2, cloudcontract.AutoLinkRejected, cloudcontract.CodeReplacementPendingApproval)
	cloud.expectAutoError(clientA, licenseA2, 409, cloudcontract.CodeReplacementPendingApproval)

	// Todo cuadra para B, que ya está vinculado: already_linked, y vincular conserva.
	check := cloud.expectCheck(clientB, licenseB, cloudcontract.AutoLinkAlreadyLinked, "")
	if check.Link.BranchName != "Centro" || check.Link.AccountName != "Restaurante de Pruebas, S.A. de C.V." || check.Link.ReplacesInstallation {
		t.Errorf("already_linked debía traer la sucursal sin reemplazo: %+v", check.Link)
	}
	if check.Cloud == nil || !check.Cloud.Active || check.Cloud.LicenseID != autoLicenseMain {
		t.Errorf("la consulta debía traer el objeto cloud de la licencia: %+v", check.Cloud)
	}
}

// TestAutoLinkSuccess vincula en automático una sucursal vacía: la respuesta es la de
// vincular con clave, la bitácora y la alerta dicen que fue automática, y una segunda
// llamada del mismo par conserva la vinculación con su época y sus secuencias.
func TestAutoLinkSuccess(t *testing.T) {
	cloud, owner, clientA, licenseA := autoCloud(t, httpapi.Limits{})
	ctx := testContext(t)

	check := cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkReady, "")
	if check.Link.BranchName != "Centro" || check.Link.ReplacesInstallation {
		t.Errorf("ready debía traer la sucursal sin reemplazo: %+v", check.Link)
	}
	// La consulta no escribe nada (más que gastar su desafío).
	if links := cloud.count("SELECT count(*) FROM core.links"); links != 0 {
		t.Fatalf("la consulta vinculó: %d vinculaciones", links)
	}
	if written := cloud.count("SELECT count(*) FROM core.licenses") + cloud.count("SELECT count(*) FROM ops.alerts") +
		cloud.count("SELECT count(*) FROM core.link_replacements"); written != 0 {
		t.Fatalf("la consulta escribió %d renglones", written)
	}
	audited := cloud.count("SELECT count(*) FROM ops.audit")

	response, err := clientA.AutoLink(ctx, licenseA, "0.20.0")
	if err != nil {
		t.Fatalf("la vinculación automática falló: %v", err)
	}
	if response.Link.BranchName != "Centro" || !response.Cloud.Active || response.Data.Epoch != nil {
		t.Errorf("la respuesta no es la de una vinculación nueva: %+v", response)
	}
	if method := cloud.count("SELECT count(*) FROM ops.audit WHERE action = 'link.create' AND detail->>'method' = 'auto'"); method != 1 {
		t.Errorf("la bitácora debía decir que la vinculación fue automática")
	}
	if alerts := cloud.count("SELECT count(*) FROM ops.alerts WHERE type = 'link_created' AND detail->>'method' = 'auto'"); alerts != 1 {
		t.Errorf("la alerta link_created debía decir que fue automática")
	}
	if cloud.count("SELECT count(*) FROM ops.audit") <= audited {
		t.Error("la vinculación no dejó nada en la bitácora")
	}

	// Envía un lote y vuelve a llamar: conserva la vinculación, su época y su secuencia.
	body := batchBody(t, "bbbbbbbb-0000-4000-8000-000000000001", testEpoch, "live", 1, nil,
		[]map[string]any{roleRecord("aaaaaaaa-0000-4000-8000-000000000001", 1, "Mesero")})
	if _, err := clientA.SendBatch(ctx, body, false); err != nil {
		t.Fatalf("el lote se rechazó: %v", err)
	}
	again, err := clientA.AutoLink(ctx, licenseA, "0.20.1")
	if err != nil {
		t.Fatalf("la segunda vinculación falló: %v", err)
	}
	if again.Link.LinkID != response.Link.LinkID || again.Data.Epoch == nil || again.Data.Streams.Live.LastSequence != 1 {
		t.Errorf("la segunda llamada debía conservar la vinculación: %+v", again)
	}
	if kept := cloud.count("SELECT count(*) FROM ops.audit WHERE action = 'link.keep' AND detail->>'method' = 'auto'"); kept != 1 {
		t.Errorf("la bitácora debía anotar que se conservó la vinculación")
	}
	if total := cloud.count("SELECT count(*) FROM core.links WHERE branch_id = $1", owner.BranchID); total != 1 {
		t.Errorf("debía haber una sola vinculación y hay %d", total)
	}
}

// TestAutoLinkReplacement recorre el reemplazo de computadora: sin aprobación, aprobado,
// rechazado, con la aprobación vencida y con la aprobación de otro par.
func TestAutoLinkReplacement(t *testing.T) {
	cloud, owner, clientA, licenseA := autoCloud(t, httpapi.Limits{})
	ctx := testContext(t)
	cloud.admin.ReplacementApprovalTTL = 7 * 24 * time.Hour

	// B está vinculado con clave a la sucursal, con la revisión 1 del license_id. Las demás
	// instalaciones traen revisiones mayores, como después de cada transferencia.
	clientB := cloud.client("installation-fixture-b")
	licenseB := cloud.devLicense(clientB, autoLicenseMain, true, 1)
	linkB := cloud.link(clientB, owner.BranchID, licenseB)
	licenseA = cloud.devLicense(clientA, autoLicenseMain, true, 2)

	// Sin aprobación: 409, una solicitud pendiente y una sola alerta aunque llame dos veces.
	cloud.expectAutoError(clientA, licenseA, 409, cloudcontract.CodeReplacementPendingApproval)
	cloud.expectAutoError(clientA, licenseA, 409, cloudcontract.CodeReplacementPendingApproval)
	var requestID string
	var requests int64
	err := cloud.database.Owner.QueryRow(ctx,
		"SELECT id::text, requests FROM core.link_replacements WHERE status = 'pending' AND server_id = $1",
		clientA.ServerID).Scan(&requestID, &requests)
	if err != nil || requests != 2 {
		t.Fatalf("debía quedar una solicitud pendiente con dos llamadas: %v (%d)", err, requests)
	}
	var occurrences int64
	err = cloud.database.Owner.QueryRow(ctx,
		"SELECT occurrences FROM ops.alerts WHERE type = 'link_replacement_requested'").Scan(&occurrences)
	if err != nil || occurrences != 2 {
		t.Fatalf("debía haber una sola alerta con dos ocurrencias: %v (%d)", err, occurrences)
	}
	// B sigue vinculado: la conexión automática nunca reemplaza sola.
	if _, err := clientB.Status(ctx); err != nil {
		t.Fatalf("B debía seguir vinculado: %v", err)
	}

	// Rechazada: la alerta queda atendida, y si A vuelve a llamar es una solicitud nueva.
	if _, err := cloud.admin.DecideReplacement(ctx, owner.BranchID, requestID, false); err != nil {
		t.Fatal(err)
	}
	if open := cloud.count("SELECT count(*) FROM ops.alerts WHERE type = 'link_replacement_requested' AND attended_at IS NULL"); open != 0 {
		t.Errorf("rechazar debía atender la alerta")
	}
	cloud.expectAutoError(clientA, licenseA, 409, cloudcontract.CodeReplacementPendingApproval)
	if pending := cloud.count("SELECT count(*) FROM core.link_replacements WHERE status = 'pending'"); pending != 1 {
		t.Fatalf("después del rechazo, una llamada nueva debía crear otra solicitud (%d pendientes)", pending)
	}
	if rejected := cloud.count("SELECT count(*) FROM core.link_replacements WHERE status = 'rejected'"); rejected != 1 {
		t.Errorf("la solicitud rechazada debía conservarse")
	}
	err = cloud.database.Owner.QueryRow(ctx,
		"SELECT id::text FROM core.link_replacements WHERE status = 'pending'").Scan(&requestID)
	if err != nil {
		t.Fatal(err)
	}

	// La aprobación de otro par no sirve: una tercera instalación pide su propio reemplazo.
	clientC := cloud.thirdInstallation()
	licenseC := cloud.devLicense(clientC, autoLicenseMain, true, 3)
	if _, err := cloud.admin.DecideReplacement(ctx, owner.BranchID, requestID, true); err != nil {
		t.Fatal(err)
	}
	cloud.expectCheck(clientC, licenseC, cloudcontract.AutoLinkRejected, cloudcontract.CodeReplacementPendingApproval)
	cloud.expectAutoError(clientC, licenseC, 409, cloudcontract.CodeReplacementPendingApproval)

	// Aprobada para A: la consulta lo dice, y vincular hace el reemplazo.
	check := cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkReady, "")
	if !check.Link.ReplacesInstallation {
		t.Errorf("con la aprobación vigente, la consulta debía decir que reemplaza a otra computadora")
	}
	response, err := clientA.AutoLink(ctx, licenseA, "0.20.0")
	if err != nil {
		t.Fatalf("con la aprobación vigente, vincular debía reemplazar: %v", err)
	}
	if response.Link.LinkID == linkB.Link.LinkID {
		t.Fatal("el reemplazo debía crear una vinculación nueva")
	}
	_, err = clientB.Status(ctx)
	if rejected := apiError(err); rejected == nil || rejected.Code != cloudcontract.CodeInstallationUnlinked ||
		rejected.Details["reason"] != cloudcontract.UnlinkReplaced {
		t.Errorf("B debía quedar reemplazada: %v", err)
	}
	if used := cloud.count("SELECT count(*) FROM core.link_replacements WHERE id = $1 AND status = 'used'", requestID); used != 1 {
		t.Errorf("la solicitud aprobada debía quedar usada")
	}
	if replaced := cloud.count("SELECT count(*) FROM ops.audit WHERE action = 'link.replace' AND detail->>'replacement_id' = $1", requestID); replaced != 1 {
		t.Errorf("la bitácora debía anotar el reemplazo con su solicitud")
	}

	// Aprobación vencida: B (ahora reemplazada) pide volver, se aprueba y pasan 8 días.
	licenseB = cloud.devLicense(clientB, autoLicenseMain, true, 4)
	cloud.expectAutoError(clientB, licenseB, 409, cloudcontract.CodeReplacementPendingApproval)
	err = cloud.database.Owner.QueryRow(ctx,
		"SELECT id::text FROM core.link_replacements WHERE status = 'pending' AND server_id = $1", clientB.ServerID).Scan(&requestID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cloud.admin.DecideReplacement(ctx, owner.BranchID, requestID, true); err != nil {
		t.Fatal(err)
	}
	cloud.clock.Advance(8 * 24 * time.Hour)
	cloud.expectCheck(clientB, licenseB, cloudcontract.AutoLinkRejected, cloudcontract.CodeReplacementPendingApproval)
	cloud.expectAutoError(clientB, licenseB, 409, cloudcontract.CodeReplacementPendingApproval)
	if expired := cloud.count("SELECT count(*) FROM core.link_replacements WHERE id = $1 AND status = 'expired'", requestID); expired != 1 {
		t.Errorf("la aprobación vencida debía quedar «expired»")
	}
	if pending := cloud.count("SELECT count(*) FROM core.link_replacements WHERE status = 'pending' AND server_id = $1", clientB.ServerID); pending != 1 {
		t.Errorf("después de vencer, la llamada debía crear una solicitud nueva")
	}

	// Decidir algo que ya no está pendiente es un error para quien lo intenta.
	if _, err := cloud.admin.DecideReplacement(ctx, owner.BranchID, requestID, true); err == nil {
		t.Error("aprobar una solicitud vencida debía fallar")
	}

	// Con la clave manual el reemplazo sigue funcionando sin aprobación, y la solicitud
	// pendiente de B queda usada.
	cloud.link(clientB, owner.BranchID, licenseB)
	if pending := cloud.count("SELECT count(*) FROM core.link_replacements WHERE status = 'pending' AND server_id = $1", clientB.ServerID); pending != 0 {
		t.Errorf("al vincularse con clave, la solicitud pendiente de B debía cerrarse")
	}
}

// TestAutoLinkFlag comprueba la bandera «Conexión automática»: desvincular desde la
// administración la apaga y la instalación ya no entra sola; cuando la instalación se
// desvincula a sí misma, no se apaga.
func TestAutoLinkFlag(t *testing.T) {
	cloud, owner, clientA, licenseA := autoCloud(t, httpapi.Limits{})
	ctx := testContext(t)

	if _, err := clientA.AutoLink(ctx, licenseA, "0.20.0"); err != nil {
		t.Fatal(err)
	}
	// La instalación se desvincula a sí misma: la bandera sigue encendida y puede volver.
	if _, err := clientA.Unlink(ctx); err != nil {
		t.Fatal(err)
	}
	if on := cloud.count("SELECT count(*) FROM core.branches WHERE id = $1 AND auto_link", owner.BranchID); on != 1 {
		t.Fatal("by_installation no debía apagar la conexión automática")
	}
	if _, err := clientA.AutoLink(ctx, licenseA, "0.20.0"); err != nil {
		t.Fatalf("después de desvincularse sola, debía poder volver en automático: %v", err)
	}

	// La administración la desvincula: la bandera se apaga y ya no entra sola.
	if _, err := cloud.admin.Unlink(ctx, owner.BranchID, cloudcontract.UnlinkByAdmin); err != nil {
		t.Fatal(err)
	}
	if on := cloud.count("SELECT count(*) FROM core.branches WHERE id = $1 AND auto_link", owner.BranchID); on != 0 {
		t.Fatal("desvincular desde la administración debía apagar la conexión automática")
	}
	cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkRejected, cloudcontract.CodeAutoLinkDisabled)
	cloud.expectAutoError(clientA, licenseA, 409, cloudcontract.CodeAutoLinkDisabled)

	// Con la bandera encendida otra vez, vuelve a entrar.
	if _, err := cloud.admin.SetAutoLink(ctx, owner.BranchID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := clientA.AutoLink(ctx, licenseA, "0.20.0"); err != nil {
		t.Fatalf("con la bandera encendida debía entrar: %v", err)
	}
}

// TestAutoLinkSignaturesDoNotCross comprueba que la firma de la consulta no sirva para
// vincular, ni la de vincular para consultar, ni la de vincular con clave para ninguna.
func TestAutoLinkSignaturesDoNotCross(t *testing.T) {
	cloud, _, clientA, licenseA := autoCloud(t, httpapi.Limits{})
	linkRoute := autoRoute{"/api/v1/links", func(proof cloudcontract.AutoLinkProof) []byte {
		return cloudcontract.LinkMessage(cloudcontract.LinkProof{
			Environment: proof.Environment, Host: proof.Host, ChallengeID: proof.ChallengeID, Nonce: proof.Nonce,
			ServerID: proof.ServerID, InstallationPublicKey: proof.InstallationPublicKey,
			LinkCode: "CLD7K9M2XQ4HT6B", LicenseJWS: proof.LicenseJWS, POSTime: proof.POSTime,
		})
	}}
	cases := []struct {
		what     string
		route    autoRoute
		signedAs autoRoute
	}{
		{"la firma de la consulta, para vincular", routeLink, routeCheck},
		{"la firma de vincular, para consultar", routeCheck, routeLink},
		{"la firma de vincular con clave, para vincular en automático", routeLink, linkRoute},
		{"la firma de vincular con clave, para consultar", routeCheck, linkRoute},
	}
	for _, current := range cases {
		status, body := cloud.autoCall(clientA, current.route, current.signedAs, licenseA, nil)
		if status != 401 || autoErrorCode(body) != cloudcontract.CodeSignatureInvalid {
			t.Errorf("%s: %d %v", current.what, status, body)
		}
	}
	if links := cloud.count("SELECT count(*) FROM core.links"); links != 0 {
		t.Errorf("ninguna firma cruzada debía vincular (%d)", links)
	}
	// Con su propia firma, las dos rutas funcionan.
	if status, body := cloud.autoCall(clientA, routeCheck, routeCheck, licenseA, nil); status != 200 || body["result"] != "ready" {
		t.Errorf("la consulta con su firma: %d %v", status, body)
	}
	if status, body := cloud.autoCall(clientA, routeLink, routeLink, licenseA, nil); status != 200 {
		t.Errorf("la vinculación con su firma: %d %v", status, body)
	}
}

// TestAutoLinkLimits comprueba que un rechazo de la vinculación automática cuente para el
// límite de intentos fallidos por IP, igual que con clave, y que la consulta no cuente.
func TestAutoLinkLimits(t *testing.T) {
	cloud, _, clientA, _ := autoCloud(t, httpapi.Limits{LinkFailuresPerHourPerIP: 2})
	unknown := cloud.devLicense(clientA, autoLicenseOther, true, 1)

	// Muchas consultas rechazadas no bloquean nada.
	for range 4 {
		cloud.expectCheck(clientA, unknown, cloudcontract.AutoLinkRejected, cloudcontract.CodeBranchNotReady)
	}
	cloud.expectAutoError(clientA, unknown, 404, cloudcontract.CodeBranchNotReady)
	cloud.expectAutoError(clientA, unknown, 404, cloudcontract.CodeBranchNotReady)
	rejected := cloud.expectAutoError(clientA, unknown, 429, cloudcontract.CodeRateLimited)
	if rejected.RetryAfter <= 0 {
		t.Errorf("rate_limited debía traer Retry-After: %+v", rejected)
	}
	// La consulta sigue funcionando.
	cloud.expectCheck(clientA, unknown, cloudcontract.AutoLinkRejected, cloudcontract.CodeBranchNotReady)

	// Y la consulta tiene su propio límite por hora.
	limited := newCloud(t, mustInstant(t, startTime), httpapi.Limits{AutoChecksPerHourPerIP: 1})
	client := limited.client("installation-fixture-a")
	if _, err := client.AutoLinkCheck(testContext(t), unknown, "0.20.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AutoLinkCheck(testContext(t), unknown, "0.20.0"); apiError(err) == nil || apiError(err).Code != cloudcontract.CodeRateLimited {
		t.Errorf("la segunda consulta debía responder rate_limited: %v", err)
	}
}
