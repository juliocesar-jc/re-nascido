package launcher

import (
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"renascido/internal/art"
	"renascido/internal/sfx"
)

// The pages that are not settings: getting the game ready, opening the server to friends and joining one of them.
// Nobody types an address here: who hosts is found on the network, and lets each person in once.

const (
	radminSite = "https://www.radmin-vpn.com"
	issuesSite = "https://github.com/juliocesar-jc/re-nascido/issues/new"
	roomSize   = 6
	searchTime = 8 // seconds without finding anyone before the other ways are offered
)

var pageTitles = map[string]string{"setup": "h_setup", "host": "mn_host", "friends": "mn_friends", "friend": "mn_friends", "join": "mn_join", "bots": "btn_play_bots", "advanced": "h_advanced", "won": "h_achievements"}

// parents is where "back" goes, when it is not the title. The list of friends opens from more than one page (see openFriends).
var parents = map[string]string{"friend": "friends", "advanced": "options", "won": "options"}

func (u *ui) pageRows() []row {
	switch u.page {
	case "setup":
		return u.setupRows()
	case "host":
		return u.hostRows()
	case "friends":
		return u.friendsRows()
	case "friend":
		return u.friendRows()
	case "bots":
		return u.playRows()
	case "advanced":
		return u.advancedRows()
	case "won":
		return u.wonRows()
	}
	return u.joinRows()
}

// enter opens a page with one of its rows already chosen.
func (u *ui) enter(page, id string) {
	u.goTo(func() {
		u.page, u.tabAt, u.scroll, u.reveal, u.sel[page] = page, u.t, 0, true, 0
		u.choosen(id)
	})
}

// choosen puts the selection on the row with this id, if there is one.
func (u *ui) choosen(id string) {
	if i := slices.IndexFunc(u.rows(), func(r row) bool { return r.id == id }); id != "" && i >= 0 {
		u.sel[u.place()] = i
	}
}

// steady runs f, which may add or remove rows, keeping the chosen one: a request that arrives must not end up under a
// key that was meant for something else.
func (u *ui) steady(f func()) {
	id := ""
	if pageTitles[u.page] != "" {
		rows := u.rows()
		id = rows[u.chosen(rows)].id
	}
	f()
	if id != "" {
		u.choosen(id)
	}
}

func openSite(url string) {
	exec.Command(systemExe("rundll32.exe"), "url.dll,FileProtocolHandler", url).Start()
}

// ---- the first time

func (u *ui) setupRows() []row {
	su, s := u.st.Setup, &u.set
	at, about := 0, u.tr("src_note_steam")
	if su.External {
		at, about = 1, u.tr("src_choose")
	}
	r := []row{{label: u.tr("h_your_game")}, u.nameRow("ds_name_friends"),
		{kind: kChoice, id: "source", label: u.tr("lbl_source"), desc: u.tr("ds_source"), extra: about, pic: art.Precinct,
			values: []string{u.tr("src_steam"), u.tr("src_ext")}, at: at, set: func(i int) { u.source(i == 1, false) }}}
	switch {
	case su.Game == "" && u.st.Finding:
		r = append(r, row{kind: kNote, id: "finding", label: u.tr("finding"), desc: u.tr("ds_finding"), pic: art.Precinct, wait: true})
	case su.External:
		label, text, about := u.tr("btn_choose_folder"), u.tr("folder_missing"), u.tr("ds_folder_first")
		if su.Game != "" {
			label, text, about = u.tr("btn_pick_folder"), su.Game, u.tr("ds_folder_chosen")
		}
		r = append(r, row{kind: kButton, id: "folder", label: label, desc: about, extra: su.Exe, pic: art.Precinct, text: text,
			act: func() { u.source(true, true) }})
	case su.Game == "":
		r = append(r, row{kind: kButton, id: "install", label: u.tr("btn_steam_install"), desc: u.tr("hint_install"), act: u.steamInstall})
	}
	ready, missing := su.Game != "", ""
	switch {
	case !ready && u.st.Finding:
		missing = u.tr("ds_finding")
	case !ready && su.External:
		missing = u.tr("need_folder")
	case !ready:
		missing = u.backend(su.GameError)
	case !s.named():
		ready, missing = false, u.tr("need_name")
	}
	return append(r, row{label: u.tr("h_all_set")},
		row{kind: kButton, id: "ready", label: u.tr("btn_ready"), desc: u.tr("ds_ready"), extra: missing, pic: art.Heroes, off: !ready, act: u.prepare})
}

