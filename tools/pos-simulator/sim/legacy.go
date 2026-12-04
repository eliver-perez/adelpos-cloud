package sim

import (
	"fmt"
	"math/rand/v2"
	"time"

	cloudcontract "adelpos.example/cloud-contract"
)

// El historial del sistema anterior: las ventas que AD-EL POS importó de otro programa
// (tablas legacy_*). Son muchas filas que nunca cambian, así que el simulador no las guarda:
// las calcula siempre igual a partir de una semilla y del número de la venta. Sus importes
// tienen cuatro decimales, como el tipo MONEY del sistema anterior.

// legacyScale son los decimales de los importes del historial anterior.
const legacyScale = 4

// LegacyState describe el historial del sistema anterior de la base simulada.
type LegacyState struct {
	// BatchID es el lote de importación (legacy_import_batches.id).
	BatchID string `json:"batch_id"`
	// Seed es la semilla de la que salen todas sus filas.
	Seed uint64 `json:"seed"`
	// Sales es cuántas ventas tiene.
	Sales int `json:"sales"`
	// FirstAt es la fecha de la primera venta e IntervalSeconds los segundos entre ventas.
	FirstAt         string `json:"first_at"`
	IntervalSeconds int64  `json:"interval_seconds"`
	// Records es el total de filas legacy_* (sin contar el lote de importación).
	Records int64 `json:"records"`
	// Los totales de los cortes de control: renglones del libro y pagos, con sus sumas en
	// diezmilésimos.
	RecognitionRows int64 `json:"recognition_rows"`
	RecognitionNet  int64 `json:"recognition_net"`
	RecognitionTax  int64 `json:"recognition_tax"`
	PaymentRows     int64 `json:"payment_rows"`
	PaymentAmount   int64 `json:"payment_amount"`
}

// legacyProducts son los productos del sistema anterior. Los precios están en diezmilésimos
// y ya incluyen el IVA.
var legacyProducts = []struct {
	ID         int
	Name       string
	CategoryID int
	Category   string
	Price      int64
}{
	{101, "Tacos dorados", 10, "Antojitos", 650000},
	{102, "Quesadilla de flor", 10, "Antojitos", 485000},
	{103, "Pozole rojo", 11, "Caldos", 1150000},
	{104, "Caldo tlalpeño", 11, "Caldos", 985000},
	{105, "Milanesa con papas", 12, "Platillos", 1675000},
	{106, "Enchiladas suizas", 12, "Platillos", 1395000},
	{107, "Agua de jamaica", 13, "Bebidas", 329900},
	{108, "Refresco", 13, "Bebidas", 300000},
	{109, "Cerveza", 13, "Bebidas", 500000},
	{110, "Arroz con leche", 14, "Postres", 455000},
}

// legacyMethods son las formas de pago del sistema anterior.
var legacyMethods = []struct {
	ID     int
	Method string
	Name   string
}{{1, "cash", "Efectivo"}, {2, "card", "Tarjeta"}, {3, "other", "Vales"}}

// newLegacy crea el historial anterior: su lote de importación en la base y los totales de
// sus filas. Las ventas terminan el día anterior a la «instalación» de AD-EL POS.
func newLegacy(base *Base, rng *rand.Rand, sales int, installedAt time.Time) *LegacyState {
	const interval = 20 * time.Minute
	first := installedAt.Add(-time.Duration(sales)*interval - 24*time.Hour)
	legacy := &LegacyState{
		BatchID: newUUID(rng), Seed: rng.Uint64(), Sales: sales,
		FirstAt: instant(first), IntervalSeconds: int64(interval / time.Second),
	}
	counts := map[string]int64{}
	for index := 0; index < sales; index++ {
		for _, record := range legacy.saleRecords(index) {
			legacy.Records++
			recordType := record["type"].(string)
			counts[recordType]++
			data := record["data"].(map[string]any)
			switch recordType {
			case "legacy_sales_recognitions":
				legacy.RecognitionRows++
				legacy.RecognitionNet += moneyOf(data, "net", legacyScale)
				legacy.RecognitionTax += moneyOf(data, "tax", legacyScale)
			case "legacy_payments":
				legacy.PaymentRows++
				legacy.PaymentAmount += moneyOf(data, "amount", legacyScale)
			}
		}
	}

	// El lote de importación sí vive en la base: es el único registro del historial que
	// cambia (su estado).
	importedAt := instant(installedAt)
	countsJSON := map[string]any{}
	for recordType, count := range counts {
		countsJSON[recordType] = count
	}
	var firstSale, lastSale any
	if sales > 0 {
		firstSale = legacy.FirstAt
		lastSale = instant(first.Add(time.Duration(sales-1) * interval))
	}
	base.Put("legacy_import_batches", legacy.BatchID, map[string]any{
		"id": legacy.BatchID, "status": "completed", "format_version": 1,
		"backup_taken_at": instant(installedAt.Add(-2 * time.Hour)), "timezone": timezoneName,
		"started_at": instant(installedAt.Add(-30 * time.Minute)), "completed_at": importedAt, "replaced_at": nil,
		"replaced_by": nil, "sales_first_at": firstSale, "sales_last_at": lastSale, "counts": countsJSON, "has_differences": false,
	})
	return legacy
}

