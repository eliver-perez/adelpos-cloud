package main

// Un ejemplo válido de cada tipo de registro, con valores coherentes entre sí: el mismo
// restaurante, la misma cuenta, el mismo turno. Los importes cumplen las reglas de AD-EL POS:
// IVA incluido al 16 %, base + impuesto = neto.

import (
	"sort"

	cloudcontract "adelpos.example/cloud-contract"
)

// example es un registro de ejemplo: su tipo, su identificador y los valores que se ponen
// encima de los valores neutros de cloudcontract.SampleData.
type example struct {
	Type string
	ID   string
	Data map[string]any
}

// at devuelve un instante del 1 de diciembre de 2026 (UTC), el día de los ejemplos.
func at(clock string) string {
	return "2026-12-01T" + clock + "Z"
}

// u es un atajo de fixedUUID para los identificadores de los ejemplos.
func u(label string) string {
	return fixedUUID("example " + label)
}

// examples devuelve un ejemplo por cada tipo de registro, en el orden del contrato.
func examples() []example {
	legacyBatch := u("legacy-batch")
	list := []example{
		// ----- Configuración -----
		{"establishment", "establishment", map[string]any{
			"name": "La Terraza de Pruebas", "timezone": "America/Mexico_City", "currency": "MXN",
			"phone": "55 5555 0100", "email": "contacto@example.com",
			"address": "Av. Siempre Viva 742, Ciudad de México", "updated_at": at("12:00:00"),
		}},
		{"inventory_settings", "inventory_settings", map[string]any{
			"operating_day_cutoff": "05:00:00", "revision": 1, "updated_at": at("12:00:00"),
		}},
		{"payment_settings", "payment_settings", map[string]any{
			"tax_rate": 16, "shared_shifts": false, "refund_authorization_threshold": "500.00",
			"cash_limit_mxn": "5000.00", "cash_limit_usd": nil, "revision": 3, "updated_at": at("12:00:00"),
		}},
		{"establishment_features", "inventory", map[string]any{
			"code": "inventory", "enabled": true, "enabled_at": at("12:00:00"), "revision": 2,
			"updated_at": at("12:00:00"),
		}},

		// ----- Catálogos -----
		{"users", u("user-waiter"), map[string]any{
			"id": u("user-waiter"), "username": "ana", "display_name": "Ana López", "short_name": "Ana",
			"role_id": u("role-waiter"), "active": true, "created_at": at("12:00:00"), "updated_at": at("12:00:00"),
		}},
		{"roles", u("role-waiter"), map[string]any{
			"id": u("role-waiter"), "code": "waiter", "name": "Mesero",
		}},
		{"devices", u("device-1"), map[string]any{
			"id": u("device-1"), "name": "Caja principal", "kind": "desktop", "register_id": u("register-1"),
			"created_at": at("12:00:00"),
		}},
		{"registers", u("register-1"), map[string]any{
			"id": u("register-1"), "name": "Caja 1", "description": "Caja de la entrada", "active": true,
			"created_at": at("12:00:00"),
		}},
		{"restaurant_areas", u("area-1"), map[string]any{
			"id": u("area-1"), "name": "Terraza", "description": "", "sort_order": 1, "active": true,
			"revision": 1, "updated_at": at("12:00:00"),
		}},
		{"restaurant_tables", u("table-4"), map[string]any{
			"id": u("table-4"), "area_id": u("area-1"), "name": "Mesa 4", "seats": 4, "active": true,
			"out_of_service": false, "revision": 1, "updated_at": at("12:00:00"),
		}},
		{"catalog_categories", u("category-tacos"), map[string]any{
			"id": u("category-tacos"), "name": "Tacos", "description": "", "active": true, "sort_order": 1,
			"revision": 1, "updated_at": at("12:00:00"),
		}},
		{"catalog_products", u("product-pastor"), map[string]any{
			"id": u("product-pastor"), "category_id": u("category-tacos"), "name": "Tacos al pastor (orden)",
			"description": "Cinco tacos con piña", "code": "TAC-001", "kind": "product", "base_price": "85.00",
			"active": true, "archived": false, "temporary_unavailable": false, "sort_order": 1, "revision": 4,
			"updated_at": at("12:00:00"), "tax_rate": 16, "price_can_decrease": false,
		}},
		{"catalog_variants", u("variant-queso"), map[string]any{
			"id": u("variant-queso"), "product_id": u("product-pastor"), "name": "Con queso",
			"code": "TAC-001-Q", "price": "95.00", "active": true,
		}},
		{"catalog_price_lists", u("price-list-1"), map[string]any{
			"id": u("price-list-1"), "name": "General", "active": true, "is_default": true, "revision": 1,
			"updated_at": at("12:00:00"),
		}},
		{"payment_methods", u("method-cash"), map[string]any{
			"id": u("method-cash"), "code": "cash", "name": "Efectivo", "icon": "cash", "active": true,
			"sort_order": 1, "is_cash": true, "reference_mode": "none", "allows_tip": true, "allows_refund": true,
			"revision": 1, "created_at": at("12:00:00"), "updated_at": at("12:00:00"),
		}},
		{"discount_reasons", u("discount-reason-1"), map[string]any{
			"id": u("discount-reason-1"), "name": "Cliente frecuente", "requires_description": false,
			"active": true, "sort_order": 1, "revision": 1, "created_at": at("12:00:00"), "updated_at": at("12:00:00"),
		}},
		{"account_cancel_reasons", u("cancel-reason-1"), map[string]any{
			"id": u("cancel-reason-1"), "name": "El cliente se retiró", "requires_description": false,
			"prepared_is_waste": true, "active": true, "sort_order": 1, "revision": 1,
			"created_at": at("12:00:00"), "updated_at": at("12:00:00"),
		}},
		{"cash_expense_categories", u("expense-category-1"), map[string]any{
			"id": u("expense-category-1"), "name": "Insumos urgentes", "active": true, "sort_order": 1,
			"revision": 1, "updated_at": at("12:00:00"),
		}},

		// ----- Operación -----
		{"restaurant_accounts", u("account-1001"), map[string]any{
			"id": u("account-1001"), "folio": 1001, "mode": "dine_in", "name": "Mesa 4",
			"table_id": u("table-4"), "price_list_id": u("price-list-1"), "customer_name": "Carlos Pérez",
			"phone": "55 5555 0123", "origin": "Mostrador", "notes": "Sin cebolla", "state": "closed",
			"opened_by": u("user-waiter"), "assigned_user_id": u("user-waiter"), "device_id": u("device-1"),
			"created_at": at("17:05:10.250000"), "updated_at": at("18:10:42.125000"), "revision": 5,
			"closed_at": at("18:10:42.125000"),
		}},
		{"sales_recognitions", u("recognition-1"), map[string]any{
			"id": u("recognition-1"), "sequence": 1, "closing_id": u("closing-1001"),
			"recognition_kind": "initial", "recognized_at": at("18:10:42.125000"),
			"account_id": u("account-1001"), "account_folio": 1001, "mode": "dine_in", "origin": "Mostrador",
			"table_id": u("table-4"), "table_name": "Mesa 4", "area_id": u("area-1"), "area_name": "Terraza",
			"responsible_user_id": u("user-waiter"), "shift_id": u("shift-1"), "register_id": u("register-1"),
			"actor_id": u("user-waiter"), "device_id": u("device-1"), "operation_id": u("operation-close-1001"),
			"source_kind": "unit", "unit_id": u("unit-1"), "version_id": u("version-1"), "order_id": u("order-1"),
			"product_id": u("product-pastor"), "product_name": "Tacos al pastor (orden)", "product_code": "TAC-001",
			"product_kind": "product", "category_id": u("category-tacos"), "category_name": "Tacos",
			"price_list_id": u("price-list-1"), "price_list_name": "General", "is_courtesy": false,
			"tax_rate": 16, "quantity": 1, "gross": "85.00", "promotion": "0.00", "discount": "0.00",
			"courtesy": "0.00", "charge": "0.00", "net": "85.00", "base": "73.28", "tax": "11.72",
			"recorded_at": at("18:10:42.125000"),
		}},
		{"takeaway_deliveries", u("account-1002"), map[string]any{
			"account_id": u("account-1002"), "actor_id": u("user-waiter"), "device_id": u("device-1"),
			"operation_id": u("operation-deliver-1002"), "delivered_at": at("19:30:00"),
		}},
		{"payments", u("payment-1"), map[string]any{
			"id": u("payment-1"), "account_id": u("account-1001"), "shift_id": u("shift-1"),
			"register_id": u("register-1"), "method_id": u("method-cash"), "method_name": "Efectivo",
			"is_cash": true, "kind": "general", "amount": "170.00", "tip": "20.00", "received": "200.00",
			"change_given": "10.00", "reference": "", "actor_id": u("user-waiter"), "device_id": u("device-1"),
			"operation_id": u("operation-pay-1"), "created_at": at("18:10:40.500000"), "received_mxn": "200.00",
		}},
		{"payment_refunds", u("refund-1"), map[string]any{
			"id": u("refund-1"), "payment_id": u("payment-1"), "account_id": u("account-1001"), "kind": "refund",
			"shift_id": u("shift-1"), "register_id": u("register-1"), "method_id": u("method-cash"),
			"method_name": "Efectivo", "is_cash": true, "amount": "85.00", "tip": "0.00",
			"reason": "Producto equivocado", "reference": "",
			"tax_breakdown": []any{map[string]any{"tax_rate": 16, "base": "73.28", "tax": "11.72"}},
			"actor_id":      u("user-waiter"), "device_id": u("device-1"), "authorized_by": u("user-manager"),
			"operation_id": u("operation-refund-1"), "created_at": at("18:25:00"),
		}},
		{"account_adjustments", u("adjustment-1"), map[string]any{
			"id": u("adjustment-1"), "account_id": u("account-1001"), "kind": "discount", "scope": "account",
			"method": "percent", "value": "10.00", "amount": "17.00", "courtesy": false, "concept": "",
			"reason": "Cliente frecuente", "actor_id": u("user-waiter"), "device_id": u("device-1"),
			"authorized_by": u("user-manager"), "operation_id": u("operation-discount-1"),
			"created_at": at("18:05:00"), "reason_id": u("discount-reason-1"), "reason_name": "Cliente frecuente",
		}},
		{"account_adjustment_voids", u("adjustment-1"), map[string]any{
			"adjustment_id": u("adjustment-1"), "reason": "Se aplicó por error", "actor_id": u("user-waiter"),
			"device_id": u("device-1"), "authorized_by": u("user-manager"),
			"operation_id": u("operation-void-1"), "created_at": at("18:07:00"),
		}},
		{"payment_authorizations", u("authorization-1"), map[string]any{
			"id": u("authorization-1"), "operation_id": u("operation-discount-1"), "scope": "discount",
			"account_id": u("account-1001"), "amount": "17.00", "requested_by": u("user-waiter"),
			"authorized_by": u("user-manager"), "device_id": u("device-1"), "created_at": at("18:05:00"),
		}},
		{"account_cancellations", u("account-1003"), map[string]any{
			"account_id": u("account-1003"), "operation_id": u("operation-cancel-1003"),
			"reason_id": u("cancel-reason-1"), "reason_name": "El cliente se retiró",
			"description": "Se fue antes de que saliera la orden", "prepared_is_waste": true,
			"cancelled_by": u("user-waiter"), "authorized_by": u("user-manager"), "device_id": u("device-1"),
			"cancelled_units": 2, "cancelled_amount": "170.00", "created_at": at("19:00:00"),
		}},
		{"cash_shifts", u("shift-1"), map[string]any{
			"id": u("shift-1"), "register_id": u("register-1"), "state": "closed", "opening_float": "1000.00",
			"opened_by": u("user-waiter"), "opened_device_id": u("device-1"), "opened_at": at("14:00:00"),
			"operation_id": u("operation-open-shift-1"), "closed_at": at("23:30:00"),
			"closed_by": u("user-waiter"), "revision": 3, "opening_notes": "", "business_date": "2026-12-01",
		}},
		{"cash_movements", u("movement-1"), map[string]any{
			"id": u("movement-1"), "shift_id": u("shift-1"), "register_id": u("register-1"), "kind": "payment",
			"method_id": u("method-cash"), "method_name": "Efectivo", "is_cash": true, "sale_amount": "170.00",
			"tip_amount": "20.00", "net_amount": "190.00", "cash_received": "200.00", "change_given": "10.00",
			"account_id": u("account-1001"), "payment_id": u("payment-1"), "actor_id": u("user-waiter"),
			"device_id": u("device-1"), "operation_id": u("operation-pay-1"), "created_at": at("18:10:40.500000"),
			"mxn_in": "200.00", "mxn_out": "10.00",
		}},
		{"cash_operations", u("cash-operation-1"), map[string]any{
			"id": u("cash-operation-1"), "shift_id": u("shift-1"), "register_id": u("register-1"),
			"kind": "withdrawal", "currency": "MXN", "amount": "500.00", "direction": "out",
			"concept": "Retiro parcial", "subtype": "partial", "reference": "", "notes": "",
			"reason": "Retiro de seguridad", "regularization": false, "exceptional": false,
			"actor_id": u("user-waiter"), "device_id": u("device-1"), "authorized_by": u("user-manager"),
			"authorization_mode": "supervisor", "operation_id": u("operation-withdrawal-1"),
			"created_at": at("20:00:00"),
		}},
		{"cash_shift_closures", u("shift-1"), map[string]any{
			"shift_id": u("shift-1"), "count_id": u("count-1"), "final_report_id": u("report-1"),
			"expected_mxn": "690.00", "expected_usd": "0.00", "counted_mxn": "680.00", "counted_usd": "0.00",
			"difference_mxn": "-10.00", "difference_usd": "0.00", "result_mxn": "short", "result_usd": "even",
			"cashier_notes": "Faltaron diez pesos", "closed_by": u("user-waiter"), "device_id": u("device-1"),
			"operation_id": u("operation-close-shift-1"), "closed_at": at("23:30:00"),
		}},
		{"cash_closure_comments", u("closure-comment-1"), map[string]any{
			"id": u("closure-comment-1"), "shift_id": u("shift-1"), "author_id": u("user-manager"),
			"device_id": u("device-1"), "comment": "Revisado por el gerente",
			"operation_id": u("operation-comment-1"), "created_at": at("23:45:00"),
		}},
		{"restaurant_item_versions", u("version-1"), map[string]any{
			"id": u("version-1"), "item_id": u("order-item-1"), "version": 1,
			// quote_line es el JSON de AD-EL POS tal cual: la nube lo guarda sin revisar qué
			// trae. Este contenido es solo ilustrativo; el contrato no define sus claves.
			"quote_line": map[string]any{
				"name": "Tacos al pastor (orden)", "category_id": u("category-tacos"), "category_name": "Tacos",
				"subtotal": "85.00", "promotion": "0.00", "total": "85.00",
				"groups": []any{
					map[string]any{"name": "Salsa", "options": []any{
						map[string]any{"name": "Salsa verde", "quantity": 1, "price": "0.00"},
					}},
				},
			},
			"created_at": at("17:06:00"),
		}},
		{"cash_shift_reports", u("report-partial-1"), map[string]any{
			"id": u("report-partial-1"), "shift_id": u("shift-1"), "kind": "partial", "sequence": 1,
			"covered_from": at("14:00:00"), "covered_to": at("18:00:00"), "created_by": u("user-waiter"),
			"device_id": u("device-1"), "operation_id": u("operation-partial-report-1"),
			"created_at": at("18:00:05"),
		}},

		// ----- Inventario -----
		{"inventory_warehouses", u("warehouse-1"), map[string]any{
			"id": u("warehouse-1"), "name": "Almacén general", "description": "", "active": true,
			"is_default": true, "revision": 1, "updated_at": at("12:00:00"),
		}},
		{"inventory_units", u("unit-kg"), map[string]any{
			"id": u("unit-kg"), "code": "kg", "name": "Kilogramo", "dimension": "mass",
			"factor": "1000.0000000000", "system": true, "active": true, "revision": 1, "updated_at": at("12:00:00"),
		}},
		{"inventory_categories", u("inventory-category-1"), map[string]any{
			"id": u("inventory-category-1"), "name": "Carnes", "active": true, "sort_order": 1, "revision": 1,
			"created_at": at("12:00:00"), "updated_at": at("12:00:00"),
		}},
		{"inventory_items", u("item-pastor"), map[string]any{
			"id": u("item-pastor"), "code": "INS-001", "name": "Carne al pastor", "description": "",
			"category_id": u("inventory-category-1"), "base_unit_id": u("unit-g"), "kind": "purchased",
			"active": true, "reference_cost": "0.1850000000", "min_stock": "5000.000000",
			"reorder_point": "8000.000000", "revision": 2, "created_at": at("12:00:00"), "updated_at": at("12:00:00"),
		}},
		{"inventory_stock", u("item-pastor") + ":" + u("warehouse-1"), map[string]any{
			"item_id": u("item-pastor"), "warehouse_id": u("warehouse-1"), "quantity": "3200.000000",
			"updated_at": at("18:10:42.125000"),
		}},
		{"inventory_stock_levels", u("item-pastor") + ":" + u("warehouse-1"), map[string]any{
			"item_id": u("item-pastor"), "warehouse_id": u("warehouse-1"), "min_stock": "5000.000000",
			"reorder_point": "8000.000000", "revision": 1, "updated_by": u("user-manager"),
			"updated_at": at("12:00:00"),
		}},

		// ----- Historial del sistema anterior -----
		{"legacy_import_batches", legacyBatch, map[string]any{
			"id": legacyBatch, "status": "completed", "format_version": 1,
			"backup_taken_at": "2026-10-31T06:00:00Z", "timezone": "America/Mexico_City",
			"started_at": "2026-11-02T16:00:00Z", "completed_at": "2026-11-02T16:20:00Z",
			"sales_first_at": "2024-01-02T19:00:00Z", "sales_last_at": "2026-10-30T23:50:00Z",
			"counts": map[string]any{"sales": 1, "sale_lines": 1, "payments": 1}, "has_differences": false,
		}},
		{"legacy_sales", legacyBatch + ":5001", map[string]any{
			"batch_id": legacyBatch, "legacy_id": 5001, "folio": "A-5001", "status": "paid",
			"opened_at": "2026-10-30T20:00:00Z", "recognized_at": "2026-10-30T21:10:00Z",
			"last_payment_at": "2026-10-30T21:10:00Z", "mode": "dine_in", "table_name": "Mesa 2",
			"register_name": "Caja 1", "cashier_name": "Luis", "legacy_shift_id": 40, "account_name": "Mesa 2",
			"subtotal": "103.4483", "tax": "16.5517", "total": "120.0000", "amount_paid": "120.0000",
			"paid_flag": 1, "charge_concept": "", "discount_amount": "0.0000", "amount_due": "0.0000",
			"lines_amount": "120.0000", "lines_count": 1, "payments_amount": "120.0000", "payments_count": 1,
			"tax_estimated": false, "flags": []any{}, "note": "",
		}},
		{"legacy_sale_lines", legacyBatch + ":9001", map[string]any{
			"batch_id": legacyBatch, "legacy_id": 9001, "legacy_sale_id": 5001, "legacy_product_id": 77,
			"product_code": "T-01", "product_name": "Tacos de bistec", "category_name": "Tacos",
			"quantity": "2.000", "subtotal": "103.4483", "tax": "16.5517", "total": "120.0000", "tax_rate": 16,
			"tax_estimated": false, "complements_count": 0, "complements_subtotal": "0.0000",
			"complements_tax": "0.0000", "complements_total": "0.0000", "notes": "", "flags": []any{},
		}},
		{"legacy_payments", legacyBatch + ":7001", map[string]any{
			"batch_id": legacyBatch, "legacy_id": 7001, "legacy_sale_id": 5001, "method": "cash",
			"method_name": "Efectivo", "reference": "", "amount": "120.0000", "received_name": "Luis",
			"paid_at": "2026-10-30T21:10:00Z", "legacy_shift_id": 40, "sale_status": "paid", "flags": []any{},
		}},
		{"legacy_cancellations", legacyBatch + ":3001", map[string]any{
			"batch_id": legacyBatch, "legacy_id": 3001, "legacy_sale_id": 5002, "authorized_name": "Gerente",
			"cancelled_at": "2026-10-30T22:00:00Z",
		}},
		{"legacy_cash_shifts", legacyBatch + ":40", map[string]any{
			"batch_id": legacyBatch, "legacy_id": 40, "register_name": "Caja 1", "cashier_name": "Luis",
			"status": "closed", "opening_cash": "500.0000", "closing_cash": "620.0000",
			"sales_amount": "120.0000", "withdrawals_amount": "0.0000", "difference": "0.0000",
			"opened_at": "2026-10-30T14:00:00Z", "closed_at": "2026-10-31T00:10:00Z", "flags": []any{},
		}},
		{"legacy_cash_withdrawals", legacyBatch + ":12", map[string]any{
			"batch_id": legacyBatch, "legacy_id": 12, "legacy_shift_id": 40, "amount": "200.0000",
			"reason": "Retiro parcial", "withdrawn_at": "2026-10-30T20:30:00Z", "authorized_name": "Gerente",
			"flags": []any{},
		}},
		{"legacy_line_complements", legacyBatch + ":1", map[string]any{
			"batch_id": legacyBatch, "position": 1, "legacy_line_id": 9001, "legacy_sale_id": 5001,
			"legacy_complement_id": 15, "complement_name": "Queso extra", "included": "0.000",
			"requested": "1.000", "subtotal": "8.6207", "tax": "1.3793", "total": "10.0000",
			"tax_estimated": false, "flags": []any{},
		}},
		{"legacy_quantity_changes", legacyBatch + ":1", map[string]any{
			"batch_id": legacyBatch, "position": 1, "legacy_line_id": 9001, "legacy_sale_id": 5001,
			"original_quantity": "3.000", "new_quantity": "2.000", "authorized_name": "Gerente",
			"changed_at": "2026-10-30T20:15:00Z",
		}},
		{"legacy_discounts", legacyBatch + ":1", map[string]any{
			"batch_id": legacyBatch, "position": 1, "legacy_sale_id": 5001, "type_name": "Promoción",
			"description": "Cliente frecuente", "amount": "10.0000", "flags": []any{},
		}},
		{"legacy_cash_expenses", legacyBatch + ":1", map[string]any{
			"batch_id": legacyBatch, "position": 1, "legacy_shift_id": 40, "amount": "150.0000",
			"spent_at": "2026-10-30T19:00:00Z", "authorized_name": "Gerente", "flags": []any{},
		}},
		{"legacy_sales_recognitions", legacyBatch + ":1", map[string]any{
			"sequence": 1, "batch_id": legacyBatch, "entry_kind": "line", "legacy_sale_id": 5001,
			"sale_folio": "A-5001", "legacy_line_id": 9001, "recognized_at": "2026-10-30T21:10:00Z",
			"opened_at": "2026-10-30T20:00:00Z", "mode": "dine_in", "table_name": "Mesa 2",
			"register_name": "Caja 1", "legacy_shift_id": 40, "responsible_name": "Luis",
			"legacy_product_id": 77, "product_code": "T-01", "product_name": "Tacos de bistec",
			"category_name": "Tacos", "tax_rate": 16, "tax_estimated": false, "quantity": "2.000",
			"gross": "120.0000", "discount": "0.0000", "charge": "0.0000", "net": "120.0000",
			"base": "103.4483", "tax": "16.5517",
		}},

		// ----- Registros que arma el punto de venta -----
		{"unit_cancellation", u("unit-cancelled-1"), map[string]any{
			"unit_id": u("unit-cancelled-1"), "account_id": u("account-1001"), "account_folio": 1001,
			"product_id": u("product-pastor"), "product_name": "Tacos al pastor (orden)", "product_code": "TAC-001",
			"variant_id": u("variant-queso"), "variant_name": "Con queso", "category_id": u("category-tacos"),
			"category_name": "Tacos", "subtotal": "95.00", "discount": "0.00", "total": "95.00",
			"cancelled_at": at("17:40:00"), "event_kind": "item.cancelled", "reason": "El cliente cambió de opinión",
			"author_id": u("user-waiter"), "authorized_by": u("user-manager"), "device_id": u("device-1"),
			"released_to_kitchen": true,
			// Los campos de la candidata 2: el evento, la partida y su versión, cuántas unidades
			// tenía esa versión y la mesa del momento. La cuenta no estaba en una unión.
			"event_id": u("event-cancel-1"), "item_id": u("order-item-2"), "version_id": u("version-2"),
			"quantity_before": 2, "table_id": u("table-4"), "table_name": "Mesa 4",
		}},
		{"open_accounts", "current", map[string]any{
			"taken_at": at("19:45:00"),
			"accounts": []any{
				map[string]any{
					"account_id": u("account-1004"), "folio": 1004, "mode": "dine_in", "origin": "Mostrador",
					"name": "Mesas 5 y 6", "customer_name": "", "phone": "", "table_id": u("table-5"),
					"table_name": "Mesa 5", "table_union_id": u("union-1"), "table_union_name": "Mesas 5 y 6",
					"area_id": u("area-1"), "area_name": "Terraza", "assigned_user_id": u("user-waiter"),
					"opened_at": at("19:10:00"), "reopened": false, "paid_not_delivered": false, "units": 3,
					"total": "265.00", "paid": "0.00", "balance": "265.00",
				},
				map[string]any{
					"account_id": u("account-1002"), "folio": 1002, "mode": "takeaway", "origin": "Teléfono",
					"name": "Pedido de Laura", "customer_name": "Laura Gómez", "phone": "55 5555 0199",
					"assigned_user_id": u("user-waiter"), "opened_at": at("19:20:00"), "reopened": false,
					"paid_not_delivered": true, "units": 2, "total": "170.00", "paid": "170.00", "balance": "0.00",
				},
			},
		}},
		{"ledger_checkpoint", u("checkpoint-1"), map[string]any{
			"taken_at": at("20:00:00"),
			"tables": []any{
				map[string]any{"table": "sales_recognitions", "rows": 2, "sums": map[string]any{"net": "170.00", "tax": "23.44"}, "max_sequence": 2},
				map[string]any{"table": "payments", "rows": 1, "sums": map[string]any{"amount": "170.00", "tip": "20.00"}},
				map[string]any{"table": "payment_refunds", "rows": 0, "sums": map[string]any{"amount": "0.00"}},
				map[string]any{"table": "cash_movements", "rows": 1, "sums": map[string]any{"net_amount": "190.00"}},
				map[string]any{"table": "legacy_sales_recognitions", "rows": 1, "sums": map[string]any{"net": "120.0000", "tax": "16.5517"}, "batch_id": legacyBatch},
			},
		}},
	}
	return list
}

