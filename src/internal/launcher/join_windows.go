package launcher

import (
	"strconv"
	"strings"
	"time"

	"renascido/internal/art"
	"renascido/internal/canvas"
	"renascido/internal/direct"
	"renascido/internal/hub"
	"renascido/internal/listing"
	"renascido/internal/panel"
	"renascido/internal/sfx"
)

// Going into somebody's server: asking, the password, the waiting and how it ends. Nothing here stops the player from
// doing something else: what is going on shows in a strip along the top, with the way to give up.

// join goes to a server by whatever says where it is.
func (u *ui) join(j panel.Join, name string) {
	if u.noGame() {
		return
	}
	if u.st.Game {
		u.tell(u.tr("join_close_game"))
		return
	}
	do := func() {
		u.lastJoin, u.lastName = j, name
		u.work(u.tr("wait"), func() error { return u.p.JoinServer(j) }, nil)
	}
	switch s := u.sight; {
	case s.Hosting:
		q := "join_close_mine"
		if s.View != nil && len(s.View.Members) > 1 {
			q = "join_close_mine_people"
		}
		u.askTo(u.tr(q), u.tr("btn_join"), do)
	case s.inside():
		u.askTo(u.tr("join_leave_first", u.serverName()), u.tr("btn_join"), do)
	default:
		do()
	}
}

// askTo is a question whose yes says what it does.
func (u *ui) askTo(s, yes string, f func()) {
	u.box = &dialog{text: s, labels: []string{yes, u.tr("pr_back")}, acts: []func(){f, nil}, since: u.t}
}

// joinEntry goes to a server of the table.
func (u *ui) joinEntry(e entry) {
	name := e.name
	if name == "" {
		name = u.tr("h_server_of", e.host)
	}
	switch {
	case e.id == u.sight.Host.ID && (u.sight.inside() || u.sight.going()):
		if u.sight.inside() {
			u.enter("server", "")
		} else {
			u.note(u.tr("join_already"))
		}
	case e.closed:
		u.cue(sfx.Error)
		u.note(u.tr("tb_closed_note", short(name, hub.MaxServer)))
	case e.other:
		u.cue(sfx.Error)
		u.note(u.tr("ds_version", e.host))
	case e.door == listing.Password && !e.near:
		u.askPassword(panel.Join{Where: e.id}, name, u.tr("pw_asks", short(name, hub.MaxServer)))
	default:
		u.join(panel.Join{Where: e.id}, name)
	}
}

// askPassword is the box with a field for the password. It is not kept anywhere.
func (u *ui) askPassword(j panel.Join, name, text string) {
	f := newField(hub.MaxPassword, true)
	enter := func() {
		if f.Message() == "" {
			u.askPassword(j, name, text)
			u.cue(sfx.Error)
			return
		}
		j.Password = hub.Secret(f.Message())
		f.Clear()
		u.join(j, name)
		u.lastJoin.Password = ""
	}
	u.box = &dialog{text: text, labels: []string{u.tr("btn_join"), u.tr("pr_back")}, acts: []func(){enter, nil}, since: u.t, field: f, hint: u.tr("pw_hint")}
	u.writing(f)
}

// joinCode takes what was written in the field for the code: a short code, an address, or the long one.
func (u *ui) joinCode() {
	text := u.table.code.Message()
	u.writing(nil)
	if text == "" {
		return
	}
	if a := address(text); a != "" {
		text = a
	}
	u.join(panel.Join{Where: text}, "")
}

// ---- how it ended

