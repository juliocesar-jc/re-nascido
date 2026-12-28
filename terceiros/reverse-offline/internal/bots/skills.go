package bots

import (
	"strings"

	"reverse-offline/internal/brain"
)

// Survivor skill table and command sequencing. The game's St8c (skillBits) low 16 bits are a 4-bit group per slot:
// Active 0x1/0x10, Ctl 0x2/0x20, Trigger 0x4/0x40, Ex 0x8/0x80. The bots used to send only Precede animation orders
// with St8c=0, so the skill condition state machines never ran. A press starts with Active|Trigger for the edge,
// keeps Active during the hold, and releases with a PrecedeID bump; a full-body skill also releases FOCUS_HOLD.

type skillDef struct {
	slot   int // 1 (L1) or 2 (R1)
	name   string
	motion string // "full" or "upper"
	toggle bool
	rangeM float64 // max range from the target to consider it (0 = any)
	hold   float64 // seconds to keep St8c/Precede held
	melee  bool
}

// variantKey normalizes a prefab character name.
func variantKey(v string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(v) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// survivorSkillPair returns the two active skills for a character prefab variant. Names are evidence-based from the
// game's USR skill resources; motion types follow their skill class (melee/device/heal full body, aim/gun buff upper
// body). Unknown characters get a safe pair that still lets the bot try both skill slots.
func survivorSkillPair(variant string) [2]skillDef {
	switch variantKey(variant) {
	case "leon":
		return [2]skillDef{
			{slot: 1, name: "WingShooter", motion: "upper", toggle: true, rangeM: 25, hold: .7},
			{slot: 2, name: "Kick", motion: "full", rangeM: 3.0, hold: .6, melee: true},
		}
	case "claire":
		return [2]skillDef{
			{slot: 1, name: "FirstAid", motion: "full", rangeM: 0, hold: .65},
			{slot: 2, name: "ETrap", motion: "full", rangeM: 8, hold: .6},
		}
	case "hunk":
		return [2]skillDef{
			{slot: 1, name: "Stealth", motion: "full", toggle: true, rangeM: 0, hold: .75},
			{slot: 2, name: "HiddenBlade", motion: "full", rangeM: 3.0, hold: .6, melee: true},
		}
	case "jill":
		return [2]skillDef{
			{slot: 1, name: "HotDogger", motion: "full", rangeM: 3.2, hold: .6, melee: true},
			{slot: 2, name: "LandMine", motion: "full", rangeM: 8, hold: .6},
		}
	case "chris":
		return [2]skillDef{
			{slot: 1, name: "Tough", motion: "upper", toggle: true, rangeM: 0, hold: .65},
			{slot: 2, name: "ChargeFist", motion: "full", rangeM: 4.0, hold: .65, melee: true},
		}
	case "ada":
		return [2]skillDef{
			{slot: 1, name: "HookShot", motion: "upper", rangeM: 12, hold: .55},
			{slot: 2, name: "BackFlip", motion: "full", rangeM: 4.0, hold: .55, melee: true},
		}
	case "umbereyes":
		return [2]skillDef{
			{slot: 1, name: "NVD", motion: "upper", toggle: true, rangeM: 0, hold: .7},
			{slot: 2, name: "FlashGrenade", motion: "full", rangeM: 10, hold: .55},
		}
	case "canine":
		return [2]skillDef{
			{slot: 1, name: "SmellSearch", motion: "upper", toggle: true, rangeM: 0, hold: .7},
			{slot: 2, name: "Turret", motion: "full", rangeM: 12, hold: .6},
		}
	case "lobo":
		return [2]skillDef{
			{slot: 1, name: "AttackStance", motion: "upper", toggle: true, rangeM: 0, hold: .65},
			{slot: 2, name: "Charge", motion: "full", rangeM: 6.0, hold: .65, melee: true},
		}
	case "nighthowl":
		return [2]skillDef{
			{slot: 1, name: "Drone", motion: "upper", rangeM: 14, hold: .6},
			{slot: 2, name: "SonicJam", motion: "upper", rangeM: 12, hold: .55},
		}
	case "tundra":
		return [2]skillDef{
			{slot: 1, name: "KillerBeeShot", motion: "upper", rangeM: 22, hold: .6},
			{slot: 2, name: "FakeVirus", motion: "full", rangeM: 8, hold: .55},
		}
	default:
		// Unknown/new character: try one full-body slot and one upper-body slot so both skill slots are exercised.
		return [2]skillDef{
			{slot: 1, name: "Skill1", motion: "full", rangeM: 6, hold: .55, melee: true},
			{slot: 2, name: "Skill2", motion: "upper", rangeM: 20, hold: .55},
		}
	}
}

// skillPrecede returns the Precede order bit matching slot and motion type.
func skillPrecede(slot int, motion string) uint16 {
	full := motion != "upper"
	if full {
		if slot == 1 {
			return 0x1000
		}
		return 0x2000
	}
	if slot == 1 {
		return 0x4000
	}
	return 0x8000
}

// skillBitMask returns the St8c UL press mask: Active|Trigger. The first ~0.12 s of the hold carries Trigger (the
// one-shot edge the engine consumes); the rest keeps Active. Never sends Ctl/Ex or the DL high half.
func skillBitMask(slot int, _ bool) uint16 {
	active, trigger := uint16(0x0001), uint16(0x0004)
	if slot == 2 {
		active, trigger = 0x0010, 0x0040
	}
	return active | trigger
}

// skillTriggerBit is the one-shot edge bit for the slot, cleared after the press edge is sent for a few ticks.
func skillTriggerBit(slot int) uint16 {
	if slot == 2 {
		return 0x0040
	}
	return 0x0004
}

// skillAllowed says whether a skill can start now in the current brain state and distance. Defensive/self skills
// (rangeM 0) are allowed while retreating and under fire; melee skills need the target close; all skills stop while
// reloading, rolling or already holding another skill.
func skillAllowed(d skillDef, dist float64, hasTarget, aimUp bool, state string, reloading, rolling bool) bool {
	if reloading || rolling || !hasTarget {
		return false
	}
	if d.rangeM > 0 && dist > d.rangeM {
		return false
	}
	if d.melee && dist > d.rangeM+0.8 {
		return false
	}
	if state == "catchup" || state == "reload" {
		return false
	}
	// Offensive/melee skills need a real line of sight (aimUp: the brain has the target in view and has
	// finished its reaction delay). Self-buffs/defensive skills (range 0, not melee) can be used anytime.
	if (d.rangeM > 0 || d.melee) && !aimUp {
		return false
	}
	return true
}

// skillGap returns the time range between survivor skill attempts for the difficulty and mood. Easy/medium use
// skills rarely and slowly; hard/nightmare use them often, and a furious bot uses them even more.
func skillGap(aiLevel int, skillLove float64, rage float64, skillChance float64) (float64, float64) {
	var lo, hi float64
	switch aiLevel {
	case 0:
		lo, hi = 7.5, 12.0
	case 1:
		lo, hi = 4.5, 8.0
	case 2:
		lo, hi = 2.0, 4.0
	default:
		lo, hi = 1.0, 2.2
	}
	factor := 1.25 - 0.5*skillLove // 1.0 neutral
	if rage > 0 {
		factor *= 1 - 0.35*minf(1, rage)
	}
	chance := skillChance
	if chance < 0.2 {
		chance = 0.2
	}
	factor /= chance
	return lo * factor, hi * factor
}

func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// skillSelection is one survivor skill activation chosen for this tick.
type skillSelection struct {
	def         skillDef
	order, bits uint16
	fullBody    bool
}

// pickSurvivorSkill decides whether a survivor can start a skill now. It alternates prefered slots, checks range
// and readiness, and returns the updated cadence/cooldown fields. It never returns a skill while reloading/rolling.
func pickSurvivorSkill(variant string, t, distFoe float64, hasTarget, aimUp bool, state string, reloading, rolling bool,
	ready [2]float64, nextAt float64, turn, aiLevel int, mood brain.Personality, rage, skillChance float64) (skillSelection, float64, [2]float64, int, bool) {
	if !hasTarget || t < nextAt || reloading || rolling || state == "catchup" || state == "reload" {
		return skillSelection{}, nextAt, ready, turn, false
	}
	defs := survivorSkillPair(variant)
	lo, hi := skillGap(aiLevel, mood.SkillLove, rage, skillChance)
	first := ((turn % 2) + 2) % 2
	order := []int{first, 1 - first}
	// Hot/aggressive bots finish a close fight with their melee/gap skill instead of politely alternating to a
	// distant self-buff; patient/strategic ones keep the alternating order and save the skill for its range.
	if distFoe <= 4.0 && (mood.Aggression+0.45*rage > 0.78) {
		if !defs[first].melee && defs[1-first].melee && skillAllowed(defs[1-first], distFoe, hasTarget, aimUp, state, reloading, rolling) && t >= ready[1-first] {
			order = []int{1 - first, first}
		}
	}
	for _, idx := range order {
		def := defs[idx]
		if t < ready[idx] || !skillAllowed(def, distFoe, hasTarget, aimUp, state, reloading, rolling) {
			continue
		}
		// Per-slot reuse is longer than the global cadence so the two skills alternate naturally instead of
		// spamming the same buff/toggle every tick, while Nightmare still chains them aggressively.
		ready[idx] = t + randBetween(lo, hi)*1.8
		next := t + randBetween(lo, hi)
		return skillSelection{def: def, order: skillPrecede(def.slot, def.motion), bits: skillBitMask(def.slot, def.toggle), fullBody: def.motion == "full"}, next, ready, turn + 1, true
	}
	return skillSelection{}, t + 0.35, ready, turn, false
}
