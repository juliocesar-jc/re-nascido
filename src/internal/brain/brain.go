// Package brain is the bots' behaviour in host mode: who to go after (target.go), positioning around them on the map's
// walkability grid, spreading out, line of sight, burst fire, dodge rolls, creature chase and catching up.
// Engine yaw convention: forward = (sin yaw, cos yaw) in (x, z).
package brain

import (
	"container/heap"
	"math"
	"math/rand/v2"
	"sort"
	"sync"
	"time"

	"renascido/internal/nav"
)

const (
	link        = 2.2 // m: trail points closer than this are connected (fallback graph)
	nodeGap     = 1.2 // m: min spacing of recorded trail points
	trailMax    = 900 // nodes before the fallback trail is trimmed
	trailKeep   = 600 // nodes kept after trimming
	roamRetry   = 0.5 // s between roam spot searches when none worked
	kiteBack    = 10  // m: inside this a survivor walks backwards from a creature, firing
	easyPause   = 2.2 // s: the longest an Easy bot waits between two bursts,
	mediumPause = 1.1 // and a Medium one

	banPruneEvery = 10 // s between prunes of expired trail bans
)

// Config is the bot behaviour (config/bot_script.json "usercmd_synth").
type Config struct {
	Speed, Near, Far, Catchup, Warp                             float64
	AimConeDeg, RollChance, DodgeCooldown, ShootRange, FireRate float64
	Burst                                                       [2]int
	BurstPause, Reaction                                        [2]float64
	TurnRate, Spread, MissChance, Spacing, RoamChance           float64
	Shoot                                                       bool
	// MoveShoot: keep walking a path while the gun is up (at AimSpeed) instead of stopping to shoot.
	MoveShoot bool
	AimSpeed  float64 // m/s while aiming
	// Lead: s of host movement to aim ahead of a moving host. AimTrack: how fast the aim follows its target (1/s).
	// Memory: s a bot stays alert after losing sight of the host, so it fires without a new reaction delay
	// when the host peeks again.
	Lead, AimTrack, Memory float64
	// SkillChance: 0..1, how readily bots use special moves and character skills.
	SkillChance float64
	// AILevel: 0 easy, 1 medium, 2 hard, 3 nightmare. It selects the advanced tactics and skill cadence.
	AILevel int
	// Own: the numbers are the player's own, so none of the limits that Easy and Medium put on them apply.
	Own bool
	// Tuned is what only the player's own difficulty sets. In ours it follows from AILevel, in the tables of
	// internal/bots.
	Tuned Tuned
}

// Tuned are the settings of the player's own difficulty that ours have no number for. Set tells them from none made.
type Tuned struct {
	Set                                     bool
	Arms, Capsules, ItemRange               float64 // chance of a special weapon and of a capsule in a life; m to an item
	Dodge, ReloadAt                         float64 // s between two dodges, rounds left at which it reloads in a lull
	Evade                                   float64 // chance of rolling away from a creature in its face
	Hunt, Gang, Grudge                      float64 // m closer a person counts than a bot, bots on one target, rage for each death to somebody
	Skill, Think, Combo, Rest, Speed, React float64 // as a creature: use of abilities 0..1, s before one, blows in a row, s of rest after them, part of its real speed, s to react
	Memory                                  float64 // as a creature: s it goes on after somebody out of sight (stickLost)
}

// Defaults match the panel and template smart defaults.
func Defaults() Config {
	return Config{Speed: 3.9, Near: 7, Far: 14, Catchup: 24, Warp: 150, AimConeDeg: 12, RollChance: 0.7,
		DodgeCooldown: 1.8, ShootRange: 28, FireRate: 8, Burst: [2]int{5, 10}, BurstPause: [2]float64{0.4, 1.0},
		Reaction: [2]float64{0.3, 0.7}, TurnRate: 7, Spread: 0.25, MissChance: 0.05, Spacing: 9, RoamChance: 0.3, Shoot: true,
		MoveShoot: true, AimSpeed: 1.8, Lead: 0.22, AimTrack: 24, Memory: 3, SkillChance: 0.85, AILevel: 2}
}

// FromMap overlays values from a JSON object.
func FromMap(m map[string]any) Config {
	c := Defaults()
	f := func(k string, dst *float64) {
		if v, ok := m[k].(float64); ok {
			*dst = v
		}
	}
	f("speed", &c.Speed)
	f("near", &c.Near)
	f("far", &c.Far)
	f("catchup", &c.Catchup)
	f("warp", &c.Warp)
	f("aim_cone_deg", &c.AimConeDeg)
	f("roll_chance", &c.RollChance)
	f("dodge_cooldown", &c.DodgeCooldown)
	f("shoot_range", &c.ShootRange)
	f("fire_rate", &c.FireRate)
	f("turn_rate", &c.TurnRate)
	f("spread", &c.Spread)
	f("miss_chance", &c.MissChance)
	f("spacing", &c.Spacing)
	f("roam_chance", &c.RoamChance)
	f("aim_speed", &c.AimSpeed)
	f("lead", &c.Lead)
	f("aim_track", &c.AimTrack)
	f("memory", &c.Memory)
	f("skill_chance", &c.SkillChance)
	if v, ok := m["ai_level"].(float64); ok {
		if v < 0 {
			v = 0
		}
		if v > 3 {
			v = 3
		}
		c.AILevel = int(v)
	}
	pair := func(k string) ([2]float64, bool) {
		a, ok := m[k].([]any)
		if !ok || len(a) < 2 {
			return [2]float64{}, false
		}
		x, ok1 := a[0].(float64)
		y, ok2 := a[1].(float64)
		return [2]float64{x, y}, ok1 && ok2
	}
	if p, ok := pair("burst"); ok {
		c.Burst = [2]int{int(p[0]), int(p[1])}
	}
	if p, ok := pair("burst_pause"); ok {
		c.BurstPause = p
	}
	if p, ok := pair("reaction"); ok {
		c.Reaction = p
	}
	if v, ok := m["shoot"].(bool); ok {
		c.Shoot = v
	}
	if v, ok := m["move_shoot"].(bool); ok {
		c.MoveShoot = v
	}
	c.Own, _ = m["own_level"].(bool)
	if _, made := m["bow_skill"].(float64); made && c.Own {
		t := &c.Tuned
		t.Set = true
		for k, dst := range map[string]*float64{"arms_chance": &t.Arms, "capsule_chance": &t.Capsules, "item_range": &t.ItemRange, "dodge_every": &t.Dodge, "reload_at": &t.ReloadAt, "evade_chance": &t.Evade, "hunt_people": &t.Hunt, "gang_size": &t.Gang, "grudge": &t.Grudge, "bow_skill": &t.Skill,
			"bow_think": &t.Think, "bow_combo": &t.Combo, "bow_rest": &t.Rest, "bow_speed": &t.Speed, "bow_reaction": &t.React, "bow_memory": &t.Memory} {
			f(k, dst)
		}
		c.DodgeCooldown = t.Dodge
	}
	return c
}

// Host is the state of the player the bot is after. (It was always the host once, hence the names around here.)
type Host struct {
	X, Y, Z, Yaw float64
	HasYaw       bool
}

// Action is what the bot does this tick.
type Action struct {
	Pos               *nav.Vec // nil: waiting for the body's real position
	Body, Look        float64
	Moving            bool
	MoveYaw           float64     // direction of travel (differs from Body while walking with the gun up)
	Aim               *[2]nav.Vec // (target point, ray start)
	Firing, Shot      bool
	Rolling, RollEdge bool
}

// team registry: every brain's position and goal, so bots spread out.
var (
	teamMu sync.Mutex
	team   = map[*Brain]teamEntry{}
	goals  = map[*Brain][2]float64{}
)

// Reset forgets the bots of an earlier server run.
func Reset() {
	teamMu.Lock()
	clear(team)
	clear(goals)
	clear(aims)
	clear(calls)
	clear(lonely)
	teamMu.Unlock()
}

type teamEntry struct {
	x, y, z, t float64
}

