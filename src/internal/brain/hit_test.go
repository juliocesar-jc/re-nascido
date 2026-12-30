package brain

import (
	"math"
	"testing"

	"renascido/internal/nav"
)

// Shot in the back by somebody it was not after, a bot turns to them, sooner the better it is; a creature stays on
// its victim.
func TestHitTurnsToTheShooter(t *testing.T) {
	wait := func(level int, melee bool) float64 {
		c := Defaults()
		c.AILevel = level
		b := New(c, nil)
		defer b.Close()
		b.Melee = melee
		b.pos = &nav.Vec{}
		front := Body{Slot: 0, Name: "a", Host: Host{Z: 10, Yaw: 0, HasYaw: true}}               // looking away
		back := Body{Slot: 2, Name: "b", Host: Host{Z: -14, Yaw: 0.25, HasYaw: true}, Bot: true} // 14 degrees off
		b.adoptTarget(front, 0)
		b.nextChoice = 100
		b.threats = []Body{front, back}
		b.Hit(1, nav.Vec{})
		for now := 1.0; now < 4; now += 0.0125 {
			if x, _ := b.Choose(now, nav.Vec{}, []Body{front, back}); x.Slot == 2 {
				return now - 1
			}
		}
		return math.Inf(1)
	}
	last := 0.0
	for level := 3; level >= 0; level-- {
		w := wait(level, false)
		if w > 1.2 || w <= last*0.8 {
			t.Fatalf("level %d turned after %.2f s (the one above: %.2f)", level, w, last)
		}
		last = w
	}
	if w := wait(3, true); !math.IsInf(w, 1) {
		t.Fatalf("a creature let go of its victim after %.2f s", w)
	}
}

func TestDeadBodiesAreLeftAlone(t *testing.T) {
	b := New(Defaults(), nil)
	defer b.Close()
	if x, ok := b.Choose(1, nav.Vec{}, []Body{{Slot: 0, Name: "a", Host: Host{X: 2}, Dead: true}, {Slot: 2, Name: "b", Host: Host{X: 20}}}); !ok || x.Slot != 2 {
		t.Fatalf("went for %+v", x)
	}
}

// Climbing, a body covers less of the map in the same time than on the flat, where it keeps its full speed.
func TestStairsSlowTheBody(t *testing.T) {
	navs := nav.Load("../../data/nav")
	if len(navs.Maps) == 0 {
		t.Skip("nav grids not available")
	}
	steepest, flat := 1.0, 0
	for _, start := range []nav.Vec{{-15, 0, 6.5}, {9.8, 0.8, -3.9}, {-3.3, 0.4, 5.8}, {26.2, 0, 0.1}} {
		m := navs.MapAt(start)
		if m == nil {
			continue
		}
		for _, s := range m.Spots(start, 2, 40, &start, 200) {
			for yaw := 0.0; yaw < 6; yaw += 0.8 {
				b := New(Defaults(), navs)
				p := s
				b.Map, b.pos, b.moveYaw = m, &p, yaw
				k := 1.0
				for i := 0; i < 80; i++ {
					k = b.climb(1.0 / 80)
				}
				steepest = math.Min(steepest, k)
				if k > 0.99 {
					flat++
				}
				b.Close()
			}
		}
	}
	if flat == 0 || steepest > 0.95 || steepest < 0.6 {
		t.Fatalf("flat spots %d, slowest %.2f", flat, steepest)
	}
}

// A post the grid knows nothing about, half in the way: the body stops against it, and the bot steps round.
func TestBodyGetsOffACorner(t *testing.T) {
	for _, off := range []float64{-0.2, 0, 0.2} {
		b := New(Defaults(), nil)
		b.pos = &nav.Vec{}
		body, passed := nav.Vec{}, -1.0
		const hz = 80.0
		for i := 0; i < 20*hz && passed < 0; i++ {
			now := float64(i) / hz
			b.now = now
			b.place(now, 1/hz, &body)
			b.stepTo(off*0, 8, 1/hz, 3.9)
			// the body follows, but for the post at (off, 4)
			dx, dz := b.pos[0]-body[0], b.pos[2]-body[2]
			if d := math.Hypot(dx, dz); d > 0 {
				k := math.Min(1, 4.5/hz/d)
				to := nav.Vec{body[0] + dx*k, 0, body[2] + dz*k}
				if math.Hypot(to[0]-off, to[2]-4) > 0.5 {
					body = to
				}
			}
			if body[2] > 5 {
				passed = now
			}
		}
		b.Close()
		if passed < 0 || passed > 6 {
			t.Errorf("post %.1f m off the way: past it at %.1f s", off, passed)
		}
	}
}
