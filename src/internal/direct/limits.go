package direct

import (
	"net/netip"
	"slices"
	"sync"
	"time"
)

// Who joins says where they are, and this PC sends there before anybody has answered: to somebody who lies it is a way to
// make this PC send to a third party, or spend its memory on people who never come. So what goes out with no answer is
// counted, and only a few links at a time may open the many sockets of spread.
//
// Anybody can come back with another key and say that they are somewhere else, so strangers can use up what there is for
// strangers. Half of it is only for people this PC knows (Link.Known), who also go first in the line for the sockets.

const (
	maxFans      = 2
	fanFor       = 30 * time.Second // when others wait for a turn: longer than guessEach, so the other side guesses in every turn
	fanFriend    = 3                // turns with no answer, and somebody known goes behind the strangers who had none
	sameIP       = 2                // addresses of one IP in a code
	shotsFriend  = 12000            // for a link of somebody known: 15 times guessOn
	shotsPlace   = 4000             // for one IP, from all the strangers who say that they are there. 9 in 10 need fewer than 600
	shotsEach    = 5                // more of both, in each second
	shotsHalf    = 20000            // for all the links
	shotsHalfAll = 10               // more, in each second
	maxPlaces    = 1000
)

// bucket lets burst through at once, and after that so many a second.
type bucket struct {
	n  float64
	at time.Time
}

func (b *bucket) fill(now time.Time, burst, second float64) bool {
	if b.at.IsZero() {
		b.n = burst
	} else {
		b.n = min(burst, b.n+max(0, now.Sub(b.at).Seconds())*second)
	}
	b.at = now
	return b.n >= 1
}

func (b *bucket) take(now time.Time, burst, second float64) bool {
	if !b.fill(now, burst, second) {
		return false
	}
	b.n--
	return true
}

// limits is what all the links of one PC share.
type limits struct {
	mu               sync.Mutex
	friends, unknown bucket
	places           map[netip.Addr]*bucket // where strangers say they are
	fans             map[*Link]time.Time    // since when
	waits            []*Link
}

var thisPC limits

// Known says that the other side is somebody this PC knows, and not just anybody with a code. Call it before Connect. A
// link made to join somebody needs no call: this PC chose to go there.
func (l *Link) Known() {
	m := l.opt.limits
	m.mu.Lock()
	l.known = true
	m.mu.Unlock()
}

// shoot tells whether one more packet may go to an IP where nobody answered. The caller holds l.mu.
func (m *limits) shoot(l *Link, to netip.Addr, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	own, all, burst := &l.shots, &m.unknown, float64(shotsFriend)
	if l.known {
		if m.friends.fill(now, shotsHalf, shotsHalfAll) {
			all = &m.friends
		}
	} else {
		burst = shotsPlace
		if own = m.places[to]; own == nil {
			for ip, b := range m.places {
				if len(m.places) >= maxPlaces && now.Sub(b.at) > shotsPlace/shotsEach*time.Second { // as good as new
					delete(m.places, ip)
				}
			}
			if len(m.places) >= maxPlaces {
				return false
			}
			if m.places == nil {
				m.places = map[netip.Addr]*bucket{}
			}
			own = &bucket{}
			m.places[to] = own
		}
	}
	if !own.fill(now, burst, shotsEach) || !all.fill(now, shotsHalf, shotsHalfAll) {
		return false
	}
	own.n--
	all.n--
	return true
}

// met forgets what was sent to an IP: somebody there answered with the right key, so it is no third party. Without this, who
// leaves and comes back a few times in some minutes would find no guesses left.
func (m *limits) met(at netip.Addr) {
	m.mu.Lock()
	delete(m.places, at)
	m.mu.Unlock()
}

// class is who goes first in the line, the lowest: people known, then strangers, then who had a turn and did not come. The
// caller holds mu.
func (l *Link) class(held time.Duration) int {
	switch turns := l.turns + int(held/fanFor); {
	case l.known && turns < fanFriend:
		return 0
	case l.known || turns == 0:
		return 1
	}
	return 2
}

// next is who has the next turn. The caller holds mu.
func (m *limits) next() *Link {
	if len(m.waits) == 0 {
		return nil
	}
	return slices.MinFunc(m.waits, func(a, b *Link) int { return a.class(0) - b.class(0) }) // the first of them
}

// fan asks for a turn to open many sockets, and waits in line for it if there is none: ask again.
func (m *limits) fan(l *Link, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if l.rel.ended() { // or it would be in line forever, see done
		return false
	}
	if !slices.Contains(m.waits, l) {
		m.waits = append(m.waits, l)
	}
	if len(m.fans) >= maxFans || m.next() != l {
		return false
	}
	m.leave(l)
	if m.fans == nil {
		m.fans = map[*Link]time.Time{}
	}
	m.fans[l] = now
	return true
}

// over tells whether it is time to let somebody else have the turn.
func (m *limits) over(l *Link, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.next()
	if w == nil || len(m.fans) < maxFans {
		return false
	}
	held := now.Sub(m.fans[l])
	mine, theirs := l.class(held), w.class(0)
	if theirs > mine || theirs == mine && held <= fanFor {
		return false
	}
	l.turns += int(held / fanFor)
	return true
}

// done gives up the turn, or the place in line. met = they came.
func (m *limits) done(l *Link, met bool) {
	m.mu.Lock()
	delete(m.fans, l)
	m.leave(l)
	if met {
		l.turns = 0
	}
	m.mu.Unlock()
}

func (m *limits) leave(l *Link) {
	m.waits = slices.DeleteFunc(m.waits, func(x *Link) bool { return x == l })
}

// few leaves out of a code the addresses of one IP that are too many. The surest ones are the first, see Code.
func few(all []netip.AddrPort) (r []netip.AddrPort) {
	n := map[netip.Addr]int{}
	for _, a := range all {
		ip := a.Addr().Unmap()
		if n[ip]++; n[ip] <= sameIP {
			r = append(r, a)
		}
	}
	return r
}
