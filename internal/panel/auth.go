package panel

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/panelauth"
)

// Pasos del acceso, como los ve el frontend.
const (
	// stepLogin: no hay sesión; pide correo y contraseña.
	stepLogin = "login"
	// stepCode: falta el código del segundo factor.
	stepCode = "code"
	// stepEnroll: falta activar el segundo factor (la primera vez).
	stepEnroll = "enroll"
	// stepReady: adentro.
	stepReady = "ready"
)

// sessionView es lo que el frontend sabe de la sesión y del panel.
type sessionView struct {
	// Step es el paso del acceso: login, code, enroll o ready.
	Step string `json:"step"`
	// Email es el correo del usuario, si ya puso la contraseña.
	Email string `json:"email,omitempty"`
	// CSRFToken es el token que el frontend manda en X-CSRF-Token en todo lo que cambia algo.
	CSRFToken string `json:"csrf_token,omitempty"`
	// Timezone es la zona horaria del panel.
	Timezone string `json:"timezone"`
	// Environment es el entorno de la nube.
	Environment string `json:"environment"`
	// PublicHost es el host de la API pública.
	PublicHost string `json:"public_host"`
	// Version es la versión del programa y ContractVersion la del contrato con AD-EL POS.
	Version         string `json:"version"`
	ContractVersion string `json:"contract_version"`
	// StaleHours es a partir de cuántas horas sin comunicación una sucursal está «Sin contacto».
	StaleHours int `json:"stale_hours"`
	// BackupCodesLeft son los códigos de respaldo que le quedan (solo adentro).
	BackupCodesLeft *int `json:"backup_codes_left,omitempty"`
}

// view arma lo que el frontend sabe de la sesión actual.
func (call *call) view() sessionView {
	options := call.server.options
	result := sessionView{
		Step:            stepLogin,
		Timezone:        options.Timezone.String(),
		Environment:     options.Environment,
		PublicHost:      options.PublicHost,
		Version:         options.Version,
		ContractVersion: cloudcontract.ContractVersion,
		StaleHours:      int(options.StaleAfter / time.Hour),
	}
	if call.session == nil {
		return result
	}
	result.Email = call.session.Email
	result.CSRFToken = call.session.CSRFToken
	switch call.session.State {
	case statePassword:
		result.Step = stepCode
	case stateEnroll:
		result.Step = stepEnroll
	case stateFull:
		result.Step = stepReady
	}
	return result
}

// audit escribe en la bitácora del panel una acción de quien llama.
func (call *call) audit(action string, accountID string, branchID string, detail map[string]any) error {
	email := ""
	if call.session != nil {
		email = call.session.Email
	}
	return recordAudit(call.ctx, call.server.options.Pool, AuditEntry{
		Actor:     actorFor(call.session),
		Email:     email,
		IP:        call.ip,
		UserAgent: call.userAgent,
		Action:    action,
		AccountID: accountID,
		BranchID:  branchID,
		Detail:    detail,
	}, call.now)
}

// setCookie escribe una cookie del panel: HttpOnly, Secure, SameSite=Strict, Path=/ y sin
// dominio (D-123). maxAge en cero la deja de sesión del navegador; negativo la borra.
func (call *call) setCookie(name string, value string, maxAge time.Duration) {
	cookie := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}
	switch {
	case maxAge < 0:
		cookie.MaxAge = -1
		cookie.Value = ""
	case maxAge > 0:
		cookie.MaxAge = int(maxAge / time.Second)
	}
	http.SetCookie(call.writer, cookie)
}

// blocked responde 429 si esta IP o este correo están bloqueados por intentos fallidos
// (D-124), sin revisar nada más. Devuelve verdadero si respondió.
func (call *call) blocked(email string) bool {
	until, locked, err := call.server.lockedUntil(call.ctx, call.ip, email, call.now)
	if err != nil {
		call.unexpected(err)
		return true
	}
	if !locked {
		return false
	}
	call.tooManyAttempts(until)
	return true
}

