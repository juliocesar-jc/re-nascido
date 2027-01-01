package overlay

import (
	"errors"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/hub"
	"renascido/internal/hud"
	"renascido/internal/sfx"
	"renascido/internal/typing"
)

var noon = time.Date(2026, 1, 2, 20, 18, 0, 0, time.Local)

// sample is a server with people of invented names, as role sees it.
func sample(role string) Friends {
	id := func(n string, r string, color int, ping int) hub.Someone {
		s := hub.Someone{Profile: hub.Profile{Name: n, Color: color}, ID: strings.ToLower(n), Role: r, Where: "menu"}
		if ping > 0 {
			s.Link = &hub.Link{Ping: ping, Variation: 4, Loss: .3}
		}
		return s
	}
	v := &hub.View{Server: hub.Server{Name: "Mansão do Pedro", Welcome: "Sem xingamento. Quem cair espera a próxima.", Public: true, Confirm: true, Reserved: 1, Seats: 6, Since: 1}, Role: role,
		Members: []hub.Someone{id("Pedro", hub.Host, 3, 0), id("Marcos", hub.Member, 0, 32), id("Bia", hub.Helper, 1, 41), id("Rafa", hub.Member, 2, 180)},
		Ready:   2, Of: 3, Room: "3083E", Heir: "marcos", Matches: 5,
		Score: []hub.Score{{ID: "bia", Name: "Bia", Wins: 3, Points: 8420}, {ID: "pedro", Name: "Pedro", Wins: 1, Points: 6110}, {ID: "rafa", Name: "Rafa", Points: 1}}}
	v.You = map[string]string{hub.Host: "pedro", hub.Helper: "bia", hub.Member: "marcos"}[role]
	v.Members[1].Ready, v.Members[2].Ready, v.Members[3].Where = true, true, "match"
	if role != hub.Member {
		v.Asking = []hub.Asker{{Profile: hub.Profile{Name: "Duda"}, ID: "duda"}}
	}
	say := func(n int, kind, who string, color int, text string) hub.Event {
		return hub.Event{ID: uint64(n), At: noon.Unix() - int64(60*(10-n)), Kind: kind, From: strings.ToLower(who), Name: who, Color: color, Text: text}
	}
	return Friends{Mark: 1, Hosting: role == hub.Host, Code: map[bool]hub.Secret{true: "4F7K2-9QX3M"}[role == hub.Host], Host: "Pedro", View: v, At: noon,
		People: map[string]Person{"bia": {Met: true}},
		Events: []hub.Event{say(1, hub.EvChat, "Marcos", 0, "opa, cheguei"), say(2, hub.EvChat, "Bia", 1, "eu vou de Jill"), say(3, hub.EvJoined, "Rafa", 2, ""), say(4, hub.EvChat, "Rafa", 2, "bora, primeira no RPD?"),
			say(5, hub.EvChat, "Pedro", 3, "bora. marquem Pronto que eu chamo assim que a Bia voltar com a água, e quem quiser já vai escolhendo o personagem"),
			say(6, hub.EvReady, "Marcos", 0, ""), say(7, hub.EvReady, "Bia", 1, ""), say(8, hub.EvChat, "Bia", 1, "alguém me espera"), say(9, hub.EvChat, "Marcos", 0, "vai lá")}}
}

func withVote(f Friends, over bool) Friends {
	v := *f.View
	v.Vote = &hub.Vote{ID: 7, By: "Pedro", Question: "Aumentar para 10 minutos?", Options: []string{"Sim", "Não"}, Left: 18000, Over: over, Winner: -1,
		Ballots: []hub.Ballot{{ID: "bia", Name: "Bia", Choice: 0}, {ID: "rafa", Name: "Rafa", Choice: 1}}}
	if over {
		v.Vote.Left, v.Vote.Winner, v.Vote.Ballots = 0, 0, append(v.Vote.Ballots, hub.Ballot{ID: "marcos", Name: "Marcos"}, hub.Ballot{ID: "pedro", Name: "Pedro"})
	}
	f.View = &v
	return f
}

