package cloudcontract

// Pruebas del código de referencia contra ../fixtures/vectors.json: las secciones que no
// necesitan un servidor (1 a 7 y 13). Las secciones de escenarios (8 a 12) las ejecuta el
// servicio de la nube en sus pruebas de integración.

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"testing"
)

// vectorsFile es la parte de vectors.json que usan estas pruebas.
type vectorsFile struct {
	Environment   string `json:"environment"`
	Host          string `json:"host"`
	Installations []struct {
		Name      string `json:"name"`
		ServerID  string `json:"server_id"`
		SeedHex   string `json:"seed_hex"`
		PublicKey string `json:"public_key"`
	} `json:"installations"`
	Licenses []struct {
		Name   string `json:"name"`
		JWS    string `json:"jws"`
		SHA256 string `json:"sha256"`
	} `json:"licenses"`
	LinkCodeNormalization []struct {
		Name       string  `json:"name"`
		Input      string  `json:"input"`
		Valid      bool    `json:"valid"`
		Normalized *string `json:"normalized"`
		Display    *string `json:"display"`
		SHA256     *string `json:"sha256"`
	} `json:"link_code_normalization"`
	LinkProofs []struct {
		Name                  string `json:"name"`
		Environment           string `json:"environment"`
		Host                  string `json:"host"`
		ChallengeID           string `json:"challenge_id"`
		Nonce                 string `json:"nonce"`
		ServerID              string `json:"server_id"`
		InstallationPublicKey string `json:"installation_public_key"`
		LinkCode              string `json:"link_code"`
		LinkCodeNormalized    string `json:"link_code_normalized"`
		LinkCodeSHA256        string `json:"link_code_sha256"`
		License               string `json:"license"`
		LicenseJWSSHA256      string `json:"license_jws_sha256"`
		POSTime               string `json:"pos_time"`
		Message               string `json:"message"`
		MessageSHA256         string `json:"message_sha256"`
		Proof                 string `json:"proof"`
		Valid                 bool   `json:"valid"`
	} `json:"link_proofs"`
	AutoLinkProofs []struct {
		Name                  string `json:"name"`
		Route                 string `json:"route"`
		Environment           string `json:"environment"`
		Host                  string `json:"host"`
		ChallengeID           string `json:"challenge_id"`
		Nonce                 string `json:"nonce"`
		ServerID              string `json:"server_id"`
		InstallationPublicKey string `json:"installation_public_key"`
		License               string `json:"license"`
		LicenseJWSSHA256      string `json:"license_jws_sha256"`
		POSTime               string `json:"pos_time"`
		Message               string `json:"message"`
		MessageSHA256         string `json:"message_sha256"`
		Proof                 string `json:"proof"`
		Valid                 bool   `json:"valid"`
	} `json:"auto_link_proofs"`
	RequestSignatures []struct {
		Name               string `json:"name"`
		DecompressedSHA256 string `json:"decompressed_sha256"`
		DecompressedText   string `json:"decompressed_text"`
		BodyText           string `json:"body_text"`
		Message            string `json:"message"`
		Signature          string `json:"signature"`
		Valid              bool   `json:"valid"`
		presentedRequest
	} `json:"request_signatures"`
	SignatureNegative []struct {
		Name            string            `json:"name"`
		Kind            string            `json:"kind"`
		SignedMessage   string            `json:"signed_message"`
		SignerPublicKey string            `json:"signer_public_key"`
		Presented       *presentedRequest `json:"presented"`
		Message         string            `json:"message"`
		PublicKey       string            `json:"public_key"`
		Signature       string            `json:"signature"`
		Valid           bool              `json:"valid"`
	} `json:"signature_negative"`
	DecimalCases []struct {
		Name       string          `json:"name"`
		Value      json.RawMessage `json:"value"`
		Precision  int             `json:"precision"`
		Scale      int             `json:"scale"`
		Valid      bool            `json:"valid"`
		Normalized *string         `json:"normalized"`
	} `json:"decimal_cases"`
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
		Canonical       string          `json:"canonical"`
		// DroppedColumns son las columnas excluidas que la nube descarta. Si no viene, ninguna.
		DroppedColumns []string `json:"dropped_columns"`
	} `json:"record_cases"`
	ClockCases []struct {
		Name             string `json:"name"`
		POSTime          string `json:"pos_time"`
		ServerTime       string `json:"server_time"`
		ThresholdSeconds int64  `json:"threshold_seconds"`
		SkewSeconds      int64  `json:"skew_seconds"`
		Warning          bool   `json:"warning"`
	} `json:"clock_cases"`
}

