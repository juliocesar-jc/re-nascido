package launcher

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"renascido/internal/achievements"
	"renascido/internal/art"
	"renascido/internal/sfx"
)

const (
	keyUp = iota + 1
	keyDown
	keyLeft
	keyRight
	keyOK
	keyBack
	keyPrev
	keyNext
	keyExtra
	keyCopy
)

const (
	pointArrow = iota
	pointHand
	pointText
)

// hit is a place that answers to the mouse. The list is made again on every frame.
type hit struct {
	r       rectf
	pointer int
	hover   func()
	click   func()
	drag    func(x float64)
}

type dialog struct {
	text    string
	labels  []string
	acts    []func()
	sel     int
	since   float64
	waiting bool // no buttons: something is being done
	dots    bool // waits for someone, with a way to give up
	id      string
}

type readLine struct{ mark, name, text string }

// ui is what is on the screen. It lives on the window's thread; goroutines leave functions in inbox.
type ui struct {
	h     Host
	w     *window
	c     *canvas
	pad   pad
	play  func(sfx.ID, int) // nil = silent
	next  sfx.ID            // the sound asked for in this frame, plus one
	heard *dialog           // the box already sounded
	inbox chan func()
	quit  bool

	start          time.Time
	t, dt          float64
	lang           string
	st             status
	known          bool // the first status came
	set            prefs
	saveAt         float64      // when to save what was changed, 0 = nothing to save
	wrote          atomic.Int32 // goes up when a save begins and when it ends
	saving         bool
	busy           bool
	usingPad       bool
	psPad          int         // 4 or 5 while the controller in use is one of PlayStation
	ticked         float64     // when the cursor was last heard
	explainPending bool        // a failure explanation is waiting for dialogs/edits/fades to clear
	quitPending    bool        // the player asked to close while a long action was running
	padAt          [2]float64  // where the mouse was when the controller was last used
	ownLevel       *ownNumbers // the player's own difficulty, while another one is in use
	fineBow        bool        // its settings on show are those of the creatures
	friend         friend      // the one whose page is open

	mx, my  float64
	moved   bool
	hits    []hit
	drag    func(float64)
	pointer int
	under   bool // drawing below a dialog: nothing there answers to the mouse

	page   string // "" = the title, "options", "read" or one of pageTitles
	sel    map[string]int
	menuAt float64 // when the menu changed
	selAt  float64 // when another item was chosen
	tab    int
	tabAt  float64
	behind string // the page Options was opened from
	scroll float64
	reveal bool // scroll to the chosen row
	box    *dialog
	notice string
	noteAt float64
	back   string
	lines  []readLine
	head   string

	leave  float64 // when the page began to fade out, 0 = it is not
	after  func()
	pageAt float64

	edit    string // the row being written in
	buf     []rune
	hostIP  string
	askAt   int                  // of the two answers to a request
	looking atomic.Bool          // the page with the servers is open
	offered bool                 // the new version was already offered
	won     []achievements.State // as they are now
	wish    map[string]bool      // the ones to change, not asked for yet

	fw struct{ Rules, Wide int }

	scene    string
	sceneAt  float64
	scenes   map[string]*picture
	asked    map[string]bool
	sceneDir string

	logo, stroke, scratchV, scratchH, strip *picture
	side, foot, glow, focus, section, grain *picture
	rise, shine                             *picture

	serif, worn, sans, tech string
}

