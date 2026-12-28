package bots

import (
	"testing"

	"reverse-offline/internal/brain"
	"reverse-offline/internal/netid"
	"reverse-offline/internal/signaling"
)

// runStream drives the real startStream callbacks without sleeping and returns the input windows captured in st.
func runStream(t *testing.T, st *botState, h *Handler, c *Ctx, syn map[string]any, ticks int, observe func()) {
	t.Helper()
	var queue []func() []byte
	c.Schedule = func(_ float64, make func() []byte) { queue = append(queue, make) }
	h.startStream(c, st, syn)
	for i := 0; i < ticks && len(queue) > 0; i++ {
		f := queue[0]
		queue = queue[1:]
		f()
		if observe != nil {
			observe()
		}
	}
}

func TestHostbotEmitsSurvivorSkillBits(t *testing.T) {
	const host, bot, game = uint32(10), uint32(20), uint32(30)
	bodyName := "obj_RemoteSlot_0102_1"
	targetName := "obj_RemoteSlot_0002_1"
	p := &Positions{Slots: map[int]SlotPos{
		0: {Name: targetName, X: 2, Z: 0},
		1: {Name: bodyName, X: 0, Z: 0},
	}}
	h := NewHandler(t.TempDir(), func(a string) string { return a }, func() *Positions { return p })
	h.kinds[bodyKindKey{host, game, 0}] = bodyKindSeen{name: targetName, kind: brain.Survivor, variant: "Jill", n: 1, form: true}
	st := newBotState(bot, game, 1)
	ch := netid.Char{Slot: 1, Life: 2, N: 1, Name: bodyName}
	st.char = &ch
	st.charID = []byte{1, 2, 3, 4}
	st.kind = "survivor"
	st.variant = "Jill"
	st.winTarget = netid.ID("RPC", bodyName)
	h.states[[2]uint32{host, bot}] = st
	c := &Ctx{BotContext: &signaling.BotContext{PlayerNonce: host, BotNonce: bot, BotNumber: 1}, Game: game}
	syn := map[string]any{"hz": 20.0, "seconds": 30.0, "ai_level": 3.0, "skill_chance": 1.0, "survivor_skills": true,
		"speed": 3.9, "near": 7.0, "far": 14.0, "catchup": 24.0, "shoot": true, "creature": true}
	skillCmds, cleared := 0, false
	var sawTrigger, sawActiveOnly bool
	seenTS := map[uint64]bool{}
	runStream(t, st, h, c, syn, 220, func() { // 11 s at 20 Hz
		if len(st.win) == 0 {
			return
		}
		cmd := st.win[len(st.win)-1]
		if seenTS[cmd.TS] {
			return
		}
		seenTS[cmd.TS] = true
		if cmd.St8c != 0 {
			skillCmds++
			if cmd.St8c&0x0004 != 0 || cmd.St8c&0x0040 != 0 {
				sawTrigger = true
			}
			if cmd.St8c&0x0004 == 0 && cmd.St8c&0x0040 == 0 {
				sawActiveOnly = true
			}
			if cmd.St88&(0x1000|0x2000|0x4000|0x8000) == 0 {
				t.Fatalf("St8c without a skill precede order: %+v", cmd)
			}
		} else if skillCmds > 0 {
			cleared = true
		}
	})
	if skillCmds == 0 || !sawTrigger {
		t.Fatalf("no survivor skill command emitted (skillCmds=%d trigger=%v)", skillCmds, sawTrigger)
	}
	if !sawActiveOnly {
		t.Error("skill press kept Trigger forever instead of releasing it to Active")
	}
	if !cleared {
		t.Error("St8c was never cleared after the skill hold")
	}
}

func TestHostbotEmitsCreatureRangedAbility(t *testing.T) {
	const host, bot, game = uint32(11), uint32(21), uint32(31)
	bodyName := "obj_RemoteSlot_0202_1"
	targetName := "obj_RemoteSlot_0002_1"
	p := &Positions{Slots: map[int]SlotPos{
		0: {Name: targetName, X: 3, Z: 0},
		2: {Name: bodyName, X: 0, Z: 0},
	}}
	h := NewHandler(t.TempDir(), func(a string) string { return a }, func() *Positions { return p })
	h.kinds[bodyKindKey{host, game, 0}] = bodyKindSeen{name: targetName, kind: brain.Survivor, variant: "Leon", n: 1, form: true}
	st := newBotState(bot, game, 2)
	ch := netid.Char{Slot: 2, Life: 2, N: 1, Name: bodyName}
	st.char = &ch
	st.charID = []byte{5, 6, 7, 8}
	st.kind = "creature"
	st.variant = "Nemesis"
	st.winTarget = netid.ID("RPC", bodyName)
	h.states[[2]uint32{host, bot}] = st
	c := &Ctx{BotContext: &signaling.BotContext{PlayerNonce: host, BotNonce: bot, BotNumber: 2}, Game: game}
	syn := map[string]any{"hz": 20.0, "seconds": 30.0, "ai_level": 3.0, "skill_chance": 1.0, "creature": true,
		"creature_attack_bits": 4.0, "creature_skill_bits": 16.0, "creature_ultimate_bits": 32.0, "creature_heavy_bits": 8.0}
	var ult, special, lookAt bool
	runStream(t, st, h, c, syn, 160, func() { // 8 s at 20 Hz
		if len(st.bowWin) == 0 {
			return
		}
		cmd := st.bowWin[len(st.bowWin)-1]
		if cmd.ActionBits&0x20 != 0 {
			ult = true
		}
		if cmd.ActionBits&0x10 != 0 {
			special = true
		}
		if cmd.LookAt && cmd.Aim != nil && (cmd.ActionBits&0x30 != 0) {
			lookAt = true
		}
	})
	if !ult && !special {
		t.Fatalf("Nemesis never emitted a ranged skill (ult=%v special=%v)", ult, special)
	}
	if !lookAt {
		t.Fatal("ranged creature skill did not send LookAt + aim ray")
	}
}
