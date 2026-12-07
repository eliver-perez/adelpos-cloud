# Respuesta de AD-EL POS a la candidata 2 del contrato de ADEL POS Cloud (`v1.0.0-rc.2`)

07/12/2026. Revisión hecha contra:

- **AD-EL POS:** `main` `0b96cb53` (servidor 0.19.0, esquema 32), leído en un árbol de trabajo aparte y sin ramas.
- **ADEL POS Cloud:** etiqueta `v1.0.0-rc.2` (commit `1ab9974`), clonada fuera del repositorio de AD-EL POS.

Las pruebas corrieron en un clúster aislado (puerto 55499) con bases desechables. No se tocó la instalación real ni
ninguno de los dos repositorios.

---

## Veredicto: dos correcciones, las dos solo de texto

Todo lo demás de la candidata 2 queda **confirmado**, incluida la precisión del propietario sobre las columnas
excluidas (sección 5). Ninguna de las dos correcciones cambia un esquema, `record-types.json`, la referencia en Go ni
un vector: solo dos párrafos del contrato y su eco en la guía.

**Una propuesta para no hacer una candidata 3.** La precisión del propietario ya cambia el texto de la sección 8.6
para la `v1.0.0`. Las dos correcciones pueden entrar en esa misma pasada, si el propietario lo prefiere. Lo decide
él.

### Corrección 1. `quantity_before` se cuenta por versión, no por partida

- **Dónde:** contrato, sección 10.1 (campos `item_id`, `version_id` y `quantity_before`, y el párrafo que les sigue).
  También la guía 12.1.
- **Problema:** el contrato define `quantity_before` como «las unidades activas que tenía **esa partida** en la
  cuenta antes del cambio». En AD-EL POS la «partida» es `restaurant_items` (el `item_id`). Pero las cuentas, las
  operaciones y el reporte cuentan **por versión**:
  - el renglón de la cuenta se agrupa por versión (`operations/accounts_read.go:236-243`, `GROUP BY v.id, …, u.state`);
  - cancelar y editar toman las unidades activas **de esa versión** en la cuenta (`operations/amendments.go:38-40`);
  - cancelar la cuenta agrupa por versión (`operations/account_cancellation.go:113-131`);
  - «Modificaciones de cantidades» da un renglón por versión (`reports/cancellations.go:386-410`).

  Una cuenta puede tener la misma partida en **dos versiones activas**. Pasa así: se divide la cuenta, se edita la
  partida en una de las dos (sus unidades pasan a la versión nueva) y después se vuelven a juntar. Dividir y combinar
  mueven las unidades sin cambiarles la versión (`operations/transfers.go:163`, `operations/merges.go:61`). Si esa
  cuenta se cancela completa, AD-EL POS manda un `quantity_before` por versión. Si la nube lo leyera por partida
  (`item_id`) y agrupara la cancelación por `event_id` e `item_id`, la «cantidad nueva» le saldría mal, incluso
  negativa.
- **Corrección concreta** (sección 10.1):
  - `item_id`, `version_id`: «La partida de la unidad (`restaurant_items`) y la versión de esa partida con que se
    canceló la unidad (el `id` de su `restaurant_item_versions`)».
  - `quantity_before`: «Las unidades activas **de esa versión** (`version_id`) que tenía la cuenta antes del cambio:
    el renglón de la cuenta tal como lo muestra AD-EL POS».
  - Agregar al párrafo final: «Una cancelación se reporta con un renglón por cada `event_id` y `version_id`: sus
    unidades canceladas son las que traen ese par, y la cantidad nueva es `quantity_before` menos ese número».
- **Motivo:** es la misma regla del reporte de AD-EL POS, así que los dos reportes cuadran. Además, es lo que
  AD-EL POS tiene en la transacción de cada uno de los tres caminos (sección 3, precisión 10).

### Corrección 2. `quote_line` también trae las indicaciones libres de la partida

- **Dónde:** contrato, sección 9.5 (el párrafo de `restaurant_item_versions`: «nunca `request`, que trae las
  indicaciones libres de la partida») y sección 9.8. Su eco está en la guía 4.3, 14 y 1.4, y en `CAMBIOS.md` 4.1
  (precisión 11).
