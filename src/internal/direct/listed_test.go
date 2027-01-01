package direct

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"renascido/internal/hub"
	"renascido/internal/listing"
)

// listed is a public server from the list to the link: the card, the door it leads to, and the hub that decides.
type listed struct {
	space listing.Space
	pass  string
	hub   *hub.Hub
	me    ed25519.PrivateKey
	links chan *Link
	worn  chan bool
}

func keyID(k ed25519.PrivateKey) string { return hex.EncodeToString(k.Public().(ed25519.PublicKey)) }

func openListed(t *testing.T, ctx context.Context, side Side, space listing.Space, entry listing.Entry, pass string) (*listed, listing.Card) {
	t.Helper()
	x := &listed{space: space, pass: pass, me: side.Me, links: make(chan *Link, 9), worn: make(chan bool, 9)}
	secret := hub.Secret(pass)
	var err error
	x.hub, err = hub.New(hub.Config{ID: keyID(side.Me), Me: hub.Profile{Name: "A"}, Settings: hub.Settings{Name: "Test", Public: true, Password: &secret, Confirm: entry == listing.Confirm}})
	if err != nil {
		t.Fatal(err)
	}
	card := listing.Card{Host: side.Me.Public().(ed25519.PublicKey), Name: "Test", HostName: "A", Players: 1, Max: 6, Entry: entry, Door: NewShort()}
	code, err := card.JoinCode(pass)
	if err != nil {
		t.Fatal(err)
	}
	m, err := OpenMeeting(code)
	if err != nil {
		t.Fatal(err)
	}
	side.Needs = func() bool { return pass != "" }
	side.Worn = func() { x.worn <- true }
	ready := make(chan bool)
	go m.Door(card.Host).Host(ctx, side, func() { close(ready) }, func(r *Request) {
		go func() {
			t.Log("somebody is at the door")
			for r.Link.wait(100 * time.Millisecond) {
				var p *hub.Proof
				if r.Proof != nil {
					p = &hub.Proof{Text: r.Text, Sum: r.Proof}
				}
				switch a := x.hub.Knock(r.ID, hub.Profile{Name: r.Name}, p); a.State {
				case hub.Waiting:
				case hub.Come:
					if err := r.Accept(); err != nil {
						t.Error(err)
					}
					x.links <- r.Link
					return
				default:
					r.Deny(Verdict{Why: a.State, Wrong: a.Wrong, Left: a.Left})
					return
				}
			}
		}()
	})
	select {
	case <-ready:
	case <-time.After(40 * time.Second):
		t.Fatal("the door is not there")
	}
	board, err := side.Board()
	if err != nil {
		t.Fatal(err)
	}
	seen, over := make(chan bool, 9), make(chan bool)
	go func() {
		defer close(over)
		defer board.Close()
		if err := listing.Announce(ctx, board, space, side.Me, func() listing.Card { return card }, nil, func(in bool) { seen <- in }); err != nil {
			t.Error(err)
		}
	}()
	t.Cleanup(func() { <-over })
	select {
	case <-seen:
	case <-time.After(time.Minute):
		t.Fatal("not in the list")
	}
	return x, card
}

// find reads the list as another launcher.
func (x *listed) find(t *testing.T, side Side) listing.Card {
	t.Helper()
	d, err := side.Board()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for range 5 {
		if l := listing.List(t.Context(), d, x.space, nil, nil); len(l.Cards) == 1 && d.Reached() {
			return l.Cards[0]
		}
	}
	t.Fatal("the server is not in the list")
	return listing.Card{}
}

func (x *listed) join(t *testing.T, side Side, pass string, news func(bool)) (*Link, error) {
	t.Helper()
	c := x.find(t, side)
	code, err := c.JoinCode(pass)
	if err != nil {
		t.Fatal(err)
	}
	m, err := OpenMeeting(code)
	if err != nil {
		t.Fatal(err)
	}
	if pass != "" {
		side.Prove = func(who Found, text []byte) ([]byte, error) {
			return hub.Prove(hub.PasswordKey(pass, who.ID), text), nil
		}
	}
	ctx, done := context.WithTimeout(t.Context(), 90*time.Second)
	defer done()
	began := time.Now()
	return m.Door(c.Host).Join(ctx, side, func(*Link) error { t.Logf("invitation after %.1f s", time.Since(began).Seconds()); return nil }, func(who Found, yes bool) {
		t.Logf("news %v after %.1f s", yes, time.Since(began).Seconds())
		if who.ID != keyID(x.me) {
			t.Error("another host:", who)
		}
		news(yes)
	})
}

