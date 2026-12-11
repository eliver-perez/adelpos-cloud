package adminweb

import (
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
