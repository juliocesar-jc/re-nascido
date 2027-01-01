package listing

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"slices"
	"strconv"
	"sync"
	"time"
)

// The board only gives back what is under a key one already knows, so the list is a row of slots whose keys come from a
// text that is the same in every launcher: anyone can find them, and anyone can write in them. That is the price of a list
// with no owner, and there is no way around it: whoever wants to can write rubbish over the slots, and with it hide
// servers (never change or invent the card of somebody else, which is signed). What is done about it:
//
//   - who hosts looks at its slot from time to time, and goes to another one when it was written over;
//   - the slots change every day, so that a note made to last forever does not;
//   - each host also keeps its card under its own key, where nobody else can write: a launcher that remembers the hosts it
//     has seen finds them again with no slot at all (known, in List);
//   - whoever reads stops at the last level, whatever is in it.
//
// The slots come in levels. Hosts fill the first before they use the next, so that a short list is quick to read.

// Board is where the notes are: a *direct.DHT, or a made up one in the tests.
type Board interface {
	Put(ctx context.Context, key ed25519.PrivateKey, text []byte) int
	Get(ctx context.Context, key ed25519.PublicKey, newest bool) ([]byte, bool)
}

// Space keeps lists apart: a card of one is not valid in another.
type Space string

const (
	Public Space = "public"
	Test   Space = "test"
)

var levels = []int{16, 16, 32, 64, 128, 256}

const (
	refresh  = 3 * time.Minute  // who hosts writes again
	lasts    = 10 * time.Minute // a card with no news is of a PC that was turned off. Also how wrong a clock may be
	dayTurns = 9 * time.Hour    // UTC: when the fewest people play
	atOnce   = 32               // searches at a time, each with up to 16 questions in the air
	maxKnown = 32
)

func dayOf(t time.Time) int64 { return t.Add(-dayTurns).Unix() / (24 * 60 * 60) }

func (s Space) slot(day int64, n int) ed25519.PrivateKey {
	h := sha256.Sum256([]byte("RE-NASCIDO slot v1\n" + string(s) + "\n" + strconv.FormatInt(day, 10) + "\n" + strconv.Itoa(n)))
	return ed25519.NewKeyFromSeed(h[:])
}

func public(k ed25519.PrivateKey) ed25519.PublicKey { return k.Public().(ed25519.PublicKey) }

// live tells whether a card is recent.
func (c Card) live(now time.Time) bool {
	d := now.Sub(c.Time)
	return d < lasts && d > -lasts
}

// turns keeps the searches at once within what a home router can take.
type turns chan struct{}

func newTurns() turns { return make(turns, atOnce) }

type found struct {
	card Card
	note bool // there is something
	ok   bool // and it is a card, of now
}

// free = a new server can be put there. Rubbish is not free: it may have been made impossible to write over.
func (f found) free() bool { return !f.note || f.card.Host != nil && (!f.ok || f.card.Closed) }

func (s Space) read(ctx context.Context, b Board, key ed25519.PublicKey, newest bool) found {
	v, ok := b.Get(ctx, key, newest)
	f := found{note: ok}
	if ok {
		var err error
		f.card, err = ReadCard(s, v)
		f.ok = err == nil && f.card.live(time.Now())
	}
	return f
}

// level reads one whole level. first is the number of its first slot. each gets what is there, first in a hurry and then
// the newest; one call at a time.
func (s Space) level(ctx context.Context, b Board, turn turns, day int64, first, size int, each func(int, found)) []found {
	r := make([]found, size)
	keys := make([]ed25519.PublicKey, size)
	for i := range keys {
		keys[i] = public(s.slot(day, first+i))
	}
	s.readAll(ctx, b, turn, keys, r, each)
	return r
}

func (s Space) readAll(ctx context.Context, b Board, turn turns, keys []ed25519.PublicKey, r []found, each func(int, found)) {
	var (
		wg sync.WaitGroup
		mu sync.Mutex
	)
	for i, k := range keys {
		wg.Go(func() {
			turn <- struct{}{}
			defer func() { <-turn }()
			for _, newest := range []bool{false, true} {
				if ctx.Err() != nil {
					return
				}
				f := s.read(ctx, b, k, newest)
				if !f.note {
					return // the hurried reading already asked everyone
				}
				mu.Lock()
				r[i] = f
				each(i, f)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
}

// Listed is what List brought.
type Listed struct {
	Cards  []Card // those open now, in no order that means anything
	Gone   []Card // those that said goodbye, for who had them from another time
	Slots  int    // how many were read
	Broken int    // how many had something that is not a card: many = somebody is spoiling the list
}

// List reads the public servers. known are hosts seen before: they are found even with every slot spoiled. each, if not
// nil, is called as cards come, one at a time: it can bring the same host again with newer facts, and Closed. With none, it
// is not known whether there are no servers or no internet.
func List(ctx context.Context, b Board, s Space, known []ed25519.PublicKey, each func(Card)) Listed {
	var (
		mu    sync.Mutex
		r     Listed
		cards = map[string]Card{}
		wg    sync.WaitGroup
	)
	take := func(f found) {
		if !f.ok {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		old, had := cards[string(f.card.Host)]
		if had && !f.card.newer(old) {
			return
		}
		cards[string(f.card.Host)] = f.card
		if each != nil && (had || !f.card.Closed) {
			each(f.card)
		}
	}
	now := time.Now()
	days := []int64{dayOf(now.Add(-lasts)), dayOf(now.Add(lasts))} // two of them only when the day turns
	turn := newTurns()
	var walk func(day int64, l, first int)
	walk = func(day int64, l, first int) {
		size, used := levels[l], map[int]bool{}
		all := s.level(ctx, b, turn, day, first, size, func(i int, f found) {
			if take(f); f.free() || used[i] {
				return
			}
			if used[i] = true; len(used) == size/4 && l+1 < len(levels) { // enough for somebody to have gone on: so do we, without waiting
				wg.Go(func() { walk(day, l+1, first+size) })
			}
		})
		mu.Lock()
		defer mu.Unlock()
		r.Slots += size
		for _, f := range all {
			if f.note && f.card.Host == nil {
				r.Broken++
			}
		}
	}
	for _, day := range slices.Compact(days) {
		wg.Go(func() { walk(day, 0, 0) })
	}
	wg.Wait()
	var missing []ed25519.PublicKey
	for _, k := range known[:min(len(known), maxKnown)] {
		if _, ok := cards[string(k)]; !ok && len(k) == ed25519.PublicKeySize {
			missing = append(missing, k)
		}
	}
	s.readAll(ctx, b, turn, missing, make([]found, len(missing)), func(_ int, f found) { take(f) })
	for _, c := range cards {
		if c.Closed {
			r.Gone = append(r.Gone, c)
		} else {
			r.Cards = append(r.Cards, c)
		}
	}
	slices.SortFunc(r.Cards, func(a, b Card) int { return slices.Compare(a.Host, b.Host) })
	return r
}
