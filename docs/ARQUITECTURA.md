# Arquitectura de ADEL POS Cloud

Cómo está hecho el servicio: qué piezas tiene, cómo se acomoda el código y qué recorre una petición desde que
llega hasta que queda guardada. Es el mapa para quien va a leer o a cambiar el código.

Lo que este documento **no** repite:

- las reglas exactas de cada petición:
  [`contracts/v1/CONTRATO_NUBE_ADEL_POS.md`](../contracts/v1/CONTRATO_NUBE_ADEL_POS.md);
- el porqué de cada decisión: [`docs/DECISIONS.md`](DECISIONS.md) (se citan como D-000);
- las amenazas y sus medidas: [`docs/SECURITY.md`](SECURITY.md);
- la instalación en el VPS: [`docs/DEPLOY_TEST_UBUNTU_24_04.md`](DEPLOY_TEST_UBUNTU_24_04.md).

---

## 1. El conjunto

La nube **recibe**: cada punto de venta le manda sus datos, firmados, y la nube los verifica y los guarda
separados por cuenta. El propietario de AD-EL POS la administra con la terminal del VPS o con el **panel de
administración** (sección 2.1). Todavía no hay portal ni reportes.

```
 Restaurante                                  VPS (Ubuntu 24.04)
┌──────────────────┐                ┌──────────────────────────────────────────────────┐
│ AD-EL POS        │     HTTPS      │  Nginx ──► adelcloud api ──► PostgreSQL 18       │
│ (firma con su    │ ─────────────► │  (443)     127.0.0.1:8710     localhost:5432     │
│  llave Ed25519)  │ cloud.sicrat…  │    │                              ▲              │
└──────────────────┘                │    └─────► adelcloud panel ───────┘              │
 Navegador del propietario  HTTPS   │            127.0.0.1:8711                        │
 (contraseña y 2FA) ──────────────► │  (cloud-admin.sicrat.com)                        │
                                    │  adelcloud maintenance   (cada día, con systemd) │
 Servidor de licencias              │  adelcloud admin …       (personal de AD-EL POS) │
 (firma las licencias) ─ ─ ─ ─ ─ ─► │  respaldo                (cada día, con systemd) │
                                    │  solo sus llaves públicas, en un archivo         │
                                    └──────────────────────────────────────────────────┘
```

- **Nginx** recibe HTTPS y pasa la petición tal cual: ni la ruta ni el cuerpo se tocan, porque van firmados.
- **La API** es un solo proceso de Go que escucha únicamente en la propia máquina (D-058).
- **El panel** es otro proceso del mismo programa, con su propia dirección local y su propio sitio de Nginx:
  ninguna ruta de uno existe en el otro (D-116).
- **PostgreSQL** guarda todo. No hay colas, cachés ni otros servicios.
- **El servidor de licencias no se consulta nunca.** La nube verifica cada licencia con sus llaves públicas y
  decide sola (D-007).

## 2. Un solo programa

Todo es el programa `adelcloud` ([`cmd/adelcloud`](../cmd/adelcloud)), con comandos:

| Comando | Qué hace | Usuario de la base |
| --- | --- | --- |
| `adelcloud api` | El servidor de la API | El de la aplicación: sin `DELETE`, y solo ve la cuenta fijada |
| `adelcloud panel` | El panel de administración (sección 2.1) | El de la aplicación, como la API (D-118) |
| `adelcloud migrate` | Aplica las migraciones y da los permisos al usuario de la aplicación | El dueño |
| `adelcloud maintenance` | La limpieza diaria: desafíos vencidos, lotes originales viejos, claves vencidas, y las sesiones y dispositivos viejos del panel | El dueño |
| `adelcloud admin …` | Cuentas, sucursales, claves de conexión, desvincular, la conexión automática de cada sucursal y sus solicitudes de reemplazo, alertas, cuarentena, los registros de una sucursal con el estado de sus lotes del historial anterior, y el usuario del panel (`panel-usuario-crear`, `panel-contrasena`, `panel-2fa-restablecer`) | El dueño |
| `adelcloud version` | La versión | — |

La configuración llega por variables de entorno `ADELCLOUD_…` o por archivos (`--config`, que se puede repetir).
Están documentadas en [`deploy/config/test.env.example`](../deploy/config/test.env.example). El servicio se niega
a arrancar con una configuración insegura (D-058, D-060, D-069).

