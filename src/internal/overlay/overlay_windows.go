package overlay

import (
	"bytes"
	"image"
	"image/png"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"renascido/internal/gamepad"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClass       = user32.NewProc("RegisterClassExW")
	pCreateWindow        = user32.NewProc("CreateWindowExW")
	pDefWindowProc       = user32.NewProc("DefWindowProcW")
	pGetMessage          = user32.NewProc("GetMessageW")
	pTranslate           = user32.NewProc("TranslateMessage")
	pDispatch            = user32.NewProc("DispatchMessageW")
	pPostMessage         = user32.NewProc("PostMessageW")
	pSetTimer            = user32.NewProc("SetTimer")
	pKillTimer           = user32.NewProc("KillTimer")
	pShowWindow          = user32.NewProc("ShowWindow")
	pSetWindowPos        = user32.NewProc("SetWindowPos")
	pInvalidate          = user32.NewProc("InvalidateRect")
	pBeginPaint          = user32.NewProc("BeginPaint")
	pEndPaint            = user32.NewProc("EndPaint")
	pLayered             = user32.NewProc("SetLayeredWindowAttributes")
	pRegisterHotKey      = user32.NewProc("RegisterHotKey")
	pUnregister          = user32.NewProc("UnregisterHotKey")
	pSetWindowsHookEx    = user32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx      = user32.NewProc("CallNextHookEx")
	pGetCurrentThreadId  = kernel32.NewProc("GetCurrentThreadId")
	pGetForeground       = user32.NewProc("GetForegroundWindow")
	pSetForeground       = user32.NewProc("SetForegroundWindow")
	pIsWindow            = user32.NewProc("IsWindow")
	pMonitorFrom         = user32.NewProc("MonitorFromWindow")
	pMonitorInfo         = user32.NewProc("GetMonitorInfoW")
	pDpiForWindow        = user32.NewProc("GetDpiForWindow")
	pThreadDpi           = user32.NewProc("SetThreadDpiAwarenessContext")
	pLoadCursor          = user32.NewProc("LoadCursorW")
	pClipCursor          = user32.NewProc("ClipCursor")
	pFillRect            = user32.NewProc("FillRect")
	pDrawText            = user32.NewProc("DrawTextW")
	pOpenClipboard       = user32.NewProc("OpenClipboard")
	pEmptyClipboard      = user32.NewProc("EmptyClipboard")
	pSetClipboard        = user32.NewProc("SetClipboardData")
	pCloseClipboard      = user32.NewProc("CloseClipboard")
	pCreateDC            = gdi32.NewProc("CreateCompatibleDC")
	pCreateBitmap        = gdi32.NewProc("CreateCompatibleBitmap")
	pSelect              = gdi32.NewProc("SelectObject")
	pDeleteObject        = gdi32.NewProc("DeleteObject")
	pDeleteDC            = gdi32.NewProc("DeleteDC")
	pBitBlt              = gdi32.NewProc("BitBlt")
	pBrush               = gdi32.NewProc("CreateSolidBrush")
	pFont                = gdi32.NewProc("CreateFontW")
	pTextColor           = gdi32.NewProc("SetTextColor")
	pBkMode              = gdi32.NewProc("SetBkMode")
	pSetDIBits           = gdi32.NewProc("SetDIBitsToDevice")
	pGetModuleHandle     = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc         = kernel32.NewProc("GlobalAlloc")
	pGlobalLock          = kernel32.NewProc("GlobalLock")
	pGlobalUnlock        = kernel32.NewProc("GlobalUnlock")
	pGlobalFree          = kernel32.NewProc("GlobalFree")
	pMoveMemory          = kernel32.NewProc("RtlMoveMemory")
	pEnumWindows         = user32.NewProc("EnumWindows")
	pIsIconic            = user32.NewProc("IsIconic")
	pGetWindowThread     = user32.NewProc("GetWindowThreadProcessId")
	pIsWindowVisible     = user32.NewProc("IsWindowVisible")
)

const (
	wmActivate    = 0x0006
	wmPaint       = 0x000F
	wmClose       = 0x0010
	wmEraseBkgnd  = 0x0014
	wmKeyDown     = 0x0100
	wmTimer       = 0x0113
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmHotKey      = 0x0312
	wmState       = 0x8001 // the state was looked at again
	wmShow        = 0x8002 // the panel asked to show the overlay
	wmPassword    = 0x8003 // Ctrl+V over the game
	wmPad         = 0x8004 // a key of the panel, from the controller
	wmWon         = 0x8005 // an achievement to show

	hotKeyID     = 1
	noticeTimer  = 1
	whKeyboardLL = 13 // WH_KEYBOARD_LL
	wmKeyDownLL  = 0x0100
	wmKeyUpLL    = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105

	panelWidth  = 440
	noticeWidth = 420
)

