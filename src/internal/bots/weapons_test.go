package bots

import (
	"math"
	"testing"

	"renascido/internal/brain"
	"renascido/internal/nav"
	"renascido/internal/netid"
	"renascido/internal/signaling"
	"renascido/internal/usercmd"
)

func TestWeaponIndex(t *testing.T) {
	for w, want := range map[uint16]uint32{0x6000: 0x23, 0x6200: 0x25, 0x7000: 45, 0x7201: 48, 0x7300: 50, 0x7400: 54, 0x8100: 62, 0x8300: 64} {
		if got, ok := weaponIndex(w); !ok || got != want {
			t.Errorf("%#x: %d, want %d", w, got, want)
		}
	}
	for _, w := range []uint16{0, 1, 0x7304, 0xffff} {
		if _, ok := weaponIndex(w); ok {
			t.Errorf("%#x is no gun to report", w)
		}
	}
}

// What a bot holds counts what it was handed too: with two it leaves the capsules on the map to the others.
func TestCapsulesHandedCount(t *testing.T) {
	near := []Item{{Hash: 1, Kind: ItemCapsule, X: 5}}
	way := func(v nav.Vec) (float64, bool) { return math.Hypot(v[0], v[2]), true }
	for _, c := range []struct {
		found, handed int
		goes          bool
	}{{0, 0, true}, {1, 0, true}, {0, 1, true}, {1, 1, false}, {2, 0, false}, {0, 2, false}} {
		e := newErrands(0)
		e.virus, e.handed = c.found, c.handed
		if _, goes := e.pick(1, nav.Vec{}, near, 1, true, false, 30, nil, way); goes != c.goes {
			t.Errorf("%d found and %d handed: goes %v", c.found, c.handed, goes)
		}
	}
}

func TestSpecialWeaponsOnTheMap(t *testing.T) {
	for id, want := range map[uint32]ItemKind{0x53007000: ItemWeapon, 0x53007303: ItemWeapon, 0x53007400: ItemWeapon, 0x63009000: ItemOther, 0x7000: ItemOther, 0x15d: ItemCapsule} {
		if got := ItemKindOf(id); got != want {
			t.Errorf("%#x is a %s", id, got)
		}
	}
	way := func(v nav.Vec) (float64, bool) { return math.Hypot(v[0], v[2]), true }
	e := newErrands(0)
	for _, armed := range []bool{false, true} {
		e.armed = armed
		if _, goes := e.pick(1, nav.Vec{}, []Item{{Hash: 1, Kind: ItemWeapon, X: 5}}, 1, true, false, 30, nil, way); goes == armed {
			t.Errorf("room for no more %v, and it goes: %v", armed, goes)
		}
	}
}

// A whole use of a special weapon, with a game that puts it in the bot's hand a while after it is asked and takes it away
// when it is spent.
func TestUsesSpecialWeapon(t *testing.T) {
	for level := 0; level < 4; level++ {
		const host, bot, game, hz = uint32(41), uint32(51), uint32(61), 40.0
		navs, a, b := openPair(t)
		me, him := "obj_RemoteSlot_0102_1", "obj_RemoteSlot_0002_1"
		p := &Positions{HasItems: true, Slots: map[int]SlotPos{
			0: {Name: him, X: b[0], Y: b[1], Z: b[2]},
			1: {Name: me, X: a[0], Y: a[1], Z: a[2], HP: 1000, MaxHP: 1000, HasHP: true, HasGear: true, Gear: Gear{Hand: 0x8100, Slots: [4]uint16{0x500, 0x8100, 0, 0x7300}}},
		}}
		h := NewHandler(t.TempDir(), func(a string) string { return a }, func() *Positions { return p })
		h.Nav = navs
		h.kinds[bodyKindKey{host, game, 0}] = bodyKindSeen{name: him, kind: brain.Survivor, variant: "Jill", n: 1, form: true}
		st := newBotState(bot, game, 1)
		st.roundOn.Store(true)
		ch := netid.Char{Slot: 1, Life: 2, N: 1, Name: me}
		st.char, st.charID, st.kind, st.variant = &ch, []byte{1, 2, 3, 4}, "survivor", "Jill"
		h.states[[2]uint32{host, bot}] = st
		c := &Ctx{BotContext: &signaling.BotContext{PlayerNonce: host, BotNonce: bot, BotNumber: 1}, Game: game}
		syn := map[string]any{"hz": hz, "seconds": 90.0, "ai_level": float64(level), "speed": 3.9, "near": 7.0, "far": 14.0, "shoot": true, "survivor_skills": false}
		shots, last, asked, back := 0, 0, 0.0, false
		tick, lastSeq := 0, -1
		runStream(t, st, h, c, syn, int(80*hz), func() {
			tick++
			now := float64(tick) / hz
			if len(st.win) == 0 {
				return
			}
			cmd := st.win[len(st.win)-1]
			s := p.Slots[1]
			s.X, s.Y, s.Z = cmd.Pos[0], cmd.Pos[1], cmd.Pos[2]
			gun, place := cmd.V90&0xff, cmd.V90>>8&0xf
			switch {
			case gun == 62 && place == 2: // its own
				back = shots == 1
				if asked = 0; s.Gear.Hand != 0x8100 {
					s.Gear.Hand = 0x8100
				}
			case gun == 50 && place == 4:
				if asked == 0 {
					if asked = now; cmd.St88&usercmd.PrecedeChangeWeapon == 0 || int(cmd.Seq8a) == lastSeq {
						t.Errorf("level %d: the gun changed without the order", level)
					}
				}
				if now-asked > 0.7 {
					s.Gear.Hand = 0x7300
				}
			default:
				t.Fatalf("level %d: gun %d in place %d", level, gun, place)
			}
			if n := int(cmd.V94 >> 12 & 0xf); s.Gear.Hand == 0x7300 && cmd.V94&0x200 != 0 && n != last {
				last = n
				shots++
				if cmd.Aim == nil || cmd.St88&usercmd.PrecedeAttack == 0 {
					t.Errorf("level %d: a round without aim or trigger: %+v", level, cmd)
				} else if math.Hypot(cmd.Aim.A[0]-b[0], cmd.Aim.A[2]-b[2]) > 4 || cmd.Aim.A[1] > b[1]+0.8 {
					t.Errorf("level %d: aims at %v, not at the ground by the target", level, cmd.Aim.A)
				}
				s.Gear.Slots[3] = 0 // the game takes it away
			}
			lastSeq = int(cmd.Seq8a)
			p.Slots[1] = s
		})
		if shots != 1 || !back {
			t.Errorf("level %d: %d rounds of 1, back to its own gun %v", level, shots, back)
		}
	}
}
