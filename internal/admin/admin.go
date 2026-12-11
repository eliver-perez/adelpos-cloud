// Package admin son las acciones de administración de ADEL POS Cloud. Las comparten la
// terminal («adelcloud admin …») y el panel de administración, y cada una queda anotada en la
// bitácora ops.audit.
//
// Funcionan con cualquiera de los dos usuarios de la base (D-118): la terminal se conecta como
// el dueño y el panel como el usuario de la aplicación. Por eso todo dato de una cuenta se lee
// y se escribe dentro de la transacción de esa cuenta (db.InAccount), y lo que hay que saber
// antes (de qué cuenta es una sucursal, qué cuentas hay) se pregunta a las funciones
// SECURITY DEFINER de la migración 0003, que solo devuelven identificadores.
package admin

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/audit"
	"github.com/eliver-perez/adelpos-cloud/internal/clock"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/ids"
	"github.com/eliver-perez/adelpos-cloud/internal/linking"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
)

// Admin ejecuta las acciones de administración.
type Admin struct {
	// Pool son las conexiones del usuario dueño de la base.
	Pool *pgxpool.Pool
	// Clock es la hora de la nube.
	Clock clock.Clock
	// Actor es quién ejecuta el comando, como queda en la bitácora: «admin:<usuario>».
	Actor string
	// Trust son las llaves de licencias, para mostrar el estado de «cloud» en los listados.
	Trust state.Trust
	// LinkCodeTTL es cuánto dura una clave de conexión sin usarse.
	LinkCodeTTL time.Duration
	// ReplacementApprovalTTL es cuánto dura la aprobación de un reemplazo de computadora.
	ReplacementApprovalTTL time.Duration
	// AuditDetail son datos que se agregan al detalle de cada renglón de ops.audit. El panel
	// pone aquí la IP de quien hizo la acción.
	AuditDetail map[string]any
	// SkipReadAudit evita anotar las consultas en ops.audit. El panel las anota en su propia
	// bitácora (panel.audit), porque una consulta de todas las cuentas no es de ninguna, y el
	// usuario de la aplicación no puede escribir en ops.audit un renglón sin cuenta.
	SkipReadAudit bool
}

// record escribe un renglón en ops.audit con los datos de AuditDetail.
func (admin *Admin) record(ctx context.Context, querier db.Querier, entry audit.Entry, now time.Time) error {
	if len(admin.AuditDetail) > 0 {
		detail := map[string]any{}
		for key, value := range entry.Detail {
			detail[key] = value
		}
		for key, value := range admin.AuditDetail {
			detail[key] = value
		}
		entry.Detail = detail
	}
	return audit.Record(ctx, querier, entry, now)
}

// inAccount ejecuta work dentro de la transacción de una cuenta.
func (admin *Admin) inAccount(ctx context.Context, accountID string, work func(tx pgx.Tx) error) error {
	return db.InAccount(ctx, admin.Pool, accountID, work)
}

// accountOfBranch devuelve la cuenta de una sucursal, o un error para quien ejecuta el
// comando si no existe.
func (admin *Admin) accountOfBranch(ctx context.Context, branchID string) (string, error) {
	var accountID string
	err := admin.Pool.QueryRow(ctx, "SELECT account_id::text FROM core.find_branch($1)", branchID).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", userError("No existe una sucursal con el identificador %s.", branchID)
	}
	if err != nil {
		return "", fmt.Errorf("no se pudo consultar la sucursal: %w", err)
	}
	return accountID, nil
}

// inBranch valida el identificador de una sucursal y ejecuta work dentro de la transacción
// de su cuenta. Devuelve la sucursal ya normalizada y su cuenta.
func (admin *Admin) inBranch(ctx context.Context, branchID string, work func(tx pgx.Tx, branchID string, accountID string) error) error {
	branchID, err := checkID(branchID, "la sucursal")
	if err != nil {
		return err
	}
	accountID, err := admin.accountOfBranch(ctx, branchID)
	if err != nil {
		return err
	}
	return admin.inAccount(ctx, accountID, func(tx pgx.Tx) error {
		return work(tx, branchID, accountID)
	})
}

