package setup

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Where the game comes from: Steam, which finds and opens it, or a folder the player points at, whose program is
// opened directly. Nothing in that folder is changed by the panel, and the program is recognised by what is in it,
// because it may have any name.

// Values of the "source" setting. Unset = what the installer was told, else Steam.
const (
	SourceSteam    = "steam"
	SourceExternal = "external"
)

// Source is the choice in use. Exe is the game's program when External ("" = not chosen yet).
type Source struct {
	External bool
	Exe      string
}

// Choose resolves the saved setting.
func Choose(source, exe string) Source { return choose(source, exe, installerExe()) }

func choose(source, exe, fromInstaller string) Source {
	switch {
	case source == SourceExternal:
		return Source{External: true, Exe: exe}
	case source == "" && fromInstaller != "":
		return Source{External: true, Exe: fromInstaller}
	}
	return Source{}
}

// ExeName is the name of the game's process.
func (s Source) ExeName() string {
	if s.External && s.Exe != "" {
		return filepath.Base(s.Exe)
	}
	return gameExe
}

// Dir is the game folder.
func (s Source) Dir() (string, error) {
	switch {
	case !s.External:
		return GameDir()
	case s.Exe == "":
		return "", errors.New("Escolha a pasta onde o Resident Evil Re:Verse está.")
	case !exists(s.Exe):
		return "", errors.New("O jogo não está mais em " + s.Exe + ". Escolha a pasta de novo.")
	}
	return filepath.Dir(s.Exe), nil
}

// Launch opens the game pointed at the server on this PC.
func (s Source) Launch(port int) error {
	if !s.External {
		return LaunchGame(port)
	}
	dir, err := s.Dir()
	if err != nil {
		return err
	}
	cmd := exec.Command(s.Exe, ServerArg(port))
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// LaunchRemote opens the game pointed at a remote server (guest mode).
func (s Source) LaunchRemote(host string, port int) error {
	if !s.External {
		return errors.New("guest mode requires an external game source")
	}
	dir, err := s.Dir()
	if err != nil {
		return err
	}
	cmd := exec.Command(s.Exe, ServerArgRemote(host, port))
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

const mainPak = "re_chunk_000.pak"

// serverOption is the name of the game's own option that chooses the server, as it is inside the program (UTF-16).
// The other programs in the folder (the crash reporter) do not have it.
var serverOption = []byte("H\x00j\x00m\x00U\x00r\x00i\x00S\x00t\x00r\x00")

// FindExe recognises the game's program in a folder: Reverse.exe, or the one that has the server option in it.
func FindExe(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if !filepath.IsAbs(dir) || strings.HasPrefix(dir, `\\`) || strings.HasPrefix(dir, "//") {
		return "", errors.New("Escolha uma pasta deste PC.")
	}
	dir = filepath.Clean(dir)
	if !exists(filepath.Join(dir, mainPak)) {
		return "", errors.New("Esta não é a pasta do jogo: falta o arquivo " + mainPak + ". Escolha a pasta onde ele está.")
	}
	if p := filepath.Join(dir, gameExe); exists(p) {
		return p, nil
	}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if p := filepath.Join(dir, f.Name()); f.Type().IsRegular() && strings.EqualFold(filepath.Ext(p), ".exe") && fileHas(p, serverOption) {
			return p, nil
		}
	}
	return "", errors.New("Achei os arquivos do Re:Verse, mas nenhum programa que abra o jogo nesta pasta.")
}

// fileHas looks for want in a file without loading it whole.
func fileHas(path string, want []byte) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf, kept := make([]byte, 1<<20), 0
	for {
		n, err := io.ReadFull(f, buf[kept:])
		n += kept
		if bytes.Contains(buf[:n], want) {
			return true
		}
		if err != nil {
			return false
		}
		kept = copy(buf, buf[n-len(want)+1:n]) // it may be split between two reads
	}
}
