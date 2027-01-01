package panel

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"renascido/internal/direct"
	"renascido/internal/door"
	"renascido/internal/httpapi"
	"renascido/internal/hub"
	"renascido/internal/listing"
	"renascido/internal/lobby"
	"renascido/internal/overlay"
	"renascido/internal/signaling"
)

// corner is where the panels of a test meet, in place of the public board: the links between them are real.
type corner struct {
	mu   sync.Mutex
	open []*meeting
	list *listOfTest
}

type meeting struct {
	at   *direct.Meeting
	host direct.Side
	came func(*direct.Request)
	over context.Context
}

// find is who hosts at a place, if they are still there. Only the same code leads to it, and for a door the same key.
func (c *corner) find(m *direct.Meeting) *meeting {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, x := range slices.Backward(c.open) {
		if x.over.Err() == nil && reflect.DeepEqual(x.at, m) {
			return x
		}
	}
	return nil
}

// listOfTest is the board of the public list, in memory.
type listOfTest struct {
	mu    sync.Mutex
	notes map[string][]byte
	away  bool // no internet
	junk  bool // somebody fills it
	asked atomic.Int32
}

func (l *listOfTest) Put(_ context.Context, key ed25519.PrivateKey, text []byte) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.away {
		return 0
	}
	l.notes[string(key.Public().(ed25519.PublicKey))] = text
	return 8
}

func (l *listOfTest) Get(_ context.Context, key ed25519.PublicKey, _ bool) ([]byte, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.notes[string(key)]
	if l.junk && !ok {
		return []byte("rubbish"), true
	}
	return b, ok && !l.away
}

func (l *listOfTest) Reached() bool { l.mu.Lock(); defer l.mu.Unlock(); return !l.away }
func (l *listOfTest) Close()        {}

func (l *listOfTest) set(away, junk bool) { l.mu.Lock(); l.away, l.junk = away, junk; l.mu.Unlock() }

// together prepares this package for two or more panels on one PC, without internet, router or game.
func together(t *testing.T) *corner {
	c := &corner{list: &listOfTest{notes: map[string][]byte{}}}
	oldBoard, oldSpace, oldDoor := newListBoard, listSpace, doorEach
	t.Cleanup(func() { newListBoard, listSpace, doorEach = oldBoard, oldSpace, oldDoor })
	listSpace, doorEach = listing.Test, 100*time.Millisecond
	newListBoard = func() (listBoard, error) { c.list.asked.Add(1); return c.list, nil }
	t.Setenv("REBE_SIGNALING_PORT", "15191")
	oldPort, oldServers, oldRouter, oldReunite, oldHost, oldJoin, oldPlaying, oldEach := gamePort, stunServers, askRouter, reunite, hostMeeting, joinMeeting, playing, knockEach
	t.Cleanup(func() {
		gamePort, stunServers, askRouter, reunite, hostMeeting, joinMeeting, playing, knockEach = oldPort, oldServers, oldRouter, oldReunite, oldHost, oldJoin, oldPlaying, oldEach
	})
	gamePort, stunServers, knockEach = 15191, nil, 100*time.Millisecond
	askRouter = func(*direct.Link, context.Context) (*direct.Opened, error) { return nil, errors.New("no router") }
	reunite = func(context.Context, *direct.Link) {}
	gameOpen.Store(false)
	playing = gameOpen.Load
	hostMeeting = func(ctx context.Context, m *direct.Meeting, s direct.Side, ready func(), came func(*direct.Request)) error {
		c.mu.Lock()
		c.open = append(c.open, &meeting{m, s, came, ctx})
		c.mu.Unlock()
		ready()
		<-ctx.Done()
		return nil
	}
	joinMeeting = func(ctx context.Context, m *direct.Meeting, s direct.Side, prepare func(*direct.Link) error, news func(direct.Found, bool)) (*direct.Link, error) {
		x := c.find(m)
		if x == nil {
			return nil, direct.ErrNoInvite
		}
		h, came, over := x.host, x.came, x.over
		key := func(s direct.Side) string { return fmt.Sprintf("%x", s.Me[32:]) }
		who := direct.Found{Name: h.Name, ID: key(h)}
		if s.Expect != "" && s.Expect != who.ID {
			return nil, direct.ErrOther
		}
		if h.Needs != nil && h.Needs() && s.Prove == nil {
			return nil, direct.ErrPassword
		}
		l, err := s.Link(ctx)
		if err != nil {
			return nil, err
		}
		far, err := h.Link(over)
		if err != nil {
			return nil, err
		}
		var proof []byte
		text := []byte(who.ID + key(s) + time.Now().String())
		if h.Needs != nil && h.Needs() {
			if proof, err = s.Prove(who, text); err != nil {
				return nil, err
			}
		}
		if err := prepare(l); err != nil {
			l.Close()
			return nil, err
		}
		mine, _ := l.Code()
		answer := make(chan direct.Verdict, 1)
		yes := make(chan bool, 1)
		news(who, false)
		came(direct.NewRequest(s.Name, key(s), far, mine, proof, text, func(ok bool, v direct.Verdict) { answer <- v; yes <- ok }))
		var v direct.Verdict
		select {
		case v = <-answer:
		case <-ctx.Done():
			l.Close()
			return nil, ctx.Err()
		}
		if !<-yes {
			l.Close()
			return nil, &direct.Denied{Verdict: v}
		}
		news(who, true)
		theirs, _ := far.Code()
		if err := l.Connect(theirs); err != nil {
			return nil, err
		}
		select {
		case <-l.Connected():
			return l, nil
		case <-time.After(10 * time.Second):
			l.Close()
			return nil, direct.ErrNoWay
		}
	}
	return c
}

