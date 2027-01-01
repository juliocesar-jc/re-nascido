package typing

import "unicode/utf16"

// Keys of Windows.
const (
	vkBack   = 0x08
	vkTab    = 0x09
	vkEnter  = 0x0D
	vkEsc    = 0x1B
	vkEnd    = 0x23
	vkHome   = 0x24
	vkLeft   = 0x25
	vkRight  = 0x27
	vkInsert = 0x2D
	vkDelete = 0x2E
	vkV      = 0x56
)

// Asked is what a key asks of the window.
type Asked int

const (
	Nothing Asked = iota
	Changed       // the text or the cursor
	Paste         // the clipboard
	Send          // close the box and send
	Cancel        // close the box
	Back          // the key that closed the box was let go: give the keyboard back to the game
)

// Keys turns what the keyboard says into changes of a Box.
type Keys struct {
	Box
	Toggle  uint32          // the shortcut that opens the box closes it too; 0 = none
	Opener  uint32          // the shortcut that opens the box, when it does not close it
	old     map[uint32]bool // held since before the box opened: they were for the game
	closing uint32          // the key that closed the box and is still down
	half    uint16          // first half of a letter that comes in two parts, as an emoji
}

// Open begins an empty box. held are the keys that are down at this moment: they belong to the game, and their
// repetitions must not be written.
func (k *Keys) Open(held []uint32) {
	k.Clear()
	k.old, k.closing, k.half = map[uint32]bool{}, 0, 0
	for _, v := range held {
		if v != k.Toggle && v != k.Opener { // the hook took it: it will not be seen going up
			k.old[v] = true
		}
	}
}

// Ignored tells whether a key that went down (or repeats) is not for the box: Windows must not make a letter of it.
func (k *Keys) Ignored(vk uint32) bool { return k.closing != 0 || k.old[vk] }

// Down is a key that went down. ctrl is false for AltGr, which Windows sees as Ctrl+Alt.
func (k *Keys) Down(vk uint32, ctrl, shift bool) Asked {
	if k.Ignored(vk) {
		return Nothing
	}
	at, n := k.at, len(k.text)
	switch vk {
	case vkEnter:
		if k.closing = vk; k.Message() == "" {
			return Cancel
		}
		return Send
	case vkEsc, max(k.Toggle, 1): // 1 is a button of the mouse
		k.closing = vk
		return Cancel
	case vkV:
		if ctrl {
			return Paste
		}
	case vkInsert:
		if shift {
			return Paste
		}
	case vkBack:
		if at > 0 {
			if ctrl {
				k.cut(k.word(-1), at)
			} else {
				k.cut(k.step(-1), at)
			}
		}
	case vkDelete:
		if at < n {
			if ctrl {
				k.cut(at, k.word(1))
			} else {
				k.cut(at, k.step(1))
			}
		}
	case vkHome:
		k.at = 0
	case vkEnd:
		k.at = n
	case vkLeft:
		if ctrl {
			k.at = k.word(-1)
		} else {
			k.at = k.step(-1)
		}
	case vkRight:
		if ctrl {
			k.at = k.word(1)
		} else {
			k.at = k.step(1)
		}
	}
	if at != k.at || n != len(k.text) {
		return Changed
	}
	return Nothing
}

// Up is a key that was let go.
func (k *Keys) Up(vk uint32) Asked {
	delete(k.old, vk)
	if k.closing != 0 && vk == k.closing {
		k.closing = 0
		return Back
	}
	return Nothing
}

// Letter is one unit of what Windows made of the keys, with the accents already in place.
func (k *Keys) Letter(c uint16) Asked {
	if k.closing != 0 {
		return Nothing
	}
	r := rune(c)
	switch {
	case c >= 0xD800 && c < 0xDC00:
		k.half = c
		return Nothing
	case c >= 0xDC00 && c < 0xE000:
		if r = utf16.DecodeRune(rune(k.half), r); k.half == 0 || r == 0xFFFD {
			k.half = 0
			return Nothing
		}
	case c < 0x20 || c == 0x7F: // Enter, Esc, Ctrl+letter...: already seen by Down
		return Nothing
	}
	k.half = 0
	n := len(k.text)
	if k.Insert(string(r)); len(k.text) == n {
		return Nothing
	}
	return Changed
}

// Ctrl added to a key in a list of shortcuts means that key with Ctrl held.
const Ctrl = 1 << 16

// Shortcut is what the keyboard hook does with one key: only the few keys in Watch, only while the game is in front, and
// nothing else is even looked at.
type Shortcut struct {
	Watch map[uint32]bool // the keys taken now
	held  map[uint32]bool
}

// Key answers for one event: fire = the key was pressed now; swallow = the game must not get it.
func (s *Shortcut) Key(vk uint32, down, front bool) (fire, swallow bool) {
	if !down {
		was := s.held[vk]
		delete(s.held, vk)
		return false, was
	}
	if s.held[vk] {
		return false, true // it repeats
	}
	if !s.Watch[vk] || !front {
		return false, false
	}
	if s.held == nil {
		s.held = map[uint32]bool{}
	}
	s.held[vk] = true
	return true, true
}
