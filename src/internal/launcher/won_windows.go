package launcher

import (
	"strconv"
	"time"

	"renascido/internal/achievements"
	"renascido/internal/art"
	"renascido/internal/sfx"
)

// The achievements page: the twelve of the game, to unlock all at once or one by one. What is changed in the list only
// happens with "apply", so that Steam is asked once.

// readWon takes the list out of an answer.
func (u *ui) readWon(r map[string]any) bool {
	var a struct {
		List []achievements.State `json:"list"`
	}
	if !u.answer(r) || decode(r, &a) != nil || len(a.List) == 0 {
		return false
	}
	u.steady(func() { u.won, u.wish = a.List, map[string]bool{} })
	return true
}

func (u *ui) openWon() {
	u.do("achievements", nil, u.tr("won_wait"), func(r map[string]any) {
		if u.readWon(r) {
			u.enter("won", "")
		}
	})
}

func (u *ui) wonRows() []row {
	n := 0
	all := map[string]bool{}
	for _, a := range u.won {
		if a.Earned {
			n++
		} else {
			all[a.ID] = true
		}
	}
	about := "ds_won_steam"
	if u.st.Setup.External {
		about = "ds_won_ext"
	}
	apply := row{kind: kButton, id: "apply", label: u.tr("btn_won_apply"), desc: u.tr("ds_won_apply"), extra: u.tr(about), pic: art.Hall, off: len(u.wish) == 0,
		act: func() { u.setWon(u.wish) }}
	if len(u.wish) > 0 {
		apply.text = strconv.Itoa(len(u.wish))
	}
	r := []row{{label: u.tr("won_count", strconv.Itoa(n), strconv.Itoa(len(u.won)))},
		{kind: kButton, id: "all", label: u.tr("btn_won_all"), desc: u.tr(about), pic: art.Heroes, off: len(all) == 0, act: func() { u.setWon(all) }},
		apply}
	if u.st.Setup.External { // Steam tells about its own
		tell := !u.set.WonQuiet
		note := u.onOff("wonnote", "lbl_won_note", "ds_won_note", &tell)
		note.set = func(i int) { u.set.WonQuiet = i == 0; u.changed() }
		r = append(r, note, row{kind: kButton, id: "wonshow", label: u.tr("btn_won_show"), desc: u.tr("ds_won_show"), pic: art.Heroes, act: func() { u.do("wonshow", nil, "", nil) }})
	}
	r = append(r, row{label: u.tr("h_achievements")})
	for _, a := range u.won {
		text := achievements.Name(a.ID, u.lang)
		on, extra := a.Earned, ""
		if a.Earned && a.When > 0 {
			extra = u.tr("won_on", time.Unix(a.When, 0).Format(u.tr("won_date")))
		}
		if to, ok := u.wish[a.ID]; ok {
			on, extra = to, u.tr("won_pending")
		}
		at := 0
		if on {
			at = 1
		}
		r = append(r, row{kind: kChoice, id: "won" + a.ID, label: text.Title, desc: text.About, extra: extra, pic: achievements.Picture(a.ID),
			values: []string{u.tr("won_no"), u.tr("won_yes")}, at: at, set: func(i int) {
				if delete(u.wish, a.ID); (i == 1) != a.Earned {
					u.wish[a.ID] = i == 1
				}
			}})
	}
	return r
}

// setWon asks for the changes; on a Steam profile, which others see, only after a yes.
func (u *ui) setWon(want map[string]bool) {
	if u.st.Game {
		u.tell(u.tr("close_game"))
		return
	}
	body := map[string]any{}
	for id, on := range want {
		body[id] = on
	}
	do := func() {
		u.do("achieve", map[string]any{"want": body}, u.tr("won_wait_set"), func(r map[string]any) {
			if u.readWon(r) {
				u.cue(sfx.Unlock)
				u.note(u.tr("won_done"))
			}
		})
	}
	if u.st.Setup.External {
		do()
		return
	}
	many := u.tr("confirm_won_one")
	if len(want) != 1 {
		many = u.tr("confirm_won_many", strconv.Itoa(len(want)))
	}
	u.ask(u.tr("confirm_won_steam", many), do)
}
