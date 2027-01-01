// Package panel is everything the launcher (internal/launcher) can do: start/stop the server, choose the
// mode, bots, names, characters and bot behaviour. Settings live in panel_settings.json; on save they are
// written to players.json and bot_script.json (template + bot behaviour).
package panel

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"renascido/internal/paths"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"renascido/internal/bots"
	"renascido/internal/door"
	"renascido/internal/httpapi"
	"renascido/internal/hub/hubhttp"
	"renascido/internal/keeper"
	"renascido/internal/logx"
	"renascido/internal/navmake"
	"renascido/internal/overlay"
	"renascido/internal/server"
	"renascido/internal/setup"
	"renascido/internal/tracker"
	"renascido/internal/update"
)

//go:embed logo.png
var Logo []byte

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

// friendBots: how many bots may play along with friends: as many as fit, whatever number was picked for the matches
// against bots, so that the match is always full. They only play in the public match, never in a private room.
func friendBots(s Settings) int {
	if !s.FriendBots || s.Mode == "joiner" {
		return 0
	}
	return maxBots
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
	OwnLevel   bool           `json:"own_level,omitempty"` // the difficulty was chosen as "custom"
	OwnBot     map[string]any `json:"own_bot,omitempty"`   // the custom one, kept while another is in use
	Friends    []Friend       `json:"friends,omitempty"`   // of versions before the roster, which takes them over
	Network    string         `json:"network,omitempty"`   // where the server opens (door.Network.ID); "" = the VPN that is on
	Prepared   bool           `json:"prepared"`            // the first page was answered
	FriendBots bool           `json:"friend_bots"`         // bots also join the match while it is open to friends
	Rev        int            `json:"rev"`                 // of these settings, to change a default once (see load)
	// The overlay over the game (internal/overlay): its key, or "off", and whether it also shows short notices.
	OverlayKey   string `json:"overlay_key"`
	OverlayQuiet bool   `json:"overlay_quiet"`
	OverlayPad   string `json:"overlay_pad"`          // one of overlay.Chords, or "off"
	WonQuiet     bool   `json:"won_quiet,omitempty"`  // no notice over the game for an achievement
	SkipIntro    bool   `json:"skip_intro,omitempty"` // the overlay skips the logos the game opens with
	NoPass       bool   `json:"no_pass,omitempty"`    // leave the Premium Pass locked
	NoPacks      bool   `json:"no_packs,omitempty"`   // leave the packs that were sold separately locked
	// Where the game comes from (setup.Source): "steam", "external" or "" = as in the installer; GameExe is the
	// program found in the chosen folder, kept when the player goes back to Steam.
	Source  string `json:"source,omitempty"`
	GameExe string `json:"game_exe,omitempty"`
	// SoundCut is how much quieter than full the sounds of the launcher are: 0 = full, 100 = off.
	SoundCut int `json:"sound_cut,omitempty"`
	// Together is what goes with playing with friends (see friends_settings.go).
	Together FriendSettings `json:"together"`
	Lang     string         `json:"lang,omitempty"` // of the launcher: "pt", "en", "es" or "" = the one Windows is in
}

// settingsRev 1: bots fill the match with friends. Until then it was off, and that was saved without anyone choosing it.
// settingsRev 2: off again, for everyone. A match with bots and someone from another PC stops at 96% of the loading,
// and revision 1 had turned it on without anyone choosing it. Whoever wants the bots while alone turns it on.
const settingsRev = 2

func defaults() Settings {
	return Settings{Rev: settingsRev, Mode: "host", Bots: maxBots, FriendBots: false, People: 1, Port: 5080, TU: httpapi.DefaultTU, OverlayKey: overlay.DefaultKey, OverlayPad: overlay.DefaultChord, Together: friendDefaults(), PlayerName: "Player", BotNames: []string{"Bot 1", "Bot 2", "Bot 3", "Bot 4", "Bot 5"},
		BotChars: []string{"Random", "Random", "Random", "Random", "Random"},
		Bot: map[string]any{"shoot": true, "fire_rate": 8.2, "burst": []any{5.0, 10.0}, "burst_pause": []any{0.42, 1.1},
			"miss_chance": 0.07, "spread": 0.24, "shoot_range": 29.0, "reaction": []any{0.33, 0.73}, "speed": 3.9,
			"near": 7.0, "far": 14.0, "roll_chance": 0.65, "dodge_cooldown": 1.5, "aim_cone_deg": 12.0, "creature": true,
			"move_shoot": true, "aim_speed": 1.8, "infinite_ammo": false,
			"aim_track": 25.0, "lead": 0.23, "memory": 3.4, "skill_chance": 0.75, "reload_threshold": 12.0, "ai_level": 2.0}}
}

