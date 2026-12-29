package bots

import (
	"math"
	"strings"

	"renascido/internal/brain"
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
	// cooldown is the game's own recharge time for the skill, in seconds (ActionSkillSetting.cooldown in the
	// character's skill user data). A bot never presses a skill sooner than a person could.
	cooldown float64
	active   float64 // s the effect lasts before the recharge starts counting (0: instant)
	// ctl is when, in seconds after the press, the slot's Ctl bit goes up (0: the skill has none). It is how a real
	// client tells the host that the effect itself is happening: the grenade leaves the hand, the syringe goes in,
	// the drone takes off (getRemoteBits/updateRemote of each skill). Without it the host only plays the pose.
	ctl float64
	// keep: the effect lives on the host only while the Active bit is up, so it stays up for the whole of active.
	keep bool
	// quiet: the client never reports a Trigger edge for this skill.
	quiet bool
	// off: never used by a bot (see HookShot, Stealth and HiddenBlade).
	off bool
}

// skillStartCharge: a new body arrives with its skills half charged (ActionSkillSetting.InitCooldownPercentage).
const skillStartCharge = 0.5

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

// survivorSkillPair returns the two active skills for a character prefab variant, as the game's own data has them:
// slot is the place of the skill in the character's list (SurvivorConditionSetting; SkillSetting.getActionSkillSetting
// 0x140fdf590 gives the first one slot 1), motion is ActionSkillSetting.skillMotionType (FULL_BODY, UPPER_BODY or
// NONE). The host takes a remote's slot bits and motion order as sent, without checking them against the character
// (RemoteSurvivor.usercmdHandler 0x140c9a1d0), so a wrong pair asks for a skill state the character does not have:
// with the guessed table two presses in three did, and nobody saw the bots use a skill. The order of the two
// entries here means nothing. Unknown characters get a pair that tries both slots.
func survivorSkillPair(variant string) [2]skillDef {
	switch variantKey(variant) {
	case "leon":
		return [2]skillDef{
			{slot: 2, name: "WingShooter", motion: "none", toggle: true, rangeM: 25, hold: .7, cooldown: 12, active: 6, keep: true},
			{slot: 1, name: "Kick", motion: "full", rangeM: 2.4, hold: 1.0, melee: true, cooldown: 7},
		}
	case "claire":
		return [2]skillDef{
			{slot: 2, name: "FirstAid", motion: "upper", rangeM: 0, hold: 1.5, cooldown: 10, ctl: .8, quiet: true},
			{slot: 1, name: "ETrap", motion: "upper", rangeM: 10, hold: 1.0, cooldown: 12, ctl: .45, quiet: true},
		}
	case "hunk":
		// Both stay out of the bots' hands: under Stealth Hunk's body showed without an animation however short it was
		// kept, and with Stealth gone he still did for a moment, as long as the blade lasts. He fights with the gun.
		return [2]skillDef{
			{slot: 2, name: "Stealth", motion: "none", toggle: true, rangeM: 0, hold: .75, cooldown: 14, active: 10, keep: true, off: true},
			{slot: 1, name: "HiddenBlade", motion: "full", rangeM: 2.3, hold: 1.0, melee: true, cooldown: 7, off: true},
		}
	case "jill":
		return [2]skillDef{
			{slot: 1, name: "HotDogger", motion: "full", rangeM: 2.6, hold: 1.0, melee: true, cooldown: 7},
			{slot: 2, name: "LandMine", motion: "full", rangeM: 10, hold: 1.1, cooldown: 5, ctl: .5, quiet: true},
		}
	case "chris":
		return [2]skillDef{
			{slot: 2, name: "Tough", motion: "full", toggle: true, rangeM: 0, hold: .9, cooldown: 10, active: 6, ctl: .5, keep: true, quiet: true},
			{slot: 1, name: "ChargeFist", motion: "full", rangeM: 4.0, hold: 1.1, melee: true, cooldown: 7},
		}
	case "ada":
		// HookShot stays out of the bots' hands: on a body driven from here it slides and jumps about without an
		// animation, whether its order lasts half a second or the whole move (seen in two matches).
		return [2]skillDef{
			{slot: 2, name: "HookShot", motion: "full", rangeM: 11, hold: 1.2, cooldown: 12, off: true},
			{slot: 1, name: "BackFlip", motion: "full", rangeM: 2.3, hold: 1.0, melee: true, cooldown: 7},
		}
	case "umbereyes":
		return [2]skillDef{
			{slot: 2, name: "NVD", motion: "upper", toggle: true, rangeM: 0, hold: .9, cooldown: 5, active: 8, ctl: .5, keep: true, quiet: true},
			{slot: 1, name: "FlashGrenade", motion: "upper", rangeM: 10, hold: 1.0, cooldown: 10, ctl: .45, quiet: true},
		}
	case "canine":
		return [2]skillDef{
			{slot: 2, name: "SmellSearch", motion: "upper", toggle: true, rangeM: 0, hold: .9, cooldown: 12, active: 6, ctl: .5, keep: true, quiet: true},
			{slot: 1, name: "Turret", motion: "full", rangeM: 12, hold: 1.1, cooldown: 10, ctl: .5, quiet: true},
		}
	case "lobo":
		return [2]skillDef{
			{slot: 1, name: "AttackStance", motion: "none", toggle: true, rangeM: 0, hold: .65, cooldown: 15, active: 6, keep: true},
			{slot: 2, name: "Charge", motion: "full", rangeM: 6.0, hold: 1.1, melee: true, cooldown: 7, ctl: .25, quiet: true},
		}
	case "nighthowl":
		return [2]skillDef{
			{slot: 2, name: "Drone", motion: "upper", rangeM: 14, hold: 1.1, cooldown: 12, ctl: .5, quiet: true},
			{slot: 1, name: "SonicJam", motion: "full", rangeM: 12, hold: .9, cooldown: 10, quiet: true},
		}
	case "tundra":
		return [2]skillDef{
			{slot: 1, name: "KillerBeeShot", motion: "upper", rangeM: 22, hold: 1.2, cooldown: 7, ctl: .4, quiet: true},
			{slot: 2, name: "FakeVirus", motion: "upper", rangeM: 8, hold: .9, cooldown: 5},
		}
	default:
		// Unknown/new character: try one full-body slot and one upper-body slot so both skill slots are exercised.
		return [2]skillDef{
			{slot: 1, name: "Skill1", motion: "full", rangeM: 6, hold: .55, melee: true, cooldown: 12},
			{slot: 2, name: "Skill2", motion: "upper", rangeM: 20, hold: .55, cooldown: 12},
		}
	}
}

