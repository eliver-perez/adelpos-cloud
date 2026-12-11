package sim

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/licensing"
)

// harness ejecuta comandos del simulador dentro de la prueba, con un reloj que la prueba
// mueve y números al azar que se repiten de una corrida a otra.
type harness struct {
	t      *testing.T
	clock  time.Time
	random *rand.ChaCha8
}

// newHarness prepara un entorno de prueba.
func newHarness(t *testing.T) *harness {
	t.Helper()
	var seed [32]byte
	copy(seed[:], "simulador de punto de venta ....")
	return &harness{t: t, clock: time.Date(2026, 12, 3, 20, 30, 0, 0, time.UTC), random: rand.NewChaCha8(seed)}
}

// run ejecuta un comando y devuelve lo que escribió y su código de salida.
func (current *harness) run(arguments ...string) (stdout string, stderr string, code int) {
	current.t.Helper()
	var out, problems bytes.Buffer
	code = Run(context.Background(), Environment{
		Args: arguments, Stdout: &out, Stderr: &problems,
		Now:    func() time.Time { return current.clock },
		Random: current.random,
		Sleep:  func(time.Duration) {},
	})
	return out.String(), problems.String(), code
}

// ok ejecuta un comando que debe terminar bien y devuelve lo que escribió.
func (current *harness) ok(arguments ...string) string {
	current.t.Helper()
	stdout, stderr, code := current.run(arguments...)
	if code != ExitOK {
		current.t.Fatalf("«%s» terminó con código %d:\n%s%s", strings.Join(arguments, " "), code, stdout, stderr)
	}
	return stdout
}

// session abre la carpeta de una instalación para revisar lo que guarda.
func (current *harness) session(folder string) *Session {
	current.t.Helper()
	environment := &Environment{
		Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
		Now: func() time.Time { return current.clock }, Random: current.random, Sleep: func(time.Duration) {},
	}
	session, err := openSession(environment, folder)
	if err != nil {
		current.t.Fatal(err)
	}
	return session
}

// newRestaurant crea una instalación con una base generada: días de historia, un rato de
// operación de hoy que deja cuentas abiertas y otro que cierra los turnos.
func newRestaurant(t *testing.T) (*harness, string) {
	t.Helper()
	current := newHarness(t)
	folder := filepath.Join(t.TempDir(), "sim-a")
	current.ok("identidad", "crear", "--carpeta", folder)
	current.ok("historial", "--carpeta", folder, "--cuentas", "260", "--legacy-ventas", "700", "--dias", "9", "--solo-generar")
	current.ok("operar", "--carpeta", folder, "--cuentas", "24")
	return current, folder
}

// checkRecord revisa un registro con el módulo de referencia del contrato y, además, que
// traiga todas las columnas de su tipo y ninguna que el contrato no conozca: así un nombre
// de columna mal escrito no pasa inadvertido.
func checkRecord(t *testing.T, record map[string]any) {
	t.Helper()
	recordType, _ := record["type"].(string)
	id, _ := record["id"].(string)
	var data json.RawMessage
	content, _ := record["data"].(map[string]any)
	if content != nil {
		encoded, err := json.Marshal(content)
		if err != nil {
			t.Fatal(err)
		}
		data = encoded
	}
	deleted, _ := record["deleted"].(bool)
	checked := cloudcontract.CheckRecord(&cloudcontract.Record{
		Type: recordType, ID: id, Version: intOf(record, "version"), Deleted: deleted, Data: data,
	})
	if checked.Type == nil {
		t.Fatalf("el contrato no conoce el tipo «%s»", recordType)
	}
	if checked.Problem != nil {
		t.Fatalf("el registro %s/%s iría a cuarentena: %s en «%s»: %s", recordType, id, checked.Problem.Code, checked.Problem.Column, checked.Problem.Message)
	}
	// Como AD-EL POS, el simulador arma cada registro solo con las columnas del contrato: la
	// nube no debe tener que descartar ninguna (contrato, sección 8.6).
	if len(checked.Dropped) > 0 {
		t.Fatalf("el registro %s/%s trae columnas que el contrato excluye de su tipo: %v", recordType, id, checked.Dropped)
	}
	if deleted {
		return
	}
	for _, column := range checked.Type.Columns {
		if _, present := content[column.Name]; !present {
			t.Fatalf("al registro %s/%s le falta la columna «%s»", recordType, id, column.Name)
		}
	}
	for name := range content {
		if checked.Type.Column(name) == nil {
			t.Fatalf("el registro %s/%s trae la columna «%s», que el contrato no tiene", recordType, id, name)
		}
	}
}

// TestGeneratedRecordsFollowTheContract comprueba que todo lo que el simulador genera es
// válido según el contrato, y que genera todos los tipos de registro.
func TestGeneratedRecordsFollowTheContract(t *testing.T) {
	current, folder := newRestaurant(t)
	current.clock = current.clock.Add(40 * time.Minute)
	current.ok("operar", "--carpeta", folder, "--cuentas", "12", "--cerrar-turno")
	session := current.session(folder)

	// Un corte de control, como el que arma «corte-control», y el que cierra la carga inicial.
	if id, tables := session.queueCheckpoint(); session.base.Get("ledger_checkpoint", id) == nil || tables != 6 {
		t.Fatalf("el corte de control debía quedar en el diario con sus 6 tablas y trae %d", tables)
	}
	closing, data := checkpointRecord(session.rng(), session.now(), legacyCheckpoint(session.state.Legacy, true))
	session.base.Put("ledger_checkpoint", closing, data)

	seen := map[string]int{}
	for _, entry := range session.base.entries {
		if isInternal(entry.Type) {
			continue
		}
		// El registro se revisa como viaja en cada flujo: después de pasar por JSON. Un
		// registro borrado no viaja en la carga inicial.
		for _, stream := range []string{cloudcontract.StreamHistory, cloudcontract.StreamLive} {
			if entry.Deleted && stream == cloudcontract.StreamHistory {
				continue
			}
			encoded, err := json.Marshal(recordOf(entry, stream))
			if err != nil {
				t.Fatal(err)
			}
			var record map[string]any
			decoder := json.NewDecoder(bytes.NewReader(encoded))
			decoder.UseNumber()
			if err := decoder.Decode(&record); err != nil {
				t.Fatal(err)
			}
			checkRecord(t, record)
		}
		seen[entry.Type]++
	}
	legacy := session.state.Legacy
	for index := 0; index < legacy.Sales; index++ {
		for _, record := range legacy.saleRecords(index) {
			checkRecord(t, record)
			seen[record["type"].(string)]++
		}
	}

	// El simulador no genera devoluciones: lo demás, todo.
	notGenerated := map[string]bool{"payment_refunds": true}
	for _, recordType := range cloudcontract.RecordTypes() {
		if seen[recordType.Name] == 0 && !notGenerated[recordType.Name] {
			t.Errorf("el simulador no genera ningún registro «%s»", recordType.Name)
		}
		if seen[recordType.Name] > 0 && notGenerated[recordType.Name] {
			t.Errorf("la lista de tipos no generados está vieja: sí hay «%s»", recordType.Name)
		}
	}
}

// amount lee un importe en centavos de una fila.
func amount(row *Entry, column string) int64 {
	return moneyOf(row.Data, column, 2)
}

