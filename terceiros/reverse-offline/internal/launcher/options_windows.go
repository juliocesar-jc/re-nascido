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
	if u.part == 0 {
		return r
	}
	if u.part == 1 {
		return []row{{label: u.tr("h_behavior")}, u.onOff("shoot", "chk_shoot", "ds_shoot", &b.Shoot), u.onOff("move", "chk_move_shoot", "ds_move", &b.MoveShoot),
			u.onOff("ammo", "chk_inf_ammo", "ds_ammo", &b.InfiniteAmmo), u.onOff("creature", "chk_creature", "ds_creature", &b.Creature)}
	}
	r = []row{{label: u.tr("sum_fine")}}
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
		{"fino_burst", b.Burst[1], 1, 12, 1, func(v float64) string { return fmt.Sprintf("%.0f–%.0f", max(1, math.Floor(v/2)), v) }, func(v float64) { b.Burst = [2]float64{1, v} }},
		{"fino_pause", b.BurstPause[0], .3, 6, .1, func(v float64) string { return u.number(v, 1) + "–" + u.number(v*2.5, 1) + " s" }, func(v float64) { b.BurstPause = [2]float64{v, 0} }},
		{"fino_range", b.Range, 5, 50, 1, unit(0, " m"), set(&b.Range)},
		{"fino_react", b.Reaction[0], .2, 3, .1, func(v float64) string { return u.number(v, 1) + "–" + u.number(v+.4, 1) + " s" }, func(v float64) { b.Reaction = [2]float64{v, v + .4} }},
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
	if u.parted() {
		return fmt.Sprint("tab", u.tab, "/", u.part)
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
	case keyPartPrev, keyPartNext:
		u.setPart(u.part + map[int]int{keyPartPrev: -1, keyPartNext: 1}[k])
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

// The measures of the options of the game, for a window of 1280 x 720.
const (
	rowHeight     = 45.33
	sectionHeight = 26.7
	listWidth     = 599.0
	pageWidth     = 1138.6
	tabLine       = 98.7
	listTop       = 130.0
	partLine      = 171.3 // under the second row of tabs
)

func height(rows []row, i int) float64 {
	if rows[i].kind != kSection {
		return rowHeight
	}
	if i == 0 {
		return sectionHeight
	}
	return rowHeight
}

// margin is where the page begins.
func (u *ui) margin() float64 { return max(56, (u.c.W-pageWidth)/2) }

func (u *ui) drawHead(title string) float64 {
	c, lx := u.c, u.margin()
	c.fill(box(0, 0, c.W, c.H), colour{0, 0, 0, 1})
	letters := []rune(strings.ToUpper(title)) // written one by one
	letters = letters[:max(0, min(len(letters), int(float64(len(letters))*(u.t-u.pageAt)/.25)+1))]
	c.text(u.font("tech", 25, false), string(letters), lx, 41.3, grey(.97), left)
	c.line(lx, tabLine, c.W-lx, tabLine, grey(.23), 1.3)
	return lx
}

func (u *ui) drawOptions() {
	c := u.c
	title := "tab_set"
	if u.page == "guest" {
		title = "mn_join"
	}
	lx := u.drawHead(u.tr(title))

	// how the server is, small, in the empty corner
	st, _, k, beat := u.state()
	w := c.text(u.font("tech", 14, false), strings.ToUpper(st), c.W-lx, 47, grey(.62), right)
	u.drawPulse(box(c.W-lx-w-104, 35, 92, 24), k, beat)

	if u.page == "options" {
		u.drawTabs(lx)
	}
	rows := u.rows()
	sel := u.chosen(rows)
	bottom := c.H - 83
	listTop, first := listTop, 0.0
	if u.parted() {
		u.drawParts(lx)
		listTop, first = partLine+12.7, 18.7
	}
	in := ease((u.t - u.tabAt) / .25)
	fade := c.fade
	c.fade = fade * in

	lw := min(c.W*.5, listWidth)
	total, selTop := first, 0.0
	for i := range rows {
		if i == sel {
			selTop = total
		}
		total += height(rows, i)
	}
	room := bottom - listTop
	if u.reveal {
		want := u.scroll
		if selTop-rowHeight < want {
			want = selTop - rowHeight
		} else if selTop+rowHeight+1 > want+room {
			want = selTop + rowHeight + 1 - room
		}
		u.scroll += (want - u.scroll) * min(1, u.dt*18)
	}
	u.scroll = max(0, min(u.scroll, total-room))
	open := ease((u.t - max(u.tabAt, u.pageAt)) / .3) // the list unfolds from the left
	c.clip(box(lx-6, listTop-2, (lw+12)*open, room+4), func() {
		y := listTop + first - u.scroll
		for i, r := range rows {
			h := height(rows, i)
			if y+h > listTop-40 && y < bottom+40 {
				u.drawRow(r, i, i == sel, lx, y+h-map[bool]float64{true: sectionHeight, false: rowHeight}[r.kind == kSection], lw)
			}
			y += h
		}
	})
	if total > room { // where in the list we are
		x := lx + lw + 25
		c.line(x, listTop, x, bottom, grey(.29), 1.2)
		h := room * room / total
		c.fill(box(x-2, listTop+(room-h)*u.scroll/(total-room), 4, h), grey(.51))
	}

	r := rows[sel]
	rx := lx + lw + 72.7
	rw := c.W - lx - rx
	y := listTop - .5
	y += c.para(u.font("sans", 17.5, false), r.desc, rx, y, rw, grey(.78), left) + 16
	p := u.preview(r.pic)
	if r.extra != "" {
		limit := bottom - y
		if p != nil {
			limit = max(60, limit-(rw-40)*float64(p.src.H)/float64(p.src.W)-14)
		}
		f := u.font("sans", 16, false)
		h := min(limit, c.layout(f, r.extra, rw, left).h)
		c.clip(box(rx, y, rw, h+2), func() { c.para(f, r.extra, rx, y, rw, grey(.60), left) })
		y += h + 14
	}
	if p != nil {
		y = max(y, listTop+66)
		pw := rw - 40
		ph := pw * float64(p.src.H) / float64(p.src.W)
		if ph > bottom-y {
			ph = max(0, bottom-y)
			pw = ph * float64(p.src.W) / float64(p.src.H)
		}
		pw, ph = min(pw, 427), min(ph, 427*float64(p.src.H)/float64(p.src.W))
		sw, sh := float64(p.src.W), float64(p.src.H) // without its dark edge
		c.draw(p, box(rx+20, y, pw, ph), ease((u.t-u.selAt)/.3), &rectf{float32(sw * .1), float32(sh * .1), float32(sw * .9), float32(sh * .9)})
	}
	c.fade = fade

	// the keys that work here
	var keys []prompt
	switch {
	case u.edit != "":
		keys = []prompt{{keyOK, u.tr("pr_done")}, {keyBack, u.tr("pr_cancel")}}
	default:
		ok := map[kind]string{kChoice: "pr_change", kSlider: "pr_change", kText: "pr_write", kButton: "pr_ok"}[r.kind]
		keys = []prompt{{keyOK, u.tr(ok)}}
		if r.kind == kSlider || r.off {
			keys = nil
		}
		if u.st.Server && u.st.RestartNeeded {
			keys = append(keys, prompt{keyExtra, u.tr("btn_restart")})
		}
		keys = append(keys, prompt{keyBack, u.tr("pr_back")})
	}
	u.prompts(keys, c.W/2, c.H-19.3, true)
	if u.t-u.noteAt < 7 && u.notice != "" {
		u.drawNotice(c.W/2, c.H-55, centre)
	} else if u.st.Server && u.st.RestartNeeded {
		c.text(u.font("sans", 15, false), u.tr("bar_restart"), c.W/2, c.H-55, colour{.93, .76, .32, 1}, centre)
	}
}

func (u *ui) drawTabs(lx float64) {
	c := u.c
	const y, side = 80.0, 61.5
	each := (c.W - 2*lx - 2*side) / float64(len(tabNames))
	for i, k := range []int{keyPrev, keyNext} {
		x := lx
		if i == 1 {
			x = c.W - lx - side
		}
		u.cap(k, x+(side-u.capWidth(k))/2, y)
		u.touch(hit{r: box(x, y-16, side, 32), pointer: pointHand, click: func() { u.key(k) }})
	}
	c.line(lx+side, 66.7, lx+side, 93.3, grey(.30), 1.3)
	for i, n := range tabNames {
		x := lx + side + each*float64(i)
		r, k := box(x, y-16, each, 34), grey(.63)
		mid := x + each/2
		if i == u.tab { // light that rises from the line
			k = grey(1)
			t := ease((u.t - u.tabAt) / .3)
			c.draw(u.rise, box(mid-59*t, tabLine-17, 118*t, 17), 1, nil)
			c.draw(u.shine, box(mid-59*t, tabLine-.7, 118*t, 1.4), 1, nil)
		} else if u.over(r) {
			k = grey(.85)
		}
		f := u.font("tech", 17.5, false)
		s := strings.ToUpper(u.tr(n))
		c.text(f, c.fit(f, s, each-8), mid, y, k, centre)
		c.line(x+each, 66.7, x+each, 93.3, grey(.30), 1.3)
		u.touch(hit{r: r, pointer: pointHand, click: func() { u.setTab(i) }})
	}
}

// parted tells whether the page has a second row of tabs.
func (u *ui) parted() bool { return u.page == "options" && u.tab == tabBots }

var partNames = []string{"h_who_plays", "h_behavior", "sum_fine"}

func (u *ui) setPart(n int) {
	if n = max(0, min(n, len(partNames)-1)); u.parted() && n != u.part {
		u.endEdit(true)
		u.part, u.tabAt, u.scroll, u.reveal = n, u.t, 0, true
	}
}

func (u *ui) drawParts(lx float64) {
	c := u.c
	const y, side = 154.0, 61.5
	each := (listWidth - 2*side) / float64(len(partNames))
	c.line(lx, partLine, lx+listWidth, partLine, grey(.28), 1.2)
	for i, k := range []int{keyPartPrev, keyPartNext} {
		x := lx + float64(i)*(listWidth-side)
		u.cap(k, x+(side-u.capWidth(k))/2, y)
		u.touch(hit{r: box(x, y-16, side, 32), pointer: pointHand, click: func() { u.key(k) }})
	}
	f := u.font("tech", 14.8, false)
	for i, n := range partNames {
		r, k := box(lx+side+each*float64(i), y-16, each, 33), grey(.60)
		mid := lx + side + each*(float64(i)+.5)
		if i == u.part {
			k = grey(.98)
			t := ease((u.t - u.tabAt) / .3)
			c.draw(u.rise, box(mid-50*t, partLine-15, 100*t, 15), 1, nil)
			c.draw(u.shine, box(mid-50*t, partLine-.7, 100*t, 1.4), 1, nil)
		} else if u.over(r) {
			k = grey(.85)
		}
		c.text(f, c.fit(f, u.tr(n), each-6), mid, y, k, centre)
		u.touch(hit{r: r, pointer: pointHand, click: func() { u.setPart(i) }})
	}
}

// drawRow draws a line of the list, with its top left corner at x, y.
func (u *ui) drawRow(r row, i int, on bool, x, y, w float64) {
	c := u.c
	const indent = 20.0
	if r.kind == kSection {
		c.draw(u.section, box(x, y, 271.4, sectionHeight), 1, nil)
		c.line(x, y+sectionHeight, x+w, y+sectionHeight, grey(.14), 1)
		c.text(u.font("tech", 16.4, false), r.label, x+8, y+sectionHeight/2+.5, grey(.55), left)
		return
	}
	area := box(x, y, w, rowHeight)
	mid := y + rowHeight/2
	c.line(x, y+rowHeight, x+w, y+rowHeight, grey(.145), 1)
	k := grey(.75)
	if on {
		u.focusRow(area)
		k = grey(1)
	}
	if r.off {
		k = k.alpha(.45)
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
	f := u.font("sans", 16.3, true)
	label := func(room float64) { c.text(f, c.fit(f, r.label, room), x+indent, mid, k, left) }
	arrow := func(ax, d float64, step int) {
		ak := grey(.64)
		if live := r.kind == kChoice || step < 0 && r.at > 0 || step > 0 && r.at < len(r.values)-1; !live {
			ak = grey(.25)
		}
		c.line(ax-d, mid-4.35, ax+d, mid+.3, ak, 1.35)
		c.line(ax+d, mid-.3, ax-d, mid+4.35, ak, 1.35)
		if !r.off {
			u.touch(hit{r: box(ax-17, y, 34, rowHeight), pointer: pointHand, hover: choose, click: func() {
				u.endEdit(true)
				choose()
				u.turn(r, step)
			}})
		}
	}
	centreX := x + w*.7665
	switch r.kind {
	case kButton:
		label(w * .68)
		if r.text != "" {
			c.text(f, r.text, x+w-50, mid, k, right)
		}
		// a frame with an arrow going out of it
		a, b := x+w-35.6, mid-7.4
		for _, l := range [][4]float64{{7.3, 1.5, 0, 1.5}, {1, 1.5, 1, 16}, {0, 16, 15, 16}, {15, 16.9, 15, 9.5}, {8, 8, 15.6, .9}, {9.6, 0, 16.7, 0}, {16, 0, 16, 7}} {
			c.line(a+l[0], b+l[1]-1, a+l[2], b+l[3]-1, k, 1.9)
		}
		return
	case kText:
		label(w * .50)
		s, tk := r.text, k
		if u.edit == r.id {
			field := box(centreX-118, y+7, 236, rowHeight-14)
			c.fill(field, grey(0).alpha(.85))
			c.outline(field, grey(1).alpha(.6), 1)
			tw := c.text(f, string(u.buf), centreX, mid, grey(1), centre)
			if math.Mod(u.t-u.selAt, 1) < .55 {
				c.line(centreX+tw/2+1.5, mid-8, centreX+tw/2+1.5, mid+8, grey(1), 1.2)
			}
			u.touch(hit{r: area, pointer: pointText})
			return
		}
		if s == "" {
			s, tk = u.tr("empty"), k.alpha(.5)
		}
		c.text(f, s, centreX, mid, tk, centre)
		return
	case kSlider:
		nf := u.font("tech", 15.5, false)
		const over = 44 // the values here have units, and need more room than those of the game
		label(w*.505 - over)
		a, b := x+338.7-over, x+539.3-over
		n := len(r.values) - 1
		c.line(a, mid, b, mid, grey(.32), 1)
		marks := n
		if n > 25 {
			marks = 20
		}
		for i := 0; i <= marks; i++ {
			tx, h, g := a+(b-a)*float64(i)/float64(marks), 3.75, .32
			if i == 0 || i == marks || 2*i == marks {
				h, g = 4.5, .54
			}
			c.line(tx, mid-h, tx, mid+h, grey(g), 1)
		}
		at := a + (b-a)*float64(r.at)/float64(n)
		c.line(at, mid-10, at, mid+10, grey(.96), 1.2)
		sign := grey(.76)
		arrow(a-20.2, -2.3, -1)
		c.line(a-11.8, mid, a-6.8, mid, sign, 1.9)
		c.line(b+4.2, mid, b+13.2, mid, sign, 1.8)
		c.line(b+8.7, mid-4.25, b+8.7, mid+4.25, sign, 1.8)
		arrow(b+19.2, 2.3, 1)
		v := r.values[r.at]
		c.text(nf, v, max(x+w-46, b+31+c.width(nf, v)/2), mid, grey(.70), centre) // clear of the arrow
		if !r.off {
			u.touch(hit{r: box(a-5, y+8, b-a+10, rowHeight-16), pointer: pointHand, hover: choose, drag: func(mx float64) {
				choose()
				r.set(max(0, min(n, int(math.Round((mx-a)/(b-a)*float64(n))))))
			}})
		}
		return
	}
	label(w * .50)
	c.text(f, c.fit(f, r.values[r.at], 216), centreX, mid-3.7, k, centre)
	// one mark for each value, the one in use lit
	n := float64(len(r.values))
	each := min(26.4, 213/n)
	gap := min(2.4, each*.2)
	for i := 0; i < len(r.values) && len(r.values) > 1; i++ {
		m := grey(.29)
		if i == r.at {
			m = grey(.69)
		}
		c.fill(box(centreX-each*n/2+each*float64(i)+gap/2, mid+9.7, each-gap, 2.6), m)
	}
	arrow(x+w*.5655, -2.3, -1)
	arrow(x+w*.9665, 2.3, 1)
}

func (u *ui) drawRead() {
	c := u.c
	lx := u.drawHead(u.head)
	bottom := c.H - 60
	w := c.W - 2*lx
	total := 0.0
	c.clip(box(0, tabLine+6, c.W, bottom-tabLine-6), func() {
		y := 116 - u.scroll
		for _, l := range u.lines {
			x, tw := lx, w
			h := 0.0
			if l.name != "" {
				k := map[string]colour{"ok": {.45, .86, .55, 1}, "warn": {.93, .76, .32, 1}, "bad": {.9, .3, .3, 1}}[l.mark]
				c.disc(lx+7, y+13, 4, k)
				h = c.para(u.font("sans", 16, true), l.name, lx+28, y+4, 230, grey(.96), left)
				x, tw = lx+280, w-280
			}
			h = max(h, c.para(u.font("sans", 16, false), l.text, x, y+4, tw, grey(.78), left)) + 14
			if l.name != "" {
				h = max(h, rowHeight-8)
			}
			if l.name != "" {
				c.line(lx, y+h, lx+w, y+h, grey(.145), 1)
				h += 8
			}
			y += h
			total += h
		}
	})
	u.scroll = max(0, min(u.scroll, total+30-(bottom-tabLine-6)))
	u.prompts([]prompt{{keyBack, u.tr("pr_back")}}, c.W/2, c.H-19.5, true)
}
