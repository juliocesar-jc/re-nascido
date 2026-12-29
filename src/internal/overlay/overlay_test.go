package overlay

import (
	"maps"
	"os"
	"regexp"
	"slices"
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
		{State{Server: true, Match: m}, m, "back bots stage minutes level stop panel"},
		{State{Server: true, Match: m}, Match{Bots: 4}, "back bots stage minutes restart level stop panel"},
		{State{Server: true, Recorded: true, Match: m}, Match{Bots: 4}, "back stop panel"},
		{State{Server: true, Online: true, Match: m}, m, "back fbots stop panel"},
		{State{Server: true, Online: true, FillBots: true, Match: m}, m, "back level fbots stop panel"},
		{State{Server: true, Host: "Ana", FillBots: true, Match: m}, m, "back bots stage minutes panel"},
		{State{Server: true, Online: true, Match: m, Requests: []Request{{"a1", "Ana"}}}, m, "accept a1 refuse a1 back fbots stop panel"},
		{State{Server: true, Online: true, Room: "0042", Match: m}, m, "back type copy fbots stop panel"},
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
	if m = m.turn("stage", -1); m.Stage != 3 || m.text("stage", "pt") != "Vilarejo" {
		t.Error(m)
	}
	if m = m.turn("minutes", 1); m.Minutes != 1 || m.text("minutes", "pt") != "1 min" {
		t.Error(m)
	}
	if m = m.turn("minutes", -1); m.Minutes != 0 || m.text("minutes", "pt") != "5 min" {
		t.Error(m)
	}
	if m = (Match{Bots: 0, Stage: 5, Minutes: 99}).turn("stage", 1).turn("minutes", -1).turn("bots", 1); m != (Match{1, 1, 30}) {
		t.Error("values from outside the lists:", m)
	}
}

