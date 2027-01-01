package launcher

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"renascido/internal/hub"
	"renascido/internal/listing"
	"renascido/internal/panel"
)

// Party is the server of friends, hosted here or by somebody else, as the pages use it. It is *panel.Panel: what each
// one does is told in internal/panel/friends.go. Some take seconds, so none is called by the goroutine that draws.
type Party interface {
	OpenServer(panel.ServerOptions) error
	CloseServer() error
	NewCode() error
	Invite() (hub.Secret, error)
	AnswerInvite(text string) error
	JoinServer(panel.Join) error
	PassServer() error
	FollowServer() error
	StayServer()
	TakeOverHere(on bool)
	LeaveServer()
	Act(hub.Act) error
	Bans() []hub.Ban
	OpenGame() (note string, err error)
	NextMatch(panel.MatchChoices) error
	RefreshServers()
	RefreshKnown()
	Servers() panel.ServerList
	WaitFriends(ctx context.Context, mark uint64) panel.FriendsState
	FriendSettings() panel.FriendSettings
	SaveFriendSettings(panel.FriendSettings) error
	Places() []panel.Place
	FavoritePlace(id, name, server string, on bool)
	MutePerson(id string, on bool)
	Befriend(id, name string) error
}

var _ Party = (*panel.Panel)(nil)

// sight is the server of friends at one moment. Nothing in it changes after it is made.
type sight struct {
	panel.FriendsState
	list   panel.ServerList
	places []panel.Place
	set    panel.FriendSettings
	bans   []hub.Ban
}

func look(p Party, st panel.FriendsState) *sight {
	s := &sight{FriendsState: st, list: p.Servers(), places: p.Places(), set: p.FriendSettings()}
	if st.Hosting {
		s.bans = p.Bans()
	}
	return s
}

// fell says whether who hosted is gone and somebody else is taking over. The player still is in the server, as it was.
func (s *sight) fell() bool { return !s.Hosting && s.Phase == panel.PhaseFell }

// down says whether the server does not answer now: what is known of the others is old, and nothing said gets there.
func (s *sight) down() bool { return s.fell() || s.Lost && s.inside() }

// inside says whether the player has a seat in somebody's server, and old whether that server is of before all this.
func (s *sight) inside() bool {
	return !s.Hosting && s.Phase == panel.PhaseThere && s.Answer.State == hub.In || s.fell()
}
func (s *sight) old() bool { return s.inside() && s.Old }

// open says whether there is a server to talk in, with its people in View.
func (s *sight) open() bool { return s.View != nil && (s.Hosting || s.inside()) }

// going says whether the player is on the way into a server, or waits for a seat.
func (s *sight) going() bool {
	switch s.Phase {
	case panel.PhaseLooking, panel.PhaseAsked, panel.PhaseReply, panel.PhaseLinking:
		return true
	case panel.PhaseThere:
		return s.Answer.State != hub.In
	}
	return false
}

func (s *sight) may(do string) bool { return s.open() && !s.down() && hub.May(s.View.Role, do) }

// member is somebody inside, by key.
func (s *sight) member(id string) (hub.Someone, bool) {
	if s.View != nil {
		for _, m := range s.View.Members {
			if m.ID == id && id != "" {
				return m, true
			}
		}
	}
	return hub.Someone{}, false
}

func (s *sight) me() hub.Someone {
	if s.View == nil {
		return hub.Someone{}
	}
	m, _ := s.member(s.View.You)
	return m
}

// called is how this player calls somebody.
func (s *sight) called(id, name string) string { return cmp.Or(s.People[id].Nick, name) }

// ---- the table of servers

// entry is one line of the table: a server of the list, one of this network, or one the player was on before.
type entry struct {
	id, name, host string
	players, seats int
	match          bool
	near           bool // on this network
	closed         bool // known from before, and nowhere to be seen now
	other          bool // a version that does not understand ours
	star, friend   bool
	quiet          bool // who hosts does not want it told
	queue          int
	last           int64 // when the player was there, 0 = never
	door           listing.Entry
	region         string
	minutes        int
}