- **Problema:** el texto da a entender que las indicaciones libres no viajan. Sí viajan, dentro de `quote_line`:
  - cada nivel del desglose lleva `notes` (el texto libre de preparación, hasta 500 caracteres) y `quick_notes`
    (las indicaciones rápidas, con su `text`). Fuentes: `catalog/quote_models.go:151,154` y `:109-113`;
  - se copian de la personalización al cotizar (`catalog/calculator.go:169`) y al editar
    (`operations/amendments.go:116-131`).

  `request` trae la misma personalización. Excluirlo evita mandar los datos dos veces, pero no evita mandar el texto.
  El error venía de mi propia propuesta C8 (`RESPUESTAS_CONTRATO_NUBE.md` §4), que daba el mismo motivo.
- **Corrección concreta** (sección 9.5): «… nunca `request`, la petición con que se capturó la partida: lo que
  necesitan los reportes ya está en `quote_line`. `quote_line` trae, además de la cotización, **las indicaciones de
  preparación** que escribió el personal (`notes` y `quick_notes`, en la partida y en cada componente)». En la guía
  1.4, agregar «las indicaciones de preparación de los productos» a los textos libres del aviso.
- **Alternativa, si el propietario no quiere que esas indicaciones viajen:** que AD-EL POS quite `notes` y
  `quick_notes` de `quote_line` antes de enviarla. Eso contradice el «viaja tal cual» de la precisión 11, así que
  también sería un cambio de texto. El reporte «Complementos seleccionados» no las usa. Recomiendo la primera
  opción, que sigue la decisión de C13: el dueño ya ve esos textos en su punto de venta.
- **Motivo:** el contrato debe decir con exactitud qué datos viajan, sobre todo los textos libres que puede escribir
  el personal.

### Una corrección a mis respuestas de la candidata 1 (no al contrato)

En `RESPUESTAS_CONTRATO_NUBE.md` §3.4 escribí: «leer por rangos de `ctid` también es exacto». **No lo es** con el
filtro del disparador que propuse en la misma respuesta. La sugerencia de la nube en la guía 5 tiene razón: lo
comprobé con una prueba que pierde renglones (sección 4, sugerencia 1). La regla exacta está ahí. No cambia el
contrato.

---

## 1. La copia

| Comprobación | Resultado |
| --- | --- |
| `cd contracts/v1/reference && go test ./...` | `ok adelpos.example/cloud-contract 0.656s` |
| `git diff v1.0.0-rc.1 v1.0.0-rc.2 -- contracts/v1/` | 64 archivos de `contracts/v1/`. El contrato cambia en 350 renglones; todo está en la tabla de la sección 2 |
| Regenerar los vectores (`go run ./generate-fixtures -out …`) | Idénticos byte por byte a `fixtures/vectors.json` |
| Los 18 casos y escenarios nuevos o cambiados que cita `CAMBIOS.md` | Están todos en `vectors.json` |
| `docs/` en la etiqueta | Ya está versionada: la guía, `MODELO_DATOS_PARA_NUBE.md` y `RESPUESTAS_CONTRATO_NUBE.md` |

**Las columnas, contra el esquema 32 real.** Apliqué las 32 migraciones de `main` en una base desechable. Comparé
los 52 tipos que copian una tabla: `columns` más `excluded` de `record-types.json` contra las columnas reales.

**Cero diferencias** en nombres, tipos, precisión y escala de cada `numeric` y obligatoriedad. Entre ellas están los
dos tipos nuevos y `legacy_import_batches.replaced_by`. Los cuatro esquemas de `schemas/records/` que cambiaron
(`unit_cancellation`, `restaurant_item_versions`, `cash_shift_reports` y `legacy_import_batches`) coinciden con
`record-types.json`: las mismas propiedades, y `required` igual a las columnas no nulas.

---

## 2. Sección 2 de `CAMBIOS.md`: C1 a C12 y C14 a C16

Cada cambio quedó **como se propuso y en todas sus piezas**. Revisé el contrato en el diff, la guía completa, los
esquemas, `record-types.json`, la referencia y los vectores.

