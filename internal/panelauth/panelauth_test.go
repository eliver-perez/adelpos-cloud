package panelauth

import (
	"strings"
	"testing"
	"time"
)

// cheapParams son parámetros ligeros para que las pruebas no tarden.
var cheapParams = Params{Memory: 1024, Time: 1, Threads: 1}

// TestPasswordHash comprueba que el hash tiene el formato PHC, que la contraseña correcta pasa
// y que otra no, y que dos hashes de la misma contraseña son distintos (cada uno con su sal).
func TestPasswordHash(t *testing.T) {
	encoded, err := Hash("una contraseña larga", cheapParams)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=1024,t=1,p=1$") {
		t.Errorf("el hash no tiene el formato PHC esperado: %s", encoded)
	}
	if ok, err := Verify("una contraseña larga", encoded); err != nil || !ok {
		t.Errorf("la contraseña correcta no pasó: %v %v", ok, err)
	}
	if ok, err := Verify("una contraseña larga.", encoded); err != nil || ok {
		t.Errorf("otra contraseña pasó: %v %v", ok, err)
	}
	other, _ := Hash("una contraseña larga", cheapParams)
	if other == encoded {
		t.Error("dos hashes de la misma contraseña deben tener sales distintas")
	}
	for _, broken := range []string{"", "$argon2i$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", "$argon2id$v=18$m=1,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=0,t=1,p=1$c2FsdA$aGFzaA", "$argon2id$v=19$m=1,t=1$c2FsdA$aGFzaA", "$argon2id$v=19$m=1,t=1,p=1$$aGFzaA"} {
		if _, err := Verify("x", broken); err == nil {
			t.Errorf("un hash mal formado debía dar error: %q", broken)
		}
	}
}

// TestPasswordParamsAreTheDecidedOnes comprueba los parámetros de D-122 en un hash real.
func TestPasswordParamsAreTheDecidedOnes(t *testing.T) {
	encoded, err := HashPassword("contraseña de doce")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Errorf("la contraseña no usa los parámetros de D-122: %s", encoded)
	}
}

// TestPasswordLength comprueba el mínimo de 12 caracteres (contados como letras), el máximo y
// los caracteres de control.
func TestPasswordLength(t *testing.T) {
	cases := map[string]bool{
		"once letras":            false,
		"doce letras.":           true,
		"ñandú ñandú.":           true,
		strings.Repeat("a", 200): true,
		strings.Repeat("a", 201): false,
		"con\ttabulador largo":   false,
	}
	for password, valid := range cases {
		if err := CheckPasswordLength(password); (err == nil) != valid {
			t.Errorf("%q: se esperaba válida=%v y dio %v", password, valid, err)
		}
	}
}

// TestHasherLimitsConcurrency comprueba que el Hasher sirve y que no se traba con varias
// llamadas a la vez.
func TestHasherLimitsConcurrency(t *testing.T) {
	hasher := NewHasher(2)
	encoded, err := hasher.Hash("secreto", cheapParams)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan bool, 6)
	for range 6 {
		go func() {
			ok, _ := hasher.Verify("secreto", encoded)
			done <- ok
		}()
	}
	for range 6 {
		if !<-done {
			t.Error("una verificación en paralelo falló")
		}
	}
}

// rfcSecret es el secreto de los vectores del RFC 6238 (anexo B), «12345678901234567890» en
// base32.
const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

// TestTOTPMatchesRFC6238 comprueba los vectores SHA-1 del RFC 6238, con seis dígitos (los seis
// últimos de los ocho del RFC).
func TestTOTPMatchesRFC6238(t *testing.T) {
	vectors := map[int64]string{
		59:          "287082",
		1111111109:  "081804",
		1111111111:  "050471",
		1234567890:  "005924",
		2000000000:  "279037",
		20000000000: "353130",
	}
	for seconds, expected := range vectors {
		code, err := TOTPCode(rfcSecret, TOTPStep(time.Unix(seconds, 0)))
		if err != nil {
			t.Fatal(err)
		}
		if code != expected {
			t.Errorf("a los %d s el código debía ser %s y fue %s", seconds, expected, code)
		}
	}
}

