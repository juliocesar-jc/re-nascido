// Package setup is the one-click install: find the game through Steam, put the achievement blocker in its
// folder, create the shortcuts and launch the game pointed at this server (so no Steam launch option is needed).
//
// Game-folder files (names are historic, the DLL reads rebe_mock.ini):
//
//	steam_api64.dll        the blocker (scripts/steamblock), in front of
//	steam_api64_o.dll      the game's original
//	.rebe-mock-steamblock  marker: the two files above were arranged by us
//	rebe_mock.ini          [steam] block_achievements=1|0
//	rebe_achievements.log  written by the blocker
package setup

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"reverse-offline/scripts/steamblock"
)

const (
	AppID        = "1236300"
	KnownBuild   = "11027038"   // the last build, and the one everything here was tested with
	ShortcutName = "RE-NASCIDO" // ':' is not allowed in file names
	gameExe      = "Reverse.exe"
	defaultDir   = "Resident Evil ReVerse"
	dllName      = "steam_api64.dll"
	origName     = "steam_api64_o.dll"
	markerName   = ".rebe-mock-steamblock"
	iniName      = "rebe_mock.ini"
	logName      = "rebe_achievements.log"
	iniText      = "[steam]\r\n; 1 = block Steam achievement unlocks (default), 0 = allow\r\nblock_achievements=1\r\n"
)

// Blocker states.
const (
	BlockerInstalled = "installed"
	BlockerOutdated  = "outdated" // an older build of the blocker
	BlockerRemoved   = "removed"  // Steam's "verify game files" put the original back
	BlockerMissing   = "missing"
	BlockerBroken    = "broken" // blocker present, the original it forwards to is gone
)

// Status is what the control panel shows.
type Status struct {
	Supported bool   `json:"supported"` // one-click setup exists on this OS
	Game      string `json:"game"`      // game folder, "" when not found
	GameError string `json:"game_error,omitempty"`
	Blocker   string `json:"blocker"`
	Shortcut  bool   `json:"shortcut"`
	Visual    bool   `json:"visual"`        // our look is in the game folder
	External  bool   `json:"external"`      // the game comes from a folder the player chose
	Exe       string `json:"exe,omitempty"` // the program chosen there
}

