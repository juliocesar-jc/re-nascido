package launcher

import (
	"slices"

	"renascido/internal/sfx"
)

// The sounds of the launcher (internal/sfx). Whatever happens asks for its sound with cue, and only the one that
// matters most in each frame is heard: a button that opens a question sounds like the question.

// weight puts the sounds in order, from the least to the most important.
var weight = []sfx.ID{sfx.Move, sfx.Type, sfx.Turn, sfx.PadOff, sfx.PadOn, sfx.Found, sfx.Select, sfx.Back, sfx.Tab, sfx.Copy, sfx.Popup,
	sfx.Left, sfx.Offline, sfx.Online, sfx.Joined, sfx.Unlock, sfx.Request, sfx.Refused, sfx.Error, sfx.Start, sfx.Intro}

func (u *ui) cue(id sfx.ID) {
	if u.next == 0 || slices.Index(weight, id) >= slices.Index(weight, u.next-1) {
		u.next = id + 1
	}
}

// sounds is called once a frame, after everything that could ask for one.
func (u *ui) sounds() {
	if d := u.box; d != u.heard {
		if u.heard = d; d != nil && !d.waiting && d.id != "knock" {
			u.cue(sfx.Popup)
		}
	}
	id := u.next - 1
	if u.next = 0; id < 0 || u.play == nil {
		return
	}
	if id == sfx.Move || id == sfx.Turn { // a slider dragged, or the mouse swept down a list: not a buzz
		if u.t-u.ticked < .045 {
			return
		}
		u.ticked = u.t
	}
	u.play(id, 100-u.set.SoundCut)
}

// here says whether a player is in a guest state that counts as being on the server.
func here(state string) bool {
	switch state {
	case "menu", "queue", "room", "match", "silent":
		return true
	}
	return false
}

// news is what there is to hear in what changed between two looks at the status.
func (u *ui) news(was, now status) {
	if now.Launching != was.Launching {
		switch now.Launching {
		case "opening":
			u.cue(sfx.Start)
		case "failed", "closed":
			u.cue(sfx.Error)
		}
	}
	switch {
	case now.Online && !was.Online:
		u.cue(sfx.Online)
	case was.Online && !now.Online, was.Server && !now.Server:
		u.cue(sfx.Offline)
	}
	for _, q := range now.Requests {
		if !slices.ContainsFunc(was.Requests, func(o request) bool { return o.ID == q.ID }) {
			u.cue(sfx.Request)
		}
	}
	if now.Joined.State != was.Joined.State {
		switch now.Joined.State {
		case "open":
			u.cue(sfx.Joined)
		case "refused", "lost":
			u.cue(sfx.Refused)
		}
	}
	on := func(list []guest, id string) bool {
		return slices.ContainsFunc(list, func(g guest) bool { return g.ID == id && here(g.State) })
	}
	for _, g := range now.Guests {
		if here(g.State) && !on(was.Guests, g.ID) {
			u.cue(sfx.Joined)
		}
	}
	for _, g := range was.Guests {
		if here(g.State) && !on(now.Guests, g.ID) {
			u.cue(sfx.Left)
		}
	}
	if u.page == "join" {
		for _, h := range now.Hosts {
			if !slices.ContainsFunc(was.Hosts, func(o found) bool { return o.ID == h.ID }) {
				u.cue(sfx.Found)
			}
		}
	}
}

// soundRow is the volume of all of them.
func (u *ui) soundRow() row {
	const steps = 10
	at := steps - min(steps, max(0, u.set.SoundCut)/steps)
	values := make([]string, steps+1)
	if values[at] = u.tr("off"); at > 0 {
		values[at] = u.number(float64(at*steps), 0) + "%"
	}
	return row{kind: kSlider, id: "sound", label: u.tr("lbl_sound"), desc: u.tr("ds_sound"), values: values, at: at, set: func(i int) {
		u.set.SoundCut = 100 - i*steps
		u.changed()
	}}
}
