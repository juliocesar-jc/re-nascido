package brain

import (
	"math"
	"testing"

	"renascido/internal/nav"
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

// Every body is a valid target, including other creatures and transformed players. A transformed player right next
// to the bot is never skipped or made to lose to a distant survivor.
func TestCreatureTargetsAllBodies(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	b.Melee = true
	c1, c2 := creatureAt(1, 2, 0), creatureAt(2, 3, 0)
	if x, ok := b.Choose(0, nav.Vec{}, []Body{c1, c2}); !ok || x.Slot != 1 {
		t.Fatalf("creature ignored another creature in front of it: %+v %v", x, ok)
	}
	Reset()
	b = New(Defaults(), nil)
	b.Melee = true
	host := at(0, 10, 0, false) // survivor by default
	if x, ok := b.Choose(0, nav.Vec{}, []Body{c1, c2, host}); !ok || x.Slot != 1 {
		t.Fatalf("creature ignored the closest body for a distant survivor: %+v %v", x, ok)
	}
	// The player it was fighting transforms into a creature right beside it while a survivor is far away.
	victim := at(0, 1, 0, false)
	Reset()
	b = New(Defaults(), nil)
	b.Melee = true
	if x, ok := b.Choose(0, nav.Vec{}, []Body{victim}); !ok || x.Slot != 0 {
		t.Fatalf("initial target: %+v %v", x, ok)
	}
	victim.Kind, victim.Name = Creature, "transformed"
	far := at(3, 20, 0, false)
	if x, ok := b.Choose(1.1, nav.Vec{}, []Body{victim, far}); !ok || x.Slot != 0 {
		t.Fatalf("creature dropped the transformed player beside it for a distant survivor: %+v %v", x, ok)
	}
	if b.graceUntil != 0 {
		t.Fatalf("transformation got a respawn grace: %.2f", b.graceUntil)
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

// A respawned SURVIVOR is left alone briefly; a creature transformation is not a respawn and has no grace.
func TestGraceIsOnlyForSurvivorRespawn(t *testing.T) {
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
	// creature form gets no safe period
	Reset()
	b = New(Defaults(), nil)
	b.Melee = true
	c := creatureAt(0, 5, 0)
	c.Name = "c1"
	b.Choose(0, nav.Vec{}, []Body{c})
	c.Name = "c2"
	b.Choose(1, nav.Vec{}, []Body{c})
	if b.graceUntil != 0 {
		t.Fatalf("creature transformation got grace: %.2f", b.graceUntil)
	}
	if b.seen[0].safe != 0 {
		t.Fatalf("creature body got a safe respawn window: %.2f", b.seen[0].safe)
	}
}

// A body that transforms in the same slot keeps its old slot but loses stale velocity/aim state.
func TestSameSlotTransformResetsTracking(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	v := at(0, 8, 0, false)
	b.Choose(0, nav.Vec{}, []Body{v})
	b.hostVel = nav.Vec{4, 0, 0}
	b.aimPt = &nav.Vec{8, 1, 0}
	b.burstLeft = 3
	v.Name, v.Kind = "next", Creature
	if x, ok := b.Choose(1, nav.Vec{}, []Body{v}); !ok || x.Slot != 0 {
		t.Fatalf("lost the same-slot transformed target: %+v %v", x, ok)
	}
	if b.hostVel != (nav.Vec{}) || b.aimPt != nil || b.burstLeft != 0 {
		t.Fatalf("stale tracking survived a transform: vel=%v aim=%v burst=%d", b.hostVel, b.aimPt, b.burstLeft)
	}
}

// Rage tilts the choice between similar targets, but someone literally in front still wins over a distant grudge.
func TestRageFinesse(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	var rage [6]float64
	rage[3] = 1.5
	b.SetRage(rage)
	grudge := at(3, 5, 0, true)
	other := at(1, 6, 0, true)
	if x, ok := b.Choose(0, nav.Vec{}, []Body{other, grudge}); !ok || x.Slot != 3 {
		t.Fatalf("rage did not break a near tie: %+v %v", x, ok)
	}
	closeThreat := at(2, 1, 0, false)
	farGrudge := at(3, 20, 0, true)
	Reset()
	b = New(Defaults(), nil)
	b.SetRage(rage)
	if x, ok := b.Choose(0, nav.Vec{}, []Body{closeThreat, farGrudge}); !ok || x.Slot != 2 {
		t.Fatalf("rage made the bot ignore someone right in front: %+v %v", x, ok)
	}
}

// Someone coming right next to a bot interrupts the 1-2 s choice lock, even when it was fighting someone else.
func TestNearThreatInterruptsChoiceLock(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	far := at(1, 12, 0, false)
	if x, ok := b.Choose(0, nav.Vec{}, []Body{far}); !ok || x.Slot != 1 {
		t.Fatalf("initial: %+v %v", x, ok)
	}
	sudden := at(2, 2, 0, false)
	sudden.Kind = Creature
	if x, ok := b.Choose(0.2, nav.Vec{}, []Body{far, sudden}); !ok || x.Slot != 2 {
		t.Fatalf("choice lock ignored a body in the bot's face: %+v %v", x, ok)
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

// A creature stays on its victim: someone else walking closer does not pull it away, losing sight for a while does.
func TestCreatureSticksToVictim(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	b.Melee = true
	victim, other := at(0, 12, 0, false), at(1, 30, 0, false)
	x, _ := b.Choose(10, nav.Vec{}, []Body{victim, other})
	if x.Slot != 0 {
		t.Fatalf("first victim: %d", x.Slot)
	}
	other = at(1, 5, 0, false) // walks in closer than the victim
	for now := 10.5; now < 40; now += 0.5 {
		b.sawAt = now // the victim stays in sight
		if x, _ = b.Choose(now, nav.Vec{}, []Body{victim, other}); x.Slot != 0 {
			t.Fatalf("at %.1f s it left its victim for slot %d", now, x.Slot)
		}
	}
	// someone hits it from arm's length while the victim is out of reach: it turns on that one
	b.social.lastAttacker, b.social.lastAttackerAt = 1, 40
	if x, _ = b.Choose(40.2, nav.Vec{}, []Body{victim, at(1, 2, 0, false)}); x.Slot != 1 {
		t.Fatalf("it ignored the attacker in its face: %d", x.Slot)
	}
	// out of sight for longer than stickLost: free to choose again
	Reset()
	b = New(Defaults(), nil)
	b.Melee = true
	b.Choose(10, nav.Vec{}, []Body{victim})
	b.sawAt = 11
	if x, _ = b.Choose(11+stickLost+2.5, nav.Vec{}, []Body{victim, at(1, 5, 0, false)}); x.Slot != 1 {
		t.Fatalf("it kept a victim it lost %.0f s ago: %d", stickLost+2.5, x.Slot)
	}
}

// Between a person and a bot at the same distance, the person is hunted; a bot clearly closer still is.
func TestPrefersPeopleSlightly(t *testing.T) {
	for i := 0; i < 20; i++ {
		Reset()
		b := New(Defaults(), nil)
		if x, _ := b.Choose(10, nav.Vec{}, []Body{at(1, 0, 12, true), at(0, 12, 0, false)}); x.Slot != 0 {
			t.Fatalf("picked the bot over a person at the same distance")
		}
		Reset()
		b = New(Defaults(), nil)
		if x, _ := b.Choose(10, nav.Vec{}, []Body{at(1, 0, 6, true), at(0, 30, 0, false)}); x.Slot != 1 {
			t.Fatalf("ran past a bot at 6 m for a person at 30 m")
		}
	}
}

// One person, five bots: at most two are on the person, unless the person is in a bot's face.
func TestAtMostTwoBotsPerTarget(t *testing.T) {
	Reset()
	person := at(0, 0, 0, false)
	var bots []*Brain
	pos := []nav.Vec{{6, 0, 0}, {8, 0, 0}, {10, 0, 0}, {12, 0, 0}, {14, 0, 0}}
	for range pos {
		bots = append(bots, New(Defaults(), nil))
	}
	on := 0
	for round := 0; round < 3; round++ {
		on = 0
		now := 10 + float64(round)*3
		for i, b := range bots {
			team[b] = teamEntry{pos[i][0], pos[i][1], pos[i][2], now}
			bodies := []Body{person}
			for j := range bots {
				if j != i {
					bodies = append(bodies, at(1+j, pos[j][0], pos[j][2], true))
				}
			}
			if x, ok := b.Choose(now, pos[i], bodies); ok && x.Slot == 0 {
				on++
			}
		}
	}
	if on > maxOnTarget {
		t.Fatalf("%d bots on the one person", on)
	}
	if on == 0 {
		t.Fatal("nobody goes after the person")
	}
	// two bots are already on the person, but the person is in a third one's face: that one may defend itself
	Reset()
	b1, b2, b3 := New(Defaults(), nil), New(Defaults(), nil), New(Defaults(), nil)
	team[b1], team[b2], team[b3] = teamEntry{1, 0, 0, 10}, teamEntry{-2, 0, 0, 10}, teamEntry{0, 0, 3, 10}
	b1.Choose(10, nav.Vec{1, 0, 0}, []Body{person})
	b2.Choose(10, nav.Vec{-2, 0, 0}, []Body{person})
	if x, _ := b3.Choose(10, nav.Vec{0, 0, 3}, []Body{person, at(5, 0, 23, true)}); x.Slot != 0 {
		t.Fatalf("a bot ignores the person in its face: %d", x.Slot)
	}
	// the same bot further away leaves the person to the two that are on them
	Reset()
	b1, b2, b3 = New(Defaults(), nil), New(Defaults(), nil), New(Defaults(), nil)
	team[b1], team[b2], team[b3] = teamEntry{1, 0, 0, 10}, teamEntry{-2, 0, 0, 10}, teamEntry{0, 0, 12, 10}
	b1.Choose(10, nav.Vec{1, 0, 0}, []Body{person})
	b2.Choose(10, nav.Vec{-2, 0, 0}, []Body{person})
	if x, _ := b3.Choose(10, nav.Vec{0, 0, 12}, []Body{person, at(5, 0, 32, true)}); x.Slot != 5 {
		t.Fatalf("a third bot piles on the person: %d", x.Slot)
	}
}

func TestNeverWalksPastSomeoneInSight(t *testing.T) {
	Reset()
	person := at(0, 0, 0, false)
	b1, b2, b3 := New(Defaults(), nil), New(Defaults(), nil), New(Defaults(), nil)
	team[b1], team[b2], team[b3] = teamEntry{1, 0, 0, 10}, teamEntry{-2, 0, 0, 10}, teamEntry{0, 0, 7, 10}
	b1.Choose(10, nav.Vec{1, 0, 0}, []Body{person})
	b2.Choose(10, nav.Vec{-2, 0, 0}, []Body{person})
	// two bots are on the person already, but the person stands 7 m in front of the third, in plain sight
	if x, _ := b3.Choose(10, nav.Vec{0, 0, 7}, []Body{person, at(5, 0, 30, true)}); x.Slot != 0 {
		t.Fatalf("the bot walks past the person in front of it, after slot %d", x.Slot)
	}
}

// With a gun on them from the side, the better players turn on whoever holds it; the beginners finish their thought.
func TestTurnsOnWhoeverAimsAtIt(t *testing.T) {
	for _, level := range []int{0, 3} {
		Reset()
		cfg := Defaults()
		cfg.AILevel = level
		b := New(cfg, nil)
		me := nav.Vec{0, 0, 0}
		victim, shooter := at(1, 10, 0, true), at(2, 0, 10, true)
		if x, ok := b.Choose(0, me, []Body{victim}); !ok || x.Slot != 1 {
			t.Fatalf("level %d: first choice = %+v", level, x)
		}
		var x Body
		for _, now := range []float64{0.1, 0.3, 0.5} {
			b.social.lastAttacker, b.social.lastAttackerAt = 2, now
			x, _ = b.Choose(now, me, []Body{victim, shooter})
		}
		want := 1
		if level == 3 {
			want = 2
		}
		if x.Slot != want {
			t.Fatalf("level %d: half a second after being aimed at from the side it is on slot %d, want %d", level, x.Slot, want)
		}
	}
}
