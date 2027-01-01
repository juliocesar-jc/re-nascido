package direct

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// Tunnel carries the two ports of the game server over a Link: TCP (HTTP and WebSocket) in the reliable part, UDP as it
// is. Only the guest opens connections, and on the host they only ever lead to the game server.

const (
	mHello = iota // the person's name
	mOpen         // id
	mData         // id, bytes
	mEnd          // id: no more bytes this way
	mCut          // id: the connection is over
)

const (
	maxStreams = 64
	// TestFlow is for made up packets that measure the link; they never reach a game.
	TestFlow  = 0xFFFF
	maxFlows  = 8
	flowIdle  = 5 * time.Minute
	flowsEach = 5 // new ones a second, after maxFlows at once: the game has one or two
)

type stream struct {
	c          net.Conn
	in         chan []byte   // to be written to c; nil = no more
	sent, gone bool          // this side ended, the other side ended
	over       chan struct{} // closed when the connection is forgotten
}

type flow struct {
	c    *net.UDPConn // host: to the game server
	addr *net.UDPAddr // guest: the game
	used time.Time
}

// Tunnel is one side of it.
type Tunnel struct {
	l       *Link
	tcp     string // host: where the game server is
	udp     *net.UDPAddr
	as      net.IP // host: the address this guest has for the game server
	OnHello func(name string)

	mu      sync.Mutex
	streams map[uint16]*stream
	busy    int         // host: connections still using something here, even if already forgotten
	cuts    chan uint16 // to be told to the other side: one at a time, so that a silent one costs nothing
	greeted bool
	nextID  uint16
	flows   map[uint16]*flow
	byAddr  map[string]uint16
	opens   bucket // host: of flows
	ln      net.Listener
	game    *net.UDPConn
}

func newTunnel(l *Link) *Tunnel {
	t := &Tunnel{l: l, streams: map[uint16]*stream{}, flows: map[uint16]*flow{}, byAddr: map[string]uint16{}, cuts: make(chan uint16, 2*maxStreams)}
	l.OnPart = t.part
	go func() {
		<-l.Done()
		t.close()
	}()
	go func() {
		for {
			select {
			case <-l.Done():
				return
			case id := <-t.cuts:
				t.say(mCut, id, nil)
			}
		}
	}()
	return t
}

// Serve is the host's side: what comes from the guest reaches the server at ip as if it came from the address as.
func Serve(l *Link, ip string, tcp, udp int, as string) *Tunnel {
	t := newTunnel(l)
	t.tcp = net.JoinHostPort(ip, itoa(tcp))
	t.udp, t.as = &net.UDPAddr{IP: net.ParseIP(ip), Port: udp}, net.ParseIP(as)
	l.OnGame = t.fromGuest
	return t
}

// Offer is the guest's side: the game on this PC finds the friend's server at ip.
func Offer(l *Link, ip string, tcp, udp int) (*Tunnel, error) {
	t := newTunnel(l)
	var err error
	if t.ln, err = net.Listen("tcp4", net.JoinHostPort(ip, itoa(tcp))); err != nil {
		return nil, err
	}
	if t.game, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(ip), Port: udp}); err != nil {
		t.ln.Close()
		return nil, err
	}
	t.game.SetReadBuffer(inbox)
	l.OnGame = t.fromHost
	go t.accept()
	go t.fromGame()
	return t, nil
}

func itoa(n int) string {
	var b [5]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + n%10)
		if n /= 10; n == 0 {
			return string(b[i:])
		}
	}
}

// Hello tells the other side who is here.
func (t *Tunnel) Hello(name string) { t.l.SendPart(append([]byte{mHello}, name...)) }

func (t *Tunnel) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, s := range t.streams {
		s.c.Close()
	}
	for _, f := range t.flows {
		if f.c != nil {
			f.c.Close()
		}
	}
	if t.ln != nil {
		t.ln.Close()
	}
	if t.game != nil {
		t.game.Close()
	}
}

