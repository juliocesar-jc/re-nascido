package setup

import (
	"encoding/binary"
	"math"
)

// The two kinds of compressed picture the game uses in the screens we stamp: BC1 (loading screens) and BC7 (the title
// logo and the result screens). Pictures here are RGBA, one byte each, and a block is 4x4 pixels.
//
// The encoders give, bit for bit, what the script that built the look until 1.0.0-rc7 gave (mod-visual/fonte/bc.js),
// so the arithmetic follows it step by step: same order of the sums, same rounding.

// round is JavaScript's Math.round: halves go up.
func round(x float64) float64 { return math.Floor(x + 0.5) }

// hypot is the length of v, worked out the way JavaScript's Math.hypot does it.
func hypot(v []float64) float64 {
	top := 0.0
	for _, x := range v {
		top = math.Max(top, math.Abs(x))
	}
	if top == 0 {
		return 0
	}
	sum, lost := 0.0, 0.0
	for _, x := range v {
		n := math.Abs(x) / top
		part := float64(n*n) - lost
		next := sum + part
		lost = float64(next-sum) - part
		sum = next
	}
	return math.Sqrt(sum) * top
}

// spread finds, for the first n channels of a block, the mean colour, the direction the colours vary most along, and
// how far they go each way.
func spread(b *[64]byte, n int) (mean, dir [4]float64, lo, hi float64) {
	for i := 0; i < 16; i++ {
		for c := 0; c < n; c++ {
			mean[c] += float64(b[i*4+c]) / 16
		}
	}
	var cov [4][4]float64
	for i := 0; i < 16; i++ {
		for r := 0; r < n; r++ {
			for c := 0; c < n; c++ {
				cov[r][c] += float64((float64(b[i*4+r]) - mean[r]) * (float64(b[i*4+c]) - mean[c]))
			}
		}
	}
	dir = [4]float64{1, .9, .8, 1.1}
	for k := 0; k < 12; k++ {
		var next [4]float64
		for r := 0; r < n; r++ {
			for c := 0; c < n; c++ {
				next[r] += float64(cov[r][c] * dir[c])
			}
		}
		l := hypot(next[:n])
		if l < 1e-9 {
			break
		}
		for c := 0; c < n; c++ {
			dir[c] = next[c] / l
		}
	}
	l := hypot(dir[:n])
	for c := 0; c < n; c++ {
		dir[c] /= l
	}
	lo, hi = 1e9, -1e9
	for i := 0; i < 16; i++ {
		t := 0.0
		for c := 0; c < n; c++ {
			t += float64((float64(b[i*4+c]) - mean[c]) * dir[c])
		}
		lo, hi = math.Min(lo, t), math.Max(hi, t)
	}
	return mean, dir, lo, hi
}

// along is the colour at distance t from the mean, along the direction.
func along(mean, dir [4]float64, t float64, n int) (e [4]float64) {
	for c := 0; c < n; c++ {
		e[c] = mean[c] + float64(dir[c]*t)
	}
	return e
}

// refit gives the two ends that suit best the levels each pixel got (least squares). ok = there is such a pair.
func refit(b *[64]byte, n int, weight func(pixel int) float64) (e0, e1 [4]float64, ok bool) {
	var aa, ab, bb float64
	var x, y [4]float64
	for i := 0; i < 16; i++ {
		w := weight(i)
		u := 1 - w
		aa += float64(u * u)
		ab += float64(u * w)
		bb += float64(w * w)
		for c := 0; c < n; c++ {
			x[c] += float64(u * float64(b[i*4+c]))
			y[c] += float64(w * float64(b[i*4+c]))
		}
	}
	d := float64(aa*bb) - float64(ab*ab)
	if math.Abs(d) < 1e-9 {
		return e0, e1, false
	}
	for c := 0; c < n; c++ {
		e0[c] = (float64(x[c]*bb) - float64(y[c]*ab)) / d
		e1[c] = (float64(y[c]*aa) - float64(x[c]*ab)) / d
	}
	return e0, e1, true
}

// ---- BC7, mode 6: two RGBA ends (7 bits and one more) and 16 levels between them ----

var bc7Weights4 = [16]int{0, 4, 9, 13, 17, 21, 26, 30, 34, 38, 43, 47, 51, 55, 60, 64}

type end7 struct {
	q    [4]int // the 7 bits of each channel
	p    int    // the bit they share
	full [4]int // what the game reads: q*2+p
}