// ended tells why the player is out, once, and then puts it away.
func (u *ui) ended() {
	s := u.sight
	if s.Phase != panel.PhaseOver && s.Phase != panel.PhaseReplaced || u.overTold || u.box != nil || u.busy || u.edit != "" || u.leave > 0 {
		return
	}
	u.overTold = true
	forget := func() { go u.p.LeaveServer() }
	if s.Phase == panel.PhaseReplaced {
		u.cue(sfx.Popup)
		follow := func() { u.work(u.tr("wait"), u.p.FollowServer, nil) }
		u.box = &dialog{text: u.tr("replaced", u.hostName()), labels: []string{u.tr("btn_follow"), u.tr("btn_stay_out")}, acts: []func(){follow, forget}, since: u.t}
		return
	}
	if a := s.Answer; a.State == hub.Password && a.Until == 0 {
		text := u.tr("pw_asks", short(u.lastServer(), hub.MaxServer))
		if a.Wrong {
			text = u.tr("pw_wrong")
			if a.Left > 0 {
				text += " " + u.count(a.Left, "pw_left_1", "pw_left")
			} else if s.Problem != "" {
				text = u.sentence(s.Problem)
			}
			u.cue(sfx.Refused)
		}
		j := u.lastJoin
		u.askPassword(j, u.lastName, text)
		u.box.acts[1] = forget
		return
	}
	if !u.st.Game {
		u.cue(sfx.Refused)
	}
	d := &dialog{text: u.why(s), labels: []string{"OK"}, acts: []func(){forget}, since: u.t}
	if s.Problem != "" && u.lastJoin.Where != "" { // it may work another time, or another way
		d.labels = []string{u.tr("btn_again"), u.tr("h_ways"), u.tr("pr_back")}
		d.acts = []func(){func() { u.join(u.lastJoin, u.lastName) }, func() { forget(); u.enter("ways", "") }, forget}
		if s.Trouble == panel.TroubleBothHard { // trying again gives the same
			d.labels, d.acts = d.labels[1:], d.acts[1:]
		}
	}
	u.box = d
	u.toldByOverlay()
}

// toldByOverlay keeps the box that has just opened quiet while the game is open: the overlay made the sound of it.
func (u *ui) toldByOverlay() {
	if u.st.Game {
		u.heard = u.box
	}
}

// question is what has to be asked as soon as nothing else is on the screen.
type question struct{ took, heir, elsewhere bool }

func (u *ui) questions() {
	s, q := u.sight, &u.toAsk
	if *q == (question{}) || u.box != nil || u.busy || u.edit != "" || u.leave > 0 {
		return
	}
	switch {
	case q.took: // the server is of this player now: what it is called and what it says came from who hosted before
		if q.took = false; !s.Hosting || s.View == nil || !s.View.Server.Owes {
			return
		}
		u.box = &dialog{text: u.tr("took_here") + "\n\n" + u.tr("took_name", s.View.Server.Name), labels: []string{u.tr("btn_go_public"), u.tr("btn_set_pass"), u.tr("btn_keep_closed")},
			acts: []func(){u.publishTaken, func() { u.setPassword(true) }, nil}, sel: 2, since: u.t}
		if w := s.View.Server.Welcome; w != "" {
			u.box.text += "\n" + u.tr("took_hello", w)
		}
	case q.heir:
		if q.heir = false; !s.chosen() {
			return
		}
		u.box = &dialog{text: u.tr("heir_you", u.hostName()), labels: []string{u.tr("btn_heir_no"), u.tr("btn_heir_ok")},
			acts: []func(){func() { u.mayHost(false) }, nil}, sel: 1, since: u.t}
		u.toldByOverlay()
	case q.elsewhere:
		if q.elsewhere = false; s.Elsewhere.ID == "" {
			return
		}
		u.box = &dialog{text: u.tr("elsewhere", short(s.called(s.Elsewhere.ID, s.Elsewhere.Name), hub.MaxName)), labels: []string{u.tr("btn_follow"), u.tr("btn_stay_here")},
			acts: []func(){func() { u.work(u.tr("wait"), u.p.FollowServer, nil) }, func() { go u.p.StayServer() }}, sel: 1, since: u.t}
	}
}

// chosen says whether who hosts wants this player to take over if the connection drops.
func (s *sight) chosen() bool {
	return s.inside() && s.Direct && !s.NotMe && s.set.TakeOver && s.View != nil && s.View.Heir == s.View.You
}

func (u *ui) mayHost(on bool) {
	u.run("mayhost", func() error { u.p.TakeOverHere(on); return nil }, func() {
		if !on {
			u.note(u.tr("heir_refused"))
		}
	})
}

