package launcher

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/direct"
	"renascido/internal/hub"
	"renascido/internal/listing"
	"renascido/internal/panel"
)

// launcher is the whole launcher with this fake panel behind, drawn in memory. Nothing of the real PC is in reach: what
// the panel does is fake, and so is the clipboard (see made). Do not press here rows that open a site.
func (f *fake) launcher(t *testing.T, w, h int) (*ui, func() []byte) {
	c, picture := paper(t, w, h)
	win := &window{c: c}
	u := made(&ui{lang: "pt", c: c, w: win, kit: canvas.NewKit(c), inbox: make(chan func(), 64), start: time.Now(), known: true, mx: -1, my: -1,
		scenes: map[string]*canvas.Picture{}, asked: map[string]bool{}, h: Host{Party: f, Do: func(string, map[string]any) map[string]any {
			return map[string]any{"prepared": true, "setup": map[string]any{"supported": true, "game": "x"}}
		}}})
	win.ui = u
	u.st.Prepared, u.st.Setup.Supported, u.st.Setup.Game, u.set.PlayerName = true, true, "x", "Pedro"
	u.clock = func() time.Time { return clockAt }
	u.habitsRead, u.toldPublic, u.readAt = true, 7, 1e9
	u.takeSight(look(f, f.st))
	return u, func() []byte { return picture().Pix }
}

// frames lets a few frames go by, without waiting for the fades.
func (u *ui) frames() {
	for range 3 {
		u.tick()
		if u.leave > 0 {
			f := u.after
			u.leave, u.after = 0, nil
			f()
		}
		u.c.Frame(u.draw)
	}
}

func (u *ui) until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(4 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("waited for nothing:", what)
		}
		u.frames()
	}
}

// states are all the ways things may be, by name.
var states = map[string]func(*fake){
	"nothing": func(f *fake) {},
	"list":    func(f *fake) { f.list = servers() },
	"loading": func(f *fake) { f.list = panel.ServerList{Loading: true} },
	"offline": func(f *fake) { f.list = panel.ServerList{Trouble: panel.ListOffline, At: clockAt} },
	"spoiled": func(f *fake) { f.list = panel.ServerList{Trouble: panel.ListSpoiled, At: clockAt} },
	"crowd":   func(f *fake) { f.list = crowd(300) },
	"hosting": func(f *fake) { f.list = servers(); f.hosting() },
	"making":  func(f *fake) { f.hosting(); f.st.CodeState, f.st.Code = panel.CodeMaking, "" },
	"failed": func(f *fake) {
		f.hosting()
		f.st.CodeState, f.st.Code, f.st.Problem = panel.CodeFailed, "", "O servidor parou de responder"
	},
	"closing": func(f *fake) { f.hosting(); f.st.Phase, f.st.View = panel.PhaseClosing, nil },
	"owes": func(f *fake) {
		v := f.hosting()
		v.Server.Owes, v.Server.Locked, v.Server.Public, v.Server.Name, f.st.Listed = true, true, false, "Noite de RE do Marcos", false
	},
	"chosen":    func(f *fake) { v := f.guest(); v.Heir = v.You },
	"elsewhere": func(f *fake) { f.hosting(); f.st.Elsewhere = direct.Found{ID: "bia", Name: "Bia"} },
	"heirno":    func(f *fake) { v := f.hosting(); v.Heir = ""; f.st.HeirNo = direct.Found{ID: "bia", Name: "Bia"} },
	"vote":      func(f *fake) { f.hosting().Vote = ballot() },
	"guest":     func(f *fake) { f.list = servers(); f.guest() },
	"helper": func(f *fake) {
		v := f.guest()
		v.Role, v.Members[1].Role = hub.Helper, hub.Helper
		v.Asking = []hub.Asker{{ID: "duda", Profile: hub.Profile{Name: "Duda"}}}
	},
	"voting": func(f *fake) { f.guest().Vote = ballot() },
	"lost":   func(f *fake) { f.guest(); f.st.Lost = true },
	"fell": func(f *fake) {
		f.guest()
		f.st.Phase, f.st.Fall = panel.PhaseFell, &panel.Fall{Next: direct.Found{ID: "bia", Name: "Bia"}}
	},
	"fellhere":   func(f *fake) { f.guest(); f.st.Phase, f.st.Fall = panel.PhaseFell, &panel.Fall{Here: true} },
	"fellnobody": func(f *fake) { f.guest(); f.st.Phase, f.st.Fall = panel.PhaseFell, &panel.Fall{Nobody: true} },
	"old":        func(f *fake) { f.going(panel.PhaseThere, hub.Answer{State: hub.In}, ""); f.st.Old = true },
	"looking":    func(f *fake) { f.going(panel.PhaseLooking, hub.Answer{}, "") },
	"asked":      func(f *fake) { f.going(panel.PhaseAsked, hub.Answer{}, "") },
	"reply":      func(f *fake) { f.going(panel.PhaseReply, hub.Answer{}, ""); f.st.Reply = "resposta" },
	"linking":    func(f *fake) { f.going(panel.PhaseLinking, hub.Answer{}, "") },
	"queue": func(f *fake) {
		f.list = servers()
		f.going(panel.PhaseThere, hub.Answer{State: hub.Queue, Place: 2}, "")
	},
	"waiting": func(f *fake) { f.going(panel.PhaseThere, hub.Answer{State: hub.Waiting}, "") },
	"password": func(f *fake) {
		f.list = servers()
		f.going(panel.PhaseOver, hub.Answer{State: hub.Password, Wrong: true, Left: 4}, "")
	},
	"tries": func(f *fake) { f.going(panel.PhaseOver, hub.Answer{State: hub.Password, Until: at(5)}, "") },
	"banned": func(f *fake) {
		f.going(panel.PhaseOver, hub.Answer{State: hub.Refused, Why: hub.WhyBanned, Reason: "Ofensas no chat", Until: at(24 * 60)}, "")
	},
	"refused":  func(f *fake) { f.going(panel.PhaseOver, hub.Answer{State: hub.Refused, Why: hub.WhyNo}, "") },
	"problem":  func(f *fake) { f.going(panel.PhaseOver, hub.Answer{}, "O servidor parou de responder") },
	"replaced": func(f *fake) { f.going(panel.PhaseReplaced, hub.Answer{}, "") },
}

