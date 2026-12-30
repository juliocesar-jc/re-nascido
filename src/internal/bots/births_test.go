package bots

import (
	"bytes"
	"math"
	"testing"
	"time"

	"renascido/internal/brain"
	"renascido/internal/netid"
)

// bornMatch plays lives of a person in slot 0 on a map, with one bot (a creature, all the way) there to hand things over,
// and returns what each life was given: capsules and special weapons.
func bornMatch(t *testing.T, stage, lives int, on bool) (capsules, weapons []int, told int) {
	p := &Positions{HasItems: true, Slots: map[int]SlotPos{
		0: {HasGear: true, HasHP: true, HP: 600, MaxHP: 600},
		1: {Name: "obj_RemoteSlot_0103_1"}}}
	h, st, c := rig(t, "creature", "Tyrant", p)
	h.slots[[2]uint32{c.PlayerNonce, c.BotNonce}] = 1
	st.met[3] = "abcd" // a friend plays too
	h.onMap(c.PlayerNonce, c.Game, stage)
	me := be32(netid.ID("RPC", "RemoteSlot_00"))
	c.Schedule = func(_ float64, make func() []byte) {
		make()
		told++
	}
	for life := range lives {
		s := p.Slots[0]
		s.Name = "obj_RemoteSlot_0002_" + string(rune('A'+life%26)) + string(rune('A'+life/26))
		p.Slots[0] = s
		h.mu.Lock()
		a := h.survey(c.PlayerNonce, c.Game, p, 1, at(float64(life)*10))
		n, w := 0, 0
		if bareMaps[h.maps[[2]uint32{c.PlayerNonce, c.Game}]] && on {
			for now := 0.0; now < 3; now += 0.1 {
				for _, g := range h.births(c.PlayerNonce, a, p, at(float64(life)*10+now)) {
					n += g.capsules
					if g.weapon != 0 {
						w++
					}
					h.mu.Unlock()
					h.give(c, st, g)
					h.mu.Lock()
				}
			}
		}
		h.mu.Unlock()
		capsules, weapons = append(capsules, n), append(weapons, w)
	}
	if m := capsuleMsg(1, 0, 0x501); !bytes.Contains(m, me) {
		t.Error("not addressed to the person's body")
	}
	return
}

// On the maps with nothing lying about, a person is born with none, one or two capsules, each as often, and now and then
// with a special weapon; once in a life, and the friends' games hear of it too. On the others nothing changes.
func TestPeopleAreBornWithSomething(t *testing.T) {
	const lives = 600
	for stage := range Stages {
		capsules, weapons, told := bornMatch(t, stage, lives, true)
		count, armed, sent := [3]int{}, 0, 0
		for i, n := range capsules {
			if n > 2 || weapons[i] > 1 {
				t.Fatalf("map %d: %d capsules and %d weapons in one life", stage, n, weapons[i])
			}
			if stage >= 4 && i > 0 && n+weapons[i]+capsules[i-1]+weapons[i-1] == 0 {
				t.Errorf("map %d: nothing in two lives running", stage)
			}
			count[n]++
			armed += weapons[i]
			sent += n + weapons[i]
		}
		if stage < 4 {
			if count[0] != lives || armed != 0 || told != 0 {
				t.Errorf("map %d: %v, %d armed", stage, count, armed)
			}
			continue
		}
		if capsules[0] == 0 || weapons[0] == 0 {
			t.Errorf("map %d: the match starts with %d capsules and %d weapons", stage, capsules[0], weapons[0])
		}
		for n, c := range count {
			if math.Abs(float64(c)/lives-1.0/3) > .08 {
				t.Errorf("map %d: %d lives with %d capsules of %d", stage, c, n, lives)
			}
		}
		if math.Abs(float64(armed)/lives-bornArmed) > .08 {
			t.Errorf("map %d: %d lives with a weapon", stage, armed)
		}
		if told != 2*sent {
			t.Errorf("map %d: %d messages for %d things and two games", stage, told, sent)
		}
	}
}

// Nothing is given to a body that died or changed before its time, nor to a creature.
func TestNothingForADeadBody(t *testing.T) {
	p := &Positions{Slots: map[int]SlotPos{0: {Name: "obj_RemoteSlot_0002_1", HasGear: true, HasHP: true, HP: 600}, 2: {Name: "obj_RemoteSlot_0203_1"}}}
	h, _, c := rig(t, "survivor", "Leon", &Positions{Slots: map[int]SlotPos{0: {Name: "x"}, 1: {Name: "obj_RemoteSlot_0102_1"}}})
	a := &armory{bags: map[int]string{}, born: map[int]string{0: "the life before"}, bare: map[int]bool{}}
	if due := h.births(c.PlayerNonce, a, p, at(0)); len(due) != 0 || len(a.gifts) != 1 {
		t.Fatalf("%v, planned %v", due, a.gifts)
	}
	s := p.Slots[0]
	s.HP = 0
	p.Slots[0] = s
	if due := h.births(c.PlayerNonce, a, p, at(5)); len(due) != 0 || len(a.gifts) != 0 {
		t.Errorf("%v, planned %v", due, a.gifts)
	}
}