| Cambio | Cómo quedó | Observación |
| --- | --- | --- |
| **C1.** Tabla de salida sin candado | Contrato 1.1, 8.2, 8.5 y 17.3. Guía 4.2 (secuencia, `xid8`, disparador mínimo, lectura por diferencia de instantáneas, los cuatro pasos) y 4.4 | Igual que lo propuesto |
| **C2.** Versión por registro | Contrato 8.5, el bloque nuevo de 8.2 y el anexo A. Guía 4.3 y 5. `batch.schema.json` (la descripción de `version`). Vector `same_record_by_both_streams` | Igual. La nube agregó las precisiones 1 y 2 (sección 3) |
| **C3.** Un corte al día, sin candado | Contrato 12.3 (la instantánea del envío, el diario, el de la carga, el de arranque y las dos condiciones), 12.4, 8.2 y 1.2. Guía 11. Vectores `after_the_initial_load` y `not_compared_before_history_completes` | Igual. Se agregó «mientras la carga inicial no termina, no se calcula ningún otro corte»: es coherente, porque antes del cierre la nube no compara |
| **C4.** Carga inicial por partes | Guía 5, los seis pasos | Igual, con la advertencia del `ctid` (sección 4, sugerencia 1) |
| **C5.** Época con semilla propia | Contrato 11.2 (fórmula de ejemplo, sin «32 hexadecimales», los casos de la época nueva a propósito, la carpeta de datos), 1.1, 8.4, 11.3 y el anexo A. Guía 6 | Igual. La forma de UUID (36 caracteres con guiones) cabe en `[A-Za-z0-9._:-]{1,128}` |
| **C6.** Lotes del historial reemplazados | Contrato 9.7, 11.5, 8.2, 11.2, 11.4, 12.4, 13 y el anexo A. Guía 6, 5 y 4.3. `replaced_by` en el esquema, `record-types.json` y `recordtypes_gen.go`. Los cuatro escenarios `legacy_…` | Igual, y coincide con el código: el reemplazo pone `status='replaced'`, `replaced_at` y `replaced_by` (`legacyimport/write.go:306-307`) y borra las filas del lote anterior en la misma transacción (`write.go:236`) |
| **C7.** Ocho campos de `unit_cancellation` | Contrato 10 y 10.1. Guía 12.1, con la receta de `pricing_snapshot` (`payments/recognition.go:157-182`). Esquema, `record-types.json`, `recordtypes_gen.go` y los vectores | Igual. Falta la precisión de `quantity_before` (**corrección 1**) |
| **C8.** `restaurant_item_versions` | Contrato 9.5 y 9.8. Guía 4.3 y 14. Esquema nuevo, `record-types.json` y `annex-columns.json`. `schemas_test.go` espera 55 tipos. Los tres casos de vectores | Las columnas son las propuestas. El motivo de excluir `request` es inexacto (**corrección 2**) |
| **C9.** `cash_shift_reports` | Contrato 9.5 y 9.8. Guía 4.3 y 14. Esquema, `record-types.json`, el anexo y los vectores | Igual |
| **C10.** Entorno y dirección | Contrato 3.2, 6.4 y 1.2. Guía 1.2, 1.3 y 15.3. `responses.schema.json`, `openapi.yaml`. `client.go` (`HealthURL`, `Health`, `EnvironmentMatches`) con su prueba | Igual |
| **C11.** Quién genera la clave | Contrato 5.1. Guía 1.1 | Igual |
| **C12.** Lo que nunca se envía y el esquema | Contrato 9.1, 9.4, 9.8, 8.1 y 12.3. Guía 4.2 y 14. `pos_schema_version: 32`, `annex_schema_version: 31` | Igual. Lo confirma la comparación de columnas de la sección 1 |
| **C14.** Borrar solo lo confirmado | Guía 4.2 (paso 4) y 8 | Igual |
| **C15.** La firma y la licencia | Guía 3 (primer renglón exacto, 10 o 12 renglones, devuelve el par), 1.2 (la licencia del gestor) y 10 (encolada) | Igual |
| **C16.** Formatos | Contrato 2.4 (la nota «Cuidado al armar `data`») y 18. Guía 4.3 y 15.1. Vectores `json_number_from_to_jsonb` e `instant_with_zero_offset` | Igual |

**C13**, no aplicado por decisión del propietario: correcto. `restaurant_accounts` sigue con todas sus columnas
(`record-types.json`, sin `excluded`).

---

