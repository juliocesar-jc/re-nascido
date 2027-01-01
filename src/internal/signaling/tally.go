package signaling

import (
	"slices"
	"time"

	"renascido/internal/score"
)

// The result of a match, worked out from what the game that runs it sends to the others (see internal/score). Everything
// here runs on the signaling goroutine, the only one that touches a tally; Ended is called on another one.

// Ended is the result of a match between people, bots left out.
type Ended struct {
	Winner string         // account; "" = a bot, or a tie
	Points map[string]int // by account
}

const (
	resultAfter = 2 * time.Second // the end reaches each player in a packet of its own
	tallyEach   = 250 * time.Millisecond
	slowAfter   = 500                    // packets
	tooSlow     = 200 * time.Microsecond // for each, on average: the relay comes first
)

// follower is what internal/score does; the tests put others in its place.
type follower interface {
	Packet(sender, dest uint32, body []byte, now time.Time)
	Result() score.Result
	Slot(nonce uint32) int
}

var newFollower = func(host uint32) follower { return score.New(host) }

type tally struct {
	match  follower
	host   *Peer
	seen   map[uint32]string // account of each peer the host talked to
	over   time.Time         // when the result showed up
	broken bool
	n      int
	spent  time.Duration
	worst  time.Duration
}

// note counts one packet of the game that runs the match. body is what was sent to dest.
func (s *Server) note(al *Allocation, host *Peer, dest uint32, block []byte) {
	if s.ended == nil {
		return
	}
	t := s.tallies[al]
	if t == nil {
		t = &tally{match: newFollower(host.Nonce), host: host, seen: map[uint32]string{}}
		s.tallies[al] = t
	}
	if t.broken || t.host != host { // another game runs it now: what came before is not known
		t.broken = true
		return
	}
	began := time.Now()
	defer func() {
		if r := recover(); r != nil {
			t.broken, t.match = true, nil
			logf("score: gave up on this match: %v", r)
		}
	}()
	if _, ok := t.seen[dest]; !ok {
		s.dir.mu.Lock()
		if i := slices.IndexFunc(al.Peers, func(p *Peer) bool { return p.Nonce == dest }); i >= 0 {
			t.seen[dest] = al.Peers[i].Account
		}
		s.dir.mu.Unlock()
		if t.seen[dest] == "" {
			return
		}
	}
	t.match.Packet(host.Nonce, dest, BlockBody(block), began)
	took := time.Since(began)
	t.n++
	t.spent += took
	t.worst = max(t.worst, took)
	if t.n >= slowAfter && t.spent/time.Duration(t.n) > tooSlow {
		t.broken, t.match = true, nil
		logf("score: gave up on this match, %v for each packet", t.spent/time.Duration(t.n))
	}
}

// count looks for matches that ended, and forgets the ones whose session did.
func (s *Server) count(now time.Time) {
	for al, t := range s.tallies {
		s.dir.mu.Lock()
		alive := s.dir.sessions[al.Session] == al
		s.dir.mu.Unlock()
		if t.broken {
			if !alive {
				delete(s.tallies, al)
			}
			continue
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.broken, t.match = true, nil
					logf("score: gave up on this match: %v", r)
				}
			}()
			r := t.match.Result()
			switch {
			case !r.Done && !alive:
				delete(s.tallies, al)
			case !r.Done:
			case t.over.IsZero():
				t.over = now
			case now.Sub(t.over) >= resultAfter:
				s.result(t, r)
				t.broken, t.match = true, nil // one result for each session: what follows is compressed against what came before
			}
		}()
	}
}

// result tells of a match that can be trusted. The log has places and points only, to be checked against a photo.
func (s *Server) result(t *tally, r score.Result) {
	who := map[int]string{0: t.host.Account}
	people := 0
	if !t.host.Bot {
		people++
	}
	for nonce, account := range t.seen {
		if slot := t.match.Slot(nonce); slot > 0 {
			who[slot] = account
			if !isBot(account) {
				people++
			}
		}
	}
	e := Ended{Points: map[string]int{}}
	first := 0
	for _, p := range r.Players {
		account, known := who[p.Slot]
		logf("score: slot %d, place %d, %d points, %d+%d kills, %d deaths, bot %v", p.Slot, p.Place, p.Points, p.HumanKills, p.CreatureKills, p.Deaths, isBot(account))
		if !known {
			r.Exact = false
			continue
		}
		if !isBot(account) {
			e.Points[account] = p.Points
		}
		if p.Place == 1 {
			if first++; first == 1 && !isBot(account) {
				e.Winner = account
			} else {
				e.Winner = ""
			}
		}
	}
	logf("score: exact %v, %d people, %d packets, %v each, worst %v", r.Exact, people, t.n, t.spent/time.Duration(max(t.n, 1)), t.worst)
	if r.Exact && people > 1 && len(e.Points) > 0 {
		go s.ended(e)
	}
}
