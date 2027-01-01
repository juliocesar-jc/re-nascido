package gamepad

// The controllers of the PlayStation 4 and 5 are not among those Windows calls Xbox ones: their reports are read as
// they come, by cable or by Bluetooth, and turned into the same State.

const sonyVendor = 0x054C

// sonyModel is 4 or 5 for a product of Sony that is a controller we read; 0 for anything else.
func sonyModel(product uint32) int {
	switch product {
	case 0x05C4, 0x09CC, 0x0BA0: // DualShock 4, its second version and its wireless adapter
		return 4
	case 0x0CE6, 0x0DF2: // DualSense and DualSense Edge
		return 5
	}
	return 0
}

// parseSony reads one report of a controller of model 4 or 5. ok = false for a report of another kind.
func parseSony(model int, r []byte) (State, bool) {
	if len(r) < 2 {
		return State{}, false
	}
	sticks, buttons := 1, 0 // where the two sticks and the two bytes of buttons are
	switch {
	case model == 4 && r[0] == 0x01: // by cable, or by Bluetooth before anyone asked for more
		buttons = 5
	case model == 4 && r[0] == 0x11: // by Bluetooth, the whole report
		sticks, buttons = 3, 7
	case model == 5 && r[0] == 0x31: // by Bluetooth, the whole report
		sticks, buttons = 2, 9
	case model == 5 && r[0] == 0x01 && len(r) == 64: // by cable
		buttons = 8
	case model == 5 && r[0] == 0x01: // by Bluetooth, the short one: laid out as the DualShock 4's
		buttons = 5
	default:
		return State{}, false
	}
	triggers := buttons + 3 // the DualShock 4 has them after the buttons, the DualSense's own reports after the sticks
	if buttons > sticks+4 {
		triggers = sticks + 4
	}
	if len(r) < max(buttons+2, triggers+2) {
		return State{}, false
	}
	s := State{PS: model, X: axis(r[sticks]), Y: -axis(r[sticks+1]), RX: axis(r[sticks+2]), RY: -axis(r[sticks+3]),
		LT: r[triggers], RT: r[triggers+1]}
	face, other := r[buttons], r[buttons+1]
	if hat := face & 0xF; hat < 8 { // eight ways, clockwise from up
		s.Buttons = [8]uint16{Up, Up | Right, Right, Right | Down, Down, Down | Left, Left, Left | Up}[hat]
	}
	for i, b := range []uint16{X, A, B, Y} { // square, cross, circle, triangle: as they sit on the pad of an Xbox
		if face&(0x10<<i) != 0 {
			s.Buttons |= b
		}
	}
	for i, b := range []uint16{LB, RB, 0, 0, View, Menu, L3, R3} { // the triggers say how far on their own
		if other&(1<<i) != 0 {
			s.Buttons |= b
		}
	}
	return s, true
}

// axis turns 0..255, resting at 128, into the range Windows uses.
func axis(v byte) int16 { return int16(max(-32767, (int(v)-128)*258)) }
