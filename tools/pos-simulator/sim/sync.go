package sim

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math/rand/v2"
	"strings"
	"time"

	cloudcontract "adelpos.example/cloud-contract"
)

// El envío a la nube: armar los lotes de los dos flujos, guardarlos, enviarlos en orden y
// reintentar. Es la parte del simulador que AD-EL POS tiene que hacer igual.

// Valores fijos de los lotes del simulador.
const (
	// appVersion es la versión de AD-EL POS que el simulador dice ser.
	appVersion = "0.19.0-sim"
	// defaultBatchSize es el máximo de registros por lote del contrato.
	defaultBatchSize = cloudcontract.MaxRecordsPerBatch
	// maxPlainBody es el tamaño máximo de un lote que viaja sin comprimir: deja margen bajo
	// los 4 MiB del contrato.
	maxPlainBody = 3_500_000
	// maxPackedSource es el tamaño máximo, antes de comprimir, de un lote que viaja con
	// gzip. Los registros se comprimen a menos de la tercera parte, así que 9 MB quedan
	// bajo los 4 MiB del contrato; y están muy lejos de los 32 MiB descomprimidos.
	maxPackedSource = 9_000_000
)

// Session es una instalación simulada abierta: su carpeta con todo lo que guarda.
type Session struct {
	environment *Environment
	folder      *Folder
	identity    *Identity
	state       *State
	base        *Base
	// sent son las respuestas de los lotes confirmados en este comando.
	sent []*cloudcontract.BatchResponse
}

// now es la hora del punto de venta: la de la computadora más el desfase del comando «reloj».
func (session *Session) now() time.Time {
	return session.environment.Now().Add(time.Duration(session.state.ClockOffsetSeconds) * time.Second).UTC()
}

// printf escribe una línea para quien usa el simulador.
func (session *Session) printf(format string, arguments ...any) {
	fmt.Fprintf(session.environment.Stdout, format+"\n", arguments...)
}

// save guarda la base y el estado.
func (session *Session) save() error {
	if err := session.folder.saveBase(session.base); err != nil {
		return err
	}
	return session.folder.saveState(session.state)
}

// client arma el cliente de la nube para esta instalación.
func (session *Session) client() (*cloudcontract.Client, error) {
	if session.state.URL == "" {
		return nil, errors.New("esta instalación todavía no conoce la dirección de la nube: usa «vincular»")
	}
	privateKey, err := session.identity.privateKey()
	if err != nil {
		return nil, err
	}
	return &cloudcontract.Client{
		BaseURL:     strings.TrimRight(session.state.URL, "/") + "/api/v1",
		Environment: session.state.Environment,
		ServerID:    session.identity.ServerID,
		PublicKey:   session.identity.PublicKey,
		Sign: func(message []byte) ([]byte, error) {
			return ed25519.Sign(privateKey, message), nil
		},
		HTTPClient: session.environment.HTTPClient,
		Now:        session.now,
	}, nil
}

// requireLinked devuelve un error si la instalación no está vinculada.
func (session *Session) requireLinked() error {
	if !session.state.Linked {
		return errors.New("esta instalación no está vinculada a la nube: usa «vincular»")
	}
	return nil
}

// randomUUID genera un UUID versión 4 con números al azar de verdad. Lo usan los
// identificadores de lote: dos computadoras nunca deben repetir uno.
func randomUUID(random io.Reader) (string, error) {
	var raw [16]byte
	if _, err := io.ReadFull(random, raw[:]); err != nil {
		return "", fmt.Errorf("no se pudieron generar números al azar: %w", err)
	}
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16]), nil
}

