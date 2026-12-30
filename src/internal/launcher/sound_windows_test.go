package launcher

import (
	"slices"
	"testing"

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
		if !slices.Contains(weight, id) {
			t.Errorf("%v has no weight", id)
		}
	}
}

func TestKeysSound(t *testing.T) {
	u := &ui{lang: "pt", page: "options", sel: map[string]int{}, tab: tabSystem}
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
	u := &ui{lang: "pt"}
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
	u := &ui{}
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
	asking, in := open, open
	asking.Requests = []request{{ID: "1"}}
	in.Guests = []guest{{ID: "1", State: "menu"}}
	gone := open
	gone.Guests = []guest{{ID: "1", State: "left"}}
	hear(idle, idle)
	hear(idle, open, sfx.Online)
	hear(open, asking, sfx.Request)
	hear(asking, asking)
	hear(asking, in, sfx.Joined)
	hear(in, in)
	hear(in, gone, sfx.Left)
	hear(open, idle, sfx.Offline)
	hear(idle, status{Launching: "opening"}, sfx.Start)
	hear(idle, status{Joined: joined{State: "refused"}}, sfx.Refused)
}

// The controller is told about once, and the hints are those of the one in use.
func TestPlugged(t *testing.T) {
	u, p := &ui{lang: "pt", usingPad: true}, &pad{}
	heard := listen(u)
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
	u := &ui{usingPad: true, psPad: 5}
	if u.keyName(keyOK) != "✕" || u.keyName(keyBack) != "○" || u.keyName(keyPrev) != "L1" || u.keyName(keyExtra) != "□" {
		t.Error(u.keyName(keyOK), u.keyName(keyBack), u.keyName(keyPrev), u.keyName(keyExtra))
	}
	u.psPad = 0
	if u.keyName(keyOK) != "A" {
		t.Error("an Xbox controller again", u.keyName(keyOK))
	}
}
