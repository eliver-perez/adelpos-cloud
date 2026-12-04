// Verificador de referencia del contrato de licencias de AD-EL POS V1.1.
//
// Aplica las reglas que debe aplicar el servidor Go del restaurante (contrato, secciones 4.1,
// 5.6, 9.3 y 10), que también sirven a ADEL POS Cloud (sección 10.1), y las ejecuta contra
// todos los archivos de prueba compartidos:
//
//	go run . ../fixtures/vectors.json
//
// No es un validador de producción: es la base, legible y sin dependencias, de la integración
// de AD-EL POS. Solo usa la biblioteca estándar de Go.
package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type signingKey struct {
	Kid         string `json:"kid"`
	Environment string `json:"environment"`
	SeedHex     string `json:"seed_hex"`
	PublicKey   string `json:"public_key"`
}

type installationKey struct {
	Name      string `json:"name"`
	ServerID  string `json:"server_id"`
	SeedHex   string `json:"seed_hex"`
	PublicKey string `json:"public_key"`
}

type licenseCase struct {
	Name         string          `json:"name"`
	Kid          string          `json:"kid"`
	Installation string          `json:"installation"`
	Content      json.RawMessage `json:"content"`
	HeaderJSON   string          `json:"header_json"`
	ContentJSON  string          `json:"content_json"`
	JWS          string          `json:"jws"`
	SHA256       string          `json:"sha256"`
}

type verifierCase struct {
	Environment  string `json:"environment"`
	Installation string `json:"installation"`
}

type negativeCase struct {
	Name          string       `json:"name"`
	JWS           string       `json:"jws"`
	Verifier      verifierCase `json:"verifier"`
	ExpectedError string       `json:"expected_error"`
}

type acceptedCase struct {
	LicenseID string `json:"license_id"`
	Revision  int64  `json:"license_revision"`
	SHA256    string `json:"sha256"`
}

type revisionCase struct {
	Name         string        `json:"name"`
	Installation string        `json:"installation"`
	Accepted     *acceptedCase `json:"accepted"`
	JWS          string        `json:"jws"`
	Expected     string        `json:"expected"`
}

type stateCase struct {
	Name          string  `json:"name"`
	License       string  `json:"license"`
	LocalClock    string  `json:"local_clock"`
	LastTrusted   *string `json:"last_trusted_time"`
	ExpectedState string  `json:"expected_state"`
}

type proofCase struct {
	Action       string  `json:"action"`
	Installation string  `json:"installation"`
	ChallengeID  string  `json:"challenge_id"`
	Nonce        string  `json:"nonce"`
	ProductID    string  `json:"product_id"`
	ServerID     string  `json:"server_id"`
	ActivationID *string `json:"activation_id"`
	Message      string  `json:"message"`
	Proof        string  `json:"proof"`
}

type requestCase struct {
	Action       string            `json:"action"`
	Installation string            `json:"installation"`
	Payload      map[string]string `json:"payload"`
	Message      string            `json:"message"`
	EnvelopeJSON string            `json:"envelope_json"`
}

// Evaluación de una función en un instante exacto (sección 4.1).
type featureCase struct {
	Name           string `json:"name"`
	License        string `json:"license"`
	Feature        string `json:"feature"`
	Now            string `json:"now"`
	ExpectedActive bool   `json:"expected_active"`
	ExpectedReason string `json:"expected_reason"`
}

// Lo que también debe aceptar, o rechazar por el mismo motivo, el verificador de la etiqueta v1.0.0.
type legacySet struct {
	Tag      string   `json:"tag"`
	Accepted []string `json:"accepted_licenses"`
	Rejected []struct {
		Name          string `json:"name"`
		JWS           string `json:"jws"`
		ExpectedError string `json:"expected_error"`
	} `json:"rejected_licenses"`
}

// Un desbloqueo de hora válido, tal como viaja en su archivo «.unlock».
type unlockFile struct {
	Name         string `json:"name"`
	Kid          string `json:"kid"`
	Installation string `json:"installation"`
	License      string `json:"license"`
	Content      struct {
		IssuedAt string `json:"issued_at"`
	} `json:"content"`
	JWS string `json:"jws"`
}

