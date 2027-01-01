// Package takeover puts a group back together when who hosts is gone: the launcher of another person becomes the host
// and the others find it by themselves. The match that was going on is lost.
//
// While the server is alive the host gives everyone a Plan: who may be in the group, and who hosts next, in order. When
// the host goes silent each launcher follows the plan alone (see Turns): the first successor waits for the others in
// places of the public board that only the two people of each pair can find, and the others look for it there. If it does
// not gather enough people in its turn, the next one does.
//
//   - A PC looks for one successor at a time, and only that one learns where it is.
//   - Who may come in is decided by the keys in the plan of who is hosting, not by knowing a secret: the plan of someone
//     who was sent out opens no door.
//   - Nobody hosts for good without more than half of the group (see Turns), so two servers do not come out of one.
//   - A server closed on purpose ends the group. Only silence, or a host who asks the others to go on, starts this.
package takeover

import (
	"bytes"
	"cmp"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"

	"renascido/internal/direct"
)

const (
	maxMembers = 16
	maxNext    = 3 // successors: each one that is not there costs a turn
	maxOut     = 32
	maxRules   = 1024
	maxPlan    = 8 << 10
)

// Net is how well a PC's internet accepts connections (see direct.NAT).
type Net struct {
	Hard   bool `json:"h,omitempty"`
	IPv6   bool `json:"6,omitempty"`
	Opened bool `json:"o,omitempty"`
}

// NetOf takes what matters here from what direct found out.
func NetOf(n direct.NAT) Net {
	return Net{Hard: n.Hard || !n.Any && !n.Opened, IPv6: n.IPv6, Opened: n.Opened}
}

// reaches tells whether two PCs are expected to get a direct link.
func (n Net) reaches(o Net) bool {
	return !n.Hard || !o.Hard || n.Opened || o.Opened || n.IPv6 && o.IPv6
}

// Signer is the key of a person, as door.Key.
type Signer interface {
	ID() string // the public half, in hex
	Sign(text []byte) []byte
}

// Member is one person of the group. Everyone sees who is in a server, so this tells nothing new of them.
type Member struct {
	ID  string `json:"i"`
	Box []byte `json:"b"` // another key, made for this group only: see Plan.place
}

// Plan is what everyone follows. It holds no secret, and says nothing of anyone's PC or internet.
type Plan struct {
	Party  []byte `json:"g"` // the same for as long as the group lasts, whoever hosts
	Term   int    `json:"t"` // one more each time someone takes over
	Serial int    `json:"s"` // one more at each change in a term
	// Seed makes the places of the board. It changes when people come back after a long silence, so that what a takeover
	// that came to nothing left there confuses nobody.
	Seed    []byte   `json:"d"`
	Host    string   `json:"h"`
	Members []Member `json:"m"`           // the host too
	Next    []string `json:"n,omitempty"` // successors, in order
	Out     [][]byte `json:"o,omitempty"` // sent out: the next host does not let them in either. See Barred
	// Rules is what the launcher wants the next server to begin with. It means nothing here.
	Rules json.RawMessage `json:"r,omitempty"`
}

var (
	errPlan = errors.New("takeover: not a valid plan")
	errOld  = errors.New("takeover: not newer than the plan already here")
)

const planMark = "RE-NASCIDO takeover plan v1\n"

// seal signs a plan: the signature and then the text it covers.
func (p *Plan) seal(me Signer) []byte {
	b, _ := json.Marshal(p)
	return append(me.Sign(append([]byte(planMark), b...)), b...)
}

// out is how someone who was sent out is named: only who already knows their key recognises them.
func (p *Plan) out(id string) []byte {
	h := sha256.Sum256(slices.Concat([]byte("RE-NASCIDO takeover out v1\n"), p.Party, []byte(id)))
	return h[:8]
}

// Barred tells whether a host of this group sent someone out.
func (p *Plan) Barred(id string) bool {
	return slices.ContainsFunc(p.Out, func(b []byte) bool { return bytes.Equal(b, p.out(id)) })
}

func keyOf(id string) (ed25519.PublicKey, bool) {
	b, err := hex.DecodeString(id)
	return b, err == nil && len(b) == ed25519.PublicKeySize && hex.EncodeToString(b) == id
}

