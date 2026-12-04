// Package migrations contiene las migraciones SQL de ADEL POS Cloud, numeradas, y las incluye
// dentro del binario para que «adelcloud migrate» no dependa de archivos sueltos.
package migrations

import "embed"

// Files son los archivos .sql de esta carpeta. Se aplican en orden alfabético.
//
//go:embed *.sql
var Files embed.FS
