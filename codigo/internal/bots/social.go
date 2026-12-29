package bots

import (
	"math"
	"math/rand/v2"
	"time"

	"renascido/internal/brain"
)

// Social brain: a bot is one person across survivor and creature bodies and across matches of a launcher session.
// It keeps grudges against the slots that killed it (even after they transform), changes its mood during the match
// like an unpredictable person, and uses those feelings to tilt targeting, skills, movement and accuracy without
// ever ignoring someone right in front of it.

type socialKey struct {
	host uint32
	bot  int // bot slot
}

type grudgeKey struct {
	host        uint32
	bot, victim int
}

type moodState struct {
	archetype string
	next      float64 // absolute seconds when the mood may change again
	lastDeath float64
}

type archetype struct {
	name string
	p    brain.Personality
}

var archetypes = []archetype{
	{"calmo", brain.Personality{Aggression: .34, Patience: .86, Vengeance: .34, Cunning: .62, Impulse: .24, Precision: .78, SkillLove: .45}},
	{"agressivo", brain.Personality{Aggression: .90, Patience: .26, Vengeance: .50, Cunning: .54, Impulse: .66, Precision: .62, SkillLove: .82}},
	{"vingativo", brain.Personality{Aggression: .72, Patience: .36, Vengeance: .98, Cunning: .58, Impulse: .50, Precision: .68, SkillLove: .88}},
	{"cauteloso", brain.Personality{Aggression: .28, Patience: .88, Vengeance: .24, Cunning: .80, Impulse: .18, Precision: .82, SkillLove: .40}},
	{"imprevisivel", brain.Personality{Aggression: .56, Patience: .30, Vengeance: .58, Cunning: .90, Impulse: .92, Precision: .44, SkillLove: .76}},
	{"sangue-quente", brain.Personality{Aggression: .96, Patience: .14, Vengeance: .86, Cunning: .38, Impulse: .96, Precision: .54, SkillLove: .96}},
	{"estrategista", brain.Personality{Aggression: .54, Patience: .78, Vengeance: .44, Cunning: .96, Impulse: .24, Precision: .86, SkillLove: .62}},
}

func nowAbs() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// socialFields are mixed into Handler; these helpers expect h.mu to be held.
func (h *Handler) grudgeCountLocked(host uint32, bot, victim int) int {
	return h.grudges[grudgeKey{host, bot, victim}]
}

// registerBotDeath records who killed this bot (a death/transformation of its own body). The killer slot keeps
// the grudge even if it changes between survivor and creature.
func (h *Handler) registerBotDeath(host uint32, bot, killer int, aiLevel int) (int, float64) {
	if killer < 0 || killer > 5 || killer == bot {
		return 0, 0
	}
	now := nowAbs()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.grudges == nil {
		h.grudges = map[grudgeKey]int{}
	}
	if h.moods == nil {
		h.moods = map[socialKey]moodState{}
	}
	key := grudgeKey{host, bot, killer}
	h.grudges[key]++
	deaths := h.grudges[key]
	// A loss of a body pushes the mood toward revenge; the intensity grows with the difficulty.
	sk := socialKey{host, bot}
	ms := h.moods[sk]
	if ms.next == 0 {
		ms.next = now + 4
	}
	ms.lastDeath = now
	if aiLevel >= 3 || deaths >= [3]int{99, 3, 2}[max(0, aiLevel)] {
		ms.archetype = []string{"vingativo", "sangue-quente", "agressivo"}[rand.IntN(3)]
	}
	ms.next = math.Min(ms.next, now+uniformRange(1.5, 4))
	h.moods[sk] = ms
	rage := math.Min(1.6, float64(deaths)*rageStep(aiLevel))
	return deaths, rage
}

// rageStep is how much each death to somebody adds to the grudge. Rage sharpens a bot's aim and draws it to that
// player, so on the lower tiers a player who is winning must not be punished for it.
func rageStep(aiLevel int) float64 {
	return [4]float64{0.10, 0.18, 0.30, 0.51}[max(0, min(3, aiLevel))]
}

func uniformRange(a, b float64) float64 { return a + rand.Float64()*(b-a) }

