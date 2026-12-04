# Respuestas de AD-EL POS al contrato de ADEL POS Cloud (`v1.0.0-rc.1`)

Para la conversación del proyecto ADEL POS Cloud. Responde las 8 preguntas de la sección 16 de la guía de integración,
revisa el contrato completo contra el código de AD-EL POS y propone los cambios para publicar la `v1.0.0`.

Fecha: 04/12/2026. Las fuentes de AD-EL POS son rutas de `main` (`backend/` si no se indica otra carpeta), con su línea.
Las del contrato se citan como «contrato §N» y las de la guía como «guía §N». Lo que no se pudo comprobar dice
**«No comprobado»**.

---

## 1. Resumen

| Qué | Valor |
| --- | --- |
| AD-EL POS revisado | `main` en `0b96cb53` (fusión de la etapa L2), servidor `0.19.0`, esquema `32` (`config/product.json:3,9`) |
| Contrato revisado | Etiqueta `v1.0.0-rc.1` (commit `a8346e6`) de `github.com/eliver-perez/adelpos-cloud`: `contracts/v1/` completa |
| Guía y modelo de datos | `docs/INTEGRACION_ADEL_POS.md` y `docs/referencia/MODELO_DATOS_PARA_NUBE.md`, leídos de la copia local del proyecto de la nube, que está en la misma etiqueta y tiene `contracts/` idéntica. **La carpeta `docs/` está en el `.gitignore` de la nube y no viaja en el repositorio** (ver 3.12) |
| Pruebas de la referencia | `cd contracts/v1/reference && go test ./...`: todas pasan |

**Lo más importante.** El contrato se puede implementar en AD-EL POS tal como está en formatos, firmas, lotes,
épocas y errores: las columnas del esquema 32 coinciden al 100 % con `schemas/record-types.json`, y la función de
firma de AD-EL POS reproduce byte por byte las firmas de los vectores. El único cambio de fondo es **cómo se ordena la
tabla de salida**: pedir el candado `7820148305` a todo el que escribe obligaría al catálogo, la configuración, los
usuarios, las terminales y el inventario a esperar a las ventas (y a las ventas a esperarlos), con riesgo de
interbloqueos. Se propone, en su lugar, **asignar la posición con una secuencia y enviar por diferencia de
instantáneas** (lo visible ahora y no en el envío anterior). Se probó con 12 escritores concurrentes: ningún renglón
perdido ni duplicado, y 2,942 cortes de control exactos sin tomar ningún candado; un cursor «posición mayor que la
última» sin candado perdió alrededor del 60 % de los renglones. Con eso, los cortes de control pasan a **una vez al día y sin
candado** (0.25 a 0.64 s con 2.85 millones de renglones), y la carga inicial se hace **por partes**, en transacciones
de menos de 0.1 s, en lugar de una transacción de minutos. Además: el catálogo debe ir por la tabla de salida
(camino B); la época necesita una semilla propia; `unit_cancellation` y `open_accounts` se arman con lo que ya hay;
de los 27 reportes, 24 se reproducen completos y 3 necesitan algo más; y el historial importado dos veces se resuelve
con la propuesta de la nube más el `status` que ya envía AD-EL POS.

---

## 2. Las 8 preguntas

### 2.1 La tabla de salida

**¿Es viable escribirla en la misma transacción de cada operación?** **Sí.** Un disparador `AFTER … FOR EACH ROW` que
inserta un renglón pequeño (tipo, identificador, borrado) costó **unos 36 µs por renglón**: una transacción de tres
inserciones pasó de 0.340 ms a 0.449 ms (medición en el clúster aislado, ver 2.8). Una venta que cambia unos 20
registros pagaría menos de 1 ms; un cobro completo tarda unos 54 ms (`CLAUDE.md:1015`).

**¿Con su posición asignada bajo `7820148305`?** Se puede, pero **no conviene**: la lista siguiente tendría que pasar a
esperar a las ventas. La propuesta sin candado está en 3.1 y en el cambio C1.

**Quién toma hoy `7820148305` exclusivo antes de escribir datos del contrato:**

| Módulo | Qué escribe | Fuente |
| --- | --- | --- |
| Operación del restaurante (`restaurant/*`): cuentas, mesas, áreas, motivos de cancelación, cancelaciones, uniones | `restaurant_accounts`, `restaurant_tables`, `restaurant_areas`, `account_cancel_reasons`, `account_cancellations` | `operations/handler.go:57-62` |
| Cobros y caja (`payments/*`): cobros, devoluciones, ajustes, turnos, operaciones y cortes de caja, formas de pago, motivos de descuento, categorías de gasto, configuración de cobro | `payments`, `payment_refunds`, `account_adjustments`, `account_adjustment_voids`, `payment_authorizations`, `sales_recognitions`, `takeaway_deliveries`, `cash_*`, `payment_methods`, `discount_reasons`, `cash_expense_categories`, `payment_settings` | `payments/handler.go:100-105` |
| Deshacer uniones vacías | `restaurant_accounts` | `tableunions/settle.go:147`, llamado con el candado tomado (`operations/handler.go:91-94`) |
| «Quitar datos de prueba» | Borra o desactiva productos, variantes y categorías de prueba; desvincula impresoras de `payment_settings`. **Nunca** toca ventas, cobros, cortes ni historial | `administration/maintenance.go:69-71` (`05 → 04 → 08` exclusivos), `maintenance/apply.go:27-32,46-106` |
| Importador del historial, solo la parte «viva» | Catálogo, mesas, áreas, usuarios y el estado final del lote | `legacyimport/write.go:272,370-385` |

**Los que escriben datos del contrato sin `7820148305`:**

| # | Módulo y ruta o trabajador | Candado que toma hoy | Tipos del contrato que cambia | Fuente |
| --- | --- | --- | --- | --- |
| 1 | Catálogo: `catalog/*` (categorías, productos con variantes, listas de precios, orden) | `7820148304` exclusivo | `catalog_categories`, `catalog_products`, `catalog_variants`, `catalog_price_lists` | `catalog/handler.go:33-35`, `catalog/persistence.go:28-39,199`, `catalog/product_persistence.go:48,67`, `catalog/actions.go:395` |
| 2 | «Agotado» desde una terminal (`catalog/*`) | `7820148304` exclusivo | `catalog_products.sold_out_*` | `catalog/soldout.go:82,171-188` |
| 3 | Trabajador de «Agotado» (limpia las marcas vencidas) | `7820148304` exclusivo | `catalog_products` | `catalog/soldout.go:233-250`, `cmd/ad-el-pos-server/main.go:352` |
| 4 | Datos del establecimiento: `settings` | Ninguno | `establishment` | `administration/settings.go:36`, `administration/routes.go:238` |
| 5 | Hora de inicio del día: `settings/business-day` | Ninguno | `inventory_settings` (`operating_day_cutoff`, `revision`, `updated_at`) | `administration/business_day.go:83` |
| 6 | Funciones del establecimiento: `settings/features` | Ninguno | `establishment_features` | `administration/features.go:39`, `features/features.go:175,184` |
| 7 | Identidad documental (nombre de la precuenta): `documents/identity*` | Ninguno | `payment_settings.updated_at` (la columna `precheck_name` no viaja, pero `updated_at` sí) | `identity/actions.go:135` |
| 8 | Usuarios: `users/*`, `auth/password`, PIN, estaciones de cocina | `7820148303` solo en altas, cambios de rol, PIN y contraseña asignada; ninguno en lo demás | `users` (también el cambio de contraseña o de PIN mueve `updated_at`, que sí viaja) | `administration/users.go:95,110,149,213`, `administration/pin.go:217,266,280,317,399`, `administration/auth.go:161`, `administration/user_password.go:31,48`, `administration/user_stations.go:112` |
| 9 | Roles: `roles/*`, y la siembra de roles de fábrica | `7820148303` en algunos cambios | `roles` | `administration/roles.go:74,86,116`, `administration/permissions.go:102` |
| 10 | Terminales: `devices/*` (editar, revocar), emparejamiento, alta local | Ninguno; la fila del dispositivo se bloquea primero | `devices` | `administration/devices.go:99-106,263`, `administration/pairing.go:555`, `administration/auth.go:200` |
| 11 | Cajas: `registers/*` | Ninguno | `registers` | `administration/registers.go:40,68` |
| 12 | Asistente inicial: `setup` | `7820148302` | `establishment`, `users`, `registers`, `devices` | `administration/setup.go:68,91,126,135,141` |
| 13 | Inventario y compras: `inventory/*` (almacenes, unidades, categorías, insumos, mínimos, recepciones, ajustes, conteos) | `7820148308`; `7820148305` solo **compartido** en las rutas que leen gastos de caja | `inventory_warehouses`, `inventory_units`, `inventory_categories`, `inventory_items`, `inventory_stock`, `inventory_stock_levels`, `inventory_settings` | `inventory/handler.go:193-199`, `inventory/ledger.go:427,470,484`, `inventory/stock_levels.go:197-207`, `inventory/settings.go:101` |
| 14 | Trabajador de consumo de inventario (una solicitud por unidad liberada a cocina) | `7820148308` | `inventory_stock` | `inventory/worker.go:15-28`, `cmd/ad-el-pos-server/main.go:345` |
| 15 | Importador del historial: el lote nuevo y el `COPY` de las 12 tablas `legacy_*` | `7820148310` de sesión; `7820148305` **solo después** del `COPY` | `legacy_import_batches`, todas las `legacy_*` | `legacyimport/write.go:228,243,272` |

