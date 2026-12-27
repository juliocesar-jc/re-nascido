package pak

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func writePak(t *testing.T, entries []Entry, data []byte) string {
	t.Helper()
	b := binary.LittleEndian.AppendUint32([]byte("KPKA\x04\x00\x00\x00"), uint32(len(entries)))
	b = binary.LittleEndian.AppendUint32(b, 0)
	for _, e := range entries {
		for _, v := range []uint64{uint64(e.HashUpper)<<32 | uint64(e.HashLower), e.Offset, e.CSize, e.Size, e.Attr, e.Checksum} {
			b = binary.LittleEndian.AppendUint64(b, v)
		}
	}
	b = append(b, data...)
	p := filepath.Join(t.TempDir(), "test.pak")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOpenRejectsHugeCount(t *testing.T) {
	p := filepath.Join(t.TempDir(), "huge.pak")
	b := []byte("KPKA\x04\x00\x00\x00\xff\xff\xff\xff\x00\x00\x00\x00")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(p); err == nil {
		t.Fatal("accepted an impossible TOC count")
	}
}

func TestReadRejectsOutOfRangeAndBomb(t *testing.T) {
	big := Entry{HashLower: 1, Offset: 64, CSize: 1 << 62, Size: 10, Attr: 0}
	p, err := Open(writePak(t, []Entry{big}, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := p.Read(big, 0); err == nil {
		t.Fatal("read an entry beyond the file")
	}

	var comp bytes.Buffer
	w, _ := flate.NewWriter(&comp, flate.BestSpeed)
	w.Write(bytes.Repeat([]byte{0}, 1<<20))
	w.Close()
	entry := Entry{HashLower: 2, Offset: 64, CSize: uint64(comp.Len()), Size: 10, Attr: 1}
	p2, err := Open(writePak(t, []Entry{entry}, comp.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer p2.Close()
	if _, err := p2.Read(entry, 0); err == nil {
		t.Fatal("accepted a compressed bomb larger than its declared size")
	}
}
