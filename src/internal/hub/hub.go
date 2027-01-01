// Package hub is the server of friends: who is in, who waits, who may do what, the chat, the votes. The launcher of who
// hosts keeps one Hub for as long as the server is open. It knows nothing of screens, network or game: who calls it says
// who is speaking (proved by internal/hub/hubhttp for the people on other PCs) and gets back what that person may see.
//
// Everything a role may do is decided here (see needs), never on the PC of who asks.
package hub

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	Seats       = 6 // who hosts included
	MaxReserved = Seats - 1
	maxQueue    = 20
	maxAsking   = 12
	maxPeople   = 500 // remembered at a time, most of them gone
	maxEvents   = 200 // kept for who arrives
	maxScore    = 100

	silentAfter  = 10 * time.Second // without a question from their launcher, somebody dropped
	seatKept     = 3 * time.Minute  // for who dropped
	kickedFor    = 5 * time.Minute
	refusedFor   = 30 * time.Second
	callEach     = 10 * time.Second
	resultStays  = 15 * time.Second
	chatBurst    = 5
	chatEach     = 2 * time.Second // one more message
	chatHush     = 5 * time.Second // after too many
	linesBurst   = 6               // "joined", "left", "ready"... of one person: who toggles does not wipe the chat
	linesEach    = 15 * time.Second
	readyEach    = 15 * time.Second // "everybody is ready"
	movesBurst   = 10               // changes of one person that wake everybody: ready, votes, name, coming and going
	movesEach    = 500 * time.Millisecond
	triesEach    = 5 // wrong passwords of one key
	triesAddress = 10
	triesAll     = 60 // of everybody: from there on only known people may try
	triesFor     = 5 * time.Minute
	maxTries     = 2000
)

// Longest texts, in letters.
const (
	MaxName     = 16
	MaxServer   = 28
	MaxWelcome  = 200
	MaxChat     = 120
	MaxReason   = 80
	MaxQuestion = 60
	MaxOption   = 24
	MaxPassword = 64
	MinListed   = 8 // for the password of a public server: see listing.Card.JoinCode
	MaxOptions  = 4
	Colors      = 8
)

// Secret is a text that does not show itself when it is printed by mistake.
type Secret string

func (Secret) Format(f fmt.State, _ rune) { io.WriteString(f, "***") }

// Settings are what who hosts chooses. All of it can change with the server open.
type Settings struct {
	Name     string
	Welcome  string
	Public   bool
	Password *Secret // nil = as it is, "" = none. A private server needs one
	Confirm  bool    // public only: people never seen before wait for a yes
	Reserved int     // seats only friends may take
	Locked   bool    // nobody new
}

// Profile is how a person chose to be seen.
type Profile struct {
	Name     string `json:"name"`
	Color    int    `json:"color,omitempty"`
	Favorite string `json:"favorite,omitempty"` // character
}

func (p Profile) clean() Profile {
	return Profile{CleanName(p.Name), color(p.Color), Clean(p.Favorite, MaxName)}
}

func color(n int) int { return max(0, min(n, Colors-1)) }

// Config is what a Hub needs from the launcher.
type Config struct {
	ID       string // public key of who hosts
	Me       Profile
	Settings Settings
	Bans     *Bans // nil = none, and new ones are forgotten with the server
	// Who tells whether a key is of somebody known (enters without a yes) and of a friend (may take a reserved seat).
	Who func(id string) (known, friend bool)
	// Barred tells whether who hosts never wants to see somebody, and is asked before anything else. It must not call the
	// Hub. nil = nobody.
	Barred func(id string) bool
	// Out is called after somebody inside left, for whatever reason: their address no longer opens the game server.
	Out func(id, addr string)
	Now func() time.Time // nil = time.Now
}

// Roles.
const (
	Member = "member"
	Helper = "helper"
	Host   = "host"
)

