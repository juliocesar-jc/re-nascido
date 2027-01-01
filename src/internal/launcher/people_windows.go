package launcher

import (
	"slices"
	"strconv"
	"time"

	"renascido/internal/art"
	"renascido/internal/canvas"
	"renascido/internal/hub"
	"renascido/internal/overlay"
	"renascido/internal/panel"
	"renascido/internal/sfx"
)

// Somebody's server, seen from inside; each person in it; and how this player shows to the others.

func (u *ui) insideRows() []row {
	s := u.sight
	if s.Old {
		r := append([]row{{label: u.tr("h_server_of", u.hostName())}, {kind: kNote, id: "old", label: u.tr("old_server"), desc: u.tr("ds_old_server"), pic: art.Partners}}, u.roomRows()...)
		return append(append(r, u.gameRow()...), u.leaveRow())
	}
	v := s.View
	if v == nil {
		return []row{{label: u.tr("h_server")}, {kind: kNote, id: "busy", label: u.tr("st_entering"), desc: u.tr("ds_wait_server"), pic: art.Partners, wait: true}, u.leaveRow()}
	}
	r := u.askRows()
	r = append(r, row{label: v.Server.Name})
	r = append(r, u.voteOpenRows()...)
	if v.Server.Welcome != "" {
		r = append(r, row{kind: kFact, id: "hi", label: u.tr("sv_hello"), text: v.Server.Welcome, desc: v.Server.Welcome, pic: art.Squad, theirs: true})
	}
	ready := u.live(row{id: "ready", label: u.tr("p_ready"), desc: u.tr("ds_ready_guest"), pic: art.Fight, values: u.noYes(), at: b2i(s.me().Ready)},
		func(i int) (hub.Act, bool) { return hub.Act{Do: hub.Ready, On: i == 1}, true })
	ready.off = s.down()
	r = append(r, ready)
	r = append(append(r, u.gameRow()...), u.scoreRow())
	if s.may(hub.Lock) {
		r = append(r, u.live(row{id: "lock", label: u.tr("btn_lock"), desc: u.tr("ds_locked"), pic: art.Hall, values: u.noYes(), at: b2i(v.Server.Locked)},
			func(i int) (hub.Act, bool) { return hub.Act{Do: hub.Lock, On: i == 1}, true }))
	}
	r = append(r, row{label: u.tr("h_link_with", u.hostName())})
	r = append(r, u.linkRows(s.me())...)
	r = append(r, u.peopleRows()...)
	r = append(r, u.roomRows()...)
	r = append(r, row{label: u.tr("sv_more")}, u.starRow())
	if s.Direct && u.fs.TakeOver { // otherwise this PC is never chosen
		x := row{kind: kChoice, id: "mayhost", label: u.tr("may_here"), desc: u.tr("ds_may_here"), extra: u.tr("ds_may_ip"), pic: art.Partners, values: u.noYes(), at: b2i(!s.NotMe), set: func(i int) { u.mayHost(i == 1) }}
		if s.chosen() {
			x.extra = u.tr("heir_now", u.hostName())
		}
		r = append(r, x)
	}
	return append(r, u.leaveRow())
}

func (u *ui) starRow() row {
	h := u.sight.Host
	on := slices.ContainsFunc(u.sight.places, func(p panel.Place) bool { return p.ID == h.ID && p.Favorite })
	server := ""
	if v := u.sight.View; v != nil {
		server = v.Server.Name
	}
	return row{kind: kChoice, id: "fav", label: u.tr("fav_server"), desc: u.tr("ds_fav_server"), pic: art.Partners, values: u.noYes(), at: b2i(on), set: func(i int) {
		u.run("fav", func() error { u.p.FavoritePlace(h.ID, h.Name, server, i == 1); return nil }, nil)
	}}
}

func (u *ui) leaveRow() row {
	return row{kind: kButton, id: "leave", label: u.tr("btn_leave"), desc: u.tr("ds_leave"), pic: art.Street, act: func() {
		leave := func() { u.work(u.tr("wait"), func() error { u.p.LeaveServer(); return nil }, nil) }
		if u.st.Game {
			u.askTo(u.tr("confirm_leave"), u.tr("btn_leave"), leave)
			return
		}
		leave()
	}}
}

