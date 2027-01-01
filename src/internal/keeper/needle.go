package keeper

import "bytes"

// The needle of the spark shot.
//
// Once fired, the needle keeps a light of its own (an effect) for as long as it is there, and SparkShotSparkEffectPlayer.update
// tells that effect, three times a frame, where it is. When the effect ends first, nobody takes those notes any more, but
// the needle goes on writing them: they pile up until the 256 MB the game has for small things are full, and it crashes two
// or three minutes after the shot. Whoever fired it, a person or a bot.
//
// The function starts by asking whether there is an effect and whether the needle is there. We have it ask, in the same
// room, whether the effect is over too (the answer of CreatedEffectContainer.isFinished, at +0x30), and then it does
// nothing. A missing needle used to be an error there; now it does nothing either.
const needleRVA = 0x15d9d60

// needleHead is the function as the game comes, up to the first call, and needleAt is where the questions start.
var needleHead = unhex("48895c2420574883ec3080ba9000000000488bfa488bd90f8507020000" +
	"4883ba88000000000f84f9010000488b92800000004885d275164533c0418d5038488b5c24584883c4305fe933684d00")

const needleAt = 0x1d

var needleAsks = unhex("488b8288000000" + // the effect
	"4885c0" + "0f84f7010000" + // none: leave
	"80783000" + "0f85ed010000" + // over: leave
	"488b9280000000" + // the needle
	"4885d2" + "0f84dd010000" + // none: leave
	"660f1f440000")

// needleLook says what the bytes at needleRVA are.
func needleLook(mem []byte) state {
	n := len(needleHead)
	switch {
	case len(mem) < n || !bytes.Equal(mem[:needleAt], needleHead[:needleAt]):
		return other
	case bytes.Equal(mem[needleAt:n], needleHead[needleAt:]):
		return wiping
	case bytes.Equal(mem[needleAt:n], needleAsks):
		return keeping
	}
	return other
}
