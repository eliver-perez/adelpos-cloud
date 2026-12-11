package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"

	"github.com/eliver-perez/adelpos-cloud/internal/admin"
	"github.com/eliver-perez/adelpos-cloud/internal/audit"
	"github.com/eliver-perez/adelpos-cloud/internal/config"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/panel"
	"github.com/eliver-perez/adelpos-cloud/internal/panelauth"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
	adminweb "github.com/eliver-perez/adelpos-cloud/web/admin"
)

// Tiempos del servidor HTTP del panel. Las peticiones del panel son pequeñas: no hay lotes.
const (
	// panelReadTimeout: tiempo para recibir la petición completa.
	panelReadTimeout = 30 * time.Second
	// panelWriteTimeout: tiempo para atender y responder. Es mayor que el tiempo que el panel
	// le da a una petición (60 s).
	panelWriteTimeout = 90 * time.Second
)

// runPanel arranca el servidor del panel de administración (D-116) y lo mantiene hasta que
// ctx se cancela, igual que runAPI. Escucha en su propia dirección (ADELCLOUD_PANEL_LISTEN),
// distinta de la de la API, y trabaja con el usuario de la aplicación (D-118).
func runPanel(ctx context.Context, environment Environment, settings *config.Config) error {
	if err := settings.RequirePanel(); err != nil {
		return err
	}
	keys, err := settings.LoadKeys()
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, settings.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := checkAppConnection(ctx, pool); err != nil {
		return err
	}
	if err := checkPanelSchema(ctx, pool); err != nil {
		return err
	}

	logger := slog.New(slog.NewTextHandler(environment.Stderr, nil))
	handler, err := panel.New(panel.Options{
		Pool:                   pool,
		Clock:                  environment.Clock,
		Trust:                  state.Trust{Environment: settings.Environment, Keys: keys},
		Environment:            settings.Environment,
		PublicHost:             settings.PublicHost,
		TrustedProxies:         settings.TrustedProxies,
		Timezone:               settings.PanelTimezone,
		StaleAfter:             settings.PanelStaleAfter,
		LinkCodeTTL:            settings.LinkCodeTTL,
		ReplacementApprovalTTL: settings.ReplacementApprovalTTL,
		Version:                Version,
		Assets:                 adminweb.Files(),
		Logger:                 logger,
	})
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       panelReadTimeout,
		WriteTimeout:      panelWriteTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	listener, err := net.Listen("tcp", settings.PanelListen)
	if err != nil {
		return fmt.Errorf("no se pudo escuchar en %s: %w", settings.PanelListen, err)
	}
	logger.Info("panel de ADEL POS Cloud escuchando",
		"version", Version,
		"address", listener.Addr().String(),
		"environment", settings.Environment,
		"timezone", settings.PanelTimezone.String(),
		"license_keys", len(keys))
	if environment.Ready != nil {
		environment.Ready(listener.Addr().String())
	}

	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()

	select {
	case err := <-failed:
		return fmt.Errorf("el servidor HTTP del panel se detuvo: %w", err)
	case <-ctx.Done():
	}

	logger.Info("deteniendo el panel de ADEL POS Cloud")
	shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		return fmt.Errorf("el panel no terminó a tiempo las peticiones en curso: %w", err)
	}
	if err := <-failed; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// checkPanelSchema revisa que la base tenga el esquema del panel (migración 0003) y que el
// usuario de la aplicación pueda leerlo.
func checkPanelSchema(ctx context.Context, pool *pgxpool.Pool) error {
	checkContext, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var users int
	if err := pool.QueryRow(checkContext, "SELECT count(*) FROM panel.users").Scan(&users); err != nil {
		return fmt.Errorf("la base no está lista para el panel (¿faltó «adelcloud migrate» de la 1.1.0?): %w", err)
	}
	return nil
}

// panelUserCommand es un comando de la terminal que toca al usuario del panel (D-125). Recibe
// el entorno completo porque lee la contraseña de la terminal.
type panelUserCommand func(ctx context.Context, environment Environment, pool *pgxpool.Pool, arguments []string) error

// panelUserCommands son los comandos del usuario del panel, por nombre. Van con los de
// administración («adelcloud admin …») y usan el usuario dueño de la base.
var panelUserCommands = map[string]panelUserCommand{
	"panel-usuario-crear":   panelUserCreate,
	"panel-contrasena":      panelPassword,
	"panel-2fa-restablecer": panelResetSecondFactor,
}

