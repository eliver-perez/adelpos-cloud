package integration

import (
	"encoding/json"
	"fmt"
	"testing"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
)

// startTime es la hora de la nube en las pruebas que no vienen de un escenario de los
// vectores. La licencia «cloud-by-plan» está vigente en ese momento.
const startTime = "2026-12-01T18:00:00.000000Z"

// cloudLicenseID es el license_id de la licencia «cloud-by-plan» de los vectores, la única
// que trae la función «cloud» activa.
const cloudLicenseID = "10000000-0000-4000-8000-000000000101"

// linkedCloud arma una nube con una cuenta, una sucursal y la instalación A vinculada con
// la función «cloud» activa. Es el punto de partida de casi todas las pruebas.
func linkedCloud(t testing.TB, limits httpapi.Limits) (*testCloud, tenant, *installationClient) {
	t.Helper()
	cloud := newCloud(t, mustInstant(t, startTime), limits)
	owner := cloud.createTenant("Restaurante de Pruebas, S.A. de C.V.", cloudLicenseID)
	client := cloud.client("installation-fixture-a")
	cloud.link(client, owner.BranchID, cloud.vectors.licenseJWS(t, "cloud-by-plan"))
	return cloud, owner, client
}

// TestRecordCases envía cada caso de «record_cases» de los vectores en un lote propio y
// comprueba que la nube lo guarde o lo mande a cuarentena como dice el contrato, con el
// mismo contenido canónico que calcula la implementación de referencia.
func TestRecordCases(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	ctx := testContext(t)
	if len(cloud.vectors.RecordCases) == 0 {
		t.Fatal("los vectores no traen casos de registros")
	}

	for position, current := range cloud.vectors.RecordCases {
		sequence := int64(position + 1)
		// Cada caso parte de una sucursal sin registros, para que no dependa de los anteriores.
		cloud.exec("DELETE FROM facts.records")
		cloud.exec("DELETE FROM facts.quarantine")

		body, err := json.Marshal(map[string]any{
			"schema_version":     "1.0",
			"batch_id":           fmt.Sprintf("00000000-0000-4000-8000-%012d", sequence),
			"data_epoch":         testEpoch,
			"stream":             "live",
			"sequence":           sequence,
			"created_at":         "2026-12-01T17:59:00.000000Z",
			"app_version":        "0.19.0",
			"pos_schema_version": 32,
			"history":            nil,
			"records":            []json.RawMessage{current.Record},
		})
		if err != nil {
			t.Fatal(err)
		}
		response, err := client.SendBatch(ctx, body, false)
		if err != nil {
			t.Errorf("%s: el lote se rechazó: %v", current.Name, err)
			continue
		}

		var envelope struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		}
		if err := json.Unmarshal(current.Record, &envelope); err != nil {
			t.Fatal(err)
		}

		switch current.Result {
		case "valid":
			if response.Records.Applied != 1 || response.Records.Unchanged != 0 || response.Records.Quarantined != 0 {
				t.Errorf("%s: debía aplicarse y la nube respondió %+v", current.Name, response.Records)
				continue
			}
			var (
				hash  string
				known bool
			)
			err := cloud.database.Owner.QueryRow(ctx, `
				SELECT content_sha256, known_type
				FROM facts.records
				WHERE type = $1 AND record_id = $2`, envelope.Type, envelope.ID).Scan(&hash, &known)
			if err != nil {
				t.Errorf("%s: el registro no quedó guardado: %v", current.Name, err)
				continue
			}
			if current.CanonicalSHA256 != "" && hash != current.CanonicalSHA256 {
				t.Errorf("%s: el contenido canónico guardado tiene SHA-256 %s, esperado %s", current.Name, hash, current.CanonicalSHA256)
			}
			if known != current.KnownType {
				t.Errorf("%s: known_type=%t, esperado %t", current.Name, known, current.KnownType)
			}
		case "quarantine":
			if response.Records.Applied != 0 || response.Records.Unchanged != 0 || response.Records.Quarantined != 1 {
				t.Errorf("%s: debía ir a cuarentena y la nube respondió %+v", current.Name, response.Records)
				continue
			}
			if stored := cloud.count("SELECT count(*) FROM facts.records"); stored != 0 {
				t.Errorf("%s: un registro en cuarentena no debe guardarse como dato", current.Name)
			}
			var problem, column string
			err := cloud.database.Owner.QueryRow(ctx, `
				SELECT problem, coalesce(column_name, '')
				FROM facts.quarantine
				WHERE resolved_at IS NULL`).Scan(&problem, &column)
			if err != nil {
				t.Errorf("%s: no quedó en cuarentena: %v", current.Name, err)
				continue
			}
			if current.Problem == nil || problem != *current.Problem {
				t.Errorf("%s: problema %q, esperado %v", current.Name, problem, current.Problem)
			}
			if current.Column != nil && column != *current.Column {
				t.Errorf("%s: columna %q, esperada %q", current.Name, column, *current.Column)
			}
			if response.Data.QuarantinedRecords != 1 {
				t.Errorf("%s: data.quarantined_records=%d, esperado 1", current.Name, response.Data.QuarantinedRecords)
			}
		default:
			t.Errorf("%s: resultado desconocido %q", current.Name, current.Result)
		}
	}

	// Un solo aviso de cuarentena por lote: tantas alertas como lotes con registros rechazados.
	rejected := 0
	for _, current := range cloud.vectors.RecordCases {
		if current.Result == "quarantine" {
			rejected++
		}
	}
	if got := cloud.alertCount("record_quarantined"); got != int64(rejected) {
		t.Errorf("hay %d alertas «record_quarantined», se esperaban %d (una por lote con rechazos)", got, rejected)
	}
}

