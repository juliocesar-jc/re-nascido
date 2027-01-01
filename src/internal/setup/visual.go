package setup

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"renascido/internal/pak"
)

// What we add inside the game: our logo and menu, and the Premium Pass with the packs. It is one new file next to the
// originals, with the name the game looks for, and a note that says it is ours. No original file changes, and only what
// has the note is ever taken away. Both are made on this PC out of the player's own game (visualmake.go, packs.go).

const (
	visualVersion = "9" // changes with what visualmake.go and visualtext.go make
	packsVersion  = "1" // changes only with packs.go
	visualMarker  = "RE-NASCIDO-visual.txt"
	visualPak     = "re_chunk_000.pak.patch_001.pak"
	visualNote    = "Visual do RE:NASCIDO instalado aqui. Versão "
	packsNote     = "Passe Premium e pacotes liberados. Versão "
	passNote      = "Só o Passe Premium liberado. Versão "
	skinsNote     = "Só os pacotes liberados. Versão "
)

// ErrOtherMod: another mod uses the name our file needs. It is left alone.
var ErrOtherMod = errors.New("Já existe outro mod no lugar do visual do RE:NASCIDO, e eu não mexo nele. Continue sem o visual")

// inside tells what our file in the game folder has. other = the file there is not ours (or is corrupt).
// A marker alone is never trusted: the pak itself must contain only our files, with no duplicates.
func inside(game string) (visual bool, packs Packs, other bool) {
	visual, has, other := contents(game)
	if has {
		b, _ := os.ReadFile(filepath.Join(game, visualMarker))
		packs = packsIn(string(b))
	}
	return visual, packs, other
}

func contents(game string) (visual, packs, other bool) {
	path, note := filepath.Join(game, visualPak), filepath.Join(game, visualMarker)
	if !exists(path) {
		return false, false, false
	}
	p, err := pak.Open(path)
	if err != nil {
		return false, false, true
	}
	defer p.Close()
	logo := map[uint64]bool{}
	for _, id := range lookIDs() {
		logo[id] = true
	}
	seen := map[uint64]bool{}
	found := 0
	for _, e := range p.Entries {
		id := uint64(e.HashUpper)<<32 | uint64(e.HashLower)
		if seen[id] {
			return false, false, true
		}
		seen[id] = true
		switch {
		case id == packsScene:
			packs = true
		case logo[id]:
			found++
		default:
			return false, false, true
		}
	}
	visual = found > 0
	if !visual && !packs {
		if _, err := os.Stat(note); err != nil {
			return false, false, true // an empty foreign patch pak with no note is not ours
		}
	}
	return visual, packs, false
}

// HasVisual tells whether our look is in the game folder.
func HasVisual(game string) bool {
	if game == "" {
		return false
	}
	v, _, _ := inside(game)
	return v
}

// AddVisual puts our look in the game folder, or updates it. The game must be closed.
func AddVisual(game string) error {
	_, packs, _ := inside(game)
	return put(game, true, packs)
}

// RemoveVisual takes our look away. A file that is not ours was put there by the player, and stays.
func RemoveVisual(game string) error {
	_, packs, _ := inside(game)
	return put(game, false, packs)
}

// Refresh runs right before the game opens: it replaces a look of an earlier version, leaving a folder without it as it
// is, and puts in the Premium Pass and the packs that were chosen, and takes out the others. A game whose files we cannot make the look from
// goes on without the look: the packs do not wait for it.
func Refresh(game string, packs Packs) error {
	if game == "" {
		return nil
	}
	visual, _, _ := inside(game)
	if note, err := os.ReadFile(filepath.Join(game, visualMarker)); err == nil && strings.Contains(string(note), visualNote) {
		visual = true // our note with the pak missing or empty: rebuild it
	}
	err := put(game, visual, packs)
	if errors.Is(err, ErrNoLook) {
		err = put(game, false, packs)
	}
	putPadIcons(game) // without them the game keeps the buttons of the Xbox
	return err
}

