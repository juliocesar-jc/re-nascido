// Package wem reads the sounds of the game: Vorbis the way Wwise packs it, with the headers cut down and the
// codebooks left out. It puts both back and hands the packets to a Vorbis decoder.
//
// What has to be put back, and the table of codebooks (codebooks.bin), come from ww2ogg by Adam Gashlin, under the
// licence in codebooks.LICENSE.
package wem

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"math/bits"

	"github.com/jfreymuth/vorbis"
)

//go:embed codebooks.bin
var books []byte

var errWem = errors.New("wem: not a sound this reads")

// reader and writer of bits, the lowest first, as Vorbis packs them.
type reader struct {
	b   []byte
	at  int
	bad bool
}

func (r *reader) get(n int) uint32 {
	var v uint32
	for i := 0; i < n; i++ {
		if r.at >= len(r.b)*8 {
			r.bad = true
			return 0
		}
		v |= uint32(r.b[r.at/8]>>(r.at%8)&1) << i
		r.at++
	}
	return v
}

type writer struct {
	b  []byte
	at int
}

func (w *writer) put(v uint32, n int) {
	for i := 0; i < n; i++ {
		if w.at%8 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[w.at/8] |= byte(v>>i&1) << (w.at % 8)
		w.at++
	}
}

// move copies n bits across and says what they were.
func move(r *reader, w *writer, n int) uint32 {
	v := r.get(n)
	w.put(v, n)
	return v
}

func header(kind byte) *writer {
	w := &writer{}
	for _, c := range []byte{kind, 'v', 'o', 'r', 'b', 'i', 's'} {
		w.put(uint32(c), 8)
	}
	return w
}

// codebook writes out in full the one the game only names by number.
func codebook(id int, w *writer) error {
	le := binary.LittleEndian
	table := int(le.Uint32(books[len(books)-4:]))
	if id < 0 || table+(id+2)*4 > len(books) {
		return errWem
	}
	from, to := int(le.Uint32(books[table+id*4:])), int(le.Uint32(books[table+id*4+4:]))
	if from > to || to > table {
		return errWem
	}
	r := &reader{b: books[from:to]}
	dims, entries := r.get(4), int(r.get(14))
	w.put(0x564342, 24)
	w.put(dims, 16)
	w.put(uint32(entries), 24)
	if move(r, w, 1) == 1 { // the lengths come in order
		move(r, w, 5)
		for done := 0; done < entries && !r.bad; {
			done += int(move(r, w, bits.Len(uint(entries-done))))
		}
	} else {
		long, sparse := int(r.get(3)), r.get(1)
		if long == 0 || long > 5 {
			return errWem
		}
		w.put(sparse, 1)
		for i := 0; i < entries && !r.bad; i++ {
			if sparse == 1 && move(r, w, 1) == 0 {
				continue
			}
			w.put(r.get(long), 5)
		}
	}
	kind := r.get(1)
	w.put(kind, 4)
	if kind == 1 {
		move(r, w, 32)
		move(r, w, 32)
		size := int(move(r, w, 4)) + 1
		move(r, w, 1)
		for i := values(entries, int(dims)); i > 0; i-- {
			move(r, w, size)
		}
	}
	if r.bad {
		return errWem
	}
	return nil
}

// values is the biggest number that, multiplied by itself dims times, still fits in entries.
func values(entries, dims int) int {
	fits := func(v int) bool {
		p := 1
		for range dims {
			if p *= v; p > entries {
				return false
			}
		}
		return true
	}
	v := 0
	for dims > 0 && fits(v+1) {
		v++
	}
	return v
}

// setup rebuilds the third header and says which modes use the long window.
func setup(packet []byte, channels int) ([]byte, []bool, error) {
	r, w := &reader{b: packet}, header(5)
	count := int(move(r, w, 8)) + 1
	for range count {
		if err := codebook(int(r.get(10)), w); err != nil {
			return nil, nil, err
		}
	}
	w.put(0, 6) // the time transforms Vorbis never used
	w.put(0, 16)

	floors := int(move(r, w, 6)) + 1
	for range floors {
		w.put(1, 16)
		classes := make([]int, move(r, w, 5))
		top := -1
		for i := range classes {
			classes[i] = int(move(r, w, 4))
			top = max(top, classes[i])
		}
		dims := make([]int, top+1)
		for i := range dims {
			dims[i] = int(move(r, w, 3)) + 1
			sub := int(move(r, w, 2))
			if sub != 0 {
				move(r, w, 8)
			}
			for range 1 << sub {
				move(r, w, 8)
			}
		}
		move(r, w, 2)
		width := int(move(r, w, 4))
		for _, c := range classes {
			for range dims[c] {
				move(r, w, width)
			}
		}
	}

	residues := int(move(r, w, 6)) + 1
	for range residues {
		w.put(r.get(2), 16)
		move(r, w, 24)
		move(r, w, 24)
		move(r, w, 24)
		cascade := make([]uint32, move(r, w, 6)+1)
		move(r, w, 8)
		for i := range cascade {
			low, high := move(r, w, 3), uint32(0)
			if move(r, w, 1) == 1 {
				high = move(r, w, 5)
			}
			cascade[i] = high*8 + low
		}
		for _, c := range cascade {
			for range bits.OnesCount32(c) {
				move(r, w, 8)
			}
		}
	}

	mappings := int(move(r, w, 6)) + 1
	for range mappings {
		w.put(0, 16)
		submaps := 1
		if move(r, w, 1) == 1 {
			submaps = int(move(r, w, 4)) + 1
		}
		if move(r, w, 1) == 1 {
			width := bits.Len(uint(channels - 1))
			for range int(move(r, w, 8)) + 1 {
				move(r, w, width)
				move(r, w, width)
			}
		}
		move(r, w, 2)
		if submaps > 1 {
			for range channels {
				move(r, w, 4)
			}
		}
		for range submaps {
			move(r, w, 8)
			move(r, w, 8)
			move(r, w, 8)
		}
	}

	long := make([]bool, move(r, w, 6)+1)
	for i := range long {
		long[i] = move(r, w, 1) == 1
		w.put(0, 16)
		w.put(0, 16)
		move(r, w, 8)
	}
	w.put(1, 1)
	if r.bad {
		return nil, nil, errWem
	}
	return w.b, long, nil
}

