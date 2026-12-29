package bots

import (
	"math"
	"testing"

	"renascido/internal/brain"
	"renascido/internal/nav"
	"renascido/internal/netid"
	"renascido/internal/signaling"
)

// fightResult is what a simulated minute of one bot against one person looked like.
type fightResult struct {
	idle      float64            // longest stretch standing still without shooting, a skill or an attack (s)
	shots     int                // ticks with the trigger pulled
	attacks   int                // creature attack/skill presses
	skills    map[int][]float64  // survivor skill slot -> when it was pressed
	closest   float64            // closest the bot got to the person (m)
	states    map[string]float64 // seconds spent in each brain state
	moved     float64            // metres walked
	firstAtk  float64
	inReachAt float64
}

// simulateFight runs the real input stream of one bot for secs seconds on a real map. The person stands still,
// facing the bot (victimMoves false), or walks away from it at walk speed (true). The bot's position is fed back
// the way the game does.
func simulateFight(t *testing.T, kind, variant, victimVariant string, aiLevel int, secs float64, gap float64, victimMoves bool) fightResult {
	t.Helper()
	const host, bot, game = uint32(40), uint32(50), uint32(60)
	const hz = 20.0
	bodyName, targetName := "obj_RemoteSlot_0102_1", "obj_RemoteSlot_0002_1"
	navs, botPos, targetPos := openPair(t)
	brain.Reset()
	if gap > 0 { // pull the pair apart or together along their line, staying on the grid when possible
		dx, dz := targetPos[0]-botPos[0], targetPos[2]-botPos[2]
		d := math.Hypot(dx, dz)
		cand := nav.Vec{botPos[0] + dx/d*gap, targetPos[1], botPos[2] + dz/d*gap}
		if m := navs.MapAt(botPos); m != nil && m.Walkable(botPos, cand) {
			targetPos = cand
		}
	}
	yawTo := func(from, to nav.Vec) float64 { return math.Atan2(to[0]-from[0], to[2]-from[2]) }
	p := &Positions{Slots: map[int]SlotPos{
		0: {Name: targetName, X: targetPos[0], Y: targetPos[1], Z: targetPos[2], Yaw: yawTo(targetPos, botPos), HasYaw: true},
		1: {Name: bodyName, X: botPos[0], Y: botPos[1], Z: botPos[2]},
	}}
	h := NewHandler(t.TempDir(), func(a string) string { return a }, func() *Positions { return p })
	h.Nav = navs
	h.kinds[bodyKindKey{host, game, 0}] = bodyKindSeen{name: targetName, kind: brain.Survivor, variant: victimVariant, n: 1, form: true}
	st := newBotState(bot, game, 1)
	st.roundOn.Store(true)
	ch := netid.Char{Slot: 1, Life: 2, N: 1, Name: bodyName}
	st.char = &ch
	st.charID = []byte{1, 2, 3, 4}
	st.kind, st.variant = kind, variant
	c := &Ctx{BotContext: &signaling.BotContext{PlayerNonce: host, BotNonce: bot, BotNumber: 1}, Game: game}
	h.states[[2]uint32{host, bot}] = st
	syn := map[string]any{"hz": hz, "seconds": secs + 5, "ai_level": float64(aiLevel), "skill_chance": 1.0, "survivor_skills": true,
		"speed": 3.9, "near": 7.0, "far": 14.0, "catchup": 24.0, "shoot": true, "creature": true,
		"creature_attack_bits": 4.0, "creature_skill_bits": 16.0, "creature_ultimate_bits": 32.0, "creature_heavy_bits": 8.0}
	r := fightResult{skills: map[int][]float64{}, states: map[string]float64{}, closest: 1e9, firstAtk: -1, inReachAt: -1}
	last := botPos
	idleSince, tick, lastSkillT0, prevBits := 0.0, 0, -1.0, uint16(0)
	runStream(t, st, h, c, syn, int(secs*hz), func() {
		tick++
		now := float64(tick) / hz
		busy := false
		pos := last
		if kind == "creature" {
			if len(st.bowWin) == 0 {
				return
			}
			cmd := st.bowWin[len(st.bowWin)-1]
			pos = nav.Vec{cmd.Pos[0], cmd.Pos[1], cmd.Pos[2]}
			atk := cmd.ActionBits & 0x3c // attack, heavy, skill, ultimate (the rest is the gait)
			if atk != 0 {
				busy = true
				if prevBits == 0 {
					r.attacks++
					if r.firstAtk < 0 {
						r.firstAtk = now
					}
				}
			}
			prevBits = atk
		} else {
			if len(st.win) == 0 {
				return
			}
			cmd := st.win[len(st.win)-1]
			pos = nav.Vec{cmd.Pos[0], cmd.Pos[1], cmd.Pos[2]}
			if cmd.Aim != nil {
				r.shots++
				busy = true
			}
			if st.skillSlot != 0 && now < st.skillUntil+0.2 {
				busy = true
				if st.skillT0 != lastSkillT0 {
					lastSkillT0 = st.skillT0
					r.skills[st.skillSlot] = append(r.skills[st.skillSlot], st.skillT0)
				}
			}
		}
		step := math.Hypot(pos[0]-last[0], pos[2]-last[2])
		r.moved += step
		if step > 0.02 {
			busy = true
		}
		last = pos
		if busy {
			idleSince = now
		} else if now-idleSince > r.idle {
			r.idle = now - idleSince
		}
		if st.brain != nil {
			r.states[st.brain.State] += 1 / hz
		}
		tp := p.Slots[0]
		d := math.Hypot(tp.X-pos[0], tp.Z-pos[2])
		r.closest = math.Min(r.closest, d)
		if d < 2.2 && r.inReachAt < 0 {
			r.inReachAt = now
		}
		if victimMoves && d < 12 { // walk away from the bot when the grid lets them
			ax, az := (tp.X-pos[0])/math.Max(d, 0.01), (tp.Z-pos[2])/math.Max(d, 0.01)
			nx, nz := tp.X+ax*1.8/hz, tp.Z+az*1.8/hz
			if m := navs.MapAt(nav.Vec{tp.X, tp.Y, tp.Z}); m != nil && m.Walkable(nav.Vec{tp.X, tp.Y, tp.Z}, nav.Vec{nx + ax*0.6, tp.Y, nz + az*0.6}) {
				tp.X, tp.Z = nx, nz
			}
		}
		tp.Yaw = yawTo(nav.Vec{tp.X, tp.Y, tp.Z}, pos)
		p.Slots[0] = tp
		me := p.Slots[1]
		me.X, me.Y, me.Z = pos[0], pos[1], pos[2]
		p.Slots[1] = me
	})
	return r
}

