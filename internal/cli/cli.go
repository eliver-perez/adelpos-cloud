// Package cli es la línea de comandos de «adelcloud»: el servidor de la API, las
// migraciones, el mantenimiento diario y los comandos de administración.
//
// Está separado de cmd/adelcloud para poder probarlo: Run recibe los argumentos, las
// variables de entorno, el reloj y las salidas, y devuelve el código de salida.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/eliver-perez/adelpos-cloud/internal/admin"
	"github.com/eliver-perez/adelpos-cloud/internal/clock"
	"github.com/eliver-perez/adelpos-cloud/internal/config"
)

// Version es la versión del programa: la que dice «adelcloud version». La versión del contrato
// con AD-EL POS va aparte (contracts/v1, ContractVersion): desde la 1.1.0-rc.2 pueden ser
// distintas (D-137). En la 1.1.0 vuelven a coincidir, y en la 1.1.1 siguen juntas (D-150).
const Version = "1.1.1"

// Códigos de salida del programa.
const (
	// ExitOK: todo salió bien.
	ExitOK = 0
	// ExitFailure: el comando no se pudo completar.
	ExitFailure = 1
	// ExitUsage: el comando está mal escrito.
	ExitUsage = 2
)

// Environment es lo que rodea a una ejecución del programa. En producción viene del
// sistema; en las pruebas, de la prueba.
type Environment struct {
	// Args son los argumentos, sin el nombre del programa.
	Args []string
	// Stdin es la entrada. De ahí leen la contraseña los comandos del usuario del panel: si
	// es una terminal, sin mostrarla.
	Stdin io.Reader
	// Stdout y Stderr son las salidas.
	Stdout io.Writer
	Stderr io.Writer
	// Getenv lee una variable de entorno.
	Getenv func(string) string
	// Clock es la hora de la nube. Si es nil se usa la del sistema.
	Clock clock.Clock
	// Username es el usuario del sistema que ejecuta el comando. Queda en la bitácora de
	// cada acción de administración.
	Username string
	// Ready, si no es nil, recibe la dirección en la que quedó escuchando la API (o el
	// panel). Lo usan las pruebas para saber cuándo pueden llamarlo.
	Ready func(address string)
}

// usage es la ayuda general.
const usage = `adelcloud: el servicio de ADEL POS Cloud.

Uso:
  adelcloud [--config <archivo>] <comando> [opciones]

Comandos:
  api           Arranca el servidor de la API (escucha solo en la propia máquina).
  panel         Arranca el panel de administración (otra dirección, también solo en la propia máquina).
  migrate       Aplica las migraciones de la base de datos (usuario dueño).
  maintenance   Limpieza diaria: desafíos vencidos, lotes originales viejos y claves vencidas.
  admin         Comandos de administración. Para verlos: adelcloud admin ayuda
  version       Muestra la versión.

La configuración se lee de variables de entorno ADELCLOUD_… (ver deploy/config/).
Con --config <archivo> se leen además de un archivo de renglones NOMBRE=valor; una variable
que ya esté en el entorno tiene preferencia sobre la del archivo. La opción se puede repetir:
si una variable está en varios archivos, vale la del primero.
`

