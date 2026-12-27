package signaling

import (
	"testing"
	"time"
)

// A player must not be able to hang or fill the server with fragments that never complete.
func TestHostileFragments(t *testing.T) {
	try := func(name string, f func(w *WireSession) error) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- f(newWireSession(nil, nil, func([]byte) {})) }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s: accepted", name)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%s: server hangs", name)
		}
	}
	many := func(next func(i uint64) content) func(w *WireSession) error {
		return func(w *WireSession) error {
			for i := uint64(0); i < 100000; i++ {
				if _, err := w.acceptFragment(next(i)); err != nil {
					return err
				}
			}
			return nil
		}
	}
	try("gaps", many(func(i uint64) content { return content{t: 0x0D, desc: 0x1c, off: 10 + i*2, data: []byte{1}} }))
	try("channels", many(func(i uint64) content { return content{t: 0x0D, desc: (i + 5) << 4, off: 1, data: []byte{1}} }))
	try("empty", func(w *WireSession) error {
		_, err := w.acceptFragment(content{t: 0x0D, desc: 0x1c, off: 0})
		return err
	})
}

// A game that freezes while it loads must not be dropped, and one that is gone must be.
func TestPatience(t *testing.T) {
	sent := 0
	w := newWireSession(nil, nil, func([]byte) { sent++ })
	w.SendApp(1, 1, 0, []byte("x"), 0x1c)
	ago := func(first, last time.Duration) error {
		for _, it := range w.retained {
			it.first, it.last = time.Now().Add(-first), time.Now().Add(-last)
		}
		sent = 0
		return w.tick()
	}
	if err := ago(time.Second, retryAfter); err != nil || sent != 1 {
		t.Fatal("a fresh packet is sent again soon:", err, sent)
	}
	if err := ago(45*time.Second, time.Second); err != nil || sent != 0 {
		t.Fatal("an old one waits longer between tries:", err, sent)
	}
	if err := ago(45*time.Second, retryLater); err != nil || sent != 1 {
		t.Fatal("45 seconds without an answer is still a slow PC:", err, sent)
	}
	if ago(giveUpAfter+time.Second, retryLater) == nil {
		t.Fatal("kept a player who is gone")
	}
}

// A slow game that gives up before registering is not an attacker; anything else before registering is.
func TestGiveUpBeforeRegistering(t *testing.T) {
	w := newWireSession(nil, &Peer{Account: "a", Alloc: &Allocation{}}, func([]byte) {})
	w.srv = &Server{}
	if err := w.application(app{fam: 1, op: 2, qual: 1}); err != nil {
		t.Fatal(err)
	}
	if w.application(app{fam: 4, op: 1, qual: 0x10}) == nil {
		t.Fatal("took data from someone who never registered")
	}
}
