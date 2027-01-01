package panel

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"renascido/internal/direct"
	"renascido/internal/door"
	"renascido/internal/hub"
	"renascido/internal/overlay"
	"renascido/internal/setup"
	"renascido/internal/takeover"
)

// The server of friends, for whoever draws the screens. This player is either hosting one or on one, never both.
//
//	OpenServer    hosts one: a short code for friends anywhere, and optionally the network of the house or Radmin
//	CloseServer   ends it for everybody
//	NewCode       another short code; the old one stops working and nobody who is in leaves
//	Invite        a long code to copy by hand when the short one does not work, and AnswerInvite takes what comes back
//	JoinServer    goes to somebody's, by short code, long code, address, or the id of one on the list or the network (status "hosts")
//	PassServer    leaves the server this player hosts to the others, instead of closing it
//	FollowServer  after PhaseReplaced, or with Elsewhere; StayServer says no to the second
//	TakeOverHere  whether this player may be the next host of the server they are on
//	LeaveServer   leaves it, or gives up, or puts away the screen of how it ended
//	Act           everything done inside: chat, ready, votes, accept, kick, ban... (hub.Act; hub.May says who may what)
//	Bans          for the page of who hosts
//	OpenGame      opens the game on the server where this player is
//	NextMatch     length, map and bots of the next match, with the server running, hosting or alone
//
//	RefreshServers, Servers    the list of public servers. JoinServer takes the ID of one
//	RefreshKnown               only those of friends and favorites, for the launcher to tell that one opened
//
//	Friends       everything there is to show, now
//	WaitFriends   the same, as soon as something is not what it was at the Mark given
//
//	FriendSettings, SaveFriendSettings, Places, FavoritePlace, MutePerson, Befriend     kept from launch to launch
//
// When who hosts is gone without a word (or by PassServer) nobody has to do anything. First Lost, as in any silence. Some
// 10 seconds after it, PhaseFell: Fall.Next is who this PC is looking for, one at a time, or Fall.Here that it is this
// one; some 40 seconds after the silence it is over in one of these ways:
//
//   - PhaseThere again, with another Host, or the same one that came back;
//   - Hosting and PhaseOpen: this player hosts now. The short code is another. View.Server.Owes says that it is still
//     closed: whatever it was, it is not in the list and nobody new comes in until this player makes it public (after the
//     same warning as when opening one) or sets a password, with hub.Change. Name and welcome are of who hosted before;
//   - Fall.Nobody and then PhaseOver with Problem: nobody could.
//
// In the first two Events has a hub.EvTook with who hosts now, once, and the chat of before is kept. The match that was
// going on is lost. Who will be the next one is View.Heir if who hosts chose somebody (hub.MakeHeir); otherwise this PC
// picks among everybody in a private server, and the friends of the player in a public one. When there is no
// one, Fall.Nobody is there from the beginning. Who does not want to take over (FriendSettings.TakeOver, or TakeOverHere
// for one server) is never chosen; if who hosts had chosen them by hand, HeirNo says so there.
//
// A host who was without internet for a while and has somebody left, by the network of the house or Radmin, keeps the
// server: Elsewhere says with whom the others went on, and FollowServer or StayServer answers.
//
// OpenServer, CloseServer (up to 12 seconds, for the list to hear of it), LeaveServer, Invite and Act of a guest take a
// while and are not for the goroutine that draws. Errors are either an *hub.Error, for which the screens have the words, or a sentence in Portuguese to show.
// A FriendsState is a copy; what its pointers lead to is never changed, and is not to be.

// Phases of FriendsState.
const (
	PhaseNone    = ""
	PhaseOpen    = "open"    // hosting; see CodeState for the code
	PhaseClosing = "closing" // hosting
	PhaseLooking = "looking" // for who has the code
	PhaseAsked   = "asked"   // Host was found and may have to say yes
	PhaseReply   = "reply"   // Reply is the code to send back to who hosts
	PhaseLinking = "linking" // they said yes: joining the two PCs
	PhaseThere   = "there"   // talking to the server: Answer says whether in, in the queue or waiting for a yes
	PhaseFell    = "fell"    // who hosted is gone, and somebody else is taking over: see Fall. View is the last one
	// This player hosted, was without internet, and the others went on with Host: FollowServer goes there, LeaveServer does
	// not. The server that was here is over.
	PhaseReplaced = "replaced"
	PhaseOver     = "over" // Answer or Problem has why. JoinServer again, with the password if that is what it was
)

