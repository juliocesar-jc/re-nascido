package panel

import (
	"testing"
	"time"

	"renascido/internal/hub"
)

// A friend who opens a public server is found without reading the list. A private server never is, nor somebody this
// player does not know, and who does not want it told says so.
func TestRefreshKnown(t *testing.T) {
	c := together(t)
	ana, bia := player(t, "Ana"), player(t, "Bia")
	look := func() []ListedServer {
		t.Helper()
		was := bia.Servers().KnownAt
		bia.RefreshKnown()
		for end := time.Now().Add(5 * time.Second); bia.Servers().KnownAt.Equal(was); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("no answer")
			}
		}
		return bia.Servers().Servers
	}
	pass := hub.Secret("segredo")
	n := c.list.asked.Load()
	if bia.RefreshKnown(); c.list.asked.Load() != n {
		t.Error("went to the board with nobody to look for")
	}
	bia.Befriend(ana.key().ID(), "Ana")
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Escondida", Password: &pass}}); err != nil {
		t.Fatal(err)
	}
	ana.until(t, "the code", ready)
	time.Sleep(300 * time.Millisecond)
	if l := look(); len(l) != 0 {
		t.Error("a private server was told about:", l)
	}
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Aberta", Public: true}}); err != nil {
		t.Fatal(err)
	}
	ana.until(t, "in the list", func(st FriendsState) bool { return st.Listed })
	l := look()
	if len(l) != 1 || l[0].ID != ana.key().ID() || !l[0].Person.Friend || l[0].Quiet || !bia.Servers().At.IsZero() {
		t.Fatalf("%+v", l)
	}
	ana.CloseServer()
	if l = look(); len(l) != 0 {
		t.Error("still there after the goodbye")
	}
	f := ana.FriendSettings()
	f.TellFriends = false
	ana.SaveFriendSettings(f)
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Aberta", Public: true}}); err != nil {
		t.Fatal(err)
	}
	ana.until(t, "in the list", func(st FriendsState) bool { return st.Listed })
	if l = look(); len(l) != 1 || !l[0].Quiet {
		t.Errorf("%+v", l)
	}
}

// Who takes over can be chosen before they are here, until who hosts chooses again.
func TestHeirBeforeOpening(t *testing.T) {
	together(t)
	ana, bia := player(t, "Ana"), player(t, "Bia")
	id := bia.key().ID()
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Name: "Sala", Public: true}, Heir: id}); err != nil {
		t.Fatal(err)
	}
	if ana.FriendSettings().Server.Heir != id {
		t.Error("it is not kept")
	}
	at := ana.until(t, "the code", ready).Code
	bia.goTo(t, "127.0.0.21", Join{Where: string(at)})
	bia.until(t, "Bia in", in)
	ana.until(t, "the heir", func(st FriendsState) bool { return st.View.Heir == id })
	if err := ana.Act(hub.Act{Do: hub.MakeHeir}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if ana.Friends().View.Heir != "" {
		t.Error("the choice made by hand was undone")
	}
}

// The choice of who may come in is for a public server with no password, and the other kinds leave it alone.
func TestConfirmIsKept(t *testing.T) {
	pass, none := hub.Secret("segredo"), hub.Secret("")
	c := ServerChoices{Confirm: true, Region: "sa", Heir: "x", Network: true}
	c = c.with(hub.Settings{Name: "a", Public: true, Password: &pass})
	if !c.Confirm || !c.Password || c.Region != "sa" || c.Heir != "x" || !c.Network {
		t.Errorf("%+v", c)
	}
	if c = c.with(hub.Settings{Password: &pass}); !c.Confirm || c.Public {
		t.Errorf("%+v", c)
	}
	if c = c.with(hub.Settings{Public: true, Password: &none}); c.Confirm || c.Password {
		t.Errorf("%+v", c)
	}
}

// The overlay says who is taking over.
func TestOverlayHeir(t *testing.T) {
	p := player(t, "Ana")
	st := FriendsState{Phase: PhaseFell, Fall: &Fall{}}
	st.Fall.Next.Name = "Bia"
	if f := p.overlayFriends(st); f.Heir != "Bia" {
		t.Error(f.Heir)
	}
	st.Fall = &Fall{Here: true}
	if f := p.overlayFriends(st); f.Heir != "Ana" {
		t.Error(f.Heir)
	}
	st = FriendsState{Phase: PhaseThere, Direct: true, View: &hub.View{You: "x", Heir: "x"}}
	if !p.overlayFriends(st).Chosen {
		t.Error("not told that they were chosen")
	}
	if st.NotMe = true; p.overlayFriends(st).Chosen {
		t.Error("they said no")
	}
	st = FriendsState{Phase: PhaseFell}
	st.Fall = &Fall{Nobody: true}
	if f := p.overlayFriends(st); f.Heir != "" {
		t.Error(f.Heir)
	}
}
