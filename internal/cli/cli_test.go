package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eliver-perez/adelpos-cloud/internal/wire"
)

// run ejecuta el programa sin base de datos y devuelve sus salidas y su código.
func run(variables map[string]string, arguments ...string) (stdout string, stderr string, code int) {
	var out, errs bytes.Buffer
	code = Run(context.Background(), Environment{
		Args:   arguments,
		Stdout: &out,
		Stderr: &errs,
		Getenv: func(name string) string { return variables[name] },
	})
	return out.String(), errs.String(), code
}

// TestHelpAndVersion comprueba lo que el programa responde sin configuración.
func TestHelpAndVersion(t *testing.T) {
	stdout, _, code := run(nil, "version")
	if code != ExitOK || stdout != "adelcloud "+Version+"\n" {
		t.Errorf("version: %d %q", code, stdout)
	}
	for _, arguments := range [][]string{{"ayuda"}, {"help"}, {"--help"}, {"-h"}} {
		stdout, _, code := run(nil, arguments...)
		if code != ExitOK || !strings.Contains(stdout, "adelcloud [--config <archivo>] <comando>") {
			t.Errorf("%v: %d %q", arguments, code, stdout)
		}
	}
	stdout, _, code = run(nil, "admin", "ayuda")
	if code != ExitOK {
		t.Errorf("admin ayuda: código %d", code)
	}
	// La ayuda de administración lista los once comandos de la etapa 1 y los de la etapa 3.
	commands := []string{
		"cuenta-crear", "cuenta-suspender", "cuenta-reactivar", "sucursal-crear", "sucursal-licencia",
		"clave-generar", "desvincular", "listar", "alertas", "cuarentena", "registros",
		"sucursal-auto",
	}
	panelCommands := []string{"panel-usuario-crear", "panel-contrasena", "panel-2fa-restablecer"}
	for _, command := range append(append([]string{}, commands...), panelCommands...) {
		if !strings.Contains(stdout, "adelcloud admin "+command) {
			t.Errorf("la ayuda de administración no menciona %s", command)
		}
		_, isAdmin := adminCommands[command]
		_, isPanel := panelUserCommands[command]
		if !isAdmin && !isPanel {
			t.Errorf("el comando %s está en la ayuda y no existe", command)
		}
	}
	if len(adminCommands) != len(commands) || len(panelUserCommands) != len(panelCommands) {
		t.Errorf("hay %d+%d comandos de administración y la ayuda documenta %d+%d",
			len(adminCommands), len(panelUserCommands), len(commands), len(panelCommands))
	}
	// La ayuda general menciona el panel.
	stdout, _, _ = run(nil, "ayuda")
	if !strings.Contains(stdout, "  panel ") {
		t.Errorf("la ayuda general no menciona el comando panel")
	}
}

// TestConfigurationProblemsAreExplained comprueba que una configuración incompleta se
// explique con el nombre de la variable.
func TestConfigurationProblemsAreExplained(t *testing.T) {
	_, stderr, code := run(nil, "migrate")
	if code != ExitFailure || !strings.Contains(stderr, "ADELCLOUD_ENVIRONMENT") {
		t.Errorf("sin entorno: %d %q", code, stderr)
	}
	variables := map[string]string{"ADELCLOUD_ENVIRONMENT": "test", "ADELCLOUD_PUBLIC_HOST": "localhost:8710"}
	for command, variable := range map[string]string{
		"migrate":     "ADELCLOUD_DATABASE_OWNER_URL",
		"maintenance": "ADELCLOUD_DATABASE_OWNER_URL",
		"api":         "ADELCLOUD_DATABASE_URL",
	} {
		_, stderr, code := run(variables, command)
		if code != ExitFailure || !strings.Contains(stderr, variable) {
			t.Errorf("%s sin %s: %d %q", command, variable, code, stderr)
		}
	}
	_, stderr, code = run(variables, "admin", "listar")
	if code != ExitFailure || !strings.Contains(stderr, "ADELCLOUD_DATABASE_OWNER_URL") {
		t.Errorf("admin sin conexión: %d %q", code, stderr)
	}
}

