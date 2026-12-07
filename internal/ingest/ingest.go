// Package ingest recibe un lote: aplica las reglas de época y de secuencia, guarda el lote
// original, aplica sus registros, compara sus cortes de control y avanza la secuencia. Todo
// ocurre dentro de la transacción de la petición: si algo falla no queda nada a medias, y el
// punto de venta puede reintentar el mismo lote.
package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	// Las zonas horarias van dentro del programa: así la zona que envía un punto de venta se
	// reconoce igual en cualquier servidor, tenga o no instalado el paquete tzdata.
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/alerts"
	"github.com/eliver-perez/adelpos-cloud/internal/apierr"
	"github.com/eliver-perez/adelpos-cloud/internal/checkpoints"
	"github.com/eliver-perez/adelpos-cloud/internal/ids"
	"github.com/eliver-perez/adelpos-cloud/internal/records"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
	"github.com/eliver-perez/adelpos-cloud/internal/wire"
)

// Tipos de registro con un trato especial.
const (
	// typeEstablishment trae la zona horaria de la sucursal.
	typeEstablishment = "establishment"
	// typeLegacyImportBatches son los lotes del historial del sistema anterior.
	typeLegacyImportBatches = "legacy_import_batches"
)

// Request es un lote ya autenticado: la petición pasó la firma y la vinculación está
// bloqueada dentro de la transacción.
type Request struct {
	Link *state.Link
	// Cloud es el estado de la función «cloud» evaluado en esta petición.
	Cloud wire.Cloud
	// Body es el cuerpo ya descomprimido.
	Body []byte
	// Raw es el cuerpo comprimido con gzip, para guardarlo como lote original.
	Raw []byte
	// Now es la hora de la nube.
	Now time.Time
}

// Result es lo que pasó con un lote aceptado (o repetido).
type Result struct {
	Stream    string
	Sequence  int64
	Duplicate bool
	Records   wire.RecordCounts
	// Checkpoints son los cortes de control del lote con su resultado. Nunca es nil.
	Checkpoints []wire.CheckpointResult
}

// epoch es una época de datos de la vinculación.
type epoch struct {
	ID              string
	DataEpoch       string
	Ordinal         int
	HistoryComplete bool
}

// Handle procesa un lote. Devuelve el resultado, o un rechazo del contrato, o un error
// inesperado. Un rechazo no deshace lo que la transacción ya anotó (por ejemplo, la alerta
// de una secuencia en conflicto): quien llama confirma la transacción igual.
func Handle(ctx context.Context, tx pgx.Tx, request Request) (*Result, *apierr.Error, error) {
	link := request.Link

	// 1. Sin la función «cloud» activa no se recibe nada. El punto de venta pausa sus envíos
	//    sin perder datos y reintenta más tarde.
	if !request.Cloud.Active {
		return nil, cloudInactive(request.Cloud), nil
	}

	// 2. El sobre. Un sobre inválido rechaza el lote completo.
	batch, problem := cloudcontract.ParseBatch(request.Body)
	if problem != nil {
		rejection := apierr.New(cloudcontract.CodeInvalidBatch).
			With("field", problem.Field).
			With("problem", problem.Problem)
		return nil, rejection, nil
	}
	contentHash := cloudcontract.SHA256Hex(request.Body)

	// 3. La época.
	current, err := findEpoch(ctx, tx, link.ID, batch.DataEpoch)
	if err != nil {
		return nil, nil, err
	}
	if current != nil && (link.CurrentEpochID == nil || current.ID != *link.CurrentEpochID) {
		rejection, err := epochSuperseded(ctx, tx, link, batch, request.Now)
		return nil, rejection, err
	}

	// 4. Las reglas de secuencia. En una época que la nube todavía no ha visto no hay nada
	//    guardado: la última secuencia es cero.
	var lastSequence int64
	if current != nil {
		stored, err := findBatch(ctx, tx, current.ID, batch.BatchID)
		if err != nil {
			return nil, nil, err
		}
		if stored != nil {
			return repeatedBatch(ctx, tx, link, current, batch, contentHash, stored, request.Now)
		}
		lastSequence, err = lastSequenceOf(ctx, tx, current.ID, batch.Stream)
		if err != nil {
			return nil, nil, err
		}
	}
	switch {
	case batch.Sequence > lastSequence+1:
		rejection := apierr.New(cloudcontract.CodeSequenceGap).
			With("stream", batch.Stream).
			With("expected_sequence", lastSequence+1)
		return nil, rejection, nil
	case batch.Sequence <= lastSequence:
		rejection, err := sequenceConflict(ctx, tx, link, current, batch, lastSequence, request.Now)
		return nil, rejection, err
	}

	// 5. El lote se acepta. Si su época es nueva, pasa a ser la vigente.
	if current == nil {
		current, err = startEpoch(ctx, tx, link, batch.DataEpoch, request.Now)
		if err != nil {
			return nil, nil, err
		}
	}
	result, err := applyBatch(ctx, tx, link, current, batch, contentHash, request)
	if err != nil {
		return nil, nil, err
	}
	return result, nil, nil
}

