package overlay

import (
	"slices"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/hub"
	"renascido/internal/hud"
	"renascido/internal/sfx"
	"renascido/internal/typing"
)

// The tabs of the panel, by the Portuguese name. Which ones there are depends on where the player is.
const (
	tabNow     = "Agora"
	tabPeople  = "Pessoas"
	tabChat    = "Chat"
	tabMatch   = "Partida"
	tabServer  = "Servidor"
	tabServers = "Servidores"
	tabWon     = "Conquistas"
	tabLook    = "Ajustes"
)

// Pages that open from a line and go back to it.
const (
	pageVote = "vote"
	pageBans = "bans"
	pageLook = "look"
)

// panel is what the player sees and does in the window at the side of the game. It knows nothing of windows: work, close
// and the others are given by who has them.
type panel struct {
	src Source
	s   State
	f   Friends
	now time.Time

	tab, page string
	sel       string          // id of the line the player is on
	at        int             // where it is, for when it goes away
	moved     time.Time       // when it went away by itself: see calm
	askAt     int             // of the two answers of a request
	asking    string          // the line that waits for its second press
	open      string          // the person whose choices show
	shown     map[string]bool // secrets the player asked to see, until the panel closes
	scroll    float64
	lines     int // the chat, moved up by this many

	pick   Match // what the player chose for the next match, and
	synced Match // how it was when they began
	fill   bool
	banFor int
	want   map[string]wanted // what was chosen and is still on its way
	bans   []hub.Ban
	won    []Trophy
	places []Place

	keys    typing.Keys // the text being written, in
	writing string      // this line; "" = none, "chat" = the chat
	draft   string      // for the chat, not sent yet
	ask     [3]string   // a new vote: the question and two answers
	askFor  int

	msg   string // what came out of the last thing done
	msgAt time.Time
	busy  int
	byPad bool // the controller was the last thing used
	ps    int  // 4 or 5 for one of PlayStation

	work  func(func() func()) // runs the first function away from here, and then what it returns, here
	close func(back bool)     // back = give the keyboard back to the game
	typed func(password string)
	copy  func(string) bool

	asked  sfx.ID // the sound asked for since the last one played, plus one
	ticked time.Time
}

type wanted struct {
	at    int
	until time.Time
}

// cue asks for a sound. As in the launcher, only the one that matters most of what one key did is heard.
func (p *panel) cue(id sfx.ID) {
	if p.asked == 0 || sfx.Weight(id) >= sfx.Weight(p.asked-1) {
		p.asked = id + 1
	}
}

// heard is the sound of what was just done, once; false = nothing to hear.
func (p *panel) heard(now time.Time) (sfx.ID, bool) {
	id := p.asked - 1
	if p.asked = 0; id < 0 {
		return 0, false
	}
	if id == sfx.Move || id == sfx.Turn { // a key that is held, or the mouse swept down the lines: not a buzz
		if now.Sub(p.ticked) < 45*time.Millisecond {
			return 0, false
		}
		p.ticked = now
	}
	return id, true
}

func (p *panel) t(text string, args ...any) string { return tr(p.s.Lang, text, args...) }

// begin puts the panel as it is when it opens.
func (p *panel) begin(s State, f Friends) {
	keep := *p
	*p = panel{src: keep.src, s: s, f: f, now: keep.now, byPad: keep.byPad, ps: keep.ps, bans: keep.bans, won: keep.won, places: keep.places, busy: keep.busy,
		work: keep.work, close: keep.close, typed: keep.typed, copy: keep.copy, asked: keep.asked,
		shown: map[string]bool{}, want: map[string]wanted{}, pick: s.Match, synced: s.Match, fill: s.FillBots, banFor: 1, askFor: 1}
	p.ask = [3]string{p.t("Mais uma partida?"), p.t("Sim"), p.t("Não")}
	p.keys.Limit = hub.MaxChat
	p.lists()
	p.tab = p.tabs()[0]
	p.settle()
}