// newEpoch genera una época de datos nueva: 32 caracteres hexadecimales, como el md5 que
// calcula AD-EL POS. Una base restaurada tiene siempre una época distinta.
func newEpoch(random io.Reader) (string, error) {
	var raw [16]byte
	if _, err := io.ReadFull(random, raw[:]); err != nil {
		return "", fmt.Errorf("no se pudieron generar números al azar: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// resetSending olvida todo lo enviado: la carga inicial vuelve a empezar y las secuencias
// regresan a cero. Se usa al cambiar de época o al estrenar una vinculación.
func (session *Session) resetSending() {
	session.state.History = HistoryState{}
	session.state.Live = LiveState{}
	session.state.Pending = nil
	session.state.LastSent = map[string]string{}
	session.folder.clearBatches()
}

// epochNumber convierte la época en un número, para sembrar generadores.
func epochNumber(epoch string) uint64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(epoch))
	return hash.Sum64()
}

// rng devuelve el generador de datos inventados para este comando. Depende de la semilla, de
// la época y de la posición del diario: después de restaurar un respaldo, lo que se genere
// trae identificadores distintos de los que se perdieron, como en una base de verdad.
func (session *Session) rng() *rand.Rand {
	return rand.New(rand.NewPCG(session.state.Seed^epochNumber(session.state.Epoch), uint64(session.base.position)+1))
}

// --- Armar y guardar un lote ------------------------------------------------------------

// envelope es el sobre de un lote, en el orden en que se escribe.
type envelope struct {
	SchemaVersion    string            `json:"schema_version"`
	BatchID          string            `json:"batch_id"`
	DataEpoch        string            `json:"data_epoch"`
	Stream           string            `json:"stream"`
	Sequence         int64             `json:"sequence"`
	CreatedAt        string            `json:"created_at"`
	AppVersion       string            `json:"app_version"`
	POSSchemaVersion int               `json:"pos_schema_version"`
	History          *envelopeHistory  `json:"history,omitempty"`
	Records          []json.RawMessage `json:"records"`
}

// envelopeHistory es el avance de la carga inicial dentro del sobre.
type envelopeHistory struct {
	TotalRecords int64 `json:"total_records"`
	SentRecords  int64 `json:"sent_records"`
	Complete     bool  `json:"complete"`
}

// prepare arma un lote con la secuencia que sigue en su flujo y lo guarda en la carpeta,
// junto con el estado, ANTES de enviarlo. Si el envío falla, el mismo archivo se reenvía.
func (session *Session) prepare(stream string, records []json.RawMessage, history *envelopeHistory) error {
	batchID, err := randomUUID(session.environment.Random)
	if err != nil {
		return err
	}
	state := session.state
	sequence := state.Live.LastSequence + 1
	if stream == cloudcontract.StreamHistory {
		sequence = state.History.LastSequence + 1
	}
	body, err := json.Marshal(envelope{
		SchemaVersion: "1.0", BatchID: batchID, DataEpoch: state.Epoch, Stream: stream, Sequence: sequence,
		CreatedAt: instant(session.now()), AppVersion: appVersion, POSSchemaVersion: cloudcontract.POSSchemaVersion,
		History: history, Records: records,
	})
	if err != nil {
		return fmt.Errorf("no se pudo armar el lote: %w", err)
	}
	file := fmt.Sprintf("%s-%08d.json", stream, sequence)
	if err := session.folder.writeBatch(file, body); err != nil {
		return err
	}
	pending := PendingBatch{Stream: stream, Sequence: sequence, BatchID: batchID, File: file, Records: len(records)}
	if stream == cloudcontract.StreamHistory {
		state.History.LastSequence = sequence
		state.History.Sent = history.SentRecords
		pending.Complete = history.Complete
	} else {
		state.Live.LastSequence = sequence
	}
	state.Pending = append(state.Pending, pending)
	return session.save()
}

// --- Enviar -----------------------------------------------------------------------------

// errPaused marca que la nube no está recibiendo por ahora (sin la función «cloud», o con la
// cuenta suspendida): nada se pierde, los lotes quedan guardados.
var errPaused = errors.New("la nube no recibe datos de esta sucursal por ahora")

// apiErrorOf devuelve el error de la nube que hay en err, o nil.
func apiErrorOf(err error) *cloudcontract.APIError {
	var rejected *cloudcontract.APIError
	if errors.As(err, &rejected) {
		return rejected
	}
	return nil
}

// call ejecuta una llamada a la nube y la reintenta cuando tiene sentido:
//
//   - «rate_limited»: espera lo que la nube pide en Retry-After y vuelve a intentar, salvo
//     que pida más de dos minutos (pasa al fallar varias vinculaciones): entonces se rinde;
//   - «unavailable» o un error interno: espera y reintenta, hasta cinco veces;
//   - sin conexión: reintenta tres veces y, si sigue igual, se rinde sin perder nada.
//
// Cualquier otro rechazo se devuelve tal cual: reintentarlo daría lo mismo.
func (session *Session) call(ctx context.Context, attempt func() error) error {
	const maxWaits = 600
	const maxPause = 2 * time.Minute
	failures := 0
	for waits := 0; ; {
		err := attempt()
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rejected := apiErrorOf(err)
		pause := 2 * time.Second
		switch {
		case rejected == nil:
			failures++
			if failures >= 3 {
				return fmt.Errorf("no hay conexión con la nube: %w", err)
			}
		case rejected.Code == cloudcontract.CodeRateLimited:
			waits++
			pause = time.Duration(rejected.RetryAfter) * time.Second
			if pause < time.Second {
				pause = time.Second
			}
			if waits > maxWaits || pause > maxPause {
				return err
			}
		case rejected.Code == cloudcontract.CodeUnavailable || rejected.Code == cloudcontract.CodeInternalError ||
			rejected.Code == cloudcontract.CodeChallengeInvalid:
			failures++
			if failures >= 5 {
				return err
			}
			if rejected.RetryAfter > 0 {
				pause = time.Duration(rejected.RetryAfter) * time.Second
			}
		default:
			return err
		}
		session.environment.Sleep(pause)
	}
}

// explain convierte un rechazo de la nube al enviar un lote en lo que el punto de venta
// debe hacer, y ajusta el estado si la instalación ya no está vinculada.
func (session *Session) explain(err error) error {
	rejected := apiErrorOf(err)
	if rejected == nil {
		return err
	}
	switch rejected.Code {
	case cloudcontract.CodeCloudInactive:
		return fmt.Errorf("%w: la licencia no tiene activa la función ADEL POS Cloud (motivo: %v). Los lotes quedan guardados; "+
			"entrega la licencia vigente con «licencia-entregar»", errPaused, rejected.Details["reason"])
	case cloudcontract.CodeAccountSuspended:
		return fmt.Errorf("%w: la cuenta está suspendida. Los lotes quedan guardados", errPaused)
	case cloudcontract.CodeInstallationUnlinked, cloudcontract.CodeInstallationNotLinked:
		session.state.Linked = false
		_ = session.folder.saveState(session.state)
		return fmt.Errorf("esta sucursal ya no está conectada a ADEL POS Cloud (%s, motivo: %v)", rejected.Code, rejected.Details["reason"])
	}
	return err
}

// sendPending envía, en orden y de uno en uno, los lotes armados que faltan por confirmar.
// Con compress viajan con gzip. Al confirmarse, cada lote sale de la lista de pendientes y
// su archivo queda como «el último enviado» de su flujo.
func (session *Session) sendPending(ctx context.Context, compress bool) error {
	if len(session.state.Pending) == 0 {
		return nil
	}
	client, err := session.client()
	if err != nil {
		return err
	}
	for len(session.state.Pending) > 0 {
		pending := session.state.Pending[0]
		body, err := session.folder.readBatch(pending.File)
		if err != nil {
			return err
		}
		// Un lote que no cabe sin comprimir viaja con gzip aunque no se haya pedido.
		packed := compress || len(body) > maxPlainBody
		var response *cloudcontract.BatchResponse
		err = session.call(ctx, func() error {
			var sendErr error
			response, sendErr = client.SendBatch(ctx, body, packed)
			return sendErr
		})
		if err != nil {
			return session.explain(err)
		}
		if err := session.confirm(pending, response); err != nil {
			return err
		}
	}
	return nil
}

// confirm anota que la nube recibió un lote.
func (session *Session) confirm(pending PendingBatch, response *cloudcontract.BatchResponse) error {
	state := session.state
	state.Pending = state.Pending[1:]
	if previous := state.LastSent[pending.Stream]; previous != "" && previous != pending.File {
		session.folder.removeBatch(previous)
	}
	state.LastSent[pending.Stream] = pending.File
	if pending.Stream == cloudcontract.StreamHistory && pending.Complete {
		state.History.Complete = true
	}
	session.sent = append(session.sent, response)

	note := ""
	if response.Duplicate {
		note = " (la nube ya lo tenía: no lo aplicó otra vez)"
	}
	progress := ""
	if pending.Stream == cloudcontract.StreamHistory {
		progress = fmt.Sprintf(", carga inicial %d de %d", response.Data.Streams.History.SentRecords, response.Data.Streams.History.TotalRecords)
	}
	session.printf("  lote %s #%d: %d registros (aplicados %d, sin cambio %d, en cuarentena %d)%s%s",
		pending.Stream, pending.Sequence, pending.Records, response.Records.Applied, response.Records.Unchanged,
		response.Records.Quarantined, progress, note)
	for _, checkpoint := range response.Checkpoints {
		session.printf("    corte de control %s: %s", checkpoint.ID, checkpointText(checkpoint.Result))
	}
	if err := session.folder.saveState(state); err != nil {
		return err
	}
	if response.Records.Quarantined > 0 {
		// El simulador solo genera registros válidos: si la nube manda alguno a cuarentena,
		// el simulador o el contrato tienen un error y hay que verlo.
		return fmt.Errorf("la nube mandó %d registros del lote %s #%d a cuarentena: revisa «adelcloud admin cuarentena»",
			response.Records.Quarantined, pending.Stream, pending.Sequence)
	}
	// Lo mismo con los cortes de control: los que arma el simulador salen de su propia base,
	// así que si uno no cuadra, la nube no guardó lo que se le envió.
	for _, checkpoint := range response.Checkpoints {
		if checkpoint.Result == "mismatch" {
			return fmt.Errorf("el corte de control %s no cuadra: la nube no tiene lo mismo que esta base. Revisa «adelcloud admin alertas»",
				checkpoint.ID)
		}
	}
	return nil
}

// checkpointText traduce el resultado de un corte de control.
func checkpointText(result string) string {
	switch result {
	case "match":
		return "cuadra"
	case "mismatch":
		return "NO CUADRA"
	case "not_compared":
		return "no se comparó"
	}
	return result
}

// --- La carga inicial (flujo «history») -------------------------------------------------

// isLegacyRow dice si un tipo es de las filas del historial anterior que el simulador
// calcula en lugar de guardar.
func isLegacyRow(recordType string) bool {
	return strings.HasPrefix(recordType, "legacy_") && recordType != "legacy_import_batches"
}

// historyTypes devuelve, en el orden del contrato, los tipos de la base que entran en la
// carga inicial: todos, salvo los cortes de control (son mensajes, no datos del
// restaurante) y las filas del historial anterior, que van aparte.
func historyTypes() []string {
	var types []string
	for _, recordType := range cloudcontract.RecordTypes() {
		if recordType.Name == "ledger_checkpoint" || isLegacyRow(recordType.Name) {
			continue
		}
		types = append(types, recordType.Name)
	}
	return types
}

// startHistory fija qué cubre la carga inicial de la época: todo lo que la base tiene en
// este momento. Lo que cambie después viaja por el flujo «live». Con skipLegacy no se
// reenvían las filas del historial anterior, porque la nube ya las tiene completas.
func (session *Session) startHistory(batchSize int, skipLegacy bool) {
	state := session.state
	state.History = HistoryState{
		Started: true, StartedAt: instant(session.now()), Position: session.base.position,
		BatchSize: batchSize, SkipLegacy: skipLegacy,
	}
	state.Live.Cursor = session.base.position
	for _, recordType := range historyTypes() {
		state.History.Total += int64(session.base.Count(recordType))
	}
	if state.Legacy != nil {
		if !skipLegacy {
			state.History.Total += state.Legacy.Records
		}
		// El corte de control del historial anterior, que cierra la carga inicial.
		state.History.Total++
	}
}

// historySource recorre, en orden, todos los registros de la carga inicial y se los pasa a
// «yield». El orden es siempre el mismo: por eso una carga interrumpida puede continuar
// saltándose los que ya van en lotes armados.
func (session *Session) historySource(skip int64, yield func(record any) error) error {
	emit := func(record any) error {
		if skip > 0 {
			skip--
			return nil
		}
		return yield(record)
	}
	for _, recordType := range historyTypes() {
		for _, row := range session.base.Rows(recordType) {
			if err := emit(recordOf(row)); err != nil {
				return err
			}
		}
	}
	legacy := session.state.Legacy
	if legacy == nil {
		return nil
	}
	if !session.state.History.SkipLegacy {
		for index := 0; index < legacy.Sales; index++ {
			// Las ventas que ya van completas en lotes armados no hace falta calcularlas.
			records := legacy.saleRecords(index)
			if skip >= int64(len(records)) {
				skip -= int64(len(records))
				continue
			}
			for _, record := range records {
				if err := emit(record); err != nil {
					return err
				}
			}
		}
	}
	// El último registro es el corte de control del historial anterior. Su identificador
	// sale de la época, para que sea el mismo si la carga se interrumpe y continúa.
	startedAt, _ := cloudcontract.ParseInstant(session.state.History.StartedAt)
	generator := rand.New(rand.NewPCG(legacy.Seed, epochNumber(session.state.Epoch)))
	id, data := checkpointRecord(generator, startedAt, legacyCheckpoint(legacy))
	return emit(map[string]any{"type": "ledger_checkpoint", "id": id, "version": 1, "deleted": false, "data": data})
}

// uploadHistory sube la carga inicial, o la continúa donde se quedó. Arma un lote, lo
// guarda, lo envía y espera su confirmación antes de armar el siguiente.
func (session *Session) uploadHistory(ctx context.Context, compress bool) error {
	history := &session.state.History
	if err := session.sendPending(ctx, compress); err != nil {
		return err
	}
	if history.Complete {
		return nil
	}
	if session.base.position != history.Position {
		return errors.New("la base cambió mientras la carga inicial estaba a medias: el simulador no lo admite")
	}

	limit := maxPlainBody
	if compress {
		limit = maxPackedSource
	}
	var buffer []json.RawMessage
	size := 0
	sent := history.Sent
	flush := func(complete bool) error {
		sent += int64(len(buffer))
		err := session.prepare(cloudcontract.StreamHistory, buffer, &envelopeHistory{
			TotalRecords: history.Total, SentRecords: sent, Complete: complete,
		})
		if err != nil {
			return err
		}
		buffer, size = nil, 0
		return session.sendPending(ctx, compress)
	}
	err := session.historySource(history.Sent, func(record any) error {
		encoded, err := json.Marshal(record)
		if err != nil {
			return fmt.Errorf("no se pudo escribir un registro: %w", err)
		}
		// El lote se corta por número de registros y por tamaño. Se corta al llegar el
		// registro siguiente: así el último lote nunca queda vacío.
		if len(buffer) >= history.BatchSize || (len(buffer) > 0 && size+len(encoded) > limit) {
			if err := flush(false); err != nil {
				return err
			}
		}
		buffer = append(buffer, encoded)
		size += len(encoded) + 1
		return nil
	})
	if err != nil {
		return err
	}
	if len(buffer) == 0 {
		return errors.New("la carga inicial no tiene registros que enviar")
	}
	return flush(true)
}

// --- Los cambios (flujo «live») ---------------------------------------------------------

// prepareLive arma los lotes del flujo «live» con las líneas del diario que todavía no van
// en ningún lote. Devuelve cuántos armó.
//
// De un registro que cambió varias veces dentro del mismo lote solo viaja el último estado:
// los anteriores ya no le sirven a nadie.
func (session *Session) prepareLive(batchSize int, compress bool) (int, error) {
	limit := maxPlainBody
	if compress {
		limit = maxPackedSource
	}
	prepared := 0
	for {
		entries := session.base.After(session.state.Live.Cursor)
		if len(entries) == 0 {
			return prepared, nil
		}
		if len(entries) > batchSize {
			entries = entries[:batchSize]
		}
		// La última vez que aparece cada registro que cambia, dentro de esta ventana.
		last := map[string]int{}
		for index, entry := range entries {
			last[key(entry.Type, entry.ID)] = index
		}
		var records []json.RawMessage
		size := 0
		cursor := session.state.Live.Cursor
		for index, entry := range entries {
			mutable := true
			if known := cloudcontract.LookupRecordType(entry.Type); known != nil {
				mutable = known.Mutable
			}
			if isInternal(entry.Type) || (mutable && last[key(entry.Type, entry.ID)] != index) {
				cursor = entry.Position
				continue
			}
			encoded, err := json.Marshal(recordOf(entry))
			if err != nil {
				return prepared, fmt.Errorf("no se pudo escribir un registro: %w", err)
			}
			if len(records) > 0 && size+len(encoded) > limit {
				break
			}
			records = append(records, encoded)
			size += len(encoded) + 1
			cursor = entry.Position
		}
		session.state.Live.Cursor = cursor
		if len(records) == 0 {
			// Solo había cambios internos, que no se envían.
			continue
		}
		if err := session.prepare(cloudcontract.StreamLive, records, nil); err != nil {
			return prepared, err
		}
		prepared++
	}
}

// sendLive arma y envía los cambios pendientes. Si la instalación no está vinculada o su
// carga inicial no ha terminado, avisa y no envía: los cambios quedan en el diario.
func (session *Session) sendLive(ctx context.Context, compress bool) error {
	state := session.state
	switch {
	case !state.Linked:
		session.printf("  La instalación no está vinculada: los cambios quedan guardados aquí.")
		return nil
	case !state.History.Complete:
		session.printf("  La carga inicial no ha terminado: los cambios se enviarán después de «historial».")
		return nil
	}
	if _, err := session.prepareLive(defaultBatchSize, compress); err != nil {
		return err
	}
	return session.sendPending(ctx, compress)
}
