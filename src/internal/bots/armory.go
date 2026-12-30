package bots

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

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
	armChance = [4]float64{.10, .22, .28, .35}
)

const shareFor = 25 * time.Second // how long a bot may take to be there for the one a person's pickup gives it

// armory is what is known of the special weapons of a match.
type armory struct {
	kinds []uint16       // those that have turned up
	bags  map[int]string // what each person carried at the last look
	what  uint16         // the one a person has picked up,
	left  int            // how many bots still get one for it
	until time.Time
}

// share is what one bot is to be handed in this life.
type share struct {
	look    float64
	decided bool
	at      float64 // when the one of this life comes (0: none)
	turn    float64 // when it takes the one a person's pickup gave the bots (0: not thought about it yet)
	given   float64 // when it was last handed one (0: never)
	what    uint16
}

func weaponMsg(slot, serial int, weapon uint16, down bool) []byte {
	m := append([]byte{0xdd, 0, 0, 0, 8}, msgpack.Marshal([]any{0, msgpack.Bin{1}, 4, serial, 0})...)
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
		a = &armory{bags: map[int]string{}}
		h.armories[key] = a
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
	bots := map[int]bool{}
	for k, slot := range h.slots {
		if k[0] == host {
			bots[slot] = true
		}
	}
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
				add(w)
				a.what, a.left, a.until = w, armShare[max(0, min(3, aiLevel))], now.Add(shareFor)
				h.log("hostbot", "slot %d has a %s: %d of the bots get one too", slot, specials[w].name, a.left)
			}
		}
	}
	return a
}

// armUp hands the bot a special weapon when its time has come. Its body is up and in the round.
func (h *Handler) armUp(c *Ctx, st *botState, t float64, hp *Positions, me SlotPos, aiLevel int) {
	s := &st.share
	if t < s.look || !me.HasGear {
		return
	}
	s.look = t + 0.2
	if s.given > 0 && s.what != 0 {
		if slices.Contains(me.Gear.Slots[2:], s.what) {
			h.log("hostbot", "bot %d has been handed a %s", c.BotNumber, specials[s.what].name)
			s.what = 0
		} else if t-s.given > 3 {
			h.log("hostbot", "bot %d was not given the %s", c.BotNumber, specials[s.what].name)
			s.what = 0
		}
	}
	h.mu.Lock()
	a := h.survey(c.PlayerNonce, c.Game, hp, aiLevel, time.Now())
	kinds, left := slices.Clone(a.kinds), a.left
	if time.Now().After(a.until) {
		left, a.left = 0, 0
	}
	h.mu.Unlock()
	if !s.decided && len(kinds) > 0 {
		s.decided = true
		if rand.Float64() < armChance[max(0, min(3, aiLevel))] {
			s.at = t + randBetween(2, 6)
		}
	}
	if left == 0 {
		s.turn = 0
	} else if s.turn == 0 {
		s.turn = t + randBetween(1, 4) // whoever of them is first
	}
	if me.Gear.free() < 2 || st.arms.use != 0 || s.given > 0 && t-s.given < 10 {
		return // it has one already
	}
	var w uint16
	switch {
	case s.turn > 0 && t >= s.turn:
		h.mu.Lock()
		if a.left > 0 {
			a.left--
			w = a.what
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
	s.given, s.what = t, w
	st.syncSerial = (st.syncSerial + 1) & 0xff
	c.Schedule(0, h.sendReliable(c, st, weaponMsg(st.slot, 0x500+st.syncSerial, w, me.Gear.Slots[2] != 0), 0x31, "special weapon"))
}
