package overlay

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"renascido/internal/hub"
	"renascido/internal/hud"
	"renascido/internal/sfx"
)

// Friends is the server of friends, hosted by the player or by somebody else. The launcher fills it in.
type Friends struct {
	Mark    uint64            // for the next question
	Hosting bool              // the server is of this PC
	Code    hub.Secret        // to give to friends, "" = none yet
	Host    string            // name of who hosts, as this player calls them
	Lost    bool              // the server stopped answering; it goes on trying
	Heir    string            // the server fell and this person is taking over now; "" = no such thing
	Chosen  bool              // who hosts wants this player to be that person, and they did not say no
	Answer  hub.Answer        // with no View: why
	View    *hub.View         // nil = not inside a server
	At      time.Time         // when View came
	Events  []hub.Event       // without those of who this player muted
	People  map[string]Person // by key
}

// Person is what this player knows of somebody.
type Person struct {
	Nick  string // how this player calls them, "" = by their name
	Muted bool   // only for this player
	Met   bool   // they were on the same server before
}

// Chat is how the player wants the chat over the game.
type Chat struct {
	Style   string // "text", "highlight" or "box"
	Place   string // "bottom_left", "top_left" or "top_right"
	Size    int    // 0 to 2
	Seconds int    // on the screen, 0 = always
	InMatch bool
	Key     string // opens the box to write in: one of Keys, or Off
	Sound   bool
}

var (
	chatStyles  = []string{"text", "highlight", "box"}
	chatPlaces  = []string{"bottom_left", "top_left", "top_right"}
	chatSizes   = []float64{.86, 1, 1.2}
	chatSeconds = []int{5, 10, 20, 0}
	chatKeys    = []string{Enter, "F6", "F7", "F9"}
)

// Look is the chat as this choice makes it, for who shows a sample of it.
func (c Chat) Look(lang string, inMatch bool) hud.Look {
	return c.look(State{Lang: lang, InMatch: inMatch})
}

// look is the same for who draws it. A place or a style of another version is taken for the first one.
func (c Chat) look(s State) hud.Look {
	return hud.Look{Style: hud.Style(max(0, slices.Index(chatStyles, c.Style))), Place: hud.Place(max(0, slices.Index(chatPlaces, c.Place))),
		Size: chatSizes[max(0, min(c.Size, 2))], Stays: time.Duration(c.Seconds) * time.Second, Hidden: s.InMatch && !c.InMatch, Match: s.InMatch,
		To: tr(s.Lang, "Todos"), Help: tr(s.Lang, "{Enter} envia · {Esc} fecha")}
}

// name is how this player calls somebody.
func (f Friends) name(id, name string) string {
	if n := f.People[id].Nick; n != "" {
		name = n
	}
	return short(name, 16)
}

func (f Friends) role() string {
	if f.View == nil {
		return ""
	}
	return f.View.Role
}

// me is this player in the list.
func (f Friends) me() hub.Someone {
	if f.View != nil {
		for _, m := range f.View.Members {
			if m.ID == f.View.You {
				return m
			}
		}
	}
	return hub.Someone{}
}

// same tells whether two looks are at the same server, open since the same time.
func same(a, b Friends) bool {
	return a.View != nil && b.View != nil && len(a.View.Members) > 0 && len(b.View.Members) > 0 && a.Hosting == b.Hosting && a.View.Server.Since == b.View.Server.Since && a.View.Members[0].ID == b.View.Members[0].ID
}

func tint(color int) [3]float64 { return hud.Tints[max(0, min(color, len(hud.Tints)-1))] }

// told is an event as a line of the chat; ok is false for what is not one.
func (f Friends) told(e hub.Event, lang string) (l hud.Line, ok bool) {
	t := func(text string, args ...any) string { return tr(lang, text, args...) }
	name := f.name(e.From, e.Name)
	switch e.Kind {
	case hub.EvChat:
		return hud.Line{Who: name, Text: e.Text, Tint: tint(e.Color)}, true
	case hub.EvJoined:
		l.Text = t("%s entrou", name)
	case hub.EvLeft:
		l.Text = t("%s saiu", name)
	case hub.EvReady:
		l.Text = t("%s marcou Pronto", name)
	case hub.EvAllReady:
		l.Text = t("Todos marcaram Pronto")
	case hub.EvDropped:
		l.Text = t("A conexão de %s caiu", name)
	case hub.EvTook:
		l.Text = t("%s hospeda agora", name)
	case hub.EvBack:
		l.Text = t("%s voltou", name)
	case hub.EvCall:
		l.Text = t("%s chamou para a partida", name)
	case hub.EvVote:
		l.Text = t("%s perguntou: %s", name, e.Text)
	case hub.EvResult:
		if l.Text = t("Votação: %s venceu", e.Text); e.Text == "" {
			l.Text = t("Votação: empate")
		}
	case hub.EvRoom:
		l.Text = t("A sala com senha foi aberta")
	default:
		return l, false
	}
	return l, true
}

// heard is what comes out of a new look at the server.
type heard struct {
	lines   []hud.Line
	notices []hud.Notice
	sounds  []sfx.ID // the launcher is silent about all of this while the game is open
	fresh   bool     // another server: what was on the screen goes away
}