// lists asks for what is not in the state.
func (p *panel) lists() {
	p.later(func() func() {
		var bans []hub.Ban
		var won []Trophy
		var places []Place
		if p.src.Bans != nil {
			bans = p.src.Bans()
		}
		if p.src.Won != nil {
			won = p.src.Won()
		}
		if p.src.Places != nil {
			places = p.src.Places()
		}
		return func() { p.bans, p.won, p.places = bans, won, places }
	})
}

// later is work for a function that says nothing.
func (p *panel) later(f func() func()) {
	if p.work != nil {
		p.work(f)
	}
}

// do runs something of the launcher and tells what came out of it.
func (p *panel) do(f func() string) { p.try(func() (string, bool) { return f(), true }) }

// try is do for what tells whether it worked.
func (p *panel) try(f func() (m string, ok bool)) {
	p.busy++
	p.msg, p.msgAt = p.t("Um momento…"), p.now
	p.later(func() func() {
		m, ok := f()
		return func() {
			if !ok {
				p.cue(sfx.Error)
			}
			p.busy--
			p.msg, p.msgAt = m, p.now
			if p.src.Bans != nil {
				p.lists()
			}
		}
	})
}

// act does something on the server of friends.
func (p *panel) act(a hub.Act, done string) {
	lang := p.s.Lang
	p.try(func() (string, bool) {
		if err := p.src.Act(a); err != nil {
			return problem(lang, err), false
		}
		return done, true
	})
}

// action is one of those of Source.Do.
func (p *panel) action(what string) {
	m := p.pick
	p.do(func() string { return p.src.Do(what, m) })
}

func (p *panel) may(do string) bool { return p.src.Act != nil && hub.May(p.f.role(), do) }

// look takes what changed outside.
func (p *panel) look(s State, f Friends) {
	p.s, p.f = s, f
	if s.Match != p.synced { // changed in the launcher meanwhile
		p.pick, p.synced = s.Match, s.Match
	}
	if !slices.Contains(p.tabs(), p.tab) {
		p.tab, p.page, p.writing, p.sel, p.at = p.tabs()[0], "", "", "", 0
		p.moved = p.now
	}
	was := p.sel
	if p.settle(); was != "" && p.sel != was {
		p.askAt, p.moved = 0, p.now
	}
}

// calm is how long Enter does nothing after the line the player was on went away: it was meant for that one, and not for
// who took its place.
const calm = 600 * time.Millisecond

func (p *panel) tabs() []string {
	switch p.f.role() {
	case hub.Host:
		return []string{tabNow, tabPeople, tabChat, tabMatch, tabServer}
	case hub.Helper:
		return []string{tabNow, tabPeople, tabChat, tabServer}
	case hub.Member:
		return []string{tabNow, tabPeople, tabChat, tabLook}
	}
	switch {
	case p.s.Host != "": // the server of a friend, of a version without the rest
		return []string{tabNow, tabLook}
	case p.s.Server && p.s.Online: // open the way of before
		return []string{tabNow, tabPeople, tabMatch, tabLook}
	}
	return []string{tabMatch, tabServers, tabWon, tabLook}
}

// go to another tab or page
func (p *panel) turnTo(tab, page, sel string) {
	p.stopWriting()
	p.tab, p.page, p.sel, p.at, p.asking, p.open, p.scroll, p.lines = tab, page, sel, 0, "", "", 0, 0
	p.settle()
}

// settle keeps the player on the line they were, or on the one that took its place.
func (p *panel) settle() {
	l := p.rows()
	for i, r := range l {
		if r.id == p.sel && r.stops() {
			p.at = i
			return
		}
	}
	p.asking = ""
	for i := min(p.at, len(l)-1); i >= 0 && i < len(l); i++ {
		if l[i].stops() {
			p.sel, p.at = l[i].id, i
			return
		}
	}
	for i := len(l) - 1; i >= 0; i-- {
		if l[i].stops() {
			p.sel, p.at = l[i].id, i
			return
		}
	}
	p.sel, p.at = "", 0
}

func (p *panel) current() (item, bool) {
	for _, r := range p.rows() {
		if r.id == p.sel && r.stops() {
			return r, true
		}
	}
	return item{}, false
}

