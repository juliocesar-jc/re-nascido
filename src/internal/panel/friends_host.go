package panel

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"renascido/internal/direct"
	"renascido/internal/door"
	"renascido/internal/hub"
	"renascido/internal/hub/hubhttp"
	"renascido/internal/listing"
	"renascido/internal/lobby"
	"renascido/internal/logx"
	"renascido/internal/server"
	"renascido/internal/signaling"
	"renascido/internal/takeover"
)

// The side of who hosts. The game server listens on this PC alone, at inside, where the tunnels of the direct links
// lead, and on the network if asked. Each guest of a link comes from an address of their own (see place), so the server
// tells them apart as if they were on a network. Only who the hub gave a seat reaches more than the hub.

const (
	inside    = "127.77.0.1"
	linkNet   = "127.77.0."
	placeFmt  = linkNet + "%d"
	maxLinks  = 12 // the five seats, some of the queue, and who changes PC
	keptLinks = 3  // of them, for friends
	// Requests that wait for a yes or for their turn, and how many of them are only for friends. And links being made with
	// people nobody here knows.
	maxPending  = 16
	keptPending = 4
	maxMaking   = 4
	askFor      = 15 * time.Minute
	goodbye     = 3 * time.Second // for who lost their place to read why
	// From the link to the first words with the hub, for who is known here and for who is not. The launcher says them at
	// once, and on a bad connection some get lost.
	joinAfter    = 15 * time.Second
	joinStranger = 5 * time.Second
)

var pendFair = time.Minute // a request of a stranger keeps its place for this long, even if others have none

var findNetwork = (*Panel).network // replaced by the tests

// ServerOptions is how to open a server.
type ServerOptions struct {
	hub.Settings
	Network bool // also to the network of the house or Radmin (Settings.Network), as before
	// Heir is the key of who takes over if this PC drops, as with hub.MakeHeir, from when they come in. "" = by itself.
	Heir string
}

type hosting struct {
	p       *Panel
	hub     *hub.Hub
	web     *hubhttp.Server
	network string
	wanted  string // ServerOptions.Heir, "" = nobody, or who hosts chose again since
	ctx     context.Context
	stop    context.CancelFunc

	mu       sync.Mutex
	links    map[string]*linked  // by the address of the guest
	pending  map[string]*waiting // by key
	making   chan struct{}
	inLine   atomic.Int32 // for a place in making
	invite   *direct.Link // of Invite, waiting for the answer
	stopCode context.CancelFunc
	codeOver chan struct{}
	names    map[string]string // by address
	here     int
	view     *hub.View

	// For the list of public servers.
	list    lister
	pass    hub.Secret // in memory only: another door may have to be made with it
	passRev int
	shown   *listing.Card // nil = not in the list

	// Who goes on without this PC, see friends_takeover.go.
	heirs    *succession
	group    *takeover.Group
	took     bool            // this server was of somebody else
	region   string          // and was in this one
	open     bool            // and there may be people in it that only they let in
	back     *takeover.Guest // of FriendsState.Elsewhere
	refused  string          // see declined
	planning sync.Mutex
	out      []string // hub.Unwelcome, as the plan has it
	planned  string
	told     string
}

type waiting struct {
	stop   context.CancelCauseFunc
	since  time.Time
	friend bool
}

var errFull = errors.New("somebody else needs the place")

type linked struct {
	id     string // "" = only the hub will know
	link   *direct.Link
	up     time.Time // zero = not yet
	joined bool
	friend bool
	line   *takeover.Line // nil = it came by a takeover, and is already in the group
	// patient: it is there since before the server here, and the person may still have to say that they want to come.
	patient bool
	gone    time.Time // since when the hub does not know them
	counts  [][2]int  // questions sent and lost, lately
}

