package sim

import (
	"time"
)

// Los casos de cuentas que el simulador repite, y cómo se reparten en un día de operación.
// El caso de cada cuenta lo decide su folio: así cualquier cantidad de cuentas trae de todo,
// sin depender del azar.

// shiftForFolio escoge el turno abierto que le toca a un folio: alterna entre las cajas.
func (simulation *Simulation) shiftForFolio(folio int64) *Shift {
	return simulation.shiftFor(&Account{Folio: folio})
}

// randomTable escoge una mesa al azar.
func (simulation *Simulation) randomTable() []Table {
	return []Table{simulation.world.Tables[simulation.rng.IntN(len(simulation.world.Tables))]}
}

// cashFor devuelve con cuánto efectivo paga el cliente un importe: el billete de $50 que
// sigue, para que haya cambio.
func cashFor(due int64) int64 {
	if due%5000 == 0 {
		return due
	}
	return (due/5000 + 1) * 5000
}

// RunAccount simula una cuenta completa, de principio a fin. «pace» es el tiempo entre un
// paso y el siguiente. Los diez casos, según el último dígito del folio:
//
//	0  para llevar, pagado con tarjeta y entregado después
//	1  salón, pago mixto: mitad en efectivo y mitad con tarjeta
//	2  salón, tarjeta con propina del 10 %
//	3  salón, descuento general del 10 % (uno de cada dos, autorizado por un supervisor)
//	4  salón, una unidad cancelada antes de cobrar: se reduce la cantidad de una partida de
//	   dos unidades o se cancela una partida de una
//	5  salón, cuenta cancelada completa
//	6  salón, cortesía: se cierra sin cobro
//	7  salón, cuenta sobre una unión de dos mesas
//	8  salón, descuento del 20 % por partidas, pagado con transferencia
//	9  salón, efectivo con cambio (y, de vez en cuando, un cargo o un descuento cancelado)
func (simulation *Simulation) RunAccount(pace time.Duration) {
	world := simulation.world
	folio := simulation.folio + 1
	shift := simulation.shiftForFolio(folio)
	wait := func() { simulation.step(pace/2, pace) }
	some := func(low int, high int) int { return low + simulation.rng.IntN(high-low+1) }

	switch folio % 10 {
	case 0:
		account := simulation.openAccount(nil, shift)
		wait()
		simulation.order(account, some(1, 3))
		wait()
		// Se paga al pedir, pero no se cierra hasta entregarlo: la venta es del momento de la entrega.
		simulation.pay(account, shift, world.Card, account.balance(), 0, 0)
		wait()
		simulation.deliver(account, shift)

	case 1:
		account := simulation.openAccount(simulation.randomTable(), shift)
		wait()
		simulation.order(account, some(2, 4))
		wait()
		half := account.balance() / 2
		simulation.pay(account, shift, world.Cash, half, 0, half)
		wait()
		simulation.pay(account, shift, world.Card, account.balance(), 0, 0)

	case 2:
		account := simulation.openAccount(simulation.randomTable(), shift)
		wait()
		simulation.order(account, some(2, 4))
		wait()
		due := account.balance()
		simulation.pay(account, shift, world.Card, due, roundDiv(due*10, 100), 0)

	case 3:
		account := simulation.openAccount(simulation.randomTable(), shift)
		wait()
		simulation.order(account, some(2, 4))
		wait()
		simulation.discount(account, shift, 10, nil, false, world.DiscountReasons[0], folio%20 == 3)
		wait()
		due := account.balance()
		simulation.pay(account, shift, world.Cash, due, 0, cashFor(due))

	case 4:
		account := simulation.openAccount(simulation.randomTable(), shift)
		wait()
		// El pedido de tres unidades trae una partida de dos (posiciones 0 y 1) y otra de una
		// (posición 2).
		simulation.order(account, 3)
		wait()
		event := cancellation{
			EventID: simulation.uuid(), Kind: "item.modified", Reason: "El cliente pidió una menos.",
			Author: account.WaiterID, Device: account.DeviceID,
		}
		position := 1
		if folio%20 == 4 {
			// Una de cada dos: se cancela la partida de una unidad, antes de liberarla a cocina.
			event.Kind, event.Reason, position = "item.cancelled", "El cliente cambió de opinión.", 2
			account.Units[position].Released = false
		}
		simulation.cancelUnits(account, []int{position}, event)
		simulation.saveAccount(account)
		wait()
		due := account.balance()
		simulation.pay(account, shift, world.Cash, due, 0, due)

	case 5:
		account := simulation.openAccount(simulation.randomTable(), shift)
		wait()
		simulation.order(account, 2)
		wait()
		simulation.cancelAccount(account, shift, world.CancelReasons[int(folio/10)%len(world.CancelReasons)])

	case 6:
		account := simulation.openAccount(simulation.randomTable(), shift)
		wait()
		simulation.order(account, some(1, 2))
		wait()
		simulation.discount(account, shift, 100, nil, true, world.DiscountReasons[1], true)

	case 7:
		// La unión de mesas: Mesa 5 + Mesa 6.
		account := simulation.openAccount([]Table{world.Tables[4], world.Tables[5]}, shift)
		wait()
		simulation.order(account, some(3, 5))
		wait()
		due := account.balance()
		simulation.pay(account, shift, world.Cash, due, 0, due)

	case 8:
		account := simulation.openAccount(simulation.randomTable(), shift)
		wait()
		simulation.order(account, 3)
		wait()
		simulation.discount(account, shift, 20, []int{0, 1}, false, world.DiscountReasons[0], false)
		wait()
		simulation.pay(account, shift, world.Transfer, account.balance(), 0, 0)

	default:
		account := simulation.openAccount(simulation.randomTable(), shift)
		wait()
		simulation.order(account, some(1, 4))
		wait()
		switch folio % 50 {
		case 19:
			simulation.charge(account, shift, 3500, "Servicio en terraza")
		case 29:
			mistaken := simulation.discount(account, shift, 15, nil, false, world.DiscountReasons[0], false)
			wait()
			simulation.voidAdjustment(account, shift, mistaken)
		}
		due := account.balance()
		simulation.pay(account, shift, world.Cash, due, 0, cashFor(due))
	}
}

