package launcher

import (
	"slices"
	"testing"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/gamepad"
)

func TestPad(t *testing.T) {
	for want, s := range map[int]gamepad.State{
		keyUp: {Buttons: 0x1}, keyDown: {Y: -30000}, keyLeft: {Buttons: 0x4}, keyRight: {X: 30000},
		keyOK: {Buttons: 0x1000}, keyBack: {Buttons: 0x2000}, keyPrev: {Buttons: 0x100}, keyNext: {Buttons: 0x200},
		keyExtra: {Buttons: 0x4000}, keyStar: {Buttons: gamepad.Y}, keyChat: {Buttons: gamepad.View}, keyReload: {Buttons: gamepad.Menu}, 0: {X: 5000, Y: 5000},
	} {
		if got := padKey(s); got != want {
			t.Errorf("%+v: %d, want %d", s, got, want)
		}
	}
	d := &dialog{labels: []string{"a", "b", "c", "d"}}
	u, p, now := made(&ui{box: d}), &pad{}, time.Now()
	step := func(k int, after time.Duration, sel int) {
		t.Helper()
		now = now.Add(after)
		p.press(u, k, now)
		if d.sel != sel {
			t.Errorf("on %d, want %d", d.sel, sel)
		}
	}
	step(keyDown, 0, 1)
	step(keyDown, 100*time.Millisecond, 1) // still held: no repeat yet
	step(keyDown, 400*time.Millisecond, 2) // held long enough
	step(0, time.Millisecond, 2)
	step(keyUp, time.Millisecond, 1)
	if !u.usingPad || u.keyName(keyOK) != "A" {
		t.Error("the hints should show the controller's buttons")
	}
}

// The hints follow what is being used, at once, in both directions.
func TestInputChanges(t *testing.T) {
	u, p, now := made(&ui{box: &dialog{labels: []string{"a", "b"}}, mx: -1, my: -1}), &pad{}, time.Now()
	pad := func() {
		t.Helper()
		p.press(u, 0, now)
		if p.press(u, keyDown, now); u.keyName(keyOK) != "A" {
			t.Error("not the controller's")
		}
	}
	back := func(what string, f func()) {
		t.Helper()
		if f(); u.keyName(keyOK) != "Enter" {
			t.Errorf("still the controller's after %s", what)
		}
	}
	pad()
	if u.mouseMove(500, 300); !u.usingPad {
		t.Error("the window found the mouse, which did not move")
	}
	if u.mouseMove(502, 301); !u.usingPad {
		t.Error("the table shook")
	}
	back("the mouse moved", func() { u.mouseMove(510, 300) })
	pad()
	back("the mouse moved from there", func() { u.mouseMove(520, 300) })
	pad()
	back("a key", func() { u.keyDown('Z', false) })
	pad()
	back("a click", func() { u.mouseDown(1, 1) })
	pad()
	back("the wheel", func() { u.wheel(1) })
	pad()
}

// Only a difficulty of the player's own shows what it is made of, and it comes back as it was.
func TestOwnLevel(t *testing.T) {
	u := made(&ui{lang: "pt"})
	u.set.Bot.setLevel(levels[1])
	pick := func(i int) { u.levelRows()[0].set(i) }
	rows := func(at, n int) {
		t.Helper()
		if r := u.levelRows(); r[0].at != at || len(r) != n {
			t.Errorf("at %d with %d rows, want %d with %d", r[0].at, len(r), at, n)
		}
	}
	rows(1, 1)
	pick(4)
	rows(4, 28)
	miss := u.levelRows()[6]
	miss.set(20)
	if u.set.Bot.Miss != 1 {
		t.Error(u.set.Bot.Miss)
	}
	pick(0)
	rows(0, 1)
	if u.set.Bot.level() != levels[0] {
		t.Error(u.set.Bot.level())
	}
	pick(4)
	if rows(4, 28); u.set.Bot.Miss != 1 {
		t.Error("the player's own difficulty was lost")
	}
	u.set.OwnLevel = false // chosen in an older version
	rows(4, 28)
}

// The custom difficulty has two sides, the person's and the creature's, and each number goes to its own place.
func TestOwnLevelHasTwoSides(t *testing.T) {
	u := made(&ui{lang: "pt"})
	u.set.Bot.setOwn(ownNumbers{levels[1], tunes[1]})
	u.levelRows()[0].set(4)
	turn := func(id string, at int) {
		t.Helper()
		i := slices.IndexFunc(u.levelRows(), func(r row) bool { return r.id == id })
		if i < 0 {
			t.Fatal("no row", id)
		}
		u.levelRows()[i].set(at)
	}
	turn("fino_arms", 20)
	turn("fino_brains", 3)
	turn("fino_side", 1)
	if r := u.levelRows(); len(r) != 13 || r[5].at != 1 {
		t.Errorf("%d rows for the creature", len(r))
	}
	turn("fino_bow_combo", 7)
	turn("fino_bow_speed", 0)
	turn("fino_side", 0)
	want := tunes[1]
	want.Arms, want.BowCombo, want.BowSpeed = 1, 8, .5
	if u.set.Bot.tuned != want || u.set.Bot.AILevel != 3 || u.set.Bot.Miss != levels[1].Miss {
		t.Errorf("%+v", u.set.Bot)
	}
	for _, bow := range []bool{false, true} { // every slider turns only its own number, and says what it is
		u.fineBow = bow
		for i, r := range u.levelRows() {
			if r.kind != kSlider {
				continue
			}
			before := u.set.Bot
			r.set((r.at + 1) % len(r.values))
			if now := u.levelRows()[i]; u.set.Bot == before || now.at != (r.at+1)%len(r.values) || now.values[now.at] == "" || r.label == "" || r.desc == "" {
				t.Errorf("%s: at %d of %d, %q", r.id, now.at, len(r.values), now.values[now.at])
			}

			u.set.Bot = before
		}
	}
}