// linkRows are the three numbers of a connection, and what each one means.
func (u *ui) linkRows(m hub.Someone) []row {
	ping, variation, loss := u.tr("measuring"), u.tr("measuring"), u.tr("measuring")
	if u.sight.down() {
		ping, variation, loss = u.tr("no_news"), u.tr("no_news"), u.tr("no_news")
	} else if l := m.Link; l != nil {
		ping, variation, loss = strconv.Itoa(l.Ping)+" ms", strconv.Itoa(l.Variation)+" ms", u.tr("not_measured")
		if l.Loss >= 0 {
			digits := 1
			if l.Loss == float64(int(l.Loss)) {
				digits = 0
			}
			loss = u.number(l.Loss, digits) + "%"
		}
	}
	return []row{{kind: kFact, id: "ping", label: "Ping", text: ping, desc: u.tr("ds_ping"), pic: art.Partners},
		{kind: kFact, id: "var", label: u.tr("lk_var"), text: variation, desc: u.tr("ds_var"), pic: art.Partners},
		{kind: kFact, id: "loss", label: u.tr("lk_loss"), text: loss, desc: u.tr("ds_loss"), pic: art.Partners}}
}

// ---- one person

// openPerson opens the page of somebody inside.
func (u *ui) openPerson(id string) {
	if u.sight.View == nil || id == u.sight.View.You || u.page == "person" && u.who == id {
		return
	}
	if _, ok := u.sight.member(id); !ok {
		return
	}
	from := u.serverPage()
	u.goTo(func() {
		u.parents["person"] = from
		u.who = id
		u.arrive("person", "")
	})
}

func (u *ui) personRows() []row {
	s := u.sight
	m, ok := s.member(u.who)
	if !ok {
		return []row{{label: u.tr("h_person")}, {kind: kNote, id: "gone", label: u.tr("er_gone")}}
	}
	name, p := short(s.called(m.ID, m.Name), hub.MaxName), s.People[m.ID]
	_, state := u.person(m)
	met := u.tr("met_first")
	if p.Met {
		met = u.tr("met_before")
	}
	if p.Twin {
		met = u.tr("ds_twin") + "\n\n" + met
	}
	fav := m.Favorite
	if fav == "" {
		fav = u.tr("fav_none")
	}
	r := []row{{label: u.tr("h_person")},
		{kind: kFact, id: "fav", label: u.tr("fav_char"), text: fav, desc: u.tr("ds_their_fav", name), extra: met, pic: art.Squad, theirs: true},
		{kind: kFact, id: "state", label: u.tr("now_is"), text: state, desc: u.tr("ds_state", name), extra: met, pic: art.Squad}}
	if p.Nick != "" {
		r = append(r, row{kind: kFact, id: "real", label: u.tr("their_name_label"), text: m.Name, desc: u.tr("their_name", m.Name), pic: art.Squad, theirs: true})
	}
	if m.Role != hub.Host {
		r = append(append(r, row{label: u.tr("h_link_now")}), u.linkRows(m)...)
	}
	r = append(r, row{label: u.tr("h_manage")})
	if s.may(hub.MakeHelp) && m.Role != hub.Host {
		r = append(r, u.live(row{id: "help", label: u.tr("helper"), desc: u.tr("ds_helper"), pic: art.Squad, values: u.noYes(), at: b2i(m.Role == hub.Helper)},
			func(i int) (hub.Act, bool) { return hub.Act{Do: hub.MakeHelp, ID: m.ID, On: i == 1}, true }))
	}
	over := m.Role == hub.Member || s.View.Role == hub.Host // a helper does not order another one
	r = append(r, u.muteRow(m, name, p.Muted, s.may(hub.Mute) && over && m.Role != hub.Host))
	if !p.Friend {
		r = append(r, row{kind: kButton, id: "befriend", label: u.tr("btn_befriend"), desc: u.tr("ds_befriend", name), pic: art.Partners, act: func() {
			u.run("befriend", func() error { return u.p.Befriend(m.ID, m.Name) }, func() { u.note(u.tr("befriended", name)) })
		}})
	}
	if s.may(hub.Kick) && over && m.Role != hub.Host {
		r = append(r, row{kind: kButton, id: "kick", label: u.tr("btn_kick2"), desc: u.tr("ds_kick2", name), pic: art.Street, act: func() {
			u.askTo(u.tr("confirm_kick2", name), u.tr("btn_kick2"), func() {
				u.act("kick", hub.Act{Do: hub.Kick, ID: m.ID}, func() { u.note(u.tr("kicked", name)) })
			})
		}})
	}
	if s.may(hub.BanThem) && m.Role != hub.Host {
		r = append(r, row{kind: kButton, id: "ban", label: u.tr("btn_ban"), desc: u.tr("ds_ban", name), pic: art.Street, act: func() { u.openBan(m.ID, name, "", "person") }})
	}
	return r
}

