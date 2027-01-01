// Package hud is what is seen over the game while playing: the chat, the notices, the achievements and the votes, drawn
// with the look of the launcher on transparent windows that the mouse goes through.
//
//   - hud.go          what is on the screen and for how long (no Windows in it, so it can be tested)
//   - draw_windows.go how each thing is drawn
//   - hud_windows.go  the windows
package hud

import (
	"image"
	"math"
	"strconv"
	"strings"
	"time"
)

// Style is how the chat is written over the game.
type Style int

const (
	Plain Style = iota // only the letters, with a dark edge
	Marks              // each line on its own dark strip
	Boxed              // everything on a dark box
)

// Place is where the chat is.
type Place int

const (
	BottomLeft Place = iota
	TopLeft
	TopRight
)

// Look is how the player wants the chat, and the words around it.
type Look struct {
	Style  Style
	Place  Place
	Size   float64       // of the letters, 1 = the usual
	Stays  time.Duration // of a line on the screen, 0 = always
	Hidden bool          // not shown now, unless the player is writing
	Match  bool          // the clock of the match is at the top: the notices go under it
	To     string        // who reads what is written, as "Todos"
	Help   string        // under the box, as "Enter envia · Esc fecha"
}

// Tone is the kind of a notice, told by its pulse before the words are read.
type Tone int

const (
	Calm Tone = iota
	Good
	Wait
	Bad
)

// Line is a message of the chat. Who = "" is a notice of the server.
type Line struct {
	Who, Text string
	Tint      [3]float64 // the colour of the name
}

// Tints are the colours a player may have in the chat (hub.Colors): blue, orange, green, lilac, yellow, cyan, pink, red.
var Tints = [][3]float64{{.55, .78, .95}, {.95, .72, .5}, {.62, .86, .6}, {.86, .72, .98}, {.94, .87, .5}, {.5, .87, .85}, {.97, .67, .8}, {.95, .55, .52}}

type Notice struct {
	Tone        Tone
	Title, Text string
	Key, Does   string // a key and what it does; "" = none
}

type Won struct {
	Head, Title, About string
	N, Of              int
	Pic                image.Image
}

// Choice is one answer of a vote.
type Choice struct {
	Key, Text, Who string
	Votes          int
}

type Vote struct {
	ID        uint64
	Head, Ask string
	Over      bool   // it ended: this is the result
	Foot      string // with Over: what goes at the corner, as "3 a 1", and Note under the answers
	Note      string
	Choices   []Choice
	People    int // who can vote
	Mine      int // the answer of this player, -1 = none yet
	Began     time.Time
	Ends      time.Time
}

// Pick changes this player's answer, taking back the one before.
func (v *Vote) Pick(i int) bool {
	if v == nil || v.Over || i < 0 || i >= len(v.Choices) || i == v.Mine {
		return false
	}
	if v.Mine >= 0 {
		v.Choices[v.Mine].Votes--
	}
	v.Mine = i
	v.Choices[i].Votes++
	return true
}

// Left is how much of the time is left, from 1 to 0, and the seconds.
func (v *Vote) Left(now time.Time) (part float64, seconds int) {
	all, left := v.Ends.Sub(v.Began), v.Ends.Sub(now)
	if left <= 0 || all <= 0 {
		return 0, 0
	}
	return min(1, float64(left)/float64(all)), int(math.Ceil(left.Seconds()))
}

const (
	fadeIn  = 160 * time.Millisecond
	fadeOut = 600 * time.Millisecond

	noticeStays = 5 * time.Second
	noticeLate  = 30 * time.Second
	wonStays    = 6 * time.Second
)

// shown is how visible something is that came at a time and stays for a while.
func shown(came, now time.Time, stays time.Duration) float64 {
	in := now.Sub(came)
	switch {
	case in < 0 || in >= stays:
		return 0
	case in < fadeIn:
		return float64(in) / float64(fadeIn)
	case in > stays-fadeOut:
		return float64(stays-in) / float64(fadeOut)
	}
	return 1
}

// Feed is the chat as it is seen in the game: the last lines, each one for some seconds.
type Feed struct {
	Stays time.Duration // of a line; 0 = always
	Most  int           // lines on the screen; 0 = 6
	lines []timed
}