// TestReadConfigFile comprueba el formato del archivo de configuración.
func TestReadConfigFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "adelcloud.env")
	content := "# comentario\n\n" +
		"ADELCLOUD_ENVIRONMENT=test\n" +
		"  ADELCLOUD_PUBLIC_HOST = cloud.sicrat.com  \n" +
		"ADELCLOUD_DATABASE_URL=postgres://app:p=a&b@127.0.0.1:5432/base?sslmode=disable\n" +
		"ENTRE_COMILLAS=\"valor con espacios\"\n" +
		"ENTRE_APOSTROFOS='otro valor'\n" +
		"VACIA=\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	values, err := readConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"ADELCLOUD_ENVIRONMENT": "test",
		"ADELCLOUD_PUBLIC_HOST": "cloud.sicrat.com",
		// Solo el primer «=» separa: el valor puede traer más.
		"ADELCLOUD_DATABASE_URL": "postgres://app:p=a&b@127.0.0.1:5432/base?sslmode=disable",
		"ENTRE_COMILLAS":         "valor con espacios",
		"ENTRE_APOSTROFOS":       "otro valor",
		"VACIA":                  "",
	}
	if len(values) != len(want) {
		t.Errorf("se leyeron %d variables, se esperaban %d: %v", len(values), len(want), values)
	}
	for name, value := range want {
		if values[name] != value {
			t.Errorf("%s = %q, esperado %q", name, values[name], value)
		}
	}

	for _, broken := range []string{"sin signo igual\n", "=valor\n", "CON ESPACIO=1\n"} {
		if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := readConfigFile(path); err == nil {
			t.Errorf("%q debía rechazarse", broken)
		}
	}
}

// TestConfigOptionCanBeRepeated comprueba el orden de preferencia de la configuración: primero
// el entorno del proceso, después el primer archivo de --config y al final los siguientes. En
// el VPS se usa así: un archivo con la configuración común y otro, aparte, con la conexión del
// usuario dueño.
func TestConfigOptionCanBeRepeated(t *testing.T) {
	folder := t.TempDir()
	common := filepath.Join(folder, "config.env")
	owner := filepath.Join(folder, "owner.env")
	write := func(path string, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Un puerto donde nadie escucha: el comando llega hasta intentar conectarse y falla ahí.
	const unreachable = "postgres://dueno:secreto@127.0.0.1:1/base?sslmode=disable&connect_timeout=2"
	write(common, "ADELCLOUD_ENVIRONMENT=test\nADELCLOUD_PUBLIC_HOST=localhost:8710\n")
	write(owner, "ADELCLOUD_DATABASE_OWNER_URL="+unreachable+"\n")

	// Con un solo archivo falta la conexión del dueño.
	_, stderr, code := run(nil, "--config", common, "admin", "listar")
	if code != ExitFailure || !strings.Contains(stderr, "ADELCLOUD_DATABASE_OWNER_URL") {
		t.Errorf("con un solo archivo: %d %q", code, stderr)
	}

	// Con los dos, la configuración está completa: el error ya es de conexión, y no repite
	// la contraseña.
	_, stderr, code = run(nil, "--config", common, "--config="+owner, "admin", "listar")
	if code != ExitFailure || strings.Contains(stderr, "ADELCLOUD_") || strings.Contains(stderr, "Configuración inválida") {
		t.Errorf("con los dos archivos debía fallar al conectarse, no por configuración: %d %q", code, stderr)
	}
	if strings.Contains(stderr, "secreto") {
		t.Errorf("el error repite la contraseña de la conexión: %q", stderr)
	}

	// El primer archivo tiene preferencia sobre los siguientes, y el entorno del proceso gana
	// a todos. Se nota por cuál variable se queja el programa: el nombre público inválido, o
	// (si el nombre público que quedó es válido) la conexión que le falta a «api».
	invalid := filepath.Join(folder, "invalido.env")
	write(invalid, "ADELCLOUD_PUBLIC_HOST=con espacios no\n")
	for name, check := range map[string]struct {
		variables map[string]string
		arguments []string
		wanted    string
	}{
		"el primer archivo gana al segundo": {
			arguments: []string{"--config", common, "--config", invalid, "api"},
			wanted:    "ADELCLOUD_DATABASE_URL",
		},
		"el primer archivo gana, con el orden invertido": {
			arguments: []string{"--config", invalid, "--config", common, "api"},
			wanted:    "ADELCLOUD_PUBLIC_HOST",
		},
		"el entorno gana a los archivos": {
			variables: map[string]string{"ADELCLOUD_PUBLIC_HOST": "localhost:8710"},
			arguments: []string{"--config", invalid, "--config", common, "api"},
			wanted:    "ADELCLOUD_DATABASE_URL",
		},
	} {
		_, stderr, code := run(check.variables, check.arguments...)
		if code != ExitFailure || !strings.Contains(stderr, check.wanted) {
			t.Errorf("%s: %d %q", name, code, stderr)
		}
	}

	// A --config le falta el archivo, o el archivo no existe.
	if _, _, code := run(nil, "--config"); code != ExitUsage {
		t.Errorf("--config sin archivo: código %d", code)
	}
	if _, stderr, code := run(nil, "--config", filepath.Join(folder, "no-existe.env"), "version"); code != ExitFailure || !strings.Contains(stderr, "No se pudo leer") {
		t.Errorf("--config con un archivo que no existe: %d %q", code, stderr)
	}
}

// TestZones comprueba cómo se muestran las horas: en la zona de la sucursal, o en UTC
// diciéndolo si la sucursal todavía no envía la suya.
func TestZones(t *testing.T) {
	instant := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)

	mexico := zoneOf("America/Mexico_City")
	if mexico.format(instant) != "2026-12-01 12:00:00" || mexico.describe() != "America/Mexico_City" {
		t.Errorf("Ciudad de México: %s (%s)", mexico.format(instant), mexico.describe())
	}
	tijuana := zoneOf("America/Tijuana")
	if tijuana.format(instant) != "2026-12-01 10:00:00" {
		t.Errorf("Tijuana: %s", tijuana.format(instant))
	}
	for _, name := range []string{"", "Marte/Olympus"} {
		unknown := zoneOf(name)
		if unknown.format(instant) != "2026-12-01 18:00:00" || !strings.HasPrefix(unknown.describe(), "UTC (") {
			t.Errorf("zona %q: %s (%s)", name, unknown.format(instant), unknown.describe())
		}
	}

	if mexico.formatOptional(nil) != "nunca" || mexico.formatOptional(&instant) != "2026-12-01 12:00:00" {
		t.Error("instante opcional mal mostrado")
	}
	text := "2026-12-16T06:30:00.000000Z"
	broken := "no es una fecha"
	if mexico.formatText(&text) != "2026-12-16 00:30:00" || mexico.formatText(nil) != "sin fecha" || mexico.formatText(&broken) != broken {
		t.Error("instante en texto mal mostrado")
	}
	if formatUTC(instant.In(mexico.location)) != "2026-12-01 18:00:00 UTC" {
		t.Errorf("UTC: %s", formatUTC(instant))
	}
}

