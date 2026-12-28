package httpapi

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"renascido/internal/lobby"
	"renascido/internal/logx"
)

func request(m, u string, b io.Reader) *http.Request {
	r := httptest.NewRequest(m, u, b)
	r.Host = "127.0.0.1:5080"
	return r
}

// The override-file lookup must never leave config/responses (Windows treats "\" as a separator too).
func TestOverrideStaysInside(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "config", "responses", "v1"), 0o755)
	os.WriteFile(filepath.Join(root, "segredo.txt"), []byte("SEGREDO"), 0o644)
	os.WriteFile(filepath.Join(root, "config", "responses", "v1", "ok.json"), []byte("INTERNO"), 0o644)
	s := &Server{Root: root, Lobby: lobby.New(root, 2, 15, 0)}
	get := func(u string) string {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, request("GET", u, nil))
		return w.Body.String()
	}
	for _, u := range []string{"/..%5c..%5csegredo.txt", "/v1%5c..%5c..%5c..%5csegredo.txt", "/../../segredo.txt",
		"/%2e%2e/%2e%2e/segredo.txt", "/..%2f..%2fsegredo.txt"} {
		if strings.Contains(get(u), "SEGREDO") {
			t.Errorf("%s leaked a file outside config/responses", u)
		}
	}
	if get("/v1/ok.json") != "INTERNO" {
		t.Error("override file inside config/responses no longer served")
	}
}

// Nothing the login sends may reach the log.
func TestLoginNotLogged(t *testing.T) {
	root := t.TempDir()
	logs := filepath.Join(root, "logs")
	if err := logx.Open(logs); err != nil {
		t.Fatal(err)
	}
	defer logx.Close()
	s := &Server{Root: root, Lobby: lobby.New(root, 2, 15, 0)}
	r := request("POST", "/v1/steam-steam/sign/RVS-B-WW?t=SEGREDO1", strings.NewReader(`{"ticket":"SEGREDO2"}`))
	r.Header.Set("Authorization", "Bearer SEGREDO3")
	s.ServeHTTP(httptest.NewRecorder(), r)
	r = request("POST", "/v1/matchmaking/ticket", strings.NewReader(`{"rebe_token":"SEGREDO4","ruleset":"standard"}`))
	s.ServeHTTP(httptest.NewRecorder(), r)
	big := request("POST", "/v1/open/x", strings.NewReader(strings.Repeat("x", maxBody+1)))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, big)
	if w.Code != 413 {
		t.Errorf("oversized body answered %d", w.Code)
	}
	b, _ := os.ReadFile(filepath.Join(logs, "requests.log"))
	if !strings.Contains(string(b), "/v1/steam-steam/sign/") || strings.Contains(string(b), "SEGREDO") {
		t.Errorf("log: %s", b)
	}
}

// Only this PC and the invited addresses get in, and only under a name this server has.
func TestAccess(t *testing.T) {
	g := &gate{allow: func(ip net.IP) bool { return ip.String() == "26.1.2.3" }, open: map[string]int{}}
	in := func(ip string) (func(), bool) { return g.enter(&net.TCPAddr{IP: net.ParseIP(ip), Port: 9}) }
	for ip, want := range map[string]bool{"127.0.0.1": true, "26.1.2.3": true, "26.1.2.4": false, "192.168.0.9": false, "8.8.8.8": false} {
		leave, ok := in(ip)
		if ok != want {
			t.Errorf("%s: allowed = %v", ip, ok)
		}
		if ok {
			leave()
			leave()
		}
	}
	for i := 0; i < friendConns; i++ {
		if _, ok := in("26.1.2.3"); !ok {
			t.Fatalf("connection %d refused", i)
		}
	}
	if _, ok := in("26.1.2.3"); ok {
		t.Error("no limit on connections")
	}
	if _, ok := (&gate{open: map[string]int{}}).enter(&net.TCPAddr{IP: net.ParseIP("26.1.2.3")}); ok {
		t.Error("closed server let a stranger in")
	}
	s := &Server{Root: t.TempDir(), Address: "26.9.9.9"}
	for h, want := range map[string]bool{"127.0.0.1:5080": true, "26.9.9.9:5080": true, "evil.example:5080": false, "26.1.2.3": false} {
		r := request("GET", "/", nil)
		r.Host = h
		if s.knownHost(r) != want {
			t.Errorf("host %s: %v", h, !want)
		}
	}
}

// A "/" at the end of the launch option must not break the login.
func TestTrailingSlash(t *testing.T) {
	root := t.TempDir()
	s := &Server{Root: root, Lobby: lobby.New(root, 2, 15, 0)}
	r := request("GET", "/", nil)
	r.URL.Path = "//systems/RVS-B-WW/40000/system.json"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), "\"working_state\":\"alive\"") {
		t.Error(w.Body.String())
	}
}

