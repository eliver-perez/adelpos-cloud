package admin

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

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
	CreatedAt        time.Time
	// AutoLink es la bandera «Conexión automática» (contrato 1.1.0).
	AutoLink bool
	// PendingReplacements son las solicitudes de reemplazo de computadora pendientes.
	PendingReplacements int64
	// OpenControlMismatches son las alertas «control_mismatch» sin atender.
	OpenControlMismatches int64
	// Link es la vinculación activa, o nil si la sucursal no tiene instalación vinculada.
	Link *LinkSummary
}

// LinkSummary es el estado de una vinculación activa.
type LinkSummary struct {
	ID            string
	ServerID      string
	AppVersion    string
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
	info := &BranchInfo{ID: branchID}
	var timezone *string
	const query = `
		SELECT b.account_id::text, b.name, a.name, b.timezone
		FROM core.branches b
		JOIN core.accounts a ON a.id = b.account_id
		WHERE b.id = $1`
	err := querier.QueryRow(ctx, query, branchID).Scan(&info.AccountID, &info.Name, &info.AccountName, &timezone)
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

// List devuelve todas las cuentas con sus sucursales y el estado de cada vinculación. Recorre
// las cuentas una por una, cada una en su propia transacción.
func (admin *Admin) List(ctx context.Context) ([]AccountSummary, error) {
	accountIDs, err := admin.AccountIDs(ctx)
	if err != nil {
		return nil, err
	}
	accounts := make([]AccountSummary, 0, len(accountIDs))
	for _, accountID := range accountIDs {
		account, err := admin.AccountSummary(ctx, accountID)
		if err != nil {
			return nil, err
		}
		if account != nil {
			accounts = append(accounts, *account)
		}
	}
	if err := admin.auditRead(ctx, "admin.list", "", "", map[string]any{"accounts": len(accounts)}); err != nil {
		return nil, err
	}
	return accounts, nil
}

// AccountSummary devuelve una cuenta con sus sucursales y el estado de cada vinculación, o
// nil si no existe.
func (admin *Admin) AccountSummary(ctx context.Context, accountID string) (*AccountSummary, error) {
	now := admin.Clock.Now()
	var account *AccountSummary
	err := admin.inAccount(ctx, accountID, func(tx pgx.Tx) error {
		const query = `
			SELECT a.id::text, a.name, a.email, a.status, a.created_at,
			       b.id::text, b.name, b.status, b.license_id::text, b.timezone, b.app_version, b.pos_schema_version,
			       b.created_at, b.auto_link,
			       (SELECT count(*) FROM core.link_replacements r WHERE r.branch_id = b.id AND r.status = 'pending'),
			       (SELECT count(*) FROM ops.alerts al
			        WHERE al.branch_id = b.id AND al.type = 'control_mismatch' AND al.attended_at IS NULL),
			       l.id::text, l.server_id::text, l.installation_public_key, l.linked_at, l.last_contact_at,
			       l.last_skew_seconds, l.current_epoch_id::text, l.app_version
			FROM core.accounts a
			LEFT JOIN core.branches b ON b.account_id = a.id
			LEFT JOIN core.links l ON l.branch_id = b.id AND l.unlinked_at IS NULL
			WHERE a.id = $1
			ORDER BY b.created_at, b.id`
		rows, err := tx.Query(ctx, query, accountID)
		if err != nil {
			return fmt.Errorf("no se pudo consultar la cuenta: %w", err)
		}
		// Primero se leen todos los renglones: mientras la consulta está abierta la conexión
		// no puede ejecutar las consultas del estado de cada vinculación.
		type linkRow struct {
			branchIndex int
			link        state.Link
		}
		var pending []linkRow
		for rows.Next() {
			var current AccountSummary
			var branchID, branchName, branchStatus, licenseID, timezone, appVersion *string
			var schemaVersion *int32
			var branchCreated *time.Time
			var autoLink *bool
			var replacements, mismatches int64
			var linkID, serverID, publicKey, epochID, linkVersion *string
			var linkedAt, lastContactAt *time.Time
			var skew *int64
			err := rows.Scan(&current.ID, &current.Name, &current.Email, &current.Status, &current.CreatedAt,
				&branchID, &branchName, &branchStatus, &licenseID, &timezone, &appVersion, &schemaVersion,
				&branchCreated, &autoLink, &replacements, &mismatches,
				&linkID, &serverID, &publicKey, &linkedAt, &lastContactAt, &skew, &epochID, &linkVersion)
			if err != nil {
				rows.Close()
				return fmt.Errorf("no se pudo leer la cuenta: %w", err)
			}
			if account == nil {
				account = &current
			}
			if branchID == nil {
				continue
			}
			branch := BranchSummary{
				ID:                    *branchID,
				Name:                  *branchName,
				Status:                *branchStatus,
				LicenseID:             *licenseID,
				Timezone:              text(timezone),
				AppVersion:            text(appVersion),
				POSSchemaVersion:      schemaVersion,
				CreatedAt:             *branchCreated,
				AutoLink:              *autoLink,
				PendingReplacements:   replacements,
				OpenControlMismatches: mismatches,
			}
			if linkID != nil {
				branch.Link = &LinkSummary{
					ID:            *linkID,
					ServerID:      *serverID,
					AppVersion:    text(linkVersion),
					LinkedAt:      *linkedAt,
					LastContactAt: lastContactAt,
					SkewSeconds:   skew,
				}
				pending = append(pending, linkRow{
					branchIndex: len(account.Branches),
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
			account.Branches = append(account.Branches, branch)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("no se pudo consultar la cuenta: %w", err)
		}

		for _, item := range pending {
			summary := account.Branches[item.branchIndex].Link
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
		return nil
	})
	if err != nil {
		return nil, err
	}
	return account, nil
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
	list, err := admin.FindAlerts(ctx, AlertFilter{All: all, Limit: limit})
	if err != nil {
		return nil, err
	}
	if err := admin.auditRead(ctx, "admin.alerts", "", "", map[string]any{"all": all, "shown": len(list)}); err != nil {
		return nil, err
	}
	return list, nil
}

// AlertFilter elige qué alertas devuelve FindAlerts.
type AlertFilter struct {
	// All incluye las atendidas.
	All bool
	// Type, si no está vacío, deja solo las de ese tipo.
	Type string
	// BranchID, si no está vacío, deja solo las de esa sucursal.
	BranchID string
	// Limit es el máximo de alertas.
	Limit int
}

// FindAlerts devuelve las alertas que pide el filtro, de la más reciente a la más antigua.
// Recorre las cuentas una por una (o solo la de la sucursal del filtro) y junta lo que
// encuentra.
func (admin *Admin) FindAlerts(ctx context.Context, filter AlertFilter) ([]AlertRow, error) {
	var accountIDs []string
	if filter.BranchID != "" {
		branchID, err := checkID(filter.BranchID, "la sucursal")
		if err != nil {
			return nil, err
		}
		accountID, err := admin.accountOfBranch(ctx, branchID)
		if err != nil {
			return nil, err
		}
		filter.BranchID = branchID
		accountIDs = []string{accountID}
	} else {
		var err error
		if accountIDs, err = admin.AccountIDs(ctx); err != nil {
			return nil, err
		}
	}
	// La condición de la cuenta va explícita: con el usuario dueño (la terminal) la seguridad por
	// renglón deja ver todas las cuentas, y sin ella cada vuelta traería las alertas de todas.
	query := alertColumns + `
		WHERE al.account_id = $5::uuid
		  AND ($1 OR al.attended_at IS NULL)
		  AND ($2 = '' OR al.type = $2)
		  AND ($3 = '' OR al.branch_id::text = $3)
		ORDER BY al.last_seen_at DESC, al.id
		LIMIT $4`
	var list []AlertRow
	for _, accountID := range accountIDs {
		err := admin.inAccount(ctx, accountID, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, query, filter.All, filter.Type, filter.BranchID, filter.Limit, accountID)
			if err != nil {
				return fmt.Errorf("no se pudieron consultar las alertas: %w", err)
			}
			defer rows.Close()
			for rows.Next() {
				alert, err := scanAlert(rows)
				if err != nil {
					return fmt.Errorf("no se pudo leer una alerta: %w", err)
				}
				list = append(list, *alert)
			}
			if err := rows.Err(); err != nil {
				return fmt.Errorf("no se pudieron consultar las alertas: %w", err)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	// Las de todas las cuentas juntas, de la más reciente a la más antigua.
	sort.SliceStable(list, func(left, right int) bool {
		if !list[left].LastSeenAt.Equal(list[right].LastSeenAt) {
			return list[left].LastSeenAt.After(list[right].LastSeenAt)
		}
		return list[left].ID < list[right].ID
	})
	if len(list) > filter.Limit {
		list = list[:filter.Limit]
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
	var accountID string
	err = admin.Pool.QueryRow(ctx, "SELECT account_id::text FROM ops.find_alert($1)", alertID).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, userError("No existe una alerta con el identificador %s.", alertID)
	}
	if err != nil {
		return nil, false, fmt.Errorf("no se pudo consultar la alerta: %w", err)
	}
	now := admin.Clock.Now()
	err = admin.inAccount(ctx, accountID, func(tx pgx.Tx) error {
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
		return admin.record(ctx, tx, audit.Entry{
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
	// prohibida o una que el contrato excluye de su tipo.
	HasRaw bool
}

// Quarantine devuelve los registros en cuarentena sin resolver de una sucursal, del más
// reciente al más antiguo, y cuántos hay en total. limit es el máximo que se devuelve.
func (admin *Admin) Quarantine(ctx context.Context, branchID string, limit int) (*BranchInfo, []QuarantineRow, int64, error) {
	var info *BranchInfo
	var list []QuarantineRow
	var total int64
	err := admin.inBranch(ctx, branchID, func(tx pgx.Tx, branchID string, _ string) error {
		var err error
		if info, err = admin.branchInfo(ctx, tx, branchID); err != nil {
			return err
		}
		err = tx.QueryRow(ctx,
			"SELECT count(*) FROM facts.quarantine WHERE branch_id = $1 AND resolved_at IS NULL", info.ID).Scan(&total)
		if err != nil {
			return fmt.Errorf("no se pudo contar la cuarentena: %w", err)
		}
		const query = `
			SELECT id::text, type, record_id, version, problem, coalesce(column_name, ''), message, batch_id::text,
			       received_at, raw IS NOT NULL
			FROM facts.quarantine
			WHERE branch_id = $1 AND resolved_at IS NULL
			ORDER BY received_at DESC, id
			LIMIT $2`
		rows, err := tx.Query(ctx, query, info.ID, limit)
		if err != nil {
			return fmt.Errorf("no se pudo consultar la cuarentena: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var item QuarantineRow
			err := rows.Scan(&item.ID, &item.Type, &item.RecordID, &item.Version, &item.Problem, &item.Column,
				&item.Message, &item.BatchID, &item.ReceivedAt, &item.HasRaw)
			if err != nil {
				return fmt.Errorf("no se pudo leer la cuarentena: %w", err)
			}
			list = append(list, item)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("no se pudo consultar la cuarentena: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, 0, err
	}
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

// LegacyLot es un lote del historial del sistema anterior, con su estado en la nube
// (contrato, sección 11.5).
type LegacyLot struct {
	ID string
	// FirstSeenAt es cuándo conoció la nube el lote.
	FirstSeenAt time.Time
	// CompletedAt es cuándo quedó completo: cuando se cerró una carga inicial que lo traía.
	// Es nil si todavía no lo está.
	CompletedAt *time.Time
	// ReplacedAt es cuándo quedó reemplazado, o nil si no lo está.
	ReplacedAt *time.Time
	// ReplacedReason es el motivo del reemplazo: alerts.LegacyReplacedByPOS (lo dijo el punto
	// de venta) o alerts.LegacyNotInEpoch (no llegó en la carga inicial de una época nueva).
	// Vacío si no está reemplazado.
	ReplacedReason string
	// Rows cuenta las filas legacy_* del lote que la nube guarda. Se conservan aunque el lote
	// esté reemplazado.
	Rows int64
}

// Current dice si el lote está vigente: completo y no reemplazado. Solo las filas de los
// lotes vigentes cuentan en los reportes.
func (lot LegacyLot) Current() bool {
	return lot.CompletedAt != nil && lot.ReplacedAt == nil
}

// legacyPrefix es el prefijo de los tipos del historial del sistema anterior.
const legacyPrefix = "legacy_"

// IsLegacyType dice si un tipo de registro es del historial del sistema anterior.
func IsLegacyType(recordType string) bool {
	return strings.HasPrefix(recordType, legacyPrefix)
}

// legacyRowTypes devuelve los tipos del contrato cuyas filas pertenecen a un lote del
// historial anterior: los «legacy_…» que tienen la columna batch_id.
func legacyRowTypes() []string {
	var names []string
	for _, recordType := range cloudcontract.RecordTypes() {
		if IsLegacyType(recordType.Name) && recordType.Column("batch_id") != nil {
			names = append(names, recordType.Name)
		}
	}
	return names
}

// Records cuenta los registros de una sucursal por tipo y devuelve los lotes del historial
// del sistema anterior con su estado. Con recordType devuelve solo ese tipo, y los lotes solo
// si el tipo es del historial anterior.
func (admin *Admin) Records(ctx context.Context, branchID string, recordType string) (*BranchInfo, []RecordCount, []LegacyLot, error) {
	var info *BranchInfo
	var list []RecordCount
	var lots []LegacyLot
	err := admin.inBranch(ctx, branchID, func(tx pgx.Tx, branchID string, _ string) error {
		var err error
		if info, err = admin.branchInfo(ctx, tx, branchID); err != nil {
			return err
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
		rows, err := tx.Query(ctx, query, info.ID, recordType)
		if err != nil {
			return fmt.Errorf("no se pudieron contar los registros: %w", err)
		}
		for rows.Next() {
			var item RecordCount
			if err := rows.Scan(&item.Type, &item.Known, &item.Total, &item.Deleted, &item.Missing, &item.LastUpdated); err != nil {
				rows.Close()
				return fmt.Errorf("no se pudo leer el conteo de registros: %w", err)
			}
			list = append(list, item)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("no se pudieron contar los registros: %w", err)
		}
		if recordType == "" || IsLegacyType(recordType) {
			if lots, err = legacyLots(ctx, tx, info.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	err = admin.auditRead(ctx, "admin.records", info.AccountID, info.ID,
		map[string]any{"type": recordType, "types": len(list), "legacy_batches": len(lots)})
	if err != nil {
		return nil, nil, nil, err
	}
	return info, list, lots, nil
}

// legacyLots devuelve los lotes del historial anterior que la nube conoce de una sucursal,
// del primero que conoció al último, cada uno con su estado y con cuántas filas guarda.
func legacyLots(ctx context.Context, querier db.Querier, branchID string) ([]LegacyLot, error) {
	const query = `
		SELECT lb.legacy_batch_id::text, lb.first_seen_at, lb.completed_at, lb.replaced_at,
		       coalesce(lb.replaced_reason, ''), coalesce(counts.total, 0)
		FROM ingest.legacy_batches lb
		LEFT JOIN (
			SELECT r.data->>'batch_id' AS lot, count(*) AS total
			FROM facts.records r
			WHERE r.branch_id = $1 AND r.type = ANY($2::text[]) AND NOT r.deleted
			GROUP BY 1
		) counts ON counts.lot = lb.legacy_batch_id::text
		WHERE lb.branch_id = $1
		ORDER BY lb.first_seen_at, lb.legacy_batch_id`
	rows, err := querier.Query(ctx, query, branchID, legacyRowTypes())
	if err != nil {
		return nil, fmt.Errorf("no se pudieron consultar los lotes del historial anterior: %w", err)
	}
	defer rows.Close()
	var lots []LegacyLot
	for rows.Next() {
		var lot LegacyLot
		err := rows.Scan(&lot.ID, &lot.FirstSeenAt, &lot.CompletedAt, &lot.ReplacedAt, &lot.ReplacedReason, &lot.Rows)
		if err != nil {
			return nil, fmt.Errorf("no se pudo leer un lote del historial anterior: %w", err)
		}
		lots = append(lots, lot)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("no se pudieron consultar los lotes del historial anterior: %w", err)
	}
	return lots, nil
}

// BranchWithAccount devuelve una sucursal con el resumen de su cuenta (el mismo de «listar»),
// o un error para quien ejecuta el comando si no existe.
func (admin *Admin) BranchWithAccount(ctx context.Context, branchID string) (*AccountSummary, *BranchSummary, error) {
	branchID, err := checkID(branchID, "la sucursal")
	if err != nil {
		return nil, nil, err
	}
	accountID, err := admin.accountOfBranch(ctx, branchID)
	if err != nil {
		return nil, nil, err
	}
	account, err := admin.AccountSummary(ctx, accountID)
	if err != nil {
		return nil, nil, err
	}
	if account != nil {
		for index := range account.Branches {
			if account.Branches[index].ID == branchID {
				return account, &account.Branches[index], nil
			}
		}
	}
	return nil, nil, userError("No existe una sucursal con el identificador %s.", branchID)
}

// Replacement es una solicitud de reemplazo de computadora de la conexión automática
// (D-128).
type Replacement struct {
	ID string
	// ServerID es el de la computadora que pide entrar.
	ServerID   string
	AppVersion string
	// Status es «pending» o «approved».
	Status          string
	RequestedAt     time.Time
	LastRequestedAt time.Time
	// Requests es cuántas veces lo pidió.
	Requests int
	// ApprovalExpiresAt es hasta cuándo vale la aprobación, si está aprobada.
	ApprovalExpiresAt *time.Time
	// LicenseRevision y ActivationID son los de la licencia que presentó en su última
	// petición, e IP la dirección de esa petición (D-141). Nil en las solicitudes anteriores
	// a la migración 0004.
	LicenseRevision *int64
	ActivationID    *string
	IP              *string
}

// Replacements devuelve las solicitudes de reemplazo abiertas de una sucursal: las pendientes
// y las aprobadas que no han vencido, de la más reciente a la más antigua.
func (admin *Admin) Replacements(ctx context.Context, branchID string) ([]Replacement, error) {
	now := admin.Clock.Now()
	var list []Replacement
	err := admin.inBranch(ctx, branchID, func(tx pgx.Tx, branchID string, accountID string) error {
		const query = `
			SELECT id::text, server_id::text, app_version, status, requested_at, last_requested_at, requests,
			       approval_expires_at, license_revision, activation_id::text, ip
			FROM core.link_replacements
			WHERE branch_id = $1
			  AND (status = 'pending' OR (status = 'approved' AND approval_expires_at > $2))
			ORDER BY last_requested_at DESC, id`
		rows, err := tx.Query(ctx, query, branchID, now)
		if err != nil {
			return fmt.Errorf("no se pudieron consultar las solicitudes de reemplazo: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var item Replacement
			if err := rows.Scan(&item.ID, &item.ServerID, &item.AppVersion, &item.Status, &item.RequestedAt,
				&item.LastRequestedAt, &item.Requests, &item.ApprovalExpiresAt, &item.LicenseRevision,
				&item.ActivationID, &item.IP); err != nil {
				return fmt.Errorf("no se pudo leer una solicitud de reemplazo: %w", err)
			}
			list = append(list, item)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}
