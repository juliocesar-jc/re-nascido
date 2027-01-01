package panel

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"renascido/internal/direct"
	"renascido/internal/door"
	"renascido/internal/hub"
	"renascido/internal/listing"
	"renascido/internal/logx"
	"renascido/internal/update"
)

// The list of public servers (internal/listing), on both sides. A server in it has a door of its own besides the code for
// friends, see direct.Meeting.Door: the door is in the card, and another one is opened when it wears out or the password
// changes, while the code for friends stays.

type listBoard interface {
	listing.Board
	Reached() bool
	Close()
}

// Changed by the tests.
var (
	listSpace    = listing.Public
	newListBoard = func() (listBoard, error) { return direct.NewDHT(direct.Bootstrap) }
	doorEach     = 30 * time.Second // between two doors, however fast somebody wears them out
	doorGrace    = 2 * time.Minute  // an old one stays for who read the list before
)

// ---- hosting

type openDoor struct {
	code    string // in the card
	rev     int    // of the password it was made with
	stop    context.CancelFunc
	pending atomic.Int32
}

// lister is what keepListed listens to.
type lister struct {
	turned chan struct{} // something in the view changed
	ready  chan *openDoor
	worn   chan *openDoor
	over   chan struct{} // closed when the list knows that there is no server any more
}

func newLister() lister {
	return lister{make(chan struct{}, 1), make(chan *openDoor), make(chan *openDoor), make(chan struct{})}
}

func poke(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// keepListed has the server in the list for as long as it is public and takes new people.
func (h *hosting) keepListed() {
	defer close(h.list.over)
	var (
		now, next *openDoor // in the card, and being opened
		made      time.Time
		told      listing.Card
		changed   chan struct{}
		leave     = func() {}
	)
	shut := func() {
		for _, d := range []*openDoor{now, next} {
			if d != nil {
				d.stop()
			}
		}
		leave()
		now, next, leave = nil, nil, func() {}
	}
	defer func() { shut() }()
	open := func(rev int) {
		if next != nil {
			next.stop()
		}
		next, made = h.openDoor(rev), time.Now()
	}
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-h.list.turned:
		case d := <-h.list.ready:
			if d != next {
				continue
			}
			if now != nil {
				go h.retire(now)
			}
			now, next = d, nil
		case d := <-h.list.worn:
			if d != now || next != nil {
				continue
			}
			if wait := doorEach - time.Since(made); wait > 0 {
				time.AfterFunc(wait, func() { h.wornOut(d) })
				continue
			}
			logx.Log("friends", "the door in the list is worn out: opening another")
			open(now.rev)
		}
		h.mu.Lock()
		v, rev := h.view, h.passRev
		h.mu.Unlock()
		if v == nil {
			continue
		}
		if !v.Server.Public || v.Server.Locked {
			shut()
			continue
		}
		if now != nil && now.rev != rev { // the old password opens nothing any more
			now.stop()
			now.rev = -1
		}
		if (now == nil || now.rev != rev) && (next == nil || next.rev != rev) {
			open(rev)
		}
		if now == nil {
			continue
		}
		card := h.card(v, now.code)
		h.mu.Lock()
		first := h.shown == nil
		h.shown = &card
		h.mu.Unlock()
		if first {
			changed = make(chan struct{}, 1)
			leave = h.announce(changed)
		} else if !sameCard(card, told) {
			poke(changed)
		}
		told = card
	}
}

func sameCard(a, b listing.Card) bool {
	return a.Name == b.Name && a.HostName == b.HostName && a.Players == b.Players && a.Bots == b.Bots && a.InMatch == b.InMatch &&
		a.Entry == b.Entry && a.Minutes == b.Minutes && a.Door == b.Door && a.Region == b.Region && a.Queue == b.Queue && a.Quiet == b.Quiet
}

// announce keeps the card in the list. What it returns takes it out, and waits for the goodbye.
func (h *hosting) announce(changed chan struct{}) (leave func()) {
	ctx, stop := context.WithCancel(h.ctx)
	over := make(chan struct{})
	go func() {
		defer close(over)
		for ctx.Err() == nil {
			b, err := newListBoard()
			if err == nil {
				err = listing.Announce(ctx, b, listSpace, h.p.key().Private(), h.shownCard, changed,
					func(in bool) { h.set(func(st *FriendsState) { st.Listed = in }) })
				b.Close()
			}
			if err != nil {
				logx.Log("friends", "not in the list: %v", err)
				sleep(ctx, 30*time.Second)
			}
		}
	}()
	return func() {
		stop()
		<-over
		h.mu.Lock()
		h.shown = nil
		h.mu.Unlock()
		h.set(func(st *FriendsState) { st.Listed = false })
	}
}

func (h *hosting) shownCard() listing.Card {
	h.mu.Lock()
	defer h.mu.Unlock()
	return *h.shown
}