// cloudInactive arma el rechazo «cloud_inactive» con el motivo y las fechas de la licencia.
func cloudInactive(cloud wire.Cloud) *apierr.Error {
	return apierr.New(cloudcontract.CodeCloudInactive).
		With("reason", cloud.Reason).
		With("license_id", cloud.LicenseID).
		With("license_revision", cloud.LicenseRevision).
		With("until", cloud.Until).
		With("grace_ends_at", cloud.GraceEndsAt)
}

// findEpoch busca una época de la vinculación por su texto. Devuelve nil si no se ha visto.
func findEpoch(ctx context.Context, tx pgx.Tx, linkID string, dataEpoch string) (*epoch, error) {
	found := &epoch{DataEpoch: dataEpoch}
	err := tx.QueryRow(ctx,
		"SELECT id::text, ordinal, history_complete FROM ingest.epochs WHERE link_id = $1 AND data_epoch = $2",
		linkID, dataEpoch).Scan(&found.ID, &found.Ordinal, &found.HistoryComplete)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo consultar la época: %w", err)
	}
	return found, nil
}

// epochSuperseded rechaza un lote de una época anterior a la vigente y deja la alerta: hay
// dos bases enviando a la vez (por ejemplo, una copia del equipo).
func epochSuperseded(ctx context.Context, tx pgx.Tx, link *state.Link, batch *cloudcontract.Batch, now time.Time) (*apierr.Error, error) {
	var currentEpoch string
	err := tx.QueryRow(ctx, "SELECT data_epoch FROM ingest.epochs WHERE id = $1", link.CurrentEpochID).Scan(&currentEpoch)
	if err != nil {
		return nil, fmt.Errorf("no se pudo consultar la época vigente: %w", err)
	}
	err = alerts.Raise(ctx, tx, alerts.Alert{
		AccountID: link.AccountID,
		BranchID:  link.BranchID,
		LinkID:    link.ID,
		Type:      alerts.TypeEpochSuperseded,
		DedupeKey: fmt.Sprintf("%s:%s:%s:%s", alerts.TypeEpochSuperseded, link.ID, batch.DataEpoch, alerts.Day(now)),
		Detail: map[string]any{
			"data_epoch":    batch.DataEpoch,
			"current_epoch": currentEpoch,
			"stream":        batch.Stream,
			"sequence":      batch.Sequence,
			"batch_id":      batch.BatchID,
		},
	}, now)
	if err != nil {
		return nil, err
	}
	return apierr.New(cloudcontract.CodeEpochSuperseded).With("current_epoch", currentEpoch), nil
}

