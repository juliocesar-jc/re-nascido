package direct

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	mrand "math/rand/v2"
	"net"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Kinds of packet, inside the encryption.
const (
	kPing = iota // token u64
	kPong        // token u64
	kGame        // seq u32, flow u16, one UDP packet of the game
	kPart        // seq u32, one piece of the reliable part (see reliable.go)
	kAck         // see reliable.go
	kBye         // the other side closed
)

const (
	magic    = 0xE7
	overhead = 1 + 8 + 16
	inbox    = 4 << 20
)

// Ways the two PCs may be joined, for the report.
const (
	WayHome = "rede de casa"
	Way6    = "internet, IPv6"
	Way4    = "internet, IPv4"
)

// conn is a UDP socket (or, in the tests, one of a made up internet).
type conn interface {
	ReadFromUDPAddrPort([]byte) (int, netip.AddrPort, error)
	WriteToUDPAddrPort([]byte, netip.AddrPort) (int, error)
	LocalAddr() net.Addr
	SetReadBuffer(int) error
	Close() error
}

type route struct {
	sock conn
	addr netip.AddrPort
}

type ping struct {
	at   time.Time
	to   route
	good bool // it was sent while connected, so it counts
	// small: it does not show that the packets of the game fit in this way, see biggest
	small bool
}

// Link is the way to one other PC.
type Link struct {
	host bool
	priv *ecdh.PrivateKey
	opt  Options
	real bool // false = in a made up internet
	v4   conn
	v6   conn // nil = this PC has no IPv6

	OnGame func(flow uint16, b []byte) // set before Connect; b is only good during the call
	OnPart func(b []byte)              // same, in order and none missing

	send, recv cipher.AEAD
	keyed      atomic.Bool
	counter    atomic.Uint64
	gameSeq    atomic.Uint32

	mu       sync.Mutex
	asked    map[stunID]string // server asked, by request
	seen     map[string]sight
	servers  []target
	mapped   netip.AddrPort // the port the router opened for us, if it did
	hard     bool           // see NAT.Hard
	peer     []netip.AddrPort
	peerHard bool
	learned  map[route]time.Time // where the other side was heard from, besides to
	fan      []conn              // see spread
	fanTurn  int
	folds    int       // how many times fan was opened or closed
	opening  bool      // unfold is not done yet
	guessing time.Time // when guesses began, for this time without a link
	shots    bucket
	known    bool           // see Known. This one and turns belong to limits
	turns    int            // of many sockets, with no answer
	answered map[route]bool // over IPv6: where a small ping was answered from
	lost     time.Time      // since when there is no link
	beats    int
	queued   bool // has a turn of limits, or waits for one. Only beat uses it
	secret   []byte
	theirs   []byte // key
	ponged   time.Time
	since    time.Time       // when to began being the way in use
	compared time.Time       // when the other ways were last tried
	rounds   int             // how many times since the numbers were cleared
	pace     map[route]trial // how fast each way is, for the comparison going on
	to       route
	up       bool
	heard    time.Time
	replay   window
	pings    map[uint64]ping // by a number nobody can guess: the answer proves the ping got there
	stats    Stats
	rtts     []time.Duration
	gameNext uint32
	began    time.Time

	rel       *reliable
	connected chan struct{}
	done      chan struct{}
	once      sync.Once
}

// Stats is what the prototype is for.
type Stats struct {
	Way        string
	Took       time.Duration // from the moment both PCs had both codes
	Sent, Lost int           // pings, there and back
	Average    time.Duration
	P95, Max   time.Duration
	GameSent   int
	GameGot    int
	GameLost   int  // packets of the game that never got here
	Biggest    int  // packet of the game, in bytes
	Drops      int  // times the link went silent for silentAfter
	Changed    int  // times it moved to a faster way
	Fan        bool // it took the many ports of spread to get through
}

const (
	silentAfter = 5 * time.Second
	sightOld    = 15 * time.Second // the servers are asked every 10
)

// Options says how to open a Link.
type Options struct {
	Host bool       // who invites
	From netip.Addr // leave by this address of this PC; zero = as Windows chooses, and also over IPv6
	// Outside leaves out of the code the addresses that only work inside the house.
	Outside bool

	listen func(network string) (conn, error) // the tests
	limits *limits
}

