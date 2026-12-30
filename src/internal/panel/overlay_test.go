package panel

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"renascido/internal/overlay"
	"renascido/internal/setup"
)

func TestOverlaySettings(t *testing.T) {
	p := &Panel{Root: t.TempDir()}
	os.MkdirAll(p.path("config"), 0o755)
	if s := p.load(); s.OverlayKey != overlay.DefaultKey || s.OverlayQuiet {
		t.Errorf("%+v", s)
	}
	os.WriteFile(p.r().PanelSettings(), []byte(`{"mode":"host","bots":2}`), 0o644) // from before the overlay
	if s := p.load(); s.OverlayKey != overlay.DefaultKey {
		t.Error("old settings lost the default key:", s.OverlayKey)
	}
	os.WriteFile(p.r().PanelSettings(), []byte(`{"mode":"host","overlay_key":"F99"}`), 0o644)
	if s := p.load(); s.OverlayKey != overlay.DefaultKey {
		t.Error("accepted", s.OverlayKey)
	}
	s := p.clean(map[string]any{"overlay_key": "F6", "overlay_quiet": true})
	if s.OverlayKey != "F6" || !s.OverlayQuiet || p.clean(map[string]any{"overlay_key": "x"}).OverlayKey != overlay.DefaultKey {
		t.Errorf("%+v", s)
	}
	other := s
	if other.OverlayKey = "F7"; needsRestart(s, other) {
		t.Error("the key asks for a restart")
	}
	if other.Bots++; !needsRestart(s, other) {
		t.Error("the bots do not")
	}
}

func TestLevel(t *testing.T) {
	p := &Panel{Root: t.TempDir()}
	os.MkdirAll(p.path("config/templates"), 0o755)
	os.WriteFile(p.r().Template("host"), []byte(`{"usercmd_synth":{"mode":"roam"},"stage":0}`), 0o644)
	if s := p.load(); s.level() != 2 {
		t.Error("the default is Hard:", s.level())
	}
	for _, want := range []int{0, 3, 1} {
		before := p.load()
		if m := p.overlayDo("level "+strconv.Itoa(want), overlay.Match{}); !strings.Contains(m, "valendo") {
			t.Error(m)
		}
		if now := p.load(); now.level() != want || needsRestart(before, now) {
			t.Errorf("level %d, want %d, or it asks for a restart", now.level(), want)
		}
		if b, _ := os.ReadFile(p.r().BotScript()); !strings.Contains(string(b), `"ai_level":`+strconv.Itoa(want)) {
			t.Errorf("the bots were not told: %s", b)
		}
	}
	s := p.load()
	s.Bot["miss_chance"] = .33
	if s.level() != overlay.OwnLevel {
		t.Error("the player's own numbers are shown as ours")
	}
	for _, bad := range []string{"level 9", "level x", "level -1"} {
		if p.overlayDo(bad, overlay.Match{}); p.load().level() != 1 {
			t.Error(bad)
		}
	}
}

// The player's own difficulty is still there after trying the others, from the panel over the game or from the launcher.
func TestOwnLevelIsKept(t *testing.T) {
	p := &Panel{Root: t.TempDir()}
	os.MkdirAll(p.path("config/templates"), 0o755)
	os.WriteFile(p.r().Template("host"), []byte(`{"usercmd_synth":{"mode":"roam"},"stage":0}`), 0o644)
	if m := p.overlayDo("level 4", overlay.Match{}); p.load().level() != overlay.OwnLevel || p.load().Bot["ai_level"] != 2.0 || !strings.Contains(m, "launcher") {
		t.Errorf("with none made yet it begins as the one in use: %q %v", m, p.load().Bot)
	}
	for _, l := range []string{"1", "0", "4", "3", "2", "4"} { // passing over it makes none
		p.overlayDo("level "+l, overlay.Match{})
	}
	if s := p.load(); s.level() != overlay.OwnLevel || s.Bot["miss_chance"] != .07 || s.Bot["ai_level"] != 2.0 {
		t.Errorf("only passed over before, it begins as the one in use: %v", s.Bot)
	}
	p.overlayDo("level 2", overlay.Match{})
	own := map[string]any{"mode": "host", "own_level": true, "bot": map[string]any{"miss_chance": .33, "memory": 7.0, "burst_pause": []any{3.0, 0.0}, "ai_level": 1.0}}
	p.Do("save", own)
	is := func(when string) {
		t.Helper()
		s := p.load()
		pause, _ := s.Bot["burst_pause"].([]any)
		if s.level() != overlay.OwnLevel || s.Bot["miss_chance"] != .33 || s.Bot["memory"] != 7.0 || len(pause) != 2 || pause[0] != 3.0 {
			t.Errorf("%s: level %d, %v", when, s.level(), s.Bot)
		}
		if b, _ := os.ReadFile(p.r().BotScript()); !strings.Contains(string(b), `"own_level":true`) {
			t.Errorf("%s: the bots take the numbers for ours: %s", when, b)
		}
	}
	is("chosen")
	for _, l := range []string{"0", "3", "1"} {
		p.overlayDo("level "+l, overlay.Match{})
	}
	if s := p.load(); s.level() != 1 {
		t.Errorf("level %d", s.level())
	}
	if b, _ := os.ReadFile(p.r().BotScript()); !strings.Contains(string(b), `"own_level":false`) {
		t.Errorf("the bots take ours for the player's: %s", b)
	}
	p.overlayDo("level 4", overlay.Match{})
	is("back from the panel over the game")
	bot := map[string]any{"infinite_ammo": true, "creature": false} // switches of their own, not part of a difficulty
	presets[0].set(bot)
	p.Do("save", map[string]any{"mode": "host", "own_level": false, "bot": bot}) // the launcher
	p.Do("save", map[string]any{"mode": "host", "player_name": "Ana"})
	p.overlayDo("level 4", overlay.Match{})
	is("left in the launcher")
	if s := p.load(); s.Bot["infinite_ammo"] != true || s.Bot["creature"] != false {
		t.Error("the difficulty took infinite ammo and the creatures along")
	}
}

