package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
)

// Los escenarios de los vectores del contrato, sección por sección. Cada escenario empieza
// con una nube vacía y se ejecuta paso por paso contra la API real.

// TestSequenceScenarios ejecuta la sección «sequence_scenarios»: lotes en orden, repetidos,
// con huecos, con el batch_id reutilizado y con los dos flujos intercalados.
func TestSequenceScenarios(t *testing.T) {
	runScenarios(t, loadVectors(t).SequenceScenarios)
}

// TestVersionScenarios ejecuta la sección «version_scenarios»: versiones de los registros,
// borrados y cuarentena.
func TestVersionScenarios(t *testing.T) {
	runScenarios(t, loadVectors(t).VersionScenarios)
}

// TestEpochScenarios ejecuta la sección «epoch_scenarios»: restauraciones del punto de venta.
func TestEpochScenarios(t *testing.T) {
	runScenarios(t, loadVectors(t).EpochScenarios)
}

// TestCheckpointScenarios ejecuta la sección «checkpoint_scenarios»: cortes de control.
func TestCheckpointScenarios(t *testing.T) {
	runScenarios(t, loadVectors(t).CheckpointScenarios)
}

// TestLinkScenarios ejecuta la sección «link_scenarios»: vinculación, licencias, suspensión
// de la cuenta, desvinculación y reloj.
func TestLinkScenarios(t *testing.T) {
	runScenarios(t, loadVectors(t).LinkScenarios)
}

// runScenarios ejecuta cada escenario como una subprueba.
func runScenarios(t *testing.T, scenarios []scenario) {
	if len(scenarios) == 0 {
		t.Fatal("la sección de los vectores no trae escenarios")
	}
	for _, current := range scenarios {
		t.Run(current.Name, func(t *testing.T) {
			run := newScenarioRun(t, current)
			for _, currentStep := range current.Steps {
				run.execute(currentStep)
				if t.Failed() {
					// Un paso que falla deja la nube en un estado distinto del esperado: los
					// siguientes solo darían ruido.
					t.Fatalf("el escenario se detiene en el paso «%s»", currentStep.Name)
				}
			}
		})
	}
}

// scenarioRun es un escenario en ejecución: su nube y las cuentas y sucursales que creó.
type scenarioRun struct {
	t        *testing.T
	cloud    *testCloud
	accounts map[string]string
	branches map[string]string
}

// newScenarioRun arma la nube del escenario y ejecuta su preparación a la hora start_time.
func newScenarioRun(t *testing.T, current scenario) *scenarioRun {
	t.Helper()
	cloud := newCloud(t, mustInstant(t, current.StartTime), httpapi.Limits{})
	run := &scenarioRun{t: t, cloud: cloud, accounts: map[string]string{}, branches: map[string]string{}}
	ctx := testContext(t)

	for _, account := range current.Setup.Accounts {
		created, err := cloud.admin.CreateAccount(ctx, account.Name, account.Email)
		if err != nil {
			t.Fatalf("preparación: no se pudo crear la cuenta %s: %v", account.Ref, err)
		}
		run.accounts[account.Ref] = created.ID
	}
	for _, branch := range current.Setup.Branches {
		created, err := cloud.admin.CreateBranch(ctx, run.accounts[branch.Account], branch.Name, branch.LicenseID)
		if err != nil {
			t.Fatalf("preparación: no se pudo crear la sucursal %s: %v", branch.Ref, err)
		}
		run.branches[branch.Ref] = created.ID
	}
	for _, code := range current.Setup.LinkCodes {
		normalized, ok := cloudcontract.NormalizeLinkCode(code.Code)
		if !ok {
			t.Fatalf("preparación: la clave %q no tiene el formato del contrato", code.Code)
		}
		if _, err := cloud.admin.StoreLinkCode(ctx, run.branches[code.Branch], normalized); err != nil {
			t.Fatalf("preparación: no se pudo guardar la clave %s: %v", code.Code, err)
		}
	}
	for _, link := range current.Setup.Links {
		client := cloud.client(link.Installation)
		if _, err := client.Link(ctx, link.LinkCode, cloud.vectors.licenseJWS(t, link.License), "0.19.0"); err != nil {
			t.Fatalf("preparación: la vinculación de %s debía responder 200: %v", link.Installation, err)
		}
	}
	return run
}

