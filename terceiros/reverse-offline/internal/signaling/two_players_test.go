package signaling

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"net"
	"sync"
	"testing"
	"time"

	"reverse-offline/internal/lobby"
)

// player is a minimal game client: DTLS-PSK handshake, registration and peer data.
type player struct {
	t    *testing.T
	sock *net.UDPConn
	out  *dtlsConn // used only for its record encoder, with the client's keys
	in   cipher.AEAD
	inIV []byte
	w    *WireSession
}

func (p *player) read() []byte {
	b := make([]byte, 65535)
	p.sock.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err := p.sock.Read(b)
	if err != nil {
		p.t.Fatalf("no answer from the server: %v", err)
	}
	return b[:n]
}

func join(t *testing.T, from, to string, port int, desc map[string]any) *player {
	t.Helper()
	ep := desc["endpoints"].([]any)[0].(map[string]any)
	psk, _ := hex.DecodeString(ep["psk"].(string))
	sock, err := net.DialUDP("udp4", &net.UDPAddr{IP: net.ParseIP(from)}, &net.UDPAddr{IP: net.ParseIP(to), Port: port})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sock.Close() })
	p := &player{t: t, sock: sock, out: &dtlsConn{}}
	crandom := bytes.Repeat([]byte{7}, 32)
	hello := func(cookie []byte, seq int) []byte {
		b := append(append(append([]byte(nil), v12...), crandom...), 0, byte(len(cookie)))
		b = append(append(b, cookie...), 0, 2, 0, suiteGCM, 1, 0)
		return hsMsg(1, seq, b)
	}
	sock.Write(p.out.record(22, hello(nil, 0), 0, v12))
	hvr := p.read()[13+12:]
	ch := hello(hvr[3:3+int(hvr[2])], 1)
	sock.Write(p.out.record(22, ch, 0, v12))
	flight := p.read()
	n := int(binary.BigEndian.Uint16(flight[11:]))
	sh, done := flight[13:13+n], flight[13+n+13:]
	srandom := sh[12+2 : 12+34]
	ckx := hsMsg(16, 2, text(ep["identityHint"].(string)))
	pms := append(bytes16(make([]byte, len(psk))), bytes16(psk)...)
	master := prf(pms, "master secret", append(append([]byte(nil), crandom...), srandom...), 48)
	kb := prf(master, "key expansion", append(append([]byte(nil), srandom...), crandom...), 40)
	cb, _ := aes.NewCipher(kb[:16])
	sb, _ := aes.NewCipher(kb[16:32])
	p.out.sAEAD, _ = cipher.NewGCM(cb)
	p.in, _ = cipher.NewGCM(sb)
	p.out.sIV, p.inIV = kb[32:36], kb[36:40]
	h := sha256.New()
	for _, m := range [][]byte{ch, sh, done, ckx} {
		h.Write(m)
	}
	sock.Write(p.out.record(22, ckx, 0, v12))
	sock.Write(p.out.record(20, []byte{1}, 0, v12))
	sock.Write(p.out.record(22, hsMsg(20, 3, prf(master, "client finished", h.Sum(nil), 12)), 1, v12))
	p.w = newWireSession(nil, nil, func(b []byte) { sock.Write(p.out.record(23, b, 1, v12)) })
	p.w.local, p.w.remote = "aabb", "ccdd"
	p.w.emit([]content{{kind: "ctl", t: 3}}, 0x80, false)
	p.w.emit([]content{{kind: "settings", kv: [][2]uint64{{0, 5000}, {1, 3}, {2, 25}}}}, 0x40, false)
	p.w.emit([]content{{kind: "ctl", t: 0x12, vals: []uint64{1, 1}}}, 0x40, false)
	p.w.emit([]content{{kind: "ctl", t: 0x14, vals: []uint64{1}}}, 0x40, false)
	p.w.SendApp(1, 1, 1, text(desc["secret"].(string)), 0x1c)
	return p
}