## 3. Sección 4.1: las once precisiones

| # | Precisión | ¿Confirmada? | Fuente en AD-EL POS |
| --- | --- | --- | --- |
| 1 | En la carga inicial, la misma versión con otro contenido no deja alerta en los tipos que cambian | **Sí** (detalle abajo) | Diseño de la guía 4.2 y 5; prueba de la sección 4 |
| 2 | La versión de la carga inicial debe ser **menor** que cualquiera de `live` | **Sí.** La posición sale de una identidad que empieza en 1, así que `live` manda 2 o más y la carga manda 1 | Guía 4.2 y 4.3 |
| 3 | Los borrados de las filas `legacy_*` de un lote reemplazado no se envían | **Sí.** El reemplazo las borra (`legacyimport/write.go:236`). Sin disparador en esas tablas (sugerencia 2 de la sección 4) nunca llegan a la tabla de salida. Y el serializador nunca manda `deleted: true` en un tipo que solo se agrega | `write.go:232-238` |
| 4 | Un renglón de `legacy_import_batches` que llega borrado deja su lote como reemplazado | **Sí**, y con AD-EL POS nunca pasa: ningún código borra renglones de esa tabla, solo cambia su `status` | 0 `DELETE FROM app.legacy_import_batches` en `backend/`; `write.go:306` |
| 5 | Un lote reemplazado que vuelve con `completed` queda vigente al cerrarse la carga, no antes | **Sí.** Coincide con el caso real de restaurar un respaldo tomado entre la importación y el reemplazo: en la época nueva llega `A` con `completed` y no llega `B` | Contrato 11.5; `write.go:306` |
| 6 | Un registro puede citar al usuario reservado de soporte, que no viaja | **Sí.** El usuario de soporte puede operar, así que aparece en `created_by`, `author_id` y otras columnas | `users.support`, `roles.reserved` (esquema 32, columnas excluidas en `record-types.json`) |
| 7 | El corte cuenta solo los renglones que viajan | **Sí.** Si un corte incluye `users` o `roles`, AD-EL POS cuenta sin `support` ni `reserved`. Las cuatro tablas de dinero viajan completas | Las mismas |
| 8 | El corte va al final del **último** lote de su instantánea; el de la carga, solo después del `200` de `complete: true` | **Sí.** AD-EL POS guarda juntos todos los lotes de una lectura (guía 4.7), así que sabe cuál es el último. El corte de la carga se calcula en el primer ciclo de `live` después de ese `200`: su instantánea es posterior a la última página | Guía 4.2 (paso 3), 4.7 y 11 |
| 9 | `GET /api/health` fuera de `/api/v1`; un rechazo al vincular no gasta la clave, pero sí cuenta como intento | **Sí.** Coincide con la sección 5.4 del contrato (el desafío se consume y la clave no). La dirección que guarde AD-EL POS terminará en `/api/v1`, como exige `HealthURL` (`reference/client.go:239-251`) | Contrato 4, 5.4 y 6.4 |
| 10 | `event_id`, `item_id`, `version_id` y `quantity_before` existen en **toda** cancelación | **Sí, en los tres caminos**, con la precisión de la corrección 1 (detalle abajo) | Abajo |
| 11 | El contrato no define las claves de `quote_line` | **Sí.** Viaja como está en la base. Su profundidad máxima es 29 niveles (abajo), dentro de los 32 que admite la sección 2.4. Lo que trae se precisa en la **corrección 2** | `catalog/quote_models.go:124-163`, `catalog/calculator.go:125` |

### Precisión 1, en detalle

**Es coherente** con la carga por partes (versión `1`) y con `live` (posición más 1).

- **Cuándo pasa.** Un renglón se lee dos veces por `history` solo si cambia de página entre dos lecturas, y eso solo
  puede pasar leyendo por `ctid`.
- **Por qué la nube puede conservar el primero sin perder nada.** Si el contenido que viaja cambió, ese `UPDATE` sí
  escribió su renglón de salida: el disparador filtra por columnas que viajan, y el contenido distinto es justamente
  una columna que viaja. Ese cambio llega por `live` con la posición más 1 (2 o más) y gana, llegue antes o después.
