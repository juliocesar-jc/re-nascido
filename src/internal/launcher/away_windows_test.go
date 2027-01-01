package launcher

import (
	"bytes"
	"strings"
	"testing"

	"renascido/internal/hub"
	"renascido/internal/panel"
)

// see is a change that comes from outside, as feed brings it.
func (f *fake) see(u *ui) {
	u.steady(func() { u.takeSight(look(f, f.st)) })
	u.frames()
}

// inClear tells whether a secret can be read in the rows of the page.
func inClear(u *ui, secret string) bool {
	for _, r := range u.rows() {
		if strings.Contains(r.text, secret) || strings.Contains(r.desc, secret) || strings.Contains(r.label, secret) {
			return true
		}
	}
	return false
}

func TestSecretsAreDots(t *testing.T) {
	f := newFake()
	f.guest().Room = "3083E"
	u, _ := f.launcher(t, 1280, 720)
	u.at("server")
	if inClear(u, "3083E") {
		t.Error("the password of the room is in clear")
	}
	rowOf(t, u, "room").more()
	if !inClear(u, "3083E") {
		t.Error("it does not show when asked")
	}
}

func TestCodeGoesAfterJoining(t *testing.T) {
	f := newFake()
	u, _ := f.launcher(t, 1280, 720)
	u.at("join")
	u.writing(u.table.code)
	u.table.code.put("4F7K2-9QX3M")
	u.joinCode()
	u.until(t, "join", func() bool { return f.times("join") == 1 && !u.busy })
	f.guest()
	f.see(u)
	if s := u.table.code.Text(); s != "" {
		t.Error("the code stays:", s)
	}
}

func TestChoiceIsOfOnePerson(t *testing.T) {
	f := newFake()
	f.hosting()
	u, _ := f.launcher(t, 1280, 720)
	u.at("host")
	u.frames()
	for _, id := range []string{"mute", "help"} {
		u.openPerson("bia")
		u.frames()
		rowOf(t, u, id).set(1)
		u.until(t, id, func() bool { return len(u.running) == 0 })
		if r := rowOf(t, u, id); r.at != 1 {
			t.Error(id, "does not show at once")
		}
		u.key(keyBack)
		u.frames()
		u.openPerson("rafa")
		u.frames()
		if r := rowOf(t, u, id); u.who != "rafa" || r.at != 0 {
			t.Error(u.who, id, "shows as", r.values[r.at])
		}
		u.key(keyBack)
		u.frames()
	}
}

func TestTitleKeepsTheChosen(t *testing.T) {
	f := newFake()
	f.guest()
	u, _ := f.launcher(t, 1280, 720)
	u.at("")
	u.choosen("h_profile")
	f.st = panel.FriendsState{Mark: 9} // "the server you are on" leaves the menu
	f.see(u)
	u.at("")
	u.choosen("h_profile")
	f.guest()
	u.steady(func() { u.takeSight(look(f, f.st)) })
	if id := u.chosenID(); u.page == "" && id != "h_profile" {
		t.Error("now on", id)
	}
}

// What the player was about to press went away: Enter is not for who took its place.
func TestEnterIsNotForTheNext(t *testing.T) {
	f := newFake()
	v := f.hosting()
	v.Asking = []hub.Asker{{ID: "duda", Profile: hub.Profile{Name: "Duda"}}, {ID: "zeca", Profile: hub.Profile{Name: "Zeca"}}}
	u, _ := f.launcher(t, 1280, 720)
	u.at("host")
	u.frames()
	u.choosen("askduda")
	u.key(keyRight)
	w := *v
	w.Asking = v.Asking[1:]
	f.st.View = &w
	u.steady(func() { u.takeSight(look(f, f.st)) })
	n := len(f.acts)
	u.key(keyOK)
	if len(f.acts) != n || len(u.running) > 0 {
		t.Fatal("it answered somebody else")
	}
	if u.askAt != 0 {
		t.Error("and would say no to them")
	}
	u.t += 1
	u.choosen("askzeca")
	u.key(keyOK)
	u.until(t, "answer", func() bool { return len(f.acts) == n+1 })

	f = newFake()
	f.list = servers()
	u, _ = f.launcher(t, 1280, 720)
	u.at("join")
	u.frames()
	l, _ := u.serverLines()
	u.chooseLine(l, 1)
	was := u.chosenID()
	f.list.Servers = append([]panel.ListedServer{}, f.list.Servers...)
	for i, s := range f.list.Servers {
		if s.ID == was {
			f.list.Servers = append(f.list.Servers[:i], f.list.Servers[i+1:]...)
			break
		}
	}
	u.steady(func() { u.takeSight(look(f, f.st)) })
	if u.chosenID() == was {
		t.Fatal("it is still there")
	}
	u.key(keyOK)
	if u.box != nil || u.busy || f.times("join") > 0 {
		t.Error("it went into another server")
	}
}