// ---- against bots

// playRows is the match on this PC only: what matters for it, and the button.
func (u *ui) playRows() []row {
	s := &u.set
	play := row{kind: kButton, id: "play", label: u.tr("btn_play"), desc: u.tr("ds_bots"), extra: u.tr("dt_find_match"), pic: art.Fight, act: u.playBots}
	if s.Mode == "joiner" {
		return []row{{label: u.tr("h_your_match")}, {kind: kNote, id: "recorded", label: u.tr("host_recorded"), desc: u.tr("mode_recorded"), extra: u.tr("recorded_where")},
			{label: u.tr("h_all_set")}, play}
	}
	var maps []string
	for _, k := range stages {
		maps = append(maps, u.tr(k))
	}
	stage := max(0, min(s.Stage, len(stages)-1))
	r := append([]row{{label: u.tr("h_your_match")}, u.countRow()}, u.levelRows()...)
	return append(r, []row{
		{kind: kChoice, id: "map", label: u.tr("lbl_map"), desc: u.tr("note_map"), pic: stagePics[stage], values: maps, at: stage,
			set: func(i int) { s.Stage = i; u.changed() }},
		u.timeRow("note_dur"),
		{kind: kButton, id: "who", label: u.tr("lbl_who"), desc: u.tr("ds_who"), pic: art.Squad, act: func() { u.openFrom("bots", tabBots) }},
		{label: u.tr("h_all_set")}, play}...)
}

// timeRow is how long a match lasts. It is one choice, for matches against bots and with friends.
func (u *ui) timeRow(about string) row {
	var durations []string
	for _, m := range minutes {
		if m == 0 {
			durations = append(durations, u.tr("dur_def"))
		} else {
			durations = append(durations, fmt.Sprintf("%d min", m))
		}
	}
	return row{kind: kChoice, id: "time", label: u.tr("lbl_dur"), desc: u.tr(about), values: durations, at: max(0, slices.Index(minutes, u.set.MatchMin)),
		set: func(i int) { u.set.MatchMin = minutes[i]; u.changed() }}
}

func (u *ui) prepare() { u.getReady(false) }

func (u *ui) getReady(mayCloseSteam bool) {
	body := u.set.body()
	body["visual"], body["closesteam"] = true, mayCloseSteam // our look comes with it; Options takes it out
	u.do("prepare", body, u.tr("preparing"), func(r map[string]any) {
		if ask, _ := r["closesteam"].(bool); ask {
			u.ask(u.tr("confirm_steam"), func() { u.getReady(true) })
			return
		}
		if u.answer(r) {
			u.cue(sfx.Unlock)
			u.goTo(func() { u.page, u.menuAt = "", u.t })
		}
	})
}

// ---- opening to friends

// vpn tells whether some network other than the one of the house is on.
func (u *ui) vpn() bool {
	return slices.ContainsFunc(u.st.Networks, func(n network) bool { return n.Kind != "lan" })
}

// noNetworkRows is what is shown while the player shares no network with anyone.
func (u *ui) noNetworkRows() []row {
	r := []row{{label: u.tr("h_no_network")},
		{kind: kNote, id: "waitnet", label: u.tr("waiting_network"), desc: u.tr("ds_no_network"), pic: art.Partners, wait: true},
		{kind: kButton, id: "radmin", label: u.tr("btn_radmin"), desc: u.tr("ds_radmin"), pic: art.Partners, act: func() { openSite(radminSite) }}}
	if len(u.st.Networks) > 0 {
		lan := u.st.Networks[0]
		r = append(r, row{kind: kButton, id: "lan", label: u.tr("btn_lan"), desc: u.tr("ds_lan"), pic: art.Partners,
			act: func() { u.set.Network = lan.ID; u.changed() }})
	}
	return r
}

