package bots

import (
	"bytes"
	"testing"

	"renascido/internal/signaling"
)

// Every bot must confirm each round step to the host, or the round never ends.
func TestRoundSyncConfirmsEveryStep(t *testing.T) {
	for _, slot := range []int{1, 3} {
		var sent []float64
		h := NewHandler(t.TempDir(), nil, nil)
		c := &Ctx{BotContext: &signaling.BotContext{Schedule: func(d float64, f func() []byte) {
			if f() != nil {
				sent = append(sent, d)
			}
		}}}
		st := newBotState(1, 2, slot)
		for _, step := range roundSteps {
			sent = nil
			msg := append(append([]byte{0x93}, step.pat...), 0xc3)
			h.handleMsg(c, st, msg, map[string]any{}, 0.05)
			if len(sent) != len(roundSyncDelays) {
				t.Errorf("slot %d, %s: %d confirmations, want %d", slot, step.name, len(sent), len(roundSyncDelays))
			}
			h.handleMsg(c, st, msg, map[string]any{}, 0.05)
			if len(sent) != len(roundSyncDelays) {
				t.Errorf("slot %d, %s: a repeated message was confirmed again", slot, step.name)
			}
		}
		// same bytes as the confirmation the game already accepts at the countdown (dd…04 [0,bin,4,serial,0] ce…)
		want := append([]byte{0xdd, 0, 0, 0, 4, 0x95, 0, 0xc4, 1, 1, 4, 0xcd, 3, 0x11, 0,
			0xce, 0x6e, 0x51, 0x8f, 0x98, 0xce, 0xe0, 0xc6, 0x14, 0xc0}, byte(slot))
		if got := roundSyncMsg(slot, 0x311); !bytes.Equal(got, want) {
			t.Errorf("message %x, want %x", got, want)
		}
	}
}

// A bot that misses the message of a step still confirms it, once another bot has heard of it.
func TestRoundSyncForTheOneThatMissed(t *testing.T) {
	h := NewHandler(t.TempDir(), nil, nil)
	type later struct {
		at float64
		f  func() []byte
	}
	var queue []later
	sent := map[uint32]int{}
	bot := func(nonce, player uint32, slot int) (*Ctx, *botState) {
		c := &Ctx{Game: 2, BotContext: &signaling.BotContext{PlayerNonce: player, BotNonce: nonce, BotNumber: slot + 1}}
		c.Schedule = func(d float64, f func() []byte) {
			queue = append(queue, later{d, func() []byte {
				b := f()
				if b != nil {
					sent[nonce]++
				}
				return b
			}})
		}
		st := newBotState(nonce, 2, slot)
		st.ctx = c
		h.states[[2]uint32{player, nonce}] = st
		return c, st
	}
	run := func() {
		for len(queue) > 0 {
			q := queue[0]
			queue = queue[1:]
			q.f()
		}
	}
	c, st := bot(11, 5, 1)
	bot(12, 5, 2)
	bot(13, 6, 1) // of another match
	msg := append(append([]byte{0x93}, roundSteps[0].pat...), 0xc3)
	h.handleMsg(c, st, msg, map[string]any{}, 0)
	run()
	if n := len(roundSyncDelays); sent[11] != n || sent[12] != n || sent[13] != 0 {
		t.Errorf("confirmations %v, want %d from each bot of the match and none from the other", sent, n)
	}
}

// The game's own clock counts the round when it runs on this PC; otherwise the first bot ends it.
func TestMatchLengthWithoutTheClock(t *testing.T) {
	for _, x := range []struct {
		account string
		clock   int
		sent    int
	}{{"player-127-0-0-1", 60, 0}, {"player-127-0-0-1", 600, 0}, {"player-127-0-0-1", 300, 1}, {"player-127-0-0-1", 0, 1}, {"player-26-1-2-3", 60, 1}} {
		h := NewHandler(t.TempDir(), nil, nil)
		h.Clock = func() int { return x.clock }
		n := 0
		c := &Ctx{BotContext: &signaling.BotContext{PlayerAccount: x.account, Schedule: func(float64, func() []byte) { n++ }}}
		h.matchLength(c, newBotState(1, 2, 1), map[string]any{"match_seconds": 60.0})
		if n != x.sent {
			t.Errorf("%+v: %d messages", x, n)
		}
	}
}
