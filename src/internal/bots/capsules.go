package bots

import (
	"fmt"
	"math/rand/v2"

	"renascido/internal/brain"
	"renascido/internal/msgpack"
	"renascido/internal/netid"
)

// Virus capsules for the bots. The creature a player comes back as is the host's choice, by the capsules held when it
// dies: none Fat Molded, one Hunter/Jack/Lycan, two Super Tyrant/Nemesis. The game puts a fixed number of capsules on
// the map over a match, for everybody (VirusManager.trySpawnVirus): eight were picked up in a whole match with five
// bots, so nearly every bot came back as a Fat Molded however hard it looked for them. So a bot may also be handed
// some: it sends the very message the host sends when a body walks onto a capsule (ItemReceiver.ItemHostMessage, item
// 0x15d) to its own receiver on the host. The capsules on the map, and the player's, are left alone.
// Script key "bot_capsules" in usercmd_synth (true unless it says otherwise).

// giftChance is the chance of a first and, having got it, of a second capsule in one life, by difficulty. Bots also
// find capsules themselves, so nothing is handed to one that has. Nightmare matches, creatures of none/one/two capsules:
// 2/6/13 with {.60, .50} and without that rule (too many of two), 4/9/7 with {.55, .10} (too easy).
var giftChance = [4][2]float64{{.10, 0}, {.42, .12}, {.45, .12}, {.75, .25}}

// giftDelays: s after the body appears. A survivor bot lives for some 15 s.
var giftDelays = [2]float64{4, 6}

func capsuleMsg(to byte, slot, serial int) []byte {
	m := append([]byte{0xdd, 0, 0, 0, 8}, msgpack.Marshal([]any{0, msgpack.Bin{to}, 4, serial, 0})...)
	m = append(append(m, 0xce), be32(netid.ID("RPC", fmt.Sprintf("RemoteSlot_%02d", slot)))...)
	return append(m, 0xce, 0xa2, 0x14, 0x98, 0x08, 0xcd, 0x01, 0x5d, 0xca, 0x42, 0x48, 0, 0, 1, 0xff, 0xc2)
}

// giftCapsules plans the capsules of a new survivor body.
func (h *Handler) giftCapsules(c *Ctx, st *botState, cfg brain.Config, syn map[string]any) {
	st.gifts = 0
	on, set := syn["bot_capsules"].(bool)
	if st.noGifts = set && !on; st.noGifts || st.char == nil {
		return
	}
	name := st.char.Name
	chance := giftChance[max(0, min(3, cfg.AILevel))]
	if cfg.Tuned.Set {
		chance = [2]float64{cfg.Tuned.Capsules, cfg.Tuned.Capsules / 3} // as in ours, about
	}
	for i, p := range chance {
		if rand.Float64() >= p {
			return
		}
		st.syncSerial = (st.syncSerial + 1) & 0xff
		send := h.sendReliable(c, st, capsuleMsg(1, st.slot, 0x500+st.syncSerial), 0x31, "capsule")
		c.Schedule(giftDelays[i], func() []byte {
			if st.char == nil || st.char.Name != name || st.kind != "survivor" {
				return nil // it died first
			}
			if st.errand.virus > 0 || st.share.started {
				return nil // it found one by itself, or began the match with some
			}
			st.gifts++
			st.errand.handed++
			return send()
		})
	}
}
