package listing

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"renascido/internal/direct"
	"renascido/internal/hub"
)

// board is a made up public board, as bad as the real one: 8 computers keep each note, some do not take it, some do not
// answer, each keeps the one with the highest number, and forgets it after two hours. It runs on the clock of synctest.
type board struct {
	mu    sync.Mutex
	notes map[string]*[8]kept
	deaf  float64 // how often one of them does not answer
	gone  bool    // no internet
	gets  int
}

type kept struct {
	seq int64
	v   []byte
	at  time.Time
}

func newBoard(deaf float64) *board { return &board{notes: map[string]*[8]kept{}, deaf: deaf} }

func (b *board) Put(ctx context.Context, key ed25519.PrivateKey, text []byte) int {
	return b.put(ctx, key, text, 0)
}

func (b *board) put(ctx context.Context, key ed25519.PrivateKey, text []byte, seq int64) (n int) {
	if !wait(ctx, 4*time.Second, nil) || len(text) > maxCard {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.gone {
		return 0
	}
	k := string(public(key))
	if b.notes[k] == nil {
		b.notes[k] = &[8]kept{}
	}
	at := b.notes[k]
	if seq == 0 {
		seq = time.Now().UnixMilli()
		for _, x := range at {
			seq = max(seq, x.seq+1)
		}
	}
	for i := range at {
		if rand.Float64() >= b.deaf && (seq > at[i].seq || time.Since(at[i].at) > 2*time.Hour) {
			at[i] = kept{seq, text, time.Now()}
			n++
		}
	}
	return n
}

func (b *board) Get(ctx context.Context, key ed25519.PublicKey, newest bool) ([]byte, bool) {
	b.mu.Lock()
	b.gets++
	var best kept
	if at := b.notes[string(key)]; at != nil && !b.gone {
		for _, i := range rand.Perm(8) {
			if x := at[i]; rand.Float64() >= b.deaf && x.seq > best.seq && time.Since(x.at) < 2*time.Hour {
				if best = x; !newest {
					break
				}
			}
		}
	}
	b.mu.Unlock()
	d := 4 * time.Second
	if best.seq > 0 && !newest {
		d = 200 * time.Millisecond
	}
	return best.v, wait(ctx, d, nil) && best.seq > 0
}

func newKey() ed25519.PrivateKey { _, k, _ := ed25519.GenerateKey(nil); return k }

func aCard(name string) Card {
	return Card{Name: name, HostName: "Ana", Players: 2, Max: 6, Bots: 3, Region: "sa", Minutes: 5, Version: "1.1.0", Door: "ABCDE-FGHJK", Time: time.Unix(time.Now().Unix(), 0)}
}

type server struct {
	key  ed25519.PrivateKey
	stop func()
	seen chan bool
	over chan error
}

func open(b Board, name string) *server {
	ctx, stop := context.WithCancel(context.Background())
	s := &server{newKey(), stop, make(chan bool, 1000), make(chan error, 1)}
	go func() {
		s.over <- Announce(ctx, b, Test, s.key, func() Card { return aCard(name) }, nil, func(v bool) { s.seen <- v })
	}()
	return s
}

func names(l Listed) (r []string) {
	for _, c := range l.Cards {
		r = append(r, c.Name)
	}
	slices.Sort(r)
	return r
}

func TestCard(t *testing.T) {
	key := newKey()
	c := aCard("Mansão do João")
	c.InMatch, c.Entry = true, Password
	b, err := c.Sign(Test, key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadCard(Test, b)
	c.Host = public(key)
	if err != nil || fmt.Sprint(got) != fmt.Sprint(c) {
		t.Errorf("%v\n%+v\n%+v", err, got, c)
	}
	if bytes.Contains(b, []byte(c.Door)) || len(b) > 200 {
		t.Error("size", len(b))
	}
	if _, err := ReadCard(Public, b); err == nil {
		t.Error("a test card is valid in the public list")
	}
	for i := range b {
		bad := slices.Clone(b)
		if bad[i] ^= 1; !failed(bad) {
			t.Fatal("changed and still valid, at", i)
		}
		if !failed(b[:i]) {
			t.Fatal("cut and still valid, at", i)
		}
	}
	// signed, but wrong
	for name, spoil := range map[string]func(body []byte) []byte{
		"entry":        func(b []byte) []byte { b[5] = 9; return b },
		"players":      func(b []byte) []byte { b[6] = 7; return b },
		"no room":      func(b []byte) []byte { b[6], b[7] = 0, 0; return b },
		"huge":         func(b []byte) []byte { b[7] = 200; return b },
		"bots":         func(b []byte) []byte { b[8] = 99; return b },
		"door":         func(b []byte) []byte { b[11] = '<'; return b },
		"name too far": func(b []byte) []byte { b[21] = 255; return b },
		"no name":      func(b []byte) []byte { return append(b[:21:21], 0, 0, 0) },
		"blank name":   func(b []byte) []byte { return append(b[:21:21], 3, 0xe2, 0x80, 0x8b, 0, 0) },
		"too big":      func(b []byte) []byte { return append(b, make([]byte, 900)...) },
	} {
		if !failed(resigned(key, spoil(slices.Clone(b[cardHead:])))) {
			t.Error("accepted:", name)
		}
	}
	if failed(resigned(key, append(slices.Clone(b[cardHead:]), "something new"...))) {
		t.Error("a newer version cannot add to the card")
	}
	for _, bad := range []Card{{}, {Name: "x", Max: 7, Door: c.Door}, {Name: "x", Max: 6, Door: "ABC"}, {Name: "\u200b", Max: 6, Door: c.Door}} {
		if _, err := bad.Sign(Test, key); err == nil {
			t.Error("signed", bad)
		}
	}
}

func failed(b []byte) bool { _, err := ReadCard(Test, b); return err != nil }

func resigned(key ed25519.PrivateKey, body []byte) []byte {
	b := append([]byte{cardVersion}, public(key)...)
	return append(append(b, ed25519.Sign(key, signedCard(Test, body))...), body...)
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"  Sala \n\t do  Zé  ":                  "Sala do Zé",
		"a\u202eb\u200bc\x00\x1bd":              "abcd",
		"\u3164\u2800\u00a0":                    "",
		"\xff\xfeok":                            "ok",
		"\u0301e\u0301\u0301\u0301\u0301\u0301": "e\u0301\u0301",
		"日本 العربية 🎮":                          "日本 العربية 🎮",
		"<b>x</b>":                              "<b>x</b>", // for the page to escape
		strings.Repeat("ab ", 20):               "ab ab ab ab ab ab ab ab ab a",
	} {
		if got := clean(in, MaxName); got != want {
			t.Errorf("%q: %q, not %q", in, got, want)
		}
	}
}

func TestJoinCode(t *testing.T) {
	c := aCard("x")
	c.Host = public(newKey())
	if j, _ := c.JoinCode("whatever"); j != c.Door {
		t.Error("a free server with another code:", j)
	}
	c.Entry = Password
	a, _ := c.JoinCode("one")
	again, _ := c.JoinCode("one")
	b, _ := c.JoinCode("two")
	if a != again || a == b || a == c.Door || b == c.Door {
		t.Error(a, again, b)
	}
	c.Host = public(newKey())
	if other, _ := c.JoinCode("one"); other == a {
		t.Error("the same password opens another server")
	}
	c.Door = direct.NewShort()
	if _, err := c.Sign(Test, newKey()); err != nil {
		t.Error("not a code of direct:", err)
	}
	if _, err := direct.OpenMeeting(a); err != nil {
		t.Error("direct does not take it:", err)
	}
	c.Host = nil
	if _, err := c.JoinCode("one"); err == nil {
		t.Error("a code of nobody")
	}
}

// Every number of servers shows up, on a board where a third of the computers does not answer.
func TestHowMany(t *testing.T) {
	for _, n := range []int{0, 1, 5, 50, 300} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := newBoard(0.3)
				var all []*server
				for i := range n {
					all = append(all, open(b, fmt.Sprint("S", i)))
					time.Sleep(2 * time.Second)
				}
				time.Sleep(3 * time.Minute)
				b.mu.Lock()
				b.gets = 0
				b.mu.Unlock()
				began, first := time.Now(), time.Duration(0)
				l := List(context.Background(), b, Test, nil, func(Card) {
					if first == 0 {
						first = time.Since(began)
					}
				})
				t.Logf("SIMULATED: %d servers, %d found, %d slots; first %v, all %v", n, len(l.Cards), l.Slots, first, time.Since(began))
				if len(l.Cards) < n*97/100 || len(l.Cards) > n {
					t.Error("found", len(l.Cards), "of", n)
				}
				for _, s := range all {
					s.stop()
				}
				for _, s := range all {
					if err := <-s.over; err != nil {
						t.Error(err)
					}
				}
				if l := List(context.Background(), b, Test, nil, nil); len(l.Cards) > n/50 {
					t.Error("still there after closing:", len(l.Cards))
				}
			})
		})
	}
}

