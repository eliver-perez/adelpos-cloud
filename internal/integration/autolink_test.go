package integration

// La conexión automática (contrato 1.1.0): cada comprobación de la tabla, la consulta en cada
// caso, el reemplazo de computadora con aprobación, la bandera «Conexión automática», que la
// firma de una ruta no sirva en la otra y los límites de intentos. Y lo que agrega la 1.1.1: el
// branch_id de la sucursal y la comprobación 6 bis con «expected_branch_id».

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"strings"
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
	// «link» viene con ready y already_linked, y también con replacement_pending_approval
	// (D-142); «replacement», solo con replacement_pending_approval.
	replacementCode := gotCode == cloudcontract.CodeReplacementPendingApproval
	if (response.Result != cloudcontract.AutoLinkRejected || replacementCode) != (response.Link != nil) {
		cloud.t.Errorf("«link» debe venir con ready, already_linked o replacement_pending_approval: %+v", response)
	}
	if !replacementCode && response.Replacement != nil {
		cloud.t.Errorf("«replacement» debe venir solo con replacement_pending_approval: %+v", response)
	}
	return response
}

// expectReplacementCheck consulta con un par que pediría reemplazar a otra computadora y
// comprueba lo que agrega la corrección 1 de la 1.1.0 (D-142): el destino con
// replaces_installation, la última solicitud del par («» si nunca la pidió) y el texto de la
// consulta, que depende de si hay una pendiente.
func (cloud *testCloud) expectReplacementCheck(client *installationClient, licenseJWS string, status string) *cloudcontract.AutoLinkReplacement {
	cloud.t.Helper()
	response := cloud.expectCheck(client, licenseJWS, cloudcontract.AutoLinkRejected, cloudcontract.CodeReplacementPendingApproval)
	if response.Link == nil || response.Link.AccountName != "Restaurante de Pruebas, S.A. de C.V." ||
		response.Link.BranchName != "Centro" || !response.Link.ReplacesInstallation {
		cloud.t.Errorf("con replacement_pending_approval la consulta debía traer el destino con replaces_installation: %+v", response.Link)
	}
	if response.Error == nil || response.Error.Message != cloudcontract.ReplacementCheckText(status) {
		cloud.t.Errorf("texto de la consulta inesperado (estado %q): %+v", status, response.Error)
	}
	replacement := response.Replacement
	switch {
	case status == "" && replacement != nil:
		cloud.t.Errorf("sin solicitud, «replacement» debía ser null: %+v", replacement)
	case status == "":
	case replacement == nil:
		cloud.t.Errorf("«replacement» debía traer la solicitud %q y vino null", status)
	case replacement.Status != status || replacement.RequestedAt == "":
		cloud.t.Errorf("«replacement» debía ser %q con su hora: %+v", status, replacement)
	case (replacement.DecidedAt == nil) != (status == cloudcontract.ReplacementStatusPending):
		cloud.t.Errorf("«decided_at» debe ser null solo si está pendiente: %+v", replacement)
	}
	return replacement
}

// checkFields consulta a mano y devuelve el cuerpo tal como viajó, para ver si un campo vino
// como null o no vino (el cliente de referencia no distingue).
func (cloud *testCloud) checkFields(client *installationClient, licenseJWS string) map[string]any {
	cloud.t.Helper()
	status, body := cloud.autoCall(client, routeCheck, routeCheck, licenseJWS, nil)
	if status != 200 {
		cloud.t.Fatalf("la consulta debía responder 200: %d %v", status, body)
	}
	return body
}