// Colours of the panel, as Windows wants them (0xBBGGRR).
const (
	cBack    = 0x0E0E12 & 0xFFFFFF
	cRow     = 0x221E20 & 0xFFFFFF
	cRed     = 0x2B00C6
	cInk     = 0xE4E8EC
	cMute    = 0x9298A0
	cGood    = 0x8AC97F
	cAlert   = 0x5AB6E9
	cLine    = 0x2C2E33
	backR    = 0x12
	backG    = 0x0E
	backB    = 0x0E
	fontCond = "Bahnschrift SemiBold Condensed"
	fontText = "Segoe UI"
)

type rect struct{ L, T, R, B int32 }

func (r rect) has(x, y int32) bool { return x >= r.L && x < r.R && y >= r.T && y < r.B }

type wndClass struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

type message struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

type paintStruct struct {
	DC        uintptr
	Erase     int32
	Paint     rect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}

type bitmapInfo struct {
	Size          uint32
	Width, Height int32
	Planes, Bits  uint16
	Compression   uint32
	SizeImage     uint32
	XPels, YPels  int32
	Used, Imp     uint32
	Colors        [1]uint32
}

// Overlay is the running overlay. Everything that is a window lives in one thread; only the fields under mu and
// problem are shared.
type Overlay struct {
	src     Source
	logo    image.Image
	problem atomic.Value // string

	main, note, won uintptr // windows
	ready           chan struct{}

	mu   sync.Mutex
	last State
	news []string
	msg  string // answer of the last action
	busy bool
	wins []Won // to show

	typing   atomic.Bool // a password is being typed
	skipping atomic.Bool // pressing the key that skips the game's opening logos
	open     atomic.Bool // shown, for the other goroutines
	hasPad   atomic.Bool

	// window thread only
	shown   bool
	prev    uintptr // the window that was in front, usually the game
	key     string  // key registered now, "" = none
	hook    uintptr // low-level keyboard hook handle
	keyVK   uintptr // virtual key code being watched
	keyHeld bool    // the watched key is down; ignore auto-repeat until it comes up
	pick    Match
	synced  Match
	sel     int
	asking  string // row waiting for its second press
	rows    []row
	scale   float64
	notice  string
	pending []string
	byPad   bool     // the controller was the last thing used
	mouse   [2]int32 // where it was; x < 0 = not known
	placed  [4]int32 // where the panel was last put and how big: x, y, width, height

	wonNow   Won
	wonAt    time.Time // when it began to rise, zero = none is on the screen
	wonPlace rect
}

type row struct {
	line
	at          rect
	left, right rect
}

var current *Overlay // the window procedures find it here; one overlay per program

// Start opens the (hidden) windows and begins to follow the game.
func Start(src Source) *Overlay {
	o := &Overlay{src: src, ready: make(chan struct{}), scale: 1}
	o.problem.Store("")
	o.logo, _ = png.Decode(bytes.NewReader(src.Logo))
	current = o
	go o.run()
	<-o.ready
	if o.main != 0 {
		go o.watch()
		go o.watchPad()
		go o.watchIntro()
	}
	return o
}

// Show opens the overlay without the key, for the panel's "try it" button.
func (o *Overlay) Show() bool {
	if o.main == 0 {
		return false
	}
	pPostMessage.Call(o.main, wmShow, 0, 0)
	return true
}

// Problem is why the key does not work, "" when all is well.
func (o *Overlay) Problem() string { return o.problem.Load().(string) }

// watch looks at the panel's state once a second, away from the window thread so that never waits.
func (o *Overlay) watch() {
	first := true
	for {
		now := o.src.State()
		if first {
			time.Sleep(100 * time.Millisecond) // watchPad looks for the controller meanwhile
		}
		now.HasPad = o.hasPad.Load()
		if s, _, _ := o.state(); s.Server && !now.Server { // a restart is off for a moment: that is not news
			time.Sleep(2 * time.Second)
			now = o.src.State()
		}
		o.mu.Lock()
		if !first && !now.Quiet {
			o.news = append(o.news, news(o.last, now)...)
		}
		o.last, first = now, false
		o.mu.Unlock()
		pPostMessage.Call(o.main, wmState, 0, 0)
		time.Sleep(time.Second)
	}
}

// watchPad follows the controller while the game is open.
func (o *Overlay) watchPad() {
	var in gamepad.Reader
	var p padWatch
	for ; ; time.Sleep(20 * time.Millisecond) {
		s, _, _ := o.state()
		if open := o.open.Load(); !open && (!s.Game || Chords[s.Pad] == 0) {
			o.hasPad.Store(false)
			time.Sleep(500 * time.Millisecond)
			continue
		}
		now := time.Now()
		st, ok := in.Read(now)
		o.hasPad.Store(ok)
		if k := p.step(st, s.Pad, o.open.Load(), now); k == padToggle {
			if front, _, _ := pGetForeground.Call(); !o.open.Load() && front != findGameWindow() {
				continue // the player is in another program
			}
			pPostMessage.Call(o.main, wmHotKey, 1, 0)
		} else if k != 0 {
			pPostMessage.Call(o.main, wmPad, uintptr(k), 0)
		}
	}
}

