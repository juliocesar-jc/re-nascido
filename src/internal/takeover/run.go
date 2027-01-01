package takeover

import (
	"context"
	"slices"
	"sync"
	"time"
)

// Why a Watch ended.
type Why string

const (
	TookOver Why = "took over" // this PC is the host now: Result.Group
	Moved    Why = "moved"     // someone else is: Result.Guest
	Ended    Why = "ended"     // the server was closed on purpose
	SentOut  Why = "sent out"
	Stopped  Why = "stopped" // ctx ended
)

// Result is what came out of a Watch. Whoever gets a Group or a Guest calls Watch on it next: that is how a group goes
// from one host to another and then to the next.
type Result struct {
	Why   Why
	Group *Group
	Guest *Guest
}

const (
	tick      = 250 * time.Millisecond
	askOnline = 4 * time.Second
	yesEach   = 5 * time.Second
	linkFor   = 45 * time.Second // from finding someone to their yes, and from that to the link
)

// watched is what run needs to know of who hosted until now.
type watched struct {
	plan func() *Plan
	up   func() bool
	over func() (w Why, leaves bool) // nil = never
	old  func()                      // lets go of it
	look bool                        // when the host comes back late, look for a while whether the others went on already
}

func (p *Person) run(ctx context.Context, w watched) Result {
	var (
		turns  *Turns
		e      *episode
		said   = Move{Rest, -1, false}
		until  time.Time // the host is back, and the search goes on until then. zero = it does not
		net    = &internet{ok: true}
		ticker = time.NewTicker(tick)
	)
	defer ticker.Stop()
	drop := func() {
		if e != nil {
			e.end()
			e = nil
		}
	}
	defer drop()
	for ; ; <-ticker.C {
		if ctx.Err() != nil {
			return Result{Why: Stopped}
		}
		leaves := false
		if w.over != nil {
			var why Why
			if why, leaves = w.over(); why != "" {
				return Result{Why: why}
			}
		}
		v := View{HostUp: w.up(), Leaves: leaves}
		if !until.IsZero() && (!v.HostUp || leaves) { // gone again: it all begins anew, with the plan of now
			drop()
			turns, until = nil, time.Time{}
		}
		if e == nil && (turns == nil || v.HostUp) { // once the host is gone, the plan is the one that was here
			plan := w.plan()
			if plan == nil {
				continue
			}
			if turns == nil || v.HostUp && turns.plan != plan {
				turns = newTurns(plan, p.ID(), p.Timing)
			}
			turns.allow(p.May(), p.ID())
		}
		if v.HostUp && !leaves {
			net.reset()
		}
		v.Online = v.HostUp || net.check(ctx, p.Online)
		if e != nil {
			e.see(&v)
		}
		late := turns.patient(time.Now())
		m := turns.step(time.Now(), v)
		if m.Do != said.Do || m.To != said.To {
			said = m
			id := ""
			if m.To >= 0 {
				id = turns.plan.Next[m.To]
			}
			p.Say(m.Do, id)
		}
		if m.Do == Rest && e != nil && w.look && late {
			// It was away for so long that the others may have another host by now, and who goes back at once stays behind
			// with the old one. Only somebody who is the host already counts: nobody is chosen from here.
			until = time.Now().Add(p.Timing.Turn)
			e.gather(false)
		}
		if m.Do == Rest && e != nil && time.Now().Before(until) {
			if n := e.settled(true); n != nil {
				w.old()
				return Result{Why: Moved, Guest: n}
			}
			continue
		}
		until = time.Time{}
		switch m.Do {
		case Rest, Lost:
			drop()
			continue
		case Wait:
			if e != nil {
				e.look(-1, false)
				e.gather(false)
			}
			continue
		}
		if e == nil {
			e = p.episode(ctx, turns.plan)
		}
		if n := e.settled(turns.patient(time.Now())); n != nil {
			w.old()
			return Result{Why: Moved, Guest: n}
		}
		if m.Do == Win {
			w.old()
			return Result{Why: TookOver, Group: e.win(ctx)}
		}
		e.gather(m.Do == Host)
		e.look(m.To, m.Vote)
	}
}

// internet remembers whether this PC is online, asking now and then without holding anyone up. Two failures in a row
// make it offline.
type internet struct {
	mu     sync.Mutex
	ok     bool
	bad    int
	asked  time.Time
	asking bool
}

func (n *internet) reset() { n.mu.Lock(); n.ok, n.bad = true, 0; n.mu.Unlock() }

