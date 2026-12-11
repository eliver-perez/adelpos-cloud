// Package alerts crea los avisos que la nube deja para el personal de AD-EL POS: una
// vinculación nueva, una posible copia del equipo, un respaldo restaurado, un corte de
// control que no cuadra… En esta etapa se consultan con «adelcloud admin alertas»; después
// algunos serán correos para el dueño.
package alerts

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/ids"
)

// Tipos de alerta.
const (
	// TypeLinkCreated: una instalación se vinculó a una sucursal.
	TypeLinkCreated = "link_created"
	// TypeReplacedInstallationActive: una instalación que fue reemplazada sigue intentando
	// enviar. Indica que la computadora anterior sigue en uso.
	TypeReplacedInstallationActive = "replaced_installation_active"
	// TypeClockSkew: la hora del punto de venta difiere mucho de la de la nube.
	TypeClockSkew = "clock_skew"
	// TypeSequenceConflict: llegó una secuencia ya recibida con otro contenido. Posible copia
	// del equipo o máquina virtual restaurada.
	TypeSequenceConflict = "sequence_conflict"
	// TypeBatchIDConflict: llegó un batch_id ya usado con otra secuencia o en otro flujo.
	TypeBatchIDConflict = "batch_id_conflict"
	// TypeEpochSuperseded: llegó un lote de una época anterior a la vigente. Hay dos bases
	// enviando a la vez.
	TypeEpochSuperseded = "epoch_superseded"
	// TypeDataRestored: empezó una época nueva. Se restauró un respaldo en el restaurante, o el
	// punto de venta la empezó a propósito (contrato, sección 11.2): la nube no los distingue.
	TypeDataRestored = "data_restored"
	// TypeRecordsMissingAfterRestore: después de restaurar, hay registros que la nube tiene y
	// el punto de venta ya no.
	TypeRecordsMissingAfterRestore = "records_missing_after_restore"
	// TypeLegacyBatchReplaced: un lote del historial del sistema anterior quedó reemplazado. El
	// punto de venta lo envió con status «replaced», o no llegó en la carga inicial de una época
	// nueva. Sus filas se conservan y dejan de contar en los reportes.
	TypeLegacyBatchReplaced = "legacy_batch_replaced"
	// TypeControlMismatch: un corte de control no cuadra con lo que tiene la nube.
	TypeControlMismatch = "control_mismatch"
	// TypeRecordChangedSameVersion: llegó un registro con la misma versión y otro contenido.
	TypeRecordChangedSameVersion = "record_changed_same_version"
	// TypeRecordQuarantined: uno o más registros de un lote no cumplieron su esquema.
	TypeRecordQuarantined = "record_quarantined"
	// TypeExcludedColumnsDropped: uno o más registros de un lote trajeron columnas que el
	// contrato excluye de su tipo. La nube las descartó sin guardarlas.
	TypeExcludedColumnsDropped = "excluded_columns_dropped"
	// TypeLinkReplacementRequested: una instalación con la licencia de la sucursal pidió
	// conectarse en automático y la sucursal ya tiene otra computadora vinculada. Espera la
	// aprobación del propietario en el panel (contrato 1.1.0).
	TypeLinkReplacementRequested = "link_replacement_requested"
	// TypePanelAccessFailed: alguien escribió mal la contraseña o el código del panel. Es una
	// alerta del panel (panel.alerts), no de una cuenta.
	TypePanelAccessFailed = "panel_access_failed"
	// TypePanelAccessLocked: el panel bloqueó 15 minutos una IP o un correo por demasiados
	// fallos. Es una alerta del panel (panel.alerts).
	TypePanelAccessLocked = "panel_access_locked"
)

// Motivos por los que un lote del historial anterior queda reemplazado (contrato, sección
// 11.5). Van en el campo «reason» del detalle de TypeLegacyBatchReplaced y en el estado del
// lote (ingest.legacy_batches.replaced_reason).
const (
	// LegacyReplacedByPOS: el punto de venta envió el lote con status «replaced», o borrado.
	LegacyReplacedByPOS = "replaced_by_pos"
	// LegacyNotInEpoch: se cerró la carga inicial de una época y el renglón del lote no llegó
	// en ella: la base del punto de venta ya no lo tiene.
	LegacyNotInEpoch = "not_in_epoch"
)

