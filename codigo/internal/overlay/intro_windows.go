package overlay

import "time"

// The game opens with a few logos, one after another, and each goes away when the player presses a key. For the player
// who asked (Options, "Pular a abertura do jogo") we press that key: Space, a few times a second, only while the game
// is the window in front, from when its window appears until the logos are over. On the title screen Space does
// nothing, so a tap too many is harmless.
const (
	vkSpace    = 0x20
	introEvery = 300 * time.Millisecond
	introFor   = 30 * time.Second // from when the window appears; the logos take less, even on a slow disk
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
				go o.skipIntro()
			}
		}
	}
}

func (o *Overlay) skipIntro() {
	if !o.skipping.CompareAndSwap(false, true) {
		return
	}
	defer o.skipping.Store(false)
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
		if len(gamePIDs()) == 0 {
			return
		}
		if front, _, _ := pGetForeground.Call(); front != game || o.open.Load() {
			continue // the player is somewhere else: the key would go there
		}
		if press(vkSpace, scan, false) {
			time.Sleep(keyPause)
			press(vkSpace, scan, true)
		}
	}
}
