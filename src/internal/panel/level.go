package panel

import (
	"math"
	"slices"

	"renascido/internal/overlay"
)

// preset is one difficulty: what the bots are set to.
type preset struct {
	miss, spread, fire, burst, pause, react, roll, shootRange, speed, aimSpeed, near, far float64
	aimTrack, lead, memory, skill                                                         float64
	ai                                                                                    int
}

// presets are easy, medium, hard and nightmare, the same as in internal/launcher/host.go.
var presets = []preset{
	{.58, .90, 4.5, 5, 1.5, 1.0, .18, 24, 3.9, 1.8, 7, 14, 8, .07, 1.0, .15, 0},
	{.28, .46, 6.2, 8, .80, .65, .40, 27, 3.9, 1.8, 7, 14, 16, .16, 2.2, .45, 1},
	{.07, .24, 8.2, 10, .42, .33, .65, 29, 3.9, 1.8, 7, 14, 25, .23, 3.4, .75, 2},
	{.03, .16, 9.2, 11, .25, .22, .90, 36, 3.9, 1.8, 7, 14, 34, .29, 4.8, 1.0, 3},
}

// singles are the settings of a preset that are one number.
func (p preset) singles(aim bool) map[string]float64 {
	m := map[string]float64{"miss_chance": p.miss, "spread": p.spread, "fire_rate": p.fire, "roll_chance": p.roll,
		"shoot_range": p.shootRange, "speed": p.speed, "aim_speed": p.aimSpeed, "near": p.near, "far": p.far}
	if aim {
		m["aim_track"], m["lead"], m["memory"], m["skill_chance"] = p.aimTrack, p.lead, p.memory, p.skill
	}
	return m
}

// matches tells whether the bots are set to this difficulty. aim includes the settings that came after the first release.
func (p preset) matches(bot map[string]any, aim bool) bool {
	is := func(v any, want float64) bool { f, ok := v.(float64); return ok && math.Abs(f-want) < .001 }
	for k, want := range p.singles(aim) {
		if !is(bot[k], want) {
			return false
		}
	}
	for k, at := range map[string]struct {
		i    int
		want float64
	}{"burst": {1, p.burst}, "burst_pause": {0, p.pause}, "reaction": {0, p.react}} {
		if a, ok := bot[k].([]any); !ok || len(a) <= at.i || !is(a[at.i], at.want) {
			return false
		}
	}
	return true
}

// set gives the bots this difficulty.
func (p preset) set(bot map[string]any) {
	for k, v := range p.singles(true) {
		bot[k] = v
	}
	bot["burst"] = []any{float64(max(1, int(p.burst)/2)), p.burst}
	bot["burst_pause"] = []any{p.pause, float64(int(p.pause*25+0.5)) / 10}
	bot["reaction"] = []any{p.react, p.react + .4}
	bot["ai_level"] = float64(p.ai)
}

// level is the difficulty in use, as the overlay counts it.
func (s Settings) level() int {
	at := slices.IndexFunc(presets, func(p preset) bool { return p.matches(s.Bot, true) })
	if at < 0 || s.OwnLevel {
		return overlay.OwnLevel
	}
	return at
}

// setLevel changes the difficulty from the overlay. The bots of a match that is on follow it at once.
func (p *Panel) setLevel(level int) string {
	s, done := p.load(), "Dificuldade trocada. Já está valendo."
	bot := map[string]any{}
	switch {
	case level >= 0 && level < len(presets):
		presets[level].set(bot)
	case level == overlay.OwnLevel:
		done = "Já está valendo. Os ajustes dela ficam no launcher."
		if s.level() != level {
			bot = s.OwnBot // none yet: it begins as the one in use, to be changed in the launcher
		}
	default:
		return ""
	}
	if e, _ := p.Do("save", map[string]any{"mode": s.Mode, "own_level": level == overlay.OwnLevel, "bot": bot})["error"].(string); e != "" {
		return p.say(e)
	}
	return overlay.Tr(p.Language(), done)
}
