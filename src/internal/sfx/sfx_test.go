package sfx

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestSounds(t *testing.T) {
	dir := os.Getenv("RENASCIDO_SONS") // to listen to them: every sound is written there as a .wav
	for _, id := range All() {
		a := Render(id)
		top, sum := 0, 0
		for _, v := range a {
			top = max(top, int(v), -int(v))
			sum += int(v)
		}
		if want := int(makers[id].peak * 32767); top < want-2 || top > want {
			t.Errorf("%v: peak %d, want %d", id, top, want)
		}
		if s := float64(len(a)) / Rate; s < .01 || s > 3 {
			t.Errorf("%v: %.2f s", id, s)
		}
		if mean := sum / len(a); mean > 300 || mean < -300 {
			t.Errorf("%v: off centre by %d", id, mean)
		}
		if last := a[len(a)-1]; last > 200 || last < -200 {
			t.Errorf("%v: ends at %d, which snaps", id, last)
		}
		for i, v := range Render(id) {
			if v != a[i] {
				t.Fatalf("%v: not the same twice", id)
			}
		}
		if dir != "" {
			b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00")
			b = binary.LittleEndian.AppendUint32(b, Rate)
			b = binary.LittleEndian.AppendUint32(b, Rate*2)
			b = append(b, "\x02\x00\x10\x00data"...)
			b = binary.LittleEndian.AppendUint32(b, uint32(len(a)*2))
			b, _ = binary.Append(b, binary.LittleEndian, a)
			binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
			if err := os.WriteFile(filepath.Join(dir, id.String()+".wav"), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestMix(t *testing.T) {
	var m mixer
	buf := make([]int16, Rate/100)
	if m.fill(buf) {
		t.Error("something out of nothing")
	}
	m.add(Move, 100)
	m.add(Move, 50)
	if !m.fill(buf) {
		t.Fatal("silent")
	}
	one := Render(Move)
	for i, v := range buf {
		if want := int(one[i]) + int(one[i])*2500/10000; int(v) != want {
			t.Fatalf("at %d: %d, want %d", i, v, want)
		}
	}
	for range atOnce + 3 {
		m.add(Start, 100)
	}
	if len(m.voices) != atOnce {
		t.Error(len(m.voices))
	}
	for m.fill(buf) {
	}
}
