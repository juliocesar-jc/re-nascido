package direct

import (
	"context"
	"errors"
	"testing"
	"time"
)

func (l *Link) mustCode() string { c, _ := l.Code(); return c.bare().String() }

// Who joins hears why it did not work: without anybody on the board it is not the code that is wrong, and with two routers of
// the hard kind it is known that to try again does not help, and sooner.
func TestNoWay(t *testing.T) {
	w := newWorld(t)
	join := func(b *board, m *Meeting, hard bool, ip string) (time.Duration, error) {
		ctx, done := context.WithTimeout(context.Background(), 2*time.Minute)
		defer done()
		began := time.Now()
		l, err := m.Join(ctx, w.side(t, b, "Bia", false, w.router(ip, hard)), func(*Link) error { return nil }, func(Found, bool) {})
		if l != nil {
			l.Close()
		}
		return time.Since(began), err
	}
	t.Run("silent board", func(t *testing.T) {
		t.Parallel()
		b := newBoard(t, 20)
		for _, x := range b.nodes {
			x.sock.Close()
		}
		m, _ := OpenMeeting(NewShort())
		if took, err := join(b, m, false, "30.0.0.1"); !errors.Is(err, ErrBoard) || took > 15*time.Second {
			t.Error(took, err)
		}
	})
	t.Run("host turned off", func(t *testing.T) {
		old := seenFor
		seenFor = 10 * time.Second
		t.Cleanup(func() { seenFor = old })
		b := newBoard(t, 20)
		short := NewShort()
		at, _ := OpenMeeting(short)
		n := at.place(0)
		d := b.client(t)
		defer d.Close()
		s := w.side(t, b, "Ana", true, nil)
		if err := n.Leave(context.Background(), d, true, n.card(true, s, w.link(t, true, w.router("20.0.0.9", false)).mustCode())); err != nil {
			t.Fatal(err)
		}
		if took, err := join(b, at, false, "30.0.0.3"); !errors.Is(err, ErrAway) || took > 40*time.Second {
			t.Error(took, err)
		}
	})
	t.Run("both hard", func(t *testing.T) {
		t.Parallel()
		b := newBoard(t, 20)
		short := NewShort()
		m, _ := OpenMeeting(short)
		ctx, stop := context.WithCancel(context.Background())
		defer stop()
		ready, asked := make(chan bool), make(chan *Request, 1)
		go m.Host(ctx, w.side(t, b, "Ana", true, w.router("20.0.0.1", true)), func() { close(ready) }, func(r *Request) { asked <- r; r.Accept() })
		<-ready
		took, err := join(b, m, true, "30.0.0.2")
		if !errors.Is(err, ErrBothHard) || !errors.Is(err, ErrNoWay) || took > 45*time.Second {
			t.Error(took, err)
		}
		if r := <-asked; !r.Link.BothHard() {
			t.Error("who hosts does not know")
		}
	})
}
