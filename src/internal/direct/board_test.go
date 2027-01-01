package direct

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// board is a small DHT on this PC.
type board struct {
	nodes []*boardNode
	lag   atomic.Int64 // how late, in milliseconds, a search is answered
}

type boardNode struct {
	node
	sock  *net.UDPConn
	mu    sync.Mutex
	notes map[nodeID]map[string]any
	liar  bool
}

func newBoard(t *testing.T, n int) *board {
	b := &board{}
	for i := range n {
		s, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		x := &boardNode{sock: s, notes: map[nodeID]map[string]any{}, liar: i%5 == 4}
		rand.Read(x.id[:])
		x.addr = s.LocalAddr().(*net.UDPAddr).AddrPort()
		b.nodes = append(b.nodes, x)
	}
	for _, x := range b.nodes {
		go b.run(x)
	}
	return b
}

func (b *board) client(t *testing.T) *DHT {
	d, err := NewDHT([]string{b.nodes[0].addr.String()})
	if err != nil {
		t.Fatal(err)
	}
	d.anywhere = true
	return d
}

func (b *board) run(x *boardNode) {
	buf := make([]byte, 4096)
	for {
		n, from, err := x.sock.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		m, err := bdecode(buf[:n])
		if err != nil {
			continue
		}
		a := m["a"].(map[string]any)
		r, older := map[string]any{"id": string(x.id[:])}, false
		x.mu.Lock()
		switch m["q"] {
		case "get":
			target := nodeID([]byte(a["target"].(string)))
			near := slices.Clone(b.nodes)
			slices.SortFunc(near, func(a, b *boardNode) int { return nearer(target, a.id, b.id) })
			nodes := ""
			for _, y := range near[:8] {
				ip := y.addr.Addr().As4()
				nodes += string(y.id[:]) + string(ip[:]) + string(binary.BigEndian.AppendUint16(nil, y.addr.Port()))
			}
			r["nodes"], r["token"] = nodes, "tk"
			for k, v := range x.notes[target] {
				r[k] = v
			}
			if x.liar && r["v"] != nil {
				r["v"], r["seq"] = "something else", int64(1)<<60
			}
		case "put":
			k, _ := a["k"].(string)
			salt, _ := a["salt"].(string)
			seq, v := a["seq"].(int64), a["v"].(string)
			at := nodeID(sha1.Sum([]byte(k + salt)))
			if had, ok := x.notes[at]["seq"].(int64); ok && seq < had { // BEP 44
				older = true
			} else if a["token"] == "tk" && ed25519.Verify([]byte(k), salted(salt, seq, v), []byte(a["sig"].(string))) {
				x.notes[at] = map[string]any{"k": k, "seq": seq, "sig": a["sig"], "v": v}
			}
		}
		x.mu.Unlock()
		reply := bencode(nil, map[string]any{"t": m["t"], "y": "r", "r": r})
		if older {
			reply = bencode(nil, map[string]any{"t": m["t"], "y": "e", "e": []any{int64(302), "sequence number less than current"}})
		}
		if lag := b.lag.Load(); lag > 0 && m["q"] == "get" {
			time.AfterFunc(time.Duration(lag)*time.Millisecond, func() { x.sock.WriteToUDPAddrPort(reply, from) })
			continue
		}
		x.sock.WriteToUDPAddrPort(reply, from)
	}
}

