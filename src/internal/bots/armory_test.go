package bots

import (
	"bytes"
	"encoding/hex"
	"math"
	"testing"

	"renascido/internal/usercmd"
)

func TestWeaponMessage(t *testing.T) {
	up, down := weaponMsg(2, 0x501, 0x7300, false), weaponMsg(2, 0x501, 0x7300, true)
	if !bytes.HasSuffix(up, unhexed(t, "cea2149808ce53007300ca424800000100c2")) || !bytes.HasSuffix(down, unhexed(t, "cea2149808ce53007300ca424800000101c2")) {
		t.Errorf("%x\n%x", up, down)
	}
	if c := capsuleMsg(2, 0x501); !bytes.Equal(up[:len(up)-18], c[:len(c)-16]) {
		t.Errorf("not addressed like a capsule:\n%x\n%x", up, c)
	}
}

func unhexed(t *testing.T, s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// play runs secs of one bot with armUp alone and returns how many weapons it was handed. each may change the match.
func handedOut(t *testing.T, level int, secs float64, each func(now float64, p *Positions)) int {
	p := &Positions{HasItems: true, Slots: map[int]SlotPos{
		0: {Name: "obj_RemoteSlot_0002_1", HP: 600, MaxHP: 600, HasHP: true, HasGear: true, Gear: Gear{Hand: 0x6000, Slots: [4]uint16{0x200, 0x6000, 0, 0}}},
		1: {Name: "obj_RemoteSlot_0102_1", HP: 600, MaxHP: 600, HasHP: true, HasGear: true, Gear: Gear{Hand: 0x6000, Slots: [4]uint16{0x200, 0x6000, 0, 0}}}}}
	h, st, c := rig(t, "survivor", "Leon", p)
	h.slots[[2]uint32{c.PlayerNonce, c.BotNonce}] = 1
	n := 0
	c.Schedule = func(_ float64, make func() []byte) {
		n++
		s := p.Slots[1]
		s.Gear.Slots[2] = st.share.what // the game puts it there
		p.Slots[1] = s
	}
	for now := 1.0; now < secs; now += 0.05 {
		each(now, p)
		h.armUp(c, st, now, p, p.Slots[1], level)
	}
	return n
}

// Nothing is handed out before the match has shown a special weapon. A person who picks one up gives one to the bots.
func TestAPersonsPickupGivesTheBotsOne(t *testing.T) {
	for level := 0; level < 4; level++ {
		if n := handedOut(t, level, 40, func(float64, *Positions) {}); n != 0 {
			t.Fatalf("level %d: %d handed out with none in the match", level, n)
		}
		for i := 0; i < 20; i++ {
			n := handedOut(t, level, 12, func(now float64, p *Positions) {
				if s := p.Slots[0]; now > 3 {
					s.Gear.Slots[3] = 0x7201
					p.Slots[0] = s
				}
			})
			if n != 1 {
				t.Fatalf("level %d: the bot was handed %d", level, n)
			}
		}
	}
}

// What a person has fired is not a pickup, nor is a new body.
func TestOnlyAPickupCounts(t *testing.T) {
	old := armChance
	armChance = [4]float64{}
	defer func() { armChance = old }()
	n := handedOut(t, 3, 40, func(now float64, p *Positions) {
		p.Items = []Item{{Hash: 1, Kind: ItemWeapon, Weapon: 0x7300, X: 90}}
		s := p.Slots[0]
		switch {
		case now < 2:
			s.Gear.Slots[2] = 0x7300 // it had this one before anybody looked
		case now < 20:
			s.Gear.Slots[2] = 0
		default:
			s.Name = "obj_RemoteSlot_0002_7"
		}
		p.Slots[0] = s
	})
	if n != 0 {
		t.Errorf("%d handed out", n)
	}
}

// Once they have turned up on the map, a bot may be born to one: more often the higher the difficulty.
func TestBotsAreBornToWeapons(t *testing.T) {
	for level, want := range armChance {
		n := 0
		const lives = 600
		for i := 0; i < lives; i++ {
			n += handedOut(t, level, 9, func(_ float64, p *Positions) { p.Items = []Item{{Hash: 1, Kind: ItemWeapon, Weapon: 0x7300, X: 90}} })
		}
		if got := float64(n) / lives; math.Abs(got-want) > .07 {
			t.Errorf("level %d: %.2f of the lives, want %.2f", level, got, want)
		}
	}
}

// Staggered or thrown, a bot does nothing: the body goes where the game takes it. Up again, it fights on.
func TestNothingToDoWhileDown(t *testing.T) {
	navs, a, b := openPair(t)
	for _, variant := range []string{"Jill", "Tundra", "Chris"} {
		p := &Positions{Slots: map[int]SlotPos{
			0: {Name: "obj_RemoteSlot_0002_1", X: b[0], Y: b[1], Z: b[2]},
			1: {Name: "obj_RemoteSlot_0102_1", X: a[0], Y: a[1], Z: a[2], HP: 600, MaxHP: 600, HasHP: true}}}
		h, st, c := rig(t, "survivor", variant, p)
		h.Nav = navs
		syn := map[string]any{"hz": 40.0, "seconds": 60.0, "ai_level": 3.0, "skill_chance": 1.0, "survivor_skills": true, "roll_chance": 1.0,
			"speed": 3.9, "near": 7.0, "far": 14.0, "shoot": true}
		n, acted, moved, after := 0, 0, 0.0, 0
		downs := 0
		runStream(t, st, h, c, syn, 40*50, func() {
			n++
			if len(st.win) == 0 {
				return
			}
			cmd := st.win[len(st.win)-1]
			s, o := p.Slots[1], p.Slots[0]
			if s.Down {
				moved += math.Hypot(cmd.Pos[0]-s.X, cmd.Pos[2]-s.Z)
				if cmd.Aim != nil || cmd.Vals[1] != 0 || cmd.St86 != usercmd.PetientIdle || cmd.St88&(usercmd.PrecedeAttack|usercmd.PrecedeReload|usercmd.PrecedeHoldDodge) != 0 {
					acted++
				}
				s.X += 0.01 // the blow carries it
			} else {
				s.X, s.Y, s.Z = cmd.Pos[0], cmd.Pos[1], cmd.Pos[2]
				if downs > 0 && (cmd.Aim != nil || cmd.Vals[1] != 0) {
					after++
				}
			}
			o.Yaw, o.HasYaw = math.Atan2(s.X-o.X, s.Z-o.Z)+0.02*math.Sin(float64(n)), true
			if on := n%160 >= 120; on != s.Down { // one second in four
				s.Down = on
				if on {
					downs++
				}
			}
			p.Slots[1], p.Slots[0] = s, o
		})
		if downs < 5 || acted > 0 || moved > 0.02 {
			t.Errorf("%s: %d times down, %d commands to do something, %.2f m of its own", variant, downs, acted, moved)
		}
		if after < 200 {
			t.Errorf("%s: it hardly got going again (%d)", variant, after)
		}
	}
}
