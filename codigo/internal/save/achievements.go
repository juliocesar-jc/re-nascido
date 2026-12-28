package save

import (
	"bytes"
	"errors"
)

// The game keeps the achievements it has cleared in its own system data inside the save
// (NeoRecordManager.SystemSaveData.IsClearedRecord: one true/false per achievement, in the game's order). That is what
// makes the achievements work without Steam: the game records them there, and the launcher reads and writes this
// list for the external copy of the game.

const (
	recordSaveClass = 0x2a68cf18 // NeoRecordManager.SystemSaveData
	clearedField    = "IsClearedRecord"
)

var errNoRecord = errors.New("o save não trouxe a lista de conquistas do jogo")

func clearedMember(all []entry) (*member, error) {
	var made *member
	found := 0
	each(all, recordSaveClass, func(o *object) {
		if f := o.get(clearedField); f != nil && f.list && f.kind == 2 && f.size == 1 && f.objects == 0 && len(f.raw) >= int(f.n) {
			found++
			made = f
		}
	})
	if found != 1 {
		return nil, errNoRecord
	}
	return made, nil
}

// Cleared returns one flag per achievement, in the game's order (index 0 = achievement "1").
func (s *Save) Cleared() ([]bool, error) {
	all, ok := parse(s.body)
	if !ok {
		return nil, errFormat
	}
	f, err := clearedMember(all)
	if err != nil {
		return nil, err
	}
	bits := make([]bool, f.n)
	for i := range bits {
		bits[i] = f.raw[i] != 0
	}
	return bits, nil
}

// SetCleared turns the achievements in want on or off in the game's own list; ids are the game's numbers (1 to 12).
// Other achievements, the padding bytes and everything else in the save stay as they are.
func (s *Save) SetCleared(want map[int]bool) (bool, error) {
	body := bytes.Clone(s.body) // nothing in s.body changes unless every id and the rebuilt save check out
	all, ok := parse(body)
	if !ok {
		return false, errFormat
	}
	f, err := clearedMember(all)
	if err != nil {
		return false, err
	}
	for id := range want {
		if id < 1 || id > int(f.n) {
			return false, errors.New("conquista fora da lista")
		}
	}
	changed := false
	for id, on := range want {
		v := byte(0)
		if on {
			v = 1
		}
		if f.raw[id-1] != v {
			f.raw[id-1], changed = v, true
		}
	}
	if !changed {
		return false, nil
	}
	out := join(all)
	again, ok := parse(out)
	if !ok || len(again) != len(all) {
		return false, errFormat
	}
	rp, err := find(out, 0x9bf974cb, "_RP")
	cp, err2 := find(out, 0x8b7fb2da, "accumulatedCP")
	if err != nil || err2 != nil || !same(s.body[s.rp:s.rp+8], out[rp:rp+8]) || !same(s.body[s.cp:s.cp+8], out[cp:cp+8]) {
		return false, errFormat
	}
	s.body, s.rp, s.cp = out, rp, cp
	return true, nil
}
