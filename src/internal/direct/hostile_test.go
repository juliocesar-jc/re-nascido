package direct

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"sync"
	"testing"
	"time"
)

// putMax leaves a note that no other can ever replace.
func putMax(ctx context.Context, d *DHT, key ed25519.PrivateKey, v string) {
	pub := key.Public().(ed25519.PublicKey)
	_, hs := d.search(ctx, pub, "", false)
	sig := string(ed25519.Sign(key, salted("", math.MaxInt64, v)))
	for _, h := range hs {
		d.ask(ctx, h.addr, "put", map[string]any{"k": string(pub), "seq": int64(math.MaxInt64), "sig": sig, "token": h.token, "v": v})
	}
}

// rubbish is well closed, and means nothing.
func (m *Meeting) rubbish(key ed25519.PrivateKey, text string) string {
	n := make([]byte, 12)
	rand.Read(n)
	return string(m.seal.Seal(n, n, []byte(text), key.Public().(ed25519.PublicKey)))
}

func TestStuckNote(t *testing.T) {
	t.Parallel()
	b := newBoard(t, 30)
	d := b.client(t)
	defer d.Close()
	_, k, _ := ed25519.GenerateKey(nil)
	if n := d.Put(t.Context(), k, []byte("good")); n < 2 {
		t.Fatal(n)
	}
	putMax(t.Context(), d, k, "evil")
	if n, err := d.putAt(t.Context(), k, "", []byte("good")); n != 0 || !errors.Is(err, errStuck) {
		t.Error(n, err)
	}
	if n := d.look(t.Context(), k.Public().(ed25519.PublicKey), "", true); !n.stuck {
		t.Error(n)
	}
}

// Four notes that can never be written over, in the boxes of the first place of a door: who comes gets in by the next one,
// and who hosts hears that it is time for another door.
func TestDoorStuck(t *testing.T) {
	t.Parallel()
	w, b := newWorld(t), newBoard(t, 30)
	host := w.side(t, b, "A", true, w.router("44.0.0.1", false))
	m, _ := OpenMeeting(NewShort())
	door := m.Door(host.Me.Public().(ed25519.PublicKey))
	worn := make(chan bool, 9)
	host.Worn = func() { worn <- true }
	host.Spoiled = func() { t.Error("a door is not a code") }
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ready := make(chan bool)
	go door.Host(ctx, host, func() { close(ready) }, func(r *Request) { r.Accept() })
	<-ready
	bad := b.client(t)
	defer bad.Close()
	at := door.place(0)
	for i := range doorBoxes {
		putMax(ctx, bad, at.mail(i), at.rubbish(at.mail(i), "{}"))
	}
	c, done := context.WithTimeout(ctx, 60*time.Second)
	defer done()
	l, err := door.Join(c, w.side(t, b, "B", false, w.router("44.0.0.2", false)), func(*Link) error { return nil }, func(Found, bool) {})
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	select {
	case <-worn:
	case <-time.After(20 * time.Second):
		t.Error("who hosts never noticed")
	}
}

// With every place like that nobody gets in, and the person is not told that it is the fault of their internet.
func TestDoorAllStuck(t *testing.T) {
	t.Parallel()
	w, b := newWorld(t), newBoard(t, 30)
	host := w.side(t, b, "A", true, w.router("45.0.0.1", false))
	m, _ := OpenMeeting(NewShort())
	door := m.Door(host.Me.Public().(ed25519.PublicKey))
	d := b.client(t)
	defer d.Close()
	for n := range 6 { // more than can be left behind while somebody looks
		at := door.place(n)
		for i := range doorBoxes {
			putMax(t.Context(), d, at.mail(i), at.rubbish(at.mail(i), "{}"))
		}
	}
	link := w.link(t, true, w.router("45.0.0.3", false))
	link.Find(t.Context(), worldStun)
	c, _ := link.Code()
	at := door.place(0)
	if err := at.leave(t.Context(), d, host.Me, at.salt(), at.card(true, host, c.bare().String())); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	_, err := door.Join(t.Context(), w.side(t, b, "B", false, w.router("45.0.0.2", false)), func(*Link) error { return nil }, func(Found, bool) { t.Error("the request is nowhere") })
	if !errors.Is(err, ErrSpoiled) {
		t.Error(err)
	}
	t.Log(time.Since(began).Round(time.Second))
}

