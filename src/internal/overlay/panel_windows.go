package overlay

import (
	"errors"
	"image"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"renascido/internal/canvas"
	"renascido/internal/hud"
	"renascido/internal/sfx"
	"renascido/internal/typing"
)

// side is the window of the panel. It has a thread of its own, and everything but run and open belongs to it.
type side struct {
	p     *panel
	hwnd  uintptr
	sheet *canvas.Sheet // made the first time it opens
	kit   *canvas.Kit
	logo  image.Image
	pic   *canvas.Picture
	focus typing.Focus
	open  atomic.Bool

	cover   func(hwnd uintptr) // told of the window when it opens, and of 0 when it closes
	refused func()             // Windows did not give it the keyboard
	padOnly func()             // the same, but it was opened with the controller, which needs none
	broken  func(error)        // it could not be drawn
	paste   func() string
	game    func() uintptr // the window of the game, 0 = none
	play    func(id sfx.ID, volume int)
	up      func(vk uint32) // tells the game that a key was let go
	alone   bool            // for tests in a desktop that nobody sees

	back    uintptr         // the window that gets the keyboard at the end
	mine    bool            // the keyboard is with this window
	carried map[uint32]bool // keys that were already down when it got the keyboard, until they are let go
	leaving time.Time       // the player closed it, and the key that did it is still down
	mouse   [2]int          // where it was; x < 0 = not known
	hits    []hit
	at      [3]int // where it is, and how tall
	scale   float64
	began   time.Time
	spent   time.Duration // on the last picture, to measure

	mu sync.Mutex
	do []func()
}

const (
	wmActivate    = 0x0006
	wmClose       = 0x0010
	wmKeyDown     = 0x0100
	wmChar        = 0x0102
	wmSysChar     = 0x0106
	wmSysCommand  = 0x0112
	wmTimer       = 0x0113
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmRButtonDown = 0x0204
	wmMouseWheel  = 0x020A
	wmDo          = 0x8001

	focusTimer = 1
	drawTimer  = 2
	drawEach   = 66 // ms: only the pulse and the light move by themselves
)

type wndClass struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

var sides sync.Map // window -> *side

var sideClass = sync.OnceValue(func() *uint16 {
	inst, _, _ := pGetModuleHandle.Call(0)
	arrow, _, _ := pLoadCursor.Call(0, 32512)
	c := wndClass{WndProc: syscall.NewCallback(sideProc), Instance: inst, Cursor: arrow, ClassName: utf16("RENascidoPainel")}
	c.Size = uint32(unsafe.Sizeof(c))
	pRegisterClass.Call(uintptr(unsafe.Pointer(&c)))
	return c.ClassName
})

func utf16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// start makes the window, hidden, and the thread it lives in.
func (s *side) start() error {
	ready := make(chan error)
	go func() {
		runtime.LockOSThread() // windows belong to the thread that made them
		if pThreadDpi.Find() == nil {
			pThreadDpi.Call(^uintptr(3)) // per monitor, version 2: the real pixels of each screen
		}
		const topmost, toolWindow, layered, popup = 0x8, 0x80, 0x80000, 0x80000000
		name := sideClass()
		inst, _, _ := pGetModuleHandle.Call(0)
		h, _, _ := pCreateWindow.Call(topmost|toolWindow|layered, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(utf16("RE:NASCIDO"))), popup, 0, 0, 10, 10, 0, 0, inst, 0)
		if h == 0 {
			ready <- errors.New("Windows did not make the window of the panel")
			return
		}
		s.hwnd, s.began = h, time.Now()
		s.focus = typing.Focus{Hwnd: h, Timer: focusTimer, Alone: s.alone, Got: func() {
			s.mine = true
			s.carry(typing.Held())
		}, Refused: func() {
			if s.p.byPad {
				s.padOnly()
				return
			}
			s.hide(false)
			s.refused()
		}}
		sides.Store(h, s)
		ready <- nil
		var m typing.Message
		for {
			if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
				return
			}
			if m.Message != wmKeyDown || !s.carried[uint32(m.WParam)] { // what the player was doing in the game writes nothing here
				pTranslate.Call(uintptr(unsafe.Pointer(&m)))
			}
			pDispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	return <-ready
}

// carry takes note of the keys that were down in the game when the keyboard came here. The player who was walking with W is
// not to run down the lines; and the game, that will not see W go up, is told now that it did.
func (s *side) carry(held []uint32) {
	s.carried = map[uint32]bool{}
	for _, k := range held {
		// not the mouse, nor the key of the panel, which the game never saw, nor left and right of Shift, Ctrl and Alt, that come also as one
		if k <= 6 || k == Keys[s.p.s.Key] || k >= 0xA0 && k <= 0xA5 {
			continue
		}
		s.carried[k] = true
		if s.up != nil && k != vkAlt { // Alt alone opens the menu of a window
			s.up(k)
		}
	}
}

