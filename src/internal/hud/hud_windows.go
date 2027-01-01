package hud

import (
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"renascido/internal/canvas"
	"renascido/internal/typing"
)

var (
	user32       = syscall.NewLazyDLL("user32.dll")
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	pRegister    = user32.NewProc("RegisterClassExW")
	pCreate      = user32.NewProc("CreateWindowExW")
	pDestroy     = user32.NewProc("DestroyWindow")
	pDefault     = user32.NewProc("DefWindowProcW")
	pShow        = user32.NewProc("ShowWindow")
	pSetPos      = user32.NewProc("SetWindowPos")
	pGetMessage  = user32.NewProc("GetMessageW")
	pTranslate   = user32.NewProc("TranslateMessage")
	pDispatch    = user32.NewProc("DispatchMessageW")
	pPostThread  = user32.NewProc("PostThreadMessageW")
	pPeek        = user32.NewProc("PeekMessageW")
	pTimer       = user32.NewProc("SetTimer")
	pKillTimer   = user32.NewProc("KillTimer")
	pFront       = user32.NewProc("GetForegroundWindow")
	pIsWindow    = user32.NewProc("IsWindow")
	pIconic      = user32.NewProc("IsIconic")
	pClient      = user32.NewProc("GetClientRect")
	pToScreen    = user32.NewProc("ClientToScreen")
	pThreadDpi   = user32.NewProc("SetThreadDpiAwarenessContext")
	pModule      = kernel32.NewProc("GetModuleHandleW")
	pMonitor     = user32.NewProc("MonitorFromWindow")
	pMonitorInfo = user32.NewProc("GetMonitorInfoW")
	pOwner       = user32.NewProc("GetWindowThreadProcessId")
	pHotkey      = user32.NewProc("RegisterHotKey")
	pUnhotkey    = user32.NewProc("UnregisterHotKey")
	pThreadID    = kernel32.NewProc("GetCurrentThreadId")
)

const (
	wmQuit  = 0x0012
	wmTimer = 0x0113
	wmDo    = 0x8001 // something was put in the queue

	wmHotKey = 0x0312

	vkF1 = 0x70
)

// Config is what the hud needs to know of who uses it. The functions are called in the thread of its windows: they must
// not wait for anything.
type Config struct {
	Game    uintptr // the window of the game, 0 = none: only the achievements show, on the screen that is being used
	Look    Look
	Send    func(text string) // the player sent a message
	Vote    func(choice int)  // the player voted
	Refused func()            // Windows did not let the box have the keyboard
	Pressed func(vk uint32)   // one of Keys.Others
	Won     func()            // an achievement began to show
	Taken   func(bool)        // whether another program has the shortcut Keys.Panel, so it does not work

	Kind      uint32        // canvas.Software (the usual) or canvas.Hardware
	Always    bool          // for tests in a desktop that nobody sees: show it even if the game is not in front
	Clipboard func() string // for tests: another clipboard
}

// layer is one window over the game.
type layer struct {
	hwnd  uintptr
	pen   *pen
	seen  bool
	key   string // what was drawn; the same = nothing to do
	alpha float64
	x, y  int
}

// HUD is everything that shows over the game. Its functions can be called from any place.
type HUD struct {
	Config
	Cover atomic.Uintptr // the panel, while it is open: it counts as the game being in front, and has its side of the screen

	thread   uint32
	keyboard uint32 // the thread of the hook
	hook     typing.Hook
	watched  atomic.Pointer[Keys]
	mu       sync.Mutex
	do       []func()
	done     chan struct{}

	// only for the thread of the windows
	entry                          *typing.Entry
	keys                           Keys
	chat, notice, won, vote, write *layer
	feed                           Feed
	notices                        queue[Notice]
	wins                           queue[Won]
	pic                            *canvas.Picture
	picOf                          *Won
	ask                            *Vote
	began, typed                   time.Time
	ticking                        int

	Painted, Spent atomic.Int64 // pictures made and nanoseconds spent on them, to measure
}

