# ADEL POS Cloud — Etapa 1: contrato v1 con AD-EL POS y entorno de prueba (v2)

Prompt para Claude Code. Léelo completo antes de empezar. Es la **primera etapa** de un repositorio nuevo: `adelpos-cloud`.

> **Versión 2.** Sustituye por completo a la versión 1. Si encuentras la versión 1 en el repositorio, ignórala.
> Esta versión define los datos a partir del modelo real de AD-EL POS (`docs/referencia/MODELO_DATOS_PARA_NUBE.md`).

---

## 0. Cómo trabajas en este proyecto

### 0.1 Autonomía

- Trabajas con autonomía. Si un cambio es correcto y las pruebas pasan, sigues con el siguiente paso sin esperar al propietario.
- **Te detienes y preguntas** solo ante:
  - riesgos irreversibles;
  - servicios externos que no sean leer el repositorio público de GitHub o descargar paquetes;
  - contraseñas de administrador (`sudo`);
  - cualquier cambio en el VPS, en el DNS o en los certificados. Eso lo hace el propietario siguiendo la guía que tú escribes.
- **No hagas commits, etiquetas ni envíos al repositorio.** El propietario se encarga. Al terminar le dices qué etiqueta crear y le propones el mensaje del commit.
- **Nunca toques las bases ni los clústeres de PostgreSQL de AD-EL POS** que haya en la Mac. Para esta etapa creas un clúster propio (sección 6.7).
- Si algo de este documento es imposible o contradictorio, escoge la opción más segura y anótala en `docs/DECISIONS.md` con su motivo. No te detengas por detalles menores.

### 0.2 Código legible (obligatorio)

El propietario necesita leer y modificar el código a mano.

- **Nunca** ofusques ni minimices código. Usa saltos de línea, tabuladores y sangría consistentes.
- **Go:** formato `gofmt` (tabuladores). Funciones cortas con nombres claros.
- **Comentarios en español** en cada paquete, tipo, función y constante exportada, y en cada bloque no evidente. Explican **qué** hace y **por qué**. Ejemplo:

```go
// VerifyRequestSignature comprueba la firma de una petición de una instalación vinculada.
// La firma cubre el método, la ruta, el desafío, la hora del punto de venta y el SHA-256
// del cuerpo tal como viajó (comprimido, si se comprimió). Así nadie puede cambiar
// el contenido ni reutilizar la petición.
func VerifyRequestSignature(...) error {
```

- Los identificadores del código van en inglés. Los comentarios, los documentos, los mensajes de error para personas y los comandos de administración van en español de México.
- **React** (no entra en esta etapa, pero la regla ya queda escrita): TypeScript, un componente por archivo, JSX en varias líneas con sangría, nunca una sección entera en una línea, Prettier y comentarios en español. Al construir con Vite, `build.minify: false`.
- SQL de las migraciones: una instrucción por bloque, con sangría y comentarios.

### 0.3 Documentos del proyecto

Igual que el servidor de licencias:

- **`AVANCE.md`:** qué se hizo en cada etapa y qué falta.
- **`docs/DECISIONS.md`:** cada decisión con número (`D-001`…), fecha y motivo. Empieza con las de la sección 2.
- **`docs/ETAPAS/`:** aquí está este prompt.

---

## 1. Contexto

**AD-EL POS** es el punto de venta para restaurantes del propietario. El servidor de cada restaurante (Go 1.27 + PostgreSQL 18, en una Mac o una PC Windows) tiene:

- un `server_id` (UUID v4 en minúsculas);
- una **llave Ed25519 de licencias** que nunca sale de la computadora;
- una **licencia firmada** (JWS EdDSA) emitida por `licensing.sicrat.com`.

**ADEL POS Cloud** (este repositorio) recibe cada 5 minutos los datos de cada restaurante, para que el dueño consulte sus reportes desde cualquier lugar. Solo se consulta la nube: nunca el servidor del restaurante. Desde la nube no se modifica nada.

La función se cobra en el **servidor de licencias**. La licencia firmada trae la función **`cloud`**, con su vigencia, según el **contrato de licencias v1.1.1**: repositorio público `https://github.com/eliver-perez/adelpos-license-server`, etiqueta `v1.1.1`.

**Documentos que debes leer:**

- `docs/requisitos/REQUISITOS_ADEL_POS_CLOUD_v3.md`: los requisitos. **Donde difieran de la sección 2 de este documento, manda la sección 2.**
- **`docs/referencia/MODELO_DATOS_PARA_NUBE.md`: el modelo de datos real de AD-EL POS.** Su anexo A tiene la estructura exacta (DDL) de cada tabla. **Es la fuente de los tipos de datos del contrato** (sección 5.8). Léelo completo, en especial §2 a §6, §9, §12 y §16.
- Del repositorio de licencias, en la etiqueta `v1.1.1`:
  - `docs/CONTRATO_LICENCIAS_ADEL_POS.md`, en especial §2, §3, §4, §4.1, §8.2, §9.1, §10, §10.1, §11.5 y §15;
  - `docs/INTEGRACION_CLOUD.md`, la guía escrita para este proyecto;
  - `contracts/v1/`;
  - `DEPLOY_UBUNTU_24_04.md`, para seguir las mismas convenciones de instalación en el VPS.

**El VPS:**

- Ubuntu 24.04, 6 vCore, 8 GB de RAM, 240 GB NVMe.
- Ya tiene Nginx 1.24, PHP 8.3, MySQL 8.0 y Certbot.
- Ahí corren AIDEX y el servidor de licencias (`/srv/adelpos-license`).
- La nube irá en el mismo VPS, con su propia base **PostgreSQL 18**.

---

## 2. Decisiones ya tomadas con el propietario

Regístralas en `docs/DECISIONS.md`.

### Servicio y tecnología

1. **Dominio:** `cloud.sicrat.com`, con la API en `https://cloud.sicrat.com/api/v1/`. Todo es de prueba: `cloud.sicrat.com` es el **entorno `test`**. El entorno de producción queda definido en el código y la configuración, pero **no se instala** hasta tener dominio propio y servidor de licencias de producción.
2. **Tecnología: las mismas versiones que AD-EL POS:**
   - **Go 1.27** (`go 1.27.0` en `go.mod`);
   - **PostgreSQL 18**: en el VPS, desde el repositorio oficial de PostgreSQL (PGDG); en la Mac, `postgresql@18` de Homebrew;
   - `pgx` v5;
   - React + TypeScript para el portal y el panel, en etapas posteriores.
   - Repositorio **público**: ningún secreto entra al repositorio, solo ejemplos de configuración.

### Vinculación y firmas

3. **Identidad de la instalación:** el **par `server_id` + `installation_public_key`** (contrato de licencias §2). Todo se comprueba con el par completo.
4. **Firmas:** con la **misma llave Ed25519 de licencias**, sin ninguna llave ni secreto nuevo en el punto de venta. Cada mensaje firmado para la nube empieza con un **prefijo propio** (`ADELPOS-CLOUD-V1-…`) e incluye el **entorno** y el **host** de la nube. Así una firma de la nube no sirve ante el servidor de licencias ni en otro entorno de la nube, y al revés.
5. **Qué sucursal le toca a cada instalación:** el propietario registra, por sucursal, el **`license_id`** de la licencia de esa sucursal. Al vincular, la nube solo acepta una instalación cuya licencia tenga ese `license_id`. El `license_id` no cambia al transferir la licencia a otra computadora, así que volver a vincular después de una transferencia funciona igual. En una etapa posterior, el panel elegirá la licencia de una **vista de solo lectura en el MySQL del servidor de licencias**. En esta etapa se captura a mano con la línea de comandos.
6. **Vincular sin `cloud` sí se permite:** la instalación queda vinculada, pero los envíos se rechazan (`cloud_inactive`) hasta que entregue una licencia con `cloud` activa.
7. **Aceptar envíos se decide solo con la licencia firmada** que entrega el punto de venta, con la regla de «función activa» del contrato de licencias (§4.1 y §10.1) y la hora del servidor de la nube. Nunca con la base del servidor de licencias.
8. **Contra repeticiones:** un **desafío de un solo uso** que da la nube antes de cada petición firmada. No se depende del reloj del punto de venta.
9. **La hora del punto de venta** va dentro de lo firmado. La nube la compara con la suya y **nunca rechaza por la hora**:
   - con más de **24 horas** de diferencia (configurable), marca un aviso de «fecha incorrecta» para el punto de venta y el portal, y una alerta para el panel;
   - con menos, solo la registra.
10. **Firma de los envíos:** sobre el **SHA-256 del cuerpo tal como viaja** (comprimido, si se comprime), más método, ruta, codificación, desafío, par y hora. **Se firma al enviar, no al crear el lote**: lo acumulado sin internet se firma al mandarse.
11. **Detección de copias:** con la **misma época** de datos (decisión 17), un lote con un número de secuencia ya recibido pero con otro contenido se rechaza (`sequence_conflict`) y genera una alerta. También genera alerta una instalación reemplazada que sigue intentando enviar.
12. **Una instalación vinculada por sucursal** y **una sucursal por instalación.** Si una instalación nueva se vincula a una sucursal que ya tenía otra (por ejemplo, después de una transferencia), **reemplaza** a la anterior. Volver a vincular el mismo par a la misma sucursal no hace nada nuevo y no es error.
13. **Límite de revinculación** (una vez por semana): en esta etapa solo se **reserva** el código `relink_too_soon` y la configuración `ADELCLOUD_RELINK_MIN_INTERVAL_HOURS`, con valor por omisión **0 (apagado)**. La regla se implementa al final del proyecto.

