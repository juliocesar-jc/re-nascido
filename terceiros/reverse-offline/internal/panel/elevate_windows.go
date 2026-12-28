package panel

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"reverse-offline/internal/door"
)

// The firewall is read from the registry, with no program started. It is changed by this same program, run as
// administrator after Windows' own permission prompt, through Windows' netsh.

var (
	shellExecute = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	regEnumValue = syscall.NewLazyDLL("advapi32.dll").NewProc("RegEnumValueW")
	pSystemDir   = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")
)

// systemDir is the real Windows system directory, not the caller-controlled SystemRoot environment.
var systemDir = func() string {
	var b [syscall.MAX_PATH]uint16
	n, _, _ := pSystemDir.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if n > 0 && int(n) < len(b) {
		if d := syscall.UTF16ToString(b[:n]); filepath.IsAbs(d) {
			return d
		}
	}
	return `C:\Windows\System32`
}

const (
	fwPrefix = "RE-Nascido: "
	fwKey    = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy`
	fwPolicy = `SOFTWARE\Policies\Microsoft\WindowsFirewall`
)

var (
	fwNames = []string{fwPrefix + "amigos (TCP)", fwPrefix + "amigos (UDP)"}
	fwOld   = []string{fwPrefix + "bloqueia o resto (TCP)", fwPrefix + "bloqueia o resto (UDP)"} // of earlier versions
)

// fwFrom is who the rules let through: local networks and the ranges VPNs use, never the open internet.
const fwFrom = "LocalSubnet,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,100.64.0.0/10,25.0.0.0/8,26.0.0.0/8"

// elevate runs this program as administrator; the person answers Windows' prompt. Every argument is a plain word.
func elevate(exe, args string) error {
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	a, err := syscall.UTF16PtrFromString(args)
	if err != nil {
		return err
	}
	r, _, _ := shellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(a)), 0, 1)
	if r <= 32 {
		return fmt.Errorf("not allowed (%d)", r)
	}
	return nil
}

// allowFirewall lets local networks and VPNs reach this program. The rules stay until the program is removed, so
// Windows asks once; who may use the server is the server's own business.
func allowFirewall(exe string, tcp int) error {
	return elevate(exe, fmt.Sprintf("firewall allow %d", tcp))
}

// clearFirewall takes every rule of ours away.
func clearFirewall(exe string) error { return elevate(exe, "firewall clear") }

func netsh(args ...string) error {
	cmd := exec.Command(filepath.Join(systemDir(), "netsh.exe"), append([]string{"advfirewall", "firewall"}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return cmd.Run()
}

func clearRules() {
	for _, n := range append(fwOld, fwNames...) {
		netsh("delete", "rule", "name="+n) // fails when there is none
	}
}

// FirewallHelper is the administrator side: "clear", or "allow <port>", which adds the rules. It returns the exit code.
func FirewallHelper(args []string) int {
	exe, err := os.Executable()
	if err != nil || len(args) == 0 {
		return 1
	}
	tcp, err := firewallArgs(args)
	if err != nil {
		return 1
	}
	clearRules()
	// The rules Windows makes from its "allow access?" prompt cover every port and origin, or block the program.
	netsh("delete", "rule", "name=all", "dir=in", "program="+exe)
	if tcp == 0 {
		return 0
	}
	for i, x := range [][2]string{{"TCP", fmt.Sprintf("%d,%d", tcp, door.Port)}, {"UDP", fmt.Sprintf("%d,%d", udpPort, door.Port)}} {
		if netsh("add", "rule", "name="+fwNames[i], "dir=in", "action=allow", "profile=any", "program="+exe, "remoteip="+fwFrom,
			"protocol="+x[0], "localport="+x[1]) != nil {
			clearRules()
			return 1
		}
	}
	return 0
}

func openKey(path string) (k syscall.Handle, ok bool) {
	p, _ := syscall.UTF16PtrFromString(path)
	return k, syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, p, 0, syscall.KEY_READ, &k) == nil
}

// rules calls f with the id and the text of every firewall rule; false = they could not be read.
func rules(f func(id, text string)) bool {
	k, ok := openKey(fwKey + `\FirewallRules`)
	if !ok {
		return false
	}
	defer syscall.RegCloseKey(k)
	name, data := make([]uint16, 16384), make([]uint16, 32768)
	for i := 0; ; i++ {
		n, size := uint32(len(name)), uint32(len(data)*2)
		r, _, _ := regEnumValue.Call(uintptr(k), uintptr(i), uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&n)), 0, 0,
			uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)))
		if r == 234 { // longer than any rule of ours
			continue
		}
		if r != 0 {
			return r == 259 // no more
		}
		f(syscall.UTF16ToString(name[:n]), syscall.UTF16ToString(data[:size/2]))
	}
}

// firewallRules counts our rules that exist right now; -1 = unknown.
func firewallRules() int {
	n := 0
	if !rules(func(_, text string) {
		if strings.Contains(text, "|Name="+fwPrefix) {
			n++
		}
	}) {
		return -1
	}
	return n
}

// firewallReady: our rules are there for this program and port, and nothing blocks it.
func firewallReady(exe string, tcp int) bool {
	var all []string
	ok := rules(func(_, text string) { all = append(all, text) })
	return ok && rulesReady(all, exe, tcp) && wideRules(exe) == 0
}

func rulesReady(all []string, exe string, tcp int) bool {
	app := "|app=" + strings.ToLower(exe) + "|"
	found := map[string]bool{}
	for _, text := range all {
		t := strings.ToLower(text)
		if !strings.Contains(t, app) || !strings.Contains(t, "|active=true|") || !strings.Contains(t, "|dir=in|") {
			continue
		}
		if strings.Contains(t, "|ra4=any|") || strings.Contains(t, "|ra4=*|") || strings.Contains(t, "|ra4=0.0.0.0/0|") {
			continue // not a rule restricted to LAN/VPN ranges
		}
		if strings.Contains(t, "|action=block|") {
			return false
		}
		for i, port := range []int{tcp, udpPort} {
			if strings.Contains(text, "|Name="+fwNames[i]+"|") && strings.Contains(t, fmt.Sprintf("|lport=%d|", port)) && strings.Contains(t, fmt.Sprintf("|lport=%d|", door.Port)) {
				found[fwNames[i]] = true
			}
		}
	}
	return len(found) == len(fwNames)
}

// wideRules counts the rules Windows made for exe from its own prompt; -1 = unknown.
func wideRules(exe string) int {
	n := 0
	if !rules(func(id, _ string) {
		if strings.Contains(id, "Query User{") && strings.HasSuffix(strings.ToLower(id), "}"+strings.ToLower(exe)) {
			n++
		}
	}) {
		return -1
	}
	return n
}

// firewallOn: Windows Firewall is on, and closed by default, for every kind of network.
func firewallOn() bool {
	for _, profile := range []string{"DomainProfile", "StandardProfile", "PublicProfile"} {
		value := func(name string, missing uint32) uint32 {
			for _, base := range []string{fwPolicy, fwKey} { // an administrator's policy wins
				if v, ok := dword(base+`\`+profile, name); ok {
					return v
				}
			}
			return missing
		}
		if value("EnableFirewall", 0) != 1 || value("DefaultInboundAction", 1) != 1 {
			return false
		}
	}
	return true
}

func dword(path, name string) (v uint32, ok bool) {
	k, ok := openKey(path)
	if !ok {
		return 0, false
	}
	defer syscall.RegCloseKey(k)
	n, _ := syscall.UTF16PtrFromString(name)
	var typ uint32
	size := uint32(4)
	err := syscall.RegQueryValueEx(k, n, nil, &typ, (*byte)(unsafe.Pointer(&v)), &size)
	return v, err == nil && typ == syscall.REG_DWORD
}