- **El orden no importa:**
  - si `live` llega primero, las dos copias de `history` (versión 1) son menores y se ignoran;
  - en una época nueva, el primer envío reemplaza sin comparar (11.4), y lo siguiente se compara normalmente.
- **Con la regla de la sección 4**, AD-EL POS nunca lee por `ctid` un tipo que cambia. Para AD-EL POS, este caso
  no ocurre. La precisión queda como tolerancia de la nube, sin costo.

### Precisión 10, en detalle: los tres caminos

En los tres caminos, AD-EL POS tiene los cuatro campos dentro de la transacción de la cancelación. En la carga
inicial también puede sacarlos de lo que ya quedó escrito, para las cancelaciones anteriores a la etapa de la nube.

| Campo | `item.cancelled` (cancelar unidades) | `item.modified` (reducir al editar) | `account.cancelled` (cancelar la cuenta) |
| --- | --- | --- | --- |
| `event_id` | El `id` del evento lo genera Go (`newID()`) y lo inserta en la misma transacción (`operations/queries.go:66-72`). Una cancelación es un solo evento | Igual | Igual: **un evento para todas las partidas** (`account_cancellation.go:243-250`). Todas las unidades de la cuenta llevan el mismo `event_id` |
| `item_id` | `restaurant_item_units.item_id`, `NOT NULL` (`0004_restaurant_operations.sql:130`) | Igual | Igual, para cada unidad |
| `version_id` | `restaurant_item_units.version_id`, `NOT NULL` (`0004:131`). Es la versión de la partida pedida (`input.VersionID`), porque solo se cancelan unidades de esa versión (`cancellations.go:44`, `amendments.go:38-40`) | La versión **anterior**. Las unidades canceladas conservan su `version_id`; solo las que siguen pasan a la versión nueva (`amendment_persistence.go:41-48` contra `:56-57`). Es `before.version_id` del evento (`amendments.go:313-314`) | Su propia `version_id`. Las unidades se agrupan por versión (`account_cancellation.go:113-131`), y cada grupo va en `before.lines[]` con su `version_id` |
| `quantity_before` | Las unidades activas de esa versión en la cuenta antes: `len(units)` de `heldUnits` (`cancellations.go:44`). Ya escrito: `restaurant_operations.response` (la cuenta como quedó, `NOT NULL`, `0004:89`), sumando el renglón activo de esa versión más las canceladas. Es la receta del reporte (`reports/cancellations.go:410-417`) | `len(before.units)` del evento: todas las activas de esa versión (`amendments.go:197`, `:317`) | `len(before.lines[i].units)` del grupo de esa versión. **Para cada partida:** el renglón de `before.lines` cuyo `version_id` es el de la unidad da `item_id` (en su registro de versión), `version_id` y `quantity_before` |

**Siempre están, también en el historial de cancelaciones:**

- **Solo esos tres caminos cancelan unidades.** Son los únicos `UPDATE … SET state='cancelled'` de
  `restaurant_item_units` (`cancellations.go:71`, `amendment_persistence.go:43`, `account_cancellation.go:192`).
- **La forma de los eventos no ha cambiado desde la etapa 5** (`9a53e48c`): `item.cancelled` con
  `after.unit_ids`, e `item.modified` con `before.units` y `after.cancelled_unit_ids`. La respuesta de cada
  operación trae `lines` con `version_id`, `state` y `quantity` desde entonces (`operations/models.go`, tipo
  `ConfirmedLine`). `account.cancelled` existe desde la 9D (`7e0c9bb4`) con `before.lines`.
- **Ningún código borra `restaurant_events` ni `restaurant_operations`.** «Quitar datos de prueba» solo toca el
  catálogo.
- **Se resuelve un punto que la guía 16.3 tenía abierto.** El evento antiguo `account.void` **nunca canceló
  unidades**: solo anulaba cuentas sin productos activos (`7e0c9bb4~1:backend/internal/operations/accounts_write.go:307-309`).
- **La mesa y la unión** no siempre existen (cuentas para llevar, o sin mesa). Por eso son opcionales, como dice el
  contrato. De dónde tomarlas: sugerencia 6 de la sección 4.

---

## 4. Sección 4.2: las seis sugerencias de la guía

### Sugerencia 1. `ctid` y el filtro del disparador: **adaptarla, con una regla exacta**

