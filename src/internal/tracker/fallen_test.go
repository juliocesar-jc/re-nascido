package tracker

import (
	"encoding/binary"
	"testing"
)

type fakeGame map[uint64]byte

func (g fakeGame) Read(a uint64, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		v, ok := g[a+uint64(i)]
		if !ok {
			return nil
		}
		b[i] = v
	}
	return b
}
func (fakeGame) Alive() bool  { return true }
func (fakeGame) Close()       {}
func (fakeGame) Base() uint64 { return 0x10000000 }
func (fakeGame) PID() int     { return 1 }

func (g fakeGame) q(a, v uint64) {
	for i, x := range binary.LittleEndian.AppendUint64(nil, v) {
		g[a+uint64(i)] = x
	}
}

// A creature is dead while its action, on the layer that counts, is one of the ways to die.
func TestFallen(t *testing.T) {
	const obj0, owner, other, think, list, arr, layerA, layerB, state, types = 0x1000, 0x2000, 0x3000, 0x4000, 0x5000, 0x6000, 0x7000, 0x8000, 0x9000, 0x20000000
	g := fakeGame{}
	g.q(0x10000000+typeTableStatic, types)
	object := func(at, vt uint64, typ int) { g.q(at, vt); g.q(vt, types+uint64(typ)*0x50) }
	g.q(obj0+0x10, owner)
	g.q(owner+0x18, other)
	object(other, 0xa000, 5)
	g.q(other+0x18, think)
	object(think, 0xb000, creatureThink)
	g.q(think+0x10, owner)
	g.q(think+0x18, 0)
	g.q(think+0x60, list)
	g.q(think+0x120, 0) // the layer that counts
	g.q(list+0x10, arr)
	g.q(list+0x18, 2)
	g.q(arr+0x20, layerA)
	g.q(arr+0x28, layerB)
	g.q(layerA+0x28, 2)
	g.q(layerB+0x28, 0)
	g.q(layerB+0x10, state)
	m := &mem{p: g, base: g.Base()}
	for act, dead := range map[uint64]bool{0: false, 1: false, 2000: false, 4999: false, 5000: true, 5003: true, 0xffffffff: false} {
		g.q(state+0x10, act)
		if got, ok := m.fallen(obj{1, obj0, "x"}, &body{}); !ok || got != dead {
			t.Errorf("action %d: dead %v, read %v", act, got, ok)
		}
	}
	object(think, 0xb000, 5) // a survivor has no such component
	if _, ok := m.fallen(obj{1, obj0, "x"}, &body{}); ok {
		t.Error("read from a body that is no creature")
	}
}
