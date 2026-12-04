package cloudcontract

// El sobre de un lote (contrato, sección 8): los campos que rodean a los registros. Un sobre
// inválido rechaza el lote completo con «422 invalid_batch»; un registro inválido no (va a
// cuarentena, ver records.go).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"
)

// Límites y valores fijos del sobre.
const (
	// MaxRecordsPerBatch es el máximo de registros por lote. El mínimo es 1.
	MaxRecordsPerBatch = 5000
	// MaxSafeInteger es 2^53 − 1: el mayor entero que cualquier programa lee de JSON sin
	// perder exactitud. Es el máximo de «sequence», de «version» y de las columnas bigint.
	MaxSafeInteger = 1<<53 - 1
	// StreamLive es el flujo de los cambios posteriores a la carga inicial.
	StreamLive = "live"
	// StreamHistory es el flujo de la carga inicial.
	StreamHistory = "history"
)

// Batch es un lote ya leído y con el sobre validado.
type Batch struct {
	// SchemaVersion es la versión del formato del lote: «1.0».
	SchemaVersion string
	// BatchID es el UUID que el punto de venta le dio al lote.
	BatchID string
	// DataEpoch es la época de la base de datos del punto de venta.
	DataEpoch string
	// Stream es el flujo: StreamLive o StreamHistory.
	Stream string
	// Sequence es el número del lote dentro de su vinculación, época y flujo. Empieza en 1.
	Sequence int64
	// CreatedAt es la hora en que el punto de venta armó el lote.
	CreatedAt time.Time
	// AppVersion es la versión de AD-EL POS.
	AppVersion string
	// POSSchemaVersion es el número de esquema de la base de AD-EL POS.
	POSSchemaVersion int64
	// History es el avance de la carga inicial. Obligatorio en el flujo «history»; nil en
	// «live».
	History *History
	// Records son los registros del lote, en el orden en que llegaron.
	Records []Record
}

// History es el avance de la carga inicial que viaja en cada lote del flujo «history».
type History struct {
	// TotalRecords es el total de registros que el punto de venta calcula que va a mandar.
	TotalRecords int64
	// SentRecords son los registros mandados hasta este lote, incluido.
	SentRecords int64
	// Complete es verdadero solo en el último lote de la carga inicial.
	Complete bool
}

// Record es un registro de un lote, con su envoltura validada y su «data» sin interpretar.
type Record struct {
	// Type es el tipo de registro: el nombre de una tabla de AD-EL POS o uno de los que
	// arma el punto de venta. Un tipo desconocido se acepta.
	Type string
	// ID identifica al registro dentro de su tipo y su sucursal.
	ID string
	// Version es la versión del registro: siempre 1 en los tipos que solo se agregan, y un
	// entero que crece en los que cambian.
	Version int64
	// Deleted marca un registro borrado en el punto de venta.
	Deleted bool
	// Data es el objeto JSON con las columnas, tal como llegó. Es nil si no vino o es null.
	Data json.RawMessage
}

// EnvelopeError describe por qué el sobre de un lote no es válido.
type EnvelopeError struct {
	// Field es el campo con el problema: «sequence», «history.complete», «records[12].id».
	Field string
	// Problem explica el problema, en español.
	Problem string
}

// Error implementa la interfaz error.
func (problem *EnvelopeError) Error() string {
	return fmt.Sprintf("lote inválido: %s: %s", problem.Field, problem.Problem)
}

