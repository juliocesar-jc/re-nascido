package panel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"reverse-offline/internal/lobby"
	"reverse-offline/internal/overlay"
	"reverse-offline/internal/tracker"
)

// The panel's side of the overlay (internal/overlay): what it shows, and the actions it may ask for.

// room is the private room open right now.
func (p *Panel) room() lobby.Room {
	p.mu.Lock()
	srv := p.srv
	p.mu.Unlock()
	if srv == nil {
		return lobby.Room{}
	}
	return srv.Room()
}

func (p *Panel) overlayState() overlay.State {
	s, room := p.load(), p.room()
	st := overlay.State{Server: p.running(), Online: p.onlineIP() != "", Game: tracker.GameRunning(), Recorded: s.Mode == "joiner",
		Room: room.Code, RoomPlayers: room.Players, Key: s.OverlayKey, Quiet: s.OverlayQuiet,
		Match: overlay.Match{Bots: s.Bots, Stage: s.Stage, Minutes: s.MatchMin}}
	_, st.IP = radminAdapter()
	if st.Online {
		for _, g := range p.guests() {
			name, _ := g["name"].(string)
			state, _ := g["state"].(string)
			st.Guests = append(st.Guests, overlay.Guest{Name: name, State: state})
		}
	}
	return st
}

// overlayDo runs an action the way the page does, through the panel's own address: same checks, one at a time.
func (p *Panel) overlayDo(port int, action string, m overlay.Match) string {
	body := map[string]any{}
	switch action {
	case "panel":
		OpenURL(fmt.Sprintf("http://127.0.0.1:%d/", port))
		return ""
	case "restart":
		body = map[string]any{"mode": p.load().Mode, "bots": m.Bots, "stage": m.Stage, "match_min": m.Minutes}
	case "start", "stop":
	default:
		return ""
	}
	b, _ := json.Marshal(body)
	c := http.Client{Timeout: 60 * time.Second}
	resp, err := c.Post(fmt.Sprintf("http://127.0.0.1:%d/api/%s", port, action), "application/json", bytes.NewReader(b))
	if err != nil {
		return "O painel não respondeu."
	}
	defer resp.Body.Close()
	var j struct{ Msg, Error string }
	json.NewDecoder(resp.Body).Decode(&j)
	return j.Msg + j.Error
}

// needsRestart: something the running server uses was changed. The overlay's own settings and where the
// game comes from are not among them.
func needsRestart(used, now Settings) bool {
	for _, s := range []*Settings{&used, &now} {
		s.OverlayKey, s.OverlayQuiet, s.Source, s.GameExe = "", false, "", ""
	}
	a, _ := json.Marshal(used)
	b, _ := json.Marshal(now)
	return !bytes.Equal(a, b)
}

// launchWait is how long the game gets to open before the panel says something is wrong.
const launchWait = 90 * time.Second

// follow notes whether the game really opened after it was asked to.
func (p *Panel) follow() {
	p.mu.Lock()
	p.launched = time.Now()
	p.mu.Unlock()
}

// launching is "" (nothing to say), "opening" or "failed", for the page.
func (p *Panel) launching(game bool, now time.Time) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.launched.IsZero():
		return ""
	case game || now.Sub(p.launched) > 10*time.Minute:
		p.launched = time.Time{}
		return ""
	case now.Sub(p.launched) < launchWait:
		return "opening"
	}
	return "failed"
}
