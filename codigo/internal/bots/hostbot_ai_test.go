package bots

import (
	"math"
	"testing"

	"renascido/internal/brain"
	"renascido/internal/nav"
	"renascido/internal/netid"
	"renascido/internal/signaling"
	"renascido/internal/usercmd"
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
	st.roundOn.Store(true)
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
		0: {Name: targetName, X: 1.5, Z: 0},
		2: {Name: bodyName, X: 0, Z: 0},
	}}
	h := NewHandler(t.TempDir(), func(a string) string { return a }, func() *Positions { return p })
	h.kinds[bodyKindKey{host, game, 0}] = bodyKindSeen{name: targetName, kind: brain.Survivor, variant: "Leon", n: 1, form: true}
	st := newBotState(bot, game, 2)
	st.roundOn.Store(true)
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

// openPair loads a real nav grid and returns two open points with clear line of sight between them.
func openPair(t *testing.T) (*nav.Nav, nav.Vec, nav.Vec) {
	t.Helper()
	navs := nav.Load("../../data/nav")
	for _, start := range []nav.Vec{{-15, 0, 6.5}, {9.8, 0.8, -3.9}, {-3.3, 0.4, 5.8}, {26.2, 0, 0.1}} {
		m := navs.MapAt(start)
		if m == nil {
			continue
		}
		for _, s := range m.Spots(start, 2.0, 9.0, &start, 24) {
			d := math.Hypot(s[0]-start[0], s[2]-start[2])
			if d < 2 || d > 9 || math.Abs(s[1]-start[1]) > 1 {
				continue
			}
			if m.LOS(nav.Vec{start[0], start[1] + 1.4, start[2]}, nav.Vec{s[0], s[1] + 1.4, s[2]}) {
				return navs, start, s
			}
		}
	}
	t.Skip("no open nav pair available")
	return nil, nav.Vec{}, nav.Vec{}
}

// A full-body survivor skill owns the body: it is rooted, never mixes with a roll, drops the aim ray and keeps
// the firing stance off. The bot still emits at least one full-body skill even while the target is aiming at it.
func TestHostbotFullBodySkillIsCommitted(t *testing.T) {
	const host, bot, game = uint32(12), uint32(22), uint32(32)
	bodyName := "obj_RemoteSlot_0102_1"
	targetName := "obj_RemoteSlot_0002_1"
	navs, botPos, targetPos := openPair(t)
	aim := math.Atan2(botPos[0]-targetPos[0], botPos[2]-targetPos[2])
	p := &Positions{Slots: map[int]SlotPos{
		0: {Name: targetName, X: targetPos[0], Y: targetPos[1], Z: targetPos[2], Yaw: aim, HasYaw: true},
		1: {Name: bodyName, X: botPos[0], Y: botPos[1], Z: botPos[2]},
	}}
	h := NewHandler(t.TempDir(), func(a string) string { return a }, func() *Positions { return p })
	h.kinds[bodyKindKey{host, game, 0}] = bodyKindSeen{name: targetName, kind: brain.Survivor, variant: "Leon", n: 1, form: true}
	st := newBotState(bot, game, 1)
	st.roundOn.Store(true)
	ch := netid.Char{Slot: 1, Life: 2, N: 1, Name: bodyName}
	st.char = &ch
	st.charID = []byte{1, 2, 3, 4}
	st.kind = "survivor"
	st.variant = "Chris" // Tough (slot 2) is full-body and usable without line of sight
	st.winTarget = netid.ID("RPC", bodyName)
	st.brain = brain.New(brain.Defaults(), navs)
	_ = navs
	h.states[[2]uint32{host, bot}] = st
	c := &Ctx{BotContext: &signaling.BotContext{PlayerNonce: host, BotNonce: bot, BotNumber: 1}, Game: game}
	syn := map[string]any{"hz": 20.0, "seconds": 30.0, "ai_level": 3.0, "skill_chance": 1.0, "survivor_skills": true,
		"speed": 3.9, "near": 7.0, "far": 14.0, "catchup": 24.0, "shoot": true, "creature": true, "roll_chance": 1.0, "dodge_cooldown": 0.5}
	full, bad := 0, 0
	seenTS := map[uint64]bool{}
	runStream(t, st, h, c, syn, 220, func() {
		if len(st.win) == 0 {
			return
		}
		cmd := st.win[len(st.win)-1]
		if seenTS[cmd.TS] {
			return
		}
		seenTS[cmd.TS] = true
		if cmd.St8c == 0 {
			return
		}
		// (Tough stays on after its move, and a roll in the meantime is fine: only the move itself excludes it.)
		if cmd.St88&usercmd.PrecedeHoldDodge != 0 && cmd.St8c&0x0044 != 0 {
			bad++
		}
		if cmd.St88&(usercmd.PrecedeSkill01Fullbody|usercmd.PrecedeSkill02Fullbody) == 0 {
			return
		}
		full++
		if cmd.Aim != nil || cmd.Vals[1] != 0 || cmd.St86&usercmd.PetientFocusHold != 0 {
			bad++
		}
	})
	if full == 0 {
		t.Fatal("no full-body skill command emitted")
	}
	if bad != 0 {
		t.Fatalf("full-body skill mixed conflicting commands (%d ticks)", bad)
	}
}

