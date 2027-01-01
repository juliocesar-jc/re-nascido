package hubhttp

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"renascido/internal/hub"
)

type key struct{ private ed25519.PrivateKey }

func newKey() key { _, k, _ := ed25519.GenerateKey(rand.Reader); return key{k} }

func (k key) ID() string           { return hex.EncodeToString(k.private.Public().(ed25519.PublicKey)) }
func (k key) Sign(b []byte) []byte { return ed25519.Sign(k.private, b) }

// wire is a server on this PC, and everything that passed through the network.
type wire struct {
	t    *testing.T
	hub  *hub.Hub
	srv  *Server
	key  key
	addr netip.AddrPort

	mu   sync.Mutex
	said [][]byte // bodies and addresses asked
	last map[string][]byte
}

func start(t *testing.T, s hub.Settings) *wire {
	t.Helper()
	w := &wire{t: t, key: newKey(), last: map[string][]byte{}}
	s.Name = "Noite"
	var err error
	if w.hub, err = hub.New(hub.Config{ID: w.key.ID(), Me: hub.Profile{Name: "Host"}, Settings: s}); err != nil {
		t.Fatal(err)
	}
	if w.srv, err = Serve(w.hub, w.key); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.mu.Lock()
		w.said = append(w.said, []byte(r.URL.String()), b)
		w.last[r.URL.Path] = b
		w.mu.Unlock()
		r.Body = io.NopCloser(bytes.NewReader(b))
		w.srv.ServeHTTP(rw, r)
	}))
	w.addr = netip.MustParseAddrPort(web.Listener.Addr().String())
	t.Cleanup(func() { w.srv.Close(); web.Close() })
	return w
}

// from makes a client that comes from an address of its own.
func (w *wire) from(n int, k key) *Client {
	c := NewClient(w.addr, w.key.ID(), k)
	c.http.Transport.(*http.Transport).DialContext = (&net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, byte(n+1))}}).DialContext
	w.t.Cleanup(c.Close)
	return c
}

func (w *wire) member(n int) (*Client, key) {
	w.t.Helper()
	k := newKey()
	c := w.from(n, k)
	if a, err := c.Join(w.t.Context(), hub.Profile{Name: fmt.Sprint("P", n)}, ""); err != nil || a.State != hub.In {
		w.t.Fatalf("%+v %v", a, err)
	}
	return c, k
}

func (w *wire) post(path string, body []byte, n int) int {
	w.t.Helper()
	t := &http.Transport{DisableKeepAlives: true, DialContext: (&net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, byte(n+1))}}).DialContext}
	r, err := (&http.Client{Transport: t}).Post("http://"+w.addr.String()+Path+path, "application/octet-stream", bytes.NewReader(body))
	if err != nil {
		w.t.Fatal(err)
	}
	io.Copy(io.Discard, r.Body)
	r.Body.Close()
	return r.StatusCode
}

func public() hub.Settings { return hub.Settings{Public: true} }

