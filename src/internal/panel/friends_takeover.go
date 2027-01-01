package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"renascido/internal/direct"
	"renascido/internal/hub"
	"renascido/internal/hub/hubhttp"
	"renascido/internal/logx"
	"renascido/internal/takeover"
)

// When the PC of who hosts is gone, somebody else goes on with the server and the others land there by themselves (see
// internal/takeover, which finds out who and makes the links). Here is what the rest of the panel does in each case:
//
//   - this PC takes over: the visit becomes a hosting, that begins with what the last View said of the old server;
//   - somebody else did: the visit goes on with them, at the same address for the game;
//   - this PC was hosting, lost its internet, and the others went on: the server here ends, and FollowServer is offered. If
//     somebody is still here by another way it does not end by itself: that is for who hosts to say.
//
// Who takes over decides everything about the server from then on: it is closed to new people until they open it, and
// nobody takes over who does not want to (FriendSettings.TakeOver, TakeOverHere).
//
// Only who came by a direct link takes part. Who came by the network of the house or Radmin has a game that looks for
// another PC, and would have to open it again.

// Changed by the tests.
var (
	taking      = takeover.Usual
	hasInternet func(context.Context) bool // nil = asks the public servers
)

const listenFor = 5 * time.Second // for the ports of the tunnel to who hosted before

// succession is this PC's part in it. It goes from one visit to a hosting, and back.
type succession struct {
	p      *Panel
	me     *takeover.Person
	public atomic.Bool // there may be people here that nobody knows
	no     atomic.Bool // see TakeOverHere

	mu      sync.Mutex
	hosting *hosting           // nil = not here, or not yet
	seats   map[string]*linked // before that, by the address each one will have
	tunnels map[*direct.Link]*direct.Tunnel
}

func (p *Panel) newSuccession() *succession {
	s := &succession{p: p, seats: map[string]*linked{}, tunnels: map[*direct.Link]*direct.Tunnel{}}
	s.me = &takeover.Person{Me: p.key(), Prepare: s.prepare, Trust: s.trusts, Online: hasInternet, Say: s.say, Timing: taking,
		Side: func(host bool) direct.Side { return p.side(p.load().PlayerName, host) },
		May:  func() bool { return !s.no.Load() && p.load().Together.TakeOver },
		Net: func() takeover.Net {
			n, _ := p.party.net.Load().(takeover.Net)
			return n
		},
		HostAt: func(ctx context.Context, m *direct.Meeting, d direct.Side, ready func(), came func(*direct.Request)) error {
			return hostMeeting(ctx, m, d, ready, func(r *direct.Request) {
				logx.Log("friends", "takeover: %s asks to come here", short(r.ID))
				came(r)
			})
		},
		JoinAt: func(ctx context.Context, m *direct.Meeting, d direct.Side, prepare func(*direct.Link) error, news func(direct.Found, bool)) (*direct.Link, error) {
			began := time.Now()
			step := func(what string) {
				logx.Log("friends", "takeover: %s %s after %.1f s", short(d.Expect), what, time.Since(began).Seconds())
			}
			l, err := joinMeeting(ctx, m, d, prepare, func(who direct.Found, yes bool) {
				step(map[bool]string{false: "was found and asked", true: "said yes"}[yes])
				news(who, yes)
			})
			if err == nil {
				step("is linked by " + l.Stats().Way)
			} else if ctx.Err() == nil {
				step("did not come: " + err.Error())
			}
			return l, err
		}}
	if err := s.me.Ready(); err != nil {
		logx.Log("friends", "takeover: %v", err)
	}
	return s
}

// short is the beginning of a key, enough to tell people apart in the log.
func short(id string) string { return id[:min(len(id), 6)] }

// trusts tells who may host after this PC. Everybody in a private server was let in by who hosts; in a public one it has
// to be a friend: having been to a server of theirs once is not enough. The heir is chosen by hand, and is not asked for here.
func (s *succession) trusts(id string) bool {
	x := s.p.roster.person(id, "")
	return !x.Blocked && (x.Friend || !s.public.Load())
}