// The numbers of the custom difficulty are used, and those of ours are left as they are.
func TestOwnNumbersAreUsed(t *testing.T) {
	syn := map[string]any{"ai_level": 1.0, "arms_chance": 1.0, "capsule_chance": 1.0, "item_range": 5.0, "dodge_every": 7.0, "reload_at": 30.0, "bow_skill": .5,
		"bow_think": 4.0, "bow_combo": 6.0, "bow_rest": 2.3, "bow_speed": .7, "bow_reaction": 2.0, "bow_memory": 6.0}
	if c := brain.FromMap(syn); c.Tuned.Set || c.DodgeCooldown == 7 || errandRange(c) != 29 {
		t.Errorf("one of ours took them: %+v", c)
	}
	syn["own_level"] = true
	c := brain.FromMap(syn)
	if !c.Tuned.Set || c.DodgeCooldown != 7 || errandRange(c) != 5 {
		t.Fatalf("%+v", c)
	}
	if lo, hi, rest := ownCombo(c.Tuned, [2]float64{.8, 1.5}); lo != 4 || hi != 6 || math.Abs(rest*1.15-2.3) > .001 {
		t.Error(lo, hi, rest)
	}
	for level, want := range [4][2]int{{1, 2}, {2, 3}, {3, 4}, {3, 5}} { // it begins as the one in use
		if lo, hi, _ := ownCombo(brain.Tuned{Combo: float64(want[1])}, [2]float64{.8, 1.5}); lo != want[0] || hi != want[1] {
			t.Errorf("level %d: %d to %d blows, ours has %v", level, lo, hi, want)
		}
	}
	if n := handed(t, c); n != 1 {
		t.Errorf("%d weapons with the chance at its most", n)
	}
	c.Tuned.Arms = 0
	if n := handed(t, c); n != 0 {
		t.Errorf("%d weapons with none wanted", n)
	}
}

func handed(t *testing.T, cfg brain.Config) (n int) {
	p := &Positions{HasItems: true, Items: []Item{{Hash: 1, Kind: ItemWeapon, Weapon: 0x7300, X: 90}}, Slots: map[int]SlotPos{
		1: {Name: "obj_RemoteSlot_0102_1", HP: 600, MaxHP: 600, HasHP: true, HasGear: true}}}
	h, st, c := rig(t, "survivor", "Leon", p)
	h.slots[[2]uint32{c.PlayerNonce, c.BotNonce}] = 1
	c.Schedule = func(float64, func() []byte) {
		n++
		s := p.Slots[1]
		s.Gear.Slots[2] = st.share.what
		p.Slots[1] = s
	}
	for now := 1.0; now < 9; now += 0.05 {
		h.armUp(c, st, now, p, p.Slots[1], cfg, true, true)
	}
	return n
}

func at(s float64) time.Time { return time.Unix(1000, 0).Add(time.Duration(s * float64(time.Second))) }

// holding runs armed for secs with one weapon in the bag, the game putting in hand what is asked for, and returns how
// often the bot changed guns and when it first had the weapon ready with somebody in sight.
func holding(w uint16, secs float64, see func(t float64) bool, dist float64) (changes int, ready float64) {
	st := &botState{}
	me := SlotPos{HasGear: true, Gear: Gear{Hand: 0x6000, Slots: [4]uint16{0x200, 0x6000, w, 0}}}
	foe := brain.Body{Slot: 0}
	for t := 1.0; t < secs; t += 0.025 {
		if st.armed(t, me, foe, see(t), dist, true, true, 1) {
			changes++
		}
		if me.Gear.Hand = 0x6000; st.arms.use != 0 && t > st.arms.since+0.3 {
			me.Gear.Hand = w
		}
		if ready == 0 && see(t) && st.arms.use != 0 && st.arms.ready > 0 && t >= st.arms.ready {
			ready = t
		}
	}
	return
}