const testPort = 15190

var gameOpen atomic.Bool // the game of everybody in the tests

func player(t *testing.T, name string) *Panel {
	t.Helper()
	p := &Panel{Root: t.TempDir()}
	for _, d := range []string{"config/templates", "logs", "data/nav"} {
		os.MkdirAll(filepath.Join(p.Root, d), 0o755)
	}
	os.WriteFile(p.r().Template("host"), []byte(`{"usercmd_synth":{}}`), 0o644)
	p.setOnline("")
	p.guest.seen = map[string]sighting{}
	p.roster.open(p.r().Friends(), nil)
	s := p.load()
	s.PlayerName, s.Port, s.Bots, s.Source, s.GameExe = name, testPort, 0, "external", filepath.Join(p.Root, "no-game.exe")
	if err := p.apply(s); err != nil {
		t.Fatal(err)
	}
	p.useSource(s)
	t.Cleanup(func() { p.Close(); p.stop() })
	return p
}

// guest is a player whose game looks for the server at an address of its own, since all of them are on this PC. The
// panels read it when they go in, so they go in one at a time.
func (p *Panel) goTo(t *testing.T, ip string, j Join) {
	t.Helper()
	old := gameIP
	gameIP = ip
	t.Cleanup(func() { gameIP = old })
	if err := p.JoinServer(j); err != nil {
		t.Fatal(err)
	}
}

func (p *Panel) until(t *testing.T, what string, ok func(FriendsState) bool) FriendsState {
	t.Helper()
	ctx, done := context.WithTimeout(context.Background(), 20*time.Second)
	defer done()
	for st := p.WaitFriends(ctx, 0); ; st = p.WaitFriends(ctx, st.Mark) {
		if ok(st) {
			return st
		}
		if ctx.Err() != nil {
			t.Fatalf("never: %s. Now %+v", what, st)
		}
	}
}

func in(st FriendsState) bool    { return st.Answer.State == hub.In && st.View != nil }
func over(st FriendsState) bool  { return st.Phase == PhaseOver }
func ready(st FriendsState) bool { return st.CodeState == CodeReady && st.View != nil }