// OpenServer opens a server for friends in place of whatever is running. When it returns people may come in by the
// network; the code takes some seconds more (see FriendsState.CodeState).
func (p *Panel) OpenServer(o ServerOptions) error {
	if !p.proc.TryLock() {
		return errBusy
	}
	defer p.proc.Unlock()
	s := p.load()
	if hub.Clean(o.Name, hub.MaxServer) == "" {
		o.Name = "Servidor de " + door.CleanName(s.PlayerName)
	}
	ctx, stop := context.WithCancel(context.Background())
	h := p.newHosting(ctx, stop, p.newSuccession())
	if o.Password != nil {
		h.pass = *o.Password
	}
	conf, err := h.config(s)
	if err != nil {
		return err
	}
	conf.Settings = o.Settings
	if h.hub, err = hub.New(conf); err != nil {
		return err
	}
	if h.web, err = hubhttp.Serve(h.hub, p.key()); err != nil {
		return err
	}
	fail := func(err error) error {
		h.stop()
		h.web.Close()
		return err
	}
	if o.Network {
		if h.network, err = findNetwork(p, s); err != nil {
			return fail(err)
		}
	}
	if s, err = p.edit(func(s *Settings) { // not the one of before: the firewall may have taken a minute
		s.Together.Server = s.Together.Server.with(o.Settings)
		s.Together.Server.Network, s.Together.Server.Heir = o.Network, o.Heir
	}); err != nil {
		return fail(err)
	}
	h.wanted = s.Together.Server.Heir
	p.endHosting()
	p.leave()
	p.stop()
	h.heirs.public.Store(o.Public)
	h.heirs.hand(h)
	h.group = h.heirs.me.NewGroup()
	b := &p.party
	b.mu.Lock()
	b.reset()
	b.host = h
	b.st.Hosting, b.st.Phase, b.st.Network, b.st.CodeState = true, PhaseOpen, h.network, CodeMaking
	b.changed()
	b.mu.Unlock()
	p.setOnline(cmp.Or(h.network, inside))
	if res := p.start(s); res != started {
		close(h.list.over)
		p.endHosting()
		p.setOnline("")
		return errors.New("Servidor " + res)
	}
	h.run()
	return h.newCode()
}

func (p *Panel) newHosting(ctx context.Context, stop context.CancelFunc, s *succession) *hosting {
	return &hosting{p: p, ctx: ctx, stop: stop, heirs: s, links: map[string]*linked{}, names: map[string]string{}, list: newLister(),
		pending: map[string]*waiting{}, making: make(chan struct{}, maxMaking)}
}

// config is what the hub needs from this PC.
func (h *hosting) config(s Settings) (hub.Config, error) {
	p := h.p
	bans, err := hub.OpenBans(p.r().Path("config/banidos.json"))
	if err != nil {
		logx.Log("friends", "the list of bans could not be read: %v", err)
		return hub.Config{}, errors.New("Não consegui ler a lista de banidos, então o servidor não foi aberto")
	}
	return hub.Config{ID: p.key().ID(), Me: s.profile(), Bans: bans,
		Who:    func(id string) (bool, bool) { f := p.roster.person(id, "").Friend; return f, f },
		Barred: func(id string) bool { return p.roster.person(id, "").Blocked },
		Out: func(_, addr string) {
			if srv := p.server(); srv != nil && addr != "" {
				srv.Drop(addr)
			}
		}}, nil // a yes is for this server only: nobody gets on the list of friends by it, see Befriend
}

// run is everything that goes on while the server is open.
func (h *hosting) run() {
	go h.follow()
	go h.watch()
	go h.keepListed()
	go h.succeed()
}

// with is these choices after a server like s.
func (c ServerChoices) with(s hub.Settings) ServerChoices {
	c.Name, c.Welcome, c.Public, c.Reserved = s.Name, s.Welcome, s.Public, s.Reserved
	c.Password = s.Password != nil && *s.Password != ""
	if c.Public && !c.Password {
		c.Confirm = s.Confirm
	}
	return c
}

// choose is hub.MakeHeir, by hand: it takes the place of the choice made before opening.
func (h *hosting) choose(a hub.Act) error {
	h.mu.Lock()
	h.wanted = ""
	h.mu.Unlock()
	h.set(func(st *FriendsState) { st.HeirNo = direct.Found{} })
	return h.hub.Do(h.p.key().ID(), a)
}

