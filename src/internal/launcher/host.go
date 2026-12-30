// Package launcher is the program's window on Windows: menus drawn with Direct2D in the style of the modern Resident
// Evil games. It only shows and asks; everything it does is an action of internal/panel.
package launcher

import (
	"encoding/json"
	"math"
	"net"
	"reflect"
	"regexp"
	"slices"
)

// Host is what the launcher needs from the rest of the program.
type Host struct {
	Do   func(action string, body map[string]any) map[string]any // panel.Panel.Do
	Logo []byte                                                  // PNG
}

type friend struct {
	ID   string `json:"id"`
	IP   string `json:"ip"`
	Name string `json:"name"`
	// What the player chose for them, and when they last met.
	Nick   string `json:"nick"`
	Access string `json:"access"` // "" = comes in without asking, "ask" or "block"
	Seen   int64  `json:"seen"`
}

func (f friend) shown() string {
	if f.Nick != "" {
		return f.Nick
	}
	return f.Name
}

// network is one this PC is on: a VPN, or the one of the house (Kind "lan").
type network struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	IP   string `json:"ip"`
	Kind string `json:"kind"`
}

// request is someone who wants to join and waits for an answer.
type request struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// found is a server seen on the network.
type found struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Room    bool   `json:"room"`
	Players int    `json:"players"`
	Same    bool   `json:"same"`  // of a version that understands ours
	Known   bool   `json:"known"` // already let us in once
}

// joined is the friend's server this player is on, or is waiting for.
type joined struct {
	State   string `json:"state"` // "", "waiting", "refused", "open" or "lost"
	ID      string `json:"id"`
	Name    string `json:"name"`
	Room    string `json:"room"`
	Problem string `json:"problem"` // why the game did not open
}

type botPrefs struct {
	Shoot        bool       `json:"shoot"`
	MoveShoot    bool       `json:"move_shoot"`
	Creature     bool       `json:"creature"`
	InfiniteAmmo bool       `json:"infinite_ammo"`
	Miss         float64    `json:"miss_chance"`
	Spread       float64    `json:"spread"`
	FireRate     float64    `json:"fire_rate"`
	Range        float64    `json:"shoot_range"`
	Speed        float64    `json:"speed"`
	AimSpeed     float64    `json:"aim_speed"`
	Near         float64    `json:"near"`
	Far          float64    `json:"far"`
	Roll         float64    `json:"roll_chance"`
	Reaction     [2]float64 `json:"reaction"`
	Burst        [2]float64 `json:"burst"`
	BurstPause   [2]float64 `json:"burst_pause"`
	AimTrack     float64    `json:"aim_track"`    // how fast the aim follows a moving target (1/s)
	Lead         float64    `json:"lead"`         // seconds of the target's movement aimed ahead
	Memory       float64    `json:"memory"`       // seconds a bot stays alert after losing sight
	SkillChance  float64    `json:"skill_chance"` // how often abilities and skills are used
	AILevel      int        `json:"ai_level"`     // 0 easy, 1 medium, 2 hard, 3 nightmare
	tuned
}

// tuned is what only the custom difficulty has a number for: how a bot does as a person, and as a creature (Bow).
type tuned struct {
	Arms      float64 `json:"arms_chance"`    // chance of a special weapon in a life
	Capsules  float64 `json:"capsule_chance"` // and of a virus capsule
	Items     float64 `json:"item_range"`     // m it goes for an item
	Dodge     float64 `json:"dodge_every"`    // s between two dodges
	ReloadAt  float64 `json:"reload_at"`      // rounds left at which it reloads in a lull
	Evade     float64 `json:"evade_chance"`   // chance of rolling away from a creature in its face
	Hunt      float64 `json:"hunt_people"`    // m closer a person counts than a bot
	Gang      float64 `json:"gang_size"`      // bots on one target
	Grudge    float64 `json:"grudge"`         // rage for each death to somebody
	BowSkill  float64 `json:"bow_skill"`      // how often it uses abilities
	BowThink  float64 `json:"bow_think"`      // s before it uses one that is ready
	BowCombo  float64 `json:"bow_combo"`      // blows in a row
	BowRest   float64 `json:"bow_rest"`       // s of rest after them
	BowSpeed  float64 `json:"bow_speed"`      // part of the creature's speed
	BowReact  float64 `json:"bow_reaction"`   // s to react
	BowMemory float64 `json:"bow_memory"`     // s it goes on after somebody out of sight
}

