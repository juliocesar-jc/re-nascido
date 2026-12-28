// Package keeper stops the game from forgetting the Premium Pass and the packs.
//
// The packs are told to the game once, when it opens (see setup/packs.go). But every time the game goes back to the
// title screen (a connection that dropped is enough) it wipes its list of packs and asks the store which ones the
// player bought. The store sells none of them any more, so for everybody the answer is "none": the packs vanish
// until the game is closed and opened again ("the following content was removed").
//
// What wipes the list is two calls in one small function of the game. With the game open, we swap those two calls
// for instructions that do nothing, in the game's memory only: no file of the game is touched, and closing the game
// undoes it. We only do it when the function is, byte by byte, the one we know.
package keeper

import "bytes"

// resetRVA is where the function is in the game's last version.
const resetRVA = 0xe5fa90

// reset is the function that wipes the list (app.village.ExtraContentsManager.doReset). The four bytes after each
// e8 (a call) are where the call goes, counted from where it is: they change if the function is somewhere else.
var reset = unhex("48895c241048896c2418488974242057415641574883ec204c8b72784c8d442440488bea4533ff418bf7498bd640887424" +
	"40488bd9e816b5ca00488b4350488b78184885ff74064c897818eb3d488b5578488bcb4885d275114533c0418d5038e8dbedc400488bf8" +
	"eb20e8e13a9cff488b4350488b78184885ff74064c897818eb08498bffbe2800000044387c24407419498bd6488bcbe8e4b4ca00488b43" +
	"504c3978180f85c000000083fe287532418bf74c8bb5800000004c8d442440498bd644887c2440488bcbe882b4ca00488b4350488b7818" +
	"4885ff74184c897818eb524885ff74cc488bd7488bcbe84f0ac500eb77488b9580000000488bcb4885d275114533c0418d5038e832edc4" +
	"00488bf8eb20e8883a9cff488b4350488b78184885ff74064c897818eb08498bffbe5000000044387c24407415498bd6488bcbe83bb4ca" +
	"00488b43504c397818751b83fe5074054885ff758d488b55604885d27408488bcbe8b6e90e00488b5c2448488b6c2450488b7424584883" +
	"c420415f415e5fc3")

// calls are where, in the function, each call starts. wipes are the two that empty the list and the set of packs.
var (
	calls = []int{0x35, 0x60, 0x6a, 0x97, 0xc9, 0xec, 0x109, 0x113, 0x140, 0x165}
	wipes = []int{0x6a, 0x113}
)

// nop is one instruction, five bytes long, that does nothing.
var nop = []byte{0x0f, 0x1f, 0x44, 0x00, 0x00}

const callLen = 5

func unhex(s string) []byte {
	b := make([]byte, len(s)/2)
	for i := range b {
		for _, c := range []byte(s[2*i : 2*i+2]) {
			b[i] <<= 4
			switch {
			case c >= 'a':
				b[i] |= c - 'a' + 10
			default:
				b[i] |= c - '0'
			}
		}
	}
	return b
}

// state says what a piece of the game's memory is.
type state int

const (
	other   state = iota // not the function we know: leave it alone
	wiping               // the function, as the game comes
	keeping              // the function, already changed by us
)

// look says what fn is. Where the calls go is not compared, only that they are calls (or our instruction, in the two
// we change): everything else has to be the same, byte by byte.
func look(fn []byte) state {
	if len(fn) < len(reset) {
		return other
	}
	isCall := map[int]bool{}
	for _, c := range calls {
		isCall[c] = true
	}
	changed := 0
	for i := 0; i < len(reset); i++ {
		if !isCall[i] {
			if fn[i] != reset[i] {
				return other
			}
			continue
		}
		swapped := bytes.Equal(fn[i:i+callLen], nop)
		if fn[i] != 0xe8 && !swapped {
			return other
		}
		if swapped {
			if i != wipes[0] && i != wipes[1] {
				return other
			}
			changed++
		}
		i += callLen - 1
	}
	switch changed {
	case 0:
		return wiping
	case len(wipes):
		return keeping
	}
	return other // half changed: not ours to guess
}

// find looks for the function in a piece of memory, wherever it is. -1 if it is not there, or is there twice.
func find(mem []byte) int {
	head := reset[:calls[0]] // up to the first call: these bytes do not depend on where the function is
	at := -1
	for from := 0; ; {
		i := bytes.Index(mem[from:], head)
		if i < 0 {
			return at
		}
		i += from
		if look(mem[i:]) != other {
			if at >= 0 {
				return -1
			}
			at = i
		}
		from = i + 1
	}
}
