package panel

import (
	"errors"
	"strconv"
)

// needsFirewallClear tells whether removing the program must ask Windows to clear its firewall rules. -1 means the
// rules could not be read, which is treated as possibly present.
func needsFirewallClear(named, wide int) bool { return named != 0 || wide != 0 }

// firewallArgs reads "clear" (port 0) or "allow <TCP port>", trusting nothing: it runs as administrator.
func firewallArgs(args []string) (tcp int, err error) {
	bad := errors.New("bad firewall arguments")
	switch {
	case len(args) == 1 && args[0] == "clear":
		return 0, nil
	case len(args) == 2 && args[0] == "allow":
		if tcp, err = strconv.Atoi(args[1]); err == nil && tcp > 1 && tcp < 65536 {
			return tcp, nil
		}
	}
	return 0, bad
}
