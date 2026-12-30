package launcher

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"renascido/internal/art"
	"renascido/internal/sfx"
)

const (
	tabGame = iota
	tabBots
	tabSystem
)

var tabNames = []string{"tb_game", "mn_bots", "tb_system"}

type kind int

const (
	kSection kind = iota
	kChoice       // one of values, ‹ ›
	kSlider       // the same, along a line
	kText         // something to write
	kButton
	kAsk  // someone to let in or not
	kNote // nothing to do, only something to know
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
	wait   bool // a kNote that is waiting for something
	sub    bool // belongs to the row above
}

var chars = []string{"Random", "Leon", "Claire", "Hunk", "Jill", "Ada", "Chris", "Umber Eyes", "Canine", "Lobo", "Night Howl", "Tundra"}
var minutes = []int{0, 1, 2, 3, 4, 7, 10, 15, 20, 30}
var stages = []string{"map_random", "map_rpd", "map_baker", "map_village", "map_tutorial", "map_training"}
var stagePics = []string{art.Heroes, art.Precinct, art.Baker, art.Village, art.Street, art.Hall}
var overlayPads = []string{"view_menu", "sticks", "off"}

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
	if pageTitles[u.page] != "" {
		return u.pageRows()
	}
	switch u.tab {
	case tabGame:
		return u.gameRows()
	case tabBots:
		return u.botRows()
	}
	return u.systemRows()
}

func (u *ui) nameRow(desc string) row {
	s := &u.set
	text := s.PlayerName
	if !s.named() {
		text = ""
	}
	return row{kind: kText, id: "name", label: u.tr("lbl_name"), desc: u.tr(desc), pic: art.Squad, text: text, limit: 16,
		commit: func(t string) bool { s.PlayerName = strings.TrimSpace(t); u.changed(); return true }}
}

func (u *ui) countRow() row {
	s := &u.set
	return row{kind: kChoice, id: "bots", label: u.tr("lbl_bots"), desc: u.tr("ds_nbots"), pic: art.Fight, values: []string{"1", "2", "3", "4", "5"}, at: max(0, s.Bots-1),
		set: func(i int) { s.Bots = i + 1; u.changed() }}
}

// levelRows is the difficulty and, while it is the player's own, the settings it is made of, right under it.
func (u *ui) levelRows() []row {
	b := &u.set.Bot
	const own = 4
	at := slices.IndexFunc(levels, b.level().near)
	if at < 0 || u.set.OwnLevel {
		at = own
	}
	pics := []string{art.Squad, art.Fight, art.Tyrant, art.Dinner, art.Tyrant}
	r := []row{{kind: kChoice, id: "level", label: u.tr("h_diff"), desc: u.tr("ds_level"), pic: pics[at],
		values: []string{u.tr("diff_easy"), u.tr("diff_med"), u.tr("diff_hard"), u.tr("diff_nightmare"), u.tr("diff_custom")}, at: at, set: func(i int) {
			if at == own { // to find it as it was when coming back
				if o := b.own(); !o.ours() { // one only passed over is none
					u.ownLevel = &o
				}
			}
			if u.set.OwnLevel = i == own; !u.set.OwnLevel {
				b.setOwn(ownNumbers{levels[i], tunes[i]})
			} else if u.ownLevel != nil {
				b.setOwn(*u.ownLevel)
				u.ownLevel = nil
			} else if u.set.OwnBot != nil { // left in the panel over the game, or before the launcher was opened
				b.setOwn(u.set.OwnBot.own())
			}
			u.changed()
		}}}
	if at == own {
		r = append(r, u.fineRows()...)
	}
	return r
}

// botRows is who the bots are and how they act.
func (u *ui) botRows() []row {
	s, b := &u.set, &u.set.Bot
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
	r := append([]row{{label: u.tr("h_behavior")}}, u.levelRows()...)
	r = append(r, u.onOff("shoot", "chk_shoot", "ds_shoot", &b.Shoot), u.onOff("move", "chk_move_shoot", "ds_move", &b.MoveShoot),
		u.onOff("ammo", "chk_inf_ammo", "ds_ammo", &b.InfiniteAmmo), u.onOff("creature", "chk_creature", "ds_creature", &b.Creature),
		row{label: u.tr("h_who_plays")})
	for i := 0; i < len(s.BotNames) && i < len(s.BotChars); i++ {
		r = append(r, row{kind: kText, id: fmt.Sprint("bn", i), label: fmt.Sprintf("Bot %d", i+1), desc: u.tr("ds_botname"), text: s.BotNames[i], limit: 16,
			commit: func(t string) bool { s.BotNames[i] = strings.TrimSpace(t); u.changed(); return true }},
			row{kind: kChoice, id: fmt.Sprint("bc", i), label: u.tr("lbl_char"), desc: u.tr("ds_char"), extra: note, values: who,
				at: max(0, slices.Index(chars, s.BotChars[i])), set: func(k int) { s.BotChars[i] = chars[k]; u.changed() }})
	}
	return r
}

