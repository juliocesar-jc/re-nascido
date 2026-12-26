package overlay

import (
	"strings"
	"testing"
)

func ids(l []line) string {
	var r []string
	for _, x := range l {
		r = append(r, x.id)
	}
	return strings.Join(r, " ")
}

func TestLines(t *testing.T) {
	m := Match{Bots: 3}
	for _, c := range []struct {
		s    State
		m    Match
		want string
	}{
		{State{Match: m}, m, "back start panel"},
		{State{Server: true, Match: m}, m, "back bots stage minutes stop panel"},
		{State{Server: true, Match: m}, Match{Bots: 4}, "back bots stage minutes restart stop panel"},
		{State{Server: true, Recorded: true, Match: m}, Match{Bots: 4}, "back stop panel"},
		{State{Server: true, Online: true, Match: m}, m, "back stop panel"},
		{State{Server: true, Online: true, Match: m, Requests: []Request{{"a1", "Ana"}}}, m, "accept a1 refuse a1 back stop panel"},
		{State{Server: true, Online: true, Room: "0042", Match: m}, m, "back copy stop panel"},
	} {
		if got := ids(lines(c.s, c.m)); got != c.want {
			t.Errorf("%+v: %s, want %s", c.s, got, c.want)
		}
	}
	for _, l := range lines(State{Server: true, Match: m}, Match{Bots: 1}) { // what throws people out asks first
		if (l.id == "stop" || l.id == "restart") != (l.confirm != "") {
			t.Errorf("%s: confirm %q", l.id, l.confirm)
		}
	}
}

func TestTurn(t *testing.T) {
	m := Match{Bots: 5}
	if m = m.turn("bots", 1); m.Bots != 1 {
		t.Error(m)
	}
	if m = m.turn("bots", -1); m.Bots != 5 {
		t.Error(m)
	}
	if m = m.turn("stage", -1); m.Stage != 3 || m.text("stage") != "Vilarejo" {
		t.Error(m)
	}
	if m = m.turn("minutes", 1); m.Minutes != 1 || m.text("minutes") != "1 min" {
		t.Error(m)
	}
	if m = m.turn("minutes", -1); m.Minutes != 0 || m.text("minutes") != "5 min" {
		t.Error(m)
	}
	if m = (Match{Bots: 0, Stage: 5, Minutes: 99}).turn("stage", 1).turn("minutes", -1).turn("bots", 1); m != (Match{1, 1, 30}) {
		t.Error("values from outside the lists:", m)
	}
}

func TestNews(t *testing.T) {
	g := func(state string) State {
		return State{Game: true, Server: true, Online: true, Key: "F8", Guests: []Guest{{"Leon", state}}}
	}
	say := func(a, b State) string { return strings.Join(news(a, b), "|") }
	closed := g("")
	closed.Game = false
	if got := say(closed, g("")); got != "F8 abre o RE:Nascido por cima do jogo" {
		t.Error(got)
	}
	for _, c := range [][3]string{{"", "menu", "Leon entrou no jogo"}, {"menu", "room", "Leon: na sala"}, {"room", "match", ""},
		{"room", "menu", ""}, {"match", "dropped", "Leon: a conexão caiu"}, {"menu", "left", "Leon: saiu do jogo"}, {"menu", "menu", ""},
		{"menu", "silent", ""}} {
		if got := say(g(c[0]), g(c[1])); got != c[2] {
			t.Errorf("%s -> %s: %q", c[0], c[1], got)
		}
	}
	room := g("menu")
	room.Room = "0042"
	if got := say(g("menu"), room); got != "Senha da sala: 0042. F8 para copiar" || say(room, room) != "" {
		t.Error(got)
	}
	asks := g("menu")
	asks.Requests = []Request{{"a1", "Ana"}}
	if got := say(g("menu"), asks); got != "Ana quer entrar. F8 para aceitar" || say(asks, asks) != "" {
		t.Error(got)
	}
	if say(room, closed) != "" {
		t.Error("a notice without the game open")
	}
	off := g("menu")
	off.Server, off.Guests = false, nil
	if got := say(g("menu"), off); got != "O servidor foi desligado" {
		t.Error(got)
	}
}

func TestInvite(t *testing.T) {
	if got := invite(State{Room: "0042"}); !strings.Contains(got, "0042") {
		t.Error(got)
	}
}
