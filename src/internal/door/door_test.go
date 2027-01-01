package door

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func open(t *testing.T, knock func(id, name string, ip net.IP) Answer) (*Door, Key, int) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	k := NewKey()
	d, err := Start("127.0.0.1", port, Host{Key: k, Card: func() Card { return Card{Name: "Ana", Port: 5080, Room: true, Players: 2} }, Knock: knock})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d, k, port
}

// Someone looks for a server, knocks, waits and is let in; who hosts sees the key and the name, and where they are.
func TestDoor(t *testing.T) {
	answer := Answer{State: Waiting}
	var gotID, gotName, gotIP string
	_, host, port := open(t, func(id, name string, ip net.IP) Answer {
		gotID, gotName, gotIP = id, name, ip.String()
		return answer
	})
	all := []Found{}
	shout([]net.IP{net.IPv4(127, 0, 0, 1)}, port, []byte(`{"app":"RE-NASCIDO","ask":"servers"}`), 400*time.Millisecond, func(ip net.IP, b []byte) {
		if c, ok := readCard(b); ok {
			all = append(all, Found{c, ip.String(), port})
		}
	})
	if len(all) != 1 || all[0].ID != host.ID() || all[0].Name != "Ana" || !all[0].Room || !all[0].Same() {
		t.Fatalf("found %+v", all)
	}
	me := NewKey()
	_, a, err := Knock(context.Background(), all[0], me, " Beto\n ")
	if err != nil || a.State != Waiting || gotID != me.ID() || gotName != "Beto" || gotIP != "127.0.0.1" {
		t.Fatalf("%+v %v; host saw %s %q %s", a, err, gotID, gotName, gotIP)
	}
	answer = Answer{State: Open, Room: "3083E", Players: 2}
	if _, a, err = Knock(context.Background(), all[0], me, "Beto"); err != nil || a.Room != "3083E" {
		t.Fatalf("%+v %v", a, err)
	}
	answer.Room = "3083E\r\nmais"
	if _, a, _ = Knock(context.Background(), all[0], me, "Beto"); a.Room != "" {
		t.Errorf("a strange password was believed: %q", a.Room)
	}
	other := all[0]
	other.ID = NewKey().ID()
	if _, _, err := Knock(context.Background(), other, me, "Beto"); !errors.Is(err, ErrRefusedKey) {
		t.Errorf("someone in the place of who was chosen: %v", err)
	}
}