// wait returns the body of the next application message of this kind.
func (p *player) wait(fam, op, qual byte) []byte {
	p.t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		d := p.read()
		for len(d) > 13 {
			n := int(binary.BigEndian.Uint16(d[11:]))
			rec := d[13 : 13+n]
			if d[0] == 23 {
				aad := append(append([]byte(nil), d[3:11]...), d[0], d[1], d[2])
				aad = binary.BigEndian.AppendUint16(aad, uint16(n-8-16))
				pt, err := p.in.Open(nil, append(append([]byte(nil), p.inIV...), rec[:8]...), rec[8:], aad)
				if err != nil {
					p.t.Fatal(err)
				}
				_, _, _, _, cs, err := parsePacket(pt)
				if err != nil {
					p.t.Fatal(err)
				}
				for _, c := range cs {
					if c.kind == "frag" {
						apps, _ := parseApps(c.data)
						for _, a := range apps {
							if a.fam == fam && a.op == op && a.qual == qual {
								return a.body
							}
						}
					}
				}
			}
			d = d[13+n:]
		}
	}
	p.t.Fatalf("message %d/%d/%d never came", fam, op, qual)
	return nil
}

// Two people, one on this PC and one on the socket opened for friends: both connect, the match gets ready and
// data reaches the other side in both directions. 127.0.0.2 stands in for the Radmin address.
func TestTwoPlayers(t *testing.T) {
	const port, me, friend = 15070, "player-127-0-0-1", "player-26-1-2-3"
	guest := net.ParseIP("127.0.0.3")
	hosts := map[string]string{me: "127.0.0.1", friend: "127.0.0.2"}
	dir, err := Start(t.TempDir(), "127.0.0.2", func(ip net.IP) bool { return ip.Equal(guest) }, port,
		func(a string) string { return hosts[a] }, nil)
	if err != nil {
		t.Fatal(err)
	}
	sid := "0123456789abcdef"
	if !dir.Allocate(sid, me, []lobby.Member{{Account: me, Nonce: 11}, {Account: friend, Nonce: 22}}, time.Now().Add(time.Minute)) {
		t.Fatal("not allocated")
	}
	address := func(a string) string {
		return dir.Descriptor(sid, a)["endpoints"].([]any)[0].(map[string]any)["server"].(map[string]any)["host"].(string)
	}
	a := join(t, "127.0.0.1", address(me), port, dir.Descriptor(sid, me))
	b := join(t, guest.String(), address(friend), port, dir.Descriptor(sid, friend))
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
	for i := 0; i < 50; i++ {
		send(a, b, 2, 11, 22, "do dono da sala")
		send(b, a, 1, 22, 11, "do amigo")
	}
	// someone not invited gets nothing
	s, _ := net.DialUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.4")}, &net.UDPAddr{IP: net.ParseIP("127.0.0.2"), Port: port})
	defer s.Close()
	s.Write((&dtlsConn{}).record(22, hsMsg(1, 0, append(append(append([]byte(nil), v12...), make([]byte, 32)...), 0, 0, 0, 2, 0, suiteGCM, 1, 0)), 0, v12))
	s.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	if n, err := s.Read(make([]byte, 2000)); err == nil {
		t.Errorf("a stranger got %d bytes", n)
	}
}

type hostSeen map[string]uint32

func (h hostSeen) Warm() {}
func (h hostSeen) Replies(c *BotContext) ([][]byte, string) {
	h[c.PlayerAccount] = c.HostNonce
	return [][]byte{MakeBlock(c.BotNonce, c.PlayerNonce, []byte("oi"))}, "ok"
}

