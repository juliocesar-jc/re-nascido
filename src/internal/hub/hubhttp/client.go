package hubhttp

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"renascido/internal/hub"
)

var (
	// ErrOther: whoever answers at the address is not the host that was chosen.
	ErrOther = errors.New("another server answered")
	// ErrVersion: the two launchers do not understand each other.
	ErrVersion = errors.New("the server has another version")
	errAgain   = errors.New("the server does not know this session")
)

// retry is how long Follow waits after a failure. Changed by the tests.
var retry = 2 * time.Second

// followEach is the least time between two questions of Follow, whatever the server does.
const followEach = 75 * time.Millisecond

func unhex(s string, n int) ([]byte, bool) {
	if len(s) != 2*n {
		return nil, false
	}
	b, err := hex.DecodeString(s)
	return b, err == nil
}

// Client is the launcher of a member in the server of a friend. Its methods may be used from any goroutine.
type Client struct {
	addr, host string
	me         Signer
	http       *http.Client

	mu   sync.Mutex
	sess *link
	pr   hub.Profile
	pass string
}

type link struct {
	sid        []byte
	ask, reply cipher.AEAD
	n          uint64
}

// Whose finds out who hosts, for a Client made without knowing (host = ""), and from then on talks only to them. It
// comes before anything else, and is for a direct link made from a code that person handed over: whoever is at the
// other end of it is them.
func (c *Client) Whose(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	h, _, err := c.hello(ctx)
	if err != nil {
		return "", err
	}
	c.host = h.ID
	return c.host, nil
}

// NewClient talks to the host whose key is host, at addr (IPv4 and port of the game server). Nothing is sent yet.
func NewClient(addr netip.AddrPort, host string, me Signer) *Client {
	t := &http.Transport{MaxConnsPerHost: 4, IdleConnTimeout: time.Minute} // straight, without a proxy
	return &Client{addr: addr.String(), host: host, me: me, http: &http.Client{Transport: t,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Close lets go of the connections. To leave the server, Do(hub.Leave) first.
func (c *Client) Close() { c.http.CloseIdleConnections() }

func (c *Client) send(ctx context.Context, method, path string, body []byte, most int64) ([]byte, error) {
	q, err := http.NewRequestWithContext(ctx, method, "http://"+c.addr+Path+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	q.Header.Set("Content-Type", "application/octet-stream")
	r, err := c.http.Do(q)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, most+1))
	switch {
	case err != nil:
		return nil, err
	case r.StatusCode == http.StatusUnauthorized:
		return nil, errAgain
	case r.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("the server answered %d", r.StatusCode)
	case int64(len(b)) > most:
		return nil, errors.New("the answer is too long")
	}
	return b, nil
}

func (c *Client) hello(ctx context.Context) (hello, *ecdh.PrivateKey, error) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return hello{}, nil, err
	}
	mine := k.PublicKey().Bytes()
	b, err := c.send(ctx, "GET", "hello?k="+hex.EncodeToString(mine), nil, 8<<10)
	if err != nil {
		return hello{}, nil, err
	}
	var s signed
	var h hello
	if json.Unmarshal(b, &s) != nil || json.Unmarshal(s.Text, &h) != nil {
		return hello{}, nil, errors.New("that is not a RE:NASCIDO server")
	}
	if h.Proto != Proto {
		return hello{}, nil, ErrVersion
	}
	// The address is signed too, or somebody in the middle could send the game to a PC that is not the host's. A
	// loopback address is this end of a direct link, which has its own keys.
	at, _ := netip.ParseAddrPort(c.addr)
	if c.host != "" && h.ID != c.host || !verify(h.ID, helloText(s.Text), s.Sig) || !bytes.Equal(h.For, mine) || !at.Addr().IsLoopback() && h.At != at.Addr().String() {
		return hello{}, nil, ErrOther
	}
	h.Card.Tidy()
	return h, k, nil
}

// Hello is what the server says of itself to who is outside.
func (c *Client) Hello(ctx context.Context) (hub.Card, error) {
	h, _, err := c.hello(ctx)
	return h.Card, err
}

// open makes a secret with who hosts, after they proved who they are.
func (c *Client) open(ctx context.Context) (*link, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	h, k, err := c.hello(ctx)
	if err != nil {
		return nil, err
	}
	theirs, err := ecdh.X25519().NewPublicKey(h.Key)
	if err != nil {
		return nil, err
	}
	shared, err := k.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	mine := k.PublicKey().Bytes()
	body, _ := json.Marshal(opening{Proto, c.me.ID(), mine, c.me.Sign(openText(c.host, c.me.ID(), h.Key, mine))})
	b, err := c.send(ctx, "POST", "open", body, 1024)
	if err != nil {
		return nil, err
	}
	var o opened
	if json.Unmarshal(b, &o) != nil || len(o.Session) != sidLen {
		return nil, errors.New("that is not a RE:NASCIDO server")
	}
	l := &link{sid: o.Session}
	l.ask, l.reply, err = keys(shared, l.sid, c.host, c.me.ID(), h.Key, mine)
	return l, err
}

