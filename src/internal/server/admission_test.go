package server

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"renascido/internal/door"
	"renascido/internal/httpapi"
	"renascido/internal/hub"
	"renascido/internal/hub/hubhttp"
	"renascido/internal/lobby"
)

// from is somebody whose packets come from one address.
type from struct {
	t      *testing.T
	ip, to string
}

func (f from) dial() (net.Conn, error) {
	d := net.Dialer{Timeout: 2 * time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(f.ip)}}
	return d.Dial("tcp4", f.to+":15185")
}

func (f from) get(path string) (int, string) {
	c, err := f.dial()
	if err != nil {
		return 0, ""
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: %s:15185\r\nConnection: close\r\n\r\n", path, f.to)
	r, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		return 0, ""
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

// socket opens the notification channel of the game; nil = it was refused.
func (f from) socket() net.Conn {
	c, err := f.dial()
	if err != nil {
		return nil
	}
	c.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(c, "GET / HTTP/1.1\r\nHost: %s:15185\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: AAAA\r\n\r\n", f.to)
	b := make([]byte, 12)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "HTTP/1.1 101" {
		c.Close()
		return nil
	}
	return c
}

// signals tells whether the UDP port answers the first packet of the game.
func (f from) signals() bool {
	c, err := net.DialUDP("udp4", &net.UDPAddr{IP: net.ParseIP(f.ip)}, &net.UDPAddr{IP: net.ParseIP(f.to), Port: 15186})
	if err != nil {
		f.t.Fatal(err)
	}
	defer c.Close()
	body := append([]byte{0xfe, 0xfd}, make([]byte, 32)...)
	body = append(body, 0, 0, 0, 2, 0, 0xa8, 1, 0)
	n := len(body)
	hs := append([]byte{1, 0, 0, byte(n), 0, 0, 0, 0, 0, 0, 0, byte(n)}, body...)
	c.Write(append(binary.BigEndian.AppendUint16([]byte{22, 0xfe, 0xfd, 0, 0, 0, 0, 0, 0, 0, 0}, uint16(len(hs))), hs...))
	c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	_, err = c.Read(make([]byte, 2000))
	return err == nil
}

// The server of friends gives nothing but the hub to who has no seat: not to who waits in line, waits for a yes, does not
// know the password, was sent out, was banned or never spoke. It is so on both addresses, and this PC is not affected.
func TestAdmission(t *testing.T) {
	t.Setenv("REBE_SIGNALING_PORT", "15186")
	const network, direct = "127.66.0.1", "127.77.0.1"
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "config"), 0o755)
	me := door.NewKey()
	var srv *Server
	secret := hub.Secret("certa-certa")
	h, err := hub.New(hub.Config{ID: me.ID(), Me: hub.Profile{Name: "Ana"}, Settings: hub.Settings{Name: "Sala", Public: true, Password: &secret, Confirm: true},
		Who: func(string) (bool, bool) { return true, false }, Out: func(_, addr string) { srv.Drop(addr) }})
	if err != nil {
		t.Fatal(err)
	}
	web, err := hubhttp.Serve(h, me)
	if err != nil {
		t.Fatal(err)
	}
	defer web.Close()
	srv, err = Start(Options{Root: root, Ports: []int{15185}, Players: 2, FillWait: 15, Listen: network, Also: direct,
		Allow: func(ip net.IP) bool { return h.Inside(ip.String()) }, Hub: web, HubPath: hubhttp.Path})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	if srv.sig == nil {
		t.Fatal("no signaling")
	}

	check := func(who string, f from, want bool) {
		t.Helper()
		code, text := f.get(httpapi.StatePath)
		if (code == 200) != want || strings.Contains(text, "sala") != want {
			t.Errorf("%s: state %d %s", who, code, text)
		}
		if code, text := f.get("/systems/x/system.json"); (code == 200) != want || strings.Contains(text, "working_state") != want {
			t.Errorf("%s: login %d %s", who, code, text)
		}
		if c := f.socket(); (c != nil) != want {
			t.Errorf("%s: websocket %v", who, c != nil)
		} else if c != nil {
			c.Close()
		}
		if got := f.signals(); got != want {
			t.Errorf("%s: UDP %v", who, got)
		}
		if code, _ := f.get(hubhttp.Path + "hello?k=" + strings.Repeat("09", 32)); (code == 200) != (f.ip != "127.0.0.1") {
			t.Errorf("%s: hub %d", who, code)
		}
	}
	n := 1
	person := func(to string) (from, *hub.Hub, string) {
		n++
		net := direct
		if to == network {
			net = network
		}
		return from{t, fmt.Sprintf("%s.%d", net[:strings.LastIndex(net, ".")], n), to}, h, door.NewKey().ID()
	}
	enter := func(to, pass string) (from, string, string) {
		f, h, id := person(to)
		key := ""
		if pass != "" {
			key = hub.PasswordKey(pass, me.ID())
		}
		return f, id, h.Join(id, hub.Profile{Name: "P"}, f.ip, key).State
	}

	for _, to := range []string{network, direct} {
		f, _, _ := person(to)
		check("nobody, "+to, f, false)
		if f, _, st := enter(to, ""); st == hub.Password {
			check("without the password, "+to, f, false)
		} else {
			t.Error(st)
		}
		if f, _, st := enter(to, "errada"); st == hub.Password {
			check("with a wrong password, "+to, f, false)
		} else {
			t.Error(st)
		}
		f, id, st := enter(to, "certa-certa")
		if st != hub.In {
			t.Fatal(st)
		}
		check("inside, "+to, f, true)
		c := f.socket()
		h.Do(me.ID(), hub.Act{Do: hub.Kick, ID: id})
		if _, err := io.Copy(io.Discard, c); errors.Is(err, os.ErrDeadlineExceeded) {
			t.Error("the game of who was sent out is still connected")
		}
		check("sent out, "+to, f, false)
		f, id, _ = enter(to, "certa-certa")
		h.Do(me.ID(), hub.Act{Do: hub.BanThem, ID: id, For: hub.Hour})
		check("banned, "+to, f, false)
		f, id, _ = enter(to, "certa-certa")
		h.Do(id, hub.Act{Do: hub.Leave})
		check("left, "+to, f, false)
		f, id, _ = enter(to, "certa-certa")
		c = f.socket()
		srv.lb.Seen(lobby.AccountForIP(f.ip))
		for end := time.Now().Add(3 * time.Second); srv.Presence(lobby.AccountForIP(f.ip)) == "" && time.Now().Before(end); {
			time.Sleep(50 * time.Millisecond)
		}
		there := srv.Presence(lobby.AccountForIP(f.ip))
		h.Do(id, hub.Act{Do: hub.Leave})
		io.Copy(io.Discard, c)
		for end := time.Now().Add(3 * time.Second); srv.Presence(lobby.AccountForIP(f.ip)) != "" && time.Now().Before(end); {
			time.Sleep(50 * time.Millisecond)
		}
		if s := srv.Presence(lobby.AccountForIP(f.ip)); there == "" || s != "" {
			t.Errorf("who gets the address of who left is %q, and they were %q", s, there)
		}
	}
	for range hub.Seats - 1 {
		if _, _, st := enter(direct, "certa-certa"); st != hub.In {
			t.Fatal(st)
		}
	}
	f, _, st := enter(direct, "certa-certa")
	if st != hub.Queue {
		t.Fatal(st)
	}
	check("in line", f, false)
	check("this PC", from{t, "127.0.0.1", "127.0.0.1"}, true)

	// the launcher of somebody without a seat still talks to the hub
	k := door.NewKey()
	c := hubhttp.NewClient(netip.MustParseAddrPort(direct+":15185"), me.ID(), k)
	defer c.Close()
	if a, err := c.Join(context.Background(), hub.Profile{Name: "Q"}, ""); err == nil {
		t.Error("the hub took this PC's own address:", a) // the dialer leaves from 127.0.0.1
	}
}