// skillPrecede returns the Precede order bit matching slot and motion type. A skill with no motion of its own
// (motion "none": a real client never orders one for it) has none, and goes by its slot bits alone.
func skillPrecede(slot int, motion string) uint16 {
	if motion == "none" {
		return 0
	}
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

// pressBits is what a press of a skill puts on the wire at once.
func pressBits(d skillDef) uint16 {
	if d.quiet {
		return skillActiveBit(d.slot)
	}
	return skillBitMask(d.slot, d.toggle)
}

// skillTriggerBit is the one-shot edge bit for the slot, cleared after the press edge is sent for a few ticks.
// skillActiveBit is the "this skill is running" bit of a slot in the skill bits (St8c).
func skillActiveBit(slot int) uint16 {
	if slot == 2 {
		return 0x0010
	}
	return 0x0001
}

// skillCtlBit is the "the effect is happening" bit of a slot (see skillDef.ctl).
func skillCtlBit(slot int) uint16 {
	if slot == 2 {
		return 0x0020
	}
	return 0x0002
}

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
	if reloading || rolling || !hasTarget || d.off {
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
	if d.name == "Stealth" && dist > 20 {
		return false // going unseen is for the walk up to the target, not for a fight across the map
	}
	// Offensive/melee skills need a real line of sight (aimUp: the brain has the target in view and has
	// finished its reaction delay). Self-buffs/defensive skills (range 0, not melee) can be used anytime.
	if (d.rangeM > 0 || d.melee) && !aimUp {
		return false
	}
	return true
}

// skillSlack is how far past the real recharge a bot presses a skill again, as a factor of that recharge (never
// under 1). Nightmare uses a skill the moment the game gives it back; lower tiers notice later, like a newer
// player. A furious bot, or one in a mood that loves its skills, wastes less of that time.
func skillSlack(aiLevel int, skillLove float64, rage float64, skillChance float64) (float64, float64) {
	var lo, hi float64
	switch aiLevel {
	case 0:
		lo, hi = 1.8, 3.2
	case 1:
		lo, hi = 1.3, 2.0
	case 2:
		lo, hi = 1.05, 1.35
	default:
		lo, hi = 1.0, 1.08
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
	return 1 + (lo-1)*factor, 1 + (hi-1)*factor
}

// skillChain is the pause between the end of one skill and the start of the other one, in seconds: a practised
// player chains Stealth into the blade at once, a beginner takes a moment.
func skillChain(aiLevel int) (float64, float64) {
	switch aiLevel {
	case 0:
		return 2.5, 5.0
	case 1:
		return 1.2, 2.6
	case 2:
		return 0.6, 1.4
	default:
		return 0.25, 0.7
	}
}

// skillStartReady is when each skill of a new body is first charged.
func skillStartReady(variant string, t float64) [2]float64 {
	defs := survivorSkillPair(variant)
	return [2]float64{t + defs[0].cooldown*(1-skillStartCharge), t + defs[1].cooldown*(1-skillStartCharge)}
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
	ready [2]float64, nextAt float64, turn, aiLevel int, mood brain.Personality, rage, skillChance float64, fits ...func(skillDef) bool) (skillSelection, float64, [2]float64, int, bool) {
	if !hasTarget || t < nextAt || reloading || rolling || state == "catchup" || state == "reload" {
		return skillSelection{}, nextAt, ready, turn, false
	}
	defs := survivorSkillPair(variant)
	lo, hi := skillSlack(aiLevel, mood.SkillLove, rage, skillChance)
	first := ((turn % 2) + 2) % 2
	order := []int{first, 1 - first}
	// In reach, the close-range move goes first: nobody answers a fight at arm's length with a distant self-buff.
	if distFoe <= 4.0 {
		if !defs[first].melee && defs[1-first].melee && skillAllowed(defs[1-first], distFoe, hasTarget, aimUp, state, reloading, rolling) && t >= ready[1-first] {
			order = []int{1 - first, first}
		}
	}
	for _, idx := range order {
		def := defs[idx]
		if t < ready[idx] || !skillAllowed(def, distFoe, hasTarget, aimUp, state, reloading, rolling) {
			continue
		}
		if len(fits) > 0 && !fits[0](def) {
			continue // charged, but this is not the moment for it
		}
		// The skill comes back when the game recharges it (after its effect ends), plus the time this bot takes to
		// notice; the other skill can follow after a short chain pause.
		ready[idx] = t + def.hold + def.active + def.cooldown*randBetween(lo, hi)
		clo, chi := skillChain(aiLevel)
		next := t + def.hold + randBetween(clo, chi)
		return skillSelection{def: def, order: skillPrecede(def.slot, def.motion), bits: pressBits(def), fullBody: def.motion == "full"}, next, ready, turn + 1, true
	}
	return skillSelection{}, t + 0.35, ready, turn, false
}

// skillMoment is what a person looks at before pressing a skill.
type skillMoment struct {
	foe       brain.Kind
	dist, dy  float64
	los       bool    // the target is in plain view
	unseen    bool    // the target is not looking this way
	sinceShot float64 // s since this bot last fired
	sinceHit  float64 // s since it was last hit
	health    float64 // 0..1, or -1 when it cannot be read
	bladeSoon bool    // its close move will be ready by the time it gets there
}

// fits says whether this is the moment for a skill, beyond range and recharge (skillAllowed).
func (m skillMoment) fits(d skillDef) bool {
	switch d.name {
	case "Stealth":
		// The cloak is for walking up to somebody near who has not seen him, with the blade ready. In the middle of a
		// shoot-out his own next shot takes it off.
		return m.foe == brain.Survivor && m.bladeSoon && m.dist >= 4 && m.dist <= cloakFar && (!m.los || m.unseen) &&
			m.sinceShot > 0.6 && m.sinceHit > 1.0
	case "FirstAid":
		return m.health < 0 || m.health < 0.75
	case "Tough":
		return m.sinceHit < 2 || m.los && m.dist < 10
	case "NVD", "SmellSearch":
		return !m.los // to find somebody, not to look at them
	}
	if d.melee {
		return math.Abs(m.dy) < 1.2 && m.los
	}
	return true
}
