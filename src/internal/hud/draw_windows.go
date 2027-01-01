package hud

import (
	"image"
	"time"

	"renascido/internal/canvas"
)

// Everything here is drawn from 0, 0 of its own window, in units of the 1280x720 screen.

const (
	noticeW, noticeH = 460.0, 52.0
	wonW, wonH       = 382.0, 104.0
	voteW            = 312.0
	chatW            = 400.0
	lineH            = 31.0
	boxH             = 42.0
	entryH           = 73.0 // the box and the help under it
	letters          = 16.5
)

func voteH(v *Vote) float64 { return 94 + float64(len(v.Choices))*48 }

var tones = map[Tone]canvas.Colour{Calm: canvas.Grey(.85), Good: {R: .42, G: .86, B: .6, A: 1}, Wait: {R: .93, G: .72, B: .3, A: 1}, Bad: {R: .9, G: .25, B: .28, A: 1}}
var beats = map[Tone]float64{Calm: 1, Good: 1, Wait: 1.2, Bad: 0} // per second; 0 = no heart beating

func black(a float32) canvas.Colour { return canvas.Colour{A: a} }

// pen is a sheet with the pieces of the launcher.
type pen struct {
	sheet *canvas.Sheet
	*canvas.Kit
}

func newPen(kind uint32) (*pen, error) {
	s, err := canvas.NewSheet(kind)
	if err != nil {
		return nil, err
	}
	return &pen{sheet: s, Kit: canvas.NewKit(s.Canvas)}, nil
}

func (p *pen) shine(x, y, size, alpha float64) {
	p.Picture(p.Glow, canvas.Box(x-size/2, y-size/2, size, size), alpha, nil)
}

const pulseSteps = 90 // of the line of the heart monitor, that is small here

func (p *pen) notice(n *Notice) {
	f, small := p.Sans(letters, true), p.Sans(14, false)
	kw := 0.0
	if n.Key != "" {
		kw = p.KeycapWidth(n.Key) + 8 + p.Width(small, n.Does) + 22
	}
	room := noticeW - 84 - 18 - kw
	p.Slab(canvas.Box(0, 0, noticeW, noticeH))
	p.Pulse(canvas.Box(14, 14, 56, 24), tones[n.Tone], beats[n.Tone], pulseSteps)
	if n.Text == "" {
		p.Text(f, p.Fit(f, n.Title, room), 84, 26, canvas.Grey(1), canvas.Left)
	} else {
		p.Text(f, p.Fit(f, n.Title, room), 84, 18, canvas.Grey(1), canvas.Left)
		p.Text(small, p.Fit(small, n.Text, room), 84, 38, canvas.Grey(.66), canvas.Left)
	}
	if n.Key != "" {
		x := noticeW - kw + 4
		p.Line(x-8, 12, x-8, 40, canvas.Grey(.3), 1)
		x += p.Keycap(n.Key, x+4, 26) + 12
		p.Text(small, n.Does, x, 26, canvas.Grey(.95), canvas.Left)
	}
}

func (p *pen) won(v *Won, pic *canvas.Picture) {
	p.Slab(canvas.Box(0, 0, wonW, wonH))
	x := 16.0
	if r := canvas.Box(14, 14, 76, 76); pic != nil {
		p.Picture(pic, r, 1, nil)
		p.Outline(r, canvas.Grey(1).Alpha(.35), 1)
		x = 106
	}
	tech, title, small := p.Tech(14), p.Sans(18, true), p.Sans(14, false)
	w := wonW - 16 - x
	n := p.Text(tech, count(v.N, v.Of), wonW-16, 22, canvas.Grey(.62), canvas.Right)
	p.Text(tech, p.Fit(tech, v.Head, w-n-10), x, 22, canvas.Grey(.62), canvas.Left)
	p.Text(title, p.Fit(title, v.Title, w), x, 46, canvas.Grey(1), canvas.Left)
	p.Text(small, p.Fit(small, v.About, w), x, 68, canvas.Grey(.7), canvas.Left)
	done := w * min(1, float64(v.N)/float64(max(1, v.Of)))
	p.Fill(canvas.Box(x, 87, w, 2.5), canvas.Grey(.26))
	p.Fill(canvas.Box(x, 87, done, 2.5), canvas.Grey(.95))
	p.shine(x+done, 88, 36, .8)
}

