package integration

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/devlicense"
	"github.com/eliver-perez/adelpos-cloud/internal/httpapi"
)

// Aislamiento entre cuentas. La nube guarda los datos de todos los clientes en las mismas
// tablas; lo que impide que una cuenta vea o toque lo de otra son las políticas de seguridad
// por renglón (RLS) de PostgreSQL. Estas pruebas las ejercitan con el mismo usuario de base
// de datos que usa la API.

// insufficientPrivilege es el código de PostgreSQL para «permiso denegado» y para un renglón
// que viola una política de seguridad.
const insufficientPrivilege = "42501"

// twoTenants arma una nube con dos cuentas, cada una con su sucursal, su instalación
// vinculada y datos en todas las tablas: registros, cuarentena, cortes de control, historial
// anterior y alertas.
func twoTenants(t *testing.T) (cloud *testCloud, first tenant, second tenant) {
	t.Helper()
	cloud, first, clientA := linkedCloud(t, httpapi.Limits{})

	// La segunda cuenta usa la instalación B con una licencia de desarrollo propia.
	const secondLicenseID = "10000000-0000-4000-8000-000000000902"
	second = cloud.createTenant("Otro Restaurante, S.A. de C.V.", secondLicenseID)
	clientB := cloud.client("installation-fixture-b")
	now := cloud.clock.Now()
	license, err := devlicense.Sign(devlicense.Options{
		LicenseID:      secondLicenseID,
		ActivationID:   "30000000-0000-4000-8000-000000000902",
		ServerID:       clientB.ServerID,
		PublicKey:      clientB.PublicKey,
		Revision:       1,
		IssuedAt:       now.Add(-24 * time.Hour),
		ExpiresAt:      now.Add(30 * 24 * time.Hour),
		Cloud:          true,
		CloudUntil:     now.Add(30 * 24 * time.Hour),
		CloudGraceDays: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	cloud.link(clientB, second.BranchID, license)

	// Los dos puntos de venta envían lo mismo, con los mismos identificadores: es el peor
	// caso para el aislamiento.
	for _, client := range []*installationClient{clientA, clientB} {
		sendFullHistory(t, client)
	}

	// Una solicitud de reemplazo pendiente en cada cuenta (contrato, conexión automática).
	for index, current := range []tenant{first, second} {
		cloud.exec(`INSERT INTO core.link_replacements
			(id, account_id, branch_id, server_id, installation_public_key, app_version, status, requested_at, last_requested_at)
			VALUES ($1, $2, $3, $4, 'QBDclj1ZjqhgQl7bGqAcZppsXkiD6Da4oeGCVepMWYw', '0.19.0', 'pending', now(), now())`,
			fmt.Sprintf("dddddddd-0000-4000-8000-00000000000%d", index+1), current.AccountID, current.BranchID,
			fmt.Sprintf("44444444-4444-4444-8444-44444444444%d", index+1))
	}
	return cloud, first, second
}

// sendFullHistory envía una carga inicial completa y un lote de cambios con un poco de
// todo: registros válidos, uno inválido, un historial anterior y un corte que no cuadra.
func sendFullHistory(t *testing.T, client *installationClient) {
	t.Helper()
	ctx := testContext(t)
	const (
		roleID        = "aaaaaaaa-0000-4000-8000-000000000001"
		legacyBatchID = "aaaaaaaa-0000-4000-8000-0000000000b1"
	)
	history := []map[string]any{
		roleRecord(roleID, 1, "Mesero"),
		roleRecord("aaaaaaaa-0000-4000-8000-000000000002", 1, "Cajero"),
		sampleRecord(t, "legacy_import_batches", legacyBatchID, 1, map[string]any{"id": legacyBatchID, "status": "completed"}),
	}
	body := batchBody(t, "bbbbbbbb-0000-4000-8000-000000000001", testEpoch, "history", 1,
		map[string]any{"total_records": len(history), "sent_records": len(history), "complete": true}, history)
	if _, err := client.SendBatch(ctx, body, false); err != nil {
		t.Fatalf("la carga inicial se rechazó: %v", err)
	}

	live := []map[string]any{
		roleRecord(roleID, 2, "Mesero principal"),
		// Un registro inválido: le falta la columna «name».
		{
			"type": "roles", "id": "aaaaaaaa-0000-4000-8000-000000000003", "version": 1, "deleted": false,
			"data": map[string]any{"id": "aaaaaaaa-0000-4000-8000-000000000003", "code": "role_x"},
		},
		// Un corte de control que no cuadra: dice 7 roles y la nube tiene 2.
		{
			"type": "ledger_checkpoint", "id": "aaaaaaaa-0000-4000-8000-0000000000c1", "version": 1, "deleted": false,
			"data": map[string]any{
				"taken_at": "2026-12-01T17:58:00Z",
				"tables":   []map[string]any{{"table": "roles", "rows": 7, "sums": map[string]any{}}},
			},
		},
	}
	body = batchBody(t, "bbbbbbbb-0000-4000-8000-000000000002", testEpoch, "live", 1, nil, live)
	response, err := client.SendBatch(ctx, body, false)
	if err != nil {
		t.Fatalf("el lote de cambios se rechazó: %v", err)
	}
	if response.Records.Quarantined != 1 || len(response.Checkpoints) != 1 || response.Checkpoints[0].Result != "mismatch" {
		t.Fatalf("el lote de preparación no dio lo esperado: %+v %+v", response.Records, response.Checkpoints)
	}
}

// tenantTables devuelve las tablas de los esquemas de la nube que guardan datos de una
// cuenta, con la columna que dice de cuál: «account_id», o «id» en core.accounts.
func tenantTables(t *testing.T, cloud *testCloud) map[string]string {
	t.Helper()
	rows, err := cloud.database.Owner.Query(testContext(t), `
		SELECT table_schema || '.' || table_name
		FROM information_schema.columns
		WHERE table_schema IN ('core', 'ingest', 'facts', 'ops') AND column_name = 'account_id'
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	tables := map[string]string{"core.accounts": "id"}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables[name] = "account_id"
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return tables
}

// TestEveryTenantTableHasRowSecurity revisa el catálogo: toda tabla con datos de una cuenta
// tiene la seguridad por renglón activada y forzada (también para el dueño), con la política
// por cuenta; y no hay ninguna tabla de la nube fuera de la lista conocida.
func TestEveryTenantTableHasRowSecurity(t *testing.T) {
	cloud := newCloud(t, mustInstant(t, startTime), httpapi.Limits{})
	ctx := testContext(t)
	tables := tenantTables(t, cloud)

	// Las únicas tablas sin datos de una cuenta: los desafíos (se piden antes de saber de qué
	// cuenta es la instalación), el registro de migraciones y las del panel de administración,
	// que son del administrador y no de un cliente (D-119).
	withoutAccount := map[string]bool{
		"core.challenges":       true,
		"ops.schema_migrations": true,
		"panel.users":           true,
		"panel.backup_codes":    true,
		"panel.sessions":        true,
		"panel.devices":         true,
		"panel.audit":           true,
		"panel.alerts":          true,
	}

	rows, err := cloud.database.Owner.Query(ctx, `
		SELECT n.nspname || '.' || c.relname, c.relrowsecurity, c.relforcerowsecurity,
		       EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid AND p.polname = 'tenant')
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname IN ('core', 'ingest', 'facts', 'ops', 'panel') AND c.relkind IN ('r', 'p')
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var (
			name                    string
			enabled, forced, policy bool
		)
		if err := rows.Scan(&name, &enabled, &forced, &policy); err != nil {
			t.Fatal(err)
		}
		seen++
		_, isTenantTable := tables[name]
		switch {
		case isTenantTable && (!enabled || !forced || !policy):
			t.Errorf("%s guarda datos de una cuenta y no está protegida: activada=%t forzada=%t política=%t", name, enabled, forced, policy)
		case !isTenantTable && !withoutAccount[name]:
			t.Errorf("%s no tiene columna de cuenta ni está en la lista de tablas sin cuenta: decide cómo se aísla", name)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if seen < 15 {
		t.Errorf("solo se revisaron %d tablas: el catálogo no se leyó completo", seen)
	}

	// El usuario de la aplicación no puede saltarse las políticas: no es superusuario, no
	// tiene BYPASSRLS y no es dueño de ninguna tabla.
	var superuser, bypass bool
	err = cloud.database.Owner.QueryRow(ctx,
		"SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = $1", cloud.database.AppRole).Scan(&superuser, &bypass)
	if err != nil {
		t.Fatal(err)
	}
	if superuser || bypass {
		t.Errorf("el usuario de la aplicación puede saltarse la seguridad por renglón: superusuario=%t bypassrls=%t", superuser, bypass)
	}
	owned := cloud.count(`
		SELECT count(*)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_roles r ON r.oid = c.relowner
		WHERE n.nspname IN ('core', 'ingest', 'facts', 'ops', 'panel') AND r.rolname = $1`, cloud.database.AppRole)
	if owned != 0 {
		t.Errorf("el usuario de la aplicación es dueño de %d objetos", owned)
	}
	// Tampoco puede borrar en ninguna tabla.
	deletable := cloud.count(`
		SELECT count(*)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname IN ('core', 'ingest', 'facts', 'ops', 'panel') AND c.relkind IN ('r', 'p')
		  AND (has_table_privilege($1, c.oid, 'DELETE') OR has_table_privilege($1, c.oid, 'TRUNCATE'))`, cloud.database.AppRole)
	if deletable != 0 {
		t.Errorf("el usuario de la aplicación puede borrar en %d tablas", deletable)
	}
}

// TestAccountsAreIsolated es la prueba central: con la cuenta 1 en «app.account_id», el
// usuario de la aplicación no ve ni puede modificar nada de la cuenta 2, en ninguna tabla.
func TestAccountsAreIsolated(t *testing.T) {
	cloud, first, second := twoTenants(t)
	ctx := testContext(t)
	app := cloud.database.App
	tables := tenantTables(t, cloud)

	for table, column := range tables {
		// Lo que hay de verdad, visto por el dueño.
		ofFirst := cloud.count(fmt.Sprintf("SELECT count(*) FROM %s WHERE %s = $1", table, column), first.AccountID)
		ofSecond := cloud.count(fmt.Sprintf("SELECT count(*) FROM %s WHERE %s = $1", table, column), second.AccountID)
		if ofFirst == 0 || ofSecond == 0 {
			t.Errorf("%s: la preparación no dejó datos de las dos cuentas (%d y %d): la prueba no probaría nada", table, ofFirst, ofSecond)
			continue
		}
		var readable bool
		err := cloud.database.Owner.QueryRow(ctx, "SELECT has_table_privilege($1, $2, 'SELECT')", cloud.database.AppRole, table).Scan(&readable)
		if err != nil {
			t.Fatal(err)
		}
		if !readable {
			// ops.audit: la aplicación solo escribe en la bitácora, no la lee.
			continue
		}

		// Sin cuenta en la sesión no se ve nada.
		var visible int64
		if err := app.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&visible); err != nil {
			t.Errorf("%s: falló la lectura sin cuenta: %v", table, err)
		} else if visible != 0 {
			t.Errorf("%s: sin cuenta en la sesión se ven %d renglones", table, visible)
		}

		// Con la cuenta 1 se ve exactamente lo de la cuenta 1, y nada de la 2.
		err = db.InAccount(ctx, app, first.AccountID, func(tx pgx.Tx) error {
			var all, foreign int64
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&all); err != nil {
				return err
			}
			query := fmt.Sprintf("SELECT count(*) FROM %s WHERE %s = $1", table, column)
			if err := tx.QueryRow(ctx, query, second.AccountID).Scan(&foreign); err != nil {
				return err
			}
			if all != ofFirst {
				t.Errorf("%s: la cuenta 1 ve %d renglones y tiene %d", table, all, ofFirst)
			}
			if foreign != 0 {
				t.Errorf("%s: la cuenta 1 ve %d renglones de la cuenta 2", table, foreign)
			}
			return nil
		})
		if err != nil {
			t.Errorf("%s: falló la lectura con la cuenta 1: %v", table, err)
		}
	}

	// Intentos de modificar lo ajeno, con la cuenta 1 en la sesión.
	updates := []struct {
		what      string
		statement string
		argument  string
	}{
		{"cambiar un registro", "UPDATE facts.records SET version = 999 WHERE account_id = $1", second.AccountID},
		{"renombrar una sucursal", "UPDATE core.branches SET name = 'Robada' WHERE id = $1", second.BranchID},
		{"cerrar una vinculación", "UPDATE core.links SET unlinked_at = now(), unlink_reason = 'by_admin' WHERE branch_id = $1", second.BranchID},
		{"atender una alerta", "UPDATE ops.alerts SET attended_at = now() WHERE account_id = $1", second.AccountID},
		{"suspender otra cuenta", "UPDATE core.accounts SET status = 'suspended' WHERE id = $1", second.AccountID},
		{"aprobar un reemplazo de otra cuenta", "UPDATE core.link_replacements SET status = 'approved', approval_expires_at = now() WHERE account_id = $1", second.AccountID},
		{"resolver una cuarentena", "UPDATE facts.quarantine SET resolved_at = now() WHERE account_id = $1", second.AccountID},
		{"cambiar una licencia guardada", "UPDATE core.licenses SET revision = 999 WHERE account_id = $1", second.AccountID},
		{"mover un flujo", "UPDATE ingest.streams SET last_sequence = 999 WHERE account_id = $1", second.AccountID},
	}
	for _, attempt := range updates {
		err := db.InAccount(ctx, app, first.AccountID, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, attempt.statement, attempt.argument)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				t.Errorf("%s de otra cuenta modificó %d renglones", attempt.what, tag.RowsAffected())
			}
			return nil
		})
		if err != nil {
			t.Errorf("%s: %v", attempt.what, err)
		}
	}

	// Escribir un renglón a nombre de otra cuenta, o pasarle uno propio, lo impide la política.
	forbidden := []struct {
		what      string
		statement string
		arguments []any
	}{
		{
			"insertar un registro a nombre de otra cuenta",
			`INSERT INTO facts.records (account_id, branch_id, type, record_id, version, deleted, data, content_sha256,
			                            known_type, first_epoch_id, last_epoch_id, batch_id, first_seen_at, updated_at)
			 SELECT $1::uuid, $2::uuid, 'roles', 'intruso', 1, false, '{}'::jsonb, 'x', true, e.id, e.id,
			        'bbbbbbbb-0000-4000-8000-000000000009'::uuid, now(), now()
			 FROM ingest.epochs e LIMIT 1`,
			[]any{second.AccountID, second.BranchID},
		},
		{
			"pasar un registro propio a otra cuenta",
			"UPDATE facts.records SET account_id = $1 WHERE account_id = $2",
			[]any{second.AccountID, first.AccountID},
		},
		{
			"levantar una alerta a nombre de otra cuenta",
			`INSERT INTO ops.alerts (id, account_id, type, detail, dedupe_key, occurrences, first_seen_at, last_seen_at)
			 VALUES ('cccccccc-0000-4000-8000-000000000001', $1, 'intruso', '{}', 'intruso', 1, now(), now())`,
			[]any{second.AccountID},
		},
		{
			"escribir en la bitácora de otra cuenta",
			`INSERT INTO ops.audit (id, account_id, actor, action, detail, created_at)
			 VALUES ('cccccccc-0000-4000-8000-000000000002', $1, 'intruso', 'intruso', '{}', now())`,
			[]any{second.AccountID},
		},
		{"borrar registros", "DELETE FROM facts.records", nil},
		{"borrar la bitácora", "DELETE FROM ops.audit", nil},
		{"vaciar una tabla", "TRUNCATE facts.records", nil},
		{"leer la bitácora", "SELECT count(*) FROM ops.audit", nil},
		// Desde la 1.1.0 el usuario de la aplicación puede crear y suspender cuentas (lo usa el
		// panel, D-118), pero solo la cuenta de su sesión: una ajena la impide la política.
		{"crear una cuenta con otro identificador", "INSERT INTO core.accounts (id, name, email, status, created_at) VALUES ('cccccccc-0000-4000-8000-000000000003', 'x', 'x@example.com', 'active', now())", nil},
		{"pasar su cuenta a otro identificador", "UPDATE core.accounts SET id = 'cccccccc-0000-4000-8000-000000000004'", nil},
		{"crear una sucursal en otra cuenta", "INSERT INTO core.branches (id, account_id, name, license_id) VALUES ('cccccccc-0000-4000-8000-000000000005', $1, 'x', 'cccccccc-0000-4000-8000-000000000006')", []any{second.AccountID}},
	}
	for _, attempt := range forbidden {
		err := db.InAccount(ctx, app, first.AccountID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, attempt.statement, attempt.arguments...)
			return err
		})
		var databaseError *pgconn.PgError
		if !errors.As(err, &databaseError) || databaseError.Code != insufficientPrivilege {
			t.Errorf("%s debía fallar con «permiso denegado» y dio: %v", attempt.what, err)
		}
	}

	// Apagar la seguridad por renglón en la sesión no deja ver nada: PostgreSQL rechaza la
	// consulta en lugar de saltarse las políticas.
	err := db.InAccount(ctx, app, first.AccountID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL row_security = off"); err != nil {
			return err
		}
		var total int64
		return tx.QueryRow(ctx, "SELECT count(*) FROM facts.records").Scan(&total)
	})
	if err == nil {
		t.Error("con row_security = off la consulta debía fallar")
	}

	// Nada de lo anterior cambió los datos de ninguna de las dos cuentas.
	if intruders := cloud.count("SELECT count(*) FROM facts.records WHERE record_id = 'intruso' OR version = 999"); intruders != 0 {
		t.Errorf("quedaron %d registros alterados por los intentos", intruders)
	}
	if name := cloud.count("SELECT count(*) FROM core.branches WHERE name = 'Robada'"); name != 0 {
		t.Error("la sucursal de la otra cuenta quedó renombrada")
	}
}

