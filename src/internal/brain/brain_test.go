package brain

import (
	"math"
	"testing"

	"renascido/internal/nav"
)

// On a real map grid the bots walk toward their target and a creature closes the distance instead of freezing.
func TestMovesOnRealMap(t *testing.T) {
	navs := nav.Load("../../data/nav")
	if len(navs.Maps) == 0 {
		t.Skip("nav grids not available")
	}
	var m *nav.Map
	var start, target nav.Vec
	for _, p := range []nav.Vec{{-15, 0, 6.5}, {9.8, 0.8, -3.9}, {-3.3, 0.4, 5.8}, {26.2, 0, 0.1}} {
		mm := navs.MapAt(p)
		if mm == nil {
			continue
		}
		for _, s := range mm.Spots(p, 4, 14, nil, 16) {
			if dist2(s[0], s[2], p[0], p[2]) > 5 {
				m, start, target = mm, p, s
				break
			}
		}
		if m != nil {
			break
		}
	}
	if m == nil {
		t.Skip("no known point on the nav grids")
	}
	cfg := Defaults()
	cfg.Speed, cfg.Near, cfg.Far, cfg.Spread, cfg.MissChance, cfg.Shoot = 3.9, 7, 14, 0.25, 0.05, true
	cfg.Reaction, cfg.BurstPause = [2]float64{0.3, 0.7}, [2]float64{0.4, 1}
	cfg.Burst, cfg.RollChance, cfg.DodgeCooldown = [2]int{5, 10}, 0.7, 1.8
	cfg.Lead, cfg.AimTrack, cfg.Memory = 0.22, 24, 3
	host := Host{X: target[0], Y: target[1], Z: target[2]}

	// survivor: steps toward the target
	b := New(cfg, navs)
	b.Map = m
	b.Reset()
	res := start
	act := b.Step(0.1, 0.1, host, &res)
	if act.Pos == nil {
		t.Fatal("no position")
	}
	moved := dist2(act.Pos[0], act.Pos[2], start[0], start[2])
	for i := range 20 {
		res = *act.Pos
		act = b.Step(0.2+float64(i)*0.1, 0.1, host, &res)
		if act.Pos == nil {
			t.Fatal("lost position")
		}
		moved += dist2(act.Pos[0], act.Pos[2], res[0], res[2])
	}
	if moved < 0.5 {
		t.Fatalf("survivor bot barely moved: %.2f m", moved)
	}

	// creature: hunts the survivor down
	b = New(cfg, navs)
	b.Melee, b.MeleeSpeed, b.MeleeStop = true, 4.2, 1.3
	b.Map = m
	b.Reset()
	res = start
	initial := math.Hypot(target[0]-start[0], target[2]-start[2])
	last := start
	for i := range 80 {
		res = last
		act = b.Step(0.1+float64(i)*0.1, 0.1, host, &res)
		if act.Pos == nil {
			t.Fatal("creature lost position")
		}
		last = *act.Pos
	}
	final := math.Hypot(target[0]-last[0], target[2]-last[2])
	if final > initial*0.75 && final > 2.5 {
		t.Fatalf("creature did not close in: %.1f -> %.1f m", initial, final)
	}
}

// Far beyond Catchup the survivor sprints with the gun down at full Speed; once inside Catchup it aims again.
func TestCatchupSprintAndAim(t *testing.T) {
	Reset()
	cfg := Defaults()
	cfg.Speed, cfg.AimSpeed = 4, 1
	cfg.Catchup, cfg.ShootRange = 24, 100
	cfg.Reaction = [2]float64{0, 0}
	cfg.TurnRate = 100

	far := New(cfg, nil)
	far.Reset()
	far.losT, far.LOS = 0.1, true
	res := nav.Vec{0, 0, 0}
	act := far.Step(0.1, 0.1, Host{X: 40, Z: 0}, &res)
	if !act.Moving || act.Aim != nil || act.Shot || act.Firing {
		t.Fatalf("far target was not a sprint with the gun down: %+v", act)
	}
	if d := dist2(act.Pos[0], act.Pos[2], 0, 0); d < 0.39 {
		t.Fatalf("sprint moved %.2f m, want 0.4 m (full Speed)", d)
	}
	if far.State != "catchup" {
		t.Fatalf("state = %q, want catchup", far.State)
	}

	near := New(cfg, nil)
	near.Reset()
	near.losT, near.LOS = 0.1, true
	act = near.Step(0.1, 0.1, Host{X: 20, Z: 0}, &res)
	if act.Aim == nil {
		t.Fatalf("inside Catchup the bot did not aim: %+v", act)
	}
	if near.State == "catchup" {
		t.Fatal("inside Catchup the bot kept sprinting")
	}
}

