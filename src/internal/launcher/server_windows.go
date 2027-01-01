package launcher

import (
	"cmp"
	"crypto/rand"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"renascido/internal/art"
	"renascido/internal/direct"
	"renascido/internal/hub"
	"renascido/internal/listing"
	"renascido/internal/panel"
	"renascido/internal/sfx"
)

// The server of this player: how it will be, and how it is once open.

// ---- before it opens

// setting is a choice about the server that is not open yet.
func (u *ui) setting(id, label, desc, extra, pic string, values []string, at int, set func(int)) row {
	return row{kind: kChoice, id: id, label: u.tr(label), desc: u.tr(desc), extra: extra, pic: pic, values: values, at: at, set: func(i int) { set(i); u.kept() }}
}

func (u *ui) noYes() []string { return []string{u.tr("no"), u.tr("yes")} }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (u *ui) usualName() string {
	if !u.set.named() {
		return u.tr("the_server")
	}
	return short(u.tr("h_server_of", u.set.PlayerName), hub.MaxServer)
}

// locked says whether the server will have a password.
func (u *ui) locked() bool { return !u.fs.Server.Public || u.fs.Server.Password }

func (u *ui) hostRows() []row {
	if u.sight.Hosting {
		return u.openRows()
	}
	s := &u.fs.Server
	who := u.setting("who", "sv_who", "ds_sv_public", u.tr("ds_sv_public2"), art.Partners, []string{u.tr("sv_public"), u.tr("sv_private")}, b2i(!s.Public), func(i int) { s.Public = i == 0 })
	if !s.Public {
		who.desc, who.extra = u.tr("ds_sv_private"), u.tr("ds_sv_private2")
	}
	r := []row{{label: u.tr("sv_yours")},
		{kind: kText, id: "sname", label: u.tr("sv_name"), desc: u.tr("ds_sv_name"), pic: art.Partners, text: cmp.Or(s.Name, u.usualName()), limit: hub.MaxServer,
			commit: func(t string) bool {
				if s.Name = hub.Clean(t, hub.MaxServer); s.Name == u.usualName() {
					s.Name = ""
				}
				u.kept()
				return true
			}}, who}
	if s.Public {
		r = append(r, u.setting("pass", "sv_pass", "ds_sv_pass", "", art.Hall, u.noYes(), b2i(s.Password), func(i int) { s.Password = i == 1 }))
	}
	if u.locked() {
		r = append(r, u.passwordRow("ds_sv_secret"), row{kind: kButton, sub: true, id: "random", label: u.tr("btn_random_pass"), desc: u.tr("ds_random_pass"), pic: art.Hall, act: func() {
			u.password = randomPassword()
			u.note(u.tr("random_done"))
			u.choosen("secret")
		}})
	}
	if s.Public && !s.Password {
		door := u.setting("door", "sv_door", "ds_sv_ask", u.tr("ds_sv_ask2"), art.Partners, []string{u.tr("door_free"), u.tr("sv_ask")}, b2i(s.Confirm), func(i int) { s.Confirm = i == 1 })
		if !s.Confirm {
			door.desc, door.extra = u.tr("ds_sv_free"), u.tr("ds_sv_ask3")
		}
		r = append(r, door)
	}
	if names, ids, at := u.heirs(s.Heir); len(ids) > 1 {
		r = append(r, u.setting("heir", "sv_heir", "ds_sv_heir", u.tr("ds_sv_heir2"), art.Squad, names, at, func(i int) { s.Heir = ids[i] }))
	}
	r = append(r, u.setting("keep", "sv_keep", "ds_sv_keep", u.tr("ds_sv_keep2"), art.Squad, numbers(hub.MaxReserved), s.Reserved, func(i int) { s.Reserved = i }),
		row{kind: kText, id: "hello", label: u.tr("sv_hello"), desc: u.tr("ds_sv_hello"), extra: s.Welcome, pic: art.Squad, text: s.Welcome, limit: hub.MaxWelcome,
			commit: func(t string) bool { s.Welcome = hub.Clean(t, hub.MaxWelcome); u.kept(); return true }})
	if s.Public {
		home := panel.HomeRegion()
		regions := append(slices.Clone(listing.Regions), panel.NoRegion)
		at := slices.Index(regions, cmp.Or(s.Region, home, panel.NoRegion))
		var names []string
		for _, k := range regions {
			names = append(names, u.tr("rg_"+k))
		}
		extra := ""
		if home != "" {
			extra = u.tr("ds_sv_region2")
		}
		r = append(r, u.setting("region", "sv_region", "ds_sv_region", extra, art.Partners, names, max(0, at), func(i int) { s.Region = regions[i] }))
	}
	r = append(r, row{label: u.tr("h_match")}, u.timeRow("ds_dur_friends"), u.botsRow())
	if u.set.FriendBots {
		r = append(r, u.levelRows()...)
	}
	r = append(r, row{label: u.tr("h_advanced")}, u.networkRow())
	missing := ""
	if u.locked() {
		missing = u.passwordFault()
	}
	return append(r, row{kind: kButton, big: true, id: "open", label: u.tr("btn_open_go"), desc: u.tr("ds_sv_open"), extra: missing, off: u.st.Setup.Game == "", act: u.openServer})
}

