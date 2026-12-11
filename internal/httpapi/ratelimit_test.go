package httpapi

import (
	"strconv"
	"testing"
	"time"
)

// fakeTime es un reloj que la prueba mueve a mano.
type fakeTime struct {
	current time.Time
}

// now devuelve la hora que la prueba fijó.
func (clock *fakeTime) now() time.Time { return clock.current }

// newTestLimiter arma un limitador con un reloj de prueba.
func newTestLimiter(count int, window time.Duration) (*Limiter, *fakeTime) {
	clock := &fakeTime{current: time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)}
	limiter := NewLimiter(count, window)
	limiter.now = clock.now
	return limiter, clock
}

// TestLimiterAllowsTheBurstAndThenRefills comprueba la cubeta de fichas: deja pasar el
// límite completo, después rechaza diciendo cuánto esperar, y repone de forma continua.
func TestLimiterAllowsTheBurstAndThenRefills(t *testing.T) {
	limiter, clock := newTestLimiter(120, time.Minute)

	for attempt := 1; attempt <= 120; attempt++ {
		if allowed, _ := limiter.Allow("a"); !allowed {
			t.Fatalf("la petición %d debía pasar", attempt)
		}
	}
	allowed, wait := limiter.Allow("a")
	if allowed {
		t.Fatal("la petición 121 debía rechazarse")
	}
	// Con 120 por minuto se repone una ficha cada medio segundo.
	if wait <= 0 || wait > 500*time.Millisecond {
		t.Errorf("la espera debía ser de medio segundo como máximo y es %s", wait)
	}
	if seconds := retryAfterSeconds(wait); seconds != 1 {
		t.Errorf("Retry-After debía ser 1 segundo y es %d", seconds)
	}

	// Otra llave no se ve afectada.
	if allowed, _ := limiter.Allow("b"); !allowed {
		t.Error("el límite de una llave no debe afectar a otra")
	}

	// Medio segundo después hay una ficha, y solo una.
	clock.current = clock.current.Add(500 * time.Millisecond)
	if allowed, _ := limiter.Allow("a"); !allowed {
		t.Error("medio segundo después debía pasar una petición")
	}
	if allowed, _ := limiter.Allow("a"); allowed {
		t.Error("y solo una")
	}

	// Un minuto después la cubeta está llena otra vez, y no pasa del límite.
	clock.current = clock.current.Add(10 * time.Minute)
	passed := 0
	for attempt := 0; attempt < 200; attempt++ {
		if allowed, _ := limiter.Allow("a"); allowed {
			passed++
		}
	}
	if passed != 120 {
		t.Errorf("después de un rato largo debían pasar 120 peticiones seguidas y pasaron %d", passed)
	}
}

// TestLimiterLetsALongLoadAdvance comprueba el caso que importa para la carga inicial: una
// instalación que envía sin parar no queda detenida un minuto entero, sino que avanza al
// ritmo del límite.
func TestLimiterLetsALongLoadAdvance(t *testing.T) {
	limiter, clock := newTestLimiter(120, time.Minute)
	passed := 0
	longestWait := time.Duration(0)
	// Diez minutos enviando: cada rechazo espera exactamente lo que la nube le dice.
	end := clock.current.Add(10 * time.Minute)
	for clock.current.Before(end) {
		allowed, wait := limiter.Allow("pos")
		if allowed {
			passed++
			clock.current = clock.current.Add(10 * time.Millisecond)
			continue
		}
		if wait > longestWait {
			longestWait = wait
		}
		// El punto de venta espera lo que dice Retry-After: segundos enteros, mínimo uno.
		clock.current = clock.current.Add(time.Duration(retryAfterSeconds(wait)) * time.Second)
	}
	// Como máximo, 120 de la ráfaga inicial más 120 por cada uno de los diez minutos. Al
	// esperar segundos enteros se aprovecha un poco menos, pero el envío nunca se detiene.
	if passed < 1000 || passed > 1321 {
		t.Errorf("en diez minutos debían pasar entre 1 000 y 1 320 peticiones y pasaron %d", passed)
	}
	if longestWait > time.Second {
		t.Errorf("ninguna pausa debía pasar de un segundo y la más larga fue de %s", longestWait)
	}
}