### Datos

14. **Se copian las tablas del punto de venta**, no un formato propio. Cada tipo de registro del contrato es **una tabla real de AD-EL POS**, con el mismo nombre y las mismas columnas (sección 5.8), más unos pocos registros que arma el punto de venta (sección 5.9). Así la nube podrá usar las mismas consultas SQL que los reportes del punto de venta, y las cifras coincidirán.
15. **El día comercial y la hora se calculan con la configuración del punto de venta:**
    - el punto de venta manda las horas exactas (UTC) y su configuración vigente: zona horaria (`establishment.timezone`) y hora de inicio del día (`inventory_settings.operating_day_cutoff`);
    - la nube calcula el día comercial con **la misma regla** que AD-EL POS (`businessday`, MODELO §5) y con la configuración **vigente**: si el restaurante la cambia, todo se vuelve a agrupar, igual que en el punto de venta;
    - **toda hora se muestra en la zona horaria del restaurante, nunca en la de quien consulta.** Una venta de las 4 p. m. del 2 de agosto se ve así aunque el dueño consulte desde Japón. Esto aplica al portal, al panel y a los comandos de administración.
    - El cálculo del día comercial se implementa en la etapa de reportes. En esta etapa solo se guarda la configuración.
16. **Importes y cantidades como los maneja AD-EL POS:** **texto decimal exacto** en JSON (`"123.45"`, `"12.3400"`), guardados como `numeric` en PostgreSQL. Cada campo admite como máximo los decimales de su columna: 2 en lo operativo, 4 en el historial anterior, 6 en inventario. **Nunca punto flotante.**
17. **Restaurar un respaldo:** cada lote lleva la **época** de la base de datos del punto de venta (sección 5.10), que cambia sola al restaurar.
    - Con una época nueva, la nube abre secuencias nuevas y crea la alerta `data_restored`.
    - **Lo que la nube ya tenía y el punto de venta ya no tiene se conserva, marcado** como «ya no está en el punto de venta». Nunca se borra solo.
18. **Datos de clientes: se envían todos** (`customer_name`, `phone`, `name` y `notes` de la cuenta, motivos y referencias), porque sirven para aclarar una venta. **Esto sustituye lo que dicen los requisitos (§6) sobre no enviarlos.** El aviso de privacidad del servicio debe mencionarlo (pendiente del propietario). Lo que **nunca** se envía: contraseñas, PIN, hashes, llaves, secretos de terminales, la licencia ni el contenido de `identity/`.
19. **Totales de control:** el punto de venta manda de vez en cuando un **corte de control** con renglones y sumas de sus tablas principales. La nube los compara con lo que tiene (sección 5.11).
20. **El primer restaurante** usará esta nube de prueba con licencias de prueba de `licensing.sicrat.com`.

---

## 3. Alcance de esta etapa

**Entra:**

1. El repositorio con su estructura, documentos y convenciones.
2. La copia fiel del contrato de licencias v1.1.1 y el verificador adaptado como paquete, con pruebas que demuestren que da los mismos resultados.
3. El **contrato v1 de la nube** en `contracts/v1/`:
   - documento;
   - OpenAPI 3.1;
   - JSON Schemas (uno por tipo de registro);
   - código de referencia en Go;
   - generador de vectores y `vectors.json`.
4. **El servicio API** que cumple el contrato, con su base PostgreSQL 18, migraciones, seguridad por renglón y pruebas de integración contra los vectores.
5. Los **comandos de administración** por línea de comandos (sustituyen al panel en esta etapa).
6. El **simulador de punto de venta** para probar de principio a fin sin AD-EL POS.
7. La **guía de instalación del entorno `test`** en el VPS, que ejecuta el propietario.
8. La **guía de integración para AD-EL POS**.

**No entra** (etapas posteriores):

- el portal y el panel web;
- las cuentas con contraseña y el correo;
- los reportes, con el cálculo del día comercial y las tablas tipadas para las consultas;
- la vista MySQL de licencias;
- los respaldos por cuenta;
- la conservación de 90 días;
- la regla de revinculación semanal.

---

## 4. Estructura del repositorio

```
adelpos-cloud/
  README.md
  AVANCE.md
  go.mod                         módulo: github.com/eliver-perez/adelpos-cloud (go 1.27.0)
  cmd/
    adelcloud/                   binario único con subcomandos
  internal/
    config/                      configuración desde variables de entorno
    clock/                       reloj inyectable (para las pruebas)
    licensing/                   verificador de licencias adaptado (sección 4.2)
    cloudsig/                    mensajes y firmas de la nube (usa contracts/v1/reference)
    decimal/                     validación de texto decimal exacto
    challenges/
    linking/
    ingest/                      lotes, épocas, secuencias, registros
    records/                     esquemas por tipo, validación, guardado por versión
    checkpoints/                 comparación de totales de control
    status/
    alerts/
    audit/
    admin/                       comandos de administración
    httpapi/                     rutas, errores, límites, IP real
    db/                          conexión, transacciones, app.account_id
  migrations/                    SQL numerado, incluido en el binario
  contracts/
    v1/                          se copia sin cambios a AD-EL POS (sección 5)
  third_party/
    adelpos-license-contract-v1.1.1/
  tools/
    pos-simulator/
  deploy/
    systemd/
    nginx/
    config/                      ejemplos sin secretos
    scripts/                     respaldo de la base
  docs/
    ARQUITECTURA.md
    DECISIONS.md
    SECURITY.md
    DEPLOY_TEST_UBUNTU_24_04.md
    INTEGRACION_ADEL_POS.md
    requisitos/REQUISITOS_ADEL_POS_CLOUD_v3.md
    referencia/MODELO_DATOS_PARA_NUBE.md
    ETAPAS/ETAPA_1_CONTRATO_V1_Y_ENTORNO_PRUEBA_v2.md
  scripts/
    dev-db.sh                    crea y arranca el clúster local de pruebas (sección 6.7)
    e2e-local.sh                 prueba de principio a fin en la Mac
```

**Dependencias:**

- `github.com/jackc/pgx/v5` para PostgreSQL;
- la biblioteca estándar para lo demás (`net/http`, `crypto/ed25519`, `compress/gzip`, `log/slog`, `math/big` para decimales);
- nada más sin justificarlo en `DECISIONS.md`.

### 4.1 Copia del contrato de licencias

1. Clona el repositorio público en un directorio temporal, en la etiqueta `v1.1.1`.
2. Copia a `third_party/adelpos-license-contract-v1.1.1/`, **sin cambios**:
   - `contracts/v1/` completo;
   - `docs/CONTRATO_LICENCIAS_ADEL_POS.md`;
   - `docs/INTEGRACION_CLOUD.md`.
3. Comprueba que el SHA-256 de `CONTRATO_LICENCIAS_ADEL_POS.md` sea `4c9ca4f6fea4e35c2c09549d6772a9c3e807aa8a778e47a921faeedad4459ef0`. Si no coincide, **detente y avisa**.
4. Escribe `third_party/adelpos-license-contract-v1.1.1/ORIGEN.md` con:
   - el repositorio, la etiqueta y el SHA del commit;
   - la fecha;
   - la lista de archivos copiados;
   - la regla: «no se modifica; si cambia el contrato de licencias, se copia la etiqueta nueva en otra carpeta».

### 4.2 El verificador como paquete

El verificador de referencia (`contracts/v1/verify/`) es `package main`.

1. Copia a `internal/licensing/` **solo** los archivos necesarios para verificar licencias y evaluar funciones (`license.go`, `features.go`, `state.go` y lo que estos usen). No copies el `main.go` ni la verificación de desbloqueos.
2. **El único cambio permitido** es la línea `package main` → `package licensing`, y quitar o mover lo que solo use `main.go`. Ninguna regla cambia.
3. Lo que la nube necesite exportar va en un archivo aparte, `internal/licensing/cloud.go`, con funciones que envuelven a las originales:

```go
// VerifyForCloud verifica una licencia entregada por una instalación, con las llaves
// del entorno de esta nube y la revisión más alta guardada para su license_id.
func VerifyForCloud(jws string, env string, keys map[string]ed25519.PublicKey,
	installation Installation, accepted *AcceptedRevision) (*License, error)

// CloudStatus evalúa la función «cloud» con la hora del servidor de la nube.
func CloudStatus(license *License, now time.Time) FeatureResult
```

4. Documenta en `internal/licensing/ORIGEN.md` qué archivos vienen de dónde y qué líneas cambiaron.
5. **Prueba de equivalencia** (`internal/licensing/vectors_test.go`), con `third_party/.../fixtures/vectors.json`:
   - `licenses`, `negative_licenses`, `revision_cases`, `feature_licenses`, `feature_edge_licenses`, `feature_negative_licenses` y `feature_cases` dan exactamente el resultado esperado;
   - cada desbloqueo de `unlock_cases` presentado como licencia se rechaza.

---

## 5. El contrato v1 de la nube (`contracts/v1/`)

Es lo más importante de esta etapa: AD-EL POS lo copiará **sin cambios**. Debe poder implementarse solo con lo que hay en esta carpeta.

**Contenido:**

