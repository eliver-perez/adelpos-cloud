#!/usr/bin/env bash
#
# Compila el frontend del panel de administración (web/admin: React, TypeScript y Vite) y
# deja el resultado en web/admin/dist, que el programa en Go lleva adentro (D-117).
#
# Se corre en la Mac: el VPS no necesita Node. Después de compilar hay que volver a compilar
# el programa («go build ./...») para que lleve el panel nuevo.
#
# Uso: scripts/build-panel.sh
#
set -euo pipefail

cd "$(dirname "$0")/../web/admin"

if ! command -v npm >/dev/null 2>&1; then
	echo "Falta npm (Node.js). Instálalo en la Mac para compilar el panel." >&2
	exit 1
fi

echo "1. Instalando los paquetes exactos de package-lock.json (npm ci)…"
npm ci --no-audit --no-fund

echo "2. Revisando TypeScript y compilando (sin minimizar)…"
npm run build

echo "3. Listo. Archivos en web/admin/dist:"
ls -la dist dist/assets

echo
echo "Siguiente paso: go build ./... (el programa lleva el panel adentro) y go test ./web/admin/"
