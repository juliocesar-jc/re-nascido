package panel

import "testing"

// The old address leaves Steam's file only with Steam closed, and only after the first page was answered.
func TestDropLeftover(t *testing.T) {
	for _, c := range []struct{ ours, steamOpen, want bool }{
		{true, false, true}, {true, true, false}, {false, false, false}, {false, true, false},
	} {
		dropped := false
		err := dropLeftover(c.ours, func() bool { return c.steamOpen }, func() error { dropped = true; return nil })
		if err != nil || dropped != c.want {
			t.Errorf("%+v: dropped %v, %v", c, dropped, err)
		}
	}
}