func quant7(e [4]float64) (best end7) {
	bestErr := 0.0
	for p := 0; p < 2; p++ {
		cand, err := end7{p: p}, 0.0
		for c, v := range e {
			q := math.Max(0, math.Min(127, round((v-float64(p))/2)))
			cand.q[c], cand.full[c] = int(q), int(q)*2+p
			d := float64(cand.full[c]) - v
			err += float64(d * d)
		}
		if p == 0 || err < bestErr {
			best, bestErr = cand, err
		}
	}
	return best
}

type fit7 struct {
	a, b end7
	ix   [16]int
	err  int
}

func fitBC7(b *[64]byte, e0, e1 [4]float64) fit7 {
	f := fit7{a: quant7(e0), b: quant7(e1)}
	var pal [16][4]int
	for j, w := range bc7Weights4 {
		for c := 0; c < 4; c++ {
			pal[j][c] = ((64-w)*f.a.full[c] + w*f.b.full[c] + 32) >> 6
		}
	}
	for i := 0; i < 16; i++ {
		least := math.MaxInt
		for j := range pal {
			d := 0
			for c := 0; c < 4; c++ {
				v := pal[j][c] - int(b[i*4+c])
				d += v * v
			}
			if d < least {
				least, f.ix[i] = d, j
			}
		}
		f.err += least
	}
	return f
}

// encodeBC7 compresses one block.
func encodeBC7(b *[64]byte) (out [16]byte) {
	mean, dir, lo, hi := spread(b, 4)
	best := fitBC7(b, along(mean, dir, lo, 4), along(mean, dir, hi, 4))
	for it := 0; it < 4; it++ {
		e0, e1, ok := refit(b, 4, func(i int) float64 { return float64(bc7Weights4[best.ix[i]]) / 64 })
		if !ok {
			break
		}
		for c := 0; c < 4; c++ {
			e0[c], e1[c] = math.Max(0, math.Min(255, e0[c])), math.Max(0, math.Min(255, e1[c]))
		}
		next := fitBC7(b, e0, e1)
		if next.err >= best.err {
			break
		}
		best = next
	}
	if best.ix[0] > 7 { // the first pixel's level has one bit less: swap the ends so it fits
		best.a, best.b = best.b, best.a
		for i := range best.ix {
			best.ix[i] = 15 - best.ix[i]
		}
	}
	var bits [2]uint64
	at := 0
	put := func(v, n int) {
		bits[at/64] |= uint64(v) << (at % 64)
		if at%64+n > 64 {
			bits[1] |= uint64(v) >> (64 - at%64)
		}
		at += n
	}
	put(64, 7)
	for c := 0; c < 4; c++ {
		put(best.a.q[c], 7)
		put(best.b.q[c], 7)
	}
	put(best.a.p, 1)
	put(best.b.p, 1)
	for i, x := range best.ix {
		if i == 0 {
			put(x, 3)
		} else {
			put(x, 4)
		}
	}
	binary.LittleEndian.PutUint64(out[:], bits[0])
	binary.LittleEndian.PutUint64(out[8:], bits[1])
	return out
}

// ---- BC7, reading: every mode, since the game's own pictures use them all ----