// expectAutoError vincula en automático con el cliente de referencia y espera un error.
func (cloud *testCloud) expectAutoError(client *installationClient, licenseJWS string, status int, code string) *cloudcontract.APIError {
	cloud.t.Helper()
	_, err := client.AutoLink(testContext(cloud.t), licenseJWS, "0.20.0", "")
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

	// 6. La sucursal existe pero está suspendida, o lo está su cuenta: «account_suspended» con
	//    su texto de siempre, en la consulta y en la vinculación (D-139), no «branch_not_ready».
	suspendedText, _ := cloudcontract.LookupErrorCode(cloudcontract.CodeAccountSuspended)
	expectSuspended := func(what string) {
		t.Helper()
		check := cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkRejected, cloudcontract.CodeAccountSuspended)
		if check.Error == nil || check.Error.Message != suspendedText.Message || check.Link != nil || check.Replacement != nil {
			t.Errorf("%s: la consulta debía traer el texto de account_suspended, sin destino: %+v", what, check)
		}
		rejected := cloud.expectAutoError(clientA, licenseA, 403, cloudcontract.CodeAccountSuspended)
		if rejected.Message != suspendedText.Message || len(rejected.Details) != 0 {
			t.Errorf("%s: account_suspended debía traer su texto y details vacío: %+v", what, rejected)
		}
	}
	cloud.exec("UPDATE core.branches SET status = 'suspended' WHERE id = $1", owner.BranchID)
	expectSuspended("con la sucursal suspendida")
	cloud.exec("UPDATE core.branches SET status = 'active' WHERE id = $1", owner.BranchID)
	if _, _, err := cloud.admin.SetAccountStatus(ctx, owner.AccountID, true); err != nil {
		t.Fatal(err)
	}
	expectSuspended("con la cuenta suspendida")
	if _, _, err := cloud.admin.SetAccountStatus(ctx, owner.AccountID, false); err != nil {
		t.Fatal(err)
	}

	// 7. La conexión automática está apagada en la sucursal.
	if _, err := cloud.admin.SetAutoLink(ctx, owner.BranchID, false); err != nil {
		t.Fatal(err)
	}
	cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkRejected, cloudcontract.CodeAutoLinkDisabled)
	cloud.expectAutoError(clientA, licenseA, 409, cloudcontract.CodeAutoLinkDisabled)
	// Con cualquier otro rechazo, «link» es null y «replacement» no viaja.
	if fields := cloud.checkFields(clientA, licenseA); fields["link"] != nil {
		t.Errorf("con auto_link_disabled, «link» debía ser null: %v", fields)
	} else if _, present := fields["replacement"]; present {
		t.Errorf("con auto_link_disabled, «replacement» no debía viajar: %v", fields)
	}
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
	cloud.expectReplacementCheck(clientA, licenseA2, "")
	if fields := cloud.checkFields(clientA, licenseA2); fields["replacement"] != nil {
		t.Errorf("sin solicitud, «replacement» debía viajar como null: %v", fields)
	} else if _, present := fields["replacement"]; !present {
		t.Errorf("con replacement_pending_approval, «replacement» debía viajar (null): %v", fields)
	}
	if written := cloud.count("SELECT count(*) FROM core.link_replacements"); written != 0 {
		t.Fatalf("la consulta no debía guardar la solicitud (%d)", written)
	}
	// La vinculación sí la guarda, y responde con el texto de siempre.
	rejected = cloud.expectAutoError(clientA, licenseA2, 409, cloudcontract.CodeReplacementPendingApproval)
	catalogue, _ := cloudcontract.LookupErrorCode(cloudcontract.CodeReplacementPendingApproval)
	if rejected.Message != catalogue.Message {
		t.Errorf("la vinculación debía conservar el texto de la tabla 7.2: %q", rejected.Message)
	}
	cloud.expectReplacementCheck(clientA, licenseA2, cloudcontract.ReplacementStatusPending)

	// Todo cuadra para B, que ya está vinculado: already_linked, y vincular conserva. Sin
	// «replacement».
	if _, present := cloud.checkFields(clientB, licenseB)["replacement"]; present {
		t.Error("con already_linked, «replacement» no debía viajar")
	}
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

	response, err := clientA.AutoLink(ctx, licenseA, "0.20.0", "")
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
	again, err := clientA.AutoLink(ctx, licenseA, "0.20.1", "")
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
// rechazado, con la aprobación vencida y con la aprobación de otro par. En cada paso, lo que
// dice la consulta: el destino, «replacement» y su texto (D-142).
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

	// Nunca pedida: la consulta trae el destino, «replacement» null y el texto sin solicitud.
	cloud.expectReplacementCheck(clientA, licenseA, "")

	// Sin aprobación: 409, una solicitud pendiente y una sola alerta aunque llame dos veces.
	firstRequest := cloud.clock.Now()
	cloud.expectAutoError(clientA, licenseA, 409, cloudcontract.CodeReplacementPendingApproval)
	cloud.clock.Advance(time.Minute)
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
	// La solicitud guarda la revisión y el activation_id de la licencia presentada y la IP de
	// la petición (D-141); la bitácora y la alerta llevan la IP.
	var revision int64
	var activationID, ip string
	err = cloud.database.Owner.QueryRow(ctx,
		"SELECT license_revision, activation_id::text, ip FROM core.link_replacements WHERE id = $1",
		requestID).Scan(&revision, &activationID, &ip)
	wantActivation := "30000000-0000-4000-8000-" + autoLicenseMain[len(autoLicenseMain)-12:]
	if err != nil || revision != 2 || activationID != wantActivation || ip != "127.0.0.1" {
		t.Errorf("la solicitud debía guardar la revisión 2, la activación %s y la IP 127.0.0.1: %v (%d, %s, %s)",
			wantActivation, err, revision, activationID, ip)
	}
	if audited := cloud.count(`SELECT count(*) FROM ops.audit WHERE action = 'link_replacement.request'
		AND detail->>'ip' = '127.0.0.1' AND detail->>'license_revision' = '2' AND detail->>'activation_id' = $1`, wantActivation); audited != 1 {
		t.Errorf("la bitácora debía anotar la solicitud con su IP, su revisión y su activación (%d)", audited)
	}
	if alerted := cloud.count(`SELECT count(*) FROM ops.alerts WHERE type = 'link_replacement_requested'
		AND detail->>'ip' = '127.0.0.1'`); alerted != 1 {
		t.Errorf("el detalle de la alerta debía traer la IP (%d)", alerted)
	}
	// B sigue vinculado: la conexión automática nunca reemplaza sola.
	if _, err := clientB.Status(ctx); err != nil {
		t.Fatalf("B debía seguir vinculado: %v", err)
	}

	// Pendiente: la consulta trae la hora de la primera llamada y el texto de «ya pediste».
	pending := cloud.expectReplacementCheck(clientA, licenseA, cloudcontract.ReplacementStatusPending)
	if pending != nil && pending.RequestedAt != cloudcontract.FormatInstant(firstRequest) {
		t.Errorf("requested_at debía ser la primera llamada (%s): %s", cloudcontract.FormatInstant(firstRequest), pending.RequestedAt)
	}

	// Rechazada: la alerta queda atendida, la consulta dice «rejected» con la hora de la
	// decisión, y si A vuelve a llamar es una solicitud nueva.
	cloud.clock.Advance(time.Hour)
	decidedAt := cloud.clock.Now()
	if _, err := cloud.admin.DecideReplacement(ctx, owner.BranchID, requestID, false); err != nil {
		t.Fatal(err)
	}
	if open := cloud.count("SELECT count(*) FROM ops.alerts WHERE type = 'link_replacement_requested' AND attended_at IS NULL"); open != 0 {
		t.Errorf("rechazar debía atender la alerta")
	}
	rejectedRequest := cloud.expectReplacementCheck(clientA, licenseA, cloudcontract.ReplacementStatusRejected)
	if rejectedRequest != nil && (rejectedRequest.DecidedAt == nil || *rejectedRequest.DecidedAt != cloudcontract.FormatInstant(decidedAt)) {
		t.Errorf("decided_at debía ser la hora del rechazo: %+v", rejectedRequest)
	}
	cloud.clock.Advance(time.Minute)
	secondRequest := cloud.clock.Now()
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
	// La pendiente nueva es la última, aunque exista la rechazada.
	pending = cloud.expectReplacementCheck(clientA, licenseA, cloudcontract.ReplacementStatusPending)
	if pending != nil && pending.RequestedAt != cloudcontract.FormatInstant(secondRequest) {
		t.Errorf("la última solicitud debía ser la nueva: %+v", pending)
	}

	// La aprobación de otro par no sirve: una tercera instalación pide su propio reemplazo.
	clientC := cloud.thirdInstallation()
	licenseC := cloud.devLicense(clientC, autoLicenseMain, true, 3)
	if _, err := cloud.admin.DecideReplacement(ctx, owner.BranchID, requestID, true); err != nil {
		t.Fatal(err)
	}
	cloud.expectReplacementCheck(clientC, licenseC, "")
	cloud.expectAutoError(clientC, licenseC, 409, cloudcontract.CodeReplacementPendingApproval)
	cloud.expectReplacementCheck(clientC, licenseC, cloudcontract.ReplacementStatusPending)

	// Aprobada para A: la consulta responde «ready» como siempre, sin «replacement», y vincular
	// hace el reemplazo.
	check := cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkReady, "")
	if !check.Link.ReplacesInstallation {
		t.Errorf("con la aprobación vigente, la consulta debía decir que reemplaza a otra computadora")
	}
	if _, present := cloud.checkFields(clientA, licenseA)["replacement"]; present {
		t.Error("con ready, «replacement» no debía viajar")
	}
	response, err := clientA.AutoLink(ctx, licenseA, "0.20.0", "")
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
	approvedAt := cloud.clock.Now()
	if _, err := cloud.admin.DecideReplacement(ctx, owner.BranchID, requestID, true); err != nil {
		t.Fatal(err)
	}
	cloud.clock.Advance(8 * 24 * time.Hour)
	// Vencida: la base todavía la tiene «approved» (la consulta no escribe), pero la consulta ya
	// dice «expired», con la hora de la aprobación, y el texto sin solicitud pendiente.
	expired := cloud.expectReplacementCheck(clientB, licenseB, cloudcontract.ReplacementStatusExpired)
	if expired != nil && (expired.DecidedAt == nil || *expired.DecidedAt != cloudcontract.FormatInstant(approvedAt)) {
		t.Errorf("decided_at de la vencida debía ser la hora de la aprobación: %+v", expired)
	}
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

	cloud.expectReplacementCheck(clientB, licenseB, cloudcontract.ReplacementStatusPending)

	// Con la clave manual el reemplazo sigue funcionando sin aprobación, y la solicitud
	// pendiente de B queda usada.
	cloud.link(clientB, owner.BranchID, licenseB)
	if pending := cloud.count("SELECT count(*) FROM core.link_replacements WHERE status = 'pending' AND server_id = $1", clientB.ServerID); pending != 0 {
		t.Errorf("al vincularse con clave, la solicitud pendiente de B debía cerrarse")
	}

	// A quedó reemplazada. Su última solicitud ya se usó para vincular: es como si nunca la
	// hubiera pedido, y «replacement» es null. Trae la revisión 5, porque la nube ya guardó la
	// 4 de B.
	cloud.expectReplacementCheck(clientA, cloud.devLicense(clientA, autoLicenseMain, true, 5), "")
}

