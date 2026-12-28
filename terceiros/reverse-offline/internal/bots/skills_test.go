package bots

import (
	"math"
	"testing"

	"reverse-offline/internal/brain"
)

func TestSurvivorSkillMasksAndTable(t *testing.T) {
	leon := survivorSkillPair("Leon")
	if leon[0].name != "WingShooter" || leon[0].motion != "upper" || !leon[0].toggle || leon[1].name != "Kick" || leon[1].motion != "full" {
		t.Fatalf("Leon skills: %+v", leon)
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

func TestSkillGapScalesByDifficultyAndRage(t *testing.T) {
	gap := func(ai int, rage float64) (float64, float64) { return skillGap(ai, .5, rage, 1) }
	easyLo, easyHi := gap(0, 0)
	hardLo, hardHi := gap(2, 0)
	nightLo, nightHi := gap(3, 0)
	if !(nightHi < hardHi && hardHi < easyHi && nightLo < hardLo && hardLo < easyLo) {
		t.Fatalf("gaps not monotonic: easy %.1f-%.1f hard %.1f-%.1f nightmare %.1f-%.1f", easyLo, easyHi, hardLo, hardHi, nightLo, nightHi)
	}
	rLo, rHi := gap(3, 1.2)
	if !(rHi < nightHi && rLo < nightLo) {
		t.Fatalf("rage did not shorten skill gap: %.1f-%.1f vs %.1f-%.1f", rLo, rHi, nightLo, nightHi)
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
	slowLo, slowHi := abilityGap(0, "ult", .5, 0)
	fastLo, fastHi := abilityGap(3, "ult", .5, 0)
	if !(fastHi < slowLo && fastLo < slowHi) {
		t.Fatalf("ultimate cooldown not shorter on nightmare: easy %v-%v nightmare %v-%v", slowLo, slowHi, fastLo, fastHi)
	}
	pause := [2]float64{0.8, 1.5}

	// Nemesis R1 rocket at 20 m with look-at aim; it is a ranged action, so facing alignment is not required.
	st := &botState{}
	ch := chooseCreatureAttack(st, 3, 10, 20, 0, true, false, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x10 || ch.kind != "special" || ch.action != "rocket" || !ch.lookAt || !ch.root || ch.hold <= 0 || ch.rangeM < 20 {
		t.Fatalf("Nemesis rocket at range: %+v", ch)
	}
	if st.bowNextSkill <= 10 {
		t.Fatalf("rocket cooldown not set: %.1f", st.bowNextSkill)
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
	st = &botState{bowNextSkill: 100, bowNextUlt: 100}
	ch = chooseCreatureAttack(st, 3, 10, 1.5, 0, true, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x8 || ch.kind != "heavy" {
		t.Fatalf("heavy attack: %+v", ch)
	}
	st = &botState{bowNextSkill: 100, bowNextUlt: 100}
	ch = chooseCreatureAttack(st, 0, 10, 1.5, 0, true, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 4 || ch.kind != "normal" {
		t.Fatalf("easy normal attack: %+v", ch)
	}
	if st.bowAtkNext < 10+0.8 || st.bowAtkNext > 10+1.5 {
		t.Fatalf("normal pause = %.2f", st.bowAtkNext-10)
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
