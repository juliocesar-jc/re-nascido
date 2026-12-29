package save

// RE Coins ("abilities" in the save and in the game files). The save keeps the unlocked ones in a list (tag and
// level) and, for each character, which ones are equipped. The catalog below comes from the game's own
// AbilitiesTable asset: every RE Coin that exists and the last level each one reaches. Setting every one to its
// last level and adding the ones that are missing is what "Max out the account" does, so nobody has to level them one
// by one.

const (
	abilityDataClass    = 0xc75204d9 // AbilitiesManager.AbilitiesDataSaver.AbilitiesData
	characterEquipClass = 0x52f972d2 // CharacterEquipAbilities
	abilityPackClass    = 0x77f6b45d // abilityPack
	tInt32              = 7
)

type abilityMax struct {
	tag uint32
	max int
}

// abilityTable: every RE Coin (AbilityTag value 1..234 that the game defines) and its LvMax.
var abilityTable = []abilityMax{
	{1, 3}, {2, 3}, {3, 3}, {4, 3}, {5, 3}, {6, 3}, {8, 3}, {9, 3}, {10, 3}, {11, 3}, {12, 3}, {13, 3}, {18, 1},
	{19, 3}, {21, 3}, {22, 3}, {23, 3}, {24, 3}, {25, 1}, {26, 3}, {27, 1}, {28, 3}, {29, 3}, {30, 3}, {31, 3},
	{32, 2}, {33, 1}, {34, 3}, {35, 3}, {36, 3}, {37, 3}, {38, 3}, {39, 3}, {40, 3}, {41, 3}, {42, 1}, {43, 3},
	{44, 3}, {45, 2}, {46, 3}, {47, 3}, {48, 3}, {49, 3}, {50, 1}, {51, 3}, {52, 3}, {53, 3}, {54, 3}, {55, 3},
	{56, 3}, {57, 3}, {58, 3}, {59, 3}, {60, 3}, {61, 3}, {62, 3}, {63, 2}, {64, 3}, {65, 3}, {66, 3}, {67, 3},
	{68, 3}, {69, 1}, {70, 2}, {71, 2}, {72, 3}, {73, 1}, {74, 3}, {75, 1}, {76, 3}, {77, 3}, {78, 1}, {79, 3},
	{80, 3}, {81, 1}, {82, 3}, {83, 3}, {84, 3}, {85, 3}, {86, 3}, {87, 3}, {88, 2}, {89, 3}, {90, 3}, {91, 3},
	{92, 3}, {93, 3}, {94, 3}, {95, 2}, {96, 3}, {97, 3}, {98, 3}, {99, 3}, {100, 3}, {101, 3}, {102, 2},
	{103, 1}, {104, 1}, {105, 3}, {106, 3}, {107, 3}, {108, 3}, {109, 1}, {110, 3}, {111, 3}, {112, 1}, {113, 3},
	{114, 3}, {115, 3}, {116, 3}, {117, 3}, {118, 3}, {119, 1}, {120, 1}, {121, 3}, {122, 3}, {123, 1}, {124, 1},
	{125, 3}, {126, 3}, {128, 3}, {129, 1}, {130, 3}, {131, 3}, {132, 1}, {133, 3}, {134, 3}, {135, 1}, {136, 3},
	{137, 3}, {138, 1}, {139, 3}, {140, 3}, {141, 1}, {142, 3}, {143, 3}, {144, 1}, {145, 3}, {146, 3}, {147, 1},
	{148, 3}, {149, 3}, {150, 1}, {151, 3}, {152, 3}, {153, 1}, {154, 3}, {155, 3}, {156, 1}, {157, 3}, {158, 3},
	{159, 1}, {160, 3}, {161, 3}, {162, 1}, {163, 3}, {164, 3}, {165, 1}, {166, 3}, {167, 3}, {168, 1}, {169, 3},
	{170, 3}, {171, 1}, {172, 3}, {173, 3}, {174, 1}, {175, 3}, {176, 3}, {177, 1}, {178, 3}, {179, 3}, {180, 1},
	{181, 3}, {182, 3}, {183, 1}, {184, 3}, {185, 3}, {186, 1}, {187, 3}, {188, 3}, {189, 1}, {190, 3}, {191, 3},
	{192, 1}, {193, 3}, {194, 3}, {195, 1}, {196, 3}, {197, 3}, {198, 1}, {199, 3}, {200, 3}, {201, 1}, {202, 3},
	{203, 3}, {204, 1}, {205, 3}, {206, 3}, {207, 1}, {208, 3}, {209, 3}, {210, 1}, {211, 3}, {212, 3}, {213, 1},
	{214, 3}, {215, 3}, {216, 1}, {217, 3}, {218, 3}, {219, 3}, {220, 1}, {221, 3}, {223, 3}, {224, 3}, {225, 3},
	{226, 3}, {227, 3}, {228, 3}, {229, 3}, {230, 3}, {231, 3}, {232, 3}, {233, 3}, {234, 3},
}