type timed struct {
	Line
	at time.Time
}

type Seen struct {
	Line
	Alpha float64
}

func (f *Feed) most() int {
	if f.Most > 0 {
		return f.Most
	}
	return 6
}

// Clear forgets everything: it was of another server.
func (f *Feed) Clear() { f.lines = nil }

func (f *Feed) Add(l Line, now time.Time) {
	f.lines = append(f.lines, timed{l, now})
	if n := len(f.lines) - 2*f.most(); n > 0 {
		f.lines = append(f.lines[:0], f.lines[n:]...)
	}
}

// Seen are the lines to draw, the oldest first. While the player writes, the last ones are all there.
func (f *Feed) Seen(now time.Time, writing bool) (l []Seen) {
	for _, t := range f.lines[max(0, len(f.lines)-f.most()):] {
		a := 1.0
		if f.Stays > 0 && !writing {
			a = shown(t.at, now, f.Stays)
		} else if in := now.Sub(t.at); in < fadeIn {
			a = max(.05, float64(in)/float64(fadeIn))
		}
		if a > 0 {
			l = append(l, Seen{t.Line, a})
		}
	}
	return l
}

// queue shows one thing after another. What waits for too long, because the player was in another program, is no longer
// news; late 0 = it is always worth telling.
type queue[T any] struct {
	late time.Duration
	wait []waiting[T]
	now  *T
	came time.Time
}

type waiting[T any] struct {
	v  T
	at time.Time
}

func (q *queue[T]) add(v T, now time.Time) {
	if q.wait = append(q.wait, waiting[T]{v, now}); len(q.wait) > 5 && q.late > 0 {
		q.wait = q.wait[len(q.wait)-5:]
	}
}

func (q *queue[T]) busy() bool { return q.now != nil || len(q.wait) > 0 }

// step gives what is on the screen and how visible; nil = nothing.
func (q *queue[T]) step(now time.Time, stays time.Duration) (*T, float64) {
	if q.now != nil && now.Sub(q.came) >= stays {
		q.now = nil
	}
	for q.now == nil {
		if len(q.wait) == 0 {
			return nil, 0
		}
		w := q.wait[0]
		if q.wait = q.wait[1:]; q.late == 0 || now.Sub(w.at) < q.late {
			q.now, q.came = &w.v, now
		}
	}
	return q.now, max(.02, shown(q.came, now, stays))
}

// Fit is the 1280x720 screen of the drawings inside a game of w x h pixels: the scale, and where its left, middle and
// right are. Wider or taller games keep the pieces at their edges.
func Fit(w, h int) (scale, width, height float64) {
	if w <= 0 || h <= 0 {
		return 0, 0, 0
	}
	scale = min(float64(w)/1280, float64(h)/720)
	return scale, float64(w) / scale, float64(h) / scale
}

// rows breaks a message into the lines that fit in a width; the first one is shorter, because the name comes before.
func rows(text string, first, width float64, wide func(string) float64) (l []string) {
	room, now := width-first, ""
	for _, w := range strings.Fields(text) {
		for {
			with := w
			if now != "" {
				with = now + " " + w
			}
			if wide(with) <= room {
				now = with
				break
			}
			if now != "" || len(l) == 0 && first > 0 && wide(w) <= width { // go on in the next line
				l, now, room = append(l, now), "", width
				continue
			}
			r := []rune(w) // a word larger than the line
			n := 1
			for n < len(r) && wide(string(r[:n+1])) <= room {
				n++
			}
			l, w, room = append(l, string(r[:n])), string(r[n:]), width
			if w == "" {
				break
			}
		}
	}
	if now != "" || len(l) == 0 {
		l = append(l, now)
	}
	return l
}

func count(n, of int) string { return strconv.Itoa(n) + "/" + strconv.Itoa(of) }
func seconds(n int) string   { return strconv.Itoa(n) + " s" }

// Keys are the shortcuts. The keyboard is only watched while there is one and the game is open.
type Keys struct {
	Write  uint32   // opens the box to write in, 0 = none
	Panel  uint32   // tells Pressed, and has a second way of working when the first one fails
	Others []uint32 // tell Pressed
}