// advancedRows are the things almost nobody needs, out of the way of the others.
func (u *ui) advancedRows() []row {
	s, su := &u.set, u.st.Setup
	mode, about := 0, "mode_host"
	if s.Mode == "joiner" {
		mode, about = 1, "mode_recorded"
	}
	var tus []string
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
	r := []row{{label: u.tr("h_match")},
		{kind: kChoice, id: "mode", label: u.tr("lbl_host_mode"), desc: u.tr(about), values: []string{u.tr("host_you"), u.tr("host_recorded")}, at: mode,
			set: func(i int) { s.Mode = []string{"host", "joiner"}[i]; u.changed() }},
		{kind: kChoice, id: "tu", label: u.tr("lbl_content"), desc: u.tr("hint_content"), values: tus, at: max(0, slices.Index(types, s.TU)),
			set: func(i int) { s.TU = types[i]; u.changed() }},
		{label: u.tr("h_server")},
		{kind: kButton, id: "server", label: u.tr("btn_start"), desc: u.tr("ds_start"), off: u.st.Server, act: func() { u.do("start", u.set.body(), "", nil) }},
		{kind: kButton, id: "log", label: u.tr("sum_tech_log"), desc: u.tr("ds_log"), act: u.log}}
	if (u.fw.Rules > 0 || u.fw.Wide > 0) && !u.st.Online {
		k := "fw_given"
		if u.fw.Wide > 0 {
			k = "fw_wide"
		}
		r = append(r, row{kind: kButton, id: "fw", label: u.tr("btn_clean_rules"), desc: u.tr(k), extra: u.tr("hint_firewall"), act: u.clearFirewall})
	}
	if su.Supported && su.Game != "" {
		k, d := "btn_shortcut_create", "su_no"
		if su.Shortcut {
			k, d = "btn_shortcut_remove", "su_has"
		}
		r = append(r, row{label: u.tr("h_shortcut")}, row{kind: kButton, id: "shortcut", label: u.tr(k), desc: u.tr(d), act: func() { u.shortcut(!su.Shortcut) }})
	}
	return r
}

