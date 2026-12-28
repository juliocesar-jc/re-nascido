package panel

import "testing"

func TestNeedsFirewallClear(t *testing.T) {
	for _, c := range []struct {
		named, wide int
		want        bool
	}{{0, 0, false}, {0, 1, true}, {-1, 0, true}, {2, 0, true}} {
		if got := needsFirewallClear(c.named, c.wide); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