// storedBatch es un lote ya guardado.
type storedBatch struct {
	Stream        string
	Sequence      int64
	ContentSHA256 string
	Applied       int64
	Unchanged     int64
	Quarantined   int64
	Checkpoints   []wire.CheckpointResult
}

// findBatch busca en la época un lote por su batch_id. Devuelve nil si no existe.
func findBatch(ctx context.Context, tx pgx.Tx, epochID string, batchID string) (*storedBatch, error) {
	stored := &storedBatch{}
	var rawCheckpoints []byte
	const query = `
		SELECT stream, sequence, content_sha256, records_applied, records_unchanged, records_quarantined, checkpoints
		FROM ingest.batches
		WHERE epoch_id = $1 AND batch_id = $2`
	err := tx.QueryRow(ctx, query, epochID, batchID).Scan(
		&stored.Stream, &stored.Sequence, &stored.ContentSHA256,
		&stored.Applied, &stored.Unchanged, &stored.Quarantined, &rawCheckpoints)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo consultar el lote: %w", err)
	}
	if err := json.Unmarshal(rawCheckpoints, &stored.Checkpoints); err != nil {
		return nil, fmt.Errorf("los cortes guardados del lote no se pudieron leer: %w", err)
	}
	if stored.Checkpoints == nil {
		stored.Checkpoints = []wire.CheckpointResult{}
	}
	return stored, nil
}

// repeatedBatch resuelve un lote cuyo batch_id ya existe en la época:
//
//   - mismo flujo, misma secuencia y mismo contenido: es una repetición. No se aplica otra
//     vez y se responde lo mismo que la primera vez, con duplicate: true;
//   - mismo flujo y misma secuencia con otro contenido: «sequence_conflict»;
//   - otra secuencia u otro flujo: «batch_id_conflict».
func repeatedBatch(ctx context.Context, tx pgx.Tx, link *state.Link, current *epoch, batch *cloudcontract.Batch,
	contentHash string, stored *storedBatch, now time.Time) (*Result, *apierr.Error, error) {
	if stored.Stream == batch.Stream && stored.Sequence == batch.Sequence {
		if stored.ContentSHA256 == contentHash {
			return &Result{
				Stream:    stored.Stream,
				Sequence:  stored.Sequence,
				Duplicate: true,
				Records: wire.RecordCounts{
					Applied:     stored.Applied,
					Unchanged:   stored.Unchanged,
					Quarantined: stored.Quarantined,
					// No se guarda con el lote: sale del contenido, que es el mismo.
					ExcludedColumnsDropped: countExcludedColumns(batch).Total,
				},
				Checkpoints: stored.Checkpoints,
			}, nil, nil
		}
		lastSequence, err := lastSequenceOf(ctx, tx, current.ID, batch.Stream)
		if err != nil {
			return nil, nil, err
		}
		rejection, err := sequenceConflict(ctx, tx, link, current, batch, lastSequence, now)
		return nil, rejection, err
	}

	err := alerts.Raise(ctx, tx, alerts.Alert{
		AccountID: link.AccountID,
		BranchID:  link.BranchID,
		LinkID:    link.ID,
		Type:      alerts.TypeBatchIDConflict,
		DedupeKey: fmt.Sprintf("%s:%s:%s:%s", alerts.TypeBatchIDConflict, link.ID, batch.BatchID, alerts.Day(now)),
		Detail: map[string]any{
			"batch_id":        batch.BatchID,
			"data_epoch":      batch.DataEpoch,
			"stream":          batch.Stream,
			"sequence":        batch.Sequence,
			"stored_stream":   stored.Stream,
			"stored_sequence": stored.Sequence,
		},
	}, now)
	if err != nil {
		return nil, nil, err
	}
	rejection := apierr.New(cloudcontract.CodeBatchIDConflict).
		With("batch_id", batch.BatchID).
		With("stream", stored.Stream).
		With("sequence", stored.Sequence)
	return nil, rejection, nil
}