// fineRows are the settings of the custom difficulty: those that count for the whole bot, and those of one of its two
// sides at a time, the person and the creature.
func (u *ui) fineRows() (r []row) {
	b := &u.set.Bot
	pct := func(v float64) string { return fmt.Sprintf("%.0f%%", v*100) }
	unit := func(digits int, s string) func(float64) string {
		return func(v float64) string { return u.number(v, digits) + s }
	}
	about := func(id string) string { // what it does, if there is more to say than its name
		if _, ok := words["ds_"+id]; ok {
			return u.tr("ds_" + id)
		}
		return u.tr("ds_fine")
	}
	type fine struct {
		id           string
		v            *float64
		lo, hi, step float64
		show         func(float64) string
		set          func(float64) // nil = just the number
	}
	person := []fine{
		{"fino_miss", &b.Miss, 0, 1, .05, pct, nil},
		{"fino_spread", &b.Spread, 0, 3, .05, unit(2, " m"), nil},
		{"fino_fire", &b.FireRate, 1, 12, .5, unit(1, ""), nil},
		{"fino_burst", &b.Burst[1], 1, 12, 1, func(v float64) string { return fmt.Sprintf("%.0f–%.0f", max(1, math.Floor(v/2)), v) }, func(v float64) { b.Burst = [2]float64{1, v} }},
		{"fino_pause", &b.BurstPause[0], .3, 6, .1, func(v float64) string { return u.number(v, 1) + "–" + u.number(v*2.5, 1) + " s" }, func(v float64) { b.BurstPause = [2]float64{v, 0} }},
		{"fino_reload", &b.ReloadAt, 0, 40, 1, unit(0, ""), nil},
		{"fino_range", &b.Range, 5, 50, 1, unit(0, " m"), nil},
		{"fino_react", &b.Reaction[0], .2, 3, .1, func(v float64) string { return u.number(v, 1) + "–" + u.number(v+.4, 1) + " s" }, func(v float64) { b.Reaction = [2]float64{v, v + .4} }},
		{"fino_track", &b.AimTrack, 1, 40, 1, unit(0, ""), nil},
		{"fino_lead", &b.Lead, 0, .5, .05, unit(2, " s"), nil},
		{"fino_memory", &b.Memory, 0, 8, .5, unit(1, " s"), nil},
		{"fino_speed", &b.Speed, 1.5, 5, .1, unit(1, " m/s"), nil},
		{"fino_aim", &b.AimSpeed, .5, 4, .1, unit(1, " m/s"), nil},
		{"fino_near", &b.Near, 2, 25, 1, unit(0, " m"), nil},
		{"fino_far", &b.Far, 4, 35, 1, unit(0, " m"), nil},
		{"fino_roll", &b.Roll, 0, 1, .05, pct, nil},
		{"fino_dodge", &b.Dodge, .5, 10, .5, unit(1, " s"), nil},
		{"fino_evade", &b.Evade, 0, 1, .05, pct, nil},
		{"fino_skill", &b.SkillChance, 0, 1, .05, pct, nil},
		{"fino_arms", &b.Arms, 0, 1, .05, pct, nil},
		{"fino_capsules", &b.Capsules, 0, 1, .05, pct, nil},
		{"fino_items", &b.Items, 0, 80, 1, unit(0, " m"), nil},
	}
	both := []fine{
		{"fino_hunt", &b.Hunt, -20, 30, 1, unit(0, " m"), nil},
		{"fino_gang", &b.Gang, 1, 5, 1, unit(0, ""), nil},
		{"fino_grudge", &b.Grudge, 0, 1, .05, pct, nil},
	}
	creature := []fine{
		{"fino_bow_skill", &b.BowSkill, 0, 1, .05, pct, nil},
		{"fino_bow_think", &b.BowThink, 0, 20, .5, unit(1, " s"), nil},
		{"fino_bow_combo", &b.BowCombo, 1, 8, 1, unit(0, ""), nil},
		{"fino_bow_rest", &b.BowRest, 0, 4, .1, unit(1, " s"), nil},
		{"fino_bow_speed", &b.BowSpeed, .5, 1, .05, pct, nil},
		{"fino_bow_react", &b.BowReact, 0, 3, .1, unit(1, " s"), nil},
		{"fino_bow_memory", &b.BowMemory, 0, 15, .5, unit(1, " s"), nil},
	}
	r = append(r, row{kind: kChoice, sub: true, id: "fino_brains", label: u.tr("fino_brains"), desc: u.tr("ds_fino_brains"), pic: art.Dinner,
		values: []string{u.tr("diff_easy"), u.tr("diff_med"), u.tr("diff_hard"), u.tr("diff_nightmare")}, at: max(0, min(3, b.AILevel)), set: func(i int) {
			u.set.OwnLevel, b.AILevel = true, i
			u.changed()
		}})
	slider := func(f fine, pic string) {
		steps := int(math.Round((f.hi - f.lo) / f.step))
		at := max(0, min(steps, int(math.Round((*f.v-f.lo)/f.step))))
		values := make([]string, steps+1)
		values[at] = f.show(*f.v)
		r = append(r, row{kind: kSlider, sub: true, id: f.id, label: u.tr(f.id), desc: about(f.id), pic: pic, values: values, at: at, set: func(i int) {
			u.set.OwnLevel = true
			v := math.Round((f.lo+float64(i)*f.step)*100) / 100
			if *f.v = v; f.set != nil {
				f.set(v)
			}
			u.changed()
		}})
	}
	for _, f := range both {
		slider(f, art.Dinner)
	}
	side, list, pic := 0, person, art.Squad
	if u.fineBow {
		side, list, pic = 1, creature, art.Tyrant
	}
	r = append(r, row{kind: kChoice, sub: true, id: "fino_side", label: u.tr("fino_side"), desc: u.tr("ds_fino_side"), pic: pic,
		values: []string{u.tr("side_person"), u.tr("side_bow")}, at: side, set: func(i int) { u.fineBow = i == 1 }})
	for _, f := range list {
		slider(f, pic)
	}
	return r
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
	r := []row{{label: u.tr("h_your_game")}, u.nameRow("ds_name_friends"),
		{kind: kChoice, id: "source", label: u.tr("lbl_source"), desc: u.tr("ds_source"), extra: about, values: []string{u.tr("src_steam"), u.tr("src_ext")}, at: at,
			off: u.st.Game, set: func(i int) { u.source(i == 1, false) }}}
	if su.External {
		k, d, text := "btn_choose_folder", "ds_folder_first", u.tr("folder_missing")
		if su.Game != "" {
			k, d, text = "btn_pick_folder", "ds_folder_chosen", su.Game
		}
		r = append(r, row{kind: kButton, id: "folder", label: u.tr(k), desc: u.tr(d), extra: su.Exe, text: text, off: u.st.Game, act: func() { u.source(true, true) }})
	} else if su.Game == "" {
		r = append(r, row{kind: kButton, id: "install", label: u.tr("btn_steam_install"), desc: u.tr("hint_install"), act: u.steamInstall})
	}
	if su.Game != "" {
		look := u.onOff("visual", "lbl_visual", "ds_visual", &su.Visual)
		look.set, look.pic, look.off = func(i int) { u.look(i == 1) }, art.Heroes, u.st.Game
		r = append(r, look)
	}
	r = append(r, u.onOff("skipintro", "lbl_skip_intro", "ds_skip_intro", &u.set.SkipIntro))
	maxLabel, maxText := "btn_max_on", "max_off_steam"
	if su.External {
		maxText = "max_off_ext"
	}
	if u.st.Maxed {
		maxLabel, maxText = "btn_max_off", "max_on"
	}
	r = append(r, row{label: u.tr("h_max_account")},
		row{kind: kButton, id: "max", label: u.tr(maxLabel), desc: u.tr(maxText), extra: u.tr("hint_achievements"), pic: art.Fire, off: su.Game == "", act: func() { u.maxAccount(!u.st.Maxed) }},
		u.unlock("pass", "lbl_pass", "ds_pass", &u.set.NoPass), u.unlock("packs", "lbl_packs", "ds_packs", &u.set.NoPacks),
		row{kind: kButton, id: "won", label: u.tr("h_achievements"), desc: u.tr("ds_achievements"), extra: u.tr("hint_achievements"), pic: art.Hall, off: su.Game == "", act: u.openWon})
	return r
}

