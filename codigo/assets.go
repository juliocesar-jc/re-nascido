// Package assets carries the files the program needs at run time (bot script templates, hello ids, the bot-hosts
// recording), so a release is the executable alone: started outside a project folder it
// unpacks them into its data folder. Per-user files (players.json, panel_settings.json) and developer-only data
// (data/mcol) are deliberately not listed, nor are the navigation grids, which are made out of the player's own game
// (internal/navmake).
package assets

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"renascido/internal/gz"
)

//go:embed config/templates
//go:embed data/game/static_hello_ids.json data/game/loadouts.json
//go:embed data/recordings/host_timer7_f2722fd2.log.gz
var files embed.FS

// Extract writes every embedded file that is missing under root and returns how many it wrote.
// Files that exist are never overwritten (they may hold the player's settings or learned characters).
func Extract(root string) (int, error) { return write(root, false) }

// Refresh is Extract for a new version of the program: the templates, which are part of it, are written again.
func Refresh(root string) (int, error) { return write(root, true) }

func write(root string, refresh bool) (int, error) {
	n := 0
	err := fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, packed := strings.CutSuffix(p, ".gz")
		dst := filepath.Join(root, filepath.FromSlash(name))
		if _, err := os.Stat(dst); err == nil && !(refresh && strings.HasPrefix(p, "config/templates/")) {
			return nil
		}
		b, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		if packed {
			if b, err = gz.Open(b); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return err
		}
		n++
		return nil
	})
	return n, err
}
