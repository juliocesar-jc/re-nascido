package direct

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

func bindTo(from netip.Addr) *net.UDPAddr {
	a := &net.UDPAddr{}
	if from.IsValid() {
		a.IP = from.AsSlice()
	}
	return a
}

// Exit is one way from this PC to the internet.
type Exit struct {
	Adapter string
	From    netip.Addr
	Public  netip.Addr
}

// Exits finds every way this PC has to the internet, by asking for its address through each adapter.
func Exits(ctx context.Context, servers []string) []Exit {
	var (
		mu sync.Mutex
		r  []Exit
		wg sync.WaitGroup
	)
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || strings.Contains(strings.ToLower(i.Name), "radmin") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || n.IP.IsLinkLocalUnicast() {
				continue
			}
			from, _ := netip.AddrFromSlice(n.IP.To4())
			wg.Go(func() {
				l, err := New(Options{Host: true, From: from})
				if err != nil {
					return
				}
				defer l.Close()
				c, done := context.WithTimeout(ctx, 6*time.Second)
				defer done()
				if _, nat := l.Find(c, servers); nat.Public.IsValid() {
					mu.Lock()
					r = append(r, Exit{i.Name, from, nat.Public})
					mu.Unlock()
				}
			})
		}
	}
	wg.Wait()
	return r
}