// execute ejecuta un paso y comprueba lo que se espera después.
func (run *scenarioRun) execute(current step) {
	t := run.t
	t.Helper()
	cloud := run.cloud
	ctx := testContext(t)

	now := mustInstant(t, current.Time)
	cloud.clock.Set(now)
	cloud.posTime = now
	if current.POSTime != "" {
		cloud.posTime = mustInstant(t, current.POSTime)
	}
	what := fmt.Sprintf("paso «%s»", current.Name)

	var last *exchange
	switch current.Action {
	case "admin":
		run.admin(current)
	case "batch", "status", "license", "link", "unlink":
		client := cloud.client(current.Installation)
		var err error
		switch current.Action {
		case "batch":
			// El lote viaja compacto, con las claves en el orden de los vectores.
			var compact bytes.Buffer
			if compactErr := json.Compact(&compact, current.Batch); compactErr != nil {
				t.Fatalf("%s: el lote de los vectores no es JSON: %v", what, compactErr)
			}
			_, err = client.SendBatch(ctx, compact.Bytes(), false)
		case "status":
			_, err = client.Status(ctx)
		case "license":
			_, err = client.DeliverLicense(ctx, cloud.vectors.licenseJWS(t, current.License))
		case "link":
			_, err = client.Link(ctx, current.LinkCode, cloud.vectors.licenseJWS(t, current.License), current.AppVersion)
		case "unlink":
			_, err = client.Unlink(ctx)
		}
		if err != nil && apiError(err) == nil {
			t.Fatalf("%s: la petición no llegó a la nube: %v", what, err)
		}
		last = client.recorder.Last()
	default:
		t.Fatalf("%s: acción desconocida %q", what, current.Action)
	}

	// Con ADELCLOUD_TRACE=1 y «go test -v» se ve cada respuesta: sirve para depurar.
	if last != nil && os.Getenv("ADELCLOUD_TRACE") == "1" {
		t.Logf("%s: %s %s → %d %s", what, last.Method, last.Path, last.Status, strings.TrimSpace(string(last.Body)))
	}
	run.check(what, current.Expect, last)
}

// admin ejecuta un comando de administración de un paso.
func (run *scenarioRun) admin(current step) {
	t := run.t
	t.Helper()
	ctx := testContext(t)
	switch current.Command {
	case "cuenta-suspender":
		if _, _, err := run.cloud.admin.SetAccountStatus(ctx, run.accounts[current.Account], true); err != nil {
			t.Fatalf("paso «%s»: %v", current.Name, err)
		}
	case "cuenta-reactivar":
		if _, _, err := run.cloud.admin.SetAccountStatus(ctx, run.accounts[current.Account], false); err != nil {
			t.Fatalf("paso «%s»: %v", current.Name, err)
		}
	case "desvincular":
		if _, err := run.cloud.admin.Unlink(ctx, run.branches[current.Branch], cloudcontract.UnlinkByAdmin); err != nil {
			t.Fatalf("paso «%s»: %v", current.Name, err)
		}
	default:
		t.Fatalf("paso «%s»: comando de administración desconocido %q", current.Name, current.Command)
	}
}

// check comprueba todo lo que el paso espera: la respuesta HTTP y el estado de la nube.
func (run *scenarioRun) check(what string, expected expectation, last *exchange) {
	t := run.t
	t.Helper()
	cloud := run.cloud

	if expected.Status != nil {
		if last == nil {
			t.Fatalf("%s: se esperaba una respuesta HTTP y no hubo petición", what)
		}
		if last.Status != *expected.Status {
			t.Errorf("%s: estado HTTP %d, esperado %d (%s %s respondió %s)", what, last.Status, *expected.Status,
				last.Method, last.Path, strings.TrimSpace(string(last.Body)))
		}
		gotCode := errorCodeOf(last.Body)
		wantCode := ""
		if expected.ErrorCode != nil {
			wantCode = *expected.ErrorCode
		}
		if gotCode != wantCode {
			t.Errorf("%s: código de error %q, esperado %q (%s)", what, gotCode, wantCode, strings.TrimSpace(string(last.Body)))
		}
	}
	if len(expected.Response) > 0 && last != nil {
		expectMatch(t, what, expected.Response, last.Body)
	}

	for alertType, want := range expected.Alerts {
		if got := cloud.alertCount(alertType); got != int64(want) {
			t.Errorf("%s: hay %d alertas «%s», se esperaban %d", what, got, alertType, want)
		}
	}
	for _, record := range expected.Records {
		run.checkRecord(what, record)
	}
	if expected.Quarantine != nil {
		run.checkQuarantine(what, *expected.Quarantine)
	}
	for branchRef, installation := range expected.ActiveLinks {
		run.checkActiveLink(what, branchRef, installation)
	}
	if expected.LinkCount != nil {
		if got := cloud.count("SELECT count(*) FROM core.links"); got != int64(*expected.LinkCount) {
			t.Errorf("%s: hay %d vinculaciones, se esperaban %d", what, got, *expected.LinkCount)
		}
	}
}

