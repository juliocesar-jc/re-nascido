// Package score works out the result of a match between people (points, kills, deaths, place) from the packets that
// the game running the match sends to the others, which all pass through our server.
//
// The host's game decides every kill and tells it in two messages of the reliable stream (msgpack arrays that begin
// with RPC, the hash of the message, and its fields in order):
//
//   - RPCDeathGameModeBroadcastMsg (0e39446d), to everyone: attacker, victim, attacker died, victim died, attack type.
//   - RPCDeathGameModeDeadMsg (91db2cbb), only to the attacker (isAttacker true) and to the victim (false), with each
//     part of the points. The host tells itself nothing, but its opponent is told, so every kill between two players
//     reaches at least one of the others.
//
// RPCGameModeToResultState (56ca99c3) ends the match and RPCFDeathGameModeinalPackageFromHost (2ea2d06e) says who was
// still there. There is no message with the final table: the points are the sum of the kills.
package score

import (
	"encoding/binary"
	"sort"
	"time"

	"renascido/internal/msgpack"
	"renascido/internal/wire"
)

const (
	rpc       = 0x6e518f98
	broadcast = 0x0e39446d
	dead      = 0x91db2cbb
	toResult  = 0x56ca99c3
	final     = 0x2ea2d06e
)

// Slots is how many players a match has. The slot is the member number used in every message; the host's is 0.
const Slots = 6

// deathLoss is what a death takes. The score never goes below zero.
const deathLoss = 5

// sameKill: the messages about one kill arrive within this time. The same player cannot fall to the same one twice so
// quickly (9.8 s is the shortest in the records).
const sameKill = 6 * time.Second

// Player is one line of the result.
type Player struct {
	Slot          int
	Place         int // 1 = winner; the same points share a place
	Points        int
	HumanKills    int
	CreatureKills int
	Deaths        int
	Online        bool // still in the match at the end (false too when the host did not say)
}

// Result is the table of a match, best first.
type Result struct {
	Done bool // the host has shown the result; before that the match is still on, or was interrupted
	// Exact is false when something was missed or was not one of the cases checked against the game. A result like
	// that must not be counted.
	Exact   bool
	Players []Player // only who took part: was online at the end, or killed, or died
}

type kill struct {
	at               time.Time
	attacker, victim int
	told             map[int]bool // peers whose copy of the broadcast has arrived
	detailed         map[int]bool // peers whose copy of the details has arrived
	points           int
	known, creature  bool
	fromAttacker     bool
}

type peer struct {
	stream *wire.StreamDecoder
	slot   int
}

// Match follows one match. It is not safe for concurrent use.
type Match struct {
	host   uint32
	peers  map[uint32]*peer
	kills  []*kill
	odd    bool         // a case never seen in the records
	ended  map[int]bool // peers already told that the match is over
	online [Slots]bool
	listed bool
}

// New follows a match run by the game with this nonce (the sender of its envelopes).
func New(host uint32) *Match {
	return &Match{host: host, peers: map[uint32]*peer{}, ended: map[int]bool{}}
}

// Slot is the place the host gave to a peer (its nonce), or -1. It is what ties a line of the result to an account.
func (m *Match) Slot(nonce uint32) int {
	if p := m.peers[nonce]; p != nil {
		return p.slot
	}
	return -1
}

// Packet takes the body of one envelope (after the "02 01 sender dest" block). Every one the host sends to the others
// has to come, in order and from the first: the messages are compressed against the earlier ones. Those of anyone but
// the host are ignored, so a guest cannot make points up.
func (m *Match) Packet(sender, dest uint32, body []byte, now time.Time) {
	if sender != m.host || len(body) < 12 {
		return
	}
	p := m.peers[dest]
	if p == nil {
		p = &peer{wire.NewStreamDecoder(), -1}
		m.peers[dest] = p
	}
	switch {
	case body[0] == 3 && body[1] == 1:
		if s := slotGiven(body); s >= 0 && s < Slots {
			p.slot = s
		}
	case body[0] == 4 && body[1] == 2:
		for _, x := range p.stream.Feed(body) {
			m.message(int(dest), x.Data, now)
		}
	}
}

