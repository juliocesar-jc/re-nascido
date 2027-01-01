package panel

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"

	"renascido/internal/door"
	"renascido/internal/hub"
	"renascido/internal/listing"
	"renascido/internal/overlay"
)

// What the server of friends keeps from one launch to the next: the choices in panel_settings.json, and the people in
// the list of friends. The password of a server is not among them: this project has no place for secrets that is safer
// than a text file, so it is typed again each time.

// FriendSettings are the choices of the pages Hospedar, Perfil and Chat.
type FriendSettings struct {
	Server   ServerChoices `json:"server"`
	Color    int           `json:"color"`              // see hub.Colors
	Favorite string        `json:"favorite,omitempty"` // character
	// Whether friends hear that this player opened a public server, and the other way around. See RefreshKnown.
	TellFriends bool `json:"tell_friends"`
	HearFriends bool `json:"hear_friends"`
	// TakeOver: this PC may go on with a server this player is on when who hosts is gone. Off = never, whoever chooses it.
	TakeOver bool        `json:"take_over"`
	Chat     ChatChoices `json:"chat"`
}

// ServerChoices is how the last server was opened. See hub.Settings.
type ServerChoices struct {
	Name     string `json:"name,omitempty"` // "" = one made from the name of the player
	Welcome  string `json:"welcome,omitempty"`
	Public   bool   `json:"public"`
	Password bool   `json:"password,omitempty"` // it had one: ask for it
	Confirm  bool   `json:"confirm"`            // for when it is public and has no password: another kind of server leaves it as it was
	Reserved int    `json:"reserved"`
	Network  bool   `json:"network,omitempty"` // also open to the network of Settings.Network
	Region   string `json:"region,omitempty"`  // one of listing.Regions, "" = HomeRegion, or NoRegion
	Heir     string `json:"heir,omitempty"`    // key of who takes over if this PC drops, "" = by itself
}

// ChatChoices is the chat over the game. The words are of the screens.
type ChatChoices struct {
	Style    string `json:"style"` // "text", "highlight" or "box"
	Place    string `json:"place"`
	Size     int    `json:"size"`    // 0 to 2
	Seconds  int    `json:"seconds"` // on the screen, 3 to 60, or 0 = always
	InMatch  bool   `json:"in_match"`
	WriteKey string `json:"write_key"` // see overlay.ValidWriteKey
	Sound    bool   `json:"sound"`
}

func friendDefaults() FriendSettings {
	return FriendSettings{Server: ServerChoices{Public: true, Confirm: true}, TellFriends: true, HearFriends: true, TakeOver: true,
		Chat: ChatChoices{Style: "highlight", Place: "bottom_left", Size: 1, Seconds: 10, InMatch: true, WriteKey: overlay.Enter, Sound: true}}
}

func (f FriendSettings) clean() FriendSettings {
	d := friendDefaults().Chat
	s, c := &f.Server, &f.Chat
	s.Name, s.Welcome = hub.Clean(s.Name, hub.MaxServer), hub.Clean(s.Welcome, hub.MaxWelcome)
	if !slices.Contains(listing.Regions, s.Region) && s.Region != NoRegion {
		s.Region = ""
	}
	if !door.ValidID(s.Heir) {
		s.Heir = ""
	}
	s.Reserved = max(0, min(s.Reserved, hub.MaxReserved))
	f.Color, f.Favorite = max(0, min(f.Color, hub.Colors-1)), hub.Clean(f.Favorite, hub.MaxName)
	c.Style, c.Place = cmp.Or(hub.Clean(c.Style, 16), d.Style), cmp.Or(hub.Clean(c.Place, 16), d.Place)
	if !overlay.ValidWriteKey(c.WriteKey) {
		c.WriteKey = d.WriteKey
	}
	c.Size = max(0, min(c.Size, 2))
	if c.Seconds != 0 {
		c.Seconds = max(3, min(c.Seconds, 60))
	}
	return f
}

// FriendSettings are the choices now.
func (p *Panel) FriendSettings() FriendSettings { return p.load().Together }

// SaveFriendSettings keeps new choices. On a server that is open, name, color and character change for the others too;
// what is under Server only counts the next time (Act with hub.Change is for now, and is kept by itself).
func (p *Panel) SaveFriendSettings(f FriendSettings) error {
	s, err := p.edit(func(s *Settings) { s.Together = f })
	if err != nil {
		return err
	}
	p.present(s)
	if v := p.visiting(); v != nil {
		v.tell()
	}
	return nil
}

// edit changes the settings as they are now and keeps them: two changes at once do not undo each other. f only changes what
// it is about, and waits for nothing.
func (p *Panel) edit(f func(*Settings)) (Settings, error) {
	p.party.editing.Lock()
	defer p.party.editing.Unlock()
	s := p.load()
	f(&s)
	s.Together = s.Together.clean()
	return s, p.apply(s)
}

// put keeps settings that were read a while ago, as before a folder was chosen. What the pages of friends changed meanwhile
// stays.
func (p *Panel) put(s Settings) error {
	_, err := p.edit(func(now *Settings) {
		s.Together = now.Together
		*now = s
	})
	return err
}