| Archivo | Qué es |
| --- | --- |
| `README.md` | Índice de la carpeta y cómo usarla |
| `CONTRATO_NUBE_ADEL_POS.md` | El contrato en español. Si otro archivo difiere, **manda este** |
| `openapi.yaml` | OpenAPI 3.1: rutas, encabezados, cuerpos, respuestas, errores y ejemplos |
| `schemas/` | JSON Schema 2020-12: el lote, el registro, **un esquema por tipo de registro**, los errores y las respuestas |
| `reference/` | Go **solo con la biblioteca estándar**, módulo propio (`adelpos.example/cloud-contract`, go 1.22): armar mensajes, normalizar la clave, hash del cuerpo, validar decimales, firmar y verificar, y un cliente de ejemplo |
| `generate-fixtures/` | Generador determinista de `fixtures/vectors.json` (Go) |
| `fixtures/vectors.json` | Casos con su resultado esperado |

**Versión:** el contrato es la **versión 1.0, candidata 1**. La etiqueta del repositorio será `v1.0.0-rc.1`. La definitiva (`v1.0.0`) se pondrá cuando la conversación de AD-EL POS revise el contrato. Escríbelo así en el documento.

### 5.1 Formatos

- HTTPS siempre, con certificado válido. JSON en UTF-8.
- Llaves, firmas y desafíos en **base64url sin relleno, canónico**: al volver a codificarse da el mismo texto. Si no lo es, se rechaza.
- **Dirección base:** `https://cloud.sicrat.com/api/v1`. Es configurable en AD-EL POS.
- **Entorno y host:**
  - el **entorno** es `test` o `production`;
  - el **host** es el nombre de la nube tal como lo configura el punto de venta, sin esquema ni ruta (`cloud.sicrat.com`; en la Mac, `localhost:8710`).
  - Los dos van dentro de cada mensaje firmado. La nube rechaza una firma hecha para otro entorno u otro host.
- Hashes en hexadecimal en minúsculas.
- **Columnas de PostgreSQL en JSON** (para los registros de la sección 5.8):

| Tipo en AD-EL POS | En JSON |
| --- | --- |
| `uuid` | Texto, en minúsculas |
| `text` | Texto |
| `integer`, `bigint`, `smallint` | Número entero JSON |
| `numeric(p,s)` | **Texto decimal exacto:** `-?[0-9]+(\.[0-9]{1,s})?`, sin exponente, sin `+` y sin ceros a la izquierda (salvo `0`). Como máximo `s` decimales. `"12.5"` y `"12.50"` valen lo mismo |
| `boolean` | `true` o `false` |
| `timestamptz` | Instante RFC 3339, en UTC, terminado en `Z`, de 0 a 9 decimales |
| `date` | `AAAA-MM-DD` |
| `time` | `hh:mm:ss` |
| `jsonb` | El valor JSON tal cual |
| `text[]` | Lista de textos |
| Columna que admite nulo | `null` permitido |

### 5.2 Desafío

`POST /api/v1/challenges`, sin firma:

```json
{ "purpose": "link", "server_id": "UUID v4 en minúsculas", "installation_public_key": "base64url, 32 bytes" }
```

- `purpose`: `link` para vincular; `request` para cualquier petición firmada.
- **Respuesta `200`:** `{ "challenge_id": "UUID", "nonce": "base64url, 32 bytes", "expires_at": "…", "server_time": "…" }`.
- Cada desafío es de **un solo uso**, vence en **5 minutos** y solo sirve para ese propósito y ese par.
- **Se consume en el primer intento**, salga bien o mal la verificación.
- Con `purpose: "request"`, si el par no tiene una vinculación activa, se responde `403 installation_not_linked` o `403 installation_unlinked`.
- Tiene límite de peticiones por IP y por par (sección 6.5).

### 5.3 Vincular

`POST /api/v1/links`, sin encabezados de firma: la prueba va en el cuerpo.

```json
{
  "link_code": "CLD-XXXX-XXXX-XXXX",
  "server_id": "…",
  "installation_public_key": "…",
  "license_jws": "…",
  "app_version": "…",
  "pos_time": "…",
  "challenge_id": "…",
  "proof": "base64url de la firma Ed25519"
}
```

**La clave de conexión:**

- Formato: `CLD-` y 12 caracteres de **base32 de Crockford** (`0-9`, `A-Z` sin `I`, `L`, `O`, `U`) en tres grupos de 4. Son 60 bits de azar.
- **Normalización** (antes de compararla y de firmarla):
  1. pasar a mayúsculas;
  2. quitar espacios y guiones;
  3. cambiar `O` por `0`, e `I` y `L` por `1`;
  4. debe quedar `CLD` y 12 caracteres válidos.
- La nube **guarda solo su SHA-256**. Es de un solo uso y vence en **24 horas** (configurable).

**Mensaje firmado** (renglones unidos con `\n`, sin `\n` al final):

```
ADELPOS-CLOUD-V1-LINK
<entorno>
<host>
<challenge_id>
<nonce>
<server_id>
<installation_public_key>
<sha256 hex de la clave normalizada>
<sha256 hex de license_jws, tal como viaja>
<pos_time>
```

**Comprobaciones, en este orden.** La primera que falla decide el error:

1. Formato de todos los campos. Si falla: `400 invalid_request`.
2. El desafío existe, no se usó, no venció, es `link` y es de ese par. Se consume. Si falla: `401 challenge_invalid`.
3. La prueba de posesión es una firma válida con la llave enviada. Si falla: `401 signature_invalid`.
4. La clave existe, no se usó, no venció, y su sucursal y su cuenta están activas. Si falla: `422 link_code_invalid`. Un solo código, sin decir cuál de las cuatro falló.
5. La licencia se verifica con `internal/licensing`: llaves del entorno, el par como instalación y la revisión guardada de ese `license_id`. Si falla: `422 license_invalid`, con `details.reason`.
6. `license_id` es el registrado en la sucursal de la clave. Si falla: `422 license_not_assigned`.
7. El par no tiene una vinculación activa en **otra** sucursal. Si la tiene: `409 installation_linked_elsewhere`.
8. **Reservado:** límite de revinculación (`409 relink_too_soon`, con `details.retry_after`). Apagado en esta etapa.

**Si todo cuadra**, en una sola transacción:

- se consume la clave;
- se guarda la licencia (sección 5.6);
- si la sucursal tenía otra instalación, su vinculación se cierra con motivo `replaced`;
- se crea la vinculación (o se conserva, si era el mismo par en la misma sucursal);
- se registra en la auditoría y se crea una alerta `link_created`. En una etapa posterior, esa alerta será un correo al dueño.

**Respuesta `200`:**

```json
{
  "link": { "link_id": "…", "branch_name": "…", "account_name": "…", "linked_at": "…" },
  "cloud": { … },
  "data": { … },
  "server_time": "…"
}
```

El objeto `cloud` es el de la sección 5.6, y `data`, el de la sección 5.12.

### 5.4 Peticiones firmadas

Todas las peticiones de una instalación vinculada, después de vincular, llevan estos encabezados:

| Encabezado | Valor |
| --- | --- |
| `X-AdelPOS-Server-Id` | `server_id` |
| `X-AdelPOS-Public-Key` | `installation_public_key` |
| `X-AdelPOS-Challenge-Id` | Desafío con `purpose: "request"` |
| `X-AdelPOS-POS-Time` | Hora del punto de venta al firmar |
| `X-AdelPOS-Signature` | Firma Ed25519, base64url |
| `Content-Encoding` | `gzip`, u omitido |

**Mensaje firmado:**

```
ADELPOS-CLOUD-V1-REQ
<entorno>
<host>
<MÉTODO en mayúsculas>
<ruta exacta como se envió, con su consulta, p. ej. /api/v1/batches>
<Content-Encoding o "-">
<challenge_id>
<nonce>
<server_id>
<installation_public_key>
<pos_time>
<sha256 hex del cuerpo tal como viajó; sin cuerpo, el sha256 de cero bytes>
```

**Verificación, en orden:**

1. Encabezados con formato válido. Si falla: `400`.
2. El desafío es válido para `request` y ese par. Se consume. Si falla: `401 challenge_invalid`.
3. La firma es válida. Si falla: `401 signature_invalid`.
4. El par tiene una vinculación activa. Si no: `403 installation_not_linked` o `403 installation_unlinked`, con `details.reason` igual a `by_owner`, `by_admin`, `by_installation` o `replaced`. Si el motivo es `replaced`, se crea la alerta `replaced_installation_active`.
5. La cuenta y la sucursal están activas. Si no: `403 account_suspended`.
6. Se registran la última comunicación y la diferencia de hora (sección 5.13).
7. Límites del cuerpo y descompresión (sección 6.4).
8. La lógica del endpoint.

**Endpoints firmados:**

| Ruta | Qué hace |
| --- | --- |
| `GET /api/v1/status` | Estado (sección 5.12). Responde aunque `cloud` esté inactiva. Cuenta como «última comunicación». |
| `PUT /api/v1/license` | `{ "license_jws": "…" }`: entrega una licencia nueva (sección 5.6). Se acepta aunque `cloud` esté inactiva. |
| `POST /api/v1/batches` | Envía un lote (sección 5.7). |
| `POST /api/v1/unlink` | La instalación se desvincula a sí misma (motivo `by_installation`). Cuerpo vacío o `{}`. |

### 5.5 Respuestas de error

```json
{
  "error": {
    "code": "cloud_inactive",
    "message": "Tu licencia no incluye ADEL POS Cloud o ya venció. Los datos se guardan en el restaurante y se enviarán cuando se active.",
    "retryable": false,
    "details": { "reason": "expired", "until": "…" }
  },
  "server_time": "…"
}
```