const (
	slow = 150 // ms of ping that are worth a notice, and
	fine = 100 // what it has to come down to before another one
)

// sound is the one that matters most; message = the player wants to hear the chat.
func (h heard) sound(message bool) (id sfx.ID, ok bool) {
	for _, s := range h.sounds {
		if (s != sfx.Message || message) && (!ok || sfx.Weight(s) > sfx.Weight(id)) {
			id, ok = s, true
		}
	}
	return id, ok
}

// friendsNews compares two looks. slowNow is whether the player was already told that their ping is high; it comes back as
// it should be next time.
func friendsNews(old, now Friends, s State, slowNow bool) (h heard, slowThen bool) {
	t := func(text string, args ...any) string { return tr(s.Lang, text, args...) }
	tell := func(tone hud.Tone, title, text string) {
		h.notices = append(h.notices, hud.Notice{Tone: tone, Title: title, Text: text})
	}
	sound := func(id sfx.ID) { h.sounds = append(h.sounds, id) }
	if now.Heir != "" && now.Heir != old.Heir {
		tell(hud.Bad, t("%s caiu. %s está assumindo", short(cmp.Or(now.Host, old.Host), 12), short(now.Heir, 12)), t("Não feche o jogo"))
	}
	if now.Chosen && !old.Chosen {
		sound(sfx.Popup)
		tell(hud.Wait, t("%s escolheu você para assumir", short(now.Host, 12)), t("Se a conexão cair. Dá para recusar no launcher"))
	}
	v := now.View
	if v == nil {
		h.fresh = old.View != nil && now.Heir == "" // what they said goes away with them
		if old.View != nil && now.Heir == "" && !old.Hosting {
			n := hud.Notice{Tone: hud.Bad, Title: t("Você saiu do servidor")}
			switch a := now.Answer; {
			case a.Why == hub.WhyKicked:
				n.Title = t("Desconectaram você")
				if a.Reason != "" {
					n.Text = t("Motivo: %s", a.Reason)
				}
			case a.Why == hub.WhyBanned:
				n.Title = t("Baniram você deste servidor")
				if a.Reason != "" {
					n.Text = t("Motivo: %s", a.Reason)
				}
			case a.Why == hub.WhyClosed:
				n = asks(s, hud.Notice{Tone: hud.Calm, Title: t("O servidor foi fechado")}, t("Procurar outro"))
			case now.Lost || a.State == hub.Out:
				n.Title = t("A conexão com o servidor caiu")
			default: // the player left
				return h, false
			}
			sound(sfx.Refused)
			h.notices = append(h.notices, n)
		}
		return h, false
	}
	people := t("%d de %d pessoas", len(v.Members), v.Server.Seats)
	if !same(old, now) { // what was said before the player came is in the panel; it is not news
		h.fresh = true
		if !now.Hosting && old.Heir == "" {
			sound(sfx.Joined)
			tell(hud.Good, t("Você entrou em %s", short(v.Server.Name, 24)), people)
		}
		old = Friends{View: &hub.View{}, Events: now.Events}
	}
	if now.Heir == "" && old.Lost != now.Lost { // the host stopped answering, and the launcher goes on trying
		if now.Lost {
			sound(sfx.Refused)
			tell(hud.Bad, t("A conexão com o servidor caiu"), t("Tentando de novo. Dá para sair no launcher"))
		} else if same(old, now) {
			sound(sfx.Online)
			tell(hud.Good, t("A conexão voltou"), "")
		}
	}
	last := uint64(0)
	if n := len(old.Events); n > 0 {
		last = old.Events[n-1].ID
	}
	for _, e := range now.Events {
		if e.ID <= last {
			continue
		}
		if l, ok := now.told(e, s.Lang); ok {
			h.lines = append(h.lines, l)
		}
		mine, name := e.From == v.You && e.From != "", now.name(e.From, e.Name)
		switch e.Kind {
		case hub.EvChat:
			if !mine {
				sound(sfx.Message)
			}
		case hub.EvJoined:
			if !mine {
				sound(sfx.Joined)
				tell(hud.Good, t("%s entrou no servidor", name), people)
			}
		case hub.EvLeft:
			sound(sfx.Left)
			tell(hud.Calm, t("%s saiu do servidor", name), people)
		case hub.EvReady:
			if !mine {
				sound(sfx.Ready)
			}
		case hub.EvAllReady:
			sound(sfx.Ready)
			n := hud.Notice{Tone: hud.Good, Title: t("Todos marcaram Pronto")}
			if hub.May(v.Role, hub.Call) {
				n = asks(s, n, t("Chamar"))
			}
			h.notices = append(h.notices, n)
		case hub.EvDropped:
			sound(sfx.Left)
			tell(hud.Wait, t("A conexão de %s caiu", name), t("A vaga fica guardada por 3 minutos"))
		case hub.EvTook:
			sound(sfx.Online)
			if mine {
				tell(hud.Good, t("Você assumiu o servidor"), t("Ele está fechado para gente nova"))
			} else {
				tell(hud.Good, t("%s hospeda agora", name), people)
			}
		case hub.EvBack:
			sound(sfx.Joined)
			tell(hud.Good, t("%s voltou", name), people)
		case hub.EvCall:
			if !mine {
				tell(hud.Good, t("%s chama para a partida", name), t("Partida Padrão > Organizar partida"))
			}
			sound(sfx.Call)
		case hub.EvVote:
			if !mine {
				sound(sfx.Vote)
			}
		case hub.EvRoom:
			tell(hud.Calm, t("A sala com senha foi aberta"), t("Na caixa da senha, aperte %s", passwordKey))
		}
	}
	for _, q := range v.Asking {
		if slices.ContainsFunc(old.View.Asking, func(o hub.Asker) bool { return o.ID == q.ID }) {
			continue
		}
		n := hud.Notice{Tone: hud.Wait, Title: t("%s quer entrar", short(now.name(q.ID, q.Name), 14))}
		if !now.People[q.ID].Met {
			n.Text = t("Primeira vez que vocês se encontram")
		}
		sound(sfx.Request)
		h.notices = append(h.notices, asks(s, n, t("Responder")))
	}
	if l := now.me().Link; l != nil && v.Role != hub.Host {
		if l.Ping >= slow && !slowNow {
			slowNow = true
			tell(hud.Wait, t("Seu ping subiu para %d ms", l.Ping), t("Os golpes podem demorar a contar"))
		} else if l.Ping < fine {
			slowNow = false
		}
	}
	return h, slowNow
}

