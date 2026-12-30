package brain

import (
	"math"
	"testing"

	"renascido/internal/nav"
)

// thrown is where a creature threw a bot in a match on the police station, a place with no floor on the grid, and lobby
// a place it can go to.
var (
	thrown = nav.Vec{-3.7, 5.2, -6.25}
	lobby  = nav.Vec{-15, 0, 6.5}
)

func station(t *testing.T) *nav.Nav {
	t.Helper()
	n := nav.Load("../../data/nav")
	if n == nil || n.MapAt(lobby) == nil {
		t.Skip("no maps: they are built from the installed game")
	}
	return n
}

// walk has the bot go after bodies for secs, with a wall in the world where solid says so, and returns where it ends.
func walk(b *Brain, from nav.Vec, secs float64, bodies func(now float64) []Body, solid func(p nav.Vec) bool, each func(now float64, at nav.Vec, who int)) nav.Vec {
	at := from
	for now := 1.0; now < 1+secs; now += 0.025 {
		x, ok := b.Choose(now, at, bodies(now))
		var a Action
		if ok {
			a = b.Step(now, 0.025, x.Host, &at)
		} else {
			a = b.Roam(now, 0.025, &at)
		}
		if a.Pos != nil {
			next := *a.Pos
			if d := math.Hypot(next[0]-at[0], next[2]-at[2]); d > 0.15 { // as fast as a body goes
				next[0], next[2] = at[0]+(next[0]-at[0])*0.15/d, at[2]+(next[2]-at[2])*0.15/d
			}
			if !solid(next) {
				at[0], at[2] = next[0], next[2]
			}
			if m := b.Map; m != nil && (math.Hypot(at[0]-from[0], at[2]-from[2]) > 1 || at[1] < from[1]-0.1) { // it stands on something there
				if y, ok := m.FloorY(at); ok && m.HasFloor(at, 2) {
					at[1] += math.Max(-0.15, math.Min(0.15, y-at[1]))
				} else {
					at[1] = math.Max(-1, at[1]-0.15) // it falls
				}
			}
		}
		who := -1
		if ok {
			who = x.Slot
		}
		each(now, at, who)
	}
	return at
}

// A bot thrown to where the grid has no floor walks back to it and goes on, even with a wall in the straight way.
func TestStrayBotComesBack(t *testing.T) {
	navs := station(t)
	for _, melee := range []bool{false, true} {
		for _, wall := range []bool{false, true} {
			c := Defaults()
			b := New(c, navs)
			b.Melee, b.MeleeSpeed = melee, 3.9
			foe := Body{Slot: 0, Name: "a", Alive: true, Host: Host{X: lobby[0], Y: lobby[1], Z: lobby[2]}}
			back := 0.0
			solid := func(p nav.Vec) bool {
				return wall && p[1] > 3 && math.Hypot(p[0]-thrown[0], p[2]-thrown[2]) > 0.8 && math.Hypot(p[0]-thrown[0], p[2]-thrown[2]) < 1.4 && p[0] < thrown[0]
			}
			end := walk(b, thrown, 25, func(float64) []Body { return []Body{foe} }, solid, func(now float64, at nav.Vec, _ int) {
				if back == 0 && b.Map != nil && b.Map.Area(at).Size >= ledge {
					back = now
				}
			})
			if back == 0 || back > 17 { // eight directions, one after the other
				t.Errorf("creature %v, wall %v: back on the grid after %.1f s, ends at %v", melee, wall, back-1, end)
			} else if d := dist2(end[0], end[2], thrown[0], thrown[2]); d < 3 {
				t.Errorf("creature %v, wall %v: it hangs about where it was thrown (%.1f m)", melee, wall, d)
			}
			b.Close()
		}
	}
}

// A target no path leads to is left alone after a moment: the bot goes after somebody else, or looks around.
func TestNoWayToTheTarget(t *testing.T) {
	navs := station(t)
	for _, others := range []bool{true, false} {
		b := New(Defaults(), navs)
		from := nav.Vec{9.9, 5.2, -18.4}
		m := navs.MapAt(from)
		stray := Body{Slot: 5, Name: "s", Alive: true, Host: Host{X: thrown[0], Y: thrown[1], Z: thrown[2]}}
		far := Body{Slot: 0, Name: "a", Alive: true, Host: Host{X: lobby[0], Y: lobby[1], Z: lobby[2]}}
		b.adoptTarget(stray, 1)
		still, longest, last := 1.0, 0.0, from
		after := map[int]int{}
		walk(b, from, 25, func(now float64) []Body {
			far.Yaw = math.Sin(now) // alive
			if others {
				return []Body{stray, far}
			}
			return []Body{stray}
		}, func(p nav.Vec) bool { return !m.HasFloor(p, 0.8) }, func(now float64, at nav.Vec, who int) { // it cannot jump the rail
			if dist2(at[0], at[2], last[0], last[2]) > 0.7 {
				still, last = now, at
			}
			longest = math.Max(longest, now-still)
			after[who]++
		})
		if testing.Verbose() {
			t.Logf("others %v: longest %.1f s, after %v", others, longest, after)
		}
		if longest > noWayAfter+9 {
			t.Errorf("others %v: it stood still for %.1f s", others, longest)
		}
		if others && after[0] < 300 {
			t.Errorf("it hardly went after the one it can reach: %v", after)
		}
		b.Close()
	}
}