**Motivo de un solo programa:** se instala copiando un archivo, y la API, el panel, las migraciones y la
administración nunca quedan en versiones distintas.

### 2.1 El panel de administración

`adelcloud panel` ([`internal/panel`](../internal/panel)) sirve dos cosas en `127.0.0.1:8711`:

- **Las pantallas:** una aplicación de React con TypeScript ([`web/admin/`](../web/admin)), compilada con Vite
  sin minimizar. Lo compilado (`web/admin/dist/`) entra al repositorio y va **dentro del programa** con
  `go:embed`: el VPS no necesita Node (D-117). Se regenera con `scripts/build-panel.sh`. Usa el logo y los colores
  de AD-EL POS (`scripts/brand-assets.sh` genera sus logos e íconos desde `assets/marca/`, D-133 y D-134) y tiene
  tema claro u oscuro, que se escoge en el panel y se aplica antes de pintar (D-135).
- **Su API JSON**, bajo `/api/admin/` (D-130): el ingreso por pasos (contraseña, segundo factor, activarlo), y las
  consultas y acciones de cuentas, sucursales, alertas, seguridad y bitácora.

Por dentro:

- **El acceso** ([`internal/panelauth`](../internal/panelauth) y `internal/panel/auth.go`): argon2id, TOTP,
  códigos de respaldo, sesiones, dispositivos recordados, CSRF y el límite de intentos (D-122 a D-124). Las tablas
  van en el esquema `panel`, sin RLS: son del administrador, no de un cliente (D-119).
- **Las acciones** pasan por el mismo código que la terminal (`internal/admin`), con el autor `panel:<correo>`
  (D-125, D-130).
- **La seguridad por renglón no se salta:** el panel usa el usuario de la aplicación y abre una transacción por
  cuenta, como la API. Para saber de qué cuenta es algo antes de abrirla usa funciones que solo devuelven
  identificadores (D-118).
- **Todo queda en `panel.audit`,** con la IP y el navegador, y lo que cambia una cuenta, además en `ops.audit`
  (D-120).

## 3. El repositorio

```
adelpos-cloud/
  cmd/adelcloud/            el programa: solo llama a internal/cli
  internal/                 el servicio (sección 4)
  migrations/               SQL numerado, incluido dentro del programa
  contracts/v1/             el contrato con AD-EL POS; se copia tal cual a ese proyecto (sección 7)
    CONTRATO_NUBE_ADEL_POS.md   el documento
    CAMBIOS.md                  lo que cambió de una candidata a la siguiente
    openapi.yaml                las rutas, para herramientas
    schemas/                    JSON Schema del sobre, de los errores, de las respuestas y de cada tipo de registro
    reference/                  implementación de referencia en Go (módulo propio, solo biblioteca estándar)
    fixtures/vectors.json       vectores de prueba
    generate-fixtures/          el programa que genera los vectores
  third_party/              copia sin cambios del contrato de licencias v1.1.1
  web/admin/                las pantallas del panel (React, TypeScript y Vite); dist/ es lo compilado (D-117)
  assets/marca/             los originales del logo y del isotipo de AD-EL POS; no se modifican (D-133)
  tools/
    contract-schemas/       genera los esquemas y el registro de tipos a partir del anexo A del modelo de datos
    pos-simulator/          un punto de venta de mentira, para probar una nube de punta a punta
    panel-client/           entra al panel desde la terminal (calcula el código), para la prueba de punta a punta
  scripts/                  la base local de pruebas, la prueba de punta a punta, la validación del contrato y
                            los logos e íconos del panel
  deploy/                   lo que se instala en el VPS: systemd, Nginx, PostgreSQL, guiones y ejemplos
  docs/                     estos documentos, los requisitos, el modelo de datos de AD-EL POS, sus respuestas
                            al contrato y el prompt de cada etapa
```

Hay tres módulos de Go (D-022): el principal; `contracts/v1/reference`, que no depende de nada del repositorio
porque se copia a AD-EL POS; y `contracts/v1/generate-fixtures`. La única dependencia externa es `pgx`, el
controlador de PostgreSQL.

