#!/usr/bin/env bash
#
# Genera, a partir de los originales de assets/marca/, los logos y los íconos que usa el panel
# de administración (D-133). Los originales no se tocan: todo lo generado queda dentro de
# web/admin/.
#
# Solo usa «sips», que ya viene en macOS: no agrega dependencias al proyecto.
#
#   - Logos (web/admin/src/assets/): recortados al contenido, sin el margen transparente de
#     los originales, y de 384 px de ancho: el doble de lo más ancho que se muestran (192 px
#     en la pantalla de entrada), para pantallas de alta densidad. Vite les pone su huella en
#     el nombre al compilar.
#   - Íconos (web/admin/public/): el de la pestaña (32 px), el de iOS (180 px) y los del
#     manifest (192 y 512 px), a partir de isotipo.png. Van con nombre fijo, porque los citan
#     index.html y manifest.json.
#
# Si el propietario cambia un original (por ejemplo, un isotipo más grande), basta correr este
# script otra vez y compilar el panel (scripts/build-panel.sh).
#
# Uso: scripts/brand-assets.sh
#
set -euo pipefail

cd "$(dirname "$0")/.."

marca="assets/marca"
logos="web/admin/src/assets"
iconos="web/admin/public"

if ! command -v sips >/dev/null 2>&1; then
	echo "Falta sips: este script se corre en la Mac." >&2
	exit 1
fi

# Si falta un original, se detiene: no se inventa un logo.
for archivo in logo-fondo-claro.png logo-fondo-oscuro.png isotipo.png; do
	if [ ! -f "$marca/$archivo" ]; then
		echo "Falta $marca/$archivo. No se genera nada." >&2
		exit 1
	fi
done

# El recuadro del contenido de los dos logos (2048 × 682 px): x de 114 a 1945 e y de 130 a
# 557. Es el mismo para los dos, con 2 px de aire alrededor de lo que no es transparente, para
# que al cambiar de tema el logo no se mueva ni cambie de tamaño. Si cambian los originales,
# hay que medirlo otra vez.
recorte_alto=428
recorte_ancho=1832
recorte_y=130
recorte_x=114
ancho_logo=384

temporal="$(mktemp -d)"
trap 'rm -rf "$temporal"' EXIT

mkdir -p "$logos" "$iconos"

echo "1. Logos: recorte y ${ancho_logo} px de ancho…"
for tema in claro oscuro; do
	sips --cropToHeightWidth "$recorte_alto" "$recorte_ancho" --cropOffset "$recorte_y" "$recorte_x" \
		"$marca/logo-fondo-$tema.png" --out "$temporal/logo-fondo-$tema.png" >/dev/null
	sips --resampleWidth "$ancho_logo" "$temporal/logo-fondo-$tema.png" \
		--out "$logos/logo-fondo-$tema.png" >/dev/null
done

echo "2. Íconos a partir del isotipo…"
sips --resampleHeightWidth 32 32 "$marca/isotipo.png" --out "$iconos/favicon-32.png" >/dev/null
sips --resampleHeightWidth 180 180 "$marca/isotipo.png" --out "$iconos/apple-touch-icon.png" >/dev/null
sips --resampleHeightWidth 192 192 "$marca/isotipo.png" --out "$iconos/icon-192.png" >/dev/null
sips --resampleHeightWidth 512 512 "$marca/isotipo.png" --out "$iconos/icon-512.png" >/dev/null

# El isotipo original mide 128 px: los de 180, 192 y 512 salen ampliados.
lado_isotipo="$(sips -g pixelWidth "$marca/isotipo.png" | awk '/pixelWidth/ { print $2 }')"
if [ "$lado_isotipo" -lt 512 ]; then
	echo "   Aviso: isotipo.png mide ${lado_isotipo} px; los íconos más grandes salen ampliados."
	echo "   Con un isotipo de 512 px o más, se ven más nítidos."
fi

echo "3. Listo:"
ls -l "$logos"/logo-fondo-*.png "$iconos"/favicon-32.png "$iconos"/apple-touch-icon.png \
	"$iconos"/icon-192.png "$iconos"/icon-512.png

echo
echo "Siguiente paso: scripts/build-panel.sh y go build ./..."
