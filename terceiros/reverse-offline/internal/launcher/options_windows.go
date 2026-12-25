package launcher

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"reverse-offline/internal/art"
)

const (
	tabMatch = iota
	tabBots
	tabPlayers
	tabGame
	tabOverlay
	tabSystem
)

var tabNames = []string{"h_match", "mn_bots", "tab_plr", "tb_game", "tb_overlay", "tb_system"}

type kind int

const (
	kSection kind = iota
	kChoice       // one of values, ‹ ›
	kSlider       // the same, along a line
	kText         // something to write
	kButton
)

// row is one line of a page of settings. The rows are made again on every frame, from how things are.
type row struct {
	kind   kind
	id     string
	label  string
	desc   string
	pic    string
	extra  string // under the description
	values []string
	at     int
	set    func(int)
	text   string
	limit  int
	commit func(string) bool // false = not good, keep writing
	act    func()
	off    bool
}

var chars = []string{"Random", "Leon", "Claire", "Hunk", "Jill", "Ada", "Chris", "Umber Eyes", "Canine", "Lobo", "Night Howl", "Tundra"}
var minutes = []int{0, 1, 2, 3, 4, 7, 10, 15, 20, 30}
var stages = []string{"map_random", "map_rpd", "map_baker", "map_village", "map_tutorial", "map_training"}
var stagePics = []string{art.Heroes, art.Precinct, art.Baker, art.Village, art.Street, art.Hall}
var overlayKeys = []string{"F5", "F6", "F7", "F8", "F9", "F10", "F11", "off"}

func (u *ui) onOff(id, label, desc string, v *bool) row {
	at := 0
	if *v {
		at = 1
	}
	return row{kind: kChoice, id: id, label: u.tr(label), desc: u.tr(desc), values: []string{u.tr("off"), u.tr("on")}, at: at,
		set: func(i int) { *v = i == 1; u.changed() }}
}

func (u *ui) rows() []row {
	if u.page == "guest" {
		return u.guestRows()
	}
	switch u.tab {
	case tabMatch:
		return u.matchRows()
	case tabBots:
		return u.botRows()
	case tabPlayers:
		return u.playerRows()
	case tabGame:
		return u.gameRows()
	case tabOverlay:
		return u.overlayRows()
	}
	return u.systemRows()
}

func (u *ui) guestRows() []row {
	su := u.st.Setup
	pick := "btn_choose_folder"
	if su.Exe != "" {
		pick = "btn_pick_folder"
	}
	return []row{{label: u.tr("mn_join")},
		{kind: kText, id: "hostip", label: u.tr("lbl_host_ip_guest"), desc: u.tr("hint_guest"), pic: art.Partners, text: u.hostIP, limit: 15,
			commit: func(s string) bool { u.hostIP = u.cleanIP(s); return true }},
		{kind: kButton, id: "folder", label: u.tr(pick), desc: u.tr("src_choose"), extra: su.Exe, act: func() { u.source(true, true) }},
		{kind: kButton, id: "join", label: u.tr("btn_connect"), desc: u.tr("ds_join"), pic: art.Partners, act: u.join}}
}

func (u *ui) cleanIP(s string) string {
	if ip := radminIP(s); ip != "" {
		return ip
	}
	return strings.TrimSpace(s)
}