// Panel serves the UI and runs the server.
type Panel struct {
	scripts func() // ends keeper.WatchScripts
	Root    string
	Exe     string // this program
	// KeepIn: where setup keeps a copy of the program for the shortcuts ("" = the shortcuts use Exe).
	KeepIn string
	// AutoPlay: start the server and the game as soon as the panel is up (the desktop shortcut).
	AutoPlay bool
	// Front brings the launcher's window forward (nil = there is no window).
	Front func() bool
	// Page turns the launcher to a page before it comes forward: "host", "join", "code", "won" or "place " with the ID of a
	// Place (nil = it stays where it is). It is called from another goroutine.
	Page func(page string)
	// Quit closes the launcher (nil = there is no window).
	Quit func()
	// Lang is the language to speak, given the saved one ("" = the one of Windows), and Say puts in it what is written
	// here in Portuguese (nil = Portuguese only).
	Lang     func(saved string) string
	Say      func(lang, text string) string
	mu       sync.Mutex
	proc     sync.Mutex     // one start/stop at a time
	names    sync.Mutex     // players.json
	settings sync.RWMutex   // panel_settings.json
	files    sync.Mutex     // game save, achievement lists and kept copies
	srv      *server.Server // nil = off; it runs inside this program
	logf     *os.File
	since    time.Time
	online   string      // this PC's address on the network the server is open to ("" = this PC only)
	friends  friendsDoor // who is in and who wants to be
	roster   roster      // who may come in without asking
	guest    guest       // this player on someone else's server
	party    party       // the server of friends, on either side
	shelf    shelf       // the list of public servers
	wonSeen  wonCache    // for the overlay
	removed  bool
	finding  bool            // looking for the game, the first time
	newer    *update.Release // nil = this is the newest version, as far as we know
	self     door.Key        // see key
	keyOnce  sync.Once
	launched time.Time        // when the game was asked to open, until it is open for good
	up       time.Time        // when it was first seen open since then
	upLast   time.Time        // and last
	src      setup.Source     // where the game comes from; see useSource
	over     *overlay.Overlay // nil until Serve
}

func (p *Panel) path(n string) string { return filepath.Join(p.Root, n) }

func (p *Panel) r() paths.Root { return paths.Root(p.Root) }

func (p *Panel) load() Settings {
	p.settings.RLock()
	defer p.settings.RUnlock()
	s := defaults()
	if b, err := os.ReadFile(p.r().PanelSettings()); err == nil {
		saved := Settings{TU: s.TU, People: 1, OverlayKey: s.OverlayKey, OverlayPad: s.OverlayPad, Together: s.Together} // settings saved before the setting existed get the default
		if json.Unmarshal(b, &saved) == nil {
			migrateBotSettings(saved.Bot, saved.OwnLevel)
			bot := s.Bot
			for k, v := range saved.Bot {
				bot[k] = v
			}
			s = saved
			s.Bot, s.Together = bot, s.Together.clean()
			fillTunes(s.OwnBot)
			if s.Rev < 2 {
				s.FriendBots = false
			}
			s.Rev = settingsRev
			if s.Port == 0 {
				s.Port = 5080
			}
			if !overlay.ValidKey(s.OverlayKey) {
				s.OverlayKey = overlay.DefaultKey
			}
			if !overlay.ValidChord(s.OverlayPad) {
				s.OverlayPad = overlay.DefaultChord
			}
			for len(s.BotNames) < maxBots {
				s.BotNames = append(s.BotNames, fmt.Sprintf("Bot %d", len(s.BotNames)+1))
			}
			for len(s.BotChars) < maxBots {
				s.BotChars = append(s.BotChars, "Random")
			}
		}
	}
	fillTunes(s.Bot)
	return s
}

