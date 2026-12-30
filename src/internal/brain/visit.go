package brain

import (
	"math"

	"renascido/internal/nav"
)

// Going after a person whom the game put far from everybody. The game chooses where everybody is born. On the police
// station half of the bots are born at the west end, and with those next to them to fight nobody ever went to see about
// the person born at the other end. So the bots agree on who goes: the nearest ones with no fight on their hands, or,
// when everybody has one, the nearest of all after a while. Whoever goes, goes all the way.
const (
	aloneRange    = 24.0 // m: a person with nobody this near is alone on that side of the map
	aloneHeed     = 0.5  // s of that before anybody heeds it,
	alonePatience = 6.0  // and before somebody leaves a fight for it
	visitFor      = 25.0 // s the way may take
	visitEnd      = 14.0 // m from the person, in view, where the usual choices take over again
	visitRest     = 12.0 // s a bot that had to give up does not try again
	visitLook     = 0.25 // s between two looks at whether somebody is alone
	fightRange    = 25.0 // m: an enemy in view this near is a fight
	underFire     = 2.0  // s after losing health during which a bot does not leave where it is
	mostHits      = 3    // times it is hit on the way, from any distance, before it turns to face it
	chased        = 10.0 // m: somebody this near who hits the bot stops it
	callFresh     = 1.0  // s what a bot said about itself is good for
)

// call is what a bot tells the others about itself while a person is alone.
type call struct {
	x, z, t float64
	busy    bool // it is in a fight
	bound   bool // it cannot leave: under fire, a creature on its victim, or one that has just given up
	visit   int  // slot of the person it is on the way to (noTarget: nobody)
}

type loneliness struct{ since, seen float64 }

// calls and lonely are what the bots know in common. teamMu guards them.
var (
	calls  = map[*Brain]call{}
	lonely = map[int]loneliness{}
)

type visitState struct {
	slot  int // noTarget: none
	name  string
	since float64
	rest  float64 // until when it does not go
	look  float64
	hurt  float64 // the last hit it counted on the way,
	hits  int     // and how many
}

// Visiting tells whether the bot is on its way to a person who is alone.
func (b *Brain) Visiting() bool { return b.visit.slot != noTarget }

func (b *Brain) endVisit(rest float64) {
	b.visit.slot, b.visit.rest = noTarget, math.Max(b.visit.rest, rest)
}

func (b *Brain) sees(me nav.Vec, x Body) bool {
	return b.Map == nil || b.Map.LOS(nav.Vec{me[0], me[1] + eyeHeight, me[2]}, nav.Vec{x.X, x.Y + eyeHeight, x.Z})
}

// visiting returns the place in bodies of the person this bot is on the way to, or -1. at is its target there.
func (b *Brain) visiting(now float64, me nav.Vec, bodies []Body, at int) int {
	if b.visit.slot != noTarget {
		if i := b.stillVisiting(now, me, bodies); i >= 0 {
			b.tell(now, me, false, false)
			return i
		}
	}
	if now < b.visit.look {
		return -1
	}
	b.visit.look = now + visitLook
	lone := -1
	for i, x := range bodies {
		if !x.Bot && alone(x, bodies) && dist2(me[0], me[2], x.X, x.Z) >= aloneRange {
			lone = i
			break
		}
	}
	if lone < 0 {
		return -1
	}
	x := bodies[lone]
	hurt := now-b.hurtAt < underFire && b.hurtAt > 0
	busy := hurt
	for i, o := range bodies {
		if d := dist2(me[0], me[2], o.X, o.Z); i != lone && !busy && d < fightRange {
			busy = d < interruptRange && math.Abs(o.Y-me[1]) <= otherFloorDY || b.sees(me, o)
		}
	}
	bound := hurt || now < b.visit.rest || b.Melee && at >= 0
	b.tell(now, me, busy, bound)
	if !b.myTurn(now, me, x, busy, bound) {
		return -1
	}
	b.visit.slot, b.visit.name, b.visit.since, b.visit.hurt, b.visit.hits = x.Slot, x.Name, now, b.hurtAt, 0
	b.tell(now, me, busy, bound)
	return lone
}

