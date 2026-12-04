package main

// Escritura de JSON con las claves en el orden en que se declaran. encoding/json ordena las
// claves de un mapa alfabéticamente; aquí se quiere el orden del contrato (las columnas en
// el orden de su tabla), y que el archivo salga idéntico en cada ejecución.

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// pair es una clave con su valor.
type pair struct {
	Key   string
	Value any
}

// object es un objeto JSON con sus claves en orden.
type object []pair

// encodeJSON escribe un valor como JSON con sangría de dos espacios y un salto de línea al
// final. Admite object, []any, textos, números enteros, booleanos y nil.
func encodeJSON(value any) []byte {
	var buffer bytes.Buffer
	writeJSON(&buffer, value, 0)
	buffer.WriteByte('\n')
	return buffer.Bytes()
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
	case []any:
		if len(typed) == 0 {
			buffer.WriteString("[]")
			return
		}
		// Las listas de valores simples van en un solo renglón; las de objetos, uno por renglón.
		simple := true
		for _, item := range typed {
			if _, isObject := item.(object); isObject {
				simple = false
			}
		}
		if simple {
			buffer.WriteByte('[')
			for position, item := range typed {
				if position > 0 {
					buffer.WriteString(", ")
				}
				writeJSON(buffer, item, depth)
			}
			buffer.WriteByte(']')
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
	case string:
		writeJSONString(buffer, typed)
	case int:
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
	// Encode agrega un salto de línea: se quita.
	if err := encoder.Encode(text); err != nil {
		panic(err)
	}
	buffer.Truncate(buffer.Len() - 1)
}
