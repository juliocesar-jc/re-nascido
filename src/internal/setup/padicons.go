package setup

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"

	"renascido/internal/art"
	"renascido/internal/pak"
)

// The buttons of a controller of PlayStation. The game keeps the drawings of the buttons in one picture for each kind of
// controller, all laid out alike, and the PC version came only with that of the Xbox. Its table still has the places of
// those of PlayStation, but it shows nothing from a second picture, even with one there. So ours go in the same one:
// the player's own picture twice as tall, the top half as it came and the bottom half with our drawings where a button
// is another. The list of places (.uvs) then says where each half is. Nothing else in the game uses either file. The
// launcher tells the game which buttons to ask for, with a controller of PlayStation in hand (internal/keeper/pad.go).

const (
	iconsPak  = "re_chunk_000.pak.patch_002.pak"
	iconsSide = 1040 // the picture: 13 places each way, of 80
	iconSize  = 80
)

var (
	iconsPicture = pak.ID("natives/stm/UI/IconFont/Texture/T_IconFont_XB.tex.31")
	iconsPlaces  = pak.ID("natives/stm/UI/IconFont/Texture/T_IconFont_UVS.uvs.7")
)

// They have an archive of its own, after the one of the look: launchers from before it would take a file they do
// not know in theirs for the mod of someone else.

// HasPadIcons says whether the game in this folder has the drawings. Without them the buttons would be blank.
func HasPadIcons(game string) bool {
	// The archives are numbered, and nothing says the game looks for the second without the first.
	return exists(filepath.Join(game, visualPak)) && iconsIn(game) != nil
}

// iconsIn are our two files in the folder; nil without them, or when the archive is not ours.
func iconsIn(game string) []file {
	p, err := pak.Open(filepath.Join(game, iconsPak))
	if err != nil {
		return nil
	}
	defer p.Close()
	if len(p.Entries) != 2 {
		return nil
	}
	var files []file
	for _, id := range []uint64{iconsPicture, iconsPlaces} {
		e, ok := p.ByID(id)
		if !ok {
			return nil
		}
		b, err := p.Read(e, 0)
		if err != nil {
			return nil
		}
		files = append(files, file{id, b})
	}
	return files
}

// putPadIcons leaves the drawings in the folder. A game they cannot be made from goes on with the buttons of the Xbox.
func putPadIcons(game string) error {
	path := filepath.Join(game, iconsPak)
	had := iconsIn(game)
	if had == nil && exists(path) {
		return ErrOtherMod
	}
	files := padIcons(game)
	if files == nil {
		return dropPadIcons(game)
	}
	if had != nil && bytes.Equal(files[0].data, had[0].data) && bytes.Equal(files[1].data, had[1].data) {
		return nil
	}
	err := writePak(path+".novo", files)
	if err == nil {
		err = os.Rename(path+".novo", path)
	}
	if err != nil {
		os.Remove(path + ".novo")
	}
	return err
}

// dropPadIcons takes the drawings away, and nothing that is not ours.
func dropPadIcons(game string) error {
	if iconsIn(game) == nil {
		return nil
	}
	return os.Remove(filepath.Join(game, iconsPak))
}

// padIcons makes the two files out of the game in the folder; nil when its files are not the ones we know.
func padIcons(game string) []file {
	p, err := pak.Open(filepath.Join(game, mainPak))
	if err != nil {
		return nil
	}
	defer p.Close()
	var b [2][]byte
	for i, id := range []uint64{iconsPicture, iconsPlaces} {
		e, ok := p.ByID(id)
		if !ok {
			return nil
		}
		if b[i], err = p.Read(e, 0); err != nil {
			return nil
		}
	}
	picture, places := bothPads(b[0]), bothPlaces(b[1])
	if picture == nil || places == nil {
		return nil
	}
	return []file{{iconsPicture, picture}, {iconsPlaces, places}}
}

// Buttons is the picture of the keys and the buttons of the game in the folder, with those of PlayStation under those of
// the Xbox, for the launcher to draw its own with them. nil = this game has not the one we know.
func Buttons(game string) *art.Bitmap {
	p, err := pak.Open(filepath.Join(game, mainPak))
	if err != nil {
		return nil
	}
	defer p.Close()
	e, ok := p.ByID(iconsPicture)
	if !ok {
		return nil
	}
	b, err := p.Read(e, 0)
	if err != nil {
		return nil
	}
	px := xboxPad(b)
	if px == nil {
		return nil
	}
	both := append([]byte(nil), px...)
	for _, i := range psIcons {
		i.draw(&icon{px, i.x * iconSize, i.y * iconSize})
	}
	o := &art.Bitmap{W: iconsSide, H: iconsSide * 2, Pix: append(both, px...)}
	for i := 0; i < len(o.Pix); i += 4 {
		q := o.Pix[i : i+4]
		a := int(q[3])
		q[0], q[1], q[2] = byte(int(q[2])*a/255), byte(int(q[1])*a/255), byte(int(q[0])*a/255)
	}
	return o
}

