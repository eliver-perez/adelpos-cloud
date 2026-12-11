package linking

// La conexión automática (contrato 1.1.0, sección 5 bis): una instalación cuya licencia trae
// «cloud», y cuya sucursal ya está creada en la nube con ese license_id, se vincula sin clave
// de conexión. Dos rutas comparten casi todo:
//
//   - POST /api/v1/links/auto/check: consulta qué pasaría, sin escribir nada más que consumir
//     el desafío;
//   - POST /api/v1/links/auto: vincula, después de que una persona aceptó el aviso de
//     privacidad en el punto de venta.
//
// La conexión automática nunca reemplaza sola a otra computadora: si la sucursal ya tiene
// otra instalación vinculada, guarda una solicitud que el propietario aprueba o rechaza en el
// panel (D-128).

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/alerts"
	"github.com/eliver-perez/adelpos-cloud/internal/apierr"
	"github.com/eliver-perez/adelpos-cloud/internal/audit"
	"github.com/eliver-perez/adelpos-cloud/internal/challenges"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/ids"
	"github.com/eliver-perez/adelpos-cloud/internal/licensing"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
	"github.com/eliver-perez/adelpos-cloud/internal/wire"
)

// Estados de una solicitud de reemplazo (core.link_replacements.status).
const (
	// ReplacementPending: espera la decisión del propietario.
	ReplacementPending = "pending"
	// ReplacementApproved: aprobada para ese par hasta approval_expires_at.
	ReplacementApproved = "approved"
	// ReplacementRejected: el propietario la rechazó.
	ReplacementRejected = "rejected"
	// ReplacementUsed: el par ya quedó vinculado a la sucursal.
	ReplacementUsed = "used"
	// ReplacementExpired: venció la aprobación sin que el par la usara.
	ReplacementExpired = "expired"
)

// AutoRequest es una petición de conexión automática con el formato de sus campos ya
// validado. Son los campos de Request sin la clave de conexión.
type AutoRequest struct {
	ServerID   string
	PublicKey  string
	LicenseJWS string
	AppVersion string
	// POSTimeText es la hora del punto de venta tal como viajó: así entra en el mensaje firmado.
	POSTimeText string
	POSTime     time.Time
	ChallengeID string
	// Proof es la firma Ed25519 del mensaje de la ruta, en base64url.
	Proof string
}

// AutoCheckResult es lo que respondería la vinculación automática, para la consulta.
type AutoCheckResult struct {
	// Result es cloudcontract.AutoLinkReady, AutoLinkAlreadyLinked o AutoLinkRejected.
	Result string
	// Target es la sucursal, con «ready» y «already_linked».
	Target *wire.AutoLinkTarget
	// Rejection es el error que respondería la vinculación, con «rejected».
	Rejection *apierr.Error
	// Cloud es el estado de «cloud» con la licencia presentada, o nil si no es válida.
	Cloud *wire.Cloud
}

// autoMode dice si se consulta o se vincula.
type autoMode int

const (
	// modeCheck: la consulta. No escribe nada.
	modeCheck autoMode = iota
	// modeLink: la vinculación. Escribe la vinculación o, si toca, la solicitud de reemplazo.
	modeLink
)

// errReadOnly hace que la transacción de la consulta se revierta siempre: la consulta no deja
// nada escrito.
var errReadOnly = errors.New("consulta de conexión automática: solo lectura")

// autoOutcome es el resultado de las comprobaciones 4 a 9 dentro de la cuenta.
type autoOutcome struct {
	// response es la respuesta de la vinculación (solo en modeLink, si todo cuadró).
	response *wire.LinkResponse
	// target es la sucursal (solo en modeCheck, si todo cuadró).
	target *wire.AutoLinkTarget
	// alreadyLinked dice si este mismo par ya estaba vinculado a la sucursal.
	alreadyLinked bool
	// keep dice si la transacción se confirma aunque haya un rechazo: pasa cuando se guardó
	// una solicitud de reemplazo.
	keep bool
}