// Brain is one bot's behaviour state.
type Brain struct {
	c          Config
	Navs       *nav.Nav
	Map        *nav.Map
	Shooting   bool
	Melee      bool    // creature form: chase a survivor instead of keeping shooting distance
	MeleeSpeed float64 // m/s while chasing (0 = the survivor speed)
	MeleeStop  float64 // m from the target where the chase stops (0 = 1.2)
	chasing    bool
	Reloading  bool // set while the magazine reloads
	Rooted     bool // do not move this tick (full-body skill, creature attack animation)
	DodgeLock  bool // do not start a dodge/roll (an active skill would be cancelled)
	// Settling: the body is still turning into its new form and does not answer yet. That it stays behind the
	// commanded position says nothing about the ground in front of it.
	Settling bool
	// Push: walk straight at the goal even where the grid sees no way (a body that has been stuck for a while).
	Push bool
	// Errand is a spot to walk onto instead of going after somebody (a herb, a virus capsule, an ammo box).
	Errand *nav.Vec
	// KeepOff is the least distance the gun in hand is good for (an explosive one); 0 = no matter.
	KeepOff   float64
	WantClose bool // close in to melee/skill range before the target can escape (a close skill is ready)
	CloseDist float64
	// Stalk: sneak up on the target without firing (Hunk under Stealth, on the way to the blade). StalkBehind goes
	// round to the target's back instead of walking straight at it.
	Stalk, StalkBehind bool
	targetSince        float64 // when the current target was taken
	BurstCap           int     // when >0, cap the next burst to this many shots (low-magazine trigger discipline)
	State              string
	LOS                bool
	pos                *nav.Vec
	ground             *float64
	until              float64
	relocUntil         float64 // a move to another spot in the middle of a fight ends by then
	struckAt           float64 // last shot fired or blow thrown at the target
	restless           bool    // this tick it wants to be nearer or further, not where it stands
	path               []nav.Vec
	lastDodge          float64
	rollT0             *float64
	rollDir            float64
	rollOff            bool
	strafeTill         float64
	strafeDir          float64
	strafeOK           bool
	nextStrafe         float64
	burstLeft          int
	nextShot           float64
	nextBurst          float64
	moveYaw            float64
	body, y            *float64
	losT               float64
	seenSince          *float64
	lostAt             float64 // when line of sight was lost (0: in sight, or forgotten)
	stray              strayState
	hostPrev           *[4]float64 // last distinct target position (x, y, z) and when it was seen
	hostVel            nav.Vec     // smoothed target velocity, m/s
	lastHost           *[2]float64
	sawAt              float64
	lastSeen           nav.Vec
	graceUntil         float64
	aimOff             nav.Vec
	settle             int // bursts started since the target came into view: the aim steadies as they add up
	aimPt              *nav.Vec
	wasFiring          bool
	gunUp              bool // the gun was up last tick: walk at AimSpeed
	side               float64
	roamUntil          float64
	roamTry            float64
	nextPlan           float64
	nextPrune          float64
	mapT               float64
	blocked            float64
	dodgeRetry         float64
	now                float64
	// fallback trail graph
	nodes  []nav.Vec
	adj    []map[int]bool
	banned map[int]float64
	// who to go after: see target.go
	visit      visitState // see visit.go
	target     int
	targetKind Kind
	targetName string
	nextChoice float64
	seen       map[int]sighting
	threats    []Body
	hitSlot    int     // who hit this bot from somewhere it was not looking (noTarget: nobody)
	hitAt      float64 // when, and
	hurtAt     float64 // when it last lost health, whoever did it
	hitTurn    float64 // from when it turns to them
	slope      float64 // how steep the ground under the bot is (rise over run, eased)
	pinAt      nav.Vec // where the body was last seen to move to
	pinned     float64 // s it has been held there while asked to move
	slipLeft   float64 // s of stepping aside left,
	slipYaw    float64 // which way,
	slipSide   float64 // on which side,
	slipAt     float64 // when it last had to
	slips      int     // and how often in a row
	trailCut   bool    // the next trail point does not follow from the last one
	// persistent social state shared by all bodies this bot drives
	social     socialState
	rollTokens float64 // dodge stamina charges (regain one every rollRecharge seconds)
}

// New creates a brain.
func New(c Config, navs *nav.Nav) *Brain {
	teamMu.Lock()
	n := len(team)
	b := &Brain{c: c, Navs: navs, Shooting: c.Shoot, State: "search", lastDodge: -99, losT: -1,
		side: math.Mod(float64(n)*2.1, 2*math.Pi), mapT: -9, banned: map[int]float64{}, target: noTarget, hitSlot: noTarget, visit: visitState{slot: noTarget}, seen: map[int]sighting{},
		social: socialState{p: NeutralPersonality(), lastAttacker: noTarget}, rollTokens: 3}
	team[b] = teamEntry{t: -1e9}
	teamMu.Unlock()
	return b
}

// SetConfig changes how the bot behaves, its difficulty included, from the next tick on.
func (b *Brain) SetConfig(c Config) { b.c = c }

// Level is the difficulty the bot plays at.
func (b *Brain) Level() int { return b.c.AILevel }

// reaction is how long the bot takes to react, and memory how long it stays alert after losing sight of somebody.
func (b *Brain) reaction() (lo, hi float64) {
	if b.Melee && b.c.Tuned.Set {
		return b.c.Tuned.React, b.c.Tuned.React * 1.3
	}
	return b.c.Reaction[0], b.c.Reaction[1]
}

func (b *Brain) memory() float64 {
	if b.Melee && b.c.Tuned.Set {
		return b.c.Tuned.Memory
	}
	return b.c.Memory
}

// Noticed tells whether it sees its target and has had the time to react.
func (b *Brain) Noticed(now float64) bool { return b.LOS && b.seenSince != nil && now >= *b.seenSince }

// Interrupt stops whatever the body was doing (it has been staggered or thrown). The bot goes on afterwards from where
// the game leaves it, after the same one.
func (b *Brain) Interrupt() {
	b.pos, b.y, b.path, b.nextPlan = nil, nil, nil, 0
	b.rollT0, b.rollOff, b.strafeTill, b.relocUntil = nil, false, 0, 0
	b.burstLeft, b.wasFiring, b.gunUp, b.aimPt, b.Reloading = 0, false, false, nil, false
	b.blocked, b.pinned, b.slipLeft, b.chasing = 0, 0, 0, false
	b.stray.since = 0
	b.lastHost, b.hostPrev, b.hostVel = nil, nil, nav.Vec{} // it went on meanwhile, it did not come back to life elsewhere
}

// Struck notes that the bot has just thrown a blow at its target (shots note themselves).
func (b *Brain) Struck(now float64) { b.struckAt = now }

// Close removes the brain from the shared team registry; call it when a bot state is thrown away.
func (b *Brain) Close() {
	if b == nil {
		return
	}
	teamMu.Lock()
	delete(team, b)
	delete(goals, b)
	delete(aims, b)
	delete(calls, b)
	teamMu.Unlock()
}

// Reset forgets the body position and target tracking for a new body (death, transform or respawn). Grudges and
// mood stay with the bot, because it is the same person in another form.
func (b *Brain) Reset() {
	b.pos, b.y, b.path, b.Reloading = nil, nil, nil, false
	b.Rooted, b.DodgeLock, b.chasing = false, false, false
	b.WantClose, b.CloseDist, b.BurstCap, b.KeepOff = false, 0, 0, 0
	b.Stalk, b.StalkBehind, b.targetSince = false, false, 0
	b.Settling, b.Push, b.Errand = false, false, nil
	b.hitSlot, b.hitAt, b.hitTurn, b.hurtAt, b.slope = noTarget, 0, 0, 0, 0
	b.pinned, b.slipLeft, b.slips = 0, 0, 0
	b.visit = visitState{slot: noTarget}
	b.stray = strayState{}

	b.aimPt, b.rollT0, b.strafeTill, b.strafeOK, b.nextStrafe = nil, nil, 0, false, 0
	b.burstLeft, b.wasFiring, b.gunUp, b.blocked = 0, false, false, 0
	b.seenSince, b.lostAt, b.losT, b.LOS = nil, 0, -1, false
	b.sawAt, b.roamTry, b.nextPrune, b.dodgeRetry = 0, 0, 0, 0
	b.target, b.targetKind, b.targetName, b.nextChoice = noTarget, Survivor, "", 0
	b.seen, b.threats, b.graceUntil = map[int]sighting{}, nil, 0
	b.lastDodge, b.rollTokens = -99, 3
	b.social.lastAttacker, b.social.lastAttackerAt = noTarget, 0
	teamMu.Lock()
	delete(aims, b)
	delete(calls, b)
	teamMu.Unlock()
}

