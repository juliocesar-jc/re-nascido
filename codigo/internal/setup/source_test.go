package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindExe(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bad := func(why, d string) {
		t.Helper()
		if exe, err := FindExe(d); err == nil {
			t.Errorf("%s: accepted %s", why, exe)
		}
	}
	bad("empty", "")
	bad("relative", "jogo")
	bad("network", `\\pc\jogo`)
	put("ACrash.exe", "nothing here")
	bad("no pak", dir)
	put(mainPak, "x")
	bad("no game program", dir)
	put("notes.txt", string(serverOption))
	bad("not a program", dir)
	put("Outro Nome.exe", strings.Repeat("x", 1<<20-5)+string(serverOption)) // split between two reads
	if exe, err := FindExe(" " + dir + " "); err != nil || exe != filepath.Join(dir, "Outro Nome.exe") {
		t.Error(exe, err)
	}
	if err := CheckGameDir(dir); err != nil {
		t.Error(err)
	}
	put(gameExe, "x")
	if exe, err := FindExe(dir); err != nil || exe != filepath.Join(dir, gameExe) {
		t.Error(exe, err)
	}
}

func TestSource(t *testing.T) {
	for _, c := range []struct {
		source, exe, installer string
		want                   Source
	}{
		{"", "", "", Source{}},
		{"", "", "i.exe", Source{true, "i.exe"}},
		{SourceSteam, "p.exe", "i.exe", Source{}},
		{SourceExternal, "p.exe", "i.exe", Source{true, "p.exe"}},
		{SourceExternal, "", "", Source{true, ""}},
	} {
		if got := choose(c.source, c.exe, c.installer); got != c.want {
			t.Errorf("%+v: %+v", c, got)
		}
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "Jogo.exe")
	s := Source{true, exe}
	if _, err := s.Dir(); err == nil || s.Launch(1) == nil {
		t.Error("the program is not there")
	}
	os.WriteFile(exe, []byte("x"), 0o644)
	fakeGame(t, dir)
	if err := AddVisual(dir); err != nil {
		t.Fatal(err)
	}
	if d, err := s.Dir(); err != nil || d != dir || s.ExeName() != "Jogo.exe" || (Source{}).ExeName() != gameExe {
		t.Error(d, err, s.ExeName())
	}
	if v := Look(s); !v.External || v.Game != dir || !v.Visual {
		t.Errorf("%+v", v)
	}
	if v := Look(Source{External: true}); !v.External || v.Game != "" {
		t.Errorf("%+v", v)
	}
}

func TestVisualWithoutMarker(t *testing.T) {
	dir := t.TempDir()
	pak := filepath.Join(dir, visualPak)
	os.WriteFile(pak, []byte("someone else's mod"), 0o644)
	if HasVisual(dir) {
		t.Error("another mod is not ours")
	}
	os.Remove(pak)
	fakeGame(t, dir)
	if err := AddVisual(dir); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(dir, visualMarker))
	if !HasVisual(dir) {
		t.Error("ours, copied without the marker")
	}
}
