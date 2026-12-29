package keeper

import (
	"syscall"
	"time"
	"unsafe"

	"renascido/internal/logx"
)

type gameMemory syscall.Handle

func (g gameMemory) read(at uint64, n int) []byte {
	if at < 0x10000 {
		return nil
	}
	return read(syscall.Handle(g), uintptr(at), n)
}

func (g gameMemory) write(at uint64, b []byte) bool {
	var wrote uintptr
	r, _, _ := pWriteMemory.Call(uintptr(g), uintptr(at), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&wrote)))
	return r != 0 && int(wrote) == len(b)
}

// StartClock follows the game called exe() for as long as the server runs. want is the length chosen, in seconds.
func StartClock(exe func() string, want func() int) *Clock {
	c := &Clock{want: want, done: make(chan struct{}), ended: make(chan struct{})}
	go func() {
		defer close(c.ended)
		skip := map[uint32]bool{} // games that are not the one we know
		for c.wait(2 * time.Second) {
			for pid := range pids(exe()) {
				if !skip[pid] {
					skip[pid] = c.follow(pid)
				}
			}
		}
	}()
	return c
}

// wait pauses for d; false = the server stopped.
func (c *Clock) wait(d time.Duration) bool {
	select {
	case <-c.done:
		return false
	case <-time.After(d):
		return true
	}
}

// follow keeps the length right in one open game until it closes or the server stops. unknown = it is not the game we
// know, and it was left alone.
func (c *Clock) follow(pid uint32) (unknown bool) {
	const access = 0x0008 | 0x0010 | 0x0020 | 0x1000 | syscall.SYNCHRONIZE // change, read and write its memory; ask about it; know when it ends
	h, err := syscall.OpenProcess(access, false, pid)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	defer c.round.Store(0)
	m, base := gameMemory(h), uint64(0)
	open := func() bool {
		s, err := syscall.WaitForSingleObject(h, 0)
		return err == nil && s == syscall.WAIT_TIMEOUT
	}
	for i := 0; ; i++ { // a game that has just been started is still loading
		if at, _ := module(pid); at != 0 && knownCount(m, uint64(at)) {
			base = uint64(at)
			break
		}
		if !open() {
			return false
		}
		if i == 150 { // five minutes: a slow PC takes its time
			logx.Log("clock", "game %d is not the one we know: its round clock is left as it is", pid)
			return true
		}
		if !c.wait(2 * time.Second) {
			return false
		}
	}
	defer func() {
		if open() {
			setRound(m, base, 0)
			setScripts(m, base, false)
		}
	}()
	for open() {
		want := c.want()
		if setRound(m, base, want) {
			if want == 0 {
				want = defaultRound
			}
			logx.Log("clock", "the next round lasts %d s", want)
		}
		c.round.Store(int64(roundNow(m, base)))
		if match, known := inMatch(m, base); known && setScripts(m, base, match) && match {
			logx.Log("clock", "the tutorial and the training scripts stay off in matches")
		}
		if !c.wait(250 * time.Millisecond) {
			break
		}
	}
	return false
}
