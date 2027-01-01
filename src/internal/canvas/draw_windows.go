// Package canvas draws with Direct2D and DirectWrite, both part of Windows, with the letters and the look of the launcher:
// in a window of its own, or on a transparent Sheet that lies over the game. Everything here belongs to the thread that
// made the canvas.
//
//   - draw_windows.go  the shapes, the pictures and the text
//   - fonts_windows.go the letters, that are inside the program
//   - row.go           what the rows of settings hold, and the names of the keys
//   - kit_windows.go   the pieces of the screens: rows, the light of the chosen one, the heart monitor, the keys
//   - sheet_windows.go the transparent picture that lies over the game
package canvas

import (
	"errors"
	"math"
	"syscall"
	"unsafe"

	"renascido/internal/art"
	"renascido/internal/win"
)

var (
	d2dCreate    = syscall.NewLazyDLL("d2d1.dll").NewProc("D2D1CreateFactory")
	dwriteCreate = syscall.NewLazyDLL("dwrite.dll").NewProc("DWriteCreateFactory")

	iidD2D     = win.GUID{A: 0x06152247, B: 0x6f50, C: 0x465a, D: [8]byte{0x92, 0x45, 0x11, 0x8b, 0xfd, 0x3b, 0x60, 0x07}}
	iidDWrite  = win.GUID{A: 0xb859ee5a, B: 0xd838, C: 0x4b5b, D: [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48}}
	iidLayout1 = win.GUID{A: 0x9064d822, B: 0x80a7, C: 0x465c, D: [8]byte{0xa9, 0x86, 0xdf, 0x65, 0xf7, 0x8b, 0x8f, 0xeb}}
)

// Places of the functions used, in each object's table.
const (
	fCreateWindowTarget = 14
	fCreateDCTarget     = 16

	tCreateBitmap = 4
	tCreateBrush  = 8
	tDrawLine     = 15
	tDrawRect     = 16
	tFillRect     = 17
	tDrawRound    = 18
	tFillRound    = 19
	tDrawEllipse  = 20
	tFillEllipse  = 21
	tDrawBitmap   = 26
	tDrawLayout   = 28
	tSetTransform = 30
	tTextAlias    = 34
	tPushClip     = 45
	tPopClip      = 46
	tClear        = 47
	tBegin        = 48
	tEnd          = 49
	tResize       = 58 // of a window target
	tBindDC       = 57 // of a memory target

	bSetColor = 8

	wCreateFormat = 15
	wCreateLayout = 18

	lAlign       = 3
	lWrap        = 5
	lSpacing     = 10
	lMetrics     = 60
	lCharSpace   = 69
	lHitPosition = 65
	needsTarget  = 0x8899000C // the graphics card went away; make the target again
)

const lineHeight, baseline = 1.21, .94 // of the size of the letters

type Colour struct{ R, G, B, A float32 }

// Grey is a grey from 0 (black) to 1 (white).
func Grey(v float64) Colour { return Colour{float32(v), float32(v), float32(v), 1} }

func RGB(r, g, b float64) Colour { return Colour{float32(r), float32(g), float32(b), 1} }

func (c Colour) Alpha(a float64) Colour { c.A *= float32(a); return c }

// Face is a font at a size. Use Sans and Tech.
type Face struct {
	family  string
	weight  int
	stretch int
	size    float64
	space   float64 // between letters
}

type layoutKey struct {
	Face
	text  string
	width float64
	align int
	pad   bool // only of a text with buttons: what was held, and the picture of them
	ps    int
	cut   *cut
}

type layout struct {
	obj   *win.Object
	w, h  float64
	size  float64
	spots []spot
}

// Picture is a bitmap that is sent to the target when it is first drawn.
type Picture struct {
	src *art.Bitmap
	obj *win.Object
}

