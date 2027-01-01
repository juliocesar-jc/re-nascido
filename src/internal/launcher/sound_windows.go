package launcher

import (
	"slices"

	"renascido/internal/sfx"
)

// The sounds of the launcher (internal/sfx). Whatever happens asks for its sound with cue, and only the one that
// matters most in each frame is heard: a button that opens a question sounds like the question.

func (u *ui) cue(id sfx.ID) {
	if u.next == 0 || sfx.Weight(id) >= sfx.Weight(u.next-1) {
		u.next = id + 1
	}
}

// sounds is called once a frame, after everything that could ask for one.
func (u *ui) sounds() {
	if d := u.box; d != u.heard {
		if u.heard = d; d != nil && !d.waiting {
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
	if u.page == "join" || u.page == "ways" {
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