var base = State{Lang: "pt", Server: true, Online: true, Game: true, FillBots: true, Match: Match{Bots: 3, Stage: 1, Minutes: 7}, Level: 1, Key: "F8", Pad: "sticks", InMatch: true,
	Chat: Chat{Style: "highlight", Place: "bottom_left", Size: 1, Seconds: 10, InMatch: true, Key: "F7", Sound: true}}

// asked is what a panel in a test asked of the launcher and of the windows.
type asked struct {
	acts   []hub.Act
	other  []string
	closed []bool
	typed  string
	copied string
}

func newPanel(s State, f Friends, full bool) (*panel, *asked) {
	a := &asked{}
	p := &panel{now: noon, work: func(f func() func()) { f()() }}
	p.src = Source{Do: func(what string, m Match) string { a.other = append(a.other, what); return "feito" }}
	if full {
		p.src.Act = func(x hub.Act) error { a.acts = append(a.acts, x); return nil }
		p.src.Mute = func(id string, on bool) {
			a.other = append(a.other, "mute "+id+map[bool]string{true: " on", false: " off"}[on])
		}
		p.src.Bans = func() []hub.Ban {
			return []hub.Ban{{ID: "x", Name: "Zeca", Reason: "xingou", Until: noon.Unix()}, {ID: "y", Name: "Tonho"}}
		}
		p.src.Next = func(m Match, fill bool) error { a.other = append(a.other, "next"); return nil }
		p.src.Save = func(c Chat, quiet bool) error { a.other = append(a.other, "save "+c.Style+" "+c.Place); return nil }
		p.src.Open = func(page string) { a.other = append(a.other, "open "+page) }
		p.src.Won = func() []Trophy {
			return []Trophy{{"Acaba com Eles", "Faça 10 abates em uma só partida.", true}, {"Imortal", "Vença sem morrer.", false}}
		}
		p.src.Places = func() []Place { return []Place{{"p1", "Pedro", "Mansão do Pedro"}, {"p2", "Bia", ""}} }
	}
	p.close = func(back bool) { a.closed = append(a.closed, back) }
	p.typed = func(s string) { a.typed = s }
	p.copy = func(s string) bool { a.copied = s; return true }
	p.begin(s, f)
	return p, a
}

func ids(p *panel) string {
	var r []string
	for _, x := range p.rows() {
		if x.stops() {
			r = append(r, x.id)
		}
	}
	return strings.Join(r, " ")
}

// to puts the player on a line.
func to(t *testing.T, p *panel, id string) {
	t.Helper()
	for range 60 {
		if p.sel == id {
			return
		}
		p.key(canvas.KeyDown)
	}
	t.Fatalf("no line %q in %s: %s", id, p.tab, ids(p))
}

// Without the server of friends the panel does what it always did.
func TestBefore(t *testing.T) {
	alone := State{Server: true, Match: Match{Bots: 3}}
	with := func(f func(*State)) State { s := alone; f(&s); return s }
	for _, c := range []struct {
		s         State
		tab, want string
	}{
		{State{}, tabMatch, "start panel"},
		{alone, tabMatch, "bots stage minutes level panel"},
		{with(func(s *State) { s.Recorded = true }), tabMatch, "recorded panel"},
		{with(func(s *State) { s.Online = true }), tabMatch, "fbots"},
		{with(func(s *State) { s.Online, s.FillBots = true, true }), tabMatch, "fbots level"},
		{with(func(s *State) { s.Online, s.Requests = true, []Request{{"a1", "Ana"}} }), tabNow, "ask a1 panel"},
		{with(func(s *State) { s.Online, s.Room = true, "3083E" }), tabNow, "type copy panel"},
		{with(func(s *State) { s.Online, s.Guests = true, []Guest{{"Leon", "menu"}} }), tabPeople, "g0"},
		{State{Host: "Ana", Room: "3083E"}, tabNow, "type copy host panel"},
	} {
		p, _ := newPanel(c.s, Friends{}, false)
		p.turnTo(c.tab, "", "")
		if got := ids(p); got != c.want {
			t.Errorf("%+v: %s, want %s", c.s, got, c.want)
		}
	}
	p, a := newPanel(alone, Friends{}, false)
	p.key(canvas.KeyRight) // another number of bots only counts when the server starts again
	to(t, p, "restart")
	p.key(canvas.KeyOK)
	if len(a.other) != 0 {
		t.Error("it threw the player out without asking:", a.other)
	}
	p.key(canvas.KeyOK)
	to(t, p, "level")
	p.key(canvas.KeyRight)
	to(t, p, "panel")
	p.key(canvas.KeyOK)
	if want := []string{"restart", "level 1", "panel"}; !slices.Equal(a.other, want) || !slices.Equal(a.closed, []bool{false}) {
		t.Error(a.other, a.closed)
	}
}

