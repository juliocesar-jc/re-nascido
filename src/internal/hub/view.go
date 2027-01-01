package hub

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"
)

// Card is what anybody may know of a server before coming in. A private one says only that it needs a password.
type Card struct {
	Name     string `json:"name,omitempty"`
	Host     string `json:"host,omitempty"`
	Players  int    `json:"players,omitempty"`
	Seats    int    `json:"seats,omitempty"`
	Queue    int    `json:"queue,omitempty"`
	Where    string `json:"where,omitempty"` // the game of who hosts, see lobby.Presence
	Public   bool   `json:"public,omitempty"`
	Password bool   `json:"password,omitempty"`
	Confirm  bool   `json:"confirm,omitempty"`
	Locked   bool   `json:"locked,omitempty"`
}

// Card is for lists: list only what is Public.
func (h *Hub) Card() Card {
	h.enter()
	defer h.exit()
	if h.closed || !h.set.Public {
		return Card{Password: !h.closed && !h.owes} // with owes there is none: who was inside comes back without it
	}
	me := h.people[h.cfg.ID]
	return Card{h.set.Name, me.Name, len(h.inside()), Seats, len(h.queue), me.where, true, h.password != "", h.set.Confirm, h.set.Locked}
}

// Server is the settings as everybody inside sees them.
type Server struct {
	Name     string `json:"name"`
	Welcome  string `json:"welcome,omitempty"`
	Public   bool   `json:"public"`
	Password bool   `json:"password"` // there is one
	Confirm  bool   `json:"confirm"`
	Locked   bool   `json:"locked"`
	Reserved int    `json:"reserved"`
	Seats    int    `json:"seats"`
	Since    int64  `json:"since"`
	Owes     bool   `json:"owes,omitempty"` // somebody took it over: Locked and not Public until they make it public or set a password
}

// Someone is a person inside.
type Someone struct {
	Profile
	ID      string `json:"id"`
	Role    string `json:"role"`
	Ready   bool   `json:"ready"`
	Muted   bool   `json:"muted"`             // for everybody
	Dropped int64  `json:"dropped,omitempty"` // unix time; the seat is kept for 3 minutes
	Where   string `json:"where,omitempty"`
	Since   int64  `json:"since,omitempty"`   // of Where
	Playing bool   `json:"playing,omitempty"` // the game is open: without Where, it did not get past its title screen yet
	Link    *Link  `json:"link,omitempty"`    // nil = not measured yet
}

// Asker is a person who is not inside yet.
type Asker struct {
	Profile
	ID    string `json:"id"`
	Since int64  `json:"since"`
}

// Ballot is the vote of one person.
type Ballot struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Choice int    `json:"choice"`
}

// Vote is the one going on, or the last one for a while after it ended.
type Vote struct {
	ID       uint64   `json:"id"`
	By       string   `json:"by"`
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Ballots  []Ballot `json:"ballots"`
	Left     int64    `json:"left"` // ms, when this was sent: the clocks of two PCs are never the same
	Over     bool     `json:"over"`
	Winner   int      `json:"winner"` // with Over; -1 = a tie or no votes
}

// Score is what one person did since the server opened.
type Score struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Wins   int    `json:"wins"`
	Points int    `json:"points"`
}

// View is everything one person may see.
type View struct {
	Server  Server    `json:"server"`
	You     string    `json:"you"` // key
	Role    string    `json:"role"`
	Members []Someone `json:"members"` // who hosts first
	Queue   int       `json:"queue"`
	Ready   int       `json:"ready"` // of Of: who hosts and who dropped are not counted
	Of      int       `json:"of"`
	Vote    *Vote     `json:"vote,omitempty"`
	Loading bool      `json:"loading,omitempty"` // see Hub.Loading
	Room    string    `json:"room,omitempty"`    // password of the room open in the game
	Heir    string    `json:"heir,omitempty"`    // key
	Score   []Score   `json:"score,omitempty"`
	Matches int       `json:"matches,omitempty"`
	// Only for who hosts and the helpers.
	Asking []Asker `json:"asking,omitempty"`
	InLine []Asker `json:"in_line,omitempty"`
}

