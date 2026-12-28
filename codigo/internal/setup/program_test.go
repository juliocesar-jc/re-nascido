package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, file, text string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(file), 0o755)
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTrimOption(t *testing.T) {
	b, err := os.ReadFile("exemplo.vdf")
	if err != nil {
		t.Fatal(err)
	}
	clean := string(b)
	if got, err := trimOption(clean); err != nil || got != clean {
		t.Fatal("changed a file without our option", err)
	}
	nl := "\n"
	if strings.Contains(clean, "\r\n") {
		nl = "\r\n"
	}
	at := `"LastPlayed"		"1"`
	with := func(v string) string { return strings.Replace(clean, at, at+nl+`						"LaunchOptions"		"`+v+`"`, 1) }
	if got, err := trimOption(with("/Rebe/HjmUriStr:http://26.1.2.3:5080")); err != nil || strings.TrimRight(got, "\r") == "" || strings.ReplaceAll(got, "\r", "") != strings.ReplaceAll(clean, "\r", "") {
		t.Error("the file is not as it was before the option", err)
	}
	if got, _ := trimOption(with("-novid /Rebe/HjmUriStr:http://26.1.2.3:5080 -fps")); got != with("-novid -fps") {
		t.Error("the player's own options changed")
	}
	other := strings.Replace(clean, `"-novid"`, `"/Rebe/HjmUriStr:http://26.1.2.3:5080"`, 1)
	if got, _ := trimOption(other); got != other {
		t.Error("changed another game")
	}
	for _, bad := range []string{"{", "}", `"a" { "b" "c"`} {
		if _, err := trimOption(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	steam := t.TempDir()
	f := filepath.Join(steam, "userdata", "1", "config", "localconfig.vdf")
	before := with("/Rebe/HjmUriStr:http://26.1.2.3:5080")
	write(t, f, before)
	if err := dropOldOption(steam); err != nil {
		t.Fatal(err)
	}
	kept, _ := os.ReadFile(f + ".antes-do-RE-NASCIDO")
	now, _ := os.ReadFile(f)
	if string(kept) != before || strings.Contains(string(now), "HjmUriStr") {
		t.Error("no backup, or the option is still there")
	}
}

func TestVisual(t *testing.T) {
	game := t.TempDir()
	pak := filepath.Join(game, visualPak)
	if err := AddVisual(game); err != nil || !HasVisual(game) {
		t.Fatal(err)
	}
	if fi, err := os.Stat(pak); err != nil || fi.Size() != 21989788 { // the one in every release since 1.0.0-rc2
		t.Error("size of the look:", fi, err)
	}
	if err := RemoveVisual(game); err != nil || exists(pak) || HasVisual(game) {
		t.Error("still there", err)
	}
	write(t, pak, "another mod")
	if AddVisual(game) != ErrOtherMod || RemoveVisual(game) != nil {
		t.Error("touched another mod")
	}
	if b, _ := os.ReadFile(pak); string(b) != "another mod" {
		t.Error("changed another mod")
	}
}

func TestPlaceAndSweep(t *testing.T) {
	exe, dir := filepath.Join(t.TempDir(), "download.exe"), filepath.Join(t.TempDir(), "RE-Nascido")
	write(t, exe, "one")
	if err := place(exe, dir); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "config", "panel_settings.json"), "{}")
	write(t, exe, "two")
	if err := place(exe, dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ProgramFile)); string(b) != "two" || !exists(filepath.Join(dir, "config", "panel_settings.json")) {
		t.Error("the update lost something")
	}
	write(t, filepath.Join(dir, keptSave, "save"), "progress")
	if err := Sweep(dir); err != nil || exists(filepath.Join(dir, ProgramFile)) || !exists(filepath.Join(dir, keptSave, "save")) {
		t.Error("the progress must stay, and only it", err)
	}
	if err := place(exe, dir); err != nil {
		t.Error("cannot install again next to the kept progress:", err)
	}
	mine := t.TempDir()
	write(t, filepath.Join(mine, "photo.jpg"), "x")
	if place(exe, mine) == nil || Sweep(mine) == nil || !exists(filepath.Join(mine, "photo.jpg")) {
		t.Error("used a folder of the player")
	}
}
