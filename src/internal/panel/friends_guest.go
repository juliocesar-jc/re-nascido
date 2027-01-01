package panel

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"

	"renascido/internal/direct"
	"renascido/internal/door"
	"renascido/internal/hub"
	"renascido/internal/hub/hubhttp"
	"renascido/internal/takeover"
)

// The side of who joins. Over a direct link the server of the friend is at gameIP, as if it ran on this PC.

// Join says where to go.
type Join struct {
	Where    string     // short code, long code, address, or the id of a server on the list or seen on the network
	Password hub.Secret // "" = none was typed
	Host     string     // key of who has to be there, when a list said it. "" = whoever has the code
}

type visit struct {
	p      *Panel
	ctx    context.Context
	stop   context.CancelFunc
	pass   string
	ip     string // where the game finds the server
	heirs  *succession
	hidden bool // the way in is made from the password: with a wrong one there is nothing there

	mu     sync.Mutex
	client *hubhttp.Client
	link   *direct.Link
	addr   netip.AddrPort
	lost   time.Time
	line   *takeover.Line // of the last offer
	view   *hub.View      // the last one with a seat
	group  *takeover.Guest
	back   *takeover.Guest // see PhaseReplaced
	cut    context.CancelFunc
}

// nextLeg ends what goes on with one host, and begins the time with the next.
func (v *visit) nextLeg() context.Context {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.cut != nil {
		v.cut()
	}
	var ctx context.Context
	ctx, v.cut = context.WithCancel(v.ctx)
	v.lost = time.Time{}
	return ctx
}

// JoinServer goes to somebody's server and stays there until LeaveServer. An error means that nothing changed; what
// happens afterwards is in FriendsState.
func (p *Panel) JoinServer(j Join) error {
	if !p.proc.TryLock() {
		return errBusy
	}
	defer p.proc.Unlock()
	if playing() {
		return errors.New("Feche o jogo antes. Ele precisa abrir já no servidor de quem hospeda")
	}
	if j.Password != "" && hub.PasswordKey(string(j.Password), "") == "" {
		return &hub.Error{Code: hub.ErrText}
	}
	v := &visit{p: p, pass: string(j.Password), ip: gameIP, heirs: p.newSuccession()}
	v.ctx, v.stop = context.WithCancel(context.Background())
	run, private := (func())(nil), true
	p.guest.mu.Lock()
	seen, near := p.guest.seen[j.Where]
	p.guest.mu.Unlock()
	card, onList := p.listed(j.Where)
	switch ip, port, err := splitAddress(j.Where); {
	case near:
		private = false
		run = func() { v.near(seen.Found) }
	case err == nil:
		run = func() {
			ctx, done := context.WithTimeout(v.ctx, 6*time.Second)
			defer done()
			f, err := door.Hello(ctx, ip, port)
			if err != nil {
				v.fail("Ninguém respondeu nesse endereço. Veja se vocês estão na mesma rede e se o servidor já está aberto")
				return
			}
			v.near(f)
		}
	case onList:
		private = false
		run = func() { v.byList(card) }
	case door.ValidID(j.Where):
		return errors.New("Esse servidor não está mais na rede")
	case len(j.Where) > 40:
		c, err := direct.ReadCode(j.Where)
		if err != nil {
			return err
		}
		if !c.Host {
			return errors.New("Essa é uma resposta. Aqui entra o convite de quem está hospedando")
		}
		run = func() { v.byLong(c) }
	default:
		m, err := direct.OpenMeeting(j.Where)
		if err != nil {
			return err
		}
		run = func() { v.byShort(m, j.Host) }
	}
	p.endHosting()
	p.setOnline("")
	p.stop() // the game will not use the server of this PC, and the link needs its ports
	p.leave()
	b := &p.party
	b.mu.Lock()
	b.reset()
	b.visit = v
	b.st.Phase, b.st.Private, b.st.Host.ID = PhaseLooking, private, j.Host
	b.changed()
	b.mu.Unlock()
	go run()
	return nil
}

// LeaveServer leaves, gives up, or forgets how it ended.
func (p *Panel) LeaveServer() {
	b := &p.party
	b.mu.Lock()
	v := b.visit
	if b.host == nil {
		b.visit = nil
		b.reset()
		b.changed()
	}
	b.mu.Unlock()
	if v == nil {
		return
	}
	if c := v.talk(); c != nil && v.ctx.Err() == nil {
		v.nextLeg() // or Follow takes the goodbye for a silence, and asks for the seat again
		ctx, done := context.WithTimeout(v.ctx, 2*time.Second)
		c.Do(ctx, hub.Act{Do: hub.Leave})
		done()
	}
	v.end()
}

