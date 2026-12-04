package admin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/eliver-perez/adelpos-cloud/internal/audit"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
	"github.com/eliver-perez/adelpos-cloud/internal/wire"
)

// AccountSummary es una cuenta con sus sucursales, para «adelcloud admin listar».
type AccountSummary struct {
	ID        string
	Name      string
	Email     string
	Status    string
	CreatedAt time.Time
	Branches  []BranchSummary
}

// BranchSummary es una sucursal con su vinculación activa, si tiene.
type BranchSummary struct {
	ID        string
	Name      string
	Status    string
	LicenseID string
	// Timezone es la zona horaria del último «establishment» recibido, o vacío.
	Timezone         string
	AppVersion       string
	POSSchemaVersion *int32
	// Link es la vinculación activa, o nil si la sucursal no tiene instalación vinculada.
	Link *LinkSummary
}

// LinkSummary es el estado de una vinculación activa.
type LinkSummary struct {
	ID            string
	ServerID      string
	LinkedAt      time.Time
	LastContactAt *time.Time
	// SkewSeconds es la última diferencia de hora (punto de venta menos nube).
	SkewSeconds *int64
	// Cloud es el estado de la función «cloud», evaluado ahora con la hora de la nube.
	Cloud wire.Cloud
	// Data es lo recibido: época vigente, secuencias, avance de la carga inicial, cuarentena
	// y registros que ya no están en el punto de venta.
	Data wire.Data
}

// BranchInfo identifica a una sucursal en los listados que son de una sola.
type BranchInfo struct {
	ID          string
	AccountID   string
	Name        string
	AccountName string
	Timezone    string
}

// branchInfo carga los datos de una sucursal, o un error para quien ejecuta el comando si
// no existe.
func (admin *Admin) branchInfo(ctx context.Context, querier db.Querier, branchID string) (*BranchInfo, error) {
	branchID, err := checkID(branchID, "la sucursal")
	if err != nil {
		return nil, err
	}
	info := &BranchInfo{ID: branchID}
	var timezone *string
	const query = `
		SELECT b.account_id::text, b.name, a.name, b.timezone
		FROM core.branches b
		JOIN core.accounts a ON a.id = b.account_id
		WHERE b.id = $1`
	err = querier.QueryRow(ctx, query, branchID).Scan(&info.AccountID, &info.Name, &info.AccountName, &timezone)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, userError("No existe una sucursal con el identificador %s.", branchID)
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo consultar la sucursal: %w", err)
	}
	if timezone != nil {
		info.Timezone = *timezone
	}
	return info, nil
}

// List devuelve todas las cuentas con sus sucursales y el estado de cada vinculación.
func (admin *Admin) List(ctx context.Context) ([]AccountSummary, error) {
	now := admin.Clock.Now()
	var accounts []AccountSummary
	err := db.InTransaction(ctx, admin.Pool, func(tx pgx.Tx) error {
		const query = `
			SELECT a.id::text, a.name, a.email, a.status, a.created_at,
			       b.id::text, b.name, b.status, b.license_id::text, b.timezone, b.app_version, b.pos_schema_version,
			       l.id::text, l.server_id::text, l.installation_public_key, l.linked_at, l.last_contact_at,
			       l.last_skew_seconds, l.current_epoch_id::text
			FROM core.accounts a
			LEFT JOIN core.branches b ON b.account_id = a.id
			LEFT JOIN core.links l ON l.branch_id = b.id AND l.unlinked_at IS NULL
			ORDER BY a.created_at, a.id, b.created_at, b.id`
		rows, err := tx.Query(ctx, query)
		if err != nil {
			return fmt.Errorf("no se pudieron consultar las cuentas: %w", err)
		}
		// Primero se leen todos los renglones: mientras la consulta está abierta la conexión
		// no puede ejecutar las consultas del estado de cada vinculación.
		type linkRow struct {
			accountIndex, branchIndex int
			link                      state.Link
		}
		var pending []linkRow
		for rows.Next() {
			var account AccountSummary
			var branchID, branchName, branchStatus, licenseID, timezone, appVersion *string
			var schemaVersion *int32
			var linkID, serverID, publicKey, epochID *string
			var linkedAt, lastContactAt *time.Time
			var skew *int64
			err := rows.Scan(&account.ID, &account.Name, &account.Email, &account.Status, &account.CreatedAt,
				&branchID, &branchName, &branchStatus, &licenseID, &timezone, &appVersion, &schemaVersion,
				&linkID, &serverID, &publicKey, &linkedAt, &lastContactAt, &skew, &epochID)
			if err != nil {
				rows.Close()
				return fmt.Errorf("no se pudo leer una cuenta: %w", err)
			}
			if len(accounts) == 0 || accounts[len(accounts)-1].ID != account.ID {
				accounts = append(accounts, account)
			}
			if branchID == nil {
				continue
			}
			current := &accounts[len(accounts)-1]
			branch := BranchSummary{
				ID:               *branchID,
				Name:             *branchName,
				Status:           *branchStatus,
				LicenseID:        *licenseID,
				Timezone:         text(timezone),
				AppVersion:       text(appVersion),
				POSSchemaVersion: schemaVersion,
			}
			if linkID != nil {
				branch.Link = &LinkSummary{
					ID:            *linkID,
					ServerID:      *serverID,
					LinkedAt:      *linkedAt,
					LastContactAt: lastContactAt,
					SkewSeconds:   skew,
				}
				pending = append(pending, linkRow{
					accountIndex: len(accounts) - 1,
					branchIndex:  len(current.Branches),
					link: state.Link{
						ID:             *linkID,
						AccountID:      account.ID,
						BranchID:       *branchID,
						ServerID:       *serverID,
						PublicKey:      *publicKey,
						LicenseID:      *licenseID,
						CurrentEpochID: epochID,
					},
				})
			}
			current.Branches = append(current.Branches, branch)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("no se pudieron consultar las cuentas: %w", err)
		}

		for _, item := range pending {
			summary := accounts[item.accountIndex].Branches[item.branchIndex].Link
			cloud, err := state.CloudOf(ctx, tx, admin.Trust, &item.link, now)
			if err != nil {
				return err
			}
			data, err := state.DataOf(ctx, tx, &item.link)
			if err != nil {
				return err
			}
			summary.Cloud = cloud
			summary.Data = data
		}
		return audit.Record(ctx, tx, audit.Entry{
			Actor:  admin.Actor,
			Action: "admin.list",
			Detail: map[string]any{"accounts": len(accounts)},
		}, now)
	})
	if err != nil {
		return nil, err
	}
	return accounts, nil
}

