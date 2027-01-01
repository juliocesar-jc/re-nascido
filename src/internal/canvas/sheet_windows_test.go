package canvas

import (
	"runtime"
	"testing"
)

// The transparency is real, pixel by pixel, and the colours come already multiplied by it, as Windows wants them.
func TestSheet(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s, err := NewSheet(Software)
	if err != nil {
		t.Skip(err)
	}
	defer s.Close()
	for _, scale := range []float64{1, 1.5} { // the second time it changes size
		if err := s.Paint(40, 20, scale, func() {
			s.Fill(Box(0, 0, 20, 20), Colour{1, 0, 0, .5})
			s.Text(s.Sans(12, false), "Á", 30, 10, Grey(1), Centre)
		}); err != nil {
			t.Fatal(err)
		}
		m := s.Image()
		if w, h := m.Rect.Dx(), m.Rect.Dy(); w != int(40*scale) || h != int(20*scale) {
			t.Fatal(w, h)
		}
		if c := m.RGBAAt(5, 5); c.A < 126 || c.A > 129 || c.R != c.A || c.G != 0 {
			t.Fatal("half red:", c)
		}
		if c := m.RGBAAt(m.Rect.Dx()-1, 0); c.A != 0 {
			t.Fatal("nothing was drawn here:", c)
		}
		seen := false
		for x := int(21 * scale); x < m.Rect.Dx(); x++ {
			for y := range m.Rect.Dy() {
				seen = seen || m.RGBAAt(x, y).A > 100
			}
		}
		if !seen {
			t.Fatal("no letter")
		}
	}
}