func utf16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func (o *Overlay) run() {
	runtime.LockOSThread() // windows belong to the thread that made them
	if pThreadDpi.Find() == nil {
		pThreadDpi.Call(^uintptr(3)) // per monitor, version 2: sharp on any screen scale
	}
	inst, _, _ := pGetModuleHandle.Call(0)
	arrow, _, _ := pLoadCursor.Call(0, 32512)
	make1 := func(name string, proc uintptr, ex uintptr, alpha uintptr) uintptr {
		c := wndClass{WndProc: proc, Instance: inst, Cursor: arrow, ClassName: utf16(name)}
		c.Size = uint32(unsafe.Sizeof(c))
		pRegisterClass.Call(uintptr(unsafe.Pointer(&c)))
		const popup = 0x80000000
		h, _, _ := pCreateWindow.Call(ex, uintptr(unsafe.Pointer(c.ClassName)), uintptr(unsafe.Pointer(utf16("RE:NASCIDO"))), popup,
			0, 0, 10, 10, 0, 0, inst, 0)
		if h != 0 {
			pLayered.Call(h, 0, alpha, 2)
		}
		return h
	}
	const topmost, toolWindow, layered, transparent, noActivate = 0x8, 0x80, 0x80000, 0x20, 0x08000000
	o.main = make1("RENascidoOverlay", syscall.NewCallback(mainProc), topmost|toolWindow|layered, 255) // solid: nothing of the game shows through
	// the notice never takes the focus nor the mouse
	o.note = make1("RENascidoAviso", syscall.NewCallback(noteProc), topmost|toolWindow|layered|transparent|noActivate, 232)
	o.won = make1("RENascidoConquista", syscall.NewCallback(wonProc), topmost|toolWindow|layered|transparent|noActivate, 250)
	if o.main == 0 {
		o.problem.Store("O Windows não deixou criar a janela por cima do jogo.")
	}
	close(o.ready)
	var m message
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// keyboardHook is llKeyboardProc as Windows calls it: only one, however many times the key changes.
var keyboardHook = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(code int32, wParam, lParam uintptr) uintptr { return llKeyboardProc(code, wParam, lParam) })
})

// llKeyboardProc is the low-level keyboard hook callback. It runs on the overlay's thread and catches
// key presses before the game's DirectInput can swallow them.
func llKeyboardProc(code int32, wParam, lParam uintptr) uintptr {
	o := current
	if code >= 0 && o != nil && o.keyVK != 0 {
		// lParam points to KBDLLHOOKSTRUCT; read vkCode (first DWORD) via RtlMoveMemory
		var vk uint32
		pMoveMemory.Call(uintptr(unsafe.Pointer(&vk)), lParam, 4)
		if uintptr(vk) == o.keyVK && (wParam == wmKeyUpLL || wParam == wmSysKeyUp) {
			o.keyHeld = false
		} else if wParam == wmKeyDownLL || wParam == wmSysKeyDown {
			if uintptr(vk) == o.keyVK {
				if !o.keyHeld {
					o.keyHeld = true
					fg, _, _ := pGetForeground.Call()
					gameWnd := findGameWindow()
					if fg == gameWnd || (o.shown && fg == o.main) {
						pPostMessage.Call(o.main, wmHotKey, 0, 0)
						return 1
					}
				} else {
					return 1 // swallow auto-repeat while held
				}
			} else if vk == vkV && !o.shown && held(vkControl) && !o.typing.Load() {
				if fg, _, _ := pGetForeground.Call(); fg != 0 && fg == findGameWindow() {
					// The game must not get this V: its password box would write it in front of the password.
					// In a match there is nothing to type, and the key goes on to the game as it is.
					if s, _, _ := o.state(); s.Game && !s.InMatch {
						pPostMessage.Call(o.main, wmPassword, 0, 0)
						return 1
					}
				}
			} else if o.shown && panelKey(vk) {
				// Windows may refuse to give us the keyboard while the game is loading: take these keys from here
				if fg, _, _ := pGetForeground.Call(); fg != o.main && fg == findGameWindow() {
					pPostMessage.Call(o.main, wmKeyDown, uintptr(vk), 0)
					return 1
				}
			}
		}
	}
	r, _, _ := pCallNextHookEx.Call(0, uintptr(code), wParam, lParam)
	return r
}

