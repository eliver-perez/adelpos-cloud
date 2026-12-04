package ingest

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/eliver-perez/adelpos-cloud/internal/alerts"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
)

// legacyLots es la parte común de las sentencias de este archivo: los lotes del historial
// anterior que la nube conoce de una sucursal ($1), tal como están GUARDADOS sus renglones de
// legacy_import_batches. Se lee lo guardado y no lo que acaba de llegar, porque un registro
// con una versión menor se ignora y no debe cambiar el estado del lote.
//
//   - gone: el punto de venta dice que el lote ya no vale (status «replaced», o borrado);
//   - completed: el punto de venta dice que el lote está vigente (status «completed»).
//
// El identificador se revisa antes de convertirlo a uuid: de un registro borrado no se valida
// el contenido, así que su id podría no ser un UUID.
const legacyLots = `
	lots AS (
		SELECT CASE WHEN r.record_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
		            THEN r.record_id::uuid END AS lot_id,
		       r.account_id,
		       r.last_epoch_id,
		       (r.deleted OR r.data->>'status' = 'replaced') AS gone,
		       (NOT r.deleted AND r.data->>'status' = 'completed') AS completed,
		       r.data->>'replaced_by' AS replaced_by
		FROM facts.records r
		WHERE r.branch_id = $1::uuid
		  AND r.type = 'legacy_import_batches'
		  AND r.record_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
	)`

// replacedLot es un lote que acaba de quedar reemplazado.
type replacedLot struct {
	ID string
	// ReplacedBy es el lote que lo reemplazó, si el punto de venta lo dijo.
	ReplacedBy *string
}

// syncLegacyBatches pone al día el estado de los lotes del historial anterior de la sucursal
// (ingest.legacy_batches) con lo que dicen sus renglones guardados. Se llama después de
// aplicar un lote que trajo algún renglón de legacy_import_batches y, con closing en true, al
// cerrar la carga inicial de la época.
//
// Siempre:
//
//  1. un lote cuyo renglón dice «replaced» (o está borrado) queda reemplazado por el punto de
//     venta, con su alerta;
//  2. un lote que la nube no conocía se anota. Si llega ya reemplazado, se anota así y sin
//     alerta: la nube nunca lo tuvo como vigente.
//
// Con la carga inicial de la época cerrada (o al cerrarla):
//
//  3. un lote reemplazado cuyo renglón llegó en esta época con «completed» vuelve a estar
//     vigente. Pasa al restaurar un respaldo anterior al reemplazo. Antes del cierre no se
//     toca: así nunca cuentan a la vez el lote que vuelve y el que lo había reemplazado.
//
// Solo al cerrar la carga inicial:
//
//  4. los lotes cuyo renglón llegó en esta época con «completed» quedan completos: sus filas
//     vinieron en esta carga, o la nube ya las tenía;
//  5. los lotes cuyo renglón NO llegó en esta época quedan reemplazados, con su alerta.
//
// Las filas legacy_* de un lote reemplazado no se tocan: se conservan siempre.
func syncLegacyBatches(ctx context.Context, tx pgx.Tx, link *state.Link, current *epoch, closing bool, now time.Time) error {
	// 1a. Un lote que ya estaba reemplazado porque no llegó, y que ahora el punto de venta
	//     confirma como reemplazado: solo cambia el motivo. No es una alerta nueva.
	const confirmReplaced = `
		WITH` + legacyLots + `
		UPDATE ingest.legacy_batches lb
		SET replaced_reason = $2
		FROM lots
		WHERE lb.branch_id = $1::uuid
		  AND lb.legacy_batch_id = lots.lot_id
		  AND lots.gone
		  AND lb.replaced_reason = $3`
	if _, err := tx.Exec(ctx, confirmReplaced, link.BranchID, alerts.LegacyReplacedByPOS, alerts.LegacyNotInEpoch); err != nil {
		return fmt.Errorf("no se pudo confirmar el reemplazo de los lotes del historial anterior: %w", err)
	}

	// 1b. Un lote vigente cuyo renglón ahora dice «replaced».
	const replaceByPOS = `
		WITH` + legacyLots + `
		UPDATE ingest.legacy_batches lb
		SET replaced_at = $3::timestamptz,
		    replaced_reason = $4,
		    replaced_epoch_id = $2::uuid
		FROM lots
		WHERE lb.branch_id = $1::uuid
		  AND lb.legacy_batch_id = lots.lot_id
		  AND lots.gone
		  AND lb.replaced_at IS NULL
		RETURNING lb.legacy_batch_id::text, lots.replaced_by`
	byPOS, err := collectReplaced(ctx, tx, replaceByPOS, link.BranchID, current.ID, now, alerts.LegacyReplacedByPOS)
	if err != nil {
		return err
	}
	if err := raiseLegacyReplaced(ctx, tx, link, current, byPOS, alerts.LegacyReplacedByPOS, now); err != nil {
		return err
	}

	// 2. Los lotes que la nube no conocía.
	const addNew = `
		WITH` + legacyLots + `
		INSERT INTO ingest.legacy_batches
			(branch_id, legacy_batch_id, account_id, first_seen_at, replaced_at, replaced_reason, replaced_epoch_id)
		SELECT $1::uuid, lots.lot_id, lots.account_id, $3::timestamptz,
		       CASE WHEN lots.gone THEN $3::timestamptz END,
		       CASE WHEN lots.gone THEN $4::text END,
		       CASE WHEN lots.gone THEN $2::uuid END
		FROM lots
		ON CONFLICT (branch_id, legacy_batch_id) DO NOTHING`
	if _, err := tx.Exec(ctx, addNew, link.BranchID, current.ID, now, alerts.LegacyReplacedByPOS); err != nil {
		return fmt.Errorf("no se pudieron anotar los lotes del historial anterior: %w", err)
	}

	if !closing && !current.HistoryComplete {
		return nil
	}

	// 3. Los lotes que vuelven a estar vigentes.
	const restore = `
		WITH` + legacyLots + `
		UPDATE ingest.legacy_batches lb
		SET replaced_at = NULL,
		    replaced_reason = NULL,
		    replaced_epoch_id = NULL
		FROM lots
		WHERE lb.branch_id = $1::uuid
		  AND lb.legacy_batch_id = lots.lot_id
		  AND lots.completed
		  AND lots.last_epoch_id = $2::uuid
		  AND lb.replaced_at IS NOT NULL`
	if _, err := tx.Exec(ctx, restore, link.BranchID, current.ID); err != nil {
		return fmt.Errorf("no se pudo dejar vigente un lote del historial anterior: %w", err)
	}

	if !closing {
		return nil
	}

	// 4. Los lotes que quedan completos. Uno que ya lo estaba conserva su fecha.
	const complete = `
		WITH` + legacyLots + `
		UPDATE ingest.legacy_batches lb
		SET completed_at = $3::timestamptz,
		    completed_epoch_id = $2::uuid
		FROM lots
		WHERE lb.branch_id = $1::uuid
		  AND lb.legacy_batch_id = lots.lot_id
		  AND lots.completed
		  AND lots.last_epoch_id = $2::uuid
		  AND lb.completed_at IS NULL`
	if _, err := tx.Exec(ctx, complete, link.BranchID, current.ID, now); err != nil {
		return fmt.Errorf("no se pudieron anotar los lotes completos del historial anterior: %w", err)
	}

	// 5. Los lotes que no llegaron en esta época.
	const replaceMissing = `
		WITH` + legacyLots + `
		UPDATE ingest.legacy_batches lb
		SET replaced_at = $3::timestamptz,
		    replaced_reason = $4,
		    replaced_epoch_id = $2::uuid
		WHERE lb.branch_id = $1::uuid
		  AND lb.replaced_at IS NULL
		  AND NOT EXISTS (
		      SELECT 1 FROM lots
		      WHERE lots.lot_id = lb.legacy_batch_id
		        AND lots.last_epoch_id = $2::uuid)
		RETURNING lb.legacy_batch_id::text, NULL::text`
	missing, err := collectReplaced(ctx, tx, replaceMissing, link.BranchID, current.ID, now, alerts.LegacyNotInEpoch)
	if err != nil {
		return err
	}
	return raiseLegacyReplaced(ctx, tx, link, current, missing, alerts.LegacyNotInEpoch, now)
}

