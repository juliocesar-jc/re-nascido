package launcher

import (
	"errors"
	"os"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"renascido/internal/canvas"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	imm32    = syscall.NewLazyDLL("imm32.dll")

	pRegister      = user32.NewProc("RegisterClassExW")
	pCreate        = user32.NewProc("CreateWindowExW")
	pDefault       = user32.NewProc("DefWindowProcW")
	pPeek          = user32.NewProc("PeekMessageW")
	pTranslate     = user32.NewProc("TranslateMessage")
	pDispatch      = user32.NewProc("DispatchMessageW")
	pPost          = user32.NewProc("PostMessageW")
	pWait          = user32.NewProc("MsgWaitForMultipleObjects")
	pShow          = user32.NewProc("ShowWindow")
	pSetPos        = user32.NewProc("SetWindowPos")
	pDestroy       = user32.NewProc("DestroyWindow")
	pClientRect    = user32.NewProc("GetClientRect")
	pWindowRect    = user32.NewProc("GetWindowRect")
	pToClient      = user32.NewProc("ScreenToClient")
	pValidate      = user32.NewProc("ValidateRect")
	pForeground    = user32.NewProc("GetForegroundWindow")
	pSetForeground = user32.NewProc("SetForegroundWindow")
	pAllowFront    = user32.NewProc("AllowSetForegroundWindow")
	pFlash         = user32.NewProc("FlashWindowEx")
	pIconic        = user32.NewProc("IsIconic")
	pZoomed        = user32.NewProc("IsZoomed")
	pCapture       = user32.NewProc("SetCapture")
	pUncapture     = user32.NewProc("ReleaseCapture")
	pCursor        = user32.NewProc("LoadCursorW")
	pSetCursor     = user32.NewProc("SetCursor")
	pThreadDpi     = user32.NewProc("SetThreadDpiAwarenessContext")
	pDpi           = user32.NewProc("GetDpiForWindow")
	pMonitor       = user32.NewProc("MonitorFromWindow")
	pMonitorInfo   = user32.NewProc("GetMonitorInfoW")
	pSetTimer      = user32.NewProc("SetTimer")
	pKillTimer     = user32.NewProc("KillTimer")
	pKeyState      = user32.NewProc("GetKeyState")
	pTrack         = user32.NewProc("TrackMouseEvent")
	pMessageBox    = user32.NewProc("MessageBoxW")
	pOpenClip      = user32.NewProc("OpenClipboard")
	pEmptyClip     = user32.NewProc("EmptyClipboard")
	pSetClip       = user32.NewProc("SetClipboardData")
	pGetClip       = user32.NewProc("GetClipboardData")
	pCloseClip     = user32.NewProc("CloseClipboard")
	pGetStyle      = user32.NewProc("GetWindowLongPtrW")
	pSetStyle      = user32.NewProc("SetWindowLongPtrW")
	pModule        = kernel32.NewProc("GetModuleHandleW")
	pLanguage      = kernel32.NewProc("GetUserDefaultUILanguage")
	pAlloc         = kernel32.NewProc("GlobalAlloc")
	pFreeMem       = kernel32.NewProc("GlobalFree")
	pLock          = kernel32.NewProc("GlobalLock")
	pUnlock        = kernel32.NewProc("GlobalUnlock")
	pMemSize       = kernel32.NewProc("GlobalSize")
	pMove          = kernel32.NewProc("RtlMoveMemory")
	pExtractIcon   = shell32.NewProc("ExtractIconExW")
	pLoadImage     = user32.NewProc("LoadImageW")
	pMetrics       = user32.NewProc("GetSystemMetrics")
	pSend          = user32.NewProc("SendMessageW")
	pNamedMessage  = user32.NewProc("RegisterWindowMessageW")
	pDwmAttribute  = dwmapi.NewProc("DwmSetWindowAttribute")
	pDwmFrame      = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	pNoIme         = imm32.NewProc("ImmAssociateContext")
)

