package brain

import (
	"math"

	"renascido/internal/nav"
)

// Who a bot goes after. Every body in the match is fair game, people and bots alike and in either form: in
// RE:Verse a transformed player is still the same opponent, and bioweapons can hurt other bioweapons. The bot
// prefers nearby, visible targets, reacts immediately to someone in its face, and lets its mood and grudges tilt
// the choice without ever ignoring an obvious threat right beside it.

// Kind is what a body is in the match: a survivor or a creature (bioweapon).
type Kind uint8

const (
	Survivor Kind = iota
	Creature
)

// Body is someone else in the match, as the tracker sees them.
type Body struct {
	Host
	Slot    int
	Name    string // changes with each new life
	Bot     bool
	Kind    Kind
	Variant string // prefab variant: Leon, Jill, FatMolded, Nemesis...
	Dead    bool   // its health is known to be gone, or a new body is on its way
	Alive   bool   // its health can be read, and there is some left
}

const (
	graceTime            = 2.0  // s a respawned survivor is left alone (creature transformation never gets grace)
	respawnJump          = 15.0 // m in one look: nobody runs that fast
	keepBonus            = 8.0  // m the current target counts as closer
	seenBonus            = 14.0 // m closer when in sight
	crowdCost            = 7.0  // m further for each other bot on them
	creatureCloseRange   = 6.0  // m: a creature this close is in the bot's face
	creatureCloseBonus   = 24.0 // weight of creature urgency at point blank
	creatureThreatRange  = 16.0 // m over which creature urgency fades
	floorCost            = 8.0  // m further on another floor
	threatRange          = 40.0
	aimConeCloseDistance = 15.0
	aimConeFarDeg        = 3.0
	choiceLo             = 1.0 // s between two choices
	choiceHi             = 2.0
	noTarget             = -1
	aloneRange           = 24.0 // m: a person with nobody this near is alone on that side of the map,
	alonePull            = 45.0 // and this much closer to the two bots that are nearest,
	busyRange            = 14.0 // unless they have somebody else this near
	eyeHeight            = 1.4
	otherFloorDY         = 2.5
	interruptRange       = 4.2 // m: someone this close interrupts the choice lock
	stickLost            = 6.0 // s out of sight before a creature gives up on its victim
	humanBonus           = 5.0 // m closer a person counts than a bot: between two alike, the person is hunted
	passByRange          = 9.0 // a visible enemy this near is never left to the others
	maxOnTarget          = 2   // bots on one target; a third looks elsewhere unless that target is in its face
	crowdedCost          = 60.0
	stillStep            = 0.03 // m and
	stillTurn            = 0.02 // rad under which a body has not moved
	deadStill            = 1.6  // s a body under attack lies still before it is taken for dead
	deadFor              = 5.0  // s it is then left alone, unless it moves
	deadStillCreature    = 1.3  // the same for a creature, whose health cannot be read; alive it seldom stands still
	deadForCreature      = 6.0  // about as long as a dead one takes to come back as somebody else
	foughtBack           = 2.5  // s after hurting this bot during which nobody is taken for dead
	flankFresh           = 1.5  // s somebody's aim on the bot counts as happening now
	flankBonus           = 4.0  // m closer the one aiming at the bot counts, per difficulty above Medium

	rageTargetRange = 35.0
)

type sighting struct {
	name string
	x, z float64
	safe float64 // until when to leave a respawned survivor alone
	// A body that has not moved a step nor turned since still, while this bot was hitting it, is a body on the
	// floor: the game tells the bots nothing about deaths, and they went on hitting the air over it.
	yaw   float64
	still float64
	gone  float64 // until when it is taken for dead (0 = it is not)
	idle  bool    // it was taken for dead and is still there, as the same body: somebody alive who stands still
}

// together tells whether a bot is in this match: those of earlier ones stopped at some other time.
func together(now, t float64) bool { return math.Abs(now-t) < 3 }

// aims is who each bot is after, so that they spread over the players. teamMu guards it.
var aims = map[*Brain]int{}

