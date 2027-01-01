package direct

import (
	"crypto/rand"
	"encoding/binary"
	"net"
	"net/netip"
)

// STUN (RFC 8489), only as much as it takes to ask "what is my address?".

// Servers are free, public and run by different people. They see this PC's address and nothing else.
var Servers = []string{"stun.l.google.com:19302", "stun.cloudflare.com:3478", "global.stun.twilio.com:3478", "stun1.l.google.com:3478"}

const stunCookie = 0x2112A442

type stunID [12]byte

func stunAsk() (stunID, []byte) {
	var id stunID
	rand.Read(id[:])
	b := make([]byte, 20)
	binary.BigEndian.PutUint16(b, 0x0001)
	binary.BigEndian.PutUint32(b[4:], stunCookie)
	copy(b[8:], id[:])
	return id, b
}

func isStun(b []byte) bool {
	return len(b) >= 20 && b[0] < 4 && binary.BigEndian.Uint32(b[4:]) == stunCookie
}

// stunAnswer reads the address out of a success response.
func stunAnswer(b []byte) (id stunID, at netip.AddrPort, ok bool) {
	if !isStun(b) || binary.BigEndian.Uint16(b) != 0x0101 {
		return
	}
	copy(id[:], b[8:20])
	end := 20 + int(binary.BigEndian.Uint16(b[2:]))
	if end > len(b) {
		return
	}
	for r := b[20:end]; len(r) >= 4; {
		kind, n := binary.BigEndian.Uint16(r), int(binary.BigEndian.Uint16(r[2:]))
		if 4+n > len(r) {
			return
		}
		v := r[4 : 4+n]
		if kind == 0x0020 && (n == 8 && v[1] == 1 || n == 20 && v[1] == 2) {
			ip := append([]byte(nil), v[4:]...)
			for i := range ip {
				ip[i] ^= b[4+i] // the cookie and then the id
			}
			a, _ := netip.AddrFromSlice(ip)
			return id, netip.AddrPortFrom(a.Unmap(), binary.BigEndian.Uint16(v[2:])^uint16(stunCookie>>16)), true
		}
		r = r[min(len(r), 4+(n+3)&^3):]
	}
	return
}

// ownAddress is this PC's address on the network that leads to the internet. Nothing is sent.
func ownAddress(from netip.Addr) (netip.Addr, bool) {
	if from.IsValid() {
		return from, true
	}
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return netip.Addr{}, false
	}
	defer c.Close()
	a := c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
	return a, a.IsValid() && !a.IsUnspecified()
}
