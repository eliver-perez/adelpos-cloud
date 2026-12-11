package sim

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	// La zona horaria del restaurante simulado va dentro del programa: así funciona igual en
	// una computadora sin la base de zonas horarias.
	_ "time/tzdata"
)

// Códigos de salida del simulador.
const (
	// ExitOK: el comando terminó bien.
	ExitOK = 0
	// ExitFailure: el comando no se pudo completar.
	ExitFailure = 1
	// ExitUsage: el comando está mal escrito.
	ExitUsage = 2
)

// Environment es lo que rodea a una ejecución del simulador. En el programa viene del
// sistema; en las pruebas, de la prueba.
type Environment struct {
	// Args son los argumentos, sin el nombre del programa.
	Args []string
	// Stdout y Stderr son las salidas.
	Stdout io.Writer
	Stderr io.Writer
	// Now da la hora de la computadora. Si es nil se usa la del sistema.
	Now func() time.Time
	// Random es la fuente de números al azar para llaves, identificadores de lote y épocas.
	// Si es nil se usa la del sistema.
	Random io.Reader
	// HTTPClient hace las peticiones a la nube. Si es nil se usa el del cliente de referencia.
	HTTPClient *http.Client
	// Sleep espera entre un reintento y otro. Si es nil se usa time.Sleep.
	Sleep func(time.Duration)
}

// usage es la ayuda del simulador.
const usage = `pos-simulator: una instalación de AD-EL POS de mentira, para probar ADEL POS Cloud.

Hace lo mismo que hará AD-EL POS: guarda su identidad y su licencia, arma lotes con los
cambios de su base y los envía en orden. Cada instalación simulada vive en una carpeta.

Uso:
  pos-simulator <comando> --carpeta <carpeta> [opciones]

Los valores que aparecen junto a cada opción son los que se usan si no se da.

Identidad y licencia:
  identidad crear       Crea la identidad de la instalación: server_id y llave Ed25519.
  identidad fixture     Usa una identidad de los archivos de prueba del contrato.
                          --nombre installation-fixture-a | installation-fixture-b
  licencia-dev          Firma una licencia de desarrollo con la llave pública de prueba.
                        Solo la acepta una nube local.
                          --cloud-dias 30     días de vigencia de la función «cloud»
                          --cloud-gracia 5    días de tolerancia de la función «cloud»
                          --sin-cloud         licencia sin la función «cloud»
                          --licencia <uuid>   usar este license_id (para una transferencia)
                          --revision <n>      número de revisión (por omisión, la que sigue)
  licreq                Genera una solicitud de licencia sin internet (.licreq) para el
                        servidor de licencias de verdad.
                          --codigo-comercial XXXX   código comercial de la licencia
                          --accion activate         activate, renew o deactivate
                          --salida <archivo>        dónde guardarla
  licencia-importar     Guarda la licencia (.lic) que entregó el servidor de licencias.
                          --archivo respuesta.lic
  llaves-dev            Escribe el archivo de llaves públicas con el que una nube local
                        acepta las licencias de «licencia-dev». No lleva --carpeta.
                          --salida <archivo>        dónde guardarlo

Conexión con la nube:
  vincular              Vincula la instalación con una sucursal. Antes consulta el entorno
                        de la nube: si es otro, lo dice y no presenta la clave.
                          --url https://cloud.sicrat.com   dirección de la nube
                          --clave CLD-…                    clave de vinculación
                          --entorno test                   test (por omisión) o production
  vincular-auto         Vincula sin clave (conexión automática): consulta primero, muestra la
                        cuenta y la sucursal y el aviso, y vincula. La sucursal debe tener
                        registrado el license_id de la licencia, con «cloud» activa.
                          --url https://cloud.sicrat.com   dirección de la nube
                          --entorno test                   test (por omisión) o production
                          --solo-consultar                 consulta y no vincula
  estado                Muestra el estado local y el que reporta la nube.
  licencia-entregar     Entrega a la nube la licencia vigente de la carpeta.
  desvincular           Desvincula la instalación. La nube conserva los datos.

Datos:
  historial             Genera la base (si está vacía) y sube la carga inicial. Al terminar
                        manda el corte de control posterior a la carga, que debe cuadrar.
                          --cuentas 200           cuentas ya cerradas de días anteriores
                          --legacy-ventas 2000    ventas del sistema anterior
                          --por-lote 5000         registros por lote, como máximo
                          --dias <n>              en cuántos días se reparten las cuentas
                          --solo-generar          genera la base y no sube nada
                          --gzip                  envía los lotes comprimidos
  operar                Simula un rato de operación de hoy y envía los cambios.
                          --cuentas 50            cuentas que se atienden
                          --cerrar-turno          cierra los turnos de caja al terminar
                          --gzip                  envía los lotes comprimidos
  corte-control         Envía el corte de control diario y exige que cuadre. Dice a qué
                        hora lo mandaría AD-EL POS en esta instalación.

Casos de prueba:
  repetir               Reenvía idéntico el último lote: la nube debe marcarlo «duplicate».
  sin-internet          Acumula lotes sin enviar y después los envía en orden.
                          --lotes 10              cuántos lotes acumula
                          --cuentas 2             cuentas por lote
  restaurar             Restaura un respaldo: época nueva y carga inicial otra vez.
                          --perder 5              pierde las últimas 5 cuentas
                          --desde <carpeta>       el respaldo es la base de otra instalación
                          --por-lote 5000         registros por lote, como máximo
                          --gzip                  envía los lotes comprimidos
  epoca-nueva           Empieza una época nueva a propósito (cambia la semilla de la
                        época) y sube la carga inicial otra vez, con la misma base.
                          --por-lote 5000         registros por lote, como máximo
                          --gzip                  envía los lotes comprimidos
  legacy-importar       Importa el historial del sistema anterior con AD-EL POS ya
                        instalado. Si ya había un lote, el nuevo lo reemplaza. Vinculada,
                        empieza después una época nueva. Solo en una base sin operación
                        propia (generada con «historial --cuentas 0»).
                          --legacy-ventas 2000    ventas del lote nuevo
                          --por-lote 5000         registros por lote, como máximo
                          --gzip                  envía los lotes comprimidos
  copia                 Reenvía una secuencia ya enviada con otro contenido: la nube debe
                        rechazarla con «sequence_conflict».
  reloj                 Corre la hora del punto de venta y consulta el estado.
                          --desfase 48h           cuánto se corre (0 la regresa a la real)

  ayuda                 Muestra esta ayuda.
`