// Whoever creates a password room waits there for a friend; the game closes it when this time runs out.
func TestRoomWaitsForFriend(t *testing.T) {
	root := t.TempDir()
	s := &Server{Root: root, Lobby: lobby.New(root, 2, 15, 0)}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, request("GET", "/v1/selector/destination", nil))
	if !strings.Contains(w.Body.String(), "\"abandonedTimeout\":900000") {
		t.Error(w.Body.String())
	}
}

// A friend's game must be told to reach the match on the address it used for the server, not on its own PC.
func TestFriendGetsServerAddress(t *testing.T) {
	root := t.TempDir()
	s := &Server{Root: root, Lobby: lobby.New(root, 2, 15, 0), Address: "26.9.9.9"}
	r := request("GET", "/v1/gameSession/invitation", nil)
	r.Host, r.RemoteAddr = "26.9.9.9:5080", "26.1.2.3:4444"
	s.ServeHTTP(httptest.NewRecorder(), r)
	if h := s.Lobby.HostFor(lobby.AccountForIP("26.1.2.3")); h != "26.9.9.9" {
		t.Errorf("friend sent to %s", h)
	}
}

// The whole path of the friends list: a friend's game connects over the network, says goodbye or vanishes, and
// the file the panel reads follows it. 127.0.0.2 stands in for the Radmin address.
func TestPresenceFile(t *testing.T) {
	root := t.TempDir()
	lb := lobby.New(root, 2, 15, 0)
	file := filepath.Join(root, "presence.json")
	lb.PresenceFile = file
	s := &Server{Root: root, Lobby: lb, Address: "127.0.0.2", Allow: func(ip net.IP) bool { return ip.String() == "127.0.0.3" }}
	port, err := s.Listen([]string{"127.0.0.2"}, []int{15080})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close) // the port is a fixed one: a second run of this test needs it back
	enter := func() net.Conn {
		d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP("127.0.0.3")}}
		c, err := d.Dial("tcp4", "127.0.0.2:15080")
		if err != nil {
			t.Fatal(port, err)
		}
		io.WriteString(c, "GET / HTTP/1.1\r\nHost: 127.0.0.2:15080\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: YWJj\r\n\r\n")
		if l, err := bufio.NewReader(c).ReadString('\n'); err != nil || !strings.Contains(l, "101") {
			t.Fatal(l, err)
		}
		msg := `{"command":"session_assign"}`
		c.Write(append([]byte{0x81, 0x80 | byte(len(msg)), 0, 0, 0, 0}, msg...))
		return c
	}
	want := func(state string) {
		t.Helper()
		var b []byte
		for i := 0; i < 40; i++ {
			time.Sleep(50 * time.Millisecond)
			b, _ = os.ReadFile(file)
			var all map[string]lobby.Presence
			json.Unmarshal(b, &all)
			if all[lobby.AccountForIP("127.0.0.3")].State == state {
				return
			}
		}
		t.Fatalf("never %q: %s", state, b)
	}
	c := enter()
	want("menu")
	c.Write([]byte{0x88, 0x80, 0, 0, 0, 0})
	want("left")
	c = enter()
	want("menu")
	c.Close()
	want("left")
}

// The room code appears by itself while a private lobby is open, and goes away with it.
func TestState(t *testing.T) {
	root := t.TempDir()
	s := &Server{Root: root, Lobby: lobby.New(root, 2, 15, 0)}
	ask := func(m, p, body string, h ...string) string {
		r := request(m, p, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:4444"
		for i := 0; i < len(h); i += 2 {
			r.Header.Set(h[i], h[i+1])
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Body.String()
	}
	if got := ask("GET", StatePath, ""); !strings.Contains(got, `"app":"RE-NASCIDO"`) || !strings.Contains(got, `"sala":""`) {
		t.Fatal(got)
	}
	me := lobby.AccountForIP("127.0.0.1")
	var made struct {
		GameSessions []struct{ SessionID, Keyword string }
	}
	json.Unmarshal([]byte(ask("POST", "/v1/gameSession", `{"maxPlayers":6,"member":{"players":[{"accountId":"`+me+`"}]}}`)), &made)
	if len(made.GameSessions) != 1 || len(made.GameSessions[0].Keyword) != 4 {
		t.Fatalf("%+v", made)
	}
	if got := ask("GET", StatePath, ""); !strings.Contains(got, `"sala":"`+lobby.Shown(made.GameSessions[0].Keyword)+`"`) || !strings.Contains(got, `"na_sala":1`) {
		t.Fatal(got)
	}
	id := made.GameSessions[0].SessionID
	ask("PATCH", "/v1/gameSession", `{"joinDisabled":true}`, "X-Be-Session-Id", id) // the match started
	if got := ask("GET", StatePath, ""); !strings.Contains(got, `"sala":""`) {
		t.Fatal(got)
	}
	r := request("GET", StatePath, nil)
	r.Host = "evil.example"
	w := httptest.NewRecorder()
	if s.ServeHTTP(w, r); w.Code != 403 {
		t.Error("answered an unknown host")
	}
}
