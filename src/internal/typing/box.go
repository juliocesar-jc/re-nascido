// Package typing is the box to write in over the game, as in the chat of other online games: a key opens it, the letters
// go to it and not to the game, Enter sends and Esc gives up.
//
// The box takes the keyboard as any window does, so the accents, the dead keys, AltGr and the other keyboards of the
// world are Windows' own work. While another window is in front the game ignores the keyboard. No key is read anywhere
// else, and what is written is never put in a log.
//
//   - box.go            the text and the cursor
//   - keys.go           what each key does, and which ones are not for the box
//   - entry_windows.go  the window
package typing

import (
	"strings"
	"unicode"
)

// Box is a line of text being written.
type Box struct {
	Limit int // letters that fit; 0 = 120
	text  []rune
	at    int // the cursor, in letters
}

const usual = 120

func (b *Box) limit() int {
	if b.Limit > 0 {
		return b.Limit
	}
	return usual
}

// Text is what is written, and Before the part of it to the left of the cursor.
func (b *Box) Text() string   { return string(b.text) }
func (b *Box) Before() string { return string(b.text[:b.at]) }

// Message is what is sent: without spaces around it. "" = nothing to send.
func (b *Box) Message() string { return strings.TrimSpace(string(b.text)) }

func (b *Box) Len() int { return len(b.text) }

func (b *Box) Clear() { b.text, b.at = b.text[:0], 0 }

// Insert writes at the cursor. A new line becomes a space, what cannot be seen is left out, and so is what does not fit.
func (b *Box) Insert(s string) {
	add := make([]rune, 0, len(s))
	last := rune(0)
	for _, r := range strings.ToValidUTF8(s, "") {
		if r == '\n' || r == '\r' || r == '\t' || unicode.Is(unicode.Zs, r) {
			if (r == '\n' && last == '\r') || (r != ' ' && len(add) > 0 && add[len(add)-1] == ' ') {
				last = r
				continue
			}
			last, r = r, ' '
		} else if last = r; !visible(r) {
			continue
		}
		if add = append(add, r); len(b.text)+len(add) >= b.limit() {
			break
		}
	}
	if room := b.limit() - len(b.text); len(add) > room {
		add = add[:max(0, room)]
	}
	b.text = append(b.text[:b.at], append(add, b.text[b.at:]...)...)
	b.at += len(add)
}

// visible leaves out the control characters and those that turn the direction of the text around, with which a message
// could make another person's name or words look different.
func visible(r rune) bool {
	switch {
	case unicode.IsControl(r), r >= 0x200B && r <= 0x200F && r != 0x200D, r >= 0x2028 && r <= 0x202E, r >= 0x2060 && r <= 0x206F, r == 0xFEFF:
		return false
	}
	return true
}

// word is where the word beside the cursor begins (step -1) or the next one does (step 1).
func (b *Box) word(step int) int {
	i := b.at
	if step < 0 {
		for i > 0 && b.text[i-1] == ' ' {
			i--
		}
		for i > 0 && b.text[i-1] != ' ' {
			i--
		}
		return i
	}
	for i < len(b.text) && b.text[i] != ' ' {
		i++
	}
	for i < len(b.text) && b.text[i] == ' ' {
		i++
	}
	return i
}

// step is the place one letter away. An accent or a joined emoji written in several parts counts as one.
func (b *Box) step(d int) int {
	joined := func(i int) bool {
		r := b.text[i]
		return unicode.Is(unicode.Mn, r) || r == 0x200D || r >= 0x1F3FB && r <= 0x1F3FF || i > 0 && b.text[i-1] == 0x200D
	}
	i := b.at + d
	for i > 0 && i < len(b.text) && joined(i) {
		i += d
	}
	return max(0, min(len(b.text), i))
}

func (b *Box) cut(from, to int) {
	b.text = append(b.text[:from], b.text[to:]...)
	b.at = from
}
