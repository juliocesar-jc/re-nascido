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
	for k, want := range map[string]float64{"aim_track": 8, "lead": .08, "memory": 1.2, "skill_chance": .25} {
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
	if s.Bot["ai_level"] != 2.0 || s.Bot["skill_chance"] != 0.95 || s.Bot["spread"] != 0.22 {
		t.Fatalf("RC4 hard not upgraded: %+v", s.Bot)
	}
}

func TestCustomBotGetsAILevelWithoutRewritingNumbers(t *testing.T) {
	bot := map[string]any{
		"miss_chance": 0.4, "spread": 0.8, "fire_rate": 5.0, "burst": []any{2.0, 5.0}, "burst_pause": []any{1.0, 2.5},
		"reaction": []any{0.6, 1.0}, "roll_chance": 0.4, "shoot_range": 20.0, "speed": 3.9, "aim_speed": 1.8,
		"near": 5.0, "far": 12.0, "aim_track": 10.0, "lead": 0.1, "memory": 1.5, "skill_chance": 0.4,
	}
	migrateBotSettings(bot)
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
	migrateBotSettings(bot)
	if bot["miss_chance"] != .03 || bot["spread"] != .16 || bot["fire_rate"] != 9.2 || bot["roll_chance"] != .90 ||
		bot["ai_level"] != 3.0 || bot["aim_track"] != 34.0 || bot["memory"] != 4.8 {
		t.Fatalf("old preview Nightmare not upgraded: %+v", bot)
	}
}
