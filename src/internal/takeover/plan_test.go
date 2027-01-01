package takeover

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"renascido/internal/direct"
)

// signs is a door.Key without the file.
type signs struct{ ed25519.PrivateKey }

func (k signs) ID() string              { return hex.EncodeToString(k.Public().(ed25519.PublicKey)) }
func (k signs) Sign(text []byte) []byte { return ed25519.Sign(k.PrivateKey, text) }

type someone struct {
	me  signs
	box *ecdh.PrivateKey
	Member
}

func newOne() someone {
	_, me, _ := ed25519.GenerateKey(nil)
	box, _ := ecdh.X25519().GenerateKey(rand.Reader)
	return someone{signs{me}, box, Member{ID: signs{me}.ID(), Box: box.PublicKey().Bytes()}}
}

// planOf is a plan by the first one, who is followed by the next three.
func planOf(all ...someone) *Plan {
	p := &Plan{Party: random(16), Term: 1, Serial: 1, Seed: random(16), Host: all[0].ID}
	for i, o := range all {
		if p.Members = append(p.Members, o.Member); i > 0 && i <= maxNext {
			p.Next = append(p.Next, o.ID)
		}
	}
	return p
}

func TestPlan(t *testing.T) {
	h, a, b, evil := newOne(), newOne(), newOne(), newOne()
	p := planOf(h, a, b)
	p.Rules = json.RawMessage(`{"bots":2}`)
	got, err := open(p.seal(h.me), a.ID)
	if err != nil || got.Host != h.ID || len(got.Members) != 3 || string(got.Rules) != `{"bots":2}` || !slices.Equal(got.Next, []string{a.ID, b.ID}) {
		t.Fatal(got, err)
	}
	if _, err := open(p.seal(h.me), evil.ID); err == nil {
		t.Error("a plan for others")
	}
	if _, err := open(p.seal(evil.me), a.ID); err == nil {
		t.Error("signed by someone else")
	}
	raw := p.seal(h.me)
	raw[len(raw)-3] ^= 1
	if _, err := open(raw, a.ID); err == nil {
		t.Error("changed on the way")
	}
	for name, spoil := range map[string]func(*Plan){
		"twice":      func(p *Plan) { p.Members = append(p.Members, p.Members[1]) },
		"stranger":   func(p *Plan) { p.Next = []string{evil.ID} },
		"host next":  func(p *Plan) { p.Next = []string{h.ID} },
		"next twice": func(p *Plan) { p.Next = []string{a.ID, a.ID} },
		"sent out":   func(p *Plan) { p.Out = [][]byte{p.out(b.ID)} },
		"no box":     func(p *Plan) { p.Members[1].Box = nil },
		"big rules":  func(p *Plan) { p.Rules = json.RawMessage(`"` + strings.Repeat("x", maxRules) + `"`) },
		"no seed":    func(p *Plan) { p.Seed = nil },
	} {
		q := *p
		q.Members = slices.Clone(p.Members)
		spoil(&q)
		if _, err := open(q.seal(h.me), a.ID); err == nil {
			t.Error("accepted:", name)
		}
	}
	next := func(change func(*Plan)) error { q := *p; q.Serial++; change(&q); return q.after(p) }
	if next(func(*Plan) {}) != nil || next(func(q *Plan) { q.Term, q.Host, q.Serial = 2, a.ID, 1 }) != nil {
		t.Error("a good one refused")
	}
	if next(func(q *Plan) { q.Serial = 1 }) == nil || next(func(q *Plan) { q.Term, q.Host = 2, evil.ID }) == nil ||
		next(func(q *Plan) { q.Host = a.ID }) == nil || next(func(q *Plan) { q.Term = 0 }) == nil || next(func(q *Plan) { q.Party = random(16) }) == nil {
		t.Error("a bad one taken")
	}
	// the biggest there can be still fits
	var many []someone
	for range maxMembers {
		many = append(many, newOne())
	}
	big := planOf(many...)
	for range maxOut {
		big.Out = append(big.Out, big.out(newOne().ID))
	}
	big.Rules = json.RawMessage(`"` + strings.Repeat("x", maxRules-2) + `"`)
	if _, err := open(big.seal(many[0].me), many[1].ID); err != nil {
		t.Error("the biggest:", len(big.seal(many[0].me)), err)
	}
}