func newUI(h Host, w *window) *ui {
	u := &ui{h: h, w: w, c: w.c, inbox: make(chan func(), 64), start: time.Now(), sel: map[string]int{},
		scenes: map[string]*picture{}, asked: map[string]bool{}, scene: art.Heroes, mx: -1, my: -1, lang: systemLanguage(), pageAt: .15}
	u.serif, u.worn = u.c.family(menuFont, "Cambria"), u.c.family(wornFont, "Cambria")
	u.tech, u.sans = u.c.family(titleFont, "Bahnschrift"), u.c.family(bodyFont, "Segoe UI")
	if m, err := png.Decode(bytes.NewReader(h.Logo)); err == nil {
		b := m.Bounds()
		rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Bounds(), m, b.Min, draw.Src)
		o := art.New(b.Dx(), b.Dy())
		for i := 0; i < len(o.Pix); i += 4 {
			o.Pix[i], o.Pix[i+1], o.Pix[i+2], o.Pix[i+3] = rgba.Pix[i+2], rgba.Pix[i+1], rgba.Pix[i], rgba.Pix[i+3]
		}
		u.logo = newPicture(o.Half())
	}
	u.stroke = newPicture(art.Stroke(760, 88, [3]float64{.012, .012, .015}, 1, 11))
	u.strip = newPicture(art.Stroke(760, 110, [3]float64{.93, .93, .91}, .35, 4))
	u.scratchV, u.scratchH = newPicture(art.Rail(92, 1360, 3)), newPicture(art.Dashes(1000, 44, 8))
	u.rise, u.shine = newPicture(art.Rise(236, 34, false)), newPicture(art.Rise(236, 2, true))
	u.side, u.foot = newPicture(art.Ramp(false)), newPicture(art.Ramp(true))
	u.glow, u.focus = newPicture(art.Glow(128)), newPicture(art.Focus(1196, 90, 2))
	u.section, u.grain = newPicture(art.Section(543, 53, 2)), newPicture(art.Grain(256))
	u.play = func(id sfx.ID, volume int) {
		if !u.gameOpen() || w.inFront() { // the game has its own sounds
			sfx.Play(id, volume)
		}
	}
	go u.watch()
	return u
}

func (u *ui) post(f func()) {
	u.inbox <- f
	u.w.wake()
}

// watch asks for the status every second.
func (u *ui) watch() {
	for {
		var st status
		before := u.wrote.Load()
		if decode(u.h.Do("status", map[string]any{"looking": u.looking.Load()}), &st) == nil {
			u.post(func() { u.steady(func() { u.takeAsked(st, before) }) })
		}
		time.Sleep(time.Second)
	}
}

// takeAsked is take for a status asked for when u.wrote was before. If something was saved since, its settings are the
// old ones: they would undo on the screen what the player has just chosen, and the next change would save that.
func (u *ui) takeAsked(st status, before int32) {
	if before != u.wrote.Load() {
		st.Settings = u.set
	}
	u.take(st)
}

func (u *ui) take(st status) {
	before := u.st
	was, launching := before.Joined, before.Launching
	u.st = st
	if u.saveAt == 0 && !u.saving {
		if st.Settings.OwnBot != nil {
			u.ownLevel = nil // the panel keeps it, and it may have changed there
		}
		if u.edit == "" {
			u.set = st.Settings
		} else { // a name is being written: the rest may have been changed over the game meanwhile
			n := st.Settings
			u.set.Bot, u.set.OwnLevel, u.set.OwnBot, u.set.Bots, u.set.Stage, u.set.MatchMin, u.set.FriendBots = n.Bot, n.OwnLevel, n.OwnBot, n.Bots, n.Stage, n.MatchMin, n.FriendBots
		}
	}
	if !u.known && !st.Prepared {
		u.page, u.pageAt, u.tabAt = "setup", u.t, u.t
	}
	if u.known {
		u.news(before, st)
	} else {
		u.cue(sfx.Intro)
	}
	u.known = true
	u.follow(was)
	u.offer()
	u.tryExplain()
	if st.Launching != launching {
		if st.Launching == "failed" || st.Launching == "closed" {
			u.explainPending = true
		} else if st.Launching == "opening" {
			u.explainPending = false
		}
	}
	if u.set.Lang != "" {
		u.lang = u.set.Lang
	}
	if g := st.Setup.Game; g != u.sceneDir { // another copy of the game: look for the pictures there
		u.sceneDir, u.asked = g, map[string]bool{}
		sounds, _ := sfx.FromGame(g) // the menu sounds of this copy; ours where it has none
		sfx.Use(sounds)
	}
}

func (u *ui) gameOpen() bool { return u.st.Game }

func (u *ui) tick() {
	t := time.Since(u.start).Seconds()
	u.dt, u.t = min(t-u.t, .1), t
	for more := true; more; {
		select {
		case f := <-u.inbox:
			f()
		default:
			more = false
		}
	}
	defer u.sounds()
	u.looking.Store(u.page == "join" || u.page == "friends" || u.page == "friend")
	if u.saveAt > 0 && u.t > u.saveAt && !u.busy && !u.saving {
		u.save()
	}
	if u.leave > 0 && u.t-u.leave > .16 {
		f := u.after
		u.leave, u.after, u.pageAt = 0, nil, u.t
		f()
	}
	if u.quitPending && !u.busy {
		u.quitPending = false
		u.askQuit()
		return
	}
	u.tryExplain()
}

