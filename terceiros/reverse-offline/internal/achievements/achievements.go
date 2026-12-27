// Package achievements reads and changes the twelve achievements of the game. With the game from Steam they are the
// ones of the player's own Steam profile, and Steam itself is asked (steam_windows.go). With a game from a chosen
// folder nothing leaves this PC: the list is kept where that copy of the game keeps its own, so that what is won in
// a match shows up here too.
package achievements

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"reverse-offline/internal/art"
	"reverse-offline/internal/save"
)

// Count is how many there are. The game calls them "1" to "12".
const Count = 12

// Level10 is the one for reaching level 10 of the battle pass.
const Level10 = "6"

// State is one achievement as it stands.
type State struct {
	ID     string `json:"id"`
	Earned bool   `json:"earned"`
	When   int64  `json:"when"` // Unix time, 0 = not known
}

// Known tells whether id is one of the twelve.
func Known(id string) bool {
	n, err := strconv.Atoi(id)
	return err == nil && n >= 1 && n <= Count && strconv.Itoa(n) == id
}

// Local is a list kept in a file on this PC, in the format of the emulator that runs games outside Steam:
// {"1": {"earned": true, "earned_time": 1700000000}}.
type Local struct {
	Path string
}

var errFile = errors.New("a lista de conquistas deste PC não está em um formato que eu conheço, então não mexi nela")

func (l Local) load() (map[string]map[string]any, error) {
	all := map[string]map[string]any{}
	b, err := os.ReadFile(l.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(b, &all) != nil || all == nil {
		return nil, errFile
	}
	return all, nil
}

// List is every achievement, in the order of their numbers.
func (l Local) List() ([]State, error) {
	all, err := l.load()
	if err != nil {
		return nil, err
	}
	var r []State
	for i := 1; i <= Count; i++ {
		s := State{ID: strconv.Itoa(i)}
		if a := all[s.ID]; a != nil {
			s.Earned, _ = a["earned"].(bool)
			if t, ok := a["earned_time"].(float64); ok && s.Earned {
				s.When = int64(t)
			}
		}
		r = append(r, s)
	}
	return r, nil
}

// Set changes the ones in want and leaves the others, and whatever else is in the file, as they are.
func (l Local) Set(want map[string]bool, now time.Time) error {
	all, err := l.load()
	if err != nil {
		return err
	}
	changed := false
	for id, on := range want {
		if !Known(id) {
			return errors.New("unknown achievement")
		}
		a := all[id]
		if a == nil {
			a = map[string]any{}
			all[id] = a
		}
		if was, _ := a["earned"].(bool); was == on {
			continue
		}
		a["earned"], a["earned_time"], changed = on, 0, true
		if on {
			a["earned_time"] = now.Unix()
		}
	}
	if !changed {
		return nil
	}
	b, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	return save.Write(l.Path, b)
}

// Add takes from o what was won there and not here, with the day it was won. Nothing is taken away.
func (l Local) Add(o Local) error {
	mine, err := l.List()
	if err != nil {
		return err
	}
	theirs, err := o.List()
	if err != nil {
		return err
	}
	for _, s := range New(mine, theirs) {
		if err := l.Set(map[string]bool{s.ID: true}, time.Unix(s.When, 0)); err != nil {
			return err
		}
	}
	return nil
}

// New is what is won in now and was not in before.
func New(before, now []State) (r []State) {
	had := map[string]bool{}
	for _, s := range before {
		had[s.ID] = s.Earned
	}
	for _, s := range now {
		if s.Earned && !had[s.ID] {
			r = append(r, s)
		}
	}
	return r
}

// pictures are scenes of the game, read from the player's own copy.
var pictures = map[string]string{"1": art.Heroes, "2": art.Fire, "3": art.Fight, "4": art.Tyrant, "5": art.Tyrant, "6": art.Squad,
	"7": art.Street, "8": art.Squad, "9": art.Precinct, "10": art.Baker, "11": art.Dinner, "12": art.Hall}

// Picture is the scene (see internal/art) that goes with an achievement.
func Picture(id string) string { return pictures[id] }

// Text is what an achievement is called and what it asks for.
type Text struct{ Title, About string }

const listFile = "achievements.json"

func description(text func(id string) Text) ([]byte, error) {
	type one struct {
		Name   string `json:"name"`
		Title  string `json:"displayName"`
		About  string `json:"description"`
		Hidden string `json:"hidden"`
		Icon   string `json:"icon"`
		Grey   string `json:"icon_gray"`
	}
	var all []one
	for i := 1; i <= Count; i++ {
		id := strconv.Itoa(i)
		t := text(id)
		all = append(all, one{id, t.Title, t.About, "0", "", ""})
	}
	return json.MarshalIndent(all, "", "  ")
}

// Describe writes, in the emulator's settings, the list of achievements it needs to accept them; without it, it throws
// away what the player wins. A list that is already there stays, unless it is ours in another language.
func Describe(settings, lang string) error {
	path := filepath.Join(settings, listFile)
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) || err == nil && !ours(old) {
		return err
	}
	b, err := description(Names(lang))
	if err != nil || bytes.Equal(b, old) {
		return err
	}
	return save.Write(path, b)
}

// Undescribe takes our list away, and only ours.
func Undescribe(settings string) error {
	path := filepath.Join(settings, listFile)
	if b, err := os.ReadFile(path); err != nil || !ours(b) {
		return nil
	}
	return os.Remove(path)
}

func ours(b []byte) bool {
	for _, lang := range []string{"pt", "en", "es"} {
		if o, err := description(Names(lang)); err == nil && bytes.Equal(b, o) {
			return true
		}
	}
	return false
}
