package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"time"
)

// La operación inventada del restaurante: turnos de caja, cuentas, cobros, descuentos,
// cortesías y cancelaciones. Cada función hace lo que haría AD-EL POS en una transacción y
// deja en el diario los mismos registros que AD-EL POS dejaría en sus tablas.

// openAccountType es la tabla interna con las cuentas abiertas y sus unidades. No se envía:
// en AD-EL POS son las tablas de la captura (partidas, versiones y unidades).
const openAccountType = internalPrefix + "open_account"

// openingFloat es el fondo con que abre cada turno, en centavos.
const openingFloat = 150000

// Unit es una unidad (una pieza) de una cuenta. De ella sale un renglón del libro de ventas.
// Las unidades de una misma partida comparten ItemID y VersionID.
type Unit struct {
	ID string `json:"id"`
	// ItemID es la partida de la unidad. Una cuenta guardada por una versión anterior del
	// simulador no lo trae.
	ItemID    string `json:"item_id,omitempty"`
	VersionID string `json:"version_id"`
	OrderID   string `json:"order_id"`
	// Product es una copia del producto al capturarlo: el libro guarda sus datos de ese momento.
	Product     Product `json:"product"`
	VariantID   string  `json:"variant_id,omitempty"`
	VariantName string  `json:"variant_name,omitempty"`
	// Price es el precio de la unidad y Promotion la promoción del catálogo, en centavos.
	Price     int64 `json:"price"`
	Promotion int64 `json:"promotion"`
	// Cancelled marca una unidad cancelada, y Released si ya se había liberado a cocina.
	Cancelled bool `json:"cancelled"`
	Released  bool `json:"released"`
}

// net es el importe de la unidad ya con su promoción.
func (unit *Unit) net() int64 {
	return unit.Price - unit.Promotion
}

// Share es la parte de un descuento por partidas que le toca a una unidad.
type Share struct {
	// Unit es la posición de la unidad en la cuenta.
	Unit   int   `json:"unit"`
	Amount int64 `json:"amount"`
}

// Adjustment es un descuento, una cortesía o un cargo de una cuenta.
type Adjustment struct {
	ID string `json:"id"`
	// Kind es «discount» o «charge», y Scope «account» (general) o «items» (por partidas).
	Kind     string `json:"kind"`
	Scope    string `json:"scope"`
	Courtesy bool   `json:"courtesy"`
	Amount   int64  `json:"amount"`
	// TaxRate es la tasa de IVA de un cargo.
	TaxRate      int64  `json:"tax_rate"`
	Concept      string `json:"concept"`
	ReasonID     string `json:"reason_id,omitempty"`
	ReasonName   string `json:"reason_name,omitempty"`
	ActorID      string `json:"actor_id"`
	AuthorizedBy string `json:"authorized_by,omitempty"`
	CreatedAt    string `json:"created_at"`
	// Shares reparte un descuento por partidas entre sus unidades.
	Shares []Share `json:"shares,omitempty"`
	// Voided marca un ajuste cancelado: ya no cuenta.
	Voided bool `json:"voided"`
}

// Account es una cuenta abierta, con lo que el punto de venta necesita para cobrarla.
type Account struct {
	ID           string `json:"id"`
	Folio        int64  `json:"folio"`
	Mode         string `json:"mode"`
	Name         string `json:"name"`
	Origin       string `json:"origin"`
	CustomerName string `json:"customer_name"`
	Phone        string `json:"phone"`
	// Notes son las notas que el personal escribió en la cuenta. Casi todas van vacías.
	Notes string `json:"notes,omitempty"`
	// Table es la mesa de una cuenta de salón. Con una unión de mesas, UnionID, UnionName y
	// UnionTables describen la unión.
	Table       *Table       `json:"table,omitempty"`
	UnionID     string       `json:"union_id,omitempty"`
	UnionName   string       `json:"union_name,omitempty"`
	UnionTables []Table      `json:"union_tables,omitempty"`
	OpenedBy    string       `json:"opened_by"`
	WaiterID    string       `json:"waiter_id"`
	DeviceID    string       `json:"device_id"`
	CreatedAt   string       `json:"created_at"`
	Revision    int64        `json:"revision"`
	Units       []Unit       `json:"units"`
	Adjustments []Adjustment `json:"adjustments"`
	// Paid es lo cobrado, sin propinas.
	Paid int64 `json:"paid"`
	// Delivered marca un pedido para llevar ya entregado.
	Delivered bool `json:"delivered"`
}

// activeUnits cuenta las unidades que no están canceladas.
func (account *Account) activeUnits() int {
	count := 0
	for position := range account.Units {
		if !account.Units[position].Cancelled {
			count++
		}
	}
	return count
}

// total es el total de la cuenta: unidades activas − promociones − descuentos + cargos.
func (account *Account) total() int64 {
	var total int64
	for position := range account.Units {
		if !account.Units[position].Cancelled {
			total += account.Units[position].net()
		}
	}
	for position := range account.Adjustments {
		adjustment := &account.Adjustments[position]
		switch {
		case adjustment.Voided:
		case adjustment.Kind == "charge":
			total += adjustment.Amount
		default:
			total -= adjustment.Amount
		}
	}
	return total
}

// balance es lo que falta por cobrar.
func (account *Account) balance() int64 {
	return account.total() - account.Paid
}

// Shift es un turno de caja abierto.
type Shift struct {
	ID         string
	RegisterID string
	CashierID  string
	DeviceID   string
	// Float es el fondo inicial y Cash el efectivo neto que ha entrado después: cobros
	// menos cambio, más ingresos, menos retiros y gastos. Lo esperado es Float + Cash.
	Float int64
	Cash  int64
	// Movements y Operations cuentan los movimientos y las operaciones de caja del turno.
	Movements  int
	Operations int
	// OpenedAt es la hora en que abrió. Partials cuenta sus cortes parciales de caja,
	// LastReportID es el último y CoveredTo la hora hasta donde cubrió.
	OpenedAt     string
	Partials     int
	LastReportID string
	CoveredTo    string
	// row es el contenido vigente de su fila en cash_shifts.
	row map[string]any
}

