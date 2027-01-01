package panel

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"renascido/internal/direct"
	"renascido/internal/hub"
)

// near puts somebody in the server of p who came by the network of the house, and keeps them there.
func near(t *testing.T, p *Panel, name, pass string) (id string) {
	t.Helper()
	h := p.hosting()
	id = player(t, name).key().ID()
	if a := h.hub.Join(id, hub.Profile{Name: name}, "192.168.0.50", hub.PasswordKey(pass, p.key().ID())); a.State != hub.In {
		t.Fatalf("%+v", a)
	}
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	go func() {
		for ctx.Err() == nil {
			c, done := context.WithTimeout(ctx, time.Second)
			h.hub.Poll(c, id, hub.Mark{})
			done()
			time.Sleep(200 * time.Millisecond)
		}
	}()
	return id
}

// The others went on without Ana, and somebody of the house is still on her server: it does not end by itself.
func TestTakeoverSomebodyStays(t *testing.T) {
	for _, follow := range []bool{true, false} {
		t.Run(map[bool]string{true: "follow", false: "stay"}[follow], func(t *testing.T) {
			pass := hub.Secret("segredo")
			_, ana, all := night(t, hub.Settings{Password: &pass}, "Bia", "Caio")
			bia, caio := all[0], all[1]
			follows(t, ana, 3)
			near(t, ana, "Nico", "segredo")
			h := ana.hosting()
			ana.until(t, "Nico", func(st FriendsState) bool { return len(st.View.Members) == 4 })
			next := h.group.Plan().Next[0]
			if next != bia.key().ID() {
				bia, caio = caio, bia
			}
			name := nameIn(h.view, next)
			gameIP = "127.0.0.20"
			silence(ana)
			ana.stop() // all of them are on this PC, and two servers have no room here
			bia.until(t, "another host", hosts)
			caio.until(t, "the other guest there", on(name))
			st := ana.until(t, "Ana is asked", func(st FriendsState) bool { return st.Elsewhere.Name == name })
			if !st.Hosting || ana.hosting() != h || !h.hub.Inside("192.168.0.50") {
				t.Fatalf("her server ended: %+v", st)
			}
			if !follow {
				ana.StayServer()
				if st := ana.Friends(); st.Elsewhere.ID != "" || !st.Hosting || ana.FollowServer() == nil {
					t.Errorf("%+v", st)
				}
				return
			}
			if err := ana.FollowServer(); err != nil {
				t.Fatal(err)
			}
			ana.until(t, "Ana there", on(name))
			if h.hub.Inside("192.168.0.50") || ana.hosting() != nil {
				t.Error("two servers")
			}
		})
	}
}

