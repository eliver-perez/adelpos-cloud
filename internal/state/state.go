// Package state arma los objetos que se repiten en las respuestas de la API: «link», «cloud»,
// «data» y «clock». También carga y bloquea la vinculación de una petición.
package state

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/alerts"
	"github.com/eliver-perez/adelpos-cloud/internal/apierr"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/licensing"
	"github.com/eliver-perez/adelpos-cloud/internal/wire"
)

// Estados de una cuenta y de una sucursal.
const (
	StatusActive    = "active"
	StatusSuspended = "suspended"
)

// Trust son las llaves de licencias en las que confía esta nube, todas de su entorno.
type Trust struct {
	Environment string
	Keys        map[string]ed25519.PublicKey
}

// Link es una vinculación con los datos de su sucursal y de su cuenta.
type Link struct {
	ID        string
	AccountID string
	BranchID  string
	// ServerID y PublicKey son el par de la instalación vinculada.
	ServerID  string
	PublicKey string
	LinkedAt  time.Time
	// UnlinkedAt y UnlinkReason están vacíos mientras la vinculación sigue activa.
	UnlinkedAt   *time.Time
	UnlinkReason *string
	// LastContactAt es la petición firmada anterior, o nil si no ha habido ninguna.
	LastContactAt *time.Time
	// CurrentEpochID es la época vigente (ingest.epochs), o nil antes del primer lote.
	CurrentEpochID *string

	AccountName   string
	AccountStatus string
	BranchName    string
	BranchStatus  string
	// LicenseID es la licencia que el propietario registró para la sucursal.
	LicenseID string
	// Lo último que informó el punto de venta de la sucursal.
	BranchPOSSchemaVersion *int32
	BranchAppVersion       *string
}

// Active dice si la vinculación sigue abierta.
func (link *Link) Active() bool {
	return link.UnlinkedAt == nil
}

// Suspended dice si la cuenta o la sucursal están suspendidas.
func (link *Link) Suspended() bool {
	return link.AccountStatus != StatusActive || link.BranchStatus != StatusActive
}

// LoadLink carga una vinculación y la bloquea hasta el final de la transacción.
//
// El candado hace que las peticiones de una misma sucursal se atiendan de una en una: dos
// lotes con la misma secuencia que llegan a la vez se resuelven en orden, y una vinculación
// nueva no se cruza con un envío en curso. Siempre se toma primero el de la sucursal y luego
// el de la vinculación, en ese orden en todo el servicio, para que dos transacciones no se
// queden esperándose entre sí.
//
// Devuelve nil si la vinculación no existe (o no es de la cuenta de la transacción).
func LoadLink(ctx context.Context, tx pgx.Tx, linkID string, branchID string) (*Link, error) {
	var locked string
	err := tx.QueryRow(ctx, "SELECT id::text FROM core.branches WHERE id = $1 FOR NO KEY UPDATE", branchID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo bloquear la sucursal: %w", err)
	}

	const query = `
		SELECT l.id::text, l.account_id::text, l.branch_id::text, l.server_id::text, l.installation_public_key,
		       l.linked_at, l.unlinked_at, l.unlink_reason, l.last_contact_at, l.current_epoch_id::text,
		       a.name, a.status, b.name, b.status, b.license_id::text, b.pos_schema_version, b.app_version
		FROM core.links l
		JOIN core.branches b ON b.id = l.branch_id
		JOIN core.accounts a ON a.id = l.account_id
		WHERE l.id = $1 AND l.branch_id = $2
		FOR NO KEY UPDATE OF l`
	link := &Link{}
	err = tx.QueryRow(ctx, query, linkID, branchID).Scan(
		&link.ID, &link.AccountID, &link.BranchID, &link.ServerID, &link.PublicKey,
		&link.LinkedAt, &link.UnlinkedAt, &link.UnlinkReason, &link.LastContactAt, &link.CurrentEpochID,
		&link.AccountName, &link.AccountStatus, &link.BranchName, &link.BranchStatus, &link.LicenseID,
		&link.BranchPOSSchemaVersion, &link.BranchAppVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo cargar la vinculación: %w", err)
	}
	return link, nil
}

// LinkInfo arma el objeto «link».
func LinkInfo(link *Link) wire.Link {
	return wire.Link{
		LinkID:      link.ID,
		BranchName:  link.BranchName,
		AccountName: link.AccountName,
		LinkedAt:    cloudcontract.FormatInstant(link.LinkedAt),
	}
}

// ClockOf arma el objeto «clock»: compara la hora del punto de venta con la de la nube.
// thresholdSeconds es el umbral del aviso. La hora nunca rechaza nada: es solo un aviso.
func ClockOf(posTime time.Time, now time.Time, thresholdSeconds int64) wire.Clock {
	skew, warning := cloudcontract.ClockSkew(posTime, now, thresholdSeconds)
	return wire.Clock{
		POSTime:     cloudcontract.FormatInstant(posTime),
		ServerTime:  cloudcontract.FormatInstant(now),
		SkewSeconds: skew,
		Warning:     warning,
	}
}