func (v *visit) end() {
	v.stop()
	v.mu.Lock()
	l, c := v.link, v.client
	v.mu.Unlock()
	if l != nil {
		l.Close()
	}
	if c != nil {
		c.Close()
	}
	v.p.unknock()
}

// away: this player is on somebody's server, or on the way.
func (p *Panel) away() bool {
	v := p.visiting()
	return v != nil && v.ctx.Err() == nil
}

func (v *visit) talk() *hubhttp.Client {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.client
}

func (v *visit) at() netip.AddrPort {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.addr
}

// set changes the state, unless this player left. What comes after the end is not told.
func (v *visit) set(f func(st *FriendsState)) bool {
	b := &v.p.party
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.visit != v || b.st.Phase == PhaseOver {
		return false
	}
	f(&b.st)
	b.changed()
	return true
}

// over ends the visit and leaves why on the screen.
func (v *visit) over(a hub.Answer, problem string) {
	if v.set(func(st *FriendsState) {
		st.Phase, st.Answer, st.Problem, st.View, st.Reply, st.Lost, st.Fall = PhaseOver, a, problem, nil, "", false, nil
	}) { // or it became a hosting, or whoever ended it closes everything
		v.end()
	}
}

func (v *visit) fail(problem string) { v.over(hub.Answer{}, problem) }

func (v *visit) failed(err error) {
	v.set(func(st *FriendsState) { st.Trouble = troubleOf(err) })
	v.fail(err.Error())
}

func (v *visit) prove(who direct.Found, text []byte) ([]byte, error) {
	k := hub.PasswordKey(v.pass, who.ID)
	if who.ID == "" || k == "" {
		return nil, direct.ErrPassword
	}
	return hub.Prove(k, text), nil
}

var errPorts = errors.New("As portas do jogo estão em uso por outro programa neste PC")

func (v *visit) offer(l *direct.Link) error {
	port := v.p.load().Port
	for try := 0; ; try++ { // the server that was here may still be closing
		_, err := direct.Offer(l, v.ip, port, gamePort)
		if err == nil {
			x := takeover.Wire(l)
			v.mu.Lock()
			v.line = x
			v.mu.Unlock()
			return nil
		}
		if try == 20 || !sleep(v.ctx, 100*time.Millisecond) {
			return errPorts
		}
	}
}

func (v *visit) byShort(m *direct.Meeting, host string) {
	s := v.p.side(v.p.load().PlayerName, false)
	s.Expect = host
	if v.pass != "" {
		s.Prove = v.prove
	}
	ctx, done := context.WithTimeout(v.ctx, askFor)
	defer done()
	var who direct.Found
	l, err := joinMeeting(ctx, m, s, v.offer, func(f direct.Found, accepted bool) {
		f.Name = door.CleanName(f.Name)
		who = f
		v.set(func(st *FriendsState) {
			if st.Host, st.Phase = f, PhaseAsked; accepted {
				st.Phase = PhaseLinking
			}
		})
	})
	no := &direct.Denied{}
	switch {
	case errors.As(err, &no):
		a := hub.Answer{State: hub.Refused, Why: no.Why, Reason: no.Reason, Until: no.Until, Left: no.Left, Wrong: no.Wrong}
		if a.Why == hub.Password {
			a.State, a.Why = hub.Password, ""
		}
		v.over(tidied(a), "")
	case errors.Is(err, direct.ErrPassword):
		v.over(hub.Answer{State: hub.Password}, "")
	case errors.Is(err, direct.ErrNoInvite) && v.hidden:
		v.over(hub.Answer{State: hub.Password, Wrong: true, Left: -1}, "Não achei o servidor com essa senha. Confira a senha. Se ela estiver certa, o servidor pode ter acabado de fechar")
	case ctx.Err() != nil && v.ctx.Err() == nil && err != nil:
		v.fail("Ninguém respondeu ao seu pedido")
	case err != nil:
		v.failed(err)
	case who.ID == "":
		l.Close()
		v.fail("Quem hospeda não provou quem é, então a ligação foi desfeita")
	default:
		v.byLink(l, who.ID)
	}
}

func tidied(a hub.Answer) hub.Answer { a.Tidy(); return a }

