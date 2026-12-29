package brain

import (
	"testing"

	"renascido/internal/nav"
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

func TestAimErrsLikeAHand(t *testing.T) {
	b := New(Defaults(), nil)
	b.pos = &nav.Vec{}
	calm := func() float64 { b.settle = 1; b.hostVel = nav.Vec{}; return b.aimStrain(0, 10, 10) }
	if got := calm(); got != 1 {
		t.Fatalf("a still target at close range, after the first burst: strain %v, want 1", got)
	}
	b.settle, b.hostVel = 0, nav.Vec{}
	first := b.aimStrain(0, 10, 10)
	b.settle = 3
	steady := b.aimStrain(0, 10, 10)
	if !(first > 1 && steady < 1) {
		t.Errorf("first burst %v should be harder and the fourth %v easier than 1", first, steady)
	}
	b.settle = 1
	if near, far := b.aimStrain(0, 10, 10), b.aimStrain(0, 28, 28); !(far > near*1.5 && far <= 2.2) {
		t.Errorf("far %v should be clearly harder than near %v, and bounded", far, near)
	}
	b.hostVel = nav.Vec{4, 0, 0} // running across
	across := b.aimStrain(0, 10, 10)
	b.hostVel = nav.Vec{0, 0, 4} // running straight away
	along := b.aimStrain(0, 10, 10)
	if !(across > along && along == 1) {
		t.Errorf("across %v should be harder than along %v (want 1)", across, along)
	}
	b.settle, b.hostVel = 0, nav.Vec{9, 0, 0}
	if worst := b.aimStrain(0, 60, 60); worst > 2.2*1.6*1.35+1e-9 {
		t.Errorf("strain is not bounded: %v", worst)
	}
}

func TestSurpriseSlowsTheReaction(t *testing.T) {
	b := New(Defaults(), nil)
	b.pos = &nav.Vec{}
	b.moveYaw = 0 // heading +z
	front, side, behind := b.surprise(10, 0, 10, 10), b.surprise(10, 10, 0, 10), b.surprise(10, 0, -10, 10)
	if !(front < 1 && side > 1 && behind > side && behind <= 1.6+1e-9) {
		t.Errorf("front %v, side %v, behind %v: want front < 1 < side < behind <= 1.6", front, side, behind)
	}
	if far := b.surprise(10, 0, 60, 60); !(far > front && far <= front*1.25+1e-9) {
		t.Errorf("far in front %v should be slower than near in front %v, and bounded", far, front)
	}
	b.target = 2
	b.social.lastAttacker, b.social.lastAttackerAt = 2, 9
	if hit := b.surprise(10, 0, -10, 10); hit != 0.7 {
		t.Errorf("somebody who has just hit the bot is expected: %v, want 0.7", hit)
	}
	if old := b.surprise(20, 0, -10, 10); old != behind {
		t.Errorf("a hit from long ago does not count: %v, want %v", old, behind)
	}
}