// A boxed-in bot does not spend its dodge cooldown; it retries after a short delay and only then rolls.
func TestDodgeCooldownNotSpentWhenBoxedIn(t *testing.T) {
	Reset()
	cfg := Defaults()
	cfg.RollChance = 1
	b := New(cfg, nil)
	b.Reset()
	b.losT, b.LOS = 0.1, true
	res := nav.Vec{0, 0, 0}
	host := Host{X: 10, Z: 0, Yaw: -math.Pi / 2, HasYaw: true} // points straight at the bot
	act := b.Step(0.1, 0.1, host, &res)
	if b.lastDodge != -99 || b.rollT0 != nil || b.strafeTill != 0 || act.Rolling || act.RollEdge {
		t.Fatalf("boxed-in bot spent a dodge: lastDodge=%.2f roll=%v strafe=%.2f act=%+v", b.lastDodge, b.rollT0, b.strafeTill, act)
	}
	if b.dodgeRetry < 0.39 || b.dodgeRetry > 0.41 {
		t.Fatalf("retry = %.2f, want ~0.4", b.dodgeRetry)
	}
	b.Step(0.2, 0.1, host, &res)
	if b.lastDodge != -99 {
		t.Fatalf("retried before the delay: lastDodge=%.2f", b.lastDodge)
	}
	b.addNode(nav.Vec{0, 0, 2.5}) // yaw 0 is perpendicular to the line to the target
	act = b.Step(0.5, 0.1, host, &res)
	if b.lastDodge != 0.5 || b.rollT0 == nil || !act.RollEdge {
		t.Fatalf("dodge did not start: lastDodge=%.2f roll=%v edge=%v", b.lastDodge, b.rollT0, act.RollEdge)
	}
}

// The fallback trail graph stays bounded and keeps its edges valid across trims.
func TestTrailGraphIsBounded(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	b.pos = &nav.Vec{0, 0, 0}
	for i := range 1200 {
		b.addNode(nav.Vec{float64(i) * 2, 0, 0})
	}
	if n := len(b.nodes); n > trailMax || n < trailKeep {
		t.Fatalf("trail nodes = %d, want %d..%d", n, trailKeep, trailMax)
	}
	if len(b.adj) != len(b.nodes) {
		t.Fatalf("adj = %d, nodes = %d", len(b.adj), len(b.nodes))
	}
	for i, ns := range b.adj {
		for j := range ns {
			if j < 0 || j >= len(b.nodes) || j == i {
				t.Fatalf("dangling trail edge %d -> %d", i, j)
			}
		}
	}
	last := len(b.nodes) - 1
	if !b.adj[last][last-1] || !b.adj[last-1][last] {
		t.Fatal("trail trim broke the last edge")
	}
}

// Expired blocked-trail entries are pruned on Step.
func TestStepPrunesExpiredBans(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	b.banned[0] = 0.5
	b.banned[1] = 50
	res := nav.Vec{0, 0, 0}
	b.Step(10, 0.1, Host{X: 20}, &res)
	if _, ok := b.banned[0]; ok {
		t.Fatal("expired ban was not pruned")
	}
	if _, ok := b.banned[1]; !ok {
		t.Fatal("live ban was pruned")
	}
}

// When no roam spot/path exists, Roam throttles the retry instead of searching every tick.
func TestRoamThrottlesEmptySearch(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	b.Reset()
	res := nav.Vec{0, 0, 0}
	b.Roam(1, 0.1, &res)
	if b.roamTry <= 1 {
		t.Fatalf("roamTry = %.2f, want a retry delay", b.roamTry)
	}
	try := b.roamTry
	b.nodes = []nav.Vec{{10, 0, 0}}
	b.Roam(1.1, 0.1, &res)
	if b.roamTry != try || len(b.path) != 0 {
		t.Fatalf("searched again before the delay: try=%.2f path=%v", b.roamTry, b.path)
	}
	act := b.Roam(1.6, 0.1, &res)
	if !act.Moving {
		t.Fatalf("did not retry after the delay: %+v", act)
	}
}

