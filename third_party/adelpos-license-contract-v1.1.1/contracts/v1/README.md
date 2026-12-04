# Archivos del contrato de licencias V1.1

Esta carpeta es la forma exacta, legible por una máquina, del [contrato de licencias](../../docs/CONTRATO_LICENCIAS_ADEL_POS.md) entre el servidor de licencias, AD-EL POS y ADEL POS Cloud, en su **versión 1.1**. Si un archivo de aquí y el contrato difieren, **manda el contrato**.

La 1.1 es compatible hacia atrás: una versión de AD-EL POS que solo conoce la 1.0 acepta las licencias 1.1 y sigue funcionando igual. Los casos de prueba de la 1.0 siguen aquí, sin cambios; los de la 1.1 se agregaron al lado (Anexo B del contrato).

| Archivo | Qué es |
| --- | --- |
| [`license.schema.json`](license.schema.json) | Contenido de la licencia firmada (secciones 4 y 4.1), en JSON Schema 2020-12. Admite `"1.0"` (sin `feature_terms`) y `"1.1"` (con `feature_terms` obligatorio) |
| [`unlock.schema.json`](unlock.schema.json) | Contenido del desbloqueo de hora `.unlock` (sección 9.3), en JSON Schema 2020-12. Exacto: diez campos y ninguno más |
| [`openapi.yaml`](openapi.yaml) | API en línea (sección 8), en OpenAPI 3.1: rutas, peticiones, respuestas, errores y ejemplos. Hace referencia a los dos esquemas |
| [`fixtures/`](fixtures/) | Archivos de prueba compartidos (sección 13) |
| [`generate-fixtures.php`](generate-fixtures.php) | Generador de los archivos de prueba |
| [`verify/`](verify/) | Verificador de referencia en Go, base de la integración de AD-EL POS y de la verificación en ADEL POS Cloud |

## Llaves de prueba

Todas las llaves de `fixtures/` salen de **semillas públicas**. Sirven solo para pruebas.

- El servidor de licencias las rechaza en producción (`SigningKeys::FIXTURE_SEEDS`).
- Ninguna versión de producción de AD-EL POS ni de ADEL POS Cloud debe confiar en ellas.
- `adelpos-prod-fixture-a` hace de llave de producción únicamente en los casos negativos. Sigue siendo pública.

## Archivos de prueba

`fixtures/vectors.json` lo contiene todo, con el resultado esperado de cada caso. Su `fixture_version` es `"1.1"`.

### Casos de la 1.0 (sin cambios)

| Sección | Contenido |
| --- | --- |
| `signing_keys`, `installations` | Llaves de firma por entorno y dos instalaciones, con su semilla pública: `sha256("ADELPOS LICENSE PUBLIC TEST ONLY V1 " + name)` |
| `licenses` | 20 licencias válidas, cada una con la instalación que la verifica (`installation`): perpetua con 0, 6 y 12 meses de actualizaciones, suscripción mensual y anual, prueba de 15 días, personalizada, las tres revisiones de cierre (`deactivated`, `transferred`, `revoked`), una firmada con otra llave de confianza y, del ciclo comercial, una suscripción renovada (revisión mayor, misma activación), una prueba convertida a suscripción y otra a perpetua, una perpetua con mantenimiento, una subida de plan y una reducción aplicada por la tarea programada; y, de la transferencia por autoservicio, la revisión que tenía la computadora anterior, su cierre `transferred` y la revisión `active` de la computadora nueva, con las mismas fechas |
| `negative_licenses` | 17 licencias que deben rechazarse, con su motivo: firma o contenido alterados, `kid` desconocido, encabezado distinto, licencia de prueba en una instalación de producción, entorno que no coincide con la llave, otra instalación, otro producto, campo faltante, `schema_version` 2.0, tipos incorrectos y más |
| `revision_cases` | 10 casos de la regla «la revisión nunca retrocede» (sección 10), cada uno con la instalación que lo verifica: entre ellos la renovación que llega como revisión mayor de la misma activación y, en una transferencia, la computadora nueva que acepta su primera revisión de una licencia con revisiones previas, la anterior que acepta su cierre y la revisión de la nueva rechazada en la anterior |
| `dates` | 40 casos de fechas con su resultado: meses de calendario con día ancla, años bisiestos, cambios de horario, 15 días de calendario y el primer periodo de cada tipo de licencia (24); renovación (`renewal`, 9: los cuatro ejemplos de §5.3, un microsegundo antes del límite de la tolerancia, día ancla 31 encadenado, cambio de duración y cambio de horario); conversión de una prueba (`conversion`, 4); y mantenimiento antes y después de que terminen las actualizaciones (`maintenance`, 3) |
| `credits` | 11 casos de la bonificación de un cambio de plan. Cada caso trae el instante del pago y los periodos pagados que todavía no terminan, cada uno con lo cobrado, la bonificación que se aplicó en ese pago, su valor (la suma de los dos), su inicio y su fin; y el resultado de cada periodo (segundos no consumidos, segundos del periodo y su parte al centavo) y el total. Incluye la renovación anticipada con subida de plan, la segunda subida sobre un periodo pagado con bonificación y la combinación de los dos. En centavos y en texto MXN. Útiles si algún día AD-EL POS muestra montos |
| `temporal_states` | 13 casos del estado temporal (sección 5.6): límites exactos de vigente, tolerancia y vencida, y reloj atrasado |
| `proofs` | Pruebas de posesión de las cuatro acciones, `transfer` incluida |
| `offline_requests` | Solicitudes `.licreq` de las tres acciones |

