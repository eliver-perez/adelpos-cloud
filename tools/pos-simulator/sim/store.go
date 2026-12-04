package sim

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	cloudcontract "adelpos.example/cloud-contract"
)

// Nombres de los archivos de la carpeta de una instalación simulada.
const (
	identityFile = "identidad.json"
	licenseFile  = "licencia.lic"
	stateFile    = "estado.json"
	journalFile  = "diario.jsonl.gz"
	batchesDir   = "lotes"
)

// Identity es la identidad de la instalación: el par que la nube conoce y su llave privada.
type Identity struct {
	// ServerID es el UUID versión 4 de la instalación.
	ServerID string `json:"server_id"`
	// PublicKey es la llave pública Ed25519, en base64url sin relleno.
	PublicKey string `json:"installation_public_key"`
	// Seed es la semilla de la llave privada, en base64url. Nunca sale de la carpeta.
	Seed string `json:"private_seed"`
	// Fixture es el nombre de la identidad de prueba, si se creó con «identidad fixture».
	Fixture string `json:"fixture,omitempty"`
}

// privateKey devuelve la llave privada de la instalación.
func (identity *Identity) privateKey() (ed25519.PrivateKey, error) {
	seed, ok := cloudcontract.DecodeBase64URL(identity.Seed)
	if !ok || len(seed) != ed25519.SeedSize {
		return nil, errors.New("la llave privada de identidad.json no es válida")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// State es el estado de la instalación simulada que no es la base: a qué nube está
// conectada y qué le ha enviado.
type State struct {
	// URL es la dirección de la nube, sin la ruta de la API: «https://cloud.sicrat.com».
	URL string `json:"url"`
	// Environment es el entorno de la nube: «test» o «production».
	Environment string `json:"environment"`
	// Linked dice si la instalación está vinculada, y Link con qué sucursal.
	Linked bool                    `json:"linked"`
	Link   *cloudcontract.LinkInfo `json:"link,omitempty"`
	// ClockOffsetSeconds es cuánto se corre la hora del punto de venta (comando «reloj»).
	ClockOffsetSeconds int64 `json:"clock_offset_seconds"`
	// Seed es la semilla de los datos inventados.
	Seed uint64 `json:"seed"`
	// SimulatedUntil es la hora de la última operación simulada: la siguiente continúa
	// desde ahí, para que el tiempo de la base nunca retroceda.
	SimulatedUntil string `json:"simulated_until,omitempty"`
	// Epoch es la época de la base de datos: cambia al restaurar un respaldo y al empezar
	// una época nueva a propósito.
	Epoch string `json:"data_epoch"`
	// EpochSeed, DatabaseOID y SystemIdentifier son las tres partes de las que sale la época
	// (ver epochOf): la semilla propia que el punto de venta guarda en su base, el OID de la
	// base y el identificador del clúster de PostgreSQL. Una carpeta de una versión anterior
	// del simulador no las trae: conserva su época, y las recibe cuando necesita otra.
	EpochSeed        string `json:"epoch_seed,omitempty"`
	DatabaseOID      uint32 `json:"database_oid,omitempty"`
	SystemIdentifier uint64 `json:"system_identifier,omitempty"`
	// Legacy describe el historial del sistema anterior, si la base lo tiene.
	Legacy *LegacyState `json:"legacy,omitempty"`
	// History y Live son el avance de los dos flujos en la época vigente.
	History HistoryState `json:"history"`
	Live    LiveState    `json:"live"`
	// Pending son los lotes ya armados que la nube todavía no confirma, en orden de envío.
	Pending []PendingBatch `json:"pending"`
	// LastSent es el archivo del último lote confirmado de cada flujo: lo usan «repetir» y
	// «copia».
	LastSent map[string]string `json:"last_sent"`
}

// HistoryState es el avance de la carga inicial.
type HistoryState struct {
	// Started dice si ya se fijó qué cubre la carga inicial, y Complete si la nube ya la
	// tiene completa.
	Started  bool `json:"started"`
	Complete bool `json:"complete"`
	// StartedAt es la hora en que empezó: es la hora de su corte de control.
	StartedAt string `json:"started_at,omitempty"`
	// Position es la posición del diario que cubre la carga inicial: lo posterior viaja
	// por el flujo «live».
	Position int64 `json:"position"`
	// BatchSize es el máximo de registros por lote con que se empezó.
	BatchSize int `json:"batch_size"`
	// SkipLegacy dice que no se reenvían las filas del historial anterior, porque la nube
	// ya tiene completo ese lote de importación.
	SkipLegacy bool `json:"skip_legacy"`
	// Total y Sent son los registros de la carga inicial: cuántos son y cuántos van en
	// lotes ya armados.
	Total int64 `json:"total_records"`
	Sent  int64 `json:"sent_records"`
	// LastSequence es la última secuencia armada del flujo.
	LastSequence int64 `json:"last_sequence"`
	// Checkpoint es el identificador del corte de control posterior a la carga inicial, una
	// vez que está en el diario para enviarse. Vacío: la época todavía no lo tiene.
	Checkpoint string `json:"checkpoint,omitempty"`
}

// LiveState es el avance del flujo de cambios.
type LiveState struct {
	// Cursor es la última posición del diario ya incluida en un lote armado.
	Cursor int64 `json:"cursor"`
	// LastSequence es la última secuencia armada del flujo.
	LastSequence int64 `json:"last_sequence"`
}

// PendingBatch es un lote armado y guardado que falta confirmar.
type PendingBatch struct {
	Stream   string `json:"stream"`
	Sequence int64  `json:"sequence"`
	BatchID  string `json:"batch_id"`
	// File es el archivo del lote dentro de la carpeta «lotes».
	File string `json:"file"`
	// Records es cuántos registros lleva.
	Records int `json:"records"`
	// Complete marca el último lote de la carga inicial.
	Complete bool `json:"complete,omitempty"`
}

// Folder es la carpeta de una instalación simulada.
type Folder struct {
	path string
}

// openFolder abre la carpeta de una instalación. Con create la crea si no existe.
func openFolder(path string, create bool) (*Folder, error) {
	if strings.TrimSpace(path) == "" {
		return nil, usageError("falta --carpeta: la carpeta de la instalación simulada")
	}
	if create {
		if err := os.MkdirAll(filepath.Join(path, batchesDir), 0o700); err != nil {
			return nil, fmt.Errorf("no se pudo crear la carpeta %s: %w", path, err)
		}
		return &Folder{path: path}, nil
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("la carpeta %s no existe: créala con «identidad crear»", path)
	}
	if err := os.MkdirAll(filepath.Join(path, batchesDir), 0o700); err != nil {
		return nil, fmt.Errorf("no se pudo preparar la carpeta %s: %w", path, err)
	}
	return &Folder{path: path}, nil
}

// file devuelve la ruta de un archivo de la carpeta.
func (folder *Folder) file(name ...string) string {
	return filepath.Join(append([]string{folder.path}, name...)...)
}

// writeFileAtomic escribe un archivo completo o no lo escribe: primero a un archivo temporal
// y después lo renombra. Así un corte de luz no deja un archivo a medias.
func writeFileAtomic(path string, content []byte, mode os.FileMode) error {
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, content, mode); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// exists dice si la carpeta tiene un archivo.
func (folder *Folder) exists(name string) bool {
	_, err := os.Stat(folder.file(name))
	return err == nil
}

// loadIdentity lee la identidad de la instalación.
func (folder *Folder) loadIdentity() (*Identity, error) {
	raw, err := os.ReadFile(folder.file(identityFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("la carpeta %s no tiene identidad: créala con «identidad crear»", folder.path)
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer la identidad: %w", err)
	}
	identity := &Identity{}
	if err := json.Unmarshal(raw, identity); err != nil {
		return nil, fmt.Errorf("identidad.json no se pudo leer: %w", err)
	}
	if !cloudcontract.IsUUIDv4(identity.ServerID) {
		return nil, errors.New("identidad.json no trae un server_id válido")
	}
	if _, err := identity.privateKey(); err != nil {
		return nil, err
	}
	return identity, nil
}

// saveIdentity guarda la identidad. El archivo solo lo puede leer su dueño: trae la llave
// privada.
func (folder *Folder) saveIdentity(identity *Identity) error {
	raw, err := json.MarshalIndent(identity, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(folder.file(identityFile), append(raw, '\n'), 0o600)
}

// loadState lee el estado. Si todavía no existe devuelve uno vacío.
func (folder *Folder) loadState() (*State, error) {
	state := &State{Environment: "test", LastSent: map[string]string{}}
	raw, err := os.ReadFile(folder.file(stateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el estado: %w", err)
	}
	if err := json.Unmarshal(raw, state); err != nil {
		return nil, fmt.Errorf("estado.json no se pudo leer: %w", err)
	}
	if state.LastSent == nil {
		state.LastSent = map[string]string{}
	}
	return state, nil
}

// saveState guarda el estado.
func (folder *Folder) saveState(state *State) error {
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(folder.file(stateFile), append(raw, '\n'), 0o600); err != nil {
		return fmt.Errorf("no se pudo guardar el estado: %w", err)
	}
	return nil
}

// loadLicense lee la licencia vigente (el JWS, sin espacios alrededor).
func (folder *Folder) loadLicense() (string, error) {
	raw, err := os.ReadFile(folder.file(licenseFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("la carpeta %s no tiene licencia: usa «licencia-dev» o «licencia-importar»", folder.path)
	}
	if err != nil {
		return "", fmt.Errorf("no se pudo leer la licencia: %w", err)
	}
	return strings.TrimSpace(string(raw)), nil
}

// saveLicense guarda la licencia vigente.
func (folder *Folder) saveLicense(jws string) error {
	return writeFileAtomic(folder.file(licenseFile), []byte(jws+"\n"), 0o600)
}

// loadBase lee el diario y arma la base. Si todavía no existe devuelve una base vacía.
func (folder *Folder) loadBase() (*Base, error) {
	base := newBase()
	file, err := os.Open(folder.file(journalFile))
	if errors.Is(err, fs.ErrNotExist) {
		return base, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo abrir el diario: %w", err)
	}
	defer file.Close()
	packed, err := gzip.NewReader(bufio.NewReaderSize(file, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("el diario no se pudo leer: %w", err)
	}
	defer packed.Close()

	decoder := json.NewDecoder(bufio.NewReaderSize(packed, 1<<20))
	// Los números se conservan tal como están escritos: así un entero grande no pierde
	// exactitud al pasar por un número de punto flotante.
	decoder.UseNumber()
	for {
		entry := &Entry{}
		err := decoder.Decode(entry)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("el diario tiene una línea que no se pudo leer (posición %d): %w", base.position+1, err)
		}
		base.apply(entry)
	}
	base.dirty = false
	return base, nil
}

// saveBase guarda el diario completo, si cambió.
func (folder *Folder) saveBase(base *Base) error {
	if !base.dirty {
		return nil
	}
	var content bytes.Buffer
	packed, err := gzip.NewWriterLevel(&content, gzip.BestSpeed)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(packed)
	encoder.SetEscapeHTML(false)
	for _, entry := range base.entries {
		if err := encoder.Encode(entry); err != nil {
			return fmt.Errorf("no se pudo escribir el diario: %w", err)
		}
	}
	if err := packed.Close(); err != nil {
		return fmt.Errorf("no se pudo escribir el diario: %w", err)
	}
	if err := writeFileAtomic(folder.file(journalFile), content.Bytes(), 0o600); err != nil {
		return fmt.Errorf("no se pudo guardar el diario: %w", err)
	}
	base.dirty = false
	return nil
}

// writeBatch guarda un lote armado.
func (folder *Folder) writeBatch(name string, body []byte) error {
	if err := writeFileAtomic(folder.file(batchesDir, name), body, 0o600); err != nil {
		return fmt.Errorf("no se pudo guardar el lote %s: %w", name, err)
	}
	return nil
}

// readBatch lee un lote armado.
func (folder *Folder) readBatch(name string) ([]byte, error) {
	body, err := os.ReadFile(folder.file(batchesDir, name))
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el lote %s: %w", name, err)
	}
	return body, nil
}

// removeBatch borra un lote armado. Que ya no exista no es un error.
func (folder *Folder) removeBatch(name string) {
	_ = os.Remove(folder.file(batchesDir, name))
}

// clearBatches borra todos los lotes armados: se usa al cambiar de época o de vinculación,
// cuando ya no sirven.
func (folder *Folder) clearBatches() {
	entries, err := os.ReadDir(folder.file(batchesDir))
	if err != nil {
		return
	}
	for _, entry := range entries {
		_ = os.Remove(folder.file(batchesDir, entry.Name()))
	}
}
