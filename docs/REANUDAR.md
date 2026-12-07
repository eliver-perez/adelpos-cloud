# Reanudar — estado para la siguiente sesión

## 1. Etapa y prompt vigente

**Etapa terminada: el cierre de la etapa 2, con el contrato `1.0.0`.** Prompt:
`docs/ETAPAS/ETAPA_2_CIERRE_CONTRATO_V1_0_0.md`. Fuente: `docs/referencia/RESPUESTA_CONTRATO_NUBE_RC2.md` (la
respuesta de AD-EL POS a la candidata 2).

El trabajo está **sin subir**: todo lo que `git status` muestra como modificado o nuevo es de este cierre, sobre el
commit `1ab9974` (etiqueta `v1.0.0-rc.2`). El propietario revisa, hace el commit y pone la etiqueta `v1.0.0`.

**No hay un prompt para la etapa que sigue.** Si la sesión nueva no trae uno, pregunta al propietario qué sigue
antes de tocar nada.

## 2. Plan

1. [x] Leer el prompt y la respuesta, reescribir este archivo y comprobar la línea base.
2. [x] Decisiones del propietario en `docs/DECISIONS.md` (D-106 a D-110).
3. [x] Corrección 1, `quantity_before` por versión: contrato §10.1 y guía 12.1.
4. [x] Corrección 2, `quote_line` trae las indicaciones: contrato §9.5 y §9.8; guía 1.4, 4.3 y 14;
       `docs/SECURITY.md` §3.4 y §5.1; `contracts/v1/CAMBIOS.md` §4.1 (precisión 11).
5. [x] Columnas excluidas, el servicio: descartar sin guardar, la alerta `excluded_columns_dropped` por lote, no
       guardar el cuerpo del lote y el conteo en la respuesta.
6. [x] Columnas excluidas, el contrato: §8.6, §8.7, §9.1 y el anexo A; `responses.schema.json` y `openapi.yaml`;
       `docs/SECURITY.md` §3.4 y §4.4; decisiones D-111 a D-115.
7. [x] Columnas excluidas, vectores y pruebas: seis casos nuevos en `record_cases` (100), recorridos por HTTP, y
       `TestExcludedColumnIsNotKeptAnywhere`.
8. [x] Guía de integración: la regla del `ctid` (sección 5), la decisión de AD-EL POS en cada sugerencia y la
       sección 16.
9. [x] Guía de instalación: el inciso d del paso 12 y el paso 15, «Actualizar de 1.0.0-rc.2 a 1.0.0».
10. [x] La versión `1.0.0` en todas las piezas, regenerado; contrato §17.3; `CAMBIOS.md` §7; `AVANCE.md`.
11. [x] Cierre: todas las comprobaciones del prompt §8 pasan, y la entrega del §9 está en `AVANCE.md`.

## 3. En curso

Nada. El proyecto compila y todas las pruebas pasan (7 de diciembre de 2026). El resultado de cada comprobación,
la prueba de volumen (2 min 25 s) y la explicación de cada archivo tocado están en `AVANCE.md`, «Cierre de la
etapa 2 — El contrato `1.0.0`».

Cómo quedó, en corto:

- La referencia del contrato descarta las columnas excluidas en `CheckRecord` (`Checked.Dropped`), después de
  revisar las prohibidas. El servicio las cuenta, deja **una** alerta por lote, no guarda el cuerpo de ese lote y
  responde `records.excluded_columns_dropped`. **Sin migración nueva** (D-113) y sin cambios en `deploy/`.
- El simulador no cambió: nunca manda una columna excluida, y ahora lo vigilan sus pruebas y la de punta a punta.

## 4. Siguiente

Le toca al propietario (el detalle y los textos listos para pegar están en `AVANCE.md`, «Lo que le toca al
propietario» y «Textos de la entrega»):

1. Revisar, hacer el commit y poner la etiqueta `v1.0.0`.
2. Sacar el commit con `git rev-parse v1.0.0` y ponerlo en el mensaje para AD-EL POS, que ya trae el SHA-256 del
   contrato.
3. Actualizar el VPS con el paso 15 de `docs/DEPLOY_TEST_UBUNTU_24_04.md`.
4. Llevar el mensaje a la conversación de AD-EL POS.

Después siguen, en este orden (`AVANCE.md`, «Lo que sigue»): la etapa de AD-EL POS, el portal, los reportes y
producción. Cada una necesita su prompt en `docs/ETAPAS/`. Para empezar la que venga: lee su prompt completo y
reescribe este archivo con su plan.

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
  (`ADELCLOUD_VOLUME_SALES=8000` para una corrida chica). Se repite cuando cambia `internal/records` o
  `internal/ingest`, y se anota el tiempo en `AVANCE.md`.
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
- Qué cambió respecto a la candidata 2: `git diff --stat v1.0.0-rc.2` (cada archivo está explicado en `AVANCE.md`).
- Go 1.27.3 se usa solo (lo fija `toolchain` en `go.mod`). `postgresql@18` está instalado con Homebrew.
- Hay un clúster de AD-EL POS corriendo en la Mac (`/Library/Application Support/AD-EL POS/postgres`): **no se
  toca**.

## 6. Decisiones

D-001 a D-115 (`docs/DECISIONS.md`). De este cierre: D-106 a D-110 (del propietario) y D-111 a D-115.

## 7. Problemas abiertos

- **Sin subir:** el commit y la etiqueta `v1.0.0` los hace el propietario. El VPS sigue en la `1.0.0-rc.2` hasta
  que corra el paso 15 de la guía de instalación, que no se pudo probar aquí (no hay acceso al VPS).
- `docs/referencia/` tiene dos archivos nuevos que entran a un repositorio público: la respuesta de AD-EL POS
  (copiada sin cambios desde `~/Documents/ADEL-POS-Cloud/`, porque no estaba en el proyecto) y la tarea
  `TAREA_CONFIRMAR_CONTRATO_NUBE_RC2.md`, que dejó el propietario. Él decide si las dos se suben.
- Lo que AD-EL POS dejó como «No comprobado» está en la guía de integración, sección 16.3. Sale en su etapa.
- Un enlace roto que no es nuestro: `third_party/adelpos-license-contract-v1.1.1/docs/INTEGRACION_CLOUD.md` apunta
  a un archivo del proyecto de licencias. Esa copia no se modifica (una prueba vigila su SHA-256).
- Pendientes del propietario desde la etapa 1: una copia de los respaldos fuera del VPS, y el límite de 60
  desafíos por minuto (`AVANCE.md`).
- La prueba de volumen varía mucho con la carga de la Mac (de 2 min 25 s a 3 min 10 s el mismo día, también con
  el código de la candidata 2). Si se repite, que sea con la máquina desocupada.
