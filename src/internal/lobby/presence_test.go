package lobby

import (
	"testing"
	"time"
)

func TestPresence(t *testing.T) {
	const me, friend = "player-127-0-0-1", "player-26-1-2-3"
	l := &Lobby{Root: t.TempDir(), conns: map[string]map[*Conn]bool{}, sessions: map[string]*Session{}, tickets: map[string]*Ticket{},
		queueChanged: map[string]float64{}, heard: map[string]time.Time{}, dropped: map[string]bool{}, presence: map[string]Presence{}}
	want := func(state string, at time.Time) {
		t.Helper()
		l.updatePresence(at)
		if got := l.presence[friend].State; got != state {
			t.Fatalf("got %q, want %q", got, state)
		}
	}
	join := func() *Conn {
		c := NewConn(friend, func(string) error { return nil })
		l.HubAssign(c)
		return c
	}
	room := func() *Session {
		s := l.newSession([]string{me, friend}, 6, 0, "1234")
		s.Players[me], s.Players[friend] = map[string]any{}, map[string]any{}
		return s
	}
	c := join()
	want("menu", time.Now())
	want("silent", time.Now().Add(time.Minute))
	l.Seen(friend)
	want("menu", time.Now())
	s := room()
	want("room", time.Now())
	s.Allocated, s.JoinDisabled = true, true
	want("match", time.Now())
	l.HubDisconnect(c) // no goodbye, in the middle of a match
	want("dropped", time.Now())
	c = join()
	want("menu", time.Now())
	room()
	c.Goodbye.Store(true)
	l.HubDisconnect(c)
	want("left", time.Now())
	if l.updatePresence(time.Now()) {
		t.Error("nothing changed, but it would be written again")
	}
}

// Who left the server is not waited for by the next match, and who gets their address starts from nothing.
func TestForget(t *testing.T) {
	const ana = "player-127-77-0-2"
	for _, when := range []string{"never here", "after the game closed", "before the game closed"} {
		h := newHarness(t, 2, 5)
		h.l.FillWait = 15
		h.l.PresenceFile = t.TempDir() + "/p.json"
		h.connect(HostAccount)
		h.l.Seen(HostAccount)
		if when != "never here" {
			h.connect(ana)
			h.l.Seen(ana)
			h.l.tick()
			if h.l.Where(ana) != "menu" {
				t.Fatal(h.l.Where(ana))
			}
			if when == "before the game closed" {
				h.l.Forget(ana)
			}
			h.l.HubDisconnect(h.conns[ana])
			if when == "after the game closed" {
				h.l.Forget(ana)
			}
			h.l.tick()
		}
		if s := h.l.Where(ana); s != "" {
			t.Errorf("%s: the next one at the address is %q", when, s)
		}
		h.l.SetGuests(1) // another person comes in, and is opening the game
		h.l.SetInvited(1)
		if _, err := h.l.Handle(HostAccount, "POST", ticketPath, nil, func(string) string { return "" }, ticketBody(HostAccount, "eu")); err != nil {
			t.Fatal(err)
		}
		h.l.tick()
		h.l.mu.Lock()
		if n := len(h.l.sessions); n != 0 {
			t.Error(when, ": the match began without who is opening the game")
		}
		h.l.mu.Unlock()
		h.l.Close()
	}
}

// Who comes back before the old connection closes is not forgotten with it.
func TestForgetAndBack(t *testing.T) {
	const ana = "player-127-77-0-2"
	h := newHarness(t, 2, 5)
	defer h.l.Close()
	h.connect(ana)
	old := h.conns[ana]
	h.l.Forget(ana)
	h.connect(ana)
	h.l.Seen(ana)
	h.l.HubDisconnect(old)
	h.l.mu.Lock()
	defer h.l.mu.Unlock()
	if h.l.heard[ana].IsZero() {
		t.Error("forgotten")
	}
}
