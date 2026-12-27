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

// inside tells what our file in the game folder has. other = the file there is not ours.
func inside(game string) (visual, packs, other bool) {
	if note, err := os.ReadFile(filepath.Join(game, visualMarker)); err == nil {
		s := string(note)
		packs = strings.Contains(s, packsNote)
		return !packs || strings.Contains(s, visualNote), packs, false
	}
	path := filepath.Join(game, visualPak)
	if !exists(path) {
		return false, false, false
	}
	// A folder copied without the note: the file is ours when it has all of our files and nothing else.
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
	found := 0
	for _, e := range p.Entries {
		switch id := uint64(e.HashUpper)<<32 | uint64(e.HashLower); {
		case id == packsScene:
			packs = true
		case logo[id]:
			found++
		default:
			return false, false, true
		}
	}
	visual = found > 0
	return visual, packs, visual && found != len(logo) || !visual && !packs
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
	if b, err := os.ReadFile(note); err == nil && string(b) == want && exists(path) {
		return nil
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
	err := writePak(path+".novo", files)
	defer os.Remove(path + ".novo") // not there any more when all went well
	if err == nil {
		err = os.WriteFile(note, []byte(want), 0o644)
	}
	if err == nil {
		err = os.Rename(path+".novo", path)
	}
	return inFolder(err)
}

// file is one file to put in our archive, stored as it is.
type file struct {
	id   uint64
	data []byte
}

const pakHead, pakEntry = 16, 48 // sizes in a KPKA v4 archive

// logoPak unpacks our look: the archive and the files in it.
func logoPak() ([]file, error) {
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
