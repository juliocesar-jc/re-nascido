// Package door is how friends find each other on the network they share, and how the person who hosts lets them in.
//
// Who hosts answers two things on Port, only at the address of the network they chose:
//
//   - UDP: "is anyone there?", which who joins asks the whole network (see Seek). The answer is a Card.
//   - HTTP: /hello, the same Card with a challenge, and /knock, a request to come in (see Knock).
//
// A person is a key (see Key), not an address: whoever was let in once is recognised by it, and no one can take their
// place by using their name or address. Nothing here lets anyone reach the game server; that is up to the answer
// Host.Knock gives.
package door

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	Port  = 5071
	Proto = 2 // changes when two versions cannot understand each other
	app   = "RE-NASCIDO"

	maxText = 2048 // no message here is longer
	maxName = 16
)

// Card is what a server tells anyone who asks.
type Card struct {
	App     string `json:"app"`
	Proto   int    `json:"proto"`
	ID      string `json:"id"` // the public key of who hosts
	Name    string `json:"name"`
	Port    int    `json:"port"` // of the game server
	Room    bool   `json:"room"`
	Players int    `json:"players"`
}

// States of an answer.
const (
	Waiting = "waiting"
	Refused = "refused"
	Open    = "open"
)

// Answer is what who hosts says to a knock. Room, the password of the open room, only comes with Open.
type Answer struct {
	State   string `json:"state"`
	Room    string `json:"room,omitempty"`
	Players int    `json:"players,omitempty"`
	Sig     []byte `json:"sig,omitempty"` // signature by the host's key over the challenge and answer
}

// Host is what the door needs from who hosts.
type Host struct {
	Key   Key
	Card  func() Card // App, Proto and ID are filled in here
	Knock func(id, name string, ip net.IP) Answer
	// Hidden: whoever looks for servers gets no answer. nil = never. Who has the address can still ask to come in.
	Hidden func() bool
}

// Door is open until Close.
type Door struct {
	host   Host
	ip     net.IP
	port   int
	secret []byte
	udp    *net.UDPConn
	http   *http.Server
}