func wrap(a float64) float64 {
	a = math.Mod(a+math.Pi, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a - math.Pi
}

func yawTo(dx, dz float64) float64 { return math.Atan2(dx, dz) }

func uniform(a, b float64) float64 { return a + rand.Float64()*(b-a) }

func dist2(ax, az, bx, bz float64) float64 { return math.Hypot(ax-bx, az-bz) }

// ---- fallback trail graph

func (b *Brain) addNode(p nav.Vec) {
	if n := len(b.nodes); n > 0 && dist2(p[0], p[2], b.nodes[n-1][0], b.nodes[n-1][2]) < nodeGap {
		return
	}
	i := len(b.nodes)
	b.nodes = append(b.nodes, p)
	b.adj = append(b.adj, map[int]bool{})
	if i > 0 && !b.trailCut {
		b.adj[i][i-1], b.adj[i-1][i] = true, true
	}
	b.trailCut = false
	for j := max(0, i-400); j < i-1; j++ {
		q := b.nodes[j]
		if math.Abs(q[1]-p[1]) < 1 && dist2(q[0], q[2], p[0], p[2]) < link {
			b.adj[i][j], b.adj[j][i] = true, true
		}
	}
	if len(b.nodes) > trailMax {
		b.trimTrail()
	}
}

// trimTrail drops the oldest trail nodes and reindexes the graph, so a long match does not grow forever.
func (b *Brain) trimTrail() {
	drop := len(b.nodes) - trailKeep
	if drop <= 0 {
		return
	}
	nodes := make([]nav.Vec, trailKeep)
	copy(nodes, b.nodes[drop:])
	adj := make([]map[int]bool, trailKeep)
	for k := range adj {
		adj[k] = map[int]bool{}
	}
	for old, ns := range b.adj[drop:] {
		for j := range ns {
			if j >= drop {
				adj[old][j-drop] = true
			}
		}
	}
	banned := map[int]float64{}
	for old, u := range b.banned {
		if old >= drop && u >= b.now {
			banned[old-drop] = u
		}
	}
	b.nodes, b.adj, b.banned = nodes, adj, banned
}

func (b *Brain) nearest(x, z float64) int {
	best, bd := 0, math.Inf(1)
	for i, p := range b.nodes {
		if d := (p[0]-x)*(p[0]-x) + (p[2]-z)*(p[2]-z); d < bd {
			best, bd = i, d
		}
	}
	return best
}

func (b *Brain) ok(i int) bool { u, has := b.banned[i]; return !has || u < b.now }

type fItem struct {
	d float64
	n int
}
type fpq []fItem

func (h fpq) Len() int           { return len(h) }
func (h fpq) Less(i, j int) bool { return h[i].d < h[j].d }
func (h fpq) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *fpq) Push(x any)        { *h = append(*h, x.(fItem)) }
func (h *fpq) Pop() any          { o := *h; x := o[len(o)-1]; *h = o[:len(o)-1]; return x }