const (
	wmSize           = 0x0005
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmErase          = 0x0014
	wmMinMax         = 0x0024
	wmSetCursor      = 0x0020
	wmNcCalc         = 0x0083
	wmNcHit          = 0x0084
	wmKeyDown        = 0x0100
	wmChar           = 0x0102
	wmSysKeyDown     = 0x0104
	wmTimer          = 0x0113
	wmMouseMove      = 0x0200
	wmLeftDown       = 0x0201
	wmLeftUp         = 0x0202
	wmLeftDouble     = 0x0203
	wmRightUp        = 0x0205
	wmWheel          = 0x020A
	wmMouseLeave     = 0x02A3
	wmCaptureChanged = 0x0215
	wmEnterMove      = 0x0231
	wmExitMove       = 0x0232
	wmDpi            = 0x02E0
	wmSetIcon        = 0x0080
	wmWake           = 0x8001
	wmFront          = 0x8002
	wmLeave          = 0x8003
	styleWindow      = 0x00CF0000 // title, borders, minimize, maximize
	popupStyle       = 0x80000000
	visible          = 0x10000000
	swMinimize       = 6
	swRestore        = 9
	swMaximize       = 3
	posNoZ           = 0x4
	posFrame         = 0x20
	posNoMoveSize    = 0x3
	captionHeight    = 34.0
)

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }

type wndClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}

type message struct {
	Hwnd    uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	At      point
	Private uint32
}

type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}

// window is the launcher's own frame: no Windows title bar, but it moves, snaps and resizes like any other.
type window struct {
	hwnd       uintptr
	ui         *ui
	c          *canvas.Canvas
	arrow      uintptr
	hand, beam uintptr
	icons      [2]uintptr // small and large
	onTaskbar  uintptr    // what Windows sends when the button on the taskbar is made
	tracking   bool
	full       bool // full screen
	before     rect // where it was
	wasMax     bool
	quit       bool
}

var shown atomic.Pointer[window]

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// Focus brings the launcher to the front. false = there is none.
func Focus() bool {
	w := shown.Load()
	if w == nil {
		return false
	}
	pPost.Call(w.hwnd, wmFront, 0, 0)
	return true
}

// LetFront lets another program (the launcher already open) take the front, which only the one in front may do.
func LetFront() { pAllowFront.Call(^uintptr(0)) }

// Alert shows a plain Windows message, for when the launcher itself cannot open.
func Alert(text string) { showBox(text, 0x10) }

// Notice is a plain Windows message for good news.
func Notice(text string) { showBox(text, 0x40) }

func showBox(text string, style uintptr) uintptr {
	const inFront = 0x10000 | 0x1000 // or it may open behind the window the player is in
	r, _, _ := pMessageBox.Call(0, uintptr(unsafe.Pointer(wide(text))), uintptr(unsafe.Pointer(wide("RE:NASCIDO"))), style|inFront)
	return r
}

// Confirm is a plain Windows question.
func Confirm(text string) bool {
	const yesNo, question, second, yes = 0x4, 0x20, 0x100, 6
	return showBox(text, yesNo|question|second) == yes
}

// Page opens a page of the launcher from outside it: the panel over the game asks for the ones it has no room for. "place "
// and the key of a host is the server of that person.
func Page(page string) {
	w := shown.Load()
	if w == nil {
		return
	}
	w.ui.post(func() { w.ui.openPage(page) })
}

// Quit closes the launcher without asking.
func Quit() {
	if w := shown.Load(); w != nil {
		pPost.Call(w.hwnd, wmLeave, 0, 0)
	}
}

