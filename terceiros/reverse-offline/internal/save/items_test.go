package save

import (
	"bytes"
	"testing"
)

// shelf is a save with the five lists, and with values that need 8-byte alignment after them.
func shelf(broken bool) *Save {
	num := func(name string, n ...uint32) *member {
		l := &member{name: murmur([]byte(name)), list: true, kind: tEnum, size: 4}
		l.add(n)
		return l
	}
	objs := func(name string, o ...*object) *member {
		return &member{name: murmur([]byte(name)), list: true, kind: tObject, size: 8, objects: 1, n: uint32(len(o)), child: o}
	}
	long := func(name string, v int64) *member {
		return &member{name: murmur([]byte(name)), kind: 9, size: 8, n: 1, raw: le.AppendUint64(nil, uint64(v))}
	}
	yes := &member{name: 7, kind: 2, size: 1, n: 1, raw: []byte{1, 0xaa, 0xbb, 0xcc}} // junk after a true/false is kept
	text := &member{name: 8, kind: tText, size: 2, n: 3, raw: []byte("a\x00b\x00\x00\x00zz")}
	mine := &object{class: oneCostume, fields: []*member{number("Character", 1), num("UnlockedCostume", 1)}}
	pose := &object{class: onePose, fields: []*member{number("CharacterType", 1), number("MotionSet", 3)}}
	root := &object{class: 1, fields: []*member{yes, text, objs("list",
		&object{class: costumeSave, fields: []*member{objs("CheckedCostumeDataList", mine), objs("CheckedWeaponCostumeDataList")}},
		&object{class: charmSave, fields: []*member{num("UnlockGunBuddies", 0xfffe)}},
		&object{class: 0x9bf974cb, fields: []*member{long("_RP", disguise(5))}},
		&object{class: paperSave, fields: []*member{num("UnlockWallpapers", 0)}},
		&object{class: poseSave, fields: []*member{objs("UnlockedMotion", pose)}},
		&object{class: 0x8b7fb2da, fields: []*member{long("accumulatedCP", disguise(9))}},
	)}}
	if broken {
		root.fields[2].child = root.fields[2].child[1:]
	}
	s := &Save{body: join([]entry{{42, root}})}
	s.rp, _ = find(s.body, 0x9bf974cb, "_RP")
	s.cp, _ = find(s.body, 0x8b7fb2da, "accumulatedCP")
	return s
}

func TestUnlock(t *testing.T) {
	s := shelf(false)
	want := len(charms) + len(wallpapers) - 1 // one costume or one pose was there, see below
	for _, c := range posesFor {
		want += len(posesOf(c))
	}
	want-- // the other one
	for _, l := range [][]owned{costumes, weaponSkins} {
		for _, w := range l {
			want += len(w.items)
		}
	}
	if n := s.Unlock(); n != want || s.RP() != 5 || s.CP() != 9 || s.Unlock() != 0 {
		t.Fatal(n, want, s.RP(), s.CP())
	}
	all, ok := parse(s.body)
	if !ok || !bytes.Contains(s.body, []byte{0xaa, 0xbb, 0xcc}) {
		t.Fatal("the save does not read back")
	}
	each(all, oneCostume, func(o *object) {
		if o.get("Character").value() == 1 && o.get("UnlockedCostume").n != 2 {
			t.Error("the costume that was there is gone, or the new one is missing")
		}
	})
	s = shelf(true)
	before := bytes.Clone(s.body)
	if s.Unlock() != -1 || !bytes.Equal(before, s.body) {
		t.Error("changed a save it does not know")
	}
	s.body = s.body[:len(s.body)-4]
	if s.Unlock() != -1 {
		t.Error("accepted a cut save")
	}
}

// What comes with everyone from the start (0) is not something to unlock.
func TestNothingFromTheStart(t *testing.T) {
	for _, l := range [][]owned{costumes, weaponSkins} {
		for _, w := range l {
			if len(w.items) == 0 || w.items[0] == 0 {
				t.Error(w)
			}
		}
	}
	if n := len(posesOf(1)); n != 55 {
		t.Error("poses:", n)
	}
}