// Somebody reading the file at that moment does not keep a new difficulty from reaching the bots.
func TestLevelReachesABusyFile(t *testing.T) {
	p := &Panel{Root: t.TempDir()}
	os.MkdirAll(p.path("config/templates"), 0o755)
	os.WriteFile(p.r().Template("host"), []byte(`{"usercmd_synth":{"mode":"roam"},"stage":0}`), 0o644)
	p.overlayDo("level 0", overlay.Match{})
	f, err := os.Open(p.r().BotScript())
	if err != nil {
		t.Fatal(err)
	}
	go func() { time.Sleep(60 * time.Millisecond); f.Close() }()
	if m := p.overlayDo("level 3", overlay.Match{}); !strings.Contains(m, "valendo") {
		t.Error(m)
	}
	if b, _ := os.ReadFile(p.r().BotScript()); !strings.Contains(string(b), `"ai_level":3`) {
		t.Errorf("the bots were not told: %s", b)
	}
}

func TestLaunching(t *testing.T) {
	p, now := &Panel{}, time.Now()
	if p.launching(false, now) != "" {
		t.Error("nothing was launched")
	}
	p.follow()
	if got := p.launching(false, now.Add(5*time.Second)); got != "opening" {
		t.Error(got)
	}
	if got := p.launching(false, now.Add(launchWait+time.Second)); got != "failed" {
		t.Error(got)
	}
	if p.launching(true, now) != "" || p.launching(true, now.Add(crashSoon)) != "" || p.launching(false, now.Add(launchWait+time.Second)) != "" {
		t.Error("the game opened, and closing it later is not a failure")
	}
	p.follow()
	if p.launching(true, now) != "" || p.launching(false, now.Add(time.Second)) != "" {
		t.Error("too soon to say it closed")
	}
	if got := p.launching(false, now.Add(crashSure)); got != "closed" {
		t.Error("closed at once:", got)
	}
	if p.follow(); p.launching(false, now.Add(crashSure)) != "opening" {
		t.Error("another try still remembers the last one")
	}
}

func TestSteamResults(t *testing.T) {
	good := setup.View{Steam: true, SteamOpen: true, Game: "x", Ready: true, Build: setup.KnownBuild, Visual: true, Address: "127.0.0.1:5080"}
	see := func(v setup.View) string {
		var s []string
		for _, r := range steamResults(v, 5080) {
			s = append(s, r.State)
		}
		return strings.Join(s, " ")
	}
	if got := see(good); got != "ok ok ok ok" {
		t.Error(got)
	}
	for want, change := range map[string]func(*setup.View){
		"bad":             func(v *setup.View) { v.Steam = false },
		"ok bad":          func(v *setup.View) { v.Game = "" },
		"ok warn ok ok":   func(v *setup.View) { v.Ready = false },
		"ok warn warn ok": func(v *setup.View) { v.Build, v.Visual = "1", false },
		"ok ok ok warn":   func(v *setup.View) { v.Address = "26.1.2.3:5080" },
	} {
		v := good
		if change(&v); see(v) != want {
			t.Errorf("%+v: %s, want %s", v, see(v), want)
		}
	}
}
