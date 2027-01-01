package launcher

import (
	"testing"

	"renascido/internal/overlay"
)

func TestAskKey(t *testing.T) {
	u := made(&ui{h: Host{}, inbox: make(chan func(), 64)})
	u.lang, u.set.OverlayKey, u.fs.Chat.WriteKey = "pt", "F8", overlay.Enter
	u.askKey()
	u.repeat = true
	if u.keyDown(0x0D, false); u.box == nil {
		t.Fatal("the Enter that opened the question answered it")
	}
	u.repeat = false
	for _, vk := range []int{0x77, 'W', 0x20, 0x09, 0x25} { // the panel, the game, and keys with no name here
		if u.keyDown(vk, false); u.box == nil || u.fs.Chat.WriteKey != overlay.Enter {
			t.Fatalf("%#x was accepted", vk)
		}
	}
	if u.keyDown('T', false); u.box != nil || u.fs.Chat.WriteKey != "T" {
		t.Error("T was not accepted:", u.fs.Chat.WriteKey)
	}
	u.askKey()
	if u.keyDown(0x1B, false); u.box != nil || u.fs.Chat.WriteKey != "T" {
		t.Error("Esc changed it")
	}
}
