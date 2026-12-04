# Cambios del contrato v1: de la candidata 1 a la candidata 2

De `1.0.0-rc.1` (etiqueta `v1.0.0-rc.1`) a `1.0.0-rc.2` (etiqueta `v1.0.0-rc.2`).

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
| 11 | El contrato **no define las claves de `quote_line`** (`restaurant_item_versions`): la columna viaja tal cual está en AD-EL POS y la nube la guarda sin revisarla. El `quote_line` de los vectores es solo ilustrativo: no es la forma real | Sección 9.5 | `record_cases`: `valid_restaurant_item_versions` |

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