func (u *ui) hostRows() []row {
	if u.st.Online {
		return u.openRows()
	}
	at := slices.IndexFunc(u.st.Networks, func(n network) bool { return n.ID == u.set.Network })
	if at < 0 { // the VPN that is on; the network of the house only when the player says so
		if at = slices.IndexFunc(u.st.Networks, func(n network) bool { return n.Kind != "lan" }); at < 0 {
			return u.noNetworkRows()
		}
	}
	var names []string
	for _, n := range u.st.Networks {
		name := n.Name
		if n.Kind == "lan" {
			name = u.tr("net_lan")
		}
		names = append(names, name)
	}
	bots := u.onOff("fbots", "lbl_fill_bots", "ds_fill_bots", &u.set.FriendBots)
	bots.pic = art.Fight
	r := []row{{label: u.tr("h_your_match")},
		{kind: kChoice, id: "net", label: u.tr("lbl_network"), desc: u.tr("ds_network"), extra: u.tr("your_address", u.st.Networks[at].IP), pic: art.Partners,
			values: names, at: at, set: func(i int) { u.set.Network = u.st.Networks[i].ID; u.changed() }},
		u.timeRow("ds_dur_friends"), bots}
	if u.set.FriendBots {
		r = append(r, u.levelRows()...)
	}
	return append(r, row{kind: kButton, id: "friends", label: u.tr("mn_friends"), desc: u.tr("ds_friends"), pic: art.Squad, text: strconv.Itoa(len(u.set.Friends)),
		act: func() { u.openFriends("host") }},
		row{label: u.tr("h_all_set")},
		row{kind: kButton, id: "open", label: u.tr("btn_open_play"), desc: u.tr("ds_open_play"), extra: u.tr("fw_once"), pic: art.Partners, act: u.playFriends})
}

// openRows is the same page with the server open: who wants in, the password and who is here.
func (u *ui) openRows() []row {
	st := &u.st
	r := []row{{label: u.tr("h_requests")}}
	for _, q := range st.Requests {
		r = append(r, row{kind: kAsk, id: "ask" + q.ID, label: q.Name, desc: u.tr("ds_request", q.Name), extra: u.tr("ds_request_once"), pic: art.Partners,
			values: []string{u.tr("btn_accept"), u.tr("btn_refuse")}, set: func(i int) { u.reply(q, i == 0) }})
	}
	if len(st.Requests) == 0 {
		r = append(r, row{kind: kNote, id: "noask", label: u.tr("no_requests"), desc: u.tr("ds_no_requests"), pic: art.Partners, wait: true})
	}
	r = append(r, row{label: u.tr("h_how")}, row{kind: kNote, id: "how", label: u.tr("how_match"), desc: u.tr("ds_how_host"), pic: art.Fight})
	if st.Room == "" {
		r = append(r, row{kind: kNote, id: "noroom", label: u.tr("no_room"), desc: u.tr("ds_make_room"), pic: art.Hall})
	} else {
		r = append(r, row{kind: kButton, id: "room", label: u.tr("h_room_code"), desc: u.tr("ds_room"), pic: art.Hall, text: st.Room, act: u.copyRoom})
	}
	if len(st.Guests) > 0 {
		r = append(r, row{label: u.tr("h_whos_here")})
		for _, g := range st.Guests {
			where, _ := u.where(g)
			r = append(r, row{kind: kButton, id: "guest" + g.ID, label: g.Name, desc: u.tr("ds_guest", g.Name), pic: art.Squad, text: where,
				act: func() { u.openFriend(g.ID, "", "host") }})
		}
	}
	bots := u.onOff("fbots", "lbl_fill_bots", "ds_fill_bots", &u.set.FriendBots) // changed with the server open
	bots.pic = art.Fight
	r = append(r, row{label: u.tr("h_your_match")}, u.timeRow("ds_dur_friends"), row{label: u.tr("h_bots_section")}, bots)
	if u.set.FriendBots {
		r = append(r, u.levelRows()...)
	}
	r = append(r, row{label: u.tr("h_server")})
	if !st.Game {
		r = append(r, row{kind: kButton, id: "game", label: u.tr("btn_open_game"), desc: u.tr("dt_need_game"), pic: art.Precinct, act: u.playFriends})
	}
	return append(r, row{kind: kButton, id: "close", label: u.tr("btn_close_friends"), desc: u.tr("ds_close"), pic: art.Street, act: u.stopServer})
}

// ---- joining a friend

