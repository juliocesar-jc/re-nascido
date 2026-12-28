package save

import (
	"bytes"
	"testing"
)

func recordSave(bits ...bool) *Save {
	raw := make([]byte, (len(bits)+3)&^3)
	for i, on := range bits {
		if on {
			raw[i] = 1
		}
	}
	cleared := &member{name: murmur([]byte(clearedField)), list: true, kind: 2, size: 1, n: uint32(len(bits)), raw: raw}
	record := &object{class: recordSaveClass, fields: []*member{cleared}}
	rp := &member{name: murmur([]byte("_RP")), kind: 9, size: 8, n: 1, raw: le.AppendUint64(nil, uint64(disguise(5)))}
	cp := &member{name: murmur([]byte("accumulatedCP")), kind: 9, size: 8, n: 1, raw: le.AppendUint64(nil, uint64(disguise(9)))}
	rpF := &member{name: murmur([]byte("RPData")), kind: tObject, child: []*object{{class: 0x9bf974cb, fields: []*member{rp}}}}
	cpF := &member{name: murmur([]byte("ChallengeQuestSaveData")), kind: tObject, child: []*object{{class: 0x8b7fb2da, fields: []*member{cp}}}}
	obj := &member{name: murmur([]byte("SystemSaveData")), kind: tObject, child: []*object{record}}
	root := &object{class: 1, fields: []*member{rpF, cpF, obj}}
	mark, id := []byte("DSSSDSSS"), le.AppendUint64(nil, 1234567)
	newCipher(key).cbc(mark, true)
	newCipher(key).cbc(id, true)
	h := append([]byte("DSSS\x02\x00\x00\x00\x03\x00\x00\x00\x03\x00\x00\x00"), append(mark, id...)...)
	s := &Save{Account: 1234567, head: h, body: join([]entry{{42, root}})}
	s.rp, _ = find(s.body, 0x9bf974cb, "_RP")
	s.cp, _ = find(s.body, 0x8b7fb2da, "accumulatedCP")
	return s
}

func TestCleared(t *testing.T) {
	s := recordSave(false, true, false, false, true, false, false, false, false, false, false, true)
	got, err := s.Cleared()
	if err != nil || len(got) != 12 || !got[1] || !got[4] || !got[11] || got[0] || got[2] {
		t.Fatal(got, err)
	}
	changed, err := s.SetCleared(map[int]bool{1: true, 2: false, 12: true})
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	got, _ = s.Cleared()
	if !got[0] || got[1] || !got[4] || !got[11] || s.RP() != 5 || s.CP() != 9 {
		t.Fatal(got, s.RP(), s.CP())
	}
	before := bytes.Clone(s.body)
	if changed, err := s.SetCleared(map[int]bool{1: true, 12: true}); err != nil || changed || !bytes.Equal(before, s.body) {
		t.Fatal("changed what was already so")
	}
	if _, err := s.SetCleared(map[int]bool{13: true}); err == nil {
		t.Fatal("accepted an achievement out of the list")
	}
	g, err := Decode(s.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if bits, err := g.Cleared(); err != nil || !bits[0] || bits[1] || !bits[11] || g.Account != s.Account {
		t.Fatal(bits, err)
	}
	noRecord := &member{name: murmur([]byte("SystemSaveData")), kind: tObject, child: []*object{{class: 1}}}
	rpF := &member{name: murmur([]byte("RPData")), kind: tObject, child: []*object{{class: 0x9bf974cb, fields: []*member{
		{name: murmur([]byte("_RP")), kind: 9, size: 8, n: 1, raw: le.AppendUint64(nil, uint64(disguise(5)))}}}}}
	cpF := &member{name: murmur([]byte("ChallengeQuestSaveData")), kind: tObject, child: []*object{{class: 0x8b7fb2da, fields: []*member{
		{name: murmur([]byte("accumulatedCP")), kind: 9, size: 8, n: 1, raw: le.AppendUint64(nil, uint64(disguise(9)))}}}}}
	empty := &Save{body: join([]entry{{42, &object{class: 1, fields: []*member{rpF, cpF, noRecord}}}})}
	empty.rp, _ = find(empty.body, 0x9bf974cb, "_RP")
	empty.cp, _ = find(empty.body, 0x8b7fb2da, "accumulatedCP")
	if _, err := empty.Cleared(); err == nil {
		t.Fatal("accepted a save without the record list")
	}
}
