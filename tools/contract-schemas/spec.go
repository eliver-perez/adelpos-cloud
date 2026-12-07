package main

// La lista de tipos de registro del contrato (secciones 9 y 10 del contrato): qué tabla copia
// cada uno, qué columnas viajan, cuál es su identificador y si cambia.

// fieldSpec describe un campo de un registro que arma el punto de venta. Sus tipos usan los
// mismos nombres que PostgreSQL, más «object_list» y «decimal_map».
type fieldSpec struct {
	Name     string
	Type     string
	Nullable bool
	Fields   []fieldSpec
}

// typeSpec describe un tipo de registro.
type typeSpec struct {
	// Name es el nombre del tipo, y Table la tabla que copia (vacío si lo arma el punto de venta).
	Name  string
	Group string
	Table string
	// Mutable: verdadero si «cambia», falso si «solo se agrega».
	Mutable bool
	// IDKind, IDValue e IDColumns forman la regla del identificador.
	IDKind    string
	IDValue   string
	IDColumns []string
	// Migrations son las migraciones de AD-EL POS que definen la tabla.
	Migrations []string
	// Rule es «all», «all_except», «only» o «contract». List son las columnas excluidas
	// («all_except») o las únicas incluidas («only»).
	Rule string
	List []string
	// Fields son los campos de un tipo «contract».
	Fields []fieldSpec
	// Description explica el tipo en una frase.
	Description string
}

// Nombres de los grupos y de las reglas, iguales a los del paquete de referencia.
const (
	groupConfiguration = "configuration"
	groupCatalog       = "catalog"
	groupOperation     = "operation"
	groupInventory     = "inventory"
	groupLegacy        = "legacy"
	groupAssembled     = "assembled"

	ruleAll       = "all"
	ruleAllExcept = "all_except"
	ruleOnly      = "only"
	ruleContract  = "contract"

	idFixed   = "fixed"
	idColumns = "columns"
	idUUID    = "uuid"
)

// table arma la especificación de un tipo que copia una tabla y se identifica con columnas.
func table(group string, name string, mutable bool, idColumnNames []string, migrations []string,
	rule string, list []string, description string) typeSpec {
	return typeSpec{
		Name: name, Group: group, Table: name, Mutable: mutable,
		IDKind: idColumns, IDColumns: idColumnNames,
		Migrations: migrations, Rule: rule, List: list, Description: description,
	}
}

// singleton arma la especificación de una tabla de un solo renglón: su identificador es fijo.
func singleton(name string, migrations []string, only []string, description string) typeSpec {
	return typeSpec{
		Name: name, Group: groupConfiguration, Table: name, Mutable: true,
		IDKind: idFixed, IDValue: name,
		Migrations: migrations, Rule: ruleOnly, List: only, Description: description,
	}
}

// Listas que se repiten.
var (
	byID          = []string{"id"}
	catalogMigs   = []string{"0003", "0007", "0015"}
	inventoryMigs = []string{"0010", "0011", "0014"}
	legacyMigs    = []string{"0024"}
	byLegacyID    = []string{"batch_id", "legacy_id"}
	byPosition    = []string{"batch_id", "position"}
)

