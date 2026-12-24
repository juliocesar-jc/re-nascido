package panel

import (
	"errors"
	"net"
	"strconv"
)

// firewallArgs reads "<own Radmin IP> <TCP port> <friend IP>...", trusting nothing: it runs as administrator.
func firewallArgs(args []string) (own string, tcp int, friends []Friend, err error) {
	bad := errors.New("bad firewall arguments")
	if len(args) < 3 {
		return "", 0, nil, bad
	}
	ip := net.ParseIP(args[0]).To4()
	tcp, err = strconv.Atoi(args[1])
	if ip == nil || !radminNet.Contains(ip) || err != nil || tcp < 2 || tcp > 65534 {
		return "", 0, nil, bad
	}
	var list []any
	for _, a := range args[2:] {
		list = append(list, map[string]any{"ip": a})
	}
	friends, err = cleanFriends(list, ip.String())
	if err == nil && len(friends) == 0 {
		err = bad
	}
	return ip.String(), tcp, friends, err
}
