# Decisiones del proyecto ADEL POS Cloud

Cada decisión tiene un número que no cambia. Cuando una decisión posterior sustituye o cambia a otra, las dos lo
dicen.

| Decisiones | Quién las tomó | Fecha |
| --- | --- | --- |
| D-001 a D-020 | El propietario, antes de la etapa 1 (sección 2 del prompt de esa etapa) | 3 de diciembre de 2026 |
| D-021 a D-086 | Claude Code, durante la etapa 1, al encontrar algo que el prompt no definía o que era contradictorio; en esos casos se escogió la opción más segura | 3 de diciembre de 2026 |
| D-087 a D-093 | El propietario, antes de la etapa 2 (sección 2 del prompt de esa etapa), con las respuestas de AD-EL POS al contrato `1.0.0-rc.1` | 4 de diciembre de 2026 |
| D-094 a D-105 | Claude Code, durante la etapa 2, con el mismo criterio | 4 de diciembre de 2026 |
| D-106 a D-110 | El propietario, al cerrar la etapa 2 (sección 2 del prompt del cierre), con la respuesta de AD-EL POS a la candidata 2 | 7 de diciembre de 2026 |
| D-111 a D-115 | Claude Code, durante el cierre de la etapa 2, con el mismo criterio | 7 de diciembre de 2026 |
| D-116 a D-132 | Claude Code, durante la etapa 3 (panel y conexión automática), con el mismo criterio | 11 de diciembre de 2026 |
| D-133 a D-137 | Claude Code, durante el cambio de logos, colores y tema del panel (programa `1.1.0-rc.2`), con el mismo criterio | 11 de diciembre de 2026 |
| D-138 a D-141 | El propietario, al cerrar la etapa 3 (sección 3 del prompt del cierre), con la respuesta de AD-EL POS a la candidata `1.1.0-rc.1` | 12 de diciembre de 2026 |
| D-142 en adelante | Claude Code, durante el cierre de la etapa 3 (versión `1.1.0`), con el mismo criterio | 12 de diciembre de 2026 |

---

## Decisiones del propietario

### D-001 — Dominio y entornos

`cloud.sicrat.com`, con la API en `https://cloud.sicrat.com/api/v1/`, es el **entorno `test`**. El entorno de
producción queda definido en el código y en la configuración, pero no se instala hasta tener dominio propio y
servidor de licencias de producción.

### D-002 — Tecnología

Las mismas versiones que AD-EL POS: Go 1.27 (`go 1.27.0` en `go.mod`), PostgreSQL 18 (PGDG en el VPS,
`postgresql@18` de Homebrew en la Mac) y `pgx` v5. React + TypeScript para el portal y el panel, en etapas
posteriores. El repositorio es público: ningún secreto entra, solo ejemplos de configuración.

### D-003 — Identidad de la instalación

El par `server_id` + `installation_public_key` del contrato de licencias (§2). Todo se comprueba con el par
completo.

### D-004 — Firmas

Con la misma llave Ed25519 de licencias, sin llaves ni secretos nuevos en el punto de venta. Cada mensaje firmado
para la nube empieza con un prefijo propio (`ADELPOS-CLOUD-V1-…`) e incluye el entorno y el host de la nube. Una
firma de la nube no sirve ante el servidor de licencias ni en otro entorno, y al revés.

### D-005 — Qué sucursal le toca a cada instalación

El propietario registra, por sucursal, el `license_id` de su licencia. Al vincular, la nube solo acepta una
instalación cuya licencia tenga ese `license_id`. En esta etapa se captura a mano con la línea de comandos; después
el panel lo elegirá de una vista de solo lectura del servidor de licencias.

### D-006 — Vincular sin `cloud`

Se permite. La instalación queda vinculada, pero sus envíos se rechazan con `cloud_inactive` hasta que entregue una
licencia con `cloud` activa.

### D-007 — Aceptar envíos se decide solo con la licencia firmada

Con la regla de «función activa» del contrato de licencias (§4.1 y §10.1) y la hora del servidor de la nube. Nunca
con la base del servidor de licencias.

### D-008 — Contra repeticiones

Un desafío de un solo uso que da la nube antes de cada petición firmada. No se depende del reloj del punto de
venta.

### D-009 — La hora del punto de venta

Va dentro de lo firmado. La nube la compara con la suya y nunca rechaza por la hora: con más de 24 horas de
diferencia (configurable) marca un aviso de «fecha incorrecta» y crea una alerta; con menos, solo la registra.

### D-010 — Firma de los envíos

Sobre el SHA-256 del cuerpo tal como viaja (comprimido, si se comprime), más método, ruta, codificación, desafío,
par y hora. Se firma al enviar, no al crear el lote.

### D-011 — Detección de copias

Con la misma época, un lote con una secuencia ya recibida pero con otro contenido se rechaza (`sequence_conflict`)
y genera una alerta. También genera alerta una instalación reemplazada que sigue intentando enviar.

### D-012 — Una instalación por sucursal y una sucursal por instalación

Una instalación nueva que se vincula a una sucursal que ya tenía otra la reemplaza. Volver a vincular el mismo par
a la misma sucursal no hace nada nuevo y no es error.

### D-013 — Límite de revinculación

En esta etapa solo se reserva el código `relink_too_soon` y la configuración
`ADELCLOUD_RELINK_MIN_INTERVAL_HOURS`, con valor por omisión 0 (apagado). La regla se implementa al final del
proyecto.

### D-014 — Se copian las tablas del punto de venta

Cada tipo de registro del contrato es una tabla real de AD-EL POS, con el mismo nombre y las mismas columnas, más
unos pocos registros que arma el punto de venta. Así la nube podrá usar las mismas consultas que los reportes del
punto de venta.

### D-015 — El día comercial y la hora

Se calculan con la configuración vigente del punto de venta (`establishment.timezone` e
`inventory_settings.operating_day_cutoff`) y con la misma regla que AD-EL POS. Toda hora se muestra en la zona
horaria del restaurante, nunca en la de quien consulta. El cálculo se implementa en la etapa de reportes; en esta
etapa solo se guarda la configuración.

### D-016 — Importes y cantidades

Texto decimal exacto en JSON, guardado como `numeric` en PostgreSQL. Cada campo admite como máximo los decimales de
su columna. Nunca punto flotante.

### D-017 — Restaurar un respaldo

Cada lote lleva la época de la base del punto de venta, que cambia sola al restaurar. Con una época nueva la nube
abre secuencias nuevas y crea la alerta `data_restored`. Lo que la nube tenía y el punto de venta ya no tiene se
conserva, marcado como «ya no está en el punto de venta». Nunca se borra solo.

### D-018 — Datos de clientes

Se envían todos (`customer_name`, `phone`, `name` y `notes` de la cuenta, motivos y referencias). **Sustituye lo
que dicen los requisitos (§6).** El aviso de privacidad debe mencionarlo (pendiente del propietario). Nunca se
envían contraseñas, PIN, hashes, llaves, secretos de terminales, la licencia ni el contenido de `identity/`.

> Desde la `1.0.0-rc.2`: D-088 confirma que las notas de las cuentas se siguen enviando (el cambio C13 no se
> aplicó), y D-089 cierra el pendiente del aviso de privacidad: lo muestra AD-EL POS antes de conectar.

### D-019 — Totales de control

El punto de venta manda de vez en cuando un corte de control con renglones y sumas de sus tablas principales. La
nube los compara con lo que tiene.

### D-020 — El primer restaurante

Usará esta nube de prueba con licencias de prueba de `licensing.sicrat.com`.

---

## Decisiones tomadas durante la etapa 1

### D-021 — Go 1.27 con `toolchain` fijo

`go.mod` dice `go 1.27.0` y `toolchain go1.27.3`. La Mac tiene Go 1.25.5 instalado, pero la herramienta `go`
descarga y usa sola la versión 1.27.3. **Motivo:** cumplir D-002 sin instalar nada ni pedir contraseña de
administrador.

### D-022 — Tres módulos de Go

- El módulo principal (`github.com/eliver-perez/adelpos-cloud`, Go 1.27).
- `contracts/v1/reference` (`adelpos.example/cloud-contract`, Go 1.22, solo biblioteca estándar).
- `contracts/v1/generate-fixtures` (módulo propio, Go 1.22, que usa la referencia).

El módulo principal usa la referencia con una directiva `replace` hacia `./contracts/v1/reference`. **Motivo:** la
carpeta `contracts/v1/` se copia sin cambios a AD-EL POS; no puede depender del resto del repositorio, y el servicio
valida con el mismo código que la referencia, así nunca difieren.

### D-023 — El verificador de licencias se copia sin tocar

`internal/licensing/license.go`, `features.go` y `state.go` son idénticos al original salvo la línea `package`. Se
conservó incluso el método `describe`, que ya nadie usa. **Motivo:** una prueba compara los archivos byte por byte
con el original; cualquier diferencia, aunque sea inofensiva, haría más difícil demostrar que las reglas no
cambiaron.

### D-024 — Validación de registros con código propio, no con un intérprete de JSON Schema

El servicio valida cada registro con las descripciones de columnas de `contracts/v1/reference`
(`recordtypes_gen.go`), generadas del anexo A por `tools/contract-schemas`, que también genera los JSON Schemas. Los
esquemas se comprueban aparte con `ajv` (por `npx`) contra los ejemplos de los vectores. **Motivo:** no agregar una
dependencia (D-002 y sección 4 del prompt) y validar 5000 registros por lote con rapidez.

### D-025 — Las listas de valores (`CHECK`) de AD-EL POS no se exigen

La nube valida el tipo y la obligatoriedad de cada columna, no sus valores permitidos (`status`, `mode`, `kind`…).
**Motivo:** AD-EL POS puede agregar un valor nuevo en una migración; rechazar esos registros detendría la
sincronización por algo que la nube no necesita decidir.

### D-026 — Decimales: la escala y la precisión de cada columna

El prompt resume «2 en lo operativo, 4 en el historial, 6 en inventario». El anexo A tiene además `numeric(24,10)`
(`inventory_units.factor`, `inventory_items.reference_cost`), `numeric(19,3)` (cantidades del historial) y otras. Se
usa la escala y la precisión exactas de cada columna. **Motivo:** el anexo A es la fuente; con un máximo menor se
rechazarían valores reales.

### D-027 — Enteros

Un entero es un número JSON sin punto decimal ni exponente. `bigint` y `version` se limitan a ±(2^53 − 1).
**Motivo:** es el intervalo que cualquier programa lee sin perder exactitud, y AD-EL POS no usa valores mayores.

### D-028 — Columnas prohibidas: la regla exacta

Una clave de primer nivel de `data` está prohibida si es `password_hash`, `pin_hash` o `secret_hash`, o si su
nombre contiene `password`, `passwd`, `secret`, `token`, `private_key` o `api_key`. Aplica a todos los tipos, también
a los desconocidos. El registro va a cuarentena y su contenido **no se guarda**: solo el tipo, el identificador y el
motivo. **Motivo:** el prompt dice «cualquier llave, token o secreto» sin dar la regla; se escogió una amplia y
comprobada contra el anexo A (ninguna columna que sí se envía la cumple).

### D-029 — Normalización de la clave de conexión: el prefijo no se transforma

El cambio de `O` por `0` y de `I` y `L` por `1` se aplica solo a los 12 caracteres que siguen al prefijo `CLD`.
**Motivo:** aplicado literalmente al texto completo, el paso 3 del prompt convertiría `CLD` en `C1D`.

### D-030 — Las versiones solo se comparan dentro de una época

El prompt no dice qué pasa si, después de restaurar un respaldo, llega un registro con una versión **menor** que la
guardada. Regla: un registro que llega por primera vez en una época más nueva reemplaza al guardado, sea cual sea
su versión. Dentro de la misma época aplican las reglas de mayor, igual y menor. **Motivo:** al restaurar, el
contador de versiones del punto de venta puede retroceder; si la nube ignorara esos registros conservaría datos que
el restaurante ya no tiene, sin marcarlos.

### D-031 — Qué no se marca como «ya no está en el punto de venta»

Además de los tipos `legacy_*` (prompt, §5.10), tampoco se marcan `ledger_checkpoint` ni `open_accounts`.
**Motivo:** los cortes de control viajan en el flujo `live`, no en la carga inicial, y `open_accounts` es una foto,
no un registro del restaurante.

> Desde la `1.0.0-rc.2`, lo que deja de existir del historial anterior se lleva por lote: ver D-099.

### D-032 — `batch_id` único por vinculación y época; orden de las reglas de secuencia

Un `batch_id` identifica un lote dentro de su vinculación y su época, en los dos flujos. Primero se busca el
`batch_id`: si existe con otra secuencia u otro flujo, la respuesta es `batch_id_conflict`. Después se aplican las
reglas de secuencia. **Motivo:** las cinco reglas del prompt se traslapan (un `batch_id` reutilizado con una
secuencia ya recibida cumple dos); hacía falta un orden fijo.

### D-033 — Los lotes recibidos: el registro se conserva, el cuerpo se depura

Cada lote aceptado deja un renglón permanente (secuencia, `batch_id`, hash, conteos) y su cuerpo comprimido, que
`adelcloud maintenance` borra a los `ADELCLOUD_RAW_BATCH_RETENTION_DAYS` días. **Motivo:** las reglas de repetición
necesitan el hash para siempre; el cuerpo solo sirve para diagnosticar.

### D-034 — Los cortes de control se comparan en su lugar dentro del lote

Un `ledger_checkpoint` se compara contra lo aplicado **hasta su posición** en el lote, no al final. Las tablas que
no son `legacy_*` se comparan solo con los registros de la época vigente y solo cuando la carga inicial de esa
época ya está completa; si no, el resultado es `not_compared` y no hay alerta. Las tablas `legacy_*` se comparan con
todos sus renglones (o con los de un `batch_id`, si el corte lo indica). **Motivo:** el punto de venta calcula el
corte en la misma transacción en que lo escribe; lo que viene después en el lote todavía no existía.

### D-035 — Orden de verificación de una petición firmada: el tamaño antes que la firma

El cuerpo se lee con el límite de tamaño antes de verificar la firma (hace falta su SHA-256). Si excede el límite,
la respuesta es `413 payload_too_large` aunque la firma fuera inválida. El desafío ya quedó consumido. **Motivo:**
no hay forma de verificar la firma sin leer el cuerpo, y leer un cuerpo sin límite sería un riesgo.

### D-036 — Motivo `license_missing` en el objeto `cloud`

Si la sucursal no tiene ninguna licencia aceptada para su `license_id`, o la que tiene es de un par distinto al
vinculado, `cloud.active` es `false` con `reason: "license_missing"`. **Motivo:** es un caso real (vinculación
conservada después de cambiar el `license_id` de la sucursal) que ningún motivo de `EvaluateFeature` describe.

### D-037 — `PUT /license` con una licencia de otro `license_id`

Se rechaza con `422 license_rejected` y `details.reason: "license_not_assigned"`. **Motivo:** la sucursal acepta
solo la licencia registrada por el propietario (D-005); aceptar otra permitiría activar `cloud` con una licencia
ajena a la sucursal.

### D-038 — Seguridad por renglón: cómo arranca cada petición

Toda tabla con `account_id` tiene `ENABLE` y `FORCE ROW LEVEL SECURITY` con una política sobre
`current_setting('app.account_id')`. Antes de conocer la cuenta (al buscar la vinculación de un par o una clave de
conexión), la API usa funciones `SECURITY DEFINER` que devuelven solo lo necesario. El rol dueño tiene una política
propia para las migraciones y los comandos de administración. **Motivo:** el rol de la API no puede leer ninguna
tabla con datos de cuentas sin fijar antes la cuenta.

### D-039 — Vectores: gzip escrito a mano

El caso de lote comprimido de `vectors.json` usa un gzip de bloques sin comprimir, armado byte por byte. **Motivo:**
la salida de `compress/gzip` puede cambiar entre versiones de Go, y el archivo debe salir idéntico siempre.

