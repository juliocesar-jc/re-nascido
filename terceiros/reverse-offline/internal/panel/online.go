package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"reflect"
	"runtime"
	"strings"
	"time"

	"reverse-offline/internal/lobby"
)

// Playing with friends over Radmin VPN. The server is closed to other PCs unless openOnline ran in this panel:
// it is never saved, so a restart of the panel or the PC always starts closed. Three layers, each enough alone:
// the server only binds this PC's Radmin address and drops anyone but the invited addresses; Windows Firewall
// only lets those addresses reach those two ports; every other port is blocked on the Radmin address meanwhile.

const (
	maxFriends = 5
	udpPort    = 5070
)

// Friend is an invited player: the Radmin address of their PC and the name shown in the game.
type Friend struct {
	IP   string `json:"ip"`
	Name string `json:"name"`
}

var radminNet = net.IPNet{IP: net.IPv4(26, 0, 0, 0).To4(), Mask: net.CIDRMask(8, 32)}

// radminAdapter finds this PC's Radmin VPN adapter and address.
func radminAdapter() (name, ip string) {
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if !strings.Contains(strings.ToLower(i.Name), "radmin") || i.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && radminNet.Contains(n.IP) {
				return i.Name, n.IP.String()
			}
		}
	}
	return "", ""
}

// cleanFriends keeps valid entries. An address must be one single PC inside Radmin, and not this one.
func cleanFriends(in any, own string) ([]Friend, error) {
	list, _ := in.([]any)
	var out []Friend
	seen := map[string]bool{}
	for _, x := range list {
		m, _ := x.(map[string]any)
		ipText, _ := m["ip"].(string)
		name, _ := m["name"].(string)
		ipText, name = strings.TrimSpace(ipText), strings.TrimSpace(name)
		if ipText == "" {
			continue
		}
		ip := net.ParseIP(ipText).To4()
		if ip == nil || !radminNet.Contains(ip) || ip[3] == 255 || ip.Equal(net.IPv4(26, 0, 0, 0)) {
			return nil, fmt.Errorf("%q não é um IP do Radmin. Ele tem quatro números e começa com 26", trunc(ipText, 40))
		}
		if ip.String() == own {
			return nil, errors.New("Esse é o seu próprio IP. Coloque o IP do Radmin de quem vai jogar")
		}
		if seen[ip.String()] {
			continue
		}
		seen[ip.String()] = true
		if name == "" {
			name = "Jogador"
		}
		out = append(out, Friend{ip.String(), trunc(name, 16)})
	}
	if len(out) > maxFriends {
		return nil, fmt.Errorf("Cabem no máximo %d jogadores", maxFriends)
	}
	return out, nil
}

// openOnline restarts the server open to friends, after the firewall is ready.
func (p *Panel) openOnline(s Settings) (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("O modo online só funciona no Windows")
	}
	_, own := radminAdapter()
	if own == "" {
		return "", errors.New("O Radmin VPN não está ligado neste PC. Abra o Radmin, ligue e tente de novo")
	}
	if len(s.Friends) == 0 {
		return "", errors.New("Coloque o IP do Radmin de quem vai jogar")
	}
	if !firewallOn() {
		return "", errors.New("O Firewall do Windows está desligado ou liberado em alguma rede. Por segurança, o servidor não foi aberto")
	}
	if err := p.apply(s); err != nil {
		return "", err
	}
	p.stop()
	p.setOnline("", nil)
	if err := openFirewall(p.Exe, own, s.Port, s.Friends); err != nil {
		return "", errors.New("O Windows não recebeu a sua permissão, então nada foi aberto")
	}
	ready := false
	for i := 0; i < 20 && !ready; i++ {
		time.Sleep(500 * time.Millisecond)
		ready = firewallReady(s.Friends)
	}
	if !ready {
		return "", errors.New("As regras do firewall não ficaram prontas, então o servidor não foi aberto")
	}
	p.setOnline(own, s.Friends)
	if res := p.start(s); res != started {
		p.setOnline("", nil)
		return "", errors.New("Servidor " + res)
	}
	return "Aberto só para quem está na lista.", nil
}

// guests is the invited list with where each one is, as the server last saw them.
func (p *Panel) guests() []map[string]any {
	p.mu.Lock()
	invited := p.invited
	p.mu.Unlock()
	var seen map[string]lobby.Presence
	if b, err := os.ReadFile(p.r().Presence()); err == nil {
		json.Unmarshal(b, &seen)
	}
	out := []map[string]any{}
	for _, f := range invited {
		s := seen[lobby.AccountForIP(f.IP)]
		out = append(out, map[string]any{"name": f.Name, "state": s.State, "since": s.Since})
	}
	return out
}

func (p *Panel) setOnline(ip string, invited []Friend) {
	p.mu.Lock()
	p.online, p.invited = ip, invited
	p.mu.Unlock()
}

func (p *Panel) onlineIP() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.online
}

// sameGuests: the friends list has not changed since the server was opened (the firewall was set for that list).
func (p *Panel) sameGuests(s Settings) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return reflect.DeepEqual(p.invited, s.Friends)
}