func (u *ui) matchRows() []row {
	s := &u.set
	recorded := s.Mode == "joiner"
	mode := 0
	if recorded {
		mode = 1
	}
	var maps, durations, tus []string
	for _, k := range stages {
		maps = append(maps, u.tr(k))
	}
	for _, m := range minutes {
		if m == 0 {
			durations = append(durations, u.tr("dur_def"))
		} else {
			durations = append(durations, fmt.Sprintf("%d min", m))
		}
	}
	types := append([]string{""}, u.st.PatchTypes...)
	for _, t := range types {
		n := u.tr("tu_none")
		switch t {
		case "":
		case "MAIN_GAME":
			n = u.tr("tu_main")
		case "PREMASTER":
			n = u.tr("tu_pre")
		default:
			n = strings.Replace(strings.Replace(t, "TITLE_UPDATE_", "Update ", 1), "_", ".", 1)
		}
		if t == u.st.DefaultTU {
			n += " " + u.tr("recommended")
		}
		tus = append(tus, n)
	}
	note := u.tr("bots_note_normal")
	stage := max(0, min(s.Stage, len(stages)-1))
	guests := len(s.Friends)
	fit := max(0, min(s.Bots, 5-guests))
	friends := u.tr("fb_no_bots")
	switch {
	case !s.FriendBots:
	case recorded:
		friends = u.tr("fb_no_friends")
	case fit == 0:
		friends = u.tr("fb_no_room")
	default:
		g := u.tr("the_guests")
		if guests > 0 {
			g = u.count(guests, "n_guest_1", "n_guests")
		}
		friends = u.tr("fb_bots", g, u.count(fit, "n_bot_1", "n_bots"))
	}
	fb := u.onOff("fbots", "lbl_fbots", "", &s.FriendBots)
	fb.desc, fb.pic = friends, art.Partners
	modeNote := u.tr("mode_host")
	if recorded {
		modeNote = u.tr("mode_recorded")
	}
	return []row{{label: u.tr("h_match")},
		{kind: kText, id: "name", label: u.tr("lbl_name"), desc: u.tr("ds_name"), text: s.PlayerName, limit: 16,
			commit: func(t string) bool { s.PlayerName = strings.TrimSpace(t); u.changed(); return true }},
		{kind: kChoice, id: "bots", label: u.tr("lbl_bots"), desc: u.tr("ds_nbots"), pic: art.Fight, values: []string{"1", "2", "3", "4", "5"}, at: max(0, s.Bots-1),
			off: recorded, set: func(i int) { s.Bots = i + 1; u.changed() }},
		{kind: kChoice, id: "map", label: u.tr("lbl_map"), desc: u.tr("note_map") + " " + note, pic: stagePics[stage], values: maps, at: stage,
			set: func(i int) { s.Stage = i; u.changed() }},
		{kind: kChoice, id: "time", label: u.tr("lbl_dur"), desc: u.tr("note_dur") + " " + note, values: durations, at: max(0, slices.Index(minutes, s.MatchMin)),
			set: func(i int) { s.MatchMin = minutes[i]; u.changed() }},
		{label: u.tr("h_with_friends")}, fb,
		{label: u.tr("h_advanced")},
		{kind: kChoice, id: "mode", label: u.tr("lbl_host_mode"), desc: modeNote, values: []string{u.tr("host_you"), u.tr("host_recorded")}, at: mode,
			set: func(i int) { s.Mode = []string{"host", "joiner"}[i]; u.changed() }},
		{kind: kChoice, id: "tu", label: u.tr("lbl_content"), desc: u.tr("hint_content"), values: tus, at: max(0, slices.Index(types, s.TU)),
			set: func(i int) { s.TU = types[i]; u.changed() }}}
}