func ballot() *hub.Vote {
	return &hub.Vote{ID: 7, By: "Marcos", Question: "Aumentar para 10 minutos?", Options: []string{"Sim", "Não"}, Left: 18000, Winner: -1,
		Ballots: []hub.Ballot{{ID: "bia", Name: "Bia", Choice: 0}, {ID: "rafa", Name: "Rafa", Choice: 1}}}
}

var friendPages = []string{"", "host", "join", "ways", "server", "person", "ban", "bans", "score", "vote", "profile", "chatlook", "invite", "friends", "bots", "options"}

// fits says whether the launcher would ever show a page with things like this.
func (u *ui) fits(page string) bool {
	s := u.sight
	switch page {
	case "server":
		return s.inside()
	case "person", "score", "vote":
		return s.open()
	case "ban", "bans", "invite":
		return s.Hosting && s.View != nil
	}
	return true
}

// at goes to a page as if the player had come by the usual way.
func (u *ui) at(page string) {
	u.box, u.field, u.edit, u.leave, u.after, u.busy = nil, nil, "", 0, nil, false
	u.who, u.friend, u.ban = "rafa", friend{Name: "Bia", ID: "bia"}, ban{id: "rafa", name: "Rafa", time: 1}
	u.parents["profile"], u.parents["chatlook"], u.parents["friends"] = "", "profile", ""
	for _, p := range []string{"person", "score", "vote", "bans", "invite"} {
		u.parents[p] = u.serverPage()
	}
	u.page, u.sel[page], u.running = page, 0, map[string]bool{}
}