// presentedRequest es una petición firmada tal como la recibe la nube.
type presentedRequest struct {
	Environment           string  `json:"environment"`
	Host                  string  `json:"host"`
	Method                string  `json:"method"`
	Path                  string  `json:"path"`
	ContentEncoding       *string `json:"content_encoding"`
	ChallengeID           string  `json:"challenge_id"`
	Nonce                 string  `json:"nonce"`
	ServerID              string  `json:"server_id"`
	InstallationPublicKey string  `json:"installation_public_key"`
	POSTime               string  `json:"pos_time"`
	BodyBase64URL         string  `json:"body_base64url"`
	BodySHA256            string  `json:"body_sha256"`
}

// signed convierte la petición en los datos del mensaje firmado.
func (request presentedRequest) signed(t *testing.T) SignedRequest {
	t.Helper()
	body, ok := DecodeBase64URL(request.BodyBase64URL)
	if !ok {
		t.Fatalf("body_base64url no es base64url canónico")
	}
	encoding := ""
	if request.ContentEncoding != nil {
		encoding = *request.ContentEncoding
	}
	return SignedRequest{
		Environment: request.Environment, Host: request.Host, Method: request.Method, Path: request.Path,
		ContentEncoding: encoding, ChallengeID: request.ChallengeID, Nonce: request.Nonce,
		ServerID: request.ServerID, InstallationPublicKey: request.InstallationPublicKey,
		POSTime: request.POSTime, Body: body,
	}
}

// loadVectors lee ../fixtures/vectors.json.
func loadVectors(t *testing.T) *vectorsFile {
	t.Helper()
	raw, err := os.ReadFile("../fixtures/vectors.json")
	if err != nil {
		t.Fatalf("no se pudo leer vectors.json: %v", err)
	}
	var vectors vectorsFile
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("vectors.json no es JSON válido: %v", err)
	}
	return &vectors
}

// TestLinkCodeNormalization ejecuta la sección 1.
func TestLinkCodeNormalization(t *testing.T) {
	vectors := loadVectors(t)
	if len(vectors.LinkCodeNormalization) == 0 {
		t.Fatal("la sección link_code_normalization está vacía")
	}
	for _, current := range vectors.LinkCodeNormalization {
		normalized, valid := NormalizeLinkCode(current.Input)
		if valid != current.Valid {
			t.Errorf("%s: valid=%t, esperado %t", current.Name, valid, current.Valid)
			continue
		}
		if !valid {
			continue
		}
		if normalized != *current.Normalized {
			t.Errorf("%s: normalizada %q, esperada %q", current.Name, normalized, *current.Normalized)
		}
		if FormatLinkCode(normalized) != *current.Display {
			t.Errorf("%s: mostrada %q, esperada %q", current.Name, FormatLinkCode(normalized), *current.Display)
		}
		if LinkCodeHash(normalized) != *current.SHA256 {
			t.Errorf("%s: el SHA-256 no coincide", current.Name)
		}
		// La forma mostrada se normaliza a lo mismo.
		if again, ok := NormalizeLinkCode(*current.Display); !ok || again != normalized {
			t.Errorf("%s: la forma mostrada no se normaliza a la misma clave", current.Name)
		}
	}
}

// TestNewLinkCode comprueba que una clave generada es válida y ya viene normalizada.
func TestNewLinkCode(t *testing.T) {
	source := bytes.NewReader([]byte{0xff, 0x00, 0xab, 0xcd, 0x12, 0x34, 0x56, 0x78})
	code, err := NewLinkCode(source)
	if err != nil {
		t.Fatal(err)
	}
	normalized, ok := NormalizeLinkCode(FormatLinkCode(code))
	if !ok || normalized != code {
		t.Errorf("la clave generada %q no es válida", code)
	}
}

