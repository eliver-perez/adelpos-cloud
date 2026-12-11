package panel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/ids"
)

// Lo que se hace con el usuario del panel desde la terminal (D-125): crearlo, cambiar su
// contraseña sin la anterior y restablecer su segundo factor. Estas funciones las usan
// «adelcloud admin panel-…» (con el usuario dueño) y, cambiar la contraseña, también el panel.

// ErrUserExists es el error de crear un usuario cuando ya hay uno: el panel tiene uno solo.
var ErrUserExists = errors.New("el panel ya tiene su usuario: solo puede haber uno. Para cambiar su contraseña usa «adelcloud admin panel-contrasena»")

// ErrNoUser es el error de cambiar algo del usuario cuando todavía no existe.
var ErrNoUser = errors.New("el panel todavía no tiene usuario: créalo con «adelcloud admin panel-usuario-crear --correo …»")

// ErrBadEmail es el error de un correo que no tiene la forma usuario@dominio.
var ErrBadEmail = errors.New("el correo no es válido: debe ser como admin@ejemplo.com")

// NormalizeEmail quita los espacios de los extremos, pasa el correo a minúsculas y revisa que
// tenga la forma usuario@dominio. Así se guarda y así se compara al entrar.
func NormalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	local, domain, found := strings.Cut(email, "@")
	if !found || local == "" || domain == "" || strings.Contains(domain, "@") ||
		strings.ContainsAny(email, " \t\r\n") || len(email) > 254 {
		return "", ErrBadEmail
	}
	return email, nil
}

// CreateUser crea el usuario del panel con el hash de su contraseña (ya calculado con
// panelauth). Se niega si ya hay uno. El segundo factor se activa al entrar la primera vez.
func CreateUser(ctx context.Context, querier db.Querier, entry AuditEntry, email string, passwordHash string, now time.Time) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	var existing int
	if err := querier.QueryRow(ctx, "SELECT count(*) FROM panel.users").Scan(&existing); err != nil {
		return fmt.Errorf("no se pudo revisar el usuario del panel: %w", err)
	}
	if existing > 0 {
		return ErrUserExists
	}
	_, err = querier.Exec(ctx, `
		INSERT INTO panel.users (id, email, password_hash, created_at, password_changed_at)
		VALUES ($1, $2, $3, $4, $4)`, ids.New(), email, passwordHash, now)
	if db.IsUniqueViolation(err, "users_single_key") || db.IsUniqueViolation(err, "users_email_key") {
		return ErrUserExists
	}
	if err != nil {
		return fmt.Errorf("no se pudo crear el usuario del panel: %w", err)
	}
	entry.Email = email
	entry.Action = "user.create"
	return recordAudit(ctx, querier, entry, now)
}

// UserEmail devuelve el correo del usuario del panel, o ErrNoUser si no hay.
func UserEmail(ctx context.Context, querier db.Querier) (string, error) {
	var email string
	err := querier.QueryRow(ctx, "SELECT email FROM panel.users ORDER BY created_at LIMIT 1").Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNoUser
	}
	if err != nil {
		return "", fmt.Errorf("no se pudo consultar el usuario del panel: %w", err)
	}
	return email, nil
}

// SetPassword cambia la contraseña del usuario cuyo correo trae entry, cierra todas sus
// sesiones y olvida todos sus dispositivos recordados (prompt, sección 4.3).
func SetPassword(ctx context.Context, querier db.Querier, entry AuditEntry, passwordHash string, now time.Time) error {
	var userID string
	err := querier.QueryRow(ctx, `
		UPDATE panel.users SET password_hash = $2, password_changed_at = $3
		WHERE email = $1
		RETURNING id::text`, entry.Email, passwordHash, now).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoUser
	}
	if err != nil {
		return fmt.Errorf("no se pudo cambiar la contraseña: %w", err)
	}
	sessions, devices, err := closeEverything(ctx, querier, userID, "password_changed", now)
	if err != nil {
		return err
	}
	entry.Action = "password.change"
	entry.Detail = map[string]any{"sessions_closed": sessions, "devices_forgotten": devices}
	return recordAudit(ctx, querier, entry, now)
}

// ResetSecondFactor borra el segundo factor del usuario cuyo correo trae entry, sus códigos de
// respaldo, sus sesiones y sus dispositivos recordados. La próxima vez que entre, el panel le
// pide activarlo otra vez. Es para cuando pierde el teléfono y los códigos.
func ResetSecondFactor(ctx context.Context, querier db.Querier, entry AuditEntry, now time.Time) error {
	var userID string
	err := querier.QueryRow(ctx, `
		UPDATE panel.users SET totp_secret = NULL, totp_confirmed_at = NULL, totp_last_step = 0
		WHERE email = $1
		RETURNING id::text`, entry.Email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoUser
	}
	if err != nil {
		return fmt.Errorf("no se pudo restablecer el segundo factor: %w", err)
	}
	if _, err := querier.Exec(ctx,
		"UPDATE panel.backup_codes SET revoked_at = $2 WHERE user_id = $1 AND used_at IS NULL AND revoked_at IS NULL", userID, now); err != nil {
		return fmt.Errorf("no se pudieron retirar los códigos de respaldo: %w", err)
	}
	sessions, devices, err := closeEverything(ctx, querier, userID, "2fa_reset", now)
	if err != nil {
		return err
	}
	entry.Action = "2fa.reset"
	entry.Detail = map[string]any{"sessions_closed": sessions, "devices_forgotten": devices}
	return recordAudit(ctx, querier, entry, now)
}

// closeEverything cierra todas las sesiones abiertas de un usuario y olvida todos sus
// dispositivos. Devuelve cuántas sesiones y cuántos dispositivos.
func closeEverything(ctx context.Context, querier db.Querier, userID string, reason string, now time.Time) (int64, int64, error) {
	tag, err := querier.Exec(ctx,
		"UPDATE panel.sessions SET ended_at = $2, end_reason = $3 WHERE user_id = $1 AND ended_at IS NULL", userID, now, reason)
	if err != nil {
		return 0, 0, fmt.Errorf("no se pudieron cerrar las sesiones: %w", err)
	}
	devices, err := revokeAllDevices(ctx, querier, userID, now)
	if err != nil {
		return 0, 0, err
	}
	return tag.RowsAffected(), devices, nil
}
