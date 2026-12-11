// Command panel-client es un cliente de terminal de la API del panel de administración, para
// la prueba de punta a punta (scripts/e2e-local.sh). Hace lo mismo que el navegador: entra con
// la contraseña y el segundo factor (calcula el código TOTP con el secreto que recibió al
// activarlo), guarda la cookie de sesión y el token contra CSRF en un archivo, y llama a la API.
//
// Uso:
//
//	panel-client entrar --url http://127.0.0.1:8720 --correo admin@example.com --sesion ARCHIVO
//	    (la contraseña llega por la entrada estándar, en un renglón)
//	panel-client llamar --sesion ARCHIVO [--campo RUTA] GET|POST /api/admin/... ['{"json": 1}']
//	panel-client salir  --sesion ARCHIVO
//
// El archivo de sesión guarda la cookie, el token contra CSRF y el secreto del segundo factor:
// es solo para pruebas locales y se escribe con permisos 0600.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/eliver-perez/adelpos-cloud/internal/panelauth"
)

// usage es la ayuda del programa.
const usage = `panel-client: cliente de la API del panel de ADEL POS Cloud, para pruebas locales.

Uso:
  panel-client entrar --url <dirección del panel> --correo <correo> --sesion <archivo>
      Entra al panel. La contraseña llega por la entrada estándar (un renglón). La primera vez
      activa el segundo factor y guarda su secreto en el archivo de sesión; las siguientes
      calcula el código (si el último ya se usó, espera al siguiente, hasta 30 segundos).
  panel-client llamar --sesion <archivo> [--campo <ruta>] GET|POST <ruta de la API> [JSON]
      Llama a la API del panel con la sesión guardada y escribe la respuesta. Con --campo
      escribe solo ese dato («id», «link.server_id», «replacements.0.id»).
  panel-client salir --sesion <archivo>
      Cierra la sesión.
`

// savedSession es lo que guarda el archivo de sesión.
type savedSession struct {
	URL        string            `json:"url"`
	Email      string            `json:"email"`
	Cookies    map[string]string `json:"cookies"`
	CSRFToken  string            `json:"csrf_token"`
	TOTPSecret string            `json:"totp_secret"`
	// LastStep es el último paso de 30 s cuyo código se usó: no sirve dos veces.
	LastStep int64 `json:"last_step"`
}

// main lee el comando y lo ejecuta. Sale con 0 si todo salió bien, 1 si falló y 2 si el
// comando está mal escrito.
func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "entrar":
		err = login(os.Args[2:])
	case "llamar":
		err = call(os.Args[2:])
	case "salir":
		err = logout(os.Args[2:])
	case "ayuda", "-h", "--help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "El comando «%s» no existe.\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}
}

// login entra al panel y guarda la sesión.
func login(arguments []string) error {
	flags := flag.NewFlagSet("entrar", flag.ContinueOnError)
	address := flags.String("url", "", "dirección del panel")
	email := flags.String("correo", "", "correo del usuario del panel")
	path := flags.String("sesion", "", "archivo de sesión")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if *address == "" || *email == "" || *path == "" {
		return errors.New("faltan --url, --correo o --sesion")
	}
	password, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && password == "" {
		return errors.New("no llegó la contraseña por la entrada estándar")
	}
	password = strings.TrimRight(password, "\r\n")

	// Se conserva el secreto del segundo factor de una sesión anterior, si la hay.
	saved, _ := readSession(*path)
	if saved == nil || saved.URL != strings.TrimRight(*address, "/") {
		saved = &savedSession{}
	}
	saved.URL = strings.TrimRight(*address, "/")
	saved.Email = *email
	saved.Cookies = map[string]string{}
	saved.CSRFToken = ""

	response, err := request(saved, "POST", "/api/admin/login", map[string]any{"email": *email, "password": password})
	if err != nil {
		return err
	}
	step, _ := response["step"].(string)
	switch step {
	case "ready":
		fmt.Println("Dispositivo recordado: entró sin código.")
	case "enroll":
		setup, err := request(saved, "GET", "/api/admin/2fa/setup", nil)
		if err != nil {
			return err
		}
		saved.TOTPSecret, _ = setup["secret"].(string)
		code, stepNumber, err := nextCode(saved)
		if err != nil {
			return err
		}
		result, err := request(saved, "POST", "/api/admin/2fa/setup", map[string]any{"code": code})
		if err != nil {
			return err
		}
		saved.LastStep = stepNumber
		codes, _ := result["backup_codes"].([]any)
		fmt.Printf("Segundo factor activado. Códigos de respaldo recibidos: %d\n", len(codes))
	case "code":
		if saved.TOTPSecret == "" {
			return errors.New("el panel pide el código y el archivo de sesión no tiene el secreto del segundo factor")
		}
		code, stepNumber, err := nextCode(saved)
		if err != nil {
			return err
		}
		if _, err := request(saved, "POST", "/api/admin/login/code", map[string]any{"code": code}); err != nil {
			return err
		}
		saved.LastStep = stepNumber
		fmt.Println("Código del segundo factor aceptado.")
	default:
		return fmt.Errorf("el panel respondió un paso inesperado: «%s»", step)
	}
	if err := writeSession(*path, saved); err != nil {
		return err
	}
	fmt.Printf("Adentro del panel como %s.\n", *email)
	return nil
}

// nextCode calcula el código TOTP del paso actual. Si ese paso ya se usó, espera al siguiente,
// como haría una persona.
func nextCode(saved *savedSession) (string, int64, error) {
	step := panelauth.TOTPStep(time.Now())
	if step <= saved.LastStep {
		wait := time.Until(time.Unix((saved.LastStep+1)*int64(panelauth.TOTPPeriod/time.Second), 0)) + 500*time.Millisecond
		fmt.Printf("El último código ya se usó: se espera %d segundos al siguiente.\n", int(wait.Seconds())+1)
		time.Sleep(wait)
		step = panelauth.TOTPStep(time.Now())
	}
	code, err := panelauth.TOTPCode(saved.TOTPSecret, step)
	return code, step, err
}

