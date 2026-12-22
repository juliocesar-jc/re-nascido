package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"

	"reverse-offline/internal/lobby"
)

// Playing with friends over Radmin VPN. The server is closed to other PCs unless openOnline ran in this panel:
// it is never saved, so a restart of the panel or the PC always starts closed. Three layers, each enough alone:
// the server only binds this PC's Radmin address and drops anyone but the invited addresses; Windows Firewall
// only lets those addresses reach those two ports; every other port is blocked on the Radmin adapter meanwhile.

const (
	maxFriends = 5
	fwGroup    = "RE-Nascido online"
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

func systemDir() string { return filepath.Join(os.Getenv("SystemRoot"), "System32") }

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func powershellExe() string {
	return filepath.Join(systemDir(), "WindowsPowerShell", "v1.0", "powershell.exe")
}

// powershell runs a read-only query, as plain text and without administrator.
func powershell(script string) *exec.Cmd {
	return exec.Command(powershellExe(), "-NoProfile", "-NonInteractive", "-Command", "$ProgressPreference='SilentlyContinue'\n"+script)
}

// promptRules is PowerShell for the rules Windows itself made for exe when someone answered its "allow access?"
// prompt. They cover every port and every origin (or block the program), so ours replace them.
func promptRules(exe string) string {
	return `Get-NetFirewallRule -Direction Inbound -ErrorAction SilentlyContinue | Where-Object { $_.Name -like '*Query User{*' -and $_.Name.EndsWith('}'+` +
		psQuote(exe) + `, [StringComparison]::OrdinalIgnoreCase) }`
}

// firewallScript runs as administrator, in a window the person sees: it says what it will do, adds the temporary
// rules, waits while the server is up and takes the rules away. Everything in it is fixed or was validated
// (addresses) or quoted (program, adapter). No double quotes: elevate passes it as one argument.
func firewallScript(exe, adapter, own string, tcp int, friends []Friend) string {
	var ips []string
	for _, f := range friends {
		ips = append(ips, psQuote(f.IP))
	}
	return fmt.Sprintf(`$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
$g=%s; $exe=%s; $if=%s; $own=%s; $friends=@(%s)
$Host.UI.RawUI.WindowTitle='RE:Nascido - firewall'
Write-Host 'RE:NASCIDO - FIREWALL DO WINDOWS' -ForegroundColor Red
Write-Host ''
Write-Host 'Enquanto o servidor estiver aberto, na rede do Radmin:'
Write-Host ('  LIBERA    portas %d (TCP) e %d (UDP), só para ' + ($friends -join ', '))
Write-Host '  BLOQUEIA  todas as outras portas deste PC'
Write-Host ''
function Clear-Rules { Get-NetFirewallRule -Group $g -ErrorAction SilentlyContinue | Remove-NetFirewallRule }
Clear-Rules
%s | Remove-NetFirewallRule
try {
  $c=@{Group=$g; Direction='Inbound'; InterfaceAlias=$if; Profile='Any'}
  New-NetFirewallRule @c -DisplayName 'RE-Nascido: bloqueia o resto (TCP)' -Action Block -Protocol TCP -LocalPort '1-%d','%d-65535' | Out-Null
  New-NetFirewallRule @c -DisplayName 'RE-Nascido: bloqueia o resto (UDP)' -Action Block -Protocol UDP -LocalPort '1-%d','%d-65535' | Out-Null
  $a=$c+@{Action='Allow'; Program=$exe; LocalAddress=$own; RemoteAddress=$friends}
  New-NetFirewallRule @a -DisplayName 'RE-Nascido: amigos (UDP)' -Protocol UDP -LocalPort %d | Out-Null
  New-NetFirewallRule @a -DisplayName 'RE-Nascido: amigos (TCP)' -Protocol TCP -LocalPort %d | Out-Null
  Write-Host 'Pronto. Deixe esta janela aberta: ela tira as regras e fecha sozinha quando o servidor fechar.' -ForegroundColor Green
  Write-Host 'Se fechar antes, as regras ficam. Para tirar, vá em Ajustes no RE:Nascido.'
  $limit=(Get-Date).AddHours(12); $gone=0; $wait=20
  while ($gone -lt $wait -and (Get-Date) -lt $limit) {
    Start-Sleep -Seconds 2
    if (Get-NetTCPConnection -LocalAddress $own -LocalPort %d -State Listen -ErrorAction SilentlyContinue) { $gone=0; $wait=5 } else { $gone++ }
  }
} catch { Write-Host $_ -ForegroundColor Yellow; Start-Sleep -Seconds 15
} finally { Clear-Rules }`, psQuote(fwGroup), psQuote(exe), psQuote(adapter), psQuote(own), strings.Join(ips, ","), tcp, udpPort, promptRules(exe),
		tcp-1, tcp+1, udpPort-1, udpPort+1, udpPort, tcp, tcp)
}

// firewallRules counts our temporary rules that exist right now.
func firewallRules() int {
	return count(`Get-NetFirewallRule -Group ` + psQuote(fwGroup) + ` -ErrorAction SilentlyContinue`)
}

// count runs a PowerShell query and counts its results; -1 = it failed.
func count(query string) int {
	out, err := powershell("@(" + query + ").Count").Output()
	n := 0
	if err != nil {
		return -1
	}
	fmt.Sscan(strings.TrimSpace(string(out)), &n)
	return n
}

// firewallOn: Windows Firewall is on, and closed by default, for every kind of network.
func firewallOn() bool {
	out, err := powershell(`@(Get-NetFirewallProfile -PolicyStore ActiveStore | Where-Object { [string]$_.Enabled -ne 'True' -or [string]$_.DefaultInboundAction -ne 'Block' }).Count`).Output()
	return err == nil && strings.TrimSpace(string(out)) == "0"
}

// openOnline restarts the server open to friends, after the firewall is ready.
func (p *Panel) openOnline(s Settings) (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("O modo online só funciona no Windows")
	}
	adapter, own := radminAdapter()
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
	if err := elevate(firewallScript(p.Exe, adapter, own, s.Port, s.Friends)); err != nil {
		return "", errors.New("O Windows não recebeu a sua permissão, então nada foi aberto")
	}
	ready := false
	for i := 0; i < 20 && !ready; i++ {
		time.Sleep(500 * time.Millisecond)
		ready = firewallRules() == 4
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

// clearFirewall removes rules left behind when the PC was switched off during a match.
func clearFirewall(exe string) error {
	return elevate("Write-Host 'RE:Nascido: tirando do firewall as regras que sobraram.'\n" + promptRules(exe) + " | Remove-NetFirewallRule\nGet-NetFirewallRule -Group " + psQuote(fwGroup) + " -ErrorAction SilentlyContinue | Remove-NetFirewallRule\nWrite-Host 'Pronto.'; Start-Sleep -Seconds 3")
}