// tunes are what a custom difficulty begins with, from each of ours. The same as in internal/panel/level.go.
var tunes = []tuned{
	{.30, .10, 22, 1.5, 12, .1, -2, 1, .10, .15, 18, 2, 1.4, 1, 0, 6},
	{.40, .40, 29, 1.5, 12, .4, 2, 2, .18, .45, 5.5, 3, 1.2, 1, 0, 6},
	{.45, .45, 36, 1.5, 12, .6, 5, 2, .30, .75, 1.5, 4, .6, 1, 0, 6},
	{.50, .75, 43, 1.5, 12, .94, 5, 2, .51, 1, .2, 5, 0, 1, 0, 6},
}

// ownNumbers is a custom difficulty, whole.
type ownNumbers struct {
	level
	tuned
}

func (b botPrefs) own() ownNumbers { return ownNumbers{b.level(), b.tuned} }

// ours tells whether these are still the numbers of one of our difficulties.
func (o ownNumbers) ours() bool {
	i := slices.IndexFunc(levels, o.level.near)
	return i >= 0 && alike(o.tuned, tunes[i])
}

func (b *botPrefs) setOwn(o ownNumbers) { b.setLevel(o.level); b.tuned = o.tuned }

// prefs is the part of panel.Settings the player changes here.
type prefs struct {
	Mode         string    `json:"mode"`
	Bots         int       `json:"bots"`
	FriendBots   bool      `json:"friend_bots"`
	Stage        int       `json:"stage"`
	MatchMin     int       `json:"match_min"`
	TU           string    `json:"tu"`
	PlayerName   string    `json:"player_name"`
	BotNames     []string  `json:"bot_names"`
	BotChars     []string  `json:"bot_chars"`
	Bot          botPrefs  `json:"bot"`
	OwnLevel     bool      `json:"own_level"`         // the difficulty is the player's own, even while it is equal to one of ours
	OwnBot       *botPrefs `json:"own_bot,omitempty"` // the player's own, kept while another is in use (only read here)
	Friends      []friend  `json:"friends"`
	OverlayKey   string    `json:"overlay_key"`
	OverlayQuiet bool      `json:"overlay_quiet"`
	OverlayPad   string    `json:"overlay_pad"`
	WonQuiet     bool      `json:"won_quiet"`
	SkipIntro    bool      `json:"skip_intro"`
	NoPass       bool      `json:"no_pass"`
	NoPacks      bool      `json:"no_packs"`
	SoundCut     int       `json:"sound_cut"` // how much quieter than full the sounds are: 0 = full, 100 = off
	Lang         string    `json:"lang"`
	Port         int       `json:"port"`
	Network      string    `json:"network"` // "" = the VPN that is on
}

// noName is what the player is called until they choose.
const noName = "Player"

func (p prefs) named() bool { return p.PlayerName != "" && p.PlayerName != noName }

func (p prefs) body() map[string]any {
	if p.Friends == nil {
		p.Friends = []friend{} // an empty list clears it, a missing one does not
	}
	b, _ := json.Marshal(p)
	var m map[string]any
	json.Unmarshal(b, &m)
	return m
}

type guest struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	State string  `json:"state"`
	Since float64 `json:"since"`
}

// status is panel's status action.
type status struct {
	Server         bool      `json:"server"`
	Online         bool      `json:"online"`
	Game           bool      `json:"game"`
	InMatch        bool      `json:"in_match"`
	Seen           int       `json:"players_seen"`
	Room           string    `json:"room"`
	Launching      string    `json:"launching"`
	RestartNeeded  bool      `json:"restart_needed"`
	Maxed          bool      `json:"maxed"`
	Guests         []guest   `json:"guests"`
	Events         []string  `json:"events"`
	KnownChars     []string  `json:"known_chars"`
	PatchTypes     []string  `json:"patch_types"`
	DefaultTU      string    `json:"default_tu"`
	Root           string    `json:"root"`
	OverlayProblem string    `json:"overlay_problem"`
	Settings       prefs     `json:"settings"`
	Prepared       bool      `json:"prepared"` // the first page was answered
	Finding        bool      `json:"finding"`  // looking for the game on this PC
	Version        string    `json:"version"`
	Update         string    `json:"update"` // a newer version, "" = none
	Networks       []network `json:"networks"`
	Requests       []request `json:"requests"`
	Hosts          []found   `json:"hosts"`
	Joined         joined    `json:"joined"`
	Setup          struct {
		Supported bool   `json:"supported"`
		Game      string `json:"game"`
		GameError string `json:"game_error"`
		Shortcut  bool   `json:"shortcut"`
		External  bool   `json:"external"`
		Exe       string `json:"exe"`
		Visual    bool   `json:"visual"` // our look is in the game
	} `json:"setup"`
}