// A bot is told who runs the match, also when it is not the person on this PC.
func TestBotKnowsTheHost(t *testing.T) {
	const port, me, friend = 15071, "player-127-0-0-1", "player-127-0-0-3"
	seen := hostSeen{}
	dir, err := Start(t.TempDir(), "", nil, port, func(string) string { return "127.0.0.1" }, seen)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	sid := "0123456789abcdef"
	if !dir.Allocate(sid, friend, []lobby.Member{{Account: me, Nonce: 11}, {Account: friend, Nonce: 22}, {Account: "bot-1", Nonce: 33}}, time.Now().Add(time.Minute)) {
		t.Fatal("not allocated")
	}
	a := join(t, "127.0.0.1", "127.0.0.1", port, dir.Descriptor(sid, me))
	b := join(t, "127.0.0.3", "127.0.0.1", port, dir.Descriptor(sid, friend))
	a.wait(3, 7, 0x10)
	b.wait(3, 7, 0x10)
	for _, p := range []struct {
		*player
		nonce uint32
	}{{a, 11}, {b, 22}} {
		p.w.SendApp(4, 1, 0x10, append([]byte{0, 1, 0, 3}, bytes16(MakeBlock(p.nonce, 33, []byte("ola")))...), 0x42)
		p.wait(4, 1, 0x10)
	}
	// A bot that comes in later is announced to both, as a person would be.
	if !dir.Replace(sid, friend, []lobby.Member{{Account: me, Nonce: 11}, {Account: friend, Nonce: 22}, {Account: "bot-1", Nonce: 33}, {Account: "bot-2", Nonce: 44}},
		time.Now().Add(time.Minute)) {
		t.Fatal("not replaced")
	}
	for _, p := range []*player{a, b} {
		for !bytes.Contains(p.wait(3, 7, 0x10), []byte("bot-2")) { // the first one may come again
		}
	}
	dir.mu.Lock()
	defer dir.mu.Unlock()
	if seen[me] != 22 || seen[friend] != 22 {
		t.Errorf("the host is %v", seen)
	}
}

// botLeaving is a bot handler that only records who left and replies with nothing.
type botLeaving struct {
	mu   sync.Mutex
	gone []uint32
}

func (b *botLeaving) Warm() {}
func (b *botLeaving) Replies(*BotContext) ([][]byte, string) {
	return nil, "test"
}
func (b *botLeaving) BotGone(n uint32) {
	b.mu.Lock()
	b.gone = append(b.gone, n)
	b.mu.Unlock()
}
func (b *botLeaving) has(n uint32) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, x := range b.gone {
		if x == n {
			return true
		}
	}
	return false
}

// A bot that leaves is dropped from the readiness list right away, the handler is told its slot is free, and a
// person who later takes the seat is announced as a normal peer.
func TestBotLeavingAnnounced(t *testing.T) {
	const port, me, friend = 15073, "player-127-0-0-1", "player-127-0-0-3"
	hb := &botLeaving{}
	dir, err := Start(t.TempDir(), "", nil, port, func(string) string { return "127.0.0.1" }, hb)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	sid, end := "0123456789abcdef", time.Now().Add(time.Minute)
	host := lobby.Member{Account: me, Nonce: 11}
	bot1 := lobby.Member{Account: "bot-1", Nonce: 33}
	bot2 := lobby.Member{Account: "bot-2", Nonce: 44}
	ana := lobby.Member{Account: friend, Nonce: 22}
	if !dir.Allocate(sid, me, []lobby.Member{host, bot1, bot2}, end) {
		t.Fatal("not allocated")
	}
	a := join(t, "127.0.0.1", "127.0.0.1", port, dir.Descriptor(sid, me))
	a.wait(3, 7, 0x10)
	if !dir.Replace(sid, me, []lobby.Member{host, bot1}, end) {
		t.Fatal("the bot did not leave")
	}
	without := false
	for i := 0; i < 12; i++ {
		body := a.wait(3, 7, 0x10)
		if bytes.Contains(body, []byte("bot-1")) && !bytes.Contains(body, []byte("bot-2")) {
			without = true
			break
		}
	}
	if !without {
		t.Fatal("no readiness update without the bot that left")
	}
	if !hb.has(bot2.Nonce) {
		t.Fatal("bot handler was not told its bot left")
	}
	if !dir.Replace(sid, me, []lobby.Member{host, bot1, ana}, end) {
		t.Fatal("the person did not come in")
	}
	b := join(t, "127.0.0.3", "127.0.0.1", port, dir.Descriptor(sid, friend))
	with := false
	for i := 0; i < 16; i++ {
		body := a.wait(3, 7, 0x10)
		if bytes.Contains(body, []byte(friend)) {
			with = true
			break
		}
	}
	if !with {
		t.Fatal("no readiness update with the person who took the seat")
	}
	// the host reaches the person who took the bot's seat
	sendTo := func(from *player, dest byte, sn, dn uint32, body string) {
		from.w.SendApp(4, 1, 0x10, append([]byte{0, 1, 0, dest}, bytes16(MakeBlock(sn, dn, []byte(body)))...), 0x42)
	}
	sendTo(a, 3, 11, 22, "ola")
	r := &reader{d: b.wait(4, 1, 0x10)}
	r.bytes16()
	r.u16()
	if got := string(BlockBody(r.bytes16())); got != "ola" {
		t.Fatalf("person got %q", got)
	}
	dir.Remove(sid)
	if !hb.has(bot1.Nonce) {
		t.Fatal("ending the match did not tell the handler its bot left")
	}
}