func (b *Brain) planTrail(goal int) []int {
	start, bd := -1, math.Inf(1)
	for i, p := range b.nodes {
		if !b.ok(i) {
			continue
		}
		if d := (p[0]-b.pos[0])*(p[0]-b.pos[0]) + (p[2]-b.pos[2])*(p[2]-b.pos[2]); d < bd {
			start, bd = i, d
		}
	}
	if start < 0 {
		start = b.nearest(b.pos[0], b.pos[2])
	}
	dist := map[int]float64{start: 0}
	prev := map[int]int{}
	h := &fpq{{0, start}}
	for h.Len() > 0 {
		it := heap.Pop(h).(fItem)
		if it.n == goal {
			break
		}
		if d, ok := dist[it.n]; ok && it.d > d {
			continue
		}
		for v := range b.adj[it.n] {
			if !b.ok(v) && v != goal {
				continue
			}
			p, q := b.nodes[it.n], b.nodes[v]
			nd := it.d + math.Sqrt((p[0]-q[0])*(p[0]-q[0])+(p[1]-q[1])*(p[1]-q[1])+(p[2]-q[2])*(p[2]-q[2]))
			if d, ok := dist[v]; !ok || nd < d {
				dist[v], prev[v] = nd, it.n
				heap.Push(h, fItem{nd, v})
			}
		}
	}
	if _, ok := dist[goal]; !ok {
		return []int{start}
	}
	path := []int{goal}
	for u := goal; u != start; {
		u = prev[u]
		path = append(path, u)
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path
}

func (b *Brain) plan(goal nav.Vec) []nav.Vec {
	if b.Map != nil {
		if p := b.Map.Path(*b.pos, goal); len(p) > 0 {
			return p
		}
	}
	if len(b.nodes) == 0 {
		return nil
	}
	var out []nav.Vec
	for _, i := range b.planTrail(b.nearest(goal[0], goal[2])) {
		out = append(out, b.nodes[i])
	}
	return out
}

// ring: how far from the target the bot wants to stand, how often it roams and its spacing from other bots.
func (b *Brain) ring() (near, far, roam, spacing float64) {
	if b.Melee {
		return 0.8, 2.2, 0, 1.5
	}
	return b.c.Near, b.c.Far, b.c.RoamChance, b.c.Spacing
}

func (b *Brain) pickSpot(hx, hz, hy float64) nav.Vec {
	if b.Map != nil {
		host := nav.Vec{hx, hy, hz}
		near, far, roamChance, spacing := b.ring()
		roam := rand.Float64() < roamChance && b.now > b.roamUntil+8
		if roam {
			b.roamUntil = b.now + uniform(12, 25)
		}
		rmin, rmax := near, far
		if roam {
			rmin, rmax = 18, 35
		}
		cs := b.Map.Spots(host, rmin, rmax, b.pos, 40)
		if len(cs) > 0 {
			if !roam {
				var good []nav.Vec
				for _, p := range cs {
					if b.Map.LOS(nav.Vec{p[0], p[1] + 1.4, p[2]}, nav.Vec{hx, hy + 1.4, hz}) {
						good = append(good, p)
					}
				}
				if len(good) > 0 {
					var same []nav.Vec
					for _, p := range good {
						if math.Abs(p[1]-hy) < otherFloorDY {
							same = append(same, p)
						}
					}
					if len(same) > 0 {
						good = same
					}
					cs = good
				}
			}
			teamMu.Lock()
			var mates [][2]float64
			for k, e := range team {
				if k != b && together(b.now, e.t) {
					mates = append(mates, [2]float64{e.x, e.z})
					if g, ok := goals[k]; ok {
						mates = append(mates, g)
					}
				}
			}
			teamMu.Unlock()
			middle := (rmin + rmax) / 2
			score := func(p nav.Vec) float64 {
				dT := dist2(p[0], p[2], hx, hz)
				sc := math.Abs(dT-middle) * 0.5                    // stay in the band, not at the edge
				sc += dist2(p[0], p[2], b.pos[0], b.pos[2]) * 0.15 // do not cross the whole map for a small gain
				for _, m := range mates {
					if dm := dist2(p[0], p[2], m[0], m[1]); dm < spacing {
						sc += (spacing - dm) * 8
					}
				}
				sc += math.Abs(wrap(math.Atan2(p[0]-hx, p[2]-hz)-b.side)) * 2.5
				return sc + uniform(0, 2)
			}
			best := 0
			bestScore := math.Inf(1)
			for i, p := range cs {
				if s := score(p); s < bestScore {
					best, bestScore = i, s
				}
			}
			teamMu.Lock()
			goals[b] = [2]float64{cs[best][0], cs[best][2]}
			teamMu.Unlock()
			return cs[best]
		}
		return *b.pos
	}
	near, far, _, _ := b.ring()
	var cands []int
	for i, p := range b.nodes {
		if d := dist2(p[0], p[2], hx, hz); d >= near && d <= far {
			cands = append(cands, i)
		}
	}
	if len(cands) == 0 {
		for i := max(0, len(b.nodes)-30); i < len(b.nodes); i++ {
			cands = append(cands, i)
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		pi, pj := b.nodes[cands[i]], b.nodes[cands[j]]
		return dist2(pi[0], pi[2], b.pos[0], b.pos[2]) < dist2(pj[0], pj[2], b.pos[0], b.pos[2])
	})
	n := max(3, len(cands)/3)
	if n > len(cands) {
		n = len(cands)
	}
	if n == 0 {
		return *b.pos
	}
	return b.nodes[cands[rand.IntN(n)]]
}

// pickCover finds a reachable spot near the bot that has no grid line of sight to the target, preferring the bot's
// floor and a spot not too close to the target.
func (b *Brain) pickCover(hx, hy, hz float64) (nav.Vec, bool) {
	if b.Map == nil || b.pos == nil {
		return nav.Vec{}, false
	}
	spots := b.Map.Spots(*b.pos, 2.5, 12, b.pos, 40)
	if len(spots) == 0 {
		return nav.Vec{}, false
	}
	target := nav.Vec{hx, hy + eyeHeight, hz}
	near := math.Max(2, b.c.Near)
	var best nav.Vec
	bestScore := math.Inf(1)
	for _, p := range spots {
		if b.Map.LOS(nav.Vec{p[0], p[1] + eyeHeight, p[2]}, target) {
			continue
		}
		sc := dist2(p[0], p[2], b.pos[0], b.pos[2]) * 0.5
		if dT := dist2(p[0], p[2], hx, hz); dT < near {
			sc += (near - dT) * 4 // not too close to the target
		}
		if math.Abs(p[1]-b.pos[1]) >= otherFloorDY {
			sc += floorCost // prefer the bot's floor
		}
		if sc < bestScore {
			best, bestScore = p, sc
		}
	}
	if math.IsInf(bestScore, 1) {
		return nav.Vec{}, false
	}
	return best, true
}

func (b *Brain) stepTo(x, z, dt, speed float64) bool {
	if b.slipLeft > 0 && b.rollT0 == nil {
		b.slipLeft -= dt
		b.moveYaw = b.slipYaw
		b.pos[0] += math.Sin(b.slipYaw) * speed * dt
		b.pos[2] += math.Cos(b.slipYaw) * speed * dt
		return false
	}
	dx, dz := x-b.pos[0], z-b.pos[2]
	d := math.Hypot(dx, dz)
	if d < 1e-6 {
		return true
	}
	b.moveYaw = yawTo(dx, dz)
	speed *= b.climb(dt)
	k := math.Min(1, speed*dt/d)
	b.pos[0] += dx * k
	b.pos[2] += dz * k
	return d <= speed*dt+0.05
}

// climb is the part of its speed a body keeps along the ground on stairs and ramps: it covers the slope at its pace,
// not the map seen from above. At full speed the feet could not keep up, and the body slid over the steps.
func (b *Brain) climb(dt float64) float64 {
	if b.Map == nil || b.rollT0 != nil {
		return 1
	}
	const ahead = 0.6
	rise := 0.0
	fx, fz := math.Sin(b.moveYaw)*ahead, math.Cos(b.moveYaw)*ahead
	hi, ok1 := b.Map.FloorY(nav.Vec{b.pos[0] + fx, b.pos[1], b.pos[2] + fz})
	lo, ok2 := b.Map.FloorY(nav.Vec{b.pos[0] - fx, b.pos[1], b.pos[2] - fz})
	if ok1 && ok2 {
		rise = math.Min(1.2, math.Abs(hi-lo)/(2*ahead))
	}
	b.slope += (rise - b.slope) * math.Min(1, 6*dt)
	return math.Max(0.6, 1/math.Sqrt(1+b.slope*b.slope))
}

// unpin gets a survivor's body off a corner. The grid lets a path graze a door frame that the body cannot pass: it
// stays put within a metre of where the bot wants it, which is too close to count as a wall ahead, and the bot
// pushed on for seconds. A body that has not moved while it is asked to steps aside, then goes on.
func (b *Brain) unpin(now, dt, gap float64, body nav.Vec) {
	if b.Melee || b.Rooted || b.rollT0 != nil {
		b.pinned = 0
		return
	}
	if dist2(body[0], body[2], b.pinAt[0], b.pinAt[2]) > 0.25 {
		b.pinAt, b.pinned = body, 0
		return
	}
	if gap < 0.3 {
		b.pinned = math.Max(0, b.pinned-dt)
		return
	}
	if b.pinned += dt; b.pinned < 0.5 {
		return
	}
	if now-b.slipAt > 5 {
		b.slips = 0
	}
	b.slips++
	push := yawTo(b.pos[0]-body[0], b.pos[2]-body[2])
	side := b.slipSide
	if side == 0 || b.slips%2 == 0 {
		side = -side // the other way round this time
		if side == 0 {
			side = 1
		}
	}
	b.pos[0], b.pos[2] = body[0], body[2]
	b.slipYaw = wrap(push + math.Pi)
	for _, off := range []float64{1.6 * side, -1.6 * side, 2.3 * side, -2.3 * side} {
		yaw := wrap(push + off)
		if b.Map == nil || b.Map.Walkable(body, nav.Vec{body[0] + math.Sin(yaw)*0.9, body[1], body[2] + math.Cos(yaw)*0.9}) {
			b.slipYaw = yaw
			break
		}
	}
	b.slipSide, b.slipAt, b.slipLeft = side, now, 0.25+0.1*math.Min(4, float64(b.slips))
	b.pinned, b.blocked, b.path, b.nextPlan, b.strafeTill = 0, 0, nil, 0, 0
}

func (b *Brain) followPath(dt, speed float64) bool {
	for len(b.path) > 0 {
		n := b.path[0]
		if b.stepTo(n[0], n[2], dt, speed) {
			b.path = b.path[1:]
			continue
		}
		return true
	}
	return false
}

func (b *Brain) safeDir(yaw float64) bool {
	if b.Map != nil {
		to := nav.Vec{b.pos[0] + math.Sin(yaw)*2.5, b.pos[1], b.pos[2] + math.Cos(yaw)*2.5}
		return b.Map.Walkable(*b.pos, to)
	}
	for i := max(0, len(b.nodes)-300); i < len(b.nodes); i++ {
		p := b.nodes[i]
		dx, dz := p[0]-b.pos[0], p[2]-b.pos[2]
		if d := math.Hypot(dx, dz); d > 1 && d < 3.5 && math.Abs(wrap(yawTo(dx, dz)-yaw)) < 0.6 {
			return true
		}
	}
	return false
}

// sideDir picks a safe direction perpendicular to the line to the target, left or right at random.
func (b *Brain) sideDir(base float64) (float64, bool) {
	l, r := wrap(base-math.Pi/2), wrap(base+math.Pi/2)
	if rand.IntN(2) == 0 {
		l, r = r, l
	}
	if b.safeDir(l) {
		return l, true
	}
	if b.safeDir(r) {
		return r, true
	}
	return 0, false
}

func (b *Brain) lineOfSight(hx, hy, hz float64) bool {
	if b.Map != nil {
		return b.Map.LOS(nav.Vec{b.pos[0], b.pos[1] + 1.4, b.pos[2]}, nav.Vec{hx, hy + 1.4, hz})
	}
	x0, z0, y0 := b.pos[0], b.pos[2], b.pos[1]
	d := math.Hypot(hx-x0, hz-z0)
	n := max(1, int(d))
	recent := b.nodes[max(0, len(b.nodes)-500):]
	for i := 1; i < n; i++ {
		t := float64(i) / float64(n)
		x, z, y := x0+(hx-x0)*t, z0+(hz-z0)*t, y0+(hy-y0)*t
		found := false
		for _, p := range recent {
			if (p[0]-x)*(p[0]-x)+(p[2]-z)*(p[2]-z) < 4 && math.Abs(p[1]-y) < 2 {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func clampf(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// trackHost keeps a smoothed estimate of the target's velocity. The target position arrives less often than the
// bot ticks, so the velocity is measured between distinct positions; a jump (respawn) resets it.
func (b *Brain) trackHost(now, hx, hy, hz float64) {
	p := b.hostPrev
	if p == nil || dist2(hx, hz, p[0], p[2]) > 15 {
		b.hostPrev, b.hostVel = &[4]float64{hx, hy, hz, now}, nav.Vec{}
		return
	}
	el := now - p[3]
	if hx == p[0] && hz == p[2] {
		if el > 0.3 { // no new position for a while: the target stood still
			b.hostVel, p[3] = nav.Vec{}, now
		}
		return
	}
	if el <= 0 {
		return
	}
	vx, vz := (hx-p[0])/el, (hz-p[2])/el
	if sp := math.Hypot(vx, vz); sp > 7 { // faster than a survivor runs: clamp
		vx, vz = vx*7/sp, vz*7/sp
	}
	b.hostVel[0] += (vx - b.hostVel[0]) * 0.5
	b.hostVel[2] += (vz - b.hostVel[2]) * 0.5
	b.hostPrev = &[4]float64{hx, hy, hz, now}
}

// fullLead is the `lead` setting of the best difficulty: the one that makes up for all of the delay.
const (
	pressureWalk = 5.0 // m before the reach of its close-range skill where a bot starts stopping for bursts on its way in
	kiteRun      = 4.5 // m: with a creature this close a survivor only runs
	restlessMove = 0.7 // s a bot that is closing in or backing off runs between two bursts
	jogTurn      = 16  // rad/s a running body turns to its direction of travel
	fullLead     = 0.29
	shotDelay    = 0.03 // s from the bot's command to the host casting the ray
)

// leadTime is how far ahead of the target's last known position the bot aims, in seconds. Guns here hit the instant
// they fire, so the only thing to make up for is how old the bot's picture of the target is: the position is read
// from the game every 100 ms and the shot takes a moment to reach the host. A perfect player leads by exactly
// that; `lead` (0..fullLead) says how much of it this bot manages, so the weaker ones trail behind a runner.
// Leading by the setting itself, up to 0.29 s, put the aim 1.4 m in front of anyone running: only people standing
// still got hit, at every difficulty, and the better the bot the worse it missed.
func (b *Brain) leadTime(now, lead float64) float64 {
	age := 0.05
	if b.hostPrev != nil {
		age = math.Max(0, math.Min(0.15, now-b.hostPrev[3]))
	}
	return (age + shotDelay) * math.Max(0, math.Min(1.1, lead/fullLead))
}

// place keeps the bot at its real position when the game reports one, detects being blocked by a prop and sets the
// floor height. false = the body has no position yet.
func (b *Brain) place(now, dt float64, resolved *nav.Vec) bool {
	if b.pos != nil {
		teamMu.Lock()
		team[b] = teamEntry{b.pos[0], b.pos[1], b.pos[2], now}
		teamMu.Unlock()
	}
	if b.pos == nil {
		if resolved == nil {
			return false
		}
		p := *resolved
		b.pos = &p
	}
	if resolved != nil {
		gap := math.Hypot(b.pos[0]-resolved[0], b.pos[2]-resolved[2])
		if b.Rooted && gap > 0.8 {
			// The host moved our body during a dash/leap full-body skill even though we asked it to stay put.
			// Follow the real body instead of fighting it with corrective commands.
			b.pos[0], b.pos[2] = resolved[0], resolved[2]
			y := resolved[1]
			b.y = &y
			b.path, b.blocked, b.strafeTill = nil, 0, 0
			gap = 0
		}
		if b.Settling && gap > 0.6 {
			// Blocking the ground ahead here, once every third of a second, walled the new body in: by the time it
			// could walk the grid had no way out, and it stood where it was born.
			b.pos[0], b.pos[2] = resolved[0], resolved[2]
			b.path, b.blocked, b.nextPlan = nil, 0, 0
			gap = 0
		}
		b.unpin(now, dt, gap, *resolved)
		if gap > 1 {
			b.blocked += dt
		} else {
			b.blocked = 0
		}
		if b.blocked > 0.35 || gap > 4 {
			p := *resolved
			b.pos = &p
			ax, az := resolved[0]+math.Sin(b.moveYaw)*0.6, resolved[2]+math.Cos(b.moveYaw)*0.6
			if b.Map != nil {
				b.Map.Block(ax, az, 20*time.Second)
			} else if len(b.nodes) > 0 {
				b.banned[b.nearest(ax, az)] = now + 20
			}
			b.path, b.blocked, b.strafeTill, b.nextPlan = nil, 0, 0, 0
		}
		if b.y == nil {
			y := resolved[1]
			b.y = &y
		} else {
			*b.y += clampf(resolved[1]-*b.y, -3*dt, 3*dt)
		}
	}
	b.standing(now, resolved)
	return true
}

func (b *Brain) updateHeight(dt float64, resolved *nav.Vec, hy float64) {
	switch {
	case resolved != nil:
		b.pos[1] = *b.y
	case b.Map != nil:
		if fy, ok := b.Map.FloorY(*b.pos); ok {
			if b.y == nil {
				b.y = &fy
			} else {
				*b.y += clampf(fy-*b.y, -3*dt, 3*dt)
			}
			b.pos[1] = *b.y
		}
	case len(b.nodes) > 0:
		near := b.nodes[b.nearest(b.pos[0], b.pos[2])]
		ty := hy
		if b.ground != nil {
			ty = *b.ground
		}
		if dist2(near[0], near[2], b.pos[0], b.pos[2]) < 2.5 {
			ty = near[1]
		}
		if b.y == nil {
			b.y = &ty
		} else {
			*b.y += clampf(ty-*b.y, -2*dt, 2*dt)
		}
		b.pos[1] = *b.y
	}
}

func (b *Brain) turn(dt, want float64) float64 {
	if b.body == nil {
		b.body = &want
	} else {
		*b.body = wrap(*b.body + clampf(wrap(want-*b.body), -b.c.TurnRate*dt, b.c.TurnRate*dt))
	}
	return *b.body
}

// Reach is how far the bot would walk to a point (false: there is no way there on its map).
func (b *Brain) Reach(p nav.Vec) (float64, bool) {
	if b.pos == nil {
		return 0, false
	}
	d := dist2(b.pos[0], b.pos[2], p[0], p[2])
	if b.Map == nil || d < 1.5 {
		return d, math.Abs(p[1]-b.pos[1]) < 2
	}
	path := b.Map.Path(*b.pos, p)
	if len(path) == 0 {
		return 0, false
	}
	end := path[len(path)-1]
	if dist2(end[0], end[2], p[0], p[2]) > 1.5 {
		return 0, false
	}
	n, at := 0.0, *b.pos
	for _, q := range path {
		n += dist2(at[0], at[2], q[0], q[2])
		at = q
	}
	return n, true
}

// runErrand walks to the errand and onto its exact spot: things are picked up by walking over them.
func (b *Brain) runErrand(now, dt float64) bool {
	g := *b.Errand
	b.State = "errand"
	if dist2(b.pos[0], b.pos[2], g[0], g[2]) < 1.6 {
		b.path = nil
		if dist2(b.pos[0], b.pos[2], g[0], g[2]) < 0.15 {
			return false
		}
		b.stepTo(g[0], g[2], dt, b.c.Speed)
		return true
	}
	if now >= b.nextPlan || len(b.path) == 0 {
		b.nextPlan = now + 0.6
		b.path = b.plan(g)
	}
	return b.followPath(dt, b.c.Speed)
}

// Roam is the behaviour when there is nobody to go after: walk around reachable spots and look about, so the bot
// never freezes in place.
func (b *Brain) Roam(now, dt float64, resolved *nav.Vec) Action {
	var a Action
	b.now = now
	if b.pos != nil {
		teamMu.Lock()
		team[b] = teamEntry{b.pos[0], b.pos[1], b.pos[2], now}
		teamMu.Unlock()
	}
	if now-b.mapT > 1 && b.Navs != nil {
		b.mapT = now
		if ref := b.pos; ref != nil {
			if m := b.Navs.MapAt(*ref); m != nil { // else it is where the grid has no floor: the map is still the same
				b.Map = m
			}
		} else if resolved != nil {
			b.Map = b.Navs.MapAt(*resolved)
		}
	}
	if !b.place(now, dt, resolved) {
		return a
	}
	b.burstLeft, b.aimPt, b.wasFiring, b.gunUp = 0, nil, false, false
	b.rollT0, b.strafeTill, b.State = nil, 0, "search"
	errand := b.Errand != nil && !b.Melee && !b.Rooted
	if !errand && !b.Rooted && (len(b.path) == 0 || now > b.roamUntil) {
		if now >= b.roamTry {
			var goal nav.Vec
			found := false
			if b.Map != nil {
				spots := b.Map.Spots(*b.pos, 5, 24, b.pos, 10)
				if len(spots) > 0 {
					goal, found = spots[rand.IntN(len(spots))], true
				}
			}
			if !found && len(b.nodes) > 0 {
				goal, found = b.nodes[rand.IntN(len(b.nodes))], true
			}
			if found {
				if p := b.plan(goal); len(p) > 0 {
					b.path = p
					b.roamUntil = now + uniform(4, 9)
				} else {
					b.path, b.roamUntil = nil, 0
					b.roamTry = now + roamRetry
				}
			} else {
				b.path, b.roamUntil = nil, 0
				b.roamTry = now + roamRetry
			}
		}
	}
	speed, started := b.c.Speed, *b.pos
	moving := false
	if b.Melee && b.MeleeSpeed > 0 {
		speed = b.MeleeSpeed
	}
	if errand {
		moving, b.roamUntil = b.runErrand(now, dt), 0
	} else if !b.Rooted && len(b.path) > 0 {
		moving = b.followPath(dt, speed)
		if !moving {
			b.path, b.roamUntil = nil, 0
		}
	}
	moving = b.backToTheMap(now, dt, speed, started, moving)
	if !moving && b.Push && !b.Rooted {
		b.stepTo(b.pos[0]+math.Sin(b.moveYaw), b.pos[2]+math.Cos(b.moveYaw), dt, speed)
		moving = true
	}
	b.updateHeight(dt, resolved, b.pos[1])
	want := b.moveYaw
	if !moving {
		want = wrap(b.moveYaw + math.Sin(now*1.1+b.side)*0.9) // look around, without drifting the travel heading
	}
	body := b.turn(dt, want)
	p := *b.pos
	a.Pos, a.Body, a.Look, a.Moving, a.MoveYaw = &p, body, want, moving, b.moveYaw
	return a
}

// Step advances one tick. resolved is the bot's position as the host simulates it (nil if unknown): the host
// runs collision for remote players, so a growing gap to the commanded position means the bot hit something.
func (b *Brain) Step(now, dt float64, h Host, resolved *nav.Vec) Action {
	var a Action
	b.now = now
	hx, hy, hz := h.X, h.Y, h.Z
	b.addNode(nav.Vec{hx, hy, hz})
	if now >= b.nextPrune {
		b.nextPrune = now + banPruneEvery
		for i, u := range b.banned {
			if u < now {
				delete(b.banned, i)
			}
		}
	}
	if now-b.mapT > 1 && b.Navs != nil {
		b.mapT = now
		if m := b.Navs.MapAt(nav.Vec{hx, hy, hz}); m != nil {
			b.Map = m
		} else { // the target is where the grid has no floor
			for _, p := range []*nav.Vec{b.pos, resolved} {
				if p != nil && m == nil {
					m = b.Navs.MapAt(*p)
				}
			}
			if m != nil {
				b.Map = m
			}
		}
	}
	if !b.place(now, dt, resolved) {
		return a
	}
	started := *b.pos
	dist := math.Hypot(hx-b.pos[0], hz-b.pos[2])
	if dist > b.c.Warp {
		p := b.pickSpot(hx, hz, hy)
		b.pos, b.path = &p, nil
		dist, started = math.Hypot(hx-b.pos[0], hz-b.pos[2]), p
	}

	// vision and alertness
	if b.losT < 0 || now-b.losT > 0.15 {
		b.losT = now
		lim := b.c.ShootRange
		if b.Melee {
			lim = math.Max(lim, 35)
		}
		b.LOS = dist < lim && b.lineOfSight(hx, hy, hz)
	}
	if b.LOS {
		b.lostAt, b.sawAt, b.lastSeen = 0, now, nav.Vec{hx, hy, hz}
		if b.seenSince == nil {
			lo, hi := b.reaction()
			p := b.social.p
			mood := 1 - 0.18*(p.Impulse-0.5) - 0.12*(p.Patience-0.5) - 0.18*math.Min(1, b.RageAt(b.target))
			mood = math.Max(0.55, math.Min(1.3, mood))
			s := now + uniform(lo, hi)*mood*b.surprise(now, hx, hz, dist)*b.quick()
			b.seenSince = &s
			b.settle = 0
		}
	} else if b.seenSince != nil {
		if b.lostAt == 0 {
			b.lostAt = now
		}
		if now-b.lostAt > b.memory() {
			b.seenSince, b.lostAt = nil, 0
		}
	}
	if b.lastHost != nil && dist2(hx, hz, b.lastHost[0], b.lastHost[1]) > respawnJump {
		if b.targetKind == Survivor {
			b.graceUntil = now + graceTime
		}
		b.seenSince = nil
	}
	b.lastHost = &[2]float64{hx, hz}
	b.trackHost(now, hx, hy, hz)

	look := yawTo(hx-b.pos[0], hz-b.pos[2])
	aimedAt, closestAim := b.scanThreats(now, h)
	// A bot shoots with its feet planted and moves at a run with the gun down: those are the stances captured from a
	// real player. Walking with the gun up, firing or not, is not one of them, and showed in matches as bodies that
	// slid over the ground. plant: this tick it has a burst to fire, so it stands.
	speed := b.c.Speed
	relocating := now < b.relocUntil && len(b.path) > 0
	plant := b.Shooting && !b.Melee && b.LOS && b.seenSince != nil && now >= *b.seenSince && now >= b.graceUntil &&
		!b.Reloading && !relocating && (b.burstLeft > 0 || now > b.nextBurst)
	b.restless = false
	moving := false
	holdFire := false // this tick the gun stays down: sneaking up under Stealth

	persona := b.social.p
	// Dodging: when someone points a weapon/claw this way, roll or strafe sideways. Rolls spend one of three
	// stamina charges, which recharge over time; a roll prefers a nearby cover direction when the map allows.
	if b.rollTokens < 3 {
		b.rollTokens = math.Min(3, b.rollTokens+dt/1.25)
	}
	// A far-off bot pointing a gun at us is not a reason to roll every cooldown; react to real nearby pressure.
	// Cautious/patient moods dodge a bit more deliberately, impulsive/cunning ones are quicker to roll.
	dodgeCD := b.c.DodgeCooldown * (1 + 0.25*(0.5-persona.Cunning) + 0.15*(persona.Patience-0.5))
	calm := b.tier() == 0 && !b.c.Own // a beginner does not answer every aim with a dodge
	if calm {
		dodgeCD *= 2.4
	}
	if dodgeCD < 0.35 {
		dodgeCD = 0.35
	}
	if aimedAt && closestAim <= 24 && !b.Melee && !b.Reloading && !b.DodgeLock && now-b.lastDodge > dodgeCD && now >= b.dodgeRetry && b.rollT0 == nil {
		base := yawTo(hx-b.pos[0], hz-b.pos[2])
		if s, ok := b.sideDir(base); ok {
			b.lastDodge = now
			b.burstLeft, b.wasFiring = 0, false
			chance := math.Min(1, b.c.RollChance*(0.8+0.4*persona.Cunning))
			if calm {
				chance *= 0.5
			}
			roll := rand.Float64() < chance
			if roll && b.rollTokens >= 1 {
				if b.Map != nil {
					if c, ok := b.pickCover(hx, hz, hy); ok {
						distance := dist2(b.pos[0], b.pos[2], c[0], c[2])
						if dir := yawTo(c[0]-b.pos[0], c[2]-b.pos[2]); distance > 0.8 && distance < 6 && b.safeDir(dir) {
							s = dir // roll toward cover instead of just sideways
						}
					}
				}
				b.rollTokens--
				t := now
				b.rollT0, b.rollDir, b.rollOff = &t, s, false
				a.RollEdge = true
			} else {
				b.strafeTill, b.strafeDir, b.strafeOK = now+uniform(0.4, 0.9), s, true
			}
		} else {
			b.dodgeRetry = now + 0.3 // boxed in: try again shortly without spending the cooldown
		}
	}

	// A creature in a survivor's face: roll out of its reach, the way a person does. One try per dodge cooldown; the
	// lower tiers miss the moment more often.
	if !b.Melee && b.targetKind == Creature && dist < 3.0 && !b.Rooted && !b.Reloading && !b.DodgeLock && b.rollT0 == nil &&
		b.rollTokens >= 1 && now-b.lastDodge > dodgeCD*0.7 {
		b.lastDodge = now
		chance := [4]float64{0.2, 0.4, 0.6, 0.94}[b.tier()]
		if calm {
			chance = 0.1
		}
		if b.c.Tuned.Set {
			chance = b.c.Tuned.Evade
		}
		if rand.Float64() < chance {
			away := wrap(look + math.Pi)
			for _, off := range []float64{0, -.7, .7, -1.3, 1.3} {
				if d := wrap(away + off); b.safeDir(d) {
					b.rollTokens--
					t := now
					b.rollT0, b.rollDir, b.rollOff = &t, d, false
					b.burstLeft, b.wasFiring = 0, false
					a.RollEdge = true
					break
				}
			}
		}
	}
	if b.Rooted {
		// Full-body survivor skills and creature attack animations own the body this tick. Keep the path for
		// after the action instead of fighting the animation with movement commands.
		b.State, moving = "skill", false
	} else {
		switch {
		case b.Melee:
			// creatures chase survivors relentlessly, stopping only within striking distance
			b.rollT0, b.strafeTill, b.State = nil, 0, "chase"
			stop := b.MeleeStop
			if stop <= 0 {
				stop = 1.2
			}
			// Hysteresis keeps the walk from starting/stopping every tick at the stop boundary (which made the
			// gait phase flip between start and stop and looked like the creature was shaking in place).
			if b.chasing {
				if dist <= stop-0.10 {
					b.chasing, b.path = false, nil
				}
			} else if dist > stop+0.35 {
				b.chasing = true
			}
			if b.chasing {
				if now >= b.nextPlan || len(b.path) == 0 {
					b.nextPlan = now + 0.25
					goal := nav.Vec{hx, hy, hz}
					if dist > stop+2 && b.MeleeSpeed > 0 {
						leadT := math.Min(0.65, dist/b.MeleeSpeed)
						goal[0] += b.hostVel[0] * leadT
						goal[2] += b.hostVel[2] * leadT
					}
					b.path = b.plan(goal)
					if len(b.path) == 0 {
						b.path = b.plan(nav.Vec{hx, hy, hz})
					}
				}
				if b.MeleeSpeed > 0 {
					speed = b.MeleeSpeed
				}
				moving = b.followPath(dt, speed)
				if !moving { // unreachable by the grid: try walking straight at the target
					if b.Push || b.safeDir(look) {
						b.stepTo(b.pos[0]+math.Sin(look), b.pos[2]+math.Cos(look), dt, speed)
						moving = true
					}
				}
			} else {
				b.path = nil
			}
		case b.rollT0 != nil:
			t := now - *b.rollT0
			if t <= 0.5 {
				b.stepTo(b.pos[0]+math.Sin(b.rollDir), b.pos[2]+math.Cos(b.rollDir), dt, 5)
				a.Rolling, moving = t <= 0.2, true
				if t > 0.2 && !b.rollOff {
					b.rollOff, a.RollEdge = true, true
				}
			} else {
				b.rollT0, b.path = nil, nil
			}
		case now < b.strafeTill:
			// a sidestep at a run, gun down: firing at that pace slides the body over the ground
			b.stepTo(b.pos[0]+math.Sin(b.strafeDir), b.pos[2]+math.Cos(b.strafeDir), dt, b.c.Speed)
			moving, b.path, b.State, holdFire = true, nil, "dodge", true
			b.moveYaw = b.strafeDir
		case b.Reloading:
			// reloading: get behind cover instead of standing in the open
			b.State = "reload"
			if !b.LOS && dist >= b.c.Near {
				b.path = nil // already hidden and far enough: hold position until the reload ends
			} else {
				arrived := false
				if b.Map != nil {
					if now >= b.nextPlan {
						b.nextPlan = now + uniform(0.4, 0.8)
						b.path = nil
						if c, ok := b.pickCover(hx, hy, hz); ok {
							b.path = b.plan(c)
						}
					}
					if before := len(b.path); before > 0 {
						moving = b.followPath(dt, b.c.Speed)
						if !moving && len(b.path) == 0 {
							arrived = true // reached the cover spot
						}
					}
				}
				if !moving && !arrived {
					// no cover available: back away from the target
					b.path = nil
					away := wrap(look + math.Pi)
					for _, off := range []float64{0, -.7, .7, -1.4, 1.4} {
						d := wrap(away + off)
						if b.safeDir(d) {
							b.stepTo(b.pos[0]+math.Sin(d), b.pos[2]+math.Cos(d), dt, b.c.Speed)
							b.moveYaw, moving = d, true
							break
						}
					}
				}
			}
		case b.Stalk:
			// Unseen under Stealth: no shots, straight to the target's back (or at it, for the tiers that sneak
			// badly), and stop within reach of the blade.
			b.State, holdFire = "stalk", true
			goal := nav.Vec{hx, hy, hz}
			reach := b.CloseDist
			if reach <= 0 {
				reach = 2.3
			}
			inFront := false
			if b.StalkBehind && h.HasYaw {
				// A point behind the target and to the side the bot is already on, so the way there goes round
				// the target instead of through it.
				fx, fz := math.Sin(h.Yaw), math.Cos(h.Yaw)
				rx, rz := b.pos[0]-hx, b.pos[2]-hz
				side := 1.0
				if rx*fz-rz*fx < 0 {
					side = -1
				}
				goal[0] += -fx*1.3 + fz*side*1.2
				goal[2] += -fz*1.3 - fx*side*1.2
				inFront = (rx*fx+rz*fz)/math.Max(dist, 0.01) > 0.2 && dist2(b.pos[0], b.pos[2], goal[0], goal[2]) > 0.8
			}
			if dist > reach || inFront {
				if now >= b.nextPlan || len(b.path) == 0 {
					b.nextPlan = now + 0.3
					if b.path = b.plan(goal); len(b.path) == 0 {
						b.path = b.plan(nav.Vec{hx, hy, hz})
					}
				}
				speed = b.c.Speed
				moving = b.followPath(dt, speed)
				if !moving && b.safeDir(look) {
					b.stepTo(b.pos[0]+math.Sin(look), b.pos[2]+math.Cos(look), dt, speed)
					b.moveYaw, moving = look, true
				}
			} else {
				b.path = nil
			}
		case b.Errand != nil && (b.targetKind != Creature || dist > kiteRun):
			// Nobody is on this bot: it goes for something it needs, gun down, and comes back to the hunt after.
			holdFire = true
			moving = b.runErrand(now, dt)
		case b.targetKind == Creature && dist < kiteBack:
			// Against a creature a survivor keeps its distance: it walks backwards and to one side with the gun
			// up, firing all the way. Cornered, it stands and shoots.
			b.State, b.path, b.restless = "kite", nil, true
			if plant && dist > kiteRun {
				break // far enough for a burst: it stops and fires, then runs again
			}
			away, sgn := wrap(look+math.Pi), 1.0
			if math.Sin(b.side) < 0 {
				sgn = -1
			}
			for _, off := range []float64{.35, -.35, .9, -.9, 1.4, -1.4} {
				if d := wrap(away + off*sgn); b.safeDir(d) {
					b.stepTo(b.pos[0]+math.Sin(d), b.pos[2]+math.Cos(d), dt, speed)
					b.moveYaw, moving = d, true
					break
				}
			}
		default:
			visible := b.LOS && b.seenSince != nil
			if visible {
				near, far := b.c.Near, b.c.Far
				// Moods and difficulty push the preferred fight band: aggressive/hot/vengeful bots close in, patient
				// and cautious ones hold distance; harder tiers are a little more proactive without changing speed.
				push := 1 - 0.045*float64(b.c.AILevel)
				push *= 1 - 0.26*(persona.Aggression-0.5) + 0.18*(persona.Patience-0.5)
				push *= 1 - 0.10*math.Min(1, b.RageAt(b.target))
				push = math.Max(0.62, math.Min(1.22, push))
				near *= push
				far *= push
				if b.KeepOff > 0 {
					near, far = math.Max(near, b.KeepOff*1.7), math.Max(far, b.KeepOff*2.6)
				}
				if near < 2 {
					near = 2
				}
				if far < near+1 {
					far = near + 1
				}
				approach := far * 1.15
				if b.c.Catchup > 0 {
					approach = math.Min(approach, b.c.Catchup)
				}
				sprint := b.c.Catchup > 0 && dist > b.c.Catchup
				b.restless = dist < near*0.65 || dist > approach || (b.WantClose && dist > b.CloseDist)
				if plant && !sprint && !(b.WantClose && dist > b.CloseDist+pressureWalk) {
					b.State, moving = "fight", false // feet planted for the burst
				} else if sprint {
					// too far to fight: run at the target with the gun down
					b.State, speed = "catchup", b.c.Speed
					if len(b.path) == 0 || now >= b.nextPlan {
						b.nextPlan = now + uniform(0.35, 0.7)
						b.path = b.plan(b.pickSpot(hx, hz, hy))
					}
					moving = b.followPath(dt, speed)
					if !moving && b.safeDir(look) {
						b.stepTo(b.pos[0]+math.Sin(look), b.pos[2]+math.Cos(look), dt, speed)
						b.moveYaw, moving = look, true
					}
				} else if b.WantClose && dist > b.CloseDist {
					// Aggressive bot with a close-range skill ready: press in and finish with it instead of
					// staying politely at pistol distance forever. Still aims/fires while closing.
					b.State = "pressure"
					if len(b.path) == 0 || now >= b.nextPlan {
						b.nextPlan = now + uniform(0.25, 0.5)
						b.path = b.plan(nav.Vec{hx, hy, hz})
					}
					// From afar it runs straight in; on the last stretch it stops for a burst between two runs.
					speed = b.c.Speed
					moving = b.followPath(dt, speed)
					if !moving && b.safeDir(look) {
						b.stepTo(b.pos[0]+math.Sin(look), b.pos[2]+math.Cos(look), dt, speed)
						b.moveYaw, moving = look, true
					}
				} else if !b.c.MoveShoot && dist <= far*1.15 && dist >= near*0.65 {
					// this bot stands still to shoot
					b.State, b.path, moving = "fight", nil, false
				} else if dist < near*0.65 {
					// too close: back off, keeping the gun on the target; prefer a real cover spot when the map allows
					b.State, b.path = "retreat", nil
					if b.Map != nil {
						if now >= b.nextPlan || len(b.path) == 0 {
							b.nextPlan = now + uniform(0.5, 0.9)
							if c, ok := b.pickCover(hx, hy, hz); ok {
								b.path = b.plan(c)
							}
						}
						if len(b.path) > 0 {
							moving = b.followPath(dt, speed)
						}
					}
					if !moving {
						away := wrap(look + math.Pi)
						for _, off := range []float64{0, -.6, .6, -1.2, 1.2} {
							d := wrap(away + off)
							if b.safeDir(d) {
								b.stepTo(b.pos[0]+math.Sin(d), b.pos[2]+math.Cos(d), dt, speed)
								b.moveYaw, moving = d, true
								break
							}
						}
					}
					if !moving && b.Map != nil {
						if now >= b.nextPlan || len(b.path) == 0 {
							b.nextPlan = now + uniform(0.4, 0.8)
							b.path = b.plan(b.pickSpot(hx, hz, hy))
						}
						moving = b.followPath(dt, speed)
					}
				} else if dist > approach {
					// too far: close in to a spot with a clear line of sight
					b.State = "approach"
					if len(b.path) == 0 || now >= b.nextPlan {
						b.nextPlan = now + uniform(0.35, 0.7)
						b.path = b.plan(b.pickSpot(hx, hz, hy))
					}
					moving = b.followPath(dt, speed)
					if !moving && b.safeDir(look) {
						b.stepTo(b.pos[0]+math.Sin(look), b.pos[2]+math.Cos(look), dt, speed)
						b.moveYaw, moving = look, true
					}
				} else if b.c.MoveShoot {
					// in the preferred band: keep moving sideways, so the bot is not an easy target
					b.State = "fight"
					if now > b.until && b.Map != nil && rand.Float64() < 0.35+0.5*persona.Cunning {
						// every few seconds, move to a new spot with a view of the target (flank, cover)
						b.until = now + uniform(2.5, 5.5)*(1.20-0.45*persona.Impulse)
						if rand.Float64() < 0.65 {
							b.side = wrap(b.side + uniform(-0.8, 0.8)) // vary the flank angle instead of always the same clock position
						}
						b.path = b.plan(b.pickSpot(hx, hz, hy))
						b.State = "relocate"
						b.relocUntil = now + uniform(1.0, 1.8) // a short run to another spot, then back to shooting
					}
					if now > b.relocUntil {
						b.path = nil
					}
					if len(b.path) > 0 {
						moving = b.followPath(dt, speed)
						if !moving {
							b.path = nil
						}
					}
					if !moving && b.Map == nil {
						if now >= b.nextStrafe || !b.strafeOK || !b.safeDir(b.strafeDir) {
							b.nextStrafe = now + uniform(0.55, 1.35)/(0.85+0.35*persona.Impulse)
							b.strafeDir, b.strafeOK = 0, false
							if s, ok := b.sideDir(look); ok {
								b.strafeDir, b.strafeOK = s, true
							}
						}
						if b.strafeOK && b.safeDir(b.strafeDir) {
							b.stepTo(b.pos[0]+math.Sin(b.strafeDir), b.pos[2]+math.Cos(b.strafeDir), dt, speed)
							moving, b.moveYaw = true, b.strafeDir
						}
					}
					if !moving && b.Map != nil && now >= b.nextPlan {
						// boxed in on both sides: do not stand there, walk to another spot with a view of the target
						b.nextPlan = now + 1.0
						b.path = b.plan(b.pickSpot(hx, hz, hy))
					}
				} else {
					// standing still is the setting; only move between bursts if far or too close (handled above)
					b.State, b.path, moving = "fight", nil, false
				}
			} else {
				// no line of sight: push to the last place the target was seen, then to where it is
				b.State, b.path = "push", nil
				goal := nav.Vec{hx, hy, hz}
				if b.sawAt > 0 && now-b.sawAt < b.memory()+1.5 && dist2(b.lastSeen[0], b.lastSeen[2], hx, hz) > 2 {
					goal = b.lastSeen
				}
				if now >= b.nextPlan || len(b.path) == 0 {
					b.nextPlan = now + uniform(0.35, 0.65)
					b.path = b.plan(goal)
				}
				moving = b.followPath(dt, speed)
				if !moving {
					b.path = nil
					if b.safeDir(look) { // no path in the grid: walk straight toward the target
						b.stepTo(b.pos[0]+math.Sin(look), b.pos[2]+math.Cos(look), dt, speed)
						b.moveYaw, moving = look, true
					}
				}
			}
		}
	}
	moving = b.backToTheMap(now, dt, speed, started, moving)
	b.noWay(now, nav.Vec{hx, hy, hz})
	a.Moving = moving

	// shooting: line of sight, reaction time, line of fire, bursts and reload
	canShoot := b.Shooting && b.LOS && b.seenSince != nil && now >= *b.seenSince && now >= b.graceUntil &&
		b.rollT0 == nil && !b.Reloading && !b.Rooted && !holdFire && !moving &&
		(b.c.Catchup <= 0 || b.Melee || dist <= b.c.Catchup)
	b.wasFiring = false
	if canShoot {
		if b.burstLeft <= 0 && now > b.nextBurst {
			n := b.c.Burst[0] + rand.IntN(max(1, b.c.Burst[1]-b.c.Burst[0]+1))
			// Trigger discipline: short controlled bursts at long range or against fast movers; aggressive/hot
			// bots occasionally let a slightly longer burst run. Never burn a whole magazine at a bad distance.
			// How much of that discipline a bot has is its difficulty: the weaker ones tap at range, the
			// Nightmare ones keep the trigger down like a person who wants the kill.
			short, shorter := 0.55, 0.5
			switch {
			case b.c.AILevel >= 3:
				short, shorter = 1, 0.8
			case b.c.AILevel == 2:
				short, shorter = 0.8, 0.75
			}
			if dist > b.c.Far {
				n = max(1, int(math.Round(float64(n)*short)))
			}
			if dist > b.c.Far*1.35 {
				n = max(1, int(math.Round(float64(n)*shorter)))
			}
			if b.c.AILevel < 3 && math.Hypot(b.hostVel[0], b.hostVel[2]) > 3.2 && dist > b.c.Near {
				n = max(1, n*2/3)
			}
			if rand.Float64() < 0.10+0.20*math.Max(0, persona.Impulse-0.5) {
				n = max(1, n+rand.IntN(3)-1)
			}
			if b.BurstCap > 0 && n > b.BurstCap {
				n = b.BurstCap // leave rounds for the reload instead of emptying the magazine
			}
			b.burstLeft = n
			_, missChance, spreadNow, _ := b.aimSkill()
			strain := b.aimStrain(hx, hz, dist)
			b.settle++
			missChance = math.Min(0.9, missChance*strain)
			sp := math.Max(0, spreadNow) * strain
			if rand.Float64() < missChance {
				ang, r := uniform(0, 2*math.Pi), uniform(1.2, 2.2)
				b.aimOff = nav.Vec{math.Cos(ang) * r, uniform(-0.3, 0.4), math.Sin(ang) * r}
			} else {
				b.aimOff = nav.Vec{uniform(-sp, sp), uniform(-0.25, 0.25), uniform(-sp, sp)}
			}
		}
		// aim where the target is going, not where it was
		trackNow, _, _, leadNow := b.aimSkill()
		leadT := b.leadTime(now, leadNow)
		lx, lz := b.hostVel[0]*leadT, b.hostVel[2]*leadT
		target := nav.Vec{hx + lx + b.aimOff[0], hy + 1.15 + b.aimOff[1], hz + lz + b.aimOff[2]}
		if b.aimPt == nil {
			t := target
			b.aimPt = &t
		}
		k := math.Min(1, math.Max(1, trackNow)*dt)
		for i := range 3 {
			b.aimPt[i] += (target[i] - b.aimPt[i]) * k
		}
		fx, fz := math.Sin(look), math.Cos(look)
		eye := nav.Vec{b.pos[0] + fx*.5 - fz*.3, b.pos[1] + 1.35, b.pos[2] + fz*.5 + fx*.3}
		a.Aim = &[2]nav.Vec{*b.aimPt, eye}
		if b.burstLeft > 0 {
			a.Firing, b.wasFiring = true, true
			if now >= b.nextShot {
				a.Shot = true
				b.struckAt = now
				b.burstLeft--
				b.nextShot = now + 1/math.Max(0.1, b.c.FireRate)
				if b.burstLeft <= 0 {
					pause := uniform(b.c.BurstPause[0], b.c.BurstPause[1])
					pause *= 1 + 0.35*(persona.Patience-0.5) + 0.15*(0.5-persona.Impulse)
					if dist > b.c.Far && (b.c.AILevel < 1 || b.c.AILevel == 1 && b.c.Own) {
						pause *= 1.3 // calm down and let the next burst count at range
					}
					if b.c.AILevel >= 3 {
						pause *= 0.7 // keeps the pressure on
					}
					if persona.Impulse > 0.65 && rand.Float64() < 0.25 {
						pause *= 0.65 // hot-headed players re-peek early
					}
					if persona.Cunning > 0.70 && rand.Float64() < 0.20 {
						pause *= 1.45 // strategists hold the angle/feint
					}
					if pause < 0.08 {
						pause = 0.08
					}
					// Standing with the gun on somebody and not firing looks broken, not easy.
					if b.tier() < 2 && !b.c.Own {
						pause = math.Min(pause, [2]float64{easyPause, mediumPause}[b.tier()])
					}
					if b.restless && pause < restlessMove {
						pause = restlessMove // it has somewhere to go: a real stretch of running, not a twitch
					}
					b.nextBurst = now + pause
				}
			}
		}
	} else {
		b.burstLeft = 0
		if !b.LOS || b.Reloading || (b.c.Catchup > 0 && !b.Melee && dist > b.c.Catchup) {
			b.aimPt = nil
		}
	}

	b.updateHeight(dt, resolved, hy)
	want := b.moveYaw
	if a.Aim != nil || !moving {
		want = look
	}
	// At a run a person turns to where they are going almost at once; a slow turn there read as running sideways.
	rate := b.c.TurnRate
	if moving && a.Aim == nil && !b.Melee {
		b.c.TurnRate = math.Max(rate, jogTurn)
	}
	body := b.turn(dt, want)
	b.c.TurnRate = rate
	b.gunUp = a.Aim != nil
	p := *b.pos
	a.Pos, a.Body, a.Look, a.Moving, a.MoveYaw = &p, body, look, moving, b.moveYaw
	return a
}
