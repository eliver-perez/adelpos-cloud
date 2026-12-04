package ingest

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/alerts"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
)

// historyProgress guarda el avance de la carga inicial que trae un lote del flujo «history»
// y, la primera vez que llega con complete: true, cierra la carga inicial de la época.
func historyProgress(ctx context.Context, tx pgx.Tx, link *state.Link, current *epoch, batch *cloudcontract.Batch, now time.Time) error {
	const progress = `
		UPDATE ingest.epochs
		SET history_total_records = $2,
		    history_sent_records = $3
		WHERE id = $1`
	if _, err := tx.Exec(ctx, progress, current.ID, batch.History.TotalRecords, batch.History.SentRecords); err != nil {
		return fmt.Errorf("no se pudo guardar el avance de la carga inicial: %w", err)
	}
	if !batch.History.Complete || current.HistoryComplete {
		return nil
	}
	return completeHistory(ctx, tx, link, current, now)
}

// completeHistory cierra la carga inicial de una época:
//
//  1. marca la época como completa. A partir de aquí los cortes de control se comparan;
//  2. anota qué lotes del historial anterior quedaron completos en la nube, para que el punto
//     de venta no tenga que reenviar sus filas en una época futura;
//  3. si la sucursal ya tenía datos de otra época (se restauró un respaldo, o se vinculó una
//     computadora nueva), marca como «ya no está en el punto de venta» los registros que la
//     nube tiene y que no llegaron en esta época. Se conservan siempre, y se deja una alerta
//     con cuántos hay por tipo.
func completeHistory(ctx context.Context, tx pgx.Tx, link *state.Link, current *epoch, now time.Time) error {
	const markComplete = `
		UPDATE ingest.epochs
		SET history_complete = true,
		    history_completed_at = $2
		WHERE id = $1`
	if _, err := tx.Exec(ctx, markComplete, current.ID, now); err != nil {
		return fmt.Errorf("no se pudo cerrar la carga inicial: %w", err)
	}
	current.HistoryComplete = true

	// Solo cuentan los lotes que AD-EL POS terminó de importar («completed») y que llegaron
	// en esta época: sus filas vinieron completas en esta carga inicial, o ya estaban.
	const legacyBatches = `
		INSERT INTO ingest.legacy_batches (branch_id, legacy_batch_id, account_id, epoch_id, completed_at)
		SELECT r.branch_id, r.record_id::uuid, r.account_id, $2::uuid, $3::timestamptz
		FROM facts.records r
		WHERE r.branch_id = $1::uuid
		  AND r.type = $4
		  AND NOT r.deleted
		  AND r.last_epoch_id = $2::uuid
		  AND r.data->>'status' = 'completed'
		ON CONFLICT (branch_id, legacy_batch_id) DO NOTHING`
	if _, err := tx.Exec(ctx, legacyBatches, link.BranchID, current.ID, now, typeLegacyImportBatches); err != nil {
		return fmt.Errorf("no se pudieron anotar los lotes del historial anterior: %w", err)
	}

	// Si esta es la única época de la sucursal no hay nada que comparar, y se evita recorrer
	// todos sus registros.
	var hasOtherEpochs bool
	err := tx.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM ingest.epochs WHERE branch_id = $1 AND id <> $2)",
		link.BranchID, current.ID).Scan(&hasOtherEpochs)
	if err != nil {
		return fmt.Errorf("no se pudieron consultar las épocas de la sucursal: %w", err)
	}
	if !hasOtherEpochs {
		return nil
	}

	// No se marcan:
	//   - el historial del sistema anterior (legacy_*): no cambia al restaurar y el punto de
	//     venta puede no reenviarlo;
	//   - los cortes de control y la foto de cuentas abiertas: no son datos del restaurante
	//     que se puedan «perder», sino mensajes del punto de venta;
	//   - los registros borrados: ya no existían en el punto de venta.
	const markMissing = `
		WITH marked AS (
			UPDATE facts.records
			SET missing_in_pos = true,
			    missing_since = $3::timestamptz,
			    updated_at = $3::timestamptz
			WHERE branch_id = $1::uuid
			  AND last_epoch_id <> $2::uuid
			  AND NOT deleted
			  AND NOT missing_in_pos
			  AND type NOT LIKE 'legacy\_%'
			  AND type NOT IN ('ledger_checkpoint', 'open_accounts')
			RETURNING type
		)
		SELECT type, count(*) FROM marked GROUP BY type ORDER BY type`
	rows, err := tx.Query(ctx, markMissing, link.BranchID, current.ID, now)
	if err != nil {
		return fmt.Errorf("no se pudieron marcar los registros que ya no están en el punto de venta: %w", err)
	}
	byType := map[string]int64{}
	var total int64
	for rows.Next() {
		var recordType string
		var count int64
		if err := rows.Scan(&recordType, &count); err != nil {
			rows.Close()
			return fmt.Errorf("no se pudo leer el conteo de registros marcados: %w", err)
		}
		byType[recordType] = count
		total += count
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("no se pudieron marcar los registros que ya no están en el punto de venta: %w", err)
	}
	if total == 0 {
		return nil
	}
	return alerts.Raise(ctx, tx, alerts.Alert{
		AccountID: link.AccountID,
		BranchID:  link.BranchID,
		LinkID:    link.ID,
		Type:      alerts.TypeRecordsMissingAfterRestore,
		DedupeKey: fmt.Sprintf("%s:%s:%s", alerts.TypeRecordsMissingAfterRestore, link.ID, current.ID),
		Detail: map[string]any{
			"data_epoch": current.DataEpoch,
			"total":      total,
			"by_type":    byType,
		},
	}, now)
}
