package brain

import (
	"testing"

	"reverse-offline/internal/nav"
)

// Neutral mood/rage leaves the old aiming model unchanged; precision and rage improve it, impulse adds mistakes.
func TestAimSkillMoodAndRage(t *testing.T) {
	b := New(Defaults(), nil)
	tr, miss, sp, lead := b.aimSkill()
	c := b.c
	if tr != c.AimTrack || miss != c.MissChance || sp != c.Spread || lead != c.Lead {
		t.Fatalf("neutral aim changed: track=%v miss=%v spread=%v lead=%v", tr, miss, sp, lead)
	}
	var rage [6]float64
	rage[0] = 1.5
	b.SetRage(rage)
	b.adoptTarget(at(0, 10, 0, false), 0)
	trR, missR, spR, leadR := b.aimSkill()
	if !(trR > tr && missR < miss && spR < sp && leadR > lead) {
		t.Fatalf("rage did not focus aim: %v %v %v %v", trR, missR, spR, leadR)
	}
	p := NeutralPersonality()
	p.Precision, p.Impulse = .9, .9
	b.SetPersonality(p)
	trP, missP, spP, _ := b.aimSkill()
	if !(trP > trR && missP > missR && spP > spR) {
		t.Fatalf("impulsive rage mistakes: %v %v %v", trP, missP, spP)
	}
}

// Rage against a player survives their name/kind change; a same-slot transformation is still the same grudge
// target and the bot does not get the old body's grace.
func TestRageSurvivesVictimTransformation(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	var rage [6]float64
	rage[0] = 1.2
	b.SetRage(rage)
	v := at(0, 6, 0, false)
	b.Choose(0, nav.Vec{}, []Body{v})
	v.Name, v.Kind = "transformed", Creature
	far := at(2, 18, 0, false)
	x, ok := b.Choose(0.2, nav.Vec{}, []Body{v, far})
	if !ok || x.Slot != 0 {
		t.Fatalf("grudge target lost after transforming: %+v %v", x, ok)
	}
	if b.graceUntil != 0 {
		t.Fatalf("grace applied to transformed grudge victim: %.2f", b.graceUntil)
	}
}
