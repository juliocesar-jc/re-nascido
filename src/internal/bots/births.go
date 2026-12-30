package bots

import (
	"math/rand/v2"
	"time"

	"renascido/internal/brain"
)

// The Tutorial and the Training area are not maps for a match: the game puts no special weapon on them, and only a few
// virus capsules, so nearly everybody would come back as a Fat Molded and nobody would ever fire a launcher. There,
// whoever plays, person or bot, may be born with some. The bots have their own way of getting capsules (capsules.go) and weapons
// (armory.go); this is what the people get. A bot sends the message, the same the host sends for an item on the map, to
// the body of the person.
//
// Everybody starts the match with a special weapon and one or two capsules, there when the clock starts. In the lives
// after that one it is drawn.

// bareMaps are the maps with no special weapons lying about.
var bareMaps = map[int]bool{4: true, 5: true}

// bornKinds are the special weapons one can be born with: those the game puts on the other maps.
var bornKinds = []uint16{0x7000, 0x7200, 0x7201, 0x7300, 0x7301, 0x7400}

const (
	bornArmed = .5 // chance of a special weapon in a life, the same for people and bots
	bornAfter = 700 * time.Millisecond
	bornGap   = 0.6 // s between two things
)

// gift is what a person is about to be given in a new life.
type gift struct {
	slot     int
	body     string
	at       time.Time
	capsules int // 0, 1 or 2, each as likely
	weapon   uint16
}

// empty: born with nothing at all.
func (g gift) empty() bool { return g.capsules == 0 && g.weapon == 0 }

// onMap notes the map of a match.
func (h *Handler) onMap(host, game uint32, stage int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.maps == nil {
		h.maps = map[[2]uint32]int{}
	}
	for k := range h.maps { // an earlier match of the same host
		if k[0] == host && k[1] != game {
			delete(h.maps, k)
		}
	}
	h.maps[[2]uint32{host, game}] = stage
}

// births plans what each person is born with and returns what is to be handed over now. The caller holds h.mu.
func (h *Handler) births(host uint32, a *armory, hp *Positions, now time.Time) (due []gift) {
	bots := h.botSlots(host)
	for slot, s := range hp.Slots {
		if bots[slot] || !s.HasGear || s.HasHP && s.HP <= 0 || a.born[slot] == s.Name {
			continue // a creature carries no gun: those get nothing
		}
		first := a.born[slot] == ""
		a.born[slot] = s.Name
		g := gift{slot: slot, body: s.Name, at: now.Add(bornAfter)}
		if first { // the body has been standing there for the whole countdown
			g.at, g.capsules = now, startCapsules()
			if s.Gear.free() == 2 {
				g.weapon = bornKinds[rand.IntN(len(bornKinds))]
			}
			a.gifts = append(a.gifts, g)
			continue
		}
		for again := true; again; again = a.bare[slot] && g.empty() { // never nothing twice running
			g.capsules = rand.IntN(3)
			if rand.Float64() < bornArmed && s.Gear.free() == 2 {
				g.weapon = bornKinds[rand.IntN(len(bornKinds))]
			}
		}
		a.bare[slot] = g.empty()
		a.gifts = append(a.gifts, g)
	}
	var later []gift
	for _, g := range a.gifts {
		switch s := hp.Slots[g.slot]; {
		case now.Before(g.at):
			later = append(later, g)
		case s.Name == g.body && !(s.HasHP && s.HP <= 0):
			due = append(due, g)
		}
	}
	a.gifts = later
	return due
}

// startCapsules is how many capsules one starts the match with.
func startCapsules() int { return 1 + rand.IntN(2) }

// headStart is what a bot starts the match with: the same as the people, or, in the custom difficulty, as likely as the
// player wants it.
func (h *Handler) headStart(c *Ctx, st *botState, t float64, cfg brain.Config) {
	arms, capsules := 1.0, 1.0
	if cfg.Tuned.Set {
		arms, capsules = cfg.Tuned.Arms, cfg.Tuned.Capsules
	}
	st.share.decided, st.share.started = true, true
	if rand.Float64() < arms {
		st.share.at = t // armUp hands it over now
	}
	if st.noGifts || rand.Float64() >= capsules {
		return
	}
	for i := range startCapsules() - st.errand.capsules() {
		st.syncSerial = (st.syncSerial + 1) & 0xff
		c.Schedule(float64(i+1)*bornGap, h.sendReliable(c, st, capsuleMsg(1, st.slot, 0x500+st.syncSerial), 0x31, "capsule"))
		st.gifts++
		st.errand.handed++
	}
}

// give hands a person what it was born with.
func (h *Handler) give(c *Ctx, st *botState, g gift) {
	h.log("hostbot", "slot %d is born with %d capsules and %q", g.slot, g.capsules, specials[g.weapon].name)
	at := 0.0
	if g.weapon != 0 {
		h.tellAll(c, st, at, "special weapon", func(to byte, serial int) []byte { return weaponMsg(to, g.slot, serial, g.weapon, false) })
		at += bornGap
	}
	for range g.capsules {
		h.tellAll(c, st, at, "capsule", func(to byte, serial int) []byte { return capsuleMsg(to, g.slot, serial) })
		at += bornGap
	}
}

// botSlots are the slots of a host's match that bots play in. The caller holds h.mu.
func (h *Handler) botSlots(host uint32) map[int]bool {
	bots := map[int]bool{}
	for k, slot := range h.slots {
		if k[0] == host {
			bots[slot] = true
		}
	}
	return bots
}