// Run shows the launcher until the player closes it.
func Run(h Host) error {
	runtime.LockOSThread()
	if pThreadDpi.Find() == nil {
		pThreadDpi.Call(^uintptr(3)) // per monitor, version 2
	}
	w := &window{}
	inst, _, _ := pModule.Call(0)
	w.arrow, _, _ = pCursor.Call(0, 32512)
	w.hand, _, _ = pCursor.Call(0, 32649)
	w.beam, _, _ = pCursor.Call(0, 32513)
	cls := wndClass{Style: 0x8, Proc: syscall.NewCallback(w.proc), Instance: inst, Name: wide("RENascidoLauncher")}
	cls.Size = uint32(unsafe.Sizeof(cls))
	w.loadIcons(inst, 1)
	cls.SmallIcon, cls.Icon = w.icons[0], w.icons[1]
	w.onTaskbar, _, _ = pNamedMessage.Call(uintptr(unsafe.Pointer(wide("TaskbarButtonCreated"))))
	pRegister.Call(uintptr(unsafe.Pointer(&cls)))
	const anywhere = 0x80000000
	w.hwnd, _, _ = pCreate.Call(0, uintptr(unsafe.Pointer(cls.Name)), uintptr(unsafe.Pointer(wide("RE:NASCIDO"))), styleWindow, anywhere, anywhere, 1280, 720, 0, 0, inst, 0)
	if w.hwnd == 0 {
		return errors.New("Windows did not make the window")
	}
	var err error
	if w.c, err = canvas.New(w.hwnd); err != nil {
		pDestroy.Call(w.hwnd)
		return err
	}
	pNoIme.Call(w.hwnd, 0)
	w.loadIcons(inst, w.dpi())
	w.showIcons()
	dark := uint32(1)
	pDwmAttribute.Call(w.hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	shadow := [4]int32{0, 0, 1, 0}
	pDwmFrame.Call(w.hwnd, uintptr(unsafe.Pointer(&shadow)))
	w.ui = newUI(h, w)

	k, area := w.dpi(), w.monitor().Work
	width, height := int32(1280*k), int32(720*k)
	if s := min(.92*float64(area.R-area.L)/float64(width), .92*float64(area.B-area.T)/float64(height), 1); s < 1 {
		width, height = int32(float64(width)*s), int32(float64(height)*s)
	}
	pSetPos.Call(w.hwnd, 0, uintptr(area.L+(area.R-area.L-width)/2), uintptr(area.T+(area.B-area.T-height)/2), uintptr(width), uintptr(height), posNoZ|posFrame)
	w.sized()
	shown.Store(w)
	defer shown.Store(nil)
	w.paint() // the first picture is ready before the window appears
	pShow.Call(w.hwnd, 5)
	pSetForeground.Call(w.hwnd)
	for !w.quit {
		w.pump()
	}
	pDestroy.Call(w.hwnd)
	return nil
}

// loadIcons takes the icon from this program as it is in memory. The file is only a second try: right after an update
// or a download the antivirus may be holding it, and the taskbar would show an empty square until the launcher closed.
func (w *window) loadIcons(inst uintptr, scale float64) {
	const image, iconID = 1, 1
	for i, metric := range []uintptr{49, 11} { // SM_CXSMICON, SM_CXICON: what the main screen uses
		side, _, _ := pMetrics.Call(metric)
		side = max(side, uintptr(float64([]int{16, 32}[i])*scale))
		if h, _, _ := pLoadImage.Call(inst, iconID, image, side, side, 0); h != 0 {
			w.icons[i] = h
		}
	}
	if w.icons[0] != 0 && w.icons[1] != 0 {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	var small, large uintptr
	pExtractIcon.Call(uintptr(unsafe.Pointer(wide(exe))), 0, uintptr(unsafe.Pointer(&large)), uintptr(unsafe.Pointer(&small)), 1)
	for i, h := range []uintptr{small, large} {
		if w.icons[i] == 0 {
			w.icons[i] = h
		}
	}
}

// showIcons gives the icons to the window. It is done again every time the taskbar makes a button for it, which also
// happens when Explorer starts over.
func (w *window) showIcons() {
	for i, h := range w.icons {
		if h != 0 {
			pSend.Call(w.hwnd, wmSetIcon, uintptr(i), h)
		}
	}
}

// pump handles what arrived and draws: at the screen's pace while the player is here, slower when they are not.
func (w *window) pump() {
	var m message
	for {
		r, _, _ := pPeek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1)
		if r == 0 {
			break
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
	front, _, _ := pForeground.Call()
	icon, _, _ := pIconic.Call(w.hwnd)
	pause := time.Duration(0)
	switch {
	case icon != 0:
		pause = 500 * time.Millisecond
	case front != w.hwnd && w.ui.gameOpen(): // the graphics card is the game's now
		pause = 250 * time.Millisecond
	case front != w.hwnd:
		pause = 40 * time.Millisecond
	}
	if front == w.hwnd {
		w.ui.pad.poll(w.ui)
	}
	w.ui.tick()
	if icon == 0 {
		start := time.Now()
		w.paint()
		if pause == 0 && time.Since(start) < 2*time.Millisecond { // the screen did not make us wait
			pause = 8 * time.Millisecond
		}
	}
	if pause > 0 {
		pWait.Call(0, 0, 0, uintptr(pause/time.Millisecond), 0x04FF)
	}
}

// flash makes the button of the taskbar blink until the player comes.
func (w *window) flash() {
	info := struct {
		Size  uint32
		Hwnd  uintptr
		Flags uint32
		Count uint32
		Time  uint32
	}{Hwnd: w.hwnd, Flags: 2 | 12, Count: 3} // the button of the taskbar, until the window comes to the front
	info.Size = uint32(unsafe.Sizeof(info))
	pFlash.Call(uintptr(unsafe.Pointer(&info)))
}

// inFront says whether the player is looking at the launcher.
func (w *window) inFront() bool {
	front, _, _ := pForeground.Call()
	return front == w.hwnd
}

func (w *window) paint() { w.c.Frame(w.ui.draw) }

// wake makes the loop look at what a goroutine left for it.
func (w *window) wake() { pPost.Call(w.hwnd, wmWake, 0, 0) }

func (w *window) dpi() float64 {
	if pDpi.Find() != nil {
		return 1
	}
	d, _, _ := pDpi.Call(w.hwnd)
	return max(float64(d), 96) / 96
}

func (w *window) monitor() monitorInfo {
	m, _, _ := pMonitor.Call(w.hwnd, 2)
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	pMonitorInfo.Call(m, uintptr(unsafe.Pointer(&mi)))
	return mi
}

func (w *window) maximized() bool { r, _, _ := pZoomed.Call(w.hwnd); return r != 0 }

func (w *window) sized() {
	var r rect
	pClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	w.c.Resize(int(r.R), int(r.B))
}

func (w *window) minimize() { pShow.Call(w.hwnd, swMinimize) }

func (w *window) toggleMax() {
	switch {
	case w.full:
		w.toggleFull()
	case w.maximized():
		pShow.Call(w.hwnd, swRestore)
	default:
		pShow.Call(w.hwnd, swMaximize)
	}
}

// toggleFull goes in and out of full screen, without a border.
func (w *window) toggleFull() {
	const gwlStyle = ^uintptr(15) // -16
	if !w.full {
		w.wasMax = w.maximized()
		if w.wasMax {
			pShow.Call(w.hwnd, swRestore)
		}
		pWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&w.before)))
		w.full = true
		m := w.monitor().Monitor
		pSetStyle.Call(w.hwnd, gwlStyle, popupStyle|visible)
		pSetPos.Call(w.hwnd, 0, uintptr(m.L), uintptr(m.T), uintptr(m.R-m.L), uintptr(m.B-m.T), posNoZ|posFrame)
		return
	}
	w.full = false
	pSetStyle.Call(w.hwnd, gwlStyle, styleWindow|visible)
	b := w.before
	pSetPos.Call(w.hwnd, 0, uintptr(b.L), uintptr(b.T), uintptr(b.R-b.L), uintptr(b.B-b.T), posNoZ|posFrame)
	if w.wasMax {
		pShow.Call(w.hwnd, swMaximize)
	}
}

