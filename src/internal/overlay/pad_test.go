package overlay

import (
	"testing"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/gamepad"
)

func TestPadWatch(t *testing.T) {
	var p padWatch
	now, open := time.Now(), false
	const both = gamepad.L3 | gamepad.R3
	step := func(what string, buttons uint16, after time.Duration, want int) {
		t.Helper()
		now = now.Add(after)
		got := p.step(gamepad.State{Buttons: buttons}, "sticks", open, now)
		if got != want {
			t.Errorf("%s: %d, want %d", what, got, want)
		}
		if got == padToggle {
			open = !open
		}
	}
	const ms = time.Millisecond
	step("playing", gamepad.A|gamepad.Up, 0, 0)
	step("one stick", gamepad.L3, 20*ms, 0)
	step("held alone for long", gamepad.L3, 3*time.Second, 0)
	step("both", both, 20*ms, 0)
	step("let go too soon", 0, 200*ms, 0)
	step("both again", both, 20*ms, 0)
	step("not yet", both, 200*ms, 0)
	step("held long enough", both|gamepad.Up, 200*ms, padToggle)
	step("still held", both|gamepad.Up, 3*time.Second, 0) // and what was held before it opened does nothing in it
	step("let go", 0, 20*ms, 0)
	step("down", gamepad.Down, 20*ms, canvas.KeyDown)
	step("held", gamepad.Down, 100*ms, 0)
	step("held for long", gamepad.Down, 400*ms, canvas.KeyDown)
	step("let go", 0, 20*ms, 0)
	step("A", gamepad.A, 20*ms, canvas.KeyOK)
	step("A does not repeat", gamepad.A, 2*time.Second, 0)
	step("let go", 0, 20*ms, 0)
	step("B", gamepad.B, 20*ms, canvas.KeyBack)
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
	if canvas.Plain(opens(State{Key: "F8", Pad: "view_menu"})) != "F8 abre o painel por cima do jogo" || canvas.Plain(opens(State{Key: "F8", Pad: "view_menu", HasPad: true, PadPS: 5})) != "Segure L3 + R3 para abrir o painel" {
		t.Error("the notice")
	}
}

// View and Menu together open the pause menu of the game. Who had them saved holds the sticks now.
func TestOldChord(t *testing.T) {
	for _, saved := range []string{"view_menu", "sticks"} {
		var p padWatch
		now := time.Now()
		for _, b := range []uint16{gamepad.View | gamepad.Menu, gamepad.L3 | gamepad.R3} {
			p.step(gamepad.State{Buttons: b}, saved, false, now)
			if got := p.step(gamepad.State{Buttons: b}, saved, false, now.Add(time.Second)); (got == padToggle) != (b == gamepad.L3|gamepad.R3) {
				t.Errorf("%s with %x: %d", saved, b, got)
			}
			now = now.Add(2 * time.Second)
			p.step(gamepad.State{}, saved, false, now)
		}
		if !ValidChord(saved) || canvas.Plain(chordName(saved, 5)) != "L3 + R3" || canvas.Plain(chordName(saved, 0)) != "LS + RS" {
			t.Error(saved)
		}
	}
}
