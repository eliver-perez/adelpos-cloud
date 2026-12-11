package integration

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/admin"
	"github.com/eliver-perez/adelpos-cloud/internal/clock"
	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
	"github.com/eliver-perez/adelpos-cloud/internal/licensing"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
	"github.com/eliver-perez/adelpos-cloud/internal/testdb"
)

// TestMain cierra la base de pruebas y suelta su candado al terminar el paquete.
func TestMain(m *testing.M) {
	os.Exit(testdb.Main(m))
}

// --- Los vectores del contrato ---------------------------------------------------------

// vectorsFile es lo que estas pruebas leen de contracts/v1/fixtures/vectors.json.
type vectorsFile struct {
	Environment   string          `json:"environment"`
	Host          string          `json:"host"`
	TrustedKeys   json.RawMessage `json:"trusted_keys"`
	Installations []struct {
		Name      string `json:"name"`
		ServerID  string `json:"server_id"`
		SeedHex   string `json:"seed_hex"`
		PublicKey string `json:"public_key"`
	} `json:"installations"`
	Licenses []struct {
		Name string `json:"name"`
		JWS  string `json:"jws"`
	} `json:"licenses"`
	BatchEnvelopes []struct {
		Name             string          `json:"name"`
		Body             json.RawMessage `json:"body"`
		BodyText         string          `json:"body_text"`
		RecordsGenerated *struct {
			Count    int             `json:"count"`
			Template json.RawMessage `json:"template"`
		} `json:"records_generated"`
		Valid bool   `json:"valid"`
		Field string `json:"field"`
	} `json:"batch_envelopes"`
	RecordCases []struct {
		Name            string          `json:"name"`
		Record          json.RawMessage `json:"record"`
		KnownType       bool            `json:"known_type"`
		Result          string          `json:"result"`
		Problem         *string         `json:"problem"`
		Column          *string         `json:"column"`
		CanonicalSHA256 string          `json:"canonical_sha256"`
		// DroppedColumns son las columnas excluidas que la nube descarta. Si no viene, ninguna.
		DroppedColumns []string `json:"dropped_columns"`
	} `json:"record_cases"`
	SequenceScenarios   []scenario `json:"sequence_scenarios"`
	VersionScenarios    []scenario `json:"version_scenarios"`
	EpochScenarios      []scenario `json:"epoch_scenarios"`
	CheckpointScenarios []scenario `json:"checkpoint_scenarios"`
	LinkScenarios       []scenario `json:"link_scenarios"`
}

// scenario es un escenario de los vectores: una nube vacía, su preparación y sus pasos.
type scenario struct {
	Name      string        `json:"name"`
	StartTime string        `json:"start_time"`
	Setup     scenarioSetup `json:"setup"`
	Steps     []step        `json:"steps"`
}

