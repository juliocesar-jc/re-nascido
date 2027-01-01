package httpapi

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
)

// friendConns is how many TCP connections one friend's address may hold at a time.
const friendConns = 32

// With a hub (see Server.Hub) anybody may connect to speak to it, but with fewer connections: strangerConns for each
// address and maxStrangers of all of them.
const (
	strangerConns = 8
	maxStrangers  = 64
)

// ThisPC is where the game of this PC comes from. The rest of 127.x is not: a friend on a direct link gets an address there.
func ThisPC(ip net.IP) bool { return ip.Equal(net.IPv4(127, 0, 0, 1)) || ip.Equal(net.IPv6loopback) }

// gate decides who may connect: this PC always, anyone else only if Server.Allow accepts the address. With hub the ones
// it does not accept may connect too, and Server.stranger keeps them out of everything but the hub.
type gate struct {
	allow     func(net.IP) bool
	hub       bool
	mu        sync.Mutex
	open      map[string]int
	strangers int
}

func (g *gate) enter(a net.Addr) (leave func(), ok bool) {
	t, isTCP := a.(*net.TCPAddr)
	if !isTCP {
		return nil, false
	}
	if ThisPC(t.IP) {
		return func() {}, true
	}
	known, most := g.allow != nil && g.allow(t.IP), friendConns
	if !known {
		if !g.hub {
			return nil, false
		}
		most = strangerConns
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	key := t.IP.String()
	if g.open[key] >= most || !known && g.strangers >= maxStrangers {
		return nil, false
	}
	g.open[key]++
	if !known {
		g.strangers++
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			if g.open[key]--; g.open[key] <= 0 {
				delete(g.open, key)
			}
			if !known {
				g.strangers--
			}
			g.mu.Unlock()
		})
	}, true
}

// gatedConn frees its place when it closes.
type gatedConn struct {
	net.Conn
	leave func()
	srv   *Server
	game  atomic.Bool // something else than the hub was asked here
}

type connKey struct{}

// withConn lets a request find the connection it came by.
func withConn(ctx context.Context, c net.Conn) context.Context {
	for {
		switch x := c.(type) {
		case *gatedConn:
			return context.WithValue(ctx, connKey{}, x)
		case *peekConn:
			c = x.Conn
		case *tls.Conn:
			c = x.NetConn()
		default:
			return ctx
		}
	}
}

// stranger tells whether a request is of somebody who may only speak to the hub. The connection is marked first, so that
// whoever loses their place at this very moment loses it too (see Drop).
func (s *Server) stranger(r *http.Request) bool {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(h)
	if s.Hub == nil || ThisPC(ip) {
		return false
	}
	if c, ok := r.Context().Value(connKey{}).(*gatedConn); ok {
		c.game.Store(true)
	}
	return s.Allow == nil || !s.Allow(ip)
}

// toHub answers a request to the server of friends. It is for people on other PCs only: who hosts asks it directly.
func (s *Server) toHub(w http.ResponseWriter, r *http.Request) {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ThisPC(net.ParseIP(h)) {
		http.NotFound(w, r)
		return
	}
	s.Hub.ServeHTTP(w, r)
}

func (c *gatedConn) Close() error { c.leave(); c.srv.untrack(c); return c.Conn.Close() }

// knownHost: the request names an address this server really has. A web page that points its own name at this
// PC (DNS rebinding) is refused.
func (s *Server) knownHost(r *http.Request) bool {
	if r.TLS != nil {
		return true // the hosts-file setup uses the original name
	}
	h := r.Host
	if n, _, err := net.SplitHostPort(h); err == nil {
		h = n
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() { // an address, not a name: always this PC
		return true
	}
	return h == "" || h == "127.0.0.1" || h == "localhost" || s.Address != "" && h == s.Address
}