- `message` va en español de México, sin términos técnicos, para que el punto de venta pueda mostrarlo.
- El contrato incluye una tabla con **todos** los códigos: estado HTTP, si se reintenta, qué hace el punto de venta y el texto sugerido. Como mínimo:

| HTTP | Código | Qué hace el punto de venta |
| --- | --- | --- |
| 400 | `invalid_request` | No reintenta: es un error del programa. Lo registra. |
| 401 | `challenge_invalid` | Pide un desafío nuevo y reintenta una vez. |
| 401 | `signature_invalid` | No reintenta. Lo registra y lo muestra. |
| 403 | `installation_not_linked`, `installation_unlinked` | Deja de enviar y muestra «Esta sucursal ya no está conectada a ADEL POS Cloud». |
| 403 | `cloud_inactive` | **Pausa** sin perder nada. Reintenta cada hora y entrega su licencia cuando cambie. |
| 403 | `account_suspended` | Pausa; reintenta cada hora. |
| 409 | `sequence_gap` | Reenvía desde `details.expected_sequence`. |
| 409 | `sequence_conflict` | Detiene ese flujo y muestra «Contacta a soporte». |
| 409 | `batch_id_conflict` | Igual que `sequence_conflict`. |
| 409 | `epoch_superseded` | Su época es anterior a la vigente (sección 5.10): deja de enviar y muestra «Contacta a soporte». |
| 409 | `installation_linked_elsewhere`, `relink_too_soon` | Muestra el motivo. |
| 413 | `payload_too_large` | Divide el lote. |
| 415 | `unsupported_media_type` | No reintenta. |
| 422 | `invalid_batch` | No reintenta: es un error del programa. |
| 422 | `license_rejected` | Conserva su licencia y lo registra. |
| 422 | `link_code_invalid`, `license_invalid`, `license_not_assigned` | Muestra el motivo en Configuración › ADEL POS Cloud. |
| 429 | `rate_limited` | Espera lo que diga `Retry-After`. |
| 500 / 503 | `internal_error`, `unavailable` | Reintenta con espera creciente, de 30 s a 30 min. |

### 5.6 Licencias y el objeto `cloud`

- La nube guarda, por `license_id`, la licencia con la **revisión más alta**, con las reglas del contrato de licencias (§10 y §10.1, `INTEGRACION_CLOUD.md` §3 y §5):
  - una revisión menor se rechaza;
  - una igual con otro contenido se rechaza;
  - una igual e idéntica no cambia nada.
- Se verifica siempre contra el **par vinculado**. Una licencia de otro destinatario se rechaza con `422 license_rejected` y `details.reason`.
- **Objeto `cloud`**, en las respuestas de vincular, licencia, estado y lotes:

```json
{ "active": true, "reason": "active", "license_id": "…", "license_revision": 3,
  "until": "…", "grace_ends_at": "…", "evaluated_at": "…" }
```

- `reason` sale de `EvaluateFeature`: `active`, `grace`, `expired`, `license_expired`, `license_revoked`, `not_in_features`, `without_terms` o `malformed_terms`.
- Se evalúa con la **hora del servidor de la nube**.
- El contrato documenta la limitación del retiro anticipado (`INTEGRACION_CLOUD.md` §6): si se quita `cloud` antes de su `until`, la nube sigue aceptando envíos hasta recibir una revisión nueva o hasta que venza la que tiene.
- **El punto de venta entrega su licencia** con `PUT /api/v1/license` cada vez que recibe una revisión nueva del servidor de licencias.

### 5.7 Lotes

`POST /api/v1/batches`, con `Content-Type: application/json` y, de forma opcional, `Content-Encoding: gzip`.

```json
{
  "schema_version": "1.0",
  "batch_id": "UUID generado por el punto de venta",
  "data_epoch": "época de la base del punto de venta (sección 5.10)",
  "stream": "live",
  "sequence": 42,
  "created_at": "…",
  "app_version": "0.19.0",
  "pos_schema_version": 32,
  "history": null,
  "records": [
    { "type": "payments", "id": "…", "version": 1, "deleted": false, "data": { … } }
  ]
}
```

- `pos_schema_version` es el número de esquema de AD-EL POS (`config/product.json`). Es informativo: la nube lo guarda por sucursal.

**Flujos (`stream`):**

- **`history`:** la **carga inicial** que el punto de venta manda al vincularse o al empezar una época nueva: todo lo que ya existía en su base, incluido el historial anterior (`legacy_*`).
- **`live`:** los cambios posteriores, en el orden en que ocurrieron.
- Cada flujo tiene **su propia secuencia**, que empieza en 1 para cada vinculación y cada época. Así, lo nuevo sigue llegando mientras se sube el historial.
- En `history`, el campo `history` es obligatorio: `{ "total_records": n, "sent_records": n, "complete": false }`. El último lote lleva `complete: true`. Con esto el portal mostrará «Cargando historial: 45 %».
- Cualquier tipo de registro puede ir en cualquiera de los dos flujos.

**Reglas de secuencia**, por vinculación, época y flujo. El contenido de un lote es el **SHA-256 del cuerpo ya descomprimido**:

| Llega | Respuesta |
| --- | --- |
| `sequence = última + 1` | Se guarda y se aplica. `200`, `duplicate: false`. |
| `sequence ≤ última`, mismo `batch_id` y mismo contenido | No se aplica otra vez. `200`, `duplicate: true` (la repetición no duplica nada). |
| `sequence ≤ última` con otro `batch_id` u otro contenido | `409 sequence_conflict` y alerta `sequence_conflict` («posible copia del equipo o máquina virtual restaurada»). |
| `sequence > última + 1` | `409 sequence_gap` con `details.expected_sequence`. |
| `batch_id` ya usado con otra secuencia | `409 batch_id_conflict`. |

Antes de las reglas de secuencia:

1. Si `cloud` está inactiva: `403 cloud_inactive`.
2. Las reglas de época de la sección 5.10.

**Respuesta `200`:**

```json
{ "stream": "live", "accepted_sequence": 42, "duplicate": false,
  "records": { "applied": 120, "unchanged": 3, "quarantined": 0 },
  "cloud": { … }, "data": { … }, "clock": { … }, "server_time": "…" }
```

**Registros:**

- `type`: uno de los tipos de las secciones 5.8 y 5.9.
- `id`: texto de 1 a 200 caracteres de `[A-Za-z0-9._:-]`, con la regla de cada tipo. Para las tablas con llave UUID es el UUID; para las de llave compuesta, sus partes unidas con `:`.
- `version`: entero de 1 a 2^53−1.
  - **Tipos que solo se agregan** (marcados «solo se agrega» en la tabla): siempre `1`.
  - **Tipos que cambian:** un entero que **crece** cada vez que el registro cambia. Se recomienda la posición en la tabla de salida del punto de venta (sección 9).
- La nube conserva, por sucursal, `type` e `id`:
  - una versión **mayor** reemplaza a la guardada;
  - una **igual** no cambia nada. Si el contenido difiere, se conserva el guardado y se crea la alerta `record_changed_same_version`;
  - una **menor** se ignora.
- `deleted: true` marca un registro borrado en el punto de venta; `data` puede omitirse. **Solo se admite en los tipos que cambian.** En un tipo que solo se agrega, el registro va a cuarentena.
- **Un registro de tipo conocido que no cumple su esquema** no rechaza el lote: va a **cuarentena** con el error, se crea una alerta y el estado lo reporta. Un **sobre** inválido sí rechaza el lote (`422 invalid_batch`). Así un registro defectuoso no detiene la sincronización.
- **Un `type` desconocido** se acepta y se guarda sin validar, marcado como desconocido. Así AD-EL POS puede agregar tipos antes que la nube.
- **Una columna desconocida** dentro de `data` se acepta y se guarda. Así AD-EL POS puede agregar columnas sin romper la sincronización. Las columnas **prohibidas** (sección 5.8) van a cuarentena, sin guardarse.
- Mínimo 1 registro y máximo 5000 por lote.

### 5.8 Tipos de registro: tablas de AD-EL POS

**Regla general:** cada tipo se llama como la tabla (sin `app.`). Su `data` trae las columnas de esa tabla **con los mismos nombres**, según el **anexo A de `docs/referencia/MODELO_DATOS_PARA_NUBE.md`**, convertidas con la tabla de la sección 5.1.

- «**Todas**» quiere decir todas las columnas del anexo A, salvo las prohibidas.
- Las columnas `NOT NULL` son obligatorias; las demás admiten `null`.
- **Escribe un JSON Schema por tipo**, generado a mano o con un script a partir del anexo A, y anota en el contrato de qué migración de AD-EL POS sale cada tipo (el esquema 31 del modelo).
- **Columnas prohibidas en cualquier tipo:** `password_hash`, `pin_hash`, `secret_hash`, y cualquier llave, token o secreto.

**Configuración** (cambia; `id` fijo):

| Tipo | `id` | Columnas |
| --- | --- | --- |
| `establishment` | `establishment` | `name`, `timezone`, `currency`, `phone`, `email`, `address`, `updated_at` |
| `inventory_settings` | `inventory_settings` | `operating_day_cutoff`, `revision`, `updated_at` |
| `payment_settings` | `payment_settings` | `tax_rate`, `shared_shifts`, `cash_limit_mxn`, `cash_limit_usd`, `refund_authorization_threshold`, `revision`, `updated_at` |
| `establishment_features` | `code` | `code`, `enabled`, `enabled_at`, `revision`, `updated_at` |

**Catálogos** (cambian; `id` = su UUID):

