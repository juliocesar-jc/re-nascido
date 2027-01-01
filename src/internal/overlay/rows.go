package overlay

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/hub"
	"renascido/internal/sfx"
)

// item is a line of the panel: how it looks and what it does.
type item struct {
	canvas.Row
	id      string
	desc    string
	confirm string          // what it says after the first press; "" = acts at once
	secret  string          // what is under the dots of Text; the player may ask to see it
	turn    func(step int)  // the arrows
	press   func()          // Enter or a click
	answer  func(which int) // of an Ask
}

// stops tells whether the player can be on this line.
func (r item) stops() bool { return r.Kind != canvas.Section }

// rows are the lines of the tab the player is in. They are made again each time, from how things are.
func (p *panel) rows() (l []item) {
	switch {
	case p.page == pageVote:
		l = p.voteRows()
	case p.page == pageBans:
		l = p.banRows()
	case p.page == pageLook:
		l = p.lookRows()
	default:
		switch p.tab {
		case tabNow:
			l = p.nowRows()
		case tabPeople:
			l = p.peopleRows()
		case tabMatch:
			l = p.matchRows()
		case tabServer:
			l = p.serverRows()
		case tabServers:
			l = p.placeRows()
		case tabWon:
			l = p.wonRows()
		case tabLook:
			l = p.lookRows()
		}
	}
	for i := range l {
		r := &l[i]
		r.On = r.id == p.sel && r.stops()
		if r.Kind == canvas.Ask {
			r.At = min(p.askAt, len(r.Values)-1)
		}
		if r.id == p.asking && r.confirm != "" {
			r.Row = canvas.Row{Kind: canvas.Fact, Label: r.confirm, On: true, Sub: r.Sub}
		}
		if r.secret != "" && p.shown[r.id] {
			r.Text = r.secret
		}
	}
	return l
}

// ---- making the lines

func section(label string) item { return item{Row: canvas.Row{Label: label}} }

func note(id, label, text, desc string) item {
	r := item{Row: canvas.Row{Kind: canvas.Fact, Label: label, Text: text}, id: id, desc: desc}
	return r
}

func button(id, label, text, desc string, press func()) item {
	return item{Row: canvas.Row{Kind: canvas.Button, Label: label, Text: text}, id: id, desc: desc, press: press}
}

// choice is a line with values. What the player chose shows at once, and set is asked for it.
func (p *panel) choice(id, label, desc string, values []string, at int, set func(int)) item {
	if w, ok := p.want[id]; ok && p.now.Before(w.until) && w.at < len(values) {
		at = w.at
	}
	at = max(0, min(at, len(values)-1))
	return item{Row: canvas.Row{Kind: canvas.Choice, Label: label, Values: values, At: at}, id: id, desc: desc, turn: func(step int) {
		to := (at + step + len(values)) % len(values)
		p.want[id] = wanted{to, p.now.Add(3 * time.Second)}
		set(to)
	}}
}

func (p *panel) noYes() []string { return []string{p.t("Não"), p.t("Sim")} }

func (p *panel) onOff(id, label, desc string, on bool, set func(bool)) item {
	at := 0
	if on {
		at = 1
	}
	return p.choice(id, label, desc, p.noYes(), at, func(i int) { set(i == 1) })
}

func (p *panel) writable(i int, id, label string, limit int) item {
	r := item{Row: canvas.Row{Kind: canvas.Write, Label: label, Text: p.ask[i], Empty: p.t("vazio")}, id: id, press: func() { p.write(id, p.ask[i], limit) }}
	if p.writing == id {
		r.Text, r.Writing = p.keys.Text(), true
		r.Rest = strings.TrimPrefix(p.keys.Text(), p.keys.Before())
	}
	return r
}

// ---- now