// TestFailureLimiter comprueba el uso para intentos fallidos: Blocked no gasta fichas y
// Penalize sí.
func TestFailureLimiter(t *testing.T) {
	limiter, clock := newTestLimiter(5, time.Hour)

	for attempt := 0; attempt < 100; attempt++ {
		if blocked, _ := limiter.Blocked("ip"); blocked {
			t.Fatal("consultar no debe gastar fichas")
		}
	}
	for failure := 0; failure < 5; failure++ {
		limiter.Penalize("ip")
	}
	blocked, wait := limiter.Blocked("ip")
	if !blocked {
		t.Fatal("después de cinco fallos la dirección debía quedar bloqueada")
	}
	// Con 5 por hora se repone un intento cada 12 minutos.
	if wait < 11*time.Minute || wait > 12*time.Minute {
		t.Errorf("la espera debía ser de unos 12 minutos y es %s", wait)
	}
	if seconds := retryAfterSeconds(wait); seconds < 660 || seconds > 720 {
		t.Errorf("Retry-After inesperado: %d", seconds)
	}
	// Seguir fallando no deja la cuenta en negativo.
	limiter.Penalize("ip")
	limiter.Penalize("ip")
	clock.current = clock.current.Add(12*time.Minute + time.Second)
	if blocked, _ := limiter.Blocked("ip"); blocked {
		t.Error("doce minutos después debía tener un intento")
	}
}

// TestDisabledLimiter comprueba que un límite en cero no limita nada.
func TestDisabledLimiter(t *testing.T) {
	var limiter *Limiter = NewLimiter(0, time.Minute)
	if limiter != nil {
		t.Fatal("un límite en cero debía dar un limitador nulo")
	}
	for attempt := 0; attempt < 1000; attempt++ {
		if allowed, _ := limiter.Allow("a"); !allowed {
			t.Fatal("un limitador apagado no debe rechazar")
		}
	}
	limiter.Penalize("a")
	if blocked, _ := limiter.Blocked("a"); blocked {
		t.Error("un limitador apagado no debe bloquear")
	}
}

// TestLimiterForgetsIdleKeys comprueba que el limitador no acumula memoria: olvida las
// llaves que ya recuperaron todas sus fichas, y se vacía si llegara a llenarse.
func TestLimiterForgetsIdleKeys(t *testing.T) {
	limiter, clock := newTestLimiter(60, time.Minute)
	for index := 0; index < 500; index++ {
		limiter.Allow(string(rune('a'+index%26)) + string(rune('a'+index/26)))
	}
	if len(limiter.buckets) != 500 {
		t.Fatalf("debía recordar 500 llaves y recuerda %d", len(limiter.buckets))
	}
	clock.current = clock.current.Add(5 * time.Minute)
	limiter.Allow("otra")
	if len(limiter.buckets) != 1 {
		t.Errorf("después de cinco minutos debía recordar solo la llave nueva y recuerda %d", len(limiter.buckets))
	}

	// Lleno hasta el tope, se vacía en lugar de crecer sin límite.
	for index := 0; index < maxBuckets; index++ {
		limiter.buckets["llave-"+strconv.Itoa(index)] = &bucket{}
	}
	limiter.Allow("la que sigue")
	if len(limiter.buckets) != 1 {
		t.Errorf("al llenarse debía vaciarse y recuerda %d llaves", len(limiter.buckets))
	}
}

// TestDefaultLimits fija los límites del contrato.
func TestDefaultLimits(t *testing.T) {
	want := Limits{
		ChallengesPerMinutePerIP:   60,
		ChallengesPerMinutePerPair: 120,
		LinksPerHourPerIP:          10,
		LinkFailuresPerHourPerIP:   5,
		SignedPerMinutePerPair:     120,
		AutoChecksPerHourPerIP:     60,
	}
	if DefaultLimits() != want {
		t.Errorf("los límites por omisión cambiaron: %+v", DefaultLimits())
	}
}
