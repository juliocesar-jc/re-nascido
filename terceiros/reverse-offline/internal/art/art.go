// Package art makes the pictures of the launcher: the backgrounds, read from the player's own copy of the game (the
// project ships none of its files), and the ink strokes and scratches of the menu, drawn here.
package art

import (
	"encoding/binary"
	"errors"
	"path/filepath"

	"reverse-offline/internal/pak"
)

// Bitmap is BGRA, colours already multiplied by the alpha.
type Bitmap struct {
	W, H int
	Pix  []byte
}

func New(w, h int) *Bitmap { return &Bitmap{w, h, make([]byte, w*h*4)} }

// Half is the same picture at half the size.
func (b *Bitmap) Half() *Bitmap {
	o := New(b.W/2, b.H/2)
	for y := 0; y < o.H; y++ {
		for x := 0; x < o.W; x++ {
			i, j := (y*2*b.W+x*2)*4, (y*2*b.W+x*2+b.W)*4
			for c := 0; c < 4; c++ {
				o.Pix[(y*o.W+x)*4+c] = byte((int(b.Pix[i+c]) + int(b.Pix[i+4+c]) + int(b.Pix[j+c]) + int(b.Pix[j+4+c])) / 4)
			}
		}
	}
	return o
}

// Scenes of the game used as backgrounds.
const (
	Precinct = "precinct" // Raccoon City police station
	Baker    = "baker"
	Village  = "village"
	Street   = "street"
	Heroes   = "heroes"
	Tyrant   = "tyrant"
	Partners = "partners"
	Squad    = "squad"
	Fight    = "fight"
	Hall     = "hall"
	Dinner   = "dinner"
	Fire     = "fire"
)

const loading = "natives/stm/UI/GUI/LoadingScreenUI/Texture/T_Loading_"

var names = map[string]string{Precinct: loading + "RPD.tex.31", Baker: loading + "BakerHouse.tex.31",
	Village: loading + "Village.tex.31", Street: loading + "Tutorial.tex.31"}

// Files whose names inside the archive are not known, by the hashes of the name.
var ids = map[string]uint64{Heroes: 0x4be5a493af1efae5, Tyrant: 0xe116ac4dcdd6ed1a, Partners: 0xef14ff43760d29fb,
	Squad: 0x6c7de7e77c6c3e03, Fight: 0xc4105ab97618dd2e, Hall: 0x6f96d2387337bbd5, Dinner: 0x00da59b8d46dd786,
	Fire: 0xd9f1c539a762cf3f}

// Scene reads one background from the game in dir. keep is how much of its colour stays (0 = grey, 1 = all).
func Scene(dir, name string, keep float64) (*Bitmap, error) {
	p, err := pak.Open(filepath.Join(dir, "re_chunk_000.pak"))
	if err != nil {
		return nil, err
	}
	defer p.Close()
	var e pak.Entry
	ok := false
	if n := names[name]; n != "" {
		e, ok = p.Find(n)
	} else if id := ids[name]; id != 0 {
		e, ok = p.ByID(id)
	}
	if !ok || e.Size > 16<<20 || e.CSize > 16<<20 {
		return nil, errors.New("not in this copy of the game: " + name)
	}
	raw, err := p.Read(e, 0)
	if err != nil {
		return nil, err
	}
	return texture(raw, keep)
}

// texture decodes the game's .tex when it is a plain BC1 picture, which all the scenes are.
func texture(b []byte, keep float64) (*Bitmap, error) {
	bad := errors.New("unknown picture format")
	if len(b) < 56 || string(b[:4]) != "TEX\x00" {
		return nil, bad
	}
	le := binary.LittleEndian
	w, h, format := int(le.Uint16(b[8:])), int(le.Uint16(b[10:])), le.Uint32(b[16:])
	off, pitch := le.Uint64(b[40:]), int(le.Uint32(b[48:]))
	if (format != 71 && format != 72) || w == 0 || h == 0 || w > 4096 || h > 4096 || pitch < (w+3)/4*8 ||
		off > uint64(len(b)) || len(b)-int(off) < (h+3)/4*pitch {
		return nil, bad
	}
	b = b[off:]
	out := New(w, h)
	k := int(keep * 256)
	for by := 0; by < (h+3)/4; by++ {
		for bx := 0; bx < (w+3)/4; bx++ {
			block := b[by*pitch+bx*8:]
			pal := palette(le.Uint16(block), le.Uint16(block[2:]))
			for i := range pal {
				grey := (pal[i][0]*29 + pal[i][1]*150 + pal[i][2]*77) >> 8
				for c := range pal[i] {
					pal[i][c] = grey + (pal[i][c]-grey)*k>>8
				}
			}
			ix := le.Uint32(block[4:])
			for i := 0; i < 16; i, ix = i+1, ix>>2 {
				x, y := bx*4+i&3, by*4+i>>2
				if x >= w || y >= h {
					continue
				}
				c, o := pal[ix&3], (y*w+x)*4
				out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = byte(c[0]), byte(c[1]), byte(c[2]), 255
			}
		}
	}
	out.fillHoles()
	return out, nil
}

// fillHoles gives the pixels that came out fully black the average of the lit ones around them. In the dark parts of
// the scenes the compression leaves them scattered, and they show as specks.
func (b *Bitmap) fillHoles() {
	src := append([]byte(nil), b.Pix...)
	black := func(i int) bool { return src[i]|src[i+1]|src[i+2] == 0 }
	for y := 1; y < b.H-1; y++ {
		for x := 1; x < b.W-1; x++ {
			i := (y*b.W + x) * 4
			if !black(i) {
				continue
			}
			var sum [3]int
			n := 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if j := i + (dy*b.W+dx)*4; !black(j) {
						sum[0], sum[1], sum[2], n = sum[0]+int(src[j]), sum[1]+int(src[j+1]), sum[2]+int(src[j+2]), n+1
					}
				}
			}
			if n > 0 {
				b.Pix[i], b.Pix[i+1], b.Pix[i+2] = byte(sum[0]/n), byte(sum[1]/n), byte(sum[2]/n)
			}
		}
	}
}

// palette is the four colours (blue, green, red) of a BC1 block.
func palette(c0, c1 uint16) (p [4][3]int) {
	for i, v := range []uint16{c0, c1} {
		r, g, b := int(v>>11), int(v>>5&63), int(v&31)
		p[i] = [3]int{b<<3 | b>>2, g<<2 | g>>4, r<<3 | r>>2}
	}
	for c := 0; c < 3; c++ {
		if c0 > c1 {
			p[2][c], p[3][c] = (2*p[0][c]+p[1][c])/3, (p[0][c]+2*p[1][c])/3
		} else {
			p[2][c] = (p[0][c] + p[1][c]) / 2
			p[3][c] = min(p[0][c], p[1][c]) // it is a hole there: here it would be a black speck
		}
	}
	return p
}
