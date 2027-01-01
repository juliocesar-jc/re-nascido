package signaling

import (
	"fmt"
	"testing"
	"time"

	"renascido/internal/lobby"
	"renascido/internal/score"
)

type scripted struct {
	n    int
	res  score.Result
	fail bool
	slow time.Duration
}

func (f *scripted) Packet(_, _ uint32, _ []byte, _ time.Time) {
	if f.fail {
		panic("odd packet")
	}
	time.Sleep(f.slow)
	f.n++
}
func (f *scripted) Result() score.Result  { return f.res }
func (f *scripted) Slot(nonce uint32) int { return int(nonce) - 1 }

func counted(t *testing.T, f *scripted, accounts ...string) (*Server, *Allocation, chan Ended) {
	old := newFollower
	newFollower = func(uint32) follower { return f }
	t.Cleanup(func() { newFollower = old })
	got := make(chan Ended, 4)
	s := &Server{dir: newDirectory(t.TempDir(), 1, nil, mirrorBot{}), tallies: map[*Allocation]*tally{}, ended: func(e Ended) { got <- e }}
	var m []lobby.Member
	for i, a := range accounts {
		m = append(m, lobby.Member{Account: a, Nonce: uint32(i + 1)})
	}
	if !s.dir.Allocate("0123456789", accounts[0], m, time.Now().Add(time.Hour)) {
		t.Fatal("not allocated")
	}
	return s, s.dir.sessions["0123456789"], got
}

func (s *Server) play(al *Allocation) {
	host := al.Peers[0]
	for _, p := range al.Peers {
		if p.Account == al.Representative {
			host = p
		}
	}
	for _, p := range al.Peers {
		if p != host {
			s.note(al, host, p.Nonce, MakeBlock(host.Nonce, p.Nonce, make([]byte, 20)))
		}
	}
}

func TestTally(t *testing.T) {
	line := func(slot, place, points int) score.Player {
		return score.Player{Slot: slot, Place: place, Points: points}
	}
	for _, c := range []struct {
		what     string
		accounts []string
		res      score.Result
		want     string // "" = nobody hears of it
	}{
		{"two people", []string{"player-a", "player-b"}, score.Result{Done: true, Exact: true, Players: []score.Player{line(1, 1, 30), line(0, 2, 5)}}, "{player-b map[player-a:5 player-b:30]}"},
		{"a bot wins", []string{"player-a", "player-b", "bot-1"}, score.Result{Done: true, Exact: true, Players: []score.Player{line(2, 1, 50), line(1, 2, 30), line(0, 3, 5)}}, "{ map[player-a:5 player-b:30]}"},
		{"a tie", []string{"player-a", "player-b"}, score.Result{Done: true, Exact: true, Players: []score.Player{line(1, 1, 30), line(0, 1, 30)}}, "{ map[player-a:30 player-b:30]}"},
		{"alone with bots", []string{"player-a", "bot-1", "bot-2"}, score.Result{Done: true, Exact: true, Players: []score.Player{line(0, 1, 30), line(1, 2, 3)}}, ""},
		{"not exact", []string{"player-a", "player-b"}, score.Result{Done: true, Players: []score.Player{line(1, 1, 30)}}, ""},
		{"somebody unknown", []string{"player-a", "player-b"}, score.Result{Done: true, Exact: true, Players: []score.Player{line(5, 1, 30)}}, ""},
		{"not over", []string{"player-a", "player-b"}, score.Result{Players: []score.Player{line(1, 1, 30)}}, ""},
	} {
		f := &scripted{res: c.res}
		s, al, got := counted(t, f, c.accounts...)
		s.play(al)
		now := time.Now()
		s.count(now)
		s.count(now.Add(resultAfter / 2))
		if len(got) != 0 {
			t.Error(c.what, "too soon")
		}
		s.count(now.Add(resultAfter))
		s.count(now.Add(2 * resultAfter))
		text := ""
		select {
		case e := <-got:
			text = fmt.Sprint(e)
		case <-time.After(50 * time.Millisecond):
		}
		if text != c.want || len(got) != 0 {
			t.Errorf("%s: %q, want %q", c.what, text, c.want)
		}
		s.dir.Remove(al.Session)
		if s.count(now.Add(3 * resultAfter)); len(s.tallies) != 0 {
			t.Error(c.what, "still remembered")
		}
	}
}

// The session may be over before the result was read.
func TestTallyAfterTheSession(t *testing.T) {
	f := &scripted{res: score.Result{Done: true, Exact: true, Players: []score.Player{{Slot: 1, Place: 1, Points: 3}, {Slot: 0, Place: 2}}}}
	s, al, got := counted(t, f, "player-a", "player-b")
	s.play(al)
	s.count(time.Now())
	s.dir.Remove(al.Session)
	s.count(time.Now().Add(resultAfter))
	select {
	case <-got:
	case <-time.After(time.Second):
		t.Error("lost")
	}
}

// Whatever goes wrong while counting stays there.
func TestTallyNeverDisturbs(t *testing.T) {
	f := &scripted{fail: true}
	s, al, _ := counted(t, f, "player-a", "player-b")
	s.play(al)
	s.play(al)
	if !s.tallies[al].broken {
		t.Error("goes on after a panic")
	}
	f = &scripted{slow: 2 * tooSlow}
	s, al, _ = counted(t, f, "player-a", "player-b")
	for range slowAfter + 100 {
		s.play(al)
	}
	if f.n > slowAfter {
		t.Error("goes on, slow as it is")
	}
	s.count(time.Now())
}

// The real decoder with made up packets of the usual size: what it costs the relay.
func BenchmarkTally(b *testing.B) {
	s := &Server{dir: newDirectory(b.TempDir(), 1, nil, mirrorBot{}), tallies: map[*Allocation]*tally{}, ended: func(Ended) {}}
	s.dir.Allocate("0123456789", "player-a", []lobby.Member{{Account: "player-a", Nonce: 1}, {Account: "player-b", Nonce: 2}}, time.Now().Add(time.Hour))
	al := s.dir.sessions["0123456789"]
	body := make([]byte, 900)
	body[0], body[1] = 4, 2
	block := MakeBlock(1, 2, body)
	b.ReportAllocs()
	for b.Loop() {
		s.note(al, al.Peers[0], 2, block)
	}
}
