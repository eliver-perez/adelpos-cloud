# Cambios del contrato v1

> **La versión vigente es la `1.1.1`** (etiqueta `v1.1.1`): la `1.1.0` más el identificador de la sucursal en la
> conexión automática, a petición de AD-EL POS. Lo que cambió de la `1.1.0` a la `1.1.1` está al final, en la
> [sección 10](#10-de-la-110-a-la-111): es lo único que hay que leer si ya se trabaja con la `1.1.0`. Quien viene de
> la `1.0.0` lee las secciones 8, 9 y 10. Las secciones 1 a 9 son el registro de los cambios anteriores, y se quedan
> como se publicaron.

**Secciones 1 a 6:** de `1.0.0-rc.1` (etiqueta `v1.0.0-rc.1`) a `1.0.0-rc.2` (etiqueta `v1.0.0-rc.2`).

**Para la conversación de AD-EL POS.** Es lo que hay que leer para confirmar la candidata 2 sin releer el contrato
completo. Si este archivo y el contrato dicen algo distinto, manda el contrato.

Los cambios salen de la revisión que AD-EL POS hizo de la candidata 1 contra su código
(`RESPUESTAS_CONTRATO_NUBE.md`, sección 4: los cambios C1 a C16). El propietario **aceptó C1 a C12 y C14 a C16**,
tal como se propusieron, y decidió **no aplicar C13** (sección 3 de este archivo).

Cómo se cita aquí:

- **«Sección N»** a secas es una sección del contrato ([`CONTRATO_NUBE_ADEL_POS.md`](CONTRATO_NUBE_ADEL_POS.md)).
- **«Guía N»** es una sección de la guía de integración
  ([`docs/INTEGRACION_ADEL_POS.md`](../../docs/INTEGRACION_ADEL_POS.md)). La guía no es parte de esta carpeta: está
  en el repositorio de ADEL POS Cloud, en la misma etiqueta que este contrato, y el enlace solo funciona ahí.
- Los vectores se citan con su sección y el nombre del caso, como están en
  [`fixtures/vectors.json`](fixtures/vectors.json).

---

## 1. En corto

- **15 cambios aplicados** y 1 que no (C13).
- **55 tipos de registro** en lugar de 53: son nuevos `restaurant_item_versions` (C8) y `cash_shift_reports` (C9).
- **Dos tipos ganaron campos:** `unit_cancellation`, ocho opcionales (C7); y `legacy_import_batches`, la columna
  `replaced_by` (C6). Ningún otro tipo cambió de columnas.
- **Las reglas que cambiaron de fondo:**
  1. la tabla de salida no usa ningún candado, y por eso la `version` solo tiene que crecer **por registro** (C1 y
     C2);
  2. el mismo registro puede llegar por `history` y por `live`, y no es un error (C2 y C4);
  3. los cortes de control son **uno al día**, calculados en la instantánea del envío (C3);
  4. la época puede empezarse **a propósito**, y su fórmula queda solo como ejemplo (C5);
  5. el historial anterior se lleva **por lote**: un lote puede quedar reemplazado (C6);
  6. el punto de venta **consulta el entorno** de la nube antes de vincularse (C10).
- **Lo que no cambió:** las rutas, los dos mensajes firmados, los encabezados, los códigos de error, los límites y
  las reglas de secuencia. Las secciones 1 a 4, 6, 8, 12 y 13 de los vectores (la clave, la firma, los sobres, las
  secuencias, la vinculación y la hora) son idénticas a las de la candidata 1.

---

## 2. Los cambios, uno por uno

«—» quiere decir que esa pieza no cambió con ese cambio.

| Cambio | Contrato | Guía | Esquemas y OpenAPI | Referencia (`reference/`) | Vectores |
| --- | --- | --- | --- | --- | --- |
| **C1.** La tabla de salida sin candado | 8.5: la posición ya no «sigue el orden de confirmación». 8.2: `live` ya no promete «el orden en que ocurrieron»; cada envío sale de una instantánea. 1.1: la palabra «Instantánea». 17.3: el punto 1, confirmado con este diseño | 4.2 (el diseño completo: secuencia, `xid8`, disparador mínimo y lectura por diferencia de instantáneas) y 4.4 | — | — | — |
| **C2.** La versión de los tipos que cambian | 8.5: la versión crece «cada vez que ese registro cambia», y la nube solo compara las de un mismo registro. 8.2: el bloque nuevo «El mismo registro puede llegar por los dos flujos, y no es un error», con `1` en la carga inicial y la posición más 1 en `live`. Anexo A: `record_changed_same_version` | 4.3 (la versión de cada clase de tipo, por flujo) y 5 | `schemas/batch.schema.json`: la descripción de `version` | — | `version_scenarios`: `same_record_by_both_streams` (nuevo) |
| **C3.** Cortes de control: uno al día y sin candado | 12.3, reescrita: el corte se calcula en la instantánea del envío, sin candados, y va después de sus registros; la tabla «Cuándo se manda» (el diario, el de la carga inicial y el de arranque); y las dos condiciones del corte posterior a la carga inicial. También 12.4, 8.2 y 1.2 (paso 6) | 11 | — | — | `checkpoint_scenarios`: `after_the_initial_load` (nuevo) y `not_compared_before_history_completes` (ahora también reenvía el corte después del cierre: no se vuelve a comparar) |
| **C4.** La carga inicial por partes | No cambió ninguna regla: la transacción única era de la guía. El contrato ya la supone por partes en 8.2 («La carga inicial se lee por partes mientras el restaurante sigue operando») y en 12.3 | 5, reescrita con los seis pasos | — | — | Sus consecuencias: `same_record_by_both_streams` y `after_the_initial_load` |
| **C5.** La época con semilla propia | 11.2: la fórmula queda como ejemplo, con una semilla; ya no dice «32 caracteres hexadecimales»; la época nueva a propósito y cuándo se usa; y restaurar la carpeta de datos completa, que no cambia la época. También 1.1 («Época»), 8.4 (`sequence_conflict`), 11.3 y el anexo A (`data_restored`) | 6 | — (`data_epoch` ya admitía cualquier texto de 1 a 128 caracteres de `[A-Za-z0-9._:-]`: cabe la forma de UUID) | — | — (dos escenarios `legacy_…` de C6 empiezan una época a propósito) |
| **C6.** El historial importado dos veces | 11.5, reescrita y con otro título («El historial anterior: lotes completos y lotes reemplazados»): los dos motivos de reemplazo, qué pasa con un lote reemplazado, los cuatro casos reales y la época nueva después de importar. 9.7: `replaced_by`, la nube respeta el `status`, y los borrados de las filas no se envían. También 8.2 (el cierre de la carga), 11.2, 11.4, 12.4, 13 (`data.legacy_batches_complete`) y el anexo A (la alerta nueva `legacy_batch_replaced`) | 6 («El historial importado otra vez»), 5 (paso 6), 4.3 y 11 | `schemas/records/legacy_import_batches.schema.json` y `schemas/record-types.json`: `replaced_by`. `schemas/responses.schema.json`: la descripción de `legacy_batches_complete` | `recordtypes_gen.go` | `epoch_scenarios`: `legacy_replaced_without_restore`, `legacy_restore_before_the_import`, `legacy_restore_between_import_and_replacement` y `legacy_first_import_while_linked` (nuevos) |
| **C7.** `unit_cancellation`: los campos de «Modificaciones de cantidades» | 10 y 10.1: ocho campos opcionales, al final de la lista (`event_id`, `item_id`, `version_id`, `quantity_before`, `table_id`, `table_name`, `table_union_id`, `table_union_name`), y cuándo se envían | 12.1 | `schemas/records/unit_cancellation.schema.json` y `schemas/record-types.json` | `recordtypes_gen.go` | `record_cases`: `valid_unit_cancellation` (ahora trae los campos nuevos), `valid_unit_cancellation_without_the_new_fields` y `valid_unit_cancellation_in_a_table_union`. `version_scenarios`: `item_versions_cancellations_and_shift_reports` (nuevo) |
| **C8.** Tipo nuevo: `restaurant_item_versions` | 9.5: el tipo, sus cinco columnas y la nota «Dos `version` distintas». 9.8: sale de la lista de lo que nunca se envía, y `request` nunca viaja | 4.3 y 14 | `schemas/records/restaurant_item_versions.schema.json` (nuevo), `schemas/record-types.json` y `schemas/annex-columns.json` | `recordtypes_gen.go`; `schemas_test.go` espera 55 tipos | `record_cases`: `valid_restaurant_item_versions`, `valid_item_version_three` e `item_version_with_the_envelope_version_of_its_data` (cuarentena, `append_only_version`). `version_scenarios`: `item_versions_cancellations_and_shift_reports` |
| **C9.** Tipo nuevo: `cash_shift_reports` | 9.5: el tipo y sus once columnas. 9.8: `snapshot` nunca viaja | 4.3 y 14 | `schemas/records/cash_shift_reports.schema.json` (nuevo), `schemas/record-types.json` y `schemas/annex-columns.json` | `recordtypes_gen.go` | `record_cases`: `valid_cash_shift_reports` y `valid_shift_report_after_another`. `version_scenarios`: `item_versions_cancellations_and_shift_reports` |
| **C10.** Entorno y dirección | 3.2: el entorno de una nube lo dice `GET /api/health`; el contrato no ata ningún nombre a un entorno; y la consulta antes de vincularse. 6.4: la ruta de salud, que está fuera de `/api/v1`. También 1.2 (paso 3) | 1.2 (paso 2), 1.3 y 15.3 | `schemas/responses.schema.json` y `openapi.yaml`: las descripciones de la ruta de salud | `client.go`: `HealthURL`, `Client.Health` y `Client.EnvironmentMatches`. `client_test.go` (nuevo) | — (la consulta no se firma) |
| **C11.** Quién genera la clave | 5.1 | 1.1 | — | — | — |
| **C12.** Lo que nunca se envía y el esquema de origen | 9.1: «esquema 32 (sin cambios en las tablas del contrato desde el 31)». 9.4: la identidad reservada de soporte no viaja. 9.8: `license_used_unlocks`. 8.1: el ejemplo del sobre dice `pos_schema_version: 32`. 12.3: el corte cuenta solo los renglones que viajan | 4.2 y 14 | `schemas/record-types.json`: `pos_schema_version: 32` y, nuevo, `annex_schema_version: 31`. La descripción de los esquemas de `schemas/records/`. `openapi.yaml`: un ejemplo | `recordtypes_gen.go`: `POSSchemaVersion = 32` | — |
| **C14.** Borrar de la tabla de salida solo lo confirmado | — (8.7 solo dice que con el `200` el lote se borra de la cola, y no cambió) | 4.2 (paso 4) y 8 | — | — | — |
| **C15.** La firma y la licencia | — | 3, 1.2 y 10 | — | — | — |
| **C16.** Formatos | 2.4: la nota «Cuidado al armar `data`». 18 | 4.3 (la tabla de formatos) y 15.1 | — | — | `decimal_cases`: `json_number_from_to_jsonb` (nuevo). `record_cases`: `instant_with_zero_offset` (nuevo) e `invalid_decimal_json_number` (solo cambió su descripción) |

Además, en todos los esquemas de `schemas/records/` cambió la frase de la descripción que habla de la versión:
ahora dice «la version de su envoltura», para no confundirla con una columna que se llame `version` (C8). Es solo
texto: ninguna regla de esos esquemas cambió.

---

## 3. C13 no se aplicó

C13 proponía dejar de enviar `restaurant_accounts.notes`, que es texto libre y puede traer datos personales.

**El propietario decidió no aplicarlo.** `restaurant_accounts` sigue viajando con todas sus columnas, incluida
`notes`, junto con el nombre y el teléfono del cliente (sección 9.5). La candidata 2 es igual a la candidata 1 en
ese punto.

- **Por qué:** quien entra a la nube es el mismo dueño del negocio, que ya ve esos datos en su punto de venta.
- **Qué se hizo en su lugar:** AD-EL POS muestra un aviso antes de conectar la sucursal, en la pantalla «Reportes
  en línea»: qué datos se guardan en la nube, quién los ve y que se puede desconectar (guía 1.4). El aviso menciona
  las notas. La nube no guarda ni comprueba esa aceptación.
- **Idea para después**, que no entra en esta versión: un ajuste en AD-EL POS para que el dueño decida si se envían
  los datos de sus clientes, que aplicaría solo de ese momento en adelante.

---

## 4. Lo que la nube agregó, para que AD-EL POS lo revise

Al escribir los cambios en el contrato salieron reglas que las respuestas no traían. No son cambios nuevos: son
consecuencias de los cambios aceptados. **Conviene confirmarlas una por una.**

### 4.1 Precisiones del contrato

Son parte del contrato: la nube ya se comporta así.

| # | Precisión | Dónde | Vector |
| --- | --- | --- | --- |
| 1 | **En la carga inicial, un registro de un tipo que cambia que llega dos veces con la misma versión y otro contenido no deja alerta.** Pasa cuando el renglón cambia entre la lectura de dos partes: leyendo por rangos de `ctid`, se vuelve a encontrar donde quedó su versión nueva. La nube conserva el primero; el cambio llega también por `live`, con una versión mayor, y gana. En `live`, y con los tipos que solo se agregan, la alerta `record_changed_same_version` se conserva | Secciones 8.2 y 8.5 | `version_scenarios`: `same_record_by_both_streams` |
| 2 | La versión de la carga inicial debe ser **menor** que la de cualquier cambio del mismo registro enviado por `live`. Es la regla; `1` y la posición más 1 son la forma recomendada de cumplirla | Sección 8.2 | El mismo |
| 3 | Los borrados de las filas `legacy_*` de un lote reemplazado **no se envían**: esos tipos solo se agregan, y un `deleted: true` iría a cuarentena (`append_only_deleted`). Basta el `status` del lote | Sección 9.7 | — |
| 4 | Un renglón de `legacy_import_batches` que llega **borrado** (`deleted: true`) también deja su lote como reemplazado | Sección 11.5 | — |
| 5 | Un lote reemplazado que vuelve con `status: "completed"` queda vigente **al cerrarse** la carga inicial de esa época, no antes. Así nunca están vigentes a la vez el lote que vuelve y el que lo había reemplazado | Sección 11.5 | `epoch_scenarios`: `legacy_restore_between_import_and_replacement` |
| 6 | Un registro puede citar al usuario reservado de soporte (por ejemplo, en `created_by`), aunque ese usuario no viaja. La nube lo acepta: no exige que el usuario citado exista | Sección 9.4 | — |
| 7 | El corte de control cuenta **solo los renglones que viajan**. Hoy solo importa en `users` y `roles`, por la identidad reservada de soporte; las tablas que mueven dinero viajan completas | Sección 12.3 | — |
| 8 | Si los registros de una instantánea ocupan varios lotes, el corte va al final del **último**. Y el corte posterior a la carga inicial se manda por `live` solo después del `200` del lote con `complete: true`: uno que llega antes no se compara, ni entonces ni al reenviarlo | Sección 12.3 | `checkpoint_scenarios`: `after_the_initial_load` y `not_compared_before_history_completes` |
| 9 | `GET /api/health` está fuera de `/api/v1`. Un rechazo al vincular no gasta la clave de conexión, pero sí cuenta como intento fallido: por eso conviene la consulta previa | Secciones 3.2 y 6.4 | — |
| 10 | Los ocho campos nuevos de `unit_cancellation` son opcionales en el esquema, pero el punto de venta **debe enviarlos siempre que los tenga**. El contrato da por hecho que `event_id`, `item_id`, `version_id` y `quantity_before` existen en toda cancelación, y los de la mesa y la unión, solo si la cuenta estaba en una. **AD-EL POS debe confirmar que es así en sus tres caminos de cancelación** | Sección 10.1 | `record_cases`: los tres de `unit_cancellation` |
| 11 | El contrato **no define las claves de `quote_line`** (`restaurant_item_versions`): la columna viaja tal cual está en AD-EL POS y la nube la guarda sin revisarla. El `quote_line` de los vectores es solo ilustrativo: no es la forma real. **Corregida en la `1.0.0`:** `quote_line` trae, además de la cotización, las indicaciones de preparación que escribió el personal (`notes` y `quick_notes`, en la partida y en cada componente); la candidata 2 daba a entender que no viajaban | Sección 9.5 | `record_cases`: `valid_restaurant_item_versions` |

### 4.2 Sugerencias de la guía

No son parte del contrato. La guía las marca como **«Sugerencia de la nube»**, y AD-EL POS decide si las toma.

| Sugerencia | Dónde |
| --- | --- |
| **El cuidado al juntar la lectura por `ctid` con el filtro del disparador.** Es la única que toca la exactitud de la carga inicial: conviene revisarla contra el diseño de AD-EL POS antes de programarla | Guía 5 |
| Que la tabla de salida no crezca sola mientras la instalación no está vinculada | Guía 4.2 |
| Que las once tablas `legacy_*` que solo se agregan no lleven disparador | Guía 4.3 |
| Vaciar la tabla de salida al empezar una época | Guía 6 |
| Cambiar la semilla en la misma transacción de la importación del historial | Guía 6 |
| Tomar los datos «del momento» de una cancelación de lo que quedó escrito en ella, y no de las tablas vivas | Guía 12.1 |

---

## 5. Otros cambios de la candidata 2

No vienen de C1 a C16:

- **La pantalla de AD-EL POS se llama «Reportes en línea»** en todo el contrato, y ya no «Configuración › ADEL POS
  Cloud»: secciones 1.2, 5.6 y 7.2 (la acción de `link_code_invalid`, `license_invalid` y `license_not_assigned`),
  `schemas/responses.schema.json` y `reference/errors.go`. Solo cambió el texto.
- **La guía de integración y las respuestas de AD-EL POS ya están en el repositorio** de ADEL POS Cloud (carpeta
  `docs/`). Con la candidata 1 no se podían clonar. La sección 1 del contrato ahora dice dónde está la guía y que,
  si difieren, manda el contrato.
- **La sección 17.3** ya no lista puntos por confirmar: dice cómo quedó cada uno de los seis de la candidata 1.
- **El panel de administración de la nube** irá en `cloud-admin.sicrat.com`, en una etapa posterior. AD-EL POS
  nunca llama a esa dirección: no está en el contrato.
- **La versión `1.0.0-rc.2`** está en el contrato, en `README.md`, en `openapi.yaml` (`info.version`), en
  `schemas/record-types.json` (`contract_version`), en `reference/doc.go` (`ContractVersion`) y en
  `fixtures/vectors.json` (`fixture_version`).

---

## 6. Cómo confirmar la candidata 2

1. Revisar las secciones del contrato que cita la tabla de la sección 2. En el repositorio de ADEL POS Cloud, el
   cambio exacto se ve con `git diff v1.0.0-rc.1 v1.0.0-rc.2 -- contracts/v1/`.
2. Revisar las once precisiones de la sección 4.1, y decidir sobre las sugerencias de la sección 4.2.
3. Correr las pruebas de la carpeta: `cd reference && go test ./...`.
4. Contestar una de dos cosas: **«candidata 2 confirmada»**, o la lista de correcciones.

Con la confirmación se publica la `v1.0.0`: estos mismos archivos con el número de versión cambiado, y ningún otro
cambio. Si hay correcciones, se hace una candidata 3 con este mismo procedimiento.

---

## 7. De la candidata 2 a la `1.0.0`

De `1.0.0-rc.2` (etiqueta `v1.0.0-rc.2`) a **`1.0.0`** (etiqueta `v1.0.0`).

AD-EL POS revisó la candidata 2 contra su código (`RESPUESTA_CONTRATO_NUBE_RC2.md`, en `docs/referencia/` del
repositorio de ADEL POS Cloud) y la confirmó, con **dos correcciones de texto**. El propietario las aceptó, y pidió
además una precisión: que la nube **descarte sin guardar** las columnas que el contrato excluye de cada tipo.
AD-EL POS también la confirmó. No hubo candidata 3: las tres cosas entraron juntas a la `1.0.0`.

### 7.1 En corto

- **Nada cambia en lo que envía AD-EL POS:** ni las rutas, ni los mensajes firmados, ni los tipos de registro, ni
  sus columnas.
- **Dos textos corregidos:** qué cuenta `quantity_before` (por versión de la partida) y qué trae `quote_line`
  (también las indicaciones de preparación).
- **Una regla nueva de la nube:** una columna excluida que llegue no se guarda en ninguna parte. La respuesta de
  un lote trae un conteo nuevo, `records.excluded_columns_dropped`, que con AD-EL POS es siempre `0`.
- **Los 55 esquemas por tipo y `record-types.json` son los mismos** (solo cambió `contract_version`). Los 94 casos
  de `record_cases` de la candidata 2 siguen idénticos y en su lugar; se agregaron seis al final.

### 7.2 Los cambios, uno por uno

«—» quiere decir que esa pieza no cambió con ese cambio.

| Cambio | Contrato | Guía | Esquemas y OpenAPI | Referencia (`reference/`) | Vectores |
| --- | --- | --- | --- | --- | --- |
| **Corrección 1.** `quantity_before` se cuenta por versión, no por partida | 10.1: los renglones de `item_id`, `version_id` y de `quantity_before` («las unidades activas **de esa versión**»), y la frase final: una cancelación se reporta con un renglón por cada `event_id` y `version_id` | 12.1: esos dos renglones, el párrafo «`quantity_before` se cuenta por versión» y la tabla que dice de dónde salen los cuatro campos en cada uno de los tres caminos de cancelación | — | — | — (los tres casos de `unit_cancellation` no contradicen la regla: en ellos cada partida tiene una sola versión) |
| **Corrección 2.** `quote_line` trae también las indicaciones de preparación | 9.5: `request` es «la petición con que se capturó la partida», y `quote_line` trae además las indicaciones (`notes` y `quick_notes`, en la partida y en cada componente). 9.8: las indicaciones **sí se envían**, dentro de `quote_line` | 1.4 (el aviso antes de conectar las menciona), 4.3 y 14 | — | — | — (el `quote_line` de los vectores sigue siendo solo ilustrativo). En este archivo, la precisión 11 de la sección 4.1 |
| **Las columnas excluidas.** La nube las descarta sin guardarlas | 8.6: el bloque nuevo «Columnas excluidas», con la regla y sus cinco puntos. 8.7: `records.excluded_columns_dropped`. 9.1: dónde está la lista (`excluded`, en `schemas/record-types.json`). Anexo A: la alerta nueva `excluded_columns_dropped` | 4.3 («Las columnas excluidas tampoco se leen») y 15.1 | `schemas/responses.schema.json`: `records.excluded_columns_dropped` en la respuesta de un lote. `openapi.yaml`: la descripción de `POST /api/v1/batches` y sus tres ejemplos de respuesta. Los esquemas de `schemas/records/` y la lista `excluded` de `record-types.json` no cambian | `records.go`: `CheckRecord` quita las columnas excluidas después de revisar las prohibidas, y dice cuáles eran en `Checked.Dropped`; `RecordType.ExcludedIn`. `client.go`: `BatchResponse.Records.ExcludedColumnsDropped`. `vectors_test.go`: `TestExcludedColumnsAreDropped` y `TestEveryExcludedColumnIsDropped` | `record_cases`: la clave nueva `dropped_columns` (viene solo cuando la nube descarta alguna columna) y seis casos al final (de 94 a 100): `excluded_column_request_is_dropped`, `excluded_column_snapshot_is_dropped`, `forbidden_column_wins_over_excluded` (cuarentena, `forbidden_column`), `unknown_column_next_to_an_excluded_one`, `excluded_name_inside_quote_line_is_kept` y `same_record_with_an_excluded_column` |
| **El texto de la guía.** No es parte del contrato | — | 5: en la carga inicial, las tablas que cambian se leen **siempre por su llave primaria**, con el motivo y la prueba de AD-EL POS; ya no da por exacta la lectura por `ctid` de una tabla que cambia. 4.2, 4.3, 5, 6 y 12.1: cada «Sugerencia de la nube» trae debajo la decisión de AD-EL POS. 11: el corte posterior a la carga inicial trae el conteo de cada tabla leída en más de una página. 16: lo que quedó resuelto y lo que sigue sin comprobar | — | — | — |
| **La versión `1.0.0`** | El encabezado y 17.3, que ya no habla de una candidata: dice cómo quedó cada una. 18: el renglón de `record_cases` | El encabezado y 16.2 | `schemas/record-types.json` (`contract_version`) y `openapi.yaml` (`info.version` y el primer renglón de su descripción) | `doc.go` (`ContractVersion`) | `fixture_version` y `contract` |

### 7.3 La regla de las columnas excluidas, en cinco puntos

Es la sección 8.6 del contrato. AD-EL POS propuso los cinco detalles al confirmarla:

1. **La lista es `excluded` de `schemas/record-types.json`** (la traen 17 tipos). Una columna que no está en
   `columns` ni en `excluded` sigue siendo desconocida, y se guarda.
2. **Las columnas prohibidas van primero:** un registro con una columna prohibida va a cuarentena, aunque esa
   columna también esté en `excluded` y aunque traiga otras excluidas.
3. **Solo cuentan las claves de primer nivel de `data`**, con su nombre exacto y con cualquier valor, también
   `null`. Las de dentro de un valor `jsonb` no se tocan.
4. **El registro se aplica sin esas columnas**, y el contenido se compara ya sin ellas: el mismo registro con una
   columna excluida y sin ella no deja la alerta `record_changed_same_version`.
5. **Una alerta por lote,** `excluded_columns_dropped`, con los tipos y las columnas, nunca sus valores. Y el
   conteo en la respuesta: `records.excluded_columns_dropped`.

El valor de una columna excluida no queda guardado en ninguna parte de la nube. Con AD-EL POS, que arma cada
registro solo con las columnas de `columns`, esa alerta nunca debería aparecer.

### 7.4 Qué tiene que hacer quien ya trabajaba con la candidata 2

- **Copiar la carpeta `contracts/v1/` otra vez**, sin cambios, en la etiqueta `v1.0.0`. El cambio exacto se ve, en
  el repositorio de ADEL POS Cloud, con `git diff v1.0.0-rc.2 v1.0.0 -- contracts/v1/`.
- **Correr las pruebas de la carpeta:** `cd reference && go test ./...`.
- **Nada más.** Lo que se envía es lo mismo. La respuesta de un lote trae un campo más, que un cliente de la
  candidata 2 ignora (sección 17.1). Conviene registrar cuando `records.excluded_columns_dropped` no sea `0`: es un
  error del programa, igual que un registro en cuarentena.

---

## 8. De la `1.0.0` a la `1.1.0-rc.1`

De `1.0.0` (etiqueta `v1.0.0`) a **`1.1.0-rc.1`** (etiqueta `v1.1.0-rc.1`): la candidata 1 de la versión 1.1.0.

Agrega la **conexión automática**: una instalación cuya licencia trae la función `cloud`, y cuya sucursal ya está
creada en la nube con su `license_id`, se vincula sin clave de conexión, después de que una persona acepta el
aviso en el punto de venta. Solo agrega, con las reglas de la sección 17.1: nada de la `1.0.0` cambia.

### 8.1 En corto

- **Un punto de venta hecho para la `1.0.0` sigue funcionando sin tocar nada.** La clave de conexión sigue siendo
  el camino de siempre, y ninguna respuesta que ya existía cambió.
- **Dos rutas nuevas, sin encabezados de firma:** `POST /api/v1/links/auto/check` (consulta qué pasaría, sin
  vincular) y `POST /api/v1/links/auto` (vincula). El cuerpo es el de `POST /api/v1/links` sin `link_code`.
- **Dos mensajes firmados nuevos,** con su propio primer renglón: `ADELPOS-CLOUD-V1-AUTOLINK-CHECK` y
  `ADELPOS-CLOUD-V1-AUTOLINK`. Son el de la sección 5.3 sin el renglón de la clave.
- **Tres códigos de error nuevos,** que solo responde la conexión automática: `404 branch_not_ready`,
  `409 auto_link_disabled` y `409 replacement_pending_approval`. Con ellos, y con cualquier otro error, el punto de
  venta ofrece la clave de conexión.
- **Dos candados:** la licencia firmada para el par (con `cloud` activa) y la sucursal que el propietario creó con
  ese `license_id`. La conexión automática **nunca reemplaza sola** a otra computadora: el propietario aprueba el
  cambio. Y cada sucursal tiene una bandera para apagarla.

### 8.2 Los cambios, uno por uno

«—» quiere decir que esa pieza no cambió con ese cambio.

| Cambio | Contrato | Esquemas y OpenAPI | Referencia (`reference/`) | Vectores |
| --- | --- | --- | --- | --- |
| **Las dos rutas** | Sección nueva **5 bis**: cuándo se usa y por qué es segura (5 bis.1), las rutas (5 bis.2), la petición (5 bis.3), las comprobaciones en orden (5 bis.5), la respuesta de la consulta (5 bis.6) y lo que hace la vinculación (5 bis.7). 1.1 (dos palabras nuevas), 1.2 (el camino sin clave), 4 (`purpose: "link"` también sirve aquí), 15.2 | `requests.schema.json`: `AutoLinkRequest`. `responses.schema.json`: `AutoLinkCheckResponse` y `AutoLinkTarget`; `LinkResponse` también es la respuesta de `POST /api/v1/links/auto`. `openapi.yaml`: las dos rutas, con sus ejemplos de petición, de respuesta y de error | `client.go`: `AutoLinkCheck`, `AutoLink`, `AutoLinkCheckResponse`, `AutoLinkTarget` y `ErrorObject`. `errors.go`: `AutoLinkReady`, `AutoLinkAlreadyLinked` y `AutoLinkRejected` | — |
| **Los mensajes firmados** | 3.4 (la tabla trae cuatro mensajes; el primer renglón se compara completo) y 5 bis.4, con un ejemplo completo y su firma | La descripción de `proof` en `AutoLinkRequest` | `messages.go`: `AutoLinkCheckMessagePrefix`, `AutoLinkMessagePrefix`, `AutoLinkProof`, `AutoLinkCheckMessage` y `AutoLinkMessage`. `vectors_test.go`: `TestAutoLinkProofs`. `contract_doc_test.go`: el ejemplo de 5 bis.4 y los prefijos nuevos | Sección nueva `auto_link_proofs` (después de `link_proofs`), con las instalaciones `a` y `b`: `check_installation_a`, `link_installation_a`, `link_installation_b` (con la licencia que recibió por transferencia) y cinco firmas que deben fallar: `check_signature_used_to_link`, `link_signature_used_to_check`, `manual_link_signature_used`, `signed_by_another_key` y `signed_for_another_license` |
| **Los tres códigos nuevos** | 7.2: sus tres renglones. 7.3: `details` viene vacío | `error.schema.json`: los tres en la lista de códigos, en el orden de la tabla. `openapi.yaml`: `errorBranchNotReady`, `errorAutoLinkDisabled` y `errorReplacementPendingApproval` | `errors.go`: `CodeBranchNotReady`, `CodeAutoLinkDisabled` y `CodeReplacementPendingApproval`, con su texto y su acción | — |
| **El reemplazo con aprobación** | 5 bis.8: la solicitud, su aprobación por 7 días para ese par, el rechazo y el vencimiento. Anexo A: la alerta nueva `link_replacement_requested` | El ejemplo `autoLinkCheckReadyReplacing` (`replaces_installation: true`) | — | — |
| **La bandera «Conexión automática»** | 5 bis.9: encendida al crear la sucursal; desvincular desde la nube la apaga; `by_installation` no. 6.4: la frase sobre `POST /api/v1/unlink` | — | — | — |
| **El límite de las consultas** | 16.2: «Consultas de conexión automática, por dirección IP: 60 por hora». `POST /api/v1/links/auto` comparte los límites de vinculaciones | — | — | — |
| **La versión `1.1.0-rc.1`** | El encabezado, 17.1 (las rutas nuevas como algo que se puede agregar), 17.2, la sección nueva 17.4 y 18 (la tabla trae 14 secciones). Anexo A: `link_created` dice si fue con clave o automática | `schemas/record-types.json` (`contract_version`) y `openapi.yaml` (`info.version` y su descripción). Los 55 esquemas por tipo no cambian | `doc.go` (`ContractVersion`) | `fixture_version` y `contract`. Las demás secciones siguen idénticas y en su lugar |

### 8.3 Qué tiene que hacer AD-EL POS

- **Copiar la carpeta `contracts/v1/` otra vez**, sin cambios, en la etiqueta `v1.1.0-rc.1`. El cambio exacto se
  ve, en el repositorio de ADEL POS Cloud, con `git diff v1.0.0 v1.1.0-rc.1 -- contracts/v1/`.
- **Correr las pruebas de la carpeta:** `cd reference && go test ./...`. Su código debe pasar también la sección
  `auto_link_proofs` de los vectores.
- **Para usar la conexión automática** (es opcional): la sección **guía 1 bis** explica cuándo consultar
  (1 bis.1), los pasos (1 bis.2), qué mostrar con cada respuesta de la consulta, con los textos sugeridos (1 bis.3),
  el botón y el aviso (1 bis.4), qué hacer con la respuesta de vincular y el cambio de computadora completo
  (1 bis.5), y qué pasa al desconectar (1 bis.6). Con `branch_not_ready`, `auto_link_disabled`,
  `replacement_pending_approval` y cualquier otro error, ofrece la clave de conexión. Además: guía 0, 1.1, 1.3, 1.4,
  9, 15.2 y 15.3, y las cuatro preguntas de la guía 16.4.
- **Revisar esta candidata contra su código,** como con la `1.0.0`. De esa revisión saldrá la versión definitiva
  `1.1.0`.

---

## 9. De la `1.1.0-rc.1` a la `1.1.0`

De `1.1.0-rc.1` (etiqueta `v1.1.0-rc.1`) a **`1.1.0`** (etiqueta `v1.1.0`).

AD-EL POS revisó la candidata contra su código (`RESPUESTA_CONTRATO_NUBE_1_1_RC1.md`, en `docs/referencia/` del
repositorio de ADEL POS Cloud). Su código reproduce los 8 casos de `auto_link_proofs` byte por byte, y propuso
**seis correcciones**. El propietario las aceptó todas: la 2 con la segunda opción que proponía la respuesta. No
hubo otra candidata: las seis entraron juntas a la `1.1.0`.

### 9.1 En corto

- **Nada cambia en lo que envía AD-EL POS:** ni las rutas, ni los mensajes firmados, ni la petición, ni los
  vectores. Los 8 casos de `auto_link_proofs` son los mismos, byte por byte.
- **La consulta con `replacement_pending_approval` dice más:** trae el destino en `link` (con
  `replaces_installation: true`), un campo nuevo, `replacement`, con la última solicitud de reemplazo de este par, y
  un texto propio, que no habla como si ya se hubiera pedido el cambio.
- **La sucursal suspendida ya no da `branch_not_ready`:** da `403 account_suspended`, con su texto de siempre, en la
  consulta y en la vinculación. `branch_not_ready` queda solo para la sucursal que no existe.
- **Tres códigos no ofrecen la clave de conexión,** porque con ellos no sirve: `installation_linked_elsewhere`,
  `license_invalid` y `account_suspended`.
- **La guía cambió en cuatro puntos:** `cloud_inactive`, cuándo consultar, quién ve el aviso y las respuestas de
  AD-EL POS a las cuatro preguntas.

### 9.2 Los cambios, uno por uno

«—» quiere decir que esa pieza no cambió con ese cambio.

| Cambio | Contrato | Guía | Esquemas y OpenAPI | Referencia (`reference/`) | Vectores |
| --- | --- | --- | --- | --- | --- |
| **Corrección 1.** La consulta con `replacement_pending_approval`: el destino, el estado de la solicitud y el texto | 5 bis.6: `link` también viene con ese código, siempre con `replaces_installation: true`; el campo nuevo `replacement` (`status`, `requested_at` y `decided_at`), con su ejemplo; la tabla con los dos textos de la consulta. 5 bis.8: la consulta dice el destino y si ya se pidió el cambio, y «Pedir el cambio» vincula si la otra computadora ya se desconectó. 7.2: la acción de `replacement_pending_approval` | 1 bis.3 (el renglón del reemplazo: los dos textos, el destino, `replacement` y los botones), 1 bis.4 (los tres botones que llaman a `POST /api/v1/links/auto` llevan el aviso, con *Cuenta — Sucursal*) y 1 bis.5 (la hora de «Pedir el cambio» sale de `replacement`) | `responses.schema.json`: `AutoLinkReplacement`, nuevo; en `AutoLinkCheckResponse`, la propiedad `replacement` y las reglas de cuándo viene `link` y cuándo `replacement`. `openapi.yaml`: los ejemplos `autoLinkCheckReplacementPending` (corregido), `autoLinkCheckReplacementRequested` y `autoLinkCheckReplacementRejected` | `client.go`: `AutoLinkReplacement` y `AutoLinkCheckResponse.Replacement`. `errors.go`: `ReplacementStatusPending`, `ReplacementStatusRejected`, `ReplacementStatusExpired`, `ReplacementCheckMessage`, `ReplacementCheckPendingMessage` y `ReplacementCheckText`. `contract_doc_test.go`: `TestContractReplacementCheckTexts` y los tres estados | — |
| **Corrección 2.** La sucursal suspendida da `account_suspended` | 5 bis.5: la comprobación 6 tiene dos resultados (no existe: `404 branch_not_ready`; suspendida ella o su cuenta: `403 account_suspended`), igual en la consulta y en la vinculación. 7.2: la acción de `branch_not_ready` | 1 bis.3: el renglón de `branch_not_ready` («no existe») y uno nuevo para `account_suspended` | `openapi.yaml`: el ejemplo `autoLinkCheckAccountSuspended`, la respuesta `403` de `POST /api/v1/links/auto` con el ejemplo `accountSuspended`, y la descripción de su `404`. Los esquemas no cambian: `account_suspended` ya estaba en la lista de códigos | `errors.go`: la acción de `CodeBranchNotReady` | — |
| **Corrección 3.** `cloud_inactive` | — | 1 bis.3: buscar una actualización de la licencia y volver a revisar; la consulta ya presentó la licencia vigente | — | — | — |
| **Corrección 4.** Dos códigos sin la clave de conexión | 5 bis.5: la clave se ofrece con cualquier error, salvo tres códigos: `installation_linked_elsewhere` (recuperar la vinculación con `GET /api/v1/status` y ofrecer «Desconectar»), `license_invalid` (buscar una actualización de la licencia) y `account_suspended` (el texto, y nada que vincule) | 1 bis (la introducción), 1 bis.3, 1 bis.5 y 9 | La descripción de las dos rutas en `openapi.yaml` | — | — |
| **Corrección 5.** Cuándo consultar y quién ve el aviso | — | 1 bis.1: no se consulta al arrancar; el límite de consultas se comparte con cualquier instalación que salga por la misma dirección; el aviso de la pantalla principal, solo a quien tiene «Administrar Reportes en línea» | — | — | — |
| **Corrección 6.** Una errata | — | — | — | `messages.go`: «secciones 5, 5 bis y 6» | — |
| **El texto de la guía.** No es parte del contrato | — | 16.4: las seis correcciones, las dos precisiones de la sección 9.3 de este archivo, las cuatro preguntas con la respuesta de AD-EL POS, cuándo consultará AD-EL POS y lo que sigue abierto. 15.3: la lista de pruebas | — | — | — |
| **La versión `1.1.0`** | El encabezado y 17.4, que ya no habla de una candidata: dice qué agrega la `1.1.0` y cómo quedó cada corrección | El encabezado y 16.4 | `schemas/record-types.json` (`contract_version`) y `openapi.yaml` (`info.version` y el primer renglón de su descripción). Los 55 esquemas por tipo no cambian | `doc.go` (`ContractVersion`) | `fixture_version` y `contract`. Las demás secciones, `auto_link_proofs` incluida, siguen idénticas |

### 9.3 Dos precisiones de la nube que AD-EL POS no revisó

Salieron al aplicar las correcciones 1 y 2. No cambian nada de lo que envía el punto de venta:

1. **Qué solicitud trae `replacement`** (sección 5 bis.6). La última es la que sigue abierta, si hay; si no, la más
   reciente. Una aprobación que venció sin usarse es `expired`, y su `decided_at` es la hora de la aprobación. Una
   solicitud que ya sirvió para vincular cuenta como si nunca la hubiera pedido: `replacement` es `null`.
2. **`account_suspended` en la conexión automática no ofrece la clave de conexión** (sección 5 bis.5). Es la tercera
   excepción, junto a las dos de la corrección 4: con la sucursal suspendida, la clave tampoco vincula, porque la
   nube responde `link_code_invalid` (sección 5).

### 9.4 Qué tiene que hacer AD-EL POS

- **Copiar la carpeta `contracts/v1/` otra vez**, sin cambios, en la etiqueta `v1.1.0`. El cambio exacto se ve, en
  el repositorio de ADEL POS Cloud, con `git diff v1.1.0-rc.1 v1.1.0 -- contracts/v1/`.
- **Correr las pruebas de la carpeta:** `cd reference && go test ./...`.
- **Hacer su etapa de la conexión automática contra la `1.1.0`,** con la guía 1 bis y la lista de pruebas de la
  guía 15.3. Lo que cambió para esa etapa:
  - con `replacement_pending_approval`, la consulta trae el destino y `replacement`, y su propio texto;
  - con la sucursal suspendida, `account_suspended` en lugar de `branch_not_ready`;
  - con `installation_linked_elsewhere`, `license_invalid` y `account_suspended`, no se ofrece la clave de
    conexión;
  - los textos de la guía para `cloud_inactive`, cuándo consultar y quién ve el aviso.
- **Si alguna de las dos precisiones de la sección 9.3 no le sirve,** decirlo: se cambia en una versión `1.1.x`.

## 10. De la `1.1.0` a la `1.1.1`

De `1.1.0` (etiqueta `v1.1.0`) a **`1.1.1`** (etiqueta `v1.1.1`), sin candidata. Es la petición de AD-EL POS:
confirmar el destino de la conexión automática por el identificador de la sucursal, no por su nombre. Con el
nombre, una sucursal renombrada entre la consulta y el botón cancelaría la conexión sin necesidad, y una licencia
movida a otra sucursal no siempre se notaría.

### 10.1 En corto

- **Solo agrega.** Un punto de venta que no manda `expected_branch_id` funciona igual que con la `1.1.0`.
- **La consulta trae `link.branch_id`** con `ready`, `already_linked` y `rejected` por
  `replacement_pending_approval`. **La respuesta `200` de vincular, también.**
- **Vincular acepta `expected_branch_id`, opcional:** el `branch_id` de la consulta. Si la sucursal de la licencia
  ya es otra, `409 branch_mismatch` sin escribir nada (comprobación 6 bis, entre la 6 y la 7).
- **No cambia ningún mensaje firmado:** `expected_branch_id` no entra en la firma. `auto_link_proofs` queda igual,
  byte por byte.
- `POST /api/v1/links` y `GET /api/v1/status` no cambian.

### 10.2 Los cambios, uno por uno

«—» quiere decir que esa pieza no cambió con ese cambio.

| Cambio | Contrato | Guía | Esquemas y OpenAPI | Referencia (`reference/`) | Vectores |
| --- | --- | --- | --- | --- | --- |
| **`branch_id` en la consulta** | 5 bis.6: `link.branch_id` en la tabla, en los dos ejemplos con `link` y en una viñeta nueva (guardarlo, mandarlo, confirmar por él) | 1 bis.2 y 1 bis.3 | `responses.schema.json`: `branch_id` obligatorio en `AutoLinkTarget`. `openapi.yaml`: `branch_id` en los seis ejemplos de la consulta que traen `link` | `client.go`: `AutoLinkTarget.BranchID` | — |
| **`branch_id` en la respuesta de vincular** | 5 bis.7: el campo y su ejemplo | 1 bis.2 y 1 bis.5 | `responses.schema.json`: `AutoLink` y `AutoLinkResponse`, nuevos; `POST /api/v1/links/auto` deja de usar `LinkResponse`, que sigue igual para `POST /api/v1/links`. `openapi.yaml`: el esquema `AutoLinkResponse` y el ejemplo `autoLinkResponse` | `client.go`: `AutoLinkInfo` y `AutoLinkResponse`, nuevos (con `LinkResponse()` para seguir como con la clave). **`Client.AutoLink` devuelve `*AutoLinkResponse`** en lugar de `*LinkResponse`: los campos de siempre se leen igual (`response.Link.BranchName`) | — |
| **`expected_branch_id` y la comprobación 6 bis** | 5 bis.3: el campo, su formato, `null` y que no entra en la firma. 5 bis.5: la comprobación 6 bis en la tabla, la comparación por identificador, qué hace el punto de venta con `branch_mismatch` y que no deja nada escrito | 1 bis.2, 1 bis.4 y 1 bis.5 | `requests.schema.json`: `AutoLinkRequest` es ahora el cuerpo de `POST /api/v1/links/auto`, con `expected_branch_id` opcional; `AutoLinkCheckRequest`, nuevo, es el de la consulta (el de la `1.1.0`). `openapi.yaml`: cada ruta con su cuerpo, el ejemplo `autoLinkRequestExpectingBranch` y la comprobación en la descripción de la ruta | `client.go`: **`Client.AutoLink` recibe un cuarto parámetro, `expectedBranchID`** (vacío: no lo manda) | — |
| **El código `branch_mismatch`** | 5 bis.5, 7.2 (renglón nuevo) y 7.3 (`details` vacío) | 1 bis.5 y 9 | `error.schema.json`: el código en la lista. `openapi.yaml`: el ejemplo `errorBranchMismatch` en el `409` de `POST /api/v1/links/auto` | `errors.go`: `CodeBranchMismatch` y su renglón de la tabla | — |
| **La versión `1.1.1`** | El encabezado y 17.5, nueva: qué agrega y la compatibilidad | El encabezado y 16.5, nueva | `schemas/record-types.json` (`contract_version`) y `openapi.yaml` (`info.version` y el primer renglón de su descripción). Los esquemas por tipo no cambian | `doc.go` (`ContractVersion`) | `fixture_version` y `contract`. Las demás secciones, `auto_link_proofs` incluida, siguen idénticas |

### 10.3 Qué tiene que hacer AD-EL POS

- **Copiar la carpeta `contracts/v1/` otra vez**, sin cambios, en la etiqueta `v1.1.1`. El cambio exacto se ve, en
  el repositorio de ADEL POS Cloud, con `git diff v1.1.0 v1.1.1 -- contracts/v1/`.
- **Correr las pruebas de la carpeta:** `cd reference && go test ./...`. Los 8 casos de `auto_link_proofs` no
  cambian.
- **En su etapa N3:** guardar el `link.branch_id` de la consulta; mandarlo como `expected_branch_id` en los tres
  botones que vinculan; confirmar el destino por el `branch_id` y no por el nombre; y, con `branch_mismatch`,
  volver a consultar y pedir otra vez el aviso (guía 1 bis.2 a 1 bis.5).
