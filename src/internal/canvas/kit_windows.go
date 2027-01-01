package canvas

import (
	"math"

	"renascido/internal/art"
)

// The pieces every screen is made of, in the launcher and over the game: the rows of settings, the light around what is
// chosen, the heart monitor and the keys that work. What a row holds is in row.go.

// Kit draws the pieces on a canvas.
type Kit struct {
	*Canvas
	T float64 // seconds, for what moves

	Glow, Focus, Header, Rise, Shine *Picture
}

func NewKit(c *Canvas) *Kit {
	return &Kit{Canvas: c, Glow: NewPicture(art.Glow(128)), Focus: NewPicture(art.Focus(1196, 90, 2)), Header: NewPicture(art.Section(543, 53, 2)),
		Rise: NewPicture(art.Rise(236, 34, false)), Shine: NewPicture(art.Rise(236, 2, true))}
}

// Row draws a line of a list, with its top left corner at x, y, and tells where the mouse can use it.
func (k *Kit) Row(r Row, x, y, w float64) (spots []Spot) {
	c := k.Canvas
	indent := 20.0
	if r.Sub {
		indent = 44
		c.Line(x+27, y, x+27, y+RowHeight, Grey(.27), 1.3)
	}
	if r.Kind == Section {
		c.Picture(k.Header, Box(x, y, 271.4, SectionHeight), 1, nil)
		c.Line(x, y+SectionHeight, x+w, y+SectionHeight, Grey(.14), 1)
		c.Text(c.Tech(16.4), r.Label, x+8, y+SectionHeight/2+.5, Grey(.55), Left)
		return nil
	}
	area := Box(x, y, w, RowHeight)
	mid := y + RowHeight/2
	c.Line(x, y+RowHeight, x+w, y+RowHeight, Grey(.145), 1)
	ink := Grey(.75)
	if r.On {
		k.FocusRow(area)
		ink = Grey(1)
	}
	if r.Off {
		ink = ink.Alpha(.45)
	}
	f := c.Sans(16.3, true)
	label := func(room float64) { c.Text(f, c.Fit(f, r.Label, room-indent+20), x+indent, mid, ink, Left) }
	arrow := func(ax, d float64, step int) {
		ak := Grey(.64)
		if live := r.Kind == Choice || step < 0 && r.At > 0 || step > 0 && r.At < len(r.Values)-1; !live {
			ak = Grey(.25)
		}
		c.Line(ax-d, mid-4.35, ax+d, mid+.3, ak, 1.35)
		c.Line(ax+d, mid-.3, ax-d, mid+4.35, ak, 1.35)
		if !r.Off {
			spots = append(spots, Spot{R: Box(ax-17, y, 34, RowHeight), What: SpotStep, N: step})
		}
	}
	centreX := x + w*.7665
	switch r.Kind {
	case Note:
		c.Text(f, c.Fit(f, r.Label, w-90), x+indent, mid, Grey(.6), Left)
		if r.Wait {
			k.Dots(x+w-38, mid)
		}
		return spots
	case Fact:
		room := w - indent - 20
		n := min(c.Width(f, r.Text), room*.6)
		c.Text(f, c.Fit(f, r.Label, room-n-14), x+indent, mid, ink, Left)
		c.Text(f, c.Fit(f, r.Text, max(n+.5, room-14-c.Width(f, r.Label))), x+w-20, mid, ink.Alpha(.85), Right)
		return spots
	case Ask:
		label(w - 270)
		for i, s := range r.Values {
			b := Box(x+w-236+float64(i)*114, y+8, 106, RowHeight-16)
			ink := Grey(.7)
			if r.On && i == r.At {
				ink = Grey(.04)
				c.Fill(b, Grey(.9))
			} else {
				c.Outline(b, Grey(1).Alpha(.28), 1)
			}
			c.Text(c.Sans(15, true), c.Fit(c.Sans(15, true), s, 100), float64(b.L+b.R)/2, mid, ink, Centre)
			spots = append(spots, Spot{R: b, What: SpotAnswer, N: i})
		}
		return spots
	case Button:
		label(w * .68)
		if r.Text != "" {
			c.Text(f, c.Fit(f, r.Text, w-50-indent-24-c.Width(f, r.Label)), x+w-50, mid, ink, Right)
		}
		// a frame with an arrow going out of it
		a, b := x+w-35.6, mid-7.4
		for _, l := range [][4]float64{{7.3, 1.5, 0, 1.5}, {1, 1.5, 1, 16}, {0, 16, 15, 16}, {15, 16.9, 15, 9.5}, {8, 8, 15.6, .9}, {9.6, 0, 16.7, 0}, {16, 0, 16, 7}} {
			c.Line(a+l[0], b+l[1]-1, a+l[2], b+l[3]-1, ink, 1.9)
		}
		return spots
	case Write:
		label(w * .50)
		s, tk := r.Text, ink
		if r.Writing {
			wide := min(236, (x+w-centreX)*2-8) // a narrow list has a narrow field
			field := Box(centreX-wide/2, y+7, wide, RowHeight-14)
			c.Fill(field, Grey(0).Alpha(.85))
			c.Outline(field, Grey(1).Alpha(.6), 1)
			tw, middle := c.Width(f, s), centreX
			put := func() {
				c.Text(f, s, middle, mid, Grey(1), Centre)
				if at := middle + tw/2 + 1.5; r.Caret {
					if r.Rest != "" {
						at -= c.Width(f, r.Rest)
					}
					c.Line(at, mid-8, at, mid+8, Grey(1), 1.2)
				}
			}
			if w < listWidth && tw > wide-16 { // what does not fit goes out at the left
				middle -= (tw - wide + 16) / 2
				c.Clip(field, put)
			} else {
				put()
			}
			return append(spots, Spot{R: area, What: SpotLetters})
		}
		if s == "" {
			s, tk = r.Empty, ink.Alpha(.5)
		}
		if w < listWidth {
			s = c.Fit(f, s, (x+w-centreX)*2-8)
		}
		c.Text(f, s, centreX, mid, tk, Centre)
		return spots
	case Slider:
		nf := c.Tech(15.5)
		const over = 44 // the values here have units, and need more room than those of the game
		label(w*.505 - over)
		a, b := x+338.7-over, x+539.3-over
		n := len(r.Values) - 1
		c.Line(a, mid, b, mid, Grey(.32), 1)
		marks := n
		if n > 25 {
			marks = 20
		}
		for i := 0; i <= marks; i++ {
			tx, h, g := a+(b-a)*float64(i)/float64(marks), 3.75, .32
			if i == 0 || i == marks || 2*i == marks {
				h, g = 4.5, .54
			}
			c.Line(tx, mid-h, tx, mid+h, Grey(g), 1)
		}
		at := a + (b-a)*float64(r.At)/float64(n)
		c.Line(at, mid-10, at, mid+10, Grey(.96), 1.2)
		sign := Grey(.76)
		arrow(a-20.2, -2.3, -1)
		c.Line(a-11.8, mid, a-6.8, mid, sign, 1.9)
		c.Line(b+4.2, mid, b+13.2, mid, sign, 1.8)
		c.Line(b+8.7, mid-4.25, b+8.7, mid+4.25, sign, 1.8)
		arrow(b+19.2, 2.3, 1)
		v := r.Values[r.At]
		c.Text(nf, v, max(x+w-46, b+31+c.Width(nf, v)/2), mid, Grey(.70), Centre) // clear of the arrow
		if !r.Off {
			spots = append(spots, Spot{R: Box(a-5, y+8, b-a+10, RowHeight-16), What: SpotTrack, A: a, B: b})
		}
		return spots
	}
	label(w * .50)
	c.Text(f, c.Fit(f, r.Values[r.At], 216), centreX, mid-3.7, ink, Centre)
	// one mark for each value, the one in use lit
	n, room := float64(len(r.Values)), 213.0
	if w < listWidth { // clear of the arrows
		room = w * .34
	}
	each := min(26.4, room/n)
	gap := min(2.4, each*.2)
	for i := 0; i < len(r.Values) && len(r.Values) > 1; i++ {
		m := Grey(.29)
		if i == r.At {
			m = Grey(.69)
		}
		c.Fill(Box(centreX-each*n/2+each*float64(i)+gap/2, mid+9.7, each-gap, 2.6), m)
	}
	arrow(x+w*.5655, -2.3, -1)
	arrow(x+w*.9665, 2.3, 1)
	return spots
}

