package launcher

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"renascido/internal/achievements"
	"renascido/internal/art"
	"renascido/internal/canvas"
	"renascido/internal/hub"
	"renascido/internal/panel"
	"renascido/internal/setup"
	"renascido/internal/sfx"
)

const (
	keyUp     = canvas.KeyUp
	keyDown   = canvas.KeyDown
	keyLeft   = canvas.KeyLeft
	keyRight  = canvas.KeyRight
	keyOK     = canvas.KeyOK
	keyBack   = canvas.KeyBack
	keyPrev   = canvas.KeyPrev
	keyNext   = canvas.KeyNext
	keyExtra  = canvas.KeyExtra
	keyCopy   = canvas.KeyCopy
	keyStar   = canvas.KeyStar
	keyChat   = canvas.KeyChat
	keyReload = canvas.KeyReload
)

const (
	pointArrow = iota
	pointHand
	pointText
)

// hit is a place that answers to the mouse. The list is made again on every frame.
type hit struct {
	r       canvas.Rect
	pointer int
	hover   func()
	click   func()
	drag    func(x float64)
	wheel   func(n float64)
}

type dialog struct {
	text    string
	labels  []string
	acts    []func()
	sel     int
	since   float64
	waiting bool                // no buttons: something is being done
	dots    bool                // waits for someone, with a way to give up
	field   *field              // something to write, above the buttons
	hint    string              // in it while it is empty
	key     func(vk int) string // waits for a key of the keyboard, any but Esc: why it will not do, or "" to close
}

type readLine struct{ mark, name, text string }

// ui is what is on the screen. It lives on the window's thread; goroutines leave functions in inbox.
type ui struct {
	h       Host
	w       *window
	p       Party
	c       *canvas.Canvas
	pad     pad
	play    func(sfx.ID, int) // nil = silent
	next    sfx.ID            // the sound asked for in this frame, plus one
	quietAt float64           // when the sound of the launcher opening is over
	heard   *dialog           // the box already sounded
	inbox   chan func()
	quit    bool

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

	page     string // "" = the title, "options", "read" or one of pageTitles
	sel      map[string]int
	menuAt   float64           // when the menu changed
	selAt    float64           // when another item was chosen
	parents  map[string]string // where "back" goes, see homes
	repeat   bool              // the key being told is held down
	missedAt time.Time         // of sight.Missed, when it was told
	sampleAt float64           // when a choice with a live picture changed
	tab      int
	tabAt    float64
	behind   string // the page Options was opened from
	scroll   float64
	reveal   bool // scroll to the chosen row
	box      *dialog
	notice   string
	noteAt   float64
	back     string
	lines    []readLine
	head     string

	leave  float64 // when the page began to fade out, 0 = it is not
	after  func()
	pageAt float64

	// the server of friends: see feed_windows.go
	sight      *sight
	sighted    bool // the first one came
	fresh      atomic.Pointer[sight]
	fs         panel.FriendSettings
	calmAt     float64 // until then OK does nothing: what it was meant for has just gone away
	fsAt       float64 // when to save them, 0 = nothing to save
	fsSaving   bool
	running    map[string]bool   // what is being done now
	chose      map[string]wanted // what was chosen and is on its way
	metServers map[string]bool   // already told about
	wasIn      bool
	overTold   bool // why the player is out was already shown
	toAsk      question
	lastJoin   panel.Join
	lastName   string
	called     string // who called for the match, and when
	calledAt   float64
	opened     entry // the server somebody known has just opened, and when
	openedAt   float64
	readAt     float64 // when the list of servers was last asked for
	knownAt    float64 // and when only those of friends were
	habits     habits
	habitsRead bool
	toldPublic int // see habits.Told
	table      table
	chat       chat
	field      *field // the one being written in, nil = none
	password   string // of the server, never saved
	shown      map[string]bool
	who        string // the person whose page is open
	ban        ban
	ask4       []string // a new vote: the question and the answers
	askFor     int
	invited    bool             // a long code was made and waits for its answer
	clock      func() time.Time // nil = the one of Windows
	paste      func() string    // the clipboard
	clip       func(string) bool
	skipLetter bool // the key that is down opened a field: its letter is still to come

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
	scenes   map[string]*canvas.Picture
	asked    map[string]bool
	sceneDir string

	kit *canvas.Kit // the pieces it shares with what shows over the game

	logo, stroke, scratchV, scratchH, strip *canvas.Picture
	side, foot, grain                       *canvas.Picture
}

