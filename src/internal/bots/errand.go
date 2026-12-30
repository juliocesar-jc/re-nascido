package bots

import (
	"math"
	"sort"

	"renascido/internal/brain"
	"renascido/internal/nav"
)

// Things lying on the map. The host gives an item to whoever's body overlaps its spot (ItemSpot.onOverlapping), so a
// bot only has to walk onto it: a herb heals at once, a virus capsule counts towards the next bioweapon form
// (0 Fat Molded, 1 Hunter/Jack/Lycan, 2 Super Tyrant/Nemesis) and an ammo box refills the bot's reserve.

// Item is one thing lying on the map, as the host's game has it.
type Item struct {
	Hash    byte // which spot it lies on
	Kind    ItemKind
	Weapon  uint16 // the type of a special weapon (weapons.go)
	X, Y, Z float64
}

// ItemKind is what an item is good for.
type ItemKind int

const (
	ItemOther ItemKind = iota
	ItemHerb
	ItemCapsule
	ItemAmmo
	ItemWeapon
)

func (k ItemKind) String() string {
	return [...]string{"item", "herb", "virus capsule", "ammo box", "special weapon"}[k]
}

// ItemKindOf tells an item by its id in the game's item table.
func ItemKindOf(id uint32) ItemKind {
	switch {
	case id >= 1 && id <= 4:
		return ItemHerb
	case id == 0x15d:
		return ItemCapsule
	case id >= 0x1000000 && id <= 0x100000b, id == 0x1000032:
		return ItemAmmo
	case specials[uint16(id)].name != "" && id>>16 == 0x5300:
		return ItemWeapon
	}
	return ItemOther
}

const (
	magazine     = 50
	reserveStart = 150 // rounds a new body carries besides the magazine, with infinite ammo off
	reserveBox   = 100 // rounds in an ammo box
	reserveLow   = 100 // at this many left a bot starts looking for a box
	dryPatience  = 8.0 // s out of ammo with no box to go to before the bot finds a magazine on itself

	maxCapsules  = 2
	hurtBelow    = 0.80 // part of its health under which a bot is no longer "fine"
	badlyBelow   = 0.40
	calmFor      = 0.4  // s without a fight before a bot turns to an errand
	weaponNear   = 15.0 // m: this close it runs for a special weapon even with somebody in view
	weaponFar    = 45.0 // m: the same for a special weapon
	capsuleFar   = 80.0 // m: a capsule is worth crossing the map, it decides which creature the bot comes back as
	errandFor    = 16.0 // s an errand may take
	errandWait   = 1.5  // s standing on an item that is not handed over before giving up on it
	errandIdle   = 2.5  // s on one spot, away from the item, before giving up on it: there is no way to it after all
	errandSkip   = 25.0 // s an item that could not be had is left alone
	errandFinish = 8.0  // m: this close it finishes the errand even under attack
	capsuleRun   = 20.0 // m: the same for a capsule, which is worth a few hits
	pickupReach  = 2.5  // m around the body where an item that disappears was taken by it
)

type errandState struct {
	on        bool
	item      Item
	since     float64
	limit     float64 // s this errand may take, by how far it is
	onItAt    float64 // since when the bot stands on it (0: not yet)
	next      float64 // next time to look for one
	calmAt    float64 // since when nobody is on the bot
	skip      map[byte]float64
	last      map[byte]Item // items of the previous look, to notice which one was taken
	lookAt    float64
	virus     int // capsules it picked up,
	handed    int // and those it was handed (capsules.go): the game counts both, and holds two at the most
	reserve   int
	armed     bool // no room for another special weapon, or no way to know
	dryAt     float64
	foughtAt  float64
	foughtSet bool
}

func newErrands(t float64) errandState {
	return errandState{calmAt: t, next: t + 0.5, skip: map[byte]float64{}, reserve: reserveStart}
}

// errandRange is how far a bot goes for something: a beginner takes what it sees, the better ones know the map.
func errandRange(cfg brain.Config) float64 {
	if cfg.Tuned.Set {
		return cfg.Tuned.ItemRange
	}
	return 22 + 7*float64(cfg.AILevel)
}

