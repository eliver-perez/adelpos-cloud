package sim

import (
	"encoding/json"
	"strconv"
	"strings"

	cloudcontract "adelpos.example/cloud-contract"
)

// internalPrefix marca los tipos internos del simulador: tablas que el punto de venta usa
// para trabajar y que NUNCA se envían a la nube (como las unidades de una cuenta abierta).
const internalPrefix = "_"

// Entry es una línea del diario: un cambio a un registro, con el contenido completo que el
// registro tiene después del cambio.
type Entry struct {
	// Position es la posición del cambio en el diario. Crece siempre.
	Position int64 `json:"p"`
	// Type e ID identifican al registro.
	Type string `json:"t"`
	ID   string `json:"i"`
	// Deleted marca un registro borrado.
	Deleted bool `json:"d,omitempty"`
	// Data es el contenido: las columnas de la tabla con la forma del contrato.
	Data map[string]any `json:"c,omitempty"`
}

// Base es la base de datos simulada. Guarda el diario completo y, a partir de él, el estado
// vigente de cada registro.
type Base struct {
	// entries es el diario, en orden.
	entries []*Entry
	// latest es el estado vigente de cada registro, por tipo e identificador.
	latest map[string]*Entry
	// order son los identificadores de cada tipo, en el orden en que aparecieron.
	order map[string][]string
	// position es la última posición usada.
	position int64
	// dirty dice si el diario cambió desde que se leyó o se guardó.
	dirty bool
}

// newBase crea una base vacía.
func newBase() *Base {
	return &Base{latest: map[string]*Entry{}, order: map[string][]string{}}
}

// key arma la llave de un registro.
func key(recordType string, id string) string {
	return recordType + "\x00" + id
}

// apply agrega una línea al diario y actualiza el estado vigente.
func (base *Base) apply(entry *Entry) {
	base.entries = append(base.entries, entry)
	if entry.Position > base.position {
		base.position = entry.Position
	}
	current := key(entry.Type, entry.ID)
	if _, seen := base.latest[current]; !seen {
		base.order[entry.Type] = append(base.order[entry.Type], entry.ID)
	}
	base.latest[current] = entry
	base.dirty = true
}

// Put escribe un registro: lo crea o lo reemplaza. Devuelve la línea del diario. Los
// importes se normalizan a la escala de su columna, como los escribe PostgreSQL.
func (base *Base) Put(recordType string, id string, data map[string]any) *Entry {
	if known := cloudcontract.LookupRecordType(recordType); known != nil {
		normalizeColumns(known.Columns, data)
	}
	entry := &Entry{Position: base.position + 1, Type: recordType, ID: id, Data: data}
	base.apply(entry)
	return entry
}

// normalizeColumns deja cada importe con los decimales de su columna.
func normalizeColumns(columns []cloudcontract.Column, data map[string]any) {
	for position := range columns {
		column := &columns[position]
		value, present := data[column.Name]
		if !present || value == nil {
			continue
		}
		switch column.Kind {
		case cloudcontract.KindNumeric:
			if text, isText := value.(string); isText {
				data[column.Name] = cloudcontract.NormalizeDecimal(text, column.Scale)
			}
		case cloudcontract.KindObjectList:
			items, _ := value.([]any)
			for _, item := range items {
				if object, isObject := item.(map[string]any); isObject {
					normalizeColumns(column.Fields, object)
				}
			}
		}
	}
}

// Delete borra un registro: deja en el diario la marca de borrado. Borrar algo que no existe
// o que ya está borrado no hace nada.
func (base *Base) Delete(recordType string, id string) {
	current := base.latest[key(recordType, id)]
	if current == nil || current.Deleted {
		return
	}
	base.apply(&Entry{Position: base.position + 1, Type: recordType, ID: id, Deleted: true})
}

// Get devuelve el estado vigente de un registro, o nil si no existe o está borrado.
func (base *Base) Get(recordType string, id string) *Entry {
	current := base.latest[key(recordType, id)]
	if current == nil || current.Deleted {
		return nil
	}
	return current
}

// Rows devuelve el estado vigente de todos los registros de un tipo que no están borrados,
// en el orden en que aparecieron.
func (base *Base) Rows(recordType string) []*Entry {
	ids := base.order[recordType]
	rows := make([]*Entry, 0, len(ids))
	for _, id := range ids {
		if current := base.latest[key(recordType, id)]; !current.Deleted {
			rows = append(rows, current)
		}
	}
	return rows
}

