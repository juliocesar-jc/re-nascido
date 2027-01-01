package launcher

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"renascido/internal/hub"
	"renascido/internal/panel"
	"renascido/internal/sfx"
)

// How the server of friends reaches the pages, and how what the player does there reaches the panel.

// feed waits for news of the server of friends. The window takes the last sight there is when it has the time: many at
// once, as when the list of servers is being read, are drawn as one.
func (u *ui) feed() {
	mark := uint64(0)
	for {
		ctx, done := context.WithTimeout(context.Background(), 30*time.Second)
		st := u.p.WaitFriends(ctx, mark)
		done()
		mark = st.Mark
		if u.fresh.Swap(look(u.p, st)) == nil {
			u.post(func() {
				if s := u.fresh.Swap(nil); s != nil {
					u.steady(func() { u.takeSight(s) })
				}
			})
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (u *ui) takeSight(s *sight) {
	was := u.sight
	u.sight = s
	if s.Hosting && !s.Missed.At.IsZero() && s.Missed.At != u.missedAt {
		if u.missedAt = s.Missed.At; u.sighted && u.box == nil && u.edit == "" {
			u.cue(sfx.Refused)
			k := map[bool]string{true: "ms_hard", false: "ms_noway"}[s.Missed.BothHard]
			u.box = &dialog{text: u.tr(k, short(s.Missed.Who.Name, 20)), labels: []string{"OK"}, acts: []func(){func() {}}, since: u.t}
		}
	}
	if u.fsAt == 0 && !u.fsSaving {
		u.fs = s.set
	}
	if !u.sighted {
		u.sighted = true
		for _, e := range s.entries(nil) {
			u.metServers[e.id] = true
		}
		u.chat.skip(s)
		return
	}
	u.chat.take(was, s)
	u.partyNews(was, s)
	u.move(was, s)
}

// move turns the pages that make no sense any more, and opens the one of the server the player has just come into.
func (u *ui) move(was, now *sight) {
	if now.Phase != panel.PhaseOver && now.Phase != panel.PhaseReplaced {
		u.overTold = false
	}
	if came := now.inside() && (now.Old || now.View != nil); came && !u.wasIn {
		u.wasIn = true
		u.table.code.Clear() // the code of somebody is not to stay on the screen
		// with the game open the overlay says it, as the rest of partyNews
		if !u.st.Game {
			u.cue(sfx.Joined)
		}
		if u.page == "join" || u.page == "ways" || u.page == "" {
			u.enter("server", "")
		} else {
			u.note(u.tr("joined_note", u.serverName()))
		}
	} else if !now.inside() {
		u.wasIn = false
	}
	here := now.open() || now.old() || now.inside()
	switch u.page {
	case "server", "person", "ban", "bans", "score", "vote", "invite":
		if now.Hosting && !was.Hosting && u.leave == 0 { // this PC took over
			u.endEdit(false)
			u.enter("host", "")
		} else if !here && u.leave == 0 {
			u.endEdit(false)
			to := "join"
			if was.Hosting {
				to = "host"
			}
			u.enter(to, "")
		} else if u.page == "person" {
			if _, ok := now.member(u.who); !ok && u.leave == 0 {
				u.enter(u.serverPage(), "")
			}
		}
	}
}

// serverPage is where the server the player is on, or hosts, shows.
func (u *ui) serverPage() string {
	if u.sight.Hosting {
		return "host"
	}
	return "server"
}

// serverName is how to call the server, whatever is known of it.
func (u *ui) serverName() string {
	if v := u.sight.View; v != nil && v.Server.Name != "" {
		return v.Server.Name
	}
	if h := u.hostName(); h != "" {
		return u.tr("h_server_of", h)
	}
	return u.tr("the_server")
}

func (u *ui) hostName() string {
	return short(u.sight.called(u.sight.Host.ID, u.sight.Host.Name), hub.MaxName)
}

// short cuts a text of somebody else for the middle of a sentence.
func short(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return s
}

// ---- news

// partyNews is what there is to hear and to see in what changed.
func (u *ui) partyNews(was, now *sight) {
	last := uint64(0)
	if n := len(was.Events); n > 0 && was.open() {
		last = was.Events[n-1].ID
	}
	me := ""
	if now.View != nil {
		me = now.View.You
	}
	// with the game open the overlay plays all that it also tells there, whoever is in front
	twice := u.st.Game
	fresh := !was.open() // the talk of before the player came is not news
	for _, e := range now.Events {
		if e.ID <= last || fresh || !now.open() {
			continue
		}
		mine := e.From == me && me != ""
		switch e.Kind {
		case hub.EvChat:
			if !mine && u.fs.Chat.Sound && (!twice || u.overlayOff()) {
				u.cue(sfx.Message)
			}
		case hub.EvJoined:
			if !twice {
				u.cue(sfx.Joined)
			}
		case hub.EvTook:
			if !twice {
				u.cue(sfx.Online)
			}
			if mine {
				u.toAsk.took = true
			}
		case hub.EvLeft, hub.EvDropped:
			if !twice {
				u.cue(sfx.Left)
			}
		case hub.EvReady:
			if !mine && !twice {
				u.cue(sfx.Ready)
			}
		case hub.EvAllReady:
			if !twice {
				u.cue(sfx.Ready)
			}
		case hub.EvCall:
			if !twice {
				u.cue(sfx.Call)
			}
			if !mine {
				u.called, u.calledAt = short(now.called(e.From, e.Name), hub.MaxName), u.t
				u.attention()
			}
		case hub.EvVote:
			if !mine {
				if !twice {
					u.cue(sfx.Vote)
				}
				u.attention()
			}
		}
	}
	if now.open() {
		for _, a := range now.View.Asking {
			if was.View == nil || !slices.ContainsFunc(was.View.Asking, func(o hub.Asker) bool { return o.ID == a.ID }) {
				if !twice {
					u.cue(sfx.Request)
				}
				u.attention()
			}
		}
	}
	if now.chosen() && !was.chosen() {
		u.toAsk.heir = true
		if !twice {
			u.cue(sfx.Popup)
		}
		u.attention()
	}
	if now.Elsewhere.ID != was.Elsewhere.ID && now.Elsewhere.ID != "" {
		u.toAsk.elsewhere = true
		u.cue(sfx.Popup)
		u.attention()
	}
	if now.HeirNo.ID != was.HeirNo.ID && now.HeirNo.ID != "" {
		u.note(u.tr("heir_no", short(now.called(now.HeirNo.ID, now.HeirNo.Name), hub.MaxName)))
	}
	if now.Hosting && now.CodeState == panel.CodeReady && was.CodeState != panel.CodeReady {
		if !now.CodeBlocked.IsZero() {
			u.note(u.tr("code_blocked"))
		} else if u.page == "host" {
			u.note(u.tr("code_ready"))
		}
	}
	u.friendsOpened(was, now)
}

const tellFor = 20 // seconds that something stays in the strip

// friendsOpened tells when somebody the player knows opens a server.
func (u *ui) friendsOpened(was, now *sight) {
	here := map[string]bool{}
	for _, e := range now.entries(u.st.Hosts) {
		if e.closed {
			continue
		}
		here[e.id] = true
		if !u.metServers[e.id] {
			u.metServers[e.id] = true
			if (e.friend || e.star) && !e.quiet && u.fs.HearFriends && !now.Hosting && !now.inside() && (u.page != "join" || !was.list.At.IsZero()) { // the first look at the list is not news
				u.opened, u.openedAt = e, u.t
				u.cue(sfx.Found)
				u.attention()
			}
		}
	}
	if now.list.At != was.list.At && now.list.Trouble == "" || now.list.KnownAt != was.list.KnownAt { // who closed may open again, and that is news
		for id := range u.metServers {
			if !here[id] {
				delete(u.metServers, id)
			}
		}
	}
}

// overlayOff tells that the player wants nothing of ours over the game: then it does not play the chat either.
func (u *ui) overlayOff() bool { return u.set.OverlayKey == "off" && u.set.OverlayPad == "off" }

// attention makes the button of the taskbar blink while the launcher is behind something else.
func (u *ui) attention() {
	if !u.set.OverlayQuiet && u.w.hwnd != 0 && !u.w.inFront() {
		u.w.flash()
	}
}

// ---- doing things

// run does something in the background without stopping the player. Until it ends, the same thing is not done again.
func (u *ui) run(key string, f func() error, then func()) {
	if u.running[key] {
		return
	}
	u.running[key] = true
	go func() {
		err := f()
		u.post(func() {
			delete(u.running, key)
			if err != nil {
				delete(u.chose, key)
				u.wrong(err)
			} else if then != nil {
				then()
			}
		})
	}()
}

// work is for what takes a while and changes everything: the player waits for it, and sees that.
func (u *ui) work(wait string, f func() error, then func(error)) {
	if u.busy {
		return
	}
	u.busy = true
	u.box = &dialog{text: wait, waiting: true, since: u.t}
	go func() {
		err := f()
		var st status
		fresh := decode(u.h.Do("status", nil), &st) == nil
		u.post(func() {
			u.busy, u.box = false, nil
			if fresh {
				u.steady(func() { u.take(st) })
			}
			switch {
			case then != nil:
				then(err)
			case err != nil:
				u.wrong(err)
			}
		})
	}()
}

func (u *ui) act(key string, a hub.Act, then func()) {
	u.run(key, func() error { return u.p.Act(a) }, then)
}

// wrong shows why something was not done: in the line of notices what is quick to read, and in a box the rest.
func (u *ui) wrong(err error) {
	u.cue(sfx.Error)
	var e *hub.Error
	if !errors.As(err, &e) {
		u.tell(u.sentence(err.Error()))
		return
	}
	u.note(u.hubWords(e))
}

// sentence is what the panel said, in the language of the launcher and with its full stop.
func (u *ui) sentence(s string) string {
	s = u.backend(s)
	if s != "" && !strings.ContainsAny(s[len(s)-1:], ".?!…") {
		s += "."
	}
	return s
}

func (u *ui) hubWords(e *hub.Error) string {
	if e.Code == hub.ErrWait {
		return u.tr("er_wait", strconv.Itoa(max(1, e.Wait)))
	}
	k := map[string]string{hub.ErrNotAllowed: "er_not_allowed", hub.ErrNotHere: "er_not_here", hub.ErrGone: "er_gone", hub.ErrText: "er_text", hub.ErrMuted: "er_muted",
		hub.ErrVoteOpen: "er_vote_open", hub.ErrBadVote: "er_bad_vote", hub.ErrNeedsPassword: "er_needs_password", hub.ErrShort: "er_short", hub.ErrNotSaved: "er_not_saved"}[e.Code]
	if k == "" {
		k = "er_unknown"
	}
	return u.tr(k)
}

// wanted is what the player chose for something of the server, until the server says the same.
type wanted struct {
	at    int
	until float64
}

// live is a choice about a server that is open: what was chosen shows at once, and set is asked for it.
func (u *ui) live(r row, set func(int) (hub.Act, bool)) row {
	r.kind = kChoice
	id := r.id
	if u.page == "person" { // what was chosen for one is not for the next
		id += " " + u.who
	}
	if w, ok := u.chose[id]; ok && u.t < w.until && w.at < len(r.values) {
		r.at = w.at
	}
	r.set = func(i int) {
		a, ok := set(i)
		if !ok || u.running[id] {
			return
		}
		u.chose[id] = wanted{i, u.t + 3}
		u.act(id, a, nil)
	}
	return r
}

// kept saves the choices of the pages of friends, a moment after the last change.
func (u *ui) kept() { u.fsAt = u.t + .35 }

func (u *ui) saveFriends() {
	u.fsAt, u.fsSaving = 0, true
	f := u.fs
	go func() {
		err := u.p.SaveFriendSettings(f)
		u.post(func() {
			if u.fsSaving = false; err != nil {
				u.fs = u.sight.set
				u.wrong(err)
			}
		})
	}()
}

// partyTick is called on every frame.
func (u *ui) partyTick() {
	if u.fsAt > 0 && u.t > u.fsAt && !u.busy && !u.fsSaving && !u.saving {
		u.saveFriends()
	}
	if u.sighted && !u.habitsRead && u.st.Root != "" {
		u.habitsRead = true
		u.habits = readHabits(u.st.Root)
		u.table.chip, u.table.sort, u.table.up = u.habits.Chip, u.habits.Sort, u.habits.Up
		u.chat.folded = u.habits.Folded
		u.toldPublic = u.habits.Told
	}
	if u.known && u.st.Prepared && !u.st.Game {
		switch {
		case u.page == "join" && u.t-u.readAt > 60:
			u.refresh()
		case u.page != "join" && u.fs.HearFriends && u.t-max(u.readAt, u.knownAt) > 300: // only who the player knows
			u.knownAt = u.t
			go u.p.RefreshKnown()
		}
	}
	u.ended()
	u.questions()
}

func (u *ui) refresh() {
	u.readAt = u.t
	go u.p.RefreshServers()
}

// habit keeps how the pages show.
func (u *ui) habit() {
	h := habits{Chip: u.table.chip, Sort: u.table.sort, Up: u.table.up, Folded: u.chat.folded, Told: u.toldPublic}
	if h != u.habits {
		u.habits = h
		root := u.st.Root
		go h.write(root)
	}
}
