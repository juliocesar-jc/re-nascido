package bots

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"reverse-offline/internal/lobby"
	"reverse-offline/internal/signaling"
	"reverse-offline/internal/wire"
)

// With friends in the match a bot joins only the host's game, never a friend's.
func TestBotsJoinOnlyTheHost(t *testing.T) {
	const friend = "player-26-1-2-3"
	msg := []byte{0, 0, 0, 1, 0, 1, 0xff, 0, 1, 1, 0xc0}
	body := append(append([]byte{4, 2}, be32(9)...), be32(7)...)
	body = append(binary.BigEndian.AppendUint16(body, uint16(len(msg))), msg...)
	if wire.IsHeartbeat(body) {
		t.Fatal("the test needs real data")
	}
	for _, c := range []struct {
		friends bool
		account string
		joins   bool
	}{{false, lobby.HostAccount, true}, {true, lobby.HostAccount, true}, {true, friend, false}} {
		h := NewHandler(t.TempDir(), nil, nil)
		h.Friends = c.friends
		n := 0
		ctx := &Ctx{Game: 9, BotContext: &signaling.BotContext{PlayerNonce: 5, BotNonce: 7, PlayerAccount: c.account, BotAccount: "bot-1",
			PlayerNumber: 1, BotNumber: 2, Schedule: func(float64, func() []byte) { n++ }}}
		h.hostMode(ctx, body, map[string]any{"organic_join": true})
		if (n > 0) != c.joins {
			t.Errorf("%+v: %d packets of a join", c, n)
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
