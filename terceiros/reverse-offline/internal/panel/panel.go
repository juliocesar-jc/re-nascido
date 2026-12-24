// Package panel is the local control panel (http://127.0.0.1:5090/): start/stop the server, choose the
// mode, bots, names, characters and bot behaviour. Settings live in panel_settings.json; on save they are
// written to players.json and bot_script.json (template + bot behaviour).
package panel

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"reverse-offline/internal/paths"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"reverse-offline/internal/bots"
	"reverse-offline/internal/httpapi"
	"reverse-offline/internal/logx"
	"reverse-offline/internal/overlay"
	"reverse-offline/internal/server"
	"reverse-offline/internal/setup"
	"reverse-offline/internal/tracker"
)

//go:embed page.html
var page string

//go:embed logo.png
var logo []byte

// maxBots: a match holds 6 players, so you and 5 bots.
const maxBots = 5

// matchSize: players a public match starts with. A match needs 2 and holds maxBots+1; in bot-hosts mode it is
// you and the recorded host.
func matchSize(s Settings) int {
	if s.Mode == "joiner" {
		return 2
	}
	return int(clampf(float64(s.Bots+max(s.People, 1)), 2, maxBots+1))
}

// friendBots: how many bots play along with friends. Each invited person keeps a seat; the recorded bot cannot join.
func friendBots(s Settings) int {
	if !s.FriendBots || s.Mode == "joiner" {
		return 0
	}
	return max(0, min(s.Bots, maxBots-len(s.Friends)))
}

// charNames: the survivors the game lets you pick (CharacterSpawnUserData); Carlos (5) is in the enum only.
var charNames = []string{"Random", "Leon", "Claire", "Hunk", "Jill", "Ada", "Chris",
	"Umber Eyes", "Canine", "Lobo", "Night Howl", "Tundra"}
var charIDs = map[string]int{"Leon": 1, "Claire": 2, "Hunk": 3, "Jill": 4, "Ada": 6, "Chris": 7,
	"Umber Eyes": 8, "Canine": 9, "Lobo": 10, "Night Howl": 11, "Tundra": 12}

// Settings is panel_settings.json.
type Settings struct {
	Mode       string         `json:"mode"`
	Bots       int            `json:"bots"`   // 0 = none (friends only)
	People     int            `json:"people"` // real players a public match waits for, you included
	Port       int            `json:"port"`
	MatchMin   int            `json:"match_min"` // match length in minutes (experimental): 0 = the game's 5
	Stage      int            `json:"stage"`     // map picker (experimental): 0 = the game picks, else bots.Stages
	TU         string         `json:"tu"`        // title update reported to the game ("" = none), httpapi.PatchTypes
	PlayerName string         `json:"player_name"`
	BotNames   []string       `json:"bot_names"`
	BotChars   []string       `json:"bot_chars"`
	Bot        map[string]any `json:"bot"`
	Friends    []Friend       `json:"friends,omitempty"` // invited players; used only while the server is open online
	FriendBots bool           `json:"friend_bots"`       // bots also join the private room while it is open to friends
	// The overlay over the game (internal/overlay): its key, or "off", and whether it also shows short notices.
	OverlayKey   string `json:"overlay_key"`
	OverlayQuiet bool   `json:"overlay_quiet"`
	// Where the game comes from (setup.Source): "steam", "external" or "" = as in the installer; GameExe is the
	// program found in the chosen folder, kept when the player goes back to Steam.
	Source  string `json:"source,omitempty"`
	GameExe string `json:"game_exe,omitempty"`
}

func defaults() Settings {
	return Settings{Mode: "host", Bots: 3, People: 1, Port: 5080, TU: httpapi.DefaultTU, OverlayKey: overlay.DefaultKey, PlayerName: "Player", BotNames: []string{"Bot 1", "Bot 2", "Bot 3", "Bot 4", "Bot 5"},
		BotChars: []string{"Random", "Random", "Random", "Random", "Random"},
		Bot: map[string]any{"shoot": true, "fire_rate": 8.0, "burst": []any{5.0, 10.0}, "burst_pause": []any{0.4, 1.0},
			"miss_chance": 0.05, "spread": 0.25, "shoot_range": 28.0, "reaction": []any{0.3, 0.7}, "speed": 3.9,
			"near": 7.0, "far": 14.0, "roll_chance": 0.7, "dodge_cooldown": 1.8, "aim_cone_deg": 12.0, "creature": true,
			"move_shoot": true, "aim_speed": 1.8, "infinite_ammo": false}}
}

