package cloudcontract

// Datos de muestra para pruebas y simuladores. No son parte de las reglas del contrato.

// SampleUUID es el UUID que SampleData pone en las columnas uuid obligatorias.
const SampleUUID = "00000000-0000-4000-8000-000000000000"

// SampleInstant es el instante que SampleData pone en las columnas timestamptz obligatorias.
const SampleInstant = "2026-01-01T00:00:00Z"

// SampleData arma un «data» mínimo y válido para un tipo de registro: cada columna
// obligatoria con un valor neutro según su tipo, y después los valores de overrides, que
// reemplazan o agregan columnas. Las columnas que admiten null no se incluyen, salvo que
// vengan en overrides.
//
// Sirve para escribir pruebas y simuladores sin listar las decenas de columnas de cada
// tabla. El resultado cumple el esquema, pero no pretende tener sentido de negocio: quien lo
// usa pone en overrides los valores que le importan (identificadores, importes, fechas).
func SampleData(recordType *RecordType, overrides map[string]any) map[string]any {
	data := sampleObject(recordType.Columns)
	for name, value := range overrides {
		data[name] = value
	}
	return data
}

// sampleObject arma un objeto con las columnas obligatorias de una lista.
func sampleObject(columns []Column) map[string]any {
	data := make(map[string]any, len(columns))
	for position := range columns {
		column := &columns[position]
		if column.Nullable {
			continue
		}
		data[column.Name] = sampleValue(column)
	}
	return data
}

// sampleValue devuelve el valor neutro de una columna según su tipo.
func sampleValue(column *Column) any {
	switch column.Kind {
	case KindUUID:
		return SampleUUID
	case KindText:
		return ""
	case KindInteger, KindBigint, KindSmallint:
		return 0
	case KindNumeric:
		return NormalizeDecimal("0", column.Scale)
	case KindBoolean:
		return false
	case KindTimestamp:
		return SampleInstant
	case KindDate:
		return "2026-01-01"
	case KindTime:
		return "00:00:00"
	case KindJSON:
		return map[string]any{}
	case KindTextArray:
		return []any{}
	case KindObjectList:
		return []any{}
	case KindDecimalMap:
		return map[string]any{}
	}
	return nil
}
