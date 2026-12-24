package setup

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

// installerExe is the game program chosen in our installer (instalador-amigos/codigo/Mod.cs), "" = Steam.
func installerExe() string {
	return regString(syscall.HKEY_CURRENT_USER, `Software\RE-NASCIDO`, "JogoExterno")
}

var (
	shell32    = syscall.NewLazyDLL("shell32.dll")
	ole32      = syscall.NewLazyDLL("ole32.dll")
	user32     = syscall.NewLazyDLL("user32.dll")
	pBrowse    = shell32.NewProc("SHBrowseForFolderW")
	pPath      = shell32.NewProc("SHGetPathFromIDListW")
	pInit      = ole32.NewProc("CoInitializeEx")
	pUninit    = ole32.NewProc("CoUninitialize")
	pFree      = ole32.NewProc("CoTaskMemFree")
	pWindowPos = user32.NewProc("SetWindowPos")
	pFront     = user32.NewProc("SetForegroundWindow")
)

type browseInfo struct {
	Owner, Root      uintptr
	Display, Title   *uint16
	Flags            uint32
	Callback, LParam uintptr
	Image            int32
}

// The page asking for the folder is in the browser, so the window has to come up in front of it by itself.
var toFront = syscall.NewCallback(func(h uintptr, msg uint32, _, _ uintptr) uintptr {
	const initialized, noMoveNoSize = 1, 0x3
	if msg == initialized {
		pWindowPos.Call(h, ^uintptr(0), 0, 0, 0, 0, noMoveNoSize) // topmost
		pFront.Call(h)
	}
	return 0
})

// PickFolder shows Windows' own folder window. "" = the player closed it without choosing.
func PickFolder(title string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := pInit.Call(0, 2); int32(r) < 0 {
		return "", errors.New("O Windows não deixou abrir a janela de pastas.")
	}
	defer pUninit.Call()
	t, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return "", err
	}
	const onlyFolders, newStyle, noNewFolder = 0x1, 0x40, 0x200
	display := make([]uint16, syscall.MAX_PATH)
	info := browseInfo{Display: &display[0], Title: t, Flags: onlyFolders | newStyle | noNewFolder, Callback: toFront}
	id, _, _ := pBrowse.Call(uintptr(unsafe.Pointer(&info)))
	if id == 0 {
		return "", nil
	}
	defer pFree.Call(id)
	path := make([]uint16, syscall.MAX_PATH)
	if ok, _, _ := pPath.Call(id, uintptr(unsafe.Pointer(&path[0]))); ok == 0 {
		return "", errors.New("Não consegui ler o caminho dessa pasta.")
	}
	return syscall.UTF16ToString(path), nil
}
