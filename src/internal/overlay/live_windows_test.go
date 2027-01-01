package overlay

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"renascido/internal/hub"
	"renascido/internal/hud"
	"renascido/internal/sfx"
	"renascido/internal/typing"
)

// stand is a window in the place of the game, and what the launcher would say.
type stand struct {
	mu     sync.Mutex
	hwnd   uintptr
	s      State
	f      Friends
	acts   []hub.Act
	played []sfx.ID
	copied string
}

func (g *stand) set(f func()) { g.mu.Lock(); f(); g.mu.Unlock() }

func (g *stand) window() {
	runtime.LockOSThread()
	pThreadDpi.Call(^uintptr(3))
	name := utf16("RENascidoStand")
	c := wndClass{WndProc: pDefWindowProc.Addr(), Background: 13, ClassName: name}
	c.Size = uint32(unsafe.Sizeof(c))
	pRegisterClass.Call(uintptr(unsafe.Pointer(&c)))
	const popup, visible = 0x80000000, 0x10000000
	h, _, _ := pCreateWindow.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), popup|visible, 0, 0, 1280, 720, 0, 0, 0, 0)
	g.set(func() { g.hwnd = h })
	var m typing.Message
	for {
		if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// photo puts together what is over the game now, on the picture of RENASCIDO_FUNDO.
func (o *Overlay) photo(t *testing.T, back image.Image, name string) {
	m := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	draw.Draw(m, m.Rect, image.NewUniform(color.RGBA{64, 72, 66, 255}), image.Point{}, draw.Src)
	if back != nil {
		draw.Draw(m, m.Rect, back, back.Bounds().Min, draw.Src)
	}
	var in struct{ X, Y int32 } // where the picture of the game begins in the screen
	user32.NewProc("ClientToScreen").Call(o.apart.game(), uintptr(unsafe.Pointer(&in)))
	from := image.Pt(int(in.X), int(in.Y))
	for _, p := range o.shown().Photos() {
		draw.Draw(m, p.Pic.Rect.Add(image.Pt(p.X, p.Y)), p.Pic, image.Point{}, draw.Over)
	}
	done := make(chan struct{})
	o.side.run(func() {
		if o.side.open.Load() {
			p := o.side.sheet.Image()
			draw.Draw(m, p.Rect.Add(image.Pt(o.side.at[0], o.side.at[1]).Sub(from)), p, image.Point{}, draw.Over)
		}
		close(done)
	})
	<-done
	if dir := os.Getenv("RENASCIDO_TELAS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, m)
		f.Close()
	}
}

// The whole overlay, over a window in the place of the game. It takes the keyboard and shows windows, so it only runs in
// a desktop that nobody sees: who starts it there says so with RENASCIDO_ESCONDIDO.
func TestLive(t *testing.T) {
	if os.Getenv("RENASCIDO_ESCONDIDO") == "" {
		t.Skip("only in a desktop that nobody sees")
	}
	runtime.LockOSThread()
	me, _, _ := kernel32.NewProc("GetCurrentThreadId").Call()
	desk, _, _ := user32.NewProc("GetThreadDesktop").Call(me)
	var name [64]uint16
	user32.NewProc("GetUserObjectInformationW").Call(desk, 2, uintptr(unsafe.Pointer(&name)), 128, 0)
	runtime.UnlockOSThread()
	if d := syscall.UTF16ToString(name[:]); d == "" || d == "Default" {
		t.Fatal("this desktop is the one of the person: ", d)
	}
	var back image.Image
	if f, err := os.Open(os.Getenv("RENASCIDO_FUNDO")); err == nil {
		back, _, _ = image.Decode(f)
		f.Close()
	}
	logo, _ := os.ReadFile("../panel/logo.png")
	if len(logo) == 0 {
		logo, _ = os.ReadFile(os.Getenv("RENASCIDO_LOGO"))
	}
	langs := []string{"pt", "en", "es"}
	if os.Getenv("RENASCIDO_JANELA") != "" {
		langs = langs[:1]
	}
	for _, lang := range langs {
		live(t, lang, back, logo)
	}
}

func live(t *testing.T, lang string, back image.Image, logo []byte) {
	g := &stand{s: base}
	g.s.Lang, g.s.InMatch = lang, true
	if class := os.Getenv("RENASCIDO_JANELA"); class != "" { // of the real game, that is already open there
		g.hwnd, _, _ = user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(utf16(class))), 0)
		if g.hwnd == 0 {
			t.Fatal("no game")
		}
	} else {
		go g.window()
	}
	for g.game() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	src := Source{Logo: logo,
		State: func() State { g.mu.Lock(); defer g.mu.Unlock(); return g.s },
		Do:    func(string, Match) string { return "" },
		Friends: func(ctx context.Context, mark uint64) Friends {
			for {
				g.mu.Lock()
				f := g.f
				g.mu.Unlock()
				if f.Mark != mark || ctx.Err() != nil {
					return f
				}
				time.Sleep(5 * time.Millisecond)
			}
		},
		Act:  func(a hub.Act) error { g.set(func() { g.acts = append(g.acts, a) }); return nil },
		Mute: func(string, bool) {},
		Bans: func() []hub.Ban { return nil },
		Next: func(Match, bool) error { return nil },
		Save: func(c Chat, quiet bool) error { g.set(func() { g.s.Chat, g.s.Quiet = c, quiet }); return nil },
	}
	o := start(src, seams{hidden: true, game: g.game, clipboard: func() string { return "3083E" }, copy: func(s string) bool { g.copied = s; return true },
		play: func(id sfx.ID, volume int) { g.set(func() { g.played = append(g.played, id) }) }})
	wait := func(what string, f func() bool) {
		t.Helper()
		for end := time.Now().Add(6 * time.Second); !f(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Errorf("%s: never: %s", lang, what)
				return
			}
		}
	}
	seen := func(name string) func() bool {
		return func() bool {
			u := o.shown()
			return u != nil && slices.ContainsFunc(u.Photos(), func(p hud.Photo) bool { return p.Name == name })
		}
	}
	unseen := func(name string) func() bool { return func() bool { return !seen(name)() } }
	n := 0
	photo := func(name string) {
		n++
		o.photo(t, back, "jogo-"+strconv.Itoa(n/10)+strconv.Itoa(n%10)+"-"+name+"-"+lang)
	}
	open := func() bool { return o.side.open.Load() }
	now := time.Now()
	fresh := func(f Friends, mark uint64) Friends { f.Mark, f.At = mark, time.Now(); return f }

	f := sample(hub.Host)
	talk := f.Events
	f.Events = nil
	g.set(func() { g.f = fresh(f, 1) })
	wait("the hud", func() bool { return o.shown() != nil })
	for i, style := range []string{"text", "highlight", "box"} {
		var ev []hub.Event
		for j, e := range talk[max(0, i*2):min(len(talk), i*2+5)] {
			e.ID = uint64(100*(i+1) + j)
			ev = append(ev, e)
		}
		g.set(func() {
			g.s.Chat.Style = style
			g.s.Quiet = true
			f.Events = append(f.Events, ev...)
			g.f = fresh(f, uint64(10+i))
		})
		wait("the chat", seen("chat"))
		time.Sleep(1300 * time.Millisecond)
		photo("chat-" + style)
	}
	if u := o.shown(); u != nil {
		u.Write()
		wait("the box", seen("box"))
		time.Sleep(200 * time.Millisecond)
		photo("escrevendo-vazio")
		var box uintptr
		for _, p := range u.Photos() {
			if p.Name == "box" {
				box = p.Hwnd
			}
		}
		for _, c := range "ação às 10h?" {
			pPostMessage.Call(box, wmChar, uintptr(c), 0)
		}
		time.Sleep(100 * time.Millisecond)
		photo("escrevendo")
		pPostMessage.Call(box, wmKeyDown, 0x0D, 1)
		pPostMessage.Call(box, 0x0101, 0x0D, 0xC0000001)
		wait("the message", func() bool {
			g.mu.Lock()
			defer g.mu.Unlock()
			return len(g.acts) == 1 && g.acts[0].Text == "ação às 10h?"
		})
		wait("the box to close", unseen("box"))
	}
	for _, place := range []string{"top_left", "top_right"} {
		g.set(func() { g.s.Chat.Place, g.s.Chat.Size, g.s.Chat.Seconds = place, 2, 0 })
		time.Sleep(1300 * time.Millisecond)
		photo("chat-" + place)
	}
	g.set(func() { g.s.Chat = base.Chat; g.s.Chat.Seconds = 0 })

	// every notice, one after another: the one that is on the screen goes away by itself, so the pictures are of a new hud each time
	v := withVote(f, false)
	g.set(func() { g.f = fresh(v, 20) })
	wait("the vote", seen("vote"))
	photo("votacao")
	o.shown().Win(hud.Won{Head: tr(lang, "Conquista desbloqueada"), Title: "Acaba com Eles", About: "Faça 10 abates em uma só partida.", N: 4, Of: 12, Pic: back})
	wait("the achievement", seen("won"))
	time.Sleep(400 * time.Millisecond)
	photo("conquista-e-votacao")
	r := withVote(f, true)
	g.set(func() { g.f = fresh(r, 21) })
	time.Sleep(300 * time.Millisecond)
	photo("resultado")
	o.toggle(false, false)
	wait("the panel", open)
	wait("the vote to wait behind the panel", unseen("vote"))
	photo("painel")
	post := func(vk uintptr) {
		pPostMessage.Call(o.side.hwnd, wmKeyDown, vk, 1)
		pPostMessage.Call(o.side.hwnd, 0x0101, vk, 0xC0000001)
	}
	post('E')
	post('E')
	wait("the chat tab", func() bool { return o.where() == tabChat })
	post(0x0D)
	pPostMessage.Call(o.side.hwnd, wmKeyDown, 'Q', 1) // with its letter, as the keyboard does
	wait("the Q in the box", func() bool { return o.where() == tabChat+" chat" })
	time.Sleep(200 * time.Millisecond)
	photo("painel-chat")
	post(0x1B)
	wait("Esc only stops the writing", func() bool { return open() && o.where() == tabChat })
	post(0x1B)
	wait("the panel to close", func() bool { return !open() })
	o.toggle(false, false)
	wait("the panel again", open)
	time.Sleep(200 * time.Millisecond)
	if os.Getenv("RENASCIDO_JANELA") != "" { // whoever opened the game ends it, with the panel open
		photo("painel-antes-de-cair")
		for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if ok, _, _ := pIsWindow.Call(g.game()); ok == 0 {
				t.Log("the game is gone")
				break
			} else if !open() {
				t.Error("the panel closed before the game")
				break
			}
		}
		fell := time.Now()
		wait("the panel to close by itself", func() bool { return !open() })
		t.Log("the panel closed after", time.Since(fell).Round(time.Millisecond))
	} else {
		pPostMessage.Call(g.game(), wmClose, 0, 0)
	}
	g.set(func() { g.hwnd, g.s.Game = 0, false })
	wait("the panel to close with the game", func() bool { return !open() })
	wait("nothing over nothing", func() bool { return unseen("chat")() && unseen("notice")() })
	if p := o.Problem(); p != "" {
		t.Error(p)
	}
	t.Logf("%s: %v, sounds %v, last picture of the panel %v", lang, time.Since(now).Round(time.Second), g.played, o.side.spent)
	o.shown().Stop()
}