// Simulation genera actividad sobre la base.
type Simulation struct {
	base  *Base
	world *World
	rng   *rand.Rand
	// now es la hora simulada. Avanza con cada operación.
	now time.Time
	// folio y sequence son el último folio de cuenta y la última secuencia del libro de ventas.
	folio    int64
	sequence int64
	// shifts son los turnos abiertos, por caja.
	shifts map[string]*Shift
	// closures cuenta los turnos cerrados: decide cuál cierra con diferencia.
	closures int
}

// newSimulation prepara la generación de actividad a partir de lo que la base ya tiene.
func newSimulation(base *Base, world *World, rng *rand.Rand, now time.Time) *Simulation {
	simulation := &Simulation{base: base, world: world, rng: rng, now: now, shifts: map[string]*Shift{}}
	for _, row := range base.Rows("restaurant_accounts") {
		if folio := intOf(row.Data, "folio"); folio > simulation.folio {
			simulation.folio = folio
		}
	}
	for _, row := range base.Rows("sales_recognitions") {
		if sequence := intOf(row.Data, "sequence"); sequence > simulation.sequence {
			simulation.sequence = sequence
		}
	}
	simulation.closures = base.Count("cash_shift_closures")

	// Los turnos que quedaron abiertos, con su efectivo recalculado desde sus movimientos.
	for _, row := range base.Rows("cash_shifts") {
		if textOf(row.Data, "state") != "open" {
			continue
		}
		simulation.shifts[textOf(row.Data, "register_id")] = &Shift{
			ID: row.ID, RegisterID: textOf(row.Data, "register_id"), CashierID: textOf(row.Data, "opened_by"),
			DeviceID: textOf(row.Data, "opened_device_id"), Float: moneyOf(row.Data, "opening_float", 2), row: row.Data,
			OpenedAt: textOf(row.Data, "opened_at"), CoveredTo: textOf(row.Data, "opened_at"),
		}
	}
	if len(simulation.shifts) > 0 {
		byShift := map[string]*Shift{}
		for _, shift := range simulation.shifts {
			byShift[shift.ID] = shift
		}
		// Los cortes parciales que el turno ya tenía: el siguiente continúa desde el último.
		for _, row := range base.Rows("cash_shift_reports") {
			shift := byShift[textOf(row.Data, "shift_id")]
			if shift == nil || textOf(row.Data, "kind") != "partial" {
				continue
			}
			if sequence := int(intOf(row.Data, "sequence")); sequence > shift.Partials {
				shift.Partials = sequence
				shift.LastReportID, shift.CoveredTo = row.ID, textOf(row.Data, "covered_to")
			}
		}
		for _, row := range base.Rows("cash_movements") {
			if shift := byShift[textOf(row.Data, "shift_id")]; shift != nil {
				shift.Movements++
				shift.Cash += moneyOf(row.Data, "mxn_in", 2) - moneyOf(row.Data, "mxn_out", 2)
			}
		}
		for _, row := range base.Rows("cash_operations") {
			if shift := byShift[textOf(row.Data, "shift_id")]; shift != nil {
				shift.Operations++
				amount := moneyOf(row.Data, "amount", 2)
				if textOf(row.Data, "direction") == "out" {
					amount = -amount
				}
				shift.Cash += amount
			}
		}
	}
	return simulation
}

// step avanza la hora simulada entre low y high.
func (simulation *Simulation) step(low time.Duration, high time.Duration) {
	span := high - low
	if span <= 0 {
		simulation.now = simulation.now.Add(low)
		return
	}
	simulation.now = simulation.now.Add(low + time.Duration(simulation.rng.Int64N(int64(span))))
}

// uuid genera un identificador nuevo.
func (simulation *Simulation) uuid() string {
	return newUUID(simulation.rng)
}

// --- Turnos de caja ---------------------------------------------------------------------

// openShift abre el turno de una caja.
func (simulation *Simulation) openShift(register Register, cashier User) *Shift {
	shift := &Shift{
		ID: simulation.uuid(), RegisterID: register.ID, CashierID: cashier.ID, DeviceID: register.DeviceID,
		Float: openingFloat, OpenedAt: instant(simulation.now), CoveredTo: instant(simulation.now),
	}
	shift.row = map[string]any{
		"id": shift.ID, "register_id": register.ID, "state": "open", "opening_float": cents(shift.Float),
		"opened_by": cashier.ID, "opened_device_id": register.DeviceID, "opened_at": instant(simulation.now),
		"operation_id": simulation.uuid(), "closed_at": nil, "closed_by": nil, "revision": 1,
		"usd_rate": nil, "usd_rate_set_by": nil, "usd_rate_set_at": nil, "opening_float_usd": nil,
		"opening_notes": "",
		// La fecha del turno es la del calendario del restaurante al abrirlo.
		"business_date":      simulation.now.In(simulation.world.Location).Format("2006-01-02"),
		"closing_started_by": nil, "closing_started_at": nil, "closing_device_id": nil,
		"closing_movement_count": nil, "closing_operation_count": nil, "closed_device_id": nil,
	}
	simulation.base.Put("cash_shifts", shift.ID, copyRow(shift.row))
	simulation.shifts[register.ID] = shift
	return shift
}

// copyRow copia el contenido de una fila, para que el diario conserve cada versión.
func copyRow(row map[string]any) map[string]any {
	copied := make(map[string]any, len(row))
	for name, value := range row {
		copied[name] = value
	}
	return copied
}

