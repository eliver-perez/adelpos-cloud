package main

// Escritura de JSON con las claves en el orden en que se declaran, para que vectors.json
// salga idéntico en cada ejecución y se lea en un orden lógico.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
)

// pair es una clave con su valor.
type pair struct {
	Key   string
	Value any
}

// object es un objeto JSON con sus claves en orden.
type object []pair

// rawJSON es un valor JSON ya escrito, que se copia tal cual (por ejemplo, un número con
// decimales que no debe pasar por punto flotante).
type rawJSON string

// with devuelve una copia del objeto con una clave agregada o reemplazada.
func (source object) with(key string, value any) object {
	result := make(object, 0, len(source)+1)
	replaced := false
	for _, entry := range source {
		if entry.Key == key {
			result = append(result, pair{key, value})
			replaced = true
		} else {
			result = append(result, entry)
		}
	}
	if !replaced {
		result = append(result, pair{key, value})
	}
	return result
}

// without devuelve una copia del objeto sin una clave.
func (source object) without(key string) object {
	result := make(object, 0, len(source))
	for _, entry := range source {
		if entry.Key != key {
			result = append(result, entry)
		}
	}
	return result
}

// encodeJSON escribe un valor como JSON con sangría de dos espacios y un salto de línea final.
func encodeJSON(value any) []byte {
	var buffer bytes.Buffer
	writeJSON(&buffer, value, 0)
	buffer.WriteByte('\n')
	return buffer.Bytes()
}

// compactJSON escribe un valor como JSON en un solo renglón, sin espacios. Es el cuerpo
// exacto de las peticiones de los vectores.
func compactJSON(value any) []byte {
	var compact bytes.Buffer
	if err := json.Compact(&compact, encodeJSON(value)); err != nil {
		panic(err)
	}
	return compact.Bytes()
}

// writeJSON es la parte recursiva de encodeJSON.
func writeJSON(buffer *bytes.Buffer, value any, depth int) {
	indent := func(level int) {
		for count := 0; count < level; count++ {
			buffer.WriteString("  ")
		}
	}
	switch typed := value.(type) {
	case object:
		if len(typed) == 0 {
			buffer.WriteString("{}")
			return
		}
		buffer.WriteString("{\n")
		for position, entry := range typed {
			indent(depth + 1)
			writeJSONString(buffer, entry.Key)
			buffer.WriteString(": ")
			writeJSON(buffer, entry.Value, depth+1)
			if position < len(typed)-1 {
				buffer.WriteByte(',')
			}
			buffer.WriteByte('\n')
		}
		indent(depth)
		buffer.WriteByte('}')
	case map[string]any:
		// Un mapa común se escribe con sus claves en orden alfabético.
		names := make([]string, 0, len(typed))
		for name := range typed {
			names = append(names, name)
		}
		sort.Strings(names)
		ordered := make(object, 0, len(names))
		for _, name := range names {
			ordered = append(ordered, pair{name, typed[name]})
		}
		writeJSON(buffer, ordered, depth)
	case []any:
		if len(typed) == 0 {
			buffer.WriteString("[]")
			return
		}
		buffer.WriteString("[\n")
		for position, item := range typed {
			indent(depth + 1)
			writeJSON(buffer, item, depth+1)
			if position < len(typed)-1 {
				buffer.WriteByte(',')
			}
			buffer.WriteByte('\n')
		}
		indent(depth)
		buffer.WriteByte(']')
	case []string:
		items := make([]any, len(typed))
		for position, item := range typed {
			items[position] = item
		}
		writeJSON(buffer, items, depth)
	case string:
		writeJSONString(buffer, typed)
	case rawJSON:
		buffer.WriteString(string(typed))
	case int:
		fmt.Fprintf(buffer, "%d", typed)
	case int64:
		fmt.Fprintf(buffer, "%d", typed)
	case bool:
		fmt.Fprintf(buffer, "%t", typed)
	case nil:
		buffer.WriteString("null")
	default:
		panic(fmt.Sprintf("tipo sin soporte al escribir JSON: %T", value))
	}
}

// writeJSONString escribe un texto como cadena JSON, sin escapar «<», «>» ni «&».
func writeJSONString(buffer *bytes.Buffer, text string) {
	encoder := json.NewEncoder(buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(text); err != nil {
		panic(err)
	}
	// Encode agrega un salto de línea: se quita.
	buffer.Truncate(buffer.Len() - 1)
}