// Un desbloqueo presentado a una instalación, con lo que esa instalación ya tiene guardado.
type unlockCase struct {
	Name                string       `json:"name"`
	PresentedAs         string       `json:"presented_as"`
	JWS                 string       `json:"jws"`
	Verifier            verifierCase `json:"verifier"`
	LatestLicense       *string      `json:"latest_license"`
	UsedUnlockIDs       []string     `json:"used_unlock_ids"`
	LocalClock          *string      `json:"local_clock"`
	LastTrusted         *string      `json:"last_trusted_time"`
	Expected            string       `json:"expected"`
	ExpectedLastTrusted *string      `json:"expected_last_trusted_time"`
}

// Un paso de un caso de reintento (sección 8.7): la petición y lo que responde el servidor.
type conflictStep struct {
	Challenge struct {
		ChallengeID string `json:"challenge_id"`
		Nonce       string `json:"nonce"`
	} `json:"challenge"`
	ProofMessage string `json:"proof_message"`
	Request      struct {
		RequestID   string `json:"request_id"`
		ProductID   string `json:"product_id"`
		ServerID    string `json:"server_id"`
		ChallengeID string `json:"challenge_id"`
		Proof       string `json:"proof"`
	} `json:"request"`
	ExpectedStatus int `json:"expected_status"`
	ExpectedError  *struct {
		Code      string `json:"code"`
		RequestID string `json:"request_id"`
	} `json:"expected_error"`
}

type conflictCase struct {
	Name         string         `json:"name"`
	Action       string         `json:"action"`
	Installation string         `json:"installation"`
	Steps        []conflictStep `json:"steps"`
}

type fixtureSet struct {
	Version       string            `json:"fixture_version"`
	SigningKeys   []signingKey      `json:"signing_keys"`
	Installations []installationKey `json:"installations"`
	Licenses      []licenseCase     `json:"licenses"`
	Negative      []negativeCase    `json:"negative_licenses"`
	Revisions     []revisionCase    `json:"revision_cases"`
	States        []stateCase       `json:"temporal_states"`
	Proofs        []proofCase       `json:"proofs"`
	Requests      []requestCase     `json:"offline_requests"`

	// Nuevos en la V1.1. Los cobros de ADEL POS Cloud («cloud_charges»), igual que las fechas y las
	// bonificaciones, los calcula solo el servidor de licencias: el verificador no los recalcula.
	FeatureLicenses     []licenseCase  `json:"feature_licenses"`
	FeatureEdgeLicenses []licenseCase  `json:"feature_edge_licenses"`
	FeatureNegative     []negativeCase `json:"feature_negative_licenses"`
	FeatureCases        []featureCase  `json:"feature_cases"`
	Legacy              legacySet      `json:"legacy_compatibility"`
	Unlocks             []unlockFile   `json:"unlocks"`
	UnlockCases         []unlockCase   `json:"unlock_cases"`
	RequestConflicts    []conflictCase `json:"request_conflicts"`
}

// failures junta todo lo que no coincide, para mostrarlo completo al final.
type failures []string

