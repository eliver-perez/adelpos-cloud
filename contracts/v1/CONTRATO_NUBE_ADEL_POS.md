# Contrato v1 entre AD-EL POS y ADEL POS Cloud

**Versión `1.1.1`.** Etiqueta del repositorio: `v1.1.1`.

A la `1.0.0` solo le **agrega** la conexión automática (sección 5 bis), con las reglas de la sección 17.1: nada de
lo que ya existía cambia, y un punto de venta hecho para la `1.0.0` sigue funcionando igual sin tocar nada. La
conexión automática llegó en la `1.1.0`, que tuvo una candidata que AD-EL POS revisó contra su código (sección
17.4); la `1.1.1` le agrega el identificador de la sucursal, para confirmar el destino (sección 17.5). Lo que cambió
de una versión a otra está, cambio por cambio, en [`CAMBIOS.md`](CAMBIOS.md).

Este documento es el contrato. Si otro archivo de esta carpeta (el OpenAPI, un esquema, el código de referencia o
un vector de prueba) dice algo distinto, **manda este documento**.

---

## 1. Qué es este contrato

ADEL POS Cloud («la nube») recibe los datos de los restaurantes que usan AD-EL POS («el punto de venta») para sus
reportes en línea. Este contrato define, completo:

- cómo se **vincula** una instalación de AD-EL POS con una sucursal de la nube: con una clave de conexión o, si la
  sucursal ya está creada con su licencia, en automático;
- cómo **firma** cada petición, sin llaves ni secretos nuevos;
- cómo **envía sus datos** en lotes, sin duplicar ni perder nada, aunque se corte la conexión, se repita un
  envío o se restaure un respaldo;
- qué **responde** la nube en cada caso y qué debe hacer el punto de venta con cada respuesta.

AD-EL POS copia esta carpeta (`contracts/v1/`) **sin cambios**. Todo lo necesario para implementar el lado del
punto de venta está en ella.

El contrato dice **qué** viaja y qué responde la nube. **Cómo** conviene implementarlo en AD-EL POS (la tabla de
salida, la carga inicial por partes, el trabajo de envío) está en la guía de integración,
`docs/INTEGRACION_ADEL_POS.md`, en el repositorio de ADEL POS Cloud. La guía no es parte del contrato: si difieren,
manda este documento.

### 1.1 Palabras que usa este contrato

| Palabra | Qué es |
| --- | --- |
| **Instalación** | Una copia de AD-EL POS instalada en una computadora: el servidor principal de un restaurante. |
| **Par** | Lo que identifica a una instalación: su `server_id` y su `installation_public_key`, los mismos del contrato de licencias. Siempre se comprueban los dos juntos. |
| **Cuenta** | Un cliente de ADEL POS Cloud: una empresa con una o varias sucursales. |
| **Sucursal** | Un restaurante dentro de una cuenta. El propietario de AD-EL POS registra en cada sucursal el `license_id` de su licencia. |
| **Clave de conexión** | El texto `CLD-XXXX-XXXX-XXXX` que se captura una sola vez en el punto de venta para vincularlo con una sucursal. |
| **Conexión automática** | Vincular sin clave de conexión: la nube encuentra la sucursal por el `license_id` de la licencia que presenta la instalación (sección 5 bis). |
| **Solicitud de reemplazo** | Lo que guarda la nube cuando la conexión automática encuentra la sucursal conectada desde otra computadora. El propietario de AD-EL POS la aprueba o la rechaza (sección 5 bis.8). |
| **Vinculación** | La relación entre un par y una sucursal. Una sucursal tiene una sola vinculación activa, y un par también. |
| **Lote** | Un envío: un grupo de 1 a 5000 registros con su sobre. |
| **Registro** | Un renglón de una tabla de AD-EL POS (o uno de los tres que arma el punto de venta), con su tipo, su identificador y su versión. |
| **Flujo** | `history` (la carga inicial) o `live` (los cambios posteriores). Cada uno lleva su propia secuencia. |
| **Época** | Un texto que identifica a la base de datos del punto de venta. Cambia cuando esa base se restaura de un respaldo, y cuando el punto de venta empieza una época nueva a propósito. |
| **Corte de control** | Un registro con conteos y sumas de las tablas principales, para comprobar que la nube tiene lo mismo que el punto de venta. |
| **Instantánea** | Lo que una transacción de PostgreSQL ve de la base en un momento: todo lo confirmado hasta ahí, y nada de lo posterior. El punto de venta arma cada envío leyendo en una sola instantánea. |

### 1.2 El recorrido completo

1. El propietario de AD-EL POS crea en la nube la cuenta y la sucursal, y registra en la sucursal el `license_id`
   de la licencia de ese restaurante.
2. La nube genera una **clave de conexión** para la sucursal. Vale una sola vez y vence en 24 horas.
3. En el punto de venta se captura la clave, en la pantalla «Reportes en línea». La instalación comprueba que la
   nube sea de su mismo entorno (sección 3.2), pide un **desafío** (sección 4) y se **vincula** (sección 5),
   presentando su licencia y una firma que prueba que tiene la llave privada del par.

   **O, sin clave:** si la licencia trae la función `cloud` y la sucursal ya tiene registrado su `license_id`, la
   instalación puede vincularse con la **conexión automática** (sección 5 bis): consulta primero qué pasaría y,
   cuando una persona acepta el aviso en la pantalla, se vincula. Los pasos 1 y 2 se reducen al 1.
4. Desde ese momento la instalación manda **lotes** (sección 8): su carga inicial por el flujo `history` y, al
   mismo tiempo, los cambios nuevos por el flujo `live`. Antes de cada petición pide un desafío y firma
   (sección 6).
5. Cada vez que la instalación recibe una licencia nueva, se la **entrega** a la nube (sección 15). La nube decide
   si acepta envíos solo con esa licencia firmada y con su propia hora.
6. Una vez al día la instalación manda un **corte de control** (sección 12), y puede consultar el **estado**
   (sección 13).
7. Si en el restaurante se **restaura un respaldo**, la época cambia sola y la instalación vuelve a mandar su carga
   inicial (sección 11). La nube no duplica nada y conserva, marcado, lo que el restaurante perdió.

### 1.3 Relación con el contrato de licencias

Este contrato se apoya en el **contrato de licencias de AD-EL POS, versión 1.1.1** (el SHA-256 de
`CONTRATO_LICENCIAS_ADEL_POS.md` es `4c9ca4f6fea4e35c2c09549d6772a9c3e807aa8a778e47a921faeedad4459ef0`):

- la identidad de la instalación (el par) es la de su sección 2;
- la licencia que viaja en `license_jws` es la que define ese contrato, y la nube la verifica con sus reglas
  (secciones 10 y 10.1);
- la función `cloud` se evalúa con su regla de «función activa» (sección 4.1).

Este contrato **no cambia nada** del contrato de licencias. Una firma hecha para la nube no sirve ante el servidor
de licencias, y al revés (sección 3.4).

### 1.4 Cómo leer los ejemplos

- En los ejemplos, `…` significa «aquí va un valor» y no forma parte de JSON.
- Los ejemplos completos usan las instalaciones de prueba del contrato de licencias (`installation-fixture-a` y
  `installation-fixture-b`), cuyas semillas son públicas. Todos están en `fixtures/vectors.json` con su resultado.
- «Debe» indica una regla obligatoria. «Puede» indica algo permitido y opcional.

---

## 2. Formatos

### 2.1 Transporte

- **HTTPS siempre**, con certificado válido. El punto de venta no acepta certificados inválidos. La única
  excepción es una nube local de pruebas (`http://localhost:8710`), que solo existe en el entorno `test`.
- **Dirección base:** `https://cloud.sicrat.com/api/v1`. Es configurable en AD-EL POS.
- Los cuerpos son **JSON en UTF-8**, con `Content-Type: application/json`.
- Todas las respuestas de la nube, también las de error, son JSON, con
  `Content-Type: application/json; charset=utf-8` y `Cache-Control: no-store`.
- Los nombres de los campos distinguen mayúsculas de minúsculas.
- **Campos desconocidos:** la nube ignora los campos que no conoce en las peticiones, y el punto de venta debe
  ignorar los que no conozca en las respuestas. Así una versión 1.x posterior puede agregar campos opcionales sin
  romper nada (sección 17).

### 2.2 Textos con formato

| Dato | Formato |
| --- | --- |
| Llaves, firmas y desafíos (`nonce`) | **Base64url sin relleno y canónico** (RFC 4648, sección 5, sin `=`). Canónico quiere decir que, al decodificar y volver a codificar, sale exactamente el mismo texto. Si no lo es, se rechaza. |
| Llave pública (`installation_public_key`) | Base64url de exactamente 32 bytes (43 caracteres). |
| Firma (`proof`, `X-AdelPOS-Signature`) | Base64url de exactamente 64 bytes (86 caracteres). |
| `nonce` | Base64url de exactamente 32 bytes (43 caracteres). |
| Hashes | SHA-256 en **hexadecimal en minúsculas** (64 caracteres). |
| UUID | En **minúsculas**, con guiones (`8-4-4-4-12`). El `server_id` es además un UUID versión 4. |
| Instantes | **RFC 3339, en UTC, terminado en `Z`**, con `T` y `Z` en mayúsculas y de 0 a 9 decimales en los segundos: `2026-12-01T18:00:00Z`, `2026-12-01T18:00:00.123456Z`. No se admite ningún otro desplazamiento (`-06:00`, `+00:00`), ni fechas que no existen, ni el segundo 60. La nube escribe los suyos siempre con seis decimales. |
| Enteros | Número JSON **sin punto decimal ni exponente** (`42`, no `42.0` ni `4.2e1`), entre −(2^53 − 1) y 2^53 − 1. |

### 2.3 Texto decimal exacto

Los importes y las cantidades viajan como **texto**, nunca como número JSON, para que ningún programa los convierta
a punto flotante.

- Forma: `-?[0-9]+(\.[0-9]{1,s})?`, donde `s` es la escala de la columna.
- Sin exponente, sin `+`, sin espacios y sin separadores de miles.
- Sin ceros a la izquierda en la parte entera, salvo el propio `0`.
- Si lleva punto, lleva al menos un decimal y como máximo `s`.
- En una columna `numeric(p,s)`, la parte entera tiene como máximo `p − s` dígitos.
- `"12.5"` y `"12.50"` valen lo mismo. La nube guarda la forma completa (`"12.50"` en una columna de 2 decimales),
  y `"-0"` como `"0"`.

| Texto | En una columna `numeric(18,2)` |
| --- | --- |
| `"0"`, `"12.5"`, `"12.50"`, `"-3.25"` | Válido |
| `"1e3"`, `"+1"`, `"01"`, `"1."`, `".5"`, `"1,000.00"` | Inválido |
| `"12.345"` | Inválido: tiene más decimales que la columna |
| `12.5` (número JSON) | Inválido: debe ser texto |

### 2.4 Columnas de PostgreSQL en JSON

Los registros de la sección 9 copian columnas de las tablas de AD-EL POS. Cada tipo de columna viaja así:

| Tipo en AD-EL POS | En JSON |
| --- | --- |
| `uuid` | Texto, en minúsculas |
| `text` | Texto. No puede traer el carácter nulo (U+0000) |
| `integer` | Número entero JSON, de −2 147 483 648 a 2 147 483 647 |
| `smallint` | Número entero JSON, de −32 768 a 32 767 |
| `bigint` | Número entero JSON, de −(2^53 − 1) a 2^53 − 1 |
| `numeric(p,s)` | Texto decimal exacto (sección 2.3), con la precisión y la escala **de esa columna** |
| `boolean` | `true` o `false` |
| `timestamp with time zone` | Instante (sección 2.2) |
| `date` | `AAAA-MM-DD`, una fecha que exista |
| `time` | `hh:mm:ss`, de `00:00:00` a `23:59:59` |
| `jsonb` | El valor JSON tal cual |
| `text[]` | Lista de textos |

- Una columna **`NOT NULL` es obligatoria**: debe venir y no puede ser `null`.
- Una columna que admite nulo puede venir en `null` o no venir. Para la nube es lo mismo.
- Un valor `jsonb` (y cualquier columna desconocida) admite hasta 32 niveles de objetos y listas, y números de
  hasta 64 caracteres con un exponente de hasta 3 dígitos. Tampoco puede traer el carácter nulo en un texto.

> **Cuidado al armar `data`.** Las formas más directas de convertir un renglón a JSON **no** cumplen esta tabla:
>
> - En PostgreSQL, **no se usan `to_jsonb` ni `row_to_json`** para armar `data`: escriben una columna `numeric`
>   como número JSON (`12.50`, y debe ser el texto `"12.50"`) y un instante con desplazamiento
>   (`2026-12-01T18:00:00+00:00`, y debe terminar en `Z`).
> - En Go, un instante se escribe con `.UTC()` y seis decimales, y un importe se redondea a la escala de su columna
>   antes de escribirlo como texto.
>
> Un registro con cualquiera de esas dos formas va a cuarentena con el motivo `invalid_value` (sección 8.6). Los
> vectores traen un ejemplo inválido de cada una (`decimal_cases` y `record_cases`, sección 18).

---

## 3. La instalación, el entorno y el host

### 3.1 El par

Una instalación se identifica con su **par**: `server_id` (UUID versión 4, en minúsculas) e
`installation_public_key` (llave pública Ed25519, en base64url). Son los del contrato de licencias, sección 2.

- No hay llaves, contraseñas ni secretos nuevos en el punto de venta: se firma con **la misma llave Ed25519 de
  licencias**.
- La llave privada no sale del módulo de licencias de AD-EL POS. Toda firma para la nube pasa por ese módulo, de
  modo que una instalación copiada o sin identidad comprobada no pueda firmar.
- La nube siempre comprueba el par completo: los dos valores juntos.

### 3.2 El entorno

El **entorno** es `test` o `production`.

- **El entorno de una nube lo dice `GET /api/health`** (sección 6.4), en su campo `environment`. Cada entorno tiene
  su propio nombre; hoy, `cloud.sicrat.com` es `test`: usa licencias de prueba, firmadas con llaves `test`. Este
  contrato no ata ningún nombre a un entorno: qué nombre usa cada uno lo decide el propietario de AD-EL POS.
- El entorno va dentro de cada mensaje firmado. Una nube rechaza una firma hecha para otro entorno, y solo confía
  en las llaves de licencias de su propio entorno. Por eso dos entornos no pueden compartir un nombre.
- Como una nube solo acepta licencias de su mismo entorno, el entorno que firma el punto de venta es el de su
  propia licencia (su campo `environment`).
- **Antes de vincularse**, el punto de venta consulta `GET /api/health` en la dirección configurada. Si el
  `environment` que responde la nube no es el de la licencia de la instalación, no llama a vincular: muestra «Esta
  dirección es de otro entorno». Así no presenta la clave de conexión ni gasta un intento de vinculación
  (sección 16.2) en una nube que solo podría responderle `401 signature_invalid`.

### 3.3 El host

El **host** es el nombre de la nube tal como lo configura el punto de venta, sin esquema ni ruta. También va dentro
de cada mensaje firmado, y la nube rechaza una firma hecha para otro host.

Se obtiene de la dirección base configurada, así:

1. se toma el nombre, en minúsculas;
2. se le agrega el puerto (`:8710`) **solo** si la dirección lo trae y no es el normal de su esquema (443 en
   `https`, 80 en `http`).

| Dirección base | Host |
| --- | --- |
| `https://cloud.sicrat.com/api/v1` | `cloud.sicrat.com` |
| `https://cloud.sicrat.com:443/api/v1` | `cloud.sicrat.com` |
| `http://localhost:8710/api/v1` | `localhost:8710` |

### 3.4 Las firmas

- **Algoritmo:** Ed25519 (RFC 8032), sin hash previo, sobre los bytes exactos del mensaje en UTF-8.
- **Mensaje:** renglones de texto unidos con un salto de línea (`\n`, el byte `0x0A`), **sin** salto de línea al
  final. Ningún valor de los renglones puede traer un salto de línea.
- **Firma:** los 64 bytes, en base64url.
- Hay cuatro mensajes, cada uno con su primer renglón fijo:

| Primer renglón | Para qué | Sección |
| --- | --- | --- |
| `ADELPOS-CLOUD-V1-LINK` | La prueba de posesión al vincular con clave | 5 |
| `ADELPOS-CLOUD-V1-AUTOLINK-CHECK` | La prueba de posesión al consultar la conexión automática | 5 bis |
| `ADELPOS-CLOUD-V1-AUTOLINK` | La prueba de posesión al vincular con la conexión automática | 5 bis |
| `ADELPOS-CLOUD-V1-REQ` | Toda petición de una instalación vinculada | 6 |

El primer renglón se compara **completo**: `ADELPOS-CLOUD-V1-AUTOLINK` y `ADELPOS-CLOUD-V1-AUTOLINK-CHECK` son
renglones distintos.

Estos prefijos son distintos de los del contrato de licencias (`ADELPOS-LIC-V1`, `ADELPOS-LICREQ-V1`). Por eso una
firma hecha para la nube **nunca** sirve ante el servidor de licencias, y una hecha para licencias nunca sirve ante
la nube. Tampoco sirve una prueba de vinculación como firma de una petición, ni al revés, ni la firma de uno de los
tres mensajes de vinculación en lugar de otro.

---

## 4. Desafío

Antes de vincularse, y antes de **cada** petición firmada, la instalación pide un desafío: un número al azar que
entra en el mensaje que va a firmar. Así una petición capturada no se puede repetir (su desafío ya se usó), y no se
depende del reloj del punto de venta.

`POST /api/v1/challenges`, sin firma:

```json
{
  "purpose": "request",
  "server_id": "22222222-2222-4222-8222-222222222222",
  "installation_public_key": "QBDclj1ZjqhgQl7bGqAcZppsXkiD6Da4oeGCVepMWYw"
}
```

| Campo | Regla |
| --- | --- |
| `purpose` | `link` para vincular, con clave o con la conexión automática (también para consultarla); `request` para cualquier petición firmada |
| `server_id` | UUID versión 4, en minúsculas |
| `installation_public_key` | Llave pública Ed25519, en base64url |

**Respuesta `200`:**

```json
{
  "challenge_id": "6c064bce-cf94-45d0-a3d6-2da7e6130b72",
  "nonce": "oFlyewOvtcAUXE1Sss2p-IvEsH0zI4hY_ONiVxF8_XQ",
  "expires_at": "2026-12-01T18:05:00.000000Z",
  "server_time": "2026-12-01T18:00:00.000000Z"
}
```

**Reglas:**

- Cada desafío es de **un solo uso**, vence a los **5 minutos** y solo sirve para **ese propósito y ese par**.
- **Se consume en el primer intento**, salga bien o mal la verificación de la firma. Si una petición falla por
  cualquier motivo, para reintentarla hay que pedir un desafío nuevo.
- Con `purpose: "request"`, si el par no tiene una vinculación activa la nube no entrega el desafío: responde
  `403 installation_not_linked` (el par nunca se vinculó) o `403 installation_unlinked` (su vinculación se cerró;
  ver la sección 6.3). Así una instalación desvinculada se entera desde este paso.