// letGo tells the game that a key went up.
func (s *side) letGo(vk uint32) {
	if s.back == 0 || s.back != s.game() {
		return
	}
	scan, _, _ := pMapKey.Call(uintptr(vk), 0)
	pPostMessage.Call(s.back, wmKeyUp, uintptr(vk), 0xC0000001|(scan&0xFF)<<16)
}

// sounds plays what was asked for since the last time.
func (s *side) sounds() {
	if id, ok := s.p.heard(time.Now()); ok && s.play != nil {
		s.play(id, 100-s.p.s.SoundCut)
	}
}

// run does something in the thread of the window, and draws it again.
func (s *side) run(f func()) {
	s.mu.Lock()
	s.do = append(s.do, f)
	s.mu.Unlock()
	pPostMessage.Call(s.hwnd, wmDo, 0, 0)
}

// show opens it over the game, or on the screen that is being used if there is none.
func (s *side) show(st State, f Friends) {
	if s.open.Load() {
		return
	}
	if s.sheet == nil {
		sheet, err := canvas.NewSheet(canvas.Software)
		if err != nil {
			s.broken(err)
			return
		}
		s.sheet, s.kit = sheet, canvas.NewKit(sheet.Canvas)
		if s.logo != nil {
			s.pic = canvas.Drawing(s.logo)
		}
	}
	if s.back = s.game(); s.back == 0 {
		s.back, _, _ = pGetForeground.Call()
	}
	s.mouse, s.leaving, s.mine = [2]int{-1, -1}, time.Time{}, false
	s.carried = nil
	s.p.now = time.Now()
	s.p.begin(st, f)
	s.open.Store(true)
	if !s.draw() {
		s.open.Store(false)
		s.broken(s.sheet.Err)
		return
	}
	s.p.cue(sfx.Popup)
	s.cover(s.hwnd)
	pShowWindow.Call(s.hwnd, 4) // without taking the keyboard: Windows may refuse it
	const noSize, noMove, noActivate = 1, 2, 0x10
	pSetWindowPos.Call(s.hwnd, ^uintptr(0), 0, 0, 0, 0, noSize|noMove|noActivate)
	pSetTimer.Call(s.hwnd, drawTimer, drawEach, 0)
	typing.FreeMouse() // games keep the mouse inside their window
	s.focus.Ask()
}

// leave closes it when the key that did it is let go: the game must not see that key go up without having gone down.
func (s *side) leave() {
	if s.open.Load() && s.leaving.IsZero() {
		s.leaving = time.Now()
		s.sounds()
		s.left()
	}
}

func (s *side) left() {
	for _, k := range typing.Held() {
		if k > 6 && !s.alone && time.Since(s.leaving) < 700*time.Millisecond { // 1 to 6 are of the mouse
			pSetTimer.Call(s.hwnd, drawTimer, 10, 0)
			return
		}
	}
	s.hide(true)
}

func (s *side) hide(back bool) {
	if !s.open.Load() {
		return
	}
	s.sounds()
	s.focus.Stop()
	pKillTimer.Call(s.hwnd, drawTimer)
	s.p.stopWriting()
	s.open.Store(false)
	had := s.mine
	s.mine = false
	s.cover(0)
	if ok, _, _ := pIsWindow.Call(s.back); back && had && ok != 0 {
		pSetForeground.Call(s.back)
	}
	pShowWindow.Call(s.hwnd, 0)
}

// draw paints it where the game is now; false = it could not.
func (s *side) draw() bool {
	from := time.Now()
	x, y, w, h, ok := client(s.back)
	if s.game() == 0 || !ok {
		x, y, w, h = hud.Screen(s.back)
	}
	if w <= 0 || h <= 0 {
		return false
	}
	scale, uw, uh := hud.Fit(w, h)
	s.p.now, s.kit.T = from, from.Sub(s.began).Seconds()
	if s.sheet.Paint(sideW, uh, scale, func() { s.hits = s.p.draw(s.kit, s.pic, uh) }) != nil {
		return false
	}
	s.at, s.scale = [3]int{x + int((uw-sideW)*scale), y, h}, scale
	ok = s.sheet.Show(s.hwnd, s.at[0], s.at[1], 1) == nil
	s.spent = time.Since(from)
	return ok
}

// client is where the inside of a window is, in pixels of the screen.
func client(hwnd uintptr) (x, y, w, h int, ok bool) {
	var r [4]int32
	var o [2]int32
	if small, _, _ := pIsIconic.Call(hwnd); small != 0 {
		return
	}
	pClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	pToScreen.Call(hwnd, uintptr(unsafe.Pointer(&o)))
	return int(o[0]), int(o[1]), int(r[2]), int(r[3]), r[2] > 0 && r[3] > 0
}

// panelKeys are the keys of the keyboard that move in the panel. None of them is looked at while the player writes.
var panelKeys = map[uintptr]int{0x26: canvas.KeyUp, 0x28: canvas.KeyDown, 0x09: canvas.KeyDown, 0x25: canvas.KeyLeft, 0x27: canvas.KeyRight, 0x0D: canvas.KeyOK, 0x20: canvas.KeyOK,
	0x1B: canvas.KeyBack, 'W': canvas.KeyUp, 'S': canvas.KeyDown, 'A': canvas.KeyLeft, 'D': canvas.KeyRight, 'Q': canvas.KeyPrev, 'E': canvas.KeyNext, 'R': canvas.KeyExtra}

