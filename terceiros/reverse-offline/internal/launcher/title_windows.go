package launcher

import (
	"math"
	"strings"
	"time"

	"reverse-offline/internal/art"
)

type item struct {
	id, desc string
	dim      bool
	act      func()
}

func (u *ui) items() []item {
	if u.menu == "play" {
		dim := u.known && u.st.Setup.Game == ""
		l := []item{{"btn_play_bots", "ds_bots", dim, u.playBots}, {"btn_play_friends", "ds_friends", dim, u.playFriends},
			{"mn_join", "ds_join", false, func() { u.open("guest", 0) }}}
		switch {
		case u.st.Online:
			return append(l, item{"btn_close_friends", "ds_stop", false, u.stopServer})
		case u.st.Server:
			return append(l, item{"btn_stop", "ds_stop", false, u.stopServer})
		}
		return append(l, item{"btn_start", "ds_start", false, func() { u.do("start", u.set.body(), "", nil) }})
	}
	return []item{{"tab_play", "ds_play", false, func() { u.toMenu("play") }},
		{"tab_plr", "ds_players", false, func() { u.open("options", tabPlayers) }},
		{"mn_bots", "ds_mbots", false, func() { u.open("options", tabBots) }},
		{"tab_set", "ds_options", false, func() { u.open("options", tabMatch) }},
		{"mn_quit", "ds_quit", false, u.askQuit}}
}

func (u *ui) toMenu(m string) {
	u.menu, u.menuAt, u.selAt = m, u.t, u.t
	if m == "play" {
		u.sel[m] = 0
	}
	u.setScene(map[string]string{"main": art.Heroes, "play": art.Street}[m])
}

// open goes to a page of settings.
func (u *ui) open(page string, tab int) {
	u.goTo(func() { u.page, u.tab, u.tabAt, u.scroll, u.reveal = page, tab, u.t, 0, true })
}

func (u *ui) titleKey(k int) {
	l := u.items()
	n := min(u.sel[u.menu], len(l)-1)
	switch k {
	case keyUp:
		n = (n + len(l) - 1) % len(l)
	case keyDown:
		n = (n + 1) % len(l)
	case keyOK:
		if u.known {
			l[n].act()
		}
		return
	case keyBack:
		if u.menu != "main" {
			u.toMenu("main")
		} else {
			u.askQuit()
		}
		return
	default:
		return
	}
	u.sel[u.menu], u.selAt = n, u.t
}