// lastSequenceOf devuelve la última secuencia aceptada de un flujo en una época, o cero.
func lastSequenceOf(ctx context.Context, tx pgx.Tx, epochID string, stream string) (int64, error) {
	var last int64
	err := tx.QueryRow(ctx,
		"SELECT last_sequence FROM ingest.streams WHERE epoch_id = $1 AND stream = $2", epochID, stream).Scan(&last)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("no se pudo consultar la secuencia: %w", err)
	}
	return last, nil
}

// sequenceConflict rechaza una secuencia ya recibida que llega con otro batch_id o con otro
// contenido, y deja la alerta: indica una copia del equipo o una máquina virtual restaurada.
func sequenceConflict(ctx context.Context, tx pgx.Tx, link *state.Link, current *epoch, batch *cloudcontract.Batch,
	lastSequence int64, now time.Time) (*apierr.Error, error) {
	err := alerts.Raise(ctx, tx, alerts.Alert{
		AccountID: link.AccountID,
		BranchID:  link.BranchID,
		LinkID:    link.ID,
		Type:      alerts.TypeSequenceConflict,
		DedupeKey: fmt.Sprintf("%s:%s:%s:%s:%d:%s", alerts.TypeSequenceConflict, link.ID, current.ID,
			batch.Stream, batch.Sequence, alerts.Day(now)),
		Detail: map[string]any{
			"data_epoch":    batch.DataEpoch,
			"stream":        batch.Stream,
			"sequence":      batch.Sequence,
			"last_sequence": lastSequence,
			"batch_id":      batch.BatchID,
		},
	}, now)
	if err != nil {
		return nil, err
	}
	rejection := apierr.New(cloudcontract.CodeSequenceConflict).
		With("stream", batch.Stream).
		With("sequence", batch.Sequence).
		With("last_sequence", lastSequence)
	return rejection, nil
}

// startEpoch crea una época nueva y la deja como vigente de la vinculación. Si la vinculación
// ya tenía otra época, se restauró un respaldo en el restaurante: se deja la alerta.
func startEpoch(ctx context.Context, tx pgx.Tx, link *state.Link, dataEpoch string, now time.Time) (*epoch, error) {
	created := &epoch{ID: ids.New(), DataEpoch: dataEpoch}
	var previous *string
	const count = `
		SELECT count(*) + 1,
		       (SELECT data_epoch FROM ingest.epochs WHERE id = $2)
		FROM ingest.epochs
		WHERE link_id = $1`
	if err := tx.QueryRow(ctx, count, link.ID, link.CurrentEpochID).Scan(&created.Ordinal, &previous); err != nil {
		return nil, fmt.Errorf("no se pudieron contar las épocas: %w", err)
	}
	const insert = `
		INSERT INTO ingest.epochs (id, account_id, branch_id, link_id, data_epoch, ordinal, first_seen_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`
	if _, err := tx.Exec(ctx, insert, created.ID, link.AccountID, link.BranchID, link.ID, dataEpoch, created.Ordinal, now); err != nil {
		return nil, fmt.Errorf("no se pudo guardar la época: %w", err)
	}
	if _, err := tx.Exec(ctx, "UPDATE core.links SET current_epoch_id = $1 WHERE id = $2", created.ID, link.ID); err != nil {
		return nil, fmt.Errorf("no se pudo fijar la época vigente: %w", err)
	}
	link.CurrentEpochID = &created.ID

	if created.Ordinal > 1 {
		err := alerts.Raise(ctx, tx, alerts.Alert{
			AccountID: link.AccountID,
			BranchID:  link.BranchID,
			LinkID:    link.ID,
			Type:      alerts.TypeDataRestored,
			DedupeKey: fmt.Sprintf("%s:%s:%s", alerts.TypeDataRestored, link.ID, created.ID),
			Detail: map[string]any{
				"data_epoch":     dataEpoch,
				"previous_epoch": previous,
			},
		}, now)
		if err != nil {
			return nil, err
		}
	}
	return created, nil
}