// CloudOf evalúa la función «cloud» de una vinculación con la hora de la nube.
//
// Toma la licencia guardada para el license_id de la sucursal, la vuelve a verificar contra
// el par vinculado y aplica la regla de «función activa» del contrato de licencias. Nunca
// usa la hora del punto de venta ni el «issued_at» de la licencia.
//
// Si no hay licencia guardada, o la guardada no es de este par (por ejemplo, se emitió para
// la computadora anterior), la función está inactiva con el motivo «license_missing»: el
// punto de venta debe entregar su licencia con PUT /license.
//
// Además deja anotado en core.licenses el resultado, cuando cambia, para los listados.
func CloudOf(ctx context.Context, tx pgx.Tx, trust Trust, link *Link, now time.Time) (wire.Cloud, error) {
	cloud := wire.Cloud{
		Active:      false,
		Reason:      cloudcontract.CloudReasonLicenseMissing,
		LicenseID:   link.LicenseID,
		EvaluatedAt: cloudcontract.FormatInstant(now),
	}

	var jws string
	var storedActive bool
	var storedReason string
	err := tx.QueryRow(ctx,
		"SELECT jws, cloud_active, cloud_reason FROM core.licenses WHERE license_id = $1 AND branch_id = $2",
		link.LicenseID, link.BranchID).Scan(&jws, &storedActive, &storedReason)
	if errors.Is(err, pgx.ErrNoRows) {
		return cloud, nil
	}
	if err != nil {
		return cloud, fmt.Errorf("no se pudo leer la licencia guardada: %w", err)
	}

	installation := licensing.Installation{ServerID: link.ServerID, PublicKey: link.PublicKey}
	license, err := licensing.VerifyForCloud(jws, trust.Environment, trust.Keys, installation, nil)
	if err != nil {
		// La licencia guardada no vale para este par: se trata como si no hubiera licencia.
		return cloud, nil
	}

	cloud = CloudFromLicense(license, now)
	if cloud.Active != storedActive || cloud.Reason != storedReason {
		_, err := tx.Exec(ctx,
			"UPDATE core.licenses SET cloud_active = $1, cloud_reason = $2, evaluated_at = $3 WHERE license_id = $4",
			cloud.Active, cloud.Reason, now, link.LicenseID)
		if err != nil {
			return cloud, fmt.Errorf("no se pudo anotar el estado de cloud: %w", err)
		}
	}
	return cloud, nil
}

// CloudFromLicense arma el objeto «cloud» a partir de una licencia ya verificada, con la hora
// de la nube. No lee ni escribe nada: la conexión automática lo usa con la licencia que
// presenta la instalación, antes de guardarla.
func CloudFromLicense(license *licensing.License, now time.Time) wire.Cloud {
	result := licensing.CloudStatus(license, now)
	revision := license.LicenseRevision
	cloud := wire.Cloud{
		Active:          result.Active,
		Reason:          result.Reason,
		LicenseID:       license.LicenseID,
		LicenseRevision: &revision,
		EvaluatedAt:     cloudcontract.FormatInstant(now),
	}
	if until, graceEndsAt, ok := licensing.CloudTerms(license); ok {
		untilText := cloudcontract.FormatInstant(until)
		graceText := cloudcontract.FormatInstant(graceEndsAt)
		cloud.Until = &untilText
		cloud.GraceEndsAt = &graceText
	}
	return cloud
}

// CloudInactive arma el rechazo «cloud_inactive», con los datos del objeto «cloud» en sus
// detalles (contrato, sección 7.3).
func CloudInactive(cloud wire.Cloud) *apierr.Error {
	return apierr.New(cloudcontract.CodeCloudInactive).
		With("reason", cloud.Reason).
		With("license_id", cloud.LicenseID).
		With("license_revision", cloud.LicenseRevision).
		With("until", cloud.Until).
		With("grace_ends_at", cloud.GraceEndsAt)
}

