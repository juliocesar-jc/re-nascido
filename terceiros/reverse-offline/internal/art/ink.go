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

// Stroke is the ink behind the chosen item: a slab, as put down with a wide blade. It begins round, ends cut at a slant,
// and has faint specks where the paint is thin. worn is how much of them, from 0 to 1.
func Stroke(w, h int, c [3]float64, worn float64, seed int) *Bitmap {
	W, H := float64(w), float64(h)
	return paint(w, h, c, func(x, y float64) float64 {
		v := y / H
		rough := func(at, size float64, n int) float64 { return (noise(at/size, float64(n), seed) - .5) * H * .05 }
		top := H*.03 + rough(x, 9, 1) + rough(x, 60, 2)*1.6
		bottom := H*.97 + rough(x, 9, 3) + rough(x, 70, 4)*1.6
		left := H * .10 * (1 - v/.2)
		if v > .2 {
			left = H * .45 * math.Pow((v-.2)/.8, 1.8)
		}
		left += H*.03 + rough(y, 7, 5) + rough(y, 2, 6)
		right := W - H*(.04+.43*v) + rough(y, 7, 7)*1.5 + rough(y, 2, 8)
		a := step(top-1, top+1, y) * (1 - step(bottom-1, bottom+1, y)) * step(left-1.2, left+1.2, x) * (1 - step(right-1.2, right+1.2, x))
		thin := worn * step(.42, .65, x/W) * (.4 + .9*noise(x/60, y/22, seed+3))
		return a * (1 - .28*thin*step(.52, .8, .6*noise(x/2.6, y/1.9, seed+9)+.4*noise(x/9, y/3.2, seed+10)))
	})
}

// Rail is the worn vertical line at the side of the menu: two hairlines at the top, that fill with rubbed paint, and
// break up lower down.
func Rail(w, h int, seed int) *Bitmap {
	W, H := float64(w), float64(h)
	return paint(w, h, [3]float64{1, 1, 1}, func(x, y float64) float64 {
		v := y / H
		unit := H / 680
		wave := (noise(y/160, 0, seed) - .5) * unit
		l, r := W*.22+wave, W*.22+wave+6.4*unit
		hair := func(at, half, gaps float64, n int) float64 {
			on := step(gaps, gaps+.08, .6*noise(y/(16*unit), float64(n), seed)+.4*noise(y/(2.4*unit), float64(n)+3, seed))
			return on * (1 - step(half, half+.8, math.Abs(x-at)))
		}
		band := step(.15, .23, v) * (1 - step(.66, .80, v))
		low := step(.62, .78, v)
		a := math.Max(hair(l, (.35-.17*low)*unit, .24+.5*low, 1), hair(r, .5*unit, .16+.34*low, 2))
		in := step(l-(.6+1.2*noise(y/(4*unit), 9, seed))*unit, l, x) * (1 - step(r, r+(.6+1.6*noise(y/(5*unit), 10, seed))*unit, x))
		holes := .55*noise(x/(1.1*unit), y/(1.5*unit), seed+5) + .45*noise(x/(3*unit), y/(8*unit), seed+6)
		a = math.Max(a, in*band*step(.28+.16*v, .42+.2*v, holes))
		a *= 1 - .4*step(.76, .84, v) // faint at the bottom
		// loose specks beside it: some lower down, and a splash above the logo
		loose := .5 * step(.62, .72, v) * (1 - step(.93, .97, v)) * (1 - step(r+2*unit, r+9*unit, x)) * step(r, r+1, x)
		splash := (1 - step(5*unit, 17*unit, math.Abs(y-262*unit))) * step(r, r+2*unit, x) * (1 - step(r+22*unit, r+30*unit, x))
		s := noise(x/(1.3*unit), y/(1.3*unit), seed+7)
		a = math.Max(a, math.Max(step(.74, .84, s*(.55+loose))*step(.1, .2, loose), splash*step(.80, .88, s)))
		return a
	})
}