func state(ip string) (int, string) {
	c := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	r, err := c.Get(fmt.Sprintf("http://%s:%d%s", ip, testPort, httpapi.StatePath))
	if err != nil {
		return 0, err.Error()
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

// Three people over direct links: in, chat, score, names for the game, kick, ban, leaving and closing.
func TestFriendsByCode(t *testing.T) {
	together(t)
	ana, bia, caio := player(t, "Ana"), player(t, "Bia"), player(t, "Caio")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true}}); err != nil {
		t.Fatal(err)
	}
	st := ana.until(t, "the code", ready)
	if _, err := direct.OpenMeeting(string(st.Code)); err != nil || strings.Contains(fmt.Sprintf("%v %+v", st, st), string(st.Code)) {
		t.Error("the code is wrong, or shows itself:", err)
	}
	bia.goTo(t, "127.0.0.21", Join{Where: string(st.Code)})
	there := bia.until(t, "Bia in", in)
	if !there.Direct || there.Host.Name != "Ana" || there.View.Server.Name != "Sala" || there.View.Role != hub.Member {
		t.Errorf("%+v", there)
	}
	caio.goTo(t, "127.0.0.22", Join{Where: string(ana.Friends().Code)})
	caio.until(t, "Caio in", in)
	ana.until(t, "three people", func(st FriendsState) bool { return len(st.View.Members) == 3 })
	for _, on := range []bool{true, false} { // everybody sees whose game is open, before it says a word to the server of the game
		gameOpen.Store(on)
		ana.until(t, "the games", func(st FriendsState) bool {
			return !slices.ContainsFunc(st.View.Members, func(m hub.Someone) bool { return m.Playing != on })
		})
	}

	for _, ip := range []string{"127.0.0.21", "127.0.0.22"} { // the game of each one, through their tunnel
		if code, text := state(ip); code != 200 || !strings.Contains(text, "RE-NASCIDO") {
			t.Error(ip, code, text)
		}
	}
	names := map[string]string{}
	b, _ := os.ReadFile(ana.r().Players())
	json.Unmarshal(b, &names)
	got := map[string]bool{}
	for ip, n := range names {
		if strings.HasPrefix(ip, "127.77.0.") {
			got[n] = true
		}
	}
	if !got["Bia"] || !got["Caio"] || names["127.0.0.1"] != "Ana" {
		t.Error("names for the game:", names)
	}

	if err := bia.Act(hub.Act{Do: hub.Say, Text: "oi"}); err != nil {
		t.Fatal(err)
	}
	said := func(st FriendsState) bool {
		for _, e := range st.Events {
			if e.Kind == hub.EvChat && e.Text == "oi" && e.Name == "Bia" {
				return true
			}
		}
		return false
	}
	ana.until(t, "the chat at the host", said)
	caio.until(t, "the chat at Caio", said)
	biaID := bia.key().ID()
	caio.MutePerson(biaID, true)
	if st := caio.Friends(); said(st) || !st.People[biaID].Muted {
		t.Error("still reads who was muted here")
	}
	src := caio.overlaySource()
	if f := src.Friends(t.Context(), 0); f.Host != "Ana" || f.Hosting || f.View == nil || !f.People[biaID].Muted || f.Mark == 0 {
		t.Errorf("for the overlay: %+v", f)
	}
	src.Mute(biaID, false)
	if f := ana.overlaySource().Friends(t.Context(), 0); !f.Hosting || f.Host != "" || f.Code != ana.Friends().Code {
		t.Errorf("for the overlay of who hosts: %+v", f)
	}

	ana.hosting().tend(time.Now(), true)
	bia.until(t, "how the connection is", func(st FriendsState) bool {
		for _, m := range st.View.Members {
			if m.Name == "Bia" && m.Link != nil {
				return m.Link.Loss >= 0 // measured; a busy PC loses some
			}
		}
		ana.hosting().tend(time.Now(), true)
		time.Sleep(50 * time.Millisecond)
		return false
	})

	var biaAt string
	for id, ip := range ana.hosting().hub.Addresses() {
		if id == biaID {
			biaAt = lobby.AccountForIP(ip)
		}
	}
	ana.hosting().ended(endedMatch(biaAt, map[string]int{biaAt: 40, lobby.HostAccount: 10}))
	st = caio.until(t, "the score", func(st FriendsState) bool { return st.View.Matches == 1 })
	if len(st.View.Score) != 2 || st.View.Score[0].ID != biaID || st.View.Score[0].Wins != 1 || st.View.Score[0].Points != 40 {
		t.Errorf("%+v", st.View.Score)
	}

	if bia.Act(hub.Act{Do: hub.Kick, ID: caio.key().ID()}) == nil {
		t.Error("a member sent somebody out")
	}
	links := func() int { h := ana.hosting(); h.mu.Lock(); defer h.mu.Unlock(); return len(h.links) }
	if err := ana.Act(hub.Act{Do: hub.Kick, ID: biaID, Text: "para testar"}); err != nil {
		t.Fatal(err)
	}
	st = bia.until(t, "Bia out", over)
	if st.Answer.Why != hub.WhyKicked || st.Answer.Reason != "para testar" || st.View != nil {
		t.Errorf("%+v", st.Answer)
	}
	if code, _ := state("127.0.0.21"); code == 200 {
		t.Error("who was sent out still reaches the game server")
	}
	if err := ana.Act(hub.Act{Do: hub.BanThem, ID: caio.key().ID(), For: hub.Day, Text: "trapaça"}); err != nil {
		t.Fatal(err)
	}
	st = caio.until(t, "Caio banned", over)
	if st.Answer.Why != hub.WhyBanned || st.Answer.Reason != "trapaça" || len(ana.Bans()) != 1 {
		t.Errorf("%+v", st.Answer)
	}
	caio.goTo(t, "127.0.0.22", Join{Where: string(ana.Friends().Code)}) // and by the code they read it too, without an address
	if st = caio.until(t, "still banned", over); st.Answer.Why != hub.WhyBanned || st.Direct {
		t.Errorf("%+v", st)
	}
	for end := time.Now().Add(10 * time.Second); links() != 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("links still open:", links())
		}
	}

	duda := player(t, "Duda")
	duda.goTo(t, "127.0.0.23", Join{Where: string(ana.Friends().Code)})
	duda.until(t, "Duda in", in)
	if l := duda.Places(); len(l) != 1 || l[0].ID != ana.key().ID() || l[0].Name != "Ana" || l[0].Server != "Sala" || l[0].Last == 0 {
		t.Errorf("%+v", l)
	}
	if err := ana.CloseServer(); err != nil {
		t.Fatal(err)
	}
	if st = duda.until(t, "closed", over); st.Answer.Why != hub.WhyClosed {
		t.Errorf("%+v", st)
	}
	if st = ana.Friends(); st.Phase != PhaseNone || len(st.Events) != 0 || ana.running() || ana.onlineIP() != "" {
		t.Errorf("not closed: %+v", st)
	}
	duda.LeaveServer()
	if duda.Friends().Phase != PhaseNone {
		t.Error("the end stays on the screen")
	}
	n := 0
	ana.party.freed.Range(func(any, any) bool { n++; return true })
	if n != 0 {
		t.Error("router ports kept:", n)
	}
}

