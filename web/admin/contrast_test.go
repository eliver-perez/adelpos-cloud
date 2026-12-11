package adminweb

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// contrastPair es un color sobre un fondo, como se usan en styles.css, y el contraste mínimo
// que necesita: 4.5 para texto y 3 para botones, íconos y bordes que dicen algo (WCAG AA).
type contrastPair struct {
	foreground string
	background string
	minimum    float64
	use        string
}

// contrastPairs son las combinaciones que usa el panel. Si styles.css usa una combinación
// nueva, se agrega aquí.
var contrastPairs = []contrastPair{
	// Texto general.
	{"--text", "--background", 4.5, "texto sobre el fondo"},
	{"--text", "--surface", 4.5, "texto en tarjetas y secciones"},
	{"--text", "--surface-muted", 4.5, "texto en filas resaltadas"},
	{"--text", "--accent-soft", 4.5, "mensaje informativo"},
	{"--text-muted", "--background", 4.5, "texto secundario sobre el fondo"},
	{"--text-muted", "--surface", 4.5, "texto secundario en tarjetas"},
	{"--text-muted", "--surface-muted", 4.5, "encabezados de tabla"},

	// Acento como texto: enlaces, «Cloud», la opción activa del menú.
	{"--accent-text", "--background", 4.5, "enlaces sobre el fondo"},
	{"--accent-text", "--surface", 4.5, "enlaces, «Cloud» y la opción activa en la barra"},
	{"--accent-text", "--surface-muted", 4.5, "enlaces en filas resaltadas"},
	{"--accent-text", "--accent-soft", 4.5, "la opción activa del menú lateral y del tema"},

	// Acento como relleno: botones principales e interruptores.
	{"--on-accent", "--accent", 4.5, "texto del botón principal"},
	{"--on-accent", "--accent-strong", 4.5, "texto del botón principal al pasar el puntero"},
	{"--accent", "--background", 3, "el botón principal contra el fondo"},
	{"--accent", "--surface", 3, "el botón principal y el interruptor contra la tarjeta"},

	// Apoyo y enfoque.
	{"--support", "--surface", 3, "detalle de las tarjetas de Inicio"},
	{"--focus", "--background", 3, "anillo de enfoque sobre el fondo"},
	{"--focus", "--surface", 3, "anillo de enfoque en tarjetas"},

	// Peligro.
	{"--danger", "--danger-soft", 4.5, "mensaje de error"},
	{"--danger", "--surface", 4.5, "título de una ventana de peligro"},
	{"--on-danger", "--danger", 4.5, "texto del botón de peligro"},
	{"--on-danger", "--danger-strong", 4.5, "texto del botón de peligro al pasar el puntero"},

	// Estados: la insignia (texto sobre su fondo), los conteos (texto sobre la tarjeta) y la
	// franja de las tarjetas de Inicio (borde sobre la tarjeta).
	{"--up-to-date", "--up-to-date-soft", 4.5, "insignia «Al día»"},
	{"--up-to-date", "--surface", 4.5, "conteo «Al día»"},
	{"--no-contact", "--no-contact-soft", 4.5, "insignia «Sin contacto» y la del entorno"},
	{"--no-contact", "--surface", 4.5, "conteo «Sin contacto»"},
	{"--waiting", "--waiting-soft", 4.5, "insignia «Esperando conexión»"},
	{"--waiting", "--surface", 4.5, "conteo «Esperando conexión»"},
	{"--trouble", "--trouble-soft", 4.5, "insignia «Con problema»"},
	{"--trouble", "--surface", 4.5, "conteo y motivos «Con problema»"},
	{"--suspended", "--suspended-soft", 4.5, "insignia «Suspendida»"},
}

// TestColorContrast revisa que los colores de src/styles.css tengan el contraste de WCAG AA en
// los dos temas (D-134), y que el tema oscuro defina todos los colores del claro. Así un color
// se puede cambiar a mano sin romper la lectura del panel.
func TestColorContrast(t *testing.T) {
	source, err := os.ReadFile("src/styles.css")
	if err != nil {
		t.Fatalf("no se pudo leer src/styles.css: %v", err)
	}
	css := string(source)
	themes := []struct {
		name     string
		selector string
	}{
		{"claro", ":root {"},
		{"oscuro", `:root[data-theme="dark"] {`},
	}
	light := colorVariables(t, css, themes[0].selector)
	dark := colorVariables(t, css, themes[1].selector)
	for name := range light {
		if _, ok := dark[name]; !ok {
			t.Errorf("el tema oscuro no define %s: cada color del tema claro debe tener su versión oscura", name)
		}
	}
	for _, theme := range themes {
		colors := colorVariables(t, css, theme.selector)
		for _, pair := range contrastPairs {
			foreground, okForeground := colors[pair.foreground]
			background, okBackground := colors[pair.background]
			if !okForeground || !okBackground {
				t.Errorf("tema %s: falta %s o %s en styles.css", theme.name, pair.foreground, pair.background)
				continue
			}
			ratio := contrastRatio(foreground, background)
			if ratio < pair.minimum {
				t.Errorf("tema %s, %s: %s (%s) sobre %s (%s) da %.2f:1; necesita %.1f:1",
					theme.name, pair.use, pair.foreground, foreground, pair.background, background, ratio, pair.minimum)
			}
		}
	}
}

// colorVariables lee las variables con un color #rrggbb del primer bloque que empieza con
// selector (por ejemplo «:root {»).
func colorVariables(t *testing.T, css, selector string) map[string]string {
	t.Helper()
	start := strings.Index(css, selector)
	if start < 0 {
		t.Fatalf("styles.css no tiene el bloque %q", selector)
	}
	end := strings.Index(css[start:], "\n}")
	if end < 0 {
		t.Fatalf("el bloque %q de styles.css no cierra", selector)
	}
	block := css[start : start+end]
	colors := map[string]string{}
	pattern := regexp.MustCompile(`(--[a-z-]+):\s*(#[0-9a-fA-F]{6})\s*;`)
	for _, match := range pattern.FindAllStringSubmatch(block, -1) {
		colors[match[1]] = strings.ToLower(match[2])
	}
	if len(colors) == 0 {
		t.Fatalf("el bloque %q de styles.css no tiene colores #rrggbb", selector)
	}
	return colors
}

// contrastRatio es el contraste de WCAG 2 entre dos colores #rrggbb: de 1 (iguales) a 21
// (negro y blanco).
func contrastRatio(first, second string) float64 {
	a, b := relativeLuminance(first), relativeLuminance(second)
	if a < b {
		a, b = b, a
	}
	return (a + 0.05) / (b + 0.05)
}

// relativeLuminance es la luminancia relativa de un color #rrggbb, como la define WCAG 2.
func relativeLuminance(hex string) float64 {
	value, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if err != nil {
		return 0
	}
	channel := func(shift uint) float64 {
		srgb := float64(value>>shift&0xff) / 255
		if srgb <= 0.04045 {
			return srgb / 12.92
		}
		return math.Pow((srgb+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(16) + 0.7152*channel(8) + 0.0722*channel(0)
}
