// Package hubhttp is how the launchers of the members talk to the hub.Hub of who hosts: HTTP on the port of the game
// server, which already gets through the home network, Radmin and the tunnel of the direct link.
//
//   - GET  Path+"hello": who hosts signs who they are, a key of this opening of the server and what the visitor drew.
//   - POST Path+"open": the visitor signs both. The two sides now share a secret that nobody who listens can know.
//   - POST Path+"call": one request and its answer, both closed with that secret (AES-GCM) and numbered.
//
// So nobody speaks for another, what was captured is of no use (the number was spent, and an "open" sent again gives a
// session whose secret only the real person knows), and the chat and the passwords are never readable on the network.
// Nothing here writes to a log.
package hubhttp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"renascido/internal/hub"
)

const (
	// Path is where all of it is. It has to be reachable by people who are not inside yet, unlike the rest of the server.
	Path  = "/re-nascido/hub/"
	Proto = 1 // changes when two versions cannot understand each other

	maxAsk    = 4 << 10 // no request is longer
	maxReply  = 512 << 10
	sidLen    = 16
	headerLen = sidLen + 8
)

// Signer is the key of a person (door.Key, with its sign exported).
type Signer interface {
	ID() string // the public half, ed25519, in hex
	Sign(text []byte) []byte
}

func verify(id string, text, sig []byte) bool {
	k, err := hex.DecodeString(id)
	return err == nil && len(k) == ed25519.PublicKeySize && hex.EncodeToString(k) == id && ed25519.Verify(k, text, sig)
}

// signed is a text and the signature of who wrote it.
type signed struct {
	Text []byte `json:"text"`
	Sig  []byte `json:"sig"`
}

// hello is what who hosts signs.
type hello struct {
	Proto int      `json:"proto"`
	ID    string   `json:"id"`
	At    string   `json:"at"`  // the address of this PC that was called
	Key   []byte   `json:"key"` // X25519
	For   []byte   `json:"for"` // the key of who asked
	Card  hub.Card `json:"card"`
}

func helloText(b []byte) []byte { return append([]byte("RE-NASCIDO hub hello v1\n"), b...) }

// opening is what a visitor sends to begin.
type opening struct {
	Proto int    `json:"proto"`
	ID    string `json:"id"`
	Key   []byte `json:"key"`
	Sig   []byte `json:"sig"`
}

func openText(host, id string, hostKey, key []byte) []byte {
	return fmt.Appendf(nil, "RE-NASCIDO hub open v1\n%q\n%q\n%x\n%x", host, id, hostKey, key)
}

// keys are one for each direction.
func keys(shared, sid []byte, host, id string, hostKey, key []byte) (ask, reply cipher.AEAD, err error) {
	b, err := hkdf.Key(sha256.New, shared, sid, "keys\n"+string(openText(host, id, hostKey, key)), 64)
	if err != nil {
		return nil, nil, err
	}
	gcm := func(k []byte) cipher.AEAD {
		c, _ := aes.NewCipher(k) // 32 bytes always serve
		g, _ := cipher.NewGCM(c)
		return g
	}
	return gcm(b[:32]), gcm(b[32:]), nil
}

func nonce(n uint64) []byte { return binary.BigEndian.AppendUint64(make([]byte, 4, 12), n) }

// Things to ask.
const (
	opJoin = "join"
	opPoll = "poll"
	opDo   = "do"
	opPing = "ping"
)

type request struct {
	Op      string      `json:"op"`
	Profile hub.Profile `json:"profile,omitzero"`
	Pass    string      `json:"pass,omitempty"` // see hub.PasswordKey
	After   hub.Mark    `json:"after,omitzero"`
	Act     hub.Act     `json:"act,omitzero"`
}

type response struct {
	Answer *hub.Answer `json:"answer,omitempty"`
	Update *hub.Update `json:"update,omitempty"`
	Error  *hub.Error  `json:"error,omitempty"`
}

var errBad = errors.New("not a request")

// readRequest reads what a member sent. The hub cleans the texts; here only the form counts.
func readRequest(b []byte) (request, error) {
	var q request
	if len(b) > maxAsk || json.Unmarshal(b, &q) != nil {
		return request{}, errBad
	}
	switch q.Op {
	case opJoin, opPoll, opPing:
	case opDo:
		if len(q.Act.Options) > hub.MaxOptions {
			return request{}, errBad
		}
	default:
		return request{}, errBad
	}
	if len(q.Pass) > 64 {
		return request{}, errBad
	}
	return q, nil
}

// window accepts each number once, even when they arrive a little out of order.
type window struct{ top, seen uint64 }

func (w *window) take(n uint64) bool {
	switch {
	case n == 0 || w.top >= 64 && n <= w.top-64:
		return false
	case n > w.top:
		if d := n - w.top; d < 64 {
			w.seen = w.seen<<d | 1
		} else {
			w.seen = 1
		}
		w.top = n
		return true
	}
	bit := uint64(1) << (w.top - n)
	if w.seen&bit != 0 {
		return false
	}
	w.seen |= bit
	return true
}