func (t *Tunnel) say(op byte, id uint16, b []byte) error {
	return t.l.SendPart(append(binary.BigEndian.AppendUint16([]byte{op}, id), b...))
}

// tellCut is say(mCut) for who cannot wait.
func (t *Tunnel) tellCut(id uint16) {
	select {
	case t.cuts <- id:
	default:
	}
}

// ---- TCP

func (t *Tunnel) accept() {
	for {
		c, err := t.ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}
		t.mu.Lock()
		if len(t.streams) >= maxStreams {
			t.mu.Unlock()
			c.Close()
			continue
		}
		for t.nextID++; t.streams[t.nextID] != nil; t.nextID++ {
		}
		id := t.nextID
		s := t.add(id, c)
		t.mu.Unlock()
		go func() {
			if t.say(mOpen, id, nil) != nil {
				c.Close()
				return
			}
			t.pump(id, s)
		}()
	}
}

// add keeps a connection. The caller holds mu.
func (t *Tunnel) add(id uint16, c net.Conn) *stream {
	s := &stream{c: c, in: make(chan []byte, 1024), over: make(chan struct{})}
	t.streams[id] = s
	return s
}

// forget lets go of a connection, if it is still kept. The caller holds mu.
func (t *Tunnel) forget(id uint16, s *stream) bool {
	if t.streams[id] != s {
		return false
	}
	delete(t.streams, id)
	close(s.over)
	return true
}

// pump sends what c says until it ends.
func (t *Tunnel) pump(id uint16, s *stream) {
	go t.drain(id, s)
	buf := make([]byte, partMax-3)
	for {
		n, err := s.c.Read(buf)
		if n > 0 && t.say(mData, id, buf[:n]) != nil {
			s.c.Close()
			return
		}
		if err == io.EOF {
			t.say(mEnd, id, nil)
			t.ended(id, s, true)
			return
		} else if err != nil {
			t.cut(id, s, true)
			return
		}
	}
}

// drain writes to c what the other side said.
func (t *Tunnel) drain(id uint16, s *stream) {
	for {
		select {
		case <-t.l.Done():
			return
		case <-s.over:
			return
		case b := <-s.in:
			if b == nil {
				if c, ok := s.c.(*net.TCPConn); ok {
					c.CloseWrite()
				}
				t.ended(id, s, false)
				return
			}
			if _, err := s.c.Write(b); err != nil {
				t.cut(id, s, true)
				return
			}
		}
	}
}

// ended notes that one direction is over, and forgets the connection after both.
func (t *Tunnel) ended(id uint16, s *stream, mine bool) {
	t.mu.Lock()
	if mine {
		s.sent = true
	} else {
		s.gone = true
	}
	over := s.sent && s.gone && t.forget(id, s)
	t.mu.Unlock()
	if over {
		s.c.Close()
	}
}

func (t *Tunnel) cut(id uint16, s *stream, tell bool) {
	t.mu.Lock()
	here := t.forget(id, s)
	c := s.c // dial may be putting the real one there
	t.mu.Unlock()
	c.Close()
	if here && tell {
		t.tellCut(id)
	}
}

// part handles one message of the other side. It must not wait for this side's own messages to be confirmed.
func (t *Tunnel) part(b []byte) {
	if len(b) > 0 && b[0] == mHello {
		if t.OnHello != nil && !t.greeted { // once: a name does not change in the middle
			t.greeted = true
			go t.OnHello(string(b[1:min(len(b), 200)]))
		}
		return
	}
	if len(b) < 3 {
		return
	}
	op, id, b := b[0], binary.BigEndian.Uint16(b[1:]), b[3:]
	t.mu.Lock()
	s := t.streams[id]
	if op == mOpen && s == nil && t.tcp != "" && len(t.streams) < maxStreams && t.busy < 2*maxStreams {
		// the bytes that follow wait in s.in until the server answered
		s = t.add(id, &pending{})
		t.busy++
		t.mu.Unlock()
		go t.dial(id, s)
		return
	}
	t.mu.Unlock()
	if s == nil {
		if op == mOpen {
			t.tellCut(id)
		}
		return
	}
	switch op {
	case mData, mEnd:
		if op == mEnd {
			b = nil
		} else if len(b) == 0 {
			return
		}
		select {
		case s.in <- b:
		default: // whoever should read this stopped reading
			t.cut(id, s, true)
		}
	case mCut:
		t.cut(id, s, false)
	}
}