// ParseBatch lee el cuerpo de un lote, ya descomprimido, y valida su sobre. No valida el
// contenido («data») de los registros: eso lo hace CheckRecord con cada uno.
//
// Reglas del sobre:
//
//   - el cuerpo es un objeto JSON en UTF-8;
//   - los campos desconocidos del sobre o de un registro se ignoran, para que versiones
//     futuras puedan agregar campos;
//   - los nombres de los campos distinguen mayúsculas de minúsculas.
func ParseBatch(body []byte) (*Batch, *EnvelopeError) {
	if !utf8.Valid(body) {
		return nil, &EnvelopeError{Field: "(cuerpo)", Problem: "no es UTF-8 válido"}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, &EnvelopeError{Field: "(cuerpo)", Problem: "no es un objeto JSON válido"}
	}
	batch := &Batch{}
	var problem *EnvelopeError

	// schema_version: «1.» y un número. Se acepta cualquier 1.x porque una versión menor
	// nueva solo agrega campos opcionales.
	if batch.SchemaVersion, problem = envelopeText(fields, "schema_version"); problem != nil {
		return nil, problem
	}
	if !validSchemaVersion(batch.SchemaVersion) {
		return nil, &EnvelopeError{Field: "schema_version", Problem: "debe ser «1.0» (se acepta cualquier «1.x»)"}
	}

	if batch.BatchID, problem = envelopeText(fields, "batch_id"); problem != nil {
		return nil, problem
	}
	if !IsUUID(batch.BatchID) {
		return nil, &EnvelopeError{Field: "batch_id", Problem: "debe ser un UUID en minúsculas"}
	}

	if batch.DataEpoch, problem = envelopeText(fields, "data_epoch"); problem != nil {
		return nil, problem
	}
	if !ValidDataEpoch(batch.DataEpoch) {
		return nil, &EnvelopeError{Field: "data_epoch", Problem: "debe tener de 1 a 128 caracteres de [A-Za-z0-9._:-]"}
	}

	if batch.Stream, problem = envelopeText(fields, "stream"); problem != nil {
		return nil, problem
	}
	if batch.Stream != StreamLive && batch.Stream != StreamHistory {
		return nil, &EnvelopeError{Field: "stream", Problem: "debe ser «live» o «history»"}
	}

	if batch.Sequence, problem = envelopeInteger(fields, "sequence", 1, MaxSafeInteger); problem != nil {
		return nil, problem
	}

	createdAt, problem := envelopeText(fields, "created_at")
	if problem != nil {
		return nil, problem
	}
	instant, ok := ParseInstant(createdAt)
	if !ok {
		return nil, &EnvelopeError{Field: "created_at", Problem: "debe ser un instante RFC 3339 en UTC terminado en «Z»"}
	}
	batch.CreatedAt = instant

	if batch.AppVersion, problem = envelopeText(fields, "app_version"); problem != nil {
		return nil, problem
	}
	if !ValidAppVersion(batch.AppVersion) {
		return nil, &EnvelopeError{Field: "app_version", Problem: "debe tener de 1 a 100 caracteres, sin caracteres de control"}
	}

	if batch.POSSchemaVersion, problem = envelopeInteger(fields, "pos_schema_version", 1, 1<<31-1); problem != nil {
		return nil, problem
	}

	if batch.History, problem = parseHistory(fields["history"], batch.Stream); problem != nil {
		return nil, problem
	}

	rawRecords, present := fields["records"]
	if !present {
		return nil, &EnvelopeError{Field: "records", Problem: "falta el campo"}
	}
	var items []json.RawMessage
	if err := json.Unmarshal(rawRecords, &items); err != nil || isJSONNull(rawRecords) {
		return nil, &EnvelopeError{Field: "records", Problem: "debe ser una lista"}
	}
	if len(items) < 1 || len(items) > MaxRecordsPerBatch {
		return nil, &EnvelopeError{Field: "records", Problem: "debe traer de 1 a 5000 registros"}
	}
	batch.Records = make([]Record, len(items))
	for position, item := range items {
		if problem := parseRecord(item, &batch.Records[position]); problem != nil {
			problem.Field = "records[" + strconv.Itoa(position) + "]" + problem.Field
			return nil, problem
		}
	}
	return batch, nil
}

