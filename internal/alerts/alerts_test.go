package alerts

import (
	"testing"
	"time"
)

// TestDescribe comprueba que cada tipo de alerta tenga su texto en español.
func TestDescribe(t *testing.T) {
	types := []string{
		TypeLinkCreated, TypeReplacedInstallationActive, TypeClockSkew, TypeSequenceConflict, TypeBatchIDConflict,
		TypeEpochSuperseded, TypeDataRestored, TypeRecordsMissingAfterRestore, TypeLegacyBatchReplaced,
		TypeControlMismatch, TypeRecordChangedSameVersion, TypeRecordQuarantined, TypeExcludedColumnsDropped,
		TypeLinkReplacementRequested, TypePanelAccessFailed, TypePanelAccessLocked,
	}
	seen := map[string]bool{}
	for _, alertType := range types {
		text := Describe(alertType)
		if text == "" || text == alertType {
			t.Errorf("el tipo %s no tiene texto en español", alertType)
		}
		if seen[alertType] {
			t.Errorf("el tipo %s está repetido", alertType)
		}
		seen[alertType] = true
	}
	if len(descriptions) != len(types) {
		t.Errorf("hay %d textos y %d tipos: alguno sobra o falta", len(descriptions), len(types))
	}
	if Describe("tipo_del_futuro") != "tipo_del_futuro" {
		t.Error("un tipo desconocido se devuelve tal cual")
	}
}

// TestDay comprueba que el día de las llaves de alertas sea el día UTC.
func TestDay(t *testing.T) {
	mexico := time.FixedZone("CST", -6*3600)
	// Las 19:30 del día 1 en México ya son el día 2 en UTC.
	instant := time.Date(2026, 12, 1, 19, 30, 0, 0, mexico)
	if got := Day(instant); got != "2026-12-02" {
		t.Errorf("día %q, esperado 2026-12-02", got)
	}
	if got := Day(time.Date(2026, 12, 1, 23, 59, 59, 0, time.UTC)); got != "2026-12-01" {
		t.Errorf("día %q, esperado 2026-12-01", got)
	}
}
