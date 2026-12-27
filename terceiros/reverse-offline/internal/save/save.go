// Package save changes the player's own Re:Verse save (win64_save/data00-1.bin): RP, battle pass points and the items
// the game sells for RP. The file keeps its owner: the encrypted account id in it is checked, never written. What the
// save says about store content (DLC, Premium Pass) is not touched.
//
// Layout: "DSSS", version 2, flags 3, cipher 3; the marker "DSSSDSSS" and the Steam account id, each its own
// Blowfish block; from byte 32 one Blowfish-CBC stream (little-endian words, IV 0, a tail shorter than a block
// stays plain); the last 4 bytes are the murmur3 of everything before them.
package save

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const (
	MaxRP = 999999 // the game's own limit
	MaxCP = 208170 // points of level 120, the last one: 1800 per level, less on the first nine
	head  = 32
)

var key = []byte("K<>$cl%isqA|~nV4W5~3z_Q)j]5DHdB9sb{cI9Hn&Gqc-zO8O6zf")

var errFormat = errors.New("o save não está no formato que eu conheço, então não mexi nele")

var le = binary.LittleEndian

// Save is one decoded save file.
type Save struct {
	Account uint32 // the Steam account it belongs to
	head    []byte
	body    []byte // decrypted
	rp, cp  int    // where the two values are in body
}

// Murmur3 (32 bits, seed -1) names the fields and closes the file.
func murmur(b []byte) uint32 {
	h, n := uint32(0xffffffff), uint32(len(b))
	mix := func(k uint32) uint32 { return bits.RotateLeft32(k*0xcc9e2d51, 15) * 0x1b873593 }
	for ; len(b) >= 4; b = b[4:] {
		h = bits.RotateLeft32(h^mix(le.Uint32(b)), 13)*5 + 0xe6546b64
	}
	var k uint32
	for i, c := range b {
		k |= uint32(c) << (8 * i)
	}
	h ^= mix(k) ^ n
	h = (h ^ h>>16) * 0x85ebca6b
	h = (h ^ h>>13) * 0xc2b2ae35
	return h ^ h>>16
}

// find returns where the value of an int64 field is: name hash, type 9 (int64), size 8, value aligned to 8.
// The field must be right in the object of the given class and appear once in the file.
func find(b []byte, class uint32, field string) (int, error) {
	pat := le.AppendUint32(le.AppendUint32(le.AppendUint32(nil, murmur([]byte(field))), 9), 8)
	at := bytes.Index(b, pat)
	cl := bytes.Index(b, le.AppendUint32(nil, class))
	if at < 0 || cl < 0 || cl > at || at%4 != 0 || bytes.Contains(b[at+1:], pat) {
		return 0, errFormat
	}
	v := (at + len(pat) + 7) &^ 7
	if v+8 > len(b) {
		return 0, errFormat
	}
	return v, nil
}

// The game keeps these numbers disguised: moved by 2^31 with the 16-bit halves swapped; 0 stays 0.
func disguise(v int32) int64 {
	if v == 0 {
		return 0
	}
	return int64(int32(bits.RotateLeft32(uint32(v)^1<<31, 16) ^ 1<<31))
}

func reveal(v int64) int32 {
	if v == 0 {
		return 0
	}
	return int32(bits.RotateLeft32(uint32(v)^1<<31, 16) ^ 1<<31)
}

// Decode opens a save file's bytes; every check must pass.
func Decode(f []byte) (*Save, error) {
	if len(f) < head+16 || !bytes.Equal(f[:16], []byte("DSSS\x02\x00\x00\x00\x03\x00\x00\x00\x03\x00\x00\x00")) ||
		le.Uint32(f[len(f)-4:]) != murmur(f[:len(f)-4]) {
		return nil, errFormat
	}
	c := newCipher(key)
	mark, id := bytes.Clone(f[16:24]), bytes.Clone(f[24:32])
	c.cbc(mark, false)
	c.cbc(id, false)
	if string(mark) != "DSSSDSSS" || le.Uint32(id[4:]) != 0 {
		return nil, errFormat
	}
	s := &Save{Account: le.Uint32(id), head: bytes.Clone(f[:head]), body: bytes.Clone(f[head : len(f)-4])}
	c.cbc(s.body, false)
	var err error
	if s.rp, err = find(s.body, 0x9bf974cb, "_RP"); err != nil { // RPManager.RPDataSaver.RPData
		return nil, err
	}
	if s.cp, err = find(s.body, 0x8b7fb2da, "accumulatedCP"); err != nil { // ChallengeQuestSaveData
		return nil, err
	}
	if rp, cp := s.RP(), s.CP(); rp < 0 || rp > MaxRP || cp < 0 || cp > 10*MaxCP {
		return nil, errFormat
	}
	return s, nil
}

// Encode is the inverse of Decode.
func (s *Save) Encode() []byte {
	b := bytes.Clone(s.body)
	newCipher(key).cbc(b, true)
	f := append(bytes.Clone(s.head), b...)
	return le.AppendUint32(f, murmur(f))
}

func (s *Save) RP() int { return int(reveal(int64(le.Uint64(s.body[s.rp:])))) }
func (s *Save) CP() int { return int(reveal(int64(le.Uint64(s.body[s.cp:])))) }

// Max fills RP and takes the battle pass to the last level (never down).
func (s *Save) Max() {
	le.PutUint64(s.body[s.rp:], uint64(disguise(MaxRP)))
	if s.CP() < MaxCP {
		le.PutUint64(s.body[s.cp:], uint64(disguise(MaxCP)))
	}
}

// Read opens the save at path and checks that it belongs to account.
func Read(path string, account uint32) (*Save, []byte, error) {
	f, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	s, err := Decode(f)
	if err == nil && s.Account != account {
		err = errors.New("o save é de outra conta da Steam")
	}
	return s, f, err
}

// Write replaces path in one step, so a crash leaves the old or the new file, never half of one. Concurrent
// writers get separate temporary files, so they cannot overwrite each other's half-written file.
func Write(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".novo-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	fail := func(err error) error {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if _, err = f.Write(b); err != nil {
		return fail(err)
	}
	if err = f.Sync(); err != nil {
		return fail(err)
	}
	if err = f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if got, err := os.ReadFile(tmp); err != nil || !bytes.Equal(got, b) {
		os.Remove(tmp)
		return fmt.Errorf("o arquivo gravado não confere: %s", path)
	}
	if err = replaceFile(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// replaceFile swaps the finished temporary file into place. On Windows a reader (antivirus, the game, another
// process reading the progress) can briefly block the rename with a sharing violation; retry for a moment instead
// of reporting a write failure after the file was already complete.
func replaceFile(tmp, path string) error {
	err := os.Rename(tmp, path)
	if runtime.GOOS != "windows" {
		return err
	}
	for i := 0; err != nil && i < 100; i++ {
		time.Sleep(5 * time.Millisecond)
		err = os.Rename(tmp, path)
	}
	return err
}
