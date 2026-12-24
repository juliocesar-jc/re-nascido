package panel

import (
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// The firewall is read from the registry, with no program started. It is changed by this same program, run as
// administrator after Windows' own permission prompt, through Windows' netsh.

var (
	shellExecute = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	regEnumValue = syscall.NewLazyDLL("advapi32.dll").NewProc("RegEnumValueW")
	tcpTable     = syscall.NewLazyDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")
)

const (
	fwPrefix = "RE-Nascido: "
	fwKey    = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy`
	fwPolicy = `SOFTWARE\Policies\Microsoft\WindowsFirewall`
)

var fwNames = []string{fwPrefix + "bloqueia o resto (TCP)", fwPrefix + "bloqueia o resto (UDP)", fwPrefix + "amigos (UDP)", fwPrefix + "amigos (TCP)"}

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

func openFirewall(exe, own string, tcp int, friends []Friend) error {
	args := fmt.Sprintf("firewall open %s %d", own, tcp)
	for _, f := range friends {
		args += " " + f.IP
	}
	return elevate(exe, args)
}

// clearFirewall removes rules left behind when the PC was switched off during a match.
func clearFirewall(exe string) error { return elevate(exe, "firewall clear") }

func netsh(args ...string) error {
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "netsh.exe"), append([]string{"advfirewall", "firewall"}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return cmd.Run()
}

func clearRules() {
	for _, n := range fwNames {
		netsh("delete", "rule", "name="+n) // fails when there is none
	}
}

// FirewallHelper is the administrator side: "clear", or "open <own> <port> <friend>...", which adds the temporary
// rules, waits while the server is up and takes them away. It returns the exit code.
func FirewallHelper(args []string) int {
	exe, err := os.Executable()
	if err != nil || len(args) == 0 {
		return 1
	}
	clearRules()
	// The rules Windows makes from its "allow access?" prompt cover every port and origin, so ours replace them.
	netsh("delete", "rule", "name=all", "dir=in", "program="+exe)
	if args[0] == "clear" {
		return 0
	}
	own, tcp, friends, err := firewallArgs(args[1:])
	if args[0] != "open" || err != nil {
		return 1
	}
	defer clearRules()
	var ips []string
	for _, f := range friends {
		ips = append(ips, f.IP)
	}
	rest := func(p int) string { return fmt.Sprintf("localport=1-%d,%d-65535", p-1, p+1) }
	add := func(name string, more ...string) error {
		return netsh(append([]string{"add", "rule", "name=" + name, "dir=in", "profile=any", "localip=" + own}, more...)...)
	}
	allow := func(name, proto string, port int) error {
		return add(name, "action=allow", "program="+exe, "remoteip="+strings.Join(ips, ","), "protocol="+proto, fmt.Sprintf("localport=%d", port))
	}
	for _, step := range []func() error{
		func() error { return add(fwNames[0], "action=block", "protocol=TCP", rest(tcp)) },
		func() error { return add(fwNames[1], "action=block", "protocol=UDP", rest(udpPort)) },
		func() error { return allow(fwNames[2], "UDP", udpPort) },
		func() error { return allow(fwNames[3], "TCP", tcp) },
	} {
		if step() != nil {
			return 1
		}
	}
	limit := time.Now().Add(12 * time.Hour)
	for gone, wait := 0, 20; gone < wait && time.Now().Before(limit); {
		time.Sleep(2 * time.Second)
		if listening(own, tcp) {
			gone, wait = 0, 5
		} else {
			gone++
		}
	}
	return 0
}

// listening: some program on this PC has ip:port open.
func listening(ip string, port int) bool {
	size := uint32(64 << 10)
	for try := 0; try < 3; try++ {
		buf := make([]byte, size)
		const ipv4, listeners = 2, 0
		r, _, _ := tcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, ipv4, listeners, 0)
		if r != 0 {
			continue // too small: size now has what it needs
		}
		n := int(binary.LittleEndian.Uint32(buf))
		for i := 0; i < n; i++ { // state, local address, local port, ...: six numbers a row
			row := buf[4+i*24:]
			if net.IP(row[4:8]).String() == ip && int(binary.BigEndian.Uint16(row[8:])) == port {
				return true
			}
		}
		return false
	}
	return false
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

// firewallRules counts our temporary rules that exist right now; -1 = unknown.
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

// firewallReady: our four rules are there, for these friends.
func firewallReady(friends []Friend) bool {
	n, all := 0, ""
	rules(func(_, text string) {
		if strings.Contains(text, "|Name="+fwPrefix) {
			n++
			all += text
		}
	})
	for _, f := range friends {
		if !strings.Contains(all, "RA4="+f.IP) {
			return false
		}
	}
	return n == len(fwNames)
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
