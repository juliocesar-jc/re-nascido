package launcher

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"renascido/internal/art"
)

// The people this player knows: everyone let in once, and everyone whose server they were on. The list is kept by
// internal/panel/roster.go; here it is shown and changed.

// openFriends opens the list. "Back" there returns to the page given ("" = the title).
func (u *ui) openFriends(from string) {
	u.parents["friends"] = from
	u.enter("friends", "")
}

// openFriend opens the page of one person, and "back" goes to the page given.
func (u *ui) openFriend(id, name, from string) {
	i := slices.IndexFunc(u.set.Friends, func(f friend) bool { return f.ID == id && (id != "" || f.Name == name) })
	if i < 0 {
		return
	}
	u.friend, u.parents["friend"] = u.set.Friends[i], from
	u.enter("friend", "")
}

// friendNow tells where someone on the list is now, and whether they are around.
func (u *ui) friendNow(f friend) (text string, here bool) {
	if f.ID != "" {
		if m, ok := u.sight.member(f.ID); ok && u.sight.open() {
			_, text = u.person(m)
			return text, m.Dropped == 0
		}
		if u.sight.old() && u.sight.Host.ID == f.ID || slices.ContainsFunc(u.sight.entries(u.st.Hosts), func(e entry) bool { return e.id == f.ID && !e.closed }) {
			return u.tr("now_hosting"), true
		}
	}
	if f.Access == "block" {
		return u.tr("access_block"), false
	}
	return u.seen(f.Seen, time.Now()), false
}

// seen is how long ago, in days of the calendar.
func (u *ui) seen(at int64, now time.Time) string {
	if at == 0 {
		return ""
	}
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.UTC) }
	switch n := int(day(now).Sub(day(time.Unix(at, 0))).Hours() / 24); {
	case n <= 0:
		return u.tr("seen_today")
	case n == 1:
		return u.tr("seen_yesterday")
	default:
		return u.tr("seen_days", strconv.Itoa(n))
	}
}

func (u *ui) friendsRows() []row {
	all := slices.Clone(u.set.Friends)
	slices.SortStableFunc(all, func(a, b friend) int { return strings.Compare(strings.ToLower(a.shown()), strings.ToLower(b.shown())) })
	var here, known, blocked []row
	for _, f := range all {
		text, now := u.friendNow(f)
		r := row{kind: kButton, id: "friend" + f.ID + f.Name, label: f.shown(), desc: u.tr("ds_friend", f.shown()), pic: art.Squad, text: text,
			act: func() { u.openFriend(f.ID, f.Name, "friends") }}
		if f.Nick != "" {
			r.extra = u.tr("their_name", f.Name)
		}
		switch {
		case now:
			here = append(here, r)
		case f.Access == "block":
			blocked = append(blocked, r)
		default:
			known = append(known, r)
		}
	}
	var r []row
	for _, part := range []struct {
		title string
		rows  []row
	}{{"h_online", here}, {"h_known", known}, {"h_blocked", blocked}} {
		if len(part.rows) > 0 {
			r = append(append(r, row{label: u.tr(part.title)}), part.rows...)
		}
	}
	if r == nil {
		r = []row{{label: u.tr("h_known")}, {kind: kNote, id: "nofriend", label: u.tr("no_friends"), desc: u.tr("ds_no_friends"), pic: art.Squad}}
	}
	return r
}

var accesses = []string{"", "ask", "block"}

func (u *ui) friendRows() []row {
	// as the list has it now, unless something here was just changed and is on its way
	if i := slices.IndexFunc(u.set.Friends, func(f friend) bool { return f.ID == u.friend.ID && (f.ID != "" || f.Name == u.friend.Name) }); i >= 0 {
		u.friend = u.set.Friends[i]
	}
	f := u.friend
	now, _ := u.friendNow(f)
	r := []row{{label: now}}
	if now == "" {
		r[0].label = u.tr("h_known")
	}
	inside, all := u.sight.open() || u.sight.old(), u.sight.entries(u.st.Hosts)
	if i := slices.IndexFunc(all, func(e entry) bool { return e.id == f.ID && f.ID != "" && !e.closed }); i >= 0 && !(inside && u.sight.Host.ID == f.ID) {
		e := all[i]
		desc := u.tr("ds_join_friend", f.shown())
		if e.other {
			desc = u.tr("ds_version", f.shown())
		}
		r = append(r, row{kind: kButton, id: "join", label: u.tr("btn_join_friend"), desc: desc, pic: art.Partners, off: e.other, act: func() { u.joinEntry(e) }})
	}
	r = append(r, row{kind: kText, id: "nick", label: u.tr("lbl_nick"), desc: u.tr("ds_nick", f.Name), extra: u.tr("their_name", f.Name), pic: art.Squad, text: f.Nick, limit: 16,
		commit: func(t string) bool { u.setFriend(f, map[string]any{"nick": strings.TrimSpace(t)}); return true }},
		row{kind: kChoice, id: "access", label: u.tr("lbl_access"), desc: u.tr("ds_access"), pic: art.Partners,
			values: []string{u.tr("access_free"), u.tr("access_ask"), u.tr("access_block")}, at: max(0, slices.Index(accesses, f.Access)),
			set: func(i int) {
				set := func() { u.setFriend(f, map[string]any{"access": accesses[i]}) }
				if accesses[i] == "block" {
					u.ask(u.tr("confirm_block", f.shown()), set)
					return
				}
				set()
			}})
	if m, ok := u.sight.member(f.ID); ok && u.sight.open() && m.ID != u.sight.View.You {
		r = append(r, row{kind: kButton, id: "now", label: u.tr("btn_person"), desc: u.tr("ds_person", f.shown()), pic: art.Squad, act: func() { u.openPerson(m.ID) }})
	}
	return append(r, row{kind: kButton, id: "forget", label: u.tr("btn_forget"), desc: u.tr("ds_forget", f.shown()), pic: art.Street, act: func() { u.forget(f) }})
}

func (u *ui) setFriend(f friend, change map[string]any) {
	change["id"], change["name"] = f.ID, f.Name
	u.do("friend", change, "", nil)
}

// forget takes someone out of the list: the next time, they have to ask again.
func (u *ui) forget(f friend) {
	u.ask(u.tr("confirm_forget", f.shown()), func() {
		u.do("forget", map[string]any{"id": f.ID, "name": f.Name}, "", func(r map[string]any) {
			if u.answer(r) && u.page == "friend" {
				u.key(keyBack)
			}
		})
	})
}
