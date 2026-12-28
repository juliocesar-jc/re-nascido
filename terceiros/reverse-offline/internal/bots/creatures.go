package bots

import (
	"math"
	"strings"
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
type creatureProfile struct {
	key   string
	speed float64 // honest base movement speed of this bioweapon (script creature_speed overrides it)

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
			key: "fatmolded", speed: 3.10, specialAction: "enrage", specialRange: 12.0, specialHold: .22, specialCD: 1.0,
			buffDuration: 7.5, leapRange: 4.6, selfDestructAfter: 2.2,
			ultAction: "selfdestruct", ultRange: 2.2, ultHold: .40, ultRoot: true, ultCD: 2.0,
			heavyRange: 2.2,
		}
	case strings.Contains(key, "hunter"):
		return creatureProfile{
			key: "hunter", speed: 4.25, specialAction: "acid", specialRange: 8.0, specialHold: .55, specialRanged: true,
			specialStop: true, specialRoot: true, specialCD: 1.5,
			ultAction: "devour", ultRange: 2.2, ultHold: .50, ultStop: true, ultRoot: true, ultCD: 1.0,
			heavyRange: 2.2,
		}
	case strings.Contains(key, "jack"):
		return creatureProfile{
			key: "jackbaker", speed: 3.80, specialAction: "whirlwind", specialRange: 4.5, specialHold: .75,
			specialStop: true, specialRoot: true, specialCD: 1.5,
			ultAction: "punch", ultRange: 2.1, ultHold: .45, ultStop: true, ultRoot: true, ultCD: 1.0,
			heavyRange: 2.3,
		}
	case strings.Contains(key, "tyrant"):
		return creatureProfile{
			key: "supertyrant", speed: 4.15, specialAction: "leap", specialRange: 5.5, specialHold: .60,
			specialStop: true, specialRoot: true, specialCD: 1.3,
			ultAction: "dash", ultRange: 7.0, ultHold: .65, ultStop: true, ultRoot: true, ultCD: 1.1,
			heavyRange: 2.4,
		}
	case strings.Contains(key, "nemesis"):
		return creatureProfile{
			key: "nemesis", speed: 3.45, specialAction: "rocket", specialRange: 28.0, specialHold: .85, specialRanged: true,
			specialStop: true, specialRoot: true, specialCD: 2.4,
			ultAction: "tentacle", ultRange: 8.0, ultHold: .60, ultRanged: true, ultStop: true, ultRoot: true, ultCD: 1.2,
			heavyRange: 2.2,
		}
	case strings.Contains(key, "lycan"):
		return creatureProfile{
			key: "lycan", speed: 4.35, specialAction: "pounce", specialRange: 4.2, specialHold: .55,
			specialStop: true, specialRoot: true, specialCD: 1.5,
			ultAction: "frenzy", ultRange: 2.8, ultHold: .55, ultStop: true, ultRoot: true, ultCD: 1.0,
			heavyRange: 2.2,
		}
	default:
		return creatureProfile{
			key: "creature", speed: 3.90, specialAction: "strike", specialRange: 2.0, specialHold: .50,
			specialStop: true, specialRoot: true, specialCD: 1.6,
			ultAction: "slam", ultRange: 2.0, ultHold: .50, ultStop: true, ultRoot: true, ultCD: 1.2,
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
	if bowSpecial != 0 && t >= st.bowNextSkill {
		if r, ok := p.specialStops(t, st.bowEnrageUntil); ok && r > bowRange {
			best = math.Max(best, r)
		}
	}
	if bowUlt != 0 && t >= st.bowNextUlt {
		if r, ok := p.ultStops(); ok && r > bowRange {
			best = math.Max(best, r)
		}
	}
	return best
}

// abilityGap is the cooldown between special/ultimate attempts for the difficulty. Rage and mood shorten it;
// each profile scales this by its own cooldown so a rocket is not fired as often as a bite.
func abilityGap(aiLevel int, kind string, moodLove, rage float64) (float64, float64) {
	var lo, hi float64
	if kind == "ult" {
		switch aiLevel {
		case 0:
			lo, hi = 18, 26
		case 1:
			lo, hi = 13, 19
		case 2:
			lo, hi = 8, 13
		default:
			lo, hi = 4.5, 8.0
		}
	} else {
		switch aiLevel {
		case 0:
			lo, hi = 8, 13
		case 1:
			lo, hi = 5.5, 9
		case 2:
			lo, hi = 3.0, 5.5
		default:
			lo, hi = 1.5, 3.2
		}
	}
	f := 1.15 - 0.3*moodLove
	if rage > 0 {
		f *= 1 - 0.35*minf(1, rage)
	}
	return lo * f, hi * f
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
	if st.bowEnrageUntil > 0 && t >= st.bowEnrageUntil {
		st.bowEnrageUntil = 0
	}
	setGap := func(kind string, cd float64) {
		lo, hi := abilityGap(aiLevel, kind, skillLove, rage)
		mult := 1 / math.Max(0.25, skillChance)
		wait := randBetween(lo, hi) * mult * cd
		if kind == "ult" {
			st.bowNextUlt = t + wait
		} else {
			st.bowNextSkill = t + wait
		}
	}
	finish := func(ch creatureChoice, hasCD bool, cdKind string, cd float64) creatureChoice {
		if hasCD {
			setGap(cdKind, cd)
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
				t-st.bowEnrageAt >= profile.selfDestructAfter && roll < useChance*0.75 {
				return finish(creatureChoice{bits: bowUlt, hold: profile.ultHold, kind: "ultimate", action: "selfdestruct",
					rangeM: profile.ultRange, root: profile.ultRoot, stop: profile.ultStop}, true, "ult", profile.ultCD)
			}
			if t >= st.bowNextSkill && readyAction && dist > 2.0 && dist <= profile.leapRange && meleeSkillOK &&
				roll < useChance*0.85 {
				return finish(creatureChoice{bits: bowSpecial, hold: profile.specialHold, kind: "special", action: "leap",
					rangeM: profile.leapRange, root: true, stop: true}, true, "special", profile.specialCD)
			}
		} else if t >= st.bowNextSkill && readyAction && dist <= profile.specialRange && groundOK && vertical < 3.2 &&
			roll < useChance*0.85 {
			// Activate Enrage as a buff while approaching; no stop and no root, the chase continues.
			st.bowEnrageUntil = t + profile.buffDuration
			st.bowEnrageAt = t
			st.bowNextSkill = t + randBetween(0.8, 1.8)
			st.bowAtkNext = math.Max(st.bowAtkNext, t+profile.specialHold+0.08)
			return creatureChoice{bits: bowSpecial, hold: profile.specialHold, kind: "special", action: "enrage", root: false, stop: false}
		}
	}

	// L1 ultimate: only when its own range/visibility/facing conditions hold.
	if bowUlt != 0 && profile.ultAction != "selfdestruct" && t >= st.bowNextUlt && readyAction && roll < useChance*0.90 {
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
	if bowSpecial != 0 && profile.specialAction != "enrage" && t >= st.bowNextSkill && readyAction && roll < useChance {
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

	// Melee normal/heavy attacks only inside their real reach, with the creature facing the victim.
	if readyAction && normalOK {
		if dist <= bowRange {
			if bowHeavy != 0 && aiLevel >= 2 && t >= st.bowNextHeavy && dist <= profile.heavyRange &&
				roll < 0.18+0.07*float64(aiLevel) {
				st.bowNextHeavy = t + randBetween(1.5, 3.5)
				return finish(creatureChoice{bits: bowHeavy, hold: 0.32, kind: "heavy", action: "heavy",
					rangeM: profile.heavyRange, root: true, stop: false}, false, "", 0)
			}
			st.bowAtkNext = t + randBetween(pause[0], pause[1])
			return finish(creatureChoice{bits: bowAtk, hold: 0.22, kind: "normal", action: "normal",
				rangeM: bowRange, root: true, stop: false}, false, "", 0)
		}
	}
	return creatureChoice{}
}