// muteRow has three steps for who may mute for everybody, and two for the others.
func (u *ui) muteRow(m hub.Someone, name string, here, may bool) row {
	at := b2i(here)
	r := row{kind: kChoice, id: "mute", label: u.tr("chat"), pic: art.Squad, values: []string{u.tr("mute_no"), u.tr("mute_me")}}
	if may {
		if r.values = append(r.values, u.tr("mute_all")); m.Muted {
			at = 2
		}
	}
	key := "mute " + m.ID
	if w, ok := u.chose[key]; ok && u.t < w.until && w.at < len(r.values) {
		at = w.at
	}
	r.at = at
	r.desc = u.tr([]string{"ds_mute_no", "ds_mute_me", "ds_mute_all"}[at], name)
	if m.Muted && !may {
		r.extra = u.tr("ds_mute_all", name)
	}
	r.set = func(i int) {
		if u.running[key] {
			return
		}
		u.chose[key] = wanted{i, u.t + 3}
		u.run(key, func() error {
			if here != (i == 1) {
				u.p.MutePerson(m.ID, i == 1)
			}
			if may && m.Muted != (i == 2) {
				return u.p.Act(hub.Act{Do: hub.Mute, ID: m.ID, On: i == 2})
			}
			return nil
		}, nil)
	}
	return r
}

// ---- banning

// ban is the one being decided.
type ban struct {
	id, name string
	again    bool // already banned: only the time changes
	time     int
	why      int
	other    string
}

var banTimes = []string{hub.Hour, hub.Day, hub.Forever}
var banWhys = []string{"bw_chat", "bw_left", "bw_cheat", "bw_link", "bw_other"}

func (u *ui) openBan(id, name, reason, from string) {
	u.goTo(func() {
		u.parents["ban"] = from
		u.ban = ban{id: id, name: name, again: from == "bans", time: 1}
		if reason != "" {
			u.ban.why, u.ban.other = len(banWhys)-1, reason
			for i, k := range banWhys {
				if u.tr(k) == reason {
					u.ban.why, u.ban.other = i, ""
				}
			}
		}
		u.arrive("ban", "")
	})
}

func (b ban) until(now time.Time) int64 {
	switch b.time {
	case 0:
		return now.Add(time.Hour).Unix()
	case 1:
		return now.AddDate(0, 0, 1).Unix()
	}
	return 0
}

func (u *ui) banRows() []row {
	b := &u.ban
	r := []row{{label: u.tr("h_ban", b.name)},
		{kind: kChoice, id: "time", label: u.tr("ban_time"), desc: u.tr("ds_ban_time", b.name), pic: art.Street, values: []string{u.tr("ban_hour"), u.tr("ban_day"), u.tr("ban_ever")}, at: b.time, set: func(i int) { b.time = i }}}
	var whys []string
	for _, k := range banWhys {
		whys = append(whys, u.tr(k))
	}
	r = append(r, row{kind: kChoice, id: "why", label: u.tr("ban_why"), desc: u.tr("ds_ban_why", b.name), pic: art.Street, values: whys, at: b.why, set: func(i int) { b.why = i }})
	reason := whys[b.why]
	if b.why == len(whys)-1 {
		reason = b.other
		r = append(r, row{kind: kText, sub: true, id: "other", label: u.tr("ban_other"), desc: u.tr("ds_ban_why", b.name), extra: b.other, pic: art.Street, text: b.other, limit: hub.MaxReason,
			commit: func(t string) bool { b.other = hub.Clean(t, hub.MaxReason); return true }})
	}
	label := u.tr("ban_ok_ever")
	if at := b.until(u.now()); at != 0 {
		label = u.tr("ban_ok", u.when(at))
	}
	desc := u.tr("ds_ban_ok", b.name)
	if b.again {
		desc = u.tr("ds_ban_again", b.name)
	}
	return append(r, row{kind: kButton, id: "ok", label: label, desc: desc, extra: u.tr("ds_ban_limit"), pic: art.Street, act: func() {
		id, name, back := b.id, b.name, "bans"
		if !b.again {
			back = u.serverPage()
		}
		u.act("ban", hub.Act{Do: hub.BanThem, ID: id, For: banTimes[b.time], Text: reason}, func() {
			u.note(u.tr("banned_note", name))
			if u.page == "ban" || u.page == "person" {
				u.leave = 0
				u.enter(back, "")
			}
		})
	}})
}

