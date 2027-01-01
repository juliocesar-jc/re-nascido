package launcher

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/direct"
	"renascido/internal/hub"
	"renascido/internal/listing"
	"renascido/internal/panel"
	"renascido/internal/setup"
)

// TestFriendPictures draws every screen of the server of friends in the three languages and three sizes of window. No text
// of the launcher may be cut, and no two things to click may lie one over the other. With RENASCIDO_TELAS it writes the
// pictures there; RENASCIDO_JOGO is a copy of the game, for its scenes.
func TestFriendPictures(t *testing.T) {
	dir, game := os.Getenv("RENASCIDO_TELAS"), os.Getenv("RENASCIDO_JOGO")
	logo, _ := os.ReadFile("../panel/logo.png")
	canvas.UseButtons(setup.Buttons(game))
	t.Cleanup(func() { canvas.UseButtons(nil) })
	for _, size := range [][2]int{{1280, 720}, {1500, 1000}, {960, 540}} {
		for _, lang := range []string{"pt", "en", "es"} {
			t.Run(fmt.Sprint(size[1], lang), func(t *testing.T) {
				t.Parallel()
				runtime.LockOSThread()
				friendPictures(t, size, lang, dir, game, logo)
			})
		}
	}
}

func friendPictures(t *testing.T, size [2]int, lang, dir, game string, logo []byte) {
	hit := func(name string, u *ui) {
		for i, a := range u.hits {
			for _, b := range u.hits[i+1:] {
				w, h := min(a.r.R, b.r.R)-max(a.r.L, b.r.L), min(a.r.B, b.r.B)-max(a.r.T, b.r.T)
				inside := func(a, b canvas.Rect) bool { return a.L >= b.L-1 && a.R <= b.R+1 && a.T >= b.T-1 && a.B <= b.B+1 }
				if w > 3 && h > 3 && !inside(a.r, b.r) && !inside(b.r, a.r) {
					t.Errorf("%s: one over the other: %v %v", name, a.r, b.r)
				}
			}
		}
	}
	{
		c, picture := paper(t, size[0], size[1])
		w := &window{c: c}
		u := made(&ui{c: c, w: w, kit: canvas.NewKit(c), inbox: make(chan func(), 64), start: time.Now(), known: true, mx: -1, my: -1, scenes: map[string]*canvas.Picture{}, asked: map[string]bool{},
			h: Host{Logo: logo, Do: func(string, map[string]any) map[string]any { return map[string]any{} }}})
		w.ui = u
		u.clock = func() time.Time { return clockAt }
		u.habitsRead, u.toldPublic, u.readAt = true, 7, 1e9
		u.sceneDir = game
		hold := os.Getenv("RENASCIDO_CONTROLE") // "", "xbox" or "ps5"
		without := map[string]bool{}
		cuts := map[string]bool{}
		name := ""
		c.Cut = func(s string) {
			if !cuts[name+s] {
				cuts[name+s] = true
				t.Errorf("%dx%d %s: cut: %q", size[0], size[1], name, s)
			}
		}
		paint := func() {
			u.t, u.dt = 7.3, 1
			if hold != "" {
				u.usingPad, u.psPad = true, map[string]int{"ps5": 5}[hold]
			}
			if u.box != nil {
				u.box.since = 0
			}
			u.pageAt, u.tabAt, u.selAt, u.menuAt, u.sceneAt, u.leave, u.noteAt = 0, 0, 6.85, 0, 0, 0, 6
			c.Frame(func() {
				c.Fill(canvas.Box(0, 0, c.W, c.H), canvas.RGB(0, 0, 0))
				u.draw()
			})
		}
		shot := func(save bool) {
			paint()
			for range 300 {
				missing := false
				for s := range u.asked {
					missing = missing || u.scenes[s] == nil && !without[s]
				}
				if !missing || game == "" {
					break
				}
				time.Sleep(10 * time.Millisecond)
				for more := true; more; {
					select {
					case f := <-u.inbox:
						f()
					default:
						more = false
					}
				}
			}
			for s := range u.asked {
				without[s] = u.scenes[s] == nil // this copy does not have it: not waited for again
			}
			paint()
			paint() // the lists find their place in the first
			hit(name, u)
			if dir == "" || !save {
				return
			}
			f, err := os.Create(filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			png.Encode(f, picture())
		}
		{
			u.lang = lang
			for _, s := range friendShots {
				f := newFake()
				states[s.state](f)
				if s.change != nil {
					s.change(f)
				}
				u.p, u.fs, u.password, u.notice, u.usingPad, u.reveal, u.chat.folded, u.overTold = f, f.set, "", "", s.pad, true, false, false
				u.table, u.chat.field, u.shown = newTable(), newField(hub.MaxChat, false), map[string]bool{}
				u.st.Prepared, u.st.Setup.Supported, u.st.Setup.Game, u.set.PlayerName, u.st.Root = true, true, or(game, "x"), "Pedro", ""
				u.st.Hosts = []found{{ID: "near", Name: "Nico", Players: 2, Same: true}}
				u.sight = &sight{}
				u.takeSight(look(f, f.st))
				u.toAsk = question{}
				u.at(s.page)
				u.scroll, u.chat.up = 0, 0
				if s.page == "server" {
					u.choosen(u.firstInside())
				}
				name = fmt.Sprintf("%s %d %s", s.name, size[1], lang)
				if s.row != "" {
					i := slices.IndexFunc(u.rows(), func(r row) bool { return r.id == s.row })
					if i < 0 {
						t.Errorf("%s: no row %q", name, s.row)
						continue
					}
					u.sel[u.place()] = i
				}
				if s.then != nil {
					s.then(u)
				}
				shot(size[1] == 720 || lang == "pt")
				if s.every && u.page != "" && u.page != "join" {
					for i, r := range u.rows() {
						if r.kind != kSection {
							u.sel[u.place()], u.reveal = i, true
							shot(false)
						}
					}
				}
			}
		}
	}
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

type friendShot struct {
	name, state, page, row string
	every                  bool // the texts of every row are looked at, not only of the chosen one
	pad                    bool
	change                 func(*fake)
	then                   func(*ui)
}

func ended(u *ui) { u.lastJoin, u.lastName = panel.Join{Where: "s3"}, "Só veteranos"; u.ended() }

var friendShots = []friendShot{
	{name: "01 list", state: "list", page: "join"},
	{name: "01b list pad", state: "list", page: "join", pad: true, then: func(u *ui) { l, _ := u.serverLines(); u.chooseLine(l, 5) }},
	{name: "01c list filter", state: "list", page: "join", then: func(u *ui) { u.table.chip, u.table.zone = chipSeat, zoneChips }},
	{name: "01d list order", state: "list", page: "join", then: func(u *ui) { u.order(colSeats); u.table.zone = zoneOrder }},
	{name: "01e list crowd", state: "crowd", page: "join", then: func(u *ui) { l, _ := u.serverLines(); u.table.rows = 9; u.chooseLine(l, 150) }},
	{name: "01f loading", state: "loading", page: "join", then: func(u *ui) { u.st.Hosts = nil }},
	{name: "01g offline", state: "offline", page: "join", then: func(u *ui) { u.st.Hosts = nil }},
	{name: "01h spoiled", state: "spoiled", page: "join", then: func(u *ui) { u.st.Hosts = nil }},
	{name: "01g2 offline near", state: "offline", page: "join"},
	{name: "01k no free", state: "list", page: "join", change: func(f *fake) {
		f.list.Servers = slices.DeleteFunc(f.list.Servers, func(s panel.ListedServer) bool { return s.Entry == listing.Free })
		f.list.Servers[0].Person.Friend = false
	}, then: func(u *ui) { u.st.Hosts = nil; u.playNow() }},
	{name: "01l none", state: "nothing", page: "join", change: func(f *fake) { f.list.At = clockAt }, then: func(u *ui) { u.st.Hosts = nil; u.playNow() }},
	{name: "01m no list", state: "offline", page: "join", then: func(u *ui) { u.st.Hosts = nil; u.playNow() }},
	{name: "01n all full", state: "list", page: "join", change: func(f *fake) { f.list.Servers = f.list.Servers[3:4] }, then: func(u *ui) { u.st.Hosts = nil; u.playNow() }},
	{name: "01i empty", state: "nothing", page: "join", then: func(u *ui) { u.st.Hosts = nil }},
	{name: "01j code", state: "list", page: "join", then: func(u *ui) {
		u.table.zone, u.table.top4 = zoneTop, topCode
		u.table.code.put("ABCDE-FGHJK")
		u.writing(u.table.code)
	}},
	{name: "02 search", state: "list", page: "join", then: func(u *ui) {
		u.table.zone, u.table.top4 = zoneTop, topFind
		u.table.find.put("rpd")
		u.writing(u.table.find)
	}},
	{name: "02b nothing found", state: "list", page: "join", then: func(u *ui) { u.table.find.put("zzzz") }},
	{name: "03 password", state: "list", page: "join", then: func(u *ui) {
		u.askPassword(panel.Join{Where: "s3"}, "Só veteranos", u.tr("pw_asks", "Só veteranos"))
		u.box.field.put("segredo1")
	}},
	{name: "03b wrong", state: "password", page: "join", then: ended},
	{name: "03c tries", state: "tries", page: "join", then: ended},
	{name: "03d banned", state: "banned", page: "join", then: ended},
	{name: "03e refused", state: "refused", page: "join", then: ended},
	{name: "03f problem", state: "problem", page: "join", then: ended},
	{name: "03g full", state: "refused", page: "join", change: func(f *fake) { f.st.Answer.Why = hub.WhyFull }, then: ended},
	{name: "03i locked", state: "refused", page: "join", change: func(f *fake) { f.st.Answer.Why = hub.WhyLocked }, then: ended},
	{name: "03j kicked", state: "refused", page: "join", change: func(f *fake) { f.st.Answer = hub.Answer{State: hub.Out, Why: hub.WhyKicked, Reason: "linguagem"} }, then: ended},
	{name: "03k closed", state: "refused", page: "join", change: func(f *fake) { f.st.Answer = hub.Answer{State: hub.Out, Why: hub.WhyClosed} }, then: ended},
	{name: "04 queue", state: "queue", page: "join"},
	{name: "04b queue title", state: "queue", page: ""},
	{name: "04c looking", state: "looking", page: "join"},
	{name: "04d asked", state: "asked", page: "join"},
	{name: "04e linking", state: "linking", page: "join"},
	{name: "04f waiting", state: "waiting", page: "host"},
	{name: "04g reply", state: "reply", page: "ways", every: true},
	{name: "05 title", state: "list", page: ""},
	{name: "05b title hosting", state: "hosting", page: ""},
	{name: "05c title inside", state: "guest", page: ""},
	{name: "06 host", state: "nothing", page: "host", every: true},
	{name: "06b host password", state: "nothing", page: "host", row: "secret", every: true, change: func(f *fake) { f.set.Server.Password = true }},
	{name: "06c host private", state: "nothing", page: "host", row: "secret", every: true, change: func(f *fake) { f.set.Server.Public = false }},
	{name: "06d host network", state: "nothing", page: "host", every: true, change: func(f *fake) { f.set.Server.Network = true }},
	{name: "07 warning", state: "nothing", page: "host", then: func(u *ui) { u.toldPublic = 0; u.openKnowing(); u.toldPublic = 7 }},
	{name: "08 open", state: "hosting", page: "host", every: true},
	{name: "08b code making", state: "making", page: "host", every: true},
	{name: "08c code failed", state: "failed", page: "host", every: true},
	{name: "08d code seen", state: "hosting", page: "host", row: "code", then: func(u *ui) { u.shown["code"] = true }},
	{name: "08e owes", state: "owes", page: "host", row: "owes", every: true},
	{name: "08e2 took", state: "owes", page: "host", then: func(u *ui) { u.toAsk.took = true; u.questions() }},
	{name: "08e3 go public", state: "owes", page: "host", row: "gopublic"},
	{name: "08e4 go public warning", state: "owes", page: "host", row: "gopublic", then: func(u *ui) { u.publishTaken() }},
	{name: "08e5 elsewhere", state: "elsewhere", page: "host", then: func(u *ui) { u.toAsk.elsewhere = true; u.questions() }},
	{name: "08e6 heir no", state: "heirno", page: "host", row: "heir"},
	{name: "08f close", state: "hosting", page: "host", then: func(u *ui) { u.closeServer() }},
	{name: "08g closing", state: "closing", page: "host"},
	{name: "08h new password", state: "hosting", page: "host", then: func(u *ui) { u.setPassword(true) }},
	{name: "09 inside", state: "guest", page: "server", every: true},
	{name: "09b inside folded", state: "guest", page: "server", then: func(u *ui) { u.chat.folded = true }},
	{name: "09c helper", state: "helper", page: "server", every: true},
	{name: "09d old", state: "old", page: "server", every: true},
	{name: "09e writing", state: "guest", page: "server", then: func(u *ui) {
		u.chat.put("já vou, só um minuto")
		u.writing(u.chat.field)
	}},
	{name: "09f chosen", state: "chosen", page: "server", then: func(u *ui) { u.toAsk.heir = true; u.questions() }},
	{name: "09g may host", state: "chosen", page: "server", row: "mayhost"},
	{name: "10 fell", state: "fell", page: "server", every: true},
	{name: "10b fell here", state: "fellhere", page: "server"},
	{name: "10c fell nobody", state: "fellnobody", page: "server"},
	{name: "10d lost", state: "lost", page: "server", every: true},
	{name: "10f fell title", state: "fell", page: ""},
	{name: "10g lost title", state: "lost", page: ""},
	{name: "10h message waits", state: "lost", page: "server", then: func(u *ui) {
		u.chat.put("cadê todo mundo?")
		u.writing(u.chat.field)
		u.say()
	}},
	{name: "24a trouble hard", state: "password", page: "join", then: func(u *ui) {
		u.sight.Phase, u.sight.Answer, u.sight.Problem, u.sight.Trouble = panel.PhaseOver, hub.Answer{}, "x", panel.TroubleBothHard
		ended(u)
	}},
	{name: "24b trouble noway", state: "password", page: "join", then: func(u *ui) {
		u.sight.Phase, u.sight.Answer, u.sight.Problem, u.sight.Trouble = panel.PhaseOver, hub.Answer{}, "x", panel.TroubleNoWay
		ended(u)
	}},
	{name: "24c trouble board", state: "password", page: "join", then: func(u *ui) {
		u.sight.Phase, u.sight.Answer, u.sight.Problem, u.sight.Trouble = panel.PhaseOver, hub.Answer{}, "x", panel.TroubleBoard
		ended(u)
	}},
	{name: "24d trouble nocode", state: "password", page: "join", then: func(u *ui) {
		u.sight.Phase, u.sight.Answer, u.sight.Problem, u.sight.Trouble = panel.PhaseOver, hub.Answer{}, "x", panel.TroubleNoCode
		ended(u)
	}},
	{name: "24f trouble away", state: "password", page: "join", then: func(u *ui) {
		u.sight.Phase, u.sight.Answer, u.sight.Problem, u.sight.Trouble = panel.PhaseOver, hub.Answer{}, "x", panel.TroubleAway
		ended(u)
	}},
	{name: "24e missed", state: "hosting", page: "server", then: func(u *ui) {
		s := *u.sight
		s.Missed = panel.Missed{Who: direct.Found{Name: "Marcos"}, BothHard: true, At: time.Unix(9, 0)}
		u.box, u.edit = nil, ""
		u.takeSight(&s)
		if u.box == nil {
			panic("who hosts is not told")
		}
	}},
	{name: "10e replaced", state: "replaced", page: "join", then: ended},
	{name: "11 person", state: "hosting", page: "person", every: true},
	{name: "11b person guest", state: "guest", page: "person", every: true},
	{name: "12 ban", state: "hosting", page: "ban", every: true},
	{name: "13 bans", state: "hosting", page: "bans", every: true},
	{name: "13b no bans", state: "hosting", page: "bans", change: func(f *fake) { f.bans = nil }},
	{name: "14 score", state: "guest", page: "score", every: true},
	{name: "14b no score", state: "guest", page: "score", change: func(f *fake) { f.st.View.Score, f.st.View.Matches = nil, 0 }},
	{name: "15 vote", state: "hosting", page: "vote", every: true},
	{name: "15b voting", state: "voting", page: "server", every: true},
	{name: "16 profile", state: "list", page: "profile", every: true},
	{name: "16b take over", state: "list", page: "profile", row: "takeover"},
	{name: "16c hear", state: "list", page: "profile", row: "hear"},
	{name: "17 chat look", state: "guest", page: "chatlook", every: true},
	{name: "18 ways", state: "list", page: "ways", every: true},
	{name: "19 invite", state: "hosting", page: "invite", every: true},
	{name: "20 friends", state: "guest", page: "friends", every: true},
	{name: "21 bots with chat", state: "guest", page: "bots"},
	{name: "22 options with chat", state: "guest", page: "options"},
}
