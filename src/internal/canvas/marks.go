package canvas

import (
	"regexp"
	"strings"
)

// A key or a button inside a text is one letter of its own, a mark, that is drawn as the game draws it (buttons_windows.go).
// A text of the program names it between braces, as in "{Enter} envia"; Marks turns that into the letter.

const (
	marksAt = 0xE000 // letters nobody can type: Unicode leaves them to each program
	doesAt  = 0xE200 // and these are what a key does, such as KeyOK: which one it is depends on what the player holds
)

// button is a key or a button: what is written on it and its place in the picture of the game.
type button struct {
	name  string
	label string // where there is no picture
	x, y  int
	ps    bool // in the half of PlayStation
	pad   bool
}

var buttons = func() (l []button) {
	keys := func(x, y int, names ...string) {
		for i, n := range names {
			l = append(l, button{name: n, label: n, x: x + i, y: y})
		}
	}
	keys(6, 0, "F1", "F2", "F3", "F4", "F5", "F6", "F7")
	keys(6, 1, "F8", "F9", "F10", "F11", "F12")
	keys(6, 4, "A", "B", "C", "D", "E", "F", "G")
	keys(6, 5, "H", "I", "J", "K", "L", "M", "N")
	keys(6, 6, "O", "P", "Q", "R", "S", "T", "U")
	keys(6, 7, "V", "W", "X", "Y", "Z")
	keys(12, 7, "Esc")
	keys(7, 8, "End", "Home")
	keys(12, 8, "Tab")
	keys(3, 9, "Shift", "Ctrl", "Alt", "Enter")
	keys(10, 9, "Insert", "Delete", "Space")
	keys(10, 10, "Page Up", "Page Down")
	keys(0, 11, "0", "1", "2", "3", "4", "5", "6", "7", "8", "9")
	keys(10, 3, "Mouse2")
	for _, b := range []struct {
		x, y     int
		xbox, ps string
	}{{0, 0, "A", "✕"}, {1, 0, "B", "○"}, {2, 0, "X", "□"}, {3, 0, "Y", "△"}, {2, 2, "LB", "L1"}, {3, 2, "RB", "R1"}, {4, 2, "Menu", "Options"}, {5, 2, "View", "Share"}, {0, 3, "LS", "L3"}, {1, 3, "RS", "R3"}} {
		l = append(l, button{"xbox " + b.xbox, b.xbox, b.x, b.y, false, true}, button{"ps " + b.ps, b.ps, b.x, b.y, true, true})
	}
	return l
}()

var named = func() map[string]rune {
	m := map[string]rune{"ok": doesAt + KeyOK, "back": doesAt + KeyBack, "reload": doesAt + KeyReload}
	for i, b := range buttons {
		m[b.name] = rune(marksAt + i)
	}
	return m
}()

// KeyMark is the mark of a key of the keyboard by its name, or the name itself for one that has no drawing.
func KeyMark(name string) string {
	if r, ok := named[name]; ok {
		return string(r)
	}
	return name
}

// Sticks is both sticks pressed in, on a controller of an Xbox or, with ps, of a PlayStation.
func Sticks(ps int) string {
	return OnPad(ps, "LS", "L3") + " + " + OnPad(ps, "RS", "R3")
}

// OnPad is a button by its name on a controller of an Xbox and on one of a PlayStation; ps tells which.
func OnPad(ps int, xbox, play string) string {
	if ps != 0 {
		return KeyMark("ps " + play)
	}
	return KeyMark("xbox " + xbox)
}

var braces = regexp.MustCompile(`\{[A-Za-z][A-Za-z0-9 ]*\}`) // the blanks of a text, such as {0}, are left alone

// Marks puts the marks in a text of the program.
func Marks(s string) string {
	if !strings.Contains(s, "{") {
		return s
	}
	return braces.ReplaceAllStringFunc(s, func(k string) string {
		if r, ok := named[k[1:len(k)-1]]; ok {
			return string(r)
		}
		return k
	})
}

// Plain is the text with the names back, to read or to log.
func Plain(s string) string {
	var b strings.Builder
	for _, r := range s {
		if k := markOf(r, false, 0); k != nil {
			b.WriteString(k.label)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// markOf is the button of a mark, for what the player holds; nil for any other letter.
func markOf(r rune, pad bool, ps int) *button {
	if r >= doesAt && r < doesAt+0x100 {
		if r == doesAt+KeyBack && !pad { // a text says the key; the mouse is for the line of keys
			r = named["Esc"]
		} else {
			r = markFor(int(r-doesAt), pad, ps)
		}
	}
	if i := int(r - marksAt); i >= 0 && i < len(buttons) {
		return &buttons[i]
	}
	return nil
}

// markFor is the mark of what a key does. Without a controller the right button of the mouse goes back, as in the game.
func markFor(key int, pad bool, ps int) rune {
	n := KeyName(key, pad, ps)
	switch {
	case key == KeyBack && !pad:
		n = "Mouse2"
	case pad && ps != 0 && named["ps "+n] != 0:
		n = "ps " + n
	case pad && ps == 0 && named["xbox "+n] != 0:
		n = "xbox " + n
	}
	return named[n]
}