// From every page, in every state, Back alone leads to the title, by the keyboard and by the controller, and the arrows
// reach every row.
func TestNoDeadEnds(t *testing.T) {
	for _, name := range slices.Sorted(maps.Keys(states)) {
		f := newFake()
		states[name](f)
		u, _ := f.launcher(t, 1280, 720)
		for _, page := range friendPages {
			if !u.fits(page) {
				continue
			}
			u.at(page)
			if page != "" && page != "join" {
				rows := u.rows()
				seen := map[int]bool{u.chosen(rows): true}
				for range rows {
					u.key(keyDown)
					seen[u.chosen(rows)] = true
				}
				for i, r := range rows {
					if r.kind != kSection && !seen[i] {
						t.Errorf("%s: %s: no way to %q", name, page, r.label)
					}
				}
			}
			for _, pad := range []bool{false, true} {
				u.at(page)
				u.usingPad = pad
				u.frames()
				for n := 0; (u.page != "" || u.box != nil) && n < 12; n++ {
					if pad {
						u.key(keyBack)
					} else {
						u.keyDown(0x1B, false)
					}
					u.frames()
				}
				if u.page != "" || u.box != nil {
					t.Errorf("%s: no way out of %q, stuck in %q, %+v", name, page, u.page, u.box)
				}
			}
		}
	}
}

// The news come from another goroutine, many at a time, while the window draws and the player uses the keys.
func TestFeed(t *testing.T) {
	f := newFake()
	f.st.Mark = 1
	u, _ := f.launcher(t, 1280, 720)
	u.sighted = false
	go u.feed()
	u.until(t, "the first sight", func() bool { return u.sighted })
	f.change(func() { f.guest() })
	u.until(t, "to be inside", func() bool { return u.sight.inside() })
	u.at("server")
	for i := range 200 {
		f.change(func() {
			v := *f.st.View
			v.Ready = i % 4
			f.st.View = &v
			f.st.Events = append(slices.Clone(f.st.Events), hub.Event{ID: uint64(100 + i), Kind: hub.EvChat, From: "bia", Name: "Bia", Text: fmt.Sprint("linha ", i)})
		})
		if i%10 == 0 {
			u.key(keyDown)
			u.frames()
		}
	}
	u.until(t, "the last line", func() bool { l := u.sight.Events; return len(l) > 0 && l[len(l)-1].Text == "linha 199" })
	if u.frames(); u.unread() != 0 {
		t.Error("what shows is read:", u.unread())
	}
	u.fold(true)
	f.change(func() {
		f.st.Events = append(slices.Clone(f.st.Events), hub.Event{ID: 400, Kind: hub.EvChat, From: "bia", Name: "Bia", Text: "oi"}, hub.Event{ID: 401, Kind: hub.EvChat, From: "me", Name: "Pedro", Text: "eu"})
	})
	u.until(t, "one not read", func() bool { return u.unread() == 1 })
	f.change(func() {
		f.going(panel.PhaseOver, hub.Answer{State: hub.Out, Why: hub.WhyKicked, Reason: "teste"}, "")
	})
	u.until(t, "the reason", func() bool { return u.box != nil && strings.Contains(u.box.text, "teste") })
	u.key(keyOK)
	u.until(t, "to leave the page and put it away", func() bool { return u.page != "server" && f.times("leave") == 1 })
}

func rowOf(t *testing.T, u *ui, id string) row {
	t.Helper()
	l := u.rows()
	i := slices.IndexFunc(l, func(r row) bool { return r.id == id })
	if i < 0 {
		t.Fatal("no row ", id)
	}
	return l[i]
}

// Two clicks, or a key held down, do a thing once.
func TestOnce(t *testing.T) {
	f := newFake()
	f.hosting()
	f.slow = 60 * time.Millisecond
	u, _ := f.launcher(t, 1280, 720)
	u.at("host")
	for _, id := range []string{"call", "askduda"} {
		for range 3 {
			if r := rowOf(t, u, id); r.act != nil {
				r.act()
			} else {
				r.set(0)
			}
		}
	}
	u.chat.put("oi")
	u.writing(u.chat.field)
	for range 3 {
		u.say()
	}
	u.until(t, "them to be done", func() bool { return len(u.running) == 0 })
	for _, what := range []string{hub.Call, hub.Accept, hub.Say} {
		if n := f.times(what); n != 1 {
			t.Errorf("%s was done %d times", what, n)
		}
	}
	f.mu.Lock()
	f.fail = &hub.Error{Code: hub.ErrWait, Wait: 2}
	f.mu.Unlock()
	u.chat.put("de novo")
	u.say()
	u.until(t, "what was written to come back", func() bool { return u.chat.Text() == "de novo" })
}

