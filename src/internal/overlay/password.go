package overlay

import (
	"regexp"
	"strings"

	"renascido/internal/canvas"
	"renascido/internal/lobby"
)

// The game's password box does not take a paste. Ctrl+V over the game types the password instead, as a keyboard would.

// passwordKey is what the player presses for it.
var passwordKey = canvas.Marks("{Ctrl} + {V}")

var passwordShape = regexp.MustCompile(`(?i)(?:^|[^0-9A-Z])([0-9]{4})([A-Z])(?:$|[^0-9A-Z])`)

// findPassword gets a room's password out of a text, which may be a whole message. "" = there is none. The letter at
// the end checks the digits, so something else that looks like one is not taken for it.
func findPassword(text string) string {
	for _, m := range passwordShape.FindAllStringSubmatch(text, -1) {
		if p := lobby.Shown(m[1]); strings.EqualFold(p, m[1]+m[2]) {
			return p
		}
	}
	return ""
}

// toType is the password for Ctrl+V: the copied one, or the one of the room that is open now. In a match there is
// nothing to type, and those keys do something else there.
func toType(s State, clipboard string) string {
	if !s.Game || s.InMatch {
		return ""
	}
	if p := findPassword(clipboard); p != "" {
		return p
	}
	return s.Room
}
