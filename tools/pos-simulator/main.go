// Command pos-simulator es una instalación de AD-EL POS de mentira: sirve para probar ADEL
// POS Cloud sin tener el punto de venta. Guarda su identidad y su licencia, genera datos
// inventados pero coherentes con las reglas de AD-EL POS, arma lotes y los envía a la nube
// con el cliente de referencia del contrato.
//
// Para ver sus comandos: pos-simulator ayuda
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/eliver-perez/adelpos-cloud/tools/pos-simulator/sim"
)

// main ejecuta el simulador con los argumentos del sistema. Control-C lo detiene sin
// perder nada: los lotes armados quedan guardados y se envían en la siguiente ejecución.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := sim.Run(ctx, sim.Environment{
		Args:   os.Args[1:],
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	})
	stop()
	os.Exit(code)
}
