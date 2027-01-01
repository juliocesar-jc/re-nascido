package gamepad

import (
	"encoding/binary"
	"hash/crc32"
	"sync/atomic"
)

// What is said to a controller of PlayStation to make it shake. Each kind has a report of its own for the cable and
// another for Bluetooth, and this one ends with a sum that the controller checks.

// shakeReport is the report for a controller of model 4 or 5, size being the longest Windows takes for it: some 48 bytes
// by cable, more than 500 by Bluetooth. nil = we do not know how. n counts the reports.
func shakeReport(model, size int, big, small, n uint8) []byte {
	if size < 32 || model == 5 && size < 48 {
		return nil
	}
	r := make([]byte, size)
	air := size >= 78
	switch {
	case model == 4 && !air:
		r[0], r[1] = 0x05, 0x01 // only the motors: the light stays as it is
		r[4], r[5] = small, big
	case model == 4:
		r[0], r[1], r[3] = 0x11, 0xC0, 0x01
		r[6], r[7] = small, big
	case model == 5 && !air:
		r[0], r[1] = 0x02, 0x03 // the motors, moved as those of a DualShock 4
		r[3], r[4] = small, big
	case model == 5:
		r[0], r[1], r[2], r[3] = 0x31, n<<4, 0x10, 0x03
		r[5], r[6] = small, big
	default:
		return nil
	}
	if air {
		sum := crc32.Update(crc32.ChecksumIEEE([]byte{0xA2}), crc32.IEEETable, r[:74])
		binary.LittleEndian.PutUint32(r[74:], sum)
	}
	return r
}

var busy atomic.Bool

// SetBusy tells that the controller is being used for something of ours over the game, and Busy asks it.
func SetBusy(on bool) { busy.Store(on) }
func Busy() bool      { return busy.Load() }
