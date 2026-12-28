package overlay

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	pSendInput    = user32.NewProc("SendInput")
	pKeyFor       = user32.NewProc("VkKeyScanExW")
	pLayout       = user32.NewProc("GetKeyboardLayout")
	pScanCode     = user32.NewProc("MapVirtualKeyExW")
	pKeyDown      = user32.NewProc("GetAsyncKeyState")
	pGetClipboard = user32.NewProc("GetClipboardData")
	pGlobalSize   = kernel32.NewProc("GlobalSize")
)

const (
	vkShift   = 0x10
	vkControl = 0x11
	vkAlt     = 0x12
	vkV       = 0x56
	keyPause  = 45 * time.Millisecond // the game looks at the keyboard once per frame
)

// keyInput is INPUT with a KEYBDINPUT inside.
type keyInput struct {
	kind       uint32
	_          uint32
	vk, scan   uint16
	flags, at  uint32
	extra      uintptr
	_unionRest [8]byte
}

func press(vk, scan uintptr, up bool) bool {
	const keyboard, keyUp, scanCode = 1, 0x2, 0x8
	in := keyInput{kind: keyboard, vk: uint16(vk), scan: uint16(scan), flags: scanCode}
	if up {
		in.flags |= keyUp
	}
	n, _, _ := pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	return n == 1
}

func held(vk uintptr) bool { r, _, _ := pKeyDown.Call(vk); return r&0x8000 != 0 }

// typeInGame types text in the game, key by key, as the player's own keyboard would. It waits for the keys the player
// is still holding, and stops if the game is no longer in front.
func typeInGame(text string) bool {
	game := findGameWindow()
	front := func() bool { h, _, _ := pGetForeground.Call(); return game != 0 && h == game }
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if front() && !held(vkControl) && !held(vkV) && !held(vkShift) && !held(vkAlt) && !held(0x0D) && !held(0x01) {
			break
		}
		if time.Now().After(end) {
			return false
		}
	}
	time.Sleep(2 * keyPause)
	thread, _, _ := pGetWindowThread.Call(game, 0)
	layout, _, _ := pLayout.Call(thread)
	shift, _, _ := pScanCode.Call(vkShift, 0, layout)
	for _, c := range text {
		k, _, _ := pKeyFor.Call(uintptr(c), layout)
		if int16(k) == -1 || !front() {
			return false
		}
		vk, up := k&0xFF, k&0x100 != 0
		scan, _, _ := pScanCode.Call(vk, 0, layout)
		if up {
			press(vkShift, shift, false)
			time.Sleep(keyPause)
		}
		ok := press(vk, scan, false)
		time.Sleep(keyPause)
		press(vk, scan, true)
		if up {
			press(vkShift, shift, true)
		}
		if !ok {
			return false
		}
		time.Sleep(keyPause)
	}
	return true
}

func (o *Overlay) openClipboard() bool {
	for i := 0; i < 5; i++ { // another program may be using it right now
		if ok, _, _ := pOpenClipboard.Call(o.main); ok != 0 {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// copied is the text in the clipboard, cut short.
func (o *Overlay) copied() string {
	if !o.openClipboard() {
		return ""
	}
	defer pCloseClipboard.Call()
	mem, _, _ := pGetClipboard.Call(unicodeText)
	if mem == 0 {
		return ""
	}
	n, _, _ := pGlobalSize.Call(mem)
	n = min(n/2, 2000)
	p, _, _ := pGlobalLock.Call(mem)
	if p == 0 || n == 0 {
		return ""
	}
	defer pGlobalUnlock.Call(mem)
	u := make([]uint16, n)
	pMoveMemory.Call(uintptr(unsafe.Pointer(&u[0])), p, n*2)
	return syscall.UTF16ToString(u)
}

// typePassword runs in the window's thread; the typing itself does not.
func (o *Overlay) typePassword(text string) {
	if text == "" || !o.typing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer o.typing.Store(false)
		s, _, _ := o.state()
		if !typeInGame(text) {
			o.mu.Lock()
			o.news = append(o.news, tr(s.Lang, "Não deu para digitar a senha. Digite %s.", text))
			o.mu.Unlock()
			pPostMessage.Call(o.main, wmState, 0, 0)
		}
	}()
}
