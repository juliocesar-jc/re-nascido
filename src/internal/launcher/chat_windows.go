package launcher

import (
	"strconv"
	"strings"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/hub"
	"renascido/internal/hud"
	"renascido/internal/sfx"
)

// The chat of the server, docked at the right of every page while there is a server to talk in.

type chat struct {
	*field
	folded bool
	read   uint64 // the last line the player had before their eyes
	up     int    // lines from the end, for who is reading what was said before
}

// skip takes everything there is as already read.
func (d *chat) skip(s *sight) {
	if n := len(s.Events); n > 0 {
		d.read = s.Events[n-1].ID
	}
}

func (d *chat) take(was, now *sight) {
	if !was.open() || !now.open() { // another server, or none
		d.up = 0
		d.skip(now)
		if !now.open() {
			d.Clear()
		}
		return
	}
	if d.up > 0 { // stay on what is being read
		last := uint64(0)
		if n := len(was.Events); n > 0 {
			last = was.Events[n-1].ID
		}
		for _, e := range now.Events {
			if e.ID > last {
				d.up++
			}
		}
	}
}

// unread is how many messages of others came since the player last saw the chat.
func (u *ui) unread() (n int) {
	s := u.sight
	if !s.open() {
		return 0
	}
	for _, e := range s.Events {
		if e.ID > u.chat.read && e.Kind == hub.EvChat && e.From != s.View.You {
			n++
		}
	}
	return n
}

// hasChat says whether the chat shows on this page: on all of them but the ones that are only text, and the one about a
// server of the player that is not open yet.
func (u *ui) hasChat() bool {
	return u.sight.open() && u.page != "setup" && u.page != "read" && u.page != "chatlook" && (u.page != "host" || u.sight.Hosting)
}

// chatOpen says whether the chat takes room on this page.
func (u *ui) chatOpen() bool { return u.hasChat() && !u.chat.folded }

// chatKey opens the chat and puts the player in it, or puts it away if they are already there.
func (u *ui) chatKey() {
	switch {
	case !u.hasChat():
	case u.chat.folded:
		u.fold(false)
		u.writing(u.chat.field)
	case u.field == u.chat.field:
		u.fold(true)
	default:
		u.cue(sfx.Select)
		u.writing(u.chat.field)
	}
}

func (u *ui) fold(on bool) {
	u.cue(map[bool]sfx.ID{true: sfx.Back, false: sfx.Tab}[on])
	u.chat.folded, u.chat.up = on, 0
	if on && u.field == u.chat.field {
		u.writing(nil)
	}
	u.habit()
}

// say sends what was written. The line is empty at once, so a second Enter has nothing to send; if it does not go, it
// comes back.
func (u *ui) say() {
	text := u.chat.Message()
	if text == "" {
		u.writing(nil)
		return
	}
	if u.running["say"] {
		return
	}
	if u.sight.down() { // it stays in the field, to send when somebody hosts again
		u.cue(sfx.Error)
		u.note(u.tr("chat_wait"))
		return
	}
	u.chat.Clear()
	u.chat.up = 0
	u.cue(sfx.Select)
	u.run("say", func() error {
		err := u.p.Act(hub.Act{Do: hub.Say, Text: text})
		if err != nil {
			u.post(func() {
				if u.chat.Len() == 0 {
					u.chat.put(text)
				}
			})
		}
		return err
	}, nil)
}

func (u *ui) scrollChat(n int) { u.chat.up = max(0, min(u.chat.up+n, len(u.sight.Events)-1)) }

// told is an event as a line of the chat: who is "" for what the server says. ok is false for what is not a line.
func (u *ui) told(e hub.Event) (who, text string, ok bool) {
	name := u.sight.called(e.From, e.Name)
	switch e.Kind {
	case hub.EvChat:
		return name, e.Text, true
	case hub.EvResult:
		if e.Text == "" {
			return "", u.tr("ev_tie"), true
		}
		return "", u.tr("ev_result", e.Text), true
	case hub.EvVote:
		return "", u.tr("ev_vote", name, e.Text), true
	}
	k := map[string]string{hub.EvJoined: "ev_joined", hub.EvLeft: "ev_left", hub.EvReady: "ev_ready", hub.EvAllReady: "ev_all_ready", hub.EvDropped: "ev_dropped",
		hub.EvBack: "ev_back", hub.EvCall: "ev_call", hub.EvRoom: "ev_room", hub.EvTook: "ev_took"}[e.Kind]
	if k == "" {
		return "", "", false
	}
	return "", u.tr(k, name), true
}

