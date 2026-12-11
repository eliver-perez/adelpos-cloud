# Reanudar — estado para la siguiente sesión

## 1. Etapa y prompt vigente

**Etapa 3 — Logos, colores y selector de tema del panel** (deja el programa en `1.1.0-rc.2`; el contrato sigue
en `1.1.0-rc.1`). Prompt: `docs/ETAPAS/ETAPA_3_LOGOS_COLORES_Y_TEMA.md` (97 líneas, se lee completo). Empieza
sobre el commit `1ada279` (`1.1.0-rc.1`). Solo cambia el frontend del panel (`web/admin/`), la versión del
programa y los documentos: nada de API, base, contrato, `deploy/` ni conexión automática.

## 2. Plan

1. [x] Leer el prompt, reescribir este archivo y comprobar la línea base (pasa todo, 11 de diciembre de 2026).
2. [x] Analizar los PNG de `assets/marca/` (colores, márgenes, contraste) y anotar decisiones (D-133 en adelante).
3. [x] Generar con `sips` lo que usa el panel: logos ligeros, favicon, `apple-touch-icon`, íconos de 192 y 512 y
       `manifest.json`; script para regenerarlos.
4. [x] Colores: variables de CSS por tema (`data-theme`), acento del logo, estados sin confusión, contraste AA.
5. [x] Tema: `public/theme.js` antes de pintar, `src/theme.ts`, selector en la barra, el menú y Más → Apariencia.
6. [x] Logo con «Cloud» en la barra, el menú lateral y la entrada; quitar el marcador «AD».
7. [x] Versión `1.1.0-rc.2` del programa (`internal/cli/cli.go`, `web/admin/package.json`).
8. [x] Comprobaciones: tipos, pruebas, capturas (375/1280, claro/oscuro), selector, CSP, punta a punta.
9. [x] Entrega: `AVANCE.md`, documentos que citan el logo o el tema, y este archivo («Etapa terminada»).

## 3. En curso

**Etapa terminada** el 11 de diciembre de 2026 (programa `1.1.0-rc.2`; contrato `1.1.0-rc.1`, sin cambios). Todo
compila y pasan todas las pruebas: 24 paquetes con base, `gofmt` y `go vet` limpios, `scripts/build-panel.sh`,
punta a punta (31 pasos) y las capturas (20, con 34 de 34 comprobaciones del tema, el selector y la CSP, sin
errores de consola; quedaron en `.local/capturas-tema/` con su script `capturas.mjs`). El resultado y la entrega
están en `AVANCE.md`, «Etapa 3, cambio — Logos, colores y selector de tema del panel».

## 4. Siguiente

Lo hace el propietario (`AVANCE.md`, «Lo que le toca al propietario» de este cambio): commit con
`assets/marca/` y el prompt, etiqueta `v1.1.0-rc.2` y actualizar el VPS (programa nuevo y reiniciar la API y el
panel). No hay mensaje para AD-EL POS. Después sigue lo que diga el propietario en su próximo prompt (la `1.1.0`
del contrato con la revisión de AD-EL POS, el portal o los reportes). Una sesión nueva empieza con el prompt nuevo y
reescribe este archivo.

## 5. Comandos

- Base local: `scripts/dev-db.sh start` (clúster propio en `./.local/pgdata`, 127.0.0.1:55710; `stop`, `status`,
  `psql [dev|test|e2e]`, `url <base> <app|owner>`, `e2e-reset`, `destroy --yes`).
- Compilar y revisar: `gofmt -l . && go build ./... && go vet ./...`.
- Logos e íconos del panel desde `assets/marca/`: `scripts/brand-assets.sh` (usa `sips`).
- Pruebas: `ADELCLOUD_REQUIRE_DB=1 go test ./...`.
- Panel (navegador): `scripts/build-panel.sh` (o `cd web/admin && npm run build`; solo tipos: `npx tsc --noEmit`).
  Lo compilado (`web/admin/dist/`) va dentro del programa; su prueba: `go test ./web/admin/`.
- Punta a punta: `scripts/e2e-local.sh` (deja todo en `.local/e2e/`).
- Hay un clúster de AD-EL POS corriendo en la Mac (`/Library/Application Support/AD-EL POS/postgres`): **no se
  toca**.

## 6. Decisiones

D-133 en adelante (este cambio). D-001 a D-132 de etapas anteriores.

## 7. Problemas abiertos

- `assets/marca/isotipo.png` mide 128 × 128: los íconos de 180, 192 y 512 px salen ampliados (el de 512, un poco
  suave). Con uno más grande: `scripts/brand-assets.sh` y `scripts/build-panel.sh` (D-133).
- Pendientes del propietario desde etapas anteriores: copia de los respaldos fuera del VPS y el límite de 60
  desafíos por minuto (`AVANCE.md`).
