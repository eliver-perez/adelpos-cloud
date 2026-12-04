package sim

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/devlicense"
	"github.com/eliver-perez/adelpos-cloud/internal/licensing"
)

// La identidad de la instalación y su licencia. La identidad es el par (server_id, llave
// pública) que firma tanto las solicitudes de licencia como las peticiones a la nube.

// fixtureServerIDs son las identidades de los archivos de prueba del contrato, con su
// server_id. Su llave privada sale del nombre y es PÚBLICA: solo sirven para pruebas.
var fixtureServerIDs = map[string]string{
	"installation-fixture-a": "22222222-2222-4222-8222-222222222222",
	"installation-fixture-b": "66666666-6666-4666-8666-666666666666",
}

// newIdentity arma una identidad a partir de su server_id y de la semilla de su llave.
func newIdentity(serverID string, seed []byte, fixture string) *Identity {
	publicKey := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	return &Identity{
		ServerID:  serverID,
		PublicKey: cloudcontract.EncodeBase64URL(publicKey),
		Seed:      cloudcontract.EncodeBase64URL(seed),
		Fixture:   fixture,
	}
}

// fixtureIdentity devuelve una identidad de los archivos de prueba, por nombre.
func fixtureIdentity(name string) (*Identity, error) {
	serverID, known := fixtureServerIDs[name]
	if !known {
		return nil, usageError(fmt.Sprintf("No existe la identidad de prueba «%s». Las que hay: installation-fixture-a e installation-fixture-b.", name))
	}
	return newIdentity(serverID, licensing.FixtureSeed(name), name), nil
}

// identityCreate es «identidad crear»: una instalación nueva, con su server_id y su llave.
func identityCreate(_ context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("identidad crear")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	folder, err := openFolder(*flags.folder, true)
	if err != nil {
		return err
	}
	if folder.exists(identityFile) {
		return fmt.Errorf("la carpeta %s ya tiene una identidad, y una instalación no cambia de identidad: usa otra carpeta", folder.path)
	}
	serverID, err := randomUUID(environment.Random)
	if err != nil {
		return err
	}
	seed := make([]byte, ed25519.SeedSize)
	if _, err := io.ReadFull(environment.Random, seed); err != nil {
		return fmt.Errorf("no se pudieron generar números al azar: %w", err)
	}
	identity := newIdentity(serverID, seed, "")
	if err := folder.saveIdentity(identity); err != nil {
		return fmt.Errorf("no se pudo guardar la identidad: %w", err)
	}
	fmt.Fprintln(environment.Stdout, "Identidad creada.")
	writeIdentity(environment.Stdout, folder, identity)
	return nil
}

// identityFixture es «identidad fixture»: usa una identidad de los archivos de prueba.
func identityFixture(_ context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("identidad fixture")
	name := flags.set.String("nombre", "", "nombre de la identidad de prueba")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := flags.require("nombre", *name); err != nil {
		return err
	}
	identity, err := fixtureIdentity(*name)
	if err != nil {
		return err
	}
	folder, err := openFolder(*flags.folder, true)
	if err != nil {
		return err
	}
	if folder.exists(identityFile) {
		current, err := folder.loadIdentity()
		if err != nil {
			return err
		}
		if current.ServerID != identity.ServerID || current.PublicKey != identity.PublicKey {
			return fmt.Errorf("la carpeta %s ya tiene otra identidad, y una instalación no cambia de identidad: usa otra carpeta", folder.path)
		}
		fmt.Fprintln(environment.Stdout, "La carpeta ya tenía esa identidad de prueba.")
		writeIdentity(environment.Stdout, folder, current)
		return nil
	}
	if err := folder.saveIdentity(identity); err != nil {
		return fmt.Errorf("no se pudo guardar la identidad: %w", err)
	}
	fmt.Fprintln(environment.Stdout, "Identidad de prueba guardada. Su llave privada es pública: úsala solo para pruebas.")
	writeIdentity(environment.Stdout, folder, identity)
	return nil
}

// writeIdentity muestra el par de una instalación.
func writeIdentity(out io.Writer, folder *Folder, identity *Identity) {
	fmt.Fprintf(out, "  Carpeta:        %s\n", folder.path)
	fmt.Fprintf(out, "  server_id:      %s\n", identity.ServerID)
	fmt.Fprintf(out, "  Llave pública:  %s\n", identity.PublicKey)
}

// --- La licencia ------------------------------------------------------------------------

