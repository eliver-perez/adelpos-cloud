// Package records guarda los registros de un lote en facts.records y manda a cuarentena los
// que no cumplen su esquema.
//
// Reglas (contrato, sección «Lotes»), por sucursal, tipo e identificador:
//
//   - un registro que la nube no tenía se guarda;
//   - dentro de una misma época, una versión mayor reemplaza a la guardada, una igual no
//     cambia nada y una menor se ignora;
//   - una versión igual con otro contenido deja una alerta, salvo en la carga inicial de un
//     tipo que cambia (ver alertsOnConflict);
//   - el primer envío de un registro en una época nueva (después de restaurar un respaldo)
//     reemplaza al guardado si su contenido es distinto, sin comparar versiones: las
//     versiones solo se pueden comparar dentro de una época;
//   - un registro borrado se marca y conserva el último contenido conocido;
//   - las columnas que el contrato excluye de un tipo se descartan sin guardarse: el
//     registro se guarda y se compara sin ellas (contrato, sección 8.6).
package records

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/ids"
)

// maxStoredRaw es el tamaño máximo del contenido original que se guarda de un registro en
// cuarentena. Uno más grande se anota sin su contenido.
const maxStoredRaw = 64 << 10

// ResolutionLaterRecord es cómo queda resuelta una cuarentena cuando después llega una
// versión válida del mismo registro.
const ResolutionLaterRecord = "resolved_by_later_record"

// Scope dice a dónde van los registros: la sucursal, la época y el lote que los trae.
type Scope struct {
	AccountID string
	BranchID  string
	LinkID    string
	// EpochID es la época vigente de la vinculación (ingest.epochs).
	EpochID string
	// BatchID es el batch_id que el punto de venta le dio al lote.
	BatchID string
	// InitialLoad dice si el lote llegó por el flujo «history»: es parte de la carga inicial.
	InitialLoad bool
	// Now es la hora de la nube al recibir el lote.
	Now time.Time
}

// Row es un registro válido, listo para guardarse.
type Row struct {
	Type    string
	ID      string
	Version int64
	Deleted bool
	// Data es el contenido en su forma canónica. Es nil en un registro borrado.
	Data []byte
	// ContentSHA256 es el SHA-256 de Data: con él se sabe si dos envíos traen lo mismo.
	ContentSHA256 string
	// KnownType es falso si el contrato no conoce el tipo: se guarda sin validar.
	KnownType bool
	// AppendOnly dice si el tipo es de los que solo se agregan. Es falso en los tipos que
	// cambian y en los que el contrato no conoce.
	AppendOnly bool
	// Excluded son las columnas que el contrato excluye del tipo y que el registro traía de
	// todos modos, en orden alfabético. No están en Data ni cuentan en ContentSHA256: se
	// descartan sin guardarse. En un registro borrado son las de su contenido, que no se
	// guarda pero viaja en el cuerpo del lote.
	Excluded []string
}

// Rejected es un registro que va a cuarentena.
type Rejected struct {
	Type    string
	ID      string
	Version int64
	// Problem es el código del problema (cloudcontract.Problem…), Column la columna y Message
	// la explicación en español.
	Problem string
	Column  string
	Message string
	// Raw es el contenido original, o nil si no se debe o no se puede guardar.
	Raw []byte
	// Forbidden dice si el registro trae alguna columna prohibida (contraseñas, PIN, llaves,
	// secretos), sea cual sea el motivo del rechazo. Con un solo registro así, tampoco se
	// guarda el cuerpo original del lote.
	Forbidden bool
	// Excluded son las columnas que el contrato excluye del tipo y que el registro traía, en
	// orden alfabético, sea cual sea el motivo del rechazo. Con alguna, Raw es nil y tampoco
	// se guarda el cuerpo original del lote. Va vacío si el registro trae una columna
	// prohibida: esa regla va primero.
	Excluded []string
}

// Result cuenta lo que pasó con los registros de una llamada a Apply.
type Result struct {
	// Applied son los registros nuevos o que reemplazaron al guardado.
	Applied int64
	// Unchanged son los que la nube ya tenía igual o con una versión mayor.
	Unchanged int64
	// ChangedSameVersion son los que llegaron con la misma versión y otro contenido, y que
	// merecen un aviso (ver alertsOnConflict): se conserva el guardado y se avisa.
	ChangedSameVersion int64
	// ChangedSample son hasta diez de esos registros, como «tipo:id», para el aviso.
	ChangedSample []string
}