// alone tells whether nobody is near x.
func alone(x Body, bodies []Body) bool {
	for _, o := range bodies {
		if o.Slot != x.Slot && dist2(o.X, o.Z, x.X, x.Z) < aloneRange {
			return false
		}
	}
	return true
}

func (b *Brain) stillVisiting(now float64, me nav.Vec, bodies []Body) int {
	at := -1
	for i, x := range bodies {
		if x.Slot == b.visit.slot && x.Name == b.visit.name {
			at = i
		}
	}
	if at < 0 {
		b.endVisit(0) // dead, or somebody else by now
		return -1
	}
	x := bodies[at]
	d := dist2(me[0], me[2], x.X, x.Z)
	if d < interruptRange || d < visitEnd && math.Abs(x.Y-me[1]) <= otherFloorDY && b.sees(me, x) {
		b.endVisit(0) // there
		return -1
	}
	if b.hurtAt > b.visit.hurt {
		b.visit.hurt = b.hurtAt
		b.visit.hits++
	}
	if now-b.visit.since > visitFor || b.visit.hits >= mostHits {
		b.endVisit(now + visitRest)
		return -1
	}
	// Somebody who attacks it from right there comes first. Passing by others is no reason to stop, and even less so the
	// other bot that goes the same way.
	for i, o := range bodies {
		if i == at || b.goesToo(now, o) {
			continue
		}
		near := dist2(me[0], me[2], o.X, o.Z)
		if now-b.visit.since > 1.5 && near < interruptRange && math.Abs(o.Y-me[1]) <= otherFloorDY && (o.Kind == Creature || b.aimingAt(o.Host)) ||
			near < chased && o.Slot == b.hitSlot && now-b.hitAt < hitFor && b.hitAt > b.visit.since {
			b.endVisit(now + visitRest)
			return -1
		}
	}
	return at
}

// goesToo tells whether o is another bot on its way to the same person.
func (b *Brain) goesToo(now float64, o Body) bool {
	if !o.Bot {
		return false
	}
	teamMu.Lock()
	defer teamMu.Unlock()
	for k, c := range calls {
		if k != b && c.visit == b.visit.slot && math.Abs(now-c.t) <= callFresh && dist2(c.x, c.z, o.X, o.Z) < 1.5 {
			return true
		}
	}
	return false
}

func (b *Brain) tell(now float64, me nav.Vec, busy, bound bool) {
	teamMu.Lock()
	calls[b] = call{me[0], me[2], now, busy, bound, b.visit.slot}
	teamMu.Unlock()
}

// myTurn tells whether this bot is the one to go to x.
func (b *Brain) myTurn(now float64, me nav.Vec, x Body, busy, bound bool) bool {
	teamMu.Lock()
	defer teamMu.Unlock()
	l := lonely[x.Slot]
	if math.Abs(now-l.seen) > callFresh { // not lately, or in an earlier match: every match starts its clock again
		l = loneliness{now, now}
	}
	l.seen = math.Max(now, l.seen)
	lonely[x.Slot] = l
	if bound || now-l.since < aloneHeed {
		return false
	}
	mine := dist2(me[0], me[2], x.X, x.Z)
	going, free, nearer, nearerFree := 0, 0, 0, 0
	for k, c := range calls {
		if c.t > now+callFresh {
			delete(calls, k) // from an earlier match
		}
		if k == b || math.Abs(now-c.t) > callFresh {
			continue
		}
		if c.visit == x.Slot {
			going++
			continue
		}
		if c.bound || c.visit != noTarget {
			continue
		}
		first := dist2(c.x, c.z, x.X, x.Z) < mine
		if first {
			nearer++
		}
		if !c.busy {
			free++
			if first {
				nearerFree++
			}
		}
	}
	if !busy {
		most := [4]int{1, 2, 2, 2}[b.tier()]
		if b.c.Tuned.Set {
			most = max(1, int(b.c.Tuned.Gang))
		}
		return going+nearerFree < most
	}
	return going == 0 && free == 0 && nearer == 0 && now-l.since >= alonePatience
}
