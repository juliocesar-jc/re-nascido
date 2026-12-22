package panel

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestCleanFriends(t *testing.T) {
	one := func(ip string) any { return []any{map[string]any{"ip": ip, "name": " Leon "}} }
	f, err := cleanFriends(one(" 26.1.2.3 "), "26.9.9.9")
	if err != nil || len(f) != 1 || f[0] != (Friend{"26.1.2.3", "Leon"}) {
		t.Fatalf("%v %v", f, err)
	}
	for _, ip := range []string{"26.9.9.9", "192.168.0.2", "0.0.0.0", "26.0.0.0/8", "26.255.255.255", "Any", "LocalSubnet",
		"26.1.2.3'); calc; ('", "::1", "26.1.2"} {
		if f, err := cleanFriends(one(ip), "26.9.9.9"); err == nil {
			t.Errorf("%q accepted: %v", ip, f)
		}
	}
	var six []any
	for _, d := range "123456" {
		six = append(six, map[string]any{"ip": "26.1.1." + string(d)})
	}
	if _, err := cleanFriends(six, ""); err == nil {
		t.Error("six friends accepted")
	}
}

// The administrator script must parse, with quotes in names kept as data.
func TestFirewallScript(t *testing.T) {
	s := firewallScript(`C:\Jogos d'água\RE-Nascido.exe`, "Radmin VPN", "26.9.9.9", 5080, []Friend{{"26.1.2.3", "x"}, {"26.1.2.4", "'; calc"}})
	if strings.Contains(s, "calc") || !strings.Contains(s, "@('26.1.2.3','26.1.2.4')") || !strings.Contains(s, "d''água") {
		t.Error(s)
	}
	if out := os.Getenv("FW_SCRIPT_OUT"); out != "" {
		os.WriteFile(out, []byte("\ufeff"+s), 0o644)
	}
	if runtime.GOOS != "windows" {
		return
	}
	if strings.Contains(s, `"`) {
		t.Error("double quote in the script")
	}
	cmd := powershell(`$e=$null; [void][System.Management.Automation.Language.Parser]::ParseInput($env:RO_SCRIPT,[ref]$null,[ref]$e); $e.Count`)
	cmd.Env = append(os.Environ(), "RO_SCRIPT="+s)
	if out, err := cmd.Output(); err != nil || strings.TrimSpace(string(out)) != "0" {
		t.Errorf("does not parse: %s %v", out, err)
	}
}
