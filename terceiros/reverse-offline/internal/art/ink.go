package art

import "math"

func hash2(x, y, seed int) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + uint32(seed)*2246822519
	h = (h ^ h>>13) * 1274126177
	return float64(h^h>>16) / math.MaxUint32
}

func smooth(t float64) float64 { return t * t * (3 - 2*t) }

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

// noise is smooth random between 0 and 1, one bump per unit.
func noise(x, y float64, seed int) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	ix, iy, tx, ty := int(fx), int(fy), smooth(x-fx), smooth(y-fy)
	return lerp(lerp(hash2(ix, iy, seed), hash2(ix+1, iy, seed), tx), lerp(hash2(ix, iy+1, seed), hash2(ix+1, iy+1, seed), tx), ty)
}

func clamp(v float64) float64 { return max(0, min(1, v)) }

func step(lo, hi, v float64) float64 { return smooth(clamp((v - lo) / (hi - lo))) }

// paint fills a bitmap with one colour and the alpha f gives for each pixel.
func paint(w, h int, c [3]float64, f func(x, y float64) float64) *Bitmap {
	b := New(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := clamp(f(float64(x)+.5, float64(y)+.5))
			o := (y*w + x) * 4
			b.Pix[o], b.Pix[o+1], b.Pix[o+2], b.Pix[o+3] = byte(c[2]*a*255), byte(c[1]*a*255), byte(c[0]*a*255), byte(a*255)
		}
	}
	return b
}

// Stroke is one pass of a dry brush, from left to right: full in the middle, with bristle marks at both ends. dry is
// the part of the width that is frayed on each side.
func Stroke(w, h int, c [3]float64, dryL, dryR float64, seed int) *Bitmap {
	W, H := float64(w), float64(h)
	return paint(w, h, c, func(x, y float64) float64 {
		u, v := x/W, y/H
		// the outline is uneven, and leans a little at the ends
		top := .1 + .09*noise(u*9, 1, seed) + .05*noise(u*70, 2, seed)
		bottom := .9 - .09*noise(u*7, 3, seed) - .06*noise(u*60, 4, seed)
		a := step(top-.03, top+.03, v) * (1 - step(bottom-.03, bottom+.03, v))
		// each bristle starts and ends at its own place
		bristle := .65*noise(v*H/3.2, 5, seed) + .35*noise(v*H/1.3, 6, seed)
		left := dryL * bristle
		right := 1 - dryR*(.7*noise(v*H/3, 7, seed)+.3*noise(v*H/1.2, 8, seed)) - .03*v
		a *= step(left-.006, left+.006, u) * (1 - step(right-.006, right+.006, u))
		// paint runs out: long thin gaps, more of them near the ends
		edge := max(1-u/(dryL*2.2+.001), 1-(1-u)/(dryR*2.2+.001), 0)
		gap := noise(u*W/55, v*H/1.7, seed+9)
		a *= 1 - step(.93-.55*edge, .99-.5*edge, gap)
		return a
	})
}

// Scratch is a worn vertical line, as on old film: broken, uneven, with specks around it. Horizontal lays it down.
func Scratch(length, thick int, horizontal bool, seed int) *Bitmap {
	w, h := thick, length
	if horizontal {
		w, h = length, thick
	}
	T, L := float64(thick), float64(length)
	return paint(w, h, [3]float64{1, 1, 1}, func(x, y float64) float64 {
		s, d := y, x // along, across
		if horizontal {
			s, d = x, y
		}
		mid := T/2 + (noise(s/90, 0, seed)-.5)*T*.12
		half := T * (.05 + .11*noise(s/40, 1, seed)*noise(s/9, 2, seed))
		a := 1 - step(half*.6, half+.8, math.Abs(d-mid))
		a *= step(.22, .42, noise(s/26, 3, seed)+.35*noise(s/4, 4, seed))
		a *= .55 + .45*noise(s/2.2, d/1.4, seed+5)
		second := mid + T*.16 // a thinner one beside it
		a = max(a, .8*(1-step(.2, 1, math.Abs(d-second)))*step(.55, .7, noise(s/55, 6, seed)))
		speck := noise(s/2.1, d/2.1, seed+7) * (1 - math.Abs(d-T/2)/(T/2))
		a = max(a, step(.8, .88, speck))
		return a * step(0, L*.05, s) * (1 - step(L*.93, L, s))
	})
}

// Ramp fades from opaque to nothing, left to right, or top to bottom.
func Ramp(vertical bool) *Bitmap {
	w, h := 256, 1
	if vertical {
		w, h = 1, 256
	}
	return paint(w, h, [3]float64{}, func(x, y float64) float64 {
		t := (x - .5) / 255
		if vertical {
			t = (y - .5) / 255
		}
		return 1 - smooth(clamp(t))
	})
}

// Glow is a soft white spot.
func Glow(n int) *Bitmap {
	return paint(n, n, [3]float64{1, 1, 1}, func(x, y float64) float64 {
		r := math.Hypot(x/float64(n)*2-1, y/float64(n)*2-1)
		return math.Pow(clamp(1-r), 2)
	})
}

// Focus is the light of the chosen row: bright at both ends and along the bottom, dark in the middle.
func Focus(w, h int) *Bitmap {
	return paint(w, h, [3]float64{1, 1, 1}, func(x, y float64) float64 {
		u, v := math.Abs(x/float64(w)*2-1), y/float64(h)
		return .07 + .30*math.Pow(u, 5) + .10*math.Pow(v, 3)
	})
}

// Section is the slanted label above a group of rows.
func Section(w, h int) *Bitmap {
	W, H := float64(w), float64(h)
	return paint(w, h, [3]float64{.62, .64, .68}, func(x, y float64) float64 {
		edge := W - H*.95 + y*.95
		return (.42 - .22*x/W) * (1 - step(edge-1, edge+1, x))
	})
}

// Grain is film grain, to be tiled.
func Grain(n int) *Bitmap {
	b := New(n, n)
	for i := 0; i < n*n; i++ {
		v := hash2(i%n, i/n, 77)
		a := byte(v * v * 60)
		if hash2(i, 3, 5) > .5 {
			b.Pix[i*4], b.Pix[i*4+1], b.Pix[i*4+2] = a, a, a
		}
		b.Pix[i*4+3] = a
	}
	return b
}
