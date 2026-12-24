package setup

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The save of a game opened from a chosen folder. Only that folder is searched, so the save Steam keeps is never
// taken for it.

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
	found.path, found.err = findSave(dir)
	return found.path, found.err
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