// Panel serves the UI and runs the server.
type Panel struct {
	Root string
	Exe  string // this program
	// KeepIn: where setup keeps a copy of the program for the shortcuts ("" = the shortcuts use Exe).
	KeepIn string
	// AutoPlay: start the server and the game as soon as the panel is up (the desktop shortcut).
	AutoPlay bool
	mu       sync.Mutex
	proc     sync.Mutex     // one start/stop at a time
	srv      *server.Server // nil = off; it runs inside this program
	logf     *os.File
	since    time.Time
	online   string           // this PC's Radmin address while the server is open to friends ("" = this PC only)
	invited  []Friend         // who it was opened for
	launched time.Time        // when the game was asked to open, until it does
	src      setup.Source     // where the game comes from; see useSource
	over     *overlay.Overlay // nil until Serve
}

func (p *Panel) path(n string) string { return filepath.Join(p.Root, n) }

func (p *Panel) r() paths.Root { return paths.Root(p.Root) }

func (p *Panel) load() Settings {
	s := defaults()
	if b, err := os.ReadFile(p.r().PanelSettings()); err == nil {
		saved := Settings{TU: s.TU, People: 1, OverlayKey: s.OverlayKey} // settings saved before the setting existed get the default
		if json.Unmarshal(b, &saved) == nil {
			bot := s.Bot
			for k, v := range saved.Bot {
				bot[k] = v
			}
			s = saved
			s.Bot = bot
			if s.Port == 0 {
				s.Port = 5080
			}
			if !overlay.ValidKey(s.OverlayKey) {
				s.OverlayKey = overlay.DefaultKey
			}
			for len(s.BotNames) < maxBots {
				s.BotNames = append(s.BotNames, fmt.Sprintf("Bot %d", len(s.BotNames)+1))
			}
			for len(s.BotChars) < maxBots {
				s.BotChars = append(s.BotChars, "Random")
			}
		}
	}
	return s
}

