package overlay

import (
	"bytes"
	"context"
	"image/png"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"renascido/internal/canvas"
	"renascido/internal/gamepad"
	"renascido/internal/hub"
	"renascido/internal/hud"
	"renascido/internal/logx"
	"renascido/internal/sfx"
	"renascido/internal/typing"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClass   = user32.NewProc("RegisterClassExW")
	pCreateWindow    = user32.NewProc("CreateWindowExW")
	pDefWindowProc   = user32.NewProc("DefWindowProcW")
	pGetMessage      = user32.NewProc("GetMessageW")
	pTranslate       = user32.NewProc("TranslateMessage")
	pDispatch        = user32.NewProc("DispatchMessageW")
	pPostMessage     = user32.NewProc("PostMessageW")
	pSetTimer        = user32.NewProc("SetTimer")
	pKillTimer       = user32.NewProc("KillTimer")
	pShowWindow      = user32.NewProc("ShowWindow")
	pSetWindowPos    = user32.NewProc("SetWindowPos")
	pGetForeground   = user32.NewProc("GetForegroundWindow")
	pSetForeground   = user32.NewProc("SetForegroundWindow")
	pMapKey          = user32.NewProc("MapVirtualKeyW")
	pIsWindow        = user32.NewProc("IsWindow")
	pThreadDpi       = user32.NewProc("SetThreadDpiAwarenessContext")
	pLoadCursor      = user32.NewProc("LoadCursorW")
	pClientRect      = user32.NewProc("GetClientRect")
	pToScreen        = user32.NewProc("ClientToScreen")
	pOpenClipboard   = user32.NewProc("OpenClipboard")
	pCloseClipboard  = user32.NewProc("CloseClipboard")
	pEmptyClipboard  = user32.NewProc("EmptyClipboard")
	pSetClipboard    = user32.NewProc("SetClipboardData")
	pEnumWindows     = user32.NewProc("EnumWindows")
	pIsIconic        = user32.NewProc("IsIconic")
	pGetWindowThread = user32.NewProc("GetWindowThreadProcessId")
	pIsWindowVisible = user32.NewProc("IsWindowVisible")
	pGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc     = kernel32.NewProc("GlobalAlloc")
	pGlobalLock      = kernel32.NewProc("GlobalLock")
	pGlobalUnlock    = kernel32.NewProc("GlobalUnlock")
	pGlobalFree      = kernel32.NewProc("GlobalFree")
	pMoveMemory      = kernel32.NewProc("RtlMoveMemory")
)

// Overlay is the running overlay: the panel (side) and what shows by itself (hud), each in a thread of its own, and
// what follows the game and the launcher.
type Overlay struct {
	src     Source
	problem atomic.Value // string
	side    *side
	jobs    chan func()   // what is asked of the launcher, one at a time
	again   chan struct{} // look at the launcher now
	apart   seams

	mu     sync.Mutex
	last   State
	f      Friends
	hud    *hud.HUD // nil until the first game, or the first achievement
	keys   hud.Keys // as they were given to it
	look   hud.Look
	ballot *hud.Vote

	typing   atomic.Bool // a password is being typed
	skipping atomic.Bool // pressing the key that skips the game's opening logos
	hasPad   atomic.Bool
	padPS    atomic.Int32
}

// seams are what a test changes.
type seams struct {
	hidden    bool // a desktop that nobody sees, where no window can be in front
	clipboard func() string
	copy      func(string) bool
	game      func() uintptr
	play      func(id sfx.ID, volume int)
}

// Start opens the (hidden) windows and begins to follow the game.
func Start(src Source) *Overlay { return start(src, seams{}) }

func start(src Source, a seams) *Overlay {
	o := &Overlay{src: src, jobs: make(chan func(), 64), again: make(chan struct{}, 1), apart: a}
	o.problem.Store("")
	if o.apart.game == nil {
		o.apart.game = findGameWindow
	}
	if o.apart.play == nil {
		o.apart.play = sfx.Play
	}
	s := &side{alone: a.hidden, game: o.apart.game, paste: o.copied, play: o.apart.play}
	s.up = s.letGo
	s.logo, _ = png.Decode(bytes.NewReader(src.Logo))
	s.cover = func(h uintptr) {
		if u := o.shown(); u != nil {
			u.Cover.Store(h)
			u.Redraw()
		}
	}
	s.broken = func(err error) {
		logx.Log("overlay", "the panel could not be drawn: %v", err)
		o.problem.Store(noWindow)
	}
	s.padOnly = func() { logx.Log("overlay", "the panel has no keyboard: it is used with the controller") }
	s.refused = func() { o.noKeyboard("O painel não recebeu o teclado") }
	s.p = &panel{src: src, work: o.work, typed: o.typePassword, copy: o.copyText, close: func(back bool) {
		if back {
			s.leave()
		} else {
			s.hide(false)
		}
	}}
	o.side = s
	if err := s.start(); err != nil {
		o.problem.Store(noWindow)
		return o
	}
	go func() {
		for f := range o.jobs {
			f()
		}
	}()
	go o.watch()
	go o.watchPad()
	go o.watchIntro()
	if src.Friends != nil {
		go o.watchFriends()
	}
	return o
}

