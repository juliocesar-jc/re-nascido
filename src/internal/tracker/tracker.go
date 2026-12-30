// Package tracker reads every player body's position from the running game (small targeted reads only - bulk
// memory scanning crashes the game). The host's game never sends its own position over the network, so the
// bots need this. Chain (RE Engine, addresses for image base 0x140000000, rebased to the actual module base):
// network object list [[0x147c4ed88]+0x50]+0x180038 bucket 86, chain +0x20 -> RGO object named
// 'obj_RemoteSlot_<slot><life>_<n>' (name UTF-16 at +0x5e, prefix at +0x54) -> +0x10 GameObject ->
// +0x18 Transform -> +0x30 position (3 floats), +0x40 rotation quaternion.
package tracker

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"renascido/internal/paths"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf16"

	"renascido/internal/bots"
	"renascido/internal/logx"
)

const imageBase = 0x140000000

// process is the platform's memory access to the game.
type process interface {
	Read(addr uint64, n int) []byte
	Alive() bool
	Close()
	Base() uint64
	PID() int
}

type mem struct {
	p    process
	base uint64
}

func (m *mem) rd(a uint64, n int) []byte { return m.p.Read(a, n) }

func (m *mem) q(a uint64) uint64 {
	b := m.rd(a, 8)
	if len(b) != 8 {
		return 0
	}
	return binary.LittleEndian.Uint64(b)
}

func (m *mem) ws(a uint64) string {
	b := m.rd(a, 96)
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		c := binary.LittleEndian.Uint16(b[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u))
}

var rgo = []byte{'R', 0, 'G', 0, 'O', 0}

type obj struct {
	n    int
	addr uint64
	name string
}

func (m *mem) findAll() map[int]obj {
	tbl := m.q(m.q(m.base+(0x147c4ed88-imageBase)) + 0x50) // image-relative 0x7c4ed88
	best := map[int]obj{}
	o := m.q(tbl + 86*8 + 0x180038)
	for guard := 0; o != 0 && guard < 5000; guard++ {
		name := m.ws(o + 0x5e)
		if strings.HasPrefix(name, "obj_RemoteSlot_") && len(name) >= 17 && string(m.rd(o+0x54, 6)) == string(rgo) {
			slot, err1 := strconv.Atoi(name[15:17])
			n, err2 := strconv.Atoi(name[strings.LastIndex(name, "_")+1:])
			if err1 == nil && err2 == nil {
				if b, ok := best[slot]; !ok || n > b.n {
					best[slot] = obj{n, o, name}
				}
			}
		}
		o = m.q(o + 0x20)
	}
	return best
}

func (m *mem) transform(o uint64) uint64 { return m.q(m.q(o+0x10) + 0x18) }

func (m *mem) pos(o uint64) ([3]float64, bool) {
	b := m.rd(m.transform(o)+0x30, 12)
	var v [3]float64
	if len(b) != 12 {
		return v, false
	}
	for i := range v {
		f := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])))
		if math.IsNaN(f) || math.Abs(f) >= 5000 {
			return v, false
		}
		v[i] = f
	}
	return v, true
}

func (m *mem) yaw(o uint64) (float64, bool) {
	b := m.rd(m.transform(o)+0x40, 16)
	if len(b) != 16 {
		return 0, false
	}
	y := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4:])))
	w := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[12:])))
	return 2 * math.Atan2(y, w), true
}

// look reads every body. nil = there is none. The host's is in slot 0; between two of its lives another one stands in,
// so that the bots do not freeze.
func (m *mem) look(slots map[int]obj, seen steady) *bots.Positions {
	r := &bots.Positions{Slots: map[int]bots.SlotPos{}}
	first := -1
	for n, o := range slots {
		p, ok := seen.pos(n, o.name, func() ([3]float64, bool) { return m.pos(o.addr) }, time.Sleep)
		if !ok {
			continue
		}
		s := bots.SlotPos{X: p[0], Y: p[1], Z: p[2], Name: o.name}
		s.Yaw, s.HasYaw = m.yaw(o.addr)
		r.Slots[n] = s
		if first < 0 || n < first {
			first = n
			r.X, r.Y, r.Z, r.Yaw, r.HasYaw = s.X, s.Y, s.Z, s.Yaw, s.HasYaw
		}
	}
	if first < 0 {
		return nil
	}
	return r
}

