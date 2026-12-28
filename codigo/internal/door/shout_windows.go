package door

import (
	"encoding/binary"
	"net"
	"syscall"
	"time"
	"unsafe"
)

// A socket opened by Go is tied to a port before it sends, and that makes Windows ask "allow access?" on the PC of
// someone who only wants to join. This one just sends and hears the answers, like any program that looks up a name.

var (
	ws2     = syscall.NewLazyDLL("ws2_32.dll")
	pSendTo = ws2.NewProc("sendto")
	pRecv   = ws2.NewProc("recvfrom")
)

type sockaddr struct {
	family uint16
	port   [2]byte
	ip     [4]byte
	zero   [8]byte
}

func shout(to []net.IP, port int, text []byte, wait time.Duration, heard func(net.IP, []byte)) {
	var data syscall.WSAData
	if syscall.WSAStartup(0x202, &data) != nil {
		return
	}
	defer syscall.WSACleanup()
	s, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, syscall.IPPROTO_UDP)
	if err != nil {
		return
	}
	defer syscall.Closesocket(s)
	const receiveTimeout = 0x1006
	syscall.SetsockoptInt(s, syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
	syscall.SetsockoptInt(s, syscall.SOL_SOCKET, receiveTimeout, 100) // milliseconds
	sent := false
	for _, ip := range to {
		a := sockaddr{family: syscall.AF_INET, ip: [4]byte(ip.To4())}
		binary.BigEndian.PutUint16(a.port[:], uint16(port))
		n, _, _ := pSendTo.Call(uintptr(s), uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)), 0, uintptr(unsafe.Pointer(&a)), unsafe.Sizeof(a))
		sent = sent || int32(n) > 0
	}
	if !sent {
		return
	}
	buf := make([]byte, maxText)
	for end := time.Now().Add(wait); time.Now().Before(end); {
		var a sockaddr
		size := int32(unsafe.Sizeof(a))
		n, _, _ := pRecv.Call(uintptr(s), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, uintptr(unsafe.Pointer(&a)), uintptr(unsafe.Pointer(&size)))
		if got := int32(n); got > 0 {
			heard(net.IPv4(a.ip[0], a.ip[1], a.ip[2], a.ip[3]), buf[:got])
		}
	}
}

// descriptions is what Windows calls each adapter's hardware, by interface number.
func descriptions() map[int]string {
	r := map[int]string{}
	size := uint32(16 << 10)
	for try := 0; try < 3; try++ {
		buf := make([]byte, size)
		first := (*syscall.IpAdapterInfo)(unsafe.Pointer(&buf[0]))
		err := syscall.GetAdaptersInfo(first, &size)
		if err == syscall.ERROR_BUFFER_OVERFLOW {
			continue
		} else if err != nil {
			return r
		}
		for a := first; a != nil; a = a.Next {
			d := a.Description[:]
			for i, c := range d {
				if c == 0 {
					d = d[:i]
					break
				}
			}
			r[int(a.Index)] = string(d)
		}
		return r
	}
	return r
}
