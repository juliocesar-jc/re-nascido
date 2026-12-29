package keeper

import (
	"encoding/binary"
	"math"
	"testing"
)

// fakeMemory is a game made of a few pieces.
type fakeMemory map[uint64][]byte

func (f fakeMemory) piece(at uint64, n int) []byte {
	for from, b := range f {
		if at >= from && at+uint64(n) <= from+uint64(len(b)) {
			return b[at-from:][:n]
		}
	}
	return nil
}

func (f fakeMemory) read(at uint64, n int) []byte { return f.piece(at, n) }

func (f fakeMemory) write(at uint64, b []byte) bool {
	p := f.piece(at, len(b))
	copy(p, b)
	return p != nil
}

func TestRoundLength(t *testing.T) {
	const base = 0x7ff600000000
	le := binary.LittleEndian
	settings := func(v ...uint32) []byte {
		b := make([]byte, 0x20)
		for _, x := range v {
			b = le.AppendUint32(b, x)
		}
		return b
	}
	game := func() fakeMemory {
		mode, mgr, timer := make([]byte, 0x60), make([]byte, 0x78), make([]byte, 0x20)
		le.PutUint64(mode[modeSetting:], 0x30000)
		le.PutUint64(mgr[timeTimer:], 0x50000)
		le.PutUint32(timer[timerLimit:], math.Float32bits(120))
		return fakeMemory{base + countRVA: append([]byte(nil), countCode...),
			base + modeRVA: le.AppendUint64(nil, 0x20000), 0x20000: mode, 0x30000: settings(3, 300, 60, math.Float32bits(8)),
			base + timeRVA: le.AppendUint64(nil, 0x40000), 0x40000: mgr, 0x50000: timer}
	}
	length := func(g fakeMemory) uint32 { return le.Uint32(g[0x30000][settingAt+4:]) }

	g := game()
	if !knownCount(g, base) {
		t.Error("the game we know was not recognised")
	}
	for _, x := range []struct {
		want    int
		length  uint32
		changed bool
	}{{0, 300, false}, {60, 60, true}, {60, 60, false}, {1800, 1800, true}, {0, 300, true}, {5, 300, false}, {9999, 300, false}} {
		if changed := setRound(g, base, x.want); changed != x.changed || length(g) != x.length {
			t.Errorf("want %d: changed %v, length %d", x.want, changed, length(g))
		}
	}
	if s := g[0x30000][settingAt:]; le.Uint32(s) != 3 || le.Uint32(s[8:]) != 60 || le.Uint32(s[12:]) != math.Float32bits(8) {
		t.Error("the other settings changed")
	}
	if n := roundNow(g, base); n != 120 {
		t.Errorf("the clock counts from %d", n)
	}

	// what is not the settings we know is never written to
	g = game()
	g[0x30000] = settings(3, 300, 0x41414141)
	if setRound(g, base, 60) || length(g) != 300 {
		t.Error("wrote to something else")
	}
	g = game()
	g[base+countRVA][3] ^= 1
	if knownCount(g, base) {
		t.Error("took another game for the one we know")
	}
	if e := (fakeMemory{}); setRound(e, base, 60) || roundNow(e, base) != 0 || knownCount(e, base) {
		t.Error("a game that is still loading has no clock")
	}
}
