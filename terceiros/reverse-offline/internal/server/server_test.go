package server

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Stopping must free both ports and end open connections, so the server can start again in the same program.
func TestStartStop(t *testing.T) {
	t.Setenv("REBE_SIGNALING_PORT", "15079")
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "config"), 0o755)
	for i := 0; i < 3; i++ {
		s, err := Start(Options{Root: root, Ports: []int{15081}, Bots: 1, Players: 2, FillWait: 15})
		if err != nil {
			t.Fatal(i, err)
		}
		if s.sig == nil {
			t.Fatal(i, "signaling port not free")
		}
		if r, err := http.Get("http://127.0.0.1:15081/"); err != nil {
			t.Fatal(i, err)
		} else {
			r.Body.Close()
		}
		c, err := net.Dial("tcp", "127.0.0.1:15081")
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
		s.Stop()
		s.Stop()
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := c.Read(make([]byte, 1)); err == nil {
			t.Error("connection still open")
		} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
			t.Error("connection still open after Stop")
		}
		c.Close()
	}
}
