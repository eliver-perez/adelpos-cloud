// Package testdb prepara la base de datos de las pruebas de integración.
//
// Usa la base «adelcloud_test» del clúster local (scripts/dev-db.sh). Las cadenas de conexión
// salen de ADELCLOUD_TEST_DATABASE_URL y ADELCLOUD_TEST_DATABASE_OWNER_URL o, si no están,
// del archivo .local/dev-db.env que deja ese script.
//
// «go test ./...» corre varios paquetes a la vez y todos usan la misma base, así que cada
// paquete toma un candado de PostgreSQL mientras corre: los demás esperan su turno. Con el
// candado tomado, borra los esquemas y aplica las migraciones desde cero.
//
// Si el clúster local no está disponible, las pruebas se saltan con un aviso. Con
// ADELCLOUD_REQUIRE_DB=1 fallan en lugar de saltarse: así se corre antes de dar por terminada
// una etapa.
package testdb

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eliver-perez/adelpos-cloud/internal/db"
)

// testLock es el número del candado consultivo que serializa los paquetes de prueba.
const testLock int64 = 7107100002

// Database es la base de pruebas ya migrada.
type Database struct {
	// OwnerURL y AppURL son las cadenas de conexión del usuario dueño y del de la aplicación.
	OwnerURL string
	AppURL   string
	// Owner y App son los grupos de conexiones de cada usuario.
	Owner *pgxpool.Pool
	App   *pgxpool.Pool
	// AppRole es el nombre del usuario de la aplicación.
	AppRole string

	lock *pgx.Conn
}

var (
	once       sync.Once
	shared     *Database
	sharedErr  error
	unavailble string
)

// Open devuelve la base de pruebas del paquete, preparándola en la primera llamada. Si el
// clúster local no está disponible, salta la prueba (o la hace fallar, con
// ADELCLOUD_REQUIRE_DB=1).
func Open(t testing.TB) *Database {
	t.Helper()
	once.Do(prepare)
	if sharedErr != nil {
		t.Fatalf("no se pudo preparar la base de pruebas: %v", sharedErr)
	}
	if shared == nil {
		message := unavailble + " Arranca el clúster local con: scripts/dev-db.sh start"
		if os.Getenv("ADELCLOUD_REQUIRE_DB") == "1" {
			t.Fatal(message)
		}
		t.Skip(message)
	}
	return shared
}

// Main corre las pruebas de un paquete y, al terminar, cierra la base de pruebas y suelta el
// candado. Se usa desde TestMain: os.Exit(testdb.Main(m)).
func Main(m *testing.M) int {
	code := m.Run()
	if shared != nil {
		shared.Owner.Close()
		shared.App.Close()
		_ = shared.lock.Close(context.Background())
	}
	return code
}

// Reset deja la base vacía, con el esquema intacto. Cada prueba empieza con una nube vacía.
func (database *Database) Reset(t testing.TB) {
	t.Helper()
	const statement = `
		TRUNCATE core.accounts, core.branches, core.link_codes, core.challenges, core.links, core.licenses,
		         core.link_replacements,
		         ingest.epochs, ingest.streams, ingest.batches, ingest.legacy_batches,
		         facts.records, facts.quarantine, facts.checkpoints,
		         ops.alerts, ops.audit,
		         panel.users, panel.backup_codes, panel.sessions, panel.devices, panel.audit, panel.alerts`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := database.Owner.Exec(ctx, statement); err != nil {
		t.Fatalf("no se pudo vaciar la base de pruebas: %v", err)
	}
}

// prepare conecta, toma el candado, borra los esquemas y aplica las migraciones.
func prepare() {
	ownerURL, appURL, found := urls()
	if !found {
		unavailble = "No hay cadenas de conexión para la base de pruebas."
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	connectContext, cancelConnect := context.WithTimeout(ctx, 5*time.Second)
	defer cancelConnect()
	lock, err := pgx.Connect(connectContext, ownerURL)
	if err != nil {
		unavailble = "El clúster local de PostgreSQL no responde."
		return
	}
	// El candado dura lo que dura esta conexión: hasta que termina el paquete de pruebas.
	if _, err := lock.Exec(ctx, "SELECT pg_advisory_lock($1)", testLock); err != nil {
		sharedErr = fmt.Errorf("no se pudo tomar el candado de pruebas: %w", err)
		return
	}
	if _, err := lock.Exec(ctx, "DROP SCHEMA IF EXISTS core, ingest, facts, ops, panel CASCADE"); err != nil {
		sharedErr = fmt.Errorf("no se pudieron borrar los esquemas: %w", err)
		return
	}
	appRole, err := db.RoleFromURL(appURL)
	if err != nil {
		sharedErr = err
		return
	}
	if _, err := db.Migrate(ctx, ownerURL, appRole); err != nil {
		sharedErr = err
		return
	}
	owner, err := db.Open(ctx, ownerURL)
	if err != nil {
		sharedErr = err
		return
	}
	app, err := db.Open(ctx, appURL)
	if err != nil {
		sharedErr = err
		return
	}
	shared = &Database{OwnerURL: ownerURL, AppURL: appURL, Owner: owner, App: app, AppRole: appRole, lock: lock}
}

// urls busca las cadenas de conexión: primero en las variables de entorno y después en el
// archivo .local/dev-db.env del repositorio.
func urls() (ownerURL string, appURL string, found bool) {
	ownerURL = os.Getenv("ADELCLOUD_TEST_DATABASE_OWNER_URL")
	appURL = os.Getenv("ADELCLOUD_TEST_DATABASE_URL")
	if ownerURL != "" && appURL != "" {
		return ownerURL, appURL, true
	}
	root, err := RepoRoot()
	if err != nil {
		return "", "", false
	}
	values, err := readEnvFile(filepath.Join(root, ".local", "dev-db.env"))
	if err != nil {
		return "", "", false
	}
	ownerURL = values["ADELCLOUD_TEST_DATABASE_OWNER_URL"]
	appURL = values["ADELCLOUD_TEST_DATABASE_URL"]
	return ownerURL, appURL, ownerURL != "" && appURL != ""
}

// RepoRoot devuelve la carpeta raíz del repositorio: la primera, subiendo desde la carpeta
// actual, que tiene go.mod y la carpeta contracts. Las pruebas corren en la carpeta de su
// paquete y necesitan llegar a contracts/v1/fixtures/vectors.json.
func RepoRoot() (string, error) {
	directory, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		_, modErr := os.Stat(filepath.Join(directory, "go.mod"))
		_, contractsErr := os.Stat(filepath.Join(directory, "contracts", "v1"))
		if modErr == nil && contractsErr == nil {
			return directory, nil
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return "", errors.New("no se encontró la raíz del repositorio")
		}
		directory = parent
	}
}

// readEnvFile lee un archivo de renglones NOMBRE=valor. Ignora los vacíos y los comentarios.
func readEnvFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, found := strings.Cut(line, "=")
		if found {
			values[strings.TrimSpace(name)] = strings.TrimSpace(value)
		}
	}
	return values, scanner.Err()
}