// Nothing in front of the game may turn off the server it depends on: it would be left on a menu that answers to nothing.
func TestNeverTurnsOff(t *testing.T) {
	for _, s := range []State{{Server: true}, {Server: true, Online: true}, {Server: true, Recorded: true}, {Server: true, Game: true}, base} {
		for _, f := range []Friends{{}, sample(hub.Host), sample(hub.Helper), sample(hub.Member)} {
			p, _ := newPanel(s, f, true)
			for _, tab := range p.tabs() {
				p.turnTo(tab, "", "")
				for _, id := range strings.Fields(ids(p)) {
					if id == "stop" || id == "close" {
						t.Errorf("%q in %s", id, tab)
					}
				}
			}
		}
	}
}

func TestTabs(t *testing.T) {
	for _, c := range []struct {
		s    State
		f    Friends
		want string
	}{
		{base, sample(hub.Host), "Agora Pessoas Chat Partida Servidor"},
		{base, sample(hub.Helper), "Agora Pessoas Chat Servidor"},
		{base, sample(hub.Member), "Agora Pessoas Chat Ajustes"},
		{State{Server: true}, Friends{}, "Partida Servidores Conquistas Ajustes"},
	} {
		p, _ := newPanel(c.s, c.f, true)
		if got := strings.Join(p.tabs(), " "); got != c.want {
			t.Error(got, "want", c.want)
		}
		for i := range p.tabs() {
			if p.tab != p.tabs()[i] {
				t.Error(p.tab)
			}
			p.key(canvas.KeyNext)
		}
		if p.tab != p.tabs()[0] {
			t.Error("the last tab does not go to the first")
		}
	}
	p, _ := newPanel(base, sample(hub.Host), true)
	p.turnTo(tabServer, "", "")
	if p.look(base, Friends{}); !slices.Contains(p.tabs(), p.tab) {
		t.Error("the server closed and its tab is still there")
	}
}

// Nobody is offered what the server would refuse.
func TestRoles(t *testing.T) {
	for role, not := range map[string][]string{
		hub.Helper: {"ban rafa", "help rafa", "mute bia", "kick bia", "bans", "keep", "heir", "code", "close", "door", "vote", "zero", "kick pedro"},
		hub.Member: {"ban rafa", "help rafa", "kick rafa", "bans", "call", "vote", "ask duda", "lock", "close", "zero"},
	} {
		p, _ := newPanel(base, sample(role), true)
		all := ""
		for _, tab := range p.tabs() {
			p.turnTo(tab, "", "")
			all += "|" + strings.ReplaceAll(ids(p), " p ", "|p ")
			for _, m := range p.f.View.Members {
				p.open = m.ID
				all += "|" + ids(p)
			}
			p.open = ""
		}
		for _, id := range not {
			if regexp.MustCompile(`(^|[ |])` + id + `($|[ |])`).MatchString(all) {
				t.Errorf("a %s has %q", role, id)
			}
		}
		if role == hub.Helper && (!strings.Contains(all, "kick rafa") || !strings.Contains(all, "lock") || !strings.Contains(all, "call") || !strings.Contains(all, "ask duda")) {
			t.Error("a helper cannot help:", all)
		}
		if !strings.Contains(all, "ready") || !strings.Contains(all, "leave") || !strings.Contains(all, "mute rafa") {
			t.Errorf("%s: %s", role, all)
		}
	}
}

