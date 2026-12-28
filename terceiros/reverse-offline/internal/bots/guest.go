package bots

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"reverse-offline/internal/wire"
)

// In a match every game talks to every other one, not only to the host's. Towards someone who is not the host, a bot
// is just another player: it plays in the host's game, and here it only has to be there. The game of a guest asks each
// peer which slot it has ("01 03") twice a second and wants "01 04 <slot>"; without that answer it gives up on the
// whole match about nine seconds after it began to connect.

// fromGuest tells whether this envelope comes from a game that is not running the match.
func (c *Ctx) fromGuest(script map[string]any) bool {
	return c.HostNonce != 0 && c.HostNonce != c.PlayerNonce && !truthy(script["bots_host"])
}

// guestPeer answers a guest's game. ok = false leaves the envelope to the common handshake.
func (h *Handler) guestPeer(c *Ctx, body []byte) (out [][]byte, desc string, ok bool) {
	switch {
	case bytes.HasPrefix(body, []byte{3, 1}):
		out, desc = h.guestIndex(c, body)
	case bytes.HasPrefix(body, []byte{4, 2}):
		out, desc = h.guestData(c, body)
	default:
		return nil, "", false
	}
	return out, desc, true
}

func (h *Handler) guestIndex(c *Ctx, body []byte) ([][]byte, string) {
	if len(body) <= 12 {
		return nil, "index-stream ack from a guest"
	}
	h.mu.Lock()
	slot, known := h.slots[[2]uint32{c.HostNonce, c.BotNonce}]
	h.mu.Unlock()
	last := 0
	var records []byte
	for i := 12; i+4 <= len(body); {
		sq, n := int(binary.BigEndian.Uint16(body[i:])), int(binary.BigEndian.Uint16(body[i+2:]))
		if i+4+n > len(body) {
			break
		}
		last = max(last, sq)
		if known && bytes.Equal(body[i+4:i+4+n], []byte{1, 3}) { // unknown yet: the game asks again, as it does to a person
			num := h.replySeq([2]uint32{c.PlayerNonce, c.BotNonce}, c.Game, sq)
			records = binary.BigEndian.AppendUint16(records, uint16(num))
			records = append(records, 0, 3, 1, 4, byte(slot))
		}
		i += 4 + n
	}
	p := append([]byte{3, 1}, be32(c.BotNonce)...)
	p = append(p, be32(c.Game)...)
	p = binary.BigEndian.AppendUint16(p, uint16(last))
	if records == nil {
		return [][]byte{c.Wrap(p)}, fmt.Sprintf("index-stream %x from a guest -> ack %d", body, last)
	}
	return [][]byte{c.Wrap(append(p, records...))}, fmt.Sprintf("index-stream %x from a guest -> slot %d", body, slot)
}

// guestData keeps the data channel of a guest alive. Nothing is ever sent on it, so its packets begin at number 1.
func (h *Handler) guestData(c *Ctx, body []byte) ([][]byte, string) {
	key := [2]uint32{c.PlayerNonce, c.BotNonce}
	h.mu.Lock()
	ao := h.guests[key]
	if ao == nil || ao.Game != c.Game {
		ao = wire.NewAckOnly(c.BotNonce, c.Game)
		ao.NextSeq, ao.Rel = 1, 1
		h.guests[key] = ao
	}
	h.mu.Unlock()
	return [][]byte{c.Wrap(ao.OnHostData(body))}, "data from a guest -> ack only"
}