// TestSalesFollowTheRulesOfTheLedger comprueba las reglas del libro de ventas de AD-EL POS
// sobre todo lo generado: la aritmética de cada renglón, el IVA por cuenta y tasa, que la
// venta reconocida coincide con lo cobrado y que cada tipo de renglón trae lo que le toca.
func TestSalesFollowTheRulesOfTheLedger(t *testing.T) {
	current, folder := newRestaurant(t)
	base := current.session(folder).base

	type group struct {
		account string
		rate    int64
	}
	netByGroup, baseByGroup, taxByGroup := map[group]int64{}, map[group]int64{}, map[group]int64{}
	netByAccount := map[string]int64{}
	kinds := map[string]int{}
	var sequence int64
	for _, row := range base.Rows("sales_recognitions") {
		gross, promotion, discount := amount(row, "gross"), amount(row, "promotion"), amount(row, "discount")
		courtesy, charge, net := amount(row, "courtesy"), amount(row, "charge"), amount(row, "net")
		if net != gross-promotion-discount-courtesy+charge {
			t.Fatalf("renglón %s: net no es gross − promotion − discount − courtesy + charge", row.ID)
		}
		if amount(row, "base")+amount(row, "tax") != net {
			t.Fatalf("renglón %s: base + tax no da net", row.ID)
		}
		rate := intOf(row.Data, "tax_rate")
		if rate != 0 && rate != 8 && rate != 16 {
			t.Fatalf("renglón %s: tasa de IVA %d", row.ID, rate)
		}
		if courtesy != 0 && !boolOf(row.Data, "is_courtesy") {
			t.Fatalf("renglón %s: trae cortesía sin ser de una cortesía", row.ID)
		}
		sequence++
		if intOf(row.Data, "sequence") != sequence {
			t.Fatalf("renglón %s: la secuencia del libro debía ser %d y es %d", row.ID, sequence, intOf(row.Data, "sequence"))
		}
		kind := textOf(row.Data, "source_kind")
		kinds[kind]++
		quantity := intOf(row.Data, "quantity")
		hasUnit, hasAdjustment := row.Data["unit_id"] != nil, row.Data["adjustment_id"] != nil
		switch kind {
		case "unit":
			if !hasUnit || hasAdjustment || quantity != 1 || boolOf(row.Data, "is_courtesy") || discount != 0 || courtesy != 0 || charge != 0 {
				t.Fatalf("renglón de unidad %s mal formado", row.ID)
			}
		case "allocation":
			if !hasUnit || !hasAdjustment || quantity != 0 || gross != 0 || promotion != 0 || charge != 0 || textOf(row.Data, "adjustment_scope") != "items" {
				t.Fatalf("renglón de descuento por partida %s mal formado", row.ID)
			}
		case "adjustment":
			if hasUnit || !hasAdjustment || quantity != 0 || gross != 0 || promotion != 0 || textOf(row.Data, "adjustment_scope") != "account" {
				t.Fatalf("renglón de ajuste general %s mal formado", row.ID)
			}
		default:
			t.Fatalf("renglón %s: source_kind «%s»", row.ID, kind)
		}
		key := group{account: textOf(row.Data, "account_id"), rate: rate}
		netByGroup[key] += net
		baseByGroup[key] += amount(row, "base")
		taxByGroup[key] += amount(row, "tax")
		netByAccount[key.account] += net
	}
	for _, kind := range []string{"unit", "allocation", "adjustment"} {
		if kinds[kind] == 0 {
			t.Errorf("no se generó ningún renglón «%s»", kind)
		}
	}
	// El IVA se calcula por cuenta y por tasa: base = redondeo(importe ÷ (1 + tasa)).
	for key, net := range netByGroup {
		wantBase, wantTax := splitTax(net, key.rate)
		if baseByGroup[key] != wantBase || taxByGroup[key] != wantTax {
			t.Fatalf("cuenta %s, tasa %d: el desglose es %d + %d y debía ser %d + %d",
				key.account, key.rate, baseByGroup[key], taxByGroup[key], wantBase, wantTax)
		}
	}

	// Los cobros: su aritmética, y un movimiento de caja por cada uno.
	paidByAccount := map[string]int64{}
	paymentsByAccount := map[string]int{}
	movements := map[string]*Entry{}
	for _, row := range base.Rows("cash_movements") {
		movements[textOf(row.Data, "payment_id")] = row
		if amount(row, "net_amount") != amount(row, "sale_amount")+amount(row, "tip_amount") {
			t.Fatalf("movimiento %s: net_amount no es sale_amount + tip_amount", row.ID)
		}
		if row.Data["refund_id"] != nil {
			t.Fatalf("movimiento %s: trae pago y devolución a la vez", row.ID)
		}
	}
	var withTip, cashWithChange int
	for _, row := range base.Rows("payments") {
		paid, tip, change := amount(row, "amount"), amount(row, "tip"), amount(row, "change_given")
		if boolOf(row.Data, "is_cash") {
			if row.Data["received"] == nil || change != amount(row, "received")-paid-tip || change < 0 {
				t.Fatalf("pago en efectivo %s: el cambio no es recibido − importe − propina", row.ID)
			}
			if change > 0 {
				cashWithChange++
			}
		} else if row.Data["received"] != nil || change != 0 {
			t.Fatalf("pago %s: sin efectivo no hay recibido ni cambio", row.ID)
		}
		if tip > 0 {
			withTip++
		}
		movement := movements[row.ID]
		if movement == nil || amount(movement, "sale_amount") != paid || amount(movement, "tip_amount") != tip {
			t.Fatalf("pago %s: no tiene su movimiento de caja con los mismos importes", row.ID)
		}
		account := textOf(row.Data, "account_id")
		paidByAccount[account] += paid
		paymentsByAccount[account]++
	}
	if withTip == 0 || cashWithChange == 0 {
		t.Errorf("faltan casos: %d pagos con propina y %d en efectivo con cambio", withTip, cashWithChange)
	}

	// Las cuentas: una cerrada tiene su venta reconocida, igual a lo cobrado; una abierta o
	// anulada no tiene venta.
	delivered := map[string]bool{}
	for _, row := range base.Rows("takeaway_deliveries") {
		delivered[row.ID] = true
	}
	states := map[string]int{}
	var mixed, takeawayWithCustomer int
	for _, row := range base.Rows("restaurant_accounts") {
		state := textOf(row.Data, "state")
		states[state]++
		net, recognized := netByAccount[row.ID]
		takeaway := textOf(row.Data, "mode") == "takeaway"
		if takeaway && row.Data["table_id"] != nil {
			t.Fatalf("cuenta %s: para llevar y con mesa", row.ID)
		}
		if takeaway && textOf(row.Data, "customer_name") != "" && textOf(row.Data, "phone") != "" {
			takeawayWithCustomer++
		}
		if (state == "closed") != (row.Data["closed_at"] != nil) {
			t.Fatalf("cuenta %s: estado «%s» y closed_at no coinciden", row.ID, state)
		}
		switch state {
		case "closed":
			if !recognized || net != paidByAccount[row.ID] {
				t.Fatalf("cuenta cerrada %s: venta reconocida %d y cobrado %d", row.ID, net, paidByAccount[row.ID])
			}
			if takeaway && !delivered[row.ID] {
				t.Fatalf("cuenta para llevar %s cerrada sin entregar", row.ID)
			}
		case "open", "voided":
			if recognized {
				t.Fatalf("cuenta %s en estado «%s» con venta reconocida", row.ID, state)
			}
		default:
			t.Fatalf("cuenta %s: estado «%s»", row.ID, state)
		}
		if paymentsByAccount[row.ID] > 1 {
			mixed++
		}
	}
	if states["closed"] == 0 || states["voided"] == 0 || states["open"] != 2 {
		t.Errorf("estados de las cuentas inesperados: %v", states)
	}
	if mixed == 0 || takeawayWithCustomer == 0 {
		t.Errorf("faltan casos: %d cuentas con pago mixto y %d para llevar con cliente y teléfono", mixed, takeawayWithCustomer)
	}
}

