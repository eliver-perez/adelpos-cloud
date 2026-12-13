# Reanudar — estado para la siguiente sesión

## 1. Etapa y prompt vigente

**Contrato `1.1.1` — El identificador de la sucursal en la conexión automática** (programa y contrato en
`1.1.1`, sin candidata). Prompt: `docs/ETAPAS/CONTRATO_V1_1_1_BRANCH_ID.md` (90 líneas, se lee completo). Empieza
sobre el commit `01a39b7` (`1.1.0`).

**Límite:** solo agrega. Los mensajes firmados y `auto_link_proofs` **no cambian**; si algo obliga a cambiarlos,
detenerse y avisar al propietario. No tocar nada fuera del prompt.

## 2. Plan

1. [x] Leer el prompt, reescribir este archivo y comprobar la línea base.
2. [x] Decisiones en `docs/DECISIONS.md` (D-146 en adelante).
3. [x] Servicio: `branch_id` en `link` de la consulta (`ready`, `already_linked`, `replacement_pending_approval`)
       y en la respuesta `200` de `POST /api/v1/links/auto`; `expected_branch_id` opcional en la vinculación
       (formato → `400`; distinto → `409 branch_mismatch` después de la comprobación 6, sin escribir nada);
       código nuevo en la referencia (`errors.go`, `messages.go`).
4. [x] Pruebas de integración (`internal/integration/autolink_test.go`) y de tipos (`internal/wire/wire_test.go`).
5. [x] Cliente de referencia (`client.go`) y simulador (`tools/pos-simulator/sim/commands.go`): manda
       `expected_branch_id`.
6. [x] Contrato 5 bis, 7.2, 17 (sección de la `1.1.1`); `CAMBIOS.md`; esquemas (`responses`, `requests`,
       `error`), `openapi.yaml` (ejemplo de `branch_mismatch`).
7. [x] Versión `1.1.1`: `record-types.json`, vectores, referencia (`doc.go`), `tools/contract-schemas`,
       programa (`internal/cli/cli.go`, `web/admin/package.json`); guía de integración 1 bis; paso 18 de
       `docs/DEPLOY_TEST_UBUNTU_24_04.md`.
8. [x] Comprobaciones: pruebas completas, integración con `-race`, referencia, contrato contra el servicio, panel,
       `scripts/e2e-local.sh`.
9. [x] Entrega: `AVANCE.md` (resultado, lo del propietario, mensaje para AD-EL POS, SHA-256) y este archivo.

## 3. En curso

**Etapa terminada** el 13 de diciembre de 2026. Nada a medias: todo compila y pasa (resultados en `AVANCE.md`,
sección «Contrato `1.1.1` — …», «Cómo se probó»). `auto_link_proofs` no cambió. SHA-256 del contrato:
`431519116899bde24acb97e002a16d277e62d30d7360e3d2396428be44588efb`.

## 4. Siguiente

Lo que le toca al propietario (`AVANCE.md`, «Lo que le toca al propietario» de la `1.1.1`): commit con el mensaje
listo, etiqueta anotada `v1.1.1` (`git rev-parse v1.1.1^{commit}` para el mensaje de AD-EL POS), paso 18 del VPS y
llevar el mensaje a AD-EL POS. Después: AD-EL POS hace su etapa N3 contra la `1.1.1`. La siguiente etapa de la nube
(el portal) necesita su propio prompt en `docs/ETAPAS/`; con él, se reescribe este archivo.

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

D-146 a D-150 (este cambio). D-001 a D-145 de etapas anteriores.

## 7. Problemas abiertos

- `assets/marca/isotipo.png` mide 128 × 128: los íconos de 180, 192 y 512 px salen ampliados (D-133).
- Pendientes del propietario desde etapas anteriores: copia de los respaldos fuera del VPS y el límite de 60
  desafíos por minuto (`AVANCE.md`).
- `branch_id` no se agregó a `POST /api/v1/links` ni a `GET /api/v1/status` (D-146): si AD-EL POS lo pide, sería
  otra `1.1.x` que solo agrega.