Notas:

- **Turnos y compras.** Los turnos de caja van por `payments/*` (con el candado). Las compras son de inventario (#13):
  mueven `inventory_stock` con `7820148308`.
- **Escrituras que solo tocan columnas que no viajan** (no importan si el disparador las filtra, ver 3.1): la última
  conexión de cada terminal en cada petición (`administration/service.go:469-505`), el agente de impresión
  (`kitchen/agent.go:142,221,411`), las preferencias y los cupos de la licencia (`administration/preferences.go:123`,
  `administration/license_seats.go:217`).

**Si alguno necesita los dos candados, ¿en qué orden?** Siempre `7820148305` **antes** que `7820148304`
(`CLAUDE.md:170`: `7820148305 → 7820148304 → 7820148308 → 7820148306 → 7820148311`). Así lo hacen el importador
(`legacyimport/write.go:370-385`), «Quitar datos de prueba» (`administration/maintenance.go:69-71`) y el IVA general,
que pide `7820148304` dentro de una transacción que ya tiene `7820148305` (`catalog/tax.go:34`). Consecuencias para el
camino del candado:

- **El catálogo no podría pedir `7820148305` desde un disparador:** el disparador corre con `7820148304` ya tomado
  (`catalog/handler.go:33`, `migrations/0023_network_terminals_and_android.sql:98`). Esa inversión se bloquea contra
  quien tiene `7820148305` y pide `7820148304` (el IVA general, `RejectSoldOut` del borrador: `CLAUDE.md:161`).
  `catalog.Handle` tendría que pedir `7820148305` al principio de **toda** escritura del catálogo.
- **Usuarios (`7820148303`)**: hoy nunca se combina con `7820148305` y no hay un orden documentado. Habría que fijarlo.
- **Terminales**: cada petición autenticada bloquea primero la fila de su dispositivo (`touchDevice`,
  `administration/service.go:489,496`) y la revocación sigue el orden «fila del dispositivo → sesiones →
  `7820148311`» (`administration/devices.go:99-102`). La pantalla de cocina toma `7820148305` **antes** de su fila
  (`administration/kitchen_display.go:80`, `CLAUDE.md:146`). Pedir `7820148305` después de tocar una fila de
  `devices` crea la inversión que la revisión R8 ya tuvo que evitar en los avisos de platillos listos
  (`administration/service.go:368-378`).

**¿Qué costo tiene que todas esas escrituras esperen el candado de las ventas?**

1. **Cada escritura de catálogo, configuración, usuarios, terminales, cajas e inventario esperaría a la venta en
   curso**, y cada venta esperaría a esas escrituras. Un cobro tarda unos 54 ms (`CLAUDE.md:1015`); guardar un
   producto con variantes, combos y precios es una transacción larga (`catalog/product_persistence.go`).
2. **El trabajador de inventario** procesa un consumo por unidad liberada, en unos 6 ms cada uno (`CLAUDE.md:778`).
   Con el candado, cada consumo se serializaría con las ventas en plena hora pico.
3. **Aplicar un conteo físico** retiene su candado mientras procesa los consumos pendientes (`CLAUDE.md:1028`). Con
   `7820148305`, **las ventas se detendrían todo ese tiempo**.
4. **Interbloqueos nuevos** en catálogo, usuarios y terminales (arriba).
5. **El corte de control «con el candado tomado»** (guía §11, contrato §12.3): contar y sumar las tablas completas
   tarda de 0.25 a 0.64 s con 2.85 millones de renglones (2.8). Con `7820148305` exclusivo, cada corte detendría las
   ventas ese tiempo; con disco frío o una computadora lenta, varios segundos (**No comprobado**).

**Propuesta:** la tabla de salida sin candado (3.1, cambio C1).

### 2.2 El catálogo: ¿camino A o camino B?

**Camino B**, con la tabla de salida sin candado de 3.1 (así deja de hacer falta pedir `7820148305`, que era el costo
del camino B en la guía §4.6).

Por qué no el camino A (`catalog_change_log` como fuente de versiones):

- **Las variantes no tienen entidad propia en la bitácora.** El disparador de `catalog_variants` anota al producto:
  `catalog_record_change('product', 'product_id', 'child')` (`migrations/0023_network_terminals_and_android.sql:164-165`).
  No hay versión por variante, y **una variante borrada queda anotada como «producto cambiado», sin su `id`**
  (`0023:151-152`). Con el camino A no se puede mandar `deleted: true` de una variante; «Quitar datos de prueba» sí las
  borra (`maintenance/apply.go:92`).
- **La bitácora junta en «producto» cambios que no son del producto** (presentaciones, ingredientes, grupos, combos,
  precios en las listas: `0023:167-180`), y lleva entidades que el contrato no envía (ingredientes, complementos,
  porciones, grupos, indicaciones, imágenes, IVA).
- **Dos fuentes de versión y dos cursores.** La regla de la guía («cada tipo, una sola fuente de versiones en los dos
  flujos») obligaría a mandar las variantes con la versión de su producto y a resolver sus bajas aparte.
- `catalog_change_log` y `catalog_epoch` se quedan como están, para la descarga del catálogo de las terminales
  (`catalog/sync.go`).

Si la nube prefiriera mantener el candado (no recomendado), el camino A serviría para categorías, productos y listas de
precios, pero las variantes seguirían necesitando el camino B.

### 2.3 La época

**¿Sirve la fórmula tal cual?** **Sí, en su propiedad**, con dos precisiones:

- **No da 32 caracteres hexadecimales.** El código real es
  `md5(e.epoch::text||':'||d.oid::text||':'||s.system_identifier::text)::uuid::text` (`catalog/sync.go:48-56`): lleva
  `:` entre las partes y sale como UUID, con guiones (36 caracteres). Cumple el patrón del contrato
  (`[A-Za-z0-9._:-]{1,128}`), así que no es un problema, pero la guía §6 y el contrato §11.2 lo describen mal.
- **Hay un caso en que no cambia** (abajo).

**Comprobado en el clúster aislado (puerto 55499, base desechable con las 32 migraciones):**

| Caso | OID de la base | `system_identifier` | Época |
| --- | --- | --- | --- |
| Restaurar con el procedimiento real (`DROP DATABASE … WITH (FORCE)`, `CREATE DATABASE`, `pg_restore --exit-on-error --no-owner --no-acl --role=…`, como `standalone/backup.go:164-178,219-249`), en el mismo clúster | 16385 → **23042** | El mismo | **Cambió** |
| Reinstalar PostgreSQL (clúster nuevo con `initdb`) y restaurar el mismo respaldo | 16385 → **16385** (el mismo número) | **Otro** | **Cambió** |

- El segundo caso muestra que **el OID solo no basta**: un clúster nuevo vuelve a dar 16385 a la primera base. Lo que
  cambia ahí es el `system_identifier`. Por eso la fórmula necesita los dos.
- **Donde no cambia:** restaurar **la carpeta de datos** (una copia de `postgres/`, Time Machine o una instantánea de
  máquina virtual). Los tres valores viven en esos archivos (`pg_control`, `pg_database` y `app.catalog_epoch`), así
  que la época es la misma aunque los datos retrocedieron. La nube lo detecta con `sequence_conflict` (contrato §8.4)
  y la salida es empezar una época nueva a propósito.
- `pg_upgrade` conserva los OID y crea otro `system_identifier`: la época cambia y se vuelve a subir todo (**No
  comprobado**; no se usa hoy en AD-EL POS).

**¿Hace falta un contador propio?** **Sí.** Se propone una **semilla propia** (un UUID) en la tabla de estado de la
nube de AD-EL POS, y la fórmula `md5(semilla ‖ ':' ‖ OID ‖ ':' ‖ system_identifier)`, sin `catalog_epoch`:

- empezar una época nueva = cambiar la semilla. Cambiar `catalog_epoch.epoch` obligaría a todas las terminales a
  descargar otra vez el catálogo completo (`catalog/sync.go:135-136`) y mezcla dos cosas distintas;
- se usa con `sequence_gap` sin los lotes que faltan, con `sequence_conflict` después de restaurar la carpeta de datos
  (por indicación de soporte) y después de importar el historial estando vinculado (2.7);
- si un respaldo devuelve una semilla vieja, la época cambia igual, porque cambia el OID.

### 2.4 `unit_cancellation` y `open_accounts`

**Sí se pueden armar los dos con lo que hay.**

**`open_accounts`:**

- `total`, `paid`, `balance` y `units` salen **sin recalcular** de `payments.AccountStandingSQL`
  (`payments/standing.go:30-59`), la misma fórmula del reporte «En curso» (`reports/sales_progress.go:72,79`) y de lo
  que ve el cajero.
- `reopened` y `paid_not_delivered` tienen ya su regla en ese reporte (`reports/sales_progress.go:60-78`); el nombre
  de la unión, con `tableunions.UnionNameSQL` (`reports/sales_progress.go:70`).
- La obligatoriedad coincide: `name`, `customer_name`, `phone`, `origin` y `assigned_user_id` son `NOT NULL` en
  `restaurant_accounts` (`customer_name` y `phone` con `''` por omisión).

**`unit_cancellation`.** Solo **tres** escrituras ponen una unidad en `cancelled`:

| Camino | Evento | Unidades en el evento | Motivo | Fuente |
| --- | --- | --- | --- | --- |
| Cancelar unidades de una partida | `item.cancelled` | `after.unit_ids` | **Obligatorio**, de 5 a 500 caracteres | `operations/cancellations.go:31-32,71,76-85` |
| Reducir la cantidad al editar | `item.modified` | `after.cancelled_unit_ids` | **Obligatorio**, de 5 a 500 caracteres | `operations/amendments.go:288-290,313`, `operations/amendment_persistence.go:43,77-81` |
| Cancelar la cuenta | `account.cancelled` | `after.unit_ids` | **Obligatorio**: un motivo del catálogo («Otro» exige descripción); viaja también en `account_cancellations` | `operations/account_cancellation.go:155,192-193,212-219,244-250` |

- **El autor y la terminal están siempre:** `restaurant_events.author_id` y `device_id` son `NOT NULL`
  (`migrations/0004_restaurant_operations.sql:155-156`) y salen de la sesión de la petición (`operations/queries.go:66-73`).
- **Android:** usa las mismas rutas (`restaurant/*` por `operations.Handle`), así que pasa por los mismos tres
  caminos.
- **La cola sin conexión no cancela:** su credencial solo sirve para `POST restaurant/offline-orders`
  (`administration/service.go:339-343`), que solo confirma pedidos (`operations/offline_orders.go:18-40`).
- **`authorized_by`** solo existe en `account.cancelled` con supervisor (y en eventos antiguos de la 9F). Desde la 9H,
  `item.cancelled` e `item.modified` no lo llevan (`operations/cancellations.go:10-15`). El campo opcional del contrato
  está bien.
- **Las fuentes de la guía §12.1 están incompletas.** El nombre, `variant_id` y `category_id` están en
  `restaurant_item_versions.quote_line`; `product_id` en `restaurant_items`; **el código, el nombre de la variante y el
  de la categoría salen de `restaurant_orders.pricing_snapshot`** del pedido de esa versión. La receta exacta ya existe
  para el libro de ventas: `payments/recognition.go:157-182`.

**¿Hay otros caminos que cancelan unidades?** **No.**

- Combinar (`operations/merges.go:61`), dividir y transferir (`operations/transfers.go:163`, que toma las unidades con
  `state='active'`: `operations/amendments.go:38-40`) **solo mueven unidades activas**. Una unidad cancelada nunca
  cambia de cuenta.
- Las uniones de mesas no tocan unidades.
- «Liberar» y «Descartar» solo aplican a cuentas sin unidades (`operations/accounts_release.go`).
- Ninguna escritura vuelve a activar una unidad cancelada: no existe un `UPDATE` a `active`, y el `CHECK` de la tabla
  ata `cancelled` con `cancelled_at` (`migrations/0004_restaurant_operations.sql:134,142`).

**Propuesta:** agregar a `unit_cancellation` lo que hace falta para «Modificaciones de cantidades» y para la mesa del
momento (cambio C7).

### 2.5 Las columnas

**Cero diferencias.** Las 32 migraciones de `main` se aplicaron en una base desechable del clúster aislado, y las
columnas de `information_schema` se compararon con `schemas/record-types.json` en los 50 tipos que copian una tabla:

| Comprobación | Diferencias |
| --- | --- |
| Cada columna del contrato existe en el esquema 32 | 0 |
| Mismo tipo, incluida la precisión y la escala de cada `numeric` | 0 |
| Misma nulidad | 0 |
| Toda columna del esquema 32 está en las columnas o en las excluidas del tipo | 0 |
| Toda columna excluida existe | 0 |

La 0032 de la L2 solo agrega `app.license_used_unlocks` (`migrations/0032_licencias_v1_1.sql`), que no es del
contrato. Propuesta: decir «esquema 32» en el contrato §9.1 y agregar esa tabla a «Lo que nunca se envía» (cambio C12).

### 2.6 Las uniones de mesas

**No hace falta enviar `table_unions` ni `table_groups`.** De los 27 reportes (2.8 y 3.9), solo uno lee las tablas de
uniones:

| Reporte | Cómo obtiene la unión | ¿Basta con el contrato? |
| --- | --- | --- |
| Ventas de salón y todos los de ventas | `sales_recognitions.table_union_id`, `table_union_name` y `table_union_tables` (0031) | Sí |
| Cuentas canceladas, Cancelaciones por motivo | `account_cancellations.table_union_name`, guardado al cancelar (`reports/cancellations.go:56-58`) | Sí |
| **Modificaciones de cantidades** | La unión **en el instante del cambio**, con `tableunions.UnionNameAtSQL`, que lee `table_unions`, `table_union_members`, `table_union_events` y `table_groups` (`reports/cancellations.go:60-66,433`) | **No** |
| «En curso» (no es de los 27) | `tableunions.UnionNameSQL` | Sí, con `open_accounts` |

**Propuesta:** guardar en `unit_cancellation` la unión y la mesa del momento de la cancelación, como ya hace
`account_cancellations` (cambio C7). Así no hace falta reconstruir la historia de las uniones en la nube.

### 2.7 El historial importado dos veces

**¿Es correcto que, después de restaurar, `legacy_import_batches` solo trae el lote vigente?** **No exactamente.**
Trae lo que había en la base del respaldo:

- **ningún lote**, si el respaldo es anterior a la importación;
- **el lote vigente** (`completed`);
- **el vigente y los reemplazados**: un reemplazo deja el renglón del lote anterior en `replaced`, con `replaced_at` y
  `replaced_by`, y borra sus filas `legacy_*` en la misma transacción (`legacyimport/write.go:233-240,305-309`;
  `migrations/0024*.sql:66-68,104-108`).

`importing` nunca se ve fuera de la transacción de la importación (`0024:66`), así que nunca viaja.

**¿Hay otros casos en que un lote deja de ser el vigente?**

| Caso | ¿Deja de ser el vigente? | Fuente |
| --- | --- | --- |
| Una segunda importación sin restaurar (reemplazo) | **Sí:** el anterior pasa a `replaced` y sus filas se borran, en la misma transacción que crea el nuevo | `legacyimport/write.go:208-215,233-240,305-309` |
| «Quitar datos de prueba» | **No:** nunca toca el historial | `maintenance/apply.go:27-106` |
| Una importación que falla a la mitad | **No:** una sola transacción; un error, una cancelación o un apagado deshacen todo y el anterior queda intacto | `legacyimport/write.go:182-185` |
| Restaurar un respaldo anterior a la importación | **Sí, desaparece:** la base ya no tiene ese lote | Procedimiento de restauración (2.3) |
| Restaurar un respaldo tomado entre la importación A y su reemplazo B | B desaparece y A vuelve como `completed` | Igual |

Un límite importante: **solo se puede importar o reemplazar en una instalación limpia**, sin operación propia
(`legacyimport/clean.go:12-15`, comprobado otra vez con los candados tomados en `legacyimport/write.go:277-282`). En
cuanto el restaurante opera con AD-EL POS, el lote ya no cambia salvo por una restauración.

**¿Estás de acuerdo con la propuesta de la nube?** **Sí, con tres agregados:**

1. **Marcar como reemplazado el lote que no llegó en la carga inicial de una época nueva** (la propuesta). Cubre los
   dos casos de restauración.
2. **Respetar el `status` que envía AD-EL POS en cualquier época.** Un reemplazo sin restaurar llega como un cambio de
   `legacy_import_batches` con `status: "replaced"` y `replaced_at`; la nube debe dejar de contar en los reportes las
   filas de ese lote y quitarlo de `legacy_batches_complete`. Conviene enviar también `replaced_by` (hoy excluida) para
   saber cuál lo reemplazó.
3. **AD-EL POS empieza una época nueva después de importar o reemplazar el historial estando vinculado.** Así las
   filas del lote nuevo viajan por `history`, cierran con `complete: true`, entran en `legacy_batches_complete`, y el
   lote anterior queda marcado por la regla 1. Como la importación exige una instalación limpia, la carga inicial de
   esa época es casi solo el historial.

Detalle en el cambio C6.

### 2.8 El costo de los cortes de control

**No pesa, siempre que no se tome el candado.** Medición en el clúster aislado con datos sintéticos:

| Tabla | Renglones | Equivale a |
| --- | --- | --- |
| `sales_recognitions` | 2,000,000 | unos 10 años del primer restaurante (≈ 570 renglones por día con 114 cuentas por día, MODELO §15.1), o 3 años de uno tres veces mayor |
| `payments` | 420,000 | proporcional |
| `payment_refunds` | 4,000 | proporcional |
| `cash_movements` | 425,000 | proporcional |

Los renglones sintéticos del libro miden **819 bytes** en la tabla (todas las columnas llenas): más que uno real, así
que la medición es conservadora.

**El corte completo** (conteo, sumas y el mayor `sequence` de las cuatro tablas) en una transacción
`REPEATABLE READ READ ONLY`, sin ningún candado:

| Condición | Tiempo total |
| --- | --- |
| Recién reiniciado PostgreSQL, con paralelismo (por omisión) | 0.37 s |
| Caliente, con paralelismo | 0.25 s |
| Sin paralelismo (`max_parallel_workers_per_gather = 0`), dos veces | 0.63 s y 0.64 s |

**Efecto en las escrituras:** con cortes corriendo sin parar (22 en 16 segundos), la latencia media de una
transacción de escritura pasó de **0.200 ms a 0.218 ms**. Ninguna esperó: las lecturas de PostgreSQL no bloquean
escrituras.

Límites de la medición:

- Una Mac con procesador Apple, 10 núcleos, 32 GiB de memoria y disco NVMe, con PostgreSQL 18.6 y `shared_buffers` de
  128 MiB (el valor por omisión). **No comprobado:** una computadora de restaurante más lenta y un disco frío (macOS no
  permite vaciar la caché del sistema sin privilegios). Leer 2.1 GiB desde un disco mecánico tardaría varios segundos;
  una vez al día, sin candado, no afecta la operación.

**Alternativa exacta:** no hace falta otra. Lo que sí hace falta cambiar es **cuándo** (una vez al día, 3.2) y **cómo**
(sin candado, en la misma instantánea con que se arma el envío, 3.3). Cambio C3.

---

## 3. Revisión general

### 3.1 El candado único como orden de la tabla de salida (punto 1 del coordinador)

**Decisión: la tabla de salida no usa candado.** La posición la da una secuencia, y el envío lee **por diferencia de
instantáneas**. Cumple el objetivo: no pierde ni duplica, y no detiene ni hace más lenta ninguna venta.

**El problema que resuelve el candado.** Sin él, las posiciones se asignan al insertar y no al confirmar: una
transacción con la posición 6 puede confirmarse después de otra con la 7. Un cursor «posición mayor que la última
enviada» se salta la 6. En la prueba, **ese cursor perdió el 60 % de los renglones**.

**Las dos formas sin candado que se evaluaron:**

| Forma | Cómo lee | Problema |
| --- | --- | --- |
| Horizonte (la sugerencia del coordinador) | Renglones con `xid` entre el horizonte anterior y `pg_snapshot_xmin(pg_current_snapshot())` | Exacta para el envío. Pero una transacción de escritura larga **detiene todo el envío** hasta que termine, y el corte de control solo es exacto cuando no hay ninguna transacción de escritura abierta: bajo carga intensa, eso pasó en **23 de 3,298** instantáneas |
| **Diferencia de instantáneas** (recomendada; es el método de PgQ) | Renglones **visibles en la instantánea actual y no en la anterior**: `xid >= pg_snapshot_xmin(anterior) AND NOT pg_visible_in_snapshot(xid, anterior)` | Ninguno de los dos: una transacción larga solo retrasa **sus propios** renglones, y el corte es exacto en cualquier instantánea |

**Cómo funciona:**

```sql
CREATE TABLE app.cloud_outbox (
    position    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    xid         xid8 NOT NULL DEFAULT pg_current_xact_id(),   -- la transacción que lo escribió
    record_type text NOT NULL,
    record_id   text NOT NULL,
    deleted     boolean NOT NULL DEFAULT false
);
CREATE INDEX ON app.cloud_outbox (xid);
```

1. **Escribir.** Un disparador `AFTER INSERT OR UPDATE OR DELETE … FOR EACH ROW` en cada tabla del contrato inserta un
   renglón. Sin candado, sin formatos y sin búsquedas: lo mínimo, para que nunca pueda hacer fallar una venta. Solo
   escribe si cambió alguna columna que viaja (las terminales cambian `devices.last_seen_at` en cada petición).
2. **Leer.** El trabajo de envío abre una transacción `REPEATABLE READ READ ONLY`, toma `S = pg_current_snapshot()` y
   lee los renglones visibles en `S` y no en la instantánea anterior. Arma el lote leyendo cada registro **en esa misma
   instantánea**, con un solo código de formato en Go.
3. **Guardar.** En una transacción aparte guarda el lote (para reenviarlo idéntico) y la nueva «instantánea anterior».
4. **Borrar.** Con el `200`, borra **los renglones de ese lote**, no «hasta su posición»: con este método puede haber
   posiciones menores todavía pendientes.

**Por qué es exacto.** Una instantánea posterior ve todo lo que veía la anterior, y más. Cada transacción confirmada
se vuelve visible en exactamente una de las instantáneas sucesivas, así que sus renglones salen exactamente una vez.
Una transacción deshecha nunca es visible. `xid8` es de 64 bits: no da la vuelta.

**Las versiones siguen funcionando.** Dos cambios del mismo registro se ordenan solos por el candado de su renglón: el
segundo espera a que el primero confirme, y su disparador (que corre después de modificar el renglón) toma una
posición mayor. Por eso **`version = posición + 1` crece con cada cambio del mismo registro**, aunque las posiciones
de registros distintos no sigan el orden de confirmación. Es lo único que el contrato necesita de la versión (§8.5).

**Prueba** (un programa desechable en el clúster aislado):

- 12 escritores durante 20 segundos, de 1 a 3 renglones por transacción, pausas de hasta 14 ms entre inserciones
  (confirmaciones desordenadas) y el 10 % de las transacciones deshechas; un lector cada 5 ms.

| Lector | Confirmados | Leídos | Perdidos | Duplicados | No confirmados leídos |
| --- | --- | --- | --- | --- | --- |
| Horizonte | 28,228 | 28,228 | 0 | 0 | 0 |
| **Diferencia de instantáneas** | 27,837 | 27,837 | **0** | **0** | **0** |
| Cursor por posición, sin candado (en las mismas dos pruebas) | — | — | 62 % y 60 % | 0 | — |

- **El corte de control en la misma instantánea:** en cada una de las **2,942** lecturas, el conteo completo de la
  tabla coincidió con lo enviado acumulado (0 diferencias), aunque solo 21 instantáneas estaban libres de
  transacciones abiertas.

**Qué debe cuidar AD-EL POS** (va en la etapa de implementación, no en el contrato):

- el trabajo de envío con **su propio pool de conexiones** (dos bastan), como el gestor de la licencia desde la L2
  (`L2-D18`), para no quitarle conexiones a la venta;
- si una transacción queda abierta mucho tiempo, solo retrasa sus propios renglones; aun así conviene avisar en la
  pantalla. Hoy el pool principal no tiene `idle_in_transaction_session_timeout` ni `statement_timeout`
  (`database/database.go:17-22`).

Cambio C1 (orden), C2 (versiones) y C14 (borrar lo confirmado).

### 3.2 Frecuencia de los cortes de control (punto 2 del coordinador)

**Una vez al día** (decisión del propietario), en estos momentos:

1. **Al terminar el día comercial:** el primer ciclo de envío después de la «Hora de inicio del día»
   (`inventory_settings.operating_day_cutoff`, 05:00 por omisión) en la zona del restaurante
   (`establishment.timezone`), **más un retraso fijo por instalación** de 0 a 119 minutos, calculado con el
   `server_id` (por ejemplo, los primeros 4 bytes del SHA-256 del `server_id`, módulo 120). Así cada restaurante
   manda su corte siempre a la misma hora, y cientos de restaurantes quedan repartidos en dos horas.
2. **Al terminar la carga inicial** de cada época: el primer corte, en una instantánea posterior a la última parte
   leída de la carga (ver 3.3).
3. **Si la computadora estaba apagada** a esa hora: al arrancar, si el último corte tiene más de 24 horas.

Ya no al cerrar cada turno ni cada hora. Cambio C3.

### 3.3 Los cortes de control sin el candado (punto 2 bis)

**Sí, refleja exactamente lo enviado sin bloquear nada.** El corte se calcula en la **misma** transacción
`REPEATABLE READ` con que se arma el envío (3.1, paso 2) y va al final de ese envío. Lo que la instantánea ve en las
tablas es exactamente lo enviado hasta ahí. La prueba lo confirmó en 2,942 de 2,942 instantáneas.

- **Con el diseño del candado** también funcionaría: en una instantánea `REPEATABLE READ` lo visible de la tabla de
  salida es un prefijo exacto (las posiciones siguen el orden de confirmación), así que leer el conteo y la mayor
  posición visible, sin candado, también es exacto.
- **Una condición nueva, que la nube debe conocer:** con la carga inicial por partes (3.4), un corte solo puede
  calcularse en una instantánea **posterior a la de la última parte** de la carga inicial. Si no, la nube podría tener
  renglones que esa instantánea todavía no veía.
- Costo: 2.8.

Cambio C3.

### 3.4 La carga inicial por partes (punto 3)

**Una sola transacción `REPEATABLE READ` como propone la guía §5 quedaría abierta varios minutos.** Medido con 5.1
millones de renglones sintéticos (los cuatro libros de 2.8 más el historial anterior con los volúmenes reales del
primer restaurante, MODELO §15.2):

- **52.8 s** solo para que PostgreSQL lea y convierta a JSON todo (6.1 GiB de JSON sintético), en una sola instantánea;
- comprimir ese JSON con gzip tomó **149 s** en un núcleo (el texto sintético comprime peor que el real; sirve solo
  como orden de magnitud);
- sin contar el armado de lotes en Go ni guardar unos 1,000 lotes en la base;
- en una computadora de restaurante, de 3 a 10 veces más (**No comprobado**).

**Efecto en el `VACUUM` y en la operación** mientras la instantánea está abierta:

- **`VACUUM` no puede limpiar ningún renglón muerto** de la base que sea posterior a la instantánea. Las tablas que más
  cambian se inflan: cada terminal actualiza `devices` en cada petición y su agente de impresión cada 3 s (`CLAUDE.md:1077`),
  más las sesiones, los eventos y la cocina. Con 10 terminales, decenas de miles de versiones muertas por hora en una
  tabla de pocos renglones.
- **Guardar los ~1,000 lotes en la base** (guía §5) suma cientos de MiB a la base, al WAL y **a cada respaldo**
  mientras se suben (los respaldos programados son `pg_dump` de toda la base: `standalone/backup.go:76-81`).
- Todo eso, en horario de servicio si el restaurante se vincula de día.

**Propuesta: por partes, sin perder ni duplicar nada** (cambio C4):

1. **Al empezar, fijar la instantánea `S0`** (`pg_current_snapshot()`). El flujo `live` sale desde `S0`: su primer
   envío son los renglones visibles después y no en `S0`.
2. **Leer cada tabla por páginas**, cada página en su propia transacción corta, con una llave en orden físico: el
   `sequence` de los libros, la llave primaria del historial, o rangos de páginas (`ctid`). Una página = un lote de
   hasta 5000 registros y 4 MiB. Se arma justo antes de enviarlo y se guarda solo hasta su `200`.
3. **Versiones:** los tipos que solo se agregan, `1`; **los que cambian, también `1`**, porque `live` manda
   `posición + 1` (2 o más). Así cualquier cambio posterior gana, llegue antes o después de su página.
4. **`complete: true`** en el lote de la última página de la última tabla.
5. **Los cortes de control** solo en instantáneas posteriores a la última página (3.3).
6. **El historial anterior** se omite si su lote ya está en `legacy_batches_complete`.

**Por qué no pierde nada.** Lo confirmado antes de `S0` sigue visible en todas las páginas. Lo que cambió o se borró
después de `S0` llega por `live`. Lo confirmado entre `S0` y la lectura de su página llega **dos veces** (en su página
y por `live`): la nube lo resuelve sola, porque es el mismo `id` con la misma versión y el mismo contenido (solo se
agrega) o con una versión menor (`1` contra `posición + 1`). Leer por rangos de `ctid` también es exacto: un renglón
que se mueve de página es uno que cambió después de `S0`, y ese cambio llega por `live`.

**Medido** (cada página con su conversión a JSON, sin paralelismo):

| Página | Tiempo |
| --- | --- |
| 5000 renglones del libro por `sequence` | 84 a 96 ms |
| 5000 renglones del libro anterior por `sequence` | 45 ms |
| 5000 a 8,764 renglones por rango de `ctid` | 38 a 76 ms |
| 5000 renglones por un UUID al azar (sin orden físico) | ≈ 0.5 s: no conviene |

A un lote por segundo (contrato §16.2), 2 millones de registros son unos 400 lotes: unos 7 minutos, con transacciones
de menos de 0.1 s.

### 3.5 Datos de clientes (punto 4)

**Columnas con datos de clientes, por tipo:**

| Tipo | Columnas | Qué son |
| --- | --- | --- |
| `restaurant_accounts` | `name`, `customer_name`, `phone`, `notes` | Nombre de la cuenta (a veces el del cliente), nombre y teléfono del cliente, notas libres de la cuenta |
| `open_accounts` | `name`, `customer_name`, `phone` | Los mismos, sin las notas |
| `legacy_sales` | `account_name`, `note` | Nombre de la cuenta y nota del sistema anterior |
| `legacy_sale_lines` | `notes` | Notas de cada partida del sistema anterior |

- **No hay dirección de clientes en AD-EL POS.** Las únicas columnas `address` son la del restaurante
  (`establishment.address`), la de proveedores (`inventory_suppliers`, no viaja) y la dirección de red de un
  emparejamiento (`device_pairing_requests.source_address`, no viaja).
- `sales_recognitions` **no lleva** datos del cliente.
- **Textos libres que escribe el personal** y que podrían traer datos personales: `payments.reference`,
  `payment_refunds.reason` y `reference`, `account_adjustments.concept` y `reason`, `account_adjustment_voids.reason`,
  `account_cancellations.description`, `cash_shifts.opening_notes`, `cash_operations.concept`, `reference`, `notes` y
  `reason`, `cash_shift_closures.cashier_notes`, `cash_closure_comments.comment` y `unit_cancellation.reason`.
- **Empleados:** `users.username`, `display_name` y `short_name`, y los nombres guardados del sistema anterior
  (`cashier_name`, `authorized_name`, `responsible_name`, `received_name`).

**Lo que viaja de más:**

1. **`restaurant_accounts.notes` no la usa ningún reporte** (ni de los 27 ni de los demás). El nombre y el teléfono
   bastan para identificar una transacción en una aclaración. Se propone **no enviarla**, salvo que el propietario la
   quiera (cambio C13).
2. **La identidad reservada de soporte** (`sa`, `users.support = true`, y el rol reservado) viajaría como un usuario
   más: la siembra la crea en toda instalación (`administration/permissions.go:102-110`). Se propone no enviarla
   (cambio C12).

### 3.6 Los dominios (punto 5)

- **Entorno de prueba y de producción.** El contrato §3.2 dice que `https://cloud.sicrat.com` **es** el entorno
  `test`, y que una nube solo confía en las llaves de licencias de su entorno. Así, prueba y producción no pueden
  compartir `cloud.sicrat.com` sin dos servicios en el mismo nombre. Lo que distingue el entorno, de punta a punta, es
  el `environment` de la licencia: AD-EL POS firma con él, y una nube rechaza otro entorno (`environment_mismatch`).
  Propuesta (cambio C10): que el contrato no ate un nombre a un entorno, que el propietario decida cuál nombre usa cada
  uno cuando exista producción (por ejemplo, producción en `cloud.sicrat.com` y prueba en otro subdominio), y que
  AD-EL POS consulte `GET /api/health` antes de vincular: si su `environment` no es el de la licencia, avisa «Esta
  dirección es de otro entorno» sin gastar la clave.
- **`cloud-admin.sicrat.com`** es solo para el panel: AD-EL POS nunca lo llama.
- **Quién genera la clave.** El contrato dice que la genera la nube (§5.1) a petición del propietario de AD-EL POS
  (§1.2); la guía, que «la dio el personal de AD-EL POS» (§1.1 y §13); los requisitos de la nube, que el dueño la saca
  del portal (`REQUISITOS_ADEL_POS_CLOUD_v3.md` §5.1). Para AD-EL POS da igual: pega una clave. Propuesta de redacción
  en el cambio C11.
- **Sin dirección de producción fija.** AD-EL POS ya tiene el precedente: la compilación de desarrollo usa
  `https://licensing.sicrat.com` y la de producción (`adelpos_production`) deja la dirección vacía y ni siquiera
  compila sin sus llaves (`licensing/trust_development.go:19`, `licensing/trust_production.go`). La dirección de la nube
  seguirá la misma regla: `https://cloud.sicrat.com` en desarrollo y vacía en producción hasta que exista.

### 3.7 La firma (punto 6)

**Dónde va.** Una función nueva en el paquete `licensing`, por ejemplo `(*Manager).SignCloud(message []byte)`, que:

1. pide la llave a `signingIdentity()` (`licensing/manager.go:1020-1032`; la L2 la movió desde la línea 1001 que cita
   el modelo de datos), que se niega con `ErrIdentityUnavailable`, `ErrCopiedInstallation` o `ErrMachineUnverified`;
2. **firma solo si el primer renglón es exactamente** `ADELPOS-CLOUD-V1-LINK` o `ADELPOS-CLOUD-V1-REQ` y el mensaje
   tiene 10 u 12 renglones, sin salto final. Es más estricto que «empieza con `ADELPOS-CLOUD-V1-`», y los prefijos de
   licencias (`ADELPOS-LIC-V1`, `ADELPOS-LICREQ-V1`) nunca pasan;
3. firma con `licensing.SignProof` (`licensing/protocol.go:34-36`) y devuelve la firma **y** el par (`server_id`,
   llave pública) de la misma identidad, para que los encabezados siempre correspondan a la llave que firmó.

La llave privada nunca sale de `licensing`. Si la función se niega, el envío se pausa y la pantalla muestra el mismo
estado que la licencia.

**Vectores verificados:**

| Comprobación | Resultado |
| --- | --- |
| `installation-fixture-a` y `-b` de la nube son las mismas del contrato de licencias que AD-EL POS ya tiene (`contracts/licencias/v1/fixtures/vectors.json`) | Iguales |
| `link_proofs` firmados con `licensing.SignProof` de AD-EL POS | 3 de 3 válidos, **byte por byte** (los otros 3 son casos inválidos a propósito y no coinciden, como deben) |
| `request_signatures` firmados con `licensing.SignProof` | 5 de 5, **byte por byte** |
| Una instalación de prueba **nueva**, creada con `localsetup.EnsureIdentity` y `EnsureLicenseKey`, firma los mensajes de los vectores con su propio par; la referencia los verifica con `VerifySignature` | 6 de 6 válidas; con un byte cambiado, 0 de 6 |

El contenido de las llaves no se copió en ningún lado; la identidad de prueba se borró.

### 3.8 Formatos (punto 7)

| Dato | Cómo lo da hoy AD-EL POS | ¿Cumple el contrato? |
| --- | --- | --- |
| `numeric(p,s)` leído como texto (`::text`) | Siempre con exactamente `s` decimales: `12.50`; `-0.00` sale `0.00`; nunca exponente | **Sí** |
| `numeric` con `to_jsonb` o `row_to_json` | Número JSON sin comillas (`12.50`) | **No:** el contrato pide texto |
| `decimal.Decimal` de Go (`shopspring`) | `String()` quita ceros (`12.5`, válido); `-0` sale `0`; en JSON va entre comillas. Una división deja 16 decimales (`0.3333333333333333`) | **Sí**, si se redondea a la escala de la columna (`StringFixed`) |
| `timestamptz` con `to_jsonb` o `::text` | `2026-12-01T18:00:00.123+00:00` o `2026-12-01 18:00:00.123+00` | **No:** el contrato pide `Z` |
| `timestamptz` leído con `pgx` | Llega en **la zona local del proceso**, aunque la sesión esté en UTC (`database/database.go:22`); `json.Marshal` da `2026-12-01T12:00:00.12-06:00` | **No**, salvo con `.UTC().Format("2006-01-02T15:04:05.000000Z")`: `2026-12-01T18:00:00.120000Z` |
| Escalas del contrato | `(8,2)`, `(14,2)`, `(18,2)`, `(19,3)`, `(19,4)`, `(20,6)`, `(24,10)`: todas acotadas | Sí |

Comprobado con `psql` y un programa en Go con `pgx` en el clúster aislado (con `TZ=America/Mexico_City`). Regla para
la etapa de AD-EL POS: **un solo serializador en Go**, que lea `numeric` como texto o `decimal` y escriba los
instantes en UTC con seis decimales; nunca `to_jsonb`. Correcciones a la guía en el cambio C16.

### 3.9 Los 27 reportes (punto 8)

Son los que declaran el filtro «Datos» y leen también el historial anterior: 27 de 95 reportes registrados (comprobado
con una prueba desechable sobre el registro de `reports/`; lista igual a MODELO §12.6). **24 se reproducen completos;
3 no:**

| Reporte | ¿Con los tipos del contrato? | Qué falta |
| --- | --- | --- |
| Ventas (13): `sales.summary`, `by_day`, `by_week`, `by_month`, `by_hour`, `by_category`, `by_product`, `by_mode`, `dine_in`, `takeaway`, `by_shift`, `accounts`, `evolution` | Sí: `sales_recognitions`, `cash_shifts`, `registers`, `users` y el historial | — |
| `sales.voided_accounts`, `sales.cancellations_by_reason` | Sí: `account_cancellations` con su unión, `restaurant_accounts`, mesas, áreas, usuarios, terminales | La rama «cancelación anterior con motivo libre» (`account.void`) no; pero esa ruta se retiró en la 9F y responde 410 (`operations/handler.go:15-26`). Solo existiría en bases con datos de las etapas 4 a 9C (**No comprobado** en la instalación real, que no se consultó) |
| `products.top`, `products.bottom`, `products.trends` | Sí | — |
| **`products.complements`** («Complementos seleccionados») | **No** | Lee los grupos y opciones de `restaurant_item_versions.quote_line` (`reports/products.go:111-135`). Cambio C8 |
| **`products.quantity_changes`** («Modificaciones de cantidades») | **Parcial** | Agrupa por evento, calcula la cantidad anterior de la partida (con `restaurant_operations.response` o `before.units`) y la mesa o unión del momento (`reports/cancellations.go:371-440`). `unit_cancellation` no trae evento, partida, cantidad anterior ni mesa. Cambio C7 |
| `payments.by_method`, `by_register`, `by_shift`, `by_user`, `by_day`, `list` | Sí: `payments`, `payment_refunds`, `cash_movements`, `cash_shifts`, `registers`, `users`, `restaurant_accounts` | — |
| **`cash.shifts`** («Turnos de caja») | **Casi** | Cuenta los cortes parciales de cada turno en `cash_shift_reports` (`reports/cash.go:219-222`). Cambio C9 |

Fuera de los 27, para el portal: «Existencias» y «Bajo mínimo» salen de `inventory_stock`, `inventory_stock_levels` e
`inventory_items`; los **costos** de esos reportes leen `inventory_valuations`, que no viaja (`reports/inventory.go:294,346`).
Los requisitos solo piden existencias, así que no se propone agregarla.

### 3.10 La L2 (punto 9)

**Nada del contrato choca con la L2.**

| Cambio de la L2 | Relación con la nube |
| --- | --- |
| Estado «hora no confiable» y el `.unlock` | Independientes. El contrato nunca usa la hora para la licencia (§14) y la nube nunca rechaza por la hora. El envío firma `pos_time` con el reloj local: si está mal, la nube avisa (`clock.warning`), que es lo que se quiere. La venta queda bloqueada por la licencia, no por la nube |
| Hora confiable | No cambia con ninguna respuesta de la nube; AD-EL POS no debe usar el `server_time` de la nube (contrato §14) |
| Función `cloud` en `license/status` | Misma regla y mismos 8 motivos que el contrato §15.3 (`licensing/features.go:99-134`). AD-EL POS la evalúa con su hora confiable y la nube con la suya: pueden diferir unos minutos, o más si la nube no tiene la última revisión. En Configuración › Reportes en línea manda lo que diga la nube (`cloud` de cada respuesta), y la diferencia se corrige con `PUT /license` (guía §10) |
| Cupos de caja | Independientes. El envío es un trabajo del servidor: no pasa por `administration.Service.dispatch`, ni por la puerta de la licencia, ni ocupa cupo |
| El gestor de la licencia con su propio pool (`L2-D18`) | El envío debe hacer lo mismo (3.1) |
| La licencia vigente | El punto de confirmación es `estado.json`; `vigente.lic` es una copia para soporte (`licensing/store.go:16-27`). La guía §1.2 debe tomar la licencia del gestor, no de `vigente.lic` (cambio C15) |

### 3.11 Si la nube falla (punto 10)

**Con los cambios propuestos, ningún paso del envío puede detener ni hacer más lenta una venta:**

- dentro de la venta solo se inserta un renglón pequeño por registro (unos 36 µs), sin candado, sin formato y sin
  búsquedas que puedan fallar;
- todo lo demás (leer, armar, comprimir, firmar, hablar con la nube, reintentar) corre en un trabajo de fondo, con su
  propio pool y fuera de cualquier transacción de la venta;
- los cortes y las páginas de la carga inicial son lecturas sin candado (0.25 a 0.64 s una vez al día; menos de 0.1 s
  por página);
- si la nube no responde, los renglones esperan. Son renglones de unos 100 bytes, del orden de miles por día (cada
  cambio de cuenta, cobro, unidad y movimiento): unos MiB al mes en el peor caso (**No comprobado** con la operación
  real).

**Lo que lo arriesga en el contrato o la guía actuales:**

| Punto | Riesgo | Cambio |
| --- | --- | --- |
| Guía §4.2, reglas 2 y 3 | Todos los escritores con `7820148305`: catálogo, configuración, usuarios, terminales e inventario esperando a la venta, y la venta esperándolos; interbloqueos nuevos | C1 |
| Guía §11 y contrato §12.3 | El corte de control con `7820148305` tomado, cada hora y al cerrar cada turno: ventas detenidas mientras se cuentan millones de renglones | C3 |
| Guía §5 | Una transacción `REPEATABLE READ` de minutos y cientos de MiB de lotes en la base (y en los respaldos) | C4 |
| Guía §10 | «Entregar la licencia en cuanto la recibe»: si se hace dentro de la aceptación de la licencia, una nube lenta retrasaría la licencia. Debe ir a la cola del trabajo de fondo | C15 |
| Guía §4.3 («el registro completo… en los formatos de la sección 2») dentro de la transacción | Formatear dentro del disparador puede fallar y deshacer la venta | C1 |

### 3.12 Otras diferencias con AD-EL POS

1. **La guía y el modelo de datos no están en el repositorio de la nube:** `docs/` está en su `.gitignore`. El contrato
   (`contracts/v1/README.md:53`) y el `README.md` remiten a `docs/INTEGRACION_ADEL_POS.md`, que no se puede clonar. Para
   esta revisión se leyó la copia local del proyecto.
2. **Guía §12.1:** las fuentes de `product_code`, `variant_name` y `category_name` (2.4).
3. **Guía §6 y contrato §11.2:** la época no da 32 caracteres hexadecimales (2.3).
4. **Guía §4.3:** en los tipos del contrato solo se borran de verdad productos, variantes y categorías («Quitar datos
   de prueba»: `maintenance/apply.go:92-99`) y los mínimos de inventario (`inventory/stock_levels.go:197`). Ningún tipo
   que solo se agrega se borra: no hay conflicto con `append_only_deleted`.
5. **El nombre de la pantalla:** la guía dice «Configuración › ADEL POS Cloud»; la L2 ya muestra la función como
   «Reportes en línea», igual que los requisitos. AD-EL POS usará «Reportes en línea».
6. **Después de restaurar un respaldo anterior a la vinculación**, la base no sabe que estaba vinculada, pero el par
   (en `identity/`) sí lo está. AD-EL POS puede recuperarla con `GET /status` sin pedir otra clave, si guarda la
   dirección de la nube fuera de la base. Es interno de AD-EL POS; el contrato ya lo permite.

### 3.13 Lo que quedó «No comprobado»

- El costo de los cortes y de la carga inicial en una computadora de restaurante, con disco frío o mecánico.
- La compresión real de los lotes (el texto sintético comprime peor que el real).
- Si la instalación real tiene cancelaciones `account.void` de las etapas 4 a 9C (no se consultó la instalación real).
- El volumen real de renglones de la tabla de salida por día.
- El efecto de `pg_upgrade` en la época (deducido de su documentación, no probado).

---

## 4. Cambios propuestos al contrato

**C1. La tabla de salida sin candado.**

- **Problema:** la guía §4.2 asigna la posición bajo `7820148305` y obliga a todo escritor a tomarlo. Catálogo,
  configuración, usuarios, terminales, cajas, inventario y sus trabajadores tendrían que esperar a las ventas (2.1).
  El contrato §8.5 dice que la posición «sigue el orden de confirmación» y §17.3.1 pide confirmar ese diseño.
- **Propuesta:**
  - Guía §4.2: la posición la asigna una secuencia (`GENERATED ALWAYS AS IDENTITY`); cada renglón guarda
    `xid xid8 DEFAULT pg_current_xact_id()`; un disparador `AFTER … FOR EACH ROW` en cada tabla del contrato escribe
    solo tipo, identificador y borrado, y solo si cambió una columna que viaja; el envío lee los renglones visibles en
    su instantánea y no en la anterior (3.1); ningún escritor toma un candado nuevo.
  - Contrato §8.5: «Se recomienda usar la posición del cambio en la tabla de salida» sin «que sigue el orden de
    confirmación».
  - Contrato §17.3.1: dar por confirmado con este diseño.
- **Motivo:** no pierde ni duplica (probado: 0 y 0 en 27,837 renglones), no detiene ni hace más lenta ninguna venta,
  evita interbloqueos y una transacción larga solo retrasa sus propios renglones.

**C2. La versión de los tipos que cambian.**

- **Problema:** el contrato §8.5 y la guía §5 suponen versiones globales en orden de confirmación (la carga inicial
  manda «`P`»). Sin candado, las posiciones solo crecen **por registro**.
- **Propuesta:**
  - Contrato §8.5: «Tipos que cambian: su `version` crece cada vez que **ese** registro cambia».
  - Guía: la versión de un cambio enviado por `live` es su posición más 1; en la carga inicial, los tipos que cambian
    llevan `1`.
  - Contrato §8.2: aclarar que un registro puede llegar por los dos flujos con contenido igual o con versión menor, y
    que no es un error.
- **Motivo:** el candado de cada renglón ordena los cambios del mismo registro (3.1), que es lo único que necesitan las
  reglas de mayor, igual y menor; y así la carga inicial no necesita conocer ninguna posición.

**C3. Cortes de control: una vez al día y sin candado.**

- **Problema:** el contrato §12.3 y la guía §11 piden calcularlos con `7820148305` tomado, cada hora y al cerrar cada
  turno: detienen las ventas mientras cuentan, y cargan la nube con cientos de restaurantes.
- **Propuesta:** reemplazar en §12.3:
  - «Lo calcula en la misma transacción en que lo escribe en su tabla de salida» por «Lo calcula en la misma
    instantánea con que arma el envío en que viaja, sin candados, y lo pone después de los registros de esa
    instantánea».
  - «Sugerencia: uno cada hora y uno al cerrar cada turno de caja» por: «**Uno al día**: en el primer ciclo después de
    la hora de inicio del día del restaurante (`inventory_settings.operating_day_cutoff`, en `establishment.timezone`)
    más un retraso fijo por instalación de 0 a 119 minutos calculado con su `server_id`; uno al terminar la carga
    inicial de cada época; y, si a esa hora la computadora estaba apagada, uno al arrancar si el último tiene más de
    24 horas».
  - Agregar: «Un corte solo se calcula en una instantánea posterior a la de la última parte de la carga inicial».
- **Motivo:** exacto sin bloquear nada (2,942 de 2,942 en la prueba); 0.25 a 0.64 s con 2.85 millones de renglones;
  decisión del propietario.

**C4. La carga inicial por partes.**

- **Problema:** la guía §5 pide una sola transacción `REPEATABLE READ`: minutos abierta, `VACUUM` detenido y cientos de
  MiB de lotes guardados en la base (3.4).
- **Propuesta:** reescribir la guía §5 con los seis pasos de 3.4 (instantánea `S0` al empezar, páginas en
  transacciones cortas, versión `1`, `complete: true` en la última página, cortes después de la última página,
  historial omitido si ya está completo).
- **Motivo:** cada página es una transacción de menos de 0.1 s; los lotes se arman al enviarse; no se pierde nada y
  los duplicados posibles la nube ya los resuelve.

**C5. La época con semilla propia.**

- **Problema:** la fórmula no puede cambiarse a propósito sin tocar `catalog_epoch` (que obliga a las terminales a
  descargar todo el catálogo), y no cambia al restaurar la carpeta de datos. La guía y el contrato dicen «32
  caracteres hexadecimales».
- **Propuesta:**
  - Contrato §11.2: dar la fórmula solo como ejemplo y quitar «32 caracteres hexadecimales».
  - Guía §6: `md5(semilla ‖ ':' ‖ OID de la base ‖ ':' ‖ system_identifier)`, con una semilla propia de AD-EL POS en
    su tabla de estado; una época nueva a propósito = una semilla nueva.
  - Contrato §11.2: «Restaurar la carpeta de datos completa (una copia, Time Machine, una instantánea de máquina
    virtual) no cambia la época; la nube lo nota con `sequence_conflict`, y la salida es empezar una época nueva a
    propósito».
- **Motivo:** 2.3 (comprobado con el procedimiento real de restauración y con un clúster nuevo).

**C6. El historial importado dos veces.**

- **Problema:** después de restaurar o de reemplazar el historial, la nube puede quedar con dos lotes vigentes y las
  mismas ventas dos veces (2.7).
- **Propuesta:**
  1. Adoptar la propuesta de la nube: al cerrar la carga inicial de una época nueva, un lote de
     `legacy_import_batches` que no llegó en esa época queda como reemplazado; sus filas `legacy_*` se conservan y
     dejan de contar en los reportes.
  2. Contrato §9.7 y §11.5: la nube respeta el `status` que envía AD-EL POS en cualquier época: un lote con
     `status: "replaced"` deja de contar y sale de `legacy_batches_complete`, que solo lista lotes completos y no
     reemplazados.
  3. Contrato §9.7: enviar también `replaced_by` en `legacy_import_batches`.
  4. Guía: AD-EL POS empieza una época nueva (semilla nueva) después de importar o reemplazar el historial estando
     vinculado.
- **Motivo:** cubre los cuatro casos reales (reemplazo sin restaurar, y las tres formas de restaurar) con mecanismos
  que ya existen.

**C7. `unit_cancellation`: campos para «Modificaciones de cantidades» y la mesa del momento.**

- **Problema:** con los campos actuales no se puede agrupar por cancelación, calcular la cantidad anterior de la
  partida ni mostrar la mesa o unión del momento (3.9, 2.6). Además, la guía §12.1 da fuentes incompletas (2.4).
- **Propuesta:** agregar al contrato §10.1, todos opcionales:

  | Campo | Tipo | Qué es |
  | --- | --- | --- |
  | `event_id` | `uuid` | El evento de `restaurant_events` que la canceló (agrupa las unidades de una misma cancelación) |
  | `item_id`, `version_id` | `uuid` | La partida y su versión |
  | `quantity_before` | `integer` | Las unidades activas de esa partida en la cuenta antes del cambio |
  | `table_id`, `table_name`, `table_union_id`, `table_union_name` | `uuid`, `text` | La mesa y la unión en ese momento |

  En la guía §12.1: código, variante y categoría de `restaurant_orders.pricing_snapshot`, con la receta de
  `payments/recognition.go:157-182`.
- **Motivo:** son datos que AD-EL POS tiene en la transacción de la cancelación, y evitan enviar las tablas de uniones.

**C8. «Complementos seleccionados»: un tipo nuevo.**

- **Problema:** el reporte necesita los grupos y las opciones de cada partida vendida, que están en
  `restaurant_item_versions.quote_line` y no viajan (3.9).
- **Propuesta:** tipo `restaurant_item_versions`, «Solo `id`, `item_id`, `version`, `quote_line`, `created_at`»,
  **solo se agrega** (la tabla solo recibe `INSERT`: `operations/confirmations.go:112`). `sales_recognitions.version_id`
  ya apunta a él. No incluir `request`, que lleva las indicaciones libres de la partida.
- **Motivo:** el reporte de la nube sería la misma consulta que la de AD-EL POS. La alternativa es dejarlo fuera del
  portal.

**C9. Los cortes parciales de cada turno.**

- **Problema:** «Turnos de caja» cuenta los cortes parciales en `cash_shift_reports`, que no viaja.
- **Propuesta:** tipo `cash_shift_reports`, «Solo `id`, `shift_id`, `kind`, `sequence`, `previous_report_id`,
  `covered_from`, `covered_to`, `created_by`, `device_id`, `operation_id`, `created_at`», solo se agrega (solo
  `INSERT`: `payments/cash_reports.go:362`). Sin `snapshot`, que es el documento completo del corte.
- **Motivo:** completa el reporte con poco volumen.

**C10. Entorno y dirección.**

- **Problema:** el contrato §3.2 ata `cloud.sicrat.com` al entorno `test`, y el propietario decidió que el servicio es
  `cloud.sicrat.com`.
- **Propuesta:**
  - Contrato §3.2: «El entorno de una nube lo dice `GET /api/health`. Cada entorno tiene su propio nombre; hoy,
    `cloud.sicrat.com` es `test`».
  - Contrato §3.2 o guía §1: AD-EL POS consulta `GET /api/health` antes de vincular y, si el entorno no es el de su
    licencia, lo dice sin gastar la clave.
  - El propietario decide los nombres de cada entorno cuando exista producción.
- **Motivo:** una nube confía solo en las llaves de su entorno; dos entornos no pueden compartir un nombre sin dos
  servicios distintos.

**C11. Quién genera la clave.**

- **Problema:** el contrato, la guía y los requisitos dicen cosas distintas (3.6).
- **Propuesta:** contrato §5.1: «La genera la nube, desde el panel de administración o, cuando exista, desde el
  portal del dueño»; guía §1.1: «La clave de conexión de la sucursal».
- **Motivo:** el punto de venta no depende de quién la genera.

**C12. Lo que nunca se envía y el esquema de origen.**

- **Problema:** el contrato §9.1 dice «esquema 31», §9.8 no menciona la tabla nueva de la L2, y la identidad reservada
  de soporte viajaría como usuario.
- **Propuesta:**
  - §9.1: «esquema 32 (sin cambios en las tablas del contrato desde el 31)»;
  - §9.8: agregar `license_used_unlocks`;
  - §9.4: `users` y `roles` no incluyen la identidad reservada de soporte (`users.support`) ni el rol reservado
    (`roles.reserved`).
- **Motivo:** 2.5 y 3.5.

**C13. Las notas de las cuentas.**

- **Problema:** `restaurant_accounts.notes` es texto libre (puede traer datos personales) y ningún reporte la usa.
- **Propuesta:** §9.5: «`restaurant_accounts`: todas, salvo `notes`». **Lo decide el propietario.**
- **Motivo:** el nombre y el teléfono bastan para una aclaración; menos datos personales en la nube.

**C14. Borrar de la tabla de salida solo lo confirmado** (guía §8).

- **Problema:** «Después del `200` se pueden borrar los renglones hasta la posición de ese lote». Con C1, puede haber
  posiciones menores todavía pendientes.
- **Propuesta:** «Después del `200` se borran los renglones de ese lote».
- **Motivo:** no perder renglones de transacciones que confirmaron tarde.

**C15. La firma y la licencia** (guía §3, §1.2 y §10).

- **Problema:** la guía sugiere revisar solo el primer renglón, toma la licencia de `vigente.lic` y no dice que la
  entrega a la nube va aparte de la aceptación de la licencia.
- **Propuesta:**
  - §3: la función de firma comprueba que el primer renglón sea exactamente `ADELPOS-CLOUD-V1-LINK` o
    `ADELPOS-CLOUD-V1-REQ`, con 10 u 12 renglones, y devuelve el par con que firmó.
  - §1.2: «la licencia vigente del gestor de la licencia».
  - §10: «se encola y la envía el trabajo de fondo».
- **Motivo:** 3.7 y 3.11.

**C16. Formatos** (guía §4.3, o una nota en el contrato §2.4).

- **Problema:** las formas más directas de serializar en PostgreSQL y en Go no cumplen el contrato (3.8).
- **Propuesta:** «No usar `to_jsonb` ni `row_to_json` para armar `data`: dan números JSON y desplazamientos
  `+00:00`. En Go, los instantes con `.UTC()` y seis decimales, y los importes redondeados a la escala de su columna».
- **Motivo:** evita registros en cuarentena por `invalid_value`.

---

## 5. Lo que AD-EL POS tendría que construir

| # | Qué | Tamaño | Depende de |
| --- | --- | --- | --- |
| 1 | **Migración 0033:** la tabla de salida, sus disparadores en las ~50 tablas del contrato (solo si cambia una columna que viaja), la tabla de estado de la nube (dirección, vinculación, semilla y época, instantánea anterior, avance de la carga inicial, secuencias) y la cola de lotes | Mediano | C1, C2 |
| 2 | **El armado de lotes:** lectura por diferencia de instantáneas y un serializador único con las columnas de `record-types.json` y los formatos del contrato | Grande | 1, C16 |
| 3 | **La carga inicial por partes**, con el historial omitido si ya está completo | Mediano | 2, C4 |
| 4 | **La época:** semilla, comprobación al arrancar y antes de cada lote, y reinicio de secuencias y carga | Chico | 1, C5 |
| 5 | **La firma:** `licensing.SignCloud` y sus pruebas con los vectores | Chico | — |
| 6 | **El trabajo de envío en segundo plano:** desafío, firma, gzip, un lote a la vez por flujo, `live` primero, reintentos con espera creciente, `Retry-After`, la tabla de códigos (contrato §7.2), su propio pool de conexiones | Grande | 2, 5 |
| 7 | **`unit_cancellation`** en los tres caminos, **`open_accounts`** en cada ciclo y **el corte de control diario** | Mediano | 2, C3, C7 |
| 8 | **La entrega de la licencia** (`PUT /license`): al aceptar cada revisión nueva (en línea o con archivo) y al arrancar si la nube tiene una menor | Chico | 6 |
| 9 | **Configuración › Reportes en línea:** rutas de Go con su permiso y auditoría, la pantalla (vincular, estado, avance de la carga, avisos, desconectar) y la dirección por compilación (vacía en producción) | Mediano | 6, C10 |
| 10 | **Las pruebas:** vectores (secciones 1 a 7 y 13) con el código de AD-EL POS; nube local (`scripts/dev-db.sh`, `scripts/e2e-local.sh`) con corte de internet, lote repetido, restauración y vinculación sin `cloud`; y la prueba final contra `cloud.sicrat.com` con una licencia de prueba con `cloud` | Mediano | Todo |

**Estimación: dos etapas.**

- **Primera, grande:** del 1 al 8, con las pruebas de vectores y de nube local.
- **Segunda, mediana:** la pantalla, la prueba contra `cloud.sicrat.com`, el instalador de Windows, la documentación y
  la regresión.

Antes de la primera conviene tener publicado el contrato `v1.0.0` con los cambios aceptados, para copiar
`contracts/v1/` sin cambios.