// heir makes who was chosen before opening the next one, when they are here.
func (h *hosting) heir(v *hub.View) {
	h.mu.Lock()
	id := h.wanted
	h.mu.Unlock()
	if id != "" && v.Heir == "" && slices.ContainsFunc(v.Members, func(m hub.Someone) bool { return m.ID == id }) {
		h.hub.Do(h.p.key().ID(), hub.Act{Do: hub.MakeHeir, ID: id})
	}
}

// change is hub.Change, which may bring another password.
func (h *hosting) change(a hub.Act) error {
	h.mu.Lock()
	old := h.pass
	if a.Settings != nil && a.Settings.Password != nil && *a.Settings.Password != old {
		h.pass = *a.Settings.Password // before the hub says that there is something new
		h.passRev++
	}
	h.mu.Unlock()
	if err := h.hub.Do(h.p.key().ID(), a); err != nil {
		h.mu.Lock()
		if h.pass != old {
			h.pass = old
			h.passRev++
		}
		h.mu.Unlock()
		return err
	}
	h.settled(*a.Settings)
	return nil
}

// settled keeps what was changed with the server open, for the next time.
func (h *hosting) settled(s hub.Settings) {
	if h.took { // the choices of this player are for their own server
		return
	}
	h.p.edit(func(now *Settings) {
		if s.Password == nil && now.Together.Server.Password { // it stays as it is
			kept := hub.Secret("-")
			s.Password = &kept
		}
		now.Together.Server = now.Together.Server.with(s)
	})
}

// CloseServer ends the server for everybody.
func (p *Panel) CloseServer() error {
	if !p.proc.TryLock() {
		return errBusy
	}
	defer p.proc.Unlock()
	if p.hosting() == nil {
		return nil
	}
	p.endHosting()
	p.setOnline("")
	p.stop()
	return nil
}

// endHosting takes the server of friends down, but not the game server under it. First everybody hears of it, then the
// links close, and only then the router gets its ports back.
func (p *Panel) endHosting() { p.finish(false) }

// finish is endHosting. on = the others go on without this PC (see PassServer).
func (p *Panel) finish(on bool) {
	b := &p.party
	b.mu.Lock()
	h := b.host
	if h == nil {
		b.mu.Unlock()
		return
	}
	b.host = nil
	b.st.Phase = PhaseClosing
	b.changed()
	b.mu.Unlock()
	over := h.endCode() // says on the board that there is no server here any more
	if on {
		h.group.Close(true) // before the hub says that it is over
	}
	h.web.Close()
	h.group.Close(false)
	h.stop()
	h.mu.Lock()
	var links []*direct.Link
	for _, x := range h.links {
		links = append(links, x.link)
	}
	if h.invite != nil {
		links = append(links, h.invite)
	}
	h.mu.Unlock()
	for _, l := range links {
		l.Close()
	}
	late := time.After(10 * time.Second) // the goodbye of the list takes up to 8
	for _, c := range []<-chan struct{}{over, h.list.over} {
		select {
		case <-c:
		case <-late:
		}
	}
	p.portsBack()
	b.mu.Lock()
	if b.host == nil && b.visit == nil {
		b.reset()
		b.changed()
	}
	b.mu.Unlock()
}

// set changes the state, unless this server is over.
func (h *hosting) set(f func(st *FriendsState)) {
	b := &h.p.party
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.host == h {
		f(&b.st)
		b.changed()
	}
}

// ---- the code

// NewCode makes another short code. Who is waiting for an answer to the old one loses the request.
func (p *Panel) NewCode() error {
	h := p.hosting()
	if h == nil {
		return &hub.Error{Code: hub.ErrNotHere}
	}
	h.set(func(st *FriendsState) { st.CodeBlocked = time.Time{} })
	return h.newCode()
}

// blocked is called when somebody with the code made it useless on the board. Who already has it needs the new one.
func (h *hosting) blocked(ctx context.Context) {
	h.set(func(st *FriendsState) {
		if ctx.Err() == nil {
			st.CodeBlocked = time.Now()
		}
	})
	if ctx.Err() == nil {
		h.newCode()
	}
}