### Casos nuevos de la 1.1

| Sección | Contenido |
| --- | --- |
| `feature_licenses` | 8 licencias 1.1 que el servidor puede firmar, con el formato de `licenses`: ADEL POS Cloud por plan (el ejemplo de §4); por agregado en una suscripción y en una perpetua; sin funciones (`"features":{}` y `"feature_terms":{}`); dos renovaciones anticipadas que conservan un agregado en su tolerancia y otro ya vencido; una con una función que el cliente no conoce (`otra_funcion`), que se ignora; y el cierre `deactivated` de la de por plan, que conserva la función. Todas con los 21 campos de la 1.0 y, al final, `feature_terms`; cada condición con `source`, `until` y `grace_days`, en ese orden |
| `feature_edge_licenses` | 10 contenidos que el servidor nunca firma, pero que un cliente 1.1 acepta y evalúa: una licencia 1.0 con `cloud` y sin `feature_terms`; una 1.0 que trae `feature_terms` (se ignora); una condición que dura más que la licencia; `cloud` en `feature_terms` sin pareja en `features`, y al revés; una licencia con una función por cada forma de condición mal formada; y cuatro con el problema en la condición de `cloud` misma (revisión editorial, C1 y C2): una `source` desconocida (la función sigue activa), una `source` vacía, un campo de más y `grace_days` fuera de rango (la función queda inactiva). `schema_valid` dice si cumplen `license.schema.json`, que describe lo que firma el servidor salvo `source`, que admite cualquier texto no vacío como el cliente (las claves sin pareja también lo cumplen: un esquema no puede detectarlas) |
| `feature_negative_licenses` | 6 licencias que se rechazan por completo (`invalid_content`), con el formato de `negative_licenses`: `features.cloud` con `false` o con `"true"`; una 1.1 y una 1.2 sin `feature_terms`; `feature_terms` como lista o como `null` |
| `feature_cases` | 39 evaluaciones de una función en un instante exacto (§4.1): `license` (nombre de una de las dos listas anteriores), `feature`, `now`, `expected_active` y `expected_reason`. El motivo dice qué condición decide: `active` (antes de `until`) o `grace` (en su tolerancia), que son activas; `license_revoked` (1), `license_expired` (2), `not_in_features`, `without_terms` o `malformed_terms` (3) y `expired` (4, justo en `until + grace_days × 86 400 s`) |
| `legacy_compatibility` | Lo que también debe aceptar el verificador de la etiqueta `v1.0.0` (`tag`): `accepted_licenses`, los nombres de las 18 licencias de `feature_licenses` y `feature_edge_licenses`; y `rejected_licenses`, 3 casos que rechaza por el mismo motivo que el verificador 1.1 (`features.cloud` distinto de `true` y un desbloqueo presentado como licencia), con su `jws` y su `expected_error` |
| `unlocks` | El desbloqueo de hora válido, con el formato de `licenses` y la licencia para la que es (`license`) |
| `unlock_cases` | 23 desbloqueos presentados a una instalación (§9.3). Cada caso trae `presented_as` (`unlock` o `license`), `jws`, `verifier` (entorno e instalación), `latest_license` (la licencia aceptada más reciente, o `null`), `used_unlock_ids`, `local_clock` (la hora local del equipo), `last_trusted_time`, `expected` (`accepted` o el motivo del rechazo), `expected_last_trusted_time` (la `issued_at` del desbloqueo si se acepta, aunque sea menor; la misma si se rechaza) y `schema_valid`. Entre ellos: los dos bordes de la hora local, firma alterada, otra instalación, otra activación, otra licencia, vencido, `unlock_id` repetido, contenido no exacto y el `typ` cruzado en los dos sentidos |
| `request_conflicts` | El reintento de §8.7, documentado paso por paso (`steps`, numerados desde 0): dos `activate` con el mismo `request_id`, desafíos distintos y pruebas válidas; la segunda espera `409 REQUEST_CONFLICT`, sin verificar su prueba ni consumir su desafío; un reintento idéntico recibe la misma respuesta que el paso 0; y un `request_id` nuevo con el desafío nuevo funciona. Cada paso trae `challenge` (con su `server_time`), `proof_message`, `request`, `request_json`, `expected_status`, `expected_error` (`code`, `request_id` y `details`; `message` es informativo) y `expected_same_response_as_step` |
| `cloud_charges` | 25 cobros de ADEL POS Cloud (§11.5), calculados a mano. Formato abajo |