// New opens this PC's sockets.
func New(o Options) (*Link, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if o.limits == nil {
		o.limits = &thisPC
	}
	real := o.listen == nil
	if real {
		o.listen = func(network string) (conn, error) { return listenOn(network, o.From) }
	}
	l := &Link{host: o.Host, opt: o, real: real, priv: priv, asked: map[stunID]string{}, seen: map[string]sight{}, pings: map[uint64]ping{}, known: !o.Host,
		learned: map[route]time.Time{}, answered: map[route]bool{}, pace: map[route]trial{}, connected: make(chan struct{}), done: make(chan struct{})}
	l.rel = newReliable(l)
	if l.v4, err = o.listen("udp4"); err != nil {
		return nil, err
	}
	l.v4.SetReadBuffer(inbox)
	go l.read(l.v4, longest)
	if !o.From.IsValid() {
		if c, err := o.listen("udp6"); err == nil {
			l.v6 = c
			c.SetReadBuffer(inbox)
			go l.read(c, longest)
		}
	}
	return l, nil
}

// Close tells the other side and frees everything.
func (l *Link) Close() {
	l.once.Do(func() {
		if l.Up() {
			for range 3 {
				l.write([]byte{kBye})
			}
		}
		l.shut()
	})
}

func (l *Link) shut() {
	close(l.done)
	l.mu.Lock()
	for _, c := range l.fan {
		c.Close()
	}
	l.fan = nil
	l.mu.Unlock()
	l.opt.limits.done(l, false)
	l.v4.Close()
	if l.v6 != nil {
		l.v6.Close()
	}
	l.rel.wake()
}

// Done is closed when the link ended for good.
func (l *Link) Done() <-chan struct{} { return l.done }

func (l *Link) port(c conn) uint16 { return c.LocalAddr().(*net.UDPAddr).AddrPort().Port() }

// NAT is what this PC's router does with addresses.
type NAT struct {
	Any  bool // some STUN server answered over IPv4
	Hard bool // it uses another port for each destination: a direct link is unlikely
	IPv6 bool
	Two  bool // two servers answered over IPv4; with one, Hard is unknown
	// Opened: the router opened a port when asked. Public: this PC's IPv4 address on the internet.
	Opened bool
	Public netip.Addr
}

// sight is one of this PC's addresses, as a server saw it.
type sight struct {
	netip.AddrPort
	at time.Time
}

type target struct {
	sock conn
	to   netip.AddrPort
	name string
}

// Find asks the public servers for this PC's addresses and makes the code to hand over. It goes on asking while there is
// no link, because a router forgets an address that is not used.
func (l *Link) Find(ctx context.Context, servers []string) (Code, NAT) {
	var (
		mu  sync.Mutex
		all []target
		wg  sync.WaitGroup
	)
	for _, s := range servers {
		for _, n := range []struct {
			net  string
			sock conn
		}{{"ip4", l.v4}, {"ip6", l.v6}} {
			if n.sock == nil {
				continue
			}
			wg.Go(func() {
				name, port, _ := net.SplitHostPort(s)
				p, _ := net.LookupPort("udp", port)
				c, done := context.WithTimeout(ctx, 3*time.Second)
				defer done()
				ips, err := net.DefaultResolver.LookupNetIP(c, n.net, name)
				if err != nil || len(ips) == 0 {
					return
				}
				mu.Lock()
				all = append(all, target{n.sock, netip.AddrPortFrom(ips[0].Unmap(), uint16(p)), n.net + " " + s})
				mu.Unlock()
			})
		}
	}
	wg.Wait()
	l.mu.Lock()
	l.servers = all
	l.mu.Unlock()
	for range 5 {
		l.askServers()
		if !l.wait(400 * time.Millisecond) {
			break
		}
		l.mu.Lock()
		n := len(l.seen)
		l.mu.Unlock()
		if n == len(all) {
			break
		}
	}
	go func() {
		for l.wait(10 * time.Second) {
			if !l.Up() {
				l.askServers()
			}
		}
	}()
	return l.Code()
}

func (l *Link) askServers() {
	l.mu.Lock()
	all := l.servers
	l.mu.Unlock()
	for _, t := range all {
		id, b := stunAsk()
		l.mu.Lock()
		if len(l.asked) > 512 {
			clear(l.asked)
		}
		l.asked[id] = t.name
		l.mu.Unlock()
		t.sock.WriteToUDPAddrPort(b, t.to)
	}
}