// cashOperation registra una operación de caja: un ingreso, un retiro o un gasto.
func (simulation *Simulation) cashOperation(shift *Shift, kind string, amount int64, concept string) {
	row := map[string]any{
		"id": simulation.uuid(), "shift_id": shift.ID, "register_id": shift.RegisterID, "kind": kind,
		"currency": "MXN", "amount": cents(amount), "direction": "out", "concept": concept,
		"subtype": nil, "category_id": nil, "reference": "", "notes": "", "reason": "",
		"corrects_operation_id": nil, "regularization": false, "exceptional": false, "usd_rate": nil,
		"actor_id": shift.CashierID, "device_id": shift.DeviceID, "authorized_by": nil, "authorization_mode": nil,
		"operation_id": simulation.uuid(), "created_at": instant(simulation.now),
	}
	switch kind {
	case "income":
		// Un ingreso al cajón no necesita autorización.
		row["direction"], row["subtype"] = "in", "change_supply"
		shift.Cash += amount
	case "withdrawal":
		// El cajero se autoriza a sí mismo con su permiso.
		row["subtype"], row["authorized_by"], row["authorization_mode"] = "partial_withdrawal", shift.CashierID, "self"
		shift.Cash -= amount
	case "expense":
		// Un gasto lo autoriza un supervisor.
		row["category_id"] = simulation.world.ExpenseCategory
		row["authorized_by"], row["authorization_mode"] = simulation.world.Admin.ID, "supervisor"
		shift.Cash -= amount
	}
	shift.Operations++
	simulation.base.Put("cash_operations", textOf(row, "id"), row)
}

// partialReport deja un corte parcial de caja del turno en cash_shift_reports: cubre desde el
// corte parcial anterior (o desde que abrió el turno) hasta ahora. Es un corte de caja, no un
// corte de control. De esa tabla no viaja «snapshot», el documento con los totales, así que el
// simulador no lo arma.
func (simulation *Simulation) partialReport(shift *Shift) {
	id := simulation.uuid()
	createdAt := instant(simulation.now)
	var previous any
	if shift.LastReportID != "" {
		previous = shift.LastReportID
	}
	shift.Partials++
	simulation.base.Put("cash_shift_reports", id, map[string]any{
		"id": id, "shift_id": shift.ID, "kind": "partial", "sequence": shift.Partials,
		"previous_report_id": previous, "covered_from": shift.CoveredTo, "covered_to": createdAt,
		"created_by": shift.CashierID, "device_id": shift.DeviceID, "operation_id": simulation.uuid(),
		"created_at": createdAt,
	})
	shift.LastReportID, shift.CoveredTo = id, createdAt
}

// closeShift cierra un turno con su arqueo. «difference» es lo contado menos lo esperado:
// negativo es faltante y positivo es sobrante. Deja también el corte de caja definitivo del
// turno, que cubre desde que abrió hasta que cerró.
func (simulation *Simulation) closeShift(shift *Shift, difference int64) {
	expected := shift.Float + shift.Cash
	counted := expected + difference
	result, notes := "even", ""
	switch {
	case difference < 0:
		result, notes = "short", "Faltante de $"+cents(-difference)+" al contar."
	case difference > 0:
		result, notes = "over", "Sobrante de $"+cents(difference)+" al contar."
	}
	closedAt := instant(simulation.now)
	operationID := simulation.uuid()
	finalReportID := simulation.uuid()
	var previousReport any
	if shift.LastReportID != "" {
		previousReport = shift.LastReportID
	}
	// El corte definitivo siempre lleva la secuencia 1: los parciales numeran aparte.
	simulation.base.Put("cash_shift_reports", finalReportID, map[string]any{
		"id": finalReportID, "shift_id": shift.ID, "kind": "final", "sequence": 1,
		"previous_report_id": previousReport, "covered_from": shift.OpenedAt, "covered_to": closedAt,
		"created_by": shift.CashierID, "device_id": shift.DeviceID, "operation_id": operationID,
		"created_at": closedAt,
	})
	simulation.base.Put("cash_shift_closures", shift.ID, map[string]any{
		"shift_id": shift.ID, "count_id": simulation.uuid(), "final_report_id": finalReportID,
		"expected_mxn": cents(expected), "expected_usd": "0.00", "counted_mxn": cents(counted), "counted_usd": "0.00",
		"difference_mxn": cents(difference), "difference_usd": "0.00", "usd_rate": nil, "difference_equivalent_mxn": nil,
		"result_mxn": result, "result_usd": "even", "cashier_notes": notes, "closed_by": shift.CashierID,
		"device_id": shift.DeviceID, "operation_id": operationID, "closed_at": closedAt,
	})
	row := shift.row
	row["state"], row["closed_at"], row["closed_by"] = "closed", closedAt, shift.CashierID
	row["revision"] = intOf(row, "revision") + 1
	row["closing_started_by"], row["closing_started_at"], row["closing_device_id"] = shift.CashierID, closedAt, shift.DeviceID
	row["closing_movement_count"], row["closing_operation_count"] = shift.Movements, shift.Operations
	row["closed_device_id"] = shift.DeviceID
	simulation.base.Put("cash_shifts", shift.ID, copyRow(row))
	if difference != 0 {
		// El supervisor deja un comentario sobre la diferencia. Nunca cambia el arqueo.
		simulation.step(time.Minute, 5*time.Minute)
		commentID := simulation.uuid()
		simulation.base.Put("cash_closure_comments", commentID, map[string]any{
			"id": commentID, "shift_id": shift.ID, "author_id": simulation.world.Admin.ID, "device_id": shift.DeviceID,
			"comment": "Se revisó el arqueo con el cajero; la diferencia queda registrada.", "operation_id": simulation.uuid(),
			"created_at": instant(simulation.now),
		})
	}
	delete(simulation.shifts, shift.RegisterID)
	simulation.closures++
}

// shiftFor escoge el turno abierto en que se cobra una cuenta: alterna entre las cajas
// abiertas según el folio.
func (simulation *Simulation) shiftFor(account *Account) *Shift {
	var open []*Shift
	for _, register := range simulation.world.Registers {
		if shift := simulation.shifts[register.ID]; shift != nil {
			open = append(open, shift)
		}
	}
	if len(open) == 0 {
		return nil
	}
	return open[int(account.Folio)%len(open)]
}

// --- Cuentas ----------------------------------------------------------------------------