Además, cada licencia está en `fixtures/licenses/<nombre>.lic`, cada solicitud en `fixtures/requests/<acción>.licreq` y cada desbloqueo válido en `fixtures/unlocks/<nombre>.unlock`, tal como viajan.

Los casos del ciclo comercial se agregaron en la etapa 3, los de la transferencia por autoservicio en la etapa 4 y los de la 1.1 en la etapa 6. Los valores esperados de fechas, bonificaciones y cobros están calculados a mano.

```sh
php contracts/v1/generate-fixtures.php           # vuelve a escribir fixtures/
php contracts/v1/generate-fixtures.php --check   # comprueba que nada cambió
```

El generador no usa el código del servidor: arma cada contenido a mano, con sus valores esperados. Las pruebas (`tests/Unit/ContractFilesTest.php`) comparan después el servidor contra estos archivos: firma los mismos bytes, calcula las mismas fechas y valida igual que el esquema.

### Formato de `cloud_charges`

```json
{
  "name": "primer pago en suscripción, periodo de 30 días",
  "description": "El cálculo a mano, en palabras.",
  "time_zone": "America/Monterrey",
  "monthly_price": "300.00",
  "license": {
    "license_type": "subscription",
    "expires_at": "2027-11-16T16:00:00.000000Z",
    "anchor_day": 16,
    "anchor_local_time": "10:00:00.000000"
  },
  "addon": null,
  "paid_at": "2026-12-01T18:00:00.000000Z",
  "expected": {
    "result": "charged",
    "reason": null,
    "kind": "first",
    "prorated": true,
    "days_remaining": 15,
    "days_period": 30,
    "amount": "150.00",
    "covers_from": "2026-12-01T18:00:00.000000Z",
    "until": "2026-12-16T16:00:00.000000Z",
    "anchor_day": 16,
    "anchor_local_time": "10:00:00.000000"
  }
}
```

- `monthly_price`: el precio mensual del agregado, o `null` si está vacío; entonces `amount` también es `null`.
- `license`: en suscripción, su vencimiento y su ancla (de ella salen los cortes); en perpetua, solo `{ "license_type": "perpetual" }`.
- `addon`: `null` en el primer pago. En los siguientes, el agregado vigente: `until` y el ancla de sus cortes (en suscripción, la de la licencia; en perpetua, la del agregado).
- `expected.result`: `charged`, o `refused` con `reason: "exceeds_license_period"` cuando en una suscripción el `until` pasaría de `expires_at` (igual sí se permite). En un pago rechazado, los demás campos son el cálculo que lo hizo rechazar.
- `expected.kind`: `first` (primer pago), `next` (antes de `until + 5 × 24 h`, exclusivo) o `late` (desde ese límite).
- `expected.prorated`, `days_remaining` y `days_period`: el cobro proporcional de una suscripción (primer pago o fuera de tolerancia); `null` si no es proporcional.
- `expected.covers_from` y `until`: desde dónde cubre el pago (el pago, o el `until` anterior si se pagó en tiempo) y hasta dónde.
- `expected.anchor_day` y `anchor_local_time`: el ancla con la que quedan los cortes.

Incluye los periodos de 28, 29, 30 y 31 días, el pago el mismo día del corte (antes y después de su hora) y el día anterior, los pagos siguientes en tiempo y fuera de tolerancia en suscripción y en perpetua (con los bordes del límite), el tope de `expires_at` (igual y pasado, en el primer pago y en el siguiente), el día ancla 31, el precio vacío, y los cambios de horario de Nueva York: un corte a las 02:30 que no existe y una hora repetida.

## Verificador de referencia