// Choose picks who to go after among bodies (without the bot itself). me is where the bot is. false = nobody is there.
func (b *Brain) Choose(now float64, me nav.Vec, bodies []Body) (Body, bool) {
	b.threats = bodies
	live := make([]Body, 0, len(bodies))
	for _, x := range bodies {
		s, known := b.seen[x.Slot]
		changed := known && (s.name != x.Name || dist2(s.x, s.z, x.X, x.Z) > respawnJump)
		if changed {
			if x.Kind == Survivor {
				s.safe = now + graceTime // a respawned survivor has a short invulnerability
			} else {
				s.safe = 0 // transforming into a creature must never make the bot look away
			}
		}
		still, rest := deadStill, deadFor
		if x.Kind == Creature {
			still, rest = deadStillCreature, deadForCreature
		}
		switch {
		case !known || s.name != x.Name || dist2(s.x, s.z, x.X, x.Z) > stillStep || math.Abs(wrap(x.Yaw-s.yaw)) > stillTurn:
			s.x, s.z, s.yaw, s.still, s.gone, s.idle = x.X, x.Z, x.Yaw, now, 0, false
		case b.social.lastAttacker == x.Slot && now-b.social.lastAttackerAt < foughtBack:
			s.still, s.gone = now, 0 // the dead do not hit back
		case s.gone > 0 && now > s.gone:
			s.still, s.gone, s.idle = now, 0, true // long enough for a new body to have come, and none did
		case s.gone == 0 && !s.idle && !x.Alive && x.Slot == b.target && now-s.still > still && b.struckAt > s.still+0.3:
			s.gone = now + rest
		}
		s.name = x.Name
		b.seen[x.Slot] = s
		if s.gone == 0 && !x.Dead {
			live = append(live, x)
		}
	}
	bodies = live

	at := -1
	for i, x := range bodies {
		if x.Slot == b.target {
			at = i
		}
	}
	// Same slot, new body/form (transformation or respawn): reset tracking without dropping the fight.
	changed := at >= 0 && (b.targetName != bodies[at].Name || b.targetKind != bodies[at].Kind)
	if changed {
		b.adoptTarget(bodies[at], now)
		if b.Melee {
			b.nextChoice = 0 // the victim died or changed form: that hunt is over, look at everyone again
		}
	}
	// Who the other bots are after and where they stand, to keep at most maxOnTarget of them on one target.
	type mate struct {
		slot int
		x, z float64
	}
	var mates []mate
	crowd := map[int]int{}
	teamMu.Lock()
	for k, slot := range aims {
		if k != b && together(now, team[k].t) {
			crowd[slot]++
			mates = append(mates, mate{slot, team[k].x, team[k].z})
		}
	}
	teamMu.Unlock()
	// crowded: enough other bots are already nearer to x than this one, and x is not in this bot's face.
	crowded := func(x Body) bool {
		d := dist2(me[0], me[2], x.X, x.Z)
		if d <= interruptRange {
			return false
		}
		// Nor somebody it can see a few steps away: a bot that walked past a player standing in front of it,
		// to go after a third one, looked blind.
		if d <= [4]float64{5, 7, passByRange, passByRange}[b.tier()] && math.Abs(x.Y-me[1]) <= otherFloorDY &&
			(b.Map == nil || b.Map.LOS(nav.Vec{me[0], me[1] + eyeHeight, me[2]}, nav.Vec{x.X, x.Y + eyeHeight, x.Z})) {
			return false
		}
		n := 0
		for _, m := range mates {
			if m.slot == x.Slot && dist2(m.x, m.z, x.X, x.Z) < d {
				n++
			}
		}
		limit := maxOnTarget
		if !x.Bot && b.c.AILevel <= 0 {
			limit = 1 // a beginner is not ganged up on
		}
		return n >= limit
	}
	over := at >= 0 && crowded(bodies[at])
	if i := b.hitBack(now, me, bodies, at); i >= 0 {
		b.adoptTarget(bodies[i], now)
		b.nextChoice = now + hitHold
		return bodies[i], true
	}
	// Someone literally in the bot's face interrupts the choice lock, including a player who just transformed.
	near := b.nearestThreat(me, bodies)
	// A creature stays on its victim until it dies. It lets go only when the victim has been out of sight for
	// stickLost seconds, or to turn on somebody else who attacks it from arm's length while the victim is not in reach.
	gaveUp := false
	if at >= 0 && b.Melee && !changed && !over {
		seen := b.sawAt
		if seen == 0 {
			seen = b.targetSince
		}
		gaveUp = now-seen > stickLost
		if !gaveUp {
			if near >= 0 && near != at && bodies[near].Slot == b.social.lastAttacker && now-b.social.lastAttackerAt < 1.0 &&
				dist2(me[0], me[2], bodies[at].X, bodies[at].Z) > 3.0 {
				b.adoptTarget(bodies[near], now)
				b.nextChoice = now + uniform(choiceLo, choiceHi)
				return bodies[near], true
			}
			return bodies[at], true
		}
	}
	// Somebody other than its target has a weapon on this bot. A beginner finishes its thought first; the better
	// players look round at once, wherever the threat comes from: side, back or far end of the room.
	if flank := b.flanked(now); flank > 0 && at >= 0 && now < b.nextChoice {
		b.nextChoice = math.Min(b.nextChoice, now+flank)
	}
	if at >= 0 && now < b.nextChoice && !over {
		if near < 0 || near == at || dist2(me[0], me[2], bodies[at].X, bodies[at].Z) <= dist2(me[0], me[2], bodies[near].X, bodies[near].Z)+0.8 {
			return bodies[at], true
		}
		b.adoptTarget(bodies[near], now)
		b.nextChoice = now + uniform(choiceLo, choiceHi)
		return bodies[near], true
	}
	b.nextChoice = now + uniform(choiceLo, choiceHi)
	if len(bodies) == 0 {
		b.clearTarget()
		return Body{}, false
	}
	persona := b.social.p
	// Harder tiers coordinate pressure more: Nightmare bots mind a shared target less and use their different
	// approach angles instead of politely splitting every fight, while still keeping the spacing cost.
	crowdW := crowdCost
	if b.c.AILevel >= 3 {
		crowdW *= 0.62
	}
	best, cost := -1, math.Inf(1)
	for i, x := range bodies {
		d := dist2(me[0], me[2], x.X, x.Z)
		alone := b.leftAlone(me, x, bodies)
		// Aggressive moods care a little less about distance; cautious ones keep their distance.
		c := d * (1 + 0.22*(0.5-persona.Aggression))
		c += crowdW * float64(crowd[x.Slot])
		if !x.Bot {
			c -= [4]float64{-2, 2, humanBonus, humanBonus}[b.tier()]
		}
		if crowded(x) {
			c += crowdedCost
		} else if alone {
			c -= alonePull
		}

		if x.Kind == Creature && d < creatureThreatRange {
			c -= creatureCloseBonus * (1 - d/creatureThreatRange)
		}
		if math.Abs(x.Y-me[1]) > otherFloorDY {
			c += floorCost
		}
		if x.Slot == b.target {
			if gaveUp {
				c += keepBonus // the victim got away: anyone else in reach is a better hunt
			} else {
				c -= keepBonus
			}
		}
		if now < b.seen[x.Slot].safe && x.Kind == Survivor {
			c += seenBonus
		} else if b.Map != nil && b.Map.LOS(nav.Vec{me[0], me[1] + eyeHeight, me[2]}, nav.Vec{x.X, x.Y + eyeHeight, x.Z}) {
			c -= seenBonus
		}
		// A grudge tilts the choice between similar targets but never makes the bot run past someone in its face:
		// the discount is bounded and falls off with distance. Vengeful moods feel it more.
		if r := b.RageAt(x.Slot); r > 0 && d <= rageTargetRange {
			v := 0.6 + 0.8*persona.Vengeance // 1.0 at neutral
			bonus := math.Min(12.0, (3.5+4.5*math.Min(1.5, r))*v)
			bonus *= 1 - 0.35*d/rageTargetRange
			c -= bonus
		}
		if x.Slot == b.social.lastAttacker && now-b.social.lastAttackerAt < 4 {
			c -= 2 + 3*math.Min(1, b.RageAt(x.Slot))
			// To the better players the one aiming at them right now matters as much as the one they were on.
			if now-b.social.lastAttackerAt < flankFresh {
				c -= flankBonus * [4]float64{0, 0, 0.5, 2}[b.tier()]
			}
		}
		if c < cost {
			best, cost = i, c
		}
	}
	if best < 0 {
		b.clearTarget()
		return Body{}, false
	}
	b.adoptTarget(bodies[best], now)
	return bodies[best], true
}

