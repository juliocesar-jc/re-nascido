package panel

import (
	"errors"
	"os"
	"path/filepath"
	"renascido/internal/setup"
	"strings"
	"testing"
	"time"

	"renascido/internal/achievements"
)

// What was won stays with the launcher, and what the player locked again does not come back.
func TestWonIsKept(t *testing.T) {
	p := &Panel{Root: t.TempDir()}
	game := t.TempDir()
	t.Setenv("APPDATA", t.TempDir())
	os.MkdirAll(filepath.Join(game, "steam_settings"), 0o755)
	list := p.wonOutside(game)
	if list == p.wonKept() {
		t.Fatal("the emulator has a list of its own")
	}
	list.Set(map[string]bool{"3": true}, time.Unix(100, 0)) // won in a match
	if err := p.restoreWon(game); err != nil {
		t.Fatal(err)
	}
	os.Remove(list.Path) // erased with the emulator's things
	if err := p.restoreWon(game); err != nil {
		t.Fatal(err)
	}
	l, _ := list.List()
	if l[2] != (achievements.State{ID: "3", Earned: true, When: 100}) {
		t.Error("lost:", l[2])
	}
	if n := p.wonNotice(game, "3", l); n.N != 1 || n.Of != achievements.Count || n.Title != "Acaba com Eles" || n.About == "" || n.Pic != nil {
		t.Errorf("%+v", n)
	}
}

// The Premium Pass and the packs go in before every opening of the game, and a failure is told and does not stop it.
func TestReady(t *testing.T) {
	game := t.TempDir()
	t.Setenv("APPDATA", t.TempDir())
	os.WriteFile(filepath.Join(game, "Jogo.exe"), nil, 0o644)
	os.WriteFile(filepath.Join(game, "re_chunk_000.pak"), nil, 0o644)
	p := &Panel{Root: t.TempDir()}
	p.useSource(Settings{Source: "external", GameExe: filepath.Join(game, "Jogo.exe")})
	old := refresh
	t.Cleanup(func() { refresh = old; p.useSource(Settings{}) })
	asked, fail := "", error(nil)
	var which setup.Packs
	refresh = func(dir string, packs setup.Packs) error {
		asked, which = dir, packs
		return fail
	}
	if note := p.ready(); note != "" || asked != game || which != setup.AllPacks {
		t.Errorf("%q, %q", note, asked)
	}
	fail = errors.New("Feche o jogo.")
	if note := p.ready(); !strings.Contains(note, "não foram liberados agora: Feche o jogo.") {
		t.Error(note)
	}
	if err := os.CopyFS(p.r().Path("config/templates"), os.DirFS("../../config/templates")); err != nil {
		t.Fatal(err)
	}
	s := p.load() // one by one; with nothing chosen there is nothing to tell
	s.NoPacks = true
	if err := p.apply(s); err != nil {
		t.Fatal(err)
	}
	if p.ready(); which != (setup.Packs{Pass: true}) {
		t.Error(which)
	}
	s.NoPass = true
	if err := p.apply(s); err != nil {
		t.Fatal(err)
	}
	if note := p.ready(); note != "" || which != (setup.Packs{}) {
		t.Error(note, which)
	}
}
