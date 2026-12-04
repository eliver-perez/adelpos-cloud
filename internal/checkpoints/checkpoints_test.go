package checkpoints

import (
	"testing"

	cloudcontract "adelpos.example/cloud-contract"
)

// TestOverall comprueba cómo se resume un corte a partir de sus tablas.
func TestOverall(t *testing.T) {
	table := func(result string) TableOutcome { return TableOutcome{Result: result} }
	cases := []struct {
		name   string
		tables []TableOutcome
		want   string
	}{
		{"sin tablas", nil, ResultNotCompared},
		{"todas cuadran", []TableOutcome{table(ResultMatch), table(ResultMatch)}, ResultMatch},
		{"una no se comparó", []TableOutcome{table(ResultMatch), table(ResultNotCompared)}, ResultNotCompared},
		{"una no cuadra", []TableOutcome{table(ResultMatch), table(ResultMismatch)}, ResultMismatch},
		{"no cuadra gana a no comparada", []TableOutcome{table(ResultNotCompared), table(ResultMismatch)}, ResultMismatch},
		{"no cuadra gana aunque vaya primero", []TableOutcome{table(ResultMismatch), table(ResultNotCompared), table(ResultMatch)}, ResultMismatch},
	}
	for _, current := range cases {
		if got := overall(current.tables); got != current.want {
			t.Errorf("%s: resultado %q, esperado %q", current.name, got, current.want)
		}
	}
}

// TestSummableColumns comprueba qué columnas del contrato se pueden sumar en un corte.
func TestSummableColumns(t *testing.T) {
	payments := cloudcontract.LookupRecordType("payments")
	if payments == nil {
		t.Fatal("el contrato debe conocer el tipo payments")
	}
	summable := map[string]bool{"amount": true, "tip": true, "change_given": true}
	for name := range summable {
		column := payments.Column(name)
		if column == nil || !isSummable(column) {
			t.Errorf("payments.%s debía poder sumarse", name)
		}
		if column != nil && isWholeNumber(column) {
			t.Errorf("payments.%s es un importe, no un entero", name)
		}
	}
	for _, name := range []string{"id", "method_name", "is_cash", "created_at"} {
		column := payments.Column(name)
		if column == nil {
			t.Fatalf("payments debía tener la columna %s", name)
		}
		if isSummable(column) {
			t.Errorf("payments.%s no es un número y no debía poder sumarse", name)
		}
	}

	whole := &cloudcontract.Column{Name: "quantity", Kind: cloudcontract.KindInteger}
	if !isSummable(whole) || !isWholeNumber(whole) {
		t.Error("una columna entera se puede sumar y es un entero")
	}
}
