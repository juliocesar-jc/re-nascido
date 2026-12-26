//go:build !windows

package door

import (
	"net"
	"time"
)

func shout(to []net.IP, port int, text []byte, wait time.Duration, heard func(net.IP, []byte)) {
	c, err := net.ListenUDP("udp4", nil) // Go turns broadcasts on by itself here
	if err != nil {
		return
	}
	defer c.Close()
	for _, ip := range to {
		c.WriteToUDP(text, &net.UDPAddr{IP: ip, Port: port})
	}
	buf := make([]byte, maxText)
	c.SetReadDeadline(time.Now().Add(wait))
	for {
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			return
		}
		heard(from.IP, buf[:n])
	}
}

func descriptions() map[int]string { return nil }
