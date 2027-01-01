package direct

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"
)

// The public notice board where two launchers find each other: the DHT that torrent programs keep among themselves
// (BEP 5), and its small signed notes (BEP 44). It has no owner and asks for no account. Nothing about files is asked or
// offered here, and this PC takes no part in keeping it (BEP 43): it only leaves a note, or reads one. What the notes
// say is encrypted, see meeting.go.

// Bootstrap is where to begin. Any one of them is enough.
var Bootstrap = []string{"router.bittorrent.com:6881", "dht.transmissionbt.com:6881", "router.utorrent.com:6881", "dht.libtorrent.org:25401", "dht.aelitis.com:6881"}

const (
	dhtClose = 8   // how many keep a note
	dhtAsk   = 160 // most questions in one search
	dhtAtOne = 16  // at a time
	dhtWait  = 1200 * time.Millisecond
	maxNote  = 900 // BEP 44 allows 1000 with its own marks
)

type nodeID [20]byte

type node struct {
	id   nodeID
	addr netip.AddrPort
}

// DHT is this PC's place to ask from.
type DHT struct {
	sock      conn
	id        nodeID
	bootstrap []string
	anywhere  bool // the tests: nodes may be on this PC

	mu      sync.Mutex
	waiting map[string]question
	turn    uint32
	known   []node // answered before: a better place to begin
	heard   time.Time
}

type question struct {
	to     netip.AddrPort
	answer chan map[string]any
}

// NewDHT opens a socket for it.
func NewDHT(bootstrap []string) (*DHT, error) {
	c, err := listenOn("udp4", netip.Addr{})
	if err != nil {
		return nil, err
	}
	d := &DHT{sock: c, bootstrap: bootstrap, waiting: map[string]question{}}
	c.SetReadBuffer(inbox)
	rand.Read(d.id[:])
	go d.read()
	return d, nil
}

// Reached tells whether anybody out there answered in the last minute: without it, finding nothing says nothing.
func (d *DHT) Reached() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return time.Since(d.heard) < time.Minute
}

// Close frees it.
func (d *DHT) Close() { d.sock.Close() }

func (d *DHT) read() {
	buf := make([]byte, 4096)
	for {
		n, from, err := d.sock.ReadFromUDPAddrPort(buf)
		if errors.Is(err, net.ErrClosed) {
			return
		} else if err != nil {
			time.Sleep(time.Millisecond)
			continue
		}
		m, err := bdecode(buf[:n])
		if err != nil {
			continue
		}
		t, _ := m["t"].(string)
		d.mu.Lock()
		q, ok := d.waiting[t]
		if ok = ok && q.to == netip.AddrPortFrom(from.Addr().Unmap(), from.Port()); ok {
			delete(d.waiting, t)
			d.heard = time.Now()
		}
		d.mu.Unlock()
		if ok {
			q.answer <- m
		}
	}
}

func (d *DHT) ask(ctx context.Context, to netip.AddrPort, what string, args map[string]any) (map[string]any, bool) {
	args["id"] = string(d.id[:])
	d.mu.Lock()
	d.turn++
	t := string(binary.BigEndian.AppendUint32(nil, d.turn))
	q := question{to, make(chan map[string]any, 1)}
	d.waiting[t] = q
	d.mu.Unlock()
	defer func() { d.mu.Lock(); delete(d.waiting, t); d.mu.Unlock() }()
	d.sock.WriteToUDPAddrPort(bencode(nil, map[string]any{"t": t, "y": "q", "q": what, "a": args, "ro": int64(1)}), to)
	select {
	case m := <-q.answer:
		if r, ok := m["r"].(map[string]any); ok {
			return r, true
		}
		return m, false // it said no
	case <-time.After(dhtWait):
	case <-ctx.Done():
	}
	return nil, false
}

type note struct {
	seq int64
	v   string
	// stuck: some nodes have one that nobody can write over any more, see lastSeq. It is only what is read here when there
	// is no other.
	stuck bool
}

