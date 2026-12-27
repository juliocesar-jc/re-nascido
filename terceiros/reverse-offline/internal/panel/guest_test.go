package panel

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"reverse-offline/internal/door"
)

// Whoever hosts closes the server and opens it again. The friend is let back in while their game is open.
func TestHostComesBack(t *testing.T) {
	oldLost, oldEach, oldPlaying := lostAfter, knockEach, playing
	defer func() { lostAfter, knockEach, playing = oldLost, oldEach, oldPlaying }()
	lostAfter, knockEach = 300*time.Millisecond, 20*time.Millisecond
	var game atomic.Bool
	game.Store(true) // so that nothing is opened here
	playing = game.Load

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	key := door.NewKey()
	host := func() *door.Door {
		d, err := door.Start("127.0.0.1", port, door.Host{Key: key,
			Card:  func() door.Card { return door.Card{Name: "Ana", Port: 5080} },
			Knock: func(string, string, net.IP) door.Answer { return door.Answer{State: door.Open} }})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := host()
	f, err := door.Hello(context.Background(), "127.0.0.1", port)
	if err != nil {
		t.Fatal(err)
	}
	p := &Panel{Root: t.TempDir()}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ended := make(chan bool)
	go func() { p.stay(ctx, f); close(ended) }()
	reach := func(want string) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); p.joined()["state"] != want; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("never %q, still %q", want, p.joined()["state"])
			}
		}
	}
	reach(door.Open)
	d.Close()
	reach(lost)
	d = host()
	reach(door.Open)

	game.Store(false) // without the game there is nothing to go back to
	d.Close()
	reach(lost)
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Error("still knocking")
	}
}
