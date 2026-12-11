# Reanudar — estado para la siguiente sesión

## 1. Etapa y prompt vigente

**Etapa 3 — Panel de administración y conexión automática** (deja la versión `1.1.0-rc.1`, programa y contrato).
Prompt: `docs/ETAPAS/ETAPA_3_PANEL_Y_CONEXION_AUTOMATICA.md` (266 líneas; léelo completo solo si este archivo no
basta). La etapa empieza sobre el commit `1c2b66f` (etiqueta `v1.0.0`).

## 2. Plan

1. [x] Leer el prompt, reescribir este archivo y comprobar la línea base (pasa todo, 11 de diciembre de 2026).
2. [x] Decisiones de diseño en `docs/DECISIONS.md` (D-116 en adelante).
3. [x] Referencia del contrato en Go: mensajes `AUTOLINK` y `AUTOLINK-CHECK`, códigos nuevos, cuerpos; vectores.
4. [x] Migración `0003`: bandera «Conexión automática», solicitudes de reemplazo, tablas del panel y permisos.
5. [x] Servicio: `POST /api/v1/links/auto/check` y `/links/auto`, reemplazo con aprobación, bandera al desvincular;
       pruebas de integración (tabla 3.3, reemplazos, firmas cruzadas).
6. [x] Contrato escrito: sección nueva, §7, §17, `CAMBIOS.md`, `openapi.yaml`, esquemas, validación con `npx`.
7. [x] Simulador: vincular en automático, con sus pruebas.
8. [x] Panel, servidor: escucha aparte, usuario (argon2id), TOTP, códigos de respaldo, dispositivos recordados,
       sesiones, CSRF, límite de intentos, encabezados; comandos `panel-usuario-crear`, `panel-contrasena`,
       `panel-2fa-restablecer`.
9. [x] Panel, API JSON: inicio, cuentas, sucursales (estado, detalle, clave, desvincular, bandera, reemplazo),
       alertas, seguridad, bitácora y versión.
10. [x] Pruebas del servidor del panel (prompt §6, segundo inciso).
11. [x] Panel, navegador: React + TypeScript + Vite en `web/admin/`, compilado y embebido en el programa.
12. [x] Revisión visual con capturas a 375 px y 1280 px, claro y oscuro (31 capturas, corregidas).
13. [x] Punta a punta: `scripts/e2e-local.sh` con sucursal creada desde la API del panel y simulador automático.
14. [x] Guía de integración (`docs/INTEGRACION_ADEL_POS.md`): sección 1 bis (siete partes), 16.4 y ajustes.
15. [x] Instalación: `deploy/` (Nginx, systemd, configuración), paso 16 de `docs/DEPLOY_TEST_UBUNTU_24_04.md`,
        «Qué queda instalado», anexos, `docs/SECURITY.md` y `docs/ARQUITECTURA.md`.
16. [x] Versión `1.1.0-rc.1` en todas las piezas, comprobaciones finales, `AVANCE.md` (entrega, mensaje para
        AD-EL POS, SHA-256 del contrato).

## 3. En curso

**Etapa terminada** el 11 de diciembre de 2026. Todo compila y pasan todas las pruebas (24 paquetes, `-race` de
integración, referencia, validación del contrato, `build-panel.sh` y `scripts/e2e-local.sh`, 31 pasos). El
resultado de cada comprobación y la entrega están en `AVANCE.md`, sección «Etapa 3». SHA-256 del contrato:
`70fe346edac5271877bd48d458d88639cc0708f6d28c2a8316918d4edf2518f8`.

Al cerrar se corrió `go mod tidy`: `golang.org/x/crypto` y `golang.org/x/term` pasaron a dependencias directas,
sin cambiar de versión.

## 4. Siguiente

Lo hace el propietario (`AVANCE.md`, «Lo que le toca al propietario»): commit y etiqueta `v1.1.0-rc.1`, registro
DNS de `cloud-admin`, paso 16 del VPS y el mensaje para AD-EL POS. Después, AD-EL POS hace su etapa N3 y revisa la
`1.1.0-rc.1`; con su respuesta, la siguiente etapa de la nube cierra el contrato `1.1.0` (o la que diga el
propietario en su próximo prompt). Una sesión nueva empieza con el prompt nuevo y reescribe este archivo.

## 5. Comandos

- Base local: `scripts/dev-db.sh start` (clúster propio en `./.local/pgdata`, 127.0.0.1:55710; `stop`, `status`,
  `psql [dev|test|e2e]`, `url <base> <app|owner>`, `e2e-reset`, `destroy --yes`). Las cadenas de conexión
  quedan en `.local/dev-db.env`.
- Compilar y revisar: `gofmt -l . && go build ./... && go vet ./...` (`go vet` también en
  `contracts/v1/reference` y en `contracts/v1/generate-fixtures`, que son módulos aparte).
- Pruebas: `ADELCLOUD_REQUIRE_DB=1 go test ./...`. Con carreras: `ADELCLOUD_REQUIRE_DB=1 go test -race ./internal/integration/`.
- Pruebas de la referencia: `cd contracts/v1/reference && go test ./...`
- Volumen: `ADELCLOUD_REQUIRE_DB=1 ADELCLOUD_VOLUME=1 go test -timeout 60m -run TestVolume -v ./internal/integration/`
  (solo si cambia `internal/records` o `internal/ingest`).
- Punta a punta: `scripts/e2e-local.sh` (deja todo en `.local/e2e/`).
- Panel (navegador): `scripts/build-panel.sh` (o `cd web/admin && npm run build`; solo revisar tipos:
  `npx tsc --noEmit`). El resultado `web/admin/dist/` va embebido en el programa; su prueba: `go test ./web/admin/`.
- Simulador: `go run ./tools/pos-simulator ayuda`. Sus pruebas: `go test ./tools/pos-simulator/sim/`.
- Regenerar vectores: `cd contracts/v1/generate-fixtures && go run .` (dos veces da el mismo archivo).
- Regenerar esquemas: `go run ./tools/contract-schemas` (comprobar: `-check`).
- Validar el contrato con `npx`: `scripts/validate-contract.sh` (`--with-service` corre además la integración).
- Compilar para el VPS: `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false`
  `-o dist/adelcloud-linux ./cmd/adelcloud`.
- Hay un clúster de AD-EL POS corriendo en la Mac (`/Library/Application Support/AD-EL POS/postgres`): **no se
  toca**.

## 6. Decisiones

D-116 a D-132 (esta etapa). D-001 a D-115 de etapas anteriores.

## 7. Problemas abiertos

- En la raíz del proyecto hay un archivo suelto de 17 MB, sin seguimiento en git, cuyo nombre es un usuario y la IP
  del VPS (parece un `scp` al que le faltó el `:`). No se toca; el propietario lo debe borrar antes del commit
  (`AVANCE.md`, etapa 3). Su nombre no se escribe en los documentos: el repositorio es público.
- Pendientes del propietario desde etapas anteriores: copia de los respaldos fuera del VPS y el límite de 60
  desafíos por minuto (`AVANCE.md`).
