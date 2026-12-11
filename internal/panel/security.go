package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/panelauth"
)

// deviceView es un dispositivo recordado, para la pantalla de seguridad.
type deviceView struct {
	ID string `json:"id"`
	// Browser es una descripción corta del navegador («Chrome en macOS»).
	Browser    string `json:"browser"`
	UserAgent  string `json:"user_agent"`
	CreatedAt  string `json:"created_at"`
	ExpiresAt  string `json:"expires_at"`
	LastUsedAt string `json:"last_used_at"`
	LastIP     string `json:"last_ip"`
	// Current dice si es este navegador.
	Current bool `json:"current"`
}

// securityView es la pantalla de seguridad.
type securityView struct {
	Email             string       `json:"email"`
	PasswordChangedAt string       `json:"password_changed_at"`
	SecondFactorSince *string      `json:"second_factor_since"`
	BackupCodesLeft   int          `json:"backup_codes_left"`
	Devices           []deviceView `json:"devices"`
}

// instant escribe un instante como lo usa el contrato: RFC 3339 en UTC, con microsegundos.
func instant(value time.Time) string {
	return cloudcontract.FormatInstant(value)
}

// optionalInstant escribe un instante opcional; nil queda nil.
func optionalInstant(value *time.Time) *string {
	if value == nil {
		return nil
	}
	text := instant(*value)
	return &text
}

// handleSecurity muestra la pantalla de seguridad: cuándo se cambió la contraseña, los códigos
// de respaldo que quedan y los dispositivos recordados.
func (server *Server) handleSecurity(call *call) {
	owner, err := server.findUser(call.ctx, call.session.UserID)
	if err != nil || owner == nil {
		call.unexpected(fmt.Errorf("no se encontró el usuario de la sesión: %v", err))
		return
	}
	left, err := server.openBackupCodes(call.ctx, owner.ID)
	if err != nil {
		call.unexpected(err)
		return
	}
	devices, err := server.listDevices(call.ctx, owner.ID, call.now)
	if err != nil {
		call.unexpected(err)
		return
	}
	current, err := server.deviceFromCookie(call.ctx, call.request, owner.ID, call.now)
	if err != nil {
		call.unexpected(err)
		return
	}
	result := securityView{
		Email:             owner.Email,
		PasswordChangedAt: instant(owner.PasswordChangedAt),
		SecondFactorSince: optionalInstant(owner.TOTPConfirmedAt),
		BackupCodesLeft:   left,
		Devices:           []deviceView{},
	}
	for _, item := range devices {
		result.Devices = append(result.Devices, deviceView{
			ID:         item.ID,
			Browser:    describeBrowser(item.UserAgent),
			UserAgent:  item.UserAgent,
			CreatedAt:  instant(item.CreatedAt),
			ExpiresAt:  instant(item.ExpiresAt),
			LastUsedAt: instant(item.LastUsedAt),
			LastIP:     item.LastIP,
			Current:    current != nil && current.ID == item.ID,
		})
	}
	call.done("view.security", "", "", nil, result)
}

// handleBackupCodes genera diez códigos de respaldo nuevos, que se muestran una sola vez; los
// anteriores dejan de servir. Pide la contraseña (D-125).
func (server *Server) handleBackupCodes(call *call) {
	var body struct {
		Password string `json:"password"`
	}
	if !call.readJSON(&body) {
		return
	}
	if !server.checkPassword(call, body.Password) {
		return
	}
	codes, hashes, err := server.newBackupCodes()
	if err != nil {
		call.unexpected(err)
		return
	}
	err = db.InTransaction(call.ctx, server.options.Pool, func(tx pgx.Tx) error {
		if err := replaceBackupCodes(call.ctx, tx, call.session.UserID, hashes, call.now); err != nil {
			return err
		}
		return recordAudit(call.ctx, tx, AuditEntry{Actor: actorFor(call.session), Email: call.session.Email, IP: call.ip,
			UserAgent: call.userAgent, Action: "backup_codes.regenerate", Detail: map[string]any{"codes": len(codes)}}, call.now)
	})
	if err != nil {
		call.unexpected(err)
		return
	}
	call.writeJSON(http.StatusOK, map[string]any{"backup_codes": codes})
}