var vdfPath = regexp.MustCompile(`(?m)^\s*"path"\s+"([^"]*)"`)
var vdfInstallDir = regexp.MustCompile(`(?m)^\s*"installdir"\s+"([^"]*)"`)

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// libraries lists the Steam library folders (the Steam folder itself first).
func libraries(steam string) []string {
	libs := []string{steam}
	b, err := os.ReadFile(filepath.Join(steam, "steamapps", "libraryfolders.vdf"))
	if err != nil {
		return libs
	}
	for _, m := range vdfPath.FindAllStringSubmatch(string(b), -1) {
		p := filepath.Clean(strings.ReplaceAll(m[1], `\\`, `\`))
		if !filepath.IsAbs(p) || strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") {
			continue
		}
		dup := false
		for _, l := range libs {
			dup = dup || strings.EqualFold(l, p)
		}
		if !dup {
			libs = append(libs, p)
		}
	}
	return libs
}

// gameIn is the game folder inside one library, "" when the game is not there.
func gameIn(lib string) string {
	dir := defaultDir
	if b, err := os.ReadFile(filepath.Join(lib, "steamapps", "appmanifest_"+AppID+".acf")); err == nil {
		if m := vdfInstallDir.FindSubmatch(b); m != nil && len(m[1]) > 0 {
			dir = string(m[1])
		}
	}
	if !filepath.IsLocal(dir) || filepath.IsAbs(dir) || strings.ContainsAny(dir, `/\`) || dir == "." || dir == ".." {
		return ""
	}
	common := filepath.Join(lib, "steamapps", "common")
	g := filepath.Join(common, dir)
	if rel, err := filepath.Rel(common, g); err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	if exists(filepath.Join(g, gameExe)) {
		return g
	}
	return ""
}

// GameDir finds the Re:Verse install folder in any Steam library.
func GameDir() (string, error) {
	steam := steamDir()
	if steam == "" || !exists(steam) {
		return "", errors.New("A Steam não foi encontrada neste PC.")
	}
	for _, lib := range libraries(steam) {
		if g := gameIn(lib); g != "" {
			return g, nil
		}
	}
	return "", errors.New("O Resident Evil Re:Verse não está instalado em nenhuma biblioteca da Steam.")
}

// CheckGameDir validates a folder given by hand.
func CheckGameDir(dir string) error {
	_, err := FindExe(dir)
	return err
}

// isBlocker tells our wrapper from the game's own DLL: only the wrapper refers to steam_api64_o.
func isBlocker(dll []byte) bool { return bytes.Contains(dll, []byte("steam_api64_o.")) }

// BlockerState inspects the game folder.
func BlockerState(game string) string {
	cur, err := os.ReadFile(filepath.Join(game, dllName))
	switch {
	case err != nil:
		return BlockerMissing
	case !isBlocker(cur):
		if exists(filepath.Join(game, markerName)) {
			return BlockerRemoved
		}
		return BlockerMissing
	case !exists(filepath.Join(game, origName)):
		return BlockerBroken
	case bytes.Equal(cur, steamblock.DLL):
		return BlockerInstalled
	}
	return BlockerOutdated
}

func hint(err error) error {
	if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("%w (close the game; if it is closed, run this as administrator)", err)
	}
	return err
}

// InstallBlocker puts the blocker in front of the game's steam_api64.dll, or updates/repairs it.
// The game must not be running.
func InstallBlocker(game string) (string, error) {
	if len(steamblock.DLL) == 0 {
		return "", errors.New("not included in this build (choose to allow achievements)")
	}
	dll, orig, marker := filepath.Join(game, dllName), filepath.Join(game, origName), filepath.Join(game, markerName)
	cur, err := os.ReadFile(dll)
	if err != nil {
		return "", fmt.Errorf("cannot read the game's %s: %w", dllName, err)
	}
	msg := "installed (the game's original is kept as " + origName + ")"
	blocker := isBlocker(cur)
	if blocker {
		if !exists(orig) {
			return "", fmt.Errorf("the game's original %s is missing: run \"Verify integrity of game files\" in Steam, then install again", dllName)
		}
		if bytes.Equal(cur, steamblock.DLL) {
			msg = "already installed"
		} else {
			msg = "updated"
		}
	} else if exists(orig) {
		if !exists(marker) {
			return "", fmt.Errorf("%s already exists in the game folder and was not put there by reverse-offline - not touching it", origName)
		}
		msg = "reinstalled (Steam had restored the original)"
	}
	tmp := dll + ".novo"
	if err := os.WriteFile(tmp, steamblock.DLL, 0o644); err != nil {
		os.Remove(tmp)
		return "", hint(err)
	}
	if !blocker {
		// cur is the game's own DLL: keep it as steam_api64_o.dll and put the wrapper under the old name.
		if exists(orig) {
			if err := os.Remove(orig); err != nil {
				os.Remove(tmp)
				return "", hint(err)
			}
		}
		if err := os.Rename(dll, orig); err != nil {
			os.Remove(tmp)
			return "", hint(err)
		}
		if err := os.Rename(tmp, dll); err != nil {
			os.Rename(orig, dll) // put the game's own DLL back
			os.Remove(tmp)
			return "", hint(err)
		}
	} else if !bytes.Equal(cur, steamblock.DLL) {
		if err := os.Rename(tmp, dll); err != nil {
			os.Remove(tmp)
			return "", hint(err)
		}
	} else {
		os.Remove(tmp)
	}
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		return "", hint(err)
	}
	if ini := filepath.Join(game, iniName); !exists(ini) {
		if err := os.WriteFile(ini, []byte(iniText), 0o644); err != nil {
			return "", hint(err)
		}
	}
	return msg, nil
}

// UninstallBlocker restores the game's original steam_api64.dll and removes our files from the game folder.
func UninstallBlocker(game string) (string, error) {
	dll, orig, marker := filepath.Join(game, dllName), filepath.Join(game, origName), filepath.Join(game, markerName)
	cur, readErr := os.ReadFile(dll)
	if !exists(marker) {
		if readErr != nil || !isBlocker(cur) {
			return "was not installed", nil
		}
		// The wrapper is definitely ours even if the marker was lost; restore the original when it is there.
		if !exists(orig) {
			return "", fmt.Errorf("%s is missing: run \"Verify integrity of game files\" in Steam to restore the game", origName)
		}
		if err := os.Remove(dll); err != nil {
			return "", hint(err)
		}
		if err := os.Rename(orig, dll); err != nil {
			return "", hint(err)
		}
		for _, n := range []string{iniName, logName} {
			os.Remove(filepath.Join(game, n))
		}
		return "removed (the game's original " + dllName + " is back)", nil
	}
	switch {
	case readErr == nil && !isBlocker(cur):
		os.Remove(orig) // Steam already restored the original; ours is a stale copy
	case exists(orig):
		if readErr == nil {
			if err := os.Remove(dll); err != nil {
				return "", hint(err)
			}
		}
		if err := os.Rename(orig, dll); err != nil {
			return "", hint(err)
		}
	default:
		return "", fmt.Errorf("%s is missing: run \"Verify integrity of game files\" in Steam to restore the game", origName)
	}
	for _, n := range []string{markerName, iniName, logName} {
		os.Remove(filepath.Join(game, n))
	}
	return "removed (the game's original " + dllName + " is back)", nil
}

// Check reports the setup state for the panel.
func Check(src Source) Status {
	st := Status{Supported: Supported, Blocker: BlockerMissing, External: src.External, Exe: src.Exe}
	if !Supported {
		return st
	}
	game, err := src.Dir()
	if err != nil {
		st.GameError = err.Error()
		return st
	}
	st.Game, st.Blocker, st.Visual = game, BlockerState(game), HasVisual(game)
	for _, l := range shortcutFiles() {
		st.Shortcut = st.Shortcut || exists(l)
	}
	return st
}

// View is what the panel's "test everything" needs to know about Steam and the game. Look only reads.
type View struct {
	External         bool // the game comes from a folder the player chose: only Game and Visual are filled in
	Steam, SteamOpen bool
	Game             string // game folder, "" = not installed
	Ready            bool   // fully downloaded and up to date
	Build            string
	Visual           bool   // our visual mod is in the game folder
	Address          string // server written in the game's Steam launch options, "" = none
}

var vdfBuild = regexp.MustCompile(`(?m)^\s*"buildid"\s+"(\d+)"`)
var vdfState = regexp.MustCompile(`(?m)^\s*"StateFlags"\s+"(\d+)"`)
var hostOption = regexp.MustCompile(`/Rebe/HjmUriStr:https?://([^\s"\\/]+)`)

func Look(src Source) View {
	if src.External {
		game, err := src.Dir()
		return View{External: true, Game: game, Visual: err == nil && HasVisual(game)}
	}
	return look(steamDir(), steamAccount())
}

func look(steam string, account uint32) View {
	v := View{Steam: steam != "" && exists(steam), SteamOpen: account != 0}
	if !v.Steam {
		return v
	}
	for _, lib := range libraries(steam) {
		if v.Game = gameIn(lib); v.Game == "" {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(lib, "steamapps", "appmanifest_"+AppID+".acf"))
		if m := vdfBuild.FindSubmatch(b); m != nil {
			v.Build = string(m[1])
		}
		m := vdfState.FindSubmatch(b)
		v.Ready = m == nil || string(m[1]) == "4" // 4 = installed, nothing pending
		v.Visual = HasVisual(v.Game)
		break
	}
	// The account signed in now; with Steam closed, the one used last.
	files, _ := filepath.Glob(filepath.Join(steam, "userdata", "*", "config", "localconfig.vdf"))
	if account != 0 {
		files = []string{filepath.Join(steam, "userdata", strconv.FormatUint(uint64(account), 10), "config", "localconfig.vdf")}
	}
	var newest int64
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil || st.ModTime().UnixNano() < newest {
			continue
		}
		newest, v.Address = st.ModTime().UnixNano(), ""
		b, _ := os.ReadFile(f)
		if m := hostOption.FindSubmatch(b); m != nil {
			v.Address = string(m[1])
		}
	}
	return v
}

// Install is the whole one-click setup. exe is this program, game "" = find it through Steam.
// block is the player's choice: true puts the achievement blocker in the game folder, false leaves the game's
// files alone (and removes a blocker installed earlier), so achievements unlock as usual.
// It returns the lines to show; err is set when a step failed (the lines up to it are still returned).
//
// keepIn is set for a lone download (the per-user data folder): a copy of exe is kept there and the shortcuts
// point at that copy, so the download can be moved or deleted. "" = the shortcuts point at exe where it is.
func Install(exe, keepIn, game string, block, gameRunning bool) (lines []string, err error) {
	if !Supported {
		return nil, errors.New("one-click setup is only available on Windows (see scripts/linux)")
	}
	if installed := filepath.Join(keepIn, "reverse-offline.exe"); keepIn != "" && !sameFile(exe, installed) {
		if err := copyFile(exe, installed); err != nil {
			return nil, fmt.Errorf("cannot copy the program to %s (if a reverse-offline server or panel is running from there, stop it first): %w", keepIn, err)
		}
		lines = append(lines, "Program:      "+installed)
		exe = installed
	}
	if game == "" {
		if game, err = GameDir(); err != nil {
			return nil, fmt.Errorf("%w. If it is installed somewhere unusual: reverse-offline setup --game \"<game folder>\"", err)
		}
	} else if err = CheckGameDir(game); err != nil {
		return nil, err
	}
	lines = append(lines, "Game:         "+game)
	ours := exists(filepath.Join(game, markerName))
	switch st := BlockerState(game); {
	case block && st == BlockerInstalled && exists(filepath.Join(game, markerName)):
		lines = append(lines, "Achievements: blocked (blocker already installed)")
	case !block && !ours && st == BlockerMissing:
		lines = append(lines, "Achievements: allowed (game files untouched)")
	case gameRunning:
		return lines, errors.New("Re:Verse is running - close the game, then run setup again")
	case block:
		msg, err := InstallBlocker(game)
		if err != nil {
			return lines, fmt.Errorf("achievement blocker: %w", err)
		}
		lines = append(lines, "Achievements: blocked - blocker "+msg)
	default:
		msg, err := UninstallBlocker(game)
		if err != nil {
			return lines, fmt.Errorf("achievement blocker: %w", err)
		}
		lines = append(lines, "Achievements: allowed - blocker "+msg)
	}
	made, err := createShortcuts(exe, exe)
	if err != nil {
		return lines, fmt.Errorf("shortcuts: %w", err)
	}
	lines = append(lines, "Shortcuts:    "+strings.Join(made, ", ")+" (\""+ShortcutName+"\")")
	return lines, nil
}

// Uninstall undoes Install. game "" = find it through Steam.
func Uninstall(game string, gameRunning bool) (lines []string, err error) {
	if !Supported {
		return nil, errors.New("only available on Windows (Linux: scripts/linux/uninstall.sh)")
	}
	if game == "" {
		var gerr error
		if game, gerr = GameDir(); gerr != nil {
			for _, l := range shortcutFiles() {
				if exists(l) {
					if err := os.Remove(l); err != nil {
						return lines, err
					}
					lines = append(lines, "Removed "+l)
				}
			}
			return append(lines, "Game not found - nothing to restore there ("+gerr.Error()+")"), nil
		}
	}
	if gameRunning && (exists(filepath.Join(game, markerName)) || BlockerState(game) != BlockerMissing) {
		return lines, errors.New("Re:Verse is running - close the game, then uninstall again")
	}
	msg, err := UninstallBlocker(game)
	if err != nil {
		return lines, fmt.Errorf("achievement blocker: %w", err)
	}
	lines = append(lines, "Achievement blocker: "+msg)
	for _, l := range shortcutFiles() {
		if exists(l) {
			if err := os.Remove(l); err != nil {
				return lines, err
			}
			lines = append(lines, "Removed "+l)
		}
	}
	return lines, nil
}

func sameFile(a, b string) bool {
	fa, errA := os.Stat(a)
	fb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(fa, fb)
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o755)
}

// ServerArg is the game argument that points it at this server.
func ServerArg(port int) string { return fmt.Sprintf("/Rebe/HjmUriStr:http://127.0.0.1:%d", port) }

// ServerArgRemote is the game argument that points it at a remote server.
func ServerArgRemote(host string, port int) string {
	return fmt.Sprintf("/Rebe/HjmUriStr:http://%s:%d", host, port)
}

// SaveFile is the game's save of the account signed in to Steam (or of the only account that has one here).
func SaveFile() (path string, account uint32, err error) {
	users := filepath.Join(steamDir(), "userdata")
	file := func(id string) string {
		return filepath.Join(users, id, "1236300", "remote", "win64_save", "data00-1.bin")
	}
	if a := steamAccount(); a != 0 {
		// The path is known even if the save was deleted: restoring a kept original must work without it.
		return file(strconv.FormatUint(uint64(a), 10)), a, nil
	}
	dirs, _ := os.ReadDir(users)
	for _, d := range dirs {
		id, e := strconv.ParseUint(d.Name(), 10, 32)
		if e != nil || !exists(file(d.Name())) {
			continue
		}
		if path != "" {
			return "", 0, errors.New("há mais de uma conta da Steam com progresso neste PC; abra a Steam na conta certa e tente de novo")
		}
		path, account = file(d.Name()), uint32(id)
	}
	if path == "" {
		return "", 0, errors.New("não achei progresso salvo do jogo neste PC; abra o jogo uma vez e tente de novo")
	}
	return path, account, nil
}

// SteamSavePath is where Steam keeps the save of an account, whether or not the file currently exists.
func SteamSavePath(account uint32) string {
	return filepath.Join(steamDir(), "userdata", strconv.FormatUint(uint64(account), 10), "1236300", "remote", "win64_save", "data00-1.bin")
}

// CreateShortcuts puts the desktop and Start menu shortcuts in place, without touching the game folder.
func CreateShortcuts(exe, keepIn string) error {
	if !Supported {
		return errors.New("one-click setup is only available on Windows")
	}
	if keepIn != "" {
		installed := filepath.Join(keepIn, "reverse-offline.exe")
		if !sameFile(exe, installed) {
			if err := copyFile(exe, installed); err != nil {
				return err
			}
		}
		exe = installed
	}
	_, err := createShortcuts(exe, exe)
	return err
}

// RemoveShortcuts removes the shortcuts, without touching the game folder.
func RemoveShortcuts() error {
	if !Supported {
		return errors.New("one-click setup is only available on Windows")
	}
	for _, l := range shortcutFiles() {
		if err := os.Remove(l); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
