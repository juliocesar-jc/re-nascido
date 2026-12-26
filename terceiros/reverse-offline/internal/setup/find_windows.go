package setup

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel       = syscall.NewLazyDLL("kernel32.dll")
	pDrives      = kernel.NewProc("GetLogicalDrives")
	pKindOfDrive = kernel.NewProc("GetDriveTypeW")
)

// Places are where FindExternal should start: the player's folder and every disk of this PC.
func Places() []string {
	var r []string
	if h, err := os.UserHomeDir(); err == nil {
		r = append(r, h)
	}
	have, _, _ := pDrives.Call()
	for i := range 26 {
		root := string('A'+rune(i)) + `:\`
		if have&(1<<i) == 0 {
			continue
		}
		if k, _, _ := pKindOfDrive.Call(uintptr(unsafe.Pointer(u16(root)))); k == 3 { // a disk inside this PC
			r = append(r, root)
		}
	}
	return r
}
