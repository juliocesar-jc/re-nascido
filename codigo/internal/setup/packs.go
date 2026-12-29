package setup

import (
	"bytes"
	"encoding/binary"
	"errors"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"renascido/internal/pak"
)

// The Premium Pass and the packs the store sold until the game was taken down. What is in them came with every copy of
// the game. All a purchase added was one tiny scene for each, with a component that tells the game "this pack is here",
// and the store does not hand those out any more. So we add these components to the scene that looks after the packs,
// which every copy has. It is made on this PC out of the player's own game, so we do not carry any of the game's files,
// and it goes next to the originals, in the same file as our look.

//
// The player chooses the Premium Pass and the packs one by one (Packs).

const packsScene = 0xb3049ca71017e3c9 // Scene/Contents/Extra/SCN_Contents_Extra.scn

// packNames are the names the game knows the packs by. The first is the Premium Pass.
var packNames = []string{"DLC_00_Pass", "DLC_01_Skin", "DLC_02_Skin", "DLC_03_Skin", "DLC_04_Skin", "DLC_05_Skin",
	"DLC_06_Skin", "DLC_07_Skin", "DLC_08_Skin"}

// Packs says what the game finds unlocked.
type Packs struct{ Pass, Skins bool }

// AllPacks is everything the store sold.
var AllPacks = Packs{true, true}

func (k Packs) any() bool { return k.Pass || k.Skins }

func (k Packs) names() (l []string) {
	if k.Pass {
		l = append(l, packNames[0])
	}
	if k.Skins {
		l = append(l, packNames[1:]...)
	}
	return l
}

// note is the line about them in our note, "" for none.
func (k Packs) note() string {
	switch k {
	case AllPacks:
		return packsNote
	case Packs{Pass: true}:
		return passNote
	case Packs{Skins: true}:
		return skinsNote
	}
	return ""
}

// packsIn tells which ones the file in the game folder has, by the note next to it. Without one it is everything, which
// is what versions before the choice put there.
func packsIn(note string) Packs {
	for _, k := range []Packs{{Pass: true}, {Skins: true}} {
		if strings.Contains(note, k.note()) {
			return k
		}
	}
	return AllPacks
}

// Kinds of things in a scene: the name's hash and the check code the game works out for each.
const (
	kindObject = 0x0ce8a1f8_c902a417 // via.GameObject
	kindPlace  = 0xb0cc69dd_dfac3046 // via.Transform
	kindPack   = 0x9a1ed525_c683c809 // app.village.ExtraContentsRegister
)

var errPacks = errors.New("Não achei o Passe Premium e os pacotes dentro dos arquivos do jogo")

// packsFile makes our copy of the scene that looks after the packs.
func packsFile(game string, which Packs) ([]byte, error) {
	p, err := pak.Open(filepath.Join(game, mainPak))
	if err != nil {
		return nil, err
	}
	defer p.Close()
	e, ok := p.ByID(packsScene)
	if !ok {
		return nil, errPacks
	}
	scn, err := p.Read(e, 0)
	if err != nil {
		return nil, err
	}
	return addPacks(scn, which.names())
}

