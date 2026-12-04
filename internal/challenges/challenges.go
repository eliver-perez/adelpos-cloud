// Package challenges maneja los desafíos de un solo uso (contrato, sección «Desafío»).
//
// Antes de vincularse y antes de cada petición firmada, la instalación pide un desafío: un
// número al azar que entra en el mensaje que firma. Así una petición capturada no puede
// repetirse: su desafío ya se usó.
package challenges

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/ids"
)

// TTL es cuánto dura un desafío sin usarse.
const TTL = 5 * time.Minute

// Challenge es un desafío recién creado.
type Challenge struct {
	ID        string
	Nonce     string
	ExpiresAt time.Time
}

// Create crea un desafío para un propósito («link» o «request») y un par.
func Create(ctx context.Context, querier db.Querier, purpose string, serverID string, publicKey string, now time.Time) (*Challenge, error) {
	raw := make([]byte, cloudcontract.NonceSize)
	if _, err := rand.Read(raw); err != nil {
		return nil, fmt.Errorf("el sistema no pudo generar un número al azar: %w", err)
	}
	challenge := &Challenge{
		ID:        ids.New(),
		Nonce:     cloudcontract.EncodeBase64URL(raw),
		ExpiresAt: now.Add(TTL),
	}
	const statement = `
		INSERT INTO core.challenges (id, purpose, server_id, installation_public_key, nonce, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`
	if _, err := querier.Exec(ctx, statement, challenge.ID, purpose, serverID, publicKey, challenge.Nonce, now, challenge.ExpiresAt); err != nil {
		return nil, fmt.Errorf("no se pudo guardar el desafío: %w", err)
	}
	return challenge, nil
}

// Consume gasta un desafío y devuelve su número al azar.
//
// Es una sola sentencia: de dos peticiones simultáneas con el mismo desafío, PostgreSQL deja
// pasar exactamente una. El desafío queda gastado en este momento, antes de verificar la
// firma: si la firma resulta inválida, el desafío ya no sirve («se consume en el primer
// intento, salga bien o mal la verificación»).
//
// Devuelve ok falso si el desafío no existe, ya se usó, ya venció, es de otro propósito o es
// de otro par. No dice cuál: para quien llama, el desafío simplemente no es válido. Un
// desafío de otro par no se gasta, para que nadie pueda gastar los desafíos ajenos.
func Consume(ctx context.Context, querier db.Querier, id string, purpose string, serverID string, publicKey string, now time.Time) (nonce string, ok bool, err error) {
	const statement = `
		UPDATE core.challenges
		SET used_at = $5
		WHERE id = $1
		  AND purpose = $2
		  AND server_id = $3
		  AND installation_public_key = $4
		  AND used_at IS NULL
		  AND expires_at > $5
		RETURNING nonce`
	err = querier.QueryRow(ctx, statement, id, purpose, serverID, publicKey, now).Scan(&nonce)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("no se pudo consultar el desafío: %w", err)
	}
	return nonce, true, nil
}

// DeleteExpired borra los desafíos que ya vencieron. Lo llama la tarea de mantenimiento.
func DeleteExpired(ctx context.Context, querier db.Querier, now time.Time) (int64, error) {
	tag, err := querier.Exec(ctx, "DELETE FROM core.challenges WHERE expires_at < $1", now)
	if err != nil {
		return 0, fmt.Errorf("no se pudieron borrar los desafíos vencidos: %w", err)
	}
	return tag.RowsAffected(), nil
}
