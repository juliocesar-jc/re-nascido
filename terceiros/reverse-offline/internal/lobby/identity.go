package lobby

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"reverse-offline/internal/paths"
)

// AccountForIP maps a client IP to its account id.
func AccountForIP(ip string) string {
	return "player-" + strings.NewReplacer(".", "-", ":", "-").Replace(ip)
}

// IsBot reports a fake player account.
func IsBot(account string) bool { return strings.HasPrefix(account, "bot-") }

// BotAccounts lists bot-1..bot-N.
func (l *Lobby) BotAccounts() []string {
	var r []string
	for i := 1; i <= l.Bots; i++ {
		r = append(r, fmt.Sprintf("bot-%d", i))
	}
	return r
}

// HostAccount is the player on the PC that runs the server.
var HostAccount = AccountForIP("127.0.0.1")

// roomBots lists the bots for a new private room: they fill it, but each friend who may still come keeps a seat
// (see balance). Only the room of this PC's player gets them: bots and someone from another PC never share a match
// (see mixed).
func (l *Lobby) roomBots(owner string, capacity int) []string {
	if owner != HostAccount {
		return nil
	}
	return l.botsUpTo(capacity - 1 - l.coming(nil, owner))
}

// mixed reports that someone from another PC has a seat in s. The game of a guest never gets past loading in a match
// that has bots (it stops at 96%, and everyone has to close the game), so the bots leave as soon as one comes in.
func (s *Session) mixed() bool {
	for _, a := range s.Reserved {
		if !IsBot(a) && a != HostAccount {
			return true
		}
	}
	return false
}

// SetBots changes how many bots there are, with the server running. It is for the next match and for the rooms still
// open: a match that already began keeps the bots it has.
func (l *Lobby) SetBots(n int) {
	l.mu.Lock()
	if n = clamp(n, 0, 9); n != l.Bots {
		logf("bots: %d -> %d", l.Bots, n)
		l.Bots = n
	}
	l.mu.Unlock()
}

// SetInvited says how many people from other PCs were really let in, which Guests rounds up to one.
func (l *Lobby) SetInvited(n int) {
	l.mu.Lock()
	l.invited, l.invitedKnown = max(n, 0), true
	l.mu.Unlock()
}

// SetGuests changes how many people from other PCs there are: each keeps a seat in a new room, and a public match
// waits for those who are still around (see awaited).
func (l *Lobby) SetGuests(n int) {
	l.mu.Lock()
	if n != l.Guests {
		l.guestsAt = now()
	}
	l.Guests, l.MatchPlayers = n, matchSeats
	l.mu.Unlock()
}

// friendsWait, in seconds with nobody else joining the search, is enough for a friend whose game is still opening.
const friendsWait = 60

// matchSeats is how many a match holds, bots included.
const matchSeats = 6

// awaited is how many people a public match among friends should start with: this PC's player and everyone let in,
// except who closed the game or is in another match. People with the game open always count. After
// friendsWait the match starts without who is late.
func (l *Lobby) awaited() int {
	n, free := 1+l.Guests, 0
	for a := range l.heard {
		if l.online(a) && !l.inSession(a) {
			free++
		} else {
			n--
		}
	}
	return clamp(max(n, free), 2, matchSeats)
}

// botsUpTo is BotAccounts cut to at most n.
func (l *Lobby) botsUpTo(n int) []string {
	bots, n := l.BotAccounts(), max(n, 0)
	if len(bots) > n {
		bots = bots[:n]
	}
	return bots
}

// readJSON loads a JSON object from disk; a missing or broken file gives nil.
func readJSON(path string) map[string]any {
	var m map[string]any
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func (l *Lobby) names() map[string]any { return readJSON(paths.Root(l.Root).Players()) }

func (l *Lobby) script() map[string]any { return readJSON(paths.Root(l.Root).BotScript()) }

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// Nickname is the display name: players.json by account or IP, else "Bot N" / "Player N".
func (l *Lobby) Nickname(account string) string {
	if IsNotice(account) {
		return l.noticeName(account)
	}
	names := l.names()
	if v, ok := names[account]; ok {
		return trunc(fmt.Sprint(v), 31)
	}
	if IsBot(account) {
		return "Bot " + strings.SplitN(account, "-", 2)[1]
	}
	for ip, v := range names {
		if AccountForIP(ip) == account {
			return trunc(fmt.Sprint(v), 32)
		}
	}
	parts := strings.Split(account, "-")
	return "Player " + parts[len(parts)-1]
}

// profiles is the serviceProfiles list the game expects for a player.
func (l *Lobby) profiles(account string) []any {
	nick := l.Nickname(account)
	return []any{
		map[string]any{"encryptedUserId": account, "service": "capcom", "nickname": nick},
		map[string]any{"encryptedUserId": account, "service": "steam", "nickname": nick}}
}

// HostFor is the address the player used to reach us (for the signaling endpoint).
func (l *Lobby) HostFor(account string) string {
	l.hostsMu.Lock()
	defer l.hostsMu.Unlock()
	if h, ok := l.hosts[account]; ok {
		return h
	}
	return "127.0.0.1"
}

// rememberHost records the Host header a player sent, without its port.
func (l *Lobby) rememberHost(account, host string) {
	host = strings.TrimSpace(host)
	if host == "" {
		return
	}
	l.hostsMu.Lock()
	l.hosts[account] = stripPort(host)
	l.hostsMu.Unlock()
}

// stripPort turns "name:port", "[v6]:port" or "[v6]" into the bare host. A bare IPv6 address is left alone.
func stripPort(host string) string {
	if strings.Count(host, ":") > 1 && !strings.HasPrefix(host, "[") {
		return host
	}
	h := host
	if i := strings.LastIndex(host, ":"); i >= 0 && !strings.HasSuffix(host, "]") {
		h = host[:i]
	}
	return strings.Trim(h, "[]")
}