func (u *ui) botRows() []row {
	s, b := &u.set, &u.set.Bot
	names := []string{u.tr("diff_easy"), u.tr("diff_med"), u.tr("diff_hard")}
	at := slices.IndexFunc(levels, func(l level) bool {
		a := b.level()
		near := func(x, y float64) bool { return math.Abs(x-y) < .001 }
		return near(l.Miss, a.Miss) && near(l.Spread, a.Spread) && near(l.Fire, a.Fire) && near(l.Burst, a.Burst) && near(l.Pause, a.Pause) &&
			near(l.React, a.React) && near(l.Roll, a.Roll)
	})
	if at < 0 {
		names, at = append(names, u.tr("diff_custom")), 3
	}
	r := []row{{label: u.tr("h_diff")},
		{kind: kChoice, id: "level", label: u.tr("h_diff"), desc: u.tr("ds_level"), pic: []string{art.Squad, art.Fight, art.Tyrant, art.Dinner}[at], values: names, at: at,
			set: func(i int) {
				if i < len(levels) {
					b.setLevel(levels[i])
					u.changed()
				}
			}},
		{label: u.tr("h_who_plays")}}
	n := max(1, s.Bots)
	if s.Mode == "joiner" {
		n = 1
	}
	var unknown []string
	for _, c := range chars[1:] {
		if !slices.Contains(u.st.KnownChars, c) {
			unknown = append(unknown, c)
		}
	}
	note := ""
	if len(unknown) > 0 {
		note = u.tr("chars_unknown", strings.Join(unknown, ", "))
	}
	who := append([]string{u.tr("char_random")}, chars[1:]...)
	for i := 0; i < n && i < len(s.BotNames) && i < len(s.BotChars); i++ {
		r = append(r, row{kind: kText, id: fmt.Sprint("bn", i), label: fmt.Sprintf("Bot %d", i+1), desc: u.tr("ds_botname"), text: s.BotNames[i], limit: 16,
			commit: func(t string) bool { s.BotNames[i] = strings.TrimSpace(t); u.changed(); return true }},
			row{kind: kChoice, id: fmt.Sprint("bc", i), label: u.tr("lbl_char"), desc: u.tr("ds_char"), extra: note, values: who,
				at: max(0, slices.Index(chars, s.BotChars[i])), set: func(k int) { s.BotChars[i] = chars[k]; u.changed() }})
	}
	r = append(r, row{label: u.tr("h_behavior")}, u.onOff("shoot", "chk_shoot", "ds_shoot", &b.Shoot), u.onOff("move", "chk_move_shoot", "ds_move", &b.MoveShoot),
		u.onOff("ammo", "chk_inf_ammo", "ds_ammo", &b.InfiniteAmmo), u.onOff("creature", "chk_creature", "ds_creature", &b.Creature), row{label: u.tr("sum_fine")})
	pct := func(v float64) string { return fmt.Sprintf("%.0f%%", v*100) }
	unit := func(digits int, s string) func(float64) string {
		return func(v float64) string { return u.number(v, digits) + s }
	}
	set := func(p *float64) func(float64) { return func(v float64) { *p = v } }
	for _, f := range []struct {
		id           string
		v            float64
		lo, hi, step float64
		show         func(float64) string
		set          func(float64)
	}{
		{"fino_miss", b.Miss, 0, 1, .05, pct, set(&b.Miss)},
		{"fino_spread", b.Spread, 0, 3, .05, unit(2, " m"), set(&b.Spread)},
		{"fino_fire", b.FireRate, 1, 12, .5, unit(1, ""), set(&b.FireRate)},
		{"fino_burst", b.Burst[1], 1, 12, 1, func(v float64) string { return fmt.Sprintf("%.0f – %.0f", max(1, math.Floor(v/2)), v) }, func(v float64) { b.Burst = [2]float64{1, v} }},
		{"fino_pause", b.BurstPause[0], .3, 6, .1, func(v float64) string { return u.number(v, 1) + " – " + u.number(v*2.5, 1) + " s" }, func(v float64) { b.BurstPause = [2]float64{v, 0} }},
		{"fino_range", b.Range, 5, 50, 1, unit(0, " m"), set(&b.Range)},
		{"fino_react", b.Reaction[0], .2, 3, .1, func(v float64) string { return u.number(v, 1) + " – " + u.number(v+.4, 1) + " s" }, func(v float64) { b.Reaction = [2]float64{v, v + .4} }},
		{"fino_speed", b.Speed, 1.5, 5, .1, unit(1, " m/s"), set(&b.Speed)},
		{"fino_aim", b.AimSpeed, .5, 4, .1, unit(1, " m/s"), set(&b.AimSpeed)},
		{"fino_near", b.Near, 2, 25, 1, unit(0, " m"), set(&b.Near)},
		{"fino_far", b.Far, 4, 35, 1, unit(0, " m"), set(&b.Far)},
		{"fino_roll", b.Roll, 0, 1, .05, pct, set(&b.Roll)},
	} {
		steps := int(math.Round((f.hi - f.lo) / f.step))
		at := max(0, min(steps, int(math.Round((f.v-f.lo)/f.step))))
		values := make([]string, steps+1)
		values[at] = f.show(f.v)
		r = append(r, row{kind: kSlider, id: f.id, label: u.tr(f.id), desc: u.tr("ds_fine"), values: values, at: at, set: func(i int) {
			f.set(math.Round((f.lo+float64(i)*f.step)*100) / 100)
			u.changed()
		}})
	}
	return r
}

func (u *ui) playerRows() []row {
	s := &u.set
	mine, about := u.address(), u.tr("hint_radmin_on")
	if mine == "" {
		mine, about = "—", u.tr("hint_radmin_off")
	}
	no := u.st.Radmin == ""
	invite := u.tr("inv_no_radmin")
	if !no {
		invite = strings.ReplaceAll(u.invite(), "\r", "")
	}
	r := []row{{label: u.tr("h_host_ip")},
		{kind: kButton, id: "ip", label: u.tr("btn_copy_ip"), desc: about, text: mine, off: no, act: func() { u.copy(u.address()) }},
		{kind: kButton, id: "invite", label: u.tr("btn_copy_invite"), desc: u.tr("hint_invite"), extra: invite, off: no, act: func() { u.copy(u.invite()) }},
		{kind: kButton, id: "steamopt", label: u.tr("btn_copy_steam"), desc: u.tr("ds_steamopt"), extra: u.steamOption(), off: no, act: func() { u.copy(u.steamOption()) }}}
	for i := 0; i <= len(s.Friends) && i < 5; i++ {
		f := friend{}
		if i < len(s.Friends) {
			f = s.Friends[i]
		}
		r = append(r, row{label: fmt.Sprintf("%s %d", u.tr("lbl_player"), i+1)},
			row{kind: kText, id: fmt.Sprint("fi", i), label: u.tr("lbl_radmin_ip"), desc: u.tr("hint_player_list"), extra: u.tr("ds_friendip"), text: f.IP, limit: 15,
				commit: func(t string) bool { return u.setFriend(i, t) }},
			row{kind: kText, id: fmt.Sprint("fn", i), label: u.tr("lbl_pname"), desc: u.tr("ds_friendname"), text: f.Name, limit: 16, off: f.IP == "",
				commit: func(t string) bool { s.Friends[i].Name = strings.TrimSpace(t); u.changed(); return true }})
	}
	return r
}

