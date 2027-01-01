package direct

import (
	"encoding/binary"
	"net"
	"sync"
	"time"
)

// The reliable part carries the game's HTTP and WebSocket, which are small and rare next to its UDP. It is a plain
// sliding window: pieces are numbered, the receiver says which ones it has, and the missing ones go again.

const (
	partMax    = 1100 // bytes in a piece, so a packet fits in any network
	partWindow = 64   // pieces on the way
)

type piece struct {
	b     []byte
	at    time.Time
	tries int
	acked bool
}

type reliable struct {
	l    *Link
	mu   sync.Mutex
	free *sync.Cond
	base uint32 // oldest piece not yet confirmed
	out  []*piece
	srtt time.Duration

	in    sync.Mutex // delivery, one at a time and in order
	next  uint32
	early map[uint32][]byte
}

func newReliable(l *Link) *reliable {
	r := &reliable{l: l, early: map[uint32][]byte{}, srtt: 200 * time.Millisecond}
	r.free = sync.NewCond(&r.mu)
	return r
}

// took is how long the last ping was there and back. The pieces themselves cannot tell: one sent twice may be answering
// for the first time.
func (r *reliable) took(d time.Duration) {
	r.mu.Lock()
	r.srtt = (7*r.srtt + d) / 8
	r.mu.Unlock()
}

func (r *reliable) wake() { r.mu.Lock(); r.free.Broadcast(); r.mu.Unlock() }

func (r *reliable) ended() bool {
	select {
	case <-r.l.done:
		return true
	default:
		return false
	}
}

func (r *reliable) write(b []byte) error {
	r.mu.Lock()
	for len(r.out) >= partWindow && !r.ended() {
		r.free.Wait()
	}
	if r.ended() {
		r.mu.Unlock()
		return net.ErrClosed
	}
	p := &piece{b: append([]byte(nil), b...), at: time.Now(), tries: 1}
	n := r.base + uint32(len(r.out))
	r.out = append(r.out, p)
	r.mu.Unlock()
	r.put(n, p.b)
	return nil
}

func (r *reliable) put(n uint32, b []byte) {
	r.l.write(append(binary.BigEndian.AppendUint32([]byte{kPart}, n), b...))
}

// run sends again what was not confirmed in time.
func (r *reliable) run() {
	type again struct {
		n uint32
		b []byte
	}
	for r.l.wait(20 * time.Millisecond) {
		if !r.l.Up() {
			continue
		}
		var late []again
		now := time.Now()
		r.mu.Lock()
		limit := max(100*time.Millisecond, r.srtt*2)
		for i, p := range r.out {
			if !p.acked && now.Sub(p.at) > limit<<min(p.tries-1, 3) {
				p.at, p.tries = now, p.tries+1
				late = append(late, again{r.base + uint32(i), p.b})
			}
		}
		r.mu.Unlock()
		for _, a := range late {
			r.put(a.n, a.b)
		}
	}
}

// ack: every piece before next arrived, and so did the ones marked after it.
func (r *reliable) ack(b []byte) {
	if len(b) != 12 {
		return
	}
	next, more := binary.BigEndian.Uint32(b), binary.BigEndian.Uint64(b[4:])
	r.mu.Lock()
	defer r.mu.Unlock()
	if int32(next-r.base) < 0 || int(next-r.base) > len(r.out) { // old, or about pieces never sent
		return
	}
	for i, p := range r.out {
		n := r.base + uint32(i)
		if p.acked || int32(n-next) >= 0 && (n-next >= 64 || more&(1<<(n-next)) == 0) {
			continue
		}
		p.acked = true
	}
	for len(r.out) > 0 && r.out[0].acked {
		r.out = r.out[1:]
		r.base++
	}
	r.free.Broadcast()
}

func (r *reliable) part(b []byte) {
	if len(b) < 4 || len(b) > 4+partMax {
		return
	}
	n := binary.BigEndian.Uint32(b)
	r.in.Lock()
	defer r.in.Unlock()
	if d := int32(n - r.next); d >= 0 && d < partWindow {
		if _, had := r.early[n]; !had {
			r.early[n] = append([]byte(nil), b[4:]...)
		}
	}
	for {
		p, ok := r.early[r.next]
		if !ok {
			break
		}
		delete(r.early, r.next)
		r.next++
		if r.l.OnPart != nil {
			r.l.OnPart(p)
		}
	}
	var more uint64
	for k := range r.early {
		more |= 1 << (k - r.next)
	}
	r.l.write(binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint32([]byte{kAck}, r.next), more))
}