// TestLinkProofs ejecuta la sección 2.
func TestLinkProofs(t *testing.T) {
	vectors := loadVectors(t)
	licenses := map[string]string{}
	for _, license := range vectors.Licenses {
		if SHA256Hex([]byte(license.JWS)) != license.SHA256 {
			t.Errorf("licencia %s: el SHA-256 no coincide", license.Name)
		}
		licenses[license.Name] = license.JWS
	}
	valid := 0
	for _, current := range vectors.LinkProofs {
		normalized, ok := NormalizeLinkCode(current.LinkCode)
		if !ok || normalized != current.LinkCodeNormalized {
			t.Errorf("%s: la clave no se normaliza a %q", current.Name, current.LinkCodeNormalized)
			continue
		}
		if LinkCodeHash(normalized) != current.LinkCodeSHA256 {
			t.Errorf("%s: el SHA-256 de la clave no coincide", current.Name)
		}
		jws, found := licenses[current.License]
		if !found {
			t.Errorf("%s: falta la licencia %s", current.Name, current.License)
			continue
		}
		message := LinkMessage(LinkProof{
			Environment: current.Environment, Host: current.Host, ChallengeID: current.ChallengeID,
			Nonce: current.Nonce, ServerID: current.ServerID, InstallationPublicKey: current.InstallationPublicKey,
			LinkCode: normalized, LicenseJWS: jws, POSTime: current.POSTime,
		})
		if string(message) != current.Message {
			t.Errorf("%s: el mensaje no coincide:\n%s\nesperado:\n%s", current.Name, message, current.Message)
		}
		if SHA256Hex(message) != current.MessageSHA256 {
			t.Errorf("%s: el SHA-256 del mensaje no coincide", current.Name)
		}
		if VerifySignature(current.InstallationPublicKey, current.Proof, message) != current.Valid {
			t.Errorf("%s: la verificación debía dar %t", current.Name, current.Valid)
		}
		if current.Valid {
			valid++
		}
	}
	if valid == 0 || valid == len(vectors.LinkProofs) {
		t.Errorf("link_proofs debe traer pruebas válidas e inválidas (válidas: %d de %d)", valid, len(vectors.LinkProofs))
	}
}

// TestAutoLinkProofs ejecuta la sección «auto_link_proofs» (versión 1.1.0): las pruebas de
// posesión de la consulta y de la vinculación automáticas, y que la firma de una nunca sirva
// para la otra.
func TestAutoLinkProofs(t *testing.T) {
	vectors := loadVectors(t)
	licenses := map[string]string{}
	for _, license := range vectors.Licenses {
		licenses[license.Name] = license.JWS
	}
	valid := 0
	routes := map[string]int{}
	for _, current := range vectors.AutoLinkProofs {
		jws, found := licenses[current.License]
		if !found {
			t.Errorf("%s: falta la licencia %s", current.Name, current.License)
			continue
		}
		if SHA256Hex([]byte(jws)) != current.LicenseJWSSHA256 {
			t.Errorf("%s: el SHA-256 de la licencia no coincide", current.Name)
		}
		proof := AutoLinkProof{
			Environment: current.Environment, Host: current.Host, ChallengeID: current.ChallengeID,
			Nonce: current.Nonce, ServerID: current.ServerID, InstallationPublicKey: current.InstallationPublicKey,
			LicenseJWS: jws, POSTime: current.POSTime,
		}
		var message []byte
		switch current.Route {
		case "check":
			message = AutoLinkCheckMessage(proof)
		case "link":
			message = AutoLinkMessage(proof)
		default:
			t.Errorf("%s: ruta desconocida %q", current.Name, current.Route)
			continue
		}
		routes[current.Route]++
		if string(message) != current.Message {
			t.Errorf("%s: el mensaje no coincide:\n%s\nesperado:\n%s", current.Name, message, current.Message)
		}
		if SHA256Hex(message) != current.MessageSHA256 {
			t.Errorf("%s: el SHA-256 del mensaje no coincide", current.Name)
		}
		if lines := strings.Count(string(message), "\n") + 1; lines != 9 {
			t.Errorf("%s: el mensaje tiene %d renglones y debe tener 9", current.Name, lines)
		}
		if VerifySignature(current.InstallationPublicKey, current.Proof, message) != current.Valid {
			t.Errorf("%s: la verificación debía dar %t", current.Name, current.Valid)
		}
		if current.Valid {
			valid++
		}
	}
	if valid == 0 || valid == len(vectors.AutoLinkProofs) {
		t.Errorf("auto_link_proofs debe traer pruebas válidas e inválidas (válidas: %d de %d)", valid, len(vectors.AutoLinkProofs))
	}
	if routes["check"] == 0 || routes["link"] == 0 {
		t.Errorf("auto_link_proofs debe traer casos de las dos rutas: %v", routes)
	}
}

