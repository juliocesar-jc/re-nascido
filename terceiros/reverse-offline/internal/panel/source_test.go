package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"reverse-offline/internal/setup"
	"reverse-offline/internal/tracker"
)

func TestSetSource(t *testing.T) {
	defer tracker.SetGameExe(tracker.GameExe())
	p := &Panel{Root: t.TempDir()}
	tpl := p.r().Template("host")
	os.MkdirAll(filepath.Dir(tpl), 0o755)
	os.WriteFile(tpl, []byte("{}"), 0o644)
	game := t.TempDir()
	if _, err := p.setSource(true, false, game); err == nil || p.source().External || p.load().Source != "" {
		t.Error("took a folder without the game")
	}
	exe := filepath.Join(game, "Jogo de Teste.exe")
	os.WriteFile(filepath.Join(game, "re_chunk_000.pak"), nil, 0o644)
	os.WriteFile(exe, []byte("..H\x00j\x00m\x00U\x00r\x00i\x00S\x00t\x00r\x00.."), 0o644)
	if _, err := p.setSource(true, false, game); err != nil || p.source() != (setup.Source{External: true, Exe: exe}) || tracker.GameExe() != "Jogo de Teste.exe" {
		t.Error(err, p.source(), tracker.GameExe())
	}
	old := saveFile
	defer func() { saveFile = old }()
	saveFile = func() (string, uint32, error) { t.Error("the Steam save was looked at"); return "", 0, os.ErrNotExist }
	if _, err := p.maxOn(); err == nil || p.maxed() || p.refill() != "" {
		t.Error("there is no save in the folder")
	}
	saveFile = old
	// the page saves its settings without the source, and cannot set a program to run
	s := p.clean(map[string]any{"source": "steam", "game_exe": "C:\\x.exe"})
	if s.Source != setup.SourceExternal || s.GameExe != exe {
		t.Errorf("%+v", s)
	}
	if _, err := p.setSource(false, false, ""); err != nil || p.source().External || tracker.GameExe() != "Reverse.exe" {
		t.Error(err, p.source())
	}
	if needsRestart(s, p.load()) {
		t.Error("the source asks for a restart of the server")
	}
	if _, err := p.setSource(true, false, ""); err != nil || p.source().Exe != exe { // remembered, nothing is asked
		t.Error(err, p.source())
	}
	os.Remove(exe)
	if l := p.launch(5080); !strings.Contains(l, "não abriu") {
		t.Error(l)
	}
}

func TestExternalResults(t *testing.T) {
	for want, v := range map[string]setup.View{
		"bad":        {External: true},
		"ok ok ok":   {External: true, Game: "x", Visual: true},
		"ok warn ok": {External: true, Game: "x"},
	} {
		var s []string
		for _, r := range gameResults(v, 5080) {
			s = append(s, r.State)
		}
		if got := strings.Join(s, " "); got != want {
			t.Errorf("%+v: %s, want %s", v, got, want)
		}
	}
}