// A server with a password: nobody gets as far as a link without it, and a wrong one says how many tries are left.
func TestFriendsPassword(t *testing.T) {
	together(t)
	ana, bia := player(t, "Ana"), player(t, "Bia")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala"}}); err == nil || ana.Friends().Hosting || ana.running() {
		t.Fatal("a private server without a password was opened")
	}
	pass := hub.Secret("segredo")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Password: &pass}}); err != nil {
		t.Fatal(err)
	}
	ana.until(t, "the code", ready)
	for _, f := range []string{ana.r().PanelSettings(), ana.r().Logs("server_stdout.log"), ana.r().Logs("panel_started.json")} {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), "segredo") || strings.Contains(string(b), string(ana.Friends().Code)) {
			t.Error("a secret is in", f)
		}
	}
	if !ana.FriendSettings().Server.Password || ana.FriendSettings().Server.Public {
		t.Errorf("%+v", ana.FriendSettings().Server)
	}
	bia.goTo(t, "127.0.0.21", Join{Where: string(ana.Friends().Code)})
	if st := bia.until(t, "asked for it", over); st.Answer.State != hub.Password || st.Answer.Wrong {
		t.Errorf("%+v", st.Answer)
	}
	for left := 4; left >= 3; left-- {
		bia.goTo(t, "127.0.0.21", Join{Where: string(ana.Friends().Code), Password: "errada"})
		if st := bia.until(t, "wrong", over); st.Answer.State != hub.Password || !st.Answer.Wrong || st.Answer.Left != left {
			t.Errorf("%+v", st.Answer)
		}
	}
	if h := ana.hosting(); len(h.hub.Here()) != 0 || len(h.links) != 0 {
		t.Error("a link was made without the password")
	}
	bia.goTo(t, "127.0.0.21", Join{Where: string(ana.Friends().Code), Password: "segredo"})
	bia.until(t, "in", in)
}

