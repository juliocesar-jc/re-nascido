// Package direct joins two PCs over the internet without any server of ours: each side learns its own public address
// from public STUN servers, the two people swap codes by hand, and both sides send to each other at once, which opens
// the way through most routers. PROTOTYPE: it is here to measure how often that works, not to be shipped.
package direct

import (
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"net/netip"
	"strings"
)

const (
	codeVersion = 2
	maxAddrs    = 8
)

// Code is what one person hands to the other: the key only the two of them will share, and where this PC may be.
type Code struct {
	Host  bool // an invitation; false = the answer to one
	Hard  bool // see NAT.Hard
	Key   [32]byte
	Addrs []netip.AddrPort
}

// base32 has no characters that WhatsApp or Discord take for formatting, and does not care about upper or lower case.
var letters = base32.StdEncoding.WithPadding(base32.NoPadding)

const (
	invitePrefix = "RNA"
	answerPrefix = "RNB"
)

func (c Code) String() string {
	b := append([]byte{codeVersion, 0}, c.Key[:]...)
	if c.Hard {
		b[1] = 1
	}
	for i, a := range c.Addrs {
		if i == maxAddrs {
			break
		}
		ip := a.Addr().Unmap().AsSlice()
		b = append(append(b, byte(len(ip))), ip...)
		b = append(b, byte(a.Port()>>8), byte(a.Port()))
	}
	prefix := answerPrefix
	if c.Host {
		prefix = invitePrefix
	}
	sum := sha256.Sum256(append([]byte(prefix), b...))
	return prefix + letters.EncodeToString(append(b, sum[:3]...))
}

var (
	errCode    = errors.New("Esse código não está completo. Copie de novo, do começo ao fim")
	errVersion = errors.New("Esse código é de outra versão do teste. Os dois precisam do mesmo arquivo")
)

// ReadCode understands a code, even with spaces or line breaks in the middle.
func ReadCode(s string) (Code, error) {
	s = strings.ToUpper(strings.Join(strings.Fields(s), ""))
	if len(s) < len(invitePrefix) || len(s) > 1024 {
		return Code{}, errCode
	}
	prefix := s[:len(invitePrefix)]
	b, err := letters.DecodeString(s[len(invitePrefix):])
	if err != nil || prefix != invitePrefix && prefix != answerPrefix || len(b) < 2+32+3 {
		return Code{}, errCode
	}
	body, sum := b[:len(b)-3], sha256.Sum256(append([]byte(prefix), b[:len(b)-3]...))
	if string(sum[:3]) != string(b[len(b)-3:]) {
		return Code{}, errCode
	}
	if body[0] != codeVersion {
		return Code{}, errVersion
	}
	c := Code{Host: prefix == invitePrefix, Hard: body[1]&1 != 0}
	copy(c.Key[:], body[2:34])
	for r := body[34:]; len(r) > 0; {
		n := int(r[0])
		if n != 4 && n != 16 || len(r) < 1+n+2 {
			return Code{}, errCode
		}
		ip, _ := netip.AddrFromSlice(r[1 : 1+n])
		a := netip.AddrPortFrom(ip.Unmap(), uint16(r[1+n])<<8|uint16(r[2+n]))
		if usable(a) && len(c.Addrs) < maxAddrs {
			c.Addrs = append(c.Addrs, a)
		}
		r = r[1+n+2:]
	}
	return c, nil
}

// usable keeps a code from making this PC send packets to a whole network, or to its own programs.
func usable(a netip.AddrPort) bool {
	ip := a.Addr()
	return a.Port() != 0 && ip.IsValid() && !ip.IsUnspecified() && !ip.IsMulticast() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && ip != netip.AddrFrom4([4]byte{255, 255, 255, 255})
}

var carrier = netip.MustParsePrefix("100.64.0.0/10") // between a provider and its customers

// public tells whether an address can be reached from the internet at all.
func public(ip netip.Addr) bool {
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !carrier.Contains(ip)
}