// openShifts abre los turnos que falten: siempre el de la primera caja y, con «both», también
// el de la segunda. Entre uno y otro pasa un rato de «low» a «high».
func (simulation *Simulation) openShifts(both bool, low time.Duration, high time.Duration) {
	world := simulation.world
	for position, register := range world.Registers {
		if position > 0 && !both {
			break
		}
		if simulation.shifts[register.ID] == nil {
			simulation.openShift(register, world.Cashiers[position%len(world.Cashiers)])
			simulation.step(low, high)
		}
	}
}

// closeShifts cierra todos los turnos abiertos con su arqueo. La mayoría cuadra; de vez en
// cuando uno cierra con faltante o con sobrante. Entre uno y otro pasa un rato de «low» a
// «high».
func (simulation *Simulation) closeShifts(low time.Duration, high time.Duration) {
	for _, register := range simulation.world.Registers {
		shift := simulation.shifts[register.ID]
		if shift == nil {
			continue
		}
		var difference int64
		switch {
		case simulation.closures%7 == 3:
			difference = -2000
		case simulation.closures%11 == 5:
			difference = 550
		}
		simulation.closeShift(shift, difference)
		simulation.step(low, high)
	}
}

// RunDay simula un día completo ya pasado: abre los turnos a la una de la tarde, atiende las
// cuentas repartidas hasta la noche y cierra los turnos con su arqueo. «day» es la
// medianoche de ese día en la zona horaria del restaurante.
func (simulation *Simulation) RunDay(day time.Time, accounts int) {
	opening := day.Add(13 * time.Hour)
	simulation.now = opening
	number := simulation.closures
	simulation.openShifts(accounts >= 8, time.Minute, 3*time.Minute)
	first := simulation.shifts[simulation.world.Registers[0].ID]
	if number%5 == 0 {
		simulation.cashOperation(first, "income", 50000, "Feria para dar cambio")
	}

	interval := 9*time.Hour + 30*time.Minute
	if accounts > 0 {
		interval /= time.Duration(accounts)
	}
	pace := interval / 8
	if pace > 4*time.Minute {
		pace = 4 * time.Minute
	}
	for index := 0; index < accounts; index++ {
		if scheduled := opening.Add(10*time.Minute + time.Duration(index)*interval); scheduled.After(simulation.now) {
			simulation.now = scheduled
		}
		simulation.RunAccount(pace)
		if index == accounts/2 && number%3 == 0 {
			simulation.cashOperation(first, "expense", 15000, "Compra urgente de limones")
		}
		// Uno de cada dos días, el cajero saca un corte parcial de caja a media tarde.
		if index == accounts/2 && number%2 == 0 {
			simulation.partialReport(first)
		}
	}

	if closing := day.Add(23*time.Hour + 30*time.Minute); closing.After(simulation.now) {
		simulation.now = closing
	}
	// Antes de contar, el cajero manda a resguardo lo que pasa de $3,000.00.
	if first.Cash > 300000 {
		simulation.cashOperation(first, "withdrawal", 200000, "Retiro parcial a resguardo")
		simulation.step(time.Minute, 3*time.Minute)
	}
	simulation.closeShifts(time.Minute, 4*time.Minute)
}