// customers son los clientes inventados de los pedidos para llevar.
var customers = []struct{ Name, Phone string }{
	{"Laura Gómez", "55 5555 0111"}, {"Pedro Ramírez", "55 5555 0122"}, {"Sofía Castillo", "55 5555 0133"},
	{"Diego Navarro", "55 5555 0144"}, {"Valeria Ortiz", "55 5555 0155"},
}

// origins son los orígenes de un pedido para llevar.
var origins = []string{"Mostrador", "Teléfono", "Ventanilla"}

// accountNotes son las notas que el personal escribe en algunas cuentas. Es texto libre, y a
// veces trae datos del cliente: el contrato lo envía tal cual (restaurant_accounts.notes).
var accountNotes = []string{
	"Sin cebolla en todo el pedido",
	"Festejan un cumpleaños: llevar el postre con una vela",
	"Cliente frecuente. Pide factura a nombre de Laura Gómez",
	"Alergia a los mariscos",
	"Pasa a recoger a las 3:30. Llamar al 55 5555 0144 cuando esté listo",
}

// notesEvery es cada cuántas cuentas una lleva notas.
const notesEvery = 4

// openAccount abre una cuenta. Sin mesas es un pedido para llevar; con una mesa, una cuenta
// de salón; con varias, una cuenta sobre una unión de mesas.
func (simulation *Simulation) openAccount(tables []Table, shift *Shift) *Account {
	simulation.folio++
	account := &Account{
		ID: simulation.uuid(), Folio: simulation.folio, Origin: "Mostrador",
		CreatedAt: instant(simulation.now), Units: []Unit{}, Adjustments: []Adjustment{},
	}
	// Una de cada cuatro cuentas lleva notas. Salen del folio, no del generador, para que el
	// resto de los datos inventados no dependa de ellas.
	if account.Folio%notesEvery == 0 {
		account.Notes = accountNotes[int(account.Folio/notesEvery)%len(accountNotes)]
	}
	waiter := simulation.world.Waiters[simulation.rng.IntN(len(simulation.world.Waiters))]
	if len(tables) == 0 {
		// Para llevar: lo captura el cajero en su terminal, con el nombre y el teléfono del cliente.
		customer := customers[simulation.rng.IntN(len(customers))]
		account.Mode, account.Name = "takeaway", "Pedido de "+customer.Name
		account.CustomerName, account.Phone = customer.Name, customer.Phone
		account.Origin = origins[int(account.Folio)%len(origins)]
		account.OpenedBy, account.WaiterID, account.DeviceID = shift.CashierID, shift.CashierID, shift.DeviceID
	} else {
		account.Mode, account.Name = "dine_in", tables[0].Name
		account.Table = &tables[0]
		account.OpenedBy, account.WaiterID, account.DeviceID = waiter.ID, waiter.ID, simulation.world.Handheld
		if len(tables) > 1 {
			account.UnionID, account.UnionTables = simulation.uuid(), tables
			account.UnionName = tables[0].Name
			for _, table := range tables[1:] {
				account.UnionName += " + " + table.Name
			}
			account.Name = account.UnionName
		}
	}
	simulation.writeAccount(account, "open")
	return account
}

// writeAccount escribe la fila de la cuenta en restaurant_accounts con su estado, y guarda
// o retira la cuenta de la tabla interna de cuentas abiertas.
func (simulation *Simulation) writeAccount(account *Account, state string) {
	account.Revision++
	var tableID, closedAt any
	if account.Table != nil {
		tableID = account.Table.ID
	}
	if state == "closed" {
		closedAt = instant(simulation.now)
	}
	simulation.base.Put("restaurant_accounts", account.ID, map[string]any{
		"id": account.ID, "folio": account.Folio, "mode": account.Mode, "name": account.Name, "table_id": tableID,
		"price_list_id": simulation.world.PriceListID, "customer_name": account.CustomerName, "phone": account.Phone,
		"origin": account.Origin, "notes": account.Notes, "scheduled_at": nil, "schedule_kind": nil, "state": state,
		"merged_into_id": nil, "opened_by": account.OpenedBy, "assigned_user_id": account.WaiterID,
		"device_id": account.DeviceID, "created_at": account.CreatedAt, "updated_at": instant(simulation.now),
		"revision": account.Revision, "closed_at": closedAt,
	})
	if state == "open" {
		simulation.saveAccount(account)
		return
	}
	simulation.base.Delete(openAccountType, account.ID)
}

// saveAccount guarda la cuenta abierta en la tabla interna.
func (simulation *Simulation) saveAccount(account *Account) {
	simulation.base.Put(openAccountType, account.ID, toData(account))
}

// toData convierte una estructura al contenido de una fila del diario.
func toData(value any) map[string]any {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(fmt.Sprintf("no se pudo guardar una fila interna: %v", err))
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	data := map[string]any{}
	if err := decoder.Decode(&data); err != nil {
		panic(fmt.Sprintf("no se pudo guardar una fila interna: %v", err))
	}
	return data
}

// openAccounts lee las cuentas abiertas de la tabla interna.
func openAccounts(base *Base) ([]*Account, error) {
	rows := base.Rows(openAccountType)
	accounts := make([]*Account, 0, len(rows))
	for _, row := range rows {
		encoded, err := json.Marshal(row.Data)
		if err != nil {
			return nil, err
		}
		account := &Account{}
		if err := json.Unmarshal(encoded, account); err != nil {
			return nil, fmt.Errorf("una cuenta abierta del diario no se pudo leer: %w", err)
		}
		accounts = append(accounts, account)
	}
	return accounts, nil
}

