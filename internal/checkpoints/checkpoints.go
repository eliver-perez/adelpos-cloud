// Package checkpoints compara los cortes de control («ledger_checkpoint») con lo que la nube
// tiene guardado (contrato, sección «Totales de control»).
//
// Un corte dice, por tabla, cuántos renglones tiene el punto de venta y cuánto suman algunas
// columnas. La nube calcula lo mismo con sus registros y lo compara: si no coincide, algo se
// perdió o se duplicó en el camino.
package checkpoints

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/decimal"
	"github.com/eliver-perez/adelpos-cloud/internal/ids"
)

// RecordType es el tipo de registro de un corte de control.
const RecordType = "ledger_checkpoint"

// Resultados de un corte, o de una de sus tablas.
const (
	// ResultMatch: todo lo comparado coincide.
	ResultMatch = "match"
	// ResultMismatch: al menos una tabla no coincide.
	ResultMismatch = "mismatch"
	// ResultNotCompared: no se pudo comparar (todavía no termina la carga inicial, o el corte
	// habla de una tabla o una columna que la nube no conoce).
	ResultNotCompared = "not_compared"
)

// Motivos por los que una tabla no se compara.
const (
	// ReasonHistoryIncomplete: la carga inicial de la época todavía no está completa, así
	// que a la nube le faltan registros que el punto de venta sí tiene.
	ReasonHistoryIncomplete = "history_incomplete"
	// ReasonHistoryStream: el corte llegó en el flujo «history». Ahí solo se comparan las
	// tablas del historial anterior, que no cambian mientras se sube la carga inicial.
	ReasonHistoryStream = "history_stream"
	// ReasonUnknownTable: el contrato no conoce esa tabla.
	ReasonUnknownTable = "unknown_table"
	// ReasonUnknownColumn: la tabla no tiene esa columna, o no es un número.
	ReasonUnknownColumn = "unknown_column"
	// ReasonNoTables: el corte no trae ninguna tabla.
	ReasonNoTables = "no_tables"
)

// legacyPrefix es el prefijo de los tipos del historial del sistema anterior.
const legacyPrefix = "legacy_"

// legacyBatchesType es el tipo de los lotes de importación del historial anterior. Sus
// renglones dicen qué lotes existen en el punto de venta y cuáles siguen vigentes.
const legacyBatchesType = "legacy_import_batches"

// batchColumn es la columna que dice a qué lote de importación pertenece una fila legacy_*.
const batchColumn = "batch_id"

// Scope dice de qué sucursal y época es el corte.
type Scope struct {
	AccountID string
	BranchID  string
	LinkID    string
	EpochID   string
	BatchID   string
	// Stream es el flujo en que llegó el corte.
	Stream string
	// HistoryComplete dice si la carga inicial de la época ya estaba completa antes de este lote.
	HistoryComplete bool
	Now             time.Time
}

// Outcome es el resultado de un corte.
type Outcome struct {
	// ID es el identificador del corte (el «id» del registro).
	ID string
	// Result es ResultMatch, ResultMismatch o ResultNotCompared.
	Result string
	// Tables es el detalle por tabla, con lo que dijo el punto de venta y lo que tiene la nube.
	Tables []TableOutcome
	// AlreadyCompared es verdadero si este corte ya se había comparado en la época: no se
	// vuelve a comparar, porque los datos ya avanzaron.
	AlreadyCompared bool
}

// TableOutcome es el resultado de una tabla de un corte.
type TableOutcome struct {
	Table  string `json:"table"`
	Result string `json:"result"`
	// Reason explica por qué no se comparó. Vacío si se comparó.
	Reason string `json:"reason,omitempty"`
	// Column es la columna del problema, cuando el motivo es de una columna.
	Column string `json:"column,omitempty"`
	// BatchID es el lote del historial anterior al que se limitó la comparación, si el corte
	// lo indicó.
	BatchID string `json:"batch_id,omitempty"`
	// Rows, Sums y MaxSequence comparan lo del punto de venta con lo de la nube.
	Rows        *Pair           `json:"rows,omitempty"`
	Sums        map[string]Pair `json:"sums,omitempty"`
	MaxSequence *Pair           `json:"max_sequence,omitempty"`
}

// Pair es un valor según el punto de venta y según la nube.
type Pair struct {
	POS   string `json:"pos"`
	Cloud string `json:"cloud"`
}

// content es la forma de «data» en un registro ledger_checkpoint.
type content struct {
	TakenAt string       `json:"taken_at"`
	Tables  []tableEntry `json:"tables"`
}

// tableEntry es una tabla dentro de un corte.
type tableEntry struct {
	Table       string            `json:"table"`
	Rows        int64             `json:"rows"`
	Sums        map[string]string `json:"sums"`
	MaxSequence *int64            `json:"max_sequence"`
	BatchID     *string           `json:"batch_id"`
}