// Start opens the door at one address of this PC.
func Start(ip string, port int, h Host) (*Door, error) {
	d := &Door{host: h, ip: net.ParseIP(ip).To4(), port: port, secret: make([]byte, 32)}
	if d.ip == nil || d.ip.IsUnspecified() {
		return nil, errors.New("the door needs one address")
	}
	rand.Read(d.secret)
	l, err := net.Listen("tcp4", net.JoinHostPort(ip, fmt.Sprint(port)))
	if err != nil {
		return nil, err
	}
	if d.udp, err = net.ListenUDP("udp4", &net.UDPAddr{IP: d.ip, Port: port}); err != nil {
		l.Close()
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", d.hello)
	mux.HandleFunc("POST /knock", d.knock)
	d.http = &http.Server{Handler: d.guard(mux), ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 4096,
		ErrorLog: log.New(io.Discard, "", 0)}
	d.http.SetKeepAlivesEnabled(false)
	go d.http.Serve(&limited{Listener: l, open: map[string]int{}})
	go d.answer()
	return d, nil
}

// Close frees the port.
func (d *Door) Close() {
	d.http.Close()
	d.udp.Close()
}

func (d *Door) card() Card {
	c := d.host.Card()
	c.App, c.Proto, c.ID, c.Name = app, Proto, d.host.Key.ID(), CleanName(c.Name)
	return c
}

type question struct {
	App string `json:"app"`
	Ask string `json:"ask"`
}

// answer replies to whoever looks for a server, at most perSecond times a second.
func (d *Door) answer() {
	const perSecond = 60
	buf := make([]byte, maxText)
	left, second := perSecond, time.Now().Unix()
	for {
		n, from, err := d.udp.ReadFromUDP(buf)
		if errors.Is(err, net.ErrClosed) {
			return
		} else if err != nil {
			time.Sleep(time.Millisecond)
			continue
		}
		if t := time.Now().Unix(); t != second {
			left, second = perSecond, t
		}
		var q question
		if left == 0 || json.Unmarshal(buf[:n], &q) != nil || q.App != app || q.Ask != "servers" || d.host.Hidden != nil && d.host.Hidden() {
			continue
		}
		left--
		b, _ := json.Marshal(d.card())
		d.udp.WriteToUDP(b, from)
	}
}

// guard refuses web pages: a browser says where the page came from, or uses a name instead of the address.
func (d *Door) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" || !d.ip.Equal(net.ParseIP(host)) {
			http.Error(w, "not for web pages", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func from(r *http.Request) net.IP {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return net.ParseIP(h)
}

// challenge is what who knocks signs. It belongs to their address and lasts one to two minutes, so a signature that
// someone else heard on the network is of no use.
func (d *Door) challenge(ip net.IP, ago int64) string {
	m := hmac.New(sha256.New, d.secret)
	fmt.Fprint(m, ip, " ", time.Now().Unix()/60-ago)
	return hex.EncodeToString(m.Sum(nil))
}

type helloReply struct {
	Card
	Challenge string `json:"challenge"`
	Sig       []byte `json:"sig"`
}

// helloText is what a host signs about itself. It covers the address and door port the client is connected to and
// every card field, so a real host's answer cannot be relayed from another address to point the game at an attacker.
func helloText(nonce, challenge, ip string, doorPort int, c Card) []byte {
	return []byte(fmt.Sprintf("RE-NASCIDO hello v2\n%q\n%q\n%q\n%d\n%q\n%d\n%q\n%q\n%d\n%d\n%t",
		nonce, challenge, ip, doorPort, c.App, c.Proto, c.ID, c.Name, c.Port, c.Players, c.Room))
}

func knockText(host, challenge string) []byte {
	return []byte("RE-NASCIDO knock\n" + host + "\n" + challenge)
}

func answerText(challenge string, a Answer) []byte {
	return []byte(fmt.Sprintf("RE-NASCIDO answer v2\n%q\n%q\n%q\n%d", challenge, a.State, a.Room, a.Players))
}

func (d *Door) hello(w http.ResponseWriter, r *http.Request) {
	nonce := r.URL.Query().Get("n")
	if len(nonce) < 16 || len(nonce) > 128 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	c := helloReply{Card: d.card(), Challenge: d.challenge(from(r), 0)}
	c.Sig = d.host.Key.sign(helloText(nonce, c.Challenge, d.ip.String(), d.port, c.Card))
	write(w, c)
}

type knockBody struct {
	Proto     int    `json:"proto"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Challenge string `json:"challenge"`
	Sig       []byte `json:"sig"`
}

func (d *Door) knock(w http.ResponseWriter, r *http.Request) {
	var k knockBody
	if json.NewDecoder(io.LimitReader(r.Body, maxText)).Decode(&k) != nil || k.Proto != Proto {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ip := from(r)
	fresh := hmac.Equal([]byte(k.Challenge), []byte(d.challenge(ip, 0))) || hmac.Equal([]byte(k.Challenge), []byte(d.challenge(ip, 1)))
	if !fresh || !verify(k.ID, knockText(d.host.Key.ID(), k.Challenge), k.Sig) {
		http.Error(w, "not signed", http.StatusForbidden)
		return
	}
	a := d.host.Knock(k.ID, CleanName(k.Name), ip)
	a.Sig = d.host.Key.sign(answerText(k.Challenge, a))
	write(w, a)
}

func write(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

// CleanName makes a name someone else chose fit to be shown: one line, short, never empty.
func CleanName(s string) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r == unicode.ReplacementChar || !unicode.IsGraphic(r) && !unicode.IsSpace(r) { // also the marks that turn text around
			return -1
		}
		return r
	}, s)), " ")
	if r := []rune(s); len(r) > maxName {
		s = strings.TrimSpace(string(r[:maxName]))
	}
	if s == "" {
		return "Jogador"
	}
	return s
}

// limited is a listener that keeps a few connections open at a time, and fewer for one address.
type limited struct {
	net.Listener
	mu   sync.Mutex
	open map[string]int
	all  int
}

func (l *limited) Accept() (net.Conn, error) {
	const each, total = 4, 64
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		ip, _, _ := net.SplitHostPort(c.RemoteAddr().String())
		l.mu.Lock()
		ok := l.open[ip] < each && l.all < total
		if ok {
			l.open[ip]++
			l.all++
		}
		l.mu.Unlock()
		if ok {
			return &counted{Conn: c, l: l, ip: ip}, nil
		}
		c.Close()
	}
}

type counted struct {
	net.Conn
	l    *limited
	ip   string
	once sync.Once
}

func (c *counted) Close() error {
	c.once.Do(func() {
		c.l.mu.Lock()
		if c.l.open[c.ip]--; c.l.open[c.ip] == 0 {
			delete(c.l.open, c.ip)
		}
		c.l.all--
		c.l.mu.Unlock()
	})
	return c.Conn.Close()
}

// Key is who a person is for the others. It is made once and kept in a file of its own.
type Key struct{ private ed25519.PrivateKey }

// ID is the public half, as text.
func (k Key) ID() string { return hex.EncodeToString(k.private.Public().(ed25519.PublicKey)) }

func (k Key) sign(text []byte) []byte { return ed25519.Sign(k.private, text) }

// Sign and Private are for the other ways of meeting friends (internal/hub/hubhttp and internal/direct), where a person
// is the same key. Each text signed there begins with what it is for, so one can never pass for another.
func (k Key) Sign(text []byte) []byte { return k.sign(text) }

func (k Key) Private() ed25519.PrivateKey { return k.private }

// ValidID reports whether id can be someone's key.
func ValidID(id string) bool {
	b, err := hex.DecodeString(id)
	return err == nil && len(b) == ed25519.PublicKeySize && id == strings.ToLower(id)
}

func verify(id string, text, sig []byte) bool {
	b, _ := hex.DecodeString(id)
	return ValidID(id) && ed25519.Verify(b, text, sig)
}
