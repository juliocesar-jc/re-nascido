package bots

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"time"

	"renascido/internal/msgpack"
	"renascido/internal/wire"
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

// peerRequest is an object request (subop 0) of another player that the host passes on: header [1, slot, token], then
// [id, 0, 10, 0xff, -1, 0].
var peerRequest = []byte{0xdd, 0, 0, 0, 7, 0x93, 0x01}

// answerPeerRequests answers the object requests of the other players in the match. A game that is not the host asks
// every member for each network object, through the host, and waits for all of them (game function 0x1421cd2e0,
// subop 0 -> 1) before it accepts the host's claim. Without the bots' answers it never takes its own body: its
// loading stops at the third phase, with the screen at 96%, and a minute later the host drops it.
//
// The answer is what a game sends (0x1421b4b90 with flags 0x104|0x200): a routed message for that player alone,
// [id, 1, 10, 0xff, -1, 0], which says the bot neither owns the object nor wants it. The first routed message to a
// player must carry that player's token ({slot: token} as a sixth header field, like the join message does for the
// host): the host passes nothing on to a player it was not introduced to this way.
func (h *Handler) answerPeerRequests(c *Ctx, st *botState, plain []byte, delay0 float64) {
	const size = 5 + 3 + 5 + 5 + 6
	for i := 0; i+size <= len(plain); i++ {
		if !bytes.HasPrefix(plain[i:], peerRequest) {
			continue
		}
		m := plain[i : i+size]
		slot := int(m[7])
		if slot >= 8 || slot == st.slot || m[8] != 0xce || m[13] != 0xce || m[18] != 0 {
			continue
		}
		oid, token := append([]byte(nil), m[14:18]...), append([]byte(nil), m[9:13]...)
		at := time.Now().Add(time.Duration(delay0 * float64(time.Second)))
		if at.Before(st.ansNext) {
			at = st.ansNext
		}
		st.ansNext = at.Add(answerGap)
		if st.answered++; st.answered == 1 {
			h.log("hostbot", "bot %d answers the object requests of slot %d", c.BotNumber, slot)
		}
		c.Schedule(time.Until(at).Seconds(), func() []byte {
			st.serial = (st.serial + 1) & 0xffff
			// The first message to a player carries that player's token: the host passes nothing on without it.
			hdr := []any{0, msgpack.Bin{byte(1) << slot}, 0x304, st.serial, 0}
			pl := append([]byte{0xdd, 0, 0, 0, 7}, msgpack.Marshal(hdr)...)
			if st.met[slot] != string(token) { // someone else may have taken the slot of who left
				st.met[slot] = string(token)
				pl[5] = 0x96
				pl = append(append(pl, 0xdf, 0, 0, 0, 1, byte(slot), 0xce), token...)
			}
			pl = append(append(append(pl, 0xce), oid...), 0x01, 0x0a, 0xcc, 0xff, 0xff, 0x00)
			return st.ao.Packet([]wire.Msg{{Flags: 0x11, Data: wire.LZLiteral(pl)}})
		})
		i += size - 1
	}
}