// Dots go up and down while something is being waited for.
func (k *Kit) Dots(x, y float64) {
	for i := 0; i < 3; i++ {
		k.Disc(x+float64(i-1)*13, y, 2, Grey(1).Alpha(.25+.65*math.Max(0, math.Sin(k.T*4-float64(i)*.8))))
	}
}

// FocusRow is the light around what is chosen. A soft brighter part of it comes and goes along the edges.
func (k *Kit) FocusRow(r Rect) {
	c := k.Canvas
	c.Picture(k.Focus, r, 1, nil)
	const period = 5.0
	p := math.Mod(k.T, period) / period
	a := math.Pow(math.Sin(math.Pi*p), 2)
	at := float64(r.L) + float64(r.R-r.L)*(.15+.45*p)
	c.Clip(r, func() {
		c.Picture(k.Glow, Box(at-320, float64(r.B)-24, 640, 48), .80*a, nil)
		c.Picture(k.Glow, Box(at-320, float64(r.T)-24, 640, 48), .22*a, nil)
	})
	c.Outline(r.Grow(-.65), Grey(1).Alpha(.42), 1.3)
}

// beat is one heartbeat, as an electrocardiogram draws it. t goes from 0 to 1.
func beat(t float64) float64 {
	bump := func(at, width, height float64) float64 { d := (t - at) / width; return height * math.Exp(-d*d) }
	return bump(.18, .035, .13) + bump(.285, .012, -.16) + bump(.32, .013, 1) + bump(.352, .014, -.34) + bump(.55, .05, .22)
}