// Somebody never seen waits on the board, without an address, until who hosts says yes. The next time they just enter.
func TestFriendsConfirm(t *testing.T) {
	together(t)
	ana, bia := player(t, "Ana"), player(t, "Bia")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true, Confirm: true}}); err != nil {
		t.Fatal(err)
	}
	ana.until(t, "the code", ready)
	bia.goTo(t, "127.0.0.21", Join{Where: string(ana.Friends().Code)})
	bia.until(t, "asked", func(st FriendsState) bool { return st.Phase == PhaseAsked && st.Host.Name == "Ana" })
	st := ana.until(t, "the request", func(st FriendsState) bool { return len(st.View.Asking) == 1 })
	if q := ana.requests(); len(q) != 1 || q[0].Name != "Bia" { // today's screens
		t.Error(q)
	}
	time.Sleep(3 * knockEach)
	if len(ana.hosting().links) != 0 {
		t.Error("a link before the yes")
	}
	if err := ana.Act(hub.Act{Do: hub.Accept, ID: st.View.Asking[0].ID}); err != nil {
		t.Fatal(err)
	}
	bia.until(t, "in", in)
	ana.until(t, "to see her", func(st FriendsState) bool { return len(st.View.Members) == 2 })
	if g := ana.guests(); len(g) != 1 || g[0]["name"] != "Bia" {
		t.Error(g)
	}
	bia.LeaveServer()
	ana.until(t, "gone", func(st FriendsState) bool { return len(st.View.Members) == 1 })
	bia.goTo(t, "127.0.0.21", Join{Where: string(ana.Friends().Code)})
	bia.until(t, "in without a yes", in)
}

func endedMatch(winner string, points map[string]int) signaling.Ended {
	return signaling.Ended{Winner: winner, Points: points}
}

// newHosting is OpenServer on an address of this PC in place of a network, without the firewall.
func newHosting(t *testing.T, p *Panel, set hub.Settings, ip string) *hosting {
	t.Helper()
	old := findNetwork
	findNetwork = func(*Panel, Settings) (string, error) { return ip, nil }
	defer func() { findNetwork = old }()
	if err := p.OpenServer(ServerOptions{Settings: set, Network: true}); err != nil {
		t.Fatal(err)
	}
	p.until(t, "the code", ready)
	return p.hosting()
}

// The two long codes, copied by hand.
func TestFriendsByHand(t *testing.T) {
	together(t)
	ana, bia := player(t, "Ana"), player(t, "Bia")
	if _, err := ana.Invite(); err == nil {
		t.Error("an invitation to nowhere")
	}
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true}}); err != nil {
		t.Fatal(err)
	}
	invite, err := ana.Invite()
	if err != nil {
		t.Skip("no network on this PC:", err)
	}
	if ana.AnswerInvite(string(invite)) == nil {
		t.Error("took an invitation for an answer")
	}
	bia.goTo(t, "127.0.0.21", Join{Where: string(invite)})
	st := bia.until(t, "the answer", func(st FriendsState) bool { return st.Phase == PhaseReply })
	if err := ana.AnswerInvite(string(st.Reply)); err != nil {
		t.Fatal(err)
	}
	if st = bia.until(t, "in", in); st.Host.ID != ana.key().ID() || st.Host.Name != "Ana" || st.Reply != "" {
		t.Errorf("%+v", st)
	}
	if ana.AnswerInvite(string(st.Reply)) == nil {
		t.Error("the same invitation twice")
	}
}

