package keeper

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestStayPut(t *testing.T) {
	const base, mgr, list = 0x7ff600000000, 0x90000, 0xa0000
	game := func(on byte, copies uint32) fakeMemory {
		m, l := make([]byte, 0xe0), make([]byte, 0x20)
		m[jackScene], m[jackScene+1] = on, 1
		binary.LittleEndian.PutUint64(m[jackList:], list)
		binary.LittleEndian.PutUint32(l[0x18:], copies)
		return fakeMemory{base + jackRVA: binary.LittleEndian.AppendUint64(nil, mgr), base + jackAsk: bytes.Clone(jackCode), mgr: m, list: l}
	}
	g := game(1, 0)
	if !stayPut(g, base) || g[mgr][jackScene] != 0 || g[mgr][jackScene+1] != 1 || stayPut(g, base) {
		t.Error("the scene is not turned off, or something else was")
	}
	if g := game(1, 2); stayPut(g, base) || g[mgr][jackScene] != 1 {
		t.Error("turned off in the middle of a scene")
	}
	other := game(1, 0)
	other[base+jackAsk][6]++
	if stayPut(other, base) || other[mgr][jackScene] != 1 {
		t.Error("touched a game we do not know")
	}
	if stayPut(fakeMemory{}, base) {
		t.Error("touched a game still loading")
	}
}