// Mapped notes the public address of a port the router opened for this PC (see OpenPort).
func (l *Link) Mapped(a netip.AddrPort) { l.mu.Lock(); l.mapped = a; l.mu.Unlock() }

// Port is this PC's own UDP port over IPv4, for OpenPort.
func (l *Link) Port() uint16 { return l.port(l.v4) }

// Code is what this PC knows about itself now.
func (l *Link) Code() (Code, NAT) {
	c := Code{Host: l.host, Key: [32]byte(l.priv.PublicKey().Bytes())}
	add := func(a netip.AddrPort) {
		if a.IsValid() && !slices.Contains(c.Addrs, a) {
			c.Addrs = append(c.Addrs, a)
		}
	}
	if !l.opt.Outside && l.real {
		if ip, ok := ownAddress(l.opt.From); ok {
			add(netip.AddrPortFrom(ip, l.port(l.v4)))
		}
	}
	var nat NAT
	first := netip.AddrPort{}
	l.mu.Lock()
	defer l.mu.Unlock()
	newest := time.Time{}
	for _, s := range l.seen {
		if s.at.After(newest) {
			newest = s.at
		}
	}
	var out []netip.AddrPort
	for _, t := range l.servers {
		s, ok := l.seen[t.name]
		if !ok || newest.Sub(s.at) > sightOld { // from before this PC changed networks
			continue
		}
		a := s.AddrPort
		out = append(out, a)
		if a.Addr().Is6() {
			nat.IPv6 = true
			continue
		}
		if nat.Any {
			nat.Two = true
			nat.Hard = nat.Hard || a != first
		} else {
			nat.Any, first = true, a
		}
	}
	if first.IsValid() {
		nat.Public = first.Addr()
	}
	if l.mapped.IsValid() && (!nat.Any || l.mapped.Addr() == nat.Public) { // first: it is the surest. Unless it was of another network
		add(l.mapped)
		nat.Opened = true
	}
	for _, a := range out {
		add(a)
	}
	l.hard = nat.Hard
	c.Hard = nat.Hard
	return c, nat
}

func (l *Link) wait(d time.Duration) bool {
	select {
	case <-l.done:
		return false
	case <-time.After(d):
		return true
	}
}

// Connect starts sending to the other side until it answers. The link is up when Connected is closed.
func (l *Link) Connect(c Code) error {
	if c.Host == l.host {
		if l.host {
			return errors.New("Esse é um convite. Aqui entra a resposta de quem recebeu o convite")
		}
		return errors.New("Essa é uma resposta. Aqui entra o convite de quem está hospedando")
	}
	if len(c.Addrs) == 0 {
		return errors.New("Esse código não tem nenhum endereço. A outra pessoa está sem internet?")
	}
	pub, err := ecdh.X25519().NewPublicKey(c.Key[:])
	if err != nil {
		return errCode
	}
	secret, err := l.priv.ECDH(pub)
	if err != nil {
		return errCode
	}
	mine, theirs := l.priv.PublicKey().Bytes(), c.Key[:]
	hostKey, guestKey := mine, theirs
	if !l.host {
		hostKey, guestKey = theirs, mine
	}
	salt := sha256.Sum256(slices.Concat(hostKey, guestKey))
	aead := func(info string) cipher.AEAD {
		k, _ := hkdf.Key(sha256.New, secret, salt[:], "RE-NASCIDO direct v2 "+info, 32)
		b, _ := aes.NewCipher(k)
		g, _ := cipher.NewGCM(b)
		return g
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.keyed.Load() {
		return errors.New("Esse convite já foi usado")
	}
	l.send, l.recv = aead("host"), aead("guest")
	if !l.host {
		l.send, l.recv = l.recv, l.send
	}
	l.peer, l.peerHard, l.secret, l.began = few(c.Addrs), c.Hard, secret, time.Now()
	l.lost = l.began
	l.theirs = bytes.Clone(c.Key[:])
	l.keyed.Store(true)
	go l.beat()
	go l.rel.run()
	return nil
}

// BothHard tells, after Connect, whether both routers use another port for each destination (NAT.Hard). Then neither can be
// told where the other one is, and only the network of the house, IPv6 or a port that a router opened can join the two PCs.
func (l *Link) BothHard() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.hard && l.peerHard
}

// Connected is closed once packets go both ways.
func (l *Link) Connected() <-chan struct{} { return l.connected }

// Up tells whether the other side is there right now.
func (l *Link) Up() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.up
}