func low(l uintptr) (float64, float64) { return float64(int16(l)), float64(int16(l >> 16)) }

func (w *window) proc(h, msg, wp, lp uintptr) uintptr {
	if w.ui == nil || h != w.hwnd {
		if msg == wmNcCalc && wp != 0 {
			return 0
		}
		r, _, _ := pDefault.Call(h, msg, wp, lp)
		return r
	}
	if msg == w.onTaskbar && msg != 0 {
		w.showIcons()
		return 0
	}
	mouse := func() (float64, float64) { x, y := low(lp); return x / w.c.Scale, y / w.c.Scale }
	switch msg {
	case wmNcCalc:
		if wp != 0 { // the whole window is ours; maximized, Windows makes it bigger than the screen
			if w.maximized() && !w.full {
				area := w.monitor().Work
				pMove.Call(lp, uintptr(unsafe.Pointer(&area)), unsafe.Sizeof(area))
			}
			return 0
		}
	case wmNcHit:
		return w.hit(lp)
	case wmSize:
		if wp != 1 {
			w.sized()
			w.paint()
		}
		return 0
	case wmEnterMove: // Windows keeps the loop to itself while the window is dragged
		pSetTimer.Call(h, 1, 15, 0)
	case wmExitMove:
		pKillTimer.Call(h, 1)
	case wmTimer:
		w.ui.tick()
		w.paint()
		return 0
	case wmPaint:
		pValidate.Call(h, 0)
		return 0
	case wmErase:
		return 1
	case wmMinMax:
		k := w.dpi()
		size := point{int32(960 * k), int32(540 * k)}
		pMove.Call(lp+24, uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(size)) // MINMAXINFO.ptMinTrackSize
		return 0
	case wmDpi:
		var r rect
		pMove.Call(uintptr(unsafe.Pointer(&r)), lp, unsafe.Sizeof(r))
		if !w.full {
			pSetPos.Call(h, 0, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), posNoZ)
		}
		return 0
	case wmClose:
		w.ui.askQuit()
		return 0
	case wmWake:
		return 0
	case wmLeave:
		w.quit = true
		return 0
	case wmFront:
		if r, _, _ := pIconic.Call(h); r != 0 {
			pShow.Call(h, swRestore)
		}
		pSetForeground.Call(h)
		return 0
	case wmSetCursor:
		if lp&0xFFFF == 1 {
			c := w.arrow
			switch w.ui.pointer {
			case pointHand:
				c = w.hand
			case pointText:
				c = w.beam
			}
			pSetCursor.Call(c)
			return 1
		}
	case wmMouseMove:
		if !w.tracking {
			ev := struct {
				size, flags uint32
				hwnd        uintptr
				hover       uint32
			}{flags: 2, hwnd: h}
			ev.size = uint32(unsafe.Sizeof(ev))
			pTrack.Call(uintptr(unsafe.Pointer(&ev)))
			w.tracking = true
		}
		x, y := mouse()
		w.ui.mouseMove(x, y)
		return 0
	case wmMouseLeave:
		w.tracking = false
		w.ui.mouseMove(-1, -1)
		return 0
	case wmLeftDown, wmLeftDouble:
		x, y := mouse()
		pCapture.Call(h)
		w.ui.mouseMove(x, y)
		w.ui.mouseDown(x, y)
		return 0
	case wmLeftUp:
		pUncapture.Call()
		w.ui.mouseUp()
		return 0
	case wmRightUp:
		w.ui.usingPad = false
		w.ui.key(keyBack)
		return 0
	case wmWheel:
		w.ui.wheel(float64(int16(wp>>16)) / 120)
		return 0
	case wmSysKeyDown:
		if wp == 0x0D { // Alt+Enter
			w.toggleFull()
			return 0
		}
		if wp == 0x79 && w.ui.askingKey() { // F10 comes as if with Alt
			w.ui.repeat = lp&(1<<30) != 0
			w.ui.keyDown(int(wp), false)
			return 0
		}
	case wmKeyDown:
		if wp == 0x7A && !w.ui.askingKey() { // F11
			w.toggleFull()
			return 0
		}
		ctrl, _, _ := pKeyState.Call(0x11)
		alt, _, _ := pKeyState.Call(0x12) // with Ctrl it is AltGr, which only writes
		w.ui.repeat = lp&(1<<30) != 0
		w.ui.keyDown(int(wp), int16(ctrl) < 0 && int16(alt) >= 0)
		return 0
	case wmChar:
		w.ui.typed(rune(wp))
		return 0
	}
	r, _, _ := pDefault.Call(h, msg, wp, lp)
	return r
}

