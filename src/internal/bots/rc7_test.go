package bots

import (
	"encoding/hex"
	"maps"
	"math"
	"strings"
	"testing"

	"renascido/internal/brain"
	"renascido/internal/nav"
	"renascido/internal/netid"
	"renascido/internal/signaling"
)

// rig is one bot in a match against slot 0, with the world under the test's control.
func rig(t *testing.T, kind, variant string, p *Positions) (*Handler, *botState, *Ctx) {
	t.Helper()
	const host, bot, game = uint32(50), uint32(60), uint32(70)
	name := p.Slots[1].Name
	h := NewHandler(t.TempDir(), func(a string) string { return a }, func() *Positions { return p })
	h.kinds[bodyKindKey{host, game, 0}] = bodyKindSeen{name: p.Slots[0].Name, kind: brain.Survivor, variant: "Leon", n: 1, form: true}
	st := newBotState(bot, game, 1)
	st.roundOn.Store(true)
	_, group, n, _ := parseBodyName(name)
	st.char, st.charID = &netid.Char{Slot: 1, Life: group, N: n, Name: name}, []byte{1, 2, 3, 4}
	st.kind, st.variant = kind, variant
	h.states[[2]uint32{host, bot}] = st
	return h, st, &Ctx{BotContext: &signaling.BotContext{PlayerNonce: host, BotNonce: bot, BotNumber: 1}, Game: game}
}

var rigSyn = map[string]any{"hz": 20.0, "seconds": 60.0, "ai_level": 3.0, "skill_chance": 1.0, "speed": 3.9, "near": 7.0, "far": 14.0}

// Every skill whose effect the host waits for reports it, after the press and with the skill still active.
func TestSkillsReportTheirEffect(t *testing.T) {
	for who, slot := range map[string]int{"Claire": 1, "UmberEyes": 1, "Jill": 2, "Canine": 1, "NightHowl": 2} {
		p := &Positions{Slots: map[int]SlotPos{0: {Name: "obj_RemoteSlot_0002_1", X: 6}, 1: {Name: "obj_RemoteSlot_0102_1"}}}
		h, st, c := rig(t, "survivor", who, p)
		navs, a, b := openPair(t)
		p.Slots[1] = SlotPos{Name: "obj_RemoteSlot_0102_1", X: a[0], Y: a[1], Z: a[2]}
		p.Slots[0] = SlotPos{Name: "obj_RemoteSlot_0002_1", X: b[0], Y: b[1], Z: b[2]}
		h.Nav = navs
		ctl, bare := 0, 0
		tick := 0
		runStream(t, st, h, c, rigSyn, 900, func() {
			tick++ // the target looks around: one that never moves is taken for dead
			foe := p.Slots[0]
			foe.Yaw, foe.HasYaw = 0.4*math.Sin(float64(tick)/10), true
			p.Slots[0] = foe
			if len(st.win) == 0 {
				return
			}
			bits := st.win[len(st.win)-1].St8c
			if bits&skillCtlBit(slot) != 0 {
				ctl++
				if bits&skillActiveBit(slot) == 0 {
					bare++
				}
			}
		})
		if ctl == 0 || bare != 0 {
			t.Errorf("%s slot %d: effect reported on %d ticks, %d of them without the skill", who, slot, ctl, bare)
		}
	}
}

// The hook shot has no animation on a bot's body: Ada fights with the gun and the kick.
func TestAdaNeverHooks(t *testing.T) {
	ready, next, turn := [2]float64{}, 0.0, 0
	for k := 0; k < 4000; k++ {
		sel, n, r, tn, ok := pickSurvivorSkill("Ada", float64(k)/80, 2, true, true, "fight", false, false, ready, next, turn, 3, brain.NeutralPersonality(), 0, 1)
		next, ready, turn = n, r, tn
		if ok && sel.def.name == "HookShot" {
			t.Fatal("ordered a hook shot")
		}
	}
}