// xboxPad are the pixels of the picture of the game; nil if it is not the one we know.
func xboxPad(b []byte) []byte {
	const head, size = texHead + 16, iconsSide * iconsSide
	le := binary.LittleEndian
	if len(b) != head+size {
		return nil
	}
	w, h, format, sizes := texSize(b)
	if w != iconsSide || h != iconsSide || format != texBC7 || sizes != 1 || le.Uint64(b[texHead:]) != head || le.Uint32(b[texHead+8:]) != iconsSide*4 {
		return nil
	}
	return decodeBC7(b[head:], w, h, w*4)
}

// bothPads is the picture of the Xbox with that of PlayStation under it.
func bothPads(b []byte) []byte {
	const head, size, w, h = texHead + 16, iconsSide * iconsSide, iconsSide, iconsSide
	le := binary.LittleEndian
	px := xboxPad(b)
	if px == nil {
		return nil
	}
	out := append(append([]byte(nil), b...), b[head:]...)
	le.PutUint16(out[10:], iconsSide*2)
	le.PutUint32(out[texHead+12:], size*2)
	for _, i := range psIcons {
		x, y := i.x*iconSize, i.y*iconSize
		i.draw(&icon{px, x, y})
		redo(out[head+size:], w*4, 16, px, w, h, x, y, iconSize, iconSize, func(block *[64]byte, to []byte) {
			enc := encodeBC7(block)
			copy(to, enc[:])
		})
	}
	return out
}

// The list of places: for each kind of controller, how many it has and the first one, and then each place with its
// corners, from 0 to 1, and the picture it is in.
const (
	placesKinds = 0xd8
	placesAt    = 0xf8
	placeSize   = 32
	placesXbox  = 169 // and the keys of the keyboard
	placesPS    = 42
)

// bothPlaces points the places of the Xbox at the top half and those of PlayStation at the bottom one.
func bothPlaces(b []byte) []byte {
	le := binary.LittleEndian
	if len(b) < placesAt+(placesXbox+placesPS)*placeSize || string(b[:4]) != ".SVU" ||
		le.Uint32(b[placesKinds:]) != placesXbox || le.Uint32(b[placesKinds+4:]) != 0 ||
		le.Uint32(b[placesKinds+8:]) != placesPS || le.Uint32(b[placesKinds+12:]) != placesXbox {
		return nil
	}
	out := append([]byte(nil), b...)
	for i := range placesXbox + placesPS {
		p, kind := out[placesAt+i*placeSize:], uint32(0)
		if i >= placesXbox {
			kind = 1
		}
		if le.Uint32(p[24:]) != kind {
			return nil
		}
		for _, at := range []int{12, 20} { // top and bottom
			v := (math.Float32frombits(le.Uint32(p[at:])) + float32(kind)) / 2
			le.PutUint32(p[at:], math.Float32bits(v))
		}
		le.PutUint32(p[24:], 0)
	}
	return out
}

// icon is one place of the picture. Lengths are in its pixels, from its corner.
type icon struct {
	px   []byte
	x, y int
}

type ink [3]float64

var (
	inkBody  = ink{26, 26, 26}
	inkEdge  = ink{45, 45, 45}
	inkText  = ink{152, 152, 142}
	inkWhite = ink{255, 252, 236}
	inkPS    = [4]ink{{112, 150, 214}, {214, 84, 84}, {204, 124, 178}, {78, 176, 142}} // cross, circle, square, triangle
)

// shape is how far a point is from the border of something, negative inside.
type shape func(x, y float64) float64

func disc(cx, cy, r float64) shape {
	return func(x, y float64) float64 { return math.Hypot(x-cx, y-cy) - r }
}

func oval(cx, cy, rx, ry float64) shape {
	return func(x, y float64) float64 { return (math.Hypot((x-cx)/rx, (y-cy)/ry) - 1) * min(rx, ry) }
}