// order agrega «count» unidades a la cuenta: es confirmar un pedido, que las manda a cocina.
//
// Las unidades se agrupan en partidas. En un pedido de tres unidades o más, la primera partida
// es de dos unidades del mismo producto; todas las demás son de una. Cada partida deja su
// versión 1 en restaurant_item_versions, con su cotización: el libro de ventas apunta a ella
// con version_id.
func (simulation *Simulation) order(account *Account, count int) {
	orderID := simulation.uuid()
	for remaining := count; remaining > 0; {
		quantity := 1
		if count >= 3 && remaining == count {
			quantity = 2
		}
		product := simulation.world.Products[simulation.rng.IntN(len(simulation.world.Products))]
		unit := Unit{
			ItemID: simulation.uuid(), VersionID: simulation.uuid(), OrderID: orderID, Product: product,
			Price: product.Price, Released: true,
		}
		unit.Product.Variants = nil
		if len(product.Variants) > 0 {
			variant := product.Variants[simulation.rng.IntN(len(product.Variants))]
			unit.VariantID, unit.VariantName, unit.Price = variant.ID, variant.Name, variant.Price
		}
		// El refresco tiene una promoción del catálogo de $5.00 por unidad.
		if product.Code == "BEB-02" {
			unit.Promotion = 500
		}
		simulation.base.Put("restaurant_item_versions", unit.VersionID, map[string]any{
			"id": unit.VersionID, "item_id": unit.ItemID, "version": 1,
			"quote_line": quoteLine(&unit, quantity), "created_at": instant(simulation.now),
		})
		for index := 0; index < quantity; index++ {
			unit.ID = simulation.uuid()
			account.Units = append(account.Units, unit)
		}
		remaining -= quantity
	}
	simulation.saveAccount(account)
}

// quoteLine arma la cotización de una partida de «quantity» unidades iguales a «unit», como la
// que AD-EL POS guarda en restaurant_item_versions.quote_line.
//
// La nube guarda ese JSON tal cual y no revisa qué trae. Las claves de aquí son las que
// describe el modelo de datos (el nombre, la categoría, la variante, los importes y los
// complementos elegidos); no pretenden ser una copia exacta de las de AD-EL POS. Los importes
// coinciden con los renglones del libro de ventas de esas unidades.
func quoteLine(unit *Unit, quantity int) map[string]any {
	count := int64(quantity)
	line := map[string]any{
		"name": unit.Product.Name, "category_id": unit.Product.CategoryID, "quantity": quantity,
		"unit_price": cents(unit.Price), "subtotal": cents(unit.Price * count),
		"promotion": cents(unit.Promotion * count), "total": cents(unit.net() * count),
		"groups": []any{}, "components": []any{},
	}
	if unit.VariantID != "" {
		line["variant_id"] = unit.VariantID
	}
	// Los platos fuertes llevan un complemento elegido, sin costo: la salsa.
	if unit.Product.CategoryName == "Platos fuertes" {
		line["groups"] = []any{map[string]any{
			"name":    "Salsa",
			"options": []any{map[string]any{"name": "Salsa verde", "quantity": quantity, "price": "0.00"}},
		}}
	}
	return line
}

// cancellation es el evento que cancela unidades de una cuenta: en AD-EL POS, un renglón de
// restaurant_events. Todas las unidades canceladas en un mismo evento comparten su EventID.
type cancellation struct {
	EventID string
	// Kind dice de dónde viene la cancelación: «item.cancelled» (se canceló la partida),
	// «item.modified» (se redujo su cantidad) o «account.cancelled» (la cuenta completa).
	Kind   string
	Reason string
	Author string
	Device string
}

// cancelUnits cancela, en un mismo evento, las unidades de las posiciones dadas, y deja un
// registro «unit_cancellation» por cada una: lo que la nube necesita para los reportes
// «Productos cancelados» y «Modificaciones de cantidades».
//
// La cantidad anterior de cada partida se cuenta antes de cancelar nada, para que todas las
// unidades del evento digan la misma. La mesa y la unión son las que la cuenta tiene en ese
// momento.
func (simulation *Simulation) cancelUnits(account *Account, positions []int, event cancellation) {
	before := map[string]int{}
	for position := range account.Units {
		if unit := &account.Units[position]; !unit.Cancelled {
			before[unit.ItemID]++
		}
	}
	var tableID, tableName, unionID, unionName any
	if account.Table != nil {
		tableID, tableName = account.Table.ID, account.Table.Name
	}
	if account.UnionID != "" {
		unionID, unionName = account.UnionID, account.UnionName
	}
	for _, position := range positions {
		unit := &account.Units[position]
		unit.Cancelled = true
		var variantID, variantName any
		if unit.VariantID != "" {
			variantID, variantName = unit.VariantID, unit.VariantName
		}
		// Una unidad que viene de una versión anterior del simulador no conoce su partida:
		// esos dos campos son opcionales y se quedan sin valor.
		var itemID, quantityBefore any
		if unit.ItemID != "" {
			itemID, quantityBefore = unit.ItemID, before[unit.ItemID]
		}
		simulation.base.Put("unit_cancellation", unit.ID, map[string]any{
			"unit_id": unit.ID, "account_id": account.ID, "account_folio": account.Folio,
			"product_id": unit.Product.ID, "product_name": unit.Product.Name, "product_code": unit.Product.Code,
			"variant_id": variantID, "variant_name": variantName,
			"category_id": unit.Product.CategoryID, "category_name": unit.Product.CategoryName,
			"subtotal": cents(unit.Price), "discount": cents(unit.Promotion), "total": cents(unit.net()),
			"cancelled_at": instant(simulation.now), "event_kind": event.Kind, "reason": event.Reason,
			"author_id": event.Author, "authorized_by": nil, "device_id": event.Device,
			"released_to_kitchen": unit.Released,
			"event_id":            event.EventID, "item_id": itemID, "version_id": unit.VersionID,
			"quantity_before": quantityBefore,
			"table_id":        tableID, "table_name": tableName, "table_union_id": unionID, "table_union_name": unionName,
		})
	}
}

