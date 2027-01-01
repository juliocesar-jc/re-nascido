package launcher

import (
	"context"
	"fmt"
	"sync"
	"time"

	"renascido/internal/direct"
	"renascido/internal/hub"
	"renascido/internal/listing"
	"renascido/internal/panel"
)

// made is a launcher without a window, with what newUI gives it for the server of friends.
func made(u *ui) *ui {
	if u.sel == nil {
		u.sel = map[string]int{}
	}
	u.together()
	u.paste, u.clip = func() string { return "" }, func(string) bool { return true } // never the real clipboard
	return u
}

// clockAt is the moment of the pictures.
var clockAt = time.Date(2026, 12, 31, 20, 40, 0, 0, time.Local)

// fake is a panel whose server of friends is whatever the test says. It counts what is asked of it.
type fake struct {
	mu     sync.Mutex
	st     panel.FriendsState
	list   panel.ServerList
	places []panel.Place
	set    panel.FriendSettings
	bans   []hub.Ban
	asked  map[string]int
	acts   []hub.Act
	joined []panel.Join
	opened []panel.ServerOptions
	slow   time.Duration
	fail   error
	news   chan struct{}
}

func newFake() *fake {
	return &fake{asked: map[string]int{}, news: make(chan struct{}), set: panel.FriendSettings{Server: panel.ServerChoices{Public: true, Confirm: true, Reserved: 2, Welcome: "Sem xingar. Partidas de 5 minutos.", Region: "sa"},
		Color: 3, Favorite: "Hunk", TellFriends: true, HearFriends: true, TakeOver: true, Chat: panel.ChatChoices{Style: "highlight", Place: "bottom_left", Size: 1, Seconds: 10, InMatch: true, WriteKey: "F7", Sound: true}}}
}

func (f *fake) change(do func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	do()
	f.st.Mark++
	close(f.news)
	f.news = make(chan struct{})
}

func (f *fake) did(what string) error {
	f.mu.Lock()
	f.asked[what]++
	slow, err := f.slow, f.fail
	f.mu.Unlock()
	time.Sleep(slow)
	return err
}

func (f *fake) times(what string) int { f.mu.Lock(); defer f.mu.Unlock(); return f.asked[what] }

func (f *fake) OpenServer(o panel.ServerOptions) error {
	f.mu.Lock()
	f.opened = append(f.opened, o)
	f.mu.Unlock()
	return f.did("open")
}
func (f *fake) CloseServer() error          { return f.did("close") }
func (f *fake) NewCode() error              { return f.did("newcode") }
func (f *fake) Invite() (hub.Secret, error) { return "convite", f.did("invite") }
func (f *fake) AnswerInvite(string) error   { return f.did("answer") }
func (f *fake) JoinServer(j panel.Join) error {
	f.mu.Lock()
	f.joined = append(f.joined, j)
	f.mu.Unlock()
	return f.did("join")
}
func (f *fake) PassServer() error   { return f.did("pass") }
func (f *fake) FollowServer() error { return f.did("follow") }
func (f *fake) LeaveServer()        { f.did("leave") }
func (f *fake) StayServer()         { f.did("stay") }
func (f *fake) TakeOverHere(on bool) {
	f.did(map[bool]string{true: "takeover yes", false: "takeover no"}[on])
}
func (f *fake) Act(a hub.Act) error {
	f.mu.Lock()
	f.acts = append(f.acts, a)
	f.mu.Unlock()
	return f.did(a.Do)
}
func (f *fake) Bans() []hub.Ban                    { f.mu.Lock(); defer f.mu.Unlock(); return f.bans }
func (f *fake) OpenGame() (string, error)          { return "", f.did("game") }
func (f *fake) NextMatch(panel.MatchChoices) error { return f.did("match") }
func (f *fake) RefreshServers()                    { f.did("refresh") }
func (f *fake) RefreshKnown()                      { f.did("known") }
func (f *fake) Servers() panel.ServerList          { f.mu.Lock(); defer f.mu.Unlock(); return f.list }
func (f *fake) WaitFriends(ctx context.Context, mark uint64) panel.FriendsState {
	for {
		f.mu.Lock()
		st, news := f.st, f.news
		f.mu.Unlock()
		if st.Mark != mark {
			return st
		}
		select {
		case <-news:
		case <-ctx.Done():
			return st
		}
	}
}
func (f *fake) FriendSettings() panel.FriendSettings { f.mu.Lock(); defer f.mu.Unlock(); return f.set }
func (f *fake) SaveFriendSettings(s panel.FriendSettings) error {
	f.mu.Lock()
	f.set = s
	f.mu.Unlock()
	return f.did("save")
}
func (f *fake) Places() []panel.Place                { f.mu.Lock(); defer f.mu.Unlock(); return f.places }
func (f *fake) FavoritePlace(_, _, _ string, _ bool) { f.did("favorite") }
func (f *fake) MutePerson(string, bool)              { f.did("mute here") }
func (f *fake) Befriend(_, _ string) error           { return f.did("befriend") }

