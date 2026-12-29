package brain

import (
	"math"
	"testing"

	"renascido/internal/nav"
)

// pace plays secs of a duel on the police station, in the main hall: somebody dist metres away aims at the bot all the
// time. It counts the rolls and sidesteps and finds the longest time with the gun up and nothing leaving it.
func pace(t *testing.T, level int, dist, secs float64) (rolls, sidesteps int, silent float64) {
	navs := nav.Load("../../data/nav")
	if len(navs.Maps) == 0 {
		t.Skip("nav grids not available")
	}
	const dt = 1.0 / 80
	start := nav.Vec{-15, 0, 6.5}
	m := navs.MapAt(start)
	var foe nav.Vec
	for _, s := range m.Spots(start, dist-1, dist+1, &start, 200) {
		if m.LOS(nav.Vec{start[0], start[1] + eyeHeight, start[2]}, nav.Vec{s[0], s[1] + eyeHeight, s[2]}) {
			foe = s
		}
	}
	if foe == (nav.Vec{}) {
		t.Skip("no place to stand")
	}
	c := levelConfig(level)
	c.RollChance = [4]float64{.18, .40, .65, .90}[level]
	b := New(c, navs)
	defer b.Close()
	at, up, strafe := start, 0.0, 0.0
	for now := 0.0; now < secs; now += dt {
		body := Body{Slot: 0, Name: "a", Host: Host{X: foe[0], Y: foe[1], Z: foe[2], Yaw: math.Atan2(at[0]-foe[0], at[2]-foe[2]), HasYaw: true}}
		b.Choose(now, at, []Body{body})
		a := b.Step(now, dt, body.Host, &at)
		if a.Pos != nil {
			at = *a.Pos
		}
		if a.RollEdge && a.Rolling || a.RollEdge && b.rollT0 != nil && !b.rollOff {
			rolls++
		}
		if b.strafeTill > strafe {
			strafe = b.strafeTill
			sidesteps++
		}
		if a.Aim != nil && !a.Moving && !a.Shot && !b.Reloading {
			up += dt
			silent = math.Max(silent, up)
		} else {
			up = 0
		}
	}
	return
}

// A beginner does not live rolling, and nobody stands with the gun on somebody without firing it.
func TestPace(t *testing.T) {
	for level := 0; level < 4; level++ {
		rolls, steps, silent := pace(t, level, 16, 240)
		t.Logf("level %d: %.1f rolls and %.1f sidesteps a minute, gun up in silence for %.1f s at the most", level, float64(rolls)/4, float64(steps)/4, silent)
		if most := [4]float64{4, 20, 40, 60}[level]; float64(rolls)/4 > most {
			t.Errorf("level %d rolls %.1f times a minute", level, float64(rolls)/4)
		}
		if most := [4]float64{2.4, 1.3, 2.5, 2.5}[level]; silent > most {
			t.Errorf("level %d stands with the gun up for %.1f s without firing", level, silent)
		}
	}
}

// Far from everybody, a person is somebody's business; next to a fight, the bots in it stay in it.
func TestSomebodyGoesToTheLonely(t *testing.T) {
	man := Body{Slot: 0, Name: "p", Host: Host{X: 27}}
	west := []Body{man, {Slot: 2, Name: "b", Host: Host{X: -36}, Bot: true}, {Slot: 3, Name: "c", Host: Host{X: -40}, Bot: true}, {Slot: 4, Name: "d", Host: Host{X: -42}, Bot: true}}
	goes := func(level int, me float64, bodies []Body) bool {
		c := Defaults()
		c.AILevel = level
		b := New(c, nil)
		defer b.Close()
		x, _ := b.Choose(1, nav.Vec{me, 0, 0}, bodies)
		return x.Slot == 0
	}
	for level := 0; level < 4; level++ {
		if !goes(level, -12, west) {
			t.Errorf("level %d: the nearest bot, with nobody near, left the person alone", level)
		}
		if goes(level, -34, west) {
			t.Errorf("level %d: a bot walked out of a fight", level)
		}
	}
}
