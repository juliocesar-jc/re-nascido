package lobby

import (
	"fmt"
	"strings"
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

// people counts the seats that are not of bots.
func (s *Session) people() int { return len(s.Reserved) - seatedBots(s) }

func openRoom(t *testing.T, h *harness, owner string, seats int) *Session {
	t.Helper()
	res, err := h.l.Handle(owner, "POST", "/v1/gameSession", nil, func(string) string { return "" }, map[string]any{"maxPlayers": float64(seats),
		"member": map[string]any{"players": []any{map[string]any{"accountId": owner}}}})
	if err != nil {
		t.Fatal(err)
	}
	h.l.mu.Lock()
	defer h.l.mu.Unlock()
	return h.l.sessions[sid(res)]
}

func enterRoom(h *harness, s *Session, a string, nonce int) error {
	_, err := h.l.Handle(a, "POST", "/v1/gameSession/member/players", nil, func(k string) string {
		return map[string]string{"X-Be-Session-Keyword": s.Keyword}[k]
	}, joinBody(a, nonce))
	return err
}

// A room with a password is for people alone. Whoever opens it, with bots on or off, alone or with friends around, no
// bot is ever in it: its owner can only start once every other member marks "ready", which bots do not do.
func TestRoomIsForPeopleAlone(t *testing.T) {
	const friend = "player-26-1-2-3"
	for _, owner := range []string{HostAccount, friend} {
		for _, guests := range []int{0, 1, 5} {
			for _, bots := range []int{0, 1, 5} {
				what := fmt.Sprintf("room of %s, %d friends let in, %d bots", owner, guests, bots)
				h := newHarness(t, 2, bots)
				h.l.SetGuests(guests)
				h.connect(owner)
				s := openRoom(t, h, owner, 6)
				check := func(when string, people int) {
					t.Helper()
					for range 3 { // however long it stays open
						h.l.tick()
						h.l.mu.Lock()
						s.Created -= 10 * seatWait
						h.l.guestsAt -= 10 * seatWait
						h.l.mu.Unlock()
					}
					h.l.mu.Lock()
					defer h.l.mu.Unlock()
					if h.l.sessions[s.ID] == nil || seatedBots(s) != 0 || len(s.Players) != people {
						t.Errorf("%s, %s: open=%v seats %v, want %d people and no bot", what, when, h.l.sessions[s.ID] != nil, s.Reserved, people)
					}
					for a := range s.Players {
						if IsBot(a) {
							t.Errorf("%s, %s: %s is in it", what, when, a)
						}
					}
				}
				check("alone", 1)
				for _, n := range []int{0, 5} { // the option goes off and on with the room open
					h.l.SetBots(n)
					check(fmt.Sprintf("bots set to %d", n), 1)
				}
				if got := h.l.Room(); got.Players != 1 {
					t.Errorf("%s: shown as %+v", what, got)
				}
				for i := range 5 { // every other seat is there for a person
					if err := enterRoom(h, s, fmt.Sprintf("player-26-1-9-%d", i+1), 20+i); err != nil {
						t.Fatalf("%s: person %d is left out: %v", what, i+2, err)
					}
				}
				check("full of people", 6)
				if enterRoom(h, s, "player-26-1-9-9", 40) == nil {
					t.Errorf("%s: a seventh person got in", what)
				}
				h.l.HubDisconnect(h.conns[owner]) // the owner leaves: the room ends
				h.l.Close()
			}
		}
	}
}

// The whole way of a room made on this PC, with bots on: the owner waits alone past any deadline, a friend comes in and
// both are connected, and the match begins (the game closes the door) and goes on with the two of them.
func TestRoomStartsWithTwoPeople(t *testing.T) {
	const friend = "player-26-1-2-3"
	h := newHarness(t, 2, 5)
	defer h.l.Close()
	h.l.SetGuests(1)
	h.connect(HostAccount)
	s := openRoom(t, h, HostAccount, 6)
	one := func(k string) string { return map[string]string{"X-Be-Session-Id": s.ID}[k] }
	if _, err := h.l.Handle(HostAccount, "PATCH", "/v1/gameSession/signaling", nil, one, map[string]any{"signalingTimeoutSeconds": 60.0}); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		h.l.mu.Lock()
		s.sigDeadline = now() - 1
		h.l.mu.Unlock()
		h.l.tick()
	}
	if err := enterRoom(h, s, friend, 7); err != nil {
		t.Fatal(err)
	}
	h.l.mu.Lock()
	allocated := s.Allocated
	h.l.mu.Unlock()
	if !allocated {
		t.Fatal("the two are not connected to each other")
	}
	if _, err := h.l.Handle(HostAccount, "PATCH", "/v1/gameSession", nil, one, map[string]any{"joinDisabled": true}); err != nil {
		t.Fatal("the owner cannot begin:", err)
	}
	h.l.SetBots(0)
	h.l.SetBots(5)
	for range 5 {
		h.l.tick()
	}
	h.l.mu.Lock()
	defer h.l.mu.Unlock()
	if h.l.sessions[s.ID] == nil || !s.Allocated || s.Representative != HostAccount || strings.Join(s.Reserved, " ") != HostAccount+" "+friend {
		t.Fatalf("the match has %v", s.Reserved)
	}
	h.sig.mu.Lock()
	defer h.sig.mu.Unlock()
	for _, c := range h.sig.calls {
		if strings.Contains(c, "bot-") {
			t.Errorf("a bot was connected: %s", c)
		}
	}
}

