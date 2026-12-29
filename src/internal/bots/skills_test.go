package bots

import (
	"fmt"
	"math"
	"testing"

	"renascido/internal/brain"
)

func TestSurvivorSkillMasksAndTable(t *testing.T) {
	leon := survivorSkillPair("Leon")
	if leon[0].name != "WingShooter" || leon[0].motion != "none" || leon[0].slot != 2 || !leon[0].toggle ||
		leon[1].name != "Kick" || leon[1].motion != "full" || leon[1].slot != 1 {
		t.Fatalf("Leon skills: %+v", leon)
	}
	// The game's own data: the place of each skill in its character's list, and its kind of motion.
	want := map[string][2]string{ // character: {slot 1, slot 2}
		"Leon": {"Kick full", "WingShooter none"}, "Claire": {"ETrap upper", "FirstAid upper"},
		"Hunk": {"HiddenBlade full", "Stealth none"}, "Jill": {"HotDogger full", "LandMine full"},
		"Chris": {"ChargeFist full", "Tough full"}, "Ada": {"BackFlip full", "HookShot full"},
		"UmberEyes": {"FlashGrenade upper", "NVD upper"}, "Canine": {"Turret full", "SmellSearch upper"},
		"Lobo": {"AttackStance none", "Charge full"}, "NightHowl": {"SonicJam full", "Drone upper"},
		"Tundra": {"KillerBeeShot upper", "FakeVirus upper"},
	}
	orders := map[string]uint16{"1 full": 0x1000, "2 full": 0x2000, "1 upper": 0x4000, "2 upper": 0x8000, "1 none": 0, "2 none": 0}
	for who, w := range want {
		got := [2]string{}
		for _, d := range survivorSkillPair(who) {
			if d.slot < 1 || d.slot > 2 || got[d.slot-1] != "" {
				t.Fatalf("%s: slots of %+v", who, survivorSkillPair(who))
			}
			got[d.slot-1] = d.name + " " + d.motion
			if o := skillPrecede(d.slot, d.motion); o != orders[fmt.Sprintf("%d %s", d.slot, d.motion)] {
				t.Errorf("%s %s: order %#x", who, d.name, o)
			}
		}
		if got != w {
			t.Errorf("%s: skills %v, the game has %v", who, got, w)
		}
	}
	if got := skillPrecede(1, "upper"); got != 0x4000 {
		t.Errorf("slot 1 upper precede = %#x", got)
	}
	if got := skillPrecede(2, "full"); got != 0x2000 {
		t.Errorf("slot 2 full precede = %#x", got)
	}
	if got := skillBitMask(1, false); got != 0x0005 {
		t.Errorf("slot 1 press = %#x, want Active|Trigger", got)
	}
	if got := skillBitMask(2, true); got != 0x0050 {
		t.Errorf("slot 2 press = %#x, want Active|Trigger", got)
	}
	if got := skillTriggerBit(2); got != 0x0040 {
		t.Errorf("slot 2 trigger = %#x", got)
	}
	for _, b := range []uint16{skillBitMask(1, false), skillBitMask(2, false)} {
		if b&0xff00 != 0 {
			t.Errorf("client sent DL bits: %#x", b)
		}
	}
}

func TestPickSurvivorSkill(t *testing.T) {
	mood := brain.NeutralPersonality()
	sel, next, ready, turn, ok := pickSurvivorSkill("Claire", 10, 12, true, true, "retreat", false, false,
		[2]float64{}, 0, 0, 3, mood, 0, 1.0)
	if !ok || sel.bits == 0 || sel.order == 0 || sel.def.name != "FirstAid" && sel.def.name != "ETrap" {
		t.Fatalf("skill not selected in retreat: %+v ok=%v", sel, ok)
	}
	if next <= 10 || ready[0] <= 10 && ready[1] <= 10 {
		t.Fatalf("cooldowns not set: next=%.1f ready=%v", next, ready)
	}
	if _, _, _, _, ok := pickSurvivorSkill("Claire", 10, 2, true, true, "fight", true, false, ready, 0, turn, 3, mood, 0, 1); ok {
		t.Fatal("skill started while reloading")
	}
	if _, _, _, _, ok := pickSurvivorSkill("Claire", 10, 2, true, true, "fight", false, true, ready, 0, turn, 3, mood, 0, 1); ok {
		t.Fatal("skill started while rolling")
	}
	if _, _, _, _, ok := pickSurvivorSkill("Claire", 10, 2, false, true, "fight", false, false, ready, 0, turn, 3, mood, 0, 1); ok {
		t.Fatal("skill started with no target")
	}
}

