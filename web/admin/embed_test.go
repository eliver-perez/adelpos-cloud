package adminweb

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// TestCompiledPanel revisa lo compilado en dist/ (D-117): que exista index.html, que sus
// scripts y estilos sean archivos aparte que sí están, y que no traiga nada en línea que la
// política de contenido del panel bloquearía (scripts, estilos ni manejadores de eventos).
func TestCompiledPanel(t *testing.T) {
	files := Files()
	page, err := fs.ReadFile(files, "index.html")
	if err != nil {
		t.Fatalf("dist/ no tiene index.html: compila el panel con scripts/build-panel.sh: %v", err)
	}
	html := string(page)

	// Cada <script> debe traer src: un script en línea no correría con la CSP del panel.
	scripts := regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`).FindAllStringSubmatch(html, -1)
	if len(scripts) == 0 {
		t.Fatalf("index.html no carga ningún script; ¿es el provisional? Compila con scripts/build-panel.sh")
	}
	for _, script := range scripts {
		if !strings.Contains(script[1], "src=") || strings.TrimSpace(script[2]) != "" {
			t.Errorf("index.html trae un script en línea: %s", script[0])
		}
	}
	if regexp.MustCompile(`(?i)<style\b`).MatchString(html) {
		t.Errorf("index.html trae estilos en línea (<style>)")
	}
	if regexp.MustCompile(`(?i)\sstyle\s*=`).MatchString(html) {
		t.Errorf("index.html trae atributos style")
	}
	if regexp.MustCompile(`(?i)\son[a-z]+\s*=`).MatchString(html) {
		t.Errorf("index.html trae manejadores de eventos en línea (onclick=…)")
	}

	// Los archivos que cita index.html existen, salen de /assets/ y no se minimizaron.
	references := regexp.MustCompile(`(?:src|href)="/(assets/[^"]+)"`).FindAllStringSubmatch(html, -1)
	if len(references) < 2 {
		t.Fatalf("index.html debía citar su script y su hoja de estilos en /assets/: %v", references)
	}
	for _, reference := range references {
		content, err := fs.ReadFile(files, reference[1])
		if err != nil {
			t.Errorf("index.html cita %s, que no está en dist/", reference[1])
			continue
		}
		if strings.HasSuffix(reference[1], ".js") && strings.Count(string(content), "\n") < 100 {
			t.Errorf("%s parece minimizado (casi sin saltos de línea): Vite debe compilar con minify: false", reference[1])
		}
	}
}

// TestThemeAndIcons revisa lo compilado para el tema y los íconos (D-133 y D-135): que
// index.html cargue theme.js antes de la hoja de estilos y del código del panel (así el tema
// se aplica antes de pintar y no parpadea), y que los íconos y el manifest que cita estén en
// dist/ con las medidas que dicen.
func TestThemeAndIcons(t *testing.T) {
	files := Files()
	page, err := fs.ReadFile(files, "index.html")
	if err != nil {
		t.Fatalf("dist/ no tiene index.html: %v", err)
	}
	html := string(page)

	themeAt := strings.Index(html, `<script src="/theme.js"></script>`)
	if themeAt < 0 {
		t.Fatalf("index.html no carga /theme.js como script normal (sin type=module)")
	}
	for _, later := range []string{`rel="stylesheet"`, `type="module"`} {
		if at := strings.Index(html, later); at >= 0 && at < themeAt {
			t.Errorf("index.html carga %s antes de theme.js: el tema se aplicaría tarde", later)
		}
	}

	// Lo que index.html cita fuera de /assets/ (theme.js, íconos y manifest) está en dist/.
	for _, reference := range regexp.MustCompile(`(?:src|href)="/([^"/]+)"`).FindAllStringSubmatch(html, -1) {
		if _, err := fs.Stat(files, reference[1]); err != nil {
			t.Errorf("index.html cita /%s, que no está en dist/", reference[1])
		}
	}
	checkIcon(t, files, "favicon-32.png", 32)
	checkIcon(t, files, "apple-touch-icon.png", 180)

	// El manifest: su nombre y sus dos íconos, nada más que eso.
	content, err := fs.ReadFile(files, "manifest.json")
	if err != nil {
		t.Fatalf("dist/ no tiene manifest.json: %v", err)
	}
	var manifest struct {
		Name  string `json:"name"`
		Icons []struct {
			Src   string `json:"src"`
			Sizes string `json:"sizes"`
		} `json:"icons"`
		ServiceWorker any `json:"serviceworker"`
	}
	if err := json.Unmarshal(content, &manifest); err != nil {
		t.Fatalf("manifest.json no es JSON válido: %v", err)
	}
	if manifest.Name != "ADEL POS Cloud — Panel" {
		t.Errorf("el nombre del manifest es %q", manifest.Name)
	}
	if manifest.ServiceWorker != nil {
		t.Errorf("el manifest no debe pedir un trabajador de servicio")
	}
	sizes := map[string]bool{}
	for _, icon := range manifest.Icons {
		var side int
		if _, err := fmt.Sscanf(icon.Sizes, "%dx", &side); err != nil {
			t.Errorf("el ícono %s del manifest no dice su tamaño: %q", icon.Src, icon.Sizes)
			continue
		}
		checkIcon(t, files, strings.TrimPrefix(icon.Src, "/"), side)
		sizes[icon.Sizes] = true
	}
	if !sizes["192x192"] || !sizes["512x512"] {
		t.Errorf("el manifest debe traer los íconos de 192 y 512 px: %v", sizes)
	}
}

// checkIcon revisa que un PNG de dist/ exista y sea cuadrado del lado que se espera.
func checkIcon(t *testing.T, files fs.FS, name string, side int) {
	t.Helper()
	file, err := files.Open(name)
	if err != nil {
		t.Errorf("falta %s en dist/ (se genera con scripts/brand-assets.sh)", name)
		return
	}
	defer file.Close()
	config, format, err := image.DecodeConfig(file)
	if err != nil || format != "png" {
		t.Errorf("%s no es un PNG: %v", name, err)
		return
	}
	if config.Width != side || config.Height != side {
		t.Errorf("%s mide %d × %d; debía medir %d × %d", name, config.Width, config.Height, side, side)
	}
}
