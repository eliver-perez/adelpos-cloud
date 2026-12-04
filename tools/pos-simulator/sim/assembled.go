package sim

import (
	"crypto/sha256"
	"encoding/binary"
	"math/rand/v2"
	"time"
)

// Los registros que arma el punto de venta: no copian una tabla, sino que resumen varias.
// Son «open_accounts» (la foto de las cuentas abiertas), «ledger_checkpoint» (el corte de
// control) y «unit_cancellation», que se escribe al cancelar una unidad (ver operation.go).

// snapshotOpenAccounts escribe la foto de las cuentas abiertas en este momento. Siempre es
// el mismo registro («current»): cada foto reemplaza a la anterior.
func (simulation *Simulation) snapshotOpenAccounts() error {
	accounts, err := openAccounts(simulation.base)
	if err != nil {
		return err
	}
	list := make([]any, 0, len(accounts))
	for _, account := range accounts {
		var tableID, tableName, areaID, areaName, unionID, unionName any
		if account.Table != nil {
			tableID, tableName, areaID, areaName = account.Table.ID, account.Table.Name, account.Table.AreaID, account.Table.AreaName
		}
		if account.UnionID != "" {
			unionID, unionName = account.UnionID, account.UnionName
		}
		total := account.total()
		list = append(list, map[string]any{
			"account_id": account.ID, "folio": account.Folio, "mode": account.Mode, "origin": account.Origin,
			"name": account.Name, "customer_name": account.CustomerName, "phone": account.Phone,
			"table_id": tableID, "table_name": tableName, "table_union_id": unionID, "table_union_name": unionName,
			"area_id": areaID, "area_name": areaName, "assigned_user_id": account.WaiterID,
			"opened_at": account.CreatedAt, "reopened": false,
			// Para llevar, cobrado completo y sin entregar: sigue abierto hasta la entrega.
			"paid_not_delivered": account.Mode == "takeaway" && account.activeUnits() > 0 && account.balance() == 0 && !account.Delivered,
			"units":              account.activeUnits(), "total": cents(total), "paid": cents(account.Paid),
			"balance": cents(total - account.Paid),
		})
	}
	simulation.base.Put("open_accounts", "current", map[string]any{
		"taken_at": instant(simulation.now), "accounts": list,
	})
	return nil
}

// sumColumn suma una columna de importes de las filas, con «scale» decimales.
func sumColumn(rows []*Entry, column string, scale int) int64 {
	var total int64
	for _, row := range rows {
		total += moneyOf(row.Data, column, scale)
	}
	return total
}

// operationCheckpoint calcula las tablas de un corte de control de la operación: cuántos
// renglones tiene cada tabla principal y cuánto suman sus importes. La nube calcula lo mismo
// con lo que ha recibido; si no coincide, algo se perdió o se duplicó en el camino.
func operationCheckpoint(base *Base) []any {
	recognitions := base.Rows("sales_recognitions")
	var maxSequence int64
	for _, row := range recognitions {
		if sequence := intOf(row.Data, "sequence"); sequence > maxSequence {
			maxSequence = sequence
		}
	}
	payments := base.Rows("payments")
	refunds := base.Rows("payment_refunds")
	movements := base.Rows("cash_movements")
	return []any{
		map[string]any{
			"table": "sales_recognitions", "rows": len(recognitions),
			"sums": map[string]any{
				"gross": cents(sumColumn(recognitions, "gross", 2)), "net": cents(sumColumn(recognitions, "net", 2)),
				"base": cents(sumColumn(recognitions, "base", 2)), "tax": cents(sumColumn(recognitions, "tax", 2)),
			},
			"max_sequence": maxSequence, "batch_id": nil,
		},
		map[string]any{
			"table": "payments", "rows": len(payments),
			"sums": map[string]any{
				"amount": cents(sumColumn(payments, "amount", 2)), "tip": cents(sumColumn(payments, "tip", 2)),
			},
			"max_sequence": nil, "batch_id": nil,
		},
		map[string]any{
			"table": "payment_refunds", "rows": len(refunds),
			"sums": map[string]any{
				"amount": cents(sumColumn(refunds, "amount", 2)), "tip": cents(sumColumn(refunds, "tip", 2)),
			},
			"max_sequence": nil, "batch_id": nil,
		},
		map[string]any{
			"table": "cash_movements", "rows": len(movements),
			"sums":         map[string]any{"net_amount": cents(sumColumn(movements, "net_amount", 2))},
			"max_sequence": nil, "batch_id": nil,
		},
	}
}

// legacyCheckpoint calcula las tablas de un corte de control del historial del sistema
// anterior.
//
// Con onlyBatch el corte se limita a su lote de importación (batch_id): es el que cierra la
// carga inicial. Sin él cuenta las tablas completas, como cualquier otro corte. En la base
// solo están las filas del lote vigente (al reemplazar un lote, AD-EL POS borra sus filas),
// así que la nube debe comparar contra los lotes vigentes y no contar las filas que conserva
// de los reemplazados.
func legacyCheckpoint(legacy *LegacyState, onlyBatch bool) []any {
	var batchID any
	if onlyBatch {
		batchID = legacy.BatchID
	}
	return []any{
		map[string]any{
			"table": "legacy_sales_recognitions", "rows": legacy.RecognitionRows,
			"sums": map[string]any{
				"net": formatScaled(legacy.RecognitionNet, 4), "tax": formatScaled(legacy.RecognitionTax, 4),
			},
			"max_sequence": nil, "batch_id": batchID,
		},
		map[string]any{
			"table": "legacy_payments", "rows": legacy.PaymentRows,
			"sums":         map[string]any{"amount": formatScaled(legacy.PaymentAmount, 4)},
			"max_sequence": nil, "batch_id": batchID,
		},
	}
}

// checkpointRecord arma un registro «ledger_checkpoint» con las tablas dadas.
func checkpointRecord(rng *rand.Rand, takenAt time.Time, tables []any) (id string, data map[string]any) {
	return newUUID(rng), map[string]any{"taken_at": instant(takenAt), "tables": tables}
}

// dailyCheckpointDelay devuelve el retraso fijo de una instalación para su corte de control
// diario: de 0 a 119 minutos, calculado con su server_id (los primeros 4 bytes de su SHA-256,
// módulo 120). Así cada restaurante manda su corte siempre a la misma hora, y los de todos
// los restaurantes quedan repartidos en dos horas (contrato, sección 12.3).
func dailyCheckpointDelay(serverID string) time.Duration {
	sum := sha256.Sum256([]byte(serverID))
	return time.Duration(binary.BigEndian.Uint32(sum[:4])%120) * time.Minute
}

// dailyCheckpointClock devuelve la hora local a la que esta instalación manda su corte de
// control diario: la hora de inicio del día del restaurante
// (inventory_settings.operating_day_cutoff) más su retraso fijo. Devuelve también las dos
// partes. Si la base no trae la hora de inicio del día, usa la de AD-EL POS: las 05:00.
func dailyCheckpointClock(base *Base, serverID string) (clock string, cutoff string, delay time.Duration) {
	start := time.Date(2000, 1, 1, 5, 0, 0, 0, time.UTC)
	if settings := base.Get("inventory_settings", "inventory_settings"); settings != nil {
		if parsed, err := time.Parse("15:04:05", textOf(settings.Data, "operating_day_cutoff")); err == nil {
			start = parsed
		}
	}
	delay = dailyCheckpointDelay(serverID)
	return start.Add(delay).Format("15:04"), start.Format("15:04"), delay
}
