package setup

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"

	"renascido/internal/pak"
)

// fakeTex makes a picture like the game's, with something in every block.
func fakeTex(w, h, format, sizes int) []byte {
	le := binary.LittleEndian
	block := 16
	if format == texBC1 {
		block = 8
	}
	b := make([]byte, texHead+16*sizes)
	le.PutUint16(b[8:], uint16(w))
	le.PutUint16(b[10:], uint16(h))
	b[15] = byte(sizes << 4)
	le.PutUint32(b[16:], uint32(format))
	for s := 0; s < sizes; s++ {
		bw, bh := max(1, (w>>s+3)/4), max(1, (h>>s+3)/4)
		le.PutUint64(b[texHead+16*s:], uint64(len(b)))
		le.PutUint32(b[texHead+8+16*s:], uint32(bw*block))
		le.PutUint32(b[texHead+12+16*s:], uint32(bw*bh*block))
		from := len(b)
		b = append(b, make([]byte, bw*bh*block)...)
		for i := from; i < len(b); i++ {
			b[i] = byte(i*7 + i>>9 + s) // blocks of every kind
		}
	}
	return b
}

type fakeMessage struct {
	name  string
	texts map[int]string // by language; the others say "outro idioma"
}

// fakeTexts makes a file of texts like the game's.
func fakeTexts(msgs ...fakeMessage) []byte {
	le := binary.LittleEndian
	const langs = 12
	entry := 40 + langs*8
	langsAt := 72 + len(msgs)*8
	first := langsAt + langs*4
	start := first + len(msgs)*entry
	b := make([]byte, start)
	le.PutUint32(b, 17)
	copy(b[4:], "GMSG")
	le.PutUint32(b[16:], uint32(len(msgs)))
	le.PutUint32(b[24:], langs)
	le.PutUint64(b[32:], uint64(start))
	le.PutUint64(b[48:], uint64(langsAt))
	for l := 0; l < langs; l++ {
		le.PutUint32(b[langsAt+l*4:], uint32(l))
	}
	text := func(s string) uint64 {
		at := uint64(len(b))
		for _, c := range utf16.Encode([]rune(s)) {
			b = le.AppendUint16(b, c)
		}
		b = append(b, 0, 0)
		return at
	}
	for i, m := range msgs {
		at := first + i*entry
		le.PutUint64(b[72+i*8:], uint64(at))
		name := text(m.name) // text makes b grow: first the text, then where it is written
		le.PutUint64(b[at+24:], name)
		for l := 0; l < langs; l++ {
			t, ok := m.texts[l]
			if !ok {
				t = "outro idioma"
			}
			where := text(t)
			le.PutUint64(b[at+40+l*8:], where)
		}
	}
	scramble(b, start)
	return b
}

// readTexts gives the texts of a file by the name of the message.
func readTexts(t *testing.T, raw []byte) map[string][]string {
	t.Helper()
	le := binary.LittleEndian
	b := append([]byte(nil), raw...)
	unscramble(b, int(le.Uint64(b[32:])))
	text := func(at uint64) string {
		var u []uint16
		for ; le.Uint16(b[at:]) != 0; at += 2 {
			u = append(u, le.Uint16(b[at:]))
		}
		return string(utf16.Decode(u))
	}
	out := map[string][]string{}
	langs := int(le.Uint32(b[24:]))
	for i := 0; i < int(le.Uint32(b[16:])); i++ {
		at := le.Uint64(b[72+i*8:])
		name := text(le.Uint64(b[at+24:]))
		for l := 0; l < langs; l++ {
			out[name] = append(out[name], text(le.Uint64(b[at+40+uint64(l)*8:])))
		}
	}
	return out
}

func both(en, pt string) map[int]string { return map[int]string{textEnglish: en, textPortuguese: pt} }

