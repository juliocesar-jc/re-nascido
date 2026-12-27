package setup

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// usualFolders are the ones people keep games in, inside each drive and the player's own folder.
var usualFolders = map[string]bool{"games": true, "game": true, "jogos": true, "jogo": true, "juegos": true, "program files": true, "program files (x86)": true,
	"downloads": true, "onedrive": true, "desktop": true, "documents": true}

// SteamHere tells whether Steam is on this PC.
func SteamHere() bool { s := steamDir(); return s != "" && exists(s) }

// FindExternal looks for a copy of the game that is not Steam's, in the usual places. "" = none. It only reads the
// names of folders, and the program of the ones that look like the game.
func FindExternal(roots []string, limit time.Duration) string {
	end := time.Now().Add(limit)
	type place struct {
		dir   string
		depth int // how much deeper to look
	}
	var queue []place
	for _, r := range roots {
		queue = append(queue, place{r, 1})
	}
	seen := map[string]bool{}
	for len(queue) > 0 && time.Now().Before(end) {
		p := queue[0]
		queue = queue[1:]
		if k := strings.ToLower(p.dir); seen[k] {
			continue
		} else {
			seen[k] = true
		}
		if exists(filepath.Join(p.dir, mainPak)) {
			if exe, err := FindExe(p.dir); err == nil {
				return exe
			}
			continue // another game of the same engine
		}
		if p.depth == 0 {
			continue
		}
		in, _ := os.ReadDir(p.dir)
		for _, f := range in {
			n := strings.ToLower(f.Name())
			if !f.IsDir() || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "$") || n == "windows" || n == "steamapps" {
				continue
			}
			depth := p.depth - 1
			if usualFolders[n] || looksLike(n) {
				depth = 2
			}
			queue = append(queue, place{filepath.Join(p.dir, f.Name()), depth})
		}
	}
	return ""
}

func looksLike(folder string) bool {
	for _, w := range []string{"resident", "reverse", "re verse", "renascido", "re-nascido"} {
		if strings.Contains(folder, w) {
			return true
		}
	}
	return false
}
