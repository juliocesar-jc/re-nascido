package direct

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCodeSurvivesChat(t *testing.T) {
	c := Code{Host: true, Hard: true, Addrs: []netip.AddrPort{netip.MustParseAddrPort("192.168.0.10:5000"), netip.MustParseAddrPort("[2001:db8::1]:6000")}}
	rand.Read(c.Key[:])
	s := c.String()
	got, err := ReadCode(" " + strings.ToLower(s[:40]) + "\r\n " + s[40:] + "\n")
	if err != nil || fmt.Sprint(got) != fmt.Sprint(c) {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"", "RNA", s[:len(s)-2], "RNB" + s[3:], s[:20] + "A" + s[21:] + "A", "https://example.com"} {
		if _, err := ReadCode(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
	all := Code{Host: true, Addrs: []netip.AddrPort{netip.MustParseAddrPort("255.255.255.255:9"), netip.MustParseAddrPort("224.0.0.1:9"), netip.MustParseAddrPort("1.2.3.4:0")}}
	if got, err := ReadCode(all.String()); err != nil || len(got.Addrs) != 0 {
		t.Error("addresses that are not one PC:", got.Addrs, err)
	}
}

func TestReplayWindow(t *testing.T) {
	var w window
	for _, c := range []struct {
		n  uint64
		ok bool
	}{{5, true}, {5, false}, {3, true}, {3, false}, {5000, true}, {4999, true}, {4999, false}, {100, false}, {5001, true}, {5000, false}} {
		if w.take(c.n) != c.ok {
			t.Error(c.n, "should be", c.ok)
		}
	}
}

// road is a bad internet between two sockets: it loses, delays and repeats packets. Each side sees only the road.
type road struct {
	a, b       *net.UDPConn // where A and B send to
	toA, toB   netip.AddrPort
	loss       float64
	delay, jit time.Duration
	mu         sync.Mutex
	cut        bool
}

func newRoad(t *testing.T, a, b netip.AddrPort, loss float64, delay, jit time.Duration) *road {
	r := &road{toA: a, toB: b, loss: loss, delay: delay, jit: jit}
	lo := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}
	r.a, _ = net.ListenUDP("udp4", lo)
	r.b, _ = net.ListenUDP("udp4", lo)
	r.a.SetReadBuffer(inbox)
	r.b.SetReadBuffer(inbox)
	t.Cleanup(func() { r.a.Close(); r.b.Close() })
	go r.carry(r.a, r.b, b) // what A sends comes out of the B side
	go r.carry(r.b, r.a, a)
	return r
}

func (r *road) carry(in, out *net.UDPConn, to netip.AddrPort) {
	buf := make([]byte, 65535)
	for {
		n, err := in.Read(buf)
		if err != nil {
			if strings.Contains(err.Error(), "closed") {
				return
			}
			continue
		}
		r.mu.Lock()
		cut := r.cut
		r.mu.Unlock()
		if cut || mrand.Float64() < r.loss {
			continue
		}
		b := bytes.Clone(buf[:n])
		send := func() { out.WriteToUDPAddrPort(b, to) }
		time.AfterFunc(r.delay+time.Duration(mrand.Float64()*float64(r.jit)), send)
		if mrand.Float64() < 0.02 {
			time.AfterFunc(r.delay+r.jit, send)
		}
	}
}

func here(l *Link) netip.AddrPort {
	return netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), l.port(l.v4))
}