### D-040 — Clúster local de pruebas

`scripts/dev-db.sh` crea un clúster propio en `./.local/pgdata`, que escucha solo en `127.0.0.1:55710`, con roles
`adelcloud_dev_owner` y `adelcloud_dev_app` y contraseñas al azar guardadas en `.local/dev-db.env` (fuera del
repositorio). **Motivo:** no tocar el clúster de AD-EL POS que corre en la misma Mac, y probar con dos roles
separados como en el VPS.

### D-041 — La época se crea con su primer lote aceptado

El renglón de `ingest.epochs` se crea cuando la nube acepta el primer lote de ese `data_epoch`. Un lote rechazado
de una época que la nube no ha visto no crea nada ni cambia la época vigente. Hasta entonces, `data.epoch` sigue
diciendo la época anterior, o `null` si la vinculación no ha recibido ningún lote. **Motivo:** una petición
rechazada no debe cambiar la época vigente ni dejar la alerta `data_restored`; una época empieza cuando la nube
tiene datos de ella.

### D-042 — `deleted` es opcional en un registro

Si un registro no trae `deleted`, vale `false`. **Motivo:** casi ningún registro va borrado; exigir el campo solo
haría más grandes los lotes, y un campo opcional con valor por omisión cabe en la regla de compatibilidad.

### D-043 — La respuesta de vincular trae `clock`

La respuesta `200` de `POST /links` trae, además de `link`, `cloud`, `data` y `server_time`, el objeto `clock` de
las peticiones firmadas. **Motivo:** la petición de vincular ya lleva `pos_time`; así el punto de venta sabe desde
el primer paso si su hora está mal, y las respuestas de vincular, estado, licencia y lotes traen todas `clock`.

### D-044 — La respuesta de un lote trae `checkpoints`

La respuesta `200` de `POST /batches` trae `checkpoints`: el `id` de cada `ledger_checkpoint` del lote con su
resultado (`match`, `mismatch` o `not_compared`). Va vacía si el lote no trae cortes, y en un lote repetido trae
el resultado guardado la primera vez. **Motivo:** el punto de venta sabe en el momento si la nube tiene lo mismo
que él, sin que alguien tenga que leer las alertas; el simulador lo usa para fallar si un corte no cuadra (D-075).

### D-045 — Códigos `not_found` y `method_not_allowed`

Una dirección que no es una ruta del contrato responde `404 not_found`, y un método que la ruta no admite,
`405 method_not_allowed` con el encabezado `Allow`. Los dos traen el cuerpo de error de siempre y no se
reintentan. **Motivo:** el prompt no los lista, pero son las dos equivocaciones más probables al configurar o
programar el punto de venta, y así todas las respuestas de la nube tienen la misma forma.

### D-046 — `details.retry_after`, siempre en segundos

Cuando una respuesta trae el encabezado `Retry-After`, el mismo número va en `details.retry_after`: segundos
enteros, 1 como mínimo. Lo traen `rate_limited` y `unavailable` (30 s si la base de datos no responde), y queda
reservado para `relink_too_soon`. **Motivo:** el punto de venta ya lee el cuerpo de todos los errores y no necesita
leer además un encabezado; y `Retry-After` admite también fechas, que aquí nunca se usan.

### D-047 — El entorno que se firma es el de la licencia

El contrato (sección 3.2) dice que el punto de venta firma con el entorno de su propia licencia (su campo
`environment`), sin un ajuste aparte. **Motivo:** una nube solo acepta licencias de su mismo entorno, así que el
de la licencia es por fuerza el de la nube a la que puede vincularse; otro ajuste solo sería una forma más de
equivocarse.

### D-048 — Qué hace el punto de venta con `data` después de vincularse

La sección 5.7 del contrato dice cómo retoma el punto de venta sus envíos con el `data` de la respuesta de
vincular: si `data.epoch` es `null` o no es su época, empieza las dos secuencias en 1 y manda su carga inicial; si
es su época y las secuencias coinciden con lo que tiene confirmado (o van un lote adelante), continúa; si no
coinciden, empieza una época nueva. **Motivo:** las secuencias se llevan por vinculación y por época, y el prompt
no decía qué hacer al revincular: sin esta regla, el punto de venta recibiría `sequence_gap` o
`sequence_conflict`.

### D-049 — `details` de `unsupported_media_type`

Si el problema es el `Content-Type`, viene `expected` (`application/json`). Si es la compresión, viene
`content_encoding` (lo que llegó) y, solo en los lotes, `expected` (`gzip`); en las demás rutas, que no admiten
ninguna compresión, viene solo `content_encoding`. **Motivo:** decir `expected: gzip` en una ruta que no admite
gzip sería falso. El contrato decía otra cosa que el servicio y se corrigió el contrato.

### D-050 — El contrato tiene su propia numeración, y una prueba lo compara con el código

`CONTRATO_NUBE_ADEL_POS.md` va de la sección 1 a la 18, más el anexo A; no sigue la numeración del prompt (5.1 a
5.14). `reference/contract_doc_test.go` compara el documento con el código: la versión, las secciones que citan
los comentarios, la tabla de errores, las tablas de tipos de registro, los motivos de cuarentena, los ejemplos de
mensajes firmados, el lote de ejemplo y los límites. **Motivo:** el contrato lo lee otra conversación, sin el
prompt, y debe explicarse solo, en el orden del recorrido; la prueba evita que el documento y el código se
desfasen sin que nadie lo note.

### D-051 — Esquemas escritos a mano: abiertos, y con `additionalProperties` explícito

Los esquemas del sobre, de las peticiones, de las respuestas y de los errores admiten propiedades de más y no
cierran con `enum` los valores de `code` ni de `reason`: los conocidos van en `examples`. Cada objeto, y cada rama
`if`, `then` y `else`, declara `additionalProperties: true`. **Motivo:** dentro de la versión 1 se pueden agregar
campos, códigos y motivos (contrato, 17.1), y un esquema cerrado rechazaría una respuesta válida de una versión
1.x posterior. Se declara de forma explícita porque Redocly CLI, al validar los ejemplos, rechaza por omisión las
propiedades de más donde el esquema no dice nada.

### D-052 — `record.schema.json` apunta a la definición que está en `batch.schema.json`

La envoltura de un registro se define en `batch.schema.json` (`#/$defs/record`), y `record.schema.json` es solo
una referencia a ella. **Motivo:** el validador de ejemplos de Redocly CLI no resuelve una referencia relativa a
otro archivo desde un esquema con `$id` absoluto. Así el OpenAPI valida sus ejemplos de lotes, y sigue habiendo un
archivo para validar un registro suelto.

### D-053 — Validadores del contrato: Redocly CLI y ajv, con versión fija y sin telemetría

`scripts/validate-contract.sh` usa `@redocly/cli` 2.87.0 para el OpenAPI y sus ejemplos (reglas
`recommended-strict`, sin `info-license` ni `operation-4xx-response`), y `ajv` 8.20.0 con `yaml` 2.9.1 para los
esquemas, los vectores y la tabla de errores. Se traen con `npx`, sin instalar nada en el proyecto, y Redocly corre
con `REDOCLY_TELEMETRY=off`. **Motivo:** el prompt pide un validador de npm con `npx`. Hacen falta dos: uno
entiende OpenAPI y el otro compara los esquemas con los vectores. Con versiones fijas el resultado no cambia de un
día a otro, y el proyecto no envía datos de uso a terceros.

### D-054 — Las respuestas reales del servicio se validan contra los esquemas

Si la variable `ADELCLOUD_RESPONSES_OUT` nombra un archivo, las pruebas de integración guardan ahí cada respuesta
de la API. `scripts/validate-contract.sh --with-service` valida cada una contra el esquema de su ruta, y comprueba
que cada error devuelto en una ruta tenga un ejemplo en esa ruta de `openapi.yaml`. **Motivo:** los esquemas y el
OpenAPI se escriben a mano y podrían describir respuestas que el servicio no da. La variable solo existe en el
código de las pruebas; el servicio no la lee.

### D-055 — OpenAPI: `404` y `405` en la descripción, y un solo servidor

`openapi.yaml` explica `404 not_found` y `405 method_not_allowed` en su descripción general, no en cada ruta. En
`servers` va solo `https://cloud.sicrat.com`; la nube local (`http://localhost:8710`) se menciona en la
descripción. **Motivo:** esos dos errores ocurren antes de llegar a una ruta, y repetirlos en las siete no dice
nada nuevo. Un servidor `localhost` en `servers` es un aviso de las reglas de Redocly, y confunde a quien genere
un cliente desde el archivo.

### D-056 — Límites de peticiones con cubeta de fichas

Cada límite es una cubeta de fichas en memoria, por dirección IP o por instalación: tiene tantas fichas como el
límite, cada petición gasta una y se reponen de forma continua (con 120 por minuto, una cada medio segundo).
`Retry-After` dice cuánto falta para la siguiente ficha. El límite de peticiones firmadas se aplica después de
verificar la firma. Si el limitador junta 200,000 llaves, las olvida todas. **Motivo:** con ventanas fijas, una
carga inicial que agota su minuto esperaría hasta un minuto; con fichas espera medio segundo, y avanza sin pausas
largas, como pide la sección 6.5 del prompt. Aplicar el límite después de la firma impide que alguien más gaste
las peticiones de una instalación. Olvidar las llaves es preferible a quedarse sin memoria.

### D-057 — Desafíos: 120 por minuto por instalación, además de 60 por IP

`POST /challenges` tiene dos límites: 60 por minuto por IP (el del prompt) y 120 por minuto por par. **Motivo:**
cada desafío ocupa un renglón hasta que vence; sin el segundo límite, se podrían pedir desafíos sin tope para un
mismo par desde muchas direcciones. Es el mismo número que el de las peticiones firmadas, porque cada una necesita
un desafío. Pedir un desafío no lleva firma, así que quien conozca el `server_id` y la llave pública de una
instalación podría gastar sus desafíos; está en la lista de riesgos de `docs/SECURITY.md`.

### D-058 — La API solo escucha en la propia máquina

`ADELCLOUD_LISTEN` debe ser una dirección de la propia máquina (por omisión, `127.0.0.1:8710`); con cualquier otra
el servicio no arranca. **Motivo:** el servicio no cifra el tráfico. Quien lo expone a internet es Nginx, con
HTTPS, y la IP real del cliente solo se toma de `X-Forwarded-For` cuando la petición viene de un proxy de
confianza.

### D-059 — Dos usuarios de base: la API no puede borrar, y el dueño hace lo demás

La API se conecta con el usuario de aplicación (`ADELCLOUD_DATABASE_URL`), que no tiene `DELETE` en ninguna tabla,
en la bitácora solo puede agregar renglones y solo ve la cuenta fijada en la transacción (D-038). Las migraciones
y los comandos `admin` y `maintenance` usan el usuario dueño (`ADELCLOUD_DATABASE_OWNER_URL`). **Motivo:** si
alguien lograra ejecutar una consulta con la conexión de la API, no podría borrar datos ni leer los de otra
cuenta. El mantenimiento borra desafíos vencidos y recorre todas las cuentas, y la administración crea cuentas:
los dos necesitan permisos que la API no debe tener.

### D-060 — `adelcloud api` no arranca con una conexión insegura

Antes de aceptar peticiones, la API revisa su conexión a la base y se niega a iniciar si su usuario es
superusuario, tiene `BYPASSRLS` o es dueño de alguna tabla del servicio, o si la base no está migrada. **Motivo:**
con cualquiera de los tres primeros, la seguridad por renglón no se aplicaría y una falla del programa podría
mezclar datos de dos cuentas. Es un error de instalación fácil de cometer (poner el usuario dueño en las dos
variables) y que no se nota al usar el servicio.

### D-061 — Cómo se agrupan las alertas repetidas

Cada alerta lleva una llave (`dedupe_key`): si ya hay una con la misma llave en la cuenta, sube su contador
(`occurrences`) y su última fecha, en lugar de crear otro renglón. Las llaves son:

- una por vinculación: `link_created`;
- una por época: `data_restored` y `records_missing_after_restore`;
- una por lote: `record_quarantined` y `record_changed_same_version`;
- una por corte de control: `control_mismatch`;
- una por día: `clock_skew`, `replaced_installation_active`, `epoch_superseded` (por época rechazada),
  `batch_id_conflict` (por `batch_id`) y `sequence_conflict` (por flujo y secuencia).

**Motivo:** un punto de venta que reintenta cada minuto no debe llenar la tabla con miles de alertas iguales, pero
un problema que sigue al día siguiente sí debe volver a verse.

> Desde la `1.0.0` hay otra alerta con una llave por lote, `excluded_columns_dropped`: ver D-114.

### D-062 — Cortes de control: qué se compara y cuándo

- Una tabla del historial anterior (`legacy_…`) se compara siempre, en cualquiera de los dos flujos, contra todos
  los registros de la sucursal; el corte puede limitarse a un lote del historial con `batch_id`.
- Las demás tablas se comparan solo en el flujo `live` y con la carga inicial de la época ya completa, contra los
  registros que llegaron en la época vigente. Si no, el resultado de esa tabla es `not_compared`, con su motivo.
- Un corte se compara una sola vez por época: si el mismo `id` vuelve a llegar, se responde el resultado guardado.
- El corte entero es `mismatch` si alguna tabla no cuadra; `not_compared`, si alguna no se pudo comparar o no trae
  ninguna; y `match`, solo si todas se compararon y coincidieron.

**Motivo:** el historial anterior no cambia ni se reenvía en cada época (D-031), así que se compara completo; las
demás tablas solo se pueden comparar cuando la nube ya recibió toda la época. Comparar una sola vez evita que un
corte viejo, reenviado después de que llegaron más registros, deje una alerta falsa.

> Desde la `1.0.0-rc.2`, las tablas del historial anterior se comparan solo contra las filas de los lotes
> vigentes: ver D-099.

### D-063 — Registros repetidos dentro de un mismo lote

Si un lote trae dos veces el mismo registro (mismo `type` e `id`), se guarda el de la versión mayor y, si empatan,
el primero; los demás cuentan como `unchanged`. Si empatan en versión pero no en contenido, se deja la alerta
`record_changed_same_version`. **Motivo:** el lote se guarda en una sola sentencia, y PostgreSQL no puede tocar dos
veces el mismo renglón en una sentencia. El resultado es el mismo que si hubieran llegado en dos lotes.

### D-064 — `updated_at` dice cuándo cambió un registro, no cuándo se reenvió

Si un registro llega otra vez con el mismo contenido (por ejemplo, en la carga inicial de una época nueva), la nube
anota que llegó en la época vigente, pero conserva su `updated_at` y su `batch_id`, salvo que estuviera marcado
como «ya no está en el punto de venta». **Motivo:** los reportes de las etapas siguientes usarán `updated_at` para
saber qué cambió; restaurar un respaldo no debe hacer parecer que cambiaron todos los registros de la sucursal.

### D-065 — Cuarentena: qué se guarda y cómo se cierra

De un registro rechazado se guardan su tipo, `id`, versión, el problema, la columna y el mensaje. Su contenido
original se guarda solo si mide 64 KiB o menos y no trae ninguna columna prohibida, sea cual sea el motivo del
rechazo. Cuando después llega una versión válida del mismo registro, la cuarentena se cierra sola, con su fecha, y
`data.quarantined_records` cuenta solo las abiertas. **Motivo:** el contenido sirve para diagnosticar, pero una
contraseña o un PIN no deben quedar guardados en ningún lado; y el número que ve el punto de venta debe bajar
cuando el problema se corrige, sin que alguien lo cierre a mano.

> Desde la `1.0.0`, el contenido original tampoco se guarda si trae una columna que el contrato excluye de su
> tipo: ver D-111.

### D-066 — Tras restaurar, tampoco se marcan los registros borrados

