package typing

import "unsafe"

// Focus gets the keyboard for a window. Windows only gives it to the program that had the last key or click, and may
// refuse: then the window must go away and the player be told, never stay there taking keys that do nothing.
type Focus struct {
	Hwnd    uintptr
	Timer   uintptr // the timer of Hwnd that is used: its message must call Again
	Alone   bool    // for tests in a desktop that nobody sees, where no window can have the keyboard: do not insist
	Got     func()
	Refused func()
	tries   int
}

func (f *Focus) Ask() { f.tries = 0; f.Again() }

func (f *Focus) Again() {
	pSetForeground.Call(f.Hwnd)
	if h, _, _ := pForeground.Call(); h == f.Hwnd {
		f.Stop()
		pSetFocus.Call(f.Hwnd)
		f.Got()
		return
	}
	if f.Alone {
		return
	}
	if f.tries++; f.tries > 6 {
		f.Stop()
		f.Refused()
		return
	}
	var still struct { // INPUT of a mouse that does not move: opened from a controller, the last key was not ours
		kind uint32
		rest [36]byte
	}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&still)), unsafe.Sizeof(still))
	pSetTimer.Call(f.Hwnd, f.Timer, 40, 0)
}

func (f *Focus) Stop() { pKillTimer.Call(f.Hwnd, f.Timer) }

// Held are the keys of the keyboard that are down now.
func Held() []uint32 { return heldNow() }

// FreeMouse takes the mouse out of the cage where games keep it.
func FreeMouse() { pClipCursor.Call(0) }
