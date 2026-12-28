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

// Bots and invited friends together: bots fill the private room of this PC's player and keep a seat for each person
// who may come. The room of a friend gets none: the match would not run on this PC, where the bots find their way.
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
		{friend, 2, 5, 0}, // a room opened by a friend
		{friend, 1, 5, 0},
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

// A two-seat room filled with a bot: when a person joins after the original signaling countdown, the bot leaves and
// the person takes the seat in one update; the room and the host's connection are not torn down.
func TestFullRoomBotSwap(t *testing.T) {
	const friend = "player-26-1-2-3"
	h := newHarness(t, 1, 5)
	defer h.l.Close()
	h.l.SetGuests(1)
	h.connect(HostAccount)
	res, err := h.l.Handle(HostAccount, "POST", "/v1/gameSession", nil, func(string) string { return "" }, map[string]any{
		"maxPlayers": 2.0, "member": map[string]any{"players": []any{map[string]any{"accountId": HostAccount}}}})
	if err != nil {
		t.Fatal(err)
	}
	id := sid(res)
	h.l.mu.Lock()
	s := h.l.sessions[id]
	s.Created -= seatWait
	h.l.guestsAt -= seatWait
	h.l.mu.Unlock()
	seats := func() {
		h.l.tick()
		h.l.mu.Lock()
		if s.emptySince > 0 {
			s.emptySince -= emptyFor
		}
		h.l.mu.Unlock()
		h.l.tick()
	}
	seats() // after the wait for a friend, the free seat gets a bot
	h.l.mu.Lock()
	if s.people() != 1 || seatedBots(s) != 1 {
		h.l.mu.Unlock()
		t.Fatalf("room before friend: %v", s.Reserved)
	}
	h.l.mu.Unlock()
	if _, err := h.l.Handle(HostAccount, "PATCH", "/v1/gameSession/signaling", nil, func(k string) string {
		return map[string]string{"X-Be-Session-Id": id}[k]
	}, map[string]any{"signalingTimeoutSeconds": 60.0}); err != nil {
		t.Fatal(err)
	}
	h.l.mu.Lock()
	if !s.Allocated {
		h.l.mu.Unlock()
		t.Fatal("not allocated")
	}
	s.sigDeadline -= seatWait // the match is long past the first countdown
	h.l.mu.Unlock()
	h.sig.mu.Lock()
	h.sig.calls = nil
	h.sig.mu.Unlock()
	if _, err := h.l.Handle(friend, "POST", "/v1/gameSession/member/players", nil, func(k string) string {
		return map[string]string{"X-Be-Session-Keyword": s.Keyword}[k]
	}, joinBody(friend, 5)); err != nil {
		t.Fatal(err)
	}
	h.l.mu.Lock()
	if s.people() != 2 || seatedBots(s) != 0 || !s.Allocated || s.Representative != HostAccount || s.sigDeadline <= now() {
		t.Fatalf("after swap: people=%d bots=%d allocated=%v rep=%s deadline=%v", s.people(), seatedBots(s), s.Allocated, s.Representative, s.sigDeadline)
	}
	h.l.mu.Unlock()
	h.sig.mu.Lock()
	calls := append([]string(nil), h.sig.calls...)
	replaceDeadline := h.sig.replaceDeadline
	h.sig.mu.Unlock()
	replaced := false
	for _, c := range calls {
		if strings.HasPrefix(c, "remove ") {
			t.Fatalf("signaling torn down during swap: %v", calls)
		}
		if strings.HasPrefix(c, "replace ") {
			if !strings.Contains(c, friend) || strings.Contains(c, "bot-") {
				t.Fatalf("wrong line-up in signaling update: %s", c)
			}
			replaced = true
		}
	}
	if !replaced || !replaceDeadline.After(time.Now()) {
		t.Fatalf("no fresh signaling update for the swap: %v (deadline %v)", calls, replaceDeadline)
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

// A room changes while people come and go: bots never keep a person out, never leave a seat empty for someone who is
// not coming, and stay in the room with the friends. Turning them off or on is for the room that is open, with the
// server running.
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
		if s.people() != people || seatedBots(s) != bots || !s.allJoined() || !s.Allocated && len(s.Reserved) > 1 {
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
	leave := func(a string) {
		t.Helper()
		if _, err := h.l.Handle(HostAccount, "DELETE", "/v1/gameSession/members", nil, func(k string) string {
			return map[string]string{"X-Be-Session-Id": id, "X-Be-Account-Id": a}[k]
		}, nil); err != nil {
			t.Fatal(a, err)
		}
	}
	h.l.SetBots(0)
	seats("bots turned off with the server running and friends in the room", 3, 0)
	h.l.SetBots(5)
	seats("and on again", 3, 3)
	leave("bot-1")
	leave("bot-2")
	leave("bot-3")
	seats("the host sent three away", 3, 2)
	h.l.mu.Lock()
	s.JoinDisabled = true
	h.l.mu.Unlock()
	h.l.HubDisconnect(h.conns[beto])
	h.l.SetBots(0)
	seats("the match began: nobody comes in and it keeps the bots it has", 2, 2)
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
			for a := range h.l.came {
				h.l.came[a] -= 10 * seatWait
			}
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

// A room opened by a friend stays without bots after this PC's player goes in: its match runs on the friend's game,
// which waited half a minute for the bots, let nobody start, and then put them out.
func TestFriendRoomStaysWithoutBots(t *testing.T) {
	const ana = "player-26-1-2-3"
	h := newHarness(t, 2, 4)
	defer h.l.Close()
	h.l.SetGuests(1)
	h.connect(ana)
	h.connect(HostAccount)
	res, err := h.l.Handle(ana, "POST", "/v1/gameSession", nil, func(string) string { return "" }, map[string]any{"maxPlayers": 6.0,
		"member": map[string]any{"players": []any{map[string]any{"accountId": ana}}}})
	if err != nil {
		t.Fatal(err)
	}
	h.l.mu.Lock()
	s := h.l.sessions[sid(res)]
	h.l.mu.Unlock()
	if _, err := h.l.Handle(HostAccount, "POST", "/v1/gameSession/member/players", nil, func(k string) string {
		return map[string]string{"X-Be-Session-Keyword": s.Keyword}[k]
	}, joinBody(HostAccount, 7)); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		h.l.tick()
		h.l.mu.Lock()
		if s.emptySince > 0 { // some seconds later
			s.emptySince -= emptyFor
		}
		h.l.mu.Unlock()
	}
	h.l.mu.Lock()
	defer h.l.mu.Unlock()
	if got := seatedBots(s); got != 0 || s.people() != 2 {
		t.Fatalf("a friend's room with this PC's player in it: %d bots, %d people", got, s.people())
	}
}

// The members of a room with a code are marked as such for the bots, and those of a public match are not.
func TestRoomMembersAreMarked(t *testing.T) {
	h := newHarness(t, 1, 3)
	defer h.l.Close()
	h.connect(HostAccount)
	res, err := h.l.Handle(HostAccount, "POST", "/v1/gameSession", nil, func(string) string { return "" }, map[string]any{"maxPlayers": 6.0,
		"member": map[string]any{"players": []any{map[string]any{"accountId": HostAccount}}}})
	if err != nil {
		t.Fatal(err)
	}
	h.l.mu.Lock()
	defer h.l.mu.Unlock()
	ms := h.l.members(h.l.sessions[sid(res)])
	if len(ms) != 4 {
		t.Fatalf("members: %+v", ms)
	}
	for _, m := range ms {
		if !m.Room {
			t.Errorf("%s is not marked as in a room", m.Account)
		}
	}
	pub := h.l.newSession([]string{HostAccount, "bot-1"}, 6, 0, "")
	for _, a := range pub.Reserved {
		h.l.addPlayer(pub, a, h.l.botPlayer(a))
	}
	for _, m := range h.l.members(pub) {
		if m.Room {
			t.Errorf("%s of a public match is marked as in a room", m.Account)
		}
	}
}
