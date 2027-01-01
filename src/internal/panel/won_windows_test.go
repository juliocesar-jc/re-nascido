package panel

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"renascido/internal/achievements"
	"renascido/internal/tracker"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == achievements.Argument { // this test program playing the part of the launcher's copy
		os.Exit(achievements.Helper(os.Args[2:], os.Stdout))
	}
	if len(os.Args) > 1 && os.Args[1] == "a-game" { // and of the game: it stays open until it is closed
		io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// The whole way of an achievement outside Steam, with a real emulator (RENASCIDO_STEAM_API=<folder with its
// steam_api64.dll>, copied, never changed): the "game" asks it for one, and the launcher sees and keeps it.
func TestWonInAMatch(t *testing.T) {
	from := os.Getenv("RENASCIDO_STEAM_API")
	if from == "" {
		t.Skip()
	}
	dir := t.TempDir()
	put := func(name string, b []byte, err error) {
		t.Helper()
		if err == nil {
			err = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name), b, 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	dll, err := os.ReadFile(filepath.Join(from, "steam_api64.dll"))
	put("steam_api64.dll", dll, err)
	me, err := os.ReadFile(os.Args[0])
	put("JogoDeTeste.exe", me, err)
	put("steam_settings/configs.user.ini", []byte("[user::saves]\nlocal_save_path=./saves\n"), nil)
	put("steam_settings/steam_appid.txt", []byte("1236300"), nil)
	put("saves/1236300/remote/win64_save/data00-1.bin", []byte("save"), nil)

	p := &Panel{Root: t.TempDir()}
	exe := filepath.Join(dir, "JogoDeTeste.exe")
	p.useSource(Settings{Source: "external", GameExe: exe})
	t.Cleanup(func() { p.useSource(Settings{}) })
	p.describe() // as before the game opens
	game := exec.Command(exe, "a-game")
	in, _ := game.StdinPipe()
	if err := game.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { in.Close(); game.Wait() }()
	for i := 0; !tracker.GameRunning(); i++ {
		if time.Sleep(50 * time.Millisecond); i > 100 {
			t.Fatal("the game was not seen")
		}
	}
	playing = tracker.GameRunning
	defer func() { playing = func() bool { return false } }()
	go p.watchWon()
	time.Sleep(3 * wonEach) // it learns what was already won: nothing
	if _, err := (achievements.Steam{Exe: os.Args[0], Dir: dir}).Set(map[string]bool{"9": true}); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		l, err := p.wonKept().List()
		if err == nil && l[8].Earned && l[8].When > 0 {
			return
		}
		if time.Now().After(end) {
			game, _ := p.wonOutside(dir).List()
			t.Fatal("the launcher did not see it. Its list:", l, "the game's:", game)
		}
	}
}