func (u *ui) botsRow() row {
	r := u.onOff("fbots", "lbl_fill_bots", "ds_fill_bots", &u.set.FriendBots)
	r.pic = art.Fight
	return r
}

func numbers(most int) (l []string) {
	for i := range most + 1 {
		l = append(l, strconv.Itoa(i))
	}
	return l
}

// passwordRow is where the password is written. It is kept only while the launcher is open.
func (u *ui) passwordRow(desc string) row {
	r := row{kind: kText, id: "secret", label: u.tr("sv_secret"), desc: u.tr(desc), pic: art.Hall, text: u.password, limit: hub.MaxPassword, secret: !u.shown["secret"],
		commit: func(t string) bool {
			was := u.password
			if u.password = strings.TrimSpace(t); u.password != "" {
				if f := u.passwordFault(); f != "" {
					u.password = was
					u.tell(f)
					return false
				}
			}
			return true
		}}
	if u.password != "" {
		r.moreText = u.tr(map[bool]string{true: "btn_show", false: "btn_hide"}[r.secret])
		r.more = func() { u.shown["secret"] = !u.shown["secret"]; u.cue(sfx.Turn) }
	}
	return r
}

// randomPassword is one that nobody guesses, in letters that are not taken for one another.
func randomPassword() string {
	const letters = "abcdefghjkmnpqrstuvwxyz23456789" // 31: 12 of them are 59 bits
	b := make([]byte, 0, 14)
	for i := range 12 {
		if i > 0 && i%4 == 0 {
			b = append(b, '-')
		}
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		if err != nil {
			panic(err) // Windows always has some
		}
		b = append(b, letters[n.Int64()])
	}
	return string(b)
}

// passwordFault is what is wrong with the password for the kind of server chosen, "" = nothing.
func (u *ui) passwordFault() string {
	switch n := len([]rune(u.password)); {
	case n == 0:
		return u.tr("sv_need_pass")
	case u.fs.Server.Public && n < hub.MinListed:
		return u.tr("er_short")
	}
	return ""
}

// networkRow is through where people come, besides the internet: the house or a VPN, which are only offered while on.
func (u *ui) networkRow() row {
	s := &u.fs.Server
	names, ids, at := []string{u.tr("nt_net")}, []string{""}, 0
	for _, n := range u.st.Networks {
		name := n.Name
		if n.Kind == "lan" {
			name = u.tr("net_lan")
		}
		if s.Network && (n.ID == u.set.Network || at == 0 && u.set.Network == "" && n.Kind != "lan") {
			at = len(ids)
		}
		names, ids = append(names, u.tr("nt_and", name)), append(ids, n.ID)
	}
	r := u.setting("net", "nt_label", "ds_nt_net", u.tr("ds_nt_more"), art.Partners, names, at, func(i int) {
		if s.Network = i > 0; i > 0 {
			u.set.Network = ids[i]
			u.changed()
		}
	})
	if at > 0 {
		r.desc, r.extra = u.tr("ds_nt_and"), u.tr("your_address", u.st.Networks[at-1].IP)+"\n"+u.tr("fw_once")
	}
	return r
}

// openServer opens it as it was chosen. The first time of each kind of public server, it tells what being public means.
func (u *ui) openServer() {
	switch {
	case u.noGame():
	case u.locked() && u.passwordFault() != "":
		u.cue(sfx.Error)
		u.choosen("secret")
		u.reveal = true
		u.tell(u.passwordFault())
	case u.sight.inside():
		u.askTo(u.tr("join_leave_first", u.serverName()), u.tr("btn_open_go"), u.openKnowing)
	default:
		u.openKnowing()
	}
}

// publicKind is which public server this is, as a bit of habits.Told. 0 = it is private.
func publicKind(s panel.ServerChoices) int {
	switch {
	case !s.Public:
		return 0
	case s.Password:
		return 1
	case s.Confirm:
		return 2
	}
	return 4
}

