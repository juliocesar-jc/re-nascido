package setup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The save of a game opened from a chosen folder. It is inside that folder or, when the folder has steam_settings
// (Goldberg's Steam emulator), where that emulator keeps it. The save Steam keeps is never taken for it.

const saveDepth = 5 // folders below the game's

var found struct {
	sync.Mutex
	dir, path string
	err       error
	at        time.Time
}

// ExternalSave finds the save inside the game folder. The panel asks every two seconds, so the answer is kept: a
// path while the file is there, a failure for a few seconds.
func ExternalSave(dir string) (string, error) {
	found.Lock()
	defer found.Unlock()
	if found.dir == dir && (found.path != "" && exists(found.path) || found.err != nil && time.Since(found.at) < 5*time.Second) {
		return found.path, found.err
	}
	found.dir, found.at = dir, time.Now()
	if roaming := os.Getenv("APPDATA"); roaming != "" && keepsOutside(dir) {
		found.path, found.err = emulatorSave(roaming)
	} else {
		found.path, found.err = findSave(dir)
	}
	return found.path, found.err
}

var savePathOption = regexp.MustCompile(`(?m)^[ \t]*(local_save_path|saves_folder_name)[ \t]*=[ \t]*[^\s#;]`)

// keepsOutside: the emulator is there, with its usual place for saves. Any save still in the folder is then an old
// one, which the game no longer reads.
func keepsOutside(dir string) bool {
	settings := filepath.Join(dir, "steam_settings")
	if fi, err := os.Stat(settings); err != nil || !fi.IsDir() {
		return false
	}
	b, _ := os.ReadFile(filepath.Join(settings, "configs.user.ini"))
	return !savePathOption.Match(b)
}

func emulatorSave(roaming string) (string, error) {
	f := filepath.Join(roaming, "GSE Saves", AppID, "remote", "win64_save", "data00-1.bin")
	if !exists(f) {
		return "", errors.New("não achei progresso salvo neste PC; abra o jogo uma vez e tente de novo")
	}
	return f, nil
}

// Emulator tells where the emulator of a game folder keeps its settings and what the player won in this game. Both are
// "" for a folder without one, or when the emulator keeps things in a place that is not known yet.
func Emulator(dir string) (settings, achievements string) {
	settings = filepath.Join(dir, "steam_settings")
	if fi, err := os.Stat(settings); err != nil || !fi.IsDir() {
		return "", ""
	}
	if roaming := os.Getenv("APPDATA"); roaming != "" && keepsOutside(dir) {
		return settings, filepath.Join(roaming, "GSE Saves", AppID, "achievements.json")
	}
	if f, err := ExternalSave(dir); err == nil { // <its place>/remote/win64_save/data00-1.bin
		if remote := filepath.Dir(filepath.Dir(f)); strings.EqualFold(filepath.Base(remote), "remote") {
			return settings, filepath.Join(filepath.Dir(remote), "achievements.json")
		}
	}
	return "", ""
}

func findSave(dir string) (string, error) {
	var saves []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			if strings.Contains(strings.ToLower(rel), "backup") || strings.Count(rel, string(filepath.Separator)) >= saveDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(d.Name(), "data00-1.bin") && strings.EqualFold(filepath.Base(filepath.Dir(p)), "win64_save") {
			saves = append(saves, p)
		}
		return nil
	})
	switch len(saves) {
	case 0:
		return "", errors.New("não achei progresso salvo dentro da pasta do jogo; abra o jogo uma vez e tente de novo")
	case 1:
		return saves[0], nil
	}
	return "", errors.New("há mais de um progresso salvo dentro da pasta do jogo, e não sei qual é o seu")
}
