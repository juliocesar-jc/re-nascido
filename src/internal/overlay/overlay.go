// Package overlay is the small window over the game: a key opens it, so the player does not need to leave the game to
// see the room code, who is connected, or to change the next match.
//
// It is an ordinary window of this program that stays on top. Nothing is put inside the game, its memory is not
// touched. A room's password is typed in it with key presses (password.go). The key is caught with a low-level
// keyboard hook, because the game swallows RegisterHotKey keys, and the key is only taken while the game is open.
//
//   - overlay.go          what it shows and what each line does (no Windows in it, so it can be tested)
//   - overlay_windows.go  the windows themselves
package overlay

import (
	"fmt"
	"image"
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

// isGameExe tells whether a process name is the game: the usual names or the configured external game executable.
func isGameExe(name, configured string) bool {
	return strings.EqualFold(name, "ReNascido.exe") || strings.EqualFold(name, "Reverse.exe") ||
		(configured != "" && strings.EqualFold(name, configured))
}

// Guest is an invited player and where they are (see lobby.Presence).
type Guest struct{ Name, State string }

// Request is someone who wants to join and waits for an answer.
type Request struct{ ID, Name string }

// State is what the overlay shows; the panel fills it in.
type State struct {
	Lang                 string // "pt", "en" or "es"
	Server, Online, Game bool
	Recorded             bool   // the mode with the recorded bot: nothing to choose for the next match
	FillBots             bool   // with the server open to friends: bots take the seats left in the public match, never in a private room
	Room                 string // code of the open private room, "" = none
	RoomPlayers          int
	Host                 string // the friend whose server the player is on, "" = none
	Guests               []Guest
	Requests             []Request
	Match                Match
	Level                int    // of the bots: 0 easy to 3 nightmare, or OwnLevel
	HasOwn               bool   // the player has made a difficulty in the launcher
	Key                  string // one of Keys, or Off
	Pad                  string // one of Chords, or Off
	HasPad               bool   // there is a controller; the overlay finds out by itself
	Quiet                bool   // no notices over the game
	SkipIntro            bool   // skip the logos the game opens with
	InMatch              bool
}

// Won is an achievement to tell about: its name, what it asked for, a picture (nil = none) and how many were won.
type Won struct {
	Lang, Title, About string
	Pic                image.Image
	N, Of              int
}

// Match is what can be changed for the next match against bots.
type Match struct{ Bots, Stage, Minutes int }

// OwnLevel is the difficulty the player made in the launcher.
const OwnLevel = 4

var levelNames = []string{"Fácil", "Médio", "Difícil", "Pesadelo", "Personalizada"}

// turnLevel is the difficulty a step to a side. The player's own is among them once there is one.
func turnLevel(level, step int, own bool) int {
	n := OwnLevel
	if own || level == OwnLevel {
		n++
	}
	return ((level+step)%n + n) % n
}

// Source connects the overlay to the panel.
type Source struct {
	State func() State
	// Do runs a panel action ("start", "stop", "restart", "panel", "level " with a number, or "accept " and "refuse " with a Request's ID) and returns the message to show.
	Do   func(action string, m Match) string
	Logo []byte // PNG
}

var stageNames = []string{"Aleatório", "Delegacia", "Casa dos Baker", "Vilarejo"}
var minutes = []int{0, 1, 2, 3, 4, 7, 10, 15, 20, 30} // the panel's list; 0 = the game's 5

func (m Match) text(id, lang string) string {
	switch id {
	case "bots":
		return fmt.Sprint(m.Bots)
	case "stage":
		if m.Stage >= 0 && m.Stage < len(stageNames) {
			return tr(lang, stageNames[m.Stage])
		}
		return tr(lang, "Outro")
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
	var l []line
	t := func(text string, args ...any) string { return tr(s.Lang, text, args...) }
	for _, q := range s.Requests { // first of all: someone is waiting
		l = append(l, line{id: "accept " + q.ID, label: t("Aceitar %s", short(q.Name, 16))}, line{id: "refuse " + q.ID, label: t("Recusar %s", short(q.Name, 16))})
	}
	l = append(l, line{id: "back", label: t("Voltar ao jogo")})
	if s.Room != "" {
		if !s.InMatch {
			l = append(l, line{id: "type", label: t("Digitar a senha no jogo")})
		}
		l = append(l, line{id: "copy", label: t("Copiar senha da sala")})
	}
	if s.Server && !s.Online && !s.Recorded {
		for _, x := range [][2]string{{"bots", "Bots"}, {"stage", "Mapa"}, {"minutes", "Duração"}} {
			l = append(l, line{id: x[0], label: t(x[1]), value: m.text(x[0], s.Lang)})
		}
		if m != s.Match {
			l = append(l, line{id: "restart", label: t("Aplicar mudanças"), confirm: t("Reinicia o servidor e sai da partida. Confirmar?")})
		}
	}
	if s.Host == "" && s.Server && !s.Recorded && (!s.Online || s.FillBots) && s.Level >= 0 && s.Level < len(levelNames) { // changed at once
		l = append(l, line{id: "level", label: t("Dificuldade"), value: t(levelNames[s.Level])})
	}
	switch {
	case s.Host != "": // their server, not ours
	case s.Online:
		if s.FillBots { // changed at once, with the server open
			l = append(l, line{id: "fbots", label: t("Completar Partida Padrão com bots: ligado")})
		} else {
			l = append(l, line{id: "fbots", label: t("Completar Partida Padrão com bots: desligado")})
		}
		l = append(l, line{id: "stop", label: t("Fechar para os amigos"), confirm: t("Encerra a partida de todos. Confirmar?")})
	case s.Server:
		l = append(l, line{id: "stop", label: t("Desligar servidor"), confirm: t("Tira você da partida. Confirmar?")})
	default:
		l = append(l, line{id: "start", label: t("Ligar o servidor só neste PC")})
	}
	return append(l, line{id: "panel", label: t("Abrir o RE:NASCIDO")})
}

// headline is the title and the text under it.
func headline(s State) (title, text string) {
	t := func(text string, args ...any) string { return tr(s.Lang, text, args...) }
	switch {
	case s.Host != "" && s.Room == "":
		return t("No servidor de %s", short(s.Host, 16)), t("Partida Padrão > Organizar partida. Sem senha.")
	case s.Host != "":
		return t("Sala %s", s.Room), t("Entrar na Sala: %s digita a senha.", passwordKey)
	case !s.Server:
		return t("Servidor desligado"), t("O jogo só conecta com ele ligado.")
	case len(s.Requests) == 1:
		return t("%s quer entrar", short(s.Requests[0].Name, 16)), t("Você só precisa aceitar uma vez.")
	case len(s.Requests) > 1:
		return t("%d pessoas querem entrar", len(s.Requests)), t("Você só precisa aceitar cada uma vez.")
	case s.Room != "":
		if s.RoomPlayers != 1 {
			return t("Sala %s", s.Room), t("%d pessoas. Aqui não entram bots.", s.RoomPlayers)
		}
		return t("Sala %s", s.Room), t("1 pessoa. Aqui não entram bots: chame um amigo.")
	case s.Online:
		for _, g := range s.Guests {
			if g.State == "queue" {
				return t("Aberto para os amigos"), t("%s já está procurando. Só falta você.", short(g.Name, 16))
			}
		}
		return t("Aberto para os amigos"), t("Todos: Partida Padrão > Organizar partida. Sem senha.")
	}
	return t("Servidor ligado"), t("No jogo: Partida Padrão > Organizar partida.")
}

// where is how a guest's state reads in the list.
var where = map[string]string{"": "ainda não entrou", "menu": "com o jogo aberto", "queue": "procurando partida", "room": "na sala", "match": "na partida",
	"silent": "sem resposta", "left": "saiu do jogo", "dropped": "a conexão caiu"}

// news compares two looks at the state and says what is worth a notice over the game.
func news(old, now State) []string {
	if !now.Game {
		return nil
	}
	t := func(text string, args ...any) string { return tr(now.Lang, text, args...) }
	key := func(text, more string) string { // more is what the key does about it
		if now.Key != Off {
			text += t(more, now.Key)
		}
		return text
	}
	var n []string
	if !old.Game && now.Key != Off {
		n = append(n, opens(now))
	}
	if old.Game && old.Server && !now.Server {
		n = append(n, t("O servidor foi desligado"))
	}
	if now.Room != "" && now.Room != old.Room {
		n = append(n, roomNews(now))
	}
	asked := map[string]bool{}
	for _, q := range old.Requests {
		asked[q.ID] = true
	}
	for _, q := range now.Requests {
		if !asked[q.ID] {
			n = append(n, key(t("%s quer entrar", short(q.Name, 16)), ". %s para aceitar"))
		}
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
				n = append(n, t("%s entrou no jogo", g.Name))
			}
		case "queue":
			n = append(n, t("%s já está procurando partida", g.Name))
		case "room":
			n = append(n, t("%s: na sala", g.Name))
		case "left":
			n = append(n, t("%s: saiu do jogo", g.Name))
		case "dropped":
			n = append(n, t("%s: a conexão caiu", g.Name))
		}
	}
	return n
}

// roomNews tells the password of the room that opened. On a friend's server it is there to be typed.
func roomNews(s State) string {
	if s.Host != "" && s.Key != Off {
		return tr(s.Lang, "Senha da sala: %s. Na caixa da senha, aperte %s", s.Room, passwordKey)
	}
	return tr(s.Lang, "Senha da sala: %s", s.Room)
}

// opens tells what opens this window.
func opens(s State) string {
	if c := chordName(s.Pad); c != "" && s.HasPad {
		return tr(s.Lang, "Segure %s para abrir o RE:NASCIDO", c)
	}
	return tr(s.Lang, "%s abre o RE:NASCIDO por cima do jogo", s.Key)
}

// short keeps a name from pushing the rest of its row out.
func short(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r)
}