// openKnowing opens it after the player knows that whoever reads the public list with care finds the address of this PC,
// whatever the entrance is. The safe answer is the one already chosen. Who said yes is not asked again for that kind.
func (u *ui) openKnowing() {
	s := &u.fs.Server
	kind := publicKind(*s)
	if kind&^u.toldPublic == 0 {
		u.reallyOpen()
		return
	}
	private := func() {
		s.Public = false
		u.kept()
		u.choosen("secret")
		u.reveal = true
		if u.passwordFault() == "" {
			u.reallyOpen()
			return
		}
		u.note(u.tr("sv_need_pass"))
	}
	u.box = &dialog{text: u.tr("sv_ip_warning"), labels: []string{u.tr("sv_make_private"), u.tr("sv_go_public"), u.tr("pr_back")},
		acts: []func(){private, func() { u.know(kind); u.reallyOpen() }, nil}, since: u.t}
}

func (u *ui) know(kind int) {
	u.toldPublic |= kind
	u.habit()
}

func (u *ui) reallyOpen() {
	open := func() {
		f, prefs := u.fs, u.set.body()
		u.fsAt, u.saveAt = 0, 0
		s := f.Server
		pass := hub.Secret("")
		if u.locked() {
			pass = hub.Secret(u.password)
		}
		_, ids, heir := u.heirs(s.Heir)
		o := panel.ServerOptions{Settings: hub.Settings{Name: cmp.Or(s.Name, u.usualName()), Welcome: s.Welcome, Public: s.Public, Password: &pass, Confirm: s.Public && s.Confirm && !s.Password, Reserved: s.Reserved},
			Network: s.Network, Heir: ids[heir]}
		wait := u.tr("sv_opening")
		if s.Network {
			wait = u.tr("fw_wait")
		}
		note := ""
		u.work(wait, func() error {
			if e, _ := u.h.Do("save", prefs)["error"].(string); e != "" {
				return fmt.Errorf("%s", e)
			}
			if err := u.p.SaveFriendSettings(f); err != nil {
				return err
			}
			if err := u.p.OpenServer(o); err != nil {
				return err
			}
			now := u.p.FriendSettings() // the usual name is not one the player chose
			now.Server.Name = s.Name
			u.p.SaveFriendSettings(now)
			var err error
			note, err = u.p.OpenGame()
			return err
		}, func(err error) {
			if err != nil {
				u.wrong(err)
			} else if note != "" {
				u.note(u.backend(note))
			}
			u.choosen("")
			u.scroll, u.reveal = 0, true
		})
	}
	u.sure("confirm_online", open)
}

// ---- with it open

// askRows are the people who want to come in.
func (u *ui) askRows() (r []row) {
	s := u.sight
	if !s.may(hub.Accept) {
		return nil
	}
	r = []row{{label: u.tr("h_requests")}}
	for _, a := range s.View.Asking {
		name, k := s.People[a.ID], "ds_ask_new"
		if name.Met {
			k = "ds_ask_met"
		}
		extra := u.tr("ds_ask_ip")
		if name.Twin {
			extra = u.tr("ds_twin") + "\n\n" + extra
		}
		called := short(s.called(a.ID, a.Name), hub.MaxName)
		r = append(r, row{kind: kAsk, id: "ask" + a.ID, label: called, desc: u.tr(k, called), extra: extra, pic: art.Partners,
			values: []string{u.tr("btn_accept"), u.tr("btn_refuse")}, set: func(i int) {
				do := []string{hub.Accept, hub.Refuse}[i]
				u.act("ask"+a.ID, hub.Act{Do: do, ID: a.ID}, func() {
					if do == hub.Accept {
						u.note(u.tr("accepted", called))
					}
				})
			}})
	}
	if len(r) == 1 {
		if u.sight.Hosting {
			return append(r, row{kind: kNote, id: "noask", label: u.tr("no_requests"), desc: u.tr("ds_no_requests"), pic: art.Partners, wait: true})
		}
		return nil
	}
	return r
}

