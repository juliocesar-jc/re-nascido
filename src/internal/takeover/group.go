package takeover

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"renascido/internal/direct"
)

// Person is this PC, for as long as the program runs.
type Person struct {
	Me Signer
	// Net is how the internet of this PC is, as far as it is known now. nil = easy.
	Net func() Net
	// Side makes a new link to meet someone, as for a short code.
	Side func(host bool) direct.Side
	// Prepare gets each link of a takeover before it is used, with who is on the other side: direct.Serve when this PC
	// hosts, direct.OfferLater when not. An error leaves that person out. nil = nothing to prepare.
	Prepare func(l *direct.Link, host bool, id string) error
	// Trust tells whether someone may be the next host, when this PC is the one hosting. nil = everyone.
	Trust func(id string) bool
	// May tells whether this PC may be the next host of somebody's group. It is told to who hosts, see Guest.Tell. nil = yes.
	May func() bool
	// Online tells whether this PC has internet at all. nil = asks the public servers.
	Online func(context.Context) bool
	// HostAt and JoinAt meet people in a place of the board. nil = Host and Join of the Meeting.
	HostAt func(ctx context.Context, m *direct.Meeting, s direct.Side, ready func(), came func(*direct.Request)) error
	JoinAt func(ctx context.Context, m *direct.Meeting, s direct.Side, prepare func(*direct.Link) error, news func(direct.Found, bool)) (*direct.Link, error)
	// Say is told what is going on, and whom this PC looks for ("" = nobody). It must not wait for anything. nil = nobody.
	Say    func(do Do, id string)
	Timing Timing

	box *ecdh.PrivateKey
}

// Ready checks what is missing and makes the key of this group. Call it once, before anything else.
func (p *Person) Ready() error {
	if p.Me == nil || p.Side == nil {
		return errors.New("takeover: a person needs a key and a way to make links")
	}
	if p.Timing == (Timing{}) {
		p.Timing = Usual
	}
	if p.Prepare == nil {
		p.Prepare = func(*direct.Link, bool, string) error { return nil }
	}
	if p.Online == nil {
		p.Online = online
	}
	if p.Net == nil {
		p.Net = func() Net { return Net{} }
	}
	if p.HostAt == nil {
		p.HostAt = func(ctx context.Context, m *direct.Meeting, s direct.Side, ready func(), came func(*direct.Request)) error {
			return m.Host(ctx, s, ready, came)
		}
	}
	if p.JoinAt == nil {
		p.JoinAt = func(ctx context.Context, m *direct.Meeting, s direct.Side, prepare func(*direct.Link) error, news func(direct.Found, bool)) (*direct.Link, error) {
			return m.Join(ctx, s, prepare, news)
		}
	}
	if p.Trust == nil {
		p.Trust = func(string) bool { return true }
	}
	if p.May == nil {
		p.May = func() bool { return true }
	}
	if p.Say == nil {
		p.Say = func(Do, string) {}
	}
	var err error
	p.box, err = ecdh.X25519().GenerateKey(rand.Reader)
	return err
}

// ID is this person's public key, as text.
func (p *Person) ID() string { return p.Me.ID() }

// online asks the public servers for this PC's address.
func online(ctx context.Context) bool {
	l, err := direct.New(direct.Options{})
	if err != nil {
		return false
	}
	defer l.Close()
	_, nat := l.Find(ctx, direct.Servers)
	return nat.Any || nat.IPv6
}

// ---- who hosts

// Group is the host's side while the server is alive: it keeps everyone's plan up to date.
type Group struct {
	p *Person

	mu     sync.Mutex
	plan   Plan
	sealed []byte
	heir   string
	seats  map[string]*seat
	closed bool
	alone  bool // everyone went silent at once, and no one came back
}

type seat struct {
	Member
	net  Net
	ping int
	line *Line // nil = they came by a network of their own
	no   bool
	up   func() bool
	down time.Time
	said time.Time // when the last about was heard
	next *about    // came too soon after it, and waits
}

