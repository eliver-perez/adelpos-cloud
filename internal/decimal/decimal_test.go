package decimal

import "testing"

// TestEqual comprueba que la comparación es numérica y no de texto.
func TestEqual(t *testing.T) {
	cases := []struct {
		left, right string
		equal, ok   bool
	}{
		{"490.5", "490.50", true, true},
		{"0", "0.0000", true, true},
		{"-0", "0", true, true},
		{"-12.30", "-12.3", true, true},
		{"100", "100.01", false, true},
		{"1301234.50", "1301234.5", true, true},
		{"123456789012345678901234567890.1234", "123456789012345678901234567890.12340", true, true},
		{"123456789012345678901234567890.1234", "123456789012345678901234567890.1235", false, true},
		{"1e3", "1000", false, false},
		{"1/2", "0.5", false, false},
		{"+1", "1", false, false},
		{"", "0", false, false},
		{".5", "0.5", false, false},
		{"5.", "5", false, false},
		{" 5", "5", false, false},
		{"NaN", "0", false, false},
	}
	for _, testCase := range cases {
		equal, ok := Equal(testCase.left, testCase.right)
		if equal != testCase.equal || ok != testCase.ok {
			t.Errorf("Equal(%q, %q) = %v, %v; se esperaba %v, %v",
				testCase.left, testCase.right, equal, ok, testCase.equal, testCase.ok)
		}
	}
}