func (p *pen) vote(v *Vote, now time.Time) {
	h := voteH(v)
	p.Slab(canvas.Box(0, 0, voteW, h))
	part, sec := v.Left(now)
	tech, ask, small, bold := p.Tech(14), p.Sans(letters, true), p.Sans(13, false), p.Sans(15, true)
	p.Clip(canvas.Box(1, 1, voteW-2, h-2), func() { // the header of the lists of the launcher
		p.Picture(p.Header, canvas.Box(1, 1, 271.4, 26.7), 1, nil)
		p.Line(1, 27.7, voteW-1, 27.7, canvas.Grey(.14), 1)
	})
	foot := seconds(sec)
	if v.Over {
		foot = v.Foot
	}
	time := p.Text(tech, foot, voteW-14, 15, canvas.Grey(.75), canvas.Right)
	head := p.Tech(16.4)
	p.Text(head, p.Fit(head, v.Head, voteW-9-14-time-24), 9, 15, canvas.Grey(.55), canvas.Left)
	p.Text(ask, p.Fit(ask, v.Ask, voteW-28), 14, 46, canvas.Grey(1), canvas.Left)
	y := 64.0
	for i, o := range v.Choices {
		r, k, on := canvas.Box(8, y, voteW-16, 42), canvas.Grey(.78), i == v.Mine
		if on {
			p.FocusRow(r)
			k = canvas.Grey(1)
		} else {
			p.Outline(r, canvas.Grey(1).Alpha(.14), 1)
		}
		x := 18.0
		if o.Key != "" && !v.Over {
			x += p.Keycap(o.Key, x, y+16) + 10
		}
		d := p.Text(bold, p.Fit(bold, o.Text, voteW-18-x), x, y+16, k, canvas.Left)
		if room := voteW - 18 - x - d - 16; room > 20 {
			p.Text(small, p.Fit(small, o.Who, room), voteW-18, y+16, canvas.Grey(.66), canvas.Right)
		}
		people := max(1, v.People, o.Votes)
		each := (voteW - 36 + 4) / float64(people)
		for n := range people { // one dash for each person
			dk := canvas.Grey(.28)
			if n < o.Votes && on {
				dk = canvas.Grey(1)
			} else if n < o.Votes {
				dk = canvas.Grey(.72)
			}
			p.Fill(canvas.Box(18+float64(n)*each, y+32, each-4, 2.6), dk)
		}
		y += 48
	}
	if v.Over {
		p.Text(small, p.Fit(small, v.Note, voteW-28), 14, h-15, canvas.Grey(.7), canvas.Left)
		return
	}
	end := 14 + (voteW-28)*part
	p.Line(14, h-15, voteW-14, h-15, canvas.Grey(.25), 2)
	p.Line(14, h-15, end, h-15, canvas.Grey(.95), 2)
	p.shine(end, h-15, 36, .9)
}

// row is one line of the chat as it goes on the screen.
type row struct {
	who, text string
	tint      canvas.Colour
	notice    bool
	first     bool // of its message
	alpha     float64
}

// lay breaks the messages into rows.
func (p *pen) lay(l []Seen) (out []row) {
	f, bold := p.Sans(letters, false), p.Sans(letters, true)
	const room = chatW - 22
	wide := func(s string) float64 { return p.Width(f, s) }
	for _, s := range l {
		first, who := 0.0, ""
		if s.Who != "" {
			who = p.Fit(bold, s.Who, 140)
			first = p.Width(bold, who) + 9
		}
		k := canvas.Colour{R: float32(s.Tint[0]), G: float32(s.Tint[1]), B: float32(s.Tint[2]), A: 1}
		if s.Tint == [3]float64{} {
			k = canvas.Grey(.85)
		}
		for i, t := range rows(s.Text, first, room, wide) {
			r := row{text: t, notice: s.Who == "", first: i == 0, alpha: s.Alpha}
			if i == 0 {
				r.who, r.tint = who, k
			}
			out = append(out, r)
		}
	}
	from := max(0, len(out)-8)
	for from < len(out) && !out[from].first { // no message without its beginning
		from++
	}
	return out[from:]
}