func (u *ui) bansRows() []row {
	r := []row{{label: u.tr("h_bans")}}
	for _, b := range u.sight.bans {
		text := u.tr("ban_ever")
		if b.Until != 0 {
			text = u.tr("until", u.when(b.Until))
		}
		name := short(b.Name, hub.MaxName)
		desc := u.tr("banned_on", u.date(time.Unix(b.At, 0)), time.Unix(b.At, 0).Format("15:04"))
		if b.Reason != "" {
			desc = u.tr("why_reason", b.Reason) + "\n\n" + desc
		}
		r = append(r, row{kind: kButton, id: "b" + b.ID, label: name, text: text, desc: desc, extra: u.tr("ds_unban"), pic: art.Street, act: func() {
			u.box = &dialog{text: u.tr("ban_what", name), labels: []string{u.tr("btn_unban"), u.tr("btn_ban_time"), u.tr("pr_back")}, acts: []func(){
				func() {
					u.act("unban", hub.Act{Do: hub.Unban, ID: b.ID}, func() { u.note(u.tr("unbanned", name)) })
				},
				func() { u.openBan(b.ID, name, b.Reason, "bans") }, nil}, since: u.t}
		}})
	}
	if len(r) == 1 {
		r = append(r, row{kind: kNote, id: "none", label: u.tr("no_bans"), desc: u.tr("ds_no_bans"), pic: art.Street})
	}
	return r
}

// ---- how this player is seen

func (u *ui) profileRows() []row {
	var colours []string
	for i := range hub.Colors {
		colours = append(colours, u.tr("tint_"+strconv.Itoa(i)))
	}
	f := &u.fs
	who := append([]string{u.tr("fav_none")}, chars[1:]...)
	name := u.nameRow("ds_pf_name")
	name.extra = u.tr("ds_pf_private")
	colour := u.setting("colour", "pf_colour", "ds_pf_colour", "", art.Squad, colours, f.Color, func(i int) { f.Color = i })
	colour.swatch, colour.live = true, u.chatSample("colour")
	fav := u.setting("favchar", "fav_char", "ds_pf_char", "", art.Squad, who, max(0, slices.Index(chars, f.Favorite)), func(i int) {
		if f.Favorite = ""; i > 0 {
			f.Favorite = chars[i]
		}
	})
	return []row{{label: u.tr("h_profile")}, name, colour, fav,
		u.setting("takeover", "pf_takeover", "ds_pf_takeover", u.tr("ds_may_ip"), art.Partners, u.noYes(), b2i(f.TakeOver), func(i int) { f.TakeOver = i == 1 }),
		{label: u.tr("h_notices")},
		u.setting("hear", "pf_hear", "ds_pf_hear", u.tr("ds_pf_hear2"), art.Partners, u.noYes(), b2i(f.HearFriends), func(i int) { f.HearFriends = i == 1 }),
		u.setting("tell", "pf_tell", "ds_pf_tell", "", art.Partners, u.noYes(), b2i(f.TellFriends), func(i int) { f.TellFriends = i == 1 }),
		{kind: kButton, id: "chatlook", label: u.tr("h_chat_look"), desc: u.tr("ds_chat_look"), pic: art.Fight, live: u.chatSample("all"), act: func() { u.enterFrom("chatlook", "profile") }}}
}

// ---- the chat over the game

var (
	chatStyles = []string{"text", "highlight", "box"}
	chatPlaces = []string{"bottom_left", "top_left", "top_right"}
	chatTimes  = []int{5, 10, 20, 0}
	chatKeys   = []string{overlay.Enter, "F5", "F6", "F7", "F8", "F9", "F10", "F11", "off"}
)

