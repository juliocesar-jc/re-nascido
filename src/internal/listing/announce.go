package listing

import (
	"context"
	"crypto/ed25519"
	"maps"
	"math/rand/v2"
	"sync"
	"time"
)

const (
	settle    = 5 * time.Second  // from taking a slot to checking that nobody took it too
	changeGap = 15 * time.Second // between two cards, however much changes
	retry     = 20 * time.Second
	farewell  = 8 * time.Second
	tries     = 3 // slots, before waiting
	enough    = 2 // how many computers of the board have to keep a card
	recheck   = 5 // refreshes between looks at the levels below
)

type host struct {
	b     Board
	s     Space
	key   ed25519.PrivateKey
	day   int64
	slot  int // -1 = none
	level int
	last  Card
	sent  time.Time // the time in the last card
	bad   map[int]bool
	left  map[int]time.Time // slots of today where a card of ours may still be, and when we went to another one
}

// Announce keeps a server in the list until ctx ends, and then says that it closed: it takes up to 8 more seconds, and
// whoever does not wait for it only leaves the server in the list for some 10 minutes more. card is asked for the facts of
// now each time, on changed too (Host and Time are filled in here); let changed have
// room for one, so that no change is lost. seen tells when the server enters the list and
// when it falls out of it. An error means that the card is not valid.
//
// The computers of the board where the card is left see the address of this PC, whatever the Entry is. The list does not
// carry it, and the code in the card leads to it only after who hosts, or their launcher, lets somebody in.
func Announce(ctx context.Context, b Board, s Space, key ed25519.PrivateKey, card func() Card, changed <-chan struct{}, seen func(bool)) error {
	h := &host{b: b, s: s, key: key, slot: -1}
	was := false
	tell := func(now bool) {
		if now != was {
			was = now
			seen(now)
		}
	}
	defer func() {
		if !h.sent.IsZero() {
			c, done := context.WithTimeout(context.WithoutCancel(ctx), farewell)
			defer done()
			h.last.Closed = true
			if note, err := h.sign(h.last); err == nil {
				var wg sync.WaitGroup
				wg.Go(func() { h.tidy(c, note, false) })
				h.leave(c, note)
				wg.Wait()
			}
		}
		tell(false)
	}()
	for round := 0; ctx.Err() == nil; round++ {
		h.look(ctx, round%recheck == recheck-1)
		fresh, ok := false, false
		var gone []byte
		if len(h.left) > 0 { // signed before the card of now, so that it is the older of the two
			last := h.last
			last.Closed = true
			gone, _ = h.sign(last)
		}
		for range tries {
			note, err := h.sign(card())
			if err != nil {
				return err
			}
			if h.slot < 0 {
				fresh = h.choose(ctx)
			}
			inSlot, own := h.leave(ctx, note)
			if ok = inSlot >= enough; ok || h.slot < 0 || own == 0 { // own = 0: no internet, the slot is not to blame
				break
			}
			h.bad[h.slot] = true
			h.move()
		}
		if ctx.Err() != nil {
			break
		}
		if tell(ok); !ok {
			h.move()
			wait(ctx, retry, nil)
			continue
		}
		if gone != nil {
			h.tidy(ctx, gone, true)
		}
		if fresh && wait(ctx, settle, nil) {
			if h.look(ctx, false); h.slot < 0 {
				continue
			}
		}
		if wait(ctx, changeGap, nil) && !fresh { // fresh: around at once, for whoever was slower to take it
			wait(ctx, refresh-changeGap, changed)
		}
	}
	return nil
}

// wait is false when ctx ended.
func wait(ctx context.Context, d time.Duration, or <-chan struct{}) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	case <-or:
	}
	return ctx.Err() == nil
}

func (h *host) sign(c Card) ([]byte, error) {
	c.Time = time.Now().Truncate(time.Second)
	if !c.Time.After(h.sent) {
		c.Time = h.sent.Add(time.Second)
	}
	b, err := c.Sign(h.s, h.key)
	if err == nil {
		h.last, h.sent = c, c.Time
	}
	return b, err
}

// leave puts the card in the slot and under the key of this host. It tells how many
// computers of the board took each one.
func (h *host) leave(ctx context.Context, note []byte) (inSlot, own int) {
	var wg sync.WaitGroup
	wg.Go(func() { own = h.b.Put(ctx, h.key, note) })
	if h.slot >= 0 {
		inSlot = h.b.Put(ctx, h.s.slot(h.day, h.slot), note)
	}
	wg.Wait()
	return inSlot, own
}

// move gives up the slot, to choose another.
func (h *host) move() {
	if h.slot >= 0 {
		h.left[h.slot], h.slot = time.Now(), -1
	}
}

// tidy closes the cards left behind in other slots, or they would say for some 10 minutes more that this server is open
// there, even after it closed. What is there now of somebody else stays. newest = with time to read well before.
func (h *host) tidy(ctx context.Context, gone []byte, newest bool) {
	var (
		wg sync.WaitGroup
		mu sync.Mutex
	)
	for slot, when := range maps.Clone(h.left) {
		wg.Go(func() {
			key, done := h.s.slot(h.day, slot), time.Since(when) > lasts || slot == h.slot
			if !done {
				f := h.s.read(ctx, h.b, public(key), newest)
				if done = f.note && (!f.card.Host.Equal(h.key.Public()) || f.card.Closed); f.note && !done {
					done = h.b.Put(ctx, key, gone) >= enough
				}
			}
			if done {
				mu.Lock()
				delete(h.left, slot)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
}

// look gives up the slot when it is of yesterday, when somebody wrote over it, or (below) when there is room again in a
// level that is read sooner.
func (h *host) look(ctx context.Context, below bool) {
	if day := dayOf(time.Now()); day != h.day {
		h.day, h.slot, h.bad, h.left = day, -1, map[int]bool{}, map[int]time.Time{}
	}
	if h.slot < 0 {
		return
	}
	f := h.s.read(ctx, h.b, public(h.s.slot(h.day, h.slot)), true)
	mine := f.card.Host.Equal(h.key.Public()) && !f.card.Time.Before(h.sent) // an old card of ours put back is not
	if f.note && !mine && ctx.Err() == nil {
		h.bad[h.slot] = true
		h.move()
		return
	}
	if below && h.level > 0 {
		if level, _ := h.room(ctx, h.level, 2); level < h.level {
			h.move()
		}
	}
}

// room is the first level, before end, where at least 1/part of the slots is free, and which are.
func (h *host) room(ctx context.Context, end, part int) (int, []int) {
	first := 0
	var free []int
	turn := newTurns()
	for l, size := range levels[:end] {
		free = nil
		for i, f := range h.s.level(ctx, h.b, turn, h.day, first, size, func(int, found) {}) {
			if f.free() && !h.bad[first+i] {
				free = append(free, first+i)
			}
		}
		if len(free)*part >= size || l == len(levels)-1 {
			return l, free
		}
		first += size
	}
	return end, free
}

// choose takes a free slot, any of them: two servers that open at once should not go for the same one.
func (h *host) choose(ctx context.Context) bool {
	level, free := h.room(ctx, len(levels), 4)
	if len(free) == 0 || ctx.Err() != nil {
		return false
	}
	h.level, h.slot = level, free[rand.IntN(len(free))]
	return true
}
