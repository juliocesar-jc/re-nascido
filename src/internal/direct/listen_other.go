//go:build !windows

package direct

import (
	"net"
	"net/netip"
)

func listenOn(network string, from netip.Addr) (conn, error) {
	c, err := net.ListenUDP(network, bindTo(from))
	if err != nil {
		return nil, err
	}
	return c, nil
}
