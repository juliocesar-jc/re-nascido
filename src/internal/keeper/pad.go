package keeper

import (
	"bytes"
	"encoding/binary"

	"renascido/internal/gamepad"
)

// The controllers of PlayStation.
//
// The game on the PC only knows the controllers Windows calls of an Xbox. It asks two things of them, each in one place:
// what sort of controller is there (XInputGetCapabilities) and how it is now (XInputGetState). We have both go first
// through a few lines of ours, put where the game's code has room to spare: while this program keeps saying how a
// controller of PlayStation is, they answer with it as the first controller; otherwise they ask Windows, as always.
//
// A third one is the game's own: how hard the controller shakes (XInputSetState). Our lines keep it where we can read it.
//
// What we say is only good for a moment. If this program closes, no button stays held: the controller just goes.
const (
	padStateJump = 0x4b351e1 // jmp [XInputGetState], and below the one of XInputGetCapabilities
	padCapsJump  = 0x4b351ed
	padShakeJump = 0x4b351e7 // and the one of XInputSetState
	padStateFrom = 0x4e6bb48 // where Windows wrote the address of each
	padCapsFrom  = 0x4e6bb50
	padShakeFrom = 0x4e6bb60

	padCode = 0x4e6aa40 // after the last of the game's code, in its last page
	padData = 0x7f1dc00 // after the last of its data, in the same way

	// In padData:
	padUntil   = 0x10 // until when what follows is good, in the time of KUSER_SHARED_DATA.InterruptTime
	padState   = 0x20 // XINPUT_STATE
	padCaps    = 0x30 // XINPUT_CAPABILITIES
	padReads   = 0x44 // how many times the game took it
	padShake   = 0x48 // XINPUT_VIBRATION, as the game last asked
	padShakeAt = 0x50 // the address of our lines for it; those of the others are the first two things here
	padText    = 0x58 // the ending for the names of the buttons
	padSize    = 0x60

	interruptTime = 0x7ffe0008 // the same place in every program
	padGood       = 10_000_000 // one second
)

// padLines are our lines for the three, and where those of the last two begin.
func padLines() (code []byte, caps, shake int) {
	rel := func(to int) { // the distance from the end of these four bytes
		code = binary.LittleEndian.AppendUint32(code, uint32(to-(padCode+len(code)+4)))
	}
	put := func(s string) { code = append(code, unhex(s)...) }
	ours := func(from int, answer func()) {
		put("85c9" + "7513") // another controller than the first: Windows
		put("b80800fe7f" + "488b00")
		put("483b05") // is what we said still good?
		rel(padData + padUntil)
		put("7302") // no: Windows
		at := len(code)
		put("eb06") // yes: over the next line
		put("ff25")
		rel(from)
		if len(code) != at+8 {
			panic("keeper: the lines for the controller do not add up")
		}
		answer()
	}
	ours(padStateFrom, func() {
		put("ff05")
		rel(padData + padReads)
		put("0f1005")
		rel(padData + padState)
		put("0f1102" + "31c0" + "c3")
	})
	next := func() int {
		for len(code)%16 != 0 {
			code = append(code, 0xcc)
		}
		return len(code)
	}
	caps = next()
	ours(padCapsFrom, func() {
		put("0f1005")
		rel(padData + padCaps)
		put("410f1100" + "8b05")
		rel(padData + padCaps + 16)
		put("41894010" + "31c0" + "c3")
	})
	shake = next()
	ours(padShakeFrom, func() {
		put("8b02" + "8905")
		rel(padData + padShake)
		put("31c0" + "c3")
	})
	return code, caps, shake
}

// padJump is one of the game's three jumps, going where the eight bytes at "to" say.
func padJump(at, to int) []byte {
	return binary.LittleEndian.AppendUint32([]byte{0xff, 0x25}, uint32(to-(at+6)))
}

// padReady puts our lines in a game we know. ok = false leaves it as it was.
func padReady(m memory, base uint64) (ok bool) {
	at := func(rva int) uint64 { return base + uint64(rva) }
	code, caps, shake := padLines()
	jumps := []struct{ at, from, to int }{{padStateJump, padStateFrom, padData}, {padCapsJump, padCapsFrom, padData + 8}, {padShakeJump, padShakeFrom, padData + padShakeAt}}
	there := m.read(at(padCode), len(code))
	mine, ready := bytes.Equal(there, code), true
	for _, j := range jumps {
		now := m.read(at(j.at), 6)
		if !bytes.Equal(now, padJump(j.at, j.to)) {
			if ready = false; !bytes.Equal(now, padJump(j.at, j.from)) {
				return false
			}
		}
	}
	if mine && ready {
		return true // from before this program was opened again
	}
	empty := func(b []byte, n int) bool { return len(b) == n && len(bytes.Trim(b, "\x00")) == 0 }
	if !mine && (!empty(there, len(code)) || !empty(m.read(at(padData), padSize), padSize)) {
		return false
	}
	data := make([]byte, padSize)
	binary.LittleEndian.PutUint64(data, at(padCode))
	binary.LittleEndian.PutUint64(data[8:], at(padCode+caps))
	binary.LittleEndian.PutUint64(data[padShakeAt:], at(padCode+shake))
	copy(data[padCaps:], []byte{1, 1, 0, 0, 0xff, 0xf3, 0xff, 0xff, 0xff, 0x7f, 0xff, 0x7f, 0xff, 0x7f, 0xff, 0x7f, 0xff, 0xff, 0xff, 0xff}) // a plain controller, with everything
	if !m.write(at(padData), data) || !m.write(at(padCode), code) ||
		!bytes.Equal(m.read(at(padCode), len(code)), code) || !bytes.Equal(m.read(at(padData), padSize), data) {
		return false
	}
	// Only now the jumps, and of each only the distance: four bytes, which change at once.
	for _, j := range jumps {
		if !m.write(at(j.at+2), padJump(j.at, j.to)[2:]) {
			return false
		}
	}
	return true
}

