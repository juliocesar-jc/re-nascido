package launcher

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"renascido/internal/art"
	"renascido/internal/hub"
	"renascido/internal/sfx"
)

// The pages that are not settings: which ones there are, how one goes from one to the other, getting the game ready and
// the match against bots. The ones of the server of friends are in the files of their own.

const (
	radminSite = "https://www.radmin-vpn.com"
	issuesSite = "https://github.com/juliocesar-jc/re-nascido/issues/new"
)

var pageTitles = map[string]string{"setup": "h_setup", "host": "mn_host", "friends": "mn_friends", "friend": "mn_friends", "join": "mn_join", "bots": "btn_play_bots", "advanced": "h_advanced",
	"won": "h_achievements", "server": "h_server", "ways": "pg_ways", "person": "h_person", "ban": "h_ban_title", "bans": "h_banned", "score": "h_score", "vote": "vote", "profile": "h_profile",
	"chatlook": "h_chat_look", "invite": "pg_invite"}

// homes is where "back" goes, when it is not the title. Some open from more than one page (see enterFrom).
func homes() map[string]string {
	return map[string]string{"friend": "friends", "advanced": "options", "won": "options", "ways": "join", "person": "server", "ban": "person"}
}

func (u *ui) pageRows() []row {
	f := map[string]func() []row{"setup": u.setupRows, "host": u.hostRows, "friends": u.friendsRows, "friend": u.friendRows, "bots": u.playRows, "advanced": u.advancedRows, "won": u.wonRows,
		"server": u.insideRows, "ways": u.waysRows, "person": u.personRows, "ban": u.banRows, "bans": u.bansRows, "score": u.scoreRows, "vote": u.voteRows, "profile": u.profileRows,
		"chatlook": u.chatRows, "invite": u.inviteRows}[u.page]
	return f()
}

// title is what is written on top of the page.
func (u *ui) title() string {
	switch u.page {
	case "friend":
		return u.friend.shown()
	case "server":
		return u.serverName()
	case "person":
		if m, ok := u.sight.member(u.who); ok {
			return short(u.sight.called(m.ID, m.Name), hub.MaxName)
		}
	case "ban":
		return u.ban.name
	}
	if t := pageTitles[u.page]; t != "" {
		return u.tr(t)
	}
	return u.tr("tab_set")
}

// enter opens a page with one of its rows already chosen.
func (u *ui) enter(page, id string) {
	if page == "join" {
		u.openList(-1)
		return
	}
	u.goTo(func() { u.arrive(page, id) })
}

func (u *ui) arrive(page, id string) {
	u.page, u.tabAt, u.scroll, u.reveal, u.sel[page], u.shown = page, u.t, 0, true, 0, map[string]bool{}
	if id == "" && page == "server" {
		id = u.firstInside()
	}
	u.choosen(id)
}

// firstInside is the row to begin with in somebody's server: who waits for an answer, the vote, or else Ready.
func (u *ui) firstInside() string {
	if s := u.sight; s.may(hub.Accept) && len(s.View.Asking) > 0 {
		return "ask" + s.View.Asking[0].ID
	}
	if s := u.sight; s.View != nil && s.View.Vote != nil && !s.View.Vote.Over && !s.down() {
		return "opt0"
	}
	return "ready"
}

// enterFrom is enter for a page that goes back to the one it was opened from.
func (u *ui) enterFrom(page, from string) {
	u.goTo(func() {
		u.parents[page] = from
		u.arrive(page, "")
	})
}

// choosen puts the selection on the row with this id, if there is one.
func (u *ui) choosen(id string) {
	if id == "" || u.page == "join" {
		return
	}
	if u.page == "" {
		if i := slices.IndexFunc(u.items(), func(x item) bool { return x.id == id }); i >= 0 {
			u.sel[""] = i
		}
		return
	}
	if i := slices.IndexFunc(u.rows(), func(r row) bool { return r.id == id }); i >= 0 {
		u.sel[u.place()] = i
	}
}

// steady runs f, which may add or remove rows, keeping the chosen one: a request that arrives must not end up under a
// key that was meant for something else.
func (u *ui) steady(f func()) {
	id, page := u.chosenID(), u.page
	f()
	if id == "busy" && u.page == "server" { // it is inside now
		id = u.firstInside()
	}
	if id != "" && u.page == page {
		u.choosen(id)
		if u.chosenID() != id {
			u.askAt, u.calmAt = 0, u.t+.6
		}
	}
}

// chosenID is what the player is on, in any page with a list.
func (u *ui) chosenID() string {
	switch {
	case u.page == "":
		l := u.items()
		return l[min(u.sel[""], len(l)-1)].id
	case u.page == "join":
		if l, at := u.serverLines(); at >= 0 {
			return l[at].id
		}
	case pageTitles[u.page] != "":
		rows := u.rows()
		return rows[u.chosen(rows)].id
	}
	return ""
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

// vpn tells whether some network other than the one of the house is on.
func (u *ui) vpn() bool {
	return slices.ContainsFunc(u.st.Networks, func(n network) bool { return n.Kind != "lan" })
}

// offer tells about a new version, once.
func (u *ui) offer() {
	if u.st.Update == "" || u.offered || u.box != nil || !u.st.Prepared || u.st.Server {
		return
	}
	u.offered = true
	u.box = &dialog{text: u.tr("update_offer", u.st.Update), labels: []string{u.tr("btn_update"), u.tr("btn_later")}, acts: []func(){u.update, nil}, since: u.t}
}

// openPage is for who asks from outside the window (see Page).
func (u *ui) openPage(page string) {
	if !u.known || !u.st.Prepared || u.box != nil {
		return
	}
	u.writing(nil)
	u.endEdit(false)
	id, isPlace := strings.CutPrefix(page, "place ")
	switch {
	case isPlace:
		u.openList(-1)
		for _, e := range u.sight.entries(u.st.Hosts) {
			if e.id == id {
				u.joinEntry(e)
				return
			}
		}
	case page == "code":
		u.openList(topCode)
	case page == "won":
		u.openWon()
	case page == "host" || page == "server":
		if u.sight.inside() {
			page = "server"
		}
		if page == "server" && !u.sight.inside() {
			page = "host"
		}
		u.enter(page, "")
	case page == "join":
		u.openList(-1)
	}
}
