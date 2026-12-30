package bots

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"renascido/internal/brain"
	"renascido/internal/msgpack"
	"renascido/internal/netid"
)

// Special weapons for the bots. The game puts some two of them on the map a minute, for everybody, and a bot that gets to
// one often dies before it fires it: in four matches of the project's owner the bots picked up nine and fired five. So,
// as with the virus capsules (capsules.go), they are also handed some, by the very message the host sends when a body
// walks onto one. When a person picks one up, a bot or two get the same; and, once they have begun to turn up in a match,
// a bot may be born to one. Only kinds that the match has already shown are handed out.

// armShare is how many bots get one when a person does, and armChance the chance of one in a life, by difficulty.
var (
	armShare  = [4]int{1, 1, 2, 2}
	armChance = [4]float64{.30, .40, .45, .50}
)

const shareFor = 25 * time.Second // how long a bot may take to be there for the one a person's pickup gives it

// armory is what is known of the special weapons of a match.
type armory struct {
	kinds []uint16       // those that have turned up
	bags  map[int]string // what each person carried at the last look
	owed  []owed         // what the bots still get for those that people have picked up, one each
	born  map[int]string // the body in which each one was last given what one is born with; a bot, only its first (births.go)
	bare  map[int]bool   // the people whose last life began with nothing
	gifts []gift
}

type owed struct {
	what  uint16
	until time.Time
}

// share is what one bot is to be handed in this life.
type share struct {
	look    float64
	decided bool
	started bool    // it is the life it began the match with, on a map with nothing lying about (births.go)
	at      float64 // when the one of this life comes (0: none)
	turn    float64 // when it takes the one a person's pickup gave the bots (0: not thought about it yet)
	given   float64 // when it was last handed one (0: never)
	what    uint16

	// The host gives a handed one back, once: it notes it down for the body's owner and only sends such notes, which put
	// the weapon in its place again, with the next thing the body picks up (ItemReceiver.receiveItemFromHost calls
	// consumePendingSyncHeavyWeapons, the message alone does not). A weapon is good for one round, so the bot leaves
	// that one alone.
	kind   uint16  // the one it was handed, once it is in the bag,
	place  int     // and where
	spent  bool    // it is gone from there
	nearAt float64 // when a weapon lay beside the bot: one that turns up in the bag then is a new one
	echo   int     // place of the one given back (0: none)
}

// track follows a weapon the bot was handed until the host has given it back. It tells whether one lies in the bag so.
func (s *share) track(t float64, me SlotPos, items []Item) bool {
	if !me.HasGear {
		return s.echo != 0
	}
	if s.echo != 0 && me.Gear.Slots[s.echo] == 0 {
		s.echo = 0
	}
	if s.kind == 0 {
		return s.echo != 0
	}
	for _, it := range items {
		if it.Kind == ItemWeapon && math.Abs(it.Y-me.Y) < 3 && math.Hypot(it.X-me.X, it.Z-me.Z) < 4 {
			s.nearAt = t
		}
	}
	switch in := me.Gear.Slots[s.place] == s.kind; {
	case !in:
		s.spent = true
	case s.spent:
		if s.nearAt == 0 || t-s.nearAt > 2 {
			s.echo = s.place
		}
		s.kind = 0
	}
	return s.echo != 0
}

func weaponMsg(to byte, slot, serial int, weapon uint16, down bool) []byte {
	m := append([]byte{0xdd, 0, 0, 0, 8}, msgpack.Marshal([]any{0, msgpack.Bin{to}, 4, serial, 0})...)
	m = append(append(m, 0xce), be32(netid.ID("RPC", fmt.Sprintf("RemoteSlot_%02d", slot)))...)
	m = append(append(m, 0xce, 0xa2, 0x14, 0x98, 0x08, 0xce), be32(0x53000000|uint32(weapon))...)
	place := byte(0) // up
	if down {
		place = 1
	}
	return append(m, 0xca, 0x42, 0x48, 0, 0, 1, place, 0xc2)
}

// survey notes what turns up on the map and what the people pick up.
func (h *Handler) survey(host, game uint32, hp *Positions, aiLevel int, now time.Time) *armory {
	key := [2]uint32{host, game}
	a := h.armories[key]
	if a == nil {
		if h.armories == nil {
			h.armories = map[[2]uint32]*armory{}
		}
		for k := range h.armories { // an earlier match of the same host
			if k[0] == host {
				delete(h.armories, k)
			}
		}
		a = &armory{bags: map[int]string{}, born: map[int]string{}, bare: map[int]bool{}}
		h.armories[key] = a
	}
	bare := bareMaps[h.maps[key]]
	if bare && len(a.kinds) == 0 {
		a.kinds = append(a.kinds, bornKinds...)
	}
	add := func(w uint16) {
		if specials[w].name != "" && !slices.Contains(a.kinds, w) {
			a.kinds = append(a.kinds, w)
		}
	}
	for _, it := range hp.Items {
		if it.Kind == ItemWeapon {
			add(it.Weapon)
		}
	}
	bots := h.botSlots(host)
	for slot, s := range hp.Slots {
		if bots[slot] || !s.HasGear {
			continue
		}
		had := a.bags[slot]
		bag := fmt.Sprintf("%s %x %x", s.Name, s.Gear.Slots[2], s.Gear.Slots[3])
		if bag == had {
			continue
		}
		a.bags[slot] = bag
		var name string
		var before [2]uint16
		fmt.Sscanf(had, "%s %x %x", &name, &before[0], &before[1])
		for i, w := range s.Gear.Slots[2:] {
			if w != 0 && name == s.Name && w != before[i] && specials[w].name != "" {
				if add(w); bare {
					continue // the one it was born with
				}
				n := armShare[max(0, min(3, aiLevel))]
				for range n {
					a.owed = append(a.owed, owed{w, now.Add(shareFor)})
				}
				h.log("hostbot", "slot %d has a %s: %d of the bots get one too", slot, specials[w].name, n)
			}
		}
	}
	a.owed = slices.DeleteFunc(a.owed, func(o owed) bool { return now.After(o.until) })
	return a
}