const resultStays = 8 * time.Second

// ballot is the vote as it shows over the game, nil = there is none. was is the one on the screen: a vote keeps its
// clock, and a result does not stay for ever.
func (f Friends) ballot(was *hud.Vote, lang string, now time.Time) *hud.Vote {
	if f.View == nil || f.View.Vote == nil {
		return nil
	}
	t := func(text string, args ...any) string { return tr(lang, text, args...) }
	v, me := f.View.Vote, f.View.You
	if was != nil && was.ID != v.ID {
		was = nil
	}
	o := &hud.Vote{ID: v.ID, Head: t("Votação de %s", short(v.By, 16)), Ask: v.Question, Mine: -1, Over: v.Over, Began: now}
	names := make([][]string, len(v.Options))
	for i, text := range v.Options {
		o.Choices = append(o.Choices, hud.Choice{Key: "F" + strconv.Itoa(i+1), Text: text})
	}
	for _, b := range v.Ballots {
		if b.Choice < 0 || b.Choice >= len(names) {
			continue
		}
		name := f.name(b.ID, b.Name)
		if b.ID == me {
			name, o.Mine = t("você"), b.Choice
		}
		names[b.Choice] = append(names[b.Choice], name)
		o.Choices[b.Choice].Votes++
	}
	for i := range names {
		o.Choices[i].Who = strings.Join(names[i], ", ")
	}
	for _, m := range f.View.Members {
		if m.Dropped == 0 {
			o.People++
		}
	}
	if v.Over {
		if o.Ends = now.Add(resultStays); was != nil && was.Over {
			o.Ends = was.Ends
		} else if was == nil {
			return nil // it had ended before we looked
		}
		var count []int
		for _, c := range o.Choices {
			count = append(count, c.Votes)
		}
		slices.SortFunc(count, func(a, b int) int { return b - a })
		if o.Head, o.Note = t("Resultado"), v.Question; len(count) > 1 {
			o.Foot = t("%d a %d", count[0], count[1])
		}
		if v.Winner >= 0 && v.Winner < len(v.Options) {
			o.Ask = t("%s venceu", v.Options[v.Winner])
		} else {
			o.Ask = t("Empate")
		}
		return o
	}
	o.Ends = f.At.Add(time.Duration(v.Left) * time.Millisecond)
	if was != nil {
		o.Began = was.Began
	}
	return o
}

// problem says in words why something was not done.
func problem(lang string, err error) string {
	if err == nil {
		return ""
	}
	t := func(text string, args ...any) string { return tr(lang, text, args...) }
	var e *hub.Error
	if !errors.As(err, &e) {
		return tr(lang, err.Error())
	}
	switch e.Code {
	case hub.ErrNotAllowed:
		return t("Você não pode fazer isso neste servidor.")
	case hub.ErrNotHere:
		return t("Você não está mais no servidor.")
	case hub.ErrGone:
		return t("Isso já não está mais lá.")
	case hub.ErrMuted:
		return t("Quem hospeda silenciou você.")
	case hub.ErrWait:
		return t("Espere %d s e tente de novo.", max(1, e.Wait))
	case hub.ErrVoteOpen:
		return t("Já existe uma votação aberta.")
	case hub.ErrBadVote, hub.ErrText:
		return t("Escreva a pergunta e pelo menos duas respostas diferentes.")
	case hub.ErrNotSaved:
		return t("Feito, mas só vale até o servidor fechar.")
	case hub.ErrNeedsPassword, hub.ErrShort:
		return t("A senha do servidor precisa ser trocada no launcher.")
	}
	return t("Não deu certo. Tente de novo.")
}