// exampleByType devuelve el ejemplo de un tipo.
func exampleByType(typeName string) example {
	for _, current := range examples() {
		if current.Type == typeName {
			return current
		}
	}
	panic("no hay ejemplo del tipo " + typeName)
}

// sampleOf arma el «data» de un tipo: los valores neutros de las columnas obligatorias y,
// encima, los valores dados. Un valor nil quita la columna (equivale a null).
func sampleOf(typeName string, overrides map[string]any) map[string]any {
	recordType := cloudcontract.LookupRecordType(typeName)
	if recordType == nil {
		panic("tipo desconocido: " + typeName)
	}
	data := cloudcontract.SampleData(recordType, overrides)
	for name, value := range data {
		if value == nil {
			delete(data, name)
		}
	}
	return data
}

// orderedData escribe «data» con las columnas en el orden de su tabla y, al final, las claves
// que el contrato no conoce, en orden alfabético. Así los ejemplos se leen como la tabla.
func orderedData(typeName string, data map[string]any) any {
	recordType := cloudcontract.LookupRecordType(typeName)
	if recordType == nil {
		return data
	}
	return orderedObject(recordType.Columns, data)
}

// orderedObject ordena un objeto según una lista de columnas.
func orderedObject(columns []cloudcontract.Column, data map[string]any) object {
	result := object{}
	used := map[string]bool{}
	for _, column := range columns {
		value, present := data[column.Name]
		if !present {
			continue
		}
		used[column.Name] = true
		if column.Kind == cloudcontract.KindObjectList {
			if items, isList := value.([]any); isList {
				ordered := make([]any, len(items))
				for position, item := range items {
					if fields, isObject := item.(map[string]any); isObject {
						ordered[position] = orderedObject(column.Fields, fields)
					} else {
						ordered[position] = item
					}
				}
				value = ordered
			}
		}
		result = append(result, pair{column.Name, value})
	}
	var extra []string
	for name := range data {
		if !used[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	for _, name := range extra {
		result = append(result, pair{name, data[name]})
	}
	return result
}
