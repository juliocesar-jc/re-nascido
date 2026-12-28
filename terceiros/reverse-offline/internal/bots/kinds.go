package bots

import (
	"strconv"
	"strings"

	"reverse-offline/internal/brain"
)

// Each player body is either a survivor or a creature, and bodies alternate with each life. The tracker gives the
// body names (which change on every life); the bot states already know their own kind. Remembering the kind per
// slot lets creatures go only after survivors and lets survivors see creatures as valid targets too.

type bodyKindKey struct {
	host, game uint32
	slot       int
}

type bodyKindSeen struct {
	name string
	kind brain.Kind
	n    int
}

func spawnNumber(name string) int {
	if i := strings.LastIndex(name, "_"); i >= 0 {
		if n, err := strconv.Atoi(name[i+1:]); err == nil {
			return n
		}
	}
	return 0
}

// spawnLife reads the two-digit life field of 'obj_RemoteSlot_<slot><life>_<n>': 1 is the survivor a round starts with.
func spawnLife(name string) int {
	const prefix = "obj_RemoteSlot_"
	if len(name) < len(prefix)+4 || !strings.HasPrefix(name, prefix) {
		return 0
	}
	n, _ := strconv.Atoi(name[len(prefix)+2 : len(prefix)+4])
	return n
}

// others is everyone in the match but the bot in slot me, with their current kind. host is the game that gave out
// the slots and game its stream token.
func (h *Handler) others(p *Positions, host, game uint32, me int) []brain.Body {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.kinds == nil {
		h.kinds = map[bodyKindKey]bodyKindSeen{}
	}
	bots, botKind := map[int]bool{}, map[int]brain.Kind{}
	for k, st := range h.states {
		if k[0] != host {
			continue
		}
		if st.kind == "creature" {
			botKind[st.slot] = brain.Creature
		} else if st.kind == "survivor" {
			botKind[st.slot] = brain.Survivor
		}
	}
	for k, slot := range h.slots {
		if k[0] == host {
			bots[slot] = true
		}
	}
	var r []brain.Body
	for slot, s := range p.Slots {
		if slot == me {
			continue
		}
		key := bodyKindKey{host, game, slot}
		seen, known := h.kinds[key]
		life := spawnLife(s.Name)
		kind := brain.Survivor
		switch {
		case known && seen.name == s.Name:
			kind = seen.kind
		case known:
			// a new body for this slot: the survivor a round starts with has life 1, a lower spawn counter means
			// a new match, otherwise the next life alternates
			n := spawnNumber(s.Name)
			if life == 1 || n > 0 && seen.n > 0 && n < seen.n {
				kind = brain.Survivor
			} else if seen.kind == brain.Survivor {
				kind = brain.Creature
			}
		}
		if k, ok := botKind[slot]; ok {
			kind = k // the bot's own state knows what body it is driving
		}
		if !known || seen.name != s.Name {
			if len(h.kinds) >= 2048 {
				for k := range h.kinds {
					if k.host != host || k.game != game {
						delete(h.kinds, k)
					}
				}
				if len(h.kinds) >= 4096 {
					clear(h.kinds)
				}
			}
			h.kinds[key] = bodyKindSeen{name: s.Name, kind: kind, n: spawnNumber(s.Name)}
		}
		r = append(r, brain.Body{Host: brain.Host{X: s.X, Y: s.Y, Z: s.Z, Yaw: s.Yaw, HasYaw: s.HasYaw},
			Slot: slot, Name: s.Name, Bot: bots[slot], Kind: kind})
	}
	return r
}