// AccountIDs devuelve los identificadores de todas las cuentas, de la más antigua a la más
// nueva (core.account_ids).
func (admin *Admin) AccountIDs(ctx context.Context) ([]string, error) {
	rows, err := admin.Pool.Query(ctx, "SELECT account_id::text FROM core.account_ids()")
	if err != nil {
		return nil, fmt.Errorf("no se pudieron consultar las cuentas: %w", err)
	}
	defer rows.Close()
	var list []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("no se pudo leer una cuenta: %w", err)
		}
		list = append(list, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("no se pudieron consultar las cuentas: %w", err)
	}
	return list, nil
}

// UserError es un error que se le explica a quien ejecuta el comando: un identificador que
// no existe, un dato mal escrito. No es una falla del servicio.
type UserError struct {
	Message string
}

// Error implementa la interfaz error.
func (problem *UserError) Error() string {
	return problem.Message
}

// userError crea un error para quien ejecuta el comando.
func userError(format string, arguments ...any) error {
	return &UserError{Message: fmt.Sprintf(format, arguments...)}
}

// checkID valida un identificador escrito a mano y lo devuelve en minúsculas.
func checkID(value string, what string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if !cloudcontract.IsUUID(value) {
		return "", userError("El identificador de %s no es válido: debe ser un UUID como 6f1c2d3e-4a5b-4c6d-8e7f-90a1b2c3d4e5.", what)
	}
	return value, nil
}

// checkName valida un nombre: no vacío, sin saltos de línea y de tamaño razonable.
func checkName(value string, what string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", userError("Falta %s.", what)
	}
	if utf8.RuneCountInString(value) > 200 || strings.ContainsAny(value, "\r\n\t\x00") {
		return "", userError("%s debe tener como máximo 200 caracteres, en un solo renglón.", what)
	}
	return value, nil
}

// Account es una cuenta recién creada.
type Account struct {
	ID    string
	Name  string
	Email string
}

// CreateAccount crea una cuenta (un cliente).
func (admin *Admin) CreateAccount(ctx context.Context, name string, email string) (*Account, error) {
	name, err := checkName(name, "el nombre de la cuenta")
	if err != nil {
		return nil, err
	}
	email = strings.TrimSpace(email)
	if email == "" || strings.ContainsAny(email, " \r\n\t") || strings.Count(email, "@") != 1 || len(email) > 254 {
		return nil, userError("El correo no es válido: debe ser como dueno@ejemplo.com.")
	}
	account := &Account{ID: ids.New(), Name: name, Email: email}
	now := admin.Clock.Now()
	err = admin.inAccount(ctx, account.ID, func(tx pgx.Tx) error {
		const statement = `
			INSERT INTO core.accounts (id, name, email, status, created_at)
			VALUES ($1, $2, $3, 'active', $4)`
		if _, err := tx.Exec(ctx, statement, account.ID, account.Name, account.Email, now); err != nil {
			return fmt.Errorf("no se pudo crear la cuenta: %w", err)
		}
		return admin.record(ctx, tx, audit.Entry{
			AccountID: account.ID,
			Actor:     admin.Actor,
			Action:    "account.create",
			Detail:    map[string]any{"name": account.Name, "email": account.Email},
		}, now)
	})
	if err != nil {
		return nil, err
	}
	return account, nil
}

