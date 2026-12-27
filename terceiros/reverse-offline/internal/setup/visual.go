package setup

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Our logo and menu inside the game: one new file next to the originals, with the name the game looks for, and a note
// that says it is ours. No original file changes, and only what has the note is ever taken away.

//go:embed logo.pak.gz
var visualGz []byte

const (
	visualVersion = "8" // changes only with logo.pak.gz
	visualMarker  = "RE-NASCIDO-visual.txt"
	visualPak     = "re_chunk_000.pak.patch_001.pak"
	visualSize    = 21989788 // of logo.pak.gz unpacked, to know it in a folder that was copied without the note
	visualSize7   = 21993610 // the one before, to replace it
)

// ErrOtherMod: another mod uses the name our file needs. It is left alone.
var ErrOtherMod = errors.New("Já existe outro mod no lugar do visual do RE:NASCIDO, e eu não mexo nele. Continue sem o visual")

func ours(game string) bool { return exists(filepath.Join(game, visualMarker)) }

func hasVisual(game string) bool {
	if ours(game) {
		return true
	}
	fi, err := os.Stat(filepath.Join(game, visualPak))
	return err == nil && (fi.Size() == visualSize || fi.Size() == visualSize7)
}

// HasVisual tells whether our look is in the game folder.
func HasVisual(game string) bool { return game != "" && hasVisual(game) }

// AddVisual puts our look in the game folder, or updates it. The game must be closed.
func AddVisual(game string) error {
	pak, note := filepath.Join(game, visualPak), filepath.Join(game, visualMarker)
	if exists(pak) && !hasVisual(game) {
		return ErrOtherMod
	}
	if b, err := os.ReadFile(note); err == nil && strings.Contains(string(b), "Versão "+visualVersion+".") && exists(pak) {
		return nil
	}
	z, err := gzip.NewReader(bytes.NewReader(visualGz))
	if err != nil {
		return err
	}
	f, err := os.Create(pak + ".novo")
	if err != nil {
		return inFolder(err)
	}
	defer os.Remove(pak + ".novo") // not there any more when all went well
	_, err = io.Copy(f, z)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.WriteFile(note, []byte("Visual do RE:NASCIDO instalado aqui. Versão "+visualVersion+".\r\n"), 0o644)
	}
	if err == nil {
		err = os.Rename(pak+".novo", pak)
	}
	return inFolder(err)
}

// RefreshVisual replaces our look of an earlier version, right before the game opens. A folder without it stays as it is.
func RefreshVisual(game string) error {
	if game == "" || !hasVisual(game) {
		return nil
	}
	if fi, err := os.Stat(filepath.Join(game, visualPak)); err == nil && fi.Size() == visualSize {
		return nil
	}
	return AddVisual(game)
}

// RemoveVisual takes our look away. A file without our note was put there by the player, and stays.
func RemoveVisual(game string) error {
	if !ours(game) {
		return nil
	}
	for _, n := range []string{visualPak, visualMarker} {
		if err := os.Remove(filepath.Join(game, n)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return inFolder(err)
		}
	}
	return nil
}

func inFolder(err error) error {
	if errors.Is(err, os.ErrPermission) {
		return errors.New("O Windows não deixou gravar na pasta do jogo. Feche o jogo e tente de novo")
	}
	return err
}