// currentMood advances/returns the bot's random-moment mood, scaled by difficulty. The mood changes every few
// seconds and reacts to deaths/grudges, while the identity stays the same for the whole launcher session.
func (h *Handler) currentMood(host uint32, botSlot, aiLevel int, nearestEnemy float64, rage float64) (brain.Personality, string) {
	now := nowAbs()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.moods == nil {
		h.moods = map[socialKey]moodState{}
	}
	sk := socialKey{host, botSlot}
	ms, ok := h.moods[sk]
	if !ok || ms.next == 0 {
		ms.archetype = archetypes[rand.IntN(len(archetypes))].name
		ms.next = now + uniformRange(4.5, 9.5)
	} else if now >= ms.next {
		// A furious bot tends to stay hot; otherwise the next persona is unpredictable, biased slightly by what is
		// happening (enemy close pushes aggression/caution, quiet moments allow calm/strategy).
		weights := make([]float64, len(archetypes))
		total := 0.0
		for i, a := range archetypes {
			w := 1.0
			switch {
			case rage >= 0.8 && (a.name == "vingativo" || a.name == "sangue-quente"):
				w = 3.2
			case rage >= 0.5 && (a.name == "agressivo" || a.name == "vingativo"):
				w = 2.2
			case nearestEnemy < 8 && a.name == "agressivo":
				w = 1.8
			case nearestEnemy < 8 && a.name == "estrategista":
				w = 1.5
			case nearestEnemy > 18 && a.name == "cauteloso":
				w = 1.6
			case a.name == "imprevisivel":
				w = 1.25
			}
			weights[i], total = w, total+w
		}
		r := rand.Float64() * total
		ms.archetype = archetypes[0].name
		for i, a := range archetypes {
			r -= weights[i]
			if r <= 0 {
				ms.archetype = a.name
				break
			}
		}
		ms.next = now + uniformRange(3.5, 8.5)
	}
	h.moods[sk] = ms
	intensity := 0.35 + 0.22*float64(aiLevel) // easy .35 ... nightmare 1.0
	if intensity > 1 {
		intensity = 1
	}
	p := brain.NeutralPersonality()
	for _, a := range archetypes {
		if a.name == ms.archetype {
			p.Aggression = 0.5 + (a.p.Aggression-0.5)*intensity
			p.Patience = 0.5 + (a.p.Patience-0.5)*intensity
			p.Vengeance = 0.5 + (a.p.Vengeance-0.5)*intensity
			p.Cunning = 0.5 + (a.p.Cunning-0.5)*intensity
			p.Impulse = 0.5 + (a.p.Impulse-0.5)*intensity
			p.Precision = 0.5 + (a.p.Precision-0.5)*intensity
			p.SkillLove = 0.5 + (a.p.SkillLove-0.5)*intensity
			break
		}
	}
	return p, ms.archetype
}

// rageFor returns the normalized grudge values for every slot and clears entries whose victim is gone.
func (h *Handler) rageFor(host uint32, botSlot, aiLevel int) [6]float64 {
	var out [6]float64
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, deaths := range h.grudges {
		if k.host != host || k.bot != botSlot || k.victim < 0 || k.victim > 5 {
			continue
		}
		r := math.Min(1.6, float64(deaths)*rageStep(aiLevel))
		// Very old grudges in the same session dim slowly, but a session keeps the memory.
		out[k.victim] = r
	}
	return out
}

// grudgeSummary returns deaths per victim for logging.
func (h *Handler) grudgeSummary(host uint32, botSlot int) (int, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	best, max := -1, 0
	for k, v := range h.grudges {
		if k.host == host && k.bot == botSlot && v > max {
			best, max = k.victim, v
		}
	}
	return best, max
}

// clearBotSocial forgets the social state of a bot that left its seat, so a person taking that slot does not
// inherit its grudges or mood.
func (h *Handler) clearBotSocial(host uint32, slot int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for k := range h.grudges {
		if k.host == host && (k.bot == slot || k.victim == slot) {
			delete(h.grudges, k)
		}
	}
	delete(h.moods, socialKey{host, slot})
}