// peopleRows are everybody inside, who waits for a seat, and the call to the match.
func (u *ui) peopleRows() []row {
	s := u.sight
	v := s.View
	r := []row{{label: u.tr("h_here_of", strconv.Itoa(len(v.Members)), strconv.Itoa(v.Server.Seats))}}
	for _, m := range v.Members {
		name, text := u.person(m)
		x := row{kind: kButton, id: "p" + m.ID, label: name, text: text, desc: u.tr("ds_person", short(s.called(m.ID, m.Name), hub.MaxName)), pic: art.Squad, act: func() { u.openPerson(m.ID) }}
		if m.ID == v.You {
			x.desc, x.act = u.tr("ds_you"), func() { u.enterFrom("profile", u.page) }
		}
		if m.Dropped != 0 {
			x.extra = u.tr("ds_dropped")
		}
		r = append(r, x)
	}
	if len(v.Members) == 1 && s.Hosting {
		r = append(r, row{kind: kNote, id: "alone", label: u.tr("nobody_yet"), desc: u.tr("ds_nobody_yet"), pic: art.Squad})
	}
	for i, a := range v.InLine {
		r = append(r, row{kind: kFact, id: "q" + a.ID, label: short(s.called(a.ID, a.Name), hub.MaxName), text: u.tr("in_line", strconv.Itoa(i+1)), desc: u.tr("ds_in_line"), pic: art.Squad})
	}
	if s.may(hub.Call) && len(v.Members) > 1 {
		x := row{kind: kButton, id: "call", label: u.tr("btn_call"), text: u.tr("n_ready", strconv.Itoa(v.Ready), strconv.Itoa(v.Of)), desc: u.tr("ds_call"), pic: art.Fight,
			act: func() { u.act("call", hub.Act{Do: hub.Call}, func() { u.note(u.tr("called")) }) }}
		var not []string
		for _, m := range v.Members {
			if !m.Ready && m.Dropped == 0 && m.Role != hub.Host {
				not = append(not, short(s.called(m.ID, m.Name), hub.MaxName))
			}
		}
		if len(not) > 0 {
			x.extra = u.tr("ds_not_ready", strings.Join(not, ", "))
		}
		r = append(r, x)
	}
	return r
}

// roomRows are how to play together once the game is open.
func (u *ui) roomRows() []row {
	room, how := u.sight.room(), u.tr("ds_how_host")
	if !u.sight.Hosting {
		room, how = cmp.Or(room, u.st.Joined.Room), u.tr("ds_how_join", cmp.Or(u.hostName(), u.st.Joined.Name))
	}
	r := []row{{label: u.tr("h_how")}, {kind: kNote, id: "how", label: u.tr("how_match"), desc: how, pic: art.Fight}}
	if room != "" {
		code := u.secretRow("room", "h_room_code", "ds_join_room", room)
		code.pic = art.Hall
		return append(r, code)
	}
	if u.sight.Hosting {
		r = append(r, row{kind: kNote, id: "noroom", label: u.tr("no_room"), desc: u.tr("ds_make_room"), pic: art.Hall})
	}
	return r
}

func (s *sight) room() string {
	if s.View == nil {
		return ""
	}
	return s.View.Room
}

// gameRow opens the game, while it is not open.
func (u *ui) gameRow() []row {
	if u.st.Game {
		return nil
	}
	return []row{{kind: kButton, id: "game", label: u.tr("btn_open_game"), desc: u.tr("ds_open_game"), pic: art.Precinct, act: u.openGame}}
}

func (u *ui) openGame() {
	if u.noGame() {
		return
	}
	u.called = ""
	if u.sight.old() {
		u.do("rejoin", nil, "", nil)
		return
	}
	note := ""
	u.work(u.tr("wait"), func() (err error) { note, err = u.p.OpenGame(); return err }, func(err error) {
		if err != nil {
			u.wrong(err)
		} else if note != "" {
			u.note(u.backend(note))
		}
	})
}

// change is the server with something different.
func (u *ui) change(f func(*hub.Settings)) hub.Act {
	v := u.sight.View.Server
	s := hub.Settings{Name: v.Name, Welcome: v.Welcome, Public: v.Public, Confirm: v.Confirm, Reserved: v.Reserved, Locked: v.Locked}
	if w, ok := u.chose["keep"]; ok && u.t < w.until {
		s.Reserved = w.at
	}
	f(&s)
	return hub.Act{Do: hub.Change, Settings: &s}
}