// Whoever waits for a yes gets nothing either, and a crowd of strangers leaves room for who has a seat.
func TestAdmissionWaiting(t *testing.T) {
	t.Setenv("REBE_SIGNALING_PORT", "15186")
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "config"), 0o755)
	me := door.NewKey()
	h, _ := hub.New(hub.Config{ID: me.ID(), Me: hub.Profile{Name: "Ana"}, Settings: hub.Settings{Name: "Sala", Public: true, Confirm: true}})
	web, _ := hubhttp.Serve(h, me)
	defer web.Close()
	srv, err := Start(Options{Root: root, Ports: []int{15185}, Players: 2, Also: "127.77.0.1",
		Allow: func(ip net.IP) bool { return h.Inside(ip.String()) }, Hub: web, HubPath: hubhttp.Path})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	id := door.NewKey().ID()
	f := from{t, "127.77.0.9", "127.77.0.1"}
	if a := h.Join(id, hub.Profile{Name: "Bia"}, f.ip, ""); a.State != hub.Waiting {
		t.Fatal(a)
	}
	if code, _ := f.get(httpapi.StatePath); code == 200 || f.socket() != nil || f.signals() {
		t.Error("who waits for a yes got in")
	}
	h.Do(me.ID(), hub.Act{Do: hub.Accept, ID: id})
	if code, _ := f.get(httpapi.StatePath); code != 200 || !f.signals() {
		t.Error("accepted, and not in")
	}
	for i := range 100 {
		for range 10 {
			if c, err := (from{t, fmt.Sprintf("127.77.1.%d", i+1), "127.77.0.1"}).dial(); err == nil {
				defer c.Close()
			}
		}
	}
	time.Sleep(100 * time.Millisecond)
	if code, _ := f.get(httpapi.StatePath); code != 200 {
		t.Error("strangers took the place of who is inside:", code)
	}
}