// licenseSummary son los campos de una licencia que el simulador muestra o reutiliza.
type licenseSummary struct {
	Environment  string          `json:"environment"`
	LicenseID    string          `json:"license_id"`
	ActivationID string          `json:"activation_id"`
	ServerID     string          `json:"server_id"`
	PublicKey    string          `json:"installation_public_key"`
	Licensee     string          `json:"licensee_name"`
	Status       string          `json:"license_status"`
	Revision     int64           `json:"license_revision"`
	ExpiresAt    string          `json:"expires_at"`
	Features     map[string]bool `json:"features"`
	FeatureTerms map[string]struct {
		Until     string `json:"until"`
		GraceDays int    `json:"grace_days"`
	} `json:"feature_terms"`
}

// readLicense lee el contenido de una licencia (un JWS Compact). NO verifica la firma: eso
// lo hace la nube con las llaves de su entorno, y AD-EL POS con las suyas.
func readLicense(jws string) (*licenseSummary, error) {
	segments := strings.Split(jws, ".")
	if len(segments) != 3 {
		return nil, errors.New("la licencia no tiene la forma de un JWS Compact (tres partes separadas por puntos)")
	}
	content, ok := cloudcontract.DecodeBase64URL(segments[1])
	if !ok {
		return nil, errors.New("el contenido de la licencia no es base64url válido")
	}
	summary := &licenseSummary{}
	if err := json.Unmarshal(content, summary); err != nil {
		return nil, fmt.Errorf("el contenido de la licencia no se pudo leer: %w", err)
	}
	if !cloudcontract.IsUUID(summary.LicenseID) || summary.Revision < 1 {
		return nil, errors.New("la licencia no trae license_id o license_revision válidos")
	}
	return summary, nil
}

// writeLicense muestra los datos de una licencia.
func writeLicense(out io.Writer, summary *licenseSummary) {
	fmt.Fprintf(out, "  license_id:     %s\n", summary.LicenseID)
	fmt.Fprintf(out, "  Revisión:       %d\n", summary.Revision)
	fmt.Fprintf(out, "  Entorno:        %s\n", summary.Environment)
	fmt.Fprintf(out, "  Estado:         %s\n", summary.Status)
	fmt.Fprintf(out, "  Vence:          %s\n", summary.ExpiresAt)
	if summary.Features[licensing.CloudFeature] {
		terms := summary.FeatureTerms[licensing.CloudFeature]
		fmt.Fprintf(out, "  Función cloud:  sí, hasta %s (más %d días de tolerancia)\n", terms.Until, terms.GraceDays)
	} else {
		fmt.Fprintln(out, "  Función cloud:  no")
	}
}

// licenseDev es «licencia-dev»: firma una licencia de desarrollo para esta instalación.
func licenseDev(_ context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("licencia-dev")
	cloudDays := flags.set.Int("cloud-dias", 30, "días de vigencia de la función cloud")
	cloudGrace := flags.set.Int("cloud-gracia", 5, "días de tolerancia de la función cloud")
	withoutCloud := flags.set.Bool("sin-cloud", false, "licencia sin la función cloud")
	licenseID := flags.set.String("licencia", "", "license_id que se usa")
	revision := flags.set.Int64("revision", 0, "número de revisión")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if *cloudGrace < 0 || *cloudGrace > 30 {
		return usageError("--cloud-gracia va de 0 a 30 días.")
	}
	if *licenseID != "" && !cloudcontract.IsUUID(*licenseID) {
		return usageError("--licencia debe ser un UUID.")
	}
	folder, err := openFolder(*flags.folder, false)
	if err != nil {
		return err
	}
	identity, err := folder.loadIdentity()
	if err != nil {
		return err
	}

	// Si la carpeta ya tiene una licencia de esta instalación, la nueva es su revisión
	// siguiente: mismo license_id y misma activación.
	options := devlicense.Options{
		LicenseID: *licenseID, ServerID: identity.ServerID, PublicKey: identity.PublicKey,
		LicenseeName: "Restaurante simulado", Revision: 1,
	}
	if folder.exists(licenseFile) {
		current, err := folder.loadLicense()
		if err != nil {
			return err
		}
		previous, err := readLicense(current)
		if err == nil && previous.ServerID == identity.ServerID && (options.LicenseID == "" || options.LicenseID == previous.LicenseID) {
			options.LicenseID, options.ActivationID, options.Revision = previous.LicenseID, previous.ActivationID, previous.Revision+1
		}
	}
	if options.LicenseID == "" {
		if options.LicenseID, err = randomUUID(environment.Random); err != nil {
			return err
		}
	}
	if options.ActivationID == "" {
		if options.ActivationID, err = randomUUID(environment.Random); err != nil {
			return err
		}
	}
	if *revision > 0 {
		options.Revision = *revision
	}

	// Las fechas son de hoy: la licencia se emitió hace una hora y vence en treinta días, o
	// cuando termine la función «cloud» si eso es después.
	const day = 24 * time.Hour
	now := environment.Now().UTC().Truncate(time.Second)
	options.IssuedAt = now.Add(-time.Hour)
	options.ExpiresAt = now.Add(30 * day)
	options.Cloud = !*withoutCloud
	options.CloudUntil = now.Add(time.Duration(*cloudDays) * day)
	options.CloudGraceDays = *cloudGrace
	if options.Cloud && options.CloudUntil.After(options.ExpiresAt) {
		options.ExpiresAt = options.CloudUntil
	}

	jws, err := devlicense.Sign(options)
	if err != nil {
		return err
	}
	if err := folder.saveLicense(jws); err != nil {
		return fmt.Errorf("no se pudo guardar la licencia: %w", err)
	}
	summary, err := readLicense(jws)
	if err != nil {
		return err
	}
	fmt.Fprintln(environment.Stdout, "Licencia de desarrollo firmada con la llave pública de prueba «"+devlicense.KeyID+"».")
	fmt.Fprintln(environment.Stdout, "Solo la acepta una nube local: una nube publicada la rechaza.")
	writeLicense(environment.Stdout, summary)
	return nil
}