// wants says how badly the bot needs a kind of item: 0 not at all, lower is sooner.
func (e *errandState) wants(k ItemKind, health float64, hasHealth, limited bool, t float64) int {
	switch k {
	case ItemHerb:
		switch {
		case hasHealth && health < badlyBelow:
			return 1
		case hasHealth && health < hurtBelow:
			return 3
		case !hasHealth && e.foughtSet && t-e.foughtAt < 20:
			return 4 // its health cannot be read: after a fight it goes and tries
		}
	case ItemAmmo:
		if limited && e.reserve <= 0 {
			return 1
		}
		if limited && e.reserve <= reserveLow {
			return 4
		}
	case ItemCapsule:
		if e.capsules() < maxCapsules {
			return 2
		}
	case ItemWeapon:
		if !e.armed {
			return 3
		}
	}
	return 0
}

// capsules is how many the bot holds.
func (e *errandState) capsules() int { return min(maxCapsules, e.virus+e.handed) }

// taken notes the items that disappeared from under the bot since the last look and returns what they were.
func (e *errandState) taken(items []Item, me nav.Vec) []ItemKind {
	now := make(map[byte]Item, len(items))
	for _, it := range items {
		now[it.Hash] = it
	}
	var got []ItemKind
	for hash, it := range e.last {
		if n, ok := now[hash]; ok && n.Kind == it.Kind {
			continue
		}
		if math.Hypot(it.X-me[0], it.Z-me[2]) > pickupReach || math.Abs(it.Y-me[1]) > 2 {
			continue
		}
		switch it.Kind {
		case ItemCapsule:
			e.virus = min(maxCapsules, e.virus+1)
		case ItemAmmo:
			e.reserve += reserveBox
		}
		got = append(got, it.Kind)
	}
	e.last = now
	return got
}

// pick chooses the item to go for, or false. claimed are the spots other bots are already on their way to.
func (e *errandState) pick(t float64, me nav.Vec, items []Item, health float64, hasHealth, limited bool, reach float64,
	claimed map[byte]bool, way func(nav.Vec) (float64, bool)) (Item, bool) {
	type cand struct {
		it   Item
		rank int
		d    float64
	}
	var cs []cand
	for _, it := range items {
		rank := e.wants(it.Kind, health, hasHealth, limited, t)
		d := math.Hypot(it.X-me[0], it.Z-me[2])
		far := reach
		if it.Kind == ItemCapsule {
			far = capsuleFar
		}
		if it.Kind == ItemWeapon {
			far = weaponFar
		}
		if rank == 0 || claimed[it.Hash] || t < e.skip[it.Hash] || d > far {
			continue
		}
		cs = append(cs, cand{it, rank, d})
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].rank != cs[j].rank {
			return cs[i].rank < cs[j].rank
		}
		return cs[i].d < cs[j].d
	})
	for i, c := range cs {
		if i == 4 {
			break // finding a way costs: a few tries a look are plenty
		}
		if d, ok := way(nav.Vec{c.it.X, c.it.Y, c.it.Z}); ok && d <= math.Max(reach, c.d)*1.6 {
			return c.it, true
		}
	}
	return Item{}, false
}

