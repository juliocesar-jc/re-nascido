package hubhttp

import (
	"context"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"renascido/internal/hub"
)

const (
	maxSessions    = 128
	sessionsEach   = 4 // of one address
	unprovedFor    = 10 * time.Second
	idleFor        = 2 * time.Minute
	pollsEach      = 2 // at a time, of one session
	callsAtOnce    = 30
	callEach       = 50 * time.Millisecond // one more call
	greetingsBurst = 20                    // hello and open, of one address
	greetingEach   = time.Second
	maxGreeters    = 1000
	parting        = time.Second // for the last news to leave when the server closes
)

// pollFor is how long a question waits for news. Changed by the tests.
var pollFor = 15 * time.Second

// session is one launcher that opened a secret with this one.
type session struct {
	id, addr   string
	ask, reply cipher.AEAD
	got        window
	proved     bool // something closed with the secret arrived, so it is really them
	used       time.Time
	polls      int
	calls      allowance
}

// allowance is a number of things at once, that comes back with time.
type allowance struct {
	used float64
	at   time.Time
}

func (a *allowance) take(burst int, each time.Duration) bool {
	now := time.Now()
	a.used = max(0, a.used-float64(now.Sub(a.at))/float64(each))
	a.at = now
	if a.used+1 > float64(burst) {
		return false
	}
	a.used++
	return true
}

// Server answers the members of one hub.
type Server struct {
	hub  *hub.Hub
	me   Signer
	key  *ecdh.PrivateKey
	stop context.CancelFunc
	over context.Context

	mu       sync.Mutex
	sessions map[[sidLen]byte]*session
	greeters map[string]*allowance
	busy     int // calls being answered. Not a WaitGroup: more of them come while Close waits, to hear that it is over
	closed   bool
}

// Serve starts to answer for h, and makes its time pass, until Close. me is the key of who hosts.
func Serve(h *hub.Hub, me Signer) (*Server, error) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	s := &Server{hub: h, me: me, key: k, sessions: map[[sidLen]byte]*session{}, greeters: map[string]*allowance{}}
	s.over, s.stop = context.WithCancel(context.Background())
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-s.over.Done():
				return
			case <-t.C:
				h.Tick()
				s.sweep()
			}
		}
	}()
	return s, nil
}

// Close closes the hub too, and gives everybody a moment to hear of it.
func (s *Server) Close() {
	s.mu.Lock()
	was := s.closed
	s.closed = true
	s.mu.Unlock()
	if was {
		return
	}
	s.hub.Close()
	for end := time.Now().Add(parting); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		s.mu.Lock()
		n := s.busy
		s.mu.Unlock()
		if n == 0 {
			break
		}
	}
	s.stop()
}

// sweep forgets the sessions nobody uses.
func (s *Server) sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, x := range s.sessions {
		if x.polls == 0 && (now.Sub(x.used) > idleFor || !x.proved && now.Sub(x.used) > unprovedFor) {
			delete(s.sessions, k)
		}
	}
	for k, g := range s.greeters {
		if now.Sub(g.at) > greetingsBurst*greetingEach {
			delete(s.greeters, k)
		}
	}
}

func fail(w http.ResponseWriter, code int) { http.Error(w, http.StatusText(code), code) }

// ServeHTTP answers everything under Path.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" { // a web page
		fail(w, http.StatusForbidden)
		return
	}
	from, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		fail(w, http.StatusForbidden)
		return
	}
	addr := from.Addr().Unmap().String()
	switch r.Method + " " + r.URL.Path {
	case "GET " + Path + "hello":
		s.hello(w, r, addr)
	case "POST " + Path + "open":
		s.open(w, r, addr)
	case "POST " + Path + "call":
		s.call(w, r, addr)
	default:
		fail(w, http.StatusNotFound)
	}
}

// greets limits how often one address may make this PC sign and verify.
func (s *Server) greets(addr string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.greeters[addr]
	if g == nil {
		if len(s.greeters) >= maxGreeters {
			return false
		}
		g = &allowance{}
		s.greeters[addr] = g
	}
	return g.take(greetingsBurst, greetingEach)
}

func (s *Server) hello(w http.ResponseWriter, r *http.Request, addr string) {
	if !s.greets(addr) {
		fail(w, http.StatusTooManyRequests)
		return
	}
	theirs, ok := unhex(r.URL.Query().Get("k"), 32)
	if !ok {
		fail(w, http.StatusBadRequest)
		return
	}
	at := ""
	if a, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		if p, err := netip.ParseAddrPort(a.String()); err == nil {
			at = p.Addr().Unmap().String()
		}
	}
	b, _ := json.Marshal(hello{Proto, s.me.ID(), at, s.key.PublicKey().Bytes(), theirs, s.hub.Card()})
	write(w, signed{b, s.me.Sign(helloText(b))})
}