// When already hidden and far enough during a reload the bot holds; with no cover it backs away.
func TestReloadingHoldsWhenHiddenAndBacksAwayInOpen(t *testing.T) {
	Reset()
	cfg := Defaults()
	res := nav.Vec{0, 0, 0}

	hidden := New(cfg, nil)
	hidden.Reset()
	hidden.Reloading = true
	hidden.losT, hidden.LOS = 0.1, false
	act := hidden.Step(0.1, 0.1, Host{X: 10, Z: 0}, &res)
	if act.Moving || hidden.State != "reload" {
		t.Fatalf("hidden reloading bot moved: %+v state=%q", act, hidden.State)
	}

	open := New(cfg, nil)
	open.Reset()
	open.Reloading = true
	open.losT, open.LOS = 0.1, true
	open.addNode(nav.Vec{-2.5, 0, 0})
	act = open.Step(0.1, 0.1, Host{X: 5, Z: 0}, &res)
	if !act.Moving || act.Pos[0] > -0.3 || open.State != "reload" {
		t.Fatalf("open reloading bot did not back away: %+v state=%q", act, open.State)
	}
}

// On a real map pickCover finds a reachable hidden spot; skip when no scenario is available.
func TestPickCoverOnRealMap(t *testing.T) {
	navs := nav.Load("../../data/nav")
	if len(navs.Maps) == 0 {
		t.Skip("nav grids not available")
	}
	cfg := Defaults()
	b := New(cfg, navs)
	b.Reset()
	attempts := 0
	for _, mm := range navs.Maps {
		var anchor nav.Vec
		ok := false
		for _, c := range []nav.Vec{{-15, 0, 6.5}, {9.8, 0.8, -3.9}, {-3.3, 0.4, 5.8}, {26.2, 0, 0.1}} {
			if _, has := mm.NodeAt(c, 3, 1.5); has {
				anchor, ok = c, true
				break
			}
		}
		if !ok {
			continue
		}
		spots := mm.Spots(anchor, 1, 20, &anchor, 24)
		for i := 0; i < len(spots) && attempts < 300; i++ {
			p := spots[i]
			for j := 0; j < len(spots) && attempts < 300; j++ {
				q := spots[j]
				d := dist2(p[0], p[2], q[0], q[2])
				if d < 8 || d > 25 {
					continue
				}
				if !mm.LOS(nav.Vec{p[0], p[1] + eyeHeight, p[2]}, nav.Vec{q[0], q[1] + eyeHeight, q[2]}) {
					continue
				}
				b.Map, b.pos = mm, &p
				attempts++
				c, ok := b.pickCover(q[0], q[1], q[2])
				if !ok {
					continue
				}
				if mm.LOS(nav.Vec{c[0], c[1] + eyeHeight, c[2]}, nav.Vec{q[0], q[1] + eyeHeight, q[2]}) {
					t.Fatalf("pickCover returned a spot still in sight: %v", c)
				}
				if dc := dist2(c[0], c[2], p[0], p[2]); dc < 2.4 || dc > 12.1 {
					t.Fatalf("cover %.1f m from bot, want 2.5..12", dc)
				}
				if len(b.plan(c)) == 0 {
					t.Fatalf("cover %v unreachable from %v", c, p)
				}
				return
			}
		}
	}
	t.Skip("no cover scenario found on the loaded nav grids")
}

