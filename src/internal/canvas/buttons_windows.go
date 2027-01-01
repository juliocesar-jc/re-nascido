package canvas

import (
	"math"
	"strings"
	"sync/atomic"
	"unsafe"

	"renascido/internal/art"
	"renascido/internal/win"
)

// The keys and the buttons, drawn with the picture that the player's own game has of them (internal/setup/padicons.go).
// While there is none, as before the game is chosen, they are drawn here alike.

const (
	cell     = 80   // a place of the picture
	keySide  = 50.0 // how tall a key of the keyboard is in it
	keyTall  = 24.0 // and on the screens
	inText   = 1.26 // the same, for a letter of size 1, in the middle of a text
	light    = 135
	marksRow = 10 // in our own picture, with only what is used
)

// cut is the picture with the buttons, one after the other, in its size and in half.
type cut struct {
	full, half *art.Bitmap
	from, to   []float64 // where each one begins and ends, from the left of its place
}

var using atomic.Pointer[cut]

// UseButtons gives every canvas the picture of the game: 13 places each way, and those of PlayStation from the 14th
// line on. nil = there is none.
func UseButtons(b *art.Bitmap) {
	if b == nil || b.W != 13*cell || b.H < 17*cell {
		using.Store(nil)
		return
	}
	n := len(buttons)
	c := &cut{full: art.New(marksRow*cell, (n+marksRow-1)/marksRow*cell), from: make([]float64, n), to: make([]float64, n)}
	for i, k := range buttons {
		y0 := k.y
		if k.ps {
			y0 += 13
		}
		first, last := cell, 0
		for y := range cell {
			at := ((y0*cell+y)*b.W + k.x*cell) * 4
			row := b.Pix[at : at+cell*4]
			copy(c.full.Pix[((i/marksRow*cell+y)*c.full.W+i%marksRow*cell)*4:], row)
			for x := range cell {
				if row[x*4+3] > 100 {
					first, last = min(first, x), max(last, x+1)
				}
			}
		}
		if last <= first { // an empty place: not the picture we know
			using.Store(nil)
			return
		}
		c.from[i], c.to[i] = float64(first), float64(last)
	}
	for i := 0; i < len(c.full.Pix); i += 4 { // the screens are darker than the game: a little more light
		p := c.full.Pix[i : i+4]
		for v := range 3 {
			p[v] = byte(min(int(p[3]), int(p[v])*light/100))
		}
	}
	c.half = c.full.Half()
	using.Store(c)
}

// fresh takes the picture in use, which another thread may have changed.
func (c *Canvas) fresh() *cut {
	b := using.Load()
	if b != c.cut {
		for _, p := range c.sheets {
			c.Forget(p)
		}
		if c.cut, c.sheets = b, [2]*Picture{}; b != nil {
			c.sheets = [2]*Picture{NewPicture(b.full), NewPicture(b.half)}
		}
	}
	return b
}

func place(k *button) int { return int(named[k.name]) - marksAt }

// wide is how wide a button is when a key is tall.
func (c *Canvas) wide(k *button, tall float64) float64 {
	if b := c.fresh(); b != nil {
		i := place(k)
		return (b.to[i] - b.from[i]) * tall / keySide
	}
	if n := len([]rune(k.label)); n > 1 && k.name != "Mouse2" {
		return max(tall, c.Width(c.Tech(tall*.6), k.label)+tall*.4)
	}
	if k.name == "Mouse2" {
		return tall * .7
	}
	return tall
}