// Tracker publishes the latest positions.
type Tracker struct {
	root   string
	latest atomic.Pointer[bots.Positions]
	at     atomic.Int64
	done   chan struct{}
}

// Latest returns the newest snapshot (nil if none in the last 3 s).
func (t *Tracker) Latest() *bots.Positions {
	if time.Since(time.Unix(0, t.at.Load())) > 3*time.Second {
		return nil
	}
	return t.latest.Load()
}

// Start runs the tracker in the background; it waits for the game and follows restarts.
func Start(root string) *Tracker {
	t := &Tracker{root: root, done: make(chan struct{})}
	go t.run()
	return t
}

// Stop ends the tracker.
func (t *Tracker) Stop() { close(t.done) }

// wait pauses for d; false = the tracker was stopped.
func (t *Tracker) wait(d time.Duration) bool {
	select {
	case <-t.done:
		return false
	case <-time.After(d):
		return true
	}
}

func logf(f string, a ...any) { logx.Log("tracker", f, a...) }

// baseTries is how many times, half a second apart, the game is asked where it was loaded before the usual address
// is taken instead.
const baseTries = 40

func (t *Tracker) run() {
	var lastTrail time.Time
	early := 0 // times in a row the game did not say where it was loaded
	for {
		p, err := openGame()
		if err != nil || p == nil {
			if !t.wait(2 * time.Second) {
				return
			}
			continue
		}
		m := &mem{p: p, base: p.Base()}
		if m.base == 0 {
			// A game that has just been started cannot say yet where it was loaded. Guessing the usual address then
			// would last for as long as it stays open, with no position read and every bot standing still: ask again.
			if early++; early <= baseTries {
				p.Close()
				if !t.wait(500 * time.Millisecond) {
					return
				}
				continue
			}
			m.base = imageBase
		}
		early = 0
		logf("tracking game pid %d (module base %#x)", p.PID(), m.base)
		var slots map[int]obj
		var lastScan time.Time
		var hostName string
		var lastItems, lastHealth time.Time
		var items []bots.Item
		var hasItems, itemsSaid, healthSaid, actSaid, gearSaid bool
		bodies, seen := map[int]*body{}, steady{}
		type hp struct {
			name     string
			now, top int
			gear     bots.Gear
			hasGear  bool
		}
		healths := map[int]hp{}
		type act struct {
			name   string
			fallen bool
		}
		acts := map[int]act{}
		for p.Alive() {
			now := time.Now()
			if slots == nil || now.Sub(lastScan) > 400*time.Millisecond {
				lastScan = now
				slots = m.findAll()
				if h, ok := slots[0]; ok && h.name != hostName {
					hostName = h.name
					logf("host body: %s", h.name)
				}
			}
			if now.Sub(lastItems) >= 500*time.Millisecond {
				lastItems = now
				if items, hasItems = m.items(); hasItems && !itemsSaid {
					itemsSaid = true
					logf("items on the map can be read (%d of use to the bots)", len(items))
				}
			}
			if now.Sub(lastHealth) >= 90*time.Millisecond {
				lastHealth = now
				clear(healths)
				clear(acts)
				for n, o := range slots {
					if bodies[n] == nil {
						bodies[n] = &body{}
					}
					if v, top, ok := m.health(o, bodies[n]); ok {
						gear, hasGear := m.gear(bodies[n].status)
						healths[n] = hp{o.name, v, top, gear, hasGear}
						if hasGear && !gearSaid {
							gearSaid = true
							logf("guns can be read (%s: %#x in hand)", o.name, gear.Hand)
						}
						if !healthSaid {
							healthSaid = true
							logf("health can be read (%s: %d of %d)", o.name, v, top)
						}
					} else if dead, ok := m.fallen(o, bodies[n]); ok {
						acts[n] = act{o.name, dead}
						if !actSaid {
							actSaid = true
							logf("what a creature is doing can be read (%s)", o.name)
						}
					}
				}
			}
			if rec := m.look(slots, seen); rec != nil {
				rec.Items, rec.HasItems = items, hasItems
				for n, s := range rec.Slots {
					if v, ok := healths[n]; ok && v.name == s.Name {
						s.HP, s.MaxHP, s.HasHP = v.now, v.top, true
						s.Gear, s.HasGear = v.gear, v.hasGear
						s.Down = m.down(bodies[n].status)
						rec.Slots[n] = s
					}
					if v, ok := acts[n]; ok && v.name == s.Name {
						s.Fallen, s.HasAct = v.fallen, true
						rec.Slots[n] = s
					}
				}
				t.latest.Store(rec)
				t.at.Store(now.UnixNano())
				t.write(rec, now)
				if now.Sub(lastTrail) >= 500*time.Millisecond {
					lastTrail = now
					t.trail(rec, now)
				}
			}
			if !t.wait(50 * time.Millisecond) {
				p.Close()
				return
			}
			t.downs(m, bodies) // twice as often as the rest: a body slides on until the bot hears of it
			if !t.wait(50 * time.Millisecond) {
				p.Close()
				return
			}
		}
		p.Close()
		logf("game exited; waiting for it to start again")
		if !t.wait(2 * time.Second) { // Windows may still be putting the old one away
			return
		}
	}
}