func (u *ui) setFriend(i int, t string) bool {
	s := &u.set
	list := slices.Clone(s.Friends)
	switch ip := u.cleanIP(t); {
	case ip == "" && i < len(list):
		list = slices.Delete(list, i, i+1)
	case ip == "":
		return true
	case radminIP(ip) == "":
		u.tell(u.tr("bad_ip"))
		return false
	case ip == u.st.Radmin:
		u.tell(u.tr("own_ip"))
		return false
	case i < len(list):
		list[i].IP = ip
	default:
		list = append(list, friend{IP: ip, Name: fmt.Sprintf("%s %d", u.tr("lbl_player"), i+1)})
	}
	s.Friends = list
	u.changed()
	return true
}

func (u *ui) gameRows() []row {
	su := u.st.Setup
	at, about := 0, u.tr("src_note_steam")
	if su.External {
		at, about = 1, su.Exe
		if about == "" {
			about = u.tr("src_choose")
		}
	}
	r := []row{{label: u.tr("tb_game")},
		{kind: kChoice, id: "source", label: u.tr("lbl_source"), desc: u.tr("ds_source"), extra: about, values: []string{u.tr("src_steam"), u.tr("src_ext")}, at: at,
			off: u.st.Game, set: func(i int) { u.source(i == 1, false) }}}
	if su.External {
		k := "btn_choose_folder"
		if su.Exe != "" {
			k = "btn_pick_folder"
		}
		r = append(r, row{kind: kButton, id: "folder", label: u.tr(k), desc: u.tr("src_choose"), extra: su.Exe, off: u.st.Game, act: func() { u.source(true, true) }})
	} else if su.Game == "" {
		r = append(r, row{kind: kButton, id: "install", label: u.tr("btn_steam_install"), desc: u.tr("hint_install"), act: u.steamInstall})
	}
	maxLabel, maxText := "btn_max_on", "max_off_steam"
	if su.External {
		maxText = "max_off_ext"
	}
	if u.st.Maxed {
		maxLabel, maxText = "btn_max_off", "max_on"
	}
	r = append(r, row{label: u.tr("h_max_account")},
		row{kind: kButton, id: "max", label: u.tr(maxLabel), desc: u.tr(maxText), extra: u.tr("hint_achievements"), pic: art.Fire, off: su.Game == "", act: func() { u.maxAccount(!u.st.Maxed) }})
	if su.Supported && su.Game != "" {
		k, d := "btn_shortcut_create", "su_no"
		if su.Shortcut {
			k, d = "btn_shortcut_remove", "su_has"
		}
		r = append(r, row{label: u.tr("h_shortcut")}, row{kind: kButton, id: "shortcut", label: u.tr(k), desc: u.tr(d), act: func() { u.shortcut(!su.Shortcut) }})
	}
	return r
}

func (u *ui) overlayRows() []row {
	s := &u.set
	var names []string
	for _, k := range overlayKeys {
		switch k {
		case "F8":
			k += u.tr("key_default")
		case "off":
			k = u.tr("key_off")
		}
		names = append(names, k)
	}
	loud := !s.OverlayQuiet
	quiet := u.onOff("toasts", "chk_toasts", "ds_toasts", &loud)
	quiet.set = func(i int) { s.OverlayQuiet = i == 0; u.changed() }
	return []row{{label: u.tr("h_overlay")},
		{kind: kChoice, id: "okey", label: u.tr("lbl_hotkey"), desc: u.tr("hint_overlay"), extra: strings.TrimSpace(u.tr("hint_hotkey") + "\n\n" + u.backend(u.st.OverlayProblem)),
			pic: art.Heroes, values: names, at: max(0, slices.Index(overlayKeys, s.OverlayKey)), set: func(i int) { s.OverlayKey = overlayKeys[i]; u.changed() }},
		quiet,
		{kind: kButton, id: "preview", label: u.tr("btn_preview"), desc: u.tr("ds_preview"), act: func() { u.do("overlay", nil, "", nil) }}}
}

