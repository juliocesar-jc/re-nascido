// Package launcher is the program's window on Windows: menus drawn with Direct2D in the style of the modern Resident
// Evil games. It only shows and asks; everything it does is an action of internal/panel.
package launcher

import (
	"encoding/json"
	"net"
	"regexp"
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
}

// prefs is the part of panel.Settings the player changes here.
type prefs struct {
	Mode         string   `json:"mode"`
	Bots         int      `json:"bots"`
	FriendBots   bool     `json:"friend_bots"`
	Stage        int      `json:"stage"`
	MatchMin     int      `json:"match_min"`
	TU           string   `json:"tu"`
	PlayerName   string   `json:"player_name"`
	BotNames     []string `json:"bot_names"`
	BotChars     []string `json:"bot_chars"`
	Bot          botPrefs `json:"bot"`
	Friends      []friend `json:"friends"`
	OverlayKey   string   `json:"overlay_key"`
	OverlayQuiet bool     `json:"overlay_quiet"`
	Lang         string   `json:"lang"`
	Port         int      `json:"port"`
	Network      string   `json:"network"` // "" = the VPN that is on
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

// level is one difficulty: how the bots shoot and dodge.
type level struct{ Miss, Spread, Fire, Burst, Pause, React, Roll float64 }

var levels = []level{{.55, .9, 4, 4, 1.5, .9, .3}, {.3, .5, 6, 7, .8, .5, .5}, {.05, .25, 8, 10, .4, .3, .7}}

func (b botPrefs) level() level {
	return level{b.Miss, b.Spread, b.FireRate, b.Burst[1], b.BurstPause[0], b.Reaction[0], b.Roll}
}

func (b *botPrefs) setLevel(l level) {
	b.Miss, b.Spread, b.FireRate, b.Roll = l.Miss, l.Spread, l.Fire, l.Roll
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
