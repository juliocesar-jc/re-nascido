package setup

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"reverse-offline/internal/pak"
)

// packScene makes a scene like the game's: one object, and folders.
func packScene(folders int) []byte {
	le := binary.LittleEndian
	b := make([]byte, 0x40+32+8*folders)
	copy(b, "SCN\x00")
	le.PutUint32(b[4:], 1)
	le.PutUint32(b[0xc:], uint32(folders))
	le.PutUint64(b[0x18:], 0x60)
	for len(b)%16 != 0 {
		b = append(b, 0)
	}
	for _, at := range []int{0x20, 0x28, 0x30, 0x38} {
		le.PutUint64(b[at:], uint64(len(b)))
	}
	block := make([]byte, 0x30)
	copy(block, "RSZ\x00\x10")
	le.PutUint32(block[8:], uint32(1+folders))
	le.PutUint32(block[12:], uint32(2+folders))
	for i := 0; i <= folders; i++ {
		block = le.AppendUint32(block, uint32(1+i))
	}
	le.PutUint64(block[0x18:], uint64(len(block)))
	block = append(block, make([]byte, 8*(2+folders))...)
	for len(block)%16 != 0 {
		block = append(block, 0)
	}
	le.PutUint64(block[0x20:], uint64(len(block)))
	le.PutUint64(block[0x28:], uint64(len(block)))
	return append(append(b, block...), "what is in it."...)
}

func TestAddPacks(t *testing.T) {
	in := packScene(3)
	out, err := addPacks(in, packNames)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if n := le.Uint32(out[4:]); n != 10 {
		t.Error("objects:", n)
	}
	if at := le.Uint64(out[0x18:]); at != 0x40+32*10 {
		t.Error("the folders are not after the objects:", at)
	}
	at := le.Uint64(out[0x38:])
	block := out[at:]
	if at%16 != 0 || string(block[:4]) != "RSZ\x00" || le.Uint32(block[8:]) != 4+27 || le.Uint32(block[12:]) != 5+27 {
		t.Fatal("block:", at, block[:16])
	}
	kinds := block[le.Uint64(block[0x18:]):]
	if k := le.Uint64(kinds[8*31:]); k != kindPack { // the last thing listed
		t.Errorf("last kind: %x", k)
	}
	if last := le.Uint32(out[0x40+32*9+16:]); le.Uint32(block[0x30+4*last:]) != 5+24 {
		t.Error("the last object points elsewhere")
	}
	data := block[le.Uint64(block[0x20:]):]
	if !bytes.HasPrefix(data, []byte("what is in it.")) || !bytes.HasSuffix(data, utf16le("DLC_08_Skin\x00")) {
		t.Error("contents")
	}
	if _, err := addPacks(out, packNames); err == nil {
		t.Error("added twice")
	}
	for n := range in[:len(in)-14] {
		if _, err := addPacks(in[:n], packNames); err == nil {
			t.Error("accepted a cut file", n)
		}
	}
}

// The look and the packs share one file, and each one comes and goes without touching the other.
func TestVisualAndPacks(t *testing.T) {
	game := t.TempDir()
	path := filepath.Join(game, visualPak)
	if err := writePak(filepath.Join(game, mainPak), []file{{packsScene, packScene(2)}}); err != nil {
		t.Fatal(err)
	}
	check := func(step string, err error, visual, packs bool) {
		t.Helper()
		v, p, other := inside(game)
		if err != nil || v != visual || p != packs || other || exists(path) != (visual || packs) {
			t.Error(step, err, v, p, other)
		}
		if !visual && !packs {
			return
		}
		note := filepath.Join(game, visualMarker) // the same answer in a folder copied without the note
		b, _ := os.ReadFile(note)
		os.Remove(note)
		if v, p, other := inside(game); v != visual || p != packs || other {
			t.Error(step, "without the note:", v, p, other)
		}
		os.WriteFile(note, b, 0o644)
	}
	check("packs", Refresh(game, true), false, true)
	check("and the look", AddVisual(game), true, true)
	a, err := pak.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	e, ok := a.ByID(packsScene)
	got, err := a.Read(e, 0)
	a.Close()
	if want, _ := addPacks(packScene(2), packNames); !ok || err != nil || !bytes.Equal(got, want) {
		t.Error("the packs are not in the file", err)
	}
	check("look out", RemoveVisual(game), false, true)
	check("look back", AddVisual(game), true, true)
	check("packs out", Refresh(game, false), true, false)
	check("all out", RemoveAdded(game), false, false)
}

// With RENASCIDO_JOGO=<game folder>, reads the real scene. Nothing is written there.
func TestRealPacks(t *testing.T) {
	game := os.Getenv("RENASCIDO_JOGO")
	if game == "" {
		t.Skip("RENASCIDO_JOGO not set")
	}
	b, err := packsFile(game)
	if err != nil {
		t.Fatal(err)
	}
	if n := binary.LittleEndian.Uint32(b[4:]); n != 10 {
		t.Error("objects:", n)
	}
}

func TestAddPacksRejectsOverflowingBlock(t *testing.T) {
	le := binary.LittleEndian
	in := packScene(1)
	at := le.Uint64(in[0x38:])
	block := in[at:]
	le.PutUint64(block[0x18:], ^uint64(0)>>1) // kindsAt
	le.PutUint32(block[12:], 1)               // kinds
	le.PutUint64(block[0x20:], 0)             // body
	if _, err := addPacks(in, packNames); err == nil {
		t.Fatal("accepted overflowing kinds offsets")
	}
}
