// Package overlay is everything of RE:NASCIDO that shows over the game: the panel that a key opens at the right side, so
// the player does not need to leave the game to accept a friend, talk or change the next match, and what comes by itself
// (internal/hud): the chat, the notices, the votes and the achievements.
//
// They are ordinary windows of this program that stay on top. Nothing is put inside the game, its memory is not
// touched. A room's password is typed in it with key presses (password.go). The keys are caught with a low-level
// keyboard hook, because the game swallows RegisterHotKey keys, and only while the game is open and in front
// (internal/typing).
//
//   - overlay.go          what the launcher tells the overlay, and the news worth a notice
//   - friends.go          the same for the server of friends (internal/hub)
//   - panel.go            the panel: its tabs, where the player is and what each key does
//   - rows.go             the lines of each tab
//   - pad.go              the controller
//   - draw_windows.go     how the panel looks
//   - panel_windows.go    its window
//   - overlay_windows.go  following the game, and the threads
//
// Everything without "windows" in the name has no Windows in it, so it can be tested.
package overlay

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strings"

	"renascido/internal/canvas"
	"renascido/internal/hub"
	"renascido/internal/hud"
	"renascido/internal/sfx"
	"renascido/internal/typing"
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
	Key                  string // one of Keys, or Off
	Pad                  string // one of Chords, or Off
	HasPad               bool   // there is a controller; the overlay finds out by itself
	PadPS                int    // 4 or 5 if it is one of PlayStation; the same
	Quiet                bool   // no notices over the game
	SkipIntro            bool   // skip the logos the game opens with
	InMatch              bool
	Chat                 Chat // how the player wants the chat
	SoundCut             int  // how much quieter than full the sounds are: 0 = full, 100 = off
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

// Source connects the overlay to the panel. State, Do and Logo are always there. The others may be nil, and then what
// depends on them does not show. They are called one at a time, away from the windows, and may take their time.
type Source struct {
	State func() State
	// Do runs a panel action ("start", "restart", "panel", "fbots", "level " with a number, or "accept " and "refuse " with a Request's ID) and returns the message to show.
	Do   func(action string, m Match) string
	Logo []byte // PNG

	Friends func(ctx context.Context, mark uint64) Friends // waits until something is not as it was at mark; 0 = now
	Act     func(hub.Act) error                            // on the server the player hosts or is on
	Mute    func(id string, on bool)                       // only for this player
	Bans    func() []hub.Ban
	Next    func(m Match, fill bool) error // changes the next match without touching the one going on
	Save    func(c Chat, quiet bool) error // the settings of what shows over the game
	Open    func(page string)              // brings the launcher to the front at a page: "host", "join", "code", "won" or "place " with a Place's ID
	Won     func() []Trophy                // all the achievements
	Places  func() []Place                 // the servers this player was on, the best first
}

// Trophy is an achievement in the list of the panel.
type Trophy struct {
	Title, About string
	Earned       bool
}

// Place is a server the player was on.
type Place struct{ ID, Name, Server string }

// stageNames are the maps of the launcher, in its order: the number of a map is its place here.
var stageNames = []string{"Aleatório", "Delegacia", "Casa dos Baker", "Vilarejo", "Tutorial", "Área de treino"}
var minutes = []int{0, 1, 2, 3, 4, 7, 10, 15, 20, 30} // the panel's list; 0 = the game's 5