func num(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

func clampf(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }

func (p *Panel) clean(in map[string]any) Settings {
	s := p.load()
	var own map[string]any // the player's own difficulty, if that is the one in use
	if s.level() == overlay.OwnLevel {
		own = maps.Clone(s.Bot)
		for _, k := range []string{"shoot", "move_shoot", "creature", "infinite_ammo"} { // switches of their own
			delete(own, k)
		}
	}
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
		s.Stage = knownStage(int(v))
	}
	if tu, ok := in["tu"].(string); ok && httpapi.ValidTU(tu) {
		s.TU = tu
	}
	if k, ok := in["overlay_key"].(string); ok && overlay.ValidKey(k) {
		s.OverlayKey = k
	}
	if c, ok := in["overlay_pad"].(string); ok && overlay.ValidChord(c) {
		s.OverlayPad = c
	}
	if v, ok := num(in["sound_cut"]); ok {
		s.SoundCut = int(clampf(v, 0, 100))
	}
	if v, ok := in["won_quiet"].(bool); ok {
		s.WonQuiet = v
	}
	if v, ok := in["skip_intro"].(bool); ok {
		s.SkipIntro = v
	}
	if v, ok := in["no_pass"].(bool); ok {
		s.NoPass = v
	}
	if v, ok := in["no_packs"].(bool); ok {
		s.NoPacks = v
	}
	if v, ok := in["friend_bots"].(bool); ok {
		s.FriendBots = v
	}
	if v, ok := in["own_level"].(bool); ok {
		s.OwnLevel = v
	}
	if l, ok := in["lang"].(string); ok && (l == "pt" || l == "en" || l == "es") {
		s.Lang = l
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
	if v, ok := in["network"].(string); ok {
		s.Network = trunc(v, 200)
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
	setf("aim_track", 1, 60)
	setf("lead", 0, 1)
	setf("memory", 0, 10)
	setf("skill_chance", 0, 1)
	setf("reload_threshold", 0, 50)
	for _, t := range tunes {
		setf(t.key, t.lo, t.hi)
	}
	if v, ok := num(nb["ai_level"]); ok {
		s.Bot["ai_level"] = float64(int(clampf(v, 0, 3) + 0.5))
	}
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
	if own != nil && s.level() != overlay.OwnLevel {
		s.OwnBot = own
		if slices.ContainsFunc(presets, func(q preset) bool { return q.untouched(own) }) {
			s.OwnBot = nil // only passed over in the F8 panel: nobody has made one yet
		}
	}
	return s
}

func knownStage(n int) int {
	if _, known := bots.Stages[n]; known {
		return n
	}
	return 0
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

// writeAtomic replaces a small text file in one step, so a reader never sees half of it.
func writeAtomic(path string, b []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".novo-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	fail := func(err error) error {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if _, err = f.Write(b); err != nil {
		return fail(err)
	}
	if err = f.Chmod(perm); err != nil {
		return fail(err)
	}
	if err = f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// migrateBotSettings fills the bot tuning fields added after older releases and upgrades saved presets to the
// current values. Custom settings keep their numbers (only gaining a sensible AI level). The preset tables mirror
// internal/launcher/host.go; easy/medium/hard from the first release and from RC4 are recognized separately.
func migrateBotSettings(bot map[string]any, own bool) {
	if bot == nil {
		return
	}
	num := func(v any) (float64, bool) { f, ok := v.(float64); return f, ok }

	old12 := []preset{
		{.55, .9, 4, 4, 1.5, .9, .3, 28, 3.9, 1.8, 7, 14, 0, 0, 0, 0, 0},
		{.3, .5, 6, 7, .8, .5, .5, 28, 3.9, 1.8, 7, 14, 0, 0, 0, 0, 0},
		{.05, .25, 8, 10, .4, .3, .7, 28, 3.9, 1.8, 7, 14, 0, 0, 0, 0, 0},
	}
	oldFresh := [][4]float64{{8, .08, 1.2, .25}, {14, .16, 2, .5}, {24, .22, 3, .85}}
	// RC4 stored presets (panel-clean values; burst_pause high and reaction high are derived from the first value).
	oldRC4 := []preset{
		{.55, .9, 4, 4, 1.5, .9, .3, 28, 3.9, 1.8, 7, 14, 8, .08, 1.2, .25, 0},
		{.3, .5, 6, 7, .8, .5, .5, 28, 3.9, 1.8, 7, 14, 14, .16, 2, .5, 1},
		{.05, .25, 8, 10, .4, .3, .7, 28, 3.9, 1.8, 7, 14, 24, .22, 3, .85, 2},
	}
	// RC7 easy, medium and hard, which players found too hard.
	oldRC7 := []preset{
		{.55, .85, 4.5, 5, 1.3, .85, .30, 28, 3.9, 1.8, 7, 14, 8, .08, 1.2, .25, 0},
		{.25, .42, 6.5, 9, .65, .50, .55, 28, 3.9, 1.8, 7, 14, 18, .18, 2.5, .65, 1},
		{.05, .22, 8.5, 11, .38, .28, .82, 30, 3.9, 1.8, 7, 14, 28, .25, 4.0, .95, 2},
	}
	matches := func(p preset, checkAim bool) bool { return p.matches(bot, checkAim) }
	setPreset := func(p preset) { p.set(bot) }
	base := true
	for _, k := range []string{"miss_chance", "spread", "fire_rate", "burst", "burst_pause", "reaction", "roll_chance"} {
		if _, ok := bot[k]; !ok {
			base = false
			break
		}
	}
	if !base {
		return
	}
	// First migration (pre-RC4 saved settings, without the four fields): add them from the matching old level.
	if _, ok := bot["aim_track"]; !ok {
		match := -1
		for i, p := range old12 {
			if matches(p, false) {
				match = i
				break
			}
		}
		vals := [4]float64{14, .2, 2, .55}
		if match >= 0 {
			vals = oldFresh[match]
		}
		for i, k := range []string{"aim_track", "lead", "memory", "skill_chance"} {
			bot[k] = vals[i]
		}
	}
	// The development RC5 preview had a Nightmare preset that maxed every raw stat; upgrade exact matches to
	// the current tactical Nightmare (keeps custom tweaks untouched).
	oldPreviewNightmare := preset{.02, .15, 9.5, 12, .22, .20, .92, 38, 3.9, 1.8, 7, 14, 36, .30, 5.0, 1.0, 3}
	if matches(oldPreviewNightmare, true) {
		setPreset(presets[3])
		return
	}
	// RC7 saved preset -> the easier one of the same level, unless the player keeps those numbers as their own.
	for i, p := range oldRC7 {
		level, has := num(bot["ai_level"])
		if (!has || level == float64(i)) && matches(p, true) {
			if !own {
				setPreset(presets[i])
			} else {
				bot["ai_level"] = float64(i)
			}
			return
		}
	}
	if _, ok := bot["ai_level"]; ok {
		return
	}
	// RC4 saved preset -> current preset (all fields upgraded, including the new AI level).
	for i, p := range oldRC4 {
		if matches(p, true) {
			setPreset(presets[i])
			return
		}
	}
	// Already current values without ai_level (e.g. a fresh template): keep the numbers and set the level.
	for i, p := range presets {
		if matches(p, true) {
			bot["ai_level"] = float64(i)
			return
		}
	}
	// Custom tuning from RC4: keep every number, give it the hard-level AI mechanics baseline.
	bot["ai_level"] = 2.0
}

func (p *Panel) apply(s Settings) error {
	p.settings.Lock()
	defer p.settings.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	b, _ := json.MarshalIndent(s, "", " ")
	if err := writeAtomic(p.r().PanelSettings(), b, 0o644); err != nil {
		return err
	}
	p.writePlayers(s)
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
		syn["own_level"] = s.level() == overlay.OwnLevel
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
	// The server may be reading the old one at this very moment, and Windows does not replace a file that is open.
	for try := 0; ; try++ {
		if err = os.Rename(tmp, p.r().BotScript()); err == nil || try == 20 {
			return err
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// writePlayers gives the server the names it shows in the game.
func (p *Panel) writePlayers(s Settings) {
	p.names.Lock()
	defer p.names.Unlock()
	pl := map[string]string{"127.0.0.1": s.PlayerName}
	for _, f := range p.roster.friends() {
		if f.IP != "" {
			pl[f.IP] = f.Name
		}
	}
	if h := p.hosting(); h != nil {
		maps.Copy(pl, h.named())
	}
	for i, n := range s.BotNames {
		pl[fmt.Sprintf("bot-%d", i+1)] = n
	}
	b, _ := json.MarshalIndent(pl, "", "  ")
	if tmp := p.r().Players() + ".tmp"; os.WriteFile(tmp, b, 0o644) == nil { // the server may be reading it
		os.Rename(tmp, p.r().Players())
	}
}

// ---- process supervision

func portFree(port int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	l.Close()
	u, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: gamePort})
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
	if online != "" { // the public match waits for the people; bots, if wanted, take the seats left in it, never in a private room
		s.Mode, s.Bots, s.People = "host", 0, 2
	}
	if err := p.maps(); err != nil && (s.Bots > 0 || withFriends > 0) { // bots cannot walk without them
		logf.Close()
		return "não ligou: " + strings.TrimSuffix(err.Error(), ".")
	}
	opt := server.Options{Root: p.Root, Ports: []int{s.Port}, Bots: s.Bots, Players: matchSize(s), FillWait: 15, TU: s.TU, Listen: online}
	if !httpapi.ValidTU(opt.TU) {
		opt.TU = httpapi.DefaultTU
	}
	if online != "" {
		opt.Bots, opt.Allow = withFriends, p.isIn
	}
	doorIP, h := online, p.hosting()
	if h != nil {
		doorIP, opt.Listen, opt.Also = h.network, h.network, inside
		opt.Hub, opt.HubPath, opt.Ended = h.web, hubhttp.Path, h.ended
		opt.Allow = func(ip net.IP) bool { return h.hub.Inside(ip.String()) }
	}
	logx.SetOutput(logf)
	srv, err := server.Start(opt)
	if err != nil {
		logx.SetOutput(io.Discard)
		logf.Close()
		return "não ligou, veja o registro técnico em Opções, Sistema, Avançado"
	}
	p.mu.Lock()
	p.srv, p.logf, p.since = srv, logf, time.Now()
	in := len(p.friends.in)
	p.mu.Unlock()
	if online != "" {
		srv.Guests(in)
		if doorIP != "" {
			if err := p.openDoor(doorIP); err != nil {
				p.stop()
				return fmt.Sprintf("não ligou: a porta %d está em uso por outro programa", door.Port)
			}
		}
	}
	return started
}

// maps makes the grids the bots walk on, out of the player's game, if they are not here yet.
func (p *Panel) maps() error {
	dir := p.r().Nav()
	if navmake.Ready(dir) {
		return nil
	}
	game, err := p.source().Dir()
	if err != nil {
		return err
	}
	return navmake.Make(filepath.Join(game, "re_chunk_000.pak"), dir)
}

// liveBots tells the server that is open to friends whether bots fill the matches, without restarting it.
func (p *Panel) liveBots(s Settings) {
	if p.onlineIP() == "" {
		return
	}
	p.mu.Lock()
	srv := p.srv
	p.mu.Unlock()
	if srv != nil {
		srv.Bots(friendBots(s))
	}
}

// liveMatch gives a running server what the next match is to be like (see NextMatch). Length, map and how the bots play
// are read from bot_script.json when a match begins, and need nothing here.
func (p *Panel) liveMatch(s Settings) error {
	p.mu.Lock()
	srv := p.srv
	p.mu.Unlock()
	if srv == nil {
		return nil
	}
	var used Settings
	b, err := os.ReadFile(p.r().Logs("panel_started.json"))
	if err != nil || json.Unmarshal(b, &used) != nil || used.Mode != s.Mode {
		return errNotLive
	}
	online := p.onlineIP() != ""
	if !navmake.Ready(p.r().Nav()) && (online && friendBots(s) > 0 || !online && s.Bots > used.Bots) {
		return errNotLive // the bots walk on maps the server reads when it starts
	}
	if online {
		srv.Bots(friendBots(s))
	} else {
		srv.Bots(s.Bots)
		srv.Players(matchSize(s))
	}
	used.MatchMin, used.Stage, used.Bots, used.People, used.FriendBots = s.MatchMin, s.Stage, s.Bots, s.People, s.FriendBots
	b, _ = json.Marshal(used)
	return os.WriteFile(p.r().Logs("panel_started.json"), b, 0o644)
}

var errNotLive = errors.New("As escolhas foram salvas, mas só valem depois de reiniciar o servidor")

func (p *Panel) stop() string {
	p.closeDoor()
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

// UseSavedSource puts the saved game source in use without preparing the panel (for remove from Windows).
func (p *Panel) UseSavedSource() { p.useSource(p.load()) }

// useSource puts the saved choice in use.
func (p *Panel) useSource(s Settings) {
	src := setup.Choose(s.Source, s.GameExe)
	tracker.SetGameExe(src.ExeName())
	overlay.SetGameExe(src.ExeName())
	p.mu.Lock()
	p.src = src
	p.mu.Unlock()
}

const pickTitle = "Escolha a pasta do Resident Evil Re:Verse. É a que tem o arquivo re_chunk_000.pak."

// Language is the one the player reads.
func (p *Panel) Language() string {
	if p.Lang == nil {
		return "pt"
	}
	return p.Lang(p.load().Lang)
}

func (p *Panel) say(text string) string {
	if p.Say == nil {
		return text
	}
	return p.Say(p.Language(), text)
}

// findGame fills in where the game is on a PC where Steam does not have it. It is only a suggestion on the first page,
// and a choice the player makes meanwhile wins.
func (p *Panel) findGame() {
	exe := setup.FindExternal(setup.Places(), 30*time.Second)
	p.proc.Lock()
	defer p.proc.Unlock()
	if s := p.load(); !s.Prepared && s.Source == "" && (exe != "" || !setup.SteamHere()) {
		if s.Source = setup.SourceExternal; exe != "" {
			s.GameExe = exe
		}
		p.put(s)
		p.useSource(s)
	}
	p.mu.Lock()
	p.finding = false
	p.mu.Unlock()
}

// setSource changes where the game comes from. Only this action does: the folder is checked here and the program is
// found by us, so no path to run is ever taken as it is. External with no folder uses the one chosen
// before, or asks for it; pick always asks.
func (p *Panel) setSource(external, pick bool, folder string) (string, error) {
	if playing() {
		return "", errors.New("Feche o jogo antes de trocar a origem.")
	}
	s := p.load()
	if !external {
		s.Source = setup.SourceSteam
	} else {
		if known := p.source().Exe; s.GameExe == "" {
			s.GameExe = known // chosen in the installer
		}
		_, err := (setup.Source{External: true, Exe: s.GameExe}).Dir()
		if err != nil && !pick && folder == "" {
			// Only the choice changes: the folder is asked for by its own button, never by surprise.
			s.Source, s.GameExe = setup.SourceExternal, ""
			if err := p.put(s); err != nil {
				return "", err
			}
			p.useSource(s)
			return "Agora escolha a pasta do jogo.", nil
		}
		if pick || folder != "" || err != nil {
			if folder == "" {
				if folder, err = setup.PickFolder(p.say(pickTitle)); err != nil {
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
	if err := p.put(s); err != nil {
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
		p.leave()
		p.setOnline("")
		if err := p.put(s); err != nil {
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

// ready leaves everything in place for the game to open, on this server or on a friend's: the points, the list of
// achievements, and our file inside the game's folder. The game opens the same without them, so what went wrong is only
// told.
func (p *Panel) ready() string {
	note := p.refill()
	p.describe()
	game, err := p.source().Dir()
	s := p.load()
	packs := setup.Packs{Pass: !s.NoPass, Skins: !s.NoPacks}
	if err == nil {
		err = refresh(game, packs)
	}
	if err != nil && packs != (setup.Packs{}) {
		note += " O Passe Premium e os pacotes não foram liberados agora: " + strings.TrimSuffix(err.Error(), ".") + "."
	}
	return note
}

var refresh = setup.Refresh // replaced by the tests

// launch opens the game unless it is open, and ends a "server is up" message with what happened.
func (p *Panel) launch(port int) string {
	if playing() {
		overlay.ShowGame()
		return ", e o jogo já está aberto."
	}
	note := p.ready()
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
	f, err := os.Open(p.r().Logs("server_stdout.log"))
	if err != nil {
		return []string{}
	}
	defer f.Close()
	const tail = 400000
	st, err := f.Stat()
	if err != nil {
		return []string{}
	}
	at := int64(0)
	if st.Size() > tail {
		at = st.Size() - tail
	}
	b := make([]byte, st.Size()-at)
	if _, err := f.ReadAt(b, at); err != nil {
		return []string{}
	}
	if at > 0 { // start on a whole line
		if i := strings.IndexByte(string(b), '\n'); i >= 0 {
			b = b[i+1:]
		}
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
	game := playing()
	s.Friends = p.roster.friends()
	asking := []map[string]any{}
	p.mu.Lock()
	finding := p.finding
	p.mu.Unlock()
	for _, a := range p.requests() {
		asking = append(asking, map[string]any{"id": a.ID, "name": p.roster.shown(a.ID, a.Name)})
	}
	st := map[string]any{"online": up && p.onlineIP() != "", "server": up, "networks": p.networks(), "requests": asking, "hosts": p.hosts(), "joined": p.joined(),
		"prepared": s.Prepared, "finding": finding, "version": update.Shown(update.Version), "update": p.newerVersion(), "game": game, "settings": s, "events": p.events(14),
		"known_chars": p.knownChars(), "in_match": false, "players_seen": 0, "tracker": false, "setup": setup.Check(p.source()), "maxed": p.maxed(), "root": p.Root,
		"patch_types": httpapi.PatchTypes, "default_tu": httpapi.DefaultTU, "room": p.room().Code, "launching": p.launching(game, time.Now()),
		"overlay_problem": p.overlayProblem()}
	if up {
		if p.onlineIP() != "" {
			st["guests"] = p.guests()
		}
		p.mu.Lock()
		since := p.since
		p.mu.Unlock()
		st["since"] = float64(since.Unix())
		var used Settings
		if b, err := os.ReadFile(p.r().Logs("panel_started.json")); err == nil && json.Unmarshal(b, &used) == nil {
			if p.onlineIP() != "" {
				used.FriendBots = s.FriendBots // changed with the server open (liveBots)
			}
			st["restart_needed"] = needsRestart(used, s)
		}
	}
	if game && p.inMatch() {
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

// Do runs one action of the launcher and tells what happened: "msg" or "error" to show, or what was asked for.
func (p *Panel) Do(act string, body map[string]any) map[string]any {
	switch act {
	case "status":
		if on, _ := body["looking"].(bool); on { // the page that shows who hosts is open
			p.guest.mu.Lock()
			p.guest.looking = time.Now()
			p.guest.mu.Unlock()
		}
		return p.status()
	case "firewall":
		return map[string]any{"rules": firewallRules(), "wide": wideRules(p.Exe)}
	case "start", "stop", "restart", "play", "online", "clearfw", "shortcuts", "check", "maxon", "maxoff", "achievements", "achieve", "source", "prepare", "visual", "knock", "update", "remove":
		if !p.proc.TryLock() {
			return map[string]any{"error": "Outra ação ainda está em andamento. Tente de novo em instantes."}
		}
		defer p.proc.Unlock()
	}
	if b, err := json.Marshal(body); err == nil { // numbers and lists as the checks below expect them
		body = nil
		json.Unmarshal(b, &body)
	}
	if act == "save" { // one change at a time, see edit
		p.party.editing.Lock()
		s := p.load()
		if len(body) > 0 {
			s = p.clean(body)
		}
		err := p.apply(s)
		p.party.editing.Unlock()
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		p.liveBots(s)
		p.present(s)
		return map[string]any{"msg": "Salvo."}
	}
	s := p.load()
	switch act {
	case "start", "online", "restart", "play", "prepare": // the ones that come with the settings
		if len(body) > 0 {
			s = p.clean(body)
		}
	}
	switch act {
	case "start":
		if p.hosting() != nil {
			return map[string]any{"msg": "Servidor já estava ligado."}
		}
		p.leave()
		p.setOnline("")
		p.put(s)
		return map[string]any{"msg": "Servidor " + p.start(s) + "."}
	case "stop":
		p.endHosting()
		p.setOnline("")
		return map[string]any{"msg": "Servidor " + p.stop() + "."}
	case "online":
		if err := p.openOnline(s); err != nil {
			return map[string]any{"error": err.Error() + "."}
		}
		msg := "Aberto para a sua rede."
		if game, _ := body["play"].(bool); game {
			msg = "Servidor aberto para a sua rede" + p.launch(s.Port)
		}
		return map[string]any{"msg": msg}
	case "prepare":
		look, _ := body["visual"].(bool)
		may, _ := body["closesteam"].(bool)
		return answer(p.prepare(s, look, may))
	case "visual":
		on, _ := body["on"].(bool)
		game, err := p.source().Dir()
		if err == nil {
			err = p.visual(game, on)
		}
		return answer(map[string]any{"msg": "Pronto."}, err)
	case "reply":
		id, _ := body["id"].(string)
		yes, _ := body["yes"].(bool)
		return answer(map[string]any{}, p.reply(id, yes))
	case "forget":
		id, _ := body["id"].(string)
		name, _ := body["name"].(string)
		return answer(map[string]any{"msg": "Pronto."}, p.forget(id, name))
	case "kick":
		id, _ := body["id"].(string)
		return answer(map[string]any{"msg": "Pronto."}, p.kick(id))
	case "friend":
		id, _ := body["id"].(string)
		name, _ := body["name"].(string)
		var nick, access *string
		if v, ok := body["nick"].(string); ok {
			nick = &v
		}
		if v, ok := body["access"].(string); ok {
			access = &v
		}
		return answer(map[string]any{}, p.setFriend(id, name, nick, access))
	case "knock":
		id, _ := body["id"].(string)
		addr, _ := body["address"].(string)
		return answer(map[string]any{}, p.knock(id, addr))
	case "rejoin":
		p.playThere()
		return map[string]any{}
	case "leave":
		p.leave()
		return map[string]any{}
	case "checkupdate":
		return answer(map[string]any{}, p.lookForUpdate())
	case "update":
		return answer(map[string]any{}, p.update())
	case "remove":
		return answer(map[string]any{}, p.remove())
	case "check":
		return map[string]any{"results": p.check()}
	case "overlay":
		if !p.over.Show() {
			return map[string]any{"error": "O Windows não deixou abrir o painel do jogo."}
		}
		return map[string]any{"msg": "Aberto no canto da tela. Esc fecha."}
	case "wonshow":
		if !p.showWonSample() {
			return map[string]any{"error": "O Windows não deixou abrir o painel do jogo."}
		}
		return map[string]any{"msg": ""}
	case "clearfw":
		if p.onlineIP() != "" {
			return map[string]any{"error": "Feche o servidor para os amigos primeiro."}
		} else if clearFirewall(p.Exe) != nil {
			return map[string]any{"error": "O Windows não recebeu a sua permissão, então as regras continuam lá."}
		} else {
			return map[string]any{"msg": "Regras removidas."}
		}
	case "restart":
		p.put(s)
		if p.hosting() != nil { // nobody loses their match, nor their place
			return answer(map[string]any{"msg": "Vale a partir da próxima partida."}, p.liveMatch(s))
		}
		p.stop()
		time.Sleep(500 * time.Millisecond)
		return map[string]any{"msg": strings.Replace("Servidor "+p.start(s)+".", "Servidor "+started, "Servidor reiniciado", 1)}
	case "play":
		return map[string]any{"msg": p.play(s)}
	case "source":
		which, _ := body["source"].(string)
		folder, _ := body["folder"].(string)
		pick, _ := body["pick"].(bool)
		if which != setup.SourceSteam && which != setup.SourceExternal {
			return map[string]any{"error": "unknown source"}
		}
		msg, err := p.setSource(which == setup.SourceExternal, pick, folder)
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		return map[string]any{"msg": msg}
	case "maxon", "maxoff":
		do := p.maxOn
		if act == "maxoff" {
			do = p.maxOff
		}
		msg, err := do()
		if err != nil {
			return map[string]any{"error": err.Error() + "."}
		}
		return map[string]any{"msg": msg}
	case "achievements":
		list, err := p.achievements(nil)
		return answer(map[string]any{"list": list}, err)
	case "achieve":
		want := map[string]bool{}
		asked, _ := body["want"].(map[string]any)
		for id, on := range asked {
			want[id], _ = on.(bool)
		}
		list, err := p.achievements(want)
		return answer(map[string]any{"list": list}, err)
	case "shortcuts":
		on, _ := body["on"].(bool)
		var err error
		if on {
			err = setup.CreateShortcuts(p.Exe, p.KeepIn)
		} else {
			err = setup.RemoveShortcuts()
		}
		return answer(map[string]any{"msg": ""}, err)
	}
	return map[string]any{"error": "not found"}
}

// answer is what Do returns for something that may fail.
func answer(ok map[string]any, err error) map[string]any {
	if err != nil {
		return map[string]any{"error": strings.TrimSuffix(err.Error(), ".") + "."}
	}
	return ok
}

// Prepare reads the settings and starts the overlay. It comes before anything else.
func (p *Panel) Prepare() {
	p.setOnline("")
	p.guest.seen = map[string]sighting{}
	s := p.load()
	p.roster.open(p.r().Friends(), s.Friends)
	_, err := os.Stat(p.r().PanelSettings())
	if name := setup.SteamName(); !s.Prepared && s.PlayerName == defaults().PlayerName && name != "" {
		s.PlayerName, err = door.CleanName(name), os.ErrNotExist
	}
	if err != nil || s.Friends != nil {
		s.Friends = nil
		p.put(s)
	}
	p.useSource(s)
	if err := dropLeftover(s.Prepared && !p.source().External, setup.SteamOpen, setup.DropOldOption); err != nil {
		logx.Log("steam", "the old address stays in the launch options: %v", err)
	}
	if !s.Prepared && s.Source == "" && !p.source().External {
		if _, err := setup.GameDir(); err != nil {
			p.finding = true
			go p.findGame()
		}
	}
	go p.look()
	go p.lookForUpdate()
	p.over = overlay.Start(p.overlaySource())
	keeper.Start(tracker.GameExe) // the game keeps the Premium Pass and the packs when it goes back to the title
	p.scripts = keeper.WatchScripts(tracker.GameExe)
	go p.watchWon()
	os.MkdirAll(p.r().Logs(), 0o755)
	if f, err := os.Create(p.r().Logs("falha.log")); err == nil { // the window closes with a crash; its text stays here
		debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close()
	}
	if p.AutoPlay {
		go p.Do("play", nil)
	}
}

// Close leaves an open game as it was, when the program ends.
func (p *Panel) Close() {
	p.endHosting()
	p.LeaveServer()
	p.portsBack()
	if p.scripts != nil {
		p.scripts()
	}
}

// Serve answers a second copy of this program on 127.0.0.1:port (blocks), so that opening it again shows the window
// already open instead of a new one. There is no page here.
func (p *Panel) Serve(port int) error {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	return http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != l.Addr().String() || r.Header.Get("Origin") != "" { // a web page trying to reach this PC
			http.Error(w, "not for web pages", http.StatusForbidden)
			return
		}
		var out map[string]any
		switch r.Method + " " + r.URL.Path {
		case "GET /api/status":
			out = p.status()
		case "POST /api/play":
			out = p.Do("play", nil)
		case "POST /api/front":
			out = map[string]any{"front": p.Front != nil && p.Front()}
		case "POST /api/quit": // a newer copy wants to take this one's place
			busy := playing() || p.onlineIP() != "" || p.away()
			out = map[string]any{"quit": !busy && p.Quit != nil}
			if !busy && p.Quit != nil {
				p.close()
				p.Quit()
			}
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(out)
	}))
}

// RemoteFront asks the copy already running on port to show its window.
func RemoteFront(port int) bool { return remote(port, "front") }

// RemoteQuit asks it to close, which it does unless a match may be going on.
func RemoteQuit(port int) bool { return remote(port, "quit") }

func remote(port int, what string) bool {
	c := http.Client{Timeout: 5 * time.Second}
	resp, err := c.Post(fmt.Sprintf("http://127.0.0.1:%d/api/%s", port, what), "application/json", nil)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var j map[string]bool
	return json.NewDecoder(resp.Body).Decode(&j) == nil && j[what]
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
