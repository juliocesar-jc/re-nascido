package bots

import (
	"math"
	"strings"

	"renascido/internal/brain"
)

// Creature (bioweapon) abilities.
//
// RE:Verse maps R1 to Active Skill 2 (BOWUserCmd SPECIAL_SKILL, 0x10) and L1 to Active Skill 1
// (BOWUserCmd ULTIMATE_SKILL, 0x20), with R2 = normal attack:
//
//	Fat Molded:   R1 Enrage / leap attack while enraged; L1 Self Destruct (centred on itself, kills it)
//	Hunter Gamma: R1 Acid Spray (medium-range projectile); L1 Devour (very close bite)
//	Jack Baker:   R1 Chainsaw Scissor Whirlwind (forward spin); L1 Welcome to the Family (close punch)
//	Super Tyrant: R1 Leaping Strike (forward leap); L1 Dashing Strike (high-speed dash + slash)
//	Nemesis:      R1 Rocket Launcher (hold to aim, release to fire; long range); L1 Pursuing Tentacles (medium range)
//	Lycan:        R1 pounce; L1 close frenzy
//
// Ranges below are deliberately conservative: an ability is never started outside the distance where its
// animation can connect. Every range/hold is still adjustable per script by the bit/threshold overrides.
//
// Skills are paid for the way the game charges a person: a bioweapon has a skill energy bar of 100
// (BOWAttribueUserData.MaxSkillEnergy) that refills at regen per second (SkillEnergyRecoverPerSecond), each skill
// costs part of it and has a short recharge of its own (PlayerBOWControllerThink.ActionInfo Energy/ReleaseEnergy
// and Cooldown/CooldownWhenRelease), all of them the game's own numbers. A bot can therefore never use a skill more often than a person playing the same bioweapon.
type creatureProfile struct {
	key   string
	speed float64 // honest base movement speed of this bioweapon (script creature_speed overrides it)
	regen float64 // skill energy per second

	specialCost, ultCost float64 // skill energy spent by R1 / L1

	// R1 = Active Skill 2 = SPECIAL_SKILL (0x10).
	specialAction string // enrage, acid, whirlwind, leap, rocket, pounce, strike
	specialRange  float64
	specialHold   float64
	specialRanged bool // uses LookAt + aim ray
	specialStop   bool // stop at its range while the skill is ready
	specialRoot   bool // root the brain while the cast/hold runs
	specialCD     float64

	// L1 = Active Skill 1 = ULTIMATE_SKILL (0x20).
	ultAction string // selfdestruct, devour, punch, dash, tentacle, frenzy, slam
	ultRange  float64
	ultHold   float64
	ultRanged bool
	ultStop   bool
	ultRoot   bool
	ultCD     float64

	heavyRange float64

	// Fat Molded's R1 is a short self-buff; pressing R1 again while active ends it with a leap attack.
	buffDuration      float64
	leapRange         float64
	selfDestructAfter float64 // s of Enrage before Self Destruct is considered (lets it fight first)
}