- Tiene límite de peticiones por dirección IP y por par (sección 16.2).

**Errores:** `400 invalid_request`, `403 installation_not_linked`, `403 installation_unlinked`,
`413 payload_too_large`, `415 unsupported_media_type` y `429 rate_limited`.

---

## 5. Vincular

### 5.1 La clave de conexión

- **Forma:** `CLD-` y 12 caracteres de **base32 de Crockford** (los dígitos y las letras mayúsculas, sin `I`,
  `L`, `O` ni `U`), en tres grupos de 4: `CLD-7K9M-2XQ4-HT6B`. Son 60 bits de azar.
- La genera la nube, desde el panel de administración o, cuando exista, desde el portal del dueño. El punto de
  venta no depende de quién la genera: solo la recibe.
- Es de **un solo uso** y vence en **24 horas** (la nube puede configurar otro plazo).
- La nube guarda **solo su SHA-256**.

**Normalización.** Una persona puede escribir la clave en minúsculas, con espacios o confundiendo letras. Antes de
firmarla (el punto de venta) y de compararla (la nube), la clave se normaliza así, en este orden:

1. las letras `a`–`z` pasan a mayúsculas;
2. se quitan los espacios, los tabuladores, los saltos de línea y los guiones;
3. el texto debe empezar con `CLD` y medir 15 caracteres;
4. en los 12 caracteres que siguen al prefijo, `O` se cambia por `0`, e `I` y `L` por `1`. **El prefijo `CLD` no
   se transforma**;
5. esos 12 caracteres deben ser del alfabeto de Crockford (`0123456789ABCDEFGHJKMNPQRSTVWXYZ`).

La forma normalizada mide 15 caracteres y no lleva guiones: `CLD7K9M2XQ4HT6B`. Si algún paso falla, la clave no es
válida y el punto de venta puede decirlo sin llamar a la nube.

| Lo que se escribió | Normalizada |
| --- | --- |
| `CLD-7K9M-2XQ4-HT6B` | `CLD7K9M2XQ4HT6B` |
| `cld 7k9m 2xq4 ht6b` | `CLD7K9M2XQ4HT6B` |
| `CLD-O1IL-0000-0000` | `CLD011100000000` |
| `CLD-7K9M-2XQ4-HT6U` | Inválida: `U` no es del alfabeto |
| `C1D-7K9M-2XQ4-HT6B` | Inválida: no empieza con `CLD` |

### 5.2 La petición

`POST /api/v1/links`, **sin** encabezados de firma: la prueba va en el cuerpo.

```json
{
  "link_code": "CLD-7K9M-2XQ4-HT6B",
  "server_id": "22222222-2222-4222-8222-222222222222",
  "installation_public_key": "QBDclj1ZjqhgQl7bGqAcZppsXkiD6Da4oeGCVepMWYw",
  "license_jws": "…",
  "app_version": "0.19.0",
  "pos_time": "2026-12-01T18:00:00.000000Z",
  "challenge_id": "1fb7c185-8f2b-477e-aee1-449989c64080",
  "proof": "Nae8-5dIexp5nqstjf7rZzasgI-wR2V8TayHlNy6U1pkEaGlDoWNNrdz-muNQ0dJ7oCMMt6dq5wWLMQy8jNRBA"
}
```

| Campo | Regla |
| --- | --- |
| `link_code` | La clave, tal como se capturó o ya normalizada. La nube la normaliza |
| `server_id`, `installation_public_key` | El par |
| `license_jws` | La licencia vigente de la instalación, tal como la entrega el servidor de licencias: tres partes en base64url separadas por puntos, de 16 KiB como máximo |
| `app_version` | La versión de AD-EL POS: de 1 a 100 caracteres, sin caracteres de control |
| `pos_time` | La hora del punto de venta al firmar (instante) |
| `challenge_id` | El de un desafío con `purpose: "link"` pedido para este par |
| `proof` | La firma Ed25519 del mensaje de la sección 5.3 |

### 5.3 El mensaje firmado

Diez renglones unidos con `\n`, sin `\n` al final:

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
<pos_time, tal como viaja>
```

**Ejemplo completo** (caso `installation_a` de `link_proofs` en los vectores). Con el entorno `test`, el host
`cloud.sicrat.com`, la clave `CLD-7K9M-2XQ4-HT6B` y la licencia de prueba `cloud-by-plan`, el mensaje es:

```
ADELPOS-CLOUD-V1-LINK
test
cloud.sicrat.com
1fb7c185-8f2b-477e-aee1-449989c64080
sq8ZCowXOJ9oUs4It-4NrJwPz6v-WtDgDj8p9nyEX-I
22222222-2222-4222-8222-222222222222
QBDclj1ZjqhgQl7bGqAcZppsXkiD6Da4oeGCVepMWYw
23a92b5146483e47509caf3d085c82e2552cf3a2867ef4ed2d89936691d1ea8e
65a54a05284cf5e96d08091b60698867eb044ab877579e843f010e28edee1725
2026-12-01T18:00:00.000000Z
```

y su firma con la llave de `installation-fixture-a` es
`Nae8-5dIexp5nqstjf7rZzasgI-wR2V8TayHlNy6U1pkEaGlDoWNNrdz-muNQ0dJ7oCMMt6dq5wWLMQy8jNRBA`.

### 5.4 Comprobaciones

La nube las hace **en este orden**. La primera que falla decide el error:

| # | Qué comprueba | Si falla |
| --- | --- | --- |
| 1 | El formato de todos los campos | `400 invalid_request`, con `details.field` |
| 2 | El desafío existe, no se usó, no venció, es `link` y es de ese par. **Se consume** | `401 challenge_invalid` |
| 3 | La prueba de posesión es una firma válida, hecha con la llave enviada | `401 signature_invalid` |
| 4 | La clave existe, no se usó, no se canceló, no venció, y su sucursal y su cuenta están activas | `422 link_code_invalid`. Un solo código: no dice cuál falló |
| 5 | La licencia es válida para este par, con las llaves del entorno de la nube, y no es una revisión anterior a la que la nube ya tiene de ese `license_id` | `422 license_invalid`, con `details.reason` (sección 15.2) |
| 6 | El `license_id` de la licencia es el registrado en la sucursal de la clave | `422 license_not_assigned` |
| 7 | El par no tiene una vinculación activa en **otra** sucursal | `409 installation_linked_elsewhere` |
| 8 | **Reservado:** límite de revinculación | `409 relink_too_soon`, con `details.retry_after`. Apagado en esta versión |

- Un rechazo no deja nada escrito: **la clave no se consume** y se puede volver a intentar con ella (con un
  desafío nuevo).
- Cada intento rechazado cuenta para el límite de intentos fallidos por dirección IP (sección 16.2).
- **Se puede vincular sin la función `cloud`.** Una licencia válida que no incluye `cloud` (o que ya la tiene
  vencida) pasa la comprobación 5. La instalación queda vinculada, pero sus lotes se rechazan con
  `403 cloud_inactive` hasta que entregue una licencia con `cloud` activa.

### 5.5 Si todo cuadra

En una sola transacción, la nube:

- consume la clave;
- guarda la licencia (sección 15.1);
- si la sucursal tenía **otra** instalación vinculada, cierra esa vinculación con el motivo `replaced`. La
  computadora anterior recibirá `403 installation_unlinked` en su siguiente petición;
- crea la vinculación. Si el mismo par ya estaba vinculado a esa misma sucursal, **conserva** la que tenía, con su
  época y sus secuencias: no es un error ni una vinculación nueva (la clave sí se consume);
- lo registra en su bitácora y crea la alerta `link_created`.

### 5.6 Respuesta `200`

```json
{
  "link": {
    "link_id": "f6cd33f9-849f-4f11-884d-c4888a22492b",
    "branch_name": "Centro",
    "account_name": "Restaurante de Pruebas, S.A. de C.V.",
    "linked_at": "2026-12-01T18:01:00.000000Z"
  },
  "cloud": {
    "active": true,
    "reason": "active",
    "license_id": "10000000-0000-4000-8000-000000000101",
    "license_revision": 1,
    "until": "2026-12-16T06:30:00.000000Z",
    "grace_ends_at": "2026-12-21T06:30:00.000000Z",
    "evaluated_at": "2026-12-01T18:01:00.000000Z"
  },
  "data": {
    "epoch": null,
    "streams": {
      "live": { "last_sequence": 0, "last_batch_at": null },
      "history": { "last_sequence": 0, "last_batch_at": null, "complete": false, "sent_records": 0, "total_records": 0 }
    },
    "legacy_batches_complete": [],
    "quarantined_records": 0,
    "missing_after_restore": 0
  },
  "clock": {
    "pos_time": "2026-12-01T18:01:00.000000Z",
    "server_time": "2026-12-01T18:01:00.000000Z",
    "skew_seconds": 0,
    "warning": false
  },
  "server_time": "2026-12-01T18:01:00.000000Z"
}
```

| Campo | Qué es |
| --- | --- |
| `link.link_id` | El identificador de la vinculación |
| `link.branch_name`, `link.account_name` | El nombre de la sucursal y el de la cuenta, para mostrarlos en la pantalla «Reportes en línea» |
| `link.linked_at` | Cuándo se creó la vinculación |
| `cloud` | El estado de la función `cloud` (sección 15.3) |
| `data` | Lo que la nube ha recibido de esta vinculación (sección 13) |
| `clock` | La comparación de la hora (sección 14) |
| `server_time` | La hora de la nube |

### 5.7 Qué hace el punto de venta después de vincularse

Las secuencias de los lotes se llevan **por vinculación y por época** (sección 8.3). Por eso, al recibir la
respuesta, el punto de venta compara `data` con lo que él tiene anotado como enviado:

| Lo que dice `data` | Qué hace el punto de venta |
| --- | --- |
| `data.epoch` es `null`, o no es la época de su base | Es una vinculación nueva: empieza las dos secuencias en 1 y manda su carga inicial completa (sección 8.2) |
| `data.epoch` es su época y las secuencias de `data.streams` coinciden con lo que tiene confirmado (o van un lote adelante, si se perdió una respuesta) | Continúa donde se quedó |
| `data.epoch` es su época pero las secuencias no coinciden | No debería pasar. La salida segura es empezar una época nueva (sección 11.2) y mandar la carga inicial otra vez |

---

## 5 bis. Conexión automática

Agregada en la versión `1.1.0`. Es otro camino para llegar a lo mismo que la sección 5: una vinculación entre un
par y una sucursal. Todo lo que sigue después (lotes, firmas, licencias, estado) es igual.

### 5 bis.1 Cuándo se usa y por qué es segura

La instalación se vincula sin clave de conexión solo cuando se cumplen **dos candados**, y cada uno lo pone alguien
distinto:

1. **La licencia**, que pone el servidor de licencias. La instalación presenta su licencia vigente, firmada para
   **su** par, con la función `cloud` activa (o en su gracia). Solo la instalación que tiene la llave privada del
   par puede presentarla: la prueba de posesión lo demuestra, igual que en la sección 5.
2. **La sucursal**, que pone el propietario de AD-EL POS. La sucursal ya está creada en la nube, con ese
   `license_id` registrado.

Si falta cualquiera de los dos, no hay conexión automática: el punto de venta ofrece la clave de conexión
(sección 5). Además:

- **Nunca reemplaza sola a otra computadora.** Si la sucursal ya está conectada desde otra instalación, la nube
  guarda una solicitud y el propietario decide (sección 5 bis.8).
- **Se puede apagar por sucursal** (sección 5 bis.9).
- **No vincula sin que una persona lo acepte.** El punto de venta consulta primero, sin vincular; muestra a qué
  cuenta y a qué sucursal quedaría conectado, y el aviso de privacidad; y vincula solo cuando la persona acepta.

### 5 bis.2 Las dos rutas

| Ruta | Qué hace | Primer renglón de su mensaje |
| --- | --- | --- |
| `POST /api/v1/links/auto/check` | Consulta qué pasaría, **sin vincular**. Lo único que cambia en la nube es que su desafío queda usado | `ADELPOS-CLOUD-V1-AUTOLINK-CHECK` |
| `POST /api/v1/links/auto` | Vincula. El punto de venta la llama solo después de que una persona aceptó el aviso | `ADELPOS-CLOUD-V1-AUTOLINK` |

- Las dos van **sin** encabezados de firma, como `POST /api/v1/links`: la prueba va en el cuerpo.
- Cada llamada usa su propio desafío con `purpose: "link"` (sección 4). El desafío de la consulta queda usado: para
  vincular se pide otro.

### 5 bis.3 La petición

El cuerpo es el de `POST /api/v1/links` (sección 5.2) **sin** `link_code`, con las mismas reglas en cada campo:

```json
{
  "server_id": "22222222-2222-4222-8222-222222222222",
  "installation_public_key": "QBDclj1ZjqhgQl7bGqAcZppsXkiD6Da4oeGCVepMWYw",
  "license_jws": "…",
  "app_version": "0.19.0",
  "pos_time": "2026-12-01T18:00:00.000000Z",
  "challenge_id": "c28a0539-49a9-4984-a874-2d0110ac6f0e",
  "proof": "y5b95BTL0onLZzRfklgVugB2Du0pibWps4sPIQkNdx2pjl8kiGC0cHsPFUCDONM3F029U_ebY9UaO2yfCWXzAg"
}
```

- `proof` es la firma Ed25519 del mensaje de la sección 5 bis.4 que corresponde a la ruta.
- Si llega un `link_code`, la nube lo ignora, como cualquier campo que no espera (sección 17.1).

La vinculación (`POST /api/v1/links/auto`) acepta además un campo **opcional**, agregado en la versión `1.1.1`:

```json
  "expected_branch_id": "b7e3c1a2-5d4f-4e6a-9b8c-0d1e2f3a4b5c"
```

- Es el `link.branch_id` que dio la consulta (sección 5 bis.6): la sucursal que la persona vio y aceptó. Con él, la
  nube comprueba que vincularía a esa misma sucursal (comprobación 6 bis, sección 5 bis.5).
- Es un UUID en minúsculas, con guiones. Con otro formato, `400 invalid_request` con
  `details.field: "expected_branch_id"`, como cualquier campo.
- Que no venga, o que venga en `null`, es lo mismo: la nube no lo comprueba y todo sigue como en la `1.1.0`.
- **No entra en el mensaje firmado** (sección 5 bis.4). Es una comprobación que pide el propio punto de venta para
  no conectarse a otro destino: cambiarlo en el camino solo puede provocar un rechazo, nunca un acceso.
- La consulta no lo lee: si llega, lo ignora, como cualquier campo que no espera.

### 5 bis.4 Los mensajes firmados

Como el de la sección 5.3 pero **sin el renglón de la clave**: nueve renglones unidos con `\n`, sin `\n` al final.
El primero depende de la ruta:

```
<ADELPOS-CLOUD-V1-AUTOLINK-CHECK para consultar, o ADELPOS-CLOUD-V1-AUTOLINK para vincular>
<entorno>
<host>
<challenge_id>
<nonce>
<server_id>
<installation_public_key>
<sha256 hex de license_jws, tal como viaja>
<pos_time, tal como viaja>
```

**Ejemplo completo** (caso `check_installation_a` de `auto_link_proofs` en los vectores). Con el entorno `test`,
el host `cloud.sicrat.com` y la licencia de prueba `cloud-by-plan`, el mensaje de la consulta es:

```
ADELPOS-CLOUD-V1-AUTOLINK-CHECK
test
cloud.sicrat.com
c28a0539-49a9-4984-a874-2d0110ac6f0e
ms5cGMRlnO4k5Q7pxka-soStXFwoSlWKH0oSzlVRdsc
22222222-2222-4222-8222-222222222222
QBDclj1ZjqhgQl7bGqAcZppsXkiD6Da4oeGCVepMWYw
65a54a05284cf5e96d08091b60698867eb044ab877579e843f010e28edee1725
2026-12-01T18:00:00.000000Z
```

y su firma con la llave de `installation-fixture-a` es
`y5b95BTL0onLZzRfklgVugB2Du0pibWps4sPIQkNdx2pjl8kiGC0cHsPFUCDONM3F029U_ebY9UaO2yfCWXzAg`.

El de la vinculación es igual, con `ADELPOS-CLOUD-V1-AUTOLINK` en el primer renglón y el desafío que se pidió para
vincular (caso `link_installation_a`). La firma de la consulta no sirve para vincular, ni al revés, y tampoco sirve
la de una vinculación con clave (casos `check_signature_used_to_link`, `link_signature_used_to_check` y
`manual_link_signature_used`).

### 5 bis.5 Comprobaciones

Las dos rutas hacen las mismas, **en este orden**, salvo la 6 bis, que solo hace la vinculación. La primera que
falla decide el error:

| # | Qué comprueba | Si falla |
| --- | --- | --- |
| 1 | El formato de todos los campos | `400 invalid_request`, con `details.field` |
| 2 | El desafío existe, no se usó, no venció, es `link` y es de ese par. **Se consume** | `401 challenge_invalid` |
| 3 | La prueba de posesión es una firma válida del mensaje **de esa ruta**, hecha con la llave enviada | `401 signature_invalid` |
| 4 | La licencia es válida para este par, con las reglas de la sección 15.2 | `422 license_invalid`, con `details.reason` |
| 5 | La función `cloud` de esa licencia está activa: `cloud.reason` es `active` o `grace` (sección 15.3) | `403 cloud_inactive`, con los campos del objeto `cloud` en `details` (sección 7.3) |
| 6 | Hay una sucursal con ese `license_id`, y ella y su cuenta están activas | Si no existe: `404 branch_not_ready`. Si existe, pero ella o su cuenta están suspendidas: `403 account_suspended` |
| 6 bis | Solo en la vinculación, y solo si trae `expected_branch_id` (sección 5 bis.3): la sucursal de la comprobación 6 es la de ese `branch_id`. Agregada en la versión `1.1.1` | `409 branch_mismatch` |
| 7 | La conexión automática está permitida en esa sucursal (sección 5 bis.9) | `409 auto_link_disabled` |
| 8 | El par no tiene una vinculación activa en **otra** sucursal | `409 installation_linked_elsewhere` |
| 9 | La sucursal no tiene vinculada **otra** instalación, o el propietario ya aprobó el reemplazo por **este** par (sección 5 bis.8) | `409 replacement_pending_approval` |

- **El mismo par, ya vinculado a esa sucursal,** pasa las comprobaciones 7 y 9: no está entrando, ya estaba. La
  vinculación responde `200` y **conserva** la que tenía, con su época y sus secuencias, igual que en la sección
  5.5. La consulta responde `already_linked`.
- **La revisión de la licencia** (comprobación 4) se compara con la que la nube ya guardó de ese `license_id`, como
  en la sección 15.2: una revisión menor, o la misma con otro contenido, da `license_invalid` con
  `reason: "stale_revision"`. Si ninguna sucursal tiene registrado ese `license_id`, no hay revisión guardada con
  qué compararla. Después de una transferencia, el servidor de licencias entrega una revisión mayor, y esa pasa.
- **La comprobación 6 bis compara el identificador, nunca el nombre.** Si el propietario renombró la sucursal entre
  la consulta y el botón, es la misma sucursal: vincula, y la respuesta trae el nombre nuevo. Si movió la licencia
  a otra sucursal, la de la comprobación 6 ya es otra, y el `branch_id` lo detecta siempre.
- `branch_not_ready`, `auto_link_disabled`, `replacement_pending_approval` y `branch_mismatch` traen `details`
  vacío, y solo los responde la conexión automática (`branch_mismatch`, solo la vinculación). `branch_mismatch` no
  dice cuál es la sucursal de ahora: eso lo dice la consulta. `account_suspended` es el mismo de las peticiones
  firmadas (sección 6.3), con su texto y con `details` vacío.
- Con esos tres, y con cualquier otro error, el punto de venta ofrece la clave de conexión (sección 5), salvo con
  tres códigos, porque con clave la nube haría las mismas comprobaciones y respondería otra vez un rechazo:
  - con `installation_linked_elsewhere`, el punto de venta recupera esa vinculación con `GET /api/v1/status`, que
    va firmado y responde a cualquier par vinculado, y ofrece «Desconectar»;
  - con `license_invalid`, ofrece buscar actualización de la licencia;
  - con `account_suspended`, muestra el `message` y nada que vincule.
- Con `branch_mismatch`, el punto de venta vuelve a consultar y muestra el destino nuevo con su aviso. **Nunca
  vincula sin que la persona vuelva a aceptar.**
- En la vinculación, cada rechazo cuenta para el límite de vinculaciones rechazadas por dirección IP, igual que en
  `POST /api/v1/links`. La consulta no cuenta (sección 16.2).
- Un rechazo no deja nada escrito, salvo la solicitud de reemplazo de la comprobación 9 (sección 5 bis.8). Como la
  6 bis va antes, `branch_mismatch` nunca guarda una solicitud ni crea una alerta: gasta su desafío y, como
  cualquier rechazo de la vinculación, cuenta para el límite por dirección IP.

### 5 bis.6 La consulta: respuesta `200`

`POST /api/v1/links/auto/check` responde con un error solo cuando fallan las comprobaciones 1 a 3 (o con `413`,
`415` y `429`, como cualquier ruta). Desde la comprobación 4, responde **`200`** y dice qué pasaría al vincular:

```json
{
  "result": "ready",
  "link": {
    "branch_id": "b7e3c1a2-5d4f-4e6a-9b8c-0d1e2f3a4b5c",
    "account_name": "Restaurante de Pruebas, S.A. de C.V.",
    "branch_name": "Centro",
    "replaces_installation": false
  },
  "error": null,
  "cloud": {
    "active": true,
    "reason": "active",
    "license_id": "10000000-0000-4000-8000-000000000101",
    "license_revision": 1,
    "until": "2026-12-16T06:30:00.000000Z",
    "grace_ends_at": "2026-12-21T06:30:00.000000Z",
    "evaluated_at": "2026-12-01T18:00:00.000000Z"
  },
  "server_time": "2026-12-01T18:00:00.000000Z"
}
```

| Campo | Qué es |
| --- | --- |
| `result` | `ready`: se puede vincular. `already_linked`: este par ya está vinculado a esa sucursal, y vincular conserva la vinculación. `rejected`: vincular respondería el error que trae `error` |
| `link` | Con `ready` y `already_linked`, y también con `rejected` por `replacement_pending_approval`: el identificador de la sucursal (`branch_id`, agregado en la versión `1.1.1`), el nombre de la cuenta y el de la sucursal, para mostrarlos antes de vincular. En ese último caso, `replaces_installation` es `true`. Con `ready`, `replaces_installation` es `true` cuando vincular cerraría la vinculación de otra computadora (solo pasa con un reemplazo aprobado para este par, sección 5 bis.8). Con los demás `rejected`, `null` |
| `error` | Con `rejected`: el mismo objeto `error` que respondería la vinculación (sección 7.1), con su `code`, su `message`, su `retryable` y sus `details`, salvo el `message` de `replacement_pending_approval` (abajo). Si no, `null` |
| `cloud` | El estado de la función `cloud` con la licencia presentada (sección 15.3). `null` si la licencia no es válida para el par |
| `replacement` | Solo con `rejected` por `replacement_pending_approval`; con cualquier otro resultado o código, no viene. La última solicitud de reemplazo de **este** par en esa sucursal (sección 5 bis.8), o `null` si nunca la pidió. Agregado en la versión `1.1.0` |
| `server_time` | La hora de la nube |

`replacement`, cuando no es `null`:

| Campo | Qué es |
| --- | --- |
| `status` | `pending`: espera la decisión del propietario. `rejected`: el propietario la rechazó. `expired`: el propietario la aprobó, pero la aprobación venció sin usarse |
| `requested_at` | Cuándo la pidió: la vinculación que guardó la solicitud |
| `decided_at` | Cuándo la aprobó o la rechazó el propietario. `null` con `pending` |

- **`link.branch_id`** es el identificador de la sucursal. El punto de venta lo guarda, lo manda como
  `expected_branch_id` al vincular (sección 5 bis.3) y confirma el destino por él, no por el nombre: con el mismo
  `branch_id` y otro nombre, es la misma sucursal con su nombre nuevo.
- **La última** es la solicitud que sigue abierta, si hay; si no, la más reciente.
- Una solicitud que ya sirvió para vincular (el par quedó vinculado a la sucursal con ella, o con una clave de
  conexión) ya no dice nada de lo que pasa ahora: si es la última, `replacement` es `null`, como si nunca la hubiera
  pedido.

Un rechazo, por ejemplo, cuando la licencia trae `cloud` pero la sucursal todavía no existe:

```json
{
  "result": "rejected",
  "link": null,
  "error": {
    "code": "branch_not_ready",
    "message": "Tu servicio está contratado; tu cuenta aún se está preparando. Intenta más tarde o usa una clave de conexión.",
    "retryable": false,
    "details": {}
  },
  "cloud": {
    "active": true,
    "reason": "active",
    "license_id": "10000000-0000-4000-8000-000000000101",
    "license_revision": 1,
    "until": "2026-12-16T06:30:00.000000Z",
    "grace_ends_at": "2026-12-21T06:30:00.000000Z",
    "evaluated_at": "2026-12-01T18:00:00.000000Z"
  },
  "server_time": "2026-12-01T18:00:00.000000Z"
}
```

Con `replacement_pending_approval`, la consulta trae el destino y en qué va la solicitud de este par; en este
ejemplo, una que sigue pendiente:

```json
{
  "result": "rejected",
  "link": {
    "branch_id": "b7e3c1a2-5d4f-4e6a-9b8c-0d1e2f3a4b5c",
    "account_name": "Restaurante de Pruebas, S.A. de C.V.",
    "branch_name": "Centro",
    "replaces_installation": true
  },
  "error": {
    "code": "replacement_pending_approval",
    "message": "Ya pediste conectar esta computadora en lugar de la otra. Espera la aprobación del administrador o usa una clave de conexión.",
    "retryable": false,
    "details": {}
  },
  "cloud": {
    "active": true,
    "reason": "active",
    "license_id": "10000000-0000-4000-8000-000000000101",
    "license_revision": 2,
    "until": "2026-12-16T06:30:00.000000Z",
    "grace_ends_at": "2026-12-21T06:30:00.000000Z",
    "evaluated_at": "2026-12-01T18:00:00.000000Z"
  },
  "replacement": {
    "status": "pending",
    "requested_at": "2026-12-01T17:40:00.000000Z",
    "decided_at": null
  },
  "server_time": "2026-12-01T18:00:00.000000Z"
}
```

- La consulta **no escribe nada**: no guarda la licencia ni crea solicitudes. Su único efecto es consumir el
  desafío.
- **En la consulta, `replacement_pending_approval` trae este otro texto en `message`, porque la consulta no guarda
  la solicitud.** La vinculación conserva el de la tabla 7.2.

  | `replacement` | `message` de `replacement_pending_approval` en la consulta |
  | --- | --- |
  | `null`, o con `status` `rejected` o `expired` (sin solicitud pendiente) | Esta sucursal ya está conectada desde otra computadora. Puedes pedirle al administrador que conecte esta en su lugar, o usar una clave de conexión. |
  | Con `status` `pending` | Ya pediste conectar esta computadora en lugar de la otra. Espera la aprobación del administrador o usa una clave de conexión. |

- Dice lo que pasaría **en ese momento**. La vinculación hace otra vez todas las comprobaciones, porque entre una y
  otra el propietario pudo cambiar algo.

### 5 bis.7 La vinculación: si todo cuadra

`POST /api/v1/links/auto` hace lo mismo que la sección 5.5, en una sola transacción y sin clave que consumir:

- guarda la licencia (sección 15.1);
- si el propietario aprobó un reemplazo para este par, cierra la vinculación de la otra computadora con el motivo
  `replaced` (sección 5 bis.8);
- crea la vinculación o, si el mismo par ya estaba vinculado a esa sucursal, conserva la que tenía;
- lo registra en su bitácora y crea la alerta `link_created`. Las dos dicen que fue automática.

Responde `200` igual que la sección 5.6, con un campo más en `link`: **`branch_id`**, el identificador de la
sucursal (agregado en la versión `1.1.1`). El punto de venta sigue la sección 5.7.

```json
  "link": {
    "link_id": "f6cd33f9-849f-4f11-884d-c4888a22492b",
    "branch_id": "b7e3c1a2-5d4f-4e6a-9b8c-0d1e2f3a4b5c",
    "branch_name": "Centro",
    "account_name": "Restaurante de Pruebas, S.A. de C.V.",
    "linked_at": "2026-12-01T18:01:00.000000Z"
  }
```

### 5 bis.8 Otra computadora: el reemplazo con aprobación

Si la sucursal ya está vinculada con **otra** instalación, la conexión automática no la reemplaza sola:

1. La vinculación responde `409 replacement_pending_approval` y la nube guarda una **solicitud de reemplazo** para
   este par, con la alerta `link_replacement_requested`. Si el par ya tenía una pendiente en esa sucursal, no crea
   otra: anota el intento.
2. El propietario de AD-EL POS la aprueba o la rechaza en el panel de administración de la nube.
3. **Aprobada,** vale para **ese** par durante **7 días** (la nube puede configurar otro plazo). En ese tiempo la
   consulta responde `ready` con `replaces_installation: true`, y la vinculación hace el reemplazo como en la
   sección 5.5: la vinculación anterior se cierra con `replaced`, y la otra computadora recibe
   `403 installation_unlinked` en su siguiente petición.
4. **Rechazada, o vencida sin usarse,** la solicitud se cierra. Si el par vuelve a intentar vincularse, la nube
   guarda una solicitud nueva y responde otra vez `replacement_pending_approval`.

- La aprobación es para un par en una sucursal: no le sirve a otra computadora.
- La consulta nunca guarda una solicitud: responde `rejected` con `replacement_pending_approval`, el destino y, en
  `replacement`, en qué va la última solicitud de este par (sección 5 bis.6). La guarda la vinculación, que el
  punto de venta llama cuando la persona acepta el aviso y pide el cambio.
- Si la otra computadora se desvincula antes, la vinculación ya no tiene a quién reemplazar: pasa la comprobación 9
  y vincula en ese momento. Por eso el punto de venta muestra el destino y el aviso antes de pedir el cambio.
- Si el par se vincula a la sucursal por otro camino (con una clave de conexión), su solicitud se cierra.
- Mientras el propietario decide, la otra computadora sigue vinculada y enviando como siempre.

### 5 bis.9 La bandera «Conexión automática»

Cada sucursal tiene una bandera, «Conexión automática», que el propietario enciende o apaga en el panel de
administración:

- está **encendida** al crear la sucursal;
- desvincular desde la nube (motivos `by_admin` y `by_owner`) la **apaga**: así, la computadora que se desconectó a
  propósito no vuelve a entrar sola. El propietario la puede encender otra vez;
- que la instalación se desvincule a sí misma (`POST /api/v1/unlink`, motivo `by_installation`) **no** la apaga;
- apagada, la conexión automática responde `409 auto_link_disabled` (comprobación 7). La vinculación con clave
  (sección 5) funciona igual que siempre.

---

## 6. Peticiones firmadas

Todas las peticiones de una instalación vinculada, después de vincularse, van firmadas.

### 6.1 Los encabezados

| Encabezado | Valor |
| --- | --- |
| `X-AdelPOS-Server-Id` | `server_id` |
| `X-AdelPOS-Public-Key` | `installation_public_key` |
| `X-AdelPOS-Challenge-Id` | El `challenge_id` de un desafío con `purpose: "request"` |
| `X-AdelPOS-POS-Time` | La hora del punto de venta al firmar (instante) |
| `X-AdelPOS-Signature` | La firma Ed25519 del mensaje de la sección 6.2, en base64url |
| `Content-Encoding` | `gzip`, solo en los lotes; si no, se omite |
| `Content-Type` | `application/json`, en las peticiones con cuerpo |

### 6.2 El mensaje firmado

Doce renglones unidos con `\n`, sin `\n` al final:

```
ADELPOS-CLOUD-V1-REQ
<entorno>
<host>
<MÉTODO en mayúsculas>
<ruta exacta como se envió, p. ej. /api/v1/batches>
<Content-Encoding, o "-" si no se envía>
<challenge_id>
<nonce>
<server_id>
<installation_public_key>
<pos_time, tal como viaja en X-AdelPOS-POS-Time>
<sha256 hex del cuerpo tal como viaja>
```

- **La ruta** es la de la petición tal como se envía, completa (`/api/v1/status`), con su consulta si la llevara.
  Ninguna ruta de la versión 1 lleva consulta.
- **El cuerpo** se toma **tal como viaja**: si el lote va con gzip, se firma el SHA-256 de los bytes ya
  comprimidos. Sin cuerpo, es el SHA-256 de cero bytes:
  `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`.
- **La firma se hace al enviar**, no al armar el lote: cada intento lleva su desafío y su hora.

**Ejemplo completo** (caso `status_without_body` de `request_signatures` en los vectores):

```
ADELPOS-CLOUD-V1-REQ
test
cloud.sicrat.com
GET
/api/v1/status
-
6c064bce-cf94-45d0-a3d6-2da7e6130b72
oFlyewOvtcAUXE1Sss2p-IvEsH0zI4hY_ONiVxF8_XQ
22222222-2222-4222-8222-222222222222
QBDclj1ZjqhgQl7bGqAcZppsXkiD6Da4oeGCVepMWYw
2026-12-01T18:00:00.000000Z
e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
```

y su firma con la llave de `installation-fixture-a` es
`xpRvswNFi6DwnAgR7YhGABYdTzlPbRwI82bdh8qvJ0njNNo9avYj9BF16c64BgKxvkGamQQnXjmEJ0z9uuAOBw`.

Los vectores traen también un lote sin comprimir, el mismo lote con gzip, la entrega de una licencia y una
desvinculación, cada uno con su mensaje exacto y su firma.

### 6.3 Verificación

La nube verifica **en este orden**. La primera que falla decide el error:

| # | Qué comprueba | Si falla |
| --- | --- | --- |
| 1 | Los cinco encabezados de firma tienen formato válido; `Content-Encoding` y `Content-Type` son los que la ruta admite; el cuerpo no pasa del tamaño máximo | `400 invalid_request` (con `details.field`), `415 unsupported_media_type` o `413 payload_too_large` |
| 2 | El desafío existe, no se usó, no venció, es `request` y es de ese par. **Se consume** | `401 challenge_invalid` |
| 3 | La firma es válida | `401 signature_invalid` |
| 4 | El par tiene una vinculación activa | `403 installation_not_linked`, o `403 installation_unlinked` con `details.reason` y `details.unlinked_at` |
| 5 | La cuenta y la sucursal están activas | `403 account_suspended` |
| 6 | Se anotan la última comunicación y la diferencia de hora (sección 14) | No falla: la hora nunca rechaza |
| 7 | Si el cuerpo viene con gzip, se descomprime con límite (sección 16.1) | `400 invalid_request` si no es gzip válido; `413 payload_too_large` si descomprimido pasa del límite |
| 8 | La lógica de la ruta | Los errores propios de cada ruta |

- El tamaño del cuerpo tal como viaja se revisa **antes** que la firma: para verificarla hay que leerlo completo,
  y no se lee sin límite el cuerpo de una petición que todavía no se sabe de quién es. Un cuerpo demasiado grande
  responde `413` aunque la firma fuera inválida.
- Entre el paso 3 y el 4 se aplica el límite de peticiones por instalación (`429 rate_limited`, sección 16.2). Va
  después de la firma para que nadie más pueda gastar las peticiones de una instalación.
- **Motivos de `installation_unlinked`** (`details.reason`):

| `reason` | Quién cerró la vinculación |
| --- | --- |
| `by_owner` | El dueño del restaurante, desde el portal |
| `by_admin` | El personal de AD-EL POS |
| `by_installation` | La propia instalación, con `POST /unlink` |
| `replaced` | Otra instalación se vinculó a la misma sucursal y la reemplazó |

  Si el motivo es `replaced` y esa instalación sigue intentando, la nube crea la alerta
  `replaced_installation_active` (una por vinculación y por día): la computadora anterior sigue encendida.
- Con la cuenta o la sucursal suspendidas, **todas** las rutas firmadas responden `403 account_suspended`,
  también el estado.

### 6.4 Las rutas firmadas

| Ruta | Qué hace | Cuerpo |
| --- | --- | --- |
| `GET /api/v1/status` | Devuelve el estado (sección 13). Responde aunque `cloud` esté inactiva. Cuenta como «última comunicación» | Sin cuerpo |
| `PUT /api/v1/license` | Entrega una licencia nueva (sección 15.2). Se acepta aunque `cloud` esté inactiva | `{ "license_jws": "…" }` |
| `POST /api/v1/batches` | Envía un lote (sección 8). Es la única ruta que admite `Content-Encoding: gzip` | El lote |
| `POST /api/v1/unlink` | La instalación se desvincula a sí misma (motivo `by_installation`) | Vacío o `{}` |

**`POST /api/v1/unlink`.** Respuesta `200`:

```json
{ "unlinked": true, "unlinked_at": "2026-12-01T18:03:00.000000Z", "server_time": "2026-12-01T18:03:00.000000Z" }
```

Después de desvincularse, el par recibe `403 installation_unlinked` (motivo `by_installation`) hasta que se vincule
otra vez, con una clave nueva o con la conexión automática. La nube conserva todos los datos de la sucursal.
Desvincularse así **no apaga** la conexión automática de la sucursal (sección 5 bis.9).

**`GET /api/health`**, sin firma y sin desafío, responde `{ "status": "ok", "environment": "test" }`. Está fuera de
`/api/v1`: con la dirección base `https://cloud.sicrat.com/api/v1`, es `https://cloud.sicrat.com/api/health`.

- `environment` es el entorno de esa nube (`test` o `production`). El punto de venta lo consulta **antes de
  vincularse** (sección 3.2).
- `status: "ok"` dice que el proceso está vivo; no dice nada de su base de datos. Sirve para vigilar el servicio.

---

## 7. Errores

### 7.1 La forma de un error

Toda respuesta que no es `200` tiene esta forma:

```json
{
  "error": {
    "code": "cloud_inactive",
    "message": "Tu licencia no incluye ADEL POS Cloud o ya venció. Los datos se guardan en el restaurante y se enviarán cuando se active.",
    "retryable": false,
    "details": {
      "reason": "not_in_features",
      "license_id": "10000000-0000-4000-8000-000000000104",
      "license_revision": 1,
      "until": null,
      "grace_ends_at": null
    }
  },
  "server_time": "2026-12-01T18:02:00.000000Z"
}
```

| Campo | Qué es |
| --- | --- |
| `error.code` | El código estable. El punto de venta decide qué hacer **con este campo**, nunca con el texto |
| `error.message` | Un texto en español de México, sin términos técnicos, que el punto de venta puede mostrar tal cual |
| `error.retryable` | `true` si tiene sentido repetir la misma petición más tarde sin cambiarle nada |
| `error.details` | Datos del error. Siempre es un objeto; puede venir vacío |
| `server_time` | La hora de la nube |

### 7.2 Todos los códigos

| HTTP | Código | `retryable` | Qué hace el punto de venta | Texto que envía la nube en `message` |
| --- | --- | --- | --- | --- |
| 400 | `invalid_request` | `false` | No reintenta: es un error del programa. Lo registra. | La solicitud a ADEL POS Cloud no tiene el formato correcto. Actualiza AD-EL POS o contacta a soporte. |
| 401 | `challenge_invalid` | `true` | Pide un desafío nuevo y reintenta una vez. | No se pudo comprobar la conexión con ADEL POS Cloud. Se intentará de nuevo. |
| 401 | `signature_invalid` | `false` | No reintenta. Lo registra y lo muestra. | ADEL POS Cloud no reconoció la firma de esta computadora. Contacta a soporte. |
| 403 | `installation_not_linked` | `false` | Deja de enviar y muestra «Esta sucursal ya no está conectada a ADEL POS Cloud». | Esta sucursal no está conectada a ADEL POS Cloud. |
| 403 | `installation_unlinked` | `false` | Deja de enviar y muestra «Esta sucursal ya no está conectada a ADEL POS Cloud». | Esta sucursal ya no está conectada a ADEL POS Cloud. |
| 403 | `cloud_inactive` | `false` | Pausa sin perder nada. Reintenta cada hora y entrega su licencia cuando cambie. | Tu licencia no incluye ADEL POS Cloud o ya venció. Los datos se guardan en el restaurante y se enviarán cuando se active. |
| 403 | `account_suspended` | `false` | Pausa; reintenta cada hora. | Tu cuenta de ADEL POS Cloud está suspendida. Los datos se guardan en el restaurante y se enviarán cuando se reactive. |
| 404 | `not_found` | `false` | No reintenta: la dirección o la ruta están mal. Lo registra. | La dirección de ADEL POS Cloud no es correcta. Revísala en Configuración. |
| 404 | `branch_not_ready` | `false` | Solo en la conexión automática, cuando no existe una sucursal con ese license_id. Muestra el motivo y ofrece la clave de conexión. | Tu servicio está contratado; tu cuenta aún se está preparando. Intenta más tarde o usa una clave de conexión. |
| 405 | `method_not_allowed` | `false` | No reintenta: es un error del programa. Lo registra. | La solicitud a ADEL POS Cloud no tiene el formato correcto. Actualiza AD-EL POS o contacta a soporte. |
| 409 | `sequence_gap` | `false` | Reenvía desde details.expected_sequence. | ADEL POS Cloud espera un envío anterior. Se reenviará en orden. |
| 409 | `sequence_conflict` | `false` | Detiene ese flujo y muestra «Contacta a soporte». | ADEL POS Cloud ya recibió un envío distinto con este número. Puede haber una copia de esta computadora enviando datos. Contacta a soporte. |
| 409 | `batch_id_conflict` | `false` | Igual que sequence_conflict: detiene ese flujo y muestra «Contacta a soporte». | ADEL POS Cloud ya recibió este envío con otro número. Contacta a soporte. |
| 409 | `epoch_superseded` | `false` | Deja de enviar y muestra «Contacta a soporte». | ADEL POS Cloud ya recibe datos de una base más reciente de esta sucursal. Contacta a soporte. |
| 409 | `installation_linked_elsewhere` | `false` | Muestra el motivo. | Esta computadora ya está conectada a otra sucursal de ADEL POS Cloud. Desconéctala primero. |
| 409 | `relink_too_soon` | `false` | Muestra el motivo y cuándo puede intentarlo otra vez (details.retry_after, en segundos). | Esta sucursal cambió de computadora hace poco. Intenta más tarde o contacta a soporte. |
| 409 | `auto_link_disabled` | `false` | Solo en la conexión automática. Muestra el motivo y ofrece la clave de conexión. | Esta sucursal no admite la conexión automática. Pide una clave de conexión. |
| 409 | `replacement_pending_approval` | `false` | Solo en la conexión automática. Muestra el motivo, ofrece la clave de conexión y deja volver a intentar. En la consulta trae otro texto, porque la consulta no guarda la solicitud (sección 5 bis.6). | Esta sucursal ya está conectada desde otra computadora. Pedimos la aprobación del administrador para cambiarla; intenta de nuevo cuando la apruebe o usa una clave de conexión. |
| 409 | `branch_mismatch` | `false` | Solo en la vinculación automática con expected_branch_id (versión 1.1.1). Vuelve a consultar y muestra el destino nuevo con su aviso; nunca vincula sin que la persona vuelva a aceptar. | La sucursal cambió desde que revisaste. Vuelve a revisar antes de conectar. |
| 413 | `payload_too_large` | `false` | Divide el lote. | El envío a ADEL POS Cloud es demasiado grande. Se dividirá y se enviará de nuevo. |
| 415 | `unsupported_media_type` | `false` | No reintenta. | La solicitud a ADEL POS Cloud no tiene el formato correcto. Actualiza AD-EL POS o contacta a soporte. |
| 422 | `invalid_batch` | `false` | No reintenta: es un error del programa. | ADEL POS Cloud no pudo leer el envío. Actualiza AD-EL POS o contacta a soporte. |
| 422 | `license_rejected` | `false` | Conserva su licencia y lo registra. | ADEL POS Cloud no aceptó la licencia de esta computadora. Tu licencia sigue funcionando aquí. |
| 422 | `link_code_invalid` | `false` | Muestra el motivo en la pantalla «Reportes en línea». | La clave de conexión no es válida o ya venció. Pide una nueva. |
| 422 | `license_invalid` | `false` | Muestra el motivo en la pantalla «Reportes en línea». | ADEL POS Cloud no pudo comprobar la licencia de esta computadora. Actualiza tu licencia e intenta de nuevo. |
| 422 | `license_not_assigned` | `false` | Muestra el motivo en la pantalla «Reportes en línea». | La licencia de esta computadora no corresponde a la sucursal de esta clave de conexión. |
| 429 | `rate_limited` | `true` | Espera lo que diga Retry-After. | Se hicieron demasiados intentos. Espera un momento. |
| 500 | `internal_error` | `true` | Reintenta con espera creciente, de 30 s a 30 min. | ADEL POS Cloud tuvo un problema. Tus datos están a salvo en el restaurante y se enviarán más tarde. |
| 503 | `unavailable` | `true` | Reintenta con espera creciente, de 30 s a 30 min. | ADEL POS Cloud no está disponible en este momento. Tus datos están a salvo en el restaurante y se enviarán más tarde. |

Reglas generales para el punto de venta:

- **Nunca borra un lote de su cola hasta recibir `200`.** Ningún error hace que se pierdan datos: en el peor caso
  se pausa el envío y los lotes esperan.
- **Espera creciente:** en `internal_error`, `unavailable` y cuando no hay conexión, reintenta a los 30 s y va
  alargando la espera (por ejemplo, al doble cada vez) hasta un máximo de 30 min.
- **`Retry-After`:** `rate_limited` y `unavailable` traen el encabezado `Retry-After` con los segundos que hay que
  esperar (el mismo número viene en `details.retry_after`). Se respeta siempre.
- **`challenge_invalid`:** el desafío venció o ya se usó. Se pide uno nuevo y se reintenta una vez.
- **Un código que el punto de venta no conoce** (de una versión 1.x posterior): si `retryable` es `true`,
  reintenta con espera creciente; si no, lo registra y no reintenta.
- **Una respuesta que no tiene esta forma** (por ejemplo, un error del servidor web antes de llegar al servicio):
  con estado 5xx se trata como `unavailable`; con `413`, como `payload_too_large`; con cualquier otro, se
  registra y no se reintenta.

### 7.3 Lo que trae `details`

| Código | `details` |
| --- | --- |
| `invalid_request` | `field` (el campo o el encabezado con el problema) y `problem` (la explicación, para el registro) |
| `installation_unlinked` | `reason` (sección 6.3) y `unlinked_at` |
| `cloud_inactive` | `reason`, `license_id`, `license_revision`, `until` y `grace_ends_at`: los del objeto `cloud` (sección 15.3) |
| `sequence_gap` | `stream` y `expected_sequence`: la secuencia que la nube espera en ese flujo |
| `sequence_conflict` | `stream`, `sequence` y `last_sequence` (la última que la nube aceptó en ese flujo) |
| `batch_id_conflict` | `batch_id`, y el `stream` y la `sequence` con que la nube ya tiene ese `batch_id` |
| `epoch_superseded` | `current_epoch`: la época vigente en la nube |
| `payload_too_large` | `limit_bytes`, y `decompressed: true` cuando lo que pasó del límite fue el lote ya descomprimido |
| `unsupported_media_type` | Si el problema fue el `Content-Type`: `expected` (`application/json`). Si fue la compresión: `content_encoding` (lo que llegó) y, en los lotes, `expected` (`gzip`); en las demás rutas, que no admiten ninguna compresión, viene solo `content_encoding` |
| `invalid_batch` | `field` (por ejemplo `sequence`, `history.complete` o `records[12].id`) y `problem` |
| `license_invalid`, `license_rejected` | `reason` (sección 15.2) |
| `relink_too_soon`, `rate_limited`, `unavailable` | `retry_after`: segundos de espera |
| Los demás (entre ellos `branch_not_ready`, `auto_link_disabled`, `replacement_pending_approval` y `branch_mismatch`) | Vacío |

Con `405 method_not_allowed`, la respuesta trae además el encabezado `Allow` con los métodos de la ruta.

---

## 8. Lotes

`POST /api/v1/batches`, firmada, con `Content-Type: application/json` y, de forma opcional,
`Content-Encoding: gzip`. Se recomienda comprimir: en las pruebas, un lote con gzip mide entre 6 y 9 veces menos.

### 8.1 El sobre

<!-- ejemplo-verificado: lote -->
```json
{
  "schema_version": "1.0",
  "batch_id": "8eeaef12-f83e-40ea-9f84-704cd015ae54",
  "data_epoch": "5f2b0f7c9a3d4e1b8c6a7d2e9f0a1b3c",
  "stream": "live",
  "sequence": 42,
  "created_at": "2026-12-01T19:31:00.000000Z",
  "app_version": "0.19.0",
  "pos_schema_version": 32,
  "history": null,
  "records": [
    {
      "type": "roles",
      "id": "14380181-0886-441e-8d21-344b8a41b1f4",
      "version": 1205,
      "deleted": false,
      "data": { "id": "14380181-0886-441e-8d21-344b8a41b1f4", "code": "waiter", "name": "Mesero" }
    },
    {
      "type": "takeaway_deliveries",
      "id": "39ccc425-8dc3-41d6-a218-5c255f933c66",
      "version": 1,
      "data": {
        "account_id": "39ccc425-8dc3-41d6-a218-5c255f933c66",
        "actor_id": "bedcbc49-c855-4381-b701-534a2d5d516f",
        "device_id": "bf623f45-31dc-461f-bf49-e2bb612d300e",
        "operation_id": "0f6db504-f645-4dbf-a345-0fe235322d5d",
        "delivered_at": "2026-12-01T19:30:00Z"
      }
    }
  ]
}
```

| Campo | Regla |
| --- | --- |
| `schema_version` | `"1.0"`. La nube acepta cualquier `"1.x"` |
| `batch_id` | Un UUID en minúsculas que genera el punto de venta al armar el lote. Identifica al lote dentro de su vinculación y su época |
| `data_epoch` | La época de la base del punto de venta (sección 11): de 1 a 128 caracteres de `[A-Za-z0-9._:-]` |
| `stream` | `live` o `history` (sección 8.2) |
| `sequence` | Entero de 1 a 2^53 − 1: el número del lote dentro de su vinculación, su época y su flujo |
| `created_at` | La hora en que el punto de venta armó el lote (instante) |
| `app_version` | La versión de AD-EL POS: de 1 a 100 caracteres, sin caracteres de control |
| `pos_schema_version` | Entero de 1 a 2 147 483 647: el número de esquema de la base de AD-EL POS. Es informativo: la nube lo guarda por sucursal |
| `history` | Obligatorio en el flujo `history` (sección 8.2). En `live` se omite o va en `null` |
| `records` | Lista de 1 a 5000 registros (sección 8.5) |

Un **sobre inválido** rechaza el lote completo con `422 invalid_batch`, y `details.field` dice qué campo falló. Son
parte del sobre los cuatro campos que envuelven a cada registro (`type`, `id`, `version` y `deleted`) y que `data`,
si viene, sea un objeto. El **contenido** de `data` no es parte del sobre: un registro con contenido inválido no
rechaza el lote (sección 8.6).

### 8.2 Los dos flujos

- **`history`: la carga inicial.** Todo lo que ya existía en la base del punto de venta cuando se vinculó o cuando
  empezó una época nueva, incluido el historial del sistema anterior (los tipos `legacy_*`).
- **`live`: los cambios posteriores.** Todo lo que se crea, cambia o se borra desde que empieza la carga inicial.
  Cada envío trae los registros que cambiaron desde el envío anterior, tal como están en la instantánea con que
  se armó.
- **Cada flujo lleva su propia secuencia**, que empieza en 1 para cada vinculación y cada época. Así lo nuevo sigue
  llegando mientras se sube el historial: los dos flujos se pueden intercalar como convenga.
- Cualquier tipo de registro puede ir en cualquiera de los dos flujos.
- Los lotes de un mismo flujo se envían **de uno en uno y en orden**: el siguiente sale cuando el anterior recibió
  `200`.

**El mismo registro puede llegar por los dos flujos, y no es un error.** La carga inicial se lee por partes
mientras el restaurante sigue operando. Un registro que se creó o cambió durante la carga llega en su parte de la
carga y también por `live`, en cualquier orden. La nube lo resuelve sola con las reglas de versión de la
sección 8.5, llegue primero el que llegue:

| El registro | Cómo llega | Qué queda en la nube |
| --- | --- | --- |
| De un tipo que solo se agrega | Dos veces, con versión `1` y el mismo contenido | El primero; el segundo no cambia nada |
| De un tipo que cambia | Por `history` con una versión menor y por `live` con la versión de su cambio | El de `live`, que es el más reciente |
| De un tipo que cambia | Dos veces por `history`, con la misma versión y contenido distinto: el renglón cambió entre la lectura de dos partes de la carga | El primero, **sin alerta**: ese cambio llega también por `live`, con una versión mayor |

Para que funcione, en la carga inicial un registro de un tipo que cambia debe llevar una versión **menor** que la
de cualquier cambio suyo enviado por `live`. La forma recomendada: **`1` en la carga inicial** y, en `live`, la
posición del cambio en la tabla de salida **más 1** (sección 8.5).

**El campo `history`** es obligatorio en los lotes del flujo `history`:

```json
"history": { "total_records": 1950000, "sent_records": 20000, "complete": false }
```

| Campo | Regla |
| --- | --- |
| `total_records` | Entero de 0 en adelante: el total de registros que el punto de venta calcula que va a mandar en la carga inicial. Puede ser un cálculo aproximado y cambiar de un lote a otro |
| `sent_records` | Entero de 0 en adelante: los registros mandados hasta este lote, incluido |
| `complete` | `true` **solo en el último lote** de la carga inicial; `false` en los demás |

La nube guarda el último avance y lo devuelve en el estado; con él se puede mostrar «Cargando historial: 45 %».

**Cuando llega `complete: true`** por primera vez en una época, la nube cierra la carga inicial de esa época:

1. a partir de ese momento compara los cortes de control (sección 12);
2. anota qué lotes del historial anterior quedaron completos, y deja como reemplazados los que no llegaron en esta
   época (sección 11.5);
3. si la sucursal ya tenía datos de otra época, marca lo que no llegó en esta (sección 11.4).

Por eso `complete: true` va **solo cuando ya se mandó todo** lo que existía en la base, y la respuesta `200` de ese
lote es la señal para mandar el corte de control posterior a la carga inicial (sección 12.3).

Un lote `history` que llegue después del cierre se aplica igual, pero ya no cierra nada.

### 8.3 Orden de las comprobaciones

Con la petición ya verificada (sección 6.3), la nube revisa el lote **en este orden**:

| # | Qué comprueba | Si falla |
| --- | --- | --- |
| 1 | La función `cloud` está activa para la sucursal (sección 15.3) | `403 cloud_inactive` |
| 2 | El sobre es válido (sección 8.1) | `422 invalid_batch` |
| 3 | La época (sección 11.3) | `409 epoch_superseded` |
| 4 | El `batch_id` y la secuencia (sección 8.4) | `409 batch_id_conflict`, `409 sequence_conflict` o `409 sequence_gap` |

Si pasa las cuatro, el lote se aplica. Guardar el lote, aplicar sus registros y avanzar la secuencia ocurre en
**una sola transacción**: o queda todo, o no queda nada y el punto de venta puede reintentar el mismo lote.

### 8.4 Reglas de secuencia

Se aplican por vinculación, época y flujo. «Última» es la última secuencia que la nube aceptó en ese flujo (0 si
todavía no hay ninguna). El **contenido** de un lote es el SHA-256 de su cuerpo **ya descomprimido**.

Primero se busca el `batch_id` entre los lotes ya recibidos en la época, en los dos flujos:

| El `batch_id` ya existe y… | Respuesta |
| --- | --- |
| es del mismo flujo, con la misma secuencia y el mismo contenido | `200` con `duplicate: true`. No se aplica otra vez, y la respuesta trae los mismos conteos que la primera vez |
| es del mismo flujo y la misma secuencia, pero con otro contenido | `409 sequence_conflict` y alerta |
| tiene otra secuencia o es del otro flujo | `409 batch_id_conflict` y alerta |

Si el `batch_id` es nuevo:

| Llega | Respuesta |
| --- | --- |
| `sequence = última + 1` | Se guarda y se aplica. `200` con `duplicate: false` |
| `sequence > última + 1` | `409 sequence_gap`, con `details.expected_sequence` |
| `sequence ≤ última` | `409 sequence_conflict` y alerta: ese número ya se recibió con otro lote. Indica una copia del equipo o una máquina virtual restaurada |

Para el punto de venta:

- **Repetir un lote es seguro.** Si se pierde la respuesta, reenvía el mismo lote (el mismo `batch_id` y
  **exactamente los mismos bytes** una vez descomprimido) y recibe `duplicate: true`. Por eso el lote se arma una
  sola vez y se guarda tal cual; no se vuelve a generar al reintentar. La compresión sí puede cambiar de un
  intento a otro.
