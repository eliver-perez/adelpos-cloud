# Reanudar — estado para la siguiente sesión

## 1. Etapa y prompt vigente

**Etapa terminada:** la etapa 2, contrato `1.0.0-rc.2` (candidata 2) y correcciones de la instalación, el 4 de
diciembre de 2026. Prompt: `docs/ETAPAS/ETAPA_2_CONTRATO_V1_0_0_Y_CORRECCIONES.md`.

El código de la etapa 2 está **sin subir**: el commit y la etiqueta `v1.0.0-rc.2` los hace el propietario. Hasta
entonces `git status` muestra todo como modificado o nuevo, y es correcto. La etapa 1 es el commit `a8346e6`
(`v1.0.0-rc.1`), instalada en el VPS.

No hay prompt de una etapa 3. Lo que sigue es corto y está en «Siguiente».

## 2. Plan

Los 13 pasos de la etapa 2, todos hechos:

1. [x] Leer el prompt y las respuestas, y comprobar la línea base.
2. [x] Decisiones del propietario (D-087 a D-093).
3. [x] Versionar `docs/` (sin secretos) y corregir los enlaces.
4. [x] Tipos y columnas del contrato (C6.4, C7, C8, C9, C12): `tools/contract-schemas` y lo generado.
5. [x] El documento del contrato y sus piezas a mano (C1 a C16, salvo C13), con la versión `1.0.0-rc.2`.
6. [x] Servicio: el historial reemplazado (migración `0002`, `internal/ingest/legacy.go`, D-099).
7. [x] Servicio: revisión de C2 y C3 (D-097 y D-100).
8. [x] Vectores: 7 escenarios y 9 casos nuevos, recorridos por HTTP.
9. [x] Simulador y `scripts/e2e-local.sh` (23 pasos; D-101 a D-103).
10. [x] Instalación: el respaldo como `postgres` (D-104) y el paso 14 de la guía.
11. [x] Guía de integración reescrita, y la consulta de entorno en la referencia y el simulador (D-105).
12. [x] Documentos: `contracts/v1/CAMBIOS.md`, `docs/ARQUITECTURA.md`, `docs/SECURITY.md`, `README.md`, `AVANCE.md`.
13. [x] Cierre: la revisión del prompt §8.1 completa, con la prueba de volumen, y la entrega de §8.2. Los
        resultados están en `AVANCE.md`, «Etapa 2».

## 3. En curso

Nada. La etapa está entregada, compila y sus pruebas pasan. Se espera:

- **Al propietario:** revisar y subir (commit y etiqueta `v1.0.0-rc.2`), actualizar el VPS con el paso 14 de
  `docs/DEPLOY_TEST_UBUNTU_24_04.md`, y llevar a la conversación de AD-EL POS el mensaje de la entrega. El
  mensaje de commit y ese mensaje están en `AVANCE.md`, «Textos de la entrega».
- **A AD-EL POS:** que confirme la candidata 2 con `contracts/v1/CAMBIOS.md`, o que pida correcciones.

## 4. Siguiente

**Pregunta primero al propietario cuál de los dos casos es.** No empieces ninguno por tu cuenta.

### A. AD-EL POS confirmó: el cierre como `v1.0.0` (prompt §8.3, D-093)

Un commit mínimo: cambia el número de versión y nada más. Lo que AD-EL POS confirmó debe ser lo que se publica.

1. Comprueba la línea base (compila y pruebas) y que el propietario ya subió la `rc.2`.
2. Cambia `1.0.0-rc.2` por `1.0.0`, a mano, en:
   - `contracts/v1/reference/doc.go` (`ContractVersion`): de ahí la toman los vectores;
   - `tools/contract-schemas/main.go` (`contractVersion`): de ahí la toma `schemas/record-types.json`;
   - `internal/cli/cli.go` (`Version`): es lo que dice `adelcloud version`;
   - `contracts/v1/openapi.yaml`: `info.version` y el primer renglón de su descripción;
   - `contracts/v1/CONTRATO_NUBE_ADEL_POS.md`: la cabecera y la sección 17.3, que dejan de decir «candidata 2» y
     «se publicará». `TestContractDeclaresItsVersion` exige que el documento diga `` `1.0.0` `` y `` `v1.0.0` ``;
   - `contracts/v1/README.md` (el párrafo de la versión).
3. Regenera: `go run ./tools/contract-schemas` y `cd contracts/v1/generate-fixtures && go run .` Solo deben
   cambiar `contract_version` en `record-types.json`, y `fixture_version` y `contract` en `vectors.json` (se
   comprobó en el código: la versión no entra en ningún otro dato). Si cambia cualquier otra cosa, detente y
   avisa. `scripts/validate-contract.sh` exige que `info.version` sea la de `record-types.json`.
4. Documentos, solo donde nombran la versión: `README.md` (el estado), `AVANCE.md` (una sección corta),
   `docs/INTEGRACION_ADEL_POS.md` (la cabecera y 16.2), `docs/ARQUITECTURA.md` (sección 7), `docs/SECURITY.md`
   (el alcance) y `contracts/v1/CAMBIOS.md` (una línea al inicio: la `v1.0.0` es la candidata 2 sin cambios). En
   la guía de instalación: las dos salidas de ejemplo de los pasos 5 y 8 (`adelcloud 1.0.0-rc.2`), y un párrafo
   que diga que el VPS se actualiza con el paso 13.1, sin migración nueva. El paso 14 se queda como está.
5. **No toques:** `migrations/0002_historial_reemplazado.sql` (su comentario nombra la `rc.2`: es historia),
   `docs/DECISIONS.md` (salvo una decisión nueva, si la hay), ni los textos «candidata 2» de los vectores, de
   `generate-fixtures/` y de la sección 18 del contrato.
