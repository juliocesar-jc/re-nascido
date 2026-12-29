package setup

import (
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// The program keeps itself in a folder of the player, with its settings next to it. The folder has a note that says it
// is ours; without it nothing there is ever deleted. It is the folder and the note earlier versions used, so their
// settings and lists are simply still there.

const (
	ProgramFile = "RE-Nascido.exe"
	programNote = "instalado-pelo-RE-NASCIDO.txt"
	licences    = "LICENSES.txt"
	oldLicences = "LICENCAS.txt"   // its name before 1.0.0
	keptSave    = "conta-guardada" // the player's own progress, kept by "Max out the account": never deleted
)

//go:embed LICENSES.txt
var licenceText []byte

// Installed tells whether dir is a folder this program was installed in.
func Installed(dir string) bool { return exists(filepath.Join(dir, programNote)) }

// place puts the program and its note in dir. The one that was there must not be running.
func place(exe, dir string) error {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !Installed(dir) && e.Name() != keptSave {
			return errors.New("A pasta " + dir + " já tem outras coisas dentro, e eu não mexo nela.")
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, programNote), []byte("Esta pasta foi criada pelo RE:NASCIDO. Para remover, use Opções, Sistema, Remover o RE:NASCIDO.\r\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, licences), licenceText, 0o644); err != nil {
		return err
	}
	os.Remove(filepath.Join(dir, oldLicences))
	dst := filepath.Join(dir, ProgramFile)
	if err := copyFile(exe, dst+".novo"); err != nil {
		os.Remove(dst + ".novo")
		return err
	}
	if err := os.Rename(dst+".novo", dst); err != nil {
		os.Remove(dst + ".novo")
		return err
	}
	return nil
}

// Sweep deletes what the program made in dir, and dir itself if nothing else is left.
func Sweep(dir string) error {
	if !filepath.IsAbs(dir) || !Installed(dir) {
		return errors.New("not a folder of ours")
	}
	exe := filepath.Join(dir, ProgramFile)
	if err := os.Remove(exe); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err // still closing
	}
	for _, n := range []string{"config", "data", "logs", "atualizacao", licences, oldLicences, ProgramFile + ".novo", programNote} {
		if err := os.RemoveAll(filepath.Join(dir, n)); err != nil {
			return err
		}
	}
	os.Remove(dir) // fails, as it should, when the player has something there
	return nil
}

func samePath(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }
