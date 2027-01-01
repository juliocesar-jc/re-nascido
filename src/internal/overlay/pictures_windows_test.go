package overlay

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/hub"
	"renascido/internal/setup"
	"renascido/internal/typing"
)

// scene is one state of the panel.
type scene struct {
	name string
	s    State
	f    Friends
	full bool
	do   func(p *panel)
}

func scenes(lang string) (l []scene) {
	s := base
	s.Lang = lang
	menu := s
	menu.InMatch, menu.RoomPlayers = false, 4
	add := func(name string, s State, f Friends, do func(p *panel)) {
		l = append(l, scene{name, s, f, true, do})
	}
	tab := func(n string) func(*panel) { return func(p *panel) { p.turnTo(n, "", "") } }
	on := func(n, id string, more ...int) func(*panel) {
		return func(p *panel) {
			p.turnTo(n, "", id)
			for _, k := range more {
				p.key(k)
			}
		}
	}
	host, helper, member := sample(hub.Host), sample(hub.Helper), sample(hub.Member)
	alone := State{Lang: lang, Server: true, Game: true, Match: Match{Bots: 3, Stage: 2, Minutes: 0}, Level: 1, Key: "F8", Pad: "sticks", Chat: base.Chat}
	for _, n := range []string{tabNow, tabPeople, tabChat, tabMatch, tabServer} {
		add("host-"+n, s, host, tab(n))
	}
	add("host-agora-votacao", menu, withVote(host, false), on(tabNow, "vote"))
	add("host-pessoa", s, host, func(p *panel) {
		p.turnTo(tabPeople, "", "p rafa")
		p.key(canvas.KeyOK)
		p.key(canvas.KeyDown)
		p.key(canvas.KeyDown)
	})
	add("host-pessoa-mudo", s, host, func(p *panel) { p.turnTo(tabPeople, "", "p rafa"); p.key(canvas.KeyOK); p.key(canvas.KeyDown) })
	add("host-banir", s, host, func(p *panel) {
		p.turnTo(tabPeople, "", "")
		p.open = "rafa"
		p.sel = "ban rafa"
		p.key(canvas.KeyRight)
	})
	add("host-banir-confirma", s, host, func(p *panel) {
		p.turnTo(tabPeople, "", "")
		p.open = "rafa"
		p.sel = "ban rafa"
		p.key(canvas.KeyRight)
		p.key(canvas.KeyOK)
	})
	add("host-desconectar-confirma", s, host, func(p *panel) {
		p.turnTo(tabPeople, "", "")
		p.open = "marcos"
		p.sel = "kick marcos"
		p.key(canvas.KeyOK)
	})
	add("host-banidos", s, host, on(tabPeople, pageBans, canvas.KeyOK))
	add("host-banidos-tirar", s, host, on(tabPeople, pageBans, canvas.KeyOK, canvas.KeyOK))
	add("host-votacao-nova", s, host, func(p *panel) {
		p.turnTo(tabNow, pageVote, "q")
		p.key(canvas.KeyOK)
		p.keys.Insert(" E com um texto comprido")
	})
	add("host-votacao-perguntar", s, host, func(p *panel) { p.turnTo(tabNow, pageVote, "go") })
	add("host-ajustes", s, host, on(tabServer, pageLook, canvas.KeyOK))
	add("host-senha-a-mostra", menu, host, on(tabNow, "copy", canvas.KeyExtra))
	add("host-senha-copiada", menu, host, on(tabNow, "copy", canvas.KeyOK))
	add("host-digitar", menu, host, on(tabNow, "type"))
	add("host-codigo", s, host, on(tabServer, "code"))
	add("host-assume", s, host, on(tabServer, "heir"))
	add("host-fechar", s, host, on(tabServer, "close", canvas.KeyOK))
	add("host-zerar", s, host, on(tabMatch, "zero", canvas.KeyOK))
	add("host-bots", s, host, on(tabMatch, "fbots"))
	add("host-chat-escrevendo", s, host, func(p *panel) {
		p.turnTo(tabChat, "", "")
		p.key(canvas.KeyOK)
		p.keys.Insert("uma mensagem comprida que não cabe na caixa e continua com ação, coração e çã")
	})
	for _, n := range []string{tabNow, tabPeople, tabServer} {
		add("ajudante-"+n, s, helper, tab(n))
	}
	for _, n := range []string{tabNow, tabPeople, tabChat, tabLook} {
		add("convidado-"+n, s, member, tab(n))
	}
	add("convidado-votacao", s, withVote(member, false), on(tabNow, "vote"))
	add("convidado-variacao", s, member, on(tabNow, "jitter"))
	add("convidado-pacotes", s, member, on(tabNow, "loss"))
	add("convidado-sair", s, member, on(tabNow, "leave", canvas.KeyOK))
	add("convidado-erro", s, member, func(p *panel) { p.msg, p.msgAt = problem(lang, &hub.Error{Code: hub.ErrMuted}), p.now })
	add("convidado-esperando", s, func() Friends { f := member; f.Lost = true; return f }(), tab(tabNow))
	add("controle-agora", menu, host, func(p *panel) { p.byPad = true })
	add("controle-senha", menu, host, func(p *panel) { p.byPad, p.ps = true, 5; p.turnTo(tabNow, "", "copy") })
	add("controle-chat", s, member, func(p *panel) { p.byPad = true; p.turnTo(tabChat, "", "") })
	for _, n := range []string{tabMatch, tabServers, tabWon, tabLook} {
		add("sozinho-"+n, alone, Friends{}, tab(n))
	}
	for _, id := range []string{"inmatch", "wkey", "place", "notices", "stay"} {
		add("ajuste-"+id, alone, Friends{}, on(tabLook, id))
	}
	for i, n := range chatStyles {
		c := alone
		c.Chat.Style = n
		add(fmt.Sprintf("ajuste-estilo-%d", i), c, Friends{}, on(tabLook, "style"))
	}
	off := alone
	off.Server = false
	add("desligado", off, Friends{}, on(tabMatch, "start"))
	old := s
	old.Requests, old.Room, old.RoomPlayers, old.InMatch = []Request{{"a1", "Ana"}}, "3083E", 3, false
	old.Guests = []Guest{{"Leon", "queue"}, {"Claire", "dropped"}, {"Ada", "silent"}}
	l = append(l, scene{"antes-agora", old, Friends{}, false, tab(tabNow)}, scene{"antes-pessoas", old, Friends{}, false, tab(tabPeople)}, scene{"antes-partida", old, Friends{}, false, tab(tabMatch)},
		scene{"antes-na-casa-de-um-amigo", State{Lang: lang, Host: "Ana Clara", Room: "3083E", Game: true, Key: "F8"}, Friends{}, false, tab(tabNow)})
	alone.Match.Bots = 5
	l = append(l, scene{"antes-aplicar", alone, Friends{}, false, func(p *panel) { p.key(canvas.KeyRight); p.sel = "restart"; p.settle(); p.key(canvas.KeyOK) }})
	return l
}