// TestAutoLinkReplacementCheckShowsTarget repite lo que comprobó AD-EL POS (respuesta a la
// 1.1.0-rc.1, corrección 1): si la otra computadora se desconecta entre la consulta y «Pedir
// el cambio», ese botón vincula en el acto. Por eso la consulta ya trae el destino.
func TestAutoLinkReplacementCheckShowsTarget(t *testing.T) {
	cloud, owner, clientA, _ := autoCloud(t, httpapi.Limits{})
	ctx := testContext(t)
	clientB := cloud.client("installation-fixture-b")
	cloud.link(clientB, owner.BranchID, cloud.devLicense(clientB, autoLicenseMain, true, 1))
	licenseA := cloud.devLicense(clientA, autoLicenseMain, true, 2)

	cloud.expectReplacementCheck(clientA, licenseA, "")
	if _, err := clientB.Unlink(ctx); err != nil {
		t.Fatal(err)
	}
	response, err := clientA.AutoLink(ctx, licenseA, "0.20.0", "")
	if err != nil {
		t.Fatalf("sin la otra computadora, «Pedir el cambio» debía vincular: %v", err)
	}
	if response.Link.AccountName != "Restaurante de Pruebas, S.A. de C.V." || response.Link.BranchName != "Centro" {
		t.Errorf("debía quedar vinculada al destino que mostró la consulta: %+v", response.Link)
	}
	if requests := cloud.count("SELECT count(*) FROM core.link_replacements"); requests != 0 {
		t.Errorf("sin otra computadora no hay solicitud que guardar (%d)", requests)
	}
}

