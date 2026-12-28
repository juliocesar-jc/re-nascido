package bots

import (
	"math"
	"strconv"
	"testing"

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

// A new match's first body (life 1, lower spawn counter) must replace the previous match's last body, for the bot
// and for the host; a round restart keeps alternating the bot's survivor/creature kind.
func TestNoteBodyNewMatch(t *testing.T) {
	st := &botState{slot: 2}
	body := func(slot, life, n int) netid.Char {
		return netid.Char{Slot: slot, Life: life, N: n, Name: "obj_RemoteSlot_02" + strconv.Itoa(life) + "_" + strconv.Itoa(n)}
	}
	if !noteBody(st, []byte{1, 2, 3, 4}, body(2, 1, 0)) || st.kind != "survivor" || st.char.Name != body(2, 1, 0).Name {
		t.Fatalf("first survivor: %+v", st)
	}
	if !noteBody(st, []byte{1, 2, 3, 5}, body(2, 2, 1)) || st.kind != "creature" {
		t.Fatalf("creature life: %+v", st)
	}
	if !noteBody(st, []byte{1, 2, 3, 6}, body(2, 2, 2)) || st.kind != "survivor" {
		t.Fatalf("respawned survivor: %+v", st)
	}
	// new match with a lower spawn counter, life 1
	newMatch := netid.Char{Slot: 2, Life: 1, N: 0, Name: "obj_RemoteSlot_0101_0"}
	if !noteBody(st, []byte{9, 9, 9, 9}, newMatch) || st.kind != "survivor" || st.char.Name != newMatch.Name {
		t.Fatalf("new match body: %+v", st)
	}
	if string(st.charID) != string([]byte{9, 9, 9, 9}) {
		t.Fatalf("char id not updated: %x", st.charID)
	}
	if !noteBody(st, []byte{7, 7, 7, 7}, netid.Char{Slot: 0, Life: 1, N: 0, Name: "obj_RemoteSlot_0001_0"}) || st.hostChar == nil || st.hostChar.Name != "obj_RemoteSlot_0001_0" {
		t.Fatalf("host body: %+v", st)
	}
	// a later host body must replace it
	if !noteBody(st, []byte{7, 7, 7, 8}, netid.Char{Slot: 0, Life: 1, N: 3, Name: "obj_RemoteSlot_0001_3"}) || st.hostChar.Name != "obj_RemoteSlot_0001_3" {
		t.Fatalf("host new body: %+v", st)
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