func (v *visit) byLong(invite direct.Code) {
	l, err := v.p.newLink(v.ctx, false)
	if err != nil {
		v.fail(err.Error())
		return
	}
	mine, err := hasAddress(l)
	if err == nil {
		err = v.offer(l)
	}
	if err == nil {
		err = l.Connect(invite)
	}
	if err != nil {
		l.Close()
		v.fail(err.Error())
		return
	}
	v.set(func(st *FriendsState) { st.Phase, st.Reply = PhaseReply, hub.Secret(mine.String()) })
	select {
	case <-l.Connected():
		v.byLink(l, "")
		return
	case <-l.Done():
	case <-v.ctx.Done():
	case <-time.After(askFor):
	}
	if v.ctx.Err() == nil {
		v.set(func(st *FriendsState) {
			if st.Trouble = TroubleNoWay; l.BothHard() {
				st.Trouble = TroubleBothHard
			}
		})
	}
	l.Close()
	v.fail("Os dois PCs não se ligaram. Peça um convite novo e tente de novo")
}

// byLink is the rest once the two PCs are joined. host = "": whoever made the long code.
func (v *visit) byLink(l *direct.Link, host string) {
	v.mu.Lock()
	v.link = l
	line := v.line
	v.mu.Unlock()
	if v.ctx.Err() != nil {
		l.Close()
		return
	}
	go reunite(v.ctx, l)
	addr := netip.AddrPortFrom(netip.MustParseAddr(v.ip), uint16(v.p.load().Port))
	c := hubhttp.NewClient(addr, host, v.p.key())
	if host == "" {
		var err error
		for range 5 {
			if host, err = c.Whose(v.ctx); err == nil || !sleep(v.ctx, time.Second) {
				break
			}
		}
		if err != nil {
			v.fail("A ligação funciona, mas o servidor não respondeu")
			return
		}
		v.set(func(st *FriendsState) { st.Host.ID, st.Reply = host, "" })
	}
	v.set(func(st *FriendsState) { st.Direct = true })
	go v.watch(v.heirs.me.Join(host, line)) // also when they close it
	v.stay(c, addr, 5)
}

// near is a server on the network of the house or Radmin.
func (v *visit) near(f door.Found) {
	switch {
	case f.ID == v.p.key().ID():
		v.fail("Esse é o seu próprio servidor")
		return
	case !f.Same():
		v.fail("Vocês estão com versões diferentes do RE:NASCIDO. Atualizem os dois para jogar juntos")
		return
	}
	v.set(func(st *FriendsState) { st.Host = direct.Found{Name: f.Name, ID: f.ID} })
	ip, err := netip.ParseAddr(f.IP)
	if err != nil {
		v.fail("Esse não é um endereço válido")
		return
	}
	addr := netip.AddrPortFrom(ip, uint16(f.Port))
	c := hubhttp.NewClient(addr, f.ID, v.p.key())
	ctx, done := context.WithTimeout(v.ctx, 6*time.Second)
	_, err = c.Hello(ctx)
	done()
	switch {
	case v.ctx.Err() != nil:
	case errors.Is(err, hubhttp.ErrOther), errors.Is(err, hubhttp.ErrVersion):
		v.fail("Vocês estão com versões diferentes do RE:NASCIDO. Atualizem os dois para jogar juntos")
	case err != nil:
		v.old(f)
	default:
		go v.measure(c)
		v.stay(c, addr, 5)
	}
}

// old follows a server of before, which only knows how to knock (see guest.go).
func (v *visit) old(f door.Found) {
	v.p.knockAt(f)
	for ; v.ctx.Err() == nil; sleep(v.ctx, 300*time.Millisecond) {
		j := v.p.joined()
		state, _ := j["state"].(string)
		problem, _ := j["problem"].(string)
		a := hub.Answer{State: hub.Waiting}
		switch state {
		case door.Open, lost:
			a.State = hub.In
		case door.Refused:
			v.over(hub.Answer{State: hub.Refused, Why: hub.WhyNo}, "")
			return
		case "":
			return
		}
		b := &v.p.party
		b.mu.Lock()
		was := b.st
		b.mu.Unlock()
		if !was.Old || was.Answer != a || was.Lost != (state == lost) || was.Problem != problem {
			v.set(func(st *FriendsState) {
				st.Phase, st.Old, st.Answer, st.Lost, st.Problem = PhaseThere, true, a, state == lost, problem
			})
		}
	}
}

