package launcher

import (
	"testing"
	"time"
)

func TestPad(t *testing.T) {
	for want, s := range map[int]padState{
		keyUp: {buttons: 0x1}, keyDown: {thumbs: [4]int16{0, -30000}}, keyLeft: {buttons: 0x4}, keyRight: {thumbs: [4]int16{30000}},
		keyOK: {buttons: 0x1000}, keyBack: {buttons: 0x2000}, keyPrev: {buttons: 0x100}, keyNext: {buttons: 0x200},
		keyExtra: {buttons: 0x4000}, keyPartPrev: {lt: 255}, keyPartNext: {rt: 255}, 0: {lt: 40, thumbs: [4]int16{5000, 5000}},
	} {
		if got := s.key(); got != want {
			t.Errorf("%+v: %d, want %d", s, got, want)
		}
	}
	d := &dialog{labels: []string{"a", "b", "c", "d"}}
	u, p, now := &ui{box: d}, &pad{}, time.Now()
	step := func(k int, after time.Duration, sel int) {
		t.Helper()
		now = now.Add(after)
		p.press(u, k, now)
		if d.sel != sel {
			t.Errorf("on %d, want %d", d.sel, sel)
		}
	}
	step(keyDown, 0, 1)
	step(keyDown, 100*time.Millisecond, 1) // still held: no repeat yet
	step(keyDown, 400*time.Millisecond, 2) // held long enough
	step(0, time.Millisecond, 2)
	step(keyUp, time.Millisecond, 1)
	if !u.usingPad || u.keyName(keyOK) != "A" {
		t.Error("the hints should show the controller's buttons")
	}
}