// parseHistory valida el campo «history» según el flujo: obligatorio en «history», y ausente
// o null en «live».
func parseHistory(raw json.RawMessage, stream string) (*History, *EnvelopeError) {
	absent := raw == nil || isJSONNull(raw)
	if stream == StreamLive {
		if !absent {
			return nil, &EnvelopeError{Field: "history", Problem: "debe ser null en el flujo «live»"}
		}
		return nil, nil
	}
	if absent {
		return nil, &EnvelopeError{Field: "history", Problem: "es obligatorio en el flujo «history»"}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, &EnvelopeError{Field: "history", Problem: "debe ser un objeto"}
	}
	history := &History{}
	var problem *EnvelopeError
	if history.TotalRecords, problem = envelopeInteger(fields, "total_records", 0, MaxSafeInteger); problem != nil {
		problem.Field = "history." + problem.Field
		return nil, problem
	}
	if history.SentRecords, problem = envelopeInteger(fields, "sent_records", 0, MaxSafeInteger); problem != nil {
		problem.Field = "history." + problem.Field
		return nil, problem
	}
	complete, present := fields["complete"]
	switch {
	case !present:
		return nil, &EnvelopeError{Field: "history.complete", Problem: "falta el campo"}
	case string(complete) == "true":
		history.Complete = true
	case string(complete) == "false":
		history.Complete = false
	default:
		return nil, &EnvelopeError{Field: "history.complete", Problem: "debe ser true o false"}
	}
	return history, nil
}

// parseRecord valida la envoltura de un registro: «type», «id», «version», «deleted» y que
// «data», si viene, sea un objeto. El campo Field del error es relativo al registro
// («.version»); ParseBatch le antepone «records[n]».
func parseRecord(raw json.RawMessage, record *Record) *EnvelopeError {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return &EnvelopeError{Field: "", Problem: "debe ser un objeto"}
	}
	var problem *EnvelopeError
	if record.Type, problem = envelopeText(fields, "type"); problem != nil {
		problem.Field = "." + problem.Field
		return problem
	}
	if !ValidRecordTypeName(record.Type) {
		return &EnvelopeError{Field: ".type", Problem: "debe tener de 1 a 64 caracteres de [a-z0-9_] y empezar con una letra"}
	}
	if record.ID, problem = envelopeText(fields, "id"); problem != nil {
		problem.Field = "." + problem.Field
		return problem
	}
	if !ValidRecordID(record.ID) {
		return &EnvelopeError{Field: ".id", Problem: "debe tener de 1 a 200 caracteres de [A-Za-z0-9._:-]"}
	}
	if record.Version, problem = envelopeInteger(fields, "version", 1, MaxSafeInteger); problem != nil {
		problem.Field = "." + problem.Field
		return problem
	}
	if deleted, present := fields["deleted"]; present {
		switch string(deleted) {
		case "true":
			record.Deleted = true
		case "false":
			record.Deleted = false
		default:
			return &EnvelopeError{Field: ".deleted", Problem: "debe ser true o false"}
		}
	}
	if data, present := fields["data"]; present && !isJSONNull(data) {
		if len(data) == 0 || data[0] != '{' {
			return &EnvelopeError{Field: ".data", Problem: "debe ser un objeto"}
		}
		record.Data = data
	}
	return nil
}

// envelopeText lee un campo obligatorio de texto.
func envelopeText(fields map[string]json.RawMessage, name string) (string, *EnvelopeError) {
	raw, present := fields[name]
	if !present {
		return "", &EnvelopeError{Field: name, Problem: "falta el campo"}
	}
	text, ok := rawString(raw)
	if !ok {
		return "", &EnvelopeError{Field: name, Problem: "debe ser un texto"}
	}
	return text, nil
}

