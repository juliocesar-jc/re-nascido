package gamepad

import "testing"

func TestSony(t *testing.T) {
	report := func(id byte, long, sticks, buttons int, x, y, face, other byte) []byte {
		r := make([]byte, long)
		r[0], r[sticks], r[sticks+1], r[buttons], r[buttons+1] = id, x, y, face, other
		return r
	}
	for _, c := range []struct {
		what                  string
		model                 int
		id                    byte
		long, sticks, buttons int
	}{
		{"DualShock 4 by cable", 4, 0x01, 64, 1, 5},
		{"DualShock 4 by Bluetooth", 4, 0x01, 547, 1, 5},
		{"DualShock 4 by Bluetooth, whole", 4, 0x11, 547, 3, 7},
		{"DualSense by cable", 5, 0x01, 64, 1, 8},
		{"DualSense by Bluetooth", 5, 0x01, 78, 1, 5},
		{"DualSense by Bluetooth, whole", 5, 0x31, 78, 2, 9},
	} {
		read := func(x, y, face, other byte) State {
			t.Helper()
			s, ok := parseSony(c.model, report(c.id, c.long, c.sticks, c.buttons, x, y, face, other))
			if !ok || s.PS != c.model {
				t.Fatalf("%s: not read", c.what)
			}
			return s
		}
		if s := read(128, 128, 8, 0); s.Buttons != 0 || s.X != 0 || s.Y != 0 || s.Way() != 0 {
			t.Errorf("%s at rest: %+v", c.what, s)
		}
		for face, want := range map[byte]uint16{0x28: A, 0x48: B, 0x18: X, 0x88: Y, 0: Up, 2: Right, 4: Down, 6: Left, 1: Up | Right, 0x20: A | Up} {
			if s := read(128, 128, face, 0); s.Buttons != want {
				t.Errorf("%s: %#x gives %#x, want %#x", c.what, face, s.Buttons, want)
			}
		}
		for other, want := range map[byte]uint16{1: LB, 2: RB, 0x10: View, 0x20: Menu, 0x40: L3, 0x80: R3, 0x0C: 0} {
			if s := read(128, 128, 8, other); s.Buttons != want {
				t.Errorf("%s: %#x gives %#x, want %#x", c.what, other, s.Buttons, want)
			}
		}
		for want, at := range map[int][2]byte{Up: {128, 0}, Down: {128, 255}, Left: {0, 128}, Right: {255, 128}} {
			if s := read(at[0], at[1], 8, 0); s.Way() != want {
				t.Errorf("%s: stick at %v: %+v", c.what, at, s)
			}
		}
	}
	for _, c := range []struct {
		model, long, sticks, triggers int
		id                            byte
	}{{4, 64, 1, 8, 1}, {4, 547, 3, 10, 0x11}, {5, 64, 1, 5, 1}, {5, 78, 1, 8, 1}, {5, 78, 2, 6, 0x31}} { // the right stick and the triggers
		r := make([]byte, c.long)
		r[0], r[c.sticks+2], r[c.sticks+3], r[c.triggers], r[c.triggers+1] = c.id, 255, 0, 77, 255
		if s, ok := parseSony(c.model, r); !ok || s.RX < 32000 || s.RY < 32000 || s.LT != 77 || s.RT != 255 {
			t.Errorf("model %d, %d bytes: %+v", c.model, c.long, s)
		}
	}
	for _, r := range [][]byte{nil, {0x01}, {0x02, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, {0x11, 0, 0}} {
		if _, ok := parseSony(4, r); ok {
			t.Errorf("read %v", r)
		}
	}
	if sonyModel(0x0CE6) != 5 || sonyModel(0x09CC) != 4 || sonyModel(0x0268) != 0 {
		t.Error("the wrong controllers")
	}
}

// Steam shows a PlayStation controller twice: what is held counts once.
func TestJoin(t *testing.T) {
	s := join(State{Buttons: A, X: 100, PS: 5}, State{Buttons: A | LB, X: -30000, Y: 5})
	if s != (State{Buttons: A | LB, X: -30000, Y: 5, PS: 5}) {
		t.Errorf("%+v", s)
	}
}
