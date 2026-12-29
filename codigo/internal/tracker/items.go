package tracker

import (
	"encoding/binary"
	"math"

	"renascido/internal/bots"
)

// What the bots need to look after themselves: the items lying on the map and the survivors' health. Small reads
// through the game's own pointers, once or twice a second; every value is checked, and anything that does not look
// right turns the feature off for that look, never the positions.
const (
	itemHostStatic  = 0x147c56248 - imageBase // app.village.ItemHost singleton
	typeTableStatic = 0x147c7e350 - imageBase // type table, 0x50 bytes a type
	survivorStatus  = 0x2804                  // app.village.survivor.SurvivorStatus
	maxSpots        = 256
	maxComponents   = 256
)

func (m *mem) u32(a uint64) (uint32, bool) {
	b := m.rd(a, 4)
	if len(b) != 4 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(b), true
}

func (m *mem) vec(a uint64) ([3]float64, bool) {
	b := m.rd(a, 12)
	var v [3]float64
	if len(b) != 12 {
		return v, false
	}
	for i := range v {
		f := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])))
		if math.IsNaN(f) || math.Abs(f) >= 5000 {
			return v, false
		}
		v[i] = f
	}
	return v, true
}

// items reads what lies on the map: ItemHost.SyncedItemSpots, a list of {hash, spot}; a spot holds its item id
// (0 = empty) and stands where its game object does. false = the list could not be read.
func (m *mem) items() ([]bots.Item, bool) {
	host := m.q(m.base + itemHostStatic)
	if host == 0 {
		return nil, false
	}
	if b := m.rd(host+0xc0, 1); len(b) != 1 || b[0] != 1 {
		return nil, false
	}
	list := m.q(host + 0xa0)
	if list == 0 {
		return nil, false
	}
	arr := m.q(list + 0x10)
	n, ok := m.u32(list + 0x18)
	if arr == 0 || !ok || n == 0 || n > maxSpots {
		return nil, false
	}
	refs := m.rd(arr+0x20, int(n)*8)
	if len(refs) != int(n)*8 {
		return nil, false
	}
	var out []bots.Item
	placed := false
	for i := 0; i < int(n); i++ {
		e := binary.LittleEndian.Uint64(refs[8*i:])
		if e == 0 {
			continue
		}
		hash := m.rd(e+0x10, 1)
		spot := m.q(e + 0x18)
		if len(hash) != 1 || spot == 0 {
			continue
		}
		id, ok := m.u32(spot + 0x88)
		if !ok {
			continue
		}
		p, ok := m.spotPos(spot)
		if !ok {
			continue
		}
		placed = true
		if kind := bots.ItemKindOf(id); kind != bots.ItemOther {
			out = append(out, bots.Item{Hash: hash[0], Kind: kind, X: p[0], Y: p[1], Z: p[2]})
		}
	}
	return out, placed
}

// spotPos is where an item spot stands. A transform without a parent keeps its place at +0x30; one with a parent has
// it, worked out, at +0xb0, unless it is marked as out of date.
func (m *mem) spotPos(spot uint64) ([3]float64, bool) {
	tr := m.q(m.q(spot+0x10) + 0x18)
	if tr == 0 {
		return [3]float64{}, false
	}
	if parent := m.q(tr + 0x60); parent == 0 || parent&1 == 1 {
		return m.vec(tr + 0x30)
	}
	if b := m.rd(tr+0xd1, 1); len(b) != 1 || b[0] != 0 {
		return [3]float64{}, false
	}
	return m.vec(tr + 0xb0)
}

// typeOf is the index of a managed object's type (-1: not one).
func (m *mem) typeOf(o uint64) int {
	tb := m.q(m.base + typeTableStatic)
	if o == 0 || tb == 0 {
		return -1
	}
	td := m.q(m.q(o))
	if td < tb || (td-tb)%0x50 != 0 || (td-tb)/0x50 > 0x1021b {
		return -1
	}
	return int((td - tb) / 0x50)
}

// body is what is remembered of one player body, by its name.
type body struct {
	name   string
	status uint64 // its SurvivorStatus component
	tries  int
	top    int // the most health it was seen with: a body is born with all of it
}

// health reads a survivor's hit points. The component is looked for a few times on a new body (it may still be
// coming up) and checked again on every read, since a body that is gone leaves its memory to something else.
func (m *mem) health(o obj, b *body) (int, int, bool) {
	if b.name != o.name {
		*b = body{name: o.name}
	}
	owner := m.q(o.addr + 0x10)
	if owner == 0 {
		return 0, 0, false
	}
	if b.status == 0 {
		if b.tries >= 8 {
			return 0, 0, false
		}
		b.tries++
		c := m.q(owner + 0x18)
		for i := 0; c != 0 && i < maxComponents; i++ {
			if m.typeOf(c) == survivorStatus {
				b.status = c
				break
			}
			c = m.q(c + 0x18)
		}
		if b.status == 0 {
			return 0, 0, false
		}
	}
	if m.q(b.status+0x10) != owner || m.typeOf(b.status) != survivorStatus {
		b.status = 0
		return 0, 0, false
	}
	hp, ok1 := m.u32(b.status + 0x240)
	top, ok2 := m.u32(b.status + 0x23c)
	if !ok1 || !ok2 || hp > 30000 {
		return 0, 0, false
	}
	b.top = max(b.top, int(hp))
	if top >= 100 && top <= 30000 {
		b.top = max(b.top, int(top))
	}
	if b.top < 100 {
		return 0, 0, false
	}
	return int(hp), b.top, true
}