// envelopeInteger lee un campo obligatorio entero dentro de un intervalo. El número debe
// venir escrito como entero: sin punto decimal ni exponente.
func envelopeInteger(fields map[string]json.RawMessage, name string, minimum int64, maximum int64) (int64, *EnvelopeError) {
	raw, present := fields[name]
	if !present {
		return 0, &EnvelopeError{Field: name, Problem: "falta el campo"}
	}
	value, ok := rawInteger(raw)
	if !ok || value < minimum || value > maximum {
		return 0, &EnvelopeError{
			Field:   name,
			Problem: fmt.Sprintf("debe ser un entero de %d a %d", minimum, maximum),
		}
	}
	return value, nil
}

// validSchemaVersion dice si un texto es «1.» seguido de un entero sin ceros a la izquierda.
func validSchemaVersion(text string) bool {
	if len(text) < 3 || text[:2] != "1." {
		return false
	}
	minor := text[2:]
	if !onlyDigits(minor) || (len(minor) > 1 && minor[0] == '0') || len(minor) > 4 {
		return false
	}
	return true
}

// ValidDataEpoch dice si un texto sirve como época: de 1 a 128 caracteres de [A-Za-z0-9._:-].
func ValidDataEpoch(text string) bool {
	return len(text) >= 1 && len(text) <= 128 && onlyIDChars(text)
}

// ValidRecordID dice si un texto sirve como «id» de un registro: de 1 a 200 caracteres de
// [A-Za-z0-9._:-].
func ValidRecordID(text string) bool {
	return len(text) >= 1 && len(text) <= 200 && onlyIDChars(text)
}

// ValidRecordTypeName dice si un texto tiene forma de nombre de tipo: una letra minúscula
// seguida de hasta 63 letras minúsculas, dígitos o guiones bajos. Un nombre con esta forma
// que la nube no conoce se acepta como tipo desconocido.
func ValidRecordTypeName(text string) bool {
	if len(text) < 1 || len(text) > 64 || text[0] < 'a' || text[0] > 'z' {
		return false
	}
	for position := 1; position < len(text); position++ {
		char := text[position]
		if !((char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '_') {
			return false
		}
	}
	return true
}

// ValidAppVersion dice si un texto sirve como «app_version»: de 1 a 100 caracteres, sin
// caracteres de control. Es la misma regla del contrato de licencias (sección 2).
func ValidAppVersion(text string) bool {
	count := 0
	for _, char := range text {
		if char < 0x20 || char == 0x7f {
			return false
		}
		count++
	}
	return count >= 1 && count <= 100
}

// onlyIDChars dice si todos los caracteres de un texto son de [A-Za-z0-9._:-].
func onlyIDChars(text string) bool {
	for position := 0; position < len(text); position++ {
		char := text[position]
		switch {
		case char >= 'A' && char <= 'Z', char >= 'a' && char <= 'z', char >= '0' && char <= '9':
		case char == '.', char == '_', char == ':', char == '-':
		default:
			return false
		}
	}
	return true
}

// isJSONNull dice si un valor JSON sin interpretar es null.
func isJSONNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}

// rawString decodifica un valor JSON que debe ser un texto. El segundo valor es falso si no
// lo es. Los textos sin secuencias de escape, que son casi todos, se leen sin pasar por el
// decodificador general.
func rawString(raw json.RawMessage) (string, bool) {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", false
	}
	inner := raw[1 : len(raw)-1]
	if bytes.IndexByte(inner, '\\') < 0 {
		if !utf8.Valid(inner) {
			return "", false
		}
		return string(inner), true
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return "", false
	}
	return text, true
}

// rawInteger decodifica un valor JSON que debe ser un entero escrito sin punto decimal ni
// exponente, entre −(2^53 − 1) y 2^53 − 1. El segundo valor es falso si no lo es.
func rawInteger(raw json.RawMessage) (int64, bool) {
	text := string(raw)
	digits := text
	if len(digits) > 0 && digits[0] == '-' {
		digits = digits[1:]
	}
	if !onlyDigits(digits) || len(digits) > 16 || (len(digits) > 1 && digits[0] == '0') {
		return 0, false
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil || value > MaxSafeInteger || value < -MaxSafeInteger {
		return 0, false
	}
	return value, true
}