| Tipo | Columnas |
| --- | --- |
| `users` | **Solo** `id`, `username`, `display_name`, `short_name`, `role_id`, `active`, `created_at`, `updated_at` |
| `roles` | `id`, `code`, `name` |
| `devices` | **Solo** `id`, `name`, `kind`, `register_id`, `created_at`, `revoked_at` |
| `registers` | Todas |
| `restaurant_areas` | Todas |
| `restaurant_tables` | `id`, `area_id`, `name`, `seats`, `active`, `out_of_service`, `revision`, `updated_at` |
| `catalog_categories` | Todas, salvo `image_id`, `availability` y `color` |
| `catalog_products` | Todas, salvo `image_id` y `availability` |
| `catalog_variants` | Todas, salvo `availability` |
| `catalog_price_lists` | `id`, `name`, `active`, `is_default`, `revision`, `updated_at` |
| `payment_methods` | Todas |
| `discount_reasons`, `account_cancel_reasons`, `cash_expense_categories` | Todas |

**Operación:**

| Tipo | `id` | Columnas | Cambia |
| --- | --- | --- | --- |
| `restaurant_accounts` | `id` | **Todas**, incluidos `customer_name`, `phone`, `name` y `notes` | Cambia |
| `sales_recognitions` | `id` | Todas (con `sequence`) | Solo se agrega |
| `takeaway_deliveries` | `account_id` | Todas | Solo se agrega |
| `payments` | `id` | Todas (con `reference` y los campos de dólares) | Solo se agrega |
| `payment_refunds` | `id` | Todas (con `tax_breakdown`) | Solo se agrega |
| `account_adjustments` | `id` | Todas | Solo se agrega |
| `account_adjustment_voids` | `adjustment_id` | Todas | Solo se agrega |
| `payment_authorizations` | `id` | Todas | Solo se agrega |
| `account_cancellations` | `account_id` | Todas | Solo se agrega |
| `cash_shifts` | `id` | Todas | Cambia |
| `cash_movements` | `id` | Todas | Solo se agrega |
| `cash_operations` | `id` | Todas | Solo se agrega |
| `cash_shift_closures` | `shift_id` | Todas | Solo se agrega |
| `cash_closure_comments` | `id` | Todas | Solo se agrega |

**Inventario** (cambia):

| Tipo | `id` | Columnas |
| --- | --- | --- |
| `inventory_warehouses` | `id` | `id`, `name`, `description`, `active`, `is_default`, `revision`, `updated_at` |
| `inventory_units` | `id` | `id`, `code`, `name`, `dimension`, `factor`, `system`, `active`, `revision`, `updated_at` |
| `inventory_categories` | `id` | Todas |
| `inventory_items` | `id` | Todas |
| `inventory_stock` | `<item_id>:<warehouse_id>` | Todas |
| `inventory_stock_levels` | `<item_id>:<warehouse_id>` | Todas |

**Historial del sistema anterior** (solo se agrega; viaja en el flujo `history`):

| Tipo | `id` | Columnas |
| --- | --- | --- |
| `legacy_import_batches` | `id` | `id`, `status`, `timezone`, `format_version`, `backup_taken_at`, `started_at`, `completed_at`, `replaced_at`, `sales_first_at`, `sales_last_at`, `counts`, `has_differences`. **Este tipo sí cambia** (su `status`) |
| `legacy_sales`, `legacy_sale_lines`, `legacy_payments`, `legacy_cancellations`, `legacy_cash_shifts`, `legacy_cash_withdrawals` | `<batch_id>:<legacy_id>` | Todas |
| `legacy_line_complements`, `legacy_quantity_changes`, `legacy_discounts`, `legacy_cash_expenses` | `<batch_id>:<position>` | Todas |
| `legacy_sales_recognitions` | `<batch_id>:<sequence>` | Todas |

`legacy_price_history`, `legacy_id_map` y `legacy_import_runs` no se envían.

**Lo que nunca se envía** (MODELO §16.2): sesiones, intentos de acceso, permisos, emparejamiento, licencia, colas de impresión y cocina, documentos, auditoría interna, borradores (`restaurant_draft_items`), eventos (`restaurant_events`, `realtime_events`), `restaurant_operations` y los detalles internos de la captura (`restaurant_orders`, `restaurant_items`, `restaurant_item_versions`, `restaurant_item_units`, asignaciones). Lo que la nube necesita de ellos llega en los registros de la sección 5.9.

### 5.9 Registros que arma el punto de venta

Son los únicos que no copian una tabla. Su esquema lo define este contrato.

**`unit_cancellation`** (solo se agrega; `id` = el `id` de la unidad cancelada). Una por unidad cancelada, para el reporte «Productos cancelados» (MODELO §12.4). Hoy el motivo y el autor solo están en un evento.

| Campo | Qué es |
| --- | --- |
| `unit_id`, `account_id`, `account_folio` | La unidad y su cuenta al cancelarse |
| `product_id`, `product_name`, `product_code`, `variant_id`, `variant_name`, `category_id`, `category_name` | De la versión vigente de la unidad |
| `subtotal`, `discount`, `total` | Importes de la unidad (decimal, 2) |
| `cancelled_at` | Hora de la cancelación |
| `event_kind` | `item.cancelled`, `item.modified` o `account.cancelled` |
| `reason` | Motivo (texto) o `null` |
| `author_id`, `authorized_by`, `device_id` | Quién canceló, quién autorizó (o `null`) y en qué terminal |
| `released_to_kitchen` | Si ya se había liberado a cocina |

**`open_accounts`** (cambia; `id` siempre `"current"`). Foto de las cuentas abiertas, para «Mesas abiertas ahora».

| Campo | Qué es |
| --- | --- |
| `taken_at` | Hora de la foto |
| `accounts` | Lista: `account_id`, `folio`, `mode`, `origin`, `name`, `customer_name`, `phone`, `table_id`, `table_name`, `table_union_id`, `table_union_name`, `area_id`, `area_name`, `assigned_user_id`, `opened_at`, `reopened` (ya se había cerrado antes), `paid_not_delivered` (para llevar cobrado sin entregar), `units` (unidades activas), `total`, `paid` y `balance` (decimales, 2), calculados con las funciones de AD-EL POS |

**`ledger_checkpoint`** (solo se agrega; `id` = UUID del corte). Ver sección 5.11.

### 5.10 Épocas: restaurar un respaldo

AD-EL POS ya resolvió este problema en su catálogo con una **época** (MODELO §2.2): `md5(catalog_epoch.epoch ‖ OID de la base ‖ system_identifier del clúster)`. Cambia sola cuando se restaura la base, porque restaurar la crea de nuevo.

- **`data_epoch`:** texto de 1 a 128 caracteres de `[A-Za-z0-9._:-]` que el punto de venta calcula así (u otra fórmula con la misma propiedad, documentada en la guía de integración). Va en **cada lote**.
- La nube guarda, por vinculación, la **época vigente**. La primera época se acepta al primer lote.
- **Un lote con otra época:**
  - si esa época **no se ha visto** en la vinculación: pasa a ser la vigente, sus secuencias empiezan en 1 y se crea la alerta `data_restored` («Se restauró un respaldo en el restaurante»);
  - si es una **época anterior** a la vigente: `409 epoch_superseded` y alerta. Indica dos bases enviando a la vez (por ejemplo, una copia).
- **Después de restaurar**, el punto de venta vuelve a mandar su carga inicial (`history`) en la época nueva. Los UUID son los mismos, así que nada se duplica.
- **Marcado de lo que se perdió:** cada registro guarda la **última época que lo envió**.
  - Cuando el `history` de la época nueva llega con `complete: true`, los registros que la nube tiene pero que **no** llegaron en esa época quedan marcados como **«ya no está en el punto de venta»**.
  - **Se conservan siempre.** La nube crea la alerta `records_missing_after_restore` con cuántos hay por tipo.
  - Excepción: los tipos `legacy_*` no se marcan. El historial anterior no cambia al restaurar.
- **Para no volver a subir el historial anterior completo:** el estado (sección 5.12) informa qué lotes `legacy_import_batches` ya están completos en la nube. El punto de venta puede no reenviar las filas `legacy_*` de esos lotes.

### 5.11 Totales de control

**`ledger_checkpoint`** viaja en el flujo `live`, después de que la carga inicial de la época se confirmó completa.

```json
{ "taken_at": "…", "tables": [
    { "table": "sales_recognitions", "rows": 152340, "sums": { "net": "1234567.89", "tax": "98765.43" }, "max_sequence": 152340 },
    { "table": "payments", "rows": 48211, "sums": { "amount": "1301234.50", "tip": "45210.00" } },
    { "table": "payment_refunds", "rows": 120, "sums": { "amount": "3400.00" } },
    { "table": "cash_movements", "rows": 48330, "sums": { "net_amount": "1342000.50" } }
] }
```

- El punto de venta lo calcula **en la misma transacción** en que lo escribe en su tabla de salida. Así refleja exactamente lo enviado hasta ese punto.
- Al aplicarlo, la nube calcula lo mismo con sus registros de la época vigente y lo compara. Si algo no coincide, crea la alerta `control_mismatch` con el detalle.
- La guía de integración sugiere cada cuándo: por ejemplo, cada hora y al cerrar cada turno.
- Para el historial anterior, el último lote del `history` puede traer un corte de `legacy_sales_recognitions` y `legacy_payments`.

### 5.12 Estado

`GET /api/v1/status`. El objeto `data` se repite en las respuestas de vincular y de lotes:

```json
{ "link": { … }, "cloud": { … },
  "data": {
    "epoch": "…",
    "streams": {
      "live":    { "last_sequence": 42, "last_batch_at": "…" },
      "history": { "last_sequence": 10, "complete": false, "sent_records": 20000, "total_records": 1950000 }
    },
    "legacy_batches_complete": [ "uuid del lote" ],
    "quarantined_records": 0,
    "missing_after_restore": 0
  },
  "last_contact_at": "…", "clock": { … }, "server_time": "…" }
```

### 5.13 La hora

- `clock`: `{ "pos_time": "…", "server_time": "…", "skew_seconds": -12, "warning": false }`.
- `skew_seconds` es la hora del punto de venta menos la de la nube, en segundos enteros.
- `warning` es `true` si `|skew_seconds|` pasa del umbral (por omisión, 86 400 s).
- Con `warning: true`:
  - el punto de venta muestra «La fecha u hora de esta computadora está mal. Corrígela para que tus reportes en línea sean correctos.»;
  - la nube crea la alerta `clock_skew`, **una por vinculación y por día**.
- **Nunca se rechaza nada por la hora.** El contrato aclara que esta hora es solo un aviso y no sirve para la licencia: la «última hora confiable» del contrato de licencias no cambia con ella.

### 5.14 `fixtures/vectors.json`

Los genera `generate-fixtures/`, de forma **determinista**: si se ejecuta dos veces, el archivo sale idéntico. Usa:

- las **instalaciones de prueba del contrato de licencias** (`installation-fixture-a` y `installation-fixture-b`, con sus semillas públicas), para que las licencias de prueba de `third_party/` sean válidas para ellas;
- las llaves de firma de esos archivos como «llaves de confianza» de la nube en los casos;
- `challenge_id`, `nonce`, claves, épocas y horas fijos.

**Secciones mínimas:**

1. **`link_code_normalization`:** entradas en minúsculas, con espacios, con `O`, `I` y `L`, y también inválidas, cada una con su resultado.
2. **`link_proofs`:** el mensaje exacto, su hash, la firma esperada y el resultado de verificar.
3. **`request_signatures`:**
   - `GET /api/v1/status` sin cuerpo;
   - `POST` de un lote sin comprimir;
   - `POST` de un lote con gzip, con el cuerpo en base64url tal como viaja, porque gzip puede variar;
   - `PUT` de una licencia.
   - Cada caso trae el mensaje exacto y la firma.
4. **`signature_negative`:**
   - cuerpo alterado;
   - ruta alterada;
   - otro método;
   - `Content-Encoding` cambiado;
   - otro entorno;
   - otro host;
   - otro par;
   - firma de un desafío distinto;
   - **una prueba de posesión del contrato de licencias** (`ADELPOS-LIC-V1`) presentada como firma de la nube;
   - una firma de la nube presentada como prueba de licencias.
   - Todas deben fallar.
5. **`decimal_cases`:**
   - válidos: `"0"`, `"12.5"`, `"12.50"`, `"-3.25"`, `"0.0001"` en una columna de 4 decimales;
   - inválidos: `"1e3"`, `"+1"`, `"01"`, `"1."`, `".5"`, un número JSON en lugar de texto, más decimales que la columna.
6. **`batch_envelopes`:** válidos e inválidos (campo faltante, `stream` desconocido, `history` faltante en `history`, sin `data_epoch`, 0 y 5001 registros, `version` 0, `id` con caracteres prohibidos), con el resultado esperado.
7. **`record_cases`:**
   - **un ejemplo válido de cada tipo** de las secciones 5.8 y 5.9, con valores coherentes;
   - registros a cuarentena: columna obligatoria faltante, decimal inválido, columna prohibida (`password_hash` en `users`), `deleted` en un tipo que solo se agrega;
   - un tipo desconocido aceptado;
   - una columna desconocida aceptada.
8. **`sequence_scenarios`:** pasos con la respuesta esperada: en orden, repetido idéntico, repetido con otro contenido (conflicto), hueco, `batch_id` reutilizado, y los dos flujos intercalados.
9. **`version_scenarios`:** versión mayor, igual, igual con otro contenido (alerta), menor y borrado.
10. **`epoch_scenarios`:**
    - primera época;
    - época nueva (secuencias desde 1, alerta);
    - época anterior (`epoch_superseded`);
    - restauración completa: carga inicial nueva con un registro menos, que queda marcado como «ya no está en el punto de venta» y se conserva;
    - el historial anterior no se marca.
11. **`checkpoint_scenarios`:** un corte que cuadra y uno que no (alerta).
12. **`link_scenarios`**, con su `now` (la hora de la nube):
    - una licencia `cloud-by-plan` vinculada y activa;
    - `without-features`: vinculada, pero los lotes dan `cloud_inactive`;
    - una licencia de otra instalación: `license_invalid`;
    - un `license_id` distinto al de la sucursal: `license_not_assigned`;
    - el par ya vinculado en otra sucursal;
    - la misma vinculación repetida;
    - clave usada o vencida;
    - una **transferencia**, con las licencias `self-service-transfer-*` y las dos instalaciones: la computadora nueva reemplaza a la anterior, y la anterior recibe `installation_unlinked` con `replaced`;
    - una revisión menor entregada con `PUT /license`: rechazada;
    - el cierre `revoked` entregado: `cloud` inactiva (`license_revoked`).
13. **`clock_cases`:** diferencias de 0, de 23 h 59 min 59 s, de 24 h + 1 s y negativas, con su `warning`.

`reference/` trae pruebas (`go test`) que verifican todas las secciones que no necesitan servidor (1 a 7 y 13). Las demás las prueba el servicio (sección 6.8).

---

## 6. El servicio

### 6.1 Binario y subcomandos

- `adelcloud api`: el servidor HTTP. Escucha solo en `127.0.0.1` y Nginx le pasa el tráfico.
- `adelcloud migrate`: aplica las migraciones (con el usuario dueño de la base).
- `adelcloud admin …`: los comandos de la sección 6.6.
- `adelcloud maintenance`: tarea diaria. Borra desafíos vencidos, borra los lotes originales más viejos que la retención y cierra claves vencidas.
- `GET /api/health`: `{"status":"ok","environment":"test"}`, sin datos de la base.

### 6.2 Configuración

Por variables de entorno, documentadas en `deploy/config/test.env.example`, sin secretos reales:

| Variable | Qué es |
| --- | --- |
| `ADELCLOUD_ENVIRONMENT` | `test` o `production` |
| `ADELCLOUD_PUBLIC_HOST` | `cloud.sicrat.com` |
| `ADELCLOUD_LISTEN` | `127.0.0.1:8710` |
| `ADELCLOUD_DATABASE_URL` | Conexión del usuario de la aplicación |
| `ADELCLOUD_DATABASE_OWNER_URL` | Conexión del usuario dueño (para migraciones y administración) |
| `ADELCLOUD_LICENSE_KEYS_FILE` | Exportación de llaves públicas del servidor de licencias (`INTEGRACION_CLOUD.md` §2) |
| `ADELCLOUD_TRUSTED_PROXIES` | `127.0.0.1`: solo de ahí se acepta `X-Forwarded-For` |
| `ADELCLOUD_LINK_CODE_TTL_HOURS` | 24 |
| `ADELCLOUD_CLOCK_WARNING_HOURS` | 24 |
| `ADELCLOUD_RELINK_MIN_INTERVAL_HOURS` | 0 (apagado) |
| `ADELCLOUD_RAW_BATCH_RETENTION_DAYS` | 30 |

**Al arrancar, el servicio se niega a iniciar si:**

- el `environment` del archivo de llaves no es `ADELCLOUD_ENVIRONMENT`;
- `ADELCLOUD_ENVIRONMENT=production` y hay alguna llave de los archivos de prueba;
- `ADELCLOUD_PUBLIC_HOST` no es `localhost` ni `127.0.0.1` (con o sin puerto) y hay alguna llave de los archivos de prueba. Así la nube de `cloud.sicrat.com` solo confía en las llaves `test` reales de `licensing.sicrat.com`.

### 6.3 Base de datos

**Esquemas:** `core` (cuentas, sucursales, vinculaciones, claves, desafíos, licencias), `ingest` (lotes, épocas y secuencias), `facts` (registros, cuarentena y cortes de control), `ops` (alertas y auditoría).

**Usuarios** (los crea el propietario con la guía):

- `adelcloud_test_owner`: dueño de los esquemas. Migraciones y administración.
- `adelcloud_test_app`: solo `SELECT`, `INSERT`, `UPDATE` y `DELETE` en lo que necesita la API. No es dueño de nada.

**Seguridad por renglón (RLS)** desde el principio:

- `ENABLE` y `FORCE ROW LEVEL SECURITY` en toda tabla con `account_id`;
- la política compara con `current_setting('app.account_id')`;
- la API, después de identificar la vinculación, abre la transacción con `SET LOCAL app.account_id`;
- una prueba demuestra que, con otra cuenta en `app.account_id`, no se ve ni se modifica nada ajeno.

**Lo que hay que guardar:**