// AutoCheck atiende la consulta de conexión automática. Las comprobaciones 2 y 3 (desafío y
// firma) fallan como cualquier petición: el segundo valor es ese rechazo. A partir de la 4 el
// resultado dice lo que pasaría, sin escribir nada.
func (service *Service) AutoCheck(ctx context.Context, request AutoRequest, now time.Time) (*AutoCheckResult, *apierr.Error, error) {
	if rejection, err := service.verifyAutoProof(ctx, request, cloudcontract.AutoLinkCheckMessage, now); err != nil || rejection != nil {
		return nil, rejection, err
	}
	outcome, cloud, rejection, err := service.evaluateAuto(ctx, request, modeCheck, now)
	if err != nil {
		return nil, nil, err
	}
	result := &AutoCheckResult{Cloud: cloud}
	switch {
	case rejection != nil:
		result.Result = cloudcontract.AutoLinkRejected
		result.Rejection = rejection
	case outcome.alreadyLinked:
		result.Result = cloudcontract.AutoLinkAlreadyLinked
		result.Target = outcome.target
	default:
		result.Result = cloudcontract.AutoLinkReady
		result.Target = outcome.target
	}
	return result, nil, nil
}

// AutoLink atiende la vinculación automática. Aplica las comprobaciones 2 a 9 del contrato,
// en orden; la primera que falla decide el rechazo. Si todo cuadra hace lo mismo que la
// vinculación con clave (sección 5.5) y responde igual.
func (service *Service) AutoLink(ctx context.Context, request AutoRequest, now time.Time) (*wire.LinkResponse, *apierr.Error, error) {
	if rejection, err := service.verifyAutoProof(ctx, request, cloudcontract.AutoLinkMessage, now); err != nil || rejection != nil {
		return nil, rejection, err
	}
	outcome, _, rejection, err := service.evaluateAuto(ctx, request, modeLink, now)
	if err != nil || rejection != nil {
		return nil, rejection, err
	}
	return outcome.response, nil, nil
}

// verifyAutoProof hace las comprobaciones 2 (el desafío «link» de este par, que se consume) y
// 3 (la prueba de posesión, con el mensaje de la ruta).
func (service *Service) verifyAutoProof(ctx context.Context, request AutoRequest,
	message func(cloudcontract.AutoLinkProof) []byte, now time.Time) (*apierr.Error, error) {
	nonce, valid, err := challenges.Consume(ctx, service.Pool, request.ChallengeID,
		cloudcontract.PurposeLink, request.ServerID, request.PublicKey, now)
	if err != nil {
		return nil, err
	}
	if !valid {
		return apierr.New(cloudcontract.CodeChallengeInvalid), nil
	}
	signed := message(cloudcontract.AutoLinkProof{
		Environment:           service.Trust.Environment,
		Host:                  service.PublicHost,
		ChallengeID:           request.ChallengeID,
		Nonce:                 nonce,
		ServerID:              request.ServerID,
		InstallationPublicKey: request.PublicKey,
		LicenseJWS:            request.LicenseJWS,
		POSTime:               request.POSTimeText,
	})
	if !cloudcontract.VerifySignature(request.PublicKey, request.Proof, signed) {
		return apierr.New(cloudcontract.CodeSignatureInvalid), nil
	}
	return nil, nil
}

// evaluateAuto hace las comprobaciones 4 a 9 y, en modeLink, la vinculación o la solicitud de
// reemplazo. Devuelve también el objeto «cloud» de la licencia presentada, si es válida.
func (service *Service) evaluateAuto(ctx context.Context, request AutoRequest, mode autoMode,
	now time.Time) (*autoOutcome, *wire.Cloud, *apierr.Error, error) {
	// 4. La licencia, primero sin revisión guardada: así se conoce su license_id.
	installation := licensing.Installation{ServerID: request.ServerID, PublicKey: request.PublicKey}
	license, err := licensing.VerifyForCloud(request.LicenseJWS, service.Trust.Environment, service.Trust.Keys, installation, nil)
	if err != nil {
		return nil, nil, apierr.New(cloudcontract.CodeLicenseInvalid).With("reason", licensing.ReasonOf(err)), nil
	}
	cloud := state.CloudFromLicense(license, now)

	// La sucursal que tiene registrado ese license_id, en cualquier cuenta.
	var branchID, accountID string
	err = service.Pool.QueryRow(ctx,
		"SELECT branch_id::text, account_id::text FROM core.find_branch_by_license($1)",
		license.LicenseID).Scan(&branchID, &accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Sin sucursal no hay revisión guardada que comparar (D-127): siguen la 5 y la 6.
		if !cloud.Active {
			return nil, &cloud, state.CloudInactive(cloud), nil
		}
		return nil, &cloud, apierr.New(cloudcontract.CodeBranchNotReady), nil
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("no se pudo buscar la sucursal de la licencia: %w", err)
	}

	// La vinculación que el par ya tenga, en cualquier cuenta (comprobación 8).
	pairLink, err := state.FindLink(ctx, service.Pool, request.ServerID, request.PublicKey)
	if err != nil {
		return nil, nil, nil, err
	}

	var outcome *autoOutcome
	var verifiedCloud *wire.Cloud
	var rejection *apierr.Error
	err = db.InAccount(ctx, service.Pool, accountID, func(tx pgx.Tx) error {
		var failure error
		outcome, verifiedCloud, rejection, failure = service.autoInAccount(ctx, tx, request, branchID, pairLink, mode, now)
		switch {
		case failure != nil:
			return failure
		case mode == modeCheck:
			return errReadOnly
		case rejection != nil && !outcome.keep:
			return errRejected
		}
		return nil
	})
	if err != nil && !errors.Is(err, errReadOnly) && !errors.Is(err, errRejected) {
		return nil, nil, nil, err
	}
	return outcome, verifiedCloud, rejection, nil
}

