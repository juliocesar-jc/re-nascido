package sfx

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	winmm     = syscall.NewLazyDLL("winmm.dll")
	pOpen     = winmm.NewProc("waveOutOpen")
	pPrepare  = winmm.NewProc("waveOutPrepareHeader")
	pWrite    = winmm.NewProc("waveOutWrite")
	pReset    = winmm.NewProc("waveOutReset")
	pUnready  = winmm.NewProc("waveOutUnprepareHeader")
	pClose    = winmm.NewProc("waveOutClose")
	kernel32  = syscall.NewLazyDLL("kernel32.dll")
	pNewEvent = kernel32.NewProc("CreateEventW")
	pWaitFor  = kernel32.NewProc("WaitForSingleObject")
	pShut     = kernel32.NewProc("CloseHandle")
)

type format struct {
	tag, channels      uint16
	rate, bytes        uint32
	align, bits, extra uint16
}

type header struct {
	data            *int16
	length, written uint32
	user            uintptr
	flags, loops    uint32
	next, reserved  uintptr
}

const (
	pieces    = 5
	piece     = Rate / 100 // 10 ms
	done      = 1
	idleClose = 5 * time.Second // the sound card is let go when the player stops
)

var (
	out     mixer
	running bool // the device is open; guarded by out
)

// Play begins a sound, at volume percent, over what is already sounding. Without a sound card it does nothing.
func Play(id ID, volume int) {
	if id < 0 || id >= count || volume <= 0 {
		return
	}
	out.Lock()
	defer out.Unlock()
	out.add(id, min(volume, 100))
	if !running {
		running = true
		go run()
	}
}

// run keeps the sound card fed while there is something to hear, and a moment after.
func run() {
	stop := func() {
		out.Lock()
		running, out.voices = false, nil
		out.Unlock()
	}
	event, _, _ := pNewEvent.Call(0, 0, 0, 0)
	if event == 0 {
		stop()
		return
	}
	defer pShut.Call(event)
	f := format{tag: 1, channels: 1, rate: Rate, bytes: Rate * 2, align: 2, bits: 16}
	var device uintptr
	const anyDevice, byEvent = ^uintptr(0), 0x50000
	if r, _, _ := pOpen.Call(uintptr(unsafe.Pointer(&device)), anyDevice, uintptr(unsafe.Pointer(&f)), event, 0, byEvent); r != 0 {
		stop()
		return
	}
	// Windows keeps these addresses: they are on the heap, which does not move, and in use until the device closes.
	heads, data := new([pieces]header), new([pieces][piece]int16)
	const size = unsafe.Sizeof(header{})
	for i := range heads {
		heads[i] = header{data: &data[i][0], length: piece * 2}
		pPrepare.Call(device, uintptr(unsafe.Pointer(&heads[i])), size)
		heads[i].flags |= done // free to be filled
	}
	defer func() {
		pReset.Call(device)
		for i := range heads {
			pUnready.Call(device, uintptr(unsafe.Pointer(&heads[i])), size)
		}
		pClose.Call(device)
	}()
	last, next := time.Now(), 0
	for {
		out.Lock()
		for heads[next].flags&done != 0 {
			if out.fill(data[next][:]) {
				last = time.Now()
			}
			heads[next].flags &^= done
			if r, _, _ := pWrite.Call(device, uintptr(unsafe.Pointer(&heads[next])), size); r != 0 { // the card is gone
				running, out.voices = false, nil
				out.Unlock()
				return
			}
			next = (next + 1) % pieces
		}
		if len(out.voices) == 0 && time.Since(last) > idleClose {
			running = false
			out.Unlock()
			return
		}
		out.Unlock()
		pWaitFor.Call(event, 100)
	}
}

// Use takes the sounds read from the game in place of ours, for those it has. nil goes back to ours.
func Use(sounds map[ID][]int16) { out.use(sounds) }

// Long is how many seconds a sound is heard for.
func Long(id ID) float64 { return out.long(id) }
