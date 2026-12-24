package panel

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"reverse-offline/internal/httpapi"
	"reverse-offline/internal/overlay"
	"reverse-offline/internal/setup"
)

// "Testar tudo": every thing a match needs, looked at for real and explained in Portuguese. It changes nothing,
// except that it turns the server on for a moment when it is off, on this PC only, to see it answer.

// result is one line of the test. State: ok, warn (works, but look at it) or bad (will not work).
type result struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Text  string `json:"text"`
}

// gameResults is about the game, wherever it comes from.
func gameResults(v setup.View, port int) []result {
	if !v.External {
		return steamResults(v, port)
	}
	if v.Game == "" {
		return []result{{"Jogo", "bad", "Não está na pasta escolhida. Escolha a pasta de novo em Origem do jogo."}}
	}
	return []result{{"Jogo", "ok", "Encontrado na pasta escolhida por você. A versão não é conferida."}, visualResult(v),
		{"Endereço do servidor", "ok", "O jogo vai abrir no servidor deste PC."}}
}

func visualResult(v setup.View) result {
	if v.Visual {
		return result{"Visual do RE:Nascido", "ok", "Instalado no jogo."}
	}
	return result{"Visual do RE:Nascido", "warn", "Não está no jogo. Dá para jogar sem ele. Para colocar, use o instalador."}
}

// steamResults is about the game and Steam, from what setup.Look saw.
func steamResults(v setup.View, port int) []result {
	if !v.Steam {
		return []result{{"Steam", "bad", "Não foi encontrada neste PC. Instale a Steam e entre na sua conta."}}
	}
	r := []result{{"Steam", "ok", "Instalada e aberta."}}
	if !v.SteamOpen {
		r[0].Text = "Instalada. Está fechada agora, e abre sozinha quando você clicar em jogar."
	}
	switch {
	case v.Game == "":
		return append(r, result{"Jogo", "bad", "O Resident Evil Re:Verse não está instalado na Steam deste PC."})
	case !v.Ready:
		r = append(r, result{"Jogo", "warn", "Instalado, mas a Steam ainda está baixando ou atualizando. Espere terminar."})
	case v.Build != "" && v.Build != setup.KnownBuild:
		r = append(r, result{"Jogo", "warn", "Instalado, em uma versão que ainda não testamos (" + v.Build + "). A testada é a " + setup.KnownBuild + "."})
	default:
		r = append(r, result{"Jogo", "ok", "Instalado pela Steam, na versão testada."})
	}
	r = append(r, visualResult(v))
	own := fmt.Sprintf("127.0.0.1:%d", port)
	switch v.Address {
	case "", own:
		r = append(r, result{"Endereço do servidor", "ok", "O jogo vai abrir no servidor deste PC."})
	default:
		r = append(r, result{"Endereço do servidor", "warn", "A Steam ainda aponta o jogo para outro host (" + v.Address +
			"). Para hospedar aqui, abra o Hospedar RE-NASCIDO e clique em atualizar."})
	}
	return r
}

// answers asks the running server the same thing a friend's installer asks.
func answers(host string, port int) bool {
	c := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	resp, err := c.Get(fmt.Sprintf("http://%s:%d%s", host, port, httpapi.StatePath))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var j struct{ App string }
	return json.NewDecoder(resp.Body).Decode(&j) == nil && j.App == "RE-NASCIDO"
}

func (p *Panel) check() []result {
	s := p.load()
	r := gameResults(setup.Look(p.source()), s.Port)

	up, online := p.running(), p.onlineIP()
	server := result{"Servidor", "ok", "Ligado e respondendo."}
	if !up {
		server.Text = "Ligou, respondeu e foi desligado de novo. Está pronto."
		if res := p.start(s); res != started {
			server = result{"Servidor", "bad", "Servidor " + res + "."}
		}
	}
	if server.State == "ok" && !answers("127.0.0.1", s.Port) {
		server = result{"Servidor", "bad", "Está ligado, mas não respondeu. Feche o RE:Nascido, abra de novo e repita o teste."}
	}
	if !up {
		p.stop()
	}
	r = append(r, server)

	_, own := radminAdapter()
	switch {
	case own == "":
		r = append(r, result{"Radmin VPN", "warn", "Não está ligado. Só faz falta para jogar com amigos."})
	case len(s.Friends) == 0:
		r = append(r, result{"Radmin VPN", "ok", "Ligado."}, result{"Lista de jogadores", "warn", "Está vazia. Para jogar com amigos, coloque o IP deles na aba Jogadores."})
	default:
		r = append(r, result{"Radmin VPN", "ok", "Ligado."}, result{"Lista de jogadores", "ok", fmt.Sprintf("%d na lista.", len(s.Friends))})
	}
	if online != "" {
		if answers(online, s.Port) {
			r = append(r, result{"Aberto para os amigos", "ok", "O servidor responde no seu IP do Radmin."})
		} else {
			r = append(r, result{"Aberto para os amigos", "bad", "O servidor não responde no seu IP do Radmin. Feche para os amigos e abra de novo."})
		}
	}
	if own != "" {
		if firewallOn() {
			r = append(r, result{"Firewall do Windows", "ok", "Ligado. As regras são criadas quando você abre para os amigos."})
		} else {
			r = append(r, result{"Firewall do Windows", "bad", "Está desligado ou liberado em alguma rede. O modo amigos só abre com ele ligado."})
		}
	}
	over := result{"Overlay no jogo", "ok", s.OverlayKey + " abre o RE:Nascido por cima do jogo."}
	if s.OverlayKey == overlay.Off {
		over.Text = "Desligado por você nos Ajustes."
	} else if t := p.overlayProblem(); t != "" {
		over = result{"Overlay no jogo", "warn", t}
	}
	return append(r, over)
}

func (p *Panel) overlayProblem() string {
	if p.over == nil {
		return ""
	}
	return p.over.Problem()
}
