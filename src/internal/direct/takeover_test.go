package direct_test

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"renascido/internal/direct"
	"renascido/internal/takeover"
)

// quick is Usual for a board that answers at once.
var quick = takeover.Timing{Look: time.Second, Patience: 6 * time.Second, Find: 10 * time.Second, Turn: 20 * time.Second, Hold: 25 * time.Second,
	Few: 60 * time.Second, End: 100 * time.Second, Keep: 2 * time.Minute}

// someone is a launcher in the made up internet. It follows its group from host to host until the test ends.
type someone struct {
	*direct.TestPC
	*takeover.Person
	id   string
	tag  string
	stop context.CancelFunc

	mu     sync.Mutex
	on     string // who hosts, for them
	why    takeover.Why
	did    []takeover.Do
	group  *takeover.Group
	guest  *takeover.Guest
	sought map[string]bool // whom it looked for
	pings  atomic.Int32    // packets of the game that got here
}

type signer struct{ ed25519.PrivateKey }

func (k signer) ID() string              { return hex.EncodeToString(k.Public().(ed25519.PublicKey)) }
func (k signer) Sign(text []byte) []byte { return ed25519.Sign(k.PrivateKey, text) }

// crowd is H, who hosts, and the others on direct links with it.
type crowd struct {
	t     *testing.T
	world *direct.TestWorld
	all   map[string]*someone
	names map[string]string
}

// gather makes people: a name in lower case has the hard kind of router.
func gather(t *testing.T, names string) *crowd {
	if testing.Short() {
		t.Skip("it takes a minute")
	}
	c := &crowd{t: t, world: direct.NewTestWorld(t), all: map[string]*someone{}, names: map[string]string{}}
	for i, r := range names {
		n := strings.ToUpper(string(r))
		s := &someone{TestPC: c.world.PC(n, fmt.Sprintf("30.0.0.%d", i+1), n != string(r)), tag: n, sought: map[string]bool{}}
		s.Person = &takeover.Person{Me: signer{s.TestPC.Me}, Net: func() takeover.Net { return takeover.Net{Hard: n != string(r)} }, Side: s.TestPC.Side, Online: s.TestPC.Online, Timing: quick,
			Say: func(d takeover.Do, id string) {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.did = append(s.did, d); id != "" {
					s.sought[c.names[id]] = true
				}
			},
			Prepare: func(l *direct.Link, _ bool, _ string) error {
				l.OnGame = func(uint16, []byte) { s.pings.Add(1) }
				return nil
			}}
		if err := s.Ready(); err != nil {
			t.Fatal(err)
		}
		s.id = s.ID()
		c.all[n], c.names[s.id] = s, n
	}
	h := c.all["H"]
	h.group, h.on = h.NewGroup(), "H"
	return c
}

func (s *someone) name() string { return s.tag }

// now is the side of the group this PC is on.
func (s *someone) now() (*takeover.Group, *takeover.Guest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.group, s.guest
}

// link joins a guest to H.
func (c *crowd) link(s *someone) {
	h := c.all["H"]
	hl, err1 := h.TestPC.Link(true)
	gl, err2 := s.TestPC.Link(false)
	if err1 != nil || err2 != nil {
		c.t.Fatal(err1, err2)
	}
	hw, gw := takeover.Wire(hl), takeover.Wire(gl)
	hc, _ := hl.Code()
	gc, _ := gl.Code()
	if gl.Connect(hc) != nil || hl.Connect(gc) != nil {
		c.t.Fatal("no link")
	}
	h.group.Add(s.id, hw)
	s.guest, s.on = s.Join(h.id, gw), "H"
}

// follow runs each launcher's loop.
func (c *crowd) follow() {
	for _, s := range c.all {
		if s.group == nil && s.guest == nil {
			continue
		}
		ctx, stop := context.WithCancel(context.Background())
		s.stop = stop
		c.t.Cleanup(stop)
		go func() {
			for {
				var r takeover.Result
				if s.group != nil {
					r = s.group.Watch(ctx)
				} else {
					r = s.guest.Watch(ctx)
				}
				s.mu.Lock()
				s.why, s.group, s.guest = r.Why, r.Group, r.Guest
				switch r.Why {
				case takeover.TookOver:
					s.on = s.name()
				case takeover.Moved:
					s.on = c.names[r.Guest.Plan().Host]
				default:
					s.on = ""
					s.mu.Unlock()
					return
				}
				s.mu.Unlock()
			}
		}()
	}
}

// crash takes a PC away for good.
func (c *crowd) crash(n string) { c.all[n].Cut(); c.all[n].stop() }