func (h *hosting) newCode() error {
	h.endCode()
	short := direct.NewShort()
	m, err := direct.OpenMeeting(short)
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(h.ctx)
	over := make(chan struct{})
	h.mu.Lock()
	if h.stopCode != nil { // two at once: the other one stays
		h.mu.Unlock()
		stop()
		return nil
	}
	h.stopCode, h.codeOver = stop, over
	h.mu.Unlock()
	h.set(func(st *FriendsState) { st.Code, st.CodeState, st.Problem = hub.Secret(short), CodeMaking, "" })
	go func() {
		defer close(over)
		h.meet(ctx, m, &atomic.Int32{}, nil, func() { h.code(ctx, CodeReady, "") }, func(err error) { h.code(ctx, CodeFailed, err.Error()) })
	}()
	return nil
}

// meet has a way in on the board until ctx ends, and tries again when the board does not answer. pending is how many
// people are waiting there.
func (h *hosting) meet(ctx context.Context, m *direct.Meeting, pending *atomic.Int32, worn, ready func(), failed func(error)) {
	for {
		side := h.p.side(h.p.load().PlayerName, true)
		side.Needs, side.Worn = func() bool { return h.hub.Card().Password }, worn
		if worn == nil { // not a door
			side.Spoiled = func() { go h.blocked(ctx) }
		}
		err := hostMeeting(ctx, m, side, ready, func(r *direct.Request) {
			pending.Add(1)
			go func() {
				defer pending.Add(-1)
				h.asked(ctx, r)
			}()
		})
		if err == nil || ctx.Err() != nil || worn == nil && errors.Is(err, direct.ErrSpoiled) { // blocked makes another
			return
		}
		failed(err)
		if !sleep(ctx, 20*time.Second) {
			return
		}
	}
}

func (h *hosting) code(ctx context.Context, state, problem string) {
	h.set(func(st *FriendsState) {
		if ctx.Err() == nil {
			st.CodeState, st.Problem = state, problem
		}
	})
}

// endCode stops the code. The channel is closed when the board knows.
func (h *hosting) endCode() <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopCode == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	h.stopCode()
	h.stopCode = nil
	return h.codeOver
}

// asked is somebody who used the code. They wait on the board for as long as the hub makes them wait, and for their turn
// to make the link.
func (h *hosting) asked(ctx context.Context, r *direct.Request) {
	ctx, done := context.WithCancelCause(ctx)
	defer done(nil)
	known := h.p.roster.person(r.ID, "").Friend
	mine := h.pend(r.ID, known, done)
	if mine == nil {
		r.Deny(direct.Verdict{Why: hub.WhyBusy})
		return
	}
	defer h.unpend(r.ID, mine)
	if known {
		r.Link.Known()
	}
	leave := func() {
		if context.Cause(ctx) == errFull {
			r.Deny(direct.Verdict{Why: hub.WhyBusy})
		} else {
			r.Refuse()
		}
	}
	var proof *hub.Proof
	if r.Proof != nil {
		proof = &hub.Proof{Text: r.Text, Sum: r.Proof}
	}
	knock := func() hub.Answer { return h.hub.Knock(r.ID, hub.Profile{Name: r.Name}, proof) }
	a, end := knock(), time.Now().Add(askFor)
	for {
		if a.State == hub.Come && !known {
			if !h.turn(ctx, r) {
				leave()
				return
			}
			if a = knock(); a.State == hub.Come {
				defer func() { <-h.making }()
			} else { // banned, or the server locked, while they waited for their turn
				<-h.making
			}
		}
		switch a.State {
		case hub.Come:
			if !h.seat(r.ID, r.Link, r.Accept) {
				r.Deny(direct.Verdict{Why: hub.WhyFull})
				return
			}
			select {
			case <-r.Link.Connected():
			default:
				h.missed(r.Name, r.ID, r.Link)
			}
			return
		case hub.Waiting:
			if time.Now().After(end) {
				a = hub.Answer{State: hub.Refused, Why: hub.WhyNo}
				break
			}
			select {
			case <-ctx.Done(): // the code is over, or they asked again
				leave()
				return
			case <-r.Gone: // nobody is waiting any more
				r.Refuse()
				return
			case <-r.Link.Done():
				return
			case <-time.After(knockEach):
				a = knock()
			}
			continue
		}
		v := direct.Verdict{Why: a.Why, Reason: a.Reason, Until: a.Until, Left: a.Left, Wrong: a.Wrong}
		if a.State == hub.Password {
			v.Why = hub.Password
		}
		r.Deny(v)
		return
	}
}