// States of the short code.
const (
	CodeMaking = "making"
	CodeReady  = "ready"
	CodeFailed = "failed" // Problem says why; it goes on trying
)

// FriendsState is everything to show.
type FriendsState struct {
	Mark    uint64
	Hosting bool
	Phase   string
	Problem string // in Portuguese
	Trouble string // with PhaseOver and Problem: which kind it is, one of the Trouble... below, "" = another

	// Hosting. Neither code is to be shown without being asked for: a stream shows it to everybody.
	Code      hub.Secret
	CodeState string
	// CodeBlocked is when somebody who had the code blocked it and Code became another one by itself. Zero when it did not
	// happen, or the person made a new one since. Who was given the old code needs this one.
	CodeBlocked time.Time
	Network     string // this PC's address on the network, "" = not open there
	Listed      bool   // in the list of public servers
	// HeirNo is who the player chose to take over and does not want to, until the next choice.
	HeirNo direct.Found
	// Missed is the last person who was let in and could not be joined to this PC. Zero = nobody.
	Missed Missed
	// Elsewhere is who hosts the server that some of the people who were here went on with. "" = nothing like that.
	Elsewhere direct.Found

	// On somebody's server.
	Host    direct.Found
	Reply   hub.Secret
	Lost    bool  // the server stopped answering; it goes on trying
	Old     bool  // it has none of this: a server of version 1.0.2 or before, that opens the game by itself
	Direct  bool  // through a direct link
	Private bool  // the way in was a code or an address, not a list
	Fall    *Fall // with PhaseFell
	NotMe   bool  // the player said no to taking over here: see TakeOverHere

	Answer hub.Answer
	View   *hub.View // nil = no seat
	At     time.Time // when View came: View.Vote.Left counts from there
	Events []hub.Event
	People map[string]Person // by key, everybody in View, and Host
}

// Troubles of FriendsState, for who joins by a code or from the list.
const (
	// TroubleBoard: nothing answered on the public board. This PC is without internet, or its network does not let UDP
	// through (some schools and companies). It says nothing of the code.
	TroubleBoard = "board"
	// TroubleNoCode: the board answers, and nobody hosts with this code. It may be wrong, or the PC of who hosts is off for hours:
	// nobody can tell which. A server that was closed is not here, it says so in Problem.
	TroubleNoCode = "no_code"
	// TroubleAway: the invitation is there, and the launcher of who hosts does not see the request. Their PC was turned off or
	// is without internet. It is not that they did not say yes yet.
	TroubleAway = "away"
	// TroubleBothHard: who hosts is there and said yes, and the internet of both uses another port for each destination. To
	// try again does not help; to change the internet of one of the two, or to use Radmin, does.
	TroubleBothHard = "both_hard"
	// TroubleNoWay: the same without knowing why. It may be one of the routers, or who hosts dropped at that moment.
	TroubleNoWay = "no_way"
)

func troubleOf(err error) string {
	switch {
	case errors.Is(err, direct.ErrBoard):
		return TroubleBoard
	case errors.Is(err, direct.ErrNoInvite):
		return TroubleNoCode
	case errors.Is(err, direct.ErrAway):
		return TroubleAway
	case errors.Is(err, direct.ErrBothHard):
		return TroubleBothHard
	case errors.Is(err, direct.ErrNoWay):
		return TroubleNoWay
	}
	return ""
}

// Missed is somebody who tried to come in, as who hosts sees it.
type Missed struct {
	Who      direct.Found
	BothHard bool // see TroubleBothHard. false = nobody knows why
	At       time.Time
}

// party is the state of the server of friends. Its zero value is ready.
type party struct {
	mu     sync.Mutex
	rev    uint64
	news   chan struct{}
	st     FriendsState
	events []hub.Event
	base   uint64 // added to the number of each event: those of the hubs of before, see turn
	host   *hosting
	visit  *visit
	net    atomic.Value // takeover.Net, as the last link found it
	freed  sync.Map     // *direct.Link: closed when the router has its port back

	editing sync.Mutex // see edit
	telling sync.Mutex // see present
}

const maxLines = 300 // of chat

var errBusy = errors.New("Outra ação ainda está em andamento. Tente de novo em instantes")

func (b *party) changed() {
	b.rev++
	if b.news != nil {
		close(b.news)
		b.news = nil
	}
}

func (b *party) change(f func(*FriendsState)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	f(&b.st)
	b.changed()
}

