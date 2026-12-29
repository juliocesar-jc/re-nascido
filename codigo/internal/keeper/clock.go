package keeper

import (
	"bytes"
	"encoding/binary"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// The round clock belongs to the game of whoever runs the match. When the countdown starts it takes the length of the
// round, in seconds, from the game mode's settings (DeathGameModeLevleSetting.GameTimeLimit, 300) and counts down from
// there; everyone else in the match is sent the time that is left. So changing that one number before the countdown
// gives the round another length, with the right time on every screen and the game itself ending it.
const (
	defaultRound = 300 // seconds, as the game comes

	countRVA    = 0x188cb09 // where the countdown reads the length (GameModeCountDownAction.start)
	modeRVA     = 0x7c4fbf8 // DeathGameModeComputer, the private room's one too
	modeSetting = 0x58      // its settings
	settingAt   = 0x20      // TimeToStart, GameTimeLimit and TimeToEnterFinalState, one after the other
	timeRVA     = 0x7c50428 // GameModeTimeManager
	timeTimer   = 0x70      // its timer
	timerLimit  = 0x14      // what the timer counts from (a float)
)

// countCode is the game's code at countRVA: "mode at modeRVA, its settings, GameTimeLimit". If it is anything else the
// game is not the one we know, and nothing is read or written.
var countCode = unhex("488b05e8303c06488b3511393c064885c00f8404feffff488b48584885c90f84f7fdffff660f6e4124")

// memory is an open game, by address.
type memory interface {
	read(at uint64, n int) []byte
	write(at uint64, b []byte) bool
}

// Clock gives the rounds of the game on this PC the length the player chose.
type Clock struct {
	want  func() int // seconds; 0 = the game's own
	round atomic.Int64
	done  chan struct{}
	ended chan struct{} // closed once the game has its own length back; nil = nothing to wait for
	stop  sync.Once
}

// Round is how many seconds the clock of the game on this PC counts from, in the round it is in or was last in.
// 0 = not known.
func (c *Clock) Round() int { return int(c.round.Load()) }

// Stop ends it. The game goes back to its own length first, if it is open.
func (c *Clock) Stop() {
	c.stop.Do(func() { close(c.done) })
	if c.ended != nil {
		select {
		case <-c.ended:
		case <-time.After(time.Second):
		}
	}
}

func pointer(m memory, at uint64) uint64 {
	b := m.read(at, 8)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint64(b)
}

func knownCount(m memory, base uint64) bool {
	return bytes.Equal(m.read(base+countRVA, len(countCode)), countCode)
}

// setRound writes the length of the next round in a game we know. changed = it was another one. The settings only
// exist from the first match on, and are checked before they are touched.
func setRound(m memory, base uint64, want int) (changed bool) {
	if want < 30 || want > 3600 {
		want = defaultRound
	}
	mode := pointer(m, base+modeRVA)
	if mode == 0 {
		return false
	}
	set := pointer(m, mode+modeSetting)
	if set == 0 {
		return false
	}
	b := m.read(set+settingAt, 12)
	if b == nil {
		return false
	}
	n := func(i int) int32 { return int32(binary.LittleEndian.Uint32(b[4*i:])) }
	if n(0) < 1 || n(0) > 60 || n(1) < 30 || n(1) > 3600 || n(2) < 1 || n(2) > 600 || int(n(1)) == want {
		return false
	}
	return m.write(set+settingAt+4, binary.LittleEndian.AppendUint32(nil, uint32(want)))
}

// roundNow reads what the round clock counts from. 0 = there is none.
func roundNow(m memory, base uint64) int {
	mgr := pointer(m, base+timeRVA)
	if mgr == 0 {
		return 0
	}
	t := pointer(m, mgr+timeTimer)
	if t == 0 {
		return 0
	}
	b := m.read(t+timerLimit, 4)
	if b == nil {
		return 0
	}
	v := float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
	if !(v >= 1 && v <= 3600) {
		return 0
	}
	return int(math.Round(v))
}