func (e entry) full() bool { return e.players >= e.seats }

// entries puts together everything that may be joined, in the order of the panel.
func (s *sight) entries(near []found) (all []entry) {
	seen := map[string]int{}
	for _, c := range s.list.Servers {
		seen[c.ID] = len(all)
		all = append(all, entry{id: c.ID, name: c.Name, host: cmp.Or(c.Person.Nick, c.HostName), players: c.Players, seats: c.Max, match: c.InMatch, star: c.Favorite,
			friend: c.Person.Friend, door: c.Entry, region: c.Region, minutes: c.Minutes, quiet: c.Quiet, queue: c.Queue})
	}
	for _, h := range near {
		if i, ok := seen[h.ID]; ok {
			all[i].near = true
			continue
		}
		seen[h.ID] = len(all)
		all = append(all, entry{id: h.ID, host: h.Name, players: h.Players, seats: hub.Seats, near: true, other: !h.Same, friend: h.Known, door: listing.Confirm})
	}
	for _, p := range s.places {
		if i, ok := seen[p.ID]; ok {
			all[i].star, all[i].last = p.Favorite, p.Last
			all[i].name = cmp.Or(all[i].name, p.Server)
			continue
		}
		all = append(all, entry{id: p.ID, name: p.Server, host: p.Name, star: p.Favorite, last: p.Last, closed: true})
	}
	return all
}

// The filters over the table.
const (
	chipAll = iota
	chipSeat
	chipOpen // no password
	chipStar
	chipRecent
	chipFriend
	chipNear
	chips
)

// The columns, in the order of the table. colNone is the order of the panel.
const (
	colNone = iota
	colName
	colHost
	colRegion
	colSeats
	colState
	colDoor
	cols
)

// tableView is what of the table to show.
type tableView struct {
	chip int
	find string
	sort int
	up   bool // smallest first
}

func (v tableView) shows(e entry) bool {
	switch v.chip {
	case chipStar:
		if !e.star {
			return false
		}
	case chipRecent:
		if e.last == 0 {
			return false
		}
	default: // the ones that are closed only show where the player looks for them
		if e.closed || v.chip == chipSeat && (e.full() || e.other) || v.chip == chipOpen && e.door == listing.Password || v.chip == chipFriend && !e.friend || v.chip == chipNear && !e.near {
			return false
		}
	}
	for _, w := range strings.Fields(plain(v.find)) {
		if !strings.Contains(plain(e.name+" "+e.host), w) {
			return false
		}
	}
	return true
}

func (v tableView) pick(all []entry) (r []entry) {
	for _, e := range all {
		if v.shows(e) {
			r = append(r, e)
		}
	}
	if v.chip == chipRecent && v.sort == colNone {
		slices.SortStableFunc(r, func(a, b entry) int { return cmp.Compare(b.last, a.last) })
	}
	if v.sort == colNone {
		return r
	}
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(r, func(a, b entry) int {
		if a.closed != b.closed { // whatever the order, what cannot be joined comes last
			return b2i(a.closed) - b2i(b.closed)
		}
		c := 0
		switch v.sort {
		case colName:
			c = strings.Compare(plain(a.name), plain(b.name))
		case colHost:
			c = strings.Compare(plain(a.host), plain(b.host))
		case colRegion:
			c = strings.Compare(a.region, b.region)
		case colSeats:
			c = cmp.Compare(a.players, b.players)
		case colState:
			c = b2i(a.match) - b2i(b.match)
		case colDoor:
			c = cmp.Compare(a.door, b.door)
		}
		if !v.up {
			c = -c
		}
		return c
	})
	return r
}