func TestActs(t *testing.T) {
	p, a := newPanel(base, sample(hub.Host), true)
	last := func() hub.Act {
		if len(a.acts) == 0 {
			return hub.Act{}
		}
		return a.acts[len(a.acts)-1]
	}
	p.key(canvas.KeyRight) // the request is the first thing, on Accept
	if p.key(canvas.KeyOK); last().Do != hub.Refuse || last().ID != "duda" {
		t.Errorf("%+v", last())
	}
	if p.key(canvas.KeyOK); last().Do != hub.Accept {
		t.Errorf("the answer did not go back to yes: %+v", last())
	}
	to(t, p, "call")
	if p.key(canvas.KeyOK); last().Do != hub.Call || p.about() != "Todos foram chamados." {
		t.Errorf("%+v %s", last(), p.about())
	}
	p.key(canvas.KeyNext)
	to(t, p, "p rafa")
	p.key(canvas.KeyOK)
	to(t, p, "mute rafa")
	p.key(canvas.KeyRight)
	p.key(canvas.KeyRight)
	if last().Do != hub.Mute || !last().On || !slices.Contains(a.other, "mute rafa on") || a.other[len(a.other)-1] != "mute rafa off" {
		t.Errorf("%+v %v", last(), a.other)
	}
	to(t, p, "ban rafa")
	n := len(a.acts)
	p.key(canvas.KeyRight)
	p.key(canvas.KeyOK)
	if len(a.acts) != n {
		t.Error("banned without asking")
	}
	if p.key(canvas.KeyOK); last().Do != hub.BanThem || last().For != hub.Forever || last().ID != "rafa" {
		t.Errorf("%+v", last())
	}
	to(t, p, pageBans)
	p.key(canvas.KeyOK)
	p.key(canvas.KeyDown)
	p.key(canvas.KeyOK)
	p.key(canvas.KeyOK)
	if last().Do != hub.Unban || last().ID != "y" {
		t.Errorf("%+v", last())
	}
	p.key(canvas.KeyNext) // no tabs inside a page
	if p.key(canvas.KeyBack); p.page != "" || p.sel != pageBans || len(a.closed) != 0 {
		t.Error("back:", p.page, p.sel, a.closed)
	}
	p.turnTo(tabServer, "", "")
	p.key(canvas.KeyRight) // Confirm -> Locked: nothing else changes
	s := last().Settings
	if last().Do != hub.Change || !s.Locked || !s.Confirm || s.Name != "Mansão do Pedro" || s.Reserved != 1 || s.Password != nil {
		t.Errorf("%+v", s)
	}
	to(t, p, "code")
	r, _ := p.current()
	if strings.Contains(r.Text, "4F7K2") {
		t.Error("the code shows by itself")
	}
	if p.key(canvas.KeyOK); a.copied != "4F7K2-9QX3M" {
		t.Error(a.copied)
	}
	p.key(canvas.KeyExtra)
	if r, _ = p.current(); r.Text != "4F7K2-9QX3M" {
		t.Error("asked for and not shown:", r.Text)
	}
	p.key(canvas.KeyBack)
	if p.begin(base, p.f); p.shown["code"] || !slices.Equal(a.closed, []bool{true}) {
		t.Error("it is still shown the next time", a.closed)
	}
	p.src.Act = func(hub.Act) error { return &hub.Error{Code: hub.ErrWait, Wait: 9} }
	to(t, p, "call")
	if p.key(canvas.KeyOK); p.about() != "Espere 9 s e tente de novo." {
		t.Error(p.about())
	}
}

