package panel

import (
	"renascido/internal/listing"
	"slices"
	"strings"
	"testing"
)

func TestRegionOf(t *testing.T) {
	for c, want := range map[string]string{"BR": "sa", "br": "sa", "US": "na", "PT": "eu", "AO": "af", "JP": "as", "AU": "oc", "": "", "001": "", "ZZ": "", " B": ""} {
		if got := regionOf(c); got != want {
			t.Errorf("%q is in %q, not %q", c, got, want)
		}
	}
	seen := map[string]bool{}
	for r, l := range countries {
		if !slices.Contains(listing.Regions, r) {
			t.Error(r)
		}
		for _, c := range strings.Fields(l) {
			if seen[c] || len(c) != 2 {
				t.Error("twice, or not a country:", c)
			}
			seen[c] = true
		}
	}
	t.Logf("this PC: %q", HomeRegion())
}