var (
	bc7Subsets   = [8]int{3, 2, 3, 2, 1, 1, 1, 2}
	bc7PartBits  = [8]int{4, 6, 6, 6, 0, 0, 0, 6}
	bc7TurnBits  = [8]int{0, 0, 0, 0, 2, 2, 0, 0}
	bc7PickBits  = [8]int{0, 0, 0, 0, 1, 0, 0, 0}
	bc7ColorBits = [8]int{4, 6, 5, 7, 5, 7, 7, 5}
	bc7AlphaBits = [8]int{0, 0, 0, 0, 6, 8, 7, 5}
	bc7EndBit    = [8]bool{true, false, false, true, false, false, true, true} // one more bit for each end
	bc7PairBit   = [8]bool{false, true, false, false, false, false, false, false}
	bc7LevelBits = [8]int{3, 3, 2, 2, 2, 2, 4, 2}
	bc7MoreBits  = [8]int{0, 0, 0, 0, 3, 2, 0, 0} // the second set of levels of modes 4 and 5

	bc7Weights2 = []int{0, 21, 43, 64}
	bc7Weights3 = []int{0, 9, 18, 27, 37, 46, 55, 64}

	// Which of two groups each pixel is in (one bit a pixel, the first pixel in the lowest bit), for each shape.
	bc7Shapes2 = [64]uint16{
		0xcccc, 0x8888, 0xeeee, 0xecc8, 0xc880, 0xfeec, 0xfec8, 0xec80,
		0xc800, 0xffec, 0xfe80, 0xe800, 0xffe8, 0xff00, 0xfff0, 0xf000,
		0xf710, 0x008e, 0x7100, 0x08ce, 0x008c, 0x7310, 0x3100, 0x8cce,
		0x088c, 0x3110, 0x6666, 0x366c, 0x17e8, 0x0ff0, 0x718e, 0x399c,
		0xaaaa, 0xf0f0, 0x5a5a, 0x33cc, 0x3c3c, 0x55aa, 0x9696, 0xa55a,
		0x73ce, 0x13c8, 0x324c, 0x3bdc, 0x6996, 0xc33c, 0x9966, 0x0660,
		0x0272, 0x04e4, 0x4e40, 0x2720, 0xc936, 0x936c, 0x39c6, 0x639c,
		0x9336, 0x9cc6, 0x817e, 0xe718, 0xccf0, 0x0fcc, 0x7744, 0xee22,
	}
	// The same for three groups, two bits a pixel.
	bc7Shapes3 = [64]uint32{
		0xaa685050, 0x6a5a5040, 0x5a5a4200, 0x5450a0a8, 0xa5a50000, 0xa0a05050, 0x5555a0a0, 0x5a5a5050,
		0xaa550000, 0xaa555500, 0xaaaa5500, 0x90909090, 0x94949494, 0xa4a4a4a4, 0xa9a59450, 0x2a0a4250,
		0xa5945040, 0x0a425054, 0xa5a5a500, 0x55a0a0a0, 0xa8a85454, 0x6a6a4040, 0xa4a45000, 0x1a1a0500,
		0x0050a4a4, 0xaaa59090, 0x14696914, 0x69691400, 0xa08585a0, 0xaa821414, 0x50a4a450, 0x6a5a0200,
		0xa9a58000, 0x5090a0a8, 0xa8a09050, 0x24242424, 0x00aa5500, 0x24924924, 0x24499224, 0x50a50a50,
		0x500aa550, 0xaaaa4444, 0x66660000, 0xa5a0a5a0, 0x50a050a0, 0x69286928, 0x44aaaa44, 0x66666600,
		0xaa444444, 0x54a854a8, 0x95809580, 0x96969600, 0xa85454a8, 0x80959580, 0xaa141414, 0x96960000,
		0xaaaa1414, 0xa05050a0, 0xa0a5a5a0, 0x96000000, 0x40804080, 0xa9a8a9a8, 0xaaaaaa44, 0x2a4a5254,
	}
	// The pixel of each group whose level has one bit less. The first group's is always pixel 0.
	bc7Anchor2 = [64]int{
		15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15,
		15, 2, 8, 2, 2, 8, 8, 15, 2, 8, 2, 2, 8, 8, 2, 2,
		15, 15, 6, 8, 2, 8, 15, 15, 2, 8, 2, 2, 2, 15, 15, 6,
		6, 2, 6, 8, 15, 15, 2, 2, 15, 15, 15, 15, 15, 2, 2, 15,
	}
	bc7Anchor3a = [64]int{
		3, 3, 15, 15, 8, 3, 15, 15, 8, 8, 6, 6, 6, 5, 3, 3,
		3, 3, 8, 15, 3, 3, 6, 10, 5, 8, 8, 6, 8, 5, 15, 15,
		8, 15, 3, 5, 6, 10, 8, 15, 15, 3, 15, 5, 15, 15, 15, 15,
		3, 15, 5, 5, 5, 8, 5, 10, 5, 10, 8, 13, 15, 12, 3, 3,
	}
	bc7Anchor3b = [64]int{
		15, 8, 8, 3, 15, 15, 3, 8, 15, 15, 15, 15, 15, 15, 15, 8,
		15, 8, 15, 3, 15, 8, 15, 8, 3, 15, 6, 10, 15, 15, 10, 8,
		15, 3, 15, 10, 10, 8, 9, 10, 6, 15, 8, 15, 3, 6, 6, 8,
		15, 3, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 3, 15, 15, 8,
	}
)

