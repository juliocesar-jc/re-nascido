package bots

import (
	"math"
	"testing"
)

// A grudge is kept for the whole launcher session and follows the victim slot across survivor/creature forms and
// matches; it grows with deaths and is cleared when that bot leaves its seat.
func TestGrudgePersistsAndGrows(t *testing.T) {
	h := NewHandler(t.TempDir(), nil, nil)
	const host = uint32(42)
	if r := h.rageFor(host, 1, 2); r[0] != 0 {
		t.Fatalf("unexpected initial rage: %v", r)
	}
	d1, r1 := h.registerBotDeath(host, 1, 0, 2)
	if d1 != 1 || r1 <= 0 {
		t.Fatalf("first death: %d %.2f", d1, r1)
	}
	// Same slot after the victim transforms: the grudge is keyed by slot, not by body name/form.
	d2, r2 := h.registerBotDeath(host, 1, 0, 2)
	if d2 != 2 || r2 <= r1 {
		t.Fatalf("second death: %d %.2f <= %.2f", d2, r2, r1)
	}
	got := h.rageFor(host, 1, 2)
	if got[0] != r2 || got[0] >= 1.6+1e-9 {
		t.Fatalf("rage vector: %v want %.2f", got, r2)
	}
	if other := h.rageFor(host, 2, 2); other[0] != 0 {
		t.Fatalf("rage leaked to another bot: %v", other)
	}
	if otherHost := h.rageFor(99, 1, 2); otherHost[0] != 0 {
		t.Fatalf("rage leaked to another session: %v", otherHost)
	}
	if best, deaths := h.grudgeSummary(host, 1); best != 0 || deaths != 2 {
		t.Fatalf("summary: %d %d", best, deaths)
	}
	h.clearBotSocial(host, 1)
	if got := h.rageFor(host, 1, 2); got[0] != 0 {
		t.Fatalf("grudge survived clear: %v", got)
	}
}

func TestMoodChangesAndScalesWithDifficulty(t *testing.T) {
	h := NewHandler(t.TempDir(), nil, nil)
	const host = uint32(7)
	h.moods[socialKey{host, 1}] = moodState{archetype: "sangue-quente", next: nowAbs() + 100}
	easy, ename := h.currentMood(host, 1, 0, 10, 0)
	night, nname := h.currentMood(host, 1, 3, 10, 0)
	if ename != nname || ename == "" {
		t.Fatalf("mood names: %q %q", ename, nname)
	}
	if night.Aggression <= easy.Aggression || night.Impulse <= easy.Impulse {
		t.Fatalf("nightmare mood is not stronger: easy %+v nightmare %+v", easy, night)
	}
	// A death pushes a furious mood toward revenge and the random-moment timer allows another change soon.
	h.registerBotDeath(host, 1, 0, 3)
	if ms := h.moods[socialKey{host, 1}]; math.Abs(ms.next-nowAbs()) > 10 {
		t.Fatalf("mood timer: %+v", ms)
	}
	if h.moods[socialKey{host, 1}].lastDeath == 0 {
		t.Fatal("death time not recorded")
	}
}