func num(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

func clampf(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }

func (p *Panel) clean(in map[string]any) Settings {
	s := p.load()
	if m, _ := in["mode"].(string); m == "joiner" {
		s.Mode = "joiner"
	} else {
		s.Mode = "host"
	}
	if s.Mode == "joiner" {
		s.Bots = 1
	} else if b, ok := num(in["bots"]); ok {
		s.Bots = int(clampf(b, 0, maxBots))
	}
	if v, ok := num(in["people"]); ok {
		s.People = int(clampf(v, 1, maxBots+1))
	}
	if v, ok := num(in["match_min"]); ok {
		s.MatchMin = int(clampf(v, 0, 30))
	}
	if v, ok := num(in["stage"]); ok {
		s.Stage = 0
		if _, known := bots.Stages[int(v)]; known {
			s.Stage = int(v)
		}
	}
	if tu, ok := in["tu"].(string); ok && httpapi.ValidTU(tu) {
		s.TU = tu
	}
	if k, ok := in["overlay_key"].(string); ok && overlay.ValidKey(k) {
		s.OverlayKey = k
	}
	if v, ok := in["friend_bots"].(bool); ok {
		s.FriendBots = v
	}
	if v, ok := in["overlay_quiet"].(bool); ok {
		s.OverlayQuiet = v
	}
	if n, ok := in["player_name"].(string); ok {
		n = strings.TrimSpace(n)
		if n == "" {
			n = "Player"
		}
		s.PlayerName = trunc(n, 16)
	}
	if names, ok := in["bot_names"].([]any); ok {
		for i := 0; i < maxBots; i++ {
			n := ""
			if i < len(names) {
				n, _ = names[i].(string)
			}
			n = strings.TrimSpace(n)
			if n == "" {
				n = fmt.Sprintf("Bot %d", i+1)
			}
			s.BotNames[i] = trunc(n, 16)
		}
	}
	if chars, ok := in["bot_chars"].([]any); ok {
		for i := 0; i < maxBots; i++ {
			c := "Random"
			if i < len(chars) {
				if v, _ := chars[i].(string); contains(charNames, v) {
					c = v
				}
			}
			s.BotChars[i] = c
		}
	}
	if v, ok := in["friends"]; ok {
		if f, err := cleanFriends(v, ""); err == nil {
			s.Friends = f
		}
	}
	nb, _ := in["bot"].(map[string]any)
	setf := func(k string, lo, hi float64) {
		if v, ok := num(nb[k]); ok {
			s.Bot[k] = clampf(v, lo, hi)
		}
	}
	setf("fire_rate", 1, 12)
	setf("miss_chance", 0, 1)
	setf("spread", 0, 3)
	setf("shoot_range", 3, 60)
	setf("speed", 1, 6)
	setf("aim_speed", 0.5, 4)
	setf("near", 2, 30)
	setf("far", 3, 40)
	setf("roll_chance", 0, 1)
	setf("dodge_cooldown", 0.5, 10)
	setf("aim_cone_deg", 2, 45)
	if n, _ := num(s.Bot["near"]); true {
		if f, _ := num(s.Bot["far"]); f < n+1 {
			s.Bot["far"] = n + 1
		}
	}
	if r, ok := nb["reaction"].([]any); ok && len(r) >= 2 {
		a, _ := num(r[0])
		b, _ := num(r[1])
		s.Bot["reaction"] = []any{clampf(a, 0.1, 5), clampf(max(a, b), 0.1, 5)}
	}
	if r, ok := nb["burst"].([]any); ok && len(r) >= 2 {
		bmax, _ := num(r[1])
		bm := int(clampf(bmax, 1, 15))
		s.Bot["burst"] = []any{float64(max(1, bm/2)), float64(bm)}
	}
	if r, ok := nb["burst_pause"].([]any); ok && len(r) >= 1 {
		pmin, _ := num(r[0])
		pm := clampf(pmin, 0.2, 10)
		s.Bot["burst_pause"] = []any{pm, float64(int(pm*25+0.5)) / 10}
	}
	for _, k := range []string{"shoot", "creature", "move_shoot", "infinite_ammo"} {
		if v, ok := nb[k].(bool); ok {
			s.Bot[k] = v
		}
	}
	return s
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func (p *Panel) apply(s Settings) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, _ := json.MarshalIndent(s, "", " ")
	if err := os.WriteFile(p.r().PanelSettings(), b, 0o644); err != nil {
		return err
	}
	pl := map[string]string{"127.0.0.1": s.PlayerName}
	for _, f := range s.Friends {
		pl[f.IP] = f.Name
	}
	for i, n := range s.BotNames {
		pl[fmt.Sprintf("bot-%d", i+1)] = n
	}
	b, _ = json.MarshalIndent(pl, "", "  ")
	os.WriteFile(p.r().Players(), b, 0o644)
	tb, err := os.ReadFile(p.r().Template(s.Mode))
	if err != nil {
		return err
	}
	var cfg map[string]any
	if err := json.Unmarshal(tb, &cfg); err != nil {
		return err
	}
	if syn, ok := cfg["usercmd_synth"].(map[string]any); ok {
		for k, v := range s.Bot {
			syn[k] = v
		}
	}
	chars := map[string]any{}
	for i, c := range s.BotChars {
		if c != "Random" {
			chars[fmt.Sprintf("bot-%d", i+1)] = c
		}
	}
	cfg["bot_characters"] = chars
	cfg["stage"] = s.Stage
	cfg["match_seconds"] = s.MatchMin * 60
	cfg["_panel"] = "written by the control panel from " + filepath.Base(p.r().Template(s.Mode))
	out := orderedMerge(tb, cfg) // keeps the template's key order (rule tables are tried in file order)
	tmp := p.r().BotScript() + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p.r().BotScript())
}

// ---- process supervision

func portFree(port int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	l.Close()
	u, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 5070})
	if err != nil {
		return false
	}
	u.Close()
	return true
}

func (p *Panel) running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.srv != nil
}

// started is what start returns when the server came up.
const started = "ligado"