func (h *hosting) card(v *hub.View, door string) listing.Card {
	s := h.p.load()
	c := listing.Card{Name: v.Server.Name, HostName: v.Members[0].Name, Players: min(len(v.Members), listing.MaxPlayers), Max: listing.MaxPlayers, Bots: friendBots(s),
		InMatch: v.Members[0].Where == "match", Region: h.where(), Minutes: s.MatchMin, Version: update.Version, Door: door,
		Queue: v.Queue, Quiet: !s.Together.TellFriends}
	if c.Minutes == 0 {
		c.Minutes = 5
	}
	switch {
	case v.Server.Password:
		c.Entry = listing.Password
	case v.Server.Confirm:
		c.Entry = listing.Confirm
	}
	return c
}

// openDoor makes a door and keeps it. It says so on list.ready when people can come through it.
func (h *hosting) openDoor(rev int) *openDoor {
	d := &openDoor{code: direct.NewShort(), rev: rev}
	ctx, stop := context.WithCancel(h.ctx)
	d.stop = stop
	h.mu.Lock()
	c := listing.Card{Host: h.p.key().Private().Public().(ed25519.PublicKey), Door: d.code}
	pass := string(h.pass)
	h.mu.Unlock()
	if pass != "" {
		c.Entry = listing.Password
	}
	go func() {
		code, err := c.JoinCode(strings.TrimSpace(pass))
		if err != nil {
			logx.Log("friends", "no door for the list: %v", err)
			return
		}
		m, err := direct.OpenMeeting(code)
		if err != nil {
			logx.Log("friends", "no door for the list: %v", err)
			return
		}
		h.meet(ctx, m.Door(c.Host), &d.pending, func() { h.wornOut(d) }, func() {
			go func() {
				select {
				case h.list.ready <- d:
				case <-ctx.Done():
				}
			}()
		}, func(err error) { logx.Log("friends", "the door for the list: %v", err) })
	}()
	return d
}

func (h *hosting) wornOut(d *openDoor) {
	go func() {
		select {
		case h.list.worn <- d:
		case <-h.ctx.Done():
		}
	}()
}

// retire closes an old door when nobody waits behind it any more.
func (h *hosting) retire(d *openDoor) {
	defer d.stop()
	for end := time.Now().Add(askFor); sleep(h.ctx, doorGrace) && d.pending.Load() > 0 && time.Now().Before(end); {
	}
}

// ---- looking

// Troubles of ServerList.
const (
	ListOffline = "offline" // nobody answered: this PC is without internet, or the network blocks it
	ListEmpty   = "empty"   // there are no public servers now
	ListSpoiled = "spoiled" // somebody is filling the list with rubbish: some servers may be missing. There may be Servers
)

// ListedServer is a public server. Its names were written by strangers.
type ListedServer struct {
	listing.Card
	ID       string // of who hosts, for JoinServer
	Person   Person // what this player knows of who hosts
	Favorite bool
}

// ServerList is the page of the public servers.
type ServerList struct {
	Loading bool
	Trouble string    // of the last time it was read
	At      time.Time // when that was, zero = never
	KnownAt time.Time // when RefreshKnown last got an answer
	Servers []ListedServer
}

// shelf is what was read of the list. Its zero value is ready.
type shelf struct {
	mu      sync.Mutex
	busy    bool
	cards   map[string]listing.Card
	trouble string
	at      time.Time
	asking  bool // RefreshKnown
	knownAt time.Time
}

const (
	listFor  = 45 * time.Second // to read it
	cardGood = 10 * time.Minute // without news of a server
)

// RefreshServers reads the list again. Servers show up in Servers as they are found, and WaitFriends wakes for each
// change. While it is being read nothing else is done.
func (p *Panel) RefreshServers() {
	s := &p.shelf
	s.mu.Lock()
	if s.busy {
		s.mu.Unlock()
		return
	}
	s.busy = true
	if s.cards == nil {
		s.cards = map[string]listing.Card{}
	}
	s.mu.Unlock()
	p.party.change(func(*FriendsState) {})
	go func() {
		trouble := p.readList()
		s.mu.Lock()
		s.busy, s.at = false, time.Now()
		if s.trouble = trouble; trouble == "" && len(s.cards) == 0 {
			s.trouble = ListEmpty
		}
		s.mu.Unlock()
		p.party.change(func(*FriendsState) {})
	}()
}

// RefreshKnown looks only for the servers of friends and of favorites, where each of them keeps their card: it is for the
// launcher to tell that one of them opened (HearFriends), while it is open and once every few minutes. What it finds is in
// Servers too. Only public servers have a card, so a private one is never told about; and a card with Quiet is of somebody
// who does not want it told (TellFriends).
func (p *Panel) RefreshKnown() {
	s, keys := &p.shelf, p.hostKeys(func(x Person, favorite bool) bool { return x.Friend || favorite && !x.Blocked })
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy || s.asking || len(keys) == 0 || p.hosting() != nil || p.visiting() != nil {
		return
	}
	s.asking = true
	if s.cards == nil {
		s.cards = map[string]listing.Card{}
	}
	go func() {
		b, err := newListBoard()
		answered := false
		if err == nil {
			ctx, done := context.WithTimeout(context.Background(), listFor)
			listing.Known(ctx, b, listSpace, keys, p.shelve)
			done()
			answered = b.Reached()
			b.Close()
		}
		s.mu.Lock()
		if s.asking = false; answered {
			s.knownAt = time.Now()
		}
		s.mu.Unlock()
		p.party.change(func(*FriendsState) {})
	}()
}

