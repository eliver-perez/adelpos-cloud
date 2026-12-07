package main

// Secciones 5 a 7 de vectors.json: decimales, sobres de lote y registros.

import (
	"encoding/json"
	"fmt"
	"strings"

	cloudcontract "adelpos.example/cloud-contract"
)

// Épocas fijas de los vectores. Tienen la forma de la época de AD-EL POS: un MD5 en hexadecimal.
const (
	epochOne   = "5f2b0f7c9a3d4e1b8c6a7d2e9f0a1b3c"
	epochTwo   = "0a9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d"
	epochThree = "c41d8e5a7b2f4093a6d1e8f7b0c9a2d4"
)

// batchBody arma el sobre de un lote. El batch_id sale de la etiqueta.
func batchBody(label string, epoch string, stream string, sequence int, history object, records ...any) object {
	var historyValue any
	if history != nil {
		historyValue = history
	}
	return object{
		{"schema_version", "1.0"},
		{"batch_id", fixedUUID("batch " + label)},
		{"data_epoch", epoch},
		{"stream", stream},
		{"sequence", sequence},
		{"created_at", "2026-12-01T17:59:00.000000Z"},
		{"app_version", "0.19.0"},
		{"pos_schema_version", 32},
		{"history", historyValue},
		{"records", records},
	}
}

// historyProgress arma el campo «history» de un lote de la carga inicial.
func historyProgress(total int, sent int, complete bool) object {
	return object{{"total_records", total}, {"sent_records", sent}, {"complete", complete}}
}

// record arma un registro con «data».
func record(typeName string, id string, version int, data map[string]any) object {
	return object{
		{"type", typeName}, {"id", id}, {"version", version}, {"deleted", false},
		{"data", orderedData(typeName, data)},
	}
}

// deletedRecord arma un registro borrado, sin «data».
func deletedRecord(typeName string, id string, version int) object {
	return object{{"type", typeName}, {"id", id}, {"version", version}, {"deleted", true}}
}

// roleID devuelve el UUID del rol número n de los escenarios.
func roleID(number int) string {
	return fixedUUID(fmt.Sprintf("role %d", number))
}

// roleRecord arma un registro del tipo «roles», el tipo que cambia más pequeño. Los
// escenarios lo usan para no llenar el archivo de columnas.
func roleRecord(number int, version int, name string) object {
	id := roleID(number)
	return record("roles", id, version, map[string]any{"id": id, "code": fmt.Sprintf("role_%d", number), "name": name})
}