// Two people talk, and one of them learns at once that they were sent away.
func TestTalk(t *testing.T) {
	w := start(t, public())
	a, _ := w.member(1)
	b, bk := w.member(2)
	if c, err := a.Hello(t.Context()); err != nil || c.Name != "Noite" || c.Players != 3 {
		t.Fatalf("%+v %v", c, err)
	}
	heard := make(chan hub.Update, 100)
	over := make(chan error, 1)
	go func() {
		over <- b.Follow(t.Context(), func(u hub.Update) { heard <- u }, func(err error) { t.Error(err) })
	}()
	wait := func(what string, ok func(hub.Update) bool) time.Duration {
		t.Helper()
		began := time.Now()
		for {
			select {
			case u := <-heard:
				if ok(u) {
					return time.Since(began)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("never heard: ", what)
			}
		}
	}
	wait("itself", func(u hub.Update) bool { return u.View != nil && len(u.View.Members) == 3 })
	time.Sleep(100 * time.Millisecond)
	go a.Do(t.Context(), hub.Act{Do: hub.Say, Text: "oi"})
	if took := wait("oi", func(u hub.Update) bool { return len(u.Events) == 1 && u.Events[0].Text == "oi" }); took > 700*time.Millisecond {
		t.Errorf("the chat took %v", took)
	}
	var e *hub.Error
	if err := a.Do(t.Context(), hub.Act{Do: hub.Kick, ID: bk.ID()}); !errors.As(err, &e) || e.Code != hub.ErrNotAllowed {
		t.Fatal(err)
	}
	if err := w.hub.Do(w.key.ID(), hub.Act{Do: hub.Kick, ID: bk.ID(), Text: "tchau"}); err != nil {
		t.Fatal(err)
	}
	wait("the end", func(u hub.Update) bool { return u.Answer.Why == hub.WhyKicked && u.Answer.Reason == "tchau" })
	if err := <-over; err != nil {
		t.Error(err)
	}
	if _, err := a.Ping(t.Context()); err != nil {
		t.Error(err)
	}
}

// What was captured on the network opens nothing, and nobody speaks for another.
// With a long code nobody told whose server it is: the client asks, and from then on takes no other.
func TestWhose(t *testing.T) {
	w := start(t, hub.Settings{Public: true})
	c := NewClient(w.addr, "", newKey())
	t.Cleanup(c.Close)
	if id, err := c.Whose(t.Context()); err != nil || id != w.key.ID() {
		t.Fatal(id, err)
	}
	if a, err := c.Join(t.Context(), hub.Profile{Name: "P"}, ""); err != nil || a.State != hub.In {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestReplayAndForgery(t *testing.T) {
	w := start(t, public())
	a, _ := w.member(1)
	if err := a.Do(t.Context(), hub.Act{Do: hub.Say, Text: "uma vez"}); err != nil {
		t.Fatal(err)
	}
	call, opening := w.last[Path+"call"], w.last[Path+"open"]
	if code := w.post("call", call, 1); code != http.StatusForbidden {
		t.Errorf("again: %d", code)
	}
	if code := w.post("call", call, 2); code != http.StatusUnauthorized {
		t.Errorf("from another address: %d", code)
	}
	bad := bytes.Clone(call)
	binary.BigEndian.PutUint64(bad[sidLen:], 40) // the same with a new number
	if code := w.post("call", bad, 1); code != http.StatusForbidden {
		t.Errorf("renumbered: %d", code)
	}
	bad = bytes.Clone(call)
	bad[len(bad)-1] ^= 1
	if code := w.post("call", bad, 1); code != http.StatusForbidden {
		t.Errorf("changed: %d", code)
	}
	// the opening may be sent again, but it makes a session nobody can use, and the real one goes on
	for range 6 {
		w.post("open", opening, 3)
	}
	if err := a.Do(t.Context(), hub.Act{Do: hub.Ready, On: true}); err != nil {
		t.Error(err)
	}
	said := 0
	for _, e := range w.hub.Poll(done(), w.key.ID(), hub.Mark{}).Events {
		if e.Kind == hub.EvChat {
			said++
		}
	}
	if said != 1 {
		t.Errorf("said %d times", said)
	}
	// somebody else's name on an opening
	var o struct {
		Proto        int
		ID, Key, Sig any
	}
	json.Unmarshal(opening, &o)
	o.ID = newKey().ID()
	b, _ := json.Marshal(map[string]any{"proto": o.Proto, "id": o.ID, "key": o.Key, "sig": o.Sig})
	if code := w.post("open", b, 4); code != http.StatusForbidden {
		t.Errorf("another id: %d", code)
	}
	if _, err := w.from(4, w.key).Join(t.Context(), hub.Profile{}, ""); err == nil {
		t.Error("the host came in by the network")
	}
}

func done() context.Context { c, stop := context.WithCancel(context.Background()); stop(); return c }

// Nothing readable goes through the network, and a wrong host gets nothing at all.
func TestPasswordStaysHere(t *testing.T) {
	pass := hub.Secret("abacaxi")
	w := start(t, hub.Settings{Password: &pass})
	w.hub.Room("4321Z")
	me := newKey()
	c := w.from(1, me)
	if h, err := c.Hello(t.Context()); err != nil || h.Name != "" || !h.Password {
		t.Fatalf("%+v %v", h, err)
	}
	if a, err := c.Join(t.Context(), hub.Profile{Name: "Fulana"}, "banana"); err != nil || a.State != hub.Password || a.Left != 4 {
		t.Fatalf("%+v %v", a, err)
	}
	if a, err := c.Join(t.Context(), hub.Profile{Name: "Fulana"}, "abacaxi"); err != nil || a.State != hub.In {
		t.Fatalf("%+v %v", a, err)
	}
	c.Do(t.Context(), hub.Act{Do: hub.Say, Text: "segredo"})
	all := string(bytes.Join(w.said, []byte("\n")))
	for _, s := range []string{"abacaxi", hub.PasswordKey("abacaxi", w.key.ID()), "segredo", "Fulana", "4321Z"} {
		if strings.Contains(all, s) {
			t.Errorf("%q was readable on the network", s)
		}
	}
	w.mu.Lock()
	w.said = nil
	w.mu.Unlock()
	other := NewClient(w.addr, newKey().ID(), me)
	if _, err := other.Join(t.Context(), hub.Profile{}, "abacaxi"); !errors.Is(err, ErrOther) {
		t.Fatal(err)
	}
	if len(w.said) != 2 { // only the hello
		t.Errorf("%d things were sent to another host", len(w.said))
	}
	// somebody in the middle, at another address, passing everything to the real host
	middle := NewClient(netip.MustParseAddrPort("10.1.2.3:5080"), w.key.ID(), me)
	middle.http.Transport.(*http.Transport).DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", w.addr.String())
	}
	if _, err := middle.Hello(t.Context()); !errors.Is(err, ErrOther) {
		t.Error(err)
	}
}

func TestLimits(t *testing.T) {
	w := start(t, public())
	if code := w.post("call", make([]byte, 100<<10), 1); code != http.StatusRequestEntityTooLarge {
		t.Errorf("too long: %d", code)
	}
	if code := w.post("open", make([]byte, 100<<10), 1); code != http.StatusRequestEntityTooLarge {
		t.Errorf("too long: %d", code)
	}
	for _, b := range []string{"", "{}", `{"proto":1}`, "\x00"} {
		if code := w.post("open", []byte(b), 1); code < 400 || code >= 500 {
			t.Errorf("open %q: %d", b, code)
		}
		if code := w.post("call", []byte(b), 1); code != http.StatusBadRequest {
			t.Errorf("call %q: %d", b, code)
		}
	}
	a, _ := w.member(2)
	if err := a.Do(t.Context(), hub.Act{Do: hub.Say, Text: strings.Repeat("a", maxAsk)}); err == nil {
		t.Error("a long one was sent")
	}
	for name, change := range map[string]func(*http.Request){
		"page":   func(r *http.Request) { r.Header.Set("Origin", "http://x") },
		"fetch":  func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "none") },
		"method": func(r *http.Request) { r.Method = "PUT" },
		"path":   func(r *http.Request) { r.URL.Path = Path + "x" },
		"key":    func(r *http.Request) { r.URL.RawQuery = "k=zz" },
	} {
		r := httptest.NewRequest("GET", Path+"hello?k="+strings.Repeat("0", 64), nil)
		change(r)
		o := httptest.NewRecorder()
		if w.srv.ServeHTTP(o, r); o.Code < 400 {
			t.Errorf("%s: %d", name, o.Code)
		}
	}
	many := 0
	for range 2 * greetingsBurst {
		if w.post("open", nil, 5) == http.StatusTooManyRequests {
			many++
		}
	}
	if many == 0 {
		t.Error("an address may knock forever")
	}
	flood := 0
	for range 3 * callsAtOnce {
		if _, err := a.Ping(t.Context()); err != nil {
			flood++
		}
	}
	if flood == 0 {
		t.Error("a member may ask forever")
	}
}