// typeSpecs es la lista completa, en el orden del contrato.
var typeSpecs = []typeSpec{
	// ----- Configuración (cambia; identificador fijo) -----
	singleton("establishment", []string{"0002"},
		[]string{"name", "timezone", "currency", "phone", "email", "address", "updated_at"},
		"Datos del restaurante. Su zona horaria es la que se usa para mostrar toda hora y para calcular el día comercial."),
	singleton("inventory_settings", []string{"0010"},
		[]string{"operating_day_cutoff", "revision", "updated_at"},
		"Configuración de la que la nube usa la hora de inicio del día comercial (operating_day_cutoff)."),
	singleton("payment_settings", []string{"0006", "0007", "0008"},
		[]string{"tax_rate", "shared_shifts", "cash_limit_mxn", "cash_limit_usd", "refund_authorization_threshold", "revision", "updated_at"},
		"Configuración de cobros: tasa de IVA, turnos compartidos y límites de efectivo."),
	table(groupConfiguration, "establishment_features", true, []string{"code"}, []string{"0010"},
		ruleOnly, []string{"code", "enabled", "enabled_at", "revision", "updated_at"},
		"Funciones del restaurante que están encendidas o apagadas."),

	// ----- Catálogos (cambian; identificador = su UUID) -----
	table(groupCatalog, "users", true, byID, []string{"0002", "0025"},
		ruleOnly, []string{"id", "username", "display_name", "short_name", "role_id", "active", "created_at", "updated_at"},
		"Usuarios del punto de venta. Nunca viajan su contraseña ni su PIN."),
	table(groupCatalog, "roles", true, byID, []string{"0002"},
		ruleOnly, []string{"id", "code", "name"},
		"Roles de los usuarios."),
	table(groupCatalog, "devices", true, byID, []string{"0002", "0023"},
		ruleOnly, []string{"id", "name", "kind", "register_id", "created_at", "revoked_at"},
		"Terminales del restaurante. Nunca viaja su secreto."),
	table(groupCatalog, "registers", true, byID, []string{"0002"}, ruleAll, nil,
		"Cajas."),
	table(groupCatalog, "restaurant_areas", true, byID, []string{"0004"}, ruleAll, nil,
		"Áreas del salón."),
	table(groupCatalog, "restaurant_tables", true, byID, []string{"0004"},
		ruleOnly, []string{"id", "area_id", "name", "seats", "active", "out_of_service", "revision", "updated_at"},
		"Mesas."),
	table(groupCatalog, "catalog_categories", true, byID, catalogMigs,
		ruleAllExcept, []string{"image_id", "availability", "color"},
		"Categorías del menú."),
	table(groupCatalog, "catalog_products", true, byID, catalogMigs,
		ruleAllExcept, []string{"image_id", "availability"},
		"Productos del menú."),
	table(groupCatalog, "catalog_variants", true, byID, catalogMigs,
		ruleAllExcept, []string{"availability"},
		"Variantes de los productos."),
	table(groupCatalog, "catalog_price_lists", true, byID, catalogMigs,
		ruleOnly, []string{"id", "name", "active", "is_default", "revision", "updated_at"},
		"Listas de precios."),
	table(groupCatalog, "payment_methods", true, byID, []string{"0006"}, ruleAll, nil,
		"Formas de pago."),
	table(groupCatalog, "discount_reasons", true, byID, []string{"0009"}, ruleAll, nil,
		"Motivos de descuento y cortesía."),
	table(groupCatalog, "account_cancel_reasons", true, byID, []string{"0021"}, ruleAll, nil,
		"Motivos de cancelación de cuentas."),
	table(groupCatalog, "cash_expense_categories", true, byID, []string{"0008"}, ruleAll, nil,
		"Categorías de gastos de caja."),

	// ----- Operación -----
	table(groupOperation, "restaurant_accounts", true, byID, []string{"0004", "0006"}, ruleAll, nil,
		"Cuentas del restaurante, con los datos del cliente (customer_name, phone, name y notes)."),
	table(groupOperation, "sales_recognitions", false, byID, []string{"0017", "0031"}, ruleAll, nil,
		"El libro de ventas: un renglón por cada reconocimiento o reversa de venta, con su sequence."),
	table(groupOperation, "takeaway_deliveries", false, []string{"account_id"}, []string{"0006"}, ruleAll, nil,
		"Entregas de pedidos para llevar."),
	table(groupOperation, "payments", false, byID, []string{"0006", "0007"}, ruleAll, nil,
		"Cobros, con su referencia y los campos de dólares."),
	table(groupOperation, "payment_refunds", false, byID, []string{"0006"}, ruleAll, nil,
		"Devoluciones de cobros, con su desglose de impuestos (tax_breakdown)."),
	table(groupOperation, "account_adjustments", false, byID, []string{"0006", "0009"}, ruleAll, nil,
		"Descuentos, cortesías y cargos aplicados a una cuenta."),
	table(groupOperation, "account_adjustment_voids", false, []string{"adjustment_id"}, []string{"0006"}, ruleAll, nil,
		"Anulaciones de ajustes."),
	table(groupOperation, "payment_authorizations", false, byID, []string{"0006"}, ruleAll, nil,
		"Autorizaciones de un supervisor."),
	table(groupOperation, "account_cancellations", false, []string{"account_id"}, []string{"0021", "0031"}, ruleAll, nil,
		"Cancelaciones de cuentas completas."),
	table(groupOperation, "cash_shifts", true, byID, []string{"0006", "0008"}, ruleAll, nil,
		"Turnos de caja."),
	table(groupOperation, "cash_movements", false, byID, []string{"0006", "0007"}, ruleAll, nil,
		"Movimientos de caja: uno por cada cobro, devolución, retiro, depósito o gasto."),
	table(groupOperation, "cash_operations", false, byID, []string{"0008"}, ruleAll, nil,
		"Operaciones de caja: retiros, depósitos y gastos."),
	table(groupOperation, "cash_shift_closures", false, []string{"shift_id"}, []string{"0008"}, ruleAll, nil,
		"Cierres de turno, con lo contado y su diferencia."),
	table(groupOperation, "cash_closure_comments", false, byID, []string{"0008"}, ruleAll, nil,
		"Comentarios de los cierres de turno."),
	// Las versiones de cada partida vendida. No viaja «request», la petición con que se
	// capturó la partida: lo que necesitan los reportes ya está en «quote_line», que trae
	// también las indicaciones de preparación. La columna «version» es un dato de la tabla
	// (la versión de la partida): no es la «version» de la envoltura del registro, que aquí
	// siempre es 1.
	table(groupOperation, "restaurant_item_versions", false, byID, []string{"0004", "0006"},
		ruleOnly, []string{"id", "item_id", "version", "quote_line", "created_at"},
		"Cada versión de una partida, con su cotización (quote_line): el nombre, la variante, la categoría y los complementos elegidos. Para el reporte «Complementos seleccionados»."),
	// Los cortes de caja de cada turno. No viaja «snapshot», que es el documento completo.
	table(groupOperation, "cash_shift_reports", false, byID, []string{"0008"},
		ruleOnly, []string{"id", "shift_id", "kind", "sequence", "previous_report_id", "covered_from", "covered_to",
			"created_by", "device_id", "operation_id", "created_at"},
		"Cortes de caja de un turno: los parciales y el definitivo, sin su contenido. Para contar los cortes parciales en «Turnos de caja»."),

	// ----- Inventario (cambia) -----
	table(groupInventory, "inventory_warehouses", true, byID, inventoryMigs,
		ruleOnly, []string{"id", "name", "description", "active", "is_default", "revision", "updated_at"},
		"Almacenes."),
	table(groupInventory, "inventory_units", true, byID, inventoryMigs,
		ruleOnly, []string{"id", "code", "name", "dimension", "factor", "system", "active", "revision", "updated_at"},
		"Unidades de medida."),
	table(groupInventory, "inventory_categories", true, byID, inventoryMigs, ruleAll, nil,
		"Categorías de insumos."),
	table(groupInventory, "inventory_items", true, byID, inventoryMigs, ruleAll, nil,
		"Insumos."),
	table(groupInventory, "inventory_stock", true, []string{"item_id", "warehouse_id"}, inventoryMigs, ruleAll, nil,
		"Existencia de cada insumo en cada almacén."),
	table(groupInventory, "inventory_stock_levels", true, []string{"item_id", "warehouse_id"}, inventoryMigs, ruleAll, nil,
		"Mínimos y máximos de cada insumo en cada almacén."),

	// ----- Historial del sistema anterior (solo se agrega, salvo legacy_import_batches) -----
	table(groupLegacy, "legacy_import_batches", true, byID, legacyMigs,
		ruleOnly, []string{"id", "status", "timezone", "format_version", "backup_taken_at", "started_at", "completed_at",
			"replaced_at", "replaced_by", "sales_first_at", "sales_last_at", "counts", "has_differences"},
		"Lotes de importación del sistema anterior. Es el único tipo del historial que cambia: su status y, cuando otro lote lo reemplaza, replaced_at y replaced_by."),
	table(groupLegacy, "legacy_sales", false, byLegacyID, legacyMigs, ruleAll, nil,
		"Ventas del sistema anterior."),
	table(groupLegacy, "legacy_sale_lines", false, byLegacyID, legacyMigs, ruleAll, nil,
		"Renglones de las ventas del sistema anterior."),
	table(groupLegacy, "legacy_payments", false, byLegacyID, legacyMigs, ruleAll, nil,
		"Pagos del sistema anterior."),
	table(groupLegacy, "legacy_cancellations", false, byLegacyID, legacyMigs, ruleAll, nil,
		"Cancelaciones del sistema anterior."),
	table(groupLegacy, "legacy_cash_shifts", false, byLegacyID, legacyMigs, ruleAll, nil,
		"Turnos de caja del sistema anterior."),
	table(groupLegacy, "legacy_cash_withdrawals", false, byLegacyID, legacyMigs, ruleAll, nil,
		"Retiros de caja del sistema anterior."),
	table(groupLegacy, "legacy_line_complements", false, byPosition, legacyMigs, ruleAll, nil,
		"Complementos de los renglones del sistema anterior."),
	table(groupLegacy, "legacy_quantity_changes", false, byPosition, legacyMigs, ruleAll, nil,
		"Cambios de cantidad del sistema anterior."),
	table(groupLegacy, "legacy_discounts", false, byPosition, legacyMigs, ruleAll, nil,
		"Descuentos del sistema anterior."),
	table(groupLegacy, "legacy_cash_expenses", false, byPosition, legacyMigs, ruleAll, nil,
		"Gastos de caja del sistema anterior."),
	table(groupLegacy, "legacy_sales_recognitions", false, []string{"batch_id", "sequence"}, legacyMigs, ruleAll, nil,
		"El libro de ventas del sistema anterior, con importes de 4 decimales."),

	// ----- Registros que arma el punto de venta -----
	{
		Name: "unit_cancellation", Group: groupAssembled, Mutable: false,
		IDKind: idColumns, IDColumns: []string{"unit_id"}, Rule: ruleContract,
		Description: "Una unidad cancelada, con su motivo, su autor y la mesa del momento, para los reportes «Productos cancelados» y «Modificaciones de cantidades».",
		Fields: []fieldSpec{
			{Name: "unit_id", Type: "uuid"},
			{Name: "account_id", Type: "uuid"},
			{Name: "account_folio", Type: "bigint"},
			{Name: "product_id", Type: "uuid"},
			{Name: "product_name", Type: "text"},
			{Name: "product_code", Type: "text", Nullable: true},
			{Name: "variant_id", Type: "uuid", Nullable: true},
			{Name: "variant_name", Type: "text", Nullable: true},
			{Name: "category_id", Type: "uuid", Nullable: true},
			{Name: "category_name", Type: "text", Nullable: true},
			{Name: "subtotal", Type: "numeric(18,2)"},
			{Name: "discount", Type: "numeric(18,2)"},
			{Name: "total", Type: "numeric(18,2)"},
			{Name: "cancelled_at", Type: "timestamp with time zone"},
			{Name: "event_kind", Type: "text"},
			{Name: "reason", Type: "text", Nullable: true},
			{Name: "author_id", Type: "uuid"},
			{Name: "authorized_by", Type: "uuid", Nullable: true},
			{Name: "device_id", Type: "uuid"},
			{Name: "released_to_kitchen", Type: "boolean"},
			// Los campos que siguen se agregaron en la candidata 2 y son todos opcionales:
			// el evento que agrupa la cancelación, la partida y su versión, la cantidad que
			// tenía esa versión antes del cambio, y la mesa y la unión de ese momento.
			{Name: "event_id", Type: "uuid", Nullable: true},
			{Name: "item_id", Type: "uuid", Nullable: true},
			{Name: "version_id", Type: "uuid", Nullable: true},
			{Name: "quantity_before", Type: "integer", Nullable: true},
			{Name: "table_id", Type: "uuid", Nullable: true},
			{Name: "table_name", Type: "text", Nullable: true},
			{Name: "table_union_id", Type: "uuid", Nullable: true},
			{Name: "table_union_name", Type: "text", Nullable: true},
		},
	},
	{
		Name: "open_accounts", Group: groupAssembled, Mutable: true,
		IDKind: idFixed, IDValue: "current", Rule: ruleContract,
		Description: "Foto de las cuentas abiertas en este momento, para «Mesas abiertas ahora».",
		Fields: []fieldSpec{
			{Name: "taken_at", Type: "timestamp with time zone"},
			{Name: "accounts", Type: "object_list", Fields: []fieldSpec{
				{Name: "account_id", Type: "uuid"},
				{Name: "folio", Type: "bigint"},
				{Name: "mode", Type: "text"},
				{Name: "origin", Type: "text"},
				{Name: "name", Type: "text"},
				{Name: "customer_name", Type: "text"},
				{Name: "phone", Type: "text"},
				{Name: "table_id", Type: "uuid", Nullable: true},
				{Name: "table_name", Type: "text", Nullable: true},
				{Name: "table_union_id", Type: "uuid", Nullable: true},
				{Name: "table_union_name", Type: "text", Nullable: true},
				{Name: "area_id", Type: "uuid", Nullable: true},
				{Name: "area_name", Type: "text", Nullable: true},
				{Name: "assigned_user_id", Type: "uuid"},
				{Name: "opened_at", Type: "timestamp with time zone"},
				{Name: "reopened", Type: "boolean"},
				{Name: "paid_not_delivered", Type: "boolean"},
				{Name: "units", Type: "integer"},
				{Name: "total", Type: "numeric(18,2)"},
				{Name: "paid", Type: "numeric(18,2)"},
				{Name: "balance", Type: "numeric(18,2)"},
			}},
		},
	},
	{
		Name: "ledger_checkpoint", Group: groupAssembled, Mutable: false,
		IDKind: idUUID, Rule: ruleContract,
		Description: "Corte de control: renglones y sumas de las tablas principales del punto de venta, para comparar con la nube.",
		Fields: []fieldSpec{
			{Name: "taken_at", Type: "timestamp with time zone"},
			{Name: "tables", Type: "object_list", Fields: []fieldSpec{
				{Name: "table", Type: "text"},
				{Name: "rows", Type: "bigint"},
				{Name: "sums", Type: "decimal_map"},
				{Name: "max_sequence", Type: "bigint", Nullable: true},
				{Name: "batch_id", Type: "uuid", Nullable: true},
			}},
		},
	},
}
