package panel

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"reverse-offline/internal/save"
	"reverse-offline/internal/tracker"
)

// RENASCIDO_SAVE=<copy of a real save> runs the whole cycle in a fake Steam folder.
func TestConta(t *testing.T) {
	src := os.Getenv("RENASCIDO_SAVE")
	if src == "" || tracker.GameRunning() {
		t.Skip()
	}
	real, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	s, err := save.Decode(real)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "data00-1.bin")
	os.WriteFile(path, real, 0o644)
	old := saveFile
	defer func() { saveFile = old }()
	saveFile = func() (string, uint32, error) { return path, s.Account, nil }
	p := &Panel{Root: t.TempDir()}
	now := func() *save.Save {
		s, _, err := save.Read(path, s.Account)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	same := func() bool { b, _ := os.ReadFile(path); return bytes.Equal(b, real) }

	if p.maxed() || p.refill() != "" || !same() {
		t.Fatal("must be off, and touch nothing, by default")
	}
	if _, err := p.maxOff(); err == nil || !same() {
		t.Fatal("nothing to restore, but it changed something")
	}
	for range 2 { // the second press must not replace the kept progress
		if _, err := p.maxOn(); err != nil || !p.maxed() || now().RP() != save.MaxRP || now().CP() != save.MaxCP {
			t.Fatal(err)
		}
	}
	os.WriteFile(path, real, 0o644) // as if the points were spent
	if p.refill() == "" || now().RP() != save.MaxRP {
		t.Fatal("not topped up")
	}
	if _, err := p.maxOff(); err != nil || p.maxed() || !same() {
		t.Fatal("the original save did not come back", err)
	}
	other := filepath.Join(t.TempDir(), "x.bin")
	os.WriteFile(other, real, 0o644)
	saveFile = func() (string, uint32, error) { return other, s.Account + 1, nil }
	if _, err := p.maxOn(); err == nil || p.maxed() {
		t.Fatal("accepted another account's save")
	}
}