// checkPassword revisa la contraseña del usuario de la sesión para una acción delicada. Un
// error cuenta como intento fallido. Si no es correcta responde y devuelve falso.
func (server *Server) checkPassword(call *call, password string) bool {
	email := call.session.Email
	if call.blocked(email) {
		return false
	}
	owner, err := server.findUser(call.ctx, call.session.UserID)
	if err != nil || owner == nil {
		call.unexpected(fmt.Errorf("no se encontró el usuario de la sesión: %v", err))
		return false
	}
	if password == "" || len(password) > 4*panelauth.PasswordMaxLength {
		call.failedAttempt(email, "password", http.StatusUnauthorized, "invalid_credentials", "La contraseña no es correcta.")
		return false
	}
	matches, err := server.options.Hasher.Verify(password, owner.PasswordHash)
	if err != nil {
		call.unexpected(err)
		return false
	}
	if !matches {
		call.failedAttempt(email, "password", http.StatusUnauthorized, "invalid_credentials", "La contraseña no es correcta.")
		return false
	}
	return true
}

// handleForgetDevice quita un dispositivo recordado: la próxima vez ese navegador pedirá el
// código.
func (server *Server) handleForgetDevice(call *call) {
	deviceID := call.request.PathValue("id")
	if !cloudcontract.IsUUID(deviceID) {
		call.fail(http.StatusNotFound, "not_found", "Ese dispositivo no existe.")
		return
	}
	current, err := server.deviceFromCookie(call.ctx, call.request, call.session.UserID, call.now)
	if err != nil {
		call.unexpected(err)
		return
	}
	removed, err := server.revokeDevice(call.ctx, call.session.UserID, deviceID, call.now)
	if err != nil {
		call.unexpected(err)
		return
	}
	if !removed {
		call.fail(http.StatusNotFound, "not_found", "Ese dispositivo no existe o ya se había quitado.")
		return
	}
	if current != nil && current.ID == deviceID {
		call.setCookie(deviceCookie, "", -1)
	}
	if err := call.audit("device.forget", "", "", map[string]any{"device_id": deviceID}); err != nil {
		call.unexpected(err)
		return
	}
	call.writeJSON(http.StatusOK, map[string]any{"forgotten": true})
}

// handleForgetAllDevices quita todos los dispositivos recordados.
func (server *Server) handleForgetAllDevices(call *call) {
	count, err := revokeAllDevices(call.ctx, server.options.Pool, call.session.UserID, call.now)
	if err != nil {
		call.unexpected(err)
		return
	}
	call.setCookie(deviceCookie, "", -1)
	if err := call.audit("device.forget_all", "", "", map[string]any{"devices": count}); err != nil {
		call.unexpected(err)
		return
	}
	call.writeJSON(http.StatusOK, map[string]any{"forgotten": count})
}

// handlePassword cambia la contraseña. Pide la actual y un código del segundo factor (D-125).
// Al cambiarla se cierran todas las sesiones, también esta, y se olvidan todos los
// dispositivos.
func (server *Server) handlePassword(call *call) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
		Code            string `json:"code"`
	}
	if !call.readJSON(&body) {
		return
	}
	if err := panelauth.CheckPasswordLength(body.NewPassword); err != nil {
		call.fail(http.StatusBadRequest, "invalid_password", "La contraseña nueva debe tener de 12 a 200 caracteres, sin tabuladores ni saltos de línea.")
		return
	}
	if !server.checkPassword(call, body.CurrentPassword) {
		return
	}
	owner, err := server.findUser(call.ctx, call.session.UserID)
	if err != nil || owner == nil {
		call.unexpected(fmt.Errorf("no se encontró el usuario de la sesión: %v", err))
		return
	}
	accepted := false
	if panelauth.LooksLikeBackupCode(body.Code) {
		accepted, err = server.useBackupCode(call.ctx, owner.ID, body.Code, call.now)
	} else if step, valid := panelauth.VerifyTOTP(owner.TOTPSecret, body.Code, call.now, owner.TOTPLastStep); valid {
		accepted, err = server.acceptTOTPStep(call.ctx, owner.ID, step)
	}
	if err != nil {
		call.unexpected(err)
		return
	}
	if !accepted {
		call.failedAttempt(owner.Email, "code", http.StatusUnauthorized, "invalid_code", "El código no es correcto o ya se usó.")
		return
	}
	hash, err := server.options.Hasher.HashPassword(body.NewPassword)
	if err != nil {
		call.unexpected(err)
		return
	}
	err = db.InTransaction(call.ctx, server.options.Pool, func(tx pgx.Tx) error {
		return SetPassword(call.ctx, tx, AuditEntry{Actor: actorFor(call.session), Email: owner.Email, IP: call.ip,
			UserAgent: call.userAgent}, hash, call.now)
	})
	if err != nil {
		call.unexpected(err)
		return
	}
	call.setCookie(sessionCookie, "", -1)
	call.setCookie(deviceCookie, "", -1)
	call.session = nil
	call.writeJSON(http.StatusOK, call.view())
}