const noWindow = "O Windows não deixou criar a janela por cima do jogo."

// Show opens the panel without the key, for the launcher's "try it" button.
func (o *Overlay) Show() bool {
	if o.side.hwnd == 0 {
		return false
	}
	o.toggle(false, true)
	return true
}

// ShowWon shows an achievement over the game, after the ones that are still waiting.
func (o *Overlay) ShowWon(w Won) bool {
	if o == nil || o.side.hwnd == 0 {
		return false
	}
	u := o.over()
	if u == nil {
		return false
	}
	u.Win(hud.Won{Head: tr(w.Lang, "Conquista desbloqueada"), Title: w.Title, About: w.About, N: w.N, Of: w.Of, Pic: w.Pic})
	return true
}

// Problem is why the key does not work, "" when all is well.
func (o *Overlay) Problem() string { return o.problem.Load().(string) }

func (o *Overlay) state() State {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.last
}

func (o *Overlay) shown() *hud.HUD {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.hud
}

// over is the hud, made now if there is none. nil = Windows refused.
func (o *Overlay) over() *hud.HUD {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.hud != nil {
		return o.hud
	}
	u, err := hud.Start(hud.Config{Always: o.apart.hidden, Clipboard: o.apart.clipboard, Pressed: o.pressed, Won: o.chime,
		Send: func(text string) {
			o.play(sfx.Select)
			o.act(hub.Act{Do: hub.Say, Text: text})
		},
		Vote:    o.vote,
		Refused: func() { o.noKeyboard("A caixa de escrever não recebeu o teclado") },
		Taken: func(taken bool) {
			p := ""
			if k := o.state().Key; taken {
				p = "A tecla " + k + " já está em uso por outro programa. Escolha outra em Opções, Sistema."
			}
			o.problem.Store(p)
		}})
	if err != nil {
		logx.Log("overlay", "nothing can be shown over the game: %v", err)
		o.problem.Store(noWindow)
		return nil
	}
	o.hud = u
	return u
}

// ---- following the launcher

// work runs something of the launcher away from the windows, and what it returns in the thread of the panel.
func (o *Overlay) work(f func() func()) {
	o.jobs <- func() {
		done := f()
		o.follow(false) // what the player just did needs no notice
		o.side.run(done)
	}
}

// act does something on the server for a key pressed over the game, and tells only if it did not work.
func (o *Overlay) act(a hub.Act) {
	if o.src.Act == nil {
		return
	}
	select {
	case o.jobs <- func() {
		if m := problem(o.state().Lang, o.src.Act(a)); m != "" {
			o.play(sfx.Error)
			o.tell(true, hud.Notice{Tone: hud.Bad, Title: m})
		}
	}:
	default: // the launcher is stuck: the windows must not be too
	}
}

func (o *Overlay) vote(i int) {
	o.mu.Lock()
	v := o.ballot
	o.mu.Unlock()
	if v != nil {
		o.play(sfx.Select)
		o.act(hub.Act{Do: hub.Choose, Vote: v.ID, Choice: i})
	}
}

// tell shows notices over the game; always = even if the player wants none, because it answers something they did.
func (o *Overlay) tell(always bool, l ...hud.Notice) {
	u := o.shown()
	if u == nil || !always && o.state().Quiet {
		return
	}
	for _, n := range l {
		u.Tell(n)
	}
}

func (o *Overlay) noKeyboard(title string) {
	lang := o.state().Lang
	o.play(sfx.Error)
	o.tell(true, hud.Notice{Tone: hud.Bad, Title: tr(lang, title), Text: tr(lang, "Clique no jogo e tente de novo")})
}

// play begins a sound as loud as the player wants them.
func (o *Overlay) play(id sfx.ID) { o.apart.play(id, 100-o.state().SoundCut) }

// watch looks at the launcher's state once a second.
func (o *Overlay) watch() {
	o.follow(false)
	for {
		select {
		case <-time.After(time.Second):
		case <-o.again:
		}
		o.follow(true)
	}
}

// follow takes the state of the launcher to everything that shows it. told = what changed is worth a notice.
func (o *Overlay) follow(told bool) {
	now := o.src.State()
	if told && o.state().Server && !now.Server { // a restart is off for a moment: that is not news
		time.Sleep(2 * time.Second)
		now = o.src.State()
	}
	now.HasPad, now.PadPS = o.hasPad.Load(), int(o.padPS.Load())
	game := uintptr(0)
	if now.Game {
		game = o.apart.game()
	}
	var u *hud.HUD
	if game != 0 {
		u = o.over()
	} else {
		u = o.shown()
	}
	o.mu.Lock()
	old, f := o.last, o.f
	o.last = now
	k, l := shortcuts(now, f), now.Chat.look(now)
	newKeys, newLook := !reflect.DeepEqual(k, o.keys), l != o.look
	if u != nil {
		o.keys, o.look = k, l
	}
	o.mu.Unlock()
	if u != nil {
		if u.SetGame(game); newKeys {
			u.SetKeys(k)
		}
		if newLook {
			u.SetLook(l)
		}
		if off(now) {
			u.Ask(nil)
			u.Forget()
		}
	}
	if told && !old.Game && now.Game {
		go o.greet()
	}
	if told && f.View == nil {
		if id, ok := newsSound(old, now); ok {
			o.play(id)
		}
	}
	if told && f.View == nil { // the server of friends tells its own news, and better
		o.tell(false, news(old, now)...)
	} else if told {
		now.Guests, now.Requests, now.Room = nil, nil, ""
		o.tell(false, news(old, now)...)
	}
	o.side.run(func() { o.side.p.look(o.views()) })
}