// Compare compara un corte de control y guarda el resultado en facts.checkpoints.
//
// canonical es el «data» del registro, ya validado por el contrato. El corte se compara en el
// lugar del lote donde viene: los registros que van antes ya están guardados y los que van
// después todavía no. Así refleja exactamente lo enviado hasta ese punto.
func Compare(ctx context.Context, tx pgx.Tx, scope Scope, checkpointID string, canonical []byte) (*Outcome, error) {
	outcome := &Outcome{ID: checkpointID}

	var stored string
	err := tx.QueryRow(ctx,
		"SELECT result FROM facts.checkpoints WHERE epoch_id = $1 AND checkpoint_id = $2",
		scope.EpochID, checkpointID).Scan(&stored)
	if err == nil {
		outcome.Result = stored
		outcome.AlreadyCompared = true
		return outcome, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("no se pudo consultar el corte de control: %w", err)
	}

	var parsed content
	if err := json.Unmarshal(canonical, &parsed); err != nil {
		return nil, fmt.Errorf("el corte de control %s no se pudo leer: %w", checkpointID, err)
	}
	// El contrato ya validó el instante al revisar el registro.
	takenAt, ok := cloudcontract.ParseInstant(parsed.TakenAt)
	if !ok {
		return nil, fmt.Errorf("el corte de control %s tiene una hora ilegible", checkpointID)
	}

	for index := range parsed.Tables {
		table, err := compareTable(ctx, tx, scope, &parsed.Tables[index])
		if err != nil {
			return nil, err
		}
		outcome.Tables = append(outcome.Tables, table)
	}
	outcome.Result = overall(outcome.Tables)

	detail := map[string]any{"tables": outcome.Tables}
	if len(outcome.Tables) == 0 {
		detail = map[string]any{"tables": []TableOutcome{}, "reason": ReasonNoTables}
	}
	const statement = `
		INSERT INTO facts.checkpoints
			(id, account_id, branch_id, link_id, epoch_id, checkpoint_id, batch_id, taken_at, result, detail, compared_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`
	_, err = tx.Exec(ctx, statement, ids.New(), scope.AccountID, scope.BranchID, scope.LinkID, scope.EpochID,
		checkpointID, scope.BatchID, takenAt, outcome.Result, detail, scope.Now)
	if err != nil {
		return nil, fmt.Errorf("no se pudo guardar el corte de control: %w", err)
	}
	return outcome, nil
}

// overall resume el resultado de un corte a partir de sus tablas: no cuadra si alguna no
// cuadra; no se comparó si alguna no se pudo comparar (o no trae ninguna); cuadra solo si
// todas se compararon y coincidieron.
func overall(tables []TableOutcome) string {
	if len(tables) == 0 {
		return ResultNotCompared
	}
	result := ResultMatch
	for _, table := range tables {
		switch table.Result {
		case ResultMismatch:
			return ResultMismatch
		case ResultNotCompared:
			result = ResultNotCompared
		}
	}
	return result
}

// isSummable dice si una columna se puede sumar: es un número.
func isSummable(column *cloudcontract.Column) bool {
	switch column.Kind {
	case cloudcontract.KindNumeric, cloudcontract.KindInteger, cloudcontract.KindBigint, cloudcontract.KindSmallint:
		return true
	}
	return false
}

// isWholeNumber dice si una columna es un entero.
func isWholeNumber(column *cloudcontract.Column) bool {
	switch column.Kind {
	case cloudcontract.KindInteger, cloudcontract.KindBigint, cloudcontract.KindSmallint:
		return true
	}
	return false
}

