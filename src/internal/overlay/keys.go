package overlay

// Enter writes over the match, as in other games. In the menus of the game it still confirms.
const Enter = "Enter"

// writeKeys are all the keys that can open the box to write in, with their Windows codes.
var writeKeys = func() map[string]uint32 {
	m := map[string]uint32{Enter: 0x0D, "Insert": 0x2D, "Delete": 0x2E, "Home": 0x24, "End": 0x23, "Page Up": 0x21, "Page Down": 0x22}
	for k, v := range Keys {
		m[k] = v
	}
	for c := 'A'; c <= 'Z'; c++ {
		m[string(c)] = uint32(c)
	}
	for c := '0'; c <= '9'; c++ {
		m[string(c)] = uint32(c)
	}
	return m
}()

// ValidWriteKey reports whether k can be saved as the key of the chat.
func ValidWriteKey(k string) bool { return writeKeys[k] != 0 || k == Off }

// WriteKeyOf is the name of a key of Windows, "" = it cannot open the chat.
func WriteKeyOf(vk uint32) string {
	for k, v := range writeKeys {
		if v == vk {
			return k
		}
	}
	return ""
}

// OnlyInMatch tells that k does something in the menus of the game, as to confirm or to write the name of a room. There
// the chat answers to Fallback instead.
func OnlyInMatch(k string) bool { return writeKeys[k] != 0 && Keys[k] == 0 }

// Fallback is the key of the chat in the menus when the chosen one is OnlyInMatch: panel is the key of the panel.
func Fallback(panel string) string {
	if panel == "F7" {
		return "F6"
	}
	return "F7"
}

// writeKey is the one that works now.
func writeKey(s State) uint32 {
	k := s.Chat.Key
	if OnlyInMatch(k) && !s.InMatch {
		k = Fallback(s.Key)
	}
	return writeKeys[k]
}

// gameKeys are the keys of the game as it comes. The player can change them there, and nothing here reads that choice.
// Space, Tab and Shift are not among writeKeys.
var gameKeys = func() map[string]bool {
	m := map[string]bool{}
	for _, c := range "WASDCRQEXFZP1234" {
		m[string(c)] = true
	}
	return m
}()

// GameKey tells whether the game uses k in a match.
func GameKey(k string) bool { return gameKeys[k] }