// discount aplica un descuento por porcentaje. Con «units» es por partidas (solo a esas
// unidades); sin ellas es general. «courtesy» lo vuelve una cortesía, que es un descuento del
// 100 %. «authorized» indica que pasó del límite del rol y lo autorizó un supervisor.
func (simulation *Simulation) discount(account *Account, shift *Shift, percent int64, units []int, courtesy bool, reason Reason, authorized bool) *Adjustment {
	adjustment := Adjustment{
		ID: simulation.uuid(), Kind: "discount", Scope: "account", Courtesy: courtesy,
		Concept: fmt.Sprintf("Descuento del %d %%", percent), ReasonID: reason.ID, ReasonName: reason.Name,
		ActorID: shift.CashierID, CreatedAt: instant(simulation.now),
	}
	if courtesy {
		percent, adjustment.Concept = 100, "Cortesía"
	}
	if len(units) > 0 {
		// Por partidas: el importe se reparte entre las unidades escogidas, exacto al centavo.
		adjustment.Scope = "items"
		weights := make([]int64, len(units))
		var subtotal int64
		for index, position := range units {
			weights[index] = account.Units[position].net()
			subtotal += weights[index]
		}
		adjustment.Amount = roundDiv(subtotal*percent, 100)
		for index, share := range distribute(adjustment.Amount, weights) {
			adjustment.Shares = append(adjustment.Shares, Share{Unit: units[index], Amount: share})
		}
	} else {
		adjustment.Amount = roundDiv(account.total()*percent, 100)
	}
	operationID := simulation.uuid()
	var authorizedBy any
	if authorized {
		adjustment.AuthorizedBy = simulation.world.Admin.ID
		authorizedBy = adjustment.AuthorizedBy
		scope := "discount"
		if courtesy {
			scope = "courtesy"
		}
		authorizationID := simulation.uuid()
		simulation.base.Put("payment_authorizations", authorizationID, map[string]any{
			"id": authorizationID, "operation_id": operationID, "scope": scope, "account_id": account.ID,
			"amount": cents(adjustment.Amount), "requested_by": shift.CashierID, "authorized_by": adjustment.AuthorizedBy,
			"device_id": shift.DeviceID, "created_at": adjustment.CreatedAt,
		})
	}
	simulation.base.Put("account_adjustments", adjustment.ID, map[string]any{
		"id": adjustment.ID, "account_id": account.ID, "kind": "discount", "scope": adjustment.Scope,
		"method": "percent", "value": cents(percent * 100), "amount": cents(adjustment.Amount), "courtesy": courtesy,
		"tax_rate": nil, "concept": adjustment.Concept, "reason": "", "actor_id": shift.CashierID,
		"device_id": shift.DeviceID, "authorized_by": authorizedBy, "operation_id": operationID,
		"created_at": adjustment.CreatedAt, "reason_id": reason.ID, "reason_name": reason.Name,
	})
	account.Adjustments = append(account.Adjustments, adjustment)
	simulation.saveAccount(account)
	// Una cortesía deja la cuenta en cero: se cierra sin cobro.
	simulation.closeIfSettled(account, shift, operationID)
	return &account.Adjustments[len(account.Adjustments)-1]
}

// charge agrega un cargo general a la cuenta, con la tasa general de IVA.
func (simulation *Simulation) charge(account *Account, shift *Shift, amount int64, concept string) {
	adjustment := Adjustment{
		ID: simulation.uuid(), Kind: "charge", Scope: "account", Amount: amount, TaxRate: generalTaxRate,
		Concept: concept, ActorID: shift.CashierID, CreatedAt: instant(simulation.now),
	}
	simulation.base.Put("account_adjustments", adjustment.ID, map[string]any{
		"id": adjustment.ID, "account_id": account.ID, "kind": "charge", "scope": "account", "method": "amount",
		"value": cents(amount), "amount": cents(amount), "courtesy": false, "tax_rate": generalTaxRate,
		"concept": concept, "reason": "", "actor_id": shift.CashierID, "device_id": shift.DeviceID,
		"authorized_by": nil, "operation_id": simulation.uuid(), "created_at": adjustment.CreatedAt,
		"reason_id": nil, "reason_name": nil,
	})
	account.Adjustments = append(account.Adjustments, adjustment)
	simulation.saveAccount(account)
}

// voidAdjustment cancela un descuento o un cargo. El original no se borra: se agrega su
// cancelación.
func (simulation *Simulation) voidAdjustment(account *Account, shift *Shift, adjustment *Adjustment) {
	adjustment.Voided = true
	simulation.base.Put("account_adjustment_voids", adjustment.ID, map[string]any{
		"adjustment_id": adjustment.ID, "reason": "Se aplicó por error a esta cuenta.", "actor_id": shift.CashierID,
		"device_id": shift.DeviceID, "authorized_by": simulation.world.Admin.ID, "operation_id": simulation.uuid(),
		"created_at": instant(simulation.now),
	})
	simulation.saveAccount(account)
}

// pay registra un cobro: el pago y su movimiento de caja. «amount» es lo aplicado a la venta
// y «tip» la propina. En efectivo, «received» es lo que entregó el cliente y el cambio se
// calcula; en las demás formas de pago no hay recibido ni cambio.
func (simulation *Simulation) pay(account *Account, shift *Shift, method Method, amount int64, tip int64, received int64) {
	paymentID, operationID := simulation.uuid(), simulation.uuid()
	createdAt := instant(simulation.now)
	var receivedValue, mxnIn, mxnOut, usdIn, usdOut any
	var change int64
	cashReceived := int64(0)
	reference := ""
	if method.IsCash {
		change = received - amount - tip
		cashReceived = received
		receivedValue, mxnIn, mxnOut, usdIn, usdOut = cents(received), cents(received), cents(change), "0.00", "0.00"
		shift.Cash += received - change
	} else {
		reference = fmt.Sprintf("AUT %06d", simulation.rng.IntN(1000000))
		if method.ID == simulation.world.Transfer.ID {
			reference = fmt.Sprintf("SPEI %07d", simulation.rng.IntN(10000000))
		}
	}
	simulation.base.Put("payments", paymentID, map[string]any{
		"id": paymentID, "account_id": account.ID, "shift_id": shift.ID, "register_id": shift.RegisterID,
		"method_id": method.ID, "method_name": method.Name, "is_cash": method.IsCash, "kind": "general",
		"amount": cents(amount), "tip": cents(tip), "received": receivedValue, "change_given": cents(change),
		"reference": reference, "corrects_payment_id": nil, "actor_id": shift.CashierID, "device_id": shift.DeviceID,
		"operation_id": operationID, "created_at": createdAt,
		"received_mxn": nil, "received_usd": nil, "usd_rate": nil, "change_currency": nil, "change_usd": nil,
	})
	movementID := simulation.uuid()
	simulation.base.Put("cash_movements", movementID, map[string]any{
		"id": movementID, "shift_id": shift.ID, "register_id": shift.RegisterID, "kind": "payment",
		"method_id": method.ID, "method_name": method.Name, "is_cash": method.IsCash,
		"sale_amount": cents(amount), "tip_amount": cents(tip), "net_amount": cents(amount + tip),
		"cash_received": cents(cashReceived), "change_given": cents(change), "account_id": account.ID,
		"payment_id": paymentID, "refund_id": nil, "actor_id": shift.CashierID, "device_id": shift.DeviceID,
		"operation_id": operationID, "created_at": createdAt,
		"mxn_in": mxnIn, "mxn_out": mxnOut, "usd_in": usdIn, "usd_out": usdOut, "usd_rate": nil,
	})
	shift.Movements++
	account.Paid += amount
	simulation.saveAccount(account)
	simulation.closeIfSettled(account, shift, operationID)
}