// A server that went to another slot leaves no open card in the old one, neither while it is open nor when it closes, and
// does not touch what somebody else put there.
func TestLeftSlots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBoard(0)
		h := &host{b: b, s: Test, key: newKey(), day: dayOf(time.Now()), left: map[int]time.Time{}}
		other := newKey()
		theirs, _ := aCard("Theirs").Sign(Test, other)
		for _, slot := range []int{3, 4} {
			note, _ := h.sign(aCard("A"))
			h.slot = slot
			h.leave(t.Context(), note)
			h.move()
		}
		b.Put(t.Context(), Test.slot(h.day, 4), theirs)
		gone := h.last
		gone.Closed = true
		closed, _ := h.sign(gone)
		note, _ := h.sign(aCard("A"))
		h.slot = 5
		h.leave(t.Context(), note)
		h.tidy(t.Context(), closed, true)
		read := func(slot int) Card { return Test.read(t.Context(), b, public(Test.slot(h.day, slot)), true).card }
		if !read(3).Closed || read(4).Name != "Theirs" || read(4).Closed || read(5).Closed || len(h.left) != 0 {
			t.Error(read(3), read(4), read(5), h.left)
		}
		if l := List(t.Context(), b, Test, nil, nil); fmt.Sprint(names(l)) != "[A Theirs]" {
			t.Error("the old slot hides the server:", names(l))
		}
	})
}

