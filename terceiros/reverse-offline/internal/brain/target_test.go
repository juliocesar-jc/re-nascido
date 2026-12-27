package brain

import (
	"testing"

	"reverse-offline/internal/nav"
)

func at(slot int, x, z float64, bot bool) Body {
	return Body{Host: Host{X: x, Z: z}, Slot: slot, Name: "a", Bot: bot}
}

// Bots go after whoever is close, person or bot, and not all of them after the host in slot 0.
func TestChoose(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	host, friend, other := at(0, 40, 0, false), at(1, 10, 0, false), at(2, 0, 5, true)
	pick := func(now float64, bodies ...Body) int {
		x, ok := b.Choose(now, nav.Vec{}, bodies)
		if !ok {
			return noTarget
		}
		return x.Slot
	}
	if got := pick(0); got != noTarget {
		t.Errorf("alone, it goes after %d", got)
	}
	if got := pick(10, host, friend); got != 1 {
		t.Errorf("not the closest person: %d", got)
	}
	if got := pick(20, host, friend, at(2, 0, 5, true)); got != 1 {
		t.Errorf("it leaves a fight for someone a little closer: %d", got)
	}
	if got := pick(20.1, host, other); got != 2 {
		t.Errorf("the target left, and it does not turn to the closest one: %d", got)
	}
	moved := at(2, 90, 5, true)
	if got := pick(40, host, moved); got != 0 {
		t.Errorf("it runs after someone far away: %d", got)
	}
}

// Everyone at the same distance: the bots spread over them.
func TestChooseSpreads(t *testing.T) {
	Reset()
	taken := map[int]int{}
	for i := 0; i < 4; i++ {
		b := New(Defaults(), nil)
		team[b] = teamEntry{t: 10}
		x, _ := b.Choose(10, nav.Vec{}, []Body{at(0, 10, 0, false), at(1, 0, 10, false), at(2, -10, 0, true), at(3, 0, -10, true)})
		taken[x.Slot]++
	}
	if len(taken) != 4 {
		t.Errorf("targets: %v", taken)
	}
}

// Someone who just came back is left alone for a moment, a new target is not.
func TestGraceIsPerPlayer(t *testing.T) {
	Reset()
	b := New(Defaults(), nil)
	a := at(0, 10, 0, false)
	b.Choose(0, nav.Vec{}, []Body{a})
	b.Choose(5, nav.Vec{}, []Body{at(1, 12, 0, false)})
	if b.graceUntil > 5 {
		t.Error("a new target counts as someone who came back")
	}
	a.Name = "b"
	b.Choose(6, nav.Vec{}, []Body{a})
	if b.graceUntil < 6+graceTime {
		t.Error("someone who came back is shot at once")
	}
}