// stay asks for a place and then shows what happens, until one of the two ends it.
func (v *visit) stay(c *hubhttp.Client, addr netip.AddrPort, tries int) {
	ctx := v.nextLeg()
	v.mu.Lock()
	v.client, v.addr = c, addr
	v.mu.Unlock()
	var a hub.Answer
	var err error
	for range tries {
		if a, err = c.Join(ctx, v.p.load().profile(), v.pass); err == nil || !sleep(ctx, time.Second) {
			break
		}
	}
	v.pass = ""
	switch {
	case ctx.Err() != nil:
		return
	case errors.Is(err, hubhttp.ErrOther), errors.Is(err, hubhttp.ErrVersion):
		v.fail("Vocês estão com versões diferentes do RE:NASCIDO. Atualizem os dois para jogar juntos")
		return
	case err != nil:
		v.fail("O servidor não respondeu")
		return
	case a.State == hub.Refused || a.State == hub.Password:
		v.over(a, "")
		return
	}
	v.set(func(st *FriendsState) { st.Phase, st.Answer, st.Lost, st.Fall = PhaseThere, a, false, nil })
	go v.giveUp(ctx)
	go v.tellGame(ctx, c)
	noted := false
	err = c.Follow(ctx, func(u hub.Update) {
		if ctx.Err() != nil {
			return
		}
		if u.View != nil {
			v.heirs.public.Store(u.View.Server.Public)
			v.mu.Lock()
			v.view = u.View
			v.mu.Unlock()
		}
		if u.Answer.State == hub.Refused || u.Answer.State == hub.Password {
			v.over(u.Answer, "")
			return
		}
		v.set(func(st *FriendsState) {
			v.p.party.update(st, u)
			if u.View != nil && len(u.View.Members) > 0 {
				st.Host = direct.Found{Name: u.View.Members[0].Name, ID: st.Host.ID}
			}
		})
		if u.View != nil && len(u.View.Members) > 0 && !noted {
			noted = true
			v.p.roster.visited(v.hostID(), u.View.Members[0].Name, u.View.Server.Name)
		}
	}, func(err error) {
		if ctx.Err() != nil {
			return
		}
		v.mu.Lock()
		if v.lost = (time.Time{}); err != nil {
			v.lost = time.Now()
		}
		v.mu.Unlock()
		v.set(func(st *FriendsState) { st.Lost = err != nil })
	})
	if err != nil && ctx.Err() == nil {
		v.fail("O servidor mudou e não dá mais para falar com ele")
	}
}

func (v *visit) hostID() string {
	v.p.party.mu.Lock()
	defer v.p.party.mu.Unlock()
	return v.p.party.st.Host.ID
}

// giveUp ends a visit to a server that went silent, once the game is closed: while it is open it may still come back. It
// waits for who may be taking over.
func (v *visit) giveUp(ctx context.Context) {
	b := &v.p.party
	for sleep(ctx, time.Second) {
		v.mu.Lock()
		lost, line := v.lost, v.line
		v.mu.Unlock()
		if lost.IsZero() {
			continue
		}
		b.mu.Lock()
		fall := b.st.Fall
		b.mu.Unlock()
		if fall == nil && line != nil && time.Since(lost) > taking.Look && v.nobody() {
			v.set(func(st *FriendsState) { f := st.fall(); f.Nobody, f.Until = true, lost.Add(givenUp) })
			continue
		}
		if time.Since(lost) <= givenUp || playing() || fall != nil && !fall.Nobody {
			continue
		}
		switch {
		case line == nil:
			v.fail("O servidor parou de responder. Quem entra pela rede de casa ou pelo Radmin não segue para outro PC: peça o código novo a quem continuou")
		case fall != nil:
			v.fail("Quem hospedava caiu, e não havia ninguém que pudesse assumir o servidor")
		default:
			v.fail("O servidor parou de responder")
		}
		return
	}
}

// tellGame tells who hosts when the game of this PC opens and closes: until it gets past its title screen the server of the
// game knows nothing of it.
func (v *visit) tellGame(ctx context.Context, c *hubhttp.Client) {
	for was, told := false, false; sleep(ctx, time.Second); { // the first time it is always told: the server may remember another visit
		if on := playing(); (on != was || !told) && c.Do(ctx, hub.Act{Do: hub.Playing, On: on}) == nil {
			was, told = on, true
		}
	}
}

// measure tells who hosts how the connection is, where there is no direct link to measure it.
func (v *visit) measure(c *hubhttp.Client) {
	var last []time.Duration
	for sleep(v.ctx, 5*time.Second) {
		d, err := c.Ping(v.ctx)
		if err != nil || v.talk() == nil {
			continue
		}
		if last = append(last, d); len(last) > 12 {
			last = last[1:]
		}
		var sum, vary time.Duration
		for i, x := range last {
			sum += x
			if i > 0 {
				vary += (x - last[i-1]).Abs()
			}
		}
		n := time.Duration(len(last))
		c.Do(v.ctx, hub.Act{Do: hub.Report, Link: &hub.Link{Ping: ms(sum / n), Variation: ms(vary / max(1, n-1)), Loss: -1}})
	}
}
