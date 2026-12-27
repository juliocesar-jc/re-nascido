package brain

import (
	"math"

	"reverse-offline/internal/nav"
)

// Who a bot goes after. Everyone in the match is fair game, people and bots alike: the closest one it can see, with
// some loyalty to the one it is already fighting and some reluctance to join a crowd.

// Kind is what a body is in the match: a survivor or a creature (bioweapon).
type Kind uint8

const (
	Survivor Kind = iota
	Creature
)

// Body is someone else in the match, as the tracker sees them.
type Body struct {
	Host
	Slot int
	Name string // changes with each new life
	Bot  bool
	Kind Kind
}

const (
	graceTime            = 5.0  // s a player who just came back is left alone
	respawnJump          = 15.0 // m in one look: nobody runs that fast
	keepBonus            = 8.0  // m the current target counts as closer
	seenBonus            = 14.0 // m closer when in sight
	crowdCost            = 7.0  // m further for each other bot on them
	creatureCloseRange   = 6.0  // m: a creature this close is in the survivor's face
	creatureCloseBonus   = 25.0 // m closer for a survivor: deal with the creature first
	floorCost            = 8.0  // m further on another floor
	threatRange          = 40.0
	aimConeCloseDistance = 15.0
	aimConeFarDeg        = 3.0
	choiceLo             = 1.0 // s between two choices
	choiceHi             = 2.0
	noTarget             = -1
	eyeHeight            = 1.4
	otherFloorDY         = 2.5
)

type sighting struct {
	name string
	x, z float64
	safe float64 // until when to leave them alone
}

// together tells whether a bot is in this match: those of earlier ones stopped at some other time.
func together(now, t float64) bool { return math.Abs(now-t) < 3 }

// aims is who each bot is after, so that they spread over the players. teamMu guards it.
var aims = map[*Brain]int{}

// Choose picks who to go after among bodies (without the bot itself). me is where the bot is. false = nobody is there.
func (b *Brain) Choose(now float64, me nav.Vec, bodies []Body) (Body, bool) {
	b.threats = bodies
	for _, x := range bodies {
		s, known := b.seen[x.Slot]
		if known && (s.name != x.Name || dist2(s.x, s.z, x.X, x.Z) > respawnJump) {
			s.safe = now + graceTime
		}
		s.name, s.x, s.z = x.Name, x.X, x.Z
		b.seen[x.Slot] = s
	}
	at := -1
	for i, x := range bodies {
		if x.Slot == b.target {
			at = i
		}
	}
	if at >= 0 && now < b.nextChoice && (!b.Melee || bodies[at].Kind == Survivor) {
		return bodies[at], true
	}
	b.nextChoice = now + uniform(choiceLo, choiceHi)
	if len(bodies) == 0 {
		b.retarget(noTarget)
		return Body{}, false
	}
	crowd := map[int]int{}
	teamMu.Lock()
	for k, slot := range aims {
		if k != b && together(now, team[k].t) {
			crowd[slot]++
		}
	}
	teamMu.Unlock()
	best, cost := -1, math.Inf(1)
	for i, x := range bodies {
		if b.Melee && x.Kind != Survivor {
			continue // a creature only hunts survivors; chasing other creatures is pointless
		}
		d := dist2(me[0], me[2], x.X, x.Z)
		c := d + crowdCost*float64(crowd[x.Slot])
		if !b.Melee && x.Kind == Creature && d <= creatureCloseRange {
			c -= creatureCloseBonus // a creature in the face beats a distant survivor
		}
		if math.Abs(x.Y-me[1]) > otherFloorDY {
			c += floorCost
		}
		if x.Slot == b.target {
			c -= keepBonus
		}
		if now < b.seen[x.Slot].safe {
			c += seenBonus
		} else if b.Map != nil && b.Map.LOS(nav.Vec{me[0], me[1] + eyeHeight, me[2]}, nav.Vec{x.X, x.Y + eyeHeight, x.Z}) {
			c -= seenBonus
		}
		if c < cost {
			best, cost = i, c
		}
	}
	if best < 0 {
		b.retarget(noTarget)
		return Body{}, false
	}
	b.retarget(bodies[best].Slot)
	return bodies[best], true
}

// retarget turns to someone else. What was known about the last one (speed, reaction, aim) says nothing about them.
func (b *Brain) retarget(slot int) {
	if slot == b.target {
		return
	}
	b.target = slot
	teamMu.Lock()
	aims[b] = slot
	teamMu.Unlock()
	b.hostPrev, b.hostVel, b.lastHost, b.trailCut = nil, nav.Vec{}, nil, true
	b.seenSince, b.lostAt, b.losT, b.LOS = nil, 0, -1, false
	b.burstLeft, b.wasFiring, b.aimPt = 0, false, nil
	b.sawAt, b.lastSeen, b.strafeTill, b.strafeOK, b.nextStrafe = 0, nav.Vec{}, 0, false, 0
	b.graceUntil = b.seen[slot].safe
}

// aimedAt tells whether the target, or any person, points a gun this way. The aim cone is full up to 15 m and tapers
// linearly to 3 degrees at 40 m, so a distant glance does not cancel a burst or trigger a roll.
func (b *Brain) aimedAt(target Host) bool {
	at := func(h Host) bool {
		dx, dz := b.pos[0]-h.X, b.pos[2]-h.Z
		d := math.Hypot(dx, dz)
		if !h.HasYaw || d >= threatRange {
			return false
		}
		cone := b.c.AimConeDeg
		if d > aimConeCloseDistance {
			cone += (aimConeFarDeg - cone) * (d - aimConeCloseDistance) / (threatRange - aimConeCloseDistance)
		}
		return math.Abs(wrap(yawTo(dx, dz)-h.Yaw)) < cone*math.Pi/180
	}
	if at(target) {
		return true
	}
	for _, x := range b.threats {
		if !x.Bot && at(x.Host) {
			return true
		}
	}
	return false
}