// A creature whose body does not answer keeps starting its walk over, and never walls itself in meanwhile.
func TestCreatureWakesUp(t *testing.T) {
	navs, a, b := openPair(t)
	p := &Positions{Slots: map[int]SlotPos{
		0: {Name: "obj_RemoteSlot_0002_1", X: b[0], Y: b[1], Z: b[2]},
		1: {Name: "obj_RemoteSlot_0102_2", X: a[0], Y: a[1], Z: a[2]}}}
	h, st, c := rig(t, "creature", "Hunter", p)
	h.Nav = navs
	starts, prev := 0, gaitIdle
	runStream(t, st, h, c, rigSyn, 20*5, func() {
		if st.bowGait == gaitStart && prev != gaitStart {
			starts++
		}
		prev = st.bowGait
	})
	if starts < 2 {
		t.Fatalf("the walk was started %d times in 5 s for a body that never moved", starts)
	}
	m := navs.MapAt(a)
	if len(m.Path(a, b)) == 0 {
		t.Fatal("the bot blocked its own way out while it was transforming")
	}
}

// The newest body in the game is the one to drive, even when its claim never came.
func TestFollowsNewBody(t *testing.T) {
	p := &Positions{Slots: map[int]SlotPos{0: {Name: "obj_RemoteSlot_0002_1", X: 5}, 1: {Name: "obj_RemoteSlot_0102_1"}}}
	h, st, c := rig(t, "survivor", "Leon", p)
	const newer = "obj_RemoteSlot_0102_2"
	h.kinds[bodyKindKey{50, 70, 1}] = bodyKindSeen{name: newer, kind: brain.Creature, variant: "Lycan", n: 2, form: true}
	p.Slots[1] = SlotPos{Name: newer}
	h.followNewBody(c, st, p)
	if st.char.Name == newer {
		t.Fatal("switched at once: the claim deserves a moment to arrive")
	}
	st.newerSince = st.newerSince.Add(-1e9)
	h.followNewBody(c, st, p)
	if st.char.Name != newer || st.kind != "creature" || st.variant != "Lycan" {
		t.Fatalf("still on %s (%s %s)", st.char.Name, st.kind, st.variant)
	}
}

func TestLateFormDoesNotReplaceANewerOne(t *testing.T) {
	h := NewHandler(t.TempDir(), nil, nil)
	h.observeForms(7, 9, formBytes("BOW", "Lycan", "obj_RemoteSlot_0202_4"))
	h.observeForms(7, 9, formBytes("Player", "Jill", "obj_RemoteSlot_0202_3"))
	if f, ok := h.formFor(7, 9, 2); !ok || f.kind != brain.Creature || f.variant != "Lycan" {
		t.Fatalf("form: %+v", f)
	}
}

func TestErrandPriorities(t *testing.T) {
	way := func(nav.Vec) (float64, bool) { return 5, true }
	items := []Item{{Hash: 1, Kind: ItemHerb, X: 3}, {Hash: 2, Kind: ItemCapsule, X: 6}, {Hash: 3, Kind: ItemAmmo, X: 2}}
	for _, c := range []struct {
		what    string
		health  float64
		virus   int
		reserve int
		want    ItemKind
		ok      bool
	}{
		{"fine", 1, 0, 150, ItemCapsule, true},
		{"nearly dead", .2, 0, 150, ItemHerb, true},
		{"hurt, capsules full", .6, 2, 150, ItemHerb, true},
		{"out of ammo", 1, 0, 0, ItemAmmo, true},
		{"nothing needed", 1, 2, 150, 0, false},
	} {
		e := newErrands(0)
		e.virus, e.reserve = c.virus, c.reserve
		it, ok := e.pick(1, nav.Vec{}, items, c.health, true, true, 40, nil, way)
		if ok != c.ok || ok && it.Kind != c.want {
			t.Errorf("%s: %v %v", c.what, it.Kind, ok)
		}
	}
	e := newErrands(0)
	if it, ok := e.pick(1, nav.Vec{}, items, 1, true, true, 40, map[byte]bool{2: true}, way); ok {
		t.Errorf("went for %v although another bot has it", it)
	}
	e.taken(items, nav.Vec{6, 0, 0})
	if got := e.taken([]Item{items[0]}, nav.Vec{6, 0, 0}); len(got) != 1 || e.virus != 1 || e.reserve != reserveStart {
		t.Errorf("taken: %v virus %d reserve %d", got, e.virus, e.reserve)
	}
}

