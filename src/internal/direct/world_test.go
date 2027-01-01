package direct

import (
	"context"
	"encoding/binary"
	"errors"
	mrand "math/rand/v2"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// world is a made up internet, with the two kinds of router that matter: "easy" uses the same port towards everyone,
// "hard" a new one for each destination. Both only let in whoever was written to first, address and port.
type world struct {
	mu    sync.Mutex
	socks map[netip.AddrPort]*vsock
	nats  map[netip.Addr]*vnat
	moved *vnat
	port  uint16
}

type vnat struct {
	ip   netip.Addr
	hard bool
	out  map[[2]netip.AddrPort]uint16 // from and (hard) to: port outside
	in   map[uint16]*vmap
	pc   limits // of who is behind it
}

type vmap struct {
	s  *vsock
	to map[netip.AddrPort]bool
}

type vpacket struct {
	from netip.AddrPort
	b    []byte
}

type vsock struct {
	w    *world
	nat  *vnat // nil = straight on the internet
	at   netip.AddrPort
	in   chan vpacket
	done chan struct{}
	once sync.Once
}

func (s *vsock) ReadFromUDPAddrPort(b []byte) (int, netip.AddrPort, error) {
	select {
	case p := <-s.in:
		return copy(b, p.b), p.from, nil
	case <-s.done:
		return 0, netip.AddrPort{}, net.ErrClosed
	}
}
func (s *vsock) LocalAddr() net.Addr     { return net.UDPAddrFromAddrPort(s.at) }
func (s *vsock) SetReadBuffer(int) error { return nil }
func (s *vsock) Close() error            { s.once.Do(func() { close(s.done) }); return nil }

func (s *vsock) WriteToUDPAddrPort(b []byte, to netip.AddrPort) (int, error) {
	w := s.w
	w.mu.Lock()
	defer w.mu.Unlock()
	from := s.at
	if n := s.nat; n != nil {
		key := [2]netip.AddrPort{s.at}
		if n.hard {
			key[1] = to
		}
		port, ok := n.out[key]
		for !ok {
			port = uint16(1024 + mrand.IntN(64512))
			if n.in[port] == nil {
				n.out[key], n.in[port], ok = port, &vmap{s, map[netip.AddrPort]bool{}}, true
			}
		}
		n.in[port].to[to] = true
		from = netip.AddrPortFrom(n.ip, port)
	}
	dst := w.socks[to]
	if n := w.nats[to.Addr()]; n != nil {
		if m := n.in[to.Port()]; m != nil && m.to[from] && m.s.nat == n { // not if that PC went to another network
			dst = m.s
		}
	}
	if dst != nil {
		select {
		case dst.in <- vpacket{from, append([]byte(nil), b...)}:
		default:
		}
	}
	return len(b), nil
}

func newWorld(t *testing.T) *world {
	w := &world{socks: map[netip.AddrPort]*vsock{}, nats: map[netip.Addr]*vnat{}}
	for _, a := range worldStun {
		s := w.sock(nil, netip.MustParseAddrPort(a))
		w.socks[s.at] = s
		go func() {
			buf := make([]byte, 100)
			for {
				n, from, err := s.ReadFromUDPAddrPort(buf)
				if err != nil {
					return
				}
				s.WriteToUDPAddrPort(stunReply(buf[:n], from), from)
			}
		}()
		t.Cleanup(func() { s.Close() })
	}
	return w
}

var worldStun = []string{"8.8.8.8:3478", "9.9.9.9:3478"}

func stunReply(q []byte, from netip.AddrPort) []byte {
	out := append([]byte{1, 1, 0, 12}, q[4:20]...)
	out = append(out, 0, 0x20, 0, 8, 0, 1)
	out = binary.BigEndian.AppendUint16(out, from.Port()^0x2112)
	ip := from.Addr().Unmap().As4()
	for i := range ip {
		ip[i] ^= q[4+i]
	}
	return append(out, ip[:]...)
}

func (w *world) sock(n *vnat, at netip.AddrPort) *vsock {
	return &vsock{w: w, nat: n, at: at, in: make(chan vpacket, 4096), done: make(chan struct{})}
}

func (w *world) router(ip string, hard bool) *vnat {
	n := &vnat{ip: netip.MustParseAddr(ip), hard: hard, out: map[[2]netip.AddrPort]uint16{}, in: map[uint16]*vmap{}}
	w.mu.Lock()
	w.nats[n.ip] = n
	w.mu.Unlock()
	return n
}

// move puts the guest's next sockets behind another router.
func (w *world) move(n *vnat) { w.mu.Lock(); w.moved = n; w.mu.Unlock() }

func (w *world) link(t *testing.T, host bool, n *vnat) *Link {
	pc := &limits{}
	if n != nil {
		pc = &n.pc
	}
	l, err := New(Options{Host: host, limits: pc, listen: func(network string) (conn, error) {
		if network != "udp4" {
			return nil, errors.New("no IPv6 here")
		}
		w.mu.Lock()
		w.port++
		port := 1000 + w.port
		if !host && w.moved != nil {
			n = w.moved
		}
		w.mu.Unlock()
		return w.sock(n, netip.AddrPortFrom(netip.MustParseAddr("192.168.0.2"), port)), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	return l
}

func met(l *Link, d time.Duration) bool {
	select {
	case <-l.Connected():
		return true
	case <-time.After(d):
		return false
	}
}

func (w *world) join(t *testing.T, hostHard, guestHard bool) (h, g *Link, gn *vnat) {
	hn := w.router("20.0.0.1", hostHard)
	gn = w.router("30.0.0.1", guestHard)
	h, g = w.link(t, true, hn), w.link(t, false, gn)
	invite, nat := h.Find(context.Background(), worldStun)
	if nat.Hard != hostHard || !nat.Two {
		t.Fatal("the host's router:", nat)
	}
	answer, nat := g.Find(context.Background(), worldStun)
	if nat.Hard != guestHard {
		t.Fatal("the guest's router:", nat)
	}
	invite, err1 := ReadCode(invite.String())
	answer, err2 := ReadCode(answer.String())
	if err := errors.Join(err1, err2, g.Connect(invite)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond) // a person in the middle
	if err := h.Connect(answer); err != nil {
		t.Fatal(err)
	}
	return h, g, gn
}

func TestRouters(t *testing.T) {
	for _, c := range []struct {
		name               string
		host, guest, meets bool
	}{{"easy and easy", false, false, true}, {"hard host", true, false, true}, {"hard guest", false, true, true}, {"both hard", true, true, false}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h, g, _ := newWorld(t).join(t, c.host, c.guest)
			limit := 30 * time.Second
			if !c.meets {
				limit = 5 * time.Second
			}
			if met(h, limit) != c.meets || met(g, time.Second) != c.meets {
				t.Fatal("met:", !c.meets)
			}
			if !c.meets {
				return
			}
			var toHost, toGuest atomic.Bool
			h.OnGame = func(uint16, []byte) { toHost.Store(true) }
			g.OnGame = func(uint16, []byte) { toGuest.Store(true) }
			// each side may have come in by another of the many sockets, and the host closes all but its own: who sent to
			// one of the others finds out within a second or two
			for end := time.Now().Add(5 * time.Second); !(toHost.Load() && toGuest.Load()); time.Sleep(100 * time.Millisecond) {
				if time.Now().After(end) {
					t.Fatal("only one way", toHost.Load(), toGuest.Load())
				}
				h.SendGame(1, []byte("oi"))
				g.SendGame(1, []byte("oi"))
			}
			t.Log(h.Stats().Took, g.Stats().Took, "fan:", h.Stats().Fan, g.Stats().Fan)
			if g.Stats().Fan != (c.host || c.guest) {
				t.Error("fan", g.Stats().Fan)
			}
			h.mu.Lock()
			defer h.mu.Unlock()
			if len(h.fan) > 1 {
				t.Error("sockets left open:", len(h.fan))
			}
		})
	}
}

// The guest's phone changes networks in the middle of a match: another address, and a router the host never wrote to.
// Also when one of the routers, before or after, is the hard kind, and when a port the old router opened is still noted.
func TestReunion(t *testing.T) {
	for _, c := range []struct {
		name                string
		host, before, after bool
	}{{"easy", false, false, false}, {"to a hard one", false, false, true}, {"from a hard one", false, true, false}, {"hard to hard", false, true, true}, {"hard host", true, false, false}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			h, g, _ := w.join(t, c.host, c.before)
			if !met(h, 30*time.Second) || !met(g, 5*time.Second) {
				t.Fatal("not met")
			}
			g.Mapped(netip.MustParseAddrPort("30.0.0.1:7777"))
			nodes := newBoard(t, 20)
			open := func() (*DHT, error) { return nodes.client(t), nil }
			go h.reunite(context.Background(), time.Second, open)
			go g.reunite(context.Background(), time.Second, open)
			other := w.router("40.0.0.1", c.after)
			g.mu.Lock()
			w.mu.Lock()
			g.v4.(*vsock).nat = other
			g.to.sock.(*vsock).nat = other
			w.mu.Unlock()
			g.mu.Unlock()
			w.move(other)
			end := time.Now().Add(50 * time.Second)
			for time.Sleep(silentAfter + 1500*time.Millisecond); !(h.Up() && g.Up()); time.Sleep(100 * time.Millisecond) {
				if time.Now().After(end) {
					t.Fatal("never found each other again", h.Stats(), g.Stats())
				}
			}
			h.mu.Lock()
			defer h.mu.Unlock()
			if h.to.addr.Addr() != other.ip {
				t.Error("the host sends to", h.to.addr)
			}
		})
	}
}