// panelKey tells whether keyDown does something with this key.
func panelKey(vk uint32) bool {
	switch vk {
	case 0x09, 0x0D, 0x1B, 0x20, 0x25, 0x26, 0x27, 0x28:
		return true
	}
	return false
}

func mainProc(h, msg, w, l uintptr) uintptr {
	o := current
	if o == nil || o.main == 0 {
		r, _, _ := pDefWindowProc.Call(h, msg, w, l)
		return r
	}
	x, y := int32(int16(l)), int32(int16(l>>16))
	switch msg {
	case wmHotKey:
		o.byPad = w == 1
		if o.shown {
			o.hide(true)
		} else {
			// Only open if game is in foreground
			fg, _, _ := pGetForeground.Call()
			gw := findGameWindow()
			if gw != 0 && fg == gw {
				o.show()
			}
		}
		return 0
	case wmShow:
		if !o.shown {
			o.show()
		}
		return 0
	case wmPad:
		if o.shown {
			o.byPad = true
			o.keyDown(w)
		}
		return 0
	case wmPassword:
		s, _, _ := o.state()
		o.typePassword(toType(s, o.copied()))
		return 0
	case wmState:
		o.refresh()
		return 0
	case wmActivate:
		if w&0xFFFF == 0 && o.shown { // clicked outside: they went back to the game themselves
			o.hide(false)
		}
		return 0
	case wmClose: // Alt+F4 closes the overlay, not the program
		o.hide(true)
		return 0
	case wmPaint:
		o.paint(h, o.drawMain)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmKeyDown:
		o.byPad = false
		o.keyDown(w)
		return 0
	case wmMouseMove:
		if at := [2]int32{x, y}; o.mouse[0] < 0 || at == o.mouse { // the window came to the mouse, not the mouse to it
			o.mouse = at
			return 0
		} else if o.mouse = at; o.byPad {
			o.byPad = false
			o.redraw()
		}
		for i, r := range o.rows {
			if r.at.has(x, y) && i != o.sel {
				o.sel, o.asking = i, ""
				o.redraw()
			}
		}
		return 0
	case wmLButtonDown:
		for i, r := range o.rows {
			if !r.at.has(x, y) {
				continue
			}
			o.sel = i
			switch {
			case r.value == "":
				o.press()
			case r.left.has(x, y):
				o.side(-1)
			default:
				o.side(1)
			}
			break
		}
		return 0
	}
	r, _, _ := pDefWindowProc.Call(h, msg, w, l)
	return r
}

func noteProc(h, msg, w, l uintptr) uintptr {
	o := current
	switch {
	case o == nil || o.note == 0:
	case msg == wmPaint:
		o.paint(h, o.drawNote)
		return 0
	case msg == wmEraseBkgnd:
		return 1
	case msg == wmTimer:
		o.nextNotice()
		return 0
	}
	r, _, _ := pDefWindowProc.Call(h, msg, w, l)
	return r
}

// ---- following the game

func (o *Overlay) state() (State, string, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.last, o.msg, o.busy
}

// refresh runs once a second: the key is ours only while the game is open, so no other program loses it.
func (o *Overlay) refresh() {
	o.mu.Lock()
	s, fresh := o.last, o.news
	o.news = nil
	o.mu.Unlock()
	want := ""
	if s.Game && s.Key != Off {
		want = s.Key
	}
	if want != o.key {
		if o.key != "" {
			pUnregister.Call(o.main, hotKeyID)
			if o.hook != 0 {
				pUnhookWindowsHookEx.Call(o.hook)
				o.hook = 0
			}
			o.keyVK = 0
			o.keyHeld = false
			o.key = ""
		}
		if want == "" {
			o.problem.Store("")
		} else {
			vk := uintptr(Keys[want])
			o.keyVK = vk
			// Install low-level keyboard hook to catch keys even when game has DirectInput focus
			hook, _, _ := pSetWindowsHookEx.Call(whKeyboardLL, keyboardHook(), 0, 0)
			if hook != 0 {
				o.hook = hook
				o.key = want
				o.problem.Store("")
			} else {
				// Fall back to RegisterHotKey
				if r, _, _ := pRegisterHotKey.Call(o.main, hotKeyID, 0x4000, vk); r != 0 {
					o.key = want
					o.problem.Store("")
				} else {
					o.keyVK = 0
					o.problem.Store("A tecla " + want + " já está em uso por outro programa. Escolha outra em Opções, Sistema.")
					kept := fresh[:0:0]
					for _, n := range fresh {
						if n != opens(s) {
							kept = append(kept, n)
						}
					}
					fresh = kept
				}
			}
		}
	}
	if s.Match != o.synced { // changed in the panel meanwhile
		o.pick, o.synced = s.Match, s.Match
	}
	if len(fresh) > 0 {
		o.pending = append(o.pending, fresh...)
		if len(o.pending) > 4 {
			o.pending = o.pending[len(o.pending)-4:]
		}
		if o.notice == "" {
			o.nextNotice()
		}
	}
	if o.shown {
		o.redraw()
	}
}