// A full-body skill roots the bot and locks dodges; Roam also honours the root without dropping its path.
func TestRootedStopsMovementAndDodgeLock(t *testing.T) {
	Reset()
	cfg := Defaults()
	cfg.RollChance, cfg.Reaction, cfg.TurnRate = 1, [2]float64{0, 0}, 100
	b := New(cfg, nil)
	b.Reset()
	b.losT, b.LOS = 0.01, true
	b.nodes = []nav.Vec{{0, 0, 2.5}}
	b.adj = []map[int]bool{{}}
	res := nav.Vec{0, 0, 0}
	host := Host{X: 10, Z: 0, Yaw: -math.Pi / 2, HasYaw: true} // aiming straight at the bot
	b.Rooted, b.DodgeLock = true, true
	act := b.Step(0.1, 0.1, host, &res)
	if act.Moving || b.State != "skill" {
		t.Fatalf("rooted bot moved: %+v state=%q", act, b.State)
	}
	if act.Pos[0] != 0 || act.Pos[2] != 0 {
		t.Fatalf("rooted bot drifted: %+v", act.Pos)
	}
	if b.lastDodge != -99 || b.rollT0 != nil || act.RollEdge {
		t.Fatalf("dodge lock was ignored: lastDodge=%.2f act=%+v", b.lastDodge, act)
	}

	room := New(cfg, nil)
	room.Reset()
	room.nodes = []nav.Vec{{10, 0, 0}, {12, 0, 0}}
	room.adj = []map[int]bool{{1: true}, {0: true}}
	room.Rooted = true
	room.path = []nav.Vec{{10, 0, 0}}
	act = room.Roam(0.1, 0.1, &res)
	if act.Moving {
		t.Fatalf("rooted Roam walked: %+v", act)
	}
	if len(room.path) != 1 {
		t.Fatalf("rooted Roam dropped its path: %v", room.path)
	}
}

// Creature chase uses a deadband around MeleeStop, so it does not flip moving/stopped every tick at the edge.
func TestCreatureChaseHysteresis(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	b.Melee, b.MeleeSpeed, b.MeleeStop = true, 4, 1.3
	b.Reset()
	res := nav.Vec{0, 0, 0}
	step := func(x float64) bool {
		b.pos = &nav.Vec{0, 0, 0}
		b.path, b.nextPlan = nil, 0
		b.Step(0.1, 0.1, Host{X: x}, &res)
		return b.chasing
	}
	if step(1.50) {
		t.Fatal("started chasing inside the stop deadband")
	}
	if !step(1.70) {
		t.Fatal("did not start chasing beyond stop+deadband")
	}
	if !step(1.50) {
		t.Fatal("stopped chasing inside the hysteresis band")
	}
	if step(1.19) {
		t.Fatal("kept chasing after entering stopping distance")
	}
	if step(1.50) {
		t.Fatal("restarted chasing inside the deadband")
	}
}

// WantClose presses in toward a ready close-range skill instead of holding pistol distance.
func TestPressureClosesDistance(t *testing.T) {
	Reset()
	cfg := Defaults()
	cfg.Reaction, cfg.TurnRate = [2]float64{0, 0}, 100
	b := New(cfg, nil)
	b.Reset()
	b.losT, b.LOS = 0.01, true
	zero := 0.0
	b.seenSince = &zero
	b.nodes = []nav.Vec{{2.5, 0, 0}, {5, 0, 0}, {8, 0, 0}}
	b.adj = []map[int]bool{{1: true}, {0: true, 2: true}, {1: true}}
	b.WantClose, b.CloseDist = true, 2.5
	res := nav.Vec{0, 0, 0}
	act := b.Step(0.1, 0.1, Host{X: 8}, &res)
	if !act.Moving || b.State != "pressure" {
		t.Fatalf("aggressive bot did not press in: state=%q act=%+v", b.State, act)
	}
	if act.Pos[0] <= 0.2 {
		t.Fatalf("pressure did not close distance: %+v", act.Pos)
	}
}

// Trigger discipline shortens bursts at long range instead of dumping a full magazine, and how much is the
// difficulty: a Medium bot taps at range, a Nightmare one keeps the trigger down.
func TestBurstDisciplineByDistance(t *testing.T) {
	run := func(level int, dist float64) int {
		Reset()
		cfg := Defaults()
		cfg.AILevel = level
		cfg.Burst, cfg.Far, cfg.Catchup, cfg.ShootRange = [2]int{10, 10}, 10, 100, 50
		cfg.Reaction, cfg.TurnRate = [2]float64{0, 0}, 100
		b := New(cfg, nil)
		b.Reset()
		b.losT, b.LOS = 0.01, true
		zero := 0.0
		b.seenSince = &zero
		b.nextShot = 100 // do not consume a round yet; inspect the burst size chosen
		b.pos = &nav.Vec{0, 0, 0}
		res := nav.Vec{0, 0, 0}
		b.Step(0.1, 0.01, Host{X: dist}, &res)
		return b.burstLeft
	}
	near, far := run(1, 5), run(1, 25)
	// One burst in ten varies by a round either way, so a bot does not always fire the same count.
	if near < 9 || near > 11 || far >= near || far < 1 || far > 5 {
		t.Fatalf("burst sizes near=%d far=%d, want about 10 at 5 m and a short burst (2-4, give or take one) at 25 m", near, far)
	}
	if hard := run(3, 25); hard < 7 {
		t.Fatalf("a Nightmare bot fires only %d rounds at 25 m: it hesitates", hard)
	}
}