// scenarioSetup es la preparación de un escenario (ver «scenario_format» en los vectores).
type scenarioSetup struct {
	Accounts []struct {
		Ref   string `json:"ref"`
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"accounts"`
	Branches []struct {
		Ref       string `json:"ref"`
		Account   string `json:"account"`
		Name      string `json:"name"`
		LicenseID string `json:"license_id"`
	} `json:"branches"`
	LinkCodes []struct {
		Branch string `json:"branch"`
		Code   string `json:"code"`
	} `json:"link_codes"`
	Links []struct {
		Installation string `json:"installation"`
		LinkCode     string `json:"link_code"`
		License      string `json:"license"`
	} `json:"links"`
}

// step es un paso de un escenario: una petición de una instalación o un comando de
// administración, y lo que se espera después.
type step struct {
	Name         string          `json:"name"`
	Time         string          `json:"time"`
	POSTime      string          `json:"pos_time"`
	Installation string          `json:"installation"`
	Action       string          `json:"action"`
	Batch        json.RawMessage `json:"batch"`
	License      string          `json:"license"`
	LinkCode     string          `json:"link_code"`
	AppVersion   string          `json:"app_version"`
	Command      string          `json:"command"`
	Account      string          `json:"account"`
	Branch       string          `json:"branch"`
	Expect       expectation     `json:"expect"`
}

// expectation es lo que se espera después de un paso. Lo que no viene, no se revisa.
type expectation struct {
	Status      *int               `json:"status"`
	ErrorCode   *string            `json:"error_code"`
	Response    json.RawMessage    `json:"response"`
	Alerts      map[string]int     `json:"alerts"`
	Records     []expectedRecord   `json:"records"`
	Quarantine  *[]expectedProblem `json:"quarantine"`
	ActiveLinks map[string]*string `json:"active_links"`
	LinkCount   *int               `json:"link_count"`
}

// expectedRecord es un registro que debe estar guardado después de un paso.
type expectedRecord struct {
	Type         string          `json:"type"`
	ID           string          `json:"id"`
	Version      int64           `json:"version"`
	Deleted      bool            `json:"deleted"`
	MissingInPOS bool            `json:"missing_in_pos"`
	Data         json.RawMessage `json:"data"`
}

// expectedProblem es un registro que debe estar en cuarentena, sin resolver.
type expectedProblem struct {
	Type    string `json:"type"`
	ID      string `json:"id"`
	Problem string `json:"problem"`
}

var (
	vectorsOnce sync.Once
	vectorsData *vectorsFile
	vectorsErr  error
)

// loadVectors lee los vectores del contrato, una sola vez por paquete.
func loadVectors(t testing.TB) *vectorsFile {
	t.Helper()
	vectorsOnce.Do(func() {
		root, err := testdb.RepoRoot()
		if err != nil {
			vectorsErr = err
			return
		}
		raw, err := os.ReadFile(filepath.Join(root, "contracts", "v1", "fixtures", "vectors.json"))
		if err != nil {
			vectorsErr = err
			return
		}
		loaded := &vectorsFile{}
		if err := json.Unmarshal(raw, loaded); err != nil {
			vectorsErr = err
			return
		}
		vectorsData = loaded
	})
	if vectorsErr != nil {
		t.Fatalf("no se pudieron leer los vectores del contrato: %v", vectorsErr)
	}
	return vectorsData
}

// licenseJWS devuelve la licencia de los vectores con ese nombre.
func (vectors *vectorsFile) licenseJWS(t testing.TB, name string) string {
	t.Helper()
	for _, license := range vectors.Licenses {
		if license.Name == name {
			return license.JWS
		}
	}
	t.Fatalf("los vectores no traen la licencia %q", name)
	return ""
}

// --- La nube de una prueba -------------------------------------------------------------

// testCloud es una nube completa para una prueba: la API en un servidor HTTP local, con la
// base de pruebas vacía, un reloj que la prueba mueve y los comandos de administración.
type testCloud struct {
	t        testing.TB
	vectors  *vectorsFile
	database *testdb.Database
	clock    *clock.Fake
	server   *httptest.Server
	admin    *admin.Admin
	trust    state.Trust

	// posTime es la hora que firman los puntos de venta. Si es cero, es la del reloj.
	posTime time.Time

	clients map[string]*installationClient
}

// installationClient es el cliente de referencia de una instalación, con una grabadora que
// conserva la última respuesta HTTP tal como llegó.
type installationClient struct {
	*cloudcontract.Client
	recorder *recorder
}

// exchange es una respuesta HTTP grabada.
type exchange struct {
	Method string
	Path   string
	Status int
	Header http.Header
	Body   []byte
}

// recorder es un http.RoundTripper que deja pasar las peticiones y guarda la última
// respuesta. Si la petición del desafío falla, esa es la respuesta del paso.
type recorder struct {
	mutex sync.Mutex
	last  *exchange
}

// RoundTrip implementa http.RoundTripper.
func (current *recorder) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		return nil, err
	}
	response.Body = io.NopCloser(bytes.NewReader(body))
	current.mutex.Lock()
	current.last = &exchange{
		Method: request.Method,
		Path:   request.URL.Path,
		Status: response.StatusCode,
		Header: response.Header.Clone(),
		Body:   body,
	}
	current.mutex.Unlock()
	return response, nil
}

// Last devuelve la última respuesta grabada.
func (current *recorder) Last() *exchange {
	current.mutex.Lock()
	defer current.mutex.Unlock()
	return current.last
}

// newCloud arma una nube vacía con la hora dada. limits son los límites de peticiones: las
// pruebas de escenarios los apagan con el valor cero.
//
// Su nombre público es el de los vectores del contrato («cloud.sicrat.com»), que es el host
// que firman los clientes de estas pruebas (ver newClient).
func newCloud(t testing.TB, start time.Time, limits httpapi.Limits) *testCloud {
	t.Helper()
	return buildCloud(t, start, limits, false)
}

// newLocalCloud arma una nube como la de newCloud, pero cuyo nombre público es la dirección
// del servidor de la prueba (127.0.0.1 con su puerto). Es para los clientes que firman con el
// host de la dirección a la que llaman, como hace el simulador de punto de venta y como hará
// AD-EL POS.
func newLocalCloud(t testing.TB, start time.Time, limits httpapi.Limits) *testCloud {
	t.Helper()
	return buildCloud(t, start, limits, true)
}

// buildCloud arma la nube de una prueba. Con ownHost su nombre público es la dirección de su
// propio servidor; sin él, el de los vectores.
func buildCloud(t testing.TB, start time.Time, limits httpapi.Limits, ownHost bool) *testCloud {
	t.Helper()
	vectors := loadVectors(t)
	database := testdb.Open(t)
	database.Reset(t)

	export, err := licensing.ParseKeyExport(vectors.TrustedKeys)
	if err != nil {
		t.Fatalf("las llaves de confianza de los vectores no se pudieron leer: %v", err)
	}
	// El servidor se crea sin arrancar: así se conoce su dirección antes de armar la API.
	server := httptest.NewUnstartedServer(nil)
	t.Cleanup(server.Close)
	host := vectors.Host
	if ownHost {
		host = server.Listener.Addr().String()
	}
	fake := clock.NewFake(start)
	trust := state.Trust{Environment: vectors.Environment, Keys: export.Keys}
	server.Config.Handler = dumpResponses(httpapi.New(httpapi.Options{
		Environment:         vectors.Environment,
		PublicHost:          host,
		Pool:                database.App,
		Clock:               fake,
		Keys:                export.Keys,
		ClockWarningSeconds: 24 * 3600,
		Limits:              limits,
	}))
	server.Start()

	return &testCloud{
		t:        t,
		vectors:  vectors,
		database: database,
		clock:    fake,
		server:   server,
		admin: &admin.Admin{
			Pool:        database.Owner,
			Clock:       fake,
			Actor:       "admin:pruebas",
			Trust:       trust,
			LinkCodeTTL: 24 * time.Hour,
			// El plazo de una aprobación de reemplazo, el de la nube por omisión.
			ReplacementApprovalTTL: 7 * 24 * time.Hour,
		},
		trust:   trust,
		clients: map[string]*installationClient{},
	}
}

// --- Las respuestas del servicio, para validarlas contra los esquemas -------------------

// responsesOutEnv es la variable con la ruta de un archivo donde estas pruebas guardan cada
// respuesta de la API: un renglón JSON por respuesta. Con ese archivo,
// «scripts/validate-contract.sh --with-service» comprueba que las respuestas reales del
// servicio cumplen los esquemas del contrato. Sin la variable no se guarda nada.
const responsesOutEnv = "ADELCLOUD_RESPONSES_OUT"

// dumpMutex ordena las escrituras al archivo de respuestas.
var dumpMutex sync.Mutex

// dumpedResponse es un renglón del archivo de respuestas.
type dumpedResponse struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Status int    `json:"status"`
	// Body es el cuerpo de la respuesta, si es JSON. Si no lo es, va como texto en BodyText.
	Body     json.RawMessage `json:"body,omitempty"`
	BodyText string          `json:"body_text,omitempty"`
}

// dumpingWriter deja pasar la respuesta y conserva una copia de su estado y de su cuerpo.
type dumpingWriter struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

// WriteHeader recuerda el estado HTTP.
func (writer *dumpingWriter) WriteHeader(status int) {
	writer.status = status
	writer.ResponseWriter.WriteHeader(status)
}

// Write copia el cuerpo.
func (writer *dumpingWriter) Write(data []byte) (int, error) {
	writer.body.Write(data)
	return writer.ResponseWriter.Write(data)
}

// dumpResponses envuelve la API para guardar cada respuesta en el archivo de responsesOutEnv.
// Si la variable no está puesta, devuelve la API tal cual.
func dumpResponses(api http.Handler) http.Handler {
	path := os.Getenv(responsesOutEnv)
	if path == "" {
		return api
	}
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		writer := &dumpingWriter{ResponseWriter: response, status: http.StatusOK}
		api.ServeHTTP(writer, request)
		if writer.body.Len() == 0 {
			// No se respondió nada: quien llamó cerró la conexión antes.
			return
		}
		entry := dumpedResponse{Method: request.Method, Path: request.URL.Path, Status: writer.status}
		if json.Valid(writer.body.Bytes()) {
			entry.Body = writer.body.Bytes()
		} else {
			entry.BodyText = writer.body.String()
		}
		line, err := json.Marshal(entry)
		if err != nil {
			return
		}
		dumpMutex.Lock()
		defer dumpMutex.Unlock()
		file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return
		}
		defer file.Close()
		_, _ = file.Write(append(line, '\n'))
	})
}

// client devuelve el cliente de una instalación de los vectores, por su nombre.
func (cloud *testCloud) client(name string) *installationClient {
	cloud.t.Helper()
	if existing, found := cloud.clients[name]; found {
		return existing
	}
	for _, installation := range cloud.vectors.Installations {
		if installation.Name != name {
			continue
		}
		seed, err := hex.DecodeString(installation.SeedHex)
		if err != nil {
			cloud.t.Fatalf("la semilla de %s no es hexadecimal: %v", name, err)
		}
		created := cloud.newClient(installation.ServerID, installation.PublicKey, ed25519.NewKeyFromSeed(seed))
		cloud.clients[name] = created
		return created
	}
	cloud.t.Fatalf("los vectores no traen la instalación %q", name)
	return nil
}

// newClient arma el cliente de una instalación cualquiera, con su par y su llave privada.
func (cloud *testCloud) newClient(serverID string, publicKey string, privateKey ed25519.PrivateKey) *installationClient {
	current := &recorder{}
	return &installationClient{
		Client: &cloudcontract.Client{
			BaseURL:     cloud.server.URL + "/api/v1",
			Environment: cloud.vectors.Environment,
			// El host firmado es el de los vectores, no el del servidor local de la prueba.
			Host:       cloud.vectors.Host,
			ServerID:   serverID,
			PublicKey:  publicKey,
			Sign:       func(message []byte) ([]byte, error) { return ed25519.Sign(privateKey, message), nil },
			HTTPClient: &http.Client{Transport: current, Timeout: 5 * time.Minute},
			Now: func() time.Time {
				if !cloud.posTime.IsZero() {
					return cloud.posTime
				}
				return cloud.clock.Now()
			},
		},
		recorder: current,
	}
}

// installationName devuelve el nombre de la instalación de los vectores con ese server_id.
func (cloud *testCloud) installationName(serverID string) string {
	for _, installation := range cloud.vectors.Installations {
		if installation.ServerID == serverID {
			return installation.Name
		}
	}
	return serverID
}

// context devuelve un contexto con tiempo de sobra para una operación de prueba.
func testContext(t testing.TB) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// mustInstant convierte un instante del contrato.
func mustInstant(t testing.TB, text string) time.Time {
	t.Helper()
	instant, ok := cloudcontract.ParseInstant(text)
	if !ok {
		t.Fatalf("instante inválido en la prueba: %q", text)
	}
	return instant
}

// apiError devuelve el error de la nube que hay en err, o nil si no es uno.
func apiError(err error) *cloudcontract.APIError {
	var rejected *cloudcontract.APIError
	if errors.As(err, &rejected) {
		return rejected
	}
	return nil
}

// --- Preparación con los comandos de administración -------------------------------------

// tenant es una cuenta con una sucursal, creada para una prueba.
type tenant struct {
	AccountID string
	BranchID  string
}

// createTenant crea una cuenta y una sucursal con la licencia indicada.
func (cloud *testCloud) createTenant(name string, licenseID string) tenant {
	cloud.t.Helper()
	ctx := testContext(cloud.t)
	account, err := cloud.admin.CreateAccount(ctx, name, "dueno@example.com")
	if err != nil {
		cloud.t.Fatalf("no se pudo crear la cuenta: %v", err)
	}
	branch, err := cloud.admin.CreateBranch(ctx, account.ID, "Centro", licenseID)
	if err != nil {
		cloud.t.Fatalf("no se pudo crear la sucursal: %v", err)
	}
	return tenant{AccountID: account.ID, BranchID: branch.ID}
}

// link genera una clave de conexión para la sucursal y vincula a la instalación.
func (cloud *testCloud) link(client *installationClient, branchID string, licenseJWS string) *cloudcontract.LinkResponse {
	cloud.t.Helper()
	ctx := testContext(cloud.t)
	code, err := cloud.admin.GenerateLinkCode(ctx, branchID)
	if err != nil {
		cloud.t.Fatalf("no se pudo generar la clave de conexión: %v", err)
	}
	response, err := client.Link(ctx, code.Code, licenseJWS, "0.19.0")
	if err != nil {
		cloud.t.Fatalf("no se pudo vincular: %v", err)
	}
	return response
}

// --- Lotes de prueba --------------------------------------------------------------------

// testEpoch es la época de datos que usan las pruebas que arman sus propios lotes.
const testEpoch = "5f2b0f7c9a3d4e1b8c6a7d2e9f0a1b3c"

// roleRecord arma un registro válido del tipo «roles», el más pequeño del contrato.
func roleRecord(id string, version int64, name string) map[string]any {
	return map[string]any{
		"type":    "roles",
		"id":      id,
		"version": version,
		"deleted": false,
		"data":    map[string]any{"id": id, "code": "role_" + id[:8], "name": name},
	}
}

// sampleRecord arma un registro válido de cualquier tipo del contrato, con los datos de
// muestra de la implementación de referencia y los cambios que se indiquen.
func sampleRecord(t testing.TB, typeName string, id string, version int64, overrides map[string]any) map[string]any {
	t.Helper()
	recordType := cloudcontract.LookupRecordType(typeName)
	if recordType == nil {
		t.Fatalf("el contrato no conoce el tipo %q", typeName)
	}
	return map[string]any{
		"type":    typeName,
		"id":      id,
		"version": version,
		"deleted": false,
		"data":    cloudcontract.SampleData(recordType, overrides),
	}
}

// batchBody arma el JSON de un lote con los registros dados.
func batchBody(t testing.TB, batchID string, epoch string, stream string, sequence int64, history map[string]any, records []map[string]any) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"schema_version":     "1.0",
		"batch_id":           batchID,
		"data_epoch":         epoch,
		"stream":             stream,
		"sequence":           sequence,
		"created_at":         "2026-12-01T17:59:00.000000Z",
		"app_version":        "0.19.0",
		"pos_schema_version": 32,
		"history":            history,
		"records":            records,
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// --- Consultas de comprobación (con el usuario dueño) -----------------------------------

// count ejecuta una consulta que devuelve un número.
func (cloud *testCloud) count(query string, arguments ...any) int64 {
	cloud.t.Helper()
	var total int64
	if err := cloud.database.Owner.QueryRow(testContext(cloud.t), query, arguments...).Scan(&total); err != nil {
		cloud.t.Fatalf("falló la consulta de comprobación %q: %v", query, err)
	}
	return total
}

// exec ejecuta una orden con el usuario dueño.
func (cloud *testCloud) exec(statement string, arguments ...any) {
	cloud.t.Helper()
	if _, err := cloud.database.Owner.Exec(testContext(cloud.t), statement, arguments...); err != nil {
		cloud.t.Fatalf("falló la orden %q: %v", statement, err)
	}
}

// alertCount devuelve cuántas alertas de un tipo existen.
func (cloud *testCloud) alertCount(alertType string) int64 {
	cloud.t.Helper()
	return cloud.count("SELECT count(*) FROM ops.alerts WHERE type = $1", alertType)
}

// --- Comparación parcial de JSON --------------------------------------------------------

// decodeJSON decodifica conservando los números tal como vienen.
func decodeJSON(raw []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return value, nil
}

// matchJSON compara lo esperado con lo recibido, como lo define «scenario_format» en los
// vectores: un objeto esperado debe estar contenido en el recibido (que puede traer más
// claves); las listas se comparan completas, elemento por elemento; lo demás debe ser igual.
// Devuelve las diferencias, cada una con su ruta.
func matchJSON(path string, expected any, actual any) []string {
	switch want := expected.(type) {
	case map[string]any:
		got, ok := actual.(map[string]any)
		if !ok {
			return []string{fmt.Sprintf("%s: se esperaba un objeto y llegó %s", path, describeJSON(actual))}
		}
		keys := make([]string, 0, len(want))
		for key := range want {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		var differences []string
		for _, key := range keys {
			value, present := got[key]
			if !present {
				differences = append(differences, fmt.Sprintf("%s.%s: falta", path, key))
				continue
			}
			differences = append(differences, matchJSON(path+"."+key, want[key], value)...)
		}
		return differences
	case []any:
		got, ok := actual.([]any)
		if !ok {
			return []string{fmt.Sprintf("%s: se esperaba una lista y llegó %s", path, describeJSON(actual))}
		}
		if len(got) != len(want) {
			return []string{fmt.Sprintf("%s: se esperaban %d elementos y llegaron %d: %s", path, len(want), len(got), describeJSON(actual))}
		}
		var differences []string
		for index := range want {
			differences = append(differences, matchJSON(fmt.Sprintf("%s[%d]", path, index), want[index], got[index])...)
		}
		return differences
	case json.Number:
		got, ok := actual.(json.Number)
		if !ok || !sameNumber(want, got) {
			return []string{fmt.Sprintf("%s: se esperaba %s y llegó %s", path, want, describeJSON(actual))}
		}
		return nil
	default:
		if expected != actual {
			return []string{fmt.Sprintf("%s: se esperaba %s y llegó %s", path, describeJSON(expected), describeJSON(actual))}
		}
		return nil
	}
}

// sameNumber compara dos números JSON por su valor.
func sameNumber(left json.Number, right json.Number) bool {
	first, okFirst := new(big.Rat).SetString(left.String())
	second, okSecond := new(big.Rat).SetString(right.String())
	return okFirst && okSecond && first.Cmp(second) == 0
}

// describeJSON muestra un valor JSON en un mensaje de prueba.
func describeJSON(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	text := string(encoded)
	if len(text) > 400 {
		text = text[:400] + "…"
	}
	return text
}

// expectMatch falla la prueba si lo recibido no contiene lo esperado.
func expectMatch(t testing.TB, what string, expected []byte, actual []byte) {
	t.Helper()
	want, err := decodeJSON(expected)
	if err != nil {
		t.Fatalf("%s: lo esperado no es JSON: %v", what, err)
	}
	got, err := decodeJSON(actual)
	if err != nil {
		t.Errorf("%s: la respuesta no es JSON: %v (%s)", what, err, strings.TrimSpace(string(actual)))
		return
	}
	for _, difference := range matchJSON("respuesta", want, got) {
		t.Errorf("%s: %s", what, difference)
	}
}