func TestBackFromAServerThatEnded(t *testing.T) {
	f := newFake()
	f.guest()
	u, _ := f.launcher(t, 1280, 720)
	u.at("server")
	u.frames()
	u.enterFrom("profile", "server")
	u.frames()
	f.st = panel.FriendsState{Mark: 9}
	f.see(u)
	u.box = nil
	u.key(keyBack)
	u.frames()
	if u.page != "join" {
		t.Error("back to", u.page)
	}
}

func TestOneKeyForEach(t *testing.T) {
	f := newFake()
	u, _ := f.launcher(t, 1280, 720)
	u.fs.Chat.WriteKey = "F7"
	u.at("options")
	u.tab = tabSystem
	r := rowOf(t, u, "okey")
	for i, k := range overlayKeys {
		if k == "F7" {
			r.set(i)
		}
	}
	if u.set.OverlayKey != "F7" || u.fs.Chat.WriteKey == "F7" {
		t.Error("panel", u.set.OverlayKey, "chat", u.fs.Chat.WriteKey)
	}
}

func TestQuitKeepsTheLastChange(t *testing.T) {
	f := newFake()
	u, _ := f.launcher(t, 1280, 720)
	u.at("chatlook")
	rowOf(t, u, "size").set(2)
	n := f.times("save")
	u.flushSave()
	if f.times("save") != n+1 {
		t.Error("lost")
	}
}

func TestLivePassword(t *testing.T) {
	f := newFake()
	f.hosting().Server.Password = true
	u, _ := f.launcher(t, 1280, 720)
	u.password = "dificil123"
	u.at("host")
	if inClear(u, "dificil123") {
		t.Error("in clear")
	}
	rowOf(t, u, "lcopy")
	rowOf(t, u, "lnew").act()
	if u.box == nil || u.box.field == nil {
		t.Fatal("it does not ask for the new one")
	}
	u.box, u.field = nil, nil
	rowOf(t, u, "lpass").set(0)
	u.until(t, "no password", func() bool { return u.password == "" && len(u.running) == 0 })
	u.password = "" // as after the launcher was opened again
	u.frames()
	rowOf(t, u, "lnew")
}

// A question that takes the place of one with a field leaves nothing being written out of sight.
func TestQuestionOverAPassword(t *testing.T) {
	f := newFake()
	u, _ := f.launcher(t, 1280, 720)
	u.at("join")
	u.askPassword(panel.Join{Where: "x"}, "x", "?")
	u.tell("something went wrong")
	u.key(keyOK)
	if u.box != nil || u.field != nil {
		t.Error("it still writes in a field that is gone")
	}
}

// The longest message there can be still shows, by its beginning.
func TestTallestMessageShows(t *testing.T) {
	for _, size := range [][2]int{{960, 540}, {1280, 720}, {1500, 1000}} {
		draw := func(text string) []byte {
			f := newFake()
			f.guest().Members[2].Name = strings.Repeat("W", 16)
			f.st.People = nil
			f.st.Events = []hub.Event{{ID: 1, Kind: hub.EvChat, From: "bia", Name: strings.Repeat("W", 16), Text: text}}
			if text == "" {
				f.st.Events[0].Kind = "x"
			}
			u, pix := f.launcher(t, size[0], size[1])
			u.at("server")
			u.frames()
			return bytes.Clone(pix())
		}
		a, b, n := draw(strings.Repeat("😂", hub.MaxChat)), draw(""), 0
		for i := 0; i < len(a); i += 4 {
			if !bytes.Equal(a[i:i+4], b[i:i+4]) {
				n++
			}
		}
		if n < 300 {
			t.Error(size, "the message does not show:", n)
		}
	}
}