// prepare gets each link of a takeover before it is used.
func (s *succession) prepare(l *direct.Link, host bool, id string) error {
	if s.p.roster.person(id, "").Blocked {
		return errors.New("blocked here")
	}
	if !host {
		t := direct.OfferLater(l)
		s.mu.Lock()
		s.tunnels[l] = t
		s.mu.Unlock()
		go reunite(context.Background(), l) // until it closes
		go func() {
			<-l.Done()
			s.mu.Lock()
			delete(s.tunnels, l)
			s.mu.Unlock()
		}()
		return nil
	}
	l.Known()
	x := &linked{id: id, link: l, patient: true}
	s.mu.Lock()
	h, ip := s.hosting, ""
	for n := 2; h == nil && ip == "" && n < 2+2*maxLinks; n++ {
		at := fmt.Sprintf(placeFmt, n)
		if y := s.seats[at]; y == nil || ended(y.link) {
			s.seats[at], ip = x, at
		}
	}
	s.mu.Unlock()
	if h != nil {
		ip = h.place(x)
	}
	if ip == "" {
		return errors.New("no address left")
	}
	s.p.openPort(context.Background(), l)
	direct.Serve(l, inside, s.p.load().Port, gamePort, ip)
	keep := reunite
	go func() {
		select {
		case <-l.Done():
			return
		case <-l.Connected():
		}
		s.mu.Lock()
		h := s.hosting
		if h == nil {
			x.up = time.Now()
		}
		s.mu.Unlock()
		if h != nil {
			h.mu.Lock()
			x.up = time.Now()
			h.mu.Unlock()
		}
		keep(context.Background(), l)
	}()
	return nil
}

func ended(l *direct.Link) bool {
	select {
	case <-l.Done():
		return true
	default:
		return false
	}
}

// hand gives a new hosting the people already here; nil = it is over.
func (s *succession) hand(h *hosting) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hosting = h
	for ip, x := range s.seats {
		if h != nil && !ended(x.link) {
			h.links[ip] = x
		}
	}
	s.seats = map[string]*linked{}
}

// ---- hosting

// carried is what the members do not know of the server and who takes over has to.
type carried struct {
	Region string `json:"region,omitempty"`
	Open   bool   `json:"open,omitempty"` // anybody could come in, now or before another PC took over
}

// plan keeps what the others follow without this PC up to date with the hub.
func (h *hosting) plan(v *hub.View) {
	if v == nil {
		return
	}
	h.planning.Lock()
	defer h.planning.Unlock()
	h.heirs.public.Store(v.Server.Public || h.open)
	out := h.hub.Unwelcome()
	var bar []string
	for _, id := range out { // the last ones first; the plan only has room for some, and keeps the last it is given
		if !slices.Contains(h.out, id) {
			bar = append(bar, id)
		}
	}
	for _, id := range h.out {
		if !slices.Contains(out, id) {
			h.group.Let(id)
		}
	}
	if h.out = out; len(bar) > 0 {
		slices.Reverse(bar)
		h.group.Bar(bar...)
	}
	h.heir(v)
	at, known := h.hub.Addresses(), ""
	for _, m := range v.Members {
		if h.heirs.trusts(m.ID) {
			known += m.ID
		}
		h.mu.Lock()
		x := h.links[at[m.ID]]
		ok := x != nil && x.line != nil && !x.up.IsZero() && (x.id == "" || x.id == m.ID) && !ended(x.link)
		h.mu.Unlock()
		if ok && !slices.Contains(out, m.ID) && !h.group.Has(m.ID, x.line) {
			h.group.Add(m.ID, x.line)
		}
	}
	h.declined(v)
	if want := v.Heir + " " + known; want != h.planned {
		h.planned = want
		h.group.Heir(v.Heir)
	}
	if b, _ := json.Marshal(carried{h.where(), v.Server.Public || h.open}); string(b) != h.told {
		h.told = string(b)
		h.group.Rules(b)
	}
}

// where is the region the list says.
func (h *hosting) where() string {
	if h.took {
		return h.region
	}
	switch r := h.p.load().Together.Server.Region; r {
	case "":
		return HomeRegion()
	case NoRegion:
		return ""
	default:
		return r
	}
}

// declined takes the choice of who hosts back, when the person does not want it.
func (h *hosting) declined(v *hub.View) {
	if v.Heir == "" || !h.group.Refuses(v.Heir) {
		h.refused = ""
		return
	}
	if v.Heir == h.refused { // an old look at the hub
		return
	}
	h.refused = v.Heir
	h.mu.Lock()
	h.wanted = ""
	h.mu.Unlock()
	h.hub.Do(h.p.key().ID(), hub.Act{Do: hub.MakeHeir})
	h.set(func(st *FriendsState) { st.HeirNo = direct.Found{Name: nameIn(v, v.Heir), ID: v.Heir} })
}