// ---- the servers of the pictures

func card(id, name, host string, players, seats int, match bool, door listing.Entry, region string) panel.ListedServer {
	return panel.ListedServer{ID: id, Card: listing.Card{Name: name, HostName: host, Players: players, Max: seats, InMatch: match, Entry: door, Region: region, Minutes: 5}}
}

func servers() panel.ServerList {
	l := panel.ServerList{At: clockAt.Add(-2 * time.Minute), Servers: []panel.ListedServer{
		card("s1", "Noite de RE do Marcos", "Marcos", 4, 6, false, listing.Confirm, "sa"), card("s2", "RPD sem parar", "Duda", 3, 6, true, listing.Free, "sa"),
		card("s3", "Só veteranos", "NightHowl", 5, 6, false, listing.Password, "eu"), card("s4", "Treino BR", "Lia", 6, 6, true, listing.Free, "sa"),
		card("s5", "Weekend survivors", "Claire_88", 2, 6, false, listing.Free, "na"), card("s6", "WWWWWWWWWWWWWWWWWWWWWWWW", "WWWWWWWWWWWWWWWW", 1, 4, false, listing.Password, "as"),
		card("s7", "Casa dos Baker 24h", "Rafa", 2, 6, false, listing.Confirm, "sa"), card("s8", "Delegacia / RPD", "Kenji", 1, 6, false, listing.Free, "as"),
		card("s9", "Vilarejo", "Ines", 1, 6, false, listing.Free, "eu"), card("s10", "Bem devagar", "Tato", 1, 6, false, listing.Confirm, "sa")}}
	l.Servers[0].Favorite, l.Servers[0].Person.Friend = true, true
	l.Servers[1].Person.Friend = true
	return l
}

func crowd(n int) panel.ServerList {
	l := panel.ServerList{At: clockAt}
	for i := range n {
		l.Servers = append(l.Servers, card(fmt.Sprint("c", i), fmt.Sprintf("Servidor %d", i), fmt.Sprint("Pessoa", i), i%7, 6, i%3 == 0, listing.Entry(i%3), listing.Regions[i%6]))
	}
	return l
}

func link(ping, variation int, loss float64) *hub.Link {
	return &hub.Link{Ping: ping, Variation: variation, Loss: loss}
}

func at(min int) int64 { return clockAt.Add(time.Duration(min) * time.Minute).Unix() }

