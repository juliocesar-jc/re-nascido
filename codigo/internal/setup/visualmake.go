package setup

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"path/filepath"
	"sync"

	"renascido/internal/pak"
)

// Our look is made on this PC, out of the player's own game: the title logo takes the place of the game's, the loading
// and result screens get our logo stamped on them, and a few texts get a word of ours. So the program carries nothing
// of the game: only our logo, in the pieces below, and our phrases (visualtext.go).

// marca.bin.gz is made by mod-visual/fonte/pecas.js from our logo alone: the title logo already compressed the way
// the game wants it, and the logo with its shadow in the sizes the stamps use.
//
//go:embed marca.bin.gz
var brandGz []byte

// ErrNoLook: the files of this game are not the ones we know how to change. The game plays the same without the look.
var ErrNoLook = errors.New("Não consegui montar o visual do RE:NASCIDO com os arquivos deste jogo. Continue sem o visual")

// stamp is our logo with its shadow: RGBA with the colour already multiplied by the alpha.
type stamp struct {
	w, h int
	px   []byte
}

type brandParts struct {
	title  []byte        // the title logo, 1024x512 in BC7
	stamps map[int]stamp // by width
}

const titleW, titleH = 1024, 512

var brand = sync.OnceValues(func() (*brandParts, error) {
	z, err := gzip.NewReader(bytes.NewReader(brandGz))
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(z)
	if err != nil {
		return nil, err
	}
	const title = titleW * titleH // one byte a pixel in BC7
	if len(b) < 4+title || string(b[:4]) != "RNV1" {
		return nil, errors.New("the pieces of the look are broken")
	}
	p := &brandParts{title: b[4 : 4+title], stamps: map[int]stamp{}}
	for b = b[4+title:]; len(b) > 0; {
		if len(b) < 4 {
			return nil, errors.New("the pieces of the look are broken")
		}
		w, h := int(binary.LittleEndian.Uint16(b)), int(binary.LittleEndian.Uint16(b[2:]))
		if len(b) < 4+w*h*4 {
			return nil, errors.New("the pieces of the look are broken")
		}
		p.stamps[w] = stamp{w, h, b[4 : 4+w*h*4]}
		b = b[4+w*h*4:]
	}
	return p, nil
})

// Formats of a picture of the game (.tex, version 31).
const (
	texBC1  = 72
	texBC7  = 99
	texHead = 40 // then 16 bytes for each size the picture comes in
)

var (
	titleNames = []string{
		"natives/stm/UI/GUI/StartGameUI/Texture/T_StartGameUI_Logo_RE.tex.31",
		"natives/stm/UI/GUI/StartGameUI/Texture/T_StartGameUI_Logo_BIO.tex.31",
	}
	loadingNames = []string{
		"natives/stm/UI/GUI/LoadingScreenUI/Texture/T_Loading_Tutorial.tex.31",
		"natives/stm/UI/GUI/LoadingScreenUI/Texture/T_Loading_RPD.tex.31",
		"natives/stm/UI/GUI/LoadingScreenUI/Texture/T_Loading_BakerHouse.tex.31",
		"natives/stm/UI/GUI/LoadingScreenUI/Texture/T_Loading_Village.tex.31",
	}
	// The result screens: where the logo goes in the scene and how bright, to match each one.
	results = []struct {
		name  string
		x, y  int
		light float64
	}{
		{"natives/stm/UI/BG/T_Result_RPD_ALBMSC.tex.31", 1130, 560, .6},
		{"natives/stm/UI/BG/T_Result_BH_ALBMSC.tex.31", 1130, 500, .6},
		{"natives/stm/UI/BG/T_Result_Village_ALBMSC.tex.31", 860, 490, .95},
	}
)

// lookIDs are the files of the game our look takes the place of, in the order they go in our archive.
var lookIDs = sync.OnceValue(func() []uint64 {
	var ids []uint64
	for _, n := range titleNames {
		ids = append(ids, pak.ID(n))
	}
	for _, n := range loadingNames {
		ids = append(ids, pak.ID(n))
	}
	for _, r := range results {
		ids = append(ids, pak.ID(r.name))
	}
	for _, t := range textFiles {
		ids = append(ids, t.id)
	}
	return ids
})

// makeLook builds the files of our look from the game in the folder. Nothing is written.
func makeLook(game string) (files []file, err error) {
	parts, err := brand()
	if err != nil {
		return nil, err
	}
	p, err := pak.Open(filepath.Join(game, mainPak))
	if err != nil {
		return nil, ErrNoLook
	}
	defer p.Close()
	defer func() { // a file cut short or with sizes that do not add up
		if recover() != nil {
			files, err = nil, ErrNoLook
		}
	}()
	ids := lookIDs()
	read := func(i int) []byte {
		e, ok := p.ByID(ids[i])
		if !ok {
			panic(ErrNoLook)
		}
		b, err := p.Read(e, 0)
		if err != nil {
			panic(ErrNoLook)
		}
		return b
	}
	var makers []func([]byte) ([]byte, bool)
	for range titleNames {
		makers = append(makers, func(b []byte) ([]byte, bool) { return titleLogo(b, parts) })
	}
	for range loadingNames {
		makers = append(makers, func(b []byte) ([]byte, bool) { return loadingScreen(b, parts) })
	}
	for _, r := range results {
		makers = append(makers, func(b []byte) ([]byte, bool) { return resultScreen(b, parts, r.x, r.y, r.light) })
	}
	for _, t := range textFiles {
		makers = append(makers, func(b []byte) ([]byte, bool) {
			out, err := changeTexts(b, t.swaps)
			return out, err == nil
		})
	}
	// Each file is independent of the others, and the pictures take a moment: all at once.
	out := make([][]byte, len(ids))
	raw := make([][]byte, len(ids))
	for i := range ids {
		raw[i] = read(i) // the archive is read by one at a time
	}
	var wg sync.WaitGroup
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { recover() }() // leaves out[i] empty
			if b, ok := makers[i](raw[i]); ok {
				out[i] = b
			}
		}()
	}
	wg.Wait()
	for i, id := range ids {
		if out[i] == nil {
			return nil, ErrNoLook
		}
		files = append(files, file{id, out[i]})
	}
	return files, nil
}