- cuentas y sucursales (con `license_id`);
- claves de conexión (solo el hash);
- desafíos;
- vinculaciones (con el par, las fechas, el motivo del cierre, la última comunicación, la última diferencia de hora, la época vigente y `pos_schema_version`);
- épocas por vinculación;
- licencias por `license_id` (el JWS original, la revisión, su SHA-256 y el estado de `cloud` evaluado);
- secuencias por vinculación, época y flujo;
- lotes originales (comprimidos, con su `batch_id`, época, secuencia, hash y fecha);
- **`facts.records`:**
  - llave `(branch_id, type, record_id)`, con `account_id`, `version`, `deleted` y `data jsonb`;
  - `first_epoch`, `last_epoch` y `missing_in_pos` (sección 5.10);
  - el `batch_id` que lo dejó así, y las fechas.
  - En esta etapa los registros se guardan así, validados contra su esquema. **Las tablas tipadas** para las consultas de reportes (una por tipo, con las mismas columnas que AD-EL POS) **se crean en la etapa de reportes**, a partir de `facts.records`.
- `facts.quarantine`, `facts.checkpoints`;
- `ops.alerts`: tipo, sucursal, detalle, fecha y si ya se atendió;
- `ops.audit`: toda acción de administración.

**Transacciones:** guardar el lote, aplicar sus registros y avanzar la secuencia ocurren en **una sola transacción**. Si algo falla, no queda nada a medias, y el punto de venta puede reintentar el mismo lote.

### 6.4 Límites

- Cuerpo tal como viaja: máximo **4 MiB** en lotes y **64 KiB** en lo demás.
- Lote descomprimido: máximo **32 MiB**. Se descomprime con un lector limitado: protección contra bombas de descompresión.
- 5000 registros por lote.
- Tiempos de espera del servidor HTTP configurados: lectura, escritura e inactividad.

### 6.5 Límites de peticiones

En memoria, por IP real (`X-Forwarded-For` solo desde los proxies de confianza) y por par:

- desafíos: 60 por minuto por IP;
- vinculaciones: 10 por hora por IP, y 5 intentos fallidos por hora por IP;
- peticiones firmadas: 120 por minuto por par. La carga inicial necesita cientos de lotes, así que este límite debe dejarla avanzar sin pausas largas.

Al pasarse: `429 rate_limited` con `Retry-After`.

### 6.6 Comandos de administración

Sustituyen al panel en esta etapa. En español, con salida legible, y cada uno queda en `ops.audit`. **Las horas se muestran en la zona horaria de la sucursal** (la de su último `establishment`), indicando la zona; si todavía no hay ninguna, en UTC, diciéndolo.

```
adelcloud admin cuenta-crear     --nombre "Restaurante X" --correo dueno@ejemplo.com
adelcloud admin cuenta-suspender --cuenta <id>
adelcloud admin cuenta-reactivar --cuenta <id>
adelcloud admin sucursal-crear   --cuenta <id> --nombre "Centro" --licencia <license_id>
adelcloud admin sucursal-licencia --sucursal <id> --licencia <license_id>
adelcloud admin clave-generar    --sucursal <id>        (muestra la clave una sola vez)
adelcloud admin desvincular      --sucursal <id>        (motivo by_admin)
adelcloud admin listar                                  (cuentas, sucursales, vinculaciones, estado de cloud, época, última comunicación, secuencias, avance del historial)
adelcloud admin alertas          [--todas] [--atender <id>]
adelcloud admin cuarentena       --sucursal <id>
adelcloud admin registros        --sucursal <id> [--tipo <tipo>]   (conteo por tipo, incluidos los «ya no está en el punto de venta»)
```

`desvincular` con motivo `by_owner` lo usará el portal en una etapa posterior. Dejar el motivo listo.

### 6.7 Clúster local de pruebas

**No uses ningún clúster ni base de AD-EL POS.**

`scripts/dev-db.sh` crea, con el PostgreSQL 18 de Homebrew (`postgresql@18`) y **sin `sudo`**:

- un clúster propio en `./.local/pgdata` (con `initdb`), escuchando solo en `127.0.0.1`, en el puerto **55710**;
- las bases `adelcloud_dev` y `adelcloud_test`, con los dos usuarios.

El script también lo arranca y lo detiene. `.local/` va en `.gitignore`. Si `postgresql@18` no está instalado, intenta `brew install postgresql@18`. **Si pide contraseña de administrador, detente y avisa.**

Go: usa Go 1.27. Si no está instalado, instálalo con Homebrew, o con el método que use AD-EL POS si es evidente. **Si pide contraseña, detente y avisa.**

### 6.8 Pruebas

- **Unitarias** en cada paquete.
- **De integración**, contra el clúster local (`ADELCLOUD_TEST_DATABASE_URL`):
  - con la API levantada en la prueba (`httptest`), un **reloj inyectado** y las llaves de los archivos de prueba;
  - ejecutan **todos** los escenarios de `vectors.json` que necesitan servidor (secciones 7 a 12) por HTTP y comparan estados, códigos y respuestas.
- **RLS:** la prueba de la sección 6.3.
- **Concurrencia:**
  - dos peticiones con el mismo desafío: solo una pasa;
  - dos lotes con la misma secuencia al mismo tiempo: uno se aplica y el otro sale `duplicate` o `sequence_conflict`, sin duplicar registros.
- **Volumen:** una carga inicial de 400 lotes de 5000 registros (unos 2 millones, como el historial del primer restaurante) contra la base local. Mide el tiempo y anótalo en `AVANCE.md`. Si es lento, optimiza la inserción (por ejemplo, `COPY` a una tabla temporal y un solo `INSERT … ON CONFLICT`).

---

## 7. Simulador de punto de venta (`tools/pos-simulator`)

Una herramienta de línea de comandos que se comporta como AD-EL POS, para probar la nube sin el punto de venta real. En español:

```
pos-simulator identidad crear  --carpeta ./sim-a                (server_id + llave Ed25519)
pos-simulator identidad fixture --nombre installation-fixture-a --carpeta ./sim-a
pos-simulator licencia-dev     --carpeta ./sim-a --cloud-dias 30 [--sin-cloud]
pos-simulator licreq           --carpeta ./sim-a --codigo-comercial XXXX   (genera .licreq, contrato de licencias §9.1)
pos-simulator licencia-importar --carpeta ./sim-a --archivo respuesta.lic
pos-simulator vincular         --carpeta ./sim-a --url https://… --clave CLD-…
pos-simulator historial        --carpeta ./sim-a --cuentas 2000 --legacy-ventas 20000 --por-lote 5000
pos-simulator operar           --carpeta ./sim-a --cuentas 50 [--gzip]   (un rato de operación: abrir, cobrar, cerrar, cancelar)
pos-simulator corte-control    --carpeta ./sim-a
pos-simulator estado           --carpeta ./sim-a
pos-simulator licencia-entregar --carpeta ./sim-a
pos-simulator desvincular      --carpeta ./sim-a
pos-simulator sin-internet     --carpeta ./sim-a --lotes 10    (acumula y después envía en orden)
pos-simulator restaurar        --carpeta ./sim-a --perder 5    (época nueva; pierde las últimas 5 cuentas y reenvía la carga inicial)
pos-simulator copia            --carpeta ./sim-a               (reenvía una secuencia ya enviada con otro contenido, misma época)
pos-simulator reloj            --desfase 48h                   (firma con la hora corrida)
```

- **`licencia-dev`** firma una licencia nueva **con la semilla pública** de la llave de prueba `adelpos-test-fixture-a`, con fechas actuales. Solo funciona contra una nube local, que es la única que confía en esas llaves (sección 6.2).
- **`licreq` y `licencia-importar`** sirven para el entorno `test` real:
  1. el simulador genera la solicitud `.licreq`;
  2. el propietario la aprueba en el panel de `licensing.sicrat.com` y descarga el `.lic`;
  3. el simulador lo importa y ya puede vincularse a `cloud.sicrat.com`.
- **Los datos son inventados pero coherentes con las reglas de AD-EL POS** (MODELO §4, §6 y §9):
  - catálogos, usuarios con rol `waiter`, áreas y mesas, una unión de mesas;
  - turnos y cajas;
  - cuentas de salón y para llevar, con nombre y teléfono de cliente en algunas;
  - renglones de `sales_recognitions` que cumplen `net = gross − promotion − discount − courtesy + charge` y `base + tax = net`, con IVA incluido al 16 %;
  - pagos (uno mixto y uno con propina), un movimiento de caja por pago y un cierre de turno con su diferencia;
  - un descuento, una cortesía, una cuenta cancelada y unidades canceladas (`unit_cancellation`);
  - un pedido para llevar cobrado sin entregar en `open_accounts`;
  - inventario con un insumo bajo el mínimo;
  - historial anterior: un lote `legacy_import_batches` con sus ventas, renglones, pagos y renglones del libro, con importes de 4 decimales;
  - cortes de control que **cuadran** con lo enviado.
- El simulador guarda su estado en su carpeta: base simulada, tabla de salida, época, secuencias y licencia.

**`scripts/e2e-local.sh`** arranca el clúster local, levanta la API con las llaves de prueba y luego:

1. crea una cuenta y una sucursal;
2. genera una clave;
3. vincula con el simulador;
4. sube la carga inicial y opera un rato;
5. manda un corte de control que cuadra;
6. prueba la repetición, la copia, la restauración (con registros marcados), la desvinculación y la transferencia a una segunda identidad;
7. imprime un resumen. Debe terminar sin errores.

---

## 8. Guía de instalación del entorno `test` (`docs/DEPLOY_TEST_UBUNTU_24_04.md`)

**La ejecuta el propietario. Tú no tocas el VPS.** Sigue el estilo de `DEPLOY_UBUNTU_24_04.md` del servidor de licencias: pasos numerados, comandos completos y «Debes ver:» después de cada uno.