// hit tells Windows which part of the frame the mouse is on, so it moves and resizes the window for us.
func (w *window) hit(lp uintptr) uintptr {
	const client, caption, minButton, maxButton = 1, 2, 8, 9
	x, y := low(lp)
	p := point{int32(x), int32(y)}
	pToClient.Call(w.hwnd, uintptr(unsafe.Pointer(&p)))
	if w.full {
		return client
	}
	if !w.maximized() {
		b := int32(6 * w.dpi())
		wide, tall := w.c.Pixels()
		l, r, t, bt := p.X < b, p.X >= int32(wide)-b, p.Y < b, p.Y >= int32(tall)-b
		switch {
		case t && l:
			return 13
		case t && r:
			return 14
		case bt && l:
			return 16
		case bt && r:
			return 17
		case l:
			return 10
		case r:
			return 11
		case t:
			return 12
		case bt:
			return 15
		}
	}
	vx, vy := float64(p.X)/w.c.Scale, float64(p.Y)/w.c.Scale
	if vy < captionHeight && !w.ui.onFrameButton(vx, vy) {
		return caption
	}
	return client
}

// ---- clipboard

func (w *window) openClipboard() bool {
	for i := 0; i < 5; i++ { // another program may be using it right now
		if ok, _, _ := pOpenClip.Call(w.hwnd); ok != 0 {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

const unicodeText = 13

func (w *window) copyText(s string) bool {
	u, err := syscall.UTF16FromString(s)
	if err != nil || !w.openClipboard() {
		return false
	}
	defer pCloseClip.Call()
	n := uintptr(len(u) * 2)
	mem, _, _ := pAlloc.Call(2, n)
	if mem == 0 {
		return false
	}
	p, _, _ := pLock.Call(mem)
	if p == 0 {
		pFreeMem.Call(mem)
		return false
	}
	pMove.Call(p, uintptr(unsafe.Pointer(&u[0])), n)
	pUnlock.Call(mem)
	pEmptyClip.Call()
	if r, _, _ := pSetClip.Call(unicodeText, mem); r == 0 { // from here on the memory belongs to Windows
		pFreeMem.Call(mem)
		return false
	}
	return true
}

func (w *window) pasted() string {
	if !w.openClipboard() {
		return ""
	}
	defer pCloseClip.Call()
	mem, _, _ := pGetClip.Call(unicodeText)
	if mem == 0 {
		return ""
	}
	n, _, _ := pMemSize.Call(mem)
	n = min(n/2, 4096)
	p, _, _ := pLock.Call(mem)
	if p == 0 {
		return ""
	}
	defer pUnlock.Call(mem)
	if n == 0 {
		return ""
	}
	u := make([]uint16, n)
	pMove.Call(uintptr(unsafe.Pointer(&u[0])), p, n*2)
	return syscall.UTF16ToString(u)
}

// systemLanguage is the language Windows itself is in, when the launcher speaks it.
func systemLanguage() string {
	r, _, _ := pLanguage.Call()
	switch r & 0x3FF {
	case 0x16:
		return "pt"
	case 0x0A:
		return "es"
	}
	return "en"
}