// TestAutoLinkFlag comprueba la bandera «Conexión automática»: desvincular desde la
// administración la apaga y la instalación ya no entra sola; cuando la instalación se
// desvincula a sí misma, no se apaga.
func TestAutoLinkFlag(t *testing.T) {
	cloud, owner, clientA, licenseA := autoCloud(t, httpapi.Limits{})
	ctx := testContext(t)

	if _, err := clientA.AutoLink(ctx, licenseA, "0.20.0", ""); err != nil {
		t.Fatal(err)
	}
	// La instalación se desvincula a sí misma: la bandera sigue encendida y puede volver.
	if _, err := clientA.Unlink(ctx); err != nil {
		t.Fatal(err)
	}
	if on := cloud.count("SELECT count(*) FROM core.branches WHERE id = $1 AND auto_link", owner.BranchID); on != 1 {
		t.Fatal("by_installation no debía apagar la conexión automática")
	}
	if _, err := clientA.AutoLink(ctx, licenseA, "0.20.0", ""); err != nil {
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
	if _, err := clientA.AutoLink(ctx, licenseA, "0.20.0", ""); err != nil {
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

// autoLinkExpecting vincula a mano con «expected_branch_id» en el cuerpo (un valor cualquiera,
// para probar también los mal formados) y devuelve el estado HTTP y la respuesta.
func (cloud *testCloud) autoLinkExpecting(client *installationClient, licenseJWS string, expected any) (int, map[string]any) {
	cloud.t.Helper()
	return cloud.autoCall(client, routeLink, routeLink, licenseJWS, func(body map[string]any) {
		body["expected_branch_id"] = expected
	})
}

// writtenByLinking cuenta todo lo que una vinculación automática puede dejar escrito:
// vinculaciones, licencias, solicitudes de reemplazo, alertas y bitácora.
func (cloud *testCloud) writtenByLinking() int64 {
	cloud.t.Helper()
	return cloud.count("SELECT count(*) FROM core.links") + cloud.count("SELECT count(*) FROM core.licenses") +
		cloud.count("SELECT count(*) FROM core.link_replacements") + cloud.count("SELECT count(*) FROM ops.alerts") +
		cloud.count("SELECT count(*) FROM ops.audit")
}

// expectBranchMismatch vincula con un expected_branch_id que no es el de la sucursal y espera
// 409 branch_mismatch, con su texto, sin reintento, con details vacío y sin escribir nada.
func (cloud *testCloud) expectBranchMismatch(client *installationClient, licenseJWS string, expected string, what string) {
	cloud.t.Helper()
	before := cloud.writtenByLinking()
	status, body := cloud.autoLinkExpecting(client, licenseJWS, expected)
	catalogue, _ := cloudcontract.LookupErrorCode(cloudcontract.CodeBranchMismatch)
	detail, _ := body["error"].(map[string]any)
	details, _ := detail["details"].(map[string]any)
	if status != 409 || autoErrorCode(body) != cloudcontract.CodeBranchMismatch || detail["message"] != catalogue.Message ||
		detail["retryable"] != false || details == nil || len(details) != 0 {
		cloud.t.Errorf("%s: debía responder 409 branch_mismatch con su texto y details vacío: %d %v", what, status, body)
	}
	if after := cloud.writtenByLinking(); after != before {
		cloud.t.Errorf("%s: branch_mismatch no debía escribir nada (%d renglones antes, %d después)", what, before, after)
	}
}

// TestAutoLinkExpectedBranch comprueba lo que agrega la 1.1.1 (D-146 a D-148): el branch_id
// en la consulta (ready, already_linked y replacement_pending_approval) y en la respuesta de
// vincular; y «expected_branch_id» en la vinculación: sin él, todo sigue igual; con el
// correcto, vincula aunque la sucursal cambie de nombre; con otro, branch_mismatch sin escribir
// nada; mal formado, invalid_request. La consulta lo ignora.
func TestAutoLinkExpectedBranch(t *testing.T) {
	cloud, owner, clientA, licenseA := autoCloud(t, httpapi.Limits{})
	ctx := testContext(t)
	// Otra sucursal que existe de verdad, en otra cuenta: su branch_id es válido, pero no es el
	// de la licencia de A.
	other := cloud.createTenant("Otra Cuenta", autoLicenseOther)

	// La consulta trae el branch_id con «ready».
	check := cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkReady, "")
	if check.Link.BranchID != owner.BranchID {
		t.Errorf("ready debía traer el branch_id de la sucursal (%s): %+v", owner.BranchID, check.Link)
	}

	// La consulta ignora «expected_branch_id», con cualquier valor, como cualquier campo de más.
	for _, value := range []any{other.BranchID, "CENTRO", 7} {
		status, body := cloud.autoCall(clientA, routeCheck, routeCheck, licenseA, func(body map[string]any) {
			body["expected_branch_id"] = value
		})
		if status != 200 || body["result"] != cloudcontract.AutoLinkReady {
			t.Errorf("la consulta con expected_branch_id %v debía ignorarlo: %d %v", value, status, body)
		}
	}

	// Mal formado: 400 invalid_request en ese campo, sin escribir nada. Un UUID en mayúsculas
	// tampoco: el contrato los escribe en minúsculas.
	before := cloud.writtenByLinking()
	for _, value := range []any{"", "CENTRO", strings.ToUpper(owner.BranchID), owner.BranchID + " ", 7, true, map[string]any{}} {
		status, body := cloud.autoLinkExpecting(clientA, licenseA, value)
		detail, _ := body["error"].(map[string]any)
		details, _ := detail["details"].(map[string]any)
		if status != 400 || autoErrorCode(body) != cloudcontract.CodeInvalidRequest || details["field"] != "expected_branch_id" {
			t.Errorf("expected_branch_id %#v debía responder 400 invalid_request en ese campo: %d %v", value, status, body)
		}
	}
	if after := cloud.writtenByLinking(); after != before {
		t.Errorf("un expected_branch_id mal formado no debía escribir nada (%d, %d)", before, after)
	}

	// Otro branch_id: el de otra sucursal, o uno que no es de ninguna.
	cloud.expectBranchMismatch(clientA, licenseA, other.BranchID, "con el branch_id de otra sucursal")
	cloud.expectBranchMismatch(clientA, licenseA, "0f0f0f0f-0000-4000-8000-00000000b0b0", "con un branch_id que no existe")

	// El orden: la 6 bis va después de la 6 (sucursal suspendida) y antes de la 7 (conexión
	// automática apagada).
	cloud.exec("UPDATE core.branches SET status = 'suspended' WHERE id = $1", owner.BranchID)
	if status, body := cloud.autoLinkExpecting(clientA, licenseA, other.BranchID); status != 403 ||
		autoErrorCode(body) != cloudcontract.CodeAccountSuspended {
		t.Errorf("con la sucursal suspendida, la comprobación 6 va antes que la 6 bis: %d %v", status, body)
	}
	cloud.exec("UPDATE core.branches SET status = 'active' WHERE id = $1", owner.BranchID)
	if _, err := cloud.admin.SetAutoLink(ctx, owner.BranchID, false); err != nil {
		t.Fatal(err)
	}
	cloud.expectBranchMismatch(clientA, licenseA, other.BranchID, "con la conexión automática apagada")
	if _, err := cloud.admin.SetAutoLink(ctx, owner.BranchID, true); err != nil {
		t.Fatal(err)
	}

	// La sucursal cambia de nombre entre la consulta y el botón: el mismo branch_id vincula, y
	// la respuesta trae el nombre nuevo con su branch_id.
	cloud.exec("UPDATE core.branches SET name = 'Centro Histórico' WHERE id = $1", owner.BranchID)
	response, err := clientA.AutoLink(ctx, licenseA, "0.20.0", check.Link.BranchID)
	if err != nil {
		t.Fatalf("con el branch_id de la consulta y la sucursal renombrada, debía vincular: %v", err)
	}
	if response.Link.BranchID != owner.BranchID || response.Link.BranchName != "Centro Histórico" || response.Link.LinkID == "" {
		t.Errorf("la respuesta de vincular debía traer el branch_id y el nombre nuevo: %+v", response.Link)
	}
	// Tal como viaja: «link» trae branch_id, y lo demás es lo de siempre.
	status, body := cloud.autoLinkExpecting(clientA, licenseA, owner.BranchID)
	link, _ := body["link"].(map[string]any)
	if status != 200 || link["branch_id"] != owner.BranchID || link["link_id"] != response.Link.LinkID {
		t.Errorf("vincular otra vez con el branch_id correcto debía conservar la vinculación y traer branch_id: %d %v", status, body)
	}

	// already_linked también trae el branch_id. Sin expected_branch_id, o con null, vincular
	// sigue igual que en la 1.1.0; con otro, branch_mismatch, y la vinculación sigue como estaba.
	check = cloud.expectCheck(clientA, licenseA, cloudcontract.AutoLinkAlreadyLinked, "")
	if check.Link.BranchID != owner.BranchID || check.Link.BranchName != "Centro Histórico" {
		t.Errorf("already_linked debía traer el branch_id y el nombre nuevo: %+v", check.Link)
	}
	if again, err := clientA.AutoLink(ctx, licenseA, "0.20.0", ""); err != nil || again.Link.LinkID != response.Link.LinkID {
		t.Errorf("sin expected_branch_id debía conservar la vinculación: %v %+v", err, again)
	}
	if status, body := cloud.autoLinkExpecting(clientA, licenseA, nil); status != 200 {
		t.Errorf("expected_branch_id en null es lo mismo que no mandarlo: %d %v", status, body)
	}
	cloud.expectBranchMismatch(clientA, licenseA, other.BranchID, "ya vinculada, con otro branch_id")
	if active := cloud.count("SELECT count(*) FROM core.links WHERE id = $1 AND unlinked_at IS NULL", response.Link.LinkID); active != 1 {
		t.Error("branch_mismatch no debía tocar la vinculación que ya estaba")
	}

	// replacement_pending_approval: la consulta trae el branch_id. Con otro branch_id, la
	// vinculación no guarda la solicitud ni crea la alerta; con el correcto, sí.
	clientB := cloud.client("installation-fixture-b")
	licenseB := cloud.devLicense(clientB, autoLicenseMain, true, 2)
	check = cloud.expectCheck(clientB, licenseB, cloudcontract.AutoLinkRejected, cloudcontract.CodeReplacementPendingApproval)
	if check.Link == nil || check.Link.BranchID != owner.BranchID {
		t.Errorf("replacement_pending_approval debía traer el branch_id: %+v", check.Link)
	}
	cloud.expectBranchMismatch(clientB, licenseB, other.BranchID, "pidiendo el cambio, con otro branch_id")
	rejected := func() *cloudcontract.APIError {
		_, err := clientB.AutoLink(ctx, licenseB, "0.20.0", check.Link.BranchID)
		return apiError(err)
	}()
	if rejected == nil || rejected.Code != cloudcontract.CodeReplacementPendingApproval {
		t.Fatalf("pidiendo el cambio con el branch_id correcto debía guardar la solicitud: %+v", rejected)
	}
	if requests := cloud.count("SELECT count(*) FROM core.link_replacements WHERE server_id = $1 AND status = 'pending'", clientB.ServerID); requests != 1 {
		t.Errorf("debía quedar una solicitud pendiente de B y hay %d", requests)
	}
	if alerts := cloud.count("SELECT count(*) FROM ops.alerts WHERE type = 'link_replacement_requested'"); alerts != 1 {
		t.Errorf("debía quedar una alerta de la solicitud y hay %d", alerts)
	}

	// branch_mismatch cuenta para el límite de vinculaciones rechazadas por IP, como cualquier
	// rechazo.
	limited, limitedOwner, limitedClient, limitedLicense := autoCloud(t, httpapi.Limits{LinkFailuresPerHourPerIP: 1})
	limited.expectBranchMismatch(limitedClient, limitedLicense, "0f0f0f0f-0000-4000-8000-00000000b0b0", "con el límite en 1")
	if _, err := limitedClient.AutoLink(ctx, limitedLicense, "0.20.0", limitedOwner.BranchID); apiError(err) == nil ||
		apiError(err).Code != cloudcontract.CodeRateLimited {
		t.Errorf("después de un branch_mismatch, con el límite en 1, debía responder rate_limited: %v", err)
	}
}
