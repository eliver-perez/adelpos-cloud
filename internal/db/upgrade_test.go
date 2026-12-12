package db_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/testdb"
)

// Nombres de las migraciones que recorre la prueba.
const (
	initialMigration = "0001_esquema_inicial.sql"
	legacyMigration  = "0002_historial_reemplazado.sql"
	panelMigration   = "0003_panel_y_conexion_automatica.sql"
	// replacementDataMigration agrega la revisión, el activation_id y la IP a las solicitudes
	// de reemplazo (cierre de la etapa 3).
	replacementDataMigration = "0004_datos_de_las_solicitudes_de_reemplazo.sql"
)

// TestLegacyMigrationOverCandidateOneData aplica la migración 0002 sobre una base que tiene
// datos con la forma de la 1.0.0-rc.1, como la del servidor de prueba al actualizarlo, y
// comprueba que el estado de cada lote del historial anterior quede bien:
//
//   - un lote completo sigue completo y vigente;
//   - un lote completo cuyo renglón guardado ya dice «replaced» queda reemplazado;
//   - un lote que la nube conocía sin tenerlo completo queda anotado, sin completar;
//   - un lote cuyo renglón está borrado queda anotado como reemplazado;
//   - un renglón con un identificador que no es un UUID no detiene la migración.
func TestLegacyMigrationOverCandidateOneData(t *testing.T) {
	database := testdb.Open(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	exec := func(statement string, arguments ...any) {
		t.Helper()
		if _, err := database.Owner.Exec(ctx, statement, arguments...); err != nil {
			t.Fatalf("falló %q: %v", statement, err)
		}
	}

	// La base de pruebas llega con todas las migraciones: se regresa a la primera.
	exec("DROP SCHEMA IF EXISTS core, ingest, facts, ops, panel CASCADE")
	applied, err := db.MigrateUpTo(ctx, database.OwnerURL, database.AppRole, initialMigration)
	if err != nil {
		t.Fatalf("no se pudo aplicar la migración inicial: %v", err)
	}
	if !reflect.DeepEqual(applied, []string{initialMigration}) {
		t.Fatalf("se aplicaron %v, se esperaba solo %s", applied, initialMigration)
	}

	// Una cuenta, una sucursal, su vinculación y una época con la carga inicial cerrada.
	const (
		account = "aaaaaaaa-0000-4000-8000-000000000001"
		branch  = "bbbbbbbb-0000-4000-8000-000000000001"
		link    = "cccccccc-0000-4000-8000-000000000001"
		epoch   = "dddddddd-0000-4000-8000-000000000001"
		batch   = "eeeeeeee-0000-4000-8000-000000000001"

		lotComplete = "1e9ac200-0000-4000-8000-00000000000a"
		lotReplaced = "1e9ac200-0000-4000-8000-00000000000b"
		lotLoading  = "1e9ac200-0000-4000-8000-00000000000c"
		lotDeleted  = "1e9ac200-0000-4000-8000-00000000000d"

		completedAt = "2026-11-10T16:00:00Z"
		seenAt      = "2026-11-12T09:00:00Z"
		updatedAt   = "2026-11-20T17:30:00Z"
	)
	exec("INSERT INTO core.accounts (id, name) VALUES ($1, 'Restaurante de Pruebas')", account)
	exec(`INSERT INTO core.branches (id, account_id, name, license_id)
	      VALUES ($1, $2, 'Centro', '10000000-0000-4000-8000-000000000101')`, branch, account)
	exec(`INSERT INTO core.links (id, account_id, branch_id, server_id, installation_public_key, linked_at)
	      VALUES ($1, $2, $3, '99999999-0000-4000-8000-000000000001', 'llave', $4)`, link, account, branch, completedAt)
	exec(`INSERT INTO ingest.epochs (id, account_id, branch_id, link_id, data_epoch, ordinal, first_seen_at,
	                                 history_complete, history_completed_at)
	      VALUES ($1, $2, $3, $4, 'epoca-1', 1, $5, true, $5)`, epoch, account, branch, link, completedAt)

	// record guarda un renglón de legacy_import_batches como lo dejó la 1.0.0-rc.1.
	record := func(id string, status string, deleted bool, firstSeen string, updated string) {
		t.Helper()
		exec(`INSERT INTO facts.records (account_id, branch_id, type, record_id, version, deleted, data, content_sha256,
		                                 known_type, first_epoch_id, last_epoch_id, batch_id, first_seen_at, updated_at)
		      VALUES ($1, $2, 'legacy_import_batches', $3, 1, $4, jsonb_build_object('id', $3::text, 'status', $5::text),
		              '', true, $6, $6, $7, $8, $9)`,
			account, branch, id, deleted, status, epoch, batch, firstSeen, updated)
	}
	// complete anota un lote como completo, con la tabla de la 1.0.0-rc.1.
	complete := func(id string) {
		t.Helper()
		exec(`INSERT INTO ingest.legacy_batches (branch_id, legacy_batch_id, account_id, epoch_id, completed_at)
		      VALUES ($1, $2, $3, $4, $5)`, branch, id, account, epoch, completedAt)
	}
	record(lotComplete, "completed", false, completedAt, completedAt)
	complete(lotComplete)
	record(lotReplaced, "replaced", false, completedAt, updatedAt)
	complete(lotReplaced)
	record(lotLoading, "completed", false, seenAt, seenAt)
	record(lotDeleted, "completed", true, seenAt, updatedAt)
	record("no-es-un-uuid", "completed", true, seenAt, seenAt)

	// La migración nueva.
	applied, err = db.MigrateUpTo(ctx, database.OwnerURL, database.AppRole, legacyMigration)
	if err != nil {
		t.Fatalf("la migración del historial reemplazado falló sobre datos de la 1.0.0-rc.1: %v", err)
	}
	if !reflect.DeepEqual(applied, []string{legacyMigration}) {
		t.Fatalf("se aplicaron %v, se esperaba solo %s", applied, legacyMigration)
	}

	// lot es el estado de un lote después de migrar.
	type lot struct {
		FirstSeen, Completed, Replaced string
		Reason                         string
		CompletedEpoch, ReplacedEpoch  string
	}
	const none = "-"
	read := func(id string) lot {
		t.Helper()
		var state lot
		err := database.Owner.QueryRow(ctx, `
			SELECT to_char(first_seen_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
			       coalesce(to_char(completed_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '-'),
			       coalesce(to_char(replaced_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '-'),
			       coalesce(replaced_reason, '-'),
			       coalesce(completed_epoch_id::text, '-'),
			       coalesce(replaced_epoch_id::text, '-')
			FROM ingest.legacy_batches
			WHERE branch_id = $1 AND legacy_batch_id = $2`, branch, id).Scan(
			&state.FirstSeen, &state.Completed, &state.Replaced, &state.Reason, &state.CompletedEpoch, &state.ReplacedEpoch)
		if err != nil {
			t.Fatalf("el lote %s no quedó anotado: %v", id, err)
		}
		return state
	}
	cases := []struct {
		what string
		id   string
		want lot
	}{
		{"el lote completo sigue completo y vigente", lotComplete,
			lot{FirstSeen: completedAt, Completed: completedAt, Replaced: none, Reason: none, CompletedEpoch: epoch, ReplacedEpoch: none}},
		{"el lote completo cuyo renglón dice «replaced» queda reemplazado", lotReplaced,
			lot{FirstSeen: completedAt, Completed: completedAt, Replaced: updatedAt, Reason: "replaced_by_pos", CompletedEpoch: epoch, ReplacedEpoch: epoch}},
		{"el lote que no estaba completo queda anotado, sin completar", lotLoading,
			lot{FirstSeen: seenAt, Completed: none, Replaced: none, Reason: none, CompletedEpoch: none, ReplacedEpoch: none}},
		{"el lote borrado queda anotado como reemplazado", lotDeleted,
			lot{FirstSeen: seenAt, Completed: none, Replaced: updatedAt, Reason: "replaced_by_pos", CompletedEpoch: none, ReplacedEpoch: epoch}},
	}
	for _, current := range cases {
		if got := read(current.id); got != current.want {
			t.Errorf("%s:\n  quedó    %+v\n  esperado %+v", current.what, got, current.want)
		}
	}
	var total int64
	if err := database.Owner.QueryRow(ctx, "SELECT count(*) FROM ingest.legacy_batches").Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != int64(len(cases)) {
		t.Errorf("quedaron %d lotes anotados, se esperaban %d: el renglón sin UUID no debía anotarse", total, len(cases))
	}

	// La API necesita cambiar el estado de un lote.
	var canUpdate bool
	err = database.Owner.QueryRow(ctx,
		"SELECT has_table_privilege($1, 'ingest.legacy_batches', 'UPDATE')", database.AppRole).Scan(&canUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if !canUpdate {
		t.Errorf("el usuario de la aplicación (%s) debía poder actualizar ingest.legacy_batches", database.AppRole)
	}

	// La migración 0003 (etapa 3) sobre estos mismos datos, como al actualizar el servidor de
	// prueba de la 1.0.0: la sucursal que ya existía queda con la conexión automática
	// encendida, y quedan el esquema del panel y las solicitudes de reemplazo.
	applied, err = db.MigrateUpTo(ctx, database.OwnerURL, database.AppRole, panelMigration)
	if err != nil {
		t.Fatalf("la migración del panel falló sobre datos de la 1.0.0: %v", err)
	}
	if !reflect.DeepEqual(applied, []string{panelMigration}) {
		t.Fatalf("se aplicaron %v, se esperaba solo %s", applied, panelMigration)
	}
	var autoLink, panelReady, replacementsReady bool
	err = database.Owner.QueryRow(ctx, `
		SELECT (SELECT auto_link FROM core.branches WHERE id = $1),
		       to_regclass('panel.users') IS NOT NULL,
		       to_regclass('core.link_replacements') IS NOT NULL`, branch).Scan(&autoLink, &panelReady, &replacementsReady)
	if err != nil {
		t.Fatal(err)
	}
	if !autoLink || !panelReady || !replacementsReady {
		t.Errorf("después de la 0003: conexión automática=%t, panel=%t, solicitudes de reemplazo=%t; se esperaban las tres",
			autoLink, panelReady, replacementsReady)
	}

	// La migración 0004 (cierre de la etapa 3) con una solicitud de reemplazo de la
	// 1.1.0-rc.2: queda sin revisión, sin activation_id y sin IP (el panel muestra «sin dato»),
	// y la aplicación puede guardar los tres en las nuevas.
	const replacement = "ffffffff-0000-4000-8000-000000000001"
	exec(`INSERT INTO core.link_replacements
		(id, account_id, branch_id, server_id, installation_public_key, app_version, replaced_link_id, status,
		 requested_at, last_requested_at)
		VALUES ($1, $2, $3, '44444444-4444-4444-8444-444444444441', 'QBDclj1ZjqhgQl7bGqAcZppsXkiD6Da4oeGCVepMWYw',
		        '0.20.0', $4, 'pending', now(), now())`, replacement, account, branch, link)
	applied, err = db.Migrate(ctx, database.OwnerURL, database.AppRole)
	if err != nil {
		t.Fatalf("la migración 0004 falló sobre datos de la 1.1.0-rc.2: %v", err)
	}
	if !reflect.DeepEqual(applied, []string{replacementDataMigration}) {
		t.Fatalf("se aplicaron %v, se esperaba solo %s", applied, replacementDataMigration)
	}
	var empty bool
	err = database.Owner.QueryRow(ctx, `
		SELECT license_revision IS NULL AND activation_id IS NULL AND ip IS NULL
		FROM core.link_replacements WHERE id = $1`, replacement).Scan(&empty)
	if err != nil {
		t.Fatal(err)
	}
	if !empty {
		t.Error("la solicitud que ya existía debía quedar sin revisión, sin activation_id y sin IP")
	}
	for _, column := range []string{"license_revision", "activation_id", "ip"} {
		var canWrite bool
		err = database.Owner.QueryRow(ctx,
			"SELECT has_column_privilege($1, 'core.link_replacements', $2, 'INSERT') AND has_column_privilege($1, 'core.link_replacements', $2, 'UPDATE')",
			database.AppRole, column).Scan(&canWrite)
		if err != nil {
			t.Fatal(err)
		}
		if !canWrite {
			t.Errorf("el usuario de la aplicación debía poder guardar core.link_replacements.%s", column)
		}
	}
}
