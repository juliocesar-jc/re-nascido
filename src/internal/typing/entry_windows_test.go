package typing

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// The windows of these tests are in a desktop of their own that is never shown: whoever uses the PC sees nothing and
// keeps the keyboard.
func hidden(t *testing.T, f func()) {
	done, skip := make(chan struct{}), ""
	go func() {
		defer close(done)
		runtime.LockOSThread() // and never unlocked: the thread ends with this desktop
		name, _ := syscall.UTF16PtrFromString("renascido-test-typing")
		d, _, _ := user32.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(name)), 0, 0, 0, 0x10000000, 0)
		if r, _, _ := user32.NewProc("SetThreadDesktop").Call(d); d == 0 || r == 0 {
			skip = "no desktop for the test"
			return
		}
		f()
	}()
	if <-done; skip != "" {
		t.Skip(skip)
	}
}

var (
	pPost      = user32.NewProc("PostMessageW")
	pPeekMsg   = user32.NewProc("PeekMessageW")
	pTranslate = user32.NewProc("TranslateMessage")
	pDispatch  = user32.NewProc("DispatchMessageW")
	pScan      = user32.NewProc("VkKeyScanW")
	pMap       = user32.NewProc("MapVirtualKeyW")
	pSetState  = user32.NewProc("SetKeyboardState")
	pVisible   = user32.NewProc("IsWindowVisible")
)