func bc7Levels(bits int) []int {
	switch bits {
	case 2:
		return bc7Weights2
	case 3:
		return bc7Weights3
	}
	return bc7Weights4[:]
}

// decodeBC7Block gives the 16 pixels of one block.
func decodeBC7Block(in []byte) (out [64]byte) {
	bits := [2]uint64{binary.LittleEndian.Uint64(in), binary.LittleEndian.Uint64(in[8:])}
	at := 0
	get := func(n int) int {
		if n == 0 {
			return 0
		}
		v := bits[at/64] >> (at % 64)
		if at%64+n > 64 {
			v |= bits[1] << (64 - at%64)
		}
		at += n
		return int(v & (1<<n - 1))
	}
	mode := 0
	for mode < 8 && get(1) == 0 {
		mode++
	}
	if mode == 8 {
		return out // not a block: the game shows nothing
	}
	groups := bc7Subsets[mode]
	shape, turn, pick := get(bc7PartBits[mode]), get(bc7TurnBits[mode]), get(bc7PickBits[mode])
	var ends [6][4]int
	colorBits, alphaBits := bc7ColorBits[mode], bc7AlphaBits[mode]
	for c := 0; c < 3; c++ {
		for e := 0; e < groups*2; e++ {
			ends[e][c] = get(colorBits)
		}
	}
	for e := 0; e < groups*2 && alphaBits > 0; e++ {
		ends[e][3] = get(alphaBits)
	}
	if bc7EndBit[mode] || bc7PairBit[mode] {
		for e := 0; e < groups*2; e++ {
			var p int
			if bc7EndBit[mode] || e%2 == 0 {
				p = get(1)
			} else {
				p = ends[e-1][0] & 1 // the pair shares it
			}
			for c := 0; c < 4; c++ {
				ends[e][c] = ends[e][c]<<1 | p
			}
		}
		colorBits++
		if alphaBits > 0 {
			alphaBits++
		}
	}
	for e := 0; e < groups*2; e++ {
		for c := 0; c < 3; c++ {
			v := ends[e][c] << (8 - colorBits)
			ends[e][c] = v | v>>colorBits
		}
		if alphaBits > 0 {
			v := ends[e][3] << (8 - alphaBits)
			ends[e][3] = v | v>>alphaBits
		} else {
			ends[e][3] = 255
		}
	}
	var group, anchor [16]int
	anchors := [3]int{0, 0, 0}
	switch groups {
	case 2:
		anchors[1] = bc7Anchor2[shape]
	case 3:
		anchors[1], anchors[2] = bc7Anchor3a[shape], bc7Anchor3b[shape]
	}
	for i := 0; i < 16; i++ {
		switch groups {
		case 2:
			group[i] = int(bc7Shapes2[shape]>>i) & 1
		case 3:
			group[i] = int(bc7Shapes3[shape]>>(2*i)) & 3
		}
		if anchors[group[i]] == i {
			anchor[i] = 1
		}
	}
	var first, second [16]int
	for i := 0; i < 16; i++ {
		first[i] = get(bc7LevelBits[mode] - anchor[i])
	}
	more := bc7MoreBits[mode]
	for i := 0; i < 16 && more > 0; i++ {
		if i == 0 {
			second[i] = get(more - 1)
		} else {
			second[i] = get(more)
		}
	}
	colorLevels, alphaLevels := bc7Levels(bc7LevelBits[mode]), bc7Levels(bc7LevelBits[mode])
	colorIx, alphaIx := &first, &first
	if more > 0 {
		alphaLevels, alphaIx = bc7Levels(more), &second
		if pick == 1 {
			colorLevels, alphaLevels, colorIx, alphaIx = alphaLevels, colorLevels, alphaIx, colorIx
		}
	}
	for i := 0; i < 16; i++ {
		a, b := ends[group[i]*2], ends[group[i]*2+1]
		var px [4]int
		for c := 0; c < 3; c++ {
			w := colorLevels[colorIx[i]]
			px[c] = ((64-w)*a[c] + w*b[c] + 32) >> 6
		}
		w := alphaLevels[alphaIx[i]]
		px[3] = ((64-w)*a[3] + w*b[3] + 32) >> 6
		if turn > 0 {
			px[3], px[turn-1] = px[turn-1], px[3]
		}
		for c := 0; c < 4; c++ {
			out[i*4+c] = byte(px[c])
		}
	}
	return out
}