func TestLife(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBoard(0)
		s := open(b, "A")
		time.Sleep(20 * time.Second)
		if len(s.seen) != 1 || !<-s.seen {
			t.Fatal("not in the list")
		}
		// through two turns of the day
		for range 48 * 4 {
			time.Sleep(15 * time.Minute)
			if l := List(t.Context(), b, Test, nil, nil); fmt.Sprint(names(l)) != "[A]" {
				t.Fatal(time.Now().UTC(), names(l))
			}
		}
		// no internet, and then it comes back
		b.set(true)
		time.Sleep(15 * time.Minute)
		if <-s.seen || len(List(t.Context(), b, Test, nil, nil).Cards) != 0 {
			t.Error("in the list without internet")
		}
		b.set(false)
		time.Sleep(time.Minute)
		if !<-s.seen {
			t.Error("did not come back")
		}
		// the PC turns off without a goodbye
		dead := &cut{Board: b}
		d := open(dead, "D")
		time.Sleep(30 * time.Second)
		dead.off.Store(true)
		d.stop()
		<-d.over
		if l := List(t.Context(), b, Test, nil, nil); len(l.Cards) != 2 {
			t.Error(names(l))
		}
		time.Sleep(lasts)
		if l := List(t.Context(), b, Test, nil, nil); fmt.Sprint(names(l)) != "[A]" {
			t.Error("a dead server is still there:", names(l))
		}
		s.stop()
		<-s.over
		var got []Card
		if l := List(t.Context(), b, Test, []ed25519.PublicKey{public(s.key)}, func(c Card) { got = append(got, c) }); len(l.Cards) != 0 || len(got) != 0 {
			t.Error("closed and still there:", names(l), got)
		}
	})
}