// Mark is how far somebody has read. The zero one asks for everything.
type Mark struct {
	Rev   uint64 `json:"rev"`
	Event uint64 `json:"event"`
}

// Update is the news. View is nil for who has no seat.
type Update struct {
	Mark   Mark    `json:"mark"` // for the next question
	Answer Answer  `json:"answer"`
	View   *View   `json:"view,omitempty"`
	Events []Event `json:"events,omitempty"`
}

// Poll waits until there is something after mark, or ctx ends, and says how things are. The screens of who hosts use it
// too, with their own key.
func (h *Hub) Poll(ctx context.Context, id string, after Mark) Update {
	for {
		now := h.enter()
		p := h.people[id]
		if p != nil && p.state != "" && id != h.cfg.ID {
			h.here(p, now)
		}
		present := p != nil && p.state != ""
		if !present || h.rev != after.Rev || ctx.Err() != nil {
			u := h.update(id, p, after, now)
			h.exit()
			return u
		}
		news := h.news
		p.waits++
		h.exit()
		select {
		case <-news:
		case <-ctx.Done():
		}
		h.mu.Lock()
		p.waits--
		p.seen = h.cfg.Now()
		h.mu.Unlock()
	}
}

func (h *Hub) update(id string, p *person, after Mark, now time.Time) Update {
	u := Update{Mark: Mark{h.rev, after.Event}}
	if p == nil || p.state == "" {
		if _, no := h.bar(id, now); no != nil {
			u.Answer = *no
		} else {
			u.Answer = Answer{State: Out}
		}
		return u
	}
	if u.Answer = h.answer(p, now); p.state != In {
		return u
	}
	if after.Event > h.lastID {
		after.Event = 0
	}
	for _, e := range h.events {
		if e.ID > after.Event {
			u.Events = append(u.Events, e)
		}
	}
	u.Mark.Event = h.lastID
	u.View = h.view(p, now)
	return u
}