// missed tells who hosts that somebody let in could not be joined to this PC. Nobody knows who came by a long code.
func (h *hosting) missed(name, id string, l *direct.Link) {
	h.set(func(st *FriendsState) {
		st.Missed = Missed{direct.Found{Name: door.CleanName(name), ID: id}, l.BothHard(), time.Now()}
	})
}

// pend notes a request, nil = there is no room. Each person has one, the last, and there is only room for so many,
// whichever door they came by: each one is a link that is open here. The last places are for friends. When it is full the stranger who waits for the
// longest gives their place, but not before they had some time: requests that nobody answers keep no one else out.
func (h *hosting) pend(id string, friend bool, stop context.CancelCauseFunc) *waiting {
	h.mu.Lock()
	defer h.mu.Unlock()
	old := h.pending[id]
	most := maxPending
	if !friend {
		most -= keptPending
	}
	if old == nil && len(h.pending) >= most {
		first := ""
		for k, w := range h.pending {
			if !w.friend && time.Since(w.since) >= pendFair && (first == "" || w.since.Before(h.pending[first].since)) {
				first = k
			}
		}
		if first == "" {
			return nil
		}
		h.pending[first].stop(errFull)
		delete(h.pending, first)
	}
	if old != nil {
		old.stop(nil)
	}
	x := &waiting{stop, time.Now(), friend}
	h.pending[id] = x
	return x
}

func (h *hosting) unpend(id string, x *waiting) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pending[id] == x { // otherwise a newer one is there
		delete(h.pending, id)
	}
}

// turn waits for one of the places for links that are being made with people nobody here knows. Who is not there at all
// holds one for some time, and would leave none for the others.
func (h *hosting) turn(ctx context.Context, r *direct.Request) bool {
	h.inLine.Add(1)
	defer h.inLine.Add(-1)
	select {
	case h.making <- struct{}{}:
		return true
	case <-ctx.Done():
	case <-r.Gone:
	case <-r.Link.Done():
	}
	return false
}

// seat gives somebody an address and joins the two PCs. false = there is no address left.
func (h *hosting) seat(id string, l *direct.Link, connect func() error) bool {
	x := &linked{id: id, link: l}
	ip := h.place(x)
	if ip == "" {
		return false
	}
	h.p.openPort(h.ctx, l) // before the yes, which says where this PC is
	direct.Serve(l, inside, h.p.load().Port, gamePort, ip)
	x.line = takeover.Wire(l)
	if err := connect(); err != nil {
		logx.Log("friends", "%s: %v", ip, err)
		h.unlink(ip, x)
		return true
	}
	known := id == "" || h.p.roster.person(id, "").Friend
	for began := time.Now(); time.Since(began) < linkFor && !(l.BothHard() && time.Since(began) > linkHard) && (known || h.inLine.Load() == 0 || time.Since(began) < linkSoon); {
		select {
		case <-l.Connected():
		case <-l.Done():
		case <-h.ctx.Done():
		case <-time.After(200 * time.Millisecond):
			continue
		}
		break
	}
	select {
	case <-l.Connected():
	default:
		logx.Log("friends", "%s: no direct link, both routers hard: %v", ip, l.BothHard())
		h.unlink(ip, x)
		return true
	}
	h.mu.Lock()
	x.up = time.Now()
	h.mu.Unlock()
	how := ""
	if l.Stats().Fan {
		how = ", after many ports"
	}
	logx.Log("friends", "%s: direct link by %s%s", ip, l.Stats().Way, how)
	go reunite(h.ctx, l)
	return true
}