func (f *failures) add(format string, values ...any) {
	*f = append(*f, fmt.Sprintf(format, values...))
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "uso: go run . ../fixtures/vectors.json")
		os.Exit(2)
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var fixtures fixtureSet
	if err := json.Unmarshal(raw, &fixtures); err != nil || fixtures.Version != "1.1" {
		fmt.Fprintln(os.Stderr, "no se pudieron leer los archivos de prueba, versión 1.1")
		os.Exit(2)
	}

	var failed failures
	installations := map[string]Installation{}
	for _, installation := range fixtures.Installations {
		checkSeed(&failed, installation.Name, installation.SeedHex, installation.PublicKey)
		installations[installation.Name] = Installation{ServerID: installation.ServerID, PublicKey: installation.PublicKey}
	}
	// Llaves de confianza de cada entorno: una versión de producción nunca incluye las de pruebas.
	trusted := map[string]map[string]TrustedKey{"test": {}, "production": {}}
	for _, key := range fixtures.SigningKeys {
		checkSeed(&failed, key.Kid, key.SeedHex, key.PublicKey)
		public, _ := decodeBase64URL(key.PublicKey)
		trusted[key.Environment][key.Kid] = TrustedKey{Environment: key.Environment, PublicKey: ed25519.PublicKey(public)}
	}
	verifier := func(environment, installation string) Verifier {
		return Verifier{Environment: environment, Keys: trusted[environment], Installation: installations[installation]}
	}
	directory := filepath.Dir(os.Args[1])

	// Licencias válidas: se aceptan y su contenido es el publicado. Incluye las de la 1.1 con
	// funciones y las que el servidor nunca firma, pero que un cliente 1.1 acepta.
	accepted := map[string]*License{}
	validLicenses := append([]licenseCase{}, fixtures.Licenses...)
	validLicenses = append(validLicenses, fixtures.FeatureLicenses...)
	validLicenses = append(validLicenses, fixtures.FeatureEdgeLicenses...)
	for _, item := range validLicenses {
		// Cada licencia la verifica la instalación a la que va: después de una transferencia, la nueva.
		license, err := verifier("test", item.Installation).Verify(item.JWS, nil)
		if err != nil {
			failed.add("licencia %s: se rechazó (%v)", item.Name, err)
			continue
		}
		accepted[item.Name] = license
		checkContent(&failed, item, license)
		file, err := os.ReadFile(filepath.Join(directory, "licenses", item.Name+".lic"))
		if err != nil || string(file) != item.JWS {
			failed.add("licencia %s: el archivo .lic no coincide", item.Name)
		}
	}

	// Casos negativos: se rechazan, y por el motivo esperado. Los de las funciones también.
	negativeCases := append([]negativeCase{}, fixtures.Negative...)
	negativeCases = append(negativeCases, fixtures.FeatureNegative...)
	for _, item := range negativeCases {
		_, err := verifier(item.Verifier.Environment, item.Verifier.Installation).Verify(item.JWS, nil)
		if code := codeOf(err); code != item.ExpectedError {
			failed.add("caso negativo %s: se esperaba %s y resultó %s", item.Name, item.ExpectedError, code)
		}
	}

	// Aunque una versión de producción incluyera por error una llave de pruebas, no la acepta:
	// además de conocer la llave, comprueba que sea de su propio entorno.
	mixed := Verifier{
		Environment:  "production",
		Keys:         trusted["test"],
		Installation: installations["installation-fixture-a"],
	}
	if len(fixtures.Licenses) > 0 {
		if _, err := mixed.Verify(fixtures.Licenses[0].JWS, nil); codeOf(err) != ErrUnknownKid {
			failed.add("una instalación de producción aceptó una llave de pruebas (%s)", codeOf(err))
		}
	}

	// Regla de la revisión: nunca se retrocede.
	for _, item := range fixtures.Revisions {
		var previous *Accepted
		if item.Accepted != nil {
			previous = &Accepted{
				LicenseID: item.Accepted.LicenseID,
				Revision:  item.Accepted.Revision,
				SHA256:    item.Accepted.SHA256,
			}
		}
		_, err := verifier("test", item.Installation).Verify(item.JWS, previous)
		if code := codeOf(err); code != item.Expected {
			failed.add("caso de revisión %s: se esperaba %s y resultó %s", item.Name, item.Expected, code)
		}
	}

	// Estado temporal con ahora_efectivo = máximo(reloj local, última hora confiable).
	for _, item := range fixtures.States {
		license, known := accepted[item.License]
		clock, errClock := time.Parse(time.RFC3339Nano, item.LocalClock)
		if !known || errClock != nil {
			failed.add("estado %s: caso mal formado", item.Name)
			continue
		}
		var lastTrusted *time.Time
		if item.LastTrusted != nil {
			parsed, err := time.Parse(time.RFC3339Nano, *item.LastTrusted)
			if err != nil {
				failed.add("estado %s: última hora confiable inválida", item.Name)
				continue
			}
			lastTrusted = &parsed
		}
		if state := TemporalState(license, clock, lastTrusted); state != item.ExpectedState {
			failed.add("estado %s: se esperaba %s y resultó %s", item.Name, item.ExpectedState, state)
		}
	}

	// Pruebas de posesión de las cuatro acciones.
	for _, item := range fixtures.Proofs {
		message := ProofMessage(item.Action, item.ChallengeID, item.Nonce, item.ProductID, item.ServerID, item.ActivationID)
		if message != item.Message {
			failed.add("prueba de posesión %s: el mensaje no coincide", item.Action)
		}
		if !VerifyProof(message, item.Proof, installations[item.Installation].PublicKey) {
			failed.add("prueba de posesión %s: la firma no verifica", item.Action)
		}
		if VerifyProof(message+" ", item.Proof, installations[item.Installation].PublicKey) {
			failed.add("prueba de posesión %s: verifica con otro mensaje", item.Action)
		}
	}

	// Solicitudes sin internet de las tres acciones.
	for _, item := range fixtures.Requests {
		payload, err := VerifyOfflineRequest([]byte(item.EnvelopeJSON))
		if err != nil {
			failed.add("solicitud %s: %v", item.Action, err)
			continue
		}
		if len(payload) != len(item.Payload) || payload["action"] != item.Action {
			failed.add("solicitud %s: el contenido no coincide", item.Action)
		}
		for field, value := range item.Payload {
			if payload[field] != value {
				failed.add("solicitud %s: el campo %s no coincide", item.Action, field)
			}
		}
		file, err := os.ReadFile(filepath.Join(directory, "requests", item.Action+".licreq"))
		if err != nil || string(file) != item.EnvelopeJSON {
			failed.add("solicitud %s: el archivo .licreq no coincide", item.Action)
		}
	}

	// Lo nuevo de la V1.1.
	runFeatureCases(&failed, fixtures.FeatureCases, accepted)
	runLegacySet(&failed, fixtures.Legacy, accepted, verifier("test", "installation-fixture-a"))
	runUnlockFiles(&failed, fixtures.Unlocks, accepted, verifier, directory)
	runUnlockCases(&failed, fixtures.UnlockCases, accepted, verifier)
	runRequestConflicts(&failed, fixtures.RequestConflicts, installations)

	if len(failed) > 0 {
		for _, line := range failed {
			fmt.Fprintln(os.Stderr, "FALLA ·", line)
		}
		os.Exit(1)
	}
	fmt.Printf(
		"OK: %d licencias, %d casos negativos, %d casos de revisión, %d estados temporales, "+
			"%d pruebas de posesión y %d solicitudes .licreq.\n",
		len(fixtures.Licenses), len(fixtures.Negative), len(fixtures.Revisions), len(fixtures.States),
		len(fixtures.Proofs), len(fixtures.Requests),
	)
	legacy := "casos para el verificador " + fixtures.Legacy.Tag
	fmt.Printf(
		"OK, de la V1.1: %s, %s, %s, %s, %s, %s, %s y %s.\n",
		count(len(fixtures.FeatureLicenses), "licencia con funciones", "licencias con funciones"),
		count(len(fixtures.FeatureEdgeLicenses), "licencia que solo evalúa el cliente", "licencias que solo evalúa el cliente"),
		count(len(fixtures.FeatureNegative), "caso negativo de funciones", "casos negativos de funciones"),
		count(len(fixtures.FeatureCases), "evaluación de funciones", "evaluaciones de funciones"),
		count(len(fixtures.Legacy.Accepted)+len(fixtures.Legacy.Rejected), legacy, legacy),
		count(len(fixtures.Unlocks), "desbloqueo válido", "desbloqueos válidos"),
		count(len(fixtures.UnlockCases), "caso de desbloqueo", "casos de desbloqueo"),
		count(len(fixtures.RequestConflicts), "caso de reintento", "casos de reintento"),
	)
}