// present shows the others who this player is now. One at a time, each with what is saved by then: the last word is the
// newest, whichever goes first.
func (p *Panel) present(Settings) {
	go func() {
		p.party.telling.Lock()
		defer p.party.telling.Unlock()
		for range 5 {
			pr := p.load().profile()
			var e *hub.Error
			if err := p.Act(hub.Act{Do: hub.Present, Profile: &pr}); !errors.As(err, &e) || e.Code != hub.ErrWait {
				return
			}
			time.Sleep(time.Duration(e.Wait) * time.Second) // too many changes in a row
		}
	}()
	p.party.change(func(*FriendsState) {})
}

func (s Settings) profile() hub.Profile {
	return hub.Profile{Name: s.PlayerName, Color: s.Together.Color, Favorite: s.Together.Favorite}
}

// Place is a server this player was on, by who hosted it.
type Place struct {
	ID       string `json:"id"`   // key of who hosts
	Name     string `json:"name"` // of who hosts
	Server   string `json:"server,omitempty"`
	Last     int64  `json:"last,omitempty"` // unix time; 0 = never there
	Favorite bool   `json:"favorite,omitempty"`
}

const maxPlaces = 50

// Places are the servers this player was on or marked, favorites first and then the last ones.
func (p *Panel) Places() []Place { return p.roster.places() }

// FavoritePlace marks a server, or takes the mark away. name and server are how it is called now ("" = as before).
func (p *Panel) FavoritePlace(id, name, server string, on bool) {
	p.roster.place(id, name, server, func(x *Place) { x.Favorite = on })
	p.party.change(func(*FriendsState) {})
}

// MutePerson hides what somebody writes on this PC only. To mute for everybody, see hub.Mute.
func (p *Panel) MutePerson(id string, on bool) {
	p.roster.mute(id, on)
	p.party.change(func(*FriendsState) {})
}

// Befriend puts somebody of this server on the list of friends: from then on they need no yes, and may take the seats
// kept for friends.
func (p *Panel) Befriend(id, name string) error {
	if !door.ValidID(id) || id == p.key().ID() {
		return errGone
	}
	free := accessFree
	p.roster.add(Friend{ID: id, Name: door.CleanName(name)})
	p.roster.change(id, "", nil, &free)
	if h := p.hosting(); h != nil {
		h.hub.Again()
	}
	p.party.change(func(*FriendsState) {})
	return nil
}

func (r *roster) places() []Place {
	r.mu.Lock()
	all := slices.Clone(r.data.Places)
	r.mu.Unlock()
	slices.SortStableFunc(all, func(a, b Place) int {
		if a.Favorite != b.Favorite {
			if a.Favorite {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.Last, a.Last)
	})
	return all
}

// place changes a server on the list, or puts it there. The one visited the longest ago leaves when there are too many.
func (r *roster) place(id, name, server string, change func(*Place)) {
	if !door.ValidID(id) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	l := r.data.Places
	i := slices.IndexFunc(l, func(x Place) bool { return x.ID == id })
	if i < 0 {
		if len(l) >= maxPlaces {
			old := 0
			for k, x := range l {
				if l[old].Favorite && !x.Favorite || l[old].Favorite == x.Favorite && x.Last < l[old].Last {
					old = k
				}
			}
			l = slices.Delete(l, old, old+1)
		}
		l, i = append(l, Place{ID: id, Name: door.CleanName("")}), len(l)
	}
	if name != "" {
		l[i].Name = door.CleanName(name)
	}
	if server != "" {
		l[i].Server = hub.Clean(server, hub.MaxServer)
	}
	change(&l[i])
	if !l[i].Favorite && l[i].Last == 0 {
		l = slices.Delete(l, i, i+1)
	}
	r.data.Places = l
	r.save()
}

func (r *roster) visited(id, name, server string) {
	r.place(id, name, server, func(x *Place) { x.Last = time.Now().Unix() })
}

const maxMuted = 500

func (r *roster) mute(id string, on bool) {
	if !door.ValidID(id) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	l := slices.DeleteFunc(slices.Clone(r.data.Muted), func(x string) bool { return x == id })
	if on {
		l = append(l[max(0, len(l)-maxMuted+1):], id)
	}
	r.data.Muted = l
	r.save()
}

// Person is what only this PC knows of somebody.
type Person struct {
	Nick    string // how this player calls them, "" = by their name
	Friend  bool   // on the list, and comes in without a yes
	Blocked bool
	Muted   bool // only here
	Met     bool // on the list, or hosted a server this player was on
	// Twin: they have the name of somebody this player met, and are not them.
	Twin bool
}

func (r *roster) person(id, name string) Person {
	r.mu.Lock()
	defer r.mu.Unlock()
	x := Person{Muted: slices.Contains(r.data.Muted, id)}
	if i := r.at(id, ""); i >= 0 && id != "" {
		f := r.data.Friends[i]
		x.Nick, x.Friend, x.Blocked, x.Met = f.Nick, f.Access == accessFree, f.Access == accessBlock, true
	}
	same := func(other, called string) bool { return other != "" && other != id && strings.EqualFold(called, name) }
	for _, h := range r.data.Places {
		x.Met = x.Met || h.ID == id && h.Last != 0
		x.Twin = x.Twin || h.Last != 0 && same(h.ID, h.Name)
	}
	x.Twin = !x.Met && (x.Twin || slices.ContainsFunc(r.data.Friends, func(f Friend) bool { return same(f.ID, f.Name) || same(f.ID, f.Nick) }))
	return x
}

func (r *roster) quiet() *hub.Quiet {
	r.mu.Lock()
	defer r.mu.Unlock()
	q := &hub.Quiet{}
	for _, id := range r.data.Muted {
		q.Set(id, true)
	}
	return q
}