// The server forgets the session (it was restarted, the PC slept): the seat is taken again without anybody noticing.
func TestComesBack(t *testing.T) {
	was, wasRetry := pollFor, retry
	pollFor, retry = 100*time.Millisecond, 50*time.Millisecond
	w := start(t, public())
	a, k := w.member(1)
	ctx, stop := context.WithCancel(t.Context())
	views := make(chan hub.Update, 1000)
	var wg sync.WaitGroup
	wg.Go(func() { a.Follow(ctx, func(u hub.Update) { views <- u }, func(error) {}) })
	defer func() { stop(); wg.Wait(); pollFor, retry = was, wasRetry }()
	<-views
	w.srv.mu.Lock()
	clear(w.srv.sessions)
	w.srv.mu.Unlock()
	if err := w.hub.Do(k.ID(), hub.Act{Do: hub.Leave}); err != nil { // and also the person
		t.Fatal(err)
	}
	for end := time.After(5 * time.Second); ; {
		select {
		case u := <-views:
			if u.View != nil && slices.ContainsFunc(u.Events, func(e hub.Event) bool { return e.Kind == hub.EvJoined }) && len(w.hub.Addresses()) == 1 {
				w.srv.Close()
				for u := range views {
					if u.Answer.Why == hub.WhyClosed {
						return
					}
				}
			}
		case <-end:
			t.Fatal("did not come back")
		}
	}
}

// A server that answers every question at once does not make this PC ask without a pause.
func TestEagerServer(t *testing.T) {
	was := pollFor
	defer func() { pollFor = was }()
	pollFor = time.Nanosecond
	w := start(t, public())
	a, _ := w.member(1)
	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	n := 0
	a.Follow(ctx, func(hub.Update) { n++ }, func(error) {})
	if n == 0 || n > int(time.Second/followEach)+1 {
		t.Error(n, "questions in a second")
	}
}