// SetAccountStatus suspende o reactiva una cuenta. Con la cuenta suspendida la nube rechaza
// las peticiones de sus instalaciones («account_suspended») sin perder nada: al reactivarla
// todo sigue donde iba. Devuelve falso si la cuenta ya estaba en ese estado.
func (admin *Admin) SetAccountStatus(ctx context.Context, accountID string, suspended bool) (changed bool, name string, err error) {
	accountID, err = checkID(accountID, "la cuenta")
	if err != nil {
		return false, "", err
	}
	status, action := state.StatusActive, "account.reactivate"
	if suspended {
		status, action = state.StatusSuspended, "account.suspend"
	}
	now := admin.Clock.Now()
	err = admin.inAccount(ctx, accountID, func(tx pgx.Tx) error {
		var current string
		err := tx.QueryRow(ctx, "SELECT name, status FROM core.accounts WHERE id = $1 FOR UPDATE", accountID).Scan(&name, &current)
		if errors.Is(err, pgx.ErrNoRows) {
			return userError("No existe una cuenta con el identificador %s.", accountID)
		}
		if err != nil {
			return fmt.Errorf("no se pudo consultar la cuenta: %w", err)
		}
		if current == status {
			return nil
		}
		const statement = `
			UPDATE core.accounts
			SET status = $2,
			    suspended_at = CASE WHEN $2 = 'suspended' THEN $3::timestamptz ELSE NULL END
			WHERE id = $1`
		if _, err := tx.Exec(ctx, statement, accountID, status, now); err != nil {
			return fmt.Errorf("no se pudo cambiar el estado de la cuenta: %w", err)
		}
		changed = true
		return admin.record(ctx, tx, audit.Entry{
			AccountID: accountID,
			Actor:     admin.Actor,
			Action:    action,
			Detail:    map[string]any{"name": name},
		}, now)
	})
	return changed, name, err
}

// Branch es una sucursal recién creada.
type Branch struct {
	ID        string
	AccountID string
	Name      string
	LicenseID string
}

// CreateBranch crea una sucursal en una cuenta, con el license_id de la licencia de AD-EL POS
// que el propietario registró para ella. Solo una instalación con esa licencia podrá
// vincularse a la sucursal.
func (admin *Admin) CreateBranch(ctx context.Context, accountID string, name string, licenseID string) (*Branch, error) {
	accountID, err := checkID(accountID, "la cuenta")
	if err != nil {
		return nil, err
	}
	name, err = checkName(name, "el nombre de la sucursal")
	if err != nil {
		return nil, err
	}
	licenseID, err = checkID(licenseID, "la licencia")
	if err != nil {
		return nil, err
	}
	branch := &Branch{ID: ids.New(), AccountID: accountID, Name: name, LicenseID: licenseID}
	now := admin.Clock.Now()
	if err := admin.checkLicenseFree(ctx, licenseID, ""); err != nil {
		return nil, err
	}
	err = admin.inAccount(ctx, accountID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM core.accounts WHERE id = $1)", accountID).Scan(&exists); err != nil {
			return fmt.Errorf("no se pudo consultar la cuenta: %w", err)
		}
		if !exists {
			return userError("No existe una cuenta con el identificador %s.", accountID)
		}
		const statement = `
			INSERT INTO core.branches (id, account_id, name, license_id, status, created_at, updated_at)
			VALUES ($1, $2, $3, $4, 'active', $5, $5)`
		if _, err := tx.Exec(ctx, statement, branch.ID, accountID, name, licenseID, now); err != nil {
			if db.IsUniqueViolation(err, "branches_license_id_key") {
				// Otra sucursal registró esa licencia mientras tanto.
				return userError("Esa licencia ya está registrada en otra sucursal. Una licencia solo puede estar en una sucursal.")
			}
			return fmt.Errorf("no se pudo crear la sucursal: %w", err)
		}
		if err := rehomeLicense(ctx, tx, licenseID, branch.ID); err != nil {
			return err
		}
		return admin.record(ctx, tx, audit.Entry{
			AccountID: accountID,
			BranchID:  branch.ID,
			Actor:     admin.Actor,
			Action:    "branch.create",
			Detail:    map[string]any{"name": name, "license_id": licenseID},
		}, now)
	})
	if err != nil {
		return nil, err
	}
	return branch, nil
}