Al cerrar la carga inicial de una época posterior, además de lo que dice D-031, no se marcan como «ya no está en
el punto de venta» los registros que ya estaban borrados (`deleted`). **Motivo:** un registro borrado ya no existía
en el punto de venta; contarlo además como faltante inflaría la alerta `records_missing_after_restore`.

### D-067 — Los lotes del historial anterior quedan completos al cerrar la carga inicial

`data.legacy_batches_complete` lista un lote del historial anterior solo cuando la carga inicial de la época se
cerró (`history.complete`), y solo si su renglón de `legacy_import_batches` llegó en esa época con estado
`completed`. **Motivo:** antes de ese cierre la nube no puede saber si ya recibió todas las filas del lote; decir
«completo» antes de tiempo haría que el punto de venta dejara de enviarlas en una época futura.

> Desde la `1.0.0-rc.2`, la lista deja fuera los lotes reemplazados: ver D-099.

### D-068 — La licencia guardada sigue a su `license_id`

`core.licenses` tiene un renglón por `license_id`, con su revisión más alta. Cuando el propietario registra ese
`license_id` en otra sucursal (`sucursal-crear` o `sucursal-licencia`), el renglón pasa a esa sucursal y a su
cuenta en la misma transacción. En cada petición, la nube busca la licencia por el `license_id` de la sucursal y
la vuelve a verificar contra el par vinculado; si no hay, o es de otro par, responde `license_missing` (D-036).
**Motivo:** un `license_id` pertenece a una sola sucursal en toda la nube, y conservar su revisión más alta impide
que alguien presente después una revisión vieja.

### D-069 — Las licencias de desarrollo y las llaves de prueba, solo en una nube local

`internal/devlicense` firma licencias de desarrollo con la llave de prueba `adelpos-test-fixture-a`, cuya parte
privada es pública. Lo usan las pruebas y el simulador (`licencia-dev` y `llaves-dev`). Una nube solo acepta un
archivo de llaves que traiga llaves de prueba si su nombre público es `localhost` o `127.0.0.1`, y nunca en
`production`; si no, no arranca. **Motivo:** quien confía en una llave de prueba acepta licencias firmadas por
cualquiera. Así se puede probar todo en una computadora, sin el servidor de licencias, y la nube de
`cloud.sicrat.com` solo confía en las llaves `test` reales.

### D-070 — La línea de comandos vive en `internal/cli` y acepta `--config <archivo>`

`cmd/adelcloud/main.go` solo llama a `internal/cli`, que tiene todos los subcomandos. La opción general
`--config <archivo>` lee un archivo de renglones `NOMBRE=valor` (el formato de un `EnvironmentFile` de systemd);
una variable que ya esté en el entorno del proceso tiene preferencia. **Motivo:** así las pruebas ejecutan los
comandos completos sin lanzar otro programa, y en el VPS los comandos se corren a mano con un archivo de
configuración, sin escribir contraseñas en la terminal.

### D-071 — Las zonas horarias van dentro del programa

El programa incluye la base de zonas horarias de Go (`time/tzdata`). **Motivo:** las horas de los comandos de
administración se muestran en la zona de cada sucursal, y la zona que envía un `establishment` se valida al
recibirla; nada de eso debe depender de que el VPS tenga instalado `tzdata`, ni de su versión.

### D-072 — Las columnas prohibidas se revisan en orden alfabético

Si un registro trae varias columnas prohibidas, la cuarentena señala siempre la primera en orden alfabético.
**Motivo:** el orden de las claves de un objeto JSON no está definido; así el mismo registro da siempre el mismo
resultado en la nube, en la referencia y en los vectores.

### D-073 — Opción `--limite` en `alertas` y `cuarentena`

`adelcloud admin alertas` y `adelcloud admin cuarentena` muestran los 50 renglones más recientes; `--limite` (de 1
a 10000) cambia cuántos. **Motivo:** el prompt no pone tope, y una sucursal con un problema repetido puede tener
miles de renglones; la salida debe poder leerse en una terminal.

### D-074 — Simulador: dos comandos más de los que pide el prompt

`repetir` reenvía idéntico el último lote (la nube debe responder `duplicate: true`), y `llaves-dev` escribe el
archivo de llaves públicas con el que una nube local acepta las licencias de `licencia-dev`. **Motivo:** la
repetición es la regla que protege contra duplicados y conviene poder probarla a mano; y sin `llaves-dev` habría
que armar a mano el archivo de llaves para levantar una nube local.

### D-075 — El simulador falla si un corte de control no cuadra

Al confirmar un lote, el simulador revisa `checkpoints` en la respuesta (D-044): si un corte viene como
`mismatch`, el comando termina con error. Hace lo mismo si la nube manda algún registro a cuarentena. **Motivo:**
el simulador calcula los cortes con su propia base y solo genera registros válidos; si algo no cuadra, la nube no
guardó lo que se le envió, y eso debe detener la prueba de punta a punta, no quedar en una alerta que nadie lee.

### D-076 — Simulador: el diario es su base y su tabla de salida

Cada instalación simulada guarda un diario de cambios (`diario.jsonl.gz`): una línea por cambio, con una posición
que siempre crece. El estado de un registro es su última línea, y su versión, la posición de su último cambio. El
historial del sistema anterior no se guarda: se recalcula siempre igual a partir de una semilla. **Motivo:** es lo
mínimo que se comporta como la tabla de salida que tendrá AD-EL POS, sin depender de otro PostgreSQL; y dos
millones de registros de historial caben en una prueba sin ocupar disco.

### D-077 — La prueba de punta a punta usa su propia base y su propio puerto

`scripts/e2e-local.sh` vuelve a crear la base `adelcloud_e2e` en cada corrida (órdenes `e2e-reset` y `url` de
`scripts/dev-db.sh`) y levanta la API en `127.0.0.1:8719`. **Motivo:** no borrar la base de desarrollo
(`adelcloud_dev`) ni chocar con una nube local que esté corriendo en el puerto 8710.

### D-078 — Pruebas que manejan el simulador dentro del mismo proceso

`TestSimulatorEndToEnd` y `TestVolume` llaman directamente al paquete del simulador, contra una nube de prueba cuyo
nombre público es la dirección del servidor de la prueba (`newLocalCloud`). **Motivo:** el simulador firma con el
host de la dirección a la que llama, igual que hará AD-EL POS; así `go test` cubre el recorrido completo, también
con el detector de carreras, sin compilar ni lanzar otros programas.

### D-079 — En el VPS, la configuración va en dos archivos y la API no recibe la conexión del dueño

El prompt pide un solo `config.env`. Se usan dos, los dos de `root` y con permisos `0600`: `config.env` (la
configuración y la conexión del usuario de la aplicación) y `owner.env` (solo la conexión del usuario dueño).
systemd los lee como `root` y le pasa a cada servicio las variables: la API carga solo `config.env`. Los comandos
de administración se corren con `sudo adelcloud-test …`, un guion que pasa los dos archivos con `--config` (la
opción se puede repetir; vale el primer archivo que traiga la variable). La limpieza diaria corre con un usuario
temporal de systemd (`DynamicUser`), distinto del de la API. **Motivo:** con un solo archivo que el usuario del
servicio pudiera leer, quien lograra controlar la API tendría también la contraseña del dueño, y separar los dos
usuarios de la base (D-059) no serviría de nada. Los comandos de administración corren como `root` porque los
archivos son solo de `root`; en la bitácora queda quien llamó a `sudo`.

### D-080 — El respaldo lo corre `root`, `pg_dump` corre como `postgres`, y se comprueba antes de darlo por bueno

`adelcloud-test-backup` corre como `root`, porque la carpeta de respaldos es solo de `root` (prompt, sección 8), y
baja al usuario `postgres` únicamente para ejecutar `pg_dump` (con `setpriv`). Escribe en un archivo temporal, lo
comprueba con `pg_restore --list`, le pone su nombre definitivo y solo entonces borra los de más de 14 días. Corre
a las 10:10 UTC (4:10 de la mañana en el centro de México), y la limpieza a las 10:40. **Motivo:** solo un
superusuario puede respaldar todo, porque la seguridad por renglón se aplica también al dueño de las tablas; y un
respaldo que falla no debe borrar los buenos ni dejar un archivo a medias que parezca un respaldo.

> Desde la `1.0.0-rc.2`, D-104 sustituye la primera frase: el respaldo ya no corre como `root` ni cambia de
> usuario. Lo demás sigue igual.

### D-081 — La base del VPS se crea como la de las pruebas, con los permisos mínimos

`adelcloud_test` se crea con `TEMPLATE template0`, `ENCODING 'UTF8'` y `LOCALE 'C'`; se le quita todo a `PUBLIC` y
el usuario de la aplicación recibe solo `CONNECT` (lo demás se lo dan las migraciones). Las contraseñas se generan
con `openssl rand -hex 24` y, al crear los usuarios, se apaga el registro de sentencias con error de esa sesión.
**Motivo:** las pruebas corren con `LOCALE 'C'`; con otra regla de orden, el orden de los textos no sería el
probado, y un índice podría dañarse si una actualización del sistema cambia esas reglas. Una contraseña en
hexadecimal no necesita escaparse en una cadena de conexión ni en un archivo de variables. Y si `CREATE ROLE`
fallara, PostgreSQL escribiría en su registro la sentencia completa, con la contraseña.

### D-082 — PostgreSQL no anota los valores de los parámetros

`deploy/postgresql/adelcloud.conf` pone `log_parameter_max_length = 0` y `log_parameter_max_length_on_error = 0`,
junto con el registro de sentencias lentas (más de 5 segundos). **Motivo:** el servicio manda todos los datos como
parámetros, nunca dentro del texto de una sentencia. Así el registro de PostgreSQL sirve para diagnosticar y no
guarda datos de los restaurantes.

### D-083 — Nginx: la dirección del cliente se escribe completa, y ni la ruta ni el cuerpo se tocan

En el sitio `cloud.sicrat.com`: `X-Forwarded-For` lleva solo `$remote_addr` (se descarta lo que el cliente haya
puesto en ese encabezado); `proxy_pass` va sin ruta, para pasar la dirección tal como llegó; el cuerpo no se
descomprime; `client_max_body_size` es 5 MB (el contrato admite 4 MiB), y Nginx espera la respuesta 180 segundos
(la API trabaja 150 como máximo). La página de inicio vive en `/srv/adelpos-cloud/test/www`, una carpeta que el
prompt no lista. **Motivo:** la API cuenta sus límites por dirección, y la firma cubre la ruta y el cuerpo tal
como viajan. Los errores que responde Nginx por su cuenta (`413` con más de 5 MB, `502` y `504`) no tienen la
forma del contrato: el contrato ya dice qué hace el punto de venta con ellos (sección 7.2).

### D-084 — La API tiene tope de memoria y solo habla con la propia máquina

Su servicio de systemd pone `MemoryHigh=768M`, `MemoryMax=1G` y `GOMEMLIMIT=600MiB`, y limita la red a
`localhost` (`IPAddressDeny=any`, `IPAddressAllow=localhost`), además de las protecciones que pide el prompt.
**Motivo:** el VPS es compartido con AIDEX, MySQL y el servidor de licencias. Recibiendo lotes de 5000 registros,
la API ocupó unos 80 MB (medido en la Mac el 3 de diciembre de 2026): el tope deja más de diez veces eso y protege
a los demás servicios si algo sale mal. La API solo necesita a PostgreSQL y a Nginx, que están en la misma
máquina; sin salida a internet, quien la controlara no podría sacar datos por la red.

### D-085 — El programa se compila reproducible y sin rutas de la Mac

La guía compila con `CGO_ENABLED=0`, `-trimpath` y `-buildvcs=false`. **Motivo:** el programa queda estático (no
depende de las bibliotecas del VPS), dos compilaciones del mismo código dan la misma huella SHA-256 (la guía la
compara en la Mac y en el VPS), y el programa no lleva dentro las carpetas ni el nombre de usuario de quien lo
compiló.

### D-086 — El cuerpo original de un lote no se guarda si trae una columna prohibida

Si algún registro de un lote trae una columna prohibida (D-028), el cuerpo original de ese lote no se guarda:
queda solo su renglón (secuencia, `batch_id`, huella y conteos), como si ya se hubiera depurado (D-033). Aplica
también cuando el registro se rechazó por otro motivo, y cuando es un borrado que trae contenido. Lo demás no
cambia: los otros registros del lote se aplican, el registro va a cuarentena sin su contenido, y repetir el lote
sigue siendo una repetición. **Motivo:** el prompt dice que las columnas prohibidas van a cuarentena «sin
guardarse», y el contrato (sección 9.2) promete que la nube no guarda ese contenido. Se encontró al escribir
`docs/SECURITY.md`: la cuarentena no lo guardaba, pero el cuerpo original del lote sí, por 30 días, y de ahí pasaba
a los respaldos. El cuerpo solo sirve para diagnosticar; la cuarentena ya dice qué registro y qué columna.

> Desde la `1.0.0`, el cuerpo original tampoco se guarda si algún registro trae una columna que el contrato
> excluye de su tipo: ver D-112.

---

## Etapa 2: decisiones del propietario

Las tomó el propietario el 4 de diciembre de 2026, después de que AD-EL POS revisó el contrato `1.0.0-rc.1` contra
su código (`docs/referencia/RESPUESTAS_CONTRATO_NUBE.md`). Los cambios C1 a C16 son los de la sección 4 de ese
documento.

### D-087 — Se aceptan los cambios C1 a C12 y C14 a C16 al contrato

Se aplican tal como los propone AD-EL POS, en todas las piezas del contrato (el documento, `openapi.yaml`, los
esquemas, `reference/` y los vectores) y en la guía de integración. `contracts/v1/CAMBIOS.md` dice qué cambió con
cada uno. **Motivo:** salen de revisar el contrato contra el código real de AD-EL POS (`main`, esquema 32), y cada
uno trae su motivo y, donde aplica, su medición. El de fondo es C1: pedir el candado de las ventas a todo el que
escribe haría esperar al catálogo, la configuración, los usuarios, las terminales y el inventario, con riesgo de
interbloqueos; la tabla de salida sin candado no perdió ni duplicó ningún renglón en la prueba de AD-EL POS.

### D-088 — C13 no se aplica: las notas de las cuentas sí se envían

`restaurant_accounts` sigue viajando con todas sus columnas, incluida `notes`, junto con el nombre y el teléfono
del cliente. Confirma D-018. **Motivo:** quien entra a la nube es el mismo dueño del negocio, que ya ve esos datos
en su punto de venta. **Idea para después** (no entra en esta versión): un ajuste en AD-EL POS para que el dueño
decida si se envían los datos de sus clientes, que aplicaría solo de ese momento en adelante.

### D-089 — El aviso de privacidad lo muestra AD-EL POS, y la nube no hace nada por él

En esta versión no se escribe un documento formal de privacidad. AD-EL POS muestra un aviso en su pantalla
«Reportes en línea» antes de conectar la sucursal: qué datos se guardan en la nube, quién los ve y que se puede
desconectar; el dueño lo acepta ahí. La nube no guarda ni comprueba esa aceptación. Cierra el pendiente que
dejaban D-018 y `docs/SECURITY.md` §5.4. **Motivo:** el dueño decide enviar sus datos en esa pantalla, antes de
que salga el primer registro; es el lugar donde el aviso le sirve.

### D-090 — La carpeta `docs/` se versiona

Se quita `docs/` del `.gitignore`, después de revisar que ninguno de sus archivos traiga secretos (contraseñas,
llaves privadas ni cadenas de conexión reales). **Motivo:** el contrato y el `README.md` remiten a la guía de
integración (`docs/INTEGRACION_ADEL_POS.md`), que no se podía clonar; AD-EL POS tuvo que leerla de una copia local
(respuestas §3.12). El repositorio es público (D-002), por eso la revisión va antes.

### D-091 — La pantalla de AD-EL POS se llama «Reportes en línea»