// TestOperationCoversTheCasesOfTheStage comprueba que la base generada trae los casos que
// pide la etapa: descuento, cortesía, cargo, ajuste cancelado, cuenta y unidades canceladas,
// unión de mesas, arqueos con diferencia, un insumo bajo su mínimo y la foto de las cuentas
// abiertas con un pedido pagado sin entregar.
func TestOperationCoversTheCasesOfTheStage(t *testing.T) {
	current, folder := newRestaurant(t)
	base := current.session(folder).base

	adjustments := map[string]int{}
	for _, row := range base.Rows("account_adjustments") {
		kind := textOf(row.Data, "kind")
		if boolOf(row.Data, "courtesy") {
			kind = "courtesy"
			if amount(row, "value") != 10000 {
				t.Errorf("la cortesía %s debía ser un descuento del 100 %%", row.ID)
			}
		}
		adjustments[kind+"/"+textOf(row.Data, "scope")]++
		if textOf(row.Data, "kind") == "charge" && row.Data["tax_rate"] == nil {
			t.Errorf("el cargo %s no trae tasa de IVA", row.ID)
		}
		if textOf(row.Data, "kind") == "discount" && row.Data["tax_rate"] != nil {
			t.Errorf("el descuento %s trae tasa de IVA", row.ID)
		}
	}
	for _, wanted := range []string{"discount/account", "discount/items", "courtesy/account", "charge/account"} {
		if adjustments[wanted] == 0 {
			t.Errorf("no se generó ningún ajuste «%s»: %v", wanted, adjustments)
		}
	}
	for recordType, minimum := range map[string]int{
		"account_adjustment_voids": 1, "payment_authorizations": 1, "account_cancellations": 1,
		"cash_closure_comments": 1, "cash_operations": 3, "takeaway_deliveries": 1,
	} {
		if base.Count(recordType) < minimum {
			t.Errorf("se esperaban al menos %d registros «%s» y hay %d", minimum, recordType, base.Count(recordType))
		}
	}

	events := map[string]int{}
	for _, row := range base.Rows("unit_cancellation") {
		events[textOf(row.Data, "event_kind")]++
	}
	if events["item.cancelled"] == 0 || events["item.modified"] == 0 || events["account.cancelled"] == 0 {
		t.Errorf("faltan unidades canceladas de los tres caminos: %v", events)
	}

	var unions int
	for _, row := range base.Rows("sales_recognitions") {
		if row.Data["table_union_id"] != nil {
			unions++
			if tables, ok := row.Data["table_union_tables"].([]any); !ok || len(tables) != 2 {
				t.Fatalf("renglón %s: la unión de mesas debía traer sus dos mesas", row.ID)
			}
		}
	}
	if unions == 0 {
		t.Error("no hay ventas sobre una unión de mesas")
	}

	// Los arqueos: diferencia = contado − esperado, y el esperado sale de los movimientos.
	cash := map[string]int64{}
	for _, row := range base.Rows("cash_shifts") {
		cash[row.ID] = amount(row, "opening_float")
	}
	for _, row := range base.Rows("cash_movements") {
		if boolOf(row.Data, "is_cash") {
			cash[textOf(row.Data, "shift_id")] += amount(row, "mxn_in") - amount(row, "mxn_out")
		} else if row.Data["mxn_in"] != nil || row.Data["mxn_out"] != nil {
			t.Fatalf("movimiento %s: sin efectivo no hay entradas ni salidas de efectivo", row.ID)
		}
	}
	for _, row := range base.Rows("cash_operations") {
		value := amount(row, "amount")
		if textOf(row.Data, "direction") == "out" {
			value = -value
		}
		cash[textOf(row.Data, "shift_id")] += value
	}
	results := map[string]int{}
	for _, row := range base.Rows("cash_shift_closures") {
		expected, counted, difference := amount(row, "expected_mxn"), amount(row, "counted_mxn"), amount(row, "difference_mxn")
		if expected != cash[row.ID] {
			t.Fatalf("arqueo %s: el efectivo esperado es %d y los movimientos dan %d", row.ID, expected, cash[row.ID])
		}
		if difference != counted-expected {
			t.Fatalf("arqueo %s: la diferencia no es contado − esperado", row.ID)
		}
		result := textOf(row.Data, "result_mxn")
		results[result]++
		if (result == "even") != (difference == 0) || (result == "over") != (difference > 0) || (result == "short") != (difference < 0) {
			t.Fatalf("arqueo %s: resultado «%s» con diferencia %d", row.ID, result, difference)
		}
		shift := base.Get("cash_shifts", row.ID)
		if shift == nil || textOf(shift.Data, "state") != "closed" || shift.Data["closed_at"] == nil {
			t.Fatalf("arqueo %s: su turno no quedó cerrado", row.ID)
		}
	}
	if results["even"] == 0 || results["short"] == 0 {
		t.Errorf("se esperaban arqueos que cuadran y alguno con faltante: %v", results)
	}

	// Un insumo queda por debajo de su mínimo.
	var low int
	for _, row := range base.Rows("inventory_stock") {
		level := base.Get("inventory_stock_levels", row.ID)
		if level != nil && moneyOf(row.Data, "quantity", 6) < moneyOf(level.Data, "min_stock", 6) {
			low++
		}
	}
	if low == 0 {
		t.Error("ningún insumo quedó por debajo de su mínimo")
	}

	// La foto de las cuentas abiertas: una mesa consumiendo y un pedido pagado sin entregar.
	snapshot := base.Get("open_accounts", "current")
	if snapshot == nil {
		t.Fatal("no hay foto de las cuentas abiertas")
	}
	accounts, _ := snapshot.Data["accounts"].([]any)
	var consuming, paidNotDelivered int
	for _, item := range accounts {
		account := item.(map[string]any)
		switch {
		case boolOf(account, "paid_not_delivered"):
			paidNotDelivered++
			if textOf(account, "mode") != "takeaway" || moneyOf(account, "balance", 2) != 0 {
				t.Errorf("el pedido pagado sin entregar debía ser para llevar y sin saldo: %v", account)
			}
		case moneyOf(account, "balance", 2) > 0:
			consuming++
		}
	}
	if len(accounts) != 2 || consuming != 1 || paidNotDelivered != 1 {
		t.Errorf("la foto debía traer una mesa con saldo y un pedido pagado sin entregar: %d cuentas", len(accounts))
	}
}

// TestItemVersionsMatchTheSales comprueba el tipo restaurant_item_versions: cada renglón de una
// unidad del libro de ventas apunta a una versión que existe, y la cotización de esa versión
// (quote_line) dice el mismo producto y los mismos importes que sus renglones.
func TestItemVersionsMatchTheSales(t *testing.T) {
	current, folder := newRestaurant(t)
	base := current.session(folder).base

	type sold struct {
		units int64
		gross int64
		net   int64
		name  string
	}
	byVersion := map[string]*sold{}
	for _, row := range base.Rows("sales_recognitions") {
		if textOf(row.Data, "source_kind") != "unit" {
			continue
		}
		version := textOf(row.Data, "version_id")
		if byVersion[version] == nil {
			byVersion[version] = &sold{name: textOf(row.Data, "product_name")}
		}
		byVersion[version].units++
		byVersion[version].gross += amount(row, "gross")
		byVersion[version].net += amount(row, "gross") - amount(row, "promotion")
	}
	if len(byVersion) == 0 {
		t.Fatal("el libro de ventas no trae renglones de unidades")
	}

	cancelled := map[string]int64{}
	for _, row := range base.Rows("unit_cancellation") {
		cancelled[textOf(row.Data, "version_id")]++
	}

	var pairs, withComplements int
	items := map[string]bool{}
	for _, row := range base.Rows("restaurant_item_versions") {
		if intOf(row.Data, "version") != 1 {
			t.Fatalf("versión %s: el simulador solo genera la versión 1 de cada partida", row.ID)
		}
		item := textOf(row.Data, "item_id")
		if items[item] {
			t.Fatalf("la partida %s tiene dos versiones 1", item)
		}
		items[item] = true
		quote, isObject := row.Data["quote_line"].(map[string]any)
		if !isObject {
			t.Fatalf("versión %s: quote_line no es un objeto", row.ID)
		}
		quantity := intOf(quote, "quantity")
		if quantity == 2 {
			pairs++
		}
		if groups, _ := quote["groups"].([]any); len(groups) > 0 {
			withComplements++
		}
		if moneyOf(quote, "subtotal", 2)-moneyOf(quote, "promotion", 2) != moneyOf(quote, "total", 2) {
			t.Fatalf("versión %s: subtotal − promoción no da el total", row.ID)
		}
		ledger := byVersion[row.ID]
		if ledger == nil {
			// Una partida de una cuenta abierta, cancelada o con todas sus unidades canceladas.
			continue
		}
		if ledger.name != textOf(quote, "name") {
			t.Fatalf("versión %s: la cotización dice «%s» y el libro «%s»", row.ID, textOf(quote, "name"), ledger.name)
		}
		if ledger.units+cancelled[row.ID] != quantity {
			t.Fatalf("versión %s: %d unidades vendidas y %d canceladas, pero la cotización dice %d",
				row.ID, ledger.units, cancelled[row.ID], quantity)
		}
		if cancelled[row.ID] == 0 {
			if ledger.gross != moneyOf(quote, "subtotal", 2) || ledger.net != moneyOf(quote, "total", 2) {
				t.Fatalf("versión %s: los importes del libro no son los de la cotización", row.ID)
			}
		}
		delete(byVersion, row.ID)
	}
	for version := range byVersion {
		t.Errorf("el libro apunta a la versión %s, que no está en restaurant_item_versions", version)
	}
	if pairs == 0 || withComplements == 0 {
		t.Errorf("se esperaban partidas de dos unidades (%d) y con complementos (%d)", pairs, withComplements)
	}
}

