package signaling

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"renascido/internal/direct"
	"renascido/internal/lobby"
)

// The same two people as in TestTwoPlayers, with the friend coming through a direct link: the game there talks to
// 127.0.0.1 of its own PC, and the server sees an address of this PC that belongs to that friend alone.
func TestTwoPlayersOverDirectLink(t *testing.T) {
	const port, gamePort, me, friend = 15072, 15073, "player-127-0-0-1", "player-127-77-0-2"
	guest := net.ParseIP("127.77.0.2")
	dir, err := Start(t.TempDir(), "127.77.0.1", func(ip net.IP) bool { return ip.Equal(guest) }, port,
		func(string) string { return "127.0.0.1" }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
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
	if len(invite.Addrs) == 0 || len(answer.Addrs) == 0 {
		if c, err := net.Dial("udp4", "192.0.2.1:9"); err != nil {
			t.Skip("this PC is on no network")
		} else {
			c.Close()
		}
		t.Fatal("the codes do not say where this PC is in its own network")
	}
	direct.Serve(host, "127.77.0.1", 1, port, guest.String())
	if _, err := direct.Offer(there, "127.0.0.1", gamePort, gamePort); err != nil {
		t.Fatal(err)
	}
	if err := there.Connect(invite); err != nil {
		t.Fatal(err)
	}
	if err := host.Connect(answer); err != nil {
		t.Fatal(err)
	}
	for _, l := range []*direct.Link{host, there} {
		select {
		case <-l.Connected():
		case <-time.After(5 * time.Second):
			t.Fatal("no link")
		}
	}
	sid := "0123456789abcdef"
	if !dir.Allocate(sid, me, []lobby.Member{{Account: me, Nonce: 11}, {Account: friend, Nonce: 22}}, time.Now().Add(time.Minute)) {
		t.Fatal("not allocated")
	}
	a := join(t, "127.0.0.1", "127.0.0.1", port, dir.Descriptor(sid, me))
	b := join(t, "127.0.0.1", "127.0.0.1", gamePort, dir.Descriptor(sid, friend))
	a.wait(3, 7, 0x10)
	b.wait(3, 7, 0x10)
	send := func(from, to *player, dest uint16, sn, dn uint32, body string) {
		m := binary.BigEndian.AppendUint16([]byte{0, 1}, dest)
		from.w.SendApp(4, 1, 0x10, append(m, bytes16(MakeBlock(sn, dn, []byte(body)))...), 0x42)
		r := &reader{d: to.wait(4, 1, 0x10)}
		r.bytes16()
		r.u16()
		if got := string(BlockBody(r.bytes16())); got != body {
			t.Errorf("got %q, want %q", got, body)
		}
	}
	for range 50 {
		send(a, b, 2, 11, 22, "do dono da sala")
		send(b, a, 1, 22, 11, "do amigo")
	}
	t.Logf("%+v", there.Stats())
}
