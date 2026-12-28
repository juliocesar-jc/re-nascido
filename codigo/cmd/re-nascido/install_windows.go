package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"renascido/internal/launcher"
	"renascido/internal/panel"
	"renascido/internal/setup"
	"renascido/internal/tracker"
	"renascido/internal/update"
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

// cleanRemovers removes the temporary copies earlier removals used.
func cleanRemovers() {
	matches, _ := filepath.Glob(filepath.Join(os.TempDir(), "RE-Nascido-remover-*.exe"))
	for _, f := range matches {
		os.Remove(f)
	}
}

var (
	pCreateMutex     = syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW")
	instanceMutex    syscall.Handle
	downloadMutex    syscall.Handle
	errAlreadyExists = syscall.Errno(183)
)

// installLock serializes two copies of the downloaded file that are opened at the same time.
func installLock() bool {
	name, _ := syscall.UTF16PtrFromString(`Local\RENascidoInstaller`)
	for range 300 { // up to 30 seconds for the first copy to finish copying itself
		h, _, e := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
		if h == 0 {
			return true
		}
		if e != error(errAlreadyExists) {
			downloadMutex = syscall.Handle(h)
			return true
		}
		syscall.CloseHandle(syscall.Handle(h))
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// singleInstance keeps a second launch from opening a second launcher or installing the same download twice. The
// first process keeps the named mutex open for its whole life; a second one waits for its panel and brings it forward.
func singleInstance(port int, autoPlay bool) bool {
	name, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`Local\RENascidoLauncher-%d`, port))
	for range 150 { // up to 15 seconds while the first one starts
		h, _, e := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
		if h == 0 { // the system did not let us make one: do not block the player
			return true
		}
		if e != error(errAlreadyExists) {
			instanceMutex = syscall.Handle(h)
			return true
		}
		syscall.CloseHandle(syscall.Handle(h))
		if panel.Running(port) {
			if autoPlay {
				if msg, ok := panel.RemotePlay(port); ok {
					fmt.Println(msg)
				}
			}
			panel.RemoteFront(port)
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// installSelf never returns.
func installSelf(port int) {
	installed := filepath.Join(setup.ProgramDir(), setup.ProgramFile)
	have := setup.InstalledVersion()
	_, statErr := os.Stat(installed)
	if have != "" && statErr == nil {
		if update.Newer(have, update.Version) { // the installed copy is newer: open it (closing the old one first)
			if panel.Running(port) && !panel.RemoteQuit(port) {
				fail("O RE:NASCIDO está aberto.\n\nFeche ele e abra este arquivo de novo.")
			}
			open(installed)
		}
		// Already installed: let the installed launcher focus itself or start. Not when this file is a later build
		// of the same version: opening the installed one then ran the old program, with nothing to tell the person.
		if have == update.Version && !update.NewerBuild(setup.InstalledBuild()) {
			open(installed)
		}
	}
	if panel.Running(port) && !panel.RemoteQuit(port) { // in a match, or a version that cannot be asked
		fail("O RE:NASCIDO está aberto.\n\nFeche ele e abra este arquivo de novo.")
	}
	exe, err := os.Executable()
	if err == nil {
		installed, err = setup.InstallSelf(exe, update.Version, update.Built, time.Minute) // the firewall helper of 1.0.0 RC stays a while after it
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
	p.UseSavedSource()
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
	launcher.LetFront() // its message must not open behind
	if helper, err := makeRemover(exe); err == nil {
		if setup.Open(helper, "finish-remove", root, spoken) == nil {
			return
		}
		os.Remove(helper)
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

func makeRemover(exe string) (string, error) {
	src, err := os.Open(exe)
	if err != nil {
		return "", err
	}
	defer src.Close()
	dst, err := os.CreateTemp(os.TempDir(), "RE-Nascido-remover-*.exe")
	if err != nil {
		return "", err
	}
	name := dst.Name()
	if _, err = io.Copy(dst, src); err == nil {
		err = dst.Sync()
	}
	if e := dst.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

// setTrackerGame teaches the process check the game's configured executable before setup/uninstall/remove asks
// whether the game is open.
func setTrackerGame(game string) {
	if game == "" {
		if d, err := setup.GameDir(); err == nil {
			game = d
		}
	}
	if game == "" {
		return
	}
	if exe, err := setup.FindExe(game); err == nil {
		tracker.SetGameExe(filepath.Base(exe))
	}
}
