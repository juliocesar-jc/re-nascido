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
// The tutorial also keeps a lock on what the player may do (dodge, skills, and as a creature aim, attack, abilities), which
// the script opens lesson by lesson. Without the script it would stay shut for the whole match: whoever came back as a
// creature could neither aim nor attack. app.village.TutorialManager.update puts the lock on again every frame, and does
// nothing else, so in a match it returns at once.
//
// The game's own tutorial and training, from its menu, need all that. So the code is only changed while the game says it
// is in a match, and goes back to how it was as soon as it says anything else.
const (
	modeSelectorRVA = 0x7c79ed0 // app.village.gamemode.GameModeSelector
	modeAt          = 0x88      // its BaseGameMode.GameModeID
	modeMatch       = 0         // DeathMatchMode; 1 is the tutorial and 2 the training ground
	modePrivate     = 3         // PrivateMatch
	ret             = 0xc3      // back to whoever called
)

// scriptSpot is a place in the game's code, as it comes, with the one byte that changes in a match.
type scriptSpot struct {
	rva  uintptr
	code []byte
	at   int  // which byte
	off  byte // what it is in a match
}

var scriptSpots = []scriptSpot{
	{0xba101d, unhex("488b48184885c90f85a1020000488b15ff440b074885d27436"), 23, jump},          // is there a TutorialManager?
	{0xba106c, unhex("488b152d750d074885c90f854f0200004885d27434"), 19, jump},                  // is there a PlaygroundManager?
	{0x10d5550, unhex("405341564883ec28488b41504c8bf2488b155a60ba06488bd94883781800"), 0, ret}, // TutorialManager.update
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

// as is the code of the place, in a match (off) or as the game comes.
func (s scriptSpot) as(off bool) []byte {
	b := bytes.Clone(s.code)
	if off {
		b[s.at] = s.off
	}
	return b
}

// setScripts turns the scripts and the lock off or lets them be. All the places are looked at before any is touched, and
// a game that is not the one we know is left alone. changed = something was written.
func setScripts(m memory, base uint64, off bool) (changed bool) {
	for _, s := range scriptSpots {
		if b := m.read(base+uint64(s.rva), len(s.code)); !bytes.Equal(b, s.as(false)) && !bytes.Equal(b, s.as(true)) {
			return false
		}
	}
	for _, s := range scriptSpots {
		at, want := base+uint64(s.rva)+uint64(s.at), s.as(off)[s.at:s.at+1]
		if !bytes.Equal(m.read(at, 1), want) && m.write(at, want) {
			changed = true
		}
	}
	return changed
}