// autoBranch es la sucursal de la licencia, bloqueada, con su cuenta y su vinculación activa.
type autoBranch struct {
	link        *state.Link
	autoLink    bool
	hasCurrent  bool
	currentID   string
	currentPair string
}

// autoInAccount hace las comprobaciones 4 (con la revisión guardada) a 9 dentro de la
// transacción de la cuenta de la sucursal y, en modeLink, la vinculación o la solicitud.
func (service *Service) autoInAccount(ctx context.Context, tx pgx.Tx, request AutoRequest, branchID string,
	pairLink *state.FoundLink, mode autoMode, now time.Time) (*autoOutcome, *wire.Cloud, *apierr.Error, error) {
	outcome := &autoOutcome{}

	// La sucursal se bloquea primero, como en la vinculación con clave: dos vinculaciones a
	// la misma sucursal van de una en una.
	branch := &autoBranch{link: &state.Link{BranchID: branchID, ServerID: request.ServerID, PublicKey: request.PublicKey}}
	link := branch.link
	const branchQuery = `
		SELECT b.account_id::text, b.name, b.status, b.license_id::text, b.auto_link, a.name, a.status
		FROM core.branches b
		JOIN core.accounts a ON a.id = b.account_id
		WHERE b.id = $1
		FOR NO KEY UPDATE OF b`
	err := tx.QueryRow(ctx, branchQuery, branchID).Scan(&link.AccountID, &link.BranchName, &link.BranchStatus,
		&link.LicenseID, &branch.autoLink, &link.AccountName, &link.AccountStatus)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil, fmt.Errorf("no se pudo cargar la sucursal de la licencia: %w", err)
	}
	found := err == nil

	// 4. La licencia otra vez, ahora con la revisión guardada de su license_id.
	license, reason, err := verifyLicense(ctx, tx, service.Trust, request.LicenseJWS, request.ServerID, request.PublicKey)
	if err != nil {
		return nil, nil, nil, err
	}
	if reason != "" {
		return outcome, nil, apierr.New(cloudcontract.CodeLicenseInvalid).With("reason", reason), nil
	}
	cloud := state.CloudFromLicense(license, now)

	// 5. La función «cloud» está activa (o en gracia). Aquí sí se exige.
	if !cloud.Active {
		return outcome, &cloud, state.CloudInactive(cloud), nil
	}

	// 6. La sucursal existe (y no cambió de licencia mientras tanto), y ella y su cuenta están
	//    activas.
	if !found || link.LicenseID != license.LicenseID || link.Suspended() {
		return outcome, &cloud, apierr.New(cloudcontract.CodeBranchNotReady), nil
	}

	// La vinculación activa de la sucursal, si tiene.
	err = tx.QueryRow(ctx, `
		SELECT id::text, server_id::text || '.' || installation_public_key
		FROM core.links
		WHERE branch_id = $1 AND unlinked_at IS NULL
		FOR NO KEY UPDATE`, branchID).Scan(&branch.currentID, &branch.currentPair)
	branch.hasCurrent = err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil, fmt.Errorf("no se pudo consultar la vinculación de la sucursal: %w", err)
	}
	samePair := branch.hasCurrent && branch.currentPair == request.ServerID+"."+request.PublicKey

	// 7. La conexión automática está permitida en la sucursal. El mismo par ya vinculado no
	//    está entrando: conserva su vinculación aunque la bandera esté apagada (D-127).
	if !samePair && !branch.autoLink {
		return outcome, &cloud, apierr.New(cloudcontract.CodeAutoLinkDisabled), nil
	}

	// 8. El par no tiene una vinculación activa en otra sucursal.
	if pairLink != nil && pairLink.Active() && pairLink.BranchID != branchID {
		return outcome, &cloud, apierr.New(cloudcontract.CodeInstallationLinkedElsewhere), nil
	}

	// 9. Si la sucursal tiene otra instalación, hace falta la aprobación del propietario para
	//    este par.
	approvedID := ""
	if branch.hasCurrent && !samePair {
		open, err := findOpenReplacement(ctx, tx, branchID, request.ServerID, request.PublicKey, mode == modeLink)
		if err != nil {
			return nil, nil, nil, err
		}
		if open == nil || !open.approvedAt(now) {
			if mode == modeLink {
				if err := recordReplacement(ctx, tx, link, branch, open, request, now); err != nil {
					return nil, nil, nil, err
				}
				outcome.keep = true
			}
			return outcome, &cloud, apierr.New(cloudcontract.CodeReplacementPendingApproval), nil
		}
		approvedID = open.id
	}

	if mode == modeCheck {
		outcome.alreadyLinked = samePair
		outcome.target = &wire.AutoLinkTarget{
			AccountName:          link.AccountName,
			BranchName:           link.BranchName,
			ReplacesInstallation: branch.hasCurrent && !samePair,
		}
		return outcome, &cloud, nil, nil
	}

	// Todo cuadra: lo mismo que la vinculación con clave.
	response, err := service.finishLink(ctx, tx, link, finishInput{
		LicenseJWS:    request.LicenseJWS,
		AppVersion:    request.AppVersion,
		POSTime:       request.POSTime,
		Method:        MethodAuto,
		ReplacementID: approvedID,
	}, license, now)
	if err != nil {
		return nil, nil, nil, err
	}
	outcome.response = response
	return outcome, &cloud, nil, nil
}