// count escribe una cantidad con la palabra en singular o en plural.
func count(n int, singular, plural string) string {
	if n == 1 {
		return "1 " + singular
	}
	return fmt.Sprintf("%d %s", n, plural)
}

// runFeatureCases evalúa cada función en su instante exacto (sección 4.1).
func runFeatureCases(failed *failures, cases []featureCase, accepted map[string]*License) {
	for _, item := range cases {
		license, known := accepted[item.License]
		now, err := time.Parse(time.RFC3339Nano, item.Now)
		if !known || err != nil {
			failed.add("función %s: caso mal formado", item.Name)
			continue
		}
		result := EvaluateFeature(license, item.Feature, now)
		if result.Active != item.ExpectedActive || result.Reason != item.ExpectedReason {
			failed.add(
				"función %s: se esperaba %t (%s) y resultó %t (%s)",
				item.Name, item.ExpectedActive, item.ExpectedReason, result.Active, result.Reason,
			)
		}
	}
}

// runLegacySet comprueba que este verificador coincide con lo que se espera del de la etiqueta
// v1.0.0: acepta las mismas licencias y rechaza las demás por el mismo motivo. El de v1.0.0 lo
// ejecuta tests/Unit/LegacyVerifierCompatibilityTest.php.
func runLegacySet(failed *failures, legacy legacySet, accepted map[string]*License, current Verifier) {
	if len(legacy.Accepted) == 0 {
		failed.add("compatibilidad: no hay licencias para el verificador %s", legacy.Tag)
	}
	for _, name := range legacy.Accepted {
		if accepted[name] == nil {
			failed.add("compatibilidad: %s no es una licencia aceptada", name)
		}
	}
	for _, item := range legacy.Rejected {
		_, err := current.Verify(item.JWS, nil)
		if code := codeOf(err); code != item.ExpectedError {
			failed.add("compatibilidad %s: se esperaba %s y resultó %s", item.Name, item.ExpectedError, code)
		}
	}
}