// errands keeps the bot's shopping going for this tick and leaves the spot to walk to in the brain.
func (h *Handler) errands(host uint32, botNumber int, st *botState, t float64, me nav.Vec, hp *Positions, self SlotPos,
	fighting, inView, limited, dry bool, cfg brain.Config) {
	e := &st.errand
	st.brain.Errand = nil
	if inView || fighting {
		e.foughtAt, e.foughtSet = t, true
	}
	if fighting {
		e.calmAt, e.foughtAt, e.foughtSet = t, t, true
	}
	if !hp.HasItems {
		h.dropErrand(st)
		e.last = nil
		return
	}
	if t >= e.lookAt {
		e.lookAt = t + 0.25
		for _, k := range e.taken(hp.Items, me) {
			h.log("hostbot", "bot %d picked up a %s (capsules %d, reserve %d)", botNumber, k, e.capsules(), e.reserve)
		}
	}
	health := 1.0
	if self.HasHP {
		health = float64(self.HP) / float64(self.MaxHP)
	}
	if st.brain.Visiting() { // somebody waits for it at the other end of the map
		h.dropErrand(st)
		return
	}
	e.armed = !self.HasGear || self.Gear.free() == 0
	if e.on {
		d := math.Hypot(e.item.X-me[0], e.item.Z-me[2])
		there := false
		for _, it := range hp.Items {
			there = there || it.Hash == e.item.Hash && it.Kind == e.item.Kind
		}
		if d < 0.7 {
			if e.onItAt == 0 {
				e.onItAt = t
			}
		} else {
			e.onItAt = 0
		}
		switch {
		case !there || e.item.Kind == ItemCapsule && e.capsules() >= maxCapsules: // gone, or no longer of any use
			h.dropErrand(st)
			e.next = t + 0.3
		case t-e.since > e.limit || e.onItAt > 0 && t-e.onItAt > errandWait || t-e.since > errandIdle && d > 0.7 && st.brain.Idle(t) > errandIdle:
			e.skip[e.item.Hash] = t + errandSkip
			h.log("hostbot", "bot %d gives up on a %s after %.1f s (%.1f m away)", botNumber, e.item.Kind, t-e.since, d)
			h.dropErrand(st)
			e.next = t + 0.5
		case fighting && !dry && !(e.item.Kind == ItemHerb && health < badlyBelow) &&
			d > map[bool]float64{true: capsuleRun, false: errandFinish}[e.item.Kind == ItemCapsule]:
			h.dropErrand(st)
		}
	}
	if !e.on && t >= e.next && (dry || t-e.calmAt >= calmFor) && (st.arms.use == 0 || !inView && !fighting) { // not in a fight with a launcher in hand
		e.next = t + 0.6
		claimed := map[byte]bool{}
		h.mu.Lock()
		for k, o := range h.states {
			if k[0] == host && o != nil && o != st && o.errand.on {
				claimed[o.errand.item.Hash] = true
			}
		}
		h.mu.Unlock()
		items := hp.Items
		if inView {
			// With somebody in view it only leaves the fight for what matters most: a capsule, a herb when it is
			// nearly dead, or ammo when it has none.
			items = nil
			for _, it := range hp.Items {
				if it.Kind == ItemCapsule || it.Kind == ItemWeapon && math.Hypot(it.X-me[0], it.Z-me[2]) < weaponNear || it.Kind == ItemHerb && self.HasHP && health < badlyBelow || it.Kind == ItemAmmo && dry {
					items = append(items, it)
				}
			}
		}
		if it, ok := e.pick(t, me, items, health, self.HasHP, limited, errandRange(cfg), claimed, st.brain.Reach); ok {
			h.mu.Lock()
			e.on, e.item, e.since, e.onItAt = true, it, t, 0
			e.limit = errandFor + math.Max(0, math.Hypot(it.X-me[0], it.Z-me[2])-25)/2.5
			h.mu.Unlock()
			h.log("hostbot", "bot %d goes for a %s %.1f m away (health %.0f%%, capsules %d, reserve %d)", botNumber, it.Kind,
				math.Hypot(it.X-me[0], it.Z-me[2]), health*100, e.capsules(), e.reserve)
		}
	}
	if e.on {
		st.brain.Errand = &nav.Vec{e.item.X, e.item.Y, e.item.Z}
	}
}

func (h *Handler) dropErrand(st *botState) {
	if st.errand.on {
		h.mu.Lock()
		st.errand.on = false
		h.mu.Unlock()
	}
}

// pressed says whether the bot has to deal with somebody right now: it has just been hit, or an enemy is on top of
// it. Merely seeing one across the room is not that: everybody sees somebody all the time in a match, and bots that
// dropped an errand for it never got anywhere.
func pressed(st *botState, t float64, foe brain.Body, someone bool, dist float64) bool {
	if t-st.hitAt < 1.2 {
		return true
	}
	return someone && (foe.Kind == brain.Creature && dist < 7 || st.brain.LOS && dist < 6)
}