func (p *panel) nowRows() (l []item) {
	v := p.f.View
	if v != nil && p.may(hub.Accept) && len(v.Asking) > 0 {
		l = append(l, section(p.t("Quer entrar")))
		for _, q := range v.Asking {
			desc := p.t("Vocês já se encontraram antes.")
			if !p.f.People[q.ID].Met {
				desc = p.t("É a primeira vez que vocês se encontram.")
			}
			l = append(l, p.asker(q.ID, p.f.name(q.ID, q.Name), desc, func(yes bool) {
				p.act(hub.Act{Do: map[bool]string{true: hub.Accept, false: hub.Refuse}[yes], ID: q.ID}, "")
			}))
		}
	}
	if v == nil && len(p.s.Requests) > 0 {
		l = append(l, section(p.t("Quer entrar")))
		for _, q := range p.s.Requests {
			l = append(l, p.asker(q.ID, short(q.Name, 16), p.t("Você só precisa aceitar uma vez."), func(yes bool) {
				p.action(map[bool]string{true: "accept ", false: "refuse "}[yes] + q.ID)
			}))
		}
	}
	if v != nil {
		l = append(l, p.votingRows()...)
		title := p.t("Partida")
		if v.Role != hub.Host {
			title = v.Server.Name
		}
		l = append(l, section(title))
		if v.Role != hub.Host { // who hosts is always ready
			l = append(l, p.onOff("ready", p.t("Pronto"), p.t("Avisa quem hospeda que você pode começar."), p.f.me().Ready, func(on bool) { p.act(hub.Act{Do: hub.Ready, On: on}, "") }))
		}
		if p.may(hub.Call) {
			l = append(l, button("call", p.t("Chamar todos"), p.t("Pronto: %d de %d", v.Ready, v.Of), p.t("Toca um som e mostra um aviso por cima do jogo de cada um."), func() {
				p.act(hub.Act{Do: hub.Call}, p.t("Todos foram chamados."))
			}))
		}
		if p.may(hub.Ask) && (v.Vote == nil || v.Vote.Over) {
			l = append(l, button(pageVote, p.t("Fazer uma votação"), "", p.t("Pergunte algo ao grupo. Cada um vota no launcher ou no jogo."), func() { p.turnTo(p.tab, pageVote, "") }))
		}
		if v.Role != hub.Host && v.Server.Welcome != "" {
			l = append(l, note("rules", p.t("Regras"), v.Server.Welcome, v.Server.Welcome))
		}
	}
	l = append(l, p.roomRows()...)
	if v != nil && v.Role != hub.Host {
		l = append(l, p.linkRows()...)
	}
	switch {
	case v != nil && v.Role != hub.Host:
		l = append(l, section(p.t("Servidor")))
		r := button("leave", p.t("Sair do servidor"), "", p.t("Você sai da partida e do servidor."), func() { p.act(hub.Act{Do: hub.Leave}, "") })
		r.confirm = p.t("Sair do servidor agora? {ok} confirma.")
		l = append(l, r)
	case v == nil && p.s.Host != "":
		l = append(l, section(p.t("Servidor")), note("host", p.t("Servidor de"), short(p.s.Host, 16), ""))
	}
	return append(l, section("Launcher"), p.launcher())
}

func (p *panel) launcher() item {
	return button("panel", p.t("Abrir o RE:NASCIDO"), "", p.t("Mostra o launcher. O jogo continua aberto."), func() { p.close(false); p.action("panel") })
}

func (p *panel) asker(id, name, desc string, reply func(yes bool)) item {
	return item{Row: canvas.Row{Kind: canvas.Ask, Label: name, Values: []string{p.t("Aceitar"), p.t("Recusar")}}, id: "ask " + id, desc: desc, answer: func(i int) { reply(i == 0) }}
}

// votingRows is the vote that is open: two short answers side by side, or one line for each.
func (p *panel) votingRows() (l []item) {
	v := p.f.View.Vote
	if v == nil || v.Over || !p.may(hub.Choose) {
		return nil
	}
	left := max(0, int(p.f.At.Add(time.Duration(v.Left)*time.Millisecond).Sub(p.now).Seconds()+.99))
	if left == 0 {
		return nil
	}
	desc := p.t("Votação de %s. Faltam %d segundos. No teclado, {F1} e {F2} votam sem abrir este painel.", short(v.By, 16), left)
	mine, count := -1, make([]int, len(v.Options))
	for _, b := range v.Ballots {
		if b.Choice >= 0 && b.Choice < len(count) {
			if count[b.Choice]++; b.ID == p.f.View.You {
				mine = b.Choice
			}
		}
	}
	choose := func(i int) { p.act(hub.Act{Do: hub.Choose, Vote: v.ID, Choice: i}, p.t("Seu voto: %s", v.Options[i])) }
	l = append(l, section(short(v.Question, 44)))
	if len(v.Options) == 2 && len([]rune(v.Options[0])) <= 10 && len([]rune(v.Options[1])) <= 10 {
		return append(l, item{Row: canvas.Row{Kind: canvas.Ask, Label: p.t("Seu voto"), Values: v.Options}, id: "vote", desc: v.Question + "\n" + desc, answer: choose})
	}
	for i, o := range v.Options {
		text := p.many(count[i], "1 voto", "%d votos")
		if i == mine {
			text = p.t("Seu voto") + " · " + text
		}
		l = append(l, button("vote"+strconv.Itoa(i), o, text, v.Question+"\n"+desc, func() { choose(i) }))
	}
	return l
}