// publishTaken makes a server public that was of somebody else, after the same warning as when opening one. It is told
// every time: nobody here chose to have it.
func (u *ui) publishTaken() {
	none := hub.Secret("")
	u.box = &dialog{text: u.tr("sv_ip_warning"), labels: []string{u.tr("sv_go_public"), u.tr("btn_keep_closed")}, acts: []func(){func() {
		if u.sight.Hosting && u.sight.View != nil {
			u.act("gopublic", u.change(func(s *hub.Settings) { s.Public, s.Confirm, s.Locked, s.Password = true, true, false, &none }), func() { u.note(u.tr("went_public")) })
		}
	}, nil}, sel: 1, since: u.t}
}

func (u *ui) lastServer() string {
	if u.lastName != "" {
		return u.lastName
	}
	return u.serverName()
}

// why is the reason of who is not in any more, or was not let in.
func (u *ui) why(s *sight) string {
	a, name := s.Answer, short(u.lastServer(), hub.MaxServer)
	if k := map[string]string{panel.TroubleBothHard: "tr_hard", panel.TroubleNoWay: "tr_noway", panel.TroubleBoard: "tr_board", panel.TroubleNoCode: "tr_nocode", panel.TroubleAway: "tr_away"}[s.Trouble]; k != "" {
		return u.tr(k)
	}
	if s.Problem != "" {
		return u.sentence(s.Problem)
	}
	k := map[string]string{hub.WhyBanned: "why_banned", hub.WhyKicked: "why_kicked", hub.WhyNo: "why_no", hub.WhyLocked: "why_locked", hub.WhyFull: "why_full",
		hub.WhyBusy: "why_busy", hub.WhyClosed: "why_closed", hub.WhyBad: "why_bad"}[a.Why]
	switch {
	case a.State == hub.Password:
		k = "why_tries"
	case k == "":
		k = "why_lost"
	}
	text := u.tr(k, name)
	if a.Reason != "" {
		text += "\n\n" + u.tr("why_reason", a.Reason)
	}
	switch {
	case a.Until > 0:
		text += "\n\n" + u.tr("why_until", u.when(a.Until))
	case a.Why == hub.WhyBanned:
		text += "\n\n" + u.tr("why_forever")
	}
	return text
}

// when is a moment to come: "20:45", "amanhã, 20:45" or "12/01, 20:45".
func (u *ui) when(at int64) string {
	t := time.Unix(at, 0)
	switch day, clock := until(t, u.now()); day {
	case 0:
		return clock
	case 1:
		return u.tr("tomorrow", clock)
	default:
		return u.tr("on_day", u.date(t), clock)
	}
}

func (u *ui) date(t time.Time) string {
	if u.lang == "en" {
		return t.Format("Jan 2")
	}
	return t.Format("02/01")
}

// now is the clock. The pictures of the tests have one that does not move.
func (u *ui) now() time.Time {
	if u.clock != nil {
		return u.clock()
	}
	return time.Now()
}

// ---- the strip along the top

type strip struct {
	text, does string
	tone       canvas.Colour
	wait       bool
	act        func()
}

// downText says what is going on while who hosts does not answer.
func (u *ui) downText() string {
	s, host := u.sight, u.hostName()
	f := s.Fall
	switch {
	case !s.fell():
		return u.tr("st_lost_host", host)
	case f == nil:
	case f.Here:
		return u.tr("st_fell_here", host)
	case f.Next.ID != "":
		return u.tr("st_heir", host, short(s.called(f.Next.ID, f.Next.Name), hub.MaxName))
	case f.Nobody:
		return u.tr("st_fell_nobody", host)
	}
	return u.tr("st_fell", host)
}

