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
