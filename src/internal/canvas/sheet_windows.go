package canvas

import (
	"errors"
	"image"
	"math"
	"renascido/internal/art"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	pLayered = user32.NewProc("UpdateLayeredWindow")
	pMemDC   = gdi32.NewProc("CreateCompatibleDC")
	pSection = gdi32.NewProc("CreateDIBSection")
	pSelect  = gdi32.NewProc("SelectObject")
	pDelete  = gdi32.NewProc("DeleteObject")
	pDropDC  = gdi32.NewProc("DeleteDC")
	pFlush   = gdi32.NewProc("GdiFlush")
)

// Who does the drawing of a Sheet. Software is the one to use over a game: it leaves the graphics card alone, and nothing
// has to come back from it to the memory, where Windows wants the picture of a layered window.
const (
	Software = 1
	Hardware = 2
)

// Sheet is a picture with real transparency, pixel by pixel, that Windows lays over the game: the content of a window
// with WS_EX_LAYERED.
type Sheet struct {
	*Canvas
	bmp, old uintptr
	bits     []byte
	w, h     int
}

// NewSheet makes a sheet; Paint gives it its size.
func NewSheet(kind uint32) (*Sheet, error) {
	c, err := New(0)
	if err != nil {
		return nil, err
	}
	c.dc, _, _ = pMemDC.Call(0)
	if c.dc == 0 {
		return nil, errors.New("no memory for the picture")
	}
	c.kind, c.clear = kind, Colour{}
	return &Sheet{Canvas: c}, nil
}

// Paint draws w x h units of the 1280x720 screen, at scale pixels per unit.
func (s *Sheet) Paint(w, h, scale float64, draw func()) error {
	if err := s.fit(int(math.Ceil(w*scale)), int(math.Ceil(h*scale))); err != nil {
		return err
	}
	s.Scale = scale
	s.size(s.w, s.h)
	s.Frame(draw)
	pFlush.Call()
	return s.Err
}

func (s *Sheet) fit(w, h int) error {
	if w == s.w && h == s.h {
		return nil
	}
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 {
		return errors.New("a sheet of an impossible size")
	}
	s.drop()
	hd := struct {
		size         uint32
		w, h         int32
		planes, bits uint16
		comp, img    uint32
		x, y         int32
		used, needed uint32
	}{size: 40, w: int32(w), h: int32(-h), planes: 1, bits: 32}
	var bits unsafe.Pointer
	s.bmp, _, _ = pSection.Call(s.dc, uintptr(unsafe.Pointer(&hd)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if s.bmp == 0 {
		return errors.New("no memory for the picture")
	}
	s.old, _, _ = pSelect.Call(s.dc, s.bmp)
	s.bits, s.w, s.h = unsafe.Slice((*byte)(bits), w*h*4), w, h
	return nil
}

func (s *Sheet) drop() {
	if s.bmp != 0 {
		pSelect.Call(s.dc, s.old)
		pDelete.Call(s.bmp)
	}
	s.bmp, s.bits, s.w, s.h = 0, nil, 0, 0
}

// Show gives the picture to the layered window hwnd, with its top left corner at x, y of the screen. alpha fades it all.
func (s *Sheet) Show(hwnd uintptr, x, y int, alpha float64) error {
	at, size, from := [2]int32{int32(x), int32(y)}, [2]int32{int32(s.w), int32(s.h)}, [2]int32{}
	blend := uint32(max(0, min(255, alpha*255+.5)))<<16 | 1<<24 // AC_SRC_OVER, the alpha, AC_SRC_ALPHA
	r, _, err := pLayered.Call(hwnd, 0, uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&size)), s.dc, uintptr(unsafe.Pointer(&from)), 0,
		uintptr(unsafe.Pointer(&blend)), 2)
	if r == 0 {
		return err
	}
	return nil
}

// Image is a copy of what is on the sheet.
func (s *Sheet) Image() *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, s.w, s.h)) // RGBA is also multiplied by its alpha
	for i := 0; i < len(s.bits); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = s.bits[i+2], s.bits[i+1], s.bits[i], s.bits[i+3]
	}
	return m
}

func (s *Sheet) Close() {
	s.Canvas.Close()
	s.drop()
	pDropDC.Call(s.dc)
}

// Drawing turns a picture into the bytes that Direct2D wants.
func Drawing(m image.Image) *Picture {
	b := m.Bounds()
	o := art.New(b.Dx(), b.Dy())
	for y := range b.Dy() {
		for x := range b.Dx() {
			r, g, bl, a := m.At(b.Min.X+x, b.Min.Y+y).RGBA()
			i := (y*b.Dx() + x) * 4
			o.Pix[i], o.Pix[i+1], o.Pix[i+2], o.Pix[i+3] = byte(bl>>8), byte(g>>8), byte(r>>8), byte(a>>8)
		}
	}
	return NewPicture(o)
}