`verify/` es un módulo de Go sin dependencias externas. Aplica lo que debe aplicar el servidor Go del restaurante antes de aceptar una licencia (sección 10) y para calcular su estado (sección 5.6), la regla de «función activa» (sección 4.1) y la verificación de un desbloqueo de hora (sección 9.3). ADEL POS Cloud usa las mismas reglas (sección 10.1).

**Licencia:**

1. Encabezado exacto `{"alg":"EdDSA","kid":"<kid>","typ":"adelpos-lic+jws"}`. Un desbloqueo (`adelpos-unlock+jws`) nunca pasa como licencia.
2. `kid` de confianza **para el entorno de esa versión**: una versión de producción no incluye llaves de prueba.
3. Firma Ed25519.
4. Contenido de la sección 4: campos obligatorios, tipos y formatos. `product_id` es `adel_pos`. Los campos desconocidos se ignoran. Una `schema_version` que no empieza con `1.` es incompatible. Un valor de `features` distinto de `true` rechaza la licencia. Con `"1.0"`, `feature_terms` se trata como `{}` aunque llegue; desde `"1.1"` es obligatorio y debe ser un objeto, pero lo que tenga adentro nunca rechaza la licencia.
5. `environment` igual al entorno de la llave que firmó.
6. `server_id` e `installation_public_key` exactamente los de la instalación.
7. `license_revision` mayor que la más alta ya aceptada para ese `license_id`. Una revisión igual solo se acepta si es idéntica byte por byte.
8. Estado temporal con `ahora_efectivo = máximo(reloj local, última hora confiable)`.

**Función** (`EvaluateFeature`): activa en un instante si la licencia está `active`, su estado temporal es vigente o tolerancia, la clave está en `features` y en `feature_terms` con una condición bien formada (exactamente `source`, `until` y `grace_days`; `source` de texto no vacío, `until` con el formato de la sección 3, `grace_days` de 0 a 30; una `source` desconocida no apaga la función), y el instante es anterior a `until + grace_days × 86 400 s`. Una condición con problemas deja inactiva solo esa función. Es genérica: quien la usa pregunta por las funciones que conoce (en V1.1, `cloud`).

**Desbloqueo de hora** (`VerifyUnlock`): encabezado exacto con `"typ":"adelpos-unlock+jws"`, `kid` de confianza del entorno, firma, contenido exacto de la sección 9.3 (los diez campos y ninguno más), `environment` de la llave, la instalación, la licencia y la activación de la licencia aceptada más reciente, un `unlock_id` nunca usado y la hora local del equipo en `[issued_at − 10 min, expires_at)`: el primer extremo se incluye y `expires_at` no, como todos los vencimientos del contrato. Al aceptarlo, la última hora confiable pasa a ser su `issued_at`, aunque sea menor.

| Archivo | Contenido |
| --- | --- |
| `verify/license.go` | `Verifier.Verify`: los pasos 1 a 7 |
| `verify/state.go` | `TemporalState` y `EffectiveNow`: el paso 8 |
| `verify/features.go` | `EvaluateFeature` y la lectura de `feature_terms` |
| `verify/unlock.go` | `Verifier.VerifyUnlock` y `TrustedTimeAfterUnlock` |
| `verify/protocol.go` | Mensaje y firma de la prueba de posesión, y verificación de una solicitud `.licreq` |
| `verify/main.go` | Ejecuta todos los casos de `fixtures/vectors.json` y compara cada resultado con el esperado |

```sh
env GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go run -C contracts/v1/verify . ../fixtures/vectors.json
```

Imprime un resumen de los casos de la 1.0 y otro de los de la 1.1. Las fechas (`dates`), las bonificaciones (`credits`) y los cobros de ADEL POS Cloud (`cloud_charges`) no los ejecuta el verificador: **los calcula únicamente el servidor de licencias** (sección 5). Las comprueba la suite de PHP contra el motor de fechas y contra `Domain\Credit`. Del reintento (`request_conflicts`), el verificador comprueba que las pruebas de posesión sean válidas; la respuesta del servidor la comprueban sus pruebas.

No es un validador de producción. Es código de referencia para la etapa de integración de AD-EL POS y para ADEL POS Cloud: se puede copiar y adaptar. Quedan fuera las partes que el contrato deja a AD-EL POS, como guardar de forma persistente la licencia, la revisión aceptada, la última hora confiable y los `unlock_id` usados, o decidir cuándo la hora es «no confiable».

### Compatibilidad con el verificador de la 1.0

