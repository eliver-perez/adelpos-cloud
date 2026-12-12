# Reanudar — estado para la siguiente sesión

## 1. Etapa y prompt vigente

**Etapa 3, cierre — Contrato `1.1.0` definitivo** (programa y contrato en `1.1.0`, sin otra candidata). Prompt:
`docs/ETAPAS/ETAPA_3_CIERRE_CONTRATO_V1_1_0.md` (110 líneas, se lee completo). Fuente:
`docs/referencia/RESPUESTA_CONTRATO_NUBE_1_1_RC1.md` (respuesta de AD-EL POS a la `1.1.0-rc.1`; las correcciones
1 a 6 están al principio, líneas 24-147; la sugerencia del panel en 5.1, líneas 316-321; las preguntas de 16.4 en la
sección 4, líneas 222-283). Empieza sobre el commit `65f69d7` (`1.1.0-rc.2`).

**Límite:** solo los cambios del prompt. Si hace falta otro cambio del contrato que AD-EL POS no revisó, no se
aplica: se anota en `AVANCE.md` para el propietario. Si cambia algo de `auto_link_proofs` en los vectores, detenerse
y avisar al propietario.

## 2. Plan

1. [x] Leer el prompt y la respuesta, reescribir este archivo y comprobar la línea base (pasa todo, 12/12/2026).
2. [x] Decisiones del propietario y de este cierre en `docs/DECISIONS.md` (D-138 en adelante).
3. [x] Corrección 2 en el servicio: la comprobación 6 separa `404 branch_not_ready` (no existe) de
       `403 account_suspended` (sucursal o cuenta suspendida), en la consulta y en la vinculación; pruebas.
4. [x] Corrección 1 en el servicio: `link` con `replacement_pending_approval` (`replaces_installation: true`),
       campo `replacement` (última solicitud de este par) y los dos textos de la consulta; pruebas de cada caso.
5. [x] Panel: migración nueva (revisión, `activation_id` e IP en las solicitudes de reemplazo), guardarlas, mostrarlas
       en el detalle de la sucursal («sin dato» si faltan), IP en la bitácora y en la alerta
       `link_replacement_requested`; capturas a 375 y 1280 px.
6. [x] Contrato y referencia: 5 bis.5, 5 bis.6, 7.2, `responses.schema.json`, `openapi.yaml`, `reference/` (errors,
       messages, client); guía 1 bis.1, 1 bis.3, 1 bis.4, 1 bis.5, 9 y 16.4 (correcciones 1 a 5 y las respuestas).
7. [x] Versión `1.1.0`: contrato 17.4, `CAMBIOS.md`, esquemas, `record-types.json`, vectores y referencia
       regenerados (sin cambio en `auto_link_proofs`), programa (`internal/cli/cli.go`, `web/admin/package.json`) y
       paso 17 de `docs/DEPLOY_TEST_UBUNTU_24_04.md`.
8. [x] Comprobaciones: pruebas completas, integración con `-race`, referencia, contrato contra el servicio, panel,
       `scripts/e2e-local.sh`.
9. [x] Entrega: `AVANCE.md` (resultado, lo del propietario, mensaje para AD-EL POS, SHA-256) y este archivo
       («Etapa terminada»).

## 3. En curso

**Etapa terminada** el 12 de diciembre de 2026. Nada a medias: todo compila y pasa (resultados en `AVANCE.md`,
sección «Etapa 3, cierre — Contrato `1.1.0` definitivo», «Revisión de cierre»). `auto_link_proofs` no cambió.
SHA-256 del contrato: `2404c17374c9f78f48757bbb4b6e88a7f77b4723b27e86688fa3c2d7fb502dfe`.

## 4. Siguiente

Lo que le toca al propietario (`AVANCE.md`, «Lo que le toca al propietario»): commit con el mensaje listo, etiqueta
anotada `v1.1.0` (`git rev-parse v1.1.0^{commit}` para el mensaje de AD-EL POS), paso 17 del VPS y llevar el
mensaje a AD-EL POS. Después: AD-EL POS hace su etapa N3 contra la `1.1.0`. La siguiente etapa de la nube (el portal)
necesita su propio prompt en `docs/ETAPAS/`; con él, se reescribe este archivo.

## 5. Comandos

- Base local: `scripts/dev-db.sh start` (clúster propio en `./.local/pgdata`, 127.0.0.1:55710; `stop`, `status`,
  `psql [dev|test|e2e]`, `url <base> <app|owner>`, `e2e-reset`, `destroy --yes`).
- Compilar y revisar: `gofmt -l . && go build ./... && go vet ./...`.
- Pruebas: `ADELCLOUD_REQUIRE_DB=1 go test ./...`; referencia: `cd contracts/v1/reference && go test ./...`.
- Panel (navegador): `scripts/build-panel.sh` (o `cd web/admin && npm run build`; solo tipos: `npx tsc --noEmit`).
  Lo compilado (`web/admin/dist/`) va dentro del programa; su prueba: `go test ./web/admin/`.
- Punta a punta: `scripts/e2e-local.sh` (deja todo en `.local/e2e/`).
- Hay un clúster de AD-EL POS corriendo en la Mac (`/Library/Application Support/AD-EL POS/postgres`): **no se
  toca**.

## 6. Decisiones

D-138 a D-145 (este cierre). D-001 a D-137 de etapas anteriores.

## 7. Problemas abiertos

- `assets/marca/isotipo.png` mide 128 × 128: los íconos de 180, 192 y 512 px salen ampliados (D-133).
- Pendientes del propietario desde etapas anteriores: copia de los respaldos fuera del VPS y el límite de 60
  desafíos por minuto (`AVANCE.md`).
- Dos precisiones del contrato que AD-EL POS no revisó (D-142: qué solicitud trae `replacement`; D-143:
  `account_suspended` no ofrece la clave). Van en el mensaje para AD-EL POS; si pide otra cosa, sería una `1.1.x`.