const dots = "•••••"

func (p *panel) roomRows() (l []item) {
	room := p.s.Room
	if room == "" && p.f.View != nil {
		room = p.f.View.Room
	}
	if room == "" {
		return nil
	}
	l = append(l, section(p.t("Sala com senha")))
	if !p.s.InMatch {
		l = append(l, button("type", p.t("Digitar a senha no jogo"), passwordKey, p.t("Abra a caixa da senha no jogo antes. %s faz o mesmo sem este painel.", passwordKey), func() { p.close(true); p.typed(room) }))
	}
	r := button("copy", p.t("Copiar a senha"), dots, p.t("Copia sem mostrar. Fica escondida para não vazar em transmissão."), func() { p.copied(room) })
	r.secret = room
	return append(l, r)
}

func (p *panel) copied(text string) {
	p.msg, p.msgAt = p.t("Não deu para copiar. Tente de novo."), p.now
	if !p.copy(text) {
		p.cue(sfx.Error)
	} else {
		p.cue(sfx.Copy)
		p.msg = p.t("Copiado. Cole no chat do pessoal.")
	}
}

func (p *panel) linkRows() []item {
	k := p.f.me().Link
	if k == nil {
		return []item{section(p.t("Sua conexão")), note("ping", "Ping", p.t("medindo…"), p.t(pingText))}
	}
	loss := p.t("não dá para medir")
	if k.Loss >= 0 {
		loss = strconv.FormatFloat(k.Loss, 'f', -1, 64) + "%"
		if p.s.Lang != "en" {
			loss = strings.Replace(loss, ".", ",", 1)
		}
	}
	return []item{section(p.t("Sua conexão")), note("ping", "Ping", p.t("%d ms", k.Ping), p.t(pingText)),
		note("jitter", p.t("Variação do ping"), p.t("%d ms", k.Variation), p.t(varText)), note("loss", p.t("Pacotes perdidos"), loss, p.t(lossText))}
}

const (
	pingText = "Ida e volta até o PC de quem hospeda. Até 50 ms quase não se nota. Acima de 100 ms, os golpes demoram a contar."
	varText  = "Quanto o ping sobe e desce. Acima de 30 ms, os outros parecem dar pulos."
	lossText = "O que não chegou da partida. O normal é 0%. A partir de 1%, há golpes que não contam."
)

// ---- people

func (p *panel) peopleRows() (l []item) {
	v := p.f.View
	if v == nil {
		l = append(l, section(p.t("Convidados")))
		for i, g := range p.s.Guests {
			l = append(l, note("g"+strconv.Itoa(i), short(g.Name, 16), p.t(where[g.State]), ""))
		}
		if len(l) == 1 {
			l = append(l, note("none", p.t("Ninguém entrou ainda"), "", ""))
		}
		return l
	}
	l = append(l, section(p.t("Quem está aqui")+" · "+p.t("%d de %d", len(v.Members), v.Server.Seats)))
	for _, m := range v.Members {
		l = append(l, p.personRows(m)...)
	}
	if v.Role != hub.Host {
		l = append(l, p.scoreRows()...)
	}
	if p.may(hub.Unban) && p.src.Bans != nil {
		l = append(l, section(p.t("Fora")), button(pageBans, p.t("Banidos"), strconv.Itoa(len(p.bans)), p.t("Veja quem está banido e tire da lista."), func() { p.turnTo(p.tab, pageBans, "") }))
	}
	return l
}

