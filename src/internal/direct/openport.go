package direct

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// Most home routers open a port when a program inside asks (UPnP IGD). The port leads only to this Link's socket, which
// ignores whoever does not have the key, and it closes by itself after portLease if the program does not close it.

const (
	portLease = 2 * time.Hour
	maxXML    = 256 << 10
	portNote  = "RE-NASCIDO"
)

// Opened is a port of the router that leads here.
type Opened struct {
	At      netip.AddrPort
	control string
	service string
	inner   netip.AddrPort
}

// OpenPort asks the router for a port that leads to this link.
func (l *Link) OpenPort(ctx context.Context) (*Opened, error) {
	ip, ok := ownAddress(l.opt.From)
	if !ok {
		return nil, errNoRouter
	}
	return OpenPort(ctx, netip.AddrPortFrom(ip, l.port(l.v4)))
}

var (
	errNoRouter = errors.New("no router offered to open a port")
	errRefused  = errors.New("the router refused")
)

// OpenPort asks the router of the network where inner is.
func OpenPort(ctx context.Context, inner netip.AddrPort) (*Opened, error) {
	return openPort(ctx, inner, &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900})
}

func openPort(ctx context.Context, inner netip.AddrPort, search *net.UDPAddr) (*Opened, error) {
	s, err := listenOn("udp4", inner.Addr())
	if err != nil {
		return nil, err
	}
	defer s.Close()
	stop := context.AfterFunc(ctx, func() { s.Close() })
	defer stop()
	to := search.AddrPort()
	for _, st := range []string{"urn:schemas-upnp-org:device:InternetGatewayDevice:1", "urn:schemas-upnp-org:device:InternetGatewayDevice:2"} {
		s.WriteToUDPAddrPort([]byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: "+st+"\r\n\r\n"), netip.AddrPortFrom(to.Addr().Unmap(), to.Port()))
	}
	buf, tried := make([]byte, 4096), map[string]bool{}
	for {
		n, from, err := s.ReadFromUDPAddrPort(buf)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil, errNoRouter
			}
			continue
		}
		at := header(string(buf[:n]), "location")
		if tried[at] || !sameHost(at, from.Addr().Unmap()) {
			continue // a device only speaks for itself
		}
		tried[at] = true
		if o, err := askRouter(ctx, at, inner); err == nil {
			return o, nil
		}
	}
}

func header(s, name string) string {
	for line := range strings.Lines(s) {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), name) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func sameHost(address string, ip netip.Addr) bool {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" {
		return false
	}
	h, err := netip.ParseAddr(u.Hostname())
	return err == nil && h == ip && (ip.IsPrivate() || ip.IsLoopback())
}

type upnpDevice struct {
	Services []struct {
		Type    string `xml:"serviceType"`
		Control string `xml:"controlURL"`
	} `xml:"serviceList>service"`
	Devices []upnpDevice `xml:"deviceList>device"`
}

func (d upnpDevice) find(depth int) (kind, control string) {
	for _, s := range d.Services {
		if strings.Contains(s.Type, ":WANIPConnection:") || strings.Contains(s.Type, ":WANPPPConnection:") {
			return s.Type, s.Control
		}
	}
	for _, x := range d.Devices {
		if depth < 6 {
			if k, c := x.find(depth + 1); k != "" {
				return k, c
			}
		}
	}
	return "", ""
}

var routerClient = http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, // straight, without a proxy
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func askRouter(ctx context.Context, location string, inner netip.AddrPort) (*Opened, error) {
	q, err := http.NewRequestWithContext(ctx, "GET", location, nil)
	if err != nil {
		return nil, err
	}
	b, err := fetch(q)
	if err != nil {
		return nil, err
	}
	var root struct {
		Device upnpDevice `xml:"device"`
	}
	if err := xml.Unmarshal(b, &root); err != nil {
		return nil, err
	}
	kind, control := root.Device.find(0)
	base, _ := url.Parse(location)
	c, err := base.Parse(control)
	if kind == "" || strings.ContainsAny(kind, "<>\"&") || err != nil || c.Host != base.Host {
		return nil, errNoRouter
	}
	o := &Opened{control: c.String(), service: kind, inner: inner}
	b, err = o.call(ctx, "GetExternalIPAddress", "")
	if err != nil {
		return nil, err
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(element(b, "NewExternalIPAddress")))
	if err != nil || !public(ip) {
		return nil, errors.New("the router is itself behind another one") // of the provider: its port leads nowhere
	}
	o.At = netip.AddrPortFrom(ip, inner.Port())
	if err := o.Renew(ctx); err != nil {
		if !errors.Is(err, errRefused) { // it may have opened the port, and only the answer was lost
			go o.giveBack()
		}
		return nil, err
	}
	return o, nil
}

// giveBack closes a port that may be open, unless the router says that it is of another PC.
func (o *Opened) giveBack() {
	ctx, done := context.WithTimeout(context.Background(), 3*time.Second)
	defer done()
	b, err := o.call(ctx, "GetSpecificPortMappingEntry", fmt.Sprintf("<NewRemoteHost></NewRemoteHost><NewExternalPort>%d</NewExternalPort><NewProtocol>UDP</NewProtocol>", o.At.Port()))
	if err == nil && strings.TrimSpace(element(b, "NewInternalClient")) != o.inner.Addr().String() {
		return
	}
	o.Close()
}

// Renew asks for the port for another portLease.
func (o *Opened) Renew(ctx context.Context) error {
	_, err := o.call(ctx, "AddPortMapping", fmt.Sprintf("<NewRemoteHost></NewRemoteHost><NewExternalPort>%d</NewExternalPort><NewProtocol>UDP</NewProtocol>"+
		"<NewInternalPort>%d</NewInternalPort><NewInternalClient>%s</NewInternalClient><NewEnabled>1</NewEnabled>"+
		"<NewPortMappingDescription>%s</NewPortMappingDescription><NewLeaseDuration>%d</NewLeaseDuration>",
		o.At.Port(), o.inner.Port(), o.inner.Addr(), portNote, int(portLease.Seconds())))
	return err
}

// Close gives the port back.
func (o *Opened) Close() {
	ctx, done := context.WithTimeout(context.Background(), 3*time.Second)
	defer done()
	o.call(ctx, "DeletePortMapping", fmt.Sprintf("<NewRemoteHost></NewRemoteHost><NewExternalPort>%d</NewExternalPort><NewProtocol>UDP</NewProtocol>", o.At.Port()))
}

func (o *Opened) call(ctx context.Context, action, args string) ([]byte, error) {
	body := `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>` +
		"<u:" + action + ` xmlns:u="` + o.service + `">` + args + "</u:" + action + "></s:Body></s:Envelope>"
	q, err := http.NewRequestWithContext(ctx, "POST", o.control, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	q.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	q.Header.Set("SOAPAction", `"`+o.service+"#"+action+`"`)
	return fetch(q)
}

func fetch(q *http.Request) ([]byte, error) {
	r, err := routerClient.Do(q)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %d", errRefused, r.StatusCode)
	}
	return io.ReadAll(io.LimitReader(r.Body, maxXML))
}

func element(b []byte, name string) string {
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, err := d.Token()
		if err != nil {
			return ""
		}
		if e, ok := t.(xml.StartElement); ok && e.Name.Local == name {
			var s string
			d.DecodeElement(&s, &e)
			return s
		}
	}
}