// devKeys es «llaves-dev»: escribe el archivo de llaves públicas con el que una nube local
// acepta las licencias de «licencia-dev». Tiene el formato de la exportación del servidor de
// licencias, que es lo que «adelcloud api» lee de ADELCLOUD_LICENSE_KEYS_FILE.
//
// No trabaja sobre la carpeta de una instalación: el archivo es de la nube, no del punto de
// venta.
func devKeys(_ context.Context, environment *Environment, arguments []string) error {
	flags := newPlainOptions("llaves-dev")
	output := flags.set.String("salida", "", "archivo de salida")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := flags.require("salida", *output); err != nil {
		return err
	}
	// El archivo solo trae llaves públicas: no es secreto y lo puede leer cualquiera.
	if err := writeFileAtomic(*output, devlicense.KeyExportJSON(), 0o644); err != nil {
		return fmt.Errorf("no se pudo guardar el archivo de llaves: %w", err)
	}
	out := environment.Stdout
	fmt.Fprintf(out, "Archivo de llaves públicas de prueba guardado en %s\n", *output)
	fmt.Fprintln(out, "Trae solo la llave «"+devlicense.KeyID+"», cuya parte privada es pública: quien confía en")
	fmt.Fprintln(out, "ella acepta licencias firmadas por cualquiera. Por eso solo arranca con él una nube local")
	fmt.Fprintln(out, "(ADELCLOUD_PUBLIC_HOST con localhost o 127.0.0.1); cualquier otra se niega a iniciar.")
	fmt.Fprintf(out, "  ADELCLOUD_LICENSE_KEYS_FILE=%s\n", *output)
	return nil
}

// licenseRequest es el contenido de una solicitud de licencia sin internet, en el orden en
// que lo escribe AD-EL POS (contrato de licencias, sección 9.1). Todos los campos son texto.
type licenseRequest struct {
	Action       string `json:"action"`
	RequestID    string `json:"request_id"`
	CreatedAt    string `json:"created_at"`
	ProductID    string `json:"product_id"`
	ServerID     string `json:"server_id"`
	PublicKey    string `json:"installation_public_key"`
	AppVersion   string `json:"app_version"`
	LicenseKey   string `json:"license_key,omitempty"`
	LicenseID    string `json:"license_id,omitempty"`
	ActivationID string `json:"activation_id,omitempty"`
}

// licenseRequestPrefix es el prefijo del mensaje que se firma en una solicitud.
const licenseRequestPrefix = "ADELPOS-LICREQ-V1\n"

// buildLicenseRequest arma el archivo «.licreq»: el contenido en base64url y su firma con la
// llave de la instalación, dentro de un sobre JSON.
func buildLicenseRequest(identity *Identity, request licenseRequest) ([]byte, error) {
	privateKey, err := identity.privateKey()
	if err != nil {
		return nil, err
	}
	var content bytes.Buffer
	encoder := json.NewEncoder(&content)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(request); err != nil {
		return nil, fmt.Errorf("no se pudo armar la solicitud: %w", err)
	}
	payload := cloudcontract.EncodeBase64URL(bytes.TrimRight(content.Bytes(), "\n"))
	signature := ed25519.Sign(privateKey, []byte(licenseRequestPrefix+payload))
	envelope := `{"schema_version":"1.0","payload_b64u":"` + payload + `","signature_b64u":"` +
		cloudcontract.EncodeBase64URL(signature) + `"}`
	return []byte(envelope), nil
}