// deliver entrega un pedido para llevar. Si ya está pagado, la entrega lo cierra.
func (simulation *Simulation) deliver(account *Account, shift *Shift) {
	operationID := simulation.uuid()
	simulation.base.Put("takeaway_deliveries", account.ID, map[string]any{
		"account_id": account.ID, "actor_id": shift.CashierID, "device_id": shift.DeviceID,
		"operation_id": operationID, "delivered_at": instant(simulation.now),
	})
	account.Delivered = true
	simulation.saveAccount(account)
	simulation.closeIfSettled(account, shift, operationID)
}

// closeIfSettled cierra la cuenta si quedó liquidada: saldo cero, al menos una unidad activa
// y, si es para llevar, ya entregada. Al cerrar escribe el libro de ventas en la misma
// operación: la venta cuenta en la fecha y hora del cierre.
func (simulation *Simulation) closeIfSettled(account *Account, shift *Shift, operationID string) bool {
	if account.balance() != 0 || account.activeUnits() == 0 {
		return false
	}
	if account.Mode == "takeaway" && !account.Delivered {
		return false
	}
	simulation.recognize(account, shift, operationID)
	simulation.writeAccount(account, "closed")
	return true
}

// cancelAccount cancela la cuenta completa: todas sus unidades activas quedan canceladas, la
// cuenta queda anulada y se escribe su fila en account_cancellations. Una cuenta anulada no
// se cierra ni se reconoce como venta.
func (simulation *Simulation) cancelAccount(account *Account, shift *Shift, reason Reason) {
	var units int
	var amount int64
	var active []int
	for position := range account.Units {
		if account.Units[position].Cancelled {
			continue
		}
		units++
		amount += account.Units[position].net()
		active = append(active, position)
	}
	// Un solo evento cancela todas las unidades activas de la cuenta.
	simulation.cancelUnits(account, active, cancellation{
		EventID: simulation.uuid(), Kind: "account.cancelled", Reason: reason.Name,
		Author: shift.CashierID, Device: shift.DeviceID,
	})
	var unionID, unionName any
	if account.UnionID != "" {
		unionID, unionName = account.UnionID, account.UnionName
	}
	simulation.base.Put("account_cancellations", account.ID, map[string]any{
		"account_id": account.ID, "operation_id": simulation.uuid(), "reason_id": reason.ID, "reason_name": reason.Name,
		"description": nil, "prepared_is_waste": reason.Waste, "cancelled_by": shift.CashierID,
		"authorized_by": simulation.world.Admin.ID, "device_id": shift.DeviceID, "cancelled_units": units,
		"cancelled_amount": cents(amount), "created_at": instant(simulation.now),
		"table_union_id": unionID, "table_union_name": unionName,
	})
	simulation.writeAccount(account, "voided")
}

// --- El libro de ventas -----------------------------------------------------------------

// recognition es un renglón del libro de ventas antes de escribirse.
type recognition struct {
	// source es «unit», «allocation» o «adjustment».
	source     string
	unit       *Unit
	adjustment *Adjustment
	rate       int64
	quantity   int64
	// Importes en centavos. net = gross − promotion − discount − courtesy + charge.
	gross, promotion, discount, courtesy, charge int64
	net, base, tax                               int64
}

