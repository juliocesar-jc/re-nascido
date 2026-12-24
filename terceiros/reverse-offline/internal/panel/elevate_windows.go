package panel

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var shellExecute = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")

// elevate asks Windows for permission (the person answers the prompt) and runs script as administrator, in a
// normal window and as plain text: the prompt's "show more details" lists exactly what will run.
func elevate(script string) error {
	if strings.Contains(script, `"`) {
		return fmt.Errorf("the script must not contain double quotes")
	}
	verb, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	exe, err := syscall.UTF16PtrFromString(powershellExe())
	if err != nil {
		return err
	}
	args, err := syscall.UTF16PtrFromString(`-NoProfile -Command "` + script + `"`)
	if err != nil {
		return err
	}
	const swShowMinNoActive = 7
	r, _, _ := shellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(exe)), uintptr(unsafe.Pointer(args)), 0, swShowMinNoActive)
	if r <= 32 {
		return fmt.Errorf("not allowed (%d)", r)
	}
	return nil
}
