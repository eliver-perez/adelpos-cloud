// Package config lee la configuración del servicio desde variables de entorno y aplica las
// comprobaciones de arranque: el servicio se niega a iniciar con una configuración insegura.
//
// Las variables están documentadas en deploy/config/test.env.example.
package config

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	// La base de zonas horarias va dentro del programa: así la zona del panel funciona aunque
	// el sistema no tenga la suya instalada.
	_ "time/tzdata"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/licensing"
)

// Config es la configuración del servicio.
type Config struct {
	// Environment es el entorno de firma: «test» o «production». Entra en cada mensaje
	// firmado, y decide en qué llaves de licencias se confía.
	Environment string
	// PublicHost es el nombre con el que los puntos de venta llaman a la nube, por ejemplo
	// «cloud.sicrat.com» o «localhost:8710». Entra en cada mensaje firmado.
	PublicHost string
	// Listen es la dirección local donde escucha la API. Siempre en la propia máquina:
	// el tráfico de internet llega por Nginx.
	Listen string
	// DatabaseURL es la conexión del usuario de la aplicación (sin permisos de dueño).
	DatabaseURL string
	// DatabaseOwnerURL es la conexión del usuario dueño: migraciones, administración y
	// mantenimiento. La API no la usa.
	DatabaseOwnerURL string
	// LicenseKeysFile es la exportación de llaves públicas del servidor de licencias.
	LicenseKeysFile string
	// TrustedProxies son las direcciones desde las que se acepta el encabezado
	// X-Forwarded-For. Normalmente solo 127.0.0.1 (Nginx en la misma máquina).
	TrustedProxies []netip.Prefix
	// LinkCodeTTL es cuánto dura una clave de conexión sin usarse.
	LinkCodeTTL time.Duration
	// ClockWarning es la diferencia de hora a partir de la cual se avisa al punto de venta.
	ClockWarning time.Duration
	// RelinkMinInterval es el tiempo mínimo entre dos vinculaciones de una sucursal.
	// Cero lo apaga. Reservado: en esta etapa no se aplica.
	RelinkMinInterval time.Duration
	// RawBatchRetention es cuánto se conserva el cuerpo original de cada lote.
	RawBatchRetention time.Duration
	// PanelListen es la dirección local donde escucha el panel de administración (D-116).
	// Siempre en la propia máquina y distinta de Listen.
	PanelListen string
	// PanelTimezone es la zona horaria en la que el panel muestra sus horas.
	PanelTimezone *time.Location
	// PanelStaleAfter es el tiempo sin comunicación a partir del cual una sucursal queda
	// «Sin contacto» en el panel.
	PanelStaleAfter time.Duration
	// ReplacementApprovalTTL es cuánto vale la aprobación de un reemplazo de computadora en
	// la conexión automática (D-128).
	ReplacementApprovalTTL time.Duration
}

// Valores por omisión de las variables opcionales.
const (
	defaultListen               = "127.0.0.1:8710"
	defaultLinkCodeTTLHours     = 24
	defaultClockWarningHours    = 24
	defaultRelinkIntervalHours  = 0
	defaultRawBatchRetentionDay = 30
	defaultPanelListen          = "127.0.0.1:8711"
	defaultPanelTimezone        = "America/Monterrey"
	defaultPanelStaleHours      = 24
	defaultReplacementDays      = 7
)