// DataOf arma el objeto «data»: la época vigente, las secuencias de sus dos flujos, el avance
// de la carga inicial, los lotes del historial anterior completos y no reemplazados, y los
// contadores de cuarentena y de registros que ya no están en el punto de venta.
//
// Es una sola consulta. Las dos cuentas usan índices parciales, así que no recorren los
// registros de la sucursal.
func DataOf(ctx context.Context, tx pgx.Tx, link *Link) (wire.Data, error) {
	const query = `
		SELECT e.data_epoch,
		       coalesce(e.history_complete, false),
		       coalesce(e.history_sent_records, 0),
		       coalesce(e.history_total_records, 0),
		       coalesce(live.last_sequence, 0),
		       live.last_batch_at,
		       coalesce(history.last_sequence, 0),
		       history.last_batch_at,
		       (SELECT coalesce(array_agg(lb.legacy_batch_id::text ORDER BY lb.legacy_batch_id::text), '{}')
		          FROM ingest.legacy_batches lb
		         WHERE lb.branch_id = $1
		           AND lb.completed_at IS NOT NULL
		           AND lb.replaced_at IS NULL),
		       (SELECT count(*) FROM facts.quarantine q WHERE q.branch_id = $1 AND q.resolved_at IS NULL),
		       (SELECT count(*) FROM facts.records r WHERE r.branch_id = $1 AND r.missing_in_pos)
		FROM (SELECT 1) AS one
		LEFT JOIN ingest.epochs e ON e.id = $2
		LEFT JOIN ingest.streams live ON live.epoch_id = e.id AND live.stream = 'live'
		LEFT JOIN ingest.streams history ON history.epoch_id = e.id AND history.stream = 'history'`

	var data wire.Data
	var liveAt, historyAt *time.Time
	err := tx.QueryRow(ctx, query, link.BranchID, link.CurrentEpochID).Scan(
		&data.Epoch,
		&data.Streams.History.Complete,
		&data.Streams.History.SentRecords,
		&data.Streams.History.TotalRecords,
		&data.Streams.Live.LastSequence,
		&liveAt,
		&data.Streams.History.LastSequence,
		&historyAt,
		&data.LegacyBatchesComplete,
		&data.QuarantinedRecords,
		&data.MissingAfterRestore)
	if err != nil {
		return data, fmt.Errorf("no se pudo leer el estado de los datos: %w", err)
	}
	data.Streams.Live.LastBatchAt = FormatOptional(liveAt)
	data.Streams.History.LastBatchAt = FormatOptional(historyAt)
	if data.LegacyBatchesComplete == nil {
		data.LegacyBatchesComplete = []string{}
	}
	return data, nil
}

// FormatOptional escribe un instante opcional con el formato del contrato; nil se queda nil
// y viaja como null.
func FormatOptional(instant *time.Time) *string {
	if instant == nil {
		return nil
	}
	text := cloudcontract.FormatInstant(*instant)
	return &text
}

// NoteContact anota en la vinculación que la instalación acaba de comunicarse: la hora de la
// nube, la hora que firmó el punto de venta y la diferencia entre las dos. Devuelve el objeto
// «clock» de la respuesta.
//
// Si la diferencia pasa del umbral deja la alerta «clock_skew», una por vinculación y por
// día. La hora nunca rechaza una petición: es solo un aviso.
func NoteContact(ctx context.Context, tx pgx.Tx, link *Link, posTime time.Time, now time.Time, thresholdSeconds int64) (wire.Clock, error) {
	clock := ClockOf(posTime, now, thresholdSeconds)
	const statement = `
		UPDATE core.links
		SET last_contact_at = $2,
		    last_pos_time = $3,
		    last_skew_seconds = $4
		WHERE id = $1`
	if _, err := tx.Exec(ctx, statement, link.ID, now, posTime, clock.SkewSeconds); err != nil {
		return clock, fmt.Errorf("no se pudo anotar la última comunicación: %w", err)
	}
	if !clock.Warning {
		return clock, nil
	}
	err := alerts.Raise(ctx, tx, alerts.Alert{
		AccountID: link.AccountID,
		BranchID:  link.BranchID,
		LinkID:    link.ID,
		Type:      alerts.TypeClockSkew,
		DedupeKey: fmt.Sprintf("%s:%s:%s", alerts.TypeClockSkew, link.ID, alerts.Day(now)),
		Detail: map[string]any{
			"pos_time":     clock.POSTime,
			"server_time":  clock.ServerTime,
			"skew_seconds": clock.SkewSeconds,
		},
	}, now)
	return clock, err
}

// FoundLink es lo que la nube sabe de un par antes de conocer su cuenta: solo
// identificadores, y si su vinculación sigue abierta.
type FoundLink struct {
	LinkID    string
	AccountID string
	BranchID  string
	// UnlinkedAt y UnlinkReason están vacíos si la vinculación está activa.
	UnlinkedAt   *time.Time
	UnlinkReason *string
}

// Active dice si la vinculación encontrada sigue abierta.
func (found *FoundLink) Active() bool {
	return found.UnlinkedAt == nil
}

// FindLink busca la vinculación de un par (server_id y llave pública) en cualquier cuenta.
// Devuelve la activa; si no hay, la última que se cerró, y nil si el par nunca se vinculó.
//
// Usa la función core.find_link, que es lo único que el usuario de la aplicación puede
// consultar sin haber fijado una cuenta.
func FindLink(ctx context.Context, querier db.Querier, serverID string, publicKey string) (*FoundLink, error) {
	found := &FoundLink{}
	const query = `
		SELECT link_id::text, account_id::text, branch_id::text, unlinked_at, unlink_reason
		FROM core.find_link($1, $2)`
	err := querier.QueryRow(ctx, query, serverID, publicKey).Scan(
		&found.LinkID, &found.AccountID, &found.BranchID, &found.UnlinkedAt, &found.UnlinkReason)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo consultar la vinculación del par: %w", err)
	}
	return found, nil
}