// tooManyAttempts responde 429 con los segundos que faltan para poder intentar otra vez.
func (call *call) tooManyAttempts(until time.Time) {
	wait := int(until.Sub(call.now).Round(time.Second) / time.Second)
	if wait < 1 {
		wait = 1
	}
	call.writer.Header().Set("Retry-After", strconv.Itoa(wait))
	call.code = "rate_limited"
	call.writeJSON(http.StatusTooManyRequests, errorBody{Error: errorDetail{
		Code:       "rate_limited",
		Message:    "Se hicieron demasiados intentos fallidos. Espera 15 minutos e intenta de nuevo.",
		RetryAfter: wait,
	}})
}

// failedAttempt anota un fallo de acceso y responde: 429 si con él quedó bloqueado, o el
// error que corresponde si no.
func (call *call) failedAttempt(email string, kind string, status int, code string, message string) {
	locked, err := call.server.recordFailure(call.ctx, call, email, kind)
	if err != nil {
		call.unexpected(err)
		return
	}
	if locked {
		call.tooManyAttempts(call.now.Add(lockoutDuration))
		return
	}
	call.fail(status, code, message)
}

// handleSession dice en qué paso del acceso está quien llama y le da su token contra CSRF.
func (server *Server) handleSession(call *call) {
	result := call.view()
	if call.session != nil && call.session.State == stateFull {
		left, err := server.openBackupCodes(call.ctx, call.session.UserID)
		if err != nil {
			call.unexpected(err)
			return
		}
		result.BackupCodesLeft = &left
	}
	call.writeJSON(http.StatusOK, result)
}

// handleLogin revisa el correo y la contraseña. Si el navegador es un dispositivo recordado,
// entra directo; si no, pide el código o, la primera vez, activar el segundo factor.
func (server *Server) handleLogin(call *call) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !call.readJSON(&body) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if email == "" || body.Password == "" || len(email) > 320 || len(body.Password) > 4*panelauth.PasswordMaxLength {
		call.fail(http.StatusBadRequest, "invalid_request", "Escribe tu correo y tu contraseña.")
		return
	}
	if call.blocked(email) {
		return
	}

	owner, err := server.findUserByEmail(call.ctx, email)
	if err != nil {
		call.unexpected(err)
		return
	}
	// Sin usuario se compara contra un hash de nadie: así tarda lo mismo y no revela si el
	// correo existe.
	hash := server.dummyHash
	if owner != nil {
		hash = owner.PasswordHash
	}
	matches, err := server.options.Hasher.Verify(body.Password, hash)
	if err != nil {
		call.unexpected(err)
		return
	}
	if owner == nil || !matches {
		call.failedAttempt(email, "password", http.StatusUnauthorized, "invalid_credentials",
			"El correo o la contraseña no son correctos.")
		return
	}

	// La contraseña es correcta. Una sesión anterior de este navegador se cierra.
	if call.session != nil {
		if err := server.endSession(call.ctx, call.session.ID, "replaced", call.now); err != nil {
			call.unexpected(err)
			return
		}
		call.session = nil
	}
	state := statePassword
	pendingSecret := ""
	detail := map[string]any{}
	if owner.hasSecondFactor() {
		remembered, err := server.deviceFromCookie(call.ctx, call.request, owner.ID, call.now)
		if err != nil {
			call.unexpected(err)
			return
		}
		if remembered != nil {
			state = stateFull
			detail["second_factor"] = "device"
			detail["device_id"] = remembered.ID
			if err := server.touchDevice(call.ctx, remembered.ID, call.ip, call.now); err != nil {
				call.unexpected(err)
				return
			}
		}
	} else {
		state = stateEnroll
		if pendingSecret, err = panelauth.NewTOTPSecret(); err != nil {
			call.unexpected(err)
			return
		}
	}
	token, created, err := server.createSession(call.ctx, owner, state, pendingSecret, call.ip, call.userAgent, call.now)
	if err != nil {
		call.unexpected(err)
		return
	}
	call.session = created
	call.setCookie(sessionCookie, token, 0)
	action := "login.password"
	if state == stateFull {
		action = "login.success"
	}
	detail["state"] = state
	if err := call.audit(action, "", "", detail); err != nil {
		call.unexpected(err)
		return
	}
	server.handleSession(call)
}