func (g *stand) game() uintptr { g.mu.Lock(); defer g.mu.Unlock(); return g.hwnd }

// where is the tab of the panel, and the line being written.
func (o *Overlay) where() string {
	got := make(chan string, 1)
	o.side.run(func() {
		s := o.side.p.tab
		if w := o.side.p.writing; w != "" {
			s += " " + w
		}
		got <- s
	})
	return <-got
}

// Every notice of the server, all of one size, with no text of ours cut.
func TestNoticePictures(t *testing.T) {
	dir := os.Getenv("RENASCIDO_TELAS")
	for _, lang := range []string{"pt", "en", "es"} {
		s := State{Lang: lang, Game: true, Key: "F8", Pad: "sticks"}
		m, cut := hud.Notices(everyNotice(s))
		for _, c := range cut {
			t.Errorf("%s: cut: %q", lang, c)
		}
		if dir != "" {
			f, err := os.Create(filepath.Join(dir, "avisos-"+lang+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, m)
			f.Close()
		}
	}
}

func everyNotice(s State) (l []hud.Notice) {
	const long = "Nome Bem Comprido"
	f := sample(hub.Host)
	f.View.Members[1].Name = long
	for _, kind := range []string{hub.EvJoined, hub.EvLeft, hub.EvAllReady, hub.EvDropped, hub.EvBack, hub.EvCall, hub.EvRoom} {
		n := f
		n.Events = append(slices.Clone(f.Events), hub.Event{ID: 99, Kind: kind, From: "marcos", Name: long})
		h, _ := friendsNews(f, n, s, false)
		l = append(l, h.notices...)
	}
	m := sample(hub.Member)
	come, _ := friendsNews(Friends{}, m, s, false)
	l = append(l, come.notices...)
	n := f
	v := *f.View
	v.Asking = append(slices.Clone(v.Asking), hub.Asker{Profile: hub.Profile{Name: long}, ID: "new"})
	n.View = &v
	h, _ := friendsNews(f, n, s, false)
	l = append(l, h.notices...)
	v2 := *m.View
	v2.Members = slices.Clone(v2.Members)
	v2.Members[1].Link = &hub.Link{Ping: 180}
	n = m
	n.View = &v2
	h, _ = friendsNews(m, n, s, false)
	l = append(l, h.notices...)
	for _, a := range []Friends{{Answer: hub.Answer{State: hub.Out, Why: hub.WhyKicked, Reason: "linguagem"}}, {Answer: hub.Answer{State: hub.Out, Why: hub.WhyBanned}}, {Answer: hub.Answer{State: hub.Out, Why: hub.WhyClosed}}, {Lost: true}, {Heir: "Bia", Host: "Marcos"}} {
		h, _ = friendsNews(m, a, s, false)
		l = append(l, h.notices...)
	}
	was := State{Lang: s.Lang, Game: true, Server: true, Guests: []Guest{{long, ""}}}
	for _, w := range []string{"menu", "queue", "room", "left", "dropped"} {
		is := was
		is.Guests = []Guest{{long, w}}
		l = append(l, news(was, is)...)
	}
	gone := was
	gone.Server, gone.Guests = false, nil
	l = append(l, news(was, gone)...)
	l = append(l, news(State{}, s)...)
	s.HasPad = true
	l = append(l, news(State{}, s)...)
	t := func(k string) string { return tr(s.Lang, k) }
	return append(l, asks(s, hud.Notice{Tone: hud.Bad, Title: t("Não deu para digitar a senha"), Text: t("Digite você na caixa do jogo")}, t("Ver a senha")),
		hud.Notice{Tone: hud.Bad, Title: t("O painel não recebeu o teclado"), Text: t("Clique no jogo e tente de novo")}, hud.Notice{Tone: hud.Bad, Title: t("A caixa de escrever não recebeu o teclado"), Text: t("Clique no jogo e tente de novo")},
		hud.Notice{Tone: hud.Bad, Title: problem(s.Lang, &hub.Error{Code: hub.ErrMuted})}, hud.Notice{Tone: hud.Bad, Title: problem(s.Lang, &hub.Error{Code: hub.ErrNotHere})}, hud.Notice{Tone: hud.Bad, Title: problem(s.Lang, &hub.Error{Code: hub.ErrWait, Wait: 9})})
}