// The player's own difficulty left in the panel over the game comes back in the launcher, and a name that was being
// written when the difficulty changed there does not undo the change.
func TestOwnLevelFromThePanel(t *testing.T) {
	u := made(&ui{lang: "pt", known: true})
	var st status
	st.Prepared = true
	st.Settings.Bot.setLevel(levels[0])
	var own botPrefs
	own.setLevel(levels[1])
	own.Miss, own.BurstPause = .33, [2]float64{3, 7.5}
	st.Settings.OwnBot = &own
	u.set.Bot.setLevel(levels[2])
	u.set.OwnLevel = true
	u.edit = "bn0"
	u.take(st)
	if u.set.OwnLevel || u.set.Bot.level() != levels[0] {
		t.Errorf("a name being written keeps the old difficulty: %+v", u.set.Bot)
	}
	u.levelRows()[0].set(4)
	if !u.set.OwnLevel || u.set.Bot.Miss != .33 || u.set.Bot.BurstPause[0] != 3 || u.set.Bot.AILevel != 1 {
		t.Errorf("not the player's own: %+v", u.set.Bot)
	}
	u.edit = ""
	u.levelRows()[0].set(0) // left here,
	own.Miss = .77          // and changed since
	u.saveAt, u.saving = 0, false
	u.take(st)
	if u.levelRows()[0].set(4); u.set.Bot.Miss != .77 {
		t.Errorf("an old copy of the player's own: %+v", u.set.Bot)
	}
}

func TestSeen(t *testing.T) {
	u, now := made(&ui{lang: "pt"}), time.Date(2026, 12, 27, 0, 30, 0, 0, time.Local)
	for ago, want := range map[time.Duration]string{time.Minute: "Última vez hoje", time.Hour: "Última vez ontem", 25 * time.Hour: "Última vez há 2 dias"} {
		if got := u.seen(now.Add(-ago).Unix(), now); got != want {
			t.Errorf("%v: %q", ago, got)
		}
	}
	if u.seen(0, now) != "" {
		t.Error("never seen")
	}
}

// Whatever one can do with a key of the keyboard can be done with the controller, and the line of keys tells the truth.
func TestShortcuts(t *testing.T) {
	f := newFake()
	u, _ := f.launcher(t, 1280, 720)
	p, now := &pad{}, time.Now()
	press := func(k int) { p.press(u, 0, now); p.press(u, k, now) }
	asked := func(n int, how string) {
		t.Helper()
		for end := time.Now().Add(2 * time.Second); f.times("refresh") < n && time.Now().Before(end); {
			time.Sleep(time.Millisecond)
		}
		if got := f.times("refresh"); got != n {
			t.Errorf("%s: the list was asked for %d times, want %d", how, got, n)
		}
	}
	u.page, u.t, u.leave = "join", 50, 0
	before := f.times("refresh")
	press(keyReload)
	asked(before+1, "controller")
	u.keyDown(0x74, false)
	asked(before+2, "F5")
	u.writing(u.table.find)
	u.keyDown(0x74, false)
	asked(before+3, "F5 while searching")
	if press(keyReload); u.field != u.table.find {
		t.Error("it stopped the writing")
	}
	asked(before+4, "controller while searching")
	u.writing(nil)
	u.box = &dialog{text: "?", labels: []string{"a", "b"}, acts: []func(){nil, nil}}
	press(keyReload)
	u.keyDown(0x74, false)
	u.box = nil
	asked(before+4, "under a question")
	u.page = "friends"
	press(keyReload)
	asked(before+4, "another page")
	for ps, want := range map[int]string{0: "Menu", 5: "Options"} {
		if got := canvas.KeyName(keyReload, true, ps); got != want {
			t.Error(got, want)
		}
	}

	texts := func(l []prompt) (s []string) {
		for _, p := range l {
			s = append(s, p.Text)
		}
		return s
	}
	u.page = "join"
	if l := texts(u.listPrompts()); !slices.Contains(l, u.tr("tb_play")) {
		t.Error(l)
	}
	u.st.Server, u.st.RestartNeeded = true, true // what the key does then is something else
	if l := texts(u.listPrompts()); slices.Contains(l, u.tr("tb_play")) || !slices.Contains(l, u.tr("btn_restart")) {
		t.Error(l)
	}
	u.st.Server, u.st.RestartNeeded = false, false
	u.writing(u.chat.field)
	if l := texts(u.listPrompts()); !slices.Equal(l, []string{u.tr("pr_send"), u.tr("pr_back")}) {
		t.Error("writing in the chat:", l)
	}
	u.writing(nil)

	u.page, u.st.Room = "", "4827"
	copied := ""
	u.clip = func(s string) bool { copied = s; return true }
	if press(keyStar); copied == "" {
		t.Error("the controller does not copy the room from the title")
	}
	copied = ""
	if u.keyDown('F', false); copied != "" {
		t.Error("F copies, and nothing says so")
	}
	if u.keyDown('C', false); copied == "" {
		t.Error("C does not copy")
	}
}