// handleCode revisa el código del segundo factor (de la aplicación o de respaldo) de una
// sesión a la que solo le falta eso. Con «remember», recuerda el navegador 30 días.
func (server *Server) handleCode(call *call) {
	var body struct {
		Code     string `json:"code"`
		Remember bool   `json:"remember"`
	}
	if !call.readJSON(&body) {
		return
	}
	if call.session.State != statePassword {
		call.fail(http.StatusConflict, "wrong_step", "Este paso no corresponde. Recarga la página.")
		return
	}
	email := call.session.Email
	if call.blocked(email) {
		return
	}
	owner, err := server.findUser(call.ctx, call.session.UserID)
	if err != nil || owner == nil || !owner.hasSecondFactor() {
		if err == nil {
			// El segundo factor se restableció desde la terminal mientras tanto.
			call.fail(http.StatusConflict, "wrong_step", "Tu acceso cambió. Entra otra vez.")
			return
		}
		call.unexpected(err)
		return
	}

	method := ""
	accepted := false
	if panelauth.LooksLikeBackupCode(body.Code) {
		method = "backup_code"
		if accepted, err = server.useBackupCode(call.ctx, owner.ID, body.Code, call.now); err != nil {
			call.unexpected(err)
			return
		}
	} else if step, valid := panelauth.VerifyTOTP(owner.TOTPSecret, body.Code, call.now, owner.TOTPLastStep); valid {
		method = "totp"
		if accepted, err = server.acceptTOTPStep(call.ctx, owner.ID, step); err != nil {
			call.unexpected(err)
			return
		}
	}
	if !accepted {
		call.failedAttempt(email, "code", http.StatusUnauthorized, "invalid_code", "El código no es correcto o ya se usó.")
		return
	}
	server.enter(call, method, body.Remember)
}

// enter completa la entrada: la sesión pasa a «full» con un token nuevo y, si se pidió,
// recuerda el navegador. Responde la sesión.
func (server *Server) enter(call *call, method string, remember bool) {
	token, err := server.advanceSession(call.ctx, call.session, stateFull, call.now)
	if err != nil {
		call.unexpected(err)
		return
	}
	call.setCookie(sessionCookie, token, 0)
	detail := map[string]any{"second_factor": method, "remember": remember}
	if remember {
		deviceToken, remembered, err := server.createDevice(call.ctx, call.session.UserID, call.userAgent, call.ip, call.now)
		if err != nil {
			call.unexpected(err)
			return
		}
		call.setCookie(deviceCookie, deviceToken, DeviceLifetime)
		detail["device_id"] = remembered.ID
	}
	if err := call.audit("login.success", "", "", detail); err != nil {
		call.unexpected(err)
		return
	}
	server.handleSession(call)
}

// setupView es lo que necesita el frontend para mostrar el código QR del segundo factor.
type setupView struct {
	// Secret es el secreto en base32, para escribirlo a mano si no se puede leer el QR.
	Secret string `json:"secret"`
	// URI es la dirección otpauth:// que va en el código QR.
	URI string `json:"otpauth_uri"`
	// Issuer y Account son como aparece en la aplicación de autenticación.
	Issuer  string `json:"issuer"`
	Account string `json:"account"`
}

// handleSetupStart da el secreto del segundo factor que se está activando. Solo en una sesión
// a la que le falta activarlo.
func (server *Server) handleSetupStart(call *call) {
	if call.session.State != stateEnroll || call.session.PendingSecret == "" {
		call.fail(http.StatusConflict, "wrong_step", "Este paso no corresponde. Recarga la página.")
		return
	}
	secret := call.session.PendingSecret
	call.writeJSON(http.StatusOK, setupView{
		Secret:  secret,
		URI:     panelauth.TOTPURI(secret, call.session.Email),
		Issuer:  panelauth.TOTPIssuer,
		Account: call.session.Email,
	})
}