Diferencias con la estructura que propone el prompt de la etapa: el paquete `status` se llama
[`state`](../internal/state), porque arma el estado que usan todas las respuestas y no solo la ruta de estado;
hay paquetes que el prompt no lista (`cli`, `apierr`, `wire`, `ids`, `devlicense`, `maintenance`, `testdb`,
`integration`); y `deploy/` tiene además `postgresql/`.

## 4. Los paquetes de `internal/`

Cada paquete empieza con un comentario que dice qué hace. Agrupados por su papel:

| Papel | Paquete | Qué hace |
| --- | --- | --- |
| **Entrada** | `cli` | La línea de comandos completa. Está aparte de `cmd/` para poder probarla |
| | `panel` | El panel de administración: su API JSON, el acceso, la bitácora, y las pantallas compiladas que le da `web/admin` |
| | `panelauth` | Contraseñas (argon2id), TOTP y códigos de respaldo |
| | `config` | Lee la configuración y aplica las comprobaciones de arranque |
| | `httpapi` | Las rutas, los límites de tamaño y de peticiones, la dirección real del cliente y el recorrido de una petición firmada |
| | `cloudsig` | Lee y verifica los encabezados de firma |
| **Reglas** | `challenges` | Los desafíos de un solo uso |
| | `linking` | Vincular, desvincular y guardar las licencias que entregan las instalaciones |
| | `licensing` | El verificador del contrato de licencias, copiado sin tocar (D-023), y `cloud.go`, que lo envuelve |
| | `state` | Los objetos que se repiten en las respuestas (`link`, `cloud`, `data`, `clock`); carga y bloquea la vinculación |
| | `ingest` | Un lote: época, secuencia, registros, cortes de control, alertas, y el estado de los lotes del historial anterior (`legacy.go`) |
| | `records` | Guarda los registros por versión y manda a cuarentena los inválidos |
| | `checkpoints` | Compara los cortes de control con lo guardado |
| | `alerts`, `audit` | Las alertas y la bitácora |
| | `admin` | Las acciones de administración, que usan la terminal y el panel |
| | `maintenance` | La limpieza diaria |
| **Base** | `db` | Las conexiones, las migraciones y la transacción «de una cuenta» |
| **Apoyo** | `apierr`, `wire` | Los rechazos del contrato y las formas JSON de las respuestas |
| | `clock`, `ids`, `decimal` | La hora (que las pruebas pueden fijar), los identificadores y la comparación exacta de importes |
| | `devlicense` | Licencias de desarrollo, que solo acepta una nube local (D-069) |
| **Pruebas** | `testdb`, `integration` | La base de pruebas y las pruebas de integración |

Dos reglas que ordenan el código:

- **Las reglas del contrato viven en un solo lugar:** `contracts/v1/reference`. El servicio arma los mensajes
  firmados, normaliza las claves, valida los sobres y los registros con ese mismo código. No hay una segunda
  implementación que pueda diferir (D-022, D-024).
- **Un rechazo del contrato no es un error.** Las funciones devuelven tres cosas: el resultado, un rechazo
  (`*apierr.Error`, que viaja al punto de venta con su código) o un error inesperado (que se convierte en
  `internal_error` o `unavailable`).

## 5. El recorrido de una petición firmada

Es el mismo para el estado, la licencia, los lotes y la desvinculación
([`internal/httpapi/signed.go`](../internal/httpapi/signed.go)). El orden es el del contrato (sección 6.3):

1. **Encabezados** con formato válido, y la codificación y el tipo que la ruta admite.
2. **El desafío** se consume: una sola sentencia que lo marca como usado si existe, no venció y es de ese par.
3. **La firma.** Se lee el cuerpo con su tope de tamaño y se verifica sobre los bytes tal como viajaron.
   Después se cuenta el límite de peticiones de esa instalación.
4. **La vinculación** del par, con una búsqueda que devuelve solo identificadores.
5. Se abre **la transacción de la cuenta**: fija la cuenta para la seguridad por renglón y **bloquea la
   vinculación**. Se revisa que la cuenta y la sucursal estén activas.
6. Se anotan **la última comunicación y la hora** del punto de venta.
7. Si viene con gzip, **se descomprime con tope**.
8. **La lógica de la ruta.**

