package panel

import (
	"crypto/ed25519"
	"encoding/hex"
	"net/netip"
	"testing"
	"time"

	"renascido/internal/direct"
	"renascido/internal/hub"
)

// ghosts leaves requests at the door of a server with nobody behind them.
type ghosts struct {
	t     *testing.T
	h     *hosting
	came  func(*direct.Request)
	links []*direct.Link
	gone  chan struct{} // closed when they stop waiting
}

func haunt(t *testing.T, c *corner, p *Panel) *ghosts {
	c.mu.Lock()
	defer c.mu.Unlock()
	return &ghosts{t: t, h: p.hosting(), came: c.open[len(c.open)-1].came, gone: make(chan struct{})}
}

// ask returns the key of the ghost. There is an address where nobody answers in it.
func (g *ghosts) ask(key ed25519.PrivateKey) (id string) {
	g.t.Helper()
	if key == nil {
		_, key, _ = ed25519.GenerateKey(nil)
	}
	l, err := g.h.p.newLink(g.h.ctx, true)
	if err != nil {
		g.t.Fatal(err)
	}
	far, _ := direct.New(direct.Options{})
	c, _ := far.Code()
	far.Close()
	c.Addrs = []netip.AddrPort{netip.MustParseAddrPort("192.0.2.9:9")}
	id = hex.EncodeToString(key.Public().(ed25519.PublicKey))
	g.links = append(g.links, l)
	r := direct.NewRequest("ghost", id, l, c, nil, nil, func(bool, direct.Verdict) {})
	r.Gone = g.gone
	g.came(r)
	return id
}

func (g *ghosts) open() (n int) {
	for _, l := range g.links {
		if !ended(l) {
			n++
		}
	}
	return n
}

// Requests with nobody behind them wait for their turn, and do not take the places of the others: who is a friend comes
// in at once, and who is not when the ghosts ahead run out of time.
func TestGhostsDoNotCloseTheServer(t *testing.T) {
	c := together(t)
	old := linkSoon
	linkSoon = 4 * time.Second
	t.Cleanup(func() { linkSoon = old })
	ana, bia, caio := player(t, "Ana"), player(t, "Bia"), player(t, "Caio")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true}}); err != nil {
		t.Fatal(err)
	}
	code := string(ana.until(t, "the code", ready).Code)
	ana.Befriend(bia.key().ID(), "Bia")
	g := haunt(t, c, ana)
	for range 20 {
		g.ask(nil)
	}
	time.Sleep(500 * time.Millisecond)
	h := ana.hosting()
	h.mu.Lock()
	links, pending := len(h.links), len(h.pending)
	h.mu.Unlock()
	if links > maxMaking || pending > maxPending-keptPending || g.open() > maxPending-keptPending {
		t.Error("links", links, "pending", pending, "open", g.open())
	}
	began := time.Now()
	bia.goTo(t, "127.0.0.21", Join{Where: code})
	bia.until(t, "a friend in", in)
	t.Log("a friend after", time.Since(began))
	if d := time.Since(began); d > 3500*time.Millisecond {
		t.Error("a friend waited", d)
	}
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(200 * time.Millisecond) { // the last of them are in line
		h.mu.Lock()
		n := len(h.pending)
		h.mu.Unlock()
		if n < maxPending-keptPending {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the line does not move")
		}
	}
	caio.goTo(t, "127.0.0.22", Join{Where: code})
	caio.until(t, "a stranger in", in)
}

// Who waits for a yes and leaves is not asked about any more.
func TestGhostsLeave(t *testing.T) {
	c := together(t)
	ana := player(t, "Ana")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true, Confirm: true}}); err != nil {
		t.Fatal(err)
	}
	ana.until(t, "the code", ready)
	g := haunt(t, c, ana)
	for range 5 {
		g.ask(nil)
	}
	ana.until(t, "five ask", func(st FriendsState) bool { return len(st.View.Asking) == 5 })
	close(g.gone)
	ana.until(t, "nobody asks", func(st FriendsState) bool { return len(st.View.Asking) == 0 })
	if g.open() != 0 {
		t.Error("still open:", g.open())
	}
}

// However often one person asks, there is one request. A yes is for this server only.
func TestOneRequestEach(t *testing.T) {
	c := together(t)
	ana := player(t, "Ana")
	set := hub.Settings{Name: "Sala", Public: true, Confirm: true}
	if err := ana.OpenServer(ServerOptions{Settings: set}); err != nil {
		t.Fatal(err)
	}
	ana.until(t, "the code", ready)
	g := haunt(t, c, ana)
	_, key, _ := ed25519.GenerateKey(nil)
	id := ""
	for range 30 {
		id = g.ask(key)
	}
	ana.until(t, "one request", func(st FriendsState) bool { return len(st.View.Asking) == 1 })
	for end := time.Now().Add(5 * time.Second); g.open() != 1; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("still open:", g.open())
		}
	}
	if err := ana.Act(hub.Act{Do: hub.Accept, ID: id}); err != nil {
		t.Fatal(err)
	}
	if x := ana.roster.person(id, ""); x.Friend || x.Met || ana.hosting().heirs.trusts(id) {
		t.Error("a yes made a friend, or somebody who may host:", x)
	}
	if err := ana.OpenServer(ServerOptions{Settings: set}); err != nil { // another night
		t.Fatal(err)
	}
	if a := ana.hosting().hub.Join(id, hub.Profile{Name: "x"}, "127.77.0.50", ""); a.State != hub.Waiting {
		t.Errorf("%+v", a)
	}
}

// Somebody made the code useless: there is another by itself, and it says so.
func TestBlockedCode(t *testing.T) {
	c := together(t)
	ana, bia := player(t, "Ana"), player(t, "Bia")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true}}); err != nil {
		t.Fatal(err)
	}
	old := ana.until(t, "the code", ready).Code
	c.mu.Lock()
	spoiled := c.open[len(c.open)-1].host.Spoiled
	c.mu.Unlock()
	spoiled()
	st := ana.until(t, "another code", func(st FriendsState) bool { return ready(st) && st.Code != old })
	if st.CodeBlocked.IsZero() {
		t.Error("it does not say why")
	}
	bia.goTo(t, "127.0.0.21", Join{Where: string(st.Code)})
	bia.until(t, "Bia in", in)
	if err := ana.NewCode(); err != nil {
		t.Fatal(err)
	}
	if !ana.Friends().CodeBlocked.IsZero() {
		t.Error("still says it")
	}
}
