package panel

import (
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"renascido/internal/door"
	"renascido/internal/tracker"
)

// The other side: finding who hosts, asking to come in and staying there.

const (
	lookedFor = 4 * time.Second  // the search runs only while the page that shows it is open
	seenFor   = 9 * time.Second  // a server that stopped answering leaves the list
	patience  = 15 * time.Minute // for an answer
)

// Changed by the tests.
var (
	lostAfter = 20 * time.Second
	knockEach = 2 * time.Second
	playing   = tracker.GameRunning
)

// States of guest.state besides the ones of door.Answer. "" = on no one's server.
const lost = "lost" // who hosts stopped answering

type guest struct {
	mu      sync.Mutex
	looking time.Time
	seen    map[string]sighting
	state   string
	host    door.Found
	room    string
	problem string // why the game did not open
	cancel  context.CancelFunc
}

type sighting struct {
	door.Found
	at time.Time
}

// look keeps searching while the player looks at the page. It runs for as long as the program.
func (p *Panel) look() {
	for ; ; time.Sleep(300 * time.Millisecond) {
		p.guest.mu.Lock()
		on := time.Since(p.guest.looking) < lookedFor
		p.guest.mu.Unlock()
		if !on {
			continue
		}
		for _, f := range door.Seek(door.Networks(), door.Port, 1500*time.Millisecond) {
			if p.roster.knowsHost(f.ID) {
				// A UDP card is unauthenticated: only trust a known host's listing after its signed /hello at the
				// address that answered agrees with the address and the card.
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				verified, err := door.Hello(ctx, f.IP, f.Door)
				cancel()
				if err != nil {
					continue
				}
				f = verified
			}
			p.guest.mu.Lock()
			p.guest.seen[f.ID] = sighting{f, time.Now()}
			p.guest.mu.Unlock()
		}
	}
}