El contrato y la guía de integración la nombran así, y ya no «Configuración › ADEL POS Cloud». **Motivo:** AD-EL
POS ya muestra la función con ese nombre desde su etapa L2, igual que los requisitos (respuestas §3.12).

### D-092 — El panel de administración irá en `cloud-admin.sicrat.com`

Se construye en una etapa posterior; en esta solo queda anotado. AD-EL POS nunca llama a esa dirección: sus
peticiones van solo a la dirección de la nube (`cloud.sicrat.com` en el entorno `test`). **Motivo:** el panel es
para quien administra la nube; los puntos de venta solo conocen la dirección del servicio (respuestas §3.6).

### D-093 — Esta etapa es la versión `1.0.0-rc.2`, y la definitiva será el mismo código

El servicio (`adelcloud version`), el contrato y `openapi.yaml` dicen `1.0.0-rc.2`, y la etiqueta propuesta es
`v1.0.0-rc.2`. Cuando AD-EL POS confirme la candidata 2, la versión dentro de los archivos se cambia a `1.0.0` en
un commit mínimo aparte, sin ningún otro cambio, y ese commit lleva la etiqueta `v1.0.0`. Si AD-EL POS pide
correcciones, se hace una `rc.3` con el mismo procedimiento. **Motivo:** AD-EL POS copiará `contracts/v1/` sin
cambios para su implementación; lo que confirme debe ser exactamente lo que quede publicado.

> D-109 cambia el final: AD-EL POS pidió dos correcciones de texto, y el propietario decidió publicarlas en la
> `1.0.0` junto con la precisión de las columnas excluidas, sin candidata 3.

---

## Decisiones tomadas durante la etapa 2

### D-094 — Al versionar `docs/` entra también la copia del contrato de licencias

La regla `docs/` del `.gitignore` no estaba anclada a la raíz, así que también dejaba fuera del repositorio
`third_party/adelpos-license-contract-v1.1.1/docs/` (el contrato de licencias y su guía para la nube). Al quitar la
regla (D-090) esa carpeta se versiona junto con `docs/`. Se revisó igual que `docs/`: no trae secretos, y el
SHA-256 de sus dos archivos es el que lista `ORIGEN.md`. **Motivo:** `ORIGEN.md` ya la listaba como parte de la
copia, y la prueba `TestThirdPartyCopyIsIntact` de `internal/licensing` lee de ahí el contrato de licencias: en un
clon limpio de la `1.0.0-rc.1` esa prueba no encontraba el archivo. En la Mac del propietario pasaba porque la
carpeta sí existe en el disco.

### D-095 — El origen de las columnas dice «esquema 32», y el anexo A no se vuelve a extraer

`tools/contract-schemas` escribe `pos_schema_version: 32` (C12), y junto a él `annex_schema_version: 31` con una
nota: el anexo A del modelo de datos se extrajo del esquema 31, y las tablas del contrato no cambian en el 32. El
anexo no se toca. **Motivo:** el modelo de datos es un documento de AD-EL POS y este proyecto no tiene acceso a su
base para extraerlo otra vez. AD-EL POS ya hizo la comprobación que importa: comparó las columnas de su esquema 32
con `record-types.json` y encontró cero diferencias (respuestas §2.5); la migración 0032 solo agrega
`license_used_unlocks`, que no viaja. Decir solo «32» escondería de dónde salió cada columna.

### D-096 — Los dos tipos nuevos: grupo, columnas y el contenido de `quote_line`

`restaurant_item_versions` (C8) y `cash_shift_reports` (C9) quedan al final del grupo «Operación» (contrato §9.5),
los dos de «solo se agrega» y con `id` igual a su UUID. Sus tipos y su nulidad salen del anexo A, que trae completas
las dos tablas: no hizo falta tomar nada de las respuestas. Sus migraciones (`0004` y `0006`; `0008`) son las que
cita el modelo de datos (§1). El contrato no define las claves de `quote_line`: es una columna `jsonb`, viaja tal
cual y la nube la guarda sin revisarla. **Motivo:** el modelo de datos solo describe `quote_line` en general
(nombre, categoría, variante, importes y complementos), y fijar sus claves ataría el contrato a un detalle interno
de AD-EL POS que puede crecer. Por eso el `quote_line` del ejemplo de los vectores y el del simulador son
ilustrativos. Los ocho campos nuevos de `unit_cancellation` (C7) van al final de su lista, para no mover los que ya
existían.

### D-097 — En la carga inicial, la misma versión con otro contenido no es una alerta en los tipos que cambian

Con la carga inicial por partes (C4) y la versión `1` para los tipos que cambian (C2), un renglón que cambia entre
la lectura de dos partes puede llegar **dos veces por `history`**, con la misma versión y contenido distinto: al
leer por rangos de `ctid`, el renglón se vuelve a encontrar donde quedó su versión nueva. Con la regla de la
candidata 1, cada caso dejaba la alerta `record_changed_same_version`. Regla nueva: en un lote del flujo `history`
esa alerta solo se crea con los tipos que solo se agregan; con los que cambian, y con los que la nube no conoce, se
conserva el guardado sin alerta. En `live` no cambia nada. **Motivo:** no es un error ni se pierde nada. Si cambió
una columna que viaja, el disparador de AD-EL POS dejó ese cambio en la tabla de salida, y llega por `live` con una
versión mayor (posición + 1, de 2 en adelante), que gana sobre las dos lecturas. Las respuestas (§3.4) solo
analizan la repetición entre `history` y `live`; este caso salió al revisar el servicio contra C2 y C4. Sin la
regla, una carga inicial en horario de servicio dejaría alertas falsas. En los tipos que solo se agregan la alerta
se conserva en los dos flujos: su contenido nunca cambia, así que un contenido distinto sí es una anomalía. Está en
el contrato (§8.2 y §8.5), en `internal/records` (`alertsOnConflict`) y en los vectores (`version_scenarios`,
escenario `same_record_by_both_streams`). **Pendiente de confirmar por AD-EL POS** junto con la candidata 2.

### D-098 — Lo que el contrato agrega a las propuestas de AD-EL POS, para que nada quede implícito

Al escribir los cambios C1 a C16 en el contrato se agregaron cuatro precisiones que las respuestas no traían:

1. **Los borrados de las filas `legacy_*` no se envían** (§9.7). Al reemplazar un lote, AD-EL POS borra sus filas,
   pero esos tipos solo se agregan y no admiten `deleted: true`: irían a cuarentena (`append_only_deleted`). Basta
   el `status` del lote.
2. **Un registro puede citar al usuario reservado de soporte** (§9.4). Ese usuario no viaja (C12), pero otros
   registros pueden traer su `id` (por ejemplo, en `created_by`). La nube los acepta: nunca exigió que el usuario
   citado exista. Los reportes de las etapas siguientes deben contar con que ese usuario puede faltar.
3. **La versión de la carga inicial debe ser menor que la de cualquier cambio enviado por `live`** (§8.2). Es lo
   que hace funcionar «`1` en la carga inicial y posición + 1 en `live`»; el contrato lo dice como regla, y esos
   números como la forma recomendada.
4. **`GET /api/health` está fuera de `/api/v1`** (§6.4), y consultarlo antes de vincular evita un rechazo
   `signature_invalid` que no explica la causa (§3.2). Un rechazo no consume la clave de conexión (§5.4), pero sí
   cuenta como intento fallido.

**Motivo:** son consecuencias de los cambios aceptados (D-087), no cambios nuevos; decirlas evita que AD-EL POS las
descubra en las pruebas.

### D-099 — El historial reemplazado en el servicio: el estado de cada lote (C6)

`ingest.legacy_batches` (migración `0002_historial_reemplazado.sql`) pasa de guardar solo los lotes completos a
guardar **el estado de cada lote** del historial anterior que la nube conoce de una sucursal:

| Estado | Cómo se guarda | Cuándo |
| --- | --- | --- |
| En carga | `completed_at` nulo, `replaced_at` nulo | La nube conoce el lote, pero no se ha cerrado una carga inicial que lo traiga |
| Vigente | `completed_at` con fecha, `replaced_at` nulo | Se cerró una carga inicial en la que llegó su renglón con `status: "completed"` |
| Reemplazado | `replaced_at`, `replaced_reason` y `replaced_epoch_id` | `replaced_by_pos`: su renglón dice `status: "replaced"`, o llegó borrado. `not_in_epoch`: se cerró la carga inicial de una época y su renglón no llegó en ella |

Cómo quedan las reglas de la etapa 1:

- **D-031 sigue igual:** las filas `legacy_*` (y los renglones de `legacy_import_batches`) nunca se marcan como
  «ya no está en el punto de venta». Lo que deja de existir se lleva **por lote**, con el estado de arriba. Las
  filas de un lote reemplazado se conservan siempre.
- **D-067 sigue igual** (un lote queda completo al cerrar la carga inicial), y `data.legacy_batches_complete` lista
  solo los lotes vigentes: `completed_at IS NOT NULL AND replaced_at IS NULL`.
- **D-062 cambia para el historial:** una tabla `legacy_*` sin `batch_id` se compara contra las filas de los lotes
  cuyo renglón llegó **en la época vigente** con `status: "completed"`; con `batch_id`, contra las filas de ese
  lote, sea cual sea su estado; y `legacy_import_batches`, contra los renglones que llegaron en la época vigente.
  Lo demás de D-062 no cambia.

Lo que decidí al programarlo (`internal/ingest/legacy.go`, `syncLegacyBatches`):

1. **El estado se calcula de lo guardado**, no del registro que llega: después de aplicar el lote se lee el
   renglón de `legacy_import_batches` que quedó en `facts.records`. Un registro con una versión menor se ignora
   (contrato §8.5) y no debe mover el estado del lote.
2. **Un renglón borrado (`deleted: true`) también deja el lote reemplazado** (`replaced_by_pos`). AD-EL POS no borra
   esos renglones, pero el tipo cambia y el contrato lo admite; sin esta regla un lote borrado seguiría contando.
3. **Un `status` que no sea `completed` ni `replaced` no cambia el estado:** el lote se anota y no queda completo.
   AD-EL POS no envía otros (`importing` nunca sale de su transacción).
4. **Sin alerta cuando no hay novedad:** un lote que la nube conoce ya reemplazado se anota así, sin alerta (nunca
   lo tuvo vigente); y si el punto de venta confirma con `replaced` un lote que ya estaba `not_in_epoch`, solo
   cambia el motivo. La alerta `legacy_batch_replaced` es una por lote y época, con el motivo y, si viene, el lote
   que lo reemplazó.
5. **Un lote reemplazado vuelve a estar vigente** solo si su renglón llegó en la época vigente con `completed` **y**
   la carga inicial de esa época está cerrada (o al cerrarla). Antes del cierre espera: así nunca están vigentes a
   la vez el lote que vuelve y el que lo había reemplazado (el caso «restaurar entre la importación A y su
   reemplazo B»).
6. **Los cortes del historial no usan el estado guardado**, sino lo que llegó en la época. El corte del historial
   viaja al final del último lote `history` y se compara en su posición (D-034), **antes** de cerrar la carga
   inicial: en ese momento el estado guardado todavía es el de la época anterior, y compararlo daría una alerta
   falsa justo en los casos de restauración. Lo que llegó en la época (el renglón con `completed`) ya es definitivo
   en ese punto, y coincide con el estado guardado en cuanto la carga se cierra.
7. **La migración no aplica `not_in_epoch` hacia atrás.** Deja como reemplazados (`replaced_by_pos`) los lotes
   cuyo renglón guardado ya dice `replaced` o está borrado, y anota los que la nube conocía sin estado. No revisa
   las épocas ya cerradas: con la `rc.1` esa regla no existía, y aplicarla dejaría de contar filas por una regla
   que el punto de venta no conocía cuando las envió. El siguiente cierre de carga inicial la aplica.

**Cómo filtrarán los reportes** (etapa posterior): una fila `legacy_*` cuenta solo si su `batch_id` es el de un
lote vigente de su sucursal:

```sql
EXISTS (SELECT 1 FROM ingest.legacy_batches lb
        WHERE lb.branch_id = r.branch_id
          AND lb.legacy_batch_id::text = r.data->>'batch_id'
          AND lb.completed_at IS NOT NULL
          AND lb.replaced_at IS NULL)
```

Es el mismo conjunto que informa `data.legacy_batches_complete` y que `adelcloud admin registros` muestra como
«vigente». Cuando existan los reportes, esa condición irá en una vista para que ninguno la repita ni la olvide.
Mientras se carga una época nueva, los reportes siguen mostrando el lote que estaba vigente; el cambio de lote
ocurre en la misma transacción que cierra la carga inicial.

**Motivo:** las tres reglas que aceptó el propietario (D-087, cambio C6) dicen qué debe pasar; estas precisiones
son las que hacen falta para que pase igual en los cuatro casos reales de las respuestas (§2.7), que están en los
vectores (`epoch_scenarios`, escenarios `legacy_…`). Los casos de borde están en
`internal/integration/legacy_test.go`.

### D-100 — Los cortes de control de C3 no cambian la comparación del servicio

Revisé la comparación (D-034 y D-062) contra las reglas nuevas de C3 y contra la carga inicial por partes (C4), y
**no hace falta cambiarla** para las tablas que no son del historial anterior. Por qué ya cumple:

| Regla de C3 o de C4 | Qué hace la nube | Por qué cuadra |
| --- | --- | --- |
| El corte se calcula en la instantánea del envío y va después de sus registros | Lo compara en su posición dentro del lote (D-034) | Lo que va antes ya está aplicado: es exactamente lo que esa instantánea veía |
| Si los registros de la instantánea ocupan varios lotes, el corte va al final del último | Un lote solo se acepta si el anterior de su flujo ya se aceptó | Al llegar el corte, los lotes anteriores ya están aplicados |
| El corte posterior a la carga inicial sale de una instantánea posterior a la última parte, y viaja por `live` después del `200` de `complete: true` | Compara solo en `live` y con la carga inicial ya cerrada, contra lo que llegó en la época vigente | En ese momento la nube tiene todas las partes y todos los cambios de `live` hasta esa instantánea |
| Con la carga por partes, un registro puede llegar dos veces: en su parte y por `live` (o dos veces por `history`, D-097) | Guarda un registro por tipo e `id` | Cuenta una sola vez, y con el contenido de la versión mayor |
| Un registro borrado después de leer su parte llega por `live` con `deleted: true` | No cuenta los borrados | El punto de venta tampoco lo cuenta: ya no lo tiene |
| Un corte que llega antes del cierre de la carga inicial | `not_compared`, sin alerta, y ese `id` no se vuelve a comparar en la época (D-062) | Por eso la segunda condición es del punto de venta: si lo manda antes, ese corte se pierde como control, sin dar una alerta falsa |

Las dos condiciones del corte posterior a la carga inicial las cumple el punto de venta; la nube no puede
comprobarlas. Si no se cumplen, el resultado es `mismatch` (instantánea anterior a la última parte) o
`not_compared` (enviado antes del `200`): en ningún caso se pierde un dato.

Lo único que cambió en la comparación es lo del historial anterior, y sale de C6 (D-099): las tablas `legacy_*`
se comparan contra las filas de los lotes vigentes.

Una precisión que el contrato agrega (§12.3): **el corte cuenta solo los renglones que viajan.** Con C12, el
usuario y el rol reservados de soporte no se envían; un corte de `users` o de `roles` que los contara no cuadraría
nunca. Los cortes sugeridos son los de las tablas que mueven dinero, que viajan completas, así que hoy no cambia
nada.

**Motivo:** el prompt (§5.3) pide dejar escrito por qué ya cumple si la comparación no cambia. Los vectores lo
muestran en `checkpoint_scenarios`: el corte posterior a la carga inicial con un registro que llegó por los dos
flujos, el corte al final del último lote de una instantánea, y el corte enviado antes del cierre, que no se
compara ni entonces ni después.


### D-101 — El simulador: versiones por flujo y época con semilla

