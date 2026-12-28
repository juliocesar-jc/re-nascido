package bots

import (
	"testing"

	"reverse-offline/internal/brain"
)

func kindsOf(bodies []brain.Body) map[int]brain.Kind {
	m := map[int]brain.Kind{}
	for _, b := range bodies {
		m[b.Slot] = b.Kind
	}
	return m
}

// Survivors and creatures are told apart per body: humans start as survivors and alternate on every new body;
// bots carry their own state, which is never overridden by the name heuristics.
func TestOthersKinds(t *testing.T) {
	const host, game = uint32(7), uint32(9)
	h := NewHandler(t.TempDir(), nil, nil)
	h.slots[[2]uint32{host, 11}] = 1
	h.slots[[2]uint32{host, 12}] = 2
	h.states[[2]uint32{host, 11}] = &botState{slot: 1, kind: "survivor"}
	h.states[[2]uint32{host, 12}] = &botState{slot: 2, kind: "creature"}
	p := &Positions{Slots: map[int]SlotPos{
		0: {Name: "obj_RemoteSlot_0002_1"},
		1: {Name: "obj_RemoteSlot_0102_1"},
		2: {Name: "obj_RemoteSlot_0202_1"},
		3: {Name: "obj_RemoteSlot_0302_1"},
	}}
	got := kindsOf(h.others(p, host, game, 1))
	if len(got) != 3 || got[0] != brain.Survivor || got[2] != brain.Creature || got[3] != brain.Survivor {
		t.Fatalf("first look: %v", got)
	}
	p.Slots[3] = SlotPos{Name: "obj_RemoteSlot_0302_2"} // friend died -> creature
	if got = kindsOf(h.others(p, host, game, 1)); got[3] != brain.Creature {
		t.Fatalf("friend as creature: %v", got)
	}
	p.Slots[3] = SlotPos{Name: "obj_RemoteSlot_0302_3"} // friend respawned -> survivor
	if got = kindsOf(h.others(p, host, game, 1)); got[3] != brain.Survivor {
		t.Fatalf("friend as survivor: %v", got)
	}
	p.Slots[3] = SlotPos{Name: "obj_RemoteSlot_0302_1"} // new match, counter went back
	if got = kindsOf(h.others(p, host, game, 1)); got[3] != brain.Survivor {
		t.Fatalf("new match: %v", got)
	}
	p.Slots[0] = SlotPos{Name: "obj_RemoteSlot_0002_2"} // host died
	if got = kindsOf(h.others(p, host, game, 1)); got[0] != brain.Creature {
		t.Fatalf("host as creature: %v", got)
	}
	p.Slots[0] = SlotPos{Name: "obj_RemoteSlot_0001_9"} // new round: survivor again even though the counter grew
	if got = kindsOf(h.others(p, host, game, 1)); got[0] != brain.Survivor {
		t.Fatalf("host new round: %v", got)
	}
	p.Slots[0] = SlotPos{Name: "obj_RemoteSlot_0002_10"} // and then dies again
	if got = kindsOf(h.others(p, host, game, 1)); got[0] != brain.Creature {
		t.Fatalf("host after dying in new round: %v", got)
	}
	p.Slots[2] = SlotPos{Name: "obj_RemoteSlot_0202_5"} // bot state wins over the name counter
	if got = kindsOf(h.others(p, host, game, 1)); got[2] != brain.Creature {
		t.Fatalf("bot kind: %v", got)
	}
	h.states[[2]uint32{host, 12}].kind = "survivor"
	p.Slots[2] = SlotPos{Name: "obj_RemoteSlot_0202_6"}
	if got = kindsOf(h.others(p, host, game, 1)); got[2] != brain.Survivor {
		t.Fatalf("bot kind after respawn: %v", got)
	}
	if n := spawnNumber("obj_RemoteSlot_0302_42"); n != 42 {
		t.Fatalf("spawn number: %d", n)
	}
}

// A person who takes the seat of a bot that left must not be marked as a bot or keep the bot's creature kind.
func TestBotGoneClearsSlot(t *testing.T) {
	const host, game, botNonce = uint32(7), uint32(9), uint32(12)
	h := NewHandler(t.TempDir(), nil, nil)
	h.slots[[2]uint32{host, botNonce}] = 2
	h.states[[2]uint32{host, botNonce}] = &botState{slot: 2, kind: "creature"}
	h.kinds[bodyKindKey{host: host, game: game, slot: 2}] = bodyKindSeen{name: "obj_RemoteSlot_0202_3", kind: brain.Creature, n: 3}
	p := &Positions{Slots: map[int]SlotPos{2: {Name: "obj_RemoteSlot_0202_4"}}}
	before := h.others(p, host, game, 0)
	if len(before) != 1 || !before[0].Bot || before[0].Kind != brain.Creature {
		t.Fatalf("while the bot is there: %+v", before)
	}
	h.BotGone(botNonce)
	// a person enters the same slot with the next body name; the old bot's kind must not leak over
	got := h.others(p, host, game, 0)
	if len(got) != 1 || got[0].Bot || got[0].Kind != brain.Survivor {
		t.Fatalf("person in the bot's old slot: %+v", got)
	}
}
