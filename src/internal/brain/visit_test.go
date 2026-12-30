package brain

import (
	"fmt"
	"testing"

	"renascido/internal/nav"
)

// goers plays secs of five bots that stay where they are and says how many different ones chose the person.
func goers(t *testing.T, level int, set []nav.Vec, man nav.Vec, secs float64, each func(i int, b *Brain, now float64)) int {
	navs := nav.Load("../../data/nav")
	if len(navs.Maps) == 0 {
		t.Skip("nav grids not available")
	}
	var bs []*Brain
	for _, p := range set {
		b := New(levelConfig(level), navs)
		b.Map = navs.MapAt(p)
		bs = append(bs, b)
		defer b.Close()
	}
	went := map[int]bool{}
	for now := 1.0; now < 1+secs; now += 0.05 {
		for i, b := range bs {
			bodies := []Body{{Slot: 0, Name: "p", Host: Host{X: man[0], Y: man[1], Z: man[2]}}}
			for j, p := range set {
				if j != i {
					bodies = append(bodies, Body{Slot: j + 1, Name: fmt.Sprint("b", j), Bot: true, Host: Host{X: p[0], Y: p[1], Z: p[2]}})
				}
			}
			if each != nil {
				each(i, b, now)
			}
			teamMu.Lock()
			team[b] = teamEntry{set[i][0], set[i][1], set[i][2], now}
			teamMu.Unlock()
			if x, _ := b.Choose(now, set[i], bodies); x.Slot == 0 {
				went[i] = true
			}
		}
	}
	return len(went)
}

// Where everybody was in a match of the project's owner when the person was born at the east end of the police station.
// With the bots next to each other, nobody went.
func TestSomebodyGoesToTheLonely(t *testing.T) {
	Reset()
	east := nav.Vec{27.7, 0, 8.5}
	for i, set := range [][]nav.Vec{
		{{-6, 1, -6}, {-10, 0, -3}, {-14, 0, -2}, {-18, 0, -2}, {-26, 0, -13}},
		{{-3, 1, -5}, {-9, 1, -4}, {-17, 0, -2}, {-21, 0, -3}, {-25, 0, -13}},
		{{-3, 1, -6}, {-5, 1, -5}, {-21, 0, -1}, {-23, 0, 1}, {-26, 0, -13}},
	} {
		for level := 0; level < 4; level++ {
			if n := goers(t, level, set, east, 8, nil); n < 1 || n > 2 || level == 0 && n != 1 {
				t.Errorf("moment %d, level %d: %d bots went", i, level, n)
			}
		}
	}
	set0 := nav.Vec{-10, 0, -3}
	// Somebody near is company enough, and a bot under fire does not turn its back.
	if n := goers(t, 3, []nav.Vec{{16, 0, -5}, {-10, 0, -3}, {-26, 0, -13}}, nav.Vec{27.7, 0, 8.5}, 8, nil); n > 1 {
		t.Errorf("%d bots crossed the map to somebody who is not alone", n)
	}
	if n := goers(t, 3, []nav.Vec{{-10, 0, -3}, {-14, 0, -2}}, east, 8, func(_ int, b *Brain, now float64) {
		p := set0
		b.pos = &p
		b.Hit(now, p)
	}); n != 0 {
		t.Errorf("%d bots left while being shot", n)
	}
}

// Every match starts its clock again, and the server does not: the second one goes like the first.
func TestLonelyInTheSecondMatch(t *testing.T) {
	Reset()
	set := []nav.Vec{{-10, 0, -3}, {-41, 0, -1}}
	far := nav.Vec{27.7, 0, 8.5}
	lonely[0] = loneliness{190, 200} // somebody was alone at second 200 of the first match
	old := New(Defaults(), nil)
	defer old.Close()
	calls[old] = call{x: 27, z: 8, t: 200, visit: 0}
	if n := goers(t, 3, set, far, 3, nil); n == 0 {
		t.Error("nobody went in the second match")
	}
}

// In a duel, the shots come from the very one it is after. It stays, on any floor.
func TestStaysInADuel(t *testing.T) {
	for _, height := range []float64{0, 4} {
		Reset()
		c := Defaults()
		c.AILevel = 3
		b := New(c, nil)
		p := nav.Vec{}
		b.pos = &p
		foe := Body{Slot: 1, Name: "q", Bot: true, Alive: true, Host: Host{X: -12, Y: height, HasYaw: true, Yaw: 1.5708}}
		man := Body{Slot: 0, Name: "p", Alive: true, Host: Host{X: 60}}
		for now, hit := 1.0, 0.0; now < 20; now += 0.05 {
			bodies := []Body{foe}
			if now > 3 {
				bodies = append(bodies, man)
			}
			b.Choose(now, p, bodies)
			if now > hit {
				hit = now + 0.5
				b.Hit(now, p)
			}
			if b.Visiting() {
				t.Errorf("height %.0f: left the duel after %.1f s", height, now-3)
				break
			}
		}
		b.Close()
	}
}

// Two that go the same way do not hold each other up; somebody who attacks from right there does.
func TestVisitGoesOn(t *testing.T) {
	Reset()
	c := Defaults()
	a, b := New(c, nil), New(c, nil)
	defer a.Close()
	defer b.Close()
	man := Body{Slot: 0, Name: "p", Host: Host{X: 60}}
	at := func(b *Brain, x float64) nav.Vec { p := nav.Vec{x, 0, 0}; b.pos = &p; return p }
	other := func(slot int, x float64) Body {
		return Body{Slot: slot, Name: fmt.Sprint(slot), Bot: true, Host: Host{X: x, HasYaw: true, Yaw: 0}}
	}
	now, x, y := 1.0, 0.0, -26.0
	for ; now < 8; now, x, y = now+0.05, x+0.1, min(x-2, y+0.6) { // the second one catches up with the first
		a.Choose(now, at(a, x), []Body{man, other(2, y)})
		b.Choose(now, at(b, y), []Body{man, other(1, x)})
	}
	if x-y > 3 {
		t.Fatal("they never got together")
	}
	if !a.Visiting() || !b.Visiting() {
		t.Fatalf("on the way: %v %v", a.Visiting(), b.Visiting())
	}
	enemy := Body{Slot: 3, Name: "e", Bot: true, Host: Host{X: x + 3, HasYaw: true, Yaw: -1.5708}}
	if got, _ := a.Choose(now, at(a, x), []Body{man, enemy}); a.Visiting() {
		t.Errorf("walks past somebody who aims at it from 3 m (chose %d)", got.Slot)
	}
}
