package setup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"reverse-offline/internal/save"
)

// The emulator of a chosen folder may have a window of its own over the game, which tells about achievements too. The
// launcher does it better (in the player's language, and without being inside the game), so that one notice is turned
// off, and only it. The file as it was stays beside it.

const (
	noticeFile = "configs.overlay.ini"
	noticeCopy = noticeFile + ".original-re-nascido"
	noticeKey  = "disable_achievement_notification"
)

var (
	noticeSection = regexp.MustCompile(`(?mi)^[ \t]*\[overlay::general\][ \t]*\r?$`)
	noticeSet     = regexp.MustCompile(`(?mi)^[ \t]*` + noticeKey + `[ \t]*=`)
)

// QuietEmulator turns the emulator's notice off. A file where the player already decided about it is left alone.
func QuietEmulator(settings string) error {
	path := filepath.Join(settings, noticeFile)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // no window of its own
	}
	if err != nil || noticeSet.Match(b) {
		return err
	}
	at := noticeSection.FindIndex(b)
	if at == nil {
		return nil
	}
	if err := save.Write(filepath.Join(settings, noticeCopy), b); err != nil {
		return err
	}
	nl := "\n"
	if strings.Contains(string(b), "\r\n") {
		nl = "\r\n"
	}
	line := strings.TrimRight(string(b[at[0]:at[1]]), "\r") + nl + noticeKey + "=1"
	if at[1] == len(b) {
		line += nl
	} else if nl == "\r\n" {
		line += "\r"
	}
	return save.Write(path, []byte(string(b[:at[0]])+line+string(b[at[1]:])))
}

// UnquietEmulator puts the file back as it was.
func UnquietEmulator(settings string) error {
	from := filepath.Join(settings, noticeCopy)
	b, err := os.ReadFile(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = save.Write(filepath.Join(settings, noticeFile), b)
	}
	if err == nil {
		err = os.Remove(from)
	}
	return err
}
