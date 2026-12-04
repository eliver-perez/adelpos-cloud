package audit

import "testing"

// TestActors comprueba cómo queda escrito en la bitácora quién hizo cada acción.
func TestActors(t *testing.T) {
	if got := AdminActor("eliver"); got != "admin:eliver" {
		t.Errorf("actor de administración: %q", got)
	}
	if got := InstallationActor("22222222-2222-4222-8222-222222222222"); got != "installation:22222222-2222-4222-8222-222222222222" {
		t.Errorf("actor de una instalación: %q", got)
	}
	if ActorSystem != "system" {
		t.Errorf("actor del sistema: %q", ActorSystem)
	}
}