// runUnlockFiles comprueba cada desbloqueo válido: su instalación lo acepta con la hora local en su
// «issued_at», y su archivo «.unlock» es ese mismo JWS.
func runUnlockFiles(
	failed *failures,
	unlocks []unlockFile,
	accepted map[string]*License,
	verifier func(environment, installation string) Verifier,
	directory string,
) {
	for _, item := range unlocks {
		issuedAt, err := time.Parse(time.RFC3339Nano, item.Content.IssuedAt)
		if err != nil {
			failed.add("desbloqueo %s: «issued_at» inválido", item.Name)
			continue
		}
		_, err = verifier("test", item.Installation).VerifyUnlock(item.JWS, accepted[item.License], nil, issuedAt)
		if err != nil {
			failed.add("desbloqueo %s: se rechazó (%v)", item.Name, err)
		}
		file, err := os.ReadFile(filepath.Join(directory, "unlocks", item.Name+".unlock"))
		if err != nil || string(file) != item.JWS {
			failed.add("desbloqueo %s: el archivo .unlock no coincide", item.Name)
		}
	}
}

// runUnlockCases presenta cada desbloqueo a su instalación (sección 9.3). Los que se presentan como
// licencia los revisa el verificador de licencias: el «typ» cruzado se rechaza en los dos sentidos.
func runUnlockCases(
	failed *failures,
	cases []unlockCase,
	accepted map[string]*License,
	verifier func(environment, installation string) Verifier,
) {
	for _, item := range cases {
		v := verifier(item.Verifier.Environment, item.Verifier.Installation)
		if item.PresentedAs == "license" {
			_, err := v.Verify(item.JWS, nil)
			if code := codeOf(err); code != item.Expected {
				failed.add("desbloqueo %s: se esperaba %s y resultó %s", item.Name, item.Expected, code)
			}
			continue
		}
		if item.LocalClock == nil || item.LastTrusted == nil || item.ExpectedLastTrusted == nil {
			failed.add("desbloqueo %s: caso mal formado", item.Name)
			continue
		}
		clock, errClock := time.Parse(time.RFC3339Nano, *item.LocalClock)
		trusted, errTrusted := time.Parse(time.RFC3339Nano, *item.LastTrusted)
		expectedTrusted, errExpected := time.Parse(time.RFC3339Nano, *item.ExpectedLastTrusted)
		if errClock != nil || errTrusted != nil || errExpected != nil {
			failed.add("desbloqueo %s: caso mal formado", item.Name)
			continue
		}
		// La licencia aceptada más reciente de la instalación, si tiene una.
		var latest *License
		if item.LatestLicense != nil {
			latest = accepted[*item.LatestLicense]
			if latest == nil {
				failed.add("desbloqueo %s: licencia desconocida", item.Name)
				continue
			}
		}
		used := map[string]bool{}
		for _, id := range item.UsedUnlockIDs {
			used[id] = true
		}
		unlock, err := v.VerifyUnlock(item.JWS, latest, used, clock)
		if code := codeOf(err); code != item.Expected {
			failed.add("desbloqueo %s: se esperaba %s y resultó %s", item.Name, item.Expected, code)
			continue
		}
		// Aceptado, la última hora confiable pasa a ser su «issued_at», aunque sea menor. Rechazado,
		// no cambia nada.
		after := trusted
		if unlock != nil {
			after = TrustedTimeAfterUnlock(unlock)
		}
		if !after.Equal(expectedTrusted) {
			failed.add("desbloqueo %s: la última hora confiable quedó en %s", item.Name, after.Format(time.RFC3339Nano))
		}
	}
}

