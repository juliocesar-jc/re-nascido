package direct

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

func (w *world) side(t *testing.T, b *board, name string, host bool, n *vnat) Side {
	_, me, _ := ed25519.GenerateKey(nil)
	return Side{Name: name, Me: me, Board: func() (*DHT, error) { return b.client(t), nil },
		Link: func(ctx context.Context) (*Link, error) {
			l := w.link(t, host, n)
			l.Find(ctx, worldStun)
			return l, nil
		}}
}

// One code, five friends at the same time (one of them with the hard kind of router), one more who is refused, and one
// who comes after the server closed.
func TestParty(t *testing.T) {
	t.Parallel()
	w, b := newWorld(t), newBoard(t, 30)
	short := NewShort()
	at := func() *Meeting {
		m, err := OpenMeeting(short)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ready, over := make(chan bool), make(chan error, 1)
	var mu sync.Mutex
	in := map[string]*Link{}
	hs := w.side(t, b, "Ana", true, w.router("20.0.0.1", false))
	go func() {
		over <- at().Host(ctx, hs, func() { close(ready) }, func(r *Request) {
			if len(r.ID) != 64 {
				t.Error("no key for", r.Name)
			}
			go func() {
				if r.Name == "Mau" {
					r.Refuse()
					return
				}
				mu.Lock()
				in[r.Name] = r.Link
				mu.Unlock()
				if err := r.Accept(); err != nil {
					t.Error(err)
				}
			}()
		})
	}()
	select {
	case <-ready:
	case <-time.After(20 * time.Second):
		t.Fatal("no invitation")
	}
	var wg sync.WaitGroup
	for i, name := range []string{"B1", "B2", "B3", "B4", "B5", "Mau"} {
		wg.Go(func() {
			s := w.side(t, b, name, false, w.router(fmt.Sprintf("30.0.0.%d", i+1), i == 2))
			c, done := context.WithTimeout(context.Background(), 60*time.Second)
			defer done()
			began := time.Now()
			l, err := at().Join(c, s, func(*Link) error { return nil }, func(f Found, _ bool) {
				if f.Name != "Ana" || f.ID == "" {
					t.Error("who hosts:", f)
				}
			})
			if name == "Mau" {
				if !errors.Is(err, ErrRefused) {
					t.Error("refused, and heard:", err)
				}
				return
			}
			if err != nil {
				t.Error(name, err)
				return
			}
			t.Log(name, "in after", time.Since(began).Round(time.Second/10))
			mu.Lock()
			h := in[name]
			mu.Unlock()
			if h == nil || !met(h, 5*time.Second) || !l.Up() {
				t.Error(name, "is not really in")
			}
		})
	}
	wg.Wait()
	stop()
	if err := <-over; err != nil {
		t.Error(err)
	}
	mu.Lock()
	if len(in) != 5 {
		t.Error("in:", len(in))
	}
	for name, l := range in {
		if !l.Up() {
			t.Error(name, "fell when the invitations stopped")
		}
	}
	mu.Unlock()
	late := w.side(t, b, "Tarde", false, w.router("30.0.0.9", false))
	if _, err := at().Join(context.Background(), late, func(*Link) error { return nil }, func(Found, bool) {}); !errors.Is(err, ErrClosed) {
		t.Error("closed, and heard:", err)
	}
}

// A name somebody else signed, or a card moved to another place, proves nothing.
func TestCardProof(t *testing.T) {
	m, _ := OpenMeeting(NewShort())
	_, me, _ := ed25519.GenerateKey(nil)
	c := m.card(true, Side{Name: "Bia", Me: me}, "RNAX")
	if m.who(true, c) == "" {
		t.Fatal("the real one")
	}
	other, moved, open := c, c, c
	other.Name, moved.Code, open.Pass = "Ana", "RNAY", true
	for _, x := range []Card{other, moved, open, {Name: "Bia"}} {
		if m.who(true, x) != "" {
			t.Error("a false one was believed", x)
		}
	}
	if m.who(false, c) != "" || m.place(1).who(true, c) != "" {
		t.Error("believed somewhere else")
	}
	host, guest := [32]byte{1}, [32]byte{2}
	code := Code{Key: guest, Addrs: []netip.AddrPort{netip.MustParseAddrPort("30.0.0.1:9")}}
	b := m.writeAnswer(me, "Bia", host, bytes.Repeat([]byte{7}, sumLen), code)
	a, ok := m.readAnswer(b, host, guest)
	if !ok || a.id == "" || a.name != "Bia" || len(a.proof) != sumLen || a.code.String() != code.String() {
		t.Fatal(a, ok)
	}
	if a, _ := m.readAnswer(b, [32]byte{3}, guest); a.id != "" {
		t.Error("good for another host")
	}
	if a, _ := m.place(1).readAnswer(b, host, guest); a.id != "" {
		t.Error("good in another place")
	}
	if _, ok := m.readAnswer(b, host, host); ok {
		t.Error("the key of somebody else")
	}
	for n := range b {
		m.readAnswer(b[:n], host, guest)
	}
	longest := Code{Key: guest}
	for i := range maxAddrs {
		longest.Addrs = append(longest.Addrs, netip.AddrPortFrom(netip.MustParseAddr(fmt.Sprintf("2001:db8:aaaa:bbbb:cccc:dddd:eeee:%x", 0xfff0+i)), 65000))
	}
	b = m.writeAnswer(me, strings.Repeat("\U0001F600", 40), host, bytes.Repeat([]byte{7}, sumLen), longest)
	if _, ok := m.readAnswer(b, host, guest); !ok {
		t.Error("the longest one")
	}
	if j, _ := json.Marshal(Card{Code: longest.bare().String(), Box: append(make([]byte, 28), b...)}); len(j)+28 > maxNote {
		t.Error("does not fit in a note:", len(j))
	}
	if j, _ := json.Marshal(Card{For: longest.tag(), No: true, Box: append(make([]byte, 28), Verdict{Why: "banned", Reason: strings.Repeat("\"\U0001F600", 200), Until: 1 << 40}.text()...)}); len(j)+28 > maxNote {
		t.Error("the reason does not fit in a note:", len(j))
	}
}

// watch reads, as anybody with the code may, everything that is ever in the places of a meeting.
type watcher struct {
	mu   sync.Mutex
	text strings.Builder
}

func (w *watcher) watch(ctx context.Context, t *testing.T, b *board, m *Meeting) {
	d := b.client(t)
	defer d.Close()
	for ctx.Err() == nil {
		for n := range 4 {
			for _, host := range []bool{true, false} {
				if c, ok := m.place(n).Read(ctx, d, host, true); ok {
					j, _ := json.Marshal(c)
					code, _ := ReadCode(c.Code)
					w.mu.Lock()
					fmt.Fprintf(&w.text, "%s addresses:%v\n", j, code.Addrs)
					w.mu.Unlock()
				}
			}
		}
	}
}

// The note that somebody took the place is slow to land and the yes is fast: what the guest reads is the yes.
func TestNewestNoteWins(t *testing.T) {
	t.Parallel()
	w, b := newWorld(t), newBoard(t, 30)
	host := w.side(t, b, "Ana", true, w.router("43.0.0.1", false))
	m, _ := OpenMeeting(NewShort())
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ready := make(chan bool)
	var yes time.Time
	go m.Host(ctx, host, func() { close(ready) }, func(r *Request) {
		go func() {
			time.Sleep(100 * time.Millisecond)
			b.lag.Store(0)
			yes = time.Now()
			if err := r.Accept(); err != nil {
				t.Error(err)
			}
		}()
	})
	<-ready
	c, done := context.WithTimeout(ctx, 30*time.Second)
	defer done()
	l, err := m.Join(c, w.side(t, b, "Bia", false, w.router("43.0.0.2", false)), func(*Link) error { return nil }, func(_ Found, accepted bool) {
		if !accepted {
			b.lag.Store(800)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	time.Sleep(time.Until(yes.Add(2 * time.Second)))
	d := b.client(t)
	defer d.Close()
	if card, ok := m.place(0).Read(ctx, d, true, true); !ok || !card.Yes {
		t.Errorf("the last note there is %+v", card)
	}
}

// The places are used again, and what was left there before does not get in the way.
func TestPlacesAgain(t *testing.T) {
	defer func(n int, d time.Duration) { places, rest = n, d }(places, rest)
	places, rest = 2, 50*time.Millisecond
	w, b := newWorld(t), newBoard(t, 20)
	m, _ := OpenMeeting(NewShort())
	ctx, stop := context.WithCancel(context.Background())
	ready, over := make(chan bool), make(chan error, 1)
	go func() {
		over <- m.Host(ctx, w.side(t, b, "Ana", true, w.router("20.0.0.1", false)), func() { close(ready) }, func(r *Request) { r.Accept() })
	}()
	<-ready
	for i := range 5 {
		c, done := context.WithTimeout(ctx, 40*time.Second)
		if _, err := m.Join(c, w.side(t, b, "B", false, w.router(fmt.Sprintf("30.0.0.%d", i+1), false)), func(*Link) error { return nil }, func(Found, bool) {}); err != nil {
			t.Error(i, err)
		}
		done()
	}
	stop()
	if err := <-over; err != nil {
		t.Error(err)
	}
}

// With a password nobody learns where who hosts is before proving it, a proof serves once, and who is refused hears why.
func TestPassword(t *testing.T) {
	t.Parallel()
	w, b := newWorld(t), newBoard(t, 30)
	short := NewShort()
	m, _ := OpenMeeting(short)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ready, over := make(chan bool), make(chan error, 1)
	hs := w.side(t, b, "Ana", true, w.router("20.0.0.1", false))
	hs.Needs = func() bool { return true }
	sum := func(pass string, text []byte) []byte { h := sha256.Sum256(append([]byte(pass), text...)); return h[:] }
	var proofs [][]byte
	var mu sync.Mutex
	go func() {
		over <- m.Host(ctx, hs, func() { close(ready) }, func(r *Request) {
			mu.Lock()
			proofs = append(proofs, r.Proof)
			mu.Unlock()
			if !bytes.Equal(r.Proof, sum("certa", r.Text)) {
				r.Deny(Verdict{Why: "password", Wrong: true, Left: 4})
			} else if err := r.Accept(); err != nil {
				t.Error(err)
			}
		})
	}()
	<-ready
	seen := &watcher{}
	go seen.watch(ctx, t, b, m)
	join := func(name, pass, expect string) error {
		s := w.side(t, b, name, false, w.router("30.0.0."+name, false))
		if s.Expect = expect; pass != "" {
			s.Prove = func(who Found, text []byte) ([]byte, error) {
				if who.ID != hs.id() {
					t.Error("proved to", who)
				}
				return sum(pass, text), nil
			}
		}
		c, done := context.WithTimeout(context.Background(), 60*time.Second)
		defer done()
		l, err := m.Join(c, s, func(*Link) error { return nil }, func(Found, bool) {})
		if err == nil && !l.Up() {
			t.Error("not really in")
		}
		return err
	}
	if err := join("1", "", ""); !errors.Is(err, ErrPassword) {
		t.Error(err)
	}
	if err := join("1", "certa", strings.Repeat("ab", 32)); !errors.Is(err, ErrOther) {
		t.Error(err)
	}
	var no *Denied
	if err := join("1", "errada", ""); !errors.As(err, &no) || !errors.Is(err, ErrRefused) || !no.Wrong || no.Left != 4 || no.Why != "password" {
		t.Error(err, no)
	}
	seen.mu.Lock()
	early := seen.text.String()
	seen.mu.Unlock()
	if err := join("2", "certa", hs.id()); err != nil {
		t.Error(err)
	}
	if err := join("3", "certa", ""); err != nil {
		t.Error(err)
	}
	stop()
	<-over
	mu.Lock()
	if len(proofs) != 3 || bytes.Equal(proofs[1], proofs[2]) {
		t.Error("the same proof twice, or other people:", len(proofs))
	}
	mu.Unlock()
	seen.mu.Lock()
	all := seen.text.String()
	seen.mu.Unlock()
	if early == "" || strings.Contains(all, "addresses:[2") || strings.Contains(all, "addresses:[3") || !strings.Contains(all, `"p":true`) {
		t.Error("what anybody with the code reads:", all)
	}
	if strings.Contains(all, `"n":"2"`) || strings.Contains(all, `"n":"1"`) {
		t.Error("the names of who joined are there for anybody")
	}
}

// What an accepted friend with bad intentions could send does not stop this side.
func TestHostileFriend(t *testing.T) {
	t.Parallel()
	host, guest, _, join := pair(t, 0, 0, 0)
	tun := Serve(host, "127.0.0.1", freePort(t), freePort(t), "127.0.0.1")
	names := make(chan string, 9)
	tun.OnHello = func(n string) { names <- n }
	join()
	time.Sleep(100 * time.Millisecond)
	for i := range 3000 { // connections opened and dropped, faster than they can be answered
		id := []byte{byte(i >> 8), byte(i)}
		guest.SendPart(append([]byte{mOpen}, id...))
		guest.SendPart(append([]byte{mCut}, id...))
	}
	guest.SendPart(append([]byte{mHello}, "Bia"...))
	guest.SendPart(append([]byte{mHello}, "Ana"...))
	guest.write(append([]byte{kPart, 0, 0, 0, 0}, make([]byte, 60000)...))
	guest.write([]byte{kPart})
	guest.write([]byte{kAck, 1})
	guest.write([]byte{kPing, 1})
	if n := <-names; n != "Bia" {
		t.Error(n)
	}
	time.Sleep(300 * time.Millisecond)
	tun.mu.Lock()
	left, busy := len(tun.streams), tun.busy
	tun.mu.Unlock()
	if left > maxStreams || busy > 2*maxStreams || len(names) != 0 {
		t.Error("left:", left, busy, len(names))
	}
	guest.counter.Store(1<<64 - 3) // the counter that used to hang the other side for good
	for range 4 {
		guest.write([]byte{kPing, 0, 0, 0, 0, 0, 0, 0, 0})
	}
	guest.counter.Store(1 << 40)
	time.Sleep(silentAfter / 2)
	ok := make(chan bool)
	go func() { ok <- host.Up() }()
	select {
	case up := <-ok:
		if !up {
			t.Error("the link fell")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("hung")
	}
}

// Offer on a port in use says so and ends without breaking.
func TestPortInUse(t *testing.T) {
	udp := freePort(t)
	_, first, _, _ := pair(t, 0, 0, 0)
	if _, err := Offer(first, "127.0.0.1", freePort(t), udp); err != nil {
		t.Fatal(err)
	}
	_, second, _, _ := pair(t, 0, 0, 0)
	if _, err := Offer(second, "127.0.0.1", freePort(t), udp); err == nil {
		t.Fatal("took a port in use")
	}
	second.Close()
	time.Sleep(200 * time.Millisecond)
}

// The board may take an invitation and not show it afterwards. Who hosts notices, and puts it there again.
func TestInvitationLost(t *testing.T) {
	t.Parallel()
	w, b := newWorld(t), newBoard(t, 30)
	m, err := OpenMeeting(NewShort())
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ready := make(chan bool)
	go m.Host(ctx, w.side(t, b, "Ana", true, w.router("20.0.0.1", false)), func() { close(ready) }, func(r *Request) { go r.Accept() })
	<-ready
	for _, n := range b.nodes {
		n.mu.Lock()
		clear(n.notes)
		n.mu.Unlock()
	}
	c, done := context.WithTimeout(ctx, 40*time.Second)
	defer done()
	l, err := m.Join(c, w.side(t, b, "Bia", false, w.router("30.0.0.1", false)), func(*Link) error { return nil }, func(Found, bool) {})
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
}
