package panel

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/eliver-perez/adelpos-cloud/internal/alerts"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/ids"
	"github.com/eliver-perez/adelpos-cloud/internal/panelauth"
)

// Estados de una sesión (D-123).
const (
	// statePassword: puso la contraseña y le falta el código.
	statePassword = "password"
	// stateEnroll: puso la contraseña y le falta activar el segundo factor.
	stateEnroll = "enroll"
	// stateFull: adentro.
	stateFull = "full"
)

// Límite de intentos (D-124).
const (
	// maxFailures es cuántos fallos se permiten en la ventana.
	maxFailures = 5
	// failureWindow es la ventana en la que se cuentan los fallos.
	failureWindow = 15 * time.Minute
	// lockoutDuration es cuánto dura el bloqueo.
	lockoutDuration = 15 * time.Minute
)

// Acciones de la bitácora del panel que usa el límite de intentos.
const (
	actionFailure = "access.failure"
	actionLockout = "access.lockout"
)

// user es el usuario del panel.
type user struct {
	ID                string
	Email             string
	PasswordHash      string
	TOTPSecret        string
	TOTPConfirmedAt   *time.Time
	TOTPLastStep      int64
	PasswordChangedAt time.Time
}

// hasSecondFactor dice si el usuario ya activó el segundo factor.
func (current *user) hasSecondFactor() bool {
	return current.TOTPConfirmedAt != nil && current.TOTPSecret != ""
}

// userColumns son las columnas de un usuario, en el orden de scanUser.
const userColumns = `id::text, email, password_hash, coalesce(totp_secret, ''), totp_confirmed_at, totp_last_step, password_changed_at`

// scanUser lee un usuario. Devuelve nil si no hay renglón.
func scanUser(row pgx.Row) (*user, error) {
	found := &user{}
	err := row.Scan(&found.ID, &found.Email, &found.PasswordHash, &found.TOTPSecret, &found.TOTPConfirmedAt,
		&found.TOTPLastStep, &found.PasswordChangedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el usuario del panel: %w", err)
	}
	return found, nil
}

// findUserByEmail busca el usuario por su correo (ya en minúsculas). Devuelve nil si no
// existe.
func (server *Server) findUserByEmail(ctx context.Context, email string) (*user, error) {
	return scanUser(server.options.Pool.QueryRow(ctx, "SELECT "+userColumns+" FROM panel.users WHERE email = $1", email))
}

// findUser busca el usuario por su identificador. Devuelve nil si no existe.
func (server *Server) findUser(ctx context.Context, userID string) (*user, error) {
	return scanUser(server.options.Pool.QueryRow(ctx, "SELECT "+userColumns+" FROM panel.users WHERE id = $1", userID))
}