// decodeBC7 gives the pixels of a w x h picture whose rows of blocks are pitch bytes apart.
func decodeBC7(data []byte, w, h, pitch int) []byte {
	px := make([]byte, w*h*4)
	for by := 0; by*4 < h; by++ {
		for bx := 0; bx*4 < w; bx++ {
			block := decodeBC7Block(data[by*pitch+bx*16:])
			for i := 0; i < 16; i++ {
				if x, y := bx*4+i&3, by*4+i>>2; x < w && y < h {
					copy(px[(y*w+x)*4:], block[i*4:i*4+4])
				}
			}
		}
	}
	return px
}

// ---- BC1, always with four colours ----

func to565(c [4]float64) uint16 {
	r := math.Max(0, math.Min(31, round(c[0]*31/255)))
	g := math.Max(0, math.Min(63, round(c[1]*63/255)))
	b := math.Max(0, math.Min(31, round(c[2]*31/255)))
	return uint16(r)<<11 | uint16(g)<<5 | uint16(b)
}

// paletteBC1 is the four colours of a block.
func paletteBC1(c0, c1 uint16) (p [4][3]float64) {
	from := func(v uint16) [3]float64 {
		r, g, b := int(v>>11), int(v>>5&63), int(v&31)
		return [3]float64{float64(r<<3 | r>>2), float64(g<<2 | g>>4), float64(b<<3 | b>>2)}
	}
	p[0], p[1] = from(c0), from(c1)
	for c := 0; c < 3; c++ {
		if c0 > c1 {
			p[2][c], p[3][c] = (2*p[0][c]+p[1][c])/3, (p[0][c]+2*p[1][c])/3
		} else {
			p[2][c] = (p[0][c] + p[1][c]) / 2
		}
	}
	return p
}

type fit1 struct {
	c0, c1 uint16
	ix     [16]int
	err    float64
}

func fitBC1(b *[64]byte, e0, e1 [4]float64) fit1 {
	f := fit1{c0: to565(e0), c1: to565(e1)}
	if f.c0 < f.c1 {
		f.c0, f.c1 = f.c1, f.c0
	}
	pal, n := paletteBC1(f.c0, f.c1), 4
	if f.c0 == f.c1 {
		n = 1
	}
	for i := 0; i < 16; i++ {
		least := 1e18
		for j := 0; j < n; j++ {
			d := 0.0
			for c := 0; c < 3; c++ {
				v := pal[j][c] - float64(b[i*4+c])
				d += float64(v * v)
			}
			if d < least {
				least, f.ix[i] = d, j
			}
		}
		f.err += least
	}
	return f
}

var bc1Weights = [4]float64{0, 1, 1.0 / 3, 2.0 / 3}

// encodeBC1 compresses one block. The alpha is not kept.
func encodeBC1(b *[64]byte) (out [8]byte) {
	mean, dir, lo, hi := spread(b, 3)
	best := fitBC1(b, along(mean, dir, hi, 3), along(mean, dir, lo, 3))
	for it := 0; it < 4; it++ {
		e0, e1, ok := refit(b, 3, func(i int) float64 { return bc1Weights[best.ix[i]] })
		if !ok {
			break
		}
		next := fitBC1(b, e0, e1)
		if next.err >= best.err {
			break
		}
		best = next
	}
	binary.LittleEndian.PutUint16(out[:], best.c0)
	binary.LittleEndian.PutUint16(out[2:], best.c1)
	var n uint32
	for i, x := range best.ix {
		n |= uint32(x) << (2 * i)
	}
	binary.LittleEndian.PutUint32(out[4:], n)
	return out
}

// decodeBC1 gives the pixels of a w x h picture.
func decodeBC1(data []byte, w, h int) []byte {
	px := make([]byte, w*h*4)
	k := 0
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += 4 {
			le := binary.LittleEndian
			pal, n := paletteBC1(le.Uint16(data[k:]), le.Uint16(data[k+2:])), le.Uint32(data[k+4:])
			k += 8
			for i := 0; i < 16; i++ {
				q := pal[n>>(2*i)&3]
				if X, Y := x+i&3, y+i>>2; X < w && Y < h {
					at := (Y*w + X) * 4
					px[at], px[at+1], px[at+2], px[at+3] = byte(round(q[0])), byte(round(q[1])), byte(round(q[2])), 255
				}
			}
		}
	}
	return px
}
