// Package clock da la hora del servidor de la nube. El servicio nunca llama a time.Now
// directamente: recibe un Clock, y así las pruebas pueden fijar la hora que necesitan.
package clock

import (
	"sync"
	"time"
)

// Clock es de dónde sale la hora de la nube.
type Clock interface {
	// Now devuelve la hora actual en UTC, con precisión de microsegundos (la misma que
	// guarda PostgreSQL y que viaja en el contrato).
	Now() time.Time
}

// System es el reloj real del servidor.
type System struct{}

// Now devuelve la hora del sistema en UTC, recortada a microsegundos.
func (System) Now() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
}

// Fake es un reloj que solo cambia cuando la prueba lo mueve.
type Fake struct {
	mutex   sync.Mutex
	current time.Time
}

// NewFake crea un reloj detenido en la hora indicada.
func NewFake(start time.Time) *Fake {
	return &Fake{current: start.UTC().Truncate(time.Microsecond)}
}

// Now devuelve la hora fijada.
func (fake *Fake) Now() time.Time {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return fake.current
}

// Set fija una hora nueva.
func (fake *Fake) Set(instant time.Time) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.current = instant.UTC().Truncate(time.Microsecond)
}

// Advance adelanta el reloj.
func (fake *Fake) Advance(step time.Duration) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.current = fake.current.Add(step)
}