// Run ejecuta el programa y devuelve su código de salida. ctx se cancela para detener el
// servidor de la API de forma ordenada.
func Run(ctx context.Context, environment Environment) int {
	if environment.Clock == nil {
		environment.Clock = clock.System{}
	}
	arguments := environment.Args

	// La opción general --config va antes del comando y se puede repetir. Cada archivo se
	// consulta solo si los anteriores (y el entorno del proceso) no traen la variable.
	getenv := environment.Getenv
	for len(arguments) > 0 && strings.HasPrefix(arguments[0], "-") {
		name, value, hasValue := strings.Cut(strings.TrimLeft(arguments[0], "-"), "=")
		switch name {
		case "config":
			arguments = arguments[1:]
			if !hasValue {
				if len(arguments) == 0 {
					fmt.Fprintln(environment.Stderr, "A la opción --config le falta el archivo.")
					return ExitUsage
				}
				value = arguments[0]
				arguments = arguments[1:]
			}
			fromFile, err := readConfigFile(value)
			if err != nil {
				fmt.Fprintf(environment.Stderr, "No se pudo leer el archivo de configuración: %v\n", err)
				return ExitFailure
			}
			previous := getenv
			getenv = func(key string) string {
				if fromEnvironment := previous(key); fromEnvironment != "" {
					return fromEnvironment
				}
				return fromFile[key]
			}
		case "h", "help", "ayuda":
			fmt.Fprint(environment.Stdout, usage)
			return ExitOK
		default:
			fmt.Fprintf(environment.Stderr, "La opción %s no existe.\n\n%s", arguments[0], usage)
			return ExitUsage
		}
	}
	environment.Getenv = getenv

	if len(arguments) == 0 {
		fmt.Fprint(environment.Stderr, usage)
		return ExitUsage
	}
	command, rest := arguments[0], arguments[1:]
	switch command {
	case "ayuda", "help":
		fmt.Fprint(environment.Stdout, usage)
		return ExitOK
	case "version":
		fmt.Fprintf(environment.Stdout, "adelcloud %s\n", Version)
		return ExitOK
	case "api", "panel", "migrate", "maintenance":
		if len(rest) > 0 {
			fmt.Fprintf(environment.Stderr, "El comando «%s» no lleva opciones.\n", command)
			return ExitUsage
		}
	case "admin":
		// Sus opciones las revisa cada comando de administración.
	default:
		fmt.Fprintf(environment.Stderr, "El comando «%s» no existe.\n\n%s", command, usage)
		return ExitUsage
	}

	// La ayuda de administración no necesita configuración ni base de datos.
	if command == "admin" && (len(rest) == 0 || rest[0] == "ayuda" || rest[0] == "help" || rest[0] == "-h" || rest[0] == "--help") {
		fmt.Fprint(environment.Stdout, adminUsage)
		if len(rest) == 0 {
			return ExitUsage
		}
		return ExitOK
	}

	settings, err := config.Load(environment.Getenv)
	if err != nil {
		fmt.Fprintf(environment.Stderr, "Configuración inválida: %v\n", err)
		return ExitFailure
	}

	switch command {
	case "api":
		err = runAPI(ctx, environment, settings)
	case "panel":
		err = runPanel(ctx, environment, settings)
	case "migrate":
		err = runMigrate(ctx, environment, settings)
	case "maintenance":
		err = runMaintenance(ctx, environment, settings)
	case "admin":
		err = runAdmin(ctx, environment, settings, rest)
	}
	return report(environment, err)
}

// usageError es un comando mal escrito: se explica y el programa sale con ExitUsage.
type usageError struct {
	message string
}

// Error implementa la interfaz error.
func (problem *usageError) Error() string {
	return problem.message
}

// report escribe el error de un comando, si lo hubo, y devuelve el código de salida.
func report(environment Environment, err error) int {
	if err == nil {
		return ExitOK
	}
	var badUsage *usageError
	if errors.As(err, &badUsage) {
		fmt.Fprintln(environment.Stderr, badUsage.message)
		return ExitUsage
	}
	// Un error de quien ejecuta el comando (un identificador que no existe…) se muestra tal
	// cual, sin la palabra «error»: no es una falla del servicio.
	var userProblem *admin.UserError
	if errors.As(err, &userProblem) {
		fmt.Fprintln(environment.Stderr, userProblem.Message)
		return ExitFailure
	}
	fmt.Fprintf(environment.Stderr, "Error: %v\n", err)
	return ExitFailure
}

// readConfigFile lee un archivo de configuración: renglones NOMBRE=valor, con el mismo
// formato que un EnvironmentFile de systemd. Ignora los renglones vacíos y los comentarios
// (#). Un valor puede ir entre comillas simples o dobles, que se quitan.
func readConfigFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		name, value, found := strings.Cut(text, "=")
		name = strings.TrimSpace(name)
		if !found || name == "" || strings.ContainsAny(name, " \t") {
			return nil, fmt.Errorf("el renglón %d de %s no tiene la forma NOMBRE=valor", line, path)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		values[name] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return values, nil
}