func (p *Panel) start(s Settings) string {
	if p.running() {
		return "já estava ligado"
	}
	for i := 0; i < 50 && !portFree(s.Port); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if !portFree(s.Port) {
		return fmt.Sprintf("não ligou: a porta %d ou a UDP 5070 está em uso por outro programa", s.Port)
	}
	os.MkdirAll(p.r().Logs(), 0o755)
	b, _ := json.Marshal(s)
	os.WriteFile(p.r().Logs("panel_started.json"), b, 0o644)
	logf, err := os.Create(p.r().Logs("server_stdout.log"))
	if err != nil {
		return "não ligou, falha ao gravar os registros: " + err.Error()
	}
	os.Remove(p.r().Presence()) // from the last time
	online, withFriends := p.onlineIP(), friendBots(s)
	if online != "" { // a public match waits for the people only; bots, if wanted, join the private room
		s.Mode, s.Bots, s.People = "host", 0, 1+len(s.Friends)
	}
	opt := server.Options{Root: p.Root, Ports: []int{s.Port}, Bots: s.Bots, Players: matchSize(s), FillWait: 15, TU: s.TU, Listen: online}
	if !httpapi.ValidTU(opt.TU) {
		opt.TU = httpapi.DefaultTU
	}
	if online != "" {
		opt.Bots = withFriends
		opt.Friends = map[string]bool{}
		for _, f := range s.Friends {
			opt.Friends[f.IP] = true
		}
	}
	logx.SetOutput(logf)
	srv, err := server.Start(opt)
	if err != nil {
		logx.SetOutput(io.Discard)
		logf.Close()
		return "não ligou, veja o registro técnico em Ajustes"
	}
	p.mu.Lock()
	p.srv, p.logf, p.since = srv, logf, time.Now()
	p.mu.Unlock()
	return started
}

func (p *Panel) stop() string {
	p.mu.Lock()
	srv, logf := p.srv, p.logf
	p.srv, p.logf = nil, nil
	p.mu.Unlock()
	if srv == nil {
		return "já estava desligado"
	}
	srv.Stop()
	logx.SetOutput(io.Discard)
	logf.Close()
	return "desligado"
}

// source is where the game comes from now.
func (p *Panel) source() setup.Source {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.src
}

// useSource puts the saved choice in use.
func (p *Panel) useSource(s Settings) {
	src := setup.Choose(s.Source, s.GameExe)
	tracker.SetGameExe(src.ExeName())
	p.mu.Lock()
	p.src = src
	p.mu.Unlock()
}

const pickTitle = "Escolha a pasta do Resident Evil Re:Verse. É a que tem o arquivo re_chunk_000.pak."

// setSource changes where the game comes from. Only this action does: the folder is checked here and the program is
// found by us, so no path to run is ever taken from the page as it is. External with no folder uses the one chosen
// before, or asks for it; pick always asks.
func (p *Panel) setSource(external, pick bool, folder string) (string, error) {
	if tracker.GameRunning() {
		return "", errors.New("Feche o jogo antes de trocar a origem.")
	}
	s := p.load()
	if !external {
		s.Source = setup.SourceSteam
	} else {
		if known := p.source().Exe; s.GameExe == "" {
			s.GameExe = known // chosen in the installer
		}
		if _, err := (setup.Source{External: true, Exe: s.GameExe}).Dir(); pick || folder != "" || err != nil {
			if folder == "" {
				if folder, err = setup.PickFolder(pickTitle); err != nil {
					return "", err
				} else if folder == "" {
					return "Nada mudou.", nil
				}
			}
			if s.GameExe, err = setup.FindExe(folder); err != nil {
				return "", err
			}
		}
		s.Source = setup.SourceExternal
	}
	if err := p.apply(s); err != nil {
		return "", err
	}
	p.useSource(s)
	if external {
		return "O jogo vai abrir por " + filepath.Base(s.GameExe) + ", na pasta escolhida.", nil
	}
	return "O jogo vai abrir pela Steam.", nil
}

// play is the one-click start: the server if it isn't up, then the game, pointed at the server.
func (p *Panel) play(s Settings) string {
	msg := "Servidor ligado"
	if !p.running() {
		p.setOnline("", nil)
		if err := p.apply(s); err != nil {
			return "Servidor não ligou: " + err.Error()
		}
		res := p.start(s)
		msg = "Servidor " + res
		if res != started {
			return msg
		}
	}
	return msg + p.launch(s.Port)
}

// launch opens the game unless it is open, and ends a "server is up" message with what happened.
func (p *Panel) launch(port int) string {
	if tracker.GameRunning() {
		return ", e o jogo já está aberto."
	}
	note := p.refill()
	src := p.source()
	if err := src.Launch(port); err != nil {
		return ", mas o jogo não abriu: " + err.Error()
	}
	p.follow()
	if src.External {
		return ", abrindo o jogo." + note
	}
	return ", abrindo o jogo pela Steam." + note
}

