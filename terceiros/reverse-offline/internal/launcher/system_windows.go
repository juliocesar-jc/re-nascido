package launcher

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

var pSystemDir = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")

// systemExe is a program from the real Windows system directory, never from PATH or the SystemRoot environment.
func systemExe(name string) string {
	var b [syscall.MAX_PATH]uint16
	n, _, _ := pSystemDir.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if n > 0 && int(n) < len(b) {
		if d := syscall.UTF16ToString(b[:n]); filepath.IsAbs(d) {
			return filepath.Join(d, name)
		}
	}
	return filepath.Join(`C:\Windows\System32`, name)
}