// values are the choices of one line and which one is in use.
func (m Match) values(id, lang string) (l []string, at int) {
	switch id {
	case "bots":
		return []string{"1", "2", "3", "4", "5"}, max(0, min(m.Bots, 5)-1)
	case "stage":
		for _, n := range stageNames {
			l = append(l, tr(lang, n))
		}
		if m.Stage < 0 || m.Stage >= len(stageNames) {
			return append(l, tr(lang, "Outro")), len(l)
		}
		return l, m.Stage
	}
	for i, n := range minutes {
		if n == m.Minutes {
			at = i
		}
		if n == 0 {
			n = 5
		}
		l = append(l, fmt.Sprintf("%d min", n))
	}
	return l, at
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

// hint is what the player should know now, for the lines that explain nothing by themselves.
func hint(s State) string {
	t := func(text string, args ...any) string { return tr(s.Lang, text, args...) }
	switch {
	case s.Host != "" && s.Room == "":
		return t("Partida Padrão > Organizar partida. Sem senha.")
	case s.Host != "":
		return t("Entrar na Sala: %s digita a senha.", passwordKey)
	case !s.Server:
		return t("O jogo só conecta com ele ligado.")
	case s.Room != "" && s.RoomPlayers != 1:
		return t("%d pessoas. Aqui não entram bots.", s.RoomPlayers)
	case s.Room != "":
		return t("1 pessoa. Aqui não entram bots: chame um amigo.")
	case s.Online:
		for _, g := range s.Guests {
			if g.State == "queue" {
				return t("%s já está procurando. Só falta você.", short(g.Name, 16))
			}
		}
		return t("Todos: Partida Padrão > Organizar partida. Sem senha.")
	}
	return t("No jogo: Partida Padrão > Organizar partida.")
}

// where is how the place of a player reads in the list.
var where = map[string]string{"": "Fora do jogo", "menu": "No menu", "queue": "Procurando partida", "room": "Na sala", "match": "Na partida",
	"silent": "Sem resposta", "left": "Saiu do jogo", "dropped": "A conexão caiu", "title": "Na tela inicial"}

// toOpen is what opens the panel, for a notice that asks for something: the key, or the buttons if there is no key.
func toOpen(s State) string {
	if s.Key != Off && s.Key != "" {
		return s.Key
	}
	if s.HasPad {
		return chordName(s.Pad, s.PadPS)
	}
	return ""
}

// asks adds to a notice the key of the panel and what it does.
func asks(s State, n hud.Notice, does string) hud.Notice {
	if n.Key = toOpen(s); n.Key != "" {
		n.Does = does
	}
	return n
}

// greeting is the notice of a game that opened: which key opens the panel.
func greeting(now State) (n []hud.Notice) {
	if o := opens(now); now.Game && o != "" {
		n = append(n, hud.Notice{Tone: hud.Good, Title: "RE:NASCIDO", Text: o})
	}
	return n
}

// news compares two looks at the state and says what is worth a notice over the game. The password of a room is never in
// one: a stream would show it to everybody.
func news(old, now State) (n []hud.Notice) {
	if !now.Game {
		return nil
	}
	t := func(text string, args ...any) string { return tr(now.Lang, text, args...) }
	say := func(tone hud.Tone, title, text string) {
		n = append(n, hud.Notice{Tone: tone, Title: title, Text: text})
	}
	if old.Game && old.Server && !now.Server {
		say(hud.Bad, t("O servidor foi desligado"), "")
	}
	if now.Room != "" && now.Room != old.Room {
		say(hud.Calm, t("A sala com senha foi aberta"), t("Na caixa da senha, aperte %s", passwordKey))
	}
	asked := map[string]bool{}
	for _, q := range old.Requests {
		asked[q.ID] = true
	}
	for _, q := range now.Requests {
		if !asked[q.ID] {
			n = append(n, asks(now, hud.Notice{Tone: hud.Wait, Title: t("%s quer entrar", short(q.Name, 14))}, t("Responder")))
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
		switch name := short(g.Name, 16); g.State {
		case "menu":
			if was == "" || was == "left" || was == "dropped" {
				say(hud.Good, t("%s entrou no jogo", name), "")
			}
		case "queue":
			say(hud.Good, t("%s já está procurando partida", name), "")
		case "room":
			say(hud.Good, t("%s: na sala", name), "")
		case "left":
			say(hud.Calm, t("%s: saiu do jogo", name), "")
		case "dropped":
			say(hud.Wait, t("%s: a conexão caiu", name), "")
		}
	}
	return n
}

// newsSound is what there is to hear in the same changes as news.
func newsSound(old, now State) (id sfx.ID, ok bool) {
	if !now.Game {
		return 0, false
	}
	for _, q := range now.Requests {
		if !slices.ContainsFunc(old.Requests, func(o Request) bool { return o.ID == q.ID }) {
			return sfx.Request, true // nothing here matters more
		}
	}
	gone := func(state string) bool { return state == "" || state == "left" || state == "dropped" }
	for _, g := range now.Guests {
		i := slices.IndexFunc(old.Guests, func(o Guest) bool { return o.Name == g.Name })
		switch {
		case i < 0 || gone(old.Guests[i].State) == gone(g.State):
		case !gone(g.State):
			return sfx.Joined, true
		case g.State != "":
			id, ok = sfx.Left, true
		}
	}
	return id, ok
}

// opens tells what opens the panel, "" = nothing does.
func opens(s State) string {
	if c := chordName(s.Pad, s.PadPS); c != "" && s.HasPad {
		return tr(s.Lang, "Segure %s para abrir o painel", c)
	}
	if s.Key == Off || s.Key == "" {
		return ""
	}
	return tr(s.Lang, "%s abre o painel por cima do jogo", canvas.KeyMark(s.Key))
}

// short keeps a name from pushing the rest of its row out.
func short(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r)
}

// off tells that the player wants nothing of ours to answer: then the keyboard is not looked at, and neither the chat nor
// the votes show over the game. The notices and the achievements have their own settings.
func off(s State) bool { return Keys[s.Key] == 0 && Chords[s.Pad] == 0 }

// shortcuts are the keys to look for while the game is in front.
func shortcuts(s State, f Friends) (k hud.Keys) {
	if !s.Game || off(s) {
		return k
	}
	if k.Panel = Keys[s.Key]; k.Panel != 0 && !s.InMatch {
		// The game must not get this V: its password box would write it in front of the password. In a match there is
		// nothing to type, and the key goes on to the game as it is.
		k.Others = []uint32{typing.Ctrl | 'V'}
	}
	if f.View != nil {
		if k.Write = writeKey(s); k.Write != 0 && k.Write == k.Panel { // the panel keeps its key
			k.Write = writeKeys[Fallback(s.Key)]
		}
	}
	return k
}