// Canvas draws in a space where 1 is one pixel of a 1280x720 screen, whatever the size of the real one.
type Canvas struct {
	hwnd          uintptr // the window drawn on, or
	dc            uintptr // the picture in memory drawn on
	kind          uint32  // of a memory target: Software or Hardware
	clear         Colour
	d2d, dw       *win.Object
	own           *win.Object // the fonts inside the program
	target, brush *win.Object
	pxW, pxH      int
	Scale, W, H   float64
	Fade          float64 // everything is multiplied by this alpha
	DX, DY        float64 // and moved by this
	formats       map[Face]*win.Object
	families      map[string]string
	layouts       map[layoutKey]*layout
	pictures      map[*Picture]bool
	Pad           bool // the player is using a controller
	PS            int  // 4 or 5 if it is one of PlayStation
	cut           *cut // the buttons, and their pictures for this target
	sheets        [2]*Picture
	Err           error          // of the last frame
	Cut           func(s string) // for tests: a text that did not fit
}

// New makes the canvas of a whole window.
func New(hwnd uintptr) (*Canvas, error) {
	c := &Canvas{hwnd: hwnd, clear: Colour{0, 0, 0, 1}, Fade: 1, formats: map[Face]*win.Object{}, families: map[string]string{}, layouts: map[layoutKey]*layout{}, pictures: map[*Picture]bool{}}
	if d2dCreate.Find() != nil || dwriteCreate.Find() != nil {
		return nil, errors.New("Direct2D is missing")
	}
	r, _, _ := d2dCreate.Call(0, uintptr(unsafe.Pointer(&iidD2D)), 0, uintptr(unsafe.Pointer(&c.d2d)))
	if err := win.Result(r); err != nil {
		return nil, err
	}
	r, _, _ = dwriteCreate.Call(0, uintptr(unsafe.Pointer(&iidDWrite)), uintptr(unsafe.Pointer(&c.dw)))
	if err := win.Result(r); err != nil {
		return nil, err
	}
	if c.loadFonts() != nil {
		c.own = nil
	}
	return c, nil
}

func utf16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// Family is the first of the names that this PC has.
func (c *Canvas) Family(names ...string) string {
	if c.has(names[0]) {
		return names[0]
	}
	const getFonts, findFamily = 3, 5
	var fonts *win.Object
	if c.dw.Try(getFonts, uintptr(unsafe.Pointer(&fonts)), 0) == nil {
		defer fonts.Release()
		for _, n := range names {
			var index, found uint32
			w, _ := syscall.UTF16PtrFromString(n)
			if fonts.Try(findFamily, uintptr(unsafe.Pointer(w)), uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&found))) == nil && found != 0 {
				return n
			}
		}
	}
	return "Segoe UI"
}

func (c *Canvas) makeTarget() error {
	props := struct {
		kind, format, alpha uint32
		dpiX, dpiY          float32
		usage, level        uint32
	}{format: 87, alpha: 3, dpiX: 96, dpiY: 96}
	if c.dc != 0 {
		props.kind, props.alpha = c.kind, 1 // the transparency goes in the picture, already multiplied
		if err := c.d2d.Try(fCreateDCTarget, uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&c.target))); err != nil {
			return err
		}
		return c.makeBrush()
	}
	hw := struct {
		hwnd    uintptr
		w, h    uint32
		present uint32
	}{c.hwnd, uint32(c.pxW), uint32(c.pxH), 0}
	if err := c.d2d.Try(fCreateWindowTarget, uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&hw)), uintptr(unsafe.Pointer(&c.target))); err != nil {
		return err
	}
	return c.makeBrush()
}

func (c *Canvas) makeBrush() error {
	white := Colour{1, 1, 1, 1}
	c.target.Call(tTextAlias, 2) // grey antialiasing: the text is over moving pictures
	if err := c.target.Try(tCreateBrush, uintptr(unsafe.Pointer(&white)), 0, uintptr(unsafe.Pointer(&c.brush))); err != nil {
		c.target.Release() // a half-made target must not be reused on the next frame
		c.target = nil
		return err
	}
	return nil
}

func (c *Canvas) dropTarget() {
	for p := range c.pictures {
		p.obj.Release()
		p.obj = nil
	}
	c.pictures = map[*Picture]bool{}
	c.brush.Release()
	c.target.Release()
	c.brush, c.target = nil, nil
}

func (c *Canvas) Resize(w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	c.Scale = min(float64(w)/1280, float64(h)/720)
	c.size(w, h)
}

// Pixels is what the window measures.
func (c *Canvas) Pixels() (w, h int) { return c.pxW, c.pxH }