// acceptTOTPStep guarda el paso de un código recién aceptado. Solo lo guarda si es mayor que el
// último: si dos peticiones traen el mismo código a la vez, solo una gana (D-122).
func (server *Server) acceptTOTPStep(ctx context.Context, userID string, step int64) (bool, error) {
	tag, err := server.options.Pool.Exec(ctx,
		"UPDATE panel.users SET totp_last_step = $2 WHERE id = $1 AND totp_last_step < $2", userID, step)
	if err != nil {
		return false, fmt.Errorf("no se pudo guardar el código usado: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// session es una sesión del panel.
type session struct {
	ID            string
	UserID        string
	Email         string
	State         string
	CSRFToken     string
	PendingSecret string
	CreatedAt     time.Time
	LastSeenAt    time.Time
}

// checkCSRF compara, en tiempo constante, el token que mandó el frontend con el de la sesión.
func (current *session) checkCSRF(token string) bool {
	return token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(current.CSRFToken)) == 1
}

// expired dice si la sesión ya venció por falta de uso.
func (current *session) expired(now time.Time) bool {
	limit := SessionIdleTimeout
	if current.State != stateFull {
		limit = PartialSessionTimeout
	}
	return !now.Before(current.LastSeenAt.Add(limit))
}

// loadSession busca la sesión de la cookie. Devuelve nil si no hay cookie, si no corresponde
// a ninguna sesión abierta o si ya venció (y entonces la cierra).
func (server *Server) loadSession(ctx context.Context, request *http.Request, now time.Time) (*session, error) {
	cookie, err := request.Cookie(sessionCookie)
	if err != nil || !panelauth.ValidToken(cookie.Value) {
		return nil, nil
	}
	found := &session{}
	const query = `
		SELECT s.id::text, s.user_id::text, u.email, s.state, s.csrf_token, coalesce(s.totp_pending_secret, ''),
		       s.created_at, s.last_seen_at
		FROM panel.sessions s
		JOIN panel.users u ON u.id = s.user_id
		WHERE s.token_sha256 = $1 AND s.ended_at IS NULL`
	err = server.options.Pool.QueryRow(ctx, query, panelauth.TokenHash(cookie.Value)).Scan(&found.ID, &found.UserID,
		&found.Email, &found.State, &found.CSRFToken, &found.PendingSecret, &found.CreatedAt, &found.LastSeenAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo consultar la sesión: %w", err)
	}
	if found.expired(now) {
		if err := server.endSession(ctx, found.ID, "expired", now); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return found, nil
}

// touchSession anota el último uso de la sesión, a lo más una vez por minuto.
func (server *Server) touchSession(ctx context.Context, current *session, now time.Time) error {
	if now.Sub(current.LastSeenAt) < lastSeenStep {
		return nil
	}
	_, err := server.options.Pool.Exec(ctx, "UPDATE panel.sessions SET last_seen_at = $2 WHERE id = $1", current.ID, now)
	if err != nil {
		return fmt.Errorf("no se pudo anotar el uso de la sesión: %w", err)
	}
	current.LastSeenAt = now
	return nil
}

// createSession abre una sesión nueva y devuelve su token, que va en la cookie.
func (server *Server) createSession(ctx context.Context, owner *user, state string, pendingSecret string,
	ip string, userAgent string, now time.Time) (string, *session, error) {
	token, err := panelauth.NewToken()
	if err != nil {
		return "", nil, err
	}
	csrf, err := panelauth.NewToken()
	if err != nil {
		return "", nil, err
	}
	created := &session{
		ID:            ids.New(),
		UserID:        owner.ID,
		Email:         owner.Email,
		State:         state,
		CSRFToken:     csrf,
		PendingSecret: pendingSecret,
		CreatedAt:     now,
		LastSeenAt:    now,
	}
	const statement = `
		INSERT INTO panel.sessions (id, user_id, token_sha256, csrf_token, state, totp_pending_secret, created_at,
		                            last_seen_at, ip, user_agent)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $8, $9)`
	_, err = server.options.Pool.Exec(ctx, statement, created.ID, owner.ID, panelauth.TokenHash(token), csrf, state,
		db.Nullable(pendingSecret), now, ip, userAgent)
	if err != nil {
		return "", nil, fmt.Errorf("no se pudo abrir la sesión: %w", err)
	}
	return token, created, nil
}

// advanceSession pasa la sesión a otro estado con un token nuevo y un token contra CSRF
// nuevo (D-123): así nadie puede fijar de antemano la sesión de otro. Devuelve el token nuevo.
func (server *Server) advanceSession(ctx context.Context, current *session, state string, now time.Time) (string, error) {
	token, err := panelauth.NewToken()
	if err != nil {
		return "", err
	}
	csrf, err := panelauth.NewToken()
	if err != nil {
		return "", err
	}
	const statement = `
		UPDATE panel.sessions
		SET token_sha256 = $2, csrf_token = $3, state = $4, totp_pending_secret = NULL, last_seen_at = $5
		WHERE id = $1 AND ended_at IS NULL`
	tag, err := server.options.Pool.Exec(ctx, statement, current.ID, panelauth.TokenHash(token), csrf, state, now)
	if err != nil {
		return "", fmt.Errorf("no se pudo actualizar la sesión: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return "", errors.New("la sesión se cerró mientras se actualizaba")
	}
	current.State = state
	current.CSRFToken = csrf
	current.PendingSecret = ""
	current.LastSeenAt = now
	return token, nil
}

// endSession cierra una sesión.
func (server *Server) endSession(ctx context.Context, sessionID string, reason string, now time.Time) error {
	_, err := server.options.Pool.Exec(ctx,
		"UPDATE panel.sessions SET ended_at = $2, end_reason = $3 WHERE id = $1 AND ended_at IS NULL", sessionID, now, reason)
	if err != nil {
		return fmt.Errorf("no se pudo cerrar la sesión: %w", err)
	}
	return nil
}

// device es un dispositivo recordado.
type device struct {
	ID         string
	UserAgent  string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt time.Time
	LastIP     string
}

// deviceFromCookie devuelve el dispositivo recordado de la cookie, si es de este usuario, no se
// quitó y no ha vencido. Devuelve nil si no.
func (server *Server) deviceFromCookie(ctx context.Context, request *http.Request, userID string, now time.Time) (*device, error) {
	cookie, err := request.Cookie(deviceCookie)
	if err != nil || !panelauth.ValidToken(cookie.Value) {
		return nil, nil
	}
	found := &device{}
	const query = `
		SELECT id::text, user_agent, created_at, expires_at, last_used_at, last_ip
		FROM panel.devices
		WHERE token_sha256 = $1 AND user_id = $2 AND revoked_at IS NULL AND expires_at > $3`
	err = server.options.Pool.QueryRow(ctx, query, panelauth.TokenHash(cookie.Value), userID, now).Scan(&found.ID,
		&found.UserAgent, &found.CreatedAt, &found.ExpiresAt, &found.LastUsedAt, &found.LastIP)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo consultar el dispositivo recordado: %w", err)
	}
	return found, nil
}

// createDevice recuerda este navegador por 30 días y devuelve el token de su cookie.
func (server *Server) createDevice(ctx context.Context, userID string, userAgent string, ip string, now time.Time) (string, *device, error) {
	token, err := panelauth.NewToken()
	if err != nil {
		return "", nil, err
	}
	created := &device{ID: ids.New(), UserAgent: userAgent, CreatedAt: now, ExpiresAt: now.Add(DeviceLifetime),
		LastUsedAt: now, LastIP: ip}
	const statement = `
		INSERT INTO panel.devices (id, user_id, token_sha256, user_agent, created_at, expires_at, last_used_at, last_ip)
		VALUES ($1, $2, $3, $4, $5, $6, $5, $7)`
	_, err = server.options.Pool.Exec(ctx, statement, created.ID, userID, panelauth.TokenHash(token), userAgent, now,
		created.ExpiresAt, ip)
	if err != nil {
		return "", nil, fmt.Errorf("no se pudo recordar el dispositivo: %w", err)
	}
	return token, created, nil
}

// touchDevice anota el último uso de un dispositivo recordado.
func (server *Server) touchDevice(ctx context.Context, deviceID string, ip string, now time.Time) error {
	_, err := server.options.Pool.Exec(ctx,
		"UPDATE panel.devices SET last_used_at = $2, last_ip = $3 WHERE id = $1", deviceID, now, ip)
	if err != nil {
		return fmt.Errorf("no se pudo anotar el uso del dispositivo: %w", err)
	}
	return nil
}

// listDevices devuelve los dispositivos recordados vigentes, del último usado al primero.
func (server *Server) listDevices(ctx context.Context, userID string, now time.Time) ([]device, error) {
	const query = `
		SELECT id::text, user_agent, created_at, expires_at, last_used_at, last_ip
		FROM panel.devices
		WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > $2
		ORDER BY last_used_at DESC, id`
	rows, err := server.options.Pool.Query(ctx, query, userID, now)
	if err != nil {
		return nil, fmt.Errorf("no se pudieron consultar los dispositivos: %w", err)
	}
	defer rows.Close()
	var list []device
	for rows.Next() {
		var item device
		if err := rows.Scan(&item.ID, &item.UserAgent, &item.CreatedAt, &item.ExpiresAt, &item.LastUsedAt, &item.LastIP); err != nil {
			return nil, fmt.Errorf("no se pudo leer un dispositivo: %w", err)
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

// revokeDevice quita un dispositivo recordado. Devuelve falso si no existía o ya estaba quitado.
func (server *Server) revokeDevice(ctx context.Context, userID string, deviceID string, now time.Time) (bool, error) {
	tag, err := server.options.Pool.Exec(ctx,
		"UPDATE panel.devices SET revoked_at = $3 WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL", deviceID, userID, now)
	if err != nil {
		return false, fmt.Errorf("no se pudo quitar el dispositivo: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// openBackupCodes cuenta los códigos de respaldo que todavía sirven.
func (server *Server) openBackupCodes(ctx context.Context, userID string) (int, error) {
	var count int
	err := server.options.Pool.QueryRow(ctx,
		"SELECT count(*) FROM panel.backup_codes WHERE user_id = $1 AND used_at IS NULL AND revoked_at IS NULL", userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("no se pudieron contar los códigos de respaldo: %w", err)
	}
	return count, nil
}

// useBackupCode busca un código de respaldo que sirva y lo marca como usado. Devuelve falso
// si no sirve ninguno. Si dos peticiones traen el mismo código a la vez, solo una gana.
func (server *Server) useBackupCode(ctx context.Context, userID string, code string, now time.Time) (bool, error) {
	normalized, ok := panelauth.NormalizeBackupCode(code)
	if !ok {
		return false, nil
	}
	rows, err := server.options.Pool.Query(ctx,
		"SELECT id::text, code_hash FROM panel.backup_codes WHERE user_id = $1 AND used_at IS NULL AND revoked_at IS NULL", userID)
	if err != nil {
		return false, fmt.Errorf("no se pudieron consultar los códigos de respaldo: %w", err)
	}
	type stored struct{ id, hash string }
	var list []stored
	for rows.Next() {
		var item stored
		if err := rows.Scan(&item.id, &item.hash); err != nil {
			rows.Close()
			return false, fmt.Errorf("no se pudo leer un código de respaldo: %w", err)
		}
		list = append(list, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("no se pudieron consultar los códigos de respaldo: %w", err)
	}
	for _, item := range list {
		matches, err := server.options.Hasher.Verify(normalized, item.hash)
		if err != nil {
			return false, err
		}
		if !matches {
			continue
		}
		tag, err := server.options.Pool.Exec(ctx,
			"UPDATE panel.backup_codes SET used_at = $2 WHERE id = $1 AND used_at IS NULL AND revoked_at IS NULL", item.id, now)
		if err != nil {
			return false, fmt.Errorf("no se pudo marcar el código de respaldo: %w", err)
		}
		return tag.RowsAffected() == 1, nil
	}
	return false, nil
}

// newBackupCodes genera diez códigos de respaldo y sus hashes. Los hashes se calculan antes de
// abrir la transacción, porque tardan.
func (server *Server) newBackupCodes() ([]string, []string, error) {
	codes, err := panelauth.NewBackupCodes()
	if err != nil {
		return nil, nil, err
	}
	hashes := make([]string, len(codes))
	for index, code := range codes {
		normalized, _ := panelauth.NormalizeBackupCode(code)
		if hashes[index], err = server.options.Hasher.Hash(normalized, panelauth.CodeParams); err != nil {
			return nil, nil, err
		}
	}
	return codes, hashes, nil
}

// replaceBackupCodes deja como vigentes solo los códigos nuevos: los anteriores dejan de servir.
func replaceBackupCodes(ctx context.Context, querier db.Querier, userID string, hashes []string, now time.Time) error {
	if _, err := querier.Exec(ctx,
		"UPDATE panel.backup_codes SET revoked_at = $2 WHERE user_id = $1 AND used_at IS NULL AND revoked_at IS NULL", userID, now); err != nil {
		return fmt.Errorf("no se pudieron retirar los códigos de respaldo anteriores: %w", err)
	}
	for _, hash := range hashes {
		if _, err := querier.Exec(ctx,
			"INSERT INTO panel.backup_codes (id, user_id, code_hash, created_at) VALUES ($1, $2, $3, $4)",
			ids.New(), userID, hash, now); err != nil {
			return fmt.Errorf("no se pudo guardar un código de respaldo: %w", err)
		}
	}
	return nil
}

// AuditEntry es un renglón de la bitácora del panel. La terminal lo usa para decir quién hizo
// un cambio del usuario del panel («admin:<usuario del sistema>»).
type AuditEntry struct {
	// Actor es «panel:<correo>», «anonymous» o «admin:<usuario del sistema>».
	Actor     string
	Email     string
	IP        string
	UserAgent string
	Action    string
	AccountID string
	BranchID  string
	Detail    map[string]any
}

// recordAudit escribe un renglón en panel.audit (D-120).
func recordAudit(ctx context.Context, querier db.Querier, entry AuditEntry, now time.Time) error {
	detail := entry.Detail
	if detail == nil {
		detail = map[string]any{}
	}
	encoded, err := json.Marshal(detail)
	if err != nil {
		return fmt.Errorf("no se pudo armar el detalle de la bitácora: %w", err)
	}
	const statement = `
		INSERT INTO panel.audit (id, created_at, actor, email, ip, user_agent, action, account_id, branch_id, detail)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`
	_, err = querier.Exec(ctx, statement, ids.New(), now, entry.Actor, entry.Email, entry.IP, entry.UserAgent, entry.Action,
		db.Nullable(entry.AccountID), db.Nullable(entry.BranchID), encoded)
	if err != nil {
		return fmt.Errorf("no se pudo escribir en la bitácora del panel: %w", err)
	}
	return nil
}

// raisePanelAlert crea una alerta del panel o, si ya existe con la misma llave, suma una
// ocurrencia (D-121).
func raisePanelAlert(ctx context.Context, querier db.Querier, alertType string, dedupeKey string, detail map[string]any, now time.Time) error {
	encoded, err := json.Marshal(detail)
	if err != nil {
		return fmt.Errorf("no se pudo armar el detalle de la alerta: %w", err)
	}
	const statement = `
		INSERT INTO panel.alerts AS a (id, type, detail, dedupe_key, occurrences, first_seen_at, last_seen_at)
		VALUES ($1, $2, $3, $4, 1, $5, $5)
		ON CONFLICT (dedupe_key) DO UPDATE
			SET occurrences = a.occurrences + 1,
			    last_seen_at = excluded.last_seen_at,
			    detail = excluded.detail`
	if _, err := querier.Exec(ctx, statement, ids.New(), alertType, encoded, dedupeKey, now); err != nil {
		return fmt.Errorf("no se pudo guardar la alerta %s: %w", alertType, err)
	}
	return nil
}

// lockedUntil dice hasta cuándo están bloqueados los intentos de esta IP o de este correo, si
// lo están (D-124).
func (server *Server) lockedUntil(ctx context.Context, ip string, email string, now time.Time) (time.Time, bool, error) {
	var last *time.Time
	const query = `
		SELECT max(created_at)
		FROM panel.audit
		WHERE action = $1 AND created_at > $2
		  AND ((detail->>'scope' = 'ip' AND ip = $3) OR (detail->>'scope' = 'email' AND email = $4 AND $4 <> ''))`
	if err := server.options.Pool.QueryRow(ctx, query, actionLockout, now.Add(-lockoutDuration), ip, email).Scan(&last); err != nil {
		return time.Time{}, false, fmt.Errorf("no se pudo revisar el bloqueo de intentos: %w", err)
	}
	if last == nil {
		return time.Time{}, false, nil
	}
	return last.Add(lockoutDuration), true, nil
}

// recordFailure anota un fallo de acceso (contraseña o código), crea o suma la alerta del día y,
// si es el quinto de la IP o del correo en 15 minutos, bloquea. Devuelve si quedó bloqueado.
func (server *Server) recordFailure(ctx context.Context, call *call, email string, kind string) (bool, error) {
	now := call.now
	locked := false
	err := db.InTransaction(ctx, server.options.Pool, func(tx pgx.Tx) error {
		if err := recordAudit(ctx, tx, AuditEntry{Actor: actorFor(call.session), Email: email, IP: call.ip,
			UserAgent: call.userAgent, Action: actionFailure, Detail: map[string]any{"kind": kind}}, now); err != nil {
			return err
		}
		if err := raisePanelAlert(ctx, tx, alerts.TypePanelAccessFailed,
			alerts.TypePanelAccessFailed+":"+call.ip+":"+alerts.Day(now),
			map[string]any{"ip": call.ip, "email": email, "kind": kind}, now); err != nil {
			return err
		}
		for _, scope := range []struct{ name, value string }{{"ip", call.ip}, {"email", email}} {
			if scope.value == "" {
				continue
			}
			column := "ip"
			if scope.name == "email" {
				column = "email"
			}
			// Los fallos que cuentan son los de la ventana posteriores al último bloqueo.
			query := `
				SELECT count(*)
				FROM panel.audit f
				WHERE f.action = $1 AND f.` + column + ` = $2 AND f.created_at > $3
				  AND f.created_at > coalesce((
				      SELECT max(l.created_at) FROM panel.audit l
				      WHERE l.action = $4 AND l.detail->>'scope' = $5 AND l.` + column + ` = $2), '-infinity')`
			var failures int
			if err := tx.QueryRow(ctx, query, actionFailure, scope.value, now.Add(-failureWindow), actionLockout,
				scope.name).Scan(&failures); err != nil {
				return fmt.Errorf("no se pudieron contar los fallos de acceso: %w", err)
			}
			if failures < maxFailures {
				continue
			}
			locked = true
			if err := recordAudit(ctx, tx, AuditEntry{Actor: actorFor(call.session), Email: email, IP: call.ip,
				UserAgent: call.userAgent, Action: actionLockout,
				Detail: map[string]any{"scope": scope.name, "minutes": int(lockoutDuration / time.Minute)}}, now); err != nil {
				return err
			}
			if err := raisePanelAlert(ctx, tx, alerts.TypePanelAccessLocked,
				alerts.TypePanelAccessLocked+":"+call.ip+":"+alerts.Day(now),
				map[string]any{"ip": call.ip, "email": email, "scope": scope.name}, now); err != nil {
				return err
			}
		}
		return nil
	})
	return locked, err
}

// actorFor es el autor de un renglón de la bitácora: el usuario de la sesión, o «anonymous»
// antes de entrar.
func actorFor(current *session) string {
	if current != nil {
		return "panel:" + current.Email
	}
	return "anonymous"
}