// Add suma otro resultado a este.
func (result *Result) Add(other Result) {
	result.Applied += other.Applied
	result.Unchanged += other.Unchanged
	result.ChangedSameVersion += other.ChangedSameVersion
	for _, sample := range other.ChangedSample {
		if len(result.ChangedSample) < 10 {
			result.ChangedSample = append(result.ChangedSample, sample)
		}
	}
}

// Check revisa un registro del lote con las reglas del contrato. Devuelve el registro listo
// para guardarse o, si no cumple, el registro para cuarentena.
func Check(record *cloudcontract.Record) (*Row, *Rejected) {
	checked := cloudcontract.CheckRecord(record)
	if checked.Problem != nil {
		raw, forbidden, excluded := safeRaw(checked.Type, record.Data)
		return nil, &Rejected{
			Type:      record.Type,
			ID:        record.ID,
			Version:   record.Version,
			Problem:   checked.Problem.Code,
			Column:    checked.Problem.Column,
			Message:   checked.Problem.Message,
			Raw:       raw,
			Forbidden: forbidden,
			Excluded:  excluded,
		}
	}
	row := &Row{
		Type:       record.Type,
		ID:         record.ID,
		Version:    record.Version,
		Deleted:    record.Deleted,
		KnownType:  checked.Type != nil,
		AppendOnly: checked.Type != nil && !checked.Type.Mutable,
	}
	if record.Deleted {
		// De un registro borrado no se revisa ni se guarda el contenido; pero si lo trae,
		// viaja en el cuerpo del lote.
		row.Excluded = ExcludedColumns(record)
	} else {
		row.Data = checked.Canonical
		row.ContentSHA256 = cloudcontract.SHA256Hex(checked.Canonical)
		// La revisión del contrato ya las quitó del contenido canónico.
		row.Excluded = checked.Dropped
	}
	return row, nil
}

// safeRaw decide si el contenido original de un registro rechazado se puede guardar en la
// cuarentena, y dice si trae alguna columna prohibida y qué columnas excluidas de su tipo
// trae. No se guarda si trae una columna prohibida (contraseñas, PIN, llaves, secretos) o
// una excluida, sea cual sea el motivo del rechazo, ni si es demasiado grande, ni si no es
// un objeto JSON. recordType es el tipo del registro, o nil si el contrato no lo conoce.
func safeRaw(recordType *cloudcontract.RecordType, data json.RawMessage) (kept []byte, forbidden bool, excluded []string) {
	readable, forbidden, excluded := inspect(recordType, data)
	if !readable || forbidden || len(excluded) > 0 || len(data) > maxStoredRaw {
		return nil, forbidden, excluded
	}
	return data, false, nil
}

// HasForbiddenColumn dice si el contenido de un registro, tal como llegó, trae en su primer
// nivel alguna columna prohibida. Es para los registros cuyo contenido no se revisa (los
// borrados): aunque la nube no lo guarde en sus tablas, viaja en el cuerpo del lote.
func HasForbiddenColumn(data json.RawMessage) bool {
	_, forbidden, _ := inspect(nil, data)
	return forbidden
}

// ExcludedColumns devuelve, en orden alfabético, las columnas que el contrato excluye del
// tipo de un registro y que su contenido, tal como llegó, trae en su primer nivel. Es la
// misma cuenta que hace Check con cada registro (Row.Excluded y Rejected.Excluded), sin
// revisar nada más: sirve para los registros cuyo contenido no se revisa (los borrados) y
// para contar otra vez las de un lote repetido. Devuelve nil si no trae ninguna, si el
// contrato no conoce el tipo o si trae una columna prohibida.
func ExcludedColumns(record *cloudcontract.Record) []string {
	recordType := cloudcontract.LookupRecordType(record.Type)
	if recordType == nil || len(recordType.Excluded) == 0 {
		return nil
	}
	_, _, excluded := inspect(recordType, record.Data)
	return excluded
}