// The drawings of the buttons. For each one the game puts together the name of the button and an ending, which says of which
// controller; with none, Xbox. Only on a PlayStation or a Stadia does it put one: padGate is where it asks for the Stadia, and there
// the answer is turned around. padEnding is where it then takes the ending it chose when it opened, which on a PC is none: there it
// is made to take the one we point to, that of PlayStation, which is among its texts.
const (
	padGate   = 0x113a42e // in the same place: cmp eax, 7; setz al. Of it only one byte changes
	padEnding = 0x113a9d7 // MessageManager.convertIconTagGamepad: mov r8, [rsi+0x88]
	padTexts  = 0x7c7e3e0 // the game's texts
	padPSText = 0x14910   // the ending of PlayStation among them, as updateIconTagSuffix takes it
)

var (
	padXboxEnding = unhex("4c8b8688000000")
	padGateShut   = unhex("83f8070f94c0")
	padGateOpen   = unhex("83f8070f95c0")
)

func padPSEnding() []byte {
	return binary.LittleEndian.AppendUint32(unhex("4c8b05"), uint32(int32(padData+padText-(padEnding+7))))
}

// padFace makes the buttons be drawn as those of PlayStation, or of Xbox again. text is the ending now in use, "" for the
// game's own. ok = false when this game is another, or has not read its texts yet.
func padFace(m memory, base uint64, ps bool) (text string, ok bool) {
	gate, ending := m.read(base+padGate, 6), m.read(base+padEnding, 7)
	if !bytes.Equal(gate, padGateShut) && !bytes.Equal(gate, padGateOpen) || !bytes.Equal(ending, padXboxEnding) && !bytes.Equal(ending, padPSEnding()) {
		return "", false
	}
	put := func(at uint64, now, want []byte) bool { return bytes.Equal(now, want) || m.write(base+at, want) }
	// Behind a shut gate nobody takes the ending: it is changed first when opening, and last when shutting.
	if !ps {
		return "", put(padGate, gate, padGateShut) && put(padEnding, ending, padXboxEnding)
	}
	at := padPointer(m, padPointer(m, base+padTexts)+padPSText)
	if text = padString(m, at); text == "" || !m.write(base+padData+padText, binary.LittleEndian.AppendUint64(nil, at)) {
		return "", false
	}
	return text, put(padEnding, ending, padPSEnding()) && put(padGate, gate, padGateOpen)
}

func padPointer(m memory, at uint64) uint64 {
	if b := m.read(at, 8); b != nil {
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}

// padString reads a short text of the game; "" when there is none at that address.
func padString(m memory, at uint64) string {
	h := m.read(at+0x10, 4)
	if at < 0x10000 || h == nil {
		return ""
	}
	n := binary.LittleEndian.Uint32(h)
	if n == 0 || n > 16 {
		return ""
	}
	b := m.read(at+0x14, int(2*n))
	if b == nil {
		return ""
	}
	r := make([]byte, n)
	for i := range r {
		if r[i] = b[2*i]; b[2*i+1] != 0 || r[i] < ' ' || r[i] > '~' {
			return ""
		}
	}
	return string(r)
}

// padShaking is how hard the game wants the controller to shake: the big motor and the small one, from 0 to 255.
func padShaking(m memory, base uint64) (big, small uint8) {
	b := m.read(base+padData+padShake, 4)
	if b == nil {
		return 0, 0
	}
	return b[1], b[3]
}

// padTell says how the controller is, for the next second.
func padTell(m memory, base uint64, n uint32, s gamepad.State) bool {
	now := m.read(interruptTime, 8)
	if now == nil {
		return false
	}
	b := binary.LittleEndian.AppendUint64(nil, binary.LittleEndian.Uint64(now)+padGood)
	b = append(b, make([]byte, 8)...)
	b = binary.LittleEndian.AppendUint32(b, n)
	b = binary.LittleEndian.AppendUint16(b, s.Buttons)
	b = append(b, s.LT, s.RT)
	for _, v := range []int16{s.X, s.Y, s.RX, s.RY} {
		b = binary.LittleEndian.AppendUint16(b, uint16(v))
	}
	return m.write(base+padData+padUntil, b)
}

// padLeave gives the first place back to Windows at once.
func padLeave(m memory, base uint64) { m.write(base+padData+padUntil, make([]byte, 8)) }
