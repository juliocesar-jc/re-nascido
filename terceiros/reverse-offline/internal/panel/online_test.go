package panel

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"reverse-offline/internal/door"
)

func opened(t *testing.T) *Panel {
	p := &Panel{Root: t.TempDir()}
	os.MkdirAll(filepath.Join(p.Root, "config"), 0o755)
	p.roster.open(p.r().Friends(), nil)
	p.setOnline("26.9.9.9")
	return p
}

// Someone new waits for the player's answer, once.
func TestKnocked(t *testing.T) {
	p, ip := opened(t), net.IPv4(26, 1, 2, 3)
	ana := door.NewKey().ID()
	if a := p.knocked(ana, "Ana", ip); a.State != door.Waiting || p.isIn(ip) {
		t.Fatal(a)
	}
	p.knocked(ana, "Ana", ip)
	if r := p.requests(); len(r) != 1 || r[0].Name != "Ana" {
		t.Fatal(r)
	}
	if err := p.reply(ana, true); err != nil || !p.isIn(ip) || len(p.requests()) != 0 {
		t.Fatal(err)
	}
	if p.reply(ana, true) == nil {
		t.Error("answered twice")
	}
	p.setOnline("26.9.9.9") // the server closes and opens again
	if p.isIn(ip) {
		t.Error("in before knocking")
	}
	other := net.IPv4(26, 1, 2, 4) // and she has another address
	if a := p.knocked(ana, "Ana B", other); a.State != door.Open || !p.isIn(other) {
		t.Error(a)
	}
	if a := p.knocked(ana, "Ana B", ip); a.State != door.Open || p.isIn(other) {
		t.Error("the address she left is still open", a)
	}
	again := &Panel{Root: p.Root}
	again.roster.open(again.r().Friends(), nil)
	if f := again.roster.friends(); len(f) != 1 || f[0] != (Friend{ana, "26.1.2.3", "Ana B"}) {
		t.Error(f)
	}
	if err := p.forget(ana, "Ana B"); err != nil || p.isIn(ip) {
		t.Error("still in", err)
	}
	if a := p.knocked(ana, "Ana B", ip); a.State != door.Waiting {
		t.Error(a)
	}
}

func TestRefused(t *testing.T) {
	p, ip := opened(t), net.IPv4(26, 1, 2, 3)
	id := door.NewKey().ID()
	p.knocked(id, "X", ip)
	p.reply(id, false)
	if a := p.knocked(id, "X", ip); a.State != door.Refused || len(p.requests()) != 0 || p.isIn(ip) {
		t.Error(a)
	}
	p.friends.refused[id] = time.Now().Add(-refusedFor)
	if a := p.knocked(id, "X", ip); a.State != door.Waiting || len(p.requests()) != 1 {
		t.Error("cannot ask again later", a)
	}
}

// One PC has one request at a time, a crowd cannot fill memory, and nobody gets in while the server is closed.
func TestCrowd(t *testing.T) {
	p := opened(t)
	for range 5 {
		p.knocked(door.NewKey().ID(), "same", net.IPv4(26, 0, 0, 1))
	}
	if n := len(p.requests()); n != 1 {
		t.Error(n)
	}
	for i := range 100 {
		p.knocked(door.NewKey().ID(), "many", net.IPv4(26, 0, 1, byte(i)))
	}
	if n := len(p.requests()); n != maxAsking {
		t.Error(n)
	}
	p.setOnline("")
	id := door.NewKey().ID()
	p.roster.add(Friend{ID: id, IP: "26.0.0.9", Name: "friend"})
	if p.knocked(id, "friend", net.IPv4(26, 0, 0, 9)); p.isIn(net.IPv4(26, 0, 0, 9)) {
		t.Error("in a closed server")
	}
}

// The list of an older version had addresses only: the first knock from one gives it its key.
func TestOldList(t *testing.T) {
	p := &Panel{Root: t.TempDir()}
	os.MkdirAll(filepath.Join(p.Root, "config"), 0o755)
	p.roster.open(p.r().Friends(), []Friend{{IP: "26.1.2.3", Name: "Leon"}})
	p.setOnline("26.9.9.9")
	leon, stranger := door.NewKey().ID(), door.NewKey().ID()
	if a := p.knocked(leon, "Leon", net.IPv4(26, 1, 2, 3)); a.State != door.Open {
		t.Error(a)
	}
	if a := p.knocked(stranger, "Leon", net.IPv4(26, 1, 2, 3)); a.State != door.Waiting {
		t.Error("someone else at the address got in", a)
	}
}

func TestSplitAddress(t *testing.T) {
	for in, want := range map[string]string{"26.1.2.3": "26.1.2.3", "192.168.0.5:6000": "192.168.0.5", "0.0.0.0": "", "224.0.0.1": "", "255.255.255.255": "", "x": "",
		"26.1.2.3:0": "", "26.1.2.3:99999": "", "::1": ""} {
		if ip, _, err := splitAddress(in); ip != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q %v", in, ip, err)
		}
	}
}

// What reaches the administrator process is checked again there.
func TestFirewallArgs(t *testing.T) {
	if p, err := firewallArgs([]string{"allow", "5080"}); err != nil || p != 5080 {
		t.Error(p, err)
	}
	if p, err := firewallArgs([]string{"clear"}); err != nil || p != 0 {
		t.Error(p, err)
	}
	for _, bad := range [][]string{{}, {"allow"}, {"allow", "0"}, {"allow", "70000"}, {"allow", "any"}, {"allow", "5080", "x"}, {"clear", "x"}, {"open"}} {
		if _, err := firewallArgs(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}
