package keeper

import (
	"sync"
	"time"

	"renascido/internal/gamepad"
	"renascido/internal/logx"
)

var padTurn sync.Mutex // one game at a time has the controller

// padFeed hands the controller of PlayStation to one game until done.
// drawings says whether that game has the buttons of PlayStation to show.
func padFeed(m memory, base uint64, drawings bool, done <-chan struct{}) {
	if !padTurn.TryLock() {
		return
	}
	defer padTurn.Unlock()
	var s struct {
		Xbox    bool // one of Xbox has the first place: the game stays with it
		Ready   bool // our lines are in the game
		Refused bool // they could not be put there
		Giving  bool // the game is getting the controller

		Big, Small uint8 // how hard it is asked to shake
	}
	defer func() {
		if s.Ready {
			padLeave(m, base)
		}
		padFace(m, base, false)
		gamepad.Shake(0, 0)
	}()
	padFace(m, base, false) // one that closed badly may have left the others there
	drawn := false
	var draw time.Time
	var n uint32
	var look time.Time
	var last gamepad.State
	for {
		now := time.Now()
		pad, there := gamepad.PlayStation(now)
		if there && now.After(look) { // asking Windows is slow: not each time
			look = now.Add(3 * time.Second)
			if x := gamepad.XboxFirst(); x != s.Xbox {
				s.Xbox = x
				logx.Log("pad", "a controller of Xbox has the first place in the game: %v", x)
			}
		}
		give := there && !s.Xbox && !s.Refused
		if give && !s.Ready {
			s.Ready = padReady(m, base)
			s.Refused, give = !s.Ready, s.Ready
			logx.Log("pad", "the game can take a controller of PlayStation: %v", s.Ready)
		}
		if give {
			if gamepad.Busy() { // the panel is open: the game must not move with what is for it
				pad = gamepad.State{PS: pad.PS}
			}
			if pad != last || n == 0 {
				last = pad
				n++
			}
			if drawings && !drawn && now.After(draw) { // a game that is still opening has no texts
				draw = now.Add(time.Second)
				var text string
				if text, drawn = padFace(m, base, true); drawn {
					logx.Log("pad", "the game draws the buttons of PlayStation (%q)", text)
				}
			}
			give = padTell(m, base, n, pad)
		} else if s.Giving {
			padLeave(m, base)
			padFace(m, base, false)
			drawn = false
		}
		wait := 250 * time.Millisecond
		if give {
			s.Big, s.Small = padShaking(m, base)
			gamepad.Shake(s.Big, s.Small)
			wait = 12 * time.Millisecond // what the game asks for does not call us
		} else if s.Giving {
			s.Big, s.Small = 0, 0
			gamepad.Shake(0, 0)
		}
		if give != s.Giving {
			s.Giving = give
			logx.Log("pad", "the game has the controller of PlayStation %d: %v", pad.PS, give)
		}
		select {
		case <-done:
			return
		case <-gamepad.Moved():
		case <-time.After(wait):
		}
	}
}