// compareTable compara una tabla del corte con los registros de la nube.
//
//   - Una tabla del historial anterior («legacy_…») se compara siempre, en los dos flujos,
//     contra las filas de los lotes vigentes: los lotes de importación cuyo renglón llegó en
//     la época vigente con status «completed». Esas filas cuentan aunque no se hayan reenviado
//     en esta época (el historial no cambia), y las de un lote reemplazado no cuentan. Se usa
//     lo que llegó en la época, y no el estado guardado del lote (ingest.legacy_batches),
//     porque el corte del último lote de la carga inicial se compara antes de cerrarla.
//   - Con «batch_id», el corte se limita a las filas de ese lote, sea cual sea su estado.
//   - «legacy_import_batches» se compara contra los renglones que llegaron en la época
//     vigente: el punto de venta los envía siempre.
//   - Las demás tablas se comparan solo en el flujo «live» y con la carga inicial de la época
//     ya completa, contra los registros que llegaron en la época vigente.
func compareTable(ctx context.Context, tx pgx.Tx, scope Scope, entry *tableEntry) (TableOutcome, error) {
	outcome := TableOutcome{Table: entry.Table, Result: ResultNotCompared}

	recordType := cloudcontract.LookupRecordType(entry.Table)
	if recordType == nil {
		outcome.Reason = ReasonUnknownTable
		return outcome, nil
	}
	legacy := strings.HasPrefix(recordType.Name, legacyPrefix)
	if !legacy {
		if scope.Stream != cloudcontract.StreamLive {
			outcome.Reason = ReasonHistoryStream
			return outcome, nil
		}
		if !scope.HistoryComplete {
			outcome.Reason = ReasonHistoryIncomplete
			return outcome, nil
		}
	}

	// Las columnas a sumar deben existir en el tipo y ser numéricas: sus valores ya están
	// validados como decimales, así que la conversión a numeric no puede fallar.
	sumColumns := make([]string, 0, len(entry.Sums))
	for name := range entry.Sums {
		sumColumns = append(sumColumns, name)
	}
	sort.Strings(sumColumns)
	for _, name := range sumColumns {
		column := recordType.Column(name)
		if column == nil || !isSummable(column) {
			outcome.Reason = ReasonUnknownColumn
			outcome.Column = name
			return outcome, nil
		}
	}
	if entry.MaxSequence != nil {
		column := recordType.Column("sequence")
		if column == nil || !isWholeNumber(column) {
			outcome.Reason = ReasonUnknownColumn
			outcome.Column = "sequence"
			return outcome, nil
		}
	}
	if entry.BatchID != nil {
		if recordType.Column(batchColumn) == nil {
			outcome.Reason = ReasonUnknownColumn
			outcome.Column = batchColumn
			return outcome, nil
		}
		outcome.BatchID = *entry.BatchID
	}

	// La consulta se arma con parámetros numerados: los nombres de columna viajan como
	// valores ($n), nunca como texto dentro de la sentencia.
	arguments := []any{scope.BranchID, recordType.Name}
	var query strings.Builder
	query.WriteString("SELECT count(*)")
	if entry.MaxSequence != nil {
		query.WriteString(", coalesce(max((data->>'sequence')::bigint), 0)")
	}
	for _, name := range sumColumns {
		arguments = append(arguments, name)
		query.WriteString(", coalesce(sum((data->>$" + strconv.Itoa(len(arguments)) + "::text)::numeric), 0)::text")
	}
	query.WriteString(" FROM facts.records WHERE branch_id = $1::uuid AND type = $2::text AND NOT deleted")
	switch {
	case !legacy || recordType.Name == legacyBatchesType:
		// Los registros que llegaron en la época vigente.
		arguments = append(arguments, scope.EpochID)
		query.WriteString(" AND last_epoch_id = $" + strconv.Itoa(len(arguments)) + "::uuid")
	case entry.BatchID != nil:
		// Las filas del lote que indica el corte.
		arguments = append(arguments, *entry.BatchID)
		query.WriteString(" AND data->>'batch_id' = $" + strconv.Itoa(len(arguments)) + "::text")
	case recordType.Column(batchColumn) != nil:
		// Las filas de los lotes vigentes en esta época.
		arguments = append(arguments, scope.EpochID, legacyBatchesType)
		epochArgument := strconv.Itoa(len(arguments) - 1)
		typeArgument := strconv.Itoa(len(arguments))
		query.WriteString(" AND data->>'batch_id' IN (" +
			"SELECT lot.record_id FROM facts.records lot" +
			" WHERE lot.branch_id = $1::uuid AND lot.type = $" + typeArgument + "::text" +
			" AND NOT lot.deleted AND lot.last_epoch_id = $" + epochArgument + "::uuid" +
			" AND lot.data->>'status' = 'completed')")
	}

	var cloudRows int64
	var cloudMax int64
	cloudSums := make([]string, len(sumColumns))
	targets := []any{&cloudRows}
	if entry.MaxSequence != nil {
		targets = append(targets, &cloudMax)
	}
	for index := range cloudSums {
		targets = append(targets, &cloudSums[index])
	}
	if err := tx.QueryRow(ctx, query.String(), arguments...).Scan(targets...); err != nil {
		return outcome, fmt.Errorf("no se pudo calcular el corte de control de %s: %w", recordType.Name, err)
	}

	outcome.Result = ResultMatch
	outcome.Rows = &Pair{POS: strconv.FormatInt(entry.Rows, 10), Cloud: strconv.FormatInt(cloudRows, 10)}
	if entry.Rows != cloudRows {
		outcome.Result = ResultMismatch
	}
	if entry.MaxSequence != nil {
		outcome.MaxSequence = &Pair{
			POS:   strconv.FormatInt(*entry.MaxSequence, 10),
			Cloud: strconv.FormatInt(cloudMax, 10),
		}
		if *entry.MaxSequence != cloudMax {
			outcome.Result = ResultMismatch
		}
	}
	if len(sumColumns) > 0 {
		outcome.Sums = make(map[string]Pair, len(sumColumns))
	}
	for index, name := range sumColumns {
		outcome.Sums[name] = Pair{POS: entry.Sums[name], Cloud: cloudSums[index]}
		// La comparación es numérica: «490.5» y «490.50» son la misma suma.
		equal, ok := decimal.Equal(entry.Sums[name], cloudSums[index])
		if !ok || !equal {
			outcome.Result = ResultMismatch
		}
	}
	return outcome, nil
}
