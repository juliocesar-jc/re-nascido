package panel

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"renascido/internal/hub"
	"renascido/internal/takeover"
)

var (
	realHost, realJoin = hostMeeting, joinMeeting
	realServers        = stunServers
	realReunite        = reunite
)

// Five people nobody knows use the code at once, over the real board. Only with RN_PANEL_PUBLIC=five.
func TestPublicFive(t *testing.T) {
	if os.Getenv("RN_PANEL_PUBLIC") != "five" {
		t.Skip("RN_PANEL_PUBLIC=five uses the internet")
	}
	together(t)
	hostMeeting, joinMeeting, stunServers, reunite, knockEach = realHost, realJoin, realServers, realReunite, 2*time.Second
	ana := player(t, "P0")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Teste", Public: true}}); err != nil {
		t.Fatal(err)
	}
	ctx, done := context.WithTimeout(t.Context(), 4*time.Minute)
	defer done()
	wait := func(p *Panel, ok func(FriendsState) bool) bool {
		for st := p.Friends(); ; st = p.WaitFriends(ctx, st.Mark) {
			if ok(st) {
				return true
			}
			if ctx.Err() != nil || st.Phase == PhaseOver {
				t.Logf("phase %s, %s, %+v", st.Phase, st.Problem, st.Answer)
				return false
			}
		}
	}
	if !wait(ana, ready) {
		t.Fatal("no code")
	}
	h := ana.hosting()
	go func() { // from the link to the first words with the hub
		said := map[*linked]bool{}
		for sleep(ctx, 5*time.Millisecond) {
			here := h.hub.Here()
			h.mu.Lock()
			for ip, x := range h.links {
				if !x.up.IsZero() && here[ip] != "" && !said[x] {
					said[x] = true
					t.Logf("first words %d ms after the link", time.Since(x.up).Milliseconds())
				}
			}
			h.mu.Unlock()
		}
	}()
	began := time.Now()
	came := make(chan bool, 5)
	for i := range 5 {
		p := player(t, "S"+strconv.Itoa(i))
		p.goTo(t, "127.0.0."+strconv.Itoa(21+i), Join{Where: string(ana.Friends().Code)})
		go func() {
			ok := wait(p, in)
			t.Logf("stranger %d: in %v after %.1f s", i, ok, time.Since(began).Seconds())
			came <- ok
		}()
	}
	n := 0
	for range 5 {
		if <-came {
			n++
		}
	}
	t.Logf("RESULT: %d of 5 in, after %.1f s", n, time.Since(began).Seconds())
	done()
	time.Sleep(50 * time.Millisecond)
	if n < 5 {
		t.Error("somebody has to try again")
	}
}

// The same as TestTakeoverPublic over the real board, with the times people will have. All of them are on this PC, so it
// says nothing about routers. Only with RN_PANEL_PUBLIC=1.
func TestPublicTakeover(t *testing.T) {
	if os.Getenv("RN_PANEL_PUBLIC") != "1" {
		t.Skip("RN_PANEL_PUBLIC=1 uses the internet")
	}
	together(t)
	hostMeeting, joinMeeting, stunServers, reunite, knockEach = realHost, realJoin, realServers, realReunite, 2*time.Second
	until := func(p *Panel, what string, ok func(FriendsState) bool) FriendsState {
		t.Helper()
		began := time.Now()
		ctx, done := context.WithTimeout(t.Context(), 4*time.Minute)
		defer done()
		for st := p.Friends(); ; st = p.WaitFriends(ctx, st.Mark) {
			if ok(st) {
				t.Logf("%s after %.1f s", what, time.Since(began).Seconds())
				return st
			}
			if ctx.Err() != nil || st.Phase == PhaseOver {
				t.Fatalf("never: %s. Phase %s, %s, %+v", what, st.Phase, st.Problem, st.Answer)
			}
		}
	}
	ana, bia, caio := player(t, "P0"), player(t, "P1"), player(t, "P2")
	ana.Befriend(bia.key().ID(), "P1")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Teste", Public: true}}); err != nil {
		t.Fatal(err)
	}
	code := string(until(ana, "P0 has a code", ready).Code)
	for i, p := range []*Panel{bia, caio} {
		p.goTo(t, []string{"127.0.0.21", "127.0.0.22"}[i], Join{Where: code})
	}
	until(bia, "P1 in", in)
	until(caio, "P2 in", in)
	if next := follows(t, ana, 3); len(next) != 1 || next[0] != "P1" {
		t.Fatal("next:", next)
	}
	if taking != takeover.Usual {
		t.Fatal("not the real times")
	}
	began := time.Now()
	crash(ana)
	until(bia, "P1 is the host", hosts)
	until(caio, "P2 on P1's", on("P1"))
	t.Logf("RESULT: all back after %.1f s", time.Since(began).Seconds())
	chat(t, bia, caio, "depois")
	if code, _ := state("127.0.0.22"); code != 200 {
		t.Error("the game of P2:", code)
	}
}