// unlock is a choice kept the other way around: everything is unlocked unless the player says no.
func (u *ui) unlock(id, label, desc string, locked *bool) row {
	on := !*locked
	r := u.onOff(id, label, desc, &on)
	r.pic, r.off = art.Fire, u.st.Setup.Game == "" || u.st.Game
	r.set = func(i int) { *locked = i == 0; u.changed() }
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
		{kind: kChoice, id: "opad", label: u.tr("lbl_pad"), desc: u.tr("ds_pad"), extra: u.tr("hint_hotkey"), pic: art.Heroes,
			values: []string{"View + Menu" + u.tr("key_default"), "L3 + R3", u.tr("key_off")}, at: max(0, slices.Index(overlayPads, s.OverlayPad)),
			set: func(i int) { s.OverlayPad = overlayPads[i]; u.changed() }},
		quiet,
		{kind: kButton, id: "preview", label: u.tr("btn_preview"), desc: u.tr("ds_preview"), act: func() { u.do("overlay", nil, "", nil) }}}
}

func (u *ui) systemRows() []row {
	langs := []string{"pt", "en", "es"}
	r := []row{{label: u.tr("tb_system")},
		{kind: kChoice, id: "lang", label: u.tr("lbl_lang"), desc: u.tr("ds_lang"), values: []string{"Português", "English", "Español"}, at: max(0, slices.Index(langs, u.lang)),
			set: func(i int) { u.lang, u.set.Lang = langs[i], langs[i]; u.changed() }},
		{kind: kButton, id: "test", label: u.tr("btn_test"), desc: u.tr("hint_test"), act: u.test}}
	r = append(r, u.soundRow())
	r = append(r, u.overlayRows()...)
	return append(r, row{label: u.tr("h_program")},
		row{kind: kButton, id: "update", label: u.tr("btn_check_update"), desc: u.tr("ds_check_update"), text: u.st.Version, act: u.checkUpdate},
		row{kind: kButton, id: "advanced", label: u.tr("h_advanced"), desc: u.tr("ds_advanced"), act: func() { u.firewall(); u.enter("advanced", "") }},
		row{kind: kButton, id: "bug", label: u.tr("btn_report_bug"), desc: u.tr("ds_report_bug"), pic: art.Hall, act: func() { openSite(issuesSite) }},
		row{kind: kButton, id: "about", label: u.tr("h_about"), desc: u.tr("ds_about"), pic: art.Heroes, act: u.about},
		row{kind: kButton, id: "remove", label: u.tr("btn_remove"), desc: u.tr("ds_remove"), act: func() { u.ask(u.tr("confirm_remove"), u.remove) }})
}

// ---- moving around

func (u *ui) place() string {
	if u.page != "options" {
		return u.page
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
		u.cue(sfx.Tab)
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
				u.cue(sfx.Move)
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
		if u.page == "setup" {
			u.askQuit()
			return
		}
		u.cue(sfx.Back)
		u.goTo(func() {
			if u.page == "options" {
				u.page, u.behind = u.behind, ""
			} else {
				u.page = parents[u.page]
			}
			u.scroll, u.reveal = 0, true
		})
	}
}

