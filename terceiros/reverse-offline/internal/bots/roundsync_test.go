package bots

import (
	"bytes"
	"testing"

	"reverse-offline/internal/signaling"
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
