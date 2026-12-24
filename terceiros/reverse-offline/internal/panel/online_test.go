package panel

import (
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

// What reaches the administrator process is checked again there.
func TestFirewallArgs(t *testing.T) {
	if _, _, _, err := firewallArgs([]string{"26.9.9.9", "5080", "26.1.2.3", "26.1.2.4"}); err != nil {
		t.Error(err)
	}
	for _, bad := range [][]string{{}, {"26.9.9.9", "5080"}, {"0.0.0.0", "5080", "26.1.2.3"}, {"26.9.9.9", "0", "26.1.2.3"},
		{"26.9.9.9", "5080", "any"}, {"26.9.9.9", "5080", "26.9.9.9"}} {
		if _, _, _, err := firewallArgs(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}
