package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"renascido/internal/direct"
	"renascido/internal/door"
	"renascido/internal/hub"
	"renascido/internal/hub/hubhttp"
)

// The requests of a code that ended leave room for those of the next one, and a newer request of the same person stays.
func TestPendingEnds(t *testing.T) {
	h := (&Panel{}).newHosting(t.Context(), func() {}, nil)
	all := map[string]*waiting{}
	for i := range maxPending - keptPending {
		id := fmt.Sprint(i)
		if all[id] = h.pend(id, false, func(error) {}); all[id] == nil {
			t.Fatal("full")
		}
	}
	newer := h.pend("0", false, func(error) {})
	for id, x := range all {
		h.unpend(id, x)
	}
	if len(h.pending) != 1 || newer == nil || h.pending["0"] != newer {
		t.Error(len(h.pending), "left")
	}
}

// A list that cannot be read is put aside, never written over.
func TestBrokenRoster(t *testing.T) {
	f := filepath.Join(t.TempDir(), "amigos.json")
	for i, bad := range []string{string(make([]byte, 400)), `{"people":[`} { // what a power cut may leave
		os.WriteFile(f, []byte(bad), 0o600)
		r := &roster{}
		r.open(f, []Friend{{IP: "26.1.2.3", Name: "Leon"}})
		aside := f + ".broken"
		if i > 0 {
			aside += fmt.Sprint("-", i+1)
		}
		if b, _ := os.ReadFile(aside); string(b) != bad {
			t.Errorf("%d: %q", i, b)
		}
		r.change(door.NewKey().ID(), "Bia", nil, nil)
		if b, _ := os.ReadFile(f); !json.Valid(b) {
			t.Errorf("%d: %q", i, b)
		}
	}
	// there, but not readable
	r, dir := &roster{}, t.TempDir()
	r.open(dir, nil)
	r.change(door.NewKey().ID(), "Bia", nil, nil)
	if all, _ := filepath.Glob(dir + "*"); len(all) != 1 {
		t.Error(all)
	}
}

// Two changes at once are both kept.
func TestEditKeepsBoth(t *testing.T) {
	p := player(t, "Ana")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 5 {
				if _, err := p.edit(func(s *Settings) { s.MatchMin++ }); err != nil {
					t.Error(err)
				}
			}
		})
	}
	before := p.load().MatchMin
	wg.Wait()
	if s := p.load(); s.MatchMin < 20 || s.MatchMin > 20+before || s.PlayerName != "Ana" {
		t.Error(before, s.MatchMin, s.PlayerName)
	}
}

// Settings read before a choice of the pages of friends do not undo it, and neither does the panel over the game.
func TestPutKeepsTheNewest(t *testing.T) {
	p := player(t, "Ana")
	old := p.load()
	f := p.FriendSettings()
	f.Color, f.Server.Name = 3, "Noite"
	if err := p.SaveFriendSettings(f); err != nil {
		t.Fatal(err)
	}
	old.MatchMin = 7
	if err := p.put(old); err != nil {
		t.Fatal(err)
	}
	c := p.FriendSettings().Chat.overlay()
	c.Size = 2
	if err := p.saveOverlay(c, true); err != nil {
		t.Fatal(err)
	}
	if e := p.Do("save", map[string]any{"mode": "host", "match_min": 9})["error"]; e != nil {
		t.Fatal(e)
	}
	if s := p.load(); s.MatchMin != 9 || s.Together.Color != 3 || s.Together.Server.Name != "Noite" || s.Together.Chat.Size != 2 || !s.OverlayQuiet {
		t.Errorf("%+v", s)
	}
}

func member(st FriendsState, id string) (m hub.Someone) {
	if st.View != nil {
		for _, x := range st.View.Members {
			if x.ID == id {
				return x
			}
		}
	}
	return
}