// runPanelUserCommand ejecuta un comando del usuario del panel con el usuario dueño.
func runPanelUserCommand(ctx context.Context, environment Environment, settings *config.Config, command panelUserCommand, arguments []string) error {
	if err := settings.RequireOwner(); err != nil {
		return err
	}
	pool, err := db.Open(ctx, settings.DatabaseOwnerURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return command(ctx, environment, pool, arguments)
}

// terminalEntry es el renglón de bitácora de un comando de la terminal: quién lo corrió.
func terminalEntry(environment Environment) panel.AuditEntry {
	return panel.AuditEntry{Actor: audit.AdminActor(environment.Username), IP: "terminal"}
}

// panelUserCreate crea el usuario del panel: pide la contraseña dos veces, sin mostrarla.
func panelUserCreate(ctx context.Context, environment Environment, pool *pgxpool.Pool, arguments []string) error {
	flags := newOptions("panel-usuario-crear")
	email := flags.set.String("correo", "", "correo del administrador")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := flags.require("correo", *email); err != nil {
		return err
	}
	normalized, err := panel.NormalizeEmail(*email)
	if err != nil {
		return userProblem(err)
	}
	if _, err := panel.UserEmail(ctx, pool); err == nil {
		return userProblem(panel.ErrUserExists)
	} else if !errors.Is(err, panel.ErrNoUser) {
		return err
	}
	hash, err := askNewPassword(environment)
	if err != nil {
		return err
	}
	now := environment.Clock.Now()
	err = db.InTransaction(ctx, pool, func(tx pgx.Tx) error {
		return panel.CreateUser(ctx, tx, terminalEntry(environment), normalized, hash, now)
	})
	if errors.Is(err, panel.ErrUserExists) || errors.Is(err, panel.ErrBadEmail) {
		return userProblem(err)
	}
	if err != nil {
		return err
	}
	out := environment.Stdout
	fmt.Fprintln(out, "Usuario del panel creado.")
	fmt.Fprintf(out, "  Correo:  %s\n", normalized)
	fmt.Fprintln(out, "\nSiguiente paso: entra al panel con ese correo y esa contraseña. La primera vez te pide")
	fmt.Fprintln(out, "activar el segundo factor con una aplicación de códigos (QR) y te da 10 códigos de respaldo.")
	return nil
}

// panelPassword cambia la contraseña del usuario del panel sin pedir la anterior. Cierra todas
// sus sesiones y olvida sus dispositivos recordados.
func panelPassword(ctx context.Context, environment Environment, pool *pgxpool.Pool, arguments []string) error {
	flags := newOptions("panel-contrasena")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	email, err := panel.UserEmail(ctx, pool)
	if errors.Is(err, panel.ErrNoUser) {
		return userProblem(err)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(environment.Stderr, "Nueva contraseña para %s.\n", email)
	hash, err := askNewPassword(environment)
	if err != nil {
		return err
	}
	entry := terminalEntry(environment)
	entry.Email = email
	now := environment.Clock.Now()
	err = db.InTransaction(ctx, pool, func(tx pgx.Tx) error {
		return panel.SetPassword(ctx, tx, entry, hash, now)
	})
	if errors.Is(err, panel.ErrNoUser) {
		return userProblem(err)
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(environment.Stdout, "Contraseña del panel cambiada.")
	fmt.Fprintln(environment.Stdout, "Se cerraron todas las sesiones y se olvidaron los dispositivos recordados.")
	return nil
}

// panelResetSecondFactor borra el segundo factor del usuario del panel, sus códigos de
// respaldo, sus sesiones y sus dispositivos. Al entrar otra vez se activa de nuevo.
func panelResetSecondFactor(ctx context.Context, environment Environment, pool *pgxpool.Pool, arguments []string) error {
	flags := newOptions("panel-2fa-restablecer")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	email, err := panel.UserEmail(ctx, pool)
	if errors.Is(err, panel.ErrNoUser) {
		return userProblem(err)
	}
	if err != nil {
		return err
	}
	entry := terminalEntry(environment)
	entry.Email = email
	now := environment.Clock.Now()
	err = db.InTransaction(ctx, pool, func(tx pgx.Tx) error {
		return panel.ResetSecondFactor(ctx, tx, entry, now)
	})
	if errors.Is(err, panel.ErrNoUser) {
		return userProblem(err)
	}
	if err != nil {
		return err
	}
	out := environment.Stdout
	fmt.Fprintf(out, "Segundo factor de %s restablecido.\n", email)
	fmt.Fprintln(out, "Se borraron el secreto, los códigos de respaldo, las sesiones y los dispositivos recordados.")
	fmt.Fprintln(out, "La próxima vez que entres al panel te pedirá activar el segundo factor otra vez.")
	return nil
}

// userProblem convierte un error de quien corre el comando (que ya explica qué hacer) en un
// mensaje que se muestra tal cual, con mayúscula inicial y sin la palabra «error».
func userProblem(err error) error {
	message := err.Error()
	if !strings.HasSuffix(message, ".") {
		message += "."
	}
	return &admin.UserError{Message: strings.ToUpper(message[:1]) + message[1:]}
}

// askNewPassword pide una contraseña nueva y devuelve su hash argon2id. En una terminal la
// pide dos veces sin mostrarla; si la entrada no es una terminal (un guion o una prueba), lee
// un solo renglón.
func askNewPassword(environment Environment) (string, error) {
	password, err := readSecret(environment, "Contraseña (mínimo 12 caracteres): ", "Repítela: ")
	if err != nil {
		return "", err
	}
	if err := panelauth.CheckPasswordLength(password); err != nil {
		return "", userProblem(err)
	}
	return panelauth.HashPassword(password)
}

// readSecret lee una contraseña. En una terminal apaga el eco y la pide dos veces (con los
// dos textos dados); fuera de una terminal lee un renglón de la entrada.
func readSecret(environment Environment, prompt string, again string) (string, error) {
	if environment.Stdin == nil {
		return "", errors.New("no hay de dónde leer la contraseña")
	}
	if file, isFile := environment.Stdin.(*os.File); isFile && term.IsTerminal(int(file.Fd())) {
		first, err := readHidden(environment.Stderr, file, prompt)
		if err != nil {
			return "", err
		}
		second, err := readHidden(environment.Stderr, file, again)
		if err != nil {
			return "", err
		}
		if first != second {
			return "", &admin.UserError{Message: "Las dos contraseñas no coinciden. No se cambió nada."}
		}
		return first, nil
	}
	line, err := bufio.NewReader(environment.Stdin).ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", errors.New("no se recibió la contraseña por la entrada")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// readHidden muestra un texto y lee un renglón de la terminal sin mostrar lo que se escribe.
func readHidden(out io.Writer, file *os.File, prompt string) (string, error) {
	fmt.Fprint(out, prompt)
	secret, err := term.ReadPassword(int(file.Fd()))
	fmt.Fprintln(out)
	if err != nil {
		return "", fmt.Errorf("no se pudo leer la contraseña: %w", err)
	}
	return string(secret), nil
}
