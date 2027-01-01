package canvas

import "testing"

// The letters come from inside the program, and hold every letter of the three languages.
func TestFonts(t *testing.T) {
	c, err := New(0)
	if err != nil {
		t.Skip(err)
	}
	defer c.Close()
	if c.own == nil {
		t.Fatal("the fonts were not loaded")
	}
	for _, f := range []string{menuFont, titleFont, bodyFont, wornFont} {
		if !c.has(f) {
			t.Error("missing", f)
		}
		if capital[f] == 0 {
			t.Error("no height for", f)
		}
		if w := c.Width(Face{family: f, weight: 400, stretch: 5, size: 20}, "Opções ÁÉÍÓÚ ñ ¿¡"); w < 80 || w > 400 {
			t.Error(f, "is", w, "wide")
		}
	}
}
