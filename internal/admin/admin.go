// Package admin son las acciones de administración de ADEL POS Cloud. En esta etapa
// sustituyen al panel: las ejecuta el personal de AD-EL POS con «adelcloud admin …», y cada
// una queda anotada en la bitácora ops.audit.
//
// Se conectan como el usuario dueño de la base, que ve todas las cuentas.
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
	err = db.InTransaction(ctx, admin.Pool, func(tx pgx.Tx) error {
		const statement = `
			INSERT INTO core.accounts (id, name, email, status, created_at)
			VALUES ($1, $2, $3, 'active', $4)`
		if _, err := tx.Exec(ctx, statement, account.ID, account.Name, account.Email, now); err != nil {
			return fmt.Errorf("no se pudo crear la cuenta: %w", err)
		}
		return audit.Record(ctx, tx, audit.Entry{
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
	err = db.InTransaction(ctx, admin.Pool, func(tx pgx.Tx) error {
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
		return audit.Record(ctx, tx, audit.Entry{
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
	err = db.InTransaction(ctx, admin.Pool, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM core.accounts WHERE id = $1)", accountID).Scan(&exists); err != nil {
			return fmt.Errorf("no se pudo consultar la cuenta: %w", err)
		}
		if !exists {
			return userError("No existe una cuenta con el identificador %s.", accountID)
		}
		if err := admin.checkLicenseFree(ctx, tx, licenseID, ""); err != nil {
			return err
		}
		const statement = `
			INSERT INTO core.branches (id, account_id, name, license_id, status, created_at, updated_at)
			VALUES ($1, $2, $3, $4, 'active', $5, $5)`
		if _, err := tx.Exec(ctx, statement, branch.ID, accountID, name, licenseID, now); err != nil {
			return fmt.Errorf("no se pudo crear la sucursal: %w", err)
		}
		if err := rehomeLicense(ctx, tx, licenseID, accountID, branch.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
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
// licencia pertenece a una sola sucursal en toda la nube.
func (admin *Admin) checkLicenseFree(ctx context.Context, tx pgx.Tx, licenseID string, exceptBranchID string) error {
	var otherID, otherName string
	err := tx.QueryRow(ctx,
		"SELECT id::text, name FROM core.branches WHERE license_id = $1", licenseID).Scan(&otherID, &otherName)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && otherID == exceptBranchID) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("no se pudo consultar la licencia: %w", err)
	}
	return userError("Esa licencia ya está registrada en la sucursal «%s» (%s). Una licencia solo puede estar en una sucursal.", otherName, otherID)
}

// rehomeLicense pasa a una sucursal la licencia guardada de un license_id, si la nube ya
// tenía una (porque ese license_id estuvo antes en otra sucursal). Se conserva su revisión
// más alta: así nadie puede presentar después una revisión vieja.
func rehomeLicense(ctx context.Context, tx pgx.Tx, licenseID string, accountID string, branchID string) error {
	_, err := tx.Exec(ctx,
		"UPDATE core.licenses SET account_id = $2, branch_id = $3 WHERE license_id = $1",
		licenseID, accountID, branchID)
	if err != nil {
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
	err = db.InTransaction(ctx, admin.Pool, func(tx pgx.Tx) error {
		var accountID string
		err := tx.QueryRow(ctx,
			"SELECT account_id::text, license_id::text FROM core.branches WHERE id = $1 FOR UPDATE", branchID,
		).Scan(&accountID, &previous)
		if errors.Is(err, pgx.ErrNoRows) {
			return userError("No existe una sucursal con el identificador %s.", branchID)
		}
		if err != nil {
			return fmt.Errorf("no se pudo consultar la sucursal: %w", err)
		}
		if previous == licenseID {
			return userError("La sucursal ya tiene registrada esa licencia.")
		}
		if err := admin.checkLicenseFree(ctx, tx, licenseID, branchID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			"UPDATE core.branches SET license_id = $2, updated_at = $3 WHERE id = $1", branchID, licenseID, now); err != nil {
			return fmt.Errorf("no se pudo cambiar la licencia de la sucursal: %w", err)
		}
		if err := rehomeLicense(ctx, tx, licenseID, accountID, branchID); err != nil {
			return err
		}
		err = tx.QueryRow(ctx,
			"SELECT EXISTS (SELECT 1 FROM core.links WHERE branch_id = $1 AND unlinked_at IS NULL)", branchID).Scan(&linked)
		if err != nil {
			return fmt.Errorf("no se pudo consultar la vinculación de la sucursal: %w", err)
		}
		return audit.Record(ctx, tx, audit.Entry{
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
	branchID, err := checkID(branchID, "la sucursal")
	if err != nil {
		return nil, err
	}
	if checked, ok := cloudcontract.NormalizeLinkCode(normalized); !ok || checked != normalized {
		return nil, errors.New("la clave de conexión no está normalizada")
	}
	now := admin.Clock.Now()
	code := &LinkCode{Code: cloudcontract.FormatLinkCode(normalized), ExpiresAt: now.Add(admin.LinkCodeTTL)}
	err = db.InTransaction(ctx, admin.Pool, func(tx pgx.Tx) error {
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
		return audit.Record(ctx, tx, audit.Entry{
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
// AD-EL POS, con «adelcloud admin desvincular») o «by_owner» (el dueño, desde el portal de
// una etapa posterior). Devuelve el server_id de la instalación desvinculada.
func (admin *Admin) Unlink(ctx context.Context, branchID string, reason string) (serverID string, err error) {
	branchID, err = checkID(branchID, "la sucursal")
	if err != nil {
		return "", err
	}
	if reason != cloudcontract.UnlinkByAdmin && reason != cloudcontract.UnlinkByOwner {
		return "", fmt.Errorf("motivo de desvinculación no admitido: %q", reason)
	}
	now := admin.Clock.Now()
	err = db.InTransaction(ctx, admin.Pool, func(tx pgx.Tx) error {
		var accountID string
		err := tx.QueryRow(ctx, "SELECT account_id::text FROM core.branches WHERE id = $1 FOR NO KEY UPDATE", branchID).Scan(&accountID)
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
		return audit.Record(ctx, tx, audit.Entry{
			AccountID: accountID,
			BranchID:  branchID,
			Actor:     admin.Actor,
			Action:    "link.unlink",
			Detail:    map[string]any{"link_id": linkID, "server_id": serverID, "reason": reason},
		}, now)
	})
	return serverID, err
}

// auditRead anota en la bitácora una consulta de administración (listar, alertas…).
func (admin *Admin) auditRead(ctx context.Context, action string, accountID string, branchID string, detail map[string]any) error {
	return audit.Record(ctx, admin.Pool, audit.Entry{
		AccountID: accountID,
		BranchID:  branchID,
		Actor:     admin.Actor,
		Action:    action,
		Detail:    detail,
	}, admin.Clock.Now())
}