type wndClass struct {
	size, style                        uint32
	proc                               uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	small                              uintptr
}

var layerClass = sync.OnceValue(func() *uint16 {
	name, _ := syscall.UTF16PtrFromString("RENascidoHud")
	inst, _, _ := pModule.Call(0)
	c := wndClass{proc: pDefault.Addr(), instance: inst, name: name}
	c.size = uint32(unsafe.Sizeof(c))
	pRegister.Call(uintptr(unsafe.Pointer(&c)))
	return name
})

// newLayer makes a window that only shows: the mouse goes through it, it never has the keyboard, and Windows does not
// list it with the programs.
func newLayer(kind uint32) (*layer, error) {
	const topmost, transparent, toolWindow, layered, noActivate, popup = 0x8, 0x20, 0x80, 0x80000, 0x8000000, 0x80000000
	name := layerClass()
	inst, _, _ := pModule.Call(0)
	h, _, _ := pCreate.Call(topmost|transparent|toolWindow|layered|noActivate, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), popup, 0, 0, 1, 1, 0, 0, inst, 0)
	if h == 0 {
		return nil, errors.New("Windows did not make the window over the game")
	}
	p, err := newPen(kind)
	if err != nil {
		pDestroy.Call(h)
		return nil, err
	}
	return &layer{hwnd: h, pen: p}, nil
}

func (l *layer) hide() {
	if l.seen {
		pShow.Call(l.hwnd, 0)
		l.seen, l.key = false, ""
	}
}

func (l *layer) close() {
	if l != nil {
		l.pen.sheet.Close()
		pDestroy.Call(l.hwnd)
	}
}