func (u *ui) turn(r row, d int) {
	if r.kind == kAsk {
		u.cue(sfx.Move)
		u.askAt = max(0, min(1, u.askAt+d))
		return
	}
	if n := len(r.values); !r.off && n > 0 {
		to := r.at + d
		if r.kind == kChoice {
			to = (to + n) % n
		}
		if to >= 0 && to < n {
			u.cue(sfx.Turn)
			r.set(to)
		}
	}
}

func (u *ui) use(r row) {
	switch {
	case r.off:
		u.cue(sfx.Error)
	case r.kind == kChoice:
		u.turn(r, 1)
	case r.kind == kText:
		u.edit, u.buf, u.selAt = r.id, []rune(r.text), u.t
		u.cue(sfx.Select)
	case r.kind == kButton:
		u.cue(sfx.Select)
		r.act()
	case r.kind == kAsk:
		at := u.askAt
		u.askAt = 0
		u.cue(map[bool]sfx.ID{true: sfx.Select, false: sfx.Back}[at == 0])
		r.set(at)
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
	u.cue(map[bool]sfx.ID{true: sfx.Select, false: sfx.Back}[keep])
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
		u.cue(sfx.Type)
	case vk == 0x08 && len(u.buf) > 0:
		u.buf = u.buf[:len(u.buf)-1]
		u.cue(sfx.Type)
	case vk == 'V' && ctrl:
		s := u.w.pasted()
		if ip := address(s); ip != "" && u.edit == "hostip" { // from a whole message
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
		u.cue(sfx.Type)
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
	title := u.tr("tab_set")
	if t := pageTitles[u.page]; t != "" {
		title = u.tr(t)
	}
	if u.page == "friend" {
		title = u.friend.shown()
	}
	lx := u.drawHead(title)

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
	in := ease((u.t - u.tabAt) / .25)
	fade := c.fade
	c.fade = fade * in

	lw := min(c.W*.5, listWidth)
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
		y := listTop - u.scroll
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
		ok := map[kind]string{kChoice: "pr_change", kSlider: "pr_change", kText: "pr_write", kButton: "pr_ok", kAsk: "pr_ok"}[r.kind]
		keys = []prompt{{keyOK, u.tr(ok)}}
		if r.kind == kSlider || r.kind == kNote || r.off {
			keys = nil
		}
		if u.st.Server && u.st.RestartNeeded {
			keys = append(keys, prompt{keyExtra, u.tr("btn_restart")})
		}
		if u.page == "setup" {
			keys = append(keys, prompt{keyBack, u.tr("mn_quit")})
		} else {
			keys = append(keys, prompt{keyBack, u.tr("pr_back")})
		}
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

// drawRow draws a line of the list, with its top left corner at x, y.
func (u *ui) drawRow(r row, i int, on bool, x, y, w float64) {
	c := u.c
	indent := 20.0
	if r.sub {
		indent = 44
		c.line(x+27, y, x+27, y+rowHeight, grey(.27), 1.3)
	}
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
			u.cue(sfx.Move)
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
	label := func(room float64) { c.text(f, c.fit(f, r.label, room-indent+20), x+indent, mid, k, left) }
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
	case kNote:
		c.text(f, c.fit(f, r.label, w-90), x+indent, mid, grey(.6), left)
		if r.wait {
			u.dots(x+w-38, mid)
		}
		return
	case kAsk:
		label(w - 270)
		for i, s := range r.values {
			b := box(x+w-236+float64(i)*114, y+8, 106, rowHeight-16)
			ink := grey(.7)
			if on && i == u.askAt {
				ink = grey(.04)
				c.fill(b, grey(.9))
			} else {
				c.outline(b, grey(1).alpha(.28), 1)
			}
			c.text(u.font("sans", 15, true), s, float64(b.L+b.R)/2, mid, ink, centre)
			u.touch(hit{r: b, pointer: pointHand, hover: func() { choose(); u.askAt = i }, click: func() {
				choose()
				u.askAt = 0
				u.cue(map[bool]sfx.ID{true: sfx.Select, false: sfx.Back}[i == 0])
				r.set(i)
			}})
		}
		return
	case kButton:
		label(w * .68)
		if r.text != "" {
			c.text(f, c.fit(f, r.text, w-50-indent-24-c.width(f, r.label)), x+w-50, mid, k, right)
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
				if to := max(0, min(n, int(math.Round((mx-a)/(b-a)*float64(n))))); to != r.at {
					u.cue(sfx.Turn)
					r.set(to)
				}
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