// screen is the monitor where window h is.
func (o *Overlay) screen(h uintptr) rect {
	const nearest = 2
	m, _, _ := pMonitorFrom.Call(h, nearest)
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	pMonitorInfo.Call(m, uintptr(unsafe.Pointer(&mi)))
	return mi.Monitor
}

func (o *Overlay) dpi(h uintptr) float64 {
	if pDpiForWindow.Find() != nil {
		return 1
	}
	d, _, _ := pDpiForWindow.Call(h)
	if d == 0 {
		return 1
	}
	return float64(d) / 96
}

const (
	swHide   = 0
	swNoAct  = 4 // show without taking the focus
	posNoAct = 0x0010
)

var topmostPos = ^uintptr(0) // HWND_TOPMOST

// gameWindow is the search of findGameWindow. Windows calls it back once per window, and Go never frees a callback (about
// 2000 fit in a program, then it crashes), so there is a single one for every search.
var gameWindow struct {
	mu    sync.Mutex
	pids  map[uint32]bool
	found uintptr
}

var eachWindow = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var pid uint32
		pGetWindowThread.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if vis, _, _ := pIsWindowVisible.Call(hwnd); vis == 0 || !gameWindow.pids[pid] {
			return 1
		}
		gameWindow.found = hwnd
		return 0
	})
})

// findGameWindow finds the game's main window: a visible one, of a program named as the game. This is more reliable
// than GetForegroundWindow on multi-monitor setups. It runs inside the keyboard hook, so it has to be quick: with no game
// open, no window is looked at.
func findGameWindow() uintptr {
	gameWindow.mu.Lock()
	defer gameWindow.mu.Unlock()
	gameWindow.pids, gameWindow.found = gamePIDs(), 0
	if len(gameWindow.pids) > 0 {
		pEnumWindows.Call(eachWindow(), 0)
	}
	return gameWindow.found
}

var gameExeName atomic.Value // string, from SetGameExe

// SetGameExe tells the overlay the configured external game executable name.
func SetGameExe(name string) {
	name = strings.TrimSpace(name)
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	gameExeName.Store(name)
}

func configuredGameExe() string {
	s, _ := gameExeName.Load().(string)
	return s
}

func gamePIDs() map[uint32]bool {
	r := map[uint32]bool{}
	configured := configuredGameExe()
	snap, err := syscall.CreateToolhelp32Snapshot(0x00000002, 0)
	if err != nil {
		return r
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		name := syscall.UTF16ToString(e.ExeFile[:])
		if isGameExe(name, configured) {
			r[e.ProcessID] = true
		}
	}
	return r
}

// ShowGame brings the open game to the front, for the player who asks to play with it already open.
func ShowGame() {
	h := findGameWindow()
	if h == 0 {
		return
	}
	if small, _, _ := pIsIconic.Call(h); small != 0 {
		pShowWindow.Call(h, 9) // SW_RESTORE
	}
	pSetForeground.Call(h)
}

func (o *Overlay) show() {
	o.prev, _, _ = pGetForeground.Call()
	// Find the game window for correct monitor placement
	if gw := findGameWindow(); gw != 0 {
		o.prev = gw
	}
	s, _, _ := o.state()
	o.mu.Lock()
	o.msg = ""
	o.mu.Unlock()
	o.pick, o.synced, o.sel, o.asking = s.Match, s.Match, 0, ""
	at := o.screen(o.prev)
	// First onto that monitor, so its scale is the one used for the size.
	pSetWindowPos.Call(o.main, topmostPos, uintptr(at.L), uintptr(at.T), 10, 10, posNoAct)
	o.scale = o.dpi(o.main)
	o.placed = [4]int32{}
	o.shown, o.mouse = true, [2]int32{-1, -1}
	o.open.Store(true)
	o.redraw()
	pShowWindow.Call(o.main, 5)
	pClipCursor.Call(0) // games keep the mouse inside their window
	if o.byPad {        // Windows gives the front only to who had the last input, and does not count the controller
		var nothing struct {
			kind uint32
			rest [36]byte
		} // INPUT of a mouse that does not move
		pSendInput.Call(1, uintptr(unsafe.Pointer(&nothing)), unsafe.Sizeof(nothing))
	}
	pSetForeground.Call(o.main)
}

func (o *Overlay) hide(back bool) {
	if !o.shown {
		return
	}
	o.shown = false
	o.open.Store(false)
	pShowWindow.Call(o.main, swHide)
	if ok, _, _ := pIsWindow.Call(o.prev); back && ok != 0 {
		pSetForeground.Call(o.prev)
	}
}