// size is Resize with the scale already known: a Sheet is only a piece of the screen.
func (c *Canvas) size(w, h int) {
	c.pxW, c.pxH = w, h
	c.W, c.H = float64(w)/c.Scale, float64(h)/c.Scale
	if c.target != nil && c.dc == 0 {
		size := [2]uint32{uint32(w), uint32(h)}
		if c.target.Try(tResize, uintptr(unsafe.Pointer(&size))) != nil {
			c.dropTarget()
		}
	}
}

// Frame draws one picture of the window; EndDraw waits for the screen.
func (c *Canvas) Frame(draw func()) {
	if c.pxW == 0 {
		return
	}
	if c.target == nil {
		if c.Err = c.makeTarget(); c.Err != nil {
			return
		}
	}
	if len(c.layouts) > 600 {
		for k, l := range c.layouts {
			l.obj.Release()
			delete(c.layouts, k)
		}
	}
	if c.dc != 0 {
		all := [4]int32{0, 0, int32(c.pxW), int32(c.pxH)}
		if c.Err = c.target.Try(tBindDC, c.dc, uintptr(unsafe.Pointer(&all))); c.Err != nil {
			c.dropTarget()
			return
		}
	}
	c.target.Call(tBegin)
	c.Fade, c.DX, c.DY = 1, 0, 0
	c.transform(1, 0, 0)
	c.target.Call(tClear, uintptr(unsafe.Pointer(&c.clear)))
	draw()
	if c.Err = c.target.Try(tEnd, 0, 0); c.Err == win.Error(needsTarget) {
		c.dropTarget()
	}
}

// transform zooms everything drawn after it around the point x, y.
func (c *Canvas) transform(zoom, x, y float64) {
	s := float32(c.Scale * zoom)
	m := [6]float32{s, 0, 0, s, float32((x - x*zoom) * c.Scale), float32((y - y*zoom) * c.Scale)}
	c.target.Call(tSetTransform, uintptr(unsafe.Pointer(&m)))
}

// Zoomed draws with everything zoom times the size, from the point x, y on: it is the 0, 0 of draw.
func (c *Canvas) Zoomed(zoom, x, y float64, draw func()) {
	dx, dy := c.DX, c.DY
	c.DX, c.DY = 0, 0
	c.target.Call(tSetTransform, uintptr(unsafe.Pointer(&[6]float32{float32(c.Scale * zoom), 0, 0, float32(c.Scale * zoom), float32((x + dx) * c.Scale), float32((y + dy) * c.Scale)})))
	draw()
	c.DX, c.DY = dx, dy
	c.transform(1, 0, 0)
}

func (c *Canvas) ink(k Colour) uintptr {
	k.A *= float32(c.Fade)
	c.brush.Call(bSetColor, uintptr(unsafe.Pointer(&k)))
	return uintptr(unsafe.Pointer(c.brush))
}

func (c *Canvas) at(r Rect) Rect {
	x, y := float32(c.DX), float32(c.DY)
	return Rect{r.L + x, r.T + y, r.R + x, r.B + y}
}

func (c *Canvas) Fill(r Rect, k Colour) {
	r = c.at(r)
	c.target.Call(tFillRect, uintptr(unsafe.Pointer(&r)), c.ink(k))
}

func (c *Canvas) Outline(r Rect, k Colour, width float64) {
	r = c.at(r)
	c.target.Call(tDrawRect, uintptr(unsafe.Pointer(&r)), c.ink(k), win.F(float32(width)), 0)
}

func (c *Canvas) Round(r Rect, radius float64, k Colour) {
	r = c.at(r)
	v := struct {
		r      Rect
		rx, ry float32
	}{r, float32(radius), float32(radius)}
	c.target.Call(tFillRound, uintptr(unsafe.Pointer(&v)), c.ink(k))
}

func (c *Canvas) Disc(x, y, r float64, k Colour) {
	e := [4]float32{float32(x + c.DX), float32(y + c.DY), float32(r), float32(r)}
	c.target.Call(tFillEllipse, uintptr(unsafe.Pointer(&e)), c.ink(k))
}