func (u *ui) systemRows() []row {
	langs := []string{"pt", "en", "es"}
	r := []row{{label: u.tr("tb_system")},
		{kind: kChoice, id: "lang", label: u.tr("lbl_lang"), desc: u.tr("ds_lang"), values: []string{"Português", "English", "Español"}, at: max(0, slices.Index(langs, u.lang)),
			set: func(i int) { u.lang, u.set.Lang = langs[i], langs[i]; u.changed() }},
		{label: u.tr("h_test")},
		{kind: kButton, id: "test", label: u.tr("btn_test"), desc: u.tr("hint_test"), act: u.test},
		{kind: kButton, id: "log", label: u.tr("sum_tech_log"), desc: u.tr("ds_log"), act: u.log}}
	if (u.fw.Rules > 0 || u.fw.Wide > 0) && !u.st.Online {
		k := "fw_leftover"
		if u.fw.Wide > 0 {
			k = "fw_wide"
		}
		r = append(r, row{label: u.tr("h_firewall")}, row{kind: kButton, id: "fw", label: u.tr("btn_clean_rules"), desc: u.tr(k), extra: u.tr("hint_firewall"), act: u.clearFirewall})
	}
	return append(r, row{label: u.tr("h_about")},
		row{kind: kButton, id: "about", label: "RE:Nascido", desc: u.tr("footer"), pic: art.Heroes, act: func() { u.read("RE:Nascido", []readLine{{text: u.tr("footer")}}) }})
}

// ---- moving around

func (u *ui) place() string {
	if u.page == "guest" {
		return "guest"
	}
	return fmt.Sprint("tab", u.tab)
}

// chosen is the row in use, never a section title.
func (u *ui) chosen(rows []row) int {
	i := min(u.sel[u.place()], len(rows)-1)
	for i < len(rows)-1 && rows[i].kind == kSection {
		i++
	}
	u.sel[u.place()] = i
	return i
}

func (u *ui) setTab(n int) {
	if n = max(0, min(n, len(tabNames)-1)); n != u.tab {
		u.endEdit(true)
		u.tab, u.tabAt, u.scroll, u.reveal = n, u.t, 0, true
		if n == tabSystem {
			u.firewall()
		}
	}
}

func (u *ui) rowKey(k int) {
	rows := u.rows()
	i := u.chosen(rows)
	r := rows[i]
	move := func(d int) {
		for n := i + d; n >= 0 && n < len(rows); n += d {
			if rows[n].kind != kSection {
				u.sel[u.place()], u.selAt, u.reveal = n, u.t, true
				return
			}
		}
		if d < 0 {
			u.scroll = 0
		}
	}
	switch k {
	case keyUp:
		move(-1)
	case keyDown:
		move(1)
	case keyPrev, keyNext:
		if u.page == "options" {
			u.setTab(u.tab + map[int]int{keyPrev: -1, keyNext: 1}[k])
		}
	case keyLeft:
		u.turn(r, -1)
	case keyRight:
		u.turn(r, 1)
	case keyOK:
		u.use(r)
	case keyBack:
		u.goTo(func() { u.page = "" })
	}
}

func (u *ui) turn(r row, d int) {
	if n := len(r.values); !r.off && n > 0 {
		to := r.at + d
		if r.kind == kChoice {
			to = (to + n) % n
		}
		if to >= 0 && to < n {
			r.set(to)
		}
	}
}

func (u *ui) use(r row) {
	switch {
	case r.off:
	case r.kind == kChoice:
		u.turn(r, 1)
	case r.kind == kText:
		u.edit, u.buf, u.selAt = r.id, []rune(r.text), u.t
	case r.kind == kButton:
		r.act()
	}
}

// ---- writing

func (u *ui) editRow() (row, bool) {
	if u.page == "" || u.page == "read" {
		return row{}, false
	}
	for _, r := range u.rows() {
		if r.id == u.edit {
			return r, true
		}
	}
	return row{}, false
}

func (u *ui) endEdit(keep bool) {
	if u.edit == "" {
		return
	}
	r, ok := u.editRow()
	if ok && keep && string(u.buf) != r.text && !r.commit(string(u.buf)) {
		return
	}
	u.edit = ""
}

func (u *ui) editKey(vk int, ctrl bool) {
	if u.box != nil { // a message about what was written
		if vk == 0x0D || vk == 0x1B {
			u.key(keyOK)
		}
		return
	}
	switch {
	case vk == 0x0D:
		u.endEdit(true)
	case vk == 0x1B:
		u.endEdit(false)
	case vk == 0x26, vk == 0x28, vk == 0x09:
		if u.endEdit(true); u.edit == "" {
			u.rowKey(map[bool]int{true: keyUp, false: keyDown}[vk == 0x26])
		}
	case vk == 0x08 && ctrl:
		u.buf = nil
	case vk == 0x08 && len(u.buf) > 0:
		u.buf = u.buf[:len(u.buf)-1]
	case vk == 'V' && ctrl:
		s := u.w.pasted()
		if ip := radminIP(s); ip != "" && (u.edit == "hostip" || strings.HasPrefix(u.edit, "fi")) { // from a whole invite
			u.buf = []rune(ip)
			return
		}
		for _, c := range s {
			u.typed(c)
		}
	}
	u.selAt = u.t
}