func TestOrder(t *testing.T) {
	hard, easy, open := Net{Hard: true}, Net{}, Net{Hard: true, Opened: true}
	for _, c := range []struct {
		name, heir, trusted, want string
		nets                      []Net
		pings                     []int
		no                        int // the first who does not want to, from 1
	}{
		{"ping", "", "ABC", "BCA", []Net{easy, easy, easy}, []int{30, 10, 20}, 0},
		{"heir", "A", "ABC", "ABC", []Net{easy, easy, easy}, []int{30, 10, 20}, 0},
		{"hard last", "", "ABC", "CAB", []Net{easy, hard, easy}, []int{30, 10, 20}, 0},
		{"open first", "", "ABC", "CAB", []Net{easy, easy, open}, []int{30, 40, 90}, 0},
		{"a hard heir that reaches all", "B", "ABC", "BCA", []Net{easy, hard, easy}, []int{30, 10, 20}, 0},
		{"a hard heir that does not", "A", "ABC", "CAB", []Net{hard, hard, easy}, []int{30, 10, 20}, 0},
		{"both hard, with IPv6", "A", "ABC", "ACB", []Net{{Hard: true, IPv6: true}, {Hard: true, IPv6: true}, easy}, []int{30, 10, 20}, 0},
		{"only who is known", "", "A", "A", []Net{easy, easy, easy}, []int{30, 10, 20}, 0},
		{"the heir nobody knew", "C", "A", "CA", []Net{easy, easy, easy}, []int{30, 10, 20}, 0},
		{"nobody known", "", "", "", []Net{easy, easy, easy}, []int{30, 10, 20}, 0},
		{"who does not want to", "A", "ABC", "BC", []Net{easy, easy, easy}, []int{30, 10, 20}, 1},
	} {
		var all []one
		for i, n := range c.nets {
			all = append(all, one{string(rune('A' + i)), n, c.pings[i], i == c.no-1})
		}
		if got := strings.Join(order(all, c.heir, func(id string) bool { return strings.Contains(c.trusted, id) }), ""); got != c.want {
			t.Error(c.name, got, "want", c.want)
		}
	}
}

// However often a guest says something else of their PC, it is one new plan a second, and the last word counts.
func TestAboutEach(t *testing.T) {
	h, a := newOne(), newOne()
	p := &Person{Me: h.me, Side: func(bool) direct.Side { return direct.Side{} }}
	if err := p.Ready(); err != nil {
		t.Fatal(err)
	}
	g := p.NewGroup()
	began := time.Now()
	for i := range 100 {
		b, _ := json.Marshal(about{a.Box, Net{Hard: i%2 == 0}, i == 99})
		if err := g.Met(a.ID, b, func() bool { return true }); err != nil {
			t.Fatal(err)
		}
		time.Sleep(15 * time.Millisecond)
	}
	time.Sleep(aboutEach + 200*time.Millisecond)
	if most := 3 + int(time.Since(began)/aboutEach); g.Plan().Serial > most {
		t.Error(g.Plan().Serial, "plans, and not", most)
	}
	if !g.Refuses(a.ID) || len(g.Plan().Next) != 0 {
		t.Error("the last word was lost")
	}
}

// Each pair has its own place, the same seen from both sides, and nobody else can work it out.
func TestPlace(t *testing.T) {
	h, a, b, k := newOne(), newOne(), newOne(), newOne()
	old := planOf(h, a, b, k)
	now := *old // K was sent out
	now.Serial, now.Members, now.Next, now.Out = 2, old.Members[:3], []string{a.ID, b.ID}, [][]byte{old.out(k.ID)}
	at := func(p *Plan, box *ecdh.PrivateKey, host, guest, me string) string {
		m, err := p.secret(box, host, guest, me)
		if err != nil {
			return "none"
		}
		return fmt.Sprintf("%x", m)
	}
	ab := at(&now, a.box, a.ID, b.ID, a.ID)
	if ab != at(&now, b.box, a.ID, b.ID, b.ID) || ab != at(old, b.box, a.ID, b.ID, b.ID) {
		t.Error("the two do not meet")
	}
	for name, other := range map[string]string{
		"the other way": at(&now, a.box, b.ID, a.ID, a.ID), "with the host": at(&now, a.box, a.ID, h.ID, a.ID),
		"K, as if they were B": at(old, k.box, a.ID, b.ID, b.ID), "K's own": at(old, k.box, a.ID, k.ID, k.ID),
	} {
		if other == ab {
			t.Error("the same place:", name)
		}
	}
	if !now.Barred(k.ID) || now.Barred(b.ID) || strings.Contains(string(now.seal(h.me)), k.ID) {
		t.Error("who was sent out")
	}
	if at(&now, a.box, a.ID, k.ID, a.ID) != "none" {
		t.Error("a place for who was sent out")
	}
}