6. Corre la revisión del prompt §8.1 completa (los comandos están abajo; la de volumen, también) y entrega: el
   mensaje de commit y la etiqueta **`v1.0.0`**.

### B. AD-EL POS pidió correcciones: la candidata 3

El mismo procedimiento de la etapa 2, con la versión `1.0.0-rc.3`: cada corrección en todas las piezas del
contrato (documento, `openapi.yaml`, esquemas, `reference/` y vectores), en la guía de integración y, si toca al
servicio, en el servicio y el simulador. `contracts/v1/CAMBIOS.md` gana una sección «De la candidata 2 a la
candidata 3». Pide al propietario las correcciones por escrito antes de empezar.

## 5. Comandos

- Base local: `scripts/dev-db.sh start` (clúster propio en `./.local/pgdata`, 127.0.0.1:55710; `stop`, `status`,
  `psql [dev|test|e2e]`, `url <base> <app|owner>`, `e2e-reset`, `destroy --yes`). Las cadenas de conexión
  quedan en `.local/dev-db.env`.
- Compilar y revisar: `gofmt -l . && go build ./... && go vet ./...` (`go vet` también en
  `contracts/v1/reference` y en `contracts/v1/generate-fixtures`, que son módulos aparte).
- Pruebas: `ADELCLOUD_REQUIRE_DB=1 go test ./...` (sin la variable, las de integración se saltan si el clúster
  no está). Con carreras: `ADELCLOUD_REQUIRE_DB=1 go test -race ./internal/integration/`.
- Volumen (2 millones de registros, unos 2.5 min; deja 2.4 GB en `adelcloud_test` hasta la siguiente corrida de
  pruebas): `ADELCLOUD_REQUIRE_DB=1 ADELCLOUD_VOLUME=1 go test -timeout 60m -run TestVolume -v ./internal/integration/`
  (`ADELCLOUD_VOLUME_SALES=8000` para una corrida chica). **Solo corre si se pide: córrela siempre que cambie el
  simulador o la recepción de lotes.**
- Ver cada respuesta de un escenario: `ADELCLOUD_TRACE=1 go test -v -run TestEpochScenarios ./internal/integration/`
- Pruebas de la referencia: `cd contracts/v1/reference && go test ./...`
- Punta a punta: `scripts/e2e-local.sh` (compila, levanta la API en 127.0.0.1:8719 con la base `adelcloud_e2e`,
  que vuelve a crear en cada corrida, y deja todo en `.local/e2e/`). Tamaños: `ADELCLOUD_E2E_CUENTAS`,
  `ADELCLOUD_E2E_LEGACY_VENTAS`, `ADELCLOUD_E2E_POR_LOTE`.
- Simulador: `go run ./tools/pos-simulator ayuda`. Sus pruebas: `go test ./tools/pos-simulator/sim/`.
- Compilar para el VPS: `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false`
  `-o dist/adelcloud-linux ./cmd/adelcloud` (`dist/` no entra al repositorio).
- Regenerar vectores: `cd contracts/v1/generate-fixtures && go run .` (dos veces da el mismo archivo)
- Regenerar esquemas y registro de tipos: `go run ./tools/contract-schemas` (comprobar: `-check`)
- Validar el contrato con `npx`: `scripts/validate-contract.sh` (OpenAPI y esquemas contra los vectores);
  con `--with-service` corre además las pruebas de integración y valida cada respuesta real del servicio.
- Go 1.27.3 se usa solo (lo fija `toolchain` en `go.mod`). `postgresql@18` está instalado con Homebrew.
- Hay un clúster de AD-EL POS corriendo en la Mac (`/Library/Application Support/AD-EL POS/postgres`): **no se
  toca**.

## 6. Decisiones

D-001 a D-105 (`docs/DECISIONS.md`). De la etapa 2: D-087 a D-093 son del propietario; de D-094 a D-105, de
Claude Code.

## 7. Problemas abiertos

- El VPS no se toca desde aquí: lo actualiza el propietario con el paso 14 de la guía de instalación.
- No se puede probar systemd en la Mac: la unidad nueva del respaldo (`User=postgres`) se revisó por lectura, y
  el guion se corrió a mano contra el clúster local. Falta comprobarlo en el VPS (paso 14.2 de la guía).
- **Pregunta abierta para el propietario:** la nube acepta y guarda cualquier columna que no conozca. Si AD-EL POS
  enviara por error `restaurant_item_versions.request` o `cash_shift_reports.snapshot`, quedarían guardadas
  (`docs/SECURITY.md`, sección 3.4). ¿Deben ir a cuarentena, como las columnas prohibidas? Sería un cambio al
  contrato: si lo quiere, entra en una candidata 3 o en una versión 1.x.
- Pendiente de confirmar por AD-EL POS, junto con la candidata 2: las once precisiones de
  `contracts/v1/CAMBIOS.md`, sección 4.1 (la primera es D-097), y qué hace con las seis sugerencias de la 4.2.
- La prueba de volumen pasa (2 min 28 s). Quedó sin investigar, porque no cambia la conclusión: la corrida fue un
  5% más lenta que en la etapa 1, y en una de dos corridas el corte de control con la tabla llena tardó 1.4 s en
  lugar de 0.6 s (`AVANCE.md`, «Prueba de volumen» de la etapa 2).
- Un enlace roto que no es nuestro: `third_party/adelpos-license-contract-v1.1.1/docs/INTEGRACION_CLOUD.md` apunta
  a un archivo del proyecto de licencias. Esa copia no se modifica (una prueba vigila su SHA-256).
- Pendientes del propietario desde la etapa 1: una copia de los respaldos fuera del VPS, y el límite de 60
  desafíos por minuto (`AVANCE.md`).