// A skill is never pressed again before the game has recharged it, on any difficulty; the lower tiers only take
// longer to notice it is back.
func TestSkillSlackNeverBeatsTheGameCooldown(t *testing.T) {
	prevHi := 0.0
	for ai := 3; ai >= 0; ai-- {
		for _, rage := range []float64{0, 1.5} {
			for _, love := range []float64{0, .5, 1} {
				lo, hi := skillSlack(ai, love, rage, 1)
				if lo < 1 || hi < lo {
					t.Fatalf("ai %d rage %.1f love %.1f: slack %.2f-%.2f goes under the real cooldown", ai, rage, love, lo, hi)
				}
			}
		}
		_, hi := skillSlack(ai, .5, 0, 1)
		if hi <= prevHi {
			t.Fatalf("ai %d is not slower than the tier above: %.2f <= %.2f", ai, hi, prevHi)
		}
		prevHi = hi
	}
	mood := brain.NeutralPersonality()
	for _, v := range []string{"Leon", "Claire", "Hunk", "Jill", "Chris", "Ada", "UmberEyes", "Canine", "Lobo", "NightHowl", "Tundra"} {
		for i, def := range survivorSkillPair(v) {
			if def.cooldown < 5 || def.cooldown > 15 {
				t.Fatalf("%s %s: cooldown %.0f is not the game's", v, def.name, def.cooldown)
			}
			_ = i
		}
	}
	// 60 s of a Nightmare Leon glued to its target: each skill at most once per real cooldown.
	ready, next, turn := skillStartReady("Leon", 0), 0.0, 0
	uses := map[string][]float64{}
	for k := 0; k < 60*80; k++ {
		now := float64(k) / 80
		sel, n, r, tn, ok := pickSurvivorSkill("Leon", now, 2.0, true, true, "fight", false, false, ready, next, turn, 3, mood, 1.5, 1)
		next, ready, turn = n, r, tn
		if ok {
			uses[sel.def.name] = append(uses[sel.def.name], now)
		}
	}
	for _, def := range survivorSkillPair("Leon") {
		u := uses[def.name]
		if len(u) < 2 {
			t.Fatalf("%s used %d times in 60 s: the bot sits on a charged skill", def.name, len(u))
		}
		if u[0] < def.cooldown*(1-skillStartCharge) {
			t.Fatalf("%s used at %.1f s, before its starting half charge", def.name, u[0])
		}
		for i := 1; i < len(u); i++ {
			if u[i]-u[i-1] < def.cooldown {
				t.Fatalf("%s pressed again after %.2f s; the game recharges it in %.0f s", def.name, u[i]-u[i-1], def.cooldown)
			}
		}
	}
}

