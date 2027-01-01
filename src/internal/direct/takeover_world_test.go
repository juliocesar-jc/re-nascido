package direct

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
)

// The made up internet and board of these tests, for takeover_test.go, which is outside of this package because
// internal/takeover imports it.
type TestWorld struct {
	w *world
	b *board
	t *testing.T
}

func NewTestWorld(t *testing.T) *TestWorld { return &TestWorld{newWorld(t), newBoard(t, 30), t} }

// TestPC is one PC in it, behind its own router.
type TestPC struct {
	Name string
	Me   ed25519.PrivateKey
	in   *TestWorld
	nat  *vnat
	off  atomic.Bool

	mu    sync.Mutex
	socks []*vsock
}

func (x *TestWorld) PC(name, ip string, hard bool) *TestPC {
	_, me, _ := ed25519.GenerateKey(nil)
	return &TestPC{Name: name, Me: me, in: x, nat: x.w.router(ip, hard)}
}

// nowhere is a router that answers to nobody.
func nowhere() *vnat {
	return &vnat{ip: netip.MustParseAddr("240.0.0.1"), out: map[[2]netip.AddrPort]uint16{}, in: map[uint16]*vmap{}}
}

// Cut takes this PC off the internet without a word, as a crash does. Back undoes it.
func (p *TestPC) Cut()  { p.off.Store(true); p.behind(nowhere()) }
func (p *TestPC) Back() { p.off.Store(false); p.behind(p.nat) }

func (p *TestPC) Online(context.Context) bool { return !p.off.Load() }

func (p *TestPC) behind(n *vnat) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.in.w.mu.Lock()
	defer p.in.w.mu.Unlock()
	for _, s := range p.socks {
		s.nat = n
	}
}

func (p *TestPC) Link(host bool) (*Link, error) {
	l, err := New(Options{Host: host, limits: &p.nat.pc, listen: func(network string) (conn, error) {
		if network != "udp4" {
			return nil, errors.New("no IPv6 here")
		}
		w, n := p.in.w, p.nat
		if p.off.Load() {
			n = nowhere()
		}
		w.mu.Lock()
		w.port++
		port := 1000 + w.port
		w.mu.Unlock()
		s := w.sock(n, netip.AddrPortFrom(netip.MustParseAddr("192.168.0.2"), port))
		p.mu.Lock()
		p.socks = append(p.socks, s)
		p.mu.Unlock()
		return s, nil
	}})
	if err == nil {
		l.Find(context.Background(), worldStun)
	}
	return l, err
}

func (p *TestPC) Side(host bool) Side {
	return Side{Name: p.Name, Me: p.Me, Board: func() (*DHT, error) {
		if p.off.Load() {
			return nil, errors.New("no internet")
		}
		return p.in.b.client(p.in.t), nil
	}, Link: func(context.Context) (*Link, error) { return p.Link(host) }}
}