func TestMeeting(t *testing.T) {
	t.Parallel()
	b := newBoard(t, 40)
	short := NewShort()
	host, err := OpenMeeting(short)
	if err != nil {
		t.Fatal(err)
	}
	guest, err := OpenMeeting(" " + strings.ToLower(strings.ReplaceAll(short, "-", " ")) + " ")
	if err != nil {
		t.Fatal(err)
	}
	hd, gd := b.client(t), b.client(t)
	defer hd.Close()
	defer gd.Close()
	ctx, done := context.WithTimeout(context.Background(), 20*time.Second)
	defer done()
	if _, ok := guest.Read(ctx, gd, true, false); ok {
		t.Error("a note before anyone left one")
	}
	if err := host.Leave(ctx, hd, true, Card{Code: "RNAX", Name: "Ana"}); err != nil {
		t.Fatal(err)
	}
	if c, ok := guest.Wait(ctx, gd, true); !ok || c.Code != "RNAX" || c.Name != "Ana" {
		t.Fatal(c, ok)
	}
	if err := host.Leave(ctx, hd, true, Card{Code: "RNAY"}); err != nil {
		t.Fatal(err)
	}
	if c, ok := guest.Read(ctx, gd, true, true); !ok || c.Code != "RNAY" {
		t.Error("the newest:", c, ok)
	}
	other, _ := OpenMeeting(NewShort())
	if _, ok := other.Read(ctx, gd, true, false); ok {
		t.Error("another code read the note")
	}
	for _, x := range b.nodes {
		x.mu.Lock()
		for _, n := range x.notes {
			if v := n["v"].(string); strings.Contains(v, "RNA") || strings.Contains(v, "Ana") {
				t.Error("the board can read the note")
			}
		}
		x.mu.Unlock()
	}
	for _, bad := range []string{"", "ABCDE", "ABCDE-FGHJ0", "ABCDE-FGHJKM", "https://x"} {
		if _, err := OpenMeeting(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
}

// The numbers of the example in BEP 44.
func TestSignedNote(t *testing.T) {
	if got := string(signedNote(1, "Hello World!")); got != "3:seqi1e1:v12:Hello World!" {
		t.Error(got)
	}
}

func FuzzPackets(f *testing.F) {
	f.Add([]byte("d1:ad2:id3:abce1:q4:ping1:t1:a1:y1:qe"))
	f.Add([]byte("d1:rd5:nodes26:abcdefghijklmnopqrstuvwxyze1:t4:aaaae"))
	f.Add([]byte("lllllllllllllllllllli-5ee"))
	f.Add([]byte("99999999:a"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if m, err := bdecode(b); err == nil {
			if again, err := bdecode(bencode(nil, m)); err != nil || fmt.Sprint(again) != fmt.Sprint(m) {
				t.Error("changed", m, again)
			}
		}
		stunAnswer(b)
		ReadCode(string(b))
	})
}

func TestOpenPort(t *testing.T) {
	t.Parallel()
	var opened, closed, lose atomic.Bool
	external, owner := atomic.Value{}, atomic.Value{}
	external.Store("20.1.2.3")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /root.xml", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device><deviceList><device><deviceList><device><serviceList><service>
<serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>/ctl</controlURL></service></serviceList></device></deviceList></device></deviceList></device></root>`)
	})
	mux.HandleFunc("POST /ctl", func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 4096)
		n, _ := r.Body.Read(b)
		s, action := string(b[:n]), r.Header.Get("SOAPAction")
		switch {
		case strings.Contains(action, "GetExternal"):
			fmt.Fprintf(w, `<s:Envelope xmlns:s="x"><s:Body><u:R xmlns:u="y"><NewExternalIPAddress>%s</NewExternalIPAddress></u:R></s:Body></s:Envelope>`, external.Load())
		case strings.Contains(action, "#Add"):
			opened.Store(strings.Contains(s, "<NewInternalPort>4321<") && strings.Contains(s, "<NewInternalClient>127.0.0.1<") && strings.Contains(s, "<NewLeaseDuration>7200<"))
			if lose.Load() {
				panic(http.ErrAbortHandler)
			}
		case strings.Contains(action, "#GetSpecific"):
			fmt.Fprintf(w, `<s:Envelope xmlns:s="x"><s:Body><u:R xmlns:u="y"><NewInternalClient>%s</NewInternalClient></u:R></s:Body></s:Envelope>`, owner.Load())
		case strings.Contains(action, "#Delete"):
			closed.Store(strings.Contains(s, "<NewExternalPort>4321<"))
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ssdp, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer ssdp.Close()
	go func() {
		buf := make([]byte, 1000)
		for {
			_, a, err := ssdp.ReadFromUDP(buf)
			if err != nil {
				return
			}
			ssdp.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nLOCATION: http://10.9.9.9/evil.xml\r\n\r\n"), a) // speaks for someone else
			ssdp.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nLocation: "+srv.URL+"/root.xml\r\n\r\n"), a)
		}
	}()
	ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	at := ssdp.LocalAddr().(*net.UDPAddr)
	o, err := openPort(ctx, netip.MustParseAddrPort("127.0.0.1:4321"), at)
	if err != nil {
		t.Fatal(err)
	}
	if o.At != netip.MustParseAddrPort("20.1.2.3:4321") || !opened.Load() {
		t.Error(o.At, opened.Load())
	}
	if o.Close(); !closed.Load() {
		t.Error("the port stayed open")
	}
	// the router opens the port and its answer is lost: the port is given back, unless it is of another PC
	lose.Store(true)
	for ip, back := range map[string]bool{"127.0.0.1": true, "127.0.0.7": false} {
		owner.Store(ip)
		closed.Store(false)
		c, done := context.WithTimeout(context.Background(), time.Second)
		if o, err := openPort(c, netip.MustParseAddrPort("127.0.0.1:4321"), at); err == nil {
			t.Error("no answer, and a port:", o.At)
		}
		done()
		time.Sleep(300 * time.Millisecond)
		if closed.Load() != back {
			t.Error("the port of", ip, "was closed:", closed.Load())
		}
	}
	lose.Store(false)
	external.Store("100.64.3.3") // the provider's own router comes after this one
	short, done2 := context.WithTimeout(context.Background(), time.Second)
	defer done2()
	if o, err := openPort(short, netip.MustParseAddrPort("127.0.0.1:4321"), at); err == nil {
		t.Error("a port that leads nowhere:", o.At)
	}
}