// The first time of each kind of public server tells what it means, with the safe way chosen; not again after a yes.
func TestPublicWarning(t *testing.T) {
	f := newFake()
	u, _ := f.launcher(t, 1280, 720)
	u.toldPublic = 0
	u.at("host")
	open := func() {
		u.until(t, "to be free", func() bool { return !u.busy })
		u.box = nil
		u.openServer()
	}
	for _, k := range []struct{ password, confirm bool }{{false, true}, {false, false}, {true, false}} {
		u.fs.Server.Public, u.fs.Server.Password, u.fs.Server.Confirm, u.password = true, k.password, k.confirm, "dificil123"
		n := f.times("open")
		if open(); u.box == nil || u.box.text != u.tr("sv_ip_warning") || u.box.sel != 0 || u.box.labels[0] != u.tr("sv_make_private") {
			t.Fatalf("no warning for %+v", k)
		}
		u.box.acts[1]()
		u.until(t, "to open", func() bool { return f.times("open") == n+1 && !u.busy })
		open()
		if u.box != nil && u.box.text == u.tr("sv_ip_warning") {
			t.Errorf("told twice: %+v", k)
		}
		u.until(t, "to open again", func() bool { return f.times("open") == n+2 && !u.busy })
		if o := f.opened[n]; !o.Public || (o.Password != nil && *o.Password != "") != k.password {
			t.Errorf("%+v: %+v", k, o)
		}
	}
	u.toldPublic, u.fs.Server.Password, u.password = 0, false, "" // now the safe answer
	n := f.times("open")
	open()
	if len(u.box.acts) == 0 {
		t.Fatalf("%q %+v told %d", u.box.text, u.fs.Server, u.toldPublic)
	}
	u.box.acts[0]()
	if u.frames(); u.fs.Server.Public || f.times("open") != n {
		t.Error("it is not private, or it opened without a password")
	}
	if rowOf(t, u, "random").act(); len(u.password) < hub.MinListed || u.passwordFault() != "" {
		t.Error("no password was made")
	}
	if a, b := randomPassword(), randomPassword(); a == b || len(a) != 14 {
		t.Error("the same password twice, or a short one")
	}
}

// A server that was of somebody else is closed. Its new host sees what it is called, and opening it to the public goes
// through the warning, even for who was told about it before.
func TestTookOver(t *testing.T) {
	f := newFake()
	f.guest()
	f.st.Mark = 1
	u, _ := f.launcher(t, 1280, 720)
	u.sighted = false
	go u.feed()
	u.until(t, "the first sight", func() bool { return u.sighted })
	u.toldPublic = 7
	f.change(func() {
		states["owes"](f)
		f.st.View.Server.Welcome = "entrem todos"
		f.st.Events = append(f.st.Events, hub.Event{ID: 99, Kind: hub.EvTook, From: f.st.View.You, Name: "Pedro"})
	})
	u.until(t, "to be told", func() bool { u.partyTick(); return u.box != nil })
	if b := u.box; !strings.Contains(b.text, "você assumiu o servidor") || !strings.Contains(b.text, "Noite de RE do Marcos") || !strings.Contains(b.text, "entrem todos") || b.sel != 2 || b.acts[2] != nil {
		t.Fatalf("%+v", b)
	}
	u.choose(0)
	if b := u.box; b == nil || b.text != u.tr("sv_ip_warning") || b.sel != 1 || b.acts[1] != nil || f.times(hub.Change) != 0 {
		t.Fatalf("no warning: %+v", b)
	}
	u.choose(0)
	u.until(t, "to open it", func() bool { return f.times(hub.Change) == 1 })
	f.mu.Lock()
	s := f.acts[len(f.acts)-1].Settings
	f.mu.Unlock()
	if !s.Public || !s.Confirm || s.Locked || s.Password == nil || *s.Password != "" || s.Name != "Noite de RE do Marcos" {
		t.Errorf("%+v", s)
	}
}

