package gamepad

import (
	"encoding/hex"
	"testing"
)

func TestShakeReport(t *testing.T) {
	for _, c := range []struct {
		model, size int
		want        string // how it begins
	}{
		{4, 32, "0501000014c8"}, {4, 547, "11c0000100001" + "4c8"}, {5, 48, "0203001" + "4c8"}, {5, 547, "315010030014c8"},
	} {
		r := shakeReport(c.model, c.size, 200, 20, 5)
		if len(r) != c.size {
			t.Fatalf("model %d, %d bytes: %d", c.model, c.size, len(r))
		}
		if got := hex.EncodeToString(r[:len(c.want)/2]); got != c.want {
			t.Errorf("model %d, %d bytes: %s, want %s", c.model, c.size, got, c.want)
		}
	}
	if shakeReport(5, 32, 1, 1, 0) != nil || shakeReport(4, 0, 1, 1, 0) != nil || shakeReport(3, 64, 1, 1, 0) != nil {
		t.Error("a report for what we do not know")
	}
}
