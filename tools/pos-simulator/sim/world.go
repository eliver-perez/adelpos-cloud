package sim

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
	_ "time/tzdata" // La zona horaria del restaurante se reconoce en cualquier computadora.

	cloudcontract "adelpos.example/cloud-contract"
)

// Los catálogos del restaurante inventado. Se crean una vez, al generar la base, y después
// se leen de ella: así cualquier comando posterior trabaja con los mismos productos, mesas,
// usuarios y formas de pago.

// timezoneName es la zona horaria del restaurante simulado.
const timezoneName = "America/Mexico_City"

// generalTaxRate es la tasa general de IVA, en por ciento.
const generalTaxRate = 16

// Product es un producto del menú, con lo que el libro de ventas copia de él.
type Product struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Code         string `json:"code"`
	Kind         string `json:"kind"`
	CategoryID   string `json:"category_id"`
	CategoryName string `json:"category_name"`
	// Price es el precio con IVA incluido, en centavos.
	Price int64 `json:"price"`
	// TaxRate es la tasa de IVA que le toca: la propia o la general.
	TaxRate int64 `json:"tax_rate"`
	// Variants son sus variantes, si tiene.
	Variants []Variant `json:"variants,omitempty"`
}

// Variant es una variante de un producto.
type Variant struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Price int64  `json:"price"`
}

// User es un usuario del punto de venta.
type User struct {
	ID   string
	Name string
}

// Table es una mesa con su área.
type Table struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	AreaID   string `json:"area_id"`
	AreaName string `json:"area_name"`
}

// Method es una forma de pago.
type Method struct {
	ID        string
	Name      string
	IsCash    bool
	AllowsTip bool
}

// Reason es un motivo de descuento o de cancelación.
type Reason struct {
	ID   string
	Name string
	// Waste es «lo preparado es merma» (solo en motivos de cancelación).
	Waste bool
}

// Register es una caja con la terminal que cobra en ella.
type Register struct {
	ID       string
	Name     string
	DeviceID string
}

// StockItem es un insumo del inventario con su existencia.
type StockItem struct {
	ID          string
	WarehouseID string
	Name        string
}

// World son los catálogos del restaurante, ya leídos de la base.
type World struct {
	// Location es la zona horaria del restaurante.
	Location *time.Location
	Products []Product
	// Admin autoriza; Cashiers cobran y Waiters atienden las mesas.
	Admin    User
	Cashiers []User
	Waiters  []User
	Tables   []Table
	// Cash, Card, Transfer y Platform son las formas de pago.
	Cash, Card, Transfer, Platform Method
	Registers                      []Register
	// Handheld es la comandera de los meseros.
	Handheld        string
	PriceListID     string
	PriceListName   string
	DiscountReasons []Reason
	CancelReasons   []Reason
	// ExpenseCategory es la categoría de los gastos pagados desde caja.
	ExpenseCategory string
	Stock           []StockItem
}

// newUUID genera un UUID versión 4 con el generador de números de la simulación.
func newUUID(rng *rand.Rand) string {
	var raw [16]byte
	high, low := rng.Uint64(), rng.Uint64()
	for index := 0; index < 8; index++ {
		raw[index] = byte(high >> (8 * index))
		raw[8+index] = byte(low >> (8 * index))
	}
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}

// instant escribe un instante como lo pide el contrato: UTC con microsegundos.
func instant(moment time.Time) string {
	return cloudcontract.FormatInstant(moment)
}

