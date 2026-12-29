package navmake

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// slab is a collision file with a flat floor of w by d metres at height y.
func slab(w, d, y float32) []byte {
	le := binary.LittleEndian
	b := make([]byte, 0x78)
	copy(b[0x20:], "BVHM")
	le.PutUint32(b[0x24:], 4)
	le.PutUint32(b[0x28:], 3) // the dummy and two triangles
	le.PutUint64(b[0x50:], uint64(len(b)))
	b = append(b, make([]byte, 32)...)
	for _, v := range [][4]float32{{0, y, 0, 1}, {w, y, 0, 1}, {w, y, d, 1}, {0, y, d, 1}} {
		for _, f := range v {
			b = le.AppendUint32(b, math.Float32bits(f))
		}
	}
	le.PutUint64(b[0x58:], uint64(len(b)))
	b = append(b, make([]byte, 64)...)
	for _, t := range [][3]uint32{{0, 2, 1}, {0, 3, 2}} { // facing up
		r := make([]byte, 64)
		for i, v := range t {
			le.PutUint32(r[4+4*i:], v)
		}
		b = append(b, r...)
	}
	return b
}

func TestFloor(t *testing.T) {
	m, err := ReadMCOL(slab(4, 3, 1.5))
	if err != nil {
		t.Fatal(err)
	}
	f := Rasterize([]*Mesh{m})
	if len(f) != 8*6 || len(f[key{7, 5}]) != 1 || f[key{7, 5}][0] != 1.5 {
		t.Fatal(len(f), f[key{7, 5}])
	}
	full := slab(4, 3, 1.5)
	for n := range full {
		if _, err := ReadMCOL(full[:n]); err == nil {
			t.Fatal("accepted a cut file", n)
		}
	}
	for _, at := range []int{0x50, 0x58} { // an offset past the end, also one that wraps around
		for _, v := range []uint64{1 << 40, math.MaxUint64 - 8} {
			bad := bytes.Clone(full)
			binary.LittleEndian.PutUint64(bad[at:], v)
			if _, err := ReadMCOL(bad); err == nil {
				t.Fatal("accepted a wild offset")
			}
		}
	}
}

// archive writes a stored KPKA with the files.
func archive(t *testing.T, files map[uint64][]byte) string {
	le := binary.LittleEndian
	head := le.AppendUint32(le.AppendUint32([]byte("KPKA\x04\x00\x00\x00"), uint32(len(files))), 0)
	var body []byte
	for id, b := range files {
		for _, v := range []uint64{id, uint64(16 + 48*len(files) + len(body)), uint64(len(b)), uint64(len(b)), 0, 0} {
			head = le.AppendUint64(head, v)
		}
		body = append(body, b...)
	}
	path := filepath.Join(t.TempDir(), "re_chunk_000.pak")
	if err := os.WriteFile(path, append(head, body...), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMake(t *testing.T) {
	files := map[uint64][]byte{}
	for _, g := range Grounds {
		for _, id := range g.Files {
			files[id] = slab(4, 3, 0)
		}
	}
	dir := filepath.Join(t.TempDir(), "nav")
	if err := Make(archive(t, files), dir); err != nil || !Ready(dir) {
		t.Fatal(err)
	}
	if err := Make("no such file", dir); err != nil {
		t.Fatal("made again what was there:", err)
	}
	delete(files, Grounds[2].Files[0]) // another version of the game
	other := filepath.Join(t.TempDir(), "nav")
	if err := Make(archive(t, files), other); !errors.Is(err, ErrGame) || Ready(other) {
		t.Fatal("another game:", err)
	}
	if err := Make("no such file", other); err == nil {
		t.Fatal("no game")
	}
}

// RENASCIDO_JOGO=<game folder> makes the grids out of the real game; with RENASCIDO_MAPAS=<folder of grids known to
// be good>, they must be the same, byte for byte.
func TestRealGame(t *testing.T) {
	game, good := os.Getenv("RENASCIDO_JOGO"), os.Getenv("RENASCIDO_MAPAS")
	if game == "" {
		t.Skip()
	}
	dir := t.TempDir()
	if err := Make(filepath.Join(game, "re_chunk_000.pak"), dir); err != nil {
		t.Fatal(err)
	}
	names := []string{index}
	for _, g := range Grounds {
		names = append(names, file(g.Name))
	}
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			t.Fatal(err)
		}
		t.Log(n, len(b))
		if good != "" {
			if w, err := os.ReadFile(filepath.Join(good, n)); err != nil || !bytes.Equal(b, w) {
				t.Errorf("%s is not the same (%d and %d bytes) %v", n, len(b), len(w), err)
			}
		}
	}
}