// place is an address nobody has, not even who fell and may come back to it. A link of the same person that came to
// nothing ends: one key does not pile them up.
func (h *hosting) place(x *linked) string {
	here, most := h.hub.Here(), maxLinks
	x.friend = x.id == "" || x.patient || h.p.roster.person(x.id, "").Friend
	if !x.friend {
		most -= keptLinks
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx.Err() != nil {
		return ""
	}
	for ip, y := range h.links {
		if x.id != "" && y.id == x.id && !y.joined && here[ip] == "" {
			y.link.Close()
			delete(h.links, ip)
		}
	}
	for n := 2; n < 2+2*maxLinks && len(h.links) < most; n++ {
		if ip := fmt.Sprintf(placeFmt, n); h.links[ip] == nil && here[ip] == "" {
			h.links[ip] = x
			return ip
		}
	}
	return ""
}

func (h *hosting) unlink(ip string, x *linked) {
	x.link.Close()
	h.mu.Lock()
	if h.links[ip] == x {
		delete(h.links, ip)
	}
	h.mu.Unlock()
}

// Invite makes a long code to send to one person, for when the short one does not work. It has the address of this PC in
// it, whatever the password is. The one made before stops working.
func (p *Panel) Invite() (hub.Secret, error) {
	h := p.hosting()
	if h == nil {
		return "", &hub.Error{Code: hub.ErrNotHere}
	}
	l, err := p.newLink(h.ctx, true)
	if err != nil {
		return "", err
	}
	p.openPort(h.ctx, l)
	c, err := hasAddress(l)
	if err != nil {
		l.Close()
		return "", err
	}
	h.mu.Lock()
	old := h.invite
	h.invite = l
	h.mu.Unlock()
	if old != nil {
		old.Close()
	}
	if h.ctx.Err() != nil {
		l.Close()
		return "", h.ctx.Err()
	}
	return hub.Secret(c.String()), nil
}

// AnswerInvite takes what the person sent back. They come in by themselves after this, if the server lets them.
func (p *Panel) AnswerInvite(text string) error {
	h := p.hosting()
	if h == nil {
		return &hub.Error{Code: hub.ErrNotHere}
	}
	c, err := direct.ReadCode(text)
	if err != nil {
		return err
	}
	if c.Host {
		return errors.New("Esse é um convite. Aqui entra a resposta de quem recebeu o convite")
	}
	h.mu.Lock()
	l := h.invite
	h.invite = nil
	h.mu.Unlock()
	if l == nil {
		return errors.New("Faça um convite novo e mande para quem vai entrar")
	}
	l.Known() // the host pasted this answer by hand, so nobody can send many
	go func() {
		if !h.seat("", l, func() error { return l.Connect(c) }) {
			l.Close()
		}
		select {
		case <-l.Connected():
		default:
			h.missed("", "", l)
		}
	}()
	return nil
}

// ---- keeping things up to date

func (p *Panel) server() *server.Server {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.srv
}

// follow shows what happens in the hub, and tells the game server who is in.
func (h *hosting) follow() {
	var mark hub.Mark
	for h.ctx.Err() == nil {
		u := h.hub.Poll(h.ctx, h.p.key().ID(), mark)
		if u.View == nil || h.ctx.Err() != nil {
			return
		}
		mark = u.Mark
		h.sync(u.View)
		h.mu.Lock()
		h.view = u.View
		h.mu.Unlock()
		h.plan(u.View)
		poke(h.list.turned)
		h.set(func(st *FriendsState) { h.p.party.update(st, u) })
	}
}

// sync gives the game server the names, and how many people a public match waits for: not for who fell.
func (h *hosting) sync(v *hub.View) {
	names, n, at := map[string]string{}, 0, h.hub.Addresses()
	for _, m := range v.Members {
		if ip := at[m.ID]; ip != "" {
			names[ip] = m.Name
			if m.Dropped == 0 {
				n++
			}
		}
	}
	h.mu.Lock()
	same := h.here == n && len(names) == len(h.names)
	for ip, name := range names {
		same = same && h.names[ip] == name
	}
	h.names, h.here = names, n
	h.mu.Unlock()
	if same {
		return
	}
	h.p.writePlayers(h.p.load())
	if srv := h.p.server(); srv != nil {
		srv.Guests(n)
	}
}

func (h *hosting) named() map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.names
}

