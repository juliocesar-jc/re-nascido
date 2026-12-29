package bots

import (
	"bytes"
	"strconv"
	"strings"
	"time"

	"renascido/internal/brain"
)

// Authoritative body form. The host's body-creation records carry the prefab path
// (Character/Player/<name>/Prefab/... or Character/BOW/<name>/Prefab/...), and every bot receives them in the same
// host data stream as the ownership claim and the body name. That path is the source of truth for whether a body is
// a survivor or a creature and which character/bioweapon it is. The old alternation-by-spawn-name guess is only a
// fallback for a body whose creation record was missed.

type bodyKindKey struct {
	host, game uint32
	slot       int
}

type bodyKindSeen struct {
	name    string
	kind    brain.Kind
	variant string
	n       int
	form    bool // true when parsed from a Character/.../Prefab record
	at      time.Time
}

// bodyForm is one creation record found in a packet.
type bodyForm struct {
	slot    int
	group   int
	n       int
	name    string
	kind    brain.Kind
	variant string
}

func spawnNumber(name string) int {
	if i := strings.LastIndex(name, "_"); i >= 0 {
		if n, err := strconv.Atoi(name[i+1:]); err == nil {
			return n
		}
	}
	return 0
}

// parseBodyName parses obj_RemoteSlot_<slot><group>_<n>.
func parseBodyName(name string) (slot, group, n int, ok bool) {
	const prefix = "obj_RemoteSlot_"
	if !strings.HasPrefix(name, prefix) {
		return 0, 0, 0, false
	}
	rest := name[len(prefix):]
	if len(rest) < 6 || rest[4] != '_' {
		return 0, 0, 0, false
	}
	s, err1 := strconv.Atoi(rest[:2])
	g, err2 := strconv.Atoi(rest[2:4])
	n, err3 := strconv.Atoi(rest[5:])
	if err1 != nil || err2 != nil || err3 != nil || s < 0 || s > 5 || n < 0 {
		return 0, 0, 0, false
	}
	return s, g, n, true
}

// formsIn extracts Character/Player|BOW/<variant>/Prefab... + obj_RemoteSlot_... pairs from a host packet.
// The prefab path precedes the body name in the serialized creation records; pairing by order keeps multiple
// records in one packet correct.
func formsIn(data []byte) []bodyForm {
	type token struct {
		at   int
		pref bool
		kind brain.Kind
		form bodyForm
	}
	var tokens []token
	for i := 0; i+len("Character/") <= len(data); {
		k := bytes.Index(data[i:], []byte("Character/"))
		if k < 0 {
			break
		}
		at := i + k
		i = at + 1
		rest := data[at+len("Character/"):]
		var kind brain.Kind
		var prefixLen int
		switch {
		case bytes.HasPrefix(rest, []byte("Player/")):
			kind, prefixLen = brain.Survivor, len("Player/")
		case bytes.HasPrefix(rest, []byte("BOW/")):
			kind, prefixLen = brain.Creature, len("BOW/")
		default:
			continue
		}
		tail := rest[prefixLen:]
		end := 0
		for end < len(tail) && end < 32 {
			c := tail[end]
			if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
				break
			}
			end++
		}
		if end == 0 || !bytes.HasPrefix(tail[end:], []byte("/Prefab/")) {
			continue
		}
		variant := string(tail[:end])
		tokens = append(tokens, token{at: at, pref: true, kind: kind, form: bodyForm{kind: kind, variant: variant}})
	}
	for i := 0; i+len("obj_RemoteSlot_") <= len(data); {
		k := bytes.Index(data[i:], []byte("obj_RemoteSlot_"))
		if k < 0 {
			break
		}
		at := i + k
		end := at + len("obj_RemoteSlot_")
		for end < len(data) {
			c := data[end]
			if c >= '0' && c <= '9' || c == '_' {
				end++
				continue
			}
			break
		}
		name := string(data[at:end])
		if slot, group, n, ok := parseBodyName(name); ok {
			tokens = append(tokens, token{at: at, pref: false, form: bodyForm{slot: slot, group: group, n: n, name: name}})
		}
		i = end
	}
	if len(tokens) < 2 {
		return nil
	}
	// tokens were appended in two separate passes; sort/merge by position with a simple insertion sort (tiny slices).
	for i := 1; i < len(tokens); i++ {
		for j := i; j > 0 && tokens[j].at < tokens[j-1].at; j-- {
			tokens[j], tokens[j-1] = tokens[j-1], tokens[j]
		}
	}
	var out []bodyForm
	pending := -1
	seen := map[string]bool{}
	for i, t := range tokens {
		if t.pref {
			pending = i
			continue
		}
		if pending >= 0 && t.at-tokens[pending].at <= 512 {
			f := t.form
			f.kind, f.variant = tokens[pending].kind, tokens[pending].form.variant
			if !seen[f.name] {
				seen[f.name] = true
				out = append(out, f)
			}
			pending = -1
		}
	}
	return out
}