// Cards nobody can answer, and an old request put back again and again, count as rubbish too.
func TestDoorJunkCards(t *testing.T) {
	t.Parallel()
	w, b := newWorld(t), newBoard(t, 30)
	host := w.side(t, b, "A", true, w.router("46.0.0.1", false))
	m, _ := OpenMeeting(NewShort())
	door := m.Door(host.Me.Public().(ed25519.PublicKey))
	worn := make(chan bool, 9)
	host.Worn = func() { worn <- true }
	ready := make(chan bool)
	go door.Host(t.Context(), host, func() { close(ready) }, func(r *Request) { t.Error("that is nobody") })
	<-ready
	d := b.client(t)
	defer d.Close()
	at := door.place(0)
	for i := range doorBoxes {
		d.Put(t.Context(), at.mail(i), []byte(at.rubbish(at.mail(i), fmt.Sprintf(`{"c":%q}`, Code{Key: [32]byte{byte(i)}}.String()))))
	}
	select {
	case <-worn:
	case <-time.After(40 * time.Second):
		t.Error("who hosts never noticed")
	}
}

// Somebody with a short code makes one of its notes impossible to replace: who hosts hears it, once, to make another.
func TestCodeKilled(t *testing.T) {
	t.Parallel()
	for name, key := range map[string]func(*Meeting) ed25519.PrivateKey{"invitation": func(m *Meeting) ed25519.PrivateKey { return m.host }, "answer": func(m *Meeting) ed25519.PrivateKey { return m.guest }} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, b := newWorld(t), newBoard(t, 30)
			host := w.side(t, b, "A", true, w.router("47.0.0.1", false))
			m, _ := OpenMeeting(NewShort())
			told := make(chan bool, 9)
			host.Spoiled = func() { told <- true }
			host.Worn = func() { t.Error("it is not a door") }
			ready := make(chan bool)
			go m.Host(t.Context(), host, func() { close(ready) }, func(*Request) {})
			<-ready
			d := b.client(t)
			defer d.Close()
			at := m.place(0)
			putMax(t.Context(), d, key(at), at.rubbish(key(at), "{}"))
			select {
			case <-told:
			case <-time.After(30 * time.Second):
				t.Error("who hosts never noticed")
			}
			if name == "invitation" {
				if err := m.Host(t.Context(), host, func() { t.Error("it does not work") }, nil); !errors.Is(err, ErrSpoiled) {
					t.Error(err)
				}
			}
		})
	}
}

// One person, one request: the last one. And who stopped saying that they wait is gone.
func TestOneRequestEach(t *testing.T) {
	defer func(a, b, c time.Duration) { renewEach, renewLook, renewGone = a, b, c }(renewEach, renewLook, renewGone)
	renewEach, renewLook, renewGone = 2*time.Second, time.Second, 8*time.Second
	w, b := newWorld(t), newBoard(t, 30)
	m, _ := OpenMeeting(NewShort())
	reqs, ready, over := make(chan *Request, 9), make(chan bool), make(chan error, 1)
	ctx, stop := context.WithCancel(t.Context())
	go func() {
		over <- m.Host(ctx, w.side(t, b, "A", true, w.router("48.0.0.1", false)), func() { close(ready) }, func(r *Request) { reqs <- r })
	}()
	defer func() { stop(); <-over }()
	<-ready
	gone := func(r *Request, d time.Duration) bool {
		select {
		case <-r.Gone:
			<-r.Link.Done()
			return true
		case <-time.After(d):
			return false
		}
	}
	guest := w.side(t, b, "B", false, w.router("48.0.0.2", false))
	ask := func() (func(), chan error) {
		c, leave := context.WithCancel(t.Context())
		end := make(chan error, 1)
		go func() {
			_, err := m.Join(c, guest, func(*Link) error { return nil }, func(Found, bool) {})
			end <- err
		}()
		return leave, end
	}
	_, end1 := ask()
	first := <-reqs
	if gone(first, 2*renewGone) {
		t.Fatal("they are there, and were given up")
	}
	leave, end2 := ask()
	second := <-reqs
	if !gone(first, time.Second) {
		t.Error("two requests of one person")
	}
	if err := <-end1; !errors.Is(err, ErrRefused) {
		t.Error("the one before heard", err)
	}
	if gone(second, 0) {
		t.Error("the new one went too")
	}
	first.Accept() // too late: says nothing
	leave()
	<-end2
	if !gone(second, 3*renewGone) {
		t.Error("there is nobody there, and the request stays")
	}
}