func tint(n int) canvas.Colour {
	k := hud.Tints[max(0, min(n, len(hud.Tints)-1))]
	return canvas.RGB(k[0], k[1], k[2])
}

// dockAt is where the chat goes.
func (u *ui) dockAt() (x, y, w, bottom float64) {
	c, lx := u.c, u.margin()
	x = lx + min(c.W*.5, listWidth) + 72.7
	w, bottom = c.W-lx-x, c.H-88
	return x, max(c.H*.447, 235), w, bottom
}

func (u *ui) drawChat() {
	if !u.hasChat() {
		return
	}
	c := u.c
	x, y, w, bottom := u.dockAt()
	small := u.font("sans", 13.5, false)
	if u.chat.folded {
		const h = 36.0
		r := canvas.Box(x, bottom-h, w, h)
		if u.page == "" || u.over(r) {
			c.Fill(r, canvas.RGB(0, 0, 0).Alpha(.7))
		}
		c.Outline(r, canvas.Grey(1).Alpha(map[bool]float64{true: .5, false: .22}[u.over(r)]), 1)
		n, f, right := u.unread(), u.font("sans", 15, true), x+w-14
		right -= u.kit.CapWidth(canvas.KeyChat)
		u.kit.Cap(canvas.KeyChat, right, bottom-h/2)
		c.Text(f, u.tr("chat"), x+14, bottom-h/2, canvas.Grey(.85), canvas.Left)
		if n > 0 {
			s := u.count(n, "chat_new_1", "chat_new")
			tw := c.Text(small, s, right-12, bottom-h/2, amber, canvas.Right)
			c.Disc(right-12-tw-10, bottom-h/2, 3, amber)
		}
		u.touch(hit{r: r, pointer: pointHand, click: u.chatKey})
		return
	}
	s := u.sight
	if u.page == "" { // over the picture of the title
		u.kit.Slab(canvas.Box(x-16, y-12, w+32, bottom-y+24))
	}
	u.kit.Row(canvas.Row{Label: u.tr("chat") + " · " + u.count(len(s.View.Members), "n_person_1", "n_people")}, x, y, w)
	fold := u.tr("chat_fold")
	fw := c.Width(small, fold)
	fr := canvas.Box(x+w-fw-12, y, fw+12, 26)
	c.Text(small, fold, x+w, y+14, canvas.Grey(map[bool]float64{true: 1, false: .6}[u.over(fr)]), canvas.Right)

	const box = 42.0
	top, end := y+sectionHeight+6, bottom-box-12
	if last := len(s.Events); last > 0 && u.chat.up == 0 && !u.under {
		u.chat.read = s.Events[last-1].ID
	}
	u.touch(hit{r: canvas.Box(x, top, w, end-top), wheel: func(n float64) { u.scrollChat(int(n * 3)) }})
	u.touch(hit{r: fr, pointer: pointHand, click: func() { u.fold(true) }})
	u.drawTalk(x, top, w, end)

	r := canvas.Box(x, bottom-box, w, box)
	hint := u.tr("chat_hint")
	if s.me().Muted {
		hint = u.tr("chat_muted")
	}
	if s.down() {
		hint = u.tr("chat_down_hint")
	}
	on := u.field == u.chat.field
	u.drawField(u.chat.field, r, hint, false)
	if !on && u.chat.Len() == 0 {
		u.kit.Cap(canvas.KeyChat, x+w-12-u.kit.CapWidth(canvas.KeyChat), bottom-box/2)
	}
	u.touch(hit{r: r, pointer: pointText, click: func() { u.writing(u.chat.field) }})
}