// observeForms stores authoritative forms from a host packet and keeps the live bot states in sync (especially the
// bot's own body, which may have been claimed before its prefab record arrived).
func (h *Handler) observeForms(host, game uint32, plain []byte) {
	forms := formsIn(plain)
	if len(forms) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.kinds == nil {
		h.kinds = map[bodyKindKey]bodyKindSeen{}
	}
	for _, f := range forms {
		key := bodyKindKey{host, game, f.slot}
		prev := h.kinds[key]
		late := prev.form && f.n > 0 && f.n < prev.n // the record of an earlier body, repeated or out of order
		if !late {
			h.kinds[key] = bodyKindSeen{name: f.name, kind: f.kind, variant: f.variant, n: f.n, form: true, at: prev.at}
			if prev.name != f.name {
				v := h.kinds[key]
				v.at = time.Now()
				h.kinds[key] = v
			}
		}
		if !late && prev.form && prev.name != f.name {
			if prev.kind != f.kind {
				h.log("hostbot", "slot %d body %s changed form %s -> %s (%s)", f.slot, f.name, kindName(prev.kind), kindName(f.kind), f.variant)
			}
		}
		for k, st := range h.states {
			if k[0] != host || st == nil {
				continue
			}
			if st.slot == f.slot && st.char != nil && st.char.Name == f.name {
				st.kind = kindName(f.kind)
				st.variant = f.variant
			}
			if f.slot == 0 && !late {
				st.hostKind, st.hostVariant = f.kind, f.variant
			}
		}
	}
}

const newBodyWait = 2 * time.Second // the tracker looks for bodies more than twice a second

// formFor returns the latest authoritative creation record for a slot.
func (h *Handler) formFor(host, game uint32, slot int) (bodyKindSeen, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	v, ok := h.kinds[bodyKindKey{host, game, slot}]
	return v, ok && v.form
}

func kindName(k brain.Kind) string {
	if k == brain.Creature {
		return "creature"
	}
	return "survivor"
}

// others is everyone in the match but the bot in slot me, with their current kind and variant. host is the game
// that gave out the slots and game its stream token.
func (h *Handler) others(p *Positions, host, game uint32, me int) []brain.Body {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.kinds == nil {
		h.kinds = map[bodyKindKey]bodyKindSeen{}
	}
	bots, botKind, botVariant := map[int]bool{}, map[int]brain.Kind{}, map[int]string{}
	for k, st := range h.states {
		if k[0] != host || st == nil {
			continue
		}
		if st.kind == "creature" {
			botKind[st.slot] = brain.Creature
		} else if st.kind == "survivor" {
			botKind[st.slot] = brain.Survivor
		}
		if st.variant != "" {
			botVariant[st.slot] = st.variant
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
		kind := brain.Survivor // safe fallback before the creation record for this slot arrives
		variant := ""
		name := s.Name
		if known && seen.form {
			// The creation record is authoritative. While the tracker still holds the previous body name, use the
			// claimed new form/name immediately so a transformation is seen at once instead of seconds later.
			kind, variant, name = seen.kind, seen.variant, seen.name
		}
		// Until the new body is there, what stands at this place is the one that died: nobody goes for it. If the
		// tracker never gets to it, the place it does know is better than none.
		gone := name != s.Name && time.Since(seen.at) < newBodyWait
		if k, ok := botKind[slot]; ok {
			kind = k // the bot's own state is updated from its prefab records too
		}
		if v, ok := botVariant[slot]; ok && v != "" {
			variant = v
		}
		r = append(r, brain.Body{Host: brain.Host{X: s.X, Y: s.Y, Z: s.Z, Yaw: s.Yaw, HasYaw: s.HasYaw},
			Slot: slot, Name: name, Bot: bots[slot], Kind: kind, Variant: variant,
			Dead:  gone || s.HasHP && s.HP <= 0 && s.Name == name && kind == brain.Survivor,
			Alive: s.HasHP && s.HP > 0 && s.Name == name})
	}
	return r
}