// person is somebody seen since the server opened, here or not.
type person struct {
	Profile
	id, addr      string
	state         string // In, Queue, Waiting; "" = not here
	known, friend bool
	accepted      bool // got a yes: does not need another tonight
	invited       bool // got a yes and did not come in yet: the lock is not for them
	brought       bool // was inside before this PC took over, see Take: a reserved seat is for them too, and the lock is not
	passed        bool // knew the password
	outside       bool // asked by Knock: there is no way to talk to them yet
	helper, muted bool
	ready         bool
	playing       bool // the game is open on their PC
	where         string
	whereAt       time.Time
	link          *Link
	since         time.Time // of the state
	seen          time.Time
	waits         int       // questions waiting for news right now
	dropped       time.Time // zero = connected
	until         time.Time // may not come back before
	why, reason   string
	chat, lines   bucket
	moves         bucket
	hush          time.Time
}

// expected tells whether the lock is not for somebody.
func (p *person) expected() bool { return p != nil && (p.invited || p.brought) }

// Hub is one open server. All methods may be used from any goroutine.
type Hub struct {
	cfg Config

	mu       sync.Mutex
	set      Settings
	password string // see PasswordKey; "" = none
	short    bool   // the password is too short for a public server
	owes     bool   // it was of somebody else, and its host did not open it again yet: see Take
	people   map[string]*person
	queue    []*person
	tries    map[string]*try
	events   []Event
	lastID   uint64
	rev      uint64
	news     chan struct{} // closed when something changes
	todo     []func()      // to run without the lock
	opened   time.Time
	vote     *vote
	votes    uint64
	allReady bool
	readyAt  time.Time // when it was last told
	called   time.Time
	room     string
	loading  bool
	heir     string
	score    map[string]*Score
	matches  int
	closed   bool
}

// New opens a server.
func New(c Config) (*Hub, error) {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Bans == nil {
		c.Bans, _ = OpenBans("")
	}
	if c.Who == nil {
		c.Who = func(string) (bool, bool) { return false, false }
	}
	now := c.Now()
	h := &Hub{cfg: c, people: map[string]*person{}, tries: map[string]*try{}, score: map[string]*Score{}, news: make(chan struct{}), opened: now, rev: 1}
	if err := h.change(c.Settings); err != nil {
		return nil, err
	}
	h.people[c.ID] = &person{Profile: c.Me.clean(), id: c.ID, state: In, known: true, since: now, whereAt: now}
	return h, nil
}

// enter takes the lock and brings everything that depends on time up to date.
func (h *Hub) enter() time.Time {
	h.mu.Lock()
	now := h.cfg.Now()
	h.tick(now)
	return now
}

func (h *Hub) exit() {
	todo := h.todo
	h.todo = nil
	h.mu.Unlock()
	for _, f := range todo {
		f()
	}
}

// bump wakes everybody who waits for news.
func (h *Hub) bump() {
	h.rev++
	close(h.news)
	h.news = make(chan struct{})
}

// Tick makes time pass when nobody asks anything. Once a second or more often.
func (h *Hub) Tick() { h.enter(); h.exit() }

func (h *Hub) tick(now time.Time) {
	if h.closed {
		return
	}
	for _, p := range h.people {
		if p.id == h.cfg.ID || p.state == "" || p.waits > 0 || now.Sub(p.seen) <= silentAfter {
			continue
		}
		switch {
		case p.state != In:
			h.out(p, now)
		case p.dropped.IsZero():
			p.dropped = now
			h.line(EvDropped, p, "", now)
			h.bump()
		case now.Sub(p.dropped) >= seatKept:
			h.out(p, now)
		}
	}
	h.tickVote(now)
	h.settle(now)
	h.checkReady(now)
}

// Close ends the server and erases what was said. Who is waiting for news learns it at once.
func (h *Hub) Close() {
	h.enter()
	defer h.exit()
	h.shut()
}

func (h *Hub) shut() {
	if h.closed {
		return
	}
	for _, p := range h.people {
		if p.state == In && p.id != h.cfg.ID {
			h.gone(p)
		}
	}
	h.closed = true
	h.people, h.queue, h.events, h.vote, h.tries, h.score = map[string]*person{}, nil, nil, nil, map[string]*try{}, map[string]*Score{}
	h.room, h.heir, h.password = "", "", ""
	h.bump()
}

