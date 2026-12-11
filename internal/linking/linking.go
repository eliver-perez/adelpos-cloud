// Package linking vincula y desvincula instalaciones, y guarda las licencias que entregan
// (contrato, secciones «Vincular» y «Licencias y el objeto cloud»).
package linking

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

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

// ReasonLicenseNotAssigned es el motivo con el que PUT /license rechaza una licencia válida
// cuyo license_id no es el de la sucursal vinculada.
const ReasonLicenseNotAssigned = "license_not_assigned"

// Service reúne lo que hace falta para vincular.
type Service struct {
	Pool *pgxpool.Pool
	// Trust son las llaves de licencias de confianza y el entorno de esta nube.
	Trust state.Trust
	// PublicHost es el nombre público de la nube: entra en el mensaje firmado.
	PublicHost string
	// ClockWarningSeconds es el umbral del aviso de hora.
	ClockWarningSeconds int64
}

// Request es una petición de vinculación con el formato de todos sus campos ya validado.
type Request struct {
	// LinkCode es la clave de conexión ya normalizada («CLD» y 12 caracteres).
	LinkCode   string
	ServerID   string
	PublicKey  string
	LicenseJWS string
	AppVersion string
	// POSTimeText es la hora del punto de venta tal como viajó: así entra en el mensaje firmado.
	POSTimeText string
	POSTime     time.Time
	ChallengeID string
	// Proof es la firma Ed25519 del mensaje de vinculación, en base64url.
	Proof string
}

