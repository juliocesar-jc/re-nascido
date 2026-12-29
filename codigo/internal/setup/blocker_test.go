package setup

import (
	"os"
	"path/filepath"
	"testing"
)

// What early versions left in the game folder goes away, and the game's own DLL comes back, also without the marker.
func TestOldBlockerGoesAway(t *testing.T) {
	for _, marker := range []bool{true, false} {
		game := t.TempDir()
		put := func(name, text string) { os.WriteFile(filepath.Join(game, name), []byte(text), 0o644) }
		put(dllName, "a wrapper that calls steam_api64_o.dll")
		put(origName, "the original")
		put(iniName, "")
		if marker {
			put(markerName, "")
		}
		if _, err := UninstallBlocker(game); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(filepath.Join(game, dllName)); string(b) != "the original" {
			t.Errorf("marker %v: the original did not come back: %q", marker, b)
		}
		if left, _ := os.ReadDir(game); len(left) != 1 {
			t.Errorf("marker %v: something was left behind: %v", marker, left)
		}
	}
	game := t.TempDir()
	os.WriteFile(filepath.Join(game, dllName), []byte("untouched"), 0o644)
	if msg, err := UninstallBlocker(game); err != nil || msg != "was not installed" {
		t.Error(msg, err)
	}
}
