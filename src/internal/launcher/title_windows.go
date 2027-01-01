package launcher

import (
	"cmp"
	"math"
	"strconv"
	"strings"

	"renascido/internal/canvas"
	"renascido/internal/sfx"
)

type item struct {
	id, desc string
	dim      bool
	act      func()
}

func (u *ui) items() []item {
	dim := u.known && u.st.Setup.Game == ""
	var l []item
	if u.sight.inside() { // where the player already is comes first
		l = append(l, item{"mn_inside", "ds_inside", false, func() { u.enter("server", "") }})
	}
	l = append(l, item{"mn_join", "ds_join", dim, func() { u.enter("join", "") }})
	if u.sight.Hosting {
		l = append(l, item{"mn_mine", "ds_mine", dim, func() { u.enter("host", "") }})
	} else {
		l = append(l, item{"mn_open", "ds_host", dim, func() { u.enter("host", "open") }})
	}
	l = append(l, item{"btn_play_bots", "ds_bots", dim, func() { u.enter("bots", "play") }},
		item{"mn_friends", "ds_friends", false, func() { u.openFriends("") }},
		item{"h_profile", "ds_profile", false, func() { u.enterFrom("profile", "") }})
	if u.st.Server && !u.st.Online && !u.sight.Hosting {
		l = append(l, item{"btn_stop", "ds_stop", false, u.stopServer})
	}
	return append(l, item{"tab_set", "ds_options", false, func() { u.openFrom("", tabGame) }},
		item{"mn_quit", "ds_quit", false, u.askQuit})
}

// openFrom goes to a tab of Options. "Back" there returns to the page given ("" = the title).
func (u *ui) openFrom(page string, tab int) {
	u.goTo(func() { u.page, u.behind, u.tab, u.tabAt, u.scroll, u.reveal = "options", page, tab, u.t, 0, true })
}

func (u *ui) titleKey(k int) {
	l := u.items()
	n := min(u.sel[""], len(l)-1)
	switch k {
	case keyUp:
		n = (n + len(l) - 1) % len(l)
	case keyDown:
		n = (n + 1) % len(l)
	case keyOK:
		if u.known {
			u.cue(sfx.Select)
			l[n].act()
		}
		return
	case keyBack:
		u.askQuit()
		return
	default:
		return
	}
	u.cue(sfx.Move)
	u.sel[""], u.selAt = n, u.t
}

func (u *ui) drawTitle() {
	c := u.c
	u.drawBackdrop()

	// the worn film lines and the logo
	x := c.W * .12
	top := c.H * .27
	flick := .96 + .04*math.Sin(u.t*1.3)
	c.Picture(u.scratchV, canvas.Box(x-93, 10, 46, c.H-40), flick, nil)
	c.Picture(u.scratchH, canvas.Box(x-57, top-36.6, 423, 22), flick, nil)
	if u.logo != nil {
		w, h := u.logo.Size()
		c.Picture(u.logo, canvas.Box(x-4, top+4, 392, 392*h/w), 1, nil)
	}

	l := u.items()
	sel := min(u.sel[""], len(l)-1)
	in := canvas.Ease((u.t - u.menuAt) / .28)
	y := top + 168.3
	c.DX = -16 * (1 - in)
	fade := c.Fade
	c.Fade = fade * in
	f := u.font("serif", 14.4, false)
	step := min(30.8, (c.H-64-y)/float64(len(l))) // a low window has the lines closer
	for i, it := range l {
		on := i == sel
		s := u.tr(it.id)
		k := canvas.Grey(.57)
		if on {
			k = canvas.Grey(1)
			w := max(188.7, c.Width(f, s)+56)
			t := canvas.Ease((u.t - u.selAt) / .2)
			c.Clip(canvas.Box(x-18, y-13, (w+4)*t, 27), func() { c.Picture(u.stroke, canvas.Box(x-16.6, y-11.5, w, 22), .97, nil) })
		}
		if it.dim {
			k = k.Alpha(.5)
		}
		for _, d := range [][2]float64{{-.9, 0}, {.9, 0}, {0, -.9}, {0, 1.1}} { // a soft dark edge, so that it reads over anything
			c.Text(f, s, x+d[0], y+d[1], canvas.RGB(0, 0, 0).Alpha(.34), canvas.Left)
		}
		c.Text(f, s, x, y, k, canvas.Left)
		if on { // a little heavier
			c.Text(f, s, x+.35, y, k, canvas.Left)
		}
		r := canvas.Box(x-20, y-step/2, 330, step)
		u.touch(hit{r: r, pointer: pointHand, hover: func() {
			if u.sel[""] != i {
				u.sel[""], u.selAt = i, u.t
				u.cue(sfx.Move)
			}
		}, click: func() {
			u.sel[""] = i
			u.titleKey(keyOK)
		}})
		y += step
	}
	c.DX, c.Fade = 0, fade

	c.Text(u.font("sans", 17.6, false), u.tr(l[sel].desc), x, c.H-44, canvas.Grey(.80).Alpha(canvas.Ease((u.t-u.selAt)/.25)), canvas.Left)
	p := []prompt{{Key: keyOK, Text: u.tr("pr_ok")}}
	if f := u.extra(); f.text != "" {
		p = append(p, prompt{Key: keyExtra, Text: f.text})
	}
	if u.room() != "" {
		p = append(p, prompt{Key: keyCopy, Text: u.tr("btn_copy_room")})
	}
	if u.field != nil && u.box == nil {
		p = u.writingPrompts()
	}
	u.prompts(p, x, c.H-20, false)
	u.drawNotice(c.W-56, c.H-20, canvas.Right)
	u.drawStatus()
}

