package typing

import (
	"errors"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32         = syscall.NewLazyDLL("user32.dll")
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	pRegister      = user32.NewProc("RegisterClassExW")
	pCreate        = user32.NewProc("CreateWindowExW")
	pDestroy       = user32.NewProc("DestroyWindow")
	pDefault       = user32.NewProc("DefWindowProcW")
	pShowWindow    = user32.NewProc("ShowWindow")
	pForeground    = user32.NewProc("GetForegroundWindow")
	pSetForeground = user32.NewProc("SetForegroundWindow")
	pSetFocus      = user32.NewProc("SetFocus")
	pKeyState      = user32.NewProc("GetKeyState")
	pKeyDown       = user32.NewProc("GetAsyncKeyState")
	pSetTimer      = user32.NewProc("SetTimer")
	pKillTimer     = user32.NewProc("KillTimer")
	pSendInput     = user32.NewProc("SendInput")
	pClipCursor    = user32.NewProc("ClipCursor")
	pOpenClip      = user32.NewProc("OpenClipboard")
	pCloseClip     = user32.NewProc("CloseClipboard")
	pGetClip       = user32.NewProc("GetClipboardData")
	pLoadCursor    = user32.NewProc("LoadCursorW")
	pModule        = kernel32.NewProc("GetModuleHandleW")
	pLock          = kernel32.NewProc("GlobalLock")
	pUnlock        = kernel32.NewProc("GlobalUnlock")
	pSize          = kernel32.NewProc("GlobalSize")
	pMove          = kernel32.NewProc("RtlMoveMemory")
)

const (
	wmActivate   = 0x0006
	wmClose      = 0x0010
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmChar       = 0x0102
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105
	wmSysChar    = 0x0106
	wmSysCommand = 0x0112
	wmTimer      = 0x0113

	takeTimer = 1
	backTimer = 2
)

// Message is MSG of Windows.
type Message struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

// Entry is the window that has the keyboard while the player writes. It belongs to the thread that made it, and whoever
// made it draws it (it is a layered window). The functions are called in that same thread.
type Entry struct {
	Keys
	Hwnd      uintptr
	Clipboard func() string  // what Ctrl+V writes; nil = the clipboard of Windows
	Changed   func()         // draw it again
	Sent      func(s string) // Enter, with something written
	Closed    func()         // not to be seen any more
	Refused   func()         // Windows did not give the keyboard: nothing was opened
	Alone     bool           // for tests in a desktop that nobody sees, where no window can have the keyboard: stay open

	game  uintptr
	open  bool // being written in
	mine  bool // the keyboard is with this window
	draft string
	focus Focus
}

type wndClass struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

var entries sync.Map // window -> *Entry

var entryClass = sync.OnceValue(func() *uint16 {
	name, _ := syscall.UTF16PtrFromString("RENascidoEscrever")
	inst, _, _ := pModule.Call(0)
	arrow, _, _ := pLoadCursor.Call(0, 32512)
	c := wndClass{WndProc: syscall.NewCallback(entryProc), Instance: inst, Cursor: arrow, ClassName: name}
	c.Size = uint32(unsafe.Sizeof(c))
	pRegister.Call(uintptr(unsafe.Pointer(&c)))
	return name
})

// NewEntry makes the window, hidden. The thread must be locked and have a message loop that uses Translate.
func NewEntry() (*Entry, error) {
	const topmost, toolWindow, layered, popup = 0x8, 0x80, 0x80000, 0x80000000
	name := entryClass()
	inst, _, _ := pModule.Call(0)
	h, _, _ := pCreate.Call(topmost|toolWindow|layered, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), popup, 0, 0, 10, 10, 0, 0, inst, 0)
	if h == 0 {
		return nil, errors.New("Windows did not make the window to write in")
	}
	e := &Entry{Hwnd: h}
	e.focus = Focus{Hwnd: h, Timer: takeTimer, Got: func() { e.mine = true }, Refused: func() {
		e.hide()
		e.call(e.Refused)
	}}
	entries.Store(h, e)
	return e, nil
}

func (e *Entry) Close() { entries.Delete(e.Hwnd); pDestroy.Call(e.Hwnd) }

// Writing tells whether the box is open.
func (e *Entry) Writing() bool { return e.open }

// Open shows the box and takes the keyboard from the game, that gets it back at the end.
func (e *Entry) Open(game uintptr) {
	if e.open || e.mine {
		return
	}
	e.Keys.Open(heldNow())
	e.Insert(e.draft)
	e.draft = ""
	e.game, e.open, e.focus.Alone = game, true, e.Alone
	e.call(e.Changed)
	pShowWindow.Call(e.Hwnd, 4) // without taking the keyboard: Windows may refuse it
	FreeMouse()
	e.focus.Ask()
}