- Con **`sequence_gap`**, reenvía desde `details.expected_sequence`. Si ya no tiene esos lotes, la salida segura es
  empezar una época nueva (sección 11.2).
- Con **`sequence_conflict`** o **`batch_id_conflict`**, detiene ese flujo y muestra «Contacta a soporte»: hay otra
  base enviando con la misma identidad, y seguir enviando mezclaría los datos de las dos. También pasa cuando se
  restaura la **carpeta de datos completa** del punto de venta, que regresa las secuencias sin cambiar la época
  (sección 11.2). Si soporte confirma que ese fue el caso, la salida es empezar una época nueva a propósito.

### 8.5 Los registros

```json
{ "type": "payments", "id": "…", "version": 1, "deleted": false, "data": { … } }
```

| Campo | Regla |
| --- | --- |
| `type` | El tipo de registro (secciones 9 y 10): de 1 a 64 caracteres de `[a-z0-9_]`, empezando con una letra |
| `id` | Identifica al registro dentro de su tipo y su sucursal: de 1 a 200 caracteres de `[A-Za-z0-9._:-]`, con la regla de cada tipo. En las tablas con llave UUID es el UUID; en las de llave compuesta, sus partes unidas con `:` |
| `version` | Entero de 1 a 2^53 − 1 |
| `deleted` | `true` si el registro se borró en el punto de venta. Opcional: si no viene, es `false` |
| `data` | Un objeto con las columnas del registro. Obligatorio, salvo en un registro borrado |

**La versión.** Hay dos clases de tipos:

- **Tipos que solo se agregan:** el renglón nunca cambia después de escribirse (un pago, un renglón del libro de
  ventas). Su `version` es **siempre `1`** y no admiten `deleted: true`.
- **Tipos que cambian:** su `version` es un entero que **crece cada vez que ese registro cambia**. La nube solo
  compara entre sí las versiones de un mismo registro (el mismo tipo y el mismo `id`): las versiones de registros
  distintos no tienen que seguir ningún orden. Se recomienda usar la posición del cambio en la tabla de salida del
  punto de venta más 1, y `1` en la carga inicial (sección 8.2).

**Lo que hace la nube con cada registro.** Conserva uno por sucursal, tipo e `id`:

| Llega | Qué pasa |
| --- | --- |
| Un registro que la nube no tenía | Se guarda |
| Una versión **mayor** que la guardada | Reemplaza a la guardada |
| Una versión **igual** | No cambia nada. Si además el contenido es distinto, se conserva el guardado y se crea la alerta `record_changed_same_version`. La alerta no se crea en el flujo `history` con un tipo que cambia, o que la nube no conoce (sección 8.2) |
| Una versión **menor** | Se ignora. No es un error: es lo que pasa cuando el registro ya llegó por `live` y después llega en la carga inicial |
| El primer envío del registro **en una época nueva** | Reemplaza al guardado sin comparar versiones (sección 11.4) |

- **`deleted: true`** marca el registro como borrado. La nube conserva su último contenido conocido. El borrado
  sigue las mismas reglas de versión: debe llegar con una versión mayor que la guardada.
- **El mismo registro dos veces en un lote:** queda el de la versión mayor; si empatan, el primero.
- Los registros de un lote se aplican juntos. El orden dentro del lote solo importa para los cortes de control
  (sección 12.3).

### 8.6 Registros inválidos: la cuarentena

Un registro cuyo contenido no cumple el contrato **no rechaza el lote**: va a **cuarentena**. La nube guarda el
motivo, crea la alerta `record_quarantined` (una por lote) y lo cuenta en la respuesta y en el estado. Los demás
registros del lote se aplican. Así un registro defectuoso no detiene la sincronización.

Van a cuarentena, con estos motivos:

| Motivo | Cuándo |
| --- | --- |
| `append_only_deleted` | Un tipo que solo se agrega llegó con `deleted: true` |
| `append_only_version` | Un tipo que solo se agrega llegó con una `version` distinta de 1 |
| `data_missing` | El registro no está borrado y no trae `data` |
| `forbidden_column` | `data` trae una columna prohibida (sección 9.2). Su contenido **no se guarda** |
| `missing_column` | Falta una columna obligatoria, o viene en `null` |
| `invalid_value` | El valor de una columna no cumple su tipo o su formato (sección 2.4) |
| `id_mismatch` | El `id` no cumple la regla de su tipo: no coincide con las columnas de `data` que lo forman |
| `unsafe_json` | `data` trae algo que la nube no guarda: el carácter nulo, más de 32 niveles o un número desmedido |

Para ser tolerante con las versiones futuras de AD-EL POS:

- **Un `type` desconocido se acepta** y se guarda sin validar, marcado como desconocido. Así AD-EL POS puede
  agregar tipos antes que la nube. Solo se revisa que no traiga columnas prohibidas ni contenido que la nube no
  pueda guardar (`unsafe_json`).
- **Una columna desconocida** dentro de `data` **se acepta** y se guarda. Así AD-EL POS puede agregar columnas sin
  romper la sincronización.
- **Los valores permitidos** de columnas como `status`, `mode` o `kind` **no se validan**: AD-EL POS puede agregar
  un valor nuevo sin que se rechace nada.

Una cuarentena se resuelve sola cuando después llega una versión válida del mismo registro (el mismo tipo y el
mismo `id`). Un registro en cuarentena **no** se reenvía por su cuenta: si el punto de venta manda registros que
caen en cuarentena, es un error del programa que hay que corregir.

**Columnas excluidas.** De varias tablas de AD-EL POS se envían solo algunas columnas (sección 9). Las que no se
envían son las columnas **excluidas** de ese tipo: su lista exacta es `excluded`, tipo por tipo, en
`schemas/record-types.json`. Si un registro trae de todos modos una columna excluida de su tipo, la nube **la
descarta sin guardarla** y crea una alerta. El registro no va a cuarentena por eso, y el lote no se rechaza:

1. **La lista es `excluded`.** Una columna que no está en `columns` ni en `excluded` de su tipo sigue siendo
   **desconocida**, y se guarda. Un tipo desconocido no tiene columnas excluidas.
2. **Las columnas prohibidas van primero** (sección 9.2). Un registro con una columna prohibida va a cuarentena
   con `forbidden_column`, aunque esa columna también esté en `excluded` (pasa con `users.password_hash`,
   `users.pin_hash`, `users.initial_password` y `devices.secret_hash`) y aunque traiga además otras columnas
   excluidas, que en ese registro no se cuentan: de él no se guarda nada.
3. **Solo cuentan las claves de primer nivel de `data`**, con su nombre exacto y con cualquier valor, también
   `null`. Las claves de dentro de un valor `jsonb` (`quote_line`, `counts`, `accounts`) no se tocan.
4. **El registro se aplica sin esas columnas.** La nube no las valida, y compara el contenido
   (`record_changed_same_version`, sección 8.5) ya sin ellas: el mismo registro con una columna excluida y sin
   ella tiene el mismo contenido.
5. **Una alerta por lote, no una por registro:** `excluded_columns_dropped` (anexo A), que dice de qué tipos y
   qué columnas, nunca sus valores. La respuesta del lote las cuenta en `records.excluded_columns_dropped`
   (sección 8.7).

El valor de una columna excluida **no se guarda en ninguna parte** de la nube. Si el registro que la trae va a
cuarentena por otro motivo, su contenido no se guarda, como con una columna prohibida. Y si llega borrado y con
`data`, sus columnas excluidas también se cuentan.

Un punto de venta que cumple este contrato arma cada registro solo con las columnas de `columns`, y nunca envía
una columna excluida: si esa alerta aparece, es un error del programa que hay que corregir.

### 8.7 Respuesta `200`

```json
{
  "stream": "live",
  "accepted_sequence": 1,
  "duplicate": false,
  "records": { "applied": 1, "unchanged": 0, "quarantined": 0, "excluded_columns_dropped": 0 },
  "checkpoints": [
    { "id": "102d49fc-1677-40d1-b864-601fc1c4d03b", "result": "match" }
  ],
  "cloud": {
    "active": true,
    "reason": "active",
    "license_id": "10000000-0000-4000-8000-000000000101",
    "license_revision": 1,
    "until": "2026-12-16T06:30:00.000000Z",
    "grace_ends_at": "2026-12-21T06:30:00.000000Z",
    "evaluated_at": "2026-12-01T18:02:00.000000Z"
  },
  "data": {
    "epoch": "5f2b0f7c9a3d4e1b8c6a7d2e9f0a1b3c",
    "streams": {
      "live": { "last_sequence": 1, "last_batch_at": "2026-12-01T18:02:00.000000Z" },
      "history": { "last_sequence": 1, "last_batch_at": "2026-12-01T18:01:00.000000Z", "complete": true, "sent_records": 4, "total_records": 4 }
    },
    "legacy_batches_complete": [],
    "quarantined_records": 0,
    "missing_after_restore": 0
  },
  "clock": {
    "pos_time": "2026-12-01T18:02:00.000000Z",
    "server_time": "2026-12-01T18:02:00.000000Z",
    "skew_seconds": 0,
    "warning": false
  },
  "server_time": "2026-12-01T18:02:00.000000Z"
}
```

| Campo | Qué es |
| --- | --- |
| `stream`, `accepted_sequence` | El flujo y la secuencia del lote aceptado |
| `duplicate` | `true` si la nube ya tenía este mismo lote y no lo aplicó otra vez |
| `records.applied` | Registros nuevos o que reemplazaron al guardado |
| `records.unchanged` | Registros que la nube ya tenía igual o con una versión mayor, y los repetidos dentro del lote |
| `records.quarantined` | Registros que fueron a cuarentena |
| `records.excluded_columns_dropped` | Columnas excluidas que traían los registros del lote y que la nube descartó sin guardar (sección 8.6). Se cuenta cada columna de cada registro. Con un punto de venta que cumple este contrato es siempre `0` |
| `checkpoints` | Un elemento por cada corte de control del lote, en su orden, con su `id` y su `result`: `match`, `mismatch` o `not_compared` (sección 12.4). Lista vacía si el lote no trae cortes |
| `cloud`, `data`, `clock`, `server_time` | Como en las demás respuestas (secciones 15.3, 13 y 14) |

Con `200`, el punto de venta borra el lote de su cola. Con cualquier otra respuesta lo conserva.

---

## 9. Tipos de registro: tablas de AD-EL POS

### 9.1 La regla general

- Cada tipo se llama **como su tabla** de AD-EL POS, sin el prefijo `app.`.
- Su `data` trae **las columnas de esa tabla, con los mismos nombres**, convertidas con la tabla de la sección 2.4.
- Las columnas salen del esquema **32** de AD-EL POS (sin cambios en las tablas del contrato desde el 31). La
  columna «Migraciones» de las tablas de abajo dice qué migraciones de AD-EL POS definen cada tabla.
- **«Todas»** quiere decir todas las columnas de la tabla, salvo las prohibidas. **«Solo»** quiere decir que se
  envían esas columnas y ninguna otra de la tabla.
- Las columnas exactas de cada tipo, con su tipo de dato y si admiten nulo, están en
  `schemas/records/<tipo>.schema.json` y, todas juntas, en `schemas/record-types.json`. Esos archivos se generan
  del modelo de datos de AD-EL POS y **son parte de este contrato**.
- Las columnas de una tabla que **no se envían** son las **excluidas** de ese tipo: la lista `excluded` de
  `schemas/record-types.json`. Si llegan, la nube las descarta sin guardarlas (sección 8.6).
- **Cambia** y **Solo se agrega** son las dos clases de la sección 8.5.

### 9.2 Columnas prohibidas

Nunca se envían contraseñas, PIN, hashes de secretos, llaves ni tokens. Una clave de primer nivel de `data` está
**prohibida**, en cualquier tipo (también en los desconocidos), si, sin distinguir mayúsculas:

- se llama `password_hash`, `pin_hash` o `secret_hash`; o
- su nombre contiene `password`, `passwd`, `secret`, `token`, `private_key` o `api_key`.

Un registro con una columna prohibida va a cuarentena y la nube **no guarda su contenido**: solo su tipo, su `id`
y el motivo. Si hay varias, se señala la primera en orden alfabético.

### 9.3 Configuración

| Tipo | `id` | Columnas en `data` | Cambia | Migraciones |
| --- | --- | --- | --- | --- |
| `establishment` | Siempre `"establishment"` | Solo `name`, `timezone`, `currency`, `phone`, `email`, `address`, `updated_at` | Cambia | 0002 |
| `inventory_settings` | Siempre `"inventory_settings"` | Solo `operating_day_cutoff`, `revision`, `updated_at` | Cambia | 0010 |
| `payment_settings` | Siempre `"payment_settings"` | Solo `tax_rate`, `shared_shifts`, `refund_authorization_threshold`, `revision`, `updated_at`, `cash_limit_mxn`, `cash_limit_usd` | Cambia | 0006, 0007, 0008 |
| `establishment_features` | `<code>` | Solo `code`, `enabled`, `revision`, `updated_at`, `enabled_at` | Cambia | 0010 |

La nube toma de `establishment.timezone` la zona horaria de la sucursal (un nombre de la base de datos de zonas
horarias, como `America/Mexico_City`). Con ella y con `inventory_settings.operating_day_cutoff` se calculará el día
comercial de los reportes, con la misma regla que AD-EL POS.

### 9.4 Catálogos

| Tipo | `id` | Columnas en `data` | Cambia | Migraciones |
| --- | --- | --- | --- | --- |
| `users` | `<id>` | Solo `id`, `username`, `display_name`, `role_id`, `active`, `created_at`, `updated_at`, `short_name` | Cambia | 0002, 0025 |
| `roles` | `<id>` | Solo `id`, `code`, `name` | Cambia | 0002 |
| `devices` | `<id>` | Solo `id`, `name`, `register_id`, `created_at`, `revoked_at`, `kind` | Cambia | 0002, 0023 |
| `registers` | `<id>` | Todas (5) | Cambia | 0002 |
| `restaurant_areas` | `<id>` | Todas (7) | Cambia | 0004 |
| `restaurant_tables` | `<id>` | Solo `id`, `area_id`, `name`, `seats`, `active`, `out_of_service`, `revision`, `updated_at` | Cambia | 0004 |
| `catalog_categories` | `<id>` | Todas, salvo `color`, `image_id`, `availability` (7) | Cambia | 0003, 0007, 0015 |
| `catalog_products` | `<id>` | Todas, salvo `image_id`, `availability` (19) | Cambia | 0003, 0007, 0015 |
| `catalog_variants` | `<id>` | Todas, salvo `availability` (7) | Cambia | 0003, 0007, 0015 |
| `catalog_price_lists` | `<id>` | Solo `id`, `name`, `active`, `is_default`, `updated_at`, `revision` | Cambia | 0003, 0007, 0015 |
| `payment_methods` | `<id>` | Todas (13) | Cambia | 0006 |
| `discount_reasons` | `<id>` | Todas (8) | Cambia | 0009 |
| `account_cancel_reasons` | `<id>` | Todas (9) | Cambia | 0021 |
| `cash_expense_categories` | `<id>` | Todas (6) | Cambia | 0008 |

De `users` y de `devices` se envían **solo** las columnas listadas: nunca `password_hash`, `pin_hash`,
`secret_hash` ni nada que sirva para entrar al punto de venta.

`users` y `roles` **no incluyen la identidad reservada de soporte** que AD-EL POS crea en toda instalación: el punto
de venta no envía el usuario marcado con `users.support` ni el rol marcado con `roles.reserved`. Es una regla de
AD-EL POS: la nube no la verifica, porque no recibe esas dos columnas. Otros registros pueden citar a ese usuario
(por ejemplo, en `created_by`); la nube los acepta, porque no exige que el usuario citado exista.

### 9.5 Operación

| Tipo | `id` | Columnas en `data` | Cambia | Migraciones |
| --- | --- | --- | --- | --- |
| `restaurant_accounts` | `<id>` | Todas (21) | Cambia | 0004, 0006 |
| `sales_recognitions` | `<id>` | Todas (57) | Solo se agrega | 0017, 0031 |
| `takeaway_deliveries` | `<account_id>` | Todas (5) | Solo se agrega | 0006 |
| `payments` | `<id>` | Todas (23) | Solo se agrega | 0006, 0007 |
| `payment_refunds` | `<id>` | Todas (19) | Solo se agrega | 0006 |
| `account_adjustments` | `<id>` | Todas (18) | Solo se agrega | 0006, 0009 |
| `account_adjustment_voids` | `<adjustment_id>` | Todas (7) | Solo se agrega | 0006 |
| `payment_authorizations` | `<id>` | Todas (9) | Solo se agrega | 0006 |
| `account_cancellations` | `<account_id>` | Todas (14) | Solo se agrega | 0021, 0031 |
| `cash_shifts` | `<id>` | Todas (23) | Cambia | 0006, 0008 |
| `cash_movements` | `<id>` | Todas (24) | Solo se agrega | 0006, 0007 |
| `cash_operations` | `<id>` | Todas (23) | Solo se agrega | 0008 |
| `cash_shift_closures` | `<shift_id>` | Todas (18) | Solo se agrega | 0008 |
| `cash_closure_comments` | `<id>` | Todas (7) | Solo se agrega | 0008 |
| `restaurant_item_versions` | `<id>` | Solo `id`, `item_id`, `version`, `quote_line`, `created_at` | Solo se agrega | 0004, 0006 |
| `cash_shift_reports` | `<id>` | Solo `id`, `shift_id`, `kind`, `sequence`, `previous_report_id`, `covered_from`, `covered_to`, `created_by`, `device_id`, `operation_id`, `created_at` | Solo se agrega | 0008 |

`restaurant_accounts` lleva todas sus columnas, incluidas las de datos del cliente (`customer_name`, `phone`,
`name` y `notes`).

`restaurant_item_versions` trae cada versión de una partida vendida, con su cotización (`quote_line`: el nombre,
la variante, la categoría y los complementos elegidos). `sales_recognitions.version_id` apunta a ella, y de ahí
sale el reporte «Complementos seleccionados». De esa tabla viajan **solo** las cinco columnas listadas: nunca
`request`, la petición con que se capturó la partida: lo que necesitan los reportes ya está en `quote_line`.
`quote_line` trae, además de la cotización, **las indicaciones de preparación** que escribió el personal (`notes` y
`quick_notes`, en la partida y en cada componente). Es una columna `jsonb`: viaja tal cual está en AD-EL POS
(sección 2.4). Este contrato no define sus claves, y la nube la guarda sin revisarlas.

> **Dos `version` distintas.** La columna `version` de `restaurant_item_versions` es un dato del registro
> (`data.version`): el número de versión de la partida (1, 2, 3…). **No tiene relación** con la `version` de la
> envoltura del registro (sección 8.5), que en este tipo es siempre `1`, porque solo se agrega.

`cash_shift_reports` trae los cortes de caja de cada turno, los parciales y el definitivo, para que «Turnos de
caja» cuente los parciales. De esa tabla viajan **solo** las once columnas listadas: nunca `snapshot`, que es el
documento completo del corte. Un corte de caja no es un corte de control (sección 12).