// downs looks again only at who is down.
func (t *Tracker) downs(m *mem, bodies map[int]*body) {
	old := t.Latest()
	if old == nil {
		return
	}
	var r *bots.Positions
	for n, s := range old.Slots {
		b := bodies[n]
		if !s.HasHP || b == nil || b.name != s.Name || b.status == 0 {
			continue
		}
		if now := m.down(b.status); now != s.Down {
			if r == nil {
				c := *old
				r, c.Slots = &c, maps.Clone(old.Slots) // the bots may be reading the old one
			}
			s.Down = now
			r.Slots[n] = s
		}
	}
	if r != nil {
		t.latest.Store(r)
	}
}

func r2(v float64) float64 { return math.Round(v*100) / 100 }

func (t *Tracker) write(r *bots.Positions, now time.Time) {
	slots := map[string]any{}
	for k, v := range r.Slots {
		slots[strconv.Itoa(k)] = map[string]any{"x": v.X, "y": v.Y, "z": v.Z, "name": v.Name}
	}
	rec := map[string]any{"x": r.X, "y": r.Y, "z": r.Z, "t": float64(now.UnixNano()) / 1e9, "slots": slots}
	if r.HasYaw {
		rec["yaw"] = r.Yaw
	}
	b, _ := json.Marshal(rec)
	p := paths.Root(t.root).Logs("host_pos.json")
	os.WriteFile(p+".tmp", b, 0o644)
	os.Rename(p+".tmp", p)
}

func (t *Tracker) trail(r *bots.Positions, now time.Time) {
	pts := [][3]float64{{r2(r.X), r2(r.Y), r2(r.Z)}}
	for k, v := range r.Slots {
		if k != 0 {
			pts = append(pts, [3]float64{r2(v.X), r2(v.Y), r2(v.Z)})
		}
	}
	b, _ := json.Marshal(map[string]any{"t": math.Round(float64(now.UnixNano())/1e8) / 10, "p": pts})
	f, err := os.OpenFile(paths.Root(t.root).Trail(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		fmt.Fprintln(f, string(b))
		f.Close()
	}
}

var gameExe atomic.Pointer[string]

// SetGameExe changes the name the game's process is looked for by (Windows; a game folder chosen by hand).
func SetGameExe(name string) { gameExe.Store(&name) }

// GameExe is the name of the game's process.
func GameExe() string {
	if n := gameExe.Load(); n != nil {
		return *n
	}
	return "Reverse.exe"
}

// GameRunning reports whether the game is running.
func GameRunning() bool {
	p, err := openGame()
	if err != nil {
		return true // found but not readable
	}
	if p == nil {
		return false
	}
	p.Close()
	return true
}
