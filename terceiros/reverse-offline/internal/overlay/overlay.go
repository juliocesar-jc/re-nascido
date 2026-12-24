// Package overlay is the small window over the game: a key opens it, so the player does not need to leave the
// game to see the room code, who is connected, or to change the next match.
//
// It is an ordinary window of this program that stays on top. Nothing is put inside the game, its memory is not
// touched and no keyboard hook is used: Windows itself calls us when the chosen key is pressed (RegisterHotKey),
// and the key is only taken while the game is open.
//
//   - overlay.go          what it shows and what each line does (no Windows in it, so it can be tested)
//   - overlay_windows.go  the windows themselves
package overlay

import (
	"fmt"
	"strings"
)

// Keys the player can choose, with their Windows codes. F12 is kept by Windows for debuggers.
var Keys = map[string]uint32{"F5": 0x74, "F6": 0x75, "F7": 0x76, "F8": 0x77, "F9": 0x78, "F10": 0x79, "F11": 0x7A}

const (
	DefaultKey = "F8"
	Off        = "off" // the player does not want the overlay
)

// ValidKey reports whether k can be saved as the overlay key.
func ValidKey(k string) bool { _, ok := Keys[k]; return ok || k == Off }

// Guest is an invited player and where they are (see lobby.Presence).
type Guest struct{ Name, State string }

// State is what the overlay shows; the panel fills it in.
type State struct {
	Server, Online, Game bool
	Recorded             bool   // the mode with the recorded bot: nothing to choose for the next match
	Room                 string // code of the open private room, "" = none
	RoomPlayers          int
	IP                   string // this PC's Radmin address
	Guests               []Guest
	Match                Match
	Key                  string // one of Keys, or Off
	Quiet                bool   // no notices over the game
}

// Match is what can be changed for the next match against bots.
type Match struct{ Bots, Stage, Minutes int }

// Source connects the overlay to the panel.
type Source struct {
	State func() State
	// Do runs a panel action ("start", "stop", "restart", "panel") and returns the message to show.
	Do   func(action string, m Match) string
	Logo []byte // PNG
}

var stageNames = []string{"Aleatório", "Delegacia", "Casa dos Baker", "Vilarejo"}
var minutes = []int{0, 1, 2, 3, 4, 7, 10, 15, 20, 30} // the panel's list; 0 = the game's 5

func (m Match) text(id string) string {
	switch id {
	case "bots":
		return fmt.Sprint(m.Bots)
	case "stage":
		if m.Stage >= 0 && m.Stage < len(stageNames) {
			return stageNames[m.Stage]
		}
		return "Outro"
	}
	if m.Minutes == 0 {
		return "5 min"
	}
	return fmt.Sprintf("%d min", m.Minutes)
}

// turn moves one choice a step to a side, going around at the ends.
func (m Match) turn(id string, step int) Match {
	around := func(v, n int) int { return ((v % n) + n) % n }
	switch id {
	case "bots":
		m.Bots = around(m.Bots-1+step, 5) + 1
	case "stage":
		if m.Stage >= len(stageNames) {
			m.Stage = 0
		}
		m.Stage = around(m.Stage+step, len(stageNames))
	case "minutes":
		at := 0
		for i, v := range minutes {
			if v == m.Minutes {
				at = i
			}
		}
		m.Minutes = minutes[around(at+step, len(minutes))]
	}
	return m
}

// line is one row the player can pick.
type line struct {
	id, label string
	value     string // shown between arrows; "" = a button
	confirm   string // what the row says after the first press; "" = acts at once
}

// lines is the menu for a state. m is what the player has picked for the next match, not applied yet.
func lines(s State, m Match) []line {
	l := []line{{id: "back", label: "Voltar ao jogo"}}
	if s.Room != "" {
		l = append(l, line{id: "copy", label: "Copiar convite da sala"})
	} else if s.Online && s.IP != "" {
		l = append(l, line{id: "copy", label: "Copiar o seu IP"})
	}
	if s.Server && !s.Online && !s.Recorded {
		for _, x := range [][2]string{{"bots", "Bots"}, {"stage", "Mapa"}, {"minutes", "Duração"}} {
			l = append(l, line{id: x[0], label: x[1], value: m.text(x[0])})
		}
		if m != s.Match {
			l = append(l, line{id: "restart", label: "Aplicar mudanças", confirm: "Reinicia o servidor e sai da partida. Confirmar?"})
		}
	}
	switch {
	case s.Online:
		l = append(l, line{id: "stop", label: "Fechar para os amigos", confirm: "Encerra a partida de todos. Confirmar?"})
	case s.Server:
		l = append(l, line{id: "stop", label: "Desligar servidor", confirm: "Tira você da partida. Confirmar?"})
	default:
		l = append(l, line{id: "start", label: "Ligar o servidor só neste PC"})
	}
	return append(l, line{id: "panel", label: "Abrir o painel completo"})
}

// headline is the title and the text under it.
func headline(s State) (title, text string) {
	switch {
	case !s.Server:
		return "Servidor desligado", "O jogo só conecta com ele ligado."
	case s.Room != "":
		n := "1 pessoa na sala."
		if s.RoomPlayers != 1 {
			n = fmt.Sprintf("%d na sala, contando os bots.", s.RoomPlayers)
		}
		return "Sala " + s.Room, n
	case s.Online:
		return "Aberto para os amigos", "Crie uma sala privada no jogo. O código aparece aqui."
	}
	return "Servidor ligado", "No jogo, procure uma partida pública."
}

// invite is the text copied for the friends.
func invite(s State) string {
	if s.Room == "" {
		return s.IP
	}
	if s.IP == "" || !s.Online {
		return "RE:Nascido: código da sala " + s.Room
	}
	return "RE:Nascido: a sala está aberta! Código: " + s.Room + ". IP do host: " + s.IP
}

var where = map[string]string{"": "ainda não entrou", "menu": "com o jogo aberto", "room": "na sala", "match": "na partida",
	"silent": "sem resposta", "left": "saiu do jogo", "dropped": "a conexão caiu"}

// news compares two looks at the state and says what is worth a notice over the game.
func news(old, now State) []string {
	if !now.Game {
		return nil
	}
	var n []string
	if !old.Game && now.Key != Off {
		n = append(n, now.Key+" abre o RE:Nascido por cima do jogo")
	}
	if old.Game && old.Server && !now.Server {
		n = append(n, "O servidor foi desligado")
	}
	if now.Room != "" && now.Room != old.Room {
		t := "Código da sala: " + now.Room
		if now.Key != Off {
			t += ". " + now.Key + " para copiar"
		}
		n = append(n, t)
	}
	before := map[string]string{}
	for _, g := range old.Guests {
		before[g.Name] = g.State
	}
	for _, g := range now.Guests {
		was, known := before[g.Name]
		if !known || was == g.State {
			continue
		}
		switch g.State {
		case "menu":
			if was == "" || was == "left" || was == "dropped" {
				n = append(n, g.Name+" entrou no jogo")
			}
		case "room", "left", "dropped":
			n = append(n, g.Name+": "+where[g.State])
		}
	}
	return n
}

// short keeps a name from pushing the rest of its row out.
func short(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r)
}