// TestTOTPWindowAndReuse comprueba la tolerancia de un paso, que un código fuera de la
// ventana no pasa, y que un código ya usado (o uno anterior) no sirve otra vez.
func TestTOTPWindowAndReuse(t *testing.T) {
	secret, err := NewTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 11, 18, 0, 15, 0, time.UTC)
	current := TOTPStep(now)
	code := func(step int64) string {
		value, err := TOTPCode(secret, step)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}

	for _, offset := range []int64{-1, 0, 1} {
		if step, ok := VerifyTOTP(secret, code(current+offset), now, 0); !ok || step != current+offset {
			t.Errorf("el código del paso %+d debía pasar: %v %d", offset, ok, step)
		}
	}
	for _, offset := range []int64{-2, 2} {
		if _, ok := VerifyTOTP(secret, code(current+offset), now, 0); ok {
			t.Errorf("el código del paso %+d está fuera de la ventana y pasó", offset)
		}
	}
	// Ya usado: el último paso aceptado es el actual.
	if _, ok := VerifyTOTP(secret, code(current), now, current); ok {
		t.Error("un código ya usado pasó otra vez")
	}
	if _, ok := VerifyTOTP(secret, code(current-1), now, current); ok {
		t.Error("un código anterior al último usado pasó")
	}
	if _, ok := VerifyTOTP(secret, code(current+1), now, current); !ok {
		t.Error("el código siguiente al último usado debía pasar")
	}
	// Con espacios se acepta; con letras o de otro largo, no.
	value := code(current)
	if _, ok := VerifyTOTP(secret, value[:3]+" "+value[3:], now, 0); !ok {
		t.Error("el código con un espacio en medio debía pasar")
	}
	for _, bad := range []string{"", "12345", "1234567", "12345a"} {
		if _, ok := VerifyTOTP(secret, bad, now, 0); ok {
			t.Errorf("%q no es un código y pasó", bad)
		}
	}
}

// TestTOTPURI comprueba la dirección del código QR.
func TestTOTPURI(t *testing.T) {
	uri := TOTPURI("ABCDEF", "dueno@example.com")
	for _, part := range []string{"otpauth://totp/ADEL%20POS%20Cloud:dueno@example.com?", "secret=ABCDEF", "issuer=ADEL+POS+Cloud",
		"algorithm=SHA1", "digits=6", "period=30"} {
		if !strings.Contains(uri, part) {
			t.Errorf("la dirección no trae %q: %s", part, uri)
		}
	}
}

// TestBackupCodes comprueba la forma de los códigos, que no se repiten y su normalización.
func TestBackupCodes(t *testing.T) {
	codes, err := NewBackupCodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 {
		t.Fatalf("debían ser 10 códigos y son %d", len(codes))
	}
	seen := map[string]bool{}
	for _, code := range codes {
		if len(code) != 11 || code[5] != '-' {
			t.Errorf("el código no tiene la forma XXXXX-XXXXX: %s", code)
		}
		normalized, ok := NormalizeBackupCode(code)
		if !ok || len(normalized) != 10 {
			t.Errorf("el código no se normaliza: %s", code)
		}
		if seen[normalized] {
			t.Errorf("código repetido: %s", code)
		}
		seen[normalized] = true
	}
	cases := map[string]string{
		"abcde-fghjk":   "ABCDEFGHJK",
		"ABCDE FGHJK":   "ABCDEFGHJK",
		"oiL00-11111":   "01100" + "11111",
		"ABCDEFGHJK":    "ABCDEFGHJK",
		"ABCDE-FGHJU":   "",
		"ABCDE-FGHJ":    "",
		"123456":        "",
		"ABCDE-FGHJK-1": "",
	}
	for input, expected := range cases {
		normalized, ok := NormalizeBackupCode(input)
		if ok != (expected != "") || normalized != expected {
			t.Errorf("%q debía normalizarse a %q y dio %q (%v)", input, expected, normalized, ok)
		}
	}
	if LooksLikeBackupCode("123456") || !LooksLikeBackupCode("ABCDE-FGHJK") {
		t.Error("LooksLikeBackupCode no distingue un código de seis dígitos de uno de respaldo")
	}
}

// TestTokens comprueba la forma de los tokens y que su hash es el SHA-256 en hexadecimal.
func TestTokens(t *testing.T) {
	token, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if !ValidToken(token) {
		t.Errorf("el token no tiene la forma esperada: %q", token)
	}
	other, _ := NewToken()
	if other == token {
		t.Error("dos tokens salieron iguales")
	}
	if hash := TokenHash("abc"); hash != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("el hash no es el SHA-256 en hexadecimal: %s", hash)
	}
	for _, bad := range []string{"", "corto", strings.Repeat("a", 44), strings.Repeat("*", 43)} {
		if ValidToken(bad) {
			t.Errorf("%q no es un token y pasó", bad)
		}
	}
}