func (p *panel) personRows(m hub.Someone) []item {
	v := p.f.View
	name, known := p.f.name(m.ID, m.Name), p.f.People[m.ID]
	label := name
	switch {
	case m.ID == v.You:
		label = p.t("%s (você)", name)
	case m.Role == hub.Host:
		label = p.t("%s (host)", name)
	case m.Role == hub.Helper:
		label = p.t("%s (ajudante)", name)
	}
	text := p.t(where[m.Where])
	if where[m.Where] == "" {
		text = p.t(where[""])
	}
	if m.Playing && (m.Where == "" || m.Where == "left") {
		text = p.t(where["title"])
	}
	switch {
	case m.Dropped != 0:
		text = p.t(where["dropped"])
	case m.Ready && m.Where != "match" && m.Role != hub.Host:
		text = p.t("Pronto")
	}
	if m.Link != nil && m.Dropped == 0 {
		text += " · " + p.t("%d ms", m.Link.Ping)
	}
	if m.ID == v.You {
		return []item{note("p "+m.ID, label, text, p.t("É você."))}
	}
	desc := p.t("{ok} abre o que dá para fazer com esta pessoa.")
	l := []item{button("p "+m.ID, label, text, desc, func() {
		if p.open == m.ID {
			p.open = ""
		} else {
			p.open = m.ID
		}
	})}
	if p.open != m.ID {
		return l
	}
	// nobody acts on who hosts, and a helper not on another helper: the server says no too
	mine := m.Role != hub.Host && (v.Role == hub.Host || m.Role != hub.Helper)
	sub := func(r item) {
		r.Sub = true
		l = append(l, r)
	}
	if p.src.Mute != nil {
		values, at := []string{p.t("Liberado"), p.t("Só para mim")}, 0
		desc := []string{p.t("Todos leem o que %s escreve.", name), p.t("As mensagens de %s somem só no seu PC.", name)}
		if known.Muted {
			at = 1
		}
		if mine && p.may(hub.Mute) {
			values, desc = append(values, p.t("Para todos")), append(desc, p.t("%s lê o chat, mas ninguém recebe o que escreve.", name))
			if m.Muted {
				at = 2
			}
		}
		r := p.choice("mute "+m.ID, "Chat", "", values, at, func(i int) {
			lang := p.s.Lang
			p.do(func() string {
				p.src.Mute(m.ID, i == 1)
				if (i == 2) != m.Muted && mine {
					return problem(lang, p.src.Act(hub.Act{Do: hub.Mute, ID: m.ID, On: i == 2}))
				}
				return ""
			})
		})
		r.desc = desc[r.At]
		sub(r)
	}
	if !mine {
		return l
	}
	if p.may(hub.MakeHelp) {
		sub(p.onOff("help "+m.ID, p.t("Ajudante"), p.t("Aceita pedidos, silencia, desconecta, tranca o servidor e chama todos. Não pode banir."), m.Role == hub.Helper, func(on bool) {
			p.act(hub.Act{Do: hub.MakeHelp, ID: m.ID, On: on}, "")
		}))
	}
	if p.may(hub.Kick) {
		r := button("kick "+m.ID, p.t("Desconectar"), "", p.t("%s sai agora e pode voltar depois de 5 minutos.", name), func() { p.act(hub.Act{Do: hub.Kick, ID: m.ID}, p.t("Você desconectou %s.", name)) })
		r.confirm = p.t("Desconectar %s? {ok} confirma.", short(name, 12))
		sub(r)
	}
	if p.may(hub.BanThem) {
		times := []string{p.t("Por 1 hora"), p.t("Por 1 dia"), p.t("Para sempre")}
		r := p.choice("ban "+m.ID, p.t("Banir"), p.t("As setas, ou A e D, mudam o tempo. %s sai agora e não volta até lá.", name), times, p.banFor, func(i int) { p.banFor = i })
		r.press = func() {
			p.act(hub.Act{Do: hub.BanThem, ID: m.ID, For: []string{hub.Hour, hub.Day, hub.Forever}[p.banFor]}, p.t("Você baniu %s.", name))
		}
		r.confirm = p.t("Banir %s? {ok} confirma.", short(name, 10)) + " " + times[p.banFor] + "."
		sub(r)
	}
	return l
}

func (p *panel) banRows() []item {
	l := []item{section(p.t("Banidos do seu servidor"))}
	for _, b := range p.bans {
		until := p.t("Para sempre")
		if b.Until != 0 {
			until = p.t("Até %s", time.Unix(b.Until, 0).Format(map[bool]string{true: "Jan 2, 15:04", false: "02/01, 15:04"}[p.s.Lang == "en"]))
		}
		desc := p.t("{ok} tira o banimento.")
		if b.Reason != "" {
			desc = p.t("Motivo: %s", b.Reason) + "\n" + desc
		}
		r := button("b "+b.ID, short(b.Name, 16), until, desc, func() { p.act(hub.Act{Do: hub.Unban, ID: b.ID}, p.t("%s pode entrar de novo.", short(b.Name, 16))) })
		r.confirm = p.t("Tirar o banimento de %s? {ok} confirma.", short(b.Name, 12))
		l = append(l, r)
	}
	if len(l) == 1 {
		l = append(l, note("none", p.t("Ninguém está banido"), "", ""))
	}
	return l
}

