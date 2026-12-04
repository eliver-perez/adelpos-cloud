package state

import (
	"testing"
	"time"
)

// TestClockOf comprueba el objeto «clock»: la diferencia es la hora del punto de venta menos
// la de la nube, y el aviso salta al pasar del umbral en cualquier sentido.
func TestClockOf(t *testing.T) {
	now := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	const day = 24 * 3600
	cases := []struct {
		name    string
		posTime time.Time
		skew    int64
		warning bool
	}{
		{"misma hora", now, 0, false},
		{"un minuto adelantado", now.Add(time.Minute), 60, false},
		{"un minuto atrasado", now.Add(-time.Minute), -60, false},
		{"justo en el umbral", now.Add(24 * time.Hour), day, false},
		{"un segundo más allá del umbral", now.Add(24*time.Hour + time.Second), day + 1, true},
		{"dos días adelantado", now.Add(48 * time.Hour), 2 * day, true},
		{"dos días atrasado", now.Add(-48 * time.Hour), -2 * day, true},
	}
	for _, current := range cases {
		clock := ClockOf(current.posTime, now, day)
		if clock.SkewSeconds != current.skew || clock.Warning != current.warning {
			t.Errorf("%s: diferencia %d, aviso %t; esperado %d, %t", current.name, clock.SkewSeconds, clock.Warning, current.skew, current.warning)
		}
		if clock.ServerTime != "2026-12-01T18:00:00.000000Z" {
			t.Errorf("%s: hora de la nube %q", current.name, clock.ServerTime)
		}
	}
	if got := ClockOf(now.Add(time.Minute), now, day).POSTime; got != "2026-12-01T18:01:00.000000Z" {
		t.Errorf("hora del punto de venta %q", got)
	}
}

// TestFormatOptional comprueba los instantes opcionales: nil viaja como null.
func TestFormatOptional(t *testing.T) {
	if FormatOptional(nil) != nil {
		t.Error("nil debía quedarse en nil")
	}
	// Se escribe siempre en UTC, con microsegundos.
	mexico := time.FixedZone("CST", -6*3600)
	instant := time.Date(2026, 12, 1, 12, 0, 0, 123456000, mexico)
	if got := FormatOptional(&instant); got == nil || *got != "2026-12-01T18:00:00.123456Z" {
		t.Errorf("instante %v", got)
	}
}

// TestLinkState comprueba las preguntas básicas sobre una vinculación.
func TestLinkState(t *testing.T) {
	link := &Link{AccountStatus: StatusActive, BranchStatus: StatusActive}
	if !link.Active() || link.Suspended() {
		t.Error("una vinculación abierta de una cuenta activa está activa y sin suspender")
	}
	closed := time.Now()
	link.UnlinkedAt = &closed
	if link.Active() {
		t.Error("una vinculación con fecha de cierre no está activa")
	}
	for _, statuses := range [][2]string{{StatusSuspended, StatusActive}, {StatusActive, StatusSuspended}, {"otro", StatusActive}} {
		current := &Link{AccountStatus: statuses[0], BranchStatus: statuses[1]}
		if !current.Suspended() {
			t.Errorf("cuenta %q y sucursal %q debían contar como suspendidas", statuses[0], statuses[1])
		}
	}

	found := &FoundLink{}
	if !found.Active() {
		t.Error("una vinculación encontrada sin fecha de cierre está activa")
	}
	found.UnlinkedAt = &closed
	if found.Active() {
		t.Error("una vinculación encontrada con fecha de cierre no está activa")
	}
}