// Move takes new addresses of the other side, after it changed networks.
func (l *Link) Move(c Code) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c.Host == l.host || !slices.Equal(c.Key[:], l.theirs) || len(c.Addrs) == 0 {
		return
	}
	to := few(c.Addrs)
	if !slices.Equal(l.peer, to) {
		l.guessing, l.lost = time.Time{}, time.Now() // somewhere else: all the guesses again
		l.shots = bucket{}
	}
	l.peer, l.peerHard = to, c.Hard
}

// Some routers use a new port for every destination, so the other side cannot be told which one it is. When only one of
// the two PCs is behind such a router there is still a way: that PC sends from many sockets at once, which opens as many
// ports, and the other one tries ports at random until it hits any of them.
const (
	fanSize    = 256
	guessTick  = 40 // in each beat
	guessLimit = 15 * time.Minute
	guessOn    = 4 * time.Second // in every guessEach: the other PC may take a while to hear the yes, and a takeover does not wait
	guessEach  = 10 * time.Second
	guessMuch  = 3 * time.Minute // after this, less often
	guessLess  = 25 * time.Second
	beatEach   = 200 * time.Millisecond
	bigFirst   = 10 * time.Second // after this, small pings too: better than nothing
	biggest    = 7 + 1255         // the game's biggest packet, as SendGame sends it
	pingSoon   = 30 * time.Second // after this without a link, its known places are tried once a second
	longest    = 65535
	shortest   = 2048 // is enough for a socket of spread: only pings get there before it is the one in use
)

// spread opens the many sockets, if this is the PC that needs them and it is the turn of this link.
func (l *Link) spread() {
	l.mu.Lock()
	need := !l.up && l.hard && !l.peerHard
	open := l.opening || len(l.fan) > 1 // one is what is left after a link made this way
	l.mu.Unlock()
	all, now := l.opt.limits, time.Now()
	if l.queued && (!need || open && all.over(l, now)) {
		l.fold()
		all.done(l, !need)
		l.queued = false
		return
	}
	if !need || open {
		return
	}
	if l.queued = true; !all.fan(l, now) {
		return
	}
	l.mu.Lock()
	l.folds++
	mine := l.folds
	l.fanTurn = 0
	l.opening = true
	l.mu.Unlock()
	go l.unfold(mine)
}

// unfold opens the sockets of spread one by one, and each is used as soon as it is there: some antivirus takes its time with
// every socket, and the pings do not wait for that.
func (l *Link) unfold(mine int) {
	for range fanSize {
		c, err := l.opt.listen("udp4")
		l.mu.Lock()
		over := l.folds != mine || l.up || l.rel.ended()
		if err == nil && !over {
			l.fan = append(l.fan, c)
		}
		l.mu.Unlock()
		if err == nil && over {
			c.Close()
		} else if err == nil {
			go l.read(c, shortest)
		}
		if over {
			break
		}
	}
	l.mu.Lock()
	if l.folds == mine {
		l.opening = false
	}
	l.mu.Unlock()
}

// fold closes the sockets of spread, but for the one in use.
func (l *Link) fold() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.folds++
	l.opening = false
	l.fan = slices.DeleteFunc(l.fan, func(c conn) bool {
		if c == l.to.sock {
			return false
		}
		c.Close()
		return true
	})
}

// outside is the other side's address on the internet over IPv4. The caller holds mu.
func (l *Link) outside() (netip.AddrPort, bool) {
	for _, a := range l.peer {
		if a.Addr().Is4() && (public(a.Addr()) || !l.real && !a.Addr().IsPrivate()) {
			return a, true
		}
	}
	return netip.AddrPort{}, false
}