func (p *panel) voteRows() []item {
	seconds := []int{15, 30, 60}
	r := []item{section(p.t("Nova votação")), p.writable(0, "q", p.t("Pergunta"), hub.MaxQuestion), p.writable(1, "a1", p.t("Resposta 1"), hub.MaxOption), p.writable(2, "a2", p.t("Resposta 2"), hub.MaxOption),
		p.choice("secs", p.t("Tempo para votar"), "", []string{"15 s", "30 s", "1 min"}, p.askFor, func(i int) { p.askFor = i }),
		button("go", p.t("Perguntar ao grupo"), "", p.t("Todos votam com {F1} e {F2}, sem abrir nada."), func() {
			p.act(hub.Act{Do: hub.Ask, Text: p.ask[0], Options: []string{p.ask[1], p.ask[2]}, Seconds: seconds[p.askFor]}, p.t("A votação começou."))
			p.turnTo(p.tab, "", pageVote)
		})}
	for i := 1; i < 4; i++ {
		r[i].desc = p.t("A pergunta aparece no launcher e por cima do jogo de todos.")
	}
	return r
}

// ---- the match

// next changes the next match: at once if the launcher can do it, or with the button that starts the server again.
func (p *panel) next() {
	if p.src.Next == nil {
		return
	}
	m, fill, lang := p.pick, p.fill, p.s.Lang
	p.try(func() (string, bool) {
		if err := p.src.Next(m, fill); err != nil {
			return problem(lang, err), false
		}
		return tr(lang, "Vale para a próxima partida."), true
	})
}

func (p *panel) matchRow(id, label, desc string) item {
	r := item{Row: canvas.Row{Kind: canvas.Choice, Label: label}, id: id, desc: desc, turn: func(step int) {
		p.pick = p.pick.turn(id, step)
		p.next()
	}}
	r.Values, r.At = p.pick.values(id, p.s.Lang)
	return r
}

func (p *panel) levelRow() item {
	names := make([]string, len(levelNames))
	for i, n := range levelNames {
		names[i] = p.t(n)
	}
	return p.choice("level", p.t("Dificuldade"), p.t("Muda na hora, até no meio da partida."), names, p.s.Level, func(i int) { p.action("level " + strconv.Itoa(i)) })
}

func (p *panel) matchRows() (l []item) {
	if p.s.Server && p.s.Recorded {
		l = append(l, section(p.t("Partida")), note("recorded", p.t("Bot gravado"), "", p.t("Neste modo não há o que escolher.")))
		return append(l, p.powerRows()...)
	}
	later := p.t("Vale para a próxima partida. A que está rolando não muda.")
	if p.src.Next == nil {
		later = p.t("Vale depois de aplicar as mudanças.")
	}
	friends := p.s.Online || p.f.View != nil
	if p.s.Server || p.src.Next != nil {
		l = append(l, section(p.t("Próxima partida")))
		if !friends {
			l = append(l, p.matchRow("bots", "Bots", later), p.matchRow("stage", p.t("Mapa"), later))
		}
		if !friends || p.src.Next != nil {
			l = append(l, p.matchRow("minutes", p.t("Duração"), later))
		}
		if friends {
			desc := p.t("Bots ocupam as vagas que sobram na Partida Padrão. Em sala com senha não entram bots.")
			if p.src.Next != nil {
				l = append(l, p.onOff("fbots", p.t("Completar com bots"), desc, p.s.FillBots, func(on bool) { p.fill = on; p.next() }))
			} else {
				l = append(l, p.onOff("fbots", p.t("Completar com bots"), desc, p.s.FillBots, func(bool) { p.action("fbots") }))
			}
		}
		if p.s.Server && (!friends || p.s.FillBots) && p.s.Level >= 0 && p.s.Level < len(levelNames) {
			l = append(l, p.levelRow())
		}
		if p.src.Next == nil && p.pick != p.s.Match && !friends && p.s.Server {
			r := button("restart", p.t("Aplicar mudanças"), "", p.t("Reinicia o servidor e tira você da partida."), func() { p.action("restart") })
			r.confirm = p.t("Sai da partida. {ok} confirma.")
			l = append(l, r)
		}
	}
	if p.f.View != nil {
		return append(l, p.scoreRows()...)
	}
	if !friends && p.src.Open != nil {
		l = append(l, section(p.t("Jogar com pessoas")),
			button("host", p.t("Abrir para outras pessoas"), "", p.t("Abre a página de hospedar no launcher."), func() { p.launch("host") }),
			button("join", p.t("Procurar servidores"), "", p.t("Abre a lista de servidores no launcher."), func() { p.launch("join") }))
	}
	return append(l, p.powerRows()...)
}