// Ana chooses Bia, makes the server public with a name of her own and goes. The PC of Bia is in no list, lets nobody new
// in, and obeys nobody Ana had chosen.
func TestTakeoverIsClosed(t *testing.T) {
	pass, none := hub.Secret("segredo"), hub.Secret("")
	_, ana, all := night(t, hub.Settings{Password: &pass}, "Bia", "Caio")
	bia, caio := all[0], all[1]
	ana.Act(hub.Act{Do: hub.MakeHelp, ID: caio.key().ID(), On: true})
	if err := ana.Act(hub.Act{Do: hub.MakeHeir, ID: bia.key().ID()}); err != nil {
		t.Fatal(err)
	}
	follows(t, ana, 3)
	if err := ana.Act(hub.Act{Do: hub.Change, Settings: &hub.Settings{Name: "NOME FEIO", Welcome: "feio", Public: true, Password: &none}}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	crash(ana)
	bia.until(t, "Bia hosts", hosts)
	caio.until(t, "Caio there", on("Bia"))
	time.Sleep(time.Second)
	st := bia.Friends()
	if s := st.View.Server; st.Listed || s.Public || !s.Locked || !s.Owes || st.View.Members[1].Role != hub.Member {
		t.Errorf("%+v %+v", st, s)
	}
	if bia.hosting().heirs.trusts(caio.key().ID()) {
		t.Error("somebody Bia does not know may be the next host of a server that was public")
	}
	caio.LeaveServer()
	bia.until(t, "Caio left", func(st FriendsState) bool { return len(st.View.Members) == 1 })
	caio.goTo(t, "127.0.0.22", Join{Where: string(st.Code)})
	caio.until(t, "Caio back with the new code", in)
	eva := player(t, "Eva")
	eva.goTo(t, "127.0.0.24", Join{Where: string(st.Code)})
	if st := eva.until(t, "Eva stays out", over); st.Answer.Why != hub.WhyLocked {
		t.Errorf("%+v", st.Answer)
	}
}

// Who is chosen says no, for this server or for all of them, and who hosts hears of it.
func TestHeirRefuses(t *testing.T) {
	pass := hub.Secret("segredo")
	_, ana, all := night(t, hub.Settings{Password: &pass}, "Bia", "Caio")
	bia, caio := all[0], all[1]
	id := bia.key().ID()
	if next := follows(t, ana, 3); len(next) != 2 {
		t.Fatal(next)
	}
	choose := func() {
		if err := ana.Act(hub.Act{Do: hub.MakeHeir, ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	choose()
	bia.until(t, "Bia knows", func(st FriendsState) bool { return st.View.Heir == id })
	bia.TakeOverHere(false)
	st := ana.until(t, "Ana knows", func(st FriendsState) bool { return st.HeirNo.ID == id && st.View.Heir == "" })
	if st.HeirNo.Name != "Bia" || !bia.Friends().NotMe {
		t.Errorf("%+v", st.HeirNo)
	}
	next := func(want ...string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			got := ana.hosting().group.Plan().Next
			slices.Sort(got)
			slices.Sort(want)
			if slices.Equal(got, want) {
				return
			}
			if time.Now().After(end) {
				t.Fatal("next:", got, "want", want)
			}
		}
	}
	next(caio.key().ID())
	choose()
	ana.until(t, "no again", func(st FriendsState) bool { return st.HeirNo.ID == id && st.View.Heir == "" })
	bia.TakeOverHere(true)
	next(id, caio.key().ID())
	f := caio.FriendSettings()
	if !f.TakeOver {
		t.Error("it is not on from the beginning")
	}
	f.TakeOver = false
	if err := caio.SaveFriendSettings(f); err != nil {
		t.Fatal(err)
	}
	next(id)
}

// A file of before this setting does not say no.
func TestTakeOverUnsaid(t *testing.T) {
	p := player(t, "Ana")
	file := p.r().PanelSettings()
	if err := os.WriteFile(file, []byte(`{"together":{"tell_friends":false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if f := p.FriendSettings(); f.TellFriends || !f.TakeOver {
		t.Errorf("%+v", f)
	}
}

// One key that makes links and never comes in has one of them.
func TestOneKeyOneLink(t *testing.T) {
	together(t)
	ana, bia, caio := player(t, "Ana"), player(t, "Bia"), player(t, "Caio")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true}}); err != nil {
		t.Fatal(err)
	}
	code := string(ana.until(t, "the code", ready).Code)
	m, _ := direct.OpenMeeting(code)
	n := 0
	for range maxLinks {
		l, err := joinMeeting(context.Background(), m, bia.side("Bia", false), func(*direct.Link) error { return nil }, func(direct.Found, bool) {})
		if err != nil {
			break
		}
		defer l.Close()
		n++
	}
	h := ana.hosting()
	h.mu.Lock()
	links := len(h.links)
	h.mu.Unlock()
	if links != 1 || n != maxLinks {
		t.Error(n, "links made by one key, and", links, "of them there")
	}
	began := time.Now()
	caio.goTo(t, "127.0.0.22", Join{Where: code})
	caio.until(t, "Caio in", in)
	if d := time.Since(began); d > 5*time.Second {
		t.Error("Caio waited", d)
	}
}

// Requests that nobody answers give their places when others need them, after some time.
func TestGhostsGiveWay(t *testing.T) {
	c := together(t)
	old := pendFair
	t.Cleanup(func() { pendFair = old })
	ana, caio := player(t, "Ana"), player(t, "Caio")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true, Confirm: true}}); err != nil {
		t.Fatal(err)
	}
	code := string(ana.until(t, "the code", ready).Code)
	g := haunt(t, c, ana)
	for range maxPending - keptPending {
		g.ask(nil)
	}
	ana.until(t, "all of them ask", func(st FriendsState) bool { return len(st.View.Asking) == maxPending-keptPending })
	caio.goTo(t, "127.0.0.22", Join{Where: code})
	if st := caio.until(t, "too soon", over); st.Answer.Why != hub.WhyBusy {
		t.Errorf("%+v", st.Answer)
	}
	h := ana.hosting()
	h.mu.Lock()
	pendFair = time.Second
	h.mu.Unlock()
	time.Sleep(time.Second)
	caio.goTo(t, "127.0.0.22", Join{Where: code})
	id := caio.key().ID()
	ana.until(t, "Caio asks", func(st FriendsState) bool {
		return slices.ContainsFunc(st.View.Asking, func(a hub.Asker) bool { return a.ID == id })
	})
	if err := ana.Act(hub.Act{Do: hub.Accept, ID: id}); err != nil {
		t.Fatal(err)
	}
	caio.until(t, "Caio in", in)
	if n := g.open(); n != maxPending-keptPending-1 {
		t.Error(n, "ghosts left")
	}
}