// redraw recomputes the rows and the height, and paints again.
func (o *Overlay) redraw() {
	s, _, _ := o.state()
	// Use game window's monitor if possible, otherwise fall back to overlay's own monitor
	target := o.prev
	if target == 0 {
		target = o.main
	}
	at := o.screen(target)
	// Move first onto that monitor, so the scale is the one this monitor uses, before laying out. Only when it is
	// not there yet: shrinking a window that is on the screen and growing it back is seen as a blink.
	if o.screen(o.main) != at {
		pSetWindowPos.Call(o.main, topmostPos, uintptr(at.L), uintptr(at.T), 10, 10, posNoAct)
		o.placed = [4]int32{}
	}
	o.scale = o.dpi(o.main)
	h := o.layout(s)
	w := o.px(panelWidth)
	x, y := at.R-w-o.px(48), at.T+(at.B-at.T-h)/2
	if to := [4]int32{x, y, w, h}; to != o.placed { // same place and size: leave the window alone
		pSetWindowPos.Call(o.main, topmostPos, uintptr(x), uintptr(y), uintptr(w), uintptr(h), posNoAct)
		o.placed = to
	}
	pInvalidate.Call(o.main, 0, 0)
}

func (o *Overlay) nextNotice() {
	pKillTimer.Call(o.note, noticeTimer)
	if len(o.pending) == 0 {
		o.notice = ""
		pShowWindow.Call(o.note, swHide)
		return
	}
	o.notice, o.pending = o.pending[0], o.pending[1:]
	front := o.prev
	if front == 0 {
		front, _, _ = pGetForeground.Call()
	}
	if gw := findGameWindow(); gw != 0 {
		front = gw
	}
	at := o.screen(front)
	pSetWindowPos.Call(o.note, topmostPos, uintptr(at.L), uintptr(at.T), 10, 10, posNoAct)
	k := o.dpi(o.note)
	w, h := int32(noticeWidth*k), int32(56*k)
	pSetWindowPos.Call(o.note, topmostPos, uintptr(at.L+(at.R-at.L-w)/2), uintptr(at.T+int32(36*k)), uintptr(w), uintptr(h), posNoAct)
	pInvalidate.Call(o.note, 0, 0)
	pShowWindow.Call(o.note, swNoAct)
	pSetTimer.Call(o.note, noticeTimer, 5000, 0)
}

// ---- keys and actions

func (o *Overlay) keyDown(k uintptr) {
	n := len(o.rows)
	if n == 0 {
		return
	}
	switch k {
	case 0x1B: // Esc
		o.hide(true)
		return
	case 0x26: // up
		o.sel, o.asking = (o.sel+n-1)%n, ""
	case 0x28, 0x09: // down, Tab
		o.sel, o.asking = (o.sel+1)%n, ""
	case 0x25:
		o.side(-1)
	case 0x27:
		o.side(1)
	case 0x0D, 0x20:
		o.press()
	}
	if o.shown {
		o.redraw()
	}
}

func (o *Overlay) side(step int) {
	switch r := o.rows[o.sel]; {
	case r.id == "level":
		o.mu.Lock()
		busy, level := o.busy, turnLevel(o.last.Level, step, o.last.HasOwn)
		o.mu.Unlock()
		if !busy {
			o.ask("level " + strconv.Itoa(level))
		}
	case r.value != "":
		o.pick = o.pick.turn(r.id, step)
	}
	o.redraw()
}

func (o *Overlay) press() {
	r := o.rows[o.sel]
	s, _, busy := o.state()
	if busy {
		return
	}
	if r.confirm != "" && o.asking != r.id {
		o.asking = r.id
		o.redraw()
		return
	}
	o.asking = ""
	switch {
	case r.value != "":
		o.side(1)
		return
	case r.id == "back":
		o.hide(true)
		return
	case r.id == "type":
		o.hide(true)
		o.typePassword(s.Room)
		return
	case r.id == "copy":
		m := tr(s.Lang, "Não deu para copiar. Tente de novo.")
		if o.copyText(s.Room) {
			m = tr(s.Lang, "Copiado. Cole no chat do pessoal.")
		}
		o.mu.Lock()
		o.msg = m
		o.mu.Unlock()
		o.redraw()
		return
	case r.id == "panel":
		o.hide(false)
	}
	o.ask(r.id)
	if o.shown {
		o.redraw()
	}
}

// ask asks the panel for something and shows what comes out of it.
func (o *Overlay) ask(action string) {
	o.mu.Lock()
	o.busy, o.msg = true, tr(o.last.Lang, "Um momento…")
	o.mu.Unlock()
	pick := o.pick
	go func() {
		m := o.src.Do(action, pick)
		now := o.src.State()
		o.mu.Lock()
		o.last, o.busy, o.msg = now, false, m // replacing last here: what the player just did needs no notice
		o.mu.Unlock()
		pPostMessage.Call(o.main, wmState, 0, 0)
	}()
}

