package direct

import (
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// One short code serves a whole group. The code leads to a row of places on the board, each with room for one invitation
// and one answer. Who hosts keeps an invitation in the first free one; as soon as somebody answers, it notes there whom
// it was for and puts another in the next. Who joins takes the first that is free. When two take the same one at once,
// the note of who hosts says which of them it was, and the other goes on to the next. The places are used again, in turns.
//
// Where the PCs are is only said in the boxes of sealed.go, and the one of who hosts only after a yes.

const (
	lookAhead   = 4                // places read at a time
	sayAgain    = 6 * time.Second  // a yes, while they do not come
	noteLasts   = 20 * time.Minute // the board forgets a note in about 2 hours
	pollSoon    = 1500 * time.Millisecond
	pollLater   = 5 * time.Second // after pollPatient without anyone
	pollPatient = 10 * time.Minute
)

// Changed by the tests.
var (
	places = 24
	rest   = 3 * time.Minute // before a place that was used is used again
	// Who waits for a yes writes their note again all the time. Who stopped is gone.
	renewEach = 45 * time.Second
	renewLook = 20 * time.Second
	renewGone = 150 * time.Second
	findFor   = 25 * time.Second // looking for the invitation
	findMore  = 60 * time.Second // the same, for who saw one and somebody else was faster: the server is there
	joinFor   = 75 * time.Second // from the yes to the link
	stuckFor  = 40 * time.Second // without a box to leave the request in
	hardFor   = 25 * time.Second // joinFor, when both routers are hard: what there is left to try answers soon or never
	silentFor = 8 * time.Second  // without a word from anybody on the board
	// seenFor is how long who joins waits for who hosts to note that the request is there. Their launcher does it by itself
	// and at once, long before the person says yes. An invitation stays on the board for hours after a PC that was turned off.
	seenFor = 75 * time.Second
)

var (
	ErrNoInvite = errors.New("Não achei nenhum jogo com esse código. Confira o código e se o servidor ainda está aberto")
	ErrRefused  = errors.New("O pedido não foi aceito")
	ErrClosed   = errors.New("O servidor desse código já foi fechado")
	ErrNoWay    = errors.New("Vocês se acharam, mas a internet de vocês não deixou os dois PCs se ligarem direto")
	// ErrBothHard is ErrNoWay when it is known why: the routers of both use another port for each destination.
	ErrBothHard = fmt.Errorf("%w", ErrNoWay)
	ErrBoard    = errors.New("O quadro público não respondeu. Confira se este PC está com internet")
	ErrAway     = errors.New("Achei esse servidor, mas o PC de quem hospeda não responde. Ele deve ter sido desligado ou ficado sem internet")
	ErrFull     = errors.New("Muita gente usou esse código agora há pouco. Espere uns minutos e tente de novo")
	ErrPassword = errors.New("Esse servidor tem senha")
	ErrOther    = errors.New("Esse código agora é do servidor de outra pessoa")
	ErrSpoiled  = errors.New("Alguém bloqueou a entrada desse servidor. Espere um minuto e tente de novo, com a lista atualizada ou com um código novo")
)

// Side is what each of the two brings.
type Side struct {
	Name  string
	Me    ed25519.PrivateKey                   // nil = says only a name
	Link  func(context.Context) (*Link, error) // a new one, that already knows its addresses
	Board func() (*DHT, error)
	// Needs tells, on the side of who hosts, whether who joins has to prove a password. nil = no.
	Needs func() bool
	// Prove makes, on the side of who joins, the proof of the password for this server. nil = they know none, and Join
	// ends with ErrPassword when it takes one.
	Prove func(who Found, text []byte) ([]byte, error)
	// Expect is the key of who has to be hosting. "" = anybody with the code, or the owner of the door.
	Expect string
	// Worn is called once, on the side of who hosts, when a door has no place left for now or somebody keeps filling it with
	// rubbish: it is time to open another. This one goes on.
	Worn func()
	// Spoiled is called once, on the side of who hosts, when somebody made a place of a code that is not of a door impossible
	// to write in: only another code is sure to work. This one goes on with what is left, or Host ends with ErrSpoiled.
	Spoiled func()
}

// tag names a code in a note.
func (c Code) tag() string { return hex.EncodeToString(c.Key[:8]) }

func (m *Meeting) place(n int) *Meeting {
	k, _ := pbkdf2.Key(sha256.New, string(m.k), []byte("RE-NASCIDO place "+strconv.Itoa(n)), 1, 96)
	p := meetingFrom(k)
	p.owner = m.owner
	return p
}

func (m *Meeting) signed(host bool, c Card) []byte {
	return []byte("RE-NASCIDO card v2\n" + hex.EncodeToString(m.key(host).Public().(ed25519.PublicKey)) + "\n" + c.Code + "\n" + strconv.FormatBool(c.Pass) + "\n" + c.Name)
}

func (m *Meeting) card(host bool, s Side, code string) Card {
	c := Card{Code: code, Name: s.Name, Pass: host && s.Needs != nil && s.Needs()}
	if s.Me != nil {
		c.ID = hex.EncodeToString(s.Me.Public().(ed25519.PublicKey))
		c.Sig = ed25519.Sign(s.Me, m.signed(host, c))
	}
	return c
}

// who is the key of the person who wrote a card, "" if it does not prove one.
func (m *Meeting) who(host bool, c Card) string {
	if k, err := hex.DecodeString(c.ID); err == nil && len(k) == ed25519.PublicKeySize && ed25519.Verify(k, m.signed(host, c), c.Sig) {
		return c.ID
	}
	return ""
}

// Request is somebody who used the code and waits for a yes.
type Request struct {
	Name string
	ID   string // their key, "" = they proved none
	Link *Link
	// Proof is what they sent to show that they know the password, nil = nothing, and Text what it is about.
	Proof, Text []byte
	// Gone is closed when they stopped waiting, or asked again in another place: there is nobody to answer to. Link is
	// closed then too. nil = never.
	Gone <-chan struct{}

	code Code
	say  func(yes bool, v Verdict)
}

// NewRequest is for who meets people in another way than a Meeting. code is their answer, and say tells them a yes or
// a no.
func NewRequest(name, id string, l *Link, code Code, proof, text []byte, say func(yes bool, v Verdict)) *Request {
	return &Request{Name: name, ID: id, Link: l, Proof: proof, Text: text, code: code, say: say}
}

// Accept lets them in: only now they learn where this PC is. Link has to be ready to be used (see Serve).
func (r *Request) Accept() error {
	r.say(true, Verdict{})
	return r.Link.Connect(r.code)
}

func (r *Request) Refuse() { r.Deny(Verdict{}) }

// Deny is Refuse with the reason.
func (r *Request) Deny(v Verdict) {
	r.say(false, v)
	r.Link.Close()
}

// spot is what became of one place.
type spot struct {
	card   Card // what is there now
	said   time.Time
	used   time.Time        // when somebody took it
	waits  *Link            // of who has no answer yet
	tags   map[string]int64 // of the answers that were there, and the number of the note. 0 = of no use
	closed bool             // it is being used again: card is of the past
	told   int              // how many times card changed
	idle   chan struct{}    // of who is writing it, closed when they end. nil = nobody
}

// Host keeps an invitation on the board until ctx ends, and calls came for each person who takes one. ready is called
// when the code works. An error means that it does not. The links of who got no answer are closed with it.
func (m *Meeting) Host(ctx context.Context, s Side, ready func(), came func(*Request)) error {
	if m.owner != nil && (s.Me == nil || !m.owner.Equal(s.Me.Public())) {
		return ErrOther
	}
	d, err := s.Board()
	if err != nil {
		return err
	}
	leave := func(ctx context.Context, at *Meeting, c Card) error {
		if at.owner != nil {
			return at.leave(ctx, d, s.Me, at.salt(), c)
		}
		return at.Leave(ctx, d, true, c)
	}
	worn := sync.OnceFunc(func() {
		if s.Worn != nil && m.owner != nil {
			s.Worn()
		}
	})
	spoil := sync.OnceFunc(func() {
		if s.Spoiled != nil && m.owner == nil {
			s.Spoiled()
		}
	})
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		spots  = make([]*spot, places)
		asking = map[string]func(no bool){} // by key: takes away the request of theirs that waits
	)
	defer d.Close()
	defer wg.Wait()
	// tell leaves a note in a place, and tries again if it did not get there. Each place has one writer at a time, which
	// goes on until the last thing told is what it left: with two, the older note could land last.
	over := false
	tell := func(n int, x *spot, c Card) {
		mu.Lock()
		defer mu.Unlock()
		if over {
			return
		}
		x.card, x.said = c, time.Now()
		x.told++
		if x.idle != nil {
			return
		}
		idle := make(chan struct{})
		x.idle = idle
		wg.Go(func() {
			defer close(idle)
			at := m.place(n)
			for failed := 0; ; {
				mu.Lock()
				if x.closed || ctx.Err() != nil {
					x.idle = nil
					mu.Unlock()
					return
				}
				now, told := x.card, x.told
				mu.Unlock()
				err := leave(ctx, at, now)
				if errors.Is(err, errStuck) {
					spoil()
				}
				ok := err == nil
				if failed++; ok {
					failed = 0
				}
				mu.Lock()
				if x.told == told && (ok || failed == 3) {
					x.idle = nil
					mu.Unlock()
					return
				}
				mu.Unlock()
			}
		})
	}
	goodbye := func(at ...int) {
		mu.Lock()
		over = true
		for i, x := range spots {
			if x != nil && x.waits != nil {
				x.waits.Close()
				at = append(at, i)
			}
		}
		mu.Unlock()
		wg.Wait() // no writer is left to write over it
		c, done := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer done()
		for _, i := range at {
			wg.Go(func() { leave(c, m.place(i), Card{End: true}) })
		}
		wg.Wait()
	}
	works := false
	for n := 0; ; n = (n + 1) % places {
		mu.Lock()
		old := spots[n]
		busy, rested := false, time.Duration(0)
		if old != nil {
			busy, rested = old.waits != nil, time.Until(old.used.Add(rest))
		}
		mu.Unlock()
		if busy {
			rested = pollSoon / 24
		}
		if rested > 0 {
			worn()
		}
		if rested > 0 && !pause(ctx, rested) {
			goodbye()
			return nil
		}
		if busy {
			continue
		}
		link, err := s.Link(ctx)
		if err != nil {
			return err
		}
		x := &spot{tags: map[string]int64{}}
		if old != nil {
			mu.Lock()
			old.closed, x.tags = true, old.tags
			idle := old.idle
			mu.Unlock()
			if idle != nil {
				<-idle
			}
		}
		at, me := m.place(n), link.priv
		said, saidAt, began, spoiled := "", time.Time{}, time.Now(), 0
		bare := Code{Host: true, Key: [32]byte(me.PublicKey().Bytes())}.String()
		var lost atomic.Bool // the invitation is not on the board
		for looks := 0; ; looks++ {
			if ctx.Err() != nil {
				link.Close()
				goodbye(n)
				return nil
			}
			// again when what it says changes, or before the board forgets it
			c, _ := link.Code()
			if len(c.Addrs) == 0 {
				link.askServers() // no internet right now
			}
			if card := at.card(true, s, c.bare().String()); len(c.Addrs) > 0 && (string(card.Sig)+strconv.FormatBool(card.Pass)+card.Name != said || time.Since(saidAt) > noteLasts) {
				err := leave(ctx, at, card)
				if errors.Is(err, errStuck) {
					spoil()
				}
				if err == nil {
					if !works {
						works = true
						ready()
					}
					said, saidAt = string(card.Sig)+strconv.FormatBool(card.Pass)+card.Name, time.Now()
				} else if !works && ctx.Err() == nil {
					link.Close()
					if errors.Is(err, errStuck) {
						return ErrSpoiled
					}
					return ErrBoard
				}
			}
			for i, y := range spots {
				mu.Lock()
				again := y != nil && i != n && !y.closed && time.Since(y.said) > noteLasts
				var c Card
				if again {
					c = y.card
				}
				mu.Unlock()
				if again {
					tell(i, y, c)
				}
			}
			if lost.Swap(false) {
				said = ""
			}
			if looks%3 == 2 {
				// The board takes an invitation and then may not show it: without this, nobody comes in until noteLasts. Who has
				// the code can write over what is here too, but not in a door.
				mine := said != "" && time.Since(saidAt) > pollSoon
				wg.Go(func() {
					c, ok, stuck := at.look(ctx, d, true, true)
					if stuck {
						spoil()
					}
					if mine && ctx.Err() == nil && d.Reached() && (!ok || c.Code != bare) {
						lost.Store(true)
					}
				})
				if m.owner == nil {
					wg.Go(func() {
						if _, _, stuck := m.place(looks/3%places).look(ctx, d, true, true); stuck {
							spoil()
						}
					})
				}
			}
			taken := false
			if said != "" {
				letters := at.answers(ctx, d, old != nil)
				bad, stuck := 0, 0
				for box, a := range letters {
					if a.stuck {
						stuck++
						spoil()
					}
					if a.seq == 0 {
						continue
					}
					if !a.ok {
						bad++
						continue
					}
					code, err := ReadCode(a.card.Code)
					tag := code.tag()
					mu.Lock()
					seq, had := x.tags[tag]
					if !had && len(x.tags) < 1000 {
						x.tags[tag] = 0
					}
					mu.Unlock()
					if had {
						if a.seq > seq { // somebody put it back; if not, it is of who came the last time, and can be written over
							bad++
						}
						continue
					}
					r, b := at.request(link, me, s, a.card, code, err)
					if r == nil && at.owner != nil {
						bad++
						continue
					}
					mu.Lock()
					spots[n], x.used = x, time.Now()
					x.tags[tag] = a.seq
					mu.Unlock()
					taken = true
					if r == nil {
						tell(n, x, Card{For: "-"})
						link.Close()
						break
					}
					gone, dropped := make(chan struct{}), false
					r.Gone = gone
					drop := func(no bool) {
						mu.Lock()
						waiting := x.waits == link
						if waiting {
							x.waits, dropped = nil, true
							if !no {
								delete(asking, r.ID)
							}
						}
						mu.Unlock()
						if waiting {
							close(gone)
							link.Close()
							c := Card{For: "-"} // if they are there after all, they ask again
							if no {
								c = Card{For: tag, No: true}
							}
							tell(n, x, c)
						}
					}
					mu.Lock()
					x.waits = link
					before := asking[r.ID]
					if r.ID != "" {
						asking[r.ID] = drop
					}
					mu.Unlock()
					if before != nil { // one request for each person, the last one
						before(true)
					}
					tell(n, x, Card{For: tag})
					wg.Go(func() {
						seq, seen := a.seq, time.Now()
						for {
							select {
							case <-ctx.Done():
								return
							case <-link.Done():
							case <-time.After(renewLook):
							}
							mu.Lock()
							waiting := x.waits == link
							mu.Unlock()
							if !waiting {
								return
							}
							if link.rel.ended() {
								drop(false)
								return
							}
							now := at.readBox(ctx, d, box, true)
							if code, err := ReadCode(now.card.Code); err == nil && now.seq > seq && code.tag() == tag {
								seq, seen = now.seq, time.Now()
								mu.Lock()
								x.tags[tag] = seq
								mu.Unlock()
							} else if time.Since(seen) > renewGone && d.Reached() { // and not because this PC lost its internet
								drop(false)
								return
							}
						}
					})
					var repeats atomic.Bool
					r.say = func(yes bool, v Verdict) {
						mu.Lock()
						x.waits = nil
						late := dropped
						if !late {
							delete(asking, r.ID)
						}
						mu.Unlock()
						if late || ctx.Err() != nil {
							return
						}
						say := func() {
							text := v.text()
							if yes {
								c, _ := link.Code()
								text = c.raw()
							}
							tell(n, x, Card{For: tag, Yes: yes, No: !yes, Box: seal(b.fromHost, text)})
						}
						say()
						if !yes || !repeats.CompareAndSwap(false, true) {
							return
						}
						go func() { // again until they are here: the board loses notes, and answers with old ones
							for range int(joinFor / sayAgain) {
								select {
								case <-link.Connected():
									return
								case <-link.Done():
									return
								case <-ctx.Done():
									return
								case <-time.After(sayAgain):
									say()
								}
							}
						}()
					}
					came(r)
					break
				}
				if spoiled++; taken || stuck == 0 && bad < len(letters) {
					spoiled = 0
				}
				if spoiled == spoiledIn {
					worn()
				}
				if !taken && stuck == len(letters) { // nobody can ask anything here any more
					mu.Lock()
					spots[n], x.used = x, time.Now()
					mu.Unlock()
					taken = true
					worn()
					tell(n, x, Card{For: "-"})
					link.Close()
				}
			}
			if taken {
				break
			}
			poll := pollSoon
			if time.Since(began) > pollPatient {
				poll = pollLater
			}
			pause(ctx, poll)
		}
	}
}

