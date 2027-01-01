package signaling

import (
	"container/heap"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

type retained struct {
	data        []byte
	first, last time.Time
}

type schedItem struct {
	at  time.Time
	n   int
	run func()
}

type schedHeap []schedItem

func (h schedHeap) Len() int { return len(h) }
func (h schedHeap) Less(i, j int) bool {
	if h[i].at.Equal(h[j].at) {
		return h[i].n < h[j].n
	}
	return h[i].at.Before(h[j].at)
}
func (h schedHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *schedHeap) Push(x any)   { *h = append(*h, x.(schedItem)) }
func (h *schedHeap) Pop() any {
	o := *h
	x := o[len(o)-1]
	*h = o[:len(o)-1]
	return x
}

// Limits on data a player sent but did not finish; the game stays far below them.
const (
	maxChannels     = 64
	maxPending      = 1024
	maxPendingBytes = 1 << 20
	maxRetained     = 512
	maxRetainedByte = 4 << 20
)

type pending struct {
	final bool
	data  []byte
}

// WireSession is the reliable transport + conversation of one DTLS association. All methods run on the
// signaling goroutine.
type WireSession struct {
	srv                                      *Server
	peer                                     *Peer
	sendRecord                               func([]byte)
	local, remote                            string
	nextSeq                                  uint64
	received                                 map[uint64]bool
	retained                                 map[uint64]*retained
	outOffsets                               map[uint64]uint64
	inNext                                   map[uint64]uint64
	inPending                                map[uint64]map[uint64]pending
	inSeen                                   map[uint64]map[uint64]bool
	pendingBytes                             int
	retainedBytes                            int
	closed                                   atomic.Bool
	closeReason                              string
	probed, configured, r19, r21, registered bool
	sched                                    schedHeap
	schedN                                   int
	forwarded                                int
	pings                                    int
}

func newWireSession(srv *Server, p *Peer, send func([]byte)) *WireSession {
	return &WireSession{srv: srv, peer: p, sendRecord: send, nextSeq: 1, received: map[uint64]bool{},
		retained: map[uint64]*retained{}, outOffsets: map[uint64]uint64{}, inNext: map[uint64]uint64{},
		inPending: map[uint64]map[uint64]pending{}, inSeen: map[uint64]map[uint64]bool{}}
}

func unhex(s string) []byte { b, _ := hex.DecodeString(s); return b }

func (w *WireSession) packet(cs []content, cls byte, seq uint64) []byte {
	l, r := unhex(w.local), unhex(w.remote)
	h := []byte{cls}
	if cls&0x80 != 0 {
		h = binary.BigEndian.AppendUint32(h, 1)
		h = append(h, byte(len(l)))
		h = append(h, l...)
		h = append(h, byte(len(r)))
		h = append(h, r...)
	} else {
		h = append(h, byte(len(l)))
		h = append(h, l...)
	}
	h = append(h, compact(seq)...)
	return append(h, encodeContents(cs)...)
}

func (w *WireSession) ack() content {
	var seqs []uint64
	for s := range w.received {
		seqs = append(seqs, s)
	}
	sort.Slice(seqs, func(i, j int) bool { return seqs[i] > seqs[j] })
	var rg [][2]uint64
	for _, s := range seqs {
		if len(rg) > 0 && rg[len(rg)-1][0] > 0 && s == rg[len(rg)-1][0]-1 {
			rg[len(rg)-1][0] = s
		} else if len(rg) < 64 {
			rg = append(rg, [2]uint64{s, s})
		}
	}
	return content{kind: "ack", ranges: rg}
}

func (w *WireSession) emit(cs []content, cls byte, retain bool) {
	seq := w.nextSeq
	w.nextSeq++
	data := w.packet(cs, cls, seq)
	if retain {
		if len(w.retained) >= maxRetained || w.retainedBytes+len(data) > maxRetainedByte {
			w.closed.Store(true)
			w.closeReason = "too many retained frames"
			return
		}
		now := time.Now()
		w.retained[seq] = &retained{data, now, now}
		w.retainedBytes += len(data)
	}
	w.sendRecord(data)
}

// SendApp sends an application message on the channel encoded in descriptor (default 0x1c reliable ordered).
func (w *WireSession) SendApp(family, op, qual byte, body []byte, descriptor uint64) {
	data := encodeApp(family, op, qual, body)
	ch := descriptor >> 4
	retain := descriptor&8 != 0
	off := w.outOffsets[ch]
	pos := 0
	for {
		n := len(data) - pos
		if retain {
			limit := 0x514
			if pos == 0 {
				limit += 11
			}
			n = min(n, limit)
		}
		final := pos+n == len(data)
		t := byte(0x0D)
		if final {
			t = 0x0F
		}
		w.emit([]content{{kind: "frag", t: t, desc: descriptor, off: off, data: data[pos : pos+n]}}, 0x40, retain)
		pos += n
		off += uint64(n)
		if final {
			break
		}
	}
	w.outOffsets[ch] = off
}

// Schedule runs fn on the signaling goroutine after delay seconds.
func (w *WireSession) Schedule(delay float64, fn func()) {
	w.schedN++
	heap.Push(&w.sched, schedItem{time.Now().Add(time.Duration(delay * float64(time.Second))), w.schedN, fn})
}

func (w *WireSession) tick() error {
	t := time.Now()
	if w.registered { // a bot that comes in later does not register by itself
		w.srv.dir.mu.Lock()
		if al := w.peer.Alloc; al.Active && al.Pending {
			al.announce()
		}
		w.srv.dir.mu.Unlock()
	}
	for w.sched.Len() > 0 && !w.sched[0].at.After(t) {
		it := heap.Pop(&w.sched).(schedItem)
		func() {
			defer func() {
				if r := recover(); r != nil {
					logf("scheduled send failed: %v", r)
				}
			}()
			it.run()
		}()
	}
	for _, it := range w.retained {
		waited, pause := t.Sub(it.first), retryAfter
		if waited > 20*retryAfter {
			pause = retryLater
		}
		if t.Sub(it.last) < pause {
			continue
		}
		if waited > giveUpAfter {
			return werr("no answer for too long")
		}
		it.last = t
		w.sendRecord(it.data)
	}
	return nil
}

func (w *WireSession) receive(data []byte) error {
	cls, first, second, seq, cs, err := parsePacket(data)
	if err != nil {
		return err
	}
	if w.local == "" {
		if cls&0x80 == 0 {
			return werr("first packet needs extended header")
		}
		w.local, w.remote = second, first
	} else if !strings.EqualFold(first, w.remote) {
		return werr("connection id mismatch")
	}
	eliciting := false
	for _, c := range cs {
		if c.kind == "close" {
			w.closed.Store(true)
			w.closeReason = "client closed the connection"
			return nil
		}
		if c.kind != "ack" && c.kind != "pad" {
			eliciting = true
		}
	}
	dup := w.received[seq]
	w.received[seq] = true
	if len(w.received) > 1024 {
		lo := seq
		for s := range w.received {
			lo = min(lo, s)
		}
		delete(w.received, lo)
	}
	if eliciting {
		cl := byte(0x40)
		if cls&0x80 != 0 {
			cl = 0x80
		}
		w.emit([]content{w.ack()}, cl, false)
	}
	if dup {
		return nil
	}
	var apps []app
	for _, c := range cs {
		switch c.kind {
		case "ack":
			for s, it := range w.retained {
				for _, rg := range c.ranges {
					if rg[0] <= s && s <= rg[1] {
						w.retainedBytes -= len(it.data)
						delete(w.retained, s)
						break
					}
				}
			}
		case "frag":
			a, err := w.acceptFragment(c)
			if err != nil {
				return err
			}
			apps = append(apps, a...)
		}
	}
	for _, c := range cs {
		if c.kind == "ctl" || c.kind == "settings" {
			if err := w.control(c); err != nil {
				return err
			}
		}
	}
	for _, a := range apps {
		if err := w.application(a); err != nil {
			return err
		}
	}
	return nil
}

func (w *WireSession) acceptFragment(c content) ([]app, error) {
	ch := c.desc >> 4
	final := c.t&2 != 0
	if !final && len(c.data) == 0 {
		return nil, werr("empty fragment") // would never advance
	}
	if _, known := w.inNext[ch]; !known {
		if len(w.inNext) >= maxChannels {
			return nil, werr("too many channels")
		}
		w.inNext[ch] = 0
	}
	if ch == 3 || ch == 4 {
		seen := w.inSeen[ch]
		if seen == nil {
			seen = map[uint64]bool{}
			w.inSeen[ch] = seen
		}
		if !seen[c.off] && final {
			seen[c.off] = true
			if len(seen) > 256 {
				lo := c.off
				for o := range seen {
					lo = min(lo, o)
				}
				delete(seen, lo)
			}
			return parseApps(c.data)
		}
		return nil, nil
	}
	nxt := w.inNext[ch]
	if c.off < nxt {
		return nil, nil
	}
	pend := w.inPending[ch]
	if pend == nil {
		pend = map[uint64]pending{}
		w.inPending[ch] = pend
	}
	waiting := len(c.data)
	for _, p := range pend {
		waiting += len(p.data)
	}
	old, replacing := pend[c.off]
	delta := len(c.data)
	if replacing {
		delta -= len(old.data)
	}
	if len(pend) >= maxPending || waiting > maxPendingBytes || w.pendingBytes+delta > maxPendingBytes {
		return nil, werr("too much unfinished data")
	}
	pend[c.off] = pending{final, append([]byte(nil), c.data...)}
	w.pendingBytes += delta
	var out []app
	for {
		if _, ok := pend[nxt]; !ok {
			break
		}
		var chain []uint64
		var buf []byte
		o, done := nxt, false
		for {
			p, ok := pend[o]
			if !ok {
				break
			}
			chain = append(chain, o)
			buf = append(buf, p.data...)
			o += uint64(len(p.data))
			if p.final {
				done = true
				break
			}
		}
		if !done {
			break
		}
		a, err := parseApps(buf)
		if err != nil {
			return nil, err
		}
		out = append(out, a...)
		for _, x := range chain {
			if p, ok := pend[x]; ok {
				w.pendingBytes -= len(p.data)
				delete(pend, x)
			}
		}
		nxt = o
	}
	w.inNext[ch] = nxt
	return out, nil
}

func (w *WireSession) control(c content) error {
	if c.kind == "settings" {
		keys := []uint64{}
		for _, kv := range c.kv {
			keys = append(keys, kv[0])
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		if !w.probed || fmt.Sprint(keys) != "[0 1 2]" {
			return werr("unexpected settings")
		}
		w.configured = true
		w.emit([]content{{kind: "settings", kv: [][2]uint64{{0, 5000}, {1, 3}, {2, 25}}}}, 0x40, true)
		return nil
	}
	switch c.t {
	case 1:
	case 3:
		w.probed = true
		w.emit([]content{{kind: "ctl", t: 4}}, 0x80, true)
	case 0x12:
		if !w.configured || fmt.Sprint(c.vals) != "[1 1]" {
			return werr("unexpected request 18")
		}
		w.r19 = true
		w.emit([]content{{kind: "ctl", t: 0x13, vals: []uint64{1}}}, 0x81, true)
	case 0x14:
		if !w.r19 || fmt.Sprint(c.vals) != "[1]" {
			return werr("unexpected request 20")
		}
		w.r21 = true
		w.emit([]content{{kind: "ctl", t: 0x15, vals: []uint64{1}}, {kind: "ctl", t: 5}}, 0x81, true)
	default:
		return werr("unexpected control %d", c.t)
	}
	return nil
}

// announce tells every game who is in, once they all are.
func (al *Allocation) announce() {
	for _, x := range al.Peers {
		if !x.Registered {
			return
		}
	}
	al.Active, al.Pending = true, false
	ready := append(text(al.Session), 1)
	ready = binary.BigEndian.AppendUint16(ready, uint16(len(al.Peers)))
	for _, x := range al.Peers {
		ready = append(ready, text(x.Account)...)
		ready = binary.BigEndian.AppendUint16(ready, uint16(x.Number))
		ready = append(ready, 2)
	}
	for _, x := range al.Peers {
		if x.Conn != nil {
			x.Conn.SendApp(3, 7, 0x10, ready, 0x1c)
		}
	}
	logf("all %d peers registered in %s - readiness sent", len(al.Peers), al.Session[:8])
}

func (w *WireSession) application(a app) error {
	p, al := w.peer, w.peer.Alloc
	d := w.srv.dir
	if d != nil {
		d.mu.Lock()
		stillIn := p != nil && al != nil && slices.Contains(al.Peers, p)
		d.mu.Unlock()
		if !stillIn {
			return werr("peer left session")
		}
	}
	key := [3]byte{a.fam, a.op, a.qual}
	if key == [3]byte{1, 1, 1} {
		if !w.r21 {
			return werr("registration before startup gates")
		}
		r := &reader{d: a.body}
		secret := r.bytes16()
		d.mu.Lock()
		defer d.mu.Unlock()
		if subtle.ConstantTimeCompare(secret, p.Secret) != 1 {
			return werr("bad registration secret")
		}
		p.Registered, p.LastSeen, w.registered = true, time.Now(), true
		rep := al.repNumber()
		if v, _ := Script(d.Root)["bot_representative"].(bool); v {
			for _, x := range al.Peers {
				if x.Bot {
					rep = x.Number
					break
				}
			}
		}
		body := binary.BigEndian.AppendUint16(nil, 0)
		body = append(body, text(al.Session)...)
		body = binary.BigEndian.AppendUint16(body, uint16(p.Number))
		body = binary.BigEndian.AppendUint16(body, uint16(rep))
		w.SendApp(1, 1, 2, body, 0x1c)
		logf("%s registered as peer %d in %s", p.Account, p.Number, al.Session[:8])
		if !al.Active || al.Pending {
			al.announce()
		}
		return nil
	}
	if key == [3]byte{1, 2, 1} {
		// The game waits about 20 seconds for everyone. On a slow PC it may give up before it even registers; it leaves
		// and searches again by itself, so this is not an error.
		if w.registered {
			logf("%s unregistered (gave up waiting for peers)", p.Account)
		} else {
			logf("%s gave up before registering (slow PC or network)", p.Account)
		}
		return nil
	}
	if !w.registered {
		return werr("payload before registration")
	}
	if key == [3]byte{4, 1, 0x10} {
		return w.forward(a.body)
	}
	b := a.body
	if len(b) > 200 {
		b = b[:200]
	}
	logf("%s: UNKNOWN application %02x/%02x/%02x (%d bytes): %x", p.Account, a.fam, a.op, a.qual, len(a.body), b)
	return nil
}

func (w *WireSession) forward(body []byte) error {
	p, al := w.peer, w.peer.Alloc
	r := &reader{d: body}
	count := r.u16()
	if count > 16 {
		return werr("too many destinations")
	}
	var dests []int
	for k := 0; k < count; k++ {
		dests = append(dests, r.u16())
	}
	block := r.bytes16()
	if r.err != nil {
		return r.err
	}
	env := &reader{d: block}
	if env.u8() != 2 || env.u8() != 1 {
		return werr("unsupported forwarded tag/version")
	}
	sender, dest := env.u32(), env.u32()
	if sender != p.Nonce {
		return werr("sender nonce mismatch")
	}
	if p.Account == al.Representative {
		w.srv.note(al, p, dest, block)
	}
	out := append(text(al.Session), binary.BigEndian.AppendUint16(nil, uint16(p.Number))...)
	out = append(out, bytes16(block)...)
	w.forwarded++
	kinds := map[int]string{}
	seen := map[int]bool{}
	var uniq []int
	for _, n := range dests {
		if !seen[n] {
			seen[n] = true
			uniq = append(uniq, n)
		}
	}
	sort.Ints(uniq)
	d := w.srv.dir
	for _, num := range uniq {
		d.mu.Lock()
		if !slices.Contains(al.Peers, p) {
			d.mu.Unlock()
			return werr("peer left session")
		}
		var target *Peer
		var hostNonce uint32
		for _, x := range al.Peers {
			if x.Number == num {
				target = x
			}
			if x.Account == al.Representative {
				hostNonce = x.Nonce
			}
		}
		gone, retired := al.Gone[dest], al.Retired[num]
		var targetConn *WireSession
		targetRegistered := false
		if target != nil {
			targetConn, targetRegistered = target.Conn, target.Registered
		}
		d.mu.Unlock()
		if gone { // whoever came in the place of someone who left has the same number
			continue
		}
		if target == nil {
			if retired {
				continue
			}
			return werr("destination outside session")
		}
		if target.Account == p.Account || target.Nonce != dest {
			return werr("destination nonce/route mismatch")
		}
		if target.Bot {
			t := target
			ctx := &BotContext{Block: block, PlayerNonce: p.Nonce, BotNonce: t.Nonce, PlayerAccount: p.Account,
				BotAccount: t.Account, PlayerNumber: p.Number, BotNumber: t.Number, HostNonce: hostNonce}
			ctx.Schedule = func(delay float64, make func() []byte) {
				w.Schedule(delay, func() {
					d.mu.Lock()
					here := slices.Contains(al.Peers, t)
					d.mu.Unlock()
					if !here { // it gave its place to someone
						return
					}
					b := make()
					if len(b) == 0 {
						return
					}
					if os.Getenv("REBE_LOG_BOT_TX") != "" {
						logf("[bot-tx] %x", b)
					}
					msg := append(text(al.Session), binary.BigEndian.AppendUint16(nil, uint16(t.Number))...)
					msg = append(msg, bytes16(MakeBlock(t.Nonce, p.Nonce, b))...)
					w.SendApp(4, 1, 0x10, msg, 0x42)
				})
			}
			echoes, desc := w.srv.bots.Replies(ctx)
			kinds[t.Number] = desc
			for _, e := range echoes {
				msg := append(text(al.Session), binary.BigEndian.AppendUint16(nil, uint16(t.Number))...)
				msg = append(msg, bytes16(e)...)
				w.SendApp(4, 1, 0x10, msg, 0x42)
			}
			continue
		}
		if targetConn != nil && !targetConn.closed.Load() && targetRegistered {
			targetConn.SendApp(4, 1, 0x10, out, 0x42)
		}
	}
	quiet := len(kinds) > 0
	for _, k := range kinds {
		if !strings.HasPrefix(k, "ctl3 ") && !strings.HasPrefix(k, "ctl4 ") {
			quiet = false
		}
	}
	if quiet {
		w.pings++
	}
	if (!quiet || w.pings <= 4) && (w.forwarded <= 60 || w.forwarded%200 == 0 || !quiet) {
		msg := fmt.Sprintf("relay #%d %s (peer %d) -> peers %v, %d bytes", w.forwarded, p.Account, p.Number, uniq, len(block))
		if len(kinds) > 0 {
			msg += fmt.Sprintf(" [echoed by bot: %v]", kinds)
		}
		logf("%s", msg)
	}
	return nil
}