El simulador hace lo que el contrato recomienda al punto de venta (§8.2, §8.5 y §11.2):

- **Versiones.** En la carga inicial todo viaja con versión `1`. En `live`, un tipo que cambia viaja con la
  posición de su cambio en el diario **más 1**; uno que solo se agrega, con `1`.
- **Época.** Sale de tres partes con la fórmula de ejemplo: `md5(semilla ‖ ':' ‖ OID ‖ ':' ‖ system_identifier)`.
  Se escribe **con forma de UUID** (36 caracteres, con guiones), como hace hoy el código de AD-EL POS
  (`…::uuid::text`, respuestas §2.3). Para la nube es un texto opaco; así se prueba con la forma real.
- **Qué cambia en cada caso.** Restaurar un respaldo en la misma carpeta: el OID (de 16385 en pasos de 6657, los
  números de la prueba de AD-EL POS). Restaurar el respaldo de otra instalación (`--desde`) en una carpeta sin
  base: la semilla es la del respaldo, el OID es el de la primera base de un clúster nuevo (16385 otra vez) y
  cambia el clúster. Época a propósito: la semilla.
- **La semilla va en `estado.json`**, junto con los demás datos que el simulador trata como parte de la base (la
  semilla de los datos y el historial anterior). En AD-EL POS vive en la base y regresa con el respaldo; aquí
  «la semilla del respaldo» es la que la carpeta tiene en ese momento. No cambia el resultado: al restaurar la
  época cambia por el OID.
- **Una carpeta de la candidata 1** (época al azar, sin partes) conserva su época. Recibe sus partes la primera
  vez que necesita otra.

**Motivo:** el prompt (§5.6) pide que el simulador se comporte como el AD-EL POS del contrato nuevo, y una carpeta
que ya está vinculada en el VPS debe seguir sirviendo después de actualizar.

### D-102 — El simulador: qué corte de control manda cada comando

- **El corte posterior a la carga inicial lo mandan solos** todos los comandos que suben una carga inicial
  (`historial`, `restaurar`, `epoca-nueva` y `legacy-importar`), una vez por época y solo después del `200` del
  lote con `complete: true`. Si el comando se interrumpe antes, el siguiente `historial` lo manda.
- **`corte-control` es el corte diario.** Dice a qué hora lo mandaría AD-EL POS en esa instalación: la hora de
  inicio del día más el retraso fijo (los primeros 4 bytes del SHA-256 del `server_id`, módulo 120, el ejemplo de
  las respuestas §3.2). El simulador no tiene reloj propio: el corte sale cuando se le pide.
- **Los dos cuentan las tablas `legacy_*` completas, sin `batch_id`.** En la base de AD-EL POS solo están las filas
  del lote vigente (al reemplazar un lote borra sus filas), así que para cuadrar la nube no debe contar las filas
  que conserva de un lote reemplazado. Es la comprobación de punta a punta de C6. El corte que cierra la carga
  inicial (por `history`) sigue limitado a su lote.
- Como el corte posterior a la carga es el lote `live` número 1 de cada época, el primer lote de operación es el
  número 2.

**Motivo:** el contrato (§12.3) dice que el corte posterior a la carga lo manda el punto de venta al recibir ese
`200`, no una persona; y el simulador es la referencia de comportamiento para AD-EL POS.

### D-103 — El simulador: importar el historial otra vez (`legacy-importar`)

- **Solo en una base sin operación propia** (sin cuentas ni turnos de caja), como AD-EL POS (respuestas §2.7). Se
  genera con `historial --cuentas 0`. Por eso la prueba de punta a punta lo recorre con otra instalación y otra
  sucursal.
- Sirve para los dos casos: si la base ya tenía un lote, el nuevo lo **reemplaza** (el anterior queda con
  `status: "replaced"`, `replaced_at` y `replaced_by`, y sus filas dejan de existir); si no tenía, es la
  **primera importación**.
- **Empieza una época nueva a propósito solo si la instalación está vinculada** (contrato §11.5). Sin vinculación
  no hace falta: el lote viaja con la carga inicial al vincular.
- **Lo que el simulador no recorre:** restaurar un respaldo anterior a una importación (los casos 2 y 3 de la tabla
  del contrato §11.5). `restaurar --perder` regresa la base contando cuentas, y en una instalación limpia todas
  las cuentas son posteriores a la importación. Esos casos están en los vectores (`epoch_scenarios`, escenarios
  `legacy_restore_…`) y en `internal/integration/legacy_test.go`.

**Motivo:** un simulador que importara con operación propia produciría casos que AD-EL POS no permite.

### D-104 — El respaldo corre completo como `postgres`, y la carpeta de respaldos es suya (sustituye a D-080)

En el VPS, el respaldo falló. Corría como `root` y bajaba a `postgres` con `setpriv` solo para `pg_dump`; con
todas las protecciones de la unidad juntas, `setpriv` no pudo cambiar de usuario (`setresuid failed: Operation not
permitted`), aunque con cada protección por separado sí podía. systemd no se puede probar en la Mac, así que en
lugar de buscar qué combinación lo impide **se quitó el cambio de usuario** (lo pidió el propietario, prompt §6.1):

- la unidad corre con `User=postgres` y `Group=postgres`, y el guion ya no usa `setpriv`;
- la carpeta `/srv/adelpos-cloud/test/backup` pasa a ser de `postgres:postgres`, con permisos `0700`;
- lo demás no cambia: archivo temporal, comprobación con `pg_restore --list`, nombre definitivo, borrar los de más
  de 14 días solo si el respaldo salió bien, las 10:10 UTC y el aviso de la copia fuera del VPS.

Dos agregados míos:

- la unidad queda **sin ninguna capacidad** (`CapabilityBoundingSet=` y `AmbientCapabilities=` vacíos). Ya no
  necesita ninguna, y es lo mismo que usa la unidad de la API, que sí corre en el VPS. No agregué ninguna otra
  protección que no esté probada ahí;
- el guion **se niega a correr como `root`**, con un mensaje que dice cómo correrlo. Como `root`, `pg_dump`
  fallaría con un error de PostgreSQL que no explica nada.

**Motivo:** el usuario `postgres` ya tiene acceso a todos los datos de la base, así que ser dueño de los respaldos
no le da nada nuevo; y así ningún proceso necesita cambiar de usuario. De paso, restaurar es más simple: `postgres`
lee el respaldo directamente (antes hacía falta `sudo cat … | sudo -u postgres pg_restore`).

### D-105 — La referencia y el simulador consultan el entorno de la nube antes de vincular (C10)

El contrato (§3.2, cambio C10) dice que el punto de venta consulta `GET /api/health` antes de vincularse y que, si
la nube es de otro entorno, muestra «Esta dirección es de otro entorno» sin presentar la clave. Hasta el paso 10
esa regla estaba solo en el documento y en `openapi.yaml`: ni el cliente de referencia ni el simulador la hacían.
Se agregó:

- **en `contracts/v1/reference/client.go`:** `HealthURL` (la dirección de salud sale de la dirección base, cambiando
  su final `/api/v1` por `/api/health`), `Client.Health` (la consulta, sin firma ni desafío) y
  `Client.EnvironmentMatches` (la comparación con el entorno para el que firma la instalación). Sus pruebas están
  en `client_test.go`, con un servidor de mentira de la biblioteca estándar;
- **en el simulador:** `vincular` hace esa consulta antes de pedir el desafío. Con otro entorno termina con el
  aviso, no pide ningún desafío, no presenta la clave y no guarda la dirección. La prueba
  `TestSimulatorChecksTheEnvironmentBeforeLinking` (`internal/integration`) comprueba que la clave sigue sirviendo.

Dos límites:

1. `HealthURL` exige que la dirección base termine en `/api/v1`, como dice el contrato (§2.1). Con otra forma
   devuelve un error en lugar de adivinar la ruta.
2. El simulador compara con el entorno para el que firma (`--entorno`, `test` por omisión) y no con el campo
   `environment` de su licencia. En AD-EL POS los dos son el mismo valor (§3.2); en el simulador, `--entorno` sirve
   justamente para probar este aviso.

**Motivo:** la referencia se entrega como «un cliente que ya hace todo el recorrido» y el simulador como «lo que
hará AD-EL POS». Una regla del contrato que ninguno de los dos cumple queda sin probar de punta a punta, y
AD-EL POS la tendría que programar sin ejemplo. No cambia el contrato, los esquemas ni los vectores.

---

## Cierre de la etapa 2: decisiones del propietario

Las tomó el propietario el 7 de diciembre de 2026, después de que AD-EL POS revisó la candidata 2 (`1.0.0-rc.2`)
contra su código (`docs/referencia/RESPUESTA_CONTRATO_NUBE_RC2.md`, «la respuesta» en lo que sigue). AD-EL POS
confirmó todo lo demás de la candidata 2.

### D-106 — Corrección 1: `quantity_before` se cuenta por versión, no por partida

Se acepta tal como la propone AD-EL POS (la respuesta, «Corrección 1»). En `unit_cancellation` (contrato §10.1),
`quantity_before` son las unidades activas **de esa versión** (`version_id`) que tenía la cuenta antes del cambio,
y una cancelación se reporta con un renglón por cada `event_id` y `version_id`. Solo cambia el texto del contrato y
de la guía (12.1). **Motivo:** AD-EL POS cuenta por versión en las cuentas, en las operaciones y en su reporte
«Modificaciones de cantidades». Una cuenta puede tener la misma partida en dos versiones activas (se divide la
cuenta, se edita la partida en una mitad y se vuelven a juntar); si la nube leyera `quantity_before` por partida y
agrupara por `event_id` e `item_id`, la cantidad nueva saldría mal, incluso negativa. Con la misma regla, los dos
reportes cuadran.

### D-107 — Corrección 2: las indicaciones de preparación sí viajan, dentro de `quote_line`

Se acepta la **primera opción** de AD-EL POS (la respuesta, «Corrección 2»). Las indicaciones de preparación que
escribe el personal (`notes` y `quick_notes`, en la partida y en cada componente) **sí viajan** dentro de
`quote_line`; no se le pide a AD-EL POS que las quite. Solo se corrige el texto del contrato (§9.5 y §9.8) y de la
guía (1.4, 4.3 y 14), que daban a entender que no viajaban. `request` sigue sin viajar. **Motivo:** es el mismo
criterio que las notas de las cuentas (C13, D-088): el dueño ya ve esos textos en su punto de venta. Y el contrato
debe decir con exactitud qué datos viajan, sobre todo los textos libres que puede escribir el personal.

### D-108 — La nube descarta sin guardar las columnas que el contrato excluye de cada tipo

Si un registro trae una columna que el contrato excluye de su tipo (por ejemplo, `request` en
`restaurant_item_versions` o `snapshot` en `cash_shift_reports`), la nube **la descarta sin guardarla** y deja una
alerta, en lugar de guardarla. Con los cinco detalles de la respuesta (§5):

1. la lista es `excluded` de `schemas/record-types.json`; una columna que no está en `columns` ni en `excluded`
   sigue siendo desconocida y se guarda (contrato §8.6);
2. una columna prohibida sigue mandando el registro a cuarentena (§9.2), aunque también esté en `excluded`: la
   regla de las prohibidas va primero;
3. solo cuentan las claves de primer nivel de `data`, nunca las de dentro de un valor `jsonb`;
4. el registro se aplica sin esas columnas, y la comparación de contenido se hace ya sin ellas;
5. una alerta por lote, no una por registro.

**Motivo:** el contrato dice que esas columnas no viajan, pero hasta la candidata 2 eso lo cumplía solo el punto de
venta: si llegaban por un error, la nube las guardaba como cualquier columna que no conoce (`docs/SECURITY.md`
§3.4, «Límite»; era la pregunta abierta al cerrar la candidata 2). No cambia nada de lo que envía AD-EL POS, que lo
confirmó: su serializador arma cada registro solo con la lista `columns`, así que con AD-EL POS esa alerta nunca
debería aparecer.

### D-109 — No hay candidata 3: la `1.0.0` sale en esta misma pasada (cambia a D-093)

Las dos correcciones (D-106 y D-107) y la precisión de las columnas excluidas (D-108) entran juntas, y lo que se
publica es la **`1.0.0`**, con la etiqueta `v1.0.0`. Cambia el final de D-093, que pedía una `rc.3` si AD-EL POS
pedía correcciones, y un commit que solo cambiara el número si no. **Motivo:** lo propuso AD-EL POS en su
respuesta. Las dos correcciones son solo de texto (no cambian ningún esquema, `record-types.json`, la referencia en
Go ni un vector), y la precisión de las columnas excluidas, que AD-EL POS ya confirmó, de todos modos cambiaba el
texto de la sección 8.6 para la `1.0.0`.

### D-110 — La regla del `ctid` y las seis sugerencias de la guía quedan como las propone AD-EL POS

La guía de integración toma la regla exacta de la respuesta (§4, sugerencia 1): en la carga inicial, los tipos que
cambian se leen siempre por su llave primaria, y solo los que nada más se agregan pueden leerse por rangos de
`ctid`. Cada una de las seis sugerencias queda marcada con lo que AD-EL POS decidió: adoptarla o adaptarla, y cómo.
**Motivo:** AD-EL POS lo probó: leer por `ctid` una tabla que cambia, con el filtro del disparador, perdió 517 y
539 renglones de 48,000 en dos corridas; por llave primaria, ninguno. Las sugerencias son sobre cómo se programa
AD-EL POS, no sobre el contrato, así que la decisión es suya.

---

## Decisiones tomadas durante el cierre de la etapa 2

Las tomó Claude Code el 7 de diciembre de 2026, al aplicar la precisión de las columnas excluidas (D-108), donde el
prompt del cierre dejaba un detalle sin definir. En cada caso se escogió la opción que guarda menos.

### D-111 — Columnas excluidas: dónde se descartan y qué se cuenta

- **Las descarta la referencia del contrato** (`CheckRecord`, en `contracts/v1/reference`), después de revisar las
  columnas prohibidas y antes de validar el contenido. Devuelve cuáles eran en `Checked.Dropped`. Así el contenido
  canónico y su huella nunca las incluyen, y AD-EL POS puede ejecutar la misma regla con los vectores.
- **Cuenta el nombre exacto** de una clave de primer nivel de `data`, **con cualquier valor**, también `null`. Las
  columnas excluidas no se validan. Un tipo desconocido no tiene columnas excluidas.
- **Con una columna prohibida, gana la prohibida:** el registro va a cuarentena con `forbidden_column`, y en él no
  se cuenta ninguna columna excluida (D-028).
- **Un registro que va a cuarentena por otro motivo** y que traía una columna excluida **no conserva su contenido
  original**, igual que con una prohibida (amplía D-065). Sus columnas excluidas sí se cuentan.
- **Un registro borrado que trae `data`** también cuenta, aunque la nube no use ese contenido.

**Motivo:** el propietario decidió que esas columnas no se guarden (D-108), y la respuesta de AD-EL POS pide que la
comparación de contenido se haga ya sin ellas: lo más simple es quitarlas en el único lugar por donde pasa todo
registro. En la cuarentena, el contenido original se guarda como llegó, sin separar columnas: guardarlo habría
dejado ahí la columna excluida. El nombre es exacto porque la lista `excluded` trae los nombres de las columnas de
AD-EL POS tal como son, igual que `columns`; la regla sin distinguir mayúsculas es solo de las prohibidas (D-028).

**Consecuencia para las versiones 1.x:** si una versión posterior del contrato decide que una columna hoy excluida
empiece a viajar, la nube tiene que actualizarse **antes** que el punto de venta. Mientras no lo haga, la
descartaría con su alerta, en lugar de guardarla como hace con una columna que no conoce. Una columna del todo
nueva no tiene ese cuidado: no está en `excluded`, y se guarda.

### D-112 — El cuerpo original de un lote tampoco se guarda si trae una columna excluida (amplía D-086)

