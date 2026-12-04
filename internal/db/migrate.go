package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/eliver-perez/adelpos-cloud/migrations"
)

// migrationLock es el número del candado consultivo que evita que dos «adelcloud migrate»
// corran a la vez sobre la misma base.
const migrationLock int64 = 7107100001

// appRolePlaceholder es el texto que cada migración usa en lugar del nombre del usuario de
// la aplicación. Se sustituye al aplicar.
const appRolePlaceholder = "{{app_role}}"

// roleNamePattern es la forma admitida del nombre de un usuario de PostgreSQL. Es más
// estricta que la de PostgreSQL a propósito: el nombre se escribe dentro de las migraciones.
var roleNamePattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// RoleFromURL devuelve el usuario de una cadena de conexión. Sirve para saber a quién dar
// permisos: el usuario de ADELCLOUD_DATABASE_URL es el usuario de la aplicación.
func RoleFromURL(url string) (string, error) {
	connConfig, err := pgx.ParseConfig(url)
	if err != nil {
		return "", errors.New("la cadena de conexión a PostgreSQL no es válida")
	}
	if !roleNamePattern.MatchString(connConfig.User) {
		return "", fmt.Errorf("el usuario %q de la conexión no tiene un nombre admitido (minúsculas, números y guion bajo)", connConfig.User)
	}
	return connConfig.User, nil
}

// Migrate aplica, en orden, las migraciones que falten.
//
// ownerURL es la conexión del usuario dueño de la base y appRole el nombre del usuario de la
// aplicación, que recibe los permisos. Cada migración corre en su propia transacción, junto
// con su anotación en ops.schema_migrations: o se aplica completa o no se aplica.
//
// Devuelve los nombres de las migraciones que aplicó en esta llamada.
func Migrate(ctx context.Context, ownerURL string, appRole string) ([]string, error) {
	return migrateUpTo(ctx, ownerURL, appRole, "")
}

// migrateUpTo hace el trabajo de Migrate. Con last distinto de "" se detiene después de la
// migración con ese nombre: lo usan las pruebas para dejar una base como la tenía una versión
// anterior y comprobar que la migración siguiente conserva sus datos.
func migrateUpTo(ctx context.Context, ownerURL string, appRole string, last string) ([]string, error) {
	if !roleNamePattern.MatchString(appRole) {
		return nil, fmt.Errorf("el usuario de la aplicación %q no tiene un nombre admitido", appRole)
	}
	connConfig, err := pgx.ParseConfig(ownerURL)
	if err != nil {
		return nil, errors.New("la cadena de conexión del usuario dueño no es válida")
	}
	if connConfig.User == appRole {
		return nil, errors.New("el usuario dueño y el de la aplicación son el mismo: la aplicación no debe ser dueña de las tablas")
	}
	connection, err := pgx.ConnectConfig(ctx, connConfig)
	if err != nil {
		return nil, fmt.Errorf("no se pudo conectar como usuario dueño: %w", err)
	}
	defer connection.Close(context.WithoutCancel(ctx))

	// El candado se suelta solo al cerrar la conexión, pase lo que pase.
	if _, err := connection.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLock); err != nil {
		return nil, fmt.Errorf("no se pudo tomar el candado de migraciones: %w", err)
	}

	if _, err := connection.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS ops"); err != nil {
		return nil, fmt.Errorf("no se pudo crear el esquema ops: %w", err)
	}
	const createTable = `
		CREATE TABLE IF NOT EXISTS ops.schema_migrations (
			name        text PRIMARY KEY,
			applied_at  timestamptz NOT NULL DEFAULT now()
		)`
	if _, err := connection.Exec(ctx, createTable); err != nil {
		return nil, fmt.Errorf("no se pudo crear la lista de migraciones: %w", err)
	}

	names, err := migrationNames()
	if err != nil {
		return nil, err
	}
	var applied []string
	for _, name := range names {
		if last != "" && name > last {
			break
		}
		var done bool
		err := connection.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM ops.schema_migrations WHERE name = $1)", name).Scan(&done)
		if err != nil {
			return applied, fmt.Errorf("no se pudo consultar la lista de migraciones: %w", err)
		}
		if done {
			continue
		}
		if err := applyMigration(ctx, connection, name, appRole); err != nil {
			return applied, err
		}
		applied = append(applied, name)
	}
	return applied, nil
}

// migrationNames devuelve los archivos .sql incluidos en el binario, en orden alfabético.
func migrationNames() ([]string, error) {
	entries, err := fs.ReadDir(migrations.Files, ".")
	if err != nil {
		return nil, fmt.Errorf("no se pudieron leer las migraciones: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// applyMigration aplica un archivo dentro de una transacción y lo anota como aplicado.
func applyMigration(ctx context.Context, connection *pgx.Conn, name string, appRole string) error {
	raw, err := fs.ReadFile(migrations.Files, name)
	if err != nil {
		return fmt.Errorf("no se pudo leer la migración %s: %w", name, err)
	}
	// El nombre ya pasó por roleNamePattern; además se escribe entre comillas dobles.
	script := strings.ReplaceAll(string(raw), appRolePlaceholder, pgx.Identifier{appRole}.Sanitize())

	tx, err := connection.Begin(ctx)
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción de la migración %s: %w", name, err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	// Sin argumentos, pgx usa el protocolo simple, que admite varias sentencias en un texto.
	if _, err := tx.Exec(ctx, script); err != nil {
		return fmt.Errorf("la migración %s falló: %w", name, err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO ops.schema_migrations (name) VALUES ($1)", name); err != nil {
		return fmt.Errorf("no se pudo anotar la migración %s: %w", name, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("no se pudo confirmar la migración %s: %w", name, err)
	}
	return nil
}