func (c *Canvas) Line(x0, y0, x1, y1 float64, k Colour, width float64) {
	if width <= 1.4 && (x0 == x1 || y0 == y1) { // whole pixels of the screen, so that it is sharp
		n := max(1, math.Round(width*c.Scale))
		sharp := func(v, d float64) float64 { return (math.Round((v+d)*c.Scale-n/2)+n/2)/c.Scale - d }
		if width = n / c.Scale; x0 == x1 {
			x0 = sharp(x0, c.DX)
			x1 = x0
		} else {
			y0 = sharp(y0, c.DY)
			y1 = y0
		}
	}
	c.target.Call(tDrawLine, win.P(float32(x0+c.DX), float32(y0+c.DY)), win.P(float32(x1+c.DX), float32(y1+c.DY)), c.ink(k), win.F(float32(width)), 0)
}

func (c *Canvas) Clip(r Rect, draw func()) {
	r = c.at(r)
	c.target.Call(tPushClip, uintptr(unsafe.Pointer(&r)), 0)
	draw()
	c.target.Call(tPopClip)
}

// Size is what the picture measures, in its own pixels.
func (p *Picture) Size() (w, h float64) { return float64(p.src.W), float64(p.src.H) }

func NewPicture(b *art.Bitmap) *Picture { return &Picture{src: b} }

func (c *Canvas) load(p *Picture) bool {
	if p == nil || p.src == nil {
		return false
	}
	if p.obj != nil {
		return true
	}
	props := struct {
		format, alpha uint32
		dpiX, dpiY    float32
	}{87, 1, 96, 96}
	if c.target.Try(tCreateBitmap, win.U(uint32(p.src.W), uint32(p.src.H)), uintptr(unsafe.Pointer(&p.src.Pix[0])), uintptr(p.src.W*4),
		uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&p.obj))) != nil {
		p.obj = nil
		return false
	}
	c.pictures[p] = true
	return true
}

func (c *Canvas) Forget(p *Picture) {
	if p != nil && p.obj != nil {
		p.obj.Release()
		p.obj = nil
		delete(c.pictures, p)
	}
}

// Picture stretches the picture over r; part is the piece of it to use, in its own pixels (nil = all).
func (c *Canvas) Picture(p *Picture, r Rect, alpha float64, part *Rect) {
	if !c.load(p) {
		return
	}
	r = c.at(r)
	c.target.Call(tDrawBitmap, uintptr(unsafe.Pointer(p.obj)), uintptr(unsafe.Pointer(&r)), win.F(float32(alpha*c.Fade)), 1, uintptr(unsafe.Pointer(part)))
}

const (
	Left = iota
	Right
	Centre
)

// Layout measures and breaks a text once and keeps it. width 0 = one line.
func (c *Canvas) Layout(f Face, s string, width float64, align int) *layout {
	key := layoutKey{Face: f, text: s, width: width, align: align}
	var holes []*button
	if marked(s) {
		key.pad, key.ps, key.cut = c.Pad, c.PS, c.fresh()
	}
	if l := c.layouts[key]; l != nil {
		return l
	}
	if marked(s) {
		s, holes = c.holes(s)
	}
	empty := &layout{}
	plain := f
	plain.space = 0
	format := c.formats[plain]
	if format == nil {
		fonts := c.own
		if !c.has(f.family) {
			fonts = nil
		}
		if c.dw.Try(wCreateFormat, uintptr(unsafe.Pointer(utf16(f.family))), uintptr(unsafe.Pointer(fonts)), uintptr(f.weight), 0, uintptr(f.stretch), win.F(float32(f.size)),
			uintptr(unsafe.Pointer(utf16("pt-br"))), uintptr(unsafe.Pointer(&format))) != nil {
			return empty
		}
		// every font with the same lines, whatever its own idea of them
		format.Call(lSpacing, 1, win.F(float32(f.size*lineHeight)), win.F(float32(f.size*baseline)))
		c.formats[plain] = format
	}
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return empty
	}
	w := width
	if w == 0 {
		w = 10000
	}
	var obj *win.Object
	if c.dw.Try(wCreateLayout, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(format)), win.F(float32(w)), win.F(10000),
		uintptr(unsafe.Pointer(&obj))) != nil {
		return empty
	}
	if width == 0 {
		obj.Call(lWrap, 1)
	} else {
		obj.Call(lAlign, uintptr(align))
	}
	if f.space != 0 {
		if l1, err := obj.Query(&iidLayout1); err == nil {
			l1.Call(lCharSpace, 0, win.F(float32(f.space)), 0, win.U(0, uint32(len(u)-1)))
			l1.Release()
		}
	}
	if holes != nil {
		c.widen(obj, f, u, holes, false)
	}
	var m struct {
		left, top, width, trailing, height, maxW, maxH float32
		bidi, lines                                    uint32
	}
	obj.Call(lMetrics, uintptr(unsafe.Pointer(&m)))
	l := &layout{obj: obj, w: float64(m.trailing), h: float64(m.height), size: f.size}
	if holes != nil {
		l.spots = c.widen(obj, f, u, holes, true)
	}
	c.layouts[key] = l
	return l
}