Tres consecuencias de este diseño:

- **Todo lo de una petición ocurre en una transacción.** Si algo falla, no queda nada a medias y el punto de
  venta puede reintentar el mismo lote.
- **Las peticiones de una instalación se atienden de una en una,** por el candado de su vinculación. Dos lotes
  simultáneos con la misma secuencia no pueden duplicar nada.
- **Un rechazo del contrato sí confirma la transacción.** Así se conservan la última comunicación y la alerta
  que el rechazo haya dejado (por ejemplo, la de una secuencia en conflicto).

Vincular (`POST /links`) y pedir un desafío no llevan encabezados de firma: su recorrido está en
[`internal/httpapi/public.go`](../internal/httpapi/public.go) y en `internal/linking`. La **conexión automática**
(`POST /links/auto/check` y `POST /links/auto`, contrato sección 5 bis) tampoco los lleva: está en
[`internal/linking/auto.go`](../internal/linking/auto.go). Hace las nueve comprobaciones del contrato en orden
(D-127); la consulta no escribe nada; la vinculación hace lo mismo que la vinculación con clave, o guarda una
solicitud de reemplazo que el propietario aprueba en el panel (D-128).

### 5.1 Un lote

Dentro del paso 8, [`ingest.Handle`](../internal/ingest/ingest.go) hace esto:

1. **La función `cloud`.** Si no está activa, `403 cloud_inactive`: no se recibe nada.
2. **El sobre.** Si es inválido, se rechaza el lote completo (`invalid_batch`).
3. **La época.** Una anterior a la vigente se rechaza (`epoch_superseded`).
4. **La secuencia.** Primero se busca el `batch_id`; después se aplican las reglas (repetición, hueco, conflicto).
5. **El lote se acepta.** Si su época es nueva, pasa a ser la vigente y se crea la alerta `data_restored`. La
   nube no distingue una restauración de una época que el punto de venta empezó a propósito: la alerta es la
   misma.
6. **Los registros,** uno por uno: el válido se guarda; el inválido va a cuarentena y **no detiene el lote**.
   Se guardan por tramos, con una sola sentencia por tramo. Una columna que el contrato excluye de su tipo se
   descarta antes de guardar, con una alerta por lote (D-108, D-111).
7. **Los cortes de control.** Cada `ledger_checkpoint` cierra un tramo y se compara con lo guardado exactamente
   hasta su lugar en el lote (D-034).
8. **La cuarentena:** entran los rechazados y se cierran solas las de los registros que ya llegaron bien (D-065).
9. **El historial anterior.** Si el lote trajo algún renglón de `legacy_import_batches`, se pone al día el estado
   de esos lotes con lo que quedó guardado (sección 6.3).
10. **Si la carga inicial terminó** (`complete: true`): lo que la nube tenía y no llegó en esta época queda
    marcado como «ya no está en el punto de venta» (D-066). El historial anterior no se marca fila por fila: se
    lleva por lote. Los lotes que llegaron en esta época quedan completos, y los que no llegaron quedan
    reemplazados (D-067, D-099).
11. **La secuencia avanza** y se guarda el renglón del lote, con su cuerpo original comprimido (D-033), salvo que
    traiga una columna prohibida (D-086) o una excluida (D-112).

El mismo registro puede llegar por los dos flujos, porque el punto de venta lee la carga inicial por partes
mientras el restaurante sigue operando. El paso 6 lo resuelve con las reglas de versión, llegue primero el que
llegue, y sin alerta en la carga inicial de un tipo que cambia (D-097). Los cortes del paso 7 ya cuadran con
esa forma de enviar, y por eso su comparación no cambió (D-100).

## 6. La base de datos

Cuatro migraciones: [`0001_esquema_inicial.sql`](../migrations/0001_esquema_inicial.sql), con los cuatro
esquemas; [`0002_historial_reemplazado.sql`](../migrations/0002_historial_reemplazado.sql), que cambia
`ingest.legacy_batches` (sección 6.3);
[`0003_panel_y_conexion_automatica.sql`](../migrations/0003_panel_y_conexion_automatica.sql), con la bandera
«Conexión automática», las solicitudes de reemplazo y el esquema `panel`; y
[`0004_datos_de_las_solicitudes_de_reemplazo.sql`](../migrations/0004_datos_de_las_solicitudes_de_reemplazo.sql),
que agrega a las solicitudes de reemplazo la revisión, el `activation_id` y la IP (D-141):

