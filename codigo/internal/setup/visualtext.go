package setup

import (
	"encoding/binary"
	"errors"
	"strings"
	"unicode/utf16"
)

// The game's texts that get a word of ours, in English and in Portuguese. The other languages stay as they are. Each
// file of texts is read from the player's game, changed here and put in our archive: we carry only our own phrases.

const (
	textEnglish    = 1
	textPortuguese = 10
)

// red is how the game writes a phrase in our red.
func red(t string) string { return "<COLOR E0263C>" + t + "</COLOR>" }

// tipLines go at the end of the loading tips, one for each tip in turn: {English, Portuguese}. One line each, because
// the game only has room for four lines above "Cycle tips".
var tipLines = [][2]string{
	{"Thanks for playing RE:NASCIDO!", "Obrigado por jogar o RE:NASCIDO!"},
	{"RE:NASCIDO brought RE:VERSE back.", "O RE:NASCIDO trouxe o RE:VERSE de volta."},
	{"Good to have you here. Welcome to RE:NASCIDO.", "Que bom ter você aqui. Boas-vindas ao RE:NASCIDO."},
	{"RE:NASCIDO lives because you keep playing.", "O RE:NASCIDO vive porque você continua jogando."},
	{"A fan project, not an official product.", "Projeto de fã, não é um produto oficial."},
}

var textBack = [2]string{
	"The game is back, on a server made by fans.\r\nPlay with friends or against bots.\r\nThank you for playing!",
	"O jogo voltou, num servidor feito por fãs.\r\nJogue com amigos ou contra bots.\r\nObrigado por jogar!",
}

// textFiles are the files of texts we change, by the hashes of their names, and the messages replaced in each.
var textFiles = []struct {
	id    uint64
	swaps map[string][2]string
}{
	{0xe7d62d36_b42d2493, map[string][2]string{"Msg_Loading_Animation": {"Reviving...", "Renascendo..."}}},
	{0x26ba56da_89b5d3c7, map[string][2]string{"Msg_Lobby_Exit_Dialog": {
		red("Thanks for playing RE:NASCIDO!") + "\r\nQuit the game?", red("Obrigado por jogar o RE:NASCIDO!") + "\r\nSair do jogo?"}}},
	{0x0b0b7835_81142d64, map[string][2]string{"Msg_UpdateInfo_Title": {"Welcome to RE:NASCIDO", "Boas-vindas ao RE:NASCIDO"}}},
	{0xb7c2f2d6_05eea254, map[string][2]string{"Msg_UpdateInfo_TU3": textBack, "Msg_UpdateInfo_TU3_A": textBack}},
}

// textKey is what the game scrambles its texts with.
var textKey = [16]byte{0xCF, 0xCE, 0xFB, 0xF8, 0xEC, 0x0A, 0x33, 0x66, 0x93, 0xA9, 0x1D, 0x93, 0x50, 0x39, 0x5F, 0x09}

// unscramble makes the texts in b readable, from where they start.
func unscramble(b []byte, from int) {
	prev := byte(0)
	for i := from; i < len(b); i++ {
		c := b[i]
		b[i] = c ^ prev ^ textKey[(i-from)&15]
		prev = c
	}
}

// scramble is the other way.
func scramble(b []byte, from int) {
	prev := byte(0)
	for i := from; i < len(b); i++ {
		prev = b[i] ^ prev ^ textKey[(i-from)&15]
		b[i] = prev
	}
}

var errText = errors.New("texts of the game in a form we do not know")

// changeTexts gives a file of texts (GMSG, version 17) with our messages in place of the game's and our lines at the
// end of the loading tips. New texts go at the end of the file, and what pointed at the old ones points at them.
func changeTexts(raw []byte, swaps map[string][2]string) ([]byte, error) {
	le := binary.LittleEndian
	if len(raw) < 72 || le.Uint32(raw) != 17 || string(raw[4:8]) != "GMSG" {
		return nil, errText
	}
	b := append([]byte(nil), raw...)
	start := le.Uint64(b[32:])
	if start > uint64(len(b)) {
		return nil, errText
	}
	unscramble(b, int(start))
	n, langs, langsAt := uint64(le.Uint32(b[16:])), uint64(le.Uint32(b[24:])), le.Uint64(b[48:])
	size := uint64(len(b))
	if langs <= textPortuguese || n > size/8 || langsAt > size || langs*4 > size-langsAt ||
		le.Uint32(b[langsAt+textEnglish*4:]) != textEnglish || le.Uint32(b[langsAt+textPortuguese*4:]) != textPortuguese {
		return nil, errText
	}
	text := func(at uint64) ([]uint16, bool) {
		var u []uint16
		for ; at+2 <= size; at += 2 {
			c := le.Uint16(b[at:])
			if c == 0 {
				return u, true
			}
			u = append(u, c)
		}
		return nil, false
	}
	var added []byte
	done, tips := map[string]bool{}, 0
	for i := uint64(0); i < n; i++ {
		if 72+i*8+8 > size {
			return nil, errText
		}
		entry := le.Uint64(b[72+i*8:])
		if entry > size || 40+langs*8 > size-entry {
			return nil, errText
		}
		name16, ok := text(le.Uint64(b[entry+24:]))
		if !ok {
			return nil, errText
		}
		name := string(utf16.Decode(name16))
		var now [2][]uint16
		for j, l := range []uint64{textEnglish, textPortuguese} {
			if now[j], ok = text(le.Uint64(b[entry+40+l*8:])); !ok {
				return nil, errText
			}
		}
		var next [2][]uint16
		if swap, ok := swaps[name]; ok {
			done[name] = true
			next = [2][]uint16{utf16.Encode([]rune(swap[0])), utf16.Encode([]rune(swap[1]))}
		} else if isTip(name) && !strings.Contains(string(utf16.Decode(now[0])), "Rejected") {
			line := tipLines[tips%len(tipLines)]
			tips++
			for j, t := range now {
				lines := 1
				for _, c := range t {
					if c == '\n' {
						lines++
					}
				}
				if lines > 3 {
					continue // no room for one more line
				}
				gap := "\r\n\r\n"
				if lines > 2 {
					gap = "\r\n"
				}
				next[j] = append(append([]uint16(nil), t...), utf16.Encode([]rune(gap+red(line[j])))...)
			}
		}
		for j, l := range []uint64{textEnglish, textPortuguese} {
			if next[j] == nil {
				continue
			}
			le.PutUint64(b[entry+40+l*8:], size+uint64(len(added)))
			for _, c := range next[j] {
				added = le.AppendUint16(added, c)
			}
			added = append(added, 0, 0)
		}
	}
	for name := range swaps {
		if !done[name] {
			return nil, errText
		}
	}
	b = append(b, added...)
	scramble(b, int(start))
	return b, nil
}

// isTip tells the loading tips that take one of our lines.
func isTip(name string) bool {
	for _, kind := range []string{"DeathMatch", "General", "Tutorial"} {
		if strings.HasPrefix(name, "Msg_LoadingTip_"+kind+"_") {
			return true
		}
	}
	return false
}
