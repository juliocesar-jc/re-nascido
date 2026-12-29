package setup

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"renascido/internal/win"
)

const (
	noteKey    = `Software\RE-NASCIDO`
	noteFolder = "PastaDoHost" // where the program is; the name is from the first installer
	removeKey  = `Software\Microsoft\Windows\CurrentVersion\Uninstall\RE-NASCIDO`
)

var (
	advapi      = syscall.NewLazyDLL("advapi32.dll")
	pCreateKey  = advapi.NewProc("RegCreateKeyExW")
	pSetValue   = advapi.NewProc("RegSetValueExW")
	pDropValue  = advapi.NewProc("RegDeleteValueW")
	pDropKey    = advapi.NewProc("RegDeleteKeyW")
	pNotify     = syscall.NewLazyDLL("shell32.dll").NewProc("SHChangeNotify")
	pRunningApp = "RunningAppID"
)

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// regWrite sets values (text or uint32) of a key under HKEY_CURRENT_USER.
func regWrite(path string, values map[string]any) error {
	var k syscall.Handle
	r, _, _ := pCreateKey.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(u16(path))), 0, 0, 0, syscall.KEY_WRITE, 0, uintptr(unsafe.Pointer(&k)), 0)
	if r != 0 {
		return syscall.Errno(r)
	}
	defer syscall.RegCloseKey(k)
	for name, v := range values {
		switch v := v.(type) {
		case string:
			t, err := syscall.UTF16FromString(v)
			if err != nil {
				return err
			}
			r, _, _ = pSetValue.Call(uintptr(k), uintptr(unsafe.Pointer(u16(name))), 0, syscall.REG_SZ, uintptr(unsafe.Pointer(&t[0])), uintptr(len(t)*2))
		case uint32:
			r, _, _ = pSetValue.Call(uintptr(k), uintptr(unsafe.Pointer(u16(name))), 0, syscall.REG_DWORD, uintptr(unsafe.Pointer(&v)), 4)
		}
		if r != 0 {
			return syscall.Errno(r)
		}
	}
	return nil
}

func regDrop(path string, names ...string) {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, u16(path), 0, syscall.KEY_WRITE, &k) != nil {
		return
	}
	defer syscall.RegCloseKey(k)
	for _, n := range names {
		pDropValue.Call(uintptr(k), uintptr(unsafe.Pointer(u16(n))))
	}
}

func regDropKey(path string) {
	pDropKey.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(u16(path))))
}

// ForgetInstaller erases what the old friends' installer wrote; the settings have it now.
func ForgetInstaller() { regDrop(noteKey, "JogoExterno", "HostExterno") }

// ProgramDir is where the program is installed, or will be.
func ProgramDir() string {
	if d := regString(syscall.HKEY_CURRENT_USER, noteKey, noteFolder); d != "" && filepath.IsAbs(d) && Installed(d) {
		return filepath.Clean(d)
	}
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "RE-Nascido")
}

// InstalledVersion is the version in ProgramDir, "" when there is none or it is from before versions were noted.
func InstalledVersion() string {
	if !exists(filepath.Join(ProgramDir(), ProgramFile)) {
		return ""
	}
	return regString(syscall.HKEY_CURRENT_USER, removeKey, "DisplayVersion")
}

// InstalledBuild is when the program in ProgramDir was built (update.Built), "" when that was not noted.
func InstalledBuild() string {
	if !exists(filepath.Join(ProgramDir(), ProgramFile)) {
		return ""
	}
	return regString(syscall.HKEY_CURRENT_USER, removeKey, buildNote)
}

// buildNote is where InstallSelf notes the build, next to the version Windows shows.
const buildNote = "RenascidoBuild"

// InstallSelf copies exe to ProgramDir, waiting a little for the one there to close, and tells Windows about it.
func InstallSelf(exe, version, build string, wait time.Duration) (string, error) {
	dir := ProgramDir()
	dst := filepath.Join(dir, ProgramFile)
	var err error
	for end := time.Now().Add(wait); ; time.Sleep(300 * time.Millisecond) {
		if err = place(exe, dir); err == nil {
			break
		}
		if !errors.Is(err, os.ErrPermission) && !errors.Is(err, syscall.Errno(32)) || time.Now().After(end) {
			return "", err
		}
	}
	if err := regWrite(noteKey, map[string]any{noteFolder: dir}); err != nil {
		return "", err
	}
	size := uint32(0)
	if fi, err := os.Stat(dst); err == nil {
		size = uint32(fi.Size() >> 10)
	}
	if err := regWrite(removeKey, map[string]any{"DisplayName": "RE:NASCIDO", "DisplayVersion": version, "Publisher": "RE:NASCIDO", "DisplayIcon": dst,
		"InstallLocation": dir, "UninstallString": `"` + dst + `" remove`, "URLInfoAbout": "https://github.com/juliocesar-jc/re-nascido",
		"NoModify": uint32(1), "NoRepair": uint32(1), "EstimatedSize": size, buildNote: build}); err != nil {
		return "", err
	}
	dropOldShortcuts(dst)
	if _, err := createShortcuts(dst, dst); err != nil {
		return "", err
	}
	for _, f := range append(shortcutFiles(), dst) { // Explorer may remember the icon of the file that was there, or none
		const updated, path = 0x2000, 5
		pNotify.Call(updated, path, uintptr(unsafe.Pointer(u16(f))), 0)
	}
	return dst, nil
}

