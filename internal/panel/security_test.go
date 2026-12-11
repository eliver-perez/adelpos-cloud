package panel

import "testing"

// TestDescribeBrowser revisa que el resumen del User-Agent distinga los navegadores comunes y
// que lo que no es navegador (clientes de prueba, curl) se llame «Otro programa».
func TestDescribeBrowser(t *testing.T) {
	cases := []struct {
		userAgent string
		want      string
	}{
		{"", "Navegador desconocido"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1", "Safari en iPhone"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/140.0.0.0 Safari/537.36", "Chrome en macOS"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0", "Edge en Windows"},
		{"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0", "Firefox en Linux"},
		{"Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 Chrome/140.0.0.0 Mobile Safari/537.36", "Chrome en Android"},
		{"curl/8.7.1", "Otro programa"},
		{"Go-http-client/1.1", "Otro programa"},
		{"panel-client (prueba de punta a punta)", "Otro programa"},
	}
	for _, current := range cases {
		if got := describeBrowser(current.userAgent); got != current.want {
			t.Errorf("describeBrowser(%q) = %q; se esperaba %q", current.userAgent, got, current.want)
		}
	}
}
