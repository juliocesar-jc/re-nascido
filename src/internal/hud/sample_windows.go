package hud

import (
	"time"

	"renascido/internal/canvas"
)

// Sample is the chat as it would be in the game, for the launcher to show what each choice does. It is drawn by the same
// code as the real one.
type Sample struct {
	Look    Look
	Lines   []Line        // the last one is the newest
	Age     time.Duration // of the newest; the others are a little older
	Writing bool
	Text    string
	Caret   bool
}

// The screen of the sample is smaller than the one of the game, or nobody could read it.
const sampleZoom = .72

// DrawSample draws it over a picture of the game at r.
func DrawSample(k *canvas.Kit, r canvas.Rect, s Sample) {
	p := &pen{Kit: k}
	size := s.Look.Size
	if size <= 0 {
		size = 1
	}
	var l []Seen
	if !s.Look.Hidden || s.Writing {
		for _, t := range s.Lines {
			a := 1.0
			if s.Look.Stays > 0 && !s.Writing {
				a = shown(time.Time{}, time.Time{}.Add(s.Age), s.Look.Stays)
			}
			if a > 0 {
				l = append(l, Seen{t, a})
			}
		}
	}
	rows := p.lay(l)
	tall, box := 0.0, 0.0
	if len(rows) > 0 {
		tall = chatH(rows) * size
	}
	if s.Writing {
		box = (entryH + 7) * size
	}
	w, h := float64(r.R-r.L)/sampleZoom, float64(r.B-r.T)/sampleZoom
	x, y := 22.0, h*.68-tall
	switch s.Look.Place {
	case TopLeft:
		y = edge
	case TopRight:
		x, y = w-chatW*size-edge, edge
		if s.Look.Style != Boxed && !s.Writing { // the same part of the screen as in the game, that is wider; the words still fit
			x = max(x, w*(1-(chatW*size+edge)/1280))
		}
	}
	if y+tall+box > h-6 {
		y = h - 6 - tall - box
	}
	fade := k.Fade
	k.Clip(r, func() {
		at := func(y float64, draw func()) {
			k.Zoomed(sampleZoom*size, float64(r.L)+x*sampleZoom, float64(r.T)+y*sampleZoom, draw)
		}
		if len(rows) > 0 {
			at(y, func() { p.chat(rows, s.Look.Style) })
		}
		if s.Writing {
			at(y+tall+7*size, func() { p.entry(s.Look.To, s.Text, s.Text, s.Look.Help, s.Caret) })
		}
	})
	k.Fade = fade
}