func (n *internet) check(ctx context.Context, ask func(context.Context) bool) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	every := askOnline
	if n.bad > 0 {
		every = time.Second
	}
	if !n.asking && time.Since(n.asked) > every {
		n.asking = true
		go func() {
			ok := ask(ctx)
			n.mu.Lock()
			n.asking, n.asked = false, time.Now()
			if ok {
				n.bad = 0
			} else {
				n.bad++
			}
			n.ok = n.bad < 2
			n.mu.Unlock()
		}()
	}
	return n.ok
}

// episode is one time without the host: the search for one successor at a time and, when this PC is one of them, the table
// where the others are gathered.
type episode struct {
	p    *Person
	plan *Plan
	ctx  context.Context
	stop context.CancelFunc

	to    int // whom it looks for, -1 = nobody
	leave context.CancelFunc
	table *table

	mu    sync.Mutex
	found bool  // they left an invitation
	line  *Line // to them, nil = none yet
	voted bool
	new   *Guest // they said that they are the host now
	kept  bool   // and this PC goes on with them
}

func (p *Person) episode(ctx context.Context, plan *Plan) *episode {
	e := &episode{p: p, plan: plan, to: -1, leave: func() {}}
	e.ctx, e.stop = context.WithCancel(ctx)
	return e
}

// again waits a moment before another try. false = it is over.
func again(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(time.Second):
		return true
	}
}

// look goes after one successor, and no other: nobody else learns where this PC is. The one of before loses the link, so
// it does not count on this PC. vote tells them that this PC is with them.
func (e *episode) look(to int, vote bool) {
	if to != e.to {
		e.leave()
		e.mu.Lock()
		if e.line != nil {
			e.line.Close()
		}
		e.found, e.line, e.voted, e.new = false, nil, false, nil
		e.mu.Unlock()
		e.to, e.leave = to, func() {}
		if to >= 0 {
			var ctx context.Context
			ctx, e.leave = context.WithCancel(e.ctx)
			go e.seek(ctx, e.plan.Next[to])
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if vote && !e.voted && e.line != nil {
		e.voted = true
		e.line.say(sayVote, nil)
	}
}

// seek looks for one successor until there is a link, and again when it ends.
func (e *episode) seek(ctx context.Context, id string) {
	mine := func(f func()) bool { // unless this PC went after another
		e.mu.Lock()
		defer e.mu.Unlock()
		if ctx.Err() != nil {
			return false
		}
		f()
		return true
	}
	for ; ctx.Err() == nil; again(ctx) {
		line := e.p.meet(ctx, e.plan, id, func() { mine(func() { e.found = true }) })
		if line == nil {
			mine(func() { e.found = false })
			continue
		}
		if !mine(func() { e.line, e.voted = line, false }) {
			line.Close()
			return
		}
		line.listen(func(kind byte, body []byte) {
			if kind != sayPlan {
				return
			}
			n, err := open(body, e.p.ID())
			if err != nil || n.Host != id || n.after(e.plan) != nil {
				return
			}
			mine(func() {
				if e.new != nil && e.new.line == line {
					e.new.Take(body)
				} else {
					e.new = &Guest{p: e.p, host: id, line: line, up: line.Up, plan: n}
				}
			})
		})
		select {
		case <-ctx.Done(): // whoever ended this has the link now
			return
		case <-line.Done():
			mine(func() { e.found, e.line, e.new = false, nil, nil }) // it may have been the host for a moment
		}
	}
}

// see is how the search and the table are.
func (e *episode) see(v *View) {
	e.mu.Lock()
	v.Found, v.With = e.found, e.line != nil && e.line.Up()
	e.mu.Unlock()
	if e.table != nil {
		v.Votes, v.Here = e.table.votes()
	}
}

// settled is this PC as a guest of the new host, once there is one. Not ready: whoever says so has to wait, because the
// host may still come back.
func (e *episode) settled(ready bool) *Guest {
	if !ready {
		return nil
	}
	e.mu.Lock()
	g := e.new
	e.kept = g != nil
	e.mu.Unlock()
	if g != nil {
		g.hear()
	}
	return g
}

// gather opens or closes the table of this PC.
func (e *episode) gather(on bool) {
	if on == (e.table != nil) {
		return
	}
	if on {
		e.table = e.p.lay(e.ctx, e.plan)
		return
	}
	e.table.close()
	e.table = nil
}

// win makes this PC the host of everyone at the table, and waits for the others there.
func (e *episode) win(ctx context.Context) *Group {
	old := e.plan
	g := e.p.group(Plan{Party: old.Party, Term: old.Term + 1, Out: slices.Clone(old.Out), Rules: old.Rules})
	e.table.serve(ctx, g)
	e.table = nil
	return g
}

// end leaves everything but the link to a new host.
func (e *episode) end() {
	e.gather(false)
	e.leave()
	e.stop()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.line != nil && !e.kept {
		e.line.Close()
	}
}