// Trigger stance stays HOLD_WHEEL|FOCUS_HOLD for the whole burst instead of alternating every shot frame.
func TestHostbotFiringStanceIsStable(t *testing.T) {
	const host, bot, game = uint32(13), uint32(23), uint32(33)
	bodyName := "obj_RemoteSlot_0102_1"
	targetName := "obj_RemoteSlot_0002_1"
	navs, botPos, targetPos := openPair(t)
	p := &Positions{Slots: map[int]SlotPos{
		0: {Name: targetName, X: targetPos[0], Y: targetPos[1], Z: targetPos[2]},
		1: {Name: bodyName, X: botPos[0], Y: botPos[1], Z: botPos[2]},
	}}
	h := NewHandler(t.TempDir(), func(a string) string { return a }, func() *Positions { return p })
	h.kinds[bodyKindKey{host, game, 0}] = bodyKindSeen{name: targetName, kind: brain.Survivor, variant: "Leon", n: 1, form: true}
	st := newBotState(bot, game, 1)
	st.roundOn.Store(true)
	ch := netid.Char{Slot: 1, Life: 2, N: 1, Name: bodyName}
	st.char = &ch
	st.charID = []byte{1, 2, 3, 4}
	st.kind = "survivor"
	st.variant = "Leon"
	st.winTarget = netid.ID("RPC", bodyName)
	st.brain = brain.New(brain.Defaults(), navs)
	h.states[[2]uint32{host, bot}] = st
	c := &Ctx{BotContext: &signaling.BotContext{PlayerNonce: host, BotNonce: bot, BotNumber: 1}, Game: game}
	syn := map[string]any{"hz": 20.0, "seconds": 30.0, "ai_level": 3.0, "skill_chance": 0.0, "survivor_skills": false,
		"speed": 3.9, "near": 7.0, "far": 14.0, "catchup": 24.0, "shoot": true, "creature": true,
		"fire_rate": 10.0, "burst": []any{4.0, 4.0}, "burst_pause": []any{0.4, 0.5}, "reaction": []any{0.0, 0.0}, "miss_chance": 0.0, "spread": 0.0}
	const firingStance = usercmd.PetientHoldWheel | usercmd.PetientFocusHold
	const walkingStance = usercmd.PetientHoldWalk | usercmd.PetientFocusHold
	burstTicks, bad := 0, 0
	seenTS := map[uint64]bool{}
	runStream(t, st, h, c, syn, 120, func() {
		if len(st.win) == 0 {
			return
		}
		cmd := st.win[len(st.win)-1]
		if seenTS[cmd.TS] {
			return
		}
		seenTS[cmd.TS] = true
		if cmd.St88&usercmd.PrecedeAttack == 0 {
			return
		}
		burstTicks++
		// standing it fires from the firing stance; walking, from the walking-with-the-gun-up one
		if cmd.St86 != firingStance && cmd.St86 != walkingStance {
			bad++
		}
	})
	if burstTicks == 0 {
		t.Fatal("survivor never entered a firing burst")
	}
	if bad != 0 {
		t.Fatalf("firing stance changed inside %d attack ticks", bad)
	}
}
