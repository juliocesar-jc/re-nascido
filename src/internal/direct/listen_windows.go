package direct

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"syscall"
)

// listenOn opens a UDP socket. With an address, what it sends leaves by the adapter that has it, even when Windows
// prefers another one: that is how one PC uses two internets at once.
func listenOn(network string, from netip.Addr) (conn, error) {
	var lc net.ListenConfig
	at := bindTo(from)
	if index := adapterOf(from); index != 0 {
		const ipUnicastIf = 31
		lc.Control = func(_, _ string, raw syscall.RawConn) error {
			var err error
			raw.Control(func(fd uintptr) {
				var b [4]byte
				binary.BigEndian.PutUint32(b[:], uint32(index)) // over IPv4, Windows wants it in this order
				err = syscall.SetsockoptInt(syscall.Handle(fd), syscall.IPPROTO_IP, ipUnicastIf, int(int32(binary.LittleEndian.Uint32(b[:]))))
			})
			return err
		}
	}
	c, err := lc.ListenPacket(context.Background(), network, at.String())
	if err != nil {
		return nil, err
	}
	return c.(*net.UDPConn), nil
}

func adapterOf(ip netip.Addr) int {
	if !ip.IsValid() {
		return 0
	}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip.AsSlice()) {
				return i.Index
			}
		}
	}
	return 0
}