// The password of the room and the code are in no text of the panel nor of a notice, until the player asks.
func TestSecrets(t *testing.T) {
	for _, role := range []string{hub.Host, hub.Helper, hub.Member} {
		f := sample(role)
		p, a := newPanel(State{Lang: "pt", Room: "3083E", Game: true, Key: "F8"}, f, true)
		for _, tab := range p.tabs() {
			p.turnTo(tab, "", "")
			for _, r := range p.rows() {
				if s := r.Label + r.Text + r.desc; strings.Contains(s, "3083") || strings.Contains(s, "4F7K2") {
					t.Errorf("%s: %q", role, s)
				}
			}
		}
		p.turnTo(tabNow, "", "")
		to(t, p, "type")
		if p.key(canvas.KeyOK); a.typed != "3083E" || !slices.Equal(a.closed, []bool{true}) {
			t.Error(a)
		}
	}
	for _, n := range news(State{Game: true}, State{Game: true, Room: "3083E"}) {
		if strings.Contains(n.Title+n.Text, "3083") {
			t.Error(n)
		}
	}
}

func TestWriting(t *testing.T) {
	p, a := newPanel(base, sample(hub.Member), true)
	p.turnTo(tabChat, "", "")
	if p.keys.Letter('q'); p.writing != "" {
		t.Error("writing before Enter")
	}
	p.key(canvas.KeyOK)
	for _, c := range "qe olá" {
		p.keys.Letter(uint16(c))
	}
	p.wrote(p.keys.Down(0x1B, false, false)) // Esc: only stops
	if p.writing != "" || p.tab != tabChat || p.draft != "qe olá" || len(a.closed) != 0 {
		t.Errorf("%q %s %q", p.writing, p.tab, p.draft)
	}
	p.key(canvas.KeyOK)
	p.wrote(p.keys.Down(0x0D, false, false))
	if len(a.acts) != 1 || a.acts[0].Text != "qe olá" || a.acts[0].Do != hub.Say || p.draft != "" || p.writing != "" {
		t.Errorf("%+v %q", a.acts, p.draft)
	}
	p, a = newPanel(base, sample(hub.Host), true)
	to(t, p, pageVote)
	p.key(canvas.KeyOK)
	p.key(canvas.KeyOK)
	for range 40 {
		p.keys.Down(0x08, false, false)
	}
	p.keys.Insert("RPD ou Casa?")
	p.wrote(typing.Send)
	to(t, p, "go")
	p.key(canvas.KeyOK)
	if x := a.acts[0]; x.Do != hub.Ask || x.Text != "RPD ou Casa?" || !slices.Equal(x.Options, []string{"Sim", "Não"}) || x.Seconds != 30 || p.page != "" {
		t.Errorf("%+v", x)
	}
}

// What is chosen shows at once, even if the server takes a while to answer.
func TestChosen(t *testing.T) {
	p, _ := newPanel(base, sample(hub.Member), true)
	to(t, p, "ready")
	if r, _ := p.current(); r.At != 1 {
		t.Error("Marcos is ready")
	}
	if p.key(canvas.KeyOK); func() int { r, _ := p.current(); return r.At }() != 0 {
		t.Error("nothing moved")
	}
	p.now = p.now.Add(4 * time.Second)
	if r, _ := p.current(); r.At != 1 {
		t.Error("the server never took it, and it still shows")
	}
}

func TestSettle(t *testing.T) {
	f := sample(hub.Host)
	p, _ := newPanel(base, f, true)
	to(t, p, "call")
	v := *f.View
	v.Asking = append(slices.Clone(v.Asking), hub.Asker{Profile: hub.Profile{Name: "Ana"}, ID: "ana"})
	f.View = &v
	if p.look(base, f); p.sel != "call" {
		t.Error("another request moved the player to", p.sel)
	}
	to(t, p, "ask ana")
	v.Asking = v.Asking[:1]
	if p.look(base, f); p.sel == "ask ana" || p.sel == "" {
		t.Error(p.sel)
	}
}

func TestVoteRow(t *testing.T) {
	p, a := newPanel(base, withVote(sample(hub.Member), false), true)
	to(t, p, "vote")
	p.key(canvas.KeyRight)
	if p.key(canvas.KeyOK); a.acts[0].Do != hub.Choose || a.acts[0].Vote != 7 || a.acts[0].Choice != 1 {
		t.Errorf("%+v", a.acts)
	}
	f := withVote(sample(hub.Member), false)
	f.View.Vote.Options = append(f.View.Vote.Options, "Tanto faz")
	p.look(base, f)
	to(t, p, "vote2")
	if p.key(canvas.KeyOK); a.acts[1].Choice != 2 {
		t.Errorf("%+v", a.acts)
	}
	p.now = noon.Add(time.Minute)
	if strings.Contains(ids(p), "vote") {
		t.Error("the time ended")
	}
}