1. **Comprobaciones previas:**
   - `uname -m`, para saber si compilar para `amd64` o `arm64`;
   - la memoria y el disco libres;
   - `timedatectl` con NTP activo (la nube decide con su propia hora);
   - que no haya otro PostgreSQL usando el puerto 5432.
2. **DNS:** registro `A` de `cloud.sicrat.com` hacia el VPS.
3. **PostgreSQL 18 desde el repositorio oficial (PGDG):**
   - agregar el repositorio con el método oficial de postgresql.org para Ubuntu 24.04 (`noble`), comprobando la llave;
   - `apt install postgresql-18`;
   - ajustes de memoria prudentes para compartir el VPS con AIDEX, MySQL y el servidor de licencias (`shared_buffers` ≈ 512 MB, `work_mem` moderado), en un archivo de `conf.d`;
   - que escuche solo en local;
   - crear la base `adelcloud_test` con sus dos usuarios y contraseñas generadas por el propietario.
4. **Usuario del sistema y carpetas**, siguiendo la convención de `/srv/adelpos-license`:
   - `/srv/adelpos-cloud/test/bin`;
   - `/srv/adelpos-cloud/test/shared/config.env` (0600);
   - `/srv/adelpos-cloud/test/shared/license-keys-test.json`;
   - `/srv/adelpos-cloud/test/backup` (root, 0700).
5. **Compilar en la Mac** con Go 1.27 para Linux y copiar el binario. Incluir el comando exacto y cómo comprobar su SHA-256 en los dos lados.
6. **Llaves públicas:** exportarlas desde el servidor de licencias con el comando de `INTEGRACION_CLOUD.md` §2 y copiarlas a la carpeta de la nube. Comprobar que dicen `"environment": "test"`.
7. **Migraciones:** `adelcloud migrate`.
8. **systemd:**
   - `adelcloud-test-api.service`, con usuario propio y protecciones (`NoNewPrivileges`, `ProtectSystem=strict`, `PrivateTmp` y las demás que apliquen);
   - `adelcloud-test-maintenance.service` y su `.timer` diario;
   - `adelcloud-test-backup.service` y su `.timer` diario.
9. **Nginx:**
   - sitio `cloud.sicrat.com`;
   - `/api/` hacia `127.0.0.1:8710`, con `client_max_body_size 5m`, `X-Forwarded-For` y tiempos de espera;
   - `/` con una página sencilla: «ADEL POS Cloud — entorno de pruebas».
10. **Certificado** con Certbot, como lo hacen AIDEX y el servidor de licencias.
11. **Respaldo diario:**
    - `pg_dump` en formato personalizado a `/srv/adelpos-cloud/test/backup`, conservando 14 días;
    - aviso claro de que **los requisitos piden copia fuera del VPS**, pendiente de decidir dónde;
    - cómo restaurar un respaldo para probarlo.
12. **Prueba final:**
    - `curl https://cloud.sicrat.com/api/health`;
    - con el simulador: `licreq` → aprobar en `licensing.sicrat.com` → `licencia-importar` → `admin cuenta-crear` → `sucursal-crear` → `clave-generar` → `vincular` → `historial` → `operar` → `estado`.
13. **Actualizar a una versión nueva**, y cómo **volver atrás**.

---

## 9. Guía de integración para AD-EL POS (`docs/INTEGRACION_ADEL_POS.md`)

Para la etapa de AD-EL POS. No sustituye al contrato. Usa los nombres reales de AD-EL POS que vienen en el modelo. Debe cubrir:

1. **Configuración › ADEL POS Cloud:**
   - dirección (por omisión `https://cloud.sicrat.com`);
   - pegar la clave;
   - estado, última sincronización, avance del historial, avisos de hora y los mensajes de cada error.
2. **Solo el servidor principal envía**, en segundo plano, cada 5 minutos, sin afectar la operación.
3. **Firmar:** hace falta una función nueva que pase por `licensing.(*Manager).signingIdentity()` (MODELO §13.2). Así una instalación copiada o sin huella comprobada no puede firmar.
4. **La tabla de salida** (MODELO §16.1 lo pide):
   - una tabla nueva en AD-EL POS, escrita **en la misma transacción** de cada operación;
   - con una **posición** asignada bajo el mismo lock que ya ordena las escrituras de cobros y del restaurante (`7820148305`), como el libro de ventas, para que siga el orden de confirmación;
   - qué escribe cada operación: el registro completo del tipo que cambió, con su `version` = esa posición;
   - por qué no sirven `created_at` ni `updated_at` como cursor (MODELO §16.1);
   - qué hacer con `restaurant_item_units`, que se modifica sin marca: la nube no la recibe, pero sus efectos llegan en `sales_recognitions`, `unit_cancellation` y `open_accounts`;
   - el catálogo puede usar `catalog_change_log`.
5. **La carga inicial (`history`):**
   - tomar en una transacción `REPEATABLE READ` la posición actual de la tabla de salida y todo lo existente;
   - mandar todo como `history`;
   - `live` sigue desde esa posición.
6. **Época:** cómo calcular `data_epoch` (con la fórmula de `catalog_epoch`) y qué hacer cuando cambia: reiniciar secuencias y volver a mandar la carga inicial, sin las `legacy_*` de los lotes que la nube ya tiene completos.
7. **El orden de los flujos:** `live` tiene prioridad y `history` avanza entre envíos.
8. **El lote se firma al enviar** y nunca se borra de la cola hasta recibir `200`.
9. Cómo reaccionar a cada código de error (la tabla de la sección 5.5).
10. Entregar la licencia (`PUT /license`) cada vez que llegue una revisión nueva.
11. **Cortes de control:** cuándo y cómo calcularlos (sección 5.11).
12. **`unit_cancellation` y `open_accounts`:** de dónde sale cada campo en AD-EL POS (eventos, unidades, `kitchen_unit_releases`, las funciones de saldo).
13. **Transferencia de licencia:** la computadora nueva se vincula con una clave nueva y reemplaza a la anterior. Como restaurar el respaldo crea una época nueva, reenvía la carga inicial sin duplicar nada.
14. **Qué no se envía nunca.**
15. Cómo probar contra la nube local y contra `cloud.sicrat.com` con licencias de prueba.

---

## 10. Seguridad y privacidad (`docs/SECURITY.md`)

Explica, con el motivo de cada una:

- **Las amenazas consideradas:**
  - clave robada;
  - repetición de peticiones;
  - firma reutilizada entre sistemas o entornos;
  - copia del equipo o máquina virtual restaurada;
  - respaldo restaurado;
  - licencia ajena;
  - una cuenta que ve datos de otra;
  - bombas de descompresión;
  - abuso de peticiones.
- **Cómo se mitiga cada una.**
- **Las limitaciones aceptadas:**
  - el retiro anticipado de `cloud`;
  - que con la llave privada robada de una instalación se pueden mandar datos falsos a **su** sucursal (se mitiga desvinculando);
  - que la hora del punto de venta solo genera avisos.
- **Privacidad:**
  - la nube guarda datos personales de clientes (nombre, teléfono, notas) y de empleados (nombres de usuario);
  - **el aviso de privacidad del servicio debe mencionarlos** (decisión pendiente del propietario);
  - en las etapas del portal habrá que decidir qué usuarios pueden verlos.

---

## 11. Cuándo está terminada la etapa

- [ ] `gofmt -l .` no lista nada; `go vet ./...` sin advertencias.
- [ ] `go test ./...` pasa, con las pruebas de integración contra el clúster local de PostgreSQL 18.
- [ ] `cd contracts/v1/reference && go test ./...` pasa.
- [ ] Regenerar `vectors.json` dos veces da exactamente el mismo archivo.
- [ ] `openapi.yaml` es OpenAPI 3.1 válido y sus ejemplos cumplen los esquemas. Usa un validador de npm con `npx` y anota cuál.
- [ ] Hay un JSON Schema por cada tipo de las secciones 5.8 y 5.9, y cada uno coincide con las columnas del anexo A del modelo. Escribe una prueba que lo compruebe contra una lista de columnas extraída del anexo.
- [ ] `internal/licensing` da los mismos resultados que el verificador original en todos sus vectores.
- [ ] `scripts/e2e-local.sh` termina sin errores.
- [ ] La prueba de volumen está hecha y anotada.
- [ ] No hay secretos en el repositorio: busca llaves privadas, contraseñas y `.env` reales.
- [ ] Existen y están completos: `README.md`, `AVANCE.md`, `docs/ARQUITECTURA.md`, `docs/DECISIONS.md`, `docs/SECURITY.md`, `docs/DEPLOY_TEST_UBUNTU_24_04.md`, `docs/INTEGRACION_ADEL_POS.md`, `contracts/v1/README.md` y `contracts/v1/CONTRATO_NUBE_ADEL_POS.md`.
- [ ] El código cumple la sección 0.2: legible y comentado en español.

## 12. Al terminar, entrégale al propietario

1. Un resumen corto de lo hecho y de cualquier decisión que tomaste por tu cuenta (está en `DECISIONS.md`).
2. El mensaje de commit propuesto y la etiqueta a crear: **`v1.0.0-rc.1`**.
3. Los pasos que le tocan a él: DNS, la guía de instalación y la prueba final con el simulador.
4. **Las preguntas para la conversación de AD-EL POS** antes de cerrar el contrato `v1.0.0`, entre ellas:
   - si la tabla de salida con el lock `7820148305` es viable;
   - si la fórmula de época sirve tal cual;
   - si puede calcular `unit_cancellation` y `open_accounts` con lo que ya tiene;
   - si alguna columna de la sección 5.8 cambió después del esquema 31.