// errorCodeOf devuelve el código de error de una respuesta, o "" si no es un error.
func errorCodeOf(body []byte) string {
	var envelope struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Error == nil {
		return ""
	}
	return envelope.Error.Code
}

// checkRecord comprueba que un registro esté guardado como se espera.
func (run *scenarioRun) checkRecord(what string, expected expectedRecord) {
	t := run.t
	t.Helper()
	var (
		version int64
		deleted bool
		missing bool
		data    []byte
	)
	err := run.cloud.database.Owner.QueryRow(testContext(t), `
		SELECT version, deleted, missing_in_pos, data::text
		FROM facts.records
		WHERE type = $1 AND record_id = $2`, expected.Type, expected.ID).Scan(&version, &deleted, &missing, &data)
	if err != nil {
		t.Errorf("%s: el registro %s %s no está guardado: %v", what, expected.Type, expected.ID, err)
		return
	}
	if version != expected.Version || deleted != expected.Deleted || missing != expected.MissingInPOS {
		t.Errorf("%s: el registro %s %s tiene versión %d, borrado %t, faltante %t; se esperaba versión %d, borrado %t, faltante %t",
			what, expected.Type, expected.ID, version, deleted, missing, expected.Version, expected.Deleted, expected.MissingInPOS)
	}
	if len(expected.Data) > 0 {
		expectMatch(t, fmt.Sprintf("%s: contenido de %s %s", what, expected.Type, expected.ID), expected.Data, data)
	}
}

// checkQuarantine comprueba que los registros en cuarentena sin resolver sean exactamente
// los esperados.
func (run *scenarioRun) checkQuarantine(what string, expected []expectedProblem) {
	t := run.t
	t.Helper()
	rows, err := run.cloud.database.Owner.Query(testContext(t), `
		SELECT type, record_id, problem
		FROM facts.quarantine
		WHERE resolved_at IS NULL`)
	if err != nil {
		t.Fatalf("%s: no se pudo leer la cuarentena: %v", what, err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var recordType, recordID, problem string
		if err := rows.Scan(&recordType, &recordID, &problem); err != nil {
			t.Fatal(err)
		}
		got = append(got, recordType+" "+recordID+" "+problem)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := make([]string, 0, len(expected))
	for _, problem := range expected {
		want = append(want, problem.Type+" "+problem.ID+" "+problem.Problem)
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s: en cuarentena sin resolver hay:\n%s\nse esperaba:\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// checkActiveLink comprueba qué instalación tiene la vinculación activa de una sucursal.
func (run *scenarioRun) checkActiveLink(what string, branchRef string, expected *string) {
	t := run.t
	t.Helper()
	rows, err := run.cloud.database.Owner.Query(testContext(t), `
		SELECT server_id::text
		FROM core.links
		WHERE branch_id = $1 AND unlinked_at IS NULL`, run.branches[branchRef])
	if err != nil {
		t.Fatalf("%s: no se pudieron leer las vinculaciones: %v", what, err)
	}
	defer rows.Close()
	var active []string
	for rows.Next() {
		var serverID string
		if err := rows.Scan(&serverID); err != nil {
			t.Fatal(err)
		}
		active = append(active, run.cloud.installationName(serverID))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	switch {
	case expected == nil && len(active) != 0:
		t.Errorf("%s: la sucursal %s no debía tener vinculación activa y tiene la de %v", what, branchRef, active)
	case expected != nil && (len(active) != 1 || active[0] != *expected):
		t.Errorf("%s: la vinculación activa de %s es de %v, se esperaba %s", what, branchRef, active, *expected)
	}
}
