package panel

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"renascido/internal/door"
	"renascido/internal/hub"
	"renascido/internal/lobby"
	"renascido/internal/overlay"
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

// inMatch tells whether the player of this PC is moving in a match. The bodies stay in the game through the pages of the
// result, where Enter confirms: there the lobby has already closed the match.
func (p *Panel) inMatch() bool {
	srv := p.server()
	return srv != nil && matchOn(srv.Presence(lobby.HostAccount)) && p.onMap()
}

// matchOn: the lobby says the player is in a match, or knows nothing of them.
func matchOn(where string) bool { return where == "match" || where == "" || where == "silent" }

// onMap: the tracker saw players' bodies in the game a moment ago.
func (p *Panel) onMap() bool {
	fi, err := os.Stat(p.r().Logs("host_pos.json"))
	return err == nil && time.Since(fi.ModTime()) < 3*time.Second
}

// playsIn tells whether the server of somebody else has this player in a match: here nothing looks into the game, as the
// tracker of who hosts does. While that one sees nobody on the map, they are choosing who to play with, and Enter confirms.
func playsIn(v *hub.View) bool {
	return !v.Loading && slices.ContainsFunc(v.Members, func(m hub.Someone) bool { return m.ID == v.You && m.Dropped == 0 && m.Where == "match" })
}

func (p *Panel) overlayState() overlay.State {
	s, room := p.load(), p.room()
	st := overlay.State{Lang: p.Language(), Server: p.running(), Online: p.onlineIP() != "", Game: playing(), Recorded: s.Mode == "joiner",
		Room: room.Code, RoomPlayers: room.Players, Key: s.OverlayKey, Pad: s.OverlayPad, Quiet: s.OverlayQuiet, SkipIntro: s.SkipIntro, InMatch: p.inMatch(),
		Match: overlay.Match{Bots: s.Bots, Stage: s.Stage, Minutes: s.MatchMin}, FillBots: s.FriendBots, Level: s.level(),
		Chat: s.Together.Chat.overlay(), SoundCut: s.SoundCut}
	if st.Online {
		for _, g := range p.guests() {
			name, _ := g["name"].(string)
			state, _ := g["state"].(string)
			st.Guests = append(st.Guests, overlay.Guest{Name: name, State: state})
		}
		for _, a := range p.requests() {
			st.Requests = append(st.Requests, overlay.Request{ID: a.ID, Name: p.roster.shown(a.ID, a.Name)})
		}
	}
	if j := p.joined(); j["state"] == door.Open {
		st.Host, _ = j["name"].(string)
		st.Room, _ = j["room"].(string)
	}
	if f := p.Friends(); !f.Hosting && f.View != nil {
		st.Host, st.Room = p.roster.shown(f.Host.ID, f.Host.Name), f.View.Room
		st.InMatch = st.InMatch || playsIn(f.View)
	}
	return st
}

// overlayDo runs an action the way the launcher does: same checks, one at a time.
func (p *Panel) overlayDo(action string, m overlay.Match) string {
	body := map[string]any{}
	if what, id, ok := strings.Cut(action, " "); ok && (what == "accept" || what == "refuse") {
		action, body = "reply", map[string]any{"id": id, "yes": what == "accept"}
	}
	if n, ok := strings.CutPrefix(action, "level "); ok {
		level, err := strconv.Atoi(n)
		if err != nil {
			return ""
		}
		return p.setLevel(level)
	}
	switch action {
	case "reply":
	case "panel":
		if p.Front != nil {
			p.Front()
		}
		return ""
	case "restart":
		body = map[string]any{"mode": p.load().Mode, "bots": m.Bots, "stage": m.Stage, "match_min": m.Minutes}
	case "fbots":
		on := !p.load().FriendBots
		if e, _ := p.Do("save", map[string]any{"mode": p.load().Mode, "friend_bots": on})["error"].(string); e != "" {
			return p.say(e)
		}
		if on {
			return overlay.Tr(p.Language(), "Bots completam a Partida Padrão, nunca a sala com senha.")
		}
		return overlay.Tr(p.Language(), "Bots desligados.")
	case "start": // never "stop": with the server off, who is in the game could not get past its menu
	default:
		return ""
	}
	r := p.Do(action, body)
	msg, _ := r["msg"].(string)
	bad, _ := r["error"].(string)
	return p.say(msg + bad)
}

// needsRestart: something the running server uses was changed. The overlay's own settings, the language and
// where the game comes from are not among them.
func needsRestart(used, now Settings) bool {
	for _, s := range []*Settings{&used, &now} {
		s.OverlayKey, s.OverlayQuiet, s.Source, s.GameExe, s.Lang = "", false, "", "", ""
		s.OverlayPad, s.WonQuiet, s.SkipIntro, s.NoPass, s.NoPacks = "", false, false, false, false
		s.SoundCut, s.Together = 0, FriendSettings{}
		s.Friends, s.Prepared = nil, false
		s.Bot, s.BotNames, s.BotChars, s.OwnLevel, s.OwnBot = nil, nil, nil, false, nil // the bots read these when a match begins
	}
	a, _ := json.Marshal(used)
	b, _ := json.Marshal(now)
	return !bytes.Equal(a, b)
}

// launchWait is how long the game gets to open before the panel says something is wrong.
const launchWait = 90 * time.Second

// A game that closes this soon after opening did not close because the player wanted to. crashSure is how long it
// has to be gone, in case it only opened itself again.
const (
	crashSoon = 30 * time.Second
	crashSure = 5 * time.Second
)

// follow notes whether the game really opened after it was asked to.
func (p *Panel) follow() {
	p.mu.Lock()
	p.launched, p.up, p.upLast = time.Now(), time.Time{}, time.Time{}
	p.mu.Unlock()
}

// launching is "" (nothing to say), "opening", "failed" or "closed" (it opened and closed at once), for the launcher.
func (p *Panel) launching(game bool, now time.Time) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.launched.IsZero():
		return ""
	case now.Sub(p.launched) > 10*time.Minute:
		p.launched = time.Time{}
		return ""
	case game:
		if p.up.IsZero() {
			p.up = now
		}
		if p.upLast = now; now.Sub(p.up) >= crashSoon {
			p.launched = time.Time{}
		}
		return ""
	case !p.up.IsZero() && now.Sub(p.upLast) >= crashSure:
		return "closed"
	case !p.up.IsZero():
		return ""
	case now.Sub(p.launched) < launchWait:
		return "opening"
	}
	return "failed"
}