// By the network: somebody with this version, and somebody who only knocks.
func TestFriendsByNetwork(t *testing.T) {
	together(t)
	ana, bia := player(t, "Ana"), player(t, "Bia")
	const ip = "127.66.0.1"
	h := newHosting(t, ana, hub.Settings{Name: "Sala", Public: true}, ip)
	bia.guest.seen[ana.key().ID()] = sighting{door.Found{Card: door.Card{Proto: door.Proto, ID: ana.key().ID(), Name: "Ana", Port: testPort}, IP: ip, Door: door.Port}, time.Now()}
	bia.goTo(t, "127.0.0.21", Join{Where: ana.key().ID()})
	// Bia's launcher talks from 127.0.0.1, which the hub takes for this PC: she is told so instead of getting in.
	if st := bia.until(t, "an end", func(st FriendsState) bool { return st.Phase == PhaseOver || st.Old }); st.View != nil {
		t.Errorf("%+v", st)
	}
	old := door.NewKey().ID()
	at := net.IPv4(127, 66, 0, 9)
	if a := ana.knocked(old, "Antigo", at); a.State != door.Open || !h.hub.Inside(at.String()) {
		t.Error(a)
	}
	ana.until(t, "the old one", func(st FriendsState) bool { return len(st.View.Members) == 2 })
	if err := ana.kick(old); err != nil {
		t.Error(err)
	}
	if a := ana.knocked(old, "Antigo", at); a.State != door.Refused || h.hub.Inside(at.String()) {
		t.Error(a)
	}
	pass := hub.Secret("x")
	if err := ana.Act(hub.Act{Do: hub.Change, Settings: &hub.Settings{Name: "Sala", Password: &pass}}); err != nil {
		t.Fatal(err)
	}
	if a := ana.knocked(door.NewKey().ID(), "Outro", net.IPv4(127, 66, 0, 10)); a.State != door.Refused || !ana.hidden() {
		t.Error("an old launcher got into a server with a password:", a)
	}
}

// What the screens change with the server open is kept, and the ones of before still read.
func TestFriendSettings(t *testing.T) {
	p := player(t, "Ana")
	if f := p.FriendSettings(); f != friendDefaults() {
		t.Errorf("%+v", f)
	}
	os.WriteFile(p.r().PanelSettings(), []byte(`{"mode":"host","player_name":"Leon","port":5080,"rev":2}`), 0o644) // 1.0.2
	if s := p.load(); s.PlayerName != "Leon" || s.Together != friendDefaults() {
		t.Errorf("%+v", s.Together)
	}
	f := friendDefaults()
	f.Color, f.Chat.Seconds, f.Chat.Sound, f.TellFriends, f.Server.Name, f.Server.Reserved = 99, 1000, false, false, "a\nb", 9
	if err := p.SaveFriendSettings(f); err != nil {
		t.Fatal(err)
	}
	g := p.FriendSettings()
	if g.Color != hub.Colors-1 || g.Chat.Seconds != 60 || g.Chat.Sound || g.TellFriends || g.Server.Name != "a b" || g.Server.Reserved != hub.MaxReserved {
		t.Errorf("%+v", g)
	}
	if s := p.clean(map[string]any{"bots": 3.0}); s.Together != g { // the other pages keep them
		t.Error("lost by another page")
	}
	if p.saveOverlay(overlay.Chat{Style: "box", Place: "top_left", Size: 2, Seconds: 0, Key: overlay.Off}, true) != nil {
		t.Error("not saved")
	}
	if s := p.overlayState(); s.Chat != (overlay.Chat{Style: "box", Place: "top_left", Size: 2, Key: overlay.Off}) || !s.Quiet || p.FriendSettings().Server != g.Server {
		t.Errorf("%+v", s.Chat)
	}
	a, b := p.load(), p.load()
	b.Together.Chat.Size = 1
	if needsRestart(a, b) {
		t.Error("the chat asks for a restart")
	}
}