func (h *Hub) gone(p *person) {
	if out, id, addr := h.cfg.Out, p.id, p.addr; out != nil {
		h.todo = append(h.todo, func() { out(id, addr) })
	}
}

// change applies new settings.
func (h *Hub) change(s Settings) error {
	key, short, owes := h.password, h.short, h.owes
	if s.Password != nil {
		short = utf8.RuneCountInString(strings.TrimSpace(string(*s.Password))) < MinListed
		if key = ""; *s.Password != "" {
			key = PasswordKey(string(*s.Password), h.cfg.ID)
			if key == "" {
				return &Error{Code: ErrText}
			}
		}
	}
	if owes && s.Password != nil && (key != "" || s.Public) {
		owes, s.Locked = false, false
	}
	s.Password = nil
	if (!s.Public || owes) && key == "" && !(owes && s.Locked) {
		return &Error{Code: ErrNeedsPassword}
	}
	if s.Public && key != "" && short {
		return &Error{Code: ErrShort}
	}
	if s.Name = Clean(s.Name, MaxServer); s.Name == "" {
		return &Error{Code: ErrText}
	}
	s.Welcome = Clean(s.Welcome, MaxWelcome)
	s.Reserved = max(0, min(s.Reserved, MaxReserved))
	if key != h.password {
		for _, p := range h.people {
			p.passed = false
		}
		clear(h.tries)
	}
	other := key != h.password
	h.set, h.password, h.short, h.owes = s, key, short, owes
	h.sift(other)
	h.bump()
	return nil
}

// sift looks again at who is not in yet, after the settings changed: nobody comes in without the yes or the password that
// is asked for now. other = there is another password, or none. Who got a yes keeps it.
func (h *Hub) sift(other bool) {
	now := h.cfg.Now()
	for _, p := range append(h.in(Waiting), h.queue...) {
		switch {
		case p.accepted:
		case other && h.password != "": // their launcher asks for the place again, and hears that there is a password
			h.out(p, now)
		case p.state == Queue && h.asks(p):
			h.queue = slices.DeleteFunc(h.queue, func(q *person) bool { return q == p })
			p.state, p.since = Waiting, now
		}
	}
}

// Again asks Config.Who about everybody here once more: who became a friend does not have to come in again for it.
func (h *Hub) Again() {
	type who struct{ known, friend bool }
	all := map[string]who{}
	h.enter()
	for _, p := range h.people {
		if p.state != "" && p.id != h.cfg.ID {
			all[p.id] = who{}
		}
	}
	h.exit()
	for id := range all {
		known, friend := h.cfg.Who(id)
		all[id] = who{known, friend}
	}
	now := h.enter()
	defer h.exit()
	for id, x := range all {
		if p := h.people[id]; p != nil {
			p.known, p.friend = x.known, x.friend
		}
	}
	h.settle(now)
}

// PasswordKey is what who joins sends instead of the password: it only serves for the server of that host, and going
// back from it to the password is slow. "" = this cannot be a password.
func PasswordKey(password, host string) string {
	password = strings.TrimSpace(password)
	if password == "" || !utf8.ValidString(password) || utf8.RuneCountInString(password) > MaxPassword {
		return ""
	}
	k, err := pbkdf2.Key(sha256.New, password, []byte("RE-NASCIDO server password\n"+host), 200_000, 32)
	if err != nil {
		return ""
	}
	return hex.EncodeToString(k)
}

// Proof shows that somebody knows the password without saying it, and is good for one conversation only: Text is what both
// sides know about that conversation (who hosts, who asks, the place and the keys they made for it).
type Proof struct{ Text, Sum []byte }

// Prove makes the Sum of a Proof. key comes from PasswordKey.
func Prove(key string, text []byte) []byte {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte("RE-NASCIDO password proof v1\n"))
	m.Write(text)
	return m.Sum(nil)
}