// openReplacement es una solicitud de reemplazo abierta (pendiente o aprobada).
type openReplacement struct {
	id                string
	status            string
	approvalExpiresAt *time.Time
}

// approvedAt dice si la solicitud está aprobada y su aprobación sigue vigente.
func (open *openReplacement) approvedAt(now time.Time) bool {
	return open.status == ReplacementApproved && open.approvalExpiresAt != nil && now.Before(*open.approvalExpiresAt)
}

// findOpenReplacement busca la solicitud abierta de un par en una sucursal. Con lock la
// bloquea hasta el final de la transacción. Devuelve nil si no hay.
func findOpenReplacement(ctx context.Context, tx pgx.Tx, branchID string, serverID string, publicKey string,
	lock bool) (*openReplacement, error) {
	query := `
		SELECT id::text, status, approval_expires_at
		FROM core.link_replacements
		WHERE branch_id = $1 AND server_id = $2 AND installation_public_key = $3
		  AND status IN ('pending', 'approved')`
	if lock {
		query += " FOR UPDATE"
	}
	open := &openReplacement{}
	err := tx.QueryRow(ctx, query, branchID, serverID, publicKey).Scan(&open.id, &open.status, &open.approvalExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo consultar la solicitud de reemplazo: %w", err)
	}
	return open, nil
}