func TestBallot(t *testing.T) {
	f := withVote(sample(hub.Member), false)
	v := f.ballot(nil, "pt", noon)
	if v.Ends != noon.Add(18*time.Second) || v.Mine != -1 || v.People != 4 || v.Choices[0].Who != "Bia" || v.Choices[1].Votes != 1 || v.Pick(1) != true {
		t.Errorf("%+v", v)
	}
	f = withVote(sample(hub.Member), true)
	if f.ballot(nil, "pt", noon) != nil {
		t.Error("the result of a vote that ended before we came")
	}
	r := f.ballot(v, "pt", noon.Add(18*time.Second))
	if !r.Over || r.Foot != "3 a 1" || r.Ask != "Sim venceu" || r.Note != "Aumentar para 10 minutos?" || r.Mine != 0 || r.Pick(0) {
		t.Errorf("%+v", r)
	}
	if again := f.ballot(r, "pt", noon.Add(20*time.Second)); again.Ends != r.Ends {
		t.Error("the result stays for ever")
	}
}

func titles(l []hud.Notice) string {
	var r []string
	for _, n := range l {
		r = append(r, n.Title)
	}
	return strings.Join(r, "|")
}

func TestFriendsNews(t *testing.T) {
	s := State{Lang: "pt", Game: true, Key: "F8"}
	f := sample(hub.Host)
	h, _ := friendsNews(Friends{}, f, s, false)
	if len(h.lines) != 0 || !slices.Equal(h.sounds, []sfx.ID{sfx.Request}) { // who is waiting at the door is
		t.Errorf("what was said before is not news: %+v", h)
	}
	next := func(e ...hub.Event) (Friends, heard) {
		n := f
		n.Events = slices.Clone(f.Events)
		for i, x := range e {
			x.ID = uint64(100 + i)
			n.Events = append(n.Events, x)
		}
		h, _ := friendsNews(f, n, s, false)
		return n, h
	}
	for _, c := range []struct {
		e            hub.Event
		line, notice string
		sounds       []sfx.ID
	}{
		{hub.Event{Kind: hub.EvChat, From: "bia", Name: "Bia", Text: "oi"}, "Bia: oi", "", []sfx.ID{sfx.Message}},
		{hub.Event{Kind: hub.EvChat, From: "pedro", Name: "Pedro", Text: "oi"}, "Pedro: oi", "", nil},
		{hub.Event{Kind: hub.EvReady, From: "bia", Name: "Bia"}, ": Bia marcou Pronto", "", []sfx.ID{sfx.Ready}},
		{hub.Event{Kind: hub.EvAllReady}, ": Todos marcaram Pronto", "Todos marcaram Pronto", []sfx.ID{sfx.Ready}},
		{hub.Event{Kind: hub.EvCall, From: "bia", Name: "Bia"}, ": Bia chamou para a partida", "Bia chama para a partida", []sfx.ID{sfx.Call}},
		{hub.Event{Kind: hub.EvVote, From: "bia", Name: "Bia", Text: "RPD?"}, ": Bia perguntou: RPD?", "", []sfx.ID{sfx.Vote}},
		{hub.Event{Kind: hub.EvResult}, ": Votação: empate", "", nil},
		{hub.Event{Kind: hub.EvDropped, From: "bia", Name: "Bia"}, ": A conexão de Bia caiu", "A conexão de Bia caiu", []sfx.ID{sfx.Left}},
		{hub.Event{Kind: hub.EvJoined, From: "duda", Name: "Duda"}, ": Duda entrou", "Duda entrou no servidor", []sfx.ID{sfx.Joined}},
		{hub.Event{Kind: hub.EvLeft, From: "duda", Name: "Duda"}, ": Duda saiu", "Duda saiu do servidor", []sfx.ID{sfx.Left}},
		{hub.Event{Kind: "from the future"}, "", "", nil},
	} {
		_, h := next(c.e)
		line := ""
		for _, l := range h.lines {
			line += l.Who + ": " + l.Text
		}
		if line != c.line || titles(h.notices) != c.notice || !slices.Equal(h.sounds, c.sounds) {
			t.Errorf("%s: %q %q %q", c.e.Kind, line, titles(h.notices), h.sounds)
		}
	}
	if n, _ := next(hub.Event{Kind: hub.EvChat, From: "bia", Name: "Bia", Text: "oi"}); func() int { h, _ := friendsNews(n, n, s, false); return len(h.lines) }() != 0 {
		t.Error("said twice")
	}
	// my ping, once
	m := sample(hub.Member)
	slow := m
	v := *m.View
	v.Members = slices.Clone(v.Members)
	v.Members[1].Link = &hub.Link{Ping: 180}
	slow.View = &v
	h, told := friendsNews(m, slow, s, false)
	if titles(h.notices) != "Seu ping subiu para 180 ms" || !told {
		t.Error(titles(h.notices))
	}
	if h, told = friendsNews(m, slow, s, told); len(h.notices) != 0 || !told {
		t.Error("told again")
	}
	if _, told = friendsNews(slow, m, s, told); told {
		t.Error("it went down and nobody noticed")
	}
	mine := m
	mine.Chosen = true
	if h, _ := friendsNews(m, mine, s, false); titles(h.notices) != m.Host+" escolheu você para assumir" {
		t.Error(titles(h.notices))
	}
	// the host stops answering with the server still on the screen, and comes back
	out := m
	out.Lost = true
	for _, c := range []struct {
		old, now Friends
		want     string
	}{{m, out, "A conexão com o servidor caiu"}, {out, out, ""}, {out, m, "A conexão voltou"}} {
		if h, _ := friendsNews(c.old, c.now, s, false); titles(h.notices) != c.want {
			t.Errorf("%q, want %q", titles(h.notices), c.want)
		}
	}
	// leaving
	for _, c := range []struct {
		f    Friends
		want string
	}{
		{Friends{Answer: hub.Answer{State: hub.Out, Why: hub.WhyKicked, Reason: "x"}}, "Desconectaram você"},
		{Friends{Answer: hub.Answer{State: hub.Out, Why: hub.WhyBanned}}, "Baniram você deste servidor"},
		{Friends{Answer: hub.Answer{State: hub.Out, Why: hub.WhyClosed}}, "O servidor foi fechado"},
		{Friends{Lost: true}, "A conexão com o servidor caiu"},
		{Friends{Heir: "Bia", Host: "Pedro"}, "Pedro caiu. Bia está assumindo"},
		{Friends{}, ""},
	} {
		if h, _ := friendsNews(m, c.f, s, false); titles(h.notices) != c.want {
			t.Errorf("%q, want %q", titles(h.notices), c.want)
		}
	}
	if problem("pt", errors.New("Um momento…")) != "Um momento…" || problem("en", &hub.Error{Code: "new"}) == "" || problem("pt", nil) != "" {
		t.Error("problem")
	}
}

