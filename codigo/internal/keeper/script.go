package keeper

import (
	"bytes"
	"encoding/binary"
)

// The tutorial and the training ground are maps too, and the player may pick them for a match. Both come with a script
// (messages, missions, dummies that appear and shoot) that has no place there. Right before a round starts the game asks
// "is there a script on this stage?", once for each of the two, and sets it off if there is
// (app.village.gameFlow.fsm.action.InGameAction.startState). In a match we make that jump unconditional, in the game's
// memory only: the script stays where it is, waiting, and the map is just a map.
//
// The game's own tutorial and training, from its menu, need the script. So the jumps are only changed while the game
// says it is in a match, and go back to how they were as soon as it says anything else.
const (
	modeSelectorRVA = 0x7c79ed0 // app.village.gamemode.GameModeSelector
	modeAt          = 0x88      // its BaseGameMode.GameModeID
	modeMatch       = 0         // DeathMatchMode; 1 is the tutorial and 2 the training ground
	modePrivate     = 3         // PrivateMatch
)

// scriptSpots are the two questions, as the game comes: the last two bytes are the jump (74 xx).
var scriptSpots = []logoSpot{
	{0xba101d, unhex("488b48184885c90f85a1020000488b15ff440b074885d27436")}, // TutorialManager
	{0xba106c, unhex("488b152d750d074885c90f854f0200004885d27434")},         // PlaygroundManager
}

// inMatch tells whether the game is in a match, or about to start one. known is false while it has not said.
func inMatch(m memory, base uint64) (match, known bool) {
	sel := pointer(m, base+modeSelectorRVA)
	if sel == 0 {
		return false, false
	}
	b := m.read(sel+modeAt, 4)
	if b == nil {
		return false, false
	}
	n := int32(binary.LittleEndian.Uint32(b))
	return n == modeMatch || n == modePrivate, true
}

// setScripts turns the two scripts off or lets them be. Both places are looked at before either is touched, and a game
// that is not the one we know is left alone. changed = something was written.
func setScripts(m memory, base uint64, off bool) (changed bool) {
	want := byte(jumpIf)
	if off {
		want = jump
	}
	for _, s := range scriptSpots {
		if logoLook(s, m.read(base+uint64(s.rva), len(s.code))) == other {
			return false
		}
	}
	for _, s := range scriptSpots {
		at := base + uint64(s.rva) + uint64(len(s.code)-2)
		if !bytes.Equal(m.read(at, 1), []byte{want}) && m.write(at, []byte{want}) {
			changed = true
		}
	}
	return changed
}