// role of somebody inside, "" = they are not.
func (h *Hub) role(p *person) string {
	switch {
	case p == nil || p.state != In:
		return ""
	case p.id == h.cfg.ID:
		return Host
	case p.helper:
		return Helper
	}
	return Member
}

// inside is everybody with a seat, who hosts first and then in the order they came.
func (h *Hub) inside() []*person { return h.in(In) }

func (h *Hub) in(state string) []*person {
	var r []*person
	for _, p := range h.people {
		if p.state == state {
			r = append(r, p)
		}
	}
	slices.SortFunc(r, func(a, b *person) int {
		switch {
		case a.id == h.cfg.ID:
			return -1
		case b.id == h.cfg.ID:
			return 1
		}
		if c := a.since.Compare(b.since); c != 0 {
			return c
		}
		return strings.Compare(a.id, b.id)
	})
	return r
}

// out takes somebody away, wherever they were.
func (h *Hub) out(p *person, now time.Time) {
	if p.state == "" || p.id == h.cfg.ID {
		return
	}
	if p.state == In {
		h.line(EvLeft, p, "", now)
		h.gone(p)
		if h.vote != nil && !h.vote.over {
			delete(h.vote.ballots, p.id)
		}
		if h.heir == p.id {
			h.heir = ""
		}
	}
	h.queue = slices.DeleteFunc(h.queue, func(q *person) bool { return q == p })
	p.state, p.ready, p.invited, p.outside, p.link, p.where, p.dropped, p.since = "", false, false, false, nil, "", time.Time{}, now
	h.bump()
}

// settle seats who may be seated: the first of the queue for whom there is room.
func (h *Hub) settle(now time.Time) {
	for _, p := range h.in(Waiting) {
		if !p.outside && !h.set.Locked && !h.asks(p) && len(h.queue) < maxQueue {
			h.enqueue(p, now)
		}
	}
	for i := 0; i < len(h.queue); {
		p := h.queue[i]
		if h.set.Locked && !p.expected() || !h.fits(p) {
			i++
			continue
		}
		h.queue = slices.Delete(h.queue, i, i+1)
		p.state, p.since, p.invited, p.where, p.whereAt = In, now, false, "", now
		h.line(EvJoined, p, "", now)
		h.bump()
	}
}

func (h *Hub) enqueue(p *person, now time.Time) {
	p.state, p.since = Queue, now
	h.queue = append(h.queue, p)
	h.bump()
}

// asks tells whether somebody needs a yes.
func (h *Hub) asks(p *person) bool { return h.set.Public && h.set.Confirm && !p.known && !p.accepted }

// fits tells whether there is a seat for somebody. The reserved ones that no friend took yet are not for the others.
func (h *Hub) fits(p *person) bool {
	free, kept := Seats, h.set.Reserved
	for _, q := range h.people {
		if q.state == In {
			free--
			if q.friend {
				kept--
			}
		}
	}
	return (p.friend || p.brought) && free > 0 || free > max(0, kept)
}

// Inside tells whether an address belongs to somebody with a seat. The game server asks it for each connection.
func (h *Hub) Inside(addr string) bool {
	h.enter()
	defer h.exit()
	for _, p := range h.people {
		if p.state == In && p.addr == addr && addr != "" {
			return true
		}
	}
	return false
}

// Addresses is where each person inside is, by key. For the launcher of who hosts only: it is in nothing the others get.
func (h *Hub) Addresses() map[string]string {
	h.enter()
	defer h.exit()
	r := map[string]string{}
	for _, p := range h.inside() {
		if p.addr != "" {
			r[p.id] = p.addr
		}
	}
	return r
}

// Here is everybody who has a connection to this PC, the ones who wait included: whose each address is.
func (h *Hub) Here() map[string]string {
	h.enter()
	defer h.exit()
	r := map[string]string{}
	for _, p := range h.people {
		if p.state != "" && !p.outside && p.addr != "" {
			r[p.addr] = p.id
		}
	}
	return r
}

