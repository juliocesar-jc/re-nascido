package direct

import (
	"context"
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/json"
	"math/rand/v2"
	"strconv"
	"sync"
)

// A door is a Meeting for strangers: its code is in the public list (internal/listing), or comes from a password and what
// is there. With a code that everybody has, anybody could write over the invitation, or say in the name of who hosts that a
// place is taken. So in a door the notes of who hosts are not under keys made from the code, but under their own key,
// where only they can write, and who joins knows from the list whose key that is.
//
// The answers of who joins still have to go where anybody can write. There are a few boxes for them in each place, who
// joins looks from time to time whether theirs is still there, and rubbish is passed over. Who finds a box that nobody can
// write in any more tries the others, and a place where all are like that is left behind. Somebody who has the time can
// still keep a door busy; who hosts opens another one then (Side.Worn).

const (
	doorBoxes = 4
	spoiledIn = 6 // looks at a place, one after the other, with nothing but rubbish in the boxes, or with one stuck
)

// Door is the same meeting as a door of that host.
func (m *Meeting) Door(host ed25519.PublicKey) *Meeting {
	d := *m
	d.owner = host
	return &d
}

// salt tells apart the notes one host has under the same key. Only who has the code can tell what they are.
func (m *Meeting) salt() string { return string(m.host.Public().(ed25519.PublicKey)[:20]) }

func (m *Meeting) mail(i int) ed25519.PrivateKey {
	if i == 0 {
		return m.guest
	}
	k, _ := pbkdf2.Key(sha256.New, string(m.k), []byte("RE-NASCIDO box "+strconv.Itoa(i)), 1, ed25519.SeedSize)
	return ed25519.NewKeyFromSeed(k)
}

func (m *Meeting) boxes() int {
	if m.owner == nil {
		return 1
	}
	return doorBoxes
}

func (m *Meeting) randomBox() int { return rand.IntN(m.boxes()) }

// letter is what is in one box. seq = 0: nothing.
type letter struct {
	note
	card Card
	ok   bool // it is a card
}

// answers is what is in each box of who joins.
func (m *Meeting) answers(ctx context.Context, d *DHT, newest bool) []letter {
	all := make([]letter, m.boxes())
	var wg sync.WaitGroup
	for i := range all {
		wg.Go(func() { all[i] = m.readBox(ctx, d, i, newest || m.owner != nil) })
	}
	wg.Wait()
	return all
}

func (m *Meeting) readBox(ctx context.Context, d *DHT, i int, newest bool) (x letter) {
	pub := m.mail(i).Public().(ed25519.PublicKey)
	if x.note = d.look(ctx, pub, "", newest); x.seq > 0 {
		x.card, x.ok = m.open([]byte(x.v), pub)
	}
	return x
}

func (m *Meeting) open(b []byte, about []byte) (c Card, ok bool) {
	if len(b) < 12 {
		return c, false
	}
	b, err := m.seal.Open(nil, b[:12], b[12:], about)
	if err != nil || json.Unmarshal(b, &c) != nil {
		return Card{}, false
	}
	return c, true
}