| Esquema | Tabla | Qué guarda |
| --- | --- | --- |
| `core` | `accounts`, `branches` | Las cuentas (un cliente) y sus sucursales, con el `license_id` de cada una y su bandera «Conexión automática» (`auto_link`) |
| | `link_replacements` | Las solicitudes de reemplazo de computadora de la conexión automática (D-128), con la revisión y el `activation_id` de la licencia presentada y la IP de la última petición (D-141, D-144) |
| | `link_codes` | Las claves de conexión: solo su SHA-256 |
| | `challenges` | Los desafíos de un solo uso |
| | `links` | Las vinculaciones: qué par está en qué sucursal, su última comunicación y su época vigente |
| | `licenses` | Por `license_id`, la licencia firmada con la revisión más alta |
| `ingest` | `epochs`, `streams` | Las épocas de cada vinculación y la última secuencia de cada flujo |
| | `batches` | Un renglón por lote aceptado, para siempre; su cuerpo original, 30 días |
| | `legacy_batches` | El estado de cada lote del historial anterior: en carga, vigente o reemplazado (sección 6.3) |
| `facts` | `records` | **Los datos:** un renglón por registro |
| | `quarantine` | Los registros que no cumplieron su esquema |
| | `checkpoints` | El resultado de cada corte de control |
| `ops` | `alerts`, `audit` | Las alertas y la bitácora |
| `panel` | `users`, `backup_codes`, `sessions`, `devices` | El usuario del panel y su acceso: solo hashes, salvo el secreto del segundo factor (D-119, D-122, D-123) |
| | `audit`, `alerts` | La bitácora del panel, con la IP, y las alertas de acceso (D-120, D-121) |

### 6.1 Cómo se guardan los registros

Todos los tipos van a una sola tabla, `facts.records`, con su contenido en una columna `jsonb`:

- la llave es la sucursal, el tipo y el identificador del registro;
- el contenido se guarda en **forma canónica**, con su huella SHA-256: dos envíos del mismo contenido dan la
  misma huella, y así se sabe si algo cambió;
- cada renglón lleva su versión, si está borrado, la primera y la última época que lo enviaron, y la marca de
  «ya no está en el punto de venta»;
- un tipo que el contrato todavía no conoce se guarda sin validar (`known_type` en falso), para que AD-EL POS
  pueda agregar tablas sin romper la sincronización.

**Motivo.** Los nombres y las columnas son los de las tablas de AD-EL POS (D-014). Guardarlos como llegan
permite recibir 55 tipos con un solo camino de código. Las tablas con columnas propias, para las consultas de
los reportes, son de una etapa posterior y se llenarán a partir de esta.

### 6.2 Dos usuarios y seguridad por renglón

- Toda tabla con datos de una cuenta tiene seguridad por renglón, activada y forzada. La API fija la cuenta al
  abrir cada transacción (`db.InAccount`); sin fijarla no ve nada (D-038).
- La API y el panel usan un usuario que no puede borrar. Las migraciones, la limpieza y la administración por
  terminal usan el dueño (D-059, D-118).

El detalle y sus motivos están en [`docs/SECURITY.md`](SECURITY.md), secciones 2.7 y 3.1.

### 6.3 El historial anterior: el estado de cada lote

El historial del sistema anterior llega en lotes de importación (`legacy_import_batches`), y sus filas (los once
tipos `legacy_*`) no cambian nunca. Lo que cambia es **qué lote está vigente**: el restaurante puede importar el
historial otra vez, o restaurar un respaldo anterior a una importación (contrato, sección 11.5).
`ingest.legacy_batches` guarda, por sucursal, el estado de cada lote que la nube conoce:

| Estado | Cómo se guarda | Cuándo |
| --- | --- | --- |
| En carga | `completed_at` y `replaced_at` nulos | La nube conoce el lote, pero no se ha cerrado una carga inicial que lo traiga |
| Vigente | `completed_at` con fecha y `replaced_at` nulo | Se cerró una carga inicial en la que llegó su renglón con `status: "completed"` |
| Reemplazado | `replaced_at`, `replaced_reason` y `replaced_epoch_id` | `replaced_by_pos`: el punto de venta lo envió con `status: "replaced"`, o borrado. `not_in_epoch`: se cerró la carga inicial de una época y su renglón no llegó en ella |