// inspect revisa el contenido de un registro tal como llegó. Dice si se pudo leer como un
// objeto JSON, si trae en su primer nivel alguna columna prohibida y, si no, qué columnas
// excluidas de su tipo trae. Un contenido que no es un objeto no tiene columnas. La regla
// de las prohibidas va primero: con una, no se buscan las excluidas. recordType es el tipo
// del registro, o nil si el contrato no lo conoce: entonces no hay columnas excluidas.
func inspect(recordType *cloudcontract.RecordType, data json.RawMessage) (readable bool, forbidden bool, excluded []string) {
	if len(data) == 0 {
		return false, false, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return false, false, nil
	}
	for name := range fields {
		if cloudcontract.ForbiddenColumn(name) {
			return true, true, nil
		}
	}
	if recordType != nil {
		excluded = recordType.ExcludedIn(fields)
	}
	return true, false, excluded
}

// alertsOnConflict dice si un registro que llega con la misma versión que el guardado y otro
// contenido debe dejar la alerta «record_changed_same_version».
//
// En la carga inicial solo la dejan los tipos que solo se agregan, cuyo contenido no cambia
// nunca. La carga inicial se lee por partes mientras el restaurante sigue operando: un renglón
// de un tipo que cambia puede leerse en dos partes, antes y después de un cambio, y llegar dos
// veces con la versión de la carga inicial y contenido distinto. No es un error ni se pierde
// nada: ese cambio llega también por «live», con una versión mayor (contrato, sección 8.2).
func alertsOnConflict(scope Scope, row Row) bool {
	return !scope.InitialLoad || row.AppendOnly
}

// dedupe deja un solo registro por tipo e identificador: el de la versión mayor y, si hay
// empate, el primero. Una sentencia de PostgreSQL no puede tocar dos veces el mismo renglón.
//
// Devuelve los registros que quedan, cuántos se descartaron y cuáles de los descartados
// tenían la misma versión que el que quedó pero otro contenido (solo los que merecen aviso).
func dedupe(scope Scope, rows []Row) (kept []Row, dropped int64, changed []string) {
	position := make(map[string]int, len(rows))
	for _, row := range rows {
		key := row.Type + "\x00" + row.ID
		index, seen := position[key]
		if !seen {
			position[key] = len(kept)
			kept = append(kept, row)
			continue
		}
		dropped++
		current := kept[index]
		switch {
		case row.Version > current.Version:
			kept[index] = row
		case row.Version == current.Version && !sameContent(row, current) && alertsOnConflict(scope, row):
			changed = append(changed, row.Type+":"+row.ID)
		}
	}
	return kept, dropped, changed
}

// sameContent dice si dos registros traen lo mismo: los dos borrados, o ninguno borrado y con
// el mismo contenido.
func sameContent(first Row, second Row) bool {
	if first.Deleted != second.Deleted {
		return false
	}
	return first.Deleted || first.ContentSHA256 == second.ContentSHA256
}