// changed keeps what the player changed, a moment after the last change.
func (u *ui) changed() { u.saveAt = u.t + .35 }

func (u *ui) save() {
	u.saveAt, u.saving = 0, true
	u.wrote.Add(1)
	body := u.set.body()
	go func() {
		r := u.h.Do("save", body)
		u.post(func() {
			u.saving = false
			u.wrote.Add(1)
			if e, _ := r["error"].(string); e != "" {
				u.set = u.st.Settings
				u.tell(u.backend(e))
			}
		})
	}()
}

// do runs an action, showing what is being waited for, and then its answer.
func (u *ui) do(action string, body map[string]any, wait string, then func(map[string]any)) {
	if u.busy {
		return
	}
	u.busy = true // keep saveAt: a change made just before an action is saved after it finishes
	u.wrote.Add(1)
	if wait == "" {
		wait = u.tr("wait")
	}
	u.box = &dialog{text: wait, waiting: true, since: u.t}
	go func() {
		r := u.h.Do(action, body)
		var st status
		fresh := decode(u.h.Do("status", nil), &st) == nil
		u.post(func() {
			u.busy, u.box = false, nil
			u.wrote.Add(1)
			if fresh {
				u.steady(func() { u.take(st) })
			}
			if then != nil {
				then(r)
			} else {
				u.answer(r)
			}
		})
	}()
}

func (u *ui) answer(r map[string]any) bool {
	if e, _ := r["error"].(string); e != "" {
		u.cue(sfx.Error)
		u.tell(u.backend(e))
		return false
	}
	m, _ := r["msg"].(string)
	if strings.Contains(m, "não ligou") || strings.Contains(m, "não abriu") || strings.Contains(m, "não foram liberados") {
		u.cue(sfx.Error)
		u.tell(u.backend(m))
		return false
	}
	u.note(u.backend(m))
	return true
}

func (u *ui) note(s string) { u.notice, u.noteAt = s, u.t }

func (u *ui) tell(s string) {
	u.box = &dialog{text: s, labels: []string{"OK"}, acts: []func(){nil}, since: u.t}
}

func (u *ui) ask(s string, yes func()) {
	u.box = &dialog{text: s, labels: []string{u.tr("yes"), u.tr("no")}, acts: []func(){yes, nil}, sel: 1, since: u.t}
}

// choose closes the dialog with one of its buttons.
func (u *ui) choose(i int) {
	d := u.box
	if d == nil || d.waiting {
		return
	}
	u.box = nil
	if i > 0 && i == len(d.labels)-1 { // no, later, back
		u.cue(sfx.Back)
	} else {
		u.cue(sfx.Select)
	}
	if d.acts[i] != nil {
		d.acts[i]()
	}
}

// goTo fades out, changes the page and fades in.
func (u *ui) goTo(f func()) {
	if u.leave == 0 {
		u.leave, u.after = u.t, f
	}
}

func (u *ui) flushSave() {
	if u.saveAt > 0 { // what was just changed
		u.saveAt = 0
		u.h.Do("save", u.set.body())
	}
}

func (u *ui) askQuit() {
	leave := func() {
		u.flushSave()
		if !u.st.Server {
			u.w.quit = true
			return
		}
		u.do("stop", nil, "", func(map[string]any) { u.w.quit = true })
	}
	switch {
	case u.busy:
		u.quitPending = true
		u.note(u.tr("wait_quit"))
	case u.st.Online && anyoneHere(u.st.Guests):
		u.ask(u.tr("confirm_quit_friends"), leave)
	case u.st.Server && u.st.Game:
		u.ask(u.tr("confirm_quit"), leave)
	default:
		leave()
	}
}

// ---- input

func (u *ui) keyDown(vk int, ctrl bool) {
	u.usingPad = false
	if u.edit != "" {
		u.editKey(vk, ctrl)
		return
	}
	k := map[int]int{0x26: keyUp, 0x28: keyDown, 0x25: keyLeft, 0x27: keyRight, 0x0D: keyOK, 0x20: keyOK, 0x1B: keyBack, 0x08: keyBack,
		'Q': keyPrev, 0x21: keyPrev, 'E': keyNext, 0x22: keyNext, 'W': keyUp, 'S': keyDown, 'A': keyLeft, 'D': keyRight, 'R': keyExtra, 'C': keyCopy}[vk]
	if k != 0 {
		u.key(k)
	}
}

