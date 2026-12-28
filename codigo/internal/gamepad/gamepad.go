// Package gamepad reads an Xbox style controller, for the launcher and for the panel over the game.
package gamepad

import "time"

// Buttons, as Windows numbers them.
const (
	Up    = 0x1
	Down  = 0x2
	Left  = 0x4
	Right = 0x8
	Menu  = 0x10
	View  = 0x20
	L3    = 0x40
	R3    = 0x80
	LB    = 0x100
	RB    = 0x200
	A     = 0x1000
	B     = 0x2000
	X     = 0x4000
	Y     = 0x8000
)

const tilt = 18000 // how far a stick goes to count as pressed

// State is a controller at one moment.
type State struct {
	Buttons uint16
	X, Y    int16 // the left stick; up and right are positive
}

// Way is the direction held, on the pad or on the left stick: Up, Down, Left, Right or 0.
func (s State) Way() int {
	switch b := s.Buttons; {
	case b&Up != 0 || s.Y > tilt:
		return Up
	case b&Down != 0 || s.Y < -tilt:
		return Down
	case b&Left != 0 || s.X < -tilt:
		return Left
	case b&Right != 0 || s.X > tilt:
		return Right
	}
	return 0
}

// Reader finds the controller in use among the four Windows knows.
type Reader struct {
	at   uint32
	on   bool
	next time.Time // when to look again: asking for one that is not there is slow
}

const lookEach = 3 * time.Second

// Read returns the controller as it is now; ok = false when there is none.
func (r *Reader) Read(now time.Time) (s State, ok bool) {
	if r.on {
		if s, ok = read(r.at); ok {
			return s, true
		}
		r.on, r.next = false, now
	}
	if now.Before(r.next) {
		return State{}, false
	}
	for r.at = 0; r.at < 4; r.at++ {
		if s, ok = read(r.at); ok {
			r.on = true
			return s, true
		}
	}
	r.next = now.Add(lookEach)
	return State{}, false
}
