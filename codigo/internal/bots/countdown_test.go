package bots

import (
	"math"
	"testing"
	"time"

	"renascido/internal/brain"
	"renascido/internal/netid"
	"renascido/internal/signaling"
)

// While the countdown runs a bot stands where it is, with an enemy in front of it: no step, no shot, no skill. It plays
// from the moment the host says the countdown is over.
func TestNobodyMovesBeforeTheRound(t *testing.T) {
	const host, bot, game, hz = uint32(41), uint32(51), uint32(61), 20.0
	me, foe := "obj_RemoteSlot_0101_0", "obj_RemoteSlot_0001_0"
	p := &Positions{Slots: map[int]SlotPos{0: {Name: foe, X: 6, HasYaw: true, HP: 600, MaxHP: 600, HasHP: true}, 1: {Name: me}}}
	h := NewHandler(t.TempDir(), func(a string) string { return a }, func() *Positions { return p })
	brain.Reset()
	h.kinds = map[bodyKindKey]bodyKindSeen{{host, game, 0}: {name: foe, kind: brain.Survivor, variant: "Ada", form: true}}
	st := newBotState(bot, game, 1)
	st.char, st.charID, st.kind, st.variant = &netid.Char{Slot: 1, Name: me}, []byte{1, 2, 3, 4}, "survivor", "Leon"
	c := &Ctx{BotContext: &signaling.BotContext{PlayerNonce: host, BotNonce: bot, BotNumber: 2}, Game: game}
	h.states[[2]uint32{host, bot}] = st
	syn := map[string]any{"hz": hz, "ai_level": 3.0, "skill_chance": 1.0, "survivor_skills": true, "speed": 3.9, "near": 7.0,
		"far": 14.0, "shoot": true, "reaction": []any{0.1, 0.2}}
	moved, shots, skills := 0.0, 0, 0
	look := func() {
		if len(st.win) == 0 {
			return
		}
		cmd := st.win[len(st.win)-1]
		q := p.Slots[1]
		moved += math.Hypot(cmd.Pos[0]-q.X, cmd.Pos[2]-q.Z)
		q.X, q.Y, q.Z = cmd.Pos[0], cmd.Pos[1], cmd.Pos[2]
		p.Slots[1] = q
		if cmd.Aim != nil {
			shots++
		}
		if st.skillSlot != 0 {
			skills++
		}
	}
	tick := 0
	runStream(t, st, h, c, syn, int(20*hz), func() {
		tick++
		look()
		if tick == int(8*hz) {
			if moved > 0.01 || shots > 0 || skills > 0 {
				t.Errorf("before the round: walked %.2f m, aimed %d times, used skills %d times", moved, shots, skills)
			}
			h.confirmStep(c, st, "countdown over", "")
		}
	})
	if moved < 1 || shots == 0 {
		t.Errorf("after the countdown it still does not play: %.2f m, %d", moved, shots)
	}
}

func TestHeldNotForever(t *testing.T) {
	st := newBotState(1, 2, 1)
	if !st.held(0) || !st.held(holdLimit-1) || st.held(holdLimit) || st.held(holdLimit+1) {
		t.Error("a bot nobody tells about the countdown waits for ever, or not at all")
	}
}

// Somebody who died and is coming back as something else is not there yet: what lies at that place is the old body.
func TestOldBodyIsNoTarget(t *testing.T) {
	h := NewHandler(t.TempDir(), nil, nil)
	key := bodyKindKey{7, 8, 0}
	old, fresh := "obj_RemoteSlot_0001_0", "obj_RemoteSlot_0002_1"
	p := &Positions{Slots: map[int]SlotPos{0: {Name: old, X: 3}}}
	see := func(at time.Time) brain.Body {
		h.kinds = map[bodyKindKey]bodyKindSeen{key: {name: fresh, kind: brain.Creature, variant: "FatMolded", form: true, at: at}}
		return h.others(p, 7, 8, 1)[0]
	}
	if b := see(time.Now()); !b.Dead {
		t.Error("the bot goes for the old body")
	}
	if b := see(time.Now().Add(-newBodyWait)); b.Dead {
		t.Error("the new body never showed up, and the bot waits for ever")
	}
	p.Slots[0] = SlotPos{Name: fresh, X: 3}
	if b := see(time.Now()); b.Dead || b.Kind != brain.Creature {
		t.Error("the new body is there, and the bot ignores it")
	}
	h.kinds = map[bodyKindKey]bodyKindSeen{key: {name: old, kind: brain.Survivor, form: true}}
	p.Slots[0] = SlotPos{Name: old, HP: 40, MaxHP: 600, HasHP: true}
	if b := h.others(p, 7, 8, 1)[0]; !b.Alive || b.Dead {
		t.Error("alive, and not seen as such")
	}
}