// A bot that walked for long with a weapon in hand still has it at once when somebody turns up, and one whose target
// goes in and out of sight beyond its range does not keep changing guns.
func TestCarryingAWeapon(t *testing.T) {
	const tries = 60
	for _, first := range []float64{12, 18, 25, 40} {
		late := 0.0
		for range tries {
			_, ready := holding(0x7300, first+30, func(t float64) bool { return t > first }, 15)
			if ready == 0 {
				t.Fatalf("seen at %.0f s: never ready", first)
			}
			late += (ready - first) / tries
		}
		if late > 4 {
			t.Errorf("seen at %.0f s: ready %.1f s later", first, late)
		}
	}
	for w, dist := range map[uint16]float64{0x7400: 24, 0x7300: 27} {
		if n, _ := holding(w, 60, func(t float64) bool { return int(t/1.5)%2 == 0 }, dist); n > 4 {
			t.Errorf("%s: %d changes of gun in a minute with somebody %.0f m away", specials[w].name, n, dist)
		}
	}
}

// With no chance of a special weapon in the custom difficulty, a person's pickup gives the bots none either.
func TestNoneWantedNoneShared(t *testing.T) {
	c := brain.Defaults()
	for _, arms := range []float64{0, 1} {
		c.Tuned = brain.Tuned{Set: true, Arms: arms}
		p := &Positions{HasItems: true, Slots: map[int]SlotPos{
			0: {Name: "obj_RemoteSlot_0002_1", HasGear: true},
			1: {Name: "obj_RemoteSlot_0102_1", HasGear: true}}}
		h, st, ctx := rig(t, "survivor", "Leon", p)
		h.slots[[2]uint32{ctx.PlayerNonce, ctx.BotNonce}] = 1
		n := 0
		ctx.Schedule = func(float64, func() []byte) { n++ }
		for now := 1.0; now < 12; now += 0.05 {
			if now > 2 {
				s := p.Slots[0]
				s.Gear.Slots[2] = 0x7300
				p.Slots[0] = s
			}
			h.armUp(ctx, st, now, p, p.Slots[1], c, true, true)
		}
		if (n > 0) != (arms > 0) {
			t.Errorf("chance %.0f: %d handed out", arms, n)
		}
	}
}

// On the maps with nothing lying about, a bot has a special weapon and one or two capsules within two seconds of the start
// of the match, once, and never more than two capsules with those it was to be handed anyway. Not on the others, and not
// if the player wants none.
func TestBotsStartTheMatchWithSomething(t *testing.T) {
	for _, tc := range []struct {
		stage int
		tuned brain.Tuned
		some  bool
	}{{4, brain.Tuned{}, true}, {5, brain.Tuned{}, true}, {1, brain.Tuned{}, false}, {4, brain.Tuned{Set: true}, false}, {5, brain.Tuned{Set: true, Arms: 1, Capsules: 1}, true}} {
		for range 60 {
			p := &Positions{HasItems: true, Slots: map[int]SlotPos{1: {Name: "obj_RemoteSlot_0102_1", HP: 600, MaxHP: 600, HasHP: true, HasGear: true}}}
			h, st, c := rig(t, "survivor", "Leon", p)
			h.slots[[2]uint32{c.PlayerNonce, c.BotNonce}] = 1
			st.slot = 1
			h.onMap(c.PlayerNonce, c.Game, tc.stage)
			now, capsules, weapons := 0.0, 0, 0
			type due struct {
				at   float64
				make func() []byte
			}
			var wait []due
			c.Schedule = func(d float64, make func() []byte) { wait = append(wait, due{now + d, make}) }
			cfg := brain.Config{AILevel: 1, Tuned: tc.tuned}
			h.giftCapsules(c, st, cfg, nil)
			for ; now < 9; now += 0.05 {
				if now >= 1 {
					h.armUp(c, st, now, p, p.Slots[1], cfg, true, true)
				}
				for i := 0; i < len(wait); i++ {
					if wait[i].at > now {
						continue
					}
					if m := wait[i].make(); m == nil {
					} else if bytes.Contains(m, []byte{0x08, 0xcd, 0x01, 0x5d}) {
						capsules++
					} else {
						weapons++
						s := p.Slots[1]
						s.Gear.Slots[2] = st.share.what
						p.Slots[1] = s
					}
					wait = append(wait[:i], wait[i+1:]...)
					i--
				}
				if now > 3 && now < 3.05 && tc.some && (capsules == 0 || weapons != 1) {
					t.Fatalf("%+v: %d capsules and %d weapons at the start", tc, capsules, weapons)
				}
			}
			if capsules > 2 || weapons > 1 || !tc.some && (weapons > 0 || tc.tuned.Set && capsules > 0) {
				t.Fatalf("%+v: %d capsules and %d weapons in one life", tc, capsules, weapons)
			}
		}
	}
}