// menu es el menú del restaurante inventado: categorías con sus productos. Los precios
// están en centavos y ya incluyen el IVA.
var menu = []struct {
	Category string
	Products []menuProduct
}{
	{"Entradas", []menuProduct{
		{Code: "ENT-01", Name: "Guacamole con totopos", Price: 9500},
		{Code: "ENT-02", Name: "Sopa de tortilla", Price: 7800},
		{Code: "ENT-03", Name: "Queso fundido", Price: 11000},
	}},
	{"Platos fuertes", []menuProduct{
		{Code: "PLA-01", Name: "Enchiladas verdes", Price: 14500},
		{Code: "PLA-02", Name: "Arrachera a la parrilla", Price: 26500},
		{Code: "PLA-03", Name: "Tacos al pastor", Price: 12000, Variants: []menuVariant{{"Orden de 5", 12000}, {"Con queso", 13500}}},
		{Code: "PLA-04", Name: "Chilaquiles con pollo", Price: 11500},
		{Code: "PLA-05", Name: "Mole poblano", Price: 18500},
		{Code: "PLA-06", Name: "Pescado a la veracruzana", Price: 23000},
	}},
	{"Bebidas", []menuProduct{
		{Code: "BEB-01", Name: "Agua de horchata", Price: 3800},
		{Code: "BEB-02", Name: "Refresco", Price: 3500},
		{Code: "BEB-03", Name: "Cerveza", Price: 5500, Variants: []menuVariant{{"Clara", 5500}, {"Oscura", 5800}}},
		{Code: "BEB-04", Name: "Café de olla", Price: 3200},
		{Code: "BEB-05", Name: "Limonada", Price: 4200},
		// El agua embotellada lleva tasa 0: así cada cuenta puede tener dos tasas de IVA.
		{Code: "BEB-06", Name: "Agua embotellada", Price: 2500, TaxRate: zeroRate()},
	}},
	{"Postres", []menuProduct{
		{Code: "POS-01", Name: "Flan napolitano", Price: 6000},
		{Code: "POS-02", Name: "Pastel de tres leches", Price: 7200},
	}},
}

// menuProduct es un producto del menú inventado.
type menuProduct struct {
	Code     string
	Name     string
	Price    int64
	TaxRate  *int64
	Variants []menuVariant
}

// menuVariant es una variante del menú inventado.
type menuVariant struct {
	Name  string
	Price int64
}

// zeroRate devuelve un puntero a la tasa 0.
func zeroRate() *int64 {
	rate := int64(0)
	return &rate
}