func (u *ui) typed(c rune) {
	if u.edit == "" || u.box != nil || c < 32 || c >= 127 && c < 160 || c >= 0xD800 && c < 0xE000 {
		return
	}
	if r, ok := u.editRow(); ok && len(u.buf) < r.limit {
		u.buf = append(u.buf, c)
	}
}

// ---- drawing

const (
	rowHeight     = 34.0
	sectionHeight = 28.0
	listTop       = 134.0
)

func height(rows []row, i int) float64 {
	if rows[i].kind != kSection {
		return rowHeight
	}
	if i == 0 {
		return sectionHeight + 8
	}
	return sectionHeight + 22
}

func (u *ui) drawOptions() {
	c := u.c
	c.fill(box(0, 0, c.W, c.H), colour{.008, .008, .01, 1})
	c.draw(u.foot, box(0, 0, c.W, 90), .8, nil)
	lx := max(56, (c.W-1168)/2)
	title := "tab_set"
	if u.page == "guest" {
		title = "mn_join"
	}
	c.text(u.font("tech", 25, true), strings.ToUpper(u.tr(title)), lx, 48, grey(.95), left)

	// how the server is, small, where the game shows the points
	st, _, k, beat := u.state()
	w := c.text(u.font("tech", 13, true), strings.ToUpper(st), c.W-lx, 60, grey(.85), right)
	u.drawPulse(box(c.W-lx-w-104, 48, 92, 24), k, beat)

	if u.page == "options" {
		u.drawTabs(lx)
	}
	rows := u.rows()
	sel := u.chosen(rows)
	bottom := c.H - 84
	in := ease((u.t - u.tabAt) / .25)
	fade := c.fade
	c.fade = fade * in

	lw := min(c.W*.5, 600)
	total, selTop := 0.0, 0.0
	for i := range rows {
		if i == sel {
			selTop = total
		}
		total += height(rows, i)
	}
	room := bottom - listTop
	if u.reveal {
		want := u.scroll
		if selTop-sectionHeight-26 < want {
			want = selTop - sectionHeight - 26
		} else if selTop+rowHeight+12 > want+room {
			want = selTop + rowHeight + 12 - room
		}
		u.scroll += (want - u.scroll) * min(1, u.dt*18)
	}
	u.scroll = max(0, min(u.scroll, total-room))
	c.clip(box(lx-24, listTop-6, lw+44, room+12), func() {
		y := listTop - u.scroll
		for i, r := range rows {
			h := height(rows, i)
			if y+h > listTop-40 && y < bottom+40 {
				u.drawRow(r, i, i == sel, lx, y+h-map[bool]float64{true: sectionHeight + 4, false: rowHeight}[r.kind == kSection], lw)
			}
			y += h
		}
	})
	if total > room { // where in the list we are
		x := lx + lw + 16
		c.line(x, listTop, x, bottom, grey(1).alpha(.12), 1)
		h := room * room / total
		c.fill(box(x-1.5, listTop+(room-h)*u.scroll/(total-room), 3, h), grey(.75))
	}

	r := rows[sel]
	rx := lx + lw + 52
	rw := c.W - lx - rx
	y := listTop + 6.0
	c.text(u.font("sans", 17, true), c.fit(u.font("sans", 17, true), r.label, rw), rx, y+4, grey(.97), left)
	y += 24
	if p := u.preview(r.pic); p != nil {
		h := rw * float64(p.src.H) / float64(p.src.W)
		c.draw(p, box(rx, y, rw, h), 1, nil)
		c.outline(box(rx, y, rw, h), grey(1).alpha(.22), 1)
		y += h + 16
	}
	y += c.para(u.font("sans", 14, false), r.desc, rx, y, rw, grey(.8), left) + 14
	if r.extra != "" {
		c.clip(box(rx, y, rw, max(0, bottom-y)), func() { c.para(u.font("sans", 13, false), r.extra, rx, y, rw, grey(.52), left) })
	}
	c.fade = fade

	// the keys that work here
	var p []prompt
	switch {
	case u.edit != "":
		p = []prompt{{keyOK, u.tr("pr_done")}, {keyBack, u.tr("pr_cancel")}}
	default:
		ok := map[kind]string{kChoice: "pr_change", kSlider: "pr_change", kText: "pr_write", kButton: "pr_ok"}[r.kind]
		p = []prompt{{keyOK, u.tr(ok)}}
		if r.kind == kSlider || r.off {
			p = nil
		}
		if u.st.Server && u.st.RestartNeeded {
			p = append(p, prompt{keyExtra, u.tr("btn_restart")})
		}
		p = append(p, prompt{keyBack, u.tr("pr_back")})
	}
	u.prompts(p, c.W/2, c.H-32, true)
	if u.t-u.noteAt < 7 && u.notice != "" {
		u.drawNotice(c.W/2, c.H-60, centre)
	} else if u.st.Server && u.st.RestartNeeded {
		c.text(u.font("sans", 13.5, false), u.tr("bar_restart"), c.W/2, c.H-60, colour{.93, .76, .32, 1}, centre)
	}
}

