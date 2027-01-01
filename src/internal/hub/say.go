package hub

import (
	"math"
	"strings"
	"time"
	"unicode"
)

// States of an Answer.
const (
	In       = "in"
	Queue    = "queue"    // full: Place is where they are in the line, and they come in by themselves
	Waiting  = "waiting"  // for the yes of who hosts or a helper
	Password = "password" // it is missing or Wrong; Left tries, or none before Until
	Come     = "come"     // see Hub.Knock
	Refused  = "refused"  // see Why
	Out      = "out"      // not here: left, or was silent for too long. Join again
)

// Reasons for Refused.
const (
	WhyBanned = "banned" // with Reason and Until (0 = forever)
	WhyKicked = "kicked" // with Reason and Until
	WhyNo     = "no"     // who hosts or a helper said no; Until
	WhyLocked = "locked"
	WhyFull   = "full" // even the queue
	WhyBusy   = "busy" // too many people asking
	WhyClosed = "closed"
	WhyBad    = "bad" // not a key, or the one of who hosts
)

// Answer is how things are for who asked to come in.
type Answer struct {
	State  string `json:"state"`
	Why    string `json:"why,omitempty"`
	Reason string `json:"reason,omitempty"`
	Until  int64  `json:"until,omitempty"` // unix time
	Place  int    `json:"place,omitempty"`
	Left   int    `json:"left,omitempty"`
	Wrong  bool   `json:"wrong,omitempty"`
}

// Error is why something was not done. The screens have the words for each Code.
type Error struct {
	Code string `json:"code"`
	Wait int    `json:"wait,omitempty"` // seconds, with ErrWait
}

func (e *Error) Error() string { return "hub: " + e.Code }

const (
	ErrNotAllowed    = "not_allowed" // for this role, or against that person
	ErrNotHere       = "not_here"    // who asks has no seat
	ErrGone          = "gone"        // the person, request, ban or vote is no longer there
	ErrText          = "text"        // empty or impossible text
	ErrMuted         = "muted"
	ErrWait          = "wait" // too much in little time
	ErrVoteOpen      = "vote_open"
	ErrBadVote       = "bad_vote"
	ErrNeedsPassword = "needs_password" // a private server without one
	ErrShort         = "short_password" // under MinListed, on a public server
	ErrNotSaved      = "not_saved"      // the ban holds, but only until the server closes
	ErrUnknown       = "unknown"        // no such thing to do
)

// Link is how a connection is, in numbers. Loss is a percentage; -1 = it cannot be measured on this kind of connection.
type Link struct {
	Ping      int     `json:"ping"`      // ms, there and back
	Variation int     `json:"variation"` // ms
	Loss      float64 `json:"loss"`
}

func (l Link) clean() Link {
	l.Ping, l.Variation = max(0, min(l.Ping, 9999)), max(0, min(l.Variation, 9999))
	if l.Loss < 0 || math.IsNaN(l.Loss) {
		l.Loss = -1
	} else {
		l.Loss = math.Round(min(l.Loss, 100)*10) / 10
	}
	return l
}

// Kinds of Event.
const (
	EvChat     = "chat"
	EvJoined   = "joined"
	EvLeft     = "left"
	EvReady    = "ready"
	EvAllReady = "all_ready"
	EvDropped  = "dropped" // the seat is kept for a while
	EvBack     = "back"
	EvCall     = "call"   // everybody to the match
	EvVote     = "vote"   // Text is the question
	EvResult   = "result" // Text is the answer that won, "" = a tie or no votes
	EvTook     = "took"   // this person hosts now, the one of before is gone
	EvRoom     = "room"   // a room with a password was opened in the game
)

// Event is a line of the chat, or something a notice may be made of.
type Event struct {
	ID    uint64 `json:"id"`
	At    int64  `json:"at"` // unix time
	Kind  string `json:"kind"`
	From  string `json:"from,omitempty"` // key
	Name  string `json:"name,omitempty"`
	Color int    `json:"color,omitempty"`
	Text  string `json:"text,omitempty"`
}

func (h *Hub) event(e Event, now time.Time) {
	h.lastID++
	e.ID, e.At = h.lastID, now.Unix()
	if len(h.events) >= maxEvents {
		h.events = append(h.events[:0:0], h.events[len(h.events)-maxEvents+1:]...)
	}
	h.events = append(h.events, e)
	h.bump()
}

func (h *Hub) by(kind string, p *person, text string) Event {
	return Event{Kind: kind, From: p.id, Name: p.Name, Color: p.Color, Text: text}
}

// line is an event that one person can cause as often as they like, so only so many are told.
func (h *Hub) line(kind string, p *person, text string, now time.Time) {
	if p.lines.take(now, linesBurst, linesEach) {
		h.event(h.by(kind, p, text), now)
	}
}

// bucket allows a few at once and then one each so often.
type bucket struct {
	used float64
	at   time.Time
}

func (b *bucket) take(now time.Time, burst int, each time.Duration) bool {
	b.used = max(0, b.used-max(0, float64(now.Sub(b.at)))/float64(each))
	b.at = now
	if b.used+1 > float64(burst) {
		return false
	}
	b.used++
	return true
}

func (h *Hub) say(p *person, text string, now time.Time) error {
	if text = Clean(text, MaxChat); text == "" {
		return &Error{Code: ErrText}
	}
	if p.muted {
		return &Error{Code: ErrMuted}
	}
	if !now.Before(p.hush) && !p.chat.take(now, chatBurst, chatEach) {
		p.hush = now.Add(chatHush)
	}
	if now.Before(p.hush) {
		return wait(p.hush.Sub(now))
	}
	h.event(h.by(EvChat, p, text), now)
	return nil
}

func wait(d time.Duration) error { return &Error{Code: ErrWait, Wait: int(math.Ceil(d.Seconds()))} }

// Clean makes a text of somebody else fit to be shown: one line, at most so many letters, without the marks that turn
// text around, characters that show nothing, or piles of accents. What is too long is cut.
func Clean(s string, most int) string {
	if len(s) > 16*most { // no need to look at the rest
		s = s[:16*most]
	}
	var b strings.Builder
	n, marks, space := 0, 0, false
	for _, r := range s {
		blank := unicode.IsSpace(r) || r == 0x2800 || r == 0x3164 || r == 0xFFA0 || r == 0x115F || r == 0x1160
		switch {
		case blank:
			space = n > 0
			continue
		case r == unicode.ReplacementChar || !unicode.IsGraphic(r):
			continue
		case unicode.Is(unicode.M, r):
			if marks++; marks > 2 || n == 0 {
				continue
			}
		default:
			marks = 0
		}
		if space {
			if n+2 > most {
				break
			}
			b.WriteByte(' ')
			n, space = n+1, false
		}
		if n == most {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// CleanName is Clean for the name of a person, who always has one.
func CleanName(s string) string {
	if s = Clean(s, MaxName); s == "" {
		return "Jogador"
	}
	return s
}

func validID(id string) bool {
	if len(id) != 64 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