// A minute of every kind of bot against one person, on every difficulty: nobody stands around, survivors never
// press a skill before the game has recharged it, and a bioweapon gets on top of its victim and keeps hitting.
func TestFightSimulation(t *testing.T) {
	for _, v := range []string{"Leon", "Hunk", "Chris", "Claire", "Jill"} {
		for ai := 0; ai <= 3; ai++ {
			r := simulateFight(t, "survivor", v, "Leon", ai, 60, 9, false)
			t.Logf("%-7s ai %d: idle %.1fs shots %d skills %v closest %.1f moved %.0f m states %v", v, ai, r.idle, r.shots, r.skills, r.closest, r.moved, r.states)
			if r.idle > 3.0 {
				t.Errorf("%s ai %d stood doing nothing for %.1f s", v, ai, r.idle)
			}
			if r.shots == 0 {
				t.Errorf("%s ai %d never fired", v, ai)
			}
			defs := survivorSkillPair(v)
			total := 0
			for slot, at := range r.skills {
				def := defs[0]
				if defs[1].slot == slot {
					def = defs[1]
				}
				total += len(at)
				for i := 1; i < len(at); i++ {
					if at[i]-at[i-1] < def.cooldown {
						t.Errorf("%s ai %d pressed %s again after %.1f s (game cooldown %.0f s)", v, ai, def.name, at[i]-at[i-1], def.cooldown)
					}
				}
			}
			if v == "Hunk" && total > 0 {
				t.Errorf("Hunk used %d skills: both show without an animation", total)
			}
			if ai == 3 && total < 3 && v != "Hunk" {
				// About one minute in 80 comes out this low by chance (5 is usual): three more tell chance from a fault.
				for i := 0; i < 3; i++ {
					for _, at := range simulateFight(t, "survivor", v, "Leon", ai, 60, 9, false).skills {
						total += len(at)
					}
				}
				if total < 4*3 {
					t.Errorf("%s nightmare used only %d skills in four minutes", v, total)
				}
			}
		}
	}
	for _, v := range []string{"Hunter", "Nemesis", "JackBaker", "SuperTyrant", "FatMolded", "Lycan"} {
		for ai := 0; ai <= 3; ai++ {
			for _, runs := range []bool{false, true} {
				r := simulateFight(t, "creature", v, "Leon", ai, 45, 9, runs)
				t.Logf("%-11s ai %d runs=%v: idle %.1fs attacks %d first %.1fs closest %.1f moved %.0f m", v, ai, runs, r.idle, r.attacks, r.firstAtk, r.closest, r.moved)
				// What an easier bot waits between two attacks is part of the difficulty: over 90 simulated minutes the
				// longest wait was 3.0 s on Easy and 2.8 s on Medium. More than this is a creature that is stuck.
				if r.idle > [4]float64{4, 3.5, 2.5, 2.5}[ai] {
					t.Errorf("%s ai %d (victim runs=%v) stood doing nothing for %.1f s", v, ai, runs, r.idle)
				}
				if r.closest > 2.6 {
					t.Errorf("%s ai %d (victim runs=%v) never got on its victim: closest %.1f m", v, ai, runs, r.closest)
				}
				if r.attacks < 8 {
					t.Errorf("%s ai %d (victim runs=%v) attacked only %d times in 45 s", v, ai, runs, r.attacks)
				}
			}
		}
	}
}
