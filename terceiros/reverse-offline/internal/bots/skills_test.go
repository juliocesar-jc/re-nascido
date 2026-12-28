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
	nem := creatureProfileFor("Nemesis")
	if nem.ultRange < 20 || !nem.rangedUlt || !nem.rangedSpecial {
		t.Fatalf("Nemesis profile: %+v", nem)
	}
	hunter := creatureProfileFor("Hunter")
	if hunter.ultRange < 8 || !hunter.rangedUlt {
		t.Fatalf("Hunter profile: %+v", hunter)
	}
	slowLo, slowHi := abilityGap(0, "ult", .5, 0)
	fastLo, fastHi := abilityGap(3, "ult", .5, 0)
	if !(fastHi < slowLo && fastLo < slowHi) {
		t.Fatalf("ultimate cooldown not shorter on nightmare: easy %v-%v nightmare %v-%v", slowLo, slowHi, fastLo, fastHi)
	}
	pause := [2]float64{0.8, 1.5}
	// Ranged ultimate at 20 m (Nemesis rocket) with look-at aim.
	st := &botState{}
	ch := chooseCreatureAttack(st, 3, 10, 20, 0, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x20 || ch.kind != "ultimate" || !ch.lookAt || ch.hold <= 0 {
		t.Fatalf("Nemesis ultimate at range: %+v", ch)
	}
	if st.bowNextUlt <= 10 {
		t.Fatalf("ultimate cooldown not set: %.1f", st.bowNextUlt)
	}
	// Special skill at range when ultimate is cooling down.
	ch = chooseCreatureAttack(st, 3, 10, 8, 0, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x10 || ch.kind != "special" || !ch.lookAt {
		t.Fatalf("Nemesis special at range: %+v", ch)
	}
	// Heavy attack at close range on hard/nightmare when the skills are cooling down.
	st = &botState{bowNextSkill: 100, bowNextUlt: 100}
	ch = chooseCreatureAttack(st, 3, 10, 1.5, 0, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 0x8 || ch.kind != "heavy" {
		t.Fatalf("heavy attack: %+v", ch)
	}
	// Easy tier does not use heavy attacks; normal attack respects the pause between hits.
	st = &botState{bowNextSkill: 100, bowNextUlt: 100}
	ch = chooseCreatureAttack(st, 0, 10, 1.5, 0, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0)
	if ch.bits != 4 || ch.kind != "normal" {
		t.Fatalf("easy normal attack: %+v", ch)
	}
	next := st.bowAtkNext
	if next < 10+0.8 || next > 10+1.5 {
		t.Fatalf("normal pause = %.2f", next)
	}
	if ch2 := chooseCreatureAttack(st, 0, 10.1, 1.5, 0, true, nem, 4, 0x10, 0x20, 0x8, 1.9, pause, 1.0, .5, 0, 0); ch2.bits != 0 {
		t.Fatalf("normal attack ignored pause: %+v", ch2)
	}
	if math.Abs(pause[0]-0.8) > 1e-9 {
		t.Fatal("pause mutated")
	}
}
