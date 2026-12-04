package apierr

import (
	"testing"

	cloudcontract "adelpos.example/cloud-contract"
)

// TestNewAndWith comprueba cómo se arma un rechazo y sus detalles.
func TestNewAndWith(t *testing.T) {
	rejection := New(cloudcontract.CodeSequenceGap).With("stream", "live").With("expected_sequence", int64(4))
	if rejection.Code != "sequence_gap" || rejection.Details["stream"] != "live" || rejection.Details["expected_sequence"] != int64(4) {
		t.Errorf("rechazo mal armado: %+v", rejection)
	}
	if rejection.RetryAfter != 0 {
		t.Error("un rechazo no lleva espera si no se le pone")
	}
	if rejection.Error() != "rechazo del contrato: sequence_gap" {
		t.Errorf("texto inesperado: %s", rejection.Error())
	}
	// Los detalles nunca son nil: en la respuesta viajan como un objeto, aunque esté vacío.
	if New(cloudcontract.CodeNotFound).Details == nil {
		t.Error("los detalles de un rechazo nuevo debían ser un objeto vacío")
	}
}

// TestInvalidRequest comprueba el rechazo de una petición mal formada.
func TestInvalidRequest(t *testing.T) {
	rejection := InvalidRequest("purpose", "debe ser «link» o «request»")
	if rejection.Code != cloudcontract.CodeInvalidRequest {
		t.Errorf("código %q", rejection.Code)
	}
	if rejection.Details["field"] != "purpose" || rejection.Details["problem"] != "debe ser «link» o «request»" {
		t.Errorf("detalles inesperados: %v", rejection.Details)
	}
}

// TestEveryCodeUsedExistsInTheContract comprueba que los códigos que usa este paquete estén
// en el catálogo del contrato, con su estado HTTP.
func TestEveryCodeUsedExistsInTheContract(t *testing.T) {
	entry, found := cloudcontract.LookupErrorCode(cloudcontract.CodeInvalidRequest)
	if !found || entry.Status != 400 || entry.Retryable {
		t.Errorf("invalid_request debía ser 400 y no reintentable: %+v", entry)
	}
}
