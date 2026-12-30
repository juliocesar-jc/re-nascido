//go:build !windows

package gamepad

import "time"

func read(uint32) (State, bool)        { return State{}, false }
func readSony(time.Time) (State, bool) { return State{}, false }
