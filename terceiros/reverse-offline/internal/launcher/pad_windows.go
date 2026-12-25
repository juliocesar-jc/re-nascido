package launcher

import (
	"syscall"
	"time"
	"unsafe"
)

var pPad = syscall.NewLazyDLL("xinput1_4.dll").NewProc("XInputGetState")

// padState is XINPUT_STATE.
type padState struct {
	packet  uint32
	buttons uint16
	lt, rt  uint8
	thumbs  [4]int16
}

// pad reads an Xbox style controller, only while the launcher is in front.
type pad struct {
	next   time.Time // when to look again for a missing controller
	held   int
	repeat time.Time
}

func (p *pad) poll(u *ui) {
	now := time.Now()
	if now.Before(p.next) {
		return
	}
	var s padState
	if pPad.Find() != nil {
		p.next = now.Add(time.Hour)
		return
	}
	if r, _, _ := pPad.Call(0, uintptr(unsafe.Pointer(&s))); r != 0 {
		p.next, p.held = now.Add(3*time.Second), 0
		return
	}
	p.press(u, s.key(), now)
}

// key is the launcher key for what is held down.
func (s *padState) key() int {
	k, b := 0, s.buttons
	switch {
	case b&0x1 != 0 || s.thumbs[1] > 18000:
		k = keyUp
	case b&0x2 != 0 || s.thumbs[1] < -18000:
		k = keyDown
	case b&0x4 != 0 || s.thumbs[0] < -18000:
		k = keyLeft
	case b&0x8 != 0 || s.thumbs[0] > 18000:
		k = keyRight
	case b&0x1000 != 0:
		k = keyOK
	case b&0x2000 != 0:
		k = keyBack
	case b&0x100 != 0:
		k = keyPrev
	case b&0x200 != 0:
		k = keyNext
	case b&0x4000 != 0:
		k = keyExtra
	case s.lt > 100:
		k = keyPartPrev
	case s.rt > 100:
		k = keyPartNext
	}
	return k
}

// press acts once for each press; the directions repeat while held.
func (p *pad) press(u *ui, k int, now time.Time) {
	switch {
	case k == 0:
		p.held = 0
	case k != p.held:
		p.held, p.repeat = k, now.Add(400*time.Millisecond)
		u.usingPad = true
		u.key(k)
	case k <= keyRight && now.After(p.repeat):
		p.repeat = now.Add(90 * time.Millisecond)
		u.key(k)
	}
}
