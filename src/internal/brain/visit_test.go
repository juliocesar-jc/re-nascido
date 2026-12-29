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
	Reset()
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
	// Somebody near is company enough, and a bot under fire does not turn its back.
	if n := goers(t, 3, []nav.Vec{{16, 0, -5}, {-10, 0, -3}, {-26, 0, -13}}, nav.Vec{27.7, 0, 8.5}, 8, nil); n > 1 {
		t.Errorf("%d bots crossed the map to somebody who is not alone", n)
	}
	if n := goers(t, 3, []nav.Vec{{-10, 0, -3}, {-14, 0, -2}}, east, 8, func(_ int, b *Brain, now float64) { b.hitAt = now }); n != 0 {
		t.Errorf("%d bots left while being shot", n)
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
