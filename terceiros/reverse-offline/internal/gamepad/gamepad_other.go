//go:build !windows

package gamepad

func read(uint32) (State, bool) { return State{}, false }