var abilityMaxByTag = func() map[uint32]int {
	m := make(map[uint32]int, len(abilityTable))
	for _, a := range abilityTable {
		m[a.tag] = a.max
	}
	return m
}()

func abilityValue(f *member) (uint32, bool) {
	if f == nil || f.list || f.kind != tEnum || f.size != 4 || len(f.raw) < 4 {
		return 0, false
	}
	return le.Uint32(f.raw), true
}

func (f *member) int32Value() (int32, bool) {
	if f == nil || f.list || f.kind != tInt32 || f.size != 4 || len(f.raw) < 4 {
		return 0, false
	}
	return int32(le.Uint32(f.raw)), true
}

func setInt32(f *member, v int32) {
	if len(f.raw) == 0 {
		f.raw = make([]byte, 4)
	}
	le.PutUint32(f.raw, uint32(v))
}

func numberEnum(name string, v uint32) *member {
	return &member{name: murmur([]byte(name)), kind: tEnum, size: 4, n: 1, raw: le.AppendUint32(nil, v)}
}

func numberInt32(name string, v int32) *member {
	return &member{name: murmur([]byte(name)), kind: tInt32, size: 4, n: 1, raw: le.AppendUint32(nil, uint32(v))}
}

func newAbilityPack(tag uint32, id, lv int32) *object {
	return &object{class: abilityPackClass, fields: []*member{
		numberEnum("abilityTag", tag), numberEnum("abilityID", uint32(id)), numberInt32("currentLV", lv),
	}}
}

// raisePack puts an equipped or unlocked ability pack at its last level.
func raisePack(pack *object) int {
	if pack == nil || pack.class != abilityPackClass {
		return -1
	}
	tagF, lvF := pack.get("abilityTag"), pack.get("currentLV")
	tag, ok1 := abilityValue(tagF)
	lv, ok2 := lvF.int32Value()
	if !ok1 || !ok2 {
		return -1
	}
	if tag == 0 { // empty slot
		return 0
	}
	mx, known := abilityMaxByTag[tag]
	if !known {
		return 0
	}
	if int(lv) >= mx {
		return 0
	}
	setInt32(lvF, int32(mx))
	return 1
}

// unlockAbilities raises every RE Coin to its last level, adds the missing ones to the unlocked list and raises the
// ones equipped on every character and creature. It works on the parsed save; false when the save does not have the
// objects it expects.
func unlockAbilities(all []entry) (int, bool) {
	n, found, bad := 0, 0, false
	each(all, abilityDataClass, func(o *object) {
		found++
		if found > 1 {
			bad = true
			return
		}
		equip, unlock := o.get("allCharacterEquipAbilities"), o.get("unlockabilities")
		if !objects(equip) || !objects(unlock) {
			bad = true
			return
		}
		have := map[uint32]bool{}
		for _, pack := range unlock.child {
			if pack.class != abilityPackClass {
				bad = true
				continue
			}
			tagF, lvF := pack.get("abilityTag"), pack.get("currentLV")
			tag, ok1 := abilityValue(tagF)
			_, ok2 := lvF.int32Value()
			if !ok1 || !ok2 {
				bad = true
				continue
			}
			if tag == 0 {
				continue
			}
			have[tag] = true
			if raisePack(pack) > 0 {
				n++
			}
		}
		// Add every RE Coin that is not in the unlocked list yet. The list has no order the game relies on, so
		// they are appended in catalog order.
		for _, a := range abilityTable {
			if have[a.tag] {
				continue
			}
			unlock.child = append(unlock.child, newAbilityPack(a.tag, 0, int32(a.max)))
			unlock.n++
			n++
		}
		unlock.n = uint32(len(unlock.child))
		for _, eq := range equip.child {
			if eq.class != characterEquipClass {
				bad = true
				continue
			}
			for _, name := range []string{"equippedAbilities", "equippedAbilities2", "equippedAbilities3"} {
				l := eq.get(name)
				if !objects(l) {
					bad = true
					continue
				}
				for _, pack := range l.child {
					if r := raisePack(pack); r > 0 {
						n += r
					}
				}
			}
		}
	})
	if found != 1 || bad {
		return 0, false
	}
	return n, true
}
