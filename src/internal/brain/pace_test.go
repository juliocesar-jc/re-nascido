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

// The limits that Easy and Medium put on the numbers are not for a difficulty of the player's own.
func TestOwnNumbersCount(t *testing.T) {
	for level := 0; level < 2; level++ {
		c := levelConfig(level)
		c.BurstPause, c.Own = [2]float64{4, 5}, true
		shots := map[bool]int{}
		for _, own := range []bool{false, true} {
			c.Own = own
			shots[own] = shootAt(c, func(float64) (float64, float64) { return 0, 10 }, 60).shots
		}
		if float64(shots[true]) > 0.8*float64(shots[false]) {
			t.Errorf("level %d: %d rounds with pauses of 4 s of the player's own, %d with ours", level, shots[true], shots[false])
		}
	}
}
