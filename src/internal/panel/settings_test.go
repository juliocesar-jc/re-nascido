package panel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyEasySettingsMigrate(t *testing.T) {
	p := &Panel{Root: t.TempDir()}
	legacy := map[string]any{
		"bot": map[string]any{
			"shoot": true, "fire_rate": 4.0, "burst": []any{1.0, 4.0}, "burst_pause": []any{1.5, 0.0},
			"miss_chance": 0.55, "spread": 0.9, "shoot_range": 28.0, "reaction": []any{0.9, 1.3},
			"speed": 3.9, "near": 7.0, "far": 14.0, "roll_chance": 0.3, "dodge_cooldown": 1.8,
			"aim_cone_deg": 12.0, "creature": true, "move_shoot": true, "aim_speed": 1.8, "infinite_ammo": false,
		},
	}
	b, _ := json.Marshal(legacy)
	os.MkdirAll(filepath.Dir(p.r().PanelSettings()), 0o755)
	os.WriteFile(p.r().PanelSettings(), b, 0o644)
	s := p.load()
	for k, want := range map[string]float64{"aim_track": 8, "lead": .07, "memory": 1, "skill_chance": .15} {
		if got, _ := s.Bot[k].(float64); got != want {
			t.Errorf("%s = %v, want %v", k, got, want)
		}
	}
}

func TestRC4HardUpgradesToCurrentHardAndAILevel(t *testing.T) {
	p := &Panel{Root: t.TempDir()}
	rc4Hard := map[string]any{
		"bot": map[string]any{
			"shoot": true, "fire_rate": 8.0, "burst": []any{5.0, 10.0}, "burst_pause": []any{0.4, 1.0},
			"miss_chance": 0.05, "spread": 0.25, "shoot_range": 28.0, "reaction": []any{0.3, 0.7},
			"speed": 3.9, "near": 7.0, "far": 14.0, "roll_chance": 0.7, "dodge_cooldown": 1.8,
			"aim_cone_deg": 12.0, "creature": true, "move_shoot": true, "aim_speed": 1.8, "infinite_ammo": false,
			"aim_track": 24.0, "lead": 0.22, "memory": 3.0, "skill_chance": 0.85, "reload_threshold": 12.0,
		},
	}
	b, _ := json.Marshal(rc4Hard)
	os.MkdirAll(filepath.Dir(p.r().PanelSettings()), 0o755)
	os.WriteFile(p.r().PanelSettings(), b, 0o644)
	s := p.load()
	if s.Bot["ai_level"] != 2.0 || s.Bot["skill_chance"] != 0.75 || s.Bot["spread"] != 0.24 {
		t.Fatalf("RC4 hard not upgraded: %+v", s.Bot)
	}
}

func TestCustomBotGetsAILevelWithoutRewritingNumbers(t *testing.T) {
	bot := map[string]any{
		"miss_chance": 0.4, "spread": 0.8, "fire_rate": 5.0, "burst": []any{2.0, 5.0}, "burst_pause": []any{1.0, 2.5},
		"reaction": []any{0.6, 1.0}, "roll_chance": 0.4, "shoot_range": 20.0, "speed": 3.9, "aim_speed": 1.8,
		"near": 5.0, "far": 12.0, "aim_track": 10.0, "lead": 0.1, "memory": 1.5, "skill_chance": 0.4,
	}
	migrateBotSettings(bot, false)
	if bot["ai_level"] != 2.0 || bot["miss_chance"] != 0.4 || bot["fire_rate"] != 5.0 {
		t.Fatalf("custom tuning rewritten: %+v", bot)
	}
}

func TestOldPreviewNightmareUpgradesToTacticalNightmare(t *testing.T) {
	bot := map[string]any{
		"miss_chance": .02, "spread": .15, "fire_rate": 9.5, "burst": []any{6.0, 12.0}, "burst_pause": []any{.22, .6},
		"reaction": []any{.20, .60}, "roll_chance": .92, "shoot_range": 38.0, "speed": 3.9, "aim_speed": 1.8,
		"near": 7.0, "far": 14.0, "aim_track": 36.0, "lead": .30, "memory": 5.0, "skill_chance": 1.0, "ai_level": 3.0,
	}
	migrateBotSettings(bot, false)
	if bot["miss_chance"] != .03 || bot["spread"] != .16 || bot["fire_rate"] != 9.2 || bot["roll_chance"] != .90 ||
		bot["ai_level"] != 3.0 || bot["aim_track"] != 34.0 || bot["memory"] != 4.8 {
		t.Fatalf("old preview Nightmare not upgraded: %+v", bot)
	}
}

// An RC7 preset moves to the easier numbers of its level; own, customised and Nightmare settings stay.
func TestRC7PresetsGetEasier(t *testing.T) {
	rc7 := func(miss, spread, fire, burst, pause, react, roll, rng, track, lead, memory, skill float64, ai int) map[string]any {
		return map[string]any{"miss_chance": miss, "spread": spread, "fire_rate": fire, "burst": []any{1.0, burst},
			"burst_pause": []any{pause, 1.0}, "reaction": []any{react, react + .4}, "roll_chance": roll, "shoot_range": rng,
			"speed": 3.9, "aim_speed": 1.8, "near": 7.0, "far": 14.0, "aim_track": track, "lead": lead, "memory": memory,
			"skill_chance": skill, "ai_level": float64(ai)}
	}
	easy := func() map[string]any { return rc7(.55, .85, 4.5, 5, 1.3, .85, .30, 28, 8, .08, 1.2, .25, 0) }
	medium := func() map[string]any { return rc7(.25, .42, 6.5, 9, .65, .50, .55, 28, 18, .18, 2.5, .65, 1) }
	hard := func() map[string]any { return rc7(.05, .22, 8.5, 11, .38, .28, .82, 30, 28, .25, 4.0, .95, 2) }
	for i, c := range []struct {
		bot        map[string]any
		miss, fire float64
	}{{easy(), .58, 4.5}, {medium(), .28, 6.2}, {hard(), .07, 8.2}} {
		migrateBotSettings(c.bot, false)
		if c.bot["miss_chance"] != c.miss || c.bot["fire_rate"] != c.fire || c.bot["ai_level"] != float64(i) {
			t.Errorf("level %d not eased: %+v", i, c.bot)
		}
	}
	own := hard()
	migrateBotSettings(own, true)
	custom := hard()
	custom["miss_chance"] = .06
	migrateBotSettings(custom, false)
	night := rc7(.03, .16, 9.2, 11, .25, .22, .90, 36, 34, .29, 4.8, 1.0, 3)
	migrateBotSettings(night, false)
	if own["miss_chance"] != .05 || custom["miss_chance"] != .06 || custom["fire_rate"] != 8.5 ||
		night["miss_chance"] != .03 || night["fire_rate"] != 9.2 {
		t.Errorf("rewritten: own %+v custom %+v nightmare %+v", own, custom, night)
	}
}