### 9.6 Inventario

| Tipo | `id` | Columnas en `data` | Cambia | Migraciones |
| --- | --- | --- | --- | --- |
| `inventory_warehouses` | `<id>` | Solo `id`, `name`, `description`, `active`, `is_default`, `revision`, `updated_at` | Cambia | 0010, 0011, 0014 |
| `inventory_units` | `<id>` | Solo `id`, `code`, `name`, `dimension`, `factor`, `system`, `active`, `revision`, `updated_at` | Cambia | 0010, 0011, 0014 |
| `inventory_categories` | `<id>` | Todas (7) | Cambia | 0010, 0011, 0014 |
| `inventory_items` | `<id>` | Todas (17) | Cambia | 0010, 0011, 0014 |
| `inventory_stock` | `<item_id>:<warehouse_id>` | Todas (4) | Cambia | 0010, 0011, 0014 |
| `inventory_stock_levels` | `<item_id>:<warehouse_id>` | Todas (7) | Cambia | 0010, 0011, 0014 |

### 9.7 Historial del sistema anterior

Son los datos importados del sistema que el restaurante usaba antes de AD-EL POS. Viajan en el flujo `history`.

| Tipo | `id` | Columnas en `data` | Cambia | Migraciones |
| --- | --- | --- | --- | --- |
| `legacy_import_batches` | `<id>` | Solo `id`, `status`, `format_version`, `backup_taken_at`, `timezone`, `started_at`, `completed_at`, `replaced_at`, `replaced_by`, `sales_first_at`, `sales_last_at`, `counts`, `has_differences` | Cambia | 0024 |
| `legacy_sales` | `<batch_id>:<legacy_id>` | Todas (40) | Solo se agrega | 0024 |
| `legacy_sale_lines` | `<batch_id>:<legacy_id>` | Todas (23) | Solo se agrega | 0024 |
| `legacy_payments` | `<batch_id>:<legacy_id>` | Todas (15) | Solo se agrega | 0024 |
| `legacy_cancellations` | `<batch_id>:<legacy_id>` | Todas (7) | Solo se agrega | 0024 |
| `legacy_cash_shifts` | `<batch_id>:<legacy_id>` | Todas (20) | Solo se agrega | 0024 |
| `legacy_cash_withdrawals` | `<batch_id>:<legacy_id>` | Todas (10) | Solo se agrega | 0024 |
| `legacy_line_complements` | `<batch_id>:<position>` | Todas (14) | Solo se agrega | 0024 |
| `legacy_quantity_changes` | `<batch_id>:<position>` | Todas (10) | Solo se agrega | 0024 |
| `legacy_discounts` | `<batch_id>:<position>` | Todas (8) | Solo se agrega | 0024 |
| `legacy_cash_expenses` | `<batch_id>:<position>` | Todas (9) | Solo se agrega | 0024 |
| `legacy_sales_recognitions` | `<batch_id>:<sequence>` | Todas (37) | Solo se agrega | 0024 |

- `legacy_import_batches` es el único tipo del historial que cambia: cuando el restaurante importa el historial
  otra vez, el `status` del lote anterior pasa de `completed` a `replaced`, con su `replaced_at` y su `replaced_by`
  (el lote que lo reemplazó). Sus renglones se envían **siempre**, en la carga inicial de cada época, también los
  `replaced`: son pocos y dicen qué lotes de importación existen.
- Los otros once tipos no cambian nunca, y el punto de venta puede no reenviarlos cuando la nube ya los tiene
  completos (sección 11.5).
- **La nube respeta el `status` que envía el punto de venta**, en cualquier época: un lote que llega con
  `status: "replaced"` queda **reemplazado**. También queda reemplazado un lote que no llega en la carga inicial de
  una época nueva. Un lote reemplazado conserva en la nube sus filas `legacy_*`, que dejan de contar en los
  reportes (sección 11.5).
- Al reemplazar un lote, AD-EL POS borra de su base las filas de ese lote. **Esos borrados no se envían** (los
  tipos que solo se agregan no admiten `deleted: true`): basta el `status` del lote.
- `legacy_price_history`, `legacy_id_map` y `legacy_import_runs` no se envían.

### 9.8 Lo que nunca se envía

Sesiones, intentos de acceso, permisos, emparejamiento de terminales, la licencia, sus desbloqueos ya usados
(`license_used_unlocks`) y el contenido de `identity/`, colas de impresión y de cocina, documentos, la auditoría
interna, borradores (`restaurant_draft_items`), eventos (`restaurant_events`, `realtime_events`),
`restaurant_operations` y los detalles internos de la captura (`restaurant_orders`, `restaurant_items`,
`restaurant_item_units` y las asignaciones).

Dos tablas viajan solo en parte (sección 9.5): de `restaurant_item_versions` nunca se envía `request`, y de
`cash_shift_reports` nunca se envía `snapshot`. Las indicaciones de preparación de una partida **sí se envían**:
van dentro de `quote_line`.

Lo demás que la nube necesita de esos detalles llega en los registros de la sección 10.

---

## 10. Registros que arma el punto de venta

Son los únicos tres tipos que no copian una tabla. Sus campos los define este contrato, y sus esquemas están en
`schemas/records/`.

| Tipo | `id` | Columnas en `data` | Cambia | Migraciones |
| --- | --- | --- | --- | --- |
| `unit_cancellation` | `<unit_id>` | Solo `unit_id`, `account_id`, `account_folio`, `product_id`, `product_name`, `product_code`, `variant_id`, `variant_name`, `category_id`, `category_name`, `subtotal`, `discount`, `total`, `cancelled_at`, `event_kind`, `reason`, `author_id`, `authorized_by`, `device_id`, `released_to_kitchen`, `event_id`, `item_id`, `version_id`, `quantity_before`, `table_id`, `table_name`, `table_union_id`, `table_union_name` | Solo se agrega | — |
| `open_accounts` | Siempre `"current"` | Solo `taken_at`, `accounts` | Cambia | — |
| `ledger_checkpoint` | Un UUID propio del registro | Solo `taken_at`, `tables` | Solo se agrega | — |

### 10.1 `unit_cancellation`

Una por **cada unidad cancelada**, para los reportes «Productos cancelados» y «Modificaciones de cantidades». Solo
se agrega; su `id` es el `id` de la unidad cancelada (`unit_id`).

| Campo | Tipo | Obligatorio | Qué es |
| --- | --- | --- | --- |
| `unit_id` | `uuid` | Sí | La unidad cancelada |
| `account_id` | `uuid` | Sí | Su cuenta |
| `account_folio` | `bigint` | Sí | El folio de la cuenta |
| `product_id` | `uuid` | Sí | El producto, de la versión vigente de la unidad al cancelarse |
| `product_name` | `text` | Sí | Su nombre en ese momento |
| `product_code` | `text` | No | Su código |
| `variant_id`, `variant_name` | `uuid`, `text` | No | La variante |
| `category_id`, `category_name` | `uuid`, `text` | No | La categoría |
| `subtotal`, `discount`, `total` | `numeric(18,2)` | Sí | Los importes de la unidad |
| `cancelled_at` | Instante | Sí | La hora de la cancelación |
| `event_kind` | `text` | Sí | `item.cancelled`, `item.modified` o `account.cancelled` |
| `reason` | `text` | No | El motivo |
| `author_id` | `uuid` | Sí | Quién canceló |
| `authorized_by` | `uuid` | No | Quién autorizó |
| `device_id` | `uuid` | Sí | En qué terminal |
| `released_to_kitchen` | `boolean` | Sí | Si la unidad ya se había liberado a cocina |
| `event_id` | `uuid` | No | El evento de `restaurant_events` que la canceló. Todas las unidades de una misma cancelación traen el mismo |
| `item_id`, `version_id` | `uuid` | No | La partida de la unidad (`restaurant_items`) y la versión de esa partida con que se canceló la unidad (el `id` de su `restaurant_item_versions`) |
| `quantity_before` | `integer` | No | Las unidades activas **de esa versión** (`version_id`) que tenía la cuenta antes del cambio: el renglón de la cuenta tal como lo muestra AD-EL POS |
| `table_id`, `table_name` | `uuid`, `text` | No | La mesa de la cuenta en el momento de la cancelación |
| `table_union_id`, `table_union_name` | `uuid`, `text` | No | La unión de mesas en ese momento |

Los ocho últimos campos (de `event_id` a `table_union_name`) son los que necesita «Modificaciones de cantidades»:
agrupar las unidades de una misma cancelación, saber cuántas tenía esa versión de la partida y mostrar la mesa o la
unión de ese momento, sin que la nube tenga que reconstruir la historia de las uniones. Son opcionales para que un
registro sin ellos siga siendo válido, pero el punto de venta **debe enviarlos siempre que los tenga**: `event_id`,
`item_id`, `version_id` y `quantity_before` los tiene en toda cancelación; los de la mesa y la unión, solo si la
cuenta estaba en una mesa o en una unión.

Una cancelación se reporta con **un renglón por cada `event_id` y `version_id`**: sus unidades canceladas son las
que traen ese par, y la cantidad nueva es `quantity_before` menos ese número.

### 10.2 `open_accounts`

Una **foto de las cuentas abiertas**, para «Mesas abiertas ahora». Su `id` es siempre `"current"`: cada foto
reemplaza a la anterior, así que su `version` debe crecer con cada envío.

| Campo | Tipo | Obligatorio | Qué es |
| --- | --- | --- | --- |
| `taken_at` | Instante | Sí | La hora de la foto |
| `accounts` | Lista de objetos | Sí | Una entrada por cuenta abierta. Puede venir vacía |

Cada elemento de `accounts`:

| Campo | Tipo | Obligatorio | Qué es |
| --- | --- | --- | --- |
| `account_id` | `uuid` | Sí | La cuenta |
| `folio` | `bigint` | Sí | Su folio |
| `mode`, `origin` | `text` | Sí | El modo y el origen de la cuenta |
| `name`, `customer_name`, `phone` | `text` | Sí | El nombre de la cuenta y los datos del cliente. Texto vacío si no hay |
| `table_id`, `table_name` | `uuid`, `text` | No | La mesa |
| `table_union_id`, `table_union_name` | `uuid`, `text` | No | La unión de mesas |
| `area_id`, `area_name` | `uuid`, `text` | No | El área |
| `assigned_user_id` | `uuid` | Sí | El mesero asignado |
| `opened_at` | Instante | Sí | Cuándo se abrió |
| `reopened` | `boolean` | Sí | Si ya se había cerrado antes |
| `paid_not_delivered` | `boolean` | Sí | Para llevar: cobrada y sin entregar |
| `units` | `integer` | Sí | Unidades activas |
| `total`, `paid`, `balance` | `numeric(18,2)` | Sí | El total, lo pagado y el saldo, calculados con las funciones de AD-EL POS |

### 10.3 `ledger_checkpoint`

Un **corte de control**. Solo se agrega; su `id` es un UUID que el punto de venta genera para el corte. Su contenido
y sus reglas están en la sección 12.

---

## 11. Épocas: restaurar un respaldo

### 11.1 El problema

Cuando en el restaurante se restaura un respaldo, la base del punto de venta regresa al pasado: desaparece lo que
se capturó después del respaldo, y sus contadores (las secuencias de los lotes y las versiones de los registros)
pueden retroceder. Sin una señal, la nube rechazaría los lotes nuevos como repetidos, o conservaría sin saberlo
datos que el restaurante ya no tiene.

### 11.2 `data_epoch`

La señal es la **época**: un texto que identifica a la base de datos del punto de venta y que **cambia cuando esa
base se restaura** de un respaldo o se crea de nuevo, y cuando el punto de venta empieza una época nueva a
propósito.

- Es un texto de 1 a 128 caracteres de `[A-Za-z0-9._:-]`. Va en **cada lote** (`data_epoch`).
- Lo calcula el punto de venta, con una fórmula que tenga esa propiedad. Este contrato no fija la fórmula ni la
  forma del texto. **Un ejemplo:** `md5(semilla ‖ ':' ‖ OID de la base ‖ ':' ‖ system_identifier del clúster)`,
  donde la semilla es un valor propio que el punto de venta guarda en su base. Restaurar un respaldo crea la base
  de nuevo (otro OID), y reinstalar PostgreSQL crea otro clúster (otro `system_identifier`): en los dos casos el
  resultado cambia.
- Para la nube es un texto opaco: solo lo compara con los que ya vio.

**Empezar una época nueva a propósito** (en el ejemplo, cambiando la semilla) tiene el mismo efecto que una
restauración: las dos secuencias vuelven a 1 y la carga inicial se manda otra vez (sección 11.4). Es la salida
segura cuando el punto de venta ya no sabe qué recibió la nube. Se usa:

- con `sequence_gap`, cuando ya no tiene los lotes que faltan (sección 8.4);
- con `sequence_conflict` después de restaurar la carpeta de datos, por indicación de soporte (abajo);
- después de importar o de reemplazar el historial del sistema anterior con la sucursal ya vinculada
  (sección 11.5).

**Un caso en que la época no cambia sola.** Restaurar la **carpeta de datos completa** de PostgreSQL (una copia de
la carpeta, Time Machine o una instantánea de máquina virtual) regresa la base al pasado con el mismo OID, el
mismo `system_identifier` y la misma semilla: la época es la misma. La nube lo nota porque las secuencias
retroceden, y responde `409 sequence_conflict` (sección 8.4). La salida es empezar una época nueva a propósito.

### 11.3 Lo que hace la nube

La nube lleva las épocas **por vinculación**, y guarda cuál es la **vigente**:

| Llega un lote con… | Qué pasa |
| --- | --- |
| La primera época de la vinculación | Al aceptarse el lote, pasa a ser la vigente. Sin alerta |
| La época vigente | Las reglas de secuencia de la sección 8.4 |
| Una época que la vinculación **no había visto** | Es una base nueva: sus secuencias empiezan en 1 en los dos flujos. Al aceptarse su primer lote pasa a ser la vigente, y se crea la alerta `data_restored`. La nube no distingue una restauración de una época nueva a propósito (sección 11.2): la alerta es la misma |
| Una época **anterior** a la vigente | `409 epoch_superseded`, con `details.current_epoch`, y alerta. Indica dos bases enviando a la vez (por ejemplo, una copia del equipo) |

- Una época nueva se estrena con un lote **aceptado**: el primero de un flujo debe llevar `sequence: 1`. Si lleva
  otra, la respuesta es `409 sequence_gap` con `expected_sequence: 1`, y la época vigente no cambia.
- Una época que dejó de ser la vigente no vuelve a serlo.

### 11.4 Después de restaurar

El punto de venta, al notar que su época cambió:

1. regresa a 1 las dos secuencias;
2. vuelve a mandar su **carga inicial completa** por el flujo `history`, con la época nueva;
3. sigue mandando por `live` los cambios que ocurran desde ese momento.

Los identificadores de los registros son los mismos, así que **nada se duplica**: cada registro reemplaza al que la
nube ya tenía.

**Las versiones solo se comparan dentro de una época.** El primer envío de un registro en la época nueva reemplaza
al guardado, sea cual sea su versión: al restaurar, el contador de versiones del punto de venta pudo retroceder.
Después, dentro de la época nueva, aplican otra vez las reglas de mayor, igual y menor.

**Lo que se perdió queda marcado, nunca borrado.** La nube guarda, en cada registro, la última época que lo
envió. Cuando la carga inicial de la época nueva llega con `complete: true`:

- los registros que la nube tiene de la sucursal y que **no** llegaron en esa época quedan marcados como **«ya no
  está en el punto de venta»**;
- **se conservan siempre**: la nube no borra nada por su cuenta;
- se crea la alerta `records_missing_after_restore`, con cuántos hay por tipo;
- el estado informa el total en `data.missing_after_restore`;
- si uno de esos registros llega después, se le quita la marca.

No se marcan:

- los tipos `legacy_*`: sus filas pueden no reenviarse, así que la nube no puede saber fila por fila cuáles
  faltan. El historial anterior se lleva **por lote**: un lote que no llegó en la época nueva queda reemplazado
  (sección 11.5);
- `ledger_checkpoint` y `open_accounts`: no son datos del restaurante que se puedan perder;
- los registros que ya estaban borrados.

Por eso `complete: true` debe ir **solo cuando ya se mandó todo** lo que existía en la base.

Lo mismo pasa cuando **otra computadora** se vincula a la sucursal (un cambio de equipo o una transferencia de
licencia): su vinculación es nueva y manda su carga inicial desde cero. Al cerrarla, lo que la sucursal tenía y no
llegó de la computadora nueva queda marcado.

### 11.5 El historial anterior: lotes completos y lotes reemplazados

El historial del sistema anterior puede ser casi todo el volumen de la carga inicial, y sus filas no cambian
nunca. Lo único que cambia es **qué lote de importación está vigente**: el restaurante puede importar el historial
otra vez, o restaurar un respaldo anterior a una importación. La nube lleva, por sucursal, el estado de cada lote.

**Lotes completos.** Para no subir el historial otra vez en cada época:

- la nube anota qué **lotes de importación** (`legacy_import_batches`) tiene completos: los que llegaron con
  `status: "completed"` en una carga inicial que se cerró con `complete: true`;
- el estado los informa en `data.legacy_batches_complete` (sus `id`), que lista **solo los lotes completos y no
  reemplazados**. La lista es de la sucursal: sirve también para una vinculación nueva;
- en una carga inicial posterior, el punto de venta **puede no reenviar** las filas de los otros once tipos
  `legacy_*` cuyo `batch_id` esté en esa lista;
- los renglones de `legacy_import_batches` se envían siempre: con ellos la nube sabe qué lotes siguen existiendo.

**Lotes reemplazados.** Un lote queda reemplazado en la nube en dos casos:

| Motivo | Cuándo |
| --- | --- |
| Lo dice el punto de venta | Llega su renglón de `legacy_import_batches` con `status: "replaced"` (o borrado, con `deleted: true`), en cualquier época y por cualquiera de los dos flujos. Es inmediato |
| No llegó en la época nueva | Se cierra la carga inicial de una época (`complete: true`) y el renglón de ese lote **no llegó en ella**: la base del punto de venta ya no lo tiene |

De un lote reemplazado:

- **la nube conserva sus filas `legacy_*`**: no borra nada. Esas filas **dejan de contar en los reportes**;
- sale de `data.legacy_batches_complete`;
- se crea la alerta `legacy_batch_replaced`, con el motivo;
- **vuelve a estar vigente** solo si su renglón llega otra vez con `status: "completed"` y la carga inicial de esa
  época está cerrada (o cuando se cierre). Pasa al restaurar un respaldo tomado antes del reemplazo. Como el lote
  ya no estaba en la lista, el punto de venta reenvía sus filas; la nube ya las tenía, así que nada se duplica.

Los casos reales, con un lote `A` que la nube ya tenía completo:

| Qué pasó en el restaurante | Qué llega en la época nueva | Cómo queda la nube |
| --- | --- | --- |
| Se importó el historial otra vez, sin restaurar: el lote `B` reemplaza al `A` | `A` con `status: "replaced"` y `replaced_by`; `B` con `status: "completed"` y sus filas | `A` reemplazado en cuanto llega su renglón; `B` completo al cerrar la carga |
| Se restauró un respaldo **anterior** a la importación | Ningún lote | `A` reemplazado al cerrar la carga |
| Después del caso de arriba (`B` en lugar de `A`), se restauró un respaldo tomado **entre** la importación de `A` y su reemplazo | `A` con `status: "completed"` y sus filas (ya no está en la lista) | Al cerrar la carga, `A` vuelve a estar vigente y `B` queda reemplazado |
| Se importó el historial por primera vez con la sucursal ya vinculada | El lote nuevo, con `status: "completed"` y sus filas | El lote nuevo, completo al cerrar la carga. Nada reemplazado |

**Después de importar o de reemplazar el historial con la sucursal ya vinculada, el punto de venta empieza una
época nueva a propósito** (sección 11.2). Así el lote nuevo viaja por `history` y queda completo al cerrarse esa
carga. Un lote que llega después de cerrada la carga inicial de su época se guarda, pero no queda completo (no
entra en `data.legacy_batches_complete`) hasta que se cierre la carga inicial de una época posterior. Como
AD-EL POS solo permite importar en una instalación sin operación propia, la carga inicial de esa época nueva es
casi solo el historial.

---

## 12. Totales de control

### 12.1 Para qué sirven

Un **corte de control** dice, por tabla, cuántos renglones tiene el punto de venta y cuánto suman algunas de sus
columnas. La nube calcula lo mismo con sus registros y lo compara. Si no coincide, algo se perdió o se duplicó en
el camino, y la nube lo avisa con una alerta.

### 12.2 El registro `ledger_checkpoint`

```json
{
  "type": "ledger_checkpoint",
  "id": "3e6ee9fa-e996-47f9-8059-5e9ccf483e54",
  "version": 1,
  "data": {
    "taken_at": "2026-12-01T20:00:00Z",
    "tables": [
      { "table": "sales_recognitions", "rows": 152340, "sums": { "net": "1234567.89", "tax": "98765.43" }, "max_sequence": 152340 },
      { "table": "payments", "rows": 48211, "sums": { "amount": "1301234.50", "tip": "45210.00" } },
      { "table": "payment_refunds", "rows": 120, "sums": { "amount": "3400.00" } },
      { "table": "cash_movements", "rows": 48330, "sums": { "net_amount": "1342000.50" } }
    ]
  }
}
```

| Campo | Tipo | Obligatorio | Qué es |
| --- | --- | --- | --- |
| `taken_at` | Instante | Sí | La hora del corte |
| `tables` | Lista de objetos | Sí | Una entrada por tabla |
| `tables[].table` | `text` | Sí | El nombre de un tipo de registro de este contrato |
| `tables[].rows` | `bigint` | Sí | Cuántos renglones tiene esa tabla en el punto de venta |
| `tables[].sums` | Objeto | Sí | Por cada columna a sumar, su nombre y la suma como texto decimal exacto (hasta 10 decimales). Puede venir vacío. Las columnas deben ser numéricas |
| `tables[].max_sequence` | `bigint` | No | El valor mayor de la columna `sequence` de la tabla. Solo para tablas que la tienen, como el libro de ventas |
| `tables[].batch_id` | `uuid` | No | Solo para tablas `legacy_*`: limita el corte a los renglones de ese lote de importación |

### 12.3 Cómo lo arma el punto de venta

- Lo calcula **en la misma instantánea con que arma el envío en que viaja**, sin candados, y lo pone **después de
  los registros de esa instantánea**. Así refleja exactamente lo enviado hasta ese punto: ni un renglón más, ni
  uno menos.
- Si los registros de esa instantánea ocupan varios lotes, el corte va **al final del último**.
- Cuenta y suma **todos** los renglones de cada tabla en esa instantánea, no solo los nuevos. Si de una tabla no
  viajan todos sus renglones (sección 9.4: el usuario y el rol reservados de soporte), cuenta solo los que viajan.
- Viaja en el flujo `live`. La nube lo compara contra lo que tiene aplicado **hasta la posición del corte dentro
  del lote**: los registros que van antes en el mismo lote ya cuentan; los que van después, todavía no.

**Cuándo se manda.** Uno al día, y dos más para los casos en que el diario no basta:

| Corte | Cuándo |
| --- | --- |
| El diario | En el primer ciclo de envío después de la hora de inicio del día del restaurante (`inventory_settings.operating_day_cutoff`, en la zona `establishment.timezone`), más un retraso fijo por instalación de 0 a 119 minutos calculado con su `server_id`. Así cada restaurante manda su corte siempre a la misma hora, y los de todos quedan repartidos en dos horas |
| El de la carga inicial | Al terminar la carga inicial de cada época, con las dos condiciones de abajo |
| El de arranque | Al arrancar, si el último corte tiene más de 24 horas: la computadora estaba apagada a la hora del diario |

**El corte posterior a la carga inicial** tiene dos condiciones:

1. se calcula en una instantánea **posterior a la lectura de la última parte** de la carga inicial. Si no, la nube
   podría tener renglones que esa instantánea todavía no veía, y el corte no cuadraría;
2. se envía por `live` **solo después de recibir el `200`** del lote `history` con `complete: true`. Antes de ese
   cierre la nube no compara (sección 12.4), y cada corte se compara una sola vez.

Mientras la carga inicial no termina, no se calcula ningún otro corte.

**Para el historial anterior**, el último lote de la carga inicial puede traer, después de sus registros, un corte
de `legacy_sales_recognitions` y `legacy_payments`. Ese sí viaja por `history`.

### 12.4 Cómo lo compara la nube

- **Tablas que no son `legacy_*`:** se comparan solo si el corte llega por `live` y la carga inicial de la época
  vigente ya estaba completa antes de ese lote. La nube cuenta los registros de ese tipo que recibió **en la época
  vigente** y que no están borrados.
  Un registro que llegó por los dos flujos cuenta una sola vez: la nube conserva uno por tipo e `id`.
- **Tablas `legacy_*`:** se comparan siempre, en cualquiera de los dos flujos, contra las filas de los **lotes
  vigentes** de la sucursal: los lotes de importación cuyo renglón llegó en la época vigente con
  `status: "completed"`. Las filas de un lote reemplazado no cuentan (sección 11.5), y las de un lote vigente
  cuentan aunque no se hayan reenviado en esta época. Con `batch_id`, se comparan solo las filas de ese lote, sea
  cual sea su estado. `legacy_import_batches` se compara contra los renglones que llegaron en la época vigente.
- Las sumas se comparan como números: `"490.5"` y `"490.50"` son la misma suma.
- Un mismo corte (el mismo `id`) se compara **una sola vez** por época. Si el lote se repite, la respuesta trae el
  resultado guardado.

El resultado de cada corte viene en `checkpoints` de la respuesta del lote (sección 8.7):

| `result` | Qué significa |
| --- | --- |
| `match` | Todas las tablas del corte se compararon y coinciden |
| `mismatch` | Al menos una tabla no coincide. La nube crea la alerta `control_mismatch`, con lo que dijo el punto de venta y lo que tiene la nube, tabla por tabla |
| `not_compared` | Al menos una tabla no se pudo comparar, y ninguna resultó distinta: la carga inicial todavía no termina, el corte de una tabla que no es `legacy_*` llegó por `history`, el corte nombra una tabla o una columna que la nube no conoce, o no trae tablas |

Qué hace el punto de venta: con `match`, nada. Con `mismatch`, lo registra y sigue enviando; el personal de soporte
ve la alerta en la nube. Con `not_compared`, nada: el siguiente corte se comparará cuando la carga inicial termine.

---

## 13. Estado

`GET /api/v1/status`, firmada. Responde aunque `cloud` esté inactiva, y cuenta como «última comunicación».

**Respuesta `200`:**

```json
{
  "link": {
    "link_id": "a0185c08-b83c-4e78-94a2-83f3de89736c",
    "branch_name": "Centro",
    "account_name": "Restaurante de Pruebas, S.A. de C.V.",
    "linked_at": "2026-12-01T18:00:00.000000Z"
  },
  "cloud": {
    "active": true,
    "reason": "active",
    "license_id": "10000000-0000-4000-8000-000000000101",
    "license_revision": 1,
    "until": "2026-12-16T06:30:00.000000Z",
    "grace_ends_at": "2026-12-21T06:30:00.000000Z",
    "evaluated_at": "2026-12-01T18:03:00.000000Z"
  },
  "data": {
    "epoch": "5f2b0f7c9a3d4e1b8c6a7d2e9f0a1b3c",
    "streams": {
      "live": { "last_sequence": 2, "last_batch_at": "2026-12-01T18:02:00.000000Z" },
      "history": { "last_sequence": 0, "last_batch_at": null, "complete": false, "sent_records": 0, "total_records": 0 }
    },
    "legacy_batches_complete": [],
    "quarantined_records": 0,
    "missing_after_restore": 0
  },
  "last_contact_at": "2026-12-01T18:02:00.000000Z",
  "clock": {
    "pos_time": "2026-12-01T18:03:00.000000Z",
    "server_time": "2026-12-01T18:03:00.000000Z",
    "skew_seconds": 0,
    "warning": false
  },
  "server_time": "2026-12-01T18:03:00.000000Z"
}
```

El objeto **`data`** se repite en las respuestas de vincular y de lotes:

| Campo | Qué es |
| --- | --- |
| `data.epoch` | La época vigente de la vinculación. `null` antes de su primer lote |
| `data.streams.live.last_sequence` | La última secuencia aceptada del flujo `live` en la época vigente. `0` si no hay ninguna |
| `data.streams.live.last_batch_at` | Cuándo recibió la nube ese lote. `null` si no hay ninguno |
| `data.streams.history.last_sequence`, `last_batch_at` | Lo mismo, del flujo `history` |
| `data.streams.history.complete` | `true` si la carga inicial de la época vigente ya se cerró |
| `data.streams.history.sent_records`, `total_records` | El último avance que mandó el punto de venta (sección 8.2) |
| `data.legacy_batches_complete` | Los lotes del historial anterior que la nube tiene completos y que no están reemplazados (sección 11.5), ordenados. Es de la sucursal |
| `data.quarantined_records` | Registros de la sucursal en cuarentena sin resolver (sección 8.6) |
| `data.missing_after_restore` | Registros de la sucursal marcados «ya no está en el punto de venta» (sección 11.4) |

Y solo en el estado:

| Campo | Qué es |
| --- | --- |
| `last_contact_at` | La hora de la comunicación anterior a esta petición: otra petición firmada o la vinculación. `null` si no hubo ninguna |

El punto de venta puede consultar el estado al arrancar, para saber dónde va la nube, y mientras sus envíos estén
en pausa, para saber si `cloud` ya está activa.

---

## 14. La hora

La hora del punto de venta va dentro de lo que firma (`pos_time`, `X-AdelPOS-POS-Time`). La nube la compara con la
suya y devuelve el resultado en el objeto **`clock`** de las respuestas de vincular, estado, licencia y lotes:

```json
{ "pos_time": "2026-12-01T18:00:00.000000Z", "server_time": "2026-12-01T18:00:12.000000Z", "skew_seconds": -12, "warning": false }
```

| Campo | Qué es |
| --- | --- |
| `pos_time` | La hora que firmó el punto de venta |
| `server_time` | La hora de la nube al recibir la petición |
| `skew_seconds` | La hora del punto de venta **menos** la de la nube, en segundos enteros (la fracción se descarta). Positivo si el reloj del punto de venta va adelantado |
| `warning` | `true` si el valor absoluto de `skew_seconds` es **mayor** que el umbral. El umbral es de 86 400 s (24 horas); la nube puede configurar otro |

Con `warning: true`:

- el punto de venta muestra: **«La fecha u hora de esta computadora está mal. Corrígela para que tus reportes en
  línea sean correctos.»**;
- la nube crea la alerta `clock_skew`, una por vinculación y por día.

**Nunca se rechaza nada por la hora.** Con una diferencia menor al umbral, la nube solo la anota.

Esta hora es **solo un aviso**. No sirve para la licencia: la «última hora confiable» del contrato de licencias no
cambia con ella, y el punto de venta no debe usar `server_time` para decidir nada sobre su licencia.

---

## 15. Licencias y el objeto `cloud`

La nube decide si recibe los datos de una sucursal **solo con la licencia firmada** que le entregó su instalación,
con la regla de «función activa» del contrato de licencias y **con su propia hora**. Nunca consulta al servidor de
licencias.

### 15.1 Qué guarda la nube

Por cada `license_id`, la licencia con la **revisión más alta**, con las reglas del contrato de licencias
(secciones 10 y 10.1):

- una revisión **menor** que la guardada se rechaza;
- una revisión **igual con otro contenido** se rechaza;
- una revisión **igual e idéntica** no cambia nada.

Toda licencia se verifica contra el **par vinculado** (o el que se está vinculando) y con las llaves de licencias
del entorno de la nube.

### 15.2 Entregar una licencia

El punto de venta entrega su licencia en dos momentos:

- **al vincularse**, en `license_jws` (secciones 5.2 y 5 bis.3);
- **cada vez que recibe una revisión nueva** del servidor de licencias, con `PUT /api/v1/license`.

`PUT /api/v1/license`, firmada. Se acepta aunque `cloud` esté inactiva: es justo la forma de volver a activarla.

```json
{ "license_jws": "…" }
```

**Respuesta `200`:**

```json
{
  "license": { "license_id": "10000000-0000-4000-8000-000000000104", "license_revision": 1, "changed": false },
  "cloud": {
    "active": false,
    "reason": "not_in_features",
    "license_id": "10000000-0000-4000-8000-000000000104",
    "license_revision": 1,
    "until": null,
    "grace_ends_at": null,
    "evaluated_at": "2026-12-01T18:04:00.000000Z"
  },
  "clock": {
    "pos_time": "2026-12-01T18:04:00.000000Z",
    "server_time": "2026-12-01T18:04:00.000000Z",
    "skew_seconds": 0,
    "warning": false
  },
  "server_time": "2026-12-01T18:04:00.000000Z"
}
```

| Campo | Qué es |
| --- | --- |
| `license.license_id`, `license.license_revision` | La licencia que quedó guardada |
| `license.changed` | `false` si la nube ya tenía exactamente esa licencia |
| `cloud` | El estado de la función, ya con la licencia entregada |

Si la licencia no se acepta, la respuesta es **`422 license_rejected`** con `details.reason`. El punto de venta
conserva su licencia y lo registra: su licencia sigue funcionando en el restaurante, y la nube conserva la que
tenía.

**Motivos** (`details.reason` de `license_rejected` y de `license_invalid`). Son los códigos del verificador del
contrato de licencias, más uno propio de la nube:

| `reason` | Qué pasó |
| --- | --- |
| `malformed_jws` | No tiene la forma de una licencia firmada |
| `invalid_header` | Su encabezado no es el del contrato de licencias |
| `unknown_kid` | La firmó una llave que esta nube no conoce |
| `invalid_signature` | La firma no es válida |
| `incompatible_schema` | Es de una versión del formato de licencias que la nube no entiende |
| `invalid_content` | Su contenido no cumple el contrato de licencias |
| `other_product` | Es de otro producto |
| `environment_mismatch` | Es de otro entorno (una licencia `production` en la nube `test`, o al revés) |
| `other_installation` | Es de otra instalación: su par no es el de quien la presenta |
| `stale_revision` | Es una revisión menor que la guardada, o la misma revisión con otro contenido |
| `license_not_assigned` | Solo en `PUT /license`: su `license_id` no es el de la sucursal vinculada. (Al vincular, este caso tiene su propio código: `422 license_not_assigned`) |

### 15.3 El objeto `cloud`

Viene en las respuestas de vincular, estado, licencia y lotes:

```json
{
  "active": true,
  "reason": "active",
  "license_id": "10000000-0000-4000-8000-000000000101",
  "license_revision": 3,
  "until": "2026-12-16T06:30:00.000000Z",
  "grace_ends_at": "2026-12-21T06:30:00.000000Z",
  "evaluated_at": "2026-12-01T18:01:00.000000Z"
}
```

| Campo | Qué es |
| --- | --- |
| `active` | `true` si la nube recibe los lotes de esta sucursal en este momento |
| `reason` | El motivo (tabla siguiente) |
| `license_id` | El `license_id` registrado en la sucursal |
| `license_revision` | La revisión de la licencia guardada. `null` si no hay ninguna |
| `until` | Hasta cuándo dura la función `cloud`, según su condición en la licencia. `null` si la licencia no trae una condición bien formada |
| `grace_ends_at` | El fin de la tolerancia: `until` más los días de tolerancia de la condición. `null` en el mismo caso |
| `evaluated_at` | La hora de la nube con la que se evaluó |

| `reason` | `active` | Qué significa |
| --- | --- | --- |
| `active` | `true` | La función está vigente |
| `grace` | `true` | Ya pasó `until`, pero sigue dentro de la tolerancia |
| `expired` | `false` | Ya pasó `grace_ends_at` |
| `license_expired` | `false` | La licencia completa venció |
| `license_revoked` | `false` | El estado de la licencia no es `active` |
| `not_in_features` | `false` | La licencia no incluye la función `cloud` |
| `without_terms` | `false` | La licencia incluye `cloud`, pero sin su condición de vigencia |
| `malformed_terms` | `false` | La condición de vigencia de `cloud` está mal formada |
| `license_missing` | `false` | La nube no tiene una licencia aceptada para esta sucursal y este par |

- Los ocho primeros motivos son los de la regla de «función activa» del contrato de licencias (sección 4.1).
  `license_missing` es propio de la nube.
- Se evalúa en **cada petición**, con la **hora del servidor de la nube**. Una función puede pasar de `active` a
  `grace` y a `expired` sin que llegue una licencia nueva.

### 15.4 Cuando `cloud` está inactiva

Los lotes se rechazan con `403 cloud_inactive`, cuyos `details` traen el motivo y las fechas. El punto de venta:

- **pausa** sus envíos **sin perder nada**: los lotes se quedan en su cola;
- muestra el `message` de la respuesta;
- reintenta **cada hora**;
- si su licencia cambia, la **entrega** con `PUT /license` en cuanto la recibe;
- puede seguir consultando el estado, que responde aunque `cloud` esté inactiva.

### 15.5 Una limitación: el retiro anticipado

La nube solo sabe de una licencia lo que su instalación le entregó. Si a una licencia se le quita la función
`cloud` **antes** de su `until` (una revisión nueva sin `cloud`), la nube sigue aceptando los envíos de esa
sucursal hasta que reciba esa revisión nueva o hasta que venza la que tiene. Es una limitación conocida del diseño
(ver `INTEGRACION_CLOUD.md`, sección 6, del contrato de licencias), y es la razón por la que el punto de venta debe
entregar cada revisión nueva en cuanto la recibe.

---

## 16. Límites

### 16.1 Tamaños

| Qué | Máximo |
| --- | --- |
| Cuerpo de un lote, **tal como viaja** (comprimido o no) | 4 MiB (4 194 304 bytes) |
| Cuerpo de cualquier otra petición | 64 KiB |
| Un lote **ya descomprimido** | 32 MiB |
| Registros por lote | De 1 a 5000 |
| `license_jws` | 16 KiB |
| Niveles de objetos y listas dentro de `data` | 32 |

