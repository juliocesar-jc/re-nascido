// Package pak reads the game's archive, re_chunk_000.pak. It only reads.
package pak

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"unicode/utf16"

	"github.com/klauspost/compress/zstd"
)

// Entry is one KPKA table-of-contents entry.
type Entry struct {
	HashLower, HashUpper uint32
	Offset, CSize, Size  uint64
	Attr, Checksum       uint64
}

// Pak reads re_chunk_000.pak (KPKA v4, plain TOC; attributes&0xf: 0 stored, 1 raw deflate, 2 zstd).
type Pak struct {
	f       *os.File
	Entries []Entry
	zd      *zstd.Decoder
}

// Open opens the archive.
func Open(path string) (p *Pak, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			f.Close()
		}
	}()
	var hdr [16]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return nil, err
	}
	if string(hdr[:4]) != "KPKA" || hdr[4] != 4 || binary.LittleEndian.Uint16(hdr[6:]) != 0 {
		return nil, fmt.Errorf("not a plain KPKA v4 archive")
	}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	n64 := uint64(binary.LittleEndian.Uint32(hdr[8:]))
	if info.Size() < 16 || n64 > maxEntries || n64*48 > uint64(info.Size()-16) {
		return nil, fmt.Errorf("invalid entry count %d for %d bytes", n64, info.Size())
	}
	n := int(n64)
	raw := make([]byte, n*48)
	if _, err := io.ReadFull(f, raw); err != nil {
		return nil, err
	}
	p = &Pak{f: f}
	for i := 0; i < n; i++ {
		b := raw[i*48:]
		p.Entries = append(p.Entries, Entry{binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:]),
			binary.LittleEndian.Uint64(b[8:]), binary.LittleEndian.Uint64(b[16:]), binary.LittleEndian.Uint64(b[24:]),
			binary.LittleEndian.Uint64(b[32:]), binary.LittleEndian.Uint64(b[40:])})
	}
	if p.zd, err = zstd.NewReader(nil, zstd.WithDecoderConcurrency(1)); err != nil {
		return nil, err
	}
	return p, nil
}

const (
	maxEntries = 2_000_000
	maxRead    = 512 << 20
)

// Close closes the archive.
func (p *Pak) Close() {
	if p.f != nil {
		p.f.Close()
	}
	if p.zd != nil {
		p.zd.Close()
	}
}

// Read returns an entry's contents (the first limit bytes if limit > 0).
func (p *Pak) Read(e Entry, limit int) ([]byte, error) {
	if limit < 0 {
		limit = 0
	}
	info, err := p.f.Stat()
	if err != nil {
		return nil, err
	}
	size := uint64(info.Size())
	if e.Offset > size || e.CSize > size-e.Offset || e.CSize > maxRead || e.Size > maxRead || e.Offset > math.MaxInt64 || e.CSize > math.MaxInt {
		return nil, fmt.Errorf("entry out of range")
	}
	data := make([]byte, int(e.CSize))
	if _, err := p.f.ReadAt(data, int64(e.Offset)); err != nil {
		return nil, err
	}
	var r io.Reader
	switch e.Attr & 0xf {
	case 0:
		n := uint64(len(data))
		if limit > 0 && uint64(limit) < n {
			n = uint64(limit)
		}
		if e.Size < n {
			n = e.Size
		}
		return data[:n], nil
	case 1:
		fl := flate.NewReader(bytes.NewReader(data))
		defer fl.Close()
		r = fl
	case 2:
		if p.zd == nil {
			return nil, fmt.Errorf("zstd unavailable")
		}
		if err := p.zd.Reset(bytes.NewReader(data)); err != nil {
			return nil, err
		}
		r = p.zd
	default:
		return nil, fmt.Errorf("compression %d", e.Attr&0xf)
	}
	want := e.Size
	if limit > 0 && uint64(limit) < want {
		want = uint64(limit)
	}
	if want == 0 {
		return []byte{}, nil
	}
	out := make([]byte, int(want))
	n, err := io.ReadFull(r, out)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	if n == 0 {
		if err == io.EOF {
			return []byte{}, nil
		}
		return nil, err
	}
	if limit == 0 && n == len(out) {
		var extra [1]byte
		if m, _ := r.Read(extra[:]); m > 0 {
			return nil, fmt.Errorf("entry larger than declared size")
		}
	}
	return out[:n], nil
}

// ID is what the archive knows a file by: the hashes of its name.
func ID(name string) uint64 {
	return uint64(hash(strings.ToUpper(name)))<<32 | uint64(hash(strings.ToLower(name)))
}

// Find looks a file up by its name inside the archive.
func (p *Pak) Find(name string) (Entry, bool) { return p.ByID(ID(name)) }

// ByID looks a file up by the hashes of its name, for files whose name is not known.
func (p *Pak) ByID(id uint64) (Entry, bool) {
	for _, e := range p.Entries {
		if e.HashLower == uint32(id) && e.HashUpper == uint32(id>>32) {
			return e, true
		}
	}
	return Entry{}, false
}

// hash is MurmurHash3 (32 bits) of the UTF-16 text.
func hash(s string) uint32 {
	rotl := func(x uint32, n uint) uint32 { return x<<n | x>>(32-n) }
	mix := func(k uint32) uint32 { return rotl(k*0xcc9e2d51, 15) * 0x1b873593 }
	u := utf16.Encode([]rune(s))
	h := ^uint32(0)
	for i := 0; i+1 < len(u); i += 2 {
		h = rotl(h^mix(uint32(u[i])|uint32(u[i+1])<<16), 13)*5 + 0xe6546b64
	}
	if len(u)%2 == 1 {
		h ^= mix(uint32(u[len(u)-1]))
	}
	h ^= uint32(len(u) * 2)
	h = (h ^ h>>16) * 0x85ebca6b
	h = (h ^ h>>13) * 0xc2b2ae35
	return h ^ h>>16
}