func (p *Panel) readList() (trouble string) {
	b, err := newListBoard()
	if err != nil {
		return ListOffline
	}
	defer b.Close()
	ctx, done := context.WithTimeout(context.Background(), listFor)
	defer done()
	l := listing.List(ctx, b, listSpace, p.knownHosts(), p.shelve)
	for _, c := range append(l.Cards, l.Gone...) {
		p.shelve(c)
	}
	switch {
	case len(l.Cards) == 0 && !b.Reached():
		return ListOffline
	case l.Broken > 0 && l.Broken*4 >= l.Slots:
		return ListSpoiled
	}
	return ""
}

// shelve notes one server, over what was known of it. One that was not found this time stays until its card is old: the
// board forgets, and answers late.
func (p *Panel) shelve(c listing.Card) {
	id := hex.EncodeToString(c.Host)
	s := &p.shelf
	s.mu.Lock()
	old, had := s.cards[id]
	news := !had && !c.Closed || had && (c.Time.After(old.Time) || c.Closed && c.Time.Equal(old.Time))
	if news {
		if s.cards[id] = c; c.Closed {
			delete(s.cards, id)
		}
	}
	s.mu.Unlock()
	if news {
		p.party.change(func(*FriendsState) {})
	}
}

// knownHosts are the people whose server is found even with the list full of rubbish.
func (p *Panel) knownHosts() []ed25519.PublicKey {
	return p.hostKeys(func(x Person, _ bool) bool { return !x.Blocked })
}

// hostKeys are the keys of the people this player knows who are wanted.
func (p *Panel) hostKeys(want func(x Person, favorite bool) bool) (keys []ed25519.PublicKey) {
	favorite := map[string]bool{}
	add := func(id string) {
		if !want(p.roster.person(id, ""), favorite[id]) {
			return
		}
		if k, err := hex.DecodeString(id); err == nil && door.ValidID(id) && id != p.key().ID() && !slices.ContainsFunc(keys, func(x ed25519.PublicKey) bool { return string(x) == string(k) }) {
			keys = append(keys, k)
		}
	}
	for _, x := range p.Places() {
		favorite[x.ID] = x.Favorite
		add(x.ID)
	}
	people := p.roster.friends()
	slices.SortStableFunc(people, func(a, b Friend) int { return int(max(-1, min(1, b.Seen-a.Seen))) })
	for _, f := range people {
		add(f.ID)
	}
	return keys
}

// Servers is the list as it is known now: favorites first, then friends, then the ones with more people.
func (p *Panel) Servers() ServerList {
	s := &p.shelf
	s.mu.Lock()
	l := ServerList{Loading: s.busy, Trouble: s.trouble, At: s.at, KnownAt: s.knownAt}
	for id, c := range s.cards {
		if time.Since(c.Time) > cardGood {
			delete(s.cards, id)
		} else if id != p.key().ID() {
			l.Servers = append(l.Servers, ListedServer{Card: c, ID: id})
		}
	}
	s.mu.Unlock()
	marked := map[string]bool{}
	for _, x := range p.Places() {
		marked[x.ID] = x.Favorite
	}
	for i := range l.Servers {
		x := &l.Servers[i]
		x.Person, x.Favorite = p.roster.person(x.ID, x.HostName), marked[x.ID]
	}
	rank := func(x ListedServer) int {
		n := x.Players
		if x.Person.Friend {
			n += 100
		}
		if x.Favorite {
			n += 1000
		}
		return n
	}
	slices.SortFunc(l.Servers, func(a, b ListedServer) int {
		if d := rank(b) - rank(a); d != 0 {
			return d
		}
		return strings.Compare(a.ID, b.ID)
	})
	return l
}

func (p *Panel) listed(id string) (listing.Card, bool) {
	p.shelf.mu.Lock()
	defer p.shelf.mu.Unlock()
	c, ok := p.shelf.cards[id]
	return c, ok
}

// byList goes through the door in the card of a server.
func (v *visit) byList(c listing.Card) {
	id := hex.EncodeToString(c.Host)
	v.set(func(st *FriendsState) { st.Host = direct.Found{Name: c.HostName, ID: id} })
	if c.Entry == listing.Password && v.pass == "" {
		v.over(hub.Answer{State: hub.Password}, "")
		return
	}
	code, err := c.JoinCode(strings.TrimSpace(v.pass))
	if err != nil {
		v.fail("Esse servidor não está mais na lista")
		return
	}
	m, err := direct.OpenMeeting(code)
	if err != nil {
		v.fail(err.Error())
		return
	}
	v.hidden = c.Entry == listing.Password
	v.byShort(m.Door(c.Host), id)
}
