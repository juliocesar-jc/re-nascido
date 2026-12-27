package panel

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"reverse-offline/internal/door"
	"reverse-offline/internal/lobby"
)

// Playing with friends on a network they share (Radmin VPN, another VPN or the one of the house). The server is closed
// to other PCs unless openOnline ran in this panel: it is never saved, so a restart of the panel or the PC always
// starts closed. What keeps others out, each enough alone:
//
//   - the server only binds this PC's address on the chosen network, and hangs up on whoever was not let in;
//   - being let in takes the player's yes, once, and is tied to that person's key (see internal/door);
//   - Windows Firewall only lets local networks and VPNs reach these ports, and only of this program.

const udpPort = 5070 // of the game's own signaling

const (
	askingFor  = 10 * time.Second // someone who stopped knocking is no longer waiting
	refusedFor = 30 * time.Second // and someone refused is not shown again at once
	maxAsking  = 12
)

// asker is someone who wants to come in and waits for an answer.
type asker struct {
	Friend
	since, last time.Time
}

// friendsDoor is everything about who is in and who wants to be. Panel.mu guards it.
type friendsDoor struct {
	door    *door.Door
	in      map[string]Friend // who was let in since the server opened, by address
	asking  map[string]*asker // by key
	refused map[string]time.Time
}

func (p *Panel) key() door.Key {
	p.keyOnce.Do(func() {
		var err error
		if p.self, err = door.LoadKey(p.r().Key()); err != nil {
			p.self = door.NewKey() // good until the program closes
		}
	})
	return p.self
}

// knocked is asked by the door for each person who wants to come in, every few seconds for as long as they are there.
func (p *Panel) knocked(id, name string, ip net.IP) door.Answer {
	addr := ip.String()
	p.mu.Lock()
	t, no := p.friends.refused[id]
	p.mu.Unlock()
	if no && time.Since(t) < refusedFor {
		return door.Answer{State: door.Refused}
	}
	access, known := p.roster.greet(id, name, addr)
	if known && access == accessBlock {
		return door.Answer{State: door.Refused}
	}
	if known && access == accessFree || p.accepted(id) {
		p.letIn(Friend{ID: id, IP: addr, Name: name})
		room := p.room()
		return door.Answer{State: door.Open, Room: room.Code, Players: room.Players}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	delete(p.friends.refused, id)
	for k, a := range p.friends.asking {
		if now.Sub(a.last) > askingFor || k != id && a.IP == addr { // one request for each PC
			delete(p.friends.asking, k)
		}
	}
	a := p.friends.asking[id]
	if a == nil && p.online != "" && len(p.friends.asking) < maxAsking {
		a = &asker{since: now}
		p.friends.asking[id] = a
	}
	if a != nil {
		a.Friend, a.last = Friend{ID: id, IP: addr, Name: name}, now
	}
	return door.Answer{State: door.Waiting}
}

// letIn opens the game server to someone's address.
func (p *Panel) letIn(f Friend) {
	p.mu.Lock()
	was, known := p.friends.in[f.IP]
	if p.online == "" || known && was == f {
		p.mu.Unlock()
		return
	}
	left := ""
	for ip, x := range p.friends.in {
		if x.ID == f.ID && ip != f.IP { // they are somewhere else now
			delete(p.friends.in, ip)
			left = ip
		}
	}
	p.friends.in[f.IP] = f
	n, srv := len(p.friends.in), p.srv
	p.mu.Unlock()
	p.writePlayers(p.load())
	if srv != nil {
		srv.Guests(n)
		if left != "" {
			srv.Drop(left)
		}
	}
}

func (p *Panel) isIn(ip net.IP) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.friends.in[ip.String()]
	return ok
}

// accepted tells whether someone was let in since the server opened.
func (p *Panel) accepted(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, f := range p.friends.in {
		if f.ID == id {
			return true
		}
	}
	return false
}