func creatureProfileFor(variant string) creatureProfile {
	key := strings.ToLower(variant)
	switch {
	case strings.Contains(key, "fatmolded"):
		return creatureProfile{
			key: "fatmolded", speed: 3.10, regen: 5, specialCost: 60, specialAction: "enrage", specialRange: 12.0, specialHold: .22,
			specialCD:    0.5,
			buffDuration: 10, leapRange: 4.6, selfDestructAfter: 2.2,
			ultAction: "selfdestruct", ultRange: 2.2, ultHold: .40, ultRoot: true, ultCD: 1.0,
			heavyRange: 2.2,
		}
	case strings.Contains(key, "hunter"):
		return creatureProfile{
			key: "hunter", speed: 4.25, regen: 10, specialCost: 25, ultCost: 40, specialAction: "acid", specialRange: 8.0, specialHold: .55,
			specialRanged: true, specialStop: true, specialRoot: true, specialCD: 0.8,
			ultAction: "devour", ultRange: 2.2, ultHold: .50, ultStop: true, ultRoot: true, ultCD: 1.0,
			heavyRange: 2.2,
		}
	case strings.Contains(key, "jack"):
		return creatureProfile{
			key: "jackbaker", speed: 3.80, regen: 10, specialCost: 50, ultCost: 40, specialAction: "whirlwind", specialRange: 4.5,
			specialHold: .75, specialStop: true, specialRoot: true, specialCD: 0.5,
			ultAction: "punch", ultRange: 2.1, ultHold: .45, ultStop: true, ultRoot: true, ultCD: 1.0,
			heavyRange: 2.3,
		}
	case strings.Contains(key, "tyrant"):
		return creatureProfile{
			key: "supertyrant", speed: 4.15, regen: 10, specialCost: 30, ultCost: 50, specialAction: "leap", specialRange: 5.5,
			specialHold: .60, specialStop: true, specialRoot: true, specialCD: 0.5,
			ultAction: "dash", ultRange: 7.0, ultHold: .65, ultStop: true, ultRoot: true, ultCD: 1.0,
			heavyRange: 2.4,
		}
	case strings.Contains(key, "nemesis"):
		return creatureProfile{
			key: "nemesis", speed: 3.45, regen: 8, specialCost: 50, ultCost: 40, specialAction: "rocket", specialRange: 28.0, specialHold: .85,
			specialRanged: true, specialStop: true, specialRoot: true, specialCD: 1.0,
			ultAction: "tentacle", ultRange: 8.0, ultHold: .60, ultRanged: true, ultStop: true, ultRoot: true, ultCD: 1.0,
			heavyRange: 2.2,
		}
	case strings.Contains(key, "lycan"):
		return creatureProfile{
			key: "lycan", speed: 4.35, regen: 10, specialCost: 35, ultCost: 50, specialAction: "pounce", specialRange: 4.2, specialHold: .55,
			specialStop: true, specialRoot: true, specialCD: 0.1,
			ultAction: "frenzy", ultRange: 2.8, ultHold: .55, ultStop: true, ultRoot: true, ultCD: 1.0,
			heavyRange: 2.2,
		}
	default:
		return creatureProfile{
			key: "creature", speed: 3.90, regen: 10, specialCost: 50, ultCost: 50, specialAction: "strike", specialRange: 2.0, specialHold: .50,
			specialStop: true, specialRoot: true, specialCD: 0.5,
			ultAction: "slam", ultRange: 2.0, ultHold: .50, ultStop: true, ultRoot: true, ultCD: 1.0,
			heavyRange: 2.0,
		}
	}
}

// specialStops returns the distance at which a ready R1 should stop the chase. Enrage only stops once it is
// active (for the leap); its activation is a self-buff that can happen while approaching.
func (p creatureProfile) specialStops(t, enrageUntil float64) (float64, bool) {
	if p.specialAction == "enrage" {
		if t < enrageUntil {
			return p.leapRange, true
		}
		return 0, false
	}
	if p.specialStop {
		return p.specialRange, true
	}
	return 0, false
}

// ultStops returns the distance at which a ready L1 should stop the chase. Self Destruct is only used in melee
// range; it never makes the bot stand still out of reach.
func (p creatureProfile) ultStops() (float64, bool) {
	if p.ultAction == "selfdestruct" {
		return 0, false
	}
	if p.ultStop {
		return p.ultRange, true
	}
	return 0, false
}

// creatureReadyRange is the stop distance of the best ready damaging/gap skill, used before the brain moves so a
// creature with a ranged tool (Hunter acid, Nemesis rocket/tentacles, Tyrant/Jack/Lycan closers) uses it instead
// of running into melee first. Buffs and Self Destruct do not change the chase range.
func creatureReadyRange(st *botState, t float64, p creatureProfile, bowSpecial, bowUlt uint16, bowRange float64) float64 {
	best := 0.0
	energy := st.bowEnergyNow(t, p)
	if bowSpecial != 0 && t >= st.bowNextSkill && (energy >= p.specialCost || (p.specialAction == "enrage" && t < st.bowEnrageUntil)) {
		if r, ok := p.specialStops(t, st.bowEnrageUntil); ok && r > bowRange {
			best = math.Max(best, r)
		}
	}
	if bowUlt != 0 && t >= st.bowNextUlt && energy >= p.ultCost {
		if r, ok := p.ultStops(); ok && r > bowRange {
			best = math.Max(best, r)
		}
	}
	return best
}

