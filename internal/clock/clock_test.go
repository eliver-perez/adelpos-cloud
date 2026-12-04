package clock

import (
	"testing"
	"time"
)

// TestSystemClockIsUTCWithMicroseconds comprueba que la hora real sale en UTC y sin
// nanosegundos sueltos: es lo que PostgreSQL puede guardar sin redondear.
func TestSystemClockIsUTCWithMicroseconds(t *testing.T) {
	now := System{}.Now()
	if now.Location() != time.UTC {
		t.Fatalf("la hora no está en UTC: %v", now.Location())
	}
	if now.Nanosecond()%1000 != 0 {
		t.Fatalf("la hora trae nanosegundos: %d", now.Nanosecond())
	}
}

// TestFakeClockMovesOnlyWhenAsked comprueba el reloj de las pruebas.
func TestFakeClockMovesOnlyWhenAsked(t *testing.T) {
	start := time.Date(2026, 12, 1, 18, 0, 0, 123456789, time.FixedZone("x", -6*3600))
	fake := NewFake(start)
	if got := fake.Now(); !got.Equal(start.Truncate(time.Microsecond)) || got.Location() != time.UTC {
		t.Fatalf("hora inicial inesperada: %v", got)
	}
	fake.Advance(90 * time.Second)
	if got := fake.Now().Sub(start.Truncate(time.Microsecond)); got != 90*time.Second {
		t.Fatalf("avance inesperado: %v", got)
	}
	other := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	fake.Set(other)
	if !fake.Now().Equal(other) {
		t.Fatalf("Set no fijó la hora")
	}
}
