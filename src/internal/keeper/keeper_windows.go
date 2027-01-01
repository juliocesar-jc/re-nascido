package keeper

import (
	"encoding/binary"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"renascido/internal/logx"
)

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	pReadMemory    = kernel32.NewProc("ReadProcessMemory")
	pWriteMemory   = kernel32.NewProc("WriteProcessMemory")
	pModule32First = kernel32.NewProc("Module32FirstW")
)

type moduleEntry struct {
	Size, ModuleID, ProcessID, GlblcntUsage, ProccntUsage uint32
	Base                                                  uintptr
	BaseSize                                              uint32
	HModule                                               uintptr
	Module                                                [256]uint16
	ExePath                                               [260]uint16
}

var once sync.Once

// Start keeps watch for as long as the program runs: every game that opens keeps its packs. exe gives the name of
// the game's program (it can change while we run, when the player picks another folder).
func Start(exe func() string) {
	once.Do(func() { go watch(exe) })
}

func watch(exe func() string) {
	done := map[uint32]bool{} // games already seen to, by process
	tries := map[uint32]int{} // and how many times we tried the others
	for ; ; time.Sleep(2 * time.Second) {
		open := pids(exe())
		for pid := range done {
			if !open[pid] {
				delete(done, pid)
			}
		}
		for pid := range tries {
			if !open[pid] {
				delete(tries, pid)
			}
		}
		for pid := range open {
			if done[pid] || tries[pid] >= 15 {
				continue
			}
			tries[pid]++
			msg, ok := keep(pid)
			if ok || tries[pid] == 15 {
				logx.Log("packs", "game %d: %s", pid, msg)
				logx.Log("needle", "game %d: %s", pid, needle(pid))
			}
			done[pid] = ok
		}
	}
}

func pids(exe string) map[uint32]bool {
	r := map[uint32]bool{}
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return r
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		if strings.EqualFold(syscall.UTF16ToString(e.ExeFile[:]), exe) {
			r[e.ProcessID] = true
		}
	}
	return r
}

func module(pid uint32) (base uintptr, size int) {
	snap, err := syscall.CreateToolhelp32Snapshot(0x8|0x10, pid) // its modules; the first is the program itself
	if err != nil {
		return 0, 0
	}
	defer syscall.CloseHandle(snap)
	var me moduleEntry
	me.Size = uint32(unsafe.Sizeof(me))
	if r, _, _ := pModule32First.Call(uintptr(snap), uintptr(unsafe.Pointer(&me))); r == 0 {
		return 0, 0
	}
	return me.Base, int(me.BaseSize)
}

func read(h syscall.Handle, at uintptr, n int) []byte {
	b := make([]byte, n)
	var got uintptr
	r, _, _ := pReadMemory.Call(uintptr(h), at, uintptr(unsafe.Pointer(&b[0])), uintptr(n), uintptr(unsafe.Pointer(&got)))
	if r == 0 || int(got) != n {
		return nil
	}
	return b
}

// keep makes one open game keep its packs. ok is false when it is worth trying again in a moment.
func keep(pid uint32) (msg string, ok bool) {
	const access = 0x0008 | 0x0010 | 0x0020 | 0x1000 // change, read and write its memory; ask about it
	h, err := syscall.OpenProcess(access, false, pid)
	if err != nil {
		return "could not open it: " + err.Error(), false
	}
	defer syscall.CloseHandle(h)
	base, size := module(pid)
	if base == 0 {
		return "not loaded yet", false
	}
	at := base + resetRVA
	fn := read(h, at, len(reset))
	if look(fn) == other { // not where we know it: look in the whole program
		at = 0
		const piece = 4 << 20
		for off := 0; off < size && at == 0; off += piece {
			n := min(piece+len(reset), size-off) // pieces overlap, so the function is whole in one of them
			mem := read(h, base+uintptr(off), n)
			if mem == nil {
				continue
			}
			if i := find(mem); i >= 0 {
				at = base + uintptr(off+i)
			}
		}
		if at == 0 {
			return "this is not the game we know: the packs are left as they are", false
		}
		fn = read(h, at, len(reset))
	}
	switch look(fn) {
	case keeping:
		return "already keeps its packs", true
	case other:
		return "changed while we looked", false
	}
	for _, w := range wipes {
		to := at + uintptr(w)
		var wrote uintptr // Windows itself lets the write through to code and refreshes it, as it does for a debugger
		r, _, e := pWriteMemory.Call(uintptr(h), to, uintptr(unsafe.Pointer(&nop[0])), callLen, uintptr(unsafe.Pointer(&wrote)))
		if r == 0 || wrote != callLen {
			return "could not write to its memory: " + e.Error(), false
		}
	}
	if look(read(h, at, len(reset))) != keeping {
		return "the change did not hold", false
	}
	return "keeps its packs when it goes back to the title", true
}