Si algún registro de un lote trae una columna que el contrato excluye de su tipo, el cuerpo original de ese lote no
se guarda: queda solo su renglón, como si ya se hubiera depurado, con el mismo trato que D-086 da a las columnas
prohibidas. Aplica también cuando ese registro fue a cuarentena por otro motivo y cuando es un borrado que trae
contenido. Repetir el lote sigue siendo una repetición. **Motivo:** lo pide el prompt del cierre (§4.2). Si no, la
columna descartada quedaría guardada 30 días en el cuerpo del lote y de ahí pasaría a los respaldos. Lo comprueba
`TestExcludedColumnIsNotKeptAnywhere`, que busca el valor en todas las tablas.

### D-113 — La respuesta del lote cuenta las columnas descartadas, sin migración nueva

- La respuesta `200` de un lote trae **`records.excluded_columns_dropped`**: cuántas columnas excluidas traían sus
  registros (cada columna de cada registro). Viene siempre; con un punto de venta que cumple el contrato es `0`.
  El esquema de la respuesta la declara como obligatoria, igual que los otros tres conteos.
- **No rompe la compatibilidad:** es un campo nuevo en una respuesta, que el contrato permite agregar (sección
  17.1), y los esquemas de respuesta son abiertos (D-051). Quien se quedó con la candidata 2 lo ignora.
- **No se guarda en la base, y por eso no hay migración nueva.** En un lote repetido se vuelve a calcular de su
  contenido, que es idéntico al de la primera vez (`records.ExcludedColumns`).

**Motivo:** el punto de venta se entera en la misma respuesta de que mandó algo que no debía, sin esperar a que
alguien consulte las alertas. Guardar el conteo habría pedido una columna nueva en `ingest.batches` y una migración
para un número que se puede calcular; sin migración, actualizar el VPS es solo cambiar el programa.

**Límite aceptado:** el conteo de una repetición sale de la lista `excluded` del programa que la atiende. Si un lote
con columnas excluidas se envió a la candidata 2 (que las guardaba) y se repite ya con la `1.0.0`, la repetición
responde el conteo aunque la primera vez no se descartaron. Solo puede pasar con un punto de venta que no cumple el
contrato. En el VPS de prueba no pasó: ahí solo ha enviado el simulador, que nunca manda una columna excluida (lo
vigilan sus pruebas desde este cierre).

### D-114 — La alerta `excluded_columns_dropped`: su llave y su detalle

Una alerta por lote, con la llave `excluded_columns_dropped:<época>:<batch_id>` (la misma forma que
`record_quarantined`; se suma a la lista de D-061). Su detalle trae `batch_id`, `stream`, `sequence`, `count`
(columnas descartadas), `records` (registros que traían alguna) y `columns` (por tipo y por columna, cuántas veces).
**Nunca trae un valor.** Un lote repetido no la vuelve a contar, porque no se aplica otra vez. **Motivo:** con el
tipo y la columna basta para corregir el programa del punto de venta; el valor es justo lo que no debe quedar
guardado.

### D-115 — Vectores: la clave `dropped_columns` y los casos nuevos al final de `record_cases`

Un caso de `record_cases` trae la clave nueva **`dropped_columns`** solo cuando la nube descarta alguna columna: la
lista de sus nombres, en orden alfabético. Los seis casos del prompt (§4.3) van **al final** de la sección, que pasa
de 94 a 100 casos. Los esquemas por tipo (`schemas/records/*.schema.json`) y `record-types.json` no cambian: un
esquema JSON acepta una columna excluida igual que una desconocida, y por eso esos casos válidos dicen
`schema_valid: true`. **Motivo:** los 94 casos de la candidata 2 quedan idénticos y en su lugar, así que quien ya
los ejecutaba no tiene que tocar nada; y la clave nueva dice el resultado esperado sin cambiar el significado de
las que ya había. Qué descarta la nube lo dice la referencia en Go, no el esquema JSON, igual que pasa con las
columnas prohibidas.

---

## Decisiones tomadas durante la etapa 3 (panel y conexión automática)

### D-116 — El panel es otro comando del mismo programa: `adelcloud panel`, en su propio proceso

El panel lo sirve el mismo binario `adelcloud`, con el comando nuevo **`adelcloud panel`**, que corre como un
servicio de systemd aparte (`adelcloud-test-panel.service`) y escucha en **`127.0.0.1:8711`**
(`ADELCLOUD_PANEL_LISTEN`). `adelcloud api` no cambia y no sabe nada del panel. **Motivo:** cada proceso solo tiene
sus propias rutas, así que «ninguna ruta del panel existe en `cloud.sicrat.com`» no depende de Nginx ni de un
prefijo: aunque Nginx mandara una petición al puerto equivocado, el otro proceso responde `404`. Un solo binario
se compila y se copia igual que hoy, y un problema en el panel (o reiniciarlo) no detiene la recepción de datos.

### D-117 — El frontend compilado va dentro del programa, y `web/admin/dist/` entra al repositorio

El frontend (React, TypeScript y Vite, con `minify: false`) vive en `web/admin/`. Lo compilado queda en
`web/admin/dist/` y el paquete Go `web/admin` lo incluye en el binario con `go:embed`. La carpeta `dist/` se guarda
en el repositorio. **Motivo:** el VPS no necesita Node ni archivos sueltos que copiar y mantener al día; y cualquiera
puede hacer `go build` desde un clon limpio sin instalar Node. Como `minify: false`, lo compilado se puede leer.
Se regenera con `scripts/build-panel.sh` (que usa `npm ci`) y una prueba de Go revisa que `dist/` tenga su
`index.html` y que no traiga scripts en línea (la CSP los prohibiría).

### D-118 — Cómo aplica el panel la seguridad por renglón

El panel se conecta con el **usuario `app`** (`ADELCLOUD_DATABASE_URL`), con las mismas revisiones de arranque que
la API (no puede ser dueño de tablas ni saltarse RLS). Las reglas:

- **Todo dato de una cuenta se lee y se escribe dentro de `db.InAccount`**, igual que en la API: las políticas
  `tenant` de siempre son las que filtran.
- Para saber **de qué cuenta es algo** antes de abrir esa transacción, el panel usa funciones `SECURITY DEFINER`
  que solo devuelven identificadores, como `core.find_link` de la etapa 1: `core.account_ids()`,
  `core.find_branch(branch_id)`, `core.find_branch_by_license(license_id)` y `ops.find_alert(alert_id)`. El panel
  «es el administrador» porque puede recorrer las cuentas una por una, no porque tenga una política que vea todo.
- El único movimiento entre cuentas (pasar la licencia guardada de un `license_id` a la sucursal que lo acaba de
  registrar, D-034) lo hace `core.rehome_license(license_id, branch_id)`, que solo mueve la licencia a la sucursal
  que tiene registrado ese `license_id`.
- `internal/admin` se adaptó para trabajar así con cualquiera de los dos usuarios. La terminal sigue usando el
  dueño, con los mismos comandos y la misma salida.

Al usuario `app` se le agregan `INSERT` en `core.accounts`, `core.branches` y `core.link_codes`, y `UPDATE` en
`core.accounts`. **Motivo:** el prompt pide el usuario `app`; con él, un error de programación en el panel (olvidar
filtrar por cuenta) no puede mezclar datos de dos clientes, que es justo lo que la RLS cuida. **Lo que no protege:**
quien lograra ejecutar SQL arbitrario como `app` podría recorrer cuentas con `core.account_ids()`; eso ya era
posible antes adivinando identificadores, y la defensa contra eso sigue siendo no tener inyección de SQL (todas las
consultas usan parámetros).

### D-119 — Las tablas del panel van en el esquema `panel`, sin RLS

Usuario, sesiones, dispositivos recordados, códigos de respaldo, bitácora y alertas del panel van en un esquema
nuevo, **`panel`**. No llevan `account_id` ni RLS: son del administrador, no de un cliente. **Motivo:** separarlas
deja claro que la API pública no las usa (ningún archivo de `internal/httpapi` las toca), y que nada de un
restaurante vive ahí. Las contraseñas, los tokens y los códigos se guardan solo como hash (D-122, D-123).

### D-120 — La bitácora del panel es `panel.audit`; lo que toca una cuenta va además a `ops.audit`

Todo lo que pasa en el panel queda en **`panel.audit`**, con la IP, el correo y el navegador: entradas y salidas,
fallos, bloqueos, cambios de seguridad, consultas y acciones. Las acciones que cambian una cuenta (crear, suspender,
generar una clave, desvincular, aprobar un reemplazo…) quedan **también** en `ops.audit`, igual que las de la
terminal, con el autor `panel:<correo>` y la IP en el detalle. **Motivo:** con el usuario `app`, la RLS no deja
escribir en `ops.audit` un renglón sin cuenta (una entrada al panel no es de ninguna cuenta), y así la historia de
cada cuenta sigue completa en un solo lugar, sea quien sea quien hizo el cambio.

### D-121 — Las alertas de acceso al panel van en `panel.alerts`

Los fallos de acceso y los bloqueos crean alertas `panel_access_failed` y `panel_access_locked` (una por IP y por
día, que cuenta sus ocurrencias) en **`panel.alerts`**, con la misma forma que `ops.alerts`. El panel las muestra en
la misma lista de alertas, y se atienden igual. **Motivo:** `ops.alerts` exige una cuenta, y un intento de entrar al
panel no es de ninguna.

### D-122 — Contraseña con argon2id; TOTP con SHA-1 y secreto de 160 bits; códigos de respaldo con argon2id

- **Contraseña:** argon2id con 64 MiB, 3 pasadas y 2 hilos, sal de 16 bytes, guardada en el formato PHC
  (`$argon2id$v=19$m=65536,t=3,p=2$…`). De 12 a 200 caracteres. El panel calcula a lo más dos a la vez, para que
  muchas peticiones juntas no agoten la memoria.
- **TOTP:** RFC 6238 con SHA-1, 6 dígitos y pasos de 30 s, con tolerancia de un paso antes y uno después. El
  secreto es de 20 bytes al azar. Se guarda el número del último paso aceptado y solo se acepta un paso mayor: así
  un código no sirve dos veces. **Motivo de SHA-1:** es lo único que entienden todas las aplicaciones de
  autenticación; en TOTP (HMAC) no tiene el problema de colisiones de SHA-1.
- **Códigos de respaldo:** 10 códigos de 10 caracteres de Crockford (50 bits), escritos `XXXXX-XXXXX`, guardados
  con argon2id. **Motivo:** con un hash rápido, 50 bits se podrían romper si alguien se llevara la base. Sus
  parámetros son más ligeros que los de la contraseña (19 MiB, 2 pasadas, 1 hilo, el mínimo que recomienda OWASP):
  un código usado se busca entre hasta 10 hashes, y con los de la contraseña la búsqueda tardaría varios segundos.

### D-123 — Sesiones, dispositivos recordados y CSRF

- Los tokens de sesión y de dispositivo son de 32 bytes al azar. La base guarda solo su SHA-256.
- Cookies `__Host-adelcloud_session` y `__Host-adelcloud_device`: `HttpOnly`, `Secure`, `SameSite=Strict`,
  `Path=/`, sin dominio. La de dispositivo dura 30 días contados desde que se crea (no se alarga con el uso).
- Una sesión pasa por estados: `password` (falta el código), `enroll` (falta activar el 2FA) y `full`. Cada vez que
  cambia de estado se le da un token nuevo, para que nadie pueda fijar una sesión ajena.
- Vence a las 12 horas sin uso. Una sesión a la que le falta el código o activar el 2FA (`password` o `enroll`)
  vence a los 15 minutos sin uso. Cambiar la contraseña o restablecer el 2FA cierra todas las sesiones y olvida
  todos los dispositivos (quedan en la base con su fecha y motivo).
- El mantenimiento diario marca como cerradas (`expired`) las sesiones vencidas y borra las sesiones cerradas y los
  dispositivos vencidos o quitados hace más de 90 días. Lo que pasó sigue en `panel.audit`, que no se borra.
- **CSRF:** cada sesión tiene un token que el frontend recibe en `GET /api/admin/session` y manda en el encabezado
  `X-CSRF-Token` en todo lo que cambia algo. Además, toda petición que cambia algo debe ser `application/json` y,
  si el navegador manda `Origin` o `Sec-Fetch-Site`, deben ser del mismo sitio. **Motivo:** `SameSite=Strict` ya
  impide casi todo; el token y las revisiones de origen cubren lo que queda (navegadores viejos, subdominios).

### D-124 — El límite de intentos se guarda en la base, por IP y por correo

Cada fallo de contraseña o de código queda en `panel.audit`. Al quinto fallo en 15 minutos de una IP, o de un
correo, se anota un bloqueo de 15 minutos; mientras dura, el panel responde `429` **sin revisar la contraseña**. Los
fallos que cuentan son los posteriores al último bloqueo. **Motivo:** guardarlo en la base hace que un reinicio no
borre los bloqueos, y que los fallos y bloqueos queden en la bitácora como pide el prompt. **Consecuencia aceptada:**
quien conozca el correo puede bloquear al propietario 15 minutos; el prompt pide el límite por usuario.

### D-125 — Qué se hace desde el panel y qué solo desde la terminal

- **Cambiar la contraseña desde el panel** pide la actual y un código del segundo factor. `adelcloud admin
  panel-contrasena` la cambia sin la anterior: es el camino para recuperar el acceso.
- **Restablecer el 2FA** solo desde la terminal (`panel-2fa-restablecer`).
- **Regenerar los códigos de respaldo** pide la contraseña.
- **Crear el usuario** solo desde la terminal, y solo uno (`panel-usuario-crear` se niega si ya existe).
- La contraseña se escribe en la terminal sin que se vea. Si la entrada no es una terminal (un script), se lee un
  renglón de la entrada estándar; así lo usa la prueba de punta a punta.

### D-126 — La forma de la consulta `POST /api/v1/links/auto/check`

Las comprobaciones 1 a 3 (formato, desafío, firma) fallan como cualquier petición: `400`, `401`. A partir de la 4,
la consulta responde **`200`** con `result`: `ready`, `already_linked` o `rejected`. En `rejected`, el campo `error`
trae **el mismo objeto de error** (`code`, `message`, `retryable`, `details`) que respondería la vinculación; en los
otros dos, `link` trae `account_name` y `branch_name` (y `ready` dice si reemplazaría a otra computadora). Si la
licencia pasó la comprobación 4, viene también el objeto `cloud` calculado con la licencia presentada. **Motivo:**
el punto de venta decide qué pantalla mostrar con un solo campo, y reutiliza los textos de los errores que ya
conoce. Las firmas inválidas no reciben ninguna información.

La consulta **no cuenta** como intento fallido (el punto de venta la llama cada vez que abre la pantalla) y tiene
su propio límite: 60 por hora por IP. `POST /api/v1/links/auto` comparte los límites de `POST /api/v1/links`.

### D-127 — Dos precisiones al orden de las comprobaciones de la conexión automática

1. **El mismo par ya vinculado a esa sucursal** pasa las comprobaciones 7 y 9: vincular conserva la vinculación
   (como §5.5) y la consulta dice `already_linked`, aunque la conexión automática se haya apagado después. La
   bandera impide **entradas** nuevas; ese par no está entrando.
2. **La revisión guardada** (`stale_revision`, comprobación 4) se compara cuando el `license_id` está registrado en
   una sucursal. Si no lo está, la licencia se verifica sin revisión guardada y la respuesta será
   `branch_not_ready` en la comprobación 6. **Motivo:** la revisión guardada vive en la cuenta de la sucursal; sin
   sucursal no hay cuenta donde buscarla, y el resultado es un rechazo de todos modos.

### D-128 — Las solicitudes de reemplazo

Tabla `core.link_replacements`, una fila por solicitud: sucursal, par, versión de AD-EL POS, cuándo la pidió por
primera y última vez, cuántas veces, y su estado: `pending`, `approved`, `rejected`, `used` o `expired`.