// fakeGame puts in dir an archive like the game's, with the files our look is made from and any others given.
func fakeGame(t testing.TB, dir string, more ...file) {
	t.Helper()
	ids := lookIDs()
	files := []file{
		{ids[0], fakeTex(titleW, titleH, texBC7, 1)}, {ids[1], fakeTex(titleW, titleH, texBC7, 1)},
		{ids[2], fakeTex(1920, 1080, texBC1, 1)}, {ids[3], fakeTex(1920, 1080, texBC1, 1)},
		{ids[4], fakeTex(1920, 1080, texBC1, 1)}, {ids[5], fakeTex(2368, 1332, texBC1, 1)},
		{ids[6], fakeTex(2048, 2048, texBC7, 2)}, {ids[7], fakeTex(2048, 2048, texBC7, 2)},
		{ids[8], fakeTex(2048, 2048, texBC7, 9)},
		{ids[9], fakeTexts(fakeMessage{"Msg_Loading_Animation", both("Loading...", "Carregando...")},
			fakeMessage{"Msg_LoadingTip_General_001", both("One line.", "Uma linha.")},
			fakeMessage{"Msg_LoadingTip_Tutorial_001", both("One\nTwo\nThree", "Um\nDois\nTrês")},
			fakeMessage{"Msg_LoadingTip_DeathMatch_001", both("1\n2\n3\n4", "Só uma")},
			fakeMessage{"Msg_LoadingTip_DeathMatch_002", both("Rejected", "Recusado")},
			fakeMessage{"Msg_LoadingTip_Map_RPD", both("R.P.D.", "R.P.D.")})},
		{ids[10], fakeTexts(fakeMessage{"Msg_Lobby_Exit_Dialog", both("Quit?", "Sair?")})},
		{ids[11], fakeTexts(fakeMessage{"Msg_UpdateInfo_Title", both("News", "Novidades")}, fakeMessage{"Msg_Other", both("Stays", "Fica")})},
		{ids[12], fakeTexts(fakeMessage{"Msg_UpdateInfo_TU3", both("a", "b")}, fakeMessage{"Msg_UpdateInfo_TU3_A", both("c", "d")})},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writePak(filepath.Join(dir, mainPak), append(files, more...)); err != nil {
		t.Fatal(err)
	}
}

func TestChangeTexts(t *testing.T) {
	game := t.TempDir()
	fakeGame(t, game)
	files, err := makeLook(game)
	if err != nil {
		t.Fatal(err)
	}
	got := readTexts(t, files[9].data)
	for name, want := range map[string][2]string{
		"Msg_Loading_Animation":         {"Reviving...", "Renascendo..."},
		"Msg_LoadingTip_General_001":    {"One line.\r\n\r\n" + red(tipLines[0][0]), "Uma linha.\r\n\r\n" + red(tipLines[0][1])},
		"Msg_LoadingTip_Tutorial_001":   {"One\nTwo\nThree\r\n" + red(tipLines[1][0]), "Um\nDois\nTrês\r\n" + red(tipLines[1][1])},
		"Msg_LoadingTip_DeathMatch_001": {"1\n2\n3\n4", "Só uma\r\n\r\n" + red(tipLines[2][1])}, // no room in English
		"Msg_LoadingTip_DeathMatch_002": {"Rejected", "Recusado"},
		"Msg_LoadingTip_Map_RPD":        {"R.P.D.", "R.P.D."},
	} {
		if g := got[name]; len(g) != 12 || g[textEnglish] != want[0] || g[textPortuguese] != want[1] || g[0] != "outro idioma" || g[11] != "outro idioma" {
			t.Errorf("%s: %q", name, g)
		}
	}
	if g := readTexts(t, files[11].data); g["Msg_UpdateInfo_Title"][textPortuguese] != "Boas-vindas ao RE:NASCIDO" || g["Msg_Other"][textEnglish] != "Stays" {
		t.Error(g)
	}
	if g := readTexts(t, files[12].data); g["Msg_UpdateInfo_TU3"][textEnglish] != textBack[0] || g["Msg_UpdateInfo_TU3_A"][textPortuguese] != textBack[1] {
		t.Error(g)
	}
	// A file without the message we change, or that is not of texts, is one we do not know.
	if _, err := changeTexts(fakeTexts(fakeMessage{"Msg_Other", nil}), textFiles[0].swaps); err == nil {
		t.Error("changed a file without the message")
	}
	for _, bad := range [][]byte{nil, []byte("GMSG"), make([]byte, 100), files[9].data[:80]} {
		if _, err := changeTexts(bad, textFiles[0].swaps); err == nil {
			t.Error("took a broken file")
		}
	}
}

func TestMakeLook(t *testing.T) {
	game := t.TempDir()
	fakeGame(t, game)
	p, err := pak.Open(filepath.Join(game, mainPak))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	files, err := makeLook(game)
	if err != nil || len(files) != 13 {
		t.Fatal(err, len(files))
	}
	parts, _ := brand()
	for i, f := range files[:9] {
		e, _ := p.ByID(f.id)
		was, _ := p.Read(e, 0)
		if f.id != lookIDs()[i] || len(was) != len(f.data) || bytes.Equal(was, f.data) {
			t.Fatal("picture", i, "has another size, or did not change")
		}
		switch {
		case i < 2: // the header of the game, then our logo
			if !bytes.Equal(f.data[:56], was[:56]) || !bytes.Equal(f.data[56:], parts.title) {
				t.Error("title", i)
			}
		case i < 6: // only the blocks under the logo change: at the top, on the right
			w, h, _, _ := texSize(was)
			half := 56 + (h/8)*(w/4)*8
			for row := 0; row < h/4; row++ {
				at := 56 + row*(w/4)*8
				if !bytes.Equal(f.data[at:at+(w/8)*8], was[at:at+(w/8)*8]) {
					t.Fatal("loading", i, "changed on the left, row", row)
				}
			}
			if !bytes.Equal(f.data[half:], was[half:]) || !bytes.Equal(f.data[:56], was[:56]) {
				t.Error("loading", i, "changed in the lower half or in the header")
			}
		default: // every size of the picture gets the logo
			_, _, _, sizes := texSize(was)
			le := binary.LittleEndian
			if !bytes.Equal(f.data[:texHead+16*sizes], was[:texHead+16*sizes]) {
				t.Error("result", i, "header")
			}
			for s := 0; s < sizes; s++ {
				from := le.Uint64(was[texHead+16*s:])
				to := from + uint64(le.Uint32(was[texHead+12+16*s:]))
				if bytes.Equal(f.data[from:to], was[from:to]) {
					t.Error("result", i, "size", s, "did not get the logo")
				}
			}
		}
	}
	again, err := makeLook(game)
	for i := range files {
		if err != nil || !bytes.Equal(files[i].data, again[i].data) {
			t.Fatal("not the same twice", i, err)
		}
	}
}

// A game with files we do not know gives no look, and the packs go in the same.
func TestNoLook(t *testing.T) {
	for name, change := range map[string]func(dir string){
		"no archive":     func(dir string) { os.Remove(filepath.Join(dir, mainPak)) },
		"not an archive": func(dir string) { os.WriteFile(filepath.Join(dir, mainPak), []byte("x"), 0o644) },
		"one file missing": func(dir string) {
			writePak(filepath.Join(dir, mainPak), []file{{lookIDs()[0], fakeTex(titleW, titleH, texBC7, 1)}})
		},
		"another size": func(dir string) {
			b, _ := os.ReadFile(filepath.Join(dir, mainPak))
			at := bytes.Index(b, fakeTex(1920, 1080, texBC1, 1)[:20])
			b[at+8]++ // the first loading screen says it is wider than it is
			os.WriteFile(filepath.Join(dir, mainPak), b, 0o644)
		},
		"cut short": func(dir string) {
			tex := fakeTex(2048, 2048, texBC7, 2)
			var files []file
			for i, id := range lookIDs() {
				files = append(files, file{id, tex[:len(tex)-i*1000]})
			}
			writePak(filepath.Join(dir, mainPak), files)
		},
	} {
		game := t.TempDir()
		fakeGame(t, game)
		change(game)
		if _, err := makeLook(game); err != ErrNoLook {
			t.Error(name, err)
		}
		if err := AddVisual(game); err != ErrNoLook || HasVisual(game) || exists(filepath.Join(game, visualPak)) {
			t.Error(name, "AddVisual:", err)
		}
	}
	game := t.TempDir()
	fakeGame(t, game, file{packsScene, packScene(2)})
	if err := AddVisual(game); err != nil {
		t.Fatal(err)
	}
	// The game changes under a look that needs making again: the look goes, the packs come.
	os.WriteFile(filepath.Join(game, visualMarker), []byte(visualNote+"0.\r\n"), 0o644)
	writePak(filepath.Join(game, mainPak), []file{{packsScene, packScene(2)}})
	if err := Refresh(game, AllPacks); err != nil {
		t.Fatal(err)
	}
	if v, packs, other := inside(game); v || packs != AllPacks || other {
		t.Error("after the game changed:", v, packs, other)
	}
}

// Blocks of every kind, right or not, are read without stopping the program.
func TestBlocks(t *testing.T) {
	var in [16]byte
	for i := 0; i < 200000; i++ {
		binary.LittleEndian.PutUint64(in[:], uint64(i)*0x9e3779b97f4a7c15)
		binary.LittleEndian.PutUint64(in[8:], uint64(i)*0xc2b2ae3d27d4eb4f+uint64(i>>3))
		decodeBC7Block(in[:])
	}
	// What we write, the game reads back close to what went in.
	for _, kind := range []func(i, c int) int{
		func(i, c int) int { return 40 + i*9 + c*20 },  // a slope
		func(i, c int) int { return 200 },              // one colour
		func(i, c int) int { return (i%2)*180 + c*10 }, // two colours
	} {
		var b [64]byte
		for i := 0; i < 16; i++ {
			for c := 0; c < 4; c++ {
				b[i*4+c] = byte(kind(i, c))
			}
		}
		e7, e1 := encodeBC7(&b), encodeBC1(&b)
		for name, got := range map[string][]byte{"BC7": decodeBC7(e7[:], 4, 4, 16), "BC1": decodeBC1(e1[:], 4, 4)} {
			for i := range got {
				far := 8
				if name == "BC1" {
					far = 24 // four colours a block, and no alpha
				}
				if d := int(got[i]) - int(b[i]); (d > far || d < -far) && (name == "BC7" || i%4 != 3) {
					t.Fatalf("%s: pixel %d channel %d is %d, was %d", name, i/4, i%4, got[i], b[i])
				}
			}
		}
	}
}

// With RENASCIDO_JOGO=<game folder>, makes the look out of the real game. Nothing is written there. Every copy of
// the game has the same files, so what comes out is known to the byte.
func TestLookOfTheRealGame(t *testing.T) {
	game := os.Getenv("RENASCIDO_JOGO")
	if game == "" {
		t.Skip("RENASCIDO_JOGO is not set")
	}
	files, err := makeLook(game)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.New()
	for _, f := range files {
		sum.Write(f.data)
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != realLook {
		t.Error("the look made from the real game changed:", got)
	}
}

// realLook changes when brand.bin.gz or the way the look is made changes: then see the screens in the game again.
const realLook = "374a934f0164029b3ffafd88102aba2ecc29181d8a384ce942044d95d358fcd9"