func (h *hosting) watch() {
	for n, was := 0, false; sleep(h.ctx, time.Second); n++ {
		srv, self := h.p.server(), h.p.key().ID()
		if on := playing(); on != was && h.hub.Do(self, hub.Act{Do: hub.Playing, On: on}) == nil {
			was = on
		}
		h.hub.Again() // the list of friends may have changed
		if srv == nil {
			continue
		}
		h.hub.Where(self, srv.Presence(lobby.HostAccount))
		for id, ip := range h.hub.Addresses() {
			h.hub.Where(id, srv.Presence(lobby.AccountForIP(ip)))
		}
		h.hub.Loading(srv.Presence(lobby.HostAccount) == "match" && !h.p.onMap())
		h.hub.Room(srv.Room().Code)
		h.tend(time.Now(), n%5 == 4)
		h.mu.Lock()
		v := h.view
		h.mu.Unlock()
		h.plan(v)
	}
}

// tend closes the links nobody uses any more, and measures the others.
func (h *hosting) tend(now time.Time, measure bool) {
	here := h.hub.Here()
	found := map[string]hub.Link{}
	defer func() { // without mu: the hub may have somebody to send out, and that waits for who waits for mu
		for id, l := range found {
			h.hub.Link(id, l)
		}
	}()
	h.mu.Lock()
	defer h.mu.Unlock()
	for ip, x := range h.links {
		select {
		case <-x.link.Done():
			delete(h.links, ip)
			continue
		default:
		}
		if x.up.IsZero() {
			continue
		}
		id := here[ip]
		if id == "" || x.id != "" && id != x.id {
			if x.gone.IsZero() {
				x.gone = now
			}
			wait := joinAfter
			if !x.friend {
				wait = joinStranger
			}
			if x.joined && now.Sub(x.gone) >= goodbye || !x.joined && now.Sub(x.up) >= wait && !(x.patient && now.Sub(x.up) < taking.Keep) {
				x.link.Close()
				delete(h.links, ip)
			}
			continue
		}
		x.id, x.joined, x.gone = id, true, time.Time{}
		if !measure {
			continue
		}
		ping, variation, sent, lost := x.link.Recent(30)
		if x.counts = append(x.counts, [2]int{sent, lost}); len(x.counts) > 12 { // a minute
			x.counts = x.counts[1:]
		}
		old := x.counts[0]
		l := hub.Link{Ping: ms(ping), Variation: ms(variation), Loss: -1}
		if d := sent - old[0]; d > 0 {
			l.Loss = 100 * float64(lost-old[1]) / float64(d)
		} else if sent > 0 {
			l.Loss = 100 * float64(lost) / float64(sent)
		}
		if ping > 0 || sent-lost > 2 { // on one PC the clock of Windows may say zero
			found[id] = l
		}
	}
}

func ms(d time.Duration) int { return int(d.Round(time.Millisecond) / time.Millisecond) }

// ended adds a match to the score of the night.
func (h *hosting) ended(e signaling.Ended) {
	who := map[string]string{lobby.HostAccount: h.p.key().ID()}
	for id, ip := range h.hub.Addresses() {
		who[lobby.AccountForIP(ip)] = id
	}
	points := map[string]int{}
	for account, n := range e.Points {
		if id := who[account]; id != "" {
			points[id] = n
		}
	}
	h.hub.Match(who[e.Winner], points)
}

// knocked is somebody at the door of the network with a launcher that knows nothing of all this.
func (h *hosting) knocked(id, name string, ip net.IP) door.Answer {
	h.p.roster.greet(id, name, ip.String())
	switch h.hub.Join(id, hub.Profile{Name: name}, ip.String(), "").State {
	case hub.In:
		room := h.p.room()
		return door.Answer{State: door.Open, Room: room.Code, Players: room.Players}
	case hub.Queue, hub.Waiting:
		return door.Answer{State: door.Waiting}
	}
	return door.Answer{State: door.Refused}
}

// act is Act in the name of who hosts, for the screens of before.
func (h *hosting) act(do, id string) error {
	if h.hub.Do(h.p.key().ID(), hub.Act{Do: do, ID: id}) != nil {
		return errors.New("Essa pessoa não está mais aqui")
	}
	return nil
}