- Mientras hay una `pending` del mismo par en la sucursal, las llamadas siguientes solo actualizan su última vez,
  su contador y su versión. La alerta `link_replacement_requested` usa la llave de esa solicitud, así que es una
  por par y por sucursal mientras siga pendiente.
- **Aprobar** fija `approval_expires_at` a 7 días (`ADELCLOUD_REPLACEMENT_APPROVAL_DAYS`). Cuando ese par vuelve a
  vincular dentro del plazo, se hace el reemplazo y la solicitud queda `used`. Pasado el plazo queda `expired` y la
  llamada crea una solicitud nueva.
- **Rechazar** cierra esa solicitud. Si el mismo par vuelve a llamar, es una solicitud nueva. **Motivo:** quien
  pide es una instalación con una licencia firmada para ese `license_id`, no un desconocido; si el propietario no
  quiere más solicitudes, apaga la conexión automática de la sucursal.
- Aprobar o rechazar marca como atendida la alerta de esa solicitud.
- Si el par queda vinculado por otro camino (una clave), sus solicitudes abiertas en esa sucursal quedan `used`.

### D-129 — La bandera «Conexión automática»

`core.branches.auto_link`, encendida al crear la sucursal (y en las que ya existen al migrar). Desvincular desde el
panel o la terminal (`by_admin`, `by_owner`) la apaga; `by_installation` y `replaced` no la tocan. Vincular con una
clave tampoco la cambia: la decide el propietario con su interruptor. Cada cambio queda en la bitácora.

### D-130 — La API del panel: rutas, pasos del ingreso y bitácora de las consultas

- Todas las rutas del panel van bajo `/api/admin/` (más `GET /api/health` y `GET /robots.txt`); cualquier otra
  ruta bajo `/api/` responde 404 en JSON, y cualquier otra fuera de `/api/` recibe la página del frontend, que
  decide qué pantalla mostrar. La API pública responde 404 a todas ellas, y el panel a todas las de la API pública
  (lo comprueba `TestPanelAndAPICommandsKeepTheirRoutes`).
- `GET /api/admin/session` dice en qué paso está el navegador: `login` (sin sesión), `code` (falta el código),
  `enroll` (falta activar el segundo factor) o `ready` (adentro), con el token contra CSRF, la zona horaria del
  panel y la versión. El frontend no guarda nada: siempre pregunta.
- Además de las acciones, **las consultas también quedan en `panel.audit`** (`view.overview`, `view.branch`…),
  con la IP, porque el prompt pide que todo quede en la bitácora. La pantalla de la bitácora puede ocultarlas.
- Las acciones que tocan una cuenta pasan por el mismo código que la terminal (`internal/admin`), con el actor
  `panel:<correo>`; por eso quedan en `ops.audit` además de `panel.audit` (D-120).

### D-131 — El frontend: pocas dependencias, versiones exactas y nada en línea

- **Dependencias, con su versión exacta** (sin `^` ni `~`) y `package-lock.json` en el repositorio:
  `react` y `react-dom` 19.3.1, y `qrcode-generator` 2.0.4 (dibuja el QR del segundo factor en el navegador; el
  secreto nunca sale a otro servicio). Para compilar: `vite` 8.4.2, `@vitejs/plugin-react` 6.3.1, `typescript`
  7.0.2 y los tipos de React. `scripts/build-panel.sh` usa `npm ci`, que instala exactamente lo del candado.
- **Sin enrutador, sin biblioteca de componentes y sin marco de CSS.** El enrutador es propio (un archivo de unas
  100 líneas, con la History API), y los estilos, un solo `styles.css` con variables de color para el modo claro y
  el oscuro.
- **Nada en línea:** ni scripts, ni estilos, ni manejadores en el HTML, ni `style=` en los componentes. Así la CSP
  puede ser `script-src 'self'; style-src 'self'` sin `unsafe-inline`, y `TestCompiledPanel` lo revisa en `dist/`.
- **El frontend no guarda nada** en el navegador (ni `localStorage` ni cookies propias): la sesión vive en las
  cookies `HttpOnly` del servidor, y el token contra CSRF, en la memoria de la página. *(Cambia con D-135: desde
  la `1.1.0-rc.2` guarda una sola cosa, la elección del tema.)*
- **El logo es un marcador de texto** («AD» sobre un cuadro azul petróleo, más «AD-EL POS»), porque no hay un
  archivo del logo en el repositorio. Cambiarlo es reemplazar el componente `Logo` y `public/favicon.svg`.
  *(Sustituido por D-133, D-134 y D-136: desde la `1.1.0-rc.2` el panel usa el logo, los colores y el isotipo de
  AD-EL POS.)*

**Motivo:** cada dependencia es código que corre en la página que administra todo; con pocas y fijas, se revisan
y no cambian solas. Lo que hacen las que se evitaron (rutas, componentes, estilos) es poco en un panel de pocas
pantallas.

### D-132 — La instalación del panel: su servicio, su sitio y cómo volver atrás

- **Su propia unidad de systemd** (`adelcloud-test-panel.service`), copia de la de la API con el comando `panel`:
  las mismas protecciones, red solo local, y un tope de memoria menor (512 MB; `GOMEMLIMIT` de 300 MiB), que alcanza
  para los dos cálculos de argon2id a la vez (D-122).
- **Su propio sitio de Nginx** (`cloud-admin.sicrat.com`), que manda todo a `127.0.0.1:8711` con
  `Host $host` (el panel compara `Origin` con ese nombre) y `X-Forwarded-For $remote_addr` (el límite de intentos y
  la bitácora usan esa dirección). Solo agrega **HSTS de un año sin `includeSubDomains`**: los demás encabezados los
  pone el panel, y `sicrat.com` tiene otros subdominios que no son de este proyecto. Cuerpos de hasta 128 KiB (el
  panel acepta 64 KiB).
- **`config.env` no necesita variables nuevas:** las del panel tienen valores por omisión que sirven en el VPS.
- **Volver atrás no obliga a restaurar la base:** la `1.0.0` funciona sobre una base con la migración `0003`
  (se probó: API, simulador, corte de control, mantenimiento y alertas), porque la `0003` solo agrega tablas y una
  columna con valor por omisión. El paso 16.11 de la guía regresa el programa y apaga el panel; restaurar el
  respaldo queda para el caso de una base dañada.

**Motivo:** que el panel se instale, se detenga y se quite sin tocar la API, y que volver atrás no pierda datos de
los restaurantes.

## Decisiones tomadas durante el cambio de logos, colores y tema del panel (`1.1.0-rc.2`)

Prompt: `docs/ETAPAS/ETAPA_3_LOGOS_COLORES_Y_TEMA.md`. Solo cambia el frontend del panel (`web/admin/`) y la
versión del programa: ni la API, ni la base, ni el contrato, ni `deploy/`.

### D-133 — Los logos y los íconos se generan de `assets/marca/` con `sips`, sin tocar los originales

- **Los originales** (`assets/marca/logo-fondo-claro.png`, `logo-fondo-oscuro.png` e `isotipo.png`) no se
  modifican. Lo que usa el panel lo genera `scripts/brand-assets.sh`, que solo usa `sips` (viene en macOS): no se
  agregó ninguna dependencia. Si falta un original, el script se detiene.
- **Logos** (`web/admin/src/assets/`): los originales miden 2048 × 682 px y pesan 519 y 555 KB, con mucho margen
  transparente (el contenido ocupa x 116–1942, y 132–554 en el claro, y x 120–1939, y 136–552 en el oscuro). Se
  recortan los dos con el mismo recuadro (x 114–1945, y 130–557), para que el logo no se mueva al cambiar de tema,
  y se reducen a **384 px de ancho**: el doble de lo más ancho que se muestran (192 px, en la pantalla de entrada).
  Quedan en 33 KB cada uno. Vite les pone su huella en el nombre, así que el navegador los guarda un año.
- **Íconos** (`web/admin/public/`, con nombre fijo porque los citan `index.html` y `manifest.json`):
  `favicon-32.png`, `apple-touch-icon.png` (180 px), `icon-192.png` e `icon-512.png`. Se quitó `favicon.svg`.
- **`manifest.json`**: nombre «ADEL POS Cloud — Panel», nombre corto «ADEL Cloud» (el que cabe bajo el ícono del
  teléfono), `display: standalone`, `theme_color` (el acento) y `background_color` (el fondo del tema claro), y
  los dos íconos. Sin trabajador de servicio ni funcionamiento sin conexión. Se llama `.json` y no
  `.webmanifest` para que el panel lo sirva con un tipo que Go ya conoce (`application/json`) sin cambiar el
  servidor.
- **El isotipo mide 128 × 128 px**, así que los íconos de 180, 192 y 512 px salen ampliados (el de 512 se ve un
  poco suave). Con un isotipo de 512 px o más, basta correr el script otra vez. Sus esquinas transparentes tienen
  un radio de 18 px de 128 (14 %), menor que la máscara de iOS (cerca de 22 %): la transparencia queda fuera de
  la máscara y no hizo falta aplanarlo sobre un fondo.

**Motivo:** el prompt pide no modificar los originales, no agregar dependencias y no mandar a la página imágenes
de más de 200 KB. Con el script, cambiar la marca después es reemplazar un archivo y correr un comando.

### D-134 — Los colores del panel salen del logo, con contraste AA en los dos temas

**Los colores del logo**, medidos como el promedio de los pixeles opacos y azules de cada zona:

| Logo | Zona | Color |
| --- | --- | --- |
| `logo-fondo-claro` | Letras «ADEL» (el 31 % de lo que no es transparente) | `#131c21` |
| `logo-fondo-claro` | Recuadro de «POS» | `#0242c4` |
| `logo-fondo-claro` | Símbolo, de abajo hacia arriba (promedio `#0069e5`) | `#004ace` → `#008bfb` |
| `logo-fondo-oscuro` | Letras «ADEL» y «POS» | `#fdfdfd` |
| `logo-fondo-oscuro` | Recuadro de «POS» | `#0472fc` |
| `logo-fondo-oscuro` | Símbolo, de abajo hacia arriba (promedio `#0197fd`) | `#007ffd` → `#01b3fd` |

**Cómo se usan** (`web/admin/src/styles.css`):

| Variable | Claro | Oscuro | Para qué |
| --- | --- | --- | --- |
| `--accent` | `#0242c4`, el recuadro de «POS» | `#0369e9`, variante más oscura de `#0472fc` | Relleno de los botones principales y del interruptor |
| `--accent-text` | `#0242c4` | `#4094fd`, variante más clara de `#0472fc` | Enlaces, la opción activa del menú, «Cloud» |
| `--support` | `#008bfb`, la parte alta del símbolo | `#01b2fd`, la parte alta del símbolo | La franja de las tarjetas «Registros en cuarentena» y «Reemplazos» de Inicio, y (`--focus`) el anillo de enfoque |
| `--text` / `--surface` | Texto `#131c21`, el carbón de «ADEL» | Superficie `#131c21` | El resto de los neutros se movió al mismo tono azul grisáceo |

- **Las variantes del tema oscuro.** El azul del logo oscuro (`#0472fc`) da 4.36:1 con texto blanco y 3.96:1
  como texto sobre la superficie: no llega a 4.5:1. Los botones usan `#0369e9` (el mismo tono, 4 puntos de
  luminosidad menos: 5.0:1 con blanco y 3.45:1 contra la superficie) y el texto en azul, `#4094fd` (12 puntos
  más: 5.6:1 sobre la superficie). En el tema claro, el azul del logo sirve tal cual: 8.1:1 con blanco.
- **Los estados no cambian de significado.** El acento es azul (tono 213°) y ningún estado es azul: verde «Al
  día», ámbar «Sin contacto» y rojo «Con problema» quedan igual; el gris de «Esperando conexión» y el gris oscuro
  de «Suspendida» solo pasaron al gris nuevo (por ejemplo, de `#4f5e63` a `#505e68`). El azul no se usa para
  ningún estado.
- **Todos los colores en un solo lugar:** los dos primeros bloques de `styles.css` (`:root` para el claro y
  `:root[data-theme="dark"]` para el oscuro). El resto del archivo solo usa variables: se quitaron las dos
  consultas `prefers-color-scheme` y los colores sueltos (el botón de peligro, las sombras, el fondo de las
  ventanas, el código QR). Fuera de `styles.css` solo quedan los dos colores de `manifest.json`.
- **La prueba `TestColorContrast`** (`web/admin/contrast_test.go`) lee `styles.css` y revisa en los dos temas 31
  combinaciones de texto y fondo (4.5:1) y de botones, bordes y anillo de enfoque (3:1), y que el tema oscuro
  defina cada color del claro. Así un color se puede cambiar a mano sin romper la lectura.

**Motivo:** el prompt pide los colores del logo, contraste AA siempre, variantes del mismo tono donde el color
del logo no alcanza, y estados que no se confundan con el acento.

### D-135 — El tema: Automático, Claro u Oscuro, guardado en el navegador (cambia D-131)

- **El tema en uso** es el atributo `data-theme` de `<html>` («light» o «dark»), y `styles.css` tiene un bloque de
  colores para cada uno.
- **Antes de pintar:** `web/admin/public/theme.js`, un script normal (no módulo) en `<head>`, antes de la hoja de
  estilos, lee la elección guardada y pone `data-theme` y `color-scheme`. Es un archivo aparte porque la CSP del
  panel no deja correr scripts en línea (`script-src 'self'`). Así la primera vez que se pinta la página ya tiene
  el tema correcto. `TestThemeAndIcons` revisa ese orden en lo compilado.
- **Después:** `web/admin/src/theme.ts` aplica la elección otra vez (por si `theme.js` no corrió), la guarda al
  escoger otra, y en Automático sigue al sistema mientras el panel está abierto. También pone el color de la barra
  del navegador del teléfono (`theme-color`), leído de `--surface`, y se entera si se cambió en otra pestaña.
- **Lo que se guarda:** la llave `adelcloud.panel.tema` de `localStorage`, con `auto`, `light` o `dark`. Si
  `localStorage` falla, el panel usa Automático sin error, y escoger un tema lo cambia igual (solo que no se
  recuerda al recargar). **Esto cambia D-131**, que decía que el frontend no guarda nada en el navegador: ahora
  guarda esta elección, que no es un dato del negocio ni un secreto. La sesión sigue solo en las cookies
  `HttpOnly` y el token contra CSRF, en la memoria de la página.
- **Dónde se escoge:** un botón con ícono en la barra superior (teléfono) y al pie del menú lateral (computadora,
  donde además dice «Tema: …»), que abre las tres opciones; y Más → Apariencia. Las opciones son botones con
  `aria-pressed`; la lista se cierra al escoger, con Escape, al tocar fuera o al salir con Tab. Las pantallas de
  entrada siguen el tema guardado, sin selector.

**Motivo:** el prompt pide las tres opciones, Automático como inicial, guardar en `localStorage`, aplicar antes de
pintar sin `unsafe-inline` y seguir al sistema con el panel abierto.

### D-136 — El logo con «Cloud» en texto, del tema en uso

- **El componente `Logo`** (`web/admin/src/components/Layout.tsx`) lleva las dos imágenes, y `styles.css` muestra
  solo la del tema en uso. Cambiar de tema es inmediato, sin esperar a que cargue la otra imagen; el costo son 33
  KB de más la primera vez (después, el navegador las tiene guardadas).
- **«Cloud» es texto**, a la derecha del logo: del color `--accent-text`, en negritas y cursiva (las letras del
  logo son cursivas), de 0.57 veces el alto del logo, para que sus mayúsculas midan lo que las letras «ADEL» (el
  42 % del alto), y centrado con ellas.
- **Tamaños:** 28 px de alto en la barra del teléfono, 30 px en el menú lateral y 44 px en la pantalla de entrada,
  centrado. El texto alternativo es «AD-EL POS» y, con «Cloud», un lector de pantalla dice «AD-EL POS Cloud».
- Se quitaron el marcador «AD» y el renglón «Cloud · Panel».