Una versión de AD-EL POS que solo conoce la 1.0 debe aceptar las licencias 1.1, con y sin ADEL POS Cloud. `tests/Unit/LegacyVerifierCompatibilityTest.php` lo comprueba con el verificador real de esa versión:

1. Saca `contracts/v1/verify/` de la etiqueta `v1.0.0` (`git archive v1.0.0 contracts/v1/verify`) a una carpeta temporal.
2. Escribe ahí un `vectors.json` con el formato de la 1.0: las licencias de `legacy_compatibility.accepted_licenses` como licencias válidas, con sus archivos `.lic`, y `rejected_licenses` como casos negativos.
3. Lo corre con Go sin red y exige que todo pase. Como control, cambia un bit de la firma de una licencia y exige que el mismo verificador la rechace.
4. Borra la carpeta temporal.

```sh
php vendor/bin/phpunit tests/Unit/LegacyVerifierCompatibilityTest.php
```

Se marca como omitida si no hay `go` o si el repositorio no tiene la etiqueta `v1.0.0`. **Si algún día falla, no se cambia nada para que pase:** rompería a las instalaciones 1.0 y es una decisión del propietario.

## Transferencia por autoservicio, desde AD-EL POS

La licencia vale para una sola computadora principal a la vez (sección 1). Cuando el restaurante cambia de computadora, AD-EL POS puede moverla sin soporte (sección 8.4):

1. **Activar en la computadora nueva.** Si la licencia ya está activa en otra, la respuesta es `409 ACTIVATION_LIMIT` con `details.transfer_available`:
   - `true`: la transferencia por autoservicio está disponible. AD-EL POS puede ofrecer «Transferir la licencia a esta computadora».
   - `false`: ya hay una transferencia pendiente de confirmar. AD-EL POS muestra «Comunícate con soporte».
2. **Transferir.** Un desafío con `action: "transfer"` y `activation_id: null`, y `POST /v1/activations/transfer` con los mismos campos que activar. La respuesta exitosa es igual a la de activar: la revisión `active` de la activación nueva, con **las mismas fechas, funciones y condiciones** de la licencia. Transferir nunca reinicia, extiende ni cambia las fechas: una prueba o suscripción vencida sigue vencida.
3. **`409 TRANSFER_LIMIT`.** Ya hay una transferencia por autoservicio pendiente de confirmar. AD-EL POS muestra «Comunícate con soporte»; cada intento suma a una alerta en el panel del propietario. Mientras la transferencia siga pendiente, volver a intentarlo da la misma respuesta.
4. **La computadora anterior conoce su cierre al consultar.** En su siguiente `refresh` (o `deactivate`) recibe su revisión de cierre `revoked` / `transferred`, que tiene un número de revisión mayor que el que ya aceptó, y deja de operar con la licencia. Esa consulta confirma la transferencia y el contador vuelve a 0. Sin internet, la confirma la aprobación de su `.licreq` de `renew` o `deactivate`.
5. **Si la computadora anterior nunca vuelve** (por ejemplo, se dañó), el propietario libera el contador desde el panel.

Para el verificador, la computadora nueva acepta su primera revisión de una licencia que ya tenía revisiones (no ha aceptado ninguna de ese `license_id`), y la anterior acepta su cierre porque es mayor que la que tenía. La revisión de la nueva nunca sirve en la anterior: es de otra instalación.

Mientras la computadora anterior no consulte, sigue funcionando con su última revisión: hasta su vencimiento, o para siempre si es perpetua. Es una limitación conocida del contrato (secciones 9.2 y 12).

## Relación con el código del servidor

| En el contrato | En el servidor | Prueba que los compara |
| --- | --- | --- |
| `license.schema.json` | `src/Domain/LicenseContent.php`, que valida todo contenido antes de firmarlo | Cada regla del validador está en el esquema, salvo las que un esquema no puede expresar: fechas cruzadas, calendario real, seis decimales exactos, el orden de los campos y que `features` y `feature_terms` tengan las mismas claves |
| Rutas de `openapi.yaml` | `ApiKernel::ROUTES` | Deben ser las mismas |
| Peticiones de `openapi.yaml` | `Protocol::REQUEST_FIELDS` | Mismos campos, en el mismo orden |
| Formato de `license_key` en `openapi.yaml` | `ActivationCode::normalize` | Coinciden en una lista de códigos válidos y mal formados |
| Errores de `openapi.yaml` | `ApiProblem::STATUS` | Mismos códigos y HTTP |
| Respuestas de `openapi.yaml` | Respuestas reales de la API, incluido el `server_time` del desafío | Las pruebas de integración validan cada respuesta |
