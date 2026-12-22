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
