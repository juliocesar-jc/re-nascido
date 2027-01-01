package panel

import (
	"context"
	"strings"
	"testing"
	"time"

	"renascido/internal/hub"
	"renascido/internal/takeover"
)

// No test finds the game of this PC open: the ones that need it say so themselves.
func init() { playing = func() bool { return false } }

// night is a server of Ana with some people in it, whose launchers take over fast.
func night(t *testing.T, set hub.Settings, names ...string) (*corner, *Panel, []*Panel) {
	t.Helper()
	if testing.Short() {
		t.Skip("it takes some seconds")
	}
	c := together(t)
	oldTaking, oldOnline, oldGiven := taking, hasInternet, givenUp
	t.Cleanup(func() { taking, hasInternet, givenUp = oldTaking, oldOnline, oldGiven })
	taking = takeover.Timing{Look: time.Second, Patience: 3 * time.Second, Find: 3 * time.Second, Turn: 8 * time.Second, Hold: 10 * time.Second,
		Few: 30 * time.Second, End: 40 * time.Second, Keep: time.Minute}
	hasInternet = func(context.Context) bool { return true }
	ana := player(t, "Ana")
	var all []*Panel
	for _, n := range names {
		all = append(all, player(t, n))
	}
	set.Name = "Sala"
	if err := ana.OpenServer(ServerOptions{Settings: set}); err != nil {
		t.Fatal(err)
	}
	ana.until(t, "the code", ready)
	for i, p := range all {
		pass := hub.Secret("")
		if set.Password != nil {
			pass = *set.Password
		}
		p.goTo(t, "127.0.0."+string(rune('2'))+string(rune('1'+i)), Join{Where: string(ana.Friends().Code), Password: pass})
		p.until(t, names[i]+" in", in)
	}
	return c, ana, all
}

// follows waits until everybody has a plan with n people, and gives the names of who comes next.
func follows(t *testing.T, host *Panel, n int) (next []string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		h := host.hosting()
		h.mu.Lock()
		v := h.view
		h.mu.Unlock()
		if p := h.group.Plan(); v != nil && len(p.Members) == n {
			time.Sleep(1500 * time.Millisecond) // for heirs and trust, looked at once a second, and for it to arrive
			for _, id := range h.group.Plan().Next {
				next = append(next, nameIn(v, id))
			}
			return next
		}
		if time.Now().After(end) {
			t.Fatal("the plan has", len(h.group.Plan().Members), "of", n)
		}
	}
}

// silence is the internet of who hosts gone, without a word to anybody.
func silence(p *Panel) {
	h := p.hosting()
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, x := range h.links {
		x.link.Silence()
	}
}

func crash(p *Panel) { silence(p); p.CloseServer() }

func hosts(st FriendsState) bool { return st.Hosting && ready(st) }

func on(name string) func(FriendsState) bool {
	return func(st FriendsState) bool {
		return st.Phase == PhaseThere && in(st) && st.Host.Name == name && st.View.Members[0].Name == name
	}
}

// chat proves that a and b talk, both ways.
func chat(t *testing.T, a, b *Panel, text string) {
	t.Helper()
	for i, x := range [][2]*Panel{{a, b}, {b, a}} {
		said := text + strings.Repeat("!", i)
		if err := x[0].Act(hub.Act{Do: hub.Say, Text: said}); err != nil {
			t.Fatal(err)
		}
		x[1].until(t, said, func(st FriendsState) bool {
			for _, e := range st.Events {
				if e.Kind == hub.EvChat && e.Text == said {
					return true
				}
			}
			return false
		})
	}
}

func took(st FriendsState, by string) (n int, before bool) {
	for _, e := range st.Events {
		if e.Kind == hub.EvTook && e.Name == by {
			n++
		}
		before = before || e.Kind == hub.EvChat && e.Text == "antes"
	}
	return n, before
}

