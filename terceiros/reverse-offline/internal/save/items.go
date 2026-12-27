package save

import (
	"bytes"
	"slices"
)

// Everything there is to unlock, by the numbers the save knows it by: what the shop sold for RP and what came with the
// battle pass, free and premium, of every season. The costumes sold on Steam are not kept in the save: they are there
// when the game sees their pack (internal/setup/packs.go), and so is the use of what came with the Premium Pass.

type owned struct {
	who   uint32 // the character, the creature or the weapon
	items []uint32
}

var costumes = []owned{
	{1, ids(1, 2)}, {2, ids(1, 2)}, {3, ids(1, 2)}, {4, ids(1, 2)}, {6, ids(1, 2)}, {7, ids(1, 3)},
	{8, ids(1)}, {9, ids(1)}, {10, ids(1)}, {11, ids(1)}, {12, ids(1)},
	{0x3ea, ids(1)}, {0x3eb, ids(1)}, {0x3ec, ids(1)}, {0x3ed, ids(1)}, // creatures
}

// weaponSkins are 1 to 6 for every weapon; 0 is the weapon as it comes.
var weaponSkins = func() (l []owned) {
	for _, w := range ids(0x100, 0x200, 0x300, 0x400, 0x500, 0x600, 0x800, 0x900, 0x5000, 0x6000, 0x6100, 0x6200, 0x6300,
		0x8100, 0x8300, 0x8400) {
		l = append(l, owned{w, ids(1, 2, 3, 4, 5, 6)})
	}
	return l
}()

var charms = ids(
	0x0, 0x1, 0x2, 0x3, 0x4, 0x5, 0x6, 0x7, 0x8, 0x9, 0x10, 0x11, 0x100, 0x101, 0x102, 0x103, 0x104, 0x105, 0x200,
	0x201, 0x202, 0x203, 0x204, 0x205, 0x206, 0x1000, 0x1001, 0x1002, 0x1003, 0x1004, 0x1005, 0x1006, 0x1007, 0x1008,
	0x1009, 0x1010, 0x1011, 0x1012, 0x1100, 0x1101, 0x1102, 0x1103, 0x1104, 0x1105, 0x1201, 0x1202, 0x1203, 0x1204,
	0x1205, 0x1206, 0x1207, 0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x2010,
	0x2011, 0x2012, 0x2100, 0x2101, 0x2102, 0x2103, 0x2104, 0x2105, 0x2200, 0x2201, 0x2202, 0x2203, 0x2204, 0x2205,
	0x2206, 0x3000, 0x3001, 0x3002, 0x3003, 0x3004, 0x3005, 0x3006, 0x3007, 0x3008, 0x3009, 0x3010, 0x3011, 0x3100,
	0x3101, 0x3102, 0x3103, 0x3104, 0x3105, 0x3200, 0x3201, 0x3202, 0x3203, 0x3204, 0x3205, 0x3206)

var wallpapers = ids(
	0x1001, 0x1002, 0x1003, 0x1004, 0x1005, 0x1006, 0x1007, 0x1008, 0x1009, 0x1010, 0x1012, 0x1013, 0x1014, 0x1015,
	0x1016, 0x1017, 0x1018, 0x2201, 0x2202, 0x2203, 0x2204, 0x2205, 0x2206, 0x2207, 0x2208, 0x2209, 0x2210, 0x2211,
	0x2212, 0x2213, 0x2214, 0x2215, 0x2216, 0x2217, 0x2301, 0x2302, 0x3001, 0x3002, 0x3003, 0x3004, 0x3005, 0x3006,
	0x3007, 0x3008, 0x3010, 0x3013, 0x5001, 0x6001)

// poses go from 1 to lastPose, without the ones in noPose, and two characters have fewer.
const lastPose = 0x38

var (
	posesFor = ids(1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12)
	noPose   = map[uint32][]uint32{0: ids(0x19), 4: ids(0x2f), 6: ids(0x7, 0xf, 0x2b, 0x2d, 0x2f, 0x32, 0x33, 0x37)}
)

func posesOf(who uint32) (l []uint32) {
	for p := uint32(1); p <= lastPose; p++ {
		if !slices.Contains(noPose[0], p) && !slices.Contains(noPose[who], p) {
			l = append(l, p)
		}
	}
	return l
}

func ids(n ...uint32) []uint32 { return n }