// Forget lets go of what was written and not sent.
func (e *Entry) Forget() { e.draft = "" }

// Shut closes the box from outside: the same key again, or the match ended.
func (e *Entry) Shut() {
	if e.open {
		e.done()
		e.giveBack()
	}
}

func (e *Entry) call(f func()) {
	if f != nil {
		f()
	}
}

// done ends the writing. The window stays, unseen, until the key is up.
func (e *Entry) done() {
	e.focus.Stop()
	e.open = false
	e.call(e.Closed)
	pSetTimer.Call(e.Hwnd, backTimer, 1000, 0) // in case that never comes
}

func (e *Entry) giveBack() {
	pKillTimer.Call(e.Hwnd, backTimer)
	had := e.mine
	e.mine = false
	if had && e.game != 0 {
		pSetForeground.Call(e.game)
	}
	pShowWindow.Call(e.Hwnd, 0)
}

// hide closes it all without touching who is in front.
func (e *Entry) hide() {
	e.focus.Stop()
	pKillTimer.Call(e.Hwnd, backTimer)
	was := e.open
	e.open, e.mine = false, false
	pShowWindow.Call(e.Hwnd, 0)
	if was {
		e.call(e.Closed)
	}
}

func (e *Entry) do(a Asked) {
	switch a {
	case Changed:
		e.call(e.Changed)
	case Paste:
		read := e.Clipboard
		if read == nil {
			read = func() string { return Copied(e.Hwnd) }
		}
		e.Insert(read())
		e.call(e.Changed)
	case Send:
		m := e.Message()
		e.done()
		if e.Sent != nil {
			e.Sent(m)
		}
	case Cancel:
		e.done()
	case Back:
		e.giveBack()
	}
}

func state(vk uintptr) bool { r, _, _ := pKeyState.Call(vk); return r&0x8000 != 0 }

// heldNow are the keys of the keyboard that are down.
func heldNow() (l []uint32) {
	for v := uintptr(8); v < 0xFF; v++ {
		if r, _, _ := pKeyDown.Call(v); r&0x8000 != 0 {
			l = append(l, uint32(v))
		}
	}
	return l
}

// Translate tells whether the message loop should let Windows make letters of this message.
func Translate(m *Message) bool {
	v, ok := entries.Load(m.Hwnd)
	return !ok || m.Message != wmKeyDown || !v.(*Entry).Ignored(uint32(m.WParam))
}

func entryProc(h, msg, w, l uintptr) uintptr {
	v, ok := entries.Load(h)
	if !ok {
		r, _, _ := pDefault.Call(h, msg, w, l)
		return r
	}
	e := v.(*Entry)
	if msg == wmSysKeyDown && w == 0x79 { // F10 comes as if with Alt
		msg = wmKeyDown
	}
	switch msg {
	case wmKeyDown:
		e.do(e.Down(uint32(w), state(0x11) && !state(0x12), state(0x10)))
		return 0
	case wmKeyUp:
		e.do(e.Up(uint32(w)))
		return 0
	case wmChar:
		e.do(e.Letter(uint16(w)))
		return 0
	case wmSysKeyUp:
		e.do(e.Up(uint32(w)))
	case wmSysChar: // Alt with a letter would beep
		return 0
	case wmSysCommand:
		if w&0xFFF0 == 0xF100 { // Alt or F10 alone would freeze the box in a menu that does not exist
			return 0
		}
	case wmClose: // Alt+F4 closes the box, not the program
		if e.open {
			e.done()
			e.giveBack()
		}
		return 0
	case wmActivate:
		if w&0xFFFF == 0 && e.mine { // the player clicked in the game or went to another program: what was written waits
			if e.open {
				e.draft = e.Text()
			}
			e.hide()
		}
	case wmTimer:
		if w == takeTimer {
			e.focus.Again()
		} else {
			e.giveBack()
		}
		return 0
	}
	r, _, _ := pDefault.Call(h, msg, w, l)
	return r
}

// Copied is the text in the clipboard, cut short. hwnd is a window of who asks.
func Copied(hwnd uintptr) string {
	for i := 0; ; i++ { // another program may be using it right now
		if ok, _, _ := pOpenClip.Call(hwnd); ok != 0 {
			break
		} else if i == 4 {
			return ""
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer pCloseClip.Call()
	const unicodeText = 13
	mem, _, _ := pGetClip.Call(unicodeText)
	if mem == 0 {
		return ""
	}
	n, _, _ := pSize.Call(mem)
	n = min(n/2, 2000)
	p, _, _ := pLock.Call(mem)
	if p == 0 || n == 0 {
		return ""
	}
	defer pUnlock.Call(mem)
	u := make([]uint16, n)
	pMove.Call(uintptr(unsafe.Pointer(&u[0])), p, n*2)
	return syscall.UTF16ToString(u)
}
