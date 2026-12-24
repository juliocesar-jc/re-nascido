package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindSave(t *testing.T) {
	dir := t.TempDir()
	put := func(p ...string) string {
		f := filepath.Join(append([]string{dir}, p...)...)
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	put("data00-1.bin") // not in a save folder
	put("Profile", "SavesBackup", "win64_save", "data00-1.bin")
	if f, err := findSave(dir); err == nil {
		t.Error("took", f)
	}
	want := put("Profile", "X", "Saves", "win64_save", "data00-1.bin")
	if f, err := findSave(dir); err != nil || f != want {
		t.Error(f, err)
	}
	put("Profile", "Y", "Saves", "win64_save", "data00-1.bin")
	if f, err := findSave(dir); err == nil {
		t.Error("guessed", f)
	}
}