// through sends a packet of the game from the guest to the host.
func through(t *testing.T, g, h *Link) {
	t.Helper()
	got := make(chan bool, 9)
	h.OnGame = func(uint16, []byte) { got <- true }
	<-h.Connected()
	for range 20 {
		g.SendGame(1, []byte("oi"))
		select {
		case <-got:
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Error("nothing gets through")
}

func threeKinds(t *testing.T, side func(name string, host bool) Side, space listing.Space) {
	for _, k := range []struct {
		name  string
		entry listing.Entry
		pass  string
	}{{"free", listing.Free, ""}, {"password", listing.Password, "abacaxi-9"}, {"confirm", listing.Confirm, ""}} {
		t.Run(k.name, func(t *testing.T) {
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			x, _ := openListed(t, ctx, side("A", true), space+listing.Space(" "+k.name), k.entry, k.pass)
			guest := side("B", false)
			began := time.Now()
			asked := make(chan bool, 9)
			if k.entry == listing.Password {
				old := findFor
				findFor = 5 * time.Second
				if _, err := x.join(t, side("C", false), "abacaxi-8", func(bool) { t.Error("found the door without the password") }); !errors.Is(err, ErrNoInvite) {
					t.Error("a wrong password:", err)
				}
				findFor = old
				began = time.Now()
			}
			if k.entry == listing.Confirm {
				go func() {
					<-asked
					time.Sleep(3 * time.Second)
					if len(x.links) != 0 {
						t.Error("a link before the yes")
					}
					for x.hub.Do(keyID(x.me), hub.Act{Do: hub.Accept, ID: keyID(guest.Me)}) != nil && t.Context().Err() == nil {
						time.Sleep(200 * time.Millisecond) // the request is still on the way
					}
				}()
			}
			l, err := x.join(t, guest, k.pass, func(yes bool) { asked <- yes })
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			through(t, l, <-x.links)
			t.Logf("from reading the list to the game: %.1f s", time.Since(began).Seconds())
		})
	}
}

func TestListed(t *testing.T) {
	w, b := newWorld(t), newBoard(t, 30)
	n := byte(0)
	threeKinds(t, func(name string, host bool) Side {
		n++
		return w.side(t, b, name, host, w.router(netip.AddrFrom4([4]byte{40, 0, 0, n}).String(), false))
	}, listing.Test)
}

// Somebody with the code of a door cannot change the invitation nor speak for who hosts. Rubbish in the boxes does not
// keep others out for long, and who hosts hears that it is time for another door.
func TestDoorVandal(t *testing.T) {
	w, b := newWorld(t), newBoard(t, 30)
	host := w.side(t, b, "A", true, w.router("41.0.0.1", false))
	code := NewShort()
	m, _ := OpenMeeting(code)
	door := m.Door(host.Me.Public().(ed25519.PublicKey))
	if err := door.Host(t.Context(), w.side(t, b, "X", true, nil), func() {}, nil); !errors.Is(err, ErrOther) {
		t.Error("somebody else hosts there:", err)
	}
	worn := make(chan bool, 9)
	host.Worn = func() { worn <- true }
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ready := make(chan bool)
	go door.Host(ctx, host, func() { close(ready) }, func(r *Request) { r.Accept() })
	<-ready

	bad := b.client(t)
	defer bad.Close()
	_, evil, _ := ed25519.GenerateKey(nil)
	false1 := m.card(true, Side{Name: "A", Me: evil}, Code{Host: true}.String())
	for i := range 4 { // where the invitation would be, if the code were enough, and with the salt of the real one
		at := door.place(i)
		at.Leave(ctx, bad, true, false1)
		at.leave(ctx, bad, evil, at.salt(), false1)
	}
	vandal, enough := context.WithCancel(ctx)
	go func() {
		for vandal.Err() == nil {
			for i := range doorBoxes {
				bad.Put(vandal, door.place(0).mail(i), []byte(strings.Repeat("x", 200)))
			}
		}
	}()
	select {
	case <-worn:
	case <-time.After(60 * time.Second):
		t.Error("who hosts did not notice")
	}
	enough()
	guest := w.side(t, b, "B", false, w.router("41.0.0.2", false))
	c, done := context.WithTimeout(ctx, 60*time.Second)
	defer done()
	l, err := door.Join(c, guest, func(*Link) error { return nil }, func(who Found, _ bool) {
		if who.ID != keyID(host.Me) {
			t.Error("the vandal's invitation was taken")
		}
	})
	if err != nil {
		t.Fatal("after the vandal:", err)
	}
	l.Close()
	if len(worn) != 0 {
		t.Error("told twice")
	}
}

// The places of a door run out: who hosts is told once.
func TestDoorRunsOut(t *testing.T) {
	defer func(n int, d time.Duration) { places, rest = n, d }(places, rest)
	places, rest = 2, 2*time.Second
	w, b := newWorld(t), newBoard(t, 20)
	host := w.side(t, b, "A", true, w.router("42.0.0.1", false))
	worn := make(chan bool, 9)
	host.Worn = func() { worn <- true }
	m, _ := OpenMeeting(NewShort())
	door := m.Door(host.Me.Public().(ed25519.PublicKey))
	ready := make(chan bool)
	go door.Host(t.Context(), host, func() { close(ready) }, func(r *Request) { r.Accept() })
	<-ready
	for i := range 3 {
		c, done := context.WithTimeout(t.Context(), 40*time.Second)
		if l, err := door.Join(c, w.side(t, b, "B", false, w.router(fmt.Sprintf("42.0.1.%d", i+1), false)), func(*Link) error { return nil }, func(Found, bool) {}); err != nil {
			t.Error(i, err)
		} else {
			l.Close()
		}
		done()
	}
	if len(worn) != 1 {
		t.Error("told", len(worn), "times")
	}
}

// The three kinds on the real board, between two launchers on this PC, in a list of its own that is never the public one.
// Off unless RENASCIDO_REAL_DHT is set.
func TestListedReal(t *testing.T) {
	if os.Getenv("RENASCIDO_REAL_DHT") == "" {
		t.Skip("RENASCIDO_REAL_DHT is not set")
	}
	threeKinds(t, func(name string, host bool) Side {
		_, me, _ := ed25519.GenerateKey(nil)
		return Side{Name: name, Me: me, Board: func() (*DHT, error) { return NewDHT(Bootstrap) }, Link: func(ctx context.Context) (*Link, error) {
			l, err := New(Options{Host: host})
			if err == nil {
				l.Find(ctx, Servers)
			}
			return l, err
		}}
	}, listing.Space(fmt.Sprint("test ", rand.Uint64())))
}
