package assets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What the program unpacks is whole, under the names the rest of it looks for, and what is there already stays.
func TestExtract(t *testing.T) {
	root := t.TempDir()
	kept := filepath.Join(root, "data", "game", "loadouts.json")
	os.MkdirAll(filepath.Dir(kept), 0o755)
	os.WriteFile(kept, []byte("the player's"), 0o644)
	n, err := Extract(root)
	if err != nil || n == 0 {
		t.Fatal(n, err)
	}
	if b, _ := os.ReadFile(kept); string(b) != "the player's" {
		t.Error("a file of the player was replaced")
	}
	b, err := os.ReadFile(filepath.Join(root, "data", "recordings", "host_timer7_f2722fd2.log"))
	if err != nil || len(b) != 251853 || !strings.HasPrefix(string(b), "[20") {
		t.Error("the recorded match did not come out whole:", len(b), err)
	}
	if again, _ := Extract(root); again != 0 {
		t.Error("unpacked again:", again)
	}
}