func (u *ui) joinRows() []row {
	st := &u.st
	if j := st.Joined; j.State == "open" {
		return u.joinedRows()
	}
	r := []row{{label: u.tr("h_servers")}}
	for _, h := range st.Hosts {
		text, desc := u.tr("srv_no_room"), u.tr("ds_knock", h.Name)
		switch {
		case !h.Same:
			text, desc = u.tr("srv_version"), u.tr("ds_version", h.Name)
		case h.Room:
			text = u.tr("srv_room", strconv.Itoa(h.Players), strconv.Itoa(roomSize))
		}
		if h.Known && h.Same {
			desc = u.tr("ds_known", h.Name)
		}
		r = append(r, row{kind: kButton, id: "host" + h.ID, label: h.Name, desc: desc, pic: art.Partners, text: text, off: !h.Same,
			act: func() { u.knock(map[string]any{"id": h.ID}) }})
	}
	if len(st.Hosts) > 0 {
		return r
	}
	r = append(r, row{kind: kNote, id: "search", label: u.tr("searching"), desc: u.tr("ds_searching"), pic: art.Partners, wait: true})
	if u.t-u.pageAt < searchTime && u.vpn() {
		return r
	}
	r = append(r, row{label: u.tr("h_not_found")})
	if !u.vpn() {
		r = append(r, row{kind: kButton, id: "radmin", label: u.tr("btn_radmin"), desc: u.tr("ds_no_network"), pic: art.Partners, act: func() { openSite(radminSite) }})
	}
	return append(r, row{kind: kText, id: "hostip", label: u.tr("lbl_address"), desc: u.tr("ds_address"), pic: art.Partners, text: u.hostIP, limit: 21,
		commit: func(s string) bool {
			u.hostIP = strings.TrimSpace(s)
			if u.hostIP == "" {
				return true
			}
			a := address(s)
			if a == "" {
				u.tell(u.tr("bad_address"))
				return false
			}
			u.hostIP = a
			u.knock(map[string]any{"address": a})
			return true
		}})
}

func (u *ui) joinedRows() []row {
	st, j := &u.st, u.st.Joined
	r := []row{{label: u.tr("h_server_of", j.Name)}, {kind: kNote, id: "how", label: u.tr("how_match"), desc: u.tr("ds_how_join", j.Name), pic: art.Fight}}
	if j.Room != "" {
		r = append(r, row{kind: kButton, id: "room", label: u.tr("h_room_code"), desc: u.tr("ds_join_room"), pic: art.Hall, text: j.Room, act: func() { u.copy(j.Room) }})
	}
	r = append(r, row{label: u.tr("tb_game")})
	if !st.Game {
		r = append(r, row{kind: kButton, id: "game", label: u.tr("btn_open_game"), desc: u.tr("dt_need_game"), pic: art.Precinct, act: func() { u.do("rejoin", nil, "", nil) }})
	}
	return append(r, row{kind: kButton, id: "leave", label: u.tr("btn_leave"), desc: u.tr("ds_leave"), pic: art.Street, act: func() { u.do("leave", nil, "", nil) }})
}

// knock asks who hosts to let this player in. The game opens when the answer comes.
func (u *ui) knock(body map[string]any) {
	if !u.noGame() {
		u.do("knock", body, "", nil)
	}
}

// follow opens and closes the box that waits for the host's answer, and tells how it ended.
func (u *ui) follow(was joined) {
	j := u.st.Joined
	ours := u.box != nil && u.box.id == "knock"
	if j.State == "waiting" {
		if u.box == nil {
			u.box = &dialog{id: "knock", text: u.tr("knocking", j.Name), dots: true, labels: []string{u.tr("pr_cancel")},
				acts: []func(){func() { u.do("leave", nil, "", nil) }}, since: u.t}
		}
		return
	}
	if ours {
		u.box = nil
	}
	say := ""
	switch {
	case j.State != was.State && j.State == "refused":
		say = u.tr("refused", j.Name)
	case j.State != was.State && j.State == "lost":
		say = u.tr("lost_host", j.Name)
	case j.Problem != "" && j.Problem != was.Problem:
		say = u.backend(j.Problem)
	}
	if say != "" && u.box == nil {
		u.tell(say)
	} else if say != "" {
		u.note(say)
	}
}

// offer tells about a new version, once.
func (u *ui) offer() {
	if u.st.Update == "" || u.offered || u.box != nil || !u.st.Prepared || u.st.Server {
		return
	}
	u.offered = true
	u.box = &dialog{text: u.tr("update_offer", u.st.Update), labels: []string{u.tr("btn_update"), u.tr("btn_later")}, acts: []func(){u.update, nil}, since: u.t}
}
