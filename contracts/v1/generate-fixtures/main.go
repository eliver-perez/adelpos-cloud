// El programa generate-fixtures escribe contracts/v1/fixtures/vectors.json: los casos de
// prueba del contrato, cada uno con su resultado esperado.
//
// Es determinista: no usa el azar ni la hora actual, así que ejecutarlo dos veces da
// exactamente el mismo archivo. Las identidades y las licencias vienen de los archivos de
// prueba del contrato de licencias v1.1.1.
//
// Uso, desde esta carpeta:
//
//	go run .
//	go run . -out ../fixtures/vectors.json -license-fixtures <ruta a vectors.json de licencias>
package main

import (
	"flag"
	"fmt"
	"os"

	cloudcontract "adelpos.example/cloud-contract"
)

// Rutas por omisión, relativas a esta carpeta dentro del repositorio de ADEL POS Cloud.
const (
	defaultOutput          = "../fixtures/vectors.json"
	defaultLicenseFixtures = "../../../third_party/adelpos-license-contract-v1.1.1/contracts/v1/fixtures/vectors.json"
)

// licenseContractSHA256 es el SHA-256 del documento del contrato de licencias v1.1.1.
const licenseContractSHA256 = "4c9ca4f6fea4e35c2c09549d6772a9c3e807aa8a778e47a921faeedad4459ef0"

// main lee los archivos de prueba de licencias, arma las secciones y escribe el archivo.
func main() {
	output := flag.String("out", defaultOutput, "archivo de salida")
	licensePath := flag.String("license-fixtures", defaultLicenseFixtures,
		"vectors.json del contrato de licencias v1.1.1")
	flag.Parse()

	fixtures, err := loadLicenseFixtures(*licensePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	document := build(fixtures)
	if err := os.WriteFile(*output, encodeJSON(document), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Println("escrito:", *output)
}

// usedLicenses son las licencias de prueba que usan los vectores, en el orden en que se listan.
var usedLicenses = []string{
	"cloud-by-plan",
	"cloud-closing-deactivated",
	"without-features",
	"self-service-transfer-before",
	"self-service-transfer-closing",
	"self-service-transfer-new",
}

// build arma el documento completo.
func build(fixtures *licenseFixtures) object {
	var installations []any
	for _, name := range []string{installationA, installationB} {
		current := fixtures.Installations[name]
		installations = append(installations, object{
			{"name", current.Name}, {"server_id", current.ServerID},
			{"seed_hex", current.SeedHex}, {"public_key", current.PublicKey},
		})
	}
	var keys []any
	for _, key := range fixtures.Keys {
		keys = append(keys, object{{"kid", key.Kid}, {"environment", key.Environment}, {"public_key", key.PublicKey}})
	}
	var licenses []any
	for _, name := range usedLicenses {
		current := fixtures.license(name)
		licenses = append(licenses, object{
			{"name", current.Name}, {"installation", current.Installation},
			{"license_id", current.LicenseID}, {"license_revision", current.Revision},
			{"sha256", current.SHA256}, {"jws", current.JWS},
		})
	}

	return object{
		{"fixture_version", cloudcontract.ContractVersion},
		{"contract", "Contrato v1 entre AD-EL POS y ADEL POS Cloud (versión " + cloudcontract.ContractVersion + ")"},
		{"warning", "Archivo generado por contracts/v1/generate-fixtures: no lo edites a mano. Las semillas y las llaves son públicas y solo sirven para pruebas."},
		{"environment", vectorEnvironment},
		{"host", vectorHost},
		{"license_contract", object{
			{"version", "1.1.1"},
			{"sha256", licenseContractSHA256},
			{"note", "Las instalaciones, las llaves de firma y las licencias vienen de los archivos de prueba del contrato de licencias."},
		}},
		{"trusted_keys", object{
			{"note", "La exportación de llaves públicas en la que confía la nube de estos casos (formato de INTEGRACION_CLOUD.md, sección 2)."},
			{"environment", vectorEnvironment},
			{"keys", keys},
		}},
		{"installations", installations},
		{"licenses", licenses},
		{"link_code_normalization", linkCodeCases()},
		{"link_proofs", linkProofCases(fixtures)},
		{"auto_link_proofs", autoLinkProofCases(fixtures)},
		{"request_signatures", requestSignatureCases(fixtures)},
		{"signature_negative", signatureNegativeCases(fixtures)},
		{"decimal_cases", decimalCases()},
		{"batch_envelopes", envelopeCases()},
		{"record_cases", recordCases()},
		{"scenario_format", scenarioFormat()},
		{"sequence_scenarios", sequenceScenarios(fixtures)},
		{"version_scenarios", versionScenarios(fixtures)},
		{"epoch_scenarios", epochScenarios(fixtures)},
		{"checkpoint_scenarios", checkpointScenarios(fixtures)},
		{"link_scenarios", linkScenarios(fixtures)},
		{"clock_cases", clockCases()},
	}
}

// scenarioFormat explica, dentro del propio archivo, cómo se leen los escenarios.
func scenarioFormat() object {
	return object{
		{"note", "Cómo se ejecutan las secciones sequence_scenarios, version_scenarios, epoch_scenarios, checkpoint_scenarios y link_scenarios. Cada escenario empieza con una nube vacía."},
		{"setup", object{
			{"accounts", "Cuentas que crea el administrador."},
			{"branches", "Sucursales, cada una con el license_id que registró el propietario."},
			{"link_codes", "Claves de conexión generadas a la hora start_time. Vencen 24 horas después."},
			{"links", "Vinculaciones que se hacen a la hora start_time con POST /links y deben responder 200."},
		}},
		{"step", object{
			{"time", "La hora de la nube durante el paso."},
			{"pos_time", "La hora del punto de venta que se firma. Si no viene, es igual a time."},
			{"installation", "La instalación que hace la petición: se firma con su semilla pública."},
			{"action", "batch (POST /batches), status (GET /status), license (PUT /license), link (POST /links), unlink (POST /unlink) o admin (un comando de administración)."},
			{"challenge", "Antes de cada petición se pide un desafío nuevo con POST /challenges. Si esa petición falla, su respuesta es la respuesta del paso."},
		}},
		{"expect", object{
			{"status", "Estado HTTP."},
			{"error_code", "El código de error, o null si la respuesta es 200."},
			{"response", "Comparación parcial: la respuesta debe traer estas claves con estos valores, y puede traer más. Las listas se comparan completas."},
			{"alerts", "Cuántas alertas de cada tipo existen en la nube después del paso. Es interno de la nube: sirve para sus propias pruebas."},
			{"records", "Registros guardados después del paso: versión, borrado, marca «ya no está en el punto de venta» y contenido parcial."},
			{"quarantine", "Registros en cuarentena sin resolver después del paso."},
			{"active_links", "Por sucursal, la instalación con la vinculación activa (null si ninguna)."},
			{"link_count", "Total de vinculaciones, activas y cerradas."},
		}},
	}
}
