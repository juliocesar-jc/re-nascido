package keeper

import (
	"bytes"
	"testing"
)

func patched() []byte {
	b := bytes.Clone(reset)
	for _, w := range wipes {
		copy(b[w:], nop)
	}
	return b
}

func TestTheFunctionWeKnowIsWholeAndItsCallsAreCalls(t *testing.T) {
	if len(reset) != 0x183 {
		t.Fatalf("function has %#x bytes, want 0x183", len(reset))
	}
	for _, c := range calls {
		if reset[c] != 0xe8 {
			t.Errorf("no call at %#x", c)
		}
	}
	if n := bytes.Count(reset, []byte{0xe8}); n != len(calls) {
		t.Errorf("%d calls listed, the function has %d", len(calls), n)
	}
	if reset[len(reset)-1] != 0xc3 {
		t.Error("the function does not end in a return")
	}
}

func TestLookTellsTheGameFromOursFromAnythingElse(t *testing.T) {
	if look(reset) != wiping {
		t.Error("the game's own function is not recognised")
	}
	if look(patched()) != keeping {
		t.Error("our changed function is not recognised")
	}
	moved := bytes.Clone(reset) // the same function somewhere else: the calls go to other places
	for _, c := range calls {
		moved[c+1] ^= 0x55
	}
	if look(moved) != wiping {
		t.Error("the function is not recognised when the calls point elsewhere")
	}
	for i := range reset {
		isCallArg := false
		for _, c := range calls {
			if i > c && i < c+callLen {
				isCallArg = true
			}
		}
		if isCallArg {
			continue
		}
		b := bytes.Clone(reset)
		b[i] ^= 0x01
		if look(b) != other {
			t.Fatalf("a function that differs at byte %#x was taken for ours", i)
		}
	}
	half := bytes.Clone(reset)
	copy(half[wipes[0]:], nop)
	if look(half) != other {
		t.Error("a half-changed function was accepted")
	}
	wrong := bytes.Clone(reset)
	copy(wrong[calls[0]:], nop) // a call we never change
	if look(wrong) != other {
		t.Error("a function with another call removed was accepted")
	}
	if look(reset[:len(reset)-1]) != other {
		t.Error("a cut function was accepted")
	}
}

func TestFindLooksEverywhereAndRefusesTwo(t *testing.T) {
	mem := append(bytes.Repeat([]byte{0xcc}, 1000), reset...)
	mem = append(mem, bytes.Repeat([]byte{0xcc}, 500)...)
	if at := find(mem); at != 1000 {
		t.Errorf("found at %d, want 1000", at)
	}
	if at := find(append(bytes.Clone(mem), patched()...)); at != -1 {
		t.Errorf("two copies: found at %d, want -1", at)
	}
	if at := find(bytes.Repeat([]byte{0x48}, 4096)); at != -1 {
		t.Errorf("nothing there: found at %d", at)
	}
	cut := append(bytes.Repeat([]byte{0x90}, 10), reset[:100]...)
	if at := find(cut); at != -1 {
		t.Errorf("cut copy: found at %d", at)
	}
}

func TestOnlyTheTwoWipesChange(t *testing.T) {
	p := patched()
	diff := 0
	for i := range p {
		if p[i] != reset[i] {
			diff++
			if !(i >= wipes[0] && i < wipes[0]+callLen) && !(i >= wipes[1] && i < wipes[1]+callLen) {
				t.Fatalf("byte %#x changed outside the two calls", i)
			}
		}
	}
	if diff == 0 || diff > 2*callLen {
		t.Errorf("%d bytes changed", diff)
	}
}

// The two jumps that show the logos are only touched when everything around them is the game we know.
func TestLogoLook(t *testing.T) {
	for _, s := range logoSpots {
		n := len(s.code)
		if s.code[n-2] != jumpIf || s.code[n-3] != 0xc0 || s.code[n-4] != 0x84 {
			t.Fatalf("spot %#x does not end in test al,al; jz: % x", s.rva, s.code[n-4:])
		}
		mem := append([]byte{}, s.code...)
		if logoLook(s, mem) != wiping {
			t.Fatalf("spot %#x: the game as it comes is not recognised", s.rva)
		}
		mem[n-2] = jump
		if logoLook(s, mem) != keeping {
			t.Fatalf("spot %#x: our change is not recognised", s.rva)
		}
		mem[n-2] = 0x75
		if logoLook(s, mem) != other {
			t.Fatalf("spot %#x: another jump taken for ours", s.rva)
		}
		for i := 0; i < n; i++ {
			if i == n-2 {
				continue
			}
			mem = append([]byte{}, s.code...)
			mem[i] ^= 0x01
			if logoLook(s, mem) != other {
				t.Fatalf("spot %#x: a different byte at %d was accepted", s.rva, i)
			}
		}
		if logoLook(s, s.code[:n-1]) != other {
			t.Fatalf("spot %#x: short memory accepted", s.rva)
		}
	}
	if logoSpots[0].rva != 0xd1b140 {
		t.Fatal("the jump that waits for the logos has to be changed first")
	}
}