func (b *board) set(gone bool) { b.mu.Lock(); b.gone = gone; b.mu.Unlock() }

// cut is a board whose client can be cut off all of a sudden.
type cut struct {
	Board
	off atomic.Bool
}

func (c *cut) Put(ctx context.Context, k ed25519.PrivateKey, v []byte) int {
	if c.off.Load() {
		return 0
	}
	return c.Board.Put(ctx, k, v)
}

func TestChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, ctx := newBoard(0), t.Context()
		var mu sync.Mutex
		c := aCard("A")
		changed := make(chan struct{}, 1)
		run, stop := context.WithCancel(ctx)
		over := make(chan error)
		go func() {
			over <- Announce(run, b, Test, newKey(), func() Card { mu.Lock(); defer mu.Unlock(); return c }, changed, func(bool) {})
		}()
		time.Sleep(90 * time.Second)
		mu.Lock()
		c.Players, c.InMatch = 5, true
		mu.Unlock()
		changed <- struct{}{}
		time.Sleep(15 * time.Second)
		if l := List(ctx, b, Test, nil, nil); len(l.Cards) != 1 || l.Cards[0].Players != 5 || !l.Cards[0].InMatch {
			t.Error(l)
		}
		mu.Lock()
		c.Players = 99
		mu.Unlock()
		changed <- struct{}{}
		if err := <-over; err == nil {
			t.Error("an impossible card went on")
		}
		if l := List(ctx, b, Test, nil, nil); len(l.Cards) != 0 {
			t.Error("it did not say goodbye")
		}
		stop()
	})
}

// Somebody writes over the slots, with a number that nobody can go over.
func TestVandal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, ctx := newBoard(0), t.Context()
		var all []*server
		var known []ed25519.PublicKey
		for i := range 6 {
			s := open(b, fmt.Sprint("S", i))
			all, known = append(all, s), append(known, public(s.key))
			time.Sleep(15 * time.Second)
		}
		time.Sleep(time.Minute)
		spoil := func(from, to int) {
			var wg sync.WaitGroup
			for i := from; i < to; i++ {
				wg.Go(func() { b.put(ctx, Test.slot(dayOf(time.Now()), i), []byte("rubbish"), math.MaxInt64) })
			}
			wg.Wait()
		}
		spoil(0, 16)
		l := List(ctx, b, Test, nil, nil)
		if len(l.Cards) != 0 || l.Broken != 16 {
			t.Error("right after:", names(l), l.Broken)
		}
		if l := List(ctx, b, Test, known, nil); len(l.Cards) != 6 {
			t.Error("the known ones:", names(l))
		}
		time.Sleep(refresh + time.Minute)
		if l := List(ctx, b, Test, nil, nil); len(l.Cards) != 6 {
			t.Error("they did not move:", names(l))
		}
		// all of them: only who is known is found, until the notes are forgotten
		spoil(0, 512)
		if l := List(ctx, b, Test, known, nil); len(l.Cards) != 6 || l.Slots != 512 {
			t.Error("the known ones:", names(l), l.Slots)
		}
		time.Sleep(2*time.Hour + 5*time.Minute)
		if l := List(ctx, b, Test, nil, nil); len(l.Cards) != 6 {
			t.Error("they did not come back:", names(l))
		}
		for _, s := range all {
			s.stop()
			<-s.over
		}
	})
}

