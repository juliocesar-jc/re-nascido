package bots

import (
	"fmt"
	"math"
	"testing"

	"reverse-offline/internal/brain"
	"reverse-offline/internal/netid"
)

// A survivor reloads in a lull when the magazine is low, never while fighting in range, never with a full magazine,
// never with infinite ammo, and creatures never reload.
func TestShouldReload(t *testing.T) {
	const threshold, shootRange = 12, 28.0
	yes := []struct {
		name                         string
		ammo                         int
		creature, shootOn, reloading bool
		hasTarget, los               bool
		dist                         float64
	}{
		{"no target", 5, false, true, false, false, false, 0},
		{"target out of sight", 12, false, true, false, true, false, 8},
		{"target out of range", 1, false, true, false, true, true, shootRange + 1},
	}
	for _, c := range yes {
		if !shouldReload(c.ammo, threshold, c.creature, c.shootOn, false, c.reloading, c.hasTarget, c.los, c.dist, shootRange) {
			t.Errorf("%s: should reload", c.name)
		}
	}
	no := []struct {
		name                         string
		ammo                         int
		creature, shootOn, reloading bool
		infinite                     bool
		threshold                    int
		hasTarget, los               bool
		dist                         float64
	}{
		{"full enough", 13, false, true, false, false, threshold, false, false, 0},
		{"target in sight and range", 5, false, true, false, false, threshold, true, true, 10},
		{"empty is the shot's job", 0, false, true, false, false, threshold, false, false, 0},
		{"already reloading", 5, false, true, true, false, threshold, false, false, 0},
		{"creature", 5, true, true, false, false, threshold, false, false, 0},
		{"shooting off", 5, false, false, false, false, threshold, false, false, 0},
		{"infinite ammo", 5, false, true, false, true, threshold, false, false, 0},
		{"threshold 50 full magazine", 50, false, true, false, false, 50, false, false, 0},
		{"threshold 0", 5, false, true, false, false, 0, false, false, 0},
	}
	for _, c := range no {
		inf := c.infinite
		if shouldReload(c.ammo, c.threshold, c.creature, c.shootOn, inf, c.reloading, c.hasTarget, c.los, c.dist, shootRange) {
			t.Errorf("%s: should not reload", c.name)
		}
	}
}

// Trigger discipline: a burst that ends with low ammo reloads before the next burst unless the victim is in
// close range (then only a nearly dry magazine forces the reload). It never runs during firing/rolling/skills.
func TestTacticalReload(t *testing.T) {
	base := func() (ammo, threshold int, creature, shootOn, inf, reloading, rolling, firing, skillOn, hasTarget, los bool, dist, near float64) {
		return 12, 12, false, true, false, false, false, false, false, true, true, 10, 7
	}
	if !shouldTacticalReload(base()) {
		t.Fatal("low ammo between bursts at 10 m should reload")
	}
	a, th, cr, so, inf, rel, rol, fir, sk, ht, los, dist, near := base()
	los = false
	if !shouldTacticalReload(a, th, cr, so, inf, rel, rol, fir, sk, ht, los, dist, near) {
		t.Fatal("out of sight should reload")
	}
	a, th, cr, so, inf, rel, rol, fir, sk, ht, los, dist, near = base()
	dist = 4
	if shouldTacticalReload(a, th, cr, so, inf, rel, rol, fir, sk, ht, los, dist, near) {
		t.Fatal("reloading at 12 rounds while an enemy is 4 m away is not tactical")
	}
	a = 3
	if !shouldTacticalReload(a, th, cr, so, inf, rel, rol, fir, sk, ht, los, dist, near) {
		t.Fatal("nearly dry magazine should reload even in close range")
	}
	for _, c := range []struct {
		name string
		mod  func(*int, *int, *bool, *bool, *bool, *bool, *bool, *bool, *bool, *bool, *bool, *float64, *float64)
	}{
		{"creature", func(a, th *int, cr, so, inf, rel, rol, fir, sk, ht, los *bool, dist, near *float64) { *cr = true }},
		{"shooting off", func(a, th *int, cr, so, inf, rel, rol, fir, sk, ht, los *bool, dist, near *float64) { *so = false }},
		{"infinite", func(a, th *int, cr, so, inf, rel, rol, fir, sk, ht, los *bool, dist, near *float64) { *inf = true }},
		{"already reloading", func(a, th *int, cr, so, inf, rel, rol, fir, sk, ht, los *bool, dist, near *float64) { *rel = true }},
		{"rolling", func(a, th *int, cr, so, inf, rel, rol, fir, sk, ht, los *bool, dist, near *float64) { *rol = true }},
		{"firing", func(a, th *int, cr, so, inf, rel, rol, fir, sk, ht, los *bool, dist, near *float64) { *fir = true }},
		{"skill", func(a, th *int, cr, so, inf, rel, rol, fir, sk, ht, los *bool, dist, near *float64) { *sk = true }},
		{"empty handled by shot", func(a, th *int, cr, so, inf, rel, rol, fir, sk, ht, los *bool, dist, near *float64) { *a = 0 }},
		{"full", func(a, th *int, cr, so, inf, rel, rol, fir, sk, ht, los *bool, dist, near *float64) { *a = 50 }},
		{"above threshold", func(a, th *int, cr, so, inf, rel, rol, fir, sk, ht, los *bool, dist, near *float64) { *a = 13 }},
		{"threshold off", func(a, th *int, cr, so, inf, rel, rol, fir, sk, ht, los *bool, dist, near *float64) { *th = 0 }},
	} {
		a, th, cr, so, inf, rel, rol, fir, sk, ht, los, dist, near := base()
		c.mod(&a, &th, &cr, &so, &inf, &rel, &rol, &fir, &sk, &ht, &los, &dist, &near)
		if shouldTacticalReload(a, th, cr, so, inf, rel, rol, fir, sk, ht, los, dist, near) {
			t.Errorf("%s: should not reload", c.name)
		}
	}
}

