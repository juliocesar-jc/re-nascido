package door

import (
	"net"
	"slices"
	"strings"
)

// Kinds of network, in the order they are preferred.
const (
	Radmin = "radmin"
	VPN    = "vpn" // another one that joins PCs
	LAN    = "lan" // the one of the house, used only if the player says so
)

// Network is one this PC is on.
type Network struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	IP   string `json:"ip"`
	Kind string `json:"kind"`
	mask net.IPMask
}

func (n Network) broadcast() net.IP {
	ip := net.ParseIP(n.IP).To4()
	if ones, bits := n.mask.Size(); ip == nil || bits != 32 || ones > 30 {
		return nil
	}
	b := make(net.IP, 4)
	for i := range b {
		b[i] = ip[i] | ^n.mask[i]
	}
	return b
}

var (
	radminNet = net.IPNet{IP: net.IPv4(26, 0, 0, 0).To4(), Mask: net.CIDRMask(8, 32)}
	// Adapters that lead to nobody: virtual machines, and VPNs made to hide the PC instead of joining it to others.
	nobody = []string{"virtualbox", "vmware", "hyper-v", "vethernet", "wsl", "docker", "bluetooth", "loopback", "npcap", "warp", "proton",
		"mullvad", "expressvpn", "surfshark", "windscribe", "cyberghost", "nordlynx"}
	joins = []struct{ word, name string }{{"hamachi", "Hamachi"}, {"zerotier", "ZeroTier"}, {"tailscale", "Tailscale"}, {"netbird", "NetBird"},
		{"softether", ""}, {"wireguard", ""}, {"openvpn", ""}, {"tap-windows", ""}, {"wintun", ""}, {"vpn", ""}}
)

// classify says what an adapter is from its name, Windows' description of it and its address. "" = not one to use.
func classify(name, about string, ip net.IP) (kind, shown string) {
	all := strings.ToLower(name + " " + about)
	has := func(w string) bool { return strings.Contains(all, w) }
	switch {
	case ip.To4() == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified():
		return "", ""
	case has("radmin") || radminNet.Contains(ip):
		return Radmin, "Radmin VPN"
	case slices.ContainsFunc(nobody, has):
		return "", ""
	}
	for _, j := range joins {
		if has(j.word) {
			if j.name == "" {
				j.name = name
			}
			return VPN, j.name
		}
	}
	if !ip.IsPrivate() { // straight on the internet
		return "", ""
	}
	return LAN, name
}

// Networks lists the networks this PC is on now, the preferred first.
func Networks() []Network {
	about := descriptions()
	ifs, _ := net.Interfaces()
	var r []Network
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if kind, shown := classify(i.Name, about[i.Index], n.IP); kind != "" {
				r = append(r, Network{ID: kind + ":" + i.Name, Name: shown, IP: n.IP.To4().String(), Kind: kind, mask: n.Mask[len(n.Mask)-4:]})
				break // one address of each
			}
		}
	}
	order := map[string]int{Radmin: 0, VPN: 1, LAN: 2}
	slices.SortStableFunc(r, func(a, b Network) int { return order[a.Kind] - order[b.Kind] })
	return r
}

// Pick is the network to open the server on: the chosen one or, when it is not there, the first VPN. The one of the
// house is never picked by itself.
func Pick(all []Network, chosen string) (Network, bool) {
	for _, n := range all {
		if n.ID == chosen {
			return n, true
		}
	}
	for _, n := range all {
		if n.Kind != LAN {
			return n, true
		}
	}
	return Network{}, false
}
