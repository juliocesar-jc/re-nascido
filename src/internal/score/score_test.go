package score

import (
	"encoding/hex"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"renascido/internal/msgpack"
	"renascido/internal/wire"
)

const host = 0x01000001

type said struct {
	ms   int
	data []byte
}

func lines(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var r []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l = strings.TrimSpace(l); l != "" && l[0] != '#' {
			r = append(r, l)
		}
	}
	return r
}

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func recorded(t *testing.T, name string) (r []said) {
	for _, l := range lines(t, name) {
		ms, data, _ := strings.Cut(l, " ")
		n, err := strconv.Atoi(ms)
		if err != nil {
			t.Fatal(err)
		}
		r = append(r, said{n, unhex(t, data)})
	}
	return r
}

// table is a match fed through the same packets the server relays.
type table struct {
	*Match
	seq   map[uint32]uint32
	start time.Time
}

func newTable() *table { return &table{New(host), map[uint32]uint32{}, time.Unix(1700000000, 0)} }

func (m *table) tell(from, to uint32, ms int, data []byte) {
	m.seq[to]++
	n := m.seq[to]
	body := wire.DataPacket(from, to, n, byte(n), 0, []wire.Msg{{Flags: 0x31, Data: wire.LZLiteral(data)}})
	m.Packet(from, to, body, m.start.Add(time.Duration(ms)*time.Millisecond))
}

func line(r Result, slot int) Player {
	for _, p := range r.Players {
		if p.Slot == slot {
			return p
		}
	}
	return Player{Slot: -1}
}

// The results screen of this match said 36 points for this player.
func TestOneMinuteMatch(t *testing.T) {
	m := newTable()
	for _, x := range recorded(t, "one-minute.txt") {
		m.tell(host, 1, x.ms, x.data)
	}
	r := m.Result()
	p := line(r, 1)
	if p.Points != 36 || p.CreatureKills != 1 || p.HumanKills != 0 || p.Deaths != 2 || !p.Online {
		t.Errorf("slot 1: %+v", p)
	}
	if !r.Done || r.Exact { // only one player's packets were kept, so the others' points are missing
		t.Errorf("done %v exact %v", r.Done, r.Exact)
	}
}

// The photos of this match show the clock and this player's points.
func TestSevenMinuteMatch(t *testing.T) {
	all := recorded(t, "seven-minutes.txt")
	end := all[len(all)-1].ms
	for _, photo := range []struct{ left, points int }{{5*60 + 25, 20}, {3*60 + 46, 113}, {3*60 + 14, 138},
		{2*60 + 41, 186}, {2*60 + 9, 186}, {60 + 4, 214}, {31, 214}} {
		m := newTable()
		for _, x := range all {
			if x.ms <= end-photo.left*1000 {
				m.tell(host, 1, x.ms, x.data)
			}
		}
		if p := line(m.Result(), 1); p.Points != photo.points {
			t.Errorf("%d s left: %d points, the photo shows %d", photo.left, p.Points, photo.points)
		}
	}
}