// addPacks adds to a scene one object for each pack, with the component that has its name.
//
// A scene is a header, the tables of objects (32 bytes each) and folders (8 each), and a block "RSZ": its header, the list
// of what the tables point at, the kinds of everything in it (8 each) and the contents, one after another.
func addPacks(scn []byte, names []string) ([]byte, error) {
	le := binary.LittleEndian
	const head, object, folder, blockHead = 0x40, 32, 8, 0x30
	if len(scn) < head || string(scn[:4]) != "SCN\x00" {
		return nil, errPacks
	}
	objects64, folders64 := uint64(le.Uint32(scn[4:])), uint64(le.Uint32(scn[0xc:]))
	if objects64 > 100 || folders64 > 100 || le.Uint32(scn[8:])|le.Uint32(scn[0x10:])|le.Uint32(scn[0x14:]) != 0 {
		return nil, errPacks
	}
	objects, folders := int(objects64), int(folders64)
	tables := head + object*objects + folder*folders
	at64 := le.Uint64(scn[0x38:])
	if at64 < uint64(tables) || at64 > uint64(len(scn)-blockHead) {
		return nil, errPacks
	}
	at := int(at64)
	if string(scn[at:at+4]) != "RSZ\x00" || le.Uint32(scn[at+4:]) != 16 {
		return nil, errPacks // not the scene we know: it uses other files, which would have to move too
	}
	block := scn[at:]
	listed64, kinds64 := uint64(le.Uint32(block[8:])), uint64(le.Uint32(block[12:]))
	kindsAt64, body64 := le.Uint64(block[0x18:]), le.Uint64(block[0x20:])
	if listed64 > 1000 || kinds64 > 1000 || le.Uint32(block[16:]) != 0 || kindsAt64 < uint64(blockHead+4*listed64) ||
		kindsAt64 > uint64(len(block)) || kinds64 > uint64(len(block)) ||
		uint64(blockHead) > uint64(len(block)) || body64 > uint64(len(block)) || body64%16 != 0 {
		return nil, errPacks
	}
	if kindsAt64 > body64 || kinds64 > (uint64(len(block))-kindsAt64)/8 || body64 < kindsAt64+8*kinds64 {
		return nil, errPacks
	}
	listed, kinds := int(listed64), int(kinds64)
	kindsAt, body := int(kindsAt64), int(body64)
	if bytes.Contains(block[kindsAt:kindsAt+8*kinds], le.AppendUint64(nil, kindPack)) {
		return nil, errPacks // already there
	}

	list := bytes.Clone(block[blockHead : blockHead+4*listed])
	kind := bytes.Clone(block[kindsAt : kindsAt+8*kinds])
	data := bytes.Clone(block[body:])
	table := bytes.Clone(scn[head : head+object*objects])
	pad := func(b []byte, n int) []byte { return append(b, make([]byte, (n-len(b)%n)%n)...) }
	text := func(b []byte, s string) []byte {
		b = le.AppendUint32(pad(b, 4), uint32(len(s)+1))
		return append(b, utf16le(s+"\x00")...)
	}
	for i, name := range names {
		id := append([]byte("RE-NASCIDO pack"), byte(i)) // any 16 bytes that no other object has
		table = append(table, id...)
		for _, v := range []uint32{uint32(listed + 3*i), 0xffffffff, 2, 0xffffffff} { // its place, no parent, 2 components
			table = le.AppendUint32(table, v)
		}
		for j, k := range []uint64{kindObject, kindPlace, kindPack} {
			list = le.AppendUint32(list, uint32(kinds+3*i+j))
			kind = le.AppendUint64(kind, k)
		}
		data = text(data, name)
		data = append(text(data, ""), 1, 1)                                             // no tag; on and visible
		data = le.AppendUint32(pad(data, 4), 0xbf800000)                                // time runs as usual (-1)
		data = pad(data, 16)                                                            // where it is:
		data = append(data, make([]byte, 28)...)                                        // position 0, rotation 0 0 0
		for _, v := range []uint32{0x3f800000, 0x3f800000, 0x3f800000, 0x3f800000, 0} { // and 1, size 1 1 1
			data = le.AppendUint32(data, v)
		}
		data = append(text(data, ""), 0, 0) // attached to nothing
		data = append(data, 1)              // the component is on
		data = text(data, name)
	}

	out := append(bytes.Clone(scn[:head]), table...)
	out = append(out, scn[head+object*objects:tables]...)
	le.PutUint32(out[4:], uint32(objects+len(names)))
	le.PutUint64(out[0x18:], uint64(head+len(table)))
	out = pad(out, 16)
	for _, o := range []int{0x20, 0x28, 0x30, 0x38} { // the empty tables, and the block
		le.PutUint64(out[o:], uint64(len(out)))
	}
	b := append(bytes.Clone(block[:blockHead]), list...)
	le.PutUint32(b[8:], uint32(len(list)/4))
	le.PutUint32(b[12:], uint32(len(kind)/8))
	le.PutUint64(b[0x18:], uint64(len(b)))
	b = pad(append(b, kind...), 16)
	le.PutUint64(b[0x20:], uint64(len(b)))
	le.PutUint64(b[0x28:], uint64(len(b)))
	return append(append(out, b...), data...), nil
}

func utf16le(s string) (b []byte) {
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}
