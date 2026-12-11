// Package maintenance es la tarea diaria de limpieza («adelcloud maintenance»). Se conecta
// como el usuario dueño de la base, porque recorre todas las cuentas.
package maintenance

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eliver-perez/adelpos-cloud/internal/audit"
	"github.com/eliver-perez/adelpos-cloud/internal/challenges"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/panel"
)

// PanelHistoryRetention es cuánto se guardan las sesiones del panel ya cerradas y los
// dispositivos recordados ya vencidos o quitados. Lo que pasó queda además en la bitácora del
// panel, que no se borra.
const PanelHistoryRetention = 90 * 24 * time.Hour

// Report dice qué hizo una corrida de mantenimiento.
type Report struct {
	// ChallengesDeleted son los desafíos vencidos que se borraron.
	ChallengesDeleted int64
	// RawBatchesPurged son los lotes a los que se les borró el cuerpo original.
	RawBatchesPurged int64
	// LinkCodesClosed son las claves de conexión vencidas que se cerraron.
	LinkCodesClosed int64
	// PanelSessionsClosed son las sesiones del panel que vencieron por falta de uso y se
	// cerraron.
	PanelSessionsClosed int64
	// PanelHistoryDeleted son las sesiones cerradas y los dispositivos vencidos del panel,
	// con más de PanelHistoryRetention, que se borraron.
	PanelHistoryDeleted int64
}

// Run hace la limpieza diaria:
//
//  1. borra los desafíos vencidos;
//  2. borra el cuerpo original de los lotes más viejos que la retención. El renglón del lote
//     se conserva, con su hash: las reglas de repetición lo siguen necesitando;
//  3. cierra las claves de conexión que vencieron sin usarse;
//  4. cierra las sesiones del panel que vencieron sin uso (el panel ya no las acepta; esto
//     solo deja el registro en orden) y borra las sesiones y los dispositivos del panel que
//     terminaron hace más de PanelHistoryRetention.
//
// Todo ocurre en una transacción y queda anotado en la bitácora.
func Run(ctx context.Context, pool *pgxpool.Pool, retention time.Duration, now time.Time) (*Report, error) {
	report := &Report{}
	err := db.InTransaction(ctx, pool, func(tx pgx.Tx) error {
		deleted, err := challenges.DeleteExpired(ctx, tx, now)
		if err != nil {
			return err
		}
		report.ChallengesDeleted = deleted

		const purge = `
			UPDATE ingest.batches
			SET raw = NULL,
			    raw_purged_at = $1
			WHERE raw IS NOT NULL
			  AND received_at < $2`
		tag, err := tx.Exec(ctx, purge, now, now.Add(-retention))
		if err != nil {
			return fmt.Errorf("no se pudieron depurar los lotes originales: %w", err)
		}
		report.RawBatchesPurged = tag.RowsAffected()

		const closeCodes = `
			UPDATE core.link_codes
			SET closed_at = $1
			WHERE used_at IS NULL
			  AND closed_at IS NULL
			  AND expires_at <= $1`
		tag, err = tx.Exec(ctx, closeCodes, now)
		if err != nil {
			return fmt.Errorf("no se pudieron cerrar las claves vencidas: %w", err)
		}
		report.LinkCodesClosed = tag.RowsAffected()

		if err := cleanPanel(ctx, tx, report, now); err != nil {
			return err
		}

		return audit.Record(ctx, tx, audit.Entry{
			Actor:  audit.ActorSystem,
			Action: "maintenance.run",
			Detail: map[string]any{
				"challenges_deleted":    report.ChallengesDeleted,
				"raw_batches_purged":    report.RawBatchesPurged,
				"link_codes_closed":     report.LinkCodesClosed,
				"panel_sessions_closed": report.PanelSessionsClosed,
				"panel_history_deleted": report.PanelHistoryDeleted,
			},
		}, now)
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}

// cleanPanel cierra las sesiones vencidas del panel y borra su historial viejo (paso 4 de Run).
func cleanPanel(ctx context.Context, tx pgx.Tx, report *Report, now time.Time) error {
	const closeSessions = `
		UPDATE panel.sessions
		SET ended_at = $1,
		    end_reason = 'expired'
		WHERE ended_at IS NULL
		  AND ((state = 'full' AND last_seen_at <= $2) OR (state <> 'full' AND last_seen_at <= $3))`
	tag, err := tx.Exec(ctx, closeSessions, now, now.Add(-panel.SessionIdleTimeout), now.Add(-panel.PartialSessionTimeout))
	if err != nil {
		return fmt.Errorf("no se pudieron cerrar las sesiones vencidas del panel: %w", err)
	}
	report.PanelSessionsClosed = tag.RowsAffected()

	limit := now.Add(-PanelHistoryRetention)
	tag, err = tx.Exec(ctx, "DELETE FROM panel.sessions WHERE ended_at IS NOT NULL AND ended_at < $1", limit)
	if err != nil {
		return fmt.Errorf("no se pudieron borrar las sesiones viejas del panel: %w", err)
	}
	report.PanelHistoryDeleted = tag.RowsAffected()
	tag, err = tx.Exec(ctx, "DELETE FROM panel.devices WHERE COALESCE(revoked_at, expires_at) < $1", limit)
	if err != nil {
		return fmt.Errorf("no se pudieron borrar los dispositivos viejos del panel: %w", err)
	}
	report.PanelHistoryDeleted += tag.RowsAffected()
	return nil
}