// needle stops the spark shot of one open game from filling its memory.
func needle(pid uint32) string {
	h, err := syscall.OpenProcess(0x0008|0x0010|0x0020|0x1000, false, pid)
	if err != nil {
		return "could not open it: " + err.Error()
	}
	defer syscall.CloseHandle(h)
	base, _ := module(pid)
	if base == 0 {
		return "not loaded"
	}
	at := base + needleRVA
	switch needleLook(read(h, at, len(needleHead))) {
	case keeping:
		return "the spark shot is already mended"
	case other:
		return "this is not the game we know: the spark shot is left as it is"
	}
	var wrote uintptr
	r, _, e := pWriteMemory.Call(uintptr(h), at+needleAt, uintptr(unsafe.Pointer(&needleAsks[0])), uintptr(len(needleAsks)), uintptr(unsafe.Pointer(&wrote)))
	if r == 0 || int(wrote) != len(needleAsks) {
		return "could not write to its memory: " + e.Error()
	}
	if needleLook(read(h, at, len(needleHead))) != keeping {
		return "the change to the spark shot did not hold"
	}
	return "the spark shot no longer fills its memory"
}

// SkipLogos makes one open game go past its opening logos without showing them. ok is false when it is worth
// trying again in a moment (the game is still loading). It only helps when done before the logos start, a few
// seconds after the game opens; later it is harmless.
func SkipLogos(pid uint32) (msg string, ok bool) {
	const access = 0x0008 | 0x0010 | 0x0020 | 0x1000 // change, read and write its memory; ask about it
	h, err := syscall.OpenProcess(access, false, pid)
	if err != nil {
		return "could not open it: " + err.Error(), false
	}
	defer syscall.CloseHandle(h)
	base, _ := module(pid)
	if base == 0 {
		return "not loaded yet", false
	}
	done := 0
	for _, s := range logoSpots { // look at both before touching either
		mem := read(h, base+s.rva, len(s.code))
		if mem == nil {
			return "not loaded yet", false
		}
		switch logoLook(s, mem) {
		case other:
			return "this is not the game we know: the logos are left as they are", true
		case keeping:
			done++
		}
	}
	if done == len(logoSpots) {
		return "already skips its logos", true
	}
	b := []byte{jump}
	for _, s := range logoSpots {
		to := base + s.rva + uintptr(len(s.code)-2)
		var wrote uintptr
		r, _, e := pWriteMemory.Call(uintptr(h), to, uintptr(unsafe.Pointer(&b[0])), 1, uintptr(unsafe.Pointer(&wrote)))
		if r == 0 || wrote != 1 {
			return "could not write to its memory: " + e.Error(), false
		}
	}
	for _, s := range logoSpots {
		if logoLook(s, read(h, base+s.rva, len(s.code))) != keeping {
			return "the change did not hold", false
		}
	}
	return "skips its opening logos", true
}

// packsRVA is where the game we know keeps its pack manager, and loginAt is the number inside the manager that
// leaves zero when the player goes past the title screen (the game then asks which packs the account has).
const (
	packsRVA = 0x7c53780
	loginAt  = 0x74
)

// PastTitle tells whether the player of an open game has gone past the title screen. known is false when that
// cannot be told: the game is still loading, or it is not the game we know.
func PastTitle(pid uint32) (past, known bool) {
	h, err := syscall.OpenProcess(0x0010|0x1000, false, pid) // read its memory; ask about it
	if err != nil {
		return false, false
	}
	defer syscall.CloseHandle(h)
	base, _ := module(pid)
	if base == 0 || look(read(h, base+resetRVA, len(reset))) == other {
		return false, false
	}
	p := read(h, base+packsRVA, 8)
	if p == nil {
		return false, false
	}
	mgr := uintptr(binary.LittleEndian.Uint64(p))
	if mgr == 0 {
		return false, true // the manager comes with the first logo
	}
	n := read(h, mgr+loginAt, 4)
	if n == nil {
		return false, false
	}
	return binary.LittleEndian.Uint32(n) != 0, true
}