// The whole way: a bot with nobody around walks to a capsule and stands on it; it leaves it for a fight.
func TestBotWalksToCapsule(t *testing.T) {
	navs, a, b := openPair(t)
	p := &Positions{HasItems: true, Items: []Item{{Hash: 9, Kind: ItemCapsule, X: b[0], Y: b[1], Z: b[2]}}, Slots: map[int]SlotPos{
		0: {Name: "obj_RemoteSlot_0002_1", X: 500, Z: 500},
		1: {Name: "obj_RemoteSlot_0102_1", X: a[0], Y: a[1], Z: a[2], HP: 1000, MaxHP: 1000, HasHP: true}}}
	h, st, c := rig(t, "survivor", "Leon", p)
	h.Nav = navs
	st.brain = brain.New(brain.FromMap(rigSyn), navs)
	reached := false
	delete(p.Slots, 0)
	syn := maps.Clone(rigSyn)
	syn["bot_capsules"] = false // one that was handed two does not go, and it should not
	runStream(t, st, h, c, syn, 20*12, func() {
		if len(st.win) == 0 {
			return
		}
		pos := st.win[len(st.win)-1].Pos
		p.Slots[1] = SlotPos{Name: "obj_RemoteSlot_0102_1", X: pos[0], Y: pos[1], Z: pos[2], HP: 1000, MaxHP: 1000, HasHP: true}
		if dx, dz := pos[0]-b[0], pos[2]-b[2]; dx*dx+dz*dz < 0.3*0.3 && len(p.Items) > 0 {
			reached, p.Items = true, nil
		}
	})
	if !reached || st.errand.virus != 1 || st.errand.on {
		t.Fatalf("reached %v, capsules %d, still going %v", reached, st.errand.virus, st.errand.on)
	}
}

// With infinite ammo off the reserve runs dry and boxes fill it; the bot is never left without a round for good.
func TestAmmoReserve(t *testing.T) {
	navs, a, b := openPair(t)
	p := &Positions{HasItems: true, Slots: map[int]SlotPos{
		0: {Name: "obj_RemoteSlot_0002_1", X: b[0], Y: b[1], Z: b[2]},
		1: {Name: "obj_RemoteSlot_0102_1", X: a[0], Y: a[1], Z: a[2]}}}
	h, st, c := rig(t, "survivor", "Leon", p)
	h.Nav = navs
	syn := map[string]any{"survivor_skills": false}
	for k, v := range rigSyn {
		syn[k] = v
	}
	dry, back := false, false
	n := 0
	runStream(t, st, h, c, syn, 20*50, func() {
		if n++; n == 5 {
			st.combat.ammo, st.errand.reserve = 3, 0
		}
		if n > 5 && st.combat.ammo == 0 {
			dry = true
		}
		back = back || dry && st.combat.ammo > 0
	})
	if !dry || !back {
		t.Fatalf("dry %v, back in the fight %v (ammo %d)", dry, back, st.combat.ammo)
	}
}

// Seeing somebody across the room does not call off the walk to a capsule; being hit far from it does.
func TestErrandSurvivesBeingSeen(t *testing.T) {
	navs, a, b := openPair(t)
	item := Item{Hash: 9, Kind: ItemCapsule, X: a[0] + 30, Y: a[1], Z: a[2]}
	p := &Positions{HasItems: true, Items: []Item{item}}
	h, st, _ := rig(t, "survivor", "Leon", &Positions{Slots: map[int]SlotPos{0: {Name: "obj_RemoteSlot_0002_1"}, 1: {Name: "obj_RemoteSlot_0102_1"}}})
	_ = b
	st.brain = brain.New(brain.Defaults(), navs)
	st.errand = newErrands(0)
	st.errand.on, st.errand.item, st.errand.limit = true, item, errandFor
	self := SlotPos{HP: 600, MaxHP: 600, HasHP: true}
	h.errands(50, 1, st, 5, a, p, self, false, true, true, false, brain.Config{AILevel: 3})
	if !st.errand.on || st.brain.Errand == nil {
		t.Fatal("called off the errand for somebody across the room")
	}
	h.errands(50, 1, st, 5.1, a, p, self, true, true, true, false, brain.Config{AILevel: 3})
	if st.errand.on {
		t.Fatal("walks on under fire with 30 m to go")
	}
}

