package keeper

import (
	"bytes"
	"encoding/binary"
)

// The limbo.
//
// When a creature gets hold of somebody and the player of this PC is one of the two, the game does not play the execution
// where they are: it makes a copy of both somewhere else, at a point set on the map for that creature
// (app.village.JackManager.startAlternateSceneJack). Such points were only ever put in for some creatures on some maps;
// the tutorial has two, both for the Hunter. Without one the copies go to the manager's own default, ten kilometres under
// the ground, and the camera goes along: an empty world until the animation ends.
//
// The game has a switch for it, a field of the manager that its own code asks before each step. Turned off, the execution
// plays where the two of them stand, the way everybody else sees it. The manager comes with each map, so it is looked at
// for as long as the game is open.
const (
	jackRVA   = 0x7c4efa0 // JackManager, the only one
	jackAsk   = 0x93bfb0  // JackManager.canAlternateJack
	jackScene = 0xbc      // its EnableAlternateJack
	jackList  = 0xc8      // the copies of the scene that is playing
)

// jackCode is the start of canAlternateJack, where the game reads the switch.
var jackCode = unhex("4883ec2880babc00000000741e807a5100")

// stayPut turns that scene off in a game we know. One that is already playing is left to end first, for the game asks
// the switch again when it puts everything back.
func stayPut(m memory, base uint64) (changed bool) {
	mgr := pointer(m, base+jackRVA)
	if mgr == 0 || !bytes.Equal(m.read(base+jackAsk, len(jackCode)), jackCode) {
		return false
	}
	if b := m.read(mgr+jackScene, 1); b == nil || b[0] != 1 {
		return false
	}
	copies := pointer(m, mgr+jackList)
	if copies == 0 {
		return false
	}
	if n := m.read(copies+0x18, 4); n == nil || binary.LittleEndian.Uint32(n) != 0 {
		return false
	}
	return m.write(mgr+jackScene, []byte{0})
}
