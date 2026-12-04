# AD-EL POS — Modelo de datos para ADEL POS Cloud

Documento técnico para el proyecto ADEL POS Cloud (el servicio en la nube que recibirá los datos del punto de venta cada 5
minutos). Describe el modelo de datos **tal como está en el código y en el esquema reales de AD-EL POS**, con la fuente de
cada afirmación. Lo que no se pudo comprobar se marca como **«No comprobado»** y se reúne al final.

**Cómo se obtuvo (03/12/2026):**

- **Código:** rama `main`, commit `d4a6310` (fusión de la etapa M1), leído en un árbol de trabajo aparte, sin ramas.
  La etapa L2 (contrato de licencias v1.1.1) está en curso en otra rama y **no** está en `main`: este documento no la describe.
- **Esquema:** una base temporal migrada hasta el esquema vigente de `main` en el clúster aislado de pruebas (puerto 55499):
  `ad-el-pos-server migrate` compilado desde `main` aplicó las 31 migraciones (`migrations_completed applied=31`). Las DDL del
  anexo salen de `pg_dump --schema-only` de esa base. Nada se leyó de la instalación real.
- **Volumen (§15):** lo documentado en la etapa 9H más una medición en una copia aislada del respaldo del sistema anterior
  (procedimiento de la Fase 0 de la M1). Solo se guardaron conteos, promedios y tamaños, y la copia se borró al terminar.
- **Requisitos de la nube:** `REQUISITOS_ADEL_POS_CLOUD_v3.md` no estaba en `docs/`. Este documento responde a la lista de
  la tarea, no a ese archivo.

**Cómo leer las fuentes:** `backend/...:123` es archivo y línea en `main`. `0006` es la migración
`backend/migrations/0006_*.sql`, a veces con su línea (`0006:79`). «Consulta» es una consulta a la base temporal. Todas las
tablas están en el esquema `app` de PostgreSQL. Solo `schema_migrations` vive en `public`.

---

## Resumen

| Dato                  | Valor                                                                                                                                                                          | Fuente                                                         |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------- |
| Servidor              | AD-EL POS **0.18.0**                                                                                                                                                           | `config/product.json` (`version`)                              |
| Esquema               | **31** (migraciones `0001` a `0031`)                                                                                                                                           | `config/product.json` (`schema_version`), `backend/migrations` |
| Tablas                | 169 en `app` y `public.schema_migrations`                                                                                                                                      | Consulta a `information_schema.tables`                         |
| Go                    | 1.27 (`go.mod`: `go 1.27.0`; herramienta 1.27.3)                                                                                                                               | `backend/go.mod`, `docs/DEPENDENCIES.md:7`                     |
| PostgreSQL            | 18 (18.6 en macOS por Homebrew `postgresql@18` y en Windows dentro del instalador)                                                                                             | `docs/DEPENDENCIES.md:8,193`, `standalone/layout_unix.go:78`   |
| Moneda                | Solo MXN; montos `numeric(18,2)` con IVA incluido                                                                                                                              | `0002` (`establishment.currency CHECK = 'MXN'`), §6            |
| Horas                 | `timestamptz` en todas las tablas, salvo 5 columnas de fecha u hora local (§14)                                                                                                | Consulta a `information_schema.columns`                        |
| Sesión de la base     | Go abre cada conexión con `timezone = UTC`                                                                                                                                     | `backend/internal/database/database.go:22`                     |

**Lo esencial para la nube:**

1. **La venta es el libro `app.sales_recognitions`.** Es de solo inserción: un disparador rechaza `UPDATE`, `DELETE` y
   `TRUNCATE`. Cuenta la venta al cerrarse la cuenta liquidada y una reapertura solo agrega diferencias (§4). Todos los
   reportes de ventas leen de ahí (§12).
2. **El día comercial se calcula al consultar.** Empieza a las 05:00 en la zona horaria del establecimiento. No se guarda en
   cuentas ni en ventas. El turno sí guarda una fecha, `cash_shifts.business_date`, pero es la fecha de calendario de su
   apertura y no usa la hora de inicio del día (§5).
3. **Las llaves son UUID** (salvo unas pocas `bigint` identity) y se conservan al restaurar un respaldo y al pasar la base a
   otra computadora. El `server_id` **no** está en la base (§2, §13).
4. **No hay una marca de cambio común a todas las tablas.** Lo financiero es casi todo inmutable (solo inserción), pero
   `restaurant_item_units` se modifica en su lugar y no tiene `updated_at`. Además, las fechas `created_at = now()` no siguen
   el orden de confirmación (§3, §16).
5. **El historial del sistema anterior** vive aparte, en `app.legacy_*`, de solo lectura. Usa otros tipos (`numeric(19,4)`)
   y otras llaves (`batch_id` + id entero). Una venta nunca está a la vez en el historial y en las tablas de AD-EL POS (§2).
6. **Datos de clientes** solo en `restaurant_accounts.customer_name`, `phone`, `name` y `notes`, y en copias dentro de JSON
   (eventos y auditoría) (§10).

### Índice de tablas por tema

| Tema                                     | Tablas                                                                                                                                                                                                                                                                                                                                                                                         | Anexo |
| ---------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----- |
| Cuentas, partidas, unidades y versiones  | `restaurant_accounts`, `restaurant_draft_items`, `restaurant_orders`, `restaurant_items`, `restaurant_item_versions`, `restaurant_item_units`, `takeaway_deliveries`                                                                                                                                                                                                                           | A.1   |
| Cobros, formas de pago, cancelaciones y descuentos | `payment_settings`, `payment_methods`, `payments`, `payment_allocations`, `payment_refunds`, `payment_refund_allocations`, `account_adjustments`, `account_adjustment_allocations`, `account_adjustment_voids`, `payment_authorizations`, `role_discount_limits`, `discount_reasons`, `account_cancel_reasons`, `account_cancellations`                                                       | A.2   |
| Turnos y cortes de caja                  | `registers`, `cash_shifts`, `cash_movements`, `cash_operations`, `cash_expense_categories`, `cash_denominations`, `cash_counts`, `cash_count_lines`, `cash_shift_reports`, `cash_shift_closures`, `cash_closure_comments`                                                                                                                                                                      | A.3   |
| Mesas, uniones, grupos y áreas           | `restaurant_areas`, `restaurant_tables`, `table_groups`, `table_group_sections`, `table_unions`, `table_union_members`, `table_union_events`                                                                                                                                                                                                                                                    | A.4   |
| Productos, categorías, combos y variantes | `catalog_categories`, `catalog_products`, `catalog_variants`, `catalog_combo_slots`, `catalog_combo_options`, `catalog_combo_tiers`, `catalog_complements`, `catalog_option_groups`, `catalog_group_options`, `catalog_option_tiers`, `catalog_product_groups`, `catalog_group_defaults`, `catalog_ingredients`, `catalog_product_ingredients`, `catalog_portions`, `catalog_price_lists`, `catalog_price_entries`, `catalog_promotions` y sus tres relaciones | A.5   |
| Usuarios, meseros y terminales           | `users`, `roles`, `role_permissions`, `user_permissions`, `permissions`, `devices`                                                                                                                                                                                                                                                                                                              | A.6   |
| Inventario (existencias y mínimos)       | `inventory_settings`, `inventory_units`, `inventory_categories`, `inventory_items`, `inventory_presentations`, `inventory_warehouses`, `inventory_station_warehouses`, `inventory_stock`, `inventory_stock_levels`, `inventory_valuations`, `inventory_movements`, `inventory_consumption_requests`, `inventory_unit_consumptions` y, de cocina, `kitchen_unit_releases`                         | A.7   |
| Reconocimiento de ventas                 | `sales_recognitions`                                                                                                                                                                                                                                                                                                                                                                           | A.8   |
| Historial del sistema anterior           | Las 15 `legacy_*`: `legacy_import_batches`, `legacy_import_runs`, `legacy_id_map`, `legacy_sales`, `legacy_sale_lines`, `legacy_line_complements`, `legacy_quantity_changes`, `legacy_discounts`, `legacy_cancellations`, `legacy_payments`, `legacy_cash_shifts`, `legacy_cash_withdrawals`, `legacy_cash_expenses`, `legacy_price_history`, `legacy_sales_recognitions`                    | A.9   |
| Configuración del establecimiento        | `establishment`, `establishment_features`, `restaurant_settings` (y `inventory_settings`, en A.7)                                                                                                                                                                                                                                                                                               | A.10  |
| Mecanismos que podrían servir para sincronizar | `restaurant_operations`, `restaurant_events`, `realtime_events`, `audit_events`, `catalog_change_log`, `catalog_epoch`                                                                                                                                                                                                                                                                  | A.11  |

---

## 1. Estructura (DDL)

Las DDL completas, tal como las da `pg_dump`, están en el **Anexo A**, una sección por tema. Aquí va lo necesario para
entender cada tema.

### 1.1 Cuentas, partidas, unidades y versiones (`0004`, `0006`)

La captura pasa por cinco niveles. Cada nivel tiene su propia tabla:

| Tabla                      | Qué es                                                                                                                                                                                                                                                                       | Fuente                    |
| -------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------- |
| `restaurant_accounts`      | La cuenta (mesa o para llevar). `folio` `bigint` identity, `mode` (`dine_in`, `takeaway`), `table_id`, `price_list_id`, `state`, `merged_into_id`, `opened_by`, `assigned_user_id` (el responsable o mesero), `device_id`, `created_at`, `updated_at`, `revision`, `closed_at` | `0004:39-64`, `0006:24-30` |
| `restaurant_draft_items`   | El borrador sin enviar. Se borra físicamente al confirmar, descartar o cancelar                                                                                                                                                                                                 | `0004:68-80`              |
| `restaurant_orders`        | Cada confirmación (`kind = confirmation`) o modificación (`amendment`), con la fotografía de precios (`pricing_snapshot`) y la cotización (`quote`) en JSON                                                                                                                     | `0004:93-104`             |
| `restaurant_items`         | La partida: un producto del pedido original                                                                                                                                                                                                                                 | `0004:106-111`            |
| `restaurant_item_versions` | Cada versión de la partida (`version` 1, 2…), con lo pedido (`request`), su cotización (`quote_line`, JSON con nombre, categoría, variante, componentes del combo…) y la tasa de IVA congelada (`tax_rate`)                                                                      | `0004:113-125`, `0006:20-22` |
| `restaurant_item_units`    | **La unidad comercial**: una fila por cada pieza vendida (cantidad 1), con su cuenta actual (`account_id`), su versión vigente (`version_id`), `state` (`active`, `cancelled`), `subtotal`, `discount` (promoción) y `total`                                                       | `0004:127-144`            |
| `takeaway_deliveries`      | La entrega de un pedido para llevar (una por cuenta)                                                                                                                                                                                                                        | `0006:247-254`            |

**La unidad es la llave del dinero.** Los pagos por selección, las devoluciones, los descuentos por partida y el
reconocimiento de la venta apuntan a `restaurant_item_units.id`. Al dividir, combinar o transferir, la unidad cambia de
`account_id` y conserva su id y sus centavos (`0004:127`, `operations/merges.go:61`, `operations/transfers.go:163`).

### 1.2 Cobros, formas de pago, cancelaciones y descuentos (`0006`, `0009`, `0021`)

| Tabla                                                          | Qué es                                                                                                                                                                                                                                               | Fuente                    |
| -------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------- |
| `payment_methods`                                              | Formas de pago configurables: `code`, `name`, `icon`, `is_cash`, `reference_mode`, `allows_tip`, `allows_refund`. Se siembran `cash`, `debit`, `credit`, `transfer` y `platforms`                                                                         | `0006:38-59`              |
| `payments`                                                     | El pago aplicado a una cuenta, con copia del nombre del método (`method_name`), turno, caja, `amount`, `tip`, `received`, `change_given`, `reference`, `corrects_payment_id` y los campos de dólares (`received_mxn`, `received_usd`, `usd_rate`, `change_currency`, `change_usd`) | `0006:79-103`, `0007:46-51` |
| `payment_allocations`                                          | En un pago por selección, cuánto se asignó a cada unidad                                                                                                                                                                                            | `0006:106-112`            |
| `payment_refunds` / `payment_refund_allocations`               | La devolución (`kind = refund`) o el reverso de una corrección (`kind = correction`) de un pago concreto, con motivo, quién, quién autorizó y desglose de IVA congelado                                                                                 | `0006:115-149`            |
| `account_adjustments` / `account_adjustment_allocations` / `account_adjustment_voids` | Descuentos manuales, cortesías y cargos (`kind`, `scope` cuenta o partidas, `method` porcentaje o importe, `value`, `amount`, `courtesy`, `tax_rate` del cargo, `concept`, `reason`, `reason_id`, `reason_name`), su reparto por unidad y su cancelación auditada | `0006:153-194`, `0009:54-64` |
| `payment_authorizations`                                       | Cada autorización puntual de un supervisor (`scope`, `requested_by`, `authorized_by`)                                                                                                                                                                | `0006:197-209`            |
| `discount_reasons`, `role_discount_limits`                     | Catálogo de motivos de descuento y límite de descuento por rol                                                                                                                                                                                      | `0009:29-46`, `0006:212-217` |
| `account_cancel_reasons`, `account_cancellations`              | Catálogo de motivos y registro de cada cuenta cancelada (solo inserción)                                                                                                                                                                             | `0021:9-71`               |
| `payment_settings`                                             | Fila única: tasa general de IVA (`tax_rate` 0, 8 o 16), turnos compartidos, tope de caja, rango del tipo de cambio                                                                                                                                  | `0006:6-16`, `0007:26-28`, `0008:317-323` |

### 1.3 Turnos y cortes de caja (`0006`, `0007`, `0008`)

| Tabla                                    | Qué es                                                                                                                                                                                                       | Fuente           |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------- |
| `registers`                              | La caja física. Cada terminal se asocia a una (`devices.register_id`)                                                                                                                                         | `0002`           |
| `cash_shifts`                            | El turno de una caja: `state` (`open`, `closing`, `closed`), `opening_float` y `opening_float_usd`, `business_date`, `usd_rate`, quién abrió, inició el arqueo y cerró                                        | `0006:62-76`, `0008:11-73` |
| `cash_movements`                         | El efecto en caja de cada pago, devolución o reverso (firmado: positivo al cobrar), por método, con lo físico por moneda (`mxn_in`, `mxn_out`, `usd_in`, `usd_out`)                                            | `0006:221-245`, `0007:79-84` |
| `cash_operations`                        | Ingresos, retiros, gastos y correcciones de efectivo (`kind`, `currency`, `direction`, `subtype`, `category_id`, `regularization`, `exceptional`, autorización)                                                 | `0008:166-233`   |
| `cash_counts`, `cash_count_lines`, `cash_denominations` | Conteos por denominación (apertura y arqueo de cierre)                                                                                                                                         | `0008:77-142`    |
| `cash_shift_reports`                     | Cortes parciales y el definitivo, con la fotografía JSON de los totales (`snapshot`)                                                                                                                         | `0008:238-256`   |
| `cash_shift_closures`                    | El cierre: esperado, contado y diferencia por moneda (`difference_mxn = counted_mxn − expected_mxn`, revisado por CHECK)                                                                                      | `0008:261-299`   |

### 1.4 Mesas, uniones de mesas, grupos de mesas y áreas (`0004`, `0031`)

| Tabla                                        | Qué es                                                                                                                                                                                                               | Fuente           |
| -------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------- |
| `restaurant_areas`, `restaurant_tables`      | Áreas y mesas (con posición en el mapa, `active`, `out_of_service`)                                                                                                                                                  | `0004:2-29`      |
| `table_groups`, `table_group_sections`       | Mesa divisible: un nombre («Mesa 3») sobre varias mesas normales del mismo área (las secciones). `source` `manual` o `legacy`                                                                                          | `0031:16-44`     |
| `table_unions`, `table_union_members`, `table_union_events` | Unión de mesas: varias mesas del mismo área que se comportan como una sola («Mesa 5 + 6»). **Una cuenta es de la unión porque su `table_id` es una mesa miembro**: `restaurant_accounts` no tiene columna de unión | `0031:46-106`    |

La venta guarda una fotografía de la unión: `sales_recognitions.table_union_id`, `table_union_name` y `table_union_tables`
(`[{id, name}]`). La cancelación guarda `account_cancellations.table_union_id` y `table_union_name` (`0031:108-130`).

### 1.5 Productos, categorías, combos y variantes (`0003`, `0007`, `0015`)

- `catalog_products.kind` es `product` o `combo` (CHECK `catalog_products_kind_check`). `base_price numeric(14,2)`.
  `tax_rate` es nulo cuando el producto hereda la tasa general (`0007:18-21`).
- `catalog_variants`: presentaciones con precio propio. `catalog_combo_slots`, `_options` y `_tiers`: la estructura del
  combo. `catalog_complements`, `catalog_option_groups`, `catalog_group_options` y `catalog_option_tiers`: complementos y
  grupos de opciones. `catalog_price_lists` y `catalog_price_entries`: listas de precios (la segunda no tiene llave
  primaria, solo `UNIQUE NULLS NOT DISTINCT (list_id, product_id, variant_id)`). `catalog_promotions`: promociones que aplica
  el servidor al confirmar.
- **En la venta, el combo es la unidad vendida.** Sus componentes no suman importe y solo se reportan como cantidades
  preparadas, leídas de `restaurant_item_versions.quote_line->'components'` (`reports/doc.go:58-59`,
  `reports/products.go:182-212`). La variante vendida queda en `sales_recognitions.variant_id` y `variant_name`.

### 1.6 Usuarios y meseros (`0002`, `0025`)

No hay una tabla de meseros. Un mesero es un `users` con un rol (`roles.code`, por ejemplo `waiter`). En la cuenta, el
mesero es el **responsable** `restaurant_accounts.assigned_user_id`, y quien la abrió es `opened_by`. El reconocimiento copia
el responsable que tiene la cuenta **al cerrarse** (`sales_recognitions.responsible_user_id`). Quién capturó cada producto
está en `restaurant_item_versions.author_id`, pero los reportes no lo usan: «El responsable es el de la cuenta al cerrarse;
no es quien capturó» (`reports/employees.go:60-79`). `users` guarda `password_hash` y `pin_hash`, que nunca deben salir del
punto de venta. Los usuarios no se borran: se desactivan (`active`).

### 1.7 Inventario (`0010`, `0011`, `0014`)

Existencias por insumo y almacén en `inventory_stock`, mínimos en `inventory_items.min_stock` (global) y en
`inventory_stock_levels.min_stock` (por almacén), y el libro `inventory_movements`, de solo inserción. Detalle en §11.

### 1.8 Reconocimiento de ventas (`0017`, `0031`)

`sales_recognitions`: una fila por fuente de venta y cierre, con las dimensiones copiadas al reconocer y las medidas `gross`,
`promotion`, `discount`, `courtesy`, `charge`, `net`, `base` y `tax`. Ver §4.

### 1.9 Las tablas `legacy_*` (`0024`)