// A private room waiting alone after the original countdown keeps waiting for the person; when they join, signaling
// starts with a fresh deadline instead of the room being swept away.
func TestAllocateRenewsExpiredDeadline(t *testing.T) {
	const friend = "player-26-1-2-3"
	h := newHarness(t, 1, 0)
	defer h.l.Close()
	h.connect(HostAccount)
	res, err := h.l.Handle(HostAccount, "POST", "/v1/gameSession", nil, func(string) string { return "" }, map[string]any{
		"maxPlayers": 2.0, "member": map[string]any{"players": []any{map[string]any{"accountId": HostAccount}}}})
	if err != nil {
		t.Fatal(err)
	}
	id := sid(res)
	if _, err := h.l.Handle(HostAccount, "PATCH", "/v1/gameSession/signaling", nil, func(k string) string {
		return map[string]string{"X-Be-Session-Id": id}[k]
	}, map[string]any{"signalingTimeoutSeconds": 60.0}); err != nil {
		t.Fatal(err)
	}
	h.l.mu.Lock()
	s := h.l.sessions[id]
	s.sigDeadline = now() - 10 // the first countdown ran out while the host waited alone
	h.l.mu.Unlock()
	h.l.tick() // the sweep must not close a private room waiting for the person
	h.l.mu.Lock()
	alive := h.l.sessions[id] != nil
	h.l.mu.Unlock()
	if !alive {
		t.Fatal("room closed while waiting for the person")
	}
	if _, err := h.l.Handle(friend, "POST", "/v1/gameSession/member/players", nil, func(k string) string {
		return map[string]string{"X-Be-Session-Keyword": s.Keyword}[k]
	}, joinBody(friend, 7)); err != nil {
		t.Fatal(err)
	}
	h.l.mu.Lock()
	allocated := s.Allocated
	h.l.mu.Unlock()
	h.sig.mu.Lock()
	deadline := h.sig.deadline
	h.sig.mu.Unlock()
	if !allocated || !deadline.After(time.Now()) || !h.sig.IsAlive(id) {
		t.Fatalf("allocated=%v deadline=%v alive=%v", allocated, deadline, h.sig.IsAlive(id))
	}
}

// Before the match starts a friend leaves, and another one (or the same) comes in when the countdown of the first is
// about to run out: the two get all the time to connect again, and the room stays open.
func TestRoomRejoinGetsFullTime(t *testing.T) {
	const ana, beto = "player-26-1-2-3", "player-26-1-2-4"
	for _, next := range []string{ana, beto} {
		h := newHarness(t, 2, 5)
		h.l.SetGuests(2)
		h.connect(HostAccount)
		h.connect(ana)
		s := openRoom(t, h, HostAccount, 6)
		if err := enterRoom(h, s, ana, 7); err != nil {
			t.Fatal(err)
		}
		if _, err := h.l.Handle(HostAccount, "PATCH", "/v1/gameSession/signaling", nil, func(k string) string {
			return map[string]string{"X-Be-Session-Id": s.ID}[k]
		}, map[string]any{"signalingTimeoutSeconds": 60.0}); err != nil {
			t.Fatal(err)
		}
		h.l.HubDisconnect(h.conns[ana])
		h.l.tick()
		h.l.mu.Lock()
		if h.l.sessions[s.ID] == nil || len(s.Players) != 1 || s.Allocated {
			t.Fatalf("after the friend left: open=%v players=%d connected=%v", h.l.sessions[s.ID] != nil, len(s.Players), s.Allocated)
		}
		s.sigDeadline = now() + 1
		h.l.mu.Unlock()
		if err := enterRoom(h, s, next, 9); err != nil {
			t.Fatal(err)
		}
		h.l.tick()
		h.l.mu.Lock()
		if h.l.sessions[s.ID] == nil || !s.Allocated || s.sigDeadline < now()+55 || seatedBots(s) != 0 {
			t.Errorf("%s came in: connected=%v, %.0f s to connect, seats %v", next, s.Allocated, s.sigDeadline-now(), s.Reserved)
		}
		h.l.mu.Unlock()
		h.l.Close()
	}
}

