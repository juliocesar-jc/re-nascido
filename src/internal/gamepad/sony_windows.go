package gamepad

import (
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	pDevices = user32.NewProc("GetRawInputDeviceList")
	pAbout   = user32.NewProc("GetRawInputDeviceInfoW")
)

// sonyPad is one controller being read. A goroutine keeps its last state until the device goes away.
type sonyPad struct {
	state State
	gone  bool
	path  string
	model int
	shake shaker
}

var sony struct {
	sync.Mutex
	pads map[string]*sonyPad // by the path of the device
	next time.Time
}

var moved = make(chan struct{}, 1)

// Moved tells that something changed on a controller of PlayStation. It has room for one listener.
func Moved() <-chan struct{} { return moved }

// PlayStation is the controllers of PlayStation together, and nothing of the others; ok = false when there is none.
func PlayStation(now time.Time) (State, bool) { return readSony(now) }

// XboxFirst says whether the first controller Windows knows as of an Xbox is there. Slow when it is not.
func XboxFirst() bool {
	_, ok := read(0)
	return ok
}

// readSony is the state of the PlayStation controllers together; ok = false when there is none.
func readSony(now time.Time) (s State, ok bool) {
	sony.Lock()
	defer sony.Unlock()
	if !now.Before(sony.next) {
		sony.next = now.Add(lookEach)
		findSony()
	}
	for path, p := range sony.pads {
		switch {
		case p.gone:
			p.shake.close()
			delete(sony.pads, path)
		case p.state.PS != 0:
			if ok {
				s = join(s, p.state)
			} else {
				s, ok = p.state, true
			}
		}
	}
	return s, ok
}

// findSony opens the controllers that are not being read yet. The caller holds the lock.
func findSony() {
	type device struct {
		handle uintptr
		kind   uint32
	}
	var n uint32
	size := unsafe.Sizeof(device{})
	if r, _, _ := pDevices.Call(0, uintptr(unsafe.Pointer(&n)), size); int32(r) != 0 || n == 0 {
		return
	}
	list := make([]device, n)
	r, _, _ := pDevices.Call(uintptr(unsafe.Pointer(&list[0])), uintptr(unsafe.Pointer(&n)), size)
	if int32(r) < 0 {
		return
	}
	const hid, aboutName, aboutInfo = 2, 0x20000007, 0x2000000b
	for _, d := range list[:r] {
		if d.kind != hid {
			continue
		}
		info := [8]uint32{32} // RID_DEVICE_INFO of a HID device: size, kind, vendor, product, version, page and usage
		got := uint32(32)
		if r, _, _ := pAbout.Call(d.handle, aboutInfo, uintptr(unsafe.Pointer(&info[0])), uintptr(unsafe.Pointer(&got))); int32(r) < 0 {
			continue
		}
		model, usage := sonyModel(info[3]), info[5]
		const gameController = 0x00050001 // page 1 (generic desktop), usage 5 (gamepad), as two words
		if info[2] != sonyVendor || model == 0 || usage != gameController {
			continue
		}
		var name [512]uint16
		chars := uint32(len(name))
		if r, _, _ := pAbout.Call(d.handle, aboutName, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&chars))); int32(r) <= 0 {
			continue
		}
		path := syscall.UTF16ToString(name[:])
		if sony.pads[path] != nil {
			continue
		}
		open, err := syscall.CreateFile(&name[0], syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			continue // another program keeps it for itself
		}
		if sony.pads == nil {
			sony.pads = map[string]*sonyPad{}
		}
		p := &sonyPad{path: path, model: model}
		sony.pads[path] = p
		go p.follow(open, model)
	}
}

// follow reads the reports as they arrive: hundreds each second, so none may wait.
func (p *sonyPad) follow(device syscall.Handle, model int) {
	defer syscall.CloseHandle(device)
	report := make([]byte, 1024)
	for {
		var n uint32
		err := syscall.ReadFile(device, report, &n, nil)
		s, ok := State{}, false
		if err == nil {
			s, ok = parseSony(model, report[:n])
		}
		sony.Lock()
		news := err != nil || ok && s != p.state
		if ok {
			p.state = s
		}
		p.gone = err != nil
		sony.Unlock()
		if news {
			select {
			case moved <- struct{}{}:
			default:
			}
		}
		if err != nil {
			return // unplugged, or out of reach
		}
	}
}