// hint es la línea que acompaña a un error de uso.
const hint = "\nPara ver cómo se usa: pos-simulator ayuda"

// usageProblem es un comando mal escrito: se explica y el programa sale con ExitUsage.
type usageProblem struct {
	message string
}

// Error implementa la interfaz error.
func (problem *usageProblem) Error() string {
	return problem.message
}

// usageError arma un error de uso con su explicación.
func usageError(message string) error {
	return &usageProblem{message: message}
}

// command es un comando del simulador.
type command func(ctx context.Context, environment *Environment, arguments []string) error

// commands son los comandos del simulador, por nombre.
var commands = map[string]command{
	"identidad crear":   identityCreate,
	"identidad fixture": identityFixture,
	"licencia-dev":      licenseDev,
	"licreq":            licenseRequestCommand,
	"licencia-importar": licenseImport,
	"llaves-dev":        devKeys,
	"vincular":          link,
	"vincular-auto":     autoLink,
	"estado":            status,
	"licencia-entregar": licenseDeliver,
	"desvincular":       unlink,
	"historial":         history,
	"operar":            operate,
	"corte-control":     checkpoint,
	"repetir":           repeat,
	"sin-internet":      offline,
	"restaurar":         restore,
	"epoca-nueva":       purposeEpoch,
	"legacy-importar":   legacyImport,
	"copia":             copyBatch,
	"reloj":             clockShift,
}