// TestRequestSignatures ejecuta la sección 3.
func TestRequestSignatures(t *testing.T) {
	vectors := loadVectors(t)
	seen := map[string]bool{}
	for _, current := range vectors.RequestSignatures {
		request := current.signed(t)
		if SHA256Hex(request.Body) != current.BodySHA256 {
			t.Errorf("%s: el SHA-256 del cuerpo no coincide", current.Name)
		}
		if current.BodyText != "" && current.BodyText != string(request.Body) {
			t.Errorf("%s: body_text no es el cuerpo de body_base64url", current.Name)
		}
		message := RequestMessage(request)
		if string(message) != current.Message {
			t.Errorf("%s: el mensaje no coincide:\n%s\nesperado:\n%s", current.Name, message, current.Message)
		}
		if !current.Valid || !VerifySignature(current.InstallationPublicKey, current.Signature, message) {
			t.Errorf("%s: la firma debía ser válida", current.Name)
		}
		seen[current.Method+" "+current.Path+" "+request.ContentEncoding] = true

		// El caso con gzip: se firma el cuerpo comprimido, y el contenido del lote es el
		// SHA-256 del cuerpo ya descomprimido.
		if request.ContentEncoding == "gzip" {
			reader, err := gzip.NewReader(bytes.NewReader(request.Body))
			if err != nil {
				t.Fatalf("%s: el cuerpo no es gzip: %v", current.Name, err)
			}
			plain, err := io.ReadAll(reader)
			if err != nil {
				t.Fatalf("%s: no se pudo descomprimir: %v", current.Name, err)
			}
			if string(plain) != current.DecompressedText || SHA256Hex(plain) != current.DecompressedSHA256 {
				t.Errorf("%s: el contenido descomprimido no coincide", current.Name)
			}
			if _, problem := ParseBatch(plain); problem != nil {
				t.Errorf("%s: el lote descomprimido no es válido: %v", current.Name, problem)
			}
		}
	}
	for _, expected := range []string{
		"GET /api/v1/status ", "POST /api/v1/batches ", "POST /api/v1/batches gzip", "PUT /api/v1/license ",
	} {
		if !seen[expected] {
			t.Errorf("falta un caso de firma para %q", expected)
		}
	}
}

// TestSignatureNegative ejecuta la sección 4: firmas auténticas presentadas en otro contexto.
// Todas deben fallar.
func TestSignatureNegative(t *testing.T) {
	vectors := loadVectors(t)
	if len(vectors.SignatureNegative) < 10 {
		t.Fatalf("signature_negative trae %d casos; se esperaban al menos 10", len(vectors.SignatureNegative))
	}
	for _, current := range vectors.SignatureNegative {
		if current.Valid {
			t.Errorf("%s: el caso dice valid=true", current.Name)
		}
		// La firma es auténtica: verifica con el mensaje que de verdad se firmó.
		if !VerifySignature(current.SignerPublicKey, current.Signature, []byte(current.SignedMessage)) {
			t.Errorf("%s: la firma no corresponde al mensaje firmado", current.Name)
		}
		// Pero no verifica con el mensaje que arma quien la recibe.
		if VerifySignature(current.PublicKey, current.Signature, []byte(current.Message)) {
			t.Errorf("%s: la firma verificó y debía fallar", current.Name)
		}
		// En los casos de petición, el mensaje es el que arma el código de referencia.
		if current.Kind == "request" {
			if current.Presented == nil {
				t.Errorf("%s: falta «presented»", current.Name)
				continue
			}
			if message := RequestMessage(current.Presented.signed(t)); string(message) != current.Message {
				t.Errorf("%s: el mensaje presentado no coincide:\n%s\nesperado:\n%s", current.Name, message, current.Message)
			}
		}
	}
}