const aboutEach = time.Second // each about is a new plan for everybody

// NewGroup begins a group with this PC as the host.
func (p *Person) NewGroup() *Group {
	g := p.group(Plan{Party: random(16), Term: 1})
	g.renew()
	return g
}

func (p *Person) group(plan Plan) *Group {
	plan.Seed = random(16)
	return &Group{p: p, plan: plan, seats: map[string]*seat{}}
}

// Add puts someone who was let in, on a direct link, in the group. They are in the plan as soon as their launcher says
// what it needs, and leave it when they close the link.
func (g *Group) Add(id string, line *Line) {
	s := &seat{Member: Member{ID: id}, line: line, up: line.Up}
	g.sit(s)
	line.listen(func(kind byte, body []byte) {
		var a about
		if kind == sayAbout && json.Unmarshal(body, &a) == nil {
			g.about(s, a)
		}
	})
	go func() {
		<-line.Done()
		g.stand(s)
	}()
}

// Met is Add for someone on the same network (Radmin or the one of the house): the launcher brings what their Hello said
// and takes Sealed to them by its own way. up tells whether they are still there.
func (g *Group) Met(id string, hello []byte, up func() bool) error {
	var a about
	if json.Unmarshal(hello, &a) != nil || len(a.Box) != 32 {
		return errPlan
	}
	g.mu.Lock()
	s := g.seats[id]
	g.mu.Unlock()
	if s == nil || s.line != nil {
		s = &seat{Member: Member{ID: id}, up: up}
		g.sit(s)
	}
	g.about(s, a)
	return nil
}

// Hello is what a guest on the same network gives the host, for Met.
func (p *Person) Hello() []byte {
	b, _ := json.Marshal(p.about())
	return b
}

func (p *Person) about() about { return about{p.box.PublicKey().Bytes(), p.Net(), !p.May()} }

func (g *Group) sit(s *seat) {
	g.mu.Lock()
	old := g.seats[s.ID]
	g.seats[s.ID] = s
	g.let(s.ID)
	g.mu.Unlock()
	if old != nil && old.line != nil && old.line != s.line {
		old.line.Close()
	}
}

func (g *Group) about(s *seat, a about) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.seats[s.ID] != s || len(a.Box) != 32 {
		return
	}
	if wait := aboutEach - time.Since(s.said); wait > 0 {
		if s.next == nil {
			time.AfterFunc(wait, func() {
				g.mu.Lock()
				a := *s.next
				s.next = nil
				g.mu.Unlock()
				g.about(s, a)
			})
		}
		s.next = &a
		return
	}
	if slices.Equal(s.Box, a.Box) && s.net == a.Net && s.no == a.No {
		return
	}
	s.said = time.Now()
	s.Box, s.net, s.no = a.Box, a.Net, a.No
	if s.line != nil {
		s.ping = int(s.line.Stats().Average.Milliseconds())
	}
	g.renew()
}

func (g *Group) stand(s *seat) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.seats[s.ID] != s {
		return
	}
	delete(g.seats, s.ID)
	g.renew()
}

// Leave takes out someone on the same network who went away.
func (g *Group) Leave(id string) {
	if s := g.seat(id); s != nil {
		g.stand(s)
	}
}

func (g *Group) bar(id string) {
	if g.plan.Barred(id) {
		return
	}
	if g.plan.Out = append(slices.Clip(g.plan.Out), g.plan.out(id)); len(g.plan.Out) > maxOut {
		g.plan.Out = g.plan.Out[1:]
	}
}

// Bar takes people out of the plan, and no one who takes over lets them in. Their links are for the launcher to close.
// Let undoes it for one person; coming back in does too.
func (g *Group) Bar(ids ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, id := range ids {
		g.bar(id)
		delete(g.seats, id)
	}
	g.renew()
}

func (g *Group) Let(id string) { g.mu.Lock(); g.let(id); g.renew(); g.mu.Unlock() }