// update takes the news of the hub.
func (b *party) update(st *FriendsState, u hub.Update) {
	st.Answer, st.View, st.At = u.Answer, u.View, time.Now()
	for _, e := range u.Events { // who comes back after a silence gets some of them again
		if e.ID += b.base; len(b.events) == 0 || e.ID > b.events[len(b.events)-1].ID {
			b.events = append(b.events, e)
		}
	}
	if n := len(b.events) - maxLines; n > 0 {
		b.events = append([]hub.Event(nil), b.events[n:]...)
	}
}

func (b *party) reset() {
	b.st, b.events, b.base = FriendsState{}, nil, 0
}

func (p *Panel) hosting() *hosting {
	p.party.mu.Lock()
	defer p.party.mu.Unlock()
	return p.party.host
}

func (p *Panel) visiting() *visit {
	p.party.mu.Lock()
	defer p.party.mu.Unlock()
	return p.party.visit
}

// Friends is how things are now.
func (p *Panel) Friends() FriendsState {
	b := &p.party
	b.mu.Lock()
	st, all := b.st, b.events
	st.Mark = b.rev
	b.mu.Unlock()
	st.Events = p.roster.quiet().Filter(all)
	st.People = map[string]Person{}
	add := func(id, name string) {
		if id != "" && id != p.key().ID() {
			st.People[id] = p.roster.person(id, name)
		}
	}
	add(st.Host.ID, st.Host.Name)
	if v := st.View; v != nil {
		for _, m := range v.Members {
			add(m.ID, m.Name)
		}
		for _, l := range [][]hub.Asker{v.Asking, v.InLine} {
			for _, a := range l {
				add(a.ID, a.Name)
			}
		}
	}
	return st
}

// WaitFriends waits until something is not what it was at mark, or ctx ends. Mark 0 = says how it is at once.
func (p *Panel) WaitFriends(ctx context.Context, mark uint64) FriendsState {
	b := &p.party
	b.mu.Lock()
	if b.rev == 0 {
		b.rev = 1
	}
	if b.news == nil {
		b.news = make(chan struct{})
	}
	same, news := b.rev == mark, b.news
	b.mu.Unlock()
	if same {
		select {
		case <-news:
		case <-ctx.Done():
		}
	}
	return p.Friends()
}

// Act does something on the server this player hosts or is on.
func (p *Panel) Act(a hub.Act) error {
	h, v := p.hosting(), p.visiting()
	switch {
	case h != nil && a.Do == hub.Shut:
		return p.CloseServer()
	case h != nil && a.Do == hub.Change:
		return h.change(a)
	case h != nil && a.Do == hub.MakeHeir:
		return h.choose(a)
	case h != nil:
		return h.hub.Do(p.key().ID(), a)
	case v != nil && a.Do == hub.Leave:
		p.LeaveServer()
		return nil
	case v != nil:
		if c := v.talk(); c != nil {
			return c.Do(v.ctx, a)
		}
	}
	return &hub.Error{Code: hub.ErrNotHere}
}

// Bans is who may not come back to this player's servers.
func (p *Panel) Bans() []hub.Ban {
	if h := p.hosting(); h != nil {
		return h.hub.Bans()
	}
	return nil
}

// OpenGame opens the game on the server this player hosts or is on. note is something to tell, "" = nothing.
func (p *Panel) OpenGame() (note string, err error) {
	if playing() {
		showGame()
		return "", nil
	}
	s := p.load()
	open := func(src setup.Source) error { return src.Launch(s.Port) }
	if v := p.visiting(); v != nil {
		if st := p.Friends(); st.Answer.State != hub.In {
			return "", errors.New("Você ainda não está dentro do servidor")
		}
		if a := v.at(); a.IsValid() && !a.Addr().IsLoopback() {
			open = func(src setup.Source) error { return src.LaunchRemote(a.Addr().String(), int(a.Port())) }
		}
	} else if p.hosting() == nil {
		return "", errors.New("Você não está em nenhum servidor")
	}
	note = p.ready()
	if err := open(p.source()); err != nil {
		return "", fmt.Errorf("O jogo não abriu: %w", err)
	}
	p.follow()
	return note, nil
}

// MatchChoices is what the next match is like.
type MatchChoices struct {
	Minutes int  // 0 = the game's 5
	Stage   int  // 0 = the game picks. Only alone with bots: with friends the room of the game says it
	Bots    int  // alone with bots
	Fill    bool // with friends: bots take the seats left in the public match
}