var amber = canvas.RGB(.93, .76, .32)

// state is the title and the explanation of how things are.
func (u *ui) state() (title, detail string, k canvas.Colour, beat float64) {
	st, su := u.st, u.st.Setup
	bots := u.count(st.Settings.Bots, "n_bot_1", "n_bots")
	if st.Settings.Bots == 0 {
		bots = strings.ToLower(u.tr("no_bots"))
	}
	pick := func(external, steam string) string {
		if su.External {
			return u.tr(external)
		}
		return u.tr(steam)
	}
	off, on, red := canvas.Grey(.5), canvas.RGB(.45, .86, .55), canvas.RGB(.86, .2, .2)
	switch {
	case !u.known:
		return u.tr("st_loading"), "", off, 0
	case su.Game == "" && st.Finding:
		return u.tr("finding"), u.tr("ds_finding"), amber, 1.5
	case su.Game != "" && !st.Prepared:
		return u.tr("st_to_prepare"), "", amber, 0
	case su.Game == "":
		d := u.backend(su.GameError)
		if d == "" {
			d = u.tr("dt_not_found")
		}
		return u.tr("st_not_found"), d, red, 0
	case st.Launching == "opening":
		return u.tr("st_opening"), pick("dt_opening_ext", "dt_opening_steam"), amber, 1.5
	case st.Launching == "failed":
		return u.tr("st_not_opened"), pick("dt_failed_ext", "dt_failed_steam"), red, .7
	case st.Launching == "closed":
		return u.tr("st_closed"), pick("dt_failed_ext", "dt_failed_steam"), red, .7
	case u.sight.down():
		title = u.tr("st_no_answer")
		if f := u.sight.Fall; u.sight.fell() && (f == nil || !f.Nobody) {
			title = u.tr("st_switching")
		}
		return title, u.downText() + ".", red, 0
	case u.sight.inside():
		title, detail := u.tr("st_inside"), u.tr("dt_joined", cmp.Or(u.hostName(), st.Joined.Name))
		if st.InMatch {
			title = u.tr("st_in_match")
		} else if !st.Game {
			detail += " " + u.tr("dt_need_game")
		}
		return title, detail, on, 1.2
	case st.Server && st.InMatch:
		return u.tr("st_in_match"), u.count(st.Seen, "dt_player_1", "dt_players"), on, 1.9
	case u.sight.Hosting && u.sight.View != nil:
		v, detail := u.sight.View, u.tr("dt_need_game")
		if st.Game {
			detail = u.tr("dt_find_all")
		}
		return u.tr("st_open"), u.tr("dt_people", strconv.Itoa(len(v.Members)), strconv.Itoa(v.Server.Seats)) + " " + detail, on, 1.2
	case st.Server && st.Game:
		return u.tr("st_all_on"), u.tr("dt_find_match") + " " + u.tr("dt_bots", bots), on, 1.2
	case st.Server:
		return u.tr("st_srv_on"), u.tr("dt_need_game") + " " + u.tr("dt_bots", bots), on, .9
	case st.Game:
		return u.tr("st_srv_off"), u.tr("dt_game_open"), amber, 0
	}
	return u.tr("st_ready"), u.tr("dt_ready"), off, 0
}

func (u *ui) drawStatus() {
	c := u.c
	edge := c.W - 56
	name := u.set.PlayerName
	c.Text(u.font("sans", 16, false), name, edge, 62, canvas.Grey(.95), canvas.Right)
	for i := 0; i < 24; i++ { // a line that fades to the left
		c.Line(edge-float64(i+1)*9, 77, edge-float64(i)*9, 77, canvas.Grey(1).Alpha(.75*(1-float64(i)/24)), 1)
	}
	title, detail, k, beat := u.state()
	u.kit.Pulse(canvas.Box(edge-216, 90, 216, 44), k, beat, pulseSteps)
	f := u.font("tech", 18, false)
	c.Text(f, strings.ToUpper(title), edge, 152, canvas.Grey(.97), canvas.Right)
	y := 166 + c.Para(u.font("sans", 15, false), detail, edge-290, 168, 290, canvas.Grey(.7), canvas.Right) + 14

	_, dock, _, _ := u.dockAt()
	if room := dots(u.room()); room != "" && (!u.chatOpen() || y+70 < dock-12) {
		c.Text(u.font("tech", 12, false), strings.ToUpper(u.tr("h_room_code")), edge, y+8, canvas.Grey(.6), canvas.Right)
		big := u.font("worn", 32, true)
		w := c.Width(big, room)
		c.Picture(u.strip, canvas.Box(edge-w-22, y+20, w+44, 46), .95, nil)
		c.Text(big, room, edge+3, y+43, canvas.Grey(.05), canvas.Right)
		u.touch(hit{r: canvas.Box(edge-w-22, y+20, w+44, 46), pointer: pointHand, click: u.copyRoom})
		y += 84
	}
	if v := u.sight.View; u.sight.open() && !u.chatOpen() {
		c.Text(u.font("tech", 12, false), strings.ToUpper(u.tr("h_whos_here")), edge, y+8, canvas.Grey(.6), canvas.Right)
		y += 30
		for _, m := range v.Members {
			name, text := u.person(m)
			k := canvas.Grey(.6)
			if m.Dropped != 0 {
				k = canvas.RGB(.9, .35, .33)
			} else if m.Ready || m.Where == "match" {
				k = good
			}
			w := c.Text(u.font("sans", 13, false), text, edge, y, k, canvas.Right)
			c.Text(u.font("sans", 14, true), name, edge-w-12, y, canvas.Grey(.95), canvas.Right)
			if y += 24; y > c.H-150 {
				break
			}
		}
	}
}
