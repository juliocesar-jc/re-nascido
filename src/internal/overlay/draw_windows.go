package overlay

import (
	"strconv"
	"strings"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/hub"
	"renascido/internal/hud"
	"renascido/internal/sfx"
)

// The panel is the launcher, narrow, at the right side of the game. Everything is in units of the 1280x720 screen, from
// the corner of its own window.

const (
	shadeW = 200.0        // where the game goes dark towards the panel
	sideW  = shadeW + 480 // the window
	left   = shadeW + 26  // of what is written
	inner  = 428.0        // how wide that is
	top    = 120.0        // of the lines
	gap    = 14.0         // between two groups of them
	blink  = 530 * time.Millisecond
)

var stateInk = map[hud.Tone]canvas.Colour{hud.Calm: canvas.Grey(.55), hud.Good: canvas.RGB(.42, .86, .6), hud.Wait: canvas.RGB(.93, .72, .3), hud.Bad: canvas.RGB(.9, .25, .28)}

// hit is a place that answers to the mouse.
type hit struct {
	r     canvas.Rect
	over  func()
	press func()
}

// draw puts the panel on a sheet of sideW by h, and tells where the mouse can use it. A place that is over another one
// comes after it.
func (p *panel) draw(k *canvas.Kit, logo *canvas.Picture, h float64) (hits []hit) {
	const x, w = left, inner
	k.Pad, k.PS = p.byPad, p.ps
	key := func(n int) func() { return func() { p.key(n) } }
	hits = append(hits, hit{canvas.Box(0, 0, shadeW, h), nil, key(canvas.KeyBack)})
	for i := range 40 {
		k.Fill(canvas.Box(float64(i)*5, 0, 5, h), canvas.Colour{A: float32(i) / 40 * .8})
	}
	k.Fill(canvas.Box(shadeW, 0, sideW-shadeW, h), canvas.Colour{A: .975})
	k.Line(shadeW, 0, shadeW, h, canvas.Grey(.26), 1)
	if logo != nil {
		a, b := logo.Size()
		k.Picture(logo, canvas.Box(x-3, 36-75*b/a, 150, 150*b/a), 1, nil)
	}
	text, tone, rate := p.state()
	n := k.Text(k.Tech(14), strings.ToUpper(text), x+w, 37, canvas.Grey(.7), canvas.Right)
	k.Pulse(canvas.Box(x+w-n-82, 25, 70, 24), stateInk[tone], rate, 90)
	if p.page == "" {
		hits = append(hits, p.drawTabs(k)...)
	} else {
		k.Text(k.Tech(15.5), strings.ToUpper(p.t(p.tab)), x, 84, canvas.Grey(.6), canvas.Left)
	}
	k.Line(x, 103.5, x+w, 103.5, canvas.Grey(.25), 1.2)

	end := h - 112
	if p.byPad { // nothing of the game is touched, so it goes on reading the controller
		small := k.Sans(13.5, false)
		k.Text(small, k.Fit(small, p.t("O jogo continua lendo o controle: o personagem ainda se mexe."), w), x, h-114, canvas.Grey(.62), canvas.Left)
		end -= 18
	}
	if p.tab == tabChat {
		hits = append(hits, p.drawChat(k, end)...)
	} else {
		hits = append(hits, p.drawRows(k, end)...)
	}
	if s := p.about(); s != "" {
		k.Line(x, h-102, x+w, h-102, canvas.Grey(.2), 1)
		f := k.Sans(15, false)
		if k.Tall(f, s, w) > aboutH*.8 { // two lines
			f = k.Sans(13.5, false)
		}
		if k.Cut != nil && k.Tall(f, s, w) > aboutH {
			k.Cut(s)
		}
		k.Clip(canvas.Box(x, h-94, w, aboutH+4), func() { k.Para(f, s, x, h-92, w, canvas.Grey(.7), canvas.Left) })
	}
	l := p.prompts()
	for i, r := range k.Prompts(l, x+w/2, h-24, true, func(canvas.Rect) bool { return false }) {
		hits = append(hits, hit{r, nil, func() { p.key(l[i].Key) }})
	}
	return hits
}