**La nube tiene razón: la combinación pierde renglones.** Un `UPDATE` que solo cambia columnas que no viajan (o
ningún valor) crea una versión nueva del renglón sin dejar renglón de salida. Si esa versión cae en una página ya
leída y la vieja estaba en una sin leer, el registro no llega por ningún flujo.

**Prueba** (clúster aislado, tabla desechable):

- **La tabla y el disparador:** 50,000 renglones con llave UUID; un disparador con el filtro de la guía 4.2 (solo
  escribe si cambió la columna que viaja); carga en 10 partes.
- **El trabajo del restaurante entre dos partes:**
  - se borran 300 renglones y corre `VACUUM`, que deja espacio libre en páginas ya leídas;
  - 2,000 renglones cambian **solo** una columna que no viaja;
  - 200 cambian una columna que viaja;
  - entran 100 nuevos.
- **Cómo se mide:** perdido es un renglón que existe al final y no llegó ni por `history` ni por `live`, con
  `live` como la diferencia de instantáneas desde `S0`.

| Lectura de la carga | Disparador | Perdidos (de 48,000) | Leídos dos veces por `history` |
| --- | --- | --- | --- |
| Rangos de `ctid` | Con filtro | **517** y **539** (dos corridas) | 220 y 202 |
| Rangos de `ctid` | Sin filtro | 0 | 191 |
| **Llave primaria** | Con filtro | **0** y **0** | **0** y **0** |

**Qué tablas corren el riesgo:**

- **Las 27 tablas de tipos que cambian** reciben `UPDATE`, y varias en columnas que no viajan:
  - `devices.last_seen_at` en cada petición;
  - `catalog_products.availability`;
  - `users.pin_set_at` y otras.
- **Las 25 tablas de tipos que solo se agregan no reciben ningún `UPDATE`.** No hay `UPDATE` ni
  `ON CONFLICT … DO UPDATE` sobre ellas en `backend/`. Su único borrado es el de las filas `legacy_*` de un lote
  reemplazado, que empieza una época nueva (sugerencia 5).

**Regla exacta para AD-EL POS:**

1. **Tipos que cambian (27): siempre por su llave primaria, nunca por `ctid`.**
   - Por páginas `WHERE (llave) > $última ORDER BY llave LIMIT n`, cada una en su propia transacción corta. Las
     llaves compuestas (`inventory_stock` e `inventory_stock_levels`) se comparan como fila.
   - Es exacta porque las llaves nunca cambian: no hay `UPDATE` de `id`, `code`, `item_id` ni `warehouse_id`.
   - Un renglón que existía en `S0` se lee exactamente una vez, cambie o no de página.
   - Lo que se crea, cambia o borra después de `S0` deja su renglón de salida, porque `INSERT` y `DELETE` nunca se
     filtran, y llega por `live`.
2. **Tipos que solo se agregan (25):** por su llave de orden (`sequence` en los libros, la llave primaria en el
   historial) o por rangos de `ctid`. Sus renglones nunca cambian de página. AD-EL POS lo fija con una prueba que
   falle si aparece un `UPDATE` o un `ON CONFLICT … DO UPDATE` sobre esas tablas.
3. **El disparador conserva su filtro**, también durante la carga. Quitarlo obligaría a cada disparador a consultar
   el estado de la carga, una búsqueda dentro de la venta, y llenaría la tabla de salida con cada
   `devices.last_seen_at`.
4. **AD-EL POS no corre `VACUUM FULL`, `CLUSTER` ni `pg_repack`** (0 en `backend/`, `scripts/` y `ops/`). Con la
   regla 1 solo importaría en las tablas leídas por `ctid`, que nunca se reescriben.
5. **La comprobación que propone la guía, adoptada.** El corte posterior a la carga inicial trae el conteo de cada
   tabla que se leyó en más de una página (sin sumas; `users` y `roles` sin la identidad de soporte). Una pérdida se
   vería ese mismo día.

**Costo de leer por llave.** En una tabla con las 21 columnas de `restaurant_accounts`, 400,000 renglones (101 MB) y
llaves UUID al azar:

- por llave: de **28 a 46 ms** por página de 5000, convertida a JSON, después de reiniciar PostgreSQL;
- por `ctid`: unos 14 ms por cada 3,330 renglones.