func (u *ui) key(k int) {
	if d := u.box; d != nil {
		if d.waiting {
			return
		}
		switch k {
		case keyUp, keyLeft:
			u.cue(sfx.Move)
			d.sel = (d.sel + len(d.labels) - 1) % len(d.labels)
		case keyDown, keyRight:
			u.cue(sfx.Move)
			d.sel = (d.sel + 1) % len(d.labels)
		case keyOK:
			u.choose(d.sel)
		case keyBack:
			u.choose(len(d.labels) - 1)
		}
		return
	}
	if u.leave > 0 {
		return
	}
	if u.edit != "" { // from a controller
		if k == keyOK {
			u.endEdit(true)
		} else if k == keyBack {
			u.endEdit(false)
		}
		return
	}
	if k == keyExtra && u.st.RestartNeeded && u.st.Server {
		u.restart()
		return
	}
	if k == keyCopy && u.st.Room != "" {
		u.copyRoom()
		return
	}
	switch u.page {
	case "":
		u.titleKey(k)
	case "read":
		switch k {
		case keyUp:
			u.scroll -= 60
		case keyDown:
			u.scroll += 60
		case keyOK, keyBack:
			u.cue(sfx.Back)
			u.goTo(func() { u.page, u.scroll, u.reveal = u.back, 0, true })
		}
	default:
		u.rowKey(k)
	}
}

func (u *ui) mouseMove(x, y float64) {
	if x == u.mx && y == u.my {
		return
	}
	if x < 0 { // it left the window, or something came between them
		u.mx, u.my = x, y
		return
	}
	if u.mx < 0 && u.usingPad { // the first word about where it is
		u.padAt = [2]float64{x, y}
	}
	if math.Hypot(x-u.padAt[0], y-u.padAt[1]) > 4 { // more than the shake of a table
		u.usingPad = false
	} else if u.usingPad {
		u.mx, u.my = x, y
		return
	}
	u.mx, u.my, u.moved = x, y, true
	if u.drag != nil {
		u.drag(x)
	}
}

func (u *ui) mouseDown(x, y float64) {
	u.usingPad = false
	if u.leave > 0 {
		return
	}
	for i := len(u.hits) - 1; i >= 0; i-- {
		if h := u.hits[i]; h.r.has(x, y) {
			if h.drag != nil {
				u.drag = h.drag
				h.drag(x)
			}
			if h.click != nil {
				h.click()
			}
			return
		}
	}
	if u.edit != "" {
		u.endEdit(true)
	}
}

func (u *ui) mouseUp() { u.drag = nil }

func (u *ui) wheel(n float64) {
	u.usingPad = false
	if u.box == nil && u.page != "" {
		u.scroll -= n * 68
		u.reveal = false
	}
}

func (u *ui) onFrameButton(x, y float64) bool { return x > u.c.W-3*46 }

// touch adds a place that answers to the mouse.
func (u *ui) touch(h hit) {
	if !u.under {
		u.hits = append(u.hits, h)
	}
}

func (u *ui) over(r rectf) bool { return !u.under && r.has(u.mx, u.my) }

// ---- drawing

// font is one of the four kinds of letter. The game does not use heavy ones: strong is just a little thicker.
func (u *ui) font(kind string, size float64, strong bool) face {
	w := 400
	if strong {
		w = 500
	}
	switch kind {
	case "serif":
		return face{family: u.serif, weight: 400, stretch: 5, size: size}
	case "worn":
		return face{family: u.worn, weight: 400, stretch: 5, size: size, space: size * .16}
	case "tech":
		return face{family: u.tech, weight: w, stretch: 4, size: size}
	}
	return face{family: u.sans, weight: w, stretch: 5, size: size}
}

func (u *ui) draw() {
	c := u.c
	u.hits = u.hits[:0]
	u.under = u.box != nil
	fade := ease((u.t - u.pageAt) / .35)
	if u.leave > 0 {
		fade = 1 - (u.t-u.leave)/.16
	}
	c.fade = max(0, min(1, fade))
	switch u.page {
	case "":
		u.drawTitle()
	case "read":
		u.drawRead()
	default:
		u.drawOptions()
	}
	c.fade = 1
	if u.box != nil {
		u.under = false
		u.drawBox()
	}
	u.drawFrame()

	// what the mouse is on, now that everything has its place
	u.pointer = pointArrow
	for i := len(u.hits) - 1; i >= 0; i-- {
		if h := u.hits[i]; h.r.has(u.mx, u.my) {
			u.pointer = h.pointer
			if u.moved && h.hover != nil && u.drag == nil {
				h.hover()
			}
			break
		}
	}
	u.moved = false
}