// recordReplacement guarda que un par pidió reemplazar a la instalación vinculada de una
// sucursal, y deja la alerta «link_replacement_requested»:
//
//   - una aprobación vencida queda «expired» y se crea una solicitud nueva;
//   - una solicitud pendiente del mismo par solo suma una llamada (última vez, contador y
//     versión de AD-EL POS);
//   - si no hay, se crea una pendiente.
//
// La alerta usa la llave de la solicitud: es una por par y por sucursal mientras siga
// pendiente, y cuenta sus ocurrencias.
func recordReplacement(ctx context.Context, tx pgx.Tx, link *state.Link, branch *autoBranch, open *openReplacement,
	request AutoRequest, now time.Time) error {
	actor := audit.InstallationActor(request.ServerID)
	if open != nil && open.status == ReplacementApproved {
		_, err := tx.Exec(ctx,
			"UPDATE core.link_replacements SET status = 'expired', closed_at = $2 WHERE id = $1", open.id, now)
		if err != nil {
			return fmt.Errorf("no se pudo cerrar la aprobación vencida: %w", err)
		}
		err = audit.Record(ctx, tx, audit.Entry{
			AccountID: link.AccountID,
			BranchID:  link.BranchID,
			Actor:     actor,
			Action:    "link_replacement.expire",
			Detail:    map[string]any{"replacement_id": open.id},
		}, now)
		if err != nil {
			return err
		}
		open = nil
	}

	var requestID string
	if open != nil {
		requestID = open.id
		_, err := tx.Exec(ctx, `
			UPDATE core.link_replacements
			SET last_requested_at = $2, requests = requests + 1, app_version = $3
			WHERE id = $1`, requestID, now, request.AppVersion)
		if err != nil {
			return fmt.Errorf("no se pudo actualizar la solicitud de reemplazo: %w", err)
		}
	} else {
		requestID = ids.New()
		_, err := tx.Exec(ctx, `
			INSERT INTO core.link_replacements
				(id, account_id, branch_id, server_id, installation_public_key, app_version, replaced_link_id,
				 status, requested_at, last_requested_at, requests)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending', $8, $8, 1)`,
			requestID, link.AccountID, link.BranchID, request.ServerID, request.PublicKey, request.AppVersion,
			branch.currentID, now)
		if err != nil {
			return fmt.Errorf("no se pudo guardar la solicitud de reemplazo: %w", err)
		}
		err = audit.Record(ctx, tx, audit.Entry{
			AccountID: link.AccountID,
			BranchID:  link.BranchID,
			Actor:     actor,
			Action:    "link_replacement.request",
			Detail: map[string]any{
				"replacement_id":   requestID,
				"server_id":        request.ServerID,
				"app_version":      request.AppVersion,
				"replaced_link_id": branch.currentID,
			},
		}, now)
		if err != nil {
			return err
		}
	}
	return alerts.Raise(ctx, tx, alerts.Alert{
		AccountID: link.AccountID,
		BranchID:  link.BranchID,
		LinkID:    branch.currentID,
		Type:      alerts.TypeLinkReplacementRequested,
		DedupeKey: ReplacementAlertKey(requestID),
		Detail: map[string]any{
			"replacement_id": requestID,
			"server_id":      request.ServerID,
			"app_version":    request.AppVersion,
		},
	}, now)
}

// ReplacementAlertKey es la llave de la alerta «link_replacement_requested» de una solicitud.
func ReplacementAlertKey(replacementID string) string {
	return alerts.TypeLinkReplacementRequested + ":" + replacementID
}

// closeReplacements cierra como «used» las solicitudes abiertas del par de link en su
// sucursal, porque ya quedó vinculado, y marca como atendidas sus alertas.
func closeReplacements(ctx context.Context, tx pgx.Tx, link *state.Link, now time.Time) error {
	rows, err := tx.Query(ctx, `
		UPDATE core.link_replacements
		SET status = 'used', closed_at = $4
		WHERE branch_id = $1 AND server_id = $2 AND installation_public_key = $3
		  AND status IN ('pending', 'approved')
		RETURNING id::text`, link.BranchID, link.ServerID, link.PublicKey, now)
	if err != nil {
		return fmt.Errorf("no se pudieron cerrar las solicitudes de reemplazo: %w", err)
	}
	var keys []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("no se pudo leer una solicitud de reemplazo: %w", err)
		}
		keys = append(keys, ReplacementAlertKey(id))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("no se pudieron cerrar las solicitudes de reemplazo: %w", err)
	}
	return AttendAlertsByKey(ctx, tx, link.AccountID, keys, now)
}

// AttendAlertsByKey marca como atendidas las alertas de una cuenta con esas llaves.
func AttendAlertsByKey(ctx context.Context, querier db.Querier, accountID string, keys []string, now time.Time) error {
	if len(keys) == 0 {
		return nil
	}
	_, err := querier.Exec(ctx, `
		UPDATE ops.alerts SET attended_at = $3
		WHERE account_id = $1 AND dedupe_key = ANY($2::text[]) AND attended_at IS NULL`, accountID, keys, now)
	if err != nil {
		return fmt.Errorf("no se pudieron atender las alertas: %w", err)
	}
	return nil
}
