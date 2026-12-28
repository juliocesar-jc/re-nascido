package keeper

import "bytes"

// The logos the game shows when it opens.
//
// The step of the game that shows them (app.village.gameFlow.fsm.action.LogoSlideAction) first asks the engine
// whether this is the finished game or a development copy, and a development copy goes straight on, with no logos:
// startState does not open them and inState does not wait for them. Both do it with one conditional jump right
// after the question. For the player who asked to skip the opening we make those two jumps unconditional, in the
// game's memory only, the same way the packs are kept. Nothing else asks that question through these two jumps.
//
// logoSpots are those two places in the game's last version: where the bytes before the jump start, the bytes as
// the game comes (the last two are the jump, 74 xx), and they must match byte by byte or nothing is touched. The
// one that waits comes first: with only the other changed the game would wait for logos that never open.
type logoSpot struct {
	rva  uintptr
	code []byte
}

var logoSpots = []logoSpot{
	{0xd1b140, unhex("488b0d593cf306e8941ed8004c8b435049837818000f85ed01000084c07460")},                                       // inState
	{0xd43800, unhex("488b0d99b5f006488bda488945f0488945f8488945e0488945e8e8c197d500488b4f5048837918000f856203000084c07455")}, // startState
}

const (
	jumpIf = 0x74 // jump when the answer was "development copy"
	jump   = 0xeb // jump always
)

// logoLook says what the bytes at a spot are: as the game comes, already changed by us, or something else.
func logoLook(s logoSpot, mem []byte) state {
	n := len(s.code)
	if len(mem) < n || !bytes.Equal(mem[:n-2], s.code[:n-2]) || mem[n-1] != s.code[n-1] {
		return other
	}
	switch mem[n-2] {
	case jumpIf:
		return wiping
	case jump:
		return keeping
	}
	return other
}