// checkLicenseFree comprueba que un license_id no esté registrado en otra sucursal. Una
// licencia pertenece a una sola sucursal en toda la nube. La sucursal que la tenga puede ser
// de otra cuenta: se busca con core.find_branch_by_license y su nombre se lee en su cuenta.
// El índice único de core.branches cuida además el caso de dos registros al mismo tiempo.
func (admin *Admin) checkLicenseFree(ctx context.Context, licenseID string, exceptBranchID string) error {
	var otherID, otherAccountID string
	err := admin.Pool.QueryRow(ctx,
		"SELECT branch_id::text, account_id::text FROM core.find_branch_by_license($1)", licenseID).Scan(&otherID, &otherAccountID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && otherID == exceptBranchID) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("no se pudo consultar la licencia: %w", err)
	}
	var otherName string
	err = admin.inAccount(ctx, otherAccountID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT name FROM core.branches WHERE id = $1", otherID).Scan(&otherName)
	})
	if err != nil {
		return fmt.Errorf("no se pudo consultar la sucursal de la licencia: %w", err)
	}
	return userError("Esa licencia ya está registrada en la sucursal «%s» (%s). Una licencia solo puede estar en una sucursal.", otherName, otherID)
}

// rehomeLicense pasa a una sucursal la licencia guardada de un license_id, si la nube ya
// tenía una (porque ese license_id estuvo antes en otra sucursal, quizá de otra cuenta). Se
// conserva su revisión más alta: así nadie puede presentar después una revisión vieja. Lo
// hace core.rehome_license, que solo la mueve a la sucursal que tiene registrado ese
// license_id.
func rehomeLicense(ctx context.Context, tx pgx.Tx, licenseID string, branchID string) error {
	if _, err := tx.Exec(ctx, "SELECT core.rehome_license($1, $2)", licenseID, branchID); err != nil {
		return fmt.Errorf("no se pudo pasar la licencia guardada a la sucursal: %w", err)
	}
	return nil
}

// SetBranchLicense cambia el license_id registrado en una sucursal. Devuelve el anterior y si
// la sucursal tiene una instalación vinculada (que tendrá que entregar una licencia con el
// license_id nuevo: mientras tanto sus envíos se pausan).
func (admin *Admin) SetBranchLicense(ctx context.Context, branchID string, licenseID string) (previous string, linked bool, err error) {
	branchID, err = checkID(branchID, "la sucursal")
	if err != nil {
		return "", false, err
	}
	licenseID, err = checkID(licenseID, "la licencia")
	if err != nil {
		return "", false, err
	}
	now := admin.Clock.Now()
	accountID, err := admin.accountOfBranch(ctx, branchID)
	if err != nil {
		return "", false, err
	}
	if err := admin.checkLicenseFree(ctx, licenseID, branchID); err != nil {
		return "", false, err
	}
	err = admin.inAccount(ctx, accountID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx,
			"SELECT license_id::text FROM core.branches WHERE id = $1 FOR UPDATE", branchID,
		).Scan(&previous)
		if errors.Is(err, pgx.ErrNoRows) {
			return userError("No existe una sucursal con el identificador %s.", branchID)
		}
		if err != nil {
			return fmt.Errorf("no se pudo consultar la sucursal: %w", err)
		}
		if previous == licenseID {
			return userError("La sucursal ya tiene registrada esa licencia.")
		}
		if _, err := tx.Exec(ctx,
			"UPDATE core.branches SET license_id = $2, updated_at = $3 WHERE id = $1", branchID, licenseID, now); err != nil {
			if db.IsUniqueViolation(err, "branches_license_id_key") {
				return userError("Esa licencia ya está registrada en otra sucursal. Una licencia solo puede estar en una sucursal.")
			}
			return fmt.Errorf("no se pudo cambiar la licencia de la sucursal: %w", err)
		}
		if err := rehomeLicense(ctx, tx, licenseID, branchID); err != nil {
			return err
		}
		err = tx.QueryRow(ctx,
			"SELECT EXISTS (SELECT 1 FROM core.links WHERE branch_id = $1 AND unlinked_at IS NULL)", branchID).Scan(&linked)
		if err != nil {
			return fmt.Errorf("no se pudo consultar la vinculación de la sucursal: %w", err)
		}
		return admin.record(ctx, tx, audit.Entry{
			AccountID: accountID,
			BranchID:  branchID,
			Actor:     admin.Actor,
			Action:    "branch.set_license",
			Detail:    map[string]any{"previous_license_id": previous, "license_id": licenseID},
		}, now)
	})
	return previous, linked, err
}