// slotGiven reads the record "01 02 <slot>" of an index packet: 12 bytes, then records of number, length and data.
func slotGiven(body []byte) int {
	slot := -1
	for i := 12; i+4 <= len(body); {
		n := int(binary.BigEndian.Uint16(body[i+2:]))
		if i+4+n > len(body) {
			break
		}
		if d := body[i+4 : i+4+n]; len(d) >= 3 && d[0] == 1 && d[1] == 2 {
			slot = int(d[2])
		}
		i += 4 + n
	}
	return slot
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float32:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func (m *Match) message(to int, b []byte, now time.Time) {
	// Cheap test first: this sees everything the host sends.
	at := 1
	if len(b) > 3 && b[0] == 0xdc {
		at = 3
	}
	if len(b) < at+10 || b[at] != 0xce || binary.BigEndian.Uint32(b[at+1:]) != rpc || b[at+5] != 0xce {
		return
	}
	id := binary.BigEndian.Uint32(b[at+6:])
	if id != broadcast && id != dead && id != toResult && id != final {
		return
	}
	v, _, err := msgpack.Decode(b, 0)
	f, ok := v.([]any)
	if err != nil || !ok || len(f) < 3 {
		m.odd = true
		return
	}
	f = f[2:]
	switch id {
	case toResult:
		m.ended[to] = true
	case final:
		m.finalList(f)
	case broadcast:
		m.broadcast(to, f, now)
	case dead:
		m.dead(to, f, now)
	}
}

func (m *Match) finalList(f []any) {
	l, ok := f[0].([]any)
	if !ok || len(l) > Slots {
		m.odd = true
		return
	}
	for i, x := range l {
		m.online[i], _ = x.(bool)
	}
	m.listed = true
}

// find gives the kill a copy belongs to: the oldest recent one of this pair that this peer has not told yet.
func (m *Match) find(a, v, to int, now time.Time, seen func(*kill) map[int]bool) *kill {
	for _, k := range m.kills {
		if k.attacker == a && k.victim == v && now.Sub(k.at) < sameKill && !seen(k)[to] {
			seen(k)[to] = true
			return k
		}
	}
	k := &kill{at: now, attacker: a, victim: v, told: map[int]bool{}, detailed: map[int]bool{}}
	seen(k)[to] = true
	m.kills = append(m.kills, k)
	return k
}

// pair reads who killed whom. Falling alone has never been seen, so what it costs is not known.
func (m *Match) pair(x, y any) (a, v int, ok bool) {
	p, ok1 := number(x)
	q, ok2 := number(y)
	if !ok1 || !ok2 || p < 0 || q < 0 || p >= Slots || q >= Slots || p == q {
		m.odd = true
		return 0, 0, false
	}
	return int(p), int(q), true
}

func (m *Match) broadcast(to int, f []any, now time.Time) {
	if m.ended[to] {
		return
	}
	if len(f) < 5 {
		m.odd = true
		return
	}
	a, v, ok := m.pair(f[0], f[1])
	if !ok {
		return
	}
	if first, _ := f[2].(bool); first {
		m.odd = true
	}
	if fell, _ := f[3].(bool); !fell {
		m.odd = true
		return
	}
	m.find(a, v, to, now, func(k *kill) map[int]bool { return k.told })
}

// The fields of the details that matter, by position.
const (
	isAttacker     = 0
	attacker       = 1
	attackerBOW    = 2
	attackerSeries = 3
	attackerType   = 7
	victim         = 11
	killedSelf     = 21
	scoreOri       = 23 // the kill itself for the attacker, -5 for the victim
	revengeScore   = 24
	seriesScore    = 26 // ending someone's series
	rankScore      = 28 // the victim was 1st, 2nd or 3rd
	jackScore      = 29
	deadFields     = 30
)

func (m *Match) dead(to int, f []any, now time.Time) {
	if m.ended[to] {
		return
	}
	if len(f) != deadFields {
		m.odd = true
		return
	}
	a, v, ok := m.pair(f[attacker], f[victim])
	if !ok {
		return
	}
	if self, _ := f[killedSelf].(bool); self {
		m.odd = true
		return
	}
	k := m.find(a, v, to, now, func(k *kill) map[int]bool { return k.detailed })
	k.creature, _ = f[attackerBOW].(bool)
	mine, _ := f[isAttacker].(bool)
	if k.fromAttacker && !mine { // the attacker's copy already said everything
		return
	}
	var sum float64
	for _, i := range []int{revengeScore, seriesScore, rankScore, jackScore} {
		x, ok := number(f[i])
		if !ok {
			m.odd = true
			return
		}
		sum += x
	}
	base, ok := number(f[scoreOri])
	if !mine {
		series, _ := number(f[attackerSeries])
		kind, _ := number(f[attackerType])
		base, ok = killScore(k.creature, int(kind), int(series))
	}
	if !ok {
		m.odd = true
		return
	}
	// The game keeps whole points: it drops the fraction of each kill, not of the sum (14.4 and 16.8 make 30).
	k.points, k.known, k.fromAttacker = int(base+sum+.001), true, mine
}

// killScore is the kill itself, which the victim is not told: 10, doubled for a survivor or by the rank of the
// creature, and 20% more for each kill in a row, up to double. Only needed when the host is the attacker.
func killScore(creature bool, kind, series int) (float64, bool) {
	rate := 2.0
	if creature {
		switch kind {
		case 9103:
			rate = 1
		case 9102, 9104, 9106:
			rate = 1.2
		case 9101, 9105:
			rate = 1.3
		default:
			return 0, false
		}
	}
	if series < 1 {
		return 0, false
	}
	return 10 * rate * (1 + .2*float64(min(series, 6)-1)), true
}

// Result is the table so far. The end reaches each player in a packet of its own: ask a couple of seconds after Done.
func (m *Match) Result() Result {
	done := len(m.ended) > 0
	r := Result{Done: done, Exact: done && m.listed && !m.odd}
	var p [Slots]Player
	var in [Slots]bool
	for i := range p {
		p[i].Slot, p[i].Online = i, m.online[i]
		in[i] = m.online[i]
	}
	for _, k := range m.kills {
		in[k.attacker], in[k.victim] = true, true
		if !k.known || len(k.told) == 0 {
			r.Exact = false
		}
		a, v := &p[k.attacker], &p[k.victim]
		a.Points += k.points
		v.Points = max(0, v.Points-deathLoss)
		v.Deaths++
		if k.creature {
			a.CreatureKills++
		} else {
			a.HumanKills++
		}
	}
	for i := range p {
		if in[i] {
			r.Players = append(r.Players, p[i])
		}
	}
	sort.SliceStable(r.Players, func(i, j int) bool { return r.Players[i].Points > r.Players[j].Points })
	for i := range r.Players {
		r.Players[i].Place = i + 1
		if i > 0 && r.Players[i].Points == r.Players[i-1].Points {
			r.Players[i].Place = r.Players[i-1].Place
		}
	}
	return r
}
