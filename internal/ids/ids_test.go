package ids

import (
	"regexp"
	"testing"
)

// TestNewIsUUIDv4 comprueba el formato y que no se repiten.
func TestNewIsUUIDv4(t *testing.T) {
	pattern := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	seen := map[string]bool{}
	for range 1000 {
		id := New()
		if !pattern.MatchString(id) {
			t.Fatalf("no es un UUID v4 en minúsculas: %s", id)
		}
		if seen[id] {
			t.Fatalf("identificador repetido: %s", id)
		}
		seen[id] = true
	}
}
