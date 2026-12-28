package door

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

// Found is a server that answered, and where it is.
type Found struct {
	Card
	IP   string
	Door int
}

// Same tells whether that server and this program understand each other.
func (c Card) Same() bool { return c.Proto == Proto }

func readCard(b []byte) (Card, bool) {
	var c Card
	if len(b) > maxText || json.Unmarshal(b, &c) != nil || c.App != app || !ValidID(c.ID) || c.Port < 1 || c.Port > 65535 {
		return Card{}, false
	}
	c.Name, c.Players = CleanName(c.Name), max(0, min(c.Players, 10))
	return c, true
}

// Seek asks every network at once and listens for a while. Nobody has to say an address.
func Seek(nets []Network, port int, wait time.Duration) []Found {
	ask, _ := json.Marshal(question{app, "servers"})
	var to []net.IP
	for _, n := range nets {
		if b := n.broadcast(); b != nil {
			to = append(to, b)
		}
	}
	var r []Found
	seen := map[string]bool{}
	shout(to, port, ask, wait, func(ip net.IP, b []byte) {
		if c, ok := readCard(b); ok {
			key := c.ID + "\x00" + ip.String()
			if !seen[key] && len(r) < 50 {
				seen[key] = true
				r = append(r, Found{c, ip.String(), port})
			}
		}
	})
	return r
}

// ErrRefusedKey: whoever answers at the address is not the server that was chosen.
var ErrRefusedKey = errors.New("another server answered")

var client = http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, // straight, without a proxy
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func call(ctx context.Context, method, url string, body []byte, v any) error {
	q, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	r, err := client.Do(q)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answered %d", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, maxText))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func hello(ctx context.Context, addr string) (helloReply, error) {
	n := make([]byte, 16)
	rand.Read(n)
	nonce := hex.EncodeToString(n)
	var raw json.RawMessage
	if err := call(ctx, "GET", "http://"+addr+"/hello?n="+nonce, nil, &raw); err != nil {
		return helloReply{}, err
	}
	var h helloReply
	c, ok := readCard(raw)
	if !ok || json.Unmarshal(raw, &h) != nil {
		return helloReply{}, errors.New("that is not a RE:NASCIDO server")
	}
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return helloReply{}, err
	}
	port, err := strconv.Atoi(portText)
	if err != nil || !verify(c.ID, helloText(nonce, h.Challenge, host, port, c), h.Sig) {
		return helloReply{}, errors.New("that is not a RE:NASCIDO server")
	}
	h.Card = c
	return h, nil
}

// Hello asks one address who is there.
func Hello(ctx context.Context, ip string, port int) (Found, error) {
	h, err := hello(ctx, net.JoinHostPort(ip, fmt.Sprint(port)))
	return Found{h.Card, ip, port}, err
}

// Knock asks to come in, or, once inside, how things are. It is repeated for as long as the player wants to be there.
func Knock(ctx context.Context, f Found, k Key, name string) (Found, Answer, error) {
	addr := net.JoinHostPort(f.IP, fmt.Sprint(f.Door))
	h, err := hello(ctx, addr)
	if err != nil {
		return f, Answer{}, err
	} else if h.ID != f.ID {
		return f, Answer{}, ErrRefusedKey
	}
	f.Card = h.Card
	body, _ := json.Marshal(knockBody{Proto, k.ID(), CleanName(name), h.Challenge, k.sign(knockText(h.ID, h.Challenge))})
	var a Answer
	if err := call(ctx, "POST", "http://"+addr+"/knock", body, &a); err != nil {
		return f, a, err
	}
	if !verify(h.ID, answerText(h.Challenge, a), a.Sig) {
		return f, Answer{}, errors.New("that is not a RE:NASCIDO server")
	}
	if a.State != Waiting && a.State != Refused && a.State != Open {
		return f, a, errors.New("unknown answer")
	}
	if !validRoom(a.Room) {
		a.Room = ""
	}
	return f, a, nil
}

// validRoom: four numbers and maybe a letter, the only thing the game accepts.
func validRoom(s string) bool {
	for i, c := range s {
		if !(i < 4 && c >= '0' && c <= '9' || i == 4 && c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return len(s) == 4 || len(s) == 5
}
