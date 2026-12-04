package licensing

// Prueba de equivalencia: este paquete debe dar exactamente los mismos resultados que el
// verificador de referencia del contrato de licencias v1.1.1, con sus propios archivos de
// prueba (third_party/.../fixtures/vectors.json). Hace el trabajo de verify/main.go.

import (
	"bufio"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// thirdPartyDir es la copia fiel del contrato de licencias, vista desde este paquete.
const thirdPartyDir = "../../third_party/adelpos-license-contract-v1.1.1"

// Formas de los casos de vectors.json. Solo los campos que usa esta prueba.
type (
	vectorSigningKey struct {
		Kid         string `json:"kid"`
		Environment string `json:"environment"`
		SeedHex     string `json:"seed_hex"`
		PublicKey   string `json:"public_key"`
	}
	vectorInstallation struct {
		Name      string `json:"name"`
		ServerID  string `json:"server_id"`
		SeedHex   string `json:"seed_hex"`
		PublicKey string `json:"public_key"`
	}
	vectorLicense struct {
		Name         string          `json:"name"`
		Installation string          `json:"installation"`
		Content      json.RawMessage `json:"content"`
		JWS          string          `json:"jws"`
		SHA256       string          `json:"sha256"`
	}
	vectorVerifier struct {
		Environment  string `json:"environment"`
		Installation string `json:"installation"`
	}
	vectorNegative struct {
		Name          string         `json:"name"`
		JWS           string         `json:"jws"`
		Verifier      vectorVerifier `json:"verifier"`
		ExpectedError string         `json:"expected_error"`
	}
	vectorAccepted struct {
		LicenseID string `json:"license_id"`
		Revision  int64  `json:"license_revision"`
		SHA256    string `json:"sha256"`
	}
	vectorRevision struct {
		Name         string          `json:"name"`
		Installation string          `json:"installation"`
		Accepted     *vectorAccepted `json:"accepted"`
		JWS          string          `json:"jws"`
		Expected     string          `json:"expected"`
	}
	vectorState struct {
		Name          string  `json:"name"`
		License       string  `json:"license"`
		LocalClock    string  `json:"local_clock"`
		LastTrusted   *string `json:"last_trusted_time"`
		ExpectedState string  `json:"expected_state"`
	}
	vectorFeature struct {
		Name           string `json:"name"`
		License        string `json:"license"`
		Feature        string `json:"feature"`
		Now            string `json:"now"`
		ExpectedActive bool   `json:"expected_active"`
		ExpectedReason string `json:"expected_reason"`
	}
	vectorUnlock struct {
		Name        string         `json:"name"`
		PresentedAs string         `json:"presented_as"`
		JWS         string         `json:"jws"`
		Verifier    vectorVerifier `json:"verifier"`
		Expected    string         `json:"expected"`
	}
	vectorSet struct {
		Version             string               `json:"fixture_version"`
		SigningKeys         []vectorSigningKey   `json:"signing_keys"`
		Installations       []vectorInstallation `json:"installations"`
		Licenses            []vectorLicense      `json:"licenses"`
		Negative            []vectorNegative     `json:"negative_licenses"`
		Revisions           []vectorRevision     `json:"revision_cases"`
		States              []vectorState        `json:"temporal_states"`
		FeatureLicenses     []vectorLicense      `json:"feature_licenses"`
		FeatureEdgeLicenses []vectorLicense      `json:"feature_edge_licenses"`
		FeatureNegative     []vectorNegative     `json:"feature_negative_licenses"`
		FeatureCases        []vectorFeature      `json:"feature_cases"`
		UnlockCases         []vectorUnlock       `json:"unlock_cases"`
	}
)

// vectorWorld reúne lo que comparten todas las pruebas: los casos, las instalaciones y las
// llaves de confianza de cada entorno.
type vectorWorld struct {
	set           vectorSet
	installations map[string]Installation
	trusted       map[string]map[string]TrustedKey
	cloudKeys     map[string]map[string]ed25519.PublicKey
}

// loadVectors lee vectors.json y prepara las llaves, comprobando que cada llave pública
// publicada sale de su semilla pública.
func loadVectors(t *testing.T) *vectorWorld {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(thirdPartyDir, "contracts/v1/fixtures/vectors.json"))
	if err != nil {
		t.Fatalf("no se pudieron leer los archivos de prueba del contrato de licencias: %v", err)
	}
	world := &vectorWorld{
		installations: map[string]Installation{},
		trusted:       map[string]map[string]TrustedKey{"test": {}, "production": {}},
		cloudKeys:     map[string]map[string]ed25519.PublicKey{"test": {}, "production": {}},
	}
	if err := json.Unmarshal(raw, &world.set); err != nil {
		t.Fatalf("vectors.json no es JSON válido: %v", err)
	}
	if world.set.Version != "1.1" {
		t.Fatalf("se esperaban archivos de prueba 1.1 y son %q", world.set.Version)
	}
	for _, installation := range world.set.Installations {
		checkSeed(t, installation.Name, installation.SeedHex, installation.PublicKey)
		world.installations[installation.Name] = Installation{
			ServerID:  installation.ServerID,
			PublicKey: installation.PublicKey,
		}
	}
	for _, key := range world.set.SigningKeys {
		checkSeed(t, key.Kid, key.SeedHex, key.PublicKey)
		public, _ := decodeBase64URL(key.PublicKey)
		world.trusted[key.Environment][key.Kid] = TrustedKey{
			Environment: key.Environment,
			PublicKey:   ed25519.PublicKey(public),
		}
		world.cloudKeys[key.Environment][key.Kid] = ed25519.PublicKey(public)
	}
	return world
}

