// Package launcher is the program's window on Windows: menus drawn with Direct2D in the style of the modern Resident
// Evil games. It only shows and asks; everything it does is an action of internal/panel.
package launcher

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Host is what the launcher needs from the rest of the program.
type Host struct {
	Do   func(action string, body map[string]any) map[string]any // panel.Panel.Do
	Logo []byte                                                  // PNG
}

type friend struct {
	IP   string `json:"ip"`
	Name string `json:"name"`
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
}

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
	Name  string  `json:"name"`
	State string  `json:"state"`
	Since float64 `json:"since"`
}

// status is panel's status action.
type status struct {
	Server         bool     `json:"server"`
	Online         bool     `json:"online"`
	Game           bool     `json:"game"`
	InMatch        bool     `json:"in_match"`
	Seen           int      `json:"players_seen"`
	Radmin         string   `json:"radmin_ip"`
	Room           string   `json:"room"`
	Launching      string   `json:"launching"`
	RestartNeeded  bool     `json:"restart_needed"`
	Maxed          bool     `json:"maxed"`
	Guests         []guest  `json:"guests"`
	Events         []string `json:"events"`
	KnownChars     []string `json:"known_chars"`
	PatchTypes     []string `json:"patch_types"`
	DefaultTU      string   `json:"default_tu"`
	Root           string   `json:"root"`
	OverlayProblem string   `json:"overlay_problem"`
	Settings       prefs    `json:"settings"`
	Setup          struct {
		Supported bool   `json:"supported"`
		Game      string `json:"game"`
		GameError string `json:"game_error"`
		Shortcut  bool   `json:"shortcut"`
		External  bool   `json:"external"`
		Exe       string `json:"exe"`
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

var ipIn = regexp.MustCompile(`(?:^|[^\d.])(26(?:\.\d{1,3}){3})(?:[^\d]|$)`)

// radminIP finds a Radmin address inside what was typed or pasted, which may be a whole invite. "" = none.
func radminIP(s string) string {
	m := ipIn.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	for _, n := range strings.Split(m[1], ".") {
		if len(n) == 3 && n > "255" {
			return ""
		}
	}
	return m[1]
}