// Every state of the panel in the three languages, with nothing of ours cut. With RENASCIDO_TELAS the pictures stay there.
func TestPanelPictures(t *testing.T) {
	out, hold := os.Getenv("RENASCIDO_TELAS"), os.Getenv("RENASCIDO_CONTROLE") // "", "xbox" or "ps5"
	canvas.UseButtons(setup.Buttons(os.Getenv("RENASCIDO_JOGO")))
	defer canvas.UseButtons(nil)
	sheet, err := canvas.NewSheet(canvas.Software)
	if err != nil {
		t.Fatal(err)
	}
	defer sheet.Close()
	kit := canvas.NewKit(sheet.Canvas)
	var logo *canvas.Picture
	if b, err := os.ReadFile("../panel/logo.png"); err == nil {
		m, _, _ := image.Decode(bytes.NewReader(b))
		logo = canvas.Drawing(m)
	}
	kit.T = 1.2
	const scale = 1.5
	from, n := time.Now(), 0
	for _, lang := range []string{"pt", "en", "es"} {
		for _, c := range scenes(lang) {
			p, _ := newPanel(c.s, c.f, c.full)
			c.do(p)
			p.byPad, p.ps = hold != "", map[string]int{"ps5": 5}[hold]
			sheet.Cut = func(s string) {
				if s != c.f.welcome() { // written by a person, and whole under the lines
					t.Errorf("%s %s: cut: %q", lang, c.name, s)
				}
			}
			var hits []hit
			if err := sheet.Paint(sideW, 720, scale, func() { hits = p.draw(kit, logo, 720) }); err != nil {
				t.Fatal(err)
			}
			n++
			if len(hits) < 4 {
				t.Errorf("%s: nothing for the mouse", c.name)
			}
			if out != "" {
				f, err := os.Create(filepath.Join(out, "f8-"+c.name+"-"+lang+".png"))
				if err != nil {
					t.Fatal(err)
				}
				png.Encode(f, sheet.Image())
				f.Close()
			}
		}
	}
	if out == "" {
		t.Logf("%d pictures, %v each", n, time.Since(from)/time.Duration(n))
	}
}

// The mouse finds what is drawn: an arrow of a line, a tab, the answer of a request.
func TestPanelMouse(t *testing.T) {
	sheet, err := canvas.NewSheet(canvas.Software)
	if err != nil {
		t.Fatal(err)
	}
	defer sheet.Close()
	p, a := newPanel(base, sample(hub.Host), true)
	s := &side{p: p, scale: 1}
	kit := canvas.NewKit(sheet.Canvas)
	click := func(x, y float64) {
		sheet.Paint(sideW, 720, 1, func() { s.hits = p.draw(kit, nil, 720) })
		if f := s.find(uintptr(int(x)|int(y)<<16), func(h hit) func() { return h.press }); f != nil {
			f()
		}
	}
	click(left+inner-60, top+canvas.SectionHeight+20)
	if len(a.acts) != 1 || a.acts[0].Do != hub.Refuse {
		t.Errorf("%+v", a.acts)
	}
	click(left+32+110, 84)
	if p.tab != tabPeople {
		t.Error(p.tab)
	}
	click(left+inner-5, 84)
	if p.tab != tabChat {
		t.Error(p.tab)
	}
	if click(left+100, 580); p.writing != "chat" {
		t.Error("the box does not take a click")
	}
	p.wrote(typing.Cancel)
	if click(50, 300); len(a.closed) != 1 {
		t.Error("outside the panel")
	}
}

func (f Friends) welcome() string {
	if f.View == nil {
		return ""
	}
	return f.View.Server.Welcome
}
