package setup

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func fakePlaces() []byte {
	le := binary.LittleEndian
	b := make([]byte, placesAt+215*placeSize)
	copy(b, ".SVU")
	for i, v := range []uint32{placesXbox, 0, placesPS, placesXbox, 4, 211} {
		le.PutUint32(b[placesKinds+4*i:], v)
	}
	for i := range 215 {
		p := b[placesAt+i*placeSize:]
		le.PutUint32(p[16:], math.Float32bits(1))
		le.PutUint32(p[20:], math.Float32bits(1))
		if i >= 211 {
			p[24] = 2
		} else if i >= placesXbox {
			p[24] = 1
		}
	}
	return b
}

// The buttons of PlayStation come next to those of the Xbox, which stay as they were, and so does everything of others.
func TestPadIcons(t *testing.T) {
	game := t.TempDir()
	xbox := fakeTex(iconsSide, iconsSide, texBC7, 1)
	places := fakePlaces()
	fakeGame(t, game, file{packsScene, packScene(2)}, file{iconsPicture, xbox}, file{iconsPlaces, places})
	path := filepath.Join(game, iconsPak)
	if HasPadIcons(game) {
		t.Error("before")
	}
	if err := Refresh(game, AllPacks); err != nil || !HasPadIcons(game) {
		t.Fatal(err, HasPadIcons(game))
	}
	both := iconsIn(game)[0].data
	const head, size = texHead + 16, iconsSide * iconsSide
	if w, h, _, _ := texSize(both); w != iconsSide || h != 2*iconsSide || len(both) != head+2*size {
		t.Fatal("not two pictures", w, h, len(both))
	}
	if !bytes.Equal(both[head:head+size], xbox[head:]) {
		t.Error("the buttons of the Xbox changed")
	}
	got := append(bytes.Clone(xbox[:head]), both[head+size:]...)
	where := iconsIn(game)[1].data
	for _, c := range []struct {
		place       int
		top, bottom float32
	}{{0, 0, .5}, {168, 0, .5}, {169, .5, 1}, {210, .5, 1}} {
		p := where[placesAt+c.place*placeSize:]
		v := func(at int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(p[at:])) }
		if v(8) != 0 || v(12) != c.top || v(16) != 1 || v(20) != c.bottom || p[24] != 0 {
			t.Error("place", c, v(12), v(20), p[24])
		}
	}
	if p := where[placesAt+211*placeSize:]; !bytes.Equal(p, places[placesAt+211*placeSize:]) {
		t.Error("the places of other controllers changed")
	}
	// Only the places of buttons change; the keys of the keyboard are the player's own.
	changed := map[[2]int]bool{}
	for _, i := range psIcons {
		changed[[2]int{i.x, i.y}] = true
	}
	const row = iconsSide * 4
	for y := range 13 {
		for x := range 13 {
			at := texHead + 16 + y*20*row + x*iconSize*4
			same := true
			for l := range 20 {
				same = same && bytes.Equal(got[at+l*row:at+l*row+iconSize*4], xbox[at+l*row:at+l*row+iconSize*4])
			}
			if same == changed[[2]int{x, y}] {
				t.Error("place", x, y, "the same:", same)
			}
		}
	}
	st, _ := os.Stat(path)
	if err := Refresh(game, AllPacks); err != nil {
		t.Error(err)
	}
	if now, _ := os.Stat(path); !now.ModTime().Equal(st.ModTime()) {
		t.Error("written again with nothing new")
	}
	if v, packs, other := inside(game); v || packs != AllPacks || other {
		t.Error("the other archive:", v, packs, other)
	}
	if err := RemoveAdded(game); err != nil || exists(path) {
		t.Error("stayed behind", err)
	}
	writePak(path, []file{{1, []byte("the mod of someone else")}})
	Refresh(game, AllPacks)
	if err := RemoveAdded(game); err != nil || !exists(path) || HasPadIcons(game) {
		t.Error("touched what is not ours", err)
	}
	os.Remove(path)
	fakeGame(t, game, file{packsScene, packScene(2)}) // a game without the picture we know
	if err := Refresh(game, AllPacks); err != nil || exists(path) || HasPadIcons(game) {
		t.Error("a game we do not know", err)
	}
}