// greetAfter is counted from when the window of the game appears. It is black for some 5 s, and more on a slow PC; the logos
// and the title take longer than this.
const greetAfter = 10 * time.Second

// greet waits for the game to have something on the screen. Before that nobody looks at it.
func (o *Overlay) greet() {
	game := findGameWindow()
	for end := time.Now().Add(introWait); game == 0; game = findGameWindow() {
		if !o.state().Game || time.Now().After(end) {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	time.Sleep(greetAfter)
	if findGameWindow() != game { // it was closed: if it opened again, that one has its own greeting
		return
	}
	o.tell(false, greeting(o.state())...)
}

func (o *Overlay) views() (State, Friends) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.last, o.f
}

// watchFriends follows the server of friends as it changes.
func (o *Overlay) watchFriends() {
	slowNow, was := false, Friends{}
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		now := o.src.Friends(ctx, was.Mark)
		cancel()
		if now.Mark == was.Mark {
			time.Sleep(50 * time.Millisecond) // it gave up waiting
			continue
		}
		s := o.state()
		var h heard
		h, slowNow = friendsNews(was, now, s, slowNow)
		o.mu.Lock()
		o.f = now
		o.ballot = now.ballot(o.ballot, s.Lang, time.Now())
		v := o.ballot
		o.mu.Unlock()
		if u := o.shown(); u != nil && !off(s) {
			if h.fresh {
				u.Forget()
			}
			for _, l := range h.lines {
				u.Say(l)
			}
			u.Ask(v)
		}
		o.tell(false, h.notices...)
		if s.Game {
			if id, ok := h.sound(s.Chat.Sound && !off(s)); ok {
				o.play(id)
			}
		}
		was = now
		o.side.run(func() { o.side.p.look(o.views()) })
		select { // the keys may be others now
		case o.again <- struct{}{}:
		default:
		}
	}
}

// ---- the keys

// pressed is a shortcut, in the thread of the hud.
func (o *Overlay) pressed(vk uint32) {
	if vk == typing.Ctrl|vkV {
		if !o.typing.Load() {
			go func() { o.typePassword(toType(o.state(), o.copied())) }()
		}
		return
	}
	if !o.playing() {
		return // the second way of catching the key works in any program
	}
	o.toggle(false, false)
}

// toggle opens the panel, or closes it. open = it never closes.
func (o *Overlay) toggle(pad, open bool) {
	o.side.run(func() {
		if o.side.open.Load() {
			if !open {
				o.side.p.cue(sfx.Back)
				o.side.leave()
			}
			return
		}
		o.side.p.byPad = pad
		o.side.show(o.views())
	})
}

// playing reports whether the player is in the game. Any window of it counts: it may have more than one.
func (o *Overlay) playing() bool {
	front, _, _ := pGetForeground.Call()
	if o.apart.hidden || front == o.apart.game() {
		return true
	}
	var pid uint32
	pGetWindowThread.Call(front, uintptr(unsafe.Pointer(&pid)))
	return front != 0 && gamePIDs()[pid]
}

// watchPad follows the controller while the game is open.
func (o *Overlay) watchPad() {
	var in gamepad.Reader
	var p padWatch
	for ; ; time.Sleep(20 * time.Millisecond) {
		s, open := o.state(), o.side.open.Load()
		if !open && (!s.Game || Chords[s.Pad] == 0) {
			o.hasPad.Store(false)
			gamepad.SetBusy(false)
			time.Sleep(500 * time.Millisecond)
			continue
		}
		now := time.Now()
		st, ok := in.Read(now)
		o.hasPad.Store(ok)
		o.padPS.Store(int32(st.PS))
		gamepad.SetBusy(open || gamepad.Busy() && st.Buttons != 0) // what closed the panel is not for the game either
		switch k := p.step(st, s.Pad, open, now); {
		case k == padToggle:
			mine := open || o.playing()
			logx.Log("overlay", "%s on the controller: panel open %v, player in the game %v", canvas.Plain(chordName(s.Pad, st.PS)), open, mine)
			if !mine {
				continue
			}
			o.side.run(func() { o.side.p.ps = st.PS })
			o.toggle(true, false)
		case k != 0:
			o.side.run(func() { o.side.p.ps = st.PS; o.side.padKey(k) })
		}
	}
}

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

const unicodeText = 13

func (o *Overlay) copyText(t string) bool {
	if o.apart.copy != nil {
		return o.apart.copy(t)
	}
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
