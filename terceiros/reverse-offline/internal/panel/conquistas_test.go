package panel

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"

	"reverse-offline/internal/achievements"
	"reverse-offline/internal/save"
	"reverse-offline/internal/setup"
	"reverse-offline/internal/tracker"
)

// In a game from a chosen folder, what the game cleared in its own save reaches the emulator's list and the launcher's
// copy, and what is changed in the launcher goes back into the save and the emulator's list.
func TestWonSyncExternal(t *testing.T) {
	if tracker.GameRunning() {
		t.Skip("game is open")
	}
	// A synthetic save of account 1234567 with achievements 2, 4, 5 and 9 cleared in the game's own list.
	fixture, err := base64.StdEncoding.DecodeString("RFNTUwIAAAADAAAAAwAAAD4TbCjZAIeL9ZIORaDOeN3j5fG69Jihb/+VjoUEaaX/2FP9zY51tObJnN7PNQpS5t3TtJx5thHy9VSlCVmaJYPeakvf38AlTH2Fw9XR4PEbE8jy17WdEpDZByw89luJZ3ve61o3Pzt/D/ScjhZMT0/Q0KUcChNs6ZOoFQMPQaC+wMbwzSIc22BAROPZeyk/zzf1GK3GXuUaAQAAADL1OTM=")
	if err != nil {
		t.Fatal(err)
	}
	const account = 1234567
	p := &Panel{Root: t.TempDir()}
	game := t.TempDir()
	exe := filepath.Join(game, "Jogo.exe")
	if err := os.WriteFile(exe, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(game, "steam_settings"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(game, "steam_settings", "configs.user.ini"), []byte("local_save_path=Profile\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	savePath := filepath.Join(game, "Profile", "remote", "win64_save", "data00-1.bin")
	if err := os.MkdirAll(filepath.Dir(savePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(savePath, fixture, 0o644); err != nil {
		t.Fatal(err)
	}
	p.src = setup.Source{External: true, Exe: exe}

	won := p.wonOutside(game)
	if won.Path == "" || won.Path == p.wonKept().Path {
		t.Fatalf("emulator list not found: %q", won.Path)
	}
	// The fixture has achievements 2, 4, 5 and 9 cleared in the save.
	if err := p.syncWon(game); err != nil {
		t.Fatal(err)
	}
	check := func(earned [achievements.Count]bool) {
		t.Helper()
		for name, l := range map[string]achievements.Local{"emulador": won, "guardado": p.wonKept()} {
			list, err := l.List()
			if err != nil {
				t.Fatal(err)
			}
			for i := range list {
				if list[i].Earned != earned[i] {
					t.Fatalf("%s: conquista %d = %v, esperado %v", name, i+1, list[i].Earned, earned[i])
				}
			}
		}
	}
	want := [achievements.Count]bool{false, true, false, true, true, false, false, false, true, false, false, false}
	check(want)

	// The launcher unlocks 1 and locks 2: the save and both lists follow.
	list, err := p.achievements(map[string]bool{"1": true, "2": false})
	if err != nil {
		t.Fatal(err)
	}
	want[0], want[1] = true, false
	if !list[0].Earned || list[1].Earned {
		t.Fatal(list[0], list[1])
	}
	check(want)
	s, _, err := save.Read(savePath, account)
	if err != nil {
		t.Fatal(err)
	}
	bits, err := s.Cleared()
	if err != nil {
		t.Fatal(err)
	}
	if !bits[0] || bits[1] || !bits[3] || !bits[4] || !bits[8] {
		t.Fatalf("save bits: %v", bits)
	}

	// The game clears 7 while playing, without the emulator knowing; the next sync brings it everywhere.
	s, _, err = save.Read(savePath, account)
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := s.SetCleared(map[int]bool{7: true}); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if err := save.Write(savePath, s.Encode()); err != nil {
		t.Fatal(err)
	}
	if err := p.syncWon(game); err != nil {
		t.Fatal(err)
	}
	want[6] = true
	check(want)

	// The emulator records 12; with the game closed the save follows.
	if err := won.Set(map[string]bool{"12": true}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := p.syncWon(game); err != nil {
		t.Fatal(err)
	}
	want[11] = true
	check(want)
	s, _, err = save.Read(savePath, account)
	if err != nil {
		t.Fatal(err)
	}
	bits, _ = s.Cleared()
	if !bits[11] || !bits[6] || !bits[0] {
		t.Fatalf("save bits after emulator: %v", bits)
	}
}
