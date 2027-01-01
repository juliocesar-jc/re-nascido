package launcher

import (
	"math"
	"strings"

	"renascido/internal/canvas"
	"renascido/internal/sfx"
	"renascido/internal/typing"
)

// field is a line to write in that is not a row of a list: the chat, the search, the code, a password.
type field struct {
	typing.Keys
	secret bool // only dots show: a stream shows the screen to everybody
}

func newField(limit int, secret bool) *field {
	return &field{typing.Keys{Box: typing.Box{Limit: limit}}, secret}
}

func (f *field) put(s string) { f.Clear(); f.Insert(s) }

func dotted(s string) string { return strings.Repeat("•", len([]rune(s))) }

// writing gives the keyboard to a field, or takes it away from all of them.
func (u *ui) writing(f *field) {
	if u.edit != "" {
		u.endEdit(true)
	}
	if u.field != f {
		u.field, u.selAt = f, u.t
	}
}

// fieldKey is a key while a field is being written in. The arrows up and down, Enter, Esc and Tab belong to who has it.
func (u *ui) fieldKey(vk int, ctrl bool) {
	f := u.field
	u.selAt = u.t
	switch f.Down(uint32(vk), ctrl, false) {
	case typing.Changed:
		u.cue(sfx.Type)
		u.fieldChanged(f)
	case typing.Paste:
		was := f.Len()
		if f.Insert(u.paste()); f.Len() != was {
			u.cue(sfx.Type)
			u.fieldChanged(f)
		}
	}
}

// fieldLetter is what Windows made of a key: half a letter at a time, when it is an emoji.
func (u *ui) fieldLetter(c uint16) {
	if u.skipLetter { // the space that opened the field is not for it
		u.skipLetter = false
		return
	}
	if u.box != nil && u.box.field != u.field { // a message came over it
		return
	}
	if u.field.Letter(c) == typing.Changed {
		u.selAt = u.t
		u.cue(sfx.Type)
		u.fieldChanged(u.field)
	}
}

func (u *ui) fieldChanged(f *field) {
	if f == u.table.find {
		u.table.top, u.table.sel = 0, ""
	}
}

// drawField draws a field in a frame, with hint in place of what was not written yet.
func (u *ui) drawField(f *field, r canvas.Rect, hint string, chosen bool) {
	c, on := u.c, u.field == f
	if chosen && !on {
		u.kit.FocusRow(r)
	} else {
		c.Fill(r, canvas.Grey(.05))
		c.Outline(r, canvas.Grey(1).Alpha(map[bool]float64{true: .6, false: .3}[on]), 1)
	}
	face := u.font("sans", 15.5, false)
	x, mid, wide := float64(r.L)+14, float64(r.T+r.B)/2, float64(r.R-r.L)-28
	all, before := f.Text(), f.Before()
	if f.secret {
		all, before = dotted(all), dotted(before)
	}
	if all == "" && !on {
		c.Text(face, c.Fit(face, hint, wide), x, mid, canvas.Grey(.55), canvas.Left)
		return
	}
	at := c.Width(face, before)
	c.Clip(canvas.Box(x-2, float64(r.T), wide+4, float64(r.B-r.T)), func() {
		x := x - max(0, at-wide+2) // the cursor always shows
		c.Text(face, all, x, mid, canvas.Grey(.97), canvas.Left)
		if on && math.Mod(u.t-u.selAt, 1) < .55 {
			c.Line(x+at+1, mid-9, x+at+1, mid+9, canvas.Grey(1), 1.2)
		}
	})
}