// succeed waits for the case in which the others went on without this PC, which lost its internet for a while.
func (h *hosting) succeed() {
	for {
		r := h.group.Watch(h.ctx)
		if r.Why != takeover.Moved {
			return
		}
		if h.others() {
			h.offer(r.Guest)
			continue
		}
		v := h.leaveTo(r.Guest)
		if v == nil {
			r.Guest.Line().Close()
			return
		}
		select {
		case <-v.ctx.Done():
		case <-r.Guest.Line().Done():
			v.mu.Lock()
			asked := v.back != nil // otherwise they went, and the visit looks after itself
			v.mu.Unlock()
			if asked {
				v.over(hub.Answer{State: hub.Refused, Why: hub.WhyClosed}, "")
			}
		}
		return
	}
}

// others tells whether somebody is here who did not go: by the network of the house or Radmin, or by a link that works.
func (h *hosting) others() bool {
	at := h.hub.Addresses()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.view == nil {
		return false
	}
	for _, m := range h.view.Members {
		ip := at[m.ID]
		if ip == "" || m.Dropped != 0 {
			continue
		}
		if x := h.links[ip]; !strings.HasPrefix(ip, linkNet) || x != nil && x.link.Up() {
			return true
		}
	}
	return false
}

// offer goes on with who is here, and asks who hosts whether they want to go after the others.
func (h *hosting) offer(g *takeover.Guest) {
	logx.Log("friends", "some went on with another host, and some are still here")
	h.planning.Lock()
	h.group.Again()
	h.out, h.planned, h.told = nil, "", ""
	h.planning.Unlock()
	h.mu.Lock()
	old := h.back
	h.back = g
	who := direct.Found{ID: g.Plan().Host}
	who.Name = nameIn(h.view, who.ID)
	h.mu.Unlock()
	if old != nil {
		old.Line().Close()
	}
	h.set(func(st *FriendsState) { st.Elsewhere = who })
	go func() {
		select {
		case <-h.ctx.Done():
		case <-g.Line().Done():
		}
		h.stay(g)
	}()
}

// stay says no to offer, if it is still about g. nil = whatever it is about.
func (h *hosting) stay(g *takeover.Guest) {
	h.mu.Lock()
	b := h.back
	if b == nil || g != nil && b != g {
		h.mu.Unlock()
		return
	}
	h.back = nil
	h.mu.Unlock()
	b.Line().Close()
	h.set(func(st *FriendsState) { st.Elsewhere = direct.Found{} })
}

// StayServer goes on with the server here when FriendsState.Elsewhere asks.
func (p *Panel) StayServer() {
	if h := p.hosting(); h != nil {
		h.stay(nil)
	}
}

// leaveTo ends the server here and leaves this player at the door of the one the others went on with. nil = the server
// here was over already.
func (h *hosting) leaveTo(g *takeover.Guest) *visit {
	p, line := h.p, g.Line()
	p.proc.Lock()
	defer p.proc.Unlock()
	if p.hosting() != h {
		return nil
	}
	host := direct.Found{ID: g.Plan().Host}
	h.mu.Lock()
	host.Name = nameIn(h.view, host.ID)
	h.mu.Unlock()
	logx.Log("friends", "the others went on with another host: the server here ends")
	p.endHosting() // two servers for one group would only split it
	p.setOnline("")
	p.stop()
	h.heirs.hand(nil)
	v := &visit{p: p, heirs: h.heirs, ip: gameIP, link: line.Link, back: g}
	v.ctx, v.stop = context.WithCancel(context.Background())
	b := &p.party
	b.mu.Lock()
	b.reset()
	b.visit = v
	b.st.Phase, b.st.Host, b.st.Private = PhaseReplaced, host, true
	b.changed()
	b.mu.Unlock()
	return v
}

func nameIn(v *hub.View, id string) string {
	if v != nil {
		for _, m := range v.Members {
			if m.ID == id {
				return m.Name
			}
		}
	}
	return ""
}

