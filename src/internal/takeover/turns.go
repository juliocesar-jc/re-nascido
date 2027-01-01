package takeover

import (
	"slices"
	"time"
)

// Timing is how long each thing waits.
type Timing struct {
	Look     time.Duration // the host silent for this long: look for each other already. It harms nobody
	Patience time.Duration // and for this long: take over. Until then direct.Link.Reunite may bring the host back
	Find     time.Duration // for a successor to give a sign of being there. Twice that from the second time around
	Turn     time.Duration // from beginning to look for one that is there to the link; and a successor's own time
	Hold     time.Duration // with one that does not become the host
	Few      time.Duration // the host silent for this long: one vote is enough
	End      time.Duration // and for this long: nobody managed to
	Keep     time.Duration // how long a new host waits for who is missing, and an old one looks for its group
}

// Usual is measured on the real board. A meeting takes about 20 seconds there, up to 40 on a bad day, and it begins long
// before anyone may take over. Reunite begins 10 seconds after the silence, so it has 15 before that. A
// successor who is there gives the sign in 10 to 18 seconds: who gives up sooner goes around the whole list before coming
// back. To a PC behind a hard router the link takes up to 55 seconds, counting the meeting. With a shorter turn the group
// went to the next one, whom somebody there might not reach at all.
var Usual = Timing{Look: 5 * time.Second, Patience: 25 * time.Second, Find: 25 * time.Second, Turn: 65 * time.Second, Hold: 45 * time.Second,
	Few: 140 * time.Second, End: 4 * time.Minute, Keep: 10 * time.Minute}

// Do is what a launcher does now.
type Do int

const (
	Rest Do = iota // the host is there
	Wait           // silent, but for too little time, or it is this PC that has no internet, or nobody can take over
	Seek           // look for a successor
	Host           // gather the others here, and look for another successor when it is not this PC's time
	Win            // enough people chose this PC: it is the host now
	Lost           // nobody managed to. The host may still come back
)

// View is what this PC sees at one moment. Successors are named by their place in the plan.
type View struct {
	Online bool // this PC has internet
	HostUp bool
	Leaves bool  // the host said it leaves and the others go on
	Found  bool  // the one this PC looks for left an invitation
	With   bool  // and there is a link to them
	Votes  int   // people who chose this PC
	Here   []int // the successors among them
}

// Move is the answer to a View. To is the only one this PC looks for, and so the only one that may learn where it is; -1
// = nobody. Vote is whether this PC chooses them.
type Move struct {
	Do   Do
	To   int
	Vote bool
}

// Turns decides what one PC does while the host is gone. It has no clock and touches nothing, so the tests can play a
// whole group with it.
//
// Each PC goes down the list of successors at its own pace, one at a time: past who gives no sign soon, and waiting with
// who is there. A successor gathers people all the time and, when its own time comes in the list, stays with them.
//
// Two servers for one group are avoided by votes, not by clocks: each PC chooses one successor at a time, and nobody
// becomes the host without more than half of who was left. Someone who only lost the host because of their own internet,
// or a few who did, stay without the votes, and go back when the host answers. After Few one vote is enough, for a group
// in which most people left at once with the host.
//
// A host who was lost goes after the others no sooner than they may have gone on, and never when there was only one: that
// one alone could say anything.
type Turns struct {
	Timing
	plan   *Plan
	next   int  // how many successors
	mine   int  // this PC's place among them, -1 = none
	others int  // people besides this PC and the host that is gone
	former bool // this PC is the host the others lost: it only looks

	since   time.Time // the silence began; zero = none
	leaving bool
	to      int // place in the list where this PC is now, mine = its own time, -1 = not looking
	began   time.Time
	with    bool // there was a link to it
	came    bool // its own time came once
	again   bool // the whole list was tried
}

// newTurns is for one plan.
func newTurns(p *Plan, me string, t Timing) *Turns {
	return &Turns{Timing: t, plan: p, next: len(p.Next), mine: slices.Index(p.Next, me), others: len(p.Members) - 2, former: p.Host == me, to: -1}
}

// needs is how many votes make a host: with its own, more than half of who was left.
func (t *Turns) needs(silent time.Duration) int {
	if silent >= t.Few {
		return 1
	}
	return max(1, (t.others+1)/2)
}

// allow says whether this PC may become the host, whatever the plan says.
func (t *Turns) allow(may bool, me string) {
	if t.mine = -1; may {
		t.mine = slices.Index(t.plan.Next, me)
	}
}

// patient tells whether the host was silent here for long enough to go on with another one.
func (t *Turns) patient(now time.Time) bool {
	return !t.since.IsZero() && now.Sub(t.since) >= t.Patience
}

func (t *Turns) step(now time.Time, v View) Move {
	if v.Leaves && !t.leaving {
		t.leaving = true
		t.since = now.Add(-t.Patience)
	}
	if v.HostUp && !t.leaving {
		t.since, t.to, t.came, t.again = time.Time{}, -1, false, false
		return Move{Rest, -1, false}
	}
	if t.since.IsZero() {
		t.since = now
	}
	if !v.Online { // the host may be fine: this PC could not know. The silence counts again from when the internet is back
		t.since, t.to, t.came, t.again = now, -1, false, false
		if t.leaving {
			t.since = now.Add(-t.Patience)
		}
		return Move{Wait, -1, false}
	}
	silent := now.Sub(t.since)
	switch {
	case t.former && silent > t.Keep || !t.former && silent >= t.End:
		return Move{Lost, -1, false}
	case t.next == 0 || t.others < 1: // nobody to follow or to gather: only the host coming back helps
		return Move{Wait, -1, false}
	case silent < min(t.Look, t.Patience) || t.former && silent < t.Patience:
		return Move{Wait, -1, false}
	}
	moved := t.move(now, v)
	if t.mine < 0 {
		return Move{Seek, t.to, v.With && !moved}
	}
	if t.to == t.mine {
		t.came = true
	}
	// after a move it wins in the next step at the earliest, when whom it was with knows that it left
	if !moved && t.came && !v.With && silent >= t.Patience && v.Votes >= t.needs(silent) {
		return Move{Win, -1, false}
	}
	if t.to == t.mine {
		return Move{Host, -1, false}
	}
	return Move{Host, t.to, v.With && !moved}
}

// move goes on in the list when it is time to.
func (t *Turns) move(now time.Time, v View) bool {
	goTo := func(n int) bool {
		t.again = t.again || t.to >= 0 && n == 0
		t.to, t.began, t.with = n, now, false
		return true
	}
	if t.to < 0 {
		return goTo(0)
	}
	if t.next == 1 {
		return false
	}
	on := (t.to + 1) % t.next
	spent, find := now.Sub(t.began), t.Find
	if t.again { // the board is slow for somebody
		find *= 2
	}
	switch {
	case t.to == t.mine && t.mine > 0: // the others went to the one before, or are on the way here, and it gathers all the time
		return spent >= t.Turn/2 && goTo(on)
	case t.to == t.mine:
		return spent >= t.Turn && goTo(on)
	case t.mine >= 0 && t.mine < t.to && slices.Contains(v.Here, t.to): // each was going to the other
		return goTo(t.mine)
	case v.With && !t.with:
		t.with, t.began = true, now
	case v.With:
		return spent >= t.Hold && goTo(on)
	case t.with: // it gave up, or went silent
		return goTo(on)
	case spent >= t.Turn || !v.Found && spent >= find:
		return goTo(on)
	}
	return false
}