func (u *ui) openRows() []row {
	s := u.sight
	if s.Phase == panel.PhaseClosing || s.View == nil {
		k := "sv_opening"
		if s.Phase == panel.PhaseClosing {
			k = "sv_closing"
		}
		return []row{{label: u.tr("h_server")}, {kind: kNote, id: "busy", label: u.tr(k), desc: u.tr("ds_wait_server"), pic: art.Partners, wait: true}}
	}
	v := s.View
	r := append(u.askRows(), u.peopleRows()...)
	r = append(r, u.gameRow()...)
	r = append(r, row{label: u.tr("h_server")})
	r = append(r, u.voteOpenRows()...)
	r = append(r, u.codeRow())
	if v.Server.Owes { // it was of somebody else
		r = append(r, row{kind: kButton, id: "gopublic", label: u.tr("btn_go_public"), text: u.tr("closed_now"), desc: u.tr("ds_owes"), extra: u.tr("ds_go_public"), pic: art.Partners, act: u.publishTaken},
			row{kind: kButton, id: "owes", label: u.tr("btn_set_pass"), desc: u.tr("ds_owes"), extra: u.tr("ds_owes_pass"), pic: art.Hall, act: func() { u.setPassword(true) }})
	} else {
		r = append(r, u.livePassword()...)
		r = append(r, u.doorRow())
	}
	r = append(r, u.keepRow(),
		row{kind: kButton, id: "vote", label: u.tr("btn_ask_vote"), desc: u.tr("ds_vote"), pic: art.Squad, act: func() { u.enterFrom("vote", u.page) }},
		u.scoreRow(), u.heirRow(),
		row{kind: kButton, id: "bans", label: u.tr("h_banned"), text: strconv.Itoa(len(s.bans)), desc: u.tr("ds_bans"), pic: art.Street, act: func() { u.enterFrom("bans", u.page) }},
		row{kind: kText, id: "sname", label: u.tr("sv_name"), desc: u.tr("ds_sv_name"), pic: art.Partners, text: v.Server.Name, limit: hub.MaxServer, commit: func(t string) bool {
			if t = hub.Clean(t, hub.MaxServer); t != "" {
				u.act("sname", u.change(func(s *hub.Settings) { s.Name = t }), nil)
			}
			return true
		}},
		row{kind: kText, id: "hello", label: u.tr("sv_hello"), desc: u.tr("ds_sv_hello"), extra: v.Server.Welcome, pic: art.Squad, text: v.Server.Welcome, limit: hub.MaxWelcome, commit: func(t string) bool {
			u.act("hello", u.change(func(s *hub.Settings) { s.Welcome = t }), nil)
			return true
		}})
	r = append(r, u.roomRows()...)
	r = append(r, row{label: u.tr("h_your_match")}, u.timeRow("ds_dur_friends"), u.botsRow())
	if u.set.FriendBots {
		r = append(r, u.levelRows()...)
	}
	return append(r, row{label: u.tr("sv_more")},
		row{kind: kButton, id: "newcode", label: u.tr("btn_new_code"), desc: u.tr("ds_new_code"), pic: art.Partners, act: func() {
			u.run("newcode", u.p.NewCode, func() { u.note(u.tr("new_code_done")) })
		}},
		row{kind: kButton, id: "invite", label: u.tr("h_invite"), desc: u.tr("ds_invite"), pic: art.Partners, act: func() { u.enterFrom("invite", u.page) }},
		row{kind: kButton, id: "close", label: u.tr("btn_close_server"), desc: u.tr("ds_close_server"), pic: art.Street, act: u.closeServer})
}

func (u *ui) closeServer() {
	text := u.tr("confirm_close_empty")
	if v := u.sight.View; v != nil && len(v.Members) > 1 {
		text = u.tr("confirm_close", strconv.Itoa(len(v.Members)-1))
	}
	end := func(wait string, f func() error, note string) func() {
		return func() {
			u.work(wait, f, func(err error) {
				if err != nil {
					u.wrong(err)
					return
				}
				u.note(u.tr(note))
			})
		}
	}
	closing := end(u.tr("sv_closing"), u.p.CloseServer, "closed_server")
	if v := u.sight.View; v != nil && len(v.Members) > 1 {
		u.box = &dialog{text: text, labels: []string{u.tr("btn_close_all"), u.tr("btn_pass_server"), u.tr("pr_back")},
			acts: []func(){closing, end(u.tr("sv_passing"), u.p.PassServer, "passed_server"), nil}, sel: 2, since: u.t}
		return
	}
	u.askTo(text, u.tr("btn_close_server"), closing)
}

// secretRow is something to give to friends that a stream must not show. Clicking copies it without showing it.
func (u *ui) secretRow(id, label, desc, secret string) row {
	r := row{kind: kButton, id: id, label: u.tr(label), desc: u.tr(desc), extra: u.tr("ds_hidden"), pic: art.Partners, text: dots(secret), act: func() { u.copy(secret) }}
	r.moreText = u.tr("btn_show")
	if u.shown[id] {
		r.text, r.moreText = secret, u.tr("btn_hide")
	}
	r.more = func() { u.shown[id] = !u.shown[id]; u.cue(sfx.Turn) }
	return r
}

func dots(secret string) string {
	return strings.Map(func(c rune) rune {
		if c == '-' {
			return c
		}
		return '•'
	}, secret)
}

func (u *ui) codeRow() row {
	s := u.sight
	switch s.CodeState {
	case panel.CodeReady:
		return u.secretRow("code", "sv_code", "ds_sv_code", string(s.Code))
	case panel.CodeFailed:
		return row{kind: kFact, id: "code", label: u.tr("sv_code"), text: u.tr("code_failed"), desc: u.sentence(s.Problem), extra: u.tr("ds_code_failed"), pic: art.Partners}
	}
	return row{kind: kNote, id: "code", label: u.tr("code_making"), desc: u.tr("ds_code_making"), pic: art.Partners, wait: true}
}

