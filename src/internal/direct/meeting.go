package direct

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

// A Meeting is a place on the public board that only who has the short code can find, read or write: who hosts leaves the
// invitation there, and who joins leaves the answer. The short code makes the address of the notes and the key they are
// encrypted with, so the board cannot read an address or a name in them. (Each computer of the board sees the address of who
// asks it something, as any site does.)
type Meeting struct {
	k           []byte
	host, guest ed25519.PrivateKey
	seal        cipher.AEAD
	owner       ed25519.PublicKey // of a door, see door.go; nil = both sides write under keys made from the code
}

// No 0, O, 1, I, L nor U: nobody has to ask which one it is.
const (
	shortLetters = "23456789ABCDEFGHJKMNPQRSTVWXYZ"
	shortSize    = 10 // 49 bits, tried one by one at the cost below
	shortCost    = 300_000
)

// NewShort makes a code to be said to a friend, like ABCDE-FGHJK.
func NewShort() string {
	b := make([]byte, 0, shortSize+1)
	for r := make([]byte, 1); len(b) < shortSize; {
		if rand.Read(r); int(r[0]) < 256/len(shortLetters)*len(shortLetters) {
			b = append(b, shortLetters[int(r[0])%len(shortLetters)])
		}
	}
	return string(b[:5]) + "-" + string(b[5:])
}

var errShort = errors.New("O código tem 10 letras e números, como ABCDE-FGHJK. Confira e digite de novo")

// OpenMeeting is the place a short code leads to.
func OpenMeeting(short string) (*Meeting, error) {
	s := strings.Map(func(r rune) rune {
		if strings.ContainsRune(" -\t\u2013\u2014", r) {
			return -1
		}
		return r
	}, strings.ToUpper(short))
	if len(s) != shortSize || strings.Trim(s, shortLetters) != "" {
		return nil, errShort
	}
	k, err := pbkdf2.Key(sha256.New, s, []byte("RE-NASCIDO meeting v3"), shortCost, 96)
	if err != nil {
		return nil, err
	}
	return meetingFrom(k), nil
}

func meetingFrom(k []byte) *Meeting {
	b, _ := aes.NewCipher(k[64:96])
	g, _ := cipher.NewGCM(b)
	return &Meeting{k: k, host: ed25519.NewKeyFromSeed(k[:32]), guest: ed25519.NewKeyFromSeed(k[32:64]), seal: g}
}

// Card is one of the two notes.
type Card struct {
	Code string `json:"c,omitempty"`
	Name string `json:"n,omitempty"`
	// Who wrote it, so that a name alone convinces nobody: their key and what it signed (see sign).
	ID  string `json:"i,omitempty"`
	Sig []byte `json:"s,omitempty"`
	// Only of who hosts: the answer this invitation was used for (Code.tag), what they said to it, and whether there is no
	// server any more.
	For string `json:"f,omitempty"`
	Yes bool   `json:"y,omitempty"`
	No  bool   `json:"x,omitempty"`
	End bool   `json:"e,omitempty"`
	// Pass: who joins has to prove a password. Box is what only one other person may read (see sealed.go).
	Pass bool   `json:"p,omitempty"`
	Box  []byte `json:"b,omitempty"`
}

func (m *Meeting) key(host bool) ed25519.PrivateKey {
	if host {
		return m.host
	}
	return m.guest
}

// Leave puts a note there: the invitation (host) or the answer.
func (m *Meeting) Leave(ctx context.Context, d *DHT, host bool, c Card) error {
	return m.leave(ctx, d, m.key(host), "", c)
}

// leave puts a note under any key. With a salt it is one of who hosts in a door.
func (m *Meeting) leave(ctx context.Context, d *DHT, key ed25519.PrivateKey, salt string, c Card) error {
	b, _ := json.Marshal(c)
	nonce := make([]byte, 12)
	rand.Read(nonce)
	b = m.seal.Seal(nonce, nonce, b, append(slices.Clone(key.Public().(ed25519.PublicKey)), salt...))
	_, err := d.putAt(ctx, key, salt, b)
	return err
}

// Read takes a note from there.
func (m *Meeting) Read(ctx context.Context, d *DHT, host, newest bool) (Card, bool) {
	c, ok, _ := m.look(ctx, d, host, newest)
	return c, ok
}

// look is Read, and stuck = nobody can write there any more.
func (m *Meeting) look(ctx context.Context, d *DHT, host, newest bool) (c Card, ok, stuck bool) {
	pub, salt := m.key(host).Public().(ed25519.PublicKey), ""
	if host && m.owner != nil {
		pub, salt = m.owner, m.salt()
	}
	n := d.look(ctx, pub, salt, newest)
	if n.seq == 0 {
		return Card{}, false, false
	}
	c, ok = m.open([]byte(n.v), append(slices.Clone(pub), salt...))
	return c, ok, n.stuck
}

// Wait reads until there is a note.
func (m *Meeting) Wait(ctx context.Context, d *DHT, host bool) (Card, bool) {
	for ctx.Err() == nil {
		if c, ok := m.Read(ctx, d, host, false); ok {
			return c, true
		}
		select {
		case <-ctx.Done():
		case <-time.After(1500 * time.Millisecond):
		}
	}
	return Card{}, false
}

// lostAfter is how long the link may be silent before each side says where it is now.
const lostAfter = 10 * time.Second

// Reunite looks after a link that falls because one of the PCs changed networks: both leave their new addresses on the
// board, in a place made from the secret of this link. It returns when the link ends.
func (l *Link) Reunite(ctx context.Context, bootstrap []string) {
	l.reunite(ctx, lostAfter, func() (*DHT, error) { return NewDHT(bootstrap) })
}

func (l *Link) reunite(ctx context.Context, after time.Duration, open func() (*DHT, error)) {
	l.mu.Lock()
	secret := slices.Clone(l.secret)
	l.mu.Unlock()
	h := sha256.New
	k, _ := pbkdf2.Key(h, string(secret), []byte("RE-NASCIDO reunion v2"), 1, 96)
	m := meetingFrom(k)
	ctx, done := context.WithCancel(ctx)
	defer done()
	go func() {
		select {
		case <-l.done:
			done()
		case <-ctx.Done():
		}
	}()
	for down := time.Duration(0); l.wait(time.Second); {
		if l.Up() {
			down = 0
			continue
		}
		if down += time.Second; down < after {
			continue
		}
		d, err := open()
		if err != nil {
			continue
		}
		said := ""
		for !l.Up() && ctx.Err() == nil {
			l.askServers()
			l.wait(time.Second)
			if c, _ := l.Code(); c.String() != said && len(c.Addrs) > 0 && m.Leave(ctx, d, l.host, Card{Code: c.String()}) == nil {
				said = c.String()
			}
			if card, ok := m.Read(ctx, d, !l.host, true); ok {
				if c, err := ReadCode(card.Code); err == nil {
					l.Move(c)
				}
			}
		}
		d.Close()
		down = 0
	}
}