// best is the server to play on at once: of those that let the player in without a password and without asking, the one
// with more people that still has a seat.
func best(all []entry) (e entry, ok bool) {
	for _, x := range all {
		if x.closed || x.other || x.full() || x.name == "" || x.door != listing.Free && !(x.friend && x.door == listing.Confirm) {
			continue
		}
		if !ok || x.players > e.players {
			e, ok = x, true
		}
	}
	return e, ok
}

var accents = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e", "í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o", "ú", "u", "ù", "u", "û", "u", "ü", "u", "ç", "c", "ñ", "n")

// plain is for comparing: small letters without accents.
func plain(s string) string { return accents.Replace(strings.ToLower(s)) }

// ---- what the launcher keeps for itself

// habits are small choices of how the pages show, kept from launch to launch.
type habits struct {
	Chip   int  `json:"filter"`
	Sort   int  `json:"sort"`
	Up     bool `json:"smallest_first"`
	Folded bool `json:"chat_folded"`
	Told   int  `json:"told_public"` // the kinds of public server the player already said yes to (see publicKind)
}

func habitsFile(root string) string { return filepath.Join(root, "config", "launcher.json") }

func readHabits(root string) (h habits) {
	b, err := os.ReadFile(habitsFile(root))
	if err != nil || json.Unmarshal(b, &h) != nil {
		return habits{}
	}
	h.Chip, h.Sort = max(0, min(h.Chip, chips-1)), max(0, min(h.Sort, cols-1))
	return h
}

func (h habits) write(root string) {
	if root == "" {
		return
	}
	b, _ := json.MarshalIndent(h, "", "  ")
	file := habitsFile(root)
	if os.WriteFile(file+".new", append(b, '\n'), 0o644) == nil {
		os.Rename(file+".new", file)
	}
}

// ---- for when there is no panel behind (the tests of the other pages)

type nobody struct{}

var errNobody = errors.New("Não consegui falar com o painel. Feche o RE:NASCIDO e abra de novo")

func (nobody) OpenServer(panel.ServerOptions) error { return errNobody }
func (nobody) CloseServer() error                   { return errNobody }
func (nobody) NewCode() error                       { return errNobody }
func (nobody) Invite() (hub.Secret, error)          { return "", errNobody }
func (nobody) AnswerInvite(string) error            { return errNobody }
func (nobody) JoinServer(panel.Join) error          { return errNobody }
func (nobody) PassServer() error                    { return errNobody }
func (nobody) FollowServer() error                  { return errNobody }
func (nobody) StayServer()                          {}
func (nobody) TakeOverHere(bool)                    {}
func (nobody) LeaveServer()                         {}
func (nobody) Act(hub.Act) error                    { return errNobody }
func (nobody) Bans() []hub.Ban                      { return nil }
func (nobody) OpenGame() (string, error)            { return "", errNobody }
func (nobody) NextMatch(panel.MatchChoices) error   { return errNobody }
func (nobody) RefreshServers()                      {}
func (nobody) RefreshKnown()                        {}
func (nobody) Servers() panel.ServerList            { return panel.ServerList{Trouble: panel.ListOffline} }
func (nobody) WaitFriends(ctx context.Context, mark uint64) panel.FriendsState {
	if mark != 0 {
		<-ctx.Done()
	}
	return panel.FriendsState{Mark: 1}
}
func (nobody) FriendSettings() panel.FriendSettings {
	return panel.FriendSettings{Server: panel.ServerChoices{Public: true, Confirm: true}}
}
func (nobody) SaveFriendSettings(panel.FriendSettings) error { return errNobody }
func (nobody) Places() []panel.Place                         { return nil }
func (nobody) FavoritePlace(_, _, _ string, _ bool)          {}
func (nobody) MutePerson(string, bool)                       {}
func (nobody) Befriend(_, _ string) error                    { return errNobody }

// until is a time of the clock, with the day when it is not today. words has "today", "tomorrow"... of the language.
func until(at, now time.Time) (day int, clock string) {
	d := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.UTC) }
	return int(d(at).Sub(d(now)).Hours() / 24), at.Format("15:04")
}
