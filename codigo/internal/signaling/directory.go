// Package signaling is the UDP signaling / peer-relay service (default port 5070): a DTLS 1.2 PSK server,
// the game's reliable "wire" transport and conversation (probe, settings, ctl 18-21, registration,
// readiness), and the relay of family-4 peer payloads between players (or to the bots).
package signaling

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"renascido/internal/paths"
	"sort"
	"strings"
	"sync"
	"time"

	"renascido/internal/lobby"
	"renascido/internal/logx"
)

const (
	idleTimeout      = 90 * time.Second
	handshakeTimeout = 30 * time.Second
	maxSession       = 2 * time.Hour
	retryAfter       = 500 * time.Millisecond
	retryLater       = 2 * time.Second  // once a packet went unanswered for a while
	giveUpAfter      = 60 * time.Second // a slow PC can stop answering this long while it loads a map
)

func logf(f string, a ...any) { logx.Log("signaling", f, a...) }

// Peer is one member of an allocation.
type Peer struct {
	Alloc      *Allocation
	Account    string
	Nonce      uint32
	Number     int
	Identity   string
	PSK        []byte
	Secret     []byte
	Conn       *WireSession
	Bot        bool
	Registered bool
	LastSeen   time.Time
}

// Allocation is the signaling side of one game session.
type Allocation struct {
	Session, Representative string
	Deadline, HardDeadline  time.Time
	Active, Failed, Pending bool
	Retired                 map[int]bool
	Gone                    map[uint32]bool // nonces of who left: the others still send to them for a moment
	Peers                   []*Peer
	Room                    bool // a room with a code (see lobby.Member)
}

func (a *Allocation) valid() bool {
	t := time.Now()
	if a.Failed || !t.Before(a.HardDeadline) {
		return false
	}
	if a.Active {
		for _, p := range a.Peers {
			if !p.Bot && t.Sub(p.LastSeen) >= idleTimeout {
				return false
			}
		}
		return true
	}
	return t.Before(a.Deadline)
}

func (a *Allocation) repNumber() int {
	for _, p := range a.Peers {
		if p.Account == a.Representative {
			return p.Number
		}
	}
	return 1
}

// Directory implements lobby.Signaling.
type Directory struct {
	stop       func() // closes the sockets
	mu         sync.Mutex
	sessions   map[string]*Allocation
	identities map[string]*Peer
	Root       string
	Port       int
	HostFor    func(account string) string
	bots       BotHandler
}

func newDirectory(root string, port int, hostFor func(string) string, bots BotHandler) *Directory {
	return &Directory{sessions: map[string]*Allocation{}, identities: map[string]*Peer{}, Root: root, Port: port, HostFor: hostFor, bots: bots}
}

// botGone tells the bot handler that a bot peer left its seat, so stale slots/states do not misclassify whoever
// takes the seat next.
type botGone interface{ BotGone(botNonce uint32) }

func (d *Directory) notifyBotGone(peers []*Peer) {
	g, ok := d.bots.(botGone)
	if !ok {
		return
	}
	for _, p := range peers {
		if p != nil && p.Bot {
			g.BotGone(p.Nonce)
		}
	}
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))
}

func newPeer(a *Allocation, account string, nonce uint32, number int) *Peer {
	psk := make([]byte, 32)
	rand.Read(psk)
	bot := strings.HasPrefix(account, "bot-")
	return &Peer{Alloc: a, Account: account, Nonce: nonce, Number: number, Identity: randHex(16), PSK: psk,
		Secret: []byte(randHex(32)), Bot: bot, Registered: bot, LastSeen: time.Now()}
}

func check(rep string, members []lobby.Member, minimum int) error {
	seen := map[string]bool{}
	nonces := map[uint32]string{}
	hasRep := false
	for _, m := range members {
		if seen[m.Account] || m.Nonce == 0 {
			return fmt.Errorf("invalid signaling membership")
		}
		if other, dup := nonces[m.Nonce]; dup && other != m.Account {
			return fmt.Errorf("invalid signaling membership")
		}
		seen[m.Account] = true
		nonces[m.Nonce] = m.Account
		hasRep = hasRep || m.Account == rep
	}
	if len(members) < minimum || len(members) > 10 || !hasRep {
		return fmt.Errorf("invalid signaling membership")
	}
	return nil
}

// Script reads bot_script.json (re-read on use, like the Python version).
func Script(root string) map[string]any {
	var m map[string]any
	if b, err := os.ReadFile(paths.Root(root).BotScript()); err == nil {
		json.Unmarshal(b, &m)
	}
	if m == nil {
		m = map[string]any{}
	}
	return m
}