// call llama a la API con la sesión guardada y escribe la respuesta.
func call(arguments []string) error {
	flags := flag.NewFlagSet("llamar", flag.ContinueOnError)
	path := flags.String("sesion", "", "archivo de sesión")
	field := flags.String("campo", "", "dato de la respuesta que se escribe")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	rest := flags.Args()
	if *path == "" || len(rest) < 2 || len(rest) > 3 || (rest[0] != "GET" && rest[0] != "POST") {
		return errors.New("uso: panel-client llamar --sesion ARCHIVO [--campo RUTA] GET|POST RUTA [JSON]")
	}
	saved, err := readSession(*path)
	if err != nil {
		return err
	}
	var body any
	if len(rest) == 3 {
		if err := json.Unmarshal([]byte(rest[2]), &body); err != nil {
			return fmt.Errorf("el cuerpo no es JSON válido: %w", err)
		}
	}
	response, err := request(saved, rest[0], rest[1], body)
	if err != nil {
		return err
	}
	if err := writeSession(*path, saved); err != nil {
		return err
	}
	if *field != "" {
		value, ok := lookup(response, *field)
		if !ok {
			return fmt.Errorf("la respuesta no trae «%s»", *field)
		}
		switch typed := value.(type) {
		case string:
			fmt.Println(typed)
		default:
			encoded, _ := json.Marshal(typed)
			fmt.Println(string(encoded))
		}
		return nil
	}
	encoded, _ := json.MarshalIndent(response, "", "  ")
	fmt.Println(string(encoded))
	return nil
}

// logout cierra la sesión.
func logout(arguments []string) error {
	flags := flag.NewFlagSet("salir", flag.ContinueOnError)
	path := flags.String("sesion", "", "archivo de sesión")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	saved, err := readSession(*path)
	if err != nil {
		return err
	}
	if _, err := request(saved, "POST", "/api/admin/logout", map[string]any{}); err != nil {
		return err
	}
	fmt.Println("Sesión cerrada.")
	return writeSession(*path, saved)
}

// request hace una petición como el navegador: JSON, con el origen del panel, la cookie y el
// token contra CSRF. Guarda las cookies y el token que respondan.
func request(saved *savedSession, method string, path string, body any) (map[string]any, error) {
	var reader io.Reader
	if method == "POST" {
		if body == nil {
			body = map[string]any{}
		}
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(encoded)
	}
	httpRequest, err := http.NewRequest(method, saved.URL+path, reader)
	if err != nil {
		return nil, err
	}
	httpRequest.Header.Set("Accept", "application/json")
	httpRequest.Header.Set("User-Agent", "panel-client (prueba de punta a punta)")
	if method == "POST" {
		httpRequest.Header.Set("Content-Type", "application/json")
		httpRequest.Header.Set("Origin", saved.URL)
		if saved.CSRFToken != "" {
			httpRequest.Header.Set("X-CSRF-Token", saved.CSRFToken)
		}
	}
	// Las cookies van a mano: el panel las marca Secure y aquí la conexión es http local.
	for name, value := range saved.Cookies {
		httpRequest.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	client := &http.Client{Timeout: 60 * time.Second}
	response, err := client.Do(httpRequest)
	if err != nil {
		return nil, fmt.Errorf("el panel no responde en %s: %w", saved.URL, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	for _, cookie := range response.Cookies() {
		if cookie.MaxAge < 0 || cookie.Value == "" {
			delete(saved.Cookies, cookie.Name)
		} else {
			if saved.Cookies == nil {
				saved.Cookies = map[string]string{}
			}
			saved.Cookies[cookie.Name] = cookie.Value
		}
	}
	result := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, fmt.Errorf("%s %s respondió %d sin JSON: %s", method, path, response.StatusCode, raw)
		}
	}
	if response.StatusCode >= 400 {
		problem, _ := result["error"].(map[string]any)
		return nil, fmt.Errorf("%s %s respondió %d %v: %v", method, path, response.StatusCode, problem["code"], problem["message"])
	}
	// El token contra CSRF viene con cada respuesta de sesión (directa o dentro de «session»).
	session := result
	if nested, ok := result["session"].(map[string]any); ok {
		session = nested
	}
	if step, ok := session["step"].(string); ok {
		token, _ := session["csrf_token"].(string)
		if step == "login" {
			token = ""
		}
		saved.CSRFToken = token
	}
	return result, nil
}

// lookup busca un dato por su ruta con puntos («link.server_id», «replacements.0.id»).
func lookup(value any, path string) (any, bool) {
	current := value
	for _, part := range strings.Split(path, ".") {
		switch typed := current.(type) {
		case map[string]any:
			next, ok := typed[part]
			if !ok {
				return nil, false
			}
			current = next
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(typed) {
				return nil, false
			}
			current = typed[index]
		default:
			return nil, false
		}
	}
	return current, true
}

// readSession lee el archivo de sesión.
func readSession(path string) (*savedSession, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el archivo de sesión (¿falta «panel-client entrar»?): %w", err)
	}
	saved := &savedSession{}
	if err := json.Unmarshal(raw, saved); err != nil {
		return nil, fmt.Errorf("el archivo de sesión no es válido: %w", err)
	}
	return saved, nil
}

// writeSession guarda el archivo de sesión, solo legible por su dueño.
func writeSession(path string, saved *savedSession) error {
	encoded, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(encoded, '\n'), 0o600)
}
