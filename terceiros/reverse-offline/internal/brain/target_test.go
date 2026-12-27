package brain

import (
	"math"
	"testing"

	"reverse-offline/internal/nav"
)

func at(slot int, x, z float64, bot bool) Body {
	return Body{Host: Host{X: x, Z: z}, Slot: slot, Name: "a", Bot: bot}
}

// Bots go after whoever is close, person or bot, and not all of them after the host in slot 0.
func TestChoose(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	host, friend, other := at(0, 40, 0, false), at(1, 10, 0, false), at(2, 0, 5, true)
	pick := func(now float64, bodies ...Body) int {
		x, ok := b.Choose(now, nav.Vec{}, bodies)
		if !ok {
			return noTarget
		}
		return x.Slot
	}
	if got := pick(0); got != noTarget {
		t.Errorf("alone, it goes after %d", got)
	}
	if got := pick(10, host, friend); got != 1 {
		t.Errorf("not the closest person: %d", got)
	}
	if got := pick(20, host, friend, at(2, 0, 5, true)); got != 1 {
		t.Errorf("it leaves a fight for someone a little closer: %d", got)
	}
	if got := pick(20.1, host, other); got != 2 {
		t.Errorf("the target left, and it does not turn to the closest one: %d", got)
	}
	moved := at(2, 90, 5, true)
	if got := pick(40, host, moved); got != 0 {
		t.Errorf("it runs after someone far away: %d", got)
	}
}

// Everyone at the same distance: the bots spread over them.
func TestChooseSpreads(t *testing.T) {
	Reset()
	taken := map[int]int{}
	for i := 0; i < 4; i++ {
		b := New(Defaults(), nil)
		team[b] = teamEntry{t: 10}
		x, _ := b.Choose(10, nav.Vec{}, []Body{at(0, 10, 0, false), at(1, 0, 10, false), at(2, -10, 0, true), at(3, 0, -10, true)})
		taken[x.Slot]++
	}
	if len(taken) != 4 {
		t.Errorf("targets: %v", taken)
	}
}

func creatureAt(slot int, x, z float64) Body {
	b := at(slot, x, z, false)
	b.Kind = Creature
	return b
}

// A creature only hunts survivors: two creatures do not stand looking at each other.
func TestCreatureTargetsOnlySurvivors(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	b.Melee = true
	host := at(0, 10, 0, false) // survivor by default
	c1, c2 := creatureAt(1, 2, 0), creatureAt(2, 3, 0)
	if x, ok := b.Choose(0, nav.Vec{}, []Body{c1, c2}); ok {
		t.Fatalf("creature went after a creature: %d", x.Slot)
	}
	x, ok := b.Choose(1, nav.Vec{}, []Body{c1, c2, host})
	if !ok || x.Slot != 0 {
		t.Fatalf("creature did not pick the survivor: %+v %v", x, ok)
	}
	// the survivor it was hunting becomes a creature: it must switch even inside the choice cooldown
	host.Kind = Creature
	other := at(3, 20, 0, false)
	if x, ok := b.Choose(1.1, nav.Vec{}, []Body{c1, c2, host, other}); !ok || x.Slot != 3 {
		t.Fatalf("kept a creature as target: %+v %v", x, ok)
	}
}

// A creature runs at the survivor and stops at striking distance instead of freezing far away.
func TestCreatureChasesAndStopsClose(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	b.Melee, b.MeleeSpeed, b.MeleeStop = true, 4, 1.3
	b.Reset()
	res := nav.Vec{0, 0, 0}
	act := b.Step(0.1, 0.1, Host{X: 10, Z: 0}, &res)
	if act.Pos == nil || !act.Moving || act.Pos[0] <= 0.1 {
		t.Fatalf("creature did not chase: %+v", act)
	}
	b.pos, b.path = &nav.Vec{0, 0, 0}, nil
	act = b.Step(0.2, 0.1, Host{X: 0, Z: 1}, &res)
	if act.Moving { // at striking distance it stays put and faces the survivor
		t.Fatalf("creature kept walking into the survivor: %+v", act)
	}
	if act.Look != 0 {
		t.Fatalf("creature is not looking at the survivor: %v", act.Look)
	}
}

// With nobody to hunt a creature still walks around; it never freezes.
func TestRoamWithoutTarget(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	b.Melee, b.MeleeSpeed, b.MeleeStop = true, 4, 1.3
	b.Reset()
	b.nodes = []nav.Vec{{10, 0, 0}, {12, 0, 0}}
	b.adj = []map[int]bool{{1: true}, {0: true}}
	res := nav.Vec{0, 0, 0}
	act := b.Roam(0.1, 0.1, &res)
	if act.Pos == nil || !act.Moving {
		t.Fatalf("creature froze with no target: %+v", act)
	}
}

// Someone who just came back is left alone for a moment, a new target is not.
func TestGraceIsPerPlayer(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	a := at(0, 10, 0, false)
	b.Choose(0, nav.Vec{}, []Body{a})
	b.Choose(5, nav.Vec{}, []Body{at(1, 12, 0, false)})
	if b.graceUntil > 5 {
		t.Error("a new target counts as someone who came back")
	}
	a.Name = "b"
	b.Choose(6, nav.Vec{}, []Body{a})
	if b.graceUntil < 6+graceTime {
		t.Error("someone who came back is shot at once")
	}
}

// A survivor goes for a creature in its face even over the survivor it was keeping as target.
func TestSurvivorPrioritizesCreatureInFace(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	far := at(0, 12, 0, false)
	if x, ok := b.Choose(0, nav.Vec{}, []Body{far}); !ok || x.Slot != 0 {
		t.Fatalf("initial target: %+v %v", x, ok)
	}
	creature := creatureAt(1, 5, 0)
	if x, ok := b.Choose(3, nav.Vec{}, []Body{far, creature}); !ok || x.Slot != 1 {
		t.Fatalf("survivor ignored a creature in its face: %+v %v", x, ok)
	}
	farCreature := creatureAt(2, 30, 0)
	if x, ok := b.Choose(6, nav.Vec{}, []Body{at(0, 8, 0, false), farCreature}); !ok || x.Slot != 0 {
		t.Fatalf("distant creature got the close-creature bonus: %+v %v", x, ok)
	}
}

// aimedAt keeps the full cone up to 15 m and tapers to 3 degrees at 40 m.
func TestAimedAtTaper(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	b.pos = &nav.Vec{0, 0, 0}
	point := func(d, deg float64) Host {
		return Host{X: d, Z: 0, Yaw: -math.Pi/2 + deg*math.Pi/180, HasYaw: true}
	}
	if !b.aimedAt(point(10, 11)) {
		t.Fatal("close target inside the full cone is not aimed at")
	}
	if b.aimedAt(point(35, 8)) {
		t.Fatal("far glancing target counted as aimed at")
	}
	if !b.aimedAt(point(35, 4)) {
		t.Fatal("far target inside the tapered cone is not aimed at")
	}
	if b.aimedAt(point(41, 0)) {
		t.Fatal("target beyond threatRange counted as aimed at")
	}
	b.threats = []Body{{Host: point(35, 8), Slot: 1}}
	if b.aimedAt(Host{}) {
		t.Fatal("distant glancing person counted as aimed at")
	}
}
