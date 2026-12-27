package bots

import (
	"bytes"
	"encoding/hex"
	"testing"

	"reverse-offline/internal/signaling"
	"reverse-offline/internal/wire"
)

// On a slow PC or network the game repeats a packet before it sees the answer. The answer has to be the same one.
func TestRepeatedPacketSameAnswer(t *testing.T) {
	h := NewHandler(t.TempDir(), nil, nil)
	script := map[string]any{"index_replies": map[string]any{"0102": "0103", "0105": "0106"}}
	send := func(records string) []byte {
		raw, _ := hex.DecodeString("0301" + "00000009" + "00000007" + "0000" + records)
		out, _ := h.indexStream(&Ctx{Game: 9, BotContext: &signaling.BotContext{PlayerNonce: 5, BotNonce: 7, PlayerNumber: 1, BotNumber: 2}}, raw, script)
		if len(out) != 1 {
			t.Fatalf("%d packets", len(out))
		}
		return signaling.BlockBody(out[0])
	}
	first := send("00010003010201")
	if again := send("00010003010201"); !bytes.Equal(first, again) {
		t.Errorf("another answer to the same packet:\n%x\n%x", first, again)
	}
	if next := send("0002" + "0002" + "0105"); !bytes.HasSuffix(next, []byte{0, 2, 0, 2, 1, 6}) {
		t.Errorf("the next answer is not number 2: %x", next)
	}
}

// The bot's first data packet is number 1: it must not send number 2 before it.
func TestFirstPacketFirst(t *testing.T) {
	h := NewHandler(t.TempDir(), nil, nil)
	script := map[string]any{"index_replies": map[string]any{"0104": map[string]any{"data": []any{"20 00000001 01 00 ff 00"}}}}
	ctx := &Ctx{Game: 9, BotContext: &signaling.BotContext{PlayerNonce: 5, BotNonce: 7, PlayerNumber: 1, BotNumber: 2}}
	empty := wire.Heartbeat(9, 7, 1, 0)
	if !wire.IsHeartbeat(empty) {
		t.Fatal("the test needs an empty packet")
	}
	if out, _ := h.hostMode(ctx, empty, script); len(out) != 0 {
		t.Fatalf("answered before its first packet: %x", out)
	}
	open, _ := hex.DecodeString("0301" + "00000009" + "00000007" + "0000" + "00020003010400")
	if out, _ := h.indexStream(ctx, open, script); len(out) != 2 {
		t.Fatalf("%d packets, not the answer and the first data", len(out))
	}
	if out, _ := h.hostMode(ctx, empty, script); len(out) != 1 {
		t.Fatal("no answer after its first packet")
	}
}
