package panel

import (
	"time"

	"github.com/eliver-perez/adelpos-cloud/internal/admin"
)

// Estados de una sucursal en el panel (prompt de la etapa 3, sección 4.4). Si una sucursal
// cumple varios, vale el primero de esta lista.
const (
	// StatusSuspended: la sucursal o su cuenta están suspendidas.
	StatusSuspended = "suspended"
	// StatusWaiting: no tiene ninguna instalación vinculada.
	StatusWaiting = "waiting"
	// StatusTrouble: «cloud» inactiva, registros en cuarentena, un control_mismatch sin
	// atender o un reemplazo pendiente.
	StatusTrouble = "trouble"
	// StatusNoContact: su última comunicación fue hace más de StaleAfter (24 horas).
	StatusNoContact = "no_contact"
	// StatusUpToDate: todo lo demás.
	StatusUpToDate = "up_to_date"
)

// Motivos de «Con problema», para decir cuál es.
const (
	reasonCloudInactive      = "cloud_inactive"
	reasonQuarantine         = "quarantine"
	reasonControlMismatch    = "control_mismatch"
	reasonReplacementPending = "replacement_pending"
)

// accountSuspended es el estado de una cuenta o sucursal suspendida en la base.
const accountSuspended = "suspended"

// branchStatus calcula el estado de una sucursal y, si tiene problemas, cuáles.
func branchStatus(account *admin.AccountSummary, branch *admin.BranchSummary, now time.Time, staleAfter time.Duration) (string, []string) {
	if account.Status == accountSuspended || branch.Status == accountSuspended {
		return StatusSuspended, []string{}
	}
	if branch.Link == nil {
		return StatusWaiting, []string{}
	}
	reasons := []string{}
	if !branch.Link.Cloud.Active {
		reasons = append(reasons, reasonCloudInactive)
	}
	if branch.Link.Data.QuarantinedRecords > 0 {
		reasons = append(reasons, reasonQuarantine)
	}
	if branch.OpenControlMismatches > 0 {
		reasons = append(reasons, reasonControlMismatch)
	}
	if branch.PendingReplacements > 0 {
		reasons = append(reasons, reasonReplacementPending)
	}
	if len(reasons) > 0 {
		return StatusTrouble, reasons
	}
	if last := branch.Link.LastContactAt; last == nil || now.Sub(*last) > staleAfter {
		return StatusNoContact, reasons
	}
	return StatusUpToDate, reasons
}