// livePassword puts a password, takes it off, copies it and changes it. The one of a server opened before the launcher was
// closed is not known here any more: it can only be changed.
func (u *ui) livePassword() []row {
	v := u.sight.View.Server
	r := []row{{kind: kChoice, id: "lpass", label: u.tr("sv_pass"), desc: u.tr("ds_sv_pass_live"), pic: art.Hall, values: u.noYes(), at: b2i(v.Password), set: func(i int) { u.setPassword(i == 1) }}}
	if !v.Password {
		return r
	}
	if u.password != "" {
		code := u.secretRow("lcopy", "sv_secret", "ds_sv_pass_copy", u.password)
		code.sub = true
		r = append(r, code)
	}
	return append(r, row{kind: kButton, id: "lnew", label: u.tr("sv_change_pass"), desc: u.tr("ds_sv_change_pass"), pic: art.Hall, sub: true, act: func() { u.setPassword(true) }})
}

func (u *ui) setPassword(on bool) {
	if !on {
		none := hub.Secret("")
		u.act("lpass", u.change(func(s *hub.Settings) { s.Password, s.Confirm = &none, u.fs.Server.Confirm }), func() { u.password = "" })
		return
	}
	f := newField(hub.MaxPassword, true)
	use := func(text string) {
		if n := len([]rune(text)); n == 0 || u.sight.View != nil && u.sight.View.Server.Public && n < hub.MinListed {
			u.tell(u.tr("er_short"))
			return
		}
		p := hub.Secret(text)
		u.act("lpass", u.change(func(s *hub.Settings) { s.Password = &p }), func() { u.password = text })
	}
	set := func() { use(f.Message()) }
	random := func() { use(randomPassword()); u.note(u.tr("random_done")) }
	u.box = &dialog{text: u.tr("sv_new_pass"), labels: []string{u.tr("pr_ok"), u.tr("btn_random_pass"), u.tr("pr_back")}, acts: []func(){set, random, nil}, since: u.t, field: f, hint: u.tr("pw_hint")}
	u.writing(f)
}

func (u *ui) doorRow() row {
	v := u.sight.View.Server
	at := b2i(v.Confirm)
	if v.Locked {
		at = 2
	}
	r := row{id: "door", label: u.tr("sv_door"), pic: art.Hall, values: []string{u.tr("door_free"), u.tr("door_confirm"), u.tr("door_locked")}, at: at}
	if !v.Public {
		r.values, r.at = []string{u.tr("door_pass"), u.tr("door_locked")}, b2i(v.Locked)
	}
	last := len(r.values) - 1
	r = u.live(r, func(i int) (hub.Act, bool) {
		if v.Public && !v.Password && i == 0 {
			set := func(confirm bool) func() {
				return func() {
					u.chose["door"] = wanted{b2i(confirm), u.t + 3}
					u.act("door", u.change(func(s *hub.Settings) { s.Locked, s.Confirm = false, confirm }), nil)
				}
			}
			u.box = &dialog{text: u.tr("sv_free_warning"), labels: []string{u.tr("sv_ask"), u.tr("sv_leave_free"), u.tr("pr_back")}, acts: []func(){set(true), set(false), nil}, since: u.t}
			return hub.Act{}, false
		}
		return u.change(func(s *hub.Settings) {
			if s.Locked = i == last; !s.Locked && v.Public {
				s.Confirm = i == 1
			}
		}), true
	})
	k := []string{"ds_sv_free", "ds_sv_ask", "ds_locked"}
	if !v.Public {
		k = []string{"ds_sv_private", "ds_locked"}
	}
	r.desc, r.extra = u.tr(k[r.at]), u.tr("ds_locked")
	if r.at == last {
		r.extra = ""
	}
	return r
}

func (u *ui) keepRow() row {
	return u.live(row{id: "keep", label: u.tr("sv_keep"), desc: u.tr("ds_sv_keep"), extra: u.tr("ds_sv_keep2"), pic: art.Squad, values: numbers(hub.MaxReserved), at: u.sight.View.Server.Reserved},
		func(i int) (hub.Act, bool) { return u.change(func(s *hub.Settings) { s.Reserved = i }), true })
}

// heirs are those who may be chosen before the server opens: the friends that come in without asking. A choice that is not one
// of them any more counts as automatic here.
func (u *ui) heirs(now string) (names, ids []string, at int) {
	names, ids = []string{u.tr("heir_auto")}, []string{""}
	for _, f := range u.set.Friends {
		if f.ID == "" || f.Access != "" {
			continue
		}
		if f.ID == now {
			at = len(ids)
		}
		names, ids = append(names, short(f.shown(), hub.MaxName)), append(ids, f.ID)
	}
	return names, ids, at
}