// pending stands for a connection that is still being made.
type pending struct{ net.Conn }

func (*pending) Close() error { return nil }

func (t *Tunnel) dial(id uint16, s *stream) {
	defer func() {
		t.mu.Lock()
		t.busy--
		t.mu.Unlock()
	}()
	d := net.Dialer{Timeout: 5 * time.Second, LocalAddr: &net.TCPAddr{IP: t.as}}
	c, err := d.Dial("tcp4", t.tcp)
	if err != nil {
		t.cut(id, s, true)
		return
	}
	t.mu.Lock()
	here := t.streams[id] == s && !t.l.rel.ended()
	if here {
		s.c = c
	}
	t.mu.Unlock()
	if !here {
		c.Close()
		return
	}
	t.pump(id, s)
}

// ---- UDP

// fromGame reads what the game on the guest's PC sends to "the server".
func (t *Tunnel) fromGame() {
	buf := make([]byte, 65535)
	for {
		n, addr, err := t.game.ReadFromUDP(buf)
		if errors.Is(err, net.ErrClosed) {
			return
		} else if err != nil {
			time.Sleep(time.Millisecond)
			continue
		}
		t.mu.Lock()
		id, ok := t.byAddr[addr.String()]
		if !ok {
			t.oldFlows()
			for t.nextID++; t.flows[t.nextID] != nil || t.nextID == TestFlow; t.nextID++ {
			}
			id = t.nextID
			t.flows[id], t.byAddr[addr.String()] = &flow{addr: addr}, id
		}
		t.flows[id].used = time.Now()
		t.mu.Unlock()
		t.l.SendGame(id, buf[:n])
	}
}

// oldFlows makes room for one more: it forgets who has been silent and, if that is not enough, who has been for longest.
// The caller holds mu.
func (t *Tunnel) oldFlows() {
	oldest := time.Now()
	for _, f := range t.flows {
		if f.used.Before(oldest) {
			oldest = f.used
		}
	}
	for id, f := range t.flows {
		if time.Since(f.used) > flowIdle || len(t.flows) >= maxFlows && !f.used.After(oldest) {
			delete(t.flows, id)
			if f.addr != nil {
				delete(t.byAddr, f.addr.String())
			}
			if f.c != nil {
				f.c.Close()
			}
		}
	}
}

func (t *Tunnel) fromHost(id uint16, b []byte) {
	t.mu.Lock()
	f := t.flows[id]
	if f != nil {
		f.used = time.Now()
	}
	t.mu.Unlock()
	if f != nil {
		t.game.WriteToUDP(b, f.addr)
	}
}

func (t *Tunnel) fromGuest(id uint16, b []byte) {
	if id == TestFlow {
		return
	}
	t.mu.Lock()
	f := t.flows[id]
	if f == nil {
		if !t.opens.take(time.Now(), maxFlows, flowsEach) {
			t.mu.Unlock()
			return
		}
		t.oldFlows()
		c, err := net.DialUDP("udp4", &net.UDPAddr{IP: t.as}, t.udp)
		if err != nil {
			t.mu.Unlock()
			return
		}
		c.SetReadBuffer(inbox)
		f = &flow{c: c}
		t.flows[id] = f
		go t.fromServer(id, c)
	}
	f.used = time.Now()
	t.mu.Unlock()
	f.c.Write(b)
}

func (t *Tunnel) fromServer(id uint16, c *net.UDPConn) {
	buf := make([]byte, 65535)
	for {
		n, err := c.Read(buf)
		if errors.Is(err, net.ErrClosed) {
			return
		} else if err != nil {
			time.Sleep(time.Millisecond)
			continue
		}
		t.l.SendGame(id, buf[:n])
	}
}