const (
	bowEnergyMax = 100.0
	// skillAfterBirth: a body that is still turning into its form refuses a skill, and the bot would believe it used.
	skillAfterBirth = 1.2
	// destructAfterBirth: Self Destruct pressed sooner than this after the transformation never went off.
	destructAfterBirth = 3.5
	// A swing in progress keeps skills from being accepted: within comboTail of one, the button is held for at least
	// comboHold, so that the skill comes out when the swing ends instead of being lost.
	comboTail, comboHold = 0.9, 0.9
	enrageGap            = 0.7
)

// bowEnergyNow refills the skill energy bar up to t and returns it.
func (st *botState) bowEnergyNow(t float64, p creatureProfile) float64 {
	if !st.bowEnergySet {
		st.bowEnergy, st.bowEnergyAt, st.bowEnergySet = bowEnergyMax, t, true
	}
	if t > st.bowEnergyAt {
		st.bowEnergy = math.Min(bowEnergyMax, st.bowEnergy+p.regen*(t-st.bowEnergyAt))
		st.bowEnergyAt = t
	}
	return st.bowEnergy
}

// abilityThink is how long a bot takes to press a skill the game already lets it use, in seconds. Nightmare
// spends the energy bar the moment it can; lower tiers leave it full for a while, like a newer player. Rage and a
// mood that loves skills shorten it.
func abilityThink(aiLevel int, moodLove, rage float64) (float64, float64) {
	var lo, hi float64
	switch aiLevel {
	case 0:
		lo, hi = 3.0, 6.0
	case 1:
		lo, hi = 1.6, 3.2
	case 2:
		lo, hi = 0.8, 1.8
	default:
		lo, hi = 0.1, 0.35
	}
	f := 1.15 - 0.3*moodLove
	if rage > 0 {
		f *= 1 - 0.35*minf(1, rage)
	}
	return lo * f, hi * f
}

// comboPlan is how a bioweapon strings its normal attacks: swings in a row (lo, hi) and how much of the configured
// pause it rests afterwards. Nightmare never rests: it swings for as long as the victim is in reach, the way a
// person holding the button does. Lower tiers leave a gap to run or hit back, shorter on each tier.
func comboPlan(aiLevel int) (int, int, float64) {
	switch aiLevel {
	case 0:
		return 1, 2, 1.2
	case 1:
		return 2, 3, 1.0
	case 2:
		return 3, 4, 0.55
	default:
		return 3, 5, 0
	}
}

// ownCombo is the same for the player's own difficulty: blows in a row and s of rest.
func ownCombo(t brain.Tuned, pause [2]float64) (int, int, float64) {
	hi := max(1, int(t.Combo))
	lo := max(1, hi-1)
	if hi >= 5 {
		lo = hi - 2
	}
	return lo, hi, t.Rest * 2 / (pause[0] + pause[1])
}

// creatureChoice is the attack selected for the next input window.
type creatureChoice struct {
	bits   uint16
	hold   float64
	lookAt bool
	kind   string // normal, heavy, special, ultimate
	action string // enrage, leap, selfdestruct, acid, devour, whirlwind, punch, dash, rocket, tentacle...
	rangeM float64
	root   bool // stop/root the brain while the ability runs
	stop   bool // stop the chase at rangeM while the ability is ready
}

