package signaling

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"renascido/internal/direct"
	"renascido/internal/lobby"
)

// A full lobby: whoever hosts and five friends, each through a direct link of their own, everyone sending to everyone at
// the pace of a match. In the middle one of them falls off, and nobody else may notice.
func TestFullLobbyOverDirectLinks(t *testing.T) {
	const port, friends, size, every = 15082, 5, 900, 33 * time.Millisecond
	dir, err := Start(t.TempDir(), "127.77.0.1", func(ip net.IP) bool { return ip.To4()[1] == 77 }, port,
		func(string) string { return "127.0.0.1" }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	members := []lobby.Member{{Account: "player-127-0-0-1", Nonce: 100}}
	var guests []*direct.Link
	for i := range friends {
		as := fmt.Sprintf("127.77.0.%d", i+2)
		members = append(members, lobby.Member{Account: fmt.Sprintf("player-127-77-0-%d", i+2), Nonce: uint32(101 + i)})
		host, err := direct.New(direct.Options{Host: true})
		if err != nil {
			t.Fatal(err)
		}
		defer host.Close()
		there, err := direct.New(direct.Options{})
		if err != nil {
			t.Fatal(err)
		}
		defer there.Close()
		invite, _ := host.Find(context.Background(), nil)
		answer, _ := there.Find(context.Background(), nil)
		direct.Serve(host, "127.77.0.1", 1, port, as)
		if _, err := direct.Offer(there, "127.0.0.1", port+1+i, port+1+i); err != nil {
			t.Fatal(err)
		}
		there.Connect(invite)
		host.Connect(answer)
		guests = append(guests, there)
	}
	for i, l := range guests {
		select {
		case <-l.Connected():
		case <-time.After(5 * time.Second):
			t.Fatal("no link for friend", i)
		}
	}
	sid := "0123456789abcdef"
	if !dir.Allocate(sid, members[0].Account, members, time.Now().Add(time.Minute)) {
		t.Fatal("not allocated")
	}
	all := make([]*player, len(members))
	for i, m := range members {
		p := port
		if i > 0 {
			p += i
		}
		all[i] = join(t, "127.0.0.1", "127.0.0.1", p, dir.Descriptor(sid, m.Account))
	}
	for _, p := range all {
		p.wait(3, 7, 0x10)
	}
	got := make([][]map[byte]bool, len(all)) // by receiver and sender, which rounds arrived
	stop := make(chan struct{})
	var readers, senders sync.WaitGroup
	for i, p := range all {
		got[i] = make([]map[byte]bool, len(all))
		for j := range all {
			got[i][j] = map[byte]bool{}
		}
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				for _, body := range p.taken() {
					got[i][body[0]][body[1]] = true
				}
			}
		}()
	}
	const rounds, falls = 180, 90
	for i, p := range all {
		senders.Add(1)
		go func() {
			defer senders.Done()
			tick := time.NewTicker(every)
			defer tick.Stop()
			for n := range rounds {
				<-tick.C
				if i == friends && n == falls {
					guests[friends-1].Close()
					return
				}
				for j := range all {
					if j == i {
						continue
					}
					body := make([]byte, size)
					body[0], body[1] = byte(i), byte(n)
					m := binary.BigEndian.AppendUint16([]byte{0, 1}, uint16(j+1))
					p.w.SendApp(4, 1, 0x10, append(m, bytes16(MakeBlock(members[i].Nonce, members[j].Nonce, body))...), 0x42)
				}
			}
		}()
	}
	senders.Wait()
	time.Sleep(500 * time.Millisecond)
	close(stop)
	readers.Wait()
	for i := range friends { // the last one fell
		for j := range all {
			want := rounds
			if j == friends {
				want = falls
			}
			if i != j && len(got[i][j]) < want*98/100 {
				t.Errorf("player %d heard %d of %d from player %d", i, len(got[i][j]), want, j)
			}
		}
	}
}

// taken is every message of the match in the next packet, if one comes soon.
func (p *player) taken() (bodies [][]byte) {
	b := make([]byte, 65535)
	p.sock.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	n, err := p.sock.Read(b)
	if err != nil {
		return nil
	}
	for d := b[:n]; len(d) > 13; {
		n := int(binary.BigEndian.Uint16(d[11:]))
		rec := d[13 : 13+n]
		if d[0] == 23 {
			aad := binary.BigEndian.AppendUint16(append(append([]byte(nil), d[3:11]...), d[0], d[1], d[2]), uint16(n-8-16))
			pt, err := p.in.Open(nil, append(append([]byte(nil), p.inIV...), rec[:8]...), rec[8:], aad)
			if err != nil {
				p.t.Error(err)
				return
			}
			_, _, _, _, cs, _ := parsePacket(pt)
			for _, c := range cs {
				if c.kind != "frag" {
					continue
				}
				apps, _ := parseApps(c.data)
				for _, a := range apps {
					if a.fam == 4 && a.op == 1 && a.qual == 0x10 {
						r := &reader{d: a.body}
						r.bytes16()
						r.u16()
						bodies = append(bodies, BlockBody(r.bytes16()))
					}
				}
			}
		}
		d = d[13+n:]
	}
	return
}
