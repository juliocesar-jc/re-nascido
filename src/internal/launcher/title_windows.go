package launcher

import (
	"math"
	"strconv"
	"strings"
	"time"

	"renascido/internal/sfx"
)

type item struct {
	id, desc string
	dim      bool
	act      func()
}

func (u *ui) items() []item {
	dim := u.known && u.st.Setup.Game == ""
	l := []item{{"btn_play_bots", "ds_bots", dim, func() { u.enter("bots", "play") }},
		{"mn_host", "ds_host", dim, func() { u.enter("host", "open") }},
		{"mn_join", "ds_join", dim, func() { u.enter("join", "") }},
		{"mn_friends", "ds_friends", false, func() { u.openFriends("") }}}
	if u.st.Server && !u.st.Online {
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
	c.draw(u.scratchV, box(x-93, 10, 46, c.H-40), flick, nil)
	c.draw(u.scratchH, box(x-57, top-36.6, 423, 22), flick, nil)
	if u.logo != nil {
		c.draw(u.logo, box(x-4, top+4, 392, 392*float64(u.logo.src.H)/float64(u.logo.src.W)), 1, nil)
	}

	l := u.items()
	sel := min(u.sel[""], len(l)-1)
	in := ease((u.t - u.menuAt) / .28)
	y := top + 168.3
	c.dx = -16 * (1 - in)
	fade := c.fade
	c.fade = fade * in
	f := u.font("serif", 14.4, false)
	for i, it := range l {
		on := i == sel
		s := u.tr(it.id)
		k := grey(.57)
		if on {
			k = grey(1)
			w := max(188.7, c.width(f, s)+56)
			t := ease((u.t - u.selAt) / .2)
			c.clip(box(x-18, y-13, (w+4)*t, 27), func() { c.draw(u.stroke, box(x-16.6, y-11.5, w, 22), .97, nil) })
		}
		if it.dim {
			k = k.alpha(.5)
		}
		for _, d := range [][2]float64{{-.9, 0}, {.9, 0}, {0, -.9}, {0, 1.1}} { // a soft dark edge, so that it reads over anything
			c.text(f, s, x+d[0], y+d[1], colour{0, 0, 0, .34}, left)
		}
		c.text(f, s, x, y, k, left)
		if on { // a little heavier
			c.text(f, s, x+.35, y, k, left)
		}
		r := box(x-20, y-15.4, 330, 30.8)
		u.touch(hit{r: r, pointer: pointHand, hover: func() {
			if u.sel[""] != i {
				u.sel[""], u.selAt = i, u.t
				u.cue(sfx.Move)
			}
		}, click: func() {
			u.sel[""] = i
			u.titleKey(keyOK)
		}})
		y += 30.8
	}
	c.dx, c.fade = 0, fade

	c.text(u.font("sans", 17.6, false), u.tr(l[sel].desc), x, c.H-44, grey(.80).alpha(ease((u.t-u.selAt)/.25)), left)
	p := []prompt{{keyOK, u.tr("pr_ok")}}
	if u.st.Server && u.st.RestartNeeded {
		p = append(p, prompt{keyExtra, u.tr("btn_restart")})
	}
	if u.st.Room != "" {
		p = append(p, prompt{keyCopy, u.tr("btn_copy_room")})
	}
	u.prompts(p, x, c.H-20, false)
	u.drawNotice(c.W-56, c.H-20, right)
	u.drawStatus()
}

var amber = colour{.93, .76, .32, 1}

// state is the title and the explanation of how things are.
func (u *ui) state() (title, detail string, k colour, beat float64) {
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
	off, on, red := grey(.5), colour{.45, .86, .55, 1}, colour{.86, .2, .2, 1}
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
	case st.Server && st.InMatch:
		return u.tr("st_in_match"), u.count(st.Seen, "dt_player_1", "dt_players"), on, 1.9
	case st.Server && st.Game && st.Online:
		return u.tr("st_all_on"), u.tr("dt_find_all"), on, 1.2
	case st.Server && st.Game:
		return u.tr("st_all_on"), u.tr("dt_find_match") + " " + u.tr("dt_bots", bots), on, 1.2
	case st.Server && st.Online:
		return u.tr("st_srv_on"), u.tr("dt_open_friends") + " " + u.tr("dt_need_game"), on, .9
	case st.Server:
		return u.tr("st_srv_on"), u.tr("dt_need_game") + " " + u.tr("dt_bots", bots), on, .9
	case st.Joined.State == "open":
		return u.tr("st_joined"), u.tr("dt_joined", st.Joined.Name), on, 1.2
	case st.Game:
		return u.tr("st_srv_off"), u.tr("dt_game_open"), amber, 0
	}
	return u.tr("st_ready"), u.tr("dt_ready"), off, 0
}