// chooseCreatureAttack picks the best bioweapon action for this tick. Every action requires line of sight (or
// physical melee proximity) and its own real range; melee/dash/leap actions also require the creature to be
// facing the target. Once a choice is returned the hostbot commits to the hold, unless the target disappears or
// the action is a self-buff. roll is [0,1) from the caller (deterministic in tests).
func chooseCreatureAttack(st *botState, aiLevel int, t, dist, dy float64, los, aligned bool, profile creatureProfile,
	bowAtk, bowSpecial, bowUlt, bowHeavy uint16, bowRange float64, pause [2]float64, skillChance, skillLove, rage, roll float64) creatureChoice {
	useChance := math.Min(1, skillChance*(0.80+0.40*skillLove)+0.18*math.Min(1, rage))
	if skillChance <= 0 {
		useChance = 0
	}
	vertical := math.Abs(dy)
	groundOK := los || dist <= 2.0
	rangedOK := (los || dist <= 2.0) && vertical < 4.5
	meleeSkillOK := groundOK && vertical < 3.0 && aligned
	normalOK := (los || dist <= 1.4) && vertical < 2.3 && aligned
	readyAction := t >= st.bowAtkNext
	energy := st.bowEnergyNow(t, profile)

	if st.bowEnrageUntil > 0 && t >= st.bowEnrageUntil {
		st.bowEnrageUntil = 0
	}
	// After a skill: its own recharge, plus the time this bot takes to notice it is back. The other skill waits for
	// the animation to end, so R1 and L1 are never ordered on the same tick.
	setGap := func(kind string, hold, cd float64) {
		lo, hi := abilityThink(aiLevel, skillLove, rage)
		think := randBetween(lo, hi) / math.Max(0.25, skillChance)
		if st.tuned.Set {
			think = st.tuned.Think * randBetween(0.7, 1.3) // what the slider says
		}
		if kind == "ult" {
			st.bowNextUlt = t + hold + cd + think
			st.bowNextSkill = math.Max(st.bowNextSkill, t+hold+0.15)
		} else {
			st.bowNextSkill = t + hold + cd + think
			st.bowNextUlt = math.Max(st.bowNextUlt, t+hold+0.15)
		}
	}
	finish := func(ch creatureChoice, hasCD bool, cdKind string, cd float64) creatureChoice {
		if hasCD {
			if profile.specialAction != "enrage" && st.bowSwingAt > 0 && t-st.bowSwingAt < comboTail {
				ch.hold = math.Max(ch.hold, comboHold)
			}
			setGap(cdKind, ch.hold, cd)
			cost := profile.specialCost
			if cdKind == "ult" {
				cost = profile.ultCost
			}
			if ch.action == "leap" && profile.specialAction == "enrage" {
				cost = 0 // the leap out of Enrage was paid for by Enrage
			}
			st.bowEnergy = math.Max(0, st.bowEnergy-cost)
		}
		st.bowAtkNext = math.Max(st.bowAtkNext, t+ch.hold+0.12)
		if ch.action == "selfdestruct" {
			st.bowSelfDestructAt = t
			st.bowEnrageUntil = 0
		} else if ch.action == "leap" {
			st.bowEnrageUntil = 0 // leap consumes Enrage
		}
		return ch
	}

	// Fat Molded R1 = Enrage, then a leap attack while active, and L1 = Self Destruct (suicide explosion).
	if bowSpecial != 0 && profile.specialAction == "enrage" {
		if t < st.bowEnrageUntil {
			// Self Destruct only after fighting enraged for a moment and when the victim is inside the blast.
			if bowUlt != 0 && aiLevel >= 2 && st.bowNextUlt <= t && readyAction && dist <= profile.ultRange && meleeSkillOK &&
				t-st.bowEnrageAt >= profile.selfDestructAfter && t-st.bornAt >= destructAfterBirth && roll < useChance*0.75 {
				return finish(creatureChoice{bits: bowUlt, hold: profile.ultHold, kind: "ultimate", action: "selfdestruct",
					rangeM: profile.ultRange, root: profile.ultRoot, stop: profile.ultStop}, true, "ult", profile.ultCD)
			}
			if t >= st.bowNextSkill && readyAction && dist > 2.0 && dist <= profile.leapRange && meleeSkillOK &&
				roll < useChance*0.85 {
				return finish(creatureChoice{bits: bowSpecial, hold: profile.specialHold, kind: "special", action: "leap",
					rangeM: profile.leapRange, root: true, stop: true}, true, "special", profile.specialCD)
			}
		} else if t >= st.bowNextSkill && readyAction && energy >= profile.specialCost && dist <= profile.specialRange &&
			groundOK && vertical < 3.2 && roll < useChance*0.85 {
			if st.bowSwingAt > 0 && t-st.bowSwingAt < enrageGap {
				// R1 is a switch here: pressed in the middle of a swing it may be lost, and the next press would
				// then turn on what the bot means to turn off. It lets the swing end first.
				st.bowAtkNext = math.Max(st.bowAtkNext, st.bowSwingAt+enrageGap)
				return creatureChoice{}
			}
			// Activate Enrage as a buff while approaching; no stop and no root, the chase continues.
			st.bowEnergy = math.Max(0, st.bowEnergy-profile.specialCost)

			st.bowEnrageUntil = t + profile.buffDuration
			st.bowEnrageAt = t
			st.bowNextSkill = t + randBetween(0.8, 1.8)
			st.bowAtkNext = math.Max(st.bowAtkNext, t+profile.specialHold+0.08)
			return creatureChoice{bits: bowSpecial, hold: profile.specialHold, kind: "special", action: "enrage", root: false, stop: false}
		}
	}

	// L1 ultimate: only when its own range/visibility/facing conditions hold.
	if bowUlt != 0 && profile.ultAction != "selfdestruct" && t >= st.bowNextUlt && readyAction && energy >= profile.ultCost &&
		roll < useChance*0.90 {
		if profile.ultRanged {
			if dist <= profile.ultRange && rangedOK {
				return finish(creatureChoice{bits: bowUlt, hold: profile.ultHold, lookAt: true, kind: "ultimate",
					action: profile.ultAction, rangeM: profile.ultRange, root: profile.ultRoot, stop: profile.ultStop},
					true, "ult", profile.ultCD)
			}
		} else if dist <= profile.ultRange && meleeSkillOK {
			return finish(creatureChoice{bits: bowUlt, hold: profile.ultHold, kind: "ultimate",
				action: profile.ultAction, rangeM: profile.ultRange, root: profile.ultRoot, stop: profile.ultStop},
				true, "ult", profile.ultCD)
		}
	}

	// R1 special: distinct action/range per bioweapon; never fires at impossible range.
	if bowSpecial != 0 && profile.specialAction != "enrage" && t >= st.bowNextSkill && readyAction &&
		energy >= profile.specialCost && roll < useChance {
		if profile.specialRanged {
			if dist <= profile.specialRange && rangedOK {
				return finish(creatureChoice{bits: bowSpecial, hold: profile.specialHold, lookAt: true, kind: "special",
					action: profile.specialAction, rangeM: profile.specialRange, root: profile.specialRoot, stop: profile.specialStop},
					true, "special", profile.specialCD)
			}
		} else if dist <= profile.specialRange && meleeSkillOK {
			return finish(creatureChoice{bits: bowSpecial, hold: profile.specialHold, kind: "special",
				action: profile.specialAction, rangeM: profile.specialRange, root: profile.specialRoot, stop: profile.specialStop},
				true, "special", profile.specialCD)
		}
	}

	// Melee normal/heavy attacks only inside their real reach, with the creature facing the victim. They come in
	// strings (comboPlan): one swing after the other, a heavy blow to close the string on the harder tiers, then
	// the tier's rest. A skill that becomes usable is chosen above, so it lands in the middle of a string.
	if readyAction && normalOK {
		if dist <= bowRange {
			lo, hi, rest := comboPlan(aiLevel)
			if st.tuned.Set {
				lo, hi, rest = ownCombo(st.tuned, pause)
			}
			if st.bowCombo <= 0 {
				st.bowCombo = lo + int(roll*float64(hi-lo+1))
			}
			last := st.bowCombo == 1
			st.bowCombo--
			if bowHeavy != 0 && aiLevel >= 1 && t >= st.bowNextHeavy && dist <= profile.heavyRange &&
				((last && aiLevel >= 2) || roll < 0.05+0.05*float64(aiLevel)) {
				st.bowNextHeavy = t + randBetween(1.5, 3.5)
				ch := finish(creatureChoice{bits: bowHeavy, hold: 0.32, kind: "heavy", action: "heavy",
					rangeM: profile.heavyRange, root: true, stop: false}, false, "", 0)
				if last && rest > 0 {
					st.bowAtkNext = math.Max(st.bowAtkNext, t+ch.hold+randBetween(pause[0], pause[1])*rest)
				}
				return ch
			}
			if last && rest > 0 {
				st.bowAtkNext = t + 0.22 + randBetween(pause[0], pause[1])*rest
			}
			st.bowSwingAt = t
			return finish(creatureChoice{bits: bowAtk, hold: 0.22, kind: "normal", action: "normal",
				rangeM: bowRange, root: true, stop: false}, false, "", 0)
		}
		st.bowCombo = 0 // out of reach: the string is over
	}
	return creatureChoice{}
}
