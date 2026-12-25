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

func TestEmulatorSave(t *testing.T) {
	put := func(b string, p ...string) string {
		f := filepath.Join(p...)
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	roaming, dir, plain := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("APPDATA", roaming)
	old := put("", dir, "Profile", "X", "Saves", "win64_save", "data00-1.bin")
	put("[user::general]\naccount_name=A\n# local_save_path=x\n", dir, "steam_settings", "configs.user.ini")
	if f, err := ExternalSave(dir); err == nil {
		t.Error("took the old save", f)
	}
	found.dir = "" // forget the failure
	want := put("", roaming, "GSE Saves", AppID, "remote", "win64_save", "data00-1.bin")
	if f, err := ExternalSave(dir); err != nil || f != want {
		t.Error(f, err)
	}
	if f, err := ExternalSave(plain); err == nil {
		t.Error("another game's save, for a folder without the emulator:", f)
	}
	found.dir = ""
	put("local_save_path=./Profile\n", dir, "steam_settings", "configs.user.ini")
	if f, err := ExternalSave(dir); err != nil || f != old {
		t.Error(f, err)
	}
}