// remember is the record of a person, made if there is none; nil = there are too many already.
func (h *Hub) remember(id string) *person {
	if p := h.people[id]; p != nil {
		return p
	}
	if len(h.people) >= maxPeople {
		now := h.cfg.Now()
		var oldest *person
		for _, p := range h.people {
			if p.state == "" && !p.helper && !p.muted && !p.accepted && !now.Before(p.until) && (oldest == nil || p.since.Before(oldest.since)) {
				oldest = p
			}
		}
		if oldest == nil {
			return nil
		}
		delete(h.people, oldest.id)
	}
	p := &person{id: id}
	h.people[id] = p
	return p
}

// try counts wrong passwords.
type try struct {
	n     int
	until time.Time
}

// left is how many wrong passwords somebody may still send, and when they may again.
func (h *Hub) left(id, addr string, known bool, now time.Time) (int, time.Time) {
	left, until := triesEach, now
	check := func(key string, limit int) {
		if t := h.tries[key]; t != nil && now.Before(t.until) {
			if left = min(left, limit-t.n); left <= 0 && t.until.After(until) {
				until = t.until
			}
		}
	}
	check("k"+id, triesEach)
	if addr != "" {
		check("a"+addr, triesAddress)
	}
	if !known {
		check("*", triesAll)
	}
	return max(0, left), until
}

func (h *Hub) wrong(id, addr string, now time.Time) {
	for k, t := range h.tries {
		if !now.Before(t.until) {
			delete(h.tries, k)
		}
	}
	for _, k := range []string{"k" + id, "a" + addr, "*"} {
		if k == "a" { // nobody knows where they are yet
			continue
		}
		t := h.tries[k]
		if t == nil {
			if t = (&try{}); len(h.tries) < maxTries || k == "*" { // when it is full, the count of everybody still holds
				h.tries[k] = t
			}
		}
		if t.until.IsZero() || k != "*" { // of one person it counts from the last one, of everybody from the first
			t.until = now.Add(triesFor)
		}
		t.n++
	}
}

// pass checks a password, sent or not, that is right or not. nil = they may go on.
func (h *Hub) pass(id, addr string, known, sent, right bool, now time.Time) *Answer {
	left, until := h.left(id, addr, known, now)
	switch {
	case left == 0:
		return &Answer{State: Password, Until: until.Unix()}
	case !sent:
		return &Answer{State: Password, Left: left}
	case right:
		delete(h.tries, "k"+id)
		return nil
	}
	h.wrong(id, addr, now)
	a := &Answer{State: Password, Wrong: true}
	if a.Left, until = h.left(id, addr, known, now); a.Left == 0 {
		a.Until = until.Unix()
	}
	return a
}

// Join is somebody asking to come in, or saying again that they are here. pass comes from PasswordKey. It can be asked
// again at any time: it never makes somebody lose their place.
func (h *Hub) Join(id string, pr Profile, addr, pass string) Answer {
	known, friend := h.cfg.Who(id)
	now := h.enter()
	defer h.exit()
	p, no := h.bar(id, now)
	if no != nil {
		return *no
	}
	passed := false
	if p == nil || p.state == "" || p.outside {
		if h.set.Locked && !p.expected() {
			return Answer{State: Refused, Why: WhyLocked}
		}
		if h.password != "" && (p == nil || !p.passed) {
			if no := h.pass(id, addr, known, pass != "", subtle.ConstantTimeCompare([]byte(pass), []byte(h.password)) == 1, now); no != nil {
				return *no
			}
			passed = true
		}
	}
	if p = h.remember(id); p == nil {
		return Answer{State: Refused, Why: WhyBusy}
	}
	p.passed = p.passed || passed
	if p.state == "" && !p.moves.take(now, movesBurst, movesEach) {
		return Answer{State: Refused, Why: WhyBusy}
	}
	p.known, p.friend = known, friend
	h.met(p, pr, addr, now)
	// one PC, one person: the game server tells people apart by their address
	for _, q := range h.people {
		if q != p && q.addr == addr && addr != "" && q.id != h.cfg.ID {
			h.out(q, now)
		}
	}
	if p.state == "" || p.outside {
		p.outside = false
		if h.asks(p) {
			if p.state == "" && !h.makeRoom(now) {
				return Answer{State: Refused, Why: WhyBusy}
			}
			if p.state == "" {
				p.state, p.since = Waiting, now
			}
			h.bump()
		} else {
			if len(h.queue) >= maxQueue {
				h.out(p, now)
				return Answer{State: Refused, Why: WhyFull}
			}
			h.enqueue(p, now)
			h.settle(now)
		}
	}
	return h.answer(p, now)
}

