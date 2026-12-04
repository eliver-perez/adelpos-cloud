// Package db abre las conexiones a PostgreSQL, aplica las migraciones y da la transacción
// «de una cuenta», que es la única forma en que la API toca los datos de un cliente.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Open abre un grupo de conexiones y comprueba que la base responde.
//
// Todas las conexiones trabajan en UTC y se identifican como «adelcloud» en pg_stat_activity.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		// El error de pgx puede repetir la cadena de conexión, que trae la contraseña.
		return nil, errors.New("la cadena de conexión a PostgreSQL no es válida")
	}
	poolConfig.ConnConfig.RuntimeParams["timezone"] = "UTC"
	poolConfig.ConnConfig.RuntimeParams["application_name"] = "adelcloud"
	// Una petición nunca debe quedarse esperando un candado para siempre.
	poolConfig.ConnConfig.RuntimeParams["lock_timeout"] = "30s"
	poolConfig.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "120s"
	poolConfig.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("no se pudo preparar la conexión a PostgreSQL: %w", err)
	}
	pingContext, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingContext); err != nil {
		pool.Close()
		return nil, fmt.Errorf("PostgreSQL no responde: %w", err)
	}
	return pool, nil
}

// InAccount ejecuta work dentro de una transacción que solo ve los datos de una cuenta.
//
// Fija app.account_id con alcance de transacción (equivale a SET LOCAL): las políticas de
// seguridad por renglón comparan cada renglón con ese valor. Al terminar la transacción el
// valor desaparece, así que la conexión vuelve limpia al grupo.
//
// Si work devuelve un error, la transacción se revierte completa.
func InAccount(ctx context.Context, pool *pgxpool.Pool, accountID string, work func(tx pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}
	// Rollback después de Commit no hace nada: así toda salida anticipada revierte.
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if _, err := tx.Exec(ctx, "SELECT set_config('app.account_id', $1, true)", accountID); err != nil {
		return fmt.Errorf("no se pudo fijar la cuenta de la transacción: %w", err)
	}
	if err := work(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("no se pudo confirmar la transacción: %w", err)
	}
	return nil
}

// InTransaction ejecuta work dentro de una transacción sin cuenta fijada. La usan los
// comandos de administración, que se conectan como el usuario dueño y ven todas las cuentas.
func InTransaction(ctx context.Context, pool *pgxpool.Pool, work func(tx pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("no se pudo abrir la transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if err := work(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("no se pudo confirmar la transacción: %w", err)
	}
	return nil
}

// IsUniqueViolation dice si un error es la violación de una restricción de unicidad
// (SQLSTATE 23505). name es el nombre de la restricción o del índice; vacío acepta cualquiera.
func IsUniqueViolation(err error, name string) bool {
	var databaseError *pgconn.PgError
	if !errors.As(err, &databaseError) || databaseError.Code != "23505" {
		return false
	}
	return name == "" || databaseError.ConstraintName == name
}

// Querier es lo que tienen en común un grupo de conexiones, una conexión y una transacción:
// ejecutar sentencias. Las funciones que solo leen o escriben reciben un Querier y así sirven
// dentro y fuera de una transacción.
type Querier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, arguments ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, arguments ...any) pgx.Row
}

// Nullable convierte un texto vacío en NULL. Las columnas opcionales (por ejemplo, la
// sucursal de una alerta) se manejan en Go como texto vacío.
func Nullable(text string) any {
	if text == "" {
		return nil
	}
	return text
}
