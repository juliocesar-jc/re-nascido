package bots

import (
	"cmp"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"renascido/internal/brain"
	"renascido/internal/nav"
	"renascido/internal/netid"
	"renascido/internal/paths"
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

// specialRun is a bot with a launcher in its bag, on the real map, with a game that puts guns in its hand a while after it
// is asked for them. refuses: the round never leaves. deaf: orders for its own gun the game does not hear. dry: the bot
// has no round left for its own gun. near: the other one stands on top of it.
// closes: it rushes up to the bot once the launcher is out.
type specialRun struct {
	refuses, dry, near, closes bool
	deaf, level                int
	variant                    string
}

type specialResult struct {
	shots, orders int     // rounds let go, and orders to change guns
	own           float64 // when it last got its own gun back (-1: it does not have it)
	ownShots      int     // rounds from its own gun after that
	silent        float64 // the longest it went without a round
	hidden        int     // abilities that began under an order to change guns
}

func (r specialRun) play(t *testing.T) (res specialResult) {
	const host, bot, game, hz = uint32(41), uint32(51), uint32(61), 40.0
	brain.Reset() // the bots of the run before are kept there, with their maps
	defer brain.Reset()
	navs, a, b := openPair(t)
	if r.near {
		b = nav.Vec{a[0] + 0.8, a[1], a[2]}
	}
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
	st.char, st.charID, st.kind, st.variant = &ch, []byte{1, 2, 3, 4}, "survivor", cmp.Or(r.variant, "Jill")
	h.states[[2]uint32{host, bot}] = st
	c := &Ctx{BotContext: &signaling.BotContext{PlayerNonce: host, BotNonce: bot, BotNumber: 1}, Game: game}
	syn := map[string]any{"hz": hz, "seconds": 90.0, "ai_level": float64(r.level), "speed": 3.9, "near": 7.0, "far": 14.0, "shoot": true, "survivor_skills": r.variant != "", "skill_chance": 1.0, "infinite_ammo": r.closes}
	quiet, skill := 0.0, false
	tick, last, lastSeq, asked, want, heard := 0, -1, -1, 0.0, uint32(62), 0
	res.own = -1
	runStream(t, st, h, c, syn, int(80*hz), func() {
		tick++
		now := float64(tick) / hz
		if len(st.win) == 0 {
			return
		}
		if r.dry && tick < 4 {
			st.combat.ammo, st.errand.reserve = 0, 0
		}
		cmd := st.win[len(st.win)-1]
		s := p.Slots[1]
		s.X, s.Y, s.Z = cmd.Pos[0], cmd.Pos[1], cmd.Pos[2]
		o := p.Slots[0]
		o.Yaw, o.HasYaw = now, true // it looks about: somebody who never moves is taken for dead
		p.Slots[0] = o
		if o := p.Slots[0]; r.closes && s.Gear.Hand == 0x7300 {
			if d := math.Hypot(s.X-o.X, s.Z-o.Z); d > 1.8 {
				to := nav.Vec{o.X + (s.X-o.X)/d*20/hz, o.Y, o.Z + (s.Z-o.Z)/d*20/hz}
				if m := navs.MapAt(to); m != nil && m.Walkable(nav.Vec{o.X, o.Y, o.Z}, to) { // not into the walls
					o.X, o.Z = to[0], to[2]
					p.Slots[0] = o
				}
			}
		}
		if on := st.skillSlot != 0; on && !skill && cmd.St88&usercmd.PrecedeChangeWeapon != 0 {
			res.hidden++
		}
		skill = st.skillSlot != 0
		if r.near { // it follows the bot around
			o := p.Slots[0]
			o.X, o.Z = s.X+0.8, s.Z
			p.Slots[0] = o
		}
		gun, place := cmd.V90&0xff, cmd.V90>>8&0xf
		if !(gun == 62 && place == 2) && !(gun == 50 && place == 4) {
			t.Fatalf("%+v: gun %d in place %d", r, gun, place)
		}
		if order := cmd.St88&usercmd.PrecedeChangeWeapon != 0; order && int(cmd.Seq8a) != lastSeq {
			res.orders++
			if gun == 62 && r.deaf > 0 {
				r.deaf-- // a roll was in the way
			} else {
				asked, heard = now, int(gun)
			}
		} else if gun != want && !order {
			t.Errorf("%+v: the gun changed without the order", r)
		}
		want = gun
		if asked > 0 && now-asked > 0.7 {
			if asked = 0; heard == 62 {
				s.Gear.Hand, res.own = 0x8100, now
			} else {
				s.Gear.Hand, res.own = 0x7300, -1
				quiet, res.silent = 0, 0 // from here on it counts
			}
		}
		quiet += 1 / hz
		if n := int(cmd.V94 >> 12 & 0xf); cmd.V94&0x200 != 0 && n != last {
			last, quiet = n, 0
			if gun == 62 {
				if res.own > 0 {
					res.ownShots++
				}
			} else {
				res.shots++
				if s.Gear.Hand != 0x7300 {
					t.Errorf("%+v: fires a gun that is not in its hand", r)
				}
				if o := p.Slots[0]; cmd.Aim == nil || cmd.St88&usercmd.PrecedeAttack == 0 {
					t.Errorf("%+v: a round without aim or trigger: %+v", r, cmd)
				} else if math.Hypot(cmd.Aim.A[0]-o.X, cmd.Aim.A[2]-o.Z) > 4 || cmd.Aim.A[1] > o.Y+0.8 {
					t.Errorf("%+v: aims at %v, not at the ground by the target", r, cmd.Aim.A)
				}
				if !r.refuses {
					s.Gear.Slots[3] = 0 // the game takes it away
				}
			}
		}
		res.silent = max(res.silent, quiet)
		if cmd.Aim == nil && cmd.St86 == usercmd.PetientHoldWheel|usercmd.PetientFocusHold {
			t.Errorf("%+v: the stance of firing with no aim", r)
		}
		lastSeq = int(cmd.Seq8a)
		p.Slots[1] = s
	})
	return res
}

func TestUsesSpecialWeapon(t *testing.T) {
	for level := 0; level < 4; level++ {
		if r := (specialRun{level: level}).play(t); r.shots != 1 || r.own < 0 || r.ownShots == 0 {
			t.Errorf("level %d: %+v", level, r)
		}
	}
}

// Whatever the game does with the order or with the round, the bot ends up with its own gun, firing.
func TestSpecialWeaponGoneWrong(t *testing.T) {
	if r := (specialRun{level: 3, refuses: true}).play(t); r.shots < 1 || r.shots > 4*mostRounds || r.ownShots == 0 {
		t.Errorf("the round never leaves: %+v", r)
	}
	if r := (specialRun{level: 3, deaf: 2}).play(t); r.shots != 1 || r.own < 0 || r.ownShots == 0 || r.orders < 4 {
		t.Errorf("two orders lost: %+v", r)
	}
	if r := (specialRun{level: 3, dry: true}).play(t); r.shots != 1 {
		t.Errorf("no rounds of its own, and it keeps the launcher in the bag: %+v", r)
	}
	if r := (specialRun{level: 3, near: true}).play(t); r.shots != 0 {
		t.Errorf("fires at its own feet: %+v", r)
	}
	for level := 0; level < 4; level++ {
		if r := (specialRun{level: level, closes: true}).play(t); r.silent > 5 {
			t.Errorf("level %d: somebody walked up to it, and it held a launcher it could not fire: %+v", level, r)
		}
	}
	for _, who := range []string{"Tundra", "NightHowl", "Claire"} {
		if r := (specialRun{level: 3, variant: who}).play(t); r.hidden > 0 {
			t.Errorf("%s: an ability began while it was changing guns: %+v", who, r)
		}
	}
}

// Infinite ammo switched on in the middle of a match reaches a bot that has nothing left.
func TestInfiniteAmmoReachesADryBot(t *testing.T) {
	navs, a, b := openPair(t)
	p := &Positions{HasItems: true, Slots: map[int]SlotPos{
		0: {Name: "obj_RemoteSlot_0002_1", X: b[0], Y: b[1], Z: b[2]},
		1: {Name: "obj_RemoteSlot_0102_1", X: a[0], Y: a[1], Z: a[2]}}}
	h, st, c := rig(t, "survivor", "Leon", p)
	h.Nav = navs
	h.script = map[string]any{"usercmd_synth": map[string]any{}}
	syn := map[string]any{"survivor_skills": false}
	for k, v := range rigSyn {
		syn[k] = v
	}
	os.MkdirAll(filepath.Dir(paths.Root(h.Root).BotScript()), 0o755)
	write := func(infinite bool, level int) {
		syn["infinite_ammo"], syn["ai_level"] = infinite, float64(level)
		b, _ := json.Marshal(map[string]any{"usercmd_synth": syn})
		os.WriteFile(paths.Root(h.Root).BotScript(), b, 0o644)
		h.scriptMT = 0
	}
	write(false, 3)
	n, shots := 0, 0
	runStream(t, st, h, c, syn, 20*20, func() {
		switch n++; n {
		case 100:
			st.combat.ammo, st.errand.reserve = 0, 0
			write(true, 1)
		case 140:
			shots = st.combat.shots
		}
	})
	if st.combat.shots <= shots {
		t.Error("it never fired again")
	}
	if got := st.brain.Level(); got != 1 {
		t.Errorf("the difficulty changed to 1 in the middle of the match, and the bot plays at %d", got)
	}
}
