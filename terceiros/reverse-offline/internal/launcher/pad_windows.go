package launcher

import (
	"time"

	"reverse-offline/internal/gamepad"
)

// pad turns the controller into the keys of the launcher, only while it is in front.
type pad struct {
	in     gamepad.Reader
	held   int
	repeat time.Time
}

func (p *pad) poll(u *ui) {
	now := time.Now()
	s, _ := p.in.Read(now)
	p.press(u, padKey(s), now)
}

// padKey is the launcher key for what is held down.
func padKey(s gamepad.State) int {
	if k := map[int]int{gamepad.Up: keyUp, gamepad.Down: keyDown, gamepad.Left: keyLeft, gamepad.Right: keyRight}[s.Way()]; k != 0 {
		return k
	}
	for _, x := range [][2]int{{gamepad.A, keyOK}, {gamepad.B, keyBack}, {gamepad.LB, keyPrev}, {gamepad.RB, keyNext}, {gamepad.X, keyExtra}} {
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