// keyDown is a key of the keyboard; again = it is only being held.
func (s *side) keyDown(vk uintptr, again bool) {
	p := s.p
	if !s.leaving.IsZero() || s.carried[uint32(vk)] {
		return
	}
	if p.writing != "" {
		if again && (vk == 0x0D || vk == 0x1B) { // it is the one that began this
			return
		}
		ctrl := held(vkControl) && !held(vkAlt)
		if a := p.keys.Down(uint32(vk), ctrl, held(vkShift)); a == typing.Paste {
			p.keys.Insert(s.paste())
			p.cue(sfx.Type)
		} else {
			p.wrote(a)
		}
		return
	}
	p.byPad = false
	if vk == uintptr(Keys[p.s.Key]) && !again {
		p.cue(sfx.Back)
		s.leave()
		return
	}
	k := panelKeys[vk]
	if k == 0 || again && k > canvas.KeyRight {
		return
	}
	p.key(k)
}

func (s *side) padKey(k int) {
	if s.open.Load() && s.leaving.IsZero() {
		s.p.byPad = true
		s.p.key(k)
	}
}

// find is what the mouse is over, the last one drawn first.
func (s *side) find(l uintptr, does func(hit) func()) func() {
	x, y := float64(int16(l))/s.scale, float64(int16(l>>16))/s.scale
	for i := len(s.hits) - 1; i >= 0; i-- {
		if h := s.hits[i]; h.r.Has(x, y) {
			return does(h)
		}
	}
	return nil
}

func sideProc(hwnd, msg, w, l uintptr) uintptr {
	v, ok := sides.Load(hwnd)
	if !ok {
		r, _, _ := pDefWindowProc.Call(hwnd, msg, w, l)
		return r
	}
	s := v.(*side)
	if msg == wmDo {
		s.mu.Lock()
		l := s.do
		s.do = nil
		s.mu.Unlock()
		for _, f := range l {
			f()
		}
		if s.open.Load() {
			s.draw()
		}
		s.sounds()
		return 0
	}
	if !s.open.Load() {
		r, _, _ := pDefWindowProc.Call(hwnd, msg, w, l)
		return r
	}
	p := s.p
	switch msg {
	case wmTimer:
		if w == focusTimer {
			s.focus.Again()
			return 0
		}
		if !s.leaving.IsZero() {
			s.left()
			return 0
		}
		if ok, _, _ := pIsWindow.Call(s.back); ok == 0 { // the game closed, or fell
			s.hide(false)
			return 0
		}
	case wmActivate:
		if w&0xFFFF == 0 && s.mine { // the player clicked in the game or went to another program
			s.hide(false)
			return 0
		}
	case wmClose: // Alt+F4 closes the panel, not the program
		p.cue(sfx.Back)
		s.leave()
		return 0
	case wmSysChar: // Alt with a letter would beep
		return 0
	case wmSysCommand:
		if w&0xFFF0 == 0xF100 { // Alt or F10 alone would freeze the window in a menu that does not exist
			return 0
		}
	case wmSysKeyDown: // F10 comes this way
		if w == uintptr(Keys[p.s.Key]) {
			s.keyDown(w, l&(1<<30) != 0)
			return 0
		}
		r, _, _ := pDefWindowProc.Call(hwnd, msg, w, l) // Alt+F4 becomes wmClose
		return r
	case wmKeyDown:
		s.keyDown(w, l&(1<<30) != 0)
	case wmKeyUp:
		delete(s.carried, uint32(w))
		return 0
	case wmChar:
		if p.writing == "" {
			return 0
		}
		p.wrote(p.keys.Letter(uint16(w)))
	case wmMouseMove:
		at := [2]int{int(int16(l)), int(int16(l >> 16))}
		if s.mouse[0] < 0 || at == s.mouse { // the window came to the mouse, not the mouse to it
			s.mouse = at
			return 0
		}
		s.mouse, p.byPad = at, false
		if f := s.find(l, func(h hit) func() { return h.over }); f != nil && p.writing == "" {
			f()
		}
	case wmLButtonDown:
		if p.byPad = false; !s.leaving.IsZero() {
			return 0
		}
		f := s.find(l, func(h hit) func() { return h.press })
		if f == nil {
			return 0
		}
		f()
	case wmRButtonDown:
		if p.byPad = false; s.leaving.IsZero() {
			p.key(canvas.KeyBack)
		}
	case wmMouseWheel:
		if p.byPad = false; p.writing == "" || p.writing == "chat" {
			p.move(map[bool]int{true: -1, false: 1}[int16(w>>16) > 0])
		}
	default:
		r, _, _ := pDefWindowProc.Call(hwnd, msg, w, l)
		return r
	}
	if s.open.Load() {
		s.draw()
	}
	s.sounds()
	return 0
}

const (
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
)
