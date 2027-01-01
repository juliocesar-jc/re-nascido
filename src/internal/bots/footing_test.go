package bots

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"renascido/internal/nav"
)

// hall is a map with one room, from 0 to 20 m both ways, and nothing outside.
func hall(t *testing.T) *nav.Nav {
	t.Helper()
	dir, floors := t.TempDir(), map[string][]float64{}
	for x := 0; x < 40; x++ {
		for z := 0; z < 40; z++ {
			floors[fmt.Sprintf("%d,%d", x, z)] = []float64{0}
		}
	}
	for name, v := range map[string]any{"index.json": []map[string]string{{"file": "hall.json"}},
		"hall.json": map[string]any{"name": "hall", "cell": 0.5, "floors": floors}} {
		b, _ := json.Marshal(v)
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return nav.Load(dir)
}

// A bot that is being executed in a corner does not give back a place off the map as its own, for however long the game
// shows it there, nor one across the room that lasts a moment.
func TestVictimStaysOnTheMap(t *testing.T) {
	for name, away := range map[string]nav.Vec{"outside": {-9, 0, 1}, "under the floor": {1, -12, 1}, "across the room": {15, 0, 15}} {
		p := &Positions{Slots: map[int]SlotPos{
			0: {Name: "obj_RemoteSlot_0002_1", X: 2.5, Z: 1, HP: 500, MaxHP: 500, HasHP: true},
			1: {Name: "obj_RemoteSlot_0102_2", X: 1, Z: 1, HP: 500, MaxHP: 500, HasHP: true}}}
		h, st, c := rig(t, "survivor", "Leon", p)
		h.Nav = hall(t)
		tick := 0
		runStream(t, st, h, c, rigSyn, 20*4, func() {
			tick++
			if len(st.win) == 0 {
				return
			}
			pos := st.win[len(st.win)-1].Pos
			if tick > 40 {
				if d := math.Hypot(math.Hypot(pos[0]-1, pos[2]-1), pos[1]); d > 1 {
					t.Fatalf("%s: the bot says its body is at %v, %.1f m away", name, pos, d)
				}
			}
			s := SlotPos{Name: "obj_RemoteSlot_0102_2", X: 1, Z: 1, HP: 0, MaxHP: 500, HasHP: true, Down: tick >= 20}
			if tick >= 40 && (name != "across the room" || tick%10 < 5) {
				s.X, s.Y, s.Z = away[0], away[1], away[2]
			}
			if tick < 20 {
				s.HP = 500
			}
			p.Slots[1] = s
		})
	}
}

// A creature with a victim in its hands stays with it, gives way when there is a wall where the victim goes, and then
// goes on.
func TestCreatureStaysWithItsVictim(t *testing.T) {
	p := &Positions{Slots: map[int]SlotPos{
		0: {Name: "obj_RemoteSlot_0002_1", X: 0.2, Z: 10, HP: 100, MaxHP: 500, HasHP: true},
		1: {Name: "obj_RemoteSlot_0102_2", X: 0.7, Z: 10},
		2: {Name: "obj_RemoteSlot_0202_2", X: 15, Z: 10, HP: 500, MaxHP: 500, HasHP: true}}}
	h, st, c := rig(t, "creature", "Jack", p)
	h.Nav = hall(t)
	tick, began, ended, most := 0, 0, 0, 0.0
	runStream(t, st, h, c, rigSyn, 20*12, func() {
		tick++
		if len(st.bowWin) == 0 {
			return
		}
		pos := st.bowWin[len(st.bowWin)-1].Pos
		me, striking := p.Slots[1], st.bowWin[len(st.bowWin)-1].ActionBits&0x3c != 0
		switch {
		case began == 0 && tick > 60 && striking && math.Hypot(me.X-0.2, me.Z-10) < 2:
			began = tick
			p.Slots[0] = SlotPos{Name: "obj_RemoteSlot_0002_1", X: 0.2, Z: 10, HP: 0, MaxHP: 500, HasHP: true, Down: true}
		case began > 0 && ended == 0:
			if tick-began < 40 {
				if pos[0] < 0.5 || pos[0] > 0.7+roomBack+0.3 || math.Abs(pos[2]-10) > 0.5 {
					t.Fatalf("%.1f s into the execution it is at %v", float64(tick-began)/20, pos)
				}
				if tick-began > 2 && striking {
					t.Fatal("it strikes with its hands full")
				}
				most = math.Max(most, pos[0])
			} else {
				ended = tick
			}
		}
		me.X, me.Y, me.Z = pos[0], pos[1], pos[2]
		p.Slots[1] = me
	})
	if began == 0 || ended == 0 {
		t.Fatalf("nothing was executed (%d, %d)", began, ended)
	}
	if most < 1.5 {
		t.Errorf("it gave no way to the victim at the wall: %.1f m from it", most)
	}
	if p.Slots[1].X < 5 {
		t.Errorf("it never went on: still at %.1f", p.Slots[1].X)
	}
}
