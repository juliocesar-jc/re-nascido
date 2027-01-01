package signaling

import (
	"errors"
	"fmt"
	"net"
	"os"
	"time"
)

// Server is the UDP signaling server. All connection state is touched only by its goroutine.
type Server struct {
	conns  map[string]*dtlsConn
	dir    *Directory
	bots   BotHandler
	allow  func(net.IP) bool // players that are not on this PC; nil = none
	online chan packet       // from the sockets opened for friends
	done   chan struct{}     // closed when run has ended

	ended   func(Ended) // nil = nobody counts the points
	tallies map[*Allocation]*tally
}

type packet struct {
	sock *net.UDPConn
	addr *net.UDPAddr
	data []byte
}

// perFriend is how many UDP associations one friend's address may hold at a time (the game uses one).
const perFriend = 4

// inbox is how many bytes of packets may wait to be read. Windows keeps only 64 KB, and the game sends more than that at
// once to a match full of bots; what does not fit is lost.
const inbox = 4 << 20

// Start binds UDP port on this PC (and on listen, for the addresses allow accepts) and runs the server;
// it returns the Directory for the lobby.
func Start(root, listen string, allow func(net.IP) bool, port int, hostFor func(string) string, bots BotHandler) (*Directory, error) {
	var at []string
	if listen != "" {
		at = []string{listen}
	}
	return Open(Options{Root: root, Listen: at, Allow: allow, Port: port, HostFor: hostFor, Bots: bots})
}

// Options says how to run the server. See Start.
type Options struct {
	Root    string
	Listen  []string // addresses of this PC opened for friends
	Allow   func(net.IP) bool
	Port    int
	HostFor func(string) string
	Bots    BotHandler
	Ended   func(Ended) // hears the result of each match between people that can be trusted. nil = nobody counts
}

// Open is Start with everything it can do.
func Open(o Options) (*Directory, error) {
	root, allow, port, hostFor, bots := o.Root, o.Allow, o.Port, o.HostFor, o.Bots
	if p := os.Getenv("REBE_SIGNALING_PORT"); p != "" {
		fmt.Sscan(p, &port)
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		return nil, err
	}
	if bots == nil {
		bots = mirrorBot{}
	}
	s := &Server{conns: map[string]*dtlsConn{}, dir: newDirectory(root, port, hostFor, bots), bots: bots, allow: allow, done: make(chan struct{}),
		ended: o.Ended, tallies: map[*Allocation]*tally{}}
	conn.SetReadBuffer(inbox)
	socks := []*net.UDPConn{conn}
	if len(o.Listen) > 0 {
		s.online = make(chan packet, 256)
	}
	for _, listen := range o.Listen {
		// a socket of its own, so the port never exists on the PC's other networks
		friends, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(listen), Port: port})
		if err != nil {
			for _, c := range socks {
				c.Close()
			}
			return nil, err
		}
		friends.SetReadBuffer(inbox)
		socks = append(socks, friends)
		go s.readFriends(friends)
		logf("listening on UDP %s:%d (DTLS-PSK, invited players only)", listen, port)
	}
	s.dir.stop = func() {
		for _, c := range socks {
			c.Close()
		}
		<-s.done
	}
	bots.Warm()
	go s.run(conn)
	logf("listening on UDP 127.0.0.1:%d (DTLS-PSK)", port)
	return s.dir, nil
}

// readFriends hands packets from invited addresses to run; anything else is dropped unread.
func (s *Server) readFriends(sock *net.UDPConn) {
	buf := make([]byte, 65535)
	for {
		n, addr, err := sock.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(time.Millisecond)
			continue
		}
		if s.allow == nil || !s.allow(addr.IP) {
			continue
		}
		select {
		case s.online <- packet{sock, addr, append([]byte(nil), buf[:n]...)}:
		default: // flooded: UDP may lose packets, this PC's own game must not wait
		}
	}
}

func (s *Server) drop(a *net.UDPAddr) { delete(s.conns, a.String()) }

// room: a new association fits, overall and for its address.
func (s *Server) room(ip net.IP) bool {
	if ip.Equal(net.IPv4(127, 0, 0, 1)) { // the rest of 127.x are friends on a direct link
		return len(s.conns) < 64
	}
	n := 0
	for _, c := range s.conns {
		if c.addr.IP.Equal(ip) {
			n++
		}
	}
	return n < perFriend
}

func (s *Server) handle(p packet) {
	key := p.addr.String()
	c := s.conns[key]
	if c == nil {
		// A DTLS association starts with a handshake record. Empty datagrams or stray text/datagrams from an
		// allowed address must not take one of its limited slots.
		if len(p.data) < 13 || p.data[0] != 22 || !s.room(p.addr.IP) {
			return
		}
		if !statelessHello(p.sock, p.addr, p.data) {
			return
		}
		c = newDTLS(s, p.sock, p.addr)
		s.conns[key] = c
	}
	if c == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			logf("%s error: %v", p.addr, r)
			c.close(fmt.Sprint(r))
		}
	}()
	c.datagram(p.data)
}

func (s *Server) run(conn *net.UDPConn) {
	defer close(s.done)
	buf := make([]byte, 65535)
	last, counted := time.Now(), time.Now()
	for {
		conn.SetReadDeadline(time.Now().Add(4 * time.Millisecond))
		n, addr, err := conn.ReadFromUDP(buf)
		if err == nil && addr.IP.IsLoopback() {
			s.handle(packet{conn, addr, append([]byte(nil), buf[:n]...)})
		} else if errors.Is(err, net.ErrClosed) {
			return
		} else if err != nil {
			var ne net.Error
			if !(errors.As(err, &ne) && ne.Timeout()) {
				time.Sleep(time.Millisecond)
			}
		}
	friends:
		for i := 0; i < 64; i++ {
			select {
			case p := <-s.online:
				s.handle(p)
			default:
				break friends
			}
		}
		if t := time.Now(); t.Sub(last) >= 4*time.Millisecond {
			last = t
			if t.Sub(counted) >= tallyEach {
				counted = t
				s.count(t)
			}
			for _, c := range s.conns {
				func() {
					defer func() {
						if r := recover(); r != nil {
							logf("tick error %v", r)
							c.close(fmt.Sprint(r))
						}
					}()
					c.tick()
				}()
			}
		}
	}
}