// launch leaves the game for a page of the launcher.
func (p *panel) launch(page string) {
	p.close(false)
	p.later(func() func() { p.src.Open(page); return func() {} })
}

// powerRows turn the server on. Turning it off is only in the launcher: the game in front of this panel would be left on a
// menu that answers to nothing.
func (p *panel) powerRows() []item {
	l := []item{section(p.t("Servidor"))}
	if !p.s.Server {
		l = append(l, button("start", p.t("Ligar só neste PC"), "", p.t("O jogo só conecta com ele ligado."), func() { p.action("start") }))
	}
	if !slices.Contains(p.tabs(), tabNow) {
		l = append(l, p.launcher())
	}
	return l
}

func (p *panel) scoreRows() []item {
	v := p.f.View
	l := []item{section(p.t("Placar da noite"))}
	if v.Matches > 0 {
		l[0].Label += " · " + p.many(v.Matches, "1 partida", "%d partidas")
	}
	for i, s := range v.Score {
		place := map[string]string{"pt": "%dº", "es": "%d.º"}[p.s.Lang]
		l = append(l, note("s "+s.ID, fmt.Sprintf(cmp.Or(place, "%d."), i+1)+"  "+p.f.name(s.ID, s.Name), p.many(s.Wins, "1 vitória", "%d vitórias"),
			p.many(s.Points, "1 ponto", "%d pontos")+". "+p.t("Conta desde que o servidor abriu.")))
	}
	if len(l) == 1 {
		return append(l, note("noscore", p.t("Nenhuma partida entre pessoas ainda"), "", p.t("Conta desde que o servidor abriu.")))
	}
	if p.may(hub.Zero) {
		r := button("zero", p.t("Zerar o placar"), "", "", func() { p.act(hub.Act{Do: hub.Zero}, "") })
		r.confirm = p.t("Zerar o placar? {ok} confirma.")
		l = append(l, r)
	}
	return l
}

// many is the text for one or for more.
func (p *panel) many(n int, one, more string) string {
	if n == 1 {
		return p.t(one)
	}
	return p.t(more, n)
}

// ---- the server of friends