// Knock is somebody who used the code of the server and has no way to talk to it yet: the address of this PC is only
// given after the answer is Come. With a password they have to prove it here (nil = they did not); the tries are the same
// ones of Join. Ask it again every few seconds while they wait; who stops asking stops waiting.
func (h *Hub) Knock(id string, pr Profile, proof *Proof) Answer {
	known, friend := h.cfg.Who(id)
	now := h.enter()
	defer h.exit()
	p, no := h.bar(id, now)
	if no != nil {
		return *no
	}
	if p != nil && p.state != "" && !p.outside {
		p.seen = now
		return Answer{State: Come}
	}
	if h.set.Locked && !p.expected() && (p == nil || !p.outside) {
		return Answer{State: Refused, Why: WhyLocked}
	}
	passed := false
	if h.password != "" && (p == nil || !p.passed) {
		right := proof != nil && hmac.Equal(proof.Sum, Prove(h.password, proof.Text))
		if no := h.pass(id, "", known, proof != nil, right, now); no != nil {
			return *no
		}
		passed = true
	}
	if p.expected() {
		p.passed = p.passed || passed
		return Answer{State: Come}
	}
	if p = h.remember(id); p == nil {
		return Answer{State: Refused, Why: WhyBusy}
	}
	p.known, p.friend, p.passed = known, friend, p.passed || passed
	h.met(p, pr, p.addr, now)
	if !h.asks(p) {
		if p.outside {
			h.out(p, now)
		}
		return Answer{State: Come}
	}
	if p.state == "" {
		if !h.makeRoom(now) {
			return Answer{State: Refused, Why: WhyBusy}
		}
		p.state, p.since, p.outside = Waiting, now, true
		h.bump()
	}
	return Answer{State: Waiting}
}

// makeRoom lets one more person wait for a yes. When there are too many, the stranger who waits for longest gives their
// place: a row of requests with nobody behind them does not keep everybody else out. false = they are all friends.
func (h *Hub) makeRoom(now time.Time) bool {
	all := h.in(Waiting)
	if len(all) < maxAsking {
		return true
	}
	i := slices.IndexFunc(all, func(p *person) bool { return !p.known && !p.friend })
	if i < 0 {
		return false
	}
	h.sendAway(all[i], WhyBusy, "", refusedFor, now)
	return true
}

// bar finds who may not even ask.
func (h *Hub) bar(id string, now time.Time) (*person, *Answer) {
	switch {
	case h.closed:
		return nil, &Answer{State: Refused, Why: WhyClosed}
	case !validID(id) || id == h.cfg.ID:
		return nil, &Answer{State: Refused, Why: WhyBad}
	}
	if h.cfg.Barred != nil && h.cfg.Barred(id) {
		return nil, &Answer{State: Refused, Why: WhyNo}
	}
	if b, ok := h.cfg.Bans.find(id, now); ok {
		return nil, &Answer{State: Refused, Why: WhyBanned, Reason: b.Reason, Until: b.Until}
	}
	p := h.people[id]
	if p != nil && now.Before(p.until) {
		return nil, &Answer{State: Refused, Why: p.why, Reason: p.reason, Until: p.until.Unix()}
	}
	return p, nil
}