// TestDecimalCases ejecuta la sección 5.
func TestDecimalCases(t *testing.T) {
	vectors := loadVectors(t)
	for _, current := range vectors.DecimalCases {
		// Solo un texto JSON puede ser un decimal: un número JSON nunca lo es.
		text, isText := rawString(current.Value)
		valid := isText && ValidDecimal(text, current.Precision, current.Scale)
		if valid != current.Valid {
			t.Errorf("%s: valid=%t, esperado %t", current.Name, valid, current.Valid)
			continue
		}
		if valid && NormalizeDecimal(text, current.Scale) != *current.Normalized {
			t.Errorf("%s: normalizado %q, esperado %q", current.Name, NormalizeDecimal(text, current.Scale), *current.Normalized)
		}
		// La validación de una columna da el mismo resultado.
		column := &Column{Name: "amount", Kind: KindNumeric, Precision: current.Precision, Scale: current.Scale}
		if _, problem := checkValue(nil, column, current.Value, "", 1); (problem == nil) != current.Valid {
			t.Errorf("%s: la validación de columna no coincide", current.Name)
		}
	}
}

// TestBatchEnvelopes ejecuta la sección 6.
func TestBatchEnvelopes(t *testing.T) {
	vectors := loadVectors(t)
	for _, current := range vectors.BatchEnvelopes {
		body := []byte(current.BodyText)
		if current.BodyText == "" {
			body = current.Body
		}
		if current.RecordsGenerated != nil {
			body = expandGeneratedRecords(t, current.Body, current.RecordsGenerated.Count, current.RecordsGenerated.Template)
		}
		batch, problem := ParseBatch(body)
		if (problem == nil) != current.Valid {
			t.Errorf("%s: válido=%t, esperado %t (%v)", current.Name, problem == nil, current.Valid, problem)
			continue
		}
		if problem != nil && problem.Field != current.Field {
			t.Errorf("%s: falló en %q, esperado %q", current.Name, problem.Field, current.Field)
		}
		if problem == nil && len(batch.Records) == 0 {
			t.Errorf("%s: un lote válido debe traer registros", current.Name)
		}
	}
}

// expandGeneratedRecords arma el cuerpo de un caso «records_generated»: el sobre con count
// copias de la plantilla, con los id «row-1», «row-2»…
func expandGeneratedRecords(t *testing.T, body json.RawMessage, count int, template json.RawMessage) []byte {
	t.Helper()
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatal(err)
	}
	var record map[string]json.RawMessage
	if err := json.Unmarshal(template, &record); err != nil {
		t.Fatal(err)
	}
	records := make([]map[string]json.RawMessage, count)
	for position := range records {
		copied := map[string]json.RawMessage{}
		for key, value := range record {
			copied[key] = value
		}
		copied["id"] = json.RawMessage(fmt.Sprintf("%q", fmt.Sprintf("row-%d", position+1)))
		records[position] = copied
	}
	encoded, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	envelope["records"] = encoded
	result, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// TestRecordCases ejecuta la sección 7 con la validación de referencia.
func TestRecordCases(t *testing.T) {
	vectors := loadVectors(t)
	validByType := map[string]bool{}
	for _, current := range vectors.RecordCases {
		record := &Record{}
		if problem := parseRecord(current.Record, record); problem != nil {
			t.Errorf("%s: la envoltura del registro no es válida: %v", current.Name, problem)
			continue
		}
		checked := CheckRecord(record)
		if (checked.Type != nil) != current.KnownType {
			t.Errorf("%s: known_type=%t, esperado %t", current.Name, checked.Type != nil, current.KnownType)
		}
		if strings.Join(checked.Dropped, ",") != strings.Join(current.DroppedColumns, ",") {
			t.Errorf("%s: columnas descartadas %v, esperadas %v", current.Name, checked.Dropped, current.DroppedColumns)
		}
		switch current.Result {
		case "valid":
			if checked.Problem != nil {
				t.Errorf("%s: debía ser válido: %s", current.Name, checked.Problem.Message)
				continue
			}
			if checked.Canonical != nil && SHA256Hex(checked.Canonical) != current.CanonicalSHA256 {
				t.Errorf("%s: la forma canónica no coincide: %s", current.Name, checked.Canonical)
			}
			if current.Canonical != "" && string(checked.Canonical) != current.Canonical {
				t.Errorf("%s: canónico %s, esperado %s", current.Name, checked.Canonical, current.Canonical)
			}
			if checked.Type != nil && !record.Deleted {
				validByType[record.Type] = true
			}
		case "quarantine":
			if checked.Problem == nil {
				t.Errorf("%s: debía ir a cuarentena", current.Name)
				continue
			}
			if current.Problem == nil || checked.Problem.Code != *current.Problem {
				t.Errorf("%s: problema %q, esperado %v", current.Name, checked.Problem.Code, current.Problem)
			}
			if current.Column != nil && checked.Problem.Column != *current.Column {
				t.Errorf("%s: columna %q, esperada %q", current.Name, checked.Problem.Column, *current.Column)
			}
		default:
			t.Errorf("%s: resultado desconocido %q", current.Name, current.Result)
		}
	}
	// Debe haber un ejemplo válido de cada tipo del contrato.
	for _, recordType := range RecordTypes() {
		if !validByType[recordType.Name] {
			t.Errorf("falta un ejemplo válido del tipo %s", recordType.Name)
		}
	}
}