// createWorld escribe en la base los catálogos y la configuración del restaurante. «at» es
// la fecha en que se «instaló» el punto de venta: todo queda creado en ese momento.
func createWorld(base *Base, rng *rand.Rand, at time.Time) {
	created := instant(at)

	// --- Configuración ---
	base.Put("establishment", "establishment", map[string]any{
		"name": "Restaurante La Simulación", "timezone": timezoneName, "currency": "MXN",
		"phone": "55 5555 0100", "email": "contacto@lasimulacion.example",
		"address": "Av. de las Pruebas 123, Ciudad de México", "updated_at": created,
	})
	base.Put("inventory_settings", "inventory_settings", map[string]any{
		"operating_day_cutoff": "05:00:00", "revision": 1, "updated_at": created,
	})
	base.Put("payment_settings", "payment_settings", map[string]any{
		"tax_rate": generalTaxRate, "shared_shifts": false, "refund_authorization_threshold": "500.00",
		"revision": 1, "updated_at": created, "cash_limit_mxn": "8000.00", "cash_limit_usd": nil,
	})
	features := []struct {
		Code    string
		Enabled bool
	}{{"takeaway", true}, {"inventory", true}, {"usd_cash", false}}
	for _, feature := range features {
		var enabledAt any
		if feature.Enabled {
			enabledAt = created
		}
		base.Put("establishment_features", feature.Code, map[string]any{
			"code": feature.Code, "enabled": feature.Enabled, "revision": 1, "updated_at": created, "enabled_at": enabledAt,
		})
	}

	// --- Roles y usuarios ---
	roles := map[string]string{}
	for _, role := range []struct{ Code, Name string }{
		{"admin", "Administrador"}, {"cashier", "Cajero"}, {"waiter", "Mesero"}, {"kitchen", "Cocina"},
	} {
		id := newUUID(rng)
		roles[role.Code] = id
		base.Put("roles", id, map[string]any{"id": id, "code": role.Code, "name": role.Name})
	}
	users := []struct{ Username, Name, Short, Role string }{
		{"admin", "Rosa Méndez", "Rosa", "admin"},
		{"lucia", "Lucía Hernández", "Lucía", "cashier"},
		{"miguel", "Miguel Torres", "Miguel", "cashier"},
		{"ana", "Ana López", "Ana", "waiter"},
		{"carlos", "Carlos Ruiz", "Carlos", "waiter"},
		{"fernanda", "Fernanda Díaz", "Fer", "waiter"},
		{"jorge", "Jorge Salas", "Jorge", "waiter"},
	}
	for _, user := range users {
		id := newUUID(rng)
		base.Put("users", id, map[string]any{
			"id": id, "username": user.Username, "display_name": user.Name, "role_id": roles[user.Role],
			"active": true, "created_at": created, "updated_at": created, "short_name": user.Short,
		})
	}

	// --- Cajas y terminales ---
	registers := make([]string, 0, 2)
	for _, name := range []string{"Caja 1", "Caja 2"} {
		id := newUUID(rng)
		registers = append(registers, id)
		base.Put("registers", id, map[string]any{
			"id": id, "name": name, "description": "", "active": true, "created_at": created,
		})
	}
	devices := []struct {
		Name     string
		Kind     string
		Register any
	}{
		{"Servidor", "desktop", registers[0]},
		{"Terminal de caja 2", "desktop", registers[1]},
		{"Comandera 1", "android", nil},
		{"Pantalla de cocina", "kitchen", nil},
	}
	for _, device := range devices {
		id := newUUID(rng)
		base.Put("devices", id, map[string]any{
			"id": id, "name": device.Name, "register_id": device.Register, "created_at": created,
			"revoked_at": nil, "kind": device.Kind,
		})
	}

	// --- Áreas y mesas ---
	areas := []struct {
		Name   string
		Tables []string
	}{
		{"Salón", []string{"Mesa 1", "Mesa 2", "Mesa 3", "Mesa 4", "Mesa 5", "Mesa 6", "Mesa 7", "Mesa 8"}},
		{"Terraza", []string{"Terraza 1", "Terraza 2", "Terraza 3", "Terraza 4"}},
	}
	for areaOrder, area := range areas {
		areaID := newUUID(rng)
		base.Put("restaurant_areas", areaID, map[string]any{
			"id": areaID, "name": area.Name, "description": "", "sort_order": areaOrder, "active": true,
			"revision": 1, "updated_at": created,
		})
		for _, tableName := range area.Tables {
			id := newUUID(rng)
			base.Put("restaurant_tables", id, map[string]any{
				"id": id, "area_id": areaID, "name": tableName, "seats": 4, "active": true,
				"out_of_service": false, "revision": 1, "updated_at": created,
			})
		}
	}

	// --- Menú ---
	priceListID := newUUID(rng)
	base.Put("catalog_price_lists", priceListID, map[string]any{
		"id": priceListID, "name": "General", "active": true, "is_default": true, "updated_at": created, "revision": 1,
	})
	for categoryOrder, category := range menu {
		categoryID := newUUID(rng)
		base.Put("catalog_categories", categoryID, map[string]any{
			"id": categoryID, "name": category.Category, "description": "", "active": true,
			"sort_order": categoryOrder, "revision": 1, "updated_at": created,
		})
		for productOrder, item := range category.Products {
			productID := newUUID(rng)
			var taxRate any
			if item.TaxRate != nil {
				taxRate = *item.TaxRate
			}
			base.Put("catalog_products", productID, map[string]any{
				"id": productID, "category_id": categoryID, "name": item.Name, "description": "", "code": item.Code,
				"barcode": nil, "kind": "product", "base_price": cents(item.Price), "active": true, "archived": false,
				"temporary_unavailable": false, "sort_order": productOrder, "revision": 1, "updated_at": created,
				"tax_rate": taxRate, "price_can_decrease": false, "sold_out_at": nil, "sold_out_until": nil, "sold_out_by": nil,
			})
			for variantOrder, variant := range item.Variants {
				variantID := newUUID(rng)
				base.Put("catalog_variants", variantID, map[string]any{
					"id": variantID, "product_id": productID, "name": variant.Name,
					"code": fmt.Sprintf("%s-V%d", item.Code, variantOrder+1), "barcode": nil,
					"price": cents(variant.Price), "active": true,
				})
			}
		}
	}

	// --- Formas de pago y motivos ---
	methods := []struct {
		Code, Name, Icon, Reference string
		IsCash, AllowsTip           bool
	}{
		{"cash", "Efectivo", "cash", "none", true, true},
		{"card", "Tarjeta", "card", "optional", false, true},
		{"transfer", "Transferencia", "transfer", "required", false, true},
		{"platform", "Plataformas", "platform", "optional", false, false},
	}
	for order, method := range methods {
		id := newUUID(rng)
		base.Put("payment_methods", id, map[string]any{
			"id": id, "code": method.Code, "name": method.Name, "icon": method.Icon, "active": true,
			"sort_order": order, "is_cash": method.IsCash, "reference_mode": method.Reference,
			"allows_tip": method.AllowsTip, "allows_refund": true, "revision": 1,
			"created_at": created, "updated_at": created,
		})
	}
	for order, reason := range []struct {
		Name        string
		Description bool
	}{{"Cliente frecuente", false}, {"Cortesía de la casa", false}, {"Otro", true}} {
		id := newUUID(rng)
		base.Put("discount_reasons", id, map[string]any{
			"id": id, "name": reason.Name, "requires_description": reason.Description, "active": true,
			"sort_order": order, "revision": 1, "created_at": created, "updated_at": created,
		})
	}
	for order, reason := range []struct {
		Name  string
		Waste bool
	}{{"El cliente se retiró", true}, {"Error de captura", false}} {
		id := newUUID(rng)
		base.Put("account_cancel_reasons", id, map[string]any{
			"id": id, "name": reason.Name, "requires_description": false, "prepared_is_waste": reason.Waste,
			"active": true, "sort_order": order, "revision": 1, "created_at": created, "updated_at": created,
		})
	}
	for order, name := range []string{"Insumos urgentes", "Mantenimiento"} {
		id := newUUID(rng)
		base.Put("cash_expense_categories", id, map[string]any{
			"id": id, "name": name, "active": true, "sort_order": order, "revision": 1, "updated_at": created,
		})
	}

	// --- Inventario ---
	warehouseID := newUUID(rng)
	base.Put("inventory_warehouses", warehouseID, map[string]any{
		"id": warehouseID, "name": "Almacén general", "description": "", "active": true, "is_default": true,
		"revision": 1, "updated_at": created,
	})
	units := map[string]string{}
	for _, unit := range []struct{ Code, Name, Dimension, Factor string }{
		{"g", "Gramo", "mass", "1"}, {"kg", "Kilogramo", "mass", "1000"},
		{"ml", "Mililitro", "volume", "1"}, {"l", "Litro", "volume", "1000"}, {"pz", "Pieza", "count", "1"},
	} {
		id := newUUID(rng)
		units[unit.Code] = id
		base.Put("inventory_units", id, map[string]any{
			"id": id, "code": unit.Code, "name": unit.Name, "dimension": unit.Dimension, "factor": unit.Factor,
			"system": true, "active": true, "revision": 1, "updated_at": created,
		})
	}
	categories := map[string]string{}
	for order, name := range []string{"Carnes", "Abarrotes", "Bebidas"} {
		id := newUUID(rng)
		categories[name] = id
		base.Put("inventory_categories", id, map[string]any{
			"id": id, "name": name, "active": true, "sort_order": order, "revision": 1,
			"created_at": created, "updated_at": created,
		})
	}
	// El primer insumo queda por debajo de su mínimo: es el que debe salir en el reporte de
	// existencias bajas.
	items := []struct{ Code, Name, Category, Unit, Cost, Quantity, Minimum, Reorder string }{
		{"INS-001", "Arrachera", "Carnes", "g", "0.32", "1500", "5000", "8000"},
		{"INS-002", "Pechuga de pollo", "Carnes", "g", "0.14", "12000", "4000", "6000"},
		{"INS-003", "Tortilla de maíz", "Abarrotes", "pz", "0.9", "900", "300", "500"},
		{"INS-004", "Queso Oaxaca", "Abarrotes", "g", "0.21", "7000", "2000", "3000"},
		{"INS-005", "Refresco de lata", "Bebidas", "pz", "11.5", "240", "48", "96"},
		{"INS-006", "Cerveza", "Bebidas", "pz", "16", "180", "48", "96"},
	}
	for _, item := range items {
		id := newUUID(rng)
		base.Put("inventory_items", id, map[string]any{
			"id": id, "code": item.Code, "barcode": nil, "name": item.Name, "description": "",
			"category_id": categories[item.Category], "base_unit_id": units[item.Unit], "kind": "purchased",
			"active": true, "reference_cost": item.Cost, "min_stock": item.Minimum, "reorder_point": item.Reorder,
			"revision": 1, "created_by": nil, "updated_by": nil, "created_at": created, "updated_at": created,
		})
		stockID := id + ":" + warehouseID
		base.Put("inventory_stock", stockID, map[string]any{
			"item_id": id, "warehouse_id": warehouseID, "quantity": item.Quantity, "updated_at": created,
		})
		adminID := firstUserOf(base, roles["admin"])
		base.Put("inventory_stock_levels", stockID, map[string]any{
			"item_id": id, "warehouse_id": warehouseID, "min_stock": item.Minimum, "reorder_point": item.Reorder,
			"revision": 1, "updated_by": adminID, "updated_at": created,
		})
	}
}