- Al pasarse de un tamaño: `413 payload_too_large`, con `details.limit_bytes`. El punto de venta **divide el
  lote** y lo manda en partes, cada una con su propio `batch_id` y su secuencia.
- El punto de venta arma sus lotes cuidando **los dos** límites: el número de registros y el tamaño. Un registro
  de las tablas grandes (como el libro de ventas) mide alrededor de 1.2 KB en JSON, así que 5000 de ellos pasan de
  4 MiB sin comprimir y caben de sobra con gzip.
- La nube trabaja como máximo 150 segundos en una petición. Se recomienda que el punto de venta espere la respuesta
  por lo menos 60 segundos antes de dar el envío por perdido. Si la respuesta se pierde, reenvía el mismo lote
  (sección 8.4).

### 16.2 Peticiones

| Qué | Límite |
| --- | --- |
| Desafíos, por dirección IP | 60 por minuto |
| Desafíos, por instalación | 120 por minuto |
| Vinculaciones, por dirección IP | 10 por hora |
| Vinculaciones rechazadas, por dirección IP | 5 por hora |
| Consultas de conexión automática, por dirección IP | 60 por hora |
| Peticiones firmadas, por instalación | 120 por minuto |

- Son los valores de la nube de `cloud.sicrat.com`. La nube puede cambiarlos.
- `POST /api/v1/links/auto` es una vinculación: comparte los dos límites de vinculaciones con `POST /api/v1/links`.
  La consulta, `POST /api/v1/links/auto/check`, tiene su propio límite, y un `result: "rejected"` no cuenta como
  vinculación rechazada.
- Cada límite deja pasar una ráfaga de su tamaño y después se repone de forma continua. Por ejemplo, con 60 por
  minuto: 60 peticiones seguidas y, después, una por segundo.
- Al pasarse: `429 rate_limited`, con el encabezado `Retry-After` (los segundos que faltan para que pase una
  petición). El punto de venta espera ese tiempo y continúa. No es un error: en una carga inicial grande es normal
  recibirlo.
- Como cada petición firmada necesita un desafío, una instalación avanza, en una carga inicial larga, a razón de
  **un lote por segundo**.
- El punto de venta envía los lotes de un flujo **de uno en uno**. No hace falta, ni conviene, enviar en paralelo.

---

## 17. Compatibilidad y versiones

### 17.1 Lo que puede cambiar dentro de la versión 1

Una versión 1.x posterior solo **agrega** cosas opcionales:

- rutas nuevas, con sus propios mensajes firmados (como la conexión automática de la versión `1.1.0`);
- campos nuevos en las respuestas, y campos opcionales nuevos en las peticiones;
- tipos de registro nuevos, y columnas nuevas en los tipos existentes;
- códigos de error nuevos, y valores nuevos de `reason`.

Para que eso no rompa nada:

- **la nube** ignora los campos que no conoce, acepta los tipos y las columnas que no conoce (sección 8.6) y
  acepta cualquier `schema_version` `1.x`;
- **el punto de venta** ignora los campos que no conoce en las respuestas, trata un código de error desconocido
  según su `retryable` (sección 7.2) y trata un `reason` desconocido de `cloud` según su `active`.

### 17.2 Lo que no cambia en la versión 1

Las rutas que ya existen, los mensajes firmados que ya existen y sus prefijos (sección 3.4), el significado de los
campos existentes, las reglas de secuencia, de versión y de época, y los códigos de error existentes.

Un cambio incompatible sería la versión 2: otra ruta (`/api/v2`), otros prefijos (`ADELPOS-CLOUD-V2-…`) y otra
carpeta (`contracts/v2/`).

### 17.3 Cómo se llegó a la versión `1.0.0`

La **versión `1.0.0`** fue la primera definitiva. Tuvo dos candidatas, y la conversación de AD-EL POS revisó cada
una contra su código. El archivo `CAMBIOS.md` de esta carpeta lista cada cambio, uno por uno.

**La candidata 1** (`1.0.0-rc.1`) dejó seis puntos por confirmar. Los seis quedaron resueltos con las respuestas
de AD-EL POS, y los cambios que salieron de ahí se aplicaron en la candidata 2:

| # | Punto de la candidata 1 | Cómo quedó |
| --- | --- | --- |
| 1 | La tabla de salida y su orden | **Confirmado, con otro diseño:** la tabla de salida no usa ningún candado. La posición la da una secuencia, y el envío lee por diferencia de instantáneas: lo visible en la instantánea actual y no en la anterior. No pierde ni duplica nada, y ninguna venta espera. Por eso la versión solo tiene que crecer por registro (sección 8.5), y los cortes de control se calculan en la instantánea del envío (sección 12.3) |
| 2 | La fórmula de la época | Sirve, con una semilla propia del punto de venta. En el contrato queda solo como ejemplo (sección 11.2) |
| 3 | `unit_cancellation` y `open_accounts` | Se pueden armar con lo que AD-EL POS ya tiene. `unit_cancellation` ganó ocho campos opcionales (sección 10.1) |
| 4 | Columnas posteriores al esquema 31 | Ninguna: el esquema 32 no cambia las tablas del contrato (sección 9.1) |
| 5 | Las uniones de mesas | No se envían: `unit_cancellation` lleva la mesa y la unión del momento de la cancelación (sección 10.1) |
| 6 | El historial importado dos veces | Los lotes reemplazados (sección 11.5) |

**La candidata 2** (`1.0.0-rc.2`) quedó confirmada, con tres cambios que entraron a esta versión:

| Cambio | Dónde |
| --- | --- |
| `quantity_before`, en `unit_cancellation`, se cuenta por versión de la partida, no por partida | Sección 10.1 |
| `quote_line`, en `restaurant_item_versions`, trae también las indicaciones de preparación | Secciones 9.5 y 9.8 |
| La nube descarta sin guardar las columnas excluidas de cada tipo, con una alerta y un conteo en la respuesta | Secciones 8.6 y 8.7, y el anexo A |

Los dos primeros corrigen el texto: lo que viaja es lo mismo. El tercero no cambia nada de lo que envía el punto
de venta.

De ahí en adelante este contrato cambia solo con las reglas de la sección 17.1.

### 17.4 La versión `1.1.0`: la conexión automática

La **versión `1.1.0`** agrega, sin cambiar nada de la `1.0.0`:

| Qué agrega | Dónde |
| --- | --- |
| Las rutas `POST /api/v1/links/auto/check` y `POST /api/v1/links/auto` | Sección 5 bis |
| Los mensajes firmados `ADELPOS-CLOUD-V1-AUTOLINK-CHECK` y `ADELPOS-CLOUD-V1-AUTOLINK` | Secciones 3.4 y 5 bis.4 |
| Los códigos `branch_not_ready`, `auto_link_disabled` y `replacement_pending_approval`, y `account_suspended` también en la conexión automática | Secciones 5 bis.5 y 7.2 |
| El destino y el estado de la última solicitud de reemplazo en la consulta (`replacement`) | Sección 5 bis.6 |
| El reemplazo con aprobación del propietario y la bandera «Conexión automática» de cada sucursal | Secciones 5 bis.8 y 5 bis.9 |
| El límite de consultas de conexión automática | Sección 16.2 |
| La sección `auto_link_proofs` de los vectores | Sección 18 |
| La alerta `link_replacement_requested` | Anexo A |

Tuvo **una candidata** (`1.1.0-rc.1`). AD-EL POS la revisó contra su código: su código reproduce los 8 casos de
`auto_link_proofs` byte por byte, y propuso seis correcciones. Las seis entraron a esta versión, sin otra
candidata:

| # | Corrección | Cómo quedó |
| --- | --- | --- |
| 1 | La consulta con `replacement_pending_approval` no decía a qué sucursal se conectaría ni si ya se había pedido el cambio, y su texto hablaba como si ya se hubiera pedido | La consulta trae el destino en `link` (con `replaces_installation: true`) y el campo nuevo `replacement`, con la última solicitud de reemplazo de este par. El texto es otro en la consulta: uno sin solicitud pendiente y otro con una pendiente (sección 5 bis.6) |
| 2 | `branch_not_ready` salía también con la sucursal o su cuenta suspendidas | La sucursal que no existe da `404 branch_not_ready`; la que existe, pero está suspendida (ella o su cuenta), da `403 account_suspended`, con su texto de siempre. Igual en la consulta y en la vinculación (sección 5 bis.5) |
| 3 | Con `cloud_inactive`, la guía pedía entregar la licencia antes de estar vinculada | Texto de la guía de integración: la consulta ya presenta la licencia vigente; se busca una actualización de la licencia y se vuelve a revisar |
| 4 | Con `installation_linked_elsewhere` y `license_invalid`, la clave de conexión no sirve | No se ofrece la clave: con el primero se recupera la vinculación con `GET /api/v1/status` y se ofrece «Desconectar»; con el segundo, buscar una actualización de la licencia (sección 5 bis.5) |
| 5 | Cuándo consultar y quién ve el aviso de la pantalla principal | Texto de la guía de integración: no se consulta al arrancar, el límite de consultas se comparte con cualquier instalación que salga por la misma dirección, y el aviso lo ve solo quien puede conectar |
| 6 | Una errata en `reference/messages.go` | «secciones 5, 5 bis y 6» |

Ninguna corrección cambia los mensajes firmados ni los vectores. `CAMBIOS.md` dice dónde quedó cada una.

Compatibilidad:

- **Un punto de venta hecho para la `1.0.0` sigue funcionando sin cambios.** La conexión automática es opcional: la
  clave de conexión sigue siendo el camino de siempre, y ninguna respuesta que ya conocía cambió.
- **Un punto de venta hecho para la `1.1.0` ante una nube `1.0.0`** recibe `404 not_found` en las rutas nuevas. Lo
  toma como «esta nube no tiene conexión automática» y ofrece la clave de conexión.
- **Un punto de venta hecho con la candidata** sigue funcionando: lo que cambió son respuestas de la conexión
  automática (un campo más en la consulta, y `account_suspended` en lugar de `branch_not_ready` con la sucursal
  suspendida), que ya trata como cualquier error con su `retryable` (sección 17.1).

### 17.5 La versión `1.1.1`: el identificador de la sucursal en la conexión automática

La **versión `1.1.1`** solo **agrega**, a petición de AD-EL POS, y no tuvo candidata. AD-EL POS confirma el destino
de la conexión automática con lo que le dio la consulta. Con los nombres de la cuenta y de la sucursal no basta: si
el propietario renombra la sucursal entre la consulta y el botón, el punto de venta cancelaría sin necesidad; y si
mueve la licencia a otra sucursal, el nombre no siempre lo delata. El identificador lo detecta siempre.

| Qué agrega | Dónde |
| --- | --- |
| `branch_id` en el `link` de la consulta, con `ready`, `already_linked` y `rejected` por `replacement_pending_approval` | Sección 5 bis.6 |
| `branch_id` en el `link` de la respuesta `200` de `POST /api/v1/links/auto` | Sección 5 bis.7 |
| El campo opcional `expected_branch_id` de `POST /api/v1/links/auto`, y la comprobación 6 bis | Secciones 5 bis.3 y 5 bis.5 |
| El código `409 branch_mismatch` | Secciones 5 bis.5 y 7.2 |

- **Ningún mensaje firmado cambia:** `expected_branch_id` no entra en la firma. De los vectores solo cambian
  `fixture_version` y `contract`; `auto_link_proofs` queda igual.
- La respuesta de `POST /api/v1/links` y la de `GET /api/v1/status` no cambian.

Compatibilidad:

- **Un punto de venta hecho para la `1.0.0` o para la `1.1.0` sigue funcionando sin cambios.** No manda
  `expected_branch_id`, así que nunca recibe `branch_mismatch`; y el `branch_id` de las respuestas es un campo
  nuevo, que ignora (sección 17.1).
- **Un punto de venta hecho para la `1.1.1` ante una nube `1.1.0`** no recibe `branch_id` en la consulta: no tiene
  qué mandar en `expected_branch_id`, y vincula como en la `1.1.0`. Si lo mandara, esa nube lo ignoraría.

De ahí en adelante este contrato cambia solo con las reglas de la sección 17.1.

---

## 18. Vectores de prueba

`fixtures/vectors.json` trae casos con su resultado esperado. Lo genera `generate-fixtures/`, de forma
**determinista**: ejecutarlo dos veces da exactamente el mismo archivo.

Usa las instalaciones de prueba del contrato de licencias (`installation-fixture-a` e `installation-fixture-b`) y
sus licencias de prueba. **Sus semillas y sus llaves son públicas: sirven solo para pruebas.** Una nube que confíe
en esas llaves solo debe existir en la computadora de un desarrollador.

| # | Sección | Qué trae | Quién la ejecuta |
| --- | --- | --- | --- |
| 1 | `link_code_normalization` | Claves escritas de varias formas, válidas e inválidas, con su forma normalizada y su SHA-256 | `reference/` |
| 2 | `link_proofs` | Pruebas de vinculación: el mensaje exacto, su hash, la firma y si es válida | `reference/` |
| 3 | `auto_link_proofs` | Pruebas de la conexión automática (sección 5 bis.4), con las dos instalaciones de prueba: la consulta y la vinculación de `installation-fixture-a`, la vinculación de `installation-fixture-b` con la licencia que recibió por transferencia, y firmas que deben fallar: la de la consulta presentada para vincular y al revés, la de una vinculación con clave, la de otra llave y la de otra licencia. `route` dice a qué ruta va cada una (`check` o `link`) | `reference/` |
| 4 | `request_signatures` | Peticiones firmadas: el estado sin cuerpo, un lote sin comprimir, el mismo lote con gzip (con el cuerpo tal como viaja), la entrega de una licencia y una desvinculación | `reference/` |
| 5 | `signature_negative` | Firmas que deben fallar: cuerpo, ruta, método, compresión, entorno, host, par, desafío u hora alterados, y firmas auténticas presentadas donde no corresponden (una prueba del contrato de licencias ante la nube, y al revés) | `reference/` |
| 6 | `decimal_cases` | Decimales válidos e inválidos, con su forma completa. Entre los inválidos, el número JSON que escriben `to_jsonb` y `row_to_json` (sección 2.4) | `reference/` |
| 7 | `batch_envelopes` | Sobres válidos e inválidos | `reference/` |
| 8 | `record_cases` | Un ejemplo válido de cada tipo de registro, y registros que van a cuarentena con su motivo: entre ellos, el instante que termina en `+00:00` (sección 2.4) y una partida con su `data.version` en la `version` del sobre (sección 9.5). También, `unit_cancellation` sin sus campos nuevos y en una unión de mesas. Y seis casos de las columnas excluidas (sección 8.6): `dropped_columns` dice las que la nube descarta, y un caso sin esa clave no descarta ninguna | `reference/` |
| 9 | `sequence_scenarios` | Lotes en orden, repetidos, en conflicto, con hueco, con `batch_id` reutilizado y los dos flujos intercalados | El servicio |
| 10 | `version_scenarios` | Versión mayor, igual, igual con otro contenido, menor y borrado; el mismo registro por los dos flujos (primero por `live` con la versión 7 y después por `history` con la 1: queda la 7); un registro inválido que no detiene el lote; y los tipos y campos de la candidata 2 (`restaurant_item_versions`, `unit_cancellation` y `cash_shift_reports`) | El servicio |
| 11 | `epoch_scenarios` | Primera época, época nueva, época anterior, restauración con un registro perdido, el historial anterior que no se marca, y los cuatro casos del historial reemplazado de la sección 11.5 (escenarios `legacy_…`): un lote que reemplaza a otro sin restaurar, restaurar un respaldo anterior a la importación, restaurar uno tomado entre la importación y su reemplazo, e importar el historial con la sucursal ya vinculada. Cada uno con su corte de control del historial | El servicio |
| 12 | `checkpoint_scenarios` | Un corte que cuadra y uno que no; uno que llega antes del cierre de la carga inicial (no se compara, ni entonces ni al reenviarlo); y el corte posterior a la carga inicial, con un registro que llegó por los dos flujos y con una instantánea que ocupa dos lotes (sección 12.3) | El servicio |
| 13 | `link_scenarios` | Vinculaciones y licencias: activa, sin `cloud`, de otra instalación, de otro `license_id`, par ya vinculado, repetida, clave usada o vencida, transferencia a otra computadora, revisión menor, revocación, vencimiento, suspensión, desvinculación y aviso de hora | El servicio |
| 14 | `clock_cases` | Diferencias de hora con su `skew_seconds` y su `warning` | `reference/` |

- Las secciones 1 a 8 y 14 no necesitan un servidor: las ejecutan las pruebas de `reference/`
  (`cd reference && go test ./...`). La integración de AD-EL POS debe pasar esas mismas secciones con su propio
  código.
- Las secciones 9 a 13 son escenarios paso a paso contra una nube; `scenario_format`, dentro del archivo, explica
  cómo se leen. Las ejecuta el servicio de la nube en sus pruebas de integración, y sirven al punto de venta como
  ejemplos de cada respuesta.

---

## Anexo A. Alertas de la nube

Las alertas son internas de la nube: el punto de venta no las recibe. Se listan aquí porque explican qué observa la
nube en cada situación. En una etapa posterior, algunas se convertirán en avisos al dueño del restaurante.

| Alerta | Cuándo se crea |
| --- | --- |
| `link_created` | Se creó una vinculación (secciones 5.5 y 5 bis.7). Dice si fue con clave de conexión o con la conexión automática |
| `link_replacement_requested` | La conexión automática encontró la sucursal conectada desde otra computadora y guardó una solicitud de reemplazo para que el propietario la apruebe o la rechace (sección 5 bis.8) |
| `replaced_installation_active` | Una instalación reemplazada sigue intentando comunicarse (sección 6.3) |
| `clock_skew` | La hora del punto de venta difiere de la de la nube más que el umbral (sección 14) |
| `sequence_conflict` | Llegó una secuencia ya recibida con otro lote (sección 8.4) |
| `batch_id_conflict` | Llegó un `batch_id` ya recibido con otra secuencia o en otro flujo (sección 8.4) |
| `epoch_superseded` | Llegó un lote de una época anterior a la vigente (sección 11.3) |
| `data_restored` | Empezó una época nueva: se restauró un respaldo en el restaurante, o el punto de venta la empezó a propósito (secciones 11.2 y 11.3) |
| `records_missing_after_restore` | Al cerrar la carga inicial de una época nueva, hay registros que ya no están en el punto de venta (sección 11.4) |
| `legacy_batch_replaced` | Un lote del historial anterior quedó reemplazado: el punto de venta lo envió con `status: "replaced"`, o no llegó en la carga inicial de una época nueva (sección 11.5) |
| `control_mismatch` | Un corte de control no coincide (sección 12.4) |
| `record_changed_same_version` | Llegó un registro con la misma versión que el guardado y otro contenido (sección 8.5). No se crea en la carga inicial con un tipo que cambia (sección 8.2) |
| `record_quarantined` | Un lote trajo registros que fueron a cuarentena (sección 8.6) |
| `excluded_columns_dropped` | Un lote trajo columnas que el contrato excluye de su tipo: la nube las descartó sin guardarlas (sección 8.6) |
