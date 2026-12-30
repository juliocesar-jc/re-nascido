package bots

import (
	"math"
	"math/rand/v2"

	"renascido/internal/brain"
)

// Special weapons: the launchers that turn up on the map about a minute into a match. The host hands one to whoever
// walks onto it, good for one round, and keeps it in one of two places (Equipment's shortcuts "up" and "down"). It
// stays there unless the player's own commands ask for it: the type and the place of the gun in hand go in every
// command (weaponSync), and the change itself is an order (CHANGE_WEAPON).

// Gear is what the game has a survivor carrying. A gun is a number of app.village.EquipmentDefine.WeaponType, 0 = none.
type Gear struct {
	Hand  uint16    // the gun in hand
	Slots [4]uint16 // pistol, own gun, and two special weapons
}

// free is how many more special weapons fit.
func (g Gear) free() int {
	n := 0
	for _, w := range g.Slots[2:] {
		if w == 0 {
			n++
		}
	}
	return n
}

// special is how a bot uses one of the special weapons.
type special struct {
	name     string
	from, to float64 // m: how near and how far it is worth firing
	again    float64 // s between two rounds
	feet     bool    // it explodes: aim at the ground under the target, a near miss still counts
}

var specials = map[uint16]special{
	0x7000: {"rocket launcher", 6, 32, 2.0, true},
	0x7200: {"grenade launcher", 4, 22, 1.3, true},
	0x7201: {"grenade launcher (acid)", 4, 22, 1.3, true},
	0x7202: {"grenade launcher (flame)", 4, 22, 1.3, true},
	0x7300: {"multiple grenade launcher", 4, 22, 0.8, true},
	0x7301: {"multiple grenade launcher (acid)", 4, 22, 0.8, true},
	0x7302: {"multiple grenade launcher (flame)", 4, 22, 0.8, true},
	0x7303: {"multiple grenade launcher (mines)", 4, 18, 0.8, true},
	0x7400: {"spark shot", 2, 16, 1.4, false},
}

// weaponOrder is the game's list of gun types. A command names a gun by its place in it (WeaponTypeHashTable).
var weaponOrder = []uint16{0, 1, 0x100, 0x200, 0x300, 0x400, 0x500, 0x600, 0x700, 0x800, 0x900, 0x1000, 0x1010, 0x1100, 0x1110,
	0x4000, 0x4100, 0x4200, 0x4300, 0x4400, 0x4500, 0x4600, 0x4700, 0x4800, 0x4900,
	0x5000, 0x5100, 0x5200, 0x5300, 0x5400, 0x5500, 0x5600, 0x5700, 0x5800, 0x5900,
	0x6000, 0x6100, 0x6200, 0x6300, 0x6400, 0x6500, 0x6600, 0x6700, 0x6800, 0x6900,
	0x7000, 0x7100, 0x7200, 0x7201, 0x7202, 0x7300, 0x7301, 0x7302, 0x7303, 0x7400, 0x7500, 0x7600, 0x7700, 0x7800, 0x7900,
	0x8000, 0x8010, 0x8100, 0x8200, 0x8300, 0x8400}

func weaponIndex(w uint16) (uint32, bool) {
	for i, v := range weaponOrder {
		if v == w && w > 1 {
			return uint32(i), true
		}
	}
	return 0, false
}

// arms is what the bot is doing about its special weapons.
type arms struct {
	use    uint16  // the one it is using (0: its own gun)
	slot   int     // where it is, in Gear.Slots
	since  float64 // when it asked for it
	ready  float64 // when it can fire it (0: it is not in hand yet)
	fired  int     // rounds it has let go
	next   float64 // next round, and next time to think about using one
	sawAt  float64 // since when somebody worth it has been in range
	order  float64 // until when the order to change goes out,
	pull   float64 // and until when the trigger is held
	target int
	unseen float64 // when there was last nobody in sight with it in hand
	far    bool    // the last one went away because everybody was too far for it
	badAt  float64 // since when nobody can be hit with it from here (0: they can)
	back   int     // times it still asks for its own gun, if the game leaves it without
	backAt float64 // when it looks again
}

const (
	drawFor     = 0.35 // s the order to change is held
	drawPatient = 3.0  // s for the game to put it in the bot's hand
	tooNear     = 0.6  // of the nearest and
	tooFar      = 1.2  // of the farthest distance it is taken out for: beyond these it is not fired
	blindFor    = 25.0 // s it goes on with one while the game does not say what it carries
	useFor      = 12.0 // s a bot goes on with one without getting a shot at somebody in sight
	carryFor    = 8.0  // s it walks with one in hand and nobody in sight, before its hands are free again for a while
	putAway     = 0.9  // s after the round before the bot's own gun comes back
	carryFrom   = 1.5  // of the nearest distance: with nobody in sight it walks with the weapon in hand from here on
	badFor      = 0.5  // s of somebody too near (or too far) for it before the bot's own gun comes out
	mostRounds  = 3    // rounds it tries when the game does not take the weapon away after one
	backTries   = 4    // times it asks for its own gun
	backAgain   = 1.0  // s between two of them
)

// weaponThink is how long somebody has to be in range before the bot thinks of its special weapon, by difficulty.
var weaponThink = [4][2]float64{{2, 4.5}, {0.8, 2.2}, {0.8, 2}, {0.3, 1}}

