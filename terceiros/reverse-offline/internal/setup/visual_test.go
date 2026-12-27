package setup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestVisualMarkerDoesNotTrustForeignPak(t *testing.T) {
	game := t.TempDir()
	pak := filepath.Join(game, visualPak)
	marker := filepath.Join(game, visualMarker)
	os.WriteFile(pak, []byte("someone else's mod"), 0o644)
	os.WriteFile(marker, []byte(visualNote+visualVersion+".\r\n"), 0o644)
	if HasVisual(game) {
		t.Fatal("a marker made a foreign pak look like ours")
	}
	if err := RemoveVisual(game); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(pak); err != nil || string(b) != "someone else's mod" {
		t.Fatal("RemoveVisual touched a foreign pak", err)
	}
	if err := AddVisual(game); !errors.Is(err, ErrOtherMod) {
		t.Fatalf("AddVisual on foreign pak: %v", err)
	}
	if b, _ := os.ReadFile(pak); string(b) != "someone else's mod" {
		t.Fatal("AddVisual replaced a foreign pak")
	}
}

func TestVisualMissingPakNotInstalled(t *testing.T) {
	game := t.TempDir()
	os.WriteFile(filepath.Join(game, visualMarker), []byte(visualNote+visualVersion+".\r\n"), 0o644)
	if HasVisual(game) {
		t.Fatal("marker without pak reported as installed")
	}
}