// verifier arma el verificador original para un entorno y una instalación.
func (w *vectorWorld) verifier(environment, installation string) Verifier {
	return Verifier{
		Environment:  environment,
		Keys:         w.trusted[environment],
		Installation: w.installations[installation],
	}
}

// validLicenses son todas las licencias que deben aceptarse: las de la 1.0, las de la 1.1 con
// funciones y las que el servidor nunca firma pero un cliente 1.1 acepta.
func (w *vectorWorld) validLicenses() []vectorLicense {
	all := append([]vectorLicense{}, w.set.Licenses...)
	all = append(all, w.set.FeatureLicenses...)
	all = append(all, w.set.FeatureEdgeLicenses...)
	return all
}

// acceptAll verifica todas las licencias válidas con el verificador original y las devuelve
// por nombre.
func (w *vectorWorld) acceptAll(t *testing.T) map[string]*License {
	t.Helper()
	accepted := map[string]*License{}
	for _, item := range w.validLicenses() {
		license, err := w.verifier("test", item.Installation).Verify(item.JWS, nil)
		if err != nil {
			t.Fatalf("licencia %s: se rechazó (%v)", item.Name, err)
		}
		accepted[item.Name] = license
	}
	return accepted
}

// checkSeed comprueba que la llave pública publicada sale de su semilla pública.
func checkSeed(t *testing.T, name, seedHex, publicKey string) {
	t.Helper()
	seed, err := hex.DecodeString(seedHex)
	if err != nil || len(seed) != ed25519.SeedSize {
		t.Fatalf("llave %s: semilla inválida", name)
	}
	derived := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	public, canonical := decodeBase64URL(publicKey)
	if !canonical || !derived.Equal(ed25519.PublicKey(public)) {
		t.Fatalf("llave %s: la pública no corresponde a su semilla", name)
	}
}

// parseInstant lee un instante de los casos.
func parseInstant(t *testing.T, text string) time.Time {
	t.Helper()
	instant, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		t.Fatalf("instante inválido en los casos: %q", text)
	}
	return instant
}