// drawFrame is the window's own buttons.
func (u *ui) drawFrame() {
	c := u.c
	near := u.my >= 0 && u.my < 90 && u.mx > c.W-260
	if u.w.full && !near {
		return
	}
	for i, act := range []func(){u.askQuit, u.w.toggleMax, u.w.minimize} {
		r := box(c.W-46*float64(i+1), 0, 46, captionHeight-4)
		k := grey(.55)
		if r.has(u.mx, u.my) {
			k = grey(1)
			bg := grey(1).alpha(.12)
			if i == 0 {
				bg = colour{.62, .07, .1, 1}
			}
			c.fill(r, bg)
		}
		x, y := float64(r.L)+23, float64(r.B)/2
		switch i {
		case 0:
			c.line(x-5, y-5, x+5, y+5, k, 1.1)
			c.line(x-5, y+5, x+5, y-5, k, 1.1)
		case 1:
			c.outline(box(x-4.5, y-4.5, 9, 9), k, 1.1)
		case 2:
			c.line(x-5, y, x+5, y, k, 1.1)
		}
		u.hits = append(u.hits, hit{r: r, click: act})
	}
}

// want asks for a scene of the game, read in the background.
func (u *ui) want(name string) *picture {
	if u.sceneDir != "" && !u.asked[name] {
		u.asked[name] = true
		dir, keep := u.sceneDir, .38
		small := strings.HasSuffix(name, "+")
		if small {
			keep = .75
		}
		go func() {
			b, err := art.Scene(dir, strings.TrimSuffix(name, "+"), keep)
			if err != nil {
				return
			}
			if small {
				b = b.Half()
			}
			u.post(func() {
				u.c.forget(u.scenes[name])
				u.scenes[name] = newPicture(b)
				if name == u.scene {
					u.sceneAt = u.t
				}
			})
		}()
	}
	return u.scenes[name]
}

// drawScene covers the window with a picture that drifts, as if the camera were breathing.
func (u *ui) drawScene(name string, alpha float64) {
	p, c := u.want(name), u.c
	if p == nil || alpha <= 0 {
		return
	}
	w, h := float64(p.src.W), float64(p.src.H)
	s := max(c.W/w, c.H/h) * (1.07 + .025*math.Sin(u.t*.11))
	mx, my := 0.0, 0.0
	if u.mx >= 0 {
		mx, my = u.mx/c.W-.5, u.my/c.H-.5
	}
	x := (c.W-w*s)/2 + 14*math.Sin(u.t*.17) - mx*10
	y := (c.H-h*s)/2 + 9*math.Sin(u.t*.13+1) - my*6
	if name == art.Heroes { // the title screen of the game: its people make room for the menu
		x = max(0, c.W-w*s) + c.W*.17 + 10*math.Sin(u.t*.17) - mx*10
		c.draw(p, box(x, y, w*s, h*s), alpha, nil)
		fade := c.fade
		c.fade = 1
		c.fill(box(0, 0, x+1, c.H), colour{0, 0, 0, 1}.alpha(alpha*fade))
		c.draw(u.side, box(x-1, 0, c.W*.34, c.H), alpha*fade, nil)
		c.fade = fade
		return
	}
	c.draw(p, box(x, y, w*s, h*s), alpha, nil)
}

func (u *ui) drawBackdrop() {
	c := u.c
	k := ease((u.t - u.sceneAt) / .7)
	u.drawScene(u.scene, k)
	c.fill(box(0, 0, c.W, c.H), colour{.02, .025, .03, .22})
	c.draw(u.side, box(0, 0, c.W*.62, c.H), .55, nil)
	c.draw(u.glow, box(-c.W*.45, -c.H*.35, c.W*1.25, c.H*1.8), .24, nil) // haze, so that the black ink of the menu shows
	c.draw(u.foot, box(0, 0, c.W, 150), .2, nil)
	for i := 0; i < 34; i++ { // dust in the light
		f := float64(i)
		x := math.Mod(f*137.5+u.t*(3+math.Mod(f*7.3, 6)), c.W+40) - 20
		y := math.Mod(f*91.7+math.Sin(u.t*.3+f)*22+c.H-u.t*math.Mod(f*3.1, 5), c.H)
		if y < 0 {
			y += c.H
		}
		c.disc(x, y, .6+math.Mod(f*.37, 1), grey(.9).alpha(.10+.14*math.Abs(math.Sin(u.t*.5+f*1.7))))
	}
	ox, oy := math.Mod(math.Floor(u.t*12)*97, 256), math.Mod(math.Floor(u.t*12)*61, 256)
	for y := -oy; y < c.H; y += 256 {
		for x := -ox; x < c.W; x += 256 {
			c.draw(u.grain, box(x, y, 256, 256), .12, nil)
		}
	}
}