// group is a server with four people; you says who the player is.
func group(you string) *hub.View {
	who := func(id, name, role string, color int, ready bool, where string, l *hub.Link) hub.Someone {
		return hub.Someone{ID: id, Profile: hub.Profile{Name: name, Color: color, Favorite: "Hunk"}, Role: role, Ready: ready, Where: where, Link: l}
	}
	v := &hub.View{Server: hub.Server{Name: "Noite de RE do Marcos", Welcome: "Sem xingar. Partidas de 5 minutos.", Public: true, Confirm: true, Reserved: 2, Seats: 6, Since: at(-150)}, You: you,
		Members: []hub.Someone{who("me", "Pedro", hub.Host, 3, false, "menu", nil), who("marcos", "Marcos", hub.Helper, 0, true, "menu", link(32, 4, 0)), who("bia", "Bia", hub.Member, 1, true, "queue", link(41, 6, 0)),
			who("rafa", "Rafa", hub.Member, 2, false, "menu", link(87, 12, .4))},
		Ready: 2, Of: 3, Heir: "bia", Matches: 6, Score: []hub.Score{{ID: "bia", Name: "Bia", Wins: 3, Points: 214}, {ID: "marcos", Name: "Marcos", Wins: 2, Points: 198}, {ID: "me", Name: "Pedro", Wins: 1, Points: 171}, {ID: "rafa", Name: "Rafa", Points: 120}}}
	if you != "me" {
		v.Members[0].ID, v.Members[1].ID, v.Members[0].Name, v.Members[1].Name = "marcos", "me", "Marcos", "Pedro"
		v.Members[1].Role = hub.Member
		v.You = "me"
	}
	v.Role = hub.Member
	for _, m := range v.Members {
		if m.ID == v.You {
			v.Role = m.Role
		}
	}
	return v
}

func talk() []hub.Event {
	e := func(id uint64, min int, kind, from, name string, color int, text string) hub.Event {
		return hub.Event{ID: id, At: at(min), Kind: kind, From: from, Name: name, Color: color, Text: text}
	}
	return []hub.Event{e(1, -30, hub.EvJoined, "marcos", "Marcos", 0, ""), e(2, -29, hub.EvChat, "marcos", "Marcos", 0, "boa noite, já estou no menu"), e(3, -20, hub.EvJoined, "bia", "Bia", 1, ""),
		e(4, -18, hub.EvChat, "bia", "Bia", 1, "alguém quer trocar o mapa? eu queria jogar na Delegacia, mas pode ser qualquer um"), e(5, -10, hub.EvChat, "me", "Pedro", 3, "pode ser na próxima"),
		e(6, -9, hub.EvReady, "bia", "Bia", 1, ""), e(7, -3, hub.EvJoined, "rafa", "Rafa", 2, ""), e(8, -2, hub.EvChat, "rafa", "Rafa", 2, "cheguei, abrindo o jogo")}
}

func people(ids ...string) map[string]panel.Person {
	m := map[string]panel.Person{}
	for _, id := range ids {
		m[id] = panel.Person{Friend: true, Met: true}
	}
	return m
}

// hosting is a server of this player, open.
func (f *fake) hosting() *hub.View {
	v := group("me")
	v.Server.Name = "Noite de RE do Pedro"
	v.Asking = []hub.Asker{{ID: "duda", Profile: hub.Profile{Name: "Duda"}, Since: at(-1)}}
	f.st = panel.FriendsState{Mark: f.st.Mark, Hosting: true, Phase: panel.PhaseOpen, Code: "ABCDE-FGHJK", CodeState: panel.CodeReady, Listed: true, View: v, At: clockAt, Events: talk(), People: people("marcos", "bia")}
	f.bans = []hub.Ban{{ID: "x1", Name: "Rafinha", Reason: "Ofensas no chat", At: at(-60), Until: at(24 * 60)}, {ID: "x2", Name: "xX_Lobo_Xx", Reason: "Trapaça", At: at(-3000)}}
	return v
}

// guest is somebody else's server, with this player inside.
func (f *fake) guest() *hub.View {
	v := group("other")
	f.st = panel.FriendsState{Mark: f.st.Mark, Phase: panel.PhaseThere, Host: direct.Found{Name: "Marcos", ID: "marcos"}, Direct: true, Answer: hub.Answer{State: hub.In}, View: v, At: clockAt, Events: talk(), People: people("marcos")}
	return v
}

// going is the way into the server of Marcos.
func (f *fake) going(phase string, a hub.Answer, problem string) {
	f.st = panel.FriendsState{Mark: f.st.Mark, Phase: phase, Host: direct.Found{Name: "Marcos", ID: "marcos"}, Answer: a, Problem: problem, People: people("marcos")}
}
