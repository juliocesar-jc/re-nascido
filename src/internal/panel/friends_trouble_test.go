package panel

import (
	"context"
	"testing"
	"time"

	"renascido/internal/direct"
	"renascido/internal/door"
	"renascido/internal/hub"
)

// The screens tell the kinds of failure apart by Trouble, and who hosts hears of who could not get here.
func TestTroubles(t *testing.T) {
	together(t)
	ana, bia := player(t, "Ana"), player(t, "Bia")
	bia.goTo(t, "127.0.0.5", Join{Where: "ABCDE-FGHJK"})
	bia.until(t, "no such code", func(st FriendsState) bool { return st.Phase == PhaseOver && st.Trouble == TroubleNoCode })
	old := joinMeeting
	t.Cleanup(func() { joinMeeting = old })
	for err, want := range map[error]string{direct.ErrBoard: TroubleBoard, direct.ErrBothHard: TroubleBothHard, direct.ErrNoWay: TroubleNoWay, direct.ErrAway: TroubleAway, direct.ErrClosed: ""} {
		joinMeeting = func(context.Context, *direct.Meeting, direct.Side, func(*direct.Link) error, func(direct.Found, bool)) (*direct.Link, error) {
			return nil, err
		}
		bia.goTo(t, "127.0.0.5", Join{Where: "ABCDE-FGHJK"})
		bia.until(t, want, func(st FriendsState) bool {
			return st.Phase == PhaseOver && st.Trouble == want && st.Problem == err.Error()
		})
	}
	joinMeeting = old

	oldFor := linkFor
	linkFor = time.Second
	t.Cleanup(func() { linkFor = oldFor })
	if err := ana.OpenServer(ServerOptions{Settings: hub.Settings{Public: true}}); err != nil {
		t.Fatal(err)
	}
	ana.hosting().asked(ana.hosting().ctx, lostRequest(t))
	ana.until(t, "missed", func(st FriendsState) bool { return st.Missed.Who.Name == "Duda" && !st.Missed.BothHard })
}

// lostRequest is somebody who asks, is let in and never gets here.
func lostRequest(t *testing.T) *direct.Request {
	l, err := direct.New(direct.Options{Host: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	g, err := direct.New(direct.Options{})
	if err != nil {
		t.Fatal(err)
	}
	code, _ := g.Code()
	g.Close()
	return direct.NewRequest("Duda", door.NewKey().ID(), l, code, nil, nil, func(bool, direct.Verdict) {})
}