// Who leaves stays out, whatever the launcher was asking at that moment, and comes back with nothing of the visit before.
func TestLeaveAndBack(t *testing.T) {
	together(t)
	ana, bia := player(t, "Ana"), player(t, "Bia")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true}}); err != nil {
		t.Fatal(err)
	}
	code, me := string(ana.until(t, "the code", ready).Code), bia.key().ID()
	bia.goTo(t, "127.0.0.21", Join{Where: code})
	bia.until(t, "in", in)
	gameOpen.Store(true)
	ana.until(t, "playing", func(st FriendsState) bool { return member(st, me).Playing })
	h := ana.hosting()
	bia.LeaveServer()
	gameOpen.Store(false)
	for range 10 {
		if len(h.hub.Addresses()) != 0 {
			t.Fatal("left, and still inside")
		}
		time.Sleep(50 * time.Millisecond)
	}
	bia.goTo(t, "127.0.0.21", Join{Where: code})
	bia.until(t, "in again", in)
	ana.until(t, "not playing", func(st FriendsState) bool { m := member(st, me); return m.ID != "" && !m.Playing })
}

// The last thing said about a player is the newest, however many are in the air.
func TestPresentNewest(t *testing.T) {
	together(t)
	ana := player(t, "Ana")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true}}); err != nil {
		t.Fatal(err)
	}
	for i := range 8 {
		f := ana.FriendSettings()
		f.Color = i % hub.Colors
		if err := ana.SaveFriendSettings(f); err != nil {
			t.Fatal(err)
		}
	}
	want := ana.FriendSettings().Color
	ana.until(t, "the last color", func(st FriendsState) bool { return member(st, ana.key().ID()).Color == want })
	time.Sleep(300 * time.Millisecond)
	if c := member(ana.Friends(), ana.key().ID()).Color; c != want {
		t.Error(c, want)
	}
}

// Who waits for a yes and becomes a friend does not need it any more.
func TestBefriendWhoWaits(t *testing.T) {
	together(t)
	ana := player(t, "Ana")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true, Confirm: true}}); err != nil {
		t.Fatal(err)
	}
	h, id := ana.hosting().hub, door.NewKey().ID()
	if a := h.Join(id, hub.Profile{Name: "Bia"}, "127.77.0.50", ""); a.State != hub.Waiting {
		t.Fatalf("%+v", a)
	}
	if err := ana.Befriend(id, "Bia"); err != nil || !h.Inside("127.77.0.50") {
		t.Error("still waiting", err)
	}
}

// A ban is also for who already had a yes, and was in line for a link.
func TestBannedInLine(t *testing.T) {
	together(t)
	ana := player(t, "Ana")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true}}); err != nil {
		t.Fatal(err)
	}
	h, r := ana.hosting(), lostRequest(t)
	for range maxMaking {
		h.making <- struct{}{}
	}
	said, over := make(chan direct.Verdict, 1), make(chan struct{})
	q := direct.NewRequest(r.Name, r.ID, r.Link, direct.Code{}, nil, nil, func(_ bool, v direct.Verdict) { said <- v })
	go func() { h.asked(h.ctx, q); close(over) }()
	for end := time.Now().Add(5 * time.Second); h.inLine.Load() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("not in line")
		}
	}
	if err := ana.Act(hub.Act{Do: hub.BanThem, ID: r.ID, For: hub.Hour}); err != nil {
		t.Fatal(err)
	}
	<-h.making
	select {
	case v := <-said:
		if v.Why != hub.WhyBanned {
			t.Errorf("%+v", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no answer")
	}
	<-over
	if len(h.making) != maxMaking-1 {
		t.Error("places taken:", len(h.making))
	}
}

// Who hosts hears that a long invitation led nowhere.
func TestInviteMissed(t *testing.T) {
	together(t)
	old := linkFor
	linkFor = time.Second
	t.Cleanup(func() { linkFor = old })
	ana := player(t, "Ana")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true}}); err != nil {
		t.Fatal(err)
	}
	h := ana.hosting()
	l, err := ana.newLink(h.ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	g, _ := direct.New(direct.Options{})
	c, _ := g.Code()
	g.Close()
	h.mu.Lock()
	h.invite = l
	h.mu.Unlock()
	if err := ana.AnswerInvite(c.String()); err != nil {
		t.Fatal(err)
	}
	st := ana.until(t, "missed", func(st FriendsState) bool { return !st.Missed.At.IsZero() })
	if st.Missed.Who.ID != "" || strings.TrimSpace(st.Missed.Who.Name) == "" {
		t.Errorf("%+v", st.Missed)
	}
}