func TestCreatureProfilesAndAbilities(t *testing.T) {
	// Controls verified from RE:Verse: R1 = Active Skill 2 (SPECIAL_SKILL 0x10), L1 = Active Skill 1 (ULTIMATE 0x20).
	nem := creatureProfileFor("Nemesis")
	if nem.specialAction != "rocket" || !nem.specialRanged || nem.specialRange < 20 || nem.ultAction != "tentacle" || nem.ultRange > 12 {
		t.Fatalf("Nemesis profile: %+v", nem)
	}
	hunter := creatureProfileFor("Hunter")
	if hunter.specialAction != "acid" || !hunter.specialRanged || hunter.specialRange < 6 || hunter.ultAction != "devour" || hunter.ultRange > 3 {
		t.Fatalf("Hunter profile: %+v", hunter)
	}
	fat := creatureProfileFor("FatMolded")
	if fat.specialAction != "enrage" || fat.ultAction != "selfdestruct" || fat.ultRange > 3.5 || fat.specialRoot || fat.specialStop {
		t.Fatalf("Fat Molded profile: %+v", fat)
	}
	if jack := creatureProfileFor("JackBaker"); jack.ultAction != "punch" || jack.ultRange > 2.5 || jack.specialAction != "whirlwind" {
		t.Fatalf("Jack profile: %+v", jack)
	}
	if tyr := creatureProfileFor("SuperTyrant"); tyr.specialAction != "leap" || tyr.ultAction != "dash" || !tyr.ultStop {
		t.Fatalf("Tyrant profile: %+v", tyr)
	}
	slowLo, slowHi := abilityThink(0, .5, 0)
	fastLo, fastHi := abilityThink(3, .5, 0)
	if !(fastHi < slowLo && fastLo < slowHi) {
		t.Fatalf("nightmare does not spend its energy sooner: easy %v-%v nightmare %v-%v", slowLo, slowHi, fastLo, fastHi)
	}
	pause := [2]float64{0.8, 1.5}

	// Nemesis R1 rocket at 20 m with look-at aim; it is a ranged action, so facing alignment is not required.
	st := &botState{bowEnergy: 100, bowEnergySet: true, bowEnergyAt: 10}
	ch := chooseCreatureAttack(st, 3, 10, 20, 0, true, false, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x10 || ch.kind != "special" || ch.action != "rocket" || !ch.lookAt || !ch.root || ch.hold <= 0 || ch.rangeM < 20 {
		t.Fatalf("Nemesis rocket at range: %+v", ch)
	}
	if st.bowNextSkill <= 10 || st.bowEnergy != 50 {
		t.Fatalf("rocket not paid for: next %.1f energy %.0f", st.bowNextSkill, st.bowEnergy)
	}
	// L1 tentacles at medium range when the rocket is cooling down.
	ch = chooseCreatureAttack(st, 3, 11, 8, 0, true, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x20 || ch.kind != "ultimate" || ch.action != "tentacle" || !ch.lookAt || ch.rangeM > 12 {
		t.Fatalf("Nemesis tentacles: %+v", ch)
	}
	// Rocket does not fire at impossible range or without line of sight, and melee/normal attacks stay in reach.
	empty := &botState{}
	if ch := chooseCreatureAttack(empty, 3, 10, 45, 0, true, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0); ch.bits != 0 {
		t.Fatalf("Nemesis attacked out of range: %+v", ch)
	}
	if ch := chooseCreatureAttack(&botState{}, 3, 10, 8, 0, false, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0); ch.bits&0x30 != 0 {
		t.Fatalf("ranged skill used without LOS: %+v", ch)
	}
	cool := &botState{bowNextSkill: 100, bowNextUlt: 100}
	if ch := chooseCreatureAttack(cool, 3, 10, 5, 0, true, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0); ch.kind != "" {
		t.Fatalf("melee normal attack at 5 m: %+v", ch)
	}
	// Hunter: Acid Spray R1 at medium range; Devour L1 only in melee reach.
	st = &botState{}
	ch = chooseCreatureAttack(st, 3, 10, 7, 0, true, false, hunter, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x10 || ch.action != "acid" || !ch.lookAt {
		t.Fatalf("Hunter acid at range: %+v", ch)
	}
	st.bowNextSkill, st.bowAtkNext = 100, 0
	if ch := chooseCreatureAttack(st, 3, 11, 4, 0, true, true, hunter, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0); ch.bits == 0x20 {
		t.Fatalf("Hunter devoured at 4 m: %+v", ch)
	}
	ch = chooseCreatureAttack(st, 3, 11, 1.8, 0, true, true, hunter, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x20 || ch.action != "devour" || ch.lookAt {
		t.Fatalf("Hunter devour in melee: %+v", ch)
	}
	// Fat Molded: L1 Self Destruct is never fired from 4.5 m (it is a point-blank suicide blast), and only while
	// enraged on Hard/Nightmare. R1 Enrage is a buff that can start while approaching and does not root/stop.
	st = &botState{}
	ch = chooseCreatureAttack(st, 3, 10, 4.5, 0, true, true, fat, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.action == "selfdestruct" {
		t.Fatalf("Fat Molded self-destructed from 4.5 m: %+v", ch)
	}
	if ch.bits != 0x10 || ch.action != "enrage" || ch.root || ch.stop {
		t.Fatalf("Fat Molded enrage activation: %+v", ch)
	}
	// After Enrage has been active for a moment, at close range it can detonate; not on Easy.
	st.bowAtkNext = 0
	st.bowNextSkill = 0
	st.bowEnrageUntil = 20
	st.bowEnrageAt = 10
	st.bowNextUlt = 0
	ch = chooseCreatureAttack(st, 3, 12.5, 2.0, 0, true, true, fat, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x20 || ch.action != "selfdestruct" || !ch.root || st.bowSelfDestructAt != 12.5 {
		t.Fatalf("Fat Molded enraged self-destruct at close range: %+v", ch)
	}
	easy := &botState{bowEnrageUntil: 20, bowEnrageAt: 1, bowAtkNext: 0, bowNextSkill: 100, bowNextUlt: 0}
	if ch := chooseCreatureAttack(easy, 0, 5, 2.0, 0, true, true, fat, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0); ch.action == "selfdestruct" {
		t.Fatalf("Fat Molded self-destructed on Easy: %+v", ch)
	}
	// While Enraged at gap distance, second R1 is the leap attack; far away it does nothing.
	st = &botState{bowEnrageUntil: 20, bowEnrageAt: 10, bowNextSkill: 0, bowNextUlt: 100}
	ch = chooseCreatureAttack(st, 3, 11, 4.0, 0, true, true, fat, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x10 || ch.action != "leap" || !ch.root {
		t.Fatalf("Fat Molded enrage leap: %+v", ch)
	}
	st = &botState{bowEnrageUntil: 20, bowEnrageAt: 10, bowNextSkill: 0, bowNextUlt: 100}
	if ch := chooseCreatureAttack(st, 3, 11, 8.0, 0, true, true, fat, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0); ch.bits != 0 {
		t.Fatalf("Fat Molded attacked at 8 m: %+v", ch)
	}
	// Heavy attack at close range on hard/nightmare; Easy never uses heavy and normal obeys the pause.
	// The heavy blow closes a string on hard/nightmare.
	st = &botState{bowNextSkill: 100, bowNextUlt: 100, bowCombo: 1}
	ch = chooseCreatureAttack(st, 3, 10, 1.5, 0, true, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x8 || ch.kind != "heavy" {
		t.Fatalf("heavy attack: %+v", ch)
	}
	st = &botState{bowNextSkill: 100, bowNextUlt: 100, bowCombo: 1}
	ch = chooseCreatureAttack(st, 0, 10, 1.5, 0, true, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 4 || ch.kind != "normal" {
		t.Fatalf("easy normal attack: %+v", ch)
	}
	if st.bowAtkNext < 10+0.22+0.8*1.2 || st.bowAtkNext > 10+0.22+1.5*1.2 {
		t.Fatalf("rest after the string = %.2f", st.bowAtkNext-10)
	}
	if ch2 := chooseCreatureAttack(st, 0, 10.1, 1.5, 0, true, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0); ch2.bits != 0 {
		t.Fatalf("normal attack ignored pause: %+v", ch2)
	}
	if math.Abs(pause[0]-0.8) > 1e-9 {
		t.Fatal("pause mutated")
	}
}

func TestSkillAllowedLOSAndAggressiveMeleePreference(t *testing.T) {
	defs := survivorSkillPair("Leon")
	if skillAllowed(defs[1], 2.0, true, false, "fight", false, false) {
		t.Fatal("melee skill allowed without line of sight/aim")
	}
	if !skillAllowed(survivorSkillPair("Claire")[0], 15, true, false, "retreat", false, false) {
		t.Fatal("self-buff/first aid should work off-line-of-sight")
	}
	mood := brain.NeutralPersonality()
	mood.Aggression, mood.SkillLove = .95, .9
	sel, _, _, _, ok := pickSurvivorSkill("Leon", 10, 2.0, true, true, "fight", false, false,
		[2]float64{}, 0, 0, 3, mood, 0, 1)
	if !ok || sel.def.name != "Kick" {
		t.Fatalf("aggressive bot did not pick its ready melee skill at 2 m: %+v ok=%v", sel, ok)
	}
}

// swings runs a bioweapon glued to its victim for secs seconds and returns when it attacked and what with.
func swings(aiLevel int, variant string, secs float64) (normal []float64, skills int, st *botState) {
	st = &botState{}
	p := creatureProfileFor(variant)
	pause := [2]float64{0.8, 1.5}
	busy := 0.0
	for k := 0; k < int(secs*80); k++ {
		now := float64(k) / 80
		if now < busy {
			continue
		}
		ch := chooseCreatureAttack(st, aiLevel, now, 1.5, 0, true, true, p, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
		if ch.bits == 0 {
			continue
		}
		busy = now + ch.hold
		switch ch.kind {
		case "normal", "heavy":
			normal = append(normal, now)
		default:
			skills++
		}
	}
	return
}

// Glued to a victim, a bioweapon strings its attacks: Nightmare without a gap to react in, the lower tiers with a
// rest after each string, longer on each tier down. Nobody stands there waiting.
func TestCreatureCombos(t *testing.T) {
	longest := func(at []float64) float64 {
		m := 0.0
		for i := 1; i < len(at); i++ {
			m = math.Max(m, at[i]-at[i-1])
		}
		return m
	}
	var prev int
	for ai := 0; ai <= 3; ai++ {
		// skills are left out of the gap measure by using the generic creature with both skills out of energy
		at, _, _ := swings(ai, "Hunter", 90)
		if len(at) <= prev {
			t.Fatalf("ai %d lands %d attacks in 90 s, not more than the tier below (%d)", ai, len(at), prev)
		}
		prev = len(at)
		gap := longest(at)
		if ai == 3 && gap > 1.6 { // a skill held through the end of a swing (comboHold) sits in there; it is not a rest
			t.Fatalf("nightmare leaves a %.2f s gap in its string", gap)
		}
		if ai < 3 && (gap < 0.25 || gap > 3.2-0.3*float64(ai)) {
			t.Fatalf("ai %d: rest between strings %.2f s", ai, gap)
		}
		if ai == 0 && len(at) < 20 {
			t.Fatalf("easy lands only %d attacks in 30 s: it stands there", len(at))
		}
	}
}

// A bioweapon's skills are paid from the energy bar the game gives a person: over a minute it cannot use more
// than the starting bar plus the refill buys, however hard the difficulty.
func TestCreatureSkillsObeyEnergy(t *testing.T) {
	for _, v := range []string{"Nemesis", "Hunter", "JackBaker", "SuperTyrant", "Lycan"} {
		p := creatureProfileFor(v)
		if p.regen <= 0 || p.specialCost <= 0 || p.ultCost <= 0 {
			t.Fatalf("%s has no energy numbers: %+v", v, p)
		}
		_, skills, st := swings(3, v, 60)
		cheapest := math.Min(p.specialCost, p.ultCost)
		most := int((bowEnergyMax + p.regen*60) / cheapest)
		if skills > most {
			t.Fatalf("%s used %d skills in 60 s; the energy bar pays for %d", v, skills, most)
		}
		if skills < most/3 {
			t.Fatalf("%s used only %d skills in 60 s of %d possible on nightmare", v, skills, most)
		}
		if st.bowEnergy < 0 || st.bowEnergy > bowEnergyMax {
			t.Fatalf("%s energy out of range: %.1f", v, st.bowEnergy)
		}
	}
	// With the bar empty the ready range is gone too, so the creature keeps chasing instead of stopping far off.
	st := &botState{bowEnergy: 5, bowEnergySet: true, bowEnergyAt: 10}
	if rr := creatureReadyRange(st, 10, creatureProfileFor("Nemesis"), 0x10, 0x20, 1.9); rr != 0 {
		t.Fatalf("Nemesis stops at %.1f m for a skill it cannot pay for", rr)
	}
}

func TestSkillActiveBit(t *testing.T) {
	// Stealth is pressed with 0x5 (active + trigger) on slot 1 and the blade with 0x50 on slot 2.
	if skillActiveBit(1)|skillTriggerBit(1) != 0x5 || skillActiveBit(2)|skillTriggerBit(2) != 0x50 {
		t.Fatal("skill bits do not add up to the pressed values")
	}
}
