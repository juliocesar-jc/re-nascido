package tracker

import (
	"math"
	"time"
)

// In the middle of a frame the game moves a body to try things out, against a wall or a rail most of all, and puts it
// back before drawing: read from outside, a body is now and then ten or twenty metres away for a few milliseconds. The
// bots give the game back the place they read whenever a body is not theirs to move (hit, dying, holding a victim), so one
// such reading was enough to send the body there for good, with whoever it was holding.

const (
	stride  = 2.0 // m a body goes between two looks, 0.1 s apart, at the most: a Tyrant's charge covers 1.5
	retries = 6
	retryIn = 5 * time.Millisecond
	stands  = 3 // looks in a row that have to find a body where it leapt to
)

type place struct {
	name  string
	at    [3]float64
	doubt *[3]float64 // where it was at the last look, if that was not believed,
	times int         // and for how many looks in a row
}

// steady is the last place of each body that was believed, by slot.
type steady map[int]*place

func apart(a, b [3]float64) float64 { return math.Hypot(math.Hypot(a[0]-b[0], a[1]-b[1]), a[2]-b[2]) }

// pos reads where a body is. A leap is read again a few times; if it stands, it counts only when the next two looks find
// the body there too: held against a wall it goes back and forth for a good part of a second.
func (s steady) pos(slot int, name string, read func() ([3]float64, bool), sleep func(time.Duration)) ([3]float64, bool) {
	p, ok := read()
	if !ok {
		return p, false
	}
	l := s[slot]
	if l == nil || l.name != name { // a new body: two readings in a row have to agree
		for i := 0; i < retries; i++ {
			sleep(retryIn)
			q, ok := read()
			if !ok {
				break
			}
			same := apart(p, q) <= stride
			if p = q; same {
				break
			}
		}
		s[slot] = &place{name: name, at: p}
		return p, true
	}
	for i := 0; i < retries && apart(p, l.at) > stride; i++ {
		sleep(retryIn)
		if q, ok := read(); ok {
			p = q
		}
	}
	if apart(p, l.at) > stride {
		if l.doubt == nil || apart(p, *l.doubt) > stride {
			l.times = 0
		}
		if l.times++; l.times < stands {
			l.doubt = &p
			return l.at, true
		}
	}
	l.at, l.doubt, l.times = p, nil, 0
	return p, true
}
