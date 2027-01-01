package overlay

import (
	"errors"
	"slices"
	"testing"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/hub"
	"renascido/internal/sfx"
)

// keyboard is a panel that takes keys as its window does, with a player of sounds that only takes note.
func keyboard(role string) (s *side, a *asked, heard func() []sfx.ID) {
	st := base
	st.SoundCut = 30
	p, a := newPanel(st, sample(role), true)
	s = &side{p: p, scale: 1, game: func() uintptr { return 0 }, alone: true}
	var l []sfx.ID
	s.play = func(id sfx.ID, volume int) {
		if volume == 70 {
			l = append(l, id)
		}
	}
	return s, a, func() []sfx.ID {
		s.sounds()
		r := l
		l = nil
		return r
	}
}

// W, A, S and D do what the arrows do.
func TestWASD(t *testing.T) {
	for _, tab := range []string{tabNow, tabMatch, tabChat} {
		letters, _, _ := keyboard(hub.Host)
		arrows, _, _ := keyboard(hub.Host)
		letters.p.turnTo(tab, "", "")
		arrows.p.turnTo(tab, "", "")
		for i, k := range []struct{ letter, arrow uintptr }{{'S', 0x28}, {'D', 0x27}, {'S', 0x28}, {'S', 0x28}, {'A', 0x25}, {'D', 0x27}, {'D', 0x27}, {'W', 0x26}, {'D', 0x27}, {'W', 0x26}} {
			was := letters.p.sel
			letters.keyDown(k.letter, false)
			arrows.keyDown(k.arrow, false)
			x, y := letters.p, arrows.p
			if x.sel != y.sel || x.askAt != y.askAt || x.pick != y.pick || x.lines != y.lines {
				t.Fatalf("%s, %d: %q %d %+v, with the arrows %q %d %+v", tab, i, x.sel, x.askAt, x.pick, y.sel, y.askAt, y.pick)
			}
			if i == 0 && tab != tabChat && x.sel == was {
				t.Errorf("%s: S does nothing", tab)
			}
		}
	}
}

// While a line is being written in they are letters.
func TestWASDWrites(t *testing.T) {
	s, _, heard := keyboard(hub.Host)
	s.p.turnTo(tabChat, "", "")
	s.keyDown(0x0D, false)
	if s.p.writing != "chat" || !slices.Equal(heard(), []sfx.ID{sfx.Select}) {
		t.Fatal("Enter does not write")
	}
	for _, c := range "wasd" {
		s.keyDown(uintptr(c-32), false)
		s.p.wrote(s.p.keys.Letter(uint16(c)))
		if h := heard(); !slices.Equal(h, []sfx.ID{sfx.Type}) {
			t.Errorf("%c: heard %v", c, h)
		}
	}
	if s.p.keys.Text() != "wasd" || s.p.tab != tabChat || s.p.lines != 0 {
		t.Errorf("%q in %s, %d", s.p.keys.Text(), s.p.tab, s.p.lines)
	}
}

// The player was walking with W when the panel opened: the game is told that W went up, and W does nothing in the panel
// until it really does.
func TestHeldFromTheGame(t *testing.T) {
	s, _, heard := keyboard(hub.Host)
	var up []uint32
	s.up = func(vk uint32) { up = append(up, vk) }
	s.carry([]uint32{1, 0x10, 'W', Keys["F8"], 0xA0})
	if !slices.Equal(up, []uint32{0x10, 'W'}) {
		t.Errorf("told the game of %v", up)
	}
	s.p.key(canvas.KeyDown)
	heard()
	was := s.p.sel
	s.keyDown('W', true)
	s.keyDown('W', false)
	if s.p.sel != was || heard() != nil {
		t.Error("the W of the game moves in the panel")
	}
	s.cover = func(uintptr) {}
	s.hwnd = 0xFFFFFFF0 // no window: only its messages are looked at
	s.open.Store(true)
	sides.Store(s.hwnd, s)
	defer sides.Delete(s.hwnd)
	sideProc(s.hwnd, wmKeyUp, 'W', 0)
	s.keyDown('W', false)
	if s.p.sel == was {
		t.Error("W is dead after it was let go")
	}
	s.keyDown(uintptr(Keys["F8"]), false)
	if s.leaving.IsZero() {
		t.Error("the key of the panel does not close it")
	}
}