// victim counts what is sent to somebody who never answers.
type victim struct {
	mu      sync.Mutex
	n, size int
}

func (c *victim) WriteToUDPAddrPort(b []byte, _ netip.AddrPort) (int, error) {
	c.mu.Lock()
	c.n++
	c.size += len(b)
	c.mu.Unlock()
	return len(b), nil
}

// A code that points at somebody else: no big packet goes there, no more than two addresses of theirs are tried, and what
// is sent has an end.
func TestNotAWeapon(t *testing.T) {
	t.Parallel()
	for _, k := range []struct {
		name, ip string
		hard     bool
		most     int // kB in 10 seconds
	}{{"IPv6", "2600::6", false, 5}, {"guesses", "66.6.6.6", true, 80}} {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			v := &victim{}
			pc := &limits{}
			l, _ := New(Options{Host: true, limits: pc, listen: func(string) (conn, error) {
				return &shared{w.sock(nil, netip.MustParseAddrPort("30.0.0.1:1000")), v}, nil
			}})
			defer l.Close()
			c := Code{Key: [32]byte(w.link(t, false, nil).priv.PublicKey().Bytes()), Hard: k.hard}
			for i := range maxAddrs {
				c.Addrs = append(c.Addrs, netip.AddrPortFrom(netip.MustParseAddr(k.ip), uint16(9000+i)))
			}
			if err := l.Connect(c); err != nil {
				t.Fatal(err)
			}
			time.Sleep(10 * time.Second)
			v.mu.Lock()
			t.Logf("in 10 s, %d packets, %d kB", v.n, v.size/1000)
			if v.size > k.most*1000 || v.n == 0 {
				t.Error("too much")
			}
			v.mu.Unlock()
		})
	}
}

// strangers say that they have the hard kind of router, each somewhere else, and never come: 4 at a time, for 35 seconds
// each. It is what they make this PC send in all that time.
func strangers(m *limits, began time.Time, minutes int) (sent int) {
	var all [4]*Link
	for s := range minutes * 60 {
		now := began.Add(time.Duration(s) * time.Second)
		for k := range all {
			if s%35 == 0 {
				all[k] = &Link{}
			}
			if s%35%25 < 10 {
				for range guessTick * 5 {
					if m.shoot(all[k], netip.AddrFrom4([4]byte{66, byte(s / 35 >> 8), byte(s / 35), byte(k)}), now) {
						sent++
					}
				}
			}
		}
	}
	return sent
}

// Strangers who never come use up what there is for strangers, and not what there is for friends. What goes out to who did
// not answer has an end, for all of them, for one IP and for a friend.
func TestShots(t *testing.T) {
	m, began := &limits{}, time.Unix(1e9, 0)
	sent, most := strangers(m, began, 20), shotsHalf+shotsHalfAll*20*60
	if sent > most {
		t.Error(sent, "packets to strangers, more than", most)
	}
	now, home := began.Add(20*time.Minute), netip.MustParseAddr("30.0.0.1")
	if m.shoot(&Link{}, home, now) && m.shoot(&Link{}, home, now) && m.unknown.n > 100 {
		t.Error("the strangers were supposed to leave nothing")
	}
	for n := range 3 { // friends, one after the other, with all the guesses of five windows
		friend, got := &Link{known: true}, 0
		for range 5 * guessTick * 5 * int(guessOn.Seconds()) {
			if m.shoot(friend, home, now) {
				got++
			}
		}
		if got != 4000 {
			t.Error("friend", n, "had", got, "guesses")
		}
	}
	m = &limits{}
	one := 0
	for range 9 { // other keys, the same place
		l := &Link{}
		for range shotsPlace {
			if m.shoot(l, home, now) {
				one++
			}
		}
	}
	if one != shotsPlace {
		t.Error(one, "packets to one IP")
	}
	m = &limits{}
	one = 0
	for range 9 {
		l := &Link{known: true}
		for range 2 * shotsFriend {
			if m.shoot(l, home, now) {
				one++
			}
		}
	}
	if one != 2*shotsHalf {
		t.Error("in all", one)
	}
}