// stripNow is the one thing to tell now, or nil.
func (u *ui) stripNow() *strip {
	s := u.sight
	host := u.hostName()
	quit := func(text string) *strip {
		return &strip{text: text, does: u.tr("btn_give_up"), tone: amber, wait: true, act: func() { u.run("leave", func() error { u.p.LeaveServer(); return nil }, nil) }}
	}
	if u.busy || u.running["leave"] {
		return nil
	}
	switch {
	case s.down():
		x := quit(u.downText())
		x.does, x.tone = u.tr("btn_out"), red
		return x
	case s.Phase == panel.PhaseLooking:
		return quit(u.tr("st_looking"))
	case s.Phase == panel.PhaseAsked:
		return quit(u.tr("knocking", host))
	case s.Phase == panel.PhaseLinking:
		return quit(u.tr("st_linking", host))
	case s.Phase == panel.PhaseReply:
		if u.page == "ways" {
			return quit(u.tr("st_reply"))
		}
		return &strip{text: u.tr("st_reply"), does: u.tr("btn_steps"), tone: amber, act: func() { u.enter("ways", "reply") }}
	case s.Phase == panel.PhaseThere && s.Answer.State == hub.Waiting:
		return quit(u.tr("knocking", host))
	case s.Phase == panel.PhaseThere && s.Answer.State == hub.Queue:
		x := quit(u.tr("st_queue", short(u.lastServer(), hub.MaxServer), strconv.Itoa(max(1, s.Answer.Place))))
		x.does, x.wait = u.tr("btn_out_queue"), false
		return x
	case s.Phase == panel.PhaseThere && s.Answer.State != hub.In:
		return quit(u.tr("st_entering"))
	}
	if page := u.serverPage(); s.may(hub.Accept) && len(s.View.Asking) > 0 && u.page != page {
		a := s.View.Asking[0]
		return &strip{text: u.wantsIn(), does: u.tr("btn_answer"), tone: amber, act: func() { u.enter(page, "ask"+a.ID) }}
	}
	if s.open() && u.called != "" && u.t-u.calledAt < tellFor && !u.st.Game {
		return &strip{text: u.tr("ev_call", u.called), does: u.tr("btn_open_game"), tone: good, act: u.openGame}
	}
	if v := s.View; s.open() && v.Vote != nil && !v.Vote.Over && u.page != u.serverPage() && u.page != "vote" && !voted(v) && u.voteLeft() > 0 {
		return &strip{text: v.Vote.Question, does: u.tr("btn_vote"), tone: amber, act: func() { u.enter(u.serverPage(), "opt0") }}
	}
	if u.opened.id != "" && u.t-u.openedAt < tellFor && !s.open() {
		e := u.opened
		name := e.name
		if name == "" {
			return &strip{text: u.tr("st_opened_plain", short(e.host, hub.MaxName)), does: u.tr("btn_join"), tone: good, act: func() { u.opened = entry{}; u.joinEntry(e) }}
		}
		return &strip{text: u.tr("st_opened", short(e.host, hub.MaxName), short(name, hub.MaxServer)), does: u.tr("btn_join"), tone: good, act: func() { u.opened = entry{}; u.joinEntry(e) }}
	}
	return nil
}

var good, red = canvas.RGB(.45, .86, .55), canvas.RGB(.9, .35, .33)

func (u *ui) wantsIn() string {
	l := u.sight.View.Asking
	if len(l) > 1 {
		return u.tr("want_in", strconv.Itoa(len(l)))
	}
	return u.tr("wants_in", short(u.sight.called(l[0].ID, l[0].Name), hub.MaxName))
}

func (u *ui) stripLeft() float64 { return (u.c.W - min(520, u.c.W-2*u.margin())) / 2 }

