package save

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func field(b []byte, class uint32, name string, v int64) []byte {
	if class != 0 {
		b = le.AppendUint32(b, class)
	}
	b = le.AppendUint32(le.AppendUint32(le.AppendUint32(b, murmur([]byte(name))), 9), 8)
	for len(b)%8 != 0 {
		b = append(b, 0xee)
	}
	return le.AppendUint64(b, uint64(v))
}

func sample(rp, cp int32) []byte {
	b := field(make([]byte, 16), 0x9bf974cb, "_RP", disguise(rp))
	b = field(b, 0, "_RPTicketFromStore", 0)
	b = field(b, 0x8b7fb2da, "accumulatedCP", disguise(cp))
	b = append(b, 1, 2, 3, 4) // a tail shorter than a block
	c := newCipher(key)
	mark, id := []byte("DSSSDSSS"), le.AppendUint64(nil, 1234567)
	c.cbc(mark, true)
	c.cbc(id, true)
	h := append([]byte("DSSS\x02\x00\x00\x00\x03\x00\x00\x00\x03\x00\x00\x00"), append(mark, id...)...)
	return (&Save{head: h, body: b}).Encode()
}

func TestBlowfish(t *testing.T) { // Eric Young's published vectors
	if l, r := newCipher(make([]byte, 8)).encrypt(0, 0); l != 0x4EF99745 || r != 0x6198DD78 {
		t.Fatalf("%08X %08X", l, r)
	}
	if l, r := newCipher(bytes.Repeat([]byte{0xff}, 8)).encrypt(0xffffffff, 0xffffffff); l != 0x51866FD5 || r != 0xB85ECB8A {
		t.Fatalf("%08X %08X", l, r)
	}
}

func TestMax(t *testing.T) {
	for _, v := range []int32{0, 1, 10, 7800, 65535, 65536, MaxCP, MaxRP} {
		if reveal(disguise(v)) != v {
			t.Fatal(v)
		}
	}
	f := sample(7800, 0)
	s, err := Decode(f)
	if err != nil || s.Account != 1234567 || s.RP() != 7800 || s.CP() != 0 {
		t.Fatal(s, err)
	}
	if !bytes.Equal(s.Encode(), f) {
		t.Fatal("round trip changed the file")
	}
	before := bytes.Clone(s.body)
	s.Max()
	diff := 0
	for i := range before {
		if before[i] != s.body[i] && !(i >= s.rp && i < s.rp+8) && !(i >= s.cp && i < s.cp+8) {
			diff++
		}
	}
	g, err := Decode(s.Encode())
	if err != nil || diff != 0 || g.RP() != MaxRP || g.CP() != MaxCP || g.Account != 1234567 {
		t.Fatal(g, err, diff)
	}
	for _, i := range []int{0, 5, 20, 28, 40, len(f) - 1} { // a damaged file is refused
		bad := bytes.Clone(f)
		bad[i] ^= 1
		if _, err := Decode(bad); err == nil {
			t.Fatal("accepted damage at", i)
		}
	}
}

func TestReadWrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "data00-1.bin")
	if err := Write(p, sample(5, 5)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(p, 1234567); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(p, 1); err == nil {
		t.Fatal("accepted another account's save")
	}
}

// RENASCIDO_SAVE=<copy of a real save> checks the format against it.
func TestRealSave(t *testing.T) {
	p := os.Getenv("RENASCIDO_SAVE")
	if p == "" {
		t.Skip()
	}
	f, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(s.Encode(), f) {
		t.Fatal("round trip changed the file")
	}
	t.Log("rp", s.RP(), "cp", s.CP())
	s.Max()
	n := s.Unlock()
	t.Log("items given:", n)
	all, ok := parse(s.body)
	if !ok {
		t.Fatal("save does not parse after Unlock")
	}
	unlocked, bad := 0, 0
	seen := map[uint32]bool{}
	each(all, abilityDataClass, func(o *object) {
		u := o.get("unlockabilities")
		if u == nil || len(u.child) == 0 {
			t.Fatal("unlockabilities empty after Unlock")
		}
		for _, p := range u.child {
			tag, _ := abilityValue(p.get("abilityTag"))
			lv, _ := p.get("currentLV").int32Value()
			if tag != 0 {
				unlocked++
				seen[tag] = true
				if int(lv) != abilityMaxByTag[tag] {
					bad++
				}
			}
		}
		eq := o.get("allCharacterEquipAbilities")
		if eq == nil || len(eq.child) == 0 {
			t.Fatal("allCharacterEquipAbilities empty after Unlock")
		}
		for _, c := range eq.child {
			for _, name := range []string{"equippedAbilities", "equippedAbilities2", "equippedAbilities3"} {
				for _, p := range c.get(name).child {
					tag, _ := abilityValue(p.get("abilityTag"))
					lv, _ := p.get("currentLV").int32Value()
					if tag != 0 && int(lv) != abilityMaxByTag[tag] {
						bad++
					}
				}
			}
		}
	})
	if len(seen) != len(abilityTable) || unlocked < len(abilityTable) || bad != 0 {
		t.Fatalf("RE Coins after Unlock: distinct=%d entries=%d notMax=%d (catalog %d)", len(seen), unlocked, bad, len(abilityTable))
	}
	t.Logf("RE Coins: %d distinct tags unlocked and at max level", len(seen))
	g, err := Decode(s.Encode())
	if err != nil || n < 0 || g.RP() != MaxRP || g.CP() != MaxCP || g.Account != s.Account || g.Unlock() != 0 {
		t.Fatal(g, n, err)
	}
	if out := os.Getenv("RENASCIDO_SAVE_OUT"); out != "" {
		os.WriteFile(out, g.body, 0o600)
	}
}