func (u *ui) drawTabs(lx float64) {
	c := u.c
	y := 96.0
	c.line(lx, y+16, c.W-lx, y+16, grey(1).alpha(.22), 1)
	x := lx
	from := x
	x += u.cap(keyPrev, x, y) + 12
	u.touch(hit{r: box(from-4, y-14, x-from, 28), pointer: pointHand, click: func() { u.key(keyPrev) }})
	for i, n := range tabNames {
		on := i == u.tab
		f := u.font("tech", 14.5, on)
		s := strings.ToUpper(u.tr(n))
		w := c.width(u.font("tech", 14.5, true), s) + 38
		r := box(x, y-16, w, 32)
		k := grey(.52)
		if on {
			k = grey(1)
			t := ease((u.t - u.tabAt) / .3)
			c.clip(box(x, y-16, w, 33), func() { c.draw(u.glow, box(x+w*.5-w*.7*t, y+2, w*1.4*t, 28), .5, nil) })
			c.fill(box(x+w/2-w/2*t, y+15, w*t, 2), grey(1))
		} else if u.over(r) {
			k = grey(.85)
		}
		c.text(f, s, x+w/2, y, k, centre)
		x += w
		c.line(x, y-7, x, y+7, grey(1).alpha(.18), 1)
		u.touch(hit{r: r, pointer: pointHand, click: func() { u.setTab(i) }})
	}
	x += 12
	w := u.cap(keyNext, x, y)
	u.touch(hit{r: box(x-4, y-14, w+8, 28), pointer: pointHand, click: func() { u.key(keyNext) }})
}