// key is one of the keys of the canvas, from the keyboard or the controller.
func (p *panel) key(k int) {
	if p.writing != "" { // from the controller: the keyboard writes
		switch k {
		case canvas.KeyBack:
			p.wrote(typing.Cancel)
		case canvas.KeyOK:
			p.wrote(typing.Send)
		}
		return
	}
	if k != canvas.KeyOK {
		p.moved = time.Time{}
	} else if p.now.Sub(p.moved) < calm {
		return
	}
	switch k {
	case canvas.KeyBack:
		p.back()
		return
	case canvas.KeyPrev, canvas.KeyNext:
		if p.page != "" {
			return
		}
		l := p.tabs()
		step := map[int]int{canvas.KeyPrev: len(l) - 1, canvas.KeyNext: 1}[k]
		p.cue(sfx.Tab)
		p.turnTo(l[(slices.Index(l, p.tab)+step)%len(l)], "", "")
		return
	case canvas.KeyUp, canvas.KeyDown:
		p.move(map[int]int{canvas.KeyUp: -1, canvas.KeyDown: 1}[k])
		return
	}
	r, ok := p.current()
	if !ok {
		if p.tab == tabChat && k == canvas.KeyOK {
			p.cue(sfx.Select)
			p.write("chat", p.draft, hub.MaxChat)
		}
		return
	}
	switch k {
	case canvas.KeyLeft, canvas.KeyRight:
		step := map[int]int{canvas.KeyLeft: -1, canvas.KeyRight: 1}[k]
		if r.Kind == canvas.Ask {
			if to := max(0, min(p.askAt+step, len(r.Values)-1)); to != p.askAt {
				p.askAt = to
				p.cue(sfx.Move)
			}
		} else if r.turn != nil {
			p.asking = ""
			p.cue(sfx.Turn)
			r.turn(step)
		}
	case canvas.KeyExtra:
		if r.secret != "" {
			p.shown[r.id] = !p.shown[r.id]
			p.cue(sfx.Turn)
		}
	case canvas.KeyOK:
		p.use(r)
	}
	p.settle()
}

// use is Enter or a click on a line.
func (p *panel) use(r item) {
	switch {
	case r.Kind == canvas.Ask:
		at := min(p.askAt, len(r.Values)-1)
		p.askAt = 0
		p.cue(sfx.Select)
		r.answer(at)
	case r.confirm != "" && p.asking != r.id:
		p.asking = r.id
		p.cue(sfx.Popup)
	case r.press != nil:
		p.asking = ""
		p.cue(sfx.Select)
		r.press()
	case r.turn != nil:
		p.cue(sfx.Turn)
		r.turn(1)
	}
}

// back closes what is open, from the inside out.
func (p *panel) back() {
	p.cue(sfx.Back)
	switch {
	case p.asking != "":
		p.asking = ""
	case p.page != "":
		p.turnTo(p.tab, "", p.page)
	default:
		p.close(true)
	}
}

func (p *panel) move(step int) {
	p.asking = ""
	if p.tab == tabChat {
		if to := max(0, p.lines-step); to != p.lines {
			p.lines = to
			p.cue(sfx.Move)
		}
		return
	}
	l := p.rows()
	for i, n := p.at, len(l); n > 0; n-- {
		i = (i + step + len(l)) % len(l)
		if l[i].stops() {
			if i != p.at {
				p.askAt = 0
				p.cue(sfx.Move)
			}
			p.sel, p.at = l[i].id, i
			return
		}
	}
}

// ---- writing

// write begins to write in a line.
func (p *panel) write(id, text string, limit int) {
	p.keys.Limit = limit
	p.writing = id
	p.keys.Open(nil)
	p.keys.Insert(text)
}

func (p *panel) stopWriting() {
	p.keep()
	p.writing = ""
}

func (p *panel) keep() {
	if p.writing == "chat" {
		p.draft = p.keys.Text()
	}
	if i := slices.Index([]string{"q", "a1", "a2"}, p.writing); i >= 0 {
		p.ask[i] = p.keys.Message()
	}
}

