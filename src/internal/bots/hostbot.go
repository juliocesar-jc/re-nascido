package bots

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"renascido/internal/paths"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"renascido/internal/brain"
	"renascido/internal/msgpack"
	"renascido/internal/nav"
	"renascido/internal/netid"
	"renascido/internal/usercmd"
	"renascido/internal/wire"
)

// Host mode: the real game hosts, each bot joins as a scripted client (see docs/bots.md).

var (
	claimRx       = binPat{{0xce}, capture4, {0x02, 0x00, 0x00, 0x00, 0xce}, capture4}
	acceptGap     = 8 * time.Millisecond
	answerGap     = 6 * time.Millisecond
	userCmdMethod = []byte{0xce, 0x25, 0x42, 0x30, 0xc3}                               // RemotePlayer.UserCmdMsg
	playerJoin    = []byte{0xce, 0xf7, 0xa3, 0x0b, 0xe3, 0xce, 0xe3, 0xba, 0xc0, 0x56} // GameFlowManager . PlayerJoin
	// PlayerJoin body as the host relays it (clean): target, method, machineType 1, platform 2, names,
	// masterUniqueId record, StartUpType 2 (Claire) .. TotalUsedTime, memberIndex.
	pjBody, _ = hex.DecodeString("cef7a30be3cee3bac0560102a8506c617965722031a8506c617965722031c42d0e2500000aa841c4706c617965722d3132372d302d30" +
		"2d310000000000000000000000000000000000000000000200009600000000000092000092cd0200cd6000cdfffecdfffecd03e8000001")
)

// Characters by StartUpType (CharacterDefine.CharacterType).
var Characters = map[int]string{1: "Leon", 2: "Claire", 3: "Hunk", 4: "Jill", 5: "Carlos", 6: "Ada", 7: "Chris",
	8: "Umber Eyes", 9: "Canine", 10: "Lobo", 11: "Night Howl", 12: "Tundra"}

// Positions is the tracker snapshot (every player body; X, Y, Z are the host's): what logs/host_pos.json holds.
type Positions struct {
	X, Y, Z, Yaw float64
	HasYaw       bool
	Slots        map[int]SlotPos
	Items        []Item // what lies on the map
	HasItems     bool   // false: the game's list of items could not be read
}

// SlotPos is one player body's position.
type SlotPos struct {
	X, Y, Z, Yaw float64
	HasYaw       bool
	Name         string
	HP, MaxHP    int // survivors only
	HasHP        bool
	Fallen       bool // a creature that is dead, its body still lying there
	HasAct       bool // creatures only: whether Fallen could be read
	Gear         Gear // survivors only
	HasGear      bool
	Down         bool // survivors only: staggered, thrown, shocked or on the floor
}

// gone tells whether the body is known to be dead.
func (s SlotPos) gone() bool { return s.HasHP && s.HP <= 0 || s.HasAct && s.Fallen }

type botState struct {
	ao            *wire.AckOnly
	ctx           *Ctx // of the last packet the host sent it
	slot          int
	stageSeen     bool
	timerSeen     bool
	syncAt        map[string]time.Time // last time each round step was confirmed to the host (roundSync)
	syncSerial    int
	roundOn       atomic.Bool // the countdown is over: until then nobody moves, the bots included
	heldTill      float64     // when the bot was let go (stream seconds, 0 = not yet)
	gifts         int         // capsules handed to the body it drives (capsules.go)
	noGifts       bool        // it is to be handed none
	hostSD        *wire.StreamDecoder
	accepted      map[string]bool
	rpcDone       map[string]bool
	serial        int
	puppetOK      bool
	char          *netid.Char
	charID        []byte
	kind          string
	variant       string // prefab character/bioweapon name (Leon, Jill, FatMolded, Nemesis...)
	hostChar      *netid.Char
	hostCharID    []byte
	hostKind      brain.Kind
	hostVariant   string
	wasCreature   bool // classification at the previous tick, to reset creature/survivor state on a correction
	survSent      bool
	survReadyFor  string // survivor body the survivor messages were last sent for (respawns need them again)
	streamStarted bool
	brain         *brain.Brain
	foe           int // slot of who it is after
	win           []usercmd.Cmd
	bowWin        []usercmd.BowCmd
	bowAtkUntil   float64 // creature attack: button held until / next press at (stream seconds)
	bowAtkNext    float64
	bowAtkBits    uint16 // action bits of the attack being held (normal, heavy, special or ultimate)
	bowAtkLook    bool   // held attack is a ranged/lock-on skill: send LookAt + aim ray
	bowAtkCount   int
	bowCombo      int     // normal attacks left in the current string
	bowHoldSince  float64 // since when the creature has stood at skill range with nothing coming out
	bowHoldOff    float64 // until when it ignores skill range and goes in for the melee
	bowEnergy     float64 // skill energy bar, refilled by bowEnergyNow
	bowEnergyAt   float64
	bowEnergySet  bool
	stalkUntil    float64 // survivor: sneaking up on the target under Stealth until (stream seconds)
	cloakUntil    float64 // survivor: Stealth is on until (stream seconds); the game reads it from the bot's skill bits

	bowNextSkill      float64 // next time a special skill may be used (stream seconds)
	bowNextUlt        float64 // next time the ultimate may be used
	bowNextHeavy      float64 // next time the heavy attack may be used
	bowAtkKind        string  // normal, heavy, special or ultimate
	bowAtkAction      string  // enrage, leap, selfdestruct, acid, rocket...
	bowAtkRange       float64 // real range of the held action (for cancel-on-out-of-range)
	bowAtkTarget      int     // slot the held action was started against
	bowAtkRoot        bool    // hold roots the brain/body (full-body attack animation)
	bowEnrageUntil    float64 // Fat Molded R1 Enrage active window we initiated (stream seconds)
	bowEnrageAt       float64 // when the current Enrage started
	bowSelfDestructAt float64 // when Fat Molded pressed Self Destruct (death is self-inflicted)
	skillUntil        float64 // survivor: active skill held until (stream seconds)
	skillT0           float64 // survivor: when the active skill press started
	skillNext         float64 // survivor: next time a skill may be tried
	skillSlot         int     // survivor: active skill slot (0 none, 1 or 2)
	skillOrder        uint16  // survivor: precede bit currently being held
	skillBits         uint16  // survivor: St8c skillBits currently being held
	skillFullBody     bool
	cloakBit          uint16
	tuned             brain.Tuned // the settings that only the player's own difficulty has
	keepUntil         [3]float64  // survivor: until when a slot's lasting effect keeps its Active bit (index = slot)
	keepBits          [3]uint16
	skillCtl          float64 // survivor: when the active skill's Ctl bit goes up (stream seconds, 0 = never)
	stalkFrom         float64 // survivor: when the current walk-up under Stealth began
	errand            errandState
	arms              arms
	ownGun            uint16  // the character's gun, once the game has said it
	share             share   // special weapons it is handed (armory.go)
	bornAt            float64 // when the bot started driving this body (stream seconds)
	wasTurning        bool    // the body was dying or being born at the previous tick
	footing           footing // where its body is, by what can be believed
	finish            finish  // creature: the execution it is in the middle of
	wasDown           bool    // it was staggered or on the floor at the previous tick
	facing            float64 // where the body was last told to face
	killedBy          int     // who the bot blames for the death it is going through
	bowSwingAt        float64 // last normal attack of a creature
	wake              wakeState
	lastHP            int        // health at the last look, to notice a hit
	hitAt             float64    // when it was last hit
	shotAt            float64    // when it last fired
	newerSince        time.Time  // since when the game shows a newer body than the one the bot drives
	skillReady        [2]float64 // survivor: per-slot cooldown ready time
	skillTurn         int        // survivor: prefers alternating slots
	mood              brain.Personality
	moodName          string
	moodTick          float64
	rage              [6]float64
	socialTick        float64
	bowGait           int     // creature movement phase as a real client reports it: gaitIdle..gaitStop
	bowGaitT0         float64 // when the phase began (stream seconds)
	bowFace           *float64
	winTarget         uint32
	combat            combat
	quietUntil        time.Time
	accNext           time.Time // next free slot for a paced ownership acceptance
	ansNext           time.Time // the same for the answers to the other players' object requests
	answered          int       // object requests of other players answered
	met               [8]string // token of the player in each slot that already got a routed message from this bot
	jrStarted         bool
	lastStats         wire.Stats
	statsSeen         bool
}

type combat struct {
	seq, ammo, spread, low, r, shots int
	v94                              uint32
	reloadT0                         float64 // <0 none
	reloadOff                        bool
}

func newBotState(bot, game uint32, slot int) *botState {
	return &botState{ao: wire.NewAckOnly(bot, game), slot: slot, hostSD: wire.NewStreamDecoder(),
		accepted: map[string]bool{}, rpcDone: map[string]bool{}, syncAt: map[string]time.Time{}, serial: 0x2ff,
		bowAtkTarget: -1, bowEnrageAt: -99, bowSelfDestructAt: -99,
		combat: combat{ammo: 50, spread: 8000, low: 39, r: 39, v94: 0x1f400027, reloadT0: -1}}
}

func (h *Handler) subst(s string, st *botState) string {
	return strings.NewReplacer("{slot}", fmt.Sprintf("%02x", st.slot&0xff),
		"{puppet}", fmt.Sprintf("%08x", netid.PuppetID(st.slot))).Replace(s)
}

// ---- characters: learned loadouts (StartUpType..basicWeaponGunBuddyID of a real PlayerJoin)

func loadoutSpan(pl []byte) (int, int, bool) {
	j := bytes.Index(pl, playerJoin)
	if j < 0 {
		return 0, 0, false
	}
	i := j + len(playerJoin)
	var err error
	for k := 0; k < 5; k++ {
		if i, err = msgpack.Skip(pl, i); err != nil {
			return 0, 0, false
		}
	}
	s0 := i
	for k := 0; k < 8; k++ {
		if i, err = msgpack.Skip(pl, i); err != nil {
			return 0, 0, false
		}
	}
	return s0, i, true
}

func (h *Handler) loadouts() map[int][]byte {
	out := map[int][]byte{}
	if a, b, ok := loadoutSpan(pjBody); ok {
		out[2] = pjBody[a:b]
	}
	var data map[string]string
	if b, err := os.ReadFile(paths.Root(h.Root).Game("loadouts.json")); err == nil {
		json.Unmarshal(b, &data)
	}
	for k, v := range data {
		n, err := strconv.Atoi(k)
		b, err2 := hex.DecodeString(v)
		if err == nil && err2 == nil && len(b) > 0 {
			out[n] = b
		}
	}
	return out
}