// RemoveAdded takes away everything we put in the game folder.
func RemoveAdded(game string) error {
	err := put(game, false, Packs{})
	return errors.Join(err, inFolder(dropPadIcons(game)))
}

// put makes our file in the game folder have what was asked, and nothing else.
func put(game string, visual bool, packs Packs) error {
	path, note := filepath.Join(game, visualPak), filepath.Join(game, visualMarker)
	if _, _, other := inside(game); other {
		if !visual && !packs.any() {
			return nil
		}
		return ErrOtherMod
	}
	if !visual && !packs.any() {
		for _, n := range []string{path, note} {
			if err := os.Remove(n); err != nil && !errors.Is(err, os.ErrNotExist) {
				return inFolder(err)
			}
		}
		return nil
	}
	want := ""
	if visual {
		want += visualNote + visualVersion + ".\r\n"
	}
	if packs.any() {
		want += packs.note() + packsVersion + ".\r\n"
	}
	var ids []uint64
	if visual {
		ids = append(ids, lookIDs()...)
	}
	if packs.any() {
		ids = append(ids, packsScene)
	}
	if b, err := os.ReadFile(note); err == nil && string(b) == want && pakHas(path, ids) {
		return nil // already there: making the look again takes a moment, so only when something changed
	}
	var files []file
	if visual {
		var err error
		if files, err = makeLook(game); err != nil {
			return err
		}
	}
	if packs.any() {
		scn, err := packsFile(game, packs)
		if err != nil {
			return err
		}
		files = append(files, file{id: packsScene, data: scn})
	}
	if err := writePak(path+".novo", files); err != nil {
		os.Remove(path + ".novo")
		return inFolder(err)
	}
	// Put the pak in place before the marker that describes it: a failed swap must never look installed.
	if err := os.Rename(path+".novo", path); err != nil {
		os.Remove(path + ".novo")
		return inFolder(err)
	}
	err := os.WriteFile(note+".novo", []byte(want), 0o644)
	if err == nil {
		err = os.Rename(note+".novo", note)
	}
	os.Remove(note + ".novo")
	return inFolder(err)
}

// pakHas says whether the archive has exactly these files, no more and no fewer.
func pakHas(path string, ids []uint64) bool {
	p, err := pak.Open(path)
	if err != nil {
		return false
	}
	defer p.Close()
	if len(p.Entries) != len(ids) {
		return false
	}
	want := map[uint64]int{}
	for _, id := range ids {
		want[id]++
	}
	for _, e := range p.Entries {
		id := uint64(e.HashUpper)<<32 | uint64(e.HashLower)
		if want[id] == 0 {
			return false
		}
		want[id]--
	}
	return true
}

// file is one file to put in our archive, stored as it is.
type file struct {
	id   uint64
	data []byte
}

const pakHead, pakEntry = 16, 48 // sizes in a KPKA v4 archive

// writePak writes an archive of the kind the game reads.
func writePak(path string, files []file) error {
	le := binary.LittleEndian
	head := le.AppendUint32([]byte("KPKA\x04\x00\x00\x00"), uint32(len(files)))
	head = le.AppendUint32(head, 0)
	at := uint64(pakHead + pakEntry*len(files))
	for _, f := range files {
		n := uint64(len(f.data))
		for _, v := range []uint64{f.id, at, n, n, 0, 0} {
			head = le.AppendUint64(head, v)
		}
		at += n
	}
	w, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = w.Write(head)
	for _, f := range files {
		if err == nil {
			_, err = w.Write(f.data)
		}
	}
	if e := w.Close(); err == nil {
		err = e
	}
	return err
}

func inFolder(err error) error {
	if errors.Is(err, os.ErrPermission) {
		return errors.New("O Windows não deixou gravar na pasta do jogo. Feche o jogo e tente de novo")
	}
	return err
}