// Low-magazine discipline caps the next burst instead of letting one spray empty the remaining rounds.
func TestBurstCapLimitsLowAmmoSpray(t *testing.T) {
	Reset()
	cfg := Defaults()
	cfg.Burst, cfg.Catchup, cfg.ShootRange, cfg.Far = [2]int{10, 10}, 100, 50, 10
	cfg.Reaction, cfg.TurnRate = [2]float64{0, 0}, 100
	b := New(cfg, nil)
	b.Reset()
	b.losT, b.LOS = 0.01, true
	zero := 0.0
	b.seenSince = &zero
	b.nextShot = 100
	b.burstLeft = 0
	b.BurstCap = 3
	b.pos = &nav.Vec{0, 0, 0}
	res := nav.Vec{0, 0, 0}
	b.Step(0.1, 0.01, Host{X: 5}, &res)
	if b.burstLeft != 3 {
		t.Fatalf("burst = %d, want capped 3", b.burstLeft)
	}
}

// A survivor does not let a creature walk up to it: it backs away with the gun up, and rolls out of its reach.
func TestSurvivorKitesCreature(t *testing.T) {
	cfg := Defaults()
	cfg.Reaction, cfg.TurnRate = [2]float64{0, 0}, 100
	zero := 0.0
	fresh := func() *Brain {
		Reset()
		b := New(cfg, nil)
		b.Reset()
		b.targetKind = Creature
		b.LOS, b.seenSince = true, &zero
		for x := -1.0; x >= -14; x-- { // ground it has walked on, behind it
			b.nodes = append(b.nodes, nav.Vec{x, 0, 0})
			b.adj = append(b.adj, map[int]bool{})
		}
		return b
	}
	b := fresh()
	res := nav.Vec{0, 0, 0}
	var act Action
	aimed, slid, kited := false, false, false
	for k := 1; k <= 80; k++ {
		now := float64(k) * 0.05
		b.losT = now
		act = b.Step(now, 0.05, Host{X: 7}, &res)
		res = *act.Pos
		aimed = aimed || act.Aim != nil
		slid = slid || (act.Moving && act.Aim != nil)
		kited = kited || b.State == "kite"
	}
	if !kited || act.Pos[0] >= -0.3 {
		t.Fatalf("survivor did not back away from the creature: state=%q pos=%+v", b.State, act.Pos)
	}
	if !aimed {
		t.Fatalf("survivor never stopped to fire at the creature: %+v", act)
	}
	if slid {
		t.Fatal("survivor moved with the gun up: the body slides")
	}
	// with the creature on top of it, it rolls away at least once within a few tries
	rolled := false
	for try := 0; try < 30 && !rolled; try++ {
		b = fresh()
		res = nav.Vec{0, 0, 0}
		for k := 1; k <= 10 && !rolled; k++ {
			now := float64(k) * 0.05
			b.losT = now
			a := b.Step(now, 0.05, Host{X: 2}, &res)
			rolled = a.RollEdge
		}
	}
	if !rolled {
		t.Fatal("survivor never rolls away from a creature in its face")
	}
}

// Under Stealth the bot holds its fire and walks up to its target; without it, it shoots.
func TestStalkHoldsFire(t *testing.T) {
	run := func(stalk bool) (shots int, x float64, state string) {
		Reset()
		cfg := Defaults()
		cfg.Reaction, cfg.TurnRate = [2]float64{0, 0}, 100
		b := New(cfg, nil)
		b.Reset()
		zero := 0.0
		b.LOS, b.seenSince = true, &zero
		b.Stalk, b.StalkBehind, b.CloseDist = stalk, false, 2.3
		res := nav.Vec{0, 0, 0}
		for k := 1; k <= 60; k++ {
			now := float64(k) * 0.05
			b.losT = now
			a := b.Step(now, 0.05, Host{X: 9, Yaw: -math.Pi / 2, HasYaw: true}, &res)
			res = *a.Pos
			if a.Shot || a.Firing {
				shots++
			}
		}
		return shots, res[0], b.State
	}
	shots, x, state := run(true)
	if shots != 0 || state != "stalk" || x < 3 {
		t.Fatalf("stalking bot: shots=%d state=%q x=%.1f", shots, state, x)
	}
	if shots, _, _ := run(false); shots == 0 {
		t.Fatal("the same bot without Stealth never fires")
	}
}