El «≈ 0.5 s» que reporté en la candidata 1 era otro caso (5 millones de renglones del libro, sin orden físico). Con
el límite de un lote por segundo, la diferencia no se nota.

**Para la guía** (no bloquea la `v1.0.0`): en el paso 2 de la sección 5, cambiar «o rangos de páginas (`ctid`)» por
la regla de arriba, y quitar el párrafo que da por exacta la lectura por `ctid` de una tabla que cambia.

### Sugerencia 2. Que la tabla de salida no crezca sin vincular: **adaptarla**

- **Se adopta la segunda forma: vaciarla.** Mientras la instalación no está vinculada, el trabajo de fondo la vacía
  en cada ciclo. Al vincularse, el paso de la sugerencia 4 borra lo que quede.
- **No se adopta la primera forma («que el disparador no escriba»):**
  - obligaría a cada disparador a leer el estado de la vinculación, una búsqueda dentro de cada venta;
  - la otra manera de lograrlo, activar y desactivar los disparadores con `ALTER TABLE`, toma candados sobre unas 50
    tablas en plena operación.

### Sugerencia 3. Sin disparador en las once tablas `legacy_*` que solo se agregan: **adoptarla**

- **Por qué:** sus filas solo viajan en la carga inicial. Una importación con la sucursal vinculada empieza una
  época nueva en la misma transacción (sugerencia 5). Sin disparador, los millones de filas de una importación y sus
  borrados en un reemplazo nunca pasan por la tabla de salida.
- **`legacy_import_batches` sí lleva disparador:** es un tipo que cambia.

### Sugerencia 4. Vaciar la tabla de salida al empezar una época: **adoptarla, y es más que limpieza**

- **Después de restaurar, los renglones de salida no sirven.** Traen en `xid` números de transacción de la base
  anterior.
  - **En el mismo clúster** quedan por debajo de `pg_snapshot_xmin(S0)` y nunca se leen: se acumularían para
    siempre.
  - **Con PostgreSQL reinstalado** (otro clúster, el contador empieza de nuevo) pueden quedar **por encima** del
    contador. Se leerían en cada ciclo hasta borrarse con su `200`.
- **Se adopta como dice la guía:** en la misma transacción `REPEATABLE READ` que fija `S0`, borrar lo que esa
  instantánea ve. Va junto con reemplazar la «instantánea anterior» guardada, que también es de la base anterior
  (guía 6, paso 3).
- **Una consecuencia aceptable:** si al importar con la sucursal vinculada se retiran productos del lote anterior
  (`legacyimport/write_live.go:169`), sus borrados no viajan como `deleted: true`. Quedan marcados «ya no está en el
  punto de venta» al cerrar la carga (11.4). Es el mismo trato que en una restauración, y solo pasa en una
  instalación sin operación propia.

### Sugerencia 5. Cambiar la semilla en la transacción de la importación: **adoptarla**

- **Dónde:** la importación ya es una sola transacción, con los candados de operación (`legacyimport/write.go:272`).
  Cambiar ahí la semilla hace que el historial nuevo y la época nueva se vean juntos.
- **Siempre, esté o no vinculada:** sin vinculación no tiene efecto, y así no hay que consultar el estado.
- **Los lotes ya armados de la época anterior** se descartan (guía 6, paso 1). Uno que esté en camino en ese
  momento se armó con una instantánea anterior a la importación y no trae nada del historial nuevo.

### Sugerencia 6. Los datos «del momento» de una cancelación: **adaptarla**

- **Para las cancelaciones nuevas**, los tres caminos guardan, en la misma transacción, una fila pequeña por unidad
  cancelada (o por cancelación, con sus unidades). Lleva `event_id`, `quantity_before`, la mesa y su nombre, y la
  unión y su nombre de ese momento. `account_cancellations` ya lo hace con la unión
  (`account_cancellation.go:207-218`). `item_id` y `version_id` no hace falta guardarlos: una unidad cancelada ya no
  cambia (sección 3).