**Motivo:** el prompt pide «Cloud» como texto, alineado y del color del acento, y el logo de fondo claro u oscuro
según el tema en uso.

### D-137 — La versión del programa y la del contrato pueden ser distintas

- Desde aquí son números aparte: el programa pasa a **`1.1.0-rc.2`** y el contrato sigue en **`1.1.0-rc.1`**.
- `adelcloud version` dice la **del programa** (`internal/cli/cli.go`, `Version`); `web/admin/package.json` la
  sigue. La del contrato está en `contracts/v1` (`ContractVersion`, `schemas/record-types.json`, `openapi.yaml` y
  los vectores) y solo cambia cuando cambia el contrato. Más → Versión, en el panel, muestra las dos.
- La etiqueta del repositorio sigue a la versión del programa (`v1.1.0-rc.2`). Que el contrato no cambió se ve con
  `git diff v1.1.0-rc.1 v1.1.0-rc.2 -- contracts/`, que sale vacío.

**Motivo:** un cambio que solo toca el panel no debe obligar a AD-EL POS a revisar un contrato que no cambió.

## Cierre de la etapa 3: decisiones del propietario

Las tomó el propietario el 12 de diciembre de 2026, después de que AD-EL POS revisó la candidata `1.1.0-rc.1`
contra su código (`docs/referencia/RESPUESTA_CONTRATO_NUBE_1_1_RC1.md`, «la respuesta» en lo que sigue). La revisión
vale igual para la `1.1.0-rc.2`, que no cambió el contrato ni la guía. Ninguna corrección cambia los mensajes
firmados ni los vectores. Este cierre deja el programa y el contrato en **`1.1.0`**, sin otra candidata.

### D-138 — Correcciones 1, 3, 4, 5 y 6: como las propone AD-EL POS

Se aplican **tal como las propone la respuesta**, con sus textos:

- **1.** La consulta con `replacement_pending_approval` trae el destino (`link`, con `replaces_installation: true`),
  un campo nuevo y opcional `replacement` con la última solicitud de ese par en esa sucursal, y un texto que no habla
  en pasado (dos textos: sin solicitud pendiente y con una pendiente). En la guía, los tres botones que llaman a
  `POST /api/v1/links/auto` («Aceptar y conectar», «Recuperar la conexión» y «Pedir el cambio») llevan el aviso con
  *Cuenta — Sucursal*.
- **3.** Guía 1 bis.3, `cloud_inactive`: la consulta ya presenta la licencia vigente; la acción es buscar
  actualización de la licencia, no «entregarla».
- **4.** Con `installation_linked_elsewhere` y con `license_invalid` no se ofrece la clave de conexión: con el
  primero, el punto de venta recupera la vinculación con `GET /api/v1/status` y ofrece «Desconectar»; con el segundo,
  buscar actualización de la licencia.
- **5.** Guía 1 bis.1 y 16.4: no se consulta al arrancar; las «demás computadoras» son cualquier otra instalación que
  salga por la misma dirección; el aviso de la pantalla principal solo a quien puede conectar.
- **6.** Errata de `reference/messages.go`: «secciones 5, 5 bis y 6».

**Motivo:** la corrección 1 cierra un hueco real que AD-EL POS comprobó contra la nube local: «Pedir el cambio»
podía vincular sin que la persona viera *Cuenta — Sucursal*, si la otra computadora se desconectaba entre la consulta
y el botón. Las demás corrigen textos que llevaban al punto de venta a pasos imposibles o inútiles.

### D-139 — Corrección 2: la sucursal suspendida responde `403 account_suspended`

Se aplica la **segunda opción** de la respuesta. La comprobación 6 de la conexión automática (contrato 5 bis.5) se
separa en dos:

- **no existe** una sucursal con ese `license_id` → `404 branch_not_ready`, con su texto de hoy;
- **existe**, pero ella o su cuenta están suspendidas → **`403 account_suspended`**, el código que ya existe, con su
  texto de hoy.

Va igual en la consulta (`rejected` con ese error) y en la vinculación. `branch_not_ready` pasa a decir en el
contrato solo «no existe».

**Motivo:** con un solo código, la pantalla diría «tu cuenta aún se está preparando» a una cuenta suspendida y
ofrecería «Volver a revisar», que nunca cambiaría nada. Quien llega a esa comprobación ya probó que tiene una
licencia firmada de ese `license_id` para su par (comprobaciones 4 y 5), así que decirle que la cuenta está
suspendida no expone nada a un desconocido. Con clave, la nube sigue escondiendo la suspensión con
`link_code_invalid` (`internal/linking/linking.go`): quien presenta una clave no ha probado nada.

### D-140 — El texto de `account_suspended` no cambia

El texto de `account_suspended` sigue siendo **el de hoy** en la tabla 7.2 del contrato, en `reference/errors.go`,
en `openapi.yaml` y en el servicio. La conexión automática lo usa tal cual.

**Motivo:** el código ya existe desde la `1.0.0` y AD-EL POS ya lo muestra; cambiar su texto sería un cambio que
AD-EL POS no revisó.

### D-141 — El panel guarda y muestra la revisión, el `activation_id` y la IP de cada solicitud de reemplazo

Se adopta la sugerencia de la respuesta (5.1): cada solicitud de reemplazo guarda la **revisión** y el
**`activation_id`** de la licencia presentada y la **dirección IP** de la petición (la misma que usa el límite de
intentos). Migración nueva para las columnas; las solicitudes que ya existían quedan con esos datos vacíos y el panel
muestra «sin dato». Se ven en el detalle de la sucursal, junto a lo que ya mostraba. La IP también va en la bitácora
y en el detalle de la alerta `link_replacement_requested`.

**Motivo:** una revisión mayor que la de la computadora vinculada delata una transferencia de la licencia, y la IP
ayuda al propietario a reconocer de dónde viene la solicitud antes de aprobarla. No es parte del contrato: AD-EL POS
no manda nada nuevo.

## Decisiones tomadas durante el cierre de la etapa 3

### D-142 — Cómo responde la consulta con `replacement_pending_approval` (corrección 1)

- **`link`** trae la cuenta y la sucursal con `replaces_installation: true`, solo con ese código. Con los demás
  `rejected`, `null`.
- **`replacement`** solo viaja con ese código: con cualquier otro resultado o código, **no viaja**. Con ese código
  la nube `1.1.0` siempre lo manda: el objeto o `null`. En el esquema es opcional (como lo propuso AD-EL POS) y
  está prohibido en los demás casos.
- **«La última solicitud de este par en esa sucursal»:** primero la abierta (pendiente o aprobada), que siempre es
  la más reciente; si no hay, la de `requested_at` mayor. Los estados internos (`core.link_replacements`) se
  traducen así:
  - `pending` → `pending`, con `decided_at: null`;
  - `rejected` → `rejected`, con la hora del rechazo;
  - `expired`, y también `approved` con la aprobación vencida (la consulta no escribe, así que la base todavía no
    la cerró) → `expired`, con la hora de la **aprobación**;
  - `used` (ya sirvió para vincular) → `null`, como si nunca la hubiera pedido: la solicitud ya no dice nada de la
    situación actual.
- **`requested_at`** es la primera llamada de esa solicitud (las siguientes solo suben su contador).
- **El texto:** con `pending`, «Ya pediste conectar esta computadora en lugar de la otra…»; con `null`,
  `rejected` o `expired`, «Esta sucursal ya está conectada desde otra computadora. Puedes pedirle al
  administrador…». Están en la referencia (`ReplacementCheckMessage`, `ReplacementCheckPendingMessage` y
  `ReplacementCheckText`). La vinculación conserva el texto de la tabla 7.2. En el servicio, `apierr.Error` lleva un
  `Message` opcional que solo usa la consulta con este código.

**Motivo:** son los detalles que la corrección 1 no fija y que el servicio necesita para responder siempre lo
mismo. Llevar `used` a `null` y `approved` vencida a `expired` evita que la pantalla diga algo falso: una
solicitud usada ya no está en curso, y una aprobación vencida ya no sirve para vincular. Estas precisiones van en
el contrato (5 bis.6) y en el mensaje para AD-EL POS.

### D-143 — Con `account_suspended` en la conexión automática no se ofrece la clave

En el contrato 5 bis.5, la viñeta de la corrección 4 («ofrece la clave de conexión, salvo con dos códigos») queda
con **tres** excepciones: `installation_linked_elsewhere`, `license_invalid` y `account_suspended`. Con este
último, el punto de venta muestra el `message` y nada que vincule, ni la clave.

**Motivo:** es lo que decidió el propietario para la guía 1 bis.3 (prompt del cierre, sección 3: «el `message` y
nada que vincule»). Si el contrato dijera «con cualquier otro error, la clave», contradiría a la guía. Además, con
la cuenta o la sucursal suspendidas la clave tampoco vincula: la nube responde `link_code_invalid`
(`internal/linking/linking.go`). AD-EL POS no revisó esta tercera excepción: va señalada en `AVANCE.md` y en el
mensaje para AD-EL POS.

### D-144 — Los datos nuevos de la solicitud son los de su última petición

- En `core.link_replacements` (migración `0004`), `license_revision`, `activation_id` e `ip` son los de la
  **última** petición del par, igual que `app_version`: cada llamada mientras la solicitud sigue pendiente los
  actualiza. Las solicitudes anteriores a la migración quedan en `NULL` («sin dato» en el panel).
- La bitácora (`ops.audit`, acción `link_replacement.request`) y el detalle de la alerta
  `link_replacement_requested` llevan la IP, la revisión y el `activation_id` de la petición que **creó** la
  solicitud: las dos se escriben una vez (la alerta solo suma ocurrencias).
- El panel muestra los tres en el detalle de la sucursal, en cada solicitud pendiente y en la aprobada. Junto a la
  revisión pone la de la computadora vinculada («revisión 3 (la vinculada tiene la 2)»), para que se note una
  transferencia.
- La bitácora del panel (`panel.audit`) no cambia: registra lo que hace el propietario, y la solicitud la hace la
  instalación.

**Motivo:** al aprobar, lo que importa es la computadora que está pidiendo ahora, como ya pasaba con la versión.
La bitácora y la alerta son el registro de cuándo y desde dónde se pidió por primera vez.

### D-145 — La `1.1.0`: el programa y el contrato vuelven a la misma versión

- El programa (`internal/cli/cli.go`, `web/admin/package.json`) y el contrato (`reference/doc.go`,
  `record-types.json`, `openapi.yaml`, los vectores) quedan los dos en **`1.1.0`**. D-137 sigue valiendo: pueden
  volver a separarse en un cambio que no toque el contrato.
- La etiqueta es `v1.1.0` y sirve para las dos cosas. El cambio del contrato desde la candidata se ve con
  `git diff v1.1.0-rc.1 v1.1.0 -- contracts/v1/`; desde la `1.1.0-rc.2` es el mismo, porque la `rc.2` no cambió
  el contrato.
- **Para volver atrás en el VPS basta con regresar el programa** (paso 17.3 de `DEPLOY_TEST_UBUNTU_24_04.md`): la
  `0004` solo agrega columnas que aceptan vacío. Se comprobó en la Mac corriendo todas las pruebas de integración
  del commit de la `1.1.0-rc.2` sobre una base con la `0004`: pasan todas. Solo falla la prueba de migraciones que
  espera la lista exacta de la `rc.2`, que no tiene que ver con el programa en marcha.

**Motivo:** el prompt pide dejar «el programa y el contrato» en `1.1.0`, sin otra candidata. Con una sola versión
para los dos, la etiqueta no necesita explicación.

## Contrato `1.1.1` — El identificador de la sucursal en la conexión automática

Prompt: `docs/ETAPAS/CONTRATO_V1_1_1_BRANCH_ID.md`. Solo agrega: los mensajes firmados y `auto_link_proofs` no
cambian.

### D-146 — `branch_id` solo en la conexión automática, con su propio objeto `link`

- En la consulta, `link` (`AutoLinkTarget`) trae `branch_id` siempre que viene: `ready`, `already_linked` y
  `rejected` por `replacement_pending_approval`.
- La respuesta `200` de `POST /api/v1/links/auto` deja de compartir esquema con la de `POST /api/v1/links`: es
  `AutoLinkResponse`, igual a `LinkResponse` salvo que su `link` (`AutoLink`) trae además `branch_id`. Lo mismo en
  el servicio (`wire.AutoLinkResponse`) y en la referencia (`cloudcontract.AutoLinkResponse`, cuyo `link` incluye
  a `LinkInfo` y le suma `BranchID`).
- `POST /api/v1/links` y `GET /api/v1/status` **no** cambian: el prompt solo pide la conexión automática. Si
  AD-EL POS lo quiere también ahí, sería otra `1.1.x` que solo agrega.

**Motivo:** las pruebas de esquemas exigen que cada objeto declare como obligatorias todas sus propiedades (el
servicio siempre las manda). Un `branch_id` opcional en `Link` rompería esa regla y dejaría sin comprobar que
la vinculación automática lo manda.

### D-147 — `expected_branch_id`: formato, `null` y dónde se lee

- Formato: el `uuid` del contrato (minúsculas, con guiones), igual que `challenge_id`. Cualquier otra cosa, un
  texto vacío incluido, es `400 invalid_request` con `details.field: "expected_branch_id"`.
- **`null` es lo mismo que no mandarlo**, como `history` en el flujo `live` (contrato 8.1) y las columnas que
  admiten nulo (2.4). Así no se castiga a un punto de venta que escribe sus campos opcionales vacíos como `null`.
- Solo lo lee `POST /api/v1/links/auto`. La consulta y `POST /api/v1/links` lo ignoran, como cualquier campo que no
  esperan (sección 17.1; igual que la consulta con `link_code`): con cualquier valor, también uno mal formado.
- En los esquemas, la consulta tiene su propio cuerpo (`AutoLinkCheckRequest`, el de la `1.1.0`) y
  `AutoLinkRequest` queda como el de la vinculación, con `expected_branch_id` opcional.

### D-148 — La comprobación nueva es la «6 bis»

- En la tabla de 5 bis.5 la comprobación va entre la 6 y la 7 con el número **6 bis**: las demás conservan su
  número, que citan la guía, el código y la respuesta de AD-EL POS.
- Solo la hace la vinculación, y solo si llega `expected_branch_id`. La consulta nunca responde `branch_mismatch`.
- Compara contra la sucursal que tiene registrado el `license_id` de la licencia, ya bloqueada en la transacción
  de la cuenta: la misma que usa todo lo que sigue. Va también antes de saber si el par ya estaba vinculado, así
  que un `already_linked` con otro `branch_id` también da `branch_mismatch`.
- El rechazo revierte la transacción de la cuenta: no guarda la licencia, ni solicitud, ni alerta, ni bitácora.
  Lo único que queda es el desafío consumido (comprobación 2, en su propia transacción) y la penalización por IP
  que ya hace la ruta con cualquier rechazo.

### D-149 — El cliente de referencia y el simulador

- `Client.AutoLink` recibe un cuarto parámetro, `expectedBranchID` (vacío: no lo manda), y devuelve
  `*AutoLinkResponse`. Es un cambio de la firma en Go, no del contrato: los campos de `LinkInfo` se siguen leyendo
  igual (`response.Link.BranchName`). Va anotado en `CAMBIOS.md`.
- El simulador guarda el `branch_id` de la consulta y lo manda en la vinculación. Con `branch_mismatch` explica que
  la sucursal cambió y que hay que volver a ejecutar `vincular-auto` para revisar el destino nuevo.

### D-150 — La `1.1.1`: programa y contrato juntos, sin migración

- El programa y el contrato quedan en **`1.1.1`**, con la etiqueta `v1.1.1` para los dos (como D-145).
- No hay migración: el `branch_id` ya existe y la comprobación no escribe. Actualizar en el VPS (paso 18) es solo
  cambiar el programa y reiniciar la API y el panel; volver atrás es regresar el programa.
