package overlay

import (
	"encoding/binary"
	"math"
	"unsafe"

	"syscall"
)

var pPlaySound = syscall.NewLazyDLL("winmm.dll").NewProc("PlaySoundW")

// chime sounds when an achievement begins to show, as loud as the player wants the sounds.
func (o *Overlay) chime() {
	b := chimes(100 - o.state().SoundCut)
	if b == nil || o.apart.hidden {
		return
	}
	ringing = b                                                           // Windows reads it while it sounds
	pPlaySound.Call(uintptr(unsafe.Pointer(&ringing[0])), 0, 0x1|0x2|0x4) // now and without waiting, from memory
}

var ringing []byte

// chimes is a small WAV made here: two soft bells. nil = nothing to hear.
func chimes(volume int) []byte {
	if volume <= 0 {
		return nil
	}
	loud := .11 * float64(volume*volume) / 10000 // as in internal/sfx
	const rate = 22050
	n := rate * 9 / 10
	b := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(36+2*n))...)
	b = append(b, "WAVEfmt "...)
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(2 * rate), uint16(2), uint16(16)} {
		b, _ = binary.Append(b, binary.LittleEndian, v)
	}
	b = binary.LittleEndian.AppendUint32(append(b, "data"...), uint32(2*n))
	bell := func(t, hz float64) float64 {
		if t < 0 {
			return 0
		}
		return min(1, t*400) * math.Exp(-5.5*t) * (math.Sin(2*math.Pi*hz*t) + .3*math.Sin(4*math.Pi*hz*t)*math.Exp(-6*t))
	}
	for i := range n {
		t := float64(i) / rate
		v := loud * (bell(t, 880) + bell(t-.13, 1318.5))
		b = binary.LittleEndian.AppendUint16(b, uint16(int16(v*32767)))
	}
	return b
}