func TestSkillsWaitForTheirMoment(t *testing.T) {
	skill := func(who, name string) skillDef {
		for _, d := range survivorSkillPair(who) {
			if d.name == name {
				return d
			}
		}
		t.Fatalf("no %s", name)
		return skillDef{}
	}
	cloak := skill("Hunk", "Stealth")
	ambush := skillMoment{dist: 10, los: true, unseen: true, sinceShot: 5, sinceHit: 9, health: 1, bladeSoon: true}
	if !ambush.fits(cloak) {
		t.Error("Hunk does not cloak behind somebody's back")
	}
	for what, spoil := range map[string]func(*skillMoment){
		"while shooting":       func(m *skillMoment) { m.sinceShot = .1 },
		"in plain view":        func(m *skillMoment) { m.unseen = false },
		"under fire":           func(m *skillMoment) { m.sinceHit = .2 },
		"without the blade":    func(m *skillMoment) { m.bladeSoon = false },
		"against a creature":   func(m *skillMoment) { m.foe = brain.Creature },
		"already within reach": func(m *skillMoment) { m.dist = 2 },
	} {
		m := ambush
		if spoil(&m); m.fits(cloak) {
			t.Errorf("Hunk cloaks %s", what)
		}
	}
	if (skillMoment{health: 1}).fits(skill("Claire", "FirstAid")) || !(skillMoment{health: .5}).fits(skill("Claire", "FirstAid")) {
		t.Error("Claire heals at the wrong time")
	}
	if k := skill("Ada", "BackFlip"); skillAllowed(k, 2.8, true, true, "fight", false, false) || !skillAllowed(k, 2.0, true, true, "fight", false, false) {
		t.Error("Ada kicks the air")
	}
}

// The capsule message carries, value for value, what the host sent slot 1 when it walked onto one (2026-12-28).
func TestCapsuleMessage(t *testing.T) {
	m := capsuleMsg(1, 1, 0x501)
	seen := "ce20f4e65fcea2149808cd015dca4248000001ffc2"
	if got := hex.EncodeToString(m); !strings.HasSuffix(got, seen) || !strings.HasPrefix(got, "dd000000089500c4010104cd050100") {
		t.Fatalf("%s", got)
	}
}

func TestBotsAreHandedCapsules(t *testing.T) {
	for ai, want := range map[int][2]float64{0: {.90, 0}, 3: {.25, .19}} {
		none, two := 0, 0
		const lives = 4000
		for i := 0; i < lives; i++ {
			_, st, c := rig(t, "survivor", "Leon", &Positions{})
			n := 0
			c.Schedule = func(delay float64, make func() []byte) { n++ }
			(&Handler{}).giftCapsules(c, st, brain.Config{AILevel: ai}, nil)
			if n == 0 {
				none++
			}
			if n == 2 {
				two++
			}
			if (&Handler{}).giftCapsules(c, st, brain.Config{AILevel: ai}, map[string]any{"bot_capsules": false}); st.gifts != 0 {
				t.Fatal("handed out while off")
			}
		}
		if a, b := float64(none)/lives, float64(two)/lives; math.Abs(a-want[0]) > .05 || math.Abs(b-want[1]) > .05 {
			t.Errorf("ai %d: none %.2f, two %.2f of the lives", ai, a, b)
		}
	}
}

func TestHunkUsesNoSkill(t *testing.T) {
	for _, d := range survivorSkillPair("Hunk") {
		if skillAllowed(d, 1.5, true, true, "push", false, false) {
			t.Fatalf("Hunk may use %s", d.name)
		}
	}
}

func TestNothingIsHandedToABotThatFoundOne(t *testing.T) {
	for _, found := range []int{0, 1} {
		sent := 0
		for i := 0; i < 200; i++ {
			h, st, c := rig(t, "survivor", "Leon", &Positions{})
			st.errand.virus = found
			c.Schedule = func(delay float64, make func() []byte) {
				if make() != nil {
					sent++
				}
			}
			h.giftCapsules(c, st, brain.Config{AILevel: 3}, nil)
		}
		if (sent > 0) != (found == 0) {
			t.Errorf("found %d: handed %d", found, sent)
		}
	}
}
