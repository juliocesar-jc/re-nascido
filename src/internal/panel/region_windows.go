package panel

import (
	"syscall"
	"unsafe"
)

// country is the one in the settings of Windows, "" = not chosen.
func country() string {
	k := syscall.NewLazyDLL("kernel32.dll")
	id, info := k.NewProc("GetUserGeoID"), k.NewProc("GetGeoInfoW")
	if id.Find() != nil || info.Find() != nil {
		return ""
	}
	const nation, iso2 = 16, 4
	n, _, _ := id.Call(nation)
	var b [8]uint16
	if c, _, _ := info.Call(n, iso2, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0); c == 0 {
		return ""
	}
	return syscall.UTF16ToString(b[:])
}