// text convierte un texto opcional en texto; nil queda vacío.
func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// AlertRow es una alerta, para «adelcloud admin alertas».
type AlertRow struct {
	ID          string
	Type        string
	AccountID   string
	AccountName string
	BranchID    string
	BranchName  string
	// Timezone es la zona horaria de la sucursal, o vacío.
	Timezone    string
	Occurrences int
	FirstSeenAt time.Time
	LastSeenAt  time.Time
	AttendedAt  *time.Time
	// Detail es el detalle de la alerta en JSON.
	Detail []byte
}

// alertColumns son las columnas de una alerta con los nombres de su cuenta y su sucursal.
const alertColumns = `
	SELECT al.id::text, al.type, al.account_id::text, a.name, coalesce(al.branch_id::text, ''), coalesce(b.name, ''),
	       coalesce(b.timezone, ''), al.occurrences, al.first_seen_at, al.last_seen_at, al.attended_at, al.detail
	FROM ops.alerts al
	JOIN core.accounts a ON a.id = al.account_id
	LEFT JOIN core.branches b ON b.id = al.branch_id`

// scanAlert lee una alerta de una consulta hecha con alertColumns.
func scanAlert(row pgx.Row) (*AlertRow, error) {
	alert := &AlertRow{}
	err := row.Scan(&alert.ID, &alert.Type, &alert.AccountID, &alert.AccountName, &alert.BranchID, &alert.BranchName,
		&alert.Timezone, &alert.Occurrences, &alert.FirstSeenAt, &alert.LastSeenAt, &alert.AttendedAt, &alert.Detail)
	if err != nil {
		return nil, err
	}
	return alert, nil
}

// Alerts devuelve las alertas sin atender, de la más reciente a la más antigua. Con all
// devuelve también las atendidas. limit es el máximo de alertas.
func (admin *Admin) Alerts(ctx context.Context, all bool, limit int) ([]AlertRow, error) {
	query := alertColumns
	if !all {
		query += " WHERE al.attended_at IS NULL"
	}
	query += " ORDER BY al.last_seen_at DESC, al.id LIMIT $1"
	rows, err := admin.Pool.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("no se pudieron consultar las alertas: %w", err)
	}
	defer rows.Close()
	var list []AlertRow
	for rows.Next() {
		alert, err := scanAlert(rows)
		if err != nil {
			return nil, fmt.Errorf("no se pudo leer una alerta: %w", err)
		}
		list = append(list, *alert)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("no se pudieron consultar las alertas: %w", err)
	}
	rows.Close()
	if err := admin.auditRead(ctx, "admin.alerts", "", "", map[string]any{"all": all, "shown": len(list)}); err != nil {
		return nil, err
	}
	return list, nil
}

// AttendAlert marca una alerta como atendida. Devuelve la alerta; si ya estaba atendida no
// cambia nada y changed es falso.
func (admin *Admin) AttendAlert(ctx context.Context, alertID string) (alert *AlertRow, changed bool, err error) {
	alertID, err = checkID(alertID, "la alerta")
	if err != nil {
		return nil, false, err
	}
	now := admin.Clock.Now()
	err = db.InTransaction(ctx, admin.Pool, func(tx pgx.Tx) error {
		alert, err = scanAlert(tx.QueryRow(ctx, alertColumns+" WHERE al.id = $1 FOR UPDATE OF al", alertID))
		if errors.Is(err, pgx.ErrNoRows) {
			return userError("No existe una alerta con el identificador %s.", alertID)
		}
		if err != nil {
			return fmt.Errorf("no se pudo consultar la alerta: %w", err)
		}
		if alert.AttendedAt != nil {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE ops.alerts SET attended_at = $2 WHERE id = $1", alertID, now); err != nil {
			return fmt.Errorf("no se pudo marcar la alerta: %w", err)
		}
		alert.AttendedAt = &now
		changed = true
		return audit.Record(ctx, tx, audit.Entry{
			AccountID: alert.AccountID,
			BranchID:  alert.BranchID,
			Actor:     admin.Actor,
			Action:    "alert.attend",
			Detail:    map[string]any{"alert_id": alertID, "type": alert.Type},
		}, now)
	})
	if err != nil {
		return nil, false, err
	}
	return alert, changed, nil
}