// RunLive simula un rato de operación de hoy, que termina en «now»: termina lo que quedó
// pendiente, atiende «accounts» cuentas y deja dos abiertas (una mesa consumiendo y un
// pedido para llevar pagado sin entregar). Con closeShift cierra los turnos al final.
//
// El rato simulado va de la última actividad de la base hasta «now». Entre una operación y la
// siguiente pasan unos ocho segundos; si el rato disponible es más corto (dos comandos
// seguidos), el paso se acorta para que nada quede con una hora del futuro.
func (simulation *Simulation) RunLive(now time.Time, accounts int, closeShift bool) error {
	start := now.Add(-time.Duration(accounts+6) * time.Minute)
	if simulation.now.Before(start) {
		simulation.now = start
	}
	pace := 8 * time.Second
	// Cada cuenta da cuatro pasos como máximo; el resto es abrir y cerrar turnos.
	steps := time.Duration(6*accounts + 40)
	if window := now.Sub(simulation.now); window < steps*pace {
		pace = window / steps
	}
	if pace < 2*time.Millisecond {
		pace = 2 * time.Millisecond
	}
	simulation.openShifts(accounts >= 8, pace, 2*pace)

	// Lo que quedó abierto de la vez anterior: la mesa paga y el pedido se entrega.
	pending, err := openAccounts(simulation.base)
	if err != nil {
		return err
	}
	for _, account := range pending {
		shift := simulation.shiftFor(account)
		simulation.step(pace/2, pace)
		if due := account.balance(); due > 0 {
			simulation.pay(account, shift, simulation.world.Cash, due, 0, cashFor(due))
		}
		if account.Mode == "takeaway" && !account.Delivered {
			simulation.step(pace/2, pace)
			simulation.deliver(account, shift)
		}
	}

	leaveOpen := 0
	if accounts >= 4 {
		leaveOpen = 2
	}
	for index := 0; index < accounts-leaveOpen; index++ {
		simulation.step(pace/2, pace)
		simulation.RunAccount(pace)
		// A la mitad, la primera caja abierta saca un corte parcial de caja.
		if index == (accounts-leaveOpen)/2 && accounts >= 4 {
			if shift := simulation.shiftForFolio(0); shift != nil {
				simulation.partialReport(shift)
			}
		}
	}
	if leaveOpen > 0 {
		// Una mesa que sigue consumiendo.
		simulation.step(pace/2, pace)
		table := simulation.openAccount(simulation.randomTable(), simulation.shiftForFolio(simulation.folio+1))
		simulation.order(table, 2)
		// Un pedido para llevar ya pagado que todavía no se entrega: sigue abierto, y su venta
		// no se reconoce hasta la entrega.
		simulation.step(pace/2, pace)
		shift := simulation.shiftForFolio(simulation.folio + 1)
		takeaway := simulation.openAccount(nil, shift)
		simulation.order(takeaway, 2)
		simulation.step(pace/2, pace)
		simulation.pay(takeaway, shift, simulation.world.Card, takeaway.balance(), 0, 0)
	}

	simulation.consumeStock()
	if closeShift {
		simulation.step(pace, 2*pace)
		simulation.closeShifts(pace, 2*pace)
	}
	if now.After(simulation.now) {
		simulation.now = now
	}
	return simulation.snapshotOpenAccounts()
}

// consumeStock descuenta existencias de los dos primeros insumos: es el consumo de lo
// vendido. La existencia nunca baja de cero.
func (simulation *Simulation) consumeStock() {
	for position, item := range simulation.world.Stock {
		if position >= 2 {
			break
		}
		id := item.ID + ":" + item.WarehouseID
		current := simulation.base.Get("inventory_stock", id)
		if current == nil {
			continue
		}
		// Las existencias tienen seis decimales.
		quantity := moneyOf(current.Data, "quantity", 6) - int64(50+simulation.rng.IntN(200))*1000000
		if quantity < 0 {
			quantity = 0
		}
		simulation.base.Put("inventory_stock", id, map[string]any{
			"item_id": item.ID, "warehouse_id": item.WarehouseID, "quantity": formatScaled(quantity, 6),
			"updated_at": instant(simulation.now),
		})
	}
}