// leftAlone tells whether x is a person whom the game put far from everybody, and this bot is one of the two (one, on
// Easy) that are nearest, with nobody next to them. The game chooses where everybody is born. On the police station
// half of the bots are born at the west end; with those next to them to fight, nobody ever went to see about the
// person born at the other end.
func (b *Brain) leftAlone(me nav.Vec, x Body, bodies []Body) bool {
	mine := dist2(me[0], me[2], x.X, x.Z)
	if x.Bot || mine < aloneRange {
		return false
	}
	nearer := 0
	for _, o := range bodies {
		if o.Slot == x.Slot {
			continue
		}
		d := dist2(o.X, o.Z, x.X, x.Z)
		if d < aloneRange || dist2(me[0], me[2], o.X, o.Z) < busyRange {
			return false
		}
		if d < mine && o.Bot {
			nearer++
		}
	}
	return nearer < [4]int{1, 2, 2, 2}[b.tier()]
}

const (
	hitCone = 28.0 // deg: whoever faces the bot within this when it is hit may be the one who did it
	hitHold = 2.5  // s a bot stays on the one who shot it before it weighs its targets again
	hitBusy = 3.0  // m: with its target this close it finishes that first
	hitFor  = 2.0  // s a hit is worth turning round for
)

// Hit tells the brain that its body has just lost health. It works out who did it the way a person does, by where
// the shot came from: the nearest one facing this way in plain view. The bot turns to them after a moment, shorter
// the better it is, wherever they are: until now only an aim that stayed on it was noticed, and a bot busy with
// somebody else took a whole magazine in the back.
func (b *Brain) Hit(now float64) {
	if b.pos == nil {
		return
	}
	best, score := noTarget, math.Inf(1)
	for _, x := range b.threats {
		if x.Dead {
			continue
		}
		dx, dz := b.pos[0]-x.X, b.pos[2]-x.Z
		d := math.Hypot(dx, dz)
		if d > threatRange || x.Kind == Creature && d > 9 {
			continue
		}
		if b.Map != nil && !b.Map.LOS(nav.Vec{x.X, x.Y + eyeHeight, x.Z}, nav.Vec{b.pos[0], b.pos[1] + eyeHeight, b.pos[2]}) {
			continue
		}
		off := 0.0
		if x.HasYaw && d > 1 {
			off = math.Abs(wrap(yawTo(dx, dz)-x.Yaw)) * 180 / math.Pi
		}
		if off > hitCone {
			continue
		}
		if c := off + d*0.4; c < score {
			best, score = x.Slot, c
		}
	}
	if best == noTarget {
		return
	}
	b.social.lastAttacker, b.social.lastAttackerAt = best, now
	if best == b.target {
		return
	}
	if b.hitSlot != best || now-b.hitAt > hitFor {
		wait := [4]float64{0.95, 0.7, 0.45, 0.15}[b.tier()]
		b.hitTurn = now + wait*uniform(0.8, 1.2)
	}
	b.hitSlot, b.hitAt = best, now
}