// LinkCode es una clave de conexión recién generada.
type LinkCode struct {
	// Code es la clave como se le entrega a una persona: «CLD-XXXX-XXXX-XXXX». Solo existe
	// aquí: la nube guarda únicamente su SHA-256 y no puede volver a mostrarla.
	Code      string
	ExpiresAt time.Time
	// BranchName y AccountName son a dónde quedará vinculada la instalación que la use.
	BranchName  string
	AccountName string
	// Timezone es la zona horaria de la sucursal, o vacío si todavía no la ha enviado.
	Timezone string
}

// GenerateLinkCode genera una clave de conexión para una sucursal. Es de un solo uso y vence
// sola. Tiene 60 bits de azar del generador seguro del sistema.
func (admin *Admin) GenerateLinkCode(ctx context.Context, branchID string) (*LinkCode, error) {
	normalized, err := cloudcontract.NewLinkCode(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("el sistema no pudo generar la clave: %w", err)
	}
	return admin.StoreLinkCode(ctx, branchID, normalized)
}

// StoreLinkCode registra una clave de conexión ya generada. La usa GenerateLinkCode, y las
// pruebas con las claves fijas de los archivos de prueba del contrato.
func (admin *Admin) StoreLinkCode(ctx context.Context, branchID string, normalized string) (*LinkCode, error) {
	if checked, ok := cloudcontract.NormalizeLinkCode(normalized); !ok || checked != normalized {
		return nil, errors.New("la clave de conexión no está normalizada")
	}
	var err error
	now := admin.Clock.Now()
	code := &LinkCode{Code: cloudcontract.FormatLinkCode(normalized), ExpiresAt: now.Add(admin.LinkCodeTTL)}
	err = admin.inBranch(ctx, branchID, func(tx pgx.Tx, branchID string, _ string) error {
		var accountID, branchStatus, accountStatus string
		var timezone *string
		const query = `
			SELECT b.account_id::text, b.name, b.status, b.timezone, a.name, a.status
			FROM core.branches b
			JOIN core.accounts a ON a.id = b.account_id
			WHERE b.id = $1`
		err := tx.QueryRow(ctx, query, branchID).Scan(
			&accountID, &code.BranchName, &branchStatus, &timezone, &code.AccountName, &accountStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return userError("No existe una sucursal con el identificador %s.", branchID)
		}
		if err != nil {
			return fmt.Errorf("no se pudo consultar la sucursal: %w", err)
		}
		if branchStatus != state.StatusActive || accountStatus != state.StatusActive {
			return userError("La cuenta o la sucursal están suspendidas: una clave generada ahora no serviría.")
		}
		if timezone != nil {
			code.Timezone = *timezone
		}
		codeID := ids.New()
		const statement = `
			INSERT INTO core.link_codes (id, account_id, branch_id, code_sha256, created_at, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6)`
		_, err = tx.Exec(ctx, statement, codeID, accountID, branchID, cloudcontract.LinkCodeHash(normalized), now, code.ExpiresAt)
		if err != nil {
			return fmt.Errorf("no se pudo guardar la clave de conexión: %w", err)
		}
		// La bitácora guarda el identificador de la clave, nunca la clave.
		return admin.record(ctx, tx, audit.Entry{
			AccountID: accountID,
			BranchID:  branchID,
			Actor:     admin.Actor,
			Action:    "link_code.create",
			Detail:    map[string]any{"link_code_id": codeID, "expires_at": cloudcontract.FormatInstant(code.ExpiresAt)},
		}, now)
	})
	if err != nil {
		return nil, err
	}
	return code, nil
}

