package panel

import (
	"testing"

	"renascido/internal/hub"
)

// On somebody's server there is no tracker: without this the chat would take Enter for a menu all match long, and the
// notices would cover the clock.
func TestGuestIsInMatch(t *testing.T) {
	p := player(t, "Duda")
	for where, want := range map[string]bool{"match": true, "room": false, "menu": false, "queue": false, "": false} {
		v := &hub.View{You: "me", Members: []hub.Someone{{ID: "host", Where: "match"}, {ID: "me", Where: where}}}
		p.party.mu.Lock()
		p.party.st.View, p.party.st.Phase = v, PhaseThere
		p.party.mu.Unlock()
		if got := p.overlayState().InMatch; got != want {
			t.Errorf("%q: %v", where, got)
		}
	}
}