// routes is where to look for the other side while there is no link. The caller holds mu.
func (l *Link) routes(now time.Time) []route {
	var to []route
	add := func(r route) {
		if r.sock != nil && !slices.Contains(to, r) {
			to = append(to, r)
		}
	}
	l.beats++
	for _, a := range l.peer {
		if now.Sub(l.lost) > pingSoon && l.beats%int(time.Second/beatEach) != 0 {
			break
		}
		if a.Addr().Is4() {
			add(route{l.v4, a})
		} else {
			add(route{l.v6, a})
		}
	}
	add(l.to)
	for r := range l.learned {
		add(r)
	}
	out, ok := l.outside()
	if !ok {
		return to
	}
	if n := len(l.fan); n > 0 { // all of them in 2 seconds, a part at a time, and then only so that the router does not forget
		part := fanSize/10 + 1
		if l.fanTurn > 3*fanSize {
			part = fanSize/25 + 1
		}
		for range min(n, part) {
			if !l.opt.limits.shoot(l, out.Addr(), now) {
				break
			}
			to = append(to, route{l.fan[l.fanTurn%n], out})
			l.fanTurn++
		}
	} else if l.peerHard && !l.hard {
		if l.guessing.IsZero() {
			l.guessing = time.Now()
		}
		every := guessEach
		if time.Since(l.guessing) > guessMuch {
			every = guessLess
		}
		if t := time.Since(l.guessing); t < guessLimit && t%every < guessOn {
			for range guessTick {
				if !l.opt.limits.shoot(l, out.Addr(), now) {
					break
				}
				to = append(to, route{l.v4, netip.AddrPortFrom(out.Addr(), uint16(1024+mrand.IntN(65536-1024)))})
			}
		}
	}
	return to
}

// beat pings: every way to the other PC while there is no link, and after that only the one in use and any new place the
// other PC is heard from.
func (l *Link) beat() {
	for ; ; l.wait(beatEach) {
		if l.rel.ended() {
			return
		}
		l.spread()
		l.mu.Lock()
		now := time.Now()
		if l.up && now.Sub(l.ponged) > silentAfter {
			l.up, l.guessing, l.lost = false, time.Time{}, now
			l.stats.Drops++
		}
		for r, t := range l.learned {
			if now.Sub(t) > 30*time.Second {
				delete(l.learned, r)
			}
		}
		up := l.up
		// Over IPv6 a packet too big for some network on the way is lost without a word. So a way there is tried with one
		// as big as the game's, or else the link would look fine and the match would not work. But only where a small one was
		// answered from: until then nobody knows who is there.
		large := up || now.Sub(l.began) < bigFirst || now.UnixMilli()/1000%2 == 0
		var to []route
		if up {
			to = []route{l.to}
			for r := range l.learned {
				to = append(to, r)
			}
			to = append(to, l.others(now)...)
		} else {
			to = l.routes(now)
		}
		for n, p := range l.pings {
			if now.Sub(p.at) > 3*time.Second {
				if p.good {
					l.stats.Lost++
				}
				delete(l.pings, n)
			}
		}
		tokens, big := make([]uint64, len(to)), make([]bool, len(to))
		for i, r := range to {
			good := up && i == 0
			big[i] = large && !good && r.addr.Addr().Is6() && l.answered[r]
			tokens[i] = l.token(ping{at: now, to: r, good: good, small: !good && r.addr.Addr().Is6() && !big[i]})
			if good {
				l.stats.Sent++
			}
		}
		l.mu.Unlock()
		for i, r := range to {
			l.ping(r, tokens[i], big[i])
		}
	}
}

func (l *Link) ping(r route, token uint64, big bool) {
	b := binary.BigEndian.AppendUint64([]byte{kPing}, token)
	if big {
		b = append(b, make([]byte, biggest-len(b))...)
	}
	l.writeTo(r, b)
}

// token keeps a ping and returns what goes in it. The caller holds mu.
func (l *Link) token(p ping) uint64 {
	var b [8]byte
	rand.Read(b[:])
	n := binary.BigEndian.Uint64(b[:])
	l.pings[n] = p
	return n
}

func (l *Link) writeTo(r route, b []byte) {
	if !l.keyed.Load() || r.sock == nil {
		return
	}
	n := l.counter.Add(1)
	out := make([]byte, 9, len(b)+overhead)
	out[0] = magic
	binary.BigEndian.PutUint64(out[1:], n)
	var nonce [12]byte
	copy(nonce[4:], out[1:9])
	r.sock.WriteToUDPAddrPort(l.send.Seal(out, nonce[:], b, out[:9]), r.addr)
}

func (l *Link) write(b []byte) {
	l.mu.Lock()
	r := l.to
	l.mu.Unlock()
	l.writeTo(r, b)
}

// SendGame sends one packet of the game. Like any UDP packet, it may be lost.
func (l *Link) SendGame(flow uint16, b []byte) {
	out := make([]byte, 7, 7+len(b))
	out[0] = kGame
	binary.BigEndian.PutUint32(out[1:], l.gameSeq.Add(1))
	binary.BigEndian.PutUint16(out[5:], flow)
	l.write(append(out, b...))
	l.mu.Lock()
	l.stats.GameSent++
	l.stats.Biggest = max(l.stats.Biggest, len(b))
	l.mu.Unlock()
}