func plate(cx, cy, hw, hh, r float64) shape {
	return func(x, y float64) float64 {
		dx, dy := math.Abs(x-cx)-hw+r, math.Abs(y-cy)-hh+r
		return math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - r
	}
}

// stroke is a line of a thickness through points: x, y, x, y...
func stroke(thick float64, p ...float64) shape {
	return func(x, y float64) float64 {
		d := math.Inf(1)
		for i := 0; i+3 < len(p); i += 2 {
			ax, ay, bx, by := p[i], p[i+1], p[i+2]-p[i], p[i+3]-p[i+1]
			t := min(1, max(0, ((x-ax)*bx+(y-ay)*by)/max(1e-9, bx*bx+by*by)))
			d = min(d, math.Hypot(x-ax-t*bx, y-ay-t*by))
		}
		return d - thick/2
	}
}

func ring(s shape, thick float64) shape {
	return func(x, y float64) float64 { return math.Abs(s(x, y)) - thick/2 }
}

func solid(p ...float64) shape { // a polygon whose corners go round clockwise
	return func(x, y float64) float64 {
		d := math.Inf(-1)
		for i := 0; i < len(p); i += 2 {
			j := (i + 2) % len(p)
			ex, ey := p[j]-p[i], p[j+1]-p[i+1]
			d = max(d, ((x-p[i])*ey-(y-p[i+1])*ex)/math.Hypot(ex, ey))
		}
		return d
	}
}

// clear empties the place inside s.
func (c *icon) clear(s shape) {
	c.each(s, func(p []byte, a float64) { p[3] = byte(round(float64(p[3]) * (1 - a))) })
}

// fill paints s over what is there.
func (c *icon) fill(s shape, col ink) {
	c.each(s, func(p []byte, a float64) {
		under := float64(p[3]) / 255 * (1 - a)
		all := a + under
		for i := range col {
			p[i] = byte(round((col[i]*a + float64(p[i])*under) / all))
		}
		p[3] = byte(round(255 * all))
	})
}

func (c *icon) each(s shape, f func(p []byte, a float64)) {
	for y := 0; y < iconSize; y++ {
		for x := 0; x < iconSize; x++ {
			if a := min(1, max(0, .5-s(float64(x)+.5, float64(y)+.5))); a > 0 {
				i := ((c.y+y)*iconsSide + c.x + x) * 4
				f(c.px[i:i+4], a)
			}
		}
	}
}

// letter writes one of the few we need, 11 wide and h tall, with its left top at x, y.
func (c *icon) letter(l byte, x, y, h float64, col ink) {
	const w, thick = 11.0, 3.8
	arc := func(cx, cy, rx, ry, from, to float64) (p []float64) {
		for i := 0; i <= 16; i++ {
			s, k := math.Sincos((from + (to-from)*float64(i)/16) * math.Pi / 180)
			p = append(p, x+cx+rx*k, y+cy+ry*s)
		}
		return p
	}
	line := func(p ...float64) {
		for i := range p {
			p[i] += [2]float64{x, y}[i%2]
		}
		c.fill(stroke(thick, p...), col)
	}
	switch l {
	case 'L':
		line(1, 0, 1, h, w, h)
	case 'R':
		line(1, h, 1, 0, 5, 0)
		c.fill(stroke(thick, arc(5, h/4, w-6, h/4, -90, 90)...), col)
		line(5, h/2, 1, h/2)
		line(5.5, h/2, w, h)
	case '1':
		line(2, h*.18, 7, 0, 7, h)
	case '2':
		c.fill(stroke(thick, append(arc(w/2, h*.27, w/2-.5, h*.27, 180, 380), x+.5, y+h, x+w, y+h)...), col)
	case '3':
		c.fill(stroke(thick, arc(w/2-.5, h*.25, w/2-.5, h*.25, 190, 450)...), col)
		c.fill(stroke(thick, arc(w/2-.5, h*.75, w/2, h*.25, 270, 530)...), col)
	}
}

func (c *icon) word(t string, cx, y, h float64, col ink) {
	const step = 16.5
	x := cx - (step*float64(len(t)-1)+11)/2
	for i := range len(t) {
		c.letter(t[i], x+step*float64(i), y, h, col)
	}
}