// TestSameRecordInTwoAccountsStaysSeparate comprueba, por la API, que dos puntos de venta
// de cuentas distintas que envían registros con el mismo identificador no se pisan: cada
// sucursal conserva el suyo.
func TestSameRecordInTwoAccountsStaysSeparate(t *testing.T) {
	cloud, first, second := twoTenants(t)
	ctx := testContext(t)
	const roleID = "aaaaaaaa-0000-4000-8000-000000000001"

	// La instalación B cambia su registro; el de la cuenta 1 no se entera.
	clientB := cloud.client("installation-fixture-b")
	body := batchBody(t, "bbbbbbbb-0000-4000-8000-000000000003", testEpoch, "live", 2, nil,
		[]map[string]any{roleRecord(roleID, 3, "Solo en la cuenta 2")})
	if _, err := clientB.SendBatch(ctx, body, false); err != nil {
		t.Fatalf("el lote de la instalación B se rechazó: %v", err)
	}

	read := func(branchID string) (version int64, name string) {
		err := cloud.database.Owner.QueryRow(ctx, `
			SELECT version, data->>'name'
			FROM facts.records
			WHERE branch_id = $1 AND type = 'roles' AND record_id = $2`, branchID, roleID).Scan(&version, &name)
		if err != nil {
			t.Fatal(err)
		}
		return version, name
	}
	if version, name := read(first.BranchID); version != 2 || name != "Mesero principal" {
		t.Errorf("el registro de la cuenta 1 cambió: versión %d, nombre %q", version, name)
	}
	if version, name := read(second.BranchID); version != 3 || name != "Solo en la cuenta 2" {
		t.Errorf("el registro de la cuenta 2 quedó en versión %d, nombre %q", version, name)
	}

	// El estado de cada instalación habla solo de su sucursal.
	statusA, err := cloud.client("installation-fixture-a").Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	statusB, err := clientB.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if statusA.Data.Streams.Live.LastSequence != 1 || statusB.Data.Streams.Live.LastSequence != 2 {
		t.Errorf("secuencias live: cuenta 1 = %d (esperado 1), cuenta 2 = %d (esperado 2)",
			statusA.Data.Streams.Live.LastSequence, statusB.Data.Streams.Live.LastSequence)
	}
	if statusA.Link.AccountName == statusB.Link.AccountName {
		t.Error("las dos instalaciones dicen pertenecer a la misma cuenta")
	}
}

