package httpapi

import (
	"math"
	"sync"
	"time"
)

// Limits son los límites de peticiones del servicio. Un valor en cero apaga ese límite (así
// lo hacen las pruebas de volumen).
type Limits struct {
	// ChallengesPerMinutePerIP: desafíos por minuto desde una misma dirección.
	ChallengesPerMinutePerIP int
	// ChallengesPerMinutePerPair: desafíos por minuto para una misma instalación.
	ChallengesPerMinutePerPair int
	// LinksPerHourPerIP: intentos de vinculación por hora desde una misma dirección.
	LinksPerHourPerIP int
	// LinkFailuresPerHourPerIP: intentos de vinculación fallidos por hora desde una dirección.
	LinkFailuresPerHourPerIP int
	// SignedPerMinutePerPair: peticiones firmadas por minuto de una misma instalación.
	SignedPerMinutePerPair int
	// AutoChecksPerHourPerIP: consultas de conexión automática por hora desde una misma
	// dirección (contrato 1.1.0). La vinculación automática usa los dos límites de vincular.
	AutoChecksPerHourPerIP int
}

// DefaultLimits son los límites del contrato.
func DefaultLimits() Limits {
	return Limits{
		ChallengesPerMinutePerIP:   60,
		ChallengesPerMinutePerPair: 120,
		LinksPerHourPerIP:          10,
		LinkFailuresPerHourPerIP:   5,
		SignedPerMinutePerPair:     120,
		AutoChecksPerHourPerIP:     60,
	}
}

// maxBuckets es el máximo de llaves que un limitador recuerda. Si se llena (por ejemplo, por
// un ataque desde muchas direcciones), se vacía: es preferible perdonar a todos un momento
// que quedarse sin memoria.
const maxBuckets = 200_000

// Limiter limita peticiones por llave (una dirección IP o una instalación) con una «cubeta
// de fichas»: cada llave tiene hasta `capacity` fichas, cada petición gasta una, y se
// reponen de forma continua a razón de `capacity` por ventana.
//
// Frente a contar por ventanas fijas tiene una ventaja para la carga inicial: una
// instalación que agota sus fichas no espera a que termine la ventana, sino solo a que se
// reponga una ficha (medio segundo, con 120 por minuto). Así avanza sin pausas largas.
//
// Vive en memoria: al reiniciar el servicio todas las llaves empiezan llenas.
type Limiter struct {
	mutex     sync.Mutex
	capacity  float64
	perSecond float64
	buckets   map[string]*bucket
	now       func() time.Time
	lastSweep time.Time
}

// bucket son las fichas de una llave.
type bucket struct {
	tokens  float64
	updated time.Time
}

// NewLimiter crea un limitador de `count` peticiones por ventana. Con count en cero o menos
// devuelve nil, que es un limitador que nunca limita.
func NewLimiter(count int, window time.Duration) *Limiter {
	if count <= 0 || window <= 0 {
		return nil
	}
	return &Limiter{
		capacity:  float64(count),
		perSecond: float64(count) / window.Seconds(),
		buckets:   map[string]*bucket{},
		now:       time.Now,
	}
}

// refill repone las fichas de una llave según el tiempo que pasó y la devuelve. Quien llama
// ya tiene el candado.
func (limiter *Limiter) refill(key string, now time.Time) *bucket {
	limiter.sweep(now)
	current, found := limiter.buckets[key]
	if !found {
		current = &bucket{tokens: limiter.capacity, updated: now}
		limiter.buckets[key] = current
		return current
	}
	elapsed := now.Sub(current.updated).Seconds()
	if elapsed > 0 {
		current.tokens = math.Min(limiter.capacity, current.tokens+elapsed*limiter.perSecond)
		current.updated = now
	}
	return current
}

// sweep olvida, cada minuto, las llaves que ya tienen todas sus fichas: no hace falta
// recordarlas. Quien llama ya tiene el candado.
func (limiter *Limiter) sweep(now time.Time) {
	if len(limiter.buckets) >= maxBuckets {
		limiter.buckets = map[string]*bucket{}
		limiter.lastSweep = now
		return
	}
	if now.Sub(limiter.lastSweep) < time.Minute {
		return
	}
	limiter.lastSweep = now
	for key, current := range limiter.buckets {
		elapsed := now.Sub(current.updated).Seconds()
		if current.tokens+elapsed*limiter.perSecond >= limiter.capacity {
			delete(limiter.buckets, key)
		}
	}
}

// wait calcula cuánto falta para que una llave tenga una ficha completa.
func (limiter *Limiter) wait(current *bucket) time.Duration {
	missing := 1 - current.tokens
	if missing <= 0 {
		return 0
	}
	return time.Duration(missing / limiter.perSecond * float64(time.Second))
}

// Allow gasta una ficha de la llave. Si no le quedan, devuelve falso y cuánto debe esperar.
func (limiter *Limiter) Allow(key string) (bool, time.Duration) {
	if limiter == nil {
		return true, 0
	}
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	current := limiter.refill(key, limiter.now())
	if current.tokens < 1 {
		return false, limiter.wait(current)
	}
	current.tokens--
	return true, 0
}

// Blocked dice si la llave ya no tiene fichas, sin gastar ninguna. Sirve para los límites que
// solo cuentan los intentos fallidos: se consulta antes y se penaliza después, si falló.
func (limiter *Limiter) Blocked(key string) (bool, time.Duration) {
	if limiter == nil {
		return false, 0
	}
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	current := limiter.refill(key, limiter.now())
	if current.tokens < 1 {
		return true, limiter.wait(current)
	}
	return false, 0
}

// Penalize gasta una ficha de la llave por un intento fallido.
func (limiter *Limiter) Penalize(key string) {
	if limiter == nil {
		return
	}
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	current := limiter.refill(key, limiter.now())
	current.tokens = math.Max(0, current.tokens-1)
}

// retryAfterSeconds convierte una espera en el valor del encabezado Retry-After: segundos
// enteros, redondeados hacia arriba y de al menos uno.
func retryAfterSeconds(wait time.Duration) int {
	seconds := int(math.Ceil(wait.Seconds()))
	if seconds < 1 {
		return 1
	}
	return seconds
}
