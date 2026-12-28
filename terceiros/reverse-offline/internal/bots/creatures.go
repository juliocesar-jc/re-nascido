package bots

import (
	"math"
	"strings"
)

// Creature (bioweapon) ability profiles. Each BOW has a normal attack plus special/ultimate actions bound by its
// own control table; the old code pressed everything only inside the 1.9 m melee reach, so Nemesis's rocket or
// Hunter's acid spray could never be used. Ranges are tuned from RE:Verse community/mechanics research and may be
// overridden by the script. LookAt sets the aim ray for ranged/lock-on skills.

type creatureProfile struct {
	key           string
	specialRange  float64
	ultRange      float64
	specialHold   float64
	ultHold       float64
	rangedSpecial bool
	rangedUlt     bool
	heavyRange    float64
}

func creatureProfileFor(variant string) creatureProfile {
	key := strings.ToLower(variant)
	switch {
	case strings.Contains(key, "fatmolded"):
		return creatureProfile{key: "fatmolded", specialRange: 3.4, ultRange: 4.5, specialHold: .55, ultHold: .55, heavyRange: 2.4}
	case strings.Contains(key, "hunter"):
		return creatureProfile{key: "hunter", specialRange: 4.0, ultRange: 11.0, specialHold: .55, ultHold: .7, rangedUlt: true, heavyRange: 2.5}
	case strings.Contains(key, "jack"):
		return creatureProfile{key: "jackbaker", specialRange: 5.5, ultRange: 5.5, specialHold: .55, ultHold: .6, heavyRange: 2.8}
	case strings.Contains(key, "tyrant"):
		return creatureProfile{key: "supertyrant", specialRange: 9.0, ultRange: 9.0, specialHold: .55, ultHold: .6, heavyRange: 2.8}
	case strings.Contains(key, "nemesis"):
		return creatureProfile{key: "nemesis", specialRange: 10.0, ultRange: 25.0, specialHold: .6, ultHold: .8, rangedSpecial: true, rangedUlt: true, heavyRange: 2.6}
	case strings.Contains(key, "lycan"):
		return creatureProfile{key: "lycan", specialRange: 7.0, ultRange: 8.0, specialHold: .5, ultHold: .55, heavyRange: 2.6}
	default:
		return creatureProfile{key: "creature", specialRange: 5.0, ultRange: 7.0, specialHold: .55, ultHold: .6, heavyRange: 2.4}
	}
}

// abilityGap is the cooldown between special/ultimate attempts for the difficulty. Rage and mood shorten it.
func abilityGap(aiLevel int, kind string, moodLove, rage float64) (float64, float64) {
	var lo, hi float64
	if kind == "ult" {
		switch aiLevel {
		case 0:
			lo, hi = 24, 34
		case 1:
			lo, hi = 18, 26
		case 2:
			lo, hi = 10, 16
		default:
			lo, hi = 5.5, 9.5
		}
	} else {
		switch aiLevel {
		case 0:
			lo, hi = 9, 15
		case 1:
			lo, hi = 6.5, 11
		case 2:
			lo, hi = 3.5, 6.5
		default:
			lo, hi = 1.8, 4.0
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
	kind   string // normal, heavy, special, ultimate or ""
}

// chooseCreatureAttack picks the best bioweapon action for this tick: ranged/gap skill when in its range and
// cooldown, heavy attack against strafing targets on harder tiers, normal melee otherwise. roll is [0,1) from the
// caller (deterministic in tests); normal attacks obey the pause and every skill has its own cooldown.
func chooseCreatureAttack(st *botState, aiLevel int, t, dist, dy float64, los bool, profile creatureProfile,
	bowAtk, bowSpecial, bowUlt, bowHeavy uint16, bowRange float64, pause [2]float64, skillChance, skillLove, rage, roll float64) creatureChoice {
	useChance := math.Min(1, skillChance*(0.75+0.5*skillLove)+0.15*math.Min(1, rage))
	canSkill := (los || dist <= 3.5) && math.Abs(dy) < 3.5
	specialReady := bowSpecial != 0 && t >= st.bowNextSkill
	ultReady := bowUlt != 0 && t >= st.bowNextUlt
	if canSkill {
		if ultReady && dist <= profile.ultRange && roll < useChance*0.9 &&
			(dist > bowRange || aiLevel >= 2 || rage > 0.3 || st.bowAtkCount > 0) {
			lo, hi := abilityGap(aiLevel, "ult", skillLove, rage)
			mult := 1 / math.Max(0.25, skillChance)
			st.bowNextUlt = t + randBetween(lo, hi)*mult
			st.bowAtkNext = t + profile.ultHold + 0.12
			return creatureChoice{bits: bowUlt, hold: profile.ultHold, lookAt: profile.rangedUlt, kind: "ultimate"}
		}
		if specialReady && dist <= profile.specialRange && roll < useChance &&
			(dist > bowRange || aiLevel >= 1 || rage > 0.2) {
			lo, hi := abilityGap(aiLevel, "special", skillLove, rage)
			mult := 1 / math.Max(0.25, skillChance)
			st.bowNextSkill = t + randBetween(lo, hi)*mult
			st.bowAtkNext = t + profile.specialHold + 0.12
			return creatureChoice{bits: bowSpecial, hold: profile.specialHold, lookAt: profile.rangedSpecial, kind: "special"}
		}
	}
	if dist <= bowRange && math.Abs(dy) < 2.5 && t >= st.bowAtkNext {
		if bowHeavy != 0 && aiLevel >= 2 && t >= st.bowNextHeavy && dist <= profile.heavyRange &&
			roll < 0.16+0.08*float64(aiLevel) {
			st.bowNextHeavy = t + randBetween(1.5, 3.5)
			st.bowAtkNext = t + 0.32 + 0.10
			return creatureChoice{bits: bowHeavy, hold: 0.32, kind: "heavy"}
		}
		st.bowAtkNext = t + randBetween(pause[0], pause[1])
		return creatureChoice{bits: bowAtk, hold: 0.25, kind: "normal"}
	}
	return creatureChoice{}
}
