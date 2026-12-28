package overlay

import (
	"time"

	"renascido/internal/keeper"
	"renascido/internal/logx"
)

// The game opens with a few logos and a notice about saving, one after another, and each goes away when the player
// presses a key. For the player who asked (Options, "Pular a abertura do jogo") the logos are not shown at all
// (keeper.SkipLogos) and for the rest we press that key: Space, a few
// times a second, only while the game is the window in front. Space also means "Jogar" on the title screen, and
// in the menu it would pick the first item, so we stop the moment the game says the player is past the title
// (keeper.PastTitle). While that cannot be told we press nothing: a game we do not know opens as it always did.
const (
	vkSpace    = 0x20
	introEvery = 300 * time.Millisecond
	introFor   = 75 * time.Second // from when the window appears; the opening takes about 30 s untouched
	introWait  = 90 * time.Second // for the window to appear
)

// watchIntro notices each game that opens while we run. One that was already open keeps its keys to itself.
func (o *Overlay) watchIntro() {
	seen := gamePIDs()
	for {
		time.Sleep(500 * time.Millisecond)
		open := gamePIDs()
		for pid := range seen {
			if !open[pid] {
				delete(seen, pid)
			}
		}
		for pid := range open {
			if seen[pid] {
				continue
			}
			seen[pid] = true
			if s, _, _ := o.state(); s.SkipIntro {
				go o.skipIntro(pid)
			}
		}
	}
}

func (o *Overlay) skipIntro(pid uint32) {
	if !o.skipping.CompareAndSwap(false, true) {
		return
	}
	defer o.skipping.Store(false)
	// The logos first: the game is told not to show them at all, which has to happen in the few seconds before it
	// gets to them. The key below still takes care of the notice and the title, and of the logos if this was late.
	go func() {
		for try := 0; try < 40 && gamePIDs()[pid]; try++ {
			msg, ok := keeper.SkipLogos(pid)
			if ok {
				logx.Log("intro", "game %d: %s", pid, msg)
				return
			}
			time.Sleep(150 * time.Millisecond)
		}
	}()
	var game uintptr
	for end := time.Now().Add(introWait); game == 0; time.Sleep(250 * time.Millisecond) {
		if game = findGameWindow(); game == 0 && time.Now().After(end) {
			return
		}
	}
	scan, _, _ := pScanCode.Call(vkSpace, 0, 0)
	if scan == 0 {
		scan = 0x39
	}
	for end := time.Now().Add(introFor); time.Now().Before(end); time.Sleep(introEvery) {
		if !gamePIDs()[pid] {
			return
		}
		past, known := keeper.PastTitle(pid)
		if past {
			return
		}
		if front, _, _ := pGetForeground.Call(); !known || front != game || o.open.Load() {
			continue // nothing to go by, or the player is somewhere else and the key would go there
		}
		if press(vkSpace, scan, false) {
			time.Sleep(keyPause)
			press(vkSpace, scan, true)
		}
	}
}
