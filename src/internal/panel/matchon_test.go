package panel

import (
	"testing"

	"renascido/internal/hub"
)

// Enter belongs to the game while somebody is being chosen and on the results: see inMatch.
func TestMatchOn(t *testing.T) {
	for where, want := range map[string]bool{"match": true, "": true, "silent": true, "menu": false, "queue": false, "room": false, "left": false, "dropped": false} {
		if matchOn(where) != want {
			t.Error(where)
		}
	}
	v := &hub.View{You: "me", Members: []hub.Someone{{ID: "host", Where: "match"}, {ID: "me", Where: "match"}}}
	if !playsIn(v) {
		t.Error("a guest in a match")
	}
	if v.Loading = true; playsIn(v) {
		t.Error("a guest who is still choosing")
	}
}
