package launcher

import (
	"errors"
	"math"
	"syscall"
	"unsafe"

	"reverse-offline/internal/art"
	"reverse-offline/internal/win"
)

// Drawing with Direct2D and DirectWrite, both part of Windows. Everything here belongs to the window's thread.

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
	tResize       = 58

	bSetColor = 8

	wCreateFormat = 15
	wCreateLayout = 18

	lAlign      = 3
	lWrap       = 5
	lSpacing    = 10
	lMetrics    = 60
	lCharSpace  = 69
	needsTarget = 0x8899000C // the graphics card went away; make the target again
)

const lineHeight, baseline = 1.21, .94 // of the size of the letters

type rectf struct{ L, T, R, B float32 }

func box(x, y, w, h float64) rectf {
	return rectf{float32(x), float32(y), float32(x + w), float32(y + h)}
}

func (r rectf) has(x, y float64) bool {
	return float32(x) >= r.L && float32(x) < r.R && float32(y) >= r.T && float32(y) < r.B
}

func (r rectf) grow(d float32) rectf { return rectf{r.L - d, r.T - d, r.R + d, r.B + d} }

type colour struct{ R, G, B, A float32 }

func grey(v float64) colour { return colour{float32(v), float32(v), float32(v), 1} }

func (c colour) alpha(a float64) colour { c.A *= float32(a); return c }

type face struct {
	family  string
	weight  int
	stretch int
	size    float64
	space   float64 // between letters
}

func (f face) sized(n float64) face { f.size = n; return f }

type layoutKey struct {
	face
	text  string
	width float64
	align int
}

type layout struct {
	obj  *win.Object
	w, h float64
}

type picture struct {
	src *art.Bitmap
	obj *win.Object
}

// canvas draws in a space where 1 is one pixel of a 1280x720 window, whatever the size of the real one.
type canvas struct {
	hwnd           uintptr
	d2d, dw        *win.Object
	own            *win.Object // the fonts inside the program
	target, brush  *win.Object
	pxW, pxH       int
	scale, W, H    float64
	fade           float64 // everything is multiplied by this alpha
	dx, dy         float64 // and moved by this
	formats        map[face]*win.Object
	layouts        map[layoutKey]*layout
	pictures       map[*picture]bool
	lastFrameError error
}

func newCanvas(hwnd uintptr) (*canvas, error) {
	c := &canvas{hwnd: hwnd, fade: 1, formats: map[face]*win.Object{}, layouts: map[layoutKey]*layout{}, pictures: map[*picture]bool{}}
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

// family is the first of the names that this PC has.
func (c *canvas) family(names ...string) string {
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

func (c *canvas) makeTarget() error {
	props := struct {
		kind, format, alpha uint32
		dpiX, dpiY          float32
		usage, level        uint32
	}{format: 87, alpha: 3, dpiX: 96, dpiY: 96}
	hw := struct {
		hwnd    uintptr
		w, h    uint32
		present uint32
	}{c.hwnd, uint32(c.pxW), uint32(c.pxH), 0}
	if err := c.d2d.Try(fCreateWindowTarget, uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&hw)), uintptr(unsafe.Pointer(&c.target))); err != nil {
		return err
	}
	white := colour{1, 1, 1, 1}
	c.target.Call(tTextAlias, 2) // grey antialiasing: the text is over moving pictures
	if err := c.target.Try(tCreateBrush, uintptr(unsafe.Pointer(&white)), 0, uintptr(unsafe.Pointer(&c.brush))); err != nil {
		c.target.Release() // a half-made target must not be reused on the next frame
		c.target = nil
		return err
	}
	return nil
}

func (c *canvas) dropTarget() {
	for p := range c.pictures {
		p.obj.Release()
		p.obj = nil
	}
	c.pictures = map[*picture]bool{}
	c.brush.Release()
	c.target.Release()
	c.brush, c.target = nil, nil
}

func (c *canvas) resize(w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	c.pxW, c.pxH = w, h
	c.scale = min(float64(w)/1280, float64(h)/720)
	c.W, c.H = float64(w)/c.scale, float64(h)/c.scale
	if c.target != nil {
		size := [2]uint32{uint32(w), uint32(h)}
		if c.target.Try(tResize, uintptr(unsafe.Pointer(&size))) != nil {
			c.dropTarget()
		}
	}
}

// frame draws one picture of the window; EndDraw waits for the screen.
func (c *canvas) frame(draw func()) {
	if c.pxW == 0 {
		return
	}
	if c.target == nil {
		if c.lastFrameError = c.makeTarget(); c.lastFrameError != nil {
			return
		}
	}
	if len(c.layouts) > 600 {
		for k, l := range c.layouts {
			l.obj.Release()
			delete(c.layouts, k)
		}
	}
	c.target.Call(tBegin)
	black := colour{0, 0, 0, 1}
	c.fade, c.dx, c.dy = 1, 0, 0
	c.transform(1, 0, 0)
	c.target.Call(tClear, uintptr(unsafe.Pointer(&black)))
	draw()
	if err := c.target.Try(tEnd, 0, 0); err == win.Error(needsTarget) {
		c.dropTarget()
	}
}

// transform zooms everything drawn after it around the point x, y.
func (c *canvas) transform(zoom, x, y float64) {
	s := float32(c.scale * zoom)
	m := [6]float32{s, 0, 0, s, float32((x - x*zoom) * c.scale), float32((y - y*zoom) * c.scale)}
	c.target.Call(tSetTransform, uintptr(unsafe.Pointer(&m)))
}