// Replace must adopt the fresh deadline it receives: a line-up change revives an allocation whose original
// handshake countdown already ran out.
func TestReplaceRenewsDeadline(t *testing.T) {
	const port, me = 15074, "player-127-0-0-1"
	dir, err := Start(t.TempDir(), "", nil, port, func(string) string { return "127.0.0.1" }, hostSeen{})
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	sid := "0123456789abcdef"
	host, bot := lobby.Member{Account: me, Nonce: 11}, lobby.Member{Account: "bot-1", Nonce: 33}
	if !dir.Allocate(sid, me, []lobby.Member{host, bot}, time.Now().Add(-time.Second)) {
		t.Fatal("not allocated")
	}
	if dir.IsAlive(sid) || dir.Descriptor(sid, me) != nil {
		t.Fatal("an allocation with an expired countdown should not be usable yet")
	}
	if !dir.Replace(sid, me, []lobby.Member{host, bot}, time.Now().Add(time.Minute)) {
		t.Fatal("Replace did not adopt the fresh deadline")
	}
	if !dir.IsAlive(sid) || dir.Descriptor(sid, me) == nil {
		t.Fatal("allocation not alive after Replace renewed the deadline")
	}
}

// What was on its way to a bot that gave its place is not for whoever came in its place, and is no reason to
// disconnect the person who sent it.
func TestLateForWhoLeft(t *testing.T) {
	const port, me, friend = 15072, "player-127-0-0-1", "player-127-0-0-3"
	dir, err := Start(t.TempDir(), "", nil, port, func(string) string { return "127.0.0.1" }, hostSeen{})
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	sid, end := "0123456789abcdef", time.Now().Add(time.Minute)
	host, bot1, bot2, ana := lobby.Member{Account: me, Nonce: 11}, lobby.Member{Account: "bot-1", Nonce: 33}, lobby.Member{Account: "bot-2", Nonce: 44}, lobby.Member{Account: friend, Nonce: 22}
	if !dir.Allocate(sid, me, []lobby.Member{host, bot1, bot2}, end) {
		t.Fatal("not allocated")
	}
	a := join(t, "127.0.0.1", "127.0.0.1", port, dir.Descriptor(sid, me))
	a.wait(3, 7, 0x10)
	send := func(p *player, dest byte, from, to uint32, body string) {
		p.w.SendApp(4, 1, 0x10, append([]byte{0, 1, 0, dest}, bytes16(MakeBlock(from, to, []byte(body)))...), 0x42)
	}
	if !dir.Replace(sid, me, []lobby.Member{host, bot1}, end) {
		t.Fatal("the bot did not leave")
	}
	send(a, 3, 11, 44, "for bot-2, that left")
	if !dir.Replace(sid, me, []lobby.Member{host, bot1, ana}, end) {
		t.Fatal("the person did not come in")
	}
	send(a, 3, 11, 44, "for bot-2, with a person there")
	b := join(t, "127.0.0.3", "127.0.0.1", port, dir.Descriptor(sid, friend))
	b.wait(3, 7, 0x10)
	send(a, 3, 11, 44, "for bot-2, much later")
	send(a, 3, 11, 22, "for ana")
	r := &reader{d: b.wait(4, 1, 0x10)}
	r.bytes16()
	r.u16()
	if got := string(BlockBody(r.bytes16())); got != "for ana" {
		t.Errorf("got %q", got)
	}
}