// Who is chosen to be the next host is asked once, and may say no. So is a host whose group went elsewhere.
func TestQuestions(t *testing.T) {
	f := newFake()
	f.guest().Heir = ""
	f.st.Mark = 1
	u, _ := f.launcher(t, 1280, 720)
	u.sighted = false
	go u.feed()
	u.until(t, "the first sight", func() bool { return u.sighted })
	asked := func(text string) {
		t.Helper()
		u.until(t, "to be asked", func() bool { u.partyTick(); return u.box != nil })
		if !strings.Contains(u.box.text, text) || u.box.sel != 1 {
			t.Fatalf("%+v", u.box)
		}
	}
	f.change(func() { states["chosen"](f) })
	asked("escolheu você")
	u.choose(1)
	if u.partyTick(); u.box != nil || f.times("takeover no") != 0 {
		t.Error("asked again, or said no by itself")
	}
	f.change(func() { f.guest().Heir = "" })
	u.until(t, "another choice", func() bool { return u.sight.View.Heir == "" })
	f.change(func() { states["chosen"](f) })
	asked("escolheu você")
	u.choose(0)
	u.until(t, "a no", func() bool { return f.times("takeover no") == 1 })
	f.change(func() { states["elsewhere"](f) })
	asked("continuou com Bia")
	u.choose(1)
	u.until(t, "to stay", func() bool { return f.times("stay") == 1 })
	if f.times("follow") != 0 {
		t.Error("followed")
	}
}

func TestShortPassword(t *testing.T) {
	u, _ := newFake().launcher(t, 1280, 720)
	u.fs.Server.Public, u.fs.Server.Password = true, true
	if u.passwordRow("ds_sv_secret").commit("curta") || u.password != "" {
		t.Error("too short for a public server")
	}
	u.fs.Server.Public = false
	if !u.passwordRow("ds_sv_secret").commit("curta") {
		t.Error("enough for a private one")
	}
	if r := u.passwordRow("ds_sv_secret"); !r.secret || r.more == nil {
		t.Error("it shows")
	} else if r.more(); u.passwordRow("ds_sv_secret").secret {
		t.Error("it does not show when asked to")
	}
}

// A wrong password asks again, for the same server, and does not keep what was written.
func TestHowItEnds(t *testing.T) {
	f := newFake()
	states["password"](f)
	u, _ := f.launcher(t, 1280, 720)
	u.lastJoin, u.lastName = panel.Join{Where: "s3"}, "Só veteranos"
	u.frames()
	if u.box == nil || u.box.field == nil || !strings.Contains(u.box.text, "4") {
		t.Fatalf("%+v", u.box)
	}
	for _, c := range "segredo1" {
		u.typed(c)
	}
	u.keyDown(0x0D, false)
	u.until(t, "to ask", func() bool { return f.times("join") == 1 && !u.busy })
	if j := f.joined[0]; j.Where != "s3" || j.Password != "segredo1" {
		t.Error("asked for", j.Where)
	}
	if u.lastJoin.Password != "" {
		t.Error("the password stayed")
	}
}

// 300 servers are as quick to draw as the ones that fit.
func TestManyServers(t *testing.T) {
	f := newFake()
	f.list = crowd(300)
	u, _ := f.launcher(t, 1280, 720)
	u.at("join")
	u.table.zone = zoneList
	u.frames()
	if u.table.rows > 16 || len(u.hits) > 60 {
		t.Errorf("%d rows, %d places", u.table.rows, len(u.hits))
	}
	start := time.Now()
	for range 299 {
		u.key(keyDown)
		u.c.Frame(u.draw)
	}
	t.Log("each frame, drawn by the processor:", time.Since(start)/299)
	if u.table.at != 299 || u.table.top != 300-u.table.rows {
		t.Error("at", u.table.at, u.table.top)
	}
	f.change(func() { f.list = crowd(3) }) // it shrank under the player
	u.takeSight(look(f, f.st))
	u.frames()
	if u.table.at != 2 || u.table.top != 0 {
		t.Error("at", u.table.at, u.table.top)
	}
}

