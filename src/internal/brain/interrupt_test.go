package brain

import (
	"testing"

	"renascido/internal/nav"
)

// The blow that throws a bot is noticed like any other, and so are those it takes on the floor.
func TestInterruptedBotTurnsToWhoeverThrewIt(t *testing.T) {
	for level := 0; level < 4; level++ {
		c := Defaults()
		c.AILevel = level
		b := New(c, nil)
		front := Body{Slot: 0, Name: "a", Host: Host{Z: 10, HasYaw: true}}
		back := Body{Slot: 2, Name: "b", Host: Host{Z: -14, Yaw: 0.25, HasYaw: true}}
		b.adoptTarget(front, 0)
		b.nextChoice = 100
		b.threats = []Body{front, back}
		b.Interrupt()
		b.Hit(1, nav.Vec{})
		turned := false
		for now := 1.0; now < 4 && !turned; now += 0.0125 {
			x, _ := b.Choose(now, nav.Vec{}, []Body{front, back})
			turned = x.Slot == 2
		}
		if who, _ := b.LastAttacker(); !turned || who != 2 {
			t.Errorf("level %d: turned %v, blames %d", level, turned, who)
		}
		b.Close()
	}
}

// Its target ran on while it was down: that is not somebody who has just come back to life elsewhere.
func TestInterruptForgetsWhereTheTargetWas(t *testing.T) {
	b := New(Defaults(), nil)
	defer b.Close()
	b.lastHost, b.hostPrev, b.hostVel = &[2]float64{0, 0}, &[4]float64{}, nav.Vec{4, 0, 0}
	b.Interrupt()
	if b.lastHost != nil || b.hostPrev != nil || b.hostVel != (nav.Vec{}) {
		t.Error("it remembers a place from before it fell")
	}
}
