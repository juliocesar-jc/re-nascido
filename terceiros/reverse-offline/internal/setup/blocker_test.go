package setup

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"reverse-offline/scripts/steamblock"
)

func TestBlockerMarkerRepairAndRestoreWithoutMarker(t *testing.T) {
	if len(steamblock.DLL) == 0 {
		t.Skip("blocker DLL not in this build")
	}
	game := t.TempDir()
	orig := []byte("original steam dll")
	os.WriteFile(filepath.Join(game, dllName), orig, 0o644)
	if _, err := InstallBlocker(game); err != nil {
		t.Fatal(err)
	}
	// The marker disappearing must not turn the wrapper into an unremovable file.
	os.Remove(filepath.Join(game, markerName))
	if _, err := InstallBlocker(game); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(game, markerName)); err != nil {
		t.Fatal("installer did not recreate the marker", err)
	}
	if _, err := UninstallBlocker(game); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(game, dllName))
	if !bytes.Equal(got, orig) {
		t.Fatal("original DLL was not restored")
	}
}
