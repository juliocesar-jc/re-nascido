package wire

import (
	"encoding/binary"
	"sync"
	"time"
)

// Msg is one channel 0x20 message as it goes on the wire.
type Msg struct {
	Flags byte
	Data  []byte
}

// DataPacket builds a 04 02 packet: tokens, channel 0x20 header (seq32, rel, ack, 0xff, 0) and messages.
func DataPacket(bot, game, seq uint32, rel, ack byte, msgs []Msg) []byte {
	ch := []byte{0x20}
	ch = binary.BigEndian.AppendUint32(ch, seq)
	ch = append(ch, rel, ack, 0xff, 0)
	for _, m := range msgs {
		fl := m.Flags
		if len(m.Data) > 0xff {
			fl |= 4
		}
		ch = append(ch, fl, byte(len(m.Data)))
		ch = append(ch, m.Data...)
	}
	return envelope(bot, game, ch)
}

// Heartbeat is an empty channel 0x20 packet carrying only an ack.
func Heartbeat(bot, game, seq uint32, ack byte) []byte {
	ch := []byte{0x20}
	ch = binary.BigEndian.AppendUint32(ch, seq)
	ch = append(ch, 0, ack, 0xff, 0)
	return envelope(bot, game, ch)
}

func envelope(sender, dest uint32, ch []byte) []byte {
	b := []byte{0x04, 0x02}
	b = binary.BigEndian.AppendUint32(b, sender)
	b = binary.BigEndian.AppendUint32(b, dest)
	b = binary.BigEndian.AppendUint16(b, uint16(len(ch)))
	return append(b, ch...)
}

// ChannelPlain returns the channel payload of a 04 02 body with channel-level compression removed, or nil
// if it isn't a decodable channel 0x20 packet.
func ChannelPlain(body []byte) []byte {
	if len(body) < 12 {
		return nil
	}
	ln := int(binary.BigEndian.Uint16(body[10:12]))
	end := 12 + ln
	if end > len(body) {
		end = len(body)
	}
	ch := body[12:end]
	if len(ch) == 0 {
		return nil
	}
	if ch[0]&0x80 != 0 {
		d, err := Decode(ch[1:], nil)
		if err != nil {
			return nil
		}
		ch = append([]byte{ch[0] & 0x7f}, d...)
	}
	if ch[0] != 0x20 || len(ch) < 9 {
		return nil
	}
	return ch
}

// IsHeartbeat reports an empty channel 0x20 packet.
func IsHeartbeat(body []byte) bool {
	ch := ChannelPlain(body)
	return ch != nil && len(ch) == 9
}

// reliables returns the seq of the first reliable message in a packet and how many there are.
func reliables(body []byte) (first byte, n int) {
	ch := ChannelPlain(body)
	if ch == nil {
		return 0, 0
	}
	for i := 9; i+2 <= len(ch); {
		fl, ln := ch[i], int(ch[i+1])
		if fl&4 != 0 {
			ln += 256
		}
		if fl&3 != 0 {
			n++
		}
		i += 2 + ln
	}
	return ch[5], n
}

// ReliableLast returns the highest reliable seq carried by a packet.
func ReliableLast(body []byte) (byte, bool) {
	first, n := reliables(body)
	return first + byte(n-1), n > 0
}

// AckOnly is a quiet joiner: answers every host packet with an ack-only heartbeat (never echoes data).
type AckOnly struct {
	mu         sync.Mutex
	Bot, Game  uint32
	Ack        byte // the last reliable message that arrived with none missing before it
	seen       bool
	early      map[byte]bool // arrived after one that is still missing
	NextSeq    uint32
	Rel        byte      // next reliable seq this bot sends
	QuietUntil time.Time // no heartbeats while a scripted upload owns the packet seq
	unacked    []sent    // reliable messages the game has not acknowledged, oldest first
	moved      time.Time // when it last acknowledged one, or was sent the oldest again,
	heard      int       // and packets that came from it since
}

type sent struct {
	rel byte
	at  time.Time
	msg Msg
}

const (
	resendAfter = time.Second     // without an acknowledgement
	resendLate  = 3 * time.Second // the same with so many messages on the way that their numbers could be mixed up
	resendMany  = 120
	resendHeard = 10 // packets of the game in that time: a game that is loading says nothing, and has lost nothing
)

// NewAckOnly starts after the scripted join (packet seq 1).
func NewAckOnly(bot, game uint32) *AckOnly { return &AckOnly{Bot: bot, Game: game, NextSeq: 2, Rel: 2} }

// OnHostData updates the ack and returns a heartbeat to send (nil while quiet). The ack never goes past a message
// that did not arrive: the game sends again only what has not been acknowledged, and a bot that loses one for good
// understands nothing from there on. It then never confirms the next step of the round and the match hangs.
func (a *AckOnly) OnHostData(body []byte) []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.acked(body)
	first, n := reliables(body)
	if n > 0 && !a.seen {
		a.Ack, a.seen, a.early = first-1, true, map[byte]bool{}
	}
	for i := range n {
		if r := first + byte(i); r-a.Ack-1 < 128 { // the others are repeated
			a.early[r] = true
		}
	}
	for a.early[a.Ack+1] {
		a.Ack++
		delete(a.early, a.Ack)
	}
	if time.Now().Before(a.QuietUntil) {
		return nil
	}
	hb := Heartbeat(a.Bot, a.Game, a.NextSeq, a.Ack)
	a.NextSeq++
	return hb
}

// acked forgets the messages the game says it has. Its ack, like ours, never goes past a missing one.
func (a *AckOnly) acked(body []byte) {
	ch := ChannelPlain(body)
	if ch == nil {
		return
	}
	a.heard++
	if len(a.unacked) == 0 {
		return
	}
	if n := int(ch[6] - a.unacked[0].rel + 1); n > 0 && n <= len(a.unacked) {
		a.unacked = append([]sent(nil), a.unacked[n:]...)
		a.moved, a.heard = time.Now(), 0
	}
}

// Resend returns the oldest reliable message again if the game keeps talking without acknowledging it, and its number.
// The game holds back every later one until it has it: a bot that lost one for good could never take over its next body,
// which stood still for the rest of the match, and never confirmed the end of the round.
func (a *AckOnly) Resend(now time.Time) ([]byte, byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.unacked) == 0 || now.Before(a.QuietUntil) || a.heard < resendHeard {
		return nil, 0
	}
	wait := resendAfter
	if len(a.unacked) > resendMany {
		wait = resendLate
	}
	m := a.unacked[0]
	if now.Sub(m.at) < wait || now.Sub(a.moved) < wait {
		return nil, 0
	}
	a.moved, a.heard = now, 0
	p := DataPacket(a.Bot, a.Game, a.NextSeq, m.rel, a.Ack, []Msg{m.msg})
	a.NextSeq++
	return p, m.rel
}

// Packet builds a data packet with the next packet seq and reliable seq (reliable messages advance Rel).
func (a *AckOnly) Packet(msgs []Msg) []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := DataPacket(a.Bot, a.Game, a.NextSeq, a.Rel, a.Ack, msgs)
	a.NextSeq++
	for _, m := range msgs {
		if m.Flags&3 != 0 {
			a.unacked = append(a.unacked, sent{a.Rel, time.Now(), m})
			a.Rel++
		}
	}
	return p
}