// Link vincula una instalación con la sucursal de una clave de conexión.
//
// Aplica las comprobaciones 2 a 7 del contrato, en orden; la primera que falla decide el
// rechazo. La 1 (formato) ya la hizo quien llama. Si todo cuadra, en una sola transacción:
// consume la clave, guarda la licencia, cierra la vinculación de la instalación anterior de
// la sucursal (si era otra), crea la vinculación (o conserva la que ya tenía este mismo par),
// lo anota en la bitácora y deja la alerta «link_created».
func (service *Service) Link(ctx context.Context, request Request, now time.Time) (*wire.LinkResponse, *apierr.Error, error) {
	// 2. El desafío: existe, no se usó, no venció, es «link» y es de este par. Se consume.
	nonce, valid, err := challenges.Consume(ctx, service.Pool, request.ChallengeID,
		cloudcontract.PurposeLink, request.ServerID, request.PublicKey, now)
	if err != nil {
		return nil, nil, err
	}
	if !valid {
		return nil, apierr.New(cloudcontract.CodeChallengeInvalid), nil
	}

	// 3. La prueba de posesión: la instalación firmó con la llave privada del par.
	message := cloudcontract.LinkMessage(cloudcontract.LinkProof{
		Environment:           service.Trust.Environment,
		Host:                  service.PublicHost,
		ChallengeID:           request.ChallengeID,
		Nonce:                 nonce,
		ServerID:              request.ServerID,
		InstallationPublicKey: request.PublicKey,
		LinkCode:              request.LinkCode,
		LicenseJWS:            request.LicenseJWS,
		POSTime:               request.POSTimeText,
	})
	if !cloudcontract.VerifySignature(request.PublicKey, request.Proof, message) {
		return nil, apierr.New(cloudcontract.CodeSignatureInvalid), nil
	}

	// 4. La clave de conexión. Antes de conocer la cuenta solo se puede preguntar a qué
	//    cuenta y sucursal pertenece; lo demás se revisa ya dentro de la cuenta.
	var codeID, accountID, branchID string
	err = service.Pool.QueryRow(ctx,
		"SELECT code_id::text, account_id::text, branch_id::text FROM core.find_link_code($1)",
		cloudcontract.LinkCodeHash(request.LinkCode)).Scan(&codeID, &accountID, &branchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apierr.New(cloudcontract.CodeLinkCodeInvalid), nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("no se pudo consultar la clave de conexión: %w", err)
	}

	// La vinculación que el par ya tenga, en cualquier cuenta (comprobación 7).
	pairLink, err := state.FindLink(ctx, service.Pool, request.ServerID, request.PublicKey)
	if err != nil {
		return nil, nil, err
	}

	var response *wire.LinkResponse
	var rejection *apierr.Error
	err = db.InAccount(ctx, service.Pool, accountID, func(tx pgx.Tx) error {
		var failure error
		response, rejection, failure = service.linkInAccount(ctx, tx, request, codeID, branchID, pairLink, now)
		if failure != nil {
			return failure
		}
		if rejection != nil {
			// Un rechazo no deja nada escrito: la clave no se consume.
			return errRejected
		}
		return nil
	})
	if errors.Is(err, errRejected) {
		return nil, rejection, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return response, nil, nil
}

// errRejected hace que la transacción de vinculación se revierta cuando hay un rechazo.
var errRejected = errors.New("vinculación rechazada")

// linkInAccount hace las comprobaciones 4 a 7 y, si pasan, la vinculación. Corre dentro de la
// transacción de la cuenta de la clave.
func (service *Service) linkInAccount(ctx context.Context, tx pgx.Tx, request Request, codeID string, branchID string,
	pairLink *state.FoundLink, now time.Time) (*wire.LinkResponse, *apierr.Error, error) {
	// La sucursal se bloquea primero: dos vinculaciones a la misma sucursal van de una en una.
	link := &state.Link{BranchID: branchID, ServerID: request.ServerID, PublicKey: request.PublicKey}
	const branchQuery = `
		SELECT b.account_id::text, b.name, b.status, b.license_id::text, a.name, a.status
		FROM core.branches b
		JOIN core.accounts a ON a.id = b.account_id
		WHERE b.id = $1
		FOR NO KEY UPDATE OF b`
	err := tx.QueryRow(ctx, branchQuery, branchID).Scan(
		&link.AccountID, &link.BranchName, &link.BranchStatus, &link.LicenseID, &link.AccountName, &link.AccountStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apierr.New(cloudcontract.CodeLinkCodeInvalid), nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("no se pudo cargar la sucursal de la clave: %w", err)
	}

	// 4. La clave no se usó, no venció, y su sucursal y su cuenta están activas. Un solo
	//    código para las cuatro: no se dice cuál falló.
	var usedAt, closedAt *time.Time
	var expiresAt time.Time
	err = tx.QueryRow(ctx,
		"SELECT used_at, closed_at, expires_at FROM core.link_codes WHERE id = $1 FOR UPDATE",
		codeID).Scan(&usedAt, &closedAt, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apierr.New(cloudcontract.CodeLinkCodeInvalid), nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("no se pudo cargar la clave de conexión: %w", err)
	}
	if usedAt != nil || closedAt != nil || !now.Before(expiresAt) || link.Suspended() {
		return nil, apierr.New(cloudcontract.CodeLinkCodeInvalid), nil
	}

	// 5. La licencia: llaves del entorno, este par como destinatario y la revisión guardada
	//    de ese license_id.
	license, reason, err := verifyLicense(ctx, tx, service.Trust, request.LicenseJWS, request.ServerID, request.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	if reason != "" {
		return nil, apierr.New(cloudcontract.CodeLicenseInvalid).With("reason", reason), nil
	}

	// 6. El license_id es el que el propietario registró en la sucursal de la clave.
	if license.LicenseID != link.LicenseID {
		return nil, apierr.New(cloudcontract.CodeLicenseNotAssigned), nil
	}

	// 7. El par no tiene una vinculación activa en otra sucursal.
	if pairLink != nil && pairLink.Active() && pairLink.BranchID != branchID {
		return nil, apierr.New(cloudcontract.CodeInstallationLinkedElsewhere), nil
	}

	// 8. Reservado: límite de revinculación («relink_too_soon»). Apagado en esta etapa.

	// Todo cuadra. Se consume la clave.
	if _, err := tx.Exec(ctx, "UPDATE core.link_codes SET used_at = $2 WHERE id = $1", codeID, now); err != nil {
		return nil, nil, fmt.Errorf("no se pudo consumir la clave de conexión: %w", err)
	}
	response, err := service.finishLink(ctx, tx, link, finishInput{
		LicenseJWS: request.LicenseJWS,
		AppVersion: request.AppVersion,
		POSTime:    request.POSTime,
		Method:     MethodLinkCode,
	}, license, now)
	if err != nil {
		return nil, nil, err
	}
	return response, nil, nil
}

// Formas de vincularse. Van en la bitácora y en el detalle de la alerta «link_created».
const (
	// MethodLinkCode: con una clave de conexión (POST /api/v1/links).
	MethodLinkCode = "link_code"
	// MethodAuto: con la conexión automática (POST /api/v1/links/auto).
	MethodAuto = "auto"
)

// finishInput son los datos de la petición que necesita finishLink.
type finishInput struct {
	LicenseJWS string
	AppVersion string
	POSTime    time.Time
	// Method es MethodLinkCode o MethodAuto.
	Method string
	// ReplacementID es la solicitud de reemplazo aprobada con la que se reemplaza a la
	// instalación anterior en una conexión automática, o vacío.
	ReplacementID string
}

// finishLink hace lo que dice la sección 5.5 del contrato cuando todas las comprobaciones
// pasaron, dentro de la transacción de la cuenta y con la sucursal ya bloqueada: guarda la
// licencia, cierra la vinculación de la instalación anterior de la sucursal (si era otra),
// crea la vinculación (o conserva la que ya tenía este mismo par), lo anota en la bitácora,
// deja la alerta «link_created» y arma la respuesta. link trae la sucursal, su cuenta y el
// par que se vincula.
func (service *Service) finishLink(ctx context.Context, tx pgx.Tx, link *state.Link, input finishInput,
	license *licensing.License, now time.Time) (*wire.LinkResponse, error) {
	branchID := link.BranchID

	// Se guarda la licencia.
	changed, err := storeLicense(ctx, tx, link.AccountID, branchID, license, input.LicenseJWS, now)
	if err != nil {
		return nil, err
	}

	// La vinculación activa de la sucursal, si tiene.
	var currentID, currentServerID, currentPublicKey string
	var currentLinkedAt time.Time
	var currentEpochID *string
	const currentQuery = `
		SELECT id::text, server_id::text, installation_public_key, linked_at, current_epoch_id::text
		FROM core.links
		WHERE branch_id = $1 AND unlinked_at IS NULL
		FOR NO KEY UPDATE`
	err = tx.QueryRow(ctx, currentQuery, branchID).Scan(
		&currentID, &currentServerID, &currentPublicKey, &currentLinkedAt, &currentEpochID)
	hasCurrent := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("no se pudo consultar la vinculación de la sucursal: %w", err)
	}

	actor := audit.InstallationActor(link.ServerID)
	samePair := hasCurrent && currentServerID == link.ServerID && currentPublicKey == link.PublicKey
	if samePair {
		// El mismo par en la misma sucursal: se conserva la vinculación, con su época y sus
		// secuencias. No es un error ni una vinculación nueva.
		link.ID = currentID
		link.LinkedAt = currentLinkedAt
		link.CurrentEpochID = currentEpochID
		if _, err := tx.Exec(ctx, "UPDATE core.links SET app_version = $2 WHERE id = $1", link.ID, input.AppVersion); err != nil {
			return nil, fmt.Errorf("no se pudo actualizar la vinculación: %w", err)
		}
		err := audit.Record(ctx, tx, audit.Entry{
			AccountID: link.AccountID,
			BranchID:  branchID,
			Actor:     actor,
			Action:    "link.keep",
			Detail: map[string]any{
				"link_id":          link.ID,
				"license_id":       license.LicenseID,
				"license_revision": license.LicenseRevision,
				"method":           input.Method,
			},
		}, now)
		if err != nil {
			return nil, err
		}
	} else {
		if hasCurrent {
			// La sucursal tenía otra instalación: su vinculación se cierra como reemplazada.
			if err := Close(ctx, tx, currentID, cloudcontract.UnlinkReplaced, now); err != nil {
				return nil, err
			}
			detail := map[string]any{"link_id": currentID, "replaced_server_id": currentServerID, "method": input.Method}
			if input.ReplacementID != "" {
				detail["replacement_id"] = input.ReplacementID
			}
			err := audit.Record(ctx, tx, audit.Entry{
				AccountID: link.AccountID,
				BranchID:  branchID,
				Actor:     actor,
				Action:    "link.replace",
				Detail:    detail,
			}, now)
			if err != nil {
				return nil, err
			}
		}
		link.ID = ids.New()
		link.LinkedAt = now
		const insert = `
			INSERT INTO core.links (id, account_id, branch_id, server_id, installation_public_key, linked_at, app_version)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`
		_, err := tx.Exec(ctx, insert, link.ID, link.AccountID, branchID, link.ServerID, link.PublicKey, now, input.AppVersion)
		if err != nil {
			return nil, fmt.Errorf("no se pudo crear la vinculación: %w", err)
		}
		err = audit.Record(ctx, tx, audit.Entry{
			AccountID: link.AccountID,
			BranchID:  branchID,
			Actor:     actor,
			Action:    "link.create",
			Detail: map[string]any{
				"link_id":          link.ID,
				"server_id":        link.ServerID,
				"license_id":       license.LicenseID,
				"license_revision": license.LicenseRevision,
				"app_version":      input.AppVersion,
				"method":           input.Method,
			},
		}, now)
		if err != nil {
			return nil, err
		}
		err = alerts.Raise(ctx, tx, alerts.Alert{
			AccountID: link.AccountID,
			BranchID:  branchID,
			LinkID:    link.ID,
			Type:      alerts.TypeLinkCreated,
			DedupeKey: fmt.Sprintf("%s:%s", alerts.TypeLinkCreated, link.ID),
			Detail: map[string]any{
				"server_id":   link.ServerID,
				"app_version": input.AppVersion,
				"replaced":    hasCurrent,
				"method":      input.Method,
			},
		}, now)
		if err != nil {
			return nil, err
		}
	}
	if changed {
		if err := auditLicense(ctx, tx, link, license, actor, now); err != nil {
			return nil, err
		}
	}

	// Las solicitudes de reemplazo de este par en la sucursal ya no esperan nada: quedó
	// vinculado (con la aprobación, con una clave o porque ya lo estaba).
	if err := closeReplacements(ctx, tx, link, now); err != nil {
		return nil, err
	}

	// La respuesta: la vinculación, el estado de «cloud», lo recibido y la hora.
	clock, err := state.NoteContact(ctx, tx, link, input.POSTime, now, service.ClockWarningSeconds)
	if err != nil {
		return nil, err
	}
	cloud, err := state.CloudOf(ctx, tx, service.Trust, link, now)
	if err != nil {
		return nil, err
	}
	data, err := state.DataOf(ctx, tx, link)
	if err != nil {
		return nil, err
	}
	return &wire.LinkResponse{
		Link:       state.LinkInfo(link),
		Cloud:      cloud,
		Data:       data,
		Clock:      clock,
		ServerTime: cloudcontract.FormatInstant(now),
	}, nil
}

// Close cierra una vinculación con su motivo: «by_owner», «by_admin», «by_installation» o
// «replaced». La vinculación se conserva, cerrada: con ella se le responde a la instalación
// por qué ya no puede enviar.
func Close(ctx context.Context, querier db.Querier, linkID string, reason string, now time.Time) error {
	const statement = `
		UPDATE core.links
		SET unlinked_at = $2,
		    unlink_reason = $3
		WHERE id = $1 AND unlinked_at IS NULL`
	if _, err := querier.Exec(ctx, statement, linkID, now, reason); err != nil {
		return fmt.Errorf("no se pudo cerrar la vinculación: %w", err)
	}
	return nil
}

// Unlink desvincula a la instalación a petición suya (POST /unlink). Corre dentro de la
// transacción de la petición firmada.
func Unlink(ctx context.Context, tx pgx.Tx, link *state.Link, now time.Time) (*wire.UnlinkResponse, error) {
	if err := Close(ctx, tx, link.ID, cloudcontract.UnlinkByInstallation, now); err != nil {
		return nil, err
	}
	err := audit.Record(ctx, tx, audit.Entry{
		AccountID: link.AccountID,
		BranchID:  link.BranchID,
		Actor:     audit.InstallationActor(link.ServerID),
		Action:    "link.unlink",
		Detail:    map[string]any{"link_id": link.ID, "reason": cloudcontract.UnlinkByInstallation},
	}, now)
	if err != nil {
		return nil, err
	}
	return &wire.UnlinkResponse{
		Unlinked:   true,
		UnlinkedAt: cloudcontract.FormatInstant(now),
		ServerTime: cloudcontract.FormatInstant(now),
	}, nil
}

// DeliverLicense recibe la licencia que entrega una instalación vinculada (PUT /license).
// Corre dentro de la transacción de la petición firmada.
//
// La licencia se verifica contra el par vinculado y contra la revisión guardada:
//
//   - de otro destinatario, con firma inválida, de otro entorno…: «license_rejected» con el
//     motivo del verificador;
//   - de otro license_id que el de la sucursal: «license_rejected», motivo
//     «license_not_assigned». La licencia de la sucursal no se toca;
//   - una revisión menor, o la misma con otro contenido: «license_rejected», motivo
//     «stale_revision». La nube conserva la más alta;
//   - la misma revisión, idéntica: no cambia nada (changed: false).
func DeliverLicense(ctx context.Context, tx pgx.Tx, trust state.Trust, link *state.Link, jws string, now time.Time) (*wire.LicenseResult, *apierr.Error, error) {
	license, reason, err := verifyLicense(ctx, tx, trust, jws, link.ServerID, link.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	if reason == "" && license.LicenseID != link.LicenseID {
		reason = ReasonLicenseNotAssigned
	}
	if reason != "" {
		return nil, apierr.New(cloudcontract.CodeLicenseRejected).With("reason", reason), nil
	}

	changed, err := storeLicense(ctx, tx, link.AccountID, link.BranchID, license, jws, now)
	if err != nil {
		return nil, nil, err
	}
	if changed {
		if err := auditLicense(ctx, tx, link, license, audit.InstallationActor(link.ServerID), now); err != nil {
			return nil, nil, err
		}
	}
	return &wire.LicenseResult{
		LicenseID:       license.LicenseID,
		LicenseRevision: license.LicenseRevision,
		Changed:         changed,
	}, nil, nil
}

// verifyLicense verifica una licencia para un par. Devuelve la licencia, o el motivo del
// rechazo con los códigos del contrato de licencias («invalid_signature», «other_installation»,
// «stale_revision»…).
//
// Primero la verifica sin revisión guardada, para conocer su license_id; después busca la
// revisión guardada de ese license_id y aplica la regla de «la revisión nunca retrocede».
func verifyLicense(ctx context.Context, tx pgx.Tx, trust state.Trust, jws string, serverID string, publicKey string) (*licensing.License, string, error) {
	installation := licensing.Installation{ServerID: serverID, PublicKey: publicKey}
	license, err := licensing.VerifyForCloud(jws, trust.Environment, trust.Keys, installation, nil)
	if err != nil {
		return nil, licensing.ReasonOf(err), nil
	}

	accepted := &licensing.AcceptedRevision{LicenseID: license.LicenseID}
	err = tx.QueryRow(ctx,
		"SELECT revision, sha256 FROM core.licenses WHERE license_id = $1", license.LicenseID,
	).Scan(&accepted.Revision, &accepted.SHA256)
	if errors.Is(err, pgx.ErrNoRows) {
		return license, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("no se pudo leer la revisión guardada de la licencia: %w", err)
	}
	if _, err := licensing.VerifyForCloud(jws, trust.Environment, trust.Keys, installation, accepted); err != nil {
		return nil, licensing.ReasonOf(err), nil
	}
	return license, "", nil
}

// storeLicense guarda una licencia ya verificada como la revisión más alta de su license_id.
// Devuelve falso si la nube ya tenía exactamente esa licencia: entonces no escribe nada.
func storeLicense(ctx context.Context, tx pgx.Tx, accountID string, branchID string, license *licensing.License, jws string, now time.Time) (bool, error) {
	var storedSHA string
	err := tx.QueryRow(ctx, "SELECT sha256 FROM core.licenses WHERE license_id = $1", license.LicenseID).Scan(&storedSHA)
	if err == nil && storedSHA == license.SHA256 {
		return false, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("no se pudo leer la licencia guardada: %w", err)
	}

	result := licensing.CloudStatus(license, now)
	var until, graceEndsAt *time.Time
	if termUntil, termGrace, ok := licensing.CloudTerms(license); ok {
		until = &termUntil
		graceEndsAt = &termGrace
	}
	const statement = `
		INSERT INTO core.licenses AS l
			(license_id, account_id, branch_id, jws, revision, sha256, server_id, installation_public_key,
			 cloud_active, cloud_reason, cloud_until, cloud_grace_ends_at, evaluated_at, accepted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13)
		ON CONFLICT (license_id) DO UPDATE SET
			branch_id = excluded.branch_id,
			jws = excluded.jws,
			revision = excluded.revision,
			sha256 = excluded.sha256,
			server_id = excluded.server_id,
			installation_public_key = excluded.installation_public_key,
			cloud_active = excluded.cloud_active,
			cloud_reason = excluded.cloud_reason,
			cloud_until = excluded.cloud_until,
			cloud_grace_ends_at = excluded.cloud_grace_ends_at,
			evaluated_at = excluded.evaluated_at,
			accepted_at = excluded.accepted_at`
	_, err = tx.Exec(ctx, statement,
		license.LicenseID, accountID, branchID, jws, license.LicenseRevision, license.SHA256,
		license.ServerID, license.InstallationPublicKey,
		result.Active, result.Reason, until, graceEndsAt, now)
	if err != nil {
		return false, fmt.Errorf("no se pudo guardar la licencia: %w", err)
	}
	return true, nil
}

// auditLicense anota en la bitácora que se aceptó una revisión de licencia. Guarda su
// identificador, su revisión y su SHA-256: nunca la licencia completa.
func auditLicense(ctx context.Context, tx pgx.Tx, link *state.Link, license *licensing.License, actor string, now time.Time) error {
	return audit.Record(ctx, tx, audit.Entry{
		AccountID: link.AccountID,
		BranchID:  link.BranchID,
		Actor:     actor,
		Action:    "license.accept",
		Detail: map[string]any{
			"license_id":       license.LicenseID,
			"license_revision": license.LicenseRevision,
			"sha256":           license.SHA256,
			"license_status":   license.LicenseStatus,
		},
	}, now)
}