func (c *Canvas) Width(f Face, s string) float64 { return c.Layout(f, s, 0, Left).w }

func (c *Canvas) put(l *layout, x, y float64, k Colour) {
	if l.obj != nil {
		c.target.Call(tDrawLayout, win.P(float32(x+c.DX), float32(y+c.DY)), uintptr(unsafe.Pointer(l.obj)), c.ink(k), 0)
	}
	for _, s := range l.spots {
		c.button(s.k, x+s.x, y+s.y, l.size*inText, float64(k.A))
	}
}

// Text writes one line with the middle of its capitals at y; x is its left, right or centre.
func (c *Canvas) Text(f Face, s string, x, y float64, k Colour, align int) float64 {
	l := c.Layout(f, s, 0, Left)
	switch align {
	case Right:
		x -= l.w
	case Centre:
		x -= l.w / 2
	}
	c.put(l, x, y+f.size*(capital[f.family]/2-baseline), k)
	return l.w
}

// Fit is text cut to a width, ending in "…".
func (c *Canvas) Fit(f Face, s string, width float64) string {
	if c.Width(f, s) <= width {
		return s
	}
	if c.Cut != nil {
		c.Cut(s)
	}
	r := []rune(s)
	lo, hi := 0, len(r)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if c.Width(f, string(r[:mid])+"…") <= width {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(r[:lo]) + "…"
}

// Para writes text in several lines from y down and returns its height.
func (c *Canvas) Para(f Face, s string, x, y, width float64, k Colour, align int) float64 {
	l := c.Layout(f, s, width, align)
	c.put(l, x, y, k)
	return l.h
}

// Ease slows down towards the end; t goes from 0 to 1.
func Ease(t float64) float64 { t = max(0, min(1, t)); return 1 - math.Pow(1-t, 3) }

// Tall is the height that Para needs.
func (c *Canvas) Tall(f Face, s string, width float64) float64 { return c.Layout(f, s, width, Left).h }

// Sans is the font of the texts. The game does not use heavy ones: strong is just a little thicker.
func (c *Canvas) Sans(size float64, strong bool) Face {
	return c.kindOf(bodyFont, "Segoe UI", 5, size, strong)
}

// Tech is the font of the titles and labels.
func (c *Canvas) Tech(size float64) Face { return c.kindOf(titleFont, "Bahnschrift", 4, size, false) }

// Serif is the font of the menu of the title, and Worn the one of the logo.
func (c *Canvas) Serif(size float64) Face { return c.kindOf(menuFont, "Cambria", 5, size, false) }

func (c *Canvas) Worn(size float64) Face {
	f := c.kindOf(wornFont, "Cambria", 5, size, false)
	f.space = size * .16
	return f
}

func (c *Canvas) kindOf(name, other string, stretch int, size float64, strong bool) Face {
	f := Face{family: name, weight: 400, stretch: stretch, size: size}
	if strong {
		f.weight = 500
	}
	if c.families[name] == "" {
		c.families[name] = c.Family(name, other)
	}
	f.family = c.families[name]
	return f
}

// Close lets go of everything.
func (c *Canvas) Close() {
	if c.target != nil {
		c.dropTarget()
	}
	for _, l := range c.layouts {
		l.obj.Release()
	}
	for _, f := range c.formats {
		f.Release()
	}
	c.layouts, c.formats = nil, nil
	c.own.Release()
	c.dw.Release()
	c.d2d.Release()
}
