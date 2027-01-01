package gamepad

import (
	"syscall"
	"time"
	"unsafe"

	"renascido/internal/logx"
)

var (
	hid          = syscall.NewLazyDLL("hid.dll")
	pPreparsed   = hid.NewProc("HidD_GetPreparsedData")
	pFreeParsed  = hid.NewProc("HidD_FreePreparsedData")
	pCaps        = hid.NewProc("HidP_GetCaps")
	pCancelIoOut = syscall.NewLazyDLL("kernel32.dll").NewProc("CancelIoEx")
)

// shaker makes one controller shake. It has a way in of its own: the one that reads is always waiting for a report.
type shaker struct {
	want chan [2]uint8 // room for one: only the last counts
	last [2]uint8
	shut bool
}

var shaking struct { // with the lock of sony
	want  [2]uint8
	trial time.Time // until when it shakes only to be felt
}

// Shake makes every controller of PlayStation shake, until told again: the big motor and the small one, from 0 to 255.
func Shake(big, small uint8) {
	sony.Lock()
	defer sony.Unlock()
	shaking.want = [2]uint8{big, small}
	shakeAll()
}

// TryShake makes them shake for a moment, whatever the game wants.
func TryShake() {
	const long = 700 * time.Millisecond
	sony.Lock()
	defer sony.Unlock()
	shaking.trial = time.Now().Add(long)
	shakeAll()
	time.AfterFunc(long, func() {
		sony.Lock()
		defer sony.Unlock()
		shakeAll()
	})
}

func shakeAll() {
	v := shaking.want
	if time.Now().Before(shaking.trial) {
		v = [2]uint8{200, 200}
	}
	for _, p := range sony.pads {
		if !p.gone && p.state.PS != 0 {
			p.shake.to(p, v)
		}
	}
}

// to is called with the lock.
func (s *shaker) to(p *sonyPad, v [2]uint8) {
	if s.shut || v == s.last || p.path == "" {
		return
	}
	s.last = v
	if s.want == nil {
		s.want = make(chan [2]uint8, 1)
		go shakes(p.path, p.model, s.want)
	}
	select { // the one that waits is old
	case <-s.want:
	default:
	}
	s.want <- v
}

func (s *shaker) close() {
	if s.want != nil && !s.shut {
		close(s.want)
	}
	s.shut = true
}

// shakes writes what is wanted to the controller at path until want is closed.
func shakes(path string, model int, want <-chan [2]uint8) {
	h, size := openOut(path)
	if h == syscall.InvalidHandle {
		logx.Log("pad", "the controller cannot be made to shake: Windows does not let it be written to")
		for range want { // it works, without shaking
		}
		return
	}
	defer syscall.CloseHandle(h)
	n, told := uint8(0), false
	for v := range want {
		r := shakeReport(model, size, v[0], v[1], n)
		if r == nil {
			continue
		}
		n = (n + 1) & 15
		late := time.AfterFunc(time.Second, func() { pCancelIoOut.Call(uintptr(h), 0) }) // one that went away may keep us here
		var wrote uint32
		err := syscall.WriteFile(h, r, &wrote, nil)
		if late.Stop(); err != nil && !told {
			told = true
			logx.Log("pad", "the controller of PlayStation %d did not take the order to shake (%d bytes): %v", model, size, err)
		}
		time.Sleep(8 * time.Millisecond) // by Bluetooth there is no room for more
	}
}

// openOut opens a controller to write to it, and says how long its reports are.
func openOut(path string) (syscall.Handle, int) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return syscall.InvalidHandle, 0
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return syscall.InvalidHandle, 0
	}
	var about uintptr
	var caps [32]uint16 // HIDP_CAPS: usage, page, and the longest of what comes, what goes and what is set
	if r, _, _ := pPreparsed.Call(uintptr(h), uintptr(unsafe.Pointer(&about))); r&0xff == 0 {
		syscall.CloseHandle(h)
		return syscall.InvalidHandle, 0
	}
	pCaps.Call(about, uintptr(unsafe.Pointer(&caps)))
	pFreeParsed.Call(about)
	return h, int(caps[3])
}
