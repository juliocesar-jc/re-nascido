package setup

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Earlier versions wrote the host's address in the game's launch options, inside Steam's own file. The launcher now
// says the address each time it opens the game, so that text only gets in the way, and is taken out once.

var (
	vdfToken  = regexp.MustCompile(`"((?:\\.|[^"\\])*)"|[{}]`)
	oldOption = regexp.MustCompile(`\s*/Rebe/HjmUriStr:\S*`)
	errVdf    = errors.New("O arquivo da Steam está em um formato que não conheço, então não mexi nele")
)

// trimOption returns the file without our option. Anything else the player wrote there stays as it is.
func trimOption(text string) (string, error) {
	const block = "userlocalconfigstore/software/valve/steam/apps/" + AppID
	var path []string
	key, keyAt := "", -1
	type span struct{ from, to int }
	var line, value span
	for _, m := range vdfToken.FindAllStringSubmatchIndex(text, -1) {
		switch tok := text[m[0]:m[1]]; {
		case tok == "{":
			if keyAt < 0 {
				return "", errVdf
			}
			path, keyAt = append(path, strings.ToLower(key)), -1
		case tok == "}":
			if len(path) == 0 {
				return "", errVdf
			}
			path, keyAt = path[:len(path)-1], -1
		case keyAt < 0:
			key, keyAt = text[m[2]:m[3]], m[0]
		default:
			if strings.EqualFold(key, "LaunchOptions") && strings.Join(path, "/") == block {
				line, value = span{keyAt, m[1]}, span{m[2], m[3]}
			}
			keyAt = -1
		}
	}
	if len(path) != 0 {
		return "", errVdf
	}
	old := text[value.from:value.to]
	kept := strings.TrimSpace(oldOption.ReplaceAllString(old, ""))
	switch {
	case !oldOption.MatchString(old):
		return text, nil
	case kept != "":
		return text[:value.from] + kept + text[value.to:], nil
	}
	if i := strings.LastIndexByte(text[:line.from], '\n'); i >= 0 { // the whole line goes
		line.from = i
	}
	return text[:line.from] + text[line.to:], nil
}

func steamConfigs(steam string) []string {
	if steam == "" {
		return nil
	}
	l, _ := filepath.Glob(filepath.Join(steam, "userdata", "*", "config", "localconfig.vdf"))
	return l
}

// OldOption tells whether an earlier version's address is still in Steam.
func OldOption() bool {
	for _, f := range steamConfigs(steamDir()) {
		b, _ := os.ReadFile(f)
		if after, err := trimOption(string(b)); err == nil && after != string(b) {
			return true
		}
	}
	return false
}

// DropOldOption takes it out of every account. Steam writes this file when it closes, so it must be closed.
func DropOldOption() error { return dropOldOption(steamDir()) }

func dropOldOption(steam string) error {
	for _, f := range steamConfigs(steam) {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		after, err := trimOption(string(b))
		if err != nil {
			return err
		}
		if after == string(b) {
			continue
		}
		if err := os.WriteFile(f+".antes-do-RE-NASCIDO", b, 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(f+".novo-RE-NASCIDO", []byte(after), 0o644); err != nil {
			return err
		}
		if err := os.Rename(f+".novo-RE-NASCIDO", f); err != nil {
			return err
		}
	}
	return nil
}
