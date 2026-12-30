package sfx

import (
	"encoding/binary"
	"errors"
	"math"
	"path/filepath"

	"renascido/internal/pak"
	"renascido/internal/wem"
)

// The sounds of the game's own menus, read from the player's copy, as the backgrounds are: the project ships none of
// them. Each one is used here for what the game uses it for; what the game has no sound for keeps ours.

// The bank of the menus, "ui", by the hashes of its name in the archive.
const uiBank = 0xb793042ccbbb52e1

// part is a sound of the bank as it goes into one of ours: when, how high (1 = as recorded) and how loud.
type part struct {
	at          float64
	n           uint32 // the number the bank knows it by
	pitch, loud float64
}

// as is a sound of the game just as it is.
func as(n uint32) []part { return []part{{0, n, 1, 1}} }

// The pieces the sounds put together here are made of.
const (
	menuTab  = 831847308  // SND_GUI_MAINMENU_TAB
	menuBack = 1025232349 // SND_GUI_MAINMENU_CANCEL
	friends  = 987328106  // SND_DF_UI_FRIENDLIST
)

// fromGame says what each moment takes from the bank. The names are the ones the game calls its sounds by. Who comes
// into the game and who leaves have no sound of their own there: theirs are put together from pieces of the menus.
var fromGame = map[ID][]part{
	Intro:   as(530399602),  // SND_GUI_TITLE_CONFIRM
	Move:    as(452534720),  // SND_GUI_MAINMENU_UD
	Turn:    as(222106690),  // SND_GUI_MAINMENU_LR
	Type:    as(51484347),   // SND_GUI_OPTIONMENU_UD: the game has no typing, this is its smallest tick
	Select:  as(1031447089), // SND_GUI_MAINMENU_CONFIRM
	Back:    as(1025232349), // SND_GUI_MAINMENU_CANCEL
	Tab:     as(831847308),  // SND_GUI_MAINMENU_TAB
	Popup:   as(517839839),  // SND_GUI_MAINMENU_GAMERULE_OPEN
	Error:   as(78658363),   // SND_DF_UI_UNLOCK_FAIL
	Start:   as(509132455),  // SND_DF_UI_START_COUNT_0
	Online:  as(168653351),  // SND_GUI_MAINMENU_READY
	Offline: as(421019953),  // SND_GUI_MAINMENU_UNREADY
	Found:   as(987328106),  // SND_DF_UI_FRIENDLIST
	Request: as(226390143),  // SND_DF_UI_REQUEST
	Unlock:  as(1033329066), // SND_DF_UI_UNLOCK
	Refused: as(865209521),  // SND_DF_UI_REVENGE_FAIL
	Joined:  {{0, menuTab, 1, .7}, {.11, friends, 1, .8}, {.23, friends, 1.26, 1}},
	Left:    {{0, friends, 1, .8}, {.12, friends, .75, .8}, {.24, menuBack, .9, 1}},
}

// FromGame reads the menu sounds of the game in dir, each as loud as ours of the same moment. One that cannot be read
// is left out.
func FromGame(dir string) (map[ID][]int16, error) {
	p, err := pak.Open(filepath.Join(dir, "re_chunk_000.pak"))
	if err != nil {
		return nil, err
	}
	defer p.Close()
	e, ok := p.ByID(uiBank)
	if !ok || e.Size > 16<<20 || e.CSize > 16<<20 {
		return nil, errors.New("sfx: no menu sounds in this copy of the game")
	}
	bank, err := p.Read(e, 0)
	if err != nil {
		return nil, err
	}
	files := bankSounds(bank)
	out := map[ID][]int16{}
	for id, parts := range fromGame {
		if pcm := assemble(files, parts, makers[id].peak); pcm != nil {
			out[id] = pcm
		}
	}
	if len(out) == 0 {
		return nil, errors.New("sfx: the menu sounds of this copy of the game cannot be read")
	}
	return out, nil
}

// bankSounds splits a sound bank into the files inside it, by number.
func bankSounds(b []byte) map[uint32][]byte {
	le := binary.LittleEndian
	var index, data []byte
	for o := 0; o+8 <= len(b); {
		n := int(le.Uint32(b[o+4:]))
		if n < 0 || n > len(b)-o-8 {
			break
		}
		switch string(b[o : o+4]) {
		case "DIDX":
			index = b[o+8 : o+8+n]
		case "DATA":
			data = b[o+8 : o+8+n]
		}
		o += 8 + n
	}
	out := map[uint32][]byte{}
	for i := 0; i+12 <= len(index); i += 12 {
		from, n := int(le.Uint32(index[i+4:])), int(le.Uint32(index[i+8:]))
		if from >= 0 && n >= 0 && from <= len(data) && n <= len(data)-from {
			out[le.Uint32(index[i:])] = data[from : from+n]
		}
	}
	return out
}

// assemble puts the pieces of one sound together, its loudest point at peak. nil = some piece cannot be read.
func assemble(files map[uint32][]byte, parts []part, peak float64) []int16 {
	var sum []float64
	for _, p := range parts {
		s, err := wem.Decode(files[p.n])
		if err != nil {
			return nil
		}
		pcm := ready(s, p.pitch, p.loud)
		if pcm == nil {
			return nil
		}
		at := int(p.at * Rate)
		if more := at + len(pcm) - len(sum); more > 0 {
			sum = append(sum, make([]float64, more)...)
		}
		for i, v := range pcm {
			sum[at+i] += v
		}
	}
	top := 0.0
	for _, v := range sum {
		top = max(top, math.Abs(v))
	}
	out := make([]int16, len(sum))
	for i, v := range sum {
		out[i] = int16(v / top * peak * math.MaxInt16)
	}
	return out
}

// ready turns a sound of the game into one channel at Rate, its loudest point at loud. A pitch over 1 makes it higher
// and shorter.
func ready(s wem.Sound, pitch, loud float64) []float64 {
	mono := make([]float64, len(s.Samples)/s.Channels)
	top := 0.0
	for i := range mono {
		for c := range s.Channels {
			mono[i] += float64(s.Samples[i*s.Channels+c]) / float64(s.Channels)
		}
		top = max(top, math.Abs(mono[i]))
	}
	if top < .001 {
		return nil
	}
	// Another rate is another spacing of the same curve: rebuilt from the eight samples on each side.
	const reach = 8
	step := float64(s.Rate) / Rate * pitch
	cut := min(1, 1/step) // nothing above what the new rate can carry
	out := make([]float64, int(float64(len(mono))/step))
	for i := range out {
		at := float64(i) * step
		sum := 0.0
		for k := int(at) - reach + 1; k <= int(at)+reach; k++ {
			if k < 0 || k >= len(mono) {
				continue
			}
			x := at - float64(k)
			w := .5 + .5*math.Cos(math.Pi*x/reach)
			if x != 0 {
				w *= math.Sin(math.Pi*cut*x) / (math.Pi * cut * x)
			}
			sum += mono[k] * w * cut
		}
		out[i] = sum / top * loud
	}
	return out
}