// A public server: only somebody Ana knew may go on with it. Who was sent out stays out, and it is not in the list until
// who hosts now says so.
func TestTakeoverPublic(t *testing.T) {
	c, ana, all := night(t, hub.Settings{Public: true, Welcome: "oi"}, "Bia", "Caio", "Eva")
	bia, caio, eva := all[0], all[1], all[2]
	ana.Befriend(bia.key().ID(), "Bia")
	chat(t, ana, caio, "antes")
	ana.hosting().hub.Match(caio.key().ID(), map[string]int{caio.key().ID(): 9})
	if err := ana.Act(hub.Act{Do: hub.Kick, ID: eva.key().ID()}); err != nil {
		t.Fatal(err)
	}
	if st := eva.until(t, "Eva out", over); st.Answer.Why != hub.WhyKicked {
		t.Errorf("%+v", st.Answer)
	}
	if next := follows(t, ana, 3); len(next) != 1 || next[0] != "Bia" {
		t.Fatal("next:", next)
	}
	old := ana.Friends().Code
	began := time.Now()
	crash(ana)
	st := caio.until(t, "Caio is told", func(st FriendsState) bool { return st.Phase == PhaseFell })
	if st.Fall.Next.Name != "Bia" || st.Fall.Here || st.Fall.Nobody || st.View == nil || !st.Fall.Until.After(time.Now()) {
		t.Errorf("%+v", st.Fall)
	}
	st = bia.until(t, "Bia hosts", hosts)
	caio.until(t, "Caio on Bia's", on("Bia"))
	t.Log("back after", time.Since(began).Round(time.Second/10))
	v := caio.Friends().View
	if s := v.Server; s.Name != "Sala" || s.Welcome != "oi" || s.Public || !s.Locked || !s.Owes || v.Matches != 1 || len(v.Score) != 1 || v.Score[0].Points != 9 {
		t.Errorf("%+v", v)
	}
	if st.Code == old || st.Code == "" {
		t.Error("the same code")
	}
	chat(t, bia, caio, "depois")
	for _, p := range all[:2] {
		if n, before := took(p.Friends(), "Bia"); n != 1 || !before {
			t.Error("events:", n, before)
		}
	}
	if code, text := state("127.0.0.22"); code != 200 || !strings.Contains(text, "RE-NASCIDO") {
		t.Error("the game of Caio:", code, text)
	}
	eva.goTo(t, "127.0.0.23", Join{Where: string(bia.Friends().Code)})
	if st := eva.until(t, "Eva still out", over); st.Answer.State != hub.Refused || st.Direct {
		t.Errorf("%+v", st)
	}
	if bia.Friends().Listed {
		t.Error("in the list without a yes")
	}
	none := hub.Secret("")
	if err := bia.Act(hub.Act{Do: hub.Change, Settings: &hub.Settings{Name: "Da Bia", Public: true, Confirm: true, Password: &none}}); err != nil {
		t.Fatal(err)
	}
	st = bia.until(t, "in the list", func(st FriendsState) bool { return st.Listed })
	if s := st.View.Server; s.Owes || s.Locked || s.Name != "Da Bia" {
		t.Errorf("%+v", s)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if bia.FriendSettings().Server.Name == "Sala" {
		t.Error("the choices of Bia for her own server changed")
	}
}

// A private server: everybody there may go on with it, whom Ana chose first. The password is not known to them, so it
// goes on locked until they set one.
func TestTakeoverPassword(t *testing.T) {
	pass := hub.Secret("segredo")
	_, ana, all := night(t, hub.Settings{Password: &pass}, "Bia", "Caio")
	bia, caio := all[0], all[1]
	if err := ana.Act(hub.Act{Do: hub.MakeHeir, ID: caio.key().ID()}); err != nil {
		t.Fatal(err)
	}
	bia.until(t, "the heir", func(st FriendsState) bool { return st.View.Heir == caio.key().ID() })
	if next := follows(t, ana, 3); len(next) != 2 || next[0] != "Caio" {
		t.Fatal("next:", next)
	}
	crash(ana)
	st := caio.until(t, "Caio hosts", hosts)
	bia.until(t, "Bia on Caio's", on("Caio"))
	if s := st.View.Server; !s.Owes || !s.Locked || s.Public || s.Password {
		t.Errorf("%+v", s)
	}
	dan := player(t, "Dan")
	dan.goTo(t, "127.0.0.24", Join{Where: string(caio.Friends().Code), Password: pass})
	if st := dan.until(t, "Dan stays out", over); st.Answer.Why != hub.WhyLocked {
		t.Errorf("%+v", st.Answer)
	}
	other := hub.Secret("outra")
	if err := caio.Act(hub.Act{Do: hub.Change, Settings: &hub.Settings{Name: "Sala", Password: &other, Locked: true}}); err != nil {
		t.Fatal(err)
	}
	dan.goTo(t, "127.0.0.24", Join{Where: string(caio.Friends().Code), Password: other})
	dan.until(t, "Dan in", in)
	if st := caio.Friends(); st.View.Server.Owes || st.View.Server.Locked {
		t.Errorf("%+v", st.View.Server)
	}
	chat(t, caio, bia, "oi")
}

// Nobody Ana knew: it ends, and says why.
func TestTakeoverNobody(t *testing.T) {
	_, ana, all := night(t, hub.Settings{Public: true}, "Bia", "Caio")
	givenUp = 6 * time.Second
	if next := follows(t, ana, 3); len(next) != 0 {
		t.Fatal("next:", next)
	}
	crash(ana)
	for _, p := range all {
		p.until(t, "nobody can", func(st FriendsState) bool { return st.Phase == PhaseFell && st.Fall.Nobody })
	}
	for _, p := range all {
		if st := p.until(t, "the end", over); !strings.Contains(st.Problem, "ninguém que pudesse assumir") {
			t.Error(st.Problem)
		}
	}
}

// Ana was only without internet. The others went on: her server ends by itself, and she is asked whether to go there.
func TestTakeoverHostReturns(t *testing.T) {
	_, ana, all := night(t, hub.Settings{Public: true}, "Bia", "Caio")
	bia, caio := all[0], all[1]
	ana.Befriend(bia.key().ID(), "Bia")
	follows(t, ana, 3)
	gameIP = "127.0.0.20" // where the game of Ana will look
	silence(ana)
	ana.stop() // all of them are on this PC, and two servers have no room here
	bia.until(t, "Bia hosts", hosts)
	caio.until(t, "Caio on Bia's", on("Bia"))
	st := ana.until(t, "Ana is asked", func(st FriendsState) bool { return st.Phase == PhaseReplaced })
	if st.Hosting || st.Host.Name != "Bia" || ana.hosting() != nil || ana.running() || ana.onlineIP() != "" {
		t.Errorf("%+v", st)
	}
	if err := ana.FollowServer(); err != nil {
		t.Fatal(err)
	}
	ana.until(t, "Ana on Bia's", on("Bia"))
	bia.until(t, "three", func(st FriendsState) bool { return len(st.View.Members) == 3 })
	chat(t, ana, caio, "voltei")
	if code, _ := state("127.0.0.20"); code != 200 {
		t.Error("the game of Ana:", code)
	}
	// and now Ana is a guest like any other
	bia.Befriend(caio.key().ID(), "Caio")
	follows(t, bia, 3)
	crash(bia)
	caio.until(t, "Caio hosts", hosts)
	ana.until(t, "Ana on Caio's", on("Caio"))
}

// Ana leaves and lets the others go on, at once. Closing for everybody is another thing, and nobody goes on after it.
func TestPassServer(t *testing.T) {
	_, ana, all := night(t, hub.Settings{Public: true}, "Bia", "Caio")
	bia, caio := all[0], all[1]
	follows(t, ana, 3)
	if ana.PassServer() == nil || ana.hosting() == nil {
		t.Error("left it to nobody")
	}
	ana.Befriend(bia.key().ID(), "Bia")
	time.Sleep(2 * time.Second)
	if err := ana.PassServer(); err != nil {
		t.Fatal(err)
	}
	bia.until(t, "Bia hosts", hosts)
	caio.until(t, "Caio on Bia's", on("Bia"))
	if st := ana.Friends(); st.Phase != PhaseNone || ana.running() {
		t.Errorf("%+v", st)
	}
	bia.Befriend(caio.key().ID(), "Caio")
	follows(t, bia, 2)
	if err := bia.CloseServer(); err != nil {
		t.Fatal(err)
	}
	if st := caio.until(t, "closed", over); st.Answer.Why != hub.WhyClosed {
		t.Errorf("%+v", st)
	}
	time.Sleep(taking.Look)
	if caio.hosting() != nil {
		t.Error("somebody went on with a server that was closed")
	}
}