// A node keeps the note with the highest number and refuses the others (BEP 44). Whoever has the key of a place can use the
// highest number there is, and nothing can be written there ever again. No note of a launcher gets anywhere near this.
const lastSeq = 1 << 62

var (
	errBoard = errors.New("the public board did not answer")
	errStuck = errors.New("nobody can write in this place of the board any more")
	errOver  = errors.New("somebody else writes in the same place of the board")
)

func signedNote(seq int64, v string) []byte {
	return bencode(append(bencode([]byte("3:seq"), seq), "1:v"...), v)
}

// salted is signedNote for one of the many notes one key may have, each with its salt.
func salted(salt string, seq int64, v string) []byte {
	if salt == "" {
		return signedNote(seq, v)
	}
	return append(bencode([]byte("4:salt"), salt), signedNote(seq, v)...)
}

type holder struct {
	node
	token string
}

func nearer(target, a, b nodeID) int {
	for i := range target {
		if x, y := a[i]^target[i], b[i]^target[i]; x != y {
			return int(x) - int(y)
		}
	}
	return 0
}

// search walks to the nodes closest to a key, and brings the newest note under it. enough = stop at the first note that is
// not stuck.
func (d *DHT) search(ctx context.Context, key ed25519.PublicKey, salt string, enough bool) (best note, holders []holder) {
	target := nodeID(sha1.Sum(append(slices.Clone(key), salt...)))
	var todo []node
	seen := map[netip.AddrPort]bool{}
	add := func(n node) {
		if a := n.addr; !seen[a] && a.Port() != 0 && (public(a.Addr()) || d.anywhere) {
			seen[a] = true
			todo = append(todo, n)
		}
	}
	d.mu.Lock()
	for _, n := range d.known {
		add(n)
	}
	d.mu.Unlock()
	if len(todo) < dhtClose {
		for _, a := range d.start(ctx) {
			n := node{addr: a}
			for i := range n.id {
				n.id[i] = ^target[i] // the farthest: any node it names goes first
			}
			add(n)
		}
	}
	type reply struct {
		n  node
		r  map[string]any
		ok bool
	}
	var stuck note
	defer func() {
		if best.stuck = stuck.seq > 0; best.seq == 0 {
			best = stuck
		}
	}()
	replies := make(chan reply)
	out, asked := 0, 0
	var near []node // who answered
	for {
		slices.SortFunc(todo, func(a, b node) int { return nearer(target, a.id, b.id) })
		for out < dhtAtOne && len(todo) > 0 && asked < dhtAsk && ctx.Err() == nil {
			n := todo[0]
			if len(near) >= dhtClose && nearer(target, n.id, near[dhtClose-1].id) > 0 {
				break // nobody left can be closer
			}
			todo = todo[1:]
			out++
			asked++
			go func() {
				r, ok := d.ask(ctx, n.addr, "get", map[string]any{"target": string(target[:])})
				replies <- reply{n, r, ok}
			}()
		}
		if out == 0 {
			break
		}
		x := <-replies
		out--
		if !x.ok {
			continue
		}
		if id, _ := x.r["id"].(string); len(id) == 20 {
			x.n.id = nodeID([]byte(id))
		}
		near = append(near, x.n)
		slices.SortFunc(near, func(a, b node) int { return nearer(target, a.id, b.id) })
		if token, _ := x.r["token"].(string); token != "" {
			holders = append(holders, holder{x.n, token})
		}
		v, isText := x.r["v"].(string)
		seq, _ := x.r["seq"].(int64)
		sig, _ := x.r["sig"].(string)
		k, _ := x.r["k"].(string)
		if isText && k == string(key) && seq > best.seq && len(sig) == ed25519.SignatureSize && ed25519.Verify(key, salted(salt, seq, v), []byte(sig)) {
			if seq < lastSeq {
				best = note{seq: seq, v: v}
			} else {
				stuck = note{seq, v, true}
			}
			if enough && seq < lastSeq {
				go func() {
					for range out {
						<-replies
					}
				}()
				d.remember(near)
				return best, nil
			}
		}
		nodes, _ := x.r["nodes"].(string)
		for ; len(nodes) >= 26; nodes = nodes[26:] {
			b := []byte(nodes[:26])
			ip, _ := netip.AddrFromSlice(b[20:24])
			add(node{nodeID(b[:20]), netip.AddrPortFrom(ip, binary.BigEndian.Uint16(b[24:]))})
		}
	}
	if len(near) == 0 && ctx.Err() == nil { // nobody we knew is there: start over next time
		d.mu.Lock()
		d.known = nil
		d.mu.Unlock()
	}
	d.remember(near)
	slices.SortFunc(holders, func(a, b holder) int { return nearer(target, a.id, b.id) })
	return best, holders[:min(len(holders), dhtClose)]
}