// descriptions es el texto en español de cada tipo, para los listados de administración.
var descriptions = map[string]string{
	TypeLinkCreated:                "Se vinculó una instalación a la sucursal",
	TypeReplacedInstallationActive: "Una instalación reemplazada sigue intentando enviar",
	TypeClockSkew:                  "La fecha u hora del punto de venta está mal",
	TypeSequenceConflict:           "Secuencia repetida con otro contenido: posible copia del equipo o máquina virtual restaurada",
	TypeBatchIDConflict:            "Identificador de lote repetido con otra secuencia",
	TypeEpochSuperseded:            "Llegó un lote de una época anterior: hay dos bases enviando a la vez",
	TypeDataRestored:               "Empezó una época nueva: se restauró un respaldo en el restaurante, o el punto de venta la empezó a propósito",
	TypeRecordsMissingAfterRestore: "Después de restaurar, hay registros que ya no están en el punto de venta",
	TypeLegacyBatchReplaced:        "Un lote del historial anterior quedó reemplazado: sus filas ya no cuentan en los reportes",
	TypeControlMismatch:            "Un corte de control no cuadra",
	TypeRecordChangedSameVersion:   "Llegó un registro con la misma versión y otro contenido",
	TypeRecordQuarantined:          "Hay registros en cuarentena",
	TypeExcludedColumnsDropped:     "Llegaron columnas que el contrato excluye: se descartaron sin guardarse",
	TypeLinkReplacementRequested:   "Otra computadora con la licencia de la sucursal pide conectarse: espera tu aprobación",
	TypePanelAccessFailed:          "Intento fallido de entrar al panel",
	TypePanelAccessLocked:          "El panel bloqueó 15 minutos por demasiados intentos fallidos",
}

// Describe devuelve el texto en español de un tipo de alerta. Un tipo desconocido se
// devuelve tal cual.
func Describe(alertType string) string {
	if text, found := descriptions[alertType]; found {
		return text
	}
	return alertType
}

// Types devuelve los tipos de alerta conocidos, en orden alfabético. El panel los ofrece
// como filtro.
func Types() []string {
	list := make([]string, 0, len(descriptions))
	for alertType := range descriptions {
		list = append(list, alertType)
	}
	sort.Strings(list)
	return list
}

// Alert es un aviso por crear.
type Alert struct {
	AccountID string
	// BranchID y LinkID pueden ir vacíos si el aviso no es de una sucursal o de una vinculación.
	BranchID string
	LinkID   string
	Type     string
	// DedupeKey agrupa los avisos repetidos: si ya existe uno con la misma llave en la cuenta,
	// no se crea otro; solo sube su contador y su «última vez».
	DedupeKey string
	// Detail son los datos del aviso. Nunca lleva contenido de registros ni secretos.
	Detail map[string]any
}

// Raise crea el aviso, o suma una ocurrencia al que ya existe con la misma llave.
func Raise(ctx context.Context, querier db.Querier, alert Alert, now time.Time) error {
	detail := alert.Detail
	if detail == nil {
		detail = map[string]any{}
	}
	const statement = `
		INSERT INTO ops.alerts AS a
			(id, account_id, branch_id, link_id, type, detail, dedupe_key, occurrences, first_seen_at, last_seen_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 1, $8, $8)
		ON CONFLICT (account_id, dedupe_key) DO UPDATE
			SET occurrences = a.occurrences + 1,
			    last_seen_at = excluded.last_seen_at`
	_, err := querier.Exec(ctx, statement,
		ids.New(), alert.AccountID, db.Nullable(alert.BranchID), db.Nullable(alert.LinkID),
		alert.Type, detail, alert.DedupeKey, now)
	if err != nil {
		return fmt.Errorf("no se pudo guardar la alerta %s: %w", alert.Type, err)
	}
	return nil
}

// Day devuelve el día UTC de un instante, para las llaves de los avisos que se crean «uno por
// día».
func Day(instant time.Time) string {
	return instant.UTC().Format("2006-01-02")
}