// TestInvalidBatchEnvelopes envía cada sobre inválido de «batch_envelopes» y comprueba que
// la nube responda 422 invalid_batch señalando el campo, sin guardar nada.
func TestInvalidBatchEnvelopes(t *testing.T) {
	cloud, _, client := linkedCloud(t, httpapi.Limits{})
	ctx := testContext(t)

	invalid := 0
	for _, current := range cloud.vectors.BatchEnvelopes {
		if current.Valid {
			continue
		}
		invalid++
		body := envelopeBody(t, current.Body, current.BodyText, current.RecordsGenerated)
		_, err := client.SendBatch(ctx, body, false)
		rejected := apiError(err)
		if rejected == nil {
			t.Errorf("%s: debía rechazarse y la nube respondió: %v", current.Name, err)
			continue
		}
		if rejected.Status != 422 || rejected.Code != cloudcontract.CodeInvalidBatch {
			t.Errorf("%s: respondió %d %s, esperado 422 invalid_batch", current.Name, rejected.Status, rejected.Code)
			continue
		}
		if field, _ := rejected.Details["field"].(string); field != current.Field {
			t.Errorf("%s: señaló el campo %q, esperado %q", current.Name, field, current.Field)
		}
		if rejected.Retryable {
			t.Errorf("%s: un lote inválido no se debe reintentar", current.Name)
		}
	}
	if invalid == 0 {
		t.Fatal("los vectores no traen sobres inválidos")
	}

	// Nada de lo rechazado dejó rastro en los datos.
	for _, table := range []string{"ingest.batches", "ingest.epochs", "facts.records", "facts.quarantine"} {
		if total := cloud.count("SELECT count(*) FROM " + table); total != 0 {
			t.Errorf("los lotes inválidos dejaron %d renglones en %s", total, table)
		}
	}
}

// TestValidBatchEnvelopes envía cada sobre válido de «batch_envelopes» a una nube recién
// vinculada y comprueba que se acepte completo. Incluye el lote del tamaño máximo: 5 000
// registros.
func TestValidBatchEnvelopes(t *testing.T) {
	vectors := loadVectors(t)
	for _, current := range vectors.BatchEnvelopes {
		if !current.Valid {
			continue
		}
		t.Run(current.Name, func(t *testing.T) {
			cloud, _, client := linkedCloud(t, httpapi.Limits{})
			body := envelopeBody(t, current.Body, current.BodyText, current.RecordsGenerated)
			response, err := client.SendBatch(testContext(t), body, false)
			if err != nil {
				t.Fatalf("un sobre válido se rechazó: %v", err)
			}
			var sent struct {
				Records []json.RawMessage `json:"records"`
			}
			if err := json.Unmarshal(body, &sent); err != nil {
				t.Fatal(err)
			}
			if response.Records.Applied != int64(len(sent.Records)) {
				t.Errorf("se aplicaron %d registros de %d", response.Records.Applied, len(sent.Records))
			}
			if stored := cloud.count("SELECT count(*) FROM facts.records"); stored != int64(len(sent.Records)) {
				t.Errorf("quedaron guardados %d registros de %d", stored, len(sent.Records))
			}
		})
	}
}

// envelopeBody arma el cuerpo de un caso de «batch_envelopes»: el texto tal cual, el objeto,
// o el objeto con count copias de la plantilla (con los id «row-1», «row-2»…).
func envelopeBody(t testing.TB, body json.RawMessage, bodyText string, generated *struct {
	Count    int             `json:"count"`
	Template json.RawMessage `json:"template"`
}) []byte {
	t.Helper()
	if bodyText != "" {
		return []byte(bodyText)
	}
	if generated == nil {
		return body
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatal(err)
	}
	var template map[string]json.RawMessage
	if err := json.Unmarshal(generated.Template, &template); err != nil {
		t.Fatal(err)
	}
	records := make([]map[string]json.RawMessage, generated.Count)
	for position := range records {
		copied := map[string]json.RawMessage{}
		for key, value := range template {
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