func newUI(h Host, w *window) *ui {
	u := &ui{h: h, w: w, c: w.c, kit: canvas.NewKit(w.c), inbox: make(chan func(), 64), start: time.Now(), sel: map[string]int{},
		scenes: map[string]*canvas.Picture{}, asked: map[string]bool{}, scene: art.Heroes, mx: -1, my: -1, lang: systemLanguage(), pageAt: .15}
	u.together()
	if m, err := png.Decode(bytes.NewReader(h.Logo)); err == nil {
		b := m.Bounds()
		rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Bounds(), m, b.Min, draw.Src)
		o := art.New(b.Dx(), b.Dy())
		for i := 0; i < len(o.Pix); i += 4 {
			o.Pix[i], o.Pix[i+1], o.Pix[i+2], o.Pix[i+3] = rgba.Pix[i+2], rgba.Pix[i+1], rgba.Pix[i], rgba.Pix[i+3]
		}
		u.logo = canvas.NewPicture(o.Half())
	}
	u.stroke = canvas.NewPicture(art.Stroke(760, 88, [3]float64{.012, .012, .015}, 1, 11))
	u.strip = canvas.NewPicture(art.Stroke(760, 110, [3]float64{.93, .93, .91}, .35, 4))
	u.scratchV, u.scratchH = canvas.NewPicture(art.Rail(92, 1360, 3)), canvas.NewPicture(art.Dashes(1000, 44, 8))
	u.side, u.foot = canvas.NewPicture(art.Ramp(false)), canvas.NewPicture(art.Ramp(true))
	u.grain = canvas.NewPicture(art.Grain(256))
	u.play = func(id sfx.ID, volume int) {
		if !u.gameOpen() || w.inFront() { // the game has its own sounds
			sfx.Play(id, volume)
		}
	}
	go u.watch()
	go u.feed()
	return u
}