// mark is one of the four shapes: cross, circle, square and triangle.
func (c *icon) mark(k int, r, thick float64, col ink) {
	const m = iconSize / 2
	switch k {
	case 0:
		c.fill(stroke(thick, m-r, m-r, m+r, m+r), col)
		c.fill(stroke(thick, m-r, m+r, m+r, m-r), col)
	case 1:
		c.fill(ring(disc(m, m, r*1.17), thick), col)
	case 2:
		c.fill(stroke(thick, m-r, m-r, m+r, m-r, m+r, m+r, m-r, m+r, m-r, m-r), col)
	case 3:
		u, d, s := m-r*1.3, m+r*.8, r*1.25
		c.fill(stroke(thick, m, u, m+s, d, m-s, d, m, u), col)
	}
}

var everywhere shape = func(x, y float64) float64 { return -1 }

func (c *icon) body(s shape) {
	c.fill(s, inkEdge)
	c.fill(func(x, y float64) float64 { return s(x, y) + 2 }, inkBody)
}

func face(k int) func(*icon) {
	return func(c *icon) {
		c.clear(everywhere)
		c.body(disc(40, 40, 26))
		c.mark(k, 10, 4, inkPS[k])
	}
}

// bright is the one of the match, white in a ring. The ring and its shadow stay.
func bright(k int) func(*icon) {
	return func(c *icon) {
		c.fill(disc(40, 40, 22), ink{12, 12, 12})
		c.mark(k, 10, 4.5, inkWhite)
	}
}

// stick is a stick of the controller; the arrows around it, if any, stay.
func stick(name string) func(*icon) {
	return func(c *icon) {
		c.clear(plate(40, 40.5, 28.5, 28.5, 0))
		c.body(plate(40, 60, 19, 6, 5))
		c.body(oval(40, 37, 25.5, 23.5))
		c.word(name, 40, 24.5, 25, inkText)
	}
}

// push is a stick pressed down.
func push(name string) func(*icon) {
	return func(c *icon) {
		c.clear(everywhere)
		c.body(plate(40, 65, 24, 6, 5))
		c.body(oval(40, 44, 27, 20))
		c.word(name, 40, 34, 21, inkText)
		c.fill(solid(35, 7, 45, 7, 45, 13, 51, 13, 40, 22, 29, 13, 35, 13), inkText)
	}
}

func shoulder(name string) func(*icon) {
	return func(c *icon) {
		c.clear(everywhere)
		c.body(plate(40, 41, 29, 19.5, 7))
		c.word(name, 40, 29, 24, inkText)
	}
}

func trigger(name string) func(*icon) {
	return func(c *icon) {
		c.clear(everywhere)
		c.body(solid(18, 13, 62, 13, 66, 66, 14, 66))
		c.word(name, 40, 27, 26, inkText)
	}
}

func options(c *icon) {
	c.clear(everywhere)
	c.body(disc(40, 40, 26))
	for _, y := range []float64{31, 40, 49} {
		c.fill(stroke(3.4, 29, y, 51, y), inkText)
	}
}

// share is the button on the left of the touch pad: three rays on a DualSense.
func share(c *icon) {
	c.clear(everywhere)
	c.body(disc(40, 40, 26))
	c.fill(stroke(3.4, 40, 25, 40, 35), inkText)
	c.fill(stroke(3.4, 26, 31, 33, 38), inkText)
	c.fill(stroke(3.4, 54, 31, 47, 38), inkText)
	c.fill(ring(plate(40, 48, 11, 5, 3), 3), inkText)
}

// psIcons are the places that change, in the order of the game's table. The others, as the d-pad, are the same on both.
var psIcons = []struct {
	x, y int
	draw func(*icon)
}{
	{0, 0, face(0)}, {1, 0, face(1)}, {2, 0, face(2)}, {3, 0, face(3)},
	{0, 2, stick("L")}, {1, 2, stick("R")}, {2, 2, shoulder("L1")}, {3, 2, shoulder("R1")}, {4, 2, options}, {5, 2, share},
	{0, 3, push("L3")}, {1, 3, push("R3")}, {2, 3, trigger("L2")}, {3, 3, trigger("R2")}, {4, 3, share},
	{0, 4, stick("L")}, {1, 4, stick("L")}, {2, 4, stick("L")}, {3, 4, stick("L")}, {4, 4, stick("L")}, {5, 4, stick("L")},
	{0, 5, stick("R")}, {1, 5, stick("R")}, {2, 5, stick("R")}, {3, 5, stick("R")},
	{0, 6, bright(0)}, {1, 6, bright(1)}, {2, 6, bright(2)}, {3, 6, bright(3)},
}
