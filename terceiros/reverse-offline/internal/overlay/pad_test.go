package overlay

import (
	"testing"
	"time"

	"reverse-offline/internal/gamepad"
)

func TestPadWatch(t *testing.T) {
	var p padWatch
	now, open := time.Now(), false
	const both = gamepad.View | gamepad.Menu
	step := func(what string, buttons uint16, after time.Duration, want int) {
		t.Helper()
		now = now.Add(after)
		got := p.step(gamepad.State{Buttons: buttons}, "view_menu", open, now)
		if got != want {
			t.Errorf("%s: %d, want %d", what, got, want)
		}
		if got == padToggle {
			open = !open
		}
	}
	const ms = time.Millisecond
	step("playing", gamepad.A|gamepad.Up, 0, 0)
	step("the scoreboard", gamepad.View, 20*ms, 0)
	step("held alone for long", gamepad.View, 3*time.Second, 0)
	step("both", both, 20*ms, 0)
	step("let go too soon", 0, 300*ms, 0)
	step("both again", both, 20*ms, 0)
	step("not yet", both, 400*ms, 0)
	step("held long enough", both|gamepad.Up, 200*ms, padToggle)
	step("still held", both|gamepad.Up, 3*time.Second, 0) // and what was held before it opened does nothing in it
	step("let go", 0, 20*ms, 0)
	step("down", gamepad.Down, 20*ms, 0x28)
	step("held", gamepad.Down, 100*ms, 0)
	step("held for long", gamepad.Down, 400*ms, 0x28)
	step("let go", 0, 20*ms, 0)
	step("A", gamepad.A, 20*ms, 0x0D)
	step("A does not repeat", gamepad.A, 2*time.Second, 0)
	step("let go", 0, 20*ms, 0)
	step("B", gamepad.B, 20*ms, 0x1B)
	open = false // the panel closed
	step("B still held in the game", gamepad.B, 20*ms, 0)
	step("let go", 0, 20*ms, 0)
	step("playing", gamepad.B, 20*ms, 0)
	if got := p.step(gamepad.State{Buttons: both}, Off, false, now); got != 0 {
		t.Error("it is off")
	}
	if p.step(gamepad.State{Buttons: both}, Off, false, now.Add(time.Minute)) != 0 {
		t.Error("it is off")
	}
	if opens(State{Key: "F8", Pad: "view_menu"}) != "F8 abre o RE:NASCIDO por cima do jogo" || opens(State{Key: "F8", Pad: "view_menu", HasPad: true}) != "Segure View + Menu para abrir o RE:NASCIDO" {
		t.Error("the notice")
	}
}
