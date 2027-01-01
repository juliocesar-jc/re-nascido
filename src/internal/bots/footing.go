package bots

import (
	"math"

	"renascido/internal/nav"
)

// At the edge of a map a body that is being thrown, held or executed is now and then somewhere else for a while: the game
// tries places for it against the wall, far off the map too, and the tracker may believe one (tracker/steady.go). What a
// bot says of its own body is where the game then puts it, so a bot with no say over its body only ever gives back a
// place on the ground that the body can have got to.
//
// An execution holds two bodies. The creature used to let go of its victim's place the moment the victim's health was
// gone: it took the next target and walked on, with the victim in its hands, and into the wall if that was the way.

const (
	footLeap  = 2.5 // m between two readings that no throw covers
	footStand = 0.5 // s a body has to stay where it leapt to before that is believed
	footCells = 2   // cells round a body where there has to be a floor: walls and rails are wide in the grid
	footTall  = 1.5 // m above or below it
	finishFor = 2.5 // s an execution holds the creature, at the most
	finishHit = 1.5 // s after its last blow in which a victim that goes down is its own
	finishFar = 3.2 // m
	finishOdd = 1   // health of a victim that is only held up to be finished
	roomFront = 1.6 // m a victim needs in front of the creature
	roomBack  = 1.2 // m the creature gives way for that, at the most
	roomSpeed = 2.0 // m/s
)

// footing is the last good place of a bot's body.
type footing struct {
	name  string
	good  *nav.Vec
	leapt nav.Vec // where it seems to be instead,
	since float64 // since when (0 = it does not)
	said  bool    // it is in the log
}

// floor tells whether there is ground at p. Where there is no grid, everywhere is.
func floor(m *nav.Map, p nav.Vec) bool {
	if m == nil {
		return true
	}
	_, ok := m.NodeAt(p, footCells, footTall)
	return ok
}

func apart(a, b nav.Vec) float64 { return math.Hypot(math.Hypot(a[0]-b[0], a[1]-b[1]), a[2]-b[2]) }

// keep takes a reading of the body and gives back the place to believe. free = the bot moves it itself, and
// may be anywhere.
func (f *footing) keep(m *nav.Map, name string, p nav.Vec, t float64, free bool) nav.Vec {
	if f.name != name {
		*f = footing{name: name}
	}
	ground := floor(m, p)
	if free || f.good == nil || ground && apart(p, *f.good) <= footLeap { // brain/stray.go walks a free one back
		f.good, f.since = &p, 0
		return p
	}
	if f.since == 0 || apart(p, f.leapt) > footLeap {
		f.since = t
	}
	f.leapt = p
	if ground && t-f.since >= footStand {
		f.good, f.since = &p, 0
		return p
	}
	return *f.good
}

// finish is the execution a creature is in the middle of.
type finish struct {
	slot   int     // whom it hit last,
	hit    float64 // and when
	victim string  // the body it is finishing ("" = none),
	since  float64 // since when,
	done   string  // and the last one it finished
	from   nav.Vec // where the creature stood then,
	back   float64 // and how many m it has given way
}

// struck notes a blow.
func (f *finish) struck(slot int, t float64) { f.slot, f.hit = slot, t }

// on tells whether the creature at p has a victim in its hands at t.
func (f *finish) on(p nav.Vec, slots map[int]SlotPos, t float64) bool {
	s, ok := slots[f.slot]
	held := ok && s.HasHP && s.HP <= finishOdd && s.Down
	if f.victim != "" {
		if held && s.Name == f.victim && t-f.since < finishFor {
			return true
		}
		f.done, f.victim = f.victim, ""
		return false
	}
	if !held || s.Name == f.done || f.hit == 0 || t-f.hit > finishHit || apart(p, nav.Vec{s.X, s.Y, s.Z}) > finishFar {
		return false
	}
	f.victim, f.since, f.from, f.back = s.Name, t, p, 0
	return true
}

// room is where the creature at p, facing yaw, should be: with a wall where its victim goes it backs off, a little at a
// time, for as long as there is ground behind it.
func (f *finish) room(m *nav.Map, p nav.Vec, yaw, dt float64) nav.Vec {
	if m == nil {
		return p
	}
	// Counted from where it began: the body may follow.
	dx, dz := math.Sin(yaw), math.Cos(yaw)
	at := func(d float64) nav.Vec { return nav.Vec{f.from[0] + dx*d, f.from[1], f.from[2] + dz*d} }
	_, front := m.NodeAt(at(roomFront-f.back), 0, footTall)
	if !front && f.back < roomBack && m.HasFloor(at(-roomFront), footTall) {
		f.back = math.Min(roomBack, f.back+roomSpeed*dt)
	}
	if f.back == 0 {
		return p
	}
	if to := at(-f.back); m.HasFloor(to, footTall) {
		return to
	}
	return p
}