func pair(t *testing.T, loss float64, delay, jit time.Duration) (host, guest *Link, r *road, join func()) {
	host, err := New(Options{Host: true})
	if err != nil {
		t.Fatal(err)
	}
	guest, err = New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(host.Close)
	t.Cleanup(guest.Close)
	r = newRoad(t, here(host), here(guest), loss, delay, jit)
	at := func(c *net.UDPConn) []netip.AddrPort {
		return []netip.AddrPort{c.LocalAddr().(*net.UDPAddr).AddrPort()}
	}
	return host, guest, r, func() {
		t.Helper()
		if err := guest.Connect(Code{Host: true, Key: [32]byte(host.priv.PublicKey().Bytes()), Addrs: at(r.b)}); err != nil {
			t.Fatal(err)
		}
		if err := host.Connect(Code{Key: [32]byte(guest.priv.PublicKey().Bytes()), Addrs: at(r.a)}); err != nil {
			t.Fatal(err)
		}
		for _, l := range []*Link{host, guest} {
			select {
			case <-l.Connected():
			case <-time.After(10 * time.Second):
				t.Fatal("the two sides never met")
			}
		}
	}
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// The game's two ports, over a road that loses 1 packet in 10.
func TestTunnelOnABadRoad(t *testing.T) {
	t.Parallel()
	host, guest, _, join := pair(t, 0.10, 40*time.Millisecond, 30*time.Millisecond)

	const lo = "127.0.0.1"
	var from sync.Map
	big := make([]byte, 400<<10)
	rand.Read(big)
	ln, err := net.Listen("tcp4", lo+":0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		from.Store(ip, true)
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Sum", fmt.Sprintf("%x", sha256.Sum256(b)))
		w.Write(big)
	})}
	go srv.Serve(ln)
	defer srv.Close()
	echo, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(lo)})
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		buf := make([]byte, 2000)
		for {
			n, a, err := echo.ReadFromUDP(buf)
			if err != nil {
				return
			}
			from.Store("udp "+a.IP.String(), true)
			echo.WriteToUDP(buf[:n], a)
		}
	}()

	names := make(chan string, 2)
	h := Serve(host, lo, ln.Addr().(*net.TCPAddr).Port, echo.LocalAddr().(*net.UDPAddr).Port, "127.77.0.2")
	h.OnHello = func(n string) { names <- n }
	tcp, udp := freePort(t), freePort(t)
	g, err := Offer(guest, lo, tcp, udp)
	if err != nil {
		t.Fatal(err)
	}
	join()
	go g.Hello("Ana")
	select {
	case n := <-names:
		if n != "Ana" {
			t.Error("name:", n)
		}
	case <-time.After(5 * time.Second):
		t.Error("no name")
	}

	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			up := make([]byte, 60<<10)
			rand.Read(up)
			c := http.Client{Timeout: 40 * time.Second, Transport: &http.Transport{}}
			r, err := c.Post(fmt.Sprintf("http://%s:%d/x", lo, tcp), "application/json", bytes.NewReader(up))
			if err != nil {
				t.Error(err)
				return
			}
			defer r.Body.Close()
			b, err := io.ReadAll(r.Body)
			if err != nil || !bytes.Equal(b, big) || r.Header.Get("Sum") != fmt.Sprintf("%x", sha256.Sum256(up)) {
				t.Error("the bytes changed on the way", len(b), err)
			}
		})
	}
	c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.ParseIP(lo), Port: udp})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	const sent = 400
	go func() {
		for i := range sent {
			b := make([]byte, 1200)
			binary.BigEndian.PutUint32(b, uint32(i))
			c.Write(b)
			time.Sleep(5 * time.Millisecond)
		}
	}()
	got, buf := 0, make([]byte, 2000)
	for {
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, err := c.Read(buf)
		if err != nil {
			break
		}
		if n != 1200 {
			t.Error("size", n)
		}
		got++
	}
	wg.Wait()
	if got < sent*65/100 || got > sent {
		t.Errorf("%d of %d UDP packets came back; about 81%% should, and none twice", got, sent)
	}
	for _, k := range []string{"127.77.0.2", "udp 127.77.0.2"} {
		if _, ok := from.Load(k); !ok {
			t.Error("the server did not see the guest as", k)
		}
	}
	g.mu.Lock()
	n := len(g.streams)
	g.mu.Unlock()
	t.Logf("%d/%d UDP, %d streams left, host %+v", got, sent, n, host.Stats())
}

func TestLinkComesBack(t *testing.T) {
	t.Parallel()
	host, guest, r, join := pair(t, 0, time.Millisecond, 0)
	join()
	set := func(v bool) { r.mu.Lock(); r.cut = v; r.mu.Unlock() }
	set(true)
	time.Sleep(silentAfter + time.Second)
	if host.Up() || guest.Up() {
		t.Fatal("still up without a road")
	}
	set(false)
	time.Sleep(time.Second)
	if !host.Up() || !guest.Up() || host.Stats().Drops != 1 {
		t.Fatal("did not come back", host.Stats())
	}
	guest.Close()
	select {
	case <-host.Done():
	case <-time.After(time.Second):
		t.Fatal("the host did not hear the guest leave")
	}
}

// Who does not have the key says nothing that is heard, and a code used once is not used again.
func TestStranger(t *testing.T) {
	t.Parallel()
	host, guest, _, join := pair(t, 0, 0, 0)
	join()
	evil, _ := New(Options{})
	defer evil.Close()
	evil.Connect(Code{Host: true, Key: [32]byte(host.priv.PublicKey().Bytes()), Addrs: []netip.AddrPort{here(host)}})
	select {
	case <-evil.Connected():
		t.Fatal("a stranger with the invitation came in without the host taking the answer")
	case <-time.After(time.Second):
	}
	if err := host.Connect(Code{Key: [32]byte(evil.priv.PublicKey().Bytes()), Addrs: []netip.AddrPort{here(evil)}}); err == nil {
		t.Error("the invitation was used twice")
	}
	if !guest.Up() {
		t.Error("the friend fell")
	}
}