// drawBox is the framed message in the middle of the screen.
func (u *ui) drawBox() {
	c, d := u.c, u.box
	k := ease((u.t - d.since) / .22)
	if d.waiting { // quick things do not flash a box
		k = ease((u.t - d.since - .25) / .22)
	}
	c.fade = k
	c.fill(box(0, 0, c.W, c.H), colour{0, 0, 0, .78})
	f := u.font("sans", 17.5, false)
	const width = 640.0
	th := c.layout(f, d.text, width-110, centre).h
	h := th + 90
	if d.dots {
		h += 24
	}
	if !d.waiting {
		h += 20 + float64(len(d.labels))*rowHeight
	}
	x, y := (c.W-width)/2, (c.H-h)/2+(1-k)*8
	r := box(x, y, width, h)
	c.fill(r, colour{0, 0, 0, .96})
	c.draw(u.focus, r, .9, nil)
	c.outline(r.grow(-.65), grey(1).alpha(.36), 1.3)
	c.para(f, d.text, x+55, y+45, width-110, grey(.93), centre)
	if d.waiting {
		u.dots(c.W/2, y+h-22)
	} else if d.dots {
		u.dots(c.W/2, y+45+th+26)
		th += 24
	}
	for i, l := range d.labels {
		b := box(c.W/2-150, y+45+th+34+float64(i)*rowHeight, 300, rowHeight)
		on := i == d.sel
		if on {
			u.focusRow(b)
		}
		c.text(u.font("sans", 16.3, true), l, c.W/2, float64(b.T+b.B)/2, grey(map[bool]float64{true: 1, false: .6}[on]), centre)
		u.touch(hit{r: b, pointer: pointHand, hover: func() {
			if d.sel != i {
				d.sel = i
				u.cue(sfx.Move)
			}
		}, click: func() { u.choose(i) }})
	}
	c.fade = 1
}

// dots go up and down while something is being waited for.
func (u *ui) dots(x, y float64) {
	for i := 0; i < 3; i++ {
		u.c.disc(x+float64(i-1)*13, y, 2, grey(1).alpha(.25+.65*math.Max(0, math.Sin(u.t*4-float64(i)*.8))))
	}
}

// focusRow is the light around what is chosen. A soft brighter part of it comes and goes along the edges.
func (u *ui) focusRow(r rectf) {
	c := u.c
	c.draw(u.focus, r, 1, nil)
	const period = 5.0
	p := math.Mod(u.t, period) / period
	k := math.Pow(math.Sin(math.Pi*p), 2)
	at := float64(r.L) + float64(r.R-r.L)*(.15+.45*p)
	c.clip(r, func() {
		c.draw(u.glow, box(at-320, float64(r.B)-24, 640, 48), .80*k, nil)
		c.draw(u.glow, box(at-320, float64(r.T)-24, 640, 48), .22*k, nil)
	})
	c.outline(r.grow(-.65), grey(1).alpha(.42), 1.3)
}

type prompt struct {
	key  int
	text string
}

// keyName is what is written on the key: of the keyboard, or of the controller when it is being used.
func (u *ui) keyName(k int) string {
	n := map[int][3]string{keyOK: {"Enter", "A", "✕"}, keyBack: {"Esc", "B", "○"}, keyPrev: {"Q", "LB", "L1"}, keyNext: {"E", "RB", "R1"},
		keyExtra: {"R", "X", "□"}, keyCopy: {"C", "", ""}}[k]
	if u.usingPad && u.psPad != 0 && n[2] != "" {
		return n[2]
	}
	if u.usingPad && n[1] != "" {
		return n[1]
	}
	return n[0]
}

const keyHeight = 18.7

func (u *ui) capWidth(k int) float64 {
	if k == keyBack && !u.usingPad {
		return 15
	}
	if u.psShape(k) {
		return keyHeight
	}
	return max(u.c.width(u.font("tech", 14.5, false), u.keyName(k))+8, keyHeight-1.5)
}