// button draws one with its left at x and its middle at y.
func (c *Canvas) button(k *button, x, y, tall, alpha float64) {
	w := c.wide(k, tall)
	if b := c.cut; b != nil {
		i, s := place(k), tall/keySide
		p, d := c.sheets[0], 1.0
		if s*c.Scale < .6 { // small: the half one, which does not lose lines
			p, d = c.sheets[1], 2
		}
		const edge = 2 // what is soft around it
		left, top := float64(i%marksRow*cell)+b.from[i]-edge, float64(i/marksRow*cell)
		part := Box(left/d, top/d, (b.to[i]-b.from[i]+2*edge)/d, cell/d)
		c.Picture(p, Box(x-edge*s, y-cell/2*s, w+2*edge*s, cell*s), alpha, &part)
		return
	}
	body, rim, ink := Grey(.10).Alpha(alpha), Grey(.34).Alpha(alpha), Grey(.72).Alpha(alpha)
	r, u := Box(x, y-tall/2, w, tall), tall/24
	switch {
	case k.name == "Mouse2":
		c.Round(r, w/2, rim)
		c.Round(r.Grow(-1), w/2-1, body)
		c.Clip(Box(x+w/2, y-tall/2, w/2, tall*.45), func() { c.Round(r.Grow(-1), w/2-1, ink) })
		return
	case k.pad && len([]rune(k.label)) == 1:
		mid := x + w/2
		c.Disc(mid, y, tall/2, rim)
		c.Disc(mid, y, tall/2-1, body)
		own := map[string]Colour{"A": RGB(.36, .67, .30), "B": RGB(.80, .24, .20), "X": RGB(.20, .48, .74), "Y": RGB(.85, .73, .30),
			"✕": RGB(.44, .59, .84), "○": RGB(.84, .33, .33), "□": RGB(.80, .49, .70), "△": RGB(.31, .69, .56)}[k.label].Alpha(alpha)
		switch d := 4.6 * u; k.label {
		case "✕":
			c.Line(mid-d, y-d, mid+d, y+d, own, 2*u)
			c.Line(mid-d, y+d, mid+d, y-d, own, 2*u)
		case "○":
			c.Disc(mid, y, 6.2*u, own)
			c.Disc(mid, y, 4.2*u, body)
		case "□":
			c.Outline(Box(mid-d, y-d, 2*d, 2*d), own, 2*u)
		case "△":
			c.Line(mid, y-6*u, mid-5.8*u, y+4*u, own, 2*u)
			c.Line(mid, y-6*u, mid+5.8*u, y+4*u, own, 2*u)
			c.Line(mid-5.8*u, y+4*u, mid+5.8*u, y+4*u, own, 2*u)
		default:
			c.Text(c.Tech(tall*.66), k.label, mid, y, own, Centre)
		}
		return
	case k.pad:
		c.Round(r, 5*u, rim)
		c.Round(r.Grow(-1), 4*u, body)
	default:
		c.Fill(r, rim)
		c.Fill(r.Grow(-1), body)
	}
	c.Text(c.Tech(tall*.6), k.label, x+w/2, y, ink, Centre)
}

// spot is a button in the middle of a text that is already laid out.
type spot struct {
	k       *button
	x, y, w float64 // the left and the middle
}

// marked tells whether there are buttons in a text.
func marked(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r >= marksAt && r < doesAt+0x100 })
}

// holes takes the marks out of a text and leaves room for them: a space that does not break, made wide enough.
func (c *Canvas) holes(s string) (string, []*button) {
	var l []*button
	return strings.Map(func(r rune) rune {
		if k := markOf(r, c.Pad, c.PS); k != nil {
			l = append(l, k)
			return '\u00a0'
		}
		if r == '\u00a0' { // one of the text itself is not a hole
			return '\u2007'
		}
		return r
	}, s), l
}

// widen gives each hole its width, and finds where it ended up. It changes the layout, so the measures come after.
func (c *Canvas) widen(obj *win.Object, f Face, u []uint16, l []*button, find bool) (spots []spot) {
	var spacing *win.Object
	if !find {
		var err error
		if spacing, err = obj.Query(&iidLayout1); err != nil {
			return nil
		}
		defer spacing.Release()
	}
	plain, tall, line, n := f, f.size*inText, f.size*lineHeight, 0
	plain.space = 0
	bare := c.Width(plain, "\u00a0")
	for i, v := range u {
		if v != 0xa0 || n >= len(l) {
			continue
		}
		k := l[n]
		n++
		w := c.wide(k, tall)
		if !find {
			spacing.Call(lCharSpace, 0, win.F(float32(w-bare)), 0, win.U(uint32(i), 1))
			continue
		}
		var x, y float32
		var m struct {
			at, length               uint32
			left, top, width, height float32
			bidi                     uint32
			text, trimmed            int32
		}
		if obj.Try(lHitPosition, uintptr(i), 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(&m))) == nil {
			spots = append(spots, spot{k, float64(x), line*math.Round(float64(m.top)/line) + f.size*(baseline-capital[f.family]/2), w})
		}
	}
	return spots
}