// TestEquivalentDecimalsShareCanonicalForm comprueba que «12.5» y «12.50» dan el mismo
// contenido canónico: la nube no los toma como un cambio.
func TestEquivalentDecimalsShareCanonicalForm(t *testing.T) {
	vectors := loadVectors(t)
	hashes := map[string]string{}
	for _, current := range vectors.RecordCases {
		hashes[current.Name] = current.CanonicalSHA256
	}
	if hashes["valid_decimal_one_decimal"] == "" || hashes["valid_decimal_one_decimal"] != hashes["valid_decimal_two_decimals"] {
		t.Error("«12.5» y «12.50» deben dar la misma forma canónica")
	}
	if hashes["valid_nullable_omitted"] == "" || hashes["valid_nullable_omitted"] != hashes["valid_nullable_null"] {
		t.Error("una columna omitida y una en null deben dar la misma forma canónica")
	}
}

// TestExcludedColumnsAreDropped comprueba, con los casos de los vectores, la regla de las
// columnas que el contrato excluye de un tipo (contrato, sección 8.6): el registro vale lo
// mismo con ellas que sin ellas, y solo cuentan las claves de primer nivel de «data».
func TestExcludedColumnsAreDropped(t *testing.T) {
	vectors := loadVectors(t)
	type recordCase struct {
		hash      string
		canonical string
		dropped   []string
		result    string
	}
	cases := map[string]recordCase{}
	for _, current := range vectors.RecordCases {
		cases[current.Name] = recordCase{current.CanonicalSHA256, current.Canonical, current.DroppedColumns, current.Result}
	}
	// Cada caso con una columna excluida da la misma forma canónica que su registro sin ella.
	pairs := []struct {
		with    string
		without string
		dropped string
	}{
		{"excluded_column_request_is_dropped", "valid_restaurant_item_versions", "request"},
		{"excluded_column_snapshot_is_dropped", "valid_cash_shift_reports", "snapshot"},
		{"unknown_column_next_to_an_excluded_one", "valid_unknown_column", "reserved"},
		{"same_record_with_an_excluded_column", "valid_roles", "created_at"},
	}
	for _, pair := range pairs {
		with, without := cases[pair.with], cases[pair.without]
		if with.result != "valid" || with.hash == "" || with.hash != without.hash {
			t.Errorf("%s debe ser válido y dar la misma forma canónica que %s", pair.with, pair.without)
		}
		if strings.Join(with.dropped, ",") != pair.dropped || len(without.dropped) != 0 {
			t.Errorf("%s: columnas descartadas %v, esperada %s", pair.with, with.dropped, pair.dropped)
		}
		if strings.Contains(with.canonical, `"`+pair.dropped+`":`) {
			t.Errorf("%s: la forma canónica trae la columna excluida: %s", pair.with, with.canonical)
		}
	}
	// La desconocida que venía junto a la excluida sí se guarda.
	if !strings.Contains(cases["unknown_column_next_to_an_excluded_one"].canonical, `"badge_color":`) {
		t.Error("una columna desconocida se guarda aunque venga junto a una excluida")
	}
	// Una clave de dentro de quote_line que se llama como una columna excluida no se toca.
	nested := cases["excluded_name_inside_quote_line_is_kept"]
	if nested.result != "valid" || len(nested.dropped) != 0 ||
		!strings.Contains(nested.canonical, `"request":{`) || !strings.Contains(nested.canonical, `"tax_rate":`) {
		t.Errorf("lo de dentro de quote_line no se toca: %+v", nested)
	}
	// La columna prohibida va primero, aunque el registro traiga también una excluida.
	if forbidden := cases["forbidden_column_wins_over_excluded"]; forbidden.result != "quarantine" || len(forbidden.dropped) != 0 {
		t.Errorf("la columna prohibida debe mandar el registro a cuarentena: %+v", forbidden)
	}
}