func (u *ui) drawStatus() {
	c := u.c
	edge := c.W - 56
	name := u.set.PlayerName
	c.text(u.font("sans", 16, false), name, edge, 62, grey(.95), right)
	for i := 0; i < 24; i++ { // a line that fades to the left
		c.line(edge-float64(i+1)*9, 77, edge-float64(i)*9, 77, grey(1).alpha(.75*(1-float64(i)/24)), 1)
	}
	title, detail, k, beat := u.state()
	u.drawPulse(box(edge-216, 90, 216, 44), k, beat)
	f := u.font("tech", 18, false)
	c.text(f, strings.ToUpper(title), edge, 152, grey(.97), right)
	y := 166 + c.para(u.font("sans", 15, false), detail, edge-290, 168, 290, grey(.7), right) + 14

	if n := len(u.st.Requests); n > 0 {
		s := u.tr("wants_in", u.st.Requests[0].Name)
		if n > 1 {
			s = u.tr("want_in", strconv.Itoa(n))
		}
		f := u.font("sans", 15, true)
		w := c.width(f, s)
		c.disc(edge-w-12, y+9, 3, amber.alpha(.45+.55*math.Abs(math.Sin(u.t*2.4))))
		c.text(f, s, edge, y+8, amber, right)
		u.touch(hit{r: box(edge-w-24, y-6, w+24, 28), pointer: pointHand, click: func() { u.enter("host", "ask"+u.st.Requests[0].ID) }})
		y += 36
	}
	room := u.st.Room
	if room == "" {
		room = u.st.Joined.Room
	}
	if room != "" {
		c.text(u.font("tech", 12, false), strings.ToUpper(u.tr("h_room_code")), edge, y+8, grey(.6), right)
		big := u.font("worn", 32, true)
		w := c.width(big, room)
		c.draw(u.strip, box(edge-w-22, y+20, w+44, 46), .95, nil)
		c.text(big, room, edge+3, y+43, grey(.05), right)
		u.touch(hit{r: box(edge-w-22, y+20, w+44, 46), pointer: pointHand, click: u.copyRoom})
		y += 84
	}
	if u.st.Online && len(u.st.Guests) > 0 {
		c.text(u.font("tech", 12, false), strings.ToUpper(u.tr("h_whos_here")), edge, y+8, grey(.6), right)
		y += 30
		for _, g := range u.st.Guests {
			where, good := u.where(g)
			k := grey(.6)
			if good {
				k = colour{.45, .86, .55, 1}
			} else if g.State == "silent" || g.State == "dropped" {
				k = colour{.9, .35, .33, 1}
			}
			w := c.text(u.font("sans", 13, false), where, edge, y, k, right)
			c.text(u.font("sans", 14, true), g.Name, edge-w-12, y, grey(.95), right)
			y += 24
		}
	}
}

func (u *ui) where(g guest) (string, bool) {
	k := map[string]string{"menu": "onde_menu", "room": "onde_room", "match": "onde_match", "queue": "onde_queue", "silent": "onde_silent", "left": "onde_left", "dropped": "onde_dropped"}[g.State]
	if k == "" {
		k = "onde_none"
	}
	s := u.tr(k)
	if g.Since > 0 {
		s += ", " + time.Unix(int64(g.Since), 0).Format("15:04")
	}
	return s, g.State == "menu" || g.State == "queue" || g.State == "room" || g.State == "match"
}

// pulse is one heartbeat, as an electrocardiogram draws it. t goes from 0 to 1.
func pulse(t float64) float64 {
	bump := func(at, width, height float64) float64 { d := (t - at) / width; return height * math.Exp(-d*d) }
	return bump(.18, .035, .13) + bump(.285, .012, -.16) + bump(.32, .013, 1) + bump(.352, .014, -.34) + bump(.55, .05, .22)
}

// drawPulse is the monitor of the server: a line drawn by a point that runs from left to right, over what is left of
// the last pass. No server, no beat.
func (u *ui) drawPulse(r rectf, k colour, beat float64) {
	c := u.c
	x0, w := float64(r.L), float64(r.R-r.L)
	mid, h := float64(r.T)+float64(r.B-r.T)*.66, float64(r.B-r.T)*.62
	for i := 0; i <= 12; i++ {
		x := x0 + w*float64(i)/12
		c.line(x, float64(r.T), x, float64(r.B), grey(1).alpha(.045), 1)
	}
	for i := 0; i <= 3; i++ {
		y := float64(r.T) + float64(r.B-r.T)*float64(i)/3
		c.line(x0, y, x0+w, y, grey(1).alpha(.045), 1)
	}
	const pass = 2.6 // seconds from side to side
	at := func(t float64) float64 {
		if beat == 0 {
			return mid
		}
		return mid - h*pulse(math.Mod(t*beat, 1))
	}
	head := math.Mod(u.t, pass) / pass
	const steps = 150
	px, py := 0.0, 0.0
	for i := 0; i <= steps; i++ {
		p := float64(i) / steps
		age := head - p // of the width, since the point was here
		if age < 0 {
			age++
		}
		x, y := x0+w*p, at(u.t-age*pass+100*pass)
		if a := math.Pow(1-age, 1.6); i > 0 && age < .93 {
			c.line(px, py, x, y, k.alpha(.20*a), 5)
			c.line(px, py, x, y, k.alpha(a), 1.5)
		}
		px, py = x, y
	}
	x, y := x0+w*head, at(u.t+100*pass)
	c.draw(u.glow, box(x-13, y-13, 26, 26), .55, nil)
	c.disc(x, y, 2, grey(1))
}