func (u *ui) drawStrip() {
	s := u.stripNow()
	if s == nil || u.page == "setup" {
		return
	}
	c := u.c
	w := c.W - 2*u.stripLeft()
	r := canvas.Box(u.stripLeft(), 26, w, 44)
	c.Fill(r, canvas.Grey(.1))
	c.Outline(r, canvas.Grey(1).Alpha(.35), 1)
	c.Fill(canvas.Box(float64(r.L), 26, 3, 44), s.tone)
	bold, f := u.font("sans", 14.5, true), u.font("sans", 14.5, false)
	x, end := float64(r.L)+18, float64(r.R)-14
	bw := c.Width(bold, s.does)
	kw := u.kit.CapWidth(keyExtra)
	b := canvas.Box(end-bw-kw-18, 27, bw+kw+30, 42)
	if u.over(b) {
		c.Fill(b, canvas.Grey(1).Alpha(.1))
	}
	c.Text(bold, s.does, end, 48, canvas.Grey(1), canvas.Right)
	u.kit.Cap(keyExtra, end-bw-kw-8, 48)
	room := float64(b.L) - 10 - x
	if s.wait {
		u.kit.Dots(float64(b.L)-24, 48)
		room -= 48
	}
	c.Text(f, c.Fit(f, s.text, room), x, 48, canvas.Grey(.95), canvas.Left)
	u.touch(hit{r: b, pointer: pointHand, click: func() { u.cue(sfx.Select); s.act() }})
}

// ---- the other ways in

// waysRows are for when the list and the short code are not enough: the network of the house or Radmin, and the long
// code that two people send to each other.
func (u *ui) waysRows() []row {
	s := u.sight
	r := []row{{label: u.tr("wy_long")}}
	if s.Phase == panel.PhaseReply {
		r = append(r, row{kind: kButton, id: "reply", label: u.tr("wy_copy_reply"), desc: u.tr("ds_wy_reply"), pic: art.Partners, text: u.tr("wy_step", "2"),
			act: func() { u.copy(string(s.Reply)) }},
			row{kind: kNote, id: "waitreply", label: u.tr("wy_waiting"), desc: u.tr("ds_wy_waiting"), pic: art.Partners, wait: true},
			row{kind: kButton, id: "giveup", label: u.tr("btn_give_up"), desc: u.tr("ds_give_up"), pic: art.Street, act: func() {
				u.run("leave", func() error { u.p.LeaveServer(); return nil }, nil)
			}})
	} else {
		r = append(r, row{kind: kButton, id: "invite", label: u.tr("wy_paste"), desc: u.tr("ds_wy_paste"), extra: u.tr("wy_when"), pic: art.Partners, text: u.tr("wy_step", "1"), act: func() {
			text := u.paste()
			if _, err := direct.ReadCode(text); err != nil && len(strings.TrimSpace(text)) < 40 {
				u.cue(sfx.Error)
				u.tell(u.tr("wy_nothing"))
				return
			}
			u.join(panel.Join{Where: strings.TrimSpace(text)}, "")
		}})
	}
	r = append(r, row{label: u.tr("wy_near")})
	for _, h := range u.st.Hosts {
		e := entry{id: h.ID, host: h.Name, near: true, other: !h.Same, friend: h.Known, seats: hub.Seats, players: h.Players}
		text, desc := u.tr("srv_no_room"), u.tr("ds_knock", h.Name)
		if !h.Same {
			text, desc = u.tr("srv_version"), u.tr("ds_version", h.Name)
		} else if h.Known {
			desc = u.tr("ds_known", h.Name)
		}
		r = append(r, row{kind: kButton, id: "host" + h.ID, label: h.Name, desc: desc, pic: art.Partners, text: text, off: !h.Same, act: func() { u.joinEntry(e) }})
	}
	if len(u.st.Hosts) == 0 {
		r = append(r, row{kind: kNote, id: "search", label: u.tr("searching"), desc: u.tr("ds_searching"), pic: art.Partners, wait: true})
	}
	r = append(r, row{kind: kText, id: "hostip", label: u.tr("lbl_address"), desc: u.tr("ds_address"), pic: art.Partners, text: u.hostIP, limit: 21,
		commit: func(t string) bool {
			if u.hostIP = strings.TrimSpace(t); u.hostIP == "" {
				return true
			}
			a := address(t)
			if a == "" {
				u.tell(u.tr("bad_address"))
				return false
			}
			u.hostIP = a
			u.join(panel.Join{Where: a}, "")
			return true
		}})
	if !u.vpn() {
		r = append(r, row{kind: kButton, id: "radmin", label: u.tr("btn_radmin"), desc: u.tr("ds_radmin"), extra: u.tr("ds_no_network"), pic: art.Partners, act: func() { openSite(radminSite) }})
	}
	return r
}
