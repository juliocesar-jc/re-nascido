package takeover

import (
	"encoding/json"
	"sync"

	"renascido/internal/direct"
)

// What two launchers of a group say to each other, on the same link as the game. The first byte is one that the tunnel of
// direct does not use, so a launcher that does not know about this ignores it.
const mark = 0x70

const (
	sayAbout = iota // guest to host: about
	sayPlan         // host to guest: a sealed plan
	sayVote         // I choose you to be the host
	sayEnd          // the server was closed on purpose: the group is over
	sayLeave        // the host leaves: go on without me
	sayOut          // you were sent out
)

const (
	chunk   = 1000 // of the 1100 a piece may have
	maxWait = 32   // messages that came before anyone listened
)

// about is what a guest says about their PC.
type about struct {
	Box []byte `json:"b"`
	Net Net    `json:"w"`
	No  bool   `json:"n,omitempty"` // they do not want to be the next host
}

// Line is a link that carries this besides the game.
type Line struct {
	*direct.Link

	in      sync.Mutex // one message at a time
	got     func(kind byte, body []byte)
	early   []message
	partial []byte

	mu   sync.Mutex
	out  []message
	wake chan struct{}
}

type message struct {
	kind byte
	body []byte
}

// Wire prepares a link. Call it after direct.Serve, Offer or OfferLater and before the link is connected.
func Wire(l *direct.Link) *Line {
	x := &Line{Link: l, wake: make(chan struct{}, 1)}
	game := l.OnPart
	l.OnPart = func(b []byte) {
		if len(b) > 0 && b[0] == mark {
			x.take(b[1:])
		} else if game != nil {
			game(b)
		}
	}
	go x.send()
	return x
}

// take handles a piece: kind, whether it is the last one, bytes.
func (x *Line) take(b []byte) {
	if len(b) < 2 {
		return
	}
	x.in.Lock()
	defer x.in.Unlock()
	if x.partial = append(x.partial, b[2:]...); len(x.partial) > maxPlan {
		x.partial = nil
		return
	}
	if b[1] == 0 {
		return
	}
	m := message{b[0], x.partial}
	x.partial = nil
	if x.got != nil {
		x.got(m.kind, m.body)
	} else if len(x.early) < maxWait {
		x.early = append(x.early, m)
	}
}

// listen sends the messages to f from now on, beginning with the ones nobody heard. f must not wait for anything.
func (x *Line) listen(f func(kind byte, body []byte)) {
	x.in.Lock()
	defer x.in.Unlock()
	x.got = f
	for _, m := range x.early {
		f(m.kind, m.body)
	}
	x.early = nil
}

// say leaves a message to be sent. A plan takes the place of one that did not leave yet.
func (x *Line) say(kind byte, body []byte) {
	x.mu.Lock()
	n := len(x.out)
	if kind == sayPlan && n > 0 && x.out[n-1].kind == sayPlan {
		x.out[n-1].body = body
	} else {
		x.out = append(x.out, message{kind, body})
	}
	x.mu.Unlock()
	select {
	case x.wake <- struct{}{}:
	default:
	}
}

func (x *Line) tell(kind byte, v any) { b, _ := json.Marshal(v); x.say(kind, b) }

func (x *Line) send() {
	select {
	case <-x.Connected():
	case <-x.Done():
		return
	}
	for {
		x.mu.Lock()
		all := x.out
		x.out = nil
		x.mu.Unlock()
		for _, m := range all {
			for b := m.body; ; b = b[chunk:] {
				last := len(b) <= chunk
				p := []byte{mark, m.kind, 0}
				if last {
					p[2] = 1
				}
				if x.SendPart(append(p, b[:min(len(b), chunk)]...)) != nil {
					return
				}
				if last {
					break
				}
			}
		}
		select {
		case <-x.wake:
		case <-x.Done():
			return
		}
	}
}