// applyBatch guarda un lote aceptado: sus registros, su cuarentena, sus cortes de control, el
// avance de la carga inicial, la secuencia y el lote original.
func applyBatch(ctx context.Context, tx pgx.Tx, link *state.Link, current *epoch, batch *cloudcontract.Batch,
	contentHash string, request Request) (*Result, error) {
	now := request.Now
	scope := records.Scope{
		AccountID:   link.AccountID,
		BranchID:    link.BranchID,
		LinkID:      link.ID,
		EpochID:     current.ID,
		BatchID:     batch.BatchID,
		InitialLoad: batch.Stream == cloudcontract.StreamHistory,
		Now:         now,
	}
	checkpointScope := checkpoints.Scope{
		AccountID:       link.AccountID,
		BranchID:        link.BranchID,
		LinkID:          link.ID,
		EpochID:         current.ID,
		BatchID:         batch.BatchID,
		Stream:          batch.Stream,
		HistoryComplete: current.HistoryComplete,
		Now:             now,
	}

	// Los registros se guardan por tramos: cada corte de control cierra un tramo, para
	// compararse con lo guardado exactamente hasta su lugar en el lote.
	var totals records.Result
	var rejected []records.Rejected
	var accepted []records.Row
	// sensitive: algún registro del lote trae una columna prohibida (una contraseña, un PIN,
	// una llave). El cuerpo original de un lote así no se guarda.
	sensitive := false
	// dropped: las columnas excluidas por el contrato que trajeron los registros del lote. Se
	// descartan sin guardarse, y el cuerpo original de un lote así tampoco se guarda.
	dropped := excludedColumns{}
	outcomes := []wire.CheckpointResult{}
	segment := make([]records.Row, 0, len(batch.Records))
	var timezone *string
	// legacyBatches: el lote trae algún renglón de legacy_import_batches (también borrado).
	legacyBatches := false

	flush := func() error {
		partial, err := records.Apply(ctx, tx, scope, segment)
		if err != nil {
			return err
		}
		totals.Add(partial)
		segment = segment[:0]
		return nil
	}

	for index := range batch.Records {
		row, bad := records.Check(&batch.Records[index])
		if bad != nil {
			sensitive = sensitive || bad.Forbidden
			dropped.add(bad.Type, bad.Excluded)
			rejected = append(rejected, *bad)
			continue
		}
		dropped.add(row.Type, row.Excluded)
		// De un registro borrado no se revisa ni se guarda el contenido; pero si lo trae,
		// viaja en el cuerpo del lote.
		if row.Deleted && records.HasForbiddenColumn(batch.Records[index].Data) {
			sensitive = true
		}
		segment = append(segment, *row)
		accepted = append(accepted, *row)

		if row.Type == typeEstablishment && !row.Deleted {
			timezone = timezoneOf(row.Data)
		}
		if row.Type == typeLegacyImportBatches {
			legacyBatches = true
		}
		if row.Type == checkpoints.RecordType && !row.Deleted {
			if err := flush(); err != nil {
				return nil, err
			}
			outcome, err := checkpoints.Compare(ctx, tx, checkpointScope, row.ID, row.Data)
			if err != nil {
				return nil, err
			}
			outcomes = append(outcomes, wire.CheckpointResult{ID: outcome.ID, Result: outcome.Result})
			if outcome.Result == checkpoints.ResultMismatch && !outcome.AlreadyCompared {
				if err := raiseControlMismatch(ctx, tx, link, current, batch, outcome, now); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}

	// Cuarentena: primero se guardan los rechazados de este lote y después se resuelven las
	// cuarentenas abiertas de los registros que sí llegaron bien.
	if err := records.Quarantine(ctx, tx, scope, rejected); err != nil {
		return nil, err
	}
	if len(rejected) > 0 {
		if err := raiseQuarantined(ctx, tx, link, current, batch, rejected, now); err != nil {
			return nil, err
		}
	}
	open, err := records.OpenQuarantine(ctx, tx, link.BranchID)
	if err != nil {
		return nil, err
	}
	if open > 0 {
		if _, err := records.ResolveQuarantine(ctx, tx, scope, accepted); err != nil {
			return nil, err
		}
	}

	if dropped.Total > 0 {
		if err := raiseExcludedColumns(ctx, tx, link, current, batch, dropped, now); err != nil {
			return nil, err
		}
	}

	if totals.ChangedSameVersion > 0 {
		err := alerts.Raise(ctx, tx, alerts.Alert{
			AccountID: link.AccountID,
			BranchID:  link.BranchID,
			LinkID:    link.ID,
			Type:      alerts.TypeRecordChangedSameVersion,
			DedupeKey: fmt.Sprintf("%s:%s:%s", alerts.TypeRecordChangedSameVersion, current.ID, batch.BatchID),
			Detail: map[string]any{
				"batch_id": batch.BatchID,
				"stream":   batch.Stream,
				"sequence": batch.Sequence,
				"count":    totals.ChangedSameVersion,
				"sample":   totals.ChangedSample,
			},
		}, now)
		if err != nil {
			return nil, err
		}
	}

	// El historial del sistema anterior: si el lote trajo renglones de legacy_import_batches,
	// el estado de esos lotes se pone al día con lo que quedó guardado.
	if legacyBatches {
		if err := syncLegacyBatches(ctx, tx, link, current, false, now); err != nil {
			return nil, err
		}
	}

	// El avance de la carga inicial, y lo que pasa al completarse.
	if batch.Stream == cloudcontract.StreamHistory {
		if err := historyProgress(ctx, tx, link, current, batch, now); err != nil {
			return nil, err
		}
	}

	// La secuencia del flujo.
	const upsertStream = `
		INSERT INTO ingest.streams (epoch_id, stream, account_id, last_sequence, last_batch_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (epoch_id, stream) DO UPDATE
			SET last_sequence = excluded.last_sequence,
			    last_batch_at = excluded.last_batch_at`
	if _, err := tx.Exec(ctx, upsertStream, current.ID, batch.Stream, link.AccountID, batch.Sequence, now); err != nil {
		return nil, fmt.Errorf("no se pudo avanzar la secuencia: %w", err)
	}

	// El lote original.
	result := &Result{
		Stream:   batch.Stream,
		Sequence: batch.Sequence,
		Records: wire.RecordCounts{
			Applied:                totals.Applied,
			Unchanged:              totals.Unchanged,
			Quarantined:            int64(len(rejected)),
			ExcludedColumnsDropped: dropped.Total,
		},
		Checkpoints: outcomes,
	}
	checkpointsJSON, err := json.Marshal(outcomes)
	if err != nil {
		return nil, fmt.Errorf("no se pudieron escribir los cortes del lote: %w", err)
	}
	// El cuerpo original se guarda para diagnosticar, salvo que algún registro traiga una
	// columna prohibida o una que el contrato excluye de su tipo: entonces queda solo el
	// renglón del lote, como si ya se hubiera depurado. Así una contraseña, un PIN o una
	// columna que no debía viajar, enviados por error, no quedan guardados.
	raw := request.Raw
	var rawPurgedAt *time.Time
	if sensitive || dropped.Total > 0 {
		raw = nil
		rawPurgedAt = &now
	}
	const insertBatch = `
		INSERT INTO ingest.batches
			(id, account_id, branch_id, link_id, epoch_id, stream, sequence, batch_id, content_sha256,
			 created_at_pos, received_at, app_version, pos_schema_version,
			 records_total, records_applied, records_unchanged, records_quarantined, checkpoints,
			 raw, raw_purged_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18::jsonb,
		        $19, $20)`
	_, err = tx.Exec(ctx, insertBatch,
		ids.New(), link.AccountID, link.BranchID, link.ID, current.ID, batch.Stream, batch.Sequence, batch.BatchID,
		contentHash, batch.CreatedAt, now, batch.AppVersion, batch.POSSchemaVersion,
		len(batch.Records), result.Records.Applied, result.Records.Unchanged, result.Records.Quarantined,
		string(checkpointsJSON), raw, rawPurgedAt)
	if err != nil {
		return nil, fmt.Errorf("no se pudo guardar el lote: %w", err)
	}

	// Lo que el punto de venta informa de sí mismo: versión, esquema y zona horaria.
	if err := noteVersions(ctx, tx, link, batch, timezone, now); err != nil {
		return nil, err
	}
	return result, nil
}

// timezoneOf lee la zona horaria de un registro «establishment». Devuelve nil si no la trae o
// si no es una zona que el sistema conozca.
func timezoneOf(data []byte) *string {
	var fields struct {
		Timezone string `json:"timezone"`
	}
	if err := json.Unmarshal(data, &fields); err != nil || fields.Timezone == "" {
		return nil
	}
	if _, err := time.LoadLocation(fields.Timezone); err != nil {
		return nil
	}
	return &fields.Timezone
}

// noteVersions guarda en la vinculación y en la sucursal la versión de AD-EL POS, su número de
// esquema y, si el lote trajo un «establishment», la zona horaria. Solo escribe si algo cambió.
func noteVersions(ctx context.Context, tx pgx.Tx, link *state.Link, batch *cloudcontract.Batch, timezone *string, now time.Time) error {
	const updateLink = `
		UPDATE core.links
		SET app_version = $2, pos_schema_version = $3
		WHERE id = $1
		  AND (app_version IS DISTINCT FROM $2 OR pos_schema_version IS DISTINCT FROM $3)`
	if _, err := tx.Exec(ctx, updateLink, link.ID, batch.AppVersion, int32(batch.POSSchemaVersion)); err != nil {
		return fmt.Errorf("no se pudo anotar la versión en la vinculación: %w", err)
	}
	const updateBranch = `
		UPDATE core.branches
		SET app_version = $2,
		    pos_schema_version = $3,
		    timezone = coalesce($4, timezone),
		    updated_at = $5
		WHERE id = $1
		  AND (app_version IS DISTINCT FROM $2
		       OR pos_schema_version IS DISTINCT FROM $3
		       OR ($4::text IS NOT NULL AND timezone IS DISTINCT FROM $4))`
	if _, err := tx.Exec(ctx, updateBranch, link.BranchID, batch.AppVersion, int32(batch.POSSchemaVersion), timezone, now); err != nil {
		return fmt.Errorf("no se pudo anotar la versión en la sucursal: %w", err)
	}
	return nil
}

// raiseControlMismatch deja la alerta de un corte de control que no cuadra, con el detalle
// por tabla.
func raiseControlMismatch(ctx context.Context, tx pgx.Tx, link *state.Link, current *epoch, batch *cloudcontract.Batch,
	outcome *checkpoints.Outcome, now time.Time) error {
	return alerts.Raise(ctx, tx, alerts.Alert{
		AccountID: link.AccountID,
		BranchID:  link.BranchID,
		LinkID:    link.ID,
		Type:      alerts.TypeControlMismatch,
		DedupeKey: fmt.Sprintf("%s:%s:%s", alerts.TypeControlMismatch, current.ID, outcome.ID),
		Detail: map[string]any{
			"checkpoint_id": outcome.ID,
			"batch_id":      batch.BatchID,
			"stream":        batch.Stream,
			"sequence":      batch.Sequence,
			"tables":        outcome.Tables,
		},
	}, now)
}

// excludedColumns lleva la cuenta de las columnas excluidas por el contrato que trajeron los
// registros de un lote (contrato, sección 8.6).
type excludedColumns struct {
	// Total son las columnas descartadas: un registro con dos columnas excluidas suma dos.
	Total int64
	// Records son los registros que traían alguna.
	Records int64
	// ByType dice, por tipo y por columna, cuántos registros la traían.
	ByType map[string]map[string]int64
}

// add anota las columnas excluidas que traía un registro. Sin columnas no hace nada.
func (dropped *excludedColumns) add(recordType string, columns []string) {
	if len(columns) == 0 {
		return
	}
	dropped.Total += int64(len(columns))
	dropped.Records++
	if dropped.ByType == nil {
		dropped.ByType = map[string]map[string]int64{}
	}
	byColumn := dropped.ByType[recordType]
	if byColumn == nil {
		byColumn = map[string]int64{}
		dropped.ByType[recordType] = byColumn
	}
	for _, column := range columns {
		byColumn[column]++
	}
}

// countExcludedColumns cuenta las columnas excluidas de todos los registros de un lote, sin
// aplicar nada. Da la misma cuenta que applyBatch: las dos salen de records.ExcludedColumns.
// Sirve para responder a un lote repetido lo mismo que la primera vez.
func countExcludedColumns(batch *cloudcontract.Batch) excludedColumns {
	dropped := excludedColumns{}
	for index := range batch.Records {
		record := &batch.Records[index]
		dropped.add(record.Type, records.ExcludedColumns(record))
	}
	return dropped
}

// raiseExcludedColumns deja una sola alerta por lote con columnas excluidas: cuántas se
// descartaron, en cuántos registros, y de qué tipos y columnas. No incluye el contenido de
// ninguna. Con AD-EL POS no debería aparecer nunca: su envío arma cada registro solo con las
// columnas del contrato.
func raiseExcludedColumns(ctx context.Context, tx pgx.Tx, link *state.Link, current *epoch, batch *cloudcontract.Batch,
	dropped excludedColumns, now time.Time) error {
	return alerts.Raise(ctx, tx, alerts.Alert{
		AccountID: link.AccountID,
		BranchID:  link.BranchID,
		LinkID:    link.ID,
		Type:      alerts.TypeExcludedColumnsDropped,
		DedupeKey: fmt.Sprintf("%s:%s:%s", alerts.TypeExcludedColumnsDropped, current.ID, batch.BatchID),
		Detail: map[string]any{
			"batch_id": batch.BatchID,
			"stream":   batch.Stream,
			"sequence": batch.Sequence,
			"count":    dropped.Total,
			"records":  dropped.Records,
			"columns":  dropped.ByType,
		},
	}, now)
}

// raiseQuarantined deja una sola alerta por lote con registros en cuarentena: cuántos, por
// qué problema y una muestra. No incluye el contenido de ningún registro.
func raiseQuarantined(ctx context.Context, tx pgx.Tx, link *state.Link, current *epoch, batch *cloudcontract.Batch,
	rejected []records.Rejected, now time.Time) error {
	byProblem := map[string]int{}
	sample := []map[string]any{}
	for _, item := range rejected {
		byProblem[item.Problem]++
		if len(sample) < 10 {
			sample = append(sample, map[string]any{
				"type":    item.Type,
				"id":      item.ID,
				"problem": item.Problem,
				"column":  item.Column,
			})
		}
	}
	return alerts.Raise(ctx, tx, alerts.Alert{
		AccountID: link.AccountID,
		BranchID:  link.BranchID,
		LinkID:    link.ID,
		Type:      alerts.TypeRecordQuarantined,
		DedupeKey: fmt.Sprintf("%s:%s:%s", alerts.TypeRecordQuarantined, current.ID, batch.BatchID),
		Detail: map[string]any{
			"batch_id":   batch.BatchID,
			"stream":     batch.Stream,
			"sequence":   batch.Sequence,
			"count":      len(rejected),
			"by_problem": byProblem,
			"sample":     sample,
		},
	}, now)
}