// install runs the one-click setup for this program; block = the player wants Steam achievements blocked.
func (p *Panel) install(block bool) (string, error) {
	game, err := p.source().Dir()
	if err != nil {
		return "", err
	}
	lines, err := setup.Install(p.Exe, p.KeepIn, game, block, tracker.GameRunning())
	return oneLine(lines), err
}

// uninstall undoes install (shortcuts, achievement blocker); the settings folder stays.
func (p *Panel) uninstall() (string, error) {
	game, _ := p.source().Dir() // "" = look in Steam
	lines, err := setup.Uninstall(game, tracker.GameRunning())
	return oneLine(lines), err
}

func oneLine(lines []string) string {
	for i, l := range lines {
		lines[i] = strings.Join(strings.Fields(l), " ") // the lines are column-aligned for the console
	}
	return strings.Join(lines, "; ")
}

// RemotePlay asks a panel that is already running on port to play. ok = one answered.
func RemotePlay(port int) (msg string, ok bool) {
	c := http.Client{Timeout: 30 * time.Second}
	resp, err := c.Post(fmt.Sprintf("http://127.0.0.1:%d/api/play", port), "application/json", strings.NewReader("{}"))
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	var j map[string]any
	if json.NewDecoder(resp.Body).Decode(&j) != nil {
		return "", false
	}
	if m, isStr := j["msg"].(string); isStr {
		return m, true
	}
	e, _ := j["error"].(string)
	return e, e != ""
}

// ---- status

func (p *Panel) events(n int) []string {
	b, err := os.ReadFile(p.r().Logs("server_stdout.log"))
	if err != nil {
		return []string{}
	}
	if len(b) > 400000 {
		b = b[len(b)-400000:]
	}
	var keep []string
	for _, l := range strings.Split(string(b), "\n") {
		hb := strings.Contains(l, "[hostbot]") && !strings.Contains(l, "cmd=(") && !strings.Contains(l, "reply to") &&
			!strings.Contains(l, "survivor msg")
		if hb || strings.Contains(l, "[lobby]") || strings.Contains(l, "panic") || strings.Contains(l, "listening") ||
			strings.Contains(l, "error") {
			if len(l) > 24 && l[0] == '[' {
				l = strings.Replace(l[1:24], "T", " ", 1) + "  " + l[strings.Index(l, "] ")+2:]
			}
			if len(l) > 190 {
				l = l[:190]
			}
			keep = append(keep, l)
		}
	}
	if len(keep) > n {
		keep = keep[len(keep)-n:]
	}
	return keep
}

func (p *Panel) knownChars() []string {
	names := []string{"Claire"}
	var data map[string]any
	if b, err := os.ReadFile(p.r().Game("loadouts.json")); err == nil {
		json.Unmarshal(b, &data)
	}
	for _, n := range charNames {
		if _, ok := data[strconv.Itoa(charIDs[n])]; ok && n != "Claire" {
			names = append(names, n)
		}
	}
	return names
}

func (p *Panel) status() map[string]any {
	s := p.load()
	up := p.running()
	game := tracker.GameRunning()
	radminName, radminIP := radminAdapter()
	st := map[string]any{"online": up && p.onlineIP() != "", "radmin": radminName != "", "radmin_ip": radminIP, "server": up, "game": game, "settings": s, "events": p.events(14),
		"known_chars": p.knownChars(), "in_match": false, "players_seen": 0, "tracker": false, "setup": setup.Check(p.source()), "maxed": p.maxed(), "root": p.Root,
		"patch_types": httpapi.PatchTypes, "default_tu": httpapi.DefaultTU, "room": p.room().Code, "launching": p.launching(game, time.Now()),
		"overlay_problem": p.overlayProblem()}
	if up {
		if p.onlineIP() != "" {
			st["guests"] = p.guests()
		}
		st["since"] = float64(p.since.Unix())
		var used Settings
		if b, err := os.ReadFile(p.r().Logs("panel_started.json")); err == nil && json.Unmarshal(b, &used) == nil {
			st["restart_needed"] = needsRestart(used, s)
		}
	}
	if fi, err := os.Stat(p.r().Logs("host_pos.json")); err == nil && time.Since(fi.ModTime()) < 3*time.Second && game {
		st["in_match"], st["tracker"] = true, true
		var rec map[string]any
		if b, err := os.ReadFile(p.r().Logs("host_pos.json")); err == nil && json.Unmarshal(b, &rec) == nil {
			if sl, ok := rec["slots"].(map[string]any); ok {
				st["players_seen"] = len(sl)
			}
		}
	} else if up && game {
		st["tracker"] = true
	}
	return st
}