const unicodeText = 13

func (o *Overlay) copyText(t string) bool {
	u, err := syscall.UTF16FromString(t)
	if err != nil {
		return false
	}
	if !o.openClipboard() {
		return false
	}
	defer pCloseClipboard.Call()
	n := uintptr(len(u) * 2)
	mem, _, _ := pGlobalAlloc.Call(2, n)
	if mem == 0 {
		return false
	}
	p, _, _ := pGlobalLock.Call(mem)
	pMoveMemory.Call(p, uintptr(unsafe.Pointer(&u[0])), n)
	pGlobalUnlock.Call(mem)
	pEmptyClipboard.Call()
	if r, _, _ := pSetClipboard.Call(unicodeText, mem); r == 0 { // from here on the memory belongs to Windows
		pGlobalFree.Call(mem)
		return false
	}
	return true
}

// ---- drawing

func (o *Overlay) px(v float64) int32 { return int32(v*o.scale + .5) }

const (
	margin  = 28.0
	topRows = 176.0
	rowH    = 44.0
	guestH  = 24.0
)

func guestsHeight(s State) float64 {
	if len(s.Guests) == 0 {
		return 0
	}
	return float64(len(s.Guests))*guestH + 14
}

// layout places the rows and returns the height of the window.
func (o *Overlay) layout(s State) int32 {
	id := ""
	if o.sel < len(o.rows) {
		id = o.rows[o.sel].id
	}
	y := topRows + guestsHeight(s)
	o.rows = o.rows[:0]
	o.sel = 0
	for i, l := range lines(s, o.pick) {
		at := rect{o.px(margin), o.px(y), o.px(panelWidth - margin), o.px(y + rowH - 4)}
		r := row{line: l, at: at}
		if l.value != "" {
			r.left = rect{at.R - o.px(190), at.T, at.R - o.px(95), at.B}
			r.right = rect{at.R - o.px(95), at.T, at.R, at.B}
		}
		o.rows = append(o.rows, r)
		if l.id == id { // the same row stays chosen when others appear
			o.sel = i
		}
		y += rowH
	}
	return o.px(y + 62)
}

// paint draws in memory first, so nothing flickers over the game.
func (o *Overlay) paint(h uintptr, draw func(dc uintptr, w, hgt int32)) {
	var ps paintStruct
	dc, _, _ := pBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	var r rect
	user32.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
	mem, _, _ := pCreateDC.Call(dc)
	bmp, _, _ := pCreateBitmap.Call(dc, uintptr(r.R), uintptr(r.B))
	old, _, _ := pSelect.Call(mem, bmp)
	pBkMode.Call(mem, 1)
	fill(mem, r, cBack)
	draw(mem, r.R, r.B)
	pBitBlt.Call(dc, 0, 0, uintptr(r.R), uintptr(r.B), mem, 0, 0, 0x00CC0020)
	pSelect.Call(mem, old)
	pDeleteObject.Call(bmp)
	pDeleteDC.Call(mem)
}

func fill(dc uintptr, r rect, color uintptr) {
	b, _, _ := pBrush.Call(color)
	pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), b)
	pDeleteObject.Call(b)
}

const (
	alignLeft   = 0
	alignCenter = 1
	alignRight  = 2
)

// text writes one line, vertically centred in r; what does not fit ends in "...".
func text(dc uintptr, s string, r rect, face string, size float64, color uintptr, align uintptr) {
	const singleLine, vcenter = 0x20, 0x4
	write(dc, s, r, face, size, color, align|singleLine|vcenter)
}

// paragraph writes in as many lines as fit in r.
func paragraph(dc uintptr, s string, r rect, face string, size float64, color uintptr) {
	const wordBreak, editControl = 0x10, 0x2000 // the second one leaves out a line that would be cut in half
	write(dc, s, r, face, size, color, wordBreak|editControl)
}

func write(dc uintptr, s string, r rect, face string, size float64, color uintptr, how uintptr) {
	height := -int32(size)
	f, _, _ := pFont.Call(uintptr(height), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf16(face))))
	old, _, _ := pSelect.Call(dc, f)
	pTextColor.Call(dc, color)
	u, err := syscall.UTF16FromString(s)
	if err == nil {
		const noPrefix, ellipsis = 0x800, 0x8000
		pDrawText.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&r)), how|noPrefix|ellipsis)
	}
	pSelect.Call(dc, old)
	pDeleteObject.Call(f)
}