func TestNews(t *testing.T) {
	g := func(state string) State {
		return State{Game: true, Server: true, Online: true, Key: "F8", Guests: []Guest{{"Leon", state}}}
	}
	say := func(a, b State) string { return titles(news(a, b)) }
	closed := g("")
	closed.Game = false
	if got := greeting(g("")); len(news(closed, g(""))) != 0 || len(greeting(closed)) != 0 || len(got) != 1 || canvas.Plain(got[0].Text) != "F8 abre o painel por cima do jogo" {
		t.Error(got)
	}
	for _, c := range [][3]string{{"", "menu", "Leon entrou no jogo"}, {"menu", "room", "Leon: na sala"}, {"menu", "queue", "Leon já está procurando partida"}, {"queue", "match", ""}, {"room", "match", ""},
		{"room", "menu", ""}, {"match", "dropped", "Leon: a conexão caiu"}, {"menu", "left", "Leon: saiu do jogo"}, {"menu", "menu", ""},
		{"menu", "silent", ""}} {
		if got := say(g(c[0]), g(c[1])); got != c[2] {
			t.Errorf("%s -> %s: %q", c[0], c[1], got)
		}
	}
	room := g("menu")
	room.Room = "0042F"
	if got := say(g("menu"), room); got != "A sala com senha foi aberta" || say(room, room) != "" {
		t.Error(got)
	}
	asks := g("menu")
	asks.Requests = []Request{{"a1", "Ana"}}
	if got := news(g("menu"), asks); len(got) != 1 || got[0].Title != "Ana quer entrar" || got[0].Key != "F8" || got[0].Does != "Responder" || say(asks, asks) != "" {
		t.Error(got)
	}
	if say(room, closed) != "" {
		t.Error("a notice without the game open")
	}
	off := g("menu")
	off.Server, off.Guests = false, nil
	if got := say(g("menu"), off); got != "O servidor foi desligado" {
		t.Error(got)
	}
}

