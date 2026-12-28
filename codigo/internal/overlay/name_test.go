package overlay

import "testing"

func TestIsGameExe(t *testing.T) {
	for _, c := range []struct {
		name, configured string
		want             bool
	}{
		{"ReNascido.exe", "", true},
		{"Reverse.exe", "", true},
		{"Outro Nome.exe", "Outro Nome.exe", true},
		{"Outro Nome.exe", "Reverse.exe", false},
		{"other.exe", "", false},
	} {
		if got := isGameExe(c.name, c.configured); got != c.want {
			t.Errorf("%q/%q: %v", c.name, c.configured, got)
		}
	}
}