func (u *ui) chatRows() []row {
	ch := &u.fs.Chat
	pick := func(id, label, desc string, values []string, at int, set func(int)) row {
		r := u.setting(id, label, desc, "", art.Fight, values, at, func(i int) { set(i); u.sampleAt = u.t })
		r.live = u.chatSample(id)
		return r
	}
	words := func(keys ...string) (l []string) {
		for _, k := range keys {
			l = append(l, u.tr(k))
		}
		return l
	}
	style := max(0, slices.Index(chatStyles, ch.Style))
	times, stay := slices.Clone(chatTimes), slices.Index(chatTimes, ch.Seconds)
	if stay < 0 { // chosen by hand
		times, stay = append([]int{ch.Seconds}, times...), 0
	}
	var stays []string
	for _, n := range times {
		if n == 0 {
			stays = append(stays, u.tr("always"))
		} else {
			stays = append(stays, strconv.Itoa(n)+" s")
		}
	}
	var keys, names []string
	for _, k := range chatKeys { // not the one of the panel
		if k == u.set.OverlayKey && k != "off" {
			continue
		}
		n := canvas.KeyMark(k)
		if k == "off" {
			n = u.tr("key_off")
		}
		keys, names = append(keys, k), append(names, n)
	}
	if !slices.Contains(keys, ch.WriteKey) && overlay.ValidWriteKey(ch.WriteKey) { // one of their own
		keys, names = append([]string{ch.WriteKey}, keys...), append([]string{canvas.KeyMark(ch.WriteKey)}, names...)
	}
	wkey := pick("wkey", "ck_key", "ds_ck_key", names, max(0, slices.Index(keys, ch.WriteKey)), func(i int) { ch.WriteKey = keys[i] })
	if overlay.OnlyInMatch(ch.WriteKey) {
		wkey.desc = u.tr("ds_ck_key_match", canvas.KeyMark(ch.WriteKey), canvas.KeyMark(overlay.Fallback(u.set.OverlayKey)))
	}
	return []row{{label: u.tr("h_chat_look")},
		pick("style", "ck_style", []string{"ds_ck_text", "ds_ck_high", "ds_ck_box"}[style], words("ck_text", "ck_high", "ck_box"), style, func(i int) { ch.Style = chatStyles[i] }),
		pick("place", "ck_place", "ds_ck_place", words("ck_bl", "ck_tl", "ck_tr"), max(0, slices.Index(chatPlaces, ch.Place)), func(i int) { ch.Place = chatPlaces[i] }),
		pick("size", "ck_size", "ds_ck_size", words("ck_small", "ck_mid", "ck_big"), max(0, min(ch.Size, 2)), func(i int) { ch.Size = i }),
		pick("stay", "ck_stay", "ds_ck_stay", stays, stay, func(i int) { ch.Seconds = times[i] }),
		pick("inmatch", "ck_match", "ds_ck_match", words("ck_hide", "ck_show"), b2i(ch.InMatch), func(i int) { ch.InMatch = i == 1 }),
		wkey,
		{kind: kButton, id: "other", label: u.tr("ck_other"), desc: u.tr("ds_ck_other"), pic: art.Fight, live: u.chatSample("wkey"), act: u.askKey},
		pick("snd", "ck_sound", "ds_ck_sound", u.noYes(), b2i(ch.Sound), func(i int) { ch.Sound = i == 1; u.sampleSound(ch.Sound) })}
}

// askKey waits for the player to press the key that opens the chat.
func (u *ui) askKey() {
	u.box = &dialog{text: u.tr("press_key"), labels: []string{u.tr("pr_back")}, acts: []func(){func() {}}, since: u.t, key: func(vk int) string {
		name := overlay.WriteKeyOf(uint32(vk))
		switch {
		case name == "":
			return u.tr("key_bad")
		case name == u.set.OverlayKey:
			return u.tr("key_panel", canvas.KeyMark(name))
		case overlay.GameKey(name):
			return u.tr("key_game", canvas.KeyMark(name))
		}
		u.fs.Chat.WriteKey = name
		u.sampleAt = u.t
		u.kept()
		u.note(u.tr("key_set", canvas.KeyMark(name)))
		return ""
	}}
}

func (u *ui) sampleSound(on bool) {
	if on {
		u.cue(sfx.Message)
	}
}