// open reads a plan signed by the host it names, for me.
func open(b []byte, me string) (*Plan, error) {
	if len(b) <= ed25519.SignatureSize || len(b) > maxPlan {
		return nil, errPlan
	}
	sig, text := b[:ed25519.SignatureSize], b[ed25519.SignatureSize:]
	p := &Plan{}
	if json.Unmarshal(text, p) != nil {
		return nil, errPlan
	}
	key, ok := keyOf(p.Host)
	if !ok || !ed25519.Verify(key, append([]byte(planMark), text...), sig) {
		return nil, errPlan
	}
	if len(p.Party) != 16 || len(p.Seed) != 16 || p.Term < 1 || p.Serial < 1 || len(p.Members) > maxMembers || len(p.Next) > maxNext ||
		len(p.Out) > maxOut || len(p.Rules) > maxRules || p.member(me) == nil || p.member(p.Host) == nil {
		return nil, errPlan
	}
	seen := map[string]bool{}
	for _, m := range p.Members {
		if _, ok := keyOf(m.ID); !ok || seen[m.ID] || len(m.Box) != 32 || p.Barred(m.ID) {
			return nil, errPlan
		}
		seen[m.ID] = true
	}
	for i, id := range p.Next {
		if !seen[id] || id == p.Host || slices.Contains(p.Next[:i], id) {
			return nil, errPlan
		}
	}
	return p, nil
}

// after tells whether n may take the place of p: a change by the same host, or the first plan of a successor p named.
func (n *Plan) after(p *Plan) error {
	switch {
	case !slices.Equal(n.Party, p.Party):
		return errPlan
	case n.Term == p.Term && n.Host == p.Host && n.Serial > p.Serial:
		return nil
	case n.Term > p.Term && slices.Contains(p.Next, n.Host):
		return nil
	case n.Term > p.Term || n.Term == p.Term && n.Host != p.Host:
		return errPlan
	}
	return errOld
}

func (p *Plan) member(id string) *Member {
	if i := slices.IndexFunc(p.Members, func(m Member) bool { return m.ID == id }); i >= 0 {
		return &p.Members[i]
	}
	return nil
}

// place is where host and guest meet, if host takes over (see secret).
func (p *Plan) place(box *ecdh.PrivateKey, host, guest, me string) (*direct.Meeting, error) {
	k, err := p.secret(box, host, guest, me)
	if err != nil {
		return nil, err
	}
	return direct.SecretMeeting(k), nil
}

// secret makes the place of a pair. Only those two can work it out, from the keys in Member.Box: whoever is not one of
// them can neither find the place nor read an address in it, and that includes the others in the group and who was sent
// out of it. It is also the same for two people whose plans are not equally new.
func (p *Plan) secret(box *ecdh.PrivateKey, host, guest, me string) ([]byte, error) {
	other := host
	if host == me {
		other = guest
	}
	m := p.member(other)
	if m == nil {
		return nil, errPlan
	}
	pub, err := ecdh.X25519().NewPublicKey(m.Box)
	if err != nil {
		return nil, err
	}
	secret, err := box.ECDH(pub)
	if err != nil {
		return nil, err
	}
	return hkdf.Key(sha256.New, secret, slices.Concat(p.Party, p.Seed), "RE-NASCIDO takeover v1 "+host+" "+guest, 32)
}

// one is someone who may be a successor, as the host knows them. Only the order that comes out of it is told.
type one struct {
	id   string
	net  Net
	ping int // to the host, in ms
	no   bool
}

// order chooses the successors among who the host trusts and its heir, and who did not say no: who reaches the most people, then the heir, then
// whose router is open or easy, then who is nearer. The heir does not go before someone who reaches more, because whoever
// they cannot reach would be left out.
func order(all []one, heir string, trust func(id string) bool) []string {
	misses, class := map[string]int{}, map[string]int{}
	var r []one
	for _, m := range all {
		if m.no || m.id != heir && !trust(m.id) {
			continue
		}
		for _, x := range all {
			if x.id != m.id && !m.net.reaches(x.net) {
				misses[m.id]++
			}
		}
		switch {
		case m.id == heir:
			class[m.id] = -1
		case m.net.Opened:
		case m.net.Hard:
			class[m.id] = 2
		default:
			class[m.id] = 1
		}
		r = append(r, m)
	}
	slices.SortFunc(r, func(a, b one) int {
		return cmp.Or(cmp.Compare(misses[a.id], misses[b.id]), cmp.Compare(class[a.id], class[b.id]), cmp.Compare(a.ping, b.ping), cmp.Compare(a.id, b.id))
	})
	var ids []string
	for _, o := range r[:min(len(r), maxNext)] {
		ids = append(ids, o.id)
	}
	return ids
}

func random(n int) []byte { b := make([]byte, n); rand.Read(b); return b }
