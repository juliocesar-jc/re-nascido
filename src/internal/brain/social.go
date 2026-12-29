package brain

import "math"

// Personality is the mood that colors a bot's decisions right now. 0.5 is neutral: every formula below is exactly
// the old behaviour at the neutral value. Bots change mood during a match (internal/bots/social.go), so a bot is
// unpredictable like a person, while its grudges survive every form and match of the launcher session.
type Personality struct {
	Aggression float64 // pushes closer, takes fights sooner, chases more
	Patience   float64 // holds cover, keeps distance, does not waste skills
	Vengeance  float64 // how much a grudge pulls the bot toward a specific player
	Cunning    float64 // flanking, cover, strafing, ambushes
	Impulse    float64 // chaotic movement, earlier skills, more mistakes when furious
	Precision  float64 // tighter aim and lead
	SkillLove  float64 // uses skills/abilities more often
}

// NeutralPersonality is the reference behaviour at 0.5 in every trait.
func NeutralPersonality() Personality {
	return Personality{.5, .5, .5, .5, .5, .5, .5}
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// socialState is the part of a brain shared by every body it drives (survivor or creature).
type socialState struct {
	p              Personality
	rage           [6]float64 // normalized grudge intensity per target slot (0 = calm, 1 = furious, up to 1.5)
	lastAttacker   int
	lastAttackerAt float64
}

// SetPersonality changes the current mood without resetting grudges or target state.
func (b *Brain) SetPersonality(p Personality) {
	if b == nil {
		return
	}
	p.Aggression, p.Patience, p.Vengeance, p.Cunning = clamp01(p.Aggression), clamp01(p.Patience), clamp01(p.Vengeance), clamp01(p.Cunning)
	p.Impulse, p.Precision, p.SkillLove = clamp01(p.Impulse), clamp01(p.Precision), clamp01(p.SkillLove)
	b.social.p = p
}

// Personality returns the current mood.
func (b *Brain) Personality() Personality { return b.social.p }

// RageAt returns the normalized grudge against a slot (0..1.5).
func (b *Brain) RageAt(slot int) float64 {
	if b == nil || slot < 0 || slot >= len(b.social.rage) {
		return 0
	}
	return b.social.rage[slot]
}

// SetRage replaces the per-slot grudge values.
func (b *Brain) SetRage(rage [6]float64) {
	if b != nil {
		b.social.rage = rage
	}
}

// LastAttacker returns the slot that most recently pointed a weapon/creature at this bot and when, so the host
// can blame the right player when the bot dies. noTarget means nobody was seen.
func (b *Brain) LastAttacker() (int, float64) { return b.social.lastAttacker, b.social.lastAttackerAt }

// Target returns the slot the bot is after (noTarget = none).
func (b *Brain) Target() int { return b.target }

// InRoll reports whether the roll movement/animation is still running (its input edge ends earlier than the
// 0.5 s roll displacement), so the hostbot does not start a reload or skill on top of it.
func (b *Brain) InRoll() bool { return b != nil && b.rollT0 != nil }

// aimSkill returns the current accuracy settings adjusted by mood and by rage against the current target.
// With a neutral mood and no rage these are exactly Config's values, so old behaviour is unchanged.
func (b *Brain) aimSkill() (track, miss, spread, lead float64) {
	p := b.social.p
	r := math.Max(0, math.Min(1, b.RageAt(b.target)))
	precision := 0.75 + 0.5*p.Precision // 1.0 at neutral 0.5
	impulse := p.Impulse - 0.5
	track = b.c.AimTrack * precision * (1 + 0.25*r)
	miss = clamp01(b.c.MissChance*(1.2-0.4*p.Precision)*(1-0.45*r) + 0.10*math.Max(0, impulse)*math.Max(0, r))
	spread = math.Max(0, b.c.Spread*(1.2-0.4*p.Precision)*(1-0.25*r)*(1+0.6*math.Max(0, impulse)))
	lead = b.c.Lead * (0.85 + 0.3*p.Precision) * (1 + 0.15*r)
	return
}

// aimStrain is how much harder this shot is than a calm one at close range (1 = the same). It makes a bot miss
// the way a hand does, at every difficulty: an error of the hand is an angle, so it grows with the distance; a
// target running across the line of fire is harder than one coming straight; the first burst after finding
// someone is a flick, and the aim steadies once the bot has been on the target for a few bursts. Breaking the
// line of sight makes it start again, which is what a player does to shake off somebody who aims well.
func (b *Brain) aimStrain(hx, hz, dist float64) float64 {
	s := 1.0
	if far := math.Max(1, b.c.Far); dist > far {
		s *= math.Min(2.2, dist/far)
	}
	if dist > 0.5 {
		ux, uz := (hx-b.pos[0])/dist, (hz-b.pos[2])/dist
		if across := math.Abs(b.hostVel[0]*uz - b.hostVel[2]*ux); across > 2 {
			s *= 1 + math.Min(0.6, 0.12*(across-2))
		}
	}
	switch {
	case b.settle <= 0:
		s *= 1.35
	case b.settle >= 3:
		s *= 0.85
	}
	if s > 1 {
		s = 1 + (s-1)*b.grip()
	}
	return s
}

// surprise is how much longer than usual the bot takes to react to somebody who has just come into view (1 = the
// usual). A person reacts fastest to what is right in front, slower to what shows up at the side, and slowest to
// what comes from behind or from far away; somebody who has just hit them is expected, wherever they are. So a
// player can get the first shot on any bot, Nightmare included, by coming from where it is not looking, and
// loses that edge by shooting early and missing.
func (b *Brain) surprise(now, hx, hz, dist float64) float64 {
	s := 1.0
	if dist > 0.5 {
		switch off := math.Abs(wrap(yawTo(hx-b.pos[0], hz-b.pos[2]) - b.moveYaw)); {
		case off < 0.5: // about 30 degrees to each side
			s = 0.85
		case off > 1.2:
			s = 1 + 0.6*math.Min(1, (off-1.2)/(math.Pi-1.2))
		}
	}
	if far := math.Max(1, b.c.Far); dist > far {
		s *= 1 + 0.25*math.Min(1, (dist-far)/far)
	}
	if b.social.lastAttacker == b.target && b.target != noTarget && now-b.social.lastAttackerAt < 3 {
		s = math.Min(s, 0.7)
	}
	if s > 1 {
		s = 1 + (s-1)*b.grip() // a seasoned player is caught off guard too, only for less time
	}
	return s
}

// grip is how much of a hard shot's or a surprise's penalty a bot of this difficulty feels (1 = all of it). The
// penalties are the same for everyone; a better player simply copes with them better. Without this the Nightmare
// bots missed and hesitated like the Medium ones whenever the target was far, running or coming from the side.
func (b *Brain) grip() float64 {
	return [4]float64{1.3, 1.15, 0.8, 0.3}[b.tier()]
}

// tier is the difficulty as an index of the per-level tables.
func (b *Brain) tier() int { return max(0, min(3, b.c.AILevel)) }

// quick scales the reaction time by difficulty, on top of the configured range.
func (b *Brain) quick() float64 {
	return [4]float64{1.35, 1.15, 1, 0.6}[b.tier()]
}

// CurrentTargetKind returns the kind of the current target.
func (b *Brain) CurrentTargetKind() Kind { return b.targetKind }
