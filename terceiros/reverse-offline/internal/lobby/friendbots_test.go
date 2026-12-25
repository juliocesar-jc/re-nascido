package lobby

import (
	"fmt"
	"testing"
	"time"
)

func seatedBots(s *Session) (n int) {
	for _, a := range s.Reserved {
		if IsBot(a) {
			n++
		}
	}
	return
}

// Bots and invited friends together: bots join only the host's private room and keep a seat for each friend.
func TestFriendBots(t *testing.T) {
	const friend = "player-26-1-2-3"
	for _, c := range []struct {
		owner              string
		guests, bots, want int
	}{
		{HostAccount, 0, 5, 5}, // against bots only, on this PC
		{HostAccount, 1, 5, 4},
		{HostAccount, 2, 5, 3},
		{HostAccount, 2, 1, 1},
		{HostAccount, 5, 5, 0},
		{HostAccount, 3, 0, 0},
		{friend, 2, 5, 0}, // a room opened by a friend
	} {
		h := newHarness(t, 1+c.guests, c.bots)
		h.l.Guests = c.guests
		h.connect(c.owner)
		res, err := h.l.Handle(c.owner, "POST", "/v1/gameSession", nil, func(string) string { return "" }, map[string]any{"maxPlayers": 6.0,
			"member": map[string]any{"players": []any{map[string]any{"accountId": c.owner}}}})
		if err != nil {
			t.Fatal(err)
		}
		h.l.mu.Lock()
		s := h.l.sessions[sid(res)]
		if got := seatedBots(s); got != c.want {
			t.Errorf("%+v: %d bots", c, got)
		}
		h.l.mu.Unlock()
		for i := 0; i < c.guests && c.owner == HostAccount; i++ {
			a := fmt.Sprintf("player-26-1-2-%d", i+3)
			if _, err := h.l.Handle(a, "POST", "/v1/gameSession/member/players", nil, func(k string) string {
				return map[string]string{"X-Be-Session-Keyword": s.Keyword}[k]
			}, joinBody(a, i+9)); err != nil {
				t.Errorf("%+v: friend %d is left out: %v", c, i+1, err)
			}
		}
		h.l.Close()
	}
}

// A public match while friends are invited brings the people together, without bots.
func TestFriendBotsPublic(t *testing.T) {
	const friend = "player-26-1-2-3"
	h := newHarness(t, 2, 4)
	defer h.l.Close()
	h.l.Guests = 1
	for _, a := range []string{HostAccount, friend} {
		h.connect(a)
		if _, err := h.l.Handle(a, "POST", ticketPath, nil, func(string) string { return "" }, ticketBody(a, "eu")); err != nil {
			t.Fatal(err)
		}
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		h.l.mu.Lock()
		for _, s := range h.l.sessions {
			if len(s.Reserved) != 2 || seatedBots(s) != 0 {
				t.Errorf("matched %v", s.Reserved)
			}
			h.l.mu.Unlock()
			return
		}
		h.l.mu.Unlock()
	}
	t.Error("never matched")
}
