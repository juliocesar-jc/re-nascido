package overlay

import (
	"time"

	"renascido/internal/canvas"
	"renascido/internal/gamepad"
)

// The controller. The game goes on reading it while the panel is open, so the panel opens with two buttons that no
// one presses together while playing and that open nothing in the game, and only after they are held for a moment.

// Chords are the shortcuts the player can choose, and the buttons to hold. "view_menu" is from before: those buttons also
// open the pause menu of the game, where the d-pad then walks to "leave the match". Who has it saved gets the sticks.
var Chords = map[string]uint16{"sticks": gamepad.L3 | gamepad.R3, "view_menu": gamepad.L3 | gamepad.R3}

const (
	DefaultChord = "sticks"
	chordFor     = 300 * time.Millisecond
)

// ValidChord reports whether c can be saved as the shortcut of the controller.
func ValidChord(c string) bool { return Chords[c] != 0 || c == Off }

// chordName is how a shortcut is drawn, for a controller of an Xbox or, with ps, of a PlayStation.
func chordName(chord string, ps int) string {
	if Chords[chord] == 0 {
		return ""
	}
	return canvas.Sticks(ps)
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
	k := map[int]int{gamepad.Up: canvas.KeyUp, gamepad.Down: canvas.KeyDown, gamepad.Left: canvas.KeyLeft, gamepad.Right: canvas.KeyRight}[s.Way()]
	for _, b := range []struct {
		button uint16
		key    int
	}{{gamepad.A, canvas.KeyOK}, {gamepad.B, canvas.KeyBack}, {gamepad.LB, canvas.KeyPrev}, {gamepad.RB, canvas.KeyNext}, {gamepad.X, canvas.KeyExtra}} {
		if k == 0 && s.Buttons&b.button != 0 {
			k = b.key
		}
	}
	switch {
	case k == 0:
		p.held, p.wait = 0, false
	case !open || p.wait:
	case k != p.held:
		p.held, p.repeat = k, now.Add(400*time.Millisecond)
		return k
	case k <= canvas.KeyRight && now.After(p.repeat):
		p.repeat = now.Add(110 * time.Millisecond)
		return k
	}
	return 0
}