// texSize reads the header of a picture.
func texSize(b []byte) (w, h, format, sizes int) {
	le := binary.LittleEndian
	return int(le.Uint16(b[8:])), int(le.Uint16(b[10:])), int(le.Uint32(b[16:])), int(b[15] >> 4)
}

// titleLogo is the game's title logo with our picture in it.
func titleLogo(b []byte, parts *brandParts) ([]byte, bool) {
	w, h, format, _ := texSize(b)
	const head = texHead + 16
	if w != titleW || h != titleH || format != texBC7 || len(b) != head+len(parts.title) {
		return nil, false
	}
	return append(append([]byte(nil), b[:head]...), parts.title...), true
}

// loadingScreen is a loading screen with our logo at the top, on the right. The places are for 1920x1080.
func loadingScreen(b []byte, parts *brandParts) ([]byte, bool) {
	w, h, format, _ := texSize(b)
	const head = texHead + 16
	if format != texBC1 || w%4 != 0 || h%4 != 0 || int(binary.LittleEndian.Uint32(b[48:])) != w*2 || len(b) != head+w*h/2 {
		return nil, false
	}
	scale := float64(w) / 1920
	s, ok := parts.stamps[int(round(470*scale))]
	x, y := int(round(1325*scale)), int(round(48*scale))
	if !ok || x+s.w > w || y+s.h > h {
		return nil, false
	}
	px := decodeBC1(b[head:], w, h)
	s.on(px, w, x, y, 1)
	out := append([]byte(nil), b...)
	redo(out[head:], w*2, 8, px, w, h, x, y, s.w, s.h, func(block *[64]byte, to []byte) {
		enc := encodeBC1(block)
		copy(to, enc[:])
	})
	return out, true
}

// resultScreen is the scene behind the results with our logo in it. The picture comes in several sizes, each half the
// one before, and the logo goes in all of them.
func resultScreen(b []byte, parts *brandParts, x, y int, light float64) ([]byte, bool) {
	le := binary.LittleEndian
	n, h, format, sizes := texSize(b)
	s, ok := parts.stamps[560]
	if !ok || n != 2048 || h != 2048 || format != texBC7 || sizes < 1 || sizes > 12 || len(b) < texHead+16*sizes {
		return nil, false
	}
	at := func(size int) (from, pitch int) {
		return int(le.Uint64(b[texHead+16*size:])), int(le.Uint32(b[texHead+8+16*size:]))
	}
	from, pitch := at(0)
	px := decodeBC7(b[from:], n, n, pitch)
	s.on(px, n, x, y, light)
	out := append([]byte(nil), b...)
	for size := 0; size < sizes; size++ {
		g := 1 << size
		from, pitch := at(size)
		redo(out[from:], pitch, 16, px, n, n, x/g, y/g, (s.w+g-1)/g+1, (s.h+g-1)/g+1, func(block *[64]byte, to []byte) {
			enc := encodeBC7(block)
			copy(to, enc[:])
		})
		half := n >> 1
		next := make([]byte, half*half*4)
		for j := 0; j < half; j++ {
			for i := 0; i < half; i++ {
				for c := 0; c < 4; c++ {
					next[(j*half+i)*4+c] = byte((int(px[(2*j*n+2*i)*4+c]) + int(px[(2*j*n+2*i+1)*4+c]) +
						int(px[((2*j+1)*n+2*i)*4+c]) + int(px[((2*j+1)*n+2*i+1)*4+c]) + 2) >> 2)
				}
			}
		}
		px, n = next, half
	}
	return out, true
}

// on draws the stamp over a picture w pixels wide, at x, y. light dims the stamp to match a dark scene.
func (s stamp) on(px []byte, w, x, y int, light float64) {
	for j := 0; j < s.h; j++ {
		for i := 0; i < s.w; i++ {
			from, to := (j*s.w+i)*4, ((y+j)*w+x+i)*4
			under := 1 - float64(s.px[from+3])/255
			for c := 0; c < 3; c++ {
				v := float64(float64(s.px[from+c])*light) + float64(float64(px[to+c])*under)
				px[to+c] = byte(math.Min(255, round(v)))
			}
		}
	}
}

// redo compresses again the blocks that the rectangle x, y, w, h touches, in a picture pw x ph. Every other block
// stays byte for byte as the game has it.
func redo(data []byte, pitch, blockSize int, px []byte, pw, ph, x, y, w, h int, encode func(*[64]byte, []byte)) {
	for by := y >> 2; by <= min((ph-1)>>2, (y+h-1)>>2); by++ {
		for bx := x >> 2; bx <= min((pw-1)>>2, (x+w-1)>>2); bx++ {
			var block [64]byte
			for j := 0; j < 4; j++ {
				for i := 0; i < 4; i++ {
					X, Y := min(pw-1, bx*4+i), min(ph-1, by*4+j)
					copy(block[(j*4+i)*4:], px[(Y*pw+X)*4:(Y*pw+X)*4+4])
				}
			}
			encode(&block, data[by*pitch+bx*blockSize:by*pitch+(bx+1)*blockSize])
		}
	}
}