func (u *ui) drawRow(r row, i int, on bool, x, y, w float64) {
	c := u.c
	if r.kind == kSection {
		c.draw(u.section, box(x, y, w*.62, sectionHeight-3), 1, nil)
		c.text(u.font("sans", 13, true), r.label, x+13, y+sectionHeight/2-2, grey(.82), left)
		return
	}
	area := box(x, y, w, rowHeight-3)
	mid := y + (rowHeight-3)/2
	c.line(x, y+rowHeight-1.5, x+w, y+rowHeight-1.5, grey(1).alpha(.08), 1)
	k, v := grey(.72), grey(.72)
	if on {
		u.focusRow(area)
		k, v = grey(1), grey(1)
	}
	if r.off {
		k, v = k.alpha(.38), v.alpha(.38)
	}
	choose := func() {
		if u.sel[u.place()] != i {
			u.sel[u.place()], u.selAt = i, u.t
		}
	}
	u.touch(hit{r: area, pointer: pointHand, hover: func() {
		if u.edit == "" {
			choose()
		}
	}, click: func() {
		if u.edit == r.id && r.id != "" {
			return
		}
		if u.endEdit(true); u.edit != "" {
			return
		}
		choose()
		u.reveal = false
		if r.kind == kText || r.kind == kButton {
			u.use(r)
		}
	}})
	f := u.font("sans", 14.5, on)
	half := x + w*.5
	switch r.kind {
	case kButton:
		c.text(f, c.fit(f, r.label, w*.62), x+16, mid, k, left)
		if r.text != "" {
			c.text(u.font("sans", 14.5, false), r.text, x+w-44, mid, v, right)
		}
		for _, d := range []float64{0, 5} { // it leads somewhere
			c.line(x+w-26+d, mid-4, x+w-22+d, mid, v, 1.3)
			c.line(x+w-26+d, mid+4, x+w-22+d, mid, v, 1.3)
		}
		return
	case kText:
		c.text(f, c.fit(f, r.label, w*.45), x+16, mid, k, left)
		field := box(half, y+5, w*.5-16, rowHeight-13)
		if u.edit == r.id {
			c.fill(field, grey(0).alpha(.8))
			c.outline(field, grey(1).alpha(.7), 1)
			s := string(u.buf)
			tf := u.font("sans", 14.5, false)
			tw := c.text(tf, s, half+w*.25-8, mid, grey(1), centre)
			if math.Mod(u.t-u.selAt, 1) < .55 {
				cx := half + w*.25 - 8 + tw/2 + 1.5
				c.line(cx, mid-8, cx, mid+8, grey(1), 1.2)
			}
			u.touch(hit{r: area, pointer: pointText})
			return
		}
		s, tk := r.text, v
		if s == "" {
			s, tk = u.tr("empty"), v.alpha(.5)
		}
		c.text(u.font("sans", 14.5, false), s, half+w*.25-8, mid, tk, centre)
		c.line(half+30, y+rowHeight-9, half+w*.5-46, y+rowHeight-9, v.alpha(.25), 1)
		return
	}
	c.text(f, c.fit(f, r.label, w*.45), x+16, mid, k, left)
	lo, hi := half+14, x+w-22
	arrow := func(ax, d float64, step int) {
		live := r.kind == kChoice || step < 0 && r.at > 0 || step > 0 && r.at < len(r.values)-1
		ak := v
		if !live {
			ak = v.alpha(.25)
		}
		c.line(ax-d, mid-4.5, ax+d, mid, ak, 1.4)
		c.line(ax+d, mid, ax-d, mid+4.5, ak, 1.4)
		if !r.off {
			u.touch(hit{r: box(ax-17, y, 34, rowHeight-3), pointer: pointHand, hover: choose, click: func() {
				u.endEdit(true)
				choose()
				u.turn(r, step)
			}})
		}
	}
	vf := u.font("sans", 14, on)
	c.text(vf, c.fit(vf, r.values[r.at], hi-lo-44), (lo+hi)/2, mid-3, v, centre)
	// one mark for each value, the one in use lit
	a, b := lo+22, hi-22
	n := float64(len(r.values))
	if r.kind == kChoice {
		if want := n * 22; want < b-a {
			a, b = (lo+hi)/2-want/2, (lo+hi)/2+want/2
		}
	}
	gap := 3.0
	if n > 24 {
		gap = 1.2
	}
	each := (b - a) / n
	for i := range r.values {
		lit := i == r.at || r.kind == kSlider && i < r.at
		h, m := 1.5, v.alpha(.22)
		if lit {
			m = v.alpha(.8)
		}
		if i == r.at {
			h, m = 2.5, v
		}
		c.fill(box(a+each*float64(i)+gap/2, y+rowHeight-9-h/2, each-gap, h), m)
	}
	if r.kind == kSlider && !r.off {
		u.touch(hit{r: box(a, y+16, b-a, 16), pointer: pointHand, hover: choose, drag: func(mx float64) {
			choose()
			if to := max(0, min(len(r.values)-1, int((mx-a)/each))); true {
				r.set(to)
			}
		}})
	}
	arrow(lo+4, -4, -1)
	arrow(hi-4, 4, 1)
}

func (u *ui) drawRead() {
	c := u.c
	c.fill(box(0, 0, c.W, c.H), colour{.008, .008, .01, 1})
	c.draw(u.foot, box(0, 0, c.W, 90), .8, nil)
	lx := max(56, (c.W-1168)/2)
	c.text(u.font("tech", 25, true), strings.ToUpper(u.head), lx, 48, grey(.95), left)
	c.line(lx, 76, c.W-lx, 76, grey(1).alpha(.22), 1)
	bottom := c.H - 60
	w := c.W - 2*lx
	total := 0.0
	c.clip(box(0, 84, c.W, bottom-84), func() {
		y := 100 - u.scroll
		for _, l := range u.lines {
			x, tw := lx, w
			h := 0.0
			if l.name != "" {
				k := map[string]colour{"ok": {.45, .86, .55, 1}, "warn": {.93, .76, .32, 1}, "bad": {.9, .3, .3, 1}}[l.mark]
				c.disc(lx+7, y+14, 4, k)
				h = c.para(u.font("sans", 15, true), l.name, lx+28, y+4, 230, grey(.96), left)
				x, tw = lx+280, w-280
			}
			h = max(h, c.para(u.font("sans", 14, false), l.text, x, y+4, tw, grey(.78), left)) + 14
			if l.name != "" {
				c.line(lx, y+h, lx+w, y+h, grey(1).alpha(.08), 1)
				h += 8
			}
			y += h
			total += h
		}
	})
	u.scroll = max(0, min(u.scroll, total+30-(bottom-84)))
	u.prompts([]prompt{{keyBack, u.tr("pr_back")}}, c.W/2, c.H-32, true)
}