// Unlink cierra la vinculación activa de una sucursal. reason es «by_admin» (el personal de
// AD-EL POS, con «adelcloud admin desvincular» o desde el panel) o «by_owner» (el dueño, desde
// el portal de una etapa posterior). Devuelve el server_id de la instalación desvinculada.
//
// Además apaga la conexión automática de la sucursal (D-129): si se desconectó una
// computadora, no debe poder volver a entrar sola. Se vuelve a encender con SetAutoLink.
func (admin *Admin) Unlink(ctx context.Context, branchID string, reason string) (serverID string, err error) {
	if reason != cloudcontract.UnlinkByAdmin && reason != cloudcontract.UnlinkByOwner {
		return "", fmt.Errorf("motivo de desvinculación no admitido: %q", reason)
	}
	now := admin.Clock.Now()
	err = admin.inBranch(ctx, branchID, func(tx pgx.Tx, branchID string, accountID string) error {
		var autoLink bool
		err := tx.QueryRow(ctx, "SELECT auto_link FROM core.branches WHERE id = $1 FOR NO KEY UPDATE", branchID).Scan(&autoLink)
		if errors.Is(err, pgx.ErrNoRows) {
			return userError("No existe una sucursal con el identificador %s.", branchID)
		}
		if err != nil {
			return fmt.Errorf("no se pudo consultar la sucursal: %w", err)
		}
		var linkID string
		err = tx.QueryRow(ctx,
			"SELECT id::text, server_id::text FROM core.links WHERE branch_id = $1 AND unlinked_at IS NULL FOR NO KEY UPDATE",
			branchID).Scan(&linkID, &serverID)
		if errors.Is(err, pgx.ErrNoRows) {
			return userError("La sucursal no tiene ninguna instalación vinculada.")
		}
		if err != nil {
			return fmt.Errorf("no se pudo consultar la vinculación: %w", err)
		}
		if err := linking.Close(ctx, tx, linkID, reason, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE core.branches SET auto_link = false, updated_at = $2 WHERE id = $1", branchID, now); err != nil {
			return fmt.Errorf("no se pudo apagar la conexión automática: %w", err)
		}
		return admin.record(ctx, tx, audit.Entry{
			AccountID: accountID,
			BranchID:  branchID,
			Actor:     admin.Actor,
			Action:    "link.unlink",
			Detail: map[string]any{
				"link_id":            linkID,
				"server_id":          serverID,
				"reason":             reason,
				"auto_link_disabled": autoLink,
			},
		}, now)
	})
	return serverID, err
}

// SetAutoLink enciende o apaga la conexión automática de una sucursal. Devuelve falso si ya
// estaba así.
func (admin *Admin) SetAutoLink(ctx context.Context, branchID string, enabled bool) (changed bool, err error) {
	now := admin.Clock.Now()
	err = admin.inBranch(ctx, branchID, func(tx pgx.Tx, branchID string, accountID string) error {
		var current bool
		err := tx.QueryRow(ctx, "SELECT auto_link FROM core.branches WHERE id = $1 FOR NO KEY UPDATE", branchID).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return userError("No existe una sucursal con el identificador %s.", branchID)
		}
		if err != nil {
			return fmt.Errorf("no se pudo consultar la sucursal: %w", err)
		}
		if current == enabled {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE core.branches SET auto_link = $2, updated_at = $3 WHERE id = $1", branchID, enabled, now); err != nil {
			return fmt.Errorf("no se pudo cambiar la conexión automática: %w", err)
		}
		changed = true
		return admin.record(ctx, tx, audit.Entry{
			AccountID: accountID,
			BranchID:  branchID,
			Actor:     admin.Actor,
			Action:    "branch.set_auto_link",
			Detail:    map[string]any{"auto_link": enabled},
		}, now)
	})
	return changed, err
}