// hosts is every server found lately, in the order of their names so the list does not move.
func (p *Panel) hosts() []map[string]any {
	own := p.key().ID()
	p.guest.mu.Lock()
	var all []door.Found
	for id, s := range p.guest.seen {
		if time.Since(s.at) > seenFor {
			delete(p.guest.seen, id)
		} else if id != own {
			all = append(all, s.Found)
		}
	}
	p.guest.mu.Unlock()
	slices.SortFunc(all, func(a, b door.Found) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	r := []map[string]any{}
	for _, f := range all {
		r = append(r, map[string]any{"id": f.ID, "name": p.roster.shown(f.ID, f.Name), "room": f.Room, "players": f.Players, "same": f.Same(), "known": p.roster.knowsHost(f.ID)})
	}
	return r
}

func (p *Panel) joined() map[string]any {
	p.guest.mu.Lock()
	defer p.guest.mu.Unlock()
	return map[string]any{"state": p.guest.state, "id": p.guest.host.ID, "name": p.guest.host.Name, "room": p.guest.room, "problem": p.guest.problem}
}

// knock asks a server found by the search (id), or at an address the player typed, to let this player in, and goes on
// asking until there is an answer. The game opens by itself after a yes.
func (p *Panel) knock(id, address string) error {
	if playing() {
		return errors.New("Feche o jogo antes. Ele abre de novo sozinho, já no servidor de quem hospeda")
	}
	if _, err := p.source().Dir(); err != nil {
		return errors.New(strings.TrimSuffix(err.Error(), "."))
	}
	var f door.Found
	if address != "" {
		ip, port, err := splitAddress(address)
		if err != nil {
			return err
		}
		ctx, done := context.WithTimeout(context.Background(), 6*time.Second)
		defer done()
		if f, err = door.Hello(ctx, ip, port); err != nil {
			return errors.New("Ninguém respondeu nesse endereço. Veja se vocês estão na mesma rede e se o servidor já está aberto")
		}
	} else {
		p.guest.mu.Lock()
		s, ok := p.guest.seen[id]
		p.guest.mu.Unlock()
		if f = s.Found; !ok {
			return errors.New("Esse servidor não está mais na rede")
		}
	}
	switch {
	case f.ID == p.key().ID():
		return errors.New("Esse é o seu próprio servidor")
	case !f.Same():
		return errors.New("Vocês estão com versões diferentes do RE:NASCIDO. Atualizem os dois para jogar juntos")
	}
	p.endHosting()
	p.setOnline("")
	p.stop() // the game will not use the server of this PC
	p.leave()
	p.knockAt(f)
	return nil
}

// knockAt starts to knock at a door.
func (p *Panel) knockAt(f door.Found) {
	ctx, cancel := context.WithCancel(context.Background())
	p.guest.mu.Lock()
	p.guest.state, p.guest.host, p.guest.room, p.guest.problem, p.guest.cancel = door.Waiting, f, "", "", cancel
	p.guest.mu.Unlock()
	go p.stay(ctx, f)
}

// splitAddress reads an IPv4 address with or without the door's port.
func splitAddress(s string) (string, int, error) {
	bad := errors.New("Esse não é um endereço válido")
	host, port := s, door.Port
	if h, n, err := net.SplitHostPort(s); err == nil {
		if port, err = strconv.Atoi(n); err != nil || port < 1 || port > 65535 {
			return "", 0, bad
		}
		host = h
	}
	ip := net.ParseIP(host).To4()
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() || ip[0] == 255 {
		return "", 0, bad
	}
	return ip.String(), port, nil
}

// stay knocks every few seconds: first for an answer, and then to keep the place and know the password of the room.
func (p *Panel) stay(ctx context.Context, f door.Found) {
	began, heard := time.Now(), time.Now()
	name := p.load().PlayerName
	set := func(change func(g *guest)) { // nothing, once the player left
		p.guest.mu.Lock()
		if ctx.Err() == nil {
			change(&p.guest)
		}
		p.guest.mu.Unlock()
	}
	for in := false; ctx.Err() == nil; {
		now, a, err := door.Knock(ctx, f, p.key(), name)
		silent := err != nil && time.Since(heard) > lostAfter
		switch {
		case errors.Is(err, door.ErrRefusedKey) || !in && (silent || time.Since(began) > patience) || silent && !playing():
			set(func(g *guest) { g.state, g.room = lost, "" })
			return
		case silent: // whoever hosts may open the server again, and the game here is still pointed at it
			set(func(g *guest) { g.state, g.room = lost, "" })
		case err != nil:
		case a.State == door.Refused:
			set(func(g *guest) { g.state, g.room = door.Refused, "" })
			return
		case a.State == door.Waiting && in: // taken off the list
			set(func(g *guest) { g.state, g.room = lost, "" })
			return
		default:
			f, heard = now, time.Now()
			set(func(g *guest) { g.state, g.host, g.room = a.State, f, a.Room })
			if a.State == door.Open && !in {
				in = true
				p.roster.addHost(Friend{ID: f.ID, IP: f.IP, Name: f.Name})
				if ctx.Err() == nil {
					p.playThere()
				}
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(knockEach):
		}
	}
}

// playThere opens the game on the server this player was let into.
func (p *Panel) playThere() {
	p.guest.mu.Lock()
	f, open := p.guest.host, p.guest.state == door.Open
	p.guest.problem = ""
	p.guest.mu.Unlock()
	if !open || playing() {
		return
	}
	note := p.ready()
	if err := p.source().LaunchRemote(f.IP, f.Port); err != nil {
		p.guest.mu.Lock()
		p.guest.problem = "O jogo não abriu: " + err.Error()
		p.guest.mu.Unlock()
		return
	}
	if strings.Contains(note, "não foram") {
		p.guest.mu.Lock()
		p.guest.problem = "O jogo está abrindo." + note
		p.guest.mu.Unlock()
	}
	p.follow()
}

// leave leaves the server of somebody else, whichever way this player came in.
func (p *Panel) leave() {
	p.LeaveServer()
	p.unknock()
}

// unknock stops knocking.
func (p *Panel) unknock() {
	p.guest.mu.Lock()
	if p.guest.cancel != nil {
		p.guest.cancel()
	}
	p.guest.state, p.guest.host, p.guest.room, p.guest.problem, p.guest.cancel = "", door.Found{}, "", "", nil
	p.guest.mu.Unlock()
}