// TestCancellationsCarryTheFieldsForQuantityChanges comprueba los campos que «Modificaciones de
// cantidades» necesita de cada unit_cancellation: el evento que agrupa, la partida y su
// versión, la cantidad anterior y la mesa del momento.
func TestCancellationsCarryTheFieldsForQuantityChanges(t *testing.T) {
	current, folder := newRestaurant(t)
	base := current.session(folder).base

	type event struct {
		kind    string
		account string
		units   int
	}
	events := map[string]*event{}
	var reduced int
	for _, row := range base.Rows("unit_cancellation") {
		for _, column := range []string{"event_id", "item_id", "version_id", "quantity_before"} {
			if row.Data[column] == nil {
				t.Fatalf("unidad cancelada %s: falta «%s»", row.ID, column)
			}
		}
		if base.Get("restaurant_item_versions", textOf(row.Data, "version_id")) == nil {
			t.Fatalf("unidad cancelada %s: su versión no está en restaurant_item_versions", row.ID)
		}
		before := intOf(row.Data, "quantity_before")
		if before < 1 || before > 2 {
			t.Fatalf("unidad cancelada %s: cantidad anterior %d", row.ID, before)
		}
		kind := textOf(row.Data, "event_kind")
		if kind == "item.modified" {
			// Reducir la cantidad solo tiene sentido en una partida de más de una unidad.
			if before != 2 {
				t.Fatalf("unidad cancelada %s: se redujo una partida que tenía %d unidades", row.ID, before)
			}
			reduced++
		}
		// Todas las cuentas canceladas del simulador son de salón: traen su mesa.
		account := base.Get("restaurant_accounts", textOf(row.Data, "account_id"))
		if account == nil {
			t.Fatalf("unidad cancelada %s: no existe su cuenta", row.ID)
		}
		if account.Data["table_id"] != row.Data["table_id"] || row.Data["table_name"] == nil {
			t.Fatalf("unidad cancelada %s: la mesa no es la de su cuenta", row.ID)
		}
		id := textOf(row.Data, "event_id")
		if events[id] == nil {
			events[id] = &event{kind: kind, account: textOf(row.Data, "account_id")}
		}
		if events[id].kind != kind || events[id].account != textOf(row.Data, "account_id") {
			t.Fatalf("el evento %s mezcla cancelaciones de distinto origen o de distinta cuenta", id)
		}
		events[id].units++
	}
	if reduced == 0 {
		t.Error("ninguna cancelación redujo la cantidad de una partida")
	}
	// Cancelar una cuenta es un solo evento con todas sus unidades.
	perAccount := map[string]int{}
	var grouped int
	for _, current := range events {
		if current.kind != "account.cancelled" {
			continue
		}
		perAccount[current.account]++
		if current.units > 1 {
			grouped++
		}
	}
	for account, count := range perAccount {
		if count != 1 {
			t.Errorf("la cuenta cancelada %s tiene %d eventos de cancelación", account, count)
		}
	}
	if grouped == 0 {
		t.Error("ningún evento agrupó varias unidades canceladas")
	}
}

// TestCashShiftReports comprueba el tipo cash_shift_reports: cada turno cerrado tiene su corte
// de caja definitivo, que es el que cita su arqueo, y los cortes parciales de un turno se
// encadenan sin huecos desde que abrió.
func TestCashShiftReports(t *testing.T) {
	current, folder := newRestaurant(t)
	current.clock = current.clock.Add(40 * time.Minute)
	current.ok("operar", "--carpeta", folder, "--cuentas", "12", "--cerrar-turno")
	base := current.session(folder).base

	partials := map[string][]*Entry{}
	finals := map[string]*Entry{}
	for _, row := range base.Rows("cash_shift_reports") {
		shift := textOf(row.Data, "shift_id")
		if textOf(row.Data, "covered_to") < textOf(row.Data, "covered_from") {
			t.Fatalf("corte de caja %s: termina antes de empezar", row.ID)
		}
		switch textOf(row.Data, "kind") {
		case "final":
			if finals[shift] != nil || intOf(row.Data, "sequence") != 1 {
				t.Fatalf("corte de caja %s: un turno tiene un solo corte definitivo, con secuencia 1", row.ID)
			}
			finals[shift] = row
		case "partial":
			partials[shift] = append(partials[shift], row)
		default:
			t.Fatalf("corte de caja %s: clase «%s»", row.ID, textOf(row.Data, "kind"))
		}
	}
	if len(partials) == 0 {
		t.Fatal("ningún turno tiene cortes parciales de caja")
	}

	for _, closure := range base.Rows("cash_shift_closures") {
		final := finals[closure.ID]
		if final == nil || final.ID != textOf(closure.Data, "final_report_id") {
			t.Fatalf("turno %s: su arqueo no cita su corte de caja definitivo", closure.ID)
		}
		shift := base.Get("cash_shifts", closure.ID)
		if textOf(final.Data, "covered_from") != textOf(shift.Data, "opened_at") ||
			textOf(final.Data, "covered_to") != textOf(shift.Data, "closed_at") {
			t.Fatalf("turno %s: el corte definitivo no cubre el turno completo", closure.ID)
		}
	}
	for shiftID, reports := range partials {
		shift := base.Get("cash_shifts", shiftID)
		if shift == nil {
			t.Fatalf("hay cortes parciales de un turno que no existe: %s", shiftID)
		}
		bySequence := map[int64]*Entry{}
		for _, report := range reports {
			bySequence[intOf(report.Data, "sequence")] = report
		}
		from, previous := textOf(shift.Data, "opened_at"), any(nil)
		for sequence := int64(1); sequence <= int64(len(reports)); sequence++ {
			report := bySequence[sequence]
			if report == nil {
				t.Fatalf("turno %s: falta el corte parcial %d", shiftID, sequence)
			}
			if textOf(report.Data, "covered_from") != from || report.Data["previous_report_id"] != previous {
				t.Fatalf("turno %s: el corte parcial %d no continúa del anterior", shiftID, sequence)
			}
			from, previous = textOf(report.Data, "covered_to"), report.ID
		}
	}
}