// Who really comes has all the guesses again the next time, even if nobody here knows them. Who does not come, does not.
func TestShotsAgain(t *testing.T) {
	h, _, _ := newWorld(t).join(t, false, true)
	if !met(h, 30*time.Second) {
		t.Fatal("no link")
	}
	left := func() (n int) {
		for now := time.Now(); h.opt.limits.shoot(&Link{}, netip.MustParseAddr("30.0.0.1"), now); n++ {
		}
		return n
	}
	if n := left(); n != shotsPlace {
		t.Error(n, "guesses after they came")
	}
	if n := left(); n > 1 {
		t.Error(n, "guesses more, and nobody came")
	}
}

// The turns for the many sockets: friends first, then strangers who had none, then who had one and did not come.
func TestTurns(t *testing.T) {
	m, now := &limits{}, time.Unix(1e9, 0)
	link := func(known bool) *Link {
		l := &Link{opt: Options{limits: m}, done: make(chan struct{})}
		l.rel = &reliable{l: l}
		if known {
			l.Known()
		}
		return l
	}
	a, b, c, friend := link(false), link(false), link(false), link(true)
	if !m.fan(a, now) || !m.fan(b, now) || m.fan(c, now) || m.over(a, now.Add(fanFor-time.Second)) {
		t.Fatal("two at a time")
	}
	if m.fan(friend, now) || !m.over(a, now.Add(time.Second)) {
		t.Fatal("a friend waits for a stranger")
	}
	m.done(a, false)
	if m.over(b, now.Add(time.Second)) {
		t.Error("two left for one friend")
	}
	if m.fan(c, now) || !m.fan(friend, now) {
		t.Fatal("the friend is not the first")
	}
	m.fan(a, now)
	now = now.Add(fanFor + time.Second)
	if m.over(friend, now) || !m.over(b, now) {
		t.Fatal("who leaves")
	}
	m.done(b, false)
	m.fan(b, now)
	if m.fan(b, now) || !m.fan(c, now) { // a was cut short, c came before it
		t.Error("who had a turn is not the last")
	}
	m.done(c, false)
	if m.fan(b, now) || !m.fan(a, now) {
		t.Error("who was cut short is before who had a whole turn")
	}
	now = now.Add(fanFriend * fanFor)
	if m.over(friend, now) {
		t.Error("a friend gave the turn to who already had one and did not come")
	}
	if m.fan(link(false), now); !m.over(friend, now) {
		t.Error("a friend who never comes keeps the turn forever")
	}
}

