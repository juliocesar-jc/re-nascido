package keeper

import (
	"encoding/binary"
	"testing"
)

func scriptGame(base uint64, mode uint32) fakeMemory {
	sel := make([]byte, 0x90)
	binary.LittleEndian.PutUint32(sel[modeAt:], mode)
	g := fakeMemory{base + modeSelectorRVA: binary.LittleEndian.AppendUint64(nil, 0x90000), 0x90000: sel}
	for _, s := range scriptSpots {
		g[base+uint64(s.rva)] = append([]byte(nil), s.code...)
	}
	return g
}

func TestScripts(t *testing.T) {
	const base = 0x7ff600000000
	jumps := func(g fakeMemory) (r [3]byte) {
		for i, s := range scriptSpots {
			r[i] = g[base+uint64(s.rva)][s.at]
		}
		return r
	}
	match, menu := [3]byte{jump, jump, ret}, [3]byte{jumpIf, jumpIf, 0x40}
	if jumps(scriptGame(base, 0)) != menu {
		t.Fatal("the byte that changes is not the one meant")
	}
	for mode, want := range map[uint32]bool{0: true, 1: false, 2: false, 3: true, 4: false, 0xffffffff: false} {
		if match, known := inMatch(scriptGame(base, mode), base); match != want || !known {
			t.Errorf("mode %d: match %v, known %v", mode, match, known)
		}
	}
	if _, known := inMatch(fakeMemory{}, base); known {
		t.Error("a game still loading says it knows")
	}
	g := scriptGame(base, 0)
	if !setScripts(g, base, true) || jumps(g) != match || setScripts(g, base, true) {
		t.Errorf("off: %x", jumps(g))
	}
	if !setScripts(g, base, false) || jumps(g) != menu || setScripts(g, base, false) {
		t.Errorf("back: %x", jumps(g))
	}
	for i, s := range scriptSpots { // another version of the game: no place is touched
		g := scriptGame(base, 0)
		g[base+uint64(s.rva)][1] ^= 0xff
		if setScripts(g, base, true) || jumps(g) != menu {
			t.Errorf("touched a game we do not know (place %d)", i)
		}
	}
}
