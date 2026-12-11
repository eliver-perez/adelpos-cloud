// Package panelauth tiene las piezas criptográficas del acceso al panel de administración
// (D-122, D-123): la contraseña con argon2id, el segundo factor TOTP (RFC 6238), los códigos de
// respaldo y los tokens de sesión y de dispositivo.
//
// No sabe nada de HTTP ni de la base de datos: solo calcula y compara. Así se prueba solo, y lo
// usan igual el panel (internal/panel) y la terminal (adelcloud admin panel-…).
package panelauth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Límites de la contraseña del panel (D-122).
const (
	// PasswordMinLength es el mínimo de caracteres, como pide el prompt de la etapa 3.
	PasswordMinLength = 12
	// PasswordMaxLength evita que alguien mande un texto enorme para gastar memoria.
	PasswordMaxLength = 200
)

// Params son los parámetros de argon2id. Viajan dentro del hash (formato PHC), así que un hash
// viejo se sigue pudiendo comprobar aunque cambien los valores por omisión.
type Params struct {
	// Memory es la memoria en KiB.
	Memory uint32
	// Time es el número de pasadas.
	Time uint32
	// Threads es el número de hilos.
	Threads uint8
}

// PasswordParams son los parámetros de la contraseña: 64 MiB, 3 pasadas y 2 hilos (D-122).
var PasswordParams = Params{Memory: 64 * 1024, Time: 3, Threads: 2}

// CodeParams son los parámetros de los códigos de respaldo: 19 MiB y 2 pasadas, el mínimo que
// recomienda OWASP. Son más ligeros que los de la contraseña porque, para revisar un código,
// hay que compararlo con cada uno de los diez guardados.
var CodeParams = Params{Memory: 19 * 1024, Time: 2, Threads: 1}

// saltLength y keyLength son los tamaños de la sal y del resultado, en bytes.
const (
	saltLength = 16
	keyLength  = 32
)

// ErrPasswordLength es una contraseña demasiado corta o demasiado larga.
var ErrPasswordLength = fmt.Errorf("la contraseña debe tener de %d a %d caracteres", PasswordMinLength, PasswordMaxLength)

// CheckPasswordLength revisa que la contraseña tenga de 12 a 200 caracteres (contados como
// letras, no como bytes) y que no traiga caracteres de control.
func CheckPasswordLength(password string) error {
	length := utf8.RuneCountInString(password)
	if length < PasswordMinLength || length > PasswordMaxLength || !utf8.ValidString(password) {
		return ErrPasswordLength
	}
	for _, character := range password {
		if character < 0x20 || character == 0x7f {
			return errors.New("la contraseña no puede traer caracteres de control (tabuladores, saltos de línea…)")
		}
	}
	return nil
}

// HashPassword calcula el hash de una contraseña nueva con PasswordParams. Antes revisa su
// largo.
func HashPassword(password string) (string, error) {
	if err := CheckPasswordLength(password); err != nil {
		return "", err
	}
	return Hash(password, PasswordParams)
}

// Hash calcula el hash argon2id de un texto con una sal nueva, en el formato PHC:
// «$argon2id$v=19$m=65536,t=3,p=2$<sal>$<hash>», con la sal y el hash en base64 sin relleno.
func Hash(secret string, params Params) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("no se pudo generar la sal: %w", err)
	}
	key := argon2.IDKey([]byte(secret), salt, params.Time, params.Memory, params.Threads, keyLength)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, params.Memory, params.Time, params.Threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// Verify dice si un texto corresponde a un hash en el formato PHC. Un hash mal formado
// devuelve un error; un texto que no corresponde, falso sin error. La comparación final es de
// tiempo constante.
func Verify(secret string, encoded string) (bool, error) {
	params, salt, key, err := parseHash(encoded)
	if err != nil {
		return false, err
	}
	computed := argon2.IDKey([]byte(secret), salt, params.Time, params.Memory, params.Threads, uint32(len(key)))
	return subtle.ConstantTimeCompare(computed, key) == 1, nil
}

// parseHash lee un hash en el formato PHC de argon2id.
func parseHash(encoded string) (Params, []byte, []byte, error) {
	var params Params
	parts := strings.Split(encoded, "$")
	// «$argon2id$v=19$m=…,t=…,p=…$sal$hash» se parte en seis: el primero vacío.
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return params, nil, nil, errors.New("el hash no es argon2id en el formato PHC")
	}
	if parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return params, nil, nil, fmt.Errorf("versión de argon2 no admitida: %s", parts[2])
	}
	for _, setting := range strings.Split(parts[3], ",") {
		name, value, found := strings.Cut(setting, "=")
		number, err := strconv.ParseUint(value, 10, 32)
		if !found || err != nil || number == 0 {
			return params, nil, nil, fmt.Errorf("parámetro inválido en el hash: %q", setting)
		}
		switch name {
		case "m":
			params.Memory = uint32(number)
		case "t":
			params.Time = uint32(number)
		case "p":
			if number > 255 {
				return params, nil, nil, fmt.Errorf("parámetro inválido en el hash: %q", setting)
			}
			params.Threads = uint8(number)
		default:
			return params, nil, nil, fmt.Errorf("parámetro desconocido en el hash: %q", setting)
		}
	}
	if params.Memory == 0 || params.Time == 0 || params.Threads == 0 {
		return params, nil, nil, errors.New("al hash le faltan parámetros")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return params, nil, nil, errors.New("la sal del hash no es base64 válido")
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) == 0 {
		return params, nil, nil, errors.New("el resultado del hash no es base64 válido")
	}
	return params, salt, key, nil
}

// Hasher limita cuántos cálculos de argon2id corren a la vez: cada uno usa 64 MiB, y muchas
// peticiones juntas podrían agotar la memoria del servidor (D-122).
type Hasher struct {
	slots chan struct{}
}

// NewHasher prepara un Hasher que deja correr a lo más «concurrent» cálculos a la vez.
func NewHasher(concurrent int) *Hasher {
	if concurrent < 1 {
		concurrent = 1
	}
	return &Hasher{slots: make(chan struct{}, concurrent)}
}

// Verify es panelauth.Verify, esperando turno si ya hay otros cálculos corriendo.
func (hasher *Hasher) Verify(secret string, encoded string) (bool, error) {
	hasher.slots <- struct{}{}
	defer func() { <-hasher.slots }()
	return Verify(secret, encoded)
}

// HashPassword es panelauth.HashPassword, esperando turno.
func (hasher *Hasher) HashPassword(password string) (string, error) {
	hasher.slots <- struct{}{}
	defer func() { <-hasher.slots }()
	return HashPassword(password)
}

// Hash es panelauth.Hash, esperando turno.
func (hasher *Hasher) Hash(secret string, params Params) (string, error) {
	hasher.slots <- struct{}{}
	defer func() { <-hasher.slots }()
	return Hash(secret, params)
}