// What one PC really opens: the game makes some 15 connections of HTTP in its first seconds, 5 or 6 in the same one, keeps
// a WebSocket, and talks UDP from one port in each match (seen in the log of a match by the direct link). The launcher asks
// for news all the time. Here the game opens twice in a row, each time with a match that falls and comes back twice, and
// nothing is lost to the limits.
func TestGameTwice(t *testing.T) {
	t.Parallel()
	const lo = "127.0.0.1"
	ln, err := net.Listen("tcp4", lo+":0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wait" {
			select {
			case <-time.After(400 * time.Millisecond):
			case <-r.Context().Done():
			}
		}
		fmt.Fprint(w, "ok")
	})}
	go srv.Serve(ln)
	defer srv.Close()
	echo, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(lo)})
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		buf := make([]byte, 100)
		for {
			n, a, err := echo.ReadFromUDP(buf)
			if err != nil {
				return
			}
			echo.WriteToUDP(buf[:n], a)
		}
	}()
	host, guest, _, join := pair(t, 0, 20*time.Millisecond, 0)
	Serve(host, lo, ln.Addr().(*net.TCPAddr).Port, echo.LocalAddr().(*net.UDPAddr).Port, "127.77.0.8")
	tcp, udp := freePort(t), freePort(t)
	if _, err := Offer(guest, lo, tcp, udp); err != nil {
		t.Fatal(err)
	}
	join()
	get := func(path string) {
		c := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		r, err := c.Get(fmt.Sprintf("http://%s:%d%s", lo, tcp, path))
		if err != nil {
			t.Error(err)
			return
		}
		r.Body.Close()
	}
	var wg, polls sync.WaitGroup
	ctx, stop := context.WithCancel(t.Context())
	for range 2 {
		polls.Go(func() {
			for ctx.Err() == nil {
				get("/wait")
			}
		})
	}
	for range 2 {
		for range 15 {
			wg.Go(func() { get("/") })
		}
		for range 2 { // a long one, as the WebSocket is
			wg.Go(func() { get("/wait") })
		}
		for range 3 {
			c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.ParseIP(lo), Port: udp})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			c.Write([]byte("oi"))
			c.SetReadDeadline(time.Now().Add(3 * time.Second))
			if _, err := c.Read(make([]byte, 9)); err != nil {
				t.Error("the first packet of a match was lost:", err)
			}
		}
		wg.Wait()
	}
	stop()
	polls.Wait()
}

type shared struct {
	*vsock
	v *victim
}

func (s *shared) WriteToUDPAddrPort(b []byte, to netip.AddrPort) (int, error) {
	return s.v.WriteToUDPAddrPort(b, to)
}

// Over IPv6 a way is only good once a big packet got through, and the big one only goes where a small one was answered.
func TestBigPackets(t *testing.T) {
	t.Parallel()
	for _, narrow := range []bool{false, true} {
		w := newWorld(t)
		var mu sync.Mutex
		var sizes []int
		side := func(host bool, at string) *Link {
			n := 0
			l, err := New(Options{Host: host, limits: &limits{}, listen: func(network string) (conn, error) {
				n++
				s := w.sock(nil, netip.AddrPortFrom(netip.MustParseAddr(at), uint16(1000+n)))
				w.mu.Lock()
				w.socks[s.at] = s
				w.mu.Unlock()
				return &pipe{s, func(size int) bool {
					mu.Lock()
					defer mu.Unlock()
					sizes = append(sizes, size)
					return !narrow || size < 600
				}}, nil
			}})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(l.Close)
			return l
		}
		h, g := side(true, "2600::1"), side(false, "2600::2")
		at := func(l *Link) Code {
			return Code{Host: l.host, Key: [32]byte(l.priv.PublicKey().Bytes()), Addrs: []netip.AddrPort{l.v6.(*pipe).at}}
		}
		if err := errors.Join(g.Connect(at(h)), h.Connect(at(g))); err != nil {
			t.Fatal(err)
		}
		if met(h, 3*time.Second) == narrow || met(g, time.Second) == narrow {
			t.Error("narrow:", narrow, "and met:", !narrow)
		}
		mu.Lock()
		if len(sizes) == 0 || sizes[0] > 100 || slices.Max(sizes) < biggest {
			t.Error("sizes", sizes[:min(len(sizes), 9)])
		}
		mu.Unlock()
		if narrow && !met(h, bigFirst+3*time.Second) {
			t.Error("better than nothing, and nothing")
		}
	}
}

type pipe struct {
	*vsock
	fits func(int) bool
}

func (p *pipe) WriteToUDPAddrPort(b []byte, to netip.AddrPort) (int, error) {
	if !p.fits(len(b)) {
		return len(b), nil
	}
	return p.vsock.WriteToUDPAddrPort(b, to)
}

