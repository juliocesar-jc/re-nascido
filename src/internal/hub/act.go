package hub

import (
	"slices"
	"time"
)

// Things to do. The words in brackets are the fields of Act each one uses.
const (
	Say     = "say"     // [Text]
	Ready   = "ready"   // [On]
	Choose  = "choose"  // [Vote Choice]
	Report  = "report"  // [Link] measured on the PC of who sends it
	Present = "profile" // [Profile]
	Leave   = "leave"
	Playing = "playing" // [On] their game is open; where in it, only the server of the game knows

	Accept = "accept" // [ID]
	Refuse = "refuse" // [ID]
	Mute   = "mute"   // [ID On] for everybody
	Kick   = "kick"   // [ID Text] may return after 5 minutes
	Lock   = "lock"   // [On]
	Call   = "call"   // everybody to the match

	BanThem  = "ban"    // [ID For Text] also to change the time of who is banned
	Unban    = "unban"  // [ID]
	MakeHelp = "helper" // [ID On]
	MakeHeir = "heir"   // [ID] who takes over if this PC drops; "" = nobody
	Ask      = "ask"    // [Text Options Seconds] a vote
	Zero     = "reset_score"
	Change   = "settings" // [Settings]
	Shut     = "close"
)

// needs is the least role for each thing.
var needs = map[string]string{
	Say: Member, Ready: Member, Choose: Member, Report: Member, Present: Member, Leave: Member, Playing: Member,
	Accept: Helper, Refuse: Helper, Mute: Helper, Kick: Helper, Lock: Helper, Call: Helper,
	BanThem: Host, Unban: Host, MakeHelp: Host, MakeHeir: Host, Ask: Host, Zero: Host, Change: Host, Shut: Host,
}

var rank = map[string]int{Member: 1, Helper: 2, Host: 3}

// May tells whether a role can do something, for the screens to know what to show. Do checks it again.
func May(role, do string) bool {
	return rank[role] > 0 && rank[needs[do]] > 0 && rank[role] >= rank[needs[do]]
}

// How long a ban lasts.
const (
	Hour    = "hour"
	Day     = "day"
	Forever = "forever"
)

// Act is one thing somebody does.
type Act struct {
	Do       string    `json:"do"`
	ID       string    `json:"id,omitempty"`
	Text     string    `json:"text,omitempty"`
	On       bool      `json:"on,omitempty"`
	For      string    `json:"for,omitempty"`
	Options  []string  `json:"options,omitempty"`
	Seconds  int       `json:"seconds,omitempty"`
	Vote     uint64    `json:"vote,omitempty"`
	Choice   int       `json:"choice,omitempty"`
	Link     *Link     `json:"link,omitempty"`
	Profile  *Profile  `json:"profile,omitempty"`
	Settings *Settings `json:"-"` // it holds the password: only on the PC of who hosts
}