// TestLegacyHistory comprueba el historial del sistema anterior: que siempre se calcula
// igual, que sus importes cumplen las reglas de AD-EL POS y que los totales guardados (los
// del corte de control) son los de sus filas.
func TestLegacyHistory(t *testing.T) {
	base := newBase()
	installedAt := time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC)
	legacy := newLegacy(base, rand.New(rand.NewPCG(7, 1)), 1300, installedAt)

	row := base.Get("legacy_import_batches", legacy.BatchID)
	if row == nil || textOf(row.Data, "status") != "completed" {
		t.Fatal("el lote de importación debía quedar en la base, completo")
	}

	four := func(data map[string]any, column string) int64 { return moneyOf(data, column, legacyScale) }
	ids := map[string]bool{}
	counts := map[string]int64{}
	var records, recognitionRows, recognitionNet, recognitionTax, paymentRows, paymentAmount int64
	statuses := map[string]int{}
	entryKinds := map[string]int{}
	netBySale, paidBySale := map[int64]int64{}, map[int64]int64{}
	sales := map[int64]map[string]any{}
	for index := 0; index < legacy.Sales; index++ {
		first, second := legacy.saleRecords(index), legacy.saleRecords(index)
		firstJSON, _ := json.Marshal(first)
		secondJSON, _ := json.Marshal(second)
		if !bytes.Equal(firstJSON, secondJSON) {
			t.Fatalf("la venta %d no se calcula igual dos veces", index)
		}
		for _, record := range first {
			records++
			recordType := record["type"].(string)
			counts[recordType]++
			unique := recordType + "/" + record["id"].(string)
			if ids[unique] {
				t.Fatalf("identificador repetido: %s", unique)
			}
			ids[unique] = true
			data := record["data"].(map[string]any)
			if textOf(data, "batch_id") != legacy.BatchID {
				t.Fatalf("%s no es del lote de importación", unique)
			}
			switch recordType {
			case "legacy_sales":
				status := textOf(data, "status")
				statuses[status]++
				sales[intOf(data, "legacy_id")] = data
				if (status == "paid") != (data["recognized_at"] != nil) || (status == "cancelled") != (data["cancelled_at"] != nil) {
					t.Fatalf("%s: el estado «%s» no coincide con sus fechas", unique, status)
				}
				if four(data, "amount_due") != four(data, "total")+four(data, "charge_amount")-four(data, "discount_amount") {
					t.Fatalf("%s: amount_due no es total + cargo − descuento", unique)
				}
				if four(data, "subtotal")+four(data, "tax") != four(data, "total") {
					t.Fatalf("%s: subtotal + tax no da total", unique)
				}
			case "legacy_sales_recognitions":
				recognitionRows++
				net := four(data, "net")
				recognitionNet += net
				recognitionTax += four(data, "tax")
				netBySale[intOf(data, "legacy_sale_id")] += net
				gross, discount, charge := four(data, "gross"), four(data, "discount"), four(data, "charge")
				if net != gross-discount+charge || net != four(data, "base")+four(data, "tax") {
					t.Fatalf("%s: la aritmética del renglón no cuadra", unique)
				}
				kind := textOf(data, "entry_kind")
				entryKinds[kind]++
				quantity := moneyOf(data, "quantity", 3)
				switch kind {
				case "line":
					if data["legacy_line_id"] == nil || discount != 0 || charge != 0 {
						t.Fatalf("%s: renglón de partida mal formado", unique)
					}
				case "discount":
					if quantity != 0 || gross != 0 || charge != 0 {
						t.Fatalf("%s: renglón de descuento mal formado", unique)
					}
				case "charge":
					if quantity != 0 || gross != 0 || discount != 0 {
						t.Fatalf("%s: renglón de cargo mal formado", unique)
					}
				default:
					t.Fatalf("%s: entry_kind «%s»", unique, kind)
				}
			case "legacy_payments":
				paymentRows++
				paymentAmount += four(data, "amount")
				paidBySale[intOf(data, "legacy_sale_id")] += four(data, "amount")
				switch textOf(data, "method") {
				case "cash", "card", "other":
				default:
					t.Fatalf("%s: forma de pago «%s»", unique, textOf(data, "method"))
				}
			}
		}
	}
	if records != legacy.Records || recognitionRows != legacy.RecognitionRows || recognitionNet != legacy.RecognitionNet ||
		recognitionTax != legacy.RecognitionTax || paymentRows != legacy.PaymentRows || paymentAmount != legacy.PaymentAmount {
		t.Errorf("los totales guardados del historial no son los de sus filas")
	}
	if statuses["paid"] == 0 || statuses["cancelled"] == 0 {
		t.Errorf("se esperaban ventas pagadas y canceladas: %v", statuses)
	}
	for _, kind := range []string{"line", "discount", "charge"} {
		if entryKinds[kind] == 0 {
			t.Errorf("no hay renglones «%s» en el libro del historial", kind)
		}
	}
	// Una venta pagada: lo reconocido es lo que se debía, y es lo que se pagó.
	for id, sale := range sales {
		due := four(sale, "amount_due")
		switch textOf(sale, "status") {
		case "paid":
			if netBySale[id] != due || paidBySale[id] != due {
				t.Fatalf("venta %d: se debían %d, se reconocieron %d y se pagaron %d", id, due, netBySale[id], paidBySale[id])
			}
		case "cancelled":
			if netBySale[id] != 0 || paidBySale[id] != 0 {
				t.Fatalf("venta cancelada %d con venta reconocida o pagos", id)
			}
		}
	}
	// Los conteos del lote de importación son los de sus filas.
	stored, _ := row.Data["counts"].(map[string]any)
	for recordType, count := range counts {
		if intOf(stored, recordType) != count {
			t.Errorf("el lote dice %d filas «%s» y hay %d", intOf(stored, recordType), recordType, count)
		}
	}
	for _, recordType := range []string{
		"legacy_sales", "legacy_sale_lines", "legacy_payments", "legacy_cancellations", "legacy_cash_shifts",
		"legacy_cash_withdrawals", "legacy_line_complements", "legacy_quantity_changes", "legacy_discounts",
		"legacy_cash_expenses", "legacy_sales_recognitions",
	} {
		if counts[recordType] == 0 {
			t.Errorf("el historial no trae filas «%s»", recordType)
		}
	}
}

// TestJournalSurvivesSaving comprueba que la base se lee del disco tal como se guardó: los
// mismos registros, con el mismo contenido byte por byte. De eso depende que un lote
// reenviado sea idéntico al que se armó.
func TestJournalSurvivesSaving(t *testing.T) {
	current, folder := newRestaurant(t)
	first := current.session(folder)
	second := current.session(folder)
	if len(first.base.entries) == 0 || len(first.base.entries) != len(second.base.entries) || first.base.position != second.base.position {
		t.Fatalf("el diario cambió al leerlo otra vez: %d y %d líneas", len(first.base.entries), len(second.base.entries))
	}

	// Una base recién generada (valores de Go) y la misma leída del disco (valores de JSON)
	// escriben los mismos registros.
	fresh := newBase()
	generator := rand.New(rand.NewPCG(11, 1))
	at := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	createWorld(fresh, generator, at)
	world, err := loadWorld(fresh)
	if err != nil {
		t.Fatal(err)
	}
	simulation := newSimulation(fresh, world, generator, at)
	simulation.RunDay(time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC), 30)
	if err := simulation.RunLive(at.Add(30*time.Hour), 12, false); err != nil {
		t.Fatal(err)
	}
	store, err := openFolder(filepath.Join(t.TempDir(), "base"), true)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.saveBase(fresh); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.loadBase()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.entries) != len(fresh.entries) {
		t.Fatalf("se guardaron %d líneas y se leyeron %d", len(fresh.entries), len(loaded.entries))
	}
	for index, entry := range fresh.entries {
		before, _ := json.Marshal(recordOf(entry, cloudcontract.StreamLive))
		after, _ := json.Marshal(recordOf(loaded.entries[index], cloudcontract.StreamLive))
		if !bytes.Equal(before, after) {
			t.Fatalf("la línea %d cambió al guardarse:\n%s\n%s", entry.Position, before, after)
		}
	}
	// Y la operación continúa igual sobre la base leída: mismas cajas, mismo efectivo.
	resumed := newSimulation(loaded, world, generator, at)
	if resumed.folio != simulation.folio || resumed.sequence != simulation.sequence || len(resumed.shifts) != len(simulation.shifts) {
		t.Errorf("la simulación no continúa donde se quedó: folio %d y %d", resumed.folio, simulation.folio)
	}
	for register, shift := range simulation.shifts {
		if other := resumed.shifts[register]; other == nil || other.Cash != shift.Cash || other.Movements != shift.Movements || other.Operations != shift.Operations {
			t.Errorf("el turno de la caja %s no se reconstruyó igual", register)
		}
	}
}

// TestLiveBatchesAreValid comprueba los lotes del flujo «live» sin enviarlos: se cortan por
// número de registros, pasan la validación del sobre del contrato, llevan secuencias
// consecutivas, y de un registro que cambió varias veces solo viaja su último estado.
func TestLiveBatchesAreValid(t *testing.T) {
	current, folder := newRestaurant(t)
	session := current.session(folder)
	// Como si la carga inicial ya estuviera completa y todo el diario fuera nuevo.
	session.state.Linked = true
	session.state.History.Complete = true
	session.state.Live.Cursor = 0
	prepared, err := session.prepareLive(400, false)
	if err != nil {
		t.Fatal(err)
	}
	if prepared < 5 || prepared != len(session.state.Pending) {
		t.Fatalf("se esperaban varios lotes y se armaron %d (%d pendientes)", prepared, len(session.state.Pending))
	}

	latest := map[string]int64{}
	for index, pending := range session.state.Pending {
		body, err := session.folder.readBatch(pending.File)
		if err != nil {
			t.Fatal(err)
		}
		batch, problem := cloudcontract.ParseBatch(body)
		if problem != nil {
			t.Fatalf("el lote %s no pasa la validación del contrato: %v", pending.File, problem)
		}
		if batch.Stream != cloudcontract.StreamLive || batch.Sequence != int64(index+1) || batch.BatchID != pending.BatchID {
			t.Fatalf("el lote %s no trae el flujo, la secuencia o el identificador que constan en el estado", pending.File)
		}
		if batch.DataEpoch != session.state.Epoch || len(batch.Records) == 0 || len(batch.Records) > 400 || len(batch.Records) != pending.Records {
			t.Fatalf("el lote %s trae %d registros", pending.File, len(batch.Records))
		}
		inBatch := map[string]bool{}
		for position := range batch.Records {
			record := &batch.Records[position]
			if checked := cloudcontract.CheckRecord(record); checked.Type == nil || checked.Problem != nil || len(checked.Dropped) > 0 {
				t.Fatalf("el registro %s/%s del lote %s no es válido, o trae columnas excluidas", record.Type, record.ID, pending.File)
			}
			unique := key(record.Type, record.ID)
			if inBatch[unique] {
				t.Fatalf("el registro %s viene dos veces en el lote %s", unique, pending.File)
			}
			inBatch[unique] = true
			if record.Version < latest[unique] {
				t.Fatalf("el registro %s viajó con una versión anterior a una ya enviada", unique)
			}
			latest[unique] = record.Version
		}
	}
	// Al final, de cada registro viajó su estado vigente.
	for _, recordType := range session.base.Types() {
		if isInternal(recordType) {
			continue
		}
		for _, row := range session.base.Rows(recordType) {
			if latest[key(recordType, row.ID)] != versionOf(row, cloudcontract.StreamLive) {
				t.Fatalf("del registro %s/%s no viajó su último estado", recordType, row.ID)
			}
		}
	}
	// Nada interno del simulador sale de la carpeta.
	for unique := range latest {
		if strings.HasPrefix(unique, internalPrefix) {
			t.Fatalf("un registro interno viajó en un lote: %s", unique)
		}
	}
}