const aboutH = 56.0 // three lines

func (p *panel) drawTabs(k *canvas.Kit) (hits []hit) {
	const x, w, y = left, inner, 84.0
	f, names := k.Tech(15.5), p.tabs()
	for i, n := range []int{canvas.KeyPrev, canvas.KeyNext} {
		cw := k.CapWidth(n)
		cx := x + float64(i)*(w-cw)
		k.Cap(n, cx, y)
		hits = append(hits, hit{canvas.Box(cx-6, 68, cw+12, 32), nil, func() { p.key(n) }})
	}
	wide, all, most := make([]float64, len(names)), 0.0, 0.0
	for i, n := range names {
		wide[i] = k.Width(f, strings.ToUpper(p.t(n)))
		all, most = all+wide[i], max(most, wide[i])
	}
	const room = w - 64
	each := room / float64(len(names))
	at := x + 32.0
	for i, n := range names {
		tw := each
		if most > each-8 { // a language with longer names: each one as wide as it needs
			tw = wide[i] + (room-all)/float64(len(names))
		}
		ink := canvas.Grey(.6)
		if n == p.tab {
			ink = canvas.Grey(1)
			k.Picture(k.Rise, canvas.Box(at, 86, tw, 17), 1, nil)
			k.Picture(k.Shine, canvas.Box(at, 102, tw, 1.6), 1, nil)
		}
		if k.Cut != nil && wide[i] > tw-4 {
			k.Cut(n)
		}
		k.Text(f, strings.ToUpper(p.t(n)), at+tw/2, y, ink, canvas.Centre)
		hits = append(hits, hit{canvas.Box(at, 68, tw, 34), nil, func() { p.cue(sfx.Tab); p.turnTo(n, "", "") }})
		at += tw
	}
	return hits
}

func (p *panel) drawRows(k *canvas.Kit, end float64) (hits []hit) {
	const x, w = left, inner
	l := p.rows()
	tall, from, to := 0.0, 0.0, 0.0 // of all, and where the line of the player is
	for i, r := range l {
		if r.Kind == canvas.Section {
			if i > 0 {
				tall += gap
			}
			tall += canvas.SectionHeight
			continue
		}
		if r.On {
			from, to = tall, tall+canvas.RowHeight
			if i == 1 { // with its header
				from = 0
			}
		}
		tall += canvas.RowHeight
	}
	room := end - top
	const more = 24.0 // so the next line can be seen coming
	p.scroll = min(p.scroll, max(0, from-more))
	p.scroll = max(p.scroll, to+more-room)
	p.scroll = max(0, min(p.scroll, tall-room))
	view := canvas.Box(x-3, top-2, w+6, room+3)
	k.Clip(view, func() {
		y := top - p.scroll
		for i, r := range l {
			if r.Kind == canvas.Section {
				if i > 0 {
					y += gap
				}
				k.Row(r.Row, x, y, w)
				y += canvas.SectionHeight
				continue
			}
			if y+canvas.RowHeight > top-2 && y < end {
				r.Caret = r.Writing && int(k.T/blink.Seconds())%2 == 0
				here := func() {
					if p.sel != r.id {
						p.sel, p.at, p.asking, p.askAt = r.id, i, "", 0
						p.cue(sfx.Move)
					}
				}
				area := hit{canvas.Box(x, y, w, canvas.RowHeight), here, func() { here(); p.use(r); p.settle() }}
				if r.Kind == canvas.Ask {
					area.press = here
				}
				hits = append(hits, area)
				for _, s := range k.Row(r.Row, x, y, w) {
					switch s.What {
					case canvas.SpotStep:
						hits = append(hits, hit{s.R, here, func() { here(); p.cue(sfx.Turn); r.turn(s.N); p.settle() }})
					case canvas.SpotAnswer:
						there := func() {
							if here(); p.askAt != s.N {
								p.askAt = s.N
								p.cue(sfx.Move)
							}
						}
						hits = append(hits, hit{s.R, there, func() { there(); p.use(r); p.settle() }})
					case canvas.SpotLetters:
						hits = append(hits, hit{s.R, nil, func() {}})
					}
				}
			}
			y += canvas.RowHeight
		}
	})
	if tall > room { // how far down the list is
		bar := room * room / tall
		k.Fill(canvas.Box(x+w+8, top, 2, room), canvas.Grey(.16))
		k.Fill(canvas.Box(x+w+8, top+(room-bar)*p.scroll/(tall-room), 2, bar), canvas.Grey(.6))
	}
	for i := range hits { // what is out of sight does not answer
		hits[i].r.T, hits[i].r.B = max(hits[i].r.T, view.T), min(hits[i].r.B, view.B)
	}
	return hits
}