// Do does something in the name of by. The error is always an *Error.
func (h *Hub) Do(by string, a Act) error {
	now := h.enter()
	defer h.exit()
	me := h.people[by]
	role := h.role(me)
	switch {
	case needs[a.Do] == "":
		return &Error{Code: ErrUnknown}
	case a.Do == Leave && me != nil && me.state != "" && role != Host: // also from the queue
		h.out(me, now)
		h.settle(now)
		return nil
	case role == "":
		return &Error{Code: ErrNotHere}
	case a.Do == Leave || !May(role, a.Do): // who hosts closes instead
		return &Error{Code: ErrNotAllowed}
	}
	if role != Host {
		h.here(me, now)
	}
	if slices.Contains([]string{Ready, Choose, Report, Present, Playing}, a.Do) && !me.moves.take(now, movesBurst, movesEach) {
		return wait(movesEach)
	}
	switch a.Do {
	case Say:
		return h.say(me, a.Text, now)
	case Ready:
		if me.ready != a.On {
			if me.ready = a.On; a.On {
				h.line(EvReady, me, "", now)
			}
			h.checkReady(now)
			h.bump()
		}
	case Choose:
		return h.choose(me, a.Vote, a.Choice)
	case Report:
		if a.Link == nil {
			return &Error{Code: ErrUnknown}
		}
		h.measured(me, *a.Link)
	case Present:
		if a.Profile == nil {
			return &Error{Code: ErrUnknown}
		}
		if pr := h.named(me, *a.Profile); pr != me.Profile {
			me.Profile = pr
			h.bump()
		}
	case Playing:
		if me.playing != a.On {
			me.playing = a.On
			h.bump()
		}
	case Accept, Refuse:
		return h.reply(a.ID, a.Do == Accept, now)
	case Lock:
		if h.owes && !a.On {
			return &Error{Code: ErrNeedsPassword}
		}
		if h.set.Locked != a.On {
			h.set.Locked = a.On
			h.bump()
			h.settle(now)
		}
	case Call:
		if d := callEach - now.Sub(h.called); d > 0 && !h.called.IsZero() {
			return wait(d)
		}
		h.called = now
		h.event(h.by(EvCall, me, ""), now)
	case Ask:
		return h.ask(me, a, now)
	case Zero:
		clear(h.score)
		h.matches = 0
		h.bump()
	case Change:
		if a.Settings == nil {
			return &Error{Code: ErrUnknown}
		}
		if err := h.change(*a.Settings); err != nil {
			return err
		}
		h.settle(now)
	case Shut:
		h.shut()
	default:
		return h.against(me, role, a, now)
	}
	return nil
}

// against is what one person does to another.
func (h *Hub) against(me *person, role string, a Act, now time.Time) error {
	if a.Do == MakeHeir && a.ID == "" {
		h.heir = ""
		h.bump()
		return nil
	}
	if a.Do == Unban {
		if found, saved := h.cfg.Bans.remove(a.ID); !found {
			return &Error{Code: ErrGone}
		} else if !saved {
			return &Error{Code: ErrNotSaved}
		}
		h.bump()
		return nil
	}
	p := h.people[a.ID]
	b, banned := h.cfg.Bans.find(a.ID, now)
	if p == nil && !(a.Do == BanThem && banned) {
		return &Error{Code: ErrGone}
	}
	// nobody acts on themselves or on who hosts, and a helper not on another helper
	if p == me || p != nil && (p.id == h.cfg.ID || role == Helper && p.helper) {
		return &Error{Code: ErrNotAllowed}
	}
	switch a.Do {
	case Mute:
		p.muted = a.On
	case Kick:
		if p.state == "" {
			return &Error{Code: ErrGone}
		}
		p.helper = false
		h.sendAway(p, WhyKicked, a.Text, kickedFor, now)
	case BanThem:
		until := int64(0)
		switch a.For {
		case Hour:
			until = now.Add(time.Hour).Unix()
		case Day:
			until = now.Add(24 * time.Hour).Unix()
		case Forever:
		default:
			return &Error{Code: ErrUnknown}
		}
		name := b.Name
		if p != nil {
			name = p.Name
			p.helper, p.accepted, p.brought = false, false, false
			h.out(p, now)
		}
		saved := h.cfg.Bans.add(Ban{ID: a.ID, Name: name, Reason: Clean(a.Text, MaxReason), By: me.Name, At: now.Unix(), Until: until}, now)
		h.bump()
		h.settle(now)
		if !saved {
			return &Error{Code: ErrNotSaved}
		}
	case MakeHelp:
		if a.On && p.state != In {
			return &Error{Code: ErrGone}
		}
		p.helper = a.On
	case MakeHeir:
		if p.state != In {
			return &Error{Code: ErrGone}
		}
		h.heir = p.id
	}
	h.bump()
	return nil
}

func (h *Hub) sendAway(p *person, why, reason string, d time.Duration, now time.Time) {
	p.until, p.why, p.reason, p.brought = now.Add(d), why, Clean(reason, MaxReason), false
	h.out(p, now)
	h.settle(now)
}