// Twelve guests who never come, on a PC with the hard kind of router: two at a time have the many sockets, the others get
// their turn, and who is really there gets in.
func TestAbsentGuests(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	h := w.router("50.0.0.1", true)
	var all []*Link
	open := func() (n, links int) {
		for _, l := range all {
			l.mu.Lock()
			if k := len(l.fan); k > 0 {
				n, links = n+k, links+1
			}
			l.mu.Unlock()
		}
		return
	}
	for range 12 {
		l := w.link(t, true, h)
		l.Find(t.Context(), worldStun)
		x := w.link(t, false, nil)
		if err := l.Connect(Code{Key: [32]byte(x.priv.PublicKey().Bytes()), Addrs: []netip.AddrPort{netip.MustParseAddrPort("66.6.6.6:99")}}); err != nil {
			t.Fatal(err)
		}
		all = append(all, l)
	}
	time.Sleep(2 * time.Second)
	if n, links := open(); links != maxFans || n != maxFans*fanSize {
		t.Error(n, "sockets of", links, "links")
	}
	for _, l := range all[:10] { // given up
		l.Close()
	}
	time.Sleep(500 * time.Millisecond)
	if n, links := open(); links != maxFans || n != maxFans*fanSize {
		t.Error("after that,", n, "sockets of", links, "links")
	}
	g := w.link(t, false, w.router("50.0.0.2", false))
	answer, _ := g.Find(t.Context(), worldStun)
	l := w.link(t, true, h)
	invite, _ := l.Find(t.Context(), worldStun)
	if err := errors.Join(g.Connect(invite), l.Connect(answer)); err != nil {
		t.Fatal(err)
	}
	if !met(l, 75*time.Second) {
		t.Error("never had a turn")
	}
	h.pc.mu.Lock()
	defer h.pc.mu.Unlock()
	if len(h.pc.fans) > maxFans || len(h.pc.waits) > 2 {
		t.Error("turns left behind", len(h.pc.fans), len(h.pc.waits))
	}
}

// A guest that uses another flow in each packet does not make this PC open sockets without end, and the game, which opens
// a few at once, loses none.
func TestManyFlows(t *testing.T) {
	t.Parallel()
	s, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer s.Close()
	from := make(chan string, 1000)
	go func() {
		buf := make([]byte, 100)
		for {
			_, a, err := s.ReadFromUDP(buf)
			if err != nil {
				return
			}
			from <- a.String()
		}
	}()
	h, _, _, join := pair(t, 0, 0, 0)
	tn := Serve(h, "127.0.0.1", 1, s.LocalAddr().(*net.UDPAddr).Port, "127.77.0.9")
	join()
	count := func() int {
		time.Sleep(200 * time.Millisecond)
		all := map[string]bool{}
		for len(from) > 0 {
			all[<-from] = true
		}
		return len(all)
	}
	for i := range maxFlows {
		tn.fromGuest(uint16(1+i), []byte("x"))
	}
	if n := count(); n != maxFlows {
		t.Error("the game opened", maxFlows, "and", n, "got there")
	}
	for i, end := 0, time.Now().Add(2*time.Second); time.Now().Before(end); i++ {
		tn.fromGuest(uint16(100+i%60000), []byte("x"))
	}
	if n := count(); n == 0 || n > 3*flowsEach {
		t.Error(n, "new sockets in 2 seconds")
	}
}

// How often, and how fast, two PCs meet when one of them has the hard kind of router. Off unless RENASCIDO_RATE is set.
func TestHardRate(t *testing.T) {
	if os.Getenv("RENASCIDO_RATE") == "" {
		t.Skip("RENASCIDO_RATE is not set")
	}
	for name, hostHard := range map[string]bool{"hard host": true, "hard guest": false} {
		t.Run(name, func(t *testing.T) {
			var took []time.Duration
			var mu sync.Mutex
			const n = 40
			for range n / 4 {
				var wg sync.WaitGroup
				for range 4 {
					wg.Go(func() {
						h, g, _ := newWorld(t).join(t, hostHard, !hostHard)
						if met(h, 35*time.Second) && met(g, time.Second) {
							mu.Lock()
							took = append(took, h.Stats().Took)
							mu.Unlock()
						}
						h.Close()
						g.Close()
					})
				}
				wg.Wait()
			}
			slices.Sort(took)
			t.Logf("%d of %d met; median %v, slowest %v", len(took), n, took[len(took)/2].Round(time.Millisecond), took[len(took)-1].Round(time.Millisecond))
		})
	}
}
