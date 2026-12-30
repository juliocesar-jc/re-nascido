package tracker

import (
	"encoding/binary"
	"testing"

	"renascido/internal/bots"
)

func TestGear(t *testing.T) {
	const status, equip, list = 0x1000, 0x20000, 0x30000
	g := fakeGame{}
	d := func(a uint64, v uint32) {
		for i, x := range binary.LittleEndian.AppendUint32(nil, v) {
			g[a+uint64(i)] = x
		}
	}
	g.q(status+0x448, equip)
	g.q(equip+0x110, list)
	d(equip+0x90, 0x7300)
	d(list+0x1c, 4)
	for i, v := range []uint32{0x500, 0x8100, 0xffffffff, 0x7300} {
		d(list+0x20+uint64(4*i), v)
	}
	m := &mem{p: g, base: g.Base()}
	want := bots.Gear{Hand: 0x7300, Slots: [4]uint16{0x500, 0x8100, 0, 0x7300}}
	if got, ok := m.gear(status); !ok || got != want {
		t.Errorf("%+v %v", got, ok)
	}
	d(list+0x28, 0x7ff6e7c0) // memory that is something else by now
	if got, ok := m.gear(status); ok {
		t.Errorf("believed %+v", got)
	}
	d(list+0x28, 0xffffffff)
	d(list+0x1c, 7)
	if _, ok := m.gear(status); ok {
		t.Error("a list of seven")
	}
}

// Down is the tag of damage among those of the animation that is playing.
func TestDown(t *testing.T) {
	const status, tags, list = 0x1000, 0x20000, 0x30000
	g := fakeGame{}
	d := func(a uint64, v uint32) {
		for i, x := range binary.LittleEndian.AppendUint32(nil, v) {
			g[a+uint64(i)] = x
		}
	}
	g.q(status+0x328, tags)
	d(status+0x350, 0x1000)
	g[tags+0x10] = 1
	g.q(tags+0x18, list)
	d(list+0x1c, 1)
	m := &mem{p: g, base: g.Base()}
	for now, want := range map[uint32]bool{0x41: false, 0: false, 0x1000: true, 0x1041: true, 0x2000: false} {
		d(list+0x20, now)
		if got := m.down(status); got != want {
			t.Errorf("tags %#x: %v", now, got)
		}
	}
	d(list+0x20, 0x1000)
	g[tags+0x10] = 0 // no animation has its say
	if m.down(status) || m.down(0) {
		t.Error("down with nothing to tell it")
	}
	g[tags+0x10] = 1
	d(status+0x350, 0x7ff6e7c0) // memory that is something else by now
	if m.down(status) {
		t.Error("believed it")
	}
}