// SendPart sends a piece that must get there. It waits while too much is on the way.
func (l *Link) SendPart(b []byte) error { return l.rel.write(b) }

func (l *Link) read(sock conn, size int) {
	buf := make([]byte, size)
	for {
		n, from, err := sock.ReadFromUDPAddrPort(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(time.Millisecond) // Windows reports here that an earlier packet found nobody
			continue
		}
		from = netip.AddrPortFrom(from.Addr().Unmap(), from.Port())
		b := buf[:n]
		if isStun(b) {
			if id, at, ok := stunAnswer(b); ok {
				l.mu.Lock()
				if name, asked := l.asked[id]; asked {
					delete(l.asked, id)
					l.seen[name] = sight{at, time.Now()}
				}
				l.mu.Unlock()
			}
			continue
		}
		if n < overhead+1 || b[0] != magic || !l.keyed.Load() {
			continue
		}
		var nonce [12]byte
		copy(nonce[4:], b[1:9])
		plain, err := l.recv.Open(b[9:9], nonce[:], b[9:], b[:9])
		if err != nil {
			continue
		}
		l.mu.Lock()
		fresh := l.replay.take(binary.BigEndian.Uint64(b[1:9]))
		if fresh {
			if l.heard.IsZero() && !l.host {
				l.began = time.Now() // until now the host's person was still pasting the answer
			}
			l.heard = time.Now()
		}
		inUse := l.up && l.to.sock == sock
		l.mu.Unlock()
		if fresh {
			l.got(route{sock, from}, plain)
		}
		if inUse && len(buf) < longest {
			buf = make([]byte, longest)
		}
	}
}

func (l *Link) got(from route, b []byte) {
	kind, b := b[0], b[1:]
	switch kind {
	case kPing:
		if len(b) >= 8 {
			l.writeTo(from, append([]byte{kPong}, b[:8]...))
			l.heardFrom(from)
		}
	case kPong:
		if len(b) == 8 {
			l.pong(binary.BigEndian.Uint64(b))
		}
	case kGame:
		if len(b) < 6 {
			return
		}
		seq := binary.BigEndian.Uint32(b)
		l.mu.Lock()
		l.stats.GameGot++
		l.stats.Biggest = max(l.stats.Biggest, len(b)-6)
		l.gameNext = max(l.gameNext, seq)
		l.mu.Unlock()
		if l.OnGame != nil {
			l.OnGame(binary.BigEndian.Uint16(b[4:]), b[6:])
		}
	case kPart:
		l.rel.part(b)
	case kAck:
		l.rel.ack(b)
	case kBye:
		l.once.Do(l.shut)
	}
}

// The first way that answers is not always the fastest: IPv6 and IPv4 may go through different cities. So the other known
// ways are tried too, often at first and now and then later, which also keeps them open in case the one in use falls.
const (
	compareSoon  = 500 * time.Millisecond
	compareLater = 20 * time.Second
	compareFirst = 10 * time.Second
	trialNeeds   = 4                    // answers from each way
	worthIt      = 5 * time.Millisecond // and a sixth of the time, to change
)

type trial struct {
	n    int
	best time.Duration
}

// others is the ways to try besides the one in use, when it is time. The caller holds mu.
func (l *Link) others(now time.Time) []route {
	every := compareLater
	if now.Sub(l.since) < compareFirst || now.Sub(l.ponged) > time.Second { // or the one in use went silent
		every = compareSoon
	}
	if now.Sub(l.compared) < every {
		return nil
	}
	l.compared = now
	if l.rounds++; l.rounds > 2*trialNeeds { // a way that was fast an hour ago may not be now
		l.rounds = 0
		clear(l.pace)
	}
	var r []route
	for _, a := range l.peer {
		x := route{l.v4, a}
		if a.Addr().Is6() {
			x.sock = l.v6
		}
		if x.sock != nil && x != l.to {
			r = append(r, x)
		}
	}
	return r
}

// compare notes an answer, and tells whether that way is better than the one in use. The caller holds mu.
func (l *Link) compare(r route, took time.Duration) bool {
	t := l.pace[r]
	if t.n == 0 || took < t.best {
		t.best = took
	}
	t.n++
	l.pace[r] = t
	in := l.pace[l.to]
	return r != l.to && t.n >= trialNeeds && in.n >= trialNeeds && t.best+max(worthIt, in.best/6) < in.best
}

