#!/usr/bin/env bash
#
# Valida la carpeta del contrato (contracts/v1/) con herramientas de npm, traídas con npx.
#
#   1. Redocly CLI: openapi.yaml es OpenAPI 3.1 válido y cada uno de sus ejemplos cumple su
#      esquema. Las reglas están en scripts/validate-contract.redocly.yaml.
#   2. ajv, con scripts/validate-contract.cjs: los esquemas de schemas/ son JSON Schema
#      2020-12 válidos y dicen lo mismo que los vectores de prueba (fixtures/vectors.json) y
#      que la tabla de errores del contrato.
#   3. Solo con --with-service: las respuestas reales del servicio cumplen esos esquemas. Corre
#      las pruebas de integración, que guardan cada respuesta de la API, y las valida con ajv.
#      También comprueba que cada error que el servicio devuelve en una ruta esté documentado
#      en esa ruta de openapi.yaml.
#
# Termina con código 0 solo si todo es válido.
#
# Necesita Node.js (trae npx) y, la primera vez, internet para descargar las herramientas:
# npx las guarda en su propia carpeta y no instala nada en el proyecto. No necesita sudo.
# Con --with-service necesita además Go y el clúster local de pruebas (scripts/dev-db.sh start).
#
# Las pruebas de Go del contrato (los vectores contra el código de referencia, y el contrato
# en español contra el código) son aparte:
#   (cd contracts/v1/reference && go test ./...)
#
# Uso:
#   scripts/validate-contract.sh
#   scripts/validate-contract.sh --with-service

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

# Versiones fijas, para que el resultado no cambie de un día a otro.
REDOCLY_VERSION="2.87.0"
AJV_VERSION="8.20.0"
YAML_VERSION="2.9.1"

# Redocly CLI no envía datos de uso ni busca versiones nuevas.
export REDOCLY_TELEMETRY=off
export REDOCLY_SUPPRESS_UPDATE_NOTICE=true

WITH_SERVICE=0
for argument in "$@"; do
	case "$argument" in
		--with-service)
			WITH_SERVICE=1
			;;
		*)
			echo "Uso: scripts/validate-contract.sh [--with-service]" >&2
			exit 2
			;;
	esac
done

if ! command -v npx >/dev/null 2>&1; then
	echo "Falta npx. Viene con Node.js: https://nodejs.org" >&2
	exit 2
fi

echo "== 1. OpenAPI 3.1 y sus ejemplos (Redocly CLI ${REDOCLY_VERSION})"
npx --yes "@redocly/cli@${REDOCLY_VERSION}" lint contracts/v1/openapi.yaml \
	--config scripts/validate-contract.redocly.yaml

# El guion de ajv valida las respuestas del servicio solo si esta variable nombra un archivo.
unset ADELCLOUD_RESPONSES_OUT
if [ "$WITH_SERVICE" = "1" ]; then
	echo "== 2. Pruebas de integración del servicio, guardando cada respuesta"
	RESPONSES="$(mktemp "${TMPDIR:-/tmp}/adelcloud-respuestas.XXXXXX")"
	trap 'rm -f "$RESPONSES"' EXIT
	ADELCLOUD_REQUIRE_DB=1 ADELCLOUD_RESPONSES_OUT="$RESPONSES" go test -count=1 ./internal/integration/
	export ADELCLOUD_RESPONSES_OUT="$RESPONSES"
fi

echo "== Esquemas, vectores y tabla de errores (ajv ${AJV_VERSION})"
npx --yes -p "ajv@${AJV_VERSION}" -p "yaml@${YAML_VERSION}" -c "node scripts/validate-contract.cjs"

echo "== El contrato es válido."
