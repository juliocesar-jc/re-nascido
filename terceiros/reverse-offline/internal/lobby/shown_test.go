package lobby

import "testing"

// Both were read off the game's own screen.
func TestShown(t *testing.T) {
	for keyword, want := range map[string]string{"3083": "3083E", "1390": "1390Y"} {
		if got := Shown(keyword); got != want {
			t.Errorf("%s: %s, want %s", keyword, got, want)
		}
	}
}
