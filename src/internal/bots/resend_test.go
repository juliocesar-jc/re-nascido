package bots

import (
	"bytes"
	"testing"
	"time"

	"renascido/internal/signaling"
	"renascido/internal/wire"
)

// A bot whose message got lost on the way to the host still has its end of the round read: the host holds back every
// message after a missing one, and a match in which one bot never confirms does not end.
func TestConfirmationAfterALostMessage(t *testing.T) {
	h := NewHandler(t.TempDir(), nil, nil)
	var queue []func() []byte
	c := &Ctx{Game: 2, BotContext: &signaling.BotContext{PlayerNonce: 5, BotNonce: 11, BotNumber: 5,
		Schedule: func(_ float64, f func() []byte) { queue = append(queue, f) }}}
	st := newBotState(11, 2, 4)
	h.states[[2]uint32{5, 11}] = st
	h.slots[[2]uint32{5, 11}] = 4
	host, hostAck := wire.NewStreamDecoder(), wire.NewAckOnly(2, 11)
	want, read := roundSyncMsg(4, 0x401), 0
	take := func(p []byte) {
		hostAck.OnHostData(p)
		for _, m := range host.Feed(p) {
			if bytes.Contains(m.Data, want[len(want)-6:]) {
				read++
			}
		}
	}
	take(st.ao.Packet([]wire.Msg{{Flags: 1, Data: []byte{0xc0}}}))
	st.ao.Packet([]wire.Msg{{Flags: 1, Data: []byte{0xc0}}}) // lost
	h.handleMsg(c, st, append(append([]byte{0x93}, roundSteps[len(roundSteps)-1].pat...), 0xc3), map[string]any{}, 0)
	for _, f := range queue {
		if p := f(); p != nil {
			take(p)
		}
	}
	if read != 0 {
		t.Fatal("read past the gap")
	}
	for end := time.Now().Add(1500 * time.Millisecond); read == 0 && time.Now().Before(end); time.Sleep(12 * time.Millisecond) {
		out, _ := h.hostMode(c, wire.Heartbeat(2, 11, 1, hostAck.Ack), map[string]any{})
		for _, b := range out {
			take(signaling.BlockBody(b))
		}
	}
	if read == 0 {
		t.Error("the host never read the bot's confirmation")
	}
}
