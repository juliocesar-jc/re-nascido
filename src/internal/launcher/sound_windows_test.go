package launcher

import (
	"slices"
	"testing"

	"renascido/internal/hub"
	"renascido/internal/sfx"
)

func listen(u *ui) *[]sfx.ID {
	heard := &[]sfx.ID{}
	u.play = func(id sfx.ID, _ int) { *heard = append(*heard, id) }
	return heard
}

func frame(u *ui) { u.t += .1; u.sounds() }

func TestEverySoundHasAWeight(t *testing.T) {
	for _, id := range sfx.All() {
		if sfx.Weight(id) < 0 {
			t.Errorf("%v has no weight", id)
		}
	}
}

func TestKeysSound(t *testing.T) {
	u := made(&ui{lang: "pt", page: "options", sel: map[string]int{}, tab: tabSystem})
	heard := listen(u)
	hear := func(what string, f func(), want ...sfx.ID) {
		t.Helper()
		*heard = nil
		f()
		frame(u)
		if !slices.Equal(*heard, want) {
			t.Errorf("%s: heard %v, want %v", what, *heard, want)
		}
	}
	key := func(k int) func() { return func() { u.key(k) } }
	hear("down", key(keyDown), sfx.Move)
	hear("nothing", func() {})
	hear("another tab", key(keyPrev), sfx.Tab)
	hear("a question", func() { u.ask("?", func() {}) }, sfx.Popup)
	hear("still there", func() {})
	hear("to the other answer", key(keyUp), sfx.Move)
	hear("yes", key(keyOK), sfx.Select)
	u.ask("?", func() {})
	frame(u)
	hear("no", key(keyOK), sfx.Back)
	u.ask("?", func() {})
	frame(u)
	hear("escape", key(keyBack), sfx.Back)
	hear("leaving the page", key(keyBack), sfx.Back)
}

func TestSoundVolume(t *testing.T) {
	u := made(&ui{lang: "pt"})
	r := u.soundRow()
	if r.at != 10 || r.values[r.at] != "100%" {
		t.Error("full at first", r.at, r.values[r.at])
	}
	r.set(0)
	if r = u.soundRow(); u.set.SoundCut != 100 || r.values[r.at] != u.tr("off") {
		t.Error("off", u.set.SoundCut)
	}
	r.set(7)
	if r = u.soundRow(); u.set.SoundCut != 30 || r.values[r.at] != "70%" {
		t.Error("70", u.set.SoundCut)
	}
}

func TestNews(t *testing.T) {
	u := made(&ui{})
	heard := listen(u)
	hear := func(was, now status, want ...sfx.ID) {
		t.Helper()
		*heard = nil
		u.news(was, now)
		frame(u)
		if !slices.Equal(*heard, want) {
			t.Errorf("heard %v, want %v", *heard, want)
		}
	}
	idle := status{}
	open := status{Server: true, Online: true}
	hear(idle, idle)
	hear(idle, open, sfx.Online)
	hear(open, open)
	hear(open, idle, sfx.Offline)
	hear(idle, status{Launching: "opening"}, sfx.Start)
}

// The controller is told about once, and the hints are those of the one in use.
func TestPlugged(t *testing.T) {
	u, p := made(&ui{lang: "pt", usingPad: true}), &pad{}
	heard := listen(u)
	// One that is there when the launcher opens waits for the sound of that to end; its hints do not.
	p.plugged(u, true, 5)
	u.take(status{Prepared: true})
	if u.quietAt <= u.t+.2 {
		t.Error("the sound of opening takes no time", u.quietAt)
	}
	for end := u.quietAt; u.t < end-.11; frame(u) {
		if p.plugged(u, true, 5); u.keyName(keyOK) != "✕" {
			t.Error("the hints waited too")
		}
	}
	if !slices.Equal(*heard, []sfx.ID{sfx.Intro}) {
		t.Error("over the sound of opening:", *heard)
	}
	for range 3 {
		frame(u)
		p.plugged(u, true, 5)
	}
	if frame(u); !slices.Equal(*heard, []sfx.ID{sfx.Intro, sfx.PadOn}) {
		t.Error("after it:", *heard)
	}
	p.plugged(u, false, 0)
	frame(u)
	u.psPad = 0
	for _, c := range []struct {
		on    bool
		model int
		hint  string
		sound []sfx.ID
	}{{false, 0, "A", nil}, {true, 0, "A", []sfx.ID{sfx.PadOn}}, {true, 5, "✕", nil}, {true, 5, "✕", nil}, {true, 0, "A", nil}, {false, 0, "A", []sfx.ID{sfx.PadOff}}} {
		*heard = nil
		p.plugged(u, c.on, c.model)
		frame(u)
		if !slices.Equal(*heard, c.sound) || u.keyName(keyOK) != c.hint {
			t.Errorf("%+v: heard %v, hint %q", c, *heard, u.keyName(keyOK))
		}
	}
}

func TestPlayStationHints(t *testing.T) {
	u := made(&ui{usingPad: true, psPad: 5})
	if u.keyName(keyOK) != "✕" || u.keyName(keyBack) != "○" || u.keyName(keyPrev) != "L1" || u.keyName(keyExtra) != "□" {
		t.Error(u.keyName(keyOK), u.keyName(keyBack), u.keyName(keyPrev), u.keyName(keyExtra))
	}
	u.psPad = 0
	if u.keyName(keyOK) != "A" {
		t.Error("an Xbox controller again", u.keyName(keyOK))
	}
}

// With the game open the overlay makes the sound of what happens in the server of friends, and the launcher none: not even
// when it is the launcher that is in front.
func TestOneSoundForEachThing(t *testing.T) {
	for _, game := range []bool{false, true} {
		for kind, want := range map[string]sfx.ID{hub.EvChat: sfx.Message, hub.EvJoined: sfx.Joined, hub.EvLeft: sfx.Left, hub.EvDropped: sfx.Left, hub.EvTook: sfx.Online,
			hub.EvReady: sfx.Ready, hub.EvAllReady: sfx.Ready, hub.EvCall: sfx.Call, hub.EvVote: sfx.Vote, "asks": sfx.Request} {
			f := &fake{}
			states["hosting"](f)
			u, _ := f.launcher(t, 1280, 720)
			u.st.Game, u.fs.Chat.Sound = game, true
			u.set.OverlayKey = "F8"
			heard := listen(u)
			was := u.sight
			now := *was
			now.Events = append(slices.Clone(was.Events), hub.Event{ID: 1 << 40, Kind: kind, From: "someone", Name: "Bia", Text: "oi"})
			if kind == "asks" {
				v := *was.View
				v.Asking = append(slices.Clone(v.Asking), hub.Asker{ID: "new"})
				now.Events, now.View = was.Events, &v
			}
			u.next = 0
			u.partyNews(was, &now)
			frame(u)
			if game && len(*heard) != 0 || !game && !slices.Equal(*heard, []sfx.ID{want}) {
				t.Errorf("%s, game open %v: heard %v", kind, game, *heard)
			}
		}
	}
}