func (h *Handler) learnLoadout(pl []byte) {
	a, b, ok := loadoutSpan(pl)
	if !ok || b <= a {
		return
	}
	lo := pl[a:b]
	cid := int(lo[0])
	if _, known := Characters[cid]; !known {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if bytes.Contains(pl, []byte("player-127-0-0-1")) && h.hostChar != cid {
		h.hostChar = cid
		h.log("hostbot", "you are playing %s", Characters[cid])
	}
	if _, ok := h.loadouts()[cid]; ok {
		return
	}
	data := map[string]string{}
	p := paths.Root(h.Root).Game("loadouts.json")
	if b, err := os.ReadFile(p); err == nil {
		json.Unmarshal(b, &data)
	}
	data[strconv.Itoa(cid)] = hex.EncodeToString(lo)
	if b, err := json.MarshalIndent(data, "", " "); err == nil {
		os.WriteFile(p, b, 0o644)
	}
	h.log("hostbot", "learned loadout for %s: %x", Characters[cid], lo)
}

func (h *Handler) pickCharacter(account string, want string) int {
	known := h.loadouts()
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, n := range Characters {
		if strings.EqualFold(n, want) {
			if _, ok := known[id]; ok {
				return id
			}
		}
	}
	if c, ok := h.assigned[account]; ok {
		if _, ok := known[c]; ok {
			return c
		}
	}
	taken := map[int]bool{}
	for _, c := range h.assigned {
		taken[c] = true
	}
	var free, all []int
	for id := range known {
		all = append(all, id)
		if !taken[id] {
			free = append(free, id)
		}
	}
	if len(free) == 0 {
		free = all
	}
	c := free[rand.IntN(len(free))]
	h.assigned[account] = c
	return c
}

// playerJoinFor builds this bot's PlayerJoin: name, account, memberIndex = slot, character loadout.
func (h *Handler) playerJoinFor(slot int, account string, serial int, script map[string]any) []byte {
	pl := append([]byte{0xdd, 0, 0, 0, 0x14}, msgpack.Marshal([]any{0, msgpack.Bin{1}, 4, serial, 0})...)
	pl = append(pl, pjBody...)
	if pl[len(pl)-1] == 1 {
		pl[len(pl)-1] = byte(slot)
	}
	nick := fmt.Sprintf("Bot %d", slot)
	if account != "" && h.Nick != nil {
		nick = h.Nick(account)
	}
	if len(nick) > 31 {
		nick = nick[:31]
	}
	pl = bytes.ReplaceAll(pl, []byte("\xa8Player 1"), msgpack.Marshal(nick))
	want := ""
	if m, ok := script["bot_characters"].(map[string]any); ok {
		want, _ = m[account].(string)
	}
	acct := account
	if acct == "" {
		acct = fmt.Sprintf("bot-%d", slot)
	}
	if a, b, ok := loadoutSpan(pl); ok {
		cid := h.pickCharacter(acct, want)
		h.log("hostbot", "%s plays %s", acct, Characters[cid])
		if lo, ok := h.loadouts()[cid]; ok {
			pl = append(append(append([]byte(nil), pl[:a]...), lo...), pl[b:]...)
		}
	}
	if v, ok := script["player_join_account"].(bool); !ok || v {
		old := []byte("player-127-0-0-1")
		nw := make([]byte, len(old))
		copy(nw, acct)
		pl = bytes.ReplaceAll(pl, old, nw)
	}
	return pl
}

// ---- host-mode packet handling

var helloOnce sync.Once
var helloIDs [][]byte

func (h *Handler) organicJoin(c *Ctx, st *botState, script map[string]any) int {
	helloOnce.Do(func() {
		p := "data/game/static_hello_ids.json"
		if s, ok := script["hello_ids"].(string); ok {
			p = s
		}
		var ids []string
		if b, err := os.ReadFile(paths.Root(h.Root).Path(p)); err == nil {
			json.Unmarshal(b, &ids)
		}
		for _, s := range ids {
			b, _ := hex.DecodeString(s)
			helloIDs = append(helloIDs, b)
		}
	})
	ctrl := append(append([]byte{2}, be32(c.BotNonce)...), be32(c.Game)...)
	t, n := 0.05, 0
	for i := 0; i < len(helloIDs); i += 4 {
		ids := helloIDs[i:min(i+4, len(helloIDs))]
		c.Schedule(t, func() []byte {
			var msgs []wire.Msg
			for _, oid := range ids {
				st.serial = (st.serial + 1) & 0xffff
				hello := append([]byte{0xdd, 0, 0, 0, 7}, msgpack.Marshal([]any{0, msgpack.Bin{1}, 0x324, st.serial, 0})...)
				hello = append(append(append(hello, 0xce), oid...), 0x00, 0x0a, 0xcc, 0xff, 0xff, 0x00)
				msgs = append(msgs, wire.Msg{Flags: 0x43, Data: ctrl}, wire.Msg{Flags: 0x51, Data: wire.LZLiteral(hello)})
			}
			return st.ao.Packet(msgs)
		})
		t += 0.03
		n++
	}
	pj := h.playerJoinFor(st.slot, c.BotAccount, 0x2f0, script)
	c.Schedule(t+0.1, h.sendReliable(c, st, pj, 0x31, "PlayerJoin"))
	if stage := wantedStage(script); stage > 0 && st.slot == 1 {
		c.Schedule(t+0.15, h.sendReliable(c, st, stageMsg(stage, 0x2f1), 0x31, "PlayGroundMsg"))
	}
	st.quietUntil = time.Now().Add(time.Duration((t + 0.3) * float64(time.Second)))
	return n + 1
}

// ---- map picker (experimental). The host announces the stage it picked with RPCReadyToStartGameMsg
// (2f33dcc5, playGroundID = LobbyUI.StageID); private matches use RPCPlayGroundMsg (3ca5c326: PlayGroundID,
// PrivateMatchReadyBits), which PlayAction also handles. Script key "stage" makes the first bot (slot 1) send the latter to the host.

var readyToStart = []byte{0xce, 0x6e, 0x51, 0x8f, 0x98, 0xce, 0x2f, 0x33, 0xdc, 0xc5}

// Stages is app.village.gui.LobbyUI.StageID (6 = Test is left out). Matchmaking itself picks from 1-3.
var Stages = map[int]string{1: "RPD", 2: "BH", 3: "Village", 4: "Tutorial", 5: "Playground"}

func wantedStage(script map[string]any) int {
	v, _ := script["stage"].(float64)
	if _, ok := Stages[int(v)]; ok {
		return int(v)
	}
	return 0
}

func stageMsg(stage, serial int) []byte {
	m := append([]byte{0xdd, 0, 0, 0, 5}, msgpack.Marshal([]any{0, msgpack.Bin{1}, 4, serial, 0})...)
	return append(m, 0xce, 0x6e, 0x51, 0x8f, 0x98, 0xce, 0x3c, 0xa5, 0xc3, 0x26, byte(stage), 0)
}

// ---- match length. The round timer is the host's: GameTimeLimit 300 s (DeathGameModeLevleSetting). When the match runs
// in the game on this PC, keeper.Clock changes that before the round and nothing is left to do here. What follows is for
// the rest (a friend's game runs it, or a version of the game we do not know): the right length, but the clock on the
// screen still counts from 5 minutes. GameModeTimeManager (77b81150) switches it with SwitchTimerMsg (4c90fa8a: bIsOn) and ends the round with
// TimesUpMsg (94f6374b: dummy). Script key "match_seconds": shorter than 300 -> the first bot sends TimesUp at
// that time; longer -> it switches the timer off at the start and on again after the extra time.

const defaultMatchSeconds = 300

const lobbyHost = "player-127-0-0-1" // the account of the player on this PC

var timerOn = []byte{0xce, 0x77, 0xb8, 0x11, 0x50, 0xce, 0x4c, 0x90, 0xfa, 0x8a, 0xc3}

func timerMsg(method uint32, on bool, serial int) []byte {
	m := append([]byte{0xdd, 0, 0, 0, 4}, msgpack.Marshal([]any{0, msgpack.Bin{1}, 4, serial, 0})...)
	m = append(append(append(m, 0xce, 0x77, 0xb8, 0x11, 0x50, 0xce), be32(method)...), 0xc2)
	if on {
		m[len(m)-1] = 0xc3
	}
	return m
}

func (h *Handler) matchLength(c *Ctx, st *botState, script map[string]any) {
	gen := h.timerGen.Add(1)
	want, _ := script["match_seconds"].(float64)
	if want < 30 || want > 3600 || int(want) == defaultMatchSeconds {
		return
	}
	if h.Clock != nil && c.PlayerAccount == lobbyHost {
		// Any other length than the game's own was put there by keeper.Clock, even if the player has just chosen
		// another one, which is for the next match.
		if n := h.Clock(); n != 0 && n != defaultMatchSeconds {
			h.log("hostbot", "match length %d s: the game's own clock counts it", n)
			return
		}
	}
	current := func() bool { return h.timerGen.Load() == gen }
	send := func(delay float64, msg []byte, what string) {
		f := h.sendReliable(c, st, msg, 0x31, what)
		c.Schedule(delay, func() []byte {
			if !current() {
				return nil // another round has started since
			}
			return f()
		})
	}
	if want < defaultMatchSeconds {
		h.log("hostbot", "match length %.0f s: time's up will be sent then", want)
		send(want, timerMsg(0x94f6374b, true, 0x2f5), "TimesUpMsg")
		return
	}
	h.log("hostbot", "match length %.0f s: holding the round timer for %.0f s", want, want-defaultMatchSeconds)
	send(0.5, timerMsg(0x4c90fa8a, false, 0x2f3), "SwitchTimerMsg off")
	send(0.5+want-defaultMatchSeconds, timerMsg(0x4c90fa8a, true, 0x2f4), "SwitchTimerMsg on")
}

// ---- round steps. The host clears one flag per player each time the round enters a step (countdown, start, main,
// final, time's up, result) and only leaves the step once every player has confirmed it with RPCGameModeSysn
// (e0c614c0, slot). In the main step this is what lets it send RPCGameModeToFinalState (f67ef985) near the end;
// without it the round timer runs out and the round goes on forever. A real client confirms each step as it enters it.

var roundSteps = []struct {
	name string
	pat  []byte
}{
	{"countdown over", []byte{0xce, 0x6e, 0x51, 0x8f, 0x98, 0xce, 0x48, 0xc1, 0x45, 0xa4}},
	{"round running", timerOn},
	{"final step", []byte{0xce, 0x6e, 0x51, 0x8f, 0x98, 0xce, 0xf6, 0x7e, 0xf9, 0x85}},
	{timesUp, []byte{0xce, 0x77, 0xb8, 0x11, 0x50, 0xce, 0x94, 0xf6, 0x37, 0x4b}},
	{resultStep, []byte{0xce, 0x6e, 0x51, 0x8f, 0x98, 0xce, 0x56, 0xca, 0x99, 0xc3}},
}

// A confirmation that reaches the host just before it changes step is wiped with the old step's flags, so it is
// repeated: the host only sets a flag, an extra one does no harm.
var roundSyncDelays = []float64{0.3, 2, 6}

const roundSyncRearm = 20 * time.Second // the host may repeat a step's message; a later round starts over

// A step holds everyone until the last player confirms it, so one bot that misses the message would hang the match. When
// one bot is told of a step, the others confirm it too after this many seconds, told or not.
const roundSyncMates = 1.5

func roundSyncMsg(slot, serial int) []byte {
	m := append([]byte{0xdd, 0, 0, 0, 4}, msgpack.Marshal([]any{0, msgpack.Bin{1}, 4, serial, 0})...)
	return append(m, 0xce, 0x6e, 0x51, 0x8f, 0x98, 0xce, 0xe0, 0xc6, 0x14, 0xc0, byte(slot))
}

func (h *Handler) roundSync(c *Ctx, st *botState, plain []byte) {
	for _, step := range roundSteps {
		if !bytes.Contains(plain, step.pat) || time.Since(st.syncAt[step.name]) < roundSyncRearm {
			continue
		}
		h.confirmStep(c, st, step.name, "")
		if step.name == timesUp {
			h.hurryResult(c, st)
		}
		for _, mate := range h.mates(c, st) {
			mate.ctx.Schedule(roundSyncMates, func() []byte {
				if time.Since(mate.syncAt[step.name]) >= roundSyncRearm {
					h.confirmStep(mate.ctx, mate, step.name, " (it missed the message)")
				}
				return nil
			})
		}
	}
}

// The result comes a moment after the time is up. When it does not, the last minute still waits for somebody's
// confirmation, and the match would go on forever: then every bot confirms for all the bots in it, as the message says
// whose it is and the host takes it from anyone, and in the end for everybody.
const (
	timesUp    = "time's up"
	resultStep = "result step"

	resultLate  = 3.0 // s after the time is up
	resultEach  = 3.0 // s
	resultTries = 20
	resultAll   = 4 // from this try on for the people too: a friend who fell holds the match as well
)

func (h *Handler) hurryResult(c *Ctx, st *botState) {
	up := st.syncAt[timesUp]
	over := func() bool {
		if st.syncAt[timesUp] != up || !st.syncAt[resultStep].Before(up) {
			return true
		}
		for _, mate := range h.mates(c, st) {
			if !mate.syncAt[resultStep].Before(up) {
				return true
			}
		}
		return false
	}
	for i := range resultTries {
		c.Schedule(resultLate+resultEach*float64(i), func() []byte {
			if over() {
				return nil
			}
			slots := []int{st.slot}
			for _, mate := range h.mates(c, st) {
				slots = append(slots, mate.slot)
			}
			if i >= resultAll {
				slots = []int{0, 1, 2, 3, 4, 5}
			}
			h.log("hostbot", "bot %d: the time is up and there is no result: confirming for slots %v", c.BotNumber, slots)
			var msgs []wire.Msg
			for _, slot := range slots {
				st.syncSerial = (st.syncSerial + 1) & 0xff
				msgs = append(msgs, wire.Msg{Flags: 0x31, Data: wire.LZLiteral(roundSyncMsg(slot, 0x400+st.syncSerial))})
			}
			return st.ao.Packet(msgs)
		})
	}
}

func (h *Handler) confirmStep(c *Ctx, st *botState, step, why string) {
	st.syncAt[step] = time.Now()
	st.roundOn.Store(true) // every step comes after the countdown
	h.log("hostbot", "bot %d: %s, confirming it to the host%s", c.BotNumber, step, why)
	for _, d := range roundSyncDelays {
		st.syncSerial = (st.syncSerial + 1) & 0xff
		c.Schedule(d, h.sendReliable(c, st, roundSyncMsg(st.slot, 0x400+st.syncSerial), 0x31, "GameModeSysn"))
	}
}

// mates are the other bots in the same match.
func (h *Handler) mates(c *Ctx, st *botState) []*botState {
	h.mu.Lock()
	defer h.mu.Unlock()
	var r []*botState
	for k, o := range h.states {
		if o != st && o.ctx != nil && k[0] == c.PlayerNonce && o.ao.Game == c.Game {
			r = append(r, o)
		}
	}
	return r
}

func (h *Handler) sendReliable(c *Ctx, st *botState, plain []byte, fl byte, what string) func() []byte {
	return func() []byte {
		d := plain
		if fl&0x10 != 0 {
			d = wire.LZLiteral(plain)
		}
		seq, rel := st.ao.NextSeq, st.ao.Rel
		pkt := st.ao.Packet([]wire.Msg{{Flags: fl, Data: d}})
		s := hex.EncodeToString(plain)
		if len(s) > 72 {
			s = s[:72]
		}
		h.log("hostbot", "bot %d %s: seq %d rel %d fl %#02x %s", c.BotNumber, what, seq, rel, fl, s)
		return pkt
	}
}

func (h *Handler) hostMode(c *Ctx, body []byte, script map[string]any) ([][]byte, string) {
	if h.tooEarly(c, body, script) {
		return nil, "empty data before the bot's first packet -> wait"
	}
	key := [2]uint32{c.PlayerNonce, c.BotNonce}
	h.mu.Lock()
	st := h.states[key]
	slot, ok := h.slots[key]
	if !ok {
		slot = (c.BotNumber - 1) & 0xff
	}
	var oldBrain func()
	if st == nil || st.ao.Game != c.Game {
		if st != nil && st.brain != nil {
			oldBrain = st.brain.Close
		}
		st = newBotState(c.BotNonce, c.Game, slot)
		st.slot = slot
		st.foe = -1
		h.states[key] = st
		h.mu.Unlock()
		if oldBrain != nil {
			oldBrain()
		}
		h.log("hostbot", "bot %d joined as slot %d", c.BotNumber, slot)
	} else {
		st.slot = slot
		h.mu.Unlock()
	}
	st.ctx = c
	st.ao.QuietUntil = st.quietUntil
	hb := st.ao.OnHostData(body)
	var out [][]byte
	if hb != nil {
		out = append(out, c.Wrap(hb))
	}
	if again, rel := st.ao.Resend(time.Now()); again != nil {
		h.log("hostbot", "bot %d: message %d was lost, sending it again", c.BotNumber, rel)
		out = append(out, c.Wrap(again))
	}
	if v, _ := script["organic_join"].(bool); v && !wire.IsHeartbeat(body) && !st.jrStarted {
		st.jrStarted = true
		n := h.organicJoin(c, st, script)
		st.ao.QuietUntil = st.quietUntil
		h.log("hostbot", "bot %d (slot %d): generated join (%d packets)", c.BotNumber, slot, n)
	}
	msgs := st.hostSD.Feed(body)
	if st.hostSD.Stats != st.lastStats {
		if st.statsSeen {
			h.log("hostbot", "bot %d rx decoder: %+v", c.BotNumber, st.hostSD.Stats)
		}
		st.lastStats, st.statsSeen = st.hostSD.Stats, true
	}
	if !st.streamStarted && len(msgs) > 0 {
		h.logRx(c.BotNumber, msgs)
	}
	for _, m := range msgs {
		if bytes.Contains(m.Data, playerJoin) {
			h.learnLoadout(m.Data)
		}
	}
	delay0 := math.Max(0, time.Until(st.quietUntil).Seconds()) + 0.05
	for _, m := range msgs {
		h.handleMsg(c, st, m.Data, script, delay0)
	}
	ack := st.ao.Ack
	return out, fmt.Sprintf("data %x -> ack-only hb (ack %d)", body[:min(24, len(body))], ack)
}

func (h *Handler) logRx(botNumber int, msgs []wire.RxMsg) {
	f, err := os.OpenFile(paths.Root(h.Root).Logs("bot_rx.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	for _, m := range msgs {
		var ids []string
		for i := 0; i+5 <= len(m.Data) && len(ids) < 13; i++ {
			if m.Data[i] == 0xce {
				ids = append(ids, hex.EncodeToString(m.Data[i+1:i+5]))
				i += 4
			}
		}
		rel := "None"
		if m.HasRel {
			rel = strconv.Itoa(int(m.Rel))
		}
		fmt.Fprintf(f, "%s bot%d r=%s fl=%#02x len=%d %s\n", time.Now().Format("15:04:05"), botNumber, rel, m.Flags,
			len(m.Data), strings.Join(ids, " "))
	}
}

func (h *Handler) handleMsg(c *Ctx, st *botState, plain []byte, script map[string]any, delay0 float64) {
	// Creation records carry the authoritative prefab (survivor/creature and variant) for every body in the match.
	h.observeForms(c.PlayerNonce, c.Game, plain)
	// ownership claims: accept every one; track character bodies
	for _, mm := range claimRx.findAll(plain) {
		oid, ep := string(mm[1]), append([]byte(nil), mm[2]...)
		if st.accepted[oid] {
			continue
		}
		st.accepted[oid] = true
		if ch, ok := netid.CharOf(binary.BigEndian.Uint32([]byte(oid))); ok {
			form, known := h.formFor(c.PlayerNonce, c.Game, ch.Slot)
			known = known && form.name == ch.Name // the record of another body says nothing about this one
			if noteBody(st, []byte(oid), ch, known, form.kind, form.variant) && ch.Slot == st.slot {
				h.log("hostbot", "bot %d body: %s (%s %s)", c.BotNumber, ch.Name, st.kind, st.variant)
			}
		}
		o := []byte(oid)
		// pace acceptances: an instant burst of ~180 packets per bot gets dropped and nothing is retransmitted
		at := time.Now().Add(time.Duration(delay0 * float64(time.Second)))
		if at.Before(st.accNext) {
			at = st.accNext
		}
		st.accNext = at.Add(acceptGap)
		c.Schedule(time.Until(at).Seconds(), func() []byte {
			st.serial = (st.serial + 1) & 0xffff
			pl := append([]byte{0xdd, 0, 0, 0, 7}, msgpack.Marshal([]any{0, msgpack.Bin{1}, 0x204, st.serial, 0})...)
			pl = append(append(append(pl, 0xce), o...), 0x03, 0x0a, 0xcc, 0xff, 0x00, 0xce)
			pl = append(pl, ep...)
			return st.ao.Packet([]wire.Msg{{Flags: 0x11, Data: wire.LZLiteral(pl)}})
		})
	}
	h.answerPeerRequests(c, st, plain, delay0)
	if bytes.Contains(plain, append(append([]byte{0xce}, be32(netid.PuppetID(st.slot))...), 4, 0, 0xce)) {
		st.puppetOK = true
	}
	// survivor confirmed -> survivor messages + SurvivorReady, start the input stream
	// A survivor respawned after a creature life gets the same messages again (body ready etc.), all but the
	// loading-phase ReadyProgress: without them the host never arms the new body and its shots stop firing.
	if sv, ok := script["survivor_ready"].([]any); ok && st.puppetOK && st.char != nil && st.survReadyFor != st.char.Name &&
		st.kind == "survivor" && st.hostChar != nil &&
		bytes.Contains(plain, append(append([]byte{0xce}, st.charID...), 4, 0, 0xce)) {
		respawn := st.survSent
		st.survSent, st.survReadyFor = true, st.char.Name
		for k, it := range sv {
			s, _ := it.(string)
			if respawn && strings.Contains(strings.ReplaceAll(s, " ", ""), "cef7a30be3cedf018130") {
				continue
			}
			s = strings.NewReplacer("{A}", hex.EncodeToString(st.hostCharID), "{B}", hex.EncodeToString(st.charID)).
				Replace(h.subst(strings.ReplaceAll(s, " ", ""), st))
			fl, ph := splitRule(s)
			b, _ := hex.DecodeString(ph)
			c.Schedule(0.05+0.02*float64(k), h.sendReliable(c, st, b, fl, "survivor msg"))
		}
		if respawn {
			h.log("hostbot", "bot %d respawned survivor %s confirmed -> survivor messages", c.BotNumber, st.char.Name)
		} else {
			h.log("hostbot", "bot %d survivor %s confirmed -> SurvivorReady", c.BotNumber, st.char.Name)
		}
		if syn, ok := script["usercmd_synth"].(map[string]any); ok && !st.streamStarted {
			st.streamStarted = true
			h.startStream(c, st, syn)
		}
	}
	if i := bytes.Index(plain, readyToStart); i >= 0 && i+len(readyToStart) < len(plain) && !st.stageSeen {
		st.stageSeen = true
		got, want := int(plain[i+len(readyToStart)]), wantedStage(script)
		h.onMap(c.PlayerNonce, c.Game, cmp.Or(want, got)) // the bot in slot 1 has it changed to the one wanted
		if st.slot == 1 {
			h.log("hostbot", "host announced stage %d (%s), wanted %d", got, Stages[got], want)
			if want > 0 && got != want {
				c.Schedule(0.02, h.sendReliable(c, st, stageMsg(want, 0x2f2), 0x31, "PlayGroundMsg"))
			}
		}
	}
	if st.slot == 1 && !st.timerSeen && bytes.Contains(plain, timerOn) {
		st.timerSeen = true
		h.matchLength(c, st, script)
	}
	h.roundSync(c, st, plain)
	// table-driven replies (loading phases, post-puppet messages, game-mode sync)
	if rules, ok := script["rpc_replies"].(map[string]any); ok {
		for _, pat := range h.ordered("rpc_replies", rules) {
			reply := rules[pat]
			ps := h.subst(pat, st)
			pb, err := hex.DecodeString(ps)
			if err != nil || st.rpcDone[ps] || !bytes.Contains(plain, pb) {
				continue
			}
			st.rpcDone[ps] = true
			items, isList := reply.([]any)
			if !isList {
				items = []any{reply}
			}
			for k, it := range items {
				s, _ := it.(string)
				fl, ph := splitRule(h.subst(strings.ReplaceAll(s, " ", ""), st))
				b, _ := hex.DecodeString(ph)
				c.Schedule(delay0+0.02*float64(k), h.sendReliable(c, st, b, fl, "reply to "+ps[:min(20, len(ps))]))
			}
		}
	}
}

func splitRule(s string) (byte, string) {
	if i := strings.LastIndex(s, ":"); i >= 0 {
		v, err := strconv.ParseUint(s[:i], 16, 8)
		if err == nil {
			return byte(v), s[i+1:]
		}
		return 0x31, s[i+1:]
	}
	return 0x31, s
}

// ---- the countdown. The game holds the player still until it is over. The host takes the bots' commands from the moment
// their bodies are there, seconds before, so they have to hold themselves back.

const holdLimit = 90.0 // s a bot waits for the end of a countdown nobody told it about

// held tells whether the bot still has to wait, t seconds into its stream. The moment it is let go its skills and its
// reaction count from there, as in a body that has just been born.
func (st *botState) held(t float64) bool {
	if st.heldTill > 0 {
		return false
	}
	if !st.roundOn.Load() && t < holdLimit {
		return true
	}
	st.heldTill = math.Max(t, 1e-9)
	return false
}

// ---- dying and being born. A person who dies has no say over the body until the creature is there and its first
// animation has played. The host would take a bot's commands all the while, and the body would slide about as it falls
// and as it changes.

// birthTime is how long the first animation of a creature lasts, in seconds, measured in the game (motion 500, until it
// gives way to standing still). A person holding the walk key sets off at that very moment.
func birthTime(variant string) float64 {
	key := strings.ToLower(variant)
	switch {
	case strings.Contains(key, "tyrant"), strings.Contains(key, "hunter"):
		return 1.0
	case strings.Contains(key, "jack"):
		return 1.35
	case strings.Contains(key, "lycan"):
		return 1.75
	default: // Fat Molded and Nemesis
		return 1.5
	}
}

// turning tells whether the bot has to leave its body alone: it is dying, or it is a creature that is still being born.
func (st *botState) turning(t float64, me SlotPos, have bool) bool {
	if st.kind == "creature" && t-st.bornAt < birthTime(st.variant) {
		return true
	}
	return have && me.Name == st.char.Name && me.gone()
}

// killer is who the bot blames for its death, t seconds into its stream: nobody (-1) if it blew itself up.
func (st *botState) killer(t float64) int {
	if since := t - st.bowSelfDestructAt; since >= 0 && since < 3 {
		return noKiller
	}
	if who, at := st.brain.LastAttacker(); who >= 0 && t-at <= 6 {
		return who
	}
	return st.foe
}

const noKiller = -1

// stopActing lets go of everything the bot was doing with its body.
func (st *botState) stopActing(t float64) {
	st.clearBowAttack()
	st.skillUntil = math.Min(st.skillUntil, t) // the order is ended as always, below
	st.cloakUntil, st.stalkUntil, st.keepUntil, st.skillCtl = 0, 0, [3]float64{}, 0
	st.combat.reloadT0, st.combat.reloadOff = -1, false
	st.brain.Reset() // where it was going and who it was after
}

// interrupt lets go of what a body that has just been staggered or thrown was doing, and starts it anew when it is up.
func (st *botState) interrupt(t float64) {
	if st.skillSlot != 0 && st.skillCtl > t {
		st.keepUntil[st.skillSlot] = 0 // cut before its effect began
	}
	st.skillUntil = math.Min(st.skillUntil, t) // the order is ended as always, below
	st.skillCtl = 0
	st.combat.reloadT0, st.combat.reloadOff = -1, false
	st.brain.Interrupt()
}

// ---- input stream

func randBetween(a, b float64) float64 { return a + rand.Float64()*(b-a) }

func kindaName(b brain.Body) string {
	if b.Kind == brain.Creature {
		return "creature"
	}
	return "survivor"
}

// shouldReload says whether a survivor should start a reload now: the magazine is low (but not empty) and it is a
// lull—nobody to shoot, the target is out of sight, or it is out of range. Empty magazines are still reloaded by the
// shot that empties them; a reload in progress is never restarted.
func shouldReload(ammo, threshold int, creature, shootOn, infiniteAmmo, reloading, hasTarget, los bool, dist, shootRange float64) bool {
	if creature || !shootOn || infiniteAmmo || reloading || ammo <= 0 || ammo >= 50 || ammo > threshold || threshold <= 0 {
		return false
	}
	return !hasTarget || !los || dist > shootRange
}

// shouldTacticalReload is trigger discipline between bursts: when a burst ends with low ammo, reload before the
// next burst if the victim is not dangerously close (or if the magazine is nearly dry). It never starts while a
// skill/roll/reload is running, with infinite ammo, or on an empty/full magazine.
func shouldTacticalReload(ammo, threshold int, creature, shootOn, infiniteAmmo, reloading, rolling, firing, skillOn bool,
	hasTarget, los bool, dist, near float64) bool {
	if creature || !shootOn || infiniteAmmo || reloading || rolling || firing || skillOn ||
		ammo <= 0 || ammo >= 50 || threshold <= 0 || ammo > threshold {
		return false
	}
	if !hasTarget || !los || dist > near*0.9 {
		return true
	}
	return ammo <= max(3, threshold/3)
}

// clampCreatureFollow keeps the distance where a creature stops to attack below its attack reach, even when a
// script sets a very short creature_attack_range.
func clampCreatureFollow(follow, attackRange float64) float64 {
	if follow < 0.6 {
		follow = 0.6
	}
	if attackRange > 0 && follow > attackRange*0.8 {
		follow = attackRange * 0.8
	}
	return follow
}

// clearBowAttack forgets a held creature action (cancelled, out of range, body change or target switch).
func (st *botState) clearBowAttack() {
	st.bowAtkUntil, st.bowAtkBits, st.bowAtkLook = 0, 0, false
	st.bowAtkKind, st.bowAtkAction, st.bowAtkRange, st.bowAtkTarget = "", "", 0, -1
	st.bowAtkRoot = false
}

// bowCancelMargin is how far a victim may drift after an action was committed before the bot stops feeding the
// button. Melee swings have almost no tolerance; projectiles/gap closers tolerate a step while the animation plays.
func bowCancelMargin(kind string) float64 {
	switch kind {
	case "normal", "heavy":
		return 0.55
	case "ultimate":
		return 1.6
	default:
		return 1.3
	}
}

// noteBody applies an ownership claim to the bot's own or host's body and returns true when that body changed.
// Form comes from the authoritative creation prefab (formKind/formVariant when formKnown); without one the body is
// not guessed from spawn-number parity or "life" digits — observeForms fills it in as soon as the prefab record
// arrives, and the host's stream is ordered so a new body claim always names the newest body.
func noteBody(st *botState, oid []byte, ch netid.Char, formKnown bool, formKind brain.Kind, formVariant string) bool {
	if ch.Slot == st.slot {
		changed := st.char == nil || st.char.Name != ch.Name
		kindFlip := formKnown && st.kind != kindName(formKind)
		if !changed && !kindFlip {
			return false
		}
		if changed {
			st.variant = ""
			if !formKnown {
				st.kind = "survivor" // safe default until the prefab record arrives; never a spawn-number guess
			}
		}
		if formKnown {
			st.kind = kindName(formKind)
			st.variant = formVariant
		}
		cc := ch
		st.char, st.charID = &cc, append([]byte(nil), oid...)
		return true
	}
	if ch.Slot == 0 {
		changed := st.hostChar == nil || st.hostChar.Name != ch.Name || formKnown && (st.hostKind != formKind || st.hostVariant != formVariant)
		if !changed {
			return false
		}
		cc := ch
		st.hostChar, st.hostCharID = &cc, append([]byte(nil), oid...)
		if formKnown {
			st.hostKind, st.hostVariant = formKind, formVariant
		}
		return true
	}
	return false
}

const (
	stalkFar      = 14.0 // m: from further than this Hunk comes in shooting, cloaked or not
	cloakFar      = 13.0 // m: he cloaks from no further than he can walk while it lasts
	cloakFor      = 3.2  // s he stays cloaked: running about unseen and unarmed for longer is where he showed without an animation
	stalkPatience = 3.2  // s of walking up with the gun down before he fires instead
	uncloakGap    = .45  // s between the cloak ending and the blade
)

// moment sums up the bot's situation for choosing a skill.
func (st *botState) moment(t float64, at nav.Vec, me SlotPos, foe brain.Body, dist float64) skillMoment {
	m := skillMoment{foe: foe.Kind, dist: dist, dy: foe.Y - at[1], los: st.brain.LOS, sinceShot: t - st.shotAt,
		sinceHit: t - st.hitAt, health: -1}
	if me.HasHP {
		m.health = float64(me.HP) / float64(me.MaxHP)
	}
	if foe.HasYaw {
		m.unseen = math.Abs(wrapAngle(math.Atan2(at[0]-foe.X, at[2]-foe.Z)-foe.Yaw)) > 1.3
	}
	for i, d := range survivorSkillPair(st.variant) {
		if d.melee && st.skillReady[i] <= t+dist/3.9+1 {
			m.bladeSoon = true
		}
	}
	return m
}

// bladeReady: the close move of a cloaked survivor would start now.
func bladeReady(st *botState, t, dist float64) bool {
	for i, d := range survivorSkillPair(st.variant) {
		if d.melee && t >= st.skillReady[i] && t >= st.skillNext && dist <= d.rangeM {
			return true
		}
	}
	return false
}

// weaponType is the type of the gun in hand, as the client reports it with every command (the low byte of V90). The
// capture this comes from was Claire's, and her type was sent for everybody. Hunk's own is used for him: with
// a gun he does not carry his body was seen without an animation. The others work with hers and keep it.
func weaponType(variant string) uint32 {
	if variantKey(variant) == "hunk" {
		return 0x25
	}
	return 0x23
}

// followNewBody takes over the slot's newest body when the claim that names it was missed or came out of order:
// commands for a body that is gone leave the new one standing where it was born.
func (h *Handler) followNewBody(c *Ctx, st *botState, hp *Positions) {
	me, ok := hp.Slots[st.slot]
	if !ok || me.Name == "" || me.Name == st.char.Name {
		st.newerSince = time.Time{}
		return
	}
	slot, group, n, ok := parseBodyName(me.Name)
	if !ok || slot != st.slot || n <= st.char.N {
		return
	}
	if st.newerSince.IsZero() {
		st.newerSince = time.Now()
		return
	}
	if time.Since(st.newerSince) < 700*time.Millisecond {
		return
	}
	st.newerSince = time.Time{}
	form, known := h.formFor(c.PlayerNonce, c.Game, slot)
	known = known && form.name == me.Name
	if noteBody(st, be32(netid.ID("RGO", me.Name)), netid.Char{Slot: slot, Life: group, N: n, Name: me.Name}, known, form.kind, form.variant) {
		h.log("hostbot", "bot %d body taken from the game: %s (%s %s)", c.BotNumber, me.Name, st.kind, st.variant)
	}
}

// wakeState watches that a creature really walks.
type wakeState struct {
	set     bool
	awake   bool // the body has moved since it was born
	at      [2]float64
	since   float64 // since when it has been at that spot
	pushFor float64 // until when it walks straight, no attacks
	restart float64 // when its walk was last started over
}

const (
	wakeStep    = 0.4 // m that count as having moved
	wakeStart   = 1.0 // s a new body is given before its walk is started over, and again every so often
	wakeFar     = 2.0 // s standing still with the victim out of reach
	wakeNear    = 9.0 // s standing still with the victim in reach: it is hitting nothing
	wakePush    = 1.2 // s it walks straight on
	settleLimit = 6.0 // s after which a body that has not moved is treated like any other
)

// wakeUp gets a creature that stands still going. A body fresh out of the transformation ignores its commands for a
// moment: the start of the walk is lost with them, and without a start the game never plays the walk. So until the
// body has moved the walk is started over again and again, and a body that stops for long is walked straight out of
// where it is. Returns true when it starts doing the latter.
func (st *botState) wakeUp(t float64, at nav.Vec, dist float64, someone bool, reach float64) bool {
	w := &st.wake
	if !w.set {
		w.set, w.at, w.since, w.restart = true, [2]float64{at[0], at[2]}, t, t
	}
	if math.Hypot(at[0]-w.at[0], at[2]-w.at[1]) > wakeStep {
		w.at, w.since, w.awake = [2]float64{at[0], at[2]}, t, true
	}
	still := t - w.since
	st.brain.Settling = !w.awake && t-st.bornAt < settleLimit
	started := false
	limit := wakeFar
	if someone && dist <= reach+0.4 {
		limit = wakeNear
	}
	if still > limit && t >= w.pushFor {
		w.pushFor, w.since = t+wakePush, t
		started = true
	}
	near := someone && dist <= reach+0.4
	if (!w.awake && !near && t-w.restart >= wakeStart) || started {
		w.restart = t
		st.bowGait = gaitIdle
	}
	st.brain.Push = t < w.pushFor
	if st.brain.Push {
		st.clearBowAttack()
		st.bowAtkNext = math.Max(st.bowAtkNext, w.pushFor)
	}
	return started
}

func wrapAngle(a float64) float64 {
	a = math.Mod(a+math.Pi, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a - math.Pi
}

// baseTimestamp is the message's first argument: the command the window is a delta of. The host keeps the first
// command of every full window as a candidate (RemotePlayer.ucBaseCandidateQueue) and only drops the ones older
// than this value. With 0 it kept them all, each holding a 4 KB block, and the game ran out of its 256 MB pool
// after about two minutes with three bots. Just before the window's own first command matches no candidate, so the
// window is still read in full, and everything older goes.
func baseTimestamp(first uint64) int {
	if first == 0 {
		return 0
	}
	return int(first) - 1
}

func (h *Handler) startStream(c *Ctx, st *botState, syn map[string]any) {
	hz := 80.0
	if v, ok := syn["hz"].(float64); ok && v > 0 {
		hz = v
	}
	dur := 3600.0
	if v, ok := syn["seconds"].(float64); ok {
		dur = v
	}
	cfg := brain.FromMap(syn)
	shootOn := true
	if v, ok := syn["shoot"].(bool); ok {
		shootOn = v
	}
	infiniteAmmo, _ := syn["infinite_ammo"].(bool)
	// petientBits while walking with the gun up (see usercmd.Petient*). An untested combination can crash the
	// host, so the script can fall back to the standing-aim value (272 = 0x0110) without a rebuild.
	holdWalk := usercmd.PetientHoldWalk | usercmd.PetientFocusHold
	if v, ok := syn["hold_walk_bits"].(float64); ok && v > 0 && v < 65536 {
		holdWalk = uint16(v)
	}
	creatureOn := true
	if v, ok := syn["creature"].(bool); ok {
		creatureOn = v
	}
	// creature attack: actionBits are EExecuteActionType flags (usercmd.BowAct*); every creature's control table
	// has NORMAL_ATTACK on R2, SPECIAL_SKILL on R1 and ULTIMATE_SKILL on L1.
	// "creature_attack_bits": 0 switches the attack off without a rebuild.
	bowAtk, bowRange := uint16(usercmd.BowActNormalAttack), 1.9
	if v, ok := syn["creature_attack_bits"].(float64); ok && v >= 0 && v < 65536 {
		bowAtk = uint16(v)
	}
	if v, ok := syn["creature_attack_range"].(float64); ok && v > 0 {
		bowRange = v
	}
	bowSpecial, bowUlt := uint16(usercmd.BowActSpecialSkill), uint16(usercmd.BowActUltimate)
	if v, ok := syn["creature_skill_bits"].(float64); ok && v >= 0 && v < 65536 {
		bowSpecial = uint16(v)
	}
	if v, ok := syn["creature_ultimate_bits"].(float64); ok && v >= 0 && v < 65536 {
		bowUlt = uint16(v)
	}
	// No creature has a "heavy" attack: the control table of each one (BOWPlayerControlActionTable) maps only the
	// attack (0x4), the skill (0x10) and the ultimate (0x20). A press of 0x8 asked the game for nothing while the
	// bot stood still for it, and it was the creature bots' most frequent move. 8, the old default, counts as off.
	bowHeavy := uint16(0)
	if v, ok := syn["creature_heavy_bits"].(float64); ok && v >= 0 && v < 65536 && uint16(v) != usercmd.BowActHeavyAttack {
		bowHeavy = uint16(v)
	}
	aiLevel := cfg.AILevel
	// creatures always close in to striking distance; between hits they stay on the target. Each BOW profile
	// carries its own honest walk speed; the script can still override it with creature_speed.
	bowSpeedOverride := 0.0
	if v, ok := syn["creature_speed"].(float64); ok && v > 0 {
		bowSpeedOverride = v
	}
	bowFollow, bowPause := 1.3, [2]float64{0.8, 1.5}
	if v, ok := syn["creature_follow"].(float64); ok && v > 0 {
		bowFollow = v
	}
	if v, ok := syn["creature_attack_pause"].([]any); ok && len(v) == 2 {
		lo, ok1 := v[0].(float64)
		hi, ok2 := v[1].(float64)
		if ok1 && ok2 && lo >= 0.5 && hi >= lo {
			bowPause = [2]float64{lo, hi}
		}
	}
	bowFollow = clampCreatureFollow(bowFollow, bowRange)

	skillChance := math.Max(0, math.Min(1, cfg.SkillChance))
	survivorSkills := true
	if v, ok := syn["survivor_skills"].(bool); ok {
		survivorSkills = v
	}
	reloadAt := 12 // start a reload in a lull when the magazine is this low (0 turns it off)
	if v, ok := syn["reload_threshold"].(float64); ok && v >= 0 && v <= 50 {
		reloadAt = int(v)
	}
	usualReload := reloadAt
	tune := func() {
		st.tuned, reloadAt = cfg.Tuned, usualReload
		if cfg.Tuned.Set {
			reloadAt = int(cfg.Tuned.ReloadAt)
		}
	}
	tune()
	t0 := time.Now().Add(300 * time.Millisecond)
	h.log("hostbot", "bot %d input stream %.0f Hz (brain: roam)", c.BotNumber, hz)
	key := [2]uint32{c.PlayerNonce, c.BotNonce}
	// follow takes over a difficulty changed in the middle of the match.
	follow := func() {
		now, ok := h.Script()["usercmd_synth"].(map[string]any)
		if !ok {
			return
		}
		next := brain.FromMap(now)
		infinite, _ := now["infinite_ammo"].(bool)
		if next == cfg && infinite == infiniteAmmo {
			return
		}
		if next.AILevel != aiLevel {
			h.log("hostbot", "bot %d: difficulty %d -> %d", c.BotNumber, aiLevel, next.AILevel)
		}
		syn, cfg, aiLevel, infiniteAmmo = now, next, next.AILevel, infinite
		tune()
		skillChance = math.Max(0, math.Min(1, cfg.SkillChance))
		if v, ok := now["shoot"].(bool); ok {
			shootOn = v
		}
		if st.brain != nil {
			st.brain.SetConfig(cfg)
		}
	}
	var tick func(k int) func() []byte
	tick = func(k int) func() []byte {
		return func() []byte {
			h.mu.Lock()
			live := h.states[key] == st
			h.mu.Unlock()
			if !live || float64(k) >= dur*hz {
				return nil
			}
			next := t0.Add(time.Duration(float64(k+1) / hz * float64(time.Second)))
			c.Schedule(math.Max(0, time.Until(next).Seconds()), tick(k+1))
			hp := h.Positions()
			if hp == nil || st.char == nil {
				return nil
			}
			if k%int(hz) == 0 && k > 0 {
				follow()
			}
			h.followNewBody(c, st, hp)
			t := float64(k) / hz
			name := st.char.Name
			target := netid.ID("RPC", name)
			if target != st.winTarget {
				if st.brain != nil && st.winTarget != 0 {
					killer := st.killedBy
					if !st.wasTurning {
						killer = st.killer(t) // the new body came before the old one was seen dying
					}
					if killer >= 0 && killer != st.slot {
						deaths, _ := h.registerBotDeath(c.PlayerNonce, st.slot, killer, cfg)
						if deaths > 0 {
							h.log("hostbot", "bot %d died to slot %d (grudge %d, mood now %s)", c.BotNumber, killer, deaths, st.moodName)
						}
					}
				}
				st.killedBy, st.wasTurning = noKiller, false
				st.win, st.bowWin, st.winTarget = nil, nil, target
				st.bowGait, st.bowFace = gaitIdle, nil
				st.clearBowAttack()
				st.bowAtkNext, st.bowAtkCount, st.bowCombo = 0, 0, 0
				st.bowNextSkill, st.bowNextUlt, st.bowNextHeavy = 0, 0, 0
				st.bowEnergySet, st.stalkUntil, st.stalkFrom = false, 0, 0
				st.bornAt, st.bowSwingAt, st.wake = t, 0, wakeState{}
				st.lastHP, st.hitAt, st.shotAt = 0, -99, -99
				if st.kind == "creature" {
					h.log("hostbot", "bot %d comes back as %s (capsules picked up %d, handed %d)", c.BotNumber, st.variant, st.errand.virus, st.gifts)
				} else {
					h.giftCapsules(c, st, cfg, syn)
				}
				h.dropErrand(st)
				st.errand = newErrands(t)
				st.arms, st.ownGun, st.share = arms{next: t + 2}, 0, share{}
				if st.kind == "creature" {
					st.bowNextSkill, st.bowNextUlt = t+skillAfterBirth, t+skillAfterBirth
				}
				st.cloakUntil, st.keepUntil, st.skillCtl = 0, [3]float64{}, 0
				st.bowHoldSince, st.bowHoldOff = 0, 0

				st.bowEnrageUntil, st.bowEnrageAt, st.bowSelfDestructAt = 0, -99, -99
				st.skillUntil, st.skillT0, st.skillSlot, st.skillOrder, st.skillBits, st.skillFullBody = 0, 0, 0, 0, 0, false
				st.skillReady = skillStartReady(st.variant, t) // skills arrive half charged, as in the game
				st.skillNext = t + randBetween(0.9, 2.2)       // first skill after a short moment in the new body
				if aiLevel <= 1 {
					st.skillNext = t + randBetween(1.8, 4.0)
				}

				if st.brain != nil {
					st.brain.Reset()
					st.brain.Reloading = false // a new body arrives with a full magazine
				}
				st.foe = -1
				st.combat.ammo, st.combat.reloadT0, st.combat.spread = 50, -1, 8000
				h.log("hostbot", "bot %d now driving %s (%s %s)", c.BotNumber, name, st.kind, st.variant)
			}
			if st.brain == nil {
				st.brain = brain.New(cfg, h.Nav)
			}
			me, have := hp.Slots[st.slot]
			creature := st.kind == "creature"
			profile := creatureProfileFor(st.variant)
			bowSpeed := profile.speed
			if bowSpeed <= 0 {
				bowSpeed = 4.0
			}
			if bowSpeedOverride > 0 {
				bowSpeed = bowSpeedOverride
			}
			bowSkills := skillChance
			if cfg.Tuned.Set {
				bowSpeed, bowSkills = bowSpeed*cfg.Tuned.Speed, cfg.Tuned.Skill
			}
			if creature != st.wasCreature {
				st.wasCreature = creature
				st.clearBowAttack()
				st.bowAtkCount = 0
				st.bowEnrageUntil, st.bowEnrageAt, st.bowSelfDestructAt = 0, -99, -99
				st.skillUntil, st.skillSlot, st.skillOrder, st.skillBits, st.skillFullBody = 0, 0, 0, 0, false
				st.brain.Reset()
			}
			limitedAmmo := !creature && shootOn && !infiniteAmmo && hp.HasItems
			dry := limitedAmmo && st.combat.ammo <= 0 && st.errand.reserve <= 0
			from := nav.Vec{me.X, me.Y, me.Z}
			if !have {
				from = nav.Vec{hp.X, hp.Y, hp.Z}
			}
			foes := h.others(hp, c.PlayerNonce, c.Game, st.slot)
			waiting := st.heldTill == 0
			held := st.held(t)
			turning := !held && !waiting && st.turning(t, me, have)
			if held || turning {
				foes = nil
			}
			if turning != st.wasTurning {
				st.wasTurning = turning
				if turning && me.gone() {
					st.killedBy = st.killer(t) // before it forgets everything
				}
				st.stopActing(t)
				st.wake = wakeState{}
				h.log("hostbot", "bot %d leaves its body alone: %v (%s %s)", c.BotNumber, turning, st.kind, st.variant)
			}
			// Staggered, thrown or on the floor: a person can do nothing until the body is up again.
			down := !held && !turning && !creature && have && me.Name == name && me.Down
			if down != st.wasDown {
				st.wasDown = down
				st.interrupt(t)
				if down {
					h.log("hostbot", "bot %d is down", c.BotNumber)
				}
			}
			at := nav.Vec{me.X, me.Y, me.Z}
			if creature && t < st.bowAtkUntil && st.bowAtkAction != "enrage" {
				st.finish.struck(st.bowAtkTarget, t)
			}
			was := st.finish.victim
			finishing := creature && !held && !turning && have && me.Name == name && st.finish.on(at, hp.Slots, t)
			if finishing && was == "" {
				h.log("hostbot", "bot %d holds still to finish %s at (%.1f,%.1f,%.1f)", c.BotNumber, st.finish.victim, at[0], at[1], at[2])
			}
			still := turning || down || finishing
			if !held && waiting {
				h.log("hostbot", "bot %d is let go", c.BotNumber)
				st.bornAt = t
				st.skillReady = skillStartReady(st.variant, t)
				st.skillNext = math.Max(st.skillNext, t+randBetween(0.9, 2.2))
				st.brain.Reset()
			}
			nowS := nowAbs()
			if st.socialTick == 0 || nowS-st.socialTick >= 0.25 {
				st.socialTick = nowS
				st.rage = h.rageFor(c.PlayerNonce, st.slot, cfg)
				nearest := 1e9
				for _, b := range foes {
					if d := math.Hypot(b.X-from[0], b.Z-from[2]); d < nearest {
						nearest = d
					}
				}
				var maxRage float64
				for _, r := range st.rage {
					if r > maxRage {
						maxRage = r
					}
				}
				mood, moodName := h.currentMood(c.PlayerNonce, st.slot, aiLevel, nearest, maxRage)
				st.mood = mood
				if st.moodName != moodName {
					st.moodName = moodName
					h.log("hostbot", "bot %d mood: %s (kind %s)", c.BotNumber, moodName, st.kind)
				}
			}
			st.brain.SetPersonality(st.mood)
			st.brain.SetRage(st.rage)
			st.brain.Shooting = shootOn && !creature && (!dry || st.arms.use != 0)
			st.brain.Melee, st.brain.MeleeSpeed = creature && creatureOn, bowSpeed
			if creature && st.bowGait != gaitLoop {
				st.brain.MeleeSpeed = bowStartSpeed // the start motion covers ground slowly
			}
			st.brain.MeleeStop = bowFollow
			var resolved *nav.Vec
			if have && me.Name == name {
				p := st.footing.keep(st.brain.Map, name, at, t, !still)
				if apart(p, at) > footLeap && !st.footing.said {
					st.footing.said = true
					h.log("hostbot", "bot %d body at (%.1f,%.1f,%.1f) is not believed, it stays at (%.1f,%.1f,%.1f)",
						c.BotNumber, at[0], at[1], at[2], p[0], p[1], p[2])
				}
				if finishing {
					p = st.finish.room(st.brain.Map, p, st.facing, 1/hz)
				}
				resolved = &p
			}
			if !creature && have && me.Name == name && me.HasHP {
				if me.HP < st.lastHP {
					st.hitAt = t
					st.brain.Hit(t, from)
				}
				st.lastHP = me.HP
			}
			foe, someone := st.brain.Choose(t, from, foes)
			if finishing {
				someone = false // both hands are full
			}
			cs := &st.combat
			distFoe := 0.0
			if someone {
				distFoe = math.Hypot(foe.X-from[0], foe.Z-from[2])
			}
			if creature && creatureOn && !turning && !finishing && have && me.Name == name {
				if st.wakeUp(t, from, distFoe, someone, bowRange) {
					h.log("hostbot", "bot %d creature %s has not moved: walking it out", c.BotNumber, st.variant)
				}
			} else {
				st.brain.Settling, st.brain.Push = false, false
			}
			if dry {
				if st.errand.dryAt == 0 {
					st.errand.dryAt = t
				}
				if !st.errand.on && t-st.errand.dryAt > dryPatience {
					cs.ammo, dry = magazine, false // no box anywhere: a bot with nothing to fire is no use to anybody
					h.log("hostbot", "bot %d found no ammo box and gets one magazine", c.BotNumber)
				}
			} else {
				st.errand.dryAt = 0
			}
			up := !held && !still && !creature && have && me.Name == name && !(me.HasHP && me.HP <= 0)
			h.armUp(c, st, t, hp, me, cfg, !held && !waiting, up)
			if up {
				h.errands(c.PlayerNonce, c.BotNumber, st, t, from, hp, me,
					pressed(st, t, foe, someone, distFoe), someone && st.brain.LOS && distFoe < 22, limitedAmmo, dry, cfg)
				if cs.ammo <= 0 && cs.reloadT0 < 0 && shootOn && st.arms.use == 0 && !st.changing(t, me) {
					// Rounds came in, or the magazine ran out at a moment when the hands were busy.
					if infiniteAmmo {
						cs.ammo = magazine
					} else if !limitedAmmo || st.errand.reserve > 0 {
						cs.reloadT0, cs.reloadOff = t+0.1, false
						st.brain.Reloading = true
					}
				}
			} else {
				h.dropErrand(st)
				st.brain.Errand = nil
			}
			if st.share.echo != 0 {
				me.Gear.Slots[st.share.echo] = 0 // spent already: not to be used again
			}
			// Cancel a held creature action when it no longer makes sense (target changed/died, victim left its
			// real range, went up another floor or hid behind cover). Self-buff Enrage holds are never cancelled.
			holdActive := creature && t < st.bowAtkUntil
			if holdActive && st.bowAtkAction != "enrage" {
				bad := !someone || st.bowAtkTarget != foe.Slot ||
					distFoe > st.bowAtkRange+bowCancelMargin(st.bowAtkKind) ||
					math.Abs(foe.Y-from[1]) > 3.2 ||
					(!st.brain.LOS && st.bowAtkRange > 2.2)
				if bad {
					st.clearBowAttack()
					holdActive = false
					st.bowAtkNext = math.Max(st.bowAtkNext, t+0.20)
				}
			}
			// A ranged/gap bioweapon skill needs the creature to stop at its real skill range instead of running
			// all the way into melee first. Buff Enrage and Self Destruct do not change the chase range.
			if creature && someone {
				// Only with the victim in sight and on this floor: a creature that stopped at skill range behind a
				// wall, or under a balcony, stood there doing nothing.
				// And never for long: a creature that has been standing at skill range for a moment without the
				// skill coming out (the choice was not taken, the angle is wrong) goes in for the melee instead.
				rr := creatureReadyRange(st, t, profile, bowSpecial, bowUlt, bowRange)
				if rr > 0 && t >= st.bowHoldOff && distFoe <= rr+2.0 && st.brain.LOS && math.Abs(foe.Y-from[1]) < 3.0 {
					stop := math.Max(bowFollow, rr*0.85)
					waiting := distFoe <= stop && distFoe > bowRange && t >= st.bowAtkUntil
					switch {
					case !waiting:
						st.bowHoldSince = t
					case t-st.bowHoldSince > readyStopPatience:
						st.bowHoldOff, st.bowHoldSince = t+readyStopOff, t
						stop = bowFollow
					}
					st.brain.MeleeStop = stop
				} else {
					st.bowHoldSince = t
				}
			}
			if st.brain.Push {
				st.brain.MeleeStop = 0.3
			}
			// Low-magazine trigger discipline: cap the next burst so a bot with a nearly empty magazine does not
			// empty it in one spray; the tactical reload between bursts then refills instead of dry-firing.
			st.brain.BurstCap = 0
			if !creature && shootOn && !infiniteAmmo && reloadAt > 0 && cs.reloadT0 < 0 && cs.ammo <= min(reloadAt, usualReload) {
				st.brain.BurstCap = min(4, max(1, cs.ammo-1))
			}
			// Root full-body survivor skills and creature attack animations so commands do not fight the body
			// animation; lock dodges while a survivor skill is running so a roll cannot cancel it.
			skillBusy := !creature && st.skillSlot != 0 && t < st.skillUntil
			st.brain.DodgeLock = skillBusy || t < st.arms.pull
			st.brain.Rooted = held || still || (skillBusy && st.skillFullBody) || (holdActive && st.bowAtkRoot)
			// A survivor with a short-range move ready goes in for it instead of waiting for the enemy to walk into
			// it; this is how Kick/HotDogger/ChargeFist get used. On every tier: the lower ones only take
			// longer to notice the move is back (skillSlack). Never into a creature: that one is kept at a distance.
			st.brain.WantClose, st.brain.CloseDist = false, 0
			st.brain.KeepOff = specials[st.arms.use].from
			if !creature && someone && foe.Kind == brain.Survivor && survivorSkills && skillChance > 0 && !skillBusy &&
				!st.brain.Reloading && st.arms.use == 0 && !st.changing(t, me) && cs.reloadT0 < 0 && t >= st.skillNext && distFoe <= 12 {
				for i, def := range survivorSkillPair(st.variant) {
					if def.melee && !def.off && def.rangeM >= 2 && def.rangeM <= 6 && t >= st.skillReady[i] && distFoe > def.rangeM*0.75 {
						st.brain.WantClose = true
						st.brain.CloseDist = math.Max(2.0, def.rangeM*0.78)
						break
					}
				}
			}
			// Under Stealth with the close move coming back in time: stop shooting and walk up for it. Hard and
			// Nightmare go round to the back; Easy and Medium walk straight in and give themselves away sooner.
			st.brain.Stalk, st.brain.StalkBehind = false, aiLevel >= 2
			if !creature && someone && foe.Kind == brain.Survivor && t < st.stalkUntil && !skillBusy &&
				distFoe <= stalkFar && (st.stalkFrom == 0 || t-st.stalkFrom < stalkPatience) {
				for i, def := range survivorSkillPair(st.variant) {
					// only when the move will be charged by the time the bot gets there: it never stands next to
					// its target waiting for it
					if def.melee && !def.off && math.Max(st.skillReady[i], st.skillNext) <= t+distFoe/3.9+0.6 {
						st.brain.Stalk = true
						if st.stalkFrom == 0 {
							st.stalkFrom = t
						}
						st.brain.CloseDist = math.Max(2.0, def.rangeM*0.78)
						break
					}
				}
			}
			var act brain.Action
			if still {
				// Where the game has the body, facing where it faced: nothing pulls at it.
				act = brain.Action{Pos: resolved, Body: st.facing, Look: st.facing, MoveYaw: st.facing}
				if turning {
					st.foe = -1
				}
			} else if someone {
				if foe.Slot != st.foe {
					st.foe = foe.Slot
					h.log("hostbot", "bot %d goes after slot %d (%s %s)", c.BotNumber, foe.Slot, kindaName(foe), foe.Variant)
				}
				act = st.brain.Step(t, 1/hz, foe.Host, resolved)
			} else {
				if st.foe != -1 {
					st.foe = -1
					h.log("hostbot", "bot %d has no target", c.BotNumber)
				}
				act = st.brain.Roam(t, 1/hz, resolved)
			}
			if act.Pos == nil {
				return nil
			}
			st.facing = act.Body
			// Reload during a lull or between bursts, using this tick's fresh line of sight. Starting it here,
			// before the input is encoded, keeps this tick's shot/gun-up state off and avoids dry-firing a whole
			// magazine at bad range: when a burst ends with low ammo the bot reloads while the target is not close.
			skillOn := st.skillSlot != 0 && t < st.skillUntil
			rollingNow := act.Rolling || st.brain.InRoll()
			canReload := !still && st.arms.use == 0 && !st.changing(t, me) && (!limitedAmmo || st.errand.reserve > 0)
			tacticalReload := canReload && cs.reloadT0 < 0 && shouldTacticalReload(cs.ammo, reloadAt, creature, shootOn, infiniteAmmo,
				st.brain.Reloading, rollingNow, act.Firing, skillOn, someone, st.brain.LOS, distFoe, cfg.Near)
			if canReload && !rollingNow && !skillOn && (shouldReload(cs.ammo, reloadAt, creature, shootOn, infiniteAmmo, st.brain.Reloading,
				someone, st.brain.LOS, distFoe, cfg.ShootRange) || tacticalReload) {
				cs.reloadT0, cs.reloadOff = t+0.1, false
				st.brain.Reloading = true
				act.Aim, act.Firing, act.Shot = nil, false, false
			}
			if k%int(2*hz) == 0 && have {
				p := *act.Pos
				reload := "n"
				if cs.reloadT0 >= 0 {
					reload = "y"
				}
				los := "n"
				if st.brain.LOS {
					los = "y"
				}
				h.log("hostbot", "bot %d cmd=(%.1f,%.1f,%.1f) body=(%.1f,%.1f,%.1f) d_xz=%.2f dy=%.2f state=%s ammo=%d shots=%d reload=%s los=%s kind=%s variant=%s mood=%s foe=%d moving=%v",
					c.BotNumber, p[0], p[1], p[2], me.X, me.Y, me.Z, math.Hypot(p[0]-me.X, p[2]-me.Z), p[1]-me.Y,
					st.brain.State, cs.ammo, cs.shots, reload, los, st.kind, st.variant, st.moodName, st.foe, act.Moving)
			}
			ts := uint64(float64(k)*1000/hz) + 20
			var A, B []byte
			var first uint64 // timestamp of the window's first command
			if creature {
				if !creatureOn {
					return nil
				}
				// Measure reach from where the host has the body (it trails the commanded position while the walk
				// starts and drifts during the stop motion).
				p := *act.Pos
				if resolved != nil {
					p = *resolved
				}
				dx, dz := foe.X-p[0], foe.Z-p[2]
				dist := math.Hypot(dx, dz)
				targetYaw := 0.0
				if someone {
					targetYaw = math.Atan2(dx, dz)
				}
				power, bits, wheel, moveYaw, look := st.creatureGait(t, act)
				body := *st.bowFace
				// While walking, the gait turns the body toward the travel direction and watch follows it. Once
				// stationary/in an attack, turn smoothly toward the victim instead of snapping and fighting WHEEL.
				if someone && !act.Moving {
					maxStep := 8.0 / hz
					d := wrapAngle(targetYaw - *st.bowFace)
					*st.bowFace = wrapAngle(*st.bowFace + max(-maxStep, min(maxStep, d)))
					body, moveYaw, look = *st.bowFace, *st.bowFace, targetYaw
				}
				if t >= st.bowAtkUntil && someone && bowAtk != 0 && (!cfg.Tuned.Set || dist < 2 || st.brain.Noticed(t)) {
					aligned := math.Abs(wrapAngle(targetYaw-*st.bowFace)) < 0.55
					rage := st.brain.RageAt(foe.Slot)
					choice := chooseCreatureAttack(st, aiLevel, t, dist, foe.Y-p[1], st.brain.LOS, aligned, profile,
						bowAtk, bowSpecial, bowUlt, bowHeavy, bowRange, bowPause, bowSkills, st.mood.SkillLove, rage, rand.Float64())
					if choice.bits != 0 {
						st.bowAtkBits, st.bowAtkUntil, st.bowAtkLook = choice.bits, t+choice.hold, choice.lookAt
						st.bowAtkKind, st.bowAtkAction = choice.kind, choice.action
						st.bowAtkRange, st.bowAtkTarget = choice.rangeM, foe.Slot
						st.bowAtkRoot = choice.root
						st.bowAtkCount++
						st.brain.Struck(t)
						if choice.kind == "normal" {
							if st.bowAtkCount%12 == 1 {
								h.log("hostbot", "bot %d creature attack #%d (bits %#x, %.1f m)", c.BotNumber, st.bowAtkCount, choice.bits, dist)
							}
						} else {
							h.log("hostbot", "bot %d creature %s %s %s (bits %#x, %.1f m, rage %.1f, mood %s)",
								c.BotNumber, profile.key, choice.kind, choice.action, choice.bits, dist, rage, st.moodName)
						}
					}
				}
				if t < st.bowAtkUntil {
					if st.bowAtkRoot {
						bits = st.bowAtkBits | (bits & 0xff00)
						power, wheel = 0, 0
					} else {
						// Self-buff (Enrage) can be activated while chasing: keep walk bits/power and add the skill.
						bits |= st.bowAtkBits
					}
					if st.bowAtkLook && someone {
						body = *st.bowFace
						look = targetYaw
					}
				}
				cmd := usercmd.BowCmd{TS: ts, Pos: usercmd.Vec3(*act.Pos), RotY: wrapAngle(body),
					Power: power, Wheel: wheel, MoveAngle: wrapAngle(moveYaw) * 180 / math.Pi,
					Watch: wrapAngle(look) * 180 / math.Pi, ActionBits: bits, SpeedRate: 1}
				if t < st.bowAtkUntil && st.bowAtkLook && someone {
					cmd.LookAt = true
					cmd.Aim = &usercmd.Aim{A: usercmd.Vec3{foe.X, foe.Y + 1.1, foe.Z}, B: usercmd.Vec3{p[0], p[1] + 1.4, p[2]}}
				}
				st.bowWin = append(st.bowWin, cmd)
				if len(st.bowWin) > 5 {
					st.bowWin = st.bowWin[len(st.bowWin)-5:]
				}
				A, B = usercmd.EncodeBowWindow(st.bowWin)
				first = st.bowWin[0].TS
			} else {
				// Finish an active character skill first: bump PrecedeID while clearing the bits so the host accepts the
				// transition instead of latching the old order (the old bot pulse never bumped the end).
				if st.skillSlot != 0 && (t >= st.skillUntil || act.Rolling || act.RollEdge) {
					if st.skillOrder != 0 {
						cs.seq++
					}
					h.log("hostbot", "bot %d survivor skill end (slot %d seq %d)", c.BotNumber, st.skillSlot, cs.seq)
					st.skillSlot, st.skillOrder, st.skillBits, st.skillFullBody = 0, 0, 0, false
					// Give the host a clean released frame (St8c=0, PrecedeID bumped) before another skill starts;
					// chaining two skill orders on the same tick made the animation/priority snap between skills.
					st.skillNext = math.Max(st.skillNext, t+0.16)
				}
				// Weapon state as the real client reports it (docs/protocol.md).
				if cs.reloadT0 >= 0 {
					el := t - cs.reloadT0
					if el >= 0.4 && !cs.reloadOff {
						cs.reloadOff = true
						cs.seq++
					}
					if el >= 1.35 {
						need := magazine - cs.ammo
						if limitedAmmo {
							need = min(need, st.errand.reserve)
							st.errand.reserve -= need
						}
						cs.ammo, cs.reloadT0 = cs.ammo+need, -1
						st.brain.Reloading = false
					}
				}
				skillOrder, skillBits, skillFullBody := uint16(0), uint16(0), false
				if st.skillSlot != 0 && t < st.skillUntil {
					skillOrder, skillBits, skillFullBody = st.skillOrder, st.skillBits, st.skillFullBody
					act.Shot, act.Firing = false, false
				} else if survivorSkills && !still && st.arms.use == 0 && !st.changing(t, me) && skillChance > 0 && someone && cs.reloadT0 < 0 && !st.brain.Reloading &&
					!rollingNow && !act.RollEdge && t >= st.skillUntil {
					rageNow := st.brain.RageAt(foe.Slot)
					if t < st.cloakUntil && bladeReady(st, t, distFoe) {
						// Coming out of the cloak and into the blade on the same frame are two changes of state at
						// once: the cloak goes first and the blade right behind it.
						st.cloakUntil, st.skillNext = 0, t+uncloakGap
					}
					aimUp := act.Aim != nil || (st.brain.Stalk && st.brain.LOS)
					sel, nextAt, ready, turn, ok := pickSurvivorSkill(st.variant, t, distFoe, someone, aimUp,
						st.brain.State, st.brain.Reloading, rollingNow, st.skillReady, st.skillNext, st.skillTurn, aiLevel, st.mood, rageNow, skillChance,
						st.moment(t, from, me, foe, distFoe).fits)
					st.skillNext, st.skillReady, st.skillTurn = nextAt, ready, turn
					if ok {
						def := sel.def
						st.skillSlot, st.skillOrder, st.skillBits, st.skillFullBody = def.slot, sel.order, sel.bits, sel.fullBody
						st.skillUntil = t + def.hold
						st.skillT0 = t
						st.skillCtl = 0
						if def.ctl > 0 {
							st.skillCtl = t + def.ctl
						}
						if def.keep && def.name != "Stealth" {
							bits := skillActiveBit(def.slot)
							if def.ctl > 0 {
								bits |= skillCtlBit(def.slot)
							}
							st.keepUntil[def.slot], st.keepBits[def.slot] = t+def.hold+def.active, bits
						}
						if def.name == "Stealth" {
							st.stalkFrom = 0
							st.stalkUntil = t + def.hold + cloakFor
							st.cloakUntil, st.cloakBit = t+def.hold+cloakFor, skillActiveBit(def.slot)
						} else if def.melee {
							st.stalkUntil = 0 // the ambush is done (or the blade went first)
							st.cloakUntil = 0
						}
						if sel.order != 0 {
							cs.seq++ // a new order; a skill without a motion of its own goes by its bits alone
						}
						skillOrder, skillBits, skillFullBody = st.skillOrder, st.skillBits, st.skillFullBody
						h.log("hostbot", "bot %d survivor skill %s (slot %d %s bits %#x order %#x) state=%s dist=%.1f dir=%s seq=%d",
							c.BotNumber, def.name, def.slot, def.motion, skillBits, skillOrder, st.brain.State, distFoe, st.moodName, cs.seq)
						act.Shot, act.Firing = false, false
						if def.motion == "full" {
							// Root immediately on the starting tick too, instead of sending a moving frame while
							// the full-body animation begins. The brain is rooted from the next tick.
							act.Moving = false
						}
					}
				}
				skillOn := st.skillSlot != 0 && t < st.skillUntil
				if still || held {
					st.arms.sawAt = 0
				} else if st.armed(t, me, foe, someone && st.brain.LOS && math.Abs(foe.Y-from[1]) < 4, distFoe,
					cs.reloadT0 < 0 && !st.errand.on && shootOn, !skillOn && !rollingNow, aiLevel) {
					cs.seq++
					if st.arms.use != 0 {
						h.log("hostbot", "bot %d takes out the %s (%.1f m from slot %d)", c.BotNumber, specials[st.arms.use].name, distFoe, foe.Slot)
					} else {
						h.log("hostbot", "bot %d goes back to its own gun", c.BotNumber)
					}
				}
				if st.arms.use == 0 && st.changing(t, me) {
					act.Shot, act.Firing = false, false // its own gun is still on the way to its hand
				}
				if st.arms.use != 0 {
					if !skillOn && someone && st.fireSpecial(t, &act, me, foe, distFoe) {
						cs.seq++
						cs.shots++
						cs.r = rand.IntN(64)
						cs.low = (cs.shots<<12 | 0x200 | cs.r) & 0xffff
						st.shotAt, st.cloakUntil, st.arms.pull = t, 0, t+0.15
						h.log("hostbot", "bot %d fires the %s at slot %d (%.1f m)", c.BotNumber, specials[st.arms.use].name, foe.Slot, distFoe)
					} else if cs.low > 63 {
						cs.low = cs.r
					}
					act.Firing = t < st.arms.pull && act.Aim != nil && !act.Moving && !act.Rolling
				} else if act.Shot && !skillOn && cs.reloadT0 < 0 && cs.ammo > 0 {
					cs.seq++
					cs.ammo--
					if infiniteAmmo && cs.ammo <= 1 {
						// refill without a reload (counting 50..1 then back; a constant 50 was suspected of crashing the host)
						cs.ammo = 50
					}
					cs.spread = max(6500, cs.spread-150)
					st.cloakUntil = 0 // a shot gives the bot away
					cs.shots++
					st.shotAt = t
					cs.r = rand.IntN(64)
					cs.low = (cs.shots<<12 | 0x200 | cs.r) & 0xffff
					if cs.ammo == 0 && canReload {
						cs.reloadT0, cs.reloadOff = t+0.1, false
						st.brain.Reloading = true
					}
				} else {
					if cs.low > 63 {
						cs.low = cs.r
					}
					if act.Aim != nil {
						cs.spread = min(10000, cs.spread+70)
					} else {
						cs.spread = 8000
					}
				}
				cs.v94 = uint32(cs.spread)<<16 | uint32(cs.low)
				if act.RollEdge {
					cs.seq++
				}
				reloadFlag := cs.reloadT0 >= 0 && t-cs.reloadT0 >= 0 && t-cs.reloadT0 < 0.4
				var st86, st88 uint16 = usercmd.PetientIdle, 0
				firing := act.Shot || act.Firing
				// Walking with the gun up and the trigger released has its own stance. With the trigger down the
				// stance is the captured firing one, moving or not: firing in the walking stance left the body
				// without an animation (seen in a match as a T-pose). The brain only fires at walking pace.
				aimWalk := act.Aim != nil && act.Moving
				if skillOn && skillFullBody {
					// Full-body skills release FOCUS_HOLD; never send FOCUS_HOLD or SKILL_CANCEL alone (host crash states).
					if act.Moving {
						st86 = usercmd.PetientJog
					} else {
						st86 = usercmd.PetientIdle
					}
				} else {
					switch {
					case firing:
						// Keep the firing stance for the whole burst; toggling HOLD_WHEEL only on shot frames
						// made the gun/body visibly stutter at high fire rates.
						st86 = usercmd.PetientHoldWheel | usercmd.PetientFocusHold
					case aimWalk:
						st86 = holdWalk
					case act.Aim != nil:
						st86 = usercmd.PetientHold | usercmd.PetientFocusHold
					case act.Moving:
						st86 = usercmd.PetientJog
					}
				}
				switch {
				case act.Rolling:
					st88 = usercmd.PrecedeHoldDodge
				case t < st.arms.order:
					st88 = usercmd.PrecedeChangeWeapon
				case reloadFlag:
					st88 = usercmd.PrecedeReload
				case skillOrder != 0:
					st88 = skillOrder
				case act.Firing:
					st88 = usercmd.PrecedeAttack
				}
				power := 0.0
				if act.Moving {
					power = 1
				}
				body := wrapAngle(act.Body)
				moveAngle := body
				if aimWalk {
					moveAngle = wrapAngle(act.MoveYaw) // the body faces the target, the feet go along the path
				}
				cmd := usercmd.NewCmd(ts, usercmd.Vec3(*act.Pos), [6]float64{body, power, 0, moveAngle, body, wrapAngle(act.Look)})
				if act.Aim != nil && !(skillOn && skillFullBody) {
					cmd.Aim = &usercmd.Aim{A: usercmd.Vec3(act.Aim[0]), B: usercmd.Vec3(act.Aim[1])}
				}
				outSkillBits := skillBits
				if skillOn && outSkillBits != 0 && t-st.skillT0 >= 0.12 {
					outSkillBits &^= skillTriggerBit(st.skillSlot) // press edge already sent; keep Active while it runs
				}
				if skillOn && outSkillBits != 0 && st.skillCtl > 0 && t >= st.skillCtl {
					outSkillBits |= skillCtlBit(st.skillSlot)
				}
				for slot := 1; slot <= 2; slot++ {
					// a lasting effect (Tough, night vision, the stances) ends on the host with its Active bit
					if t < st.keepUntil[slot] && !(skillOn && st.skillSlot == slot) {
						outSkillBits |= st.keepBits[slot]
					}
				}
				if t < st.cloakUntil {
					// Stealth lasts on the host only while the client keeps reporting it active
					// (SurvivorStealth.updateRemote ends it on the first frame without the bit). Dropping the bit
					// with the button, 0.75 s in, cut the cloak off in the middle of its own start.
					outSkillBits |= st.cloakBit // the Active bit of Stealth's own slot: the other one is the blade's
				}
				cmd.St86, cmd.St88, cmd.Seq8a, cmd.St8c = st86, st88, uint8(cs.seq), outSkillBits
				rounds := cs.ammo
				if st.arms.use != 0 {
					rounds = 1
					if me.HasGear && me.Gear.Slots[st.arms.slot] != st.arms.use {
						rounds = 0 // the game has taken it away
					}
				}
				cmd.V90, cmd.V94 = uint32(rounds)<<24|st.inHand(me), cs.v94
				st.win = append(st.win, cmd)
				if len(st.win) > 5 {
					st.win = st.win[len(st.win)-5:]
				}
				A, B = usercmd.EncodeWindow(st.win)
				first = st.win[0].TS
			}
			st.serial = (st.serial + 1) & 0xffff
			pl := append([]byte{0xdd, 0, 0, 0, 6}, msgpack.Marshal([]any{0, msgpack.Bin{1}, 0, st.serial, 0})...)
			pl = append(append(pl, 0xce), be32(target)...)
			pl = append(pl, userCmdMethod...)
			pl = append(pl, msgpack.Marshal(baseTimestamp(first))...)
			pl = append(pl, 0xc4, byte(len(A)))
			pl = append(pl, A...)
			pl = append(pl, 0xc4, byte(len(B)))
			pl = append(pl, B...)
			return st.ao.Packet([]wire.Msg{{Flags: 0x20, Data: pl}})
		}
	}
	c.Schedule(0.3, tick(0))
}

// Creature movement as a real client sends it (recorded from the game as a joiner, 2026-12-17): a walk is a
// start phase (MOVE_START|WALK, ~0.8 s, ~1.3 m/s while the creature turns into the direction), a loop
// (MOVE_LOOP|WALK, ~3 m/s) and a stop (MOVE_STOP, walk released, movePower easing to 0 over ~1.5 s while the
// stop motion carries the body on). While the facing lags the direction the client adds WHEEL with
// wheelRateTarget +-1. watchDirTarget follows the move direction while walking. Without the phase bits the
// host moves the body to the commanded positions but never runs the walk cycle (a frozen, gliding pose).
const (
	gaitIdle = iota
	gaitStart
	gaitLoop
	gaitStop

	bowStartSpeed = 1.4
	// readyStopPatience is how long a creature stands at the range of a ready skill before giving up on it, and
	// readyStopOff for how long it then goes for the melee instead.
	readyStopPatience = 0.6
	readyStopOff      = 3.0
	bowStartTime      = 0.8
	bowStopTime       = 1.6
	bowTurnRate       = 4.0 // rad/s
)

func (st *botState) setGait(g int, t float64) {
	if st.bowGait != g {
		st.bowGait, st.bowGaitT0 = g, t
	}
}

// creatureGait advances the movement phase and returns movePower, actionBits, wheelRateTarget, the move
// direction and the watch direction (radians).
func (st *botState) creatureGait(t float64, act brain.Action) (float64, uint16, float64, float64, float64) {
	if st.bowFace == nil {
		f := act.Body
		st.bowFace = &f
	}
	moveYaw, look := act.MoveYaw, act.Look
	if act.Moving {
		switch st.bowGait {
		case gaitIdle, gaitStop:
			st.setGait(gaitStart, t)
		case gaitStart:
			if t-st.bowGaitT0 >= bowStartTime {
				st.setGait(gaitLoop, t)
			}
		}
	} else {
		switch st.bowGait {
		case gaitStart, gaitLoop:
			st.setGait(gaitStop, t)
		case gaitStop:
			if t-st.bowGaitT0 >= bowStopTime {
				st.setGait(gaitIdle, t)
			}
		}
	}
	var power, wheel float64
	var bits uint16
	switch st.bowGait {
	case gaitStart, gaitLoop:
		power, bits, look = 1, usercmd.BowMoveStart|usercmd.BowActWalk, moveYaw
		if st.bowGait == gaitLoop {
			bits = usercmd.BowMoveLoop | usercmd.BowActWalk
		}
		// turn the facing toward the direction of travel; WHEEL while it lags
		d := wrapAngle(moveYaw - *st.bowFace)
		step := bowTurnRate / 80
		*st.bowFace = wrapAngle(*st.bowFace + math.Max(-step, math.Min(step, d)))
		if math.Abs(d) > 10*math.Pi/180 {
			bits |= usercmd.BowActWheel
			wheel = -math.Copysign(1, d)
		}
	case gaitStop:
		power, bits, moveYaw, look = math.Exp(-4.5*(t-st.bowGaitT0)), usercmd.BowMoveStop, *st.bowFace, *st.bowFace
	default:
		moveYaw = *st.bowFace
	}
	return power, bits, wheel, moveYaw, look
}