func (u *ui) drawTitle() {
	c := u.c
	u.drawBackdrop()

	// the worn film lines and the logo
	x := c.W * .118
	top := c.H * .27
	flick := .82 + .18*math.Sin(u.t*9)*math.Sin(u.t*2.3)
	c.draw(u.scratchV, box(c.W*.06-11, 14, 22, c.H*.95), flick, nil)
	c.draw(u.scratchH, box(c.W*.06+16, top-38, 440, 15), .9*flick, nil)
	if u.logo != nil {
		c.draw(u.logo, box(x-4, top-14, 392, 392*float64(u.logo.src.H)/float64(u.logo.src.W)), 1, nil)
	}

	l := u.items()
	sel := min(u.sel[u.menu], len(l)-1)
	in := ease((u.t - u.menuAt) / .28)
	y := top + 150
	c.dx = -16 * (1 - in)
	fade := c.fade
	c.fade = fade * in
	if u.menu == "play" { // the name of the menu, on a strip of torn tape
		f := u.font("serif", 17, true)
		f.space = 2
		name := strings.ToLower(u.tr("tab_play")) + ";"
		w := c.width(f, name) + 44
		c.draw(u.strip, box(x-20, y-17, w, 30), .95, &rectf{0, 0, 900, 96})
		c.text(f, name, x+2, y-2, grey(.05), left)
		y += 38
	}
	f := u.font("serif", 18, false)
	for i, it := range l {
		on := i == sel
		s := u.tr(it.id)
		k := grey(.58)
		face := f
		if on {
			face = u.font("serif", 18, true)
			k = grey(1)
			w := max(c.width(face, s)+74, 150)
			t := ease((u.t - u.selAt) / .2)
			c.clip(box(x-22, y-18, w*t, 36), func() { c.draw(u.stroke, box(x-20, y-15, w, 30), .96, nil) })
		}
		if it.dim {
			k = k.alpha(.5)
		}
		c.text(face, s, x, y-1, k, left)
		r := box(x-20, y-16, 330, 32)
		u.touch(hit{r: r, pointer: pointHand, hover: func() {
			if u.sel[u.menu] != i {
				u.sel[u.menu], u.selAt = i, u.t
			}
		}, click: func() {
			u.sel[u.menu] = i
			u.titleKey(keyOK)
		}})
		y += 33
	}
	c.dx, c.fade = 0, fade

	c.text(u.font("sans", 14, false), u.tr(l[sel].desc), x-20, c.H-62, grey(.88).alpha(ease((u.t-u.selAt)/.25)), left)
	p := []prompt{{keyOK, u.tr("pr_ok")}}
	if u.menu != "main" {
		p = append(p, prompt{keyBack, u.tr("pr_back")})
	}
	if u.st.Server && u.st.RestartNeeded {
		p = append(p, prompt{keyExtra, u.tr("btn_restart")})
	}
	if u.st.Room != "" {
		p = append(p, prompt{keyCopy, u.tr("btn_copy_room")})
	}
	u.prompts(p, x-20, c.H-34, false)
	u.drawNotice(c.W-56, c.H-34, right)
	u.drawStatus()
}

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
	off, on, amber, red := grey(.5), colour{.45, .86, .55, 1}, colour{.93, .76, .32, 1}, colour{.86, .2, .2, 1}
	switch {
	case !u.known:
		return u.tr("st_loading"), "", off, 0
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
	case st.Server && st.InMatch:
		return u.tr("st_in_match"), u.count(st.Seen, "dt_player_1", "dt_players"), on, 1.9
	case st.Server && st.Game && st.Online:
		return u.tr("st_all_on"), u.tr("dt_create_room"), on, 1.2
	case st.Server && st.Game:
		return u.tr("st_all_on"), u.tr("dt_find_match") + " " + u.tr("dt_bots", bots), on, 1.2
	case st.Server && st.Online:
		return u.tr("st_srv_on"), u.tr("dt_open_friends") + " " + u.tr("dt_need_game"), on, .9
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
	c.text(u.font("sans", 15, false), name, edge, 62, grey(.95), right)
	for i := 0; i < 24; i++ { // a line that fades to the left
		c.line(edge-float64(i+1)*9, 77, edge-float64(i)*9, 77, grey(1).alpha(.75*(1-float64(i)/24)), 1)
	}
	title, detail, k, beat := u.state()
	u.drawPulse(box(edge-216, 90, 216, 44), k, beat)
	f := u.font("tech", 17, true)
	c.text(f, strings.ToUpper(title), edge, 152, grey(.97), right)
	y := 166 + c.para(u.font("sans", 13, false), detail, edge-290, 166, 290, grey(.7), right) + 14

	if room := u.st.Room; room != "" {
		c.text(u.font("tech", 12, false), strings.ToUpper(u.tr("h_room_code")), edge, y+8, grey(.6), right)
		big := u.font("serif", 32, true)
		big.space = 5
		w := c.width(big, room)
		c.draw(u.strip, box(edge-w-22, y+20, w+44, 46), .95, nil)
		c.text(big, room, edge+3, y+42, grey(.05), right)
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
	k := map[string]string{"menu": "onde_menu", "room": "onde_room", "match": "onde_match", "silent": "onde_silent", "left": "onde_left", "dropped": "onde_dropped"}[g.State]
	if k == "" {
		k = "onde_none"
	}
	s := u.tr(k)
	if g.Since > 0 {
		s += ", " + time.Unix(int64(g.Since), 0).Format("15:04")
	}
	return s, g.State == "menu" || g.State == "room" || g.State == "match"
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
