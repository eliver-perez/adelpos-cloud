package licensing

// Lectura de la exportación de llaves públicas del servidor de licencias. Es propio de
// ADEL POS Cloud (no viene del verificador de referencia).

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// KeyExport es la exportación de llaves públicas de un servidor de licencias, tal como la
// escribe «bin/signing-key.php --action=export» (INTEGRACION_CLOUD.md, sección 2).
type KeyExport struct {
	// Environment es el entorno de firma de todas las llaves: «test» o «production».
	Environment string
	// Keys son las llaves públicas por «kid»: la activa, las preparadas y las anteriores.
	Keys map[string]ed25519.PublicKey
}

// exportFile es la forma del archivo JSON de la exportación.
type exportFile struct {
	Environment string `json:"environment"`
	Keys        []struct {
		Kid         string `json:"kid"`
		Environment string `json:"environment"`
		PublicKey   string `json:"public_key"`
	} `json:"keys"`
}

// LoadKeyExport lee y valida el archivo de llaves públicas.
func LoadKeyExport(path string) (*KeyExport, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el archivo de llaves públicas: %w", err)
	}
	return ParseKeyExport(raw)
}

// ParseKeyExport valida el contenido de una exportación de llaves públicas.
//
// Exige un entorno válido, al menos una llave, que cada llave sea del mismo entorno que el
// archivo, que su «kid» no se repita y que su llave pública sea base64url canónico de 32
// bytes. Una exportación que mezcle entornos se rechaza completa: la nube confía solo en
// las llaves de su propio entorno (contrato de licencias, sección 10.1).
func ParseKeyExport(raw []byte) (*KeyExport, error) {
	var file exportFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, errors.New("el archivo de llaves públicas no es JSON válido")
	}
	if file.Environment != "test" && file.Environment != "production" {
		return nil, fmt.Errorf("el archivo de llaves públicas tiene un entorno desconocido: %q", file.Environment)
	}
	if len(file.Keys) == 0 {
		return nil, errors.New("el archivo de llaves públicas no trae ninguna llave")
	}
	export := &KeyExport{Environment: file.Environment, Keys: map[string]ed25519.PublicKey{}}
	for _, key := range file.Keys {
		if key.Kid == "" {
			return nil, errors.New("el archivo de llaves públicas trae una llave sin «kid»")
		}
		if key.Environment != file.Environment {
			return nil, fmt.Errorf("la llave %q es del entorno %q y el archivo es del entorno %q",
				key.Kid, key.Environment, file.Environment)
		}
		if _, repeated := export.Keys[key.Kid]; repeated {
			return nil, fmt.Errorf("el «kid» %q está repetido en el archivo de llaves públicas", key.Kid)
		}
		public, canonical := decodeBase64URL(key.PublicKey)
		if !canonical || len(public) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("la llave pública de %q no es base64url canónico de 32 bytes", key.Kid)
		}
		export.Keys[key.Kid] = ed25519.PublicKey(public)
	}
	return export, nil
}

// fixtureKeyNames son los nombres de las llaves de firma de los archivos de prueba del
// contrato de licencias (contracts/v1/README.md, «Llaves de prueba»). Sus semillas son
// públicas: cualquiera puede firmar licencias con ellas.
var fixtureKeyNames = []string{
	"adelpos-test-fixture-a",
	"adelpos-test-fixture-b",
	"adelpos-prod-fixture-a",
}

// fixtureSeedPrefix es el texto con el que el contrato de licencias deriva las semillas
// públicas de sus archivos de prueba: sha256(prefijo + nombre).
const fixtureSeedPrefix = "ADELPOS LICENSE PUBLIC TEST ONLY V1 "

// FixtureSeed devuelve la semilla pública de una llave de los archivos de prueba del
// contrato de licencias. Sirve solo para pruebas y para el simulador contra una nube local.
func FixtureSeed(name string) []byte {
	sum := sha256.Sum256([]byte(fixtureSeedPrefix + name))
	return sum[:]
}

// FixtureKeyName dice si una llave pública es una de las llaves de firma de los archivos
// de prueba y, si lo es, devuelve su nombre. Una nube real (que no sea local) nunca debe
// confiar en ellas, porque su llave privada es pública.
func FixtureKeyName(publicKey ed25519.PublicKey) (string, bool) {
	for _, name := range fixtureKeyNames {
		derived := ed25519.NewKeyFromSeed(FixtureSeed(name)).Public().(ed25519.PublicKey)
		if derived.Equal(publicKey) {
			return name, true
		}
	}
	return "", false
}

// FixtureKeysIn devuelve los «kid» de la exportación que corresponden a llaves de los
// archivos de prueba, para que el servicio pueda negarse a arrancar con ellas.
func (export *KeyExport) FixtureKeysIn() []string {
	var found []string
	for kid, publicKey := range export.Keys {
		if _, isFixture := FixtureKeyName(publicKey); isFixture {
			found = append(found, kid)
		}
	}
	return found
}