// auditView es un renglón de la bitácora del panel.
type auditView struct {
	ID        string          `json:"id"`
	CreatedAt string          `json:"created_at"`
	Actor     string          `json:"actor"`
	Email     string          `json:"email"`
	IP        string          `json:"ip"`
	Browser   string          `json:"browser"`
	Action    string          `json:"action"`
	AccountID string          `json:"account_id,omitempty"`
	BranchID  string          `json:"branch_id,omitempty"`
	Detail    json.RawMessage `json:"detail"`
}

// handleAudit muestra la bitácora del panel, de lo más reciente a lo más antiguo. «before»
// pide los renglones anteriores a un instante (para ver más) y «views=0» oculta las consultas.
func (server *Server) handleAudit(call *call) {
	query := call.request.URL.Query()
	limit := 100
	if text := query.Get("limit"); text != "" {
		if number, err := strconv.Atoi(text); err == nil && number >= 1 && number <= 500 {
			limit = number
		}
	}
	before := call.now.Add(time.Second)
	if text := query.Get("before"); text != "" {
		parsed, ok := cloudcontract.ParseInstant(text)
		if !ok {
			call.fail(http.StatusBadRequest, "invalid_request", "«before» debe ser un instante.")
			return
		}
		before = parsed
	}
	hideViews := query.Get("views") == "0"
	rows, err := server.options.Pool.Query(call.ctx, `
		SELECT id::text, created_at, actor, email, ip, user_agent, action, coalesce(account_id::text, ''),
		       coalesce(branch_id::text, ''), detail
		FROM panel.audit
		WHERE created_at < $1 AND (NOT $2 OR action NOT LIKE 'view.%')
		ORDER BY created_at DESC, id DESC
		LIMIT $3`, before, hideViews, limit)
	if err != nil {
		call.unexpected(err)
		return
	}
	defer rows.Close()
	list := []auditView{}
	for rows.Next() {
		var item auditView
		var created time.Time
		var userAgent string
		var detail []byte
		if err := rows.Scan(&item.ID, &created, &item.Actor, &item.Email, &item.IP, &userAgent, &item.Action,
			&item.AccountID, &item.BranchID, &detail); err != nil {
			call.unexpected(err)
			return
		}
		item.CreatedAt = instant(created)
		// Lo hecho desde la terminal no trae navegador: no se describe.
		if userAgent != "" {
			item.Browser = describeBrowser(userAgent)
		}
		item.Detail = detail
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		call.unexpected(err)
		return
	}
	call.done("view.audit", "", "", map[string]any{"shown": len(list), "views_hidden": hideViews},
		map[string]any{"entries": list})
}

// describeBrowser resume un User-Agent en algo que una persona reconoce: «Safari en iPhone»,
// «Chrome en Windows». No pretende ser exacto: es para reconocer un dispositivo en la lista.
// Lo que no se presenta como navegador (no empieza con «Mozilla/») es «Otro programa».
func describeBrowser(userAgent string) string {
	if userAgent == "" {
		return "Navegador desconocido"
	}
	if !strings.HasPrefix(userAgent, "Mozilla/") {
		return "Otro programa"
	}
	browser := "Navegador"
	switch {
	case strings.Contains(userAgent, "Edg/"):
		browser = "Edge"
	case strings.Contains(userAgent, "OPR/"):
		browser = "Opera"
	case strings.Contains(userAgent, "Firefox/") || strings.Contains(userAgent, "FxiOS/"):
		browser = "Firefox"
	case strings.Contains(userAgent, "Chrome/") || strings.Contains(userAgent, "CriOS/"):
		browser = "Chrome"
	case strings.Contains(userAgent, "Safari/"):
		browser = "Safari"
	}
	system := ""
	switch {
	case strings.Contains(userAgent, "iPhone"):
		system = "iPhone"
	case strings.Contains(userAgent, "iPad"):
		system = "iPad"
	case strings.Contains(userAgent, "Android"):
		system = "Android"
	case strings.Contains(userAgent, "Windows"):
		system = "Windows"
	case strings.Contains(userAgent, "Mac OS X") || strings.Contains(userAgent, "Macintosh"):
		system = "macOS"
	case strings.Contains(userAgent, "Linux"):
		system = "Linux"
	}
	if system == "" {
		return browser
	}
	return browser + " en " + system
}

// revokeAllDevices olvida todos los dispositivos recordados de un usuario. Devuelve cuántos.
func revokeAllDevices(ctx context.Context, querier db.Querier, userID string, now time.Time) (int64, error) {
	tag, err := querier.Exec(ctx,
		"UPDATE panel.devices SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL", userID, now)
	if err != nil {
		return 0, fmt.Errorf("no se pudieron olvidar los dispositivos: %w", err)
	}
	return tag.RowsAffected(), nil
}