// publicHostPattern es la forma admitida de ADELCLOUD_PUBLIC_HOST: un nombre o una IPv4, en
// minúsculas, con un puerto opcional. Sin esquema, sin ruta y sin espacios.
var publicHostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?(:[0-9]{1,5})?$`)

// Load lee la configuración. getenv es os.Getenv en el programa y una función propia en las
// pruebas. No comprueba qué conexiones hacen falta: eso depende del subcomando (RequireAPI,
// RequireOwner).
func Load(getenv func(string) string) (*Config, error) {
	config := &Config{
		Environment:      strings.TrimSpace(getenv("ADELCLOUD_ENVIRONMENT")),
		PublicHost:       strings.ToLower(strings.TrimSpace(getenv("ADELCLOUD_PUBLIC_HOST"))),
		Listen:           strings.TrimSpace(getenv("ADELCLOUD_LISTEN")),
		DatabaseURL:      strings.TrimSpace(getenv("ADELCLOUD_DATABASE_URL")),
		DatabaseOwnerURL: strings.TrimSpace(getenv("ADELCLOUD_DATABASE_OWNER_URL")),
		LicenseKeysFile:  strings.TrimSpace(getenv("ADELCLOUD_LICENSE_KEYS_FILE")),
	}

	if config.Environment != cloudcontract.EnvironmentTest && config.Environment != cloudcontract.EnvironmentProduction {
		return nil, fmt.Errorf("ADELCLOUD_ENVIRONMENT debe ser «test» o «production», y vale %q", config.Environment)
	}
	if !publicHostPattern.MatchString(config.PublicHost) {
		return nil, fmt.Errorf("ADELCLOUD_PUBLIC_HOST debe ser un nombre de host con puerto opcional (por ejemplo cloud.sicrat.com), y vale %q", config.PublicHost)
	}

	if config.Listen == "" {
		config.Listen = defaultListen
	}
	if err := checkListen("ADELCLOUD_LISTEN", config.Listen); err != nil {
		return nil, err
	}
	config.PanelListen = strings.TrimSpace(getenv("ADELCLOUD_PANEL_LISTEN"))
	if config.PanelListen == "" {
		config.PanelListen = defaultPanelListen
	}
	if err := checkListen("ADELCLOUD_PANEL_LISTEN", config.PanelListen); err != nil {
		return nil, err
	}
	if config.PanelListen == config.Listen {
		return nil, fmt.Errorf("ADELCLOUD_PANEL_LISTEN debe ser distinta de ADELCLOUD_LISTEN: el panel y la API escuchan cada uno en la suya (%s)", config.Listen)
	}
	timezone := strings.TrimSpace(getenv("ADELCLOUD_PANEL_TIMEZONE"))
	if timezone == "" {
		timezone = defaultPanelTimezone
	}
	location, err := time.LoadLocation(timezone)
	if err != nil || timezone == "Local" {
		return nil, fmt.Errorf("ADELCLOUD_PANEL_TIMEZONE debe ser una zona horaria como America/Monterrey, y vale %q", timezone)
	}
	config.PanelTimezone = location

	proxies, err := parseProxies(getenv("ADELCLOUD_TRUSTED_PROXIES"))
	if err != nil {
		return nil, err
	}
	config.TrustedProxies = proxies

	linkCodeHours, err := positiveNumber(getenv, "ADELCLOUD_LINK_CODE_TTL_HOURS", defaultLinkCodeTTLHours, 1, 24*30)
	if err != nil {
		return nil, err
	}
	clockHours, err := positiveNumber(getenv, "ADELCLOUD_CLOCK_WARNING_HOURS", defaultClockWarningHours, 1, 24*365)
	if err != nil {
		return nil, err
	}
	relinkHours, err := positiveNumber(getenv, "ADELCLOUD_RELINK_MIN_INTERVAL_HOURS", defaultRelinkIntervalHours, 0, 24*365)
	if err != nil {
		return nil, err
	}
	retentionDays, err := positiveNumber(getenv, "ADELCLOUD_RAW_BATCH_RETENTION_DAYS", defaultRawBatchRetentionDay, 1, 3650)
	if err != nil {
		return nil, err
	}
	staleHours, err := positiveNumber(getenv, "ADELCLOUD_PANEL_STALE_HOURS", defaultPanelStaleHours, 1, 24*30)
	if err != nil {
		return nil, err
	}
	replacementDays, err := positiveNumber(getenv, "ADELCLOUD_REPLACEMENT_APPROVAL_DAYS", defaultReplacementDays, 1, 90)
	if err != nil {
		return nil, err
	}
	config.PanelStaleAfter = time.Duration(staleHours) * time.Hour
	config.ReplacementApprovalTTL = time.Duration(replacementDays) * 24 * time.Hour
	config.LinkCodeTTL = time.Duration(linkCodeHours) * time.Hour
	config.ClockWarning = time.Duration(clockHours) * time.Hour
	config.RelinkMinInterval = time.Duration(relinkHours) * time.Hour
	config.RawBatchRetention = time.Duration(retentionDays) * 24 * time.Hour
	return config, nil
}

// RequireAPI comprueba lo que necesita «adelcloud api»: la conexión de la aplicación y el
// archivo de llaves.
func (config *Config) RequireAPI() error {
	if config.DatabaseURL == "" {
		return errors.New("falta ADELCLOUD_DATABASE_URL (la conexión del usuario de la aplicación)")
	}
	if config.LicenseKeysFile == "" {
		return errors.New("falta ADELCLOUD_LICENSE_KEYS_FILE (las llaves públicas del servidor de licencias)")
	}
	return nil
}

// RequirePanel comprueba lo que necesita «adelcloud panel»: lo mismo que la API, porque el
// panel trabaja con el usuario de la aplicación (D-118) y muestra el estado de «cloud».
func (config *Config) RequirePanel() error {
	return config.RequireAPI()
}

// RequireOwner comprueba lo que necesitan las migraciones, la administración y el
// mantenimiento: la conexión del usuario dueño.
func (config *Config) RequireOwner() error {
	if config.DatabaseOwnerURL == "" {
		return errors.New("falta ADELCLOUD_DATABASE_OWNER_URL (la conexión del usuario dueño de la base)")
	}
	return nil
}

// ClockWarningSeconds es el umbral del aviso de hora, en segundos.
func (config *Config) ClockWarningSeconds() int64 {
	return int64(config.ClockWarning / time.Second)
}

// IsLocalHost dice si el nombre público es de la propia máquina: «localhost» o «127.0.0.1»,
// con o sin puerto. Solo una nube local puede confiar en las llaves de los archivos de prueba.
func IsLocalHost(publicHost string) bool {
	host := publicHost
	if separator := strings.LastIndexByte(host, ':'); separator >= 0 {
		host = host[:separator]
	}
	return host == "localhost" || host == "127.0.0.1"
}

// LoadKeys lee el archivo de llaves públicas y aplica las tres reglas de arranque:
//
//  1. el entorno del archivo debe ser el del servicio;
//  2. en producción no puede haber ninguna llave de los archivos de prueba;
//  3. fuera de la propia máquina tampoco. Así la nube de cloud.sicrat.com solo confía en las
//     llaves «test» reales del servidor de licencias.
//
// Las llaves de los archivos de prueba tienen su parte privada publicada: quien confía en
// ellas acepta licencias firmadas por cualquiera.
func (config *Config) LoadKeys() (map[string]ed25519.PublicKey, error) {
	export, err := licensing.LoadKeyExport(config.LicenseKeysFile)
	if err != nil {
		return nil, err
	}
	if err := config.CheckKeys(export); err != nil {
		return nil, err
	}
	return export.Keys, nil
}

// CheckKeys aplica las reglas de arranque a una exportación de llaves ya leída.
func (config *Config) CheckKeys(export *licensing.KeyExport) error {
	if export.Environment != config.Environment {
		return fmt.Errorf("el archivo de llaves es del entorno %q y el servicio es del entorno %q: no se inicia",
			export.Environment, config.Environment)
	}
	fixtures := export.FixtureKeysIn()
	if len(fixtures) == 0 {
		return nil
	}
	sort.Strings(fixtures)
	names := strings.Join(fixtures, ", ")
	if config.Environment == cloudcontract.EnvironmentProduction {
		return fmt.Errorf("el archivo de llaves trae llaves de los archivos de prueba (%s) y el entorno es «production»: no se inicia", names)
	}
	if !IsLocalHost(config.PublicHost) {
		return fmt.Errorf("el archivo de llaves trae llaves de los archivos de prueba (%s) y el host público es %q: "+
			"esas llaves solo se admiten en una nube local (localhost o 127.0.0.1). No se inicia", names, config.PublicHost)
	}
	return nil
}

// checkListen exige que la API (o el panel) escuche en la propia máquina. El servicio no
// cifra el tráfico: quien lo expone a internet es Nginx, con HTTPS. name es la variable, para
// el mensaje.
func checkListen(name string, listen string) error {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return fmt.Errorf("%s debe tener la forma 127.0.0.1:8710, y vale %q", name, listen)
	}
	if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return fmt.Errorf("%s tiene un puerto inválido: %q", name, port)
	}
	address, err := netip.ParseAddr(host)
	if err != nil || !address.IsLoopback() {
		return fmt.Errorf("%s debe ser una dirección de la propia máquina (127.0.0.1), y vale %q", name, host)
	}
	return nil
}

// parseProxies lee ADELCLOUD_TRUSTED_PROXIES: direcciones o rangos separados por comas.
func parseProxies(value string) ([]netip.Prefix, error) {
	var proxies []netip.Prefix
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(part); err == nil {
			proxies = append(proxies, prefix.Masked())
			continue
		}
		address, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("ADELCLOUD_TRUSTED_PROXIES trae una dirección inválida: %q", part)
		}
		proxies = append(proxies, netip.PrefixFrom(address, address.BitLen()))
	}
	return proxies, nil
}

// positiveNumber lee una variable numérica entera, con su valor por omisión y sus límites.
func positiveNumber(getenv func(string) string, name string, fallback int, minimum int, maximum int) (int, error) {
	text := strings.TrimSpace(getenv(name))
	if text == "" {
		return fallback, nil
	}
	number, err := strconv.Atoi(text)
	if err != nil || number < minimum || number > maximum {
		return 0, fmt.Errorf("%s debe ser un número entero entre %d y %d, y vale %q", name, minimum, maximum, text)
	}
	return number, nil
}