func pause(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// bare is a code that says who it is and not where.
func (c Code) bare() Code { return Code{Host: c.Host, Key: c.Key} }

// request understands the answer somebody left here. nil = nobody can.
func (m *Meeting) request(link *Link, me *ecdh.PrivateKey, s Side, card Card, code Code, err error) (*Request, box) {
	if err != nil || code.Host {
		return nil, box{}
	}
	b, err := m.box(me, true, code.Key)
	if err != nil {
		return nil, box{}
	}
	mine := [32]byte(me.PublicKey().Bytes())
	text, ok := unseal(b.fromGuest, card.Box)
	if !ok {
		return nil, box{}
	}
	a, ok := m.readAnswer(text, mine, code.Key)
	if !ok {
		return nil, box{}
	}
	return &Request{Name: a.name, ID: a.id, Link: link, code: a.code, Proof: a.proof, Text: m.proofText(s.id(), a.id, mine, code.Key)}, b
}

func (s Side) id() string {
	if s.Me == nil {
		return ""
	}
	return hex.EncodeToString(s.Me.Public().(ed25519.PublicKey))
}

// Found is who hosts, as the person joining sees them.
type Found struct{ Name, ID string }

// Join finds who hosts, asks to come in and waits for the link. news is called when they were found and the request is
// there, and again after a yes (accepted). prepare gets each link before it is used (see Offer).
func (m *Meeting) Join(ctx context.Context, s Side, prepare func(*Link) error, news func(who Found, accepted bool)) (*Link, error) {
	d, err := s.Board()
	if err != nil {
		return nil, err
	}
	defer d.Close()
	stuck, within := false, findFor
	for n := 0; ; within = findMore {
		at, card, i, err := m.free(ctx, d, n, within)
		if stuck && (errors.Is(err, ErrNoInvite) || errors.Is(err, ErrFull)) {
			return nil, ErrSpoiled
		}
		if err != nil {
			return nil, err
		}
		invite, err := ReadCode(card.Code)
		if err != nil {
			return nil, err
		}
		who := Found{card.Name, at.who(true, card)}
		if s.Expect != "" && who.ID != s.Expect || m.owner != nil && who.ID != hex.EncodeToString(m.owner) {
			return nil, ErrOther
		}
		if card.Pass && s.Prove == nil {
			return nil, ErrPassword
		}
		link, err := s.Link(ctx)
		if err != nil {
			return nil, err
		}
		var proof []byte
		if card.Pass {
			mine := [32]byte(link.priv.PublicKey().Bytes())
			proof, err = s.Prove(who, at.proofText(who.ID, s.id(), invite.Key, mine))
		}
		if err == nil {
			err = prepare(link)
		}
		if err != nil {
			link.Close()
			return nil, err
		}
		taken, found, err := at.ask(ctx, d, s, link, invite, proof, func(accepted bool) { news(who, accepted) })
		stuck = stuck || found
		if err == nil && !taken {
			return link, nil
		}
		link.Close()
		if err != nil {
			return nil, err
		}
		n = (i + 1) % places
	}
}

// free is the first place, from n on, with an invitation nobody took.
func (m *Meeting) free(ctx context.Context, d *DHT, n int, within time.Duration) (*Meeting, Card, int, error) {
	full := 0 // places in a row that somebody took
	began := time.Now()
	for end := began.Add(within); ctx.Err() == nil; {
		cards := make([]Card, lookAhead)
		found := make([]bool, lookAhead)
		var wg sync.WaitGroup
		for i := range cards {
			wg.Go(func() { cards[i], found[i] = m.place((n+i)%places).Read(ctx, d, true, true) })
		}
		wg.Wait()
		if !d.Reached() && time.Since(began) > silentFor { // finding nothing says nothing of the code
			return nil, Card{}, 0, ErrBoard
		}
		used := 0
		for i, c := range cards {
			switch {
			case found[i] && c.End:
				return nil, Card{}, 0, ErrClosed
			case found[i] && c.For != "":
				used = i + 1
			case found[i]:
				return m.place((n + i) % places), c, (n + i) % places, nil
			}
		}
		n = (n + used) % places
		if full += used; used == 0 {
			full = 0
		}
		if time.Now().After(end) && (used == 0 || full >= places) {
			if full > 0 {
				return nil, Card{}, 0, ErrFull
			}
			return nil, Card{}, 0, ErrNoInvite
		}
		if used < lookAhead {
			select {
			case <-ctx.Done():
			case <-time.After(pollSoon):
			}
		}
	}
	return nil, Card{}, 0, ctx.Err()
}

// ask leaves the answer and waits for the link. taken = the place went to somebody else. stuck = there was no box to leave
// it in.
func (m *Meeting) ask(ctx context.Context, d *DHT, s Side, l *Link, invite Code, proof []byte, news func(accepted bool)) (taken, stuck bool, err error) {
	b, err := m.box(l.priv, false, invite.Key)
	if err != nil {
		return false, false, err
	}
	var since time.Time // of stuck
	said, saidAt, late := "", time.Time{}, (<-chan time.Time)(nil)
	var asked time.Time // zero = not yet, or who hosts saw it
	seen := false
	accepted, box, told := false, m.randomBox(), false
	for n := 1; ; n++ {
		c, _ := l.Code()
		if len(c.Addrs) == 0 {
			l.askServers()
		} else if !accepted && (c.String() != said || time.Since(saidAt) > renewEach) {
			text := m.writeAnswer(s.Me, s.Name, invite.Key, proof, c)
			var err error
			for range m.boxes() {
				if err = m.leave(ctx, d, m.mail(box), "", Card{Code: c.bare().String(), Box: seal(b.fromGuest, text)}); err == nil || errors.Is(err, errBoard) {
					break
				}
				box = (box + 1) % m.boxes()
			}
			switch {
			case err == nil:
				if !told {
					news(false)
				}
				said, saidAt, told = c.String(), time.Now(), true
				if asked.IsZero() && !seen {
					asked = time.Now()
				}
			case told || ctx.Err() != nil:
			case errors.Is(err, errBoard):
				return false, stuck, ErrBoard
			case !stuck: // who hosts sees it too, and goes on to another place
				stuck, since = true, time.Now()
			case time.Since(since) > stuckFor:
				return false, stuck, ErrSpoiled
			}
		}
		select {
		case <-l.Connected():
			return false, stuck, nil
		case <-ctx.Done():
			return false, stuck, ctx.Err()
		case <-late:
			if l.BothHard() {
				return false, stuck, ErrBothHard
			}
			return false, stuck, ErrNoWay
		case <-time.After(2 * time.Second):
		}
		note, ok := m.Read(ctx, d, true, true)
		if ok && note.For == c.tag() {
			seen, asked = true, time.Time{}
		}
		switch {
		case !ok || note.For == "" && !note.End:
			if !d.Reached() {
				if !asked.IsZero() { // it is this PC that is without internet
					asked = time.Now()
				}
			} else if !asked.IsZero() && time.Since(asked) > seenFor {
				return false, stuck, ErrAway
			}
			if m.owner != nil && n%3 == 0 { // somebody may have written over it, or the board lost it
				if x := m.readBox(ctx, d, box, true); x.card.Code != c.bare().String() {
					if said = ""; x.seq > 0 {
						box = m.randomBox()
					}
				}
			}
		case note.End:
			if !accepted {
				return false, stuck, ErrClosed
			}
		case note.For != c.tag():
			return true, stuck, nil
		case note.No:
			v := &Denied{}
			if text, ok := unseal(b.fromHost, note.Box); ok {
				json.Unmarshal(text, &v.Verdict)
			}
			return false, stuck, v
		case note.Yes && !accepted:
			text, _ := unseal(b.fromHost, note.Box)
			host, err := readRaw(true, text)
			if err != nil || host.Key != invite.Key { // a note of somebody else with the code
				continue
			}
			if err := l.Connect(host); err != nil {
				return false, stuck, err
			}
			accepted = true
			news(true)
			late = time.After(joinFor)
			if l.BothHard() {
				late = time.After(hardFor)
			}
		}
	}
}
