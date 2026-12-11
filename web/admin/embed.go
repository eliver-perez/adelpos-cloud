// Package adminweb guarda dentro del programa el frontend compilado del panel de
// administración (D-117). El código fuente (React, TypeScript y Vite) está en esta misma
// carpeta; lo compilado queda en dist/ y se regenera con scripts/build-panel.sh.
//
// Así el VPS no necesita Node ni archivos sueltos: el panel viaja dentro de «adelcloud».
package adminweb

import (
	"embed"
	"io/fs"
)

// dist son los archivos compilados. «all:» incluye también los que empiezan con punto o
// guion bajo.
//
//go:embed all:dist
var dist embed.FS

// Files devuelve los archivos compilados, con index.html en la raíz.
func Files() fs.FS {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		// Solo puede fallar si el nombre de la carpeta está mal escrito: es un error del
		// programa, no de quien lo usa.
		panic(err)
	}
	return files
}