func (p *panel) serverRows() (l []item) {
	v := p.f.View
	l = append(l, section(v.Server.Name))
	change := func(f func(*hub.Settings)) {
		s := hub.Settings{Name: v.Server.Name, Welcome: v.Server.Welcome, Public: v.Server.Public, Confirm: v.Server.Confirm, Reserved: v.Server.Reserved, Locked: v.Server.Locked}
		if w, ok := p.want["keep"]; ok && p.now.Before(w.until) {
			s.Reserved = w.at
		}
		f(&s)
		p.act(hub.Act{Do: hub.Change, Settings: &s}, "")
	}
	switch {
	case p.may(hub.Change) && v.Server.Public:
		at := 0
		if v.Server.Confirm {
			at = 1
		}
		if v.Server.Locked {
			at = 2
		}
		r := p.choice("door", p.t("Entrada"), "", []string{p.t("Livre"), p.t("Confirmar"), p.t("Trancado")}, at, func(i int) {
			change(func(s *hub.Settings) {
				if s.Locked = i == 2; i < 2 {
					s.Confirm = i == 1
				}
			})
		})
		r.desc = []string{p.t("Qualquer pessoa entra e joga sem você aceitar."), p.t("Amigos entram direto. Os outros esperam você ou o ajudante aceitar."),
			p.t("Ninguém novo entra. Quem cair pode voltar.")}[r.At]
		l = append(l, r)
	case p.may(hub.Lock):
		l = append(l, p.onOff("lock", p.t("Trancar"), p.t("Trancado, ninguém novo entra. Quem cair pode voltar."), v.Server.Locked, func(on bool) { p.act(hub.Act{Do: hub.Lock, On: on}, "") }))
	}
	if p.may(hub.Change) {
		var n []string
		for i := range hub.MaxReserved + 1 {
			n = append(n, strconv.Itoa(i))
		}
		l = append(l, p.choice("keep", p.t("Vagas para amigos"), p.t("Vagas que só os seus amigos podem usar."), n, v.Server.Reserved, func(i int) { change(func(s *hub.Settings) { s.Reserved = i }) }))
	}
	if p.f.Code != "" {
		r := button("code", p.t("Copiar o código"), dots+"-"+dots, p.t("Copia sem mostrar. Fica escondido para não vazar em transmissão."), func() { p.copied(string(p.f.Code)) })
		r.secret = string(p.f.Code)
		l = append(l, r)
	}
	if p.may(hub.MakeHeir) {
		names, ids, at := []string{p.t("Ninguém")}, []string{""}, 0
		for _, m := range v.Members {
			if m.ID == v.You || m.Dropped != 0 {
				continue
			}
			if m.ID == v.Heir {
				at = len(ids)
			}
			names, ids = append(names, p.f.name(m.ID, m.Name)), append(ids, m.ID)
		}
		l = append(l, p.choice("heir", p.t("Se eu cair, assume"), p.t("Se o seu PC cair, o servidor passa para esta pessoa. A partida que estava rolando se perde."), names, at, func(i int) {
			p.act(hub.Act{Do: hub.MakeHeir, ID: ids[i]}, "")
		}))
	}
	if p.src.Save != nil {
		l = append(l, section(p.t("Por cima do jogo")), p.styleRow(p.t("Estilo do chat")), p.noticesRow(),
			button(pageLook, p.t("Mais ajustes do chat"), "", p.t("Posição, tamanho, tempo na tela, tecla e som."), func() { p.turnTo(p.tab, pageLook, "") }))
	}
	return l
}

// wkeyHelp is what the chosen key does.
func (p *panel) wkeyHelp() string {
	if OnlyInMatch(p.s.Chat.Key) {
		return p.t("Na partida, %s abre a caixa de escrever. Nos menus do jogo, use %s.", canvas.KeyMark(p.s.Chat.Key), canvas.KeyMark(Fallback(p.s.Key)))
	}
	return p.t("Abre só a caixa de escrever, sem este painel.")
}

// ---- alone

func (p *panel) placeRows() []item {
	l := []item{section(p.t("Jogar com pessoas"))}
	if p.src.Open == nil {
		return append(l, p.launcher())
	}
	l = append(l, button("join", p.t("Procurar servidores"), "", p.t("Abre a lista de servidores no launcher."), func() { p.launch("join") }),
		button("bycode", p.t("Entrar com um código"), "", p.t("Quem hospeda manda o código para você."), func() { p.launch("code") }),
		button("host", p.t("Abrir para outras pessoas"), "", p.t("Abre a página de hospedar no launcher."), func() { p.launch("host") }))
	if len(p.places) > 0 {
		l = append(l, section(p.t("Onde você já jogou")))
	}
	for _, x := range p.places {
		l = append(l, button("place "+x.ID, short(cmp.Or(x.Server, x.Name), 24), short(x.Name, 12), p.t("Abre este servidor no launcher."), func() { p.launch("place " + x.ID) }))
	}
	return l
}

func (p *panel) wonRows() []item {
	n := 0
	for _, w := range p.won {
		if w.Earned {
			n++
		}
	}
	l := []item{section(p.t("Conquistas"))}
	if len(p.won) > 0 {
		l[0].Label += fmt.Sprintf(" · %d/%d", n, len(p.won))
	}
	for i, w := range p.won {
		text := p.t("Bloqueada")
		if w.Earned {
			text = p.t("Conquistada")
		}
		r := note("w"+strconv.Itoa(i), w.Title, text, w.About)
		r.Off = !w.Earned
		l = append(l, r)
	}
	if p.src.Open != nil {
		l = append(l, button("won", p.t("Abrir no launcher"), "", p.t("Lá dá para desbloquear todas ou uma por uma."), func() { p.launch("won") }))
	} else if len(l) == 1 {
		l = append(l, p.launcher())
	}
	return l
}

