package main

// Las identidades y licencias de prueba. Vienen de los archivos de prueba del contrato de
// licencias v1.1.1: así las licencias de esos archivos son válidas para las instalaciones de
// estos vectores. Todas las semillas son públicas y solo sirven para pruebas.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"

	cloudcontract "adelpos.example/cloud-contract"
)

// installation es una instalación de prueba: su par y su llave privada.
type installation struct {
	Name      string `json:"name"`
	ServerID  string `json:"server_id"`
	SeedHex   string `json:"seed_hex"`
	PublicKey string `json:"public_key"`
	private   ed25519.PrivateKey
}

// sign firma un mensaje con la llave de la instalación y devuelve la firma en base64url.
func (current *installation) sign(message []byte) string {
	return cloudcontract.Sign(current.private, message)
}

// signingKey es una llave de firma del servidor de licencias de prueba.
type signingKey struct {
	Name        string `json:"name"`
	Kid         string `json:"kid"`
	Environment string `json:"environment"`
	PublicKey   string `json:"public_key"`
}

// license es una licencia de prueba firmada.
type license struct {
	Name         string
	Installation string
	JWS          string
	SHA256       string
	LicenseID    string
	Revision     int
}

// licenseProof es una prueba de posesión del contrato de licencias («ADELPOS-LIC-V1»).
type licenseProof struct {
	Installation string `json:"installation"`
	ChallengeID  string `json:"challenge_id"`
	Nonce        string `json:"nonce"`
	Message      string `json:"message"`
	Proof        string `json:"proof"`
}

// licenseFixtures es lo que estos vectores toman de los archivos de prueba de licencias.
type licenseFixtures struct {
	Installations map[string]*installation
	Keys          []signingKey
	Licenses      map[string]*license
	Proofs        []licenseProof
}

// licenseEntry es la forma de una licencia en los archivos de prueba de licencias.
type licenseEntry struct {
	Name         string `json:"name"`
	Installation string `json:"installation"`
	JWS          string `json:"jws"`
	SHA256       string `json:"sha256"`
	Content      struct {
		LicenseID       string `json:"license_id"`
		LicenseRevision int    `json:"license_revision"`
	} `json:"content"`
}

// loadLicenseFixtures lee los archivos de prueba del contrato de licencias.
func loadLicenseFixtures(path string) (*licenseFixtures, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("no se pudieron leer los archivos de prueba de licencias: %w", err)
	}
	var file struct {
		SigningKeys     []signingKey   `json:"signing_keys"`
		Installations   []installation `json:"installations"`
		Licenses        []licenseEntry `json:"licenses"`
		FeatureLicenses []licenseEntry `json:"feature_licenses"`
		Proofs          []licenseProof `json:"proofs"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("los archivos de prueba de licencias no son JSON válido: %w", err)
	}

	fixtures := &licenseFixtures{
		Installations: map[string]*installation{},
		Licenses:      map[string]*license{},
		Proofs:        file.Proofs,
	}
	for position := range file.Installations {
		current := &file.Installations[position]
		seed, err := hex.DecodeString(current.SeedHex)
		if err != nil || len(seed) != ed25519.SeedSize {
			return nil, fmt.Errorf("la semilla de %s no es válida", current.Name)
		}
		current.private = ed25519.NewKeyFromSeed(seed)
		derived := cloudcontract.EncodeBase64URL(current.private.Public().(ed25519.PublicKey))
		if derived != current.PublicKey {
			return nil, fmt.Errorf("la llave pública de %s no corresponde a su semilla", current.Name)
		}
		fixtures.Installations[current.Name] = current
	}
	// La nube de prueba confía solo en las llaves del entorno «test».
	for _, key := range file.SigningKeys {
		if key.Environment == cloudcontract.EnvironmentTest {
			fixtures.Keys = append(fixtures.Keys, key)
		}
	}
	for _, entry := range append(file.Licenses, file.FeatureLicenses...) {
		sum := sha256.Sum256([]byte(entry.JWS))
		if hex.EncodeToString(sum[:]) != entry.SHA256 {
			return nil, fmt.Errorf("el SHA-256 de la licencia %s no coincide", entry.Name)
		}
		fixtures.Licenses[entry.Name] = &license{
			Name:         entry.Name,
			Installation: entry.Installation,
			JWS:          entry.JWS,
			SHA256:       entry.SHA256,
			LicenseID:    entry.Content.LicenseID,
			Revision:     entry.Content.LicenseRevision,
		}
	}
	return fixtures, nil
}

// license devuelve una licencia por su nombre, o se detiene si no existe.
func (fixtures *licenseFixtures) license(name string) *license {
	found := fixtures.Licenses[name]
	if found == nil {
		panic("falta la licencia de prueba " + name)
	}
	return found
}

// fixedBytes devuelve 32 bytes fijos derivados de una etiqueta. Con ellos se arman los
// «nonce» y los UUID de los vectores, para que no dependan del azar.
func fixedBytes(label string) []byte {
	sum := sha256.Sum256([]byte("ADELPOS CLOUD PUBLIC TEST ONLY V1 " + label))
	return sum[:]
}

// fixedNonce devuelve un «nonce» fijo (32 bytes en base64url) para una etiqueta.
func fixedNonce(label string) string {
	return cloudcontract.EncodeBase64URL(fixedBytes("nonce " + label))
}

// fixedUUID devuelve un UUID versión 4 fijo para una etiqueta.
func fixedUUID(label string) string {
	raw := fixedBytes("uuid " + label)[:16]
	raw[6] = raw[6]&0x0f | 0x40 // versión 4
	raw[8] = raw[8]&0x3f | 0x80 // variante RFC 4122
	text := hex.EncodeToString(raw)
	return text[0:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:32]
}