// The search is heard at once, the titles put in order, and the chosen server stays chosen when the list changes.
func TestTable(t *testing.T) {
	f := newFake()
	f.list = servers()
	u, _ := f.launcher(t, 1280, 720)
	u.at("join")
	u.writing(u.table.find)
	for _, c := range "rpd" {
		u.typed(c)
	}
	if l, _ := u.serverLines(); len(l) != 2 {
		t.Error(ids(l))
	}
	u.field = nil
	u.table.zone = zoneList
	u.keyDown(0x1B, false)
	if l, _ := u.serverLines(); len(l) != 10 || u.page != "join" {
		t.Error("Back clears the search first")
	}
	u.order(colSeats)
	if l, _ := u.serverLines(); l[0].id != "s4" {
		t.Error("the fullest first:", ids(l))
	}
	u.order(colSeats)
	u.order(colSeats)
	if u.table.sort != colNone {
		t.Error("the third time goes back to the usual order")
	}
	l, _ := u.serverLines()
	u.chooseLine(l, slices.IndexFunc(l, func(e entry) bool { return e.id == "s5" }))
	f.list.Servers = slices.Delete(slices.Clone(f.list.Servers), 0, 2)
	u.takeSight(look(f, f.st))
	if l, i := u.serverLines(); l[i].id != "s5" {
		t.Error("another server is under the key", l[i].id)
	}
	u.playNow()
	u.until(t, "to join", func() bool { return f.times("join") == 1 })
	if f.joined[0].Where != "s5" {
		t.Error(f.joined)
	}
}

// The letters of the window go to the field that is open, whole ones and halves, and the key that opened it does not.
func TestTyping(t *testing.T) {
	u, _ := newFake().launcher(t, 1280, 720)
	u.at("join")
	u.table.zone, u.table.top4 = zoneTop, topFind
	u.keyDown(0x20, false)
	if u.field != u.table.find {
		t.Fatal("the space did not open the search")
	}
	for _, c := range []rune{' ', 'ç', 'ã', 0xD83D, 0xDE00, '\r', 1} {
		if c == 'ç' {
			u.keyDown(0xBA, false)
		}
		u.typed(c)
	}
	if s := u.table.find.Text(); s != "çã😀" {
		t.Errorf("%q", s)
	}
}

// What strangers write never goes out of its place, and never breaks the list.
func TestStrangers(t *testing.T) {
	f := newFake()
	for i, s := range []string{strings.Repeat("W", 24), strings.Repeat("漢", 24), "", strings.Repeat("👾", 24), "a\u0301\u0302\u0303b", "\u202eevil"} {
		f.list.Servers = append(f.list.Servers, card(fmt.Sprint("x", i), s, s, 99, 6, true, listing.Entry(9), "??"))
	}
	u, _ := f.launcher(t, 1280, 720)
	u.at("join")
	for range 4 {
		u.frames()
		u.key(keyDown)
	}
}

func TestWrong(t *testing.T) {
	u, _ := newFake().launcher(t, 1280, 720)
	u.wrong(&hub.Error{Code: hub.ErrGone})
	if u.box != nil || u.notice != u.tr("er_gone") {
		t.Error(u.notice)
	}
	u.wrong(errors.New("O servidor não respondeu"))
	if u.box == nil {
		t.Error("not told")
	}
}

// The name of every page fits beside the strip of who is waiting, in every language.
func TestTitlesFit(t *testing.T) {
	f := newFake()
	states["queue"](f)
	u, _ := f.launcher(t, 1280, 720)
	u.c.Frame(u.draw)
	room := u.stripLeft() - u.margin() - 20
	for _, u.lang = range []string{"pt", "en", "es"} {
		for page, key := range pageTitles {
			if w := u.c.Width(u.font("tech", 25, false), strings.ToUpper(u.tr(key))); w > room && page != "server" && page != "person" && page != "ban" {
				t.Errorf("%s: %q is %.0f wide, for %.0f", page, u.tr(key), w, room)
			}
		}
	}
}