// Body form and variant come from the prefab claim (never from spawn-number parity or life digits).
func TestNoteBodyUsesPrefabForm(t *testing.T) {
	st := &botState{slot: 2}
	body := func(slot, group, n int) netid.Char {
		return netid.Char{Slot: slot, Life: group, N: n, Name: fmt.Sprintf("obj_RemoteSlot_%02d%02d_%d", slot, group, n)}
	}
	// First own claim at spawn counter 15 is a survivor: the old rule wrongly called any non-life-1 first body a creature.
	first := body(2, 2, 15)
	if !noteBody(st, []byte{1, 2, 3, 4}, first, true, brain.Survivor, "Leon") || st.kind != "survivor" || st.variant != "Leon" || st.char.Name != first.Name {
		t.Fatalf("first survivor: %+v", st)
	}
	if noteBody(st, []byte{1, 2, 3, 4}, first, true, brain.Survivor, "Leon") {
		t.Fatal("duplicate body changed state")
	}
	// Transformation to FatMolded.
	creature := body(2, 2, 16)
	if !noteBody(st, []byte{1, 2, 3, 5}, creature, true, brain.Creature, "FatMolded") || st.kind != "creature" || st.variant != "FatMolded" {
		t.Fatalf("creature: %+v", st)
	}
	// Respawn survivor, even with a lower spawn counter (new match).
	respawn := body(2, 1, 1)
	if !noteBody(st, []byte{9, 9, 9, 9}, respawn, true, brain.Survivor, "Jill") || st.kind != "survivor" || st.variant != "Jill" || st.char.Name != respawn.Name {
		t.Fatalf("respawn survivor: %+v", st)
	}
	if string(st.charID) != string([]byte{9, 9, 9, 9}) {
		t.Fatalf("char id not updated: %x", st.charID)
	}
	// Host body and authoritative host form.
	host := body(0, 2, 3)
	if !noteBody(st, []byte{7, 7, 7, 8}, host, true, brain.Creature, "Nemesis") || st.hostChar == nil || st.hostChar.Name != host.Name ||
		st.hostKind != brain.Creature || st.hostVariant != "Nemesis" {
		t.Fatalf("host body: %+v", st)
	}
	// Without a prefab yet the bot does not guess a creature from the number; observeForms fills it later.
	st2 := &botState{slot: 4}
	unknown := body(4, 2, 20)
	if !noteBody(st2, []byte{4, 4, 4, 4}, unknown, false, brain.Survivor, "") || st2.kind != "survivor" {
		t.Fatalf("unknown form fallback: %+v", st2)
	}
}

// A short creature_attack_range must not leave the creature stopping outside its own attack reach.
func TestClampCreatureFollow(t *testing.T) {
	for _, c := range []struct{ follow, attack, want float64 }{
		{1.3, 1.9, 1.3},
		{1.3, 0.5, 0.4},
		{0.2, 1.9, 0.6},
		{4.0, 1.9, 1.52},
	} {
		if got := clampCreatureFollow(c.follow, c.attack); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("follow %.2f attack %.2f: got %.2f, want %.2f", c.follow, c.attack, got, c.want)
		}
		if got := clampCreatureFollow(c.follow, c.attack); c.attack > 0 && got > c.attack {
			t.Errorf("follow %.2f is beyond attack range %.2f", got, c.attack)
		}
	}
}
