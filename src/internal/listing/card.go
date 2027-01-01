// Package listing is the list of public servers, without any server of ours: who hosts leaves a signed card on the public
// board (the DHT, see internal/direct), in one of a row of slots that every launcher knows how to find, and who looks for
// a server reads the row. See slots.go for what that can and cannot promise.
package listing

import (
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Entry is what somebody needs to come in.
type Entry uint8

const (
	Free Entry = iota
	Password
	Confirm // who hosts says yes or no to each one
	entries
)

// Regions a host can choose from. The place in this list is what goes in the card: only add at the end.
var Regions = []string{"sa", "na", "eu", "af", "as", "oc"}

const (
	MaxPlayers    = 6
	MaxBots       = 9
	MaxName       = 28 // letters, not bytes. The same as hub.MaxServer
	MaxHostName   = 16
	maxVersion    = 16
	cardVersion   = 1
	maxCard       = 900 // what the board takes
	cardHead      = 1 + ed25519.PublicKeySize + ed25519.SignatureSize
	cardFixed     = 4 + 7 + doorSize
	doorLetters   = "23456789ABCDEFGHJKMNPQRSTVWXYZ" // those of direct.NewShort
	doorSize      = 10
	doorCost      = 3_000_000 // about a second
	flagClosed    = 1
	flagInMatch   = 2
	flagQuiet     = 4
	maxQueue      = 99
	maxMarksInRow = 2
)

// Card is a server in the list.
//
// Everything in it was written by a stranger. The signature proves only that whoever has the key of Host wrote it, not
// that the server exists. The names come without control or invisible characters, but a page still has to escape them,
// and to keep right-to-left letters from moving what is beside them (<bdi>).
type Card struct {
	Host     ed25519.PublicKey // set by Sign
	Name     string
	HostName string
	Players  int
	Max      int
	Bots     int
	InMatch  bool
	Entry    Entry
	Region   string // one of Regions, "" = one this version does not know
	Minutes  int    // of a match
	Version  string
	// Door is a short code (direct.NewShort) for a door of Host (direct.Meeting.Door). By itself it opens only a server
	// without a password: see JoinCode.
	Door   string
	Time   time.Time // to the second
	Closed bool      // the last card of a server
	// Quiet: who hosts does not want the launchers of friends to tell that it opened. It is in the list all the same.
	Quiet bool
	Queue int // how many wait for a seat
}

var errCard = errors.New("not a valid server card")

// JoinCode is the short code that who hosts gives to direct.OpenMeeting, and who joins too, both followed by Door(c.Host):
// so nobody else can write the invitation. With a password it cannot be known from the card. It only decides where the
// two meet: there the password is proved to who hosts as with any other code (hub.Knock), which counts the tries.
//
// What a password is worth here: nobody can ask who hosts more than a few times, but the computers of the board that keep
// the invitation, and whoever finds it with a right guess, can try passwords alone, at doorCost plus the cost of
// OpenMeeting for each. That stops a random one of hub.MinListed letters, and not one that is in a list of common ones.
//
// c.Host has to be there, for who hosts too.
func (c Card) JoinCode(password string) (string, error) {
	if c.Entry != Password {
		return c.Door, nil
	}
	if len(c.Host) != ed25519.PublicKeySize {
		return "", errCard
	}
	k, err := pbkdf2.Key(sha256.New, password, []byte("RE-NASCIDO door v1\n"+string(c.Host)+c.Door), doorCost, 2*doorSize)
	if err != nil {
		return "", err
	}
	b := make([]byte, 0, doorSize+1)
	for i := range doorSize {
		if i == doorSize/2 {
			b = append(b, '-')
		}
		b = append(b, doorLetters[int(binary.BigEndian.Uint16(k[2*i:]))%len(doorLetters)])
	}
	return string(b), nil
}

func signedCard(s Space, body []byte) []byte {
	return append([]byte("RE-NASCIDO listing v1\n"+string(s)+"\n"), body...)
}

// Sign makes the bytes that go on the board. The names are cleaned and cut to size.
func (c Card) Sign(s Space, key ed25519.PrivateKey) ([]byte, error) {
	door := strings.ReplaceAll(c.Door, "-", "")
	c.Name, c.HostName, c.Version = clean(c.Name, MaxName), clean(c.HostName, MaxHostName), clean(c.Version, maxVersion)
	t := c.Time.Unix()
	if !c.valid(door) || t < 0 || t > 1<<32-1 || len(key) != ed25519.PrivateKeySize {
		return nil, errCard
	}
	flags := byte(0)
	if c.Closed {
		flags |= flagClosed
	}
	if c.InMatch {
		flags |= flagInMatch
	}
	if c.Quiet {
		flags |= flagQuiet
	}
	body := binary.BigEndian.AppendUint32(nil, uint32(t))
	body = append(body, flags, byte(c.Entry), byte(c.Players), byte(c.Max), byte(c.Bots), byte(c.Minutes), byte(slices.Index(Regions, c.Region)+1))
	body = append(body, door...)
	for _, s := range []string{c.Name, c.HostName, c.Version} {
		body = append(append(body, byte(len(s))), s...)
	}
	body = append(body, byte(max(0, min(c.Queue, maxQueue))))
	b := append([]byte{cardVersion}, key.Public().(ed25519.PublicKey)...)
	return append(append(b, ed25519.Sign(key, signedCard(s, body))...), body...), nil
}

// ReadCard understands and verifies a card. Whether it is still good depends on the time: see Card.live.
func ReadCard(s Space, b []byte) (Card, error) {
	if len(b) < cardHead+cardFixed || len(b) > maxCard || b[0] != cardVersion {
		return Card{}, errCard
	}
	host, sig, body := ed25519.PublicKey(slices.Clone(b[1:33])), b[33:cardHead], b[cardHead:]
	if !ed25519.Verify(host, signedCard(s, body), sig) {
		return Card{}, errCard
	}
	door := string(body[11:cardFixed])
	c := Card{
		Host: host, Time: time.Unix(int64(binary.BigEndian.Uint32(body)), 0),
		Closed: body[4]&flagClosed != 0, InMatch: body[4]&flagInMatch != 0, Quiet: body[4]&flagQuiet != 0,
		Entry: Entry(body[5]), Players: int(body[6]), Max: int(body[7]), Bots: int(body[8]), Minutes: int(body[9]),
		Door: door[:doorSize/2] + "-" + door[doorSize/2:],
	}
	if r := int(body[10]); r > 0 && r <= len(Regions) {
		c.Region = Regions[r-1]
	}
	rest := body[cardFixed:]
	for _, to := range []struct {
		s   *string
		max int
	}{{&c.Name, MaxName}, {&c.HostName, MaxHostName}, {&c.Version, maxVersion}} {
		if len(rest) == 0 {
			return Card{}, errCard
		}
		n := int(rest[0]) // not a byte: 1+255 would be 0
		if rest = rest[1:]; len(rest) < n {
			return Card{}, errCard
		}
		*to.s = clean(string(rest[:n]), to.max)
		rest = rest[n:]
	}
	if len(rest) > 0 { // it came later than the others
		c.Queue = min(int(rest[0]), maxQueue)
	} // what comes after is from a newer version
	if !c.valid(door) {
		return Card{}, errCard
	}
	return c, nil
}

func (c Card) valid(door string) bool {
	in := func(n, low, high int) bool { return n >= low && n <= high }
	return c.Name != "" && c.Entry < entries && in(c.Max, 1, MaxPlayers) && in(c.Players, 0, c.Max) && in(c.Bots, 0, MaxBots) &&
		in(c.Minutes, 0, 255) && len(door) == doorSize && strings.Trim(door, doorLetters) == ""
}

// newer tells which of two cards of one host counts.
func (c Card) newer(than Card) bool {
	return c.Time.After(than.Time) || c.Time.Equal(than.Time) && c.Closed && !than.Closed
}

// These are letters or symbols by the book, and yet nothing is seen.
const blanks = "\u115f\u1160\u2800\u3164\uffa0"

// clean keeps what a person can see of a text, in one line and with at most max letters.
func clean(s string, max int) string {
	var b strings.Builder
	n, marks, space := 0, 0, false
	for _, r := range s {
		mark := unicode.IsMark(r)
		switch {
		case unicode.IsSpace(r):
			space = n > 0
			continue
		case r == utf8.RuneError || !unicode.IsGraphic(r) || strings.ContainsRune(blanks, r):
			continue
		case mark && (n == 0 || space || marks == maxMarksInRow): // letters buried under accents
			continue
		}
		if space {
			if n+2 > max {
				break
			}
			b.WriteByte(' ')
			n++
		}
		if n == max {
			break
		}
		if space = false; mark {
			marks++
		} else {
			marks = 0
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}