- **Para las cancelaciones anteriores a la etapa de la nube** (en la carga inicial):
  - `event_id` y `quantity_before` salen de los eventos, con la receta del reporte (sección 3);
  - la mesa sale de la mesa actual de la cuenta, y la unión con `tableunions.UnionNameAtSQL` en la hora de la
    cancelación. Es lo mismo que muestra hoy «Modificaciones de cantidades» (`reports/cancellations.go:63-66`), así
    que los dos reportes coinciden. No hay historia de mesas por cuenta: la cambian tres escrituras, y una de ellas
    (quitar una mesa de una unión, `table_unions.go:860`) no deja evento por cuenta.
- **En la misma etapa,** «Modificaciones de cantidades» de AD-EL POS puede leer la mesa de esa fila nueva, para que
  el punto de venta y la nube sigan mostrando lo mismo.

---

## 5. La precisión del propietario para la `v1.0.0`: columnas excluidas

**Confirmada:** la nube descarta sin guardar las columnas que el contrato excluye de cada tipo, con una alerta, en
lugar de guardarlas. No cambia nada de lo que envía AD-EL POS.

**Por qué esa alerta nunca debería aparecer con AD-EL POS:**

- El serializador arma cada registro **solo** con la lista `columns` de su tipo en `record-types.json`: una lista
  blanca, nunca `SELECT *`, `to_jsonb` ni `row_to_json` (guía 4.3; `RESPUESTAS_CONTRATO_NUBE.md` §5, punto 2). Lo que
  no está en `columns` no se lee.
- Los tres tipos que arma el punto de venta (`unit_cancellation`, `open_accounts`, `ledger_checkpoint`) tienen
  campos fijos.
- La lista de excluidas ya existe por tipo (`excluded` en `record-types.json`, 17 tipos). `columns` más `excluded`
  coincide exactamente con las columnas reales del esquema 32 (sección 1).
- **Cómo lo garantiza AD-EL POS:** una prueba que, para cada tipo, compruebe que las claves de `data` que produce el
  serializador son exactamente las de `columns`, y que los `record_cases` válidos de los vectores pasan sin cambios.

**Cinco detalles para redactarla** (no cambian el comportamiento que decidió el propietario):

1. **La lista es `excluded` de `record-types.json`.** Una columna que no está en `columns` ni en `excluded` sigue
   siendo **desconocida**, y se guarda como dice la sección 8.6. Así AD-EL POS puede agregar columnas nuevas.
2. **Una columna prohibida sigue mandando el registro a cuarentena** (sección 9.2), aunque también esté en
   `excluded`. Pasa con `users.password_hash`, `users.pin_hash`, `users.initial_password` y `devices.secret_hash`.
3. **Solo cuentan las claves de primer nivel de `data`**, nunca las de dentro de un valor `jsonb` (`quote_line`,
   `counts`, `accounts`).
4. **El registro se aplica sin esas columnas,** y la comparación de contenido (`record_changed_same_version`) se hace
   ya sin ellas.
5. **Una alerta por lote** (como `record_quarantined`), no una por registro.

---

## 6. Lo «No comprobado»

1. **El serializador todavía no existe.** «Nunca enviará una columna excluida» es un compromiso del diseño. Lo
   comprobará la prueba de la sección 5 en la etapa de implementación.
2. **Los datos de la instalación real**, que por las reglas de esta tarea no se consultaron:
   - que toda unidad cancelada tenga su evento;
   - que toda `item.cancelled` tenga su respuesta de operación;
   - si existe alguna cuenta con la misma partida en dos versiones activas.

   El código lo garantiza desde la etapa 5. Consulta de solo lectura para la etapa de la nube: unidades con
   `state='cancelled'` sin un evento `item.cancelled`, `item.modified` o `account.cancelled` de su cuenta que las
   nombre en `after.unit_ids` o `after.cancelled_unit_ids`.
3. **El costo de leer por llave en una computadora de restaurante** con disco frío o mecánico. Se midió con la caché
   del sistema caliente, en una tabla sintética.
4. **La prueba del `ctid` intercala los cambios en orden**, sin escritores concurrentes, y usa una tabla sintética,
   no las tablas reales. El mecanismo no depende de la concurrencia, pero no se repitió con la operación real.
5. **Lo que la guía 16.3 ya lista** sigue abierto: la compresión real, el volumen de la tabla de salida por día y
   `pg_upgrade`. Se resolvió un punto: `account.void` no canceló unidades (sección 3).