// firstUserOf devuelve el primer usuario con un rol.
func firstUserOf(base *Base, roleID string) string {
	for _, user := range base.Rows("users") {
		if textOf(user.Data, "role_id") == roleID {
			return user.ID
		}
	}
	return ""
}

// loadWorld lee los catálogos de la base.
func loadWorld(base *Base) (*World, error) {
	establishment := base.Get("establishment", "establishment")
	if establishment == nil {
		return nil, errors.New("la base simulada está vacía: genera los datos con «historial»")
	}
	location, err := time.LoadLocation(textOf(establishment.Data, "timezone"))
	if err != nil {
		return nil, fmt.Errorf("la zona horaria del restaurante no se reconoce: %w", err)
	}
	world := &World{Location: location}

	// Usuarios, por el código de su rol.
	roleCodes := map[string]string{}
	for _, role := range base.Rows("roles") {
		roleCodes[role.ID] = textOf(role.Data, "code")
	}
	for _, row := range base.Rows("users") {
		user := User{ID: row.ID, Name: textOf(row.Data, "display_name")}
		switch roleCodes[textOf(row.Data, "role_id")] {
		case "admin":
			world.Admin = user
		case "cashier":
			world.Cashiers = append(world.Cashiers, user)
		case "waiter":
			world.Waiters = append(world.Waiters, user)
		}
	}

	// Cajas con su terminal, y la comandera.
	for _, row := range base.Rows("registers") {
		world.Registers = append(world.Registers, Register{ID: row.ID, Name: textOf(row.Data, "name")})
	}
	for _, device := range base.Rows("devices") {
		registerID := textOf(device.Data, "register_id")
		for position := range world.Registers {
			if world.Registers[position].ID == registerID {
				world.Registers[position].DeviceID = device.ID
			}
		}
		if textOf(device.Data, "kind") == "android" {
			world.Handheld = device.ID
		}
	}

	// Mesas con el nombre de su área.
	areaNames := map[string]string{}
	for _, area := range base.Rows("restaurant_areas") {
		areaNames[area.ID] = textOf(area.Data, "name")
	}
	for _, row := range base.Rows("restaurant_tables") {
		areaID := textOf(row.Data, "area_id")
		world.Tables = append(world.Tables, Table{
			ID: row.ID, Name: textOf(row.Data, "name"), AreaID: areaID, AreaName: areaNames[areaID],
		})
	}

	// Menú: cada producto con su categoría, su tasa y sus variantes.
	general := intOf(base.Get("payment_settings", "payment_settings").Data, "tax_rate")
	categoryNames := map[string]string{}
	for _, category := range base.Rows("catalog_categories") {
		categoryNames[category.ID] = textOf(category.Data, "name")
	}
	variants := map[string][]Variant{}
	for _, row := range base.Rows("catalog_variants") {
		productID := textOf(row.Data, "product_id")
		variants[productID] = append(variants[productID], Variant{
			ID: row.ID, Name: textOf(row.Data, "name"), Price: moneyOf(row.Data, "price", 2),
		})
	}
	for _, row := range base.Rows("catalog_products") {
		categoryID := textOf(row.Data, "category_id")
		rate := general
		if row.Data["tax_rate"] != nil {
			rate = intOf(row.Data, "tax_rate")
		}
		world.Products = append(world.Products, Product{
			ID: row.ID, Name: textOf(row.Data, "name"), Code: textOf(row.Data, "code"), Kind: textOf(row.Data, "kind"),
			CategoryID: categoryID, CategoryName: categoryNames[categoryID],
			Price: moneyOf(row.Data, "base_price", 2), TaxRate: rate, Variants: variants[row.ID],
		})
	}
	for _, row := range base.Rows("catalog_price_lists") {
		if boolOf(row.Data, "is_default") {
			world.PriceListID, world.PriceListName = row.ID, textOf(row.Data, "name")
		}
	}

	// Formas de pago, por su código.
	for _, row := range base.Rows("payment_methods") {
		method := Method{
			ID: row.ID, Name: textOf(row.Data, "name"),
			IsCash: boolOf(row.Data, "is_cash"), AllowsTip: boolOf(row.Data, "allows_tip"),
		}
		switch textOf(row.Data, "code") {
		case "cash":
			world.Cash = method
		case "card":
			world.Card = method
		case "transfer":
			world.Transfer = method
		case "platform":
			world.Platform = method
		}
	}
	for _, row := range base.Rows("discount_reasons") {
		world.DiscountReasons = append(world.DiscountReasons, Reason{ID: row.ID, Name: textOf(row.Data, "name")})
	}
	for _, row := range base.Rows("account_cancel_reasons") {
		world.CancelReasons = append(world.CancelReasons, Reason{
			ID: row.ID, Name: textOf(row.Data, "name"), Waste: boolOf(row.Data, "prepared_is_waste"),
		})
	}
	if categories := base.Rows("cash_expense_categories"); len(categories) > 0 {
		world.ExpenseCategory = categories[0].ID
	}
	itemNames := map[string]string{}
	for _, item := range base.Rows("inventory_items") {
		itemNames[item.ID] = textOf(item.Data, "name")
	}
	for _, row := range base.Rows("inventory_stock") {
		itemID := textOf(row.Data, "item_id")
		world.Stock = append(world.Stock, StockItem{
			ID: itemID, WarehouseID: textOf(row.Data, "warehouse_id"), Name: itemNames[itemID],
		})
	}

	switch {
	case world.Admin.ID == "" || len(world.Cashiers) == 0 || len(world.Waiters) == 0:
		return nil, errors.New("a la base simulada le faltan usuarios")
	case len(world.Registers) == 0 || world.Registers[0].DeviceID == "" || world.Handheld == "":
		return nil, errors.New("a la base simulada le faltan cajas o terminales")
	case len(world.Products) == 0 || len(world.Tables) < 2 || world.PriceListID == "":
		return nil, errors.New("a la base simulada le faltan productos, mesas o la lista de precios")
	case world.Cash.ID == "" || world.Card.ID == "" || world.Transfer.ID == "":
		return nil, errors.New("a la base simulada le faltan formas de pago")
	case len(world.DiscountReasons) < 2 || len(world.CancelReasons) == 0 || world.ExpenseCategory == "":
		return nil, errors.New("a la base simulada le faltan motivos o categorías")
	}
	return world, nil
}