// ---- how the things over the game look

func (p *panel) save(c Chat, quiet bool) {
	p.s.Chat, p.s.Quiet = c, quiet // at once: the player is looking at it
	lang := p.s.Lang
	p.later(func() func() {
		err := p.src.Save(c, quiet)
		return func() {
			if err != nil {
				p.msg, p.msgAt = problem(lang, err), p.now
				p.cue(sfx.Error)
			}
		}
	})
}

func (p *panel) styleRow(label string) item {
	c := p.s.Chat
	r := p.choice("style", label, "", []string{p.t("Só texto"), p.t("Destaque"), p.t("Caixa")}, max(0, slices.Index(chatStyles, c.Style)), func(i int) { c.Style = chatStyles[i]; p.save(c, p.s.Quiet) })
	r.desc = []string{p.t("Só as letras, com um contorno escuro. É o que menos cobre o jogo."), p.t("Uma faixa escura atrás das palavras. Lê bem em lugar claro e cobre pouco do jogo."), p.t("Tudo dentro de uma caixa escura.")}[r.At]
	return r
}

func (p *panel) noticesRow() item {
	return p.onOff("notices", p.t("Avisos"), p.t("Quem entrou, quem está pronto e quem quer entrar. As conquistas têm o próprio ajuste no launcher."), !p.s.Quiet, func(on bool) { p.save(p.s.Chat, !on) })
}

func (p *panel) lookRows() []item {
	if p.src.Save == nil {
		return []item{section(p.t("Por cima do jogo")), p.launcher()}
	}
	c := p.s.Chat
	set := func(f func(*Chat, int)) func(int) {
		return func(i int) { c := p.s.Chat; f(&c, i); p.save(c, p.s.Quiet) }
	}
	seconds, stay := slices.Clone(chatSeconds), slices.Index(chatSeconds, c.Seconds)
	if stay < 0 { // chosen somewhere else
		seconds, stay = append(seconds[:0], append([]int{c.Seconds}, seconds...)...), 0
	}
	var times []string
	for _, n := range seconds {
		if n == 0 {
			times = append(times, p.t("Sempre"))
		} else {
			times = append(times, fmt.Sprintf("%d s", n))
		}
	}
	var keys []string
	for _, k := range append(slices.Clone(chatKeys), Off) { // not the key of this panel
		if k != p.s.Key || k == Off {
			keys = append(keys, k)
		}
	}
	if !slices.Contains(keys, c.Key) && ValidWriteKey(c.Key) { // one of their own, chosen in the launcher
		keys = append([]string{c.Key}, keys...)
	}
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = canvas.KeyMark(k)
	}
	names[len(names)-1] = p.t("Nenhuma")
	b2i := map[bool]int{true: 1}
	l := []item{section(p.t("Chat dentro do jogo")), p.styleRow(p.t("Estilo")),
		p.choice("place", p.t("Posição"), "", []string{p.t("Esquerda, embaixo"), p.t("Esquerda, em cima"), p.t("Direita, em cima")}, slices.Index(chatPlaces, c.Place), set(func(c *Chat, i int) { c.Place = chatPlaces[i] })),
		p.choice("size", p.t("Tamanho da letra"), "", []string{p.t("Pequeno"), p.t("Médio"), p.t("Grande")}, c.Size, set(func(c *Chat, i int) { c.Size = i })),
		p.choice("stay", p.t("Tempo na tela"), p.t("Quanto cada mensagem fica por cima do jogo."), times, stay, set(func(c *Chat, i int) { c.Seconds = seconds[i] })),
		p.choice("inmatch", p.t("Durante a partida"), p.t("Escondido, o chat só aparece nos menus ou enquanto você escreve."), []string{p.t("Esconder"), p.t("Mostrar")}, b2i[c.InMatch], set(func(c *Chat, i int) { c.InMatch = i == 1 })),
		p.choice("wkey", p.t("Tecla para escrever"), p.wkeyHelp(), names, max(0, slices.Index(keys, c.Key)), set(func(c *Chat, i int) { c.Key = keys[i] })),
		p.choice("snd", p.t("Som de mensagem"), "", p.noYes(), b2i[c.Sound], set(func(c *Chat, i int) { c.Sound = i == 1 }))}
	if p.page != pageLook {
		l = append(l, section(p.t("Avisos")), p.noticesRow())
	}
	return l
}