// heirRow is who takes over if this PC drops.
func (u *ui) heirRow() row {
	v := u.sight.View
	names, ids, at := []string{u.tr("heir_auto")}, []string{""}, 0
	for _, m := range v.Members {
		if m.ID == v.You || m.Dropped != 0 {
			continue
		}
		if m.ID == v.Heir {
			at = len(ids)
		}
		names, ids = append(names, short(u.sight.called(m.ID, m.Name), hub.MaxName)), append(ids, m.ID)
	}
	extra := u.tr("ds_sv_heir2")
	if x := u.sight.HeirNo; x.ID != "" {
		extra = u.tr("heir_no", short(u.sight.called(x.ID, x.Name), hub.MaxName))
	}
	return u.live(row{id: "heir", label: u.tr("sv_heir"), desc: u.tr("ds_sv_heir"), extra: extra, pic: art.Squad, values: names, at: at},
		func(i int) (hub.Act, bool) { return hub.Act{Do: hub.MakeHeir, ID: ids[i]}, true })
}

func (u *ui) scoreRow() row {
	v := u.sight.View
	text := ""
	for i, x := range v.Score {
		if x.ID == v.You && v.Matches > 0 {
			text = u.tr("place_"+strconv.Itoa(min(i+1, 4)), strconv.Itoa(i+1))
		}
	}
	return row{kind: kButton, id: "score", label: u.tr("h_score"), text: text, desc: u.tr("ds_score"), pic: art.Fight, act: func() { u.enterFrom("score", u.page) }}
}

// ---- plan B: the long code, for one person at a time

func (u *ui) inviteRows() []row {
	r := []row{{label: u.tr("h_invite")},
		{kind: kButton, id: "make", label: u.tr("iv_make"), text: u.tr("wy_step", "1"), desc: u.tr("ds_iv_make"), extra: u.tr("ds_iv_ip"), pic: art.Partners, act: func() {
			code := hub.Secret("")
			u.work(u.tr("iv_making"), func() (err error) { code, err = u.p.Invite(); return err }, func(err error) {
				if err != nil {
					u.wrong(err)
					return
				}
				u.invited = true
				u.copy(string(code))
				u.note(u.tr("iv_copied"))
				u.choosen("answer")
			})
		}},
		{kind: kButton, id: "answer", label: u.tr("iv_answer"), text: u.tr("wy_step", "2"), desc: u.tr("ds_iv_answer"), pic: art.Partners, off: !u.invited, act: func() {
			text := strings.TrimSpace(u.paste())
			if _, err := direct.ReadCode(text); err != nil && len(text) < 40 {
				u.cue(sfx.Error)
				u.tell(u.tr("wy_nothing"))
				return
			}
			u.run("answer", func() error { return u.p.AnswerInvite(text) }, func() { u.invited = false; u.tell(u.tr("iv_done")) })
		}}}
	return r
}

// ---- the votes

func voted(v *hub.View) bool {
	return v.Vote != nil && slices.ContainsFunc(v.Vote.Ballots, func(b hub.Ballot) bool { return b.ID == v.You })
}

// voteLeft is how many seconds there still are to vote.
func (u *ui) voteLeft() int {
	s := u.sight
	if s.View == nil || s.View.Vote == nil || s.View.Vote.Over {
		return 0
	}
	return max(0, int(time.Duration(s.View.Vote.Left)*time.Millisecond-u.now().Sub(s.At))/int(time.Second))
}

// voteOpenRows are the vote going on: one line for each answer. The result is a line for as long as the server keeps it.
func (u *ui) voteOpenRows() (r []row) {
	s := u.sight
	if s.View == nil || s.View.Vote == nil {
		return nil
	}
	v := s.View.Vote
	who := make([][]string, len(v.Options))
	mine := -1
	for _, b := range v.Ballots {
		if b.Choice < 0 || b.Choice >= len(who) {
			continue
		}
		name := short(s.called(b.ID, b.Name), hub.MaxName)
		if b.ID == s.View.You {
			mine, name = b.Choice, u.tr("you")
		}
		who[b.Choice] = append(who[b.Choice], name)
	}
	if v.Over {
		text := u.tr("vote_tie")
		if v.Winner >= 0 && v.Winner < len(v.Options) {
			text = u.tr("vote_won", v.Options[v.Winner])
		}
		return []row{{kind: kFact, id: "voted", label: v.Question, text: text, desc: v.Question + "\n\n" + text, extra: u.ballots(v, who), pic: art.Squad}}
	}
	left := u.voteLeft()
	r = append(r, row{kind: kFact, id: "voteq", label: v.Question, text: fmt.Sprintf("%d s", left), desc: u.tr("ds_vote_now", short(v.By, hub.MaxName), v.Question), extra: u.ballots(v, who), pic: art.Squad})
	for i, o := range v.Options {
		text := u.count(len(who[i]), "n_vote_1", "n_votes")
		if mine == i {
			text = u.tr("your_vote") + " · " + text
		}
		r = append(r, row{kind: kButton, sub: true, id: "opt" + strconv.Itoa(i), label: o, text: text, desc: u.tr("ds_vote_now", short(v.By, hub.MaxName), v.Question), extra: u.ballots(v, who), pic: art.Squad,
			off: left == 0, act: func() { u.act("opt", hub.Act{Do: hub.Choose, Vote: v.ID, Choice: i}, nil) }})
	}
	return r
}