// NextMatch changes the next match without touching the one going on, and keeps the choices. The length holds for the
// matches that run in the game on this PC, as always.
func (p *Panel) NextMatch(m MatchChoices) error {
	s, err := p.edit(func(s *Settings) {
		s.MatchMin = int(clampf(float64(m.Minutes), 0, 30))
		s.Stage, s.FriendBots = knownStage(m.Stage), m.Fill
		if s.Mode != "joiner" {
			s.Bots = int(clampf(float64(m.Bots), 0, maxBots))
		}
	})
	if err != nil {
		return err
	}
	return p.liveMatch(s)
}

// ---- both sides

// Changed by the tests, which have no internet, no game, and both sides on one PC.
var (
	gamePort    = udpPort
	gameIP      = "127.0.0.1" // where the game of a guest finds the server
	showGame    = overlay.ShowGame
	newBoard    = func() (*direct.DHT, error) { return direct.NewDHT(direct.Bootstrap) }
	stunServers = direct.Servers
	askRouter   = (*direct.Link).OpenPort
	reunite     = func(ctx context.Context, l *direct.Link) { l.Reunite(ctx, direct.Bootstrap) }
	hostMeeting = func(ctx context.Context, m *direct.Meeting, s direct.Side, ready func(), came func(*direct.Request)) error {
		return m.Host(ctx, s, ready, came)
	}
	joinMeeting = func(ctx context.Context, m *direct.Meeting, s direct.Side, prepare func(*direct.Link) error, news func(direct.Found, bool)) (*direct.Link, error) {
		return m.Join(ctx, s, prepare, news)
	}
	linkFor = 90 * time.Second // for the two PCs to find each other after a yes
	// The same for somebody nobody here knows, when others are waiting for their turn. On the real board the yes alone
	// takes 15 to 20 seconds to be read, and the link some more.
	linkSoon = 35 * time.Second
	// The same with two hard routers, when what is left to try answers soon or never. Who joins gives up by then.
	linkHard = 30 * time.Second
	givenUp  = 3 * time.Minute // on a server that does not answer, with the game closed
)

// newLink opens a way out of this PC and finds out its addresses. Who joins says at once where they are, so the router is
// asked for a port now; who hosts does it after a yes (see openPort), or anybody with the code could have it open dozens.
func (p *Panel) newLink(ctx context.Context, host bool) (*direct.Link, error) {
	l, err := direct.New(direct.Options{Host: host})
	if err != nil {
		return nil, errors.New("O Windows não deixou abrir a ligação direta")
	}
	asked := make(chan struct{})
	go func() {
		defer close(asked)
		if !host {
			p.openPort(ctx, l)
		}
	}()
	_, nat := l.Find(ctx, stunServers)
	if <-asked; !host {
		_, nat = l.Code()
	}
	p.party.net.Store(takeover.NetOf(nat))
	if ctx.Err() != nil {
		l.Close()
		return nil, ctx.Err()
	}
	return l, nil
}

// openPort asks the router for a port that leads to a link. It gets it back when the link closes.
func (p *Panel) openPort(ctx context.Context, l *direct.Link) {
	freed := make(chan struct{})
	p.party.freed.Store(l, freed)
	asked, done := context.WithTimeout(ctx, 4*time.Second)
	o, err := askRouter(l, asked)
	done()
	if err != nil {
		o = nil
	}
	if o != nil {
		l.Mapped(o.At)
	}
	go func() {
		defer p.party.freed.Delete(l)
		defer close(freed)
		if o == nil {
			return
		}
		defer o.Close()
		for {
			select {
			case <-l.Done():
				return
			case <-time.After(time.Hour):
				c, end := context.WithTimeout(context.Background(), 10*time.Second)
				o.Renew(c)
				end()
			}
		}
	}()
}

// portsBack waits a moment for the router to have its ports back, after every link was closed.
func (p *Panel) portsBack() {
	late := time.After(4 * time.Second)
	p.party.freed.Range(func(_, c any) bool {
		select {
		case <-c.(chan struct{}):
			return true
		case <-late:
			return false
		}
	})
}

func (p *Panel) side(name string, host bool) direct.Side {
	return direct.Side{Name: door.CleanName(name), Me: p.key().Private(), Board: newBoard,
		Link: func(ctx context.Context) (*direct.Link, error) { return p.newLink(ctx, host) }}
}

func hasAddress(l *direct.Link) (direct.Code, error) {
	c, _ := l.Code()
	if len(c.Addrs) == 0 {
		return c, errors.New("Este PC está sem rede")
	}
	return c, nil
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