// hitBack is the index of the one to turn to after a hit, or -1.
func (b *Brain) hitBack(now float64, me nav.Vec, bodies []Body, at int) int {
	if b.Melee || b.hitSlot == noTarget || now < b.hitTurn {
		return -1
	}
	if now-b.hitAt > hitFor {
		b.hitSlot = noTarget
		return -1
	}
	if at >= 0 && (bodies[at].Slot == b.hitSlot || dist2(me[0], me[2], bodies[at].X, bodies[at].Z) < hitBusy) {
		return -1
	}
	for i, x := range bodies {
		if x.Slot == b.hitSlot {
			b.hitSlot = noTarget
			return i
		}
	}
	return -1
}

// flanked tells whether somebody who is not the bot's target is aiming at it right now, as the number of seconds
// this bot takes to look round (0 = it does not: nobody is, it is a creature on its victim, or it is a beginner).
func (b *Brain) flanked(now float64) float64 {
	if b.Melee || b.social.lastAttacker == noTarget || b.social.lastAttacker == b.target ||
		now-b.social.lastAttackerAt > 0.3 {
		return 0
	}
	switch {
	case b.c.AILevel >= 3:
		return 0.3
	case b.c.AILevel == 2:
		return 0.9
	}
	return 0
}

// nearestThreat returns the index of the closest body literally in the bot's face, or -1.
func (b *Brain) nearestThreat(me nav.Vec, bodies []Body) int {
	best, bestD := -1, math.Inf(1)
	reach := interruptRange + 0.8*(b.social.p.Aggression-0.5)
	for i, x := range bodies {
		d := dist2(me[0], me[2], x.X, x.Z)
		if d <= reach && math.Abs(x.Y-me[1]) <= otherFloorDY && d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// adoptTarget switches to a body, resetting tracking state that belonged to the last one. A same-slot body change
// (transformation) keeps the fight but gets a short human reaction instead of a full one.
func (b *Brain) adoptTarget(x Body, now float64) {
	sameSlot := x.Slot == b.target
	if sameSlot && b.targetName == x.Name && b.targetKind == x.Kind {
		return
	}
	b.target, b.targetName, b.targetKind = x.Slot, x.Name, x.Kind
	b.targetSince = now
	teamMu.Lock()
	aims[b] = x.Slot
	teamMu.Unlock()
	b.hostPrev, b.hostVel, b.lastHost, b.trailCut = nil, nav.Vec{}, nil, true
	b.seenSince, b.lostAt, b.losT, b.LOS = nil, 0, -1, false
	b.burstLeft, b.wasFiring, b.aimPt = 0, false, nil
	b.sawAt, b.lastSeen, b.strafeTill, b.strafeOK, b.nextStrafe = 0, nav.Vec{}, 0, false, 0
	b.graceUntil = 0
	if x.Kind == Survivor {
		b.graceUntil = b.seen[x.Slot].safe
	}
	if sameSlot {
		// The same player changed form in front of the bot: notice quickly, but still like a person.
		delay := math.Max(0.04, math.Min(0.14, b.c.Reaction[0]*0.35))
		t := now + delay
		b.seenSince = &t
		b.nextChoice = now + 0.35
	}
}

func (b *Brain) clearTarget() {
	b.target, b.targetName, b.targetKind = noTarget, "", Survivor
	b.nextChoice = 0
	b.graceUntil = 0
	teamMu.Lock()
	delete(aims, b)
	teamMu.Unlock()
}

// aimingAt tells whether h points a gun/claw this way, with line of sight when the map is known.
func (b *Brain) aimingAt(h Host) bool {
	if b.pos == nil || !h.HasYaw {
		return false
	}
	dx, dz := b.pos[0]-h.X, b.pos[2]-h.Z
	d := math.Hypot(dx, dz)
	if d >= threatRange {
		return false
	}
	cone := b.c.AimConeDeg
	if d > aimConeCloseDistance {
		cone += (aimConeFarDeg - cone) * (d - aimConeCloseDistance) / (threatRange - aimConeCloseDistance)
	}
	if math.Abs(wrap(yawTo(dx, dz)-h.Yaw)) >= cone*math.Pi/180 {
		return false
	}
	if b.Map != nil {
		return b.Map.LOS(nav.Vec{b.pos[0], b.pos[1] + eyeHeight, b.pos[2]}, nav.Vec{h.X, h.Y + eyeHeight, h.Z})
	}
	return true
}

// scanThreats returns whether anyone aims at the bot, the closest aiming distance (for deciding whether a dodge
// is warranted) and remembers the closest attacker for when the bot dies.
func (b *Brain) scanThreats(now float64, target Host) (bool, float64) {
	aimed := false
	best, bestD := noTarget, math.Inf(1)
	closestAim := math.Inf(1)
	try := func(slot int, h Host) {
		if !b.aimingAt(h) {
			return
		}
		aimed = true
		d := dist2(b.pos[0], b.pos[2], h.X, h.Z)
		if d < closestAim {
			closestAim = d
		}
		if d < bestD {
			best, bestD = slot, d
		}
	}
	try(b.target, target)
	for _, x := range b.threats {
		if x.Slot != b.target {
			try(x.Slot, x.Host)
		}
	}
	if best != noTarget {
		b.social.lastAttacker, b.social.lastAttackerAt = best, now
	}
	return aimed, closestAim
}