// Sound is what comes out: the samples of the channels one after the other, from -1 to 1.
type Sound struct {
	Channels, Rate int
	Samples        []float32
}

const (
	maxPacketRate = 192000
	maxSeconds    = 30
)

// Decode reads one .wem file.
func Decode(file []byte) (s Sound, err error) {
	defer func() { // a broken file must not bring the program down with it
		if recover() != nil {
			s, err = Sound{}, errWem
		}
	}()
	le := binary.LittleEndian
	if len(file) < 12 || string(file[:4]) != "RIFF" || string(file[8:12]) != "WAVE" {
		return s, errWem
	}
	var format, data []byte
	for o := 12; o+8 <= len(file); {
		n := int(le.Uint32(file[o+4:]))
		if n < 0 || n > len(file)-o-8 {
			break
		}
		switch string(file[o : o+4]) {
		case "fmt ":
			format = file[o+8 : o+8+n]
		case "data":
			data = file[o+8 : o+8+n]
		}
		o += 8 + n + n&1
	}
	// The format of Wwise Vorbis: the usual 0x18 bytes and then 0x2a of its own.
	if len(format) != 0x42 || le.Uint16(format) != 0xffff || data == nil {
		return s, errWem
	}
	own := format[0x18:]
	s.Channels, s.Rate = int(le.Uint16(format[2:])), int(le.Uint32(format[4:]))
	total := int(le.Uint32(own))
	signal := le.Uint32(own[4:])
	modified := signal != 0x4a && signal != 0x4b && signal != 0x69 && signal != 0x70
	at, first := int(le.Uint32(own[0x10:])), int(le.Uint32(own[0x14:]))
	if s.Channels < 1 || s.Channels > 8 || s.Rate < 8000 || s.Rate > maxPacketRate || total > s.Rate*maxSeconds ||
		at < 0 || first < at || first > len(data) {
		return s, errWem
	}

	// Each packet comes after its size, in two bytes.
	packet := func(o int) ([]byte, int) {
		if o+2 > len(data) {
			return nil, len(data)
		}
		end := o + 2 + int(le.Uint16(data[o:]))
		if end > len(data) {
			return nil, len(data)
		}
		return data[o+2 : end], end
	}

	id := header(1)
	id.put(0, 32)
	id.put(uint32(s.Channels), 8)
	id.put(uint32(s.Rate), 32)
	id.put(0, 32)
	id.put(le.Uint32(format[8:])*8, 32)
	id.put(0, 32)
	id.put(uint32(own[0x28]), 4)
	id.put(uint32(own[0x29]), 4)
	id.put(1, 1)
	comment := header(3)
	comment.put(0, 32)
	comment.put(0, 32)
	comment.put(1, 1)
	third, _ := packet(at)
	rebuilt, long, err := setup(third, s.Channels)
	if err != nil {
		return s, err
	}
	var d vorbis.Decoder
	for _, h := range [][]byte{id.b, comment.b, rebuilt} {
		if err := d.ReadHeader(h); err != nil {
			return s, err
		}
	}

	width := bits.Len(uint(len(long) - 1))
	mode := func(p []byte) int { return int((&reader{b: p}).get(width)) }
	before := false
	for o := first; o < len(data) && len(s.Samples) < total*s.Channels; {
		p, next := packet(o)
		o = next
		if len(p) == 0 {
			continue
		}
		if modified { // the packet lost its type and, on long windows, the sizes of its neighbours
			r, w := &reader{b: p}, &writer{}
			w.put(0, 1)
			m := int(move(r, w, width))
			rest := r.get(8 - width)
			if long[m] {
				after := false
				if n, _ := packet(next); len(n) > 0 {
					after = long[mode(n)]
				}
				for _, b := range []bool{before, after} {
					if b {
						w.put(1, 1)
					} else {
						w.put(0, 1)
					}
				}
			}
			before = long[m]
			w.put(rest, 8-width)
			for _, c := range p[1:] {
				w.put(uint32(c), 8)
			}
			p = w.b
		}
		out, err := d.Decode(p)
		if err != nil {
			return Sound{}, err
		}
		s.Samples = append(s.Samples, out...)
	}
	s.Samples = s.Samples[:min(len(s.Samples), total*s.Channels)]
	if len(s.Samples) == 0 {
		return s, errWem
	}
	return s, nil
}