// armUp hands the bot a special weapon when its time has come. on: the round has begun. up: its body is a survivor on
// its feet and in the round.
// What the people pick up is looked at in any case: it may be the only bot there is.
func (h *Handler) armUp(c *Ctx, st *botState, t float64, hp *Positions, me SlotPos, cfg brain.Config, on, up bool) {
	if hp == nil {
		return
	}
	s := &st.share
	if up {
		if had := s.echo; s.track(t, me, hp.Items) && had == 0 {
			h.log("hostbot", "bot %d leaves alone the weapon the game gave back", c.BotNumber)
		}
	}
	if t < s.look {
		return
	}
	s.look = t + 0.2
	h.mu.Lock()
	a := h.survey(c.PlayerNonce, c.Game, hp, cfg.AILevel, time.Now())
	kinds, left := slices.Clone(a.kinds), len(a.owed)
	var due []gift
	bare := bareMaps[h.maps[[2]uint32{c.PlayerNonce, c.Game}]]
	if bare && on {
		due = h.births(c.PlayerNonce, a, hp, time.Now())
	}
	h.mu.Unlock()
	for _, g := range due {
		h.give(c, st, g)
	}
	if !up || !me.HasGear {
		return
	}
	if bare && on {
		h.mu.Lock()
		first := a.born[st.slot] == ""
		if first {
			a.born[st.slot] = me.Name
		}
		h.mu.Unlock()
		if first {
			h.headStart(c, st, t, cfg)
		}
	}
	if s.given > 0 && s.what != 0 {
		if i := slices.Index(me.Gear.Slots[2:], s.what); i >= 0 {
			h.log("hostbot", "bot %d has been handed a %s", c.BotNumber, specials[s.what].name)
			s.kind, s.place, s.spent, s.nearAt, s.what = s.what, 2+i, false, 0, 0
		} else if t-s.given > 3 {
			h.log("hostbot", "bot %d was not given the %s", c.BotNumber, specials[s.what].name)
			s.what = 0
		}
	}
	if !s.decided && len(kinds) > 0 {
		s.decided = true
		chance, after := armChance[max(0, min(3, cfg.AILevel))], [2]float64{2, 6}
		if bare {
			chance, after = bornArmed, [2]float64{0.5, 1.5}
		}
		if cfg.Tuned.Set {
			chance = cfg.Tuned.Arms
		}
		if rand.Float64() < chance {
			s.at = t + randBetween(after[0], after[1])
		}
	}
	if left == 0 || cfg.Tuned.Set && cfg.Tuned.Arms <= 0 { // or the player wants none for them
		s.turn = 0
	} else if s.turn == 0 {
		s.turn = t + randBetween(1, 4) // whoever of them is first
	}
	free := me.Gear.free()
	if s.echo != 0 {
		free++
	}
	if free < 2 || st.arms.use != 0 || s.given > 0 && t-s.given < 10 {
		return // it has one already
	}
	var w uint16
	switch {
	case s.turn > 0 && t >= s.turn:
		h.mu.Lock()
		if len(a.owed) > 0 {
			w, a.owed = a.owed[0].what, a.owed[1:]
		}
		h.mu.Unlock()
		s.turn = 0
	case s.at > 0 && t >= s.at:
		s.at = 0
		w = kinds[rand.IntN(len(kinds))]
	}
	if w == 0 {
		return
	}
	if s.echo != 0 {
		s.given, s.echo = t, 0 // the one given back will do
		h.log("hostbot", "bot %d may fire the weapon the game gave back", c.BotNumber)
		return
	}
	s.given, s.what, s.kind = t, w, 0 // the one before is forgotten: this one is not that one given back
	down := me.Gear.Slots[2] != 0
	h.tellAll(c, st, 0, "special weapon", func(to byte, serial int) []byte { return weaponMsg(to, st.slot, serial, w, down) })
}

// tellAll sends the same news of an item to the host and to every friend's game. The host tells them all about an item
// that a body picks up, but not about one that is handed: the bot tells the others itself. The host only passes a message
// on to those the bot has been introduced to (guest.go).
func (h *Handler) tellAll(c *Ctx, st *botState, delay float64, what string, msg func(to byte, serial int) []byte) {
	for to := range len(st.met) {
		if to != 0 && (to == st.slot || st.met[to] == "") {
			continue
		}
		st.syncSerial = (st.syncSerial + 1) & 0xff
		c.Schedule(delay+0.02*float64(to), h.sendReliable(c, st, msg(1<<to, 0x500+st.syncSerial), 0x31, what))
	}
}