// ---- HTTP

// Serve runs the panel on 127.0.0.1:port (blocks).
func (p *Panel) Serve(port int, openBrowser bool) error {
	if _, err := os.Stat(p.r().PanelSettings()); err != nil {
		p.apply(p.load())
	}
	p.useSource(p.load())
	mux := http.NewServeMux()
	j := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(page))
	})
	mux.HandleFunc("/logo.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(logo)
	})
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) { j(w, 200, p.status()) })
	mux.HandleFunc("/api/firewall", func(w http.ResponseWriter, r *http.Request) {
		j(w, 200, map[string]any{"rules": firewallRules(), "wide": count(promptRules(p.Exe))})
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			j(w, 405, map[string]any{"error": "POST only"})
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != fmt.Sprintf("http://127.0.0.1:%d", port) && o != fmt.Sprintf("http://localhost:%d", port) {
			j(w, 403, map[string]any{"error": "bad origin"})
			return
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		act := strings.TrimPrefix(r.URL.Path, "/api/")
		if act == "start" || act == "stop" || act == "restart" || act == "play" || act == "online" || act == "clearfw" || act == "setup" || act == "uninstall" || act == "check" || act == "maxon" || act == "maxoff" || act == "source" {
			if !p.proc.TryLock() {
				j(w, 409, map[string]any{"error": "Outra ação ainda está em andamento. Tente de novo em instantes."})
				return
			}
			defer p.proc.Unlock()
		}
		s := p.load()
		if len(body) > 0 && act != "setup" && act != "uninstall" && act != "source" {
			s = p.clean(body)
		}
		if f, sent := body["friends"]; sent && act != "online" { // a mistyped address must be told, not dropped
			_, own := radminAdapter()
			if _, err := cleanFriends(f, own); err != nil {
				j(w, 200, map[string]any{"error": err.Error() + "."})
				return
			}
		}
		switch act {
		case "save":
			if err := p.apply(s); err != nil {
				j(w, 500, map[string]any{"error": err.Error()})
				return
			}
			msg := "Salvo."
			if p.running() {
				msg += " Reinicie o servidor para aplicar."
			}
			j(w, 200, map[string]any{"msg": msg})
		case "start":
			p.setOnline("", nil)
			p.apply(s)
			j(w, 200, map[string]any{"msg": "Servidor " + p.start(s) + "."})
		case "stop":
			p.setOnline("", nil)
			j(w, 200, map[string]any{"msg": "Servidor " + p.stop() + "."})
		case "online":
			_, own := radminAdapter()
			f, err := cleanFriends(body["friends"], own)
			if err == nil {
				s.Friends = f
				var msg string
				if msg, err = p.openOnline(s); err == nil {
					if game, _ := body["play"].(bool); game {
						msg = "Servidor aberto só para a sua lista" + p.launch(s.Port)
					}
					j(w, 200, map[string]any{"msg": msg})
					return
				}
			}
			j(w, 200, map[string]any{"error": err.Error() + "."})
		case "check":
			j(w, 200, map[string]any{"results": p.check()})
		case "overlay":
			if !p.over.Show() {
				j(w, 200, map[string]any{"error": "O Windows não deixou abrir o overlay."})
				return
			}
			j(w, 200, map[string]any{"msg": "Aberto no canto da tela. Esc fecha."})
		case "clearfw":
			if p.onlineIP() != "" {
				j(w, 200, map[string]any{"error": "Feche o servidor para os amigos primeiro."})
			} else if clearFirewall(p.Exe) != nil {
				j(w, 200, map[string]any{"error": "O Windows não recebeu a sua permissão, então as regras continuam lá."})
			} else {
				j(w, 200, map[string]any{"msg": "Regras removidas."})
			}
		case "restart":
			if p.running() && p.onlineIP() != "" && !p.sameGuests(s) {
				if _, err := p.openOnline(s); err != nil {
					j(w, 200, map[string]any{"error": err.Error() + "."})
					return
				}
				j(w, 200, map[string]any{"msg": "Servidor reiniciado com a lista nova."})
				return
			}
			p.apply(s)
			p.stop()
			time.Sleep(500 * time.Millisecond)
			j(w, 200, map[string]any{"msg": strings.Replace("Servidor "+p.start(s)+".", "Servidor "+started, "Servidor reiniciado", 1)})
		case "play":
			j(w, 200, map[string]any{"msg": p.play(s)})
		case "join":
			hostIP, _ := body["host_ip"].(string)
			port := 5080
			if v, ok := body["port"].(float64); ok && v > 0 {
				port = int(v)
			}
			ip := net.ParseIP(hostIP)
			if ip == nil || !radminNet.Contains(ip.To4()) {
				j(w, 200, map[string]any{"error": "IP inválido. Use o IP do Radmin do host (começa com 26)."})
				return
			}
			src := p.source()
			if !src.External || src.Exe == "" {
				j(w, 200, map[string]any{"error": "Escolha a pasta do jogo antes de conectar."})
				return
			}
			if err := src.LaunchRemote(hostIP, port); err != nil {
				j(w, 200, map[string]any{"error": "O jogo não abriu: " + err.Error()})
				return
			}
			p.follow()
			j(w, 200, map[string]any{"msg": "Conectando ao host " + hostIP + ", abrindo o jogo."})
		case "source":
			which, _ := body["source"].(string)
			folder, _ := body["folder"].(string)
			pick, _ := body["pick"].(bool)
			if which != setup.SourceSteam && which != setup.SourceExternal {
				j(w, 400, map[string]any{"error": "unknown source"})
				return
			}
			msg, err := p.setSource(which == setup.SourceExternal, pick, folder)
			if err != nil {
				j(w, 200, map[string]any{"error": err.Error()})
				return
			}
			j(w, 200, map[string]any{"msg": msg})
		case "maxon", "maxoff":
			do := p.maxOn
			if act == "maxoff" {
				do = p.maxOff
			}
			msg, err := do()
			if err != nil {
				j(w, 200, map[string]any{"error": err.Error() + "."})
				return
			}
			j(w, 200, map[string]any{"msg": msg})
		case "setup":
			block, chosen := body["block"].(bool)
			if !chosen {
				j(w, 400, map[string]any{"error": "choose whether to block achievements"})
				return
			}
			msg, err := p.install(block)
			if err != nil {
				if msg != "" {
					msg += "; "
				}
				j(w, 200, map[string]any{"error": msg + err.Error()})
				return
			}
			j(w, 200, map[string]any{"msg": msg})
		case "uninstall":
			msg, err := p.uninstall()
			if err != nil {
				if msg != "" {
					msg += "; "
				}
				j(w, 200, map[string]any{"error": msg + err.Error()})
				return
			}
			j(w, 200, map[string]any{"msg": msg})
		default:
			j(w, 404, map[string]any{"error": "not found"})
		}
	})
	p.over = overlay.Start(overlay.Source{State: p.overlayState, Logo: logo,
		Do: func(action string, m overlay.Match) string { return p.overlayDo(port, action, m) }})
	os.MkdirAll(p.r().Logs(), 0o755)
	if f, err := os.Create(p.r().Logs("falha.log")); err == nil { // the window closes with a crash; its text stays here
		debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close()
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	fmt.Printf("RE:Nascido em %s (fechar esta janela fecha o painel e o servidor)\n", url)
	if openBrowser {
		go func() {
			time.Sleep(500 * time.Millisecond)
			OpenURL(url)
		}()
	}
	if p.AutoPlay {
		go func() {
			p.proc.Lock()
			defer p.proc.Unlock()
			fmt.Println(p.play(p.load()))
		}()
	}
	hosts := map[string]bool{fmt.Sprintf("127.0.0.1:%d", port): true, fmt.Sprintf("localhost:%d", port): true}
	return http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", port), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hosts[r.Host] { // a web page that points its own name at this PC
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY") // no other site may show the panel inside its page to steal a click
		mux.ServeHTTP(w, r)
	}))
}

// Running reports that a panel already answers on this port.
func Running(port int) bool {
	c := http.Client{Timeout: 3 * time.Second}
	r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/status", port))
	if err != nil {
		return false
	}
	defer r.Body.Close()
	var st struct {
		Settings *Settings `json:"settings"`
	}
	return json.NewDecoder(r.Body).Decode(&st) == nil && st.Settings != nil
}

// OpenURL opens u in the default browser.
func OpenURL(u string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	case "darwin":
		exec.Command("open", u).Start()
	default:
		exec.Command("xdg-open", u).Start()
	}
}

var _ = reflect.DeepEqual
