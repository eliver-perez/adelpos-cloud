# Contrato `1.1.1` — El identificador de la sucursal en la conexión automática

**Versión que deja este cambio:** el programa y el contrato en **`1.1.1`**, sin candidata.
**Guarda este archivo en:** `docs/ETAPAS/CONTRATO_V1_1_1_BRANCH_ID.md`.

Es un cambio chico y **solo agrega**: un punto de venta que no lo use sigue funcionando igual. Sigue `CLAUDE.md`,
reescribe `docs/REANUDAR.md` con el plan y anota las decisiones en `docs/DECISIONS.md`, a partir de la siguiente
libre. No toques nada fuera de lo que dice este documento.

---

## 1. Por qué

AD-EL POS confirma el destino de la conexión automática con el nombre de la cuenta y el de la sucursal que le dio
la consulta. Si el propietario renombra la sucursal entre la consulta y el botón, AD-EL POS cancela la conexión sin
necesidad. Si el propietario mueve la licencia a otra sucursal en ese momento, el identificador lo detecta siempre;
el nombre, no siempre.

## 2. Lo que cambia

### 2.1 La consulta trae `branch_id`

En la respuesta de `POST /api/v1/links/auto/check`, el objeto `link` trae también **`branch_id`** (UUID de la
sucursal) en todos los casos en que hoy trae los nombres: `ready`, `already_linked` y `rejected` por
`replacement_pending_approval`. En la respuesta `200` de `POST /api/v1/links/auto`, el objeto `link` también lo
trae.

### 2.2 `expected_branch_id` opcional al vincular

`POST /api/v1/links/auto` acepta un campo opcional **`expected_branch_id`** (UUID). Si no viene, todo sigue igual.

- **No entra en el mensaje firmado.** Es una comprobación que pide el propio punto de venta para no conectarse a
  otro destino; cambiarlo en el camino solo puede provocar un rechazo, nunca un acceso. Los mensajes firmados y los
  vectores de `auto_link_proofs` **no cambian**. Si algo te obliga a cambiarlos, detente y avísale al propietario.
- **Dónde se comprueba:** justo después de la comprobación 6 de 5 bis.5 (la sucursal de ese `license_id` existe y
  está activa) y antes de la 7. Si viene y no es el `branch_id` de esa sucursal → **`409 branch_mismatch`**.
- **El rechazo no deja nada escrito:** no guarda solicitud de reemplazo, no crea alertas, no consume nada más que
  el desafío. Cuenta para el límite de intentos rechazados por IP, igual que los demás.
- Con formato inválido → `400 invalid_request`, como cualquier campo.
- `POST /api/v1/links/auto/check` no lo acepta ni lo necesita: si lo recibe, se ignora como cualquier campo
  desconocido (o como hagan hoy las rutas con campos de más; sé consistente).

### 2.3 El código nuevo

| HTTP | Código | Reintentable | Qué hace el punto de venta | `message` |
| --- | --- | --- | --- | --- |
| 409 | `branch_mismatch` | `false` | Vuelve a consultar y muestra el destino nuevo con su aviso; nunca vincula sin que la persona vuelva a aceptar | La sucursal cambió desde que revisaste. Vuelve a revisar antes de conectar. |

`details` vacío: no dice cuál es la sucursal actual (la consulta ya da eso).

## 3. Lo que hay que dejar

- **Contrato:** 5 bis (2.1 y 2.2), 7.2 (el código), 17 (sección de la `1.1.1`: qué cambió y que solo agrega).
  `contracts/v1/CAMBIOS.md`: sección «De la `1.1.0` a la `1.1.1`».
- `responses.schema.json`, el esquema de la petición, `error.schema.json`, `openapi.yaml` (con un ejemplo de
  `branch_mismatch`), `reference/` y `record-types.json` / vectores con la versión nueva (solo cambian
  `contract` y `fixture_version`).
- **Guía de integración** (`docs/INTEGRACION_ADEL_POS.md`), 1 bis: el punto de venta guarda el `branch_id` de la
  consulta, lo manda como `expected_branch_id` en los tres botones, y confirma el destino por el identificador, no
  por el nombre (con un nombre cambiado y el mismo `branch_id`, muestra el nombre nuevo y sigue). Qué hacer con
  `branch_mismatch`.
- **Simulador:** manda `expected_branch_id`.
- **Pruebas:** `branch_id` en la consulta en los tres casos y en la respuesta de vincular; sin `expected_branch_id`
  funciona como hoy; con el correcto vincula; con otro da `branch_mismatch` sin escribir nada (ni solicitud de
  reemplazo, ni alerta, ni vinculación); con formato inválido da `400`; la sucursal renombrada con el mismo
  `branch_id` vincula.
- **Guía de instalación:** paso **18, «Actualizar de 1.1.0 a 1.1.1»**. Si no hay migración, es solo cambiar el
  programa y reiniciar la API y el panel; dilo así.

## 4. Comprobaciones

Todo lo que ya pasaba: pruebas completas, integración con `-race`, la referencia, la validación del contrato contra
el servicio, la compilación del panel y `scripts/e2e-local.sh`.

## 5. Entrega

En `AVANCE.md`, una sección corta con el resultado y:

- **Lo que le toca al propietario:** el commit (mensaje listo), la etiqueta anotada `v1.1.1` y el paso 18 del VPS.
  **No hagas commit, etiqueta ni push.**
- **El mensaje para AD-EL POS**, listo para pegar y corto: que su petición entró en la `1.1.1`, qué cambió, dónde
  leerlo y qué ajustar en su N3. Con un hueco para el commit (`git rev-parse v1.1.1^{commit}`).
- **El SHA-256 del contrato.**