Son 15 tablas propias del historial importado del sistema anterior (C#/WinForms con SQL Server). Llaves, importes y reglas
en §2 y §15. La DDL completa está en el anexo A.9 (`0024:20-540`).

---

## 2. Identificadores

### 2.1 Tipo de llave primaria y cómo se genera

La lista completa de las 169 llaves primarias sale de una consulta a `pg_index` sobre la base temporal. Las de los temas
pedidos:

| Cómo se genera                                                                                                                         | Tablas (llave primaria `uuid` salvo que se indique)                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| -------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `DEFAULT gen_random_uuid()` de PostgreSQL                                                                                              | `restaurant_accounts`, `restaurant_areas`, `restaurant_tables`, todo `catalog_*` con `id`, `users`, `roles`, `devices`, `registers`, `payment_methods`, `discount_reasons`, `account_cancel_reasons`, `cash_denominations`, `cash_expense_categories`, `sales_recognitions` (`id`), `inventory_items`, `inventory_units`, `inventory_warehouses`, `inventory_categories`, `inventory_presentations` |
| **UUID v4 generado en Go** (`newID()`, 16 bytes de `crypto/rand` con versión 4: `operations/context.go:138`, `payments/context.go:175` → `events/store.go:33`) | `restaurant_orders`, `restaurant_items`, `restaurant_item_versions`, `restaurant_item_units` (`operations/confirmations.go:77,122`), `restaurant_events`, `payments` (`payments/collect.go:500`), `payment_refunds`, `account_adjustments`, `cash_shifts`, `cash_movements`, `cash_operations`, `cash_counts`, `cash_shift_reports`, `table_groups`, `table_unions`, `table_union_members`, `table_union_events`, `inventory_movements`, `legacy_import_batches` (`legacyimport/ids.go:28`) |
| **UUID que manda el cliente**                                                                                                          | `restaurant_operations.id` = el `operation_id` de la petición (clave de idempotencia, `idempotency/idempotency.go:1-6`, `operations/handler.go:97`); `restaurant_draft_items.id` (`operations/drafts.go:128-131`), que se copia en `restaurant_items.draft_item_id`                                                                                                                                                                                       |
| Llave compuesta (sin id propio)                                                                                                        | `payment_allocations` y `payment_refund_allocations` (pago o devolución + unidad), `account_adjustment_allocations` (ajuste + unidad), `account_adjustment_voids` (`adjustment_id`), `account_cancellations` (`account_id`), `takeaway_deliveries` (`account_id`), `cash_shift_closures` (`shift_id`), `cash_count_lines` (conteo + denominación), `table_group_sections` (grupo + mesa), `inventory_stock` y `inventory_stock_levels` (insumo + almacén), `catalog_product_groups` y otras relaciones del catálogo |
| Fila única (`singleton boolean`)                                                                                                       | `establishment`, `payment_settings`, `inventory_settings`, `restaurant_settings`, `catalog_epoch`                                                                                                                                                                                                                                                                                                                                                       |
| `bigint GENERATED ALWAYS AS IDENTITY` como llave primaria                                                                              | `realtime_events.sequence`, `legacy_sales_recognitions.sequence`                                                                                                                                                                                                                                                                                                                                                                                        |
| Texto                                                                                                                                  | `permissions.key`, `establishment_features.code`                                                                                                                                                                                                                                                                                                                                                                                                        |
| Sin llave primaria                                                                                                                     | `catalog_price_entries` (única por `list_id`, `product_id`, `variant_id`)                                                                                                                                                                                                                                                                                                                                                                                |

**Otras columnas identity (no son llave primaria)** (consulta a `information_schema.columns`): `restaurant_accounts.folio`
(el folio visible de la cuenta), `restaurant_events.sequence`, `sales_recognitions.sequence`, `table_union_events.sequence`,
los `folio` de seis documentos de inventario, `legacy_import_batches.seq`, `legacy_import_runs.seq`, `ready_notices.sequence`
y `backup_runs.seq`.

### 2.2 Al restaurar un respaldo

- **El respaldo es solo la base:** `pg_dump --format=custom --no-owner --no-acl` (`standalone/backup.go:66-81`,
  `maintenance/backup.go:201`). La carpeta `identity/` no viaja en el respaldo (`localsetup/license_key.go:33`).
- **Restaurar** recrea la base y la carga con `pg_restore` (`standalone/backup.go:219`). Se conservan exactos todos los
  valores: los UUID, los folios y los contadores de las columnas identity.
- **La trampa: restaurar un respaldo viejo.** Las filas posteriores al respaldo desaparecen y los contadores vuelven a su
  valor de entonces. Así se **reusan números con otro contenido**: `restaurant_accounts.folio`, `sales_recognitions.sequence`,
  `restaurant_events.sequence` y `realtime_events.sequence`. Los UUID nuevos no chocan (son aleatorios), pero un UUID que
  la nube ya recibió puede dejar de existir.
- **Precedente en el propio código:** el catálogo descargable resolvió este problema con una **época**:
  `md5(catalog_epoch.epoch ‖ OID de la base ‖ system_identifier del clúster)`. Cambia sola al restaurar, porque el comando
  restore crea la base de nuevo con otro OID, y al pasar los datos a otro clúster. Un cliente con otra época descarga todo
  (`0023:75-79`, `catalog/sync.go:48-56`).

### 2.3 Al transferir la licencia a otra computadora o copiar la carpeta de datos

- La base **no guarda el `server_id`** ni la llave de licencias. Viven en `identity/`, y la base solo tiene segundas copias
  de las revisiones aceptadas y de la última hora confiable (`0028:1-7`).
- **Transferir a otra computadora:** la computadora nueva instala AD-EL POS (identidad nueva: otro `server_id` y otra llave
  Ed25519), restaura el respaldo (la misma base, con los mismos UUID) y activa la licencia con la transferencia del
  servidor de licencias (`licensing/client.go:289-293`, `docs/licencias/INTEGRACION_ADEL_POS.md:107-113`). Resultado:
  **todos los identificadores de la base se conservan y el `server_id` cambia.**
- **Copiar la carpeta de datos** a otra computadora: la huella del equipo no coincide y la instalación queda como
  **copiada**. El único camino es «crear identidad nueva», que aparta `identity/` y crea otro `server_id` y otra llave, sin
  tocar la base (`licensing/machine_record.go:14-29`, `localsetup/identity_regenerate.go:11-17`). Detalle en §13.

### 2.4 En las `legacy_*`

- **Llaves:** `(batch_id, legacy_id)` en las tablas que tenían llave entera en el sistema anterior (`legacy_sales`,
  `legacy_sale_lines`, `legacy_payments`, `legacy_cancellations`, `legacy_cash_shifts`, `legacy_cash_withdrawals`).
  `(batch_id, position)` en las que no la tenían (`legacy_line_complements`, `legacy_quantity_changes`, `legacy_discounts`,
  `legacy_cash_expenses`, `legacy_price_history`; `position` es el orden en el paquete). `legacy_sales_recognitions.sequence`
  es identity. `legacy_id_map` es `(batch_id, entity, legacy_key)` → `new_id` (`0024:113-127`).
- **`batch_id`** es el lote de importación (UUID de Go). Un reemplazo crea otro lote y borra las filas del anterior en la
  misma transacción (`0024:66-68`). Pero solo se puede importar o reemplazar en una **instalación limpia**: sin cuentas,
  pedidos, pagos, turnos, cocina, inventario ni ventas propias (`legacyimport/clean.go:9-12,26-48`). En cuanto AD-EL POS
  registra su primera operación, el lote vigente ya no puede cambiar.
- **El folio del anterior no es único:** la importación encontró 54 ventas con la marca `duplicate_folio`
  (`docs/ETAPA_9H_AVANCE.md:1883,1898`: 27 folios repetidos, cada uno en 2 ventas). La llave es `legacy_id`, no `folio`.
- **¿Puede una venta estar en los dos lados?** No. La importación escribe solo en `legacy_*` y en el catálogo, las mesas y
  los usuarios vivos; nunca crea `restaurant_accounts`, `payments` ni `sales_recognitions` (`legacyimport/write_live.go:15-19`,
  `0024:35-37`). Como además exige una instalación sin operación propia, todo lo de AD-EL POS es posterior a la importación.
  **No comprobado:** ninguna regla compara fechas entre los dos lados. Si el restaurante siguiera usando el sistema anterior
  después de tomar el respaldo, esas ventas simplemente no estarían en AD-EL POS.
- **Cómo se distinguen:** por la tabla. En los reportes que unen los dos libros, la cuenta del anterior recibe un UUID
  sintético `00000000-0000-0000-0000-<legacy_sale_id en hexadecimal>`, que no choca con los UUID v4, y su producto sin
  catálogo `00000000-0000-0000-0001-…` (`reports/legacy.go:148-153`). La columna «Datos» marca «AD-EL POS», «Sistema
  anterior» o los dos (`reports/legacy.go:56-59`).
- **Lo vivo importado conserva su UUID:** al repetir la migración, el catálogo, las mesas y los usuarios importados se
  actualizan en su lugar con el mismo id (`legacyimport/write_live.go:15-19`). Así, `legacy_sale_lines.product_id` y
  `restaurant_items.product_id` apuntan al mismo producto.

---

## 3. Cambios

### 3.1 Qué tablas tienen `updated_at`, `revision` o algo parecido

Consulta a `information_schema.columns` (anexo A):

| Tabla                                                                                                                     | Marcas                                     | Cuándo cambian                                                                                                                                                                                                                                                                                                                |
| ------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `restaurant_accounts`                                                                                                     | `revision`, `updated_at`, `created_at`     | `touch()` sube las dos en cada cambio de contenido (`operations/queries.go:54-64`), y el cierre y la reapertura también (`payments/collect.go:648,685`). **Excepciones:** «Datos del cliente», el nombre que pone una unión y mover a una mesa unida cambian `updated_at` sin `revision` (`operations/takeaway.go:73`, `tableunions/settle.go:147`, `operations/table_unions.go:597,860`). **Un pago parcial no cambia ninguna de las dos.** |
| `restaurant_draft_items`                                                                                                  | `updated_at`                               | Al guardar el borrador                                                                                                                                                                                                                                                                                                        |
| `restaurant_item_units`                                                                                                   | solo `created_at` y `cancelled_at`         | **Se modifica en su lugar sin marca:** cambia de cuenta (`account_id`), de versión e importes al editar la partida (`operations/amendment_persistence.go:56-57`) y de estado al cancelarse                                                                                                                                                      |
| `restaurant_item_versions`, `restaurant_orders`, `restaurant_items`                                                       | `created_at` (`version` por partida)       | Inmutables: una edición crea otra versión                                                                                                                                                                                                                                                                                     |
| `payments`, `payment_refunds`, `account_adjustments`, `account_adjustment_voids`, `payment_authorizations`, `cash_movements`, `cash_operations`, `cash_shift_reports`, `cash_closure_comments` | `created_at`                     | Solo inserción por diseño («los registros financieros son inmutables», `0006:2`). **Sin disparador que lo impida**                                                                                                                                                                                                              |
| `sales_recognitions`                                                                                                      | `sequence`, `recorded_at` (`clock_timestamp()`) | Solo inserción, con disparador (`0017:116-127`)                                                                                                                                                                                                                                                                         |
| `account_cancellations`                                                                                                   | `created_at`                               | Solo inserción, con disparador (`0021:60-71`)                                                                                                                                                                                                                                                                                 |
| `cash_shifts`                                                                                                             | `revision` (sin `updated_at`)              | Abrir (revisión 1), tipo de cambio, iniciar o cancelar el arqueo y cerrar (`payments/shifts.go:496`, `payments/cash_closing.go:93,220,379`)                                                                                                                                                                                                                                                                   |
| `cash_counts`                                                                                                             | `revision`, `updated_at`                   | Borrador del arqueo hasta confirmarlo                                                                                                                                                                                                                                                                                         |
| `cash_shift_closures`, `takeaway_deliveries`, `*_allocations`                                                             | ninguna (sí `closed_at` y `delivered_at`)  | Solo inserción                                                                                                                                                                                                                                                                                                                |
| `table_unions`                                                                                                            | `revision`, `updated_at`                   | Al cambiar el nombre o deshacerse                                                                                                                                                                                                                                                                                             |
| `table_groups`                                                                                                            | `revision`, `updated_at`, `removed_at`     | Administración de grupos                                                                                                                                                                                                                                                                                                      |
| `table_union_members`                                                                                                     | `joined_at`, `left_at`                     | Al entrar o salir de la unión                                                                                                                                                                                                                                                                                                 |
| Catálogo (`catalog_categories`, `_products`, `_complements`, `_price_lists`, `_promotions`), `restaurant_areas`, `restaurant_tables`, `payment_methods`, `discount_reasons`, `account_cancel_reasons`, `inventory_items`, `inventory_warehouses`, `inventory_stock_levels`, `*_settings` | `revision`, `updated_at` | Edición con revisión optimista. Además, todo el catálogo deja huella en `catalog_change_log` (§16)                                                                                                                                                                        |
| `catalog_variants`, `catalog_price_entries`, `catalog_combo_*`                                                            | ninguna propia                             | Se reescriben al guardar el producto o la lista (`catalog/product_persistence.go:83-144`, `catalog/persistence.go:217`); la bitácora del catálogo los registra como cambio del producto o de la lista                                                                                                                       |
| `users`                                                                                                                   | `updated_at`                               | Edición de usuario                                                                                                                                                                                                                                                                                                            |
| `inventory_stock`, `inventory_valuations`                                                                                 | `updated_at`                               | Las actualiza el libro de movimientos                                                                                                                                                                                                                                                                                         |
| `inventory_movements`                                                                                                     | `seq`, `recorded_at`                       | Solo inserción, con disparador                                                                                                                                                                                                                                                                                                |

### 3.2 ¿Puede cambiar una cuenta después de cerrada?

Sí, pero solo por tres caminos. Una cuenta cerrada (`state = closed`) no admite cobros, descuentos, cargos ni ediciones:
`ACCOUNT_NOT_OPEN` en `payments/adjustments.go:85,329,387` y `payments/collect.go:146`. Las operaciones de partidas exigen
una cuenta abierta (`ensureOpen` y la condición `state='open'` de `touch()`, `operations/queries.go:55-56`).

| Caso                                                         | Qué pasa                                                                                                                                                                                                                                                                                                                                                                                                                       | Tablas que se tocan                                                                                                                                                                       |
| ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Devolución** (de un importe, de partidas o total)          | Si deja saldo pendiente, **la cuenta se reabre** (`state='open'`, `closed_at=NULL`, `revision+1`; `payments/refunds.go:426` → `reopenIfPending`, `payments/collect.go:677-692`). Ya abierta, admite cancelar unidades, cobrar de nuevo, etc. Al volver a quedar liquidada se cierra otra vez y el libro registra **solo las diferencias** (`recognition_kind = resettlement`). La devolución **nunca resta de la venta**: se reporta con los cobros, en su día (`0017:22-23`) | `payment_refunds`, `payment_refund_allocations`, `cash_movements` (`kind=refund`, negativo), `restaurant_accounts`, `audit_events`, `realtime_events`; después, lo que se haga con la cuenta abierta y, al cerrar, `sales_recognitions` |
| **Corrección de un pago** (método equivocado)                | Un reverso (`payment_refunds.kind = correction`) más un pago nuevo con `corrects_payment_id`, los dos en el **turno original**, que debe seguir abierto (`SHIFT_CLOSED` si no; `payments/refunds.go:445-447,515`). **No reabre la cuenta** ni cambia la venta                                                                                                                                                              | `payment_refunds`, `payment_refund_allocations`, `payments`, `cash_movements` (`correction_reversal` y `payment`)                                                                          |
| **Cancelar**                                                 | Una cuenta cerrada no se cancela directamente: exige no tener pagos netos ni ajustes vigentes (`payments/guards.go:151-163`). Solo es posible después de reabrirla con una devolución total y quitar sus ajustes. Cancelarla **no escribe en `sales_recognitions`** (el único que escribe ahí es `payments/recognition.go:390`, además del relleno de `0017:157`): **la venta reconocida en el primer cierre se queda**, y la devolución se ve en los cobros. **No comprobado por prueba;** se deduce del código | `restaurant_item_units`, `restaurant_accounts` (`voided`), `account_cancellations`, `restaurant_events`                                                                                    |

**«Reabierta» en los reportes:** `sales.in_progress` muestra como «Reabierta» toda cuenta abierta que ya se cerró alguna
vez, incluida la que quedó abierta con saldo 0 tras una devolución y la cancelación de sus unidades
(`reports/sales_progress.go:15-21`). Esa cuenta no vuelve a cerrarse sola, porque cerrar exige al menos una unidad activa
(`payments/finance.go:447`: `Settled = len(units) > 0 && balance <= 0`).

### 3.3 Borrados: físicos o lógicos, tabla por tabla

Las únicas sentencias `DELETE` del servidor son estas (búsqueda de `DELETE FROM app.` en `backend/internal`). **Ninguna
toca ventas, pagos, devoluciones, ajustes, turnos, movimientos de caja, cuentas, partidas, unidades, reconocimientos ni
movimientos de inventario.**

| Tabla                                                                                                                                         | Borrado                                                                                                                                                                                                         | Fuente                                                                                         |
| --------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------- |
| `restaurant_draft_items`                                                                                                                      | **Físico** al confirmar, descartar, cancelar o al capturar sin conexión                                                                                                                                       | `operations/confirmations.go:46`, `drafts.go:112`, `accounts_release.go:139`, `account_cancellation.go:188`, `offline_orders.go:1140` |
| `restaurant_accounts`                                                                                                                         | **Lógico:** `state` `voided` (cancelada, descartada, liberada o anulada antes de la 9D) o `merged` (combinada). Nunca se borra                                                                                 | `operations/account_cancellation.go:203`, `accounts_release.go:87,142`, `merges.go:71`          |
| `restaurant_item_units`                                                                                                                       | **Lógico:** `state = cancelled` + `cancelled_at`                                                                                                                                                                | `operations/cancellations.go:71`, `amendment_persistence.go:43`                                |
| `account_adjustments`                                                                                                                         | **Lógico:** una fila en `account_adjustment_voids`                                                                                                                                                              | `0006:185-194`                                                                                 |
| `payments`                                                                                                                                    | Nunca. Se compensa con `payment_refunds`                                                                                                                                                                        | `0006:2`                                                                                       |
| `cash_operations`                                                                                                                             | Nunca. Una corrección es otra fila que invierte la original                                                                                                                                                     | `0008:160-165`                                                                                 |
| `cash_count_lines`                                                                                                                            | **Físico** al reemplazar el desglose del borrador del arqueo                                                                                                                                                    | `payments/cash_counts.go:173`                                                                  |
| `table_group_sections`                                                                                                                        | **Físico** al quitar o editar un grupo; el grupo queda con `active = false` y `removed_at`                                                                                                                      | `operations/table_groups.go:106,208`, `0031:12-15`                                             |
| `table_unions`, `table_union_members`                                                                                                         | Nunca: la unión se deshace (`state = dissolved`), el miembro sale (`left_at`)                                                                                                                                   | `0031:46-83`                                                                                   |
| Catálogo: `catalog_price_entries`, `catalog_option_tiers`, `catalog_product_ingredients`, `catalog_group_defaults`, `catalog_product_groups`, `catalog_combo_*`, relaciones de promociones | **Físico** al reescribir el producto, la lista o la promoción                                                                                                                                     | `catalog/persistence.go:164,217,280`, `catalog/product_persistence.go:83-144`                  |
| Catálogo: `catalog_products`, `catalog_categories`, `catalog_variants` y demás                                                                | **Lógico** (`active`) en la operación normal. **Físico** solo en «Quitar datos de prueba»                                                                                                                      | `maintenance/apply.go:84-99`                                                                   |
| `users`, `roles`, `registers`, `payment_methods`, motivos, áreas, mesas                                                                       | **Lógico** (`active`). `role_permissions`, `user_permissions` y `role_discount_limits` se reescriben (físico)                                                                                                  | `administration/roles.go:119,145`, `administration/users.go:255`                               |
| `inventory_stock_levels`, `inventory_supplier_items`, `inventory_purchase_order_lines` (orden en borrador), `inventory_count_lines` (conteo en curso) | **Físico**                                                                                                                                                                                         | `inventory/stock_levels.go:197`, `suppliers.go:700`, `purchase_orders.go:521`, `counts.go:706` |
| `license_seats`, `pin_attempts`, `login_attempts`, `device_pairing_requests`, `ready_notices` (más de 2 días), `kitchen_pending_changes`, `device_local_printers`, `kitchen_*_stations`, `kitchen_route_stations`, `register_receipt_printers` | **Físico** (técnicas o de configuración)                                                                                                                                              | `licenseseats/store.go`, `administration/pin.go`, `pairing_cleanup.go:25`, `kitchen/preparation.go:198` |
| `legacy_*`                                                                                                                                    | **Físico** solo al reemplazar el lote completo, dentro de la importación. El disparador por sentencia rechaza cualquier otra escritura                                                                         | `0024:44-64,66-68`                                                                             |

**«Quitar datos de prueba»** (etapa 9F; `maintenance/signatures.go:1-9`, `maintenance/apply.go:27-32`):

- Identifica impresoras, estaciones, rutas, productos y categorías creados por las pruebas automáticas, solo por la firma
  exacta de cada archivo de prueba.
- **Borra físicamente** lo que no tiene operaciones: `catalog_price_entries`, `catalog_group_defaults`,
  `catalog_product_groups`, `catalog_product_ingredients`, `catalog_variants` y `catalog_products` de esos productos;
  `catalog_category_quick_notes` y `catalog_categories`; `kitchen_routes`, `kitchen_route_stations`, `kitchen_stations` y sus
  relaciones; y `kitchen_printers` (`maintenance/apply.go:54-103`).
- **Desactiva** lo que ya tiene operaciones registradas.
- **Desvincula** la configuración que apuntaba a ello: impresora de tickets, cajón, precuentas y productos sin ruta.
- Antes crea un respaldo y nunca toca ventas, pagos, cortes, movimientos de inventario, cuentas, documentos ni auditoría.

---

## 4. Venta reconocida

### 4.1 Definición exacta

- **La venta cuenta cuando la cuenta se cierra liquidada, en la fecha y hora del cierre** (`0017:10-26`,
  `reports/doc.go:19-22`).
- El cierre lo hace `payments.closeIfSettled` (`payments/collect.go:635-674`). Una cuenta de salón se cierra al quedar en
  saldo 0, con al menos una unidad activa y sin borrador. **Una cuenta para llevar se cierra solo cuando, además, se
  entregó** (`collect.go:642-646`). En la misma transacción se escribe el libro (`recognizeSales`, `collect.go:663-667`).
- Lo llaman el cobro (`collect.go:604`), un ajuste que deja la cuenta en cero, como una cortesía (`adjustments.go:289`), y
  la entrega del pedido para llevar (`delivery.go:50`).
- **Venta del periodo = Σ de los renglones de `sales_recognitions` con `recognized_at` en el periodo** (`0017:22`).
- Medidas por renglón (`reports/doc.go:23-35`; los CHECK de `0017:89-90` las amarran):
  - `gross`: precio antes de promociones, IVA incluido;
  - `promotion`: promociones del catálogo, de `restaurant_item_units.discount`;
  - `discount`: descuentos manuales, sin cortesías;
  - `courtesy`: cortesías;
  - `charge`: cargos de cuenta;
  - `net = gross − promotion − discount − courtesy + charge`;
  - `base + tax = net`.
- **Fuentes de un renglón** (`source_kind`, `0017:15-18,93-102`):
  - `unit`: una unidad activa (cantidad 1, bruto, promoción y neto);
  - `allocation`: la parte de un descuento o cortesía por partida asignada a una unidad (cantidad 0, neto negativo);
  - `adjustment`: un descuento o cortesía general de la cuenta, repartido entre tasas de IVA, o un cargo general.
- **Cuentas cerradas** = cuentas con su primer reconocimiento en el periodo:
  `count(DISTINCT account_id) FILTER (WHERE recognition_kind <> 'resettlement')` (`reports/sales.go:24`). Ticket
  promedio = venta neta ÷ cuentas cerradas (`reports/sales.go:106-108`).
- **No son venta:**
  - las propinas, que están en `payments.tip` (`0006:78`, `reports/doc.go:28`);
  - las devoluciones, que se reportan con los cobros en su día (`0017:22-23`);
  - las unidades canceladas;
  - las cuentas canceladas: «una cuenta anulada no se cierra ni se reconoce» (`operations/account_cancellation.go:27`).

### 4.2 Estados de una cuenta (`restaurant_accounts.state`)

| Estado   | Significado                                                                                                                                                                                                                                                                                                                                     | Fuente                                  |
| -------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------- |
| `open`   | Abierta. También la **reabierta** por una devolución y el **pedido para llevar pagado sin entregar**                                                                                                                                                                                                                                              | `0004:52`, `payments/collect.go:677-692` |
| `closed` | Liquidada (y entregada, si es para llevar). `closed_at` es la hora del **último** cierre: una reapertura lo borra y un nuevo cierre lo mueve. **No sirve para reportar** (`0017:11-13`)                                                                                                                                                          | `0006:24-30`                            |
| `merged` | Combinada en otra: `merged_into_id`. Sus unidades activas pasaron a la cuenta destino. Solo se combina una cuenta sin pagos ni ajustes (`operations/merges.go:52-55`)                                                                                                                                                                            | `operations/merges.go:61-71`            |
| `voided` | Anulada. Hay **cuatro motivos**, que se distinguen por el último evento terminal de `restaurant_events`: `account.cancelled` (cancelada con motivo, con su fila en `account_cancellations`), `account.discarded` (vacía o solo con borrador; no es una cancelación), `account.released` (liberada vacía) y `account.void` (anulación con motivo libre anterior a la etapa 9D; el código actual ya no la produce) | `operations/account_cancellation.go:14-37`, `accounts_release.go:54-58,98-105`, `reports/cancellations.go:76-104` |

### 4.3 Cuándo cuenta como venta, devoluciones y reaperturas

- **Primer cierre** (`recognition_kind = initial`): se reconoce todo lo que tiene la cuenta.
- **Reliquidación** (`resettlement`): una devolución que deja saldo reabre la cuenta (§3.2). Al volver a cerrarse, el libro
  inserta para cada fuente **la diferencia entre su objetivo y lo ya reconocido** de esa fuente en cualquier cuenta. Si nada
  cambió, no escribe nada. Una unidad cancelada después de reabrir resta en el día del nuevo cierre
  (`payments/recognition.go:13-24`, `0017:19-21`).
- **Relleno inicial** (`backfill`): la migración `0017` reconoció con este tipo las cuentas que ya estaban cerradas al
  instalar la 9A, con limitaciones documentadas (`0017:145-155`).
- **La unidad se cuenta una sola vez,** aunque haya pasado por varias cuentas (división, transferencia, combinación). La
  suma es global por fuente (`payments/recognition.go:20-24`, `reports/sales.go:14-16`).
- **Turno y caja de la venta:** los del pago registrado en la misma operación. Si no hubo pago (una cortesía o una
  entrega), los del turno activo de la caja de la terminal que cerró, si existe (`payments/recognition.go:25-26`).
- **La venta queda en el día del cierre,** no en el de la apertura ni en el del pago. Un pedido para llevar pagado el lunes
  y entregado el martes es venta del martes, y su cobro es del lunes (§16.3).

---

## 5. Día comercial

### 5.1 La función que lo calcula

- **Go:** paquete `backend/internal/businessday`. Lo usan inventario y reportes, para que haya una sola definición
  (`businessday/day.go:1-13`).
  - `Load` lee la configuración (`day.go:50-69`):
    `SELECT e.timezone, extract(hour FROM s.operating_day_cutoff), extract(minute FROM s.operating_day_cutoff) FROM app.inventory_settings s CROSS JOIN app.establishment e`.
    Sin esas filas usa UTC a las 05:00. Una zona horaria que Go no conoce se toma como UTC.
  - `DayOf` asigna un instante al día cuya hora de inicio local ocurrió en ese instante o antes. Con 05:00, una venta de la
    01:30 del día 11 pertenece al día 10 (`day.go:98-115`). Trata los cambios de horario: si la hora no existe, el día
    empieza en el primer instante después del salto; si se repite, en la primera (`day.go:11-13,124-166`).
  - `Bounds` convierte un rango de días en el intervalo `[inicio, fin)` de instantes, para filtrar con índices
    (`day.go:92-96`).
- **SQL de los reportes** (`reports/query.go:59-71`):
  - día: `((columna AT TIME ZONE @tz) - @cutoff::interval)::date`;
  - hora local: `extract(hour FROM columna AT TIME ZONE @tz)`;
  - periodo: `columna >= @from AND columna < @until`, con los instantes que calcula Go.

### 5.2 Dónde se configuran la hora de inicio (05:00) y la zona horaria

| Qué                                        | Dónde                                                                                                                                                                                                                                                       | Fuente                                                                         |
| ------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| Hora de inicio del día («05:00»)           | `app.inventory_settings.operating_day_cutoff time NOT NULL DEFAULT '05:00'`. Desde la 9A se edita solo en la configuración general: `PUT settings/business-day` (permiso `settings.manage`), que la guarda con `revision+1` y la audita como `settings.business_day_changed` | `0010:43`, `administration/business_day.go:12-18,83-96`                        |
| Zona horaria                               | `app.establishment.timezone text NOT NULL`, un identificador IANA validado contra la base de zonas embebida de Go. La elige el asistente inicial y se cambia en `PUT settings` (auditado como `settings.updated`)                                              | `0002:46`, `administration/setup.go:37,49-53`, `administration/settings.go:36-46` |

### 5.3 ¿Se guarda o se calcula?

- **Se calcula al consultar.** Ninguna cuenta, venta, pago ni reconocimiento guarda su día comercial. Todos guardan
  instantes `timestamptz` y los reportes agrupan con la configuración leída en la misma fotografía de la consulta
  (`reports/doc.go:13-15`).
- **Excepciones que sí guardan una fecha:**
  - `cash_shifts.business_date date`: es la **fecha de calendario** de la apertura en la zona del establecimiento,
    `(now() AT TIME ZONE timezone)::date`, **sin la hora de inicio del día** (`0008:19-21`, `payments/shifts.go:401-409`).
    Los turnos anteriores a la 0008 la tienen nula y se calcula con `coalesce(s.business_date, (s.opened_at AT TIME ZONE tz)::date)`
    (`payments/shifts.go:58`, `reports/cash.go:54`). Un turno abierto a las 01:00 queda con la fecha de ese día de
    calendario, aunque esas ventas pertenezcan al día comercial anterior.
  - `inventory_cancellation_classifications.operating_date`: el día operativo de una cancelación que espera su
    clasificación en inventario, fijado con la configuración vigente al cancelar (`0011:248-255`).

### 5.4 Si el restaurante cambia la hora de inicio o la zona horaria

- **Hora de inicio:** «Cambiarla no reescribe registros: solo cambia cómo se agrupan los días en las consultas y el día
  operativo de las cancelaciones futuras» (`administration/business_day.go:17-18`, `businessday/day.go:13`). Todo el
  historial, incluso el de años anteriores, se reagrupa con la hora nueva.
- **Zona horaria:** `settings.go:36-38` solo actualiza `establishment.timezone`. Los instantes guardados no cambian, así que
  todos los días y las horas se recalculan con la zona nueva. Lo que **no** cambia:
  - las `cash_shifts.business_date` ya guardadas, que siguen con la fecha calculada con la zona anterior;
  - el historial `legacy_*`: el sistema anterior guardaba horas locales sin zona y la importación las convirtió a
    instantes con la zona del lote (`0024:38-39`, guardada en `legacy_import_batches.timezone`). Cambiar después la zona del
    establecimiento mueve las horas locales con que se muestra ese historial.
- **Lo que debe saber la nube:** para coincidir con el punto de venta tiene que usar la misma regla (instante + zona + hora
  de inicio **vigentes**). Si guarda el día ya calculado, quedará desfasada después de un cambio de configuración.
- **Horas del historial:** la etapa 9H encontró que, en el respaldo real, las horas quedan una hora antes durante el horario
  de verano de EE. UU., probablemente por un restaurante fronterizo con la computadora en la hora del centro. Afecta las
  horas del día, no los totales por día. Quedó como pregunta abierta al propietario (`docs/ETAPA_9H_AVANCE.md:2036-2052`).

---

## 6. Montos

### 6.1 Tipo de columna

| Uso                                                                                                                                | Tipo                                    | Fuente                                                             |
| ---------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------- | ------------------------------------------------------------------ |
| Todo lo operativo: unidades, pagos, devoluciones, ajustes, movimientos y operaciones de caja, conteos, cierres, reconocimientos, cancelaciones | `numeric(18,2)`: pesos con 2 decimales, **no centavos enteros** | Consulta: 72 columnas `numeric(18,2)`; ninguna columna de centavos |
| Precios del catálogo (`base_price`, precios de variante, de lista, de opciones y combos, precio especial de promoción)               | `numeric(14,2)`                          | Consulta (10 columnas)                                             |
| Tipo de cambio (MXN por USD)                                                                                                       | `numeric(8,2)`                           | `0007:26-51`, `0008:186-187`                                       |
| Porcentajes (límite de descuento por rol, promoción)                                                                               | `numeric(5,2)`                           | `0006:214`                                                         |
| Inventario: cantidades y valores / costos unitarios                                                                                | `numeric(20,6)` / `numeric(24,10)`       | `0010:11-13`                                                       |
| Historial del sistema anterior (`legacy_*`)                                                                                        | `numeric(19,4)`, el `MONEY` del anterior tal cual, sin recalcular | `0024:26-29`                                                       |

En Go el dinero se calcula con `shopspring/decimal` y viaja como cadena en JSON: «Persistencia monetaria numeric de
PostgreSQL; cadenas en JSON» (`docs/DEPENDENCIES.md:39`).

### 6.2 IVA: los precios lo incluyen

- **Los precios incluyen el IVA** (`reports/doc.go:23,29-31`, `0017:24-26`).
- **Tasas:** lista cerrada 16, 8 o 0 %. La general está en `payment_settings.tax_rate` y la propia de un producto, en
  `catalog_products.tax_rate` (nulo = hereda la general) (`0006:5-8`, `0007:18-21`).
- **Cada versión confirmada congela su tasa** en `restaurant_item_versions.tax_rate` (`0006:18-22`). Cambiar después la tasa
  solo afecta lo que se confirme después. Una edición que conserva importes conserva también la tasa de la versión anterior
  (`operations/amendment_persistence.go:23-35`). Un cargo lleva su propia tasa (`account_adjustments.tax_rate`).
- **Cálculo por cuenta y tasa, nunca por unidad** (`payments/money.go:131-152`, `payments/finance.go:386-426`):
  1. bruto por tasa = Σ (total de la unidad − sus descuentos por partida) + cargos de esa tasa;
  2. el descuento general de la cuenta se reparte entre las tasas en proporción a su bruto (`allocate`, en centavos
     exactos);
  3. `base = round(bruto ÷ (1 + tasa), 2)` e `IVA = bruto − base`.
- **En el libro:** el IVA de cada renglón se reparte entre los renglones de la misma cuenta y tasa. Así la suma por cuenta y
  tasa da exactamente el desglose de la cuenta, y la del periodo es la suma de esos desgloses, **nunca un recálculo sobre el
  agregado** (`0017:24-26,313-336`, `reports/doc.go:29-31`).
- **Devoluciones:** cada una guarda su desglose de IVA congelado con las tasas de la venta original
  (`payment_refunds.tax_breakdown`, `0006:129-130`).

### 6.3 Redondeo

- **Regla:** a centavos, con la mitad alejándose de cero (`payments/money.go:65-67`, `catalog/money.go:35-38`).
- **Por partida y unidad:** el catálogo cotiza cada partida (`quote_line`) con su subtotal, la promoción y el total ya
  redondeados (`catalog/calculator.go:244`, `catalog/promotion_calculator.go:85,110`). El importe de la partida se reparte
  entre sus unidades **en centavos enteros**: los centavos que sobran van a las primeras unidades
  (`operations/money.go:40-48`). Ejemplo: 3 × $10.00 con una promoción de $1.00 da descuentos de 0.34, 0.33 y 0.33.
- **Por cuenta:** el descuento general en porcentaje se convierte a importe sobre la cuenta. Su reparto entre unidades y
  tasas, y entre los pagos de una devolución, usa `allocate`: residuos mayores primero y desempate por posición, siempre
  exacto (`payments/money.go:75-121`).

### 6.4 Descuentos por partida o por cuenta

- **Promoción del catálogo:** por unidad, en `restaurant_item_units.discount` (`0006:151-152`).
- **Descuento manual o cortesía:** `account_adjustments.scope` es `items` (por partidas, repartido a unidades en
  `account_adjustment_allocations`) o `account` (general). `method` es `percent` o `amount`. La cortesía es un descuento del
  100 % por porcentaje (`0006:153-175`). Un descuento se cancela con `account_adjustment_voids`, sin borrar el original.
- **Cargo extra:** `kind = charge`, siempre general, por importe y con tasa de IVA (`0006:172-173`).
- **Total de la cuenta** = unidades activas − promociones − descuentos por partida − descuentos generales + cargos
  (`payments/finance.go:426`; `payments/standing.go:5-7` para la fórmula SQL).

### 6.5 Propinas, cambio y pagos mixtos

- **Propina:** `payments.tip`, aparte de `amount`, que es lo aplicado a la venta. Solo si el método la admite
  (`payment_methods.allows_tip`; «Plataformas» no la admite, `0006:59`). Una devolución puede devolver propina
  (`payment_refunds.tip`). **No es venta**: las propinas netas se reportan aparte (`reports/doc.go:38-40`).
- **Cambio:** solo en efectivo. `received` es lo recibido y `change_given = received − amount − tip`, revisado con un CHECK
  (`0006:90-99`). Con dólares activados (función `usd_cash`): `received_usd`, `received_mxn` y `usd_rate`, con
  `received = received_mxn + round(received_usd × usd_rate, 2)`. El cambio se entrega en `MXN` o en `USD` (`change_usd`)
  (CHECK `payments_usd_fields_check`, `0007:46-51`). Lo físico por moneda queda en `cash_movements.mxn_in`, `mxn_out`,
  `usd_in` y `usd_out` (`0007:79-84`).
- **Pagos mixtos y parciales:** son varias filas de `payments` para la misma cuenta. No hay una marca: «Pago mixto: cuenta
  con pagos de más de un método en el periodo; parcial: más de un pago del mismo método (derivados; no existe marca)»
  (`reports/doc.go:43-44`).
- **Pago por selección:** con `payments.kind = selection`, el pago se asigna a unidades concretas en `payment_allocations`.
  Con `general`, no (`0006:87,105-112`).

---

## 7. Cantidades

| Dónde                                                                                            | Tipo y precisión                                                                                                       | Fuente                                         |
| ------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------- |
| **Venta**: cantidad capturada de una partida                                                     | `integer` de 1 a 1000 (`restaurant_draft_items.quantity`). **No hay ventas fraccionarias** (kg, litros)                | `0004:73`                                      |
| **Venta**: unidades                                                                              | Una fila de `restaurant_item_units` por pieza; la cantidad vendida es el número de unidades activas                    | `0004:127-144`                                 |
| **Venta**: libro                                                                                 | `sales_recognitions.quantity integer` (1 por unidad, 0 en descuentos y cargos)                                         | `0017:79`                                      |
| Porciones dentro de una partida (por ejemplo, «media porción» de un ingrediente o complemento)   | Hasta 3 decimales, de 0 a 1000, en el JSON de la personalización y en el catálogo `numeric(12,3)`                       | `catalog/money.go:11,24-33`, consulta (10 columnas `numeric(12,3)`) |
| **Inventario**: existencias, movimientos, recetas, conteos, compras                              | `numeric(20,6)` en la unidad base del insumo (g, ml, pieza o porción). Cada captura guarda además lo capturado y su conversión | `0010:11-13`, `0011:13-16`                      |
| Factor de conversión de unidades                                                                 | `inventory_units.factor numeric(24,10)`                                                                                 | `0010:58-62`                                   |
| Historial del sistema anterior                                                                   | `numeric(19,3)`. Sí admitía fracciones, y hay 31 renglones con cantidad 0 (marca `zero_quantity`)                       | `0024:202-203`, `docs/ETAPA_9H_AVANCE.md:1884` |

---

## 8. Cancelaciones y descuentos

### 8.1 Motivo, quién solicitó y quién autorizó

| Qué                                           | Motivo                                                                                                                                                                                         | Quién lo hizo                                                       | Quién autorizó                                                                                                                                           | Fuente                                          |
| --------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------- |
| Cancelar unidades de una partida              | Texto libre de 5 a 500 caracteres en el evento `item.cancelled`: `restaurant_events.payload->'after'->>'reason'`. No hay columna                                                              | `restaurant_events.author_id` (y `device_id`)                       | **Nadie** desde la 9H: basta el permiso `orders.cancel`. Los eventos de la 9F pueden traer `payload->'after'->>'authorized_by'`                         | `operations/cancellations.go:1-17,31-33,82-86`  |
| Reducir la cantidad de una partida (editar)   | `reason` en el evento `item.modified`, con las unidades en `cancelled_unit_ids`                                                                                                                | `restaurant_events.author_id`                                       | Igual que arriba                                                                                                                                         | `operations/amendment_persistence.go:77-80`     |
| Cancelar la cuenta                            | `account_cancellations.reason_id` + `reason_name` (copia del nombre) + `description` («Otro» la exige). `prepared_is_waste` congelado                                                         | `account_cancellations.cancelled_by`, `device_id`                    | `account_cancellations.authorized_by`: nulo si bastó el permiso propio `accounts.cancel`; un CHECK impide que sea la misma persona                         | `0021:28-55`                                    |
| Descuento o cortesía                          | `account_adjustments.reason_id` + `reason_name` (catálogo `discount_reasons`), `concept`, `reason` libre                                                                                       | `account_adjustments.actor_id`, `device_id`                          | `account_adjustments.authorized_by` si supera el límite del rol (`role_discount_limits`), con su fila en `payment_authorizations` (`requested_by`, `authorized_by`, `scope`) | `0006:153-175,197-209`, `0009:48-64`            |
| Cancelar un descuento o cargo                 | `account_adjustment_voids.reason` (5 a 500)                                                                                                                                                    | `actor_id`                                                          | `authorized_by`                                                                                                                                          | `0006:186-194`                                  |
| Devolución o corrección de un pago            | `payment_refunds.reason` (5 a 500)                                                                                                                                                             | `actor_id`                                                          | `authorized_by` (por encima de `payment_settings.refund_authorization_threshold`, o sin el permiso)                                                      | `0006:115-138`                                  |

### 8.2 Antes o después de mandar a cocina

«Mandar a cocina» es **confirmar** el pedido (`orders.confirm`). Confirmar crea la partida, la versión y las unidades, y
borra el borrador (`operations/confirmations.go:46,77-128`). La cocina las recibe en una **liberación**, inmediata o
programada (`kitchen_releases`). Cada unidad tiene una sola liberación inicial (`kitchen_unit_releases.released_at`,
`0005:119-125`).

| Momento                                                       | Qué queda registrado                                                                                                                                                                                                                                                                                       |
| ------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Antes de confirmar** (borrador)                             | Nada comercial: el borrador se edita o se borra físicamente (`restaurant_draft_items`). Una cuenta vacía o solo con borrador se **descarta**, sin motivo, y no cuenta como cancelación ni sale en reportes (`operations/accounts_release.go:98-105`)                                                          |
| **Confirmado, pero aún no liberado** (pedido programado o retenido) | La unidad pasa a `cancelled`. Cocina cancela la liberación pendiente **sin imprimir** (`operations/account_cancellation.go:18-22`). Inventario no se toca, porque no se consumió                                                                                                                       |
| **Liberado a cocina**                                         | La unidad pasa a `cancelled`. Cocina recibe el aviso de cancelación. Inventario registra una solicitud `cancel` que debe clasificarse: «No preparado» revierte el consumo y «Preparado / merma» lo conserva como merma. El motivo de la cuenta con `prepared_is_waste` la preclasifica, y sin clasificar se aplica «No preparado» automático al pasar el día (`inventory/consumption.go:60-66`, `0011:248-255`, `0021:5-8`) |

El reporte «Productos cancelados» distingue los dos casos con
`EXISTS(SELECT FROM app.kitchen_unit_releases k WHERE k.unit_id = u.id)` → «Liberada a cocina: Sí/No»
(`reports/products.go:237-278`).

### 8.3 Cancelar partidas o cancelar la cuenta completa

- **Partidas:** `POST restaurant/accounts/{id}/cancel` con la versión, la cantidad y el motivo. Cancela las últimas unidades
  libres de esa versión. **Solo se cancelan unidades sin pago asignado ni descuento manual**: las pagadas exigen antes una
  devolución (`operations/cancellations.go:51-58`). La cuenta sigue abierta.
- **Cuenta completa** (etapa 9D): exige que la cuenta no tenga pagos netos, propinas ni ajustes vigentes
  (`payments/guards.go:151-163`). En una sola transacción descarta el borrador, cancela todas las unidades activas con un solo
  evento `account.cancelled`, deja la cuenta `voided` y escribe su fila en `account_cancellations` con las unidades e importe
  cancelados y la unión de mesas en la que estaba (`operations/account_cancellation.go:14-37,186-215`).
- **Reportes:** «Cuentas canceladas» lee `account_cancellations` más las anulaciones con motivo libre anteriores a la 9D
  (`reports/cancellations.go:76-104`). «Productos cancelados» lee las unidades `cancelled` de cualquier origen y recupera
  el motivo del evento (`reports/products.go:250-277`).
- **Cancelar no es devolver:** no mueve dinero (nota de `reports/products.go:278`).

---

## 9. Turnos y cortes

### 9.1 El modelo: por caja, con un responsable

- **El turno es de una caja física** (`cash_shifts.register_id`): como máximo un turno activo (`open` o `closing`) por caja,
  con el índice único `cash_shifts_one_active_idx` (`0008:69-72`).
- **La terminal cobra en el turno de su caja:** `devices.register_id` → turno activo de esa caja. Una terminal sin caja no
  puede cobrar (`payments/shifts.go:98-115,117-171`).
- **El turno lo abre un cajero** (`opened_by`). Si `payment_settings.shared_shifts` es falso, solo quien lo abrió cobra en
  él. Si es verdadero, cualquier usuario con permiso cobra en el turno abierto de la caja (`payments/shifts.go:165-168`).
  Cada pago guarda quién lo registró (`payments.actor_id`).
- No hay turnos por cajero independientes de la caja, ni por terminal (`0006:61`).

### 9.2 Esperado y contado por forma de pago

- **Solo el efectivo tiene esperado y contado,** por moneda (MXN y USD por separado, sin sumar pesos y dólares)
  (`payments/cash_expected.go:7-21`, `0008:258-260`).
- Las demás formas de pago tienen **totales informativos** en el corte (ventas, propinas, devoluciones y neto por método),
  desde `cash_movements` (`payments/cash_reports.go:200-233`). No se cuentan ni tienen diferencia.
- El corte (`cash_shift_reports.snapshot`) guarda (`payments/cash_reports.go:21-91`):
  - los acumulados y lo ocurrido desde el corte anterior;
  - los descuentos y cortesías atribuidos a la caja por la terminal donde se aplicaron (`cash_reports.go:235-251`);
  - lo declarado;
  - en un bloque «sensible», el esperado y las diferencias.

### 9.3 Fondos de caja, retiros y depósitos

| Concepto                       | Dónde                                                                                                                                                                                                                                         | Fuente                                         |
| ------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------- |
| Fondo inicial                  | `cash_shifts.opening_float` (MXN) y `opening_float_usd` (opcional), con su desglose en `cash_counts` (`purpose = opening`)                                                                                                                   | `0006:66`, `0008:15-17,109-134`                |
| Ingresos («depósitos» al cajón) | `cash_operations.kind = income`, `direction = in`. `subtype`: `float_contribution`, `change_supply`, `cash_return`, `other`                                                                                                                 | `0008:166-200`, `payments/cash_model.go:72-77` |
| Retiros                        | `kind = withdrawal`, `direction = out`. `subtype`: `safekeeping`, `partial_withdrawal`, `admin_delivery`, `transfer`, `other`. Exigen autorización (`self` o `supervisor`)                                                                    | `0008:203-216`, `payments/cash_model.go:80-86` |
| Gastos pagados desde caja      | `kind = expense`, `category_id` (`cash_expense_categories`)                                                                                                                                                                                  | `0008:144-158,201`                             |
| Correcciones                   | `kind = correction` con `corrects_operation_id`: invierte la original una sola vez. Una **regularización** corrige una operación de un turno ya cerrado desde el turno vigente y **no cuenta en el esperado** de ninguno                      | `0008:160-165,217-222`                         |

### 9.4 Cómo se calcula la diferencia

- **Esperado por moneda** = fondo + Σ efectivo físico de cobros, devoluciones y reversos (`cash_movements` con `is_cash`;
  lo recibido menos el cambio) + Σ operaciones que entran − Σ operaciones que salen, **sin regularizaciones**
  (`payments/cash_expected.go:82-85,166-196`). Tarjeta, transferencia y plataformas no mueven efectivo.
- **Diferencia = contado − esperado**, por moneda. Positiva es sobrante (`over`), negativa es faltante (`short`) y cero es
  `even`.
- Con tipo de cambio, `difference_equivalent_mxn = difference_mxn + round(difference_usd × usd_rate, 2)`. Los CHECK de
  `cash_shift_closures` lo exigen (`0008:258-299`, `payments/cash_expected.go:126-139`).
- El cierre conserva para siempre el esperado, lo contado y la diferencia. Un comentario posterior del supervisor
  (`cash_closure_comments`) nunca los cambia (`0008:301-311`).

### 9.5 Un turno que sigue abierto al cerrar el día

- **Nada lo cierra solo.** No encontré ningún proceso que cierre o corte turnos por día: los turnos solo se cierran con el
  arqueo (búsqueda en `payments`, `reports` y `administration`). Un turno puede abarcar varios días comerciales.
- **Su fecha** es `business_date` (calendario de la apertura, §5.3).
- **En reportes hay dos vistas** (`reports/cash.go:1-6`):
  - por turno: con la fecha comercial del turno y todos sus importes;
  - por día («Caja por día», `reports/cash_day.go`): cada registro en el día comercial en que ocurrió.
  Las ventas de un turno son las que reconoció (`sales_recognitions.shift_id`, `0017:111-112`).
- **Un turno en arqueo** (`closing`) se excluye de todos los agregados de caja y cobros, con un aviso, hasta que se cierra
  (`reports/doc.go:48`, `reports/payments.go:131-151`).

---

## 10. Tipos de pedido y datos de clientes

### 10.1 Tipos de pedido

| Tipo                                    | Cómo se guarda                                                                                                                                                                                                                                                                                                                                  | Fuente                                                                       |
| --------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| Mesa (salón)                            | `restaurant_accounts.mode = 'dine_in'` con `table_id`, que puede ser una mesa en una unión                                                                                                                                                                                                                                                       | `0004:42-44`                                                                 |
| Para llevar, mostrador, teléfono, ventanilla | **Un solo modo:** `mode = 'takeaway'`, sin mesa (CHECK `mode <> 'takeaway' OR table_id IS NULL`). Se distinguen solo por `origin`, texto libre de hasta 80 caracteres («Selecciona cuenta de salón o pedido para llevar; ventanilla pertenece a para llevar»). El escritorio ofrece «Para llevar», «Mostrador», «Teléfono» y «Ventanilla»; el teléfono del mesero y el pedido sin conexión usan «Para llevar». El valor por omisión en la base es `'Mostrador'` | `0004:48,60`, `operations/accounts_write.go:16-20`, `desktop/src/services/restaurant.ts:740`, `operations/takeaway.go:7-9` |
| Pedido programado                       | `scheduled_at` + `schedule_kind` (`preparation` o `delivery`: programado para prepararse o para entregarse)                                                                                                                                                                                                                                      | `0004:50-51,61`                                                              |
| **Domicilio**                           | **No existe:** no hay un modo, ni dirección de entrega, ni repartidor. «Plataformas» es una forma de pago (`payment_methods.code = 'platforms'`), no un tipo de pedido                                                                                                                                                                         | Consulta de columnas (ninguna dirección fuera de `establishment.address`), `0006:59` |

Los reportes agrupan «Salón» frente a «Para llevar y ventanilla» (`reports/sales.go:283-295`) y el para llevar por `origin`
(`reports/sales.go:317-331`).

### 10.2 Datos de clientes que guarda (para excluirlos)

| Dónde                                                                                         | Qué                                                                                                                                                                                                    | Fuente                                                     |
| --------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------- |
| `restaurant_accounts.customer_name`                                                           | Nombre del cliente (hasta 100)                                                                                                                                                                          | `0004:46`, `operations/takeaway.go:11-24`                  |
| `restaurant_accounts.phone`                                                                   | Teléfono (hasta 40)                                                                                                                                                                                     | `0004:47`                                                  |
| `restaurant_accounts.name`                                                                    | Nombre o referencia de la cuenta (hasta 100). En salón suele ser la mesa; en para llevar puede llevar el nombre del cliente                                                                             | `0004:45`                                                  |
| `restaurant_accounts.notes`                                                                   | Observaciones libres (hasta 2000)                                                                                                                                                                       | `0004:49`                                                  |
| Copias en JSON                                                                                | `restaurant_events.payload` (la cuenta antes y después, con `customer_name` y `phone`), `audit_events.before_state` y `after_state`, la fotografía de cocina (`'customer', a.customer_name`) y los documentos impresos (campo «Cliente») | `operations/queries.go:66-75`, `kitchen/releases.go:53`, `documents/fields.go:36` |
| Texto libre que puede contener datos personales                                               | Motivos y descripciones (`account_cancellations.description`, `payment_refunds.reason`, `account_adjustments.reason`), `cash_operations.notes`, notas de cocina en `restaurant_item_versions.request`     | DDL del anexo                                              |
| Referencias de pago                                                                           | `payments.reference` y `payment_refunds.reference` (folio del comprobante de tarjeta o transferencia, hasta 120)                                                                                         | `0006:92,128`                                              |
| Historial anterior                                                                            | `legacy_sales.account_name`, `legacy_discounts.description`, `legacy_sale_lines.notes`. Los datos personales del anterior (`personal_detalles`) no se importan                                        | `0024:159,266,213`, `docs/ETAPA_9H_AVANCE.md:1845-1846`    |

**El libro de ventas no tiene datos de clientes:** `sales_recognitions` guarda `origin`, mesa, área y responsable, pero ni
nombre ni teléfono del cliente (anexo A.8).

**Datos de empleados que nunca deben salir:** `users.password_hash`, `users.pin_hash`, `devices.secret_hash` y las tablas
de sesiones e intentos (§16.2).

---

## 11. Inventario

| Tema                      | Cómo es                                                                                                                                                                                                                                                                                                                                                                                                                | Fuente                                                     |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------- |
| Activación                | Función activable `inventory_control`, desactivada por omisión. El inventario solo consume liberaciones a cocina posteriores a `establishment_features.enabled_at`                                                                                                                                                                                                                                                       | `0010:15-20`                                               |
| Unidades y conversiones   | `inventory_units` con `dimension` (`mass`, `volume`, `count`, `portion`) y `factor` respecto a la unidad base de su dimensión. Seis unidades de sistema: g (1), kg (1000), ml (1), l (1000), pieza (1) y porción (1). Solo se convierte dentro de la misma dimensión. Las cajas y paquetes son **presentaciones** de cada insumo (`inventory_presentations.base_quantity`), no unidades. Cada documento guarda la cantidad capturada y su conversión a la unidad base | `0010:58-86,135-139`, `0011:13-16`                         |
| Insumos                   | `inventory_items`: independientes de los productos de venta. `base_unit_id`, `kind` (`prepared` para una subreceta almacenable), `reference_cost`                                                                                                                                                                                                                                                                          | `0010:102-133`                                             |
| Mínimos                   | `inventory_items.min_stock` y `reorder_point` (globales, en la unidad base; nulo = sin alerta) **y** `inventory_stock_levels.min_stock` y `reorder_point` por almacén                                                                                                                                                                                                                                                      | `0010:108,121-123`, `0014:426`                             |
| Almacenes                 | **Varios** (`inventory_warehouses`), con uno predeterminado («Almacén general»). Cada estación de cocina consume de su almacén (`inventory_station_warehouses`, historial de solo inserción: vale la asignación con `effective_from` más reciente). Hay traspasos entre almacenes (`inventory_transfers`)                                                                                                                    | `0010:159-195`                                             |
| Existencias               | `inventory_stock (item_id, warehouse_id, quantity numeric(20,6))`. Solo las actualiza el libro de movimientos y **pueden ser negativas**: no bloquean ventas. El costo promedio es uno por insumo (`inventory_valuations`), no por almacén                                                                                                                                                                                   | `0010:197-211`                                             |
| Libro                     | `inventory_movements`: solo inserción (disparador), con `seq`, `stock_after` y costo                                                                                                                                                                                                                                                                                                                                    | Anexo A.7                                                  |
| **Cuándo se descuenta una venta** | **Al liberar la unidad a cocina, no al cobrar ni al cerrar la cuenta.** La liberación registra una solicitud `release` por unidad en la misma transacción (`inventory_consumption_requests`). Un trabajador de Go la procesa después, en transacciones propias e idempotentes, con la receta, las porciones y el almacén vigentes **a la hora de la liberación**. Las modificaciones y cancelaciones de unidades ya liberadas registran `amend` y `cancel`. El estado por unidad queda en `inventory_unit_consumptions` | `0011:183-227`, `inventory/consumption.go:20-29,60-66`     |
| Recetas                   | Versionadas e inmutables (`inventory_recipes`, `_versions`, `_lines`): de producto o variante (la de la variante prevalece), de complemento o de preparación. Hay renglones `takeaway_only` (empaques)                                                                                                                                                                                                                     | `0011:48-149`                                              |
| Lo que nunca se liberó    | Si una cuenta se cierra o se cancela con unidades nunca enviadas a cocina, esas liberaciones se dan por terminadas y **no consumen existencias**                                                                                                                                                                                                                                                                         | `0030:29-34`, `payments/collect.go:656-664`                |

---

## 12. Las consultas que ya calculan los reportes

### 12.0 Reglas comunes

- **Registro cerrado de reportes** en `backend/internal/reports`. Cada reporte declara su `ID`, sus permisos, su base de
  fecha, sus filtros y sus columnas (`reports/doc.go:67-94`).
- **Ejecución:** transacción `REPEATABLE READ READ ONLY`, sin locks consultivos (`reports/doc.go:7-15`).
- **Parámetros con nombre** (`reports/query.go:31-71`):
  - `@from` y `@until`: el intervalo `[desde, hasta)` del periodo, calculado en Go con `businessday.Bounds`;
  - `@tz`: la zona horaria;
  - `@cutoff`: la hora de inicio como intervalo (`'05:00:00'`);
  - un parámetro por filtro.
- **Medidas comunes de ventas** (`reports/sales.go:24-27`):

```sql
count(DISTINCT r.account_id) FILTER (WHERE r.recognition_kind <> 'resettlement') AS accounts,
coalesce(sum(r.quantity),0)::bigint AS quantity, coalesce(sum(r.gross),0) AS gross,
coalesce(sum(r.promotion),0) AS promotion, coalesce(sum(r.discount),0) AS discount,
coalesce(sum(r.courtesy),0) AS courtesy, coalesce(sum(r.charge),0) AS charge,
coalesce(sum(r.net),0) AS net, coalesce(sum(r.base),0) AS base, coalesce(sum(r.tax),0) AS tax
```

- **Condiciones comunes de ventas** (`reports/sales.go:47-60`):
  - `r.recognized_at >= @from AND r.recognized_at < @until`;
  - opcionales: `r.mode`, `r.area_id`, `r.category_id`, `r.product_id`, `r.price_list_id`, `r.origin` y `r.register_id`;
  - el filtro de mesa también encuentra las ventas de las uniones en las que estuvo:
    `(r.table_id = @table_id OR r.table_union_tables @> jsonb_build_array(jsonb_build_object('id', @table_id::text)))`.
- **Nombres:** los reportes muestran el último nombre registrado en el periodo:
  `(array_agg(col ORDER BY r.sequence DESC) FILTER (WHERE col IS NOT NULL))[1]` (`reports/sales.go:62-66`).
- **Con historial importado:** la fuente `r` es la unión `sales_recognitions UNION ALL legacy_sales_recognitions` (§12.10).

### 12.1 Ventas por producto, categoría, mesero y hora

| Reporte                                  | Fuente                                         | Consulta (forma resumida, con las medidas y condiciones comunes)                                                                                                                                                                                                                                                                                                                                                       |
| ---------------------------------------- | ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Ventas por producto (`sales.by_product`) | `reports/sales.go:249-263`                     | `SELECT latest(product_code) AS code, latest(product_name) AS product, coalesce(latest(category_name),'Sin categoría') AS category, <medidas> FROM app.sales_recognitions r WHERE <condiciones> AND r.product_id IS NOT NULL GROUP BY r.product_id`                                                                                                                                                                         |
| Ventas por variante (`sales.by_variant`) | `reports/sales.go:265-281`                     | Igual, con `GROUP BY r.product_id, r.variant_id`                                                                                                                                                                                                                                                                                                                                                                           |
| Ventas por categoría (`sales.by_category`) | `reports/sales.go:233-247`                   | `SELECT coalesce(latest(category_name),'Sin categoría') AS category, <medidas> … AND r.product_id IS NOT NULL GROUP BY r.category_id`. Sin el filtro `product_id IS NOT NULL`, los descuentos generales y los cargos de cuenta no pertenecen a ninguna categoría (`reports/sales.go:44-46,68-72`)                                                                                                                        |
| Ventas por mesero (`employees.responsible_sales`) | `reports/employees.go:60-80`          | `SELECT coalesce(person.display_name,'Sin responsable') AS "user", CASE WHEN r.product_id IS NULL THEN 'Descuentos y cargos generales de cuenta' ELSE latest(r.product_name) END AS product, coalesce(sum(r.quantity),0)::bigint AS quantity, coalesce(sum(r.net),0) AS net, coalesce(sum(r.tax),0) AS tax FROM app.sales_recognitions r LEFT JOIN app.users person ON person.id = r.responsible_user_id WHERE r.recognized_at >= @from AND r.recognized_at < @until GROUP BY r.responsible_user_id, person.display_name, r.product_id`. El responsable es el de la cuenta al cerrarse. **No incluye el historial anterior** |
| Ventas por hora (`sales.by_hour`)        | `reports/sales.go:220-231`                     | `SELECT extract(hour FROM r.recognized_at AT TIME ZONE @tz)::integer AS hour_number, <medidas> … GROUP BY 1`. **Es la hora del cierre** de la cuenta, no la de la apertura                                                                                                                                                                                                                                                 |
| Ventas por día, semana o mes             | `reports/sales.go:171-218`                     | `((r.recognized_at AT TIME ZONE @tz) - @cutoff::interval)::date AS day … GROUP BY 1`. Semana ISO con `to_char(día,'IYYY-"W"IW')` y mes con `to_char(día,'YYYY-MM')`                                                                                                                                                                                                                                                        |
| Ventas del periodo (`sales.summary`)     | `reports/sales.go:147-169`                     | Por tasa de IVA: `GROUP BY r.tax_rate`, con las cifras `accounts`, `net`, `tax`, `quantity` y el ticket promedio (`reports/sales.go:82-116`)                                                                                                                                                                                                                                                                              |
| Cuentas cerradas (`sales.accounts`)      | `reports/sales.go:359-374`                     | Una fila por cuenta: `min(r.account_folio)`, `min(r.recognized_at)` y el tipo de reconocimiento                                                                                                                                                                                                                                                                                                                            |

### 12.2 Cobros por forma de pago (`payments.by_method`)

Fuente: `reports/payments.go:32-46,118-129,186-215,224-232`. Los movimientos firmados del periodo, sin los turnos en arqueo
y dentro del alcance de Caja del usuario:

```sql
WITH movements AS (
    SELECT p.created_at AS at,'payment'::text AS kind,p.id AS payment_id,NULL::uuid AS refund_id,p.account_id,p.method_id,
        p.method_name,p.is_cash,p.register_id,p.shift_id,p.actor_id,p.amount,p.tip,p.corrects_payment_id IS NOT NULL AS corrective
    FROM app.payments p WHERE p.created_at >= @from AND p.created_at < @until
    UNION ALL
    SELECT r.created_at,r.kind,r.payment_id,r.id,r.account_id,r.method_id,r.method_name,r.is_cash,r.register_id,r.shift_id,
        r.actor_id,-r.amount,-r.tip,false
    FROM app.payment_refunds r WHERE r.created_at >= @from AND r.created_at < @until
)
SELECT (array_agg(m.method_name ORDER BY m.at DESC))[1] AS method,
    count(*) FILTER (WHERE m.kind='payment')::bigint AS payments,
    coalesce(sum(m.amount) FILTER (WHERE m.kind='payment'),0) AS collected,
    coalesce(-sum(m.amount) FILTER (WHERE m.kind='refund'),0) AS refunds,
    coalesce(-sum(m.amount) FILTER (WHERE m.kind='correction'),0) AS corrections,
    coalesce(sum(m.amount),0) AS net, coalesce(sum(m.tip),0) AS tips, coalesce(sum(m.amount+m.tip),0) AS received_total
FROM movements m JOIN app.cash_shifts s ON s.id = m.shift_id
WHERE s.state <> 'closing' AND <cashScopeSQL> [AND filtros de método, caja, turno y usuario]
GROUP BY m.method_id
```

- **Cobrado neto** = pagos − devoluciones − reversos de corrección. El pago nuevo de una corrección es un pago, así que una
  corrección nunca duplica lo cobrado (`reports/payments.go:10-14`). La devolución sale por **su** método de salida
  (`reports/payments.go:226`).
- **Para coincidir con el punto de venta,** la nube debe aplicar la misma exclusión de los turnos en arqueo. El alcance de
  Caja (`cashScopeSQL`) es una restricción de permisos del usuario y no aplica a un dueño que ve todo.

### 12.3 Corte de caja

El corte se calcula en Caja (`backend/internal/payments`). El reporte «Turnos de caja» (`cash.shifts`, `reports/cash.go:449`)
usa la misma fórmula (`reports/cash.go:29-31`).

- **Totales por forma de pago del turno** (`payments/cash_reports.go:203-211`):

```sql
SELECT method_name,is_cash,
    count(*) FILTER (WHERE kind='payment'),count(*) FILTER (WHERE kind='refund'),count(*) FILTER (WHERE kind='correction_reversal'),
    coalesce(sum(sale_amount) FILTER (WHERE kind<>'refund'),0)::numeric(18,2)::text,
    coalesce(sum(tip_amount) FILTER (WHERE kind<>'refund'),0)::numeric(18,2)::text,
    coalesce(-sum(net_amount) FILTER (WHERE kind='refund'),0)::numeric(18,2)::text,
    coalesce(sum(net_amount),0)::numeric(18,2)::text
FROM app.cash_movements WHERE shift_id=$1 GROUP BY method_name,is_cash ORDER BY min(created_at),method_name
```

- **Efectivo esperado** (`payments/cash_expected.go:51-56,166-196`):

```sql
-- cobros, devoluciones y reversos en efectivo (lo físico por moneda; un movimiento anterior a la 0007 era solo en pesos)
SELECT coalesce(sum(CASE WHEN mxn_in IS NULL THEN net_amount ELSE mxn_in-mxn_out END),0),
       coalesce(sum(coalesce(usd_in,0)-coalesce(usd_out,0)),0)
FROM app.cash_movements WHERE shift_id=$1 AND is_cash;
-- operaciones de efectivo, sin regularizaciones
SELECT coalesce(sum(amount) FILTER (WHERE currency='MXN' AND direction='in'),0),
       coalesce(sum(amount) FILTER (WHERE currency='MXN' AND direction='out'),0),
       coalesce(sum(amount) FILTER (WHERE currency='USD' AND direction='in'),0),
       coalesce(sum(amount) FILTER (WHERE currency='USD' AND direction='out'),0)
FROM app.cash_operations WHERE shift_id=$1 AND NOT regularization;
-- esperado_mxn = opening_float + Σ cobros_mxn + entra_mxn − sale_mxn   (igual en USD con opening_float_usd)
```

- **Descuentos y cortesías del turno:** se atribuyen a la caja por la terminal donde se aplicaron
  (`payments/cash_reports.go:238-251`): `… FROM app.account_adjustments a JOIN app.devices d ON d.id=a.device_id WHERE a.kind='discount' AND d.register_id=$1 AND a.created_at>=$2 AND NOT EXISTS(… account_adjustment_voids …)`.
  El reporte de caja **no** replica esta atribución (`reports/cash.go:31`).
- **Turno cerrado:** el esperado, lo contado y la diferencia que valen son los guardados en `cash_shift_closures`
  (`reports/cash.go:29-31,253`).
- **Ventas y cobros de un turno:** «la venta es la de las cuentas cerradas en el turno y el cobro, el de sus pagos»
  (`docs/CASH_SHIFTS_AND_RECONCILIATION.md:218`, `reports/cash.go:495`).

### 12.4 Cancelaciones y descuentos

- **Descuentos y cortesías** (`reports/discounts.go`):
  - salen del libro, fechados con el reconocimiento de su venta: `ledgerConditions` + `r.adjustment_kind = 'discount'`
    (`discounts.go:5-37`);
  - el detalle: `SELECT min(r.recognized_at), min(r.adjustment_created_at), min(r.account_folio), CASE WHEN bool_or(r.is_courtesy) THEN 'Cortesía' ELSE 'Descuento' END, CASE min(r.adjustment_scope) WHEN 'items' THEN 'Por partida' ELSE 'General de cuenta' END, coalesce(min(r.reason_name),'Sin motivo del catálogo'), min(r.concept), sum(r.discount+r.courtesy), actor, autorizó FROM app.sales_recognitions r … GROUP BY r.adjustment_id HAVING sum(r.discount+r.courtesy) <> 0`
    (`discounts.go:56-79`);
  - por motivo, usuario o producto: agrupaciones de lo mismo (`discounts.go:114-170`);
  - autorizaciones de supervisor: `payment_authorizations` (`discounts.go:190`).
- **Cuentas canceladas** (`sales.voided_accounts`, `reports/cancellations.go:83-104,157`):
  - `account_cancellations` por `created_at` en el periodo (motivo, descripción, quién canceló, quién autorizó, unidades,
    importe, unión);
  - `UNION ALL` las cuentas `voided` sin registro cuyo último evento terminal es `account.void` (anteriores a la 9D);
  - las descartadas y las liberadas quedan fuera.
- **Cancelaciones por motivo:** `reports/cancellations.go:228`.
- **Productos cancelados** (`products.cancelled`, `reports/products.go:250-277`):
  - unidades con `state = 'cancelled'` y `cancelled_at` en el periodo, con su importe (`u.total`);
  - el motivo, el autor y quién autorizó salen del último evento `item.cancelled`, `item.modified` o `account.cancelled`
    que contiene la unidad en `payload->'after'->'unit_ids'` o `'cancelled_unit_ids'`;
  - «Liberada a cocina», de `kitchen_unit_releases`.
- **Cambios de cantidad:** `products.quantity_changes`, `reports/cancellations.go:277`.

### 12.5 Ventas de salón por mesa o unión (`sales.dine_in`)

`reports/sales.go:297-316`:

```sql
SELECT coalesce(latest(r.area_name),'Sin área') AS area,
       coalesce(latest(r.table_union_name), latest(r.table_name), 'Sin mesa') AS "table", <medidas>
FROM app.sales_recognitions r
WHERE <condiciones> AND r.mode = 'dine_in'
GROUP BY r.area_id, coalesce(r.table_union_id, r.table_id)
```

- La venta de una unión cuenta **una vez**, en la unión, y no en cada mesa.
- Con el filtro de una mesa también salen las uniones en las que estuvo (§12.0).

### 12.6 Los reportes del historial anterior (`legacy`)

**Qué reportes lo leen.** Con un lote importado vigente, **27 reportes** declaran el filtro «Datos» (`all`, `native` o
`legacy`) y leen también `legacy_*`. Sin lote, la consulta es exactamente la de antes (`reports/legacy.go:12-46`,
`reports/doc.go:61-65`). Son estos (los que declaran `data_source`):

- ventas: `sales.summary`, `by_day`, `by_week`, `by_month`, `by_hour`, `by_category`, `by_product`, `by_mode`, `dine_in`,
  `takeaway`, `by_shift`, `accounts`, `evolution`, `voided_accounts` y `cancellations_by_reason`;
- productos: `products.top`, `bottom`, `complements`, `trends` y `quantity_changes`;
- cobros: `payments.by_method`, `by_register`, `by_shift`, `by_user`, `by_day` y `list`;
- caja: `cash.shifts`.

**Ventas y productos.** El libro del anterior se une al de AD-EL POS con las mismas columnas (`reports/legacy.go:155-191`):

```sql
SELECT r.sequence, r.recognition_kind, r.recognized_at, r.account_id, r.mode, r.origin, r.table_id, r.table_name, r.area_id,
       r.area_name, r.shift_id, r.register_id, r.price_list_id, r.source_kind, r.product_id, r.product_name, r.product_code,
       r.category_id, r.category_name, r.tax_rate, r.quantity::numeric, r.gross::numeric, r.promotion::numeric,
       r.discount::numeric, r.courtesy::numeric, r.charge::numeric, r.net::numeric, r.base::numeric, r.tax::numeric,
       0::numeric AS legacy_difference, false AS legacy, r.table_union_id, r.table_union_name, r.table_union_tables
FROM app.sales_recognitions r
UNION ALL
SELECT l.sequence-4611686018427387904, 'legacy', l.recognized_at,
       ('00000000-0000-0000-0000-'||lpad(to_hex(l.legacy_sale_id),12,'0'))::uuid, l.mode, 'Sistema anterior', l.table_id,
       l.table_name, l.area_id, l.area_name, NULL, NULL, NULL,
       CASE WHEN l.entry_kind='line' THEN 'unit' ELSE 'adjustment' END, <producto o sintético>, l.product_name, l.product_code,
       l.category_id, l.category_name, l.tax_rate, l.quantity::numeric,
       (CASE WHEN l.entry_kind='difference' THEN 0 ELSE l.gross END)::numeric, 0, l.discount::numeric, 0, l.charge::numeric,
       l.net::numeric, l.base::numeric, l.tax::numeric,
       (CASE WHEN l.entry_kind='difference' THEN l.net ELSE 0 END)::numeric, true, NULL, NULL, NULL
FROM app.legacy_sales_recognitions l
```

- **Venta neta del anterior** = lo que se debía de cada venta pagada no cancelada: `total + cargo − descuentos`, con
  `Σ net por venta = legacy_sales.amount_due` (`0024:395-405`). Lo que no cuadra con sus renglones es la «Diferencia del
  sistema anterior» (`entry_kind = 'difference'`). Está incluida en la venta neta, fuera del bruto, y no pertenece a ningún
  producto (`reports/legacy.go:30-33`).
- **Sin promociones ni cortesías:** el anterior no las tenía. Sus `recognized_at` son los de `legacy_sales.recognized_at`:
  la fecha del pago con el que se alcanzó lo que se debía (`0024:130-134`).

**Cobros del anterior.** `legacy_payments` por `paid_at`, tal como se guardaron (también en cero o negativos), sin
devoluciones, correcciones ni propinas (que el anterior no registraba) y fuera del alcance de Caja
(`reports/payments.go:67-105`).

**Cortes del anterior.** Solo en «Turnos de caja», tal como se guardaron. No se recalculan (`reports/cash.go:21-24`,
`0024:312-316`).

---

## 13. Identidad

### 13.1 Dónde están el `server_id` y la llave Ed25519, su formato y sus permisos

**Carpeta de la identidad:** `<carpeta de datos>/identity` (`localsetup/identity.go:42`,
`cmd/ad-el-pos-server/host_unix.go:175`):

- macOS (servicio): `/Library/Application Support/AD-EL POS/identity` (`standalone/layout_unix.go:16-20`);
- Windows: `%LOCALAPPDATA%\AD-EL POS\identity` (`standalone/layout_windows.go:11-23`);
- desarrollo: junto a `server.json` (`.local/identity`, `cmd/ad-el-pos-server/main.go:164-168`).

La carpeta es 0700, las llaves 0600, y en Windows la carpeta lleva una ACL privada (`localsetup/identity.go:155-186`).

| Archivo                         | Contenido y formato                                                                                                                                                                                                                                                       | Fuente                                                                     |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------- |
| `identity.json`                 | `{"server_id": "<UUID v4 en minúsculas>", "created_at": "<instante>"}`. Se lee con `DisallowUnknownFields`                                                                                                                                                                 | `localsetup/identity.go:27-34,65-68,133-147`, `license_key.go:24-25`       |
| `server-cert.pem`, `server-key.pem` | Certificado autofirmado ECDSA P-256 de larga vigencia para el HTTPS de la red local. Las terminales fijan la huella SPKI (SHA-256 de la llave pública) al emparejarse                                                                                                  | `localsetup/identity.go:33-40`                                             |
| `license-key.pem`               | **La llave de licencias Ed25519:** PEM `PRIVATE KEY` con un PKCS#8 Ed25519 y nada más, 0600. La pública viaja como base64url sin relleno (la `installation_public_key` del contrato). Se crea una sola vez, **nunca se regenera sola** y **no viaja en los respaldos**       | `localsetup/license_key.go:20-36,44-49,91-116`                             |
| `license-machine.json`          | Registro firmado con esa llave que ata `server_id`, llave pública y huella del equipo (`format`, `server_id`, `installation_public_key`, `machine_fingerprint`, `created_at`, `signature`)                                                                                    | `licensing/machine_record.go:14-50`                                        |
| `licencia/estado.json`, `licencia/vigente.lic` | La licencia vigente (JWS), la revisión más alta aceptada y la última hora confiable. La base guarda segundas copias de las revisiones (`license_revisions`) y de la hora (`license_trusted_time`)                                                         | `licensing/store.go:21-38`, `0028:12-40`                                   |

**El `server_id` no está en la base de datos.** El servidor lo escribe en su bitácora al arrancar (`server_identity_ready`,
`cmd/ad-el-pos-server/main.go:188`). Nunca se debe enviar ni guardar el contenido de las llaves ni de la licencia.

### 13.2 Cómo accede el código Go a la llave para firmar

1. Al arrancar, `localsetup.EnsureLicenseKey(identityDir, licensing.ReadMachineFingerprint)` carga la llave (o la crea la
   primera vez) (`cmd/ad-el-pos-server/license.go:47`, `localsetup/license_key.go:60-78`).
2. `LoadLicenseKey` la lee y la valida: `pem.Decode` → `x509.ParsePKCS8PrivateKey` → `ed25519.PrivateKey`
   (`localsetup/license_key.go:92-116`).
3. Queda en memoria, en las opciones del gestor de licencias.
4. **Para firmar, el código pide la llave a `licensing.(*Manager).signingIdentity()`** (`licensing/manager.go:1001-1013`).
   Esta función devuelve la instalación y la llave privada, y **se niega** (`ErrIdentityUnavailable`,
   `ErrCopiedInstallation`, `ErrMachineUnverified`) si no hay identidad, si la instalación está copiada o si la huella del
   equipo no se comprobó.
5. Firman con ella:
   - `licensing.SignProof(privateKey, message)`: la prueba de posesión, `ed25519.Sign` sobre el mensaje en base64url
     (`licensing/protocol.go:31-36`), que usa el cliente en línea (`licensing/client.go:302,338,367`);
   - el `.licreq` sin conexión (`licensing/offline.go:132`);
   - el registro de la huella (`licensing/machine_record.go:75`).
6. **No hay una función general de «firmar cualquier cosa».** Firmar los envíos a la nube con esta llave exigiría una
   función nueva que pase por `signingIdentity()`.

### 13.3 Servidor principal y terminales

- **La computadora principal** corre el servidor Go y PostgreSQL. `server.json` tiene `installation_mode`
  `server-terminal` o `server-only` (`internal/config/config.go:34,90`). **Solo el servidor Go principal habla con el
  servidor de licencias** (`CLAUDE.md:125`).
- **Las terminales no tienen base de datos.** Son filas de `devices` con `kind` (`desktop`, `android` o `kitchen`). Las de
  red se emparejan con código y guardan `paired_at` y la huella del certificado del servidor que fijaron
  (`server_fingerprint`). La aplicación de escritorio de la propia computadora principal se enroló sin emparejamiento:
  `paired_at` es nulo (`0023:213-226`).
- Una terminal puede estar asociada a una caja física (`devices.register_id`).

### 13.4 Qué cambia en la identidad en cada caso

| Situación                                         | Base de datos                                                                                                                                     | `server_id` y llave                                                                                                                                                                                                                                                                                       | Fuente                                                                                |
| ------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| **Restaurar un respaldo** (en la misma computadora) | Se reemplaza por la del respaldo. Llaves y contadores de entonces (§2.2)                                                                        | **No cambian:** la identidad no está en el respaldo. Si el respaldo es viejo, la revisión mínima de la licencia es el máximo entre `estado.json` y la base                                                                                                                                                   | `localsetup/license_key.go:33`, `0028:12-17`                                          |
| **Copiar la carpeta de datos** a otra computadora | Igual a la original (la carpeta incluye `postgres/`)                                                                                              | La huella del equipo (SHA-256 de un prefijo + el `IOPlatformUUID` de macOS o el `MachineGuid` de Windows) no coincide con `license-machine.json`: la instalación se trata como **copiada** y la licencia se ignora («Sin activar con datos»). La única salida es **crear una identidad nueva**: se aparta `identity/` a `identity-reemplazada-AAAAMMDD-HHMMSS` y se crean otro `server_id`, otro certificado (las terminales deben volver a emparejarse) y otra llave Ed25519. La base no se toca | `standalone/layout.go:58-59`, `licensing/machine.go:16-17,43`, `licensing/machine_record.go:20-24`, `localsetup/identity_regenerate.go:11-17`, `licensing/datapresence.go` |
| **Transferir la licencia** a otra computadora     | La lleva un respaldo restaurado en la nueva: mismos UUID                                                                                          | La nueva tiene **su propia identidad** (otro `server_id` y otra llave). Activa con `POST /v1/activations/transfer`; la anterior recibe su cierre `revoked` / `transferred` en su siguiente consulta                                                                                                          | `licensing/client.go:289-293`, `docs/licencias/INTEGRACION_ADEL_POS.md:107-114`       |

**Para la nube:** el `server_id` identifica una instalación, no al restaurante. Cambia al transferir la licencia y al
reparar una copia, mientras la base y sus UUID siguen siendo los mismos.

---

## 14. Versiones

| Componente             | Versión                                                                                         | Fuente                                                            |
| ---------------------- | ----------------------------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| Go                     | `go 1.27.0` en `go.mod`; compilador 1.27.3 (macOS ARM64 y Windows amd64)                        | `backend/go.mod`, `docs/DEPENDENCIES.md:7,188`, `.tools/go/VERSION` |
| PostgreSQL             | 18. La base temporal de este documento reportó `PostgreSQL 18.6 (Homebrew)`. En Windows viaja PostgreSQL 18.6 (EDB 18.6-1). El código busca `postgresql@18` | `docs/DEPENDENCIES.md:8,193`, `standalone/process_unix.go:151`, consulta `version()` |
| Driver                 | `pgx` v5 (`github.com/jackc/pgx/v5`)                                                             | `backend/go.mod`                                                  |
| Esquema                | 31                                                                                               | `config/product.json`                                             |

**Horas:** todas las columnas de instante son `timestamptz`. **No hay ninguna `timestamp without time zone`** (consulta a
`information_schema.columns` en `app` y `public`). Las únicas columnas de fecha u hora sin zona son:

| Columna                                            | Tipo   | Qué es                                                                  |
| -------------------------------------------------- | ------ | ----------------------------------------------------------------------- |
| `cash_shifts.business_date`                        | `date` | Fecha de calendario de la apertura del turno, en la zona del establecimiento (§5.3) |
| `inventory_cancellation_classifications.operating_date` | `date` | Día operativo de una cancelación pendiente de clasificar               |
| `inventory_purchase_orders.order_date`             | `date` | Fecha de la orden de compra                                             |
| `inventory_settings.operating_day_cutoff`          | `time` | Hora de inicio del día (05:00)                                          |
| `backup_settings.scheduled_time`                   | `time` | Hora del respaldo programado                                            |

- Go abre cada conexión con `timezone = UTC` (`database/database.go:22`). Un `::date` sobre un `timestamptz` sin
  `AT TIME ZONE` daría la fecha UTC; los reportes siempre convierten con la zona del establecimiento.
- El historial anterior guardaba `DATETIME` sin zona y la importación lo convirtió a `timestamptz` con la zona del lote
  (`0024:38-39`).
- Las horas que vienen dentro de JSON (cotizaciones, eventos, fotografías de cortes) no se revisaron.

---

## 15. Volumen aproximado

Solo conteos, promedios y tamaños. Fuentes:

- **(a)** lo documentado en la etapa 9H: `docs/MIGRACION_ANALISIS.md:25-28` y `docs/ETAPA_9H_AVANCE.md:1840-1890,2425-2445`;
- **(b)** una medición nueva para este documento (03/12/2026), en una copia aislada, con el procedimiento de la Fase 0 de
  la M1:
  1. copia `git archive` de `main` en una carpeta 0700;
  2. `legacy-prepare` sobre el respaldo real con el Docker local;
  3. importación con las mismas funciones del asistente (`legacyimport.Load`, `Analyze` e `Import`) en un clúster de
     PostgreSQL 18 propio y desechable;
  4. resultado: validación correcta y los mismos conteos que la 9H;
  5. después se borraron el clúster, el paquete, la copia y los restos de Docker.

  Los días comerciales usan las 05:00 y la zona del lote. Las horas son las del reloj del sistema anterior.

### 15.1 Cuentas por día (primer restaurante, historial del sistema anterior)

**Periodo y totales:**

- Ventas del 07/10/2019 al 14/11/2026 (respaldo de 11/2026): 226,170 cuentas (225,046 pagadas, 1,119 canceladas y 5
  abiertas) (a, b).
- 2,596 días de calendario, de los que 2,035 tuvieron ventas pagadas. Sin ventas en 07/2020 (a).
- El restaurante prácticamente no abre en domingo: un solo domingo con ventas en el último año.

**Cuentas pagadas por día comercial del cierre** (b):

| Medida                         | Todo el historial                    | Últimos 365 días (14/11/2025 a 14/11/2026) |
| ------------------------------ | ------------------------------------ | ------------------------------------------ |
| Días con ventas                | 2,035                                | 301                                        |
| Cuentas                        | 225,046                              | 34,345                                     |
| **Promedio por día con ventas** | **110.6**                           | **114.1**                                  |
| Mediana                        | 109                                  | 104                                        |
| Percentil 90                   | 159.6                                | 166                                        |
| **Día más alto**               | **271** (viernes 17/03/2023)         | **257** (viernes 03/04/2026)               |

Contadas por día de apertura, e incluyendo las canceladas y las abiertas, las cifras son casi iguales: promedio 110.5,
máximo 272 el mismo día.

**Por año** (cuentas pagadas por día con ventas): 2019, 36.4 (máximo 61); 2020, 55.4 (136); 2021, 121.3 (242);
2022, 118.5 (249); 2023, 129.8 (271); 2024, 122.3 (265); 2025, 115.0 (237); 2026 hasta noviembre, 114.1 (257) (b). Como
referencia, la 9H documentó abril de 2025 con 3,101 cuentas y un promedio mensual de 2,864 en 2025
(`docs/ETAPA_9H_AVANCE.md:1977`).

**Por día de la semana** (últimos 365 días; promedio y máximo) (b):

| Día       | Promedio | Máximo |
| --------- | -------- | ------ |
| Lunes     | 105.2    | 159    |
| Martes    | 90.0     | 120    |
| Miércoles | 88.4     | 185    |
| Jueves    | 106.3    | 220    |
| Viernes   | 132.1    | 257    |
| Sábado    | 159.3    | 225    |
| Domingo   | 1 día con ventas (153) | — |

**Hora pico** (promedio de cuentas por día con ventas en esa hora local, y el máximo en una sola hora) (b):

| Medida                                   | Todo el historial                                        | Últimos 365 días                                         |
| ---------------------------------------- | -------------------------------------------------------- | -------------------------------------------------------- |
| Apertura de cuentas: hora pico           | 13 h, 23.95 por día (12 h: 18.13; 14 h: 22.76)           | 13 h, 25.09 por día (14 h: 24.08)                        |
| Apertura: máximo en una sola hora        | 71                                                       | 65                                                       |
| **Cierre (venta reconocida): hora pico** | **14 h, 22.76 por día** (13 h: 20.45; 15 h: 20.11)       | **14 h, 24.89 por día** (15 h: 21.32; 13 h: 20.20)       |
| Cierre: máximo en una sola hora          | **93**                                                   | **72**                                                   |
| Horario con actividad                    | Aperturas de 9 a 18 h, casi todas de 11 a 17 h            | Igual                                                    |

**Para el envío cada 5 minutos:**

- En la hora pico promedio cierran unas 25 cuentas, unas 2 por intervalo.
- En la peor hora registrada cerraron 93, unas 8 por intervalo.
- Las horas del historial están corridas una hora durante el horario de verano de EE. UU. (§5.4). Los totales por día no
  cambian.

**Proporciones por cuenta** (b):

- 3.19 renglones (partidas);
- 4.96 unidades;
- 1.00 pagos;
- 1.45 complementos por renglón (328,489 ÷ 722,400);
- 3.21 renglones del libro por cuenta pagada.

**Estimación para la operación en AD-EL POS** (derivada de las proporciones, **no medida**): AD-EL POS guarda **una fila por
unidad**. Una cuenta típica sería así:

- ≈ 3 `restaurant_items` y ≈ 3 `restaurant_item_versions`;
- ≈ 5 `restaurant_item_units`;
- ≈ 5 renglones de `sales_recognitions` (más uno por descuento o cargo);
- ≈ 1 `payments` y ≈ 1 `cash_movements`;
- varios `restaurant_events`, `realtime_events` y `audit_events`.

Con 114 cuentas por día, eso da ≈ 570 unidades y ≈ 570 renglones del libro por día; en un día de 271 cuentas, ≈ 1,350.

### 15.2 Tamaño de las `legacy_*`

**Filas y tamaño en disco por tabla** (tabla + índices + TOAST, `pg_total_relation_size`, después de importar y de
`VACUUM ANALYZE`) (b):

| Tabla                       | Filas   | Tamaño total     |
| --------------------------- | ------- | ---------------- |
| `legacy_sales_recognitions` | 722,174 | 343.9 MiB        |
| `legacy_sale_lines`         | 722,400 | 173.1 MiB        |
| `legacy_sales`              | 226,170 | 80.7 MiB         |
| `legacy_payments`           | 225,810 | 63.8 MiB         |
| `legacy_line_complements`   | 328,489 | 60.6 MiB         |
| `legacy_quantity_changes`   | 31,563  | 5.8 MiB          |
| `legacy_cancellations`      | 1,119   | 288 KiB          |
| `legacy_price_history`      | 395     | 184 KiB          |
| `legacy_import_batches`     | 1       | 160 KiB          |
| `legacy_cash_shifts`        | 256     | 144 KiB          |
| `legacy_cash_withdrawals`   | 269     | 128 KiB          |
| `legacy_id_map`             | 163     | 120 KiB          |
| `legacy_discounts`          | 50      | 80 KiB           |
| `legacy_import_runs`        | 0       | 32 KiB           |
| `legacy_cash_expenses`      | 0       | 16 KiB           |
| **Total `legacy_*`**        |         | **728.9 MiB** (764,313,600 bytes) |

`legacy_import_runs` quedó vacía porque la medición llamó a las funciones de importación directamente. Con el asistente
quedan una o dos corridas.

**Base de prueba completa** (b):

| Momento                                          | Tamaño                                  |
| ------------------------------------------------ | --------------------------------------- |
| Migrada y vacía                                  | 18.5 MiB (19,412,671 bytes)             |
| Con el historial importado                       | **747.5 MiB** (783,767,231 bytes)       |
| Después de `VACUUM ANALYZE`                      | 749.1 MiB                               |
| La 9H, en una base nueva                         | 746 MiB (781,842,111 bytes) (a, `docs/ETAPA_9H_AVANCE.md:1864`) |

**Referencias** (a):

- el respaldo automático posterior pesó 47 MB (`pg_dump` custom, comprimido);
- el paquete de migración, 16.6 MiB;
- el respaldo original de SQL Server, 126.2 MiB.

---

## 16. Lo que conviene que la nube sepa

### 16.1 Mecanismos que ya existen: ¿sirven para saber «qué cambió desde el último envío»?

| Mecanismo                                    | Qué es                                                                                                                                                                                                                                                                                                                                       | ¿Sirve?                                                                                                                                                                                                                                                                                                                                                                             | Fuente                                                                  |
| -------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| **`sales_recognitions.sequence`**            | Identity del libro de ventas, de solo inserción. Se escribe solo dentro de `closeIfSettled`, con el lock 7820148305 **exclusivo** que toma toda escritura de cobros y del restaurante                                                                                                                                                         | **Sí, para las ventas.** Como todo escritor tiene el mismo lock exclusivo, la secuencia sigue el orden de confirmación: un cursor «`sequence` > el último enviado» no pierde filas. Cubre ventas, descuentos, cortesías y cargos reconocidos. Una reapertura llega como renglones nuevos (`resettlement`) | `payments/recognition.go:13-16,390`, `payments/handler.go:77,100-105`, `0017:114-127` |
| **`realtime_events`** (el almacén de eventos con su cursor) | Outbox de notificaciones: `sequence` identity, `kind`, `scope`, `aggregate_id`, `payload` (vacío en la práctica: `Append` no lo llena). Cada productor toma el lock 7820148306 hasta su confirmación, así que la secuencia no se adelanta. El canal entrega lo posterior a un cursor, con una ventana de 5,000 eventos; fuera de ella responde `reset`. Nunca se borra | **No basta.** Dice que algo de cierto tipo cambió, pero muchas escrituras publican sin agregado: `restaurant.<ruta>.changed` con `aggregate_id` nulo (`operations/handler.go:104-108`). No lleva datos ni cubre todo lo financiero con su id. Sirve para despertar un envío, no como libro | `events/store.go:41-50,108-154`, `0005:212-223`                         |
| **`restaurant_events`**                      | Diario de las operaciones sobre cuentas: `sequence`, `kind` (`account.opened`, `account.updated`, `account.move`, `account.assign`, `account.merged`, `account.split`, `items.transferred`, `draft.saved`, `order.confirmed`, `item.modified`, `item.cancelled`, `account.cancelled`, `account.discarded`, `account.released`), `payload` con el antes y el después, autor, terminal y `operation_id`. `integration_state` siempre vale `'pending_integration'` (CHECK): no es un cursor de consumo | **Parcial.** Solo lo escribe el módulo de operaciones (`operations/queries.go:66-75`). **Los cobros, devoluciones, ajustes, cierres y reaperturas no pasan por aquí**: van a `audit_events` y `realtime_events` | `0004:146-162`, `operations/*.go`                                       |
| **`restaurant_operations`** (`operation_id`) | La idempotencia: la clave UUID del cliente, actor, terminal, ruta, huella SHA-256 del contenido y **la respuesta completa** en JSON. Se conserva para siempre                                                                                                                                                                                | **No.** Guarda respuestas de la API, no el estado de las filas. Sirve para que el **propio envío a la nube** sea idempotente si se adopta el mismo patrón (clave que genera el emisor y conserva al reintentar)                                                                                                                                                                       | `idempotency/idempotency.go:1-10`, `0023:203-207`                        |
| **Revisiones por fila** (`revision`, `updated_at`) | Revisión optimista en cuentas, catálogo, configuración, turnos, etc.                                                                                                                                                                                                                                                                  | **No.** No hay marca en `restaurant_item_units`; un pago no cambia la revisión de la cuenta; algunas escrituras cambian `updated_at` sin `revision` (§3.1). Y `updated_at = now()` tiene el problema de orden de abajo                                                                                                                                                             | §3.1                                                                    |
| **`catalog_change_log` + `catalog_epoch`**   | Bitácora del catálogo: una fila por registro con el número de versión de la transacción que lo cambió (secuencia `catalog_version_seq`) y si se borró. La escriben disparadores en todas las tablas del catálogo, bajo el lock 7820148304. La **época** detecta una restauración                                                                  | **Sí, para el catálogo** («los cambios desde la versión X», bajas incluidas). Es el **precedente a copiar**                                                                                                                                                                                                                                                                         | `0023:46-85`, `catalog/sync.go:48-64`                                   |

**El problema de orden de `created_at`.** Casi todas las fechas son `DEFAULT now()`, que es la hora de **inicio** de la
transacción, y el lock 7820148305 se pide después de iniciarla (`payments/handler.go:100-105`;
`payments/recognition.go:378`: `recognized_at` es `now()`, «la misma de closed_at»). Ejemplo:

1. Una transacción que empezó a las 10:00:00.000 espera el lock.
2. Otra que empezó a las 10:00:00.010 lo obtiene primero y confirma.
3. La primera confirma después con una hora **anterior**.

Un cursor «`created_at` > el último enviado» sobre `payments`, `payment_refunds`, `cash_movements`, `cash_operations` o
`account_adjustments` **puede perder filas**. Por eso, para el libro de ventas el cursor debe ser `sequence`, no
`recognized_at`.

**Conclusión:**

- Para las **ventas reconocidas** basta un cursor sobre `sales_recognitions.sequence`, más una época para detectar
  restauraciones.
- Para lo demás que pide la nube **haría falta una tabla de salida nueva**: cobros, devoluciones, caja y turnos, cuentas en
  curso, cancelaciones e inventario. Debería escribirse en la misma transacción de cada operación, con una secuencia
  asignada bajo el lock que ya ordena esas escrituras (7820148305), como el libro.
- Si no hay tabla nueva, la alternativa es reenviar por ventanas con traslape y deduplicar por la llave UUID de cada fila,
  porque esas tablas son de solo inserción y su id nunca cambia.
- Lo que sí se modifica en su lugar (`restaurant_item_units`, `restaurant_accounts`, `cash_shifts`, `table_unions`, el
  catálogo) necesita la tabla de salida, la bitácora del catálogo o una relectura completa.
- **La restauración de un respaldo** vuelve atrás todas las secuencias (§2.2). La nube necesita una época como la del
  catálogo para reiniciar el envío.

### 16.2 Lo que no tiene sentido enviar

| Grupo                          | Tablas                                                                                                                                                                                                                                       |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Técnicas                       | `public.schema_migrations`, `backup_runs`, `backup_settings`, `user_preferences`, `legacy_import_runs`, `catalog_epoch` (salvo como época), `restaurant_operations` (respuestas guardadas), `realtime_events`                                  |
| Cola de impresión y cocina     | `kitchen_tickets`, `kitchen_print_jobs`, `kitchen_print_attempts`, `kitchen_event_receipts`, `kitchen_kds_receipts`, `kitchen_display_dismissals`, `kitchen_pending_changes`, `kitchen_history`, `kitchen_tasks`, `kitchen_releases`, `ready_notices`, `device_local_printers`, `kitchen_printers`, `register_receipt_printers`, `cash_drawer_events`, `cash_drawer_settings`, `payment_documents`, `cash_documents` |
| Emparejamiento y terminales    | `device_pairing_requests`, `enrollments`, `offline_order_credentials`, `devices.secret_hash`                                                                                                                                                 |
| Licencia                       | `license_revisions`, `license_seats`, `license_trusted_time` (y nada de `identity/`)                                                                                                                                                           |
| Sesiones y acceso              | `sessions`, `login_attempts`, `pin_attempts`, `users.password_hash`, `users.pin_hash`, `role_permissions`, `user_permissions`, `permissions`                                                                                                  |
| Auditoría interna              | `audit_events` (el antes y el después en JSON, con datos de clientes y de configuración)                                                                                                                                                      |
| Diseño de documentos           | `document_templates`, `document_template_versions`, `document_logos`, `document_logo_rasters`, `document_identity`, `catalog_images`                                                                                                           |
| Datos de clientes              | Las columnas de §10.2, si la nube no debe guardarlos                                                                                                                                                                                          |

### 16.3 Detalles que hacen fácil equivocarse

- **Cuenta combinada:**
  - la cuenta origen queda `merged` con `merged_into_id`, sin unidades activas, porque se movieron a la destino;
  - nunca se reconoce: la venta completa queda en la cuenta destino;
  - solo se combina una cuenta sin pagos ni ajustes, así que ningún pago queda en la origen (`operations/merges.go:52-71`);
  - las combinaciones pueden encadenarse (`0030:58-61`).
- **Unidades que cambian de cuenta:** dividir (`account.split`) o transferir partidas (`items.transferred`) cambia
  `restaurant_item_units.account_id` y crea o usa otra cuenta, con otro folio. El dinero sigue a la unidad, no a la
  partida. **No sumen unidades por `restaurant_items.original_order_id` ni por la cuenta del pedido original**
  (`operations/transfers.go:98-175`).
- **Partida cuyo precio cambió después:**
  - un cambio de precio en el catálogo **no** toca lo confirmado: el importe queda en la unidad y en `quote_line`;
  - editar una partida crea otra versión y **reescribe en su lugar** `version_id`, `subtotal`, `discount` y `total` de sus
    unidades: recotiza con el precio vigente o, si se conservan los precios, deja los de antes
    (`operations/amendment_persistence.go:3-12,41-58`);
  - en la venta vale el importe de la unidad al cerrar. Si la cuenta ya se había cerrado y se reabrió, el cambio entra
    como diferencia en el día del nuevo cierre.
- **Venta de una unión:**
  - en `sales_recognitions`, `table_id` es la mesa de la cuenta (una miembro) y la unión está en `table_union_id`,
    `table_union_name` y `table_union_tables`;
  - por mesa, agrupen con `coalesce(table_union_id, table_id)` para no contar la venta una vez por mesa (§12.5);
  - la unión se deshace sola cuando ya no tiene cuentas abiertas y su fila nunca se borra (`0031:46-51`);
  - el nombre de la cuenta cambia cuando la unión cambia (`tableunions/settle.go:147`).
- **Pedido para llevar cobrado y sin entregar:**
  - sigue `open` y **no es venta** hasta que se entrega (`collect.go:645`);
  - su **cobro** ya cuenta el día del pago y su **venta**, el día de la entrega; si cruza la hora de inicio del día, los
    dos reportes no cuadran ese día;
  - aparece en «En curso» como «Pagada sin entregar» (`reports/sales_progress.go:17`).
- **El historial anterior tiene otro modelo:**
  - importes `numeric(19,4)`, cantidades fraccionarias, sin unidades ni versiones;
  - folios repetidos; usen `legacy_id`, no el folio (§2.4);
  - pagos en cero o negativos, y pagos de ventas canceladas o abiertas, guardados tal cual;
  - sin propinas, devoluciones, turnos de AD-EL POS ni dólares;
  - «Diferencia del sistema anterior» como renglón propio;
  - la venta se fecha con el pago que completó lo debido, no con el cierre;
  - el IVA es casi todo 0 % (`docs/MIGRACION_ANALISIS.md:32-35`).
- **Devolución ≠ venta negativa:** la devolución resta en los cobros, en su día. La venta solo baja si la cuenta reabierta
  se vuelve a cerrar con menos (§3.2, §4.3).
- **Una cancelación no es una devolución:** no mueve dinero. `voided` incluye cuentas descartadas o liberadas vacías, que
  no son cancelaciones (§4.2).
- **El responsable es el del cierre,** no quien capturó (§1.6).
- **Turno ≠ día comercial:** `business_date` es la fecha de calendario de la apertura, sin la hora de inicio, y un turno
  puede durar varios días (§5.3, §9.5). Los cobros de un turno en arqueo se excluyen de los reportes hasta el cierre.
- **El efectivo tiene dos monedas** que nunca se suman sin el tipo de cambio del turno. Solo el efectivo tiene esperado y
  diferencia (§9.2).
- **Descuento general de cuenta:** en el libro se reparte entre tasas de IVA (`0017:236-280`). Para sumar el importe del
  descuento, sumen `discount + courtesy`; no cuenten renglones.
- **Precisión del IVA:** sumen `base` y `tax` del libro. No recalculen el IVA sobre totales agregados (§6.2).
- **Restaurar un respaldo** reusa folios y secuencias con otro contenido (§2.2).
- **Hora de inicio y zona horaria:** se aplican las vigentes al consultar, no las del momento de la venta (§5.4).

---

## Lo que no se pudo comprobar

1. **`REQUISITOS_ADEL_POS_CLOUD_v3.md`** no estaba en `docs/`. El documento responde a la lista de la tarea, no a ese
   archivo.
2. **Traslape entre el historial y AD-EL POS por fechas:** ninguna regla compara fechas. La separación se deduce de la regla
   de instalación limpia (`legacyimport/clean.go`): no se puede importar con operación propia (§2.4).
3. **Cancelar una cuenta reabierta:** que la venta del primer cierre se quede en el libro se deduce del código (el único
   escritor del libro es `closeIfSettled`). No se probó (§3.2).
4. **La zona horaria de la instalación real:** no se leyó, por la regla de no tocar la instalación real. La medición de
   volumen usó `America/Mexico_City` (la de las pruebas del importador). Los conteos por día y por hora son los del reloj
   del sistema anterior y no dependen de esa elección. Sigue abierta la pregunta de la 9H sobre la zona del restaurante
   (§5.4).
5. **El volumen de la operación en AD-EL POS:** no se leyeron datos reales de AD-EL POS. Las filas por cuenta y por día de
   §15.1 son una estimación con las proporciones del historial. Tampoco se midió el tamaño de una base con operación
   propia.
6. **Que ningún proceso cierre turnos:** se buscó en `payments`, `reports` y `administration` y no apareció ninguno. Es una
   búsqueda negativa (§9.5).
7. **El significado exacto de `schedule_kind = 'delivery'`:** no se revisó la interfaz. Por el nombre es «programado para
   entregar», no un envío a domicilio: no existe dirección (§10.1).
8. **Las horas dentro de JSON** (`quote`, `payload`, `snapshot`): no se revisaron sus formatos (§14).
9. **Windows:** la carpeta de datos (`%LOCALAPPDATA%\AD-EL POS`) sale del código, no de una instalación de Windows (§13.1).
10. **La etapa L2** (contrato de licencias v1.1.1) está en otra rama, sin fusionar. Nada de ella está en este documento.

---

## Anexo A · DDL completas

Salida de `pg_dump --schema-only --no-owner --no-privileges --no-comments -t app.<tabla>…` de la base temporal migrada al
esquema 31 de `main` (PostgreSQL 18.6). Se quitaron solo las líneas de sesión (`SET`, `SELECT pg_catalog.set_config` y los
comentarios `--`). Cada grupo trae las tablas, las secuencias identity, las llaves primarias, únicas y foráneas, los índices
y los disparadores de esas tablas. Al final (A.12) van las funciones de los disparadores de solo inserción, de protección del
historial y de la bitácora del catálogo, que `pg_dump -t` no incluye.

### A.1 Cuentas, partidas, unidades y versiones

```sql
CREATE TABLE app.restaurant_accounts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    folio bigint NOT NULL,
    mode text NOT NULL,
    name text NOT NULL,
    table_id uuid,
    price_list_id uuid NOT NULL,
    customer_name text DEFAULT ''::text NOT NULL,
    phone text DEFAULT ''::text NOT NULL,
    origin text DEFAULT 'Mostrador'::text NOT NULL,
    notes text DEFAULT ''::text NOT NULL,
    scheduled_at timestamp with time zone,
    schedule_kind text,
    state text DEFAULT 'open'::text NOT NULL,
    merged_into_id uuid,
    opened_by uuid NOT NULL,
    assigned_user_id uuid NOT NULL,
    device_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    closed_at timestamp with time zone,
    CONSTRAINT restaurant_accounts_check CHECK (((mode <> 'takeaway'::text) OR (table_id IS NULL))),
    CONSTRAINT restaurant_accounts_check1 CHECK (((scheduled_at IS NULL) = (schedule_kind IS NULL))),
    CONSTRAINT restaurant_accounts_check2 CHECK (((state <> 'merged'::text) OR (merged_into_id IS NOT NULL))),
    CONSTRAINT restaurant_accounts_check3 CHECK (((merged_into_id IS NULL) OR (merged_into_id <> id))),
    CONSTRAINT restaurant_accounts_closed_check CHECK (((state = 'closed'::text) = (closed_at IS NOT NULL))),
    CONSTRAINT restaurant_accounts_mode_check CHECK ((mode = ANY (ARRAY['dine_in'::text, 'takeaway'::text]))),
    CONSTRAINT restaurant_accounts_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT restaurant_accounts_revision_check CHECK ((revision > 0)),
    CONSTRAINT restaurant_accounts_schedule_kind_check CHECK ((schedule_kind = ANY (ARRAY['preparation'::text, 'delivery'::text]))),
    CONSTRAINT restaurant_accounts_state_check CHECK ((state = ANY (ARRAY['open'::text, 'merged'::text, 'voided'::text, 'closed'::text])))
);

ALTER TABLE app.restaurant_accounts ALTER COLUMN folio ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME app.restaurant_accounts_folio_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE app.restaurant_draft_items (
    id uuid NOT NULL,
    account_id uuid NOT NULL,
    product_id uuid NOT NULL,
    variant_id uuid,
    quantity integer NOT NULL,
    customization jsonb NOT NULL,
    "position" integer NOT NULL,
    author_id uuid NOT NULL,
    device_id uuid NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT restaurant_draft_items_quantity_check CHECK (((quantity >= 1) AND (quantity <= 1000)))
);

CREATE TABLE app.restaurant_item_units (
    id uuid NOT NULL,
    item_id uuid NOT NULL,
    version_id uuid NOT NULL,
    ordinal integer NOT NULL,
    account_id uuid NOT NULL,
    state text DEFAULT 'active'::text NOT NULL,
    subtotal numeric(18,2) NOT NULL,
    discount numeric(18,2) NOT NULL,
    total numeric(18,2) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cancelled_at timestamp with time zone,
    CONSTRAINT restaurant_item_units_check CHECK (((discount >= (0)::numeric) AND (discount <= subtotal))),
    CONSTRAINT restaurant_item_units_check1 CHECK ((total = (subtotal - discount))),
    CONSTRAINT restaurant_item_units_check2 CHECK (((state = 'cancelled'::text) = (cancelled_at IS NOT NULL))),
    CONSTRAINT restaurant_item_units_ordinal_check CHECK ((ordinal > 0)),
    CONSTRAINT restaurant_item_units_state_check CHECK ((state = ANY (ARRAY['active'::text, 'cancelled'::text]))),
    CONSTRAINT restaurant_item_units_subtotal_check CHECK ((subtotal >= (0)::numeric))
);

CREATE TABLE app.restaurant_item_versions (
    id uuid NOT NULL,
    item_id uuid NOT NULL,
    order_id uuid NOT NULL,
    version integer NOT NULL,
    request jsonb NOT NULL,
    quote_line jsonb NOT NULL,
    author_id uuid NOT NULL,
    device_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    tax_rate integer NOT NULL,
    CONSTRAINT restaurant_item_versions_tax_rate_check CHECK ((tax_rate = ANY (ARRAY[0, 8, 16]))),
    CONSTRAINT restaurant_item_versions_version_check CHECK ((version > 0))
);

CREATE TABLE app.restaurant_items (
    id uuid NOT NULL,
    original_order_id uuid NOT NULL,
    product_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    draft_item_id uuid
);

CREATE TABLE app.restaurant_orders (
    id uuid NOT NULL,
    original_account_id uuid NOT NULL,
    operation_id uuid NOT NULL,
    kind text NOT NULL,
    author_id uuid NOT NULL,
    device_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    price_list_id uuid NOT NULL,
    pricing_snapshot jsonb NOT NULL,
    quote jsonb NOT NULL,
    CONSTRAINT restaurant_orders_kind_check CHECK ((kind = ANY (ARRAY['confirmation'::text, 'amendment'::text])))
);

CREATE TABLE app.takeaway_deliveries (
    account_id uuid NOT NULL,
    actor_id uuid NOT NULL,
    device_id uuid NOT NULL,
    operation_id uuid NOT NULL,
    delivered_at timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY app.restaurant_accounts
    ADD CONSTRAINT restaurant_accounts_folio_key UNIQUE (folio);

ALTER TABLE ONLY app.restaurant_accounts
    ADD CONSTRAINT restaurant_accounts_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.restaurant_draft_items
    ADD CONSTRAINT restaurant_draft_items_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.restaurant_item_units
    ADD CONSTRAINT restaurant_item_units_item_id_ordinal_key UNIQUE (item_id, ordinal);

ALTER TABLE ONLY app.restaurant_item_units
    ADD CONSTRAINT restaurant_item_units_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.restaurant_item_versions
    ADD CONSTRAINT restaurant_item_versions_id_item_id_key UNIQUE (id, item_id);

ALTER TABLE ONLY app.restaurant_item_versions
    ADD CONSTRAINT restaurant_item_versions_item_id_version_key UNIQUE (item_id, version);

ALTER TABLE ONLY app.restaurant_item_versions
    ADD CONSTRAINT restaurant_item_versions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.restaurant_items
    ADD CONSTRAINT restaurant_items_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.restaurant_orders
    ADD CONSTRAINT restaurant_orders_operation_id_key UNIQUE (operation_id);

ALTER TABLE ONLY app.restaurant_orders
    ADD CONSTRAINT restaurant_orders_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.takeaway_deliveries
    ADD CONSTRAINT takeaway_deliveries_operation_id_key UNIQUE (operation_id);

ALTER TABLE ONLY app.takeaway_deliveries
    ADD CONSTRAINT takeaway_deliveries_pkey PRIMARY KEY (account_id);

CREATE INDEX restaurant_accounts_board_idx ON app.restaurant_accounts USING btree (mode, created_at, id) WHERE (state = 'open'::text);

CREATE INDEX restaurant_accounts_table_idx ON app.restaurant_accounts USING btree (table_id) WHERE (state = 'open'::text);

CREATE INDEX restaurant_drafts_account_idx ON app.restaurant_draft_items USING btree (account_id);

CREATE INDEX restaurant_item_units_cancelled_idx ON app.restaurant_item_units USING btree (cancelled_at) WHERE (state = 'cancelled'::text);

CREATE INDEX restaurant_items_draft_item_idx ON app.restaurant_items USING btree (draft_item_id) WHERE (draft_item_id IS NOT NULL);

CREATE INDEX restaurant_units_account_idx ON app.restaurant_item_units USING btree (account_id, state, version_id);

ALTER TABLE ONLY app.restaurant_accounts
    ADD CONSTRAINT restaurant_accounts_assigned_user_id_fkey FOREIGN KEY (assigned_user_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.restaurant_accounts
    ADD CONSTRAINT restaurant_accounts_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.restaurant_accounts
    ADD CONSTRAINT restaurant_accounts_merged_into_id_fkey FOREIGN KEY (merged_into_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.restaurant_accounts
    ADD CONSTRAINT restaurant_accounts_opened_by_fkey FOREIGN KEY (opened_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.restaurant_accounts
    ADD CONSTRAINT restaurant_accounts_price_list_id_fkey FOREIGN KEY (price_list_id) REFERENCES app.catalog_price_lists(id);

ALTER TABLE ONLY app.restaurant_accounts
    ADD CONSTRAINT restaurant_accounts_table_id_fkey FOREIGN KEY (table_id) REFERENCES app.restaurant_tables(id);

ALTER TABLE ONLY app.restaurant_draft_items
    ADD CONSTRAINT restaurant_draft_items_account_id_fkey FOREIGN KEY (account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.restaurant_draft_items
    ADD CONSTRAINT restaurant_draft_items_author_id_fkey FOREIGN KEY (author_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.restaurant_draft_items
    ADD CONSTRAINT restaurant_draft_items_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.restaurant_draft_items
    ADD CONSTRAINT restaurant_draft_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES app.catalog_products(id);

ALTER TABLE ONLY app.restaurant_draft_items
    ADD CONSTRAINT restaurant_draft_items_variant_id_product_id_fkey FOREIGN KEY (variant_id, product_id) REFERENCES app.catalog_variants(id, product_id);

ALTER TABLE ONLY app.restaurant_item_units
    ADD CONSTRAINT restaurant_item_units_account_id_fkey FOREIGN KEY (account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.restaurant_item_units
    ADD CONSTRAINT restaurant_item_units_item_id_fkey FOREIGN KEY (item_id) REFERENCES app.restaurant_items(id);

ALTER TABLE ONLY app.restaurant_item_units
    ADD CONSTRAINT restaurant_item_units_version_id_item_id_fkey FOREIGN KEY (version_id, item_id) REFERENCES app.restaurant_item_versions(id, item_id);

ALTER TABLE ONLY app.restaurant_item_versions
    ADD CONSTRAINT restaurant_item_versions_author_id_fkey FOREIGN KEY (author_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.restaurant_item_versions
    ADD CONSTRAINT restaurant_item_versions_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.restaurant_item_versions
    ADD CONSTRAINT restaurant_item_versions_item_id_fkey FOREIGN KEY (item_id) REFERENCES app.restaurant_items(id);

ALTER TABLE ONLY app.restaurant_item_versions
    ADD CONSTRAINT restaurant_item_versions_order_id_fkey FOREIGN KEY (order_id) REFERENCES app.restaurant_orders(id);

ALTER TABLE ONLY app.restaurant_items
    ADD CONSTRAINT restaurant_items_original_order_id_fkey FOREIGN KEY (original_order_id) REFERENCES app.restaurant_orders(id);

ALTER TABLE ONLY app.restaurant_items
    ADD CONSTRAINT restaurant_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES app.catalog_products(id);

ALTER TABLE ONLY app.restaurant_orders
    ADD CONSTRAINT restaurant_orders_author_id_fkey FOREIGN KEY (author_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.restaurant_orders
    ADD CONSTRAINT restaurant_orders_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.restaurant_orders
    ADD CONSTRAINT restaurant_orders_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.restaurant_orders
    ADD CONSTRAINT restaurant_orders_original_account_id_fkey FOREIGN KEY (original_account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.restaurant_orders
    ADD CONSTRAINT restaurant_orders_price_list_id_fkey FOREIGN KEY (price_list_id) REFERENCES app.catalog_price_lists(id);

ALTER TABLE ONLY app.takeaway_deliveries
    ADD CONSTRAINT takeaway_deliveries_account_id_fkey FOREIGN KEY (account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.takeaway_deliveries
    ADD CONSTRAINT takeaway_deliveries_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.takeaway_deliveries
    ADD CONSTRAINT takeaway_deliveries_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.takeaway_deliveries
    ADD CONSTRAINT takeaway_deliveries_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;
```

### A.2 Cobros, formas de pago, cancelaciones y descuentos

```sql
CREATE TABLE app.account_adjustment_allocations (
    adjustment_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    amount numeric(18,2) NOT NULL,
    CONSTRAINT account_adjustment_allocations_amount_check CHECK ((amount > (0)::numeric))
);

CREATE TABLE app.account_adjustment_voids (
    adjustment_id uuid NOT NULL,
    reason text NOT NULL,
    actor_id uuid NOT NULL,
    device_id uuid NOT NULL,
    authorized_by uuid,
    operation_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT account_adjustment_voids_reason_check CHECK (((length(reason) >= 5) AND (length(reason) <= 500)))
);

CREATE TABLE app.account_adjustments (
    id uuid NOT NULL,
    account_id uuid NOT NULL,
    kind text NOT NULL,
    scope text NOT NULL,
    method text NOT NULL,
    value numeric(18,2) NOT NULL,
    amount numeric(18,2) NOT NULL,
    courtesy boolean DEFAULT false NOT NULL,
    tax_rate integer,
    concept text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    actor_id uuid NOT NULL,
    device_id uuid NOT NULL,
    authorized_by uuid,
    operation_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    reason_id uuid,
    reason_name text,
    CONSTRAINT account_adjustments_amount_check CHECK ((amount > (0)::numeric)),
    CONSTRAINT account_adjustments_check CHECK (((method <> 'percent'::text) OR (value <= (100)::numeric))),
    CONSTRAINT account_adjustments_check1 CHECK (((NOT courtesy) OR ((kind = 'discount'::text) AND (method = 'percent'::text) AND (value = (100)::numeric)))),
    CONSTRAINT account_adjustments_check2 CHECK (((kind = 'discount'::text) OR ((scope = 'account'::text) AND (method = 'amount'::text) AND (tax_rate IS NOT NULL)))),
    CONSTRAINT account_adjustments_check3 CHECK (((kind = 'charge'::text) OR (tax_rate IS NULL))),
    CONSTRAINT account_adjustments_concept_check CHECK (((length(concept) >= 1) AND (length(concept) <= 120))),
    CONSTRAINT account_adjustments_kind_check CHECK ((kind = ANY (ARRAY['discount'::text, 'charge'::text]))),
    CONSTRAINT account_adjustments_method_check CHECK ((method = ANY (ARRAY['percent'::text, 'amount'::text]))),
    CONSTRAINT account_adjustments_reason_check CHECK ((length(reason) <= 500)),
    CONSTRAINT account_adjustments_reason_kind_check CHECK (((reason_id IS NULL) OR (kind = 'discount'::text))),
    CONSTRAINT account_adjustments_reason_name_check CHECK ((((reason_id IS NULL) AND (reason_name IS NULL)) OR ((reason_id IS NOT NULL) AND (reason_name IS NOT NULL) AND ((length(reason_name) >= 1) AND (length(reason_name) <= 60))))),
    CONSTRAINT account_adjustments_scope_check CHECK ((scope = ANY (ARRAY['account'::text, 'items'::text]))),
    CONSTRAINT account_adjustments_tax_rate_check CHECK ((tax_rate = ANY (ARRAY[0, 8, 16]))),
    CONSTRAINT account_adjustments_value_check CHECK ((value > (0)::numeric))
);

CREATE TABLE app.account_cancel_reasons (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    requires_description boolean DEFAULT false NOT NULL,
    prepared_is_waste boolean DEFAULT false NOT NULL,
    active boolean DEFAULT true NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT account_cancel_reasons_name_check CHECK ((((length(name) >= 1) AND (length(name) <= 60)) AND (name = btrim(name)))),
    CONSTRAINT account_cancel_reasons_revision_check CHECK ((revision > 0)),
    CONSTRAINT account_cancel_reasons_sort_order_check CHECK ((sort_order >= 0))
);

CREATE TABLE app.account_cancellations (
    account_id uuid NOT NULL,
    operation_id uuid NOT NULL,
    reason_id uuid NOT NULL,
    reason_name text NOT NULL,
    description text,
    prepared_is_waste boolean NOT NULL,
    cancelled_by uuid NOT NULL,
    authorized_by uuid,
    device_id uuid NOT NULL,
    cancelled_units integer NOT NULL,
    cancelled_amount numeric(18,2) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    table_union_id uuid,
    table_union_name text,
    CONSTRAINT account_cancellations_amount_check CHECK ((cancelled_amount >= (0)::numeric)),
    CONSTRAINT account_cancellations_authorizer_check CHECK (((authorized_by IS NULL) OR ((authorized_by IS NOT NULL) AND (authorized_by <> cancelled_by)))),
    CONSTRAINT account_cancellations_description_check CHECK (((description IS NULL) OR ((description IS NOT NULL) AND ((length(description) >= 1) AND (length(description) <= 500)) AND (description = btrim(description))))),
    CONSTRAINT account_cancellations_reason_name_check CHECK (((length(reason_name) >= 1) AND (length(reason_name) <= 60))),
    CONSTRAINT account_cancellations_units_check CHECK ((cancelled_units >= 0))
);

CREATE TABLE app.discount_reasons (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    requires_description boolean DEFAULT false NOT NULL,
    active boolean DEFAULT true NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT discount_reasons_name_check CHECK ((((length(name) >= 1) AND (length(name) <= 60)) AND (name = btrim(name)))),
    CONSTRAINT discount_reasons_revision_check CHECK ((revision > 0)),
    CONSTRAINT discount_reasons_sort_order_check CHECK ((sort_order >= 0))
);

CREATE TABLE app.payment_allocations (
    payment_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    amount numeric(18,2) NOT NULL,
    CONSTRAINT payment_allocations_amount_check CHECK ((amount > (0)::numeric))
);

CREATE TABLE app.payment_authorizations (
    id uuid NOT NULL,
    operation_id uuid NOT NULL,
    scope text NOT NULL,
    account_id uuid NOT NULL,
    amount numeric(18,2) NOT NULL,
    requested_by uuid NOT NULL,
    authorized_by uuid NOT NULL,
    device_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT payment_authorizations_amount_check CHECK ((amount >= (0)::numeric)),
    CONSTRAINT payment_authorizations_check CHECK ((requested_by <> authorized_by)),
    CONSTRAINT payment_authorizations_scope_check CHECK ((scope = ANY (ARRAY['discount'::text, 'courtesy'::text, 'refund'::text, 'correction'::text, 'adjustment_void'::text])))
);

CREATE TABLE app.payment_methods (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    code text,
    name text NOT NULL,
    icon text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    is_cash boolean DEFAULT false NOT NULL,
    reference_mode text DEFAULT 'none'::text NOT NULL,
    allows_tip boolean DEFAULT true NOT NULL,
    allows_refund boolean DEFAULT true NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT payment_methods_check CHECK (((NOT is_cash) OR (reference_mode = 'none'::text))),
    CONSTRAINT payment_methods_icon_check CHECK ((icon = ANY (ARRAY['cash'::text, 'card'::text, 'transfer'::text, 'platform'::text, 'voucher'::text, 'other'::text]))),
    CONSTRAINT payment_methods_name_check CHECK (((length(name) >= 1) AND (length(name) <= 60))),
    CONSTRAINT payment_methods_reference_mode_check CHECK ((reference_mode = ANY (ARRAY['none'::text, 'optional'::text, 'required'::text]))),
    CONSTRAINT payment_methods_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.payment_refund_allocations (
    refund_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    amount numeric(18,2) NOT NULL,
    CONSTRAINT payment_refund_allocations_amount_check CHECK ((amount > (0)::numeric))
);

CREATE TABLE app.payment_refunds (
    id uuid NOT NULL,
    payment_id uuid NOT NULL,
    account_id uuid NOT NULL,
    kind text NOT NULL,
    shift_id uuid NOT NULL,
    register_id uuid NOT NULL,
    method_id uuid NOT NULL,
    method_name text NOT NULL,
    is_cash boolean NOT NULL,
    amount numeric(18,2) NOT NULL,
    tip numeric(18,2) DEFAULT 0 NOT NULL,
    reason text NOT NULL,
    reference text DEFAULT ''::text NOT NULL,
    tax_breakdown jsonb DEFAULT '[]'::jsonb NOT NULL,
    actor_id uuid NOT NULL,
    device_id uuid NOT NULL,
    authorized_by uuid,
    operation_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT payment_refunds_amount_check CHECK ((amount >= (0)::numeric)),
    CONSTRAINT payment_refunds_check CHECK (((amount + tip) > (0)::numeric)),
    CONSTRAINT payment_refunds_kind_check CHECK ((kind = ANY (ARRAY['refund'::text, 'correction'::text]))),
    CONSTRAINT payment_refunds_reason_check CHECK (((length(reason) >= 5) AND (length(reason) <= 500))),
    CONSTRAINT payment_refunds_reference_check CHECK ((length(reference) <= 120)),
    CONSTRAINT payment_refunds_tip_check CHECK ((tip >= (0)::numeric))
);

CREATE TABLE app.payment_settings (
    singleton boolean DEFAULT true NOT NULL,
    tax_rate integer DEFAULT 16 NOT NULL,
    shared_shifts boolean DEFAULT false NOT NULL,
    print_receipt_default boolean DEFAULT true NOT NULL,
    receipt_printer_id uuid,
    refund_authorization_threshold numeric(18,2),
    revision integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    usd_rate_min numeric(8,2) DEFAULT 10 NOT NULL,
    usd_rate_max numeric(8,2) DEFAULT 40 NOT NULL,
    usd_rate_alert_percent numeric(5,2) DEFAULT 10 NOT NULL,
    cash_limit_mxn numeric(18,2),
    cash_limit_usd numeric(18,2),
    precheck_name text DEFAULT 'precheck'::text NOT NULL,
    CONSTRAINT payment_settings_cash_limit_check CHECK ((((cash_limit_mxn IS NULL) OR (cash_limit_mxn > (0)::numeric)) AND ((cash_limit_usd IS NULL) OR (cash_limit_usd > (0)::numeric)))),
    CONSTRAINT payment_settings_precheck_name_check CHECK ((precheck_name = ANY (ARRAY['precheck'::text, 'sales_ticket'::text, 'bill'::text]))),
    CONSTRAINT payment_settings_refund_authorization_threshold_check CHECK (((refund_authorization_threshold IS NULL) OR (refund_authorization_threshold >= (0)::numeric))),
    CONSTRAINT payment_settings_revision_check CHECK ((revision > 0)),
    CONSTRAINT payment_settings_singleton_check CHECK (singleton),
    CONSTRAINT payment_settings_tax_rate_check CHECK ((tax_rate = ANY (ARRAY[0, 8, 16]))),
    CONSTRAINT payment_settings_usd_rate_alert_check CHECK (((usd_rate_alert_percent >= (0)::numeric) AND (usd_rate_alert_percent <= (100)::numeric))),
    CONSTRAINT payment_settings_usd_rate_range_check CHECK (((usd_rate_min > (0)::numeric) AND (usd_rate_max > usd_rate_min)))
);

CREATE TABLE app.payments (
    id uuid NOT NULL,
    account_id uuid NOT NULL,
    shift_id uuid NOT NULL,
    register_id uuid NOT NULL,
    method_id uuid NOT NULL,
    method_name text NOT NULL,
    is_cash boolean NOT NULL,
    kind text NOT NULL,
    amount numeric(18,2) NOT NULL,
    tip numeric(18,2) DEFAULT 0 NOT NULL,
    received numeric(18,2),
    change_given numeric(18,2) DEFAULT 0 NOT NULL,
    reference text DEFAULT ''::text NOT NULL,
    corrects_payment_id uuid,
    actor_id uuid NOT NULL,
    device_id uuid NOT NULL,
    operation_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    received_mxn numeric(18,2),
    received_usd numeric(18,2),
    usd_rate numeric(8,2),
    change_currency text,
    change_usd numeric(18,2),
    CONSTRAINT payments_amount_check CHECK ((amount > (0)::numeric)),
    CONSTRAINT payments_change_currency_check CHECK (((change_currency IS NULL) OR (change_currency = ANY (ARRAY['MXN'::text, 'USD'::text])))),
    CONSTRAINT payments_change_given_check CHECK ((change_given >= (0)::numeric)),
    CONSTRAINT payments_check CHECK ((is_cash OR ((received IS NULL) AND (change_given = (0)::numeric)))),
    CONSTRAINT payments_check1 CHECK (((received IS NULL) OR (change_given = ((received - amount) - tip)))),
    CONSTRAINT payments_check2 CHECK (((corrects_payment_id IS NULL) OR (corrects_payment_id <> id))),
    CONSTRAINT payments_kind_check CHECK ((kind = ANY (ARRAY['general'::text, 'selection'::text]))),
    CONSTRAINT payments_reference_check CHECK ((length(reference) <= 120)),
    CONSTRAINT payments_tip_check CHECK ((tip >= (0)::numeric)),
    CONSTRAINT payments_usd_fields_check CHECK ((((received_mxn IS NULL) AND (received_usd IS NULL) AND (usd_rate IS NULL) AND (change_currency IS NULL) AND (change_usd IS NULL)) OR (is_cash AND (received IS NOT NULL) AND (received_mxn IS NOT NULL) AND (received_usd IS NOT NULL) AND (usd_rate IS NOT NULL) AND (received_mxn >= (0)::numeric) AND (received_usd >= (0)::numeric) AND (usd_rate > (0)::numeric) AND (change_currency IS NOT NULL) AND ((received_usd > (0)::numeric) OR (change_currency = 'USD'::text)) AND (received = (received_mxn + round((received_usd * usd_rate), 2))) AND (((change_currency = 'MXN'::text) AND (change_usd IS NULL)) OR ((change_currency = 'USD'::text) AND (change_usd IS NOT NULL) AND (change_usd = round((change_given / usd_rate), 2)))))))
);

CREATE TABLE app.role_discount_limits (
    role_id uuid NOT NULL,
    max_percent numeric(5,2) NOT NULL,
    CONSTRAINT role_discount_limits_max_percent_check CHECK (((max_percent >= (0)::numeric) AND (max_percent <= (100)::numeric)))
);

ALTER TABLE ONLY app.account_adjustment_allocations
    ADD CONSTRAINT account_adjustment_allocations_pkey PRIMARY KEY (adjustment_id, unit_id);

ALTER TABLE ONLY app.account_adjustment_voids
    ADD CONSTRAINT account_adjustment_voids_operation_id_key UNIQUE (operation_id);

ALTER TABLE ONLY app.account_adjustment_voids
    ADD CONSTRAINT account_adjustment_voids_pkey PRIMARY KEY (adjustment_id);

ALTER TABLE ONLY app.account_adjustments
    ADD CONSTRAINT account_adjustments_operation_id_key UNIQUE (operation_id);

ALTER TABLE ONLY app.account_adjustments
    ADD CONSTRAINT account_adjustments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.account_cancel_reasons
    ADD CONSTRAINT account_cancel_reasons_name_key UNIQUE (name);

ALTER TABLE ONLY app.account_cancel_reasons
    ADD CONSTRAINT account_cancel_reasons_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.account_cancellations
    ADD CONSTRAINT account_cancellations_operation_key UNIQUE (operation_id);

ALTER TABLE ONLY app.account_cancellations
    ADD CONSTRAINT account_cancellations_pkey PRIMARY KEY (account_id);

ALTER TABLE ONLY app.discount_reasons
    ADD CONSTRAINT discount_reasons_name_key UNIQUE (name);

ALTER TABLE ONLY app.discount_reasons
    ADD CONSTRAINT discount_reasons_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.payment_allocations
    ADD CONSTRAINT payment_allocations_pkey PRIMARY KEY (payment_id, unit_id);

ALTER TABLE ONLY app.payment_authorizations
    ADD CONSTRAINT payment_authorizations_operation_id_key UNIQUE (operation_id);

ALTER TABLE ONLY app.payment_authorizations
    ADD CONSTRAINT payment_authorizations_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.payment_methods
    ADD CONSTRAINT payment_methods_code_key UNIQUE (code);

ALTER TABLE ONLY app.payment_methods
    ADD CONSTRAINT payment_methods_name_key UNIQUE (name);

ALTER TABLE ONLY app.payment_methods
    ADD CONSTRAINT payment_methods_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.payment_refund_allocations
    ADD CONSTRAINT payment_refund_allocations_pkey PRIMARY KEY (refund_id, unit_id);

ALTER TABLE ONLY app.payment_refunds
    ADD CONSTRAINT payment_refunds_operation_id_payment_id_key UNIQUE (operation_id, payment_id);

ALTER TABLE ONLY app.payment_refunds
    ADD CONSTRAINT payment_refunds_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.payment_settings
    ADD CONSTRAINT payment_settings_pkey PRIMARY KEY (singleton);

ALTER TABLE ONLY app.payments
    ADD CONSTRAINT payments_operation_id_key UNIQUE (operation_id);

ALTER TABLE ONLY app.payments
    ADD CONSTRAINT payments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.role_discount_limits
    ADD CONSTRAINT role_discount_limits_pkey PRIMARY KEY (role_id);

CREATE INDEX account_adjustment_allocations_unit_idx ON app.account_adjustment_allocations USING btree (unit_id);

CREATE INDEX account_adjustments_account_idx ON app.account_adjustments USING btree (account_id, created_at);

CREATE INDEX account_adjustments_created_idx ON app.account_adjustments USING btree (created_at);

CREATE INDEX account_adjustments_reason_idx ON app.account_adjustments USING btree (reason_id) WHERE (reason_id IS NOT NULL);

CREATE INDEX account_cancellations_created_idx ON app.account_cancellations USING btree (created_at);

CREATE INDEX account_cancellations_reason_idx ON app.account_cancellations USING btree (reason_id);

CREATE INDEX payment_allocations_unit_idx ON app.payment_allocations USING btree (unit_id);

CREATE INDEX payment_authorizations_created_idx ON app.payment_authorizations USING btree (created_at);

CREATE INDEX payment_refund_allocations_unit_idx ON app.payment_refund_allocations USING btree (unit_id);

CREATE INDEX payment_refunds_account_idx ON app.payment_refunds USING btree (account_id, created_at);

CREATE INDEX payment_refunds_created_idx ON app.payment_refunds USING btree (created_at);

CREATE INDEX payment_refunds_payment_idx ON app.payment_refunds USING btree (payment_id);

CREATE INDEX payments_account_idx ON app.payments USING btree (account_id, created_at);

CREATE INDEX payments_created_idx ON app.payments USING btree (created_at);

CREATE INDEX payments_shift_idx ON app.payments USING btree (shift_id, created_at);

CREATE TRIGGER account_cancellations_insert_only BEFORE DELETE OR UPDATE ON app.account_cancellations FOR EACH ROW EXECUTE FUNCTION app.account_cancellations_reject_mutation();

CREATE TRIGGER account_cancellations_no_truncate BEFORE TRUNCATE ON app.account_cancellations FOR EACH STATEMENT EXECUTE FUNCTION app.account_cancellations_reject_mutation();

CREATE TRIGGER payment_settings_tax_version AFTER UPDATE OF tax_rate ON app.payment_settings FOR EACH ROW WHEN ((old.tax_rate IS DISTINCT FROM new.tax_rate)) EXECUTE FUNCTION app.catalog_record_change('tax', 'singleton', 'child');

ALTER TABLE ONLY app.account_adjustment_allocations
    ADD CONSTRAINT account_adjustment_allocations_adjustment_id_fkey FOREIGN KEY (adjustment_id) REFERENCES app.account_adjustments(id);

ALTER TABLE ONLY app.account_adjustment_allocations
    ADD CONSTRAINT account_adjustment_allocations_unit_id_fkey FOREIGN KEY (unit_id) REFERENCES app.restaurant_item_units(id);

ALTER TABLE ONLY app.account_adjustment_voids
    ADD CONSTRAINT account_adjustment_voids_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.account_adjustment_voids
    ADD CONSTRAINT account_adjustment_voids_adjustment_id_fkey FOREIGN KEY (adjustment_id) REFERENCES app.account_adjustments(id);

ALTER TABLE ONLY app.account_adjustment_voids
    ADD CONSTRAINT account_adjustment_voids_authorized_by_fkey FOREIGN KEY (authorized_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.account_adjustment_voids
    ADD CONSTRAINT account_adjustment_voids_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.account_adjustment_voids
    ADD CONSTRAINT account_adjustment_voids_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.account_adjustments
    ADD CONSTRAINT account_adjustments_account_id_fkey FOREIGN KEY (account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.account_adjustments
    ADD CONSTRAINT account_adjustments_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.account_adjustments
    ADD CONSTRAINT account_adjustments_authorized_by_fkey FOREIGN KEY (authorized_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.account_adjustments
    ADD CONSTRAINT account_adjustments_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.account_adjustments
    ADD CONSTRAINT account_adjustments_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.account_adjustments
    ADD CONSTRAINT account_adjustments_reason_id_fkey FOREIGN KEY (reason_id) REFERENCES app.discount_reasons(id);

ALTER TABLE ONLY app.account_cancellations
    ADD CONSTRAINT account_cancellations_account_id_fkey FOREIGN KEY (account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.account_cancellations
    ADD CONSTRAINT account_cancellations_authorized_by_fkey FOREIGN KEY (authorized_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.account_cancellations
    ADD CONSTRAINT account_cancellations_cancelled_by_fkey FOREIGN KEY (cancelled_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.account_cancellations
    ADD CONSTRAINT account_cancellations_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.account_cancellations
    ADD CONSTRAINT account_cancellations_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.account_cancellations
    ADD CONSTRAINT account_cancellations_reason_id_fkey FOREIGN KEY (reason_id) REFERENCES app.account_cancel_reasons(id);

ALTER TABLE ONLY app.payment_allocations
    ADD CONSTRAINT payment_allocations_payment_id_fkey FOREIGN KEY (payment_id) REFERENCES app.payments(id);

ALTER TABLE ONLY app.payment_allocations
    ADD CONSTRAINT payment_allocations_unit_id_fkey FOREIGN KEY (unit_id) REFERENCES app.restaurant_item_units(id);

ALTER TABLE ONLY app.payment_authorizations
    ADD CONSTRAINT payment_authorizations_account_id_fkey FOREIGN KEY (account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.payment_authorizations
    ADD CONSTRAINT payment_authorizations_authorized_by_fkey FOREIGN KEY (authorized_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.payment_authorizations
    ADD CONSTRAINT payment_authorizations_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.payment_authorizations
    ADD CONSTRAINT payment_authorizations_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.payment_authorizations
    ADD CONSTRAINT payment_authorizations_requested_by_fkey FOREIGN KEY (requested_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.payment_refund_allocations
    ADD CONSTRAINT payment_refund_allocations_refund_id_fkey FOREIGN KEY (refund_id) REFERENCES app.payment_refunds(id);

ALTER TABLE ONLY app.payment_refund_allocations
    ADD CONSTRAINT payment_refund_allocations_unit_id_fkey FOREIGN KEY (unit_id) REFERENCES app.restaurant_item_units(id);

ALTER TABLE ONLY app.payment_refunds
    ADD CONSTRAINT payment_refunds_account_id_fkey FOREIGN KEY (account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.payment_refunds
    ADD CONSTRAINT payment_refunds_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.payment_refunds
    ADD CONSTRAINT payment_refunds_authorized_by_fkey FOREIGN KEY (authorized_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.payment_refunds
    ADD CONSTRAINT payment_refunds_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.payment_refunds
    ADD CONSTRAINT payment_refunds_method_id_fkey FOREIGN KEY (method_id) REFERENCES app.payment_methods(id);

ALTER TABLE ONLY app.payment_refunds
    ADD CONSTRAINT payment_refunds_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.payment_refunds
    ADD CONSTRAINT payment_refunds_payment_id_fkey FOREIGN KEY (payment_id) REFERENCES app.payments(id);

ALTER TABLE ONLY app.payment_refunds
    ADD CONSTRAINT payment_refunds_register_id_fkey FOREIGN KEY (register_id) REFERENCES app.registers(id);

ALTER TABLE ONLY app.payment_refunds
    ADD CONSTRAINT payment_refunds_shift_id_fkey FOREIGN KEY (shift_id) REFERENCES app.cash_shifts(id);

ALTER TABLE ONLY app.payment_settings
    ADD CONSTRAINT payment_settings_receipt_printer_id_fkey FOREIGN KEY (receipt_printer_id) REFERENCES app.kitchen_printers(id);

ALTER TABLE ONLY app.payments
    ADD CONSTRAINT payments_account_id_fkey FOREIGN KEY (account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.payments
    ADD CONSTRAINT payments_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.payments
    ADD CONSTRAINT payments_corrects_payment_id_fkey FOREIGN KEY (corrects_payment_id) REFERENCES app.payments(id);

ALTER TABLE ONLY app.payments
    ADD CONSTRAINT payments_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.payments
    ADD CONSTRAINT payments_method_id_fkey FOREIGN KEY (method_id) REFERENCES app.payment_methods(id);

ALTER TABLE ONLY app.payments
    ADD CONSTRAINT payments_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.payments
    ADD CONSTRAINT payments_register_id_fkey FOREIGN KEY (register_id) REFERENCES app.registers(id);

ALTER TABLE ONLY app.payments
    ADD CONSTRAINT payments_shift_id_fkey FOREIGN KEY (shift_id) REFERENCES app.cash_shifts(id);

ALTER TABLE ONLY app.role_discount_limits
    ADD CONSTRAINT role_discount_limits_role_id_fkey FOREIGN KEY (role_id) REFERENCES app.roles(id);
```

### A.3 Turnos y cortes de caja

```sql
CREATE TABLE app.cash_closure_comments (
    id uuid NOT NULL,
    shift_id uuid NOT NULL,
    author_id uuid NOT NULL,
    device_id uuid NOT NULL,
    comment text NOT NULL,
    operation_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT cash_closure_comments_comment_check CHECK (((length(comment) >= 1) AND (length(comment) <= 2000)))
);

CREATE TABLE app.cash_count_lines (
    count_id uuid NOT NULL,
    denomination_id uuid NOT NULL,
    quantity integer NOT NULL,
    amount numeric(18,2) NOT NULL,
    CONSTRAINT cash_count_lines_amount_check CHECK ((amount >= (0)::numeric)),
    CONSTRAINT cash_count_lines_quantity_check CHECK (((quantity >= 0) AND (quantity <= 100000)))
);

CREATE TABLE app.cash_counts (
    id uuid NOT NULL,
    shift_id uuid NOT NULL,
    purpose text NOT NULL,
    state text NOT NULL,
    counted_mxn numeric(18,2) DEFAULT 0 NOT NULL,
    counted_usd numeric(18,2) DEFAULT 0 NOT NULL,
    extra_mxn numeric(18,2) DEFAULT 0 NOT NULL,
    extra_usd numeric(18,2) DEFAULT 0 NOT NULL,
    extra_note text DEFAULT ''::text NOT NULL,
    notes text DEFAULT ''::text NOT NULL,
    updated_by uuid NOT NULL,
    updated_device_id uuid NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT cash_counts_counted_extra_check CHECK (((counted_mxn >= extra_mxn) AND (counted_usd >= extra_usd))),
    CONSTRAINT cash_counts_counted_mxn_check CHECK ((counted_mxn >= (0)::numeric)),
    CONSTRAINT cash_counts_counted_usd_check CHECK ((counted_usd >= (0)::numeric)),
    CONSTRAINT cash_counts_extra_mxn_check CHECK ((extra_mxn >= (0)::numeric)),
    CONSTRAINT cash_counts_extra_note_check CHECK ((((extra_mxn = (0)::numeric) AND (extra_usd = (0)::numeric)) OR (length(extra_note) >= 3))),
    CONSTRAINT cash_counts_extra_note_length_check CHECK ((length(extra_note) <= 200)),
    CONSTRAINT cash_counts_extra_usd_check CHECK ((extra_usd >= (0)::numeric)),
    CONSTRAINT cash_counts_notes_check CHECK ((length(notes) <= 2000)),
    CONSTRAINT cash_counts_opening_final_check CHECK (((purpose <> 'opening'::text) OR (state = 'final'::text))),
    CONSTRAINT cash_counts_purpose_check CHECK ((purpose = ANY (ARRAY['opening'::text, 'closing'::text]))),
    CONSTRAINT cash_counts_revision_check CHECK ((revision > 0)),
    CONSTRAINT cash_counts_state_check CHECK ((state = ANY (ARRAY['draft'::text, 'final'::text])))
);

CREATE TABLE app.cash_denominations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    currency text NOT NULL,
    value numeric(18,2) NOT NULL,
    kind text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT cash_denominations_currency_check CHECK ((currency = ANY (ARRAY['MXN'::text, 'USD'::text]))),
    CONSTRAINT cash_denominations_kind_check CHECK ((kind = ANY (ARRAY['bill'::text, 'coin'::text]))),
    CONSTRAINT cash_denominations_revision_check CHECK ((revision > 0)),
    CONSTRAINT cash_denominations_value_check CHECK ((value > (0)::numeric))
);

CREATE TABLE app.cash_expense_categories (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT cash_expense_categories_name_check CHECK (((length(name) >= 1) AND (length(name) <= 80))),
    CONSTRAINT cash_expense_categories_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.cash_movements (
    id uuid NOT NULL,
    shift_id uuid NOT NULL,
    register_id uuid NOT NULL,
    kind text NOT NULL,
    method_id uuid NOT NULL,
    method_name text NOT NULL,
    is_cash boolean NOT NULL,
    sale_amount numeric(18,2) NOT NULL,
    tip_amount numeric(18,2) DEFAULT 0 NOT NULL,
    net_amount numeric(18,2) NOT NULL,
    cash_received numeric(18,2) DEFAULT 0 NOT NULL,
    change_given numeric(18,2) DEFAULT 0 NOT NULL,
    account_id uuid NOT NULL,
    payment_id uuid,
    refund_id uuid,
    actor_id uuid NOT NULL,
    device_id uuid NOT NULL,
    operation_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    mxn_in numeric(18,2),
    mxn_out numeric(18,2),
    usd_in numeric(18,2),
    usd_out numeric(18,2),
    usd_rate numeric(8,2),
    CONSTRAINT cash_movements_cash_received_check CHECK ((cash_received >= (0)::numeric)),
    CONSTRAINT cash_movements_change_given_check CHECK ((change_given >= (0)::numeric)),
    CONSTRAINT cash_movements_check CHECK ((net_amount = (sale_amount + tip_amount))),
    CONSTRAINT cash_movements_check1 CHECK (((payment_id IS NULL) <> (refund_id IS NULL))),
    CONSTRAINT cash_movements_check2 CHECK (((kind = 'payment'::text) OR (refund_id IS NOT NULL))),
    CONSTRAINT cash_movements_currency_check CHECK ((((mxn_in IS NULL) AND (mxn_out IS NULL) AND (usd_in IS NULL) AND (usd_out IS NULL) AND (usd_rate IS NULL)) OR (is_cash AND (mxn_in IS NOT NULL) AND (mxn_out IS NOT NULL) AND (usd_in IS NOT NULL) AND (usd_out IS NOT NULL) AND (mxn_in >= (0)::numeric) AND (mxn_out >= (0)::numeric) AND (usd_in >= (0)::numeric) AND (usd_out >= (0)::numeric) AND (((usd_rate IS NOT NULL) AND (usd_rate > (0)::numeric)) OR ((usd_rate IS NULL) AND (usd_in = (0)::numeric) AND (usd_out = (0)::numeric)))))),
    CONSTRAINT cash_movements_kind_check CHECK ((kind = ANY (ARRAY['payment'::text, 'refund'::text, 'correction_reversal'::text])))
);

CREATE TABLE app.cash_operations (
    id uuid NOT NULL,
    shift_id uuid NOT NULL,
    register_id uuid NOT NULL,
    kind text NOT NULL,
    currency text NOT NULL,
    amount numeric(18,2) NOT NULL,
    direction text NOT NULL,
    concept text NOT NULL,
    subtype text,
    category_id uuid,
    reference text DEFAULT ''::text NOT NULL,
    notes text DEFAULT ''::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    corrects_operation_id uuid,
    regularization boolean DEFAULT false NOT NULL,
    exceptional boolean DEFAULT false NOT NULL,
    usd_rate numeric(8,2),
    actor_id uuid NOT NULL,
    device_id uuid NOT NULL,
    authorized_by uuid,
    authorization_mode text,
    operation_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT cash_operations_amount_check CHECK ((amount > (0)::numeric)),
    CONSTRAINT cash_operations_authorization_check CHECK ((((kind = 'income'::text) AND (authorized_by IS NULL) AND (authorization_mode IS NULL)) OR ((kind <> 'income'::text) AND (authorized_by IS NOT NULL) AND (authorization_mode IS NOT NULL) AND (((authorization_mode = 'self'::text) AND (authorized_by = actor_id)) OR ((authorization_mode = 'supervisor'::text) AND (authorized_by <> actor_id)))))),
    CONSTRAINT cash_operations_authorization_mode_check CHECK (((authorization_mode IS NULL) OR (authorization_mode = ANY (ARRAY['self'::text, 'supervisor'::text])))),
    CONSTRAINT cash_operations_category_check CHECK (((kind = 'expense'::text) = (category_id IS NOT NULL))),
    CONSTRAINT cash_operations_concept_check CHECK (((length(concept) >= 1) AND (length(concept) <= 120))),
    CONSTRAINT cash_operations_correction_check CHECK ((((kind = 'correction'::text) = (corrects_operation_id IS NOT NULL)) AND ((kind = 'correction'::text) OR (NOT regularization)) AND ((kind <> 'correction'::text) OR (length(reason) >= 5)) AND (corrects_operation_id IS DISTINCT FROM id))),
    CONSTRAINT cash_operations_currency_check CHECK ((currency = ANY (ARRAY['MXN'::text, 'USD'::text]))),
    CONSTRAINT cash_operations_direction_check CHECK ((((kind = 'income'::text) AND (direction = 'in'::text)) OR ((kind = ANY (ARRAY['withdrawal'::text, 'expense'::text])) AND (direction = 'out'::text)) OR (kind = 'correction'::text))),
    CONSTRAINT cash_operations_direction_value_check CHECK ((direction = ANY (ARRAY['in'::text, 'out'::text]))),
    CONSTRAINT cash_operations_exceptional_check CHECK (((NOT exceptional) OR ((kind = ANY (ARRAY['withdrawal'::text, 'expense'::text])) AND (length(reason) >= 5)))),
    CONSTRAINT cash_operations_kind_check CHECK ((kind = ANY (ARRAY['income'::text, 'withdrawal'::text, 'expense'::text, 'correction'::text]))),
    CONSTRAINT cash_operations_notes_check CHECK ((length(notes) <= 2000)),
    CONSTRAINT cash_operations_reason_length_check CHECK ((length(reason) <= 500)),
    CONSTRAINT cash_operations_reference_check CHECK ((length(reference) <= 120)),
    CONSTRAINT cash_operations_subtype_check CHECK (((kind = ANY (ARRAY['income'::text, 'withdrawal'::text])) = (subtype IS NOT NULL))),
    CONSTRAINT cash_operations_subtype_format_check CHECK (((subtype IS NULL) OR (subtype ~ '^[a-z][a-z_]{1,39}$'::text))),
    CONSTRAINT cash_operations_usd_rate_check CHECK ((((currency = 'MXN'::text) AND (usd_rate IS NULL)) OR ((currency = 'USD'::text) AND (usd_rate IS NOT NULL) AND (usd_rate > (0)::numeric))))
);

CREATE TABLE app.cash_shift_closures (
    shift_id uuid NOT NULL,
    count_id uuid NOT NULL,
    final_report_id uuid NOT NULL,
    expected_mxn numeric(18,2) NOT NULL,
    expected_usd numeric(18,2) NOT NULL,
    counted_mxn numeric(18,2) NOT NULL,
    counted_usd numeric(18,2) NOT NULL,
    difference_mxn numeric(18,2) NOT NULL,
    difference_usd numeric(18,2) NOT NULL,
    usd_rate numeric(8,2),
    difference_equivalent_mxn numeric(18,2),
    result_mxn text NOT NULL,
    result_usd text NOT NULL,
    cashier_notes text DEFAULT ''::text NOT NULL,
    closed_by uuid NOT NULL,
    device_id uuid NOT NULL,
    operation_id uuid NOT NULL,
    closed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT cash_shift_closures_counted_mxn_check CHECK ((counted_mxn >= (0)::numeric)),
    CONSTRAINT cash_shift_closures_counted_usd_check CHECK ((counted_usd >= (0)::numeric)),
    CONSTRAINT cash_shift_closures_difference_check CHECK (((difference_mxn = (counted_mxn - expected_mxn)) AND (difference_usd = (counted_usd - expected_usd)))),
    CONSTRAINT cash_shift_closures_equivalent_check CHECK ((((usd_rate IS NULL) AND (difference_equivalent_mxn IS NULL)) OR ((usd_rate IS NOT NULL) AND (difference_equivalent_mxn IS NOT NULL) AND (difference_equivalent_mxn = (difference_mxn + round((difference_usd * usd_rate), 2)))))),
    CONSTRAINT cash_shift_closures_notes_check CHECK ((length(cashier_notes) <= 2000)),
    CONSTRAINT cash_shift_closures_result_check CHECK (((result_mxn =
CASE
    WHEN (difference_mxn > (0)::numeric) THEN 'over'::text
    WHEN (difference_mxn < (0)::numeric) THEN 'short'::text
    ELSE 'even'::text
END) AND (result_usd =
CASE
    WHEN (difference_usd > (0)::numeric) THEN 'over'::text
    WHEN (difference_usd < (0)::numeric) THEN 'short'::text
    ELSE 'even'::text
END))),
    CONSTRAINT cash_shift_closures_result_mxn_check CHECK ((result_mxn = ANY (ARRAY['even'::text, 'over'::text, 'short'::text]))),
    CONSTRAINT cash_shift_closures_result_usd_check CHECK ((result_usd = ANY (ARRAY['even'::text, 'over'::text, 'short'::text]))),
    CONSTRAINT cash_shift_closures_usd_rate_check CHECK (((usd_rate IS NULL) OR (usd_rate > (0)::numeric)))
);

CREATE TABLE app.cash_shift_reports (
    id uuid NOT NULL,
    shift_id uuid NOT NULL,
    kind text NOT NULL,
    sequence integer NOT NULL,
    previous_report_id uuid,
    covered_from timestamp with time zone NOT NULL,
    covered_to timestamp with time zone NOT NULL,
    snapshot jsonb NOT NULL,
    created_by uuid NOT NULL,
    device_id uuid NOT NULL,
    operation_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT cash_shift_reports_final_check CHECK (((kind = 'partial'::text) OR (sequence = 1))),
    CONSTRAINT cash_shift_reports_interval_check CHECK ((covered_to >= covered_from)),
    CONSTRAINT cash_shift_reports_kind_check CHECK ((kind = ANY (ARRAY['partial'::text, 'final'::text]))),
    CONSTRAINT cash_shift_reports_sequence_check CHECK ((sequence > 0))
);

CREATE TABLE app.cash_shifts (
    id uuid NOT NULL,
    register_id uuid NOT NULL,
    state text DEFAULT 'open'::text NOT NULL,
    opening_float numeric(18,2) NOT NULL,
    opened_by uuid NOT NULL,
    opened_device_id uuid NOT NULL,
    opened_at timestamp with time zone DEFAULT now() NOT NULL,
    operation_id uuid NOT NULL,
    closed_at timestamp with time zone,
    closed_by uuid,
    revision integer DEFAULT 1 NOT NULL,
    usd_rate numeric(8,2),
    usd_rate_set_by uuid,
    usd_rate_set_at timestamp with time zone,
    opening_float_usd numeric(18,2),
    opening_notes text DEFAULT ''::text NOT NULL,
    business_date date,
    closing_started_by uuid,
    closing_started_at timestamp with time zone,
    closing_device_id uuid,
    closing_movement_count integer,
    closing_operation_count integer,
    closed_device_id uuid,
    CONSTRAINT cash_shifts_check CHECK (((state = 'closed'::text) = (closed_at IS NOT NULL))),
    CONSTRAINT cash_shifts_closing_counts_check CHECK ((((closing_movement_count IS NULL) OR (closing_movement_count >= 0)) AND ((closing_operation_count IS NULL) OR (closing_operation_count >= 0)))),
    CONSTRAINT cash_shifts_closing_fields_check CHECK (((state <> 'closing'::text) OR ((closing_started_by IS NOT NULL) AND (closing_started_at IS NOT NULL) AND (closing_device_id IS NOT NULL) AND (closing_movement_count IS NOT NULL) AND (closing_operation_count IS NOT NULL)))),
    CONSTRAINT cash_shifts_open_fields_check CHECK (((state <> 'open'::text) OR ((closing_started_by IS NULL) AND (closing_started_at IS NULL) AND (closing_device_id IS NULL) AND (closing_movement_count IS NULL) AND (closing_operation_count IS NULL) AND (closed_device_id IS NULL)))),
    CONSTRAINT cash_shifts_opening_float_check CHECK ((opening_float >= (0)::numeric)),
    CONSTRAINT cash_shifts_opening_float_usd_check CHECK (((opening_float_usd IS NULL) OR (opening_float_usd >= (0)::numeric))),
    CONSTRAINT cash_shifts_opening_notes_check CHECK ((length(opening_notes) <= 2000)),
    CONSTRAINT cash_shifts_revision_check CHECK ((revision > 0)),
    CONSTRAINT cash_shifts_state_check CHECK ((state = ANY (ARRAY['open'::text, 'closing'::text, 'closed'::text]))),
    CONSTRAINT cash_shifts_usd_rate_fields_check CHECK ((((usd_rate IS NULL) = (usd_rate_set_by IS NULL)) AND ((usd_rate IS NULL) = (usd_rate_set_at IS NULL)))),
    CONSTRAINT cash_shifts_usd_rate_positive_check CHECK (((usd_rate IS NULL) OR (usd_rate > (0)::numeric)))
);

CREATE TABLE app.registers (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT registers_name_check CHECK (((length(name) >= 1) AND (length(name) <= 80)))
);

ALTER TABLE ONLY app.cash_closure_comments
    ADD CONSTRAINT cash_closure_comments_operation_id_key UNIQUE (operation_id);

ALTER TABLE ONLY app.cash_closure_comments
    ADD CONSTRAINT cash_closure_comments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.cash_count_lines
    ADD CONSTRAINT cash_count_lines_pkey PRIMARY KEY (count_id, denomination_id);

ALTER TABLE ONLY app.cash_counts
    ADD CONSTRAINT cash_counts_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.cash_denominations
    ADD CONSTRAINT cash_denominations_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.cash_denominations
    ADD CONSTRAINT cash_denominations_unique UNIQUE (currency, value, kind);

ALTER TABLE ONLY app.cash_expense_categories
    ADD CONSTRAINT cash_expense_categories_name_key UNIQUE (name);

ALTER TABLE ONLY app.cash_expense_categories
    ADD CONSTRAINT cash_expense_categories_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.cash_movements
    ADD CONSTRAINT cash_movements_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.cash_operations
    ADD CONSTRAINT cash_operations_operation_id_key UNIQUE (operation_id);

ALTER TABLE ONLY app.cash_operations
    ADD CONSTRAINT cash_operations_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.cash_shift_closures
    ADD CONSTRAINT cash_shift_closures_count_key UNIQUE (count_id);

ALTER TABLE ONLY app.cash_shift_closures
    ADD CONSTRAINT cash_shift_closures_operation_id_key UNIQUE (operation_id);

ALTER TABLE ONLY app.cash_shift_closures
    ADD CONSTRAINT cash_shift_closures_pkey PRIMARY KEY (shift_id);

ALTER TABLE ONLY app.cash_shift_closures
    ADD CONSTRAINT cash_shift_closures_report_key UNIQUE (final_report_id);

ALTER TABLE ONLY app.cash_shift_reports
    ADD CONSTRAINT cash_shift_reports_operation_id_key UNIQUE (operation_id);

ALTER TABLE ONLY app.cash_shift_reports
    ADD CONSTRAINT cash_shift_reports_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.cash_shift_reports
    ADD CONSTRAINT cash_shift_reports_sequence_key UNIQUE (shift_id, kind, sequence);

ALTER TABLE app.cash_shifts
    ADD CONSTRAINT cash_shifts_closed_fields_check CHECK (((state <> 'closed'::text) OR ((closed_by IS NOT NULL) AND (closed_device_id IS NOT NULL)))) NOT VALID;

ALTER TABLE ONLY app.cash_shifts
    ADD CONSTRAINT cash_shifts_operation_id_key UNIQUE (operation_id);

ALTER TABLE ONLY app.cash_shifts
    ADD CONSTRAINT cash_shifts_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.registers
    ADD CONSTRAINT registers_name_key UNIQUE (name);

ALTER TABLE ONLY app.registers
    ADD CONSTRAINT registers_pkey PRIMARY KEY (id);

CREATE INDEX cash_closure_comments_shift_idx ON app.cash_closure_comments USING btree (shift_id, created_at);

CREATE UNIQUE INDEX cash_counts_one_per_purpose_idx ON app.cash_counts USING btree (shift_id, purpose);

CREATE INDEX cash_movements_created_idx ON app.cash_movements USING btree (created_at);

CREATE INDEX cash_movements_shift_idx ON app.cash_movements USING btree (shift_id, created_at);

CREATE INDEX cash_operations_created_idx ON app.cash_operations USING btree (created_at);

CREATE UNIQUE INDEX cash_operations_one_correction_idx ON app.cash_operations USING btree (corrects_operation_id) WHERE (corrects_operation_id IS NOT NULL);

CREATE INDEX cash_operations_shift_idx ON app.cash_operations USING btree (shift_id, created_at);

CREATE INDEX cash_shifts_history_idx ON app.cash_shifts USING btree (register_id, business_date, opened_at);

CREATE UNIQUE INDEX cash_shifts_one_active_idx ON app.cash_shifts USING btree (register_id) WHERE (state = ANY (ARRAY['open'::text, 'closing'::text]));

ALTER TABLE ONLY app.cash_closure_comments
    ADD CONSTRAINT cash_closure_comments_author_id_fkey FOREIGN KEY (author_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.cash_closure_comments
    ADD CONSTRAINT cash_closure_comments_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.cash_closure_comments
    ADD CONSTRAINT cash_closure_comments_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.cash_closure_comments
    ADD CONSTRAINT cash_closure_comments_shift_id_fkey FOREIGN KEY (shift_id) REFERENCES app.cash_shift_closures(shift_id);

ALTER TABLE ONLY app.cash_count_lines
    ADD CONSTRAINT cash_count_lines_count_id_fkey FOREIGN KEY (count_id) REFERENCES app.cash_counts(id);

ALTER TABLE ONLY app.cash_count_lines
    ADD CONSTRAINT cash_count_lines_denomination_id_fkey FOREIGN KEY (denomination_id) REFERENCES app.cash_denominations(id);

ALTER TABLE ONLY app.cash_counts
    ADD CONSTRAINT cash_counts_shift_id_fkey FOREIGN KEY (shift_id) REFERENCES app.cash_shifts(id);

ALTER TABLE ONLY app.cash_counts
    ADD CONSTRAINT cash_counts_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.cash_counts
    ADD CONSTRAINT cash_counts_updated_device_id_fkey FOREIGN KEY (updated_device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.cash_movements
    ADD CONSTRAINT cash_movements_account_id_fkey FOREIGN KEY (account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.cash_movements
    ADD CONSTRAINT cash_movements_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.cash_movements
    ADD CONSTRAINT cash_movements_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.cash_movements
    ADD CONSTRAINT cash_movements_method_id_fkey FOREIGN KEY (method_id) REFERENCES app.payment_methods(id);

ALTER TABLE ONLY app.cash_movements
    ADD CONSTRAINT cash_movements_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.cash_movements
    ADD CONSTRAINT cash_movements_payment_id_fkey FOREIGN KEY (payment_id) REFERENCES app.payments(id);

ALTER TABLE ONLY app.cash_movements
    ADD CONSTRAINT cash_movements_refund_id_fkey FOREIGN KEY (refund_id) REFERENCES app.payment_refunds(id);

ALTER TABLE ONLY app.cash_movements
    ADD CONSTRAINT cash_movements_register_id_fkey FOREIGN KEY (register_id) REFERENCES app.registers(id);

ALTER TABLE ONLY app.cash_movements
    ADD CONSTRAINT cash_movements_shift_id_fkey FOREIGN KEY (shift_id) REFERENCES app.cash_shifts(id);

ALTER TABLE ONLY app.cash_operations
    ADD CONSTRAINT cash_operations_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.cash_operations
    ADD CONSTRAINT cash_operations_authorized_by_fkey FOREIGN KEY (authorized_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.cash_operations
    ADD CONSTRAINT cash_operations_category_id_fkey FOREIGN KEY (category_id) REFERENCES app.cash_expense_categories(id);

ALTER TABLE ONLY app.cash_operations
    ADD CONSTRAINT cash_operations_corrects_operation_id_fkey FOREIGN KEY (corrects_operation_id) REFERENCES app.cash_operations(id);

ALTER TABLE ONLY app.cash_operations
    ADD CONSTRAINT cash_operations_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.cash_operations
    ADD CONSTRAINT cash_operations_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.cash_operations
    ADD CONSTRAINT cash_operations_register_id_fkey FOREIGN KEY (register_id) REFERENCES app.registers(id);

ALTER TABLE ONLY app.cash_operations
    ADD CONSTRAINT cash_operations_shift_id_fkey FOREIGN KEY (shift_id) REFERENCES app.cash_shifts(id);

ALTER TABLE ONLY app.cash_shift_closures
    ADD CONSTRAINT cash_shift_closures_closed_by_fkey FOREIGN KEY (closed_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.cash_shift_closures
    ADD CONSTRAINT cash_shift_closures_count_id_fkey FOREIGN KEY (count_id) REFERENCES app.cash_counts(id);

ALTER TABLE ONLY app.cash_shift_closures
    ADD CONSTRAINT cash_shift_closures_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.cash_shift_closures
    ADD CONSTRAINT cash_shift_closures_final_report_id_fkey FOREIGN KEY (final_report_id) REFERENCES app.cash_shift_reports(id);

ALTER TABLE ONLY app.cash_shift_closures
    ADD CONSTRAINT cash_shift_closures_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.cash_shift_closures
    ADD CONSTRAINT cash_shift_closures_shift_id_fkey FOREIGN KEY (shift_id) REFERENCES app.cash_shifts(id);

ALTER TABLE ONLY app.cash_shift_reports
    ADD CONSTRAINT cash_shift_reports_created_by_fkey FOREIGN KEY (created_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.cash_shift_reports
    ADD CONSTRAINT cash_shift_reports_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.cash_shift_reports
    ADD CONSTRAINT cash_shift_reports_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.cash_shift_reports
    ADD CONSTRAINT cash_shift_reports_previous_report_id_fkey FOREIGN KEY (previous_report_id) REFERENCES app.cash_shift_reports(id);

ALTER TABLE ONLY app.cash_shift_reports
    ADD CONSTRAINT cash_shift_reports_shift_id_fkey FOREIGN KEY (shift_id) REFERENCES app.cash_shifts(id);

ALTER TABLE ONLY app.cash_shifts
    ADD CONSTRAINT cash_shifts_closed_by_fkey FOREIGN KEY (closed_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.cash_shifts
    ADD CONSTRAINT cash_shifts_closed_device_id_fkey FOREIGN KEY (closed_device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.cash_shifts
    ADD CONSTRAINT cash_shifts_closing_device_id_fkey FOREIGN KEY (closing_device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.cash_shifts
    ADD CONSTRAINT cash_shifts_closing_started_by_fkey FOREIGN KEY (closing_started_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.cash_shifts
    ADD CONSTRAINT cash_shifts_opened_by_fkey FOREIGN KEY (opened_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.cash_shifts
    ADD CONSTRAINT cash_shifts_opened_device_id_fkey FOREIGN KEY (opened_device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.cash_shifts
    ADD CONSTRAINT cash_shifts_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.cash_shifts
    ADD CONSTRAINT cash_shifts_register_id_fkey FOREIGN KEY (register_id) REFERENCES app.registers(id);

ALTER TABLE ONLY app.cash_shifts
    ADD CONSTRAINT cash_shifts_usd_rate_set_by_fkey FOREIGN KEY (usd_rate_set_by) REFERENCES app.users(id);
```

### A.4 Mesas, uniones de mesas, grupos de mesas y áreas

```sql
CREATE TABLE app.restaurant_areas (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    active boolean DEFAULT true NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT restaurant_areas_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT restaurant_areas_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.restaurant_tables (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    area_id uuid NOT NULL,
    name text NOT NULL,
    shape text DEFAULT 'rectangle'::text NOT NULL,
    x integer DEFAULT 20 NOT NULL,
    y integer DEFAULT 20 NOT NULL,
    width integer DEFAULT 100 NOT NULL,
    height integer DEFAULT 72 NOT NULL,
    seats integer DEFAULT 4 NOT NULL,
    active boolean DEFAULT true NOT NULL,
    out_of_service boolean DEFAULT false NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT restaurant_tables_check CHECK ((((x + width) <= 1000) AND ((y + height) <= 560))),
    CONSTRAINT restaurant_tables_height_check CHECK (((height >= 56) AND (height <= 180))),
    CONSTRAINT restaurant_tables_name_check CHECK (((length(name) >= 1) AND (length(name) <= 60))),
    CONSTRAINT restaurant_tables_revision_check CHECK ((revision > 0)),
    CONSTRAINT restaurant_tables_seats_check CHECK (((seats >= 1) AND (seats <= 40))),
    CONSTRAINT restaurant_tables_shape_check CHECK ((shape = ANY (ARRAY['rectangle'::text, 'round'::text]))),
    CONSTRAINT restaurant_tables_width_check CHECK (((width >= 64) AND (width <= 240))),
    CONSTRAINT restaurant_tables_x_check CHECK (((x >= 0) AND (x <= 936))),
    CONSTRAINT restaurant_tables_y_check CHECK (((y >= 0) AND (y <= 504)))
);

CREATE TABLE app.table_group_sections (
    group_id uuid NOT NULL,
    table_id uuid NOT NULL,
    "position" integer NOT NULL,
    CONSTRAINT table_group_sections_position_check CHECK (("position" >= 0))
);

CREATE TABLE app.table_groups (
    id uuid NOT NULL,
    area_id uuid NOT NULL,
    name text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    source text DEFAULT 'manual'::text NOT NULL,
    legacy_batch_id uuid,
    legacy_key text,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    removed_at timestamp with time zone,
    CONSTRAINT table_groups_check CHECK (((source = 'legacy'::text) = (legacy_key IS NOT NULL))),
    CONSTRAINT table_groups_check1 CHECK ((active = (removed_at IS NULL))),
    CONSTRAINT table_groups_legacy_key_check CHECK (((char_length(legacy_key) >= 1) AND (char_length(legacy_key) <= 100))),
    CONSTRAINT table_groups_name_check CHECK (((char_length(name) >= 1) AND (char_length(name) <= 60))),
    CONSTRAINT table_groups_revision_check CHECK ((revision > 0)),
    CONSTRAINT table_groups_source_check CHECK ((source = ANY (ARRAY['manual'::text, 'legacy'::text])))
);

CREATE TABLE app.table_union_events (
    id uuid NOT NULL,
    sequence bigint NOT NULL,
    union_id uuid NOT NULL,
    kind text NOT NULL,
    table_id uuid,
    table_name text,
    union_name text NOT NULL,
    operation_id uuid,
    author_id uuid NOT NULL,
    device_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT table_union_events_kind_check CHECK ((kind = ANY (ARRAY['joined'::text, 'table_added'::text, 'table_removed'::text, 'dissolved'::text])))
);

ALTER TABLE app.table_union_events ALTER COLUMN sequence ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME app.table_union_events_sequence_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE app.table_union_members (
    id uuid NOT NULL,
    union_id uuid NOT NULL,
    table_id uuid NOT NULL,
    joined_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    joined_by uuid NOT NULL,
    left_at timestamp with time zone,
    left_by uuid,
    CONSTRAINT table_union_members_check CHECK (((left_at IS NULL) = (left_by IS NULL)))
);

CREATE TABLE app.table_unions (
    id uuid NOT NULL,
    area_id uuid NOT NULL,
    group_id uuid,
    name text NOT NULL,
    state text DEFAULT 'open'::text NOT NULL,
    opened_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    opened_by uuid NOT NULL,
    opened_device_id uuid NOT NULL,
    dissolved_at timestamp with time zone,
    dissolved_by uuid,
    dissolved_device_id uuid,
    dissolve_reason text,
    revision integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT table_unions_check CHECK (((state = 'dissolved'::text) = (dissolved_at IS NOT NULL))),
    CONSTRAINT table_unions_check1 CHECK (((state = 'dissolved'::text) = (dissolve_reason IS NOT NULL))),
    CONSTRAINT table_unions_dissolve_reason_check CHECK ((dissolve_reason = ANY (ARRAY['no_accounts'::text, 'single_table'::text]))),
    CONSTRAINT table_unions_name_check CHECK (((char_length(name) >= 1) AND (char_length(name) <= 4000))),
    CONSTRAINT table_unions_revision_check CHECK ((revision > 0)),
    CONSTRAINT table_unions_state_check CHECK ((state = ANY (ARRAY['open'::text, 'dissolved'::text])))
);

ALTER TABLE ONLY app.restaurant_areas
    ADD CONSTRAINT restaurant_areas_name_key UNIQUE (name);

ALTER TABLE ONLY app.restaurant_areas
    ADD CONSTRAINT restaurant_areas_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.restaurant_tables
    ADD CONSTRAINT restaurant_tables_area_id_name_key UNIQUE (area_id, name);

ALTER TABLE ONLY app.restaurant_tables
    ADD CONSTRAINT restaurant_tables_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.table_group_sections
    ADD CONSTRAINT table_group_sections_group_id_position_key UNIQUE (group_id, "position");

ALTER TABLE ONLY app.table_group_sections
    ADD CONSTRAINT table_group_sections_pkey PRIMARY KEY (group_id, table_id);

ALTER TABLE ONLY app.table_group_sections
    ADD CONSTRAINT table_group_sections_table_id_key UNIQUE (table_id);

ALTER TABLE ONLY app.table_groups
    ADD CONSTRAINT table_groups_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.table_union_events
    ADD CONSTRAINT table_union_events_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.table_union_events
    ADD CONSTRAINT table_union_events_sequence_key UNIQUE (sequence);

ALTER TABLE ONLY app.table_union_members
    ADD CONSTRAINT table_union_members_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.table_unions
    ADD CONSTRAINT table_unions_pkey PRIMARY KEY (id);

CREATE INDEX restaurant_tables_area_idx ON app.restaurant_tables USING btree (area_id);

CREATE UNIQUE INDEX table_groups_active_name_idx ON app.table_groups USING btree (area_id, lower(name)) WHERE active;

CREATE INDEX table_union_events_union_idx ON app.table_union_events USING btree (union_id, sequence);

CREATE UNIQUE INDEX table_union_members_open_table_idx ON app.table_union_members USING btree (table_id) WHERE (left_at IS NULL);

CREATE INDEX table_union_members_table_idx ON app.table_union_members USING btree (table_id, joined_at);

CREATE INDEX table_union_members_union_idx ON app.table_union_members USING btree (union_id, left_at);

CREATE INDEX table_unions_open_idx ON app.table_unions USING btree (area_id) WHERE (state = 'open'::text);

ALTER TABLE ONLY app.restaurant_tables
    ADD CONSTRAINT restaurant_tables_area_id_fkey FOREIGN KEY (area_id) REFERENCES app.restaurant_areas(id);

ALTER TABLE ONLY app.table_group_sections
    ADD CONSTRAINT table_group_sections_group_id_fkey FOREIGN KEY (group_id) REFERENCES app.table_groups(id);

ALTER TABLE ONLY app.table_group_sections
    ADD CONSTRAINT table_group_sections_table_id_fkey FOREIGN KEY (table_id) REFERENCES app.restaurant_tables(id);

ALTER TABLE ONLY app.table_groups
    ADD CONSTRAINT table_groups_area_id_fkey FOREIGN KEY (area_id) REFERENCES app.restaurant_areas(id);

ALTER TABLE ONLY app.table_union_events
    ADD CONSTRAINT table_union_events_author_id_fkey FOREIGN KEY (author_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.table_union_events
    ADD CONSTRAINT table_union_events_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.table_union_events
    ADD CONSTRAINT table_union_events_table_id_fkey FOREIGN KEY (table_id) REFERENCES app.restaurant_tables(id);

ALTER TABLE ONLY app.table_union_events
    ADD CONSTRAINT table_union_events_union_id_fkey FOREIGN KEY (union_id) REFERENCES app.table_unions(id);

ALTER TABLE ONLY app.table_union_members
    ADD CONSTRAINT table_union_members_joined_by_fkey FOREIGN KEY (joined_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.table_union_members
    ADD CONSTRAINT table_union_members_left_by_fkey FOREIGN KEY (left_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.table_union_members
    ADD CONSTRAINT table_union_members_table_id_fkey FOREIGN KEY (table_id) REFERENCES app.restaurant_tables(id);

ALTER TABLE ONLY app.table_union_members
    ADD CONSTRAINT table_union_members_union_id_fkey FOREIGN KEY (union_id) REFERENCES app.table_unions(id);

ALTER TABLE ONLY app.table_unions
    ADD CONSTRAINT table_unions_area_id_fkey FOREIGN KEY (area_id) REFERENCES app.restaurant_areas(id);

ALTER TABLE ONLY app.table_unions
    ADD CONSTRAINT table_unions_dissolved_by_fkey FOREIGN KEY (dissolved_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.table_unions
    ADD CONSTRAINT table_unions_dissolved_device_id_fkey FOREIGN KEY (dissolved_device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.table_unions
    ADD CONSTRAINT table_unions_group_id_fkey FOREIGN KEY (group_id) REFERENCES app.table_groups(id);

ALTER TABLE ONLY app.table_unions
    ADD CONSTRAINT table_unions_opened_by_fkey FOREIGN KEY (opened_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.table_unions
    ADD CONSTRAINT table_unions_opened_device_id_fkey FOREIGN KEY (opened_device_id) REFERENCES app.devices(id);
```

### A.5 Productos, categorías, combos y variantes

```sql
CREATE TABLE app.catalog_categories (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    color text DEFAULT ''::text NOT NULL,
    image_id uuid,
    availability jsonb DEFAULT '{}'::jsonb NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT catalog_categories_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT catalog_categories_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.catalog_combo_options (
    slot_id uuid NOT NULL,
    product_id uuid NOT NULL,
    substitution_price numeric(14,2) DEFAULT 0 NOT NULL,
    CONSTRAINT catalog_combo_options_substitution_price_check CHECK ((substitution_price >= (0)::numeric))
);

CREATE TABLE app.catalog_combo_slots (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    combo_id uuid NOT NULL,
    name text NOT NULL,
    min_quantity integer DEFAULT 0 NOT NULL,
    max_quantity integer NOT NULL,
    included_quantity integer DEFAULT 0 NOT NULL,
    default_quantity integer NOT NULL,
    default_product_id uuid NOT NULL,
    CONSTRAINT catalog_combo_slots_check CHECK ((((max_quantity >= 1) AND (max_quantity <= 100)) AND (max_quantity >= min_quantity))),
    CONSTRAINT catalog_combo_slots_check1 CHECK (((included_quantity >= 0) AND (included_quantity <= max_quantity))),
    CONSTRAINT catalog_combo_slots_check2 CHECK (((default_quantity >= min_quantity) AND (default_quantity <= max_quantity))),
    CONSTRAINT catalog_combo_slots_min_quantity_check CHECK ((min_quantity >= 0))
);

CREATE TABLE app.catalog_combo_tiers (
    slot_id uuid NOT NULL,
    product_id uuid NOT NULL,
    from_quantity integer NOT NULL,
    unit_price numeric(14,2) NOT NULL,
    CONSTRAINT catalog_combo_tiers_from_quantity_check CHECK ((from_quantity >= 1)),
    CONSTRAINT catalog_combo_tiers_unit_price_check CHECK ((unit_price >= (0)::numeric))
);

CREATE TABLE app.catalog_complements (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    product_id uuid,
    ingredient_id uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    CONSTRAINT catalog_complements_check CHECK (((product_id IS NULL) OR (ingredient_id IS NULL))),
    CONSTRAINT catalog_complements_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT catalog_complements_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.catalog_group_defaults (
    product_id uuid NOT NULL,
    group_id uuid NOT NULL,
    option_id uuid NOT NULL,
    quantity numeric(12,3) NOT NULL,
    CONSTRAINT catalog_group_defaults_quantity_check CHECK ((quantity >= (0)::numeric))
);

CREATE TABLE app.catalog_group_options (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    group_id uuid NOT NULL,
    complement_id uuid NOT NULL,
    portion_id uuid,
    reference_value numeric(14,2) NOT NULL,
    extra_price numeric(14,2) DEFAULT 0 NOT NULL,
    max_quantity numeric(12,3),
    active boolean DEFAULT true NOT NULL,
    CONSTRAINT catalog_group_options_extra_price_check CHECK ((extra_price >= (0)::numeric)),
    CONSTRAINT catalog_group_options_max_quantity_check CHECK ((max_quantity >= (0)::numeric)),
    CONSTRAINT catalog_group_options_reference_value_check CHECK ((reference_value >= (0)::numeric))
);

CREATE TABLE app.catalog_ingredients (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    unit text DEFAULT 'porción'::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    CONSTRAINT catalog_ingredients_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT catalog_ingredients_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.catalog_option_groups (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    pricing_mode text NOT NULL,
    min_quantity numeric(12,3) DEFAULT 0 NOT NULL,
    max_quantity numeric(12,3),
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    CONSTRAINT catalog_option_groups_check CHECK ((max_quantity >= min_quantity)),
    CONSTRAINT catalog_option_groups_min_quantity_check CHECK ((min_quantity >= (0)::numeric)),
    CONSTRAINT catalog_option_groups_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT catalog_option_groups_pricing_mode_check CHECK ((pricing_mode = ANY (ARRAY['value'::text, 'quantity'::text]))),
    CONSTRAINT catalog_option_groups_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.catalog_option_tiers (
    option_id uuid NOT NULL,
    from_quantity integer NOT NULL,
    unit_price numeric(14,2) NOT NULL,
    CONSTRAINT catalog_option_tiers_from_quantity_check CHECK ((from_quantity >= 1)),
    CONSTRAINT catalog_option_tiers_unit_price_check CHECK ((unit_price >= (0)::numeric))
);

CREATE TABLE app.catalog_portions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    factor numeric(12,3) NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    CONSTRAINT catalog_portions_factor_check CHECK ((factor > (0)::numeric)),
    CONSTRAINT catalog_portions_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT catalog_portions_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.catalog_price_entries (
    list_id uuid NOT NULL,
    product_id uuid NOT NULL,
    variant_id uuid,
    price numeric(14,2) NOT NULL,
    CONSTRAINT catalog_price_entries_price_check CHECK ((price >= (0)::numeric))
);

CREATE TABLE app.catalog_price_lists (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    fallback text NOT NULL,
    allow_promotions boolean DEFAULT false NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    CONSTRAINT catalog_price_lists_check CHECK (((NOT is_default) OR active)),
    CONSTRAINT catalog_price_lists_fallback_check CHECK ((fallback = ANY (ARRAY['base'::text, 'reject'::text]))),
    CONSTRAINT catalog_price_lists_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.catalog_product_groups (
    product_id uuid NOT NULL,
    group_id uuid NOT NULL,
    min_quantity numeric(12,3),
    max_quantity numeric(12,3),
    CONSTRAINT catalog_product_groups_check CHECK ((max_quantity >= COALESCE(min_quantity, (0)::numeric))),
    CONSTRAINT catalog_product_groups_min_quantity_check CHECK ((min_quantity >= (0)::numeric))
);

CREATE TABLE app.catalog_product_ingredients (
    product_id uuid NOT NULL,
    ingredient_id uuid NOT NULL,
    included_quantity numeric(12,3) NOT NULL,
    removable boolean NOT NULL,
    addable boolean NOT NULL,
    max_quantity numeric(12,3) NOT NULL,
    extra_price numeric(14,2) NOT NULL,
    recipe_quantity numeric(12,3) DEFAULT 0 NOT NULL,
    CONSTRAINT catalog_product_ingredients_check CHECK ((max_quantity >= included_quantity)),
    CONSTRAINT catalog_product_ingredients_extra_price_check CHECK ((extra_price >= (0)::numeric)),
    CONSTRAINT catalog_product_ingredients_included_quantity_check CHECK ((included_quantity >= (0)::numeric)),
    CONSTRAINT catalog_product_ingredients_recipe_quantity_check CHECK ((recipe_quantity >= (0)::numeric))
);

CREATE TABLE app.catalog_products (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    category_id uuid NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    code text NOT NULL,
    barcode text,
    kind text NOT NULL,
    base_price numeric(14,2) NOT NULL,
    image_id uuid,
    active boolean DEFAULT true NOT NULL,
    archived boolean DEFAULT false NOT NULL,
    temporary_unavailable boolean DEFAULT false NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    availability jsonb DEFAULT '{}'::jsonb NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    tax_rate integer,
    price_can_decrease boolean DEFAULT false NOT NULL,
    sold_out_at timestamp with time zone,
    sold_out_until timestamp with time zone,
    sold_out_by uuid,
    CONSTRAINT catalog_products_base_price_check CHECK ((base_price >= (0)::numeric)),
    CONSTRAINT catalog_products_code_check CHECK (((length(code) >= 1) AND (length(code) <= 60))),
    CONSTRAINT catalog_products_kind_check CHECK ((kind = ANY (ARRAY['product'::text, 'combo'::text]))),
    CONSTRAINT catalog_products_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT catalog_products_revision_check CHECK ((revision > 0)),
    CONSTRAINT catalog_products_sold_out_check CHECK ((((sold_out_at IS NULL) AND (sold_out_until IS NULL) AND (sold_out_by IS NULL)) OR ((sold_out_at IS NOT NULL) AND ((sold_out_until IS NULL) OR (sold_out_until > sold_out_at))))),
    CONSTRAINT catalog_products_tax_rate_check CHECK (((tax_rate IS NULL) OR (tax_rate = ANY (ARRAY[0, 8, 16]))))
);

CREATE TABLE app.catalog_promotion_categories (
    promotion_id uuid NOT NULL,
    category_id uuid NOT NULL
);

CREATE TABLE app.catalog_promotion_lists (
    promotion_id uuid NOT NULL,
    list_id uuid NOT NULL
);

CREATE TABLE app.catalog_promotion_products (
    promotion_id uuid NOT NULL,
    product_id uuid NOT NULL
);

CREATE TABLE app.catalog_promotions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    kind text NOT NULL,
    percent numeric(5,2) DEFAULT 0 NOT NULL,
    special_price numeric(14,2) DEFAULT 0 NOT NULL,
    buy_quantity integer DEFAULT 2 NOT NULL,
    pay_quantity integer DEFAULT 1 NOT NULL,
    minimum_quantity integer DEFAULT 1 NOT NULL,
    priority integer DEFAULT 0 NOT NULL,
    stackable boolean DEFAULT false NOT NULL,
    include_extras boolean DEFAULT false NOT NULL,
    availability jsonb DEFAULT '{}'::jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    CONSTRAINT catalog_promotions_buy_quantity_check CHECK (((buy_quantity >= 1) AND (buy_quantity <= 1000))),
    CONSTRAINT catalog_promotions_check CHECK (((pay_quantity >= 0) AND (pay_quantity < buy_quantity))),
    CONSTRAINT catalog_promotions_kind_check CHECK ((kind = ANY (ARRAY['two_for_one'::text, 'percent'::text, 'quantity'::text, 'special_price'::text]))),
    CONSTRAINT catalog_promotions_minimum_quantity_check CHECK (((minimum_quantity >= 1) AND (minimum_quantity <= 1000))),
    CONSTRAINT catalog_promotions_percent_check CHECK (((percent >= (0)::numeric) AND (percent <= (100)::numeric))),
    CONSTRAINT catalog_promotions_revision_check CHECK ((revision > 0)),
    CONSTRAINT catalog_promotions_special_price_check CHECK ((special_price >= (0)::numeric))
);

CREATE TABLE app.catalog_variants (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    product_id uuid NOT NULL,
    name text NOT NULL,
    code text NOT NULL,
    barcode text,
    price numeric(14,2) NOT NULL,
    active boolean DEFAULT true NOT NULL,
    availability jsonb DEFAULT '{}'::jsonb NOT NULL,
    CONSTRAINT catalog_variants_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT catalog_variants_price_check CHECK ((price >= (0)::numeric))
);

ALTER TABLE ONLY app.catalog_categories
    ADD CONSTRAINT catalog_categories_name_key UNIQUE (name);

ALTER TABLE ONLY app.catalog_categories
    ADD CONSTRAINT catalog_categories_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.catalog_combo_options
    ADD CONSTRAINT catalog_combo_options_pkey PRIMARY KEY (slot_id, product_id);

ALTER TABLE ONLY app.catalog_combo_slots
    ADD CONSTRAINT catalog_combo_slots_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.catalog_combo_tiers
    ADD CONSTRAINT catalog_combo_tiers_pkey PRIMARY KEY (slot_id, product_id, from_quantity);

ALTER TABLE ONLY app.catalog_complements
    ADD CONSTRAINT catalog_complements_name_key UNIQUE (name);

ALTER TABLE ONLY app.catalog_complements
    ADD CONSTRAINT catalog_complements_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.catalog_group_defaults
    ADD CONSTRAINT catalog_group_defaults_pkey PRIMARY KEY (product_id, group_id, option_id);

ALTER TABLE ONLY app.catalog_group_options
    ADD CONSTRAINT catalog_group_options_group_id_complement_id_portion_id_key UNIQUE NULLS NOT DISTINCT (group_id, complement_id, portion_id);

ALTER TABLE ONLY app.catalog_group_options
    ADD CONSTRAINT catalog_group_options_id_group_id_key UNIQUE (id, group_id);

ALTER TABLE ONLY app.catalog_group_options
    ADD CONSTRAINT catalog_group_options_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.catalog_ingredients
    ADD CONSTRAINT catalog_ingredients_name_key UNIQUE (name);

ALTER TABLE ONLY app.catalog_ingredients
    ADD CONSTRAINT catalog_ingredients_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.catalog_option_groups
    ADD CONSTRAINT catalog_option_groups_name_key UNIQUE (name);

ALTER TABLE ONLY app.catalog_option_groups
    ADD CONSTRAINT catalog_option_groups_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.catalog_option_tiers
    ADD CONSTRAINT catalog_option_tiers_pkey PRIMARY KEY (option_id, from_quantity);

ALTER TABLE ONLY app.catalog_portions
    ADD CONSTRAINT catalog_portions_name_key UNIQUE (name);

ALTER TABLE ONLY app.catalog_portions
    ADD CONSTRAINT catalog_portions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.catalog_price_entries
    ADD CONSTRAINT catalog_price_entries_list_id_product_id_variant_id_key UNIQUE NULLS NOT DISTINCT (list_id, product_id, variant_id);

ALTER TABLE ONLY app.catalog_price_lists
    ADD CONSTRAINT catalog_price_lists_name_key UNIQUE (name);

ALTER TABLE ONLY app.catalog_price_lists
    ADD CONSTRAINT catalog_price_lists_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.catalog_product_groups
    ADD CONSTRAINT catalog_product_groups_pkey PRIMARY KEY (product_id, group_id);

ALTER TABLE ONLY app.catalog_product_ingredients
    ADD CONSTRAINT catalog_product_ingredients_pkey PRIMARY KEY (product_id, ingredient_id);

ALTER TABLE ONLY app.catalog_products
    ADD CONSTRAINT catalog_products_barcode_key UNIQUE (barcode);

ALTER TABLE ONLY app.catalog_products
    ADD CONSTRAINT catalog_products_code_key UNIQUE (code);

ALTER TABLE ONLY app.catalog_products
    ADD CONSTRAINT catalog_products_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.catalog_promotion_categories
    ADD CONSTRAINT catalog_promotion_categories_pkey PRIMARY KEY (promotion_id, category_id);

ALTER TABLE ONLY app.catalog_promotion_lists
    ADD CONSTRAINT catalog_promotion_lists_pkey PRIMARY KEY (promotion_id, list_id);

ALTER TABLE ONLY app.catalog_promotion_products
    ADD CONSTRAINT catalog_promotion_products_pkey PRIMARY KEY (promotion_id, product_id);

ALTER TABLE ONLY app.catalog_promotions
    ADD CONSTRAINT catalog_promotions_name_key UNIQUE (name);

ALTER TABLE ONLY app.catalog_promotions
    ADD CONSTRAINT catalog_promotions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.catalog_variants
    ADD CONSTRAINT catalog_variants_barcode_key UNIQUE (barcode);

ALTER TABLE ONLY app.catalog_variants
    ADD CONSTRAINT catalog_variants_code_key UNIQUE (code);

ALTER TABLE ONLY app.catalog_variants
    ADD CONSTRAINT catalog_variants_id_product_id_key UNIQUE (id, product_id);

ALTER TABLE ONLY app.catalog_variants
    ADD CONSTRAINT catalog_variants_pkey PRIMARY KEY (id);

CREATE INDEX catalog_combo_options_product_idx ON app.catalog_combo_options USING btree (product_id);

CREATE INDEX catalog_combo_slots_combo_idx ON app.catalog_combo_slots USING btree (combo_id);

CREATE UNIQUE INDEX catalog_default_price_list_idx ON app.catalog_price_lists USING btree (is_default) WHERE is_default;

CREATE INDEX catalog_group_options_group_idx ON app.catalog_group_options USING btree (group_id);

CREATE INDEX catalog_products_active_idx ON app.catalog_products USING btree (active, archived);

CREATE INDEX catalog_products_category_idx ON app.catalog_products USING btree (category_id, sort_order, name);

CREATE INDEX catalog_products_sold_out_idx ON app.catalog_products USING btree (sold_out_until) WHERE (sold_out_at IS NOT NULL);

CREATE INDEX catalog_variants_product_idx ON app.catalog_variants USING btree (product_id);

CREATE TRIGGER catalog_categories_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_categories FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('category', 'id', 'own');

CREATE TRIGGER catalog_combo_options_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_combo_options FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('product', 'slot_id', 'child');

CREATE TRIGGER catalog_combo_slots_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_combo_slots FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('product', 'combo_id', 'child');

CREATE TRIGGER catalog_combo_tiers_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_combo_tiers FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('product', 'slot_id', 'child');

CREATE TRIGGER catalog_complements_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_complements FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('complement', 'id', 'own');

CREATE TRIGGER catalog_group_defaults_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_group_defaults FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('product', 'product_id', 'child');

CREATE TRIGGER catalog_group_options_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_group_options FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('group', 'group_id', 'child');

CREATE TRIGGER catalog_ingredients_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_ingredients FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('ingredient', 'id', 'own');

CREATE TRIGGER catalog_option_groups_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_option_groups FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('group', 'id', 'own');

CREATE TRIGGER catalog_option_tiers_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_option_tiers FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('group', 'option_id', 'child');

CREATE TRIGGER catalog_portions_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_portions FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('portion', 'id', 'own');

CREATE TRIGGER catalog_price_entries_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_price_entries FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('product', 'product_id', 'child');

CREATE TRIGGER catalog_price_lists_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_price_lists FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('price_list', 'id', 'own');

CREATE TRIGGER catalog_product_groups_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_product_groups FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('product', 'product_id', 'child');

CREATE TRIGGER catalog_product_ingredients_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_product_ingredients FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('product', 'product_id', 'child');

CREATE TRIGGER catalog_products_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_products FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('product', 'id', 'own');

CREATE TRIGGER catalog_variants_version AFTER INSERT OR DELETE OR UPDATE ON app.catalog_variants FOR EACH ROW EXECUTE FUNCTION app.catalog_record_change('product', 'product_id', 'child');

ALTER TABLE ONLY app.catalog_categories
    ADD CONSTRAINT catalog_categories_image_id_fkey FOREIGN KEY (image_id) REFERENCES app.catalog_images(id);

ALTER TABLE ONLY app.catalog_combo_options
    ADD CONSTRAINT catalog_combo_options_product_id_fkey FOREIGN KEY (product_id) REFERENCES app.catalog_products(id);

ALTER TABLE ONLY app.catalog_combo_options
    ADD CONSTRAINT catalog_combo_options_slot_id_fkey FOREIGN KEY (slot_id) REFERENCES app.catalog_combo_slots(id);

ALTER TABLE ONLY app.catalog_combo_slots
    ADD CONSTRAINT catalog_combo_slots_combo_id_fkey FOREIGN KEY (combo_id) REFERENCES app.catalog_products(id);

ALTER TABLE ONLY app.catalog_combo_slots
    ADD CONSTRAINT catalog_combo_slots_default_product_id_fkey FOREIGN KEY (default_product_id) REFERENCES app.catalog_products(id);

ALTER TABLE ONLY app.catalog_combo_tiers
    ADD CONSTRAINT catalog_combo_tiers_slot_id_product_id_fkey FOREIGN KEY (slot_id, product_id) REFERENCES app.catalog_combo_options(slot_id, product_id);

ALTER TABLE ONLY app.catalog_complements
    ADD CONSTRAINT catalog_complements_ingredient_id_fkey FOREIGN KEY (ingredient_id) REFERENCES app.catalog_ingredients(id);

ALTER TABLE ONLY app.catalog_complements
    ADD CONSTRAINT catalog_complements_product_id_fkey FOREIGN KEY (product_id) REFERENCES app.catalog_products(id);

ALTER TABLE ONLY app.catalog_group_defaults
    ADD CONSTRAINT catalog_group_defaults_option_id_group_id_fkey FOREIGN KEY (option_id, group_id) REFERENCES app.catalog_group_options(id, group_id);

ALTER TABLE ONLY app.catalog_group_defaults
    ADD CONSTRAINT catalog_group_defaults_product_id_group_id_fkey FOREIGN KEY (product_id, group_id) REFERENCES app.catalog_product_groups(product_id, group_id);

ALTER TABLE ONLY app.catalog_group_options
    ADD CONSTRAINT catalog_group_options_complement_id_fkey FOREIGN KEY (complement_id) REFERENCES app.catalog_complements(id);

ALTER TABLE ONLY app.catalog_group_options
    ADD CONSTRAINT catalog_group_options_group_id_fkey FOREIGN KEY (group_id) REFERENCES app.catalog_option_groups(id);

ALTER TABLE ONLY app.catalog_group_options
    ADD CONSTRAINT catalog_group_options_portion_id_fkey FOREIGN KEY (portion_id) REFERENCES app.catalog_portions(id);

ALTER TABLE ONLY app.catalog_option_tiers
    ADD CONSTRAINT catalog_option_tiers_option_id_fkey FOREIGN KEY (option_id) REFERENCES app.catalog_group_options(id);

ALTER TABLE ONLY app.catalog_price_entries
    ADD CONSTRAINT catalog_price_entries_list_id_fkey FOREIGN KEY (list_id) REFERENCES app.catalog_price_lists(id);

ALTER TABLE ONLY app.catalog_price_entries
    ADD CONSTRAINT catalog_price_entries_product_id_fkey FOREIGN KEY (product_id) REFERENCES app.catalog_products(id);

ALTER TABLE ONLY app.catalog_price_entries
    ADD CONSTRAINT catalog_price_entries_variant_id_product_id_fkey FOREIGN KEY (variant_id, product_id) REFERENCES app.catalog_variants(id, product_id);

ALTER TABLE ONLY app.catalog_product_groups
    ADD CONSTRAINT catalog_product_groups_group_id_fkey FOREIGN KEY (group_id) REFERENCES app.catalog_option_groups(id);

ALTER TABLE ONLY app.catalog_product_groups
    ADD CONSTRAINT catalog_product_groups_product_id_fkey FOREIGN KEY (product_id) REFERENCES app.catalog_products(id);

ALTER TABLE ONLY app.catalog_product_ingredients
    ADD CONSTRAINT catalog_product_ingredients_ingredient_id_fkey FOREIGN KEY (ingredient_id) REFERENCES app.catalog_ingredients(id);

ALTER TABLE ONLY app.catalog_product_ingredients
    ADD CONSTRAINT catalog_product_ingredients_product_id_fkey FOREIGN KEY (product_id) REFERENCES app.catalog_products(id);

ALTER TABLE ONLY app.catalog_products
    ADD CONSTRAINT catalog_products_category_id_fkey FOREIGN KEY (category_id) REFERENCES app.catalog_categories(id);

ALTER TABLE ONLY app.catalog_products
    ADD CONSTRAINT catalog_products_image_id_fkey FOREIGN KEY (image_id) REFERENCES app.catalog_images(id);

ALTER TABLE ONLY app.catalog_products
    ADD CONSTRAINT catalog_products_sold_out_by_fkey FOREIGN KEY (sold_out_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.catalog_promotion_categories
    ADD CONSTRAINT catalog_promotion_categories_category_id_fkey FOREIGN KEY (category_id) REFERENCES app.catalog_categories(id);

ALTER TABLE ONLY app.catalog_promotion_categories
    ADD CONSTRAINT catalog_promotion_categories_promotion_id_fkey FOREIGN KEY (promotion_id) REFERENCES app.catalog_promotions(id);

ALTER TABLE ONLY app.catalog_promotion_lists
    ADD CONSTRAINT catalog_promotion_lists_list_id_fkey FOREIGN KEY (list_id) REFERENCES app.catalog_price_lists(id);

ALTER TABLE ONLY app.catalog_promotion_lists
    ADD CONSTRAINT catalog_promotion_lists_promotion_id_fkey FOREIGN KEY (promotion_id) REFERENCES app.catalog_promotions(id);

ALTER TABLE ONLY app.catalog_promotion_products
    ADD CONSTRAINT catalog_promotion_products_product_id_fkey FOREIGN KEY (product_id) REFERENCES app.catalog_products(id);

ALTER TABLE ONLY app.catalog_promotion_products
    ADD CONSTRAINT catalog_promotion_products_promotion_id_fkey FOREIGN KEY (promotion_id) REFERENCES app.catalog_promotions(id);

ALTER TABLE ONLY app.catalog_variants
    ADD CONSTRAINT catalog_variants_product_id_fkey FOREIGN KEY (product_id) REFERENCES app.catalog_products(id);
```

### A.6 Usuarios, meseros y terminales

```sql
CREATE TABLE app.devices (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    secret_hash text NOT NULL,
    register_id uuid,
    keyboard_mode text DEFAULT 'auto'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    last_seen_at timestamp with time zone DEFAULT now() NOT NULL,
    revoked_at timestamp with time zone,
    home_screen text DEFAULT 'tables'::text NOT NULL,
    kitchen_all_stations boolean DEFAULT true NOT NULL,
    kitchen_sound_alert boolean DEFAULT false NOT NULL,
    kind text DEFAULT 'desktop'::text NOT NULL,
    os text DEFAULT ''::text NOT NULL,
    app_version text DEFAULT ''::text NOT NULL,
    paired_at timestamp with time zone,
    server_fingerprint text,
    print_agent_seen_at timestamp with time zone,
    local_printers_reported_at timestamp with time zone,
    idle_lock_seconds integer DEFAULT 120 NOT NULL,
    precheck_printer_id uuid,
    ready_alerts_enabled boolean DEFAULT true NOT NULL,
    ready_alerts_sound boolean DEFAULT true NOT NULL,
    ready_alerts_vibration boolean DEFAULT true NOT NULL,
    kitchen_display_text_size text DEFAULT 'normal'::text NOT NULL,
    kitchen_display_theme text DEFAULT 'dark'::text NOT NULL,
    kitchen_display_sound boolean DEFAULT true NOT NULL,
    kitchen_display_volume text DEFAULT 'medium'::text NOT NULL,
    kitchen_display_seat_released_at timestamp with time zone,
    CONSTRAINT devices_android_home_check CHECK (((kind <> 'android'::text) OR (home_screen = ANY (ARRAY['tables'::text, 'takeaway'::text])))),
    CONSTRAINT devices_app_version_check CHECK ((length(app_version) <= 40)),
    CONSTRAINT devices_home_screen_check CHECK ((home_screen = ANY (ARRAY['tables'::text, 'takeaway'::text, 'kitchen'::text, 'cash'::text]))),
    CONSTRAINT devices_idle_lock_seconds_check CHECK (((idle_lock_seconds >= 30) AND (idle_lock_seconds <= 3600))),
    CONSTRAINT devices_keyboard_mode_check CHECK ((keyboard_mode = ANY (ARRAY['auto'::text, 'always'::text, 'disabled'::text]))),
    CONSTRAINT devices_kind_check CHECK ((kind = ANY (ARRAY['desktop'::text, 'android'::text, 'kitchen'::text]))),
    CONSTRAINT devices_kitchen_display_seat_released_check CHECK (((kitchen_display_seat_released_at IS NULL) OR (kind = 'kitchen'::text))),
    CONSTRAINT devices_kitchen_display_text_size_check CHECK ((kitchen_display_text_size = ANY (ARRAY['normal'::text, 'large'::text]))),
    CONSTRAINT devices_kitchen_display_theme_check CHECK ((kitchen_display_theme = ANY (ARRAY['dark'::text, 'light'::text]))),
    CONSTRAINT devices_kitchen_display_volume_check CHECK ((kitchen_display_volume = ANY (ARRAY['low'::text, 'medium'::text, 'high'::text]))),
    CONSTRAINT devices_name_check CHECK (((length(name) >= 1) AND (length(name) <= 80))),
    CONSTRAINT devices_os_check CHECK ((length(os) <= 80)),
    CONSTRAINT devices_precheck_printer_android_check CHECK (((precheck_printer_id IS NULL) OR (kind = 'android'::text))),
    CONSTRAINT devices_server_fingerprint_check CHECK (((server_fingerprint IS NULL) OR (server_fingerprint ~ '^[0-9a-f]{64}$'::text)))
);

CREATE TABLE app.permissions (
    key text NOT NULL,
    description text NOT NULL
);

CREATE TABLE app.role_permissions (
    role_id uuid NOT NULL,
    permission_key text NOT NULL
);

CREATE TABLE app.roles (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    code text,
    name text NOT NULL,
    reserved boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT roles_name_check CHECK (((length(name) >= 1) AND (length(name) <= 80)))
);

CREATE TABLE app.user_permissions (
    user_id uuid NOT NULL,
    permission_key text NOT NULL,
    effect text NOT NULL,
    CONSTRAINT user_permissions_effect_check CHECK ((effect = ANY (ARRAY['allow'::text, 'deny'::text])))
);

CREATE TABLE app.users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    username text NOT NULL,
    display_name text NOT NULL,
    password_hash text,
    role_id uuid NOT NULL,
    support boolean DEFAULT false NOT NULL,
    active boolean DEFAULT true NOT NULL,
    initial_password boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    kitchen_all_stations boolean DEFAULT true NOT NULL,
    pin_hash text,
    pin_set_at timestamp with time zone,
    pin_version integer DEFAULT 0 NOT NULL,
    short_name text,
    badge_color text,
    CONSTRAINT users_badge_color_check CHECK (((badge_color IS NULL) OR (badge_color ~ '^#[0-9a-f]{6}$'::text))),
    CONSTRAINT users_check CHECK ((support = (username = 'sa'::text))),
    CONSTRAINT users_display_name_check CHECK (((length(display_name) >= 1) AND (length(display_name) <= 100))),
    CONSTRAINT users_pin_fields_check CHECK (((pin_hash IS NULL) = (pin_set_at IS NULL))),
    CONSTRAINT users_pin_version_check CHECK ((pin_version >= 0)),
    CONSTRAINT users_short_name_check CHECK (((short_name IS NULL) OR (((length(short_name) >= 1) AND (length(short_name) <= 20)) AND (short_name = btrim(short_name))))),
    CONSTRAINT users_username_check CHECK ((username = lower(username)))
);

ALTER TABLE ONLY app.devices
    ADD CONSTRAINT devices_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.devices
    ADD CONSTRAINT devices_secret_hash_key UNIQUE (secret_hash);

ALTER TABLE ONLY app.permissions
    ADD CONSTRAINT permissions_pkey PRIMARY KEY (key);

ALTER TABLE ONLY app.role_permissions
    ADD CONSTRAINT role_permissions_pkey PRIMARY KEY (role_id, permission_key);

ALTER TABLE ONLY app.roles
    ADD CONSTRAINT roles_code_key UNIQUE (code);

ALTER TABLE ONLY app.roles
    ADD CONSTRAINT roles_name_key UNIQUE (name);

ALTER TABLE ONLY app.roles
    ADD CONSTRAINT roles_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.user_permissions
    ADD CONSTRAINT user_permissions_pkey PRIMARY KEY (user_id, permission_key);

ALTER TABLE ONLY app.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.users
    ADD CONSTRAINT users_username_key UNIQUE (username);

CREATE INDEX devices_precheck_printer_idx ON app.devices USING btree (precheck_printer_id) WHERE (precheck_printer_id IS NOT NULL);

CREATE INDEX devices_register_idx ON app.devices USING btree (register_id);

CREATE INDEX users_role_idx ON app.users USING btree (role_id);

ALTER TABLE ONLY app.devices
    ADD CONSTRAINT devices_precheck_printer_id_fkey FOREIGN KEY (precheck_printer_id) REFERENCES app.kitchen_printers(id);

ALTER TABLE ONLY app.devices
    ADD CONSTRAINT devices_register_id_fkey FOREIGN KEY (register_id) REFERENCES app.registers(id);

ALTER TABLE ONLY app.role_permissions
    ADD CONSTRAINT role_permissions_permission_key_fkey FOREIGN KEY (permission_key) REFERENCES app.permissions(key);

ALTER TABLE ONLY app.role_permissions
    ADD CONSTRAINT role_permissions_role_id_fkey FOREIGN KEY (role_id) REFERENCES app.roles(id);

ALTER TABLE ONLY app.user_permissions
    ADD CONSTRAINT user_permissions_permission_key_fkey FOREIGN KEY (permission_key) REFERENCES app.permissions(key);

ALTER TABLE ONLY app.user_permissions
    ADD CONSTRAINT user_permissions_user_id_fkey FOREIGN KEY (user_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.users
    ADD CONSTRAINT users_role_id_fkey FOREIGN KEY (role_id) REFERENCES app.roles(id);
```

### A.7 Inventario (existencias, mínimos y consumo) y liberaciones a cocina

```sql
CREATE TABLE app.inventory_categories (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_categories_name_check CHECK ((((length(name) >= 1) AND (length(name) <= 60)) AND (name = btrim(name)))),
    CONSTRAINT inventory_categories_revision_check CHECK ((revision > 0)),
    CONSTRAINT inventory_categories_sort_order_check CHECK ((sort_order >= 0))
);

CREATE TABLE app.inventory_consumption_requests (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    seq bigint NOT NULL,
    kind text NOT NULL,
    restaurant_unit_id uuid NOT NULL,
    source_id uuid NOT NULL,
    version_id uuid NOT NULL,
    released_at timestamp with time zone NOT NULL,
    occurred_at timestamp with time zone NOT NULL,
    service_mode text NOT NULL,
    state text DEFAULT 'pending'::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    last_error text,
    next_attempt_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    processed_at timestamp with time zone,
    diagnostics jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT inventory_consumption_requests_attempts_check CHECK ((attempts >= 0)),
    CONSTRAINT inventory_consumption_requests_diagnostics_check CHECK ((jsonb_typeof(diagnostics) = 'array'::text)),
    CONSTRAINT inventory_consumption_requests_failed_check CHECK (((state <> 'failed'::text) OR ((last_error IS NOT NULL) AND (attempts > 0)))),
    CONSTRAINT inventory_consumption_requests_kind_check CHECK ((kind = ANY (ARRAY['release'::text, 'amend'::text, 'cancel'::text]))),
    CONSTRAINT inventory_consumption_requests_last_error_check CHECK (((last_error IS NULL) OR ((length(last_error) >= 1) AND (length(last_error) <= 200)))),
    CONSTRAINT inventory_consumption_requests_processed_check CHECK (((state = 'processed'::text) = (processed_at IS NOT NULL))),
    CONSTRAINT inventory_consumption_requests_service_mode_check CHECK ((service_mode = ANY (ARRAY['dine_in'::text, 'takeaway'::text]))),
    CONSTRAINT inventory_consumption_requests_state_check CHECK ((state = ANY (ARRAY['pending'::text, 'processed'::text, 'failed'::text])))
);

CREATE SEQUENCE app.inventory_consumption_requests_seq_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE app.inventory_consumption_requests_seq_seq OWNED BY app.inventory_consumption_requests.seq;

CREATE TABLE app.inventory_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    code text NOT NULL,
    barcode text,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    category_id uuid,
    base_unit_id uuid NOT NULL,
    kind text DEFAULT 'purchased'::text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    reference_cost numeric(24,10),
    min_stock numeric(20,6),
    reorder_point numeric(20,6),
    revision integer DEFAULT 1 NOT NULL,
    created_by uuid,
    updated_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_items_barcode_check CHECK (((barcode IS NULL) OR (barcode ~ '^[!-~]{1,64}$'::text))),
    CONSTRAINT inventory_items_code_check CHECK ((((length(code) >= 1) AND (length(code) <= 40)) AND (code = btrim(code)))),
    CONSTRAINT inventory_items_description_check CHECK ((length(description) <= 2000)),
    CONSTRAINT inventory_items_kind_check CHECK ((kind = ANY (ARRAY['purchased'::text, 'prepared'::text]))),
    CONSTRAINT inventory_items_min_stock_check CHECK (((min_stock IS NULL) OR (min_stock >= (0)::numeric))),
    CONSTRAINT inventory_items_name_check CHECK ((((length(name) >= 1) AND (length(name) <= 100)) AND (name = btrim(name)))),
    CONSTRAINT inventory_items_reference_cost_check CHECK (((reference_cost IS NULL) OR ((reference_cost > (0)::numeric) AND (reference_cost <= (1000000)::numeric)))),
    CONSTRAINT inventory_items_reorder_point_check CHECK (((reorder_point IS NULL) OR (reorder_point >= (0)::numeric))),
    CONSTRAINT inventory_items_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.inventory_movements (
    id uuid NOT NULL,
    seq bigint NOT NULL,
    item_id uuid NOT NULL,
    warehouse_id uuid,
    kind text NOT NULL,
    quantity numeric(20,6) NOT NULL,
    value numeric(20,6) NOT NULL,
    unit_cost numeric(24,10),
    cost_basis text NOT NULL,
    cost_pending boolean DEFAULT false NOT NULL,
    occurred_at timestamp with time zone NOT NULL,
    recorded_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    source_kind text NOT NULL,
    source_id uuid,
    source_line integer,
    restaurant_unit_id uuid,
    related_movement_id uuid,
    reason text,
    actor_id uuid,
    process text,
    operation_id uuid,
    entry_key text NOT NULL,
    stock_after numeric(20,6),
    valuation_quantity_after numeric(20,6) NOT NULL,
    valuation_value_after numeric(20,6) NOT NULL,
    CONSTRAINT inventory_movements_cost_basis_check CHECK ((cost_basis = ANY (ARRAY['average'::text, 'reference'::text, 'configured'::text, 'pending'::text, 'document'::text, 'original'::text, 'provisional'::text, 'difference'::text]))),
    CONSTRAINT inventory_movements_entry_key_check CHECK (((length(entry_key) >= 1) AND (length(entry_key) <= 200))),
    CONSTRAINT inventory_movements_kind_check CHECK ((kind = ANY (ARRAY['initial'::text, 'receipt'::text, 'consumption'::text, 'consumption_reversal'::text, 'waste'::text, 'adjustment_in'::text, 'adjustment_out'::text, 'transfer_out'::text, 'transfer_in'::text, 'supplier_return'::text, 'production_in'::text, 'production_out'::text, 'count_in'::text, 'count_out'::text, 'cost_adjustment'::text]))),
    CONSTRAINT inventory_movements_pending_check CHECK (((cost_basis <> 'pending'::text) OR cost_pending)),
    CONSTRAINT inventory_movements_process_check CHECK (((process IS NULL) OR (process ~ '^[a-z][a-z_]{1,39}$'::text))),
    CONSTRAINT inventory_movements_reason_check CHECK (((reason IS NULL) OR ((length(reason) >= 1) AND (length(reason) <= 500)))),
    CONSTRAINT inventory_movements_responsible_check CHECK ((((actor_id IS NOT NULL) AND (process IS NULL)) OR ((actor_id IS NULL) AND (process IS NOT NULL)))),
    CONSTRAINT inventory_movements_shape_check CHECK ((((kind = 'cost_adjustment'::text) AND (warehouse_id IS NULL) AND (quantity = (0)::numeric) AND (stock_after IS NULL) AND (unit_cost IS NULL)) OR ((kind <> 'cost_adjustment'::text) AND (warehouse_id IS NOT NULL) AND (quantity <> (0)::numeric) AND (stock_after IS NOT NULL)))),
    CONSTRAINT inventory_movements_sign_check CHECK (((kind = 'cost_adjustment'::text) OR ((kind = ANY (ARRAY['initial'::text, 'receipt'::text, 'consumption_reversal'::text, 'adjustment_in'::text, 'transfer_in'::text, 'production_in'::text, 'count_in'::text])) AND (quantity > (0)::numeric)) OR ((kind = ANY (ARRAY['consumption'::text, 'waste'::text, 'adjustment_out'::text, 'transfer_out'::text, 'supplier_return'::text, 'production_out'::text, 'count_out'::text])) AND (quantity < (0)::numeric)))),
    CONSTRAINT inventory_movements_source_kind_check CHECK ((source_kind ~ '^[a-z][a-z_]{1,39}$'::text)),
    CONSTRAINT inventory_movements_source_line_check CHECK (((source_line IS NULL) OR (source_line > 0))),
    CONSTRAINT inventory_movements_unit_cost_check CHECK (((unit_cost IS NULL) OR (unit_cost >= (0)::numeric)))
);

CREATE SEQUENCE app.inventory_movements_seq_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE app.inventory_movements_seq_seq OWNED BY app.inventory_movements.seq;

CREATE TABLE app.inventory_presentations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    item_id uuid NOT NULL,
    name text NOT NULL,
    base_quantity numeric(20,6) NOT NULL,
    barcode text,
    active boolean DEFAULT true NOT NULL,
    purchase_default boolean DEFAULT false NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_presentations_barcode_check CHECK (((barcode IS NULL) OR (barcode ~ '^[!-~]{1,64}$'::text))),
    CONSTRAINT inventory_presentations_base_quantity_check CHECK (((base_quantity > (0)::numeric) AND (base_quantity <= (1000000000)::numeric))),
    CONSTRAINT inventory_presentations_default_active_check CHECK (((NOT purchase_default) OR active)),
    CONSTRAINT inventory_presentations_name_check CHECK ((((length(name) >= 1) AND (length(name) <= 60)) AND (name = btrim(name)))),
    CONSTRAINT inventory_presentations_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.inventory_settings (
    singleton boolean DEFAULT true NOT NULL,
    purchase_tax_in_cost boolean DEFAULT true NOT NULL,
    operating_day_cutoff time without time zone DEFAULT '05:00:00'::time without time zone NOT NULL,
    warn_products_without_recipe boolean DEFAULT true NOT NULL,
    count_frequency text DEFAULT 'none'::text NOT NULL,
    count_interval_days integer,
    revision integer DEFAULT 1 NOT NULL,
    updated_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_settings_count_frequency_check CHECK ((count_frequency = ANY (ARRAY['none'::text, 'daily'::text, 'weekly'::text, 'monthly'::text, 'custom'::text]))),
    CONSTRAINT inventory_settings_count_interval_check CHECK ((((count_frequency = 'custom'::text) AND (count_interval_days IS NOT NULL) AND ((count_interval_days >= 1) AND (count_interval_days <= 365))) OR ((count_frequency <> 'custom'::text) AND (count_interval_days IS NULL)))),
    CONSTRAINT inventory_settings_revision_check CHECK ((revision > 0)),
    CONSTRAINT inventory_settings_singleton_check CHECK (singleton)
);

CREATE TABLE app.inventory_station_warehouses (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    seq bigint NOT NULL,
    station_id uuid NOT NULL,
    warehouse_id uuid,
    effective_from timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    actor_id uuid NOT NULL,
    operation_id uuid
);

CREATE SEQUENCE app.inventory_station_warehouses_seq_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE app.inventory_station_warehouses_seq_seq OWNED BY app.inventory_station_warehouses.seq;

CREATE TABLE app.inventory_stock (
    item_id uuid NOT NULL,
    warehouse_id uuid NOT NULL,
    quantity numeric(20,6) DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.inventory_stock_levels (
    item_id uuid NOT NULL,
    warehouse_id uuid NOT NULL,
    min_stock numeric(20,6),
    reorder_point numeric(20,6),
    revision integer DEFAULT 1 NOT NULL,
    updated_by uuid NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_stock_levels_min_stock_check CHECK (((min_stock IS NULL) OR ((min_stock >= (0)::numeric) AND (min_stock <= (1000000000)::numeric)))),
    CONSTRAINT inventory_stock_levels_reorder_point_check CHECK (((reorder_point IS NULL) OR ((reorder_point >= (0)::numeric) AND (reorder_point <= (1000000000)::numeric)))),
    CONSTRAINT inventory_stock_levels_revision_check CHECK ((revision > 0)),
    CONSTRAINT inventory_stock_levels_values_check CHECK (((min_stock IS NOT NULL) OR (reorder_point IS NOT NULL)))
);

CREATE TABLE app.inventory_unit_consumptions (
    restaurant_unit_id uuid NOT NULL,
    release_request_id uuid NOT NULL,
    last_request_id uuid NOT NULL,
    last_version_id uuid NOT NULL,
    released_at timestamp with time zone NOT NULL,
    service_mode text NOT NULL,
    state text DEFAULT 'consumed'::text NOT NULL,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    updated_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT inventory_unit_consumptions_service_mode_check CHECK ((service_mode = ANY (ARRAY['dine_in'::text, 'takeaway'::text]))),
    CONSTRAINT inventory_unit_consumptions_state_check CHECK ((state = ANY (ARRAY['consumed'::text, 'reversed'::text])))
);

CREATE TABLE app.inventory_units (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    dimension text NOT NULL,
    factor numeric(24,10) NOT NULL,
    system boolean DEFAULT false NOT NULL,
    active boolean DEFAULT true NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_units_code_check CHECK ((code ~ '^[a-z][a-z0-9_]{0,15}$'::text)),
    CONSTRAINT inventory_units_dimension_check CHECK ((dimension = ANY (ARRAY['mass'::text, 'volume'::text, 'count'::text, 'portion'::text]))),
    CONSTRAINT inventory_units_factor_check CHECK (((factor > (0)::numeric) AND (factor <= (1000000)::numeric))),
    CONSTRAINT inventory_units_name_check CHECK ((((length(name) >= 1) AND (length(name) <= 40)) AND (name = btrim(name)))),
    CONSTRAINT inventory_units_revision_check CHECK ((revision > 0)),
    CONSTRAINT inventory_units_system_active_check CHECK (((NOT system) OR active))
);

CREATE TABLE app.inventory_valuations (
    item_id uuid NOT NULL,
    quantity numeric(20,6) DEFAULT 0 NOT NULL,
    value numeric(20,6) DEFAULT 0 NOT NULL,
    last_valid_cost numeric(24,10),
    pending_cost_quantity numeric(20,6) DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_valuations_last_valid_cost_check CHECK (((last_valid_cost IS NULL) OR (last_valid_cost > (0)::numeric))),
    CONSTRAINT inventory_valuations_pending_cost_quantity_check CHECK ((pending_cost_quantity >= (0)::numeric)),
    CONSTRAINT inventory_valuations_zero_check CHECK (((quantity <> (0)::numeric) OR (value = (0)::numeric)))
);

CREATE TABLE app.inventory_warehouses (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT inventory_warehouses_default_active_check CHECK (((NOT is_default) OR active)),
    CONSTRAINT inventory_warehouses_description_check CHECK ((length(description) <= 500)),
    CONSTRAINT inventory_warehouses_name_check CHECK ((((length(name) >= 1) AND (length(name) <= 60)) AND (name = btrim(name)))),
    CONSTRAINT inventory_warehouses_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.kitchen_unit_releases (
    unit_id uuid NOT NULL,
    release_id uuid NOT NULL,
    version_id uuid NOT NULL,
    released_at timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY app.inventory_consumption_requests ALTER COLUMN seq SET DEFAULT nextval('app.inventory_consumption_requests_seq_seq'::regclass);

ALTER TABLE ONLY app.inventory_movements ALTER COLUMN seq SET DEFAULT nextval('app.inventory_movements_seq_seq'::regclass);

ALTER TABLE ONLY app.inventory_station_warehouses ALTER COLUMN seq SET DEFAULT nextval('app.inventory_station_warehouses_seq_seq'::regclass);

ALTER TABLE ONLY app.inventory_categories
    ADD CONSTRAINT inventory_categories_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.inventory_consumption_requests
    ADD CONSTRAINT inventory_consumption_requests_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.inventory_consumption_requests
    ADD CONSTRAINT inventory_consumption_requests_seq_key UNIQUE (seq);

ALTER TABLE ONLY app.inventory_consumption_requests
    ADD CONSTRAINT inventory_consumption_requests_source_key UNIQUE (kind, restaurant_unit_id, source_id);

ALTER TABLE ONLY app.inventory_items
    ADD CONSTRAINT inventory_items_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.inventory_movements
    ADD CONSTRAINT inventory_movements_entry_key_key UNIQUE (entry_key);

ALTER TABLE ONLY app.inventory_movements
    ADD CONSTRAINT inventory_movements_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.inventory_movements
    ADD CONSTRAINT inventory_movements_seq_key UNIQUE (seq);

ALTER TABLE ONLY app.inventory_presentations
    ADD CONSTRAINT inventory_presentations_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.inventory_settings
    ADD CONSTRAINT inventory_settings_pkey PRIMARY KEY (singleton);

ALTER TABLE ONLY app.inventory_station_warehouses
    ADD CONSTRAINT inventory_station_warehouses_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.inventory_station_warehouses
    ADD CONSTRAINT inventory_station_warehouses_seq_key UNIQUE (seq);

ALTER TABLE ONLY app.inventory_stock_levels
    ADD CONSTRAINT inventory_stock_levels_pkey PRIMARY KEY (item_id, warehouse_id);

ALTER TABLE ONLY app.inventory_stock
    ADD CONSTRAINT inventory_stock_pkey PRIMARY KEY (item_id, warehouse_id);

ALTER TABLE ONLY app.inventory_unit_consumptions
    ADD CONSTRAINT inventory_unit_consumptions_pkey PRIMARY KEY (restaurant_unit_id);

ALTER TABLE ONLY app.inventory_unit_consumptions
    ADD CONSTRAINT inventory_unit_consumptions_release_request_key UNIQUE (release_request_id);

ALTER TABLE ONLY app.inventory_units
    ADD CONSTRAINT inventory_units_code_key UNIQUE (code);

ALTER TABLE ONLY app.inventory_units
    ADD CONSTRAINT inventory_units_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.inventory_valuations
    ADD CONSTRAINT inventory_valuations_pkey PRIMARY KEY (item_id);

ALTER TABLE ONLY app.inventory_warehouses
    ADD CONSTRAINT inventory_warehouses_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.kitchen_unit_releases
    ADD CONSTRAINT kitchen_unit_releases_pkey PRIMARY KEY (unit_id);

CREATE UNIQUE INDEX inventory_categories_name_key ON app.inventory_categories USING btree (lower(name));

CREATE INDEX inventory_consumption_requests_pending_idx ON app.inventory_consumption_requests USING btree (next_attempt_at, seq) WHERE (state <> 'processed'::text);

CREATE INDEX inventory_consumption_requests_unit_idx ON app.inventory_consumption_requests USING btree (restaurant_unit_id, seq);

CREATE UNIQUE INDEX inventory_items_barcode_key ON app.inventory_items USING btree (barcode) WHERE (barcode IS NOT NULL);

CREATE INDEX inventory_items_category_idx ON app.inventory_items USING btree (category_id) WHERE (category_id IS NOT NULL);

CREATE UNIQUE INDEX inventory_items_code_key ON app.inventory_items USING btree (lower(code));

CREATE UNIQUE INDEX inventory_items_name_key ON app.inventory_items USING btree (lower(name));

CREATE INDEX inventory_movements_item_warehouse_idx ON app.inventory_movements USING btree (item_id, warehouse_id, occurred_at);

CREATE INDEX inventory_movements_occurred_idx ON app.inventory_movements USING btree (occurred_at, seq);

CREATE INDEX inventory_movements_recorded_idx ON app.inventory_movements USING btree (recorded_at);

CREATE INDEX inventory_movements_source_idx ON app.inventory_movements USING btree (source_kind, source_id);

CREATE INDEX inventory_movements_unit_idx ON app.inventory_movements USING btree (restaurant_unit_id) WHERE (restaurant_unit_id IS NOT NULL);

CREATE UNIQUE INDEX inventory_presentations_barcode_key ON app.inventory_presentations USING btree (barcode) WHERE (barcode IS NOT NULL);

CREATE UNIQUE INDEX inventory_presentations_default_key ON app.inventory_presentations USING btree (item_id) WHERE purchase_default;

CREATE UNIQUE INDEX inventory_presentations_name_key ON app.inventory_presentations USING btree (item_id, lower(name));

CREATE INDEX inventory_station_warehouses_station_idx ON app.inventory_station_warehouses USING btree (station_id, effective_from DESC, seq DESC);

CREATE INDEX inventory_stock_levels_warehouse_idx ON app.inventory_stock_levels USING btree (warehouse_id);

CREATE INDEX inventory_stock_warehouse_idx ON app.inventory_stock USING btree (warehouse_id);

CREATE UNIQUE INDEX inventory_units_name_key ON app.inventory_units USING btree (lower(name));

CREATE UNIQUE INDEX inventory_warehouses_default_key ON app.inventory_warehouses USING btree (is_default) WHERE is_default;

CREATE UNIQUE INDEX inventory_warehouses_name_key ON app.inventory_warehouses USING btree (lower(name));

CREATE INDEX kitchen_unit_releases_released_idx ON app.kitchen_unit_releases USING btree (released_at);

CREATE TRIGGER inventory_movements_insert_only BEFORE DELETE OR UPDATE ON app.inventory_movements FOR EACH ROW EXECUTE FUNCTION app.inventory_reject_mutation();

CREATE TRIGGER inventory_movements_no_truncate BEFORE TRUNCATE ON app.inventory_movements FOR EACH STATEMENT EXECUTE FUNCTION app.inventory_reject_mutation();

CREATE TRIGGER inventory_station_warehouses_insert_only BEFORE DELETE OR UPDATE ON app.inventory_station_warehouses FOR EACH ROW EXECUTE FUNCTION app.inventory_reject_mutation();

CREATE TRIGGER inventory_station_warehouses_no_truncate BEFORE TRUNCATE ON app.inventory_station_warehouses FOR EACH STATEMENT EXECUTE FUNCTION app.inventory_reject_mutation();

ALTER TABLE ONLY app.inventory_consumption_requests
    ADD CONSTRAINT inventory_consumption_requests_restaurant_unit_id_fkey FOREIGN KEY (restaurant_unit_id) REFERENCES app.restaurant_item_units(id);

ALTER TABLE ONLY app.inventory_consumption_requests
    ADD CONSTRAINT inventory_consumption_requests_version_id_fkey FOREIGN KEY (version_id) REFERENCES app.restaurant_item_versions(id);

ALTER TABLE ONLY app.inventory_items
    ADD CONSTRAINT inventory_items_base_unit_id_fkey FOREIGN KEY (base_unit_id) REFERENCES app.inventory_units(id);

ALTER TABLE ONLY app.inventory_items
    ADD CONSTRAINT inventory_items_category_id_fkey FOREIGN KEY (category_id) REFERENCES app.inventory_categories(id);

ALTER TABLE ONLY app.inventory_items
    ADD CONSTRAINT inventory_items_created_by_fkey FOREIGN KEY (created_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.inventory_items
    ADD CONSTRAINT inventory_items_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.inventory_movements
    ADD CONSTRAINT inventory_movements_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.inventory_movements
    ADD CONSTRAINT inventory_movements_item_id_fkey FOREIGN KEY (item_id) REFERENCES app.inventory_items(id);

ALTER TABLE ONLY app.inventory_movements
    ADD CONSTRAINT inventory_movements_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.inventory_movements
    ADD CONSTRAINT inventory_movements_related_movement_id_fkey FOREIGN KEY (related_movement_id) REFERENCES app.inventory_movements(id);

ALTER TABLE ONLY app.inventory_movements
    ADD CONSTRAINT inventory_movements_restaurant_unit_id_fkey FOREIGN KEY (restaurant_unit_id) REFERENCES app.restaurant_item_units(id);

ALTER TABLE ONLY app.inventory_movements
    ADD CONSTRAINT inventory_movements_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES app.inventory_warehouses(id);

ALTER TABLE ONLY app.inventory_presentations
    ADD CONSTRAINT inventory_presentations_item_id_fkey FOREIGN KEY (item_id) REFERENCES app.inventory_items(id);

ALTER TABLE ONLY app.inventory_settings
    ADD CONSTRAINT inventory_settings_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.inventory_station_warehouses
    ADD CONSTRAINT inventory_station_warehouses_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.inventory_station_warehouses
    ADD CONSTRAINT inventory_station_warehouses_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.inventory_station_warehouses
    ADD CONSTRAINT inventory_station_warehouses_station_id_fkey FOREIGN KEY (station_id) REFERENCES app.kitchen_stations(id);

ALTER TABLE ONLY app.inventory_station_warehouses
    ADD CONSTRAINT inventory_station_warehouses_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES app.inventory_warehouses(id);

ALTER TABLE ONLY app.inventory_stock
    ADD CONSTRAINT inventory_stock_item_id_fkey FOREIGN KEY (item_id) REFERENCES app.inventory_items(id);

ALTER TABLE ONLY app.inventory_stock_levels
    ADD CONSTRAINT inventory_stock_levels_item_id_fkey FOREIGN KEY (item_id) REFERENCES app.inventory_items(id);

ALTER TABLE ONLY app.inventory_stock_levels
    ADD CONSTRAINT inventory_stock_levels_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.inventory_stock_levels
    ADD CONSTRAINT inventory_stock_levels_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES app.inventory_warehouses(id);

ALTER TABLE ONLY app.inventory_stock
    ADD CONSTRAINT inventory_stock_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES app.inventory_warehouses(id);

ALTER TABLE ONLY app.inventory_unit_consumptions
    ADD CONSTRAINT inventory_unit_consumptions_last_request_id_fkey FOREIGN KEY (last_request_id) REFERENCES app.inventory_consumption_requests(id);

ALTER TABLE ONLY app.inventory_unit_consumptions
    ADD CONSTRAINT inventory_unit_consumptions_last_version_id_fkey FOREIGN KEY (last_version_id) REFERENCES app.restaurant_item_versions(id);

ALTER TABLE ONLY app.inventory_unit_consumptions
    ADD CONSTRAINT inventory_unit_consumptions_release_request_id_fkey FOREIGN KEY (release_request_id) REFERENCES app.inventory_consumption_requests(id);

ALTER TABLE ONLY app.inventory_unit_consumptions
    ADD CONSTRAINT inventory_unit_consumptions_restaurant_unit_id_fkey FOREIGN KEY (restaurant_unit_id) REFERENCES app.restaurant_item_units(id);

ALTER TABLE ONLY app.inventory_valuations
    ADD CONSTRAINT inventory_valuations_item_id_fkey FOREIGN KEY (item_id) REFERENCES app.inventory_items(id);

ALTER TABLE ONLY app.kitchen_unit_releases
    ADD CONSTRAINT kitchen_unit_releases_release_id_fkey FOREIGN KEY (release_id) REFERENCES app.kitchen_releases(id);

ALTER TABLE ONLY app.kitchen_unit_releases
    ADD CONSTRAINT kitchen_unit_releases_unit_id_fkey FOREIGN KEY (unit_id) REFERENCES app.restaurant_item_units(id);

ALTER TABLE ONLY app.kitchen_unit_releases
    ADD CONSTRAINT kitchen_unit_releases_version_id_fkey FOREIGN KEY (version_id) REFERENCES app.restaurant_item_versions(id);
```

### A.8 Reconocimiento de ventas

```sql
CREATE TABLE app.sales_recognitions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    sequence bigint NOT NULL,
    closing_id uuid NOT NULL,
    recognition_kind text NOT NULL,
    recognized_at timestamp with time zone NOT NULL,
    account_id uuid NOT NULL,
    account_folio bigint NOT NULL,
    mode text NOT NULL,
    origin text NOT NULL,
    table_id uuid,
    table_name text,
    area_id uuid,
    area_name text,
    responsible_user_id uuid,
    shift_id uuid,
    register_id uuid,
    actor_id uuid,
    device_id uuid,
    operation_id uuid,
    source_kind text NOT NULL,
    unit_id uuid,
    adjustment_id uuid,
    version_id uuid,
    order_id uuid,
    product_id uuid,
    product_name text,
    product_code text,
    product_kind text,
    variant_id uuid,
    variant_name text,
    category_id uuid,
    category_name text,
    price_list_id uuid,
    price_list_name text,
    adjustment_kind text,
    adjustment_scope text,
    is_courtesy boolean DEFAULT false NOT NULL,
    reason_id uuid,
    reason_name text,
    concept text,
    adjustment_actor_id uuid,
    adjustment_authorized_by uuid,
    adjustment_created_at timestamp with time zone,
    tax_rate integer NOT NULL,
    quantity integer NOT NULL,
    gross numeric(18,2) NOT NULL,
    promotion numeric(18,2) NOT NULL,
    discount numeric(18,2) NOT NULL,
    courtesy numeric(18,2) NOT NULL,
    charge numeric(18,2) NOT NULL,
    net numeric(18,2) NOT NULL,
    base numeric(18,2) NOT NULL,
    tax numeric(18,2) NOT NULL,
    recorded_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    table_union_id uuid,
    table_union_name text,
    table_union_tables jsonb,
    CONSTRAINT sales_recognitions_adjustment_kind_check CHECK (((adjustment_kind IS NULL) OR (adjustment_kind = ANY (ARRAY['discount'::text, 'charge'::text])))),
    CONSTRAINT sales_recognitions_adjustment_scope_check CHECK (((adjustment_scope IS NULL) OR (adjustment_scope = ANY (ARRAY['account'::text, 'items'::text])))),
    CONSTRAINT sales_recognitions_courtesy_check CHECK ((is_courtesy OR (courtesy = (0)::numeric))),
    CONSTRAINT sales_recognitions_kind_check CHECK ((recognition_kind = ANY (ARRAY['initial'::text, 'resettlement'::text, 'backfill'::text]))),
    CONSTRAINT sales_recognitions_mode_check CHECK ((mode = ANY (ARRAY['dine_in'::text, 'takeaway'::text]))),
    CONSTRAINT sales_recognitions_net_check CHECK ((net = ((((gross - promotion) - discount) - courtesy) + charge))),
    CONSTRAINT sales_recognitions_source_check CHECK ((((source_kind = 'unit'::text) AND (unit_id IS NOT NULL) AND (adjustment_id IS NULL) AND (adjustment_kind IS NULL) AND (NOT is_courtesy)) OR ((source_kind = 'allocation'::text) AND (unit_id IS NOT NULL) AND (adjustment_id IS NOT NULL) AND (adjustment_kind IS NOT NULL) AND (adjustment_kind = 'discount'::text) AND (adjustment_scope IS NOT NULL) AND (adjustment_scope = 'items'::text) AND (quantity = 0) AND (gross = (0)::numeric) AND (promotion = (0)::numeric) AND (charge = (0)::numeric)) OR ((source_kind = 'adjustment'::text) AND (unit_id IS NULL) AND (adjustment_id IS NOT NULL) AND (adjustment_kind IS NOT NULL) AND (adjustment_scope IS NOT NULL) AND (adjustment_scope = 'account'::text) AND (quantity = 0) AND (gross = (0)::numeric) AND (promotion = (0)::numeric)))),
    CONSTRAINT sales_recognitions_source_kind_check CHECK ((source_kind = ANY (ARRAY['unit'::text, 'allocation'::text, 'adjustment'::text]))),
    CONSTRAINT sales_recognitions_tax_check CHECK ((net = (base + tax))),
    CONSTRAINT sales_recognitions_tax_rate_check CHECK ((tax_rate = ANY (ARRAY[0, 8, 16])))
);

ALTER TABLE app.sales_recognitions ALTER COLUMN sequence ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME app.sales_recognitions_sequence_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_sequence_key UNIQUE (sequence);

CREATE INDEX sales_recognitions_account_idx ON app.sales_recognitions USING btree (account_id, sequence);

CREATE INDEX sales_recognitions_adjustment_idx ON app.sales_recognitions USING btree (adjustment_id) WHERE (adjustment_id IS NOT NULL);

CREATE INDEX sales_recognitions_recognized_idx ON app.sales_recognitions USING btree (recognized_at, sequence);

CREATE INDEX sales_recognitions_shift_idx ON app.sales_recognitions USING btree (shift_id, recognized_at) WHERE (shift_id IS NOT NULL);

CREATE INDEX sales_recognitions_unit_idx ON app.sales_recognitions USING btree (unit_id) WHERE (unit_id IS NOT NULL);

CREATE TRIGGER sales_recognitions_insert_only BEFORE DELETE OR UPDATE ON app.sales_recognitions FOR EACH ROW EXECUTE FUNCTION app.sales_recognitions_reject_mutation();

CREATE TRIGGER sales_recognitions_no_truncate BEFORE TRUNCATE ON app.sales_recognitions FOR EACH STATEMENT EXECUTE FUNCTION app.sales_recognitions_reject_mutation();

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_account_id_fkey FOREIGN KEY (account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_adjustment_actor_id_fkey FOREIGN KEY (adjustment_actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_adjustment_authorized_by_fkey FOREIGN KEY (adjustment_authorized_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_adjustment_id_fkey FOREIGN KEY (adjustment_id) REFERENCES app.account_adjustments(id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_order_id_fkey FOREIGN KEY (order_id) REFERENCES app.restaurant_orders(id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_register_id_fkey FOREIGN KEY (register_id) REFERENCES app.registers(id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_responsible_user_id_fkey FOREIGN KEY (responsible_user_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_shift_id_fkey FOREIGN KEY (shift_id) REFERENCES app.cash_shifts(id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_unit_id_fkey FOREIGN KEY (unit_id) REFERENCES app.restaurant_item_units(id);

ALTER TABLE ONLY app.sales_recognitions
    ADD CONSTRAINT sales_recognitions_version_id_fkey FOREIGN KEY (version_id) REFERENCES app.restaurant_item_versions(id);
```

### A.9 Historial del sistema anterior (todas las legacy_*)

```sql
CREATE TABLE app.legacy_cancellations (
    batch_id uuid NOT NULL,
    legacy_id integer NOT NULL,
    legacy_sale_id integer NOT NULL,
    legacy_authorized_by integer,
    authorized_user_id uuid,
    authorized_name text,
    cancelled_at timestamp with time zone NOT NULL
);

CREATE TABLE app.legacy_cash_expenses (
    batch_id uuid NOT NULL,
    "position" integer NOT NULL,
    legacy_shift_id integer,
    amount numeric(19,4) NOT NULL,
    spent_at timestamp with time zone,
    legacy_authorized_by integer,
    authorized_user_id uuid,
    authorized_name text,
    flags text[] DEFAULT '{}'::text[] NOT NULL
);

CREATE TABLE app.legacy_cash_shifts (
    batch_id uuid NOT NULL,
    legacy_id integer NOT NULL,
    legacy_register_id integer,
    register_name text,
    legacy_cashier_id integer,
    cashier_user_id uuid,
    cashier_name text,
    status text NOT NULL,
    legacy_status text,
    opening_cash numeric(19,4),
    closing_cash numeric(19,4),
    sales_amount numeric(19,4),
    withdrawals_amount numeric(19,4),
    difference numeric(19,4),
    legacy_authorized_by integer,
    authorized_user_id uuid,
    authorized_name text,
    opened_at timestamp with time zone,
    closed_at timestamp with time zone,
    flags text[] DEFAULT '{}'::text[] NOT NULL,
    CONSTRAINT legacy_cash_shifts_status_check CHECK ((status = ANY (ARRAY['open'::text, 'closed'::text, 'unknown'::text])))
);

CREATE TABLE app.legacy_cash_withdrawals (
    batch_id uuid NOT NULL,
    legacy_id integer NOT NULL,
    legacy_shift_id integer,
    amount numeric(19,4) NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    withdrawn_at timestamp with time zone,
    legacy_authorized_by integer,
    authorized_user_id uuid,
    authorized_name text,
    flags text[] DEFAULT '{}'::text[] NOT NULL
);

CREATE TABLE app.legacy_discounts (
    batch_id uuid NOT NULL,
    "position" integer NOT NULL,
    legacy_sale_id integer NOT NULL,
    legacy_type_id integer,
    type_name text,
    description text DEFAULT ''::text NOT NULL,
    amount numeric(19,4) NOT NULL,
    flags text[] DEFAULT '{}'::text[] NOT NULL
);

CREATE TABLE app.legacy_id_map (
    batch_id uuid NOT NULL,
    entity text NOT NULL,
    legacy_key text NOT NULL,
    new_id uuid NOT NULL,
    state text DEFAULT 'active'::text NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    CONSTRAINT legacy_id_map_entity_check CHECK ((entity = ANY (ARRAY['category'::text, 'product'::text, 'complement'::text, 'option_group'::text, 'group_option'::text, 'area'::text, 'table'::text, 'user'::text]))),
    CONSTRAINT legacy_id_map_legacy_key_check CHECK (((length(legacy_key) >= 1) AND (length(legacy_key) <= 400))),
    CONSTRAINT legacy_id_map_state_check CHECK ((state = ANY (ARRAY['active'::text, 'retired'::text])))
);

CREATE TABLE app.legacy_import_batches (
    id uuid NOT NULL,
    seq bigint NOT NULL,
    status text NOT NULL,
    run_id uuid,
    package_fingerprint text NOT NULL,
    package_sha256 text,
    package_bytes bigint,
    format_version integer NOT NULL,
    package_created_at timestamp with time zone,
    package_tool text DEFAULT ''::text NOT NULL,
    package_product_version text DEFAULT ''::text NOT NULL,
    backup_taken_at timestamp with time zone,
    source jsonb DEFAULT '{}'::jsonb NOT NULL,
    timezone text NOT NULL,
    imported_by uuid,
    imported_by_username text DEFAULT ''::text NOT NULL,
    imported_device uuid,
    started_at timestamp with time zone NOT NULL,
    completed_at timestamp with time zone,
    replaced_at timestamp with time zone,
    replaced_by uuid,
    sales_first_at timestamp with time zone,
    sales_last_at timestamp with time zone,
    counts jsonb DEFAULT '{}'::jsonb NOT NULL,
    validation jsonb,
    report jsonb,
    has_differences boolean DEFAULT false NOT NULL,
    CONSTRAINT legacy_import_batches_fingerprint_check CHECK ((package_fingerprint ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT legacy_import_batches_sha256_check CHECK ((package_sha256 ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT legacy_import_batches_status_check CHECK ((status = ANY (ARRAY['importing'::text, 'completed'::text, 'replaced'::text]))),
    CONSTRAINT legacy_import_batches_status_fields_check CHECK ((((status = 'importing'::text) AND (completed_at IS NULL) AND (replaced_at IS NULL)) OR ((status = 'completed'::text) AND (completed_at IS NOT NULL) AND (validation IS NOT NULL) AND (replaced_at IS NULL)) OR ((status = 'replaced'::text) AND (completed_at IS NOT NULL) AND (replaced_at IS NOT NULL))))
);

ALTER TABLE app.legacy_import_batches ALTER COLUMN seq ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME app.legacy_import_batches_seq_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE app.legacy_import_runs (
    id uuid NOT NULL,
    seq bigint NOT NULL,
    kind text NOT NULL,
    status text NOT NULL,
    phase text DEFAULT 'queued'::text NOT NULL,
    progress jsonb DEFAULT '{}'::jsonb NOT NULL,
    upload_id uuid NOT NULL,
    package_sha256 text NOT NULL,
    package_bytes bigint NOT NULL,
    analysis_run_id uuid,
    replace_batch_id uuid,
    batch_id uuid,
    backup_run_id uuid,
    backup_file text,
    requested_by uuid NOT NULL,
    requested_device uuid NOT NULL,
    summary jsonb,
    error_code text,
    error_message text,
    with_differences boolean DEFAULT false NOT NULL,
    timings jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT legacy_import_runs_bytes_check CHECK ((package_bytes > 0)),
    CONSTRAINT legacy_import_runs_import_fields_check CHECK (((kind = 'import'::text) OR ((analysis_run_id IS NULL) AND (replace_batch_id IS NULL) AND (batch_id IS NULL) AND (backup_run_id IS NULL)))),
    CONSTRAINT legacy_import_runs_kind_check CHECK ((kind = ANY (ARRAY['analyze'::text, 'import'::text]))),
    CONSTRAINT legacy_import_runs_sha256_check CHECK ((package_sha256 ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT legacy_import_runs_status_check CHECK ((status = ANY (ARRAY['queued'::text, 'running'::text, 'succeeded'::text, 'failed'::text, 'interrupted'::text]))),
    CONSTRAINT legacy_import_runs_status_fields_check CHECK ((((status = 'queued'::text) AND (started_at IS NULL) AND (finished_at IS NULL) AND (error_code IS NULL)) OR ((status = 'running'::text) AND (started_at IS NOT NULL) AND (finished_at IS NULL) AND (error_code IS NULL)) OR ((status = 'succeeded'::text) AND (finished_at IS NOT NULL) AND (error_code IS NULL) AND (summary IS NOT NULL)) OR ((status = ANY (ARRAY['failed'::text, 'interrupted'::text])) AND (finished_at IS NOT NULL) AND (error_code IS NOT NULL))))
);

ALTER TABLE app.legacy_import_runs ALTER COLUMN seq ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME app.legacy_import_runs_seq_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE app.legacy_line_complements (
    batch_id uuid NOT NULL,
    "position" integer NOT NULL,
    legacy_line_id integer NOT NULL,
    legacy_sale_id integer,
    legacy_complement_id integer NOT NULL,
    complement_id uuid,
    complement_name text NOT NULL,
    included numeric(19,3),
    requested numeric(19,3),
    subtotal numeric(19,4) NOT NULL,
    tax numeric(19,4) NOT NULL,
    total numeric(19,4) NOT NULL,
    tax_estimated boolean DEFAULT false NOT NULL,
    flags text[] DEFAULT '{}'::text[] NOT NULL
);

CREATE TABLE app.legacy_payments (
    batch_id uuid NOT NULL,
    legacy_id integer NOT NULL,
    legacy_sale_id integer NOT NULL,
    legacy_method_id integer,
    method text NOT NULL,
    method_name text NOT NULL,
    reference text DEFAULT ''::text NOT NULL,
    amount numeric(19,4) NOT NULL,
    legacy_received_by integer,
    received_user_id uuid,
    received_name text,
    paid_at timestamp with time zone NOT NULL,
    legacy_shift_id integer,
    sale_status text NOT NULL,
    flags text[] DEFAULT '{}'::text[] NOT NULL,
    CONSTRAINT legacy_payments_method_check CHECK ((method = ANY (ARRAY['cash'::text, 'card'::text, 'other'::text]))),
    CONSTRAINT legacy_payments_sale_status_check CHECK ((sale_status = ANY (ARRAY['paid'::text, 'cancelled'::text, 'open'::text])))
);

CREATE TABLE app.legacy_price_history (
    batch_id uuid NOT NULL,
    "position" integer NOT NULL,
    item_kind text NOT NULL,
    legacy_item_id integer NOT NULL,
    item_id uuid,
    item_name text NOT NULL,
    starts_at timestamp with time zone NOT NULL,
    valid_until timestamp with time zone,
    subtotal numeric(19,4) NOT NULL,
    tax numeric(19,4) NOT NULL,
    total numeric(19,4) NOT NULL,
    tax_rate integer,
    flags text[] DEFAULT '{}'::text[] NOT NULL,
    CONSTRAINT legacy_price_history_item_kind_check CHECK ((item_kind = ANY (ARRAY['product'::text, 'complement'::text]))),
    CONSTRAINT legacy_price_history_tax_rate_check CHECK ((tax_rate = ANY (ARRAY[0, 8, 16])))
);

CREATE TABLE app.legacy_quantity_changes (
    batch_id uuid NOT NULL,
    "position" integer NOT NULL,
    legacy_line_id integer NOT NULL,
    legacy_sale_id integer,
    original_quantity numeric(19,3),
    new_quantity numeric(19,3),
    legacy_authorized_by integer,
    authorized_user_id uuid,
    authorized_name text,
    changed_at timestamp with time zone
);

CREATE TABLE app.legacy_sale_lines (
    batch_id uuid NOT NULL,
    legacy_id integer NOT NULL,
    legacy_sale_id integer NOT NULL,
    legacy_product_id integer NOT NULL,
    product_id uuid,
    product_code text,
    product_name text NOT NULL,
    legacy_category_id integer,
    category_id uuid,
    category_name text,
    quantity numeric(19,3) NOT NULL,
    original_quantity numeric(19,3),
    subtotal numeric(19,4) NOT NULL,
    tax numeric(19,4) NOT NULL,
    total numeric(19,4) NOT NULL,
    tax_rate integer,
    tax_estimated boolean DEFAULT false NOT NULL,
    complements_count integer DEFAULT 0 NOT NULL,
    complements_subtotal numeric(19,4) DEFAULT 0 NOT NULL,
    complements_tax numeric(19,4) DEFAULT 0 NOT NULL,
    complements_total numeric(19,4) DEFAULT 0 NOT NULL,
    notes text DEFAULT ''::text NOT NULL,
    flags text[] DEFAULT '{}'::text[] NOT NULL,
    CONSTRAINT legacy_sale_lines_tax_rate_check CHECK ((tax_rate = ANY (ARRAY[0, 8, 16])))
);

CREATE TABLE app.legacy_sales (
    batch_id uuid NOT NULL,
    legacy_id integer NOT NULL,
    folio text NOT NULL,
    status text NOT NULL,
    opened_at timestamp with time zone NOT NULL,
    recognized_at timestamp with time zone,
    last_payment_at timestamp with time zone,
    cancelled_at timestamp with time zone,
    mode text NOT NULL,
    legacy_table_id integer,
    table_id uuid,
    table_name text,
    area_id uuid,
    area_name text,
    legacy_register_id integer,
    register_name text,
    legacy_cashier_id integer,
    cashier_user_id uuid,
    cashier_name text,
    legacy_shift_id integer,
    account_name text DEFAULT ''::text NOT NULL,
    subtotal numeric(19,4) NOT NULL,
    tax numeric(19,4) NOT NULL,
    total numeric(19,4) NOT NULL,
    amount_paid numeric(19,4),
    paid_flag smallint,
    in_table_flag smallint,
    invoiced_flag smallint,
    cancelled_flag smallint,
    charge_concept text DEFAULT ''::text NOT NULL,
    charge_amount numeric(19,4),
    discount_amount numeric(19,4) DEFAULT 0 NOT NULL,
    amount_due numeric(19,4) NOT NULL,
    lines_amount numeric(19,4) NOT NULL,
    lines_count integer NOT NULL,
    payments_amount numeric(19,4) NOT NULL,
    payments_count integer NOT NULL,
    tax_estimated boolean DEFAULT false NOT NULL,
    flags text[] DEFAULT '{}'::text[] NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    CONSTRAINT legacy_sales_amount_due_check CHECK ((amount_due = ((total + COALESCE(charge_amount, (0)::numeric)) - discount_amount))),
    CONSTRAINT legacy_sales_cancelled_check CHECK (((status = 'cancelled'::text) = (cancelled_at IS NOT NULL))),
    CONSTRAINT legacy_sales_mode_check CHECK ((mode = ANY (ARRAY['dine_in'::text, 'takeaway'::text]))),
    CONSTRAINT legacy_sales_recognized_check CHECK (((status = 'paid'::text) = (recognized_at IS NOT NULL))),
    CONSTRAINT legacy_sales_status_check CHECK ((status = ANY (ARRAY['paid'::text, 'cancelled'::text, 'open'::text])))
);

CREATE TABLE app.legacy_sales_recognitions (
    sequence bigint NOT NULL,
    batch_id uuid NOT NULL,
    entry_kind text NOT NULL,
    legacy_sale_id integer NOT NULL,
    sale_folio text NOT NULL,
    legacy_line_id integer,
    recognized_at timestamp with time zone NOT NULL,
    opened_at timestamp with time zone NOT NULL,
    mode text NOT NULL,
    legacy_table_id integer,
    table_id uuid,
    table_name text,
    area_id uuid,
    area_name text,
    legacy_register_id integer,
    register_name text,
    legacy_shift_id integer,
    legacy_cashier_id integer,
    responsible_user_id uuid,
    responsible_name text,
    legacy_product_id integer,
    product_id uuid,
    product_code text,
    product_name text,
    legacy_category_id integer,
    category_id uuid,
    category_name text,
    concept text,
    tax_rate integer,
    tax_estimated boolean DEFAULT false NOT NULL,
    quantity numeric(19,3) NOT NULL,
    gross numeric(19,4) NOT NULL,
    discount numeric(19,4) NOT NULL,
    charge numeric(19,4) NOT NULL,
    net numeric(19,4) NOT NULL,
    base numeric(19,4) NOT NULL,
    tax numeric(19,4) NOT NULL,
    CONSTRAINT legacy_sales_recognitions_entry_kind_check CHECK ((entry_kind = ANY (ARRAY['line'::text, 'discount'::text, 'charge'::text, 'difference'::text]))),
    CONSTRAINT legacy_sales_recognitions_kind_check CHECK ((((entry_kind = 'line'::text) AND (legacy_line_id IS NOT NULL) AND (discount = (0)::numeric) AND (charge = (0)::numeric)) OR ((entry_kind = 'discount'::text) AND (legacy_line_id IS NULL) AND (quantity = (0)::numeric) AND (gross = (0)::numeric) AND (charge = (0)::numeric)) OR ((entry_kind = 'charge'::text) AND (legacy_line_id IS NULL) AND (quantity = (0)::numeric) AND (gross = (0)::numeric) AND (discount = (0)::numeric)) OR ((entry_kind = 'difference'::text) AND (legacy_line_id IS NULL) AND (quantity = (0)::numeric) AND (discount = (0)::numeric) AND (charge = (0)::numeric)))),
    CONSTRAINT legacy_sales_recognitions_mode_check CHECK ((mode = ANY (ARRAY['dine_in'::text, 'takeaway'::text]))),
    CONSTRAINT legacy_sales_recognitions_net_check CHECK ((net = ((gross - discount) + charge))),
    CONSTRAINT legacy_sales_recognitions_tax_check CHECK ((net = (base + tax))),
    CONSTRAINT legacy_sales_recognitions_tax_rate_check CHECK ((tax_rate = ANY (ARRAY[0, 8, 16])))
);

ALTER TABLE app.legacy_sales_recognitions ALTER COLUMN sequence ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME app.legacy_sales_recognitions_sequence_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

ALTER TABLE ONLY app.legacy_cancellations
    ADD CONSTRAINT legacy_cancellations_pkey PRIMARY KEY (batch_id, legacy_id);

ALTER TABLE ONLY app.legacy_cash_expenses
    ADD CONSTRAINT legacy_cash_expenses_pkey PRIMARY KEY (batch_id, "position");

ALTER TABLE ONLY app.legacy_cash_shifts
    ADD CONSTRAINT legacy_cash_shifts_pkey PRIMARY KEY (batch_id, legacy_id);

ALTER TABLE ONLY app.legacy_cash_withdrawals
    ADD CONSTRAINT legacy_cash_withdrawals_pkey PRIMARY KEY (batch_id, legacy_id);

ALTER TABLE ONLY app.legacy_discounts
    ADD CONSTRAINT legacy_discounts_pkey PRIMARY KEY (batch_id, "position");

ALTER TABLE ONLY app.legacy_id_map
    ADD CONSTRAINT legacy_id_map_new_id_key UNIQUE (batch_id, entity, new_id);

ALTER TABLE ONLY app.legacy_id_map
    ADD CONSTRAINT legacy_id_map_pkey PRIMARY KEY (batch_id, entity, legacy_key);

ALTER TABLE ONLY app.legacy_import_batches
    ADD CONSTRAINT legacy_import_batches_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.legacy_import_batches
    ADD CONSTRAINT legacy_import_batches_seq_key UNIQUE (seq);

ALTER TABLE ONLY app.legacy_import_runs
    ADD CONSTRAINT legacy_import_runs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.legacy_import_runs
    ADD CONSTRAINT legacy_import_runs_seq_key UNIQUE (seq);

ALTER TABLE ONLY app.legacy_line_complements
    ADD CONSTRAINT legacy_line_complements_pkey PRIMARY KEY (batch_id, "position");

ALTER TABLE ONLY app.legacy_payments
    ADD CONSTRAINT legacy_payments_pkey PRIMARY KEY (batch_id, legacy_id);

ALTER TABLE ONLY app.legacy_price_history
    ADD CONSTRAINT legacy_price_history_pkey PRIMARY KEY (batch_id, "position");

ALTER TABLE ONLY app.legacy_quantity_changes
    ADD CONSTRAINT legacy_quantity_changes_pkey PRIMARY KEY (batch_id, "position");

ALTER TABLE ONLY app.legacy_sale_lines
    ADD CONSTRAINT legacy_sale_lines_pkey PRIMARY KEY (batch_id, legacy_id);

ALTER TABLE ONLY app.legacy_sales
    ADD CONSTRAINT legacy_sales_pkey PRIMARY KEY (batch_id, legacy_id);

ALTER TABLE ONLY app.legacy_sales_recognitions
    ADD CONSTRAINT legacy_sales_recognitions_pkey PRIMARY KEY (sequence);

CREATE INDEX legacy_cancellations_sale_idx ON app.legacy_cancellations USING btree (batch_id, legacy_sale_id);

CREATE INDEX legacy_cash_shifts_opened_idx ON app.legacy_cash_shifts USING btree (opened_at);

CREATE INDEX legacy_cash_withdrawals_shift_idx ON app.legacy_cash_withdrawals USING btree (legacy_shift_id);

CREATE INDEX legacy_discounts_sale_idx ON app.legacy_discounts USING btree (batch_id, legacy_sale_id);

CREATE INDEX legacy_id_map_new_id_idx ON app.legacy_id_map USING btree (entity, new_id);

CREATE UNIQUE INDEX legacy_import_batches_current_idx ON app.legacy_import_batches USING btree ((true)) WHERE (status = 'completed'::text);

CREATE UNIQUE INDEX legacy_import_batches_importing_idx ON app.legacy_import_batches USING btree ((true)) WHERE (status = 'importing'::text);

CREATE UNIQUE INDEX legacy_import_runs_active_idx ON app.legacy_import_runs USING btree ((true)) WHERE (status = ANY (ARRAY['queued'::text, 'running'::text]));

CREATE INDEX legacy_line_complements_line_idx ON app.legacy_line_complements USING btree (batch_id, legacy_line_id);

CREATE INDEX legacy_payments_paid_idx ON app.legacy_payments USING btree (paid_at);

CREATE INDEX legacy_payments_sale_idx ON app.legacy_payments USING btree (batch_id, legacy_sale_id);

CREATE INDEX legacy_payments_shift_idx ON app.legacy_payments USING btree (legacy_shift_id, paid_at) WHERE (legacy_shift_id IS NOT NULL);

CREATE INDEX legacy_price_history_item_idx ON app.legacy_price_history USING btree (batch_id, item_kind, legacy_item_id, starts_at);

CREATE INDEX legacy_quantity_changes_sale_idx ON app.legacy_quantity_changes USING btree (batch_id, legacy_sale_id);

CREATE INDEX legacy_sale_lines_sale_idx ON app.legacy_sale_lines USING btree (batch_id, legacy_sale_id);

CREATE INDEX legacy_sales_flags_idx ON app.legacy_sales USING btree (batch_id) WHERE (flags <> '{}'::text[]);

CREATE INDEX legacy_sales_opened_idx ON app.legacy_sales USING btree (opened_at);

CREATE INDEX legacy_sales_recognitions_product_idx ON app.legacy_sales_recognitions USING btree (product_id, recognized_at) WHERE (product_id IS NOT NULL);

CREATE INDEX legacy_sales_recognitions_recognized_idx ON app.legacy_sales_recognitions USING btree (recognized_at, sequence);

CREATE INDEX legacy_sales_recognitions_sale_idx ON app.legacy_sales_recognitions USING btree (batch_id, legacy_sale_id);

CREATE INDEX legacy_sales_recognitions_shift_idx ON app.legacy_sales_recognitions USING btree (legacy_shift_id, recognized_at) WHERE (legacy_shift_id IS NOT NULL);

CREATE INDEX legacy_sales_recognized_idx ON app.legacy_sales USING btree (recognized_at) WHERE (status = 'paid'::text);

CREATE TRIGGER legacy_cancellations_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_cancellations FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_cash_expenses_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_cash_expenses FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_cash_shifts_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_cash_shifts FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_cash_withdrawals_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_cash_withdrawals FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_discounts_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_discounts FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_id_map_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_id_map FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_import_batches_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_import_batches FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_line_complements_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_line_complements FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_payments_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_payments FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_price_history_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_price_history FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_quantity_changes_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_quantity_changes FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_sale_lines_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_sale_lines FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_sales_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_sales FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

CREATE TRIGGER legacy_sales_recognitions_guard BEFORE INSERT OR DELETE OR UPDATE OR TRUNCATE ON app.legacy_sales_recognitions FOR EACH STATEMENT EXECUTE FUNCTION app.legacy_history_guard();

ALTER TABLE ONLY app.legacy_cancellations
    ADD CONSTRAINT legacy_cancellations_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_cash_expenses
    ADD CONSTRAINT legacy_cash_expenses_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_cash_shifts
    ADD CONSTRAINT legacy_cash_shifts_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_cash_withdrawals
    ADD CONSTRAINT legacy_cash_withdrawals_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_discounts
    ADD CONSTRAINT legacy_discounts_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_id_map
    ADD CONSTRAINT legacy_id_map_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_import_runs
    ADD CONSTRAINT legacy_import_runs_analysis_fkey FOREIGN KEY (analysis_run_id) REFERENCES app.legacy_import_runs(id);

ALTER TABLE ONLY app.legacy_import_runs
    ADD CONSTRAINT legacy_import_runs_requested_by_fkey FOREIGN KEY (requested_by) REFERENCES app.users(id);

ALTER TABLE ONLY app.legacy_import_runs
    ADD CONSTRAINT legacy_import_runs_requested_device_fkey FOREIGN KEY (requested_device) REFERENCES app.devices(id);

ALTER TABLE ONLY app.legacy_line_complements
    ADD CONSTRAINT legacy_line_complements_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_payments
    ADD CONSTRAINT legacy_payments_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_price_history
    ADD CONSTRAINT legacy_price_history_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_quantity_changes
    ADD CONSTRAINT legacy_quantity_changes_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_sale_lines
    ADD CONSTRAINT legacy_sale_lines_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_sales
    ADD CONSTRAINT legacy_sales_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);

ALTER TABLE ONLY app.legacy_sales_recognitions
    ADD CONSTRAINT legacy_sales_recognitions_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES app.legacy_import_batches(id);
```

### A.10 Configuración del establecimiento

```sql
CREATE TABLE app.establishment (
    singleton boolean DEFAULT true NOT NULL,
    name text NOT NULL,
    timezone text NOT NULL,
    currency text DEFAULT 'MXN'::text NOT NULL,
    phone text DEFAULT ''::text NOT NULL,
    email text DEFAULT ''::text NOT NULL,
    address text DEFAULT ''::text NOT NULL,
    theme text DEFAULT 'light'::text NOT NULL,
    configured_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT establishment_currency_check CHECK ((currency = 'MXN'::text)),
    CONSTRAINT establishment_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT establishment_singleton_check CHECK (singleton),
    CONSTRAINT establishment_theme_check CHECK ((theme = ANY (ARRAY['light'::text, 'dark'::text])))
);

CREATE TABLE app.establishment_features (
    code text NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    updated_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    enabled_at timestamp with time zone,
    CONSTRAINT establishment_features_code_check CHECK ((code ~ '^[a-z][a-z0-9_]{1,39}$'::text)),
    CONSTRAINT establishment_features_revision_check CHECK ((revision > 0))
);

CREATE TABLE app.restaurant_settings (
    singleton boolean DEFAULT true NOT NULL,
    warning_minutes integer DEFAULT 15 NOT NULL,
    overdue_minutes integer DEFAULT 30 NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    long_open_hours integer DEFAULT 12 NOT NULL,
    CONSTRAINT restaurant_settings_check CHECK (((overdue_minutes >= warning_minutes) AND (overdue_minutes <= 1440))),
    CONSTRAINT restaurant_settings_long_open_hours_check CHECK (((long_open_hours >= 1) AND (long_open_hours <= 72))),
    CONSTRAINT restaurant_settings_revision_check CHECK ((revision > 0)),
    CONSTRAINT restaurant_settings_singleton_check CHECK (singleton),
    CONSTRAINT restaurant_settings_warning_minutes_check CHECK (((warning_minutes >= 1) AND (warning_minutes <= 240)))
);

ALTER TABLE ONLY app.establishment_features
    ADD CONSTRAINT establishment_features_pkey PRIMARY KEY (code);

ALTER TABLE ONLY app.establishment
    ADD CONSTRAINT establishment_pkey PRIMARY KEY (singleton);

ALTER TABLE ONLY app.restaurant_settings
    ADD CONSTRAINT restaurant_settings_pkey PRIMARY KEY (singleton);

ALTER TABLE ONLY app.establishment_features
    ADD CONSTRAINT establishment_features_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES app.users(id);
```

### A.11 Mecanismos que podrían servir para la sincronización

```sql
CREATE TABLE app.audit_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    occurred_at timestamp with time zone DEFAULT now() NOT NULL,
    actor_id uuid,
    actor_username text NOT NULL,
    actor_kind text NOT NULL,
    device_id uuid,
    action text NOT NULL,
    entity_type text NOT NULL,
    entity_id uuid,
    success boolean NOT NULL,
    before_state jsonb,
    after_state jsonb
);

CREATE TABLE app.catalog_change_log (
    entity text NOT NULL,
    entity_id uuid NOT NULL,
    version bigint NOT NULL,
    deleted boolean DEFAULT false NOT NULL,
    changed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT catalog_change_log_entity_check CHECK ((entity = ANY (ARRAY['category'::text, 'product'::text, 'ingredient'::text, 'complement'::text, 'portion'::text, 'group'::text, 'price_list'::text, 'quick_note'::text, 'image'::text, 'tax'::text]))),
    CONSTRAINT catalog_change_log_version_check CHECK ((version > 0))
);

CREATE TABLE app.catalog_epoch (
    singleton boolean DEFAULT true NOT NULL,
    epoch uuid DEFAULT gen_random_uuid() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT catalog_epoch_singleton_check CHECK (singleton)
);

CREATE TABLE app.realtime_events (
    sequence bigint NOT NULL,
    id uuid NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    kind text NOT NULL,
    scope text NOT NULL,
    station_id uuid,
    aggregate_id uuid,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT realtime_events_scope_check CHECK ((scope = ANY (ARRAY['restaurant'::text, 'takeaway'::text, 'kitchen'::text, 'printing'::text, 'configuration'::text, 'cash'::text, 'inventory'::text, 'documents'::text, 'catalog'::text]))),
    CONSTRAINT realtime_events_version_check CHECK ((version = 1))
);

ALTER TABLE app.realtime_events ALTER COLUMN sequence ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME app.realtime_events_sequence_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE app.restaurant_events (
    id uuid NOT NULL,
    sequence bigint NOT NULL,
    account_id uuid NOT NULL,
    related_account_id uuid,
    operation_id uuid NOT NULL,
    kind text NOT NULL,
    payload jsonb NOT NULL,
    author_id uuid NOT NULL,
    device_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    integration_state text DEFAULT 'pending_integration'::text NOT NULL,
    CONSTRAINT restaurant_events_integration_state_check CHECK ((integration_state = 'pending_integration'::text))
);

ALTER TABLE app.restaurant_events ALTER COLUMN sequence ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME app.restaurant_events_sequence_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE app.restaurant_operations (
    id uuid NOT NULL,
    actor_id uuid NOT NULL,
    device_id uuid NOT NULL,
    route text NOT NULL,
    fingerprint text NOT NULL,
    response jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY app.audit_events
    ADD CONSTRAINT audit_events_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.catalog_change_log
    ADD CONSTRAINT catalog_change_log_pkey PRIMARY KEY (entity, entity_id);

ALTER TABLE ONLY app.catalog_epoch
    ADD CONSTRAINT catalog_epoch_pkey PRIMARY KEY (singleton);

ALTER TABLE ONLY app.realtime_events
    ADD CONSTRAINT realtime_events_id_key UNIQUE (id);

ALTER TABLE ONLY app.realtime_events
    ADD CONSTRAINT realtime_events_pkey PRIMARY KEY (sequence);

ALTER TABLE ONLY app.restaurant_events
    ADD CONSTRAINT restaurant_events_operation_id_account_id_kind_key UNIQUE (operation_id, account_id, kind);

ALTER TABLE ONLY app.restaurant_events
    ADD CONSTRAINT restaurant_events_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.restaurant_events
    ADD CONSTRAINT restaurant_events_sequence_key UNIQUE (sequence);

ALTER TABLE ONLY app.restaurant_operations
    ADD CONSTRAINT restaurant_operations_pkey PRIMARY KEY (id);

CREATE INDEX audit_actor_idx ON app.audit_events USING btree (actor_id, occurred_at DESC);

CREATE INDEX audit_device_idx ON app.audit_events USING btree (device_id, occurred_at DESC);

CREATE INDEX audit_events_account_closed_idx ON app.audit_events USING btree (entity_id, occurred_at) WHERE (action = 'payments.account_closed'::text);

CREATE INDEX audit_events_cash_outflow_rejected_idx ON app.audit_events USING btree (entity_id, occurred_at) WHERE (action = 'cash.outflow_rejected'::text);

CREATE INDEX audit_occurred_idx ON app.audit_events USING btree (occurred_at DESC, id);

CREATE INDEX catalog_change_log_version_idx ON app.catalog_change_log USING btree (version);

CREATE INDEX realtime_events_scope_idx ON app.realtime_events USING btree (scope, station_id, sequence);

CREATE INDEX restaurant_events_account_idx ON app.restaurant_events USING btree (account_id, sequence);

CREATE INDEX restaurant_events_related_idx ON app.restaurant_events USING btree (related_account_id, sequence);

ALTER TABLE ONLY app.audit_events
    ADD CONSTRAINT audit_events_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.audit_events
    ADD CONSTRAINT audit_events_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.realtime_events
    ADD CONSTRAINT realtime_events_station_id_fkey FOREIGN KEY (station_id) REFERENCES app.kitchen_stations(id);

ALTER TABLE ONLY app.restaurant_events
    ADD CONSTRAINT restaurant_events_account_id_fkey FOREIGN KEY (account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.restaurant_events
    ADD CONSTRAINT restaurant_events_author_id_fkey FOREIGN KEY (author_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.restaurant_events
    ADD CONSTRAINT restaurant_events_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);

ALTER TABLE ONLY app.restaurant_events
    ADD CONSTRAINT restaurant_events_operation_id_fkey FOREIGN KEY (operation_id) REFERENCES app.restaurant_operations(id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY app.restaurant_events
    ADD CONSTRAINT restaurant_events_related_account_id_fkey FOREIGN KEY (related_account_id) REFERENCES app.restaurant_accounts(id);

ALTER TABLE ONLY app.restaurant_operations
    ADD CONSTRAINT restaurant_operations_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES app.users(id);

ALTER TABLE ONLY app.restaurant_operations
    ADD CONSTRAINT restaurant_operations_device_id_fkey FOREIGN KEY (device_id) REFERENCES app.devices(id);
```

### A.12 Funciones de los disparadores

```sql
CREATE FUNCTION app.sales_recognitions_reject_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'Los registros de % son de solo inserción', TG_TABLE_NAME USING ERRCODE = '55000';
END;
$$;

CREATE FUNCTION app.account_cancellations_reject_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'Los registros de % son de solo inserción', TG_TABLE_NAME USING ERRCODE = '55000';
END;
$$;

CREATE FUNCTION app.legacy_history_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $_$
DECLARE
    current_batch text := coalesce(current_setting('adel.legacy_import', true), '');
BEGIN
    IF current_batch !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN
        RAISE EXCEPTION 'El historial del sistema anterior es de solo lectura (%)', TG_TABLE_NAME USING ERRCODE = '55000';
    END IF;
    IF NOT (TG_TABLE_NAME = 'legacy_import_batches' AND TG_OP = 'INSERT') AND NOT EXISTS (
        SELECT 1 FROM app.legacy_import_batches WHERE id = current_batch::uuid AND status = 'importing'
    ) THEN
        RAISE EXCEPTION 'El historial del sistema anterior solo se escribe al importar un lote (%)', TG_TABLE_NAME
            USING ERRCODE = '55000';
    END IF;
    RETURN NULL;
END;
$_$;

CREATE FUNCTION app.catalog_note_change(target_entity text, target_id uuid, removed boolean) RETURNS void
    LANGUAGE plpgsql
    AS $$
DECLARE
    current_version bigint;
BEGIN
    IF target_id IS NULL THEN
        RETURN;
    END IF;
    PERFORM pg_advisory_xact_lock(7820148304);
    current_version := nullif(current_setting('adel.catalog_version', true), '')::bigint;
    IF current_version IS NULL THEN
        current_version := nextval('app.catalog_version_seq');
        PERFORM set_config('adel.catalog_version', current_version::text, true);
    END IF;
    INSERT INTO app.catalog_change_log (entity, entity_id, version, deleted, changed_at)
    VALUES (target_entity, target_id, current_version, removed, now())
    ON CONFLICT (entity, entity_id) DO UPDATE
        SET version = excluded.version, deleted = excluded.deleted, changed_at = excluded.changed_at;
END;
$$;

CREATE FUNCTION app.catalog_record_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    old_row jsonb := CASE WHEN TG_OP IN ('UPDATE', 'DELETE') THEN to_jsonb(OLD) END;
    new_row jsonb := CASE WHEN TG_OP IN ('INSERT', 'UPDATE') THEN to_jsonb(NEW) END;
    target_entity text := TG_ARGV[0];
    id_column text := TG_ARGV[1];
    own_record boolean := TG_ARGV[2] = 'own';
BEGIN
    IF TG_TABLE_NAME IN ('catalog_combo_options', 'catalog_combo_tiers') THEN
        -- El combo de una opción o un tramo se encuentra por su ranura; si la ranura ya se borró, su borrado ya
        -- marcó al combo.
        IF old_row IS NOT NULL THEN
            PERFORM app.catalog_note_change('product',
                (SELECT s.combo_id FROM app.catalog_combo_slots s WHERE s.id = (old_row ->> 'slot_id')::uuid), false);
        END IF;
        IF new_row IS NOT NULL THEN
            PERFORM app.catalog_note_change('product',
                (SELECT s.combo_id FROM app.catalog_combo_slots s WHERE s.id = (new_row ->> 'slot_id')::uuid), false);
        END IF;
        RETURN NULL;
    END IF;
    IF TG_TABLE_NAME = 'catalog_option_tiers' THEN
        IF old_row IS NOT NULL THEN
            PERFORM app.catalog_note_change('group',
                (SELECT o.group_id FROM app.catalog_group_options o WHERE o.id = (old_row ->> 'option_id')::uuid), false);
        END IF;
        IF new_row IS NOT NULL THEN
            PERFORM app.catalog_note_change('group',
                (SELECT o.group_id FROM app.catalog_group_options o WHERE o.id = (new_row ->> 'option_id')::uuid), false);
        END IF;
        RETURN NULL;
    END IF;
    IF TG_TABLE_NAME = 'payment_settings' THEN
        PERFORM app.catalog_note_change('tax', '00000000-0000-0000-0000-000000000000'::uuid, false);
        RETURN NULL;
    END IF;
    IF old_row IS NOT NULL AND (new_row IS NULL OR (old_row ->> id_column) IS DISTINCT FROM (new_row ->> id_column)) THEN
        PERFORM app.catalog_note_change(target_entity, (old_row ->> id_column)::uuid, own_record AND TG_OP = 'DELETE');
    END IF;
    IF new_row IS NOT NULL THEN
        PERFORM app.catalog_note_change(target_entity, (new_row ->> id_column)::uuid, false);
    END IF;
    RETURN NULL;
END;
$$;
```
