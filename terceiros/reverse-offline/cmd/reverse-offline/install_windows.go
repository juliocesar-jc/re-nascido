package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"reverse-offline/internal/launcher"
	"reverse-offline/internal/panel"
	"reverse-offline/internal/setup"
	"reverse-offline/internal/update"
)

// The download is one file. Opened from anywhere, it puts itself in its folder (see internal/setup), takes the place
// of an older one there and opens the installed copy, which is the launcher.

// spoken is the language of the messages here: the one of Windows, until what the player chose is known.
var spoken = launcher.Language("")

func say(text string) string { return launcher.Translate(spoken, text) }

func fail(text string) {
	launcher.Alert(say(text))
	os.Exit(1)
}

// remover is the copy of this program that takes away the folder of the installed one.
func remover() string { return filepath.Join(os.TempDir(), "RE-NASCIDO-remover.exe") }

// installSelf never returns.
func installSelf(port int) {
	installed := filepath.Join(setup.ProgramDir(), setup.ProgramFile)
	have := setup.InstalledVersion()
	if have != "" && (update.Newer(have, update.Version) || have == update.Version && panel.Running(port)) {
		open(installed)
	}
	if panel.Running(port) && !panel.RemoteQuit(port) { // in a match, or a version that cannot be asked
		fail("O RE:NASCIDO está aberto.\n\nFeche ele e abra este arquivo de novo.")
	}
	exe, err := os.Executable()
	if err == nil {
		installed, err = setup.InstallSelf(exe, update.Version, time.Minute) // the firewall helper of 1.0.0 RC stays a while after it
	}
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			fail("Não consegui instalar: o Windows não deixou gravar na pasta do RE:NASCIDO.\n\nFeche o RE:NASCIDO e abra este arquivo de novo.")
		}
		fail("Não consegui instalar.\n\n" + err.Error())
	}
	open(installed)
}

func open(exe string) {
	if err := setup.Open(exe); err != nil {
		fail("O RE:NASCIDO não abriu.\n\n" + err.Error())
	}
	os.Exit(0)
}

// removeFromWindows is the button in "Installed apps".
func removeFromWindows(port int, p *panel.Panel) {
	spoken = p.Language()
	if !launcher.Confirm(say("Remover o RE:NASCIDO deste PC?\n\nSeu progresso no jogo fica como está.")) {
		return
	}
	if panel.Running(port) && !panel.RemoteQuit(port) {
		fail("O RE:NASCIDO está aberto com um jogo ou servidor em andamento. Feche e tente de novo.")
	}
	if r := p.Do("remove", nil); r["error"] != nil {
		fail(r["error"].(string))
	}
	leave(p.Exe, p.Root)
}

// leave takes away what is outside the program's folder. The folder cannot go while the program in it is open, so a
// copy outside does that part and tells the player. This program must close right after.
func leave(exe, root string) {
	setup.ForgetSelf(exe)
	helper := remover()
	launcher.LetFront() // its message must not open behind
	if err := copyTo(exe, helper); err == nil {
		err = setup.Open(helper, "finish-remove", root, spoken)
		if err == nil {
			return
		}
	}
	folderLeft(root)
}

func folderLeft(root string) {
	launcher.Alert(say("Quase tudo foi removido. Falta só apagar esta pasta:") + "\n\n" + root)
}

func finishRemove(dir, lang string) int {
	spoken = launcher.Language(lang)
	for i := 0; i < 120; i++ {
		if !setup.Installed(dir) {
			return 0
		}
		if setup.Sweep(dir) == nil {
			launcher.Notice(say("O RE:NASCIDO foi removido."))
			return 0
		}
		time.Sleep(500 * time.Millisecond)
	}
	folderLeft(dir)
	return 1
}

func copyTo(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	if e := dst.Close(); err == nil {
		err = e
	}
	return err
}