func TestPanelSounds(t *testing.T) {
	s, _, heard := keyboard(hub.Host)
	hear := func(what string, f func(), want ...sfx.ID) {
		t.Helper()
		s.p.ticked = time.Time{}
		f()
		if h := heard(); !slices.Equal(h, want) {
			t.Errorf("%s: heard %v, want %v", what, h, want)
		}
	}
	key := func(vk uintptr) func() { return func() { s.keyDown(vk, false) } }
	hear("nothing", func() {})
	hear("to the other answer", key('D'), sfx.Move)
	hear("there is no other", key('D'))
	hear("down", key('S'), sfx.Move)
	hear("a tab", key('E'), sfx.Tab)
	s.p.turnTo(tabMatch, "", "")
	to(t, s.p, "minutes")
	heard()
	hear("an option", key('D'), sfx.Turn)
	hear("a held key", func() {
		for range 5 {
			s.keyDown('S', true)
			s.sounds()
		}
	}, sfx.Move)
	s.p.turnTo(tabNow, "", "")
	to(t, s.p, pageVote)
	heard()
	hear("a page", key(0x0D), sfx.Select)
	hear("back", key(0x1B), sfx.Back)
	to(t, s.p, "call")
	heard()
	s.p.src.Act = func(hub.Act) error { return &hub.Error{Code: hub.ErrNotAllowed} }
	s.p.moved = time.Time{}
	hear("refused by the server", key(0x0D), sfx.Error)
	s.p.src.Act = func(hub.Act) error { return errors.New("x") }
	hear("a message that did not go", func() { s.p.say("oi") }, sfx.Error)
	s.p.copy = func(string) bool { return true }
	hear("copied", func() { s.p.copied("x") }, sfx.Copy)
	hear("closing", func() { s.keyDown(uintptr(Keys["F8"]), false) }, sfx.Back)
}

// Of what happens at once only one is heard, and the chat only by who wants it.
func TestNewsSounds(t *testing.T) {
	h := heard{sounds: []sfx.ID{sfx.Message, sfx.Call, sfx.Ready}}
	if id, ok := h.sound(true); !ok || id != sfx.Call {
		t.Error(id, ok)
	}
	h.sounds = h.sounds[:1]
	if _, ok := h.sound(false); ok {
		t.Error("the chat is silent")
	}
	f := sample(hub.Host)
	v := *f.View
	v.Asking = append(slices.Clone(v.Asking), hub.Asker{ID: "new"})
	n := f
	n.View = &v
	if h, _ := friendsNews(f, n, base, false); !slices.Equal(h.sounds, []sfx.ID{sfx.Request}) {
		t.Error("someone asks to come in", h.sounds)
	}
	with := func(state string, asks ...Request) State {
		return State{Game: true, Guests: []Guest{{"Bia", state}}, Requests: asks}
	}
	for _, c := range []struct {
		old, now State
		want     sfx.ID
		ok       bool
	}{{with("left"), with("menu"), sfx.Joined, true}, {with("menu"), with("queue"), 0, false}, {with("queue"), with("dropped"), sfx.Left, true},
		{with("menu"), with("menu", Request{ID: "a"}), sfx.Request, true}, {with("menu", Request{ID: "a"}), with("menu", Request{ID: "a"}), 0, false}} {
		if id, ok := newsSound(c.old, c.now); ok != c.ok || ok && id != c.want {
			t.Errorf("%+v to %+v: %v %v", c.old.Guests, c.now.Guests, id, ok)
		}
	}
}