// where is what everybody thinks, like "H:H A:H".
func (c *crowd) where(names string) string {
	var r []string
	for _, n := range strings.Split(names, "") {
		s := c.all[n]
		s.mu.Lock()
		r = append(r, n+":"+s.on)
		s.mu.Unlock()
	}
	return strings.Join(r, " ")
}

func (c *crowd) until(limit time.Duration, what string, ok func() bool) time.Duration {
	c.t.Helper()
	began := time.Now()
	for !ok() {
		if time.Since(began) > limit {
			for n, s := range c.all {
				s.mu.Lock()
				c.t.Log(n, "on", s.on, "why", s.why, "did", s.did)
				s.mu.Unlock()
			}
			c.t.Fatal("not in time: ", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return time.Since(began)
}

func (c *crowd) landed(limit time.Duration, names, on string) {
	c.t.Helper()
	want := ""
	for _, n := range strings.Split(names, "") {
		want += " " + n + ":" + on
	}
	took := c.until(limit, want, func() bool { return c.where(names) == want[1:] })
	c.t.Log(want[1:], "after", took.Round(time.Second/10))
}

// ready waits for everyone to have a plan with n people.
func (c *crowd) ready(names string, n int) {
	c.t.Helper()
	c.until(40*time.Second, "the plan", func() bool {
		for _, x := range strings.Split(names, "") {
			s := c.all[x]
			h, g := s.now()
			if g != nil && (g.Plan() == nil || len(g.Plan().Members) != n) || h != nil && len(h.Plan().Members) != n {
				return false
			}
		}
		return true
	})
}

// played tells whether packets of the game go both ways between everyone and who hosts now.
func (c *crowd) played(names, on string) {
	c.t.Helper()
	h := c.all[on]
	for _, n := range strings.Split(names, "") {
		s := c.all[n]
		if s == h {
			continue
		}
		was := h.pings.Load()
		c.until(5*time.Second, n+" plays on "+on, func() bool { _, g := s.now(); g.Line().SendGame(1, []byte("oi")); return h.pings.Load() > was })
	}
}

// H crashes. One of the others has the hard kind of router, one came by the network of the house, one was sent out a
// moment before and still has the old plan. Then the new host crashes too.
func TestTakeover(t *testing.T) {
	t.Parallel()
	c := gather(t, "HABCdEK")
	h, e, k := c.all["H"], c.all["E"], c.all["K"]
	for _, n := range []string{"A", "B", "C", "D", "K"} {
		c.link(c.all[n])
	}
	var there atomic.Bool
	there.Store(true)
	if err := h.group.Met(e.id, e.Hello(), there.Load); err != nil {
		t.Fatal(err)
	}
	e.guest, e.on = e.JoinNear(h.id, there.Load), "H"
	h.group.Heir(c.all["A"].id)
	h.group.Rules(json.RawMessage(`{"bots":3}`))
	c.until(30*time.Second, "everyone", func() bool { return len(h.group.Plan().Members) == 7 })
	c.until(10*time.Second, "K's plan", func() bool { p := k.guest.Plan(); return p != nil && len(p.Members) == 7 })
	old := h.group.Sealed()
	hosted, follows := h.group, e.guest
	c.follow()
	hosted.SendOut(k.id)
	c.ready("HABCD", 6)
	if err := follows.Take(hosted.Sealed()); err != nil {
		t.Fatal(err)
	}
	c.until(5*time.Second, "K out", func() bool { k.mu.Lock(); defer k.mu.Unlock(); return k.why == takeover.SentOut })

	c.crash("H")
	there.Store(false)
	bad := k.JoinNear(h.id, func() bool { return false }) // a launcher that does not take no for an answer
	if err := bad.Take(old); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	in := make(chan takeover.Result, 1)
	go func() { in <- bad.Watch(ctx) }()

	c.landed(60*time.Second, "ABCDE", "A")
	c.ready("ABCDE", 5)
	g, _ := c.all["A"].now()
	a := g.Plan()
	if string(a.Rules) != `{"bots":3}` || a.Term != 2 || len(a.Out) != 1 || !a.Barred(k.id) {
		t.Error("what was carried over:", string(a.Rules), a.Term, a.Out)
	}
	c.played("BCDE", "A")
	for _, n := range []string{"B", "C", "D", "E"} { // each gave its address to A alone
		s := c.all[n]
		s.mu.Lock()
		if len(s.sought) != 1 || !s.sought["A"] {
			t.Error(n, "looked for", s.sought)
		}
		s.mu.Unlock()
	}

	c.crash("A")
	next := c.names[a.Next[0]]
	c.until(60*time.Second, "the next host", func() bool { return strings.Count(c.where("BCDE"), ":"+c.names[a.Next[0]]) == 4 })
	c.ready("BCDE", 4)
	c.played("BCDE", next)
	select {
	case r := <-in:
		t.Error("who was sent out got somewhere:", r.Why)
	default:
	}
}

// The first two go together with H, and nobody says a word.
func TestTakeoverSuccessorsGone(t *testing.T) {
	t.Parallel()
	c := gather(t, "HABCDE")
	for _, n := range strings.Split("ABCDE", "") {
		c.link(c.all[n])
	}
	c.ready("HABCDE", 6)
	next := c.all["H"].group.Plan().Next
	c.follow()
	left := "ABCDE"
	for _, id := range next[:2] {
		left = strings.Replace(left, c.names[id], "", 1)
		defer c.crash(c.names[id])
		c.all[c.names[id]].Cut()
	}
	c.crash("H")
	c.landed(100*time.Second, left, c.names[next[2]])
	c.played(left, c.names[next[2]])
}

// H's internet is out for a moment: nobody moves. Then for longer: the others go on, and H finds them when it is back.
func TestTakeoverHostComesBack(t *testing.T) {
	t.Parallel()
	c := gather(t, "HABCDE")
	for _, n := range strings.Split("ABCDE", "") {
		c.link(c.all[n])
	}
	c.ready("HABCDE", 6)
	h := c.all["H"]
	hosted := h.group
	c.follow()
	h.Cut()
	time.Sleep(8 * time.Second)
	h.Back()
	time.Sleep(6 * time.Second)
	if got := c.where("HABCDE"); strings.Count(got, ":H") != 6 {
		t.Fatal("somebody left:", got)
	}
	first := c.names[hosted.Plan().Next[0]]
	h.Cut()
	c.until(60*time.Second, "the others", func() bool { return strings.Count(c.where("ABCDE"), ":"+first) == 5 })
	h.Back()
	c.landed(60*time.Second, "HABCDE", first)
	c.ready("HABCDE", 6)
	c.played("H", first)
}

// A server closed on purpose ends the group; a host who leaves hands it over at once.
func TestTakeoverGoodbye(t *testing.T) {
	t.Parallel()
	for _, on := range []bool{false, true} {
		t.Run(fmt.Sprint(on), func(t *testing.T) {
			t.Parallel()
			c := gather(t, "HABCDE")
			for _, n := range strings.Split("ABCDE", "") {
				c.link(c.all[n])
			}
			c.ready("HABCDE", 6)
			first := c.names[c.all["H"].group.Plan().Next[0]]
			h := c.all["H"]
			hosted := h.group
			c.follow()
			h.stop()
			hosted.Close(on)
			if on {
				c.landed(40*time.Second, "ABCDE", first)
				return
			}
			c.landed(3*time.Second, "ABCDE", "")
			for _, n := range strings.Split("ABCDE", "") {
				s := c.all[n]
				s.mu.Lock()
				w := s.why
				s.mu.Unlock()
				if w != takeover.Ended {
					t.Error(n, w)
				}
			}
		})
	}
}

// H is back for one person when the others went on with another host already: that one follows them, and does not stay
// behind with H.
func TestTakeoverLateReturn(t *testing.T) {
	t.Parallel()
	c := gather(t, "HABK")
	h, k := c.all["H"], c.all["K"]
	k.May = func() bool { return false }
	c.link(c.all["A"])
	c.link(c.all["B"])
	var there atomic.Bool
	there.Store(true)
	if err := h.group.Met(k.id, k.Hello(), there.Load); err != nil {
		t.Fatal(err)
	}
	k.guest, k.on = k.JoinNear(h.id, there.Load), "H"
	c.until(30*time.Second, "everyone", func() bool { return len(h.group.Plan().Members) == 4 })
	if err := k.guest.Take(h.group.Sealed()); err != nil {
		t.Fatal(err)
	}
	c.ready("HABK", 4)
	k.Timing.Patience += 6 * time.Second // K begins to look when the others are done
	k.Timing.Look = k.Timing.Patience
	c.follow()
	h.Cut()
	there.Store(false)
	c.until(60*time.Second, "K looks", func() bool { k.mu.Lock(); defer k.mu.Unlock(); return len(k.sought) > 0 })
	c.until(60*time.Second, "the others", func() bool { w := c.where("AB"); return w == "A:A B:A" || w == "A:B B:B" })
	on := c.where("A")[2:]
	if got := c.where("K"); got != "K:H" {
		t.Skip("K was faster this time:", got)
	}
	there.Store(true)
	c.landed(40*time.Second, "ABK", on)
	c.played("ABK", on)
}
