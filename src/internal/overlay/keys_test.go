package overlay

import (
	"testing"

	"renascido/internal/hub"
)

// The key of the chat may be one that the menus of the game need: there it stays with the game, and another one answers.
func TestWriteKeyStaysWithTheMenus(t *testing.T) {
	f := Friends{View: &hub.View{}}
	for _, c := range []struct {
		panel, chat string
		match       bool
		want        uint32
	}{
		{"F8", Enter, true, 0x0D}, {"F8", Enter, false, 0x76}, {"F7", Enter, false, 0x75}, {"F7", Enter, true, 0x0D},
		{"F8", "T", true, 'T'}, {"F8", "T", false, 0x76}, {"F8", "F9", false, 0x78}, {"F8", "F9", true, 0x78}, {"F8", Off, true, 0}, {"F8", "F8", true, 0x76}, {Off, Off, true, 0},
	} {
		s := State{Game: true, Key: c.panel, Pad: "sticks", InMatch: c.match, Chat: Chat{Key: c.chat}}
		if got := shortcuts(s, f).Write; got != c.want {
			t.Errorf("%+v: %#x", c, got)
		}
		if shortcuts(s, Friends{}).Write != 0 {
			t.Error("there is nobody to write to, and the key is taken from the game:", c)
		}
	}
	for k, v := range writeKeys {
		if WriteKeyOf(v) != k || !ValidWriteKey(k) {
			t.Error(k)
		}
	}
	for _, vk := range []uint32{0, 0x1B, 0x09, 0x20, 0x10, 0x11, 0x25, 0x7B, 0x5B} { // Esc, Tab, space, Shift, Ctrl, arrow, F12, Windows
		if k := WriteKeyOf(vk); k != "" {
			t.Error(vk, k)
		}
	}
}