// reply answers a request to come in. A yes counts even with the server locked.
func (h *Hub) reply(id string, yes bool, now time.Time) error {
	p := h.people[id]
	if p == nil || p.state != Waiting {
		return &Error{Code: ErrGone}
	}
	if !yes {
		h.sendAway(p, WhyNo, "", refusedFor, now)
		return nil
	}
	if p.outside {
		h.out(p, now)
		p.accepted, p.invited = true, true
		return nil
	}
	p.accepted, p.invited = true, true
	h.enqueue(p, now) // it is short: only who got a yes goes past the limit
	h.settle(now)
	return nil
}

// checkReady tells once that everybody is ready, and not again before readyEach: the last one may be playing with the
// button. Who hosts is not counted, they are who calls.
func (h *Hub) checkReady(now time.Time) {
	ready, of := h.readiness()
	all := of > 0 && ready == of
	if all && !h.allReady {
		if !h.readyAt.IsZero() && now.Sub(h.readyAt) < readyEach {
			return // Tick comes back to it
		}
		h.readyAt = now
		h.event(Event{Kind: EvAllReady}, now)
	}
	h.allReady = all
}

func (h *Hub) readiness() (ready, of int) {
	for _, p := range h.people {
		if p.state == In && p.id != h.cfg.ID && p.dropped.IsZero() {
			if of++; p.ready {
				ready++
			}
		}
	}
	return
}

// Votes.

type vote struct {
	id       uint64
	by       string
	question string
	options  []string
	ends     time.Time
	over     bool
	ballots  map[string]Ballot
}

const (
	voteMin = 10
	voteMax = 120
)

func (h *Hub) ask(me *person, a Act, now time.Time) error {
	if h.vote != nil && !h.vote.over {
		return &Error{Code: ErrVoteOpen}
	}
	v := &vote{by: me.Name, question: Clean(a.Text, MaxQuestion), ends: now.Add(time.Duration(a.Seconds) * time.Second), ballots: map[string]Ballot{}}
	if v.question == "" || len(a.Options) < 2 || len(a.Options) > MaxOptions || a.Seconds < voteMin || a.Seconds > voteMax {
		return &Error{Code: ErrBadVote}
	}
	for _, o := range a.Options {
		if o = Clean(o, MaxOption); o == "" || slices.Contains(v.options, o) {
			return &Error{Code: ErrBadVote}
		}
		v.options = append(v.options, o)
	}
	h.votes++
	v.id = h.votes
	h.vote = v
	h.event(h.by(EvVote, me, v.question), now)
	return nil
}

func (h *Hub) choose(me *person, id uint64, choice int) error {
	v := h.vote
	if v == nil || v.over || v.id != id {
		return &Error{Code: ErrGone}
	}
	if choice < 0 || choice >= len(v.options) {
		return &Error{Code: ErrBadVote}
	}
	if b, ok := v.ballots[me.id]; !ok || b.Choice != choice {
		v.ballots[me.id] = Ballot{me.id, me.Name, choice}
		h.bump()
	}
	return nil
}

func (h *Hub) tickVote(now time.Time) {
	v := h.vote
	switch {
	case v == nil || now.Before(v.ends):
	case !v.over:
		v.over = true
		text := ""
		if w := v.winner(); w >= 0 {
			text = v.options[w]
		}
		h.event(Event{Kind: EvResult, Text: text}, now)
	case now.Sub(v.ends) >= resultStays:
		h.vote = nil
		h.bump()
	}
}

// winner is the answer with the most votes, -1 = there is none.
func (v *vote) winner() int {
	n := make([]int, len(v.options))
	for _, b := range v.ballots {
		n[b.Choice]++
	}
	best := slices.Max(n)
	first := slices.Index(n, best)
	if best == 0 || slices.Contains(n[first+1:], best) {
		return -1
	}
	return first
}