// TestMoney comprueba la aritmética de importes.
func TestMoney(t *testing.T) {
	for _, item := range []struct {
		value int64
		scale int
		want  string
	}{{0, 2, "0.00"}, {5, 2, "0.05"}, {123456, 2, "1234.56"}, {-150, 2, "-1.50"}, {-5, 2, "-0.05"}, {1500000, 4, "150.0000"}, {7, 0, "7"}} {
		if got := formatScaled(item.value, item.scale); got != item.want {
			t.Errorf("formatScaled(%d, %d) = %s y debía ser %s", item.value, item.scale, got, item.want)
		}
		if back, err := parseScaled(item.want, item.scale); err != nil || back != item.value {
			t.Errorf("parseScaled(%s, %d) = %d, %v", item.want, item.scale, back, err)
		}
	}
	// El redondeo es «la mitad se aleja del cero», como round() de PostgreSQL.
	for _, item := range []struct{ numerator, denominator, want int64 }{
		{5, 10, 1}, {4, 10, 0}, {15, 10, 2}, {-5, 10, -1}, {-15, 10, -2}, {-4, 10, 0}, {10000, 116, 86}, {25, 2, 13},
	} {
		if got := roundDiv(item.numerator, item.denominator); got != item.want {
			t.Errorf("roundDiv(%d, %d) = %d y debía ser %d", item.numerator, item.denominator, got, item.want)
		}
	}
	// $116.00 con IVA del 16 % incluido son $100.00 más $16.00.
	if base, tax := splitTax(11600, 16); base != 10000 || tax != 1600 {
		t.Errorf("splitTax(11600, 16) = %d + %d", base, tax)
	}
	if base, tax := splitTax(9900, 0); base != 9900 || tax != 0 {
		t.Errorf("splitTax(9900, 0) = %d + %d", base, tax)
	}
	// Repartir nunca pierde ni inventa centavos.
	for _, item := range []struct {
		total   int64
		weights []int64
	}{{100, []int64{1, 1, 1}}, {1, []int64{5, 5}}, {999, []int64{10, 20, 70}}, {50, []int64{0, 7}}, {0, []int64{3, 4}}, {77, []int64{1}}} {
		shares := distribute(item.total, item.weights)
		var sum int64
		for _, share := range shares {
			sum += share
		}
		if len(shares) != len(item.weights) || sum != item.total {
			t.Errorf("distribute(%d, %v) = %v", item.total, item.weights, shares)
		}
	}
}

// --- Identidad y licencia ---------------------------------------------------------------

// repositoryFile devuelve la ruta de un archivo del repositorio.
func repositoryFile(parts ...string) string {
	return filepath.Join(append([]string{"..", "..", ".."}, parts...)...)
}

