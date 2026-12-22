package httpapi

import (
	"net"
	"net/http"
	"sync"
)

// friendConns is how many TCP connections one friend's address may hold at a time.
const friendConns = 32

// gate decides who may connect: this PC always, anyone else only if Server.Allow accepts the address.
type gate struct {
	allow func(net.IP) bool
	mu    sync.Mutex
	open  map[string]int
}

func (g *gate) enter(a net.Addr) (leave func(), ok bool) {
	t, isTCP := a.(*net.TCPAddr)
	if !isTCP {
		return nil, false
	}
	if t.IP.IsLoopback() {
		return func() {}, true
	}
	if g.allow == nil || !g.allow(t.IP) {
		return nil, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	key := t.IP.String()
	if g.open[key] >= friendConns {
		return nil, false
	}
	g.open[key]++
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			g.open[key]--
			g.mu.Unlock()
		})
	}, true
}

// gatedConn frees its place when it closes.
type gatedConn struct {
	net.Conn
	leave func()
	srv   *Server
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
	return h == "" || h == "127.0.0.1" || h == "localhost" || s.Address != "" && h == s.Address
}
