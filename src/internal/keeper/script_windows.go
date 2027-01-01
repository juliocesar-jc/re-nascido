package keeper

import (
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"renascido/internal/logx"
	"renascido/internal/setup"
)

// watcher keeps the scripts off in every game open on this PC, for as long as the launcher runs. It does not belong to
// the server: whoever joins a friend's match has none here, and their game would start the script all the same.
type watcher struct {
	done, ended chan struct{}
	stop        sync.Once
}

func (w *watcher) wait(d time.Duration) bool {
	select {
	case <-w.done:
		return false
	case <-time.After(d):
		return true
	}
}

// WatchScripts starts it. The function it returns ends it, and gives an open game its own code back first.
func WatchScripts(exe func() string) (stop func()) {
	w := &watcher{done: make(chan struct{}), ended: make(chan struct{})}
	go func() {
		defer close(w.ended)
		skip := map[uint32]bool{} // games that are not the one we know
		for w.wait(2 * time.Second) {
			for pid := range pids(exe()) {
				if !skip[pid] {
					skip[pid] = w.follow(pid)
				}
			}
		}
	}()
	return func() {
		w.stop.Do(func() { close(w.done) })
		select {
		case <-w.ended:
		case <-time.After(time.Second):
		}
	}
}

var processName = kernel32.NewProc("QueryFullProcessImageNameW")

// folder is where the program of a process is; "" when Windows does not say.
func folder(h syscall.Handle) string {
	var b [1024]uint16
	n := uint32(len(b))
	if ok, _, _ := processName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); ok == 0 {
		return ""
	}
	return filepath.Dir(syscall.UTF16ToString(b[:n]))
}

// follow looks after one game until it closes. unknown = it is not the game we know, and it was left alone.
func (w *watcher) follow(pid uint32) (unknown bool) {
	const access = 0x0008 | 0x0010 | 0x0020 | 0x1000 | syscall.SYNCHRONIZE // change, read and write its memory; ask about it; know when it ends
	h, err := syscall.OpenProcess(access, false, pid)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	open := func() bool {
		s, err := syscall.WaitForSingleObject(h, 0)
		return err == nil && s == syscall.WAIT_TIMEOUT
	}
	m, base := gameMemory(h), uint64(0)
	for i := 0; ; i++ { // a game that has just been started is still loading
		if at, _ := module(pid); at != 0 && knownCount(m, uint64(at)) {
			base = uint64(at)
			break
		}
		if !open() {
			return false
		}
		if i == 150 {
			return true
		}
		if !w.wait(2 * time.Second) {
			return false
		}
	}
	defer func() {
		if open() {
			setScripts(m, base, false)
		}
	}()
	closed := make(chan struct{})
	fed := make(chan struct{})
	go func() {
		defer close(fed)
		padFeed(m, base, setup.HasPadIcons(folder(h)), closed)
	}()
	defer func() { // before the handle goes
		close(closed)
		<-fed
	}()
	for open() {
		if match, known := inMatch(m, base); known && setScripts(m, base, match) && match {
			logx.Log("scripts", "the tutorial and the training scripts stay off in matches")
		}
		if stayPut(m, base) {
			logx.Log("scene", "executions play where they happen on this map")
		}
		if !w.wait(250 * time.Millisecond) {
			break
		}
	}
	return false
}