func TestPlacesAndMutes(t *testing.T) {
	p := player(t, "Ana")
	id := func() string { return door.NewKey().ID() }
	bia, leon := id(), id()
	p.FavoritePlace(bia, "Bia", "Noite", true)
	p.roster.visited(leon, "Leon", "RPD")
	for i := range maxPlaces + 5 {
		p.roster.place(id(), "x", "", func(x *Place) { x.Last = int64(i + 1) })
	}
	if l := p.Places(); len(l) != maxPlaces || l[0].ID != bia || l[1].ID != leon {
		t.Error(len(l), l[:2])
	}
	p.FavoritePlace(bia, "", "", false) // never there: nothing is left of it
	if l := p.Places(); l[0].ID == bia || len(l) != maxPlaces-1 {
		t.Error(l[0])
	}
	p.MutePerson(bia, true)
	again := &Panel{Root: p.Root}
	again.roster.open(again.r().Friends(), nil)
	if !again.roster.person(bia, "Bia").Muted || len(again.Places()) != maxPlaces-1 {
		t.Error("not kept")
	}
	if x := p.roster.person(id(), "leon"); !x.Twin || x.Met {
		t.Error("somebody with a known name passes for them:", x)
	}
	if x := p.roster.person(leon, "Leon"); x.Twin || !x.Met || x.Friend {
		t.Error(x)
	}
	if err := p.Befriend(leon, "Leon"); err != nil || !p.roster.person(leon, "Leon").Friend {
		t.Error(err)
	}
}

// The next match changes with the server running, and nothing asks for a restart afterwards.
func TestNextMatch(t *testing.T) {
	together(t)
	p := player(t, "Ana")
	if res := p.start(p.load()); res != started {
		t.Fatal(res)
	}
	since := p.since
	if err := p.NextMatch(MatchChoices{Minutes: 10}); err != nil {
		t.Fatal(err)
	}
	st := p.status()
	if st["restart_needed"] == true || p.since != since || p.load().MatchMin != 10 {
		t.Error("restart needed:", st["restart_needed"])
	}
	var script map[string]any
	b, _ := os.ReadFile(p.r().BotScript())
	json.Unmarshal(b, &script)
	if script["match_seconds"] != 600.0 {
		t.Error(script["match_seconds"])
	}
	if err := p.NextMatch(MatchChoices{Bots: 3}); err == nil { // no maps for them to walk on
		t.Error("bots without maps")
	}
}

func (p *Panel) found(t *testing.T, what string, ok func(ServerList) bool) ServerList {
	t.Helper()
	for end := time.Now().Add(40 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		p.RefreshServers()
		for p.Servers().Loading {
			time.Sleep(5 * time.Millisecond)
		}
		if l := p.Servers(); ok(l) {
			return l
		} else if time.Now().After(end) {
			t.Fatalf("never: %s. Now %+v", what, l)
		}
	}
}

func one(l ServerList) bool { return len(l.Servers) == 1 }

