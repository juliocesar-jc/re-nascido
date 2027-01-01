package direct

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"net"
)

// What internal/takeover needs besides what who types a code does.

// SecretMeeting is the place a secret leads to, for launchers that already share one. Unlike a short code it cannot be
// guessed, so it costs nothing to open.
func SecretMeeting(secret []byte) *Meeting {
	k, _ := pbkdf2.Key(sha256.New, string(secret), []byte("RE-NASCIDO secret meeting v1"), 1, 96)
	return meetingFrom(k)
}

// OfferLater is Offer without the ports, which may still belong to the tunnel to who hosted before. Listen takes them.
func OfferLater(l *Link) *Tunnel {
	t := newTunnel(l)
	l.OnGame = t.fromHost
	return t
}

// Listen gives the game on this PC the friend's server at ip, once, for a tunnel of OfferLater.
func (t *Tunnel) Listen(ip string, tcp, udp int) error {
	ln, err := net.Listen("tcp4", net.JoinHostPort(ip, itoa(tcp)))
	if err != nil {
		return err
	}
	game, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(ip), Port: udp})
	if err != nil {
		ln.Close()
		return err
	}
	game.SetReadBuffer(inbox)
	t.mu.Lock()
	over := t.l.rel.ended()
	if !over {
		t.ln, t.game = ln, game
	}
	t.mu.Unlock()
	if over { // close already ran, or will find them
		ln.Close()
		game.Close()
		return net.ErrClosed
	}
	go t.accept()
	go t.fromGame()
	return nil
}
