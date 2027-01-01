package launcher

import (
	"time"

	"renascido/internal/gamepad"
	"renascido/internal/sfx"
)

// pad turns the controller into the keys of the launcher, only while it is in front.
type pad struct {
	in     gamepad.Reader
	held   int
	repeat time.Time
	on     bool // there was a controller
	model  int  // and of which PlayStation it was
}

func (p *pad) poll(u *ui) {
	now := time.Now()
	s, ok := p.in.Read(now)
	p.plugged(u, ok, s.PS)
	p.press(u, padKey(s), now)
}

// plugged tells when a controller arrives or goes. One of PlayStation may first be seen as an Xbox one, by Steam.
func (p *pad) plugged(u *ui, on bool, model int) {
	if on {
		u.psPad = model
	}
	if on && !p.on && (!u.known || u.t < u.quietAt) {
		return // it was already there: told after the launcher has opened, not over its sound
	}
	switch {
	case on && (!p.on || model > p.model):
		if !p.on {
			u.cue(sfx.PadOn)
		}
		u.note(u.tr(map[int]string{0: "pad_on", 4: "pad_on_ps4", 5: "pad_on_ps5"}[model]))
		p.model = model
	case !on && p.on:
		u.cue(sfx.PadOff)
		u.note(u.tr("pad_off"))
	}
	p.on, p.model = on, model
}

// padKey is the launcher key for what is held down.
func padKey(s gamepad.State) int {
	if k := map[int]int{gamepad.Up: keyUp, gamepad.Down: keyDown, gamepad.Left: keyLeft, gamepad.Right: keyRight}[s.Way()]; k != 0 {
		return k
	}
	for _, x := range [][2]int{{gamepad.A, keyOK}, {gamepad.B, keyBack}, {gamepad.LB, keyPrev}, {gamepad.RB, keyNext}, {gamepad.X, keyExtra}, {gamepad.Y, keyStar}, {gamepad.View, keyChat}, {gamepad.Menu, keyReload}} {
		if int(s.Buttons)&x[0] != 0 {
			return x[1]
		}
	}
	return 0
}

// press acts once for each press; the directions repeat while held.
func (p *pad) press(u *ui, k int, now time.Time) {
	switch {
	case k == 0:
		p.held = 0
	case k != p.held:
		p.held, p.repeat = k, now.Add(400*time.Millisecond)
		u.usingPad, u.padAt = true, [2]float64{u.mx, u.my}
		u.key(k)
	case k <= keyRight && now.After(p.repeat):
		p.repeat = now.Add(90 * time.Millisecond)
		u.key(k)
	}
}