- **Nada se borra.** Las filas `legacy_*` de un lote reemplazado se conservan en `facts.records`, sin marcar.
- **El estado se calcula de lo guardado,** no del registro que llega: lo pone al día `syncLegacyBatches`
  ([`internal/ingest/legacy.go`](../internal/ingest/legacy.go)), después de aplicar un lote que trajo renglones
  de `legacy_import_batches` y al cerrar la carga inicial.
- **Un lote reemplazado puede volver a estar vigente,** pero solo al cerrarse la carga inicial de la época en que
  volvió a llegar: así nunca cuentan a la vez el lote que vuelve y el que lo había reemplazado.
- **Cada reemplazo deja la alerta `legacy_batch_replaced`,** una por lote y época, con su motivo.
- **Los lotes vigentes** son los que informa `data.legacy_batches_complete`, y los que `adelcloud admin registros`
  muestra como «vigente».
- **Los cortes de control del historial** se comparan contra las filas de los lotes cuyo renglón llegó en la
  época vigente con `status: "completed"`, y no contra el estado guardado: el corte del historial viaja antes del
  cierre de la carga, cuando el estado guardado todavía es el de la época anterior.

**Cómo filtrarán los reportes** (etapa posterior): una fila `legacy_*` cuenta solo si su `batch_id` es el de un
lote vigente de su sucursal (`completed_at IS NOT NULL AND replaced_at IS NULL`). Esa condición irá en una vista,
para que ningún reporte la repita ni la olvide. Mientras se carga una época nueva, los reportes siguen mostrando
el lote que estaba vigente: el cambio de lote ocurre en la misma transacción que cierra la carga inicial.

Las reglas completas, sus casos de borde y la consulta de ejemplo están en D-099. La migración `0002` no aplica
`not_in_epoch` hacia atrás: no revisa las épocas ya cerradas con la candidata 1, y la regla se aplica en el
siguiente cierre de carga inicial.

## 7. El contrato, como código

`contracts/v1/` es lo que AD-EL POS necesita para integrarse, y se le entrega completo. Sus piezas dicen lo
mismo de cinco formas, y las pruebas vigilan que no se contradigan:

| Pieza | Para qué | Quién la vigila |
| --- | --- | --- |
| El documento | Lo que lee una persona | `contract_doc_test.go`: los ejemplos del documento son los de los vectores |
| `openapi.yaml` | Las rutas, para herramientas | Redocly CLI, con `scripts/validate-contract.sh` |
| `schemas/` | La forma de cada mensaje y de cada tipo de registro | `ajv`, contra los vectores y contra las respuestas reales del servicio |
| `reference/` | El código que firma, normaliza y valida | Sus propias pruebas, y el servicio, que lo usa |
| `fixtures/vectors.json` | Casos con su resultado esperado | Se genera dos veces y debe salir idéntico; las pruebas de integración lo recorren completo |

Los esquemas de los 55 tipos de registro y su descripción en Go (`recordtypes_gen.go`) **se generan** del anexo A
del modelo de datos de AD-EL POS, con `tools/contract-schemas`. Para cambiar el contrato hay que seguir
[`contracts/v1/README.md`](../contracts/v1/README.md), «Cómo se cambia».

El contrato es la versión `1.1.0`: la `1.0.0` más la conexión automática, que solo agrega. Salió de la candidata
`1.1.0-rc.1` con las seis correcciones de AD-EL POS, sin otra candidata (D-138). Lo que cambió de
una versión a otra, pieza por pieza, está en [`contracts/v1/CAMBIOS.md`](../contracts/v1/CAMBIOS.md). La `1.0.0`
salió con dos correcciones de texto y con la regla de las columnas excluidas, sin candidata 3 (D-109).

## 8. Las pruebas