// checkRecord pasa un registro por la validación de referencia.
func checkRecord(entry object) cloudcontract.Checked {
	var parsed struct {
		Type    string          `json:"type"`
		ID      string          `json:"id"`
		Version int64           `json:"version"`
		Deleted bool            `json:"deleted"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(compactJSON(entry), &parsed); err != nil {
		panic(err)
	}
	if string(parsed.Data) == "null" {
		parsed.Data = nil
	}
	return cloudcontract.CheckRecord(&cloudcontract.Record{
		Type: parsed.Type, ID: parsed.ID, Version: parsed.Version, Deleted: parsed.Deleted, Data: parsed.Data,
	})
}

// decimalCases arma la sección «decimal_cases». Cada caso dice su resultado esperado; el
// generador se detiene si el código de referencia no coincide.
func decimalCases() []any {
	type sample struct {
		name      string
		value     rawJSON
		precision int
		scale     int
		valid     bool
		note      string
	}
	samples := []sample{
		{"zero", `"0"`, 18, 2, true, "El cero."},
		{"one_decimal", `"12.5"`, 18, 2, true, "Menos decimales que la columna: vale lo mismo que 12.50."},
		{"two_decimals", `"12.50"`, 18, 2, true, "Los decimales exactos de la columna."},
		{"negative", `"-3.25"`, 18, 2, true, "Negativo."},
		{"four_decimals", `"0.0001"`, 19, 4, true, "Columna de 4 decimales (historial anterior)."},
		{"six_decimals", `"3200.000001"`, 20, 6, true, "Columna de 6 decimales (inventario)."},
		{"ten_decimals", `"0.1850000001"`, 24, 10, true, "Columna de 10 decimales (inventory_items.reference_cost)."},
		{"negative_zero", `"-0"`, 18, 2, true, "El cero negativo es cero."},
		{"largest_integer_part", `"9999999999999999.99"`, 18, 2, true, "numeric(18,2) admite 16 dígitos enteros."},
		{"exponent", `"1e3"`, 18, 2, false, "Sin exponente."},
		{"plus_sign", `"+1"`, 18, 2, false, "Sin signo +."},
		{"leading_zero", `"01"`, 18, 2, false, "Sin ceros a la izquierda."},
		{"point_without_decimals", `"1."`, 18, 2, false, "Si hay punto, debe haber decimales."},
		{"point_without_integer", `".5"`, 18, 2, false, "Debe haber parte entera."},
		{"json_number", `12.5`, 18, 2, false, "Un número JSON en lugar de texto: nunca punto flotante."},
		{"json_integer", `12`, 18, 2, false, "Un entero JSON tampoco: los decimales siempre van como texto."},
		{"json_number_from_to_jsonb", `12.50`, 18, 2, false, "Lo que escriben to_jsonb y row_to_json de PostgreSQL con una columna numeric: el número JSON 12.50. Debe ir como el texto \"12.50\"."},
		{"too_many_decimals", `"0.001"`, 18, 2, false, "Más decimales que la columna."},
		{"too_many_decimals_for_four", `"0.00001"`, 19, 4, false, "Más decimales que una columna de 4."},
		{"too_many_integer_digits", `"12345678901234567.00"`, 18, 2, false, "Más de 16 dígitos enteros en numeric(18,2)."},
		{"empty", `""`, 18, 2, false, "Vacío."},
		{"leading_space", `" 1"`, 18, 2, false, "Sin espacios."},
		{"thousands_separator", `"1,000.00"`, 18, 2, false, "Sin separador de miles."},
		{"decimal_comma", `"12,50"`, 18, 2, false, "El separador decimal es el punto."},
		{"double_minus", `"--1"`, 18, 2, false, "Un solo signo."},
		{"two_points", `"1.2.3"`, 18, 2, false, "Un solo punto."},
		{"not_a_number", `"NaN"`, 18, 2, false, "Solo dígitos."},
		{"hexadecimal", `"0x10"`, 18, 2, false, "Solo dígitos."},
		{"currency_symbol", `"$12.50"`, 18, 2, false, "Sin símbolo de moneda."},
	}
	var cases []any
	for _, current := range samples {
		// Solo un texto JSON puede ser un decimal válido.
		var text string
		isText := json.Unmarshal([]byte(current.value), &text) == nil
		valid := isText && cloudcontract.ValidDecimal(text, current.precision, current.scale)
		if valid != current.valid {
			panic("el caso de decimal " + current.name + " no coincide con el código de referencia")
		}
		entry := object{
			{"name", current.name},
			{"description", current.note},
			{"value", current.value},
			{"column", fmt.Sprintf("numeric(%d,%d)", current.precision, current.scale)},
			{"precision", current.precision},
			{"scale", current.scale},
			{"valid", valid},
		}
		if valid {
			entry = append(entry, pair{"normalized", cloudcontract.NormalizeDecimal(text, current.scale)})
		} else {
			entry = append(entry, pair{"normalized", nil})
		}
		cases = append(cases, entry)
	}
	return cases
}

// generatedRecord es la plantilla de los registros que se repiten en los casos de 0, 5000 y
// 5001 registros: un tipo desconocido, sin columnas.
var generatedRecord = object{{"type", "sample_rows"}, {"id", "row-0"}, {"version", 1}, {"deleted", false}, {"data", object{}}}

// expandGenerated arma la lista de registros de un caso «records_generated»: count copias de
// la plantilla, con los identificadores «row-1», «row-2»…
func expandGenerated(count int) []any {
	records := make([]any, count)
	for position := range records {
		records[position] = generatedRecord.with("id", fmt.Sprintf("row-%d", position+1))
	}
	return records
}

// envelopeCases arma la sección «batch_envelopes».
func envelopeCases() []any {
	valid := batchBody("sobre", epochOne, "live", 1, nil, roleRecord(1, 1, "Mesero"))
	history := batchBody("sobre-historial", epochOne, "history", 1, historyProgress(1950000, 5000, false),
		roleRecord(1, 1, "Mesero"))
	// withRecord devuelve el lote válido con su único registro cambiado.
	withRecord := func(change func(object) object) object {
		return valid.with("records", []any{change(roleRecord(1, 1, "Mesero"))})
	}

	type sample struct {
		name      string
		note      string
		body      object
		bodyText  string // para los casos que no se pueden escribir como objeto
		generated int    // si es mayor que cero, los registros se generan (records_generated)
		valid     bool
		field     string
	}
	samples := []sample{
		{name: "valid_live", note: "Un lote del flujo live.", body: valid, valid: true},
		{name: "valid_history", note: "Un lote de la carga inicial, con su avance.", body: history, valid: true},
		{name: "valid_without_history_field", note: "En live, history puede omitirse.", body: valid.without("history"), valid: true},
		{name: "valid_unknown_field", note: "Un campo desconocido en el sobre se ignora.", body: valid.with("future_field", "x"), valid: true},
		{name: "valid_minor_version", note: "Se acepta cualquier versión 1.x.", body: valid.with("schema_version", "1.1"), valid: true},
		{name: "valid_deleted_omitted", note: "deleted puede omitirse: vale false.",
			body: withRecord(func(entry object) object { return entry.without("deleted") }), valid: true},
		{name: "valid_5000_records", note: "El máximo de registros.", body: valid, generated: 5000, valid: true},

		{name: "missing_batch_id", note: "Falta un campo del sobre.", body: valid.without("batch_id"), field: "batch_id"},
		{name: "missing_schema_version", note: "Falta schema_version.", body: valid.without("schema_version"), field: "schema_version"},
		{name: "other_major_version", note: "Otra versión mayor.", body: valid.with("schema_version", "2.0"), field: "schema_version"},
		{name: "batch_id_uppercase", note: "Los UUID van en minúsculas.",
			body: valid.with("batch_id", strings.ToUpper(fixedUUID("batch sobre"))), field: "batch_id"},
		{name: "unknown_stream", note: "Un flujo que no existe.", body: valid.with("stream", "archive"), field: "stream"},
		{name: "history_missing_in_history_stream", note: "En el flujo history el campo history es obligatorio.",
			body: history.without("history"), field: "history"},
		{name: "history_null_in_history_stream", note: "Tampoco puede ser null.", body: history.with("history", nil), field: "history"},
		{name: "history_present_in_live_stream", note: "En el flujo live el campo history debe ser null.",
			body: valid.with("history", historyProgress(10, 10, true)), field: "history"},
		{name: "history_without_complete", note: "Al avance le falta complete.",
			body: history.with("history", object{{"total_records", 10}, {"sent_records", 5}}), field: "history.complete"},
		{name: "missing_data_epoch", note: "Falta la época.", body: valid.without("data_epoch"), field: "data_epoch"},
		{name: "data_epoch_with_space", note: "La época solo admite [A-Za-z0-9._:-].", body: valid.with("data_epoch", "epoca 1"), field: "data_epoch"},
		{name: "data_epoch_too_long", note: "La época tiene como máximo 128 caracteres.",
			body: valid.with("data_epoch", strings.Repeat("a", 129)), field: "data_epoch"},
		{name: "sequence_zero", note: "Las secuencias empiezan en 1.", body: valid.with("sequence", 0), field: "sequence"},
		{name: "sequence_as_text", note: "La secuencia es un número, no un texto.", body: valid.with("sequence", "1"), field: "sequence"},
		{name: "sequence_with_decimals", note: "La secuencia se escribe sin punto decimal.", body: valid.with("sequence", rawJSON("1.0")), field: "sequence"},
		{name: "created_at_with_offset", note: "Los instantes van en UTC, terminados en Z.",
			body: valid.with("created_at", "2026-12-01T11:59:00-06:00"), field: "created_at"},
		{name: "pos_schema_version_zero", note: "El número de esquema empieza en 1.", body: valid.with("pos_schema_version", 0), field: "pos_schema_version"},
		{name: "app_version_empty", note: "La versión de AD-EL POS no puede ir vacía.", body: valid.with("app_version", ""), field: "app_version"},
		{name: "zero_records", note: "Un lote trae al menos un registro.", body: valid.with("records", []any{}), field: "records"},
		{name: "5001_records", note: "Un lote trae como máximo 5000 registros.", body: valid, generated: 5001, field: "records"},
		{name: "records_not_a_list", note: "records debe ser una lista.", body: valid.with("records", object{}), field: "records"},
		{name: "version_zero", note: "Las versiones empiezan en 1.",
			body: withRecord(func(entry object) object { return entry.with("version", 0) }), field: "records[0].version"},
		{name: "version_with_decimals", note: "La versión es un entero.",
			body: withRecord(func(entry object) object { return entry.with("version", rawJSON("1.5")) }), field: "records[0].version"},
		{name: "version_as_text", note: "La versión es un número, no un texto.",
			body: withRecord(func(entry object) object { return entry.with("version", "1") }), field: "records[0].version"},
		{name: "id_with_slash", note: "El id solo admite [A-Za-z0-9._:-].",
			body: withRecord(func(entry object) object { return entry.with("id", "a/b") }), field: "records[0].id"},
		{name: "id_with_space", note: "El id no admite espacios.",
			body: withRecord(func(entry object) object { return entry.with("id", "a b") }), field: "records[0].id"},
		{name: "id_empty", note: "El id no puede ir vacío.",
			body: withRecord(func(entry object) object { return entry.with("id", "") }), field: "records[0].id"},
		{name: "id_too_long", note: "El id tiene como máximo 200 caracteres.",
			body: withRecord(func(entry object) object { return entry.with("id", strings.Repeat("a", 201)) }), field: "records[0].id"},
		{name: "type_uppercase", note: "El tipo va en minúsculas.",
			body: withRecord(func(entry object) object { return entry.with("type", "Roles") }), field: "records[0].type"},
		{name: "missing_type", note: "Al registro le falta el tipo.",
			body: withRecord(func(entry object) object { return entry.without("type") }), field: "records[0].type"},
		{name: "deleted_as_text", note: "deleted es true o false.",
			body: withRecord(func(entry object) object { return entry.with("deleted", "no") }), field: "records[0].deleted"},
		{name: "data_as_text", note: "data debe ser un objeto.",
			body: withRecord(func(entry object) object { return entry.with("data", "{}") }), field: "records[0].data"},
		{name: "record_not_an_object", note: "Cada registro debe ser un objeto.",
			body: valid.with("records", []any{"roles"}), field: "records[0]"},
		{name: "body_is_a_list", note: "El cuerpo debe ser un objeto.", bodyText: "[]", field: "(cuerpo)"},
		{name: "body_is_not_json", note: "El cuerpo debe ser JSON.", bodyText: "{\"schema_version\":", field: "(cuerpo)"},
	}

	var cases []any
	for _, current := range samples {
		entry := object{{"name", current.name}, {"description", current.note}}
		var body []byte
		switch {
		case current.bodyText != "":
			body = []byte(current.bodyText)
			entry = append(entry, pair{"body_text", current.bodyText})
		case current.generated > 0:
			body = compactJSON(current.body.with("records", expandGenerated(current.generated)))
			entry = append(entry,
				pair{"body", current.body.with("records", []any{})},
				pair{"records_generated", object{
					{"count", current.generated},
					{"template", generatedRecord},
					{"note", "Para no repetir miles de renglones: records son «count» copias de «template», con los id «row-1», «row-2»… en ese orden."},
				}},
			)
		default:
			body = compactJSON(current.body)
			entry = append(entry, pair{"body", current.body})
		}
		_, problem := cloudcontract.ParseBatch(body)
		if (problem == nil) != current.valid {
			panic("el caso de sobre " + current.name + " no coincide con el código de referencia")
		}
		entry = append(entry, pair{"valid", current.valid})
		if problem != nil {
			if problem.Field != current.field {
				panic("el caso de sobre " + current.name + " falló en «" + problem.Field + "» y se esperaba «" + current.field + "»")
			}
			entry = append(entry, pair{"http_status", 422}, pair{"error_code", cloudcontract.CodeInvalidBatch},
				pair{"field", problem.Field})
		}
		cases = append(cases, entry)
	}
	return cases
}

// recordCases arma la sección «record_cases».
func recordCases() []any {
	var cases []any

	// add agrega un caso. wantProblem vacío significa que el registro debe ser válido.
	// schemaValid dice si el JSON Schema del tipo, por sí solo, acepta «data»: true, false o
	// nil cuando el esquema no puede expresar la regla (o el tipo no tiene esquema). Devuelve
	// lo que dijo la validación de referencia, para los casos que comprueban algo más.
	add := func(name string, note string, entry object, wantProblem string, schemaValid any, showCanonical bool) cloudcontract.Checked {
		checked := checkRecord(entry)
		caseEntry := object{{"name", name}, {"description", note}, {"record", entry}}
		caseEntry = append(caseEntry, pair{"known_type", checked.Type != nil})
		if checked.Problem == nil {
			if wantProblem != "" {
				panic("el caso de registro " + name + " debía ir a cuarentena")
			}
			caseEntry = append(caseEntry, pair{"result", "valid"}, pair{"problem", nil}, pair{"column", nil})
			if checked.Canonical != nil {
				caseEntry = append(caseEntry, pair{"canonical_sha256", cloudcontract.SHA256Hex(checked.Canonical)})
				if showCanonical {
					caseEntry = append(caseEntry, pair{"canonical", string(checked.Canonical)})
				}
			}
		} else {
			if checked.Problem.Code != wantProblem {
				panic("el caso de registro " + name + " dio «" + checked.Problem.Code + "» y se esperaba «" + wantProblem + "»: " + checked.Problem.Message)
			}
			var column any
			if checked.Problem.Column != "" {
				column = checked.Problem.Column
			}
			caseEntry = append(caseEntry, pair{"result", "quarantine"}, pair{"problem", checked.Problem.Code},
				pair{"column", column})
		}
		// Las columnas excluidas que la nube descarta. La clave solo aparece cuando hay alguna.
		if len(checked.Dropped) > 0 {
			caseEntry = append(caseEntry, pair{"dropped_columns", checked.Dropped})
		}
		caseEntry = append(caseEntry, pair{"schema_valid", schemaValid})
		cases = append(cases, caseEntry)
		return checked
	}

	// Un ejemplo válido de cada tipo.
	for _, current := range examples() {
		add("valid_"+current.Type, "Ejemplo válido del tipo "+current.Type+".",
			record(current.Type, current.ID, 1, sampleOf(current.Type, current.Data)), "", true, false)
	}

	payment := exampleByType("payments")
	role := exampleByType("roles")
	user := exampleByType("users")
	open := exampleByType("open_accounts")
	checkpoint := exampleByType("ledger_checkpoint")
	// change devuelve el «data» de un ejemplo con cambios; un valor nil quita la columna.
	change := func(source example, changes map[string]any) map[string]any {
		data := map[string]any{}
		for name, value := range sampleOf(source.Type, source.Data) {
			data[name] = value
		}
		for name, value := range changes {
			if value == nil {
				delete(data, name)
			} else {
				data[name] = value
			}
		}
		return data
	}
	// rawData arma un registro con un «data» escrito tal cual, para valores que un mapa no
	// puede representar (null explícito, números con decimales).
	rawData := func(source example, version int, data map[string]any, raw map[string]rawJSON) object {
		ordered := orderedData(source.Type, data).(object)
		for name, value := range raw {
			ordered = ordered.with(name, value)
		}
		return object{{"type", source.Type}, {"id", source.ID}, {"version", version}, {"deleted", false}, {"data", ordered}}
	}

	// Registros válidos que muestran las reglas de aceptación.
	add("valid_decimal_one_decimal", "«12.5» y «12.50» son el mismo importe: los dos dan la misma forma canónica (comparar canonical_sha256 con el caso siguiente).",
		record("payments", payment.ID, 1, change(payment, map[string]any{"amount": "12.5", "tip": "0"})), "", true, true)
	add("valid_decimal_two_decimals", "El mismo registro con los decimales completos.",
		record("payments", payment.ID, 1, change(payment, map[string]any{"amount": "12.50", "tip": "0.00"})), "", true, true)
	add("valid_nullable_omitted", "Una columna que admite null puede omitirse.",
		record("roles", role.ID, 1, change(role, map[string]any{"code": nil})), "", true, true)
	add("valid_nullable_null", "Una columna que admite null puede venir en null: vale lo mismo que omitirla.",
		rawData(role, 1, change(role, map[string]any{"code": nil}), map[string]rawJSON{"code": "null"}), "", true, true)
	add("valid_unknown_column", "Una columna que la nube no conoce se acepta y se guarda.",
		record("roles", role.ID, 1, change(role, map[string]any{"badge_color": "#336699"})), "", true, true)
	add("valid_unknown_type", "Un tipo que la nube no conoce se acepta y se guarda sin validar.",
		record("loyalty_points", "cliente-0001", 1, map[string]any{"customer": "Carlos Pérez", "points": 120}), "", nil, true)
	add("valid_deleted_mutable", "Un registro borrado de un tipo que cambia, sin data.",
		deletedRecord("roles", role.ID, 2), "", nil, false)
	add("valid_instant_without_decimals", "Un instante sin decimales en los segundos.",
		record("payments", payment.ID, 1, change(payment, map[string]any{"created_at": "2026-12-01T18:10:40Z"})), "", true, false)
	add("valid_instant_nine_decimals", "Un instante con nueve decimales.",
		record("payments", payment.ID, 1, change(payment, map[string]any{"created_at": "2026-12-01T18:10:40.123456789Z"})), "", true, false)

	// Los tipos y los campos de la candidata 2.
	cancellation := exampleByType("unit_cancellation")
	itemVersion := exampleByType("restaurant_item_versions")
	shiftReport := exampleByType("cash_shift_reports")
	add("valid_unit_cancellation_without_the_new_fields", "Los ocho campos nuevos de unit_cancellation son opcionales: un registro sin ellos sigue siendo válido.",
		record("unit_cancellation", cancellation.ID, 1, change(cancellation, map[string]any{
			"event_id": nil, "item_id": nil, "version_id": nil, "quantity_before": nil, "table_id": nil, "table_name": nil,
		})), "", true, false)
	add("valid_unit_cancellation_in_a_table_union", "Una cancelación en una cuenta que estaba en una unión de mesas: trae también table_union_id y table_union_name.",
		record("unit_cancellation", cancellation.ID, 1, change(cancellation, map[string]any{
			"table_union_id": u("union-1"), "table_union_name": "Mesas 5 y 6",
		})), "", true, false)
	add("valid_item_version_three", "La tercera versión de una partida: data.version es 3 y la version del sobre sigue siendo 1, porque el tipo solo se agrega. Son dos datos distintos.",
		record("restaurant_item_versions", u("version-3"), 1, change(itemVersion, map[string]any{"id": u("version-3"), "version": 3})),
		"", true, false)
	add("item_version_with_the_envelope_version_of_its_data", "Confundir data.version con la version del sobre: un tipo que solo se agrega siempre lleva version 1 en el sobre.",
		record("restaurant_item_versions", u("version-3"), 3, change(itemVersion, map[string]any{"id": u("version-3"), "version": 3})),
		cloudcontract.ProblemAppendOnlyVersion, nil, false)
	add("valid_shift_report_after_another", "El segundo corte parcial de un turno cita al anterior en previous_report_id.",
		record("cash_shift_reports", u("report-partial-2"), 1, change(shiftReport, map[string]any{
			"id": u("report-partial-2"), "sequence": 2, "previous_report_id": shiftReport.ID,
			"covered_from": at("18:00:00"), "covered_to": at("21:00:00"), "created_at": at("21:00:04"),
		})), "", true, false)

	// Registros que van a cuarentena.
	add("missing_required_column", "Falta una columna obligatoria (amount).",
		record("payments", payment.ID, 1, change(payment, map[string]any{"amount": nil})), cloudcontract.ProblemMissingColumn, false, false)
	add("required_column_null", "Una columna obligatoria viene en null.",
		rawData(payment, 1, change(payment, map[string]any{"amount": nil}), map[string]rawJSON{"amount": "null"}),
		cloudcontract.ProblemMissingColumn, false, false)
	add("invalid_decimal_too_many_decimals", "Un importe con más decimales que su columna.",
		record("payments", payment.ID, 1, change(payment, map[string]any{"amount": "12.345"})), cloudcontract.ProblemInvalidValue, false, false)
	add("invalid_decimal_json_number", "Un importe como número JSON en lugar de texto: es lo que escriben to_jsonb y row_to_json de PostgreSQL con una columna numeric.",
		rawData(payment, 1, change(payment, nil), map[string]rawJSON{"amount": "170.00"}), cloudcontract.ProblemInvalidValue, false, false)
	add("invalid_decimal_exponent", "Un importe con exponente.",
		record("payments", payment.ID, 1, change(payment, map[string]any{"amount": "1.7e2"})), cloudcontract.ProblemInvalidValue, false, false)
	add("forbidden_column", "Una columna prohibida (password_hash en users): el registro no se guarda.",
		record("users", user.ID, 1, change(user, map[string]any{"password_hash": "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA"})),
		cloudcontract.ProblemForbiddenColumn, false, false)
	add("forbidden_column_in_unknown_type", "Las columnas prohibidas aplican también a los tipos desconocidos.",
		record("loyalty_points", "cliente-0001", 1, map[string]any{"customer": "Carlos Pérez", "api_token": "abc"}),
		cloudcontract.ProblemForbiddenColumn, nil, false)
	add("deleted_in_append_only", "deleted: true en un tipo que solo se agrega.",
		deletedRecord("payments", payment.ID, 1), cloudcontract.ProblemAppendOnlyDeleted, nil, false)
	add("version_two_in_append_only", "Un tipo que solo se agrega siempre lleva version 1.",
		record("payments", payment.ID, 2, change(payment, nil)), cloudcontract.ProblemAppendOnlyVersion, nil, false)
	add("id_does_not_match_data", "El id del registro no es el de su columna id.",
		record("payments", u("payment-2"), 1, change(payment, nil)), cloudcontract.ProblemIDMismatch, nil, false)
	add("composite_id_does_not_match_data", "El id de una llave compuesta no coincide con sus columnas.",
		record("inventory_stock", u("item-pastor")+":"+u("warehouse-2"), 1, change(exampleByType("inventory_stock"), nil)),
		cloudcontract.ProblemIDMismatch, nil, false)
	add("fixed_id_is_wrong", "El id de establishment siempre es «establishment».",
		record("establishment", "main", 1, change(exampleByType("establishment"), nil)), cloudcontract.ProblemIDMismatch, nil, false)
	add("uuid_uppercase", "Un UUID en mayúsculas.",
		record("payments", payment.ID, 1, change(payment, map[string]any{"account_id": strings.ToUpper(u("account-1001"))})),
		cloudcontract.ProblemInvalidValue, false, false)
	add("instant_with_offset", "Un instante con desplazamiento en lugar de UTC.",
		record("payments", payment.ID, 1, change(payment, map[string]any{"created_at": "2026-12-01T12:10:40-06:00"})),
		cloudcontract.ProblemInvalidValue, false, false)
	add("instant_with_zero_offset", "Un instante que termina en +00:00 en lugar de Z: es lo que escriben to_jsonb y row_to_json de PostgreSQL con una columna timestamptz.",
		record("payments", payment.ID, 1, change(payment, map[string]any{"created_at": "2026-12-01T18:10:40.125+00:00"})),
		cloudcontract.ProblemInvalidValue, false, false)
	add("instant_that_does_not_exist", "Una fecha que no existe (30 de febrero).",
		record("payments", payment.ID, 1, change(payment, map[string]any{"created_at": "2026-02-30T12:00:00Z"})),
		cloudcontract.ProblemInvalidValue, nil, false)
	add("integer_as_text", "Un entero como texto.",
		record("restaurant_tables", exampleByType("restaurant_tables").ID, 1, change(exampleByType("restaurant_tables"), map[string]any{"seats": "4"})),
		cloudcontract.ProblemInvalidValue, false, false)
	add("integer_with_decimals", "Un entero escrito con punto decimal.",
		rawData(exampleByType("restaurant_tables"), 1, change(exampleByType("restaurant_tables"), nil), map[string]rawJSON{"seats": "4.0"}),
		cloudcontract.ProblemInvalidValue, nil, false)
	add("integer_out_of_range", "Un entero que no cabe en una columna integer.",
		rawData(exampleByType("restaurant_tables"), 1, change(exampleByType("restaurant_tables"), nil), map[string]rawJSON{"seats": "2147483648"}),
		cloudcontract.ProblemInvalidValue, false, false)
	add("text_column_with_boolean", "Un booleano en una columna de texto.",
		record("roles", role.ID, 1, change(role, map[string]any{"name": true})), cloudcontract.ProblemInvalidValue, false, false)
	add("data_missing", "Un registro que no está borrado y no trae data.",
		object{{"type", "roles"}, {"id", role.ID}, {"version", 1}, {"deleted", false}}, cloudcontract.ProblemDataMissing, nil, false)
	add("null_character_in_text", "Un texto con el carácter nulo (\\u0000), que PostgreSQL no guarda.",
		record("roles", role.ID, 1, change(role, map[string]any{"name": "Mesero\x00"})), cloudcontract.ProblemUnsafeJSON, nil, false)
	add("nested_list_invalid_decimal", "Un importe inválido dentro de la lista de open_accounts.",
		record("open_accounts", "current", 1, map[string]any{
			"taken_at": open.Data["taken_at"],
			"accounts": []any{changeMap(open.Data["accounts"].([]any)[0].(map[string]any), "total", "265.001")},
		}), cloudcontract.ProblemInvalidValue, false, false)
	add("checkpoint_sum_as_number", "Una suma del corte de control como número JSON.",
		record("ledger_checkpoint", checkpoint.ID, 1, map[string]any{
			"taken_at": checkpoint.Data["taken_at"],
			"tables":   []any{object{{"table", "payments"}, {"rows", 1}, {"sums", object{{"amount", rawJSON("170.00")}}}}},
		}), cloudcontract.ProblemInvalidValue, false, false)
	add("checkpoint_id_is_not_a_uuid", "El id de un corte de control debe ser un UUID.",
		record("ledger_checkpoint", "corte-1", 1, change(checkpoint, nil)), cloudcontract.ProblemIDMismatch, nil, false)

	// Las columnas que el contrato excluye de un tipo (sección 8.6, versión 1.0.0): la nube
	// las descarta sin guardarlas y aplica el registro sin ellas. Con AD-EL POS no deberían
	// llegar nunca. Van al final para no mover los casos de la candidata 2.
	//
	// dropped agrega uno de esos casos y comprueba, contra la validación de referencia, qué
	// columnas se descartaron y que la forma canónica es la del registro sin ellas (same).
	dropped := func(name string, note string, entry object, same object, want ...string) {
		checked := add(name, note, entry, "", true, true)
		if strings.Join(checked.Dropped, ",") != strings.Join(want, ",") {
			panic(fmt.Sprintf("el caso de registro %s descartó %v y se esperaba %v", name, checked.Dropped, want))
		}
		if without := checkRecord(same); without.Problem != nil || without.Dropped != nil ||
			string(without.Canonical) != string(checked.Canonical) {
			panic("el caso de registro " + name + " no da la misma forma canónica que su registro sin columnas excluidas")
		}
	}
	plainItemVersion := record("restaurant_item_versions", itemVersion.ID, 1, change(itemVersion, nil))
	plainShiftReport := record("cash_shift_reports", shiftReport.ID, 1, change(shiftReport, nil))
	plainRole := record("roles", role.ID, 1, change(role, nil))
	dropped("excluded_column_request_is_dropped", "Una versión de partida que trae request, una columna que el contrato excluye de su tipo: el registro se aplica sin ella y la nube deja la alerta excluded_columns_dropped. Su forma canónica es la del caso valid_restaurant_item_versions (comparar canonical_sha256).",
		record("restaurant_item_versions", itemVersion.ID, 1, change(itemVersion, map[string]any{
			"request": map[string]any{"product_id": u("product-pastor"), "quantity": 1, "notes": "Sin cebolla"},
		})), plainItemVersion, "request")
	dropped("excluded_column_snapshot_is_dropped", "Un corte de caja que trae snapshot, el documento completo del corte, que el contrato excluye de su tipo: el registro se aplica sin él. Su forma canónica es la del caso valid_cash_shift_reports.",
		record("cash_shift_reports", shiftReport.ID, 1, change(shiftReport, map[string]any{
			"snapshot": map[string]any{"sales_total": "1250.00", "cash_expected": "830.00"},
		})), plainShiftReport, "snapshot")
	add("forbidden_column_wins_over_excluded", "Un usuario que trae una columna prohibida (password_hash) y otra que su tipo excluye (pin_set_at): gana la prohibida. El registro va a cuarentena y no se guarda nada de su contenido.",
		record("users", user.ID, 1, change(user, map[string]any{
			"password_hash": "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA", "pin_set_at": at("12:00:00"),
		})), cloudcontract.ProblemForbiddenColumn, false, false)
	dropped("unknown_column_next_to_an_excluded_one", "Un rol con una columna que la nube no conoce (badge_color) y otra que su tipo excluye (reserved): la desconocida se guarda y la excluida no. Su forma canónica es la del caso valid_unknown_column.",
		record("roles", role.ID, 1, change(role, map[string]any{"badge_color": "#336699", "reserved": false})),
		record("roles", role.ID, 1, change(role, map[string]any{"badge_color": "#336699"})), "reserved")
	nested := add("excluded_name_inside_quote_line_is_kept", "Una versión de partida cuyo quote_line trae, por dentro, claves que se llaman como columnas excluidas (request, tax_rate): no se tocan. La regla solo mira las claves de primer nivel de data.",
		record("restaurant_item_versions", itemVersion.ID, 1, change(itemVersion, map[string]any{
			"quote_line": map[string]any{
				"name": "Tacos al pastor (orden)", "total": "85.00", "tax_rate": "16.00",
				"request": map[string]any{"notes": "Sin cebolla"},
			},
		})), "", true, true)
	if nested.Dropped != nil || !strings.Contains(string(nested.Canonical), `"request":{"notes":"Sin cebolla"}`) {
		panic("el caso excluded_name_inside_quote_line_is_kept debía conservar lo de dentro de quote_line")
	}
	dropped("same_record_with_an_excluded_column", "El mismo rol del caso valid_roles, con la misma versión y una columna que su tipo excluye (created_at). La forma canónica es la misma (comparar canonical_sha256): si la nube ya tenía el registro, no cambia nada y no se crea la alerta record_changed_same_version.",
		record("roles", role.ID, 1, change(role, map[string]any{"created_at": at("12:00:00")})), plainRole, "created_at")
	return cases
}

// changeMap devuelve una copia de un mapa con una clave cambiada.
func changeMap(source map[string]any, name string, value any) map[string]any {
	result := map[string]any{}
	for key, current := range source {
		result[key] = current
	}
	result[name] = value
	return result
}

// clockCases arma la sección «clock_cases».
func clockCases() []any {
	type sample struct {
		name    string
		note    string
		posTime string
		skew    int64
		warning bool
	}
	const serverTime = "2026-12-01T18:00:00.000000Z"
	samples := []sample{
		{"same_time", "Sin diferencia.", "2026-12-01T18:00:00.000000Z", 0, false},
		{"twelve_seconds_behind", "El punto de venta va 12 segundos atrasado.", "2026-12-01T17:59:48.000000Z", -12, false},
		{"fraction_is_truncated", "La fracción de segundo se descarta: 1.9 s de adelanto es 1.", "2026-12-01T18:00:01.900000Z", 1, false},
		{"negative_fraction_is_truncated", "También hacia cero en negativo: −1.9 s es −1.", "2026-12-01T17:59:58.100000Z", -1, false},
		{"just_under_one_day_ahead", "23 h 59 min 59 s adelantado: sin aviso.", "2026-12-02T17:59:59.000000Z", 86399, false},
		{"exactly_one_day_ahead", "Exactamente 24 h: todavía sin aviso (el aviso es al pasar del umbral).", "2026-12-02T18:00:00.000000Z", 86400, false},
		{"one_day_and_one_second_ahead", "24 h y 1 s adelantado: aviso.", "2026-12-02T18:00:01.000000Z", 86401, true},
		{"just_under_one_day_behind", "23 h 59 min 59 s atrasado: sin aviso.", "2026-11-30T18:00:01.000000Z", -86399, false},
		{"one_day_and_one_second_behind", "24 h y 1 s atrasado: aviso.", "2026-11-30T17:59:59.000000Z", -86401, true},
		{"two_days_ahead", "Dos días adelantado: aviso.", "2026-12-03T18:00:00.000000Z", 172800, true},
		{"one_year_behind", "El reloj se quedó en el año anterior: aviso.", "2025-12-01T18:00:00.000000Z", -31536000, true},
	}
	server, _ := cloudcontract.ParseInstant(serverTime)
	var cases []any
	for _, current := range samples {
		pos, ok := cloudcontract.ParseInstant(current.posTime)
		if !ok {
			panic("instante inválido en el caso de reloj " + current.name)
		}
		skew, warning := cloudcontract.ClockSkew(pos, server, cloudcontract.DefaultClockWarningSeconds)
		if skew != current.skew || warning != current.warning {
			panic("el caso de reloj " + current.name + " no coincide con el código de referencia")
		}
		cases = append(cases, object{
			{"name", current.name},
			{"description", current.note},
			{"pos_time", current.posTime},
			{"server_time", serverTime},
			{"threshold_seconds", cloudcontract.DefaultClockWarningSeconds},
			{"skew_seconds", skew},
			{"warning", warning},
		})
	}
	return cases
}