// FollowServer goes to the server the others went on with. With PhaseReplaced LeaveServer says no; with Elsewhere the
// server here ends for who is still on it, and StayServer says no.
func (p *Panel) FollowServer() error {
	v := p.visiting()
	if h := p.hosting(); h != nil {
		h.mu.Lock()
		g := h.back
		h.back = nil
		h.mu.Unlock()
		if g == nil {
			return &hub.Error{Code: hub.ErrNotHere}
		}
		if v = h.leaveTo(g); v == nil {
			g.Line().Close()
		}
	}
	if v == nil {
		return &hub.Error{Code: hub.ErrNotHere}
	}
	v.mu.Lock()
	g := v.back
	v.back = nil
	v.mu.Unlock()
	if g == nil {
		return &hub.Error{Code: hub.ErrNotHere}
	}
	v.set(func(st *FriendsState) { st.Phase = PhaseLinking })
	go v.move(g)
	return nil
}

// PassServer leaves the server this player hosts to the others: the next one goes on with it at once.
func (p *Panel) PassServer() error {
	if !p.proc.TryLock() {
		return errBusy
	}
	defer p.proc.Unlock()
	h := p.hosting()
	if h == nil {
		return &hub.Error{Code: hub.ErrNotHere}
	}
	if len(h.group.Plan().Next) == 0 {
		return errors.New("Ninguém aqui pode assumir o servidor. Escolha um sucessor, ou feche o servidor para todos")
	}
	p.finish(true)
	p.setOnline("")
	p.stop()
	return nil
}

// ---- on somebody's server

// TakeOverHere says whether this player may be the one who takes this server over, for as long as they are on it. Who
// hosts hears of a no, see FriendsState.HeirNo. FriendSettings.TakeOver is the same for every server.
func (p *Panel) TakeOverHere(on bool) {
	if v := p.visiting(); v != nil {
		v.heirs.no.Store(!on)
		v.set(func(st *FriendsState) { st.NotMe = !on })
		v.tell()
	}
}

// tell says again to who hosts whether this PC may take over.
func (v *visit) tell() {
	v.mu.Lock()
	g := v.group
	v.mu.Unlock()
	if g != nil {
		g.Tell()
	}
}

// Fall is what happens while who hosted is gone.
type Fall struct {
	Since time.Time // when it was noticed
	Until time.Time // and when this gives up, if nobody manages to
	// Next is who may be taking over, and is being looked for. Here: it is this PC, waiting for the others. Neither, with
	// Nobody: there is no one who can, so only who hosted can come back.
	Next   direct.Found
	Here   bool
	Nobody bool
}

// say shows how it goes.
func (s *succession) say(do takeover.Do, id string) {
	v := s.p.visiting()
	if v == nil || v.heirs != s {
		return
	}
	if do == takeover.Rest || do == takeover.Wait { // the link knows it long before a question to the hub gets no answer
		v.mu.Lock()
		if do == takeover.Rest {
			v.lost = time.Time{}
		} else if v.lost.IsZero() {
			v.lost = time.Now()
		}
		v.mu.Unlock()
	}
	v.set(func(st *FriendsState) {
		if st.Phase != PhaseThere && st.Phase != PhaseFell {
			return
		}
		switch do {
		case takeover.Rest, takeover.Wait: // they are back, or it is this PC that has no internet
			st.Phase, st.Fall, st.Lost = PhaseThere, nil, do == takeover.Wait
		case takeover.Seek, takeover.Host:
			f := st.fall()
			f.Next, f.Here, f.Nobody = direct.Found{}, id == "", false
			if id != "" {
				f.Next = direct.Found{Name: nameIn(st.View, id), ID: id}
			}
		case takeover.Lost:
			f := st.fall()
			f.Next, f.Here, f.Nobody = direct.Found{}, false, true
		}
	})
}

// fall is a new copy of Fall, to be changed: the one of before was given out.
func (st *FriendsState) fall() *Fall {
	f := Fall{Since: time.Now(), Until: time.Now().Add(taking.End - taking.Look)}
	if st.Fall != nil {
		f = *st.Fall
	}
	st.Phase, st.Fall = PhaseFell, &f
	return &f
}

// watch follows the group of this visit, whoever hosts it.
func (v *visit) watch(g *takeover.Guest) {
	v.mu.Lock()
	v.group = g
	v.mu.Unlock()
	switch r := g.Watch(v.ctx); r.Why {
	case takeover.Moved:
		v.move(r.Guest)
	case takeover.TookOver:
		if err := v.takeOver(r.Group); err != nil {
			logx.Log("friends", "could not take over: %v", err)
			r.Group.Close(true) // the next one tries
		}
	case takeover.Ended, takeover.SentOut: // the reason, if there is one, is already on its way
		sleep(v.ctx, time.Second)
		v.over(hub.Answer{State: hub.Refused, Why: hub.WhyClosed}, "")
	}
}