// licenseRequestCommand es «licreq»: genera la solicitud para el servidor de licencias.
func licenseRequestCommand(_ context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("licreq")
	code := flags.set.String("codigo-comercial", "", "código comercial de la licencia")
	action := flags.set.String("accion", "activate", "activate, renew o deactivate")
	output := flags.set.String("salida", "", "archivo de salida")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	folder, err := openFolder(*flags.folder, false)
	if err != nil {
		return err
	}
	identity, err := folder.loadIdentity()
	if err != nil {
		return err
	}
	requestID, err := randomUUID(environment.Random)
	if err != nil {
		return err
	}
	request := licenseRequest{
		Action: *action, RequestID: requestID,
		CreatedAt: environment.Now().UTC().Format("2006-01-02T15:04:05Z"),
		ProductID: "adel_pos", ServerID: identity.ServerID, PublicKey: identity.PublicKey, AppVersion: appVersion,
	}
	switch *action {
	case "activate":
		request.LicenseKey = strings.TrimSpace(*code)
	case "renew", "deactivate":
		if strings.TrimSpace(*code) != "" {
			return usageError("El código comercial solo va en una solicitud «activate».")
		}
		current, err := folder.loadLicense()
		if err != nil {
			return err
		}
		summary, err := readLicense(current)
		if err != nil {
			return err
		}
		request.LicenseID, request.ActivationID = summary.LicenseID, summary.ActivationID
	default:
		return usageError("--accion debe ser activate, renew o deactivate.")
	}
	envelope, err := buildLicenseRequest(identity, request)
	if err != nil {
		return err
	}
	path := *output
	if path == "" {
		path = folder.file("solicitud-" + *action + ".licreq")
	}
	if err := writeFileAtomic(path, envelope, 0o600); err != nil {
		return fmt.Errorf("no se pudo guardar la solicitud: %w", err)
	}
	out := environment.Stdout
	fmt.Fprintf(out, "Solicitud «%s» guardada en %s\n", *action, path)
	fmt.Fprintln(out, "Lo que sigue lo hace el propietario:")
	fmt.Fprintln(out, "  1. Sube el archivo en el panel del servidor de licencias y apruébalo.")
	fmt.Fprintln(out, "  2. Descarga la licencia (.lic) que resulta.")
	fmt.Fprintf(out, "  3. pos-simulator licencia-importar --carpeta %s --archivo <respuesta.lic>\n", folder.path)
	return nil
}

// licenseImport es «licencia-importar»: guarda la licencia que entregó el servidor de
// licencias, después de comprobar que es de esta instalación.
func licenseImport(_ context.Context, environment *Environment, arguments []string) error {
	flags := newOptions("licencia-importar")
	file := flags.set.String("archivo", "", "archivo .lic")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := flags.require("archivo", *file); err != nil {
		return err
	}
	folder, err := openFolder(*flags.folder, false)
	if err != nil {
		return err
	}
	identity, err := folder.loadIdentity()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(*file)
	if err != nil {
		return fmt.Errorf("no se pudo leer %s: %w", *file, err)
	}
	jws := strings.TrimSpace(string(raw))
	summary, err := readLicense(jws)
	if err != nil {
		return err
	}
	if summary.ServerID != identity.ServerID || summary.PublicKey != identity.PublicKey {
		return fmt.Errorf("esa licencia es de otra instalación (server_id %s), no de la de esta carpeta (%s)", summary.ServerID, identity.ServerID)
	}
	// Una instalación nunca regresa a una revisión anterior de la misma licencia.
	if folder.exists(licenseFile) {
		current, err := folder.loadLicense()
		if err != nil {
			return err
		}
		if previous, err := readLicense(current); err == nil && previous.LicenseID == summary.LicenseID && previous.Revision > summary.Revision {
			return fmt.Errorf("la carpeta ya tiene la revisión %d de esa licencia, que es más nueva que la %d del archivo", previous.Revision, summary.Revision)
		}
	}
	if err := folder.saveLicense(jws); err != nil {
		return fmt.Errorf("no se pudo guardar la licencia: %w", err)
	}
	fmt.Fprintln(environment.Stdout, "Licencia guardada. El simulador no verifica su firma: la verifica la nube al vincular.")
	writeLicense(environment.Stdout, summary)
	return nil
}