func (u *ui) ballots(v *hub.Vote, who [][]string) string {
	var l []string
	for i, o := range v.Options {
		if len(who[i]) > 0 {
			l = append(l, o+": "+strings.Join(who[i], ", "))
		}
	}
	return strings.Join(l, "\n")
}

var voteTimes = []int{15, 30, 60}

func (u *ui) voteRows() []row {
	if u.ask4 == nil {
		u.ask4 = []string{u.tr("vote_again"), u.tr("yes"), u.tr("no"), "", ""}
	}
	r := u.voteOpenRows()
	if r != nil {
		r = append([]row{{label: u.tr("h_vote_now")}}, r...)
	}
	open := u.voteLeft() > 0
	r = append(r, row{label: u.tr("h_new_vote")})
	for i, t := range u.ask4 {
		x := row{kind: kText, id: "v" + strconv.Itoa(i), label: u.tr("vote_answer", strconv.Itoa(i)), desc: u.tr("ds_vote_answer"), pic: art.Squad, text: t, limit: hub.MaxOption}
		if i == 0 {
			x.label, x.desc, x.limit = u.tr("vote_question"), u.tr("ds_vote_question"), hub.MaxQuestion
		}
		x.commit = func(t string) bool { u.ask4[i] = strings.TrimSpace(t); return true }
		r = append(r, x)
	}
	return append(r, row{kind: kChoice, id: "vt", label: u.tr("vote_time"), desc: u.tr("ds_vote_time"), pic: art.Squad, values: []string{"15 s", "30 s", "1 min"}, at: u.askFor, set: func(i int) { u.askFor = i }},
		row{kind: kButton, id: "go", label: u.tr("btn_ask_group"), desc: u.tr("ds_ask_group"), pic: art.Squad, off: open, act: func() {
			a := hub.Act{Do: hub.Ask, Text: u.ask4[0], Seconds: voteTimes[u.askFor]}
			for _, o := range u.ask4[1:] {
				if o != "" {
					a.Options = append(a.Options, o)
				}
			}
			u.act("asking", a, func() { u.note(u.tr("vote_began")); u.choosen("voteq"); u.reveal = true })
		}})
}

// ---- the score of the night

func (u *ui) scoreRows() []row {
	v := u.sight.View
	if v == nil {
		return []row{{label: u.tr("h_score")}, {kind: kNote, id: "none", label: u.tr("score_none")}}
	}
	since := u.tr("ds_score_since", time.Unix(v.Server.Since, 0).Format("15:04"))
	r := []row{{label: u.tr("h_score")}}
	if v.Matches > 0 {
		r[0].label += " · " + u.count(v.Matches, "n_match_1", "n_matches")
	}
	for i, x := range v.Score {
		name := short(u.sight.called(x.ID, x.Name), hub.MaxName)
		if x.ID == v.You {
			name = u.tr("p_you", name)
		}
		r = append(r, row{kind: kFact, id: "s" + x.ID, label: u.tr("nth", strconv.Itoa(i+1)) + "  " + name, text: u.count(x.Wins, "n_win_1", "n_wins") + " · " + u.count(x.Points, "n_point_1", "n_points"),
			desc: since, extra: u.tr("ds_score_end"), pic: art.Fight})
	}
	if len(v.Score) == 0 {
		return append(r, row{kind: kNote, id: "none", label: u.tr("score_none"), desc: since, extra: u.tr("ds_score_end"), pic: art.Fight})
	}
	if u.sight.may(hub.Zero) {
		r = append(r, row{kind: kButton, id: "zero", label: u.tr("btn_zero"), desc: u.tr("ds_zero"), pic: art.Street, act: func() {
			u.askTo(u.tr("confirm_zero"), u.tr("btn_zero"), func() { u.act("zero", hub.Act{Do: hub.Zero}, nil) })
		}})
	}
	return r
}
