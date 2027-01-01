package keeper

import (
	"encoding/binary"
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"renascido/internal/gamepad"
)

// Our lines run here as they do in the game: with the same distances, in a game with nothing else in it.
func TestPadLines(t *testing.T) {
	k := syscall.NewLazyDLL("kernel32.dll")
	alloc, free := k.NewProc("VirtualAlloc"), k.NewProc("VirtualFree")
	base, _, err := alloc.Call(0, 0x8000000, 0x2000, 1)
	if base == 0 {
		t.Skip(err)
	}
	defer free.Call(base, 0, 0x8000)
	for _, page := range []int{padStateJump, padStateFrom, padCode, padData, padEnding, padTexts} {
		if r, _, err := alloc.Call(base+uintptr(page&^0xfff), 0x1000, 0x1000, 0x40); r == 0 {
			t.Skip(err)
		}
	}
	me, _ := syscall.GetCurrentProcess()
	m, b := gameMemory(me), uint64(base)
	put := func(at int, v []byte) {
		if !m.write(b+uint64(at), v) {
			t.Fatal("cannot write")
		}
	}
	put(padStateJump, padJump(padStateJump, padStateFrom))
	put(padCapsJump, padJump(padCapsJump, padCapsFrom))
	// "Windows" here answers 1167, no controller.
	put(padStateJump+0x40, unhex("b88f040000c3"))
	win := b + padStateJump + 0x40
	var addr [8]byte
	*(*uint64)(unsafe.Pointer(&addr)) = win
	put(padStateFrom, addr[:])
	put(padCapsFrom, addr[:])
	put(padShakeJump, padJump(padShakeJump, padShakeFrom))
	put(padShakeFrom, addr[:])

	face := func(what string, ps bool, text string, ok bool) {
		t.Helper()
		if got, is := padFace(m, b, ps); got != text || is != ok {
			t.Errorf("%s: %q %v", what, got, is)
		}
	}
	// Its code, and after it what makes of it a function: the ending goes from r8 to the answer.
	entry, tail := append(unhex("4889ce"), padXboxEnding...), unhex("4c89c0c3") // mov rsi, rcx; ...; mov rax, r8; ret
	face("a game it does not know", true, "", false)
	put(padEnding-3, append(entry, tail...))
	put(padGate-2, unhex("89c8"+"83f8070f94c0"+"0fb6c0"+"c3")) // mov eax, ecx; ...; movzx eax, al; ret
	asks := func(platform uintptr) uintptr {
		r, _, _ := syscall.SyscallN(base+padGate-2, platform)
		return r & 0xffffffff
	}
	face("its texts are not there yet", true, "", false)
	ending := make([]byte, 0x40)
	copy(ending[0x10:], "\x04\x00\x00\x00_\x00P\x00S\x004\x00")
	texts := make([]byte, padPSText+8)
	*(*uintptr)(unsafe.Pointer(&texts[padPSText])) = uintptr(unsafe.Pointer(&ending[0]))
	*(*uintptr)(unsafe.Pointer(&addr)) = uintptr(unsafe.Pointer(&texts[0]))
	put(padTexts, addr[:])
	manager := make([]byte, 0x90)
	manager[0x88] = 77
	used := func() uintptr {
		r, _, _ := syscall.SyscallN(base+padEnding-3, uintptr(unsafe.Pointer(&manager[0])))
		return r
	}
	face("PlayStation", true, "_PS4", true)
	face("again", true, "_PS4", true)
	if used() != uintptr(unsafe.Pointer(&ending[0])) {
		t.Errorf("the ending of PlayStation is not used")
	}
	if asks(3) != 1 {
		t.Error("a PC puts no ending")
	}
	face("Xbox", false, "", true)
	if used() != 77 || asks(3) != 0 || asks(7) != 1 {
		t.Error("the game does not use its own again")
	}
	runtime.KeepAlive(texts)
	put(padData+padText, make([]byte, 8)) // the lines below go first in a game

	type pad struct {
		n       uint32
		buttons uint16
		lt, rt  uint8
		axes    [4]int16
	}
	state := func(i uintptr) (pad, uintptr) {
		var p pad
		r, _, _ := syscall.SyscallN(base+padStateJump, i, uintptr(unsafe.Pointer(&p)))
		return p, r & 0xffffffff
	}
	if _, r := state(0); r != 1167 {
		t.Fatalf("before: %d", r)
	}
	if !padReady(m, b) || !padReady(m, b) {
		t.Fatal("not put in")
	}
	if _, r := state(0); r != 1167 {
		t.Fatalf("nothing said yet: %d", r)
	}
	want := gamepad.State{Buttons: gamepad.A | gamepad.Y, X: -5, Y: 32767, RX: 77, RY: -32767, LT: 9, RT: 255, PS: 5}
	if !padTell(m, b, 3, want) {
		t.Fatal("not told")
	}
	p, r := state(0)
	if r != 0 || p != (pad{3, want.Buttons, 9, 255, [4]int16{-5, 32767, 77, -32767}}) {
		t.Errorf("%d %+v", r, p)
	}
	if _, r := state(1); r != 1167 {
		t.Errorf("the second controller: %d", r)
	}
	var caps [24]byte
	caps[20] = 0xee
	if r, _, _ := syscall.SyscallN(base+padCapsJump, 0, 1, uintptr(unsafe.Pointer(&caps))); r&0xffffffff != 0 || caps[0] != 1 || caps[1] != 1 || caps[5] != 0xf3 || caps[15] != 0x7f || caps[19] != 0xff || caps[20] != 0xee {
		t.Errorf("%d %x", r, caps)
	}
	if n := padTaken(m, b); n != 1 {
		t.Errorf("read %d times", n)
	}
	shake := [2]uint16{0xC800, 0x1400}
	if r, _, _ := syscall.SyscallN(base+padShakeJump, 0, uintptr(unsafe.Pointer(&shake))); r&0xffffffff != 0 {
		t.Errorf("shaking: %d", r)
	}
	if big, small := padShaking(m, b); big != 0xC8 || small != 0x14 {
		t.Errorf("shaking: %d %d", big, small)
	}
	now := m.read(interruptTime, 8)
	put(padData+padUntil, now) // this program closed a second ago, with buttons held
	if _, r := state(0); r != 1167 {
		t.Errorf("after the time is over: %d", r)
	}
	padTell(m, b, 4, want)
	if _, r := state(0); r != 0 {
		t.Errorf("told again: %d", r)
	}
	padLeave(m, b)
	if _, r := state(0); r != 1167 {
		t.Errorf("after leaving: %d", r)
	}
	put(padCode+4, []byte{1})
	if padReady(m, b) {
		t.Error("it wrote over something it does not know")
	}
}

// padTaken is how many times the game read what we said.
func padTaken(m memory, base uint64) uint32 {
	b := m.read(base+padData+padReads, 4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}