// Nobody gets in as someone else: not without their key, and not with a signature made for another address or moment.
func TestImpostor(t *testing.T) {
	d, host, port := open(t, func(string, string, net.IP) Answer { t.Error("let through"); return Answer{State: Open} })
	victim, thief := NewKey(), NewKey()
	good := d.challenge(net.IPv4(127, 0, 0, 1), 0)
	for name, k := range map[string]knockBody{
		"another key":     {Proto, victim.ID(), "x", good, thief.sign(knockText(host.ID(), good))},
		"another host":    {Proto, victim.ID(), "x", good, victim.sign(knockText(thief.ID(), good))},
		"another address": {Proto, victim.ID(), "x", d.challenge(net.IPv4(26, 1, 2, 3), 0), victim.sign(knockText(host.ID(), d.challenge(net.IPv4(26, 1, 2, 3), 0)))},
		"long ago":        {Proto, victim.ID(), "x", d.challenge(net.IPv4(127, 0, 0, 1), 3), victim.sign(knockText(host.ID(), d.challenge(net.IPv4(127, 0, 0, 1), 3)))},
		"no signature":    {Proto, victim.ID(), "x", good, nil},
		"no key":          {Proto, "", "x", good, nil},
	} {
		b, _ := json.Marshal(k)
		r, err := http.Post("http://127.0.0.1:"+itoa(port)+"/knock", "application/json", strings.NewReader(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusForbidden {
			t.Errorf("%s: %d", name, r.StatusCode)
		}
	}
	for name, change := range map[string]func(*http.Request){
		"a page":          func(r *http.Request) { r.Header.Set("Origin", "http://example.com") },
		"another name":    func(r *http.Request) { r.Host = "example.com:" + itoa(port) },
		"no port, a name": func(r *http.Request) { r.Host = "localhost" },
	} {
		q, _ := http.NewRequest("GET", "http://127.0.0.1:"+itoa(port)+"/hello?n=0123456789abcdef", nil)
		change(q)
		r, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusForbidden {
			t.Errorf("%s: %d", name, r.StatusCode)
		}
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestKeyIsKept(t *testing.T) {
	f := filepath.Join(t.TempDir(), "config", "chave.txt")
	a, err := LoadKey(f)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := LoadKey(f); a.ID() != b.ID() || !ValidID(a.ID()) {
		t.Error("a new key each time")
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{" Ana  Lu\n": "Ana Lu", "": "Jogador", "\u202eabc": "abc", "abcdefghijklmnopqrst": "abcdefghijklmnop", "José": "José", "\x00\x1b[31m": "[31m"} {
		if got := CleanName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestClassify(t *testing.T) {
	for _, c := range []struct{ name, about, ip, kind string }{
		{"Radmin VPN", "Famatech Radmin VPN Ethernet Adapter", "26.1.2.3", Radmin},
		{"Hamachi", "LogMeIn Hamachi Virtual Ethernet Adapter", "25.1.2.3", VPN},
		{"Tailscale", "Tailscale Tunnel", "100.100.1.2", VPN},
		{"ZeroTier One [abc]", "ZeroTier Virtual Port", "10.147.1.2", VPN},
		{"Wi-Fi", "Intel(R) Wi-Fi 6E AX211 160MHz", "192.168.0.5", LAN},
		{"Ethernet", "Realtek PCIe GbE Family Controller", "10.0.0.5", LAN},
		{"Ethernet 3", "VirtualBox Host-Only Ethernet Adapter", "192.168.56.1", ""},
		{"vEthernet (WSL)", "Hyper-V Virtual Ethernet Adapter", "172.20.0.1", ""},
		{"NordLynx", "NordLynx Tunnel", "10.5.0.2", ""},
		{"ProtonVPN", "WireGuard Tunnel", "10.2.0.2", ""},
		{"Ethernet", "Realtek", "169.254.3.4", ""},
		{"Ethernet", "Realtek", "203.0.113.9", ""},
	} {
		if kind, _ := classify(c.name, c.about, net.ParseIP(c.ip)); kind != c.kind {
			t.Errorf("%s: %q, want %q", c.name, kind, c.kind)
		}
	}
}

func TestPickAndBroadcast(t *testing.T) {
	home := Network{ID: "lan:Wi-Fi", Kind: LAN, IP: "192.168.0.5", mask: net.CIDRMask(24, 32)}
	radmin := Network{ID: "radmin:Radmin VPN", Kind: Radmin, IP: "26.1.2.3", mask: net.CIDRMask(8, 32)}
	if _, ok := Pick([]Network{home}, ""); ok {
		t.Error("the network of the house was used without asking")
	}
	if n, ok := Pick([]Network{home}, home.ID); !ok || n.ID != home.ID {
		t.Error("the choice of the player was ignored")
	}
	if n, _ := Pick([]Network{radmin, home}, "vpn:gone"); n.ID != radmin.ID {
		t.Error("the VPN that is on should be used")
	}
	if home.broadcast().String() != "192.168.0.255" || radmin.broadcast().String() != "26.255.255.255" {
		t.Error(home.broadcast(), radmin.broadcast())
	}
	if (Network{IP: "100.1.1.1", mask: net.CIDRMask(32, 32)}).broadcast() != nil {
		t.Error("a network of one has nobody to ask")
	}
}

// A hidden server does not answer who looks around, and still opens to who has the address.
func TestHidden(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	d, err := Start("127.0.0.1", port, Host{Key: NewKey(), Card: func() Card { return Card{Name: "Ana", Port: 5080} },
		Knock: func(string, string, net.IP) Answer { return Answer{State: Waiting} }, Hidden: func() bool { return true }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	shout([]net.IP{net.IPv4(127, 0, 0, 1)}, port, []byte(`{"app":"RE-NASCIDO","ask":"servers"}`), 300*time.Millisecond, func(net.IP, []byte) { t.Error("it answered") })
	if _, err := Hello(context.Background(), "127.0.0.1", port); err != nil {
		t.Error(err)
	}
}