// applyStatement guarda un grupo de registros en una sola sentencia.
//
// «incoming» son los registros que llegan; «existing», lo que la nube tenía de ellos antes de
// esta sentencia; «written» inserta los nuevos y actualiza los que deben cambiar. Las tres
// partes ven la misma foto de la base, así que la cuenta final se hace contra el estado
// anterior.
//
// La condición del ON CONFLICT decide qué renglones se tocan:
//
//   - otra época: siempre. Aunque el contenido sea el mismo, hay que anotar que el registro
//     llegó en la época vigente y quitarle la marca «ya no está en el punto de venta»;
//   - misma época: solo si la versión es mayor.
//
// «same» es «el contenido que llega es el que ya estaba». Si es así y el registro no estaba
// marcado, se conservan el lote y la fecha anteriores: updated_at dice cuándo cambió el
// registro por última vez, no cuándo se reenvió.
//
// «alert» dice, por registro, si llegar con la misma versión y otro contenido merece aviso
// (ver alertsOnConflict). Solo cambia lo que se cuenta para el aviso, no lo que se guarda.
const applyStatement = `
WITH incoming AS (
	SELECT *
	FROM unnest($5::text[], $6::text[], $7::bigint[], $8::boolean[], $9::text[], $10::text[], $11::boolean[],
	            $13::boolean[])
	     AS t (type, record_id, version, deleted, data, content_sha256, known_type, alert)
),
existing AS (
	SELECT r.type, r.record_id, r.version, r.deleted, r.content_sha256, r.last_epoch_id
	FROM facts.records r
	JOIN incoming i ON i.type = r.type AND i.record_id = r.record_id
	WHERE r.branch_id = $2::uuid
),
written AS (
	INSERT INTO facts.records AS r
		(account_id, branch_id, type, record_id, version, deleted, data, content_sha256, known_type,
		 first_epoch_id, last_epoch_id, missing_in_pos, missing_since, batch_id, first_seen_at, updated_at)
	SELECT $1::uuid, $2::uuid, i.type, i.record_id, i.version, i.deleted,
	       coalesce(i.data, '{}')::jsonb, coalesce(i.content_sha256, ''), i.known_type,
	       $3::uuid, $3::uuid, false, NULL, $4::uuid, $12::timestamptz, $12::timestamptz
	FROM incoming i
	ON CONFLICT (branch_id, type, record_id) DO UPDATE SET
		version        = excluded.version,
		deleted        = excluded.deleted,
		data           = CASE WHEN excluded.deleted THEN r.data ELSE excluded.data END,
		content_sha256 = CASE WHEN excluded.deleted THEN r.content_sha256 ELSE excluded.content_sha256 END,
		known_type     = excluded.known_type,
		last_epoch_id  = excluded.last_epoch_id,
		missing_in_pos = false,
		missing_since  = NULL,
		batch_id       = CASE WHEN r.deleted = excluded.deleted
		                           AND (excluded.deleted OR r.content_sha256 = excluded.content_sha256)
		                           AND NOT r.missing_in_pos
		                      THEN r.batch_id ELSE excluded.batch_id END,
		updated_at     = CASE WHEN r.deleted = excluded.deleted
		                           AND (excluded.deleted OR r.content_sha256 = excluded.content_sha256)
		                           AND NOT r.missing_in_pos
		                      THEN r.updated_at ELSE excluded.updated_at END
	WHERE r.last_epoch_id <> excluded.last_epoch_id
	   OR excluded.version > r.version
	RETURNING 1
),
compared AS (
	SELECT i.type, i.record_id, i.version, i.alert,
	       e.record_id IS NOT NULL AS found,
	       e.last_epoch_id = $3::uuid AS same_epoch,
	       e.version AS stored_version,
	       (e.deleted = i.deleted AND (i.deleted OR e.content_sha256 = coalesce(i.content_sha256, ''))) AS same
	FROM incoming i
	LEFT JOIN existing e ON e.type = i.type AND e.record_id = i.record_id
)
SELECT
	count(*) FILTER (WHERE NOT c.found
	                    OR (NOT c.same_epoch AND NOT c.same)
	                    OR (c.same_epoch AND c.version > c.stored_version)),
	count(*) FILTER (WHERE c.found AND c.same_epoch AND c.version = c.stored_version AND NOT c.same AND c.alert),
	coalesce((array_agg(c.type || ':' || c.record_id)
	          FILTER (WHERE c.found AND c.same_epoch AND c.version = c.stored_version AND NOT c.same AND c.alert))[1:10], '{}'),
	(SELECT count(*) FROM written)
FROM compared c`

// Apply guarda un grupo de registros válidos y devuelve cuántos se aplicaron y cuántos no
// cambiaron nada.
func Apply(ctx context.Context, tx pgx.Tx, scope Scope, rows []Row) (Result, error) {
	var result Result
	if len(rows) == 0 {
		return result, nil
	}
	kept, dropped, changedInBatch := dedupe(scope, rows)

	types := make([]string, len(kept))
	recordIDs := make([]string, len(kept))
	versions := make([]int64, len(kept))
	deleted := make([]bool, len(kept))
	data := make([]*string, len(kept))
	hashes := make([]*string, len(kept))
	known := make([]bool, len(kept))
	alert := make([]bool, len(kept))
	for index := range kept {
		row := &kept[index]
		types[index] = row.Type
		recordIDs[index] = row.ID
		versions[index] = row.Version
		deleted[index] = row.Deleted
		known[index] = row.KnownType
		alert[index] = alertsOnConflict(scope, *row)
		if !row.Deleted {
			text := string(row.Data)
			data[index] = &text
			hashes[index] = &row.ContentSHA256
		}
	}

	var applied, changed, written int64
	var sample []string
	err := tx.QueryRow(ctx, applyStatement,
		scope.AccountID, scope.BranchID, scope.EpochID, scope.BatchID,
		types, recordIDs, versions, deleted, data, hashes, known, scope.Now, alert,
	).Scan(&applied, &changed, &sample, &written)
	if err != nil {
		return result, fmt.Errorf("no se pudieron guardar los registros: %w", err)
	}

	result.Applied = applied
	result.Unchanged = int64(len(kept)) - applied + dropped
	result.ChangedSameVersion = changed + int64(len(changedInBatch))
	result.ChangedSample = append(sample, changedInBatch...)
	if len(result.ChangedSample) > 10 {
		result.ChangedSample = result.ChangedSample[:10]
	}
	return result, nil
}

