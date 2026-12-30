package gamepad

import (
	"syscall"
	"unsafe"
)

var get = syscall.NewLazyDLL("xinput1_4.dll").NewProc("XInputGetState")

func read(n uint32) (State, bool) {
	if get.Find() != nil {
		return State{}, false
	}
	var s struct { // XINPUT_STATE
		packet  uint32
		buttons uint16
		lt, rt  uint8
		thumbs  [4]int16
	}
	if r, _, _ := get.Call(uintptr(n), uintptr(unsafe.Pointer(&s))); r != 0 {
		return State{}, false
	}
	return State{Buttons: s.buttons, X: s.thumbs[0], Y: s.thumbs[1]}, true
}