| Qué | Dónde | Qué comprueba |
| --- | --- | --- |
| De cada paquete | `internal/*/…_test.go` | Las reglas sueltas, sin base de datos |
| De las migraciones | `internal/db` | Que las migraciones `0002`, `0003` y `0004` se aplican bien, una tras otra, sobre datos con la forma de las versiones anteriores, como los del VPS (las solicitudes que ya existían quedan sin los datos nuevos) |
| Del panel compilado | `web/admin` | Que `dist/` trae su página y sus archivos, sin scripts ni estilos en línea y sin minimizar; que `theme.js` carga antes de los estilos y que los íconos y el manifest están, con sus medidas; y que los colores de `styles.css` tienen contraste AA en los dos temas (D-134) |
| De la referencia | `contracts/v1/reference` | Firmas, claves, decimales, sobres y registros contra los vectores |
| De integración | `internal/integration` | La API completa contra PostgreSQL, hablándole por HTTP con el cliente de referencia: los 38 escenarios, los 100 casos de registros y los 42 sobres de los vectores; el aislamiento entre cuentas; la concurrencia; los límites; la administración; la conexión automática (sus nueve comprobaciones, la consulta, los reemplazos y la bandera); y el panel (acceso, segundo factor, códigos, dispositivos, sesiones, límite de intentos, CSRF, acciones, bitácoras y que cada escucha tenga solo sus rutas) |
| Del simulador | `tools/pos-simulator/sim` | Un punto de venta de mentira contra una nube real. Se comporta como el AD-EL POS del contrato: versiones por flujo, época con semilla y un corte de control después de cada carga inicial (D-101 a D-103) |
| De punta a punta | `scripts/e2e-local.sh` | El programa ya compilado, por la línea de comandos: 31 pasos, entre ellos una época nueva a propósito, el historial importado otra vez, y el panel (con `tools/panel-client`) creando una sucursal a la que el simulador se conecta en automático, con un cambio de computadora aprobado |
| De volumen | `TestVolume` | 2 millones de registros (resultado en `AVANCE.md`) |

Las pruebas de integración usan el usuario de la aplicación, que no es dueño de las tablas: así la seguridad por
renglón se prueba de verdad. La base es un clúster local propio (`scripts/dev-db.sh`, D-040).

Los comandos para correr cada una están en el [`README.md`](../README.md) de la raíz.

## 9. En el VPS

| Pieza | Cómo corre |
| --- | --- |
| La API | Un servicio de systemd, con un usuario sin privilegios, encerrado y con tope de memoria (D-084) |
| El panel | Otro servicio de systemd (`adelcloud-test-panel.service`), igual de encerrado (D-116) |
| La limpieza | Un temporizador diario: 10:40 UTC |
| El respaldo | Un temporizador diario: 10:10 UTC; 14 días. Corre completo como `postgres`, sin cambiar de usuario y sin ninguna capacidad, en una carpeta solo suya (D-104, que sustituye a D-080) |
| La administración | `sudo adelcloud-test admin …`, un guion que le pasa al programa los dos archivos de configuración (D-079) |
| Nginx | HTTPS con Certbot. `cloud.sicrat.com` pasa `/api/` a `127.0.0.1:8710` (D-083); `cloud-admin.sicrat.com` pasa todo a `127.0.0.1:8711` y agrega HSTS |

Los archivos están en [`deploy/`](../deploy/README.md), que dice además qué se pudo probar fuera del VPS y qué
no.

## 10. Lo que no está

Es de etapas posteriores, y el diseño lo deja preparado:

| Qué falta | Qué hay ya para eso |
| --- | --- |
| El portal y las cuentas con contraseña | La separación por cuenta en la base, los motivos `by_owner` y `by_admin` al desvincular, y el acceso del panel (`internal/panelauth`), que se puede reutilizar |
| Varios usuarios del panel, con roles | Hoy hay uno solo (D-125) |
| Los reportes y el día comercial | Los datos completos en `facts.records`, la zona horaria y la configuración de cada sucursal, y el estado de cada lote del historial anterior, para no contar los reemplazados (sección 6.3) |
| Avisar al dueño por correo | Las alertas, con una llave que evita repetirlas (D-061) |
| El entorno `production` | El entorno va en cada firma y en cada licencia; cambia la configuración, no el código |
| El límite de revinculación | El código `relink_too_soon` y su variable, apagados (D-013) |
| Varias copias de la API | Hoy los límites de peticiones viven en la memoria de un solo proceso (D-056) |