// The creature's own memory and reaction, in the custom difficulty: how long it stays on a victim it lost, and how soon it
// notices one.
func TestCreaturesOwnMemoryAndReaction(t *testing.T) {
	keeps := func(set bool, memory float64) float64 {
		c := Defaults()
		c.Tuned = Tuned{Set: set, Memory: memory}
		b := New(c, nil)
		defer b.Close()
		b.Melee = true
		victim := Body{Slot: 0, Name: "a", Host: Host{X: 20, HasYaw: true}}
		other := Body{Slot: 1, Name: "b", Host: Host{X: 5, HasYaw: true}}
		b.adoptTarget(victim, 0)
		b.sawAt = 1
		for now := 1.0; now < 30; now += 0.05 {
			victim.Yaw, other.Yaw = math.Sin(now), math.Sin(now)
			if x, _ := b.Choose(now, nav.Vec{}, []Body{victim, other}); x.Slot != 0 {
				return now - 1
			}
		}
		return 30
	}
	usual, none, short, long := keeps(false, 1), keeps(true, 0), keeps(true, 1), keeps(true, 12)
	if math.Abs(usual-stickLost) > .2 || math.Abs(none-.5) > .2 || math.Abs(short-1) > .2 || math.Abs(long-12) > .2 {
		t.Errorf("it kept a lost victim for %.1f s, %.1f s with 1 and %.1f s with 12", usual, short, long)
	}
	navs := station(t)
	m := navs.MapAt(lobby)
	var foe Host
	for _, p := range m.Spots(lobby, 6, 12, &lobby, 40) {
		if m.LOS(nav.Vec{lobby[0], lobby[1] + 1.4, lobby[2]}, nav.Vec{p[0], p[1] + 1.4, p[2]}) {
			foe = Host{X: p[0], Y: p[1], Z: p[2]}
		}
	}
	for _, react := range []float64{0, 2} {
		c := Defaults()
		c.Tuned = Tuned{Set: true, React: react, Memory: 6, Speed: 1}
		b := New(c, navs)
		b.Melee, b.MeleeSpeed = true, 4
		me, at := lobby, -1.0
		for now := 1.0; now < 12 && at < 0; now += 0.025 {
			if b.Step(now, 0.025, foe, &me); b.Noticed(now) {
				at = now - 1
			}
		}
		b.Close()
		if at < react*0.4 || at > react*2.2+0.3 {
			t.Errorf("reaction %.0f s: it noticed after %.2f s", react, at)
		}
	}
}

// The ground of a match may be a small part of the grid: on the platform in the middle of the Tutorial's street a bot
// fights as anywhere, it is not walked off it.
func TestFightOnASmallPartOfTheGrid(t *testing.T) {
	navs := station(t)
	from := nav.Vec{3.7, -2.2, 229.2}
	m := navs.MapAt(from)
	if m == nil || m.Area(from).Size > 200 {
		t.Skip("another map")
	}
	b := New(Defaults(), navs)
	defer b.Close()
	b.Shooting = true
	foe, at, shots, back := Body{Slot: 0, Name: "a", Alive: true, Host: Host{X: 0.9, Y: -2.1, Z: 230.5, HasYaw: true}}, from, 0, 0
	for now := 1.0; now < 21; now += 0.0125 {
		foe.Yaw = math.Sin(now)
		b.Choose(now, at, []Body{foe})
		a := b.Step(now, 0.0125, foe.Host, &at)
		if a.Shot {
			shots++
		}
		if b.State == "back" {
			back++
		}
		if a.Pos != nil {
			at[0], at[2] = a.Pos[0], a.Pos[2]
		}
	}
	if shots < 50 || back > 0 {
		t.Errorf("%d shots in 20 s, on its way back for %d ticks", shots, back)
	}
}

// Somebody left alone for want of a way counts again as soon as they can be seen, hurt the bot, or are somebody else.
func TestNoWayEnds(t *testing.T) {
	navs := station(t)
	m := navs.MapAt(lobby)
	var near nav.Vec
	for _, p := range m.Spots(lobby, 7, 12, &lobby, 40) {
		if m.LOS(nav.Vec{lobby[0], lobby[1] + 1.4, lobby[2]}, nav.Vec{p[0], p[1] + 1.4, p[2]}) {
			near = p
		}
	}
	hidden := nav.Vec{9.9, 5.2, -18.4}
	for name, c := range map[string]struct {
		at   nav.Vec
		body string
		hit  bool
		want bool
	}{"still hidden": {hidden, "a", false, false}, "in sight": {near, "a", false, true}, "it shoots": {hidden, "a", true, true}, "a new body": {hidden, "b", false, true}} {
		b := New(Defaults(), navs)
		b.Map = m
		x := Body{Slot: 0, Name: "a", Host: Host{X: hidden[0], Y: hidden[1], Z: hidden[2]}}
		b.Choose(1, lobby, []Body{x})
		s := b.seen[0]
		s.noWay = 20
		b.seen[0] = s
		if c.hit {
			b.social.lastAttacker, b.social.lastAttackerAt = 0, 1.9
		}
		x.Name, x.X, x.Y, x.Z = c.body, c.at[0], c.at[1], c.at[2]
		if _, ok := b.Choose(2, lobby, []Body{x}); ok != c.want {
			t.Errorf("%s: gone after %v", name, ok)
		}
		b.Close()
	}
}