// A public match while friends are invited brings together everyone who is around, with no password, and bots take
// the seats left when this PC's player is in it.
func TestFriendsPublic(t *testing.T) {
	const ana, beto, link, link2 = "player-26-1-2-3", "player-26-1-2-4", "player-127-77-0-2", "player-127-77-0-3"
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
		"by direct link and bots":  {2, 5, []string{HostAccount, link, link2}, nil, []string{link, HostAccount, link2}, 3, 6, 0},
		"three and some bots":      {2, 2, []string{HostAccount, ana, beto}, nil, []string{ana, HostAccount, beto}, 3, 5, 0},
		"one is not looking yet":   {2, 0, []string{HostAccount, ana, beto}, nil, []string{ana, HostAccount}, 0, 0, 0},
		"one has not opened yet":   {2, 0, []string{HostAccount, ana}, nil, []string{ana, HostAccount}, 0, 0, 0},
		"one closed the game":      {2, 0, []string{HostAccount, ana, beto}, []string{beto}, []string{ana, HostAccount}, 2, 2, 0},
		"alone":                    {1, 4, []string{HostAccount}, nil, []string{HostAccount}, 0, 0, 0},
		"friends without the host": {2, 4, []string{ana, beto, HostAccount}, []string{HostAccount}, []string{ana, beto}, 2, 2, 0},
		"one is still opening it":  {2, 0, []string{HostAccount, ana}, nil, []string{ana, HostAccount}, 0, 0, 40},
		"one never opened it":      {2, 0, []string{HostAccount, ana}, nil, []string{ana, HostAccount}, 2, 2, 61},
		"one stays in the menu":    {2, 4, []string{HostAccount, ana, beto}, nil, []string{ana, HostAccount}, 2, 6, 61},
		"alone for a while":        {1, 4, []string{HostAccount}, nil, []string{HostAccount}, 0, 0, 40},
		"alone for long":           {1, 4, []string{HostAccount}, nil, []string{HostAccount}, 1, 5, 61}, // plays against bots
		"alone for long, no bots":  {1, 0, []string{HostAccount}, nil, []string{HostAccount}, 0, 0, 600},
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

// This PC's player, searching with the server open to friends and nobody around nor about to come, plays against bots
// instead of waiting for nobody.
func TestHostAloneGetsBots(t *testing.T) {
	const ana = "player-26-1-2-3"
	for name, c := range map[string]struct {
		invited, bots int
		open          []string
		aged          bool // long after the server was opened and after anyone came
		quiet         bool // and the search has been on for longer than friendsWait
		seat          int  // 0 = it must wait
	}{
		"nobody was let in":           {0, 5, []string{HostAccount}, false, false, 6},
		"someone was let in just now": {1, 5, []string{HostAccount}, false, false, 0},
		"and never came":              {1, 5, []string{HostAccount}, true, false, 6},
		"a friend is in the menu":     {1, 5, []string{HostAccount, ana}, false, false, 0},
		"and stays there":             {1, 5, []string{HostAccount, ana}, false, true, 6},
		"stays there, bots off":       {1, 0, []string{HostAccount, ana}, false, true, 0},
		"bots are off":                {0, 0, []string{HostAccount}, true, false, 0},
		"fewer bots":                  {0, 2, []string{HostAccount}, false, false, 3},
	} {
		h := newHarness(t, 2, c.bots)
		h.l.SetGuests(max(c.invited, 1))
		h.l.SetInvited(c.invited)
		h.l.FillWait = 15
		for _, a := range c.open {
			h.connect(a)
			h.l.Seen(a)
		}
		if c.aged {
			h.l.mu.Lock()
			h.l.guestsAt -= 10 * seatWait
			h.l.mu.Unlock()
		}
		if _, err := h.l.Handle(HostAccount, "POST", ticketPath, nil, func(string) string { return "" }, ticketBody(HostAccount, "eu")); err != nil {
			t.Fatal(name, err)
		}
		h.l.tick()
		if c.quiet {
			h.l.mu.Lock()
			if n := len(h.l.sessions); n != 0 {
				t.Errorf("%s: %d matches before the wait", name, n)
			}
			for r := range h.l.queueChanged {
				h.l.queueChanged[r] -= friendsWait
			}
			h.l.mu.Unlock()
			h.l.tick()
		}
		h.l.mu.Lock()
		if n := len(h.l.sessions); (n == 1) != (c.seat > 0) {
			t.Errorf("%s: %d matches", name, n)
		}
		for _, s := range h.l.sessions {
			if len(s.Reserved) != c.seat || s.people() != 1 {
				t.Errorf("%s: %v", name, s.Reserved)
			}
		}
		h.l.mu.Unlock()
		h.l.Close()
	}
}
