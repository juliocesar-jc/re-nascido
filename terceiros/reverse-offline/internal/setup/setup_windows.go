package setup

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"reverse-offline/internal/win"
)

// Supported: one-click setup exists on this OS.
const Supported = true

func regString(root syscall.Handle, path, name string) string {
	p, _ := syscall.UTF16PtrFromString(path)
	n, _ := syscall.UTF16PtrFromString(name)
	var k syscall.Handle
	if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ, &k) != nil {
		return ""
	}
	defer syscall.RegCloseKey(k)
	var typ, size uint32
	if syscall.RegQueryValueEx(k, n, nil, &typ, nil, &size) != nil || size == 0 {
		return ""
	}
	buf := make([]uint16, size/2+1)
	size = uint32(len(buf) * 2)
	if syscall.RegQueryValueEx(k, n, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// steamAccount is the account signed in to Steam now, 0 when none is.
func steamAccount() uint32 {
	p, _ := syscall.UTF16PtrFromString(`Software\Valve\Steam\ActiveProcess`)
	n, _ := syscall.UTF16PtrFromString("ActiveUser")
	var k syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, p, 0, syscall.KEY_READ, &k) != nil {
		return 0
	}
	defer syscall.RegCloseKey(k)
	var typ, v uint32
	size := uint32(4)
	if syscall.RegQueryValueEx(k, n, nil, &typ, (*byte)(unsafe.Pointer(&v)), &size) != nil || typ != syscall.REG_DWORD {
		return 0
	}
	return v
}

// steamDir is the Steam install folder, "" when Steam is not installed.
func steamDir() string {
	for _, c := range []struct {
		root       syscall.Handle
		path, name string
	}{
		{syscall.HKEY_CURRENT_USER, `Software\Valve\Steam`, "SteamPath"},
		{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"},
		{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\Valve\Steam`, "InstallPath"},
	} {
		if s := regString(c.root, c.path, c.name); s != "" {
			if d := filepath.Clean(filepath.FromSlash(s)); exists(filepath.Join(d, "steam.exe")) {
				return d
			}
		}
	}
	if d := `C:\Program Files (x86)\Steam`; exists(filepath.Join(d, "steam.exe")) {
		return d
	}
	return ""
}

var envRef = regexp.MustCompile(`%([^%]+)%`)

// shellFolder is a per-user shell folder ("Desktop", "Programs" = Start menu), following redirection (OneDrive).
func shellFolder(name, fallback string) string {
	s := regString(syscall.HKEY_CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`, name)
	s = envRef.ReplaceAllStringFunc(s, func(m string) string {
		if v := os.Getenv(strings.Trim(m, "%")); v != "" {
			return v
		}
		return m
	})
	if s == "" || strings.Contains(s, "%") {
		return fallback
	}
	return s
}

type shortcut struct{ label, file string }

func shortcuts() []shortcut {
	home, _ := os.UserHomeDir()
	lnk := ShortcutName + ".lnk"
	return []shortcut{
		{"Desktop", filepath.Join(shellFolder("Desktop", filepath.Join(home, "Desktop")), lnk)},
		{"Start menu", filepath.Join(shellFolder("Programs", filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`)), lnk)},
	}
}

func shortcutFiles() []string {
	var f []string
	for _, s := range shortcuts() {
		f = append(f, s.file)
	}
	return f
}

// createShortcuts makes ShortcutName on the desktop and in the Start menu: this program, with its own icon.
func createShortcuts(exe, icon string) ([]string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := pInit.Call(0, 2); int32(r) < 0 {
		return nil, win.Error(uint32(r))
	}
	defer pUninit.Call()
	var made []string
	for _, s := range shortcuts() {
		if err := os.MkdirAll(filepath.Dir(s.file), 0o755); err != nil {
			return made, err
		}
		if err := writeShortcut(s.file, exe, icon); err != nil {
			return made, fmt.Errorf("%s: %v", s.label, err)
		}
		os.Rename(s.file, s.file) // Windows kept the capitals of the older shortcut, "RE-Nascido"
		made = append(made, s.label)
	}
	return made, nil
}

var (
	pInstance     = ole32.NewProc("CoCreateInstance")
	clsShellLink  = win.GUID{A: 0x00021401, D: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLink  = win.GUID{A: 0x000214F9, D: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistent = win.GUID{A: 0x0000010B, D: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

func writeShortcut(file, exe, icon string) error {
	var link *win.Object
	r, _, _ := pInstance.Call(uintptr(unsafe.Pointer(&clsShellLink)), 0, 1, uintptr(unsafe.Pointer(&iidShellLink)), uintptr(unsafe.Pointer(&link)))
	if err := win.Result(r); err != nil {
		return err
	}
	defer link.Release()
	const setDescription, setFolder, setIcon, setPath, save = 7, 9, 17, 20, 6 // places in IShellLinkW and IPersistFile
	for _, v := range []struct {
		n    int
		text string
	}{{setPath, exe}, {setFolder, filepath.Dir(exe)}, {setDescription, "RE:NASCIDO"}, {setIcon, icon}} {
		t, err := syscall.UTF16PtrFromString(v.text)
		if err != nil {
			return err
		}
		if err := link.Try(v.n, uintptr(unsafe.Pointer(t)), 0); err != nil { // the 0 is the icon's number; the others ignore it
			return err
		}
	}
	disk, err := link.Query(&iidPersistent)
	if err != nil {
		return err
	}
	defer disk.Release()
	t, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	return disk.Try(save, uintptr(unsafe.Pointer(t)), 1)
}

// launchSteam starts Re:Verse through Steam, pointed at a server.
func launchSteam(server string) error {
	steam := steamDir()
	if steam == "" {
		return errors.New("a Steam não foi encontrada neste PC")
	}
	return exec.Command(filepath.Join(steam, "steam.exe"), "-applaunch", AppID, server).Start()
}