// collectReplaced ejecuta una sentencia que deja lotes como reemplazados y devuelve cuáles.
func collectReplaced(ctx context.Context, tx pgx.Tx, statement string, arguments ...any) ([]replacedLot, error) {
	rows, err := tx.Query(ctx, statement, arguments...)
	if err != nil {
		return nil, fmt.Errorf("no se pudieron marcar los lotes reemplazados del historial anterior: %w", err)
	}
	defer rows.Close()
	var list []replacedLot
	for rows.Next() {
		var lot replacedLot
		if err := rows.Scan(&lot.ID, &lot.ReplacedBy); err != nil {
			return nil, fmt.Errorf("no se pudo leer un lote reemplazado del historial anterior: %w", err)
		}
		list = append(list, lot)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("no se pudieron marcar los lotes reemplazados del historial anterior: %w", err)
	}
	return list, nil
}

// raiseLegacyReplaced deja una alerta por cada lote que acaba de quedar reemplazado, con el
// motivo. La llave lleva la época: si el lote vuelve a estar vigente y se reemplaza otra vez
// en una época posterior, es un aviso nuevo.
func raiseLegacyReplaced(ctx context.Context, tx pgx.Tx, link *state.Link, current *epoch, lots []replacedLot,
	reason string, now time.Time) error {
	for _, lot := range lots {
		detail := map[string]any{
			"legacy_batch_id": lot.ID,
			"reason":          reason,
			"data_epoch":      current.DataEpoch,
		}
		if lot.ReplacedBy != nil {
			detail["replaced_by"] = *lot.ReplacedBy
		}
		err := alerts.Raise(ctx, tx, alerts.Alert{
			AccountID: link.AccountID,
			BranchID:  link.BranchID,
			LinkID:    link.ID,
			Type:      alerts.TypeLegacyBatchReplaced,
			DedupeKey: fmt.Sprintf("%s:%s:%s:%s", alerts.TypeLegacyBatchReplaced, link.BranchID, lot.ID, current.ID),
			Detail:    detail,
		}, now)
		if err != nil {
			return err
		}
	}
	return nil
}
