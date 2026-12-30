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
	creatureThink   = 0xcd18                  // app.village.ThinkControl.PlayerBOWControllerThink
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
			out = append(out, bots.Item{Hash: hash[0], Kind: kind, Weapon: uint16(id), X: p[0], Y: p[1], Z: p[2]})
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
	name       string
	status     uint64 // its SurvivorStatus component
	tries      int
	think      uint64 // its PlayerBOWControllerThink component, if it is a creature
	thinkTries int
	top        int // the most health it was seen with: a body is born with all of it
}

// component finds a body's component of the given type (0: it has none).
func (m *mem) component(owner uint64, typ int) uint64 {
	c := m.q(owner + 0x18)
	for i := 0; c != 0 && i < maxComponents; i++ {
		if m.typeOf(c) == typ {
			return c
		}
		c = m.q(c + 0x18)
	}
	return 0
}

// The numbers of a creature's actions that are ways to die (EControlActionID, DIE_*).
const dieFirst, dieLast = 5000, 5999

// fallen tells whether a creature is dead. Its health is no use, the game keeps it scrambled; what the body is doing is
// there to read: the think's list of layers, each with its number and its action. ok = it could be read.
func (m *mem) fallen(o obj, b *body) (dead, ok bool) {
	if b.name != o.name {
		*b = body{name: o.name}
	}
	owner := m.q(o.addr + 0x10)
	if owner == 0 {
		return false, false
	}
	if b.think == 0 {
		if b.thinkTries >= 8 {
			return false, false
		}
		b.thinkTries++
		if b.think = m.component(owner, creatureThink); b.think == 0 {
			return false, false
		}
	}
	if m.q(b.think+0x10) != owner || m.typeOf(b.think) != creatureThink {
		b.think = 0
		return false, false
	}
	list := m.q(b.think + 0x60)
	layer, ok1 := m.u32(b.think + 0x120)
	arr := m.q(list + 0x10)
	n, ok2 := m.u32(list + 0x18)
	if list == 0 || arr == 0 || !ok1 || !ok2 || n > 8 {
		return false, false
	}
	for i := uint64(0); i < uint64(n); i++ {
		e := m.q(arr + 0x20 + 8*i)
		if no, ok := m.u32(e + 0x28); e == 0 || !ok || no != layer {
			continue
		}
		state := m.q(e + 0x10)
		if state == 0 {
			return false, false
		}
		act, ok := m.u32(state + 0x10)
		return ok && act >= dieFirst && act <= dieLast, ok
	}
	return false, false
}

// gear reads the guns of a survivor (app.village.survivor.Equipment): the one in hand and the four it can
// change to. The first two are the character's own, the others are for the special weapons found on the map.
func (m *mem) gear(status uint64) (g bots.Gear, ok bool) {
	e := m.q(status + 0x448)
	list := m.q(e + 0x110)
	if e == 0 || list == 0 {
		return g, false
	}
	if n, ok := m.u32(list + 0x1c); !ok || n != 4 {
		return g, false
	}
	b := m.rd(list+0x20, 16)
	hand, ok := m.u32(e + 0x90)
	if len(b) != 16 || !ok {
		return g, false
	}
	gun := func(v uint32) (uint16, bool) {
		if v == 0xffffffff {
			return 0, true
		}
		return uint16(v), v < 0x10000
	}
	for i := range g.Slots {
		if g.Slots[i], ok = gun(binary.LittleEndian.Uint32(b[4*i:])); !ok {
			return bots.Gear{}, false
		}
	}
	if g.Hand, ok = gun(hand); !ok || g.Slots[1] == 0 {
		return bots.Gear{}, false
	}
	return g, true
}

// down tells whether a survivor is staggered, thrown, shocked or on the floor: the game's own question for it
// (SurvivorStatus.IsReaction), which is whether the animation playing carries the tag of damage. A person has no say over
// the body meanwhile.
func (m *mem) down(status uint64) bool {
	tags := m.q(status + 0x328)
	bit, ok := m.u32(status + 0x350)
	if status == 0 || tags == 0 || !ok || bit == 0 || bit&(bit-1) != 0 {
		return false
	}
	if on := m.rd(tags+0x10, 1); len(on) != 1 || on[0] != 1 {
		return false
	}
	list := m.q(tags + 0x18)
	if n, ok := m.u32(list + 0x1c); list == 0 || !ok || n == 0 || n > 64 {
		return false
	}
	now, ok := m.u32(list + 0x20)
	return ok && now&bit != 0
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
		if b.status = m.component(owner, survivorStatus); b.status == 0 {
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
