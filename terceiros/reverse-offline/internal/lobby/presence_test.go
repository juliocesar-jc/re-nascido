package lobby

import (
	"testing"
	"time"
)

func TestPresence(t *testing.T) {
	const me, friend = "player-127-0-0-1", "player-26-1-2-3"
	l := &Lobby{Root: t.TempDir(), conns: map[string]map[*Conn]bool{}, sessions: map[string]*Session{}, tickets: map[string]*Ticket{},
		queueChanged: map[string]float64{}, heard: map[string]time.Time{}, came: map[string]float64{}, dropped: map[string]bool{}, presence: map[string]Presence{}}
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