// TestCopiedFilesMatchOrigin comprueba que license.go, features.go y state.go son el
// original, con el único cambio permitido: la línea «package».
func TestCopiedFilesMatchOrigin(t *testing.T) {
	for _, name := range []string{"license.go", "features.go", "state.go"} {
		original, err := os.ReadFile(filepath.Join(thirdPartyDir, "contracts/v1/verify", name))
		if err != nil {
			t.Fatalf("%s: no se pudo leer el original: %v", name, err)
		}
		copied, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("%s: no se pudo leer la copia: %v", name, err)
		}
		expected := strings.Replace(string(original), "package main\n", "package licensing\n", 1)
		if expected == string(original) {
			t.Fatalf("%s: el original no tiene la línea «package main»", name)
		}
		if string(copied) != expected {
			t.Errorf("%s: la copia difiere del original en algo más que la línea «package»", name)
		}
	}
}

// TestThirdPartyCopyIsIntact vuelve a calcular el SHA-256 de cada archivo listado en el
// ORIGEN.md de third_party/. Así se nota si alguien modificó la copia del contrato.
func TestThirdPartyCopyIsIntact(t *testing.T) {
	origin, err := os.Open(filepath.Join(thirdPartyDir, "ORIGEN.md"))
	if err != nil {
		t.Fatalf("no se pudo leer ORIGEN.md: %v", err)
	}
	defer origin.Close()

	row := regexp.MustCompile("^\\| `([^`]+)` \\| `([0-9a-f]{64})` \\|$")
	listed := map[string]bool{}
	scanner := bufio.NewScanner(origin)
	for scanner.Scan() {
		match := row.FindStringSubmatch(scanner.Text())
		if match == nil {
			continue
		}
		listed[match[1]] = true
		content, err := os.ReadFile(filepath.Join(thirdPartyDir, match[1]))
		if err != nil {
			t.Errorf("%s: está en ORIGEN.md pero no se pudo leer: %v", match[1], err)
			continue
		}
		sum := sha256.Sum256(content)
		if hex.EncodeToString(sum[:]) != match[2] {
			t.Errorf("%s: su contenido cambió respecto a ORIGEN.md", match[1])
		}
	}
	if len(listed) == 0 {
		t.Fatal("ORIGEN.md no lista ningún archivo")
	}

	// El contrato mismo, con el SHA-256 que cita la guía de integración de la nube.
	contract, err := os.ReadFile(filepath.Join(thirdPartyDir, "docs/CONTRATO_LICENCIAS_ADEL_POS.md"))
	if err != nil {
		t.Fatalf("no se pudo leer el contrato de licencias: %v", err)
	}
	sum := sha256.Sum256(contract)
	const expected = "4c9ca4f6fea4e35c2c09549d6772a9c3e807aa8a778e47a921faeedad4459ef0"
	if hex.EncodeToString(sum[:]) != expected {
		t.Errorf("el contrato de licencias no es el de la v1.1.1")
	}

	// Ningún archivo de más: todo lo que hay en la carpeta está en la lista.
	err = filepath.WalkDir(thirdPartyDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		relative, _ := filepath.Rel(thirdPartyDir, path)
		relative = filepath.ToSlash(relative)
		if relative != "ORIGEN.md" && !listed[relative] {
			t.Errorf("%s: está en la carpeta pero no en ORIGEN.md", relative)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("no se pudo recorrer la carpeta: %v", err)
	}
}

// TestValidLicenses: las licencias válidas se aceptan, su contenido verificado es el
// publicado y su archivo .lic es ese mismo JWS.
func TestValidLicenses(t *testing.T) {
	world := loadVectors(t)
	for _, item := range world.validLicenses() {
		license, err := world.verifier("test", item.Installation).Verify(item.JWS, nil)
		if err != nil {
			t.Errorf("licencia %s: se rechazó (%v)", item.Name, err)
			continue
		}
		checkContent(t, item, license)
		file, err := os.ReadFile(filepath.Join(thirdPartyDir, "contracts/v1/fixtures/licenses", item.Name+".lic"))
		if err != nil || string(file) != item.JWS {
			t.Errorf("licencia %s: el archivo .lic no coincide", item.Name)
		}
	}
	if total := len(world.validLicenses()); total != 38 {
		t.Errorf("se esperaban 38 licencias válidas en los archivos de prueba y hay %d", total)
	}
}

// checkContent compara la licencia verificada con el contenido publicado.
func checkContent(t *testing.T, item vectorLicense, license *License) {
	t.Helper()
	var expected struct {
		SchemaVersion   string  `json:"schema_version"`
		LicenseID       string  `json:"license_id"`
		LicenseType     string  `json:"license_type"`
		BillingPeriod   *string `json:"billing_period"`
		LicenseStatus   string  `json:"license_status"`
		StatusReason    *string `json:"status_reason"`
		LicenseRevision int64   `json:"license_revision"`
		ExpiresAt       *string `json:"expires_at"`
		GraceDays       int64   `json:"grace_days"`
		Plan            struct {
			PlanID string `json:"plan_id"`
			Custom bool   `json:"custom"`
		} `json:"plan"`
		Limits struct {
			CashRegisters   int64 `json:"cash_registers"`
			OrderTakers     int64 `json:"order_takers"`
			KitchenDisplays int64 `json:"kitchen_displays"`
		} `json:"limits"`
		Features     map[string]bool            `json:"features"`
		FeatureTerms map[string]json.RawMessage `json:"feature_terms"`
	}
	if err := json.Unmarshal(item.Content, &expected); err != nil {
		t.Errorf("licencia %s: contenido publicado ilegible", item.Name)
		return
	}
	// En la 1.0, «feature_terms» se trata como vacío aunque llegue.
	expectedTerms := len(expected.FeatureTerms)
	if expected.SchemaVersion == "1.0" {
		expectedTerms = 0
	}
	same := expected.LicenseID == license.LicenseID &&
		expected.LicenseType == license.LicenseType &&
		equalText(expected.BillingPeriod, license.BillingPeriod) &&
		expected.LicenseStatus == license.LicenseStatus &&
		equalText(expected.StatusReason, license.StatusReason) &&
		expected.LicenseRevision == license.LicenseRevision &&
		expected.GraceDays == license.GraceDays &&
		expected.Plan.PlanID == license.Plan.PlanID &&
		expected.Plan.Custom == license.Plan.Custom &&
		expected.Limits.CashRegisters == license.Limits.CashRegisters &&
		expected.Limits.OrderTakers == license.Limits.OrderTakers &&
		expected.Limits.KitchenDisplays == license.Limits.KitchenDisplays &&
		len(expected.Features) == len(license.Features) &&
		expectedTerms == len(license.FeatureTerms) &&
		item.SHA256 == license.SHA256
	for feature := range expected.Features {
		same = same && license.Features[feature]
	}
	if (expected.ExpiresAt == nil) != (license.ExpiresAt == nil) {
		same = false
	}
	if expected.ExpiresAt != nil && license.ExpiresAt != nil {
		parsed, err := time.Parse(time.RFC3339Nano, *expected.ExpiresAt)
		same = same && err == nil && parsed.Equal(*license.ExpiresAt)
	}
	if !same {
		t.Errorf("licencia %s: el contenido verificado no es el publicado (%s)", item.Name, license.describe())
	}
}

// equalText dice si dos textos opcionales son iguales: los dos nulos, o los dos con el
// mismo valor.
func equalText(left, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

// TestNegativeLicenses: las licencias inválidas se rechazan, y por el motivo esperado.
func TestNegativeLicenses(t *testing.T) {
	world := loadVectors(t)
	cases := append([]vectorNegative{}, world.set.Negative...)
	cases = append(cases, world.set.FeatureNegative...)
	for _, item := range cases {
		_, err := world.verifier(item.Verifier.Environment, item.Verifier.Installation).Verify(item.JWS, nil)
		if code := ReasonOf(err); code != item.ExpectedError {
			t.Errorf("caso negativo %s: se esperaba %s y resultó %s", item.Name, item.ExpectedError, code)
		}
	}
	if len(world.set.Negative) != 17 || len(world.set.FeatureNegative) != 6 {
		t.Errorf("se esperaban 17 y 6 casos negativos y hay %d y %d",
			len(world.set.Negative), len(world.set.FeatureNegative))
	}

	// Aunque una nube de producción cargara por error una llave de pruebas, no la acepta:
	// además de conocer la llave, comprueba que sea de su propio entorno.
	mixed := Verifier{
		Environment:  "production",
		Keys:         world.trusted["test"],
		Installation: world.installations["installation-fixture-a"],
	}
	if _, err := mixed.Verify(world.set.Licenses[0].JWS, nil); ReasonOf(err) != ErrUnknownKid {
		t.Errorf("un verificador de producción aceptó una llave de pruebas (%s)", ReasonOf(err))
	}
}

// TestRevisionCases: la revisión nunca retrocede.
func TestRevisionCases(t *testing.T) {
	world := loadVectors(t)
	for _, item := range world.set.Revisions {
		var previous *Accepted
		if item.Accepted != nil {
			previous = &Accepted{
				LicenseID: item.Accepted.LicenseID,
				Revision:  item.Accepted.Revision,
				SHA256:    item.Accepted.SHA256,
			}
		}
		_, err := world.verifier("test", item.Installation).Verify(item.JWS, previous)
		if code := ReasonOf(err); code != item.Expected {
			t.Errorf("caso de revisión %s: se esperaba %s y resultó %s", item.Name, item.Expected, code)
		}
	}
	if len(world.set.Revisions) != 10 {
		t.Errorf("se esperaban 10 casos de revisión y hay %d", len(world.set.Revisions))
	}
}

// TestTemporalStates: el estado temporal con ahora_efectivo = máximo(reloj, última hora confiable).
func TestTemporalStates(t *testing.T) {
	world := loadVectors(t)
	accepted := world.acceptAll(t)
	for _, item := range world.set.States {
		license, known := accepted[item.License]
		if !known {
			t.Errorf("estado %s: licencia desconocida", item.Name)
			continue
		}
		clock := parseInstant(t, item.LocalClock)
		var lastTrusted *time.Time
		if item.LastTrusted != nil {
			parsed := parseInstant(t, *item.LastTrusted)
			lastTrusted = &parsed
		}
		if state := TemporalState(license, clock, lastTrusted); state != item.ExpectedState {
			t.Errorf("estado %s: se esperaba %s y resultó %s", item.Name, item.ExpectedState, state)
		}
	}
	if len(world.set.States) != 13 {
		t.Errorf("se esperaban 13 estados temporales y hay %d", len(world.set.States))
	}
}

// TestFeatureCases: la regla de «función activa» en instantes exactos.
func TestFeatureCases(t *testing.T) {
	world := loadVectors(t)
	accepted := world.acceptAll(t)
	for _, item := range world.set.FeatureCases {
		license, known := accepted[item.License]
		if !known {
			t.Errorf("función %s: licencia desconocida", item.Name)
			continue
		}
		now := parseInstant(t, item.Now)
		result := EvaluateFeature(license, item.Feature, now)
		if result.Active != item.ExpectedActive || result.Reason != item.ExpectedReason {
			t.Errorf("función %s: se esperaba %t (%s) y resultó %t (%s)",
				item.Name, item.ExpectedActive, item.ExpectedReason, result.Active, result.Reason)
		}
		// La función de la nube da lo mismo cuando se pregunta por «cloud».
		if item.Feature == CloudFeature {
			if viaCloud := CloudStatus(license, now); viaCloud != result {
				t.Errorf("función %s: CloudStatus difiere de EvaluateFeature", item.Name)
			}
		}
	}
	if len(world.set.FeatureCases) != 39 {
		t.Errorf("se esperaban 39 evaluaciones de funciones y hay %d", len(world.set.FeatureCases))
	}
}

// headerType lee el «typ» del encabezado de un JWS, sin verificar nada.
func headerType(jws string) string {
	segments := strings.Split(jws, ".")
	if len(segments) != 3 {
		return ""
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(segments[0])
	if err != nil {
		return ""
	}
	var header struct {
		Typ string `json:"typ"`
	}
	if json.Unmarshal(headerJSON, &header) != nil {
		return ""
	}
	return header.Typ
}

// TestUnlocksAreNeverLicenses: cada desbloqueo de hora presentado como licencia se rechaza.
// La nube no acepta desbloqueos (INTEGRACION_CLOUD.md, sección 3).
func TestUnlocksAreNeverLicenses(t *testing.T) {
	world := loadVectors(t)
	unlocks := 0
	for _, item := range world.set.UnlockCases {
		v := world.verifier(item.Verifier.Environment, item.Verifier.Installation)
		if item.PresentedAs == "license" {
			// El caso que los archivos de prueba ya presentan como licencia, con su motivo.
			_, err := v.Verify(item.JWS, nil)
			if code := ReasonOf(err); code != item.Expected {
				t.Errorf("desbloqueo %s: se esperaba %s y resultó %s", item.Name, item.Expected, code)
			}
		}
		// Un caso de la lista puede traer una licencia presentada como desbloqueo: esa sí es
		// una licencia y no entra en esta comprobación.
		if headerType(item.JWS) != "adelpos-unlock+jws" {
			continue
		}
		unlocks++
		if _, err := v.Verify(item.JWS, nil); err == nil {
			t.Errorf("desbloqueo %s: se aceptó como licencia", item.Name)
		}
		// También a través de la función de la nube, en su propio entorno.
		_, err := VerifyForCloud(item.JWS, item.Verifier.Environment,
			world.cloudKeys[item.Verifier.Environment], world.installations[item.Verifier.Installation], nil)
		if err == nil {
			t.Errorf("desbloqueo %s: VerifyForCloud lo aceptó como licencia", item.Name)
		}
	}
	if unlocks < 20 {
		t.Errorf("se esperaban al menos 20 desbloqueos en unlock_cases y hay %d", unlocks)
	}
}

// TestVerifyForCloudMatchesReference repite todos los casos a través de VerifyForCloud y
// exige el mismo resultado que el verificador original.
func TestVerifyForCloudMatchesReference(t *testing.T) {
	world := loadVectors(t)

	for _, item := range world.validLicenses() {
		license, err := VerifyForCloud(item.JWS, "test", world.cloudKeys["test"],
			world.installations[item.Installation], nil)
		if err != nil {
			t.Errorf("licencia %s: VerifyForCloud la rechazó (%v)", item.Name, err)
			continue
		}
		if license.SHA256 != item.SHA256 {
			t.Errorf("licencia %s: el SHA-256 no coincide", item.Name)
		}
		accepted := AcceptedOf(license)
		if accepted.LicenseID != license.LicenseID || accepted.Revision != license.LicenseRevision ||
			accepted.SHA256 != item.SHA256 {
			t.Errorf("licencia %s: AcceptedOf no refleja la licencia", item.Name)
		}
	}

	negative := append([]vectorNegative{}, world.set.Negative...)
	negative = append(negative, world.set.FeatureNegative...)
	for _, item := range negative {
		_, err := VerifyForCloud(item.JWS, item.Verifier.Environment,
			world.cloudKeys[item.Verifier.Environment], world.installations[item.Verifier.Installation], nil)
		if code := ReasonOf(err); code != item.ExpectedError {
			t.Errorf("caso negativo %s: VerifyForCloud dio %s y se esperaba %s", item.Name, code, item.ExpectedError)
		}
	}

	for _, item := range world.set.Revisions {
		var previous *AcceptedRevision
		if item.Accepted != nil {
			previous = &AcceptedRevision{
				LicenseID: item.Accepted.LicenseID,
				Revision:  item.Accepted.Revision,
				SHA256:    item.Accepted.SHA256,
			}
		}
		_, err := VerifyForCloud(item.JWS, "test", world.cloudKeys["test"],
			world.installations[item.Installation], previous)
		if code := ReasonOf(err); code != item.Expected {
			t.Errorf("caso de revisión %s: VerifyForCloud dio %s y se esperaba %s", item.Name, code, item.Expected)
		}
	}

	// Una nube de producción con las llaves de prueba cargadas por error no acepta nada.
	_, err := VerifyForCloud(world.set.Licenses[0].JWS, "production", world.cloudKeys["test"],
		world.installations["installation-fixture-a"], nil)
	if ReasonOf(err) != ErrUnknownKid && ReasonOf(err) != ErrEnvironment {
		t.Errorf("una nube de producción aceptó una licencia de pruebas (%s)", ReasonOf(err))
	}
}

// TestCloudTerms: las fechas informativas de «cloud» salen de su condición firmada.
func TestCloudTerms(t *testing.T) {
	world := loadVectors(t)
	accepted := world.acceptAll(t)

	until, graceEndsAt, ok := CloudTerms(accepted["cloud-by-plan"])
	if !ok {
		t.Fatal("cloud-by-plan debe traer una condición bien formada")
	}
	if !until.Equal(parseInstant(t, "2026-12-16T06:30:00Z")) ||
		!graceEndsAt.Equal(parseInstant(t, "2026-12-21T06:30:00Z")) {
		t.Errorf("fechas inesperadas: until %s, tolerancia %s", until, graceEndsAt)
	}
	for _, name := range []string{"without-features", "cloud-source-empty", "v1-0-cloud-without-terms"} {
		if _, _, ok := CloudTerms(accepted[name]); ok {
			t.Errorf("%s no debe dar fechas de «cloud»", name)
		}
	}
}

// TestFixtureKeys: las llaves de los archivos de prueba se reconocen por su semilla
// pública, y la exportación de llaves se valida.
func TestFixtureKeys(t *testing.T) {
	world := loadVectors(t)
	for _, key := range world.set.SigningKeys {
		public, _ := decodeBase64URL(key.PublicKey)
		name, isFixture := FixtureKeyName(ed25519.PublicKey(public))
		if !isFixture || name != key.Kid {
			t.Errorf("la llave %s no se reconoció como llave de los archivos de prueba", key.Kid)
		}
		if hex.EncodeToString(FixtureSeed(key.Kid)) != key.SeedHex {
			t.Errorf("la semilla de %s no coincide con la publicada", key.Kid)
		}
	}
	other := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)).Public().(ed25519.PublicKey)
	if _, isFixture := FixtureKeyName(other); isFixture {
		t.Error("una llave cualquiera se tomó por llave de los archivos de prueba")
	}

	export, err := ParseKeyExport([]byte(`{"environment":"test","keys":[
		{"kid":"adelpos-test-fixture-a","environment":"test","public_key":"ONJAgyWyVMarxgpOxfzZTXbMrVALippRE1G1ELCWPto"},
		{"kid":"otra","environment":"test","public_key":"` + base64.RawURLEncoding.EncodeToString(other) + `"}]}`))
	if err != nil {
		t.Fatalf("la exportación válida se rechazó: %v", err)
	}
	if found := export.FixtureKeysIn(); len(found) != 1 || found[0] != "adelpos-test-fixture-a" {
		t.Errorf("llaves de prueba detectadas: %v", found)
	}

	invalid := map[string]string{
		"no es JSON":            `{`,
		"entorno desconocido":   `{"environment":"dev","keys":[{"kid":"a","environment":"dev","public_key":"x"}]}`,
		"sin llaves":            `{"environment":"test","keys":[]}`,
		"llave de otro entorno": `{"environment":"test","keys":[{"kid":"a","environment":"production","public_key":"ONJAgyWyVMarxgpOxfzZTXbMrVALippRE1G1ELCWPto"}]}`,
		"kid repetido": `{"environment":"test","keys":[
			{"kid":"a","environment":"test","public_key":"ONJAgyWyVMarxgpOxfzZTXbMrVALippRE1G1ELCWPto"},
			{"kid":"a","environment":"test","public_key":"ONJAgyWyVMarxgpOxfzZTXbMrVALippRE1G1ELCWPto"}]}`,
		"llave mal codificada": `{"environment":"test","keys":[{"kid":"a","environment":"test","public_key":"abc"}]}`,
		"kid vacío":            `{"environment":"test","keys":[{"kid":"","environment":"test","public_key":"ONJAgyWyVMarxgpOxfzZTXbMrVALippRE1G1ELCWPto"}]}`,
	}
	for name, content := range invalid {
		if _, err := ParseKeyExport([]byte(content)); err == nil {
			t.Errorf("exportación inválida aceptada: %s", name)
		}
	}
}
