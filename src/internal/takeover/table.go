package takeover

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"renascido/internal/direct"
)

// meet looks for one successor in the place it shares with this PC. found is called when their invitation is there. nil =
// it is not there now.
func (p *Person) meet(ctx context.Context, plan *Plan, id string, found func()) *Line {
	at, err := plan.place(p.box, id, p.ID(), p.ID())
	if err != nil {
		again(ctx)
		return nil
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var line *Line
	var late *time.Timer
	defer func() {
		if late != nil {
			late.Stop()
		}
	}()
	side := p.Side(false)
	side.Expect = id
	if _, err = p.JoinAt(ctx, at, side, func(l *direct.Link) error {
		if err := p.Prepare(l, false, id); err != nil {
			return err
		}
		line = Wire(l)
		return nil
	}, func(direct.Found, bool) { // they are there, and later they said yes: the time for the link begins again
		found()
		if late == nil {
			late = time.AfterFunc(linkFor, stop) // or an invitation someone left behind would hold this forever
		} else {
			late.Reset(linkFor)
		}
	}); err != nil {
		return nil
	}
	return line
}

// table is where a successor gathers the others: one place for each, so nobody waits in line.
type table struct {
	p    *Person
	plan *Plan
	stop context.CancelFunc

	mu     sync.Mutex
	here   map[string]*Line
	chosen map[*Line]bool
	group  *Group // once this PC is the host
	closed bool
}

func (p *Person) lay(ctx context.Context, plan *Plan) *table {
	t := &table{p: p, plan: plan, here: map[string]*Line{}, chosen: map[*Line]bool{}}
	// the context of the search ends when this PC wins, and the table goes on
	ctx, t.stop = context.WithCancel(context.WithoutCancel(ctx))
	for _, m := range plan.Members {
		if m.ID != p.ID() {
			go t.wait(ctx, m)
		}
	}
	return t
}

// wait keeps a place for one person: until they are here, and again if they leave before this PC is the host.
func (t *table) wait(ctx context.Context, m Member) {
	at, err := t.plan.place(t.p.box, t.p.ID(), m.ID, t.p.ID())
	if err != nil {
		return
	}
	for ; ctx.Err() == nil; again(ctx) {
		line := t.receive(ctx, at, m)
		if line == nil || !t.arrived(m, line) {
			continue
		}
		select {
		case <-line.Done():
		case <-ctx.Done():
			return
		}
		t.mu.Lock()
		if t.here[m.ID] == line {
			delete(t.here, m.ID)
		}
		delete(t.chosen, line)
		over := t.group != nil // they were here and left
		t.mu.Unlock()
		if over {
			return
		}
	}
}

func (t *table) receive(ctx context.Context, at *direct.Meeting, m Member) *Line {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	in, over := make(chan *Line, 1), make(chan bool)
	go func() {
		defer close(over)
		t.p.HostAt(ctx, at, t.p.Side(true), func() {}, func(r *direct.Request) {
			if r.ID != m.ID || t.p.Prepare(r.Link, true, m.ID) != nil {
				r.Refuse()
				return
			}
			line := Wire(r.Link)
			if r.Accept() != nil {
				r.Link.Close()
				return
			}
			go func() {
				if welcome(ctx, r, line) {
					select {
					case in <- line:
						return
					default:
					}
				}
				line.Close()
			}()
		})
	}()
	select {
	case line := <-in:
		return line
	case <-over: // the board does not answer
	case <-ctx.Done():
	}
	select { // it may have come at the very last moment
	case line := <-in:
		line.Close()
	default:
	}
	return nil
}

// welcome waits for the link. The yes is said again now and then: it carries where this PC is, and the note before it,
// that somebody came, may reach the board later and take its place.
func welcome(ctx context.Context, r *direct.Request, line *Line) bool {
	late, again := time.After(linkFor+2*yesEach), time.NewTicker(yesEach)
	defer again.Stop()
	for {
		select {
		case <-line.Connected():
			return true
		case <-again.C:
			r.Accept() // only says it: the link is already on its way
		case <-line.Done():
			return false
		case <-ctx.Done():
			return false
		case <-late:
			return false
		}
	}
}

func (t *table) arrived(m Member, line *Line) bool {
	line.listen(func(kind byte, _ []byte) {
		if kind == sayVote {
			t.mu.Lock()
			t.chosen[line] = true
			t.mu.Unlock()
		}
	})
	t.mu.Lock()
	closed, g := t.closed, t.group
	if !closed && g == nil {
		t.here[m.ID] = line
	}
	t.mu.Unlock()
	if closed {
		line.Close()
	} else if g != nil {
		sit(g, m, line)
	}
	return !closed
}

// sit puts someone in the new group. What they need to be in the plan is in the old one.
func sit(g *Group, m Member, line *Line) {
	g.Add(m.ID, line)
	if s := g.seat(m.ID); s != nil {
		g.about(s, about{Box: m.Box}) // until they say it themselves, which does not have to wait
		g.mu.Lock()
		s.said = time.Time{}
		g.mu.Unlock()
	}
}

// votes counts who chose this PC and is still here, and which successors are among them. The host that was gone does not
// count: it left no one to be split.
func (t *table) votes() (n int, next []int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, l := range t.here {
		if t.chosen[l] && id != t.plan.Host && l.Up() {
			n++
			if i := slices.Index(t.plan.Next, id); i >= 0 {
				next = append(next, i)
			}
		}
	}
	return n, next
}

// serve hands everyone over to the new group, and keeps the places of the others for a while.
func (t *table) serve(ctx context.Context, g *Group) {
	t.mu.Lock()
	t.group = g
	here := maps.Clone(t.here)
	t.mu.Unlock()
	for id, l := range here { // not with mu: a message of theirs may be waiting for it
		sit(g, *t.plan.member(id), l)
	}
	context.AfterFunc(ctx, t.stop)
	time.AfterFunc(t.p.Timing.Keep, t.stop)
}

func (t *table) close() {
	t.stop()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	for _, l := range t.here {
		l.Close()
	}
}