func TestTurnLevel(t *testing.T) {
	for _, c := range []struct {
		level, step int
		own         bool
		want        int
	}{{0, 1, false, 1}, {3, 1, false, 0}, {0, -1, false, 3}, {3, 1, true, OwnLevel}, {0, -1, true, OwnLevel}, {OwnLevel, 1, true, 0}, {OwnLevel, -1, false, 3}} {
		if got := turnLevel(c.level, c.step, c.own); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
	for _, l := range lines(State{Server: true, Level: 3}, Match{}) {
		if l.id == "level" && (l.value != "Pesadelo" || l.confirm != "") {
			t.Errorf("%+v", l)
		}
	}
}

func TestNews(t *testing.T) {
	g := func(state string) State {
		return State{Game: true, Server: true, Online: true, Key: "F8", Guests: []Guest{{"Leon", state}}}
	}
	say := func(a, b State) string { return strings.Join(news(a, b), "|") }
	closed := g("")
	closed.Game = false
	if got := say(closed, g("")); got != "F8 abre o RE:NASCIDO por cima do jogo" {
		t.Error(got)
	}
	for _, c := range [][3]string{{"", "menu", "Leon entrou no jogo"}, {"menu", "room", "Leon: na sala"}, {"menu", "queue", "Leon já está procurando partida"}, {"queue", "match", ""}, {"room", "match", ""},
		{"room", "menu", ""}, {"match", "dropped", "Leon: a conexão caiu"}, {"menu", "left", "Leon: saiu do jogo"}, {"menu", "menu", ""},
		{"menu", "silent", ""}} {
		if got := say(g(c[0]), g(c[1])); got != c[2] {
			t.Errorf("%s -> %s: %q", c[0], c[1], got)
		}
	}
	room := g("menu")
	room.Room = "0042F"
	if got := say(g("menu"), room); got != "Senha da sala: 0042F" || say(room, room) != "" {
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

// Everything shown exists in the three languages, with the same blanks.
func TestLanguages(t *testing.T) {
	blanks := regexp.MustCompile(`%[sd]`)
	for pt, w := range texts {
		for _, s := range w {
			if s == "" || strings.Join(blanks.FindAllString(s, -1), "") != strings.Join(blanks.FindAllString(pt, -1), "") {
				t.Errorf("%q: %q", pt, s)
			}
		}
	}
	for _, s := range append(slices.Clone(stageNames), slices.Collect(maps.Values(where))...) {
		if _, ok := texts[s]; !ok {
			t.Errorf("no translation of %q", s)
		}
	}
	used := regexp.MustCompile(`(?:\bt\(|\btr\([\w.]+, |\bkey\(.*, )"([^"]+)"`)
	n := 0
	for _, f := range []string{"overlay.go", "overlay_windows.go", "won_windows.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range used.FindAllStringSubmatch(string(b), -1) {
			if n++; texts[m[1]][0] == "" {
				t.Errorf("%s: no translation of %q", f, m[1])
			}
		}
	}
	if n < 40 {
		t.Errorf("only %d uses found", n)
	}
	for lang, want := range map[string]string{"pt": "Partida Padrão", "en": "Standard Match", "es": "Partida para clasificación"} {
		if _, text := headline(State{Lang: lang, Server: true, Online: true}); !strings.Contains(text, want) {
			t.Errorf("%s: %q", lang, text)
		}
	}
}

// The line under the title and the notices have one line each: what does not fit is cut.
func TestFits(t *testing.T) {
	const long = "Nome Bem Comprido"
	guest := func(state string) []Guest { return []Guest{{Name: long[:16], State: state}} }
	open := State{Server: true, Online: true, Game: true, Key: "F11"}
	with := func(s State, f func(*State)) State { f(&s); return s }
	for _, lang := range []string{"pt", "en", "es"} {
		open.Lang = lang
		for _, s := range []State{open, {Lang: lang}, {Lang: lang, Server: true}, {Lang: lang, Host: long}, {Lang: lang, Host: long, Room: "3083E"},
			with(open, func(s *State) { s.Room, s.RoomPlayers = "3083E", 6 }), with(open, func(s *State) { s.Room, s.RoomPlayers = "3083E", 1 }), with(open, func(s *State) { s.Guests = guest("queue") }),
			with(open, func(s *State) { s.Requests = []Request{{"a", long}} }), with(open, func(s *State) { s.Requests = []Request{{"a", long}, {"b", long}} })} {
			if _, text := headline(s); len([]rune(text)) > 57 {
				t.Errorf("%s: too long under the title: %q", lang, text)
			}
		}
		for _, on := range []bool{true, false} { // the widest row, about 352 of the panel's 440 points
			for _, l := range lines(with(open, func(s *State) { s.FillBots = on }), Match{}) {
				if len([]rune(l.label)) > 48 {
					t.Errorf("%s: row too long: %q", lang, l.label)
				}
			}
		}
		for _, state := range []string{"menu", "queue", "room", "left", "dropped"} {
			for _, n := range news(with(open, func(s *State) { s.Guests = guest("") }), with(open, func(s *State) { s.Guests = guest(state) })) {
				if len([]rune(n)) > 57 {
					t.Errorf("%s: notice too long: %q", lang, n)
				}
			}
		}
	}
}

// Bots only fill the public match: the option names it, and a private room says that no bots join.
func TestNoBotsInARoom(t *testing.T) {
	for lang, want := range map[string][2]string{"pt": {"Partida Padrão", "não entram bots"}, "en": {"Standard Match", "No bots"}, "es": {"Partida para clasificación", "no entran bots"}} {
		s := State{Lang: lang, Server: true, Online: true, Room: "3083E"}
		for _, s.FillBots = range []bool{true, false} {
			for _, l := range lines(s, Match{}) {
				if l.id == "fbots" && !strings.Contains(l.label, want[0]) {
					t.Errorf("%s: %q", lang, l.label)
				}
			}
			for _, s.RoomPlayers = range []int{1, 2, 6} {
				if _, text := headline(s); !strings.Contains(text, want[1]) {
					t.Errorf("%s: %q", lang, text)
				}
			}
		}
	}
}