// cap draws a key and returns its width. y is its middle.
func (u *ui) cap(k int, x, y float64) float64 {
	c, w := u.c, u.capWidth(k)
	if k == keyBack && !u.usingPad { // the right button of the mouse goes back, as in the game
		dark, edge := colour{.10, .105, .115, 1}, grey(.50)
		all := box(x, y-11.5, w, 23)
		c.round(all.grow(.8), 8, edge)
		c.round(all, 7.2, dark)
		c.clip(box(x+w/2, y-11.5, w/2, 11.5), func() { c.round(all, 7.2, colour{.75, .78, .81, 1}) })
		c.round(box(x+w/2-1.9, y-8.2, 3.8, 6.6), 1.9, edge)
		c.round(box(x+w/2-1.1, y-7.4, 2.2, 5), 1.1, dark)
		c.line(x, y, x+w, y, edge, .8)
		return w
	}
	if u.psShape(k) { // drawn as on the controller: a dark button with its mark
		u.shape(k, x+w/2, y)
		return w
	}
	r, steel := box(x, y-keyHeight/2, w, keyHeight), colour{.67, .70, .737, 1}
	if k == keyPrev || k == keyNext {
		steel = colour{.80, .82, .84, 1}
	}
	if u.usingPad {
		c.round(r, keyHeight/2, steel)
	} else {
		c.fill(r, steel)
	}
	c.text(u.font("tech", 14.5, false), u.keyName(k), x+w/2, y, grey(.05), centre)
	return w
}

// psShape says whether the key is one of the buttons of PlayStation that have a shape instead of a letter.
func (u *ui) psShape(k int) bool {
	return u.usingPad && u.psPad != 0 && (k == keyOK || k == keyBack || k == keyExtra)
}

func (u *ui) shape(k int, x, y float64) {
	c, ink := u.c, grey(.96)
	c.disc(x, y, keyHeight/2+.8, grey(.50))
	c.disc(x, y, keyHeight/2, colour{.10, .105, .115, 1})
	switch k {
	case keyOK:
		c.line(x-4, y-4, x+4, y+4, ink, 1.5)
		c.line(x-4, y+4, x+4, y-4, ink, 1.5)
	case keyBack:
		c.disc(x, y, 5.2, ink)
		c.disc(x, y, 3.7, colour{.10, .105, .115, 1})
	default:
		c.outline(box(x-4, y-4, 8, 8), ink, 1.5)
	}
}

func (u *ui) prompts(list []prompt, x, y float64, middle bool) {
	const gap, between = 10.0, 19.0
	c, f := u.c, u.font("sans", 17.6, false)
	if middle {
		total := -between
		for _, p := range list {
			total += u.capWidth(p.key) + gap + c.width(f, p.text) + between
		}
		x -= total / 2
	}
	for _, p := range list {
		from := x
		x += u.cap(p.key, x, y) + gap
		r := box(from-4, y-13, x-from+c.width(f, p.text)+8, 26)
		k := grey(.89)
		if u.over(r) {
			k = grey(1)
		}
		x += c.text(f, p.text, x, y, k, left) + between
		u.touch(hit{r: r, pointer: pointHand, click: func() { u.key(p.key) }})
	}
}

func (u *ui) drawNotice(x, y float64, align int) {
	a := min(1, (u.t-u.noteAt)*6, (7-(u.t-u.noteAt))*2)
	if u.notice != "" && a > 0 {
		f := u.font("sans", 15, false)
		u.c.text(f, u.c.fit(f, u.notice, u.c.W-160), x, y, grey(.95).alpha(a), align)
	}
}

// preview is a smaller, more colourful picture, for the pages of settings.
func (u *ui) preview(name string) *picture {
	if name == "" {
		return nil
	}
	return u.want(name + "+")
}

func (u *ui) tr(key string, args ...string) string { return say(u.lang, key, args...) }

func (u *ui) backend(s string) string { return translate(u.lang, s) }

// count picks the text for one or for many, and fills in the number.
func (u *ui) count(n int, one, many string) string {
	if n == 1 {
		return u.tr(one)
	}
	return u.tr(many, strconv.Itoa(n))
}

func (u *ui) number(v float64, digits int) string {
	s := strconv.FormatFloat(v, 'f', digits, 64)
	if u.lang != "en" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}