// TestFixtureIdentitiesMatchTheVectors comprueba que «identidad fixture» da las mismas
// instalaciones de prueba que los vectores del contrato.
func TestFixtureIdentitiesMatchTheVectors(t *testing.T) {
	raw, err := os.ReadFile(repositoryFile("contracts", "v1", "fixtures", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Installations []struct {
			Name      string `json:"name"`
			ServerID  string `json:"server_id"`
			SeedHex   string `json:"seed_hex"`
			PublicKey string `json:"public_key"`
		} `json:"installations"`
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors.Installations) != len(fixtureServerIDs) {
		t.Fatalf("los vectores traen %d instalaciones y el simulador conoce %d", len(vectors.Installations), len(fixtureServerIDs))
	}
	current := newHarness(t)
	for _, installation := range vectors.Installations {
		folder := filepath.Join(t.TempDir(), installation.Name)
		current.ok("identidad", "fixture", "--nombre", installation.Name, "--carpeta", folder)
		identity := current.session(folder).identity
		seed, _ := cloudcontract.DecodeBase64URL(identity.Seed)
		if identity.ServerID != installation.ServerID || identity.PublicKey != installation.PublicKey || hex.EncodeToString(seed) != installation.SeedHex {
			t.Errorf("la identidad «%s» no coincide con los vectores", installation.Name)
		}
		// Repetir el comando no cambia nada; pedir otra identidad en la misma carpeta falla.
		current.ok("identidad", "fixture", "--nombre", installation.Name, "--carpeta", folder)
	}
	folder := filepath.Join(t.TempDir(), "otra")
	current.ok("identidad", "fixture", "--nombre", "installation-fixture-a", "--carpeta", folder)
	if _, _, code := current.run("identidad", "fixture", "--nombre", "installation-fixture-b", "--carpeta", folder); code != ExitFailure {
		t.Errorf("cambiar la identidad de una carpeta debía fallar y dio %d", code)
	}
	if _, _, code := current.run("identidad", "fixture", "--nombre", "no-existe", "--carpeta", folder); code != ExitUsage {
		t.Errorf("una identidad de prueba desconocida debía ser un error de uso y dio %d", code)
	}
}

// TestLicenseRequestsMatchTheLicenseFixtures comprueba que la solicitud «.licreq» que arma
// el simulador es, byte por byte, la de los archivos de prueba del contrato de licencias.
func TestLicenseRequestsMatchTheLicenseFixtures(t *testing.T) {
	identity, err := fixtureIdentity("installation-fixture-a")
	if err != nil {
		t.Fatal(err)
	}
	request := licenseRequest{
		CreatedAt: "2026-11-16T06:00:00Z", ProductID: "adel_pos",
		ServerID: identity.ServerID, PublicKey: identity.PublicKey, AppVersion: "0.12.0",
	}
	const licenseID, activationID = "11111111-1111-4111-8111-111111111111", "33333333-3333-4333-8333-333333333333"
	cases := []licenseRequest{request, request, request}
	cases[0].Action, cases[0].RequestID, cases[0].LicenseKey = "activate", "44444444-4444-4444-8444-444444444441", "K7M-9R3X-6TVP-8CHD"
	cases[1].Action, cases[1].RequestID, cases[1].LicenseID, cases[1].ActivationID = "renew", "44444444-4444-4444-8444-444444444442", licenseID, activationID
	cases[2].Action, cases[2].RequestID, cases[2].LicenseID, cases[2].ActivationID = "deactivate", "44444444-4444-4444-8444-444444444443", licenseID, activationID
	for _, item := range cases {
		want, err := os.ReadFile(repositoryFile("third_party", "adelpos-license-contract-v1.1.1", "contracts", "v1", "fixtures", "requests", item.Action+".licreq"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := buildLicenseRequest(identity, item)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("la solicitud «%s» no es la del archivo de prueba:\n%s\n%s", item.Action, got, want)
		}
	}
}

// TestLicenseCommands comprueba los comandos de licencia: «licencia-dev» firma revisiones
// consecutivas de la misma licencia, «licreq» escribe una solicitud con firma válida y
// «licencia-importar» no acepta la licencia de otra instalación ni una revisión anterior.
func TestLicenseCommands(t *testing.T) {
	current := newHarness(t)
	folder := filepath.Join(t.TempDir(), "sim-a")
	other := filepath.Join(t.TempDir(), "sim-b")
	current.ok("identidad", "crear", "--carpeta", folder)
	current.ok("identidad", "crear", "--carpeta", other)
	if _, _, code := current.run("identidad", "crear", "--carpeta", folder); code != ExitFailure {
		t.Errorf("crear otra identidad en la misma carpeta debía fallar y dio %d", code)
	}

	current.ok("licencia-dev", "--carpeta", folder, "--cloud-dias", "45")
	session := current.session(folder)
	first, err := session.folder.loadLicense()
	if err != nil {
		t.Fatal(err)
	}
	firstSummary, err := readLicense(first)
	if err != nil {
		t.Fatal(err)
	}
	if firstSummary.Revision != 1 || firstSummary.ServerID != session.identity.ServerID || !firstSummary.Features["cloud"] {
		t.Fatalf("la primera licencia no es la esperada: %+v", firstSummary)
	}
	if until := firstSummary.FeatureTerms["cloud"].Until; until != cloudcontract.FormatInstant(current.clock.Add(45*24*time.Hour)) {
		t.Errorf("la función cloud debía durar 45 días y termina el %s", until)
	}
	current.ok("licencia-dev", "--carpeta", folder, "--sin-cloud")
	second, _ := session.folder.loadLicense()
	secondSummary, err := readLicense(second)
	if err != nil {
		t.Fatal(err)
	}
	if secondSummary.Revision != 2 || secondSummary.LicenseID != firstSummary.LicenseID ||
		secondSummary.ActivationID != firstSummary.ActivationID || secondSummary.Features["cloud"] {
		t.Errorf("la segunda licencia debía ser la revisión 2 de la misma, sin cloud: %+v", secondSummary)
	}

	// Importar: la revisión anterior no entra, y la de otra instalación tampoco.
	file := filepath.Join(t.TempDir(), "respuesta.lic")
	if err := os.WriteFile(file, []byte(first+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := current.run("licencia-importar", "--carpeta", folder, "--archivo", file); code != ExitFailure || !strings.Contains(stderr, "más nueva") {
		t.Errorf("importar una revisión anterior debía fallar: %d %s", code, stderr)
	}
	if _, stderr, code := current.run("licencia-importar", "--carpeta", other, "--archivo", file); code != ExitFailure || !strings.Contains(stderr, "otra instalación") {
		t.Errorf("importar la licencia de otra instalación debía fallar: %d %s", code, stderr)
	}
	current.ok("licencia-dev", "--carpeta", folder, "--revision", "9")
	third, _ := session.folder.loadLicense()
	if err := os.WriteFile(file, []byte(third), 0o600); err != nil {
		t.Fatal(err)
	}
	current.ok("licencia-dev", "--carpeta", folder, "--revision", "3")
	current.ok("licencia-importar", "--carpeta", folder, "--archivo", file)
	if stored, _ := session.folder.loadLicense(); stored != third {
		t.Error("la licencia importada no quedó guardada")
	}

	// La solicitud sin internet: un sobre con el contenido y su firma.
	output := filepath.Join(t.TempDir(), "solicitud.licreq")
	current.ok("licreq", "--carpeta", other, "--codigo-comercial", "K7M-9R3X-6TVP-8CHD", "--salida", output)
	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]string
	if err := json.Unmarshal(raw, &envelope); err != nil || len(envelope) != 3 || envelope["schema_version"] != "1.0" {
		t.Fatalf("el sobre de la solicitud no es el del contrato: %s", raw)
	}
	content, _ := cloudcontract.DecodeBase64URL(envelope["payload_b64u"])
	signature, _ := cloudcontract.DecodeBase64URL(envelope["signature_b64u"])
	var payload map[string]string
	if err := json.Unmarshal(content, &payload); err != nil {
		t.Fatal(err)
	}
	identity := current.session(other).identity
	publicKey, _ := cloudcontract.DecodeBase64URL(identity.PublicKey)
	if !ed25519.Verify(ed25519.PublicKey(publicKey), []byte(licenseRequestPrefix+envelope["payload_b64u"]), signature) {
		t.Error("la firma de la solicitud no es válida")
	}
	wanted := []string{"action", "app_version", "created_at", "installation_public_key", "license_key", "product_id", "request_id", "server_id"}
	var fields []string
	for field := range payload {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	if strings.Join(fields, ",") != strings.Join(wanted, ",") || payload["action"] != "activate" || payload["server_id"] != identity.ServerID ||
		payload["license_key"] != "K7M-9R3X-6TVP-8CHD" || payload["created_at"] != "2026-12-03T20:30:00Z" || !cloudcontract.IsUUIDv4(payload["request_id"]) {
		t.Errorf("el contenido de la solicitud no es el esperado: %v", payload)
	}
	// Renovar sin licencia en la carpeta no se puede, y el código comercial solo va al activar.
	if _, _, code := current.run("licreq", "--carpeta", other, "--accion", "renew"); code != ExitFailure {
		t.Errorf("una solicitud de renovación sin licencia debía fallar y dio %d", code)
	}
	if _, _, code := current.run("licreq", "--carpeta", folder, "--accion", "renew", "--codigo-comercial", "X"); code != ExitUsage {
		t.Errorf("el código comercial en una renovación debía ser un error de uso y dio %d", code)
	}
	current.ok("licreq", "--carpeta", folder, "--accion", "deactivate")

	// Las llaves de una nube local: con ese archivo la nube acepta una licencia de desarrollo,
	// y el servicio lo reconoce como llaves de prueba (solo arranca con él en localhost).
	keysFile := filepath.Join(t.TempDir(), "llaves-dev.json")
	current.ok("llaves-dev", "--salida", keysFile)
	export, err := licensing.LoadKeyExport(keysFile)
	if err != nil {
		t.Fatal(err)
	}
	if export.Environment != "test" || len(export.Keys) != 1 || len(export.FixtureKeysIn()) != 1 {
		t.Fatalf("el archivo de llaves no es el de una nube local: entorno %q, %d llaves", export.Environment, len(export.Keys))
	}
	current.ok("licencia-dev", "--carpeta", other)
	license, err := current.session(other).folder.loadLicense()
	if err != nil {
		t.Fatal(err)
	}
	installation := licensing.Installation{ServerID: identity.ServerID, PublicKey: identity.PublicKey}
	if _, err := licensing.VerifyForCloud(license, "test", export.Keys, installation, nil); err != nil {
		t.Errorf("una nube local no aceptaría la licencia de desarrollo: %v", err)
	}
	if _, _, code := current.run("llaves-dev"); code != ExitUsage {
		t.Errorf("«llaves-dev» sin --salida debía ser un error de uso y dio %d", code)
	}
	if _, _, code := current.run("llaves-dev", "--salida", keysFile, "--carpeta", folder); code != ExitUsage {
		t.Errorf("«llaves-dev» no lleva --carpeta: debía ser un error de uso y dio %d", code)
	}
}

// --- Restaurar y línea de comandos ------------------------------------------------------

// TestRestoreLosesTheLastAccounts comprueba «restaurar --perder»: la base regresa a antes de
// las últimas cuentas, estrena época y olvida lo enviado; y lo que se genere después trae
// identificadores distintos de los que se perdieron.
func TestRestoreLosesTheLastAccounts(t *testing.T) {
	current, folder := newRestaurant(t)
	before := current.session(folder)
	accounts := before.base.Rows("restaurant_accounts")
	total := len(accounts)
	lost := map[string]bool{}
	for _, row := range accounts[total-5:] {
		lost[row.ID] = true
	}
	// Todo lo que se escribió desde que se abrió la primera cuenta perdida.
	lostIDs := map[string]bool{}
	var cut int64
	for _, entry := range before.base.entries {
		if cut == 0 && entry.Type == "restaurant_accounts" && lost[entry.ID] {
			cut = entry.Position
		}
		if cut != 0 {
			lostIDs[entry.ID] = true
		}
	}

	output := current.ok("restaurar", "--carpeta", folder, "--perder", "5")
	if !strings.Contains(output, "últimas 5 cuentas") || !strings.Contains(output, "Época nueva") {
		t.Errorf("la salida de «restaurar» no explica lo que pasó:\n%s", output)
	}
	after := current.session(folder)
	if after.state.Epoch == before.state.Epoch || !cloudcontract.ValidDataEpoch(after.state.Epoch) {
		t.Errorf("la época debía cambiar: %s", after.state.Epoch)
	}
	if after.state.History.Started || after.state.Live.LastSequence != 0 || len(after.state.Pending) != 0 {
		t.Errorf("lo enviado debía olvidarse: %+v", after.state)
	}
	restored := after.base.Rows("restaurant_accounts")
	if len(restored) != total-5 {
		t.Fatalf("debían quedar %d cuentas y quedan %d", total-5, len(restored))
	}
	for _, row := range restored {
		if lost[row.ID] {
			t.Fatalf("la cuenta perdida %s sigue en la base", row.ID)
		}
	}
	// La foto de las cuentas abiertas corresponde a la base restaurada.
	open, err := openAccounts(after.base)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := after.base.Get("open_accounts", "current")
	if list, _ := snapshot.Data["accounts"].([]any); len(list) != len(open) {
		t.Errorf("la foto trae %d cuentas abiertas y la base tiene %d", len(list), len(open))
	}

	// La operación continúa: los folios siguen donde se quedó el respaldo y nada de lo nuevo
	// repite un identificador de lo perdido.
	position := after.base.position
	current.clock = current.clock.Add(20 * time.Minute)
	current.ok("operar", "--carpeta", folder, "--cuentas", "8")
	final := current.session(folder)
	var maxFolio int64
	for _, row := range final.base.Rows("restaurant_accounts") {
		if folio := intOf(row.Data, "folio"); folio > maxFolio {
			maxFolio = folio
		}
	}
	if maxFolio != int64(total-5+8) {
		t.Errorf("el último folio debía ser %d y es %d", total-5+8, maxFolio)
	}
	for _, entry := range final.base.After(position) {
		if entry.Type == "restaurant_accounts" || entry.Type == "payments" || entry.Type == "sales_recognitions" {
			if lostIDs[entry.ID] {
				t.Fatalf("después de restaurar se repitió el identificador %s de un registro perdido", entry.ID)
			}
		}
	}

	// Restaurar el respaldo de otra instalación: su base, con la identidad de esta carpeta.
	other := filepath.Join(t.TempDir(), "sim-b")
	current.ok("identidad", "crear", "--carpeta", other)
	current.ok("restaurar", "--carpeta", other, "--desde", folder)
	moved := current.session(other)
	// La base restaurada trae un cambio más que el respaldo: la foto nueva de las cuentas abiertas.
	if moved.base.position != final.base.position+1 || moved.base.Count("restaurant_accounts") != final.base.Count("restaurant_accounts") {
		t.Errorf("la base restaurada en otra instalación no es la del respaldo: %d y %d cambios", moved.base.position, final.base.position)
	}
	if moved.identity.ServerID == final.identity.ServerID || moved.state.Epoch == final.state.Epoch {
		t.Error("la otra instalación debía conservar su identidad y estrenar época")
	}
	if moved.state.Legacy == nil || moved.state.Legacy.BatchID != final.state.Legacy.BatchID {
		t.Error("el historial anterior debía venir en el respaldo")
	}
}

// TestCommandLine comprueba la ayuda y los errores de uso.
func TestCommandLine(t *testing.T) {
	current := newHarness(t)
	folder := filepath.Join(t.TempDir(), "sim-a")

	stdout, _, code := current.run("ayuda")
	if code != ExitOK {
		t.Fatalf("«ayuda» terminó con %d", code)
	}
	for name := range commands {
		if !strings.Contains(stdout, "  "+name+" ") {
			t.Errorf("la ayuda no menciona el comando «%s»", name)
		}
	}
	for _, item := range []struct {
		arguments []string
		code      int
		text      string
	}{
		{nil, ExitUsage, "Uso:"},
		{[]string{"bailar"}, ExitUsage, "no existe"},
		{[]string{"identidad"}, ExitUsage, "identidad crear"},
		{[]string{"identidad", "crear"}, ExitUsage, "falta --carpeta"},
		{[]string{"estado", "--carpeta", folder}, ExitFailure, "no existe"},
		{[]string{"operar", "--carpeta", folder, "--mesas", "3"}, ExitUsage, "no tiene la opción -mesas"},
		{[]string{"operar", "--carpeta", folder, "--cuentas"}, ExitUsage, "le falta su valor"},
		{[]string{"operar", "--carpeta", folder, "extra"}, ExitUsage, "no entiende «extra»"},
		{[]string{"historial", "--carpeta", folder, "--por-lote", "5001"}, ExitUsage, "--por-lote va de 1 a 5000"},
		{[]string{"vincular", "--carpeta", folder, "--clave", "CLD-X"}, ExitUsage, "le falta la opción --url"},
		{[]string{"vincular", "--carpeta", folder, "--url", "cloud.sicrat.com", "--clave", "CLD-X"}, ExitUsage, "--url debe ser"},
		{[]string{"vincular-auto", "--carpeta", folder}, ExitUsage, "le falta la opción --url"},
		{[]string{"vincular-auto", "--carpeta", folder, "--url", "cloud.sicrat.com"}, ExitUsage, "--url debe ser"},
		{[]string{"vincular-auto", "--carpeta", folder, "--clave", "CLD-X"}, ExitUsage, "no tiene la opción -clave"},
		{[]string{"reloj", "--carpeta", folder, "--desfase", "dos días"}, ExitUsage, "--desfase es una duración"},
		{[]string{"epoca-nueva", "--carpeta", folder, "--por-lote", "0"}, ExitUsage, "--por-lote va de 1 a 5000"},
		{[]string{"legacy-importar", "--carpeta", folder, "--legacy-ventas", "0"}, ExitUsage, "--legacy-ventas empieza en 1"},
	} {
		stdout, stderr, code := current.run(item.arguments...)
		if code != item.code || !strings.Contains(stdout+stderr, item.text) {
			t.Errorf("«%s» debía terminar con %d y decir «%s»: %d\n%s%s", strings.Join(item.arguments, " "), item.code, item.text, code, stdout, stderr)
		}
	}

	// Sin vinculación, los comandos que hablan con la nube lo explican.
	current.ok("identidad", "crear", "--carpeta", folder)
	for _, name := range []string{"corte-control", "repetir", "sin-internet", "copia", "desvincular", "licencia-entregar"} {
		_, stderr, code := current.run(name, "--carpeta", folder)
		if code != ExitFailure || !(strings.Contains(stderr, "vincular") || strings.Contains(stderr, "licencia")) {
			t.Errorf("«%s» sin vinculación debía fallar con una explicación: %d %s", name, code, stderr)
		}
	}
	// Sin base no hay época que cambiar ni instalación en la que importar el historial.
	for _, name := range []string{"epoca-nueva", "legacy-importar"} {
		if _, stderr, code := current.run(name, "--carpeta", folder); code != ExitFailure || !strings.Contains(stderr, "no tiene base") {
			t.Errorf("«%s» sin base debía fallar con una explicación: %d %s", name, code, stderr)
		}
	}
	// El estado y el reloj sí funcionan sin nube.
	if output := current.ok("estado", "--carpeta", folder); !strings.Contains(output, "Vinculada:          no") {
		t.Errorf("el estado local no es el esperado:\n%s", output)
	}
	current.ok("reloj", "--carpeta", folder, "--desfase", "48h")
	session := current.session(folder)
	if session.state.ClockOffsetSeconds != 48*3600 || !session.now().Equal(current.clock.Add(48*time.Hour)) {
		t.Errorf("el reloj no quedó corrido 48 horas: %d", session.state.ClockOffsetSeconds)
	}
	current.ok("reloj", "--carpeta", folder, "--desfase", "0")
	if current.session(folder).state.ClockOffsetSeconds != 0 {
		t.Error("el reloj no regresó a la hora real")
	}

	// «operar» sobre una carpeta sin base crea los catálogos y deja los cambios guardados.
	output := current.ok("operar", "--carpeta", folder, "--cuentas", "6")
	if !strings.Contains(output, "se crearon los catálogos") || !strings.Contains(output, "no está vinculada") {
		t.Errorf("la salida de «operar» sin base ni nube no es la esperada:\n%s", output)
	}
	if current.session(folder).base.Count("restaurant_accounts") != 6 {
		t.Error("debían quedar seis cuentas en la base")
	}
}