func fields(t *testing.T, data []byte) []any {
	t.Helper()
	v, _, err := msgpack.Decode(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	return v.([]any)[2:]
}

// The rule used when the host is the attacker gives what the host itself told, in every record.
func TestKillScoreRule(t *testing.T) {
	checked := 0
	for _, l := range lines(t, "details.txt") {
		f := fields(t, unhex(t, l))
		if f[isAttacker] != true {
			if x, _ := number(f[scoreOri]); x != -deathLoss {
				t.Errorf("a death cost %v", x)
			}
			continue
		}
		creature := f[attackerBOW].(bool)
		kind, _ := number(f[attackerType])
		series, _ := number(f[attackerSeries])
		want, _ := number(f[scoreOri])
		if got, ok := killScore(creature, int(kind), int(series)); !ok || math.Abs(got-want) > .001 {
			t.Errorf("creature %v type %v series %v: %v, the host said %v", creature, kind, series, got, want)
		}
		checked++
	}
	if checked < 25 {
		t.Errorf("only %d kills checked", checked)
	}
}

// made builds the details of a made-up kill.
func made(toAttacker bool, a, v int, base float32, extra float32) []byte {
	f := make([]any, 2+deadFields)
	for i := range f {
		f[i] = 0
	}
	f[0], f[1] = uint32(rpc), uint32(dead)
	g := f[2:]
	for _, i := range []int{2, 5, 6, 12, 15, 19, 20, 21} {
		g[i] = false
	}
	g[isAttacker], g[attacker], g[victim], g[attackerSeries], g[attackerType] = toAttacker, a, v, 1, 5
	g[scoreOri], g[revengeScore] = base, extra
	if !toAttacker {
		g[scoreOri] = float32(-deathLoss)
	}
	return pack(f)
}

func pack(f []any) []byte {
	b := []byte{0xdc, 0, byte(len(f))}
	for _, x := range f {
		switch n := x.(type) {
		case uint32:
			b = append(b, 0xce, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
		case float32:
			u := math.Float32bits(n)
			b = append(b, 0xca, byte(u>>24), byte(u>>16), byte(u>>8), byte(u))
		default:
			b = append(b, msgpack.Marshal(x)...)
		}
	}
	return b
}

func fell(a, v int) []byte {
	return pack([]any{uint32(rpc), uint32(broadcast), a, v, false, true, 1280})
}

var (
	overMsg = pack([]any{uint32(rpc), uint32(toResult), true, false})
	stay    = []byte{0x93, 0xce, 0x6e, 0x51, 0x8f, 0x98, 0xce, 0x2e, 0xa2, 0xd0, 0x6e, 0x93, 0xc3, 0xc3, 0xc2}
)

// Three people, one of them the host: its own kill is known from the victim alone, and each kill counts once however
// many copies of it go by.
func TestHostAndGuests(t *testing.T) {
	m := newTable()
	both := func(ms int, data []byte) { m.tell(host, 11, ms, data); m.tell(host, 12, ms, data) }
	both(0, fell(0, 1)) // the host kills slot 1
	m.tell(host, 11, 1, made(false, 0, 1, 0, 0))
	both(9000, fell(1, 2)) // slot 1 kills slot 2, and it is revenge
	m.tell(host, 12, 9000, made(false, 1, 2, 0, 20))
	m.tell(host, 11, 9001, made(true, 1, 2, 20, 20))
	both(20000, fell(0, 1)) // the host again
	m.tell(host, 11, 20000, made(false, 0, 1, 0, 0))
	both(30000, overMsg)
	both(30000, stay)
	r := m.Result()
	if !r.Done || !r.Exact || len(r.Players) != 3 {
		t.Fatalf("%+v", r)
	}
	for i, want := range []struct{ slot, place, points, kills, deaths int }{{0, 1, 40, 2, 0}, {1, 2, 35, 1, 2}, {2, 3, 0, 0, 1}} {
		if p := r.Players[i]; p.Slot != want.slot || p.Place != want.place || p.Points != want.points || p.HumanKills != want.kills || p.Deaths != want.deaths {
			t.Errorf("line %d: %+v", i, p)
		}
	}
	if !r.Players[0].Online || r.Players[2].Online { // slot 2 had left
		t.Error("who was online")
	}
}

// A match in the game showed 86 for a player whose three kills, added up with their fractions, gave 87.
func TestEachKillLosesItsFraction(t *testing.T) {
	m := newTable()
	for i, base := range []float32{12, 14.4, 16.8} {
		m.tell(host, 11, i*10000, fell(1, 2))
		m.tell(host, 11, i*10000, made(true, 1, 2, base, 0))
	}
	if p := line(m.Result(), 1); p.Points != 42 {
		t.Errorf("%d points, not 42", p.Points)
	}
}

func TestAGuestCannotMakePointsUp(t *testing.T) {
	m := newTable()
	m.tell(11, 12, 0, fell(1, 2))
	m.tell(11, 12, 0, made(true, 1, 2, 20, 20))
	if r := m.Result(); len(r.Players) != 0 {
		t.Errorf("%+v", r)
	}
}

func TestMissingDetailsAreNotExact(t *testing.T) {
	m := newTable()
	m.tell(host, 11, 0, fell(1, 2))
	m.tell(host, 11, 10, overMsg)
	m.tell(host, 11, 10, stay)
	if r := m.Result(); !r.Done || r.Exact {
		t.Errorf("%+v", r)
	}
}

func TestSlotGivenByTheHost(t *testing.T) {
	m := New(host)
	body := append(make([]byte, 12), 0, 1, 0, 3, 1, 2, 4)
	body[0], body[1] = 3, 1
	m.Packet(host, 11, body, time.Time{})
	if m.Slot(11) != 4 || m.Slot(12) != -1 {
		t.Error(m.Slot(11), m.Slot(12))
	}
}

func FuzzMessage(f *testing.F) {
	f.Add(fell(1, 2))
	f.Add(made(true, 1, 2, 20, 0))
	f.Add(stay)
	f.Fuzz(func(t *testing.T, b []byte) {
		m := New(host)
		m.message(1, b, time.Time{})
		m.Result()
	})
}
