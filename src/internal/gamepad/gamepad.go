// Package gamepad reads the controller, of an Xbox or a PlayStation, for the launcher and for the panel over the game.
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
	PS      int   // 4 or 5 for a controller of PlayStation, whose buttons have other names; 0 for the others

	// Only of a controller of PlayStation, for the game: the right stick, and the triggers from 0 to 255.
	RX, RY int16
	LT, RT uint8
}

// join puts together two controllers, or one seen two ways (Steam shows a PlayStation one also as an Xbox one):
// what is held on either is held, and the stick that is further from rest wins.
func join(a, b State) State {
	a.Buttons |= b.Buttons
	far := func(v int16) int { return max(int(v), -int(v)) }
	if far(b.X) > far(a.X) {
		a.X = b.X
	}
	if far(b.Y) > far(a.Y) {
		a.Y = b.Y
	}
	if far(b.RX) > far(a.RX) {
		a.RX = b.RX
	}
	if far(b.RY) > far(a.RY) {
		a.RY = b.RY
	}
	a.LT, a.RT = max(a.LT, b.LT), max(a.RT, b.RT)
	a.PS = max(a.PS, b.PS)
	return a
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

// Reader finds the controller in use among the four Windows knows as of an Xbox, and those of PlayStation.
type Reader struct {
	at   uint32
	on   bool
	next time.Time // when to look again: asking for one that is not there is slow
}

const lookEach = 3 * time.Second

// Read returns the controller as it is now; ok = false when there is none.
func (r *Reader) Read(now time.Time) (State, bool) {
	s, ok := r.xbox(now)
	if p, found := readSony(now); found {
		return join(p, s), true
	}
	return s, ok
}

func (r *Reader) xbox(now time.Time) (s State, ok bool) {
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