// Pulse is the heart monitor: a line drawn by a point that runs from left to right, over what is left of the last pass.
// rate is the beats per second (0 = no beat), and steps how fine the line is.
func (k *Kit) Pulse(r Rect, ink Colour, rate float64, steps int) {
	c := k.Canvas
	x0, w := float64(r.L), float64(r.R-r.L)
	mid, h := float64(r.T)+float64(r.B-r.T)*.66, float64(r.B-r.T)*.62
	for i := 0; i <= 12; i++ {
		x := x0 + w*float64(i)/12
		c.Line(x, float64(r.T), x, float64(r.B), Grey(1).Alpha(.045), 1)
	}
	for i := 0; i <= 3; i++ {
		y := float64(r.T) + float64(r.B-r.T)*float64(i)/3
		c.Line(x0, y, x0+w, y, Grey(1).Alpha(.045), 1)
	}
	const pass = 2.6 // seconds from side to side
	at := func(t float64) float64 {
		if rate == 0 {
			return mid
		}
		return mid - h*beat(math.Mod(t*rate, 1))
	}
	head := math.Mod(k.T, pass) / pass
	px, py := 0.0, 0.0
	for i := 0; i <= steps; i++ {
		p := float64(i) / float64(steps)
		age := head - p // of the width, since the point was here
		if age < 0 {
			age++
		}
		x, y := x0+w*p, at(k.T-age*pass+100*pass)
		if a := math.Pow(1-age, 1.6); i > 0 && age < .93 {
			c.Line(px, py, x, y, ink.Alpha(.20*a), 5)
			c.Line(px, py, x, y, ink.Alpha(a), 1.5)
		}
		px, py = x, y
	}
	x, y := x0+w*head, at(k.T+100*pass)
	c.Picture(k.Glow, Box(x-13, y-13, 26, 26), .55, nil)
	c.Disc(x, y, 2, Grey(1))
}

const listWidth = 500.0 // of the lists of the launcher, at least: the ones over the game are narrower

// CapWidth is how wide Cap will be.
func (k *Kit) CapWidth(key int) float64 {
	return k.wide(markOf(markFor(key, k.Pad, k.PS), k.Pad, k.PS), keyTall)
}

// Cap draws the key or the button that does something, and returns its width. y is its middle.
func (k *Kit) Cap(key int, x, y float64) float64 {
	b := markOf(markFor(key, k.Pad, k.PS), k.Pad, k.PS)
	k.button(b, x, y, keyTall, 1)
	return k.wide(b, keyTall)
}

// Keycap draws a key by its name, such as F8, or the buttons of Sticks, and returns its width.
func (k *Kit) Keycap(t string, x, y float64) float64 {
	return k.Text(k.Tech(keyTall/inText), KeyMark(t), x, y, Grey(.95), Left)
}

func (k *Kit) KeycapWidth(t string) float64 { return k.Width(k.Tech(keyTall/inText), KeyMark(t)) }

// Prompts writes them in a line from x, or around it, and returns where each one is. over tells where the mouse is.
func (k *Kit) Prompts(list []Prompt, x, y float64, middle bool, over func(Rect) bool) (places []Rect) {
	const gap, between = 10.0, 19.0
	c, f := k.Canvas, k.Sans(17.6, false)
	if middle {
		total := -between
		for _, p := range list {
			total += k.CapWidth(p.Key) + gap + c.Width(f, p.Text) + between
		}
		x -= total / 2
	}
	for _, p := range list {
		from := x
		x += k.Cap(p.Key, x, y) + gap
		r := Box(from-4, y-13, x-from+c.Width(f, p.Text)+8, 26)
		ink := Grey(.89)
		if over(r) {
			ink = Grey(1)
		}
		x += c.Text(f, p.Text, x, y, ink, Left) + between
		places = append(places, r)
	}
	return places
}

// Slab is the black plate behind the notices, the vote and the achievement.
func (k *Kit) Slab(r Rect) {
	k.Fill(r, Colour{A: .86})
	k.Picture(k.Focus, r, .55, nil)
	k.Outline(r.Grow(-.65), Grey(1).Alpha(.3), 1.2)
}