// legacyRecord arma un registro del historial anterior con la forma del contrato. Estos
// tipos solo se agregan, así que su versión es siempre 1.
func legacyRecord(recordType string, id string, data map[string]any) map[string]any {
	normalizeColumns(cloudcontract.LookupRecordType(recordType).Columns, data)
	return map[string]any{"type": recordType, "id": id, "version": 1, "deleted": false, "data": data}
}

// money escribe un importe del historial anterior.
func money(value int64) string {
	return formatScaled(value, legacyScale)
}

// saleRecords devuelve todas las filas de una venta del historial anterior: la venta, sus
// renglones, su pago, sus renglones del libro y, según el caso, su cancelación o su
// descuento. De vez en cuando agrega filas de turnos de caja, retiros, gastos, complementos
// y cambios de cantidad. Para un mismo número de venta el resultado es siempre idéntico.
func (legacy *LegacyState) saleRecords(index int) []map[string]any {
	rng := rand.New(rand.NewPCG(legacy.Seed, uint64(index)+1))
	batch := legacy.BatchID
	id := func(number int) string { return fmt.Sprintf("%s:%d", batch, number) }
	first, _ := cloudcontract.ParseInstant(legacy.FirstAt)
	openedAt := first.Add(time.Duration(int64(index)*legacy.IntervalSeconds) * time.Second)
	recognizedAt := openedAt.Add(45 * time.Minute)

	saleID := index + 1
	folio := fmt.Sprintf("A-%06d", saleID)
	cancelled := index%97 == 50
	shiftID := index/250 + 1
	mode, tableName, legacyTable := "dine_in", any(fmt.Sprintf("Mesa %d", index%12+1)), any(index%12+1)
	if index%6 == 0 {
		mode, tableName, legacyTable = "takeaway", nil, nil
	}
	status, saleStatus := "paid", "paid"
	if cancelled {
		status, saleStatus = "cancelled", "cancelled"
	}

	// Los renglones: de uno a tres productos, cada uno con su cantidad.
	type line struct {
		id, quantity         int
		product              int
		subtotal, tax, total int64
	}
	lines := make([]line, 1+rng.IntN(3))
	var subtotal, tax, total int64
	for position := range lines {
		product := rng.IntN(len(legacyProducts))
		quantity := 1 + rng.IntN(3)
		lineTotal := legacyProducts[product].Price * int64(quantity)
		lineBase, lineTax := splitTax(lineTotal, generalTaxRate)
		lines[position] = line{id: index*4 + position + 1, quantity: quantity, product: product, subtotal: lineBase, tax: lineTax, total: lineTotal}
		subtotal, tax, total = subtotal+lineBase, tax+lineTax, total+lineTotal
	}
	var discount, charge int64
	chargeConcept := ""
	if !cancelled && index%25 == 7 {
		discount = roundDiv(total*10, 100)
	}
	if !cancelled && mode == "takeaway" && index%12 == 0 {
		charge, chargeConcept = 300000, "Envío a domicilio"
	}
	due := total + charge - discount
	method := legacyMethods[index%len(legacyMethods)]

	var records []map[string]any
	sale := map[string]any{
		"batch_id": batch, "legacy_id": saleID, "folio": folio, "status": status, "opened_at": instant(openedAt),
		"recognized_at": nil, "last_payment_at": nil, "cancelled_at": nil, "mode": mode,
		"legacy_table_id": legacyTable, "table_id": nil, "table_name": tableName, "area_id": nil, "area_name": nil,
		"legacy_register_id": 1, "register_name": "Caja", "legacy_cashier_id": 7, "cashier_user_id": nil,
		"cashier_name": "Cajero del sistema anterior", "legacy_shift_id": shiftID, "account_name": folio,
		"subtotal": money(subtotal), "tax": money(tax), "total": money(total), "amount_paid": nil,
		"paid_flag": 0, "in_table_flag": 0, "invoiced_flag": 0, "cancelled_flag": 0,
		"charge_concept": chargeConcept, "charge_amount": nil, "discount_amount": money(discount),
		"amount_due": money(due), "lines_amount": money(total), "lines_count": len(lines),
		"payments_amount": "0", "payments_count": 0, "tax_estimated": false, "flags": []any{}, "note": "",
	}
	if charge > 0 {
		sale["charge_amount"] = money(charge)
	}
	if cancelled {
		sale["cancelled_at"], sale["cancelled_flag"] = instant(openedAt.Add(15*time.Minute)), 1
	} else {
		sale["recognized_at"], sale["last_payment_at"] = instant(recognizedAt), instant(recognizedAt)
		sale["amount_paid"], sale["paid_flag"] = money(due), 1
		sale["payments_amount"], sale["payments_count"] = money(due), 1
	}
	records = append(records, legacyRecord("legacy_sales", id(saleID), sale))

	for _, current := range lines {
		product := legacyProducts[current.product]
		records = append(records, legacyRecord("legacy_sale_lines", id(current.id), map[string]any{
			"batch_id": batch, "legacy_id": current.id, "legacy_sale_id": saleID, "legacy_product_id": product.ID,
			"product_id": nil, "product_code": fmt.Sprintf("P%d", product.ID), "product_name": product.Name,
			"legacy_category_id": product.CategoryID, "category_id": nil, "category_name": product.Category,
			"quantity": fmt.Sprintf("%d", current.quantity), "original_quantity": nil,
			"subtotal": money(current.subtotal), "tax": money(current.tax), "total": money(current.total),
			"tax_rate": generalTaxRate, "tax_estimated": false, "complements_count": 0,
			"complements_subtotal": "0", "complements_tax": "0", "complements_total": "0", "notes": "", "flags": []any{},
		}))
	}

	if cancelled {
		records = append(records, legacyRecord("legacy_cancellations", id(saleID), map[string]any{
			"batch_id": batch, "legacy_id": saleID, "legacy_sale_id": saleID, "legacy_authorized_by": 2,
			"authorized_user_id": nil, "authorized_name": "Gerente del sistema anterior",
			"cancelled_at": instant(openedAt.Add(15 * time.Minute)),
		}))
	} else {
		records = append(records, legacyRecord("legacy_payments", id(saleID), map[string]any{
			"batch_id": batch, "legacy_id": saleID, "legacy_sale_id": saleID, "legacy_method_id": method.ID,
			"method": method.Method, "method_name": method.Name, "reference": "", "amount": money(due),
			"legacy_received_by": 7, "received_user_id": nil, "received_name": "Cajero del sistema anterior",
			"paid_at": instant(recognizedAt), "legacy_shift_id": shiftID, "sale_status": saleStatus, "flags": []any{},
		}))

		// El libro de ventas del historial: un renglón por producto y, si hubo, uno por el
		// descuento y otro por el cargo. net = gross − discount + charge y base + tax = net.
		sequence := index * 8
		entry := func(kind string, current *line, gross int64, entryDiscount int64, entryCharge int64, concept any) {
			sequence++
			net := gross - entryDiscount + entryCharge
			base, entryTax := splitTax(net, generalTaxRate)
			data := map[string]any{
				"sequence": sequence, "batch_id": batch, "entry_kind": kind, "legacy_sale_id": saleID, "sale_folio": folio,
				"legacy_line_id": nil, "recognized_at": instant(recognizedAt), "opened_at": instant(openedAt), "mode": mode,
				"legacy_table_id": legacyTable, "table_id": nil, "table_name": tableName, "area_id": nil, "area_name": nil,
				"legacy_register_id": 1, "register_name": "Caja", "legacy_shift_id": shiftID, "legacy_cashier_id": 7,
				"responsible_user_id": nil, "responsible_name": "Cajero del sistema anterior",
				"legacy_product_id": nil, "product_id": nil, "product_code": nil, "product_name": nil,
				"legacy_category_id": nil, "category_id": nil, "category_name": nil, "concept": concept,
				"tax_rate": generalTaxRate, "tax_estimated": false, "quantity": "0", "gross": money(gross),
				"discount": money(entryDiscount), "charge": money(entryCharge), "net": money(net),
				"base": money(base), "tax": money(entryTax),
			}
			if current != nil {
				product := legacyProducts[current.product]
				// El renglón de un producto conserva el desglose de IVA de su renglón de venta.
				data["legacy_line_id"], data["quantity"] = current.id, fmt.Sprintf("%d", current.quantity)
				data["base"], data["tax"] = money(current.subtotal), money(current.tax)
				data["legacy_product_id"], data["product_code"], data["product_name"] = product.ID, fmt.Sprintf("P%d", product.ID), product.Name
				data["legacy_category_id"], data["category_name"] = product.CategoryID, product.Category
			}
			records = append(records, legacyRecord("legacy_sales_recognitions", id(sequence), data))
		}
		for position := range lines {
			entry("line", &lines[position], lines[position].total, 0, 0, nil)
		}
		if discount > 0 {
			entry("discount", nil, 0, discount, 0, "Promoción del 10 %")
			records = append(records, legacyRecord("legacy_discounts", id(saleID), map[string]any{
				"batch_id": batch, "position": saleID, "legacy_sale_id": saleID, "legacy_type_id": 1,
				"type_name": "Promoción", "description": "Promoción del 10 %", "amount": money(discount), "flags": []any{},
			}))
		}
		if charge > 0 {
			entry("charge", nil, 0, 0, charge, chargeConcept)
		}
	}

	// Cada 250 ventas, un turno de caja del sistema anterior con un retiro y un gasto.
	if index%250 == 0 {
		closedAt := openedAt.Add(10 * time.Hour)
		records = append(records,
			legacyRecord("legacy_cash_shifts", id(shiftID), map[string]any{
				"batch_id": batch, "legacy_id": shiftID, "legacy_register_id": 1, "register_name": "Caja",
				"legacy_cashier_id": 7, "cashier_user_id": nil, "cashier_name": "Cajero del sistema anterior",
				"status": "closed", "legacy_status": "C", "opening_cash": "1500", "closing_cash": "9840.5",
				"sales_amount": "9340.5", "withdrawals_amount": "1000", "difference": "0", "legacy_authorized_by": 2,
				"authorized_user_id": nil, "authorized_name": "Gerente del sistema anterior",
				"opened_at": instant(openedAt), "closed_at": instant(closedAt), "flags": []any{},
			}),
			legacyRecord("legacy_cash_withdrawals", id(shiftID), map[string]any{
				"batch_id": batch, "legacy_id": shiftID, "legacy_shift_id": shiftID, "amount": "1000",
				"reason": "Retiro a resguardo", "withdrawn_at": instant(openedAt.Add(6 * time.Hour)),
				"legacy_authorized_by": 2, "authorized_user_id": nil, "authorized_name": "Gerente del sistema anterior",
				"flags": []any{},
			}),
			legacyRecord("legacy_cash_expenses", id(shiftID), map[string]any{
				"batch_id": batch, "position": shiftID, "legacy_shift_id": shiftID, "amount": "185.5",
				"spent_at": instant(openedAt.Add(4 * time.Hour)), "legacy_authorized_by": 2,
				"authorized_user_id": nil, "authorized_name": "Gerente del sistema anterior", "flags": []any{},
			}))
	}
	// Cada 300 ventas, un complemento y un cambio de cantidad en el primer renglón.
	if index%300 == 10 {
		position := index/300 + 1
		complementBase, complementTax := splitTax(150000, generalTaxRate)
		records = append(records,
			legacyRecord("legacy_line_complements", id(position), map[string]any{
				"batch_id": batch, "position": position, "legacy_line_id": lines[0].id, "legacy_sale_id": saleID,
				"legacy_complement_id": 31, "complement_id": nil, "complement_name": "Queso extra",
				"included": "0", "requested": "1", "subtotal": money(complementBase), "tax": money(complementTax),
				"total": money(150000), "tax_estimated": false, "flags": []any{},
			}),
			legacyRecord("legacy_quantity_changes", id(position), map[string]any{
				"batch_id": batch, "position": position, "legacy_line_id": lines[0].id, "legacy_sale_id": saleID,
				"original_quantity": fmt.Sprintf("%d", lines[0].quantity+1), "new_quantity": fmt.Sprintf("%d", lines[0].quantity),
				"legacy_authorized_by": 2, "authorized_user_id": nil, "authorized_name": "Gerente del sistema anterior",
				"changed_at": instant(openedAt.Add(5 * time.Minute)),
			}))
	}
	return records
}