// runRequestConflicts comprueba los pasos documentados de un reintento (sección 8.7): todas las
// pruebas de posesión son válidas, y el mismo «request_id» con otro desafío espera 409
// REQUEST_CONFLICT. Lo que hace el servidor lo comprueban las pruebas del servidor.
func runRequestConflicts(failed *failures, cases []conflictCase, installations map[string]Installation) {
	for _, item := range cases {
		if len(item.Steps) < 2 {
			failed.add("reintento %s: faltan pasos", item.Name)
			continue
		}
		first, second := item.Steps[0], item.Steps[1]
		if first.Request.RequestID != second.Request.RequestID || first.Challenge.ChallengeID == second.Challenge.ChallengeID {
			failed.add("reintento %s: los dos primeros pasos deben compartir request_id con otro desafío", item.Name)
		}
		if second.ExpectedStatus != 409 || second.ExpectedError == nil || second.ExpectedError.Code != "REQUEST_CONFLICT" {
			failed.add("reintento %s: el segundo paso debe esperar 409 REQUEST_CONFLICT", item.Name)
		}
		key := installations[item.Installation].PublicKey
		for index, step := range item.Steps {
			request := step.Request
			message := ProofMessage(item.Action, request.ChallengeID, step.Challenge.Nonce, request.ProductID, request.ServerID, nil)
			if request.ChallengeID != step.Challenge.ChallengeID || message != step.ProofMessage {
				failed.add("reintento %s, paso %d: el mensaje no coincide", item.Name, index)
			}
			if !VerifyProof(message, request.Proof, key) {
				failed.add("reintento %s, paso %d: la prueba de posesión no verifica", item.Name, index)
			}
		}
	}
}

// codeOf convierte el resultado de una verificación en el texto que usan los archivos de prueba.
func codeOf(err error) string {
	if err == nil {
		return "accepted"
	}
	if rejected, ok := err.(*VerifyError); ok {
		return rejected.Code
	}
	return "error"
}

// checkSeed comprueba que la llave pública publicada sale de su semilla pública.
func checkSeed(failed *failures, name, seedHex, publicKey string) {
	seed, err := hex.DecodeString(seedHex)
	if err != nil || len(seed) != ed25519.SeedSize {
		failed.add("llave %s: semilla inválida", name)
		return
	}
	derived := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	public, canonical := decodeBase64URL(publicKey)
	if !canonical || string(derived) != string(public) {
		failed.add("llave %s: la pública no corresponde a su semilla", name)
	}
}

// checkContent compara la licencia verificada con el contenido publicado en los archivos de prueba.
func checkContent(failed *failures, item licenseCase, license *License) {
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
		failed.add("licencia %s: contenido publicado ilegible", item.Name)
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
		failed.add("licencia %s: el contenido verificado no es el publicado (%s)", item.Name, license.describe())
	}
}

func equalText(left, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}
