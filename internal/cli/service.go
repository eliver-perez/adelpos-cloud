package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eliver-perez/adelpos-cloud/internal/config"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
	"github.com/eliver-perez/adelpos-cloud/internal/maintenance"
)

// Tiempos de espera del servidor HTTP. Nginx está delante y tiene los suyos; estos protegen
// al servicio si alguien llega directo o si Nginx se queda esperando.
const (
	// readHeaderTimeout: tiempo para recibir los encabezados de una petición.
	readHeaderTimeout = 10 * time.Second
	// readTimeout: tiempo para recibir la petición completa (un lote de hasta 4 MiB).
	readTimeout = 2 * time.Minute
	// writeTimeout: tiempo para atender y responder. Es mayor que el tiempo que la API le da
	// a una petición (150 s), para que siempre alcance a responder.
	writeTimeout = 3 * time.Minute
	// idleTimeout: tiempo que una conexión puede quedar abierta sin peticiones.
	idleTimeout = 90 * time.Second
	// shutdownTimeout: tiempo que se espera a las peticiones en curso al apagar.
	shutdownTimeout = 30 * time.Second
	// maxHeaderBytes: tamaño máximo de los encabezados.
	maxHeaderBytes = 16 << 10
)

// runAPI arranca el servidor de la API y lo mantiene hasta que ctx se cancela (SIGINT o
// SIGTERM), cuando termina las peticiones en curso y se detiene.
func runAPI(ctx context.Context, environment Environment, settings *config.Config) error {
	if err := settings.RequireAPI(); err != nil {
		return err
	}
	// Las reglas de arranque de las llaves: el servicio no inicia con llaves de otro entorno
	// ni con llaves de prueba fuera de la propia máquina.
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

	logger := slog.New(slog.NewTextHandler(environment.Stderr, nil))
	api := httpapi.New(httpapi.Options{
		Environment:         settings.Environment,
		PublicHost:          settings.PublicHost,
		Pool:                pool,
		Clock:               environment.Clock,
		Keys:                keys,
		TrustedProxies:      settings.TrustedProxies,
		ClockWarningSeconds: settings.ClockWarningSeconds(),
		Limits:              httpapi.DefaultLimits(),
		Logger:              logger,
	})
	server := &http.Server{
		Handler:           api,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	listener, err := net.Listen("tcp", settings.Listen)
	if err != nil {
		return fmt.Errorf("no se pudo escuchar en %s: %w", settings.Listen, err)
	}
	logger.Info("ADEL POS Cloud escuchando",
		"version", Version,
		"address", listener.Addr().String(),
		"environment", settings.Environment,
		"public_host", settings.PublicHost,
		"license_keys", len(keys))
	if environment.Ready != nil {
		environment.Ready(listener.Addr().String())
	}

	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()

	select {
	case err := <-failed:
		return fmt.Errorf("el servidor HTTP se detuvo: %w", err)
	case <-ctx.Done():
	}

	// Apagado ordenado: no se aceptan peticiones nuevas y se espera a las que están en curso.
	// Un lote a medias se revierte completo y el punto de venta lo reintenta.
	logger.Info("deteniendo ADEL POS Cloud")
	shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		return fmt.Errorf("el servidor no terminó a tiempo las peticiones en curso: %w", err)
	}
	if err := <-failed; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// checkAppConnection revisa, antes de aceptar peticiones, que la conexión de la API sea
// segura y que la base esté migrada:
//
//   - el usuario no puede saltarse la seguridad por renglón (ni superusuario ni BYPASSRLS);
//   - el usuario no es el dueño de las tablas: el dueño tiene una política que lo deja ver
//     todas las cuentas, y la API nunca debe trabajar así;
//   - existen las funciones de búsqueda y el usuario puede ejecutarlas (la base está migrada).
func checkAppConnection(ctx context.Context, pool *pgxpool.Pool) error {
	checkContext, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	var user string
	var canBypass bool
	err := pool.QueryRow(checkContext,
		"SELECT current_user::text, rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user").Scan(&user, &canBypass)
	if err != nil {
		return fmt.Errorf("no se pudo revisar el usuario de la base: %w", err)
	}
	if canBypass {
		return fmt.Errorf("el usuario %q de ADELCLOUD_DATABASE_URL puede saltarse la seguridad por renglón (es superusuario o tiene BYPASSRLS): no se inicia", user)
	}

	var migrated, isOwner bool
	const query = `
		SELECT to_regclass('facts.records') IS NOT NULL,
		       EXISTS (
		           SELECT 1
		           FROM pg_class c
		           JOIN pg_namespace n ON n.oid = c.relnamespace
		           JOIN pg_roles r ON r.oid = c.relowner
		           WHERE n.nspname IN ('core', 'ingest', 'facts', 'ops', 'panel') AND r.rolname = current_user
		       )`
	if err := pool.QueryRow(checkContext, query).Scan(&migrated, &isOwner); err != nil {
		return fmt.Errorf("no se pudo revisar la base: %w", err)
	}
	if !migrated {
		return errors.New("la base no tiene las tablas de ADEL POS Cloud. Corre primero: adelcloud migrate")
	}
	if isOwner {
		return fmt.Errorf("el usuario %q de ADELCLOUD_DATABASE_URL es dueño de tablas de la nube: la API debe usar el usuario de la aplicación, no el dueño. No se inicia", user)
	}

	var found int
	if err := pool.QueryRow(checkContext, "SELECT count(*) FROM core.find_link_code('')").Scan(&found); err != nil {
		return fmt.Errorf("la base no está lista para la API (¿faltó «adelcloud migrate» o se migró para otro usuario?): %w", err)
	}
	return nil
}

// runMigrate aplica las migraciones pendientes con el usuario dueño, y da al usuario de la
// aplicación los permisos que necesita.
func runMigrate(ctx context.Context, environment Environment, settings *config.Config) error {
	if err := settings.RequireOwner(); err != nil {
		return err
	}
	if settings.DatabaseURL == "" {
		return errors.New("falta ADELCLOUD_DATABASE_URL: de ahí se toma el nombre del usuario de la aplicación, al que las migraciones le dan permisos")
	}
	appRole, err := db.RoleFromURL(settings.DatabaseURL)
	if err != nil {
		return err
	}
	applied, err := db.Migrate(ctx, settings.DatabaseOwnerURL, appRole)
	if err != nil {
		return err
	}
	if len(applied) == 0 {
		fmt.Fprintln(environment.Stdout, "La base de datos ya estaba al día: no había migraciones pendientes.")
		return nil
	}
	fmt.Fprintf(environment.Stdout, "Migraciones aplicadas: %d\n", len(applied))
	for _, name := range applied {
		fmt.Fprintf(environment.Stdout, "  %s\n", name)
	}
	fmt.Fprintf(environment.Stdout, "Permisos dados al usuario de la aplicación: %s\n", appRole)
	return nil
}

// runMaintenance hace la limpieza diaria con el usuario dueño.
func runMaintenance(ctx context.Context, environment Environment, settings *config.Config) error {
	if err := settings.RequireOwner(); err != nil {
		return err
	}
	pool, err := db.Open(ctx, settings.DatabaseOwnerURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	result, err := maintenance.Run(ctx, pool, settings.RawBatchRetention, environment.Clock.Now())
	if err != nil {
		return err
	}
	fmt.Fprintln(environment.Stdout, "Mantenimiento terminado.")
	fmt.Fprintf(environment.Stdout, "  Desafíos vencidos borrados: %d\n", result.ChallengesDeleted)
	fmt.Fprintf(environment.Stdout, "  Lotes originales depurados (más de %d días): %d\n",
		int(settings.RawBatchRetention/(24*time.Hour)), result.RawBatchesPurged)
	fmt.Fprintf(environment.Stdout, "  Claves de conexión vencidas cerradas: %d\n", result.LinkCodesClosed)
	fmt.Fprintf(environment.Stdout, "  Sesiones del panel vencidas cerradas: %d\n", result.PanelSessionsClosed)
	fmt.Fprintf(environment.Stdout, "  Sesiones y dispositivos del panel borrados (más de %d días): %d\n",
		int(maintenance.PanelHistoryRetention/(24*time.Hour)), result.PanelHistoryDeleted)
	return nil
}