func (h *Hub) view(me *person, now time.Time) *View {
	s := h.set
	v := &View{You: me.id, Role: h.role(me), Queue: len(h.queue), Room: h.room, Loading: h.loading, Heir: h.heir, Matches: h.matches,
		Server: Server{s.Name, s.Welcome, s.Public, h.password != "", s.Confirm, s.Locked, s.Reserved, Seats, h.opened.Unix(), h.owes}}
	v.Ready, v.Of = h.readiness()
	for _, p := range h.inside() {
		m := Someone{Profile: p.Profile, ID: p.id, Role: h.role(p), Ready: p.ready, Muted: p.muted, Where: p.where, Since: p.whereAt.Unix(), Playing: p.playing}
		if !p.dropped.IsZero() {
			m.Dropped = p.dropped.Unix()
		}
		if p.link != nil {
			l := *p.link
			m.Link = &l
		}
		v.Members = append(v.Members, m)
	}
	if w := h.vote; w != nil {
		v.Vote = &Vote{ID: w.id, By: w.by, Question: w.question, Options: slices.Clone(w.options), Ballots: []Ballot{},
			Left: max(0, w.ends.Sub(now).Milliseconds()), Over: w.over, Winner: -1}
		for _, b := range w.ballots {
			v.Vote.Ballots = append(v.Vote.Ballots, b)
		}
		slices.SortFunc(v.Vote.Ballots, func(a, b Ballot) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
		if w.over {
			v.Vote.Winner = w.winner()
		}
	}
	for _, x := range h.score {
		v.Score = append(v.Score, *x)
	}
	slices.SortFunc(v.Score, func(a, b Score) int {
		return cmp.Or(cmp.Compare(b.Wins, a.Wins), cmp.Compare(b.Points, a.Points), strings.Compare(a.ID, b.ID))
	})
	if v.Role != Member {
		for _, p := range h.in(Waiting) {
			v.Asking = append(v.Asking, Asker{p.Profile, p.id, p.since.Unix()})
		}
		for _, p := range h.queue {
			v.InLine = append(v.InLine, Asker{p.Profile, p.id, p.since.Unix()})
		}
	}
	return v
}

// Tidy makes news from another PC fit to be shown: who hosts is a stranger too, and may run a changed program.
func (u *Update) Tidy() {
	u.Answer.Tidy()
	// a number near the end of the count would leave no room for those of the next host
	u.Events = slices.DeleteFunc(u.Events[:min(len(u.Events), maxEvents)], func(e Event) bool { return e.ID > 1<<53 })
	for i := range u.Events {
		e := &u.Events[i]
		e.Kind, e.From = word(e.Kind), key(e.From)
		e.Name, e.Text, e.Color = Clean(e.Name, MaxName), Clean(e.Text, MaxChat), color(e.Color)
	}
	v := u.View
	if v == nil {
		return
	}
	v.Server.Name, v.Server.Welcome = Clean(v.Server.Name, MaxServer), Clean(v.Server.Welcome, MaxWelcome)
	v.You, v.Heir, v.Role = key(v.You), key(v.Heir), word(v.Role)
	v.Members = v.Members[:min(len(v.Members), Seats)]
	for i := range v.Members {
		m := &v.Members[i]
		m.ID, m.Role, m.Where = key(m.ID), word(m.Role), word(m.Where)
		if m.Profile = m.Profile.clean(); m.Link != nil {
			*m.Link = m.Link.clean()
		}
	}
	v.Asking, v.InLine = tidy(v.Asking), tidy(v.InLine)
	v.Score = v.Score[:min(len(v.Score), maxScore)]
	for i := range v.Score {
		v.Score[i].ID, v.Score[i].Name = key(v.Score[i].ID), CleanName(v.Score[i].Name)
	}
	if !validRoom(v.Room) {
		v.Room = ""
	}
	if w := v.Vote; w != nil {
		w.By, w.Question = Clean(w.By, MaxName), Clean(w.Question, MaxQuestion)
		w.Options = w.Options[:min(len(w.Options), MaxOptions)]
		for i := range w.Options {
			w.Options[i] = Clean(w.Options[i], MaxOption)
		}
		w.Ballots = slices.DeleteFunc(w.Ballots[:min(len(w.Ballots), Seats)], func(b Ballot) bool { return b.Choice < 0 || b.Choice >= len(w.Options) })
		for i := range w.Ballots {
			w.Ballots[i].ID, w.Ballots[i].Name = key(w.Ballots[i].ID), CleanName(w.Ballots[i].Name)
		}
		if w.Winner >= len(w.Options) || w.Winner < -1 {
			w.Winner = -1
		}
	}
}

// Tidy is the same for an answer or a card alone.
func (a *Answer) Tidy() {
	a.State, a.Why, a.Reason = word(a.State), word(a.Why), Clean(a.Reason, MaxReason)
}

func (c *Card) Tidy() {
	c.Name, c.Host, c.Where = Clean(c.Name, MaxServer), Clean(c.Host, MaxName), word(c.Where)
}

// word is one of the short words of this package, or a newer one that a screen can ignore.
func word(s string) string {
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c == '_') || len(s) > 16 {
			return ""
		}
	}
	return s
}

func key(id string) string {
	if !validID(id) {
		return ""
	}
	return id
}

func tidy(all []Asker) []Asker {
	all = all[:min(len(all), maxQueue+maxAsking)]
	for i := range all {
		all[i].ID, all[i].Profile = key(all[i].ID), all[i].Profile.clean()
	}
	return all
}

// Quiet is who this person does not want to read, on this PC only: nobody else learns of it. The zero one is ready.
type Quiet struct {
	mu  sync.Mutex
	ids map[string]bool
}

func (q *Quiet) Set(id string, on bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.ids == nil {
		q.ids = map[string]bool{}
	}
	if delete(q.ids, id); on {
		q.ids[id] = true
	}
}

func (q *Quiet) Has(id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.ids[id]
}

// Filter takes out what those people wrote; that they joined or left is still told.
func (q *Quiet) Filter(all []Event) []Event {
	var r []Event
	for _, e := range all {
		if e.Kind != EvChat || !q.Has(e.From) {
			r = append(r, e)
		}
	}
	return r
}