func (g *Group) let(id string) {
	g.plan.Out = slices.DeleteFunc(slices.Clone(g.plan.Out), func(b []byte) bool { return bytes.Equal(b, g.plan.out(id)) })
}

// SendOut is Bar for one person whose link closes now, with a word that says why.
func (g *Group) SendOut(id string) {
	s := g.seat(id)
	g.Bar(id)
	if s != nil && s.line != nil {
		s.line.say(sayOut, nil)
		time.AfterFunc(goodbye, s.line.Close)
	}
}

func (g *Group) seat(id string) *seat { g.mu.Lock(); defer g.mu.Unlock(); return g.seats[id] }

// Has tells whether someone is in the group by this link.
func (g *Group) Has(id string, line *Line) bool { s := g.seat(id); return s != nil && s.line == line }

// Refuses tells whether someone here said that they do not want to be the next host.
func (g *Group) Refuses(id string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.seats[id]
	return s != nil && s.no
}

// Heir is who the host wants to be the next one, "" = no one in special. Rules is what the next server should begin with.
// Setting them again makes a new plan too when the answers of Person.Trust changed.
func (g *Group) Heir(id string) { g.mu.Lock(); g.heir = id; g.renew(); g.mu.Unlock() }

func (g *Group) Rules(r json.RawMessage) error {
	if len(r) > maxRules {
		return errPlan
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.plan.Rules = r
	g.renew()
	return nil
}

// renew makes a new plan and sends it to everyone. The caller holds mu.
func (g *Group) renew() {
	if g.closed {
		return
	}
	n := &g.plan
	n.Serial++
	n.Host = g.p.ID()
	n.Members = []Member{{ID: n.Host, Box: g.p.box.PublicKey().Bytes()}}
	var all []one
	for _, s := range g.seats {
		if s.Box != nil && len(n.Members) < maxMembers {
			n.Members = append(n.Members, s.Member)
			all = append(all, one{s.ID, s.net, s.ping, s.no})
		}
	}
	slices.SortFunc(n.Members[1:], func(a, b Member) int { return strings.Compare(a.ID, b.ID) })
	n.Next = order(all, g.heir, g.p.Trust)
	g.sealed = n.seal(g.p.Me)
	for _, s := range g.seats {
		if s.Box != nil && s.line != nil {
			s.line.say(sayPlan, g.sealed)
		}
	}
}

// Sealed is the plan now, for who is on the same network.
func (g *Group) Sealed() []byte { g.mu.Lock(); defer g.mu.Unlock(); return g.sealed }

// Plan is a copy of the plan now.
func (g *Group) Plan() *Plan { g.mu.Lock(); defer g.mu.Unlock(); return g.copy() }

func (g *Group) copy() *Plan {
	p := g.plan
	p.Members, p.Next, p.Out = slices.Clone(p.Members), slices.Clone(p.Next), slices.Clone(p.Out)
	return &p
}

// goodbye is for the last words to get there before the link closes.
const goodbye = 700 * time.Millisecond

// Close ends the server on purpose. on = the others go on without this PC, at once; otherwise the group is over.
func (g *Group) Close(on bool) {
	kind := byte(sayEnd)
	if on {
		kind = sayLeave
	}
	g.mu.Lock()
	g.closed = true
	var lines []*Line
	for _, s := range g.seats {
		if s.line != nil {
			lines = append(lines, s.line)
		}
	}
	g.mu.Unlock()
	for _, l := range lines {
		l.say(kind, nil)
	}
	if len(lines) > 0 {
		time.Sleep(goodbye)
	}
	for _, l := range lines {
		l.Close()
	}
}

// someone tells whether anybody is still here. Who was away for long and is back may have left something on the board
// while looking for a new host, so the places change.
func (g *Group) someone() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	any, back := false, false
	for _, s := range g.seats {
		switch up := s.up(); {
		case up && !s.down.IsZero():
			back = back || time.Since(s.down) > g.p.Timing.Patience
			s.down = time.Time{}
			any = true
		case up:
			any = true
		case s.down.IsZero():
			s.down = time.Now()
		}
	}
	if back {
		g.plan.Seed = random(16)
		g.renew()
	}
	if len(g.seats) == 0 { // whoever left with a goodbye says nothing about this PC, unless they had all vanished before
		return !g.alone
	}
	g.alone = !any
	return any
}