// ForgetSelf undoes what InstallSelf did outside the program's folder.
func ForgetSelf(exe string) {
	dropOldShortcuts(exe)
	for _, l := range shortcutFiles() {
		if t, _ := shortcutTarget(l); samePath(t, exe) {
			os.Remove(l)
		}
	}
	regDropKey(removeKey)
	regDropKey(noteKey)
}

// dropOldShortcuts deletes the ones the host's installer made, if they open this program.
func dropOldShortcuts(exe string) {
	for _, l := range shortcutFiles() {
		old := filepath.Join(filepath.Dir(l), "Hospedar RE-Nascido.lnk")
		if t, _ := shortcutTarget(old); t != "" && samePath(t, exe) {
			os.Remove(old)
		}
	}
}

// shortcutTarget is the program a shortcut opens.
func shortcutTarget(file string) (string, error) {
	if !exists(file) {
		return "", os.ErrNotExist
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := pInit.Call(0, 2); int32(r) < 0 {
		return "", win.Error(uint32(r))
	}
	defer pUninit.Call()
	var link *win.Object
	r, _, _ := pInstance.Call(uintptr(unsafe.Pointer(&clsShellLink)), 0, 1, uintptr(unsafe.Pointer(&iidShellLink)), uintptr(unsafe.Pointer(&link)))
	if err := win.Result(r); err != nil {
		return "", err
	}
	defer link.Release()
	disk, err := link.Query(&iidPersistent)
	if err != nil {
		return "", err
	}
	defer disk.Release()
	const load, getPath = 5, 3 // places in IPersistFile and IShellLinkW
	if err := disk.Try(load, uintptr(unsafe.Pointer(u16(file))), 0); err != nil {
		return "", err
	}
	path := make([]uint16, syscall.MAX_PATH)
	if err := link.Try(getPath, uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)), 0, 0); err != nil {
		return "", err
	}
	return syscall.UTF16ToString(path), nil
}

// Open starts a program and does not wait for it.
func Open(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// ---- Steam

func processRunning(name string) bool {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		if strings.EqualFold(syscall.UTF16ToString(e.ExeFile[:]), name) {
			return true
		}
	}
	return false
}

// SteamOpen tells whether Steam is running.
func SteamOpen() bool { return processRunning("steam.exe") }

// CloseSteam is the same as Steam > Exit. It opens Steam again when the returned function is called.
func CloseSteam() (reopen func(), err error) {
	if v := regDword(`Software\Valve\Steam`, pRunningApp); v != 0 {
		return nil, errors.New("Tem um jogo da Steam aberto. Feche o jogo e tente de novo")
	}
	exe := filepath.Join(steamDir(), "steam.exe")
	if err := Open(exe, "-shutdown"); err != nil {
		return nil, fmt.Errorf("A Steam não fechou: %w", err)
	}
	for i := 0; i < 60; i++ {
		time.Sleep(time.Second)
		if !SteamOpen() {
			time.Sleep(2 * time.Second) // it still writes its files
			return func() { Open(exe) }, nil
		}
	}
	return nil, errors.New("A Steam não fechou. Feche pelo menu Steam, Sair, e tente de novo")
}

// SteamName is the name of the account used last on this PC, "" when there is none.
func SteamName() string {
	return regString(syscall.HKEY_CURRENT_USER, `Software\Valve\Steam`, "LastGameNameUsed")
}

func regDword(path, name string) (v uint32) {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, u16(path), 0, syscall.KEY_READ, &k) != nil {
		return 0
	}
	defer syscall.RegCloseKey(k)
	var typ uint32
	size := uint32(4)
	if syscall.RegQueryValueEx(k, u16(name), nil, &typ, (*byte)(unsafe.Pointer(&v)), &size) != nil || typ != syscall.REG_DWORD {
		return 0
	}
	return v
}