func TestShortcuts(t *testing.T) {
	f := sample(hub.Member)
	s := base
	s.InMatch = false
	if k := shortcuts(s, f); k.Panel != 0x77 || k.Write != 0x76 || !slices.Equal(k.Others, []uint32{typing.Ctrl | 'V'}) {
		t.Errorf("%+v", k)
	}
	if k := shortcuts(base, f); len(k.Others) != 0 {
		t.Error("in a match Ctrl+V is of the game")
	}
	if k := shortcuts(s, Friends{}); k.Write != 0 {
		t.Error("nobody to write to")
	}
	s.Chat.Key = "F8"
	if k := shortcuts(s, f); k.Panel != 0x77 || k.Write != 0x76 {
		t.Error("two things on one key")
	}
	s.Key, s.Pad = Off, Off
	if k := shortcuts(s, f); k.Panel != 0 || k.Write != 0 || k.Others != nil {
		t.Errorf("it is off: %+v", k)
	}
	s = base
	if s.Game = false; shortcuts(s, f).Panel != 0 {
		t.Error("without the game no key is looked at")
	}
}

// Everything shown exists in the three languages, with the same blanks.
func TestLanguages(t *testing.T) {
	blanks := regexp.MustCompile(`%[sd]`)
	for pt, w := range texts {
		for _, s := range w {
			if s == "" || strings.Join(blanks.FindAllString(s, -1), "") != strings.Join(blanks.FindAllString(pt, -1), "") {
				t.Errorf("%q: %q", pt, s)
			}
		}
	}
	all := slices.Concat(stageNames, levelNames, slices.Collect(maps.Values(where)), []string{pingText, varText, lossText, tabNow, tabPeople, tabChat, tabMatch, tabServer, tabServers, tabWon, tabLook})
	used := regexp.MustCompile(`(?:\bt\(|\btr\([\w.()]+, |noKeyboard\()"([^"]+)"`)
	many := regexp.MustCompile(`many\([^"]*"([^"]+)", "([^"]+)"`)
	for _, f := range []string{"overlay.go", "friends.go", "panel.go", "rows.go", "draw_windows.go", "overlay_windows.go", "type_windows.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range append(used.FindAllStringSubmatch(string(b), -1), many.FindAllStringSubmatch(string(b), -1)...) {
			all = append(all, m[1:]...)
		}
	}
	for _, s := range all {
		if texts[s][0] == "" {
			t.Errorf("no translation of %q", s)
		}
	}
	if len(all) < 300 {
		t.Errorf("only %d uses found", len(all))
	}
	for lang, want := range map[string]string{"pt": "Partida Padrão", "en": "Standard Match", "es": "Partida para clasificación"} {
		if text := hint(State{Lang: lang, Server: true, Online: true}); !strings.Contains(text, want) {
			t.Errorf("%s: %q", lang, text)
		}
	}
}