func (p *panel) drawChat(k *canvas.Kit, end float64) (hits []hit) {
	const x, w = left, inner
	f, bold, small, note := k.Sans(16, false), k.Sans(16, true), k.Sans(13, false), k.Sans(14.5, false)
	type said struct {
		hud.Line
		at    string
		shift float64 // of the text, after the name
		tall  float64
	}
	var l []said
	for _, e := range p.f.Events {
		n, ok := p.f.told(e, p.s.Lang)
		if !ok {
			continue
		}
		s := said{Line: n, at: time.Unix(e.At, 0).Format("15:04"), shift: 6}
		face := note
		if n.Who != "" {
			s.shift, face = 15+k.Width(bold, n.Who), f
		}
		s.tall = max(32, k.Tall(face, n.Text, w-48-s.shift)+10)
		l = append(l, s)
	}
	box := canvas.Box(x, end-48, w, 46)
	room := end - 62 - top
	last := len(l) - min(p.lines, len(l))
	first, tall := last, 0.0
	for first > 0 && tall+l[first-1].tall <= room {
		first--
		tall += l[first].tall
	}
	if first == last && first > 0 { // taller than the room: its beginning shows
		first--
	}
	if first == 0 { // the oldest are all there: no further
		for last < len(l) && tall+l[last].tall <= room {
			tall += l[last].tall
			last++
		}
		p.lines = len(l) - last
	}
	y := top + 2
	k.Clip(canvas.Box(x-3, top-2, w+6, room+6), func() {
		for _, s := range l[first:last] {
			mid := y + 16
			k.Text(small, s.at, x+w, mid, canvas.Grey(.42), canvas.Right)
			if s.Who == "" {
				k.Para(note, s.Text, x+s.shift, y+6, w-48-s.shift, canvas.Grey(.52), canvas.Left)
			} else {
				k.Text(bold, s.Who, x+6, mid, canvas.RGB(s.Tint[0], s.Tint[1], s.Tint[2]), canvas.Left)
				k.Para(f, s.Text, x+s.shift, y+5, w-48-s.shift, canvas.Grey(.9), canvas.Left)
			}
			y += s.tall
		}
	})
	if len(l) == 0 {
		k.Text(note, p.t("Ninguém escreveu ainda."), x+6, top+18, canvas.Grey(.52), canvas.Left)
	}
	k.FocusRow(box)
	mid := float64(box.T+box.B) / 2
	text, before := p.draft, p.draft
	if p.writing == "chat" {
		text, before = p.keys.Text(), p.keys.Before()
	}
	if text == "" && p.writing != "chat" {
		k.Text(f, p.t("Escreva para todos"), x+18, mid, canvas.Grey(.65), canvas.Left)
	} else {
		const space = w - 18 - 66
		at := k.Width(f, before)
		k.Clip(canvas.Box(x+16, float64(box.T), space+4, 46), func() {
			shift := max(0, at-space)
			k.Text(f, text, x+18-shift, mid, canvas.Grey(1), canvas.Left)
			if p.writing == "chat" && int(k.T/blink.Seconds())%2 == 0 {
				k.Line(x+19-shift+at, mid-9, x+19-shift+at, mid+9, canvas.Grey(1), 1.3)
			}
		})
	}
	k.Text(small, strconv.Itoa(len([]rune(text)))+"/"+strconv.Itoa(hub.MaxChat), x+w-14, mid, canvas.Grey(.45), canvas.Right)
	return append(hits, hit{box, nil, func() {
		if p.writing == "" {
			p.key(canvas.KeyOK)
		}
	}})
}