func TestStunAnswer(t *testing.T) {
	t.Parallel()
	s, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer s.Close()
	go func() {
		buf := make([]byte, 100)
		for {
			n, a, err := s.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			out := append([]byte{1, 1, 0, 12}, buf[4:n]...)
			out = append(out, 0, 0x20, 0, 8, 0, 1)
			out = binary.BigEndian.AppendUint16(out, a.Port()^0x2112)
			ip := a.Addr().Unmap().As4()
			for i := range ip {
				ip[i] ^= buf[4+i]
			}
			s.WriteToUDPAddrPort(append(out, ip[:]...), a)
		}
	}()
	l, _ := New(Options{Host: true})
	defer l.Close()
	c, nat := l.Find(context.Background(), []string{s.LocalAddr().String()})
	if !nat.Any || nat.Two || nat.Hard || nat.IPv6 {
		t.Error(nat)
	}
	found := false
	for _, a := range c.Addrs {
		found = found || a == here(l)
	}
	if !found {
		t.Error("address not found", c.Addrs)
	}
	for _, b := range [][]byte{nil, make([]byte, 20), append([]byte{1, 1, 0xff, 0xff, 0x21, 0x12, 0xa4, 0x42}, make([]byte, 12)...),
		append([]byte{1, 1, 0, 5, 0x21, 0x12, 0xa4, 0x42}, append(make([]byte, 12), 0, 1, 0, 1, 0)...)} {
		if _, _, ok := stunAnswer(b); ok {
			t.Error("understood nonsense", b)
		}
	}
}

// A link made before the clock moved is still up only once: coming back must not announce it again.
func TestInstantLinkComesBack(t *testing.T) {
	l, err := New(Options{Host: true})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for i := range uint64(2) {
		l.mu.Lock()
		l.up, l.began = false, time.Now().Add(time.Hour)
		l.pings[i] = ping{at: time.Now(), to: route{l.v4, here(l)}}
		l.mu.Unlock()
		l.pong(i)
	}
	if !l.Up() || l.Stats().Took <= 0 {
		t.Error(l.Stats())
	}
}

// Two PCs of the same house meet by their addresses there, even with no internet; Outside leaves those addresses out.
func TestSameHouse(t *testing.T) {
	t.Parallel()
	ip, ok := ownAddress(netip.Addr{})
	if !ok {
		t.Skip("this PC is on no network")
	}
	for _, from := range []netip.Addr{{}, ip} {
		h, err1 := New(Options{Host: true, From: from})
		g, err2 := New(Options{From: from})
		if err1 != nil || err2 != nil {
			t.Fatal(err1, err2)
		}
		defer h.Close()
		defer g.Close()
		invite, _ := h.Find(context.Background(), nil)
		answer, _ := g.Find(context.Background(), nil)
		if err := g.Connect(invite); err != nil {
			t.Fatal(err)
		}
		if err := h.Connect(answer); err != nil {
			t.Fatal(err)
		}
		if !met(h, 5*time.Second) || !met(g, 5*time.Second) {
			t.Fatal("not met, leaving by", from)
		}
	}
	o, _ := New(Options{Outside: true})
	defer o.Close()
	if c, _ := o.Find(context.Background(), nil); len(c.Addrs) != 0 {
		t.Error("an address of the house:", c.Addrs)
	}
}

// The slow way answers first and the fast one shows up later: the link moves to it, once, and nothing falls.
func TestFasterWay(t *testing.T) {
	t.Parallel()
	host, guest, slow, _ := pair(t, 0, 40*time.Millisecond, 0)
	fast := newRoad(t, here(host), here(guest), 0, 5*time.Millisecond, 0)
	fast.mu.Lock()
	fast.cut = true
	fast.mu.Unlock()
	at := func(c ...*net.UDPConn) (r []netip.AddrPort) {
		for _, x := range c {
			r = append(r, x.LocalAddr().(*net.UDPAddr).AddrPort())
		}
		return
	}
	if err := guest.Connect(Code{Host: true, Key: [32]byte(host.priv.PublicKey().Bytes()), Addrs: at(slow.b, fast.b)}); err != nil {
		t.Fatal(err)
	}
	if err := host.Connect(Code{Key: [32]byte(guest.priv.PublicKey().Bytes()), Addrs: at(slow.a, fast.a)}); err != nil {
		t.Fatal(err)
	}
	if !met(host, 5*time.Second) || !met(guest, 5*time.Second) {
		t.Fatal("not met")
	}
	fast.mu.Lock()
	fast.cut = false
	fast.mu.Unlock()
	time.Sleep(5 * time.Second)
	for _, x := range []struct {
		l    *Link
		want netip.AddrPort
	}{{guest, at(fast.b)[0]}, {host, at(fast.a)[0]}} {
		x.l.mu.Lock()
		to := x.l.to.addr
		x.l.mu.Unlock()
		if s := x.l.Stats(); to != x.want || s.Changed != 1 || s.Drops != 0 || s.Lost != 0 {
			t.Errorf("sends to %v, want %v: %+v", to, x.want, s)
		}
	}
}
