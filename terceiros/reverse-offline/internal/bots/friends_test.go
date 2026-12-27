package bots

import (
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"reverse-offline/internal/signaling"
	"reverse-offline/internal/wire"
)

func peerData(from, to uint32, msg []byte) []byte {
	body := append(append([]byte{4, 2}, be32(from)...), be32(to)...)
	return append(binary.BigEndian.AppendUint16(body, uint16(len(msg))), msg...)
}

// A match with two people, whoever of them runs it: the bot joins the host's game, and tells the other one its slot,
// or that game leaves and takes the match down with it.
func TestBotsAmongFriends(t *testing.T) {
	const bot, hostNonce, guestNonce, hostToken, guestToken = 7, 5, 6, 0x90, 0x91
	const friend = "player-26-1-2-3"
	for _, accounts := range [][2]string{{"player-127-0-0-1", friend}, {friend, "player-127-0-0-1"}} {
		root := t.TempDir()
		os.MkdirAll(filepath.Join(root, "config"), 0o755)
		script, err := os.ReadFile("../../config/templates/host.json")
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(root, "config", "bot_script.json"), script, 0o644)
		h := NewHandler(root, nil, nil)
		h.Friends = true
		planned := map[uint32]int{}
		say := func(from uint32, body string) []string {
			raw, err := hex.DecodeString(strings.ReplaceAll(body, " ", ""))
			if err != nil {
				t.Fatal(err)
			}
			account, number := accounts[0], 1
			if from == guestNonce {
				account, number = accounts[1], 2
			}
			out, _ := h.Replies(&signaling.BotContext{Block: signaling.MakeBlock(from, bot, raw), PlayerNonce: from, BotNonce: bot, HostNonce: hostNonce,
				PlayerAccount: account, BotAccount: "bot-1", PlayerNumber: number, BotNumber: 3, Schedule: func(float64, func() []byte) { planned[from]++ }})
			var r []string
			for _, o := range out {
				r = append(r, hex.EncodeToString(signaling.BlockBody(o)))
			}
			return r
		}
		same := func(what string, got []string, want ...string) {
			t.Helper()
			if !slices.Equal(got, want) {
				t.Errorf("host %s, %s: %v, want %v", accounts[0], what, got, want)
			}
		}
		say(hostNonce, "01 02 02 60 00000090")
		say(guestNonce, "01 02 02 60 00000091")
		if got := say(guestNonce, "02 01 00000091 00000007 0001"); len(got) != 1 || strings.Contains(got[0], "0101") {
			t.Errorf("a guest is asked for a slot: %v", got)
		}
		ask := "03 01 00000091 00000007 0000 "
		same("before the bot has a slot", say(guestNonce, ask+"0001 0002 0103"), "0301000000070000009100"+"01")
		say(hostNonce, "03 01 00000090 00000007 0001 0001 0003 010202") // the host: your slot is 2
		same("asked", say(guestNonce, ask+"0002 0002 0103"), "03010000000700000091"+"0002"+"0001"+"0003"+"010402")
		same("asked again, answer lost", say(guestNonce, ask+"0002 0002 0103"), "03010000000700000091"+"0002"+"0001"+"0003"+"010402")
		same("asked anew", say(guestNonce, ask+"0003 0002 0103"), "03010000000700000091"+"0003"+"0002"+"0003"+"010402")
		say(guestNonce, "03 01 00000091 00000007 0001 0004 0003 010401") // the guest: my slot is 1
		if got := say(guestNonce, hex.EncodeToString(wire.Heartbeat(guestToken, bot, 1, 0))); len(got) != 1 || !strings.HasPrefix(got[0], "04020000000700000091"+"0009"+"20"+"00000001") {
			t.Errorf("a guest's data channel: %v", got)
		}
		real := hex.EncodeToString(peerData(guestToken, bot, []byte{0x20, 0, 0, 0, 2, 1, 0xff, 0, 0, 1, 1, 0xc0}))
		say(guestNonce, real)
		if planned[guestNonce] != 0 {
			t.Errorf("the bot joined a guest's game")
		}
		say(hostNonce, hex.EncodeToString(peerData(hostToken, bot, []byte{0x20, 0, 0, 0, 1, 1, 0xff, 0, 0, 1, 1, 0xc0})))
		if planned[hostNonce] == 0 {
			t.Errorf("the bot did not join the host's game (%s)", accounts[0])
		}
	}
}

// The map and match length picked for "play with bots" do not reach a match with friends.
func TestFriendsKeepRoomRules(t *testing.T) {
	for _, friends := range []bool{false, true} {
		root := t.TempDir()
		os.MkdirAll(filepath.Join(root, "config"), 0o755)
		os.WriteFile(filepath.Join(root, "config", "bot_script.json"), []byte(`{"stage":3,"match_seconds":60,"organic_join":true}`), 0o644)
		h := NewHandler(root, nil, nil)
		h.Friends = friends
		s := h.Script()
		if _, long := s["match_seconds"]; (wantedStage(s) == 0) != friends || long == friends || !truthy(s["organic_join"]) {
			t.Errorf("friends %v: %v", friends, s)
		}
	}
}
