package panel

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"renascido/internal/navmake"
	"renascido/internal/tracker"
)

// RENASCIDO_JOGO=<game folder> turns the server on in an empty folder: the maps for the bots are made out of that game,
// the same as the good ones in RENASCIDO_MAPAS. A folder that is not the game keeps the bots, and the server, off.
func TestStartMakesTheMaps(t *testing.T) {
	game := os.Getenv("RENASCIDO_JOGO")
	if game == "" || tracker.GameRunning() {
		t.Skip()
	}
	start := func(exe string) (*Panel, string) {
		p := &Panel{Root: t.TempDir()}
		if err := os.CopyFS(p.r().Path("config/templates"), os.DirFS("../../config/templates")); err != nil {
			t.Fatal(err)
		}
		p.useSource(Settings{Source: "external", GameExe: exe})
		s := p.load()
		s.Port, s.Mode, s.Bots = 5397, "host", 5
		return p, p.start(s)
	}
	t.Cleanup(func() { (&Panel{}).useSource(Settings{}) })
	exes, _ := filepath.Glob(filepath.Join(game, "*.exe"))
	p, res := start(exes[0])
	defer p.stop()
	if res != started || !navmake.Ready(p.r().Nav()) {
		t.Fatal(res)
	}
	p.stop()
	log, _ := os.ReadFile(p.r().Logs("server_stdout.log"))
	for _, l := range strings.Split(string(log), "\n") {
		if strings.Contains(l, "nav grids ready") {
			t.Log(l)
		}
	}
	if good := os.Getenv("RENASCIDO_MAPAS"); good != "" {
		made, _ := filepath.Glob(filepath.Join(p.r().Nav(), "*.json"))
		for _, m := range made {
			a, _ := os.ReadFile(m)
			b, _ := os.ReadFile(filepath.Join(good, filepath.Base(m)))
			t.Log(filepath.Base(m), "igual:", bytes.Equal(a, b))
			if !bytes.Equal(a, b) {
				t.Error(m)
			}
		}
	}
	other := filepath.Join(t.TempDir(), "x.exe")
	os.WriteFile(other, nil, 0o644)
	q, res := start(other)
	defer q.stop()
	if !strings.HasPrefix(res, "não ligou: os mapas") || q.running() {
		t.Error(res)
	}
}
