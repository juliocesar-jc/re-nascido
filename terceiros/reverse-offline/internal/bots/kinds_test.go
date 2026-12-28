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

func formBytes(prefix, variant, body string) []byte {
	b := []byte("Character/" + prefix + "/" + variant + "/Prefab/PREF_" + variant + "_x.pfb")
	return append(append(b, 0x92, 0x00, 0xb6), append([]byte(body), 0xa0)...)
}

// The creation prefab is authoritative and is paired with its body name, including several records in one packet.
func TestFormsIn(t *testing.T) {
	raw := append(formBytes("BOW", "FatMolded", "obj_RemoteSlot_0002_13"), formBytes("Player", "Leon", "obj_RemoteSlot_0302_5")...)
	forms := formsIn(raw)
	if len(forms) != 2 {
		t.Fatalf("forms: %+v", forms)
	}
	if forms[0].slot != 0 || forms[0].name != "obj_RemoteSlot_0002_13" || forms[0].kind != brain.Creature || forms[0].variant != "FatMolded" {
		t.Fatalf("first form: %+v", forms[0])
	}
	if forms[1].slot != 3 || forms[1].name != "obj_RemoteSlot_0302_5" || forms[1].kind != brain.Survivor || forms[1].variant != "Leon" {
		t.Fatalf("second form: %+v", forms[1])
	}
	if slot, group, n, ok := parseBodyName("obj_RemoteSlot_0302_5"); !ok || slot != 3 || group != 2 || n != 5 {
		t.Fatalf("parseBodyName: %d %d %d %v", slot, group, n, ok)
	}
}

// Form comes from the prefab record, not from spawn-number parity: a first observation already BOW is a creature,
// a tracker lagging behind the creation name still reports the new form, and a human in a freed bot slot is a
// survivor unless their own prefab says otherwise.
func TestOthersUsesAuthoritativeForms(t *testing.T) {
	const host, game = uint32(7), uint32(9)
	h := NewHandler(t.TempDir(), nil, nil)
	p := &Positions{Slots: map[int]SlotPos{
		0: {Name: "obj_RemoteSlot_0001_1"},
		2: {Name: "obj_RemoteSlot_0202_1"},
		3: {Name: "obj_RemoteSlot_0302_1"},
	}}
	h.observeForms(host, game, formBytes("BOW", "SuperTyrant", "obj_RemoteSlot_0002_2"))
	h.observeForms(host, game, formBytes("Player", "Jill", "obj_RemoteSlot_0202_2"))
	h.observeForms(host, game, formBytes("BOW", "JackBaker", "obj_RemoteSlot_0302_2"))
	got := kindsOf(h.others(p, host, game, 1))
	if len(got) != 3 || got[0] != brain.Creature || got[2] != brain.Survivor || got[3] != brain.Creature {
		t.Fatalf("forms: %v", got)
	}
	bodies := h.others(p, host, game, 1)
	for _, b := range bodies {
		switch b.Slot {
		case 0:
			if b.Name != "obj_RemoteSlot_0002_2" || b.Variant != "SuperTyrant" {
				t.Errorf("tracker lag form: %+v", b)
			}
		case 2:
			if b.Name != "obj_RemoteSlot_0202_2" || b.Variant != "Jill" {
				t.Errorf("survivor form: %+v", b)
			}
		}
	}
	// A bot's own state (updated from its prefab) wins, and BotGone clears it for the next person in the slot.
	h.slots[[2]uint32{host, 12}] = 2
	st := &botState{slot: 2, kind: "creature", variant: "Nemesis"}
	h.states[[2]uint32{host, 12}] = st
	if got = kindsOf(h.others(p, host, game, 1)); got[2] != brain.Creature {
		t.Fatalf("bot kind: %v", got)
	}
	// A player takes the bot seat with a new body and prefab.
	p.Slots[2] = SlotPos{Name: "obj_RemoteSlot_0202_3"}
	h.observeForms(host, game, formBytes("Player", "Ada", "obj_RemoteSlot_0202_3"))
	h.BotGone(12)
	gotBodies := h.others(p, host, game, 1)
	var slot2 *brain.Body
	for i := range gotBodies {
		if gotBodies[i].Slot == 2 {
			slot2 = &gotBodies[i]
		}
	}
	if slot2 == nil || slot2.Bot {
		t.Fatalf("slot 2 after BotGone: %+v", slot2)
	}
	// Window text restored when fired from a human slot with no prefab: falls back to survivor safely.
	p.Slots[2] = SlotPos{Name: "obj_RemoteSlot_0202_4"}
	got = kindsOf(h.others(p, host, game, 1))
	if got[2] != brain.Survivor {
		t.Fatalf("fallback kind: %v", got)
	}
	if n := spawnNumber("obj_RemoteSlot_0302_42"); n != 42 {
		t.Fatalf("spawn number: %d", n)
	}
}