const chatPad = 16.0 // above the middle of the first line and under the one of the last

func chatH(l []row) float64 { return float64(len(l)-1)*lineH + 2*chatPad }

func (p *pen) chat(l []row, style Style) {
	f, bold := p.Sans(letters, false), p.Sans(letters, true)
	if style == Boxed {
		a := 0.0
		for _, r := range l {
			a = max(a, r.alpha)
		}
		p.Fill(canvas.Box(0, 0, chatW, chatH(l)), black(.55*float32(a)))
	}
	y, fade := chatPad, p.Fade
	for _, r := range l {
		put := func(ft canvas.Face, t string, x float64, k canvas.Colour) float64 {
			if style == Plain { // an edge, so it can be read on snow
				for _, d := range [][2]float64{{-1.3, 0}, {1.3, 0}, {0, -1.3}, {0, 1.3}, {-1, -1}, {1, 1}, {-1, 1}, {1, -1}} {
					p.Text(ft, t, x+d[0], y+d[1], black(.9), canvas.Left)
				}
			}
			return p.Text(ft, t, x, y, k, canvas.Left)
		}
		p.Fade = fade * r.alpha
		x := 11.0
		if style == Marks {
			w := p.Width(f, r.text)
			if r.who != "" {
				w += p.Width(bold, r.who) + 9
			}
			p.Fill(canvas.Box(0, y-14, w+22, 28), black(.74))
		}
		if r.who != "" {
			x += put(bold, r.who, x, r.tint) + 9
		}
		k := canvas.Grey(1)
		if r.notice {
			k = canvas.Grey(.8)
		}
		put(f, r.text, x, k)
		y += lineH
	}
	p.Fade = fade
}

// entry is the box to write in. to says who will read it and help which keys do what.
func (p *pen) entry(to, before, text, help string, caret bool) {
	f, bold := p.Sans(letters, false), p.Sans(letters, true)
	r := canvas.Box(1, 1, chatW-2, boxH-2)
	p.Fill(r, black(.9))
	p.Outline(r, canvas.Grey(1).Alpha(.75), 1.2)
	x := 26 + p.Text(bold, to, 14, boxH/2, canvas.Grey(.6), canvas.Left)
	room := chatW - 14 - x
	at := p.Width(f, before)
	shift := max(0, at-room) // the cursor is always in sight
	p.Clip(canvas.Box(x-1, 2, room+4, boxH-4), func() {
		p.Text(f, text, x-shift, boxH/2, canvas.Grey(1), canvas.Left)
		if caret {
			p.Line(x-shift+at+1, 12, x-shift+at+1, 30, canvas.Grey(1), 1.4)
		}
	})
	if help != "" {
		small := p.Sans(13.5, false)
		p.Fill(canvas.Box(0, 48, p.Width(small, help)+20, 24), black(.6))
		p.Text(small, help, 10, 60, canvas.Grey(1), canvas.Left)
	}
}

// Notices draws a list of them, two in each line, and tells which texts did not fit. For tests.
func Notices(l []Notice) (m *image.RGBA, cut []string) {
	p, err := newPen(canvas.Software)
	if err != nil {
		return nil, []string{err.Error()}
	}
	defer p.sheet.Close()
	p.Cut, p.T = func(s string) { cut = append(cut, s) }, 1.2
	rows := float64((len(l) + 1) / 2)
	p.sheet.Paint(2*noticeW+30, rows*(noticeH+10)+10, 1.5, func() {
		for i, n := range l {
			p.DX, p.DY = 10+float64(i%2)*(noticeW+10), 10+float64(i/2)*(noticeH+10)
			p.notice(&n)
		}
		p.DX, p.DY = 0, 0
	})
	return p.sheet.Image(), cut
}
