package panel

import (
	"strings"
	"testing"
)

func TestRulesReady(t *testing.T) {
	const exe = `C:\Users\x\RE-Nascido.exe`
	rule := func(name, action, ports string) string {
		return "v2.33|Action=" + action + "|Active=TRUE|Dir=In|" + ports + "RA4=LocalSubnet|App=" + exe + "|Name=" + name + "|"
	}
	tcp, udp := rule(fwNames[0], "Allow", "LPort=5080|LPort=5071|"), rule(fwNames[1], "Allow", "LPort=5070|LPort=5071|")
	for i, c := range []struct {
		all  []string
		want bool
	}{
		{[]string{tcp, udp}, true}, {[]string{tcp}, false}, {nil, false},
		{[]string{tcp, udp, rule("Windows made it", "Block", "")}, false},
		{[]string{rule(fwNames[0], "Allow", "LPort=6000|LPort=5071|"), udp}, false}, // the port changed
		{[]string{strings.Replace(tcp, "TRUE", "FALSE", 1), udp}, false},
		{[]string{strings.Replace(tcp, `\x\`, `\y\`, 1), udp}, false}, // of a copy somewhere else
	} {
		if rulesReady(c.all, exe, 5080) != c.want {
			t.Error(i)
		}
	}
}