// drawTalk writes the lines from the last one up, as many as fit.
func (u *ui) drawTalk(x, top, w, end float64) {
	c, s := u.c, u.sight
	f, bold, small, low := u.font("sans", 15.5, false), u.font("sans", 15.5, true), u.font("sans", 14, false), u.font("sans", 12.5, false)
	last := len(s.Events) - u.chat.up
	if len(s.Events) == 0 {
		c.Para(small, u.tr("chat_none"), x+8, top+6, w-16, canvas.Grey(.5), canvas.Left)
		return
	}
	c.Clip(canvas.Box(x, top, w, end-top+4), func() {
		y := end
		for i := last - 1; i >= 0 && y > top; i-- {
			e := s.Events[i]
			who, text, ok := u.told(e)
			if !ok {
				continue
			}
			at := time.Unix(e.At, 0).Format("15:04")
			if who == "" {
				h := max(25, c.Tall(small, text, w-66)+5)
				if y -= h; y < top-1 && i < last-1 {
					break
				}
				y = max(y, top) // the newest one shows, even if its end does not fit
				c.Para(small, text, x+8, y+2, w-66, canvas.Grey(.5), canvas.Left)
				c.Text(low, at, x+w, y+12, canvas.Grey(.42), canvas.Right)
				continue
			}
			name := c.Fit(bold, who, w*.4)
			nw := c.Width(bold, name)
			h := max(27, c.Tall(f, text, w-70-nw)+5)
			if y -= h; y < top-1 && i < last-1 {
				break
			}
			y = max(y, top)
			c.Text(bold, name, x+8, y+13, tint(e.Color), canvas.Left)
			c.Para(f, text, x+17+nw, y+1.5, w-70-nw, canvas.Grey(.88), canvas.Left)
			c.Text(low, at, x+w, y+13, canvas.Grey(.42), canvas.Right)
			if _, here := s.member(e.From); here && e.From != s.View.You {
				u.touch(hit{r: canvas.Box(x+4, y, nw+8, 26), pointer: pointHand, click: func() { u.openPerson(e.From) }})
			}
		}
	})
	if u.chat.up > 0 {
		more := u.tr("chat_down")
		tw := c.Width(low, more) + 20
		r := canvas.Box(x+w/2-tw/2, end-20, tw, 22)
		c.Fill(r, canvas.Grey(.16))
		c.Text(low, more, x+w/2, end-9, canvas.Grey(.9), canvas.Centre)
		u.touch(hit{r: r, pointer: pointHand, click: func() { u.chat.up = 0 }})
	}
}

// ---- the names of the people, wherever they show

// person is how somebody inside shows in a list: the name with what they are, and how they are.
func (u *ui) person(m hub.Someone) (name, text string) {
	s := u.sight
	name = short(s.called(m.ID, m.Name), hub.MaxName)
	switch {
	case m.ID == s.View.You:
		name = u.tr("p_you", name)
	case m.Role == hub.Host:
		name = u.tr("p_host", name)
	case m.Role == hub.Helper:
		name = u.tr("p_helper", name)
	}
	var parts []string
	if s.down() {
		if m.ID == s.View.You {
			return name, ""
		}
		return name, u.tr("no_news")
	}
	switch {
	case m.Dropped != 0:
		parts = append(parts, u.tr("onde_dropped"))
	case m.Ready && m.Where != "match":
		parts = append(parts, u.tr("p_ready"))
	default:
		k := map[string]string{"menu": "onde_menu", "room": "onde_room", "match": "onde_match", "queue": "onde_queue"}[m.Where]
		if k == "" {
			k = "p_away"
			if m.Playing { // it only reaches the server of the game after its title screen
				k = "p_title"
			}
			if m.Where == "silent" {
				k = "p_silent"
			}
		}
		parts = append(parts, u.tr(k))
	}
	if m.Link != nil && m.ID != s.View.You && m.Dropped == 0 {
		parts = append(parts, strconv.Itoa(m.Link.Ping)+" ms")
	}
	return name, strings.Join(parts, " · ")
}
