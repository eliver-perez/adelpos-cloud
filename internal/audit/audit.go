// Package audit escribe la bitácora ops.audit: toda acción de administración y todo cambio
// de vinculación o de licencia queda registrado, con quién lo hizo y cuándo.
package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/ids"
)

// ActorSystem es el autor de las acciones automáticas (mantenimiento).
const ActorSystem = "system"

// Entry es un renglón de la bitácora.
type Entry struct {
	// AccountID y BranchID van vacíos en las acciones que no son de una cuenta o sucursal.
	AccountID string
	BranchID  string
	// Actor es quién hizo la acción: AdminActor, InstallationActor o ActorSystem.
	Actor string
	// Action es el nombre de la acción: «account.create», «link.create», «license.accept»…
	Action string
	// Detail son los datos de la acción. Nunca lleva claves de conexión, licencias completas
	// ni contenido de registros.
	Detail map[string]any
}

// AdminActor es el autor de un comando de administración: el usuario del sistema que lo corrió.
func AdminActor(systemUser string) string {
	return "admin:" + systemUser
}

// InstallationActor es el autor de una acción hecha por una instalación con su firma.
func InstallationActor(serverID string) string {
	return "installation:" + serverID
}

// Record escribe un renglón en la bitácora.
func Record(ctx context.Context, querier db.Querier, entry Entry, now time.Time) error {
	detail := entry.Detail
	if detail == nil {
		detail = map[string]any{}
	}
	const statement = `
		INSERT INTO ops.audit (id, account_id, branch_id, actor, action, detail, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, err := querier.Exec(ctx, statement,
		ids.New(), db.Nullable(entry.AccountID), db.Nullable(entry.BranchID),
		entry.Actor, entry.Action, detail, now)
	if err != nil {
		return fmt.Errorf("no se pudo escribir la bitácora (%s): %w", entry.Action, err)
	}
	return nil
}