// ask sends one request. What the server does not recognise was not done, so that alone is tried again.
func (c *Client) ask(ctx context.Context, q request) (response, error) {
	text, err := json.Marshal(q)
	if err != nil || len(text) > maxAsk {
		return response{}, errBad
	}
	for again := false; ; again = true {
		c.mu.Lock()
		if c.sess == nil {
			if c.sess, err = c.open(ctx); err != nil {
				c.sess = nil
				c.mu.Unlock()
				return response{}, err
			}
		}
		l := c.sess
		l.n++
		n := l.n
		c.mu.Unlock()
		head := binary.BigEndian.AppendUint64(bytes.Clone(l.sid), n)
		b, err := c.send(ctx, "POST", "call", l.ask.Seal(bytes.Clone(head), nonce(n), text, head), maxReply)
		if errors.Is(err, errAgain) {
			c.mu.Lock()
			if c.sess == l {
				c.sess = nil
			}
			c.mu.Unlock()
			if !again {
				continue
			}
		}
		if err != nil {
			return response{}, err
		}
		var a response
		if b, err = l.reply.Open(nil, nonce(n), b, head); err == nil {
			err = json.Unmarshal(b, &a)
		}
		return a, err
	}
}

// quick is for everything that does not wait for news.
func (c *Client) quick(ctx context.Context, q request) (response, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	return c.ask(ctx, q)
}

// Join asks to come in. password is the one the person typed, "" = none. It never leaves this PC: see hub.PasswordKey.
func (c *Client) Join(ctx context.Context, pr hub.Profile, password string) (hub.Answer, error) {
	c.mu.Lock()
	c.pr = pr
	if password != "" {
		if c.pass = hub.PasswordKey(password, c.host); c.pass == "" {
			c.mu.Unlock()
			return hub.Answer{}, &hub.Error{Code: hub.ErrText}
		}
	}
	c.mu.Unlock()
	return c.join(ctx)
}

func (c *Client) join(ctx context.Context) (hub.Answer, error) {
	c.mu.Lock()
	q := request{Op: opJoin, Profile: c.pr, Pass: c.pass}
	c.mu.Unlock()
	a, err := c.quick(ctx, q)
	if err != nil {
		return hub.Answer{}, err
	}
	if a.Answer == nil {
		return hub.Answer{}, errBad
	}
	if a.Answer.State == hub.Password {
		c.mu.Lock()
		if c.pass == q.Pass {
			c.pass = "" // a wrong one is not tried again by itself
		}
		c.mu.Unlock()
	}
	a.Answer.Tidy()
	return *a.Answer, nil
}

// Do does something. The error is an *hub.Error when the server said no, and another when it was not reached.
func (c *Client) Do(ctx context.Context, a hub.Act) error {
	r, err := c.quick(ctx, request{Op: opDo, Act: a})
	if err != nil {
		return err
	}
	if r.Error != nil {
		return r.Error
	}
	if a.Do == hub.Present && a.Profile != nil {
		c.mu.Lock()
		c.pr = *a.Profile
		c.mu.Unlock()
	}
	return nil
}

// Ping is the time to the server and back, for connections that do not measure themselves as the direct link does.
func (c *Client) Ping(ctx context.Context) (time.Duration, error) {
	began := time.Now()
	_, err := c.quick(ctx, request{Op: opPing})
	return time.Since(began), err
}

// Poll waits for news after mark, for up to 15 seconds.
func (c *Client) Poll(ctx context.Context, after hub.Mark) (hub.Update, error) {
	ctx, cancel := context.WithTimeout(ctx, pollFor+6*time.Second)
	defer cancel()
	a, err := c.ask(ctx, request{Op: opPoll, After: after})
	if err != nil {
		return hub.Update{}, err
	}
	if a.Update == nil {
		return hub.Update{}, errBad
	}
	a.Update.Tidy()
	return *a.Update, nil
}

// Follow gives the news to show, one after the other, until ctx ends or the server says that this person is not to be
// here (the last Update has why: kicked, banned, closed, a password that changed...). trouble is called when the server
// stops answering, with the error, and with nil when it is back; Follow goes on trying, and takes the same seat again.
func (c *Client) Follow(ctx context.Context, show func(hub.Update), trouble func(error)) error {
	var mark hub.Mark
	lost := false
	for next := time.Now(); ctx.Err() == nil; {
		select {
		case <-ctx.Done():
			continue
		case <-time.After(time.Until(next)):
		}
		next = time.Now().Add(followEach)
		u, err := c.Poll(ctx, mark)
		if err == nil && u.Answer.State == hub.Out { // silent for too long: ask for the place again
			if u.Answer, err = c.join(ctx); err == nil && u.Answer.State != hub.Refused && u.Answer.State != hub.Password {
				mark.Rev = 0
				continue
			}
		}
		if ctx.Err() != nil {
			break
		}
		if errors.Is(err, ErrOther) || errors.Is(err, ErrVersion) {
			return err
		}
		if err != nil {
			if !lost {
				lost = true
				trouble(err)
			}
			select {
			case <-ctx.Done():
			case <-time.After(retry):
			}
			continue
		}
		if lost {
			lost = false
			trouble(nil)
		}
		mark = u.Mark
		show(u)
		if u.Answer.State == hub.Refused || u.Answer.State == hub.Password {
			return nil
		}
	}
	return ctx.Err()
}