// Watch looks after the group until ctx ends. It returns Moved if this PC was the one that lost its internet and the
// others went on with another host.
func (g *Group) Watch(ctx context.Context) Result {
	return g.p.run(ctx, watched{plan: g.Plan, up: g.someone, old: func() {
		g.mu.Lock()
		g.closed = true
		seats := g.seats
		g.seats = map[string]*seat{}
		g.mu.Unlock()
		for _, s := range seats {
			if s.line != nil {
				s.line.Close()
			}
		}
	}})
}

// Again begins another group in the place of one that Moved, for a host who stays with who is still here.
func (g *Group) Again() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.plan = Plan{Party: random(16), Seed: random(16), Term: 1}
	g.closed, g.alone = false, false
	g.renew()
}

// ---- who joined

// Guest is the side of who is in someone's server.
type Guest struct {
	p    *Person
	host string
	line *Line // nil = by a network of their own
	up   func() bool

	mu     sync.Mutex
	plan   *Plan
	why    Why
	leaves bool
}

// Join begins to follow the host of a direct link. host is their key, as direct.Found proved it.
func (p *Person) Join(host string, line *Line) *Guest {
	g := &Guest{p: p, host: host, line: line, up: line.Up}
	g.hear()
	return g
}

// JoinNear is Join for a host on the same network. Take brings each plan; up tells whether the host answers.
func (p *Person) JoinNear(host string, up func() bool) *Guest {
	return &Guest{p: p, host: host, up: up}
}

func (g *Guest) hear() {
	g.line.listen(func(kind byte, body []byte) {
		g.mu.Lock()
		defer g.mu.Unlock()
		switch kind {
		case sayPlan:
			g.take(body)
		case sayEnd:
			g.why = Ended
		case sayOut:
			g.why = SentOut
		case sayLeave:
			g.leaves = true
		}
	})
	g.Tell()
}

// Tell says again how this PC is, when the answer of Person.May changed. Who came by another network gives Hello again.
func (g *Guest) Tell() {
	if g.line != nil {
		g.line.tell(sayAbout, g.p.about())
	}
}

// Take gets a plan that came by the launcher's own way.
func (g *Guest) Take(sealed []byte) error { g.mu.Lock(); defer g.mu.Unlock(); return g.take(sealed) }

func (g *Guest) take(sealed []byte) error {
	n, err := open(sealed, g.p.ID())
	if err != nil {
		return err
	}
	if n.Host != g.host {
		return errPlan
	}
	if g.plan != nil {
		if err := n.after(g.plan); err != nil {
			return err
		}
	}
	g.plan = n
	return nil
}

// Over notes that the host closed the server on purpose, or sent this person out, when that came by the launcher's own way.
func (g *Guest) Over(w Why) { g.mu.Lock(); g.why = w; g.mu.Unlock() }

// Plan is the plan now, nil = none came yet.
func (g *Guest) Plan() *Plan { g.mu.Lock(); defer g.mu.Unlock(); return g.plan }

// Line is the link to the host, nil when there is none.
func (g *Guest) Line() *Line { return g.line }

// Watch follows the plan until the group moves, ends, or ctx does.
func (g *Guest) Watch(ctx context.Context) Result {
	return g.p.run(ctx, watched{plan: g.Plan, up: g.up, look: true, over: func() (Why, bool) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.why == "" && !g.leaves && g.line != nil {
			select {
			case <-g.line.Done(): // a goodbye with no reason
				g.why = Ended
			default:
			}
		}
		return g.why, g.leaves
	}, old: func() {
		if g.line != nil {
			g.line.Close()
		}
	}})
}