func (c *canvas) ink(k colour) uintptr {
	k.A *= float32(c.fade)
	c.brush.Call(bSetColor, uintptr(unsafe.Pointer(&k)))
	return uintptr(unsafe.Pointer(c.brush))
}

func (c *canvas) at(r rectf) rectf {
	x, y := float32(c.dx), float32(c.dy)
	return rectf{r.L + x, r.T + y, r.R + x, r.B + y}
}

func (c *canvas) fill(r rectf, k colour) {
	r = c.at(r)
	c.target.Call(tFillRect, uintptr(unsafe.Pointer(&r)), c.ink(k))
}

func (c *canvas) outline(r rectf, k colour, width float64) {
	r = c.at(r)
	c.target.Call(tDrawRect, uintptr(unsafe.Pointer(&r)), c.ink(k), win.F(float32(width)), 0)
}

func (c *canvas) round(r rectf, radius float64, k colour) {
	r = c.at(r)
	v := struct {
		r      rectf
		rx, ry float32
	}{r, float32(radius), float32(radius)}
	c.target.Call(tFillRound, uintptr(unsafe.Pointer(&v)), c.ink(k))
}

func (c *canvas) disc(x, y, r float64, k colour) {
	e := [4]float32{float32(x + c.dx), float32(y + c.dy), float32(r), float32(r)}
	c.target.Call(tFillEllipse, uintptr(unsafe.Pointer(&e)), c.ink(k))
}

func (c *canvas) line(x0, y0, x1, y1 float64, k colour, width float64) {
	if width <= 1.4 && (x0 == x1 || y0 == y1) { // whole pixels of the screen, so that it is sharp
		n := max(1, math.Round(width*c.scale))
		sharp := func(v, d float64) float64 { return (math.Round((v+d)*c.scale-n/2)+n/2)/c.scale - d }
		if width = n / c.scale; x0 == x1 {
			x0 = sharp(x0, c.dx)
			x1 = x0
		} else {
			y0 = sharp(y0, c.dy)
			y1 = y0
		}
	}
	c.target.Call(tDrawLine, win.P(float32(x0+c.dx), float32(y0+c.dy)), win.P(float32(x1+c.dx), float32(y1+c.dy)), c.ink(k), win.F(float32(width)), 0)
}

func (c *canvas) clip(r rectf, draw func()) {
	r = c.at(r)
	c.target.Call(tPushClip, uintptr(unsafe.Pointer(&r)), 0)
	draw()
	c.target.Call(tPopClip)
}

func newPicture(b *art.Bitmap) *picture { return &picture{src: b} }

func (c *canvas) load(p *picture) bool {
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

func (c *canvas) forget(p *picture) {
	if p != nil && p.obj != nil {
		p.obj.Release()
		p.obj = nil
		delete(c.pictures, p)
	}
}

// draw stretches the picture over r; part is the piece of it to use, in its own pixels (nil = all).
func (c *canvas) draw(p *picture, r rectf, alpha float64, part *rectf) {
	if !c.load(p) {
		return
	}
	r = c.at(r)
	c.target.Call(tDrawBitmap, uintptr(unsafe.Pointer(p.obj)), uintptr(unsafe.Pointer(&r)), win.F(float32(alpha*c.fade)), 1, uintptr(unsafe.Pointer(part)))
}

const (
	left = iota
	right
	centre
)

// layout measures and breaks a text once and keeps it. width 0 = one line.
func (c *canvas) layout(f face, s string, width float64, align int) *layout {
	key := layoutKey{f, s, width, align}
	if l := c.layouts[key]; l != nil {
		return l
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
	var m struct {
		left, top, width, trailing, height, maxW, maxH float32
		bidi, lines                                    uint32
	}
	obj.Call(lMetrics, uintptr(unsafe.Pointer(&m)))
	l := &layout{obj, float64(m.trailing), float64(m.height)}
	c.layouts[key] = l
	return l
}

func (c *canvas) width(f face, s string) float64 { return c.layout(f, s, 0, left).w }

func (c *canvas) put(l *layout, x, y float64, k colour) {
	if l.obj != nil {
		c.target.Call(tDrawLayout, win.P(float32(x+c.dx), float32(y+c.dy)), uintptr(unsafe.Pointer(l.obj)), c.ink(k), 0)
	}
}

// text writes one line with the middle of its capitals at y; x is its left, right or centre.
func (c *canvas) text(f face, s string, x, y float64, k colour, align int) float64 {
	l := c.layout(f, s, 0, left)
	switch align {
	case right:
		x -= l.w
	case centre:
		x -= l.w / 2
	}
	c.put(l, x, y+f.size*(capital[f.family]/2-baseline), k)
	return l.w
}

// fit is text cut to a width, ending in "…".
func (c *canvas) fit(f face, s string, width float64) string {
	if c.width(f, s) <= width {
		return s
	}
	r := []rune(s)
	lo, hi := 0, len(r)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if c.width(f, string(r[:mid])+"…") <= width {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(r[:lo]) + "…"
}

// para writes text in several lines from y down and returns its height.
func (c *canvas) para(f face, s string, x, y, width float64, k colour, align int) float64 {
	l := c.layout(f, s, width, align)
	c.put(l, x, y, k)
	return l.h
}

func ease(t float64) float64 { t = max(0, min(1, t)); return 1 - math.Pow(1-t, 3) }

func mixf(a, b, t float64) float64 { return a + (b-a)*t }
