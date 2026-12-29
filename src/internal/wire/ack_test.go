package wire

import "testing"

// A lost message must stay unacknowledged until it arrives: the game only sends again what was not acknowledged.
func TestAckStopsAtAGap(t *testing.T) {
	msgs := func(n int) (m []Msg) {
		for range n {
			m = append(m, Msg{Flags: 1, Data: []byte{0xc0}})
		}
		return m
	}
	a, d := NewAckOnly(7, 9), NewStreamDecoder()
	got := 0
	for i, x := range []struct {
		rel  byte
		n    int
		ack  byte
		read int // messages the decoder has handed over so far
	}{
		{1, 3, 3, 3},
		{7, 2, 3, 3}, // 4, 5 and 6 were lost
		{9, 1, 3, 3}, // and more keeps coming
		{4, 1, 4, 4}, // sent again, one by one
		{2, 2, 4, 4}, // an old one repeated
		{5, 2, 9, 9}, // the gap is filled
		{5, 2, 9, 9}, // repeated
	} {
		p := DataPacket(9, 7, uint32(i+1), x.rel, 0, msgs(x.n))
		a.OnHostData(p)
		got += len(d.Feed(p))
		if a.Ack != x.ack || got != x.read {
			t.Errorf("packet %d: ack %d, want %d; %d read, want %d", i+1, a.Ack, x.ack, got, x.read)
		}
	}
	// the number goes round after 255
	a = NewAckOnly(7, 9)
	for i, r := range []byte{250, 252, 0, 251, 253, 254, 255} {
		a.OnHostData(DataPacket(9, 7, uint32(i+1), r, 0, msgs(1)))
	}
	if a.Ack != 0 {
		t.Errorf("ack %d after going round, want 0", a.Ack)
	}
}