func pump() {
	var m Message
	for {
		if r, _, _ := pPeekMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r == 0 {
			return
		}
		if Translate(&m) {
			pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		}
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// press sends a key as Windows does, with Shift, Ctrl and Alt as they are in how (1, 2 and 4).
func press(e *Entry, vk, how uintptr, up bool) {
	var st [256]byte
	for i, k := range []int{0x10, 0x11, 0x12} {
		if how>>i&1 != 0 {
			st[k] = 0x80
		}
	}
	pSetState.Call(uintptr(unsafe.Pointer(&st)))
	scan, _, _ := pMap.Call(vk, 0)
	pPost.Call(e.Hwnd, wmKeyDown, vk, 1|scan<<16)
	pump()
	if up {
		pPost.Call(e.Hwnd, wmKeyUp, vk, 0xC0000001|scan<<16)
		pump()
	}
}

// key finds how this keyboard writes a letter.
func key(r rune) (vk, how uintptr, ok bool) {
	v, _, _ := pScan.Call(uintptr(r))
	return v & 0xFF, v >> 8 & 7, int16(v) != -1
}

func TestWindow(t *testing.T) {
	hidden(t, func() {
		e, err := NewEntry()
		if err != nil {
			t.Error(err)
			return
		}
		defer e.Close()
		e.Alone = true
		sent, closed := "", 0
		e.Sent, e.Closed = func(s string) { sent = s }, func() { closed++ }
		e.Clipboard = func() string { return "colado\r\nem duas linhas" }
		e.Open(0)
		if v, _, _ := pVisible.Call(e.Hwnd); v == 0 || !e.Writing() {
			t.Error("it did not open")
		}
		e.old = map[uint32]bool{'W': true} // W was held for walking when it opened
		press(e, 'W', 0, false)
		press(e, 'W', 0, true)
		if e.Text() != "" {
			t.Error("the key of the game was written")
		}
		for _, r := range "Oi Bia" {
			if vk, how, ok := key(r); ok {
				press(e, vk, how, true)
			}
		}
		if e.Text() != "Oi Bia" {
			t.Errorf("%q", e.Text())
		}
		press(e, vkV, 2, true)
		if e.Text() != "Oi Biacolado em duas linhas" {
			t.Errorf("%q", e.Text())
		}
		press(e, vkEnter, 0, false)
		if v, _, _ := pVisible.Call(e.Hwnd); v == 0 || sent != "Oi Biacolado em duas linhas" || closed != 1 {
			t.Error("sent, and the window waits for Enter to go up:", v, closed)
		}
		pPost.Call(e.Hwnd, wmKeyUp, vkEnter, 0xC0000001)
		pump()
		if v, _, _ := pVisible.Call(e.Hwnd); v != 0 {
			t.Error("it is still there")
		}

		// the player clicks on the game in the middle of a message
		e.Open(0)
		e.mine = true
		press(e, 'A', 0, true)
		pPost.Call(e.Hwnd, wmActivate, 0, 0)
		pump()
		if e.Writing() || closed != 2 {
			t.Error("it should have closed")
		}
		e.Open(0)
		if e.Text() != "a" {
			t.Error("what was being written waits:", e.Text())
		}
		press(e, vkEsc, 0, true)
		if e.Writing() || closed != 3 {
			t.Error("Esc")
		}
		e.Open(0)
		if e.Text() != "" {
			t.Error("Esc gives it up")
		}
	})
}

// Accents, dead keys and AltGr are done by Windows with the keyboard of this PC.
func TestAccents(t *testing.T) {
	hidden(t, func() {
		e, err := NewEntry()
		if err != nil {
			t.Error(err)
			return
		}
		defer e.Close()
		e.Alone = true
		e.Open(0)
		type stroke struct{ vk, how uintptr }
		dead := map[rune]stroke{} // the keys that only write with the next one
		for vk := uintptr(0xBA); vk < 0xE3; vk++ {
			for how := uintptr(0); how < 2; how++ {
				if c, _, _ := pMap.Call(vk, 2); how == 0 && c&0x80000000 == 0 {
					continue // not dead
				}
				e.Clear()
				press(e, vk, how, true)
				if e.Len() != 0 {
					continue
				}
				a, _, _ := key('a')
				press(e, a, 0, true)
				if r := []rune(e.Text()); len(r) == 1 && r[0] != 'a' {
					dead[r[0]] = stroke{vk, how}
				}
			}
		}
		if len(dead) == 0 {
			t.Log("this keyboard has no dead keys")
		}
		for r, k := range dead {
			e.Clear()
			press(e, k.vk, k.how, true)
			a, _, _ := key('a')
			press(e, a, 0, true)
			if e.Text() != string(r) {
				t.Errorf("%c", r)
			}
			t.Logf("dead key: %c", r)
		}
		for _, r := range "çÇ/?€§°" {
			vk, how, ok := key(r)
			if !ok {
				continue
			}
			e.Clear()
			press(e, vk, how, true)
			if e.Text() != string(r) {
				t.Errorf("%c became %q (with %d)", r, e.Text(), how)
			}
			t.Logf("%c with %d", r, how)
		}
	})
}

// Alt+Enter changes the game between a window and the whole screen: it is not ours.
func TestAltEnterIsOfTheGame(t *testing.T) {
	front, _, _ := pForeground.Call()
	if front == 0 {
		t.Skip("no window in front")
	}
	fired := 0
	k := &Hook{Fired: func(uint32) { fired++ }}
	k.Listen(0x0D)
	k.Game.Store(front)
	old := hooked.Swap(k)
	defer hooked.Store(old)
	in := struct {
		vk, scan, flags, time uint32
		extra                 uintptr
	}{vk: 0x0D, scan: 0x1C, flags: 0x20}
	if r := keyboardProc(0, wmSysKeyDown, uintptr(unsafe.Pointer(&in))); r != 0 || fired != 0 {
		t.Error("taken from the game:", r, fired)
	}
	in.flags = 0
	if r := keyboardProc(0, wmKeyDown, uintptr(unsafe.Pointer(&in))); r != 1 || fired != 1 {
		t.Error("Enter alone:", r, fired)
	}
	in.flags = 0x80 | 0x20 // and now Alt is down: the end of the press is still ours
	if r := keyboardProc(0, wmSysKeyUp, uintptr(unsafe.Pointer(&in))); r != 1 {
		t.Error("the game got half a press")
	}
}

// F10 comes as if with Alt, and closes the box it opened all the same.
func TestF10Closes(t *testing.T) {
	hidden(t, func() {
		e, err := NewEntry()
		if err != nil {
			t.Error(err)
			return
		}
		defer e.Close()
		e.Alone, e.Toggle = true, 0x79
		e.Open(0)
		pump()
		e.old = nil
		pPost.Call(e.Hwnd, wmSysKeyDown, 0x79, 1)
		pump()
		pPost.Call(e.Hwnd, wmSysKeyUp, 0x79, 0xC0000001)
		pump()
		if e.Writing() {
			t.Error("still open")
		}
	})
}
