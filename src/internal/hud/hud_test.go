package hud

import (
	"math"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func TestFeed(t *testing.T) {
	f := Feed{Stays: 10 * time.Second, Most: 3}
	for i, s := range []string{"a", "b", "c", "d"} {
		f.Add(Line{Text: s}, t0.Add(time.Duration(i)*time.Second))
	}
	l := f.Seen(t0.Add(4*time.Second), false)
	if len(l) != 3 || l[0].Text != "b" || l[2].Text != "d" || l[0].Alpha != 1 {
		t.Fatal(l)
	}
	if l = f.Seen(t0.Add(11500*time.Millisecond), false); len(l) != 2 || l[0].Text != "c" || l[0].Alpha >= 1 {
		t.Fatal("the oldest goes first, fading:", l)
	}
	if l = f.Seen(t0.Add(time.Hour), false); len(l) != 0 {
		t.Fatal(l)
	}
	if l = f.Seen(t0.Add(time.Hour), true); len(l) != 3 || l[0].Alpha != 1 {
		t.Fatal("writing brings them back:", l)
	}
	for range 1000 {
		f.Add(Line{Text: "x"}, t0)
	}
	if len(f.lines) > 6 {
		t.Fatal("the chat grows for ever")
	}
}

func TestVote(t *testing.T) {
	v := Vote{Mine: -1, Choices: []Choice{{Votes: 1}, {}}, Began: t0, Ends: t0.Add(30 * time.Second)}
	if !v.Pick(1) || v.Choices[1].Votes != 1 || v.Pick(1) || v.Pick(2) || v.Pick(-1) {
		t.Fatal(v)
	}
	if !v.Pick(0) || v.Choices[0].Votes != 2 || v.Choices[1].Votes != 0 {
		t.Fatal("one person, one vote:", v)
	}
	if p, s := v.Left(t0.Add(12500 * time.Millisecond)); s != 18 || math.Abs(p-17.5/30) > 1e-9 {
		t.Fatal(p, s)
	}
	if p, s := v.Left(t0.Add(time.Minute)); p != 0 || s != 0 {
		t.Fatal(p, s)
	}
	if (*Vote)(nil).Pick(0) {
		t.Fatal()
	}
}

func TestQueue(t *testing.T) {
	var q queue[int]
	if v, _ := q.step(t0, time.Second); v != nil {
		t.Fatal()
	}
	q.add(1, t0)
	q.add(2, t0)
	if v, a := q.step(t0, 5*time.Second); *v != 1 || a <= 0 {
		t.Fatal("it is on the screen since the first moment")
	}
	if v, a := q.step(t0.Add(2*time.Second), 5*time.Second); *v != 1 || a != 1 {
		t.Fatal(*v, a)
	}
	if v, _ := q.step(t0.Add(5*time.Second), 5*time.Second); *v != 2 {
		t.Fatal(*v)
	}
	if v, _ := q.step(t0.Add(11*time.Second), 5*time.Second); v != nil {
		t.Fatal()
	}
}

// What waited while the player was somewhere else is no longer news; an achievement always is.
func TestLate(t *testing.T) {
	news, wins := queue[int]{late: time.Minute}, queue[int]{}
	for i := range 9 {
		news.add(i, t0.Add(time.Duration(i)*20*time.Second))
		wins.add(i, t0)
	}
	now := t0.Add(170 * time.Second)
	if v, _ := news.step(now, time.Second); v == nil || *v != 6 {
		t.Error(v)
	}
	if v, _ := wins.step(now, time.Second); v == nil || *v != 0 || len(wins.wait) != 8 {
		t.Error("an achievement was lost")
	}
}

func TestAlways(t *testing.T) {
	var f Feed
	f.Add(Line{Text: "a"}, t0)
	if l := f.Seen(t0.Add(time.Hour), false); len(l) != 1 || l[0].Alpha != 1 {
		t.Error(l)
	}
}

func TestFit(t *testing.T) {
	for _, c := range []struct {
		w, h        int
		s, wid, hei float64
	}{{1280, 720, 1, 1280, 720}, {1920, 1080, 1.5, 1280, 720}, {1920, 1200, 1.5, 1280, 800}, {2560, 1080, 1.5, 2560 / 1.5, 720}, {0, 0, 0, 0, 0}} {
		if s, w, h := Fit(c.w, c.h); s != c.s || w != c.wid || h != c.hei {
			t.Fatal(c, s, w, h)
		}
	}
}

func TestRows(t *testing.T) {
	wide := func(s string) float64 { return float64(len([]rune(s))) }
	for _, c := range []struct {
		text  string
		first float64
		want  string
	}{
		{"oi", 3, "oi"},
		{"um dois três quatro", 4, "um|dois três|quatro"},
		{"abcdefghij", 5, "|abcdefghij"},
		{"abcdefghijklmnopqrstuvwxyz", 4, "abcdef|ghijklmnop|qrstuvwxyz"},
		{"", 4, ""},
	} {
		if got := strings.Join(rows(c.text, c.first, 10, wide), "|"); got != c.want {
			t.Errorf("%q: %q, not %q", c.text, got, c.want)
		}
	}
}