func write(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

// read takes the whole body, or answers that it is too long.
func read(w http.ResponseWriter, r *http.Request, most int64) ([]byte, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, most))
	var big *http.MaxBytesError
	if errors.As(err, &big) {
		fail(w, http.StatusRequestEntityTooLarge)
	} else if err != nil {
		fail(w, http.StatusBadRequest)
	}
	return b, err == nil
}

type opened struct {
	Session []byte `json:"session"`
}

func (s *Server) open(w http.ResponseWriter, r *http.Request, addr string) {
	if !s.greets(addr) {
		fail(w, http.StatusTooManyRequests)
		return
	}
	b, ok := read(w, r, 1024)
	if !ok {
		return
	}
	var o opening
	if json.Unmarshal(b, &o) != nil || o.Proto != Proto {
		fail(w, http.StatusBadRequest)
		return
	}
	mine := s.key.PublicKey().Bytes()
	if o.ID == s.me.ID() || !verify(o.ID, openText(s.me.ID(), o.ID, mine, o.Key), o.Sig) {
		fail(w, http.StatusForbidden)
		return
	}
	theirs, err := ecdh.X25519().NewPublicKey(o.Key)
	if err != nil {
		fail(w, http.StatusBadRequest)
		return
	}
	shared, err := s.key.ECDH(theirs)
	if err != nil {
		fail(w, http.StatusBadRequest)
		return
	}
	var sid [sidLen]byte
	rand.Read(sid[:])
	x := &session{id: o.ID, addr: addr, used: time.Now()}
	if x.ask, x.reply, err = keys(shared, sid[:], s.me.ID(), o.ID, mine, o.Key); err != nil {
		fail(w, http.StatusInternalServerError)
		return
	}
	if !s.keep(sid, x) {
		fail(w, http.StatusServiceUnavailable)
		return
	}
	write(w, opened{sid[:]})
}

// keep notes a new session. One address only takes the place of its own.
func (s *Server) keep(sid [sidLen]byte, x *session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	var worst [sidLen]byte
	var old *session
	for k, y := range s.sessions {
		if y.addr != x.addr {
			continue
		}
		n++
		if old == nil || old.proved && !y.proved || old.proved == y.proved && y.used.Before(old.used) {
			worst, old = k, y
		}
	}
	if n >= sessionsEach {
		delete(s.sessions, worst)
	}
	if s.closed || len(s.sessions) >= maxSessions {
		return false
	}
	s.sessions[sid] = x
	return true
}

// find is the session of a call that really came from its owner and was never seen before.
func (s *Server) find(b []byte, addr string) (*session, uint64, request, int) {
	if len(b) < headerLen {
		return nil, 0, request{}, http.StatusBadRequest
	}
	sid, n := [sidLen]byte(b[:sidLen]), binary.BigEndian.Uint64(b[sidLen:headerLen])
	s.mu.Lock()
	defer s.mu.Unlock()
	x := s.sessions[sid]
	if x == nil || x.addr != addr {
		return nil, 0, request{}, http.StatusUnauthorized
	}
	text, err := x.ask.Open(nil, nonce(n), b[headerLen:], b[:headerLen])
	if err != nil || !x.got.take(n) {
		return nil, 0, request{}, http.StatusForbidden
	}
	x.used = time.Now()
	if !x.proved {
		x.proved = true
		for k, y := range s.sessions { // they opened again: the one of before is over
			if y != x && y.id == x.id && y.proved {
				delete(s.sessions, k)
			}
		}
	}
	if !x.calls.take(callsAtOnce, callEach) {
		return nil, 0, request{}, http.StatusTooManyRequests
	}
	q, err := readRequest(text)
	if err != nil {
		return nil, 0, request{}, http.StatusBadRequest
	}
	if q.Op == opPoll {
		if x.polls >= pollsEach {
			return nil, 0, request{}, http.StatusTooManyRequests
		}
		x.polls++
	}
	s.busy++
	return x, n, q, 0
}

func (s *Server) call(w http.ResponseWriter, r *http.Request, addr string) {
	b, ok := read(w, r, headerLen+maxAsk+16)
	if !ok {
		return
	}
	x, n, q, code := s.find(b, addr)
	if code != 0 {
		fail(w, code)
		return
	}
	defer func() { s.mu.Lock(); s.busy--; s.mu.Unlock() }()
	var a response
	switch q.Op {
	case opJoin:
		v := s.hub.Join(x.id, q.Profile, addr, q.Pass)
		a.Answer = &v
	case opPoll:
		ctx, cancel := context.WithTimeout(r.Context(), pollFor)
		v := s.hub.Poll(ctx, x.id, q.After)
		cancel()
		a.Update = &v
		s.mu.Lock()
		x.polls--
		x.used = time.Now()
		s.mu.Unlock()
	case opDo:
		if err := s.hub.Do(x.id, q.Act); err != nil && !errors.As(err, &a.Error) {
			a.Error = &hub.Error{Code: hub.ErrUnknown}
		}
	}
	text, _ := json.Marshal(a)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(x.reply.Seal(nil, nonce(n), text, b[:headerLen]))
}
