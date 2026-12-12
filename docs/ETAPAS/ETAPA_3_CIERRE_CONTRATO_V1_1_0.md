# Etapa 3, cierre — Contrato `1.1.0` definitivo

**Versión que deja este cierre:** el programa y el contrato en **`1.1.0`**. No hay otra candidata.
**Guarda este archivo en:** `docs/ETAPAS/ETAPA_3_CIERRE_CONTRATO_V1_1_0.md`.
**Fuente:** `docs/referencia/RESPUESTA_CONTRATO_NUBE_1_1_RC1.md`, la respuesta de AD-EL POS a la candidata
`1.1.0-rc.1` (el propietario la deja en esa ruta). Las correcciones se citan por su número en esa respuesta.

Sigue `CLAUDE.md` y reescribe `docs/REANUDAR.md` con el plan antes de empezar. Anota cada decisión en
`docs/DECISIONS.md`, a partir de la siguiente libre.

**Límite de este cierre:** solo se aplican los cambios de este documento. Si al aplicarlos encuentras que hace falta
otro cambio del contrato que AD-EL POS no revisó, **no lo apliques**: anótalo en `AVANCE.md` para el propietario.

---

## 1. Decisiones del propietario (12/12/2026)

Anótalas en `docs/DECISIONS.md`:

1. **Correcciones 1, 3, 4, 5 y 6:** se aplican **como las propone AD-EL POS**, con sus textos.
2. **Corrección 2:** se aplica con la **segunda opción** de la respuesta (abajo, sección 3).
3. **El texto de `account_suspended` no cambia** en ningún lugar: sigue siendo el de hoy en la tabla 7.2.
4. **Panel:** la sugerencia de la sección 5.1 de la respuesta se adopta (abajo, sección 4).

## 2. Corrección 1, la más importante

**Regla:** ningún botón que llame a `POST /api/v1/links/auto` puede vincular sin que la persona haya visto el aviso
con *Cuenta — Sucursal*. Aplica todo lo que propone la corrección 1:

- **5 bis.6, campo `link`:** también trae los nombres con `rejected` por `replacement_pending_approval`, con
  `replaces_installation: true`. Con los demás `rejected`, `null`. El esquema `AutoLinkCheckResponse` lo permite
  solo con ese código.
- **Campo nuevo y opcional `replacement`** en la respuesta de la consulta, solo con `replacement_pending_approval`:
  la última solicitud de **este** par en esa sucursal, `{ "status": "pending" | "rejected" | "expired",
  "requested_at": instante, "decided_at": instante o null }`, o `null` si nunca la pidió. Defínelo en el contrato, en
  `responses.schema.json`, en `openapi.yaml` (con el ejemplo `autoLinkCheckReplacementPending` corregido) y en la
  referencia.
- **El texto de la consulta para ese código,** sin hablar en pasado, con los dos textos que propone la respuesta
  (sin solicitud pendiente y con una pendiente). En 5 bis.6 y en 7.2, la frase de que en la consulta ese código
  trae otro texto porque la consulta no guarda la solicitud. La vinculación conserva su texto de hoy.
- **Guía 1 bis.3, 1 bis.4 y 1 bis.5:** la regla de los tres botones («Aceptar y conectar», «Recuperar la conexión»
  y «Pedir el cambio») con el aviso y *Cuenta — Sucursal*; el renglón de `replacement_pending_approval` con el
  destino y el aviso; el de `already_linked` sin «El aviso solo si no está aceptado en esta base».

El servicio debe responder exactamente eso. Pruebas: los nombres y `replacement` en cada caso (nunca pedida,
pendiente, rechazada, vencida, aprobada en vigor, que responde `ready` como hoy), y el texto de la consulta en los
dos casos.

## 3. Corrección 2: `branch_not_ready` y `account_suspended`

La comprobación 6 de 5 bis.5 se separa:

- **la sucursal con ese `license_id` no existe** → `404 branch_not_ready`, con su texto de hoy;
- **existe, pero ella o su cuenta están suspendidas** → **`403 account_suspended`**, el código que ya existe, con
  su texto de hoy (sin cambiarlo).

Va igual en la consulta (`rejected` con ese error) y en la vinculación. Actualiza el contrato 5 bis.5 y 7.2 (que
`branch_not_ready` diga solo «no existe»), `reference/errors.go`, `openapi.yaml`, la guía 1 bis.3 (qué muestra el
punto de venta con `account_suspended` en la conexión automática: el `message` y nada que vincule) y las pruebas
(`internal/integration/autolink_test.go`: sucursal suspendida y cuenta suspendida dan `account_suspended`).

## 4. Panel: más datos en las solicitudes de reemplazo

Guarda y muestra en cada solicitud de reemplazo:

- la **revisión** y el **`activation_id`** de la licencia presentada;
- la **dirección IP** de la petición (la misma que usa el límite de intentos).

Migración nueva para las columnas. Las solicitudes que ya existan quedan con esos datos vacíos y el panel lo muestra
como «sin dato». Se ven en el detalle de la sucursal, junto a lo que ya muestra. La IP también va en la bitácora
y en el detalle de la alerta `link_replacement_requested`. Revisa la vista en 375 px y 1280 px.

## 5. Correcciones 3 a 6

Solo textos, como las propone la respuesta:

- **3:** guía 1 bis.3, renglón de `cloud_inactive`.
- **4:** contrato 5 bis.5 (la viñeta de cuándo se ofrece la clave) y guía 1 bis.3, 1 bis.5 y 9: con
  `installation_linked_elsewhere` y con `license_invalid` no se ofrece la clave, sino lo que dice la respuesta.
- **5:** guía 1 bis.1 (líneas 187 y 192 de la candidata) y 16.4: quitar «y al arrancar».
- **6:** `reference/messages.go`, «secciones 5, 5 bis y 6».

Las cuatro preguntas de la guía 16.4 ya están contestadas en la sección 4 de la respuesta: pon en la guía lo que
decidió AD-EL POS en cada una, como se hizo en la `1.0.0`.

## 6. La versión `1.1.0`

- Programa y contrato en `1.1.0`: contrato 17.4 (cómo se llegó a la `1.1.0`, con estas correcciones),
  `contracts/v1/CAMBIOS.md` (sección de la `1.1.0`, con lo que cambió desde la candidata), esquemas, `openapi.yaml`,
  `record-types.json`, vectores y referencia regenerados.
- **Vectores:** los mensajes firmados no cambian. Si algo de `auto_link_proofs` cambiara, detente y avísale al
  propietario antes de seguir.
- `docs/DEPLOY_TEST_UBUNTU_24_04.md`: paso **17, «Actualizar de 1.1.0-rc.2 a 1.1.0»**, como el 15 (respaldo antes,
  programa, migración, reiniciar la API y el panel, comprobar y volver atrás).

## 7. Comprobaciones

Todo lo de la etapa 3 sigue pasando: las pruebas completas, la integración con `-race`, la referencia del contrato,
la validación del contrato contra el servicio, la compilación del panel y `scripts/e2e-local.sh`.

## 8. Entrega

En `AVANCE.md`, una sección para este cierre con el resultado de las comprobaciones y:

- **Lo que le toca al propietario:** el commit (mensaje listo) y la etiqueta `v1.1.0`, y el paso 17 del VPS.
  **No hagas commit, etiqueta ni push.**
- **El mensaje para AD-EL POS**, listo para pegar: la `1.1.0` definitiva, cómo quedó cada corrección (una línea
  cada una), dónde leerlo y que ya puede hacer su etapa N3. Con un hueco para el commit de la etiqueta.
- **El SHA-256 del contrato.**
- Para el commit de la etiqueta, indica el comando `git rev-parse v1.1.0^{commit}` (la etiqueta es anotada).