// wrote does what a key asked for while writing.
func (p *panel) wrote(a typing.Asked) {
	switch a {
	case typing.Changed:
		p.cue(sfx.Type)
	case typing.Send:
		p.cue(sfx.Select)
		if p.writing == "chat" {
			p.say(p.keys.Message())
			p.lines, p.draft = 0, ""
		} else {
			p.keep()
		}
	case typing.Cancel: // an empty line, or Esc: what was written stays
		p.cue(sfx.Back)
		p.keep()
	}
	if a == typing.Send || a == typing.Cancel {
		p.writing = ""
	}
}

// say sends a message to everybody.
func (p *panel) say(text string) {
	if p.src.Act == nil || text == "" {
		return
	}
	lang := p.s.Lang
	p.later(func() func() {
		err := p.src.Act(hub.Act{Do: hub.Say, Text: text})
		return func() {
			if p.msg, p.msgAt = problem(lang, err), p.now; err != nil {
				p.cue(sfx.Error)
			}
		}
	})
}

const msgStays = 6 * time.Second

// about is the text under the lines: what came out of the last action, or what the line is for.
func (p *panel) about() string {
	if p.msg != "" && (p.busy > 0 || p.now.Sub(p.msgAt) < msgStays) {
		return p.msg
	}
	if p.tab == tabChat {
		if p.byPad {
			return p.t("Para escrever, use o teclado.")
		}
		k := p.s.Chat.Key
		if OnlyInMatch(k) && !p.s.InMatch {
			k = Fallback(p.s.Key)
		}
		if writeKeys[k] != 0 && k != p.s.Key {
			return p.t("Fora deste painel, %s abre só a caixa de escrever.", canvas.KeyMark(k))
		}
		return ""
	}
	r, _ := p.current()
	if r.desc != "" {
		return r.desc
	}
	return hint(p.s)
}

// state is the corner of the panel: a few words and the pulse of the server.
func (p *panel) state() (text string, tone hud.Tone, rate float64) {
	v := p.f.View
	switch {
	case p.f.Lost || p.f.Heir != "":
		return p.t("Sem resposta"), hud.Wait, .5
	case v != nil && v.Role != hub.Host:
		if l := p.f.me().Link; l != nil {
			if l.Ping >= slow {
				return p.t("%d ms", l.Ping), hud.Wait, 1
			}
			return p.t("%d ms", l.Ping), hud.Good, 1
		}
		return p.t("%d de %d", len(v.Members), v.Server.Seats), hud.Good, 1
	case v != nil:
		return p.t("%d de %d", len(v.Members), v.Server.Seats), hud.Good, 1
	case p.s.Host != "":
		return p.t("Com %s", short(p.s.Host, 12)), hud.Good, 1
	case p.s.Server && p.s.Online:
		return p.t("Aberto"), hud.Good, 1
	case p.s.Server:
		return p.t("Só neste PC"), hud.Good, 1
	}
	return p.t("Desligado"), hud.Calm, 0
}

// prompts are the keys that work now.
func (p *panel) prompts() (l []canvas.Prompt) {
	r, ok := p.current()
	add := func(k int, text string) { l = append(l, canvas.Prompt{Key: k, Text: text}) }
	if p.writing != "" {
		add(canvas.KeyOK, map[bool]string{true: p.t("Enviar"), false: p.t("Pronto")}[p.writing == "chat"])
		add(canvas.KeyBack, p.t("Parar"))
		return l
	}
	switch {
	case p.tab == tabChat && !ok:
		if !p.byPad { // there is nothing to write with
			add(canvas.KeyOK, p.t("Escrever"))
		}
	case ok && (r.Kind == canvas.Write || r.Kind == canvas.Ask || r.press != nil || r.turn != nil):
		add(canvas.KeyOK, p.t("Confirmar"))
	}
	if r.secret != "" {
		add(canvas.KeyExtra, map[bool]string{false: p.t("Mostrar"), true: p.t("Esconder")}[p.shown[r.id]])
	}
	if p.page != "" || p.asking != "" {
		add(canvas.KeyBack, p.t("Voltar"))
	} else {
		add(canvas.KeyBack, p.t("Voltar ao jogo"))
	}
	return l
}