// Dashes is the broken horizontal line above the logo, with a drop of ink near its end.
func Dashes(w, h int, seed int) *Bitmap {
	W, H := float64(w), float64(h)
	mid := H * .45
	return paint(w, h, [3]float64{1, 1, 1}, func(x, y float64) float64 {
		a := 0.0
		for i, l := range []struct{ at, half, gaps, dim float64 }{{0, 1.1, .58, 1}, {-3.4, .7, .74, .8}, {3.2, .7, .70, .85}, {-7, .6, .84, .6}, {7.5, .6, .82, .7}} {
			tail := step(.93, .95, x/W) // almost nothing after the drop
			l.gaps, l.dim = l.gaps+.13*tail, l.dim*(1-.5*tail)
			on := step(l.gaps, l.gaps+.06, .7*noise(x/46, float64(i), seed)+.3*noise(x/6, float64(i)+9, seed))
			half := l.half * (.5 + .9*noise(x/12, float64(i)+20, seed))
			a = math.Max(a, l.dim*on*(1-step(half, half+.9, math.Abs(y-mid-l.at-(noise(x/80, float64(i)+30, seed)-.5)*2))))
		}
		// the drop
		dx, dy := x-W*.905, y-mid
		if math.Abs(dx) < H {
			angle := math.Atan2(dy, dx)
			radius := H * (.20 + .06*noise(angle*2+9, 1, seed+2) + .035*noise(angle*6+30, 2, seed+2))
			a = math.Max(a, 1-step(radius-.8, radius+.8, math.Hypot(dx, dy*1.05)))
			a = math.Max(a, 1-step(.5, 1.6, math.Abs(dx-1)+20*step(H*.42, H*.46, dy)+20*step(0, 1, -dy))) // it runs down
			tail := H * .10 * (1 + (dx+H*.18)/(H*.35))
			if dx < -H*.12 && dx > -H*.48 {
				a = math.Max(a, (1-step(tail-1, tail+.6, math.Abs(dy+dx*.32+H*.02)))*step(.3, .45, noise(dx/4, 3, seed)+.25))
			}
		}
		return a * step(0, W*.02, x)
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

// Focus is the light of the chosen row: it comes in from the frame and leaves the middle dark. scale is pixels for each unit.
func Focus(w, h int, scale float64) *Bitmap {
	W, H := float64(w), float64(h)
	return paint(w, h, [3]float64{1, 1, 1}, func(x, y float64) float64 {
		dx, dy := math.Min(x, W-x)/scale, math.Min(y, H-y)/scale
		tb := (36*math.Exp(-dy/9) + 100*math.Exp(-dy/1.1)) * (.8 + .4*noise(x/(80*scale), y/(1.4*scale), 21))
		lr := (55*math.Exp(-dx/8) + 70*math.Exp(-dx/1.1)) * (.85 + .3*noise(x/(60*scale), y/(1.2*scale), 22))
		return math.Min(.5, (10+math.Hypot(tb, lr))/255)
	})
}

// Rise is the light behind the chosen tab: even from side to side, and gone at the top. Line is the same light on the
// line below it.
func Rise(w, h int, line bool) *Bitmap {
	return paint(w, h, [3]float64{1, 1, 1}, func(x, y float64) float64 {
		u, v := x/float64(w), y/float64(h)
		side := step(0, .15, u) - step(.85, 1, u)
		if line {
			return .77 * side
		}
		return .173 * side * math.Pow(v, 1.15)
	})
}

// Section is the slanted label above a group of rows, with its thin outline. scale is pixels for each unit.
func Section(w, h int, scale float64) *Bitmap {
	W, H := float64(w), float64(h)
	b := New(w, h)
	for i := 0; i < w*h; i++ {
		x, y := float64(i%w)+.5, float64(i/w)+.5
		edge := W - (H-y)*.88 - 1
		in := 1 - step(edge-1, edge+1, x)
		v := y / H
		rim := math.Max(1-step(.5*scale, 1.1*scale, y), 1-step(.3*scale, 1.1*scale, math.Abs(x-edge)*.75))
		for k, c := range [][3]float64{{22, 31, 38}, {18, 27, 36}, {18, 26, 35}} {
			t := lerp(c[0], c[1], math.Min(1, v*2))
			if v > .5 {
				t = lerp(c[1], c[2], v*2-1)
			}
			b.Pix[i*4+k] = byte(math.Max(t, 34*rim) * in)
		}
		b.Pix[i*4+3] = byte(in * 255)
	}
	return b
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