// Quarantine guarda en facts.quarantine los registros rechazados de un lote.
func Quarantine(ctx context.Context, tx pgx.Tx, scope Scope, rejected []Rejected) error {
	if len(rejected) == 0 {
		return nil
	}
	identifiers := make([]string, len(rejected))
	types := make([]string, len(rejected))
	recordIDs := make([]string, len(rejected))
	versions := make([]int64, len(rejected))
	problems := make([]string, len(rejected))
	columns := make([]*string, len(rejected))
	messages := make([]string, len(rejected))
	raws := make([]*string, len(rejected))
	for index := range rejected {
		item := &rejected[index]
		identifiers[index] = ids.New()
		types[index] = item.Type
		recordIDs[index] = item.ID
		versions[index] = item.Version
		problems[index] = item.Problem
		messages[index] = item.Message
		if item.Column != "" {
			columns[index] = &item.Column
		}
		if item.Raw != nil {
			text := string(item.Raw)
			raws[index] = &text
		}
	}
	const statement = `
		INSERT INTO facts.quarantine
			(id, account_id, branch_id, link_id, epoch_id, batch_id, type, record_id, version,
			 problem, column_name, message, raw, received_at)
		SELECT t.id::uuid, $1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, t.type, t.record_id, t.version,
		       t.problem, t.column_name, t.message, t.raw, $6::timestamptz
		FROM unnest($7::text[], $8::text[], $9::text[], $10::bigint[], $11::text[], $12::text[], $13::text[], $14::text[])
		     AS t (id, type, record_id, version, problem, column_name, message, raw)`
	_, err := tx.Exec(ctx, statement,
		scope.AccountID, scope.BranchID, scope.LinkID, scope.EpochID, scope.BatchID, scope.Now,
		identifiers, types, recordIDs, versions, problems, columns, messages, raws)
	if err != nil {
		return fmt.Errorf("no se pudo guardar la cuarentena: %w", err)
	}
	return nil
}

// ResolveQuarantine marca como resueltas las cuarentenas abiertas de los registros que acaban
// de llegar bien: el punto de venta ya mandó una versión válida. Devuelve cuántas resolvió.
func ResolveQuarantine(ctx context.Context, tx pgx.Tx, scope Scope, rows []Row) (int64, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	types := make([]string, len(rows))
	recordIDs := make([]string, len(rows))
	for index := range rows {
		types[index] = rows[index].Type
		recordIDs[index] = rows[index].ID
	}
	const statement = `
		UPDATE facts.quarantine q
		SET resolved_at = $2::timestamptz,
		    resolution = $3
		FROM unnest($4::text[], $5::text[]) AS t (type, record_id)
		WHERE q.branch_id = $1::uuid
		  AND q.resolved_at IS NULL
		  AND q.type = t.type
		  AND q.record_id = t.record_id`
	tag, err := tx.Exec(ctx, statement, scope.BranchID, scope.Now, ResolutionLaterRecord, types, recordIDs)
	if err != nil {
		return 0, fmt.Errorf("no se pudo resolver la cuarentena: %w", err)
	}
	return tag.RowsAffected(), nil
}

// OpenQuarantine cuenta los registros en cuarentena sin resolver de una sucursal.
func OpenQuarantine(ctx context.Context, tx pgx.Tx, branchID string) (int64, error) {
	var count int64
	err := tx.QueryRow(ctx,
		"SELECT count(*) FROM facts.quarantine WHERE branch_id = $1 AND resolved_at IS NULL", branchID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("no se pudo contar la cuarentena: %w", err)
	}
	return count, nil
}