// Classes of the game, as they are written in the save.
const (
	costumeSave = 0xf013fb3b // CostumeManager.REVERSEGameSaveData
	oneCostume  = 0xfca0150d // CostumeManager.CheckedCostumeData
	oneWeapon   = 0x5fde92fa // CostumeManager.CheckedWeaponCostumeData
	charmSave   = 0xc22a69b9 // GunBuddyManager.GunBuddySaveData
	paperSave   = 0x5b05dd91 // WallpaperManager.WallpaperSaveData
	poseSave    = 0xf716817d // VictoryMotionManager.VictoryMotionSaveData
	onePose     = 0xec08aaf5 // VictoryMotionManager.MotionData
)

func number(name string, v uint32) *member {
	return &member{name: murmur([]byte(name)), kind: tEnum, size: 4, n: 1, raw: le.AppendUint32(nil, v)}
}

func (f *member) value() uint32 {
	if f == nil || f.list || f.kind != tEnum || len(f.raw) != 4 {
		return list
	}
	return le.Uint32(f.raw)
}

// add puts in a list of numbers the ones it does not have.
func (f *member) add(items []uint32) (n int) {
	var have []uint32
	for i := 0; i+4 <= len(f.raw); i += 4 {
		have = append(have, le.Uint32(f.raw[i:]))
	}
	for _, x := range items {
		if !slices.Contains(have, x) {
			f.raw, have, n = le.AppendUint32(slices.Clip(f.raw), x), append(have, x), n+1
		}
	}
	f.n = uint32(len(have))
	return n
}

func numbers(f *member) bool {
	return f != nil && f.list && f.objects == 0 && f.kind == tEnum && f.size == 4
}
func objects(f *member) bool { return f != nil && f.list && f.objects == 1 && f.kind == tObject }

// give adds what is missing to a list with one object for each character or weapon.
func give(f *member, class uint32, who string, all []owned) (n int) {
	const items = "UnlockedCostume"
next:
	for _, w := range all {
		for _, o := range f.child {
			if l := o.get(items); o.get(who).value() == w.who && numbers(l) {
				n += l.add(w.items)
				continue next
			}
		}
		l := &member{name: murmur([]byte(items)), list: true, kind: tEnum, size: 4}
		n += l.add(w.items)
		f.child = append(f.child, &object{class: class, fields: []*member{number(who, w.who), l}})
	}
	f.n = uint32(len(f.child))
	return n
}

func givePoses(f *member) (n int) {
	have := map[[2]uint32]bool{}
	for _, o := range f.child {
		have[[2]uint32{o.get("CharacterType").value(), o.get("MotionSet").value()}] = true
	}
	for _, c := range posesFor {
		for _, p := range posesOf(c) {
			if have[[2]uint32{c, p}] {
				continue
			}
			f.child = append(f.child, &object{class: onePose, fields: []*member{number("CharacterType", c), number("MotionSet", p)}})
			n++
		}
	}
	f.n = uint32(len(f.child))
	return n
}

// Unlock gives everything there is to unlock, and says how many items were missing. A save it does not understand
// from end to end is left as it is (-1).
func (s *Save) Unlock() int {
	body := bytes.Clone(s.body) // validate and build aside: a save we do not understand stays byte for byte as it was
	all, ok := parse(body)
	if !ok {
		return -1
	}
	n, lists := 0, 0
	in := func(class uint32, name string, fits func(*member) bool, f func(*member) int) {
		each(all, class, func(o *object) {
			if l := o.get(name); fits(l) {
				n, lists = n+f(l), lists+1
			}
		})
	}
	in(costumeSave, "CheckedCostumeDataList", objects, func(l *member) int { return give(l, oneCostume, "Character", costumes) })
	in(costumeSave, "CheckedWeaponCostumeDataList", objects, func(l *member) int { return give(l, oneWeapon, "WeaponType", weaponSkins) })
	in(charmSave, "UnlockGunBuddies", numbers, func(l *member) int { return l.add(charms) })
	in(paperSave, "UnlockWallpapers", numbers, func(l *member) int { return l.add(wallpapers) })
	in(poseSave, "UnlockedMotion", objects, givePoses)
	if lists != 5 {
		return -1
	}
	coins, ok := unlockAbilities(all)
	if !ok {
		return -1
	}
	n += coins
	if n == 0 {
		return 0
	}
	out := join(all)
	again, ok := parse(out)
	if !ok || len(again) != len(all) {
		return -1
	}
	rp, err := find(out, 0x9bf974cb, "_RP")
	cp, err2 := find(out, 0x8b7fb2da, "accumulatedCP")
	if err != nil || err2 != nil || !same(s.body[s.rp:s.rp+8], out[rp:rp+8]) || !same(s.body[s.cp:s.cp+8], out[cp:cp+8]) {
		return -1
	}
	s.body, s.rp, s.cp = out, rp, cp
	return n
}

func same(a, b []byte) bool { return slices.Equal(a, b) }