// Count dice cuántos registros vigentes tiene un tipo.
func (base *Base) Count(recordType string) int {
	count := 0
	for _, id := range base.order[recordType] {
		if !base.latest[key(recordType, id)].Deleted {
			count++
		}
	}
	return count
}

// Types devuelve los tipos que la base tiene, sin orden definido.
func (base *Base) Types() []string {
	types := make([]string, 0, len(base.order))
	for recordType := range base.order {
		types = append(types, recordType)
	}
	return types
}

// After devuelve las líneas del diario posteriores a una posición, en orden.
func (base *Base) After(position int64) []*Entry {
	// Las posiciones son consecutivas desde 1, así que la línea «position + 1» está en el
	// índice «position». Se comprueba por si el diario viniera de otra versión.
	start := int(position)
	if start < 0 {
		start = 0
	}
	if start > len(base.entries) {
		start = len(base.entries)
	}
	for start > 0 && base.entries[start-1].Position > position {
		start--
	}
	for start < len(base.entries) && base.entries[start].Position <= position {
		start++
	}
	return base.entries[start:]
}

// Truncate regresa la base a como estaba en una posición: quita del diario todo lo
// posterior. Es lo que pasa al restaurar un respaldo. Devuelve cuántas líneas se perdieron.
func (base *Base) Truncate(position int64) int {
	kept := make([]*Entry, 0, len(base.entries))
	for _, entry := range base.entries {
		if entry.Position <= position {
			kept = append(kept, entry)
		}
	}
	lost := len(base.entries) - len(kept)
	base.entries = nil
	base.latest = map[string]*Entry{}
	base.order = map[string][]string{}
	base.position = 0
	for _, entry := range kept {
		base.apply(entry)
	}
	// La posición no retrocede más allá de lo conservado: los cambios nuevos continúan
	// desde ahí, igual que la secuencia de una base restaurada.
	base.position = position
	if len(kept) > 0 && kept[len(kept)-1].Position > base.position {
		base.position = kept[len(kept)-1].Position
	}
	base.dirty = true
	return lost
}

// isInternal dice si un tipo es interno del simulador y no se envía.
func isInternal(recordType string) bool {
	return strings.HasPrefix(recordType, internalPrefix)
}

// versionOf devuelve la versión con que viaja una línea del diario, según el flujo
// (contrato, secciones 8.2 y 8.5):
//
//   - un tipo que solo se agrega lleva siempre 1;
//   - un tipo que cambia lleva 1 en la carga inicial («history») y, en «live», la posición
//     del cambio en el diario más 1.
//
// Así, la versión de la carga inicial es siempre menor que la de cualquier cambio enviado
// por «live», llegue primero el que llegue.
func versionOf(entry *Entry, stream string) int64 {
	known := cloudcontract.LookupRecordType(entry.Type)
	if known != nil && !known.Mutable {
		return 1
	}
	if stream == cloudcontract.StreamHistory {
		return 1
	}
	return entry.Position + 1
}

// recordOf arma el registro del contrato de una línea del diario, con la versión que le
// corresponde en el flujo en que va a viajar.
func recordOf(entry *Entry, stream string) map[string]any {
	record := map[string]any{
		"type":    entry.Type,
		"id":      entry.ID,
		"version": versionOf(entry, stream),
		"deleted": entry.Deleted,
	}
	if entry.Data != nil {
		record["data"] = entry.Data
	}
	return record
}

// --- Lectura de columnas ----------------------------------------------------------------
//
// Un registro recién creado trae valores de Go (int, string, bool) y uno leído del diario
// trae los de JSON (json.Number, string, bool). Estas funciones leen los dos.

// textOf lee una columna de texto. Devuelve vacío si es null o no existe.
func textOf(data map[string]any, name string) string {
	text, _ := data[name].(string)
	return text
}

// intOf lee una columna entera. Devuelve cero si es null o no existe.
func intOf(data map[string]any, name string) int64 {
	switch value := data[name].(type) {
	case int:
		return int64(value)
	case int64:
		return value
	case json.Number:
		number, _ := strconv.ParseInt(value.String(), 10, 64)
		return number
	case float64:
		return int64(value)
	}
	return 0
}

// boolOf lee una columna booleana.
func boolOf(data map[string]any, name string) bool {
	value, _ := data[name].(bool)
	return value
}

// moneyOf lee un importe con «scale» decimales y lo devuelve como entero. Un importe null o
// ilegible cuenta como cero.
func moneyOf(data map[string]any, name string, scale int) int64 {
	value, err := parseScaled(textOf(data, name), scale)
	if err != nil {
		return 0
	}
	return value
}