// The hub sends somebody out when it is told how a connection is, and the game server drops them: that waits for what the
// settings hold while they wait for the links, so the links are not held then.
func TestTendLetsGo(t *testing.T) {
	p := player(t, "Ana")
	h := p.newHosting(t.Context(), func() {}, nil)
	var calls atomic.Int32 // of the clock, since the last reset
	start, later := time.Now(), time.Duration(0)
	var after atomic.Bool
	out := make(chan bool, 10)
	const bia, caio = "127.77.0.50", "127.77.0.51"
	var err error
	h.hub, err = hub.New(hub.Config{ID: p.key().ID(), Me: hub.Profile{Name: "Ana"}, Settings: hub.Settings{Name: "Sala", Public: true},
		Now: func() time.Time {
			if after.Load() && calls.Add(1) > 1 { // the time of Caio ends between two questions
				return start.Add(time.Hour)
			}
			return start.Add(later)
		},
		Out: func(string, string) {
			free := h.mu.TryLock()
			if free {
				h.mu.Unlock()
			}
			out <- free
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.hub.Join(fmt.Sprintf("%064x", 1), hub.Profile{Name: "Bia"}, bia, "")
	h.hub.Join(fmt.Sprintf("%064x", 2), hub.Profile{Name: "Caio"}, caio, "")
	a, err := direct.New(direct.Options{Host: true})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := direct.New(direct.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	ca, _ := a.Code()
	cb, _ := b.Code()
	if err := errors.Join(a.Connect(cb), b.Connect(ca)); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if ping, _, sent, lost := a.Recent(30); ping > 0 || sent-lost > 2 {
			break
		}
		if time.Now().After(end) {
			t.Skip("no link on this PC")
		}
	}
	later = 20 * time.Second
	h.hub.Tick() // both are silent, and keep their seats for a while
	h.links[bia] = &linked{link: a, up: start}
	after.Store(true)
	h.tend(time.Now(), true)
	select {
	case free := <-out:
		if !free {
			t.Error("the links were held")
		}
	default:
		t.Error("nobody went out: this proves nothing")
	}
}

// The goodbye ends the question in the air, and the launcher must not take that for a silence and come back in. It only
// shows with the time a message takes over the internet.
func TestLeaveFromFar(t *testing.T) {
	gone := 0
	const times, addr = 20, "127.77.0.2"
	bia := player(t, "Bia")
	for range times {
		me := door.NewKey()
		h, err := hub.New(hub.Config{ID: me.ID(), Me: hub.Profile{Name: "Ana"}, Settings: hub.Settings{Name: "Sala", Public: true}})
		if err != nil {
			t.Fatal(err)
		}
		s, err := hubhttp.Serve(h, me)
		if err != nil {
			t.Fatal(err)
		}
		lag := func() { time.Sleep(time.Duration(10+rand.IntN(10)) * time.Millisecond) }
		web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			lag()
			q := r.Clone(r.Context())
			q.Body, q.RemoteAddr = io.NopCloser(bytes.NewReader(body)), addr+":999"
			rec := httptest.NewRecorder()
			s.ServeHTTP(rec, q)
			lag()
			w.WriteHeader(rec.Code)
			w.Write(rec.Body.Bytes())
		}))
		at := netip.MustParseAddrPort(web.Listener.Addr().String())
		v := &visit{p: bia, ip: addr, heirs: bia.newSuccession()}
		v.ctx, v.stop = context.WithCancel(t.Context())
		b := &bia.party
		b.mu.Lock()
		b.reset()
		b.visit = v
		b.mu.Unlock()
		go v.stay(hubhttp.NewClient(at, me.ID(), bia.key()), at, 1)
		bia.until(t, "in", in)
		time.Sleep(60 * time.Millisecond) // the next question is there
		bia.LeaveServer()
		time.Sleep(80 * time.Millisecond)
		if !h.Inside(addr) {
			gone++
		}
		s.Close()
		web.Close()
	}
	if gone != times {
		t.Error(times-gone, "of", times, "who left are still inside")
	}
}