// heardFrom notes a place the other side sends from that is not the one in use, and tries it at once: its router may use a
// port it did not know about, or it changed networks.
func (l *Link) heardFrom(from route) {
	l.mu.Lock()
	_, known := l.learned[from]
	if from == l.to && l.up || !known && len(l.learned) >= 32 {
		l.mu.Unlock()
		return
	}
	l.learned[from] = time.Now()
	n := uint64(0)
	if !known {
		n = l.token(ping{at: time.Now(), to: from, small: from.addr.Addr().Is6()})
	}
	l.mu.Unlock()
	if !known {
		l.ping(from, n, false)
	}
}

func (l *Link) pong(token uint64) {
	l.mu.Lock()
	p, ok := l.pings[token]
	delete(l.pings, token)
	if !ok {
		l.mu.Unlock()
		return
	}
	now := time.Now()
	if p.small && (l.up && p.to != l.to || !l.up && now.Sub(l.began) < bigFirst) { // somebody is there: now the big one
		first := !l.answered[p.to] && len(l.answered) < 64
		if first {
			l.answered[p.to] = true
			token = l.token(ping{at: now, to: p.to})
		}
		l.mu.Unlock()
		if first {
			l.ping(p.to, token, true)
		}
		return
	}
	if p.good && len(l.rtts) < 200000 {
		l.rtts = append(l.rtts, now.Sub(p.at))
	}
	first := false
	var idle []conn
	better := l.compare(p.to, now.Sub(p.at))
	if !l.up || better || p.to != l.to && now.Sub(l.ponged) > time.Second { // the way in use is silent and this one is not
		if better {
			l.stats.Changed++
		}
		l.since, l.rounds, l.pace = now, 0, map[route]trial{}
		l.up, l.to = true, p.to
		l.stats.Way = way(p.to.addr.Addr())
		l.stats.Fan = l.stats.Fan || slices.Contains(l.fan, p.to.sock) || l.peerHard && !slices.Contains(l.peer, p.to.addr)
		clear(l.learned)
		for _, c := range l.fan {
			if c != p.to.sock {
				idle = append(idle, c)
			}
		}
		l.fan = slices.DeleteFunc(l.fan, func(c conn) bool { return c != p.to.sock })
		if l.stats.Took == 0 {
			l.stats.Took, first = max(time.Since(l.began), time.Millisecond), true // the clock of Windows may not have moved
		}
	}
	inUse := p.to == l.to
	if inUse {
		l.ponged = now
	}
	l.mu.Unlock()
	if inUse {
		l.rel.took(now.Sub(p.at))
	}
	for _, c := range idle {
		c.Close()
	}
	if first {
		l.opt.limits.met(p.to.addr.Addr())
		close(l.connected)
	}
}

func way(ip netip.Addr) string {
	switch {
	case ip.IsPrivate() || ip.IsLoopback():
		return WayHome
	case ip.Is6():
		return Way6
	}
	return Way4
}

// Stats is how the link has been so far.
func (l *Link) Stats() Stats {
	l.mu.Lock()
	s, r := l.stats, slices.Clone(l.rtts)
	s.GameLost = max(0, int(l.gameNext)-s.GameGot)
	l.mu.Unlock()
	if len(r) > 0 {
		slices.Sort(r)
		var sum time.Duration
		for _, d := range r {
			sum += d
		}
		s.Average, s.P95, s.Max = sum/time.Duration(len(r)), r[len(r)*95/100], r[len(r)-1]
	}
	return s
}

// window refuses a packet that already came, or is too old to tell.
type window struct {
	top  uint64
	bits [32]uint64
}

func (w *window) take(n uint64) bool {
	const size = 32 * 64
	if n >= 1<<63 { // nobody sends that many: it would only make the count below go around
		return false
	}
	if n > w.top {
		if n-w.top >= size {
			w.bits = [32]uint64{}
		} else {
			for i := w.top + 1; i <= n; i++ {
				w.bits[i/64%32] &^= 1 << (i % 64)
			}
		}
		w.top = n
	} else if w.top-n >= size {
		return false
	}
	if w.bits[n/64%32]&(1<<(n%64)) != 0 {
		return false
	}
	w.bits[n/64%32] |= 1 << (n % 64)
	return true
}
