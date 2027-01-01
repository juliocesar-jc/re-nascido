package keeper

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestNeedle(t *testing.T) {
	if len(needleAsks) != len(needleHead)-needleAt {
		t.Fatalf("%d bytes in the place of %d", len(needleAsks), len(needleHead)-needleAt)
	}
	ours := append(bytes.Clone(needleHead[:needleAt]), needleAsks...)
	if needleLook(needleHead) != wiping || needleLook(ours) != keeping || needleLook(nil) != other {
		t.Error("the two forms of the function are not told apart")
	}
	for i := range needleHead {
		for _, form := range [][]byte{needleHead, ours} {
			b := bytes.Clone(form)
			b[i] ^= 1
			if needleLook(b) != other {
				t.Fatalf("a function that differs at byte %#x was taken for the one we know", i)
			}
		}
	}
	// Every way out goes where the game's own does: the end of the function.
	out := func(b []byte, at int) int { return at + 6 + int(int32(binary.LittleEndian.Uint32(b[at+2:]))) }
	want := out(needleHead, needleAt+8)
	for _, at := range []int{10, 20, 36} {
		if needleAsks[at] != 0x0f || needleAsks[at+1]&^1 != 0x84 || out(ours, needleAt+at) != want {
			t.Errorf("the jump at %#x goes to %#x, want %#x", at, out(ours, needleAt+at), want)
		}
	}
}