// recognize escribe los renglones del libro de ventas de una cuenta que se cierra.
//
//   - «unit»: uno por unidad activa, con su bruto y su promoción.
//   - «allocation»: la parte de un descuento por partidas que le toca a una unidad.
//   - «adjustment»: un descuento o una cortesía general, repartido entre las tasas de IVA en
//     proporción a su importe, o un cargo.
//
// El IVA se calcula por cuenta y por tasa, nunca por renglón: base = redondeo(importe ÷
// (1 + tasa)) e IVA = importe − base. Después se reparte entre los renglones de esa tasa, de
// modo que su suma dé exactamente el desglose de la cuenta.
func (simulation *Simulation) recognize(account *Account, shift *Shift, operationID string) {
	var rows []*recognition
	byRate := map[int64]int64{}
	var rates []int64
	add := func(row *recognition) {
		row.net = row.gross - row.promotion - row.discount - row.courtesy + row.charge
		if _, seen := byRate[row.rate]; !seen {
			rates = append(rates, row.rate)
		}
		byRate[row.rate] += row.net
		rows = append(rows, row)
	}

	for position := range account.Units {
		unit := &account.Units[position]
		if !unit.Cancelled {
			add(&recognition{source: "unit", unit: unit, rate: unit.Product.TaxRate, quantity: 1, gross: unit.Price, promotion: unit.Promotion})
		}
	}
	for position := range account.Adjustments {
		adjustment := &account.Adjustments[position]
		if adjustment.Voided || adjustment.Scope != "items" {
			continue
		}
		for _, share := range adjustment.Shares {
			unit := &account.Units[share.Unit]
			if unit.Cancelled {
				continue
			}
			row := &recognition{source: "allocation", unit: unit, adjustment: adjustment, rate: unit.Product.TaxRate}
			if adjustment.Courtesy {
				row.courtesy = share.Amount
			} else {
				row.discount = share.Amount
			}
			add(row)
		}
	}
	for position := range account.Adjustments {
		adjustment := &account.Adjustments[position]
		if adjustment.Voided || adjustment.Scope != "account" {
			continue
		}
		if adjustment.Kind == "charge" {
			add(&recognition{source: "adjustment", adjustment: adjustment, rate: adjustment.TaxRate, charge: adjustment.Amount})
			continue
		}
		// Un descuento general se reparte entre las tasas en proporción a lo que suma cada una.
		weights := make([]int64, len(rates))
		for index, rate := range rates {
			weights[index] = byRate[rate]
		}
		shares := distribute(adjustment.Amount, weights)
		currentRates := append([]int64(nil), rates...)
		for index, rate := range currentRates {
			if shares[index] == 0 && len(currentRates) > 1 {
				continue
			}
			row := &recognition{source: "adjustment", adjustment: adjustment, rate: rate}
			if adjustment.Courtesy {
				row.courtesy = shares[index]
			} else {
				row.discount = shares[index]
			}
			add(row)
		}
	}

	// El IVA: por tasa, y después repartido entre sus renglones.
	for _, rate := range rates {
		_, taxTotal := splitTax(byRate[rate], rate)
		var assigned int64
		var ofRate []*recognition
		for _, row := range rows {
			if row.rate == rate {
				_, row.tax = splitTax(row.net, rate)
				assigned += row.tax
				ofRate = append(ofRate, row)
			}
		}
		// Los centavos que sobran o faltan por el redondeo de cada renglón se ajustan de uno
		// en uno, empezando por los primeros renglones.
		for index := 0; assigned != taxTotal; index = (index + 1) % len(ofRate) {
			if assigned < taxTotal {
				ofRate[index].tax++
				assigned++
			} else {
				ofRate[index].tax--
				assigned--
			}
		}
		for _, row := range ofRate {
			row.base = row.net - row.tax
		}
	}

	closingID := simulation.uuid()
	recognizedAt := instant(simulation.now)
	var tableID, tableName, areaID, areaName, unionID, unionName, unionTables any
	if account.Table != nil {
		tableID, tableName, areaID, areaName = account.Table.ID, account.Table.Name, account.Table.AreaID, account.Table.AreaName
	}
	if account.UnionID != "" {
		unionID, unionName = account.UnionID, account.UnionName
		list := make([]any, 0, len(account.UnionTables))
		for _, table := range account.UnionTables {
			list = append(list, map[string]any{"id": table.ID, "name": table.Name})
		}
		unionTables = list
	}
	for _, row := range rows {
		simulation.sequence++
		id := simulation.uuid()
		data := map[string]any{
			"id": id, "sequence": simulation.sequence, "closing_id": closingID, "recognition_kind": "initial",
			"recognized_at": recognizedAt, "account_id": account.ID, "account_folio": account.Folio,
			"mode": account.Mode, "origin": account.Origin, "table_id": tableID, "table_name": tableName,
			"area_id": areaID, "area_name": areaName, "responsible_user_id": account.WaiterID,
			"shift_id": shift.ID, "register_id": shift.RegisterID, "actor_id": shift.CashierID,
			"device_id": shift.DeviceID, "operation_id": operationID, "source_kind": row.source,
			"unit_id": nil, "adjustment_id": nil, "version_id": nil, "order_id": nil,
			"product_id": nil, "product_name": nil, "product_code": nil, "product_kind": nil,
			"variant_id": nil, "variant_name": nil, "category_id": nil, "category_name": nil,
			"price_list_id": simulation.world.PriceListID, "price_list_name": simulation.world.PriceListName,
			"adjustment_kind": nil, "adjustment_scope": nil, "is_courtesy": false, "reason_id": nil, "reason_name": nil,
			"concept": nil, "adjustment_actor_id": nil, "adjustment_authorized_by": nil, "adjustment_created_at": nil,
			"tax_rate": row.rate, "quantity": row.quantity, "gross": cents(row.gross), "promotion": cents(row.promotion),
			"discount": cents(row.discount), "courtesy": cents(row.courtesy), "charge": cents(row.charge),
			"net": cents(row.net), "base": cents(row.base), "tax": cents(row.tax), "recorded_at": recognizedAt,
			"table_union_id": unionID, "table_union_name": unionName, "table_union_tables": unionTables,
		}
		if unit := row.unit; unit != nil {
			data["unit_id"], data["version_id"], data["order_id"] = unit.ID, unit.VersionID, unit.OrderID
			data["product_id"], data["product_name"] = unit.Product.ID, unit.Product.Name
			data["product_code"], data["product_kind"] = unit.Product.Code, unit.Product.Kind
			data["category_id"], data["category_name"] = unit.Product.CategoryID, unit.Product.CategoryName
			if unit.VariantID != "" {
				data["variant_id"], data["variant_name"] = unit.VariantID, unit.VariantName
			}
		}
		if adjustment := row.adjustment; adjustment != nil {
			data["adjustment_id"], data["adjustment_kind"], data["adjustment_scope"] = adjustment.ID, adjustment.Kind, adjustment.Scope
			data["is_courtesy"], data["concept"] = adjustment.Courtesy, adjustment.Concept
			data["adjustment_actor_id"], data["adjustment_created_at"] = adjustment.ActorID, adjustment.CreatedAt
			if adjustment.ReasonID != "" {
				data["reason_id"], data["reason_name"] = adjustment.ReasonID, adjustment.ReasonName
			}
			if adjustment.AuthorizedBy != "" {
				data["adjustment_authorized_by"] = adjustment.AuthorizedBy
			}
		}
		simulation.base.Put("sales_recognitions", id, data)
	}
}