// settleGun is how long it has the weapon in hand before the first round, in s. In the matches of the project's owner
// a weapon was in a bot's hand for two seconds in all, and nobody saw it.
var settleGun = [4]float64{1.2, 1.0, 0.8, 0.6}

// armed decides whether the special weapon comes out or goes away. free: the bot has nothing better to do than taking
// one out. hands: it can change guns at all, it is not in the middle of a roll or of an ability.
func (st *botState) armed(t float64, me SlotPos, foe brain.Body, inSight bool, dist float64, free, hands bool, aiLevel int) (change bool) {
	a := &st.arms
	if !hands {
		return false
	}
	if !me.HasGear {
		if a.use != 0 && t-a.since > blindFor {
			*a = arms{next: t + 5, order: t + drawFor}
			return true
		}
		return false // a look that failed says nothing: go on as it was
	}
	if a.use != 0 {
		gone := me.Gear.Slots[a.slot] != a.use // spent (they are good for one round): the game took it away
		if gone && a.fired > 0 && t < a.pull+putAway {
			return false // the body is still in the middle of firing it
		}
		if a.ready == 0 && !gone && me.Gear.Hand == a.use { // before anything else: it may have come while the bot was down
			a.ready = t + settleGun[max(0, min(3, aiLevel))]
		}
		s := specials[a.use]
		if !inSight || dist >= s.from*tooNear && dist <= s.to*tooFar {
			a.badAt = 0
		} else if a.badAt == 0 {
			a.badAt = t
		}
		if !inSight {
			a.unseen = t
		}
		bad := a.ready > 0 && t > a.pull+putAway && a.badAt > 0 && t-a.badAt > badFor
		walked := !inSight && a.ready > 0 && t-a.ready > carryFor && t > a.pull+putAway
		switch {
		case gone, bad, walked,
			a.ready == 0 && t-a.since > drawPatient,
			a.fired >= mostRounds && t > a.pull+putAway,
			a.ready > 0 && t-math.Max(a.ready, a.unseen) > useFor:
			wait := randBetween(1.5, 4)
			if !gone && !bad && !walked {
				wait = randBetween(15, 25) // it did not work: not right away again
			}
			*a = arms{next: t + wait, order: t + drawFor, back: backTries, backAt: t + backAgain, far: bad && dist > s.to}
			return true
		}
		return false
	}
	if a.back > 0 && t >= a.backAt {
		// The order goes out for a moment only, and a roll can swallow it: a bot left with an empty launcher in hand
		// would not fire again in that life.
		if me.Gear.Hand == me.Gear.Slots[1] {
			a.back = 0
		} else {
			a.back--
			a.order, a.backAt = t+drawFor, t+backAgain
			return true
		}
	}
	if !free || t < a.next {
		return false
	}
	for i := 2; i < 4; i++ {
		w := me.Gear.Slots[i]
		s, known := specials[w]
		if fire, carry := inSight && dist >= s.from && dist <= s.to, !inSight && dist > s.from*carryFrom && (!a.far || dist <= s.to); !known || !fire && !carry {
			continue
		}
		if a.sawAt == 0 || a.target != foe.Slot {
			think := weaponThink[max(0, min(3, aiLevel))]
			a.sawAt, a.target = t+randBetween(think[0], think[1]), foe.Slot
		}
		if t < a.sawAt {
			return false
		}
		*a = arms{use: w, slot: i, since: t, order: t + drawFor, target: foe.Slot}
		return true
	}
	if dist == 0 { // after nobody
		a.sawAt = 0
	}
	return false
}

// changing tells whether the bot's own gun is still on its way back to its hand: nothing else that needs the hands starts
// meanwhile, for the order to change guns hides every other one.
func (st *botState) changing(t float64, me SlotPos) bool {
	a := &st.arms
	return t < a.order || a.back > 0 && me.HasGear && me.Gear.Hand != me.Gear.Slots[1]
}

// inHand is what a command says about the gun: its type and its place. While the game has not said what the bot
// carries, it is what the bots always sent.
func (st *botState) inHand(me SlotPos) uint32 {
	if st.arms.use != 0 {
		if i, ok := weaponIndex(st.arms.use); ok {
			return uint32(st.arms.slot+1)<<8 | i
		}
	}
	if me.HasGear {
		st.ownGun = me.Gear.Slots[1]
	}
	if i, ok := weaponIndex(st.ownGun); ok {
		return 2<<8 | i
	}
	return 0x200 | weaponType(st.variant)
}

// fireSpecial tells whether a round of the special weapon leaves on this tick, and where it goes. The brain has already
// planted the bot's feet and put its aim on the target.
func (st *botState) fireSpecial(t float64, act *brain.Action, me SlotPos, foe brain.Body, dist float64) bool {
	a := &st.arms
	s := specials[a.use]
	if act.Aim != nil && s.feet {
		act.Aim[0][1] -= 0.95 // from the chest to the ground
	}
	act.Shot, act.Firing = false, false
	if a.ready == 0 || t < a.ready || t < a.next || act.Aim == nil || act.Moving || me.Gear.Slots[a.slot] != a.use ||
		a.fired >= mostRounds || dist > s.to*tooFar || dist < s.from*tooNear { // not in its own face
		return false
	}
	if math.Hypot(act.Aim[0][0]-foe.X, act.Aim[0][2]-foe.Z) > 4 { // the aim is still on its way
		return false
	}
	a.next = t + s.again*(0.9+0.4*rand.Float64())
	a.fired++
	act.Shot = true
	return true
}