// requests is who waits for an answer, the first to ask first.
func (p *Panel) requests() []asker {
	p.mu.Lock()
	defer p.mu.Unlock()
	var r []asker
	for _, a := range p.friends.asking {
		if time.Since(a.last) <= askingFor {
			r = append(r, *a)
		}
	}
	slices.SortFunc(r, func(a, b asker) int {
		if c := a.since.Compare(b.since); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return r
}

// reply answers a request.
func (p *Panel) reply(id string, yes bool) error {
	p.mu.Lock()
	a := p.friends.asking[id]
	delete(p.friends.asking, id)
	if a != nil && !yes {
		p.friends.refused[id] = time.Now()
	}
	p.mu.Unlock()
	if a == nil {
		return errors.New("Essa pessoa não está mais esperando")
	}
	if yes {
		p.roster.add(a.Friend)
		p.letIn(a.Friend)
	}
	return nil
}

// forget takes someone off the list and out of the server.
func (p *Panel) forget(id, name string) error {
	f, ok := p.roster.forget(id, name)
	if !ok {
		return errGone
	}
	p.sendOut(f.ID)
	return nil
}

var errGone = errors.New("Essa pessoa não está mais na lista")

// kick takes someone out of the server, without changing the list. They may ask again in a while.
func (p *Panel) kick(id string) error {
	if !p.accepted(id) {
		return errors.New("Essa pessoa não está no seu servidor")
	}
	p.mu.Lock()
	p.friends.refused[id] = time.Now()
	p.mu.Unlock()
	p.sendOut(id)
	return nil
}

// setFriend changes how someone on the list is called and how they come in.
func (p *Panel) setFriend(id, name string, nick, access *string) error {
	if access != nil && !slices.Contains([]string{accessFree, accessAsk, accessBlock}, *access) {
		return errors.New("unknown access")
	}
	f, ok := p.roster.change(id, name, nick, access)
	if !ok {
		return errGone
	}
	if f.Access == accessBlock {
		p.mu.Lock()
		delete(p.friends.asking, f.ID)
		p.mu.Unlock()
		p.sendOut(f.ID)
	}
	return nil
}

// sendOut ends the connections of someone who may no longer be here.
func (p *Panel) sendOut(id string) {
	p.mu.Lock()
	var gone []string
	for ip, x := range p.friends.in {
		if x.ID == id {
			delete(p.friends.in, ip)
			gone = append(gone, ip)
		}
	}
	n, srv := len(p.friends.in), p.srv
	p.mu.Unlock()
	if srv != nil && len(gone) > 0 {
		srv.Guests(n)
		for _, ip := range gone {
			srv.Drop(ip)
		}
	}
}

// openOnline restarts the server open to a network, after the firewall is ready.
func (p *Panel) openOnline(s Settings) error {
	if runtime.GOOS != "windows" {
		return errors.New("O modo online só funciona no Windows")
	}
	net, ok := door.Pick(door.Networks(), s.Network)
	if !ok {
		return errors.New("Nenhuma VPN está ligada neste PC. Ligue o Radmin VPN, ou escolha a rede de casa, e tente de novo")
	}
	if !firewallOn() {
		return errors.New("O Firewall do Windows está desligado ou liberado em alguma rede. Por segurança, o servidor não foi aberto")
	}
	if !firewallReady(p.Exe, s.Port) {
		if err := allowFirewall(p.Exe, s.Port); err != nil {
			return errors.New("O Windows não recebeu a sua permissão, então nada foi aberto")
		}
		ready := false
		for i := 0; i < 120 && !ready; i++ { // up to a minute: netsh is slow on a busy PC
			time.Sleep(500 * time.Millisecond)
			ready = firewallReady(p.Exe, s.Port)
		}
		if !ready {
			return errors.New("As regras do firewall não ficaram prontas, então o servidor não foi aberto")
		}
	}
	if err := p.apply(s); err != nil {
		return err
	}
	p.leave()
	p.stop()
	p.setOnline(net.IP)
	if res := p.start(s); res != started {
		p.setOnline("")
		return errors.New("Servidor " + res)
	}
	return nil
}

// openDoor answers whoever looks for a server on the network.
func (p *Panel) openDoor(ip string) error {
	d, err := door.Start(ip, door.Port, door.Host{Key: p.key(), Knock: p.knocked, Card: func() door.Card {
		s, room := p.load(), p.room()
		return door.Card{Name: s.PlayerName, Port: s.Port, Room: room.Code != "", Players: room.Players}
	}})
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.friends.door = d
	p.mu.Unlock()
	return nil
}

func (p *Panel) closeDoor() {
	p.mu.Lock()
	d := p.friends.door
	p.friends.door = nil
	p.mu.Unlock()
	if d != nil {
		d.Close()
	}
}

// guests is who was let in, with where each one is, as the server last saw them.
func (p *Panel) guests() []map[string]any {
	var seen map[string]lobby.Presence
	if b, err := os.ReadFile(p.r().Presence()); err == nil {
		json.Unmarshal(b, &seen)
	}
	p.mu.Lock()
	var in []Friend
	for _, f := range p.friends.in {
		in = append(in, f)
	}
	p.mu.Unlock()
	slices.SortFunc(in, func(a, b Friend) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	out := []map[string]any{}
	for _, f := range in {
		s := seen[lobby.AccountForIP(f.IP)]
		out = append(out, map[string]any{"id": f.ID, "name": p.roster.shown(f.ID, f.Name), "state": s.State, "since": s.Since})
	}
	return out
}

// setOnline notes the address the server is open at ("" = this PC only). Everyone knocks again after it changes.
func (p *Panel) setOnline(ip string) {
	p.mu.Lock()
	p.online = ip
	p.friends.in, p.friends.asking, p.friends.refused = map[string]Friend{}, map[string]*asker{}, map[string]time.Time{}
	p.mu.Unlock()
}

func (p *Panel) onlineIP() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.online
}