// handleSetupConfirm activa el segundo factor con el primer código de la aplicación, genera los
// diez códigos de respaldo (se muestran una sola vez) y deja entrar.
func (server *Server) handleSetupConfirm(call *call) {
	var body struct {
		Code     string `json:"code"`
		Remember bool   `json:"remember"`
	}
	if !call.readJSON(&body) {
		return
	}
	if call.session.State != stateEnroll || call.session.PendingSecret == "" {
		call.fail(http.StatusConflict, "wrong_step", "Este paso no corresponde. Recarga la página.")
		return
	}
	email := call.session.Email
	if call.blocked(email) {
		return
	}
	step, valid := panelauth.VerifyTOTP(call.session.PendingSecret, body.Code, call.now, 0)
	if !valid {
		call.failedAttempt(email, "enroll", http.StatusUnauthorized, "invalid_code",
			"El código no es correcto. Revisa que la hora de tu teléfono esté bien.")
		return
	}
	codes, hashes, err := server.newBackupCodes()
	if err != nil {
		call.unexpected(err)
		return
	}
	tx, err := server.options.Pool.Begin(call.ctx)
	if err != nil {
		call.unexpected(err)
		return
	}
	defer func() { _ = tx.Rollback(call.ctx) }()
	tag, err := tx.Exec(call.ctx, `
		UPDATE panel.users
		SET totp_secret = $2, totp_confirmed_at = $3, totp_last_step = $4
		WHERE id = $1 AND totp_secret IS NULL`, call.session.UserID, call.session.PendingSecret, call.now, step)
	if err != nil {
		call.unexpected(err)
		return
	}
	if tag.RowsAffected() != 1 {
		call.fail(http.StatusConflict, "wrong_step", "El segundo factor ya estaba activado. Entra otra vez.")
		return
	}
	if err := replaceBackupCodes(call.ctx, tx, call.session.UserID, hashes, call.now); err != nil {
		call.unexpected(err)
		return
	}
	if err := recordAudit(call.ctx, tx, AuditEntry{Actor: actorFor(call.session), Email: email, IP: call.ip,
		UserAgent: call.userAgent, Action: "2fa.enable"}, call.now); err != nil {
		call.unexpected(err)
		return
	}
	if err := tx.Commit(call.ctx); err != nil {
		call.unexpected(err)
		return
	}

	// Entra, y la respuesta lleva además los códigos de respaldo.
	token, err := server.advanceSession(call.ctx, call.session, stateFull, call.now)
	if err != nil {
		call.unexpected(err)
		return
	}
	call.setCookie(sessionCookie, token, 0)
	detail := map[string]any{"second_factor": "totp", "remember": body.Remember, "enrolled": true}
	if body.Remember {
		deviceToken, remembered, err := server.createDevice(call.ctx, call.session.UserID, call.userAgent, call.ip, call.now)
		if err != nil {
			call.unexpected(err)
			return
		}
		call.setCookie(deviceCookie, deviceToken, DeviceLifetime)
		detail["device_id"] = remembered.ID
	}
	if err := call.audit("login.success", "", "", detail); err != nil {
		call.unexpected(err)
		return
	}
	result := call.view()
	left := len(codes)
	result.BackupCodesLeft = &left
	call.writeJSON(http.StatusOK, struct {
		Session     sessionView `json:"session"`
		BackupCodes []string    `json:"backup_codes"`
	}{Session: result, BackupCodes: codes})
}

// handleLogout cierra la sesión. El dispositivo recordado, si hay, sigue recordado: para
// olvidarlo está la pantalla de seguridad.
func (server *Server) handleLogout(call *call) {
	if err := server.endSession(call.ctx, call.session.ID, "logout", call.now); err != nil {
		call.unexpected(err)
		return
	}
	if err := call.audit("logout", "", "", nil); err != nil {
		call.unexpected(err)
		return
	}
	call.setCookie(sessionCookie, "", -1)
	call.session = nil
	call.writeJSON(http.StatusOK, call.view())
}