// met notes that somebody is here now.
func (h *Hub) met(p *person, pr Profile, addr string, now time.Time) {
	if pr = h.named(p, pr); p.Name != "" && pr != p.Profile && !p.moves.take(now, movesBurst, movesEach) {
		pr = p.Profile
	}
	if p.Profile != pr || p.addr != addr {
		if p.state == In && p.addr != addr {
			h.gone(p) // the address they had is no longer theirs
		}
		p.Profile, p.addr = pr, addr
		h.bump()
	}
	h.here(p, now)
}

// named is a clean profile whose name nobody else here has, so that one person does not pass for another.
func (h *Hub) named(p *person, pr Profile) Profile {
	pr = pr.clean()
	name := pr.Name
	for n := 2; ; n++ {
		taken := false
		for _, q := range h.people {
			taken = taken || q != p && q.state != "" && strings.EqualFold(q.Name, pr.Name)
		}
		if !taken {
			return pr
		}
		end := fmt.Sprintf(" (%d)", n)
		pr.Name = Clean(name, MaxName-len(end)) + end
	}
}

func (h *Hub) here(p *person, now time.Time) {
	p.seen = now
	if !p.dropped.IsZero() {
		p.dropped = time.Time{}
		h.line(EvBack, p, "", now)
		h.bump()
	}
}

// answer is how things are for somebody.
func (h *Hub) answer(p *person, now time.Time) Answer {
	a := Answer{State: p.state}
	switch p.state {
	case "":
		a.State = Out
	case Queue:
		a.Place = slices.Index(h.queue, p) + 1
	}
	return a
}

// Where notes where the game of somebody is (see lobby.Presence). Only the launcher of who hosts knows it.
func (h *Hub) Where(id, state string) {
	now := h.enter()
	defer h.exit()
	p := h.people[id]
	if p == nil || p.state != In || p.where == state || !slices.Contains([]string{"", "menu", "queue", "room", "match", "silent", "left", "dropped"}, state) {
		return
	}
	if p.where == "match" {
		p.ready = false // for the next one they say it again
	}
	p.where, p.whereAt = state, now
	h.bump()
}

// Link notes how the connection of somebody is, measured on the side of who hosts.
func (h *Hub) Link(id string, l Link) {
	h.enter()
	defer h.exit()
	if p := h.people[id]; p != nil && p.state == In {
		h.measured(p, l)
	}
}

func (h *Hub) measured(p *person, l Link) {
	l = l.clean()
	if p.link == nil || *p.link != l {
		p.link = &l
		h.bump()
	}
}

// Loading notes that the match of who hosts did not put anybody on the map yet: they are choosing who to play with.
func (h *Hub) Loading(on bool) {
	h.enter()
	defer h.exit()
	if h.loading != on {
		h.loading = on
		h.bump()
	}
}

// Room notes the password of the room open in the game, "" = none.
func (h *Hub) Room(code string) {
	now := h.enter()
	defer h.exit()
	if h.closed || code == h.room || code != "" && !validRoom(code) {
		return
	}
	if h.room = code; code != "" {
		h.event(Event{Kind: EvRoom}, now)
	}
	h.bump()
}

func validRoom(s string) bool {
	for i, c := range s {
		if !(i < 4 && c >= '0' && c <= '9' || i == 4 && c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return len(s) == 4 || len(s) == 5
}

// Match adds one match to the score of the night: the points of each person, and who won ("" = nobody here).
func (h *Hub) Match(winner string, points map[string]int) {
	h.enter()
	defer h.exit()
	if h.closed {
		return
	}
	h.matches++
	for id, n := range points {
		p, s := h.people[id], h.score[id]
		if p == nil || s == nil && len(h.score) >= maxScore {
			continue
		}
		if s == nil {
			s = &Score{ID: id}
			h.score[id] = s
		}
		s.Name = p.Name
		s.Points += n
		if id == winner {
			s.Wins++
		}
	}
	h.bump()
}

// Bans is the list of who may not come in, for the screen of who hosts.
func (h *Hub) Bans() []Ban { return h.cfg.Bans.all(h.cfg.Now()) }
