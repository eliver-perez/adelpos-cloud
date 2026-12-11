// Command adelcloud es el servicio de ADEL POS Cloud: recibe los datos de los restaurantes
// que usan AD-EL POS.
//
// Subcomandos: api, panel, migrate, maintenance y admin. La lógica está en internal/cli; aquí solo
// se conecta con el sistema operativo.
package main

import (
	"context"
	"os"
	"os/signal"
	"os/user"
	"syscall"

	"github.com/eliver-perez/adelpos-cloud/internal/cli"
)

// main conecta el programa con el sistema operativo (argumentos, salidas, variables de
// entorno y señales) y sale con el código que devuelve internal/cli.
func main() {
	// SIGINT (Ctrl+C) y SIGTERM (systemd) detienen el servidor de forma ordenada.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	code := cli.Run(ctx, cli.Environment{
		Args:     os.Args[1:],
		Stdin:    os.Stdin,
		Stdout:   os.Stdout,
		Stderr:   os.Stderr,
		Getenv:   os.Getenv,
		Username: operator(),
	})
	stop()
	os.Exit(code)
}

// operator devuelve el usuario que ejecuta el comando, para la bitácora de administración.
// Si el comando se corrió con sudo, es quien llamó a sudo, no el usuario del servicio.
func operator() string {
	if name := os.Getenv("SUDO_USER"); name != "" {
		return name
	}
	if current, err := user.Current(); err == nil && current.Username != "" {
		return current.Username
	}
	return os.Getenv("USER")
}