// TestEveryExcludedColumnIsDropped comprueba la regla con todas las columnas excluidas de
// todos los tipos: un registro válido que además las trae todas sigue siendo válido, da la
// misma forma canónica y dice cuáles se descartaron. Las prohibidas quedan fuera: mandan el
// registro a cuarentena.
func TestEveryExcludedColumnIsDropped(t *testing.T) {
	vectors := loadVectors(t)
	// checkedTypes son los tipos con columnas excluidas que tuvieron un caso válido.
	checkedTypes := map[string]bool{}
	for _, current := range vectors.RecordCases {
		if !strings.HasPrefix(current.Name, "valid_") {
			continue
		}
		record := &Record{}
		if problem := parseRecord(current.Record, record); problem != nil {
			t.Fatalf("%s: %v", current.Name, problem)
		}
		recordType := LookupRecordType(record.Type)
		if recordType == nil || record.Deleted || len(recordType.Excluded) == 0 {
			continue
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(record.Data, &fields); err != nil {
			t.Fatal(err)
		}
		var want []string
		for _, name := range recordType.Excluded {
			if recordType.Column(name) != nil {
				t.Errorf("%s: «%s» está en las columnas y en las excluidas", recordType.Name, name)
			}
			if ForbiddenColumn(name) {
				continue
			}
			fields[name] = json.RawMessage(`"valor-de-una-columna-excluida"`)
			want = append(want, name)
		}
		sort.Strings(want)
		data, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		checked := CheckRecord(&Record{Type: record.Type, ID: record.ID, Version: record.Version, Data: data})
		if checked.Problem != nil {
			t.Errorf("%s: con sus columnas excluidas debía seguir siendo válido: %s", current.Name, checked.Problem.Message)
			continue
		}
		if strings.Join(checked.Dropped, ",") != strings.Join(want, ",") {
			t.Errorf("%s: descartadas %v, esperadas %v", current.Name, checked.Dropped, want)
		}
		if SHA256Hex(checked.Canonical) != current.CanonicalSHA256 || strings.Contains(string(checked.Canonical), "valor-de-una-columna-excluida") {
			t.Errorf("%s: la forma canónica debía ser la del registro sin columnas excluidas: %s", current.Name, checked.Canonical)
		}
		checkedTypes[record.Type] = true
	}
	for _, recordType := range RecordTypes() {
		if len(recordType.Excluded) > 0 && !checkedTypes[recordType.Name] {
			t.Errorf("%s tiene columnas excluidas y ningún caso válido las probó", recordType.Name)
		}
	}
	if len(checkedTypes) == 0 {
		t.Error("ningún tipo del contrato tiene columnas excluidas")
	}
}

// TestSampleDataIsValid comprueba que SampleData produce un registro válido para cada tipo
// cuyo identificador se puede deducir de los valores neutros.
func TestSampleDataIsValid(t *testing.T) {
	for _, recordType := range RecordTypes() {
		data, err := json.Marshal(SampleData(recordType, nil))
		if err != nil {
			t.Fatal(err)
		}
		id := SampleUUID
		switch recordType.ID.Kind {
		case IDFixed:
			id = recordType.ID.Value
		case IDColumns:
			if len(recordType.ID.Columns) == 2 {
				second := recordType.Column(recordType.ID.Columns[1])
				id = SampleUUID + ":" + SampleUUID
				if second.Kind != KindUUID {
					id = SampleUUID + ":0"
				}
			}
			if first := recordType.Column(recordType.ID.Columns[0]); first.Kind == KindText {
				id = "x"
				data, _ = json.Marshal(SampleData(recordType, map[string]any{first.Name: "x"}))
			}
		}
		checked := CheckRecord(&Record{Type: recordType.Name, ID: id, Version: 1, Data: data})
		if checked.Problem != nil {
			t.Errorf("%s: los datos de muestra no son válidos: %s", recordType.Name, checked.Problem.Message)
		}
	}
}

// TestClockCases ejecuta la sección 13.
func TestClockCases(t *testing.T) {
	vectors := loadVectors(t)
	warnings := 0
	for _, current := range vectors.ClockCases {
		posTime, ok := ParseInstant(current.POSTime)
		if !ok {
			t.Fatalf("%s: pos_time inválido", current.Name)
		}
		serverTime, ok := ParseInstant(current.ServerTime)
		if !ok {
			t.Fatalf("%s: server_time inválido", current.Name)
		}
		skew, warning := ClockSkew(posTime, serverTime, current.ThresholdSeconds)
		if skew != current.SkewSeconds || warning != current.Warning {
			t.Errorf("%s: skew=%d warning=%t; esperado skew=%d warning=%t",
				current.Name, skew, warning, current.SkewSeconds, current.Warning)
		}
		if warning {
			warnings++
		}
	}
	if warnings == 0 || warnings == len(vectors.ClockCases) {
		t.Error("clock_cases debe traer casos con aviso y sin aviso")
	}
}

// TestErrorCatalogue comprueba que la tabla de errores no repite códigos y que cada uno
// trae su texto y su acción.
func TestErrorCatalogue(t *testing.T) {
	seen := map[string]bool{}
	for _, entry := range ErrorCodes() {
		if seen[entry.Code] {
			t.Errorf("código repetido: %s", entry.Code)
		}
		seen[entry.Code] = true
		if entry.Status < 400 || entry.Message == "" || entry.Action == "" {
			t.Errorf("%s: le falta el estado, el texto o la acción", entry.Code)
		}
	}
	for _, required := range []string{
		"invalid_request", "challenge_invalid", "signature_invalid", "installation_not_linked",
		"installation_unlinked", "cloud_inactive", "account_suspended", "sequence_gap", "sequence_conflict",
		"batch_id_conflict", "epoch_superseded", "installation_linked_elsewhere", "relink_too_soon",
		"payload_too_large", "unsupported_media_type", "invalid_batch", "license_rejected",
		"link_code_invalid", "license_invalid", "license_not_assigned", "rate_limited", "internal_error",
		"unavailable",
	} {
		if !seen[required] {
			t.Errorf("falta el código %s", required)
		}
	}
}

// TestInstants comprueba el formato de los instantes.
func TestInstants(t *testing.T) {
	valid := []string{"2026-12-01T18:00:00Z", "2026-12-01T18:00:00.1Z", "2026-12-01T18:00:00.123456789Z"}
	invalid := []string{
		"2026-12-01T18:00:00", "2026-12-01T18:00:00+00:00", "2026-12-01T12:00:00-06:00", "2026-12-01 18:00:00Z",
		"2026-12-01t18:00:00z", "2026-13-01T18:00:00Z", "2026-02-30T18:00:00Z", "2026-12-01T24:00:00Z",
		"2026-12-01T18:00:00.Z", "2026-12-01T18:00:00.1234567890Z", "",
	}
	for _, text := range valid {
		if _, ok := ParseInstant(text); !ok {
			t.Errorf("%q debía ser un instante válido", text)
		}
	}
	for _, text := range invalid {
		if _, ok := ParseInstant(text); ok {
			t.Errorf("%q no debía ser un instante válido", text)
		}
	}
	instant, _ := ParseInstant("2026-12-01T18:00:00.5Z")
	if FormatInstant(instant) != "2026-12-01T18:00:00.500000Z" {
		t.Errorf("FormatInstant dio %q", FormatInstant(instant))
	}
}

// TestHostFromBaseURL comprueba cómo se obtiene el host de los mensajes firmados.
func TestHostFromBaseURL(t *testing.T) {
	cases := map[string]string{
		"https://cloud.sicrat.com/api/v1":     "cloud.sicrat.com",
		"https://Cloud.Sicrat.com:443/api/v1": "cloud.sicrat.com",
		"http://localhost:8710/api/v1":        "localhost:8710",
		"http://127.0.0.1:80/api/v1":          "127.0.0.1",
		"https://cloud.sicrat.com:8443":       "cloud.sicrat.com:8443",
	}
	for input, expected := range cases {
		host, err := HostFromBaseURL(input)
		if err != nil || host != expected {
			t.Errorf("%s: host %q (%v), esperado %q", input, host, err, expected)
		}
	}
	if _, err := HostFromBaseURL("cloud.sicrat.com"); err == nil {
		t.Error("una dirección sin esquema debía fallar")
	}
}