// together makes what the pages of the server of friends begin with.
func (u *ui) together() {
	u.parents = homes()
	if u.p = u.h.Party; u.p == nil {
		u.p = nobody{}
	}
	u.sight, u.fs = &sight{}, u.p.FriendSettings()
	u.running, u.chose, u.metServers, u.shown = map[string]bool{}, map[string]wanted{}, map[string]bool{}, map[string]bool{}
	u.table, u.chat.field, u.askFor = newTable(), newField(hub.MaxChat, false), 1
	u.paste, u.clip = u.w.pasted, u.w.copyText
	u.readAt = -300 + 3 // a moment after the launcher opens
	u.knownAt = u.readAt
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
	from, before := time.Now(), u.st
	launching := before.Launching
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
		defer func() { u.quietAt = u.t + time.Since(from).Seconds() + sfx.Long(sfx.Intro) + .2 }() // reading the sounds takes a moment
	}
	u.known = true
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
		go func() { canvas.UseButtons(setup.Buttons(g)); u.w.wake() }()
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
	u.looking.Store(u.page == "join" || u.page == "ways" || u.page == "friends" || u.page == "friend")
	u.partyTick()
	if u.saveAt > 0 && u.t > u.saveAt && !u.busy && !u.saving && !u.fsSaving {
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
	now, was := u.set, u.st.Settings
	match := u.sight.Hosting && (now.MatchMin != was.MatchMin || now.FriendBots != was.FriendBots)
	go func() {
		r := u.h.Do("save", body)
		if r["error"] == nil && match { // it holds for the next one, with the server open
			if err := u.p.NextMatch(panel.MatchChoices{Minutes: now.MatchMin, Stage: now.Stage, Bots: now.Bots, Fill: now.FriendBots}); err != nil {
				u.post(func() { u.wrong(err) })
			}
		}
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
	if d.field != nil && u.field == d.field {
		u.field = nil
	}
	if f := u.field; f != u.chat.field && f != u.table.find && f != u.table.code { // of a question that this one took the place of
		u.field = nil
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
	if u.fsAt > 0 {
		u.fsAt = 0
		u.p.SaveFriendSettings(u.fs)
	}
}

func (u *ui) askQuit() {
	leave := func() {
		u.flushSave()
		if u.sight.Hosting {
			u.work(u.tr("sv_closing"), u.p.CloseServer, func(error) { u.w.quit = true })
			return
		}
		if u.sight.Phase != panel.PhaseNone {
			u.work(u.tr("wait"), func() error { u.p.LeaveServer(); return nil }, func(error) { u.w.quit = true })
			return
		}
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
	case u.sight.Hosting && u.sight.View != nil && len(u.sight.View.Members) > 1:
		u.ask(u.tr("confirm_quit_friends"), leave)
	case u.st.Server && u.st.Game:
		u.ask(u.tr("confirm_quit"), leave)
	case u.sight.inside() && u.st.Game:
		u.ask(u.tr("confirm_leave"), leave)
	default:
		leave()
	}
}

// ---- input

// askingKey tells that the next key is the answer, whatever it usually does.
func (u *ui) askingKey() bool {
	return u.box != nil && u.box.key != nil && u.field == nil && u.edit == ""
}

func (u *ui) keyDown(vk int, ctrl bool) {
	u.usingPad = false
	if vk == 0x74 && !u.askingKey() { // F5
		u.key(keyReload)
		return
	}
	was := u.field
	defer func() { u.skipLetter = u.field != nil && u.field != was }()
	if u.field != nil {
		u.writeKey(vk, ctrl)
		return
	}
	if u.edit != "" {
		u.editKey(vk, ctrl)
		return
	}
	if d := u.box; d != nil && d.key != nil && vk != 0x1B {
		if u.repeat { // the one that opened the question, still held
			return
		}
		if why := d.key(vk); why != "" {
			u.cue(sfx.Refused)
			d.text = why
			return
		}
		u.box = nil
		u.cue(sfx.Select)
		return
	}
	k := map[int]int{0x26: keyUp, 0x28: keyDown, 0x25: keyLeft, 0x27: keyRight, 0x0D: keyOK, 0x20: keyOK, 0x1B: keyBack, 0x08: keyBack,
		'Q': keyPrev, 0x21: keyPrev, 'E': keyNext, 0x22: keyNext, 'W': keyUp, 'S': keyDown, 'A': keyLeft, 'D': keyRight, 'R': keyExtra, 'C': keyCopy, 'F': keyStar, 0x09: keyChat}[vk]
	if u.page == "join" && u.box == nil && u.table.zone == zoneList && (vk == 0x21 || vk == 0x22) { // a screen of the table at a time
		k = map[int]int{0x21: keyLeft, 0x22: keyRight}[vk]
	}
	if k != 0 {
		u.key(k)
	}
}

// writeKey is a key while a field is being written in.
func (u *ui) writeKey(vk int, ctrl bool) {
	f, d := u.field, u.box
	switch {
	case d != nil && d.field != f: // a message came over it
		if vk == 0x0D || vk == 0x1B {
			u.key(map[bool]int{true: keyOK, false: keyBack}[vk == 0x0D])
		}
	case d != nil:
		if k := map[int]int{0x26: keyUp, 0x28: keyDown, 0x0D: keyOK, 0x1B: keyBack}[vk]; k != 0 {
			u.key(k)
			return
		}
		u.fieldKey(vk, ctrl)
	case f == u.chat.field:
		switch vk {
		case 0x0D:
			u.say()
		case 0x1B:
			u.cue(sfx.Back)
			u.writing(nil)
		case 0x09:
			u.chatKey()
		case 0x26:
			u.scrollChat(1)
		case 0x28:
			u.scrollChat(-1)
		case 0x21:
			u.scrollChat(8)
		case 0x22:
			u.scrollChat(-8)
		default:
			u.fieldKey(vk, ctrl)
		}
	default: // of the table of servers
		switch vk {
		case 0x0D, 0x28, 0x09, 0x26:
			u.cue(sfx.Select)
			if vk == 0x0D && f == u.table.code {
				u.joinCode()
				return
			}
			u.writing(nil)
			if l, _ := u.serverLines(); f == u.table.find && vk != 0x26 && len(l) > 0 {
				u.table.zone = zoneList
			} else if vk == 0x09 && f == u.table.find {
				u.table.zone, u.table.top4 = zoneTop, topCode
			}
		case 0x1B:
			u.cue(sfx.Back)
			u.writing(nil)
			if f == u.table.code {
				f.Clear()
			}
		default:
			u.fieldKey(vk, ctrl)
		}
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
	if u.leave > 0 || k == keyOK && u.t < u.calmAt {
		return
	}
	if k == keyReload {
		if u.page == "join" {
			u.refreshNow()
		}
		return
	}
	if u.field != nil { // from a controller, or a prompt that was clicked
		u.padWriting(k)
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
	if k == keyChat && u.hasChat() {
		u.chatKey()
		return
	}
	if k == keyExtra {
		if f := u.extra(); f.act != nil {
			f.act()
		}
		return
	}
	if (k == keyCopy || k == keyStar && u.usingPad && u.page == "") && u.room() != "" { // on the title nothing else is on that button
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
	case "join":
		u.listKey(k)
	default:
		u.rowKey(k)
	}
}

// padWriting is for the fields when there is no keyboard at hand: the letters are of the keyboard, but nobody gets stuck.
func (u *ui) padWriting(k int) {
	chat := u.field == u.chat.field
	switch k {
	case keyUp, keyDown:
		if chat {
			u.scrollChat(map[bool]int{true: 1, false: -1}[k == keyUp])
			return
		}
		u.writing(nil)
		u.key(k)
	case keyOK:
		switch u.field {
		case u.chat.field:
			u.say()
		case u.table.code:
			u.joinCode()
		default:
			u.writing(nil)
		}
	case keyBack:
		u.cue(sfx.Back)
		u.writing(nil)
	case keyChat:
		if chat {
			u.chatKey()
		}
	}
}

// does is what the extra key (R, or X on the controller) does now.
type does struct {
	text string
	act  func()
}

// extra gives the key to what is most pressing: the strip, which may be the way to give up, then the page.
func (u *ui) extra() does {
	if s := u.stripNow(); s != nil && u.page != "setup" {
		return does{"", func() { u.cue(sfx.Select); s.act() }} // its key shows in the strip
	}
	if u.st.RestartNeeded && u.st.Server {
		return does{u.tr("btn_restart"), u.restart}
	}
	switch u.page {
	case "", "read":
		return does{}
	case "join":
		return does{u.tr("tb_play"), u.playNow}
	}
	rows := u.rows()
	if r := rows[u.chosen(rows)]; r.more != nil {
		return does{r.moreText, r.more}
	}
	for _, r := range rows {
		if r.big && !r.off {
			return does{r.label, func() { u.cue(sfx.Select); r.act() }}
		}
	}
	return does{}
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
		if h := u.hits[i]; h.r.Has(x, y) && h.wheel == nil {
			if u.field != nil && h.pointer != pointText && u.box == nil {
				u.writing(nil)
			}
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
	if u.box == nil {
		u.writing(nil)
	}
}

func (u *ui) mouseUp() { u.drag = nil }

func (u *ui) wheel(n float64) {
	u.usingPad = false
	for i := len(u.hits) - 1; i >= 0; i-- {
		if h := u.hits[i]; h.wheel != nil && h.r.Has(u.mx, u.my) {
			h.wheel(n)
			return
		}
	}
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

func (u *ui) over(r canvas.Rect) bool { return !u.under && r.Has(u.mx, u.my) }

// ---- drawing

// font is one of the four kinds of letter. The game does not use heavy ones: strong is just a little thicker.
func (u *ui) font(kind string, size float64, strong bool) canvas.Face {
	switch kind {
	case "serif":
		return u.c.Serif(size)
	case "worn":
		return u.c.Worn(size)
	case "tech":
		return u.c.Tech(size)
	}
	return u.c.Sans(size, strong)
}

func (u *ui) draw() {
	c := u.c
	u.kit.T, u.kit.Pad, u.kit.PS = u.t, u.usingPad, u.psPad
	u.hits = u.hits[:0]
	u.under = u.box != nil
	fade := canvas.Ease((u.t - u.pageAt) / .35)
	if u.leave > 0 {
		fade = 1 - (u.t-u.leave)/.16
	}
	c.Fade = max(0, min(1, fade))
	switch u.page {
	case "":
		u.drawTitle()
	case "read":
		u.drawRead()
	case "join":
		u.drawList()
		u.drawFoot(u.listPrompts())
	default:
		u.drawOptions()
	}
	u.drawChat()
	u.drawStrip()
	c.Fade = 1
	if u.box != nil {
		u.under = false
		u.drawBox()
	}
	u.drawFrame()

	// what the mouse is on, now that everything has its place
	u.pointer = pointArrow
	for i := len(u.hits) - 1; i >= 0; i-- {
		if h := u.hits[i]; h.r.Has(u.mx, u.my) && h.wheel == nil {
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
		r := canvas.Box(c.W-46*float64(i+1), 0, 46, captionHeight-4)
		k := canvas.Grey(.55)
		if r.Has(u.mx, u.my) {
			k = canvas.Grey(1)
			bg := canvas.Grey(1).Alpha(.12)
			if i == 0 {
				bg = canvas.RGB(.62, .07, .1)
			}
			c.Fill(r, bg)
		}
		x, y := float64(r.L)+23, float64(r.B)/2
		switch i {
		case 0:
			c.Line(x-5, y-5, x+5, y+5, k, 1.1)
			c.Line(x-5, y+5, x+5, y-5, k, 1.1)
		case 1:
			c.Outline(canvas.Box(x-4.5, y-4.5, 9, 9), k, 1.1)
		case 2:
			c.Line(x-5, y, x+5, y, k, 1.1)
		}
		u.hits = append(u.hits, hit{r: r, click: act})
	}
}

// want asks for a scene of the game, read in the background.
func (u *ui) want(name string) *canvas.Picture {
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
				u.c.Forget(u.scenes[name])
				u.scenes[name] = canvas.NewPicture(b)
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
	w, h := p.Size()
	s := max(c.W/w, c.H/h) * (1.07 + .025*math.Sin(u.t*.11))
	mx, my := 0.0, 0.0
	if u.mx >= 0 {
		mx, my = u.mx/c.W-.5, u.my/c.H-.5
	}
	x := (c.W-w*s)/2 + 14*math.Sin(u.t*.17) - mx*10
	y := (c.H-h*s)/2 + 9*math.Sin(u.t*.13+1) - my*6
	if name == art.Heroes { // the title screen of the game: its people make room for the menu
		x = max(0, c.W-w*s) + c.W*.17 + 10*math.Sin(u.t*.17) - mx*10
		c.Picture(p, canvas.Box(x, y, w*s, h*s), alpha, nil)
		fade := c.Fade
		c.Fade = 1
		c.Fill(canvas.Box(0, 0, x+1, c.H), canvas.RGB(0, 0, 0).Alpha(alpha*fade))
		c.Picture(u.side, canvas.Box(x-1, 0, c.W*.34, c.H), alpha*fade, nil)
		c.Fade = fade
		return
	}
	c.Picture(p, canvas.Box(x, y, w*s, h*s), alpha, nil)
}

func (u *ui) drawBackdrop() {
	c := u.c
	k := canvas.Ease((u.t - u.sceneAt) / .7)
	u.drawScene(u.scene, k)
	c.Fill(canvas.Box(0, 0, c.W, c.H), canvas.RGB(.02, .025, .03).Alpha(.22))
	c.Picture(u.side, canvas.Box(0, 0, c.W*.62, c.H), .55, nil)
	c.Picture(u.kit.Glow, canvas.Box(-c.W*.45, -c.H*.35, c.W*1.25, c.H*1.8), .24, nil) // haze, so that the black ink of the menu shows
	c.Picture(u.foot, canvas.Box(0, 0, c.W, 150), .2, nil)
	for i := 0; i < 34; i++ { // dust in the light
		f := float64(i)
		x := math.Mod(f*137.5+u.t*(3+math.Mod(f*7.3, 6)), c.W+40) - 20
		y := math.Mod(f*91.7+math.Sin(u.t*.3+f)*22+c.H-u.t*math.Mod(f*3.1, 5), c.H)
		if y < 0 {
			y += c.H
		}
		c.Disc(x, y, .6+math.Mod(f*.37, 1), canvas.Grey(.9).Alpha(.10+.14*math.Abs(math.Sin(u.t*.5+f*1.7))))
	}
	ox, oy := math.Mod(math.Floor(u.t*12)*97, 256), math.Mod(math.Floor(u.t*12)*61, 256)
	for y := -oy; y < c.H; y += 256 {
		for x := -ox; x < c.W; x += 256 {
			c.Picture(u.grain, canvas.Box(x, y, 256, 256), .12, nil)
		}
	}
}

// drawBox is the framed message in the middle of the screen.
func (u *ui) drawBox() {
	c, d := u.c, u.box
	k := canvas.Ease((u.t - d.since) / .22)
	if d.waiting { // quick things do not flash a box
		k = canvas.Ease((u.t - d.since - .25) / .22)
	}
	c.Fade = k
	c.Fill(canvas.Box(0, 0, c.W, c.H), canvas.RGB(0, 0, 0).Alpha(.78))
	f := u.font("sans", 17.5, false)
	const width = 640.0
	th := c.Tall(f, d.text, width-110)
	h := th + 90
	if d.field != nil {
		h += 62
	}
	if d.dots {
		h += 24
	}
	if !d.waiting {
		h += 20 + float64(len(d.labels))*rowHeight
	}
	x, y := (c.W-width)/2, (c.H-h)/2+(1-k)*8
	r := canvas.Box(x, y, width, h)
	c.Fill(r, canvas.RGB(0, 0, 0).Alpha(.96))
	c.Picture(u.kit.Focus, r, .9, nil)
	c.Outline(r.Grow(-.65), canvas.Grey(1).Alpha(.36), 1.3)
	c.Para(f, d.text, x+55, y+45, width-110, canvas.Grey(.93), canvas.Centre)
	if d.field != nil {
		fr := canvas.Box(c.W/2-170, y+45+th+20, 340, 42)
		u.drawField(d.field, fr, d.hint, false)
		u.touch(hit{r: fr, pointer: pointText, click: func() { u.writing(d.field) }})
		th += 62
	}
	if d.waiting {
		u.kit.Dots(c.W/2, y+h-22)
	} else if d.dots {
		u.kit.Dots(c.W/2, y+45+th+26)
		th += 24
	}
	for i, l := range d.labels {
		b := canvas.Box(c.W/2-150, y+45+th+34+float64(i)*rowHeight, 300, rowHeight)
		on := i == d.sel
		if on {
			u.kit.FocusRow(b)
		}
		c.Text(u.font("sans", 16.3, true), l, c.W/2, float64(b.T+b.B)/2, canvas.Grey(map[bool]float64{true: 1, false: .6}[on]), canvas.Centre)
		u.touch(hit{r: b, pointer: pointHand, hover: func() {
			if d.sel != i {
				d.sel = i
				u.cue(sfx.Move)
			}
		}, click: func() { u.choose(i) }})
	}
	c.Fade = 1
}

type prompt = canvas.Prompt

func (u *ui) keyName(k int) string { return canvas.KeyName(k, u.usingPad, u.psPad) }

func (u *ui) prompts(list []prompt, x, y float64, middle bool) {
	for i, r := range u.kit.Prompts(list, x, y, middle, u.over) {
		u.touch(hit{r: r, pointer: pointHand, click: func() { u.key(list[i].Key) }})
	}
}

func (u *ui) drawNotice(x, y float64, align int) {
	a := min(1, (u.t-u.noteAt)*6, (7-(u.t-u.noteAt))*2)
	if u.notice != "" && a > 0 {
		f := u.font("sans", 15, false)
		u.c.Text(f, u.c.Fit(f, u.notice, u.c.W-160), x, y, canvas.Grey(.95).Alpha(a), align)
	}
}

// preview is a smaller, more colourful picture, for the pages of settings.
func (u *ui) preview(name string) *canvas.Picture {
	if name == "" {
		return nil
	}
	return u.want(name + "+")
}

func (u *ui) tr(key string, args ...string) string { return say(u.lang, key, args...) }

func (u *ui) backend(s string) string {
	return keyNames.ReplaceAllStringFunc(translate(u.lang, s), func(k string) string {
		if k == "Esc" {
			return canvas.Marks("{back}")
		}
		return canvas.KeyMark(k)
	})
}

// keyNames are the keys that the rest of the program writes about.
var keyNames = regexp.MustCompile(`\b(F([1-9]|1[0-2])|Esc)\b`)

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
