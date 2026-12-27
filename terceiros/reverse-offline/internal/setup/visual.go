package setup

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"reverse-offline/internal/pak"
)

// What we add inside the game: our logo and menu, and the Premium Pass with the packs. It is one new file next to the
// originals, with the name the game looks for, and a note that says it is ours. No original file changes, and only what
// has the note is ever taken away.

//go:embed logo.pak.gz
var visualGz []byte

const (
	visualVersion = "8" // changes only with logo.pak.gz
	packsVersion  = "1" // changes only with packs.go
	visualMarker  = "RE-NASCIDO-visual.txt"
	visualPak     = "re_chunk_000.pak.patch_001.pak"
	visualNote    = "Visual do RE:NASCIDO instalado aqui. Versão "
	packsNote     = "Passe Premium e pacotes liberados. Versão "
)

// ErrOtherMod: another mod uses the name our file needs. It is left alone.
var ErrOtherMod = errors.New("Já existe outro mod no lugar do visual do RE:NASCIDO, e eu não mexo nele. Continue sem o visual")

// inside tells what our file in the game folder has. other = the file there is not ours (or is corrupt).
// A marker alone is never trusted: the pak itself must contain only our files, with no duplicates.
func inside(game string) (visual, packs, other bool) {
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
	if l, err := logoPak(); err == nil {
		for _, e := range l {
			logo[e.id] = true
		}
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
// is, and puts the Premium Pass and the packs in, or takes them out.
func Refresh(game string, packs bool) error {
	if game == "" {
		return nil
	}
	visual, _, _ := inside(game)
	if note, err := os.ReadFile(filepath.Join(game, visualMarker)); err == nil && strings.Contains(string(note), visualNote) {
		visual = true // our note with the pak missing or empty: rebuild it
	}
	return put(game, visual, packs)
}

// RemoveAdded takes away everything we put in the game folder.
func RemoveAdded(game string) error { return put(game, false, false) }

// put makes our file in the game folder have what was asked, and nothing else.
func put(game string, visual, packs bool) error {
	path, note := filepath.Join(game, visualPak), filepath.Join(game, visualMarker)
	if _, _, other := inside(game); other {
		if !visual && !packs {
			return nil
		}
		return ErrOtherMod
	}
	if !visual && !packs {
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
	if packs {
		want += packsNote + packsVersion + ".\r\n"
	}
	var files []file
	if visual {
		var err error
		if files, err = logoPak(); err != nil {
			return err
		}
	}
	if packs {
		scn, err := packsFile(game)
		if err != nil {
			return err
		}
		files = append(files, file{id: packsScene, data: scn})
	}
	if b, err := os.ReadFile(note); err == nil && string(b) == want && pakMatches(path, files) {
		return nil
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

// pakMatches says whether the archive has exactly these entry ids (our embedded files), no more and no fewer.
func pakMatches(path string, files []file) bool {
	p, err := pak.Open(path)
	if err != nil {
		return false
	}
	defer p.Close()
	if len(p.Entries) != len(files) {
		return false
	}
	want := map[uint64]int{}
	for _, f := range files {
		want[f.id]++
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

var logoDecoded = sync.OnceValues(func() ([]file, error) {
	z, err := gzip.NewReader(bytes.NewReader(visualGz))
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(z)
	if err != nil {
		return nil, err
	}
	var files []file
	le := binary.LittleEndian
	for i := 0; i < int(le.Uint32(b[8:])); i++ {
		e := b[pakHead+pakEntry*i:]
		from, n := le.Uint64(e[8:]), le.Uint64(e[16:])
		files = append(files, file{le.Uint64(e), b[from : from+n]})
	}
	return files, nil
})

// logoPak unpacks our look: the archive and the files in it. The shared slice has no spare capacity so callers can
// append to it without touching the cache.
func logoPak() ([]file, error) {
	files, err := logoDecoded()
	if err != nil {
		return nil, err
	}
	return files[:len(files):len(files)], nil
}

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