func (o *Overlay) drawMain(dc uintptr, w, h int32) {
	s, msg, _ := o.state()
	k := o.scale
	fill(dc, rect{0, 0, o.px(4), h}, cRed)
	o.drawLogo(dc, o.px(margin), o.px(24), o.px(190))
	key := s.Key
	if o.byPad {
		key = "B"
	} else if key == Off || key == "" {
		key = "Esc"
	}
	right := o.px(panelWidth - margin)
	text(dc, tr(s.Lang, "%s fecha", key), rect{o.px(260), o.px(24), right, o.px(24) + o.px(50)}, fontText, 13*k, cMute, alignRight)
	title, sub := headline(s)
	color := uintptr(cInk)
	if s.Server || s.Host != "" {
		color = cGood
	}
	text(dc, title, rect{o.px(margin), o.px(90), right, o.px(130)}, fontCond, 34*k, color, alignLeft)
	text(dc, sub, rect{o.px(margin), o.px(130), right, o.px(156)}, fontText, 14*k, cMute, alignLeft)
	y := topRows - 6
	for _, g := range s.Guests {
		c := uintptr(cMute)
		switch g.State {
		case "menu", "queue", "room", "match":
			c = cGood
		case "silent", "dropped":
			c = cAlert
		}
		r := rect{o.px(margin), o.px(y), right, o.px(y + guestH)}
		text(dc, short(g.Name, 16), r, fontText, 15*k, cInk, alignLeft)
		text(dc, tr(s.Lang, where[g.State]), r, fontText, 14*k, c, alignRight)
		y += guestH
	}
	for i, r := range o.rows {
		bg, ink := uintptr(cRow), uintptr(cInk)
		if i == o.sel {
			bg, ink = cRed, 0xFFFFFF
		}
		fill(dc, r.at, bg)
		in := rect{r.at.L + o.px(16), r.at.T, r.at.R - o.px(16), r.at.B}
		label := r.label
		if o.asking == r.id {
			text(dc, r.confirm, in, fontText, 14*k, ink, alignLeft)
			continue
		}
		text(dc, label, in, fontCond, 20*k, ink, alignLeft)
		if r.value != "" {
			v := rect{r.left.L, r.at.T, r.right.R, r.at.B}
			text(dc, r.value, v, fontCond, 19*k, ink, alignCenter)
			text(dc, "‹", rect{v.L + o.px(6), v.T, v.L + o.px(30), v.B}, fontText, 24*k, ink, alignCenter)
			text(dc, "›", rect{v.R - o.px(30), v.T, v.R - o.px(6), v.B}, fontText, 24*k, ink, alignCenter)
		}
	}
	if msg == "" {
		msg = tr(s.Lang, "Setas e Enter, ou o mouse. O jogo não pausa.")
		if o.byPad {
			msg = tr(s.Lang, "Direcional e A. B fecha. O jogo não pausa.")
		}
	}
	text(dc, msg, rect{o.px(margin), h - o.px(50), right, h - o.px(18)}, fontText, 13*k, cMute, alignLeft)
}

func (o *Overlay) drawNote(dc uintptr, w, h int32) {
	k := float64(h) / 56
	fill(dc, rect{0, 0, int32(4 * k), h}, cRed)
	text(dc, o.notice, rect{int32(16 * k), 0, w - int32(16*k), h}, fontCond, 20*k, cInk, alignCenter)
}

func (o *Overlay) drawLogo(dc uintptr, x, y, w int32) {
	if o.logo != nil {
		b := o.logo.Bounds()
		o.drawImage(dc, o.logo, x, y, w, int32(int(w)*b.Dy()/b.Dx()))
	}
}

// drawImage scales a picture (averaging, so it stays clean) over the background colour.
func (o *Overlay) drawImage(dc uintptr, img image.Image, x, y, w, h int32) {
	b := img.Bounds()
	pix := make([]byte, int(w)*int(h)*4)
	for j := 0; j < int(h); j++ {
		for i := 0; i < int(w); i++ {
			x0, x1 := b.Min.X+i*b.Dx()/int(w), b.Min.X+(i+1)*b.Dx()/int(w)
			y0, y1 := b.Min.Y+j*b.Dy()/int(h), b.Min.Y+(j+1)*b.Dy()/int(h)
			var r, g, bl, a, n uint64
			for yy := y0; yy < max(y1, y0+1); yy++ {
				for xx := x0; xx < max(x1, x0+1); xx++ {
					cr, cg, cb, ca := img.At(xx, yy).RGBA() // already multiplied by the transparency
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			mix := func(c, back uint64) byte { return byte((c/n + back*257*(65535-a/n)/65535) >> 8) }
			p := (j*int(w) + i) * 4
			pix[p], pix[p+1], pix[p+2] = mix(bl, backB), mix(g, backG), mix(r, backR)
		}
	}
	bi := bitmapInfo{Size: 40, Width: w, Height: -h, Planes: 1, Bits: 32}
	pSetDIBits.Call(dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, 0, uintptr(h), uintptr(unsafe.Pointer(&pix[0])),
		uintptr(unsafe.Pointer(&bi)), 0)
}
