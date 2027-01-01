package wire

import (
	"testing"
	"time"
)

// A reliable message that gets lost on the way to the game is sent again until the game has it, and the ones that waited
// behind it are read. In a match (2027-01-01) a bot lost number 230 and its next bodies never walked.
func TestLostMessageIsSentAgain(t *testing.T) {
	for _, start := range []byte{2, 230, 250} {
		a, game, out := NewAckOnly(7, 9), NewStreamDecoder(), NewAckOnly(9, 7)
		a.Rel = start
		now, got, again := time.Now(), 0, 0
		take := func(p []byte) { // the game's side: it reads, and its next packet carries its ack
			out.OnHostData(p)
			got += len(game.Feed(p))
		}
		say := func() { a.OnHostData(Heartbeat(9, 7, 1, out.Ack)) }
		take(a.Packet([]Msg{{Flags: 0x31, Data: LZLiteral([]byte{1})}}))
		say()
		a.Packet([]Msg{{Flags: 0x31, Data: LZLiteral([]byte{2})}}) // lost
		for i := range 8 {
			take(a.Packet([]Msg{{Flags: 0x31, Data: LZLiteral([]byte{byte(3 + i)})}}))
			say()
		}
		if got != 1 {
			t.Fatalf("the game read %d messages past a gap", got)
		}
		for range 400 { // 5 s, with the first copy lost as well
			now = now.Add(12500 * time.Microsecond)
			say()
			if p, _ := a.Resend(now); p != nil {
				if again++; again > 1 {
					take(p)
				}
			}
		}
		if got != 10 || again != 2 || len(a.unacked) != 0 {
			t.Errorf("from %d: the game read %d of 10 messages, %d sent again, %d still waiting", start, got, again, len(a.unacked))
		}
	}
}

// Nothing is sent again while the game acknowledges, nor while it says nothing (it is loading).
func TestNothingSentAgainForNothing(t *testing.T) {
	a, now := NewAckOnly(7, 9), time.Now()
	for range 200 { // as in the join: many at once, acknowledged late and in one go
		a.Packet([]Msg{{Flags: 0x11, Data: LZLiteral([]byte{1})}})
	}
	if p, _ := a.Resend(now.Add(20 * time.Second)); p != nil {
		t.Error("sent again to a game that said nothing")
	}
	a.OnHostData(Heartbeat(9, 7, 1, 201))
	if len(a.unacked) != 0 {
		t.Errorf("%d still waiting after the game had them all", len(a.unacked))
	}
	for range 50 {
		a.OnHostData(Heartbeat(9, 7, 1, 201))
	}
	if p, _ := a.Resend(now.Add(40 * time.Second)); p != nil {
		t.Error("sent again what the game has")
	}
}