// nobody tells whether no one is left who could take over.
func (v *visit) nobody() bool {
	v.mu.Lock()
	g := v.group
	v.mu.Unlock()
	if g == nil {
		return true
	}
	p := g.Plan()
	return p == nil || len(p.Next) == 0 || len(p.Members) <= 2 // alone, there is nobody to gather
}

// move goes on with another host.
func (v *visit) move(g *takeover.Guest) {
	l, id := g.Line().Link, g.Plan().Host
	v.heirs.mu.Lock()
	t := v.heirs.tunnels[l]
	v.heirs.mu.Unlock()
	v.mu.Lock()
	v.link = l
	v.mu.Unlock()
	if v.ctx.Err() != nil {
		l.Close()
		return
	}
	v.nextLeg()
	port := v.p.load().Port
	err := errPorts
	for end := time.Now().Add(listenFor); t != nil && time.Now().Before(end); { // the tunnel of before is still closing
		if err = t.Listen(v.ip, port, gamePort); err == nil || !sleep(v.ctx, 100*time.Millisecond) {
			break
		}
	}
	if err != nil {
		v.fail(errPorts.Error())
		return
	}
	v.p.party.turn()
	v.set(func(st *FriendsState) {
		if name := nameIn(st.View, id); name != "" {
			st.Host.Name = name
		}
		st.Host.ID, st.Direct = id, true
	})
	go v.watch(g)
	addr := netip.AddrPortFrom(netip.MustParseAddr(v.ip), uint16(port))
	v.stay(hubhttp.NewClient(addr, id, v.p.key()), addr, 20)
}

// takeOver makes this PC the host. With an error nothing was opened here.
func (v *visit) takeOver(g *takeover.Group) error {
	p := v.p
	p.proc.Lock()
	defer p.proc.Unlock()
	v.mu.Lock()
	view := v.view
	v.mu.Unlock()
	if v.ctx.Err() != nil || p.visiting() != v {
		return errors.New("this player left")
	}
	if view == nil {
		v.over(hub.Answer{State: hub.Refused, Why: hub.WhyClosed}, "")
		return errors.New("this player had no seat")
	}
	broken := func(err error) error {
		v.over(hub.Answer{}, "Quem hospedava caiu, e este PC não conseguiu assumir o servidor. "+strings.ToUpper(err.Error()[:1])+err.Error()[1:])
		return err
	}
	s, plan := p.load(), g.Plan()
	h := p.newHosting(v.ctx, v.stop, v.heirs)
	h.group, h.took = g, true
	var c carried
	json.Unmarshal(plan.Rules, &c)
	h.region, h.open = c.Region, c.Open || view.Server.Public
	conf, err := h.config(s)
	if err != nil {
		return broken(err)
	}
	barred := conf.Barred
	conf.Barred = func(id string) bool { return barred(id) || plan.Barred(id) } // who was sent out before stays out
	if h.hub, err = hub.Take(conf, view); err != nil {
		return broken(err)
	}
	if h.web, err = hubhttp.Serve(h.hub, p.key()); err != nil {
		return broken(err)
	}
	h.heirs.public.Store(h.open)
	v.nextLeg()
	if c := v.talk(); c != nil {
		c.Close()
	}
	b := &p.party
	b.mu.Lock()
	if b.visit != v { // they left right now
		b.mu.Unlock()
		h.web.Close()
		return errors.New("this player left")
	}
	h.heirs.hand(h)
	b.visit, b.host = nil, h
	b.st = FriendsState{Hosting: true, Phase: PhaseOpen, CodeState: CodeMaking}
	b.mu.Unlock()
	b.turn()
	p.stop()
	p.setOnline(inside)
	if res := p.start(s); res != started {
		close(h.list.over)
		p.finish(true) // the next one tries
		p.setOnline("")
		b.change(func(st *FriendsState) {
			*st = FriendsState{Phase: PhaseOver, Problem: "Quem hospedava caiu, e este PC não conseguiu assumir: o servidor " + res}
		})
		return nil
	}
	logx.Log("friends", "this PC took over the server")
	h.run()
	return h.newCode()
}

// turn keeps the chat when another hub begins, which counts its events from 1 again.
func (b *party) turn() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n := len(b.events); n > 0 {
		b.base = b.events[n-1].ID
	}
	b.changed()
}
