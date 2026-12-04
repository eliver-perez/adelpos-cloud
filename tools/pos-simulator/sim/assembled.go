package sim

import (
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
// anterior, limitado a su lote de importación.
func legacyCheckpoint(legacy *LegacyState) []any {
	return []any{
		map[string]any{
			"table": "legacy_sales_recognitions", "rows": legacy.RecognitionRows,
			"sums": map[string]any{
				"net": formatScaled(legacy.RecognitionNet, 4), "tax": formatScaled(legacy.RecognitionTax, 4),
			},
			"max_sequence": nil, "batch_id": legacy.BatchID,
		},
		map[string]any{
			"table": "legacy_payments", "rows": legacy.PaymentRows,
			"sums":         map[string]any{"amount": formatScaled(legacy.PaymentAmount, 4)},
			"max_sequence": nil, "batch_id": legacy.BatchID,
		},
	}
}

// checkpointRecord arma un registro «ledger_checkpoint» con las tablas dadas.
func checkpointRecord(rng *rand.Rand, takenAt time.Time, tables []any) (id string, data map[string]any) {
	return newUUID(rng), map[string]any{"taken_at": instant(takenAt), "tables": tables}
}
