package panel

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"renascido/internal/overlay"
)

// A custom difficulty from before the creature had numbers of its own plays as it did: they begin as those it went by.
func TestOldCustomDifficultyGetsTheNewNumbers(t *testing.T) {
	p := &Panel{Root: t.TempDir()}
	os.MkdirAll(p.path("config/templates"), 0o755)
	old := defaults()
	old.OwnLevel = true
	old.Bot["skill_chance"], old.Bot["memory"], old.Bot["reaction"], old.Bot["dodge_cooldown"], old.Bot["ai_level"] = .35, 6.0, []any{2.0, 2.4}, 1.8, 1.0
	old.OwnBot = map[string]any{"miss_chance": .4, "ai_level": 3.0}
	b, _ := json.Marshal(old)
	os.WriteFile(p.r().PanelSettings(), b, 0o644)
	s := p.load()
	for k, want := range map[string]float64{"bow_skill": .35, "bow_memory": 6, "bow_reaction": 2, "dodge_every": 1.8, "bow_combo": 3, "arms_chance": .35, "reload_at": 12} {
		if got, _ := num(s.Bot[k]); math.Abs(got-want) > .001 {
			t.Errorf("%s: %v, want %v", k, s.Bot[k], want)
		}
	}
	if got, _ := num(s.OwnBot["bow_combo"]); got != 5 || s.level() != overlay.OwnLevel {
		t.Errorf("the one kept aside: %v", s.OwnBot)
	}
}

// The new numbers alone make a custom difficulty, are held to their limits and reach the bots.
func TestTunesAreSavedForTheBots(t *testing.T) {
	p := &Panel{Root: t.TempDir()}
	os.MkdirAll(p.path("config/templates"), 0o755)
	os.WriteFile(p.r().Template("host"), []byte(`{"usercmd_synth":{"mode":"roam"},"stage":0}`), 0o644)
	p.Do("save", map[string]any{"mode": "host", "own_level": true, "bot": map[string]any{"bow_combo": 99.0, "arms_chance": .9}})
	p.setLevel(3)
	p.setLevel(overlay.OwnLevel)
	b, _ := os.ReadFile(p.r().BotScript())
	var c struct {
		Syn map[string]any `json:"usercmd_synth"`
	}
	json.Unmarshal(b, &c)
	if c.Syn["bow_combo"] != 8.0 || c.Syn["arms_chance"] != .9 || c.Syn["own_level"] != true {
		t.Errorf("%v", c.Syn)
	}
	for i, q := range presets { // what a preset says is what the bots do on it anyway
		bot := map[string]any{}
		if q.set(bot); !q.untouched(bot) || int(bot["ai_level"].(float64)) != i {
			t.Errorf("preset %d: %v", i, bot)
		}
		if bot["bow_think"] = 9.0; q.untouched(bot) {
			t.Errorf("preset %d with another number passes for ours", i)
		}
	}
}
