package bots

import (
	"math"
	"testing"

	"renascido/internal/brain"
	"renascido/internal/netid"
	"renascido/internal/signaling"
)

// A bot that dies leaves its body where it falls, and the creature it becomes stays put until its first animation is
// over; then it plays. The same goes for a dead creature. An enemy stands in front of it all the while.
func TestStillWhileDyingAndBeingBorn(t *testing.T) {
	const host, bot, game, hz = uint32(41), uint32(51), uint32(61), 20.0
	me, born, foe := "obj_RemoteSlot_0101_0", "obj_RemoteSlot_0102_1", "obj_RemoteSlot_0001_0"
	p := &Positions{Slots: map[int]SlotPos{0: {Name: foe, X: 6, HasYaw: true, HP: 600, MaxHP: 600, HasHP: true},
		1: {Name: me, HP: 600, MaxHP: 600, HasHP: true}}}
	h := NewHandler(t.TempDir(), func(a string) string { return a }, func() *Positions { return p })
	brain.Reset()
	h.kinds = map[bodyKindKey]bodyKindSeen{{host, game, 0}: {name: foe, kind: brain.Survivor, variant: "Ada", form: true}}
	st := newBotState(bot, game, 1)
	st.char, st.charID, st.kind, st.variant = &netid.Char{Slot: 1, Name: me}, []byte{1, 2, 3, 4}, "survivor", "Leon"
	st.roundOn.Store(true)
	c := &Ctx{BotContext: &signaling.BotContext{PlayerNonce: host, BotNonce: bot, BotNumber: 2}, Game: game}
	h.states[[2]uint32{host, bot}] = st
	syn := map[string]any{"hz": hz, "ai_level": 3.0, "skill_chance": 1.0, "survivor_skills": true, "speed": 3.9, "near": 7.0,
		"far": 14.0, "shoot": true, "reaction": []any{0.1, 0.2}}
	var walked, turned float64
	acted := 0
	face, seen := 0.0, false
	look := func() {
		q := p.Slots[1]
		var x, z, yaw float64
		if st.kind == "creature" {
			if len(st.bowWin) == 0 {
				return
			}
			cmd := st.bowWin[len(st.bowWin)-1]
			x, z, yaw = cmd.Pos[0], cmd.Pos[2], cmd.RotY
			if cmd.ActionBits != 0 || cmd.Power > 0.01 {
				acted++
			}
		} else {
			if len(st.win) == 0 {
				return
			}
			cmd := st.win[len(st.win)-1]
			x, z, yaw = cmd.Pos[0], cmd.Pos[2], st.facing
			if cmd.Aim != nil || st.skillSlot != 0 {
				acted++
			}
		}
		walked += math.Hypot(x-q.X, z-q.Z)
		if seen {
			turned += math.Abs(wrapAngle(yaw - face))
		}
		face, seen = yaw, true
		q.X, q.Z = x, z
		p.Slots[1] = q
	}
	still := func(when string) {
		t.Helper()
		if walked > 0.01 || turned > 0.01 || acted > 0 {
			t.Errorf("%s: walked %.2f m, turned %.2f rad, acted %d times", when, walked, turned, acted)
		}
	}
	fresh := func() { walked, turned, acted, seen = 0, 0, 0, false }
	at := func(s float64) int { return int(s * hz) }
	tick := 0
	runStream(t, st, h, c, syn, at(20), func() {
		tick++
		look()
		switch tick {
		case at(4):
			if walked < 1 {
				t.Errorf("alive, and it does not play: %.2f m", walked)
			}
			q := p.Slots[1]
			q.HP = 0
			p.Slots[1] = q
		case at(4) + 4: // the walk it was in the middle of has a moment to stop
			fresh()
		case at(7):
			still("dying")
			q := p.Slots[1]
			p.Slots[1] = SlotPos{Name: born, X: q.X, Z: q.Z, HasAct: true}
			st.char, st.kind, st.variant = &netid.Char{Slot: 1, Name: born, N: 1}, "creature", "JackBaker"
			fresh()
		case at(7 + birthTime("JackBaker") - 0.2):
			still("being born")
		case at(12):
			if walked < 1 && acted == 0 { // it may be near enough to strike from where it is
				t.Errorf("born, and it does not play: %.2f m, acted %d times", walked, acted)
			}
			q := p.Slots[1]
			q.Fallen = true
			p.Slots[1] = q
		case at(12) + 4 + int(bowStopTime*hz):
			fresh()
		case at(18):
			still("a dead creature")
		}
	})
}

// Whoever killed the bot is remembered, although the bot lets go of everything as it dies.
func TestKillerRemembered(t *testing.T) {
	st := newBotState(1, 2, 1)
	st.brain = brain.New(brain.Config{}, nil)
	st.foe = 4
	if got := st.killer(10); got != 4 {
		t.Errorf("nobody hit it: it should blame who it was fighting, not %d", got)
	}
	st.bowSelfDestructAt = 9
	if got := st.killer(10); got != noKiller {
		t.Errorf("it blew itself up and blames %d", got)
	}
}

// A creature whose action can be read needs no guessing: dead at once, and alive however still it stands.
func TestDeadCreatureKnownAtOnce(t *testing.T) {
	h := NewHandler(t.TempDir(), nil, nil)
	name := "obj_RemoteSlot_0002_1"
	h.kinds = map[bodyKindKey]bodyKindSeen{{7, 8, 0}: {name: name, kind: brain.Creature, variant: "Lycan", form: true}}
	p := &Positions{Slots: map[int]SlotPos{0: {Name: name, HasAct: true}}}
	if b := h.others(p, 7, 8, 1)[0]; b.Dead || !b.Alive {
		t.Error("alive, and not seen as such")
	}
	p.Slots[0] = SlotPos{Name: name, HasAct: true, Fallen: true}
	if b := h.others(p, 7, 8, 1)[0]; !b.Dead || b.Alive {
		t.Error("dead, and not seen as such")
	}
	p.Slots[0] = SlotPos{Name: name}
	if b := h.others(p, 7, 8, 1)[0]; b.Dead || b.Alive {
		t.Error("nothing is known about it, and something is claimed")
	}
}
