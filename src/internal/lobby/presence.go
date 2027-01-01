package lobby

import (
	"encoding/json"
	"os"
	"time"

	"renascido/internal/logx"
)

// Presence is where one player is right now, for the panel's friends list.
type Presence struct {
	State string `json:"state"` // menu, queue (looking for a match), room, match, silent (nothing heard lately), left, dropped (while in a room)
	Since int64  `json:"since"` // unix time the state began
}

// silentAfter: the game pings its notification channel every 10 seconds. Only shown, nobody is removed for it.
const silentAfter = 35 * time.Second

// Seen notes that a player's game has just been heard from.
func (l *Lobby) Seen(account string) {
	l.mu.Lock()
	l.heard[account] = time.Now()
	l.mu.Unlock()
}

// Where is the state of one player (see Presence), "" = not heard from since the server started. It is kept only while
// there is a PresenceFile.
func (l *Lobby) Where(account string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.presence[account].State
}

// Forget is for somebody who left the server, whose address may be of another person next: nobody waits for them any more.
// What is still connected goes on until it closes.
func (l *Lobby) Forget(account string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.conns[account]) > 0 {
		l.leaving[account] = true
		return
	}
	l.erase(account)
}

func (l *Lobby) erase(account string) {
	delete(l.leaving, account)
	delete(l.heard, account)
	delete(l.dropped, account)
	delete(l.presence, account)
}

// updatePresence refreshes every player's state and reports whether one changed.
func (l *Lobby) updatePresence(t time.Time) bool {
	changed := false
	for a := range l.heard {
		state := "menu"
		if len(l.conns[a]) == 0 {
			if state = "left"; l.dropped[a] {
				state = "dropped"
			}
		} else if t.Sub(l.heard[a]) > silentAfter {
			state = "silent"
		} else {
			if t := l.activeTicket(a); t != nil && t.State == ticketQueued {
				state = "queue"
			}
			for _, s := range l.sessionList() {
				if s.Players[a] == nil {
					continue
				}
				state = "room"
				if s.Allocated && (s.JoinDisabled || !s.private()) { // a private room closes its door when the match starts
					state = "match"
				}
			}
		}
		if l.presence[a].State != state {
			l.presence[a] = Presence{state, t.Unix()}
			changed = true
		}
	}
	return changed
}

// writePresence saves the list for the panel, which runs as another process.
func writePresence(file string, all map[string]Presence) {
	b, _ := json.Marshal(all)
	if err := os.WriteFile(file+".tmp", b, 0o644); err == nil {
		// Windows refuses the swap while the panel has the file open to read it, which takes it no time at all.
		for i := 0; i < 20; i++ {
			if os.Rename(file+".tmp", file) == nil {
				return
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
	logx.Log("lobby", "could not save who is connected")
}
