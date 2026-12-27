package lobby

import (
	"fmt"
	"testing"
)

func seatedBots(s *Session) (n int) {
	for _, a := range s.Reserved {
		if IsBot(a) {
			n++
		}
	}
	return
}

// Bots and invited friends together: bots fill the private room of any of them and keep a seat for each person.
func TestFriendBots(t *testing.T) {
	const friend, away = "player-26-1-2-3", "player-26-1-2-9"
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
		{friend, 2, 5, 3}, // a room opened by a friend
		{friend, 1, 5, 4},
		{away, 2, 5, 0}, // the same, with the game closed on this PC
	} {
		h := newHarness(t, 1+c.guests, c.bots)
		if c.guests > 0 {
			h.l.SetGuests(c.guests)
		}
		h.connect(c.owner)
		if c.owner == friend {
			h.connect(HostAccount)
		}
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

// A public match while friends are invited brings together everyone who is around, with no password, and bots take
// the seats left when this PC's player is in it.
func TestFriendsPublic(t *testing.T) {
	const ana, beto = "player-26-1-2-3", "player-26-1-2-4"
	for name, c := range map[string]struct {
		guests, bots int
		open         []string // with the game open
		gone         []string // who closed it before
		search       []string
		people, seat int // in the match; 0 = it must wait
		quiet        int // seconds since the last one began to search
	}{
		"two":                      {1, 0, []string{HostAccount, ana}, nil, []string{ana, HostAccount}, 2, 2, 0},
		"with bots":                {1, 4, []string{HostAccount, ana}, nil, []string{ana, HostAccount}, 2, 6, 0},
		"three and some bots":      {2, 2, []string{HostAccount, ana, beto}, nil, []string{ana, HostAccount, beto}, 3, 5, 0},
		"one is not looking yet":   {2, 0, []string{HostAccount, ana, beto}, nil, []string{ana, HostAccount}, 0, 0, 0},
		"one has not opened yet":   {2, 0, []string{HostAccount, ana}, nil, []string{ana, HostAccount}, 0, 0, 0},
		"one closed the game":      {2, 0, []string{HostAccount, ana, beto}, []string{beto}, []string{ana, HostAccount}, 2, 2, 0},
		"alone":                    {1, 4, []string{HostAccount}, nil, []string{HostAccount}, 0, 0, 0},
		"friends without the host": {2, 4, []string{ana, beto, HostAccount}, []string{HostAccount}, []string{ana, beto}, 2, 2, 0},
		"one is still opening it":  {2, 0, []string{HostAccount, ana}, nil, []string{ana, HostAccount}, 0, 0, 40},
		"one never opened it":      {2, 0, []string{HostAccount, ana}, nil, []string{ana, HostAccount}, 2, 2, 61},
		"one stays in the menu":    {2, 4, []string{HostAccount, ana, beto}, nil, []string{ana, HostAccount}, 2, 6, 61},
		"alone for long":           {1, 4, []string{HostAccount}, nil, []string{HostAccount}, 0, 0, 600},
	} {
		h := newHarness(t, 2, c.bots)
		h.l.SetGuests(c.guests)
		h.l.FillWait = 15
		for _, a := range c.open {
			h.connect(a)
			h.l.Seen(a)
		}
		h.l.mu.Lock()
		for _, a := range c.gone {
			delete(h.l.conns, a)
		}
		h.l.mu.Unlock()
		for _, a := range c.search {
			if _, err := h.l.Handle(a, "POST", ticketPath, nil, func(string) string { return "" }, ticketBody(a, "eu")); err != nil {
				t.Fatal(name, err)
			}
		}
		h.l.mu.Lock()
		for k := range h.l.queueChanged {
			h.l.queueChanged[k] -= float64(c.quiet)
		}
		h.l.mu.Unlock()
		h.l.tick()
		h.l.mu.Lock()
		if n := len(h.l.sessions); (n == 1) != (c.people > 0) {
			t.Errorf("%s: %d matches", name, n)
		}
		for _, s := range h.l.sessions {
			if people := len(s.Reserved) - seatedBots(s); people != c.people || len(s.Reserved) != c.seat || s.Capacity != c.seat {
				t.Errorf("%s: %v", name, s.Reserved)
			}
			if s.reservedHas(HostAccount) && s.Representative != HostAccount {
				t.Errorf("%s: runs on %s", name, s.Representative)
			}
		}
		h.l.mu.Unlock()
		h.l.Close()
	}
}

// The host may search long before the friend's game is open: the search must still be there.
func TestFriendsSearchLasts(t *testing.T) {
	for guests, want := range map[int]int{0: 0, 1: 1} {
		h := newHarness(t, 2, 0)
		h.l.SetGuests(guests)
		h.connect(HostAccount)
		if _, err := h.l.Handle(HostAccount, "POST", ticketPath, nil, func(string) string { return "" }, ticketBody(HostAccount, "eu")); err != nil {
			t.Fatal(err)
		}
		h.l.mu.Lock()
		for _, tk := range h.l.tickets {
			tk.Expires -= 10 * 60 // ten minutes later
		}
		h.l.mu.Unlock()
		h.l.tick()
		h.l.mu.Lock()
		n := 0
		for _, tk := range h.l.tickets {
			if tk.State == ticketQueued {
				n++
			}
		}
		h.l.mu.Unlock()
		if n != want {
			t.Errorf("%d friends: %d searches left, want %d", guests, n, want)
		}
		h.l.Close()
	}
}

// A room changes while people come and go: bots never keep a person out, and never leave a seat empty for someone who
// is not coming.
func TestBotsGiveWay(t *testing.T) {
	const ana, beto = "player-26-1-2-3", "player-26-1-2-4"
	h := newHarness(t, 2, 5)
	defer h.l.Close()
	h.l.SetGuests(1)
	h.connect(HostAccount)
	h.connect(ana)
	res, err := h.l.Handle(HostAccount, "POST", "/v1/gameSession", nil, func(string) string { return "" }, map[string]any{"maxPlayers": 6.0,
		"member": map[string]any{"players": []any{map[string]any{"accountId": HostAccount}}}})
	if err != nil {
		t.Fatal(err)
	}
	id := sid(res)
	one := func(k string) string { return map[string]string{"X-Be-Session-Id": id}[k] }
	if _, err := h.l.Handle(HostAccount, "PATCH", "/v1/gameSession/signaling", nil, one, map[string]any{"signalingTimeoutSeconds": 60.0}); err != nil {
		t.Fatal(err)
	}
	h.l.mu.Lock()
	s := h.l.sessions[id]
	h.l.mu.Unlock()
	enter := func(a string, nonce int) {
		t.Helper()
		if _, err := h.l.Handle(a, "POST", "/v1/gameSession/member/players", nil, func(k string) string {
			return map[string]string{"X-Be-Session-Keyword": s.Keyword}[k]
		}, joinBody(a, nonce)); err != nil {
			t.Errorf("%s is left out: %v", a, err)
		}
	}
	seats := func(what string, people, bots int) {
		t.Helper()
		h.l.tick()
		h.l.mu.Lock()
		if s.emptySince > 0 { // some seconds later
			s.emptySince -= emptyFor
		}
		h.l.mu.Unlock()
		h.l.tick()
		h.l.mu.Lock()
		defer h.l.mu.Unlock()
		if s.people() != people || seatedBots(s) != bots || !s.allJoined() || !s.Allocated {
			t.Errorf("%s: %v, want %d people and %d bots", what, s.Reserved, people, bots)
		}
	}
	seats("one friend is coming", 1, 4)
	later := func() { // than any place is kept for
		h.l.mu.Lock()
		s.Created -= seatWait
		h.l.guestsAt -= seatWait
		for a := range h.l.came {
			h.l.came[a] -= seatWait
		}
		h.l.mu.Unlock()
	}
	later()
	seats("the friend stays in the menu", 1, 5)
	enter(ana, 5)
	seats("and came", 2, 4)
	h.l.SetGuests(2) // someone else was let in
	seats("another was let in", 2, 3)
	h.connect(beto)
	enter(beto, 6)
	seats("and came too", 3, 3)
	h.l.HubDisconnect(h.conns[beto])
	seats("one closed the game", 2, 4)
	enter(beto, 7) // back before anyone noticed
	seats("back", 3, 3)
	if _, err := h.l.Handle(HostAccount, "DELETE", "/v1/gameSession/members", nil, func(k string) string {
		return map[string]string{"X-Be-Session-Id": id, "X-Be-Account-Id": "bot-1"}[k]
	}, nil); err != nil {
		t.Fatal(err)
	}
	h.l.Handle(HostAccount, "DELETE", "/v1/gameSession/members", nil, func(k string) string {
		return map[string]string{"X-Be-Session-Id": id, "X-Be-Account-Id": "bot-2"}[k]
	}, nil)
	h.l.Handle(HostAccount, "DELETE", "/v1/gameSession/members", nil, func(k string) string {
		return map[string]string{"X-Be-Session-Id": id, "X-Be-Account-Id": "bot-3"}[k]
	}, nil)
	seats("the host sent three away", 3, 2)
	h.l.mu.Lock()
	s.JoinDisabled = true
	h.l.mu.Unlock()
	h.l.HubDisconnect(h.conns[beto])
	seats("nobody comes in during the match", 2, 2)
}