// QuarantineRow es un registro en cuarentena sin resolver.
type QuarantineRow struct {
	ID         string
	Type       string
	RecordID   string
	Version    int64
	Problem    string
	Column     string
	Message    string
	BatchID    string
	ReceivedAt time.Time
	// HasRaw dice si se guardó el contenido original. Nunca se guarda si traía una columna
	// prohibida.
	HasRaw bool
}

// Quarantine devuelve los registros en cuarentena sin resolver de una sucursal, del más
// reciente al más antiguo, y cuántos hay en total. limit es el máximo que se devuelve.
func (admin *Admin) Quarantine(ctx context.Context, branchID string, limit int) (*BranchInfo, []QuarantineRow, int64, error) {
	info, err := admin.branchInfo(ctx, admin.Pool, branchID)
	if err != nil {
		return nil, nil, 0, err
	}
	var total int64
	err = admin.Pool.QueryRow(ctx,
		"SELECT count(*) FROM facts.quarantine WHERE branch_id = $1 AND resolved_at IS NULL", info.ID).Scan(&total)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("no se pudo contar la cuarentena: %w", err)
	}
	const query = `
		SELECT id::text, type, record_id, version, problem, coalesce(column_name, ''), message, batch_id::text,
		       received_at, raw IS NOT NULL
		FROM facts.quarantine
		WHERE branch_id = $1 AND resolved_at IS NULL
		ORDER BY received_at DESC, id
		LIMIT $2`
	rows, err := admin.Pool.Query(ctx, query, info.ID, limit)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("no se pudo consultar la cuarentena: %w", err)
	}
	defer rows.Close()
	var list []QuarantineRow
	for rows.Next() {
		var item QuarantineRow
		err := rows.Scan(&item.ID, &item.Type, &item.RecordID, &item.Version, &item.Problem, &item.Column,
			&item.Message, &item.BatchID, &item.ReceivedAt, &item.HasRaw)
		if err != nil {
			return nil, nil, 0, fmt.Errorf("no se pudo leer la cuarentena: %w", err)
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, 0, fmt.Errorf("no se pudo consultar la cuarentena: %w", err)
	}
	rows.Close()
	err = admin.auditRead(ctx, "admin.quarantine", info.AccountID, info.ID, map[string]any{"open": total})
	if err != nil {
		return nil, nil, 0, err
	}
	return info, list, total, nil
}

// RecordCount cuenta los registros de un tipo en una sucursal.
type RecordCount struct {
	Type string
	// Known es falso si el contrato no conoce el tipo: se guardó sin validar.
	Known bool
	Total int64
	// Deleted son los marcados como borrados en el punto de venta.
	Deleted int64
	// Missing son los marcados «ya no está en el punto de venta» después de restaurar.
	Missing     int64
	LastUpdated time.Time
}

// Records cuenta los registros de una sucursal por tipo. Con recordType devuelve solo ese tipo.
func (admin *Admin) Records(ctx context.Context, branchID string, recordType string) (*BranchInfo, []RecordCount, error) {
	info, err := admin.branchInfo(ctx, admin.Pool, branchID)
	if err != nil {
		return nil, nil, err
	}
	const query = `
		SELECT type, bool_and(known_type), count(*),
		       count(*) FILTER (WHERE deleted),
		       count(*) FILTER (WHERE missing_in_pos),
		       max(updated_at)
		FROM facts.records
		WHERE branch_id = $1 AND ($2 = '' OR type = $2)
		GROUP BY type
		ORDER BY type`
	rows, err := admin.Pool.Query(ctx, query, info.ID, recordType)
	if err != nil {
		return nil, nil, fmt.Errorf("no se pudieron contar los registros: %w", err)
	}
	defer rows.Close()
	var list []RecordCount
	for rows.Next() {
		var item RecordCount
		if err := rows.Scan(&item.Type, &item.Known, &item.Total, &item.Deleted, &item.Missing, &item.LastUpdated); err != nil {
			return nil, nil, fmt.Errorf("no se pudo leer el conteo de registros: %w", err)
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("no se pudieron contar los registros: %w", err)
	}
	rows.Close()
	err = admin.auditRead(ctx, "admin.records", info.AccountID, info.ID, map[string]any{"type": recordType, "types": len(list)})
	if err != nil {
		return nil, nil, err
	}
	return info, list, nil
}