// Start puts the hud over the game.
func Start(c Config) (*HUD, error) {
	if c.Kind == 0 {
		c.Kind = canvas.Software
	}
	h := &HUD{Config: c, done: make(chan struct{}), began: time.Now()}
	h.notices.late = noticeLate
	h.feed.Stays = c.Look.Stays
	h.hook.Game.Store(c.Game)
	h.watched.Store(&Keys{})
	ready := make(chan error)
	go h.windows(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	go h.listen(ready)
	<-ready
	return h, nil
}

// Stop takes everything away and waits for it.
func (h *HUD) Stop() {
	pPostThread.Call(uintptr(h.keyboard), wmQuit, 0, 0)
	pPostThread.Call(uintptr(h.thread), wmQuit, 0, 0)
	<-h.done
}

func (h *HUD) run(f func()) {
	h.mu.Lock()
	h.do = append(h.do, f)
	h.mu.Unlock()
	pPostThread.Call(uintptr(h.thread), wmDo, 0, 0)
}

// Say adds a line to the chat, and Forget takes them all away.
func (h *HUD) Say(l Line) { h.run(func() { h.feed.Add(l, time.Now()) }) }
func (h *HUD) Forget() {
	h.run(func() {
		h.feed.Clear()
		if h.entry != nil { // nor is a draft for them sent to others
			h.entry.Forget()
		}
	})
}

// Redraw looks again at who is in front and at Cover.
func (h *HUD) Redraw() { h.run(func() {}) }

// Tell shows a notice, after the ones that are waiting.
func (h *HUD) Tell(n Notice) { h.run(func() { h.notices.add(n, time.Now()) }) }

// Win shows an achievement, after the ones that are waiting.
func (h *HUD) Win(w Won) { h.run(func() { h.wins.add(w, time.Now()) }) }

// Ask shows a vote, and changes the one that is there; nil takes it away. F1, F2... work only while it is seen.
func (h *HUD) Ask(v *Vote) {
	h.run(func() {
		h.ask = v
		h.watch()
	})
}

// SetLook changes how the chat is written.
func (h *HUD) SetLook(l Look) { h.run(func() { h.Look, h.feed.Stays = l, l.Stays }) }

// SetKeys changes the shortcuts.
func (h *HUD) SetKeys(k Keys) {
	h.run(func() {
		h.keys, h.entry.Toggle, h.entry.Opener = k, 0, k.Write
		if k.Write >= vkF1 && k.Write < vkF1+24 { // a letter is to be written in the box, and Enter sends
			h.entry.Toggle = k.Write
		}
		if k.Write == 0 {
			h.entry.Shut()
		}
		h.watch()
	})
}

// SetGame says that the game has another window, as when it was closed and opened again.
func (h *HUD) SetGame(g uintptr) {
	h.run(func() {
		if h.Game != g {
			h.entry.Shut()
			h.Game = g
			h.hook.Game.Store(g)
			h.watch()
		}
	})
}

// Write opens the box, or closes it, as its key does.
func (h *HUD) Write() {
	h.run(func() {
		if h.entry.Writing() {
			h.entry.Shut()
		} else {
			h.entry.Open(h.Game)
		}
	})
}

func (h *HUD) press(vk uint32) {
	h.run(func() {
		switch i := int(vk) - vkF1; {
		case vk == h.keys.Write:
			if h.entry.Writing() {
				h.entry.Shut()
			} else {
				h.entry.Open(h.Game)
			}
		case i >= 0 && i < maxChoices:
			if h.ask.Pick(i) && h.Config.Vote != nil {
				h.Config.Vote(i)
			}
		case h.Pressed != nil:
			h.Pressed(vk)
		}
	})
}

const maxChoices = 4 // F1 to F4: the others may be shortcuts of the player

// watch tells the thread of the hook which keys to look at now.
func (h *HUD) watch() {
	k := Keys{}
	if h.Game != 0 {
		k = h.keys
		k.Others = append([]uint32{}, k.Others...)
		if h.ask != nil && !h.ask.Over {
			for i := range min(len(h.ask.Choices), maxChoices) {
				k.Others = append(k.Others, vkF1+uint32(i))
			}
		}
	}
	h.watched.Store(&k)
	pPostThread.Call(uintptr(h.keyboard), wmDo, 0, 0)
}

func perMonitor() {
	if pThreadDpi.Find() == nil {
		pThreadDpi.Call(^uintptr(3)) // the real pixels of each screen
	}
}

// listen is the thread of the hook. It only waits: every key of the PC passes by here while the game is open. With no
// shortcut there is no hook.
func (h *HUD) listen(ready chan error) {
	runtime.LockOSThread()
	id, _, _ := pThreadID.Call()
	h.keyboard = uint32(id)
	h.hook.Fired = h.press
	on, second := false, uint32(0) // the hook; the key that works by the other way, because there is no hook
	drop := func() {
		if on {
			h.hook.Stop()
		}
		if second != 0 {
			pUnhotkey.Call(0, 1)
		}
		on, second = false, 0
	}
	defer drop()
	var m typing.Message
	pPeek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // makes the queue, before anyone posts to it
	ready <- nil
	for {
		if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		switch m.Message {
		case wmHotKey:
			h.press(second)
		case wmDo:
			k := h.watched.Load()
			var all []uint32
			for _, v := range append([]uint32{k.Write, k.Panel}, k.Others...) {
				if v != 0 {
					all = append(all, v)
				}
			}
			h.hook.Listen(all...)
			taken := false
			if len(all) == 0 {
				drop()
			} else if !on {
				if on = h.hook.Start(); !on && k.Panel != second {
					drop()
					if k.Panel != 0 {
						if r, _, _ := pHotkey.Call(0, 1, 0x4000, uintptr(k.Panel)); r != 0 {
							second = k.Panel
						} else {
							taken = true
						}
					}
				}
			}
			if h.Taken != nil {
				h.run(func() { h.Taken(taken) })
			}
		}
	}
}

func (h *HUD) windows(ready chan error) {
	runtime.LockOSThread()
	defer close(h.done)
	perMonitor()
	id, _, _ := pThreadID.Call()
	h.thread = uint32(id)
	defer func() {
		for _, l := range []*layer{h.chat, h.notice, h.won, h.vote} {
			l.close()
		}
		if h.write != nil {
			h.write.pen.sheet.Close()
		}
		if h.entry != nil {
			h.entry.Close()
		}
	}()
	if err := h.make(); err != nil {
		ready <- err
		return
	}
	var m typing.Message
	pPeek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0)
	ready <- nil
	for {
		if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		switch {
		case m.Hwnd == 0 && m.Message == wmDo:
			h.mu.Lock()
			l := h.do
			h.do = nil
			h.mu.Unlock()
			for _, f := range l {
				f()
			}
			h.draw()
		case m.Hwnd == h.chat.hwnd && m.Message == wmTimer:
			h.draw()
		default:
			if typing.Translate(&m) {
				pTranslate.Call(uintptr(unsafe.Pointer(&m)))
			}
			pDispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}

func (h *HUD) make() (err error) {
	for _, l := range []**layer{&h.chat, &h.notice, &h.won, &h.vote} {
		if *l, err = newLayer(h.Kind); err != nil {
			return err
		}
	}
	if h.entry, err = typing.NewEntry(); err != nil {
		return err
	}
	p, err := newPen(h.Kind)
	if err != nil {
		return err
	}
	h.write = &layer{hwnd: h.entry.Hwnd, pen: p}
	h.entry.Clipboard, h.entry.Alone = h.Clipboard, h.Always
	h.entry.Changed = func() { h.typed = time.Now(); h.draw() }
	h.entry.Closed = func() { h.blank(); h.draw() }
	h.entry.Refused = func() {
		if h.Refused != nil {
			h.Refused()
		}
	}
	h.entry.Sent = func(s string) {
		if h.Send != nil {
			h.Send(s)
		}
	}
	return nil
}

// blank empties the window of the box at once: it stays there, with the keyboard, until the key is let go.
func (h *HUD) blank() {
	h.write.key = ""
	if h.write.pen.sheet.Paint(1, 1, 1, func() {}) == nil {
		h.write.pen.sheet.Show(h.entry.Hwnd, h.write.x, h.write.y, 0)
	}
}

// where is a place of the screen; full says that everything can show there, and not only the achievements.
type where struct {
	x, y, w, h     int
	ok, full, side bool // side: the panel is open, at the right
}

// place is where the game is, or nowhere if the player is in another program.
func (h *HUD) place() (p where) {
	front, _, _ := pFront.Call()
	cover := h.Cover.Load()
	p.side = cover != 0
	exists, _, _ := pIsWindow.Call(h.Game)
	small, _, _ := pIconic.Call(h.Game)
	p.full = h.Game != 0 && exists != 0 && small == 0 && (h.Always || front == h.Game || front == h.entry.Hwnd || cover != 0 && front == cover)
	if h.Game != 0 && exists != 0 && small == 0 && (p.full || ours(front)) {
		var r [4]int32
		var o [2]int32
		pClient.Call(h.Game, uintptr(unsafe.Pointer(&r)))
		pToScreen.Call(h.Game, uintptr(unsafe.Pointer(&o)))
		p.x, p.y, p.w, p.h = int(o[0]), int(o[1]), int(r[2]), int(r[3])
		p.ok = p.w > 0 && p.h > 0
		return p
	}
	if h.Game == 0 && front != 0 { // to see how it looks, from the launcher
		p.x, p.y, p.w, p.h = Screen(front)
		p.ok = p.w > 0
	}
	return p
}

// ours tells whether a window is of this program.
func ours(h uintptr) bool {
	var pid uint32
	pOwner.Call(h, uintptr(unsafe.Pointer(&pid)))
	return pid == uint32(syscall.Getpid())
}

// Screen is the monitor where a window is.
func Screen(hwnd uintptr) (x, y, w, h int) {
	m, _, _ := pMonitor.Call(hwnd, 2) // the nearest
	i := struct {
		size          uint32
		monitor, work [4]int32
		flags         uint32
	}{size: 40}
	pMonitorInfo.Call(m, uintptr(unsafe.Pointer(&i)))
	r := i.monitor
	return int(r[0]), int(r[1]), int(r[2] - r[0]), int(r[3] - r[1])
}

// put draws a layer if key says it changed, and shows it at a place of the 1280x720 screen.
func (h *HUD) put(l *layer, at func(float64) int, down func(float64) int, scale, x, y, w, hh, alpha float64, key string, draw func()) {
	px, py := at(x), down(y)
	moved := px != l.x || py != l.y || alpha != l.alpha || !l.seen
	if key == l.key && !moved {
		return
	}
	from := time.Now()
	if key != l.key {
		l.pen.T = time.Since(h.began).Seconds()
		if l.pen.sheet.Paint(w, hh, scale, draw) != nil {
			l.key = ""
			return
		}
		h.Painted.Add(1)
	}
	if l.pen.sheet.Show(l.hwnd, px, py, alpha) != nil {
		return
	}
	if !l.seen {
		pShow.Call(l.hwnd, 4) // without taking the keyboard
		const top, noSize, noMove, noActivate = ^uintptr(0), 1, 2, 0x10
		pSetPos.Call(l.hwnd, top, 0, 0, 0, 0, noSize|noMove|noActivate)
	}
	l.key, l.x, l.y, l.alpha, l.seen = key, px, py, alpha, true
	h.Spent.Add(int64(time.Since(from)))
}

const (
	edge   = 16.0  // from the corner
	chatX  = 40.0  // of the chat at the left
	voteY  = 132.0 // under the achievement, there or not: the vote does not jump
	panelW = 480.0
)

// noticeY is the top of a notice: at the top of the screen, except where the game has the clock of the match.
func (h *HUD) noticeY() float64 {
	if h.Look.Match {
		return 108
	}
	return edge
}

// draw puts on the screen what should be there now. It draws again only what changed.
func (h *HUD) draw() {
	now := time.Now()
	at := h.place()
	if h.ask != nil && now.After(h.ask.Ends) {
		h.ask = nil
		h.watch()
	}
	var n *Notice
	var v *Won
	var na, va float64
	if at.ok && at.full {
		n, na = h.notices.step(now, noticeStays)
	}
	if was := h.wins.now; at.ok && !at.side {
		if v, va = h.wins.step(now, wonStays); v != nil && v != was && h.Won != nil {
			h.Won()
		}
	}
	writing := h.entry.Writing()
	l := h.feed.Seen(now, writing)
	if h.Look.Hidden && !writing || at.side && h.Look.Place == TopRight {
		l = nil
	}
	busy := idle
	switch {
	case n != nil || v != nil || h.ask != nil || writing:
		busy = moving
	case h.notices.busy() || h.wins.busy() || len(l) > 0:
		busy = still
	}
	for _, m := range l {
		if m.Alpha < 1 {
			busy = moving
		}
	}
	if !at.ok || !at.full {
		h.chat.hide()
		h.notice.hide()
		h.vote.hide()
	}
	if !at.ok {
		h.won.hide()
		h.tick(busy)
		return
	}
	scale, uw, uh := Fit(at.w, at.h)
	px := func(x float64) int { return at.x + int(math.Round(x*scale)) }
	py := func(y float64) int { return at.y + int(math.Round(y*scale)) }
	size := fmt.Sprint(at.w, "x", at.h, " ")
	frame := func(fps int64) string { return fmt.Sprint(now.Sub(h.began).Milliseconds() * fps / 1000) }

	if v != nil {
		if h.picOf != v {
			if h.pic != nil {
				h.won.pen.Forget(h.pic)
			}
			h.pic, h.picOf = nil, v
			if v.Pic != nil {
				h.pic = canvas.Drawing(v.Pic)
			}
		}
		h.put(h.won, px, py, scale, uw-wonW-edge, edge, wonW, wonH, va, size+fmt.Sprintf("%p", v), func() { h.won.pen.won(v, h.pic) })
	} else {
		h.won.hide()
	}
	if !at.full {
		h.tick(busy)
		return
	}
	corner := edge // where the right side is free
	if v != nil {
		corner = voteY
	}
	if h.ask != nil && !at.side {
		key := size + fmt.Sprint(h.ask.ID, h.ask.Over, h.ask.Mine, h.ask.Choices)
		if !h.ask.Over {
			key += frame(15)
		}
		h.put(h.vote, px, py, scale, uw-voteW-edge, voteY, voteW, voteH(h.ask), 1, key, func() { h.vote.pen.vote(h.ask, now) })
		corner = voteY + voteH(h.ask) + 12
	} else {
		h.vote.hide()
	}
	if n != nil {
		middle := uw / 2
		if at.side {
			middle = (uw - panelW) / 2
		}
		h.put(h.notice, px, py, scale, max(8, middle-noticeW/2), h.noticeY()-12*(1-canvas.Ease(na)), noticeW, noticeH, na, size+frame(30), func() { h.notice.pen.notice(n) })
	} else {
		h.notice.hide()
	}

	// the chat, whose letters may be larger
	k := h.Look.Size
	if k <= 0 {
		k = 1
	}
	if h.chat.pen.Scale == 0 {
		h.chat.pen.Scale = scale * k // it measures before it draws
	}
	rows := h.chat.pen.lay(l)
	tall, box := 0.0, 0.0
	if len(rows) > 0 {
		tall = chatH(rows) * k
	}
	if writing {
		box = (entryH + 7) * k
	}
	x, y := chatX, uh/2+63+chatPad-tall
	switch h.Look.Place {
	case TopLeft:
		y = edge + 8
	case TopRight:
		x, y = uw-chatW*k-edge, corner
	}
	if h.Look.Place != BottomLeft && writing && y+tall+box > uh {
		y = uh - tall - box
	}
	if len(rows) > 0 {
		h.put(h.chat, px, py, scale*k, x, y, chatW, chatH(rows), 1, size+fmt.Sprintf("%d %v %.2v", h.Look.Style, k, rows), func() { h.chat.pen.chat(rows, h.Look.Style) })
	} else {
		h.chat.hide()
	}
	if writing {
		caret := now.Sub(h.typed)%(1060*time.Millisecond) < 530*time.Millisecond
		text, before := h.entry.Text(), h.entry.Before()
		h.put(h.write, px, py, scale*k, x, y+tall+7*k, chatW, entryH, 1, size+fmt.Sprint(k, caret, len(before), text), func() { h.write.pen.entry(h.Look.To, before, text, h.Look.Help, caret) })
	} else {
		h.write.seen = false
	}
	h.tick(busy)
}

// How often to draw, in milliseconds. With something on the screen that does not move there is still the game to follow.
const (
	idle   = 0
	moving = 33
	still  = 200
)

// tick keeps the timer going only while there is something to show.
func (h *HUD) tick(each int) {
	if each == h.ticking {
		return
	}
	if h.ticking = each; each == idle {
		pKillTimer.Call(h.chat.hwnd, 1)
	} else {
		pTimer.Call(h.chat.hwnd, 1, uintptr(each), 0)
	}
}

// Photo is a copy of what each window shows and where it is, from the corner of the game. For tests.
type Photo struct {
	Name string
	Hwnd uintptr
	X, Y int
	Pic  *image.RGBA
}

func (h *HUD) Photos() []Photo {
	got := make(chan []Photo, 1)
	h.run(func() {
		h.draw()
		at := h.place()
		var out []Photo
		for _, p := range []struct {
			name string
			l    *layer
		}{{"chat", h.chat}, {"box", h.write}, {"notice", h.notice}, {"won", h.won}, {"vote", h.vote}} {
			if p.l.seen {
				out = append(out, Photo{p.name, p.l.hwnd, p.l.x - at.x, p.l.y - at.y, p.l.pen.sheet.Image()})
			}
		}
		got <- out
	})
	select {
	case l := <-got:
		return l
	case <-h.done:
		return nil
	}
}