// Allocate creates the allocation (real players get the low peer numbers unless "bots_host").
func (d *Directory) Allocate(sid, rep string, members []lobby.Member, deadline time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.sessions[sid]; ok {
		return true
	}
	if check(rep, members, 2) != nil {
		return false
	}
	a := &Allocation{Session: sid, Representative: rep, Deadline: deadline, HardDeadline: time.Now().Add(maxSession),
		Retired: map[int]bool{}, Gone: map[uint32]bool{}}
	botsFirst, _ := Script(d.Root)["bots_host"].(bool)
	ms := append([]lobby.Member(nil), members...)
	sort.SliceStable(ms, func(i, j int) bool {
		bi, bj := strings.HasPrefix(ms[i].Account, "bot-"), strings.HasPrefix(ms[j].Account, "bot-")
		if botsFirst {
			bi, bj = !bi, !bj
		}
		if bi != bj {
			return !bi
		}
		return ms[i].Account < ms[j].Account
	})
	var names []string
	for n, m := range ms {
		a.Room = a.Room || m.Room
		p := newPeer(a, m.Account, m.Nonce, n+1)
		a.Peers = append(a.Peers, p)
		d.identities[p.Identity] = p
		names = append(names, p.Account)
	}
	d.sessions[sid] = a
	logf("allocated %s for %v", sid[:8], names)
	return true
}

// Replace updates membership of an existing allocation.
func (d *Directory) Replace(sid, rep string, members []lobby.Member, deadline time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if check(rep, members, 1) != nil {
		return false
	}
	a := d.sessions[sid]
	if a == nil {
		return false
	}
	a.Deadline = deadline // a line-up change gives the handshake its fresh countdown
	if !a.valid() {
		return false
	}
	req := map[string]uint32{}
	for _, m := range members {
		req[m.Account] = m.Nonce
	}
	for _, p := range a.Peers {
		if n, ok := req[p.Account]; ok && n != p.Nonce {
			return false
		}
	}
	var keep, left []*Peer
	for _, p := range a.Peers {
		if _, ok := req[p.Account]; ok {
			keep = append(keep, p)
		} else {
			a.Retired[p.Number], a.Gone[p.Nonce] = true, true
			delete(d.identities, p.Identity)
			if p.Conn != nil {
				p.Conn.closed.Store(true)
				p.Conn = nil // the removed peer must not keep sending; its old socket closes on the next tick
			}
			left = append(left, p)
		}
	}
	a.Peers = keep
	used := map[int]bool{}
	for _, p := range a.Peers {
		used[p.Number] = true
	}
	added := 0
	for _, m := range members {
		a.Room = a.Room || m.Room
		exists := false
		for _, p := range a.Peers {
			if p.Account == m.Account {
				exists = true
			}
		}
		if exists {
			continue
		}
		num := 1
		for used[num] {
			num++
		}
		used[num] = true
		delete(a.Retired, num)
		delete(a.Gone, m.Nonce)
		p := newPeer(a, m.Account, m.Nonce, num)
		a.Peers = append(a.Peers, p)
		d.identities[p.Identity] = p
		added++
	}
	a.Pending = added > 0 || len(left) > 0
	d.notifyBotGone(left)
	return true
}

// Descriptor is the signaling block handed to a player (endpoint, PSK identity/key, registration secret).
func (d *Directory) Descriptor(sid, account string) map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	a := d.sessions[sid]
	if a == nil || !a.valid() {
		return nil
	}
	for _, p := range a.Peers {
		if p.Account == account {
			host := "127.0.0.1"
			if d.HostFor != nil {
				host = d.HostFor(account)
			}
			return map[string]any{"endpoints": []any{map[string]any{"protocol": "DTLS", "identityHint": p.Identity,
				"psk": strings.ToUpper(hex.EncodeToString(p.PSK)), "server": map[string]any{"host": host, "port": d.Port}}},
				"secret": string(p.Secret)}
		}
	}
	return nil
}

// Remove drops an allocation and closes its connections.
func (d *Directory) Remove(sid string) {
	d.mu.Lock()
	var left []*Peer
	if a := d.sessions[sid]; a != nil {
		delete(d.sessions, sid)
		for _, p := range a.Peers {
			delete(d.identities, p.Identity)
			if p.Conn != nil {
				p.Conn.closed.Store(true)
				p.Conn = nil
			}
			left = append(left, p)
		}
	}
	d.mu.Unlock()
	d.notifyBotGone(left)
}

// IsAlive reports whether the allocation is still valid.
func (d *Directory) IsAlive(sid string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	a := d.sessions[sid]
	return a != nil && a.valid()
}

func (d *Directory) lookup(identity string) *Peer {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := d.identities[identity]
	if p != nil && p.Alloc.valid() {
		return p
	}
	return nil
}

// Close ends the signaling server; its ports are free when it returns.
func (d *Directory) Close() { d.stop() }