// Everybody at once, from their own PC.
func TestManyClients(t *testing.T) {
	w := start(t, public())
	const n = 10
	var wg sync.WaitGroup
	var mu sync.Mutex
	states := map[string]int{}
	for i := range n {
		wg.Go(func() {
			c := w.from(10+i, newKey())
			a, err := c.Join(t.Context(), hub.Profile{Name: "x"}, "")
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			states[a.State]++
			mu.Unlock()
			for range 5 {
				wg.Go(func() { c.Ping(t.Context()) })
				c.Do(t.Context(), hub.Act{Do: hub.Say, Text: "oi"})
				ctx, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
				c.Poll(ctx, hub.Mark{Rev: 1 << 60})
				stop()
			}
		})
	}
	wg.Wait()
	if states[hub.In] != hub.Seats-1 || states[hub.Queue] != n-hub.Seats+1 {
		t.Error(states)
	}
}

func TestWindow(t *testing.T) {
	var w window
	for _, c := range []struct {
		n    uint64
		want bool
	}{{0, false}, {1, true}, {1, false}, {5, true}, {3, true}, {3, false}, {70, true}, {5, false}, {6, false}, {7, true}, {69, true}, {1 << 63, true}, {70, false}, {1<<63 - 63, true}, {1<<64 - 1, true}, {1<<64 - 1, false}} {
		if got := w.take(c.n); got != c.want {
			t.Errorf("take(%d) = %v", c.n, got)
		}
	}
}

func FuzzReadRequest(f *testing.F) {
	for _, s := range []string{`{"op":"join","profile":{"name":"Ana","color":-3}}`, `{"op":"poll","after":{"rev":1,"event":2}}`, `{"op":"do","act":{"do":"say","text":"\u202e\ud800"}}`,
		`{"op":"do","act":{"do":"report","link":{"ping":-1,"loss":1e308}}}`, `{"op":"do","act":{"do":"choose","choice":-1,"vote":1}}`, `{"op":"do","act":{"do":"settings","Settings":{}}}`, `[`, `{"op":"do","act":{"options":[1]}}`} {
		f.Add([]byte(s))
	}
	h, err := hub.New(hub.Config{ID: strings.Repeat("a", 64), Settings: hub.Settings{Name: "x", Public: true}})
	if err != nil {
		f.Fatal(err)
	}
	guest := strings.Repeat("b", 64)
	f.Fuzz(func(t *testing.T, b []byte) {
		q, err := readRequest(b)
		if err != nil {
			return
		}
		if q.Act.Settings != nil {
			t.Fatal("settings came by the network")
		}
		h.Join(guest, q.Profile, "10.0.0.1", q.Pass)
		h.Do(guest, q.Act)
		u := h.Poll(done(), h.Poll(done(), strings.Repeat("a", 64), hub.Mark{}).View.You, q.After)
		was, _ := json.Marshal(u)
		u.Tidy()
		if now, _ := json.Marshal(u); !bytes.Equal(was, now) {
			t.Fatalf("the hub gave what a client would change:\n%s\n%s", was, now)
		}
	})
}

func FuzzTidy(f *testing.F) {
	f.Add([]byte(`{"view":{"vote":{"options":["a"],"ballots":[{"choice":9}],"winner":7},"members":[{"name":"\u202e","link":{"loss":-9}}],"room":"<b>"}}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		var u hub.Update
		if json.Unmarshal(b, &u) != nil {
			return
		}
		u.Tidy()
		if u.View == nil || u.View.Vote == nil {
			return
		}
		for _, x := range u.View.Vote.Ballots {
			_ = u.View.Vote.Options[x.Choice]
		}
		if n := u.View.Vote.Winner; n >= 0 {
			_ = u.View.Vote.Options[n]
		}
	})
}

// The server waits for the calls in the middle when it closes, and who calls meanwhile hears that it is over.
func TestCallsWhileClosing(t *testing.T) {
	w := start(t, public())
	a, _ := w.member(1)
	w.srv.mu.Lock()
	w.srv.busy++
	w.srv.mu.Unlock()
	began, over := time.Now(), make(chan struct{})
	go func() { w.srv.Close(); close(over) }()
	for range 5 {
		var e *hub.Error
		if err := a.Do(t.Context(), hub.Act{Do: hub.Ready, On: true}); err != nil && !errors.As(err, &e) {
			t.Error(err)
		}
	}
	u := make(chan hub.Update, 10)
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	go a.Follow(ctx, func(x hub.Update) { u <- x }, func(error) {})
	select {
	case x := <-u:
		if x.Answer.Why != hub.WhyClosed {
			t.Errorf("%+v", x.Answer)
		}
	case <-ctx.Done():
		t.Error("nothing was told")
	}
	w.srv.mu.Lock()
	w.srv.busy--
	w.srv.mu.Unlock()
	<-over
	if d := time.Since(began); d > parting+500*time.Millisecond {
		t.Error("closed after", d)
	}
}