// From the list to inside, for the three kinds, with nothing but what the card says.
func TestFriendsListed(t *testing.T) {
	c := together(t)
	ana, bia := player(t, "Ana"), player(t, "Bia")
	id := ana.key().ID()
	if l := bia.found(t, "nobody", func(ServerList) bool { return true }); l.Trouble != ListEmpty {
		t.Error(l.Trouble)
	}
	short, pass, other := hub.Secret("curta"), hub.Secret("abacaxi-9"), hub.Secret("banana-10")
	if ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true, Password: &short}}) == nil {
		t.Fatal("a short password in the public list")
	}
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true}}); err != nil {
		t.Fatal(err)
	}
	listed := func(st FriendsState) bool { return st.Listed }
	ana.until(t, "in the list", listed)
	x := bia.found(t, "Ana in the list", one).Servers[0]
	if x.ID != id || x.Name != "Sala" || x.HostName != "Ana" || x.Entry != listing.Free || x.Players != 1 || x.Person.Friend {
		t.Errorf("%+v", x)
	}
	if l := ana.found(t, "herself", func(ServerList) bool { return true }); len(l.Servers) != 0 {
		t.Error("her own server is there to join")
	}
	if x.Door == string(ana.Friends().Code) {
		t.Error("the code for friends is in the list")
	}
	bia.goTo(t, "127.0.0.21", Join{Where: id})
	bia.until(t, "in a free one", in)
	bia.LeaveServer()

	// worn out: another door by itself
	c.mu.Lock()
	var worn func()
	for _, m := range c.open {
		if m.over.Err() == nil && m.host.Worn != nil {
			worn = m.host.Worn
		}
	}
	c.mu.Unlock()
	worn()
	bia.found(t, "another door", func(l ServerList) bool { return one(l) && l.Servers[0].Door != x.Door })
	bia.goTo(t, "127.0.0.21", Join{Where: id})
	bia.until(t, "in by the new door", in)
	bia.LeaveServer()

	set := func(s hub.Settings, want string) {
		t.Helper()
		s.Name = "Sala"
		err := ana.Act(hub.Act{Do: hub.Change, Settings: &s})
		var no *hub.Error
		if errors.As(err, &no); want == "" && err != nil || want != "" && (no == nil || no.Code != want) {
			t.Fatal(err)
		}
	}
	set(hub.Settings{Public: true, Password: &short}, hub.ErrShort)
	set(hub.Settings{Public: true, Password: &pass}, "")
	bia.found(t, "a password", func(l ServerList) bool { return one(l) && l.Servers[0].Entry == listing.Password })
	bia.goTo(t, "127.0.0.21", Join{Where: id})
	if st := bia.until(t, "asked for it", over); st.Answer.State != hub.Password || st.Answer.Wrong {
		t.Errorf("%+v", st)
	}
	bia.goTo(t, "127.0.0.21", Join{Where: id, Password: other})
	if st := bia.until(t, "wrong", over); st.Answer.State != hub.Password || !st.Answer.Wrong || st.Direct {
		t.Errorf("%+v", st)
	}
	bia.goTo(t, "127.0.0.21", Join{Where: id, Password: pass})
	bia.until(t, "in with a password", in)
	bia.LeaveServer()
	old := bia.Servers().Servers[0].Door
	set(hub.Settings{Public: true, Password: &other}, "")
	bia.found(t, "a door for the new password", func(l ServerList) bool { return one(l) && l.Servers[0].Door != old })
	bia.goTo(t, "127.0.0.21", Join{Where: id, Password: other})
	bia.until(t, "in with the new password", in)
	bia.LeaveServer()

	none := hub.Secret("")
	set(hub.Settings{Public: true, Confirm: true, Password: &none}, "")
	bia.found(t, "confirm", func(l ServerList) bool { return one(l) && l.Servers[0].Entry == listing.Confirm })
	caio := player(t, "Caio")
	caio.found(t, "Ana in the list", one)
	caio.goTo(t, "127.0.0.22", Join{Where: id})
	st := ana.until(t, "the request", func(st FriendsState) bool { return len(st.View.Asking) == 1 })
	if l := bia.overlayPlaces(); len(l) != 1 || l[0].Server != "Sala" {
		t.Error(l)
	}
	if len(ana.hosting().links) > 1 || caio.Friends().Direct {
		t.Error("a link before the yes")
	}
	if err := ana.Act(hub.Act{Do: hub.Accept, ID: st.View.Asking[0].ID}); err != nil {
		t.Fatal(err)
	}
	caio.until(t, "in after the yes", in)
	caio.LeaveServer()

	set(hub.Settings{Password: &pass}, "") // private: out of the list
	ana.until(t, "out of the list", func(st FriendsState) bool { return !st.Listed })
	bia.found(t, "nobody again", func(l ServerList) bool { return len(l.Servers) == 0 && l.Trouble == ListEmpty })
	set(hub.Settings{Public: true, Password: &none}, "")
	bia.found(t, "back", one)
	if err := ana.CloseServer(); err != nil {
		t.Fatal(err)
	}
	bia.found(t, "the goodbye", func(l ServerList) bool { return len(l.Servers) == 0 })
}

// Without internet, or with the list full of rubbish, the screen can say which. Many refreshes at once are one.
func TestServersTrouble(t *testing.T) {
	c := together(t)
	p := player(t, "Ana")
	c.list.set(true, false)
	p.found(t, "no internet", func(l ServerList) bool { return l.Trouble == ListOffline })
	c.list.set(false, true)
	p.found(t, "rubbish", func(l ServerList) bool { return l.Trouble == ListSpoiled })
	p.shelf.mu.Lock()
	p.shelf.busy = true
	p.shelf.mu.Unlock()
	n := c.list.asked.Load()
	for range 50 {
		p.RefreshServers()
	}
	if c.list.asked.Load() != n {
		t.Error("read twice at the same time")
	}
	bia, leon := door.NewKey().ID(), door.NewKey().ID()
	p.FavoritePlace(bia, "Bia", "", true)
	p.Befriend(leon, "Leon")
	if k := p.knownHosts(); len(k) != 2 {
		t.Error(len(k))
	}
}
