package bots

import (
	"bytes"
	"encoding/hex"
	"testing"
	"time"

	"renascido/internal/signaling"
)

// What the owner's game sent the bots when a friend in seat 5 pressed "ready" in a real room, and its announcement
// of the map with the list of who is ready (seat 5), both as the bots receive them.
var (
	friendReady  = unhex("94cef7a30be3cec3b96affc305")
	mapWithFive  = unhex("94ce6e518f98ce3ca5c3260220")
	mapWithNoone = unhex("94ce6e518f98ce3ca5c3260300")
)

func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// A bot in a room with a code says it is ready right after joining, in the format of the other answers it gives the
// owner, repeats it only until the owner confirms, and says it again when the owner's list no longer has it.
func TestBotSaysReadyInARoom(t *testing.T) {
	if got, want := roomReadyMsg(2, 0x300), unhex("dd000000059500c4010104cd030000cef7a30be3cec3b96affc302"); !bytes.Equal(got, want) {
		t.Fatalf("ready message:\n got %x\nwant %x", got, want)
	}
	h := NewHandler(t.TempDir(), nil, nil)
	type plan struct {
		delay float64
		make  func() []byte
	}
	var plans []plan
	room := true
	ctx := func() *Ctx {
		return &Ctx{BotContext: &signaling.BotContext{BotNumber: 3, Room: room, Schedule: func(d float64, f func() []byte) {
			plans = append(plans, plan{d, f})
		}}}
	}
	// run fires everything planned, each as if its delay had gone by, and counts the ready messages sent
	run := func(st *botState) (sent int) {
		for len(plans) > 0 {
			p := plans[0]
			plans = plans[1:]
			st.roomReadySent = st.roomReadySent.Add(-time.Duration(p.delay * float64(time.Second)))
			if b := p.make(); b != nil {
				sent++
			}
		}
		return sent
	}

	st := newBotState(1, 2, 2)
	h.sayReady(ctx(), st, 0.7)
	if n := run(st); n != roomReadyTries {
		t.Fatalf("without an answer it said ready %d times, want %d and then silence", n, roomReadyTries)
	}

	st = newBotState(1, 2, 2)
	c := ctx()
	h.sayReady(c, st, 0.7)
	first := plans[0]
	plans = plans[1:]
	if first.make() == nil {
		t.Fatal("it did not say ready after joining")
	}
	h.roomReadiness(c, st, friendReady) // about seat 5: not this bot
	if st.roomReady {
		t.Fatal("it took the friend's ready for its own")
	}
	h.roomReadiness(c, st, unhex("94cef7a30be3cec3b96affc302"))
	if !st.roomReady {
		t.Fatal("the owner confirmed seat 2 and the bot did not notice")
	}
	if n := run(st); n != 0 {
		t.Fatalf("confirmed, and it still said ready %d more times", n)
	}
	h.roomReadiness(c, st, mapWithFive) // the list has seat 5 only
	if st.roomReady {
		t.Fatal("the owner's list no longer has seat 2 and the bot still thinks it is ready")
	}
	if n := run(st); n != roomReadyTries {
		t.Fatalf("dropped from the list, it said ready %d times, want %d", n, roomReadyTries)
	}
	h.roomReadiness(c, st, unhex("94ce6e518f98ce3ca5c3260204")) // the list has seat 2
	if !st.roomReady {
		t.Fatal("the owner's list has seat 2 and the bot did not notice")
	}

	// never more than roomReadyMax in one room, whatever the owner keeps saying
	st = newBotState(1, 2, 2)
	total := 0
	for range 40 {
		h.roomReadiness(c, st, mapWithNoone)
		h.sayReady(c, st, 0)
		total += run(st)
	}
	if total != roomReadyMax {
		t.Fatalf("said ready %d times in one room, want a stop at %d", total, roomReadyMax)
	}

	// and never in a public match
	room = false
	st = newBotState(1, 2, 2)
	c = ctx()
	h.roomReadiness(c, st, mapWithNoone)
	if n := run(st); n != 0 || len(plans) != 0 {
		t.Fatalf("it said ready %d times in a public match", n)
	}
}