func TestOldCardsAndCollisions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, ctx := newBoard(0), t.Context()
		s := open(b, "A")
		time.Sleep(20 * time.Second)
		key := Test.slot(dayOf(time.Now()), 0)
		for i := range 16 {
			if v, ok := b.Get(ctx, public(Test.slot(dayOf(time.Now()), i)), true); ok {
				key = Test.slot(dayOf(time.Now()), i)
				defer func() {
					// the card it had, put back after it closed: under another slot it loses to the goodbye
					b.put(ctx, Test.slot(dayOf(time.Now()), (i+1)%16), v, math.MaxInt64)
					if l := List(ctx, b, Test, nil, nil); len(l.Cards) != 0 {
						t.Error("back from the dead:", names(l))
					}
				}()
			}
		}
		// another server lands on the same slot
		other := aCard("B")
		note, _ := other.Sign(Test, newKey())
		b.Put(ctx, key, note)
		time.Sleep(refresh + 30*time.Second)
		if l := List(ctx, b, Test, nil, nil); fmt.Sprint(names(l)) != "[A B]" {
			t.Error(names(l))
		}
		s.stop()
		<-s.over
		time.Sleep(lasts - 5*time.Minute)
		// one of the future, one of the past
		for i, d := range []time.Duration{time.Hour, -lasts - time.Minute} {
			c := aCard("wrong")
			c.Time = c.Time.Add(d)
			note, _ := c.Sign(Test, newKey())
			b.Put(ctx, Test.slot(dayOf(time.Now()), i), note)
		}
		if l := List(ctx, b, Test, nil, nil); slices.Contains(names(l), "wrong") {
			t.Error("a card of another time")
		}
		time.Sleep(lasts)
	})
}

func FuzzReadCard(f *testing.F) {
	key := newKey()
	b, _ := aCard("Sala").Sign(Test, key)
	f.Add(b[cardHead:])
	f.Add([]byte{})
	f.Add(append(append(slices.Clone(b[cardHead:cardHead+cardFixed]), 255), make([]byte, 300)...)) // it once broke the reader
	f.Add(append(slices.Clone(b[cardHead:cardHead+cardFixed]), 5, 'a', 0xcc, 0x81, 0xe2, 0x80, 0, 0))
	f.Fuzz(func(t *testing.T, body []byte) {
		ReadCard(Test, body) // as it comes
		c, err := ReadCard(Test, resigned(key, body))
		if err != nil {
			return
		}
		for s, most := range map[string]int{c.Name: MaxName, c.HostName: MaxHostName, c.Version: maxVersion} {
			if utf8.RuneCountInString(s) > most || !utf8.ValidString(s) || clean(s, most) != s {
				t.Errorf("%q", s)
			}
		}
		again, err := c.Sign(Test, key)
		if err != nil {
			t.Fatal("read, but cannot be written:", err)
		}
		if d, err := ReadCard(Test, again); err != nil || fmt.Sprint(d) != fmt.Sprint(c) {
			t.Error("changed", c, d)
		}
	})
}

// The queue and the wish not to be told about came after the rest of the card. One without them is good too.
func TestCardQueue(t *testing.T) {
	key, c := newKey(), aCard("fila")
	c.Time, c.Queue, c.Quiet = time.Now(), 300, true
	b, err := c.Sign(Test, key)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := ReadCard(Test, b); err != nil || r.Queue != maxQueue || !r.Quiet {
		t.Error(r, err)
	}
	body := b[cardHead : len(b)-1]
	old := append(append([]byte{cardVersion}, public(key)...), ed25519.Sign(key, signedCard(Test, body))...)
	if r, err := ReadCard(Test, append(old, body...)); err != nil || r.Queue != 0 || r.Name != c.Name {
		t.Error(r, err)
	}
}

// The longest name of a server fits whole, in the alphabet that takes the most room.
func TestLongName(t *testing.T) {
	c := aCard(strings.Repeat("🎮", hub.MaxServer))
	c.HostName = strings.Repeat("🎮", MaxHostName)
	b, err := c.Sign(Test, newKey())
	if err != nil || len(b) > maxCard {
		t.Fatal(err, len(b))
	}
	if r, err := ReadCard(Test, b); err != nil || r.Name != c.Name || r.HostName != c.HostName {
		t.Error(err, r.Name)
	}
}
