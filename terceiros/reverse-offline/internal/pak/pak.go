// Package pak reads the game's archive, re_chunk_000.pak. It only reads.
package pak

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"fmt"
	"io"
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
	n := int(binary.LittleEndian.Uint32(hdr[8:]))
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
	p.zd, _ = zstd.NewReader(nil, zstd.WithDecoderConcurrency(1))
	return p, nil
}

// Close closes the archive.
func (p *Pak) Close() { p.f.Close(); p.zd.Close() }

// Read returns an entry's contents (the first limit bytes if limit > 0).
func (p *Pak) Read(e Entry, limit int) ([]byte, error) {
	data := make([]byte, e.CSize)
	if _, err := p.f.ReadAt(data, int64(e.Offset)); err != nil {
		return nil, err
	}
	var r io.Reader
	switch e.Attr & 0xf {
	case 0:
		if limit > 0 && limit < len(data) {
			return data[:limit], nil
		}
		return data, nil
	case 1:
		r = flate.NewReader(bytes.NewReader(data))
	case 2:
		if err := p.zd.Reset(bytes.NewReader(data)); err != nil {
			return nil, err
		}
		r = p.zd
	default:
		return nil, fmt.Errorf("compression %d", e.Attr&0xf)
	}
	if limit > 0 {
		out := make([]byte, limit)
		n, err := io.ReadFull(r, out)
		if err != nil && n == 0 {
			return nil, err
		}
		return out[:n], nil
	}
	return io.ReadAll(r)
}

// Find looks a file up by its name inside the archive.
func (p *Pak) Find(name string) (Entry, bool) {
	return p.ByID(uint64(hash(strings.ToUpper(name)))<<32 | uint64(hash(strings.ToLower(name))))
}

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