// decode turns the answer of an action into v.
func decode(answer map[string]any, v any) error {
	b, err := json.Marshal(answer)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// level is one difficulty: how the bots shoot, dodge, use abilities and move. AI is 0 easy, 1 medium, 2 hard and
// 3 nightmare; the bots use it to scale advanced mechanics (skills, rage, personalities, pincers, creature abilities).
type level struct {
	Miss, Spread, Fire, Burst, Pause, React, Roll, Range, Speed, AimSpeed, Near, Far float64
	AimTrack, Lead, Memory, SkillChance                                              float64
	AI                                                                               int
}

var levels = []level{
	{.58, .90, 4.5, 5, 1.5, 1.0, .18, 24, 3.9, 1.8, 7, 14, 8, .07, 1.0, .15, 0},   // easy: a new player wins comfortably
	{.28, .46, 6.2, 8, .80, .65, .40, 27, 3.9, 1.8, 7, 14, 16, .16, 2.2, .45, 1},  // medium: a casual player wins more than not
	{.07, .24, 8.2, 10, .42, .33, .65, 29, 3.9, 1.8, 7, 14, 25, .23, 3.4, .75, 2}, // hard: a challenge, well short of nightmare
	{.03, .16, 9.2, 11, .25, .22, .90, 36, 3.9, 1.8, 7, 14, 34, .29, 4.8, 1.0, 3}, // nightmare: tactics, not a stat wall
}

func (b botPrefs) level() level {
	return level{b.Miss, b.Spread, b.FireRate, b.Burst[1], b.BurstPause[0], b.Reaction[0], b.Roll, b.Range, b.Speed, b.AimSpeed,
		b.Near, b.Far, b.AimTrack, b.Lead, b.Memory, b.SkillChance, b.AILevel}
}

// near compares two difficulties that went through a file.
func (l level) near(o level) bool { return alike(l, o) }

func alike[T any](x, y T) bool {
	a, b := reflect.ValueOf(x), reflect.ValueOf(y)
	for i := range a.NumField() {
		fa, fb := a.Field(i), b.Field(i)
		if fa.Kind() == reflect.Int {
			if fa.Int() != fb.Int() {
				return false
			}
			continue
		}
		if math.Abs(fa.Float()-fb.Float()) > .001 {
			return false
		}
	}
	return true
}

func (b *botPrefs) setLevel(l level) {
	b.Miss, b.Spread, b.FireRate, b.Roll = l.Miss, l.Spread, l.Fire, l.Roll
	b.Range, b.Speed, b.AimSpeed, b.Near, b.Far = l.Range, l.Speed, l.AimSpeed, l.Near, l.Far
	b.AimTrack, b.Lead, b.Memory, b.SkillChance, b.AILevel = l.AimTrack, l.Lead, l.Memory, l.SkillChance, l.AI
	b.Burst, b.BurstPause, b.Reaction = [2]float64{1, l.Burst}, [2]float64{l.Pause, 0}, [2]float64{l.React, l.React + .4}
}

var addressIn = regexp.MustCompile(`(?:^|[^\d.])(\d{1,3}(?:\.\d{1,3}){3})(:\d{1,5})?(?:[^\d]|$)`)

// address finds an IP, with or without a port, inside what was typed or pasted. "" = none.
func address(s string) string {
	m := addressIn.FindStringSubmatch(s)
	if m == nil || net.ParseIP(m[1]) == nil {
		return ""
	}
	return m[1] + m[2]
}

// anyoneHere says whether closing the server would cut someone off: who already left, or only is on the list, does not count.
func anyoneHere(guests []guest) bool {
	for _, g := range guests {
		switch g.State {
		case "menu", "queue", "room", "match", "silent":
			return true
		}
	}
	return false
}