// ReplacementDecision es el resultado de aprobar o rechazar una solicitud de reemplazo.
type ReplacementDecision struct {
	ID       string
	ServerID string
	// ApprovalExpiresAt es hasta cuándo vale la aprobación; nil si se rechazó.
	ApprovalExpiresAt *time.Time
}

// DecideReplacement aprueba o rechaza la solicitud de reemplazo pendiente replacementID de una
// sucursal (D-128). Una aprobación vale para ese par durante ReplacementApprovalTTL: cuando ese
// par vuelve a vincular en automático, se hace el reemplazo. En los dos casos se marca como
// atendida la alerta de la solicitud.
func (admin *Admin) DecideReplacement(ctx context.Context, branchID string, replacementID string, approve bool) (*ReplacementDecision, error) {
	replacementID, err := checkID(replacementID, "la solicitud")
	if err != nil {
		return nil, err
	}
	if approve && admin.ReplacementApprovalTTL <= 0 {
		return nil, errors.New("falta el plazo de las aprobaciones de reemplazo")
	}
	now := admin.Clock.Now()
	decision := &ReplacementDecision{ID: replacementID}
	err = admin.inBranch(ctx, branchID, func(tx pgx.Tx, branchID string, accountID string) error {
		var status string
		err := tx.QueryRow(ctx, `
			SELECT status, server_id::text
			FROM core.link_replacements
			WHERE id = $1 AND branch_id = $2
			FOR UPDATE`, replacementID, branchID).Scan(&status, &decision.ServerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return userError("La sucursal no tiene una solicitud de reemplazo con el identificador %s.", replacementID)
		}
		if err != nil {
			return fmt.Errorf("no se pudo consultar la solicitud de reemplazo: %w", err)
		}
		if status != linking.ReplacementPending {
			return userError("Esa solicitud ya no está pendiente (está «%s»).", status)
		}
		action, newStatus := "link_replacement.reject", linking.ReplacementRejected
		var expires *time.Time
		if approve {
			until := now.Add(admin.ReplacementApprovalTTL)
			expires = &until
			action, newStatus = "link_replacement.approve", linking.ReplacementApproved
		}
		_, err = tx.Exec(ctx, `
			UPDATE core.link_replacements
			SET status = $2, decided_at = $3, decided_by = $4, approval_expires_at = $5
			WHERE id = $1`, replacementID, newStatus, now, admin.Actor, expires)
		if err != nil {
			return fmt.Errorf("no se pudo guardar la decisión: %w", err)
		}
		decision.ApprovalExpiresAt = expires
		if err := linking.AttendAlertsByKey(ctx, tx, accountID, []string{linking.ReplacementAlertKey(replacementID)}, now); err != nil {
			return err
		}
		detail := map[string]any{"replacement_id": replacementID, "server_id": decision.ServerID}
		if expires != nil {
			detail["approval_expires_at"] = cloudcontract.FormatInstant(*expires)
		}
		return admin.record(ctx, tx, audit.Entry{
			AccountID: accountID,
			BranchID:  branchID,
			Actor:     admin.Actor,
			Action:    action,
			Detail:    detail,
		}, now)
	})
	if err != nil {
		return nil, err
	}
	return decision, nil
}

// auditRead anota en la bitácora una consulta de administración (listar, alertas…), salvo
// con SkipReadAudit.
func (admin *Admin) auditRead(ctx context.Context, action string, accountID string, branchID string, detail map[string]any) error {
	if admin.SkipReadAudit {
		return nil
	}
	return admin.record(ctx, admin.Pool, audit.Entry{
		AccountID: accountID,
		BranchID:  branchID,
		Actor:     admin.Actor,
		Action:    action,
		Detail:    detail,
	}, admin.Clock.Now())
}