// TestTexts comprueba los textos que arman los listados.
func TestTexts(t *testing.T) {
	numbers := map[int64]string{0: "0", 7: "7", 999: "999", 1000: "1,000", 1950000: "1,950,000", -1234567: "-1,234,567"}
	for number, want := range numbers {
		if got := thousands(number); got != want {
			t.Errorf("miles de %d: %q, esperado %q", number, got, want)
		}
	}

	seconds := func(value int64) *int64 { return &value }
	skews := map[string]*int64{
		"sin dato":                                   nil,
		"ninguna":                                    seconds(0),
		"el punto de venta va adelantado 12 s":       seconds(12),
		"el punto de venta va atrasado 5 min":        seconds(-300),
		"el punto de venta va adelantado 2 h 30 min": seconds(9000),
		"el punto de venta va atrasado 2 d 0 h":      seconds(-172800),
		"el punto de venta va adelantado 1 d 1 h":    seconds(90000),
	}
	for want, value := range skews {
		if got := skewText(value); got != want {
			t.Errorf("diferencia de hora: %q, esperado %q", got, want)
		}
	}

	histories := map[string]wire.HistoryStream{
		"no ha empezado":                                    {},
		"completa (1,950,000 registros)":                    {LastSequence: 390, Complete: true, SentRecords: 1950000, TotalRecords: 1950000},
		"en curso: 5,000 de 1,950,000 registros (0.3 %)":    {LastSequence: 1, SentRecords: 5000, TotalRecords: 1950000},
		"en curso: 975,000 de 1,950,000 registros (50.0 %)": {LastSequence: 195, SentRecords: 975000, TotalRecords: 1950000},
		"en curso: 10 registros":                            {LastSequence: 1, SentRecords: 10},
	}
	for want, history := range histories {
		if got := historyText(history); got != want {
			t.Errorf("carga inicial: %q, esperado %q", got, want)
		}
	}

	clouds := map[string]wire.Cloud{
		"activa":                              {Active: true, Reason: "active"},
		"activa, en días de tolerancia":       {Active: true, Reason: "grace"},
		"INACTIVA: la licencia está revocada": {Reason: "license_revoked"},
		"INACTIVA: la licencia venció":        {Reason: "license_expired"},
		"INACTIVA: ADEL POS Cloud venció":     {Reason: "expired"},
		"INACTIVA (motivo_nuevo)":             {Reason: "motivo_nuevo"},
		"activa (motivo_nuevo)":               {Active: true, Reason: "motivo_nuevo"},
	}
	for want, cloud := range clouds {
		if got := cloudText(cloud); got != want {
			t.Errorf("estado de cloud: %q, esperado %q", got, want)
		}
	}
	if statusText("active") != "activa" || statusText("suspended") != "SUSPENDIDA" || statusText("otro") != "otro" {
		t.Error("estado de cuenta mal traducido")
	}
	if compactJSON([]byte("{ \"a\": 1,\n \"b\": [1, 2] }")) != `{"a":1,"b":[1,2]}` || compactJSON([]byte("roto")) != "roto" {
		t.Error("JSON compacto mal armado")
	}
}
