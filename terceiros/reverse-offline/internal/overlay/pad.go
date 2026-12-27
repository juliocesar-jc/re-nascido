package overlay

import (
	"time"

	"reverse-offline/internal/gamepad"
)

// The controller. The game goes on reading it while the panel is open, so the panel opens with two buttons that no
// one presses together while playing, and only after they are held for a moment.

// Chords are the shortcuts the player can choose, and the buttons to hold.
var Chords = map[string]uint16{"view_menu": gamepad.View | gamepad.Menu, "sticks": gamepad.L3 | gamepad.R3}

const (
	DefaultChord = "view_menu"
	chordFor     = 500 * time.Millisecond
)

// ValidChord reports whether c can be saved as the shortcut of the controller.
func ValidChord(c string) bool { return Chords[c] != 0 || c == Off }

// chordName is how a shortcut is written. The sticks are called the same everywhere.
func chordName(chord string) string {
	return map[string]string{"view_menu": "View + Menu", "sticks": "L3 + R3"}[chord]
}

// What the player did with the controller: a key of the panel, or this.
const padToggle = -1

// padWatch turns what is held into one action at a time.
type padWatch struct {
	since  time.Time // when the shortcut began to be held
	done   bool      // it already did its work: let go first
	was    bool      // the panel was open the last time
	wait   bool      // the panel just opened: what is still held is not for it
	held   int
	repeat time.Time
}

// step looks at the controller; 0 = nothing to do. open tells whether the panel is.
func (p *padWatch) step(s gamepad.State, chord string, open bool, now time.Time) int {
	if open != p.was {
		p.was, p.wait, p.held = open, true, 0
	}
	if c := Chords[chord]; c == 0 || s.Buttons&c != c {
		p.since, p.done = time.Time{}, false
	} else if p.since.IsZero() {
		p.since = now
	} else if !p.done && now.Sub(p.since) >= chordFor {
		p.done = true
		return padToggle
	}
	k := map[int]int{gamepad.Up: 0x26, gamepad.Down: 0x28, gamepad.Left: 0x25, gamepad.Right: 0x27}[s.Way()]
	if k == 0 && s.Buttons&gamepad.A != 0 {
		k = 0x0D
	} else if k == 0 && s.Buttons&gamepad.B != 0 {
		k = 0x1B
	}
	switch {
	case k == 0:
		p.held, p.wait = 0, false
	case !open || p.wait:
	case k != p.held:
		p.held, p.repeat = k, now.Add(400*time.Millisecond)
		return k
	case k >= 0x25 && k <= 0x28 && now.After(p.repeat):
		p.repeat = now.Add(110 * time.Millisecond)
		return k
	}
	return 0
}