func TestLeadIsOnlyTheDelay(t *testing.T) {
	b := New(Defaults(), nil)
	b.hostPrev = &[4]float64{0, 0, 0, 10}
	if l := b.leadTime(10.05, fullLead); l < 0.07 || l > 0.09 {
		t.Fatalf("a perfect bot leads %.3f s on a 50 ms old position, want about 0.08", l)
	}
	if l := b.leadTime(10.05, 0.08); l > 0.03 {
		t.Fatalf("an Easy bot leads %.3f s: it should trail behind a runner", l)
	}
	if l := b.leadTime(13, fullLead); l > 0.2 {
		t.Fatalf("an old position makes the bot lead %.3f s", l)
	}
}

// A body that lies still while the bot hits it is a body on the floor: the bot leaves it for somebody alive, and
// looks at it again the moment it moves.
func TestLeavesTheDeadAlone(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	me := nav.Vec{0, 0, 0}
	victim, other := at(1, 3, 0, true), at(2, 0, 20, true)
	var x Body
	for k := 0; k <= 50; k++ {
		now := float64(k) * 0.05
		if k > 0 {
			b.Struck(now)
		}
		other.X += 0.05 // the other one is alive and walking
		x, _ = b.Choose(now, me, []Body{victim, other})
	}
	if x.Slot != 2 {
		t.Fatalf("after 2.5 s of hitting a body that never moved it is still on slot %d", x.Slot)
	}
	victim.X = 3.5 // it got up
	for k := 51; k <= 120; k++ {
		x, _ = b.Choose(float64(k)*0.05, me, []Body{victim, other})
	}
	if x.Slot != 1 {
		t.Fatalf("the body moved again, 3.5 m away, and the bot stays on slot %d", x.Slot)
	}
}

// A creature that falls is left alone within a moment. One that only stands still is not dropped for good, one that
// stops between two steps is not dropped at all, nor is one that hits back; and somebody whose health can be read is
// never taken for dead.
func TestDeadCreatureAndStillPerson(t *testing.T) {
	const dt = 0.05
	run := func(victim Body, secs float64, each func(b *Brain, now float64, v *Body)) (first, on float64) {
		Reset()
		b := New(Defaults(), nil)
		b.Melee = true
		defer b.Close()
		other := at(2, 0, 20, true)
		for k := 0; float64(k)*dt < secs; k++ {
			now := float64(k) * dt
			other.X += 0.05
			if each != nil {
				each(b, now, &victim)
			}
			x, _ := b.Choose(now, nav.Vec{0, 0, 0}, []Body{victim, other})
			if x.Slot == victim.Slot {
				b.Struck(now)
				on += dt
			} else if first == 0 {
				first = now
			}
		}
		return first, on / secs
	}
	creature := at(1, 1, 0, true)
	creature.Kind = Creature
	if first, _ := run(creature, 6, nil); first == 0 || first > 1.6 {
		t.Errorf("a dead creature is still hit after %.2f s", first)
	}
	if _, on := run(creature, 60, nil); on < 0.8 {
		t.Errorf("a creature that never moves is left alone most of the time (hit %.0f%% of it)", 100*on)
	}
	if first, _ := run(creature, 30, func(_ *Brain, now float64, v *Body) { v.X = 1 + 0.2*float64(int(now)%2) }); first != 0 {
		t.Errorf("a creature that takes a step a second was dropped after %.2f s", first)
	}
	if first, _ := run(creature, 30, func(b *Brain, now float64, _ *Body) {
		if int(now/dt)%40 == 0 {
			b.social.lastAttacker, b.social.lastAttackerAt = 1, now
		}
	}); first != 0 {
		t.Errorf("a creature that hits back was dropped after %.2f s", first)
	}
	person := at(1, 1, 0, false)
	person.Alive = true
	if first, _ := run(person, 11, nil); first != 0 {
		t.Errorf("somebody alive who stands still was left alone after %.2f s", first)
	}
}