// Run ejecuta el simulador y devuelve su código de salida.
func Run(ctx context.Context, environment Environment) int {
	if environment.Now == nil {
		environment.Now = time.Now
	}
	if environment.Random == nil {
		environment.Random = rand.Reader
	}
	if environment.Sleep == nil {
		environment.Sleep = time.Sleep
	}

	arguments := environment.Args
	if len(arguments) == 0 {
		fmt.Fprint(environment.Stderr, usage)
		return ExitUsage
	}
	name, rest := arguments[0], arguments[1:]
	switch name {
	case "ayuda", "help", "-h", "--help":
		fmt.Fprint(environment.Stdout, usage)
		return ExitOK
	case "identidad":
		// «identidad» lleva una segunda palabra: crear o fixture.
		if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
			fmt.Fprintln(environment.Stderr, "A «identidad» le falta decir qué hacer: «identidad crear» o «identidad fixture»."+hint)
			return ExitUsage
		}
		name, rest = name+" "+rest[0], rest[1:]
	}
	run, found := commands[name]
	if !found {
		fmt.Fprintf(environment.Stderr, "El comando «%s» no existe.%s\n", name, hint)
		return ExitUsage
	}
	return report(&environment, run(ctx, &environment, rest))
}

// report escribe el error de un comando, si lo hubo, y devuelve el código de salida.
func report(environment *Environment, err error) int {
	if err == nil {
		return ExitOK
	}
	var badUsage *usageProblem
	if errors.As(err, &badUsage) {
		fmt.Fprintln(environment.Stderr, badUsage.message+hint)
		return ExitUsage
	}
	fmt.Fprintf(environment.Stderr, "Error: %v\n", err)
	return ExitFailure
}

// options junta las opciones de un comando. Casi todos llevan --carpeta.
type options struct {
	set *flag.FlagSet
	// folder es el valor de --carpeta. Es nil en los comandos que no trabajan sobre la
	// carpeta de una instalación (newPlainOptions).
	folder *string
}

// newOptions prepara las opciones de un comando que trabaja sobre la carpeta de una
// instalación: lleva --carpeta.
func newOptions(name string) *options {
	current := newPlainOptions(name)
	current.folder = current.set.String("carpeta", "", "carpeta de la instalación simulada")
	return current
}

// newPlainOptions prepara las opciones de un comando que no trabaja sobre la carpeta de una
// instalación: no lleva --carpeta.
func newPlainOptions(name string) *options {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	// Los mensajes de error los escribe parse, en español.
	set.SetOutput(io.Discard)
	return &options{set: set}
}

// parse lee los argumentos. Devuelve un error de uso, en español, si alguno no corresponde.
func (current *options) parse(arguments []string) error {
	err := current.set.Parse(arguments)
	name := current.set.Name()
	switch {
	case err == nil:
	case errors.Is(err, flag.ErrHelp):
		return usageError(usage)
	case strings.HasPrefix(err.Error(), "flag provided but not defined: "):
		option := strings.TrimPrefix(err.Error(), "flag provided but not defined: ")
		return usageError(fmt.Sprintf("«%s» no tiene la opción %s.", name, option))
	case strings.HasPrefix(err.Error(), "flag needs an argument: "):
		option := strings.TrimPrefix(err.Error(), "flag needs an argument: ")
		return usageError(fmt.Sprintf("A la opción %s de «%s» le falta su valor.", option, name))
	default:
		return usageError(fmt.Sprintf("Las opciones de «%s» no son válidas: %v.", name, err))
	}
	if extra := current.set.Args(); len(extra) > 0 {
		return usageError(fmt.Sprintf("«%s» no entiende «%s».", name, extra[0]))
	}
	return nil
}

// require comprueba que una opción obligatoria venga con valor.
func (current *options) require(name string, value string) error {
	if strings.TrimSpace(value) == "" {
		return usageError(fmt.Sprintf("A «%s» le falta la opción --%s.", current.set.Name(), name))
	}
	return nil
}

// openSession abre la carpeta de una instalación con todo lo que guarda: identidad, estado
// y base.
func openSession(environment *Environment, path string) (*Session, error) {
	folder, err := openFolder(path, false)
	if err != nil {
		return nil, err
	}
	identity, err := folder.loadIdentity()
	if err != nil {
		return nil, err
	}
	state, err := folder.loadState()
	if err != nil {
		return nil, err
	}
	base, err := folder.loadBase()
	if err != nil {
		return nil, err
	}
	return &Session{environment: environment, folder: folder, identity: identity, state: state, base: base}, nil
}