// TestLookupFunctionsRevealOnlyTheExactMatch comprueba las dos funciones que la aplicación
// usa antes de saber de qué cuenta es una petición: solo responden por la instalación o la
// clave exacta que se les pregunta.
func TestLookupFunctionsRevealOnlyTheExactMatch(t *testing.T) {
	cloud, first, _ := twoTenants(t)
	ctx := testContext(t)
	app := cloud.database.App
	clientA := cloud.client("installation-fixture-a")

	var accountID string
	err := app.QueryRow(ctx, "SELECT account_id::text FROM core.find_link($1, $2)", clientA.ServerID, clientA.PublicKey).Scan(&accountID)
	if err != nil || accountID != first.AccountID {
		t.Errorf("find_link no encontró la vinculación de la instalación A: cuenta %q, error %v", accountID, err)
	}

	// El server_id de A con otra llave pública no encuentra nada.
	otherKey := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)).Public().(ed25519.PublicKey)
	rows := 0
	err = app.QueryRow(ctx, "SELECT count(*) FROM core.find_link($1, $2)",
		clientA.ServerID, cloudcontract.EncodeBase64URL(otherKey)).Scan(&rows)
	if err != nil || rows != 0 {
		t.Errorf("find_link con otra llave devolvió %d renglones (error %v)", rows, err)
	}

	// Una clave que no existe no encuentra nada, y la función no lista las demás.
	err = app.QueryRow(ctx, "SELECT count(*) FROM core.find_link_code($1)", "0000").Scan(&rows)
	if err != nil || rows != 0 {
		t.Errorf("find_link_code con una clave inexistente devolvió %d renglones (error %v)", rows, err)
	}

	// Fuera de esas dos funciones, la aplicación sin cuenta no ve vinculaciones ni claves.
	for _, table := range []string{"core.links", "core.link_codes"} {
		var visible int64
		if err := app.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&visible); err != nil || visible != 0 {
			t.Errorf("%s: sin cuenta se ven %d renglones (error %v)", table, visible, err)
		}
	}
}

// TestAccountContextDoesNotLeakBetweenTransactions comprueba que la cuenta de la sesión no
// sobrevive a la transacción: la siguiente petición que use la misma conexión no hereda la
// cuenta anterior.
func TestAccountContextDoesNotLeakBetweenTransactions(t *testing.T) {
	cloud, first, _ := twoTenants(t)
	ctx := testContext(t)

	// Una sola conexión, usada dos veces seguidas.
	connection, err := cloud.database.App.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Release()

	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.account_id', $1, true)", first.AccountID); err != nil {
		t.Fatal(err)
	}
	var inside int64
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM facts.records").Scan(&inside); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if inside == 0 {
		t.Fatal("dentro de la transacción la cuenta debía ver sus registros")
	}

	var after int64
	if err := connection.QueryRow(context.Background(), "SELECT count(*) FROM facts.records").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != 0 {
		t.Errorf("después de la transacción, la misma conexión todavía ve %d registros", after)
	}
}