// Going through a page with the keys, the chosen row is always whole.
func TestChosenRowIsWhole(t *testing.T) {
	for _, name := range []string{"nothing", "hosting", "guest", "helper", "voting", "owes"} {
		f := newFake()
		states[name](f)
		u, _ := f.launcher(t, 1280, 720)
		for _, page := range []string{"host", "server", "person", "profile", "bots", "options"} {
			if !u.fits(page) {
				continue
			}
			u.at(page)
			u.scroll, u.reveal = 0, true
			for _, k := range []int{keyDown, keyUp} {
				for range u.rows() {
					u.key(k)
					for range 3 {
						u.dt = 1
						u.c.Frame(u.draw)
					}
					rows := u.rows()
					sel, top := u.chosen(rows), 0.0
					if rows[sel].big {
						continue
					}
					for i := range sel {
						top += height(rows, i)
					}
					top += height(rows, sel) - rowHeight
					if room := u.c.H - 83 - listTop; top < u.scroll-1 || top+rowHeight > u.scroll+room+1 {
						t.Errorf("%s: %s: %q is cut: %.0f in %.0f to %.0f", name, page, rows[sel].label, top, u.scroll, u.scroll+room)
					}
				}
			}
		}
	}
}

// It begins where there is something to do.
func TestFirstInside(t *testing.T) {
	for name, want := range map[string]string{"guest": "ready", "voting": "opt0", "helper": "askduda", "lost": "ready"} {
		f := newFake()
		states[name](f)
		u, _ := f.launcher(t, 1280, 720)
		u.arrive("server", "")
		if rows := u.rows(); rows[u.chosen(rows)].id != want {
			t.Errorf("%s: %s", name, rows[u.chosen(rows)].id)
		}
	}
}

// While nobody hosts nothing is sent, what was written stays, and it goes once the server is back.
func TestNothingIsSaidToNobody(t *testing.T) {
	for _, name := range []string{"lost", "fell", "fellhere", "fellnobody"} {
		f := newFake()
		states[name](f)
		u, _ := f.launcher(t, 1280, 720)
		u.at("server")
		u.chat.put("oi")
		u.say()
		if u.frames(); f.times(hub.Say) != 0 || u.chat.Text() != "oi" {
			t.Error(name, "it was sent or lost")
		}
		if _, _, _, beat := u.state(); beat != 0 {
			t.Error(name, "the heart still beats")
		}
		f.guest()
		u.takeSight(look(f, f.st))
		u.say()
		u.until(t, "it to be sent", func() bool { return f.times(hub.Say) == 1 })
	}
}

// A friend who opens a server is told about once, and not if they do not want it.
func TestFriendOpened(t *testing.T) {
	f := newFake()
	u, _ := f.launcher(t, 1280, 720)
	u.page, u.metServers, u.opened = "home", map[string]bool{}, entry{}
	see := func(at int, l ...panel.ListedServer) *sight {
		s := &sight{list: panel.ServerList{KnownAt: time.Unix(int64(at), 0), Servers: l}}
		return s
	}
	one := card("ana", "Sala", "Ana", 1, 6, false, listing.Free, "sa")
	u.friendsOpened(see(0), see(1, one))
	if u.opened.id != "" {
		t.Error("told about a stranger")
	}
	u.friendsOpened(see(1, one), see(2))
	one.Person.Friend, one.Quiet = true, true
	if u.friendsOpened(see(2), see(3, one)); u.opened.id != "" {
		t.Error("told about who does not want it")
	}
	u.friendsOpened(see(3, one), see(4))
	one.Quiet = false
	if u.friendsOpened(see(4), see(5, one)); u.opened.id != "ana" {
		t.Error("not told")
	}
	u.opened = entry{}
	if u.friendsOpened(see(5, one), see(6, one)); u.opened.id != "" {
		t.Error("told twice")
	}
}

// A list that answered with nobody in it is not a list that did not answer.
func TestEmptyListIsNotOffline(t *testing.T) {
	for trouble, want := range map[string][2]string{
		panel.ListEmpty:   {"tb_fresh", "tb_no_free_none"},
		panel.ListOffline: {"tb_offline", "tb_no_free_list"},
	} {
		u, _ := (&fake{}).launcher(t, 1280, 720)
		u.sight.list = panel.ServerList{Trouble: trouble, At: u.now()}
		if got := canvas.Plain(u.age()); got != u.tr(want[0])+" · F5 Atualizar" {
			t.Errorf("%s: %q", trouble, got)
		}
		if u.playNow(); u.box == nil || u.box.text != u.tr(want[1]) {
			t.Errorf("%s: wrong reason for not playing", trouble)
		}
	}
}