func (d *DHT) remember(near []node) {
	if len(near) >= dhtClose {
		d.mu.Lock()
		d.known = slices.Clone(near[:min(len(near), 24)])
		d.mu.Unlock()
	}
}

func (d *DHT) start(ctx context.Context) []netip.AddrPort {
	var (
		mu sync.Mutex
		r  []netip.AddrPort
		wg sync.WaitGroup
	)
	ctx, done := context.WithTimeout(ctx, 3*time.Second)
	defer done()
	for _, s := range d.bootstrap {
		wg.Go(func() {
			name, port, _ := net.SplitHostPort(s)
			p, _ := net.LookupPort("udp", port)
			ips, _ := net.DefaultResolver.LookupNetIP(ctx, "ip4", name)
			mu.Lock()
			defer mu.Unlock()
			for _, ip := range ips[:min(len(ips), 3)] {
				r = append(r, netip.AddrPortFrom(ip.Unmap(), uint16(p)))
			}
		})
	}
	wg.Wait()
	return r
}

// Put leaves a note under a key, over an older one. It returns how many nodes took it.
func (d *DHT) Put(ctx context.Context, key ed25519.PrivateKey, text []byte) int {
	n, _ := d.putAt(ctx, key, "", text)
	return n
}

// putAt is Put with a salt, and with why fewer than two took it: with one alone it could be gone in a minute.
func (d *DHT) putAt(ctx context.Context, key ed25519.PrivateKey, salt string, text []byte) (int, error) {
	pub := key.Public().(ed25519.PublicKey)
	if len(text) > maxNote {
		return 0, errBoard
	}
	old, holders := d.search(ctx, pub, salt, false)
	seq, v := time.Now().UnixMilli(), string(text)
	if old.seq < lastSeq {
		seq = max(seq, old.seq+1)
	}
	if seq >= lastSeq {
		return 0, errStuck
	}
	sig := string(ed25519.Sign(key, salted(salt, seq, v)))
	var (
		n, no int
		mu    sync.Mutex
		wg    sync.WaitGroup
	)
	for _, h := range holders {
		wg.Go(func() {
			args := map[string]any{"k": string(pub), "seq": seq, "sig": sig, "token": h.token, "v": v}
			if salt != "" {
				args["salt"] = salt
			}
			r, ok := d.ask(ctx, h.addr, "put", args)
			mu.Lock()
			defer mu.Unlock()
			if ok {
				n++
			} else if r != nil {
				no++
			}
		})
	}
	wg.Wait()
	switch {
	case n >= 2:
		return n, nil
	case old.stuck:
		return n, errStuck
	case no > n:
		return n, errOver
	}
	return n, errBoard
}

// Get reads the note under a key.
func (d *DHT) Get(ctx context.Context, key ed25519.PublicKey, newest bool) ([]byte, bool) {
	n := d.look(ctx, key, "", newest)
	return []byte(n.v), n.seq > 0
}

// look is Get with a salt, and with everything that is known of the note. seq = 0: there is none.
func (d *DHT) look(ctx context.Context, key ed25519.PublicKey, salt string, newest bool) note {
	n, _ := d.search(ctx, key, salt, !newest)
	return n
}
