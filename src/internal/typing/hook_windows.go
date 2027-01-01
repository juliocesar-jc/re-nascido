package typing

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// The shortcut keys are caught with a low-level keyboard hook, as the F8 of the panel is: the game keeps the ones of
// RegisterHotKey. It looks only at the keys being watched and lets all the others go by.

var (
	pSetHook  = user32.NewProc("SetWindowsHookExW")
	pUnhook   = user32.NewProc("UnhookWindowsHookEx")
	pNextHook = user32.NewProc("CallNextHookEx")
)

const vkControl = 0x11

func down(vk uintptr) bool { r, _, _ := pKeyDown.Call(vk); return r&0x8000 != 0 }

// Hook watches the shortcut keys while the game is in front.
type Hook struct {
	Game  atomic.Uintptr  // the window of the game
	Fired func(vk uint32) // called inside the hook: it must only post a message
	keys  atomic.Pointer[map[uint32]bool]
	cut   Shortcut
	h     uintptr
}

// Listen changes the keys that are watched, some of them with Ctrl. It can be called from any thread.
func (k *Hook) Listen(keys ...uint32) {
	m := map[uint32]bool{}
	for _, v := range keys {
		m[v] = true
	}
	k.keys.Store(&m)
}

var hooked atomic.Pointer[Hook]

var hookProc = sync.OnceValue(func() uintptr { return syscall.NewCallback(keyboardProc) })

// Start needs a thread with a message loop that does nothing else: every key of the PC waits for its answer.
func (k *Hook) Start() bool {
	hooked.Store(k)
	const keyboardLL = 13
	k.h, _, _ = pSetHook.Call(keyboardLL, hookProc(), 0, 0)
	return k.h != 0
}

func (k *Hook) Stop() {
	if k.h != 0 {
		pUnhook.Call(k.h)
		k.h, k.cut = 0, Shortcut{} // a key that is down now comes up unseen
	}
}

func keyboardProc(code int32, w, l uintptr) uintptr {
	if k := hooked.Load(); code >= 0 && k != nil {
		var in struct{ vk, scan, flags uint32 } // the beginning of KBDLLHOOKSTRUCT
		pMove.Call(uintptr(unsafe.Pointer(&in)), l, unsafe.Sizeof(in))
		vk, isDown := in.vk, w == wmKeyDown || w == wmSysKeyDown
		k.cut.Watch = nil
		if m := k.keys.Load(); m != nil {
			k.cut.Watch = *m
		}
		with := vk // the shortcut this key is part of
		if (k.cut.Watch[vk|Ctrl] && down(vkControl)) || k.cut.held[vk|Ctrl] {
			with |= Ctrl
		}
		const withAlt = 0x20
		if isDown && in.flags&withAlt != 0 && !k.cut.held[with] { // Alt+Enter is of the game
			with = 0
		}
		if with != 0 && (k.cut.Watch[with] || k.cut.held[with]) {
			front, _, _ := pForeground.Call()
			fire, swallow := k.cut.Key(with, isDown, front != 0 && front == k.Game.Load())
			if fire && k.Fired != nil {
				k.Fired(with)
			}
			if swallow {
				return 1
			}
		}
	}
	r, _, _ := pNextHook.Call(0, uintptr(code), w, l)
	return r
}
